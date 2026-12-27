# claimtag for VS Code

Finds secrets in open files while you write, and puts masks in their place. Works with the claimtag vault on the same machine.

- **An error at a value** (red): the original of a secret from your vault stands there, in clear or in an encoding such as base64. The quick fix **Replace with the mask of NAME** puts its mask there.
- **A warning at a value** (yellow): it looks like a secret, and the vault does not know it. The quick fix **Put it into the vault as NAME, and its mask here** stores it and replaces every copy in the file.
- **The pointer on a mask** (`ctag_…`, or a mask in the shape of a key) shows which secret it stands for and where the vault may send the original.
- **The status bar** shows whether the vault is open, locked or not running.
- **claimtag: Replace every known secret in this file with its mask** does the whole file at once.
- **claimtag: Write the ignore files AI tools read** runs `claimtag ignore sync` for the open folder, and shows the change before anything is written.

Notebook cells, new texts that are in no file yet, and files on another machine (Remote SSH, containers, WSL) are looked at too.

## Masks on every save

Turn on `claimtag.maskOnSave`, and the masks take the place of your vault's originals each time a file is saved, by hand or by VS Code itself. A program that reads the original from that file will find the mask there instead: it gets the original through `claimtag run` or the broker. If VS Code writes the file before the masks are in, the plugin notices and saves it again. Values the vault does not know are never replaced without a click.

## What it needs

The `claimtag` program, which comes with the vault. The plugin looks for it on the `PATH` and in the folders the installers use; the setting `claimtag.command` names another place. It starts `claimtag lsp` and shows what that says.

The plugin stores no secret and never receives one: what comes back from the program are names, places and masks. The text of an open file goes to the claimtag programs on this machine, and nowhere else. A project cannot change the plugin's settings.

| Setting | |
| --- | --- |
| `claimtag.checkOpenFiles` | Off: no text is looked at |
| `claimtag.markUnknown` | Off: only the vault's own secrets are marked |
| `claimtag.maskOnSave` | On: masks go in on every save. It is off at first |
| `claimtag.command` | The program, by name or by its full path |

## Limits

- The mark appears after the value is in the file. An AI assistant that sends the open file along may have sent it by then. The plugin helps you; it does not stop an AI tool. The hooks and the gate of claimtag do that.
- VS Code keeps earlier versions of a file you saved in its local history, with what was in them.
- Files over 8 MB are not looked at. While the vault is locked, only what looks like a secret is marked.

## Build

    npm install
    npm test
    npm run package      # claimtag-vscode.vsix

Install the package with `code --install-extension claimtag-vscode.vsix`. `sh packaging/test-vscode.sh`, from the top folder, runs the plugin inside the VS Code of this machine, in a container with an empty profile.
