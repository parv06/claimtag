#!/usr/bin/env python3
"""Draws the three pictures of docs/ARCHITECTURE.md.

    sh scripts/media/diagrams.sh       makes docs/media/{workflow,architecture,engine}.png

Two shapes carry the meaning, so that nobody has to tell red from green. A mask is
a tag from a cloakroom, with cut corners and a hole, and it travels on a cord. An
original is a box with a key on it, and it travels in a closed pipe.

A text that is wider than the place it is given ends the script: words change more
often than drawings, and a line that runs out of its box is seen too late.
"""
import math
import subprocess
import sys
from pathlib import Path
from xml.sax.saxutils import escape

from PIL import ImageFont

PAPER, MANILA, INK, GREY, WHITE = "#FBF7EE", "#EFDDB8", "#1E2A2B", "#6B7472", "#FFFFFF"
GREEN, GREEN_LIGHT = "#1F7A5C", "#D8EEE4"  # a mask, and nothing else
RED, RED_LIGHT = "#B93A26", "#F8DDD6"  # an original, and nothing else

SANS, MONO = "Noto Sans", "DejaVu Sans Mono"

# The line in the third picture is made up, and what comes out is not: it is what
# "claimtag hook" gave back for this line as the output of a command, with the
# original in the vault. A new vault gives another mask.
#   key ctag_26qbtedfuvtlacx2f2mphvg3yb DB_PASSWORD=[hidden by claimtag: a value (1)] commit 9f3c1e7a
ORIGINAL = "FAKE-key-7Q2"
ENCODED = "RkFLRS1rZXktN1Ey"
UNKNOWN = "FAKE-harbor-84"
MASK = "ctag_26q…"

# Line drawings in a square of 64.
ICONS = {
    "folder": '<path d="M5 53V13Q5 9 9 9H24L31 17H55Q59 17 59 21V53Q59 57 55 57H9Q5 57 5 53Z"/><path d="M5 27H59"/>',
    "ai": '<path d="M28 7C30 27 36 33 55 36C36 39 30 45 28 64C26 45 20 39 1 36C20 33 26 27 28 7Z"/><path d="M52 2C53 10 55 12 62 13C55 14 53 16 52 24C51 16 49 14 42 13C49 12 51 10 52 2Z"/>',
    "git": '<circle cx="18" cy="13" r="8"/><circle cx="18" cy="51" r="8"/><circle cx="47" cy="21" r="8"/><path d="M18 21V43M47 29C47 40 31 38 21 44"/>',
    "chat": '<path d="M10 8H54Q60 8 60 14V40Q60 46 54 46H31L17 59V46H10Q4 46 4 40V14Q4 8 10 8Z"/><path d="M20 27H20.1M32 27H32.1M44 27H44.1" stroke-width="7"/>',
    "app": '<rect x="4" y="8" width="56" height="48" rx="6"/><path d="M4 21H60"/><path d="M25 31L17 39L25 47M39 31L47 39L39 47"/>',
    "editor": '<path d="M36 10H10Q5 10 5 15V54Q5 59 10 59H49Q54 59 54 54V30"/><path d="M24 41L27 30L51 6L60 15L36 38Z"/>',
    "terminal": '<rect x="4" y="8" width="56" height="48" rx="6"/><path d="M16 23L26 32L16 41M32 42H47"/>',
    "lock": '<rect x="10" y="28" width="44" height="32" rx="6"/><path d="M19 28V18A13 13 0 0 1 45 18V28M32 40V48"/>',
    "browser": '<rect x="4" y="8" width="56" height="48" rx="6"/><path d="M4 23H60"/><path d="M13 15.5H13.1M22 15.5H22.1M31 15.5H31.1" stroke-width="5"/>',
}


def width_of(text, size, bold=False, mono=False):
    """How wide a text is drawn, in pixels."""
    font = (MONO + (":bold" if bold else ":book")) if mono else (SANS + (":bold" if bold else ":regular"))
    if font not in width_of.files:
        width_of.files[font] = subprocess.run(["fc-match", "-f", "%{file}", font], check=True, capture_output=True, text=True).stdout
    return ImageFont.truetype(width_of.files[font], 200).getlength(text) * size / 200


width_of.files = {}


def bent(points, r):
    """The path through the points, with round corners."""
    d = "M%g %g" % points[0]
    for (ax, ay), (bx, by), (cx, cy) in zip(points, points[1:], points[2:]):
        one, two = math.dist((ax, ay), (bx, by)), math.dist((bx, by), (cx, cy))
        q = min(r, one / 2, two / 2)
        d += "L%g %gQ%g %g %g %g" % (bx + (ax - bx) * q / one, by + (ay - by) * q / one, bx, by,
                                     bx + (cx - bx) * q / two, by + (cy - by) * q / two)
    return d + "L%g %g" % points[-1]


class Picture:
    def __init__(self, width, height):
        self.size, self.out = (width, height), []
        self.box(1.5, 1.5, width - 3, height - 3, 30, PAPER, MANILA, 3)

    def add(self, svg):
        self.out.append(svg)

    def svg(self):
        w, h = self.size
        return f'<svg xmlns="http://www.w3.org/2000/svg" width="{w}" height="{h}" viewBox="0 0 {w} {h}">\n' + "\n".join(self.out) + "\n</svg>\n"

    def box(self, x, y, w, h, r, fill, line="none", thick=0, more=""):
        self.add(f'<rect x="{x:g}" y="{y:g}" width="{w:g}" height="{h:g}" rx="{r:g}" fill="{fill}" stroke="{line}" stroke-width="{thick:g}" {more}/>')

    def path(self, d, colour=INK, thick=5, fill="none", more="", cap="round"):
        self.add(f'<path d="{d}" fill="{fill}" stroke="{colour}" stroke-width="{thick:g}" stroke-linecap="{cap}" stroke-linejoin="round" {more}/>')

    def disc(self, cx, cy, r, fill, line="none", thick=0):
        self.add(f'<circle cx="{cx:g}" cy="{cy:g}" r="{r:g}" fill="{fill}" stroke="{line}" stroke-width="{thick:g}"/>')

    def text(self, x, y, text, size=30, fill=INK, bold=False, mono=False, anchor="start", room=None):
        if size < 22:
            sys.exit(f"{text!r} is set in {size} px; nothing here is smaller than 22")
        wide = width_of(text, size, bold, mono)
        if room and wide > room:
            sys.exit(f"{text!r} is {wide:.0f} px wide and has room for {room:g}")
        self.add(f'<text x="{x:g}" y="{y:g}" font-family="{MONO if mono else SANS}" font-size="{size:g}" font-weight="{700 if bold else 400}" fill="{fill}" text-anchor="{anchor}">{escape(text)}</text>')
        return wide

    def lines(self, x, y, lines, size=30, step=None, **how):
        for i, line in enumerate(lines):
            self.text(x, y + i * (step or size * 1.25), line, size, **how)

    def icon(self, name, cx, cy, size=64, colour=INK, thick=4.5):
        self.add(f'<g transform="translate({cx - size / 2:g} {cy - size / 2:g}) scale({size / 64:g})" fill="none" stroke="{colour}" stroke-width="{thick * 64 / size:g}" stroke-linecap="round" stroke-linejoin="round">{ICONS[name]}</g>')

    def head(self, points, size, colour):
        """An arrow head whose tip is the last point. Returns the points of the line behind it."""
        (ax, ay), (bx, by) = points[-2:]
        n = math.dist((ax, ay), (bx, by))
        ux, uy = (bx - ax) / n, (by - ay) / n
        ex, ey, s = bx - ux * size, by - uy * size, size * 0.62
        self.add(f'<path d="M{bx:g} {by:g}L{ex - uy * s:g} {ey + ux * s:g}L{ex + uy * s:g} {ey - ux * s:g}Z" fill="{colour}"/>')
        return points[:-1] + [(ex + ux, ey + uy)]

    def wire(self, points, arrow=True, r=26):
        """What anything else travels on."""
        if arrow:
            points = self.head(points, 20, INK)
        self.path(bent(points, r), INK, 4)

    def cord(self, points, arrow=True, r=46):
        """What a mask travels on."""
        if arrow:
            points = self.head(points, 24, GREEN)
        self.path(bent(points, r), GREEN, 7)
        self.path(bent(points, r), GREEN_LIGHT, 2, more='stroke-dasharray="7 7"')

    def pipe(self, points, arrow=True, r=30):
        """What an original travels in."""
        if arrow:
            points = self.head(points, 30, RED)
        self.path(bent(points, r), RED, 18, cap="butt")
        self.path(bent(points, r), RED_LIGHT, 8, cap="butt")

    def original(self, cx, cy, size=84):
        """A box with a key."""
        self.add(f'<g transform="translate({cx:g} {cy:g}) scale({size / 84:g})" fill="none" stroke="{RED}" stroke-linecap="round" stroke-linejoin="round">'
                 f'<rect x="-42" y="-42" width="84" height="84" rx="9" fill="{RED_LIGHT}" stroke-width="5"/>'
                 '<g transform="rotate(-45)" stroke-width="7"><circle cx="-15" cy="0" r="11.5"/><path d="M-3 0H28M28 0V11M17 0V8"/></g></g>')

    def hanging(self, cx, top, icon, name, turn, string, wide=160, high=212):
        """A tag that hangs on a cord: who sees the mask, and the mask."""
        cut, x, y = 34, wide / 2, string
        self.add(f'<g transform="translate({cx:g} {top:g}) rotate({turn:g})">')
        self.path(f"M0 0V{y + 24:g}", GREEN, 4)
        self.path(f"M{cut - x:g} {y}H{x - cut:g}L{x:g} {y + cut:g}V{y + high - 8:g}Q{x:g} {y + high:g} {x - 8:g} {y + high:g}H{8 - x:g}Q{-x:g} {y + high:g} {-x:g} {y + high - 8:g}V{y + cut:g}Z", GREEN, 5, GREEN_LIGHT)
        self.disc(0, y + 25, 9, PAPER, GREEN, 4)
        self.icon(icon, 0, y + 80, 58)
        self.text(0, y + 146, name, 32, bold=True, anchor="middle", room=wide - 14)
        self.path(f"M{6 - x:g} {y + 162}H{x - 6:g}", GREEN, 2.5, more='stroke-dasharray="3 7"')
        self.text(0, y + 195, MASK, 24, GREEN, bold=True, mono=True, anchor="middle", room=wide - 12)
        self.add("</g>")

    def tag(self, x, cy, text="", size=24, high=56, wide=None):
        """A tag that lies on its side, with the hole on the left. Returns its width."""
        wide = wide or width_of(text, size, True, True) + high * 0.75 + 16
        cut, t, b = high * 0.3, cy - high / 2, cy + high / 2
        self.path(f"M{x + cut:g} {t:g}H{x + wide - 6:g}Q{x + wide:g} {t:g} {x + wide:g} {t + 6:g}V{b - 6:g}Q{x + wide:g} {b:g} {x + wide - 6:g} {b:g}H{x + cut:g}L{x:g} {b - cut:g}V{t + cut:g}Z", GREEN, 4, GREEN_LIGHT)
        self.disc(x + high * 0.42, cy, high * 0.12, PAPER, GREEN, 3.5)
        self.text(x + high * 0.75, cy + size * 0.36, text, size, GREEN, bold=True, mono=True)
        return wide

    def cloud(self, cx, cy, s=1.0):
        self.add(f'<g transform="translate({cx:g} {cy:g}) scale({s:g})">')
        self.path("M-62 72H58A41 41 0 0 0 66 -9.2A70 70 0 0 0 -66 -35.9A54 54 0 0 0 -62 72Z", INK, 5 / s, WHITE)
        self.add("</g>")

    def step(self, n, cx, cy, light=False):
        self.disc(cx, cy, 26, PAPER if light else INK)
        self.text(cx, cy + 12, str(n), 33, INK if light else PAPER, bold=True, anchor="middle")


def workflow():
    p = Picture(1600, 930)
    left, right, line, floor = 356, 1226, 70, 742  # the cord's two ways down, its height, and that of the pipe

    p.box(282, 600, 1006, 282, 24, INK)
    p.text(672, 706, "vault", 72, PAPER, bold=True, anchor="middle")

    # The file, with the hole where the key was.
    p.path("M62 650H156L204 698V840H62Z", INK, 5, WHITE)
    p.path("M156 650V698H204", INK, 5)
    p.path("M84 678H128M84 812H164", GREY, 5)
    p.box(94, floor - 36, 72, 72, 9, PAPER, RED, 4, 'stroke-dasharray="9 8"')
    p.text(133, 882, ".env", 32, bold=True, anchor="middle")

    # The original goes along the floor: into the vault, and out to one service.
    p.cloud(1440, floor - 14, 1.02)
    p.pipe([(166, floor), (left - 44, floor)])
    p.pipe([(left + 42, floor), (right - 46, floor)])
    p.pipe([(right + 42, floor), (1404, floor)])
    p.original(left, floor)
    p.original(1441, floor, 72)
    p.lines(1440, 848, ["approved", "service"], 32, 37, bold=True, anchor="middle", room=200)

    # The mask goes over the top.
    p.cord([(left, floor - 46), (left, line), (right, line), (right, floor - 50)])
    for cx, turn, icon, name in ((474, -1.6, "folder", "project"), (667, 1, "ai", "AI tool"), (860, -1, "git", "git"), (1053, 1.6, "chat", "chat")):
        p.hanging(cx, line, icon, name, turn, 34)
    p.box(right - 62, 146, 124, 112, 16, WHITE, INK, 5)
    p.icon("app", right, 202, 70)

    # Who asks, and where to: only then the key goes in.
    p.disc(right, floor, 42, PAPER)
    p.path(f"M{right - 19} {floor + 1}L{right - 5} {floor + 16}L{right + 21} {floor - 15}", INK, 8)

    p.step(1, 88, 520)
    p.lines(126, 512, ["Put the key", "in the vault"], 33, 41, room=205)
    p.step(2, left, 372)
    p.text(left - 44, 384, "Get a mask", 33, anchor="end")
    p.step(3, 510, 448)
    p.text(552, 462, "These see only the mask", 40, bold=True, room=620)
    p.step(4, right, 372)
    p.lines(right + 44, 364, ["Your app", "sends the mask"], 33, 41, room=270)
    p.step(5, 976, 658, light=True)
    p.lines(1014, 652, ["Who asks?", "Where to?"], 33, 40, fill=PAPER, room=175)
    p.step(6, 1338, 520)
    p.lines(1376, 512, ["Vault calls", "the service"], 33, 41, room=182)
    return p


def architecture():
    p = Picture(1600, 1040)
    wall, broker, host, socket, gate = 1250, 212, 330, 536, 800

    # The wall round this machine, with a door for each way out.
    p.box(40, 58, wall - 40, 942, 34, "none", INK, 5)
    p.box(84, 40, width_of("this machine", 32, True) + 36, 40, 0, PAPER)
    p.text(102, 70, "this machine", 32, bold=True)
    for y in (broker, gate):
        p.box(wall - 8, y - 27, 16, 54, 0, PAPER)
        p.path(f"M{wall - 10} {y - 27}H{wall + 10}M{wall - 10} {y + 27}H{wall + 10}", INK, 5)

    # Who comes to the counter.
    for icon, y, name in (("app", broker, ["your app"]), ("browser", host, ["browser +", "extension"]), ("terminal", 482, ["terminal"]), ("git", 556, ["git, pipes"]), ("editor", 630, ["editor"]), ("ai", 752, ["AI tool"])):
        p.icon(icon, 112, y, 58)
        p.lines(162, y + (11 if len(name) == 1 else -7), name, 30, 36, bold=True, room=190)

    # The two programs that carry things in.
    p.box(500, host - 46, 270, 92, 14, MANILA)
    p.text(635, host + 10, "claimtag-host", 28, bold=True, mono=True, anchor="middle", room=250)
    p.box(500, 404, 270, 338, 14, MANILA)
    p.text(635, 446, "claimtag", 28, bold=True, mono=True, anchor="middle")
    for y, name in ((482, "commands"), (556, "git checks, filter"), (630, "language server"), (704, "hooks")):
        p.text(524, y + 10, name, 28, room=236)

    # The same tool in a container.
    p.box(84, 862, 740, 110, 14, "none", INK, 3.5, 'stroke-dasharray="11 9"')
    p.icon("ai", 140, 917, 58)
    p.text(196, 907, "claimtag run --isolated", 26, bold=True, mono=True)
    p.text(196, 945, "a container whose only way out is claimtagd", 28, room=600)

    # The dark room, the only place with originals. Its drawer is the file on the disk.
    p.box(914, 830, 252, 146, 14, WHITE, INK, 4)
    p.icon("lock", 966, 914, 52)
    p.lines(1014, 894, ["vault file:", "originals", "encrypted"], 26, 33, room=146)
    p.path("M890 124A24 24 0 0 1 914 100H1166A24 24 0 0 1 1190 124V153H890Z", fill=MANILA, colour="none")
    p.path("M890 152H1190V834A24 24 0 0 1 1166 858H914A24 24 0 0 1 890 834Z", fill=INK, colour="none")
    p.text(1040, 136, "claimtagd", 28, bold=True, mono=True, anchor="middle")
    for y, name, does in ((206, "broker", "puts the original in"), (518, "matcher", "finds originals"), (638, "audit log", "never a value"), (794, "gate", "takes secrets out")):
        p.text(1040, y, name, 34, PAPER, bold=True, anchor="middle")
        p.text(1040, y + 35, does, 26, PAPER, anchor="middle", room=270)
    for x in (960, 1040, 1120):
        p.original(x, 330, 62)
    p.text(1040, 408, "vault", 34, PAPER, bold=True, anchor="middle")

    # The ways in.
    p.cord([(312, broker), (888, broker)])
    p.text(635, broker - 18, "127.0.0.1", 26, GREY, mono=True, anchor="middle")
    p.wire([(330, host), (498, host)])
    p.text(408, host - 16, "native", 25, GREY, anchor="middle")
    p.text(408, host + 34, "messaging", 25, GREY, anchor="middle", room=150)
    for y, x in ((482, 306), (556, 316), (630, 268)):
        p.wire([(x, y), (498, y)])
    p.wire([(276, 752), (384, 752), (384, 704), (498, 704)])
    p.wire([(276, 752), (384, 752), (384, gate), (888, gate)])
    p.text(635, gate - 16, "127.0.0.1", 26, GREY, mono=True, anchor="middle")
    p.wire([(772, host), (828, host), (828, socket), (888, socket)])
    p.wire([(772, socket), (850, socket)], arrow=False)
    p.lines(828, socket + 34, ["local", "socket"], 25, 30, fill=GREY, anchor="middle", room=110)

    # The two ways out.
    p.cloud(1436, broker - 4)
    p.pipe([(1190, broker), (1408, broker)])
    p.original(1440, broker, 62)
    p.text(1428, broker + 120, "approved services", 30, bold=True, anchor="middle", room=290)
    p.text(1428, broker + 158, "get the original", 28, anchor="middle", room=290)
    p.cloud(1436, gate - 4)
    p.cord([(1193, gate), (1396, gate)])
    p.tag(1400, gate, high=48, wide=82)
    p.text(1428, gate + 120, "AI services", 30, bold=True, anchor="middle", room=290)
    p.text(1428, gate + 158, "get masks", 28, anchor="middle", room=290)
    return p


def engine():
    p = Picture(1600, 900)
    lanes = (498, 646, 794)
    known, unknown, out = 484, 822, 1160

    # The line of text is a strip of paper, cut in three, that runs through both searches.
    for y in lanes:
        p.path(f"M44 {y - 38}H1534L1562 {y}L1534 {y + 38}H44L56 {y + 25}L44 {y + 12}L56 {y}L44 {y - 12}L56 {y - 25}Z", INK, 3, WHITE)
    p.box(known, 60, 298, 808, 24, INK)
    p.box(unknown, 60, 298, 808, 24, MANILA)
    for y in lanes:
        for x, colour in ((known, PAPER), (unknown, INK)):
            p.path(f"M{x + 6} {y - 38}H{x + 292}M{x + 6} {y + 38}H{x + 292}", colour, 2, more='stroke-dasharray="2 9" opacity="0.6"')

    p.text(66, 128, "A line of text", 38, bold=True)
    p.lines(66, 176, ["on its way", "to an AI tool"], 28, 37, room=400)
    p.icon("terminal", 114, 318, 84)
    p.wire([(176, 318), (300, 318)])
    p.icon("ai", 354, 318, 84)
    p.text(66, lanes[0] + 9, "key " + ENCODED, 25, mono=True, room=400)
    p.text(66, lanes[1] + 9, "DB_PASSWORD=" + UNKNOWN, 25, mono=True, room=400)
    p.text(66, lanes[2] + 9, "commit 9f3c1e7a", 25, mono=True, room=400)

    p.step(1, known + 50, 115, light=True)
    p.lines(known + 90, 128, ["Known", "secrets"], 38, 44, fill=PAPER, bold=True, room=200)
    p.lines(known + 26, 226, ["every original", "in the vault, also", "when encoded"], 28, 37, fill=PAPER, room=256)
    for x in (71, 149, 227):
        p.original(known + x, 374, 62)
    p.box(known + 20, lanes[0] - 48, 258, 96, 9, RED_LIGHT, RED, 4)
    p.text(known + 149, lanes[0] - 10, "decoded:", 26, anchor="middle")
    p.text(known + 149, lanes[0] + 26, ORIGINAL, 26, RED, bold=True, mono=True, anchor="middle", room=240)

    p.step(2, unknown + 50, 115)
    p.lines(unknown + 90, 128, ["Unknown", "secrets"], 38, 44, bold=True, room=200)
    p.lines(unknown + 46, 226, ["encodings undone", "117 kinds of keys", "names and values", "a word, a hash,", "an example?"], 26, 37, room=240)
    for y in (217, 254, 291, 328):
        p.disc(unknown + 31, y, 4.5, INK)
    p.box(unknown + 20, lanes[1] - 48, 258, 96, 9, PAPER)
    p.lines(unknown + 149, lanes[1] - 9, ["a password,", "by its name"], 26, 34, anchor="middle", room=240)
    p.box(unknown + 20, lanes[2] - 48, 258, 96, 9, PAPER)
    p.lines(unknown + 149, lanes[2] - 9, ["only a hash:", "it stays"], 26, 34, anchor="middle", room=240)

    p.text(out, 128, "What comes out", 38, bold=True, room=390)
    p.lines(out, 176, ["a prompt or a commit", "with a secret in it:"], 28, 37, room=390)
    p.add(f'<g transform="translate({out + 112} 300) rotate(-5)">')
    p.box(-106, -33, 212, 66, 10, "none", INK, 5)
    p.text(0, 13, "REFUSED", 36, bold=True, anchor="middle", room=200)
    p.add("</g>")

    p.text(out, lanes[0] - 54, "a mask", 28, bold=True)
    p.text(out, lanes[0] + 9, "key", 25, mono=True)
    p.tag(out + 60, lanes[0], MASK)
    p.text(out, lanes[1] - 54, "a note", 28, bold=True)
    p.text(out, lanes[1] + 9, "DB_PASSWORD=", 25, mono=True)
    p.box(out + 184, lanes[1] - 53, 186, 106, 4, MANILA, INK, 3)
    p.lines(out + 197, lanes[1] - 21, ["[hidden by", "claimtag: a", "value (1)]"], 24, 31, mono=True, room=164)
    p.text(out, lanes[2] - 54, "unchanged", 28, bold=True)
    p.text(out, lanes[2] + 9, "commit 9f3c1e7a", 25, mono=True)
    return p


PICTURES = {"workflow": workflow, "architecture": architecture, "engine": engine}


def draw(name, folder):
    """Writes NAME.svg, and NAME.png beside it."""
    svg = folder / f"{name}.svg"
    svg.write_text(PICTURES[name]().svg(), encoding="utf-8")
    subprocess.run(["rsvg-convert", "--width", "1600", "--output", str(svg.with_suffix(".png")), str(svg)], check=True)


if __name__ == "__main__":
    if len(sys.argv) < 2:
        sys.exit("usage: diagrams.py FOLDER [PICTURE...]")
    for name in sys.argv[2:] or PICTURES:
        draw(name, Path(sys.argv[1]))
