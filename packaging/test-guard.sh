#!/bin/sh
# Runs the file-open guard's end-to-end tests with the real kernel, as root,
# in throwaway containers. The guard marks only files that the test makes
# inside its container; no file of this machine is marked or read.
#
#   packaging/test-guard.sh [image]
#
# Needs Docker and a user who may start privileged containers. Two runs:
#
#   1. With process events. The kernel gives them only to a program that
#      sees the machine's own process numbers and network, so this container
#      shares both (--pid=host --network=host). It listens; it sends nothing
#      and signals nothing outside itself.
#   2. Without them, in an ordinary container: the guard must say so, and
#      the limit that follows is checked.
set -eu
cd "$(dirname "$0")/.."
IMAGE="${1:-ubuntu:24.04}"

WORK="$(mktemp -d)"
trap 'rm -r "$WORK"' EXIT
mkdir "$WORK/bin" "$WORK/fixtures" "$WORK/run" # the tests look for ../fixtures from where they start
go build -o "$WORK/bin/" ./cmd/...
go test -c -race -tags e2e -o "$WORK/e2e.test" ./e2e/
cp fixtures/secrets.json "$WORK/fixtures/"
chmod -R a+rX "$WORK"

run() {
  mode="$1"; shift
  echo "== file-open guard, $mode =="
  docker run --rm --privileged "$@" -v "$WORK:/work:ro" -w /work/run \
    -e CLAIMTAG_E2E_BIN=/work/bin -e CLAIMTAG_E2E_GUARD="$mode" \
    "$IMAGE" /work/e2e.test -test.run 'FileOpenGuard' -test.v -test.count=1 -test.timeout 240s
}
run events --pid=host --network=host
run noevents --network=none
