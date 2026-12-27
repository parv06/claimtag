# Editors

claimtag has two ways into an editor:

- a **plugin** for VS Code and one for the JetBrains IDEs, in `editors/`;
- a **language server**, `claimtag lsp`, for every editor that speaks the
  [Language Server Protocol](https://microsoft.github.io/language-server-protocol/):
  Neovim, Vim, Helix, Emacs, Sublime Text, Kate and more. Both plugins use it too.

Both help the person who writes. Neither stops an AI tool: that is done by the
hooks ([INTEGRATIONS.md](INTEGRATIONS.md)), the gate ([GATE.md](GATE.md)) and the
isolated run ([ISOLATION.md](ISOLATION.md)).

![VS Code with a file config.yml. A mask that begins with ctag_ has no mark. A mail password has a yellow line under it. A payment key has a red line under it and a message that says that its original stands here, that whoever reads this file has it, and that its mask can take its place. The status bar counts two finds.](media/shot-editor.png)

## What the language server does

| In the editor | What it means |
| --- | --- |
| An **error** at a value | The original of a secret from your vault stands here. The message names the secret, never the value. It is found in base64, hex and the other encodings too |
| A **warning** at a value | This looks like a secret, and the vault does not know it. The rules are those of `claimtag scan` ([DETECTION.md](DETECTION.md)) |
| Fix: *Replace with the mask of NAME* | Puts the mask in the original's place |
| Fix: *Replace all N originals in this file with their masks* | The same for the whole file. It is also the action `source.fixAll.claimtag`, which an editor can run each time it saves |
| Fix: *Put it into the vault as NAME, and its mask here* | For a value the vault does not know. The name comes from the one beside the value. Every copy in the file is replaced |
| The pointer on a mask | The name of its secret, and where the vault may send the original |

A line that holds `claimtag:allow` and a file that `.claimtagignore` names are not
guessed at. An original of the vault is marked there all the same.

With `claimtag lsp --mask-on-save` the masks go in by themselves each time a file is
saved, in an editor that asks its language servers before it writes
(`willSaveWaitUntil`). Values the vault does not know are never changed without a
click.

Two variables change what is looked for, as everywhere in claimtag:
`CLAIMTAG_HIDE_UNKNOWN=off` leaves alone what the vault does not know, and
`CLAIMTAG_PERSONAL=on` marks payment cards, bank accounts and the like.

### What it sends, and where

The text of an open file goes to `claimtagd` on this machine, over its socket, and
nowhere else. The server writes no log. The vault's own log gets a line each time a
text is looked at, which is at every pause in the typing; `claimtag log` shows lines
that say the same as one.

What the server tells the editor holds names, places and masks. No message holds an
original, and the fix that stores a value sends its place and not the value.

### What it does not do

- **It is not in time for the editor's own AI.** The mark appears after the value is
  in the file. An assistant that sends the open file with each completion may have sent
  it by then. Switch such an assistant off for files with secrets, or work with masks
  from the start.
- **The editor keeps the old text.** Its undo history, swap and backup files and its
  local history can hold the original after a fix. `claimtag scan DIR` finds it in
  files. A key that was in a file others could read is best replaced at its service.
- **Files over 8 MiB** are not looked at. The server says so at the top of the file.
- **A value with escapes in it**, or in an encoding, is marked and not offered for
  storing, because what stands in the file is not the value itself. `claimtag add NAME`
  asks for it.

## VS Code

The plugin in [editors/vscode](../editors/vscode/README.md) starts `claimtag lsp` by itself
and needs no settings: `code --install-extension claimtag-vscode.vsix`. It was run inside
VS Code 1.151.1 on Linux, with a real vault (`packaging/test-vscode.sh`).

To have the masks go in on every save, turn on the plugin's own setting
`claimtag.maskOnSave`. It is off at first. The plugin looks at the file again after the
save: if VS Code wrote it before the masks were in, it is saved once more. The JetBrains
plugin has the same as *Tools | Claimtag | Masks on Every Save*.

## Settings for other editors

`claimtag` has to be installed and on the `PATH` of the editor. An editor that is
started from a menu can have another `PATH` than your terminal: give the full path then.

The settings below are written from each editor's own documentation, which is linked.
**They were not tried in these editors.** The server itself is tested with a client that
keeps to the protocol, against a real vault. If one of them does not work for you, an
issue with the editor's version helps.

### Neovim (0.11 or later)

In `init.lua` ([documentation](https://neovim.io/doc/user/lsp/)):

```lua
vim.lsp.config('claimtag', {
  cmd = { 'claimtag', 'lsp' },
  root_markers = { '.git' },
})
vim.lsp.enable('claimtag')
```

Without `filetypes` the server is used for every kind of file, next to the other
servers. `gra` shows the fixes and `K` says what a mask stands for. `:checkhealth
vim.lsp` says whether the server runs.

### Vim, with vim-lsp

In `.vimrc` ([documentation](https://github.com/prabirshrestha/vim-lsp)):

```vim
if executable('claimtag')
  au User lsp_setup call lsp#register_server({
      \ 'name': 'claimtag',
      \ 'cmd': {server_info->['claimtag', 'lsp']},
      \ 'allowlist': ['*'],
      \ })
endif
```

`:LspCodeAction` shows the fixes and `:LspHover` says what a mask stands for.

### Helix

In `languages.toml` ([documentation](https://docs.helix-editor.com/languages.html)). A
server has to be named for each language, after the ones the language already has
(`hx --health python` lists them):

```toml
[language-server.claimtag]
command = "claimtag"
args = ["lsp"]

[[language]]
name = "python"
language-servers = ["ruff", "claimtag"]   # the ones you use, and claimtag

[[language]]
name = "env"
language-servers = ["claimtag"]
```

Marks and fixes of all servers are shown together. For the text at a mask Helix asks the
first server that has any, so it may stay with the language's own.

### Emacs, with lsp-mode

([documentation](https://emacs-lsp.github.io/lsp-mode/page/adding-new-language/))

```elisp
(with-eval-after-load 'lsp-mode
  (lsp-register-client
   (make-lsp-client :new-connection (lsp-stdio-connection '("claimtag" "lsp"))
                    :activation-fn (lambda (_file _mode) t)
                    :add-on? t
                    :server-id 'claimtag)))
```

`:add-on? t` starts the server next to the language's own. `M-x lsp` starts both in a
buffer, or a hook does: `(add-hook 'conf-mode-hook #'lsp-deferred)`.

### Emacs, with Eglot

Eglot has one server for a buffer
([documentation](https://www.gnu.org/software/emacs/manual/html_mono/eglot.html)). For
kinds of files without a server of their own:

```elisp
(with-eval-after-load 'eglot
  (add-to-list 'eglot-server-programs
               '((conf-mode text-mode) . ("claimtag" "lsp"))))
```

For the others, Eglot's manual describes `rass`, a program that puts several servers
together: `("rass" "--" "clangd" "--" "claimtag" "lsp")`.

### Sublime Text, with the LSP package

*Preferences > Package Settings > LSP > Server Configurations*
([documentation](https://lsp.sublimetext.io/client_configuration/)):

```json
{
  "claimtag": {
    "enabled": true,
    "command": ["claimtag", "lsp"],
    "selector": "source, text"
  }
}
```

### Kate

*Settings > Configure Kate > LSP Client > User Server Settings*
([documentation](https://docs.kde.org/stable_kf6/en/kate/kate/kate-application-plugin-lspclient.html)).
Kate starts one server for a kind of file, so this is for the kinds that have none:

```json
{
  "servers": {
    "ini": {
      "command": ["claimtag", "lsp"],
      "highlightingModeRegex": "^(INI Files|Normal)$"
    }
  }
}
```

### JetBrains IDEs before 2026.3, and Android Studio

For 2026.3 and newer there is claimtag's own plugin
([editors/jetbrains](../editors/jetbrains/README.md)). An older IDE can run the language
server with the free plugin LSP4IJ
([documentation](https://github.com/redhat-developer/lsp4ij/blob/main/docs/UserDefinedLanguageServer.md)):
*Settings > Languages & Frameworks > Language Servers (LSP4IJ)*, `+`, the command `claimtag lsp`,
and under *Mappings* the file name patterns it is to look at, such as `*.env`, `*.yml`,
`*.json`. Use one of the two, or everything is marked twice.

### Zed

Zed starts a language server only for an extension
([documentation](https://zed.dev/docs/extensions/languages)), and there is none for
claimtag yet. Its AI features are a matter of [INTEGRATIONS.md](INTEGRATIONS.md) and
[GATE.md](GATE.md).

### Another editor

It needs the command `claimtag lsp`, standard input and output as the transport, and the
files it is for. The server speaks version 3.17 of the protocol: full texts, positions in
UTF-16 or, where the editor offers it, in UTF-8. It ends when the editor ends it or
closes its input.
