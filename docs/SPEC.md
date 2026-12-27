# claimtag specification

Status: version 0.1. This describes what is built. Where the code and this text disagree, that is a bug in one of them; the limits are in `THREAT-MODEL.md`.

## 1. Purpose

Project files hold masks. Originals live in one local vault. One leaves it only for a destination that the owner bound it to (inside an HTTPS request, or in the login to a PostgreSQL server over TLS), or when the owner asks for it with the passphrase (`reveal`, `clipboard copy`). Limits are in `THREAT-MODEL.md`.

## 2. Parts and what each may hold

| Part | Program | Holds originals? | State |
| --- | --- | --- | --- |
| Vault service, with the brokers, the gates and the matcher inside it | `claimtagd` | Yes, the only process that does | Built |
| Command line | `claimtag` | Only in transit: `add` (from prompt to socket) and `reveal` (from socket to terminal) | Built |
| Agent adapter | `claimtag hook --agent <name>` | No. It sends text to the vault and gets masked text back | Built |
| MCP server | `claimtag mcp` | No | Built |
| Browser helper | `claimtag-host` | No. It relays text between the extension and the vault | Built |
| Browser extension | `extension/` | No. It carries the search for unknown secrets, and asks the bridge about the ones in the vault | Built |
| Editor plugins | `editors/` | No | Built |
| Language server for editors | `claimtag lsp` | No | Built |
| Clipboard guard (Linux) | `claimtag clipboard watch` | No. It sends copied text to the vault and gets masked text back | Built |
| File-open guard (Linux, optional) | `claimtag-guard` | No. It never reads the files it guards, and it does not talk to the vault | Built |

Rule for every part: a message type that carries an original toward a client exists exactly once (`reveal`). Everything else returns masks, names, ids or status.

## 3. Data model

A **secret record**:

| Field | Meaning | Secret? |
| --- | --- | --- |
| `id` | Random 128-bit identifier, used in the audit log | No |
| `name` | The owner's label, for example `STRIPE_KEY` | No |
| `mask` | `ctag_` form, see section 4 | No |
| `shape_mask` | Optional same-shape form | No |
| `value` | The original | **Yes**, encrypted at rest |
| `binding` | Optional, see below | No |
| `created`, `updated` | Timestamps | No |

A **binding** says where the broker may send the original:

| Field | Example | Rule |
| --- | --- | --- |
| `alias` | `stripe` | First path segment of the broker URL. Lower-case letters, digits, `-` |
| `scheme` | `https` | `https` only, except `http` to a loopback address for tests |
| `host` | `api.stripe.com` | Exact match, with optional port. No wildcard in version 1. A name, an IPv4 address, or `[::1]`; no other IPv6 address so far |
| `methods` | `GET, POST` | Exact list |
| `path_prefix` | `/v1/` | Compared after path cleaning, on a segment boundary |
| `header` | `Authorization` | The header in which the mask arrives and the original leaves |
| `header_scheme` | `Bearer` | Optional prefix inside the header value |

A binding with the scheme `postgres` names a database server instead of an API. It has no methods, path or header, and three fields of its own:

| Field | Example | Rule |
| --- | --- | --- |
| `host` | `db.example.com:5432` | Exact match. The port defaults to 5432 |
| `database` | `shop` | Optional. The only database a connection may open |
| `user` | `app` | Optional. The only user a connection may log in as |
| `tls` | `verify` | `verify` (the default) or `off`; `off` only for a loopback address |

A secret without a binding is never sent anywhere by the broker.

## 4. Masks

- **Standard mask.** `ctag_` followed by 26 characters of lower-case base32 without padding, which is 130 random bits from the system generator **(proposal: the alphabet)**. It holds no name and nothing derived from the secret. Regular expression: `ctag_[a-z2-7]{26}`.
- **Same-shape mask.** Optional, per secret. Same length as the original, and each position drawn at random from the same character class (upper, lower, digit, or the same punctuation character). Nothing but length and classes is taken from the original. Whether a provider prefix such as `sk_test_` may be kept is an open question, because it is derived from the secret.
- A same-shape mask has no `ctag_` prefix, so tools recognise it only by exact lookup in the vault.
- Masks are unique in a vault. A collision at generation is drawn again.
- A same-shape mask is refused when the original has fewer than 128 bits of room in its shape, since it could then be guessed.

## 5. Vault file and cryptography

One file. Summary here; the exact construction is in `docs/CRYPTO.md`.

- A random 256-bit **data key** encrypts each record separately with an authenticated cipher (AES-256-GCM, a random 96-bit nonce for each write). The associated data binds the record to its `id`, the vault's identifier and the format version, so records cannot be swapped between positions or vaults.
- The data key is wrapped by a sealer of `keyseal`. The usual one derives a wrapping key from the passphrase with Argon2id (parameters from RFC 9106, stored in the header) and wraps with the same authenticated cipher.
- Non-secret fields are kept in clear but authenticated, so `list` and `status` data cannot be changed without detection.
- Writes are atomic: write a new file, sync, rename. No backup copy is kept.
- File mode `0600`, folder mode `0700`.

The interface of `keyseal`:

    type Sealer interface {
        Kind() string   // "passphrase-argon2id", or "tpm2+passphrase-argon2id"
        Seal(dataKey, context []byte) (wrapped []byte, err error)
        Unseal(wrapped, context, dst []byte) (dataKey []byte, err error)
    }

`context` is authenticated with the key, so that a wrapped key cannot be moved to another vault. Two sealers exist. The first needs the passphrase. The second (`claimtag tpm bind`, Linux) needs the passphrase and, with it, either a secret that only this machine's TPM 2.0 chip gives out or a recovery key that the owner wrote down; a copy of the vault file then opens on no other machine. `Vault.Rekey` moves a vault from one to the other and changes the passphrase: it makes a new data key and encrypts every secret again. The construction, and what the binding does not give, is in `docs/CRYPTO.md`.

In the daemon: the process is marked non-dumpable, core dumps are disabled and key memory is locked. The data key is dropped after an idle time (lock), after which the passphrase is needed again.

## 6. Local protocol

- Unix stream socket at `$XDG_RUNTIME_DIR/claimtag/claimtagd.sock` in development, mode `0600` inside a `0700` folder.
- Framing: a 4-byte length, then one JSON object. A size limit applies to every message. Written out in `docs/PROTOCOL.md`.
- **Identity.** For every connection the daemon reads the kernel's peer credentials (`SO_PEERCRED`) and a process handle (`SO_PEERPIDFD`), then resolves the program file from `/proc` and confirms through the handle that the process is still the same one. The handle is asked whether its process has ended, which needs no right over the process: the packaged service runs as a user of its own, and every caller belongs to somebody else. A caller that cannot be looked at, because it has ended, has hung up, or is hidden from the service, is turned away before its request is read: with nothing known about it, it would pass for a program that no AI tool started. Nothing the caller says about itself is used. A self-reported label, such as the AI tool's name from a hook, is stored in a separate log field marked as claimed.

| Operation | Returns | Needs |
| --- | --- | --- |
| `status` | Locked or unlocked, counts, the addresses of the brokers, the broker's socket for containers, the gates and the two rules they were started with | Nothing |
| `init` | Result | A new passphrase. Owner only (below) |
| `unlock` / `lock` | Result | Passphrase for `unlock` |
| `seal` / `recover` | Result | The passphrase again; for `recover`, the recovery key too. Owner only. Always logged |
| `add` | `id`, mask | Unlocked |
| `list` | Names, masks, bindings | Nothing secret; works while locked from the clear fields |
| `remove` | Result | Unlocked. Owner only (below) |
| `bind` | Result | Unlocked, and the passphrase again, in the same request. Owner only. Always logged |
| `mask-text` | The text with known originals replaced by masks, and the count | Unlocked |
| `lookup-mask` | Name and binding for a mask | Nothing secret |
| `reveal` | The original | The passphrase again, in the same request. Owner only. Always logged |
| `log` | Audit entries | Nothing secret |

**Why `bind` asks for the passphrase.** A binding is the owner's approval of a destination, and the broker sends the original wherever a binding says. Every program that runs as the owner can reach an unlocked vault. If an unlocked vault were enough to bind, such a program could approve a listener of its own and have the original sent there. The passphrase is the one thing the owner has and those programs do not. Leak route R18 in the bench plays this attack.

**Owner only.** `init`, `reveal`, `bind`, `remove`, `lock`, `seal` and `recover` are also refused, whatever else the request carries, when the calling program or one of its parents is a known AI tool (`internal/identity/agent.go` holds the list of names and paths). The refusal names the tool and is logged. `init` is on the list because creating the vault means choosing its passphrase: a tool that chose it would know the one thing that guards everything after. `lock` is on it because the hooks do not know your secrets while the vault is locked. This is a second line and not the gate: a program that the tool starts detached, or through systemd or cron, has lost its parents, which is why `bind` and `reveal` need the passphrase as well. `claimtagd --agent-callers allow` switches the refusal off, for a machine where every terminal belongs to an AI tool; the passphrase is asked for either way.

**Other users.** In the packaged install the service runs as a user of its own and its socket is open to every local user, so that the owner can reach it. A caller that is not the owner is answered before anything is read from it: its user id comes from the kernel, the refusal is written, and the connection is closed. What it sends is not waited for and its length does not matter. Such refusals reach the log five at a time at most and then one every 30 seconds, each saying how many were left out, so another user cannot push the owner's history out of a log of fixed size.

**Many requests at once.** At most 32 requests are read and answered at one time; one more waits. A caller has 10 seconds to send its request. A text is searched for secrets outside the service's lock, so a long `mask-text` does not hold up `status` or a hook's question. The service does not end when taking a connection fails, as it does for a moment when the machine is out of file descriptors.

**Guessing is slowed down.** Three wrong passphrases in a row are answered as wrong. After that the service does not look at a passphrase, right or wrong, until a wait is over: one second, then twice as long after each further wrong one, up to 30 seconds. The right passphrase ends the count. It applies to `unlock`, `reveal` and `bind` together, is kept in memory only, and matters most for the packaged install, where a program of the owner cannot read the vault file and so can only guess through the socket.

Known weakness, stated on purpose: `mask-text` tells a caller whether a string is a known secret. That confirms a guess but does not produce a secret.

Known weakness, stated on purpose: `lock` needs no passphrase, and a locked vault cannot recognise a secret in text. A program of the owner that has lost its link to the AI tool that started it can therefore still switch the masking of tool output off. Nothing leaves a locked vault; what the lock removes is the second line, for originals that still exist somewhere in clear.

## 7. Command line

| Command | What it does |
| --- | --- |
| `claimtag init` | Creates the vault and sets the passphrase |
| `claimtag add <name>` | Reads the value from a hidden prompt or standard input, never from an argument. Prints the mask |
| `claimtag list` | Names, masks, bindings. Never values |
| `claimtag remove <name>` | Deletes a record |
| `claimtag import <file>` | Reads a `.env` file, offers the values that look like secrets (by name, by key format, or a password inside an address), stores them after a yes and puts a mask where each one stood. Values travel over the socket only. `-` reads the lines from standard input and changes no file. How the file is read: below this table |
| `claimtag mask-file <path>` | Replaces known originals in the file with masks, in place and atomically. No backup that contains an original. A secret inside a compressed block (gzip or zlib, also in base64) is not replaced unless `--whole-blocks` is given, because the mask takes the place of the whole block: the file is left as it is and the command fails. A secret in base64, hex or base32 text is replaced where it stands, and the report says that the text no longer decodes |
| `claimtag scan [file…]` | Reports, and changes nothing: originals the vault knows (in clear and encoded), strings with the shape of a well-known key (`rules/formats.json`), and values in places made for a secret: under a name that says so, in the login of an address, after the password option of a command (`DETECTION.md`). Never prints what it found. What may be a secret and more often is none is counted, and listed with `--possible`. `--personal`, or `CLAIMTAG_PERSONAL=on`, looks for payment cards, bank accounts and identity numbers as well. `--project` walks a folder, `--staged` reads what `git commit` would record from the index, `--changed` reads the files the next commit would hold in a working copy of git, Mercurial or Subversion, `--commits [rev…]` reads every version of a file that commits brought and their messages (with no name: the whole history), `--ai-tools` reads the settings files AI tools keep in the home folder and the project. Hooks call `--message`, `--pushed`, `--received`, `--hg-commit`, `--svn-commit` and `--tortoise-svn` (`VCS.md`). `--json`, `--sarif` (SARIF 2.1.0). Exit status 1 for an original, and for the other two kinds with `--strict` and in every scan of something that is about to be recorded or sent. With no unlocked vault, a scan of named files fails; a scan of a tree goes by the look of things only and says so, unless `--require-vault`. A file that is not text (a NUL in its first 8000 bytes) is searched for shapes of keys and not for names. Archives and Office files are opened in memory, and the files in them are scanned by their own names, `archive.zip!/folder/file` (`DETECTION.md`). A file that `.claimtagignore` or `--exclude` sets aside is compared with the originals only. A file over 8 MiB is read in pieces of 4 MiB that overlap by 256 KiB, four times the longest original. `--staged` reads every added or changed file by its id in the index, also one that takes the place of a link, and fails when one cannot be read; `--project` does not walk a folder that is set aside, and lists a file that is not text and over 8 MiB as skipped. The report names the paths that were set aside, and the files that hold text in a form that is not opened (`not_opened` in `--json`) |
| `claimtag precommit install` | Shows, then writes after a yes, the hooks that check what goes into version control. git: `pre-commit` (the staged files), `commit-msg` (the message) and `pre-push` (every version and message that the other side does not have); `--hooks` chooses among them. Mercurial: `pretxncommit` in `.hg/hgrc`. An existing shell hook keeps its lines and gets its input; a hook in another language is left alone. `--require-vault` makes the hooks fail with a locked vault. `status` shows them, `uninstall` takes the lines out again. See `VCS.md` |
| `claimtag doctor` | Checks the service, the vault's files, the command on PATH, the hook (a self-test in the process, nothing opened and nothing logged), each AI tool's set-up, the project's top-level and AI-tool files, the browser bridge and two kernel settings. Changes nothing. Exit status 1 for a `fail` |
| `claimtag clipboard watch` | Linux. Swaps a copied known secret for its mask on an X11 display (and on GNOME under Wayland, through XWayland). `--primary` also guards the mouse selection. `install`, `uninstall` and `status` manage a systemd user unit. See `CLIPBOARD.md` |
| `claimtag clipboard copy <name>` | Puts an original on the clipboard for one paste, after the passphrase is entered again (the `reveal` request, so the same rules hold). The text is not given in the first quarter second, when a desktop's keeper of the clipboard asks for it. Cleared after that paste, after `--seconds` (30; at most 300), and when the command is told to stop |
| `claimtag reveal <name>` | Asks for the passphrase again, prints the original to the terminal only, and logs it. Refuses when standard output is not a terminal unless a flag says otherwise |
| `claimtag run -- <cmd>` | Starts a command with the broker's addresses in its environment. Addresses are not secrets |
| `claimtag run --gate -- <tool>` | Starts an AI tool whose requests to the service of its model go through a gate. Reads the tool's settings first and refuses to start it when they lead past the gate. `--mask NAME` puts the mask of its key into a variable. Section 9, `GATE.md` |
| `claimtag run --isolated -- <tool>` | Linux, with Docker. The same in a container without a network. `ISOLATION.md` |
| `claimtag log` | Shows the audit log. Entries that follow each other and say the same are one line with their number; `--json` prints each. The log file is limited to 16 MiB: a full file is renamed to end in `.1`, in place of the one before it, and a new one is begun, so at least 16 MiB of history is kept and at most 32 MiB of disk is used |
| `claimtag status` | Vault and broker state. `--gates` lists the gates |
| `claimtag agents` | Lists the AI tools that claimtag has hooks for |
| `claimtag agents install <tool>` | Proposes the plugin or hook setup for an AI tool in a project and shows every change before writing. `--user` does it for all projects of the user, in the tool's settings in the home folder, with the full path of the program; `all --user` for every AI tool found on the machine. `--system` does it for every user of the machine (Claude Code, Codex); without the rights for that it prints the command to run. Only claimtag's own entries in a settings file change |
| `claimtag agents remove <tool>` | Takes claimtag's entries out again, after a yes: from the project, with `--user` from the home folder, with `--system` from the machine's files. `all` for every tool. Refused when an AI tool started it. A session of Claude Code that is running keeps its hooks until it ends |
| `claimtag ignore sync` | Writes the ignore files that AI tools read, after showing the change |
| `claimtag hook --agent <name>` | Agent adapter, section 11. `--event` names the event for tools that do not say it on standard input. `--strict` ends with status 1 when an event could not be looked at, so that the tool stops instead of going on |
| `claimtag lsp [--mask-on-save]` | Language server for editors, on standard input and output: `docs/EDITORS.md` |
| `claimtag mcp` | MCP server, section 12 |
| `claimtag filter` | Copies standard input to standard output with known originals masked. `--request` reads the body of a request to a model instead and prints, as JSON, what has to change in it: section 11 |
| `claimtag bind <name> …` | Says where the broker may send a secret: an alias, a host, and either a path prefix, a header and methods, or a PostgreSQL database with `--scheme postgres`. Asks for the passphrase again and says what it is for. Section 9 |
| `claimtag lock`, `claimtag unlock` | Closes the vault now; opens it with the passphrase |
| `claimtag passphrase` | Changes the passphrase. The vault gets a new key and every record is encrypted again. [CRYPTO.md](CRYPTO.md) says what an old copy of the file still holds |
| `claimtag tpm status`, `bind`, `unbind` | Linux. Ties the vault's key to this machine's security chip, or takes that away. Section 5 |
| `claimtag recover` | Opens a vault whose security chip is gone, reset or replaced, with the recovery key |
| `claimtag protect [path…]`, `claimtag unprotect <path…>` | Shows the paths that no AI tool may open, adds to them, takes registered ones off. `unprotect` also takes a file with the logins of another program off the list, and `protect` puts it back. The three default folders cannot be taken off. Section 11 |
| `claimtag service install` | Shows, then writes after a yes, what starts the vault service at sign-in: a systemd user unit on Linux, a launchd agent on macOS, a value under the user's `Run` key on Windows. `uninstall` and `status` belong to it |
| `claimtag browser install` | Shows, then writes after a yes, the file that lets the browser extension reach `claimtag-host` (on Windows also a registry key). Section 13 |
| `claimtag completion bash`, `zsh` | Prints a script that completes commands and options in the shell. It asks the vault for nothing, so names of secrets are not completed |
| `claimtag version` | The version, and the commit the program was built from |

Passphrases are read from the controlling terminal, not from standard input, so that a pipe cannot supply one by accident.

### How `import` reads a `.env` file

Many programs read `.env` files, and they do not agree on all of it. `import` takes a value only where Node's `dotenv`, `python-dotenv` and `godotenv` (which Docker Compose builds on) read the same thing:

- A value in single or double quotes may run over several lines. All of it is one value, and all of it is replaced by one mask: no line of a private key stays behind.
- What follows a quoted value, or white space and a `#` after an unquoted one, is a comment and stays in the file as it is.
- Inside double quotes `\n` and `\r` are a line feed and a carriage return. Inside single quotes every character stands for itself.
- A value is **not imported**, with the reason printed, when those programs would read it differently: a `#` with no white space before it, a `$` outside single quotes, `${` anywhere, a backslash escape other than `\n` and `\r` in double quotes, a quote that is not closed on its line, text after a closing quote. The original then stays in the file, the command says so and ends with exit status 1. A quote that is left open does not hide the lines after it: they are read as lines.
- Of an address such as `postgres://user:PASSWORD@host/db` the password is the secret. It is stored as `NAME_PASSWORD`, read the way the server reads it (`%40` is `@`), and the address stays in the file with the mask where the password stood. That is the form the broker works with.
- Left alone, and named in the output: a value that is a stand-in (`changeme`, `<your key>`, `${OTHER}`), a word that every example uses (`postgres`, `password`), and a value shorter than 8 characters. `--name` stores one anyway where the vault accepts it.
- A name that is set twice with two values: programs use the last one. Both are stored, the earlier one as `NAME_line<N>`, so that no original stays in the file.
- A name the vault already has for another value is not overwritten. `--prefix shop_` gives this file's values names of their own.
- A line that is no assignment is named by its number.

A shell that sources the file and `docker run --env-file` read by rules of their own (a shell replaces every `$NAME` and drops backslashes; `docker run` keeps the quotes as part of the value). For a file that only those read, store the values with `claimtag add` and put the masks in by hand.

The command can be run again after it was stopped: a value the vault already has is not stored twice, and the file still gets its mask. The file is replaced in one step, keeps its mode, and is not written at all if something else changed it in the meantime.

## 8. Matcher

- Input: a stream of bytes. Output: the same stream with every known original replaced by its mask, and a list of what was replaced (ids and offsets, never values).
- Exact match of each known secret, in these forms: raw; base64 standard and URL-safe, at all three byte alignments, with and without padding, wrapped over lines; hex in both cases, with common separators; URL-encoding; JSON string escapes.
- Streaming: a match that crosses a chunk boundary is still found. Memory use is bounded by the longest encoded form.
- An encoded match is replaced by the mask in clear, not by an encoded mask, so the reader can see that something was masked.
- No minimum length for encoded forms: matching is exact in every form, so a short secret gives no more false alarms encoded than plain. See `docs/PERFORMANCE.md`.
- Also decoded: base32, HTML character references, `\\x` and `\\u` escapes, gzip and zlib inside another encoding, UTF-16, up to three layers deep.
- Originals are held for matching in locked memory outside the Go heap. The reasons are in `docs/PERFORMANCE.md`.
- **Format rules** for unknown secrets live as data in `rules/`. The search in `internal/detect` uses them, and the extension alone where a browser does not run that search.

## 9. Broker

Runs inside `claimtagd`, on `127.0.0.1` at a port chosen at start.

Request: `http://127.0.0.1:<port>/<alias>/<rest>` with the mask in the bound header.

Checks, in order. Any failure is a refusal with a short reason, and is logged:

1. The operating system says which user the caller is, and that user is the vault's owner.
2. The request is made for the broker: it is none for a proxy (`CONNECT`, or a full address in the first line), and its `Host` header is exactly the broker's own address.
3. It does not come from a web page: there is no `Origin` header and no `Sec-Fetch-Site`.
4. The path can be read in one way only. It has no `.` or `..` segment, also not one hidden before a `;`, and no encoded dot, slash or backslash.
5. The vault is unlocked.
6. The alias exists.
7. The method is in the binding's list, and so is a method asked for in its place by an override header or `_method` in the query. The path starts with the binding's prefix.
8. The host is not one that this caller has to reach through its gate (see "Gates").
9. The bound header is there once and holds the mask of that alias's secret, behind the binding's scheme if it has one.
10. The address, the headers and the body hold no original of a secret that is bound to another host, or to none. The first megabyte of a body is read before the host is called; a longer one is searched while it is passed on, and broken off before the original is out.

Then the broker builds the outgoing request to `scheme://host/<rest>`, puts the original in the header, opens the TLS connection itself with the system's certificate store and normal checks, and streams the answer back.

- Redirects are not followed to another host. A redirect answer is passed back to the caller as it is, without the original.
- If the answer contains the original, in headers or body, it is replaced by the mask through the matcher.
- Hop-by-hop headers are dropped, and so are `Range` and `If-Range`. The caller cannot set the outgoing `Host`.
- The upstream address is resolved by the broker. A binding to a public host that resolves to a loopback or private address is refused unless the binding says so.
- A host name is never followed to `::1`; only a binding to `[::1]` goes there.
- Before a connection to an address of this machine, the processes that listen there are looked up (Linux). If one was started by a known AI tool, the request is refused. `claimtagd --agent-listeners allow` switches this off. `BROKER.md`, "Destinations on this machine", has the limits.
- A caller that is not the owner is answered and closed before a byte of it is read. Each broker holds at most 512 connections.

### Gates

Request: `http://127.0.0.1:<port>/gate/<name>/<rest>`. A gate leads to one AI service (`https://api.anthropic.com` and 19 more, others with `claimtagd --gate NAME=URL`) and passes the request on there, with the secrets taken out of its body. The caller is looked at as above. Then, in this order, each a refusal when it fails: the vault is unlocked; no original stands in the address or the headers; a mask in the header of the tool's key belongs to a secret whose binding allows this host, header, path and method; the key is one the rule for keys accepts; the whole body, at most 32 MiB, plain or gzip, can be read; it has nothing that makes the service go out by itself, where the rule for that is on; no attached file holds a secret. `GATE.md` describes what is searched and what is left alone.

| Option of `claimtagd` | Not set | |
| --- | --- | --- |
| `--gate-keys` | A key of the tool's own is taken from this machine, and only one from the vault over the socket | `vault`: only one from the vault. `any`: any key |
| `--gate-web` | A request that has the service go out by itself is passed on from this machine, and refused over the socket | `off`: refused. `on`: passed on |

A binding to a host that has a gate is not served over the socket, and to nobody when one of the two has the strict value: the gate is the way there. `GET /gate` answers with the names of the gates and the aliases of the bindings.

### The socket

`share/broker.sock` beside the vault's socket (`claimtagd --broker-socket PATH`, `off` for none) speaks the same HTTP as the port, for a program in a container without a network. The caller is known from the kernel, as on the vault's own socket, and has to be the owner. The `Host` header may name any loopback address there, since `claimtag run --broker-socket` listens on one inside the container and passes on what comes. The operations of section 6 are not available on it.

### PostgreSQL

A second listener on `127.0.0.1` speaks the PostgreSQL protocol. The app connects with the mask as its password; the mask selects the secret. After the checks (caller's user, protocol version, unlocked vault, known mask, a `postgres` binding, the binding's database and user), the broker connects to the bound server over verified TLS, logs in with the original (SCRAM-SHA-256; MD5 or clear text only inside TLS; each step once and in the standard's order; at least 4096 rounds) and passes the connection through. It passes on requests to cancel a query, refuses plain statements that set a role's password, and closes a connection whose secret is locked, removed or rebound, including one whose login was still under way. Every connection and every refusal is logged with `"op": "pg-broker"`. Details and limits are in `BROKER.md`.

## 10. Audit log

JSON lines, append-only, mode `0600`. One entry per request to the vault, the broker or the hook.

| Field | Source | Trust |
| --- | --- | --- |
| `time`, `op`, `result`, `reason` | Daemon | Certain |
| `caller.pid`, `caller.uid`, `caller.exe` | Kernel | Certain |
| `caller.name` | Kernel | The process's short name, where the program file could not be read (the rule in the packaged install). The process can change it |
| `caller.parents` | `/proc` walk at request time | Best effort |
| `caller.agent` | Hook adapter | Claimed |
| `secret_id` | Vault | Certain |
| `received` | One of `mask`, `original`, `nothing`, `masked-text`, `metadata`, `upstream-response`, `recovery-key` | Certain |
| `dest` | Broker: host, method, path prefix matched. The full path and query are not stored, because they may hold data | Certain |

Never a value, never a passphrase, never a recovery key, never request or response bodies.

Text that a caller supplies (what it says about itself, and a hook's note) is cut to 200 bytes and cleaned of every character that is not a visible one before it is written, and `claimtag log` cleans every field again when it shows the log: an entry cannot start a new line in the terminal, move the cursor or turn the text around. A request name the service does not know is logged as `unknown-request`. Changes of what opens the vault are logged by what they did (`tpm-bind`, `tpm-unbind`, `passphrase-change`, with `+recovery-key` when the vault has a recovery key afterwards); `docs/PROTOCOL.md` has the list. An original is not given out when its entry cannot be written.

## 11. Agent adapter

`claimtag hook --agent <name>` reads one hook event as JSON on standard input and answers in that tool's own format. One internal event model, one small translation per tool.

| Moment | Action |
| --- | --- |
| Before a tool call | Deny a read, or a shell command, that would open a path on the protected list. Default list: `~/.aws`, `~/.ssh`, `~/.config/gcloud`, plus registered paths. A search that starts above a protected path, and a pattern that can name something inside one, are denied too. The files in which other programs keep logins (`~/.netrc`, `~/.git-credentials`, `~/.npmrc`, shell histories, browser profiles and about sixty more, those that exist) are on the list as well; a search that starts above one of these goes on, a copy of the folder it lies in does not, and neither does a command that would print its lines without its name (`grep -rh`, `| cut -d: -f3-`, `| xargs cat`). Shell commands are read as a shell reads them, which is best effort: a path built when the command runs is not seen. The rules are in `docs/INTEGRATIONS.md`, "How a tool call is checked against the protected list" |
| Before a tool call | Deny a call that would write the note that stands for a hidden value (see below) into a file, over the real value |
| Before a tool call, and when a settings file has changed (Claude Code) | Deny what would take claimtag's hooks out of an AI tool's settings, switch them off, or take the program or the vault away. The rules are in `docs/INTEGRATIONS.md`, "What an AI tool may do with its own settings" |
| Prompt submitted | If it holds a known secret, block it and name the mask to use. If it holds what looks like a secret and is not in the vault, block it and name the line and the kind |
| Prompt submitted | Read the files that the tool puts into the conversation by itself: files named with `@`, instruction files, the text of a slash command or skill. Read the output in the session that no hook could mask: of a command typed with `!`, and of a call that failed. Block the prompt if one holds a secret. The list for each tool is in `docs/INTEGRATIONS.md`, "What reaches the model without a tool call" |
| Before the session is summed up, and before each request where a tool shows it | The same, because the conversation is sent |
| Before a request leaves (Claude Code, which shows it to a module) | `claimtag filter --request --agent claude-code` searches the body as a gate does (section 9) and prints `{"length", "edits": [{"start", "end", "text"}], "gates", "warn"}`. Positions count UTF-16 units, as JavaScript does. The module makes the changes. It refuses the request when the program fails, takes longer than 30 seconds, or names a length or places that are not those of the body. `gates` are the addresses of claimtag's gate when the tool runs behind one; what goes there is left to the gate. `warn` is told to the person once |
| After a tool call | Where the tool allows it, replace known secrets in the output with masks, and what looks like a secret and is not in the vault with a note: `[hidden by claimtag: GitHub token (1)]`. A line that comes from a file on the protected list is hidden as a whole, whatever stands in it |
| Session start | Add a short note: `ctag_` strings are masks, originals are not available, APIs are called through the broker |

What looks like a secret is judged by the rules in `docs/DETECTION.md`; only what is likely or certain is hidden. Equal values get the same number, and every copy of a value goes with it, also one in base64 or hexadecimal, and one in another part of the same output. A text with more than 10,000 such values goes as a whole. `claimtag:allow` on a line, or a line in `.claimtagignore` for a file, keeps a guess from being hidden, the second not in a file made for logins, such as `.env`. `CLAIMTAG_HIDE_UNKNOWN=off` in the environment of the AI tool switches the guessing off, unless a project has put it there. None of the three has a say over a secret the vault knows, or over a line of a protected file.

If the vault is locked or not running, the hook still enforces the protected list and still hides what looks like a secret, says once that the vault's own secrets are not recognised, and never fails in a way that stops the AI tool from working. Exact formats come from each tool's official page at M5 and M7, and limits are written in `docs/INTEGRATIONS.md`.

## 12. MCP server

`claimtag mcp`, over standard input and output. Tools: list secrets (names, masks, bindings), explain how to call a bound API through the broker, show status. No tool returns an original, and none changes the vault.

## 13. Browser extension

Chrome, Edge and Firefox, Manifest V3, built with WXT.

- Host access at install: a short list of AI chat sites, kept in one file (`extension/lib/sites.ts`). Each entry is a whole host, because a permission covers no less. A host that is much more than a chat, and where people enter keys that have to work, is not on it.
- Host access after that: "Protect this site" in the popup asks the browser for the one host of the open page, "Protect every site" for all. Both are optional permissions. Where the page scripts run beyond the list follows from what the browser grants (`permissions.getAll`), at every change of it, at every start and after an update; there is no list of the sites that were added. One registration serves both switches and excludes the built-in list, so no page gets the scripts twice.
- After a yes for one site its open pages get the page scripts, too. When a permission is taken away, in the popup or in the browser's settings, the registration goes, and the script in an open page is told to stop.
- What is pasted, dropped, attached or typed (`textarea`, `input`, `contenteditable`, also in a shadow root or a frame) is held back until it was checked. The page then gets an event of the same kind with the checked content. Fields for a password or a number are left alone.
  - Enter, and a click outside a field, wait until a changed text and everything that is on its way into the page has been checked. While a question is open, they do nothing.
  - What the page leaves to the browser, the page script inserts: the plain text or, in a field for formatted text, elements that it makes anew from a short list, with no attribute but the address of a link (`extension/lib/clean-html.ts`). The formatted text of the clipboard is never inserted as it is: the page that it was copied from can put a script in it, and `insertHTML` runs what the browser's own paste takes out.
  - Secrets in the vault: `claimtag-host` answers with places and masks over native messaging, and the text is changed without a question. The text itself is not sent back.
  - What looks like a secret: the search of `docs/DETECTION.md` runs in the extension as WebAssembly (`cmd/claimtag-engine`). The user is asked.
  - When the vault does not answer, or a text is too large for it, the user is asked before anything goes in.
- Popup: whether the open page is protected, asked of the page itself; on or off for the current site; the two switches above; the last items found (names, masks and notes only); the vault's status.
- Sites on the allow list are left alone.
- No remote code, no analytics, no network request of its own.

## 14. Editor plugins

VS Code (TypeScript), then JetBrains (Kotlin, platform module only). Both: mark masks with a hover that names the secret and its binding; warn when a known original is in an open file and offer "Replace with mask"; show the vault's status; run `claimtag ignore sync`. They store no secret and are never sent one. Both start `claimtag lsp` and show what it says, so they mark what only looks like a secret too. A project cannot change their settings, and no shell is used to start the program.

`claimtag lsp` is the same help for every editor that speaks the Language Server Protocol. `docs/EDITORS.md` has what it does and the settings.

## 15. Invariants

Each of these has a test. A release fails if one breaks.

1. No original in any environment variable, argument, log line, error message, test output or audit entry.
2. The vault file contains no original in clear, in any ordinary encoding.
3. A masked file contains no original, and no backup of it exists.
4. The daemon's record of a caller comes from the kernel, whatever the caller sends.
5. The broker sends an original only to the bound host, method and path prefix, over verified TLS. No other original of the vault goes out with it.
6. Only `reveal` returns an original to a client, only with the passphrase, and always with a log entry.
7. Masks carry at least 128 random bits and nothing derived from the secret.
8. No code path makes a network connection except the upstream calls of the brokers and the gates.

## 16. Packaged install

The Debian package runs `claimtagd` as the system user `claimtag`, started by systemd, with its socket at `/run/claimtag/claimtagd.sock` and its vault and log in `/var/lib/claimtag`. The service answers one owner, named in the root-owned file `/etc/claimtag/owner`; every other user is refused and logged. The caller's user id comes from the kernel. A client uses the user's own service if one is running, otherwise the packaged one. Details are in `INSTALL.md`.

A vault that is another user than its callers has no rights over their processes. It knows the caller's user and process number from the kernel, and reads the short name, the start of the command line and the parents of that process, which every user may read; it cannot read which file the process runs, nor which process holds a TCP connection or a listening port. So its log holds a `name` where the development setup holds an `exe`, a broker's caller is known by its user alone, and the check of who listens at a local destination does not work there. `packaging/test-units.sh` runs the vault this way under systemd and tests what is said here.

### File-open guard

The package also installs `claimtag-guard`, a second service that is off until the owner enables it. It runs as root with five capabilities, uses fanotify permission events to be asked before a listed file is opened or read, and refuses a program that an AI tool started. It follows the kernel's process events so that a program which detached from its tool is still refused. It holds no secret, reads none of the files it guards and never talks to the vault; its settings are `/etc/claimtag/guard.conf`, its log `/var/log/claimtag/guard.log` (root and the group `adm`). When it is not running, nothing is refused. `GUARD.md` has the settings, the limits and what was tested.

## 17. Out of scope for version 1

A separate system user for the vault on macOS and Windows (both run the vault as the signed-in user; see `PLATFORMS.md`), a hardware-bound vault key on macOS and Windows, a clipboard guard for macOS, Windows and Wayland desktops other than GNOME, a GNOME Shell extension, a file-open guard for macOS and Windows, publishing to any store, anything paid, a desktop app.
