#!/bin/sh
# Builds claimtag from this checkout and installs its programs.
# Linux and macOS. Needs Go 1.27.5 or newer; an older Go, from 1.21 on, fetches
# that version by itself. Asks for no admin rights.
#
#   scripts/install.sh              installs into ~/.local/bin
#   PREFIX=/opt/claimtag scripts/install.sh
set -eu

prefix=${PREFIX:-$HOME/.local}
if ! command -v go >/dev/null 2>&1; then
    echo "Go is needed to build claimtag: 1.27.5 or newer, or an older one from 1.21 on, which fetches that version by itself. https://go.dev/dl/" >&2
    exit 1
fi

cd "$(dirname "$0")/.."
# A build from a release's tag carries that release's number, in every
# program. Any other build keeps the number in the source, which ends in
# "-dev", and "claimtag version" names the commit besides.
version=$(git describe --tags 2>/dev/null || true)
version=${version#v}
flags="-s -w"
if [ -n "$version" ]; then
    flags="$flags -X claimtag/internal/daemon.Version=$version -X main.version=$version"
fi
mkdir -p "$prefix/bin"
# Without the C library of this machine, as the packages are built: claimtag also
# runs in a container ("claimtag run --isolated"), which has another one.
export CGO_ENABLED=0
go build -trimpath -ldflags "$flags" -o "$prefix/bin/" ./cmd/...

echo "Installed into $prefix/bin: $(cd "$prefix/bin" && ls claimtag* | tr '\n' ' ')"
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
