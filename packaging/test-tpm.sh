#!/bin/sh
# Runs the tests that need a security chip against swtpm, a complete
# software TPM 2.0, in a throwaway container. The chip of this machine is
# not touched: the container gets no device.
#
#   packaging/test-tpm.sh
#
# Needs Docker, and network access the first time, to build a small image
# with swtpm in it.
set -eu
cd "$(dirname "$0")/.."
IMAGE=claimtag-swtpm:local

if ! docker image inspect "$IMAGE" >/dev/null 2>&1; then
  echo "building $IMAGE"
  docker build -q -t "$IMAGE" - <<'DOCKERFILE'
FROM ubuntu:24.04
RUN apt-get update -qq \
 && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends swtpm \
 && rm -rf /var/lib/apt/lists/*
DOCKERFILE
fi

WORK="$(mktemp -d)"
trap 'rm -r "$WORK"' EXIT
mkdir "$WORK/bin" "$WORK/fixtures" "$WORK/run"
go build -o "$WORK/bin/" ./cmd/...
for pkg in tpm keyseal; do
  go test -c -race -o "$WORK/$pkg.test" "./internal/$pkg/"
done
go test -c -race -tags e2e -o "$WORK/e2e.test" ./e2e/
cp fixtures/secrets.json "$WORK/fixtures/"
chmod -R a+rX "$WORK"

# As an ordinary user: the vault service refuses to run as root.
status=0
docker run --rm --network=none --user 1000:1000 -e HOME=/tmp -e TMPDIR=/tmp \
    -v "$WORK:/work:ro" -w /work/run -e CLAIMTAG_E2E_BIN=/work/bin "$IMAGE" sh -c '
  swtpm --version | head -1
  for pkg in tpm keyseal; do
    echo "== internal/$pkg, against the software chip =="
    /work/$pkg.test -test.v -test.count=1 -test.run "SoftwareChip" || exit 1
  done
  echo "== the command line and the service, against the software chip =="
  /work/e2e.test -test.v -test.count=1 -test.run "SecurityChip" -test.timeout 300s || exit 1
' > "$WORK/out" 2>&1 || status=$?
grep -E "^(TPM emulator|== |--- |    |PASS|FAIL|ok)" "$WORK/out" || true
if grep -q -- "--- SKIP" "$WORK/out"; then
  echo "a test was skipped: swtpm is missing in the image"
  status=1
fi
exit $status
