# Install

Linux only. Tested on Ubuntu 24.04.

There are two ways to run the vault. Pick one.

| | Development setup | Packaged install |
| --- | --- | --- |
| The vault runs as | you | its own system user, `claimtag` |
| Started by | you, in a terminal | systemd, at boot |
| Files | under your home folder | `/var/lib/claimtag`, owned by `claimtag`, closed to you |
| A program running as you can | stop the vault, replace its programs | neither; it can only send requests, which are checked and logged |

## Packaged install (Ubuntu and Debian)

    sudo apt install ./claimtag_<version>_amd64.deb

The package:

- installs `claimtag`, `claimtagd` and `claimtag-host` into `/usr/bin`, owned by root;
- creates the system user `claimtag`;
- installs and starts the service `claimtagd.service`;
- writes your login name into `/etc/claimtag/owner`. The vault answers that one user and refuses everyone else.

Then, as yourself:

    claimtag status
    claimtag init            # sets the passphrase
    claimtag add STRIPE_KEY

After a restart of the machine the vault is locked. `claimtag unlock` opens it.

If the install was not run with `sudo` by the person who will use the vault, set the owner by hand:

    echo yourname | sudo tee -a /etc/claimtag/owner
    sudo systemctl restart claimtagd

### What the service may do

The unit file (`/usr/lib/systemd/system/claimtagd.service`) gives the service no capabilities, a read-only view of the system, no access to home folders, and write access to two folders only: `/run/claimtag` (its socket) and `/var/lib/claimtag` (the vault file and the audit log).

Because the service cannot see home folders, the list of protected paths (`claimtag protect`) and every file that `claimtag mask-file` changes are handled by the `claimtag` command, which runs as you.

### Remove

    sudo apt remove claimtag      # keeps the vault, the log and the settings
    sudo apt purge claimtag       # deletes them, and the user claimtag

Before you purge, `claimtag reveal NAME` gives you back any secret you still need. There is no other copy.

## Development setup

    go build -o bin/ ./cmd/...
    bin/claimtagd &
    bin/claimtag init

The socket is under `$XDG_RUNTIME_DIR/claimtag/`, the vault under `~/.local/share/claimtag/`, the log under `~/.local/state/claimtag/`. Set `CLAIMTAG_HOME` to keep all three in one folder.

If both exist, the `claimtag` command talks to your own service, not to the packaged one.

## From npm or PyPI

Both packages carry the same three programs for Linux (x86-64 and arm64) and nothing else. They give you the development setup; neither creates the system user or the service.

    npm install -g claimtag
    pipx install claimtag

## The other parts

| Part | How to install it |
| --- | --- |
| AI tools | `claimtag agents` lists them; `claimtag agents install NAME` shows what it would write and asks. The plugins for Claude Code and Codex are in `/usr/share/claimtag/plugins` (or `plugins/` in the source) |
| Browser extension | Load the package for your browser, then run `claimtag browser install --extension-id ID` (Chrome, Edge, Brave) or `claimtag browser install --browser firefox` |
| VS Code | `code --install-extension claimtag-vscode.vsix` |
| JetBrains IDEs | Settings, Plugins, the gear menu, "Install Plugin from Disk", and pick `claimtag-jetbrains-<version>.zip` |

## Check the install

    claimtag status
    claimtag scan .          # reports originals and strings that look like keys; changes nothing
    claimtag log -n 20
