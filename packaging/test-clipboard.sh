#!/bin/sh
# Runs the clipboard guard's end-to-end tests against a real X server that
# has no screen (Xvfb), in a throwaway container. Nothing touches the
# clipboard of the machine this runs on.
#
#   packaging/test-clipboard.sh [image]
#
# Needs Docker. The first run builds a small image with Xvfb and xclip in it.
# Where both are installed already, the same tests run without a container:
#
#   go test -race -tags e2e -run Clipboard ./e2e/
set -eu
cd "$(dirname "$0")/.."
IMAGE="${1:-claimtag-x11test:local}"

if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
  echo "building $IMAGE"
  docker build -q -t "$IMAGE" - <<'DOCKERFILE'
FROM ubuntu:24.04
RUN apt-get update -qq \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends xvfb xclip \
 && rm -rf /var/lib/apt/lists/*
RUN useradd --create-home tester
USER tester
DOCKERFILE
fi

WORK="$(mktemp -d)"
trap 'rm -r "$WORK"' EXIT
mkdir "$WORK/bin" "$WORK/fixtures" "$WORK/run" # the tests look for ../fixtures from where they start
go build -o "$WORK/bin/" ./cmd/...
go test -c -race -tags e2e -o "$WORK/e2e.test" ./e2e/
cp fixtures/secrets.json "$WORK/fixtures/"
chmod -R a+rX "$WORK"

# No network: the tests need none, and the guard must not either.
docker run --rm --network none -v "$WORK:/work:ro" -w /work/run \
  -e CLAIMTAG_E2E_BIN=/work/bin -e CLAIMTAG_E2E_REQUIRE_X=1 \
  "$IMAGE" /work/e2e.test -test.run 'Clipboard' -test.v -test.count=1 -test.timeout 180s
