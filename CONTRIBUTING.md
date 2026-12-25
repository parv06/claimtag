# Contributing

Thank you for looking. This is a small project with a narrow promise, so a few rules keep it honest.

## Before you write code

- Open an issue first for anything larger than a fix. The design is in `docs/SPEC.md`.
- A security problem goes through `SECURITY.md`, not a public issue.

## Rules for every change

1. **Fake secrets only.** Tests and examples use values that carry `FAKE` or `EXAMPLE`. Never a real key, not even a revoked one.
2. **Cryptography only from the Go standard library and `golang.org/x/crypto`.** Nothing home-made. A change to the construction changes `docs/CRYPTO.md` in the same commit.
3. **An original never appears** in an environment variable, a command-line argument, a log line, an error message or test output. The end-to-end tests scan for this.
4. **No network code** except the broker's upstream call. No telemetry.
5. **Do not weaken a test to make it pass.** If a test is wrong, say why in the pull request.
6. **Say what a feature cannot do.** A new protection comes with its limits in `docs/THREAT-MODEL.md` or `docs/INTEGRATIONS.md`.

## Checks

    go vet ./... && go test -race ./... && go test -race -tags e2e ./e2e/
    (cd extension && npm test)
    (cd editors/vscode && npm test)
    (cd editors/jetbrains && ./gradlew test)

## Sign-off

Add `Signed-off-by: Your Name <email>` to each commit (`git commit -s`). It states that you wrote the change or may submit it under the project's licence (the Developer Certificate of Origin, https://developercertificate.org).
