#!/bin/sh
# Checks that the same commit gives the same release files, byte for byte.
#
# The last commit is copied twice, into two folders with different paths,
# and built in each: the programs for six targets, the archives, the .deb,
# the npm package and the Python wheels. The second build starts later than
# the first. Then every file's SHA-256 is compared.
#
#   scripts/repro-check.sh
#   KEEP=1 scripts/repro-check.sh     leave the two copies where they are
#
# Needs git, Go, GoReleaser, Python 3 and npm. Uncommitted changes are not
# part of what is checked. What "the same" needs besides the commit: the
# same Go version (go.mod names it) and the same GoReleaser version.
set -eu
cd "$(dirname "$0")/.."

if [ -n "$(git status --porcelain)" ]; then
  echo "note: there are uncommitted changes; the last commit is checked, not they"
fi
commit=$(git rev-parse HEAD)
WORK=$(mktemp -d)
[ -n "${KEEP:-}" ] || trap 'rm -r "$WORK"' EXIT

build() { # $1: where
  mkdir -p "$1"
  git clone -q --no-hardlinks . "$1" >/dev/null
  ( cd "$1" && git checkout -q --detach "$commit" \
    && goreleaser release --snapshot --clean >"$1.log" 2>&1 \
    && python3 packaging/build-packages.py 0.0.0 >>"$1.log" 2>&1 ) || { tail -20 "$1.log"; exit 1; }
  ( cd "$1/dist" && find . -maxdepth 1 -type f \( -name '*.tar.gz' -o -name '*.zip' -o -name '*.deb' \) -print0 | sort -z | xargs -0 sha256sum
    find npm pypi -type f \( -name '*.tgz' -o -name '*.whl' \) -print0 | sort -z | xargs -0 sha256sum
    # The programs themselves, so that a difference can be told from one in the packing.
    find . -mindepth 2 -type f \( -name 'claimtag*' \) ! -path './npm/*' ! -path './pypi/*' -print0 | sort -z | xargs -0 sha256sum ) >"$1.sums"
}

echo "building $commit twice"
build "$WORK/one/claimtag"
sleep 2
build "$WORK/two/a-longer-folder-name/src"

n=$(wc -l <"$WORK/one/claimtag.sums")
if cmp -s "$WORK/one/claimtag.sums" "$WORK/two/a-longer-folder-name/src.sums"; then
  echo "the same: $n files, byte for byte"
  grep -E '\.(tar\.gz|zip|deb|tgz|whl)$' "$WORK/one/claimtag.sums"
else
  echo "DIFFERENT:"
  diff "$WORK/one/claimtag.sums" "$WORK/two/a-longer-folder-name/src.sums" || true
  [ -n "${KEEP:-}" ] && echo "the two copies are in $WORK"
  exit 1
fi
[ -z "${KEEP:-}" ] || echo "the two copies are in $WORK"
