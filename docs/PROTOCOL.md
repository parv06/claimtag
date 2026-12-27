# Local protocol

This page describes every message between `claimtagd` and its clients (the command line, the hook adapter, the MCP server, the browser helper and the editor plugins). The code is in `internal/ipc` and `internal/daemon`.

## Transport

- A Unix stream socket. In development it is `$XDG_RUNTIME_DIR/claimtag/claimtagd.sock`, or `$CLAIMTAG_HOME/claimtagd.sock` when that variable is set. Mode `0600`, in a folder of mode `0700`.
- One request and one response per connection. The client connects, sends, reads, closes. A caller has 10 seconds to send its request, and at most 32 requests are read and answered at one time; a further one waits.
- Each message is a 4-byte big-endian length followed by one JSON object of that length. A message over 16 MiB is refused.
- Byte fields (`value`, `passphrase`, `text`) are base64 strings, as Go's JSON encoding writes them.

## Who is calling

For every connection the service asks the kernel for the peer's credentials (`SO_PEERCRED`) and for a handle to the peer's process (`SO_PEERPIDFD`). It reads the program file and the chain of parents from `/proc`, then asks through the handle whether the process still exists. If it does, the number was not reused in between, and the log entry is marked `verified`.

- A caller with another user id is refused, and nothing is read from it: the answer is written and the connection is closed. A client must therefore read the answer even when its request could not be written. Such refusals are written to the log five at a time at most, and then one every 30 seconds; the next entry says how many were left out.
- Nothing the caller says about itself is used for a decision. The optional `claimed` object is copied into the log under its own key.
- The parents are best effort: a caller can detach from whoever started it.

## Request

    {"op": "...", ...}

| `op` | Fields | Needs | Returns |
| --- | --- | --- | --- |
| `status` | | | `status` |
| `init` | `passphrase`, `seal`, `no_recovery`, `new_recovery`, `check` | no vault yet; at least 12 characters; with `"seal": "chip"`, a usable security chip; not from a program an AI tool started | `recovery` with `"seal": "chip"`, unless the request brought `new_recovery` |
| `unlock` | `passphrase` | a vault; for a bound vault, the chip it is bound to | |
| `chip` | | | `chip` |
| `seal` | `passphrase`, and any of `new_passphrase`, `seal`, `no_recovery`, `new_recovery`, `check` | unlocked, and the passphrase again; not from a program an AI tool started | `recovery` when the vault is bound afterwards, unless the request brought `new_recovery` |
| `recover` | `passphrase`, `recovery`, `seal`, `no_recovery`, `new_recovery`, `check` | a bound vault; not from a program an AI tool started | `recovery` when the vault is bound afterwards, unless the request brought `new_recovery` |
| `lock` | | a vault | |
| `add` | `name`, `value`, `shape` | unlocked | `secret` |
| `list` | | a vault | `secrets` |
| `remove` | `name` | unlocked; not from a program an AI tool started | `secret` |
| `bind` | `name`, `binding` (absent clears it), `passphrase` | unlocked, and the passphrase again; not from a program an AI tool started | `secret` |
| `mask-text` | `text`, `shape` | unlocked | `text`, `hits` |
| `lookup-mask` | `mask` | a vault | `secret` |
| `reveal` | `name`, `passphrase` | unlocked, and the passphrase again; not from a program an AI tool started | `value` |
| `log` | `limit` | a vault | `entries` |
| `note` | `note` (`op`, `result`, `reason`) | | |

`note` lets the hook adapter record a decision it made by itself, such as a denied file read. Its entries are logged as `hook:<op>`, with the result `ok`, `refused` or `error`. [INTEGRATIONS.md](INTEGRATIONS.md) says what each `op` means.

`seal` decides what opens the vault from now on. `"seal": "chip"` binds it to the machine's security chip, `"seal": "passphrase"` releases it, and without `seal` the vault keeps what it has; `new_passphrase` replaces the passphrase. Every `seal` gives the vault a new data key and encrypts each secret again. `recover` opens a bound vault with the passphrase and the recovery key, whether it is locked or not, and seals it anew in the same step; `seal` is `"chip"` (this machine's chip) or `"passphrase"`. With `no_recovery` no recovery key is made.

Optional on every request:

    "claimed": {"agent": "claude-code", "event": "PreToolUse", "pid": 123, "exe": "/path"}

## Response

    {"ok": true, ...}
    {"ok": false, "code": "...", "error": "a sentence for a person"}

| `code` | Meaning |
| --- | --- |
| `locked` | The vault is locked |
| `not-initialized` | No vault exists yet |
| `wrong-passphrase` | The passphrase did not open the vault; for `recover`, the passphrase or the recovery key |
| `too-many-tries` | Wrong passphrases came just before, and the service is not looking at another one yet. The message says how many seconds to wait |
| `not-found` | No such secret or mask |
| `refused` | The caller is not allowed: another user, or a program that an AI tool started asking for `init`, `reveal`, `bind`, `remove`, `seal` or `recover` |
| `bad-request` | The request is malformed, or breaks a rule such as a duplicate name |
| `error` | Something failed inside the service. Also: the vault is bound to a security chip that cannot be reached, or to another one; the message says so |

An error message never contains a value.

### Objects

`secret`:

    {"id": "32 hex", "name": "STRIPE_KEY", "mask": "ctag_...", "shape_mask": "...",
     "binding": {...}, "created": "RFC 3339", "updated": "RFC 3339"}

`binding`:

    {"alias": "stripe", "scheme": "https", "host": "api.stripe.com", "methods": ["GET", "POST"],
     "path_prefix": "/v1/", "header": "Authorization", "header_scheme": "Bearer", "allow_private": false}

For a database server, with no methods, path or header:

    {"alias": "db", "scheme": "postgres", "host": "db.example.com:5432", "database": "shop", "user": "app", "tls": "verify"}

`hits`: one object per replacement, `{"id": "...", "mask": "...", "form": "plain"}`. `form` names the encoding in which the secret was found.

`status`:

    {"version": "...", "initialized": true, "locked": false, "secrets": 3, "broker": "127.0.0.1:PORT", "pg_broker": "127.0.0.1:PORT",
     "broker_socket": "/run/user/1000/claimtag/share/broker.sock",
     "gates": [{"name": "anthropic", "url": "http://127.0.0.1:PORT/gate/anthropic", "upstream": "https://api.anthropic.com"}],
     "gate_keys": "vault", "gate_web": "off",
     "memory_lock_failures": 0, "dumpable": false, "seal": "passphrase"}

`seal` is `"passphrase"` or `"chip"`. `broker_socket` is where a container reaches the broker. `gates` are the AI services that requests can go to with the secrets taken out ([GATE.md](GATE.md)). `gate_keys` (`vault` or `any`) and `gate_web` (`on` or `off`) are there when the service was started with these options.

`chip`:

    {"bound": true, "has_recovery": true, "device": "/dev/tpmrm0", "usable": true, "manufacturer": "IFX"}

`usable` says that a TPM 2.0 chip answered and can hold the vault's key; when it is false, `problem` is a sentence that says why. Asking changes nothing in the chip.

## The one message that carries an original to a client

`reveal` is the only response with a `value`. It needs the passphrase in the same request and always writes a log entry with `"received": "original"`. `add` carries an original the other way, from the client to the service.

A recovery key travels once, and by default from the client to the service. The command line makes it (20 bytes from the system's random source), shows it to the owner, and only then sends it as `new_recovery`, in the form it was shown, with the request that seals the vault; the answer then carries no key. Before that it sends the same request with `"check": true`: the service looks at the passphrase, at an old recovery key and at the chip, changes nothing, and says whether the request would be accepted. So a command that fails shows no key, and a key that was shown is never lost because an answer did not arrive. A request that asks for a recovery key and brings none still gets one made by the service, returned once as `recovery`. Either way the key is no original and opens nothing without the passphrase, and it is kept nowhere: not in the vault file, not in the log.

## Audit log

One JSON object per line, appended to `audit.jsonl` (mode `0600`).

    {"time": "...", "op": "mask-text", "result": "ok", "reason": "",
     "caller": {"pid": 1234, "uid": 1000, "gid": 1000, "exe": "/usr/bin/claimtag", "verified": true,
                "parents": [{"pid": 1200, "exe": "/usr/bin/bash"}]},
     "claimed": {"agent": "claude-code"},
     "secret_ids": ["..."], "received": "masked-text",
     "dest": {"alias": "stripe", "host": "api.stripe.com", "method": "POST", "path_prefix": "/v1/", "status": 200}}

| Field | Source | Trust |
| --- | --- | --- |
| `caller.pid`, `uid`, `gid`, `exe` | kernel | certain when `verified` is true |
| `caller.name` | kernel | the short name the system shows for the process, in place of `exe` where the program file could not be read. Weaker than `exe`: a process can give itself another short name |
| `caller.parents` | `/proc` at request time | best effort; each has `pid` and `exe`, or `name` in its place |
| `claimed` | the caller | a claim, never used |
| `received` | the service | `nothing`, `mask`, `masked-text`, `metadata`, `original`, `upstream-response`, or `recovery-key` when the service made a recovery key and returned it |

The log never holds a value, a passphrase, a recovery key, or the text that was masked.

`exe` or `name`, never both. A service can read the program file of its own user's processes only. In the development setup that covers your programs, and `name` shows up for parents that belong to the system, such as the first process. The packaged service runs as a user of its own and can read no program file of yours: there every caller has a `name`, and `claimtag log` shows it in square brackets, as in `[claimtag] (1234)`. A caller of a broker whose process was not found has a user id and nothing else.

`op` is the request's name, with these exceptions. A name the service does not know is logged as `unknown-request`: it is the caller's own text. A request with `"check": true` is logged as `init-check`, `seal-check` or `recover-check`. A request that sealed the vault anew is logged by what it did: `tpm-bind`, `tpm-unbind`, `passphrase-change`, or `seal-again` for a bound vault that was bound again, joined with `+` when one request did two of them, after `init` or `recover` where that is what the request was, and ending in `+recovery-key` when the vault has a recovery key afterwards. So `init+tpm-bind+recovery-key` is a new vault that is bound and has a key.

Text that comes from a caller (`claimed`, and the `op` and `reason` of a `note`) is cut to 200 bytes, and every character in it that is not a visible one is replaced by `?` before it is written. `claimtag log` does the same to every field when it shows the log, because the name of a caller's program is the caller's choice too.

When an entry cannot be written, a response that would carry an original is replaced by an error: no original leaves the vault without its line in the log.

Requests to the broker are logged with `"op": "broker"`, and connections through the PostgreSQL broker with `"op": "pg-broker"`. Their caller comes from the kernel's socket table: the user id is certain, the process is best effort, and `verified` is always false. See `BROKER.md`.

## The packaged service

When `claimtagd` is started with `--owner` or `--owner-file`, it answers that one user instead of the user it runs as. Its socket is then open to every local user (mode 0666), because the owner is a different user from the service. Nothing else changes: the caller's user id still comes from the kernel (`SO_PEERCRED`), a request from anyone but the owner is refused with the code `refused`, and the refusal is written to the log. The broker applies the same owner to its loopback callers.

A client picks the socket in this order: `$CLAIMTAG_HOME/claimtagd.sock` if `CLAIMTAG_HOME` is set; the user's own socket under `$XDG_RUNTIME_DIR/claimtag/` if it exists; `/run/claimtag/claimtagd.sock` if it exists.

The service refuses to start as root, and refuses root as the owner.
