#!/bin/sh
# Runs the plugin for JetBrains IDEs inside the IDE that it is built against,
# without a window. That happens in a container without a network, with an empty
# profile and with fake secrets: an IDE of your own, its settings and its files
# are not touched. Needs Docker, and about 3 GB of memory.
#
#   sh packaging/test-jetbrains.sh [FOLDER OF THE IDE]
#
# Without a folder it is the IDE that Gradle has downloaded for the build.
set -eu
cd "$(dirname "$0")/.."

(cd editors/jetbrains && ./gradlew --offline --quiet --console=plain insideJar buildPlugin)
ide=${1:-}
if [ -z "$ide" ]; then
    for f in "${GRADLE_USER_HOME:-$HOME/.gradle}"/caches/*/transforms/*/transformed/extracted/product-info.json; do
        [ ! -f "$f" ] || ide=$(dirname "$f")
    done
fi
[ -x "$ide/bin/idea" ] || { echo "the IDE was not found: name its folder" >&2; exit 2; }

image=claimtag-x11test:local
docker image inspect "$image" >/dev/null 2>&1 || docker build -q -t "$image" - >/dev/null <<'IMAGE'
FROM ubuntu:24.04
RUN apt-get update && apt-get install -y --no-install-recommends xvfb xclip xsel xauth
IMAGE

work=$(mktemp -d)
trap 'rm -r "$work"' EXIT
chmod 755 "$work"
CGO_ENABLED=0 go build -o "$work/bin/" ./cmd/...
python3 - editors/jetbrains/build/distributions "$work/plugins" <<'UNPACK'
import glob, sys, zipfile
[package] = glob.glob(sys.argv[1] + '/*.zip')
zipfile.ZipFile(package).extractall(sys.argv[2])
UNPACK
mkdir -p "$work/plugins/claimtag-inside/lib"
cp editors/jetbrains/build/inside/claimtag-inside.jar "$work/plugins/claimtag-inside/lib/"

# With LOG=FOLDER the log of the IDE stays there.
if [ -n "${LOG:-}" ]; then
    mkdir -p "$LOG"
    set -- -v "$(cd "$LOG" && pwd):/log"
else
    set --
fi
docker run --rm --network none --user "$(id -u):$(id -g)" \
    -v "$ide:/ide:ro" -v /usr/share/fonts:/usr/share/fonts:ro -v /etc/fonts:/etc/fonts:ro -v /usr/lib/x86_64-linux-gnu:/hostlibs:ro \
    -v "$work/bin:/ctbin:ro" -v "$work/plugins:/plugins:ro" "$@" \
    -v "$PWD/packaging/jetbrains-inside.sh:/inside.sh:ro" -e PLUGINS="${PLUGINS:-}" "$image" sh /inside.sh
