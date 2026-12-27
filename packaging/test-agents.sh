#!/bin/sh
# Runs real AI coding tools with claimtag's hooks and looks at what they send.
#
#   sh packaging/test-agents.sh claude|codex|gemini|cline|opencode|kilo [SET-UP:] [SCENARIO...]
#
# SCENARIO is a part of its name, and SET-UP: one way to protect the tool, such
# as "gate:". Without them everything is played. With GATE_WEB=off the gates
# hold to the rule for containers: no request that has the service go out.
#
# The tool has to be installed on this machine: its program is put into a
# container, for reading only. The container has no network. A stand-in for the
# model's provider runs inside it, so nothing is sent to anybody, no account is
# used, and the tool sees neither your home folder nor your login. All
# secrets are made up.
set -eu
cd "$(dirname "$0")/.."
image=${AGENTS_IMAGE:-node:22-bookworm}
tool=${1:-claude}
[ $# -gt 0 ] && shift
case $tool in
claude)
    bin=$(command -v claude || true)
    [ -n "$bin" ] || { echo "Claude Code is not installed here: nothing was tested."; exit 0; }
    bin=$(readlink -f "$bin")
    set -- -v "$bin":/usr/local/bin/claude:ro "$image" sh /agents/inside.sh claude "$@"
    ;;
codex)
    bin=$(command -v codex || true)
    [ -n "$bin" ] || { echo "Codex is not installed here: nothing was tested."; exit 0; }
    # The program looks for the rest of its package beside itself.
    bin=$(dirname "$(dirname "$(readlink -f "$bin")")")
    [ -x "$bin/bin/codex" ] || { echo "this test needs the packaged Codex (bin/codex in a folder of its own)" >&2; exit 2; }
    set -- -v "$bin":/opt/codex:ro "$image" sh /agents/inside.sh codex "$@"
    ;;
gemini)
    bin=$(command -v gemini || true)
    [ -n "$bin" ] || { echo "Gemini CLI is not installed here: nothing was tested."; exit 0; }
    bin=$(dirname "$(dirname "$(readlink -f "$bin")")")
    [ -f "$bin/bundle/gemini.js" ] || { echo "this test needs Gemini CLI as npm installs it (bundle/gemini.js)" >&2; exit 2; }
    set -- -v "$bin":/opt/gemini:ro "$image" sh /agents/inside.sh gemini "$@"
    ;;
cline)
    bin=$(command -v cline || true)
    [ -n "$bin" ] || { echo "Cline is not installed here: nothing was tested."; exit 0; }
    bin=$(readlink -f "$bin")
    # npm installs a script that starts the program out of a package beside it.
    if [ "$(dd if="$bin" bs=1 skip=1 count=3 2>/dev/null)" != ELF ]; then
        beside=$(dirname "$(dirname "$bin")")
        bin=
        for folder in "$beside/node_modules/@cline/cli-linux-"* "$beside/../@cline/cli-linux-"*; do
            [ -n "$bin" ] || [ ! -x "$folder/bin/cline" ] || bin=$(readlink -f "$folder/bin/cline")
        done
        [ -n "$bin" ] || { echo "the program of Cline was not found beside its start script" >&2; exit 2; }
    fi
    set -- -v "$(dirname "$(dirname "$bin")")":/opt/cline:ro "$image" sh /agents/inside.sh cline "$@"
    ;;
opencode | kilo)
    case $tool in
    opencode) title=OpenCode package=opencode-linux- ;;
    kilo) title="Kilo Code" package=@kilocode/cli-linux- ;;
    esac
    bin=$(command -v "$tool" || true)
    [ -n "$bin" ] || { echo "$title is not installed here: nothing was tested."; exit 0; }
    bin=$(readlink -f "$bin")
    # npm installs a script that starts the program out of a package beside it.
    if [ "$(dd if="$bin" bs=1 skip=1 count=3 2>/dev/null)" != ELF ]; then
        beside=$(dirname "$(dirname "$bin")")
        bin=
        for folder in "$beside/node_modules/$package"* "$beside/../$package"* "$beside/../../$package"*; do
            [ -n "$bin" ] || [ ! -x "$folder/bin/$tool" ] || bin=$(readlink -f "$folder/bin/$tool")
        done
        [ -n "$bin" ] || { echo "the program of $title was not found beside its start script" >&2; exit 2; }
    fi
    set -- -v "$(dirname "$bin")":/opt/$tool/bin:ro "$image" sh /agents/inside.sh "$tool" "$@"
    # Both search with ripgrep, and download it where there is none.
    rg=$(command -v rg || true)
    [ -z "$rg" ] || set -- -v "$(readlink -f "$rg")":/usr/local/bin/rg:ro "$@"
    ;;
*) echo "usage: sh packaging/test-agents.sh claude|codex|gemini|cline|opencode|kilo [SET-UP:] [SCENARIO...]" >&2; exit 2 ;;
esac
ct=$(mktemp -d)
trap 'rm -r "$ct"' EXIT
CGO_ENABLED=0 go build -o "$ct/" ./cmd/claimtag ./cmd/claimtagd
chmod 755 "$ct"
docker run --rm --network none -v "$ct":/ct:ro -v "$PWD/packaging/agents":/agents:ro -v "$PWD/plugins":/plugins:ro -v "$PWD/plugins":/repo/plugins:ro -v "$PWD/.agents":/repo/.agents:ro -e PYTHONDONTWRITEBYTECODE=1 -e GATE_WEB "$@"
