# <img src="https://raw.githubusercontent.com/parv06/claimtag/main/docs/media/logo.svg" alt="claimtag" width="320">

claimtag keeps real secrets away from AI tools. Project files hold random masks; a local vault holds the originals and lets one out only for a destination you approved.

This package carries the three claimtag programs for Linux, macOS and Windows (x64 and arm64): `claimtag`, `claimtagd` and `claimtag-host`. The wheel holds the programs and no Python code.

    pipx install claimtag
    claimtagd &
    claimtag init
    claimtag add STRIPE_KEY
    claimtag mask-file .env

This gives you the development setup: the vault runs as you. The Debian package runs it as its own system user, which is the stronger setup.

Read "What this does not stop" in the project's README before you rely on it.

Licence: MIT.

Linux is the tested system. macOS and Windows support is experimental; see `docs/PLATFORMS.md` in the source repository.
