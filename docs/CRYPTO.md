# Cryptography

Everything here comes from the Go standard library and `golang.org/x/crypto`. Nothing is home-made. This page states the exact construction so that a reviewer can check it against the code in `internal/keyseal`, `internal/vault` and `internal/tpm`.

No outside review has taken place yet.

## Summary

| Purpose | Primitive | Where |
| --- | --- | --- |
| Random values (keys, nonces, salts, ids, masks) | `crypto/rand` | everywhere |
| Key from passphrase | Argon2id, `golang.org/x/crypto/argon2` | `keyseal` |
| Wrapping the data key | AES-256-GCM, `crypto/aes` and `crypto/cipher` | `keyseal` |
| A second secret that only this machine has (optional) | A sealed object of the TPM 2.0 chip; the chip's own cryptography | `tpm`, `keyseal` |
| Joining the passphrase's key with the second secret | HKDF-SHA-256, `crypto/hkdf` | `keyseal` |
| Working keys from the data key | HKDF-SHA-256, `crypto/hkdf` | `vault` |
| Encrypting each secret | AES-256-GCM | `vault` |
| Authenticating the whole file | HMAC-SHA-256, `crypto/hmac` | `vault` |
| Comparing secrets | `crypto/subtle.ConstantTimeCompare`, `hmac.Equal` | `vault` |

## Why there is no cipher of its own

A cipher made for claimtag would keep no secret better, and could easily keep it worse.

- **Nobody can tell that a new cipher is good, its author least of all.** Anyone can make one that they cannot break themselves. What counts is that others have tried for years and failed ([Schneier](https://www.schneier.com/crypto-gram/archives/1998/1015.html), 1998). [AES](https://csrc.nist.gov/pubs/fips/197/final) has been a standard since 2001, and people who break ciphers for a living have worked on it ever since. A cipher from this project would have been read by one person, its author.
- **Those who collect mistakes list this one.** An algorithm of one's own is part of [CWE-327](https://cwe.mitre.org/data/definitions/327.html), and OWASP's sheet on [storing secrets](https://cheatsheetseries.owasp.org/cheatsheets/Cryptographic_Storage_Cheat_Sheet.html) advises against it without an exception.
- **The cipher is not where a secret gets lost.** Who has a copy of the vault file guesses the passphrase and leaves AES alone. Who has the machine reads its memory or its keyboard. Another cipher changes neither. What helps is the rest of this page: a slow derivation of the key, a fresh nonce for every write, one MAC over the whole file, the security chip, memory that other programs cannot read.
- **A mask needs none.** It is a random number. There is nothing in it to decrypt.

Two other known ciphers would do as well. XChaCha20-Poly1305 has a longer nonce, so that nobody has to count how many were drawn; a vault stays far below the count at which that matters for AES-GCM. AES-GCM-SIV ([RFC 8452](https://www.rfc-editor.org/rfc/rfc8452.html)) forgives a nonce that is used twice, and is in neither of the two libraries.

## Keys

1. **Data key `DK`.** 32 random bytes, made when the vault is created and never stored in clear. It is replaced, and every secret encrypted again, when the passphrase is changed and when the vault is bound to the security chip or released from it.
2. **Wrapping key `KEK`.** `Argon2id(passphrase, salt, time=3, memory=64 MiB, threads=4, length=32)`. The salt is 16 random bytes. The parameters are the second recommended option of RFC 9106, section 4, and are stored in the file next to the salt.
3. **Record key `K_enc`.** `HKDF-SHA-256(secret=DK, salt=none, info="claimtag v1 record encryption", length=32)`.
4. **File key `K_mac`.** `HKDF-SHA-256(secret=DK, salt=none, info="claimtag v1 file authentication", length=32)`.

## Wrapping the data key

    wrapped = AES-256-GCM(key=KEK, nonce=12 random bytes, plaintext=DK, aad=C_seal)

`C_seal` is the bytes `"claimtag keyseal v1 passphrase-argon2id" 0x00`, then the Argon2 time and memory as 4-byte big-endian numbers, the thread count as one byte, the salt, and `F("claimtag vault v1", vault_id)`.

Because the parameters are inside the authenticated data, an attacker who edits them in the file (to weaken them or to make an unlock exhaust memory) makes the unwrap fail. Parameters outside fixed bounds are refused before Argon2id runs: memory between 19 MiB and 4 GiB, time between 1 and 64, threads between 1 and 64.

At this step a wrong passphrase and a changed file give the same error: the code cannot tell them apart. What a later step can tell is under [Key commitment](#key-commitment).

## Binding to the security chip

`claimtag tpm bind` (or `claimtag init --tpm`) ties the vault to the machine's TPM 2.0 chip. Opening it then takes two things: the passphrase, and a second secret that only this chip gives out. The file records this as `seal_kind` `tpm2+passphrase-argon2id`.

    K_p   = Argon2id(passphrase, salt, time=3, memory=64 MiB, threads=4, length=32)       as before
    A     = HKDF-SHA-256(secret=K_p, salt=none, info="claimtag keyseal v1 chip authorization", length=32)
    M     = 32 random bytes, the machine secret
    (public, private) = TPM2_Create(parent, sealed data = M, authorization = A)            kept in the file
    W_c   = HKDF-SHA-256(secret=K_p || M, salt=none, info="claimtag keyseal v1 chip wrapping key", length=32)
    chip slot = AES-256-GCM(key=W_c, nonce=12 random bytes, plaintext=DK, aad=C_chip("chip"))

To unlock, the service derives `K_p` and `A`, has the chip load the sealed object and give `M` back against `A`, derives `W_c` and unwraps `DK`.

- **The sealed object** is a keyed-hash object that neither signs nor decrypts, with the attributes `fixedTPM`, `fixedParent`, `userWithAuth` and `noDA`, and no policy. Its two parts are useless without the chip that made them.
- **The parent** is an ECC P-256 storage key of the owner hierarchy, with the attributes of the usual storage root key and an empty point. The chip derives it from its own seed every time, so nothing is stored in the chip. The file names it `owner-ecc-p256-v1`; that template never changes.
- **`A` is derived from the passphrase**, so the chip gives `M` only to who knows the passphrase. Trailing zero bytes of `A` are dropped, because the chip drops them from what it stores.
- **`noDA`**: the chip's lock against guessing (which it shares among everything that uses it, a disk-unlock PIN for example) is never touched. A wrong passphrase is refused by the chip and counted nowhere in it. The service's own slow-down of wrong tries applies as before.
- **`C_chip(slot)`** is the bytes `"claimtag keyseal v1 tpm2+passphrase-argon2id" 0x00`, then, each with an 8-byte length in front: the slot's name, the salt, the parent's name, the two parts of the sealed object, and `F("claimtag vault v1", vault_id)`; then the Argon2 time and memory as 4-byte numbers and the thread count as one byte.

**The recovery key.** A chip can be reset, and a mainboard can die. Unless the owner says no, binding also makes a recovery key `R`: 20 random bytes (160 bits), shown once as 36 letters and digits (32 for the key, 4 as a spell check: the first 20 bits of `SHA-256("claimtag recovery key check" 0x00 || R)`). It stands in for the chip, not for the passphrase:

    W_r   = HKDF-SHA-256(secret=K_p || R, salt=none, info="claimtag keyseal v1 recovery wrapping key", length=32)
    recovery slot = AES-256-GCM(key=W_r, nonce=12 random bytes, plaintext=DK, aad=C_chip("recovery"))

`claimtag recover` opens the vault with the passphrase and `R`, and in the same step gives it a new data key and a new seal: for the chip of the machine it is on now, or for the passphrase alone. The key that was used is then worth nothing.

`R` is made by the command line, from the system's random source (`crypto/rand`), and shown to the owner before the vault is changed; the service receives it with the request that seals the vault and keeps it nowhere. Were it made by the service and sent back afterwards, a terminal that went away in between would leave the vault sealed with a key nobody has seen.

**A new seal is opened once before it is used.** After the chip has sealed `M` and both slots are written, and before the vault file is replaced, the service opens the new record the way `unlock` will (passphrase and chip) and, where there is a recovery slot, the way `recover` will (passphrase and `R`), and compares each result with `DK` in constant time. A chip that seals and then does not give back what it sealed never gets the vault: the old file stays as it was.

**The chip's commands.** `internal/tpm` writes and reads six commands as the TPM 2.0 Library specification lays them out: `GetCapability`, `CreatePrimary`, `Create`, `Load`, `Unseal`, `FlushContext`. It holds no cryptography. Each command is authorized with a plain password authorization.

What the binding gives:

- A copy of the vault file (a backup, a synced folder, a stolen disk) opens on no other machine, whatever passphrase is tried, without the recovery key.
- On the machine itself, every guess of the passphrase needs the chip: it cannot be spread over many machines or moved to faster hardware.

What it does not give:

- **Nothing against a program that runs on this machine with the rights of the vault service or of root**, while the vault is unlocked or when the passphrase is known to it.
- **The traffic to the chip is not encrypted.** A password authorization sends `A` to the chip, and the chip sends `M` back, in clear. Someone who has opened the machine and listens on the chip's bus while the owner unlocks learns both. Encrypting that traffic takes the specification's session key derivation, which neither the Go standard library nor `golang.org/x/crypto` holds, and none is written here by hand.
- **No tie to the state of the machine.** The sealed object has no PCR policy: the chip gives `M` whatever was booted. A policy would lock the owner out after ordinary firmware and boot updates.
- **A weak passphrase stays weak against someone who has the machine.** Guessing is limited by the chip's speed, not stopped: about two guesses a second on the one real chip this was measured on (a firmware TPM, half a second for the chip's part).
- **Trust in the chip.** A chip with a flaw, or a firmware TPM whose host is compromised, gives `M` away. The passphrase is still needed then.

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

## Key commitment

AES-GCM promises that nobody without the key has changed a text. It does not promise that only one key opens it. Who knows two keys can make one ciphertext that both of them open, each to a text of its own, and with more room one for thousands of keys. Such an encryption is called not *key-committing* ([RFC 9771, 4.3.3](https://www.rfc-editor.org/rfc/rfc9771.html#section-4.3.3)). ChaCha20-Poly1305 is no different. Where keys come from passphrases, this has been used to try many guesses with one question ([Len, Grubbs, Ristenpart](https://www.usenix.org/conference/usenixsecurity21/presentation/len), 2021), and elsewhere to make one file that is two documents for two readers ([Albertini and others](https://www.usenix.org/conference/usenixsecurity22/presentation/albertini), 2022).

In the vault's file:

- **The wrapped data key alone is not committing.** A key record can be written that opens with two passphrases or with many. Two were tried, with a record made for the purpose, and both opened it.
- **The file as a whole is.** What comes out of such a record is not yet of any use. The MAC over the file is an HMAC-SHA-256 under a key derived from the data key, and it covers the key record, the vault's id and every secret. For one file to pass with two data keys, both would have to give the same HMAC for the same bytes, which is a collision of SHA-256. For two passphrases to give one data key from one record, two AES keys would have to give the same 32 bytes of key stream. So a file opens with one passphrase and to one content, or it does not open. No secret in it is used before that.
- **The two steps give two answers, and that is what is left.** A passphrase that does not open the key record is answered with "wrong passphrase". One that opens it and then fails at the MAC is answered with "the vault file was changed". Somebody who puts a file of their own in the vault's place, has the service started again, and sees the answer to the owner's real passphrase, learns whether it was among the guesses the file was made for.

What that is worth depends on the vault. If the passphrase alone opens it, next to nothing: who can replace the file can as a rule copy it too, and try the same guesses at the same cost without the owner. If it is bound to the chip, a copy cannot be tried elsewhere, and then this is a way to test guesses all the same. It takes the rights of the user the vault runs as. In the development setup that is you, and a program with your rights has a shorter way: it can replace the command that asks for the passphrase. In the packaged install it takes root, or the vault's own user.

A value that only the right wrapping key gives, stored beside the wrapped key and compared first, would make the record committing by itself. That changes the format of the file, and it is not built.

## `F`: joining fields

`F(a, b, ...)` writes each field as an 8-byte big-endian length followed by its bytes. Two different lists of fields can never give the same bytes. A binding is itself `F(alias, scheme, host, methods joined by ",", path_prefix, header, header_scheme, "1" or "0" for allow_private)`.

## Masks

A standard mask is `ctag_` and 26 characters of lower-case base32: the first 130 bits of 17 random bytes. A same-shape mask draws each letter and digit independently and uniformly from its class with `crypto/rand.Int`, and is refused when it would carry fewer than 128 random bits. A mask is never derived from the secret, from a key or from a counter.

## Revealing

`reveal` asks for the passphrase again. The service runs Argon2id and the unwrap a second time (for a bound vault, with the chip's part) and compares the result with the data key in memory in constant time. An unlocked vault alone is not enough to see an original. `bind`, `passphrase`, `tpm bind` and `tpm unbind` ask the same way.

## In memory

- The service marks itself non-dumpable and sets its core-dump limit to zero before it reads anything.
- `DK`, `K_mac` and every decrypted value live in memory that is mapped outside the Go heap, locked into RAM and excluded from dumps (`internal/secmem`), and are overwritten when the vault locks.
- The vault locks itself after 30 minutes without use (configurable).

Known gaps, stated plainly:

- Go's AES and HMAC objects keep expanded key material on the ordinary heap for as long as the vault is unlocked. When the vault locks they are let go but cannot be overwritten: the standard library gives no way to, so that memory holds the expanded key until the garbage collector reuses it. A program that can read the service's memory after a lock can therefore still find it. The service's memory is closed to other programs of the same user on Linux, mostly on macOS, and not on Windows (see `PLATFORMS.md`).
- The passphrase and a value being added pass through ordinary byte slices at the edges: the terminal read, and the JSON decoding of the request. They are overwritten after use, but the garbage collector may have copied them before that.
- The broker copies an original into an ordinary string for the outgoing request header, because Go's HTTP client takes headers as strings. The copy cannot be overwritten and lives until the garbage collector reuses the memory.
- If the process is over its `RLIMIT_MEMLOCK`, a buffer is used unlocked. `claimtag status` reports how often that happened.

## PostgreSQL login

The PostgreSQL broker logs in to a database server with an original. It implements the client side of the login messages PostgreSQL defines; the cryptographic steps inside them come from the standard library and `golang.org/x/crypto`, and nothing is invented.

- **SCRAM-SHA-256** (RFC 5802, RFC 7677), as PostgreSQL uses it: `SaltedPassword = PBKDF2-HMAC-SHA-256(password, salt, i)` from `golang.org/x/crypto/pbkdf2`, then `ClientKey`, `StoredKey`, `ClientProof` and `ServerSignature` with `crypto/hmac` and `crypto/sha256`. The client nonce is 18 bytes from `crypto/rand`. The server's signature is compared in constant time, and a login that the server accepts without proving that it knows the password is refused. The steps are accepted only in the standard's order, each once: the proof after the first message, the server's signature after the proof. The iteration count the server asks for must lie between 4096, the least that RFC 7677 lets a server use and PostgreSQL's default, and 1,000,000. The test checks the exchange against the example in RFC 7677.
- **No channel binding.** The broker sends the `n,,` header. The server is authenticated by its TLS certificate.
- **MD5** (`"md5" + hex(md5(hex(md5(password + user)) + salt))`), because servers older than PostgreSQL 14 ask for it by default. MD5 is weak, and the hash is as good as the password to whoever chose the salt: it is answered only inside TLS.
- **One use of the original for each login.** A server that asks a second time, with another salt or another method, is refused before the original is touched again.
- **Clear text** only inside TLS.
- **TLS to the server**: `crypto/tls`, version 1.2 or later, system certificate store, the certificate must name the bound host. No option weakens this for a remote host.
- **TLS towards the app**: a P-256 certificate made at start with `crypto/ecdsa` and `crypto/x509`, signed by nobody. It protects nothing and is not meant to; see `BROKER.md`.

In memory, the password is used inside the vault's own callback and the derived keys are overwritten after the proof is built. A clear-text password message is overwritten after it is written, but `crypto/tls` keeps its own copy of what it encrypts.

## What this does not give

- **No hardware binding unless it is switched on.** By default a copy of the vault file can be attacked offline, at the speed Argon2id allows, and the passphrase is the only barrier. `claimtag tpm bind` changes that on Linux; see "Binding to the security chip". On macOS and Windows there is no binding yet.
- **No rollback protection.** Replacing the vault file with an older, complete copy of itself is not detected.
- **No protection of names.** Names, masks and bindings are readable in the file by design.
- **An old copy keeps what it held.** `claimtag passphrase` replaces `DK` and encrypts every secret again, so a copy of the file from before, with the old passphrase, opens nothing that was added or changed later. What that copy held when it was made, it still gives to who has the old passphrase. A secret that may have leaked that way is replaced at its provider, not in the vault.
- **No secure deletion.** `mask-file` replaces a file in one step and keeps no backup, but the old content may remain in unused disk blocks until the file system reuses them.
