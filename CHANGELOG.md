# Changelog

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versions follow [Semantic Versioning](https://semver.org/).

## Unreleased

First public version of the source. No release has been tagged and no package has been published yet.

### Added

- `claimtagd`, the vault service: Argon2id and AES-256-GCM, locked memory, caller check over a Unix socket, audit log.
- `claimtag`, the command line: add, list, remove, mask files, scan, filter, bind, run, log, reveal.
- The broker: your app sends a mask, the vault puts the original in on the way to one bound host.
- The matcher: finds known secrets in clear and through ordinary encodings, up to three deep.
- Hooks for Claude Code, Codex, GitHub Copilot, Grok Build, Gemini CLI, Windsurf and Kiro, and a read-only MCP server.
- Browser extension for Chrome, Edge and Firefox.
- Editor plugins for VS Code and JetBrains IDEs.
- Packaging: `.deb` with a sandboxed system service, npm package, PyPI wheels.
- `leak-bench`, a test bench that runs leak routes against the tool and reports which ones leak.

### Known limits

See "What this does not stop" in the README and `docs/THREAT-MODEL.md`.
