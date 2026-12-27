#!/bin/sh
# Runs the VS Code plugin inside VS Code itself, as it is installed on this
# machine. That happens in a container without a network, with an empty profile
# and with fake secrets: your own VS Code, its settings and its files are not
# touched. Needs Docker.
#
#   sh packaging/test-vscode.sh [FOLDER OF VS CODE]
#
# The folder is the one with the program "code" and the folder "resources" in it.
set -eu
cd "$(dirname "$0")/.."

code=${1:-}
for d in /snap/code/current/usr/share/code /usr/share/code /opt/visual-studio-code; do
    [ -n "$code" ] || { [ -x "$d/code" ] && code=$d; }
done
[ -x "$code/code" ] || { echo "VS Code was not found: name its folder" >&2; exit 2; }

image=claimtag-x11test:local
docker image inspect "$image" >/dev/null 2>&1 || docker build -q -t "$image" - >/dev/null <<'IMAGE'
FROM ubuntu:24.04
RUN apt-get update && apt-get install -y --no-install-recommends xvfb xclip xsel xauth
IMAGE

(cd editors/vscode && npm run build >/dev/null)
work=$(mktemp -d)
trap 'rm -r "$work"' EXIT
CGO_ENABLED=0 go build -o "$work/bin/" ./cmd/...
chmod 755 "$work"

# A snap brings its libraries along; a package of the system uses the system's.
set -- -v "$code:$code:ro"
libs=
case $code in
/snap/*)
    top=/snap/code/current
    set -- -v "$top:$top:ro" -v /snap/core24/current:/snap/core24/current:ro
    libs=/snap/core24/current/lib/x86_64-linux-gnu:/snap/core24/current/usr/lib/x86_64-linux-gnu
    ;;
*)
    set -- "$@" -v /usr/lib/x86_64-linux-gnu:/hostlibs:ro
    libs=/hostlibs
    ;;
esac

docker run --rm --network none --user "$(id -u):$(id -g)" --shm-size 512m "$@" \
    -v /usr/share/fonts:/usr/share/fonts:ro -v /etc/fonts:/etc/fonts:ro \
    -v "$work/bin:/ctbin:ro" -v "$PWD/editors/vscode:/ext:ro" -v "$PWD/fixtures:/fixtures:ro" \
    -v "$PWD/packaging/vscode-inside.sh:/inside.sh:ro" -e VSCODE="$code" -e LIBS="$libs" "$image" sh /inside.sh
