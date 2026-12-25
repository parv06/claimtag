# claimtag for Claude Code

Needs the `claimtag` command on your PATH and the vault service running (`claimtagd`).

Load it for one session, without installing anything:

    claude --plugin-dir /path/to/claimtag/plugins/claude-code

Or install it from this repository as a local marketplace:

    claude plugin marketplace add /path/to/claimtag
    claude plugin install claimtag@claimtag

What it does and what it cannot do: `docs/INTEGRATIONS.md`.
