# claimtag browser extension

Masks known secrets as you paste, type or drop them into a web page. Chrome, Edge and Firefox, Manifest V3, built with [WXT](https://wxt.dev).

## What it does

| You do this | With the vault | Without the vault |
| --- | --- | --- |
| Paste text | The mask goes in, in place of the secret | A key in a known format is held back, and a masked version is offered |
| Type | The secret is replaced when you stop typing; Enter is held while a changed message is checked | A notice offers to mask it |
| Drop or attach a text file (up to 1 MB) | The page gets a masked copy | A notice offers a masked copy |

"With the vault" means `claimtagd` is running and unlocked and the bridge is set up:

    claimtag browser install --extension-id <id shown on chrome://extensions>
    claimtag browser install --browser firefox

The bridge (`claimtag-host`) can ask the vault to mask text and to report its state. It has no operation that returns an original.

## Where it runs

On the AI chat sites listed in `lib/sites.ts`, and nowhere else. "Protect every site" in the popup asks the browser for the wider permission. A site you put on the allow list in the popup is left alone.

## What it does not do

- It does not see images, PDFs, zip files, or text files over 1 MB.
- It does not see a desktop app, or a page it has no permission for.
- Without the vault it knows only the published formats of provider keys. A password you made up is not recognised.
- A site that reads keystrokes one by one has seen a typed secret before it is replaced. Paste is checked before the page gets it; typing is not.
- Text shorter than 8 characters is not checked.
- It makes no network request, loads no remote code and collects nothing.

## Build and test

    npm install
    npm run build        # .output/chrome-mv3
    npm test             # type check, unit tests, browser tests
    npm run package      # zip files for Chrome, Edge and Firefox

The browser tests load the extension into Playwright's own Chromium, start a real `claimtagd` with fake secrets, and use a local page as the chat site. They need the Go programs built first (`go build -o bin/ ./cmd/...` in the folder above).

Not tested: the Firefox and Edge packages are built but were not run in those browsers, and no test runs against a real chat site.
