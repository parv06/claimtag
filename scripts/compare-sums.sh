#!/bin/sh
# Compares what two machines built from the same tag.
#
#   scripts/compare-sums.sh FIRST/SHA256SUMS SECOND/SHA256SUMS [DIFFERENT [SAME]]
#
# DIFFERENT and SAME replace the two sentences it can end with.
#
# Every file of the second list must be in the first list with the same
# SHA-256. The first list may hold more: the files that are not expected to
# come out the same twice (see docs/RELEASE.md).
set -eu
first=${1:?usage: compare-sums.sh FIRST SECOND}
second=${2:?usage: compare-sums.sh FIRST SECOND}
[ -s "$second" ] || { echo "$second is empty"; exit 1; }
different=${3:-The second build differs from the first in:}
same=${4:-on both machines}
if differ=$(grep -Fxv -f "$first" "$second"); then
  echo "$different"
  echo "$differ" | sed 's/^[0-9a-f]*  /  /'
  exit 1
fi
echo "the same: $(wc -l < "$second") files, byte for byte, $same"
