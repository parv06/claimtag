# claimtag browser extension

Keeps secrets out of web pages: it masks them as you paste, type, drop or attach. Chrome, Edge and Firefox, Manifest V3, built with [WXT](https://wxt.dev).

## What it does

| You do this | A secret that is in your vault | What looks like a secret and is not in it |
| --- | --- | --- |
| Paste or drop text | The mask goes in, in its place | It is held back, and you are asked: masked, as it is, or not at all |
| Type | It is replaced when you stop typing | You are asked whether to mask it |
| Paste, drop or attach a file of plain text (up to 8 MB) | The page gets a masked copy | You are asked: a masked copy, the file as it is, or neither |
| The same with a zip or tar archive, a Word, Excel, PowerPoint or OpenDocument file, a database, a program (up to 32 MB) | You are asked: the file as it is, or not at all. Nothing can be masked inside such a file | The same |

Enter, and a click anywhere outside the field, wait while a changed text is checked. While a question is open, neither sends the text.

The page is given a paste or a file only after the check, and then in a form with the masks in it. The original is in nothing that the page can read.

**What looks like a secret** is found by the same search that guards the AI tools and commits ([docs/DETECTION.md](../docs/DETECTION.md)): keys of well-known services, passwords under a name or inside an address, private keys, and more. It runs inside the extension, as a WebAssembly module built from this repository, so it works with no vault on the machine. If a browser refuses WebAssembly, well-known key formats are still found, and the popup says so.

**The secrets in your vault** are found when `claimtagd` is running and unlocked, and the bridge is set up:

    claimtag browser install --extension-id <id shown on chrome://extensions>
    claimtag browser install --browser firefox

While the vault is locked, a mark on the button says so, and so does the page, once. When the vault does not answer, or a text is too large for it, nothing goes in until you say so.

The bridge (`claimtag-host`) can ask the vault what to mask in a text, which values are masks, and what its state is. It has no operation that returns an original.

## Where it runs

On the AI chat sites listed in `lib/sites.ts`, and nowhere else. "Protect every site" in the popup asks the browser for the wider permission. A site you put on the allow list in the popup is left alone. "Also ask about card, bank account and identity numbers" is off until you turn it on.

## What it does not do

- It does not read pictures and sound, and says nothing about them.
- It does not look through PDFs, 7z and rar archives, files with a password, or Office files of the kind before 2007. They go in as they are, and it says once for each that it could not look.
- It holds back a dropped folder, and does not look into it.
- It does not see a desktop app, or a page it has no permission for.
- It does not see a file that a site opens in another way than with a file button, a paste or a drop.
- A site that reads keystrokes one by one has seen a typed secret before it is replaced. A paste is checked before the page gets it; typing is not. In an editor that draws its text as a picture, typed text is not seen at all.
- What looks like nothing is not found: a made-up password in the middle of a sentence, for example.
- Text shorter than 8 characters is not checked.
- It makes no network request, loads no remote code and collects nothing.

## Build and test

    npm install
    npm run build        # .output/chrome-mv3
    npm test             # type check, unit tests, browser tests
    npm run package      # zip files for Chrome, Edge and Firefox

The build needs [Go](https://go.dev/dl/), because the search is written in it (`cmd/claimtag-engine`). `engine.mjs` compiles it each time, so no compiled file is kept in the repository.

The browser tests load the extension into Playwright's own Chromium, start a real `claimtagd` with fake secrets, and use a local page as the chat site. That page has the kinds of fields and buttons such sites are made of: an editor with a paste of its own, one that keeps its text in a model, fields in a shadow root and in a frame, a file button that is never put into the page. They need the Go programs built first (`go build -o bin/ ./cmd/...` in the folder above).

Not tested: the Firefox and Edge packages are built but were not run in those browsers, and no test runs against a real chat site.
