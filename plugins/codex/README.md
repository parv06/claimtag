# claimtag for Codex

Needs the `claimtag` command on your PATH and the vault service running (`claimtagd`).

    codex plugin marketplace add /path/to/claimtag

Then install "claimtag" from that marketplace in the app, and review its hooks: Codex does not run a plugin's hooks until you have approved them (`/hooks` in the CLI). A change to the hook file needs a new review.

What it does and what it cannot do: `docs/INTEGRATIONS.md`.
