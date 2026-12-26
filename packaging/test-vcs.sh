#!/bin/sh
# Runs the end-to-end tests of the commit checks against real git, Git LFS,
# Mercurial and Subversion, in a throwaway container.
#
#   packaging/test-vcs.sh [image]
#
# Needs Docker. The first run builds a small image with the four in it.
# Where they are installed already, the same tests run without a container:
#
#   go test -race -tags e2e -run VCS ./e2e/
set -eu
cd "$(dirname "$0")/.."
IMAGE="${1:-claimtag-vcstest:local}"

if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
  echo "building $IMAGE"
  docker build -q -t "$IMAGE" - <<'DOCKERFILE'
FROM ubuntu:24.04
RUN apt-get update -qq \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends git git-lfs mercurial subversion \
 && rm -rf /var/lib/apt/lists/*
RUN useradd --create-home tester
USER tester
DOCKERFILE
fi

WORK="$(mktemp -d)"
trap 'rm -r "$WORK"' EXIT
mkdir "$WORK/bin" "$WORK/fixtures" "$WORK/run" "$WORK/packaging" # the tests look for ../fixtures and ../packaging
go build -o "$WORK/bin/" ./cmd/...
go test -c -race -tags e2e -o "$WORK/e2e.test" ./e2e/
cp fixtures/secrets.json "$WORK/fixtures/"
cp -R packaging/vcs "$WORK/packaging/"
chmod -R a+rX "$WORK"

docker run --rm --network none -v "$WORK:/work:ro" -w /work/run \
  -e CLAIMTAG_E2E_BIN=/work/bin -e CLAIMTAG_E2E_REQUIRE_VCS=1 \
  "$IMAGE" /work/e2e.test -test.run 'VCS' -test.v -test.count=1 -test.timeout 180s
