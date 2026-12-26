# claimtag for Claude Code

Needs the `claimtag` command on your PATH, the vault service running (`claimtagd`), and Claude Code 2.1.332 or newer.

The hooks fail closed: if the `claimtag` command is missing, crashes or runs out of time, Claude Code stops the prompt or the tool call and says so. A guard that vanishes without a word would be worse. If that ever locks you out, put the command back on PATH or run `claude plugin disable claimtag`. A vault that is locked or not running is not a failure: protected paths are still refused, and the first message of the session says that masking is off.

Load it for one session, without installing anything:

    claude --plugin-dir /path/to/claimtag/plugins/claude-code

Or install it from this repository as a local marketplace:

    claude plugin marketplace add /path/to/claimtag
    claude plugin install claimtag@claimtag

A plugin cannot change settings, so let claimtag propose them. It shows each one and asks:

    claimtag agents install claude-code

It adds rules that deny the protected folders. It makes Claude Code hand over the path of a file named with `@` and not its content, so that the file is read with a tool and masked. And it holds the output of a command that you type with `!` until your next prompt, so that claimtag can look at it first.

What it does and what it cannot do: `docs/INTEGRATIONS.md`.
