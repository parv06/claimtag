#!/bin/sh
# Installs, uses, removes and purges the .deb in a throwaway Ubuntu container.
# Needs Docker. Nothing is installed on this machine; the container is deleted.
#   packaging/test-deb.sh [PACKAGE.deb] [IMAGE]
set -eu
here=$(cd "$(dirname "$0")" && pwd)
deb=${1:-$(ls "$here"/../dist/claimtag_*_amd64.deb | head -1)}
image=${2:-ubuntu:24.04}
exec docker run --rm --network none --ulimit memlock=-1 \
    -v "$(realpath "$deb")":/pkg/claimtag.deb:ro \
    -v "$here/test-deb-inner.sh":/test.sh:ro \
    "$image" sh /test.sh
