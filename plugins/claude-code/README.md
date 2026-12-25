# claimtag for Claude Code

Needs the `claimtag` command on your PATH, the vault service running (`claimtagd`), and Claude Code 2.1.295 or newer.

The hooks fail closed: if the `claimtag` command is missing, crashes or runs out of time, Claude Code stops the prompt or the tool call and says so. A guard that vanishes without a word would be worse. If that ever locks you out, put the command back on PATH or run `claude plugin disable claimtag`. A vault that is locked or not running is not a failure: protected paths are still refused, and the first message of the session says that masking is off.

Load it for one session, without installing anything:

    claude --plugin-dir /path/to/claimtag/plugins/claude-code

Or install it from this repository as a local marketplace:

    claude plugin marketplace add /path/to/claimtag
    claude plugin install claimtag@claimtag

What it does and what it cannot do: `docs/INTEGRATIONS.md`.
