# <picture><source media="(prefers-color-scheme: dark)" srcset="docs/media/logo-dark.svg"><img src="docs/media/logo.svg" alt="claimtag" width="360"></picture>

Languages: **English** / [Русский](i18n/README.ru.md) / [Беларуская](i18n/README.be.md) / [Қазақша](i18n/README.kk.md) / [Українська](i18n/README.uk.md) / [Polski](i18n/README.pl.md) / [Deutsch](i18n/README.de.md) / [Română](i18n/README.ro.md) / [Eesti](i18n/README.et.md) / [Latviešu](i18n/README.lv.md) / [Lietuvių](i18n/README.lt.md) / [ქართული](i18n/README.ka.md) / [Հայերեն](i18n/README.hy.md) / [Azərbaycanca](i18n/README.az.md) / [Кыргызча](i18n/README.ky.md) / [Тоҷикӣ](i18n/README.tg.md) / [Türkmençe](i18n/README.tk.md) / [O‘zbekcha](i18n/README.uz.md) / [日本語](i18n/README.ja.md) / [Türkçe](i18n/README.tr.md)

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Platforms: Linux, macOS, Windows](https://img.shields.io/badge/platforms-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

**claimtag keeps your real API keys and passwords away from AI tools.**

Your project files hold random **masks** such as `ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3`. The real values, the **originals**, live in a local **vault** on your own machine. An original leaves the vault only for a destination you approved, or when you ask for it yourself with your passphrase.

So when an AI coding tool reads your `.env`, runs `printenv`, pastes your config into its context or commits it to git, it gets masks. A mask opens nothing.

![Screen recording of a terminal. A .env file shows two made-up secrets. After claimtag import .env, the same file holds two masks that begin with ctag_. Then Claude Code is asked to deploy the project. It reads .env and gets the two masks. It tries to open ~/.aws/credentials, and claimtag refuses.](docs/media/demo.gif)
*Two secrets become masks. Claude Code reads the file and gets the masks. When it tries a protected file, claimtag refuses. ([The same as a video](docs/media/demo.mp4))*

Secrets that are not in the vault yet are looked for as well: by hooks in eighteen AI coding tools, by a gate in front of the services of AI models, by a browser extension on chat sites, before each commit and push, and in your editor.

> **Status: early.** Version 0.1, one developer, no outside security review yet. Linux is the tested system; macOS and Windows support is experimental. No tool can promise that nothing leaks, and this one does not: read [What this does not stop](#what-this-does-not-stop) before you rely on it.

## Contents

- [Who it is for](#who-it-is-for)
- [The problem, in one minute](#the-problem-in-one-minute)
- [How it works](#how-it-works)
- [See it in two minutes](#see-it-in-two-minutes)
- [What it looks like](#what-it-looks-like)
- [Install](#install): [Linux](#linux) · [macOS](#macos) · [Windows](#windows) · [Remove it](#remove-it)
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
| **build with AI and are new to security** ("vibe coding" with Claude Code, Codex, Copilot or a tool like them) | keeping your keys out of the AI's reach without you having to learn how secrets leak. You run a few commands once; after that your `.env` holds masks and your app still works. |
| **are a developer who pastes logs and config into chat sites** | masking a secret in the browser as you paste, type, drop or attach it, and asking you about what only looks like one. |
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

![How a key travels, in six steps. The key goes from the file .env into the vault, and a mask comes out. The project, the AI tool, git and a chat see only the mask. Your app sends the mask to the vault. The vault checks who asks and where the request goes, puts the key in and calls the approved service.](docs/media/workflow.png)
*The key goes into the vault, and from there to the service that you approved. Your project, the AI tool, git and a chat get the mask.*

The same in more detail:

1. **Store.** `claimtag add NAME` asks for the value on a hidden prompt and gives it to the vault. The vault encrypts it with a key derived from your passphrase (Argon2id, AES-256-GCM; [docs/CRYPTO.md](docs/CRYPTO.md)) and keeps the unlocked key in memory that is locked out of swap.
2. **Mask.** The vault makes a random mask for the secret. `claimtag mask-file .env` replaces the original in your files with that mask. Nothing in a mask is derived from the secret.
3. **Bind.** `claimtag bind` says where a secret may go: one host, a path prefix, the methods, and the header it travels in. Anything else is refused. It asks for your passphrase again, because a binding is your approval of a destination and no program should be able to give it for you.
4. **Use without reveal.** Your app sends its request, with the mask, to the broker inside the vault. The broker checks who is calling, checks the binding, swaps the mask for the original and makes the HTTPS call itself. Your app never holds the original.
5. **Guard the AI tool.** Hooks look at what the tool is about to do. They refuse a call that opens `~/.ssh`, `~/.aws`, the login file of another program (git, npm, a browser and many more) or a path that you add. They stop a prompt that holds a secret, and mask what a file or a command gives back, where the tool allows it.
6. **Guard what it sends.** `claimtag run --gate` puts a gate between an AI tool and the service of its model. Every text that the tool sends there is searched, and the secrets in it are taken out on the way ([docs/GATE.md](docs/GATE.md)).
7. **Find.** A secret from the vault is found for certain, in clear and through ordinary encodings (base64, hex, URL-encoding and others). One that the vault does not know is judged by its looks: the shapes of [117 kinds of keys](docs/FORMATS.md), and values in a place made for a secret ([docs/DETECTION.md](docs/DETECTION.md)).
8. **Check the caller.** Every request to the vault is checked against the operating system's own answer to "which user is at the other end of this connection". Nothing the caller says about itself is trusted.
9. **Log.** Each request, with the calling program and the result, goes to an audit log. `claimtag log` shows it. The log never holds a value.

Two commands give you an original: `claimtag reveal NAME` prints it, and on Linux `claimtag clipboard copy NAME` hands it to one paste. Both ask for your passphrase again.

![The parts of claimtag on your machine. The service claimtagd holds the broker, the vault, the matcher, the audit log and the gate; in the vault file the originals are encrypted. Your app reaches the broker and an AI tool the gate, over 127.0.0.1. The browser extension goes through claimtag-host; the terminal, git, the editor and the hooks of the AI tool go through the command claimtag; both reach claimtagd over a local socket. Two lines leave the machine: from the broker to approved services, which get the original, and from the gate to AI services, which get masks. With claimtag run --isolated the AI tool is in a container whose only way out is claimtagd.](docs/media/architecture.png)
*The parts of claimtag on your machine, and its two ways out. The broker calls the services that you approved, with the key. The gate passes text on to an AI service, without the secrets that it found.*

[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) explains the parts and the search for secrets, follows one request through the broker and one tool call through a hook, and says where each part is in the code. The same is there as [slides](docs/presentation/claimtag.pdf), also [for PowerPoint](docs/presentation/claimtag.pptx).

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

## What it looks like

**In a chat page.** The browser extension looks at a text before the page gets it.

![Screen recording of two windows. Two lines of a .env file are copied and pasted into the message box of a page. The box gets APP_NAME=shop and, in the place of the payment key, a mask that begins with ctag_. Then a line with a mail password is pasted. claimtag asks first, and after a click on Insert masked the box gets a note, hidden by claimtag, in the place of the password.](docs/media/chat.gif)
*Pasting from a `.env` into a chat page. The vault knows the payment key, so its mask arrives in the box. It does not know the mail password, so claimtag asks first.*

**In an editor.** The plugin marks a secret while you write.

![VS Code with a file config.yml. A mask that begins with ctag_ has no mark. A mail password has a yellow line under it. A payment key has a red line under it and a message that says that its original stands here, that whoever reads this file has it, and that its mask can take its place. The status bar counts two finds.](docs/media/shot-editor.png)
*Red: an original from the vault. Yellow: a value that looks like a secret and that the vault does not know. The message names the secret, never its value.*

| The popup of the extension | The check of the set-up |
| --- | --- |
| ![The popup of claimtag's browser extension, open on a page. It says that the vault is unlocked and that the site is protected. The switch Protect this site is on. Under Last found stand PAYMENT_API_KEY with its mask, and a value that was hidden.](docs/media/shot-popup.png) | ![The output of claimtag doctor. It goes through the vault service, files and folders, the claimtag command, AI tools, this project, browsers and this machine. The last line counts the failures and the warnings.](docs/media/shot-doctor.png) |
| The state of the vault, the switches for this site, and what was found last. | `claimtag doctor` checks what is set up, and says what is missing and how to add it. |

These are the real programs, recorded in a container without a network, with made-up secrets. Only the model of Claude Code is played by a stand-in, and the chat page is a test page. Waiting is cut. The window frames, the pointer, the key hints and the thin lines round secrets and masks were added afterwards.

## Install

Nothing is in a registry or a store yet, so each install below builds from this repository. You need [Go](https://go.dev/dl/) and git: Go 1.27.5 or newer, or an older one from 1.21 on, which fetches that version by itself. None of them asks for admin rights. When the [releases page](https://github.com/parv06/claimtag/releases) has files, you can take those instead ([which one, and how to check it](docs/INSTALL.md#from-a-release)).

### Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # builds into ~/.local/bin
    claimtag service install         # starts the vault at sign-in (systemd), after asking

Ubuntu and Debian can instead use a `.deb` that runs the vault as its own system user, which is the stronger setup and needs `sudo`. See [docs/INSTALL.md](docs/INSTALL.md).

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

### Remove it

Take the hooks out first. Most AI tools stop every prompt when the program behind a hook is gone.

    claimtag agents remove all --user    # the hooks in your AI tools
    claimtag precommit uninstall         # in each repository that has claimtag's hooks
    claimtag service uninstall           # the start at sign-in

The masks in your files stay masks: before the last of these lines, which on Linux and macOS stops the vault, get back what you still need with `claimtag reveal NAME`. Then delete the programs. [docs/INSTALL.md](docs/INSTALL.md) says where everything is, and how to remove the `.deb`.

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

**AI coding tools.** claimtag writes the hooks of each tool for you, shows every change first and asks:

    claimtag agents                      # the supported tools, and which of them are on this machine
    claimtag agents install all --user   # hooks for each of those, in your own settings
    claimtag doctor                      # says whether everything is in place

Codex runs hooks only after you have approved them there with `/hooks`. Supported are Claude Code, Codex, Gemini CLI, Antigravity, Qwen Code, GitHub Copilot, Grok Build (formerly Cursor), Windsurf and Devin, Kiro, Droid, Trae, Crush, Auggie, goose, OpenCode, Kilo Code, Amp, and Cline on the command line. Six of them were run for real with claimtag, with a stand-in for the model: Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code and Cline. What the others get is written after each tool's own documentation and was **not run with the real program**. What a hook may do differs a lot from tool to tool; the table is in [docs/INTEGRATIONS.md](docs/INTEGRATIONS.md).

![Claude Code in a terminal, asked to deploy a project. Its command cat .env gets two masks that begin with ctag_. Its command cat ~/.aws/credentials is stopped, with the message of claimtag that ~/.aws is on the protected list and that it should ask the user if the file is really needed.](docs/media/shot-agent.png)
*Claude Code reads `.env` and gets masks. The command that opens `~/.aws` is refused, and the tool is told why.*

**A gate for what they send.** Tools also make requests that no hook is told of, a side question for example. A gate looks at every request that a tool sends to the service of its model, and takes the secrets out of its text:

    claimtag run --gate -- claude        # the same with codex and gemini

Use it together with the hooks. [docs/GATE.md](docs/GATE.md) has the settings for other tools and for your own programs.

**A container without a network (Linux, with Docker).** This is the strongest set-up. The tool sees one project and nothing else of yours, and its only way out leads through the gate and to the hosts that you bound:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

[docs/ISOLATION.md](docs/ISOLATION.md) says what to prepare, what the tool gets in there, and how to do the same with a virtual machine on other systems.

**Browser.** Build the extension in `extension/` (`npm install && npm run build`, which needs Node.js and Go), load it in Chrome, Edge or Firefox, then let it reach the vault:

    claimtag browser install --extension-id ID        # Chrome, Edge, Brave
    claimtag browser install --browser firefox

It works on the chat sites of the AI services on its list, on any other site after one click ("Protect this site"), and on every site if you turn that on. What the vault knows is replaced by its mask as you paste, type, drop or attach it. About what only looks like a secret it asks you, and needs no vault for that. It also asks about an archive or an Office document with a secret inside, because nothing can be masked there.

**Git and other version control.** `claimtag precommit install` adds three hooks to the repository you are in: for the files of a commit, for its message, and for everything that a push would send. They stop at a secret the vault knows, at the shape of a well-known key, and at a value in a place made for a secret. Every staged file is compared with the vault: also a picture or a database file, a file of any size, and a file that `.claimtagignore` sets aside. `claimtag scan --commits` goes through the history that is there already. Mercurial, Subversion, a server of your own and the [pre-commit](https://pre-commit.com) framework are in [docs/VCS.md](docs/VCS.md).

**Clipboard (Linux).** `claimtag clipboard install` starts a guard each time you sign in to the desktop. When you copy text that holds a secret the vault knows, the clipboard gets the same text with the mask in it. `claimtag clipboard copy NAME` is for the times you do want the original: one paste, then it is gone. It works on X11 and on GNOME under Wayland; [docs/CLIPBOARD.md](docs/CLIPBOARD.md) says what it cannot do.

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
| `claimtag import .env` | Store every secret of a `.env` file and put masks in the file. `--prefix shop_` keeps two projects' names apart |
| `claimtag mask-file FILE…` | Replace known originals in files with masks |
| `claimtag scan [FILE…]` | Report originals and what looks like a secret. Changes nothing |
| `claimtag scan --project` | The same for every file of the project, also inside archives and Office documents. `--staged` checks what `git commit` would record, `--commits` the history of a git repository, `--ai-tools` the settings files AI tools keep. `--json` and `--sarif` for other programs |
| `claimtag precommit install` / `uninstall` | Stop a commit that holds a secret, with hooks of git or Mercurial, and with git also a push |
| `claimtag agents install all --user` / `remove all --user` | Put claimtag's hooks into the AI tools on this machine, or take them out |
| `claimtag doctor` | Check the service, the vault, the hooks of every AI tool and the project, and name the fix for what is wrong |
| `claimtag filter` | Copy standard input to standard output with originals masked |
| `claimtag bind NAME …` | Say where the broker may send a secret |
| `claimtag run -- COMMAND` | Start a command with the broker's addresses in its environment. `--gate` starts an AI tool so that what it sends to its model is cleaned, `--isolated` starts it in a container without a network |
| `claimtag protect PATH…` / `unprotect PATH…` | Add a path that no AI tool may open, or take one off the list. `claimtag protect` alone shows the list |
| `claimtag lock` / `unlock` | Close and open the vault |
| `claimtag passphrase` | Change the passphrase. The vault gets a new key and every secret is encrypted again |
| `claimtag tpm status` / `bind` / `unbind` | Linux: tie the vault to this machine's security chip, so that a copy of the vault file opens nowhere else. `claimtag recover` opens it with the recovery key when the chip is gone |
| `claimtag log` | Who asked for what |
| `claimtag reveal NAME` | Print an original, after the passphrase is entered again |
| `claimtag clipboard watch` | Linux: swap a copied secret for its mask. `clipboard install` starts it at sign-in; `clipboard copy NAME` puts an original on the clipboard for one paste |
| `claimtag service install` / `uninstall` / `status` | Start the vault at sign-in |
| `claimtag lsp` | The language server that an editor starts |
| `claimtag completion bash` / `zsh` | Print a script that completes commands and options in your shell |
| `claimtag-guard check` / `status` / `log` | Linux, as root: the file-open guard's settings, state and record of refused opens |

`claimtag` with no arguments lists every command.

![The output of claimtag log -n 5: a table with the time, the operation, the result, the program, the secret and what the program received. In four lines, claimtag masked a text for Claude Code. In one line, the command that names ~/.aws was refused, and nothing was received.](docs/media/shot-log.png)
*`claimtag log` says which program asked for what, and what it got.*

## What is in the box

| Part | What it does | Where |
| --- | --- | --- |
| `claimtagd` | The vault service, the brokers for HTTP APIs and PostgreSQL, and the gates to AI services | `cmd/claimtagd` |
| `claimtag` | The command line | `cmd/claimtag` |
| AI tool hooks | Refuse calls that open a protected path, stop prompts that hold a secret, mask tool output | `claimtag agents`, `plugins/` |
| Isolated run | Linux, with Docker: an AI tool in a container whose only way out is the gate and the broker | `claimtag run --isolated` |
| MCP server | Lets an AI tool list masks and learn how to call the broker. Read only | `claimtag mcp` |
| Browser extension | Masks secrets as you paste, type, drop or attach them in a web page | `extension/` |
| Editor plugins, language server | Mark an original and what looks like a secret, put the mask in, say what a mask stands for | `editors/`, `claimtag lsp` |
| Version control hooks | Check the files of a commit, its message, and every push | `claimtag precommit` |
| Ignore files | Writes `.aiignore`, `.cursorignore` and the like for key files that cannot be masked | `claimtag ignore sync` |
| Clipboard guard | Linux: swaps a copied secret for its mask | `claimtag clipboard` |
| File-open guard | Linux: an optional root service that refuses a program an AI tool started when it opens a key file | `cmd/claimtag-guard` |
| Test bench | Runs known leak routes against the tool and reports which ones leak | `leak-bench/` |

## Linux, macOS and Windows compared

The design is the same everywhere. How the operating system is asked differs, and so does how much it can promise.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Developed on it and run there by hand | **Yes** | No | No |
| Automated tests run on it | Yes | Yes, on GitHub's machines | The unit tests, on GitHub's machines |
| The caller's user is checked by the system | Yes | Yes | Yes |
| The vault's memory is closed to your other programs | Yes | Debuggers are refused | **No** |
| The vault can run as a separate system user | Yes (`.deb`) | No | No |
| Keys kept out of swap | Yes | Yes | Yes |
| Starts at sign-in through | systemd | launchd | your account's Run key |
| Protected paths in another case (`~/.SSH`) are caught | Not needed | Yes | Yes |
| Passphrase from a script (`--passphrase-fd`) | Yes | Yes | No |
| Gate for AI tools (`claimtag run --gate`) | Yes | Yes, not tried with a real tool | Yes, not tried with a real tool |
| AI tool without a network | In a container (`claimtag run --isolated`, with Docker) | In a virtual machine that you set up, not tried | In a virtual machine that you set up, not tried |
| Clipboard guard | X11, and GNOME under Wayland | No | No |
| File-open guard for key files | Yes (`.deb`, off until turned on) | No | No |
| Vault bound to the security chip (TPM 2.0) | Yes, when you turn it on | No | No |
| Editor plugins | Run in VS Code and IntelliJ IDEA | Expected to work, not run | Expected to work, not run |

On Windows, a program running as you can read the vault's memory while it is unlocked. Lock the vault when you are not using it. The full table, with the system calls behind each row and the file locations, is in [docs/PLATFORMS.md](docs/PLATFORMS.md).

## What this does not stop

Three things stay open in every version of this design. [docs/CHANNELS.md](docs/CHANNELS.md) goes through every way out of your machine and says what is closed and what is not; [docs/THREAT-MODEL.md](docs/THREAT-MODEL.md) has the full list.

1. **A tool that uses a key without seeing it.** The broker puts the original in for any program of yours that sends a valid mask to the bound destination. An AI tool that can run your app, or `curl`, can therefore spend the key at that one destination. It cannot learn the key or send it elsewhere. The log records each use. A database password is the widest case: a tool with the mask can run any statement the bound database user may run.

2. **A disguised secret, where an original is present.** The matcher finds a known secret in clear and through ordinary encodings up to three deep. A program that holds an original can reverse it, split it or encrypt it, and no matcher will know. This is why the design keeps originals out of files in the first place.

3. **Malware with admin rights.** A program with root or administrator rights can read the vault's memory while it is unlocked, replace the programs and record your passphrase. Nothing on the same machine stops that.

Also not stopped:

- **A secret that the vault does not know and that looks like nothing**, such as a password made of plain words in the middle of a sentence. Everything outside the vault is only judged by its looks.
- **A path that a command builds while it runs.** The hook reads a command as a shell would, before it runs. What a script opens it does not see. On Linux the file-open guard closes this for the key files it is told about, when you have turned it on; a job that the tool hands to `cron`, `systemd-run` or a container gets past it.
- **What a tool does not let a hook do.** Grok Build, Windsurf, Kiro, Droid, Trae, Auggie and goose do not let a hook change what a command prints. A file with a secret in it is not opened there, but a secret that a command prints in another way reaches the model. Crush, Auggie and goose let no hook stop a prompt.
- **What no hook is told of**: some side requests of a tool, what a command in Codex prints before it has ended (`claimtag agents install codex --system` closes that), and what an editor adds to a prompt by itself. [docs/INTEGRATIONS.md](docs/INTEGRATIONS.md) has the list for each tool. A [gate](docs/GATE.md) sees all that is sent. A tool that lets you set no address for the service of its model has no gate.
- **A project that switches the hooks off.** Some tools take a setting for that from the project you have just cloned. `claimtag doctor` shows it. `claimtag run --gate`, a container and the hooks for the whole machine (`--system`, for Claude Code and Codex) are out of a project's reach.
- **Pictures and PDFs.** Nothing here reads them. Archives and Office documents are looked into, but not 7z, rar or a file with a password.
- **Desktop apps, and sites the extension has no permission for.**
- **A program running as you**, wherever the vault runs as you too: the development setup on Linux, and every setup on macOS and Windows. It can stop the vault or replace its programs. The Linux `.deb` narrows this with a separate system user. That vault in turn sees less of your programs: it knows them by name and not by file, and cannot tell which of them holds a local port ([docs/INSTALL.md](docs/INSTALL.md), "What the service may do").
- **A secret that already leaked.** If a key was in git history or an old chat before you installed this, change it at its provider. `claimtag scan --commits` looks for such keys in a repository's history.

## How the claims are checked

- `go test -race ./...` and `go test -race -tags e2e ./e2e/` in this repository. The end-to-end tests run the real programs and scan every file and every line of output for an original.
- The test bench in [`leak-bench/`](leak-bench/) runs the leak routes against the tool and reports which ones leak, including the ones that still do. Run it with `cd leak-bench && python3 run.py --tool claimtag`.
- `packaging/test-agents.sh` starts the real Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code and Cline in a container without a network. A stand-in for the model asks them for secrets in every way that is known here, and each request they send is looked at. Each scenario is played without claimtag first, to show that the secret leaves then.
- `packaging/test-isolation.sh` plays a theft from inside the isolated run. `packaging/test-shells.sh` makes random command lines, runs those that the hook allows in real shells, and watches whether a protected file is opened.
- The browser extension has Playwright tests against a real vault. The editor plugins are run inside VS Code and IntelliJ IDEA, and the version control hooks with real git, Git LFS, Mercurial and Subversion.
- `packaging/test-deb.sh` and `packaging/test-units.sh` install, use and remove the `.deb` in a container. The second does it under a real systemd, where the vault runs as its own user, and has the owner, another user and a stand-in AI tool ask it for things.
- Once a week the tests of the matcher and of the mask code are tested themselves: a tool changes the code in small ways and counts how many changes the tests notice ([CONTRIBUTING.md](CONTRIBUTING.md#tests-of-the-tests) has the last count). Every night the matcher and the PostgreSQL broker's reader of SQL are fed odd input for some minutes.

All of the above runs on Linux. On macOS the unit tests and the end-to-end tests are run on GitHub's machines, on Windows the unit tests; [docs/PLATFORMS.md](docs/PLATFORMS.md) keeps what the last run showed and what still fails there. Not checked yet: an outside review; long daily use, on any system; the AI tools other than those six; a real account at an AI service; a real chat site; Firefox and Edge; editors other than those two.

## Questions

**How is this different from other tools?** Several good tools work on the same problem, and some are stronger in places. [docs/COMPARISON.md](docs/COMPARISON.md) names them and says where.

**"If the AI tool can run shell commands, it can get my secrets anyway."**
It can read whatever a shell command can reach, so it depends on where the secret is. Once a secret is in the vault and its mask stands in your files, the original is in no project file, no environment variable, no command line and no log. It is in the vault file, encrypted, and in the memory of the vault service, which on Linux is closed to your other programs ([docs/PLATFORMS.md](docs/PLATFORMS.md) says where that is weaker). `claimtag reveal` asks for the passphrase, which the tool does not have. What a shell command can still reach is a secret the vault was never told about, and a key file that cannot hold a mask, such as `~/.aws/credentials`. The hook refuses a command that names such a file. For one that builds the path while it runs, there is the optional file-open guard on Linux.

**"The tool can still do everything it could do with the real key."**
At the destination you bound, yes: claimtag protects the credential, not the access. A tool that can run your app, or `curl`, can send requests to the one host, the path prefix and the methods that the binding allows, for as long as the vault is unlocked, and each of them is in the log. What it cannot do is take the key along: send it to another host, write it into a commit or a chat, or use it later from somewhere else. A session that went wrong leaves you a log to read, and no key to hunt for. To limit what the key itself may do, give it fewer rights at its provider, and bind the narrowest path your app needs. A path on which the provider hands out new keys would give the tool a key that claimtag has never seen.

**My secrets are in 1Password, Doppler, Infisical, SOPS or pass already.**
Keep them there. Each of these can hand a value to `claimtag add` or `claimtag import -` through a pipe, so that it is never in a file or a variable on the way. The lines are in [docs/RECIPES.md](docs/RECIPES.md).

**How much of other people's code is in it?**
The programs are built from the Go standard library and three modules that the Go project itself maintains: `golang.org/x/crypto`, `golang.org/x/sys` and `golang.org/x/term`. No other code is compiled in. The browser extension, the VS Code plugin and the npm package list no dependency that is installed with them; their build tools are development dependencies with pinned versions. The JetBrains plugin uses what the IDE provides.

**Does claimtag send my secrets or any data anywhere?**
No. There is no telemetry and no account. The vault makes no network call but those that your programs ask it for: to the host you bound a secret to and, when an AI tool is started with a gate, to the service of its model.

**What if I forget the passphrase?**
The secrets in the vault are lost. There is no recovery and no other copy. Keep the originals in your provider's dashboard or a password manager as well. (The recovery key of a chip-bound vault replaces the chip, never the passphrase.)

**What if someone copies my vault file?**
They need your passphrase, and Argon2id makes every guess slow. On Linux you can go further: `claimtag tpm bind` ties the vault to your machine's security chip, and the copy then opens on no other machine, whatever passphrase is tried. See [docs/INSTALL.md](docs/INSTALL.md), "Binding the vault to the security chip".

**Do I have to change my app?**
One thing: the address it calls. The app keeps reading its key from `.env`; that key is now a mask, and the broker's address comes from an environment variable that `claimtag run` sets.

**My app talks to a database, not an HTTP API.**
PostgreSQL has a broker of its own: see [First steps](#first-steps). Other databases are not covered yet. A secret you cannot route through a broker can still be kept out of files and prompts, but your app then needs the original, and wherever an original is, it can leak.

**Can the AI tool just ask the vault for the secret?**
It can ask. Only `reveal` returns an original, and `reveal` needs your passphrase, which the tool does not have. Every request is logged. Never type the passphrase into an AI tool.

**Is a mask safe to commit?**
Yes. It is random and opens nothing without your vault.

## Documents

[ARCHITECTURE](docs/ARCHITECTURE.md) · [Slides](docs/presentation/claimtag.pdf) · [SPEC](docs/SPEC.md) · [CHANNELS](docs/CHANNELS.md) · [THREAT-MODEL](docs/THREAT-MODEL.md) · [DETECTION](docs/DETECTION.md) · [FORMATS](docs/FORMATS.md) · [VCS](docs/VCS.md) · [COMPARISON](docs/COMPARISON.md) · [PLATFORMS](docs/PLATFORMS.md) · [INSTALL](docs/INSTALL.md) · [CRYPTO](docs/CRYPTO.md) · [PROTOCOL](docs/PROTOCOL.md) · [BROKER](docs/BROKER.md) · [CLIPBOARD](docs/CLIPBOARD.md) · [GUARD](docs/GUARD.md) · [INTEGRATIONS](docs/INTEGRATIONS.md) · [GATE](docs/GATE.md) · [ISOLATION](docs/ISOLATION.md) · [EDITORS](docs/EDITORS.md) · [RECIPES](docs/RECIPES.md) · [PERFORMANCE](docs/PERFORMANCE.md) · [RELEASE](docs/RELEASE.md)

## Contributing

Issues and pull requests are welcome, and reports from macOS and Windows machines are especially useful right now. Read [CONTRIBUTING.md](CONTRIBUTING.md) and the [code of conduct](CODE_OF_CONDUCT.md) first. Changes are listed in [CHANGELOG.md](CHANGELOG.md).

## Security

Please report a weakness privately. See [SECURITY.md](SECURITY.md).

## License

MIT. See [LICENSE](LICENSE). [NOTICE](NOTICE) holds the licence of the Go modules that the programs are built with.
