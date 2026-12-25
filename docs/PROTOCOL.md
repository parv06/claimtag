# Local protocol

This page describes every message between `claimtagd` and its clients (the command line, the hook adapter, the MCP server, the browser helper and the editor plugins). The code is in `internal/ipc` and `internal/daemon`.

## Transport

- A Unix stream socket. In development it is `$XDG_RUNTIME_DIR/claimtag/claimtagd.sock`, or `$CLAIMTAG_HOME/claimtagd.sock` when that variable is set. Mode `0600`, in a folder of mode `0700`.
- One request and one response per connection. The client connects, sends, reads, closes.
- Each message is a 4-byte big-endian length followed by one JSON object of that length. A message over 16 MiB is refused.
- Byte fields (`value`, `passphrase`, `text`) are base64 strings, as Go's JSON encoding writes them.

## Who is calling

For every connection the service asks the kernel for the peer's credentials (`SO_PEERCRED`) and for a handle to the peer's process (`SO_PEERPIDFD`). It reads the program file and the chain of parents from `/proc`, then asks through the handle whether the process still exists. If it does, the number was not reused in between, and the log entry is marked `verified`.

- A caller with another user id is refused.
- Nothing the caller says about itself is used for a decision. The optional `claimed` object is copied into the log under its own key.
- The parents are best effort: a caller can detach from whoever started it.

## Request

    {"op": "...", ...}

| `op` | Fields | Needs | Returns |
| --- | --- | --- | --- |
| `status` | | | `status` |
| `init` | `passphrase` | no vault yet; at least 12 characters | |
| `unlock` | `passphrase` | a vault | |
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

`note` lets the hook adapter record a decision it made by itself, such as a denied file read. Its entries are logged as `hook:<op>`.

Optional on every request:

    "claimed": {"agent": "claude-code", "event": "PreToolUse", "pid": 123, "exe": "/path"}

## Response

    {"ok": true, ...}
    {"ok": false, "code": "...", "error": "a sentence for a person"}

| `code` | Meaning |
| --- | --- |
| `locked` | The vault is locked |
| `not-initialized` | No vault exists yet |
| `wrong-passphrase` | The passphrase did not open the vault |
| `too-many-tries` | Wrong passphrases came just before, and the service is not looking at another one yet. The message says how many seconds to wait |
| `not-found` | No such secret or mask |
| `refused` | The caller is not allowed: another user, or a program that an AI tool started asking for `reveal`, `bind` or `remove` |
| `bad-request` | The request is malformed, or breaks a rule such as a duplicate name |
| `error` | Something failed inside the service |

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
     "memory_lock_failures": 0, "dumpable": false}

## The one message that carries an original to a client

`reveal` is the only response with a `value`. It needs the passphrase in the same request and always writes a log entry with `"received": "original"`. `add` carries an original the other way, from the client to the service.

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
| `caller.parents` | `/proc` at request time | best effort |
| `claimed` | the caller | a claim, never used |
| `received` | the service | `nothing`, `mask`, `masked-text`, `metadata`, `original` or `upstream-response` |

The log never holds a value, a passphrase, or the text that was masked.

Requests to the broker are logged with `"op": "broker"`, and connections through the PostgreSQL broker with `"op": "pg-broker"`. Their caller comes from the kernel's socket table: the user id is certain, the process is best effort, and `verified` is always false. See `BROKER.md`.

## The packaged service

When `claimtagd` is started with `--owner` or `--owner-file`, it answers that one user instead of the user it runs as. Its socket is then open to every local user (mode 0666), because the owner is a different user from the service. Nothing else changes: the caller's user id still comes from the kernel (`SO_PEERCRED`), a request from anyone but the owner is refused with the code `refused`, and the refusal is written to the log. The broker applies the same owner to its loopback callers.

A client picks the socket in this order: `$CLAIMTAG_HOME/claimtagd.sock` if `CLAIMTAG_HOME` is set; the user's own socket under `$XDG_RUNTIME_DIR/claimtag/` if it exists; `/run/claimtag/claimtagd.sock` if it exists.

The service refuses to start as root, and refuses root as the owner.
