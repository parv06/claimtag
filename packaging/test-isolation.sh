#!/bin/sh
# Runs real AI coding tools with "claimtag run --isolated", in a container that
# has no network, and tries to get secrets out of it.
#
#   sh packaging/test-isolation.sh [claude] [codex] [gemini]
#
# Needs Linux with Docker. A tool that is not installed here is left out. The
# vault's service runs on this machine, outside the container, with a scratch
# folder as its home: neither your vault, your home folder nor your login is
# used. A stand-in takes the place of the AI services. All secrets are made up.
set -eu
cd "$(dirname "$0")/.."
[ $# -gt 0 ] || set -- claude codex gemini
tools=
for tool in "$@"; do
    if command -v "$tool" > /dev/null; then tools="$tools $tool"; else echo "$tool is not installed here: left out."; fi
done
[ -n "$tools" ] || exit 0
ct=$(mktemp -d)
trap 'rm -r "$ct"' EXIT
CGO_ENABLED=0 go build -o "$ct/" ./cmd/claimtag ./cmd/claimtagd
chmod 755 "$ct"
PYTHONDONTWRITEBYTECODE=1 python3 packaging/agents/isolated.py "$ct" $tools
