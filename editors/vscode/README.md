# claimtag for VS Code

Works with the claimtag vault on the same machine.

- **Hover over a mask** (`ctag_…`, or a same-shape mask) to see which secret it stands for and where the vault may send the original.
- **A warning** appears where a secret the vault knows is written in clear in an open file, with the quick fix **Replace with mask**.
- **The status bar** shows whether the vault is unlocked, locked or not running.
- **claimtag: Write the ignore files AI tools read** runs `claimtag ignore sync` for the open folder, and shows the change before anything is written.

The plugin stores no secret and never asks the vault for one. To check an open file it sends the file's text to the vault service on this machine, over its local socket; nothing goes anywhere else. Turn that off with the setting `claimtag.checkOpenFiles`.

Limits: files over 1 MB are not checked; only secrets already in the vault are found; nothing is checked while the vault is locked.

## Build

    npm install
    npm test
    npm run package      # claimtag-vscode.vsix

Install the package with `code --install-extension claimtag-vscode.vsix`.
