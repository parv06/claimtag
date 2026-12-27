#!/bin/sh
# Makes the presentation, docs/presentation/claimtag.pptx and claimtag.pdf.
#
#   sh scripts/media/slides.sh
#
# What may be set for it:
#   SHOTS=FOLDER     the screenshots, shot-*.png (docs/media)
#   DOCS=FOLDER      a tree whose README.md and docs/ the slides are held against (this one)
#   OUT=FOLDER       where the two files go (docs/presentation)
#   SOFFICE=PROGRAM  LibreOffice, if it is not found by itself
#
# The slides are written in slides.py, and LibreOffice prints the PDF from the PPTX, with
# a home and a profile of its own in a throwaway folder. Needs Noto Sans, DejaVu Sans Mono,
# Python 3 with Pillow, and LibreOffice. A picture that is not there ends the script and is
# named. A line that begins with "look:" is no failure: somebody should look at that slide.
set -eu
cd "$(dirname "$0")/../.."
shots=${SHOTS:-docs/media} docs=${DOCS:-.} out=${OUT:-docs/presentation}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM

for font in "Noto Sans" "DejaVu Sans Mono"; do
  case $(fc-match "$font" family) in
    "$font"*) ;;
    *) echo "The font $font is not here, and another one has other widths." >&2; exit 1 ;;
  esac
done
python3 -c 'import PIL' 2>/dev/null || { echo "Pillow is not here (Debian: python3-pil)." >&2; exit 1; }

# The LibreOffice of Ubuntu is a snap. Started as one it sees no throwaway folder and
# writes into ~/snap, so its program is started directly, with the libraries it came with.
snap=/snap/libreoffice/current
office=${SOFFICE:-$(command -v soffice || true)}
libraries=
if [ -z "$office" ] && [ -x /usr/lib/libreoffice/program/soffice ]; then
  office=/usr/lib/libreoffice/program/soffice
elif [ -z "$office" ] && [ -x $snap/lib/libreoffice/program/soffice.bin ]; then
  office=$snap/lib/libreoffice/program/soffice.bin
  libraries=$snap/usr/lib/$(uname -m)-linux-gnu
fi
[ -n "$office" ] || { echo "LibreOffice is not here. SOFFICE=PROGRAM says where it is." >&2; exit 1; }

PYTHONDONTWRITEBYTECODE=1 python3 scripts/media/slides.py "$shots" "$docs" "$work/claimtag.pptx"

# Nothing of the caller's environment goes in: the time zone would stand in the PDF.
mkdir -p "$work/home" "$work/run"
chmod 700 "$work/run"
how='{"UseLosslessCompression":{"type":"boolean","value":"true"},"UseTaggedPDF":{"type":"boolean","value":"true"},"DisplayPDFDocumentTitle":{"type":"boolean","value":"true"}}'
pdf() {
  env -i PATH=/usr/bin:/bin HOME="$work/home" XDG_RUNTIME_DIR="$work/run" LANG=C.UTF-8 TZ=UTC ${libraries:+SNAP=$snap LD_LIBRARY_PATH=$libraries} \
    timeout 180 "$office" "-env:UserInstallation=file://$work/profile" --headless --convert-to "pdf:impress_pdf_Export:$how" --outdir "$work" "$work/claimtag.pptx" >>"$work/log" 2>&1
}
code=0
pdf || code=$?
# With a new profile the bare program only sets it up, and asks with 81 to be started again.
[ $code -ne 81 ] || { code=0; pdf || code=$?; }
[ -s "$work/claimtag.pdf" ] || { cat "$work/log" >&2; echo "LibreOffice made no PDF (it ended with $code)." >&2; exit 1; }

mkdir -p "$out"
cp "$work/claimtag.pptx" "$work/claimtag.pdf" "$out/"
ls -l "$out/claimtag.pptx" "$out/claimtag.pdf"
