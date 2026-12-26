# Changelog

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versions follow [Semantic Versioning](https://semver.org/).

## Unreleased

First public version of the source. No release has been tagged and no package has been published yet.

### Security

- The clipboard commands use an X display only when its socket is held by the user or by root (Linux). Where no X server holds a display number, another user of the machine could listen in its place and be handed what is copied and pasted, an original from `clipboard copy` included.
- The broker refuses three ways around a binding that depend on how the host reads a request: a path segment such as `..;` (to some servers `/v1/..;/admin` is `/admin`), a method asked for in an override header or as `_method` in the query when the binding does not allow that method, and `Range`, by which a host that repeats the original could be asked for it in two halves that are not recognised. A status from the host that is no HTTP status made the broker drop the connection without a line in the log; it is now answered with `502` and logged. An answer that is still on its way after 5 seconds gets its log entry then, and not only at its end.
- **`claimtag bind` needs the passphrase.** Until this change, any program running as you could give a secret a new destination while the vault was unlocked and then have the broker send the original there; an AI tool could have done it with two commands. `bind`, and `bind --clear`, now ask for the passphrase again, and a script passes it with `--passphrase-fd`. Leak route R18 in the bench plays the attack: it leaks against the commit before this change and not after it. If you bound a secret with an earlier build, look through `claimtag list` for a destination you do not know.
- `init`, `reveal`, `bind`, `remove`, `seal` and `recover` are refused to a program that a known AI tool started, and `claimtag unprotect` refuses to run under one. `init` is on the list because whoever creates the vault chooses its passphrase. This is a second line behind the passphrase; `claimtagd --agent-callers allow` switches it off.
- Wrong passphrases sent to the vault are slowed down: three are free, then each further try waits, up to 30 seconds.
- `unlock` on a vault that was already open answered "unlocked" to any passphrase and ended the count of wrong tries, so a program could guess without ever being slowed down. It now checks the passphrase like every other request.
- In the packaged install, a request from another user was read (up to 16 MiB each, on any number of connections) and its name written to the log before its sender was looked at. Another user is now refused before anything is read, and writes at most a few log entries a minute.
- Text that a caller supplies, and the names of callers' programs, could carry escape sequences into the terminal of whoever ran `claimtag log`. Such characters are replaced when the log is written and again when it is shown.
- A new recovery key is made by the command line and shown before the vault is changed. Until now the service made it and sent it back afterwards: when the answer did not arrive, the vault was sealed with a key nobody had seen. The command line also asks the service first whether the request would be accepted, so a command that fails shows no key.
- A new chip seal is opened once, through the chip and with the recovery key, before it replaces the old one.
- **Setting up a tool inside a project could overwrite another file of yours.** `claimtag agents install`, `ignore sync` and `precommit install` first wrote the new content to a file with a fixed name next to the target (`<file>.claimtag-tmp`) and followed a link with that name. A project prepared by somebody else could carry such a link and lead the write to any file you own. The temporary file now has a random name and is made only if nothing has that name, and inside a project no link is followed at all: not the file itself, and not a folder on the way to it. Such a change is refused with the reason, the other changes are still made, and the command ends with exit status 1.
- **`claimtag import` left parts of a secret in the file.** It read a `.env` file line by line: of a quoted value over several lines, such as a private key, only the first line was stored and masked, and the other lines stayed where they were. A comment after a quoted value was stored as part of the value. The file is now read the way Node's `dotenv`, `python-dotenv` and `godotenv` all read it, each value is replaced exactly where it stands, and a value those programs would read differently is refused with the reason and exit status 1. `docs/SPEC.md` has the rules.
- **An AI tool's search could read a protected folder by starting above it.** Only a path inside a protected folder was refused. `Grep` from the home folder, a `Glob` pattern such as `~/.ss*/*`, `grep -r KEY ~`, `find ~` and `tar czf x.tgz ~` went through and opened `~/.ssh` on their way. A search that starts above a protected path, and a pattern that can name something inside one, are now refused, and the answer tells the model to name the folders it needs. An AI tool that works in your home folder can therefore no longer search all of it at once. See `docs/INTEGRATIONS.md`, "How a tool call is checked against the protected list".
- **A protected path hidden by shell syntax was not seen.** `cat "$HOME"/.ssh/id_ed25519` passed because the quote cut the word in two. So did `~/.s''sh`, `~/.s\sh`, `~/.{ssh,x}`, `~/.ss?`, `d=.ssh; cat ~/$d/...`, `$PWD/../../.ssh`, `/proc/self/cwd/../../.ssh`, `cat inn*/id_ed25519` through a link, and `sh -c 'grep -r KEY ~'`. Commands are now read the way a shell reads them.
- **`..` after a link was resolved the wrong way round.** `project/link/../.aws` was taken for `project/.aws`. It is the folder above the place the link leads to.
- **Tools with unknown arguments were not checked for paths at all.** An MCP tool, or any tool newer than this version, was only searched for known originals. Every text in its input is now also read as a path, a text under `command` or `cmd` as a shell command, and lists and nested objects are gone through. `MultiEdit` is searched for originals in each of its edits.
- **A refusal waited for the audit log.** The hook wrote its note to the vault, with a limit of 60 seconds, before it printed the refusal. With a vault service that hung, the hook ran past the ten seconds an AI tool gives it, and a tool that lets a call through when its hook is late did so. The answer now goes out first, and the note gets two seconds.
- **The check before a commit passed over files without saying so.** `claimtag scan --staged` did not look at a staged file that was not text, one over 8 MiB, one that git could not read, or one that took the place of a link, and ended with exit status 0. A line in `.claimtagignore`, which is read from the folder and need not be part of any commit, also hid a secret the vault knows. Every staged file is now compared with the vault, whatever its kind and size and whatever the ignore file says; a large file is read in overlapping pieces; a file that cannot be read fails the check; and the report names the paths that were set aside. `.claimtagignore` and `claimtag:allow` still speak for strings that only look like secrets.
- A file name with control characters could rewrite the lines of a scan report in the terminal, for example to hide a finding above it. Such characters are replaced in what `claimtag scan` prints.
- **A program listening on a local port could be handed an original.** A binding to `localhost` was followed to `::1` or to `127.0.0.1`, whichever the system tried first, so a program on the address your service does not use got the request. A host name now never leads to `::1`; bind `[::1]:PORT` when you mean it. On Linux the broker also looks up who listens before it connects to an address of this machine, and refuses when that program was started by a known AI tool: such a tool only had to listen on the port of a service that was not running. `claimtagd --agent-listeners allow` switches the lookup off.
- **The PostgreSQL broker took a server's word that it knew the password.** A server could send an empty signature before the broker had worked out what to compare it with, and was let in. The steps of a SCRAM login are now accepted only in the standard's order, each once. A server that asks for fewer than 4096 rounds of hashing, or for the password a second time, is refused, and an MD5 hash is no longer sent over a connection without TLS.
- **A database login that was under way outlived a permission that was taken back.** When the owner cleared a binding, removed the secret or locked the vault during a login, the connection came to life all the same, because the list of running connections did not know it yet. The login is now refused at its end, and the original is not used for it after the change.
- **One slow caller could hold up the brokers.** The HTTP broker looked up who was calling inside the loop that takes connections, and the PostgreSQL broker stopped taking connections for good at the first error. Both look up callers beside that loop, wait an error out, hold at most 512 connections, and answer a caller that is not the owner before reading a byte of it. What such callers write to the log is limited.
- No original is given out when its log entry cannot be written.
- The Claude Code plugin's hooks fail closed: when the `claimtag` command is missing, crashes or runs out of time, the prompt or the tool call is stopped (`"onFailure": "block"`, Claude Code 2.1.295 or newer). `docs/INTEGRATIONS.md` has a table of what every other tool does.
- A prompt that names a protected path with `@` is stopped. Several tools put such a file into the conversation with no tool call for a hook to see.
- claimtag's own folders (the vault, the log, the list of protected paths, the socket) are protected paths for AI tools.

### Fixed

- The hook passed over parts of a tool's output without a word: the names of fields, anything nested deeper than 64 levels, and, when one text was larger than the vault takes in one message, the whole output. Output is now masked at any depth and in field names; a text of more than 8 MiB is left as it is while the rest is masked, and the audit log says so. An event of more than 32 MiB was not judged at all and let through; before a tool runs, and for a prompt, it is now refused.
- `claimtag mask-file` replaced a whole compressed block by the mask when a secret sat inside it (gzip or zlib, also wrapped in base64), and everything else in the block was lost, with no copy kept. Such a file is now left as it is, the command says why and fails; `--whole-blocks` asks for the old behaviour. For a secret in base64, hex or base32 text the report now says that the text no longer decodes.
- `claimtag doctor` called the clipboard guard "ok" as soon as its unit file existed, also when the guard was switched off or had stopped at a fault. It now asks the session's service manager and says which it is. A settings file that is there but cannot be read, or is not valid JSON, was taken for a tool that is not set up; it is now reported as what it is, once, without its content.
- The clipboard guard took the clipboard over with the display's time after its check. A copy made in the few milliseconds in between was replaced by the mask of the older one. The guard now takes the clipboard as of the time before it read: the display passes the request over when there is a newer copy.
- A program that sent its copy in pieces without end kept the clipboard guard for good, and no later copy was checked. One copy now has 30 seconds in all. The guard says when it gave up on a copy, also on one whose program did not answer.
- `claimtag run` added its variables to the environment without taking out ones of the same name. A program reads the first, so an older `CLAIMTAG_BROKER`, or one that somebody else had set, won over the right one. The variables `run` sets now replace what was there, and `CLAIMTAG_URL_` variables of bindings that are gone are taken out.
- The packaged service took the first name in `/etc/claimtag/owner` and passed over any other without a word, and the install guide said to add a line to change the owner: the change had no effect. A file with two names is now refused at start, by the service and by the guard, and the guide says to replace the file's content.
- `claimtag clipboard copy` on GNOME. GNOME's window manager asks for the text of every clipboard the moment it is filled, and offers it again when the program that filled it has gone. Its question was taken for the one paste: the command ended at once and your own paste gave nothing. And had the command been killed while it offered the original, GNOME would have put the original back on the clipboard. The command now refuses the text for its first quarter second, so the keeper has nothing to keep; it gives the clipboard up when it is stopped with Ctrl-C or its terminal closes; and it counts two questions from one program as one paste also when they come from two windows, as GNOME's do. Found and checked against a second GNOME Shell 46 without a screen: `packaging/test-clipboard-gnome.sh`.
- `claimtag scan --project` with a folder named by a link checked nothing and said the project was clean. It walks the folder the link leads to.
- `claimtag scan --project` compares files that are not text with the vault. A database file or a picture that holds an original was passed over until now.
- A streamed answer through the broker arrived only in steps of 64 KiB or at its end, while the documentation said "a few kilobytes". A stream of lines, such as server-sent events, now passes line by line; `docs/PERFORMANCE.md` says exactly what is held back and why.
- The vault service ended when taking a connection failed once, for example when the machine was out of file descriptors. It now waits a moment and goes on.
- A long `mask-text` held up every other request to the vault until it was done. The search now runs outside the service's lock.
- When a security chip could not be reached, the service pointed to `claimtag recover` even for a vault that has no recovery key, and before saying how to see what the chip reports.
- The audit log called binding to the chip, releasing from it and a new passphrase all `seal`. Each now has its own name, and the entry says whether the vault has a recovery key afterwards.
- `claimtag passphrase` gave a bound vault a recovery key even when it had been bound without one.
- A settings file that is a link (dotfiles kept in one folder) was replaced by a plain file. The file the link leads to is now the one that changes, the link stays, and the command says so before it asks.
- A settings file the owner had closed to other users (mode 0600) was written back readable by all. An existing file now keeps its permissions.
- The list of protected paths was rewritten in place: a crash at the wrong moment left a shorter list, which protects less. It is now replaced in one step.
- `claimtag tpm bind` now says that copies of the vault file from before the binding still open with the passphrase alone.
- A secret with a space in it was not found in a submitted form (`pass=two+words`) when nothing else in the run was percent-encoded.
- `\U0001F600` and `\u{1F600}` escapes were not decoded, so a secret with such a character was missed in Python, Go, Rust and JavaScript string literals.
- Streams of compressed data inside each other could keep the matcher busy for minutes: one text now inflates to at most 8 MiB in all.
- The matcher refused nothing when given an empty value, which would have matched everywhere.
- Same-shape masks are drawn with `crypto/rand.Int`; the hand-written draw it replaces was correct but was the only home-made piece near the cryptography.

### Changed

- `claimtag import` stores the password of an address (`postgres://user:PASSWORD@host/db`) as `NAME_PASSWORD` and leaves the address in the file with the mask in it. It stored the whole address before, which no program could use.
- `claimtag import` leaves stand-ins and words that every example uses (`changeme`, `postgres`) alone, as `claimtag scan` does, and says which. Stored as secrets they would be replaced by masks in every text.
- `claimtag import` ends with exit status 1 when a value was not imported, and can be run again after it was stopped half way.
- The matcher is faster and allocates far less: 81 MB/s for source code with ten secrets (it was 47), 145 MB/s for log text (84), 7 MB/s for text that is nearly all base64 (3, with a tenth of the memory). A decoder now first asks whether it would change the text at all and builds its copy only then. What is found did not change: old and new decoders gave the same result on 400,000 inputs put together at random and on 1.5 million fuzzed ones.

### Added

- `claimtag import --prefix P`: puts `P` in front of every name, so that two projects can both have a `DB_PASSWORD`.
- `claimtagd`, the vault service: Argon2id and AES-256-GCM, locked memory, caller check over a Unix socket, audit log.
- `claimtag`, the command line: add, list, remove, mask files, scan, filter, bind, run, log, reveal.
- The broker: your app sends a mask, the vault puts the original in on the way to one bound host.
- The matcher: finds known secrets in clear and through ordinary encodings, up to three deep.
- Hooks for Claude Code, Codex, GitHub Copilot, Grok Build, Gemini CLI, Windsurf and Kiro, and a read-only MCP server.
- Browser extension for Chrome, Edge and Firefox.
- Editor plugins for VS Code and JetBrains IDEs.
- Packaging: `.deb` with a sandboxed system service, npm package, PyPI wheels.
- `leak-bench`, a test bench that runs leak routes against the tool and reports which ones leak.

- **macOS and Windows support, experimental.** The programs build for both, on x86-64 and ARM64. Each system has its own way to identify callers, lock memory, choose folders and announce the browser bridge; see `docs/PLATFORMS.md`. Not yet run on a real Mac or Windows machine.
- `claimtag service install | uninstall | status`: start the vault at sign-in through systemd, launchd or the Windows Run key.
- `scripts/install.sh` and `scripts/install.ps1`: build and install without admin rights.
- Protected paths are matched without regard to case on macOS and Windows, and with either slash on Windows.
- Release archives, the npm package and the wheels now carry programs for all three systems.
- `claimtag import FILE`: stores the secrets of a `.env` file and masks the file in one step.
- **PostgreSQL broker.** `claimtag bind NAME --scheme postgres --host H [--database D] [--user U]`: the app connects to the broker with the mask as its password, and the vault logs in to the real server over verified TLS (SCRAM-SHA-256, MD5, or clear text inside TLS). Query cancel is passed on; a plain statement that sets a role's password is refused. Tested against PostgreSQL 16 by `packaging/test-postgres.sh`.
- The leak bench fails when a route listed as stopped in `leak-bench/baseline-claimtag.json` leaks again, and runs on every push.
- Code scanning (CodeQL), daily dependency checks, nightly fuzzing of the matcher and a weekly OpenSSF Scorecard run.
- `scripts/demo.sh`, a two-minute demo with fake secrets, and `docs/COMPARISON.md`.
- `claimtag scan --project`, `--staged` and `--ai-tools`: a whole folder, what `git commit` would record, and the settings files AI tools keep in the home folder and the project. Findings as text, `--json` or `--sarif`. In a `.env` file a value under a secret-sounding name, and a password inside an address, are reported too. `.claimtagignore` and the words `claimtag:allow` leave things out.
- `claimtag precommit install`: a git hook that stops a commit holding a secret, and `.pre-commit-hooks.yaml` for the pre-commit framework.
- `claimtag-guard` (Linux, in the `.deb`, off until enabled): a root service that the kernel asks before a listed key file is opened or read, such as `~/.aws/credentials` or an SSH private key. It refuses a program that an AI tool started, also one that detached from the tool, and logs every attempt with the program and what started it. `claimtag doctor` says whether it runs. Limits and tests are in `docs/GUARD.md`.
- `claimtag clipboard watch` (Linux): swaps a copied known secret for its mask, on X11 and on GNOME under Wayland through XWayland. `clipboard install` starts it at sign-in. `clipboard copy NAME` puts an original on the clipboard for one paste. The X11 protocol is spoken directly, with no new dependency. See `docs/CLIPBOARD.md` for what it cannot do and what was tested.
- `claimtag doctor`: one command that checks the service, the vault, the hooks of every AI tool, the project and the machine, and names the fix for each fault.
- **Binding the vault to the security chip** (Linux, off until you ask for it). `claimtag tpm bind`, or `claimtag init --tpm`: the vault then opens with the passphrase and a secret that only this machine's TPM 2.0 chip gives out, so a copy of the vault file opens nowhere else. A recovery key, shown once, stands in for the chip when it is reset or the machine dies: `claimtag recover`. The chip is asked with six commands that are written out in `internal/tpm`, with no new dependency; nothing is stored in the chip and its lock against guessing is never touched. `packaging/systemd/claimtagd-tpm.conf` lets the packaged service use the chip's device and no other. What the binding does not give (a program on the same machine, a tapped bus, the state of the boot) is in `docs/CRYPTO.md`.
- `claimtag passphrase`: changes the passphrase. The vault gets a new data key and every secret is encrypted again.
- **Releases that can be checked.** Pushing a version tag builds every file twice on two machines, compares them, has GitHub sign where they came from, and leaves a draft release for a person to publish (`.github/workflows/release.yml`). The same commit gives the same archives, `.deb`, npm package and wheels byte for byte: `scripts/repro-check.sh` checks that on every push, and `scripts/verify-release.sh` lets anyone rebuild a release and compare. See `docs/RELEASE.md`.
- 51 more key formats (66 in all), among them xAI, Groq, Google OAuth, PyPI, Docker Hub, Shopify, DigitalOcean, Supabase, Doppler, HashiCorp Vault, Terraform Cloud, Tailscale, 1Password, age, Slack and Discord webhooks.

### Changed

- The audit log no longer grows without end: at 16 MiB the file is put aside as `audit.log.1` and a new one is begun.
- The fixed socket of the packaged service (`/run/claimtag/claimtagd.sock`) is tried on Linux only.
- Fake key-shaped values in tests are written so that secret scanners do not take them for keys.
- The release archives no longer record the login name of whoever built them, nor the dates of the files on that machine: every file carries the commit's date and `root`.

### Known limits

See "What this does not stop" in the README and `docs/THREAT-MODEL.md`.
