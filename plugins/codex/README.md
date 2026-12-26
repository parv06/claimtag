# claimtag for Codex

Needs the `claimtag` command on your PATH and the vault service running (`claimtagd`).

    codex plugin marketplace add /path/to/claimtag
    codex plugin add claimtag@claimtag

Then review its hooks with `/hooks`: Codex does not run a plugin's hooks until you have approved them. A change to the hook file needs a new review.

For every user of a machine, and without the review: `claimtag agents install codex --system` writes the same hooks to `/etc/codex/hooks.json`.

What it does and what it cannot do: `docs/INTEGRATIONS.md`.
