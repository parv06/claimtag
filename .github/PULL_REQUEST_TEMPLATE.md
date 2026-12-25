## What this changes

## How it was checked

- [ ] `go vet ./... && go test -race ./... && go test -race -tags e2e ./e2e/`
- [ ] Tests of each changed part (`extension`, `editors/vscode`, `editors/jetbrains`)
- [ ] Only fake secrets in tests and examples
- [ ] No new network code, no telemetry
- [ ] Limits of a new protection are written in `docs/THREAT-MODEL.md` or `docs/INTEGRATIONS.md`
- [ ] Commits are signed off (`git commit -s`)
