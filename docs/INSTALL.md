# Install

claimtag runs on Linux, macOS and Windows. Linux is the tested system. **macOS and Windows support is experimental**: its tests run on Mac and Windows machines at GitHub, and no person has used it there day to day yet. [PLATFORMS.md](PLATFORMS.md) says what differs, what is weaker and what the last runs showed.

Nothing is in a registry or a store yet, so the installs below build from the source. You need [Go](https://go.dev/dl/) and git: Go 1.27.5 or newer, or an older one from 1.21 on, which fetches that version by itself. When the [releases page](https://github.com/parv06/claimtag/releases) has files, you can take those instead: see [From a release](#from-a-release).

| System | Install | Starts at sign-in through |
| --- | --- | --- |
| Linux | `scripts/install.sh`, or the `.deb` for a separate system user | systemd |
| macOS | `scripts/install.sh` | launchd |
| Windows | `scripts\install.ps1` | the Run key of your account |

## Linux

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # builds and installs into ~/.local/bin, no sudo
    claimtag service install         # shows a systemd user unit, asks, then starts the vault
    claimtag init                    # sets the passphrase

If `~/.local/bin` is not on your `PATH`, the script tells you the line to add.

This is the "development setup" of the table below: the vault runs as you. For the stronger setup, where the vault runs as its own system user, build and install the `.deb` (next section).

## macOS

Install Go and git first, for example with Homebrew: `brew install go git`.

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    scripts/install.sh               # builds and installs into ~/.local/bin, no sudo
    export PATH="$HOME/.local/bin:$PATH"     # add this line to ~/.zshrc to keep it
    claimtag service install         # shows a launchd agent, asks, then starts the vault
    claimtag init                    # sets the passphrase

The vault's files are in `~/Library/Application Support/claimtag/`, its log in `~/Library/Logs/claimtag/`. [Remove claimtag](#remove-claimtag) says how to take it away again.

## Windows

Windows 10 (a recent build) or Windows 11. Install Go and git first, for example: `winget install GoLang.Go Git.Git`. Then, in PowerShell:

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    powershell -ExecutionPolicy Bypass -File scripts\install.ps1

The script builds the programs into `%LOCALAPPDATA%\Programs\claimtag` and adds that folder to your own `PATH`. It asks for no admin rights. Open a **new** terminal, then:

    claimtag service install         # shows a registry value, asks, then starts the vault
    claimtag init                    # sets the passphrase

The vault's files are in `%LOCALAPPDATA%\claimtag\`. On Windows the passphrase is always typed at the console; `--passphrase-fd` does not work there. [Remove claimtag](#remove-claimtag) says how to take it away again.

## After the install, on every system

    claimtag add STRIPE_KEY          # the value is asked for, hidden; it is never an argument
    claimtag mask-file .env          # the file now holds masks
    claimtag agents                  # the AI tools that claimtag can guard, and which of them are here
    claimtag agents install all --user               # hooks for each of them, in your own settings
    claimtag agents install claude-code --system     # Claude Code and Codex: for every user of this machine instead
    claimtag doctor                  # is everything in place?

After you sign out or restart, the vault is locked. `claimtag unlock` opens it.

### Completion in the shell

`claimtag completion bash` and `claimtag completion zsh` print a script that completes the commands and their options when you press Tab. The `.deb` installs both. Otherwise:

    # bash, with the bash-completion package installed
    mkdir -p ~/.local/share/bash-completion/completions
    claimtag completion bash > ~/.local/share/bash-completion/completions/claimtag

    # zsh: one line in ~/.zshrc, after compinit
    source <(claimtag completion zsh)

The scripts complete commands and options only. They never ask the vault for anything, so the names of your secrets are not completed.

## Two ways to run the vault on Linux

| | Development setup | Packaged install |
| --- | --- | --- |
| The vault runs as | you | its own system user, `claimtag` |
| Started by | you, or `claimtag service install` | systemd, at boot |
| Files | under your home folder | `/var/lib/claimtag`, owned by `claimtag`, closed to you |
| A program running as you can | stop the vault, replace its programs | neither; it can only send requests, which are checked and logged |
| Available on | Linux, macOS, Windows | Linux only |

## Packaged install (Ubuntu and Debian)

Build the package (this needs [GoReleaser](https://goreleaser.com)), then install it:

    goreleaser release --snapshot --clean
    sudo apt install ./dist/claimtag_<version>_amd64.deb

The package:

- installs `claimtag`, `claimtagd`, `claimtag-host` and `claimtag-guard` into `/usr/bin`, owned by root;
- creates the system user `claimtag`;
- installs and starts the service `claimtagd.service`;
- writes your login name into `/etc/claimtag/owner`. The vault answers that one user and refuses everyone else;
- puts `/etc/claimtag/service.conf` there, for options of the service. None is set (see below);
- installs the file-open guard, `claimtag-guard.service`, and leaves it **off** (see below).

Then, as yourself:

    claimtag status
    claimtag init            # sets the passphrase
    claimtag add STRIPE_KEY

After a restart of the machine the vault is locked. `claimtag unlock` opens it.

If the install was not run with `sudo` by the person who will use the vault, or the owner is to be another user, set the owner by hand. The file holds one name:

    echo yourname | sudo tee /etc/claimtag/owner
    sudo systemctl restart claimtagd

A file that names two users is refused when the service starts, with a message that says so. The vault never picks between them.

### Options of the service

The service reads its options from `/etc/claimtag/service.conf`, which only root may change: a program that runs as you must not be able to open a way out of its own. A broker that keeps its port, for example, is what an address in an AI tool's settings needs ([GATE.md](GATE.md)):

    OPTIONS="--broker 127.0.0.1:7777"

`claimtagd --help` lists them all. They hold from the next start: `sudo systemctl restart claimtagd`, and then `claimtag unlock`.

### What the service may do

The unit file (`/usr/lib/systemd/system/claimtagd.service`) gives the service no capabilities, a read-only view of the system, no access to home folders, and write access to two folders only: `/run/claimtag` (its sockets) and `/var/lib/claimtag` (the vault file and the audit log).

Because the service cannot see home folders, the list of protected paths (`claimtag protect`) and every file that `claimtag mask-file` changes are handled by the `claimtag` command, which runs as you.

The service has no rights over your processes either, and that shows in three places:

- **The log names a program by its short name.** The kernel lets one user read the short name of another user's process (what `ps` shows in its last column) and the start of its command line, but not which file it runs. `claimtag log` shows such a caller in square brackets, as in `[python3] (4312)`. A process can give itself another short name, so read it as a hint. In the development setup the log holds the program file's full path.
- **Which AI tool started a caller** is worked out from the same two things, the short names and the command lines of the caller and its parents. That is enough for the tools on the list, and it is tested in this install.
- **The brokers know a user, not a program.** A request to a broker comes over TCP. Whose connection it is can be read for every user; which process holds it, only for the service's own user. The log shows such a caller as `? (user 1000)`. For the same reason the check of who listens at a destination on this machine ([BROKER.md](BROKER.md), "Destinations on this machine") finds nothing in this install: a binding to `127.0.0.1` reaches whichever program holds the port.

A system that hides other users' processes (`/proc` mounted with `hidepid`) does not get in the way of this install: systemd gives the service a `/proc` of its own, and the package's test checks that the vault still sees its callers there. It matters only where `claimtagd` is started as a separate user by other means. Such a vault sees nothing of a caller, turns every request away and says why. Put its user into the group that may see all processes (the one named in the mount's `gid=` option) and start it again.

### The file-open guard (optional)

`~/.aws/credentials`, SSH private keys and the like cannot be masked. The guard is a second service, run as root, that the kernel asks before such a file is opened. It refuses a program that an AI tool started and lets every other program through.

    sudo claimtag-guard check                      # reads /etc/claimtag/guard.conf, says what it covers, changes nothing
    sudo systemctl enable --now claimtag-guard
    claimtag-guard status
    sudo claimtag-guard log --denied               # what was refused, and to which program

To try it without refusing anything, write `mode observe` into `/etc/claimtag/guard.conf` first. To turn it off: `sudo systemctl disable --now claimtag-guard`.

Know before you turn it on: an AI tool can then no longer run `aws`, `gcloud`, `kubectl` or `gh` with your stored login, and `git push` over SSH works for it only with a key loaded in an `ssh-agent`. The guard stops what a tool starts itself, not a job the tool hands to `cron`, `systemd-run` or a container. [GUARD.md](GUARD.md) has the settings and every limit.

### Binding the vault to the security chip (optional, Linux)

By default the vault file opens with the passphrase alone, on any machine. Bound to the machine's TPM 2.0 chip, it opens only with the passphrase **and** this chip: a copy of the file (a backup, a synced folder, a stolen disk) opens nowhere else.

    claimtag tpm status      # is there a chip, and may the vault service use it
    claimtag tpm bind        # asks for the passphrase and shows a recovery key, once
    claimtag tpm unbind      # back to the passphrase alone

`claimtag init --tpm` makes a new vault that is bound from the start.

**Write the recovery key down on paper** and keep it away from this machine. It is 36 letters and digits in nine groups. `claimtag tpm bind` first checks the passphrase and the chip, then shows the key and waits until you type `yes`, and only then changes the vault: a command that fails shows no key, and closing the terminal before you answer leaves the vault as it was. When the chip is reset or replaced, the mainboard dies, or you move the vault file to another machine:

    claimtag recover         # asks for the passphrase and the recovery key

That opens the vault and binds it to the chip of the machine it is on now, with a new recovery key (`--passphrase-only` leaves it unbound). The recovery key stands in for the chip, not for the passphrase: it opens nothing alone. A vault that was bound with `--no-recovery-key` is lost when the chip is.

**Copies made before binding.** A copy of the vault file from before `claimtag tpm bind` (a backup, a synced folder) still opens with the passphrase alone, on any machine. Delete such copies, or give the vault a new passphrase with `claimtag passphrase`: the old copies then open only with the old one.

The vault service must be allowed to open the chip's device, `/dev/tpmrm0`, which belongs to root and the group `tss`.

- **Packaged install.** The service sees no device at all until you say so:

      sudo mkdir -p /etc/systemd/system/claimtagd.service.d
      sudo cp /usr/share/claimtag/systemd/claimtagd-tpm.conf /etc/systemd/system/claimtagd.service.d/tpm.conf
      sudo systemctl daemon-reload && sudo systemctl restart claimtagd

  The file lets the service use that one device and adds it to the group `tss`. Unlock again afterwards.
- **Development setup.** The vault runs as you, so you must be in the group `tss`: `sudo usermod -aG tss "$USER"`, then sign out and in. Know what that means: every program of yours may then use the chip.

What this does and does not give is in [CRYPTO.md](CRYPTO.md), "Binding to the security chip". In short: it stops a copied vault file. It does not stop a program that runs on this machine as root or as the vault's user, and it does not tie the vault to what was booted. `claimtag passphrase` changes the passphrase, bound or not.

### Remove

    claimtag agents remove all --user    # each user who set up hooks for AI tools
    sudo apt remove claimtag             # keeps the vault, the log and the settings
    sudo apt purge claimtag              # deletes them, and the user claimtag

Before you purge, `claimtag reveal NAME` gives you back any secret you still need. There is no other copy. Hooks in a project, the hooks in repositories, the clipboard guard and the browser's bridge are yours and not the package's: [Remove claimtag](#remove-claimtag) has them.

## Development setup, by hand

    go build -o bin/ ./cmd/...
    bin/claimtagd &
    bin/claimtag init

On Linux the socket is under `$XDG_RUNTIME_DIR/claimtag/`, the vault under `~/.local/share/claimtag/`, the log under `~/.local/state/claimtag/`. The folders on macOS and Windows are listed in [PLATFORMS.md](PLATFORMS.md). Set `CLAIMTAG_HOME` to keep everything in one folder.

If both exist, the `claimtag` command talks to your own service, not to the packaged one.

## From a release

The [releases page](https://github.com/parv06/claimtag/releases) is where ready-made files appear, once a release has been made. They save you the build, and they were built by this repository's release workflow at GitHub, not on somebody's computer. Check that before you use one. With the [GitHub command line](https://cli.github.com), for the release `v0.1.0` on a Linux computer with an x86-64 processor:

    gh release download v0.1.0 --repo parv06/claimtag --pattern 'claimtag_*_linux_amd64.tar.gz' --pattern SHA256SUMS
    sha256sum --check --ignore-missing SHA256SUMS        # macOS: shasum -a 256 --check --ignore-missing SHA256SUMS
    gh attestation verify claimtag_*_linux_amd64.tar.gz --repo parv06/claimtag

The second line says that the file arrived as it is listed, the third that GitHub built it from this repository.

| For | File | Then |
| --- | --- | --- |
| Ubuntu, Debian | `claimtag_<version>_amd64.deb` | `sudo apt install ./claimtag_<version>_amd64.deb`. This is the [packaged install](#packaged-install-ubuntu-and-debian), with a system user for the vault |
| Linux, macOS | `claimtag_<version>_linux_….tar.gz`, `claimtag_<version>_darwin_….tar.gz` | Unpack it and put `claimtag`, `claimtagd` and `claimtag-host` into a folder on your `PATH`, such as `~/.local/bin` |
| Windows | `claimtag_<version>_windows_….zip` | Unpack it and put the three programs into `%LOCALAPPDATA%\Programs\claimtag`, and that folder on your `PATH` |
| Any of them, with npm or pipx | `claimtag-<version>.tgz`, `claimtag-<version>-….whl` | `npm install -g ./claimtag-<version>.tgz` or `pipx install ./claimtag-<version>-….whl` |
| Chrome, Edge, Brave | `claimtag-extension-<version>-chrome.zip`, `…-edge.zip` | Unpack it, open the browser's page for extensions, turn on developer mode, "Load unpacked" |
| Firefox | `claimtag-extension-<version>-firefox.zip` | `about:debugging`, "This Firefox", "Load Temporary Add-on". Firefox forgets it when it is closed, because Mozilla has not signed it |
| VS Code | `claimtag-vscode-<version>.vsix` | `code --install-extension claimtag-vscode-<version>.vsix` |
| JetBrains IDEs | `claimtag-jetbrains-<version>.zip` | Settings, Plugins, the gear menu, "Install Plugin from Disk" |

`arm64` in a name is for ARM processors, among them the Macs with an Apple chip; `amd64` is for all others. The programs carry no signature of Apple or Microsoft, so macOS and Windows may stop one that a browser downloaded until you allow it. That has not been tried: building from the source avoids the question.

Then go on with `claimtag service install` and `claimtag init`, as after a build.

## From npm or PyPI

Neither package has been published yet. When they are, both will carry the same three programs for Linux, macOS and Windows (x86-64 and ARM64) and nothing else. They give you the development setup; neither creates the system user or the service.

    npm install -g claimtag
    pipx install claimtag
    claimtag service install

## The other parts

| Part | How to install it |
| --- | --- |
| AI tools | `claimtag agents` lists them; `claimtag agents install all --user` sets up each one that is on this machine, and `install NAME` a single one. Every change is shown first, and you are asked. With `--system` the hooks of Claude Code or Codex hold for every user, in a file that belongs to root: claimtag shows it and prints the command to run. Take that file away before you remove claimtag by hand, or Claude Code stops every prompt; removing the `.deb` does it for you ([docs/INTEGRATIONS.md](INTEGRATIONS.md), "Hooks for every user of a machine"). The plugins for Claude Code and Codex are in `/usr/share/claimtag/plugins` (or `plugins/` in the source) |
| Browser extension | Build it (`npm install && npm run build` in `extension/`, with [Node.js](https://nodejs.org) and Go), load it into your browser, then run `claimtag browser install --extension-id ID` (Chrome, Edge, Brave) or `claimtag browser install --browser firefox` |
| VS Code | `code --install-extension claimtag-vscode.vsix` |
| JetBrains IDEs | Settings, Plugins, the gear menu, "Install Plugin from Disk", and pick `claimtag-jetbrains-<version>.zip` |

## Remove claimtag

Take the hooks out before the programs go. Most AI tools stop every prompt when the program behind a hook is gone. Type these lines yourself: claimtag refuses most of them to an AI tool.

    claimtag reveal NAME                 # first: every original you still need. The masks in your files stay masks
    claimtag agents remove all --user    # the hooks in your AI tools
    claimtag agents remove all           # in each project that has hooks of its own
    claimtag agents remove all --system  # if you set some up for the whole machine: prints the line for sudo
    claimtag precommit uninstall         # in each repository that has claimtag's hooks
    claimtag clipboard uninstall         # the clipboard guard, on Linux
    claimtag service uninstall           # the start at sign-in. On Linux and macOS it also stops the vault

A plugin goes with the tool's own command: `claude plugin uninstall claimtag@claimtag`. The extension and the editor plugins are removed in the browser and in the editor. `claimtag doctor`, run before the last line, shows whether a hook is left.

For the `.deb`, `sudo apt remove claimtag` or `purge` does the rest ([Remove](#remove)). For the other installs these are the files to delete:

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| The programs, `claimtag` and what begins with that name | `~/.local/bin` | `~/.local/bin` | `%LOCALAPPDATA%\Programs\claimtag`, and that folder in your `PATH`. End `claimtagd` in Task Manager first |
| **The vault, with every original** | `~/.local/share/claimtag` | `~/Library/Application Support/claimtag` | `%LOCALAPPDATA%\claimtag` |
| The log | `~/.local/state/claimtag` | `~/Library/Logs/claimtag` | beside the vault |
| The list of protected paths | `~/.config/claimtag` | beside the vault | `%APPDATA%\claimtag` |
| The bridge for the browser, `io.claimtag.host.json` | `NativeMessagingHosts` in the browser's folder below `~/.config`; for Firefox `~/.mozilla/native-messaging-hosts` | the same below `~/Library/Application Support` | the key `io.claimtag.host` under the browser's `NativeMessagingHosts` in `HKEY_CURRENT_USER\Software` |
| What AI tools kept in the isolated run | `~/.local/share/claimtag-isolated`, and in Docker the image `node:22-bookworm` | | |

A deleted vault cannot be brought back: claimtag keeps no copy of it. The blocks that `claimtag ignore sync` wrote into a project's ignore files stay; they do no harm, and you can take them out by hand.

## Check the install

    claimtag doctor           # checks the service, the vault, each AI tool's hooks and this project
    claimtag status
    claimtag scan --project   # reports originals and strings that look like keys; changes nothing
    claimtag log -n 20

`doctor` changes nothing. Each line is `ok`, `info`, `warn` or `fail`, and a line that needs something done names the command under it. It exits with an error only for a `fail`: something that is meant to protect you and does not work, such as a `claimtag` command the hooks cannot find or an original written in the project.

To guard the clipboard (Linux, X11 and GNOME under Wayland):

    claimtag clipboard install   # shows the systemd user unit, asks, then starts the guard at each sign-in
    claimtag clipboard status

A copied secret is then swapped for its mask a moment after the copy. `claimtag clipboard copy NAME` puts an original on the clipboard for one paste when you need one. `CLIPBOARD.md` has the limits.

To check what goes into version control:

    claimtag precommit install   # shows the hooks, asks, then writes them

In a git repository this sets up three hooks: one for the files of a commit, one for its message, and one for a push, which reads every commit that is about to leave. In a Mercurial repository it sets up one. For Subversion, for a server, and for what gets around a hook, see `VCS.md`.

A file can be set aside with a `.claimtagignore` at the top of the repository (one glob per line, a name ending in `/` is a folder), and one line with the words `claimtag:allow` on it. Both speak for strings that only look like secrets. An original the vault knows is reported all the same: in a file that is set aside, on a line that is allowed, and in a file that is not text, such as a picture or a database file.

- With a locked vault, or none, the hooks know no original. They still stop a commit for the shape of a key or a value in a place made for a secret (`DETECTION.md`), and print that originals were not looked for. With `claimtag precommit install --require-vault` they fail in that case.
- `.claimtagignore` is read from the folder as it is, not from the commit. The report names the staged paths that it set aside, so a line that somebody added is seen there, and it can hide a shape but never a known original.
- `--no-verify` skips every hook. Whoever can run that can commit and push anything.
- A staged file that git cannot read fails the check. The scan does not call a file clean that it did not read.
