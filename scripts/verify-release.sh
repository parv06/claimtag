#!/bin/sh
# Builds a release again on this machine and compares it with the published
# list of checksums. Uploads nothing and changes nothing outside this folder.
#
#   git checkout v0.1.0
#   scripts/verify-release.sh 0.1.0 path/to/SHA256SUMS
#
# SHA256SUMS is the file of that name from the release page. Compared are the
# files that a build reproduces byte for byte: the archives, the .deb, the
# npm package and the wheels. docs/RELEASE.md says which tools must be the
# same for that, and what a match proves.
#
# Needs git, Go, GoReleaser, Python 3 and npm.
set -eu
cd "$(dirname "$0")/.."
version=${1:?usage: verify-release.sh VERSION SHA256SUMS}
sums=${2:?usage: verify-release.sh VERSION SHA256SUMS}
[ -f "$sums" ] || { echo "$sums: no such file"; exit 1; }
sums=$(cd "$(dirname "$sums")" && pwd)/$(basename "$sums")

if [ "$(git describe --tags --exact-match 2>/dev/null)" != "v$version" ]; then
  echo "this folder is not at the tag v$version. Run: git checkout v$version"; exit 1
fi
if [ -n "$(git status --porcelain)" ]; then
  echo "there are uncommitted changes: a release is built from the tag alone"; exit 1
fi
want=$(sed -n 's/^ *version: \(v[0-9][0-9.]*\)$/\1/p' .github/workflows/release.yml | head -1)
have=$(goreleaser --version 2>/dev/null | sed -n 's/^GitVersion: *//p')
if [ -n "$want" ] && [ "v${have#v}" != "$want" ]; then
  echo "note: the release was built with GoReleaser $want and this is ${have:-an unknown version}: the archives may differ for that reason alone"
fi

log=$(mktemp)
goreleaser release --clean >"$log" 2>&1 || { tail -20 "$log"; rm "$log"; exit 1; }
rm "$log"
python3 packaging/build-packages.py "$version" >/dev/null
mine=dist/rebuilt
mkdir -p "$mine"
sh scripts/release-files.sh "$version" "$mine" --rebuildable >/dev/null
sh scripts/compare-sums.sh "$sums" "$mine/SHA256SUMS" \
  "What this machine built differs from the published list in:" "as published"
