#!/bin/sh
# Builds claimtag from this checkout and installs the three programs.
# Linux and macOS. Needs Go 1.26 or newer. Asks for no admin rights.
#
#   scripts/install.sh              installs into ~/.local/bin
#   PREFIX=/opt/claimtag scripts/install.sh
set -eu

prefix=${PREFIX:-$HOME/.local}
if ! command -v go >/dev/null 2>&1; then
    echo "Go 1.26 or newer is needed to build claimtag: https://go.dev/dl/" >&2
    exit 1
fi

cd "$(dirname "$0")/.."
version=$(git describe --tags --always 2>/dev/null || echo dev)
mkdir -p "$prefix/bin"
go build -trimpath -ldflags "-s -w -X claimtag/internal/daemon.Version=$version" -o "$prefix/bin/" ./cmd/...

echo "Installed claimtag, claimtagd and claimtag-host into $prefix/bin"
case ":$PATH:" in
    *":$prefix/bin:"*) ;;
    *) echo "Add it to your PATH:  export PATH=\"$prefix/bin:\$PATH\"" ;;
esac
cat <<NEXT

Next:
  claimtag service install     start the vault each time you sign in
  claimtag init                create the vault and set its passphrase
  claimtag add NAME            store a secret (the value is asked for, hidden)
NEXT
