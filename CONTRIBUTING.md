# Contributing

Thank you for looking. This is a small project with a narrow promise, so a few rules keep it honest.

## Before you write code

- Open an issue first for anything larger than a fix. The design is in `docs/SPEC.md`.
- A security problem goes through `SECURITY.md`, not a public issue.

## Rules for every change

1. **Fake secrets only.** Tests and examples use values that carry `FAKE` or `EXAMPLE`. Never a real key, not even a revoked one.
2. **Cryptography only from the Go standard library and `golang.org/x/crypto`.** Nothing home-made. A change to the construction changes `docs/CRYPTO.md` in the same commit.
3. **An original never appears** in an environment variable, a command-line argument, a log line, an error message or test output. The end-to-end tests scan for this.
4. **No new way out.** Only the broker and its gates (`internal/broker`) open a connection to another machine. No telemetry, no look for updates, no trying out of a key at its provider.
5. **Do not weaken a test to make it pass.** If a test is wrong, say why in the pull request.
6. **Say what a feature cannot do.** A new protection comes with its limits in `docs/THREAT-MODEL.md` or `docs/INTEGRATIONS.md`.

## Checks

    go build -o bin/ ./cmd/...
    go vet ./... && go test -race ./... && go test -race -tags e2e ./e2e/
    (cd extension && npm ci && npx playwright install chromium && npm test)
    (cd editors/vscode && npm ci && npm test)
    (cd editors/jetbrains && ./gradlew test)

Build first: the tests of the extension and of the editor plugins start the programs in `bin/`. The extension itself needs Go too, because the search that it carries is written in it. `make test` runs all of it but the download of Playwright's browser.

The scripts in the table below need Docker, and the program that they are about. They run in containers without a network, with empty profiles and fake secrets, and touch none of your own settings. GitHub does not run them, so run the one that belongs to your change:

| Script | What it runs |
| --- | --- |
| `packaging/test-vscode.sh` | the plugin inside the VS Code of this machine |
| `packaging/test-jetbrains.sh` | the plugin inside the IDE that Gradle downloaded for the build |
| `packaging/test-agents.sh` | Claude Code, Codex, Gemini CLI, Cline, OpenCode and Kilo Code of this machine, against a service that the test plays |
| `packaging/test-isolation.sh` | the same tools with `claimtag run --isolated` |

A change to how the hook reads a command (`internal/hook/shell.go`, `texts.go`, `glob.go`) is also held against real shells: `packaging/test-shells.sh 300 SEED` changes the command lines of the tests at random, runs those that the hook allows, and fails when one of them opened the protected file. GitHub plays the same 8,000 lines at every push (`packaging/test-shells.sh 8000x`). Take another seed yourself: in ten to twenty thousand new lines there is still about one rare form that nobody has read right yet. What it finds goes into `openedAfterAll` in `texts_test.go`.

## Tests of the tests

The matcher and the mask code are the parts where a small slip lets a secret through, so their tests are themselves tested once a week (`.github/workflows/mutation.yml`). A tool makes one small change to the code at a time, a `<` for a `<=` or a `+` for a `-`, and runs the tests against it. A change that no test notices marks a place the tests do not pin down. To run it yourself:

    go install github.com/go-gremlins/gremlins/cmd/gremlins@v0.10.2
    gremlins unleash --timeout-coefficient 10 --test-memory-limit 2G ./internal/match ./internal/mask

The run of 26 December 2026 made 775 changes. The tests noticed 667 and missed 47; 52 ran out of time on a machine that was busy with other work and count for neither side, 8 did not compile, and 1 was in code that no test reaches. That is 93 noticed of every 100 that were decided. Of the 47 that were missed:

- 4 were a real gap. The place of an escape such as `\U00000041` in the text was only ever tested at the start of a line. Two rows in the table of `TestBackslashEscapes` now cover it, and all four changes are noticed.
- 11 change only how much memory is set aside before a decoder starts. The result is the same.
- 2 turn a `< 0` into a `<= 0` in a place that is reached only when the number is not 0. The result is the same.
- 30 were not gone through one by one. From their lines, most are short cuts that skip work when nothing can be found, and edges such as a value that ends in a line break. They are open, and a test that pins one down is a welcome change.

If you change `internal/match` or `internal/mask`, run the tool on your change before you send it.

## Translations

The English `README.md` is the reference. The translations in `i18n/README.<code>.md` were made by machine and have not been read by native speakers yet, so a correction of wording is one of the most useful small pull requests.

- Keep the structure of the English file: the same headings, tables, commands and links in the same order. Commands and text in backticks are not translated; a comment after a command may be.
- After editing a translation, run `python3 scripts/i18n.py fix <code>`. It writes the language line, the link targets and the anchors of the headings, and says what does not match the English text.
- When you change `README.md`, the translations fall behind. That is allowed: `python3 scripts/i18n.py check` reports it, and CI does not fail for it. Bring along the translations you can write and leave the others.

## Sign-off

Add `Signed-off-by: Your Name <email>` to each commit (`git commit -s`). It states that you wrote the change or may submit it under the project's licence (the Developer Certificate of Origin, https://developercertificate.org).
