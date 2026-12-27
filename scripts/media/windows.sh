#!/bin/sh
# Makes the pictures of the browser extension and of the VS Code plugin again:
# chat.gif, shot-chat.png, shot-popup.png and shot-editor.png in docs/media/.
#
#   sh scripts/media/windows.sh [browser] [editor]     both, when none is named
#
# What they show really happens: the extension and the plugin as this tree
# builds them, a real vault with made-up secrets, Playwright's Chromium and the
# VS Code of this machine. It happens in a container without a network, as the
# user "dev" on the host "laptop". Your own browser, editor, clipboard and vault
# are not touched. windows-frame.py adds the window frames, the mouse pointer,
# the key hints, and the thin lines round an original and round its mask.
#
# Needs Docker, Go, openssl, rsvg-convert, VS Code, Python with Pillow, the fonts
# Noto Sans and DejaVu Sans Mono, and Node.js with "npm ci" done in extension/
# and editors/vscode/ and Playwright's Chromium installed, as for their tests.
set -eu
cd "$(dirname "$0")/../.."
[ $# -gt 0 ] || set -- browser editor

image=claimtag-x11test:local # the one of packaging/test-vscode.sh
docker image inspect "$image" >/dev/null 2>&1 || docker build -q -t "$image" - >/dev/null <<'IMAGE'
FROM ubuntu:24.04
RUN apt-get update && apt-get install -y --no-install-recommends xvfb xclip xsel xauth
IMAGE

work=$(mktemp -d)
trap '[ -z "${KEEP:-}" ] || cp "$work"/out/* "$KEEP/"; rm -r "$work"' EXIT # KEEP=FOLDER keeps the single steps
mkdir "$work/bin" "$work/out"
CGO_ENABLED=0 go build -o "$work/bin/" ./cmd/...
cat >"$work/passwd" <<USERS
root:x:0:0:root:/root:/bin/sh
dev:x:$(id -u):$(id -g):dev:/home/dev:/bin/sh
USERS

# inside NAME OPTION... runs windows-NAME.mjs in the container.
inside() {
    name=$1
    shift
    mine="uid=$(id -u),gid=$(id -g)"
    docker run --rm --init --network none --hostname laptop --user "$(id -u):$(id -g)" -e HOME=/home/dev \
        --shm-size 512m --tmpfs "/home/dev:exec,$mine,mode=755" --tmpfs "/run/user/dev:$mine,mode=700" --tmpfs /tmp:exec,mode=1777 \
        -v "$work/passwd:/etc/passwd:ro" -v /usr/share/fonts:/usr/share/fonts:ro \
        -v "$work/bin:/usr/local/bin:ro" -v "$(node -p process.execPath):/usr/bin/node:ro" \
        -v "$PWD/extension/node_modules:/node_modules:ro" -v "$PWD/scripts/media:/media:ro" -v "$work/out:/out" \
        "$@" "$image" timeout 300 sh /media/windows-inside.sh "$name"
}

browser() {
    (cd extension && npx wxt build >"$work/build.log" 2>&1) || { cat "$work/build.log"; exit 1; }
    chromium=$(cd extension && node -p 'require("node:path").dirname(require("playwright-core").chromium.executablePath())')
    # A name of our own for the page, with a certificate that only this browser trusts.
    mkdir "$work/cert"
    openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj /CN=chat.example -addext subjectAltName=DNS:chat.example \
        -keyout "$work/cert/key.pem" -out "$work/cert/cert.pem" 2>/dev/null
    openssl x509 -in "$work/cert/cert.pem" -pubkey -noout | openssl pkey -pubin -outform der | openssl dgst -sha256 -binary | base64 >"$work/cert/pin"
    inside browser -v "${EXTENSION:-$PWD/extension/.output/chrome-mv3}:/extension:ro" -v "$chromium:/chromium:ro" -v "$work/cert:/cert:ro" \
        -v /usr/lib/x86_64-linux-gnu:/hostlibs:ro -e LIBS=/hostlibs \
        -e SCREEN=1600x1500x24 -e WINDOW=760,740 -e SCALE=2.5 -e PAGES='{"file":[608,86],"chat":[608,262]}'
}

editor() {
    code=${VSCODE:-}
    for d in /snap/code/current/usr/share/code /usr/share/code /opt/visual-studio-code; do
        [ -n "$code" ] || { [ -x "$d/code" ] && code=$d; }
    done
    [ -x "$code/code" ] || { echo "VS Code was not found: name its folder in VSCODE" >&2; exit 2; }
    (cd editors/vscode && npm run build && npx vsce package --no-dependencies --out "$work/claimtag.vsix") >"$work/build.log" 2>&1 || { cat "$work/build.log"; exit 1; }
    # A snap brings its libraries along; a package of the system uses the system's.
    case $code in
    /snap/*)
        core=/snap/core24/current
        set -- -v /snap/code/current:/snap/code/current:ro -v "$core:$core:ro" -e "LIBS=$core/lib/x86_64-linux-gnu:$core/usr/lib/x86_64-linux-gnu" ;;
    *) set -- -v "$code:$code:ro" -v /usr/lib/x86_64-linux-gnu:/hostlibs:ro -e LIBS=/hostlibs ;;
    esac
    inside editor "$@" -v "$work/claimtag.vsix:/claimtag.vsix:ro" -e VSCODE="$code" -e SCREEN=1600x1200x24 -e SCALE=2 -e PAGE='[760,424]'
}

# The pictures of a part are put together only when all of it went well.
mkdir -p docs/media "$work/made"
for part in "$@"; do
    "$part"
    python3 -B scripts/media/windows-frame.py "$work/out" "$part" "$work/made"
done
cp "$work"/made/* docs/media/
