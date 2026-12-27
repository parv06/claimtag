#!/bin/sh
# Makes the recording of a terminal and the four pictures of one again:
# demo.gif, demo.mp4 and shot-import, shot-agent, shot-log and shot-doctor.png
# in docs/media/.
#
#   sh scripts/media/terminal.sh
#
# What they show really happens: the programs of this tree and the Claude Code of
# this machine, with a made-up project and made-up secrets. It happens in a
# container without a network, as the user "dev" on the host "laptop". Your own
# home folder, vault and login are not touched, and nothing is sent to anybody:
# the model of Claude Code is played by packaging/agents/standin.py.
#
# terminal-record.py keeps the bytes that come out of the terminal, with their
# times. terminal-draw.mjs plays them into xterm.js, which it reads from VS Code,
# cuts the waiting, and stops if an original is to be seen after the masks were
# put in. terminal-film.py makes the files.
#
# Needs Docker, Go, Claude Code, VS Code, ffmpeg, Python with Pillow, the fonts
# DejaVu Sans Mono and Noto Sans, and Node.js with "npm ci" done in extension/ (or
# NODE_MODULES=FOLDER with playwright-core in it) and Playwright's Chromium.
# With KEEP=FOLDER the recordings and the single pictures stay there.
set -eu
cd "$(dirname "$0")/../.."
modules=${NODE_MODULES:-$PWD/extension/node_modules}

claude=$(command -v claude) || { echo "Claude Code is not installed here" >&2; exit 2; }
code=
for d in /snap/code/current/usr/share/code /usr/share/code /opt/visual-studio-code; do
    [ -n "$code" ] || { [ -d "$d/resources/app" ] && code=$d/resources/app; }
done
[ -n "$code" ] || { echo "VS Code was not found" >&2; exit 2; }
logo=docs/media/logo.svg
[ -f "$logo" ] || logo=

work=$(mktemp -d)
trap 'rm -r "$work"' EXIT
chmod 755 "$work"
CGO_ENABLED=0 go build -o "$work/bin/" ./cmd/claimtag ./cmd/claimtagd
keep=${KEEP:-$work}
mkdir -p "$keep/pictures" docs/media

docker run --rm --network none --hostname laptop -v "$(readlink -f "$claude"):/usr/local/bin/claude:ro" \
    -v "$work/bin/claimtag:/usr/bin/claimtag:ro" -v "$work/bin/claimtagd:/usr/bin/claimtagd:ro" \
    -v "$PWD/scripts/media:/media:ro" -v "$PWD/packaging/agents:/agents:ro" -e PYTHONDONTWRITEBYTECODE=1 \
    "${AGENTS_IMAGE:-node:22-bookworm}" sh /media/terminal-inside.sh >"$keep/recordings"
node scripts/media/terminal-draw.mjs "$keep/recordings" "$keep/pictures" "$code" "$modules" ${logo:+"$logo"}
python3 scripts/media/terminal-film.py "$keep/pictures" docs/media
