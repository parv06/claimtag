# Cryptography

Everything here comes from the Go standard library and `golang.org/x/crypto`. Nothing is home-made. This page states the exact construction so that a reviewer can check it against the code in `internal/keyseal` and `internal/vault`.

No outside review has taken place yet.

## Summary

| Purpose | Primitive | Where |
| --- | --- | --- |
| Random values (keys, nonces, salts, ids, masks) | `crypto/rand` | everywhere |
| Key from passphrase | Argon2id, `golang.org/x/crypto/argon2` | `keyseal` |
| Wrapping the data key | AES-256-GCM, `crypto/aes` and `crypto/cipher` | `keyseal` |
| Working keys from the data key | HKDF-SHA-256, `crypto/hkdf` | `vault` |
| Encrypting each secret | AES-256-GCM | `vault` |
| Authenticating the whole file | HMAC-SHA-256, `crypto/hmac` | `vault` |
| Comparing secrets | `crypto/subtle.ConstantTimeCompare`, `hmac.Equal` | `vault` |

## Keys

1. **Data key `DK`.** 32 random bytes, made once when the vault is created. It never changes and is never stored in clear.
2. **Wrapping key `KEK`.** `Argon2id(passphrase, salt, time=3, memory=64 MiB, threads=4, length=32)`. The salt is 16 random bytes. The parameters are the second recommended option of RFC 9106, section 4, and are stored in the file next to the salt.
3. **Record key `K_enc`.** `HKDF-SHA-256(secret=DK, salt=none, info="claimtag v1 record encryption", length=32)`.
4. **File key `K_mac`.** `HKDF-SHA-256(secret=DK, salt=none, info="claimtag v1 file authentication", length=32)`.

## Wrapping the data key

    wrapped = AES-256-GCM(key=KEK, nonce=12 random bytes, plaintext=DK, aad=C_seal)

`C_seal` is the bytes `"claimtag keyseal v1 passphrase-argon2id" 0x00`, then the Argon2 time and memory as 4-byte big-endian numbers, the thread count as one byte, the salt, and `F("claimtag vault v1", vault_id)`.

Because the parameters are inside the authenticated data, an attacker who edits them in the file (to weaken them or to make an unlock exhaust memory) makes the unwrap fail. Parameters outside fixed bounds are refused before Argon2id runs: memory between 19 MiB and 4 GiB, time between 1 and 64, threads between 1 and 64.

A wrong passphrase and a changed file give the same error. The code does not tell them apart.

## Encrypting a secret

Each record is encrypted separately:

    ct = AES-256-GCM(key=K_enc, nonce=12 random bytes, plaintext=value, aad=A_rec)

`A_rec = F("claimtag record v1", vault_id, id, name, mask, shape_mask, binding, created, updated)`.

The clear fields of a record (name, masks, binding, timestamps) are therefore bound to its value. Changing a binding's host in the file, or moving a ciphertext to another record, makes decryption fail.

A new nonce is drawn for every write. With random 96-bit nonces under one key, NIST SP 800-38D limits use to 2^32 encryptions; a vault writes a record only when a secret is added or its binding changes.

## Authenticating the file

    mac = HMAC-SHA-256(K_mac, F("claimtag file v1", format, vault_id, seal_kind, seal, record_count)
                              || for each record in order: F(A_rec, nonce, ct))

The MAC is checked at every unlock, before any record is used. It catches what the per-record encryption cannot: a removed record, a duplicated record, a changed order.

## `F`: joining fields

`F(a, b, ...)` writes each field as an 8-byte big-endian length followed by its bytes. Two different lists of fields can never give the same bytes. A binding is itself `F(alias, scheme, host, methods joined by ",", path_prefix, header, header_scheme, "1" or "0" for allow_private)`.

## Masks

A standard mask is `ctag_` and 26 characters of lower-case base32: the first 130 bits of 17 random bytes. A same-shape mask draws each letter and digit independently and uniformly from its class, using rejection sampling on random bytes, and is refused when it would carry fewer than 128 random bits. A mask is never derived from the secret, from a key or from a counter.

## Revealing

`reveal` asks for the passphrase again. The service runs Argon2id and the unwrap a second time and compares the result with the data key in memory in constant time. An unlocked vault alone is not enough to see an original.

## In memory

- The service marks itself non-dumpable and sets its core-dump limit to zero before it reads anything.
- `DK`, `K_mac` and every decrypted value live in memory that is mapped outside the Go heap, locked into RAM and excluded from dumps (`internal/secmem`), and are overwritten when the vault locks.
- The vault locks itself after 30 minutes without use (configurable).

Known gaps, stated plainly:

- Go's AES and HMAC objects keep expanded key material on the ordinary heap for as long as the vault is unlocked.
- The passphrase and a value being added pass through ordinary byte slices at the edges: the terminal read, and the JSON decoding of the request. They are overwritten after use, but the garbage collector may have copied them before that.
- The broker copies an original into an ordinary string for the outgoing request header, because Go's HTTP client takes headers as strings. The copy cannot be overwritten and lives until the garbage collector reuses the memory.
- If the process is over its `RLIMIT_MEMLOCK`, a buffer is used unlocked. `claimtag status` reports how often that happened.

## PostgreSQL login

The PostgreSQL broker logs in to a database server with an original. It implements the client side of the login messages PostgreSQL defines; the cryptographic steps inside them come from the standard library and `golang.org/x/crypto`, and nothing is invented.

- **SCRAM-SHA-256** (RFC 5802, RFC 7677), as PostgreSQL uses it: `SaltedPassword = PBKDF2-HMAC-SHA-256(password, salt, i)` from `golang.org/x/crypto/pbkdf2`, then `ClientKey`, `StoredKey`, `ClientProof` and `ServerSignature` with `crypto/hmac` and `crypto/sha256`. The client nonce is 18 bytes from `crypto/rand`. The server's signature is compared in constant time, and a login that the server accepts without proving that it knows the password is refused. The iteration count the server asks for must lie between 1 and 1,000,000. The test checks the exchange against the example in RFC 7677.
- **No channel binding.** The broker sends the `n,,` header. The server is authenticated by its TLS certificate.
- **MD5** (`"md5" + hex(md5(hex(md5(password + user)) + salt))`), because servers older than PostgreSQL 14 ask for it by default. MD5 is weak; the exchange is inside TLS unless the binding is to a loopback address with `--tls off`.
- **Clear text** only inside TLS.
- **TLS to the server**: `crypto/tls`, version 1.2 or later, system certificate store, the certificate must name the bound host. No option weakens this for a remote host.
- **TLS towards the app**: a P-256 certificate made at start with `crypto/ecdsa` and `crypto/x509`, signed by nobody. It protects nothing and is not meant to; see `BROKER.md`.

In memory, the password is used inside the vault's own callback and the derived keys are overwritten after the proof is built. A clear-text password message is overwritten after it is written, but `crypto/tls` keeps its own copy of what it encrypts.

## What this does not give

- **No hardware binding.** A copy of the vault file can be attacked offline, at the speed Argon2id allows. The passphrase is the only barrier. The `keyseal.Sealer` interface is where a TPM backend would go.
- **No rollback protection.** Replacing the vault file with an older, complete copy of itself is not detected.
- **No protection of names.** Names, masks and bindings are readable in the file by design.
- **No forward secrecy and no key rotation.** `DK` lives as long as the vault. Changing the passphrase is not implemented yet.
- **No secure deletion.** `mask-file` replaces a file in one step and keeps no backup, but the old content may remain in unused disk blocks until the file system reuses them.
