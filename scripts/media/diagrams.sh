#!/bin/sh
# Draws the pictures of docs/ARCHITECTURE.md again:
# docs/media/workflow.png, architecture.png and engine.png.
#
#   sh scripts/media/diagrams.sh
#   python3 scripts/media/diagrams.py FOLDER     to look at them first; the SVG
#                                                of each lies there as well
#
# Needs Python 3 with Pillow, which measures the words, rsvg-convert, and two
# fonts. On Ubuntu: python3-pil librsvg2-bin fonts-noto-core fonts-dejavu-core.
set -eu
cd "$(dirname "$0")/../.."

command -v rsvg-convert >/dev/null || { echo "rsvg-convert is missing" >&2; exit 1; }
# Without one of the fonts another is taken in silence, and no width is right.
for font in "Noto Sans" "DejaVu Sans Mono"; do
  [ -n "$(fc-list "$font")" ] || { echo "the font $font is missing" >&2; exit 1; }
done

OUT=$(mktemp -d)
trap 'rm -r "$OUT"' EXIT
python3 scripts/media/diagrams.py "$OUT"
mkdir -p docs/media
cp "$OUT"/*.png docs/media/
ls -l docs/media/workflow.png docs/media/architecture.png docs/media/engine.png
