#!/bin/sh
# Holds the hook's reading of command lines against the shells of this machine.
#
#   packaging/test-shells.sh [seconds] [seed]
#   packaging/test-shells.sh [lines]x [seed]
#
# The command lines of the hook's tests are changed at random. Those that the
# hook allows are run in bash, dash, zsh and busybox, as far as they are
# installed, also typed in as in a terminal, and none may open the protected
# file. Another seed makes other lines. So many lines of one seed are the same
# lines on every machine; how many fit into a second is not.
#
# WINDOWS=1 packaging/test-shells.sh ... takes the reading that the hook has on
# Windows, where Git Bash may run a line. The shells are the same.
#
# Nobody has read what is run here. So it runs in a container that has no
# network, no rights, and of this machine only the programs, read-only.
#
# Needs Docker. The shells are taken from /usr, so the image must be of the same
# system as this machine: IMAGE=debian:13 packaging/test-shells.sh
set -eu
cd "$(dirname "$0")/.."

WORK="$(mktemp -d)"
trap 'rm -r "$WORK"' EXIT
CGO_ENABLED=0 GOOS=linux go test -c -o "$WORK/hook.test" ./internal/hook

docker run --rm --network none --read-only --tmpfs /tmp:exec,mode=1777,size=512m --user 1000:1000 \
  --cap-drop ALL --security-opt no-new-privileges --pids-limit 4000 --memory 4g \
  -v /usr:/usr:ro -v "$WORK/hook.test:/hook.test:ro" -w /tmp -e HOME=/tmp -e PATH=/usr/bin:/bin \
  -e CLAIMTAG_SHELLS="${1:-60}" -e CLAIMTAG_SEED="${2:-1}" -e CLAIMTAG_WINDOWS="${WINDOWS:-}" \
  "${IMAGE:-ubuntu:24.04}" /hook.test -test.run TestAgainstShells -test.v -test.timeout 60m
