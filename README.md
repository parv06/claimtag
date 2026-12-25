# claimtag

[![ci](https://github.com/parv06/claimtag/actions/workflows/ci.yml/badge.svg)](https://github.com/parv06/claimtag/actions/workflows/ci.yml)
[![Licence: Apache-2.0](https://img.shields.io/badge/licence-Apache--2.0-blue.svg)](LICENSE)
![Platform: Linux](https://img.shields.io/badge/platform-Linux-lightgrey.svg)
![Status: early](https://img.shields.io/badge/status-early-orange.svg)

claimtag keeps real secrets away from AI tools.

Your project files hold random **masks** such as `ctag_k3v9x2m7q4w8z1b6n5c0d2f7g9`. The originals live in a local **vault**. An original leaves the vault only inside an HTTPS request to a destination you approved, or when you ask for it yourself with your passphrase.

An AI coding tool that reads your `.env`, runs `printenv`, or commits your config file gets masks. A mask opens nothing.

> **Status: early.** Version 0.1, Linux only, one developer, no outside security review yet. Read [What this does not stop](#what-this-does-not-stop) before you rely on it.

## How it works

    .env file            STRIPE_KEY=ctag_k3v9…            (a mask)
          │
    your app  ──►  http://127.0.0.1:PORT/stripe/v1/charges   Authorization: Bearer ctag_k3v9…
                          │
                    claimtagd (the vault)   checks the mask and the binding,
                          │                 puts the original in
                          ▼
                    https://api.stripe.com/v1/charges        Authorization: Bearer sk_live_…

- **The vault** (`claimtagd`) holds the originals, encrypted with a key derived from your passphrase (Argon2id, AES-256-GCM; see [docs/CRYPTO.md](docs/CRYPTO.md)). It checks who is calling by asking the kernel, and logs every request.
- **The broker** inside the vault makes the API call for your app. Each secret is bound to one host, a list of methods and a path prefix. Anything else is refused.
- **The matcher** finds known secrets in text, also through ordinary encodings (base64, hex, URL-encoding and others), and puts masks in their place.

## What is in the box

| Part | What it does | Where |
| --- | --- | --- |
| `claimtagd` | The vault service and the broker | `cmd/claimtagd` |
| `claimtag` | The command line: add secrets, mask files, bind destinations, read the log | `cmd/claimtag` |
| AI tool hooks | Deny reads of protected paths, stop prompts that hold a secret, mask tool output. Claude Code, Codex, GitHub Copilot, Grok Build, Gemini CLI, Windsurf, Kiro | `plugins/`, `claimtag agents` |
| MCP server | Lets an AI tool list masks and learn how to call the broker. Read only | `claimtag mcp` |
| Browser extension | Masks secrets as you paste, type or drop them into a web page. Chrome, Edge, Firefox | `extension/` |
| Editor plugins | Hover on a mask, a warning on an original, a quick fix. VS Code and JetBrains IDEs | `editors/` |
| Ignore files | Writes `.aiignore`, `.cursorignore` and the like for key files that cannot be masked | `claimtag ignore sync` |

What each AI tool allows a hook to do differs a lot. The table is in [docs/INTEGRATIONS.md](docs/INTEGRATIONS.md).

## Quick start

Build from source (Linux, Go 1.26 or newer). No package has been published yet:

    git clone https://github.com/parv06/claimtag.git
    cd claimtag
    go build -o bin/ ./cmd/...

Start the vault and put a secret in. The value is read from a hidden prompt, never from an argument:

    bin/claimtagd &
    bin/claimtag init
    bin/claimtag add STRIPE_KEY

Replace the original in your files with its mask:

    bin/claimtag mask-file .env

Say where the original may go, and run your app through the broker:

    bin/claimtag bind STRIPE_KEY --alias stripe --host api.stripe.com --path /v1/ --header Authorization --header-scheme Bearer
    bin/claimtag run -- npm start        # the app finds the address in CLAIMTAG_URL_STRIPE

Connect your AI tool:

    bin/claimtag agents                  # lists the tools
    bin/claimtag agents install claude-code

See what happened:

    bin/claimtag log

The packaged install, where the vault runs as its own system user, is described in [docs/INSTALL.md](docs/INSTALL.md).

## What this does not stop

Three things stay open in every version of this design. The full list, with the partly stopped routes, is in [docs/THREAT-MODEL.md](docs/THREAT-MODEL.md).

1. **A tool that uses a key without seeing it.** The broker puts the original in for any program of yours that sends a valid mask to the bound destination. An AI tool that can run your app, or `curl`, can make the same API calls your app can. Bind each secret as narrowly as the API allows, and give AI tools low-permission keys and test data.

2. **A disguised secret, where an original is present.** The matcher finds a known secret in clear and through ordinary encodings up to three deep. A program that holds an original can reverse it, split it, XOR it or encrypt it, and the matcher will not see it. The test bench measures this: 15 of 15 ordinary encodings are masked, and 2 of 13 deliberate tricks. Detection is a safety net for accidents, not a wall.

3. **Malware with admin rights.** A program with root can read the vault's memory while it is unlocked, replace the programs and record your passphrase. Nothing on the same machine stops that.

Also not stopped:

- **Secrets the vault was never told about.** Only key formats of well-known providers are recognised, and those only as a warning.
- **Shell commands an AI tool runs.** The hook reads the command's text. A path built at run time gets past it.
- **Failed commands, and tools that do not let a hook change output.** Their output reaches the model unmasked. See the table in `docs/INTEGRATIONS.md`.
- **Images, PDFs and archives** in the browser, sites the extension has no permission for, and desktop apps.
- **A program running as you, in the development setup.** It can stop the vault or replace its programs. The packaged install narrows this with a separate system user.
- **Windows and macOS.** Not supported yet.

## How the claims are checked

- `go test -race ./...` and `go test -race -tags e2e ./e2e/` in this repository. The end-to-end tests run the real programs and scan every file and every line of output for an original.
- The test bench in [`leak-bench/`](leak-bench/) runs the leak routes against the tool and reports which ones leak, including the ones that still do. Run it with `cd leak-bench && python3 run.py --tool claimtag`.
- The browser extension has Playwright tests against a real vault; the editor plugins have their own tests.

Not checked yet: an outside review, the AI tools themselves (the hook formats were tested against events written after each tool's documentation, not against the running tools, except that Claude Code's plugin validator passes), and Firefox and Edge.

## Documents

[SPEC](docs/SPEC.md) · [THREAT-MODEL](docs/THREAT-MODEL.md) · [CRYPTO](docs/CRYPTO.md) · [PROTOCOL](docs/PROTOCOL.md) · [BROKER](docs/BROKER.md) · [INTEGRATIONS](docs/INTEGRATIONS.md) · [PERFORMANCE](docs/PERFORMANCE.md) · [INSTALL](docs/INSTALL.md)

## Contributing

Issues and pull requests are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) and the [code of conduct](CODE_OF_CONDUCT.md) first. Changes are listed in [CHANGELOG.md](CHANGELOG.md).

## Security

Please report a weakness privately. See [SECURITY.md](SECURITY.md).

## Licence

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
