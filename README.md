# claimtag

Languages: **English**

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag keeps your real API keys and passwords away from AI tools.**

Your project files hold random **masks** such as `ctag_k3v9x2m7q4w8z1b6n5c0d2f7g9`. The real values, the **originals**, live in a local **vault** on your own machine. An original leaves the vault only inside an HTTPS request to a destination you approved, or when you ask for it yourself with your passphrase.

So when an AI coding tool reads your `.env`, runs `printenv`, pastes your config into its context or commits it to git, it gets masks. A mask opens nothing.

> **Status: early.** Version 0.1, one developer, no outside security review yet. Linux is the tested system; macOS and Windows support is experimental. Read [What this does not stop](#what-this-does-not-stop) before you rely on it.

## Contents

- [Who it is for](#who-it-is-for)
- [The problem, in one minute](#the-problem-in-one-minute)
- [How it works](#how-it-works)
- [See it in two minutes](#see-it-in-two-minutes)
- [Install](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows)
- [First steps](#first-steps)
- [Connect your tools](#connect-your-tools)
- [Everyday commands](#everyday-commands)
- [What is in the box](#what-is-in-the-box)
- [Linux, macOS and Windows compared](#linux-macos-and-windows-compared)
- [What this does not stop](#what-this-does-not-stop)
- [How the claims are checked](#how-the-claims-are-checked)
- [Questions](#questions)

## Who it is for

| If you… | claimtag helps by… |
| --- | --- |
| **build with AI and are new to security** ("vibe coding" with Claude Code, Codex, Copilot, Cursor-style tools) | keeping your keys out of the AI's reach without you having to learn how secrets leak. You run a few commands once; after that your `.env` holds masks and your app still works. |
| **are a developer who pastes logs and config into chat sites** | masking a known secret in the browser as you paste, type or drop it into a web page. |
| **work in a team or on client projects** | making a committed or shared config file harmless: a mask in git, in a screenshot or in a ticket opens nothing. |
| **maintain an open-source project** | letting you run AI tools in a repository without your own publish tokens sitting in files those tools read. |
| **care about what your tools did** | keeping a log of which program asked the vault for what, and what it received. The log never holds a secret. |

You do not need to know cryptography or change your code much. The one change to an app is the address it calls: the vault's local broker in place of the provider.

## The problem, in one minute

An AI coding tool works by reading your files and running commands. Your keys are in those files and in the environment of those commands. So the keys end up in the tool's context, and from there they can go to the model provider, into a log, into a commit, or into the hands of whatever text told the tool what to do next.

Telling the tool "do not read `.env`" helps a little. It does not help when the tool runs `cat`, `grep`, `printenv` or your test suite.

claimtag takes the other road: **the key is not there to be read.**

What this protects is **the credential, not the access**. A tool that can run your app can still make your app's calls at the one destination you approved, and the log shows each of them. It cannot read the key, keep it, or take it anywhere else.

## How it works

    .env file            STRIPE_KEY=ctag_k3v9…            (a mask)
          │
    your app  ──►  http://127.0.0.1:PORT/stripe/v1/charges   Authorization: Bearer ctag_k3v9…
                          │
                    claimtagd (the vault)   checks the mask and the binding,
                          │                 puts the original in
                          ▼
                    https://api.stripe.com/v1/charges        Authorization: Bearer sk_live_…

The core logic, step by step:

1. **Store.** `claimtag add NAME` asks for the value on a hidden prompt and gives it to the vault. The vault encrypts it with a key derived from your passphrase (Argon2id, AES-256-GCM; [docs/CRYPTO.md](docs/CRYPTO.md)) and keeps the unlocked key in memory that is locked out of swap.
2. **Mask.** The vault makes a random mask for the secret. `claimtag mask-file .env` replaces the original in your files with that mask. Nothing in a mask is derived from the secret.
3. **Bind.** `claimtag bind` says where a secret may go: one host, a path prefix, and the header it travels in. Anything else is refused. It asks for your passphrase again, because a binding is your approval of a destination and no program should be able to give it for you.
4. **Use without reveal.** Your app sends its request, with the mask, to the broker inside the vault. The broker checks who is calling, checks the binding, swaps the mask for the original and makes the HTTPS call itself. Your app never holds the original.
5. **Guard the AI tool.** Hooks for each AI tool deny reads of protected folders (`~/.ssh`, `~/.aws` and those you add), stop a prompt that holds a known secret, and mask tool output where the tool allows it. The matcher finds a known secret in clear and through ordinary encodings (base64, hex, URL-encoding and others).
6. **Check the caller.** Every request to the vault is checked against the operating system's own answer to "which user is at the other end of this connection". Nothing the caller says about itself is trusted.
7. **Log.** Each request, with the calling program and the result, goes to an audit log. `claimtag log` shows it. The log holds names and masks, never values.

The only command that shows you an original is `claimtag reveal NAME`, and it asks for your passphrase again.

## See it in two minutes

With Go installed, this runs a demo with fake secrets in a throwaway folder and touches nothing of yours:

    git clone https://github.com/parv06/claimtag.git && cd claimtag
    go build -o bin/ ./cmd/... && scripts/demo.sh

The part that matters:

    $ cat .env
    APP_NAME=shop
    PAYMENT_API_KEY=FAKE-payment-key-of-the-demo-shop
    DB_PASSWORD=FAKE-demo-db-password-77e1

    $ claimtag import .env --yes
      PAYMENT_API_KEY is stored. Its mask is ctag_lfm5ppy2tsdde45g7wbbwpbe2j
      DB_PASSWORD is stored. Its mask is ctag_xy72fwbzk4qpqmqfncu75gebfd

    $ cat .env
    APP_NAME=shop
    PAYMENT_API_KEY=ctag_lfm5ppy2tsdde45g7wbbwpbe2j
    DB_PASSWORD=ctag_xy72fwbzk4qpqmqfncu75gebfd

An AI tool that reads this file, a commit that includes it, or a paste into a chat now carries only masks.

## Install

No package has been published yet, so each install builds from this repository. You need [Go](https://go.dev/dl/) and git: Go 1.27.5 or newer, or an older one from 1.21 on, which fetches that version by itself. None of the installs asks for admin rights.

### Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # builds into ~/.local/bin
    claimtag service install         # starts the vault at sign-in (systemd), after asking

Ubuntu and Debian can instead use a `.deb` that runs the vault as its own system user, which is the stronger setup. See [docs/INSTALL.md](docs/INSTALL.md).

### macOS

    brew install go git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # builds into ~/.local/bin
    export PATH="$HOME/.local/bin:$PATH"      # put this line in ~/.zshrc
    claimtag service install         # starts the vault at sign-in (launchd), after asking

### Windows

In PowerShell, on Windows 11 or a recent Windows 10:

    winget install GoLang.Go Git.Git
    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

Open a new terminal, then:

    claimtag service install         # starts the vault at sign-in, after asking

**macOS and Windows are experimental.** Their tests are run on Mac and Windows machines at GitHub, and [docs/PLATFORMS.md](docs/PLATFORMS.md) says what the last run showed. No person has used claimtag there day to day yet. Some protections are weaker there; the [comparison](#linux-macos-and-windows-compared) says which.

## First steps

The same on every system:

    claimtag init                    # create the vault, choose a passphrase
    claimtag import .env             # stores the secrets of the file and puts masks in it

Or one secret at a time:

    claimtag add STRIPE_KEY          # the value is asked for, hidden; never an argument
    claimtag mask-file .env          # your file now holds the mask

Say where the original may go, and run your app through the broker. `bind` asks for your passphrase, and has to be typed in a terminal of your own: the vault refuses it from a command that an AI tool runs.

    claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    claimtag run -- npm start        # the app finds the broker's address in CLAIMTAG_URL_STRIPE

In the app, call `CLAIMTAG_URL_STRIPE` in place of `https://api.stripe.com` and keep sending the key from `.env` as before. The key it sends is now the mask.

The same works for a PostgreSQL password:

    claimtag bind DB_PASSWORD --alias db --scheme postgres --host db.example.com --database shop --user app
    claimtag run -- npm start        # the app finds the broker in CLAIMTAG_PGHOST and CLAIMTAG_PGPORT

The app connects to that address in place of `db.example.com`, with the mask as its password. The vault logs in to the real server over verified TLS. [docs/BROKER.md](docs/BROKER.md) has the checks and the limits of both.

After you sign out or restart, the vault is locked. `claimtag unlock` opens it.

## Connect your tools

**AI coding tools.** claimtag writes each tool's hook file for you, shows it first and asks:

    claimtag agents                  # lists the supported tools
    claimtag agents install claude-code

Supported: Claude Code, Codex, GitHub Copilot, Grok Build, Gemini CLI, Windsurf, Kiro. What a hook may do differs a lot from tool to tool; the table is in [docs/INTEGRATIONS.md](docs/INTEGRATIONS.md).

**Browser.** Build the extension in `extension/` (`npm install && npm run build`), load it in Chrome, Edge or Firefox, then let it reach the vault:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

**Git.** `claimtag precommit install` adds a hook to the repository you are in. It runs `claimtag scan --staged` before every commit and stops one that holds a secret the vault knows, a string with the shape of a well-known key (66 kinds, from AWS to xAI), or a secret-looking value in a `.env` file. Every staged file is compared with the vault: also a picture or a database file, a file of any size, and a file that `.claimtagignore` sets aside. For the [pre-commit](https://pre-commit.com) framework the repository carries a `.pre-commit-hooks.yaml` with the hook `claimtag-scan`.

**Clipboard (Linux).** `claimtag clipboard install` starts a guard each time you sign in to the desktop. When you copy text that holds a secret the vault knows, the clipboard is taken over with the same text, masked. `claimtag clipboard copy NAME` is for the times you do want the original: one paste, then it is gone. It works on X11 and on GNOME under Wayland; [docs/CLIPBOARD.md](docs/CLIPBOARD.md) says what it cannot do.

**Key files that cannot be masked (Linux, optional).** `~/.aws/credentials` and SSH private keys have to hold the real thing. The `.deb` installs `claimtag-guard`, a small root service that is off until you turn it on. The kernel asks it before such a file is opened, and it refuses a program that an AI tool started, whatever the command looked like:

    sudo claimtag-guard check                      # says what the settings cover; changes nothing
    sudo systemctl enable --now claimtag-guard

It also stops your AI tool from running `aws`, `gcloud` or `gh` with your stored login, which is why it is your decision. [docs/GUARD.md](docs/GUARD.md) lists what it stops and what gets around it.

**Editors.** Plugins for VS Code and JetBrains IDEs are in `editors/`, and `claimtag lsp` is a language server for Neovim, Vim, Helix, Emacs, Sublime Text, Kate and others ([docs/EDITORS.md](docs/EDITORS.md)). They mark originals and what looks like a secret while you write, put the mask in with one click, or a new secret into the vault, and say what a mask stands for. The two plugins can put the masks in on every save.

## Everyday commands

| Command | What it does |
| --- | --- |
| `claimtag status` | Is the vault running, is it unlocked |
| `claimtag add NAME` / `remove NAME` / `list` | Manage secrets. `list` shows names and masks, never values |
| `claimtag import .env` | Store every secret of a `.env` file and put masks in the file, in one step. A value that programs would read in different ways is refused with the reason; `--prefix shop_` keeps two projects' names apart |
| `claimtag mask-file FILE…` | Replace known originals in files with masks. A secret inside a compressed block stops it with an error, unless `--whole-blocks` says to put the mask in place of the whole block |
| `claimtag scan [FILE…]` | Report originals and strings that look like keys. Changes nothing |
| `claimtag scan --project` | The same for every text file of the project. `--staged` checks what `git commit` would record, `--ai-tools` the settings files AI tools keep. `--json` and `--sarif` for other programs |
| `claimtag precommit install` | Add a git hook that stops a commit holding a secret |
| `claimtag doctor` | Check the service, the vault, the hooks of every AI tool and the project, and name the fix for what is wrong |
| `claimtag filter` | Copy standard input to standard output with originals masked |
| `claimtag bind NAME …` | Say where the broker may send a secret |
| `claimtag run -- COMMAND` | Start a command with the broker's addresses in its environment |
| `claimtag protect PATH…` / `unprotect PATH…` | Add folders no AI tool may open, or take them off the list |
| `claimtag lock` / `unlock` | Close and open the vault |
| `claimtag passphrase` | Change the passphrase. The vault gets a new key and every secret is encrypted again |
| `claimtag tpm status` / `bind` / `unbind` | Linux: tie the vault to this machine's security chip, so that a copy of the vault file opens nowhere else. `claimtag recover` opens it with the recovery key when the chip is gone |
| `claimtag log` | Who asked for what |
| `claimtag reveal NAME` | Print an original, after the passphrase is entered again |
| `claimtag clipboard watch` | Linux: swap a copied secret for its mask. `clipboard install` starts it at sign-in; `clipboard copy NAME` puts an original on the clipboard for one paste |
| `claimtag service install` / `uninstall` / `status` | Start the vault at sign-in |
| `claimtag completion bash` / `zsh` | Print a script that completes commands and options in your shell |
| `claimtag-guard check` / `status` / `log` | Linux, as root: the file-open guard's settings, state and record of refused opens |

`claimtag` with no arguments lists every command.

## What is in the box

| Part | What it does | Where |
| --- | --- | --- |
| `claimtagd` | The vault service, the broker for HTTP APIs and the broker for PostgreSQL | `cmd/claimtagd` |
| `claimtag` | The command line | `cmd/claimtag` |
| AI tool hooks | Deny reads of protected paths, stop prompts that hold a secret, mask tool output | `plugins/`, `claimtag agents` |
| MCP server | Lets an AI tool list masks and learn how to call the broker. Read only | `claimtag mcp` |
| Browser extension | Masks secrets as you paste, type or drop them into a web page | `extension/` |
| Editor plugins | Hover on a mask, a warning on an original, a quick fix | `editors/` |
| Ignore files | Writes `.aiignore`, `.cursorignore` and the like for key files that cannot be masked | `claimtag ignore sync` |
| Clipboard guard | Linux: swaps a copied secret for its mask, on X11 and on GNOME under Wayland ([docs/CLIPBOARD.md](docs/CLIPBOARD.md)) | `claimtag clipboard` |
| File-open guard | Linux: an optional root service that refuses a program an AI tool started when it opens a key file such as `~/.aws/credentials` ([docs/GUARD.md](docs/GUARD.md)) | `cmd/claimtag-guard` |
| Test bench | Runs known leak routes against the tool and reports which ones leak | `leak-bench/` |

## Linux, macOS and Windows compared

The design is the same everywhere. How the operating system is asked differs, and so does how much it can promise.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Used by a person day to day | **Yes** | Not yet | Not yet |
| Automated tests run on it | Yes | Yes, on GitHub's machines | The unit tests, on GitHub's machines |
| The caller's user is checked by the system | Yes | Yes | Yes |
| The vault's memory is closed to your other programs | Yes | Debuggers are refused | **No** |
| The vault can run as a separate system user | Yes (`.deb`) | No | No |
| Keys kept out of swap | Yes | Yes | Yes |
| Starts at sign-in through | systemd | launchd | your account's Run key |
| Protected paths in another case (`~/.SSH`) are caught | Not needed | Yes | Yes |
| Passphrase from a script (`--passphrase-fd`) | Yes | Yes | No |
| Clipboard guard | X11, and GNOME under Wayland | No | No |
| File-open guard for key files | Yes (`.deb`, off until turned on) | No | No |
| Vault bound to the security chip (TPM 2.0) | Yes, when you turn it on | No | No |
| VS Code plugin reaches the vault | Yes | Expected, not run | Expected, not run |

On Windows, a program running as you can read the vault's memory while it is unlocked. Lock the vault when you are not using it. The full table, with the system calls behind each row and the file locations, is in [docs/PLATFORMS.md](docs/PLATFORMS.md).

## What this does not stop

Three things stay open in every version of this design. The full list, with the partly stopped routes, is in [docs/THREAT-MODEL.md](docs/THREAT-MODEL.md).

1. **A tool that uses a key without seeing it.** The broker puts the original in for any program of yours that sends a valid mask to the bound destination. An AI tool that can run your app, or `curl`, can therefore spend the key at that one destination. It cannot learn the key or send it elsewhere. The log records each use. A database password is the widest case: a tool with the mask can run any statement the bound database user may run.

2. **A disguised secret, where an original is present.** The matcher finds a known secret in clear and through ordinary encodings up to three deep. A program that holds an original can reverse it, split it or encrypt it, and no matcher will know. This is why the design keeps originals out of files in the first place.

3. **Malware with admin rights.** A program with root or administrator rights can read the vault's memory while it is unlocked, replace the programs and record your passphrase. Nothing on the same machine stops that.

Also not stopped:

- **Secrets the vault was never told about.** Only key formats of well-known providers are recognised, and those only as a warning.
- **Shell commands an AI tool runs.** The hook reads the command's text. A path built at run time gets past it. On Linux the file-open guard closes this for the key files it is told about, when you have turned it on; a job the tool hands to `cron`, `systemd-run` or a container still gets through.
- **Tools that do not let a hook change output** (Grok Build, Windsurf, Kiro). A file with a secret in it is not opened there, but a secret that a command prints in another way reaches the model.
- **Routes that no hook is told of:** `/btw` in Claude Code, what a command in Codex prints before it has ended, and what an editor adds to a prompt by itself. A [gate](docs/GATE.md) sees all that is sent (`claimtag run --gate -- codex`), and `claimtag agents install codex --system` closes the second. [docs/INTEGRATIONS.md](docs/INTEGRATIONS.md) has the list for each tool.
- **Images, PDFs and archives** in the browser, sites the extension has no permission for, and desktop apps.
- **A program running as you**, wherever the vault runs as you too: the development setup on Linux, and every setup on macOS and Windows. It can stop the vault or replace its programs. The Linux `.deb` narrows this with a separate system user. That vault in turn sees less of your programs: it knows them by name and not by file, and cannot tell which of them holds a local port ([docs/INSTALL.md](docs/INSTALL.md), "What the service may do").
- **A secret that already leaked.** If a key was in git history or an old chat before you installed this, change it at its provider.

## How the claims are checked

- `go test -race ./...` and `go test -race -tags e2e ./e2e/` in this repository. The end-to-end tests run the real programs and scan every file and every line of output for an original.
- The test bench in [`leak-bench/`](leak-bench/) runs the leak routes against the tool and reports which ones leak, including the ones that still do. Run it with `cd leak-bench && python3 run.py --tool claimtag`.
- The browser extension has Playwright tests against a real vault; the editor plugins have their own tests.
- `packaging/test-deb.sh` installs, uses, removes and purges the `.deb` in a throwaway container. `packaging/test-units.sh` does it under a real systemd: the vault runs as its own user there, as on your machine, and the owner, another user and a stand-in AI tool each ask it for things, through the socket and through the broker.
- Once a week the tests of the matcher and of the mask code are tested themselves: a tool changes the code in small ways and counts how many changes the tests notice. The last count was 93 of 100; [CONTRIBUTING.md](CONTRIBUTING.md#tests-of-the-tests) says what the others were. Every night the matcher and the PostgreSQL broker's reader of SQL are fed odd input for some minutes.

All of the above runs on Linux. On macOS the unit tests and the end-to-end tests are run on GitHub's machines, on Windows the unit tests; [docs/PLATFORMS.md](docs/PLATFORMS.md) keeps what the last run showed and what still fails there. Not checked yet: an outside review; a person using it on macOS or Windows; the AI tools themselves (the hook formats were tested against events written after each tool's documentation, not against the running tools, except that Claude Code's plugin validator passes); and Firefox and Edge.

## Questions

**How is this different from other tools?** Several good tools work on the same problem, and some are stronger in places. [docs/COMPARISON.md](docs/COMPARISON.md) names them and says where.

**"If the AI tool can run shell commands, it can get my secrets anyway."**
It can read whatever a shell command can reach, so the answer depends on where the secret is. With claimtag an original is in none of the places a command reads without your passphrase: not in a project file, not in an environment variable, not in a command line, not in the log. It is in the vault file, encrypted, and in the memory of the vault service, which on Linux is closed to your other programs ([docs/PLATFORMS.md](docs/PLATFORMS.md) says where that is weaker). `claimtag reveal` asks for the passphrase, which the tool does not have. What a shell command can still reach is a secret the vault was never told about, and a key file that cannot hold a mask, such as `~/.aws/credentials`. The hook refuses a command that names such a file. A command that builds the path while it runs gets past the hook; the optional file-open guard on Linux is there for that case.

**"The tool can still do everything it could do with the real key."**
At the destination you bound, yes, and that is the limit of this design: claimtag protects the credential, not the access. A tool that can run your app, or `curl`, can send requests through the broker to the one host, the path prefix and the methods the binding allows, for as long as the vault is unlocked, and every one of them is in the log. What it cannot do is take the key along: send it to another host, write it into a commit, a file or a chat, or use it later from somewhere else. A session that went wrong leaves you a log to read, and no key to hunt for in every place it may have been copied to. To limit what the key itself may do, give it fewer rights at its provider, and bind the narrowest path your app needs. A path on which the provider hands out new keys would give the tool a key that claimtag has never seen.

**My secrets are in 1Password, Doppler, Infisical, SOPS or pass already.**
Keep them there. Each of these can hand a value to `claimtag add` or `claimtag import -` through a pipe, so that it is never in a file or a variable on the way. The lines are in [docs/RECIPES.md](docs/RECIPES.md).

**How much of other people's code is in it?**
The three programs are built from the Go standard library and three modules that the Go project itself maintains: `golang.org/x/crypto`, `golang.org/x/sys` and `golang.org/x/term`. No other code is compiled in. The browser extension, the VS Code plugin and the npm package list no dependency that is installed with them; their build tools are development dependencies with pinned versions. The JetBrains plugin uses what the IDE provides.

**Does claimtag send my secrets or any data anywhere?**
No. There is no telemetry and no account. The only network call the vault makes is the one your app asked for, to the host you bound the secret to.

**What if I forget the passphrase?**
The secrets in the vault are lost. There is no recovery and no other copy. Keep the originals in your provider's dashboard or a password manager as well. (The recovery key of a chip-bound vault replaces the chip, never the passphrase.)

**What if someone copies my vault file?**
They need your passphrase, and Argon2id makes every guess slow. On Linux you can go further: `claimtag tpm bind` ties the vault to your machine's security chip, and the copy then opens on no other machine, whatever passphrase is tried. See [docs/INSTALL.md](docs/INSTALL.md), "Binding the vault to the security chip".

**Do I have to change my app?**
One thing: the address it calls. The app keeps reading its key from `.env`; that key is now a mask, and the broker's address comes from an environment variable that `claimtag run` sets.

**My app talks to a database, not an HTTP API.**
For PostgreSQL there is a second broker: `claimtag bind NAME --scheme postgres --host db.example.com`, and your app connects to the broker's address with the mask as its password ([docs/BROKER.md](docs/BROKER.md)). Other databases are not covered yet. A secret you cannot route through a broker can still be kept out of files and prompts, but your app then needs the original, and wherever an original is, it can leak.

**Can the AI tool just ask the vault for the secret?**
It can ask. Only `reveal` returns an original, and `reveal` needs your passphrase, which the tool does not have. Every request is logged. Never type the passphrase into an AI tool.

**Is a mask safe to commit?**
Yes. It is random and opens nothing without your vault.

## Documents

[SPEC](docs/SPEC.md) · [THREAT-MODEL](docs/THREAT-MODEL.md) · [DETECTION](docs/DETECTION.md) · [VCS](docs/VCS.md) · [COMPARISON](docs/COMPARISON.md) · [PLATFORMS](docs/PLATFORMS.md) · [INSTALL](docs/INSTALL.md) · [CRYPTO](docs/CRYPTO.md) · [PROTOCOL](docs/PROTOCOL.md) · [BROKER](docs/BROKER.md) · [CLIPBOARD](docs/CLIPBOARD.md) · [GUARD](docs/GUARD.md) · [INTEGRATIONS](docs/INTEGRATIONS.md) · [RECIPES](docs/RECIPES.md) · [PERFORMANCE](docs/PERFORMANCE.md) · [RELEASE](docs/RELEASE.md)

## Contributing

Issues and pull requests are welcome, and reports from macOS and Windows machines are especially useful right now. Read [CONTRIBUTING.md](CONTRIBUTING.md) and the [code of conduct](CODE_OF_CONDUCT.md) first. Changes are listed in [CHANGELOG.md](CHANGELOG.md).

## Security

Please report a weakness privately. See [SECURITY.md](SECURITY.md).

## License

MIT. See [LICENSE](LICENSE). [NOTICE](NOTICE) holds the licence of the Go modules that the programs are built with.
