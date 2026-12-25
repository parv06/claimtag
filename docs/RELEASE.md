# Release

Nothing in this repository publishes by itself. `make packages` builds everything locally; each upload below is a separate step that a person takes.

## Before the first public release

- [ ] Permission from your employer, if your contract asks for it.
- [ ] The name `claimtag` is free where you will publish: GitHub, npm, PyPI, the browser stores, the editor marketplaces, and as a trademark.
- [ ] The commit history carries the name and email you want public. Check with `git log --format='%an <%ae>' | sort -u`. Changing it is only simple before the first push.
- [ ] A real contact in place of `maintainers@claimtag.invalid` in `.goreleaser.yaml`.
- [ ] The Firefox extension id (`claimtag@claimtag.local` in `extension/wxt.config.ts` and `internal/nativehost`) set to an id you control. It cannot change after the first upload.
- [ ] Private vulnerability reporting switched on in the repository's settings, because `SECURITY.md` points to it.
- [ ] Someone other than the author has read `docs/CRYPTO.md` and `docs/THREAT-MODEL.md`.
- [ ] `make test` passes on a clean checkout.
- [ ] `packaging/test-deb.sh` passes. It needs Docker: it installs the package in a throwaway Ubuntu container with no network, uses the vault as its owner, checks that every other user is refused, then removes and purges it. The container has no systemd, so the script starts the service by hand with the unit's own command line.
- [ ] `packaging/test-postgres.sh` passes. It needs Docker, `psql` and `openssl`: it starts PostgreSQL in a throwaway container with a test certificate and runs queries, cancels, refusals and the password guard through the broker.

## What is built, and where it would go

| Package | Built by | File | Goes to |
| --- | --- | --- | --- |
| Source | `git tag v0.1.0` | the repository | GitHub |
| Programs | `goreleaser release` | `dist/claimtag_<v>_linux_<arch>.tar.gz`, `checksums.txt` | a GitHub release |
| Ubuntu and Debian | `goreleaser release` | `dist/claimtag_<v>_<arch>.deb` | a GitHub release (an apt repository comes later) |
| npm | `packaging/build-packages.py` | `dist/npm/claimtag-<v>.tgz` | `npm publish dist/npm/claimtag-<v>.tgz` |
| PyPI | `packaging/build-packages.py` | `dist/pypi/*.whl` | `twine upload dist/pypi/*.whl` |
| Claude Code plugin | nothing to build | `plugins/claude-code/`, `.claude-plugin/marketplace.json` | users add the repository as a marketplace |
| Codex plugin | nothing to build | `plugins/codex/`, `.agents/plugins/marketplace.json` | users add the repository as a marketplace |
| Chrome | `npm run package` in `extension/` | `.output/claimtag-extension-<v>-chrome.zip` | Chrome Web Store (a one-time developer fee) |
| Edge | the same | `…-edge.zip` | Microsoft Edge Add-ons |
| Firefox | the same | `…-firefox.zip` and `…-sources.zip` | addons.mozilla.org, which asks for the sources zip |
| VS Code | `npm run package` in `editors/vscode/` | `claimtag-vscode.vsix` | Visual Studio Marketplace and Open VSX |
| JetBrains | `./gradlew buildPlugin` in `editors/jetbrains/` | `build/distributions/claimtag-jetbrains-<v>.zip` | JetBrains Marketplace, which signs and reviews |

The npm package and the wheels take the version given to `build-packages.py`. The programs inside take theirs from the git tag, so tag first, then build, and the two agree.

## Order

1. Tag, build, and run `make test` against the tagged commit.
2. Publish the source and the GitHub release.
3. npm and PyPI, which cannot be undone: a version number can never be used again.
4. The stores. Each has a review that takes days.
