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

- **macOS and Windows support, experimental.** The programs build for both, on x86-64 and ARM64. Each system has its own way to identify callers, lock memory, choose folders and announce the browser bridge; see `docs/PLATFORMS.md`. Not yet run on a real Mac or Windows machine.
- `claimtag service install | uninstall | status`: start the vault at sign-in through systemd, launchd or the Windows Run key.
- `scripts/install.sh` and `scripts/install.ps1`: build and install without admin rights.
- Protected paths are matched without regard to case on macOS and Windows, and with either slash on Windows.
- Release archives, the npm package and the wheels now carry programs for all three systems.
- `claimtag import FILE`: stores the secrets of a `.env` file and masks the file in one step.
- **PostgreSQL broker.** `claimtag bind NAME --scheme postgres --host H [--database D] [--user U]`: the app connects to the broker with the mask as its password, and the vault logs in to the real server over verified TLS (SCRAM-SHA-256, MD5, or clear text inside TLS). Query cancel is passed on; a plain statement that sets a role's password is refused. Tested against PostgreSQL 16 by `packaging/test-postgres.sh`.
- The leak bench fails when a route listed as stopped in `leak-bench/baseline-claimtag.json` leaks again, and runs on every push.
- Code scanning (CodeQL), daily dependency checks, nightly fuzzing of the matcher and a weekly OpenSSF Scorecard run.
- `scripts/demo.sh`, a two-minute demo with fake secrets, and `docs/COMPARISON.md`.

### Changed

- The fixed socket of the packaged service (`/run/claimtag/claimtagd.sock`) is tried on Linux only.
- Fake key-shaped values in tests are written so that secret scanners do not take them for keys.

### Known limits

See "What this does not stop" in the README and `docs/THREAT-MODEL.md`.
