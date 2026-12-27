#!/usr/bin/env python3
"""Draws the logo of claimtag and writes every file that shows it.

    python3 scripts/media/logo.py            all files, into this repository
    python3 scripts/media/logo.py FOLDER     the same below FOLDER, to look first

FORM below is the one setting: it picks a word and the icon that goes with it.

The letters are outlines made of one ring and one bar. They are no font and need
none. At 16 pixels the edges of the keyhole would fall between two pixels, so the
icon is drawn a second time for that size.

Needs rsvg-convert, Pillow and, for the words in social-preview.png, the fonts
Noto Sans and DejaVu Sans Mono. On Ubuntu: librsvg2-bin python3-pil
fonts-noto-core fonts-dejavu-core.
"""
import io
import math
import pathlib
import subprocess
import sys

from PIL import Image

# A: plain, the meaning is in the icon. B: with the line along which a ticket is
# torn. C: one letter is hidden behind dots. D: the i is a tag.
# docs/media/README.md says what the form in use means: change it there as well.
FORM = "A"

INK, GREEN = "#1E2A2B", "#1F7A5C"                # on a light ground
PALE, PALE_GREEN = "#F3EEDF", "#4EBC97"          # on a dark ground
GREEN_ANYWHERE = "#258F6C"                       # stands out from both by 3 to 1
PAPER = "#FBF7EE"

ROOT = pathlib.Path(__file__).resolve().parents[2]


# Shapes. A shape is a list of closed outlines, an outline a list of points (x, y)
# and arcs (x, y, half width, half height, from, to): the middle, and two angles in
# degrees. y points up. An outline that runs against the clock is filled, one that
# runs with it is a hole.

def on(arc, angle):
    x, y, rx, ry = arc[:4]
    return x + rx * math.cos(math.radians(angle)), y + ry * math.sin(math.radians(angle))


def disc(x, y, r):
    return [(x, y, r, r, 0, 360)]


def hole(x, y, r):
    return [(x, y, r, r, 360, 0)]


def placed(shape, k=1, dx=0, dy=0):
    """The shape k times as large, and then moved."""
    return [[(p[0] * k + dx, p[1] * k + dy, *(v * k for v in p[2:4]), *p[4:]) for p in o] for o in shape]


def box(shape):
    """Left, bottom, right, top."""
    points = []
    for p in (p for outline in shape for p in outline):
        if len(p) == 2:
            points.append(p)
        else:
            low, high = sorted(p[4:])
            points += [on(p, a) for a in (low, high, *range(-360, 721, 90)) if low <= a <= high]
    xs, ys = zip(*points)
    return min(xs), min(ys), max(xs), max(ys)


def number(v):
    return f"{round(v, 2) + 0.0:.2f}".rstrip("0").rstrip(".")     # adding 0.0 makes -0.0 a 0.0


def path(shape, left, top):
    """The d of a <path>. In an SVG y points down."""
    def at(x, y):
        return f"{number(x - left)} {number(top - y)}"

    out = []
    for outline in shape:
        last = None
        for p in outline:
            start = p if len(p) == 2 else on(p, p[4])
            if last is None:
                out.append("M" + at(*start))
            elif math.dist(last, start) > .01:
                out.append("L" + at(*start))
            last = start
            if len(p) == 6:
                # The ends of a full turn are the same point: it takes two arcs.
                a, b = p[4:]
                for end in ([(a + b) / 2, b] if abs(b - a) > 180 else [b]):
                    last = on(p, end)
                    out.append(f"A{number(p[2])} {number(p[3])} 0 0 {int(b < a)} {at(*last)}")
        out.append("Z")
    return "".join(out)


# The letters. They stand on y = 0, and a small one is X high. Every slanting cut is
# at 45 degrees, like the corners of the tag.

X = 500
OVER = 8            # what is round goes beyond both lines, or it would look smaller
BAR = 120
CROSS = 100         # a lying bar looks heavier than a standing one
TALL = 720
RING = X / 2 + OVER
HOLE = 150
SIDE = 166          # from the middle of the ring to the bar of a and g
SHIFT = SIDE - HOLE     # the hole sits next to the bar: the ring is thinner where they meet


def cut(p, circle, near):
    """The angle at which a line through p, rising at 45 degrees, leaves a circle (x, y, r)."""
    dx, dy = p[0] - circle[0], p[1] - circle[1]
    half = (dx + dy) / 2
    root = math.sqrt(half ** 2 - (dx ** 2 + dy ** 2 - circle[2] ** 2) / 2)
    ends = [math.degrees(math.atan2(dy + t, dx + t)) % 360 for t in (root - half, -root - half)]
    return min(ends, key=lambda a: abs(a - near))


def letter_c():
    outer, inner = (RING, X / 2, RING), (RING + SHIFT, X / 2, HOLE)
    middle = on((RING + SHIFT / 2, X / 2, *[(RING + HOLE) / 2] * 2), 40)
    o, i = cut(middle, outer, 40), cut(middle, inner, 40)
    return [[(*outer, RING, o, 360 - o), (*inner, HOLE, 360 - i, i)]]


def letter_l():
    return [[(0, 0), (BAR, 0), (BAR, TALL), (0, TALL)]]


def letter_a():
    bar, meet = RING + SIDE, math.degrees(math.acos(SIDE / RING))
    return [[(bar + BAR, 0), (bar + BAR, X), (bar, X), (RING, X / 2, RING, RING, meet, 360 - meet), (bar, 0)],
            hole(RING + SHIFT, X / 2, HOLE)]


def letter_i():
    return [[(0, 0), (BAR, 0), (BAR, X), (0, X)], disc(BAR / 2, X + 134, 74)]


def letter_m():
    wide, thick, high = 184, 115, 200           # an opening, a bar, the arch above it
    top, second = X + OVER, 2 * thick + wide    # where the second opening begins
    peak = wide * .54                           # the highest point of an arch, from its opening
    right, left = wide + thick - peak, peak + thick * .8
    valley = math.degrees(math.acos((thick + wide) / (right + left)))
    r = peak ** 2 / 100 + 25                    # the first arch leaves the bar 50 below its top
    notch = 180 - math.degrees(math.acos(peak / r))
    inside = (top - 202, wide / 2, 98, 180, 0)
    return [[(0, 0), (thick, 0), (thick + wide / 2, *inside), (thick + wide, 0),
             (second, 0), (second + wide / 2, *inside), (second + wide, 0), (second + wide + thick, 0),
             (second + peak, top - high, right, high, 0, 90),
             (second + peak, top - high, left, high, 90, 180 - valley),
             (thick + peak, top - high, right, high, valley, 90),
             (thick + peak, top - r, r, r, 90, notch), (thick, X), (0, X)]]


def letter_t():
    left, right, foot, r = 70, 70 + BAR, -6, 56
    end, arm = right + 90, right + 102
    return [[(end, foot), (end, foot + 98.5), (right + r, foot + 98.5 + r, r, r, 270, 180),
             (right, X - CROSS), (arm, X - CROSS), (arm, X), (right, X), (right, 655), (left, 655),
             (left, X), (0, X), (0, X - CROSS), (left, X - CROSS),
             (left + r + BAR, foot + r + BAR, r + BAR, r + BAR, 180, 270)]]


def letter_g():
    # Its bar and tail are a little thinner than those of the a: there is more of them.
    thick, low, tail = 112, -205, 100
    bar, meet = RING + SIDE, math.degrees(math.acos(SIDE / RING))
    outer = (bar + thick - 268, low + 268, 268)
    inner = (bar - 152, low + tail + 152, 152)
    middle = on(((outer[0] + inner[0]) / 2, (outer[1] + inner[1]) / 2, 210, 210), 217)
    return [[(bar + thick, outer[1]), (bar + thick, X), (bar, X), (RING, X / 2, RING, RING, meet, 360 - meet),
             (*inner, 152, 360, cut(middle, inner, 217)), (*outer, 268, cut(middle, outer, 217), 360)],
            hole(RING + SHIFT, X / 2, HOLE)]


def spelled(i=None, beside=124, apart=79):
    """The eight letters in their places. beside: the room on both sides of the i;
    apart: that between the two halves. The distances differ so that the white
    between the letters looks the same: less beside what is round or open."""
    out, at = [], 0
    for shape, room in zip((letter_c(), letter_l(), letter_a(), i or letter_i(), letter_m(), letter_t(), letter_a(), letter_g()),
                           (0, 82, 105, beside, beside, apart, 66, 105)):
        left, _, right, _ = box(shape)
        out.append(placed(shape, dx=at + room - left))
        at += room + right - left
    return out


# The icon: a tag in a square of 16, as high as the square.

def tag(left=2, right=14, top=16, corner=3):
    return [(left, 0), (right, 0), (right, top - corner), (right - corner, top), (left + corner, top), (left, top - corner)]


def keyhole(x, y, r, neck, foot, end):
    down = math.degrees(math.asin(neck / 2 / r))
    return [(x + foot / 2, end), (x - foot / 2, end), (x, y, r, r, 270 - down, down - 90)]


def dots(count, size, x, low, high):
    """Dots one above the other."""
    step = (high - low - size) / (count - 1)
    return [disc(x, low + size / 2 + n * step, size / 2) for n in range(count)]


def key_icon():
    # The keyhole sits where a tag has its eyelet.
    return [tag(), keyhole(8, 11.3, 2.7, 1.8, 3.4, 5.7)]


def key_icon_16():
    return [tag(), keyhole(8, 11, 3, 2, 4, 5)]


def tear_icon():
    sides = [(2, 0), (14, 0), (14, 4, .8, .8, 270, 90), *tag()[2:], (2, 4, .8, .8, 90, -90)]
    return [sides, hole(8, 12.5, 1.5), *(hole(x, 4, .8) for x in (5, 8, 11))]


def tear_icon_16():
    sides = [(2, 0), (14, 0), (14, 4), (13, 4), (13, 5), (14, 5), *tag()[2:], (2, 5), (3, 5), (3, 4), (2, 4)]
    return [sides, hole(8, 12, 1.2), *([(x, 4), (x, 5), (x + 2, 5), (x + 2, 4)] for x in (4, 7, 10))]


def dots_icon():
    return [tag(), *(hole(x, y, 1.2) for x, y in ((8, 13), (5, 7), (8, 7), (11, 7)))]


# The forms: the letters in ink, those in green, the icon, the icon at 16 pixels.

def plain():
    word = spelled()
    return word[:5], word[5:], key_icon(), key_icon_16()


def torn():
    word = spelled(apart=205)
    line = dots(8, 56, (box(word[4])[2] + box(word[5])[0]) / 2 + 8, -205, TALL)
    return word[:5] + [line], word[5:], tear_icon(), tear_icon_16()


def hidden():
    word = spelled(dots(4, 132, 0, -OVER, 708), 113.5)
    return word[:3] + word[4:], word[3:4], dots_icon(), dots_icon()


def tagged():
    word = spelled([tag(0, 164, 708, 43), keyhole(82, 605, 48, 34, 60, 437)], 138)
    return word[:3] + word[4:], word[3:4], key_icon(), key_icon_16()


INKED, GREENED, ICON, ICON_16 = {"A": plain, "B": torn, "C": hidden, "D": tagged}[FORM]()

# Below the icon where its ground may be light or dark, so that the hole stays light.
BEHIND = [[(3.6, 2), (12.4, 2), (12.4, 14.3), (3.6, 14.3)]]


def together(shapes):
    return [outline for shape in shapes for outline in shape]


def svg(parts, view=None):
    """parts: shapes, each with its colour. view: what is shown, if it is not just what they fill."""
    left, bottom, right, top = view or box(together(shape for shape, _ in parts))
    wide, high = number(right - left), number(top - bottom)
    paths = "".join(f'<path fill="{colour}" d="{path(shape, left, top)}"/>' for shape, colour in parts)
    return (f'<svg xmlns="http://www.w3.org/2000/svg" width="{wide}" height="{high}" viewBox="0 0 {wide} {high}" role="img">'
            f"<title>claimtag</title>{paths}</svg>\n")


def logo(ink, green, icon=True):
    """The word, and in front of it the icon, which is as high as the l."""
    inked, greened = (placed(together(half), .2, 150 if icon else 0) for half in (INKED, GREENED))
    if icon:
        greened = placed(ICON, TALL * .2 / 16, -18) + greened
    return svg([(greened + inked, ink)] if ink == green else [(greened, green), (inked, ink)])


def square(size, margin=0):
    """The icon alone, for a ground that nobody knows."""
    k, shape = (size - 2 * margin) / 16, ICON_16 if size == 16 else ICON
    return svg([(placed(BEHIND, k, margin, margin), "#FFFFFF"), (placed(shape, k, margin, margin), GREEN_ANYWHERE)],
               (0, 0, size, size))


def plugin_icon(green):
    # JetBrains: 40 by 40, an upright shape 36 high. Half a pixel to the left, its sides are sharp.
    return svg([(placed(ICON, 2.25, 1.5, 2), green)], (0, 0, 40, 40))


def preview():
    """What a link to the repository shows: the name, what it is for, and a line of a .env file
    before and after. Most places show it 400 pixels wide, so there is little on it and it is large."""
    was, now, left, text = 415, 515, 418, 492      # the middles of the two lines, their labels, the words in them

    def words(x, y, what, colour):
        return f'<text x="{x}" y="{y + 17}" font-family="DejaVu Sans Mono" font-weight="bold" font-size="48" fill="{colour}">{what}</text>'

    name = logo(INK, GREEN).split("</title>")[1].replace("</svg>", "")
    return f"""<svg xmlns="http://www.w3.org/2000/svg" width="1280" height="640" viewBox="0 0 1280 640">
<rect width="1280" height="640" fill="{PAPER}"/>
<g transform="translate(80 70) scale(.71)">{name}</g>
<text x="78" y="286" font-family="Noto Sans" font-size="54" fill="{INK}">Keeps your real secrets away from AI tools.</text>
<rect x="80" y="344" width="1120" height="242" rx="18" fill="#16201F"/>
{words(112, was, "\u2212", "#E58A7A")}{words(170, was, "API_KEY=", "#9AA5A2")}
<rect x="{left}" y="{was - 41}" width="562" height="82" rx="8" fill="#F8DDD6" stroke="#D9614D" stroke-width="4"/>
<g transform="translate({left + 38} {was + 2}) scale(.74) rotate(-45)" fill="none" stroke="#B93A26" stroke-width="8" stroke-linecap="round" stroke-linejoin="round"><circle cx="-15" cy="0" r="11.5"/><path d="M-3 0H28V11M17 0V8"/></g>
{words(text, was, "FAKE-7Q2-EXAMPLE", "#B93A26")}
{words(112, now, "+", PALE_GREEN)}{words(170, now, "API_KEY=", PALE)}
<path d="M{left + 25} {now - 41}h707q8 0 8 8v66q0 8 -8 8h-707l-25 -25v-32z" fill="#D8EEE4" stroke="{PALE_GREEN}" stroke-width="4"/>
<circle cx="{left + 34}" cy="{now}" r="10" fill="#16201F" stroke="{GREEN}" stroke-width="4"/>
{words(text, now, "ctag_k3v7x2m4q5w6z3b6\u2026", GREEN)}
</svg>
"""


def png(text):
    """The drawing in its own size. Pillow writes the same bytes each time, and fewer of them."""
    drawn = subprocess.run(["rsvg-convert"], input=text.encode(), capture_output=True, check=True).stdout
    out = io.BytesIO()
    image = Image.open(io.BytesIO(drawn))
    image.save(out, "PNG", optimize=True)
    return out.getvalue()


def files():
    media, extension, jetbrains = "docs/media/", "extension/public/", "editors/jetbrains/src/main/resources/META-INF/"
    light, dark = logo(INK, GREEN), logo(PALE, PALE_GREEN)
    listed = png(square(512, 32))        # in a list beside others, where a margin is usual
    return {
        media + "logo.svg": light,
        media + "logo-dark.svg": dark,
        media + "logo-mono.svg": logo("currentColor", "currentColor"),
        media + "wordmark.svg": logo(INK, GREEN, icon=False),
        media + "wordmark-dark.svg": logo(PALE, PALE_GREEN, icon=False),
        media + "icon.svg": square(128),
        media + "icon.png": listed,
        media + "social-preview.png": png(preview()),
        # A button of a browser has no room to give away. Chrome's store wants a margin at 128.
        **{f"{extension}icon/{size}.png": png(square(size)) for size in (16, 32, 48, 96)},
        extension + "icon/128.png": png(square(128, 8)),
        extension + "logo.svg": light,
        extension + "logo-dark.svg": dark,
        "editors/vscode/icon.png": png(square(256, 16)),
        jetbrains + "pluginIcon.svg": plugin_icon(GREEN),
        jetbrains + "pluginIcon_dark.svg": plugin_icon(PALE_GREEN),
        "plugins/claude-code/.claude-plugin/icon.png": listed,
        "plugins/codex/assets/logo.png": listed,
        "plugins/codex/assets/icon.png": png(square(128)),
    }


def main():
    # A font that is missing is replaced in silence.
    for font in ("Noto Sans", "DejaVu Sans Mono"):
        if not subprocess.run(["fc-list", font], capture_output=True, check=True).stdout:
            sys.exit(f"the font {font} is missing")
    folder = pathlib.Path(sys.argv[1]) if len(sys.argv) > 1 else ROOT
    for name, content in files().items():
        content = content.encode() if isinstance(content, str) else content
        if name.endswith(".svg") and len(content) > 4000:
            sys.exit(f"{name}: {len(content)} bytes are too many for a logo")
        (folder / name).parent.mkdir(parents=True, exist_ok=True)
        (folder / name).write_bytes(content)
        print(f"{len(content):7}  {name}")


if __name__ == "__main__":
    main()
