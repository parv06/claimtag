# Release

Nothing in this repository publishes by itself. `make packages` builds everything locally. Pushing a version tag makes GitHub build a release and leave it as a **draft**; publishing the draft, and every upload to a registry or a store, is a separate step that a person takes.

No release has been made yet, so the release workflow has never run on GitHub. Its commands were run by hand on one machine, in two separate copies of one tagged commit.

## Before the first public release

- [ ] Permission from your employer, if your contract asks for it.
- [ ] The name `claimtag` is free where you will publish: GitHub, npm, PyPI, the browser stores, the editor marketplaces, and as a trademark.
- [ ] The commit history carries the name and email you want public. Check with `git log --format='%an <%ae>' | sort -u`. Changing it is only simple before the first push.
- [ ] A real contact in place of `maintainers@claimtag.invalid` in `.goreleaser.yaml`.
- [ ] The Firefox extension id (`claimtag@claimtag.local` in `extension/wxt.config.ts` and `internal/nativehost`) set to an id you control. It cannot change after the first upload.
- [ ] The list of chat sites in `extension/lib/sites.ts` is the one you want to begin with. Whoever installs the extension is shown every host on it and has to agree. A host that comes later costs more: Chrome [may switch the extension off](https://developer.chrome.com/docs/extensions/develop/concepts/permission-warnings) until its user has agreed again, and Firefox [says nothing](https://developer.mozilla.org/en-US/docs/Mozilla/Add-ons/WebExtensions/manifest.json/host_permissions) about it.
- [ ] "Protect this site" tried by hand in Chrome, Edge and Firefox, because no test can answer the browser's question for a permission: open a chat that is not on the list, tick the box in the popup, say no once and then yes, paste a made-up secret from a test vault, see its mask, and take the site back.
- [ ] Private vulnerability reporting switched on in the repository's settings, because `SECURITY.md` points to it.
- [ ] Someone other than the author has read `docs/CRYPTO.md` and `docs/THREAT-MODEL.md`.
- [ ] `make test` passes on a clean checkout.
- [ ] `packaging/test-deb.sh` passes. It needs Docker: it installs the package in a throwaway Ubuntu container with no network, uses the vault as its owner, checks that every other user is refused, then removes and purges it. The container has no systemd, so the script starts the service by hand with the unit's own command line.
- [ ] `packaging/test-postgres.sh` passes. It needs Docker, `psql` and `openssl`: it starts PostgreSQL in a throwaway container with a test certificate and runs queries, cancels, refusals and the password guard through the broker.
- [ ] `packaging/test-units.sh`, `packaging/test-guard.sh`, `packaging/test-clipboard.sh`, `packaging/test-tpm.sh` and `packaging/test-vcs.sh` pass. They need Docker too.
- [ ] `packaging/test-clipboard-gnome.sh` passes on a machine that has GNOME Shell. It starts a second GNOME Shell without a screen, with a home folder and message buses of its own, and runs the clipboard commands against the window manager's keeper of the clipboard.
- [ ] `packaging/test-agents.sh`, `packaging/test-isolation.sh`, `packaging/test-vscode.sh` and `packaging/test-jetbrains.sh` pass. They need Docker and the programs that they are about: Claude Code, Codex, Gemini CLI, Cline, OpenCode and Kilo Code, VS Code, and the IDE that Gradle fetches for the plugin's build.
- [ ] `packaging/test-shells.sh 300 SEED` passes with a seed that has not been used yet.
- [ ] `scripts/repro-check.sh` says "the same".

## Cutting a release

1. Bring the version in line everywhere: `extension/package.json`, `editors/vscode/package.json`, `editors/jetbrains/build.gradle.kts` and the two plugin manifests under `plugins/`. In `CHANGELOG.md`, rename "Unreleased" to the version. The page of the release shows that section, so begin it with a few lines for somebody who has not followed the work.
2. `python3 scripts/check-version.py 0.1.0` must end with "Every part says 0.1.0."
3. Commit, push, and wait for CI to pass on that commit.
4. Tag that commit and push the tag:

       git tag -a v0.1.0 -m "claimtag 0.1.0"
       git push origin v0.1.0

   A release candidate is `v0.1.0-rc.1`. The manifests still say `0.1.0`, because a browser extension cannot say "candidate".
5. Watch the `release` workflow. It has three jobs:

   | Job | What it does | Rights |
   | --- | --- | --- |
   | build | Checks the version, then builds every file in the table below and a list of what the programs are built from (SPDX). | read the repository |
   | rebuild | Builds the same tag again on a second machine. | read the repository |
   | draft | Compares the two builds, has GitHub sign a statement of where the files came from, makes a draft release with the files and `SHA256SUMS`. Runs no build. | write releases, ask for a signature |

   When the two builds differ, no draft is made.
6. Read the draft on GitHub: the notes, the 21 or 22 files, `SHA256SUMS`. Then press "Publish release". Until then nobody else sees it.

The draft holds the npm package and the wheels as files. It uploads them nowhere.

## What is built, and where it would go

| Package | Built by | File | Goes to |
| --- | --- | --- | --- |
| Source | `git tag v0.1.0` | the repository | GitHub |
| Programs | `goreleaser release` | `dist/claimtag_<v>_<linux or darwin>_<arch>.tar.gz`, `dist/claimtag_<v>_windows_<arch>.zip` | a GitHub release |
| Ubuntu and Debian | `goreleaser release` | `dist/claimtag_<v>_<arch>.deb` | a GitHub release (an apt repository comes later) |
| npm | `packaging/build-packages.py` | `dist/npm/claimtag-<v>.tgz` | `npm publish dist/npm/claimtag-<v>.tgz` |
| PyPI | `packaging/build-packages.py` | `dist/pypi/*.whl` | `twine upload dist/pypi/*.whl` |
| Claude Code plugin | nothing to build | `plugins/claude-code/`, `.claude-plugin/marketplace.json` | users add the repository as a marketplace |
| Codex plugin | nothing to build | `plugins/codex/`, `.agents/plugins/marketplace.json` | users add the repository as a marketplace |
| Chrome | `npm run package` in `extension/`, which needs Go as well as Node.js | `.output/claimtag-extension-<v>-chrome.zip` | Chrome Web Store (a one-time developer fee) |
| Edge | the same | `…-edge.zip` | Microsoft Edge Add-ons |
| Firefox | the same | `…-firefox.zip` and `…-sources.zip` | addons.mozilla.org, which asks for the sources too: see below |
| VS Code | `npm run package` in `editors/vscode/` | `claimtag-vscode.vsix` | Visual Studio Marketplace and Open VSX |
| JetBrains | `./gradlew buildPlugin` in `editors/jetbrains/` | `build/distributions/claimtag-jetbrains-<v>.zip` | JetBrains Marketplace, which signs and reviews |

**The sources for Firefox.** Mozilla's reviewers [build the extension again](https://extensionworkshop.com/documentation/publish/source-code-submission/) from the sources that you send, and compare. `…-sources.zip` is not enough for that: it holds the folder `extension/` only, and the search for unknown secrets, which the extension carries as WebAssembly, is made from Go code outside it (`cmd/claimtag-engine` and the packages that it uses). Send the whole repository at the tag instead:

    git archive --format=zip -o claimtag-0.1.0-source.zip v0.1.0

and write into the form what to do with it: Go in the version that `go.mod` names, Node.js 24, then `npm ci && npm run package` in `extension/`.

The npm package and the wheels take the version given to `build-packages.py`. The programs inside take theirs from the git tag, so tag first, then build, and the two agree.

## Checking a download

For the person who downloads a release.

    sha256sum --check --ignore-missing SHA256SUMS
    gh attestation verify claimtag_0.1.0_linux_amd64.tar.gz -R OWNER/claimtag

The first line says the file is the one the release lists. The second asks GitHub for the signed statement that this exact file was built by the `release` workflow of this repository from the tagged commit. It proves where the file came from. It does not prove that the source is free of faults, and it rests on GitHub's own signing service.

To depend on nobody, build it yourself and compare:

    git checkout v0.1.0
    scripts/verify-release.sh 0.1.0 path/to/SHA256SUMS

`claimtag version`, and `go version -m` on any of the programs, show the commit a program was built from.

## The same commit gives the same files

The archives, the `.deb`, the npm package and the wheels come out byte for byte the same wherever and whenever the tagged commit is built. Every file in them carries the commit's date and `root` as its owner, the programs are built with `-trimpath`, and nothing records the builder's name, folder or clock. `scripts/repro-check.sh` builds the last commit twice in two folders and compares all 35 files (20 programs and 15 packages); CI runs it on every push.

What must be the same for that:

- The Go version. `go.mod` names it, and Go fetches that version by itself.
- The GoReleaser version, named in `.github/workflows/release.yml`. It packs the archives and the `.deb`.
- For the npm package and the wheels also the npm and Python on the building machine, because they do the compressing. With another version the package can differ while the programs inside are the same; unpack both to compare.

Not reproducible, and not claimed to be: the browser extension's zip files, the `.vsix` and the JetBrains plugin. Their build tools record the time of the build. They are in `SHA256SUMS` and in the signed statement, built once.

What was tested: two builds on one Linux machine, in different folders, a few seconds apart, of the ordinary snapshot and of a tagged commit. Not tested: two different machines, another operating system, another day's package mirrors.

## Order

1. Tag, and let the workflow build the draft ("Cutting a release" above).
2. Publish the draft.
3. npm and PyPI, which cannot be undone: a version number can never be used again.
4. The stores. Each has a review that takes days.
