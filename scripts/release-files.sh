#!/bin/sh
# Gathers every file of a release into one folder and writes SHA256SUMS.
#
#   scripts/release-files.sh VERSION OUT [--rebuildable]
#
# Expects the files to be built already (the Makefile's "packages" does it).
# A file that is missing is an error: a release never lacks a part silently.
# With --rebuildable only the files that a second build must reproduce byte
# for byte are taken: the archives, the .deb, the npm package and the wheels.
# Uploads nothing.
set -eu
cd "$(dirname "$0")/.."
version=${1:?usage: release-files.sh VERSION OUT [--rebuildable]}
out=${2:?usage: release-files.sh VERSION OUT [--rebuildable]}
only=${3:-}
base=${version%%-*}

mkdir -p "$out"
if [ -n "$(ls -A "$out")" ]; then echo "$out is not empty"; exit 1; fi
take() { # $1: the built file, $2: its name in the release
  if [ ! -f "$1" ]; then echo "missing: $1"; exit 1; fi
  cp "$1" "$out/$2"
}

for os_arch in linux_amd64 linux_arm64 darwin_amd64 darwin_arm64; do
  take "dist/claimtag_${version}_${os_arch}.tar.gz" "claimtag_${version}_${os_arch}.tar.gz"
done
for arch in amd64 arm64; do
  take "dist/claimtag_${version}_windows_${arch}.zip" "claimtag_${version}_windows_${arch}.zip"
  take "dist/claimtag_${version}_${arch}.deb" "claimtag_${version}_${arch}.deb"
done
take "dist/npm/claimtag-${version}.tgz" "claimtag-${version}.tgz"
wheels=0
for wheel in dist/pypi/claimtag-*.whl; do
  [ -f "$wheel" ] || continue
  take "$wheel" "$(basename "$wheel")"
  wheels=$((wheels+1))
done
if [ "$wheels" != 6 ]; then echo "expected 6 wheels in dist/pypi, found $wheels"; exit 1; fi

if [ "$only" != "--rebuildable" ]; then
  for browser in chrome edge firefox sources; do
    take "extension/.output/claimtag-extension-${base}-${browser}.zip" "claimtag-extension-${version}-${browser}.zip"
  done
  take "editors/vscode/claimtag-vscode.vsix" "claimtag-vscode-${version}.vsix"
  take "editors/jetbrains/build/distributions/claimtag-jetbrains-${base}.zip" "claimtag-jetbrains-${version}.zip"
  # The list of what the programs are built from, when the workflow made one.
  if [ -f "dist/claimtag_${version}.spdx.json" ]; then
    take "dist/claimtag_${version}.spdx.json" "claimtag_${version}.spdx.json"
  fi
fi

# Worked out before the list itself exists in the folder.
sums=$(cd "$out" && LC_ALL=C ls | LC_ALL=C sort | xargs sha256sum)
printf '%s\n' "$sums" > "$out/SHA256SUMS"
echo "$(wc -l < "$out/SHA256SUMS") files in $out, listed in $out/SHA256SUMS"
