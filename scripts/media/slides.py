#!/usr/bin/env python3
"""Writes the presentation, docs/presentation/claimtag.pptx.

    sh scripts/media/slides.sh         makes claimtag.pptx and claimtag.pdf

The PPTX is written here part by part, and LibreOffice prints the PDF from it. So
there is one source, and the two files cannot say different things. The other way
round was tried: out of a flat ODP LibreOffice makes a PPTX in which the tag has lost
its colour, without a theme and without layouts that somebody could go on with.

A slide is 1600 wide and 900 high, the unit of diagrams.py; five of them are three
points. What is drawn is drawn with the tools of that file and becomes real shapes.
In a text, `this` is set as a command and **this** is bold.

A text that needs more room than its box has ends the script. What the slides take
from the documents is looked up there: if a document says it no longer, that is
printed at the end, with the slide to look at.
"""
import math
import re
import sys
import xml.etree.ElementTree as ET
import zipfile
from pathlib import Path
from xml.sax.saxutils import escape, quoteattr

from PIL import Image, ImageChops

from diagrams import GREEN, GREEN_LIGHT, GREY, INK, MANILA, MASK, MONO, ORIGINAL, PAPER, RED, RED_LIGHT, SANS, WHITE, Picture, width_of

DARK = "#16201F"  # the ground of a terminal
UNIT = 7620  # EMU, the unit of the file, in one of ours
CAPTION, SMALL, TEXT, WORD, TITLE = 20, 25, 30, 40, 50  # 12, 15, 18, 24 and 30 points

# Colours have names in the file, so that a change of the theme changes every slide.
THEME = {"dk1": INK, "lt1": PAPER, "dk2": GREY, "lt2": MANILA, "accent1": DARK, "accent2": GREEN, "accent3": GREEN_LIGHT,
         "accent4": RED, "accent5": RED_LIGHT, "accent6": WHITE, "hlink": INK, "folHlink": GREY}
NAMES = {INK: "tx1", PAPER: "bg1", GREY: "tx2", MANILA: "bg2", **{c: n for n, c in THEME.items() if n.startswith("accent")}}

# The tag on the left of every slide, and the room beside it.
TAG, CUT = (44, 44, 416, 812), 58
LEFT, TOP, WIDE, FLOOR = 504, 44, 1052, 856

SPACES = ('xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" '
          'xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"')
KIND = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
HEAD = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n'


# ---------------------------------------------------------------- text

def pieces(text):
    """A text in parts that are set alike: (words, bold, mono)."""
    for part in re.split(r"(`[^`]+`|\*\*[^*]+\*\*)", text):
        if part.startswith("`"):
            yield part[1:-1], False, True
        elif part:
            bold = part.startswith("**")
            yield (part[2:-2] if bold else part).replace("'", "\u2019"), bold, False


def whole(text):
    """No paragraph ends with one short word on a line of its own. A command is left as it is: it may be copied."""
    if "\n" in text:
        return text
    head, blank, tail = text.rpartition(" ")
    return f"{head}\u00a0{tail}" if blank and len(tail) < 7 and head.count("`") % 2 == 0 and "`" not in tail else text


def points(size, mono=False):
    """A size in hundredths of a point. The letters of the mono font are larger, so it is set a little smaller."""
    return round(size * 0.6 * (0.94 if mono else 1)) * 100


def height_of(paragraphs, size, room, bold=False, mono=False, spacing=1.0, gap=0):
    """How high the paragraphs are when they are broken to fit the room."""
    high = -gap
    for text in paragraphs if mono else map(whole, paragraphs):
        high += gap
        for line in text.split("\n"):
            words, glued = [], False
            for part, b, m in pieces(line):
                for token in re.findall(r"[ ]+|[^ ]+", part):
                    if token[0] == " ":
                        glued = False
                        continue
                    # No two programs measure a letter alike, so a hundredth is kept free.
                    wide = width_of(token, points(size, m and not mono) / 60, bold or b, mono or m) * 1.01
                    if glued:
                        words[-1] += wide
                    else:
                        words.append(wide)
                    glued = True
            blank, n, x = width_of(" ", size, bold, mono), 1, 0
            for wide in words:
                if wide > room:
                    sys.exit(f"a word of {text!r} is {wide:.0f} wide and has room for {room}")
                if x and x + blank + wide > room:
                    n, x = n + 1, wide
                else:
                    x += wide + (blank if x else 0)
            high += n * size * (1.164 if mono else 1.362) * spacing
    return high


def runs(text, size=None, fill=None, bold=False, mono=False, link=""):
    """The parts of one paragraph. Without a size and a colour they have those of their placeholder."""
    out, letters = [], "+mn-lt" if size else ""
    for i, line in enumerate((text if mono else whole(text)).split("\n")):
        if i:
            out.append('<a:br><a:rPr lang="en-GB"/></a:br>')
        for part, b, m in ([(line, False, False)] if mono else pieces(line)):
            m = m or mono
            how = (f' sz="{points(size) if mono or not m else points(size, True)}"' if size else ' sz="1700"' if m else "") + (' b="1"' if bold or b else "") + (' noProof="1"' if m else "")
            face, kind = (MONO, ' pitchFamily="49" charset="0"') if m else (letters, "")
            inside = (f"<a:solidFill>{colour(fill)}</a:solidFill>" if fill else "") + (f'<a:latin typeface="{face}"{kind}/><a:cs typeface="{face.replace("mn-lt", "mn-cs")}"{kind}/>' if face else "") + link
            out.append(f'<a:r><a:rPr lang="en-GB"{how} dirty="0">{inside}</a:rPr><a:t>{escape(part)}</a:t></a:r>')
    return "".join(out)


def body(paragraphs, size, fill, bold=False, mono=False, align="l", anchor="t", spacing=1.0, gap=0, inset=(0, 0, 0, 0), more="", link=""):
    """The text of a shape."""
    l, t, r, b = (round(v * UNIT) for v in inset)
    out = [f'<p:txBody><a:bodyPr wrap="square" lIns="{l}" tIns="{t}" rIns="{r}" bIns="{b}" rtlCol="0" anchor="{anchor}"{more}><a:noAutofit/></a:bodyPr><a:lstStyle/>']
    for i, text in enumerate(paragraphs):
        before = f'<a:spcBef><a:spcPts val="{round(gap * 60)}"/></a:spcBef>' if i and gap else ""
        out.append(f'<a:p><a:pPr algn="{align}"><a:lnSpc><a:spcPct val="{round(spacing * 100000)}"/></a:lnSpc>{before}</a:pPr>{runs(text, size, fill, bold, mono, link)}</a:p>')
    return "".join(out) + "</p:txBody>"


# ---------------------------------------------------------------- shapes

def colour(value):
    return f'<a:schemeClr val="{NAMES[value]}"/>'


def paint(value):
    return "<a:noFill/>" if value in (None, "none") else f"<a:solidFill>{colour(value)}</a:solidFill>"


def frame(x, y, w, h, tag="a"):
    return f'<{tag}:xfrm><a:off x="{round(x * UNIT)}" y="{round(y * UNIT)}"/><a:ext cx="{round(w * UNIT)}" cy="{round(h * UNIT)}"/></{tag}:xfrm>'


def times(m, t):
    a, b, c, d, e, f = m
    return (a * t[0] + c * t[1], b * t[0] + d * t[1], a * t[2] + c * t[3], b * t[2] + d * t[3], a * t[4] + c * t[5] + e, b * t[4] + d * t[5] + f)


def matrix(text):
    """The transform of an SVG element, as six numbers."""
    m = (1, 0, 0, 1, 0, 0)
    for name, given in re.findall(r"(\w+)\(([^)]*)\)", text or ""):
        v = [float(n) for n in re.split(r"[\s,]+", given.strip())]
        c, s = math.cos(math.radians(v[0])), math.sin(math.radians(v[0]))
        m = times(m, {"translate": (1, 0, 0, 1, v[0], v[-1]), "scale": (v[0], 0, 0, v[-1], 0, 0), "rotate": (c, s, -s, c, 0, 0)}[name])
    return m


def arc(x1, y1, rx, ry, turn, large, sweep, x2, y2):
    """An arc of an SVG path as Bézier curves, by the formulas of the SVG standard."""
    c, s = math.cos(math.radians(turn)), math.sin(math.radians(turn))
    xp, yp = (c * (x1 - x2) + s * (y1 - y2)) / 2, (c * (y1 - y2) - s * (x1 - x2)) / 2
    grow = max(1, math.sqrt((xp / rx) ** 2 + (yp / ry) ** 2))
    rx, ry = rx * grow, ry * grow
    low = (rx * yp) ** 2 + (ry * xp) ** 2
    k = math.sqrt(max(0, ((rx * ry) ** 2 - low) / low)) * (-1 if large == sweep else 1)
    ox, oy = k * rx * yp / ry, -k * ry * xp / rx
    cx, cy = c * ox - s * oy + (x1 + x2) / 2, s * ox + c * oy + (y1 + y2) / 2
    start, end = math.atan2((yp - oy) / ry, (xp - ox) / rx), math.atan2((-yp - oy) / ry, (-xp - ox) / rx)
    if sweep and end < start:
        end += 2 * math.pi
    if not sweep and end > start:
        end -= 2 * math.pi
    n = max(1, math.ceil(abs(end - start) / (math.pi / 2) - 1e-6))
    step = (end - start) / n
    t = 4 / 3 * math.tan(step / 4)
    for i in range(n):
        u, v = start + i * step, start + (i + 1) * step
        on = [(math.cos(u) - t * math.sin(u), math.sin(u) + t * math.cos(u)), (math.cos(v) + t * math.sin(v), math.sin(v) - t * math.cos(v)), (math.cos(v), math.sin(v))]
        yield "C", [(cx + rx * c * p - ry * s * q, cy + rx * s * p + ry * c * q) for p, q in on]


def steps_of(d):
    """An SVG path as steps with points: M and L with one, Q with two, C with three, Z with none."""
    tokens = re.findall(r"[A-Za-z]|-?(?:\d+\.?\d*|\.\d+)(?:e-?\d+)?", d)
    out, x, y, first, i = [], 0.0, 0.0, (0.0, 0.0), 0
    need = {"M": 2, "L": 2, "H": 1, "V": 1, "Q": 4, "C": 6, "A": 7, "Z": 0}
    while i < len(tokens):
        name = tokens[i]
        if name not in need:
            sys.exit(f"the path {d[:40]!r} has the step {name!r}, which is not known here")
        i += 1
        while True:
            v = [float(n) for n in tokens[i:i + need[name]]]
            i += need[name]
            if name == "Z":
                out.append(("Z", []))
                x, y = first
                break
            if name == "A":
                out += arc(x, y, *v)
            elif name in "HV":
                out.append(("L", [(v[0], y) if name == "H" else (x, v[0])]))
            else:
                out.append((name, list(zip(v[::2], v[1::2]))))
            x, y = out[-1][1][-1]
            if name == "M":
                first = (x, y)
            if i >= len(tokens) or tokens[i].isalpha():
                break
    return out


def geometry(steps, filled):
    """A free form in the file, and the box around it."""
    xs, ys = zip(*(p for _, ps in steps for p in ps))
    x, y, w, h = min(xs), min(ys), max(xs) - min(xs), max(ys) - min(ys)
    names = {"M": "moveTo", "L": "lnTo", "Q": "quadBezTo", "C": "cubicBezTo"}
    out = []
    for name, ps in steps:
        out.append("<a:close/>" if name == "Z" else f"<a:{names[name]}>" + "".join(f'<a:pt x="{round((px - x) * UNIT)}" y="{round((py - y) * UNIT)}"/>' for px, py in ps) + f"</a:{names[name]}>")
    return (x, y, w, h), (f'<a:custGeom><a:avLst/><a:gdLst/><a:ahLst/><a:cxnLst/><a:rect l="0" t="0" r="r" b="b"/><a:pathLst><a:path w="{round(w * UNIT)}" h="{round(h * UNIT)}"'
                          f'{"" if filled else chr(32) + chr(102) + "ill=" + chr(34) + "none" + chr(34)}>{"".join(out)}</a:path></a:pathLst></a:custGeom>')


def preset(name, *adjust):
    return f'<a:prstGeom prst="{name}"><a:avLst>' + "".join(f'<a:gd name="{n}" fmla="val {round(v)}"/>' for n, v in adjust) + "</a:avLst></a:prstGeom>"


def rounded(w, h, r):
    return preset("roundRect", ("adj", min(50000, r / min(w, h) * 100000))) if r else preset("rect")


NUMBER = '<a:p><a:fld id="{6B1C2D3E-4F50-4A61-8B72-9C83AD94BEA5}" type="slidenum"><a:rPr lang="en-GB"/><a:t>‹#›</a:t></a:fld><a:endParaRPr lang="en-GB"/></a:p>'


class Page:
    """What slides and layouts have in common: a list of shapes with numbers of their own."""

    def __init__(self):
        self.parts, self.links, self.last = [], [], 1

    def number(self):
        self.last += 1
        return self.last

    def link(self, kind, target, outside=False):
        if (kind, target, outside) not in self.links:
            self.links.append((kind, target, outside))
        return f"rId{self.links.index((kind, target, outside)) + 1}"

    def known(self, name, alt=None, quiet=False):
        """Number, name and alternative text of a shape. A quiet one is passed over when the slide is read aloud."""
        inside = ('<a:extLst><a:ext uri="{C183D7F6-B498-43B3-948B-1728B52AA6E4}"><adec:decorative xmlns:adec="http://schemas.microsoft.com/office/drawing/2017/decorative" val="1"/>'
                  "</a:ext></a:extLst>") if quiet else ""
        return f'<p:cNvPr id="{self.number()}" name={quoteattr(name)}' + (f" descr={quoteattr(alt)}" if alt else "") + (f">{inside}</p:cNvPr>" if inside else "/>")

    def shape(self, name, box, form, fill=None, line=None, thick=0, dash=(), text="", cap="rnd", plain=False, quiet=False):
        dashes = "<a:custDash>" + "".join(f'<a:ds d="{round(a / thick * 100000)}" sp="{round(b / thick * 100000)}"/>' for a, b in [dash]) + "</a:custDash>" if dash else ""
        edge = f'<a:ln w="{round(thick * UNIT)}" cap="{cap}">{paint(line)}{dashes}<a:round/></a:ln>' if line and line != "none" else "<a:ln><a:noFill/></a:ln>"
        return (f'<p:sp><p:nvSpPr>{self.known(name, quiet=quiet)}<p:cNvSpPr{" txBox=" + chr(34) + "1" + chr(34) if plain else ""}/><p:nvPr/></p:nvSpPr><p:spPr>{frame(*box)}{form}{paint(fill)}{edge}</p:spPr>'
                + (text or '<p:txBody><a:bodyPr rtlCol="0" anchor="ctr"/><a:lstStyle/><a:p><a:endParaRPr lang="en-GB"/></a:p></p:txBody>') + "</p:sp>")

    def from_svg(self, node, m, given, boxes):
        """The shapes of a drawing. Knows what diagrams.py and logo.py write, and no more of SVG than that."""
        tag = node.tag.split("}")[-1]
        have = {**given, **node.attrib}
        m = times(m, matrix(node.attrib.get("transform")))
        size = math.sqrt(abs(m[0] * m[3] - m[1] * m[2]))
        at = lambda x, y: (m[0] * x + m[2] * y + m[4], m[1] * x + m[3] * y + m[5])
        v = lambda key: float(node.attrib.get(key, 0))
        look = dict(fill=have.get("fill", INK), line=have.get("stroke"), thick=float(have.get("stroke-width", 1)) * size, cap={"butt": "flat"}.get(have.get("stroke-linecap"), "rnd"))
        if have.get("stroke-dasharray"):
            look["dash"] = [float(n) * size for n in have["stroke-dasharray"].split()]
        if tag in ("g", "svg"):
            keep = {k: x for k, x in have.items() if k not in ("transform", "width", "height", "viewBox")}
            return "".join(self.from_svg(child, m, keep, boxes) for child in node)
        if tag == "title" or tag == "text" and not node.text:
            return ""
        if tag == "text":
            letters, bold, mono = float(have["font-size"]) * size, have.get("font-weight") == "700", have["font-family"] == MONO
            wide, (x, y) = width_of(node.text, letters, bold, mono) * 1.04 + 4, at(v("x"), v("y"))
            side = {"start": 0, "middle": 0.5, "end": 1}[have.get("text-anchor", "start")]
            box = (x - wide * side, y - letters * (0.928 if mono else 1.069), wide, letters * 1.362)
            boxes.append(box)
            return self.shape(node.text, box, preset("rect"), plain=True, text=body([node.text], letters, have["fill"], bold, mono, {0: "l", 0.5: "ctr", 1: "r"}[side]).replace('wrap="square"', 'wrap="none"'))
        if tag == "circle":
            (x, y), r = at(v("cx"), v("cy")), v("r") * size
            box, form = (x - r, y - r, 2 * r, 2 * r), preset("ellipse")
        elif tag == "rect" and abs(m[1]) < 1e-9:
            (x, y), w, h = at(v("x"), v("y")), v("width") * size, v("height") * size
            box, form = (x, y, w, h), rounded(w, h, v("rx") * size)
        else:
            d = have["d"] if tag == "path" else f"M{v('x')} {v('y')}H{v('x') + v('width')}V{v('y') + v('height')}H{v('x')}Z"
            box, form = geometry([(name, [at(*p) for p in ps]) for name, ps in steps_of(d)], look["fill"] != "none")
        boxes.append(box)
        return self.shape(tag, box, form, **look)

    def draw(self, drawing, alt=None, name="Drawing", place=(0, 0, 1)):
        """A drawing as one group of shapes. With an alternative text it says something, without one it is only decoration."""
        x, y, scale = place
        svg = drawing if isinstance(drawing, str) else '<svg xmlns="http://www.w3.org/2000/svg">' + "".join(drawing.out) + "</svg>"
        head, boxes = self.known(name, alt, quiet=not alt), []
        inside = self.from_svg(ET.fromstring(svg), (scale, 0, 0, scale, x, y), {}, boxes)
        l, t = min(b[0] for b in boxes), min(b[1] for b in boxes)
        w, h = max(b[0] + b[2] for b in boxes) - l, max(b[1] + b[3] for b in boxes) - t
        l, t, w, h = (round(n * UNIT) for n in (l, t, w, h))
        self.parts.append(f'<p:grpSp><p:nvGrpSpPr>{head}<p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="{l}" y="{t}"/><a:ext cx="{w}" cy="{h}"/>'
                          f'<a:chOff x="{l}" y="{t}"/><a:chExt cx="{w}" cy="{h}"/></a:xfrm></p:grpSpPr>{inside}</p:grpSp>')

    def holder(self, name, kind, box=None, look="", text="", words=None):
        """A placeholder. On a layout it has a box and a look, on a slide only its text."""
        said = words if words is not None else f'<a:p><a:r><a:rPr lang="en-GB"/><a:t>{escape(text)}</a:t></a:r></a:p>'
        self.parts.append(f'<p:sp><p:nvSpPr>{self.known(name)}<p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph {kind}/></p:nvPr></p:nvSpPr>'
                          f'<p:spPr>{frame(*box) + preset("rect") if box else ""}</p:spPr><p:txBody>{look or "<a:bodyPr/><a:lstStyle/>"}{said}</p:txBody></p:sp>')

    def tree(self):
        return ('<p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/>'
                '<a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>' + "".join(self.parts) + "</p:spTree>")


class Drawing(Picture):
    """The tools of diagrams.py without the frame that goes round a picture."""

    def __init__(self):
        self.out = []


class Slide(Page):
    def __init__(self, title, words=(), notes="", layout=2):
        super().__init__()
        self.title, self.notes, self.layout = title.replace("\n", " "), notes, layout
        self.link("slideLayout", f"../slideLayouts/slideLayout{layout}.xml")
        if layout == 2:
            high = height_of([title], TITLE, 352, bold=True, spacing=0.9)
            if high > 126:
                sys.exit(f"the title {title!r} has more than two lines")
            if height_of(words, TEXT, 344, gap=18) > 440:
                sys.exit(f"the words beside {title!r} do not fit on the tag")
        self.holder("Title", 'type="title"' if layout == 2 else 'type="ctrTitle"', words=f"<a:p>{runs(title)}</a:p>")
        self.holder("Text", 'type="body" idx="1"' if layout == 2 else 'type="subTitle" idx="1"', words="".join(f"<a:p>{runs(w)}</a:p>" for w in words) or '<a:p><a:endParaRPr lang="en-GB"/></a:p>')
        if layout == 2:
            self.holder("Number", 'type="sldNum" sz="quarter" idx="12"', words=NUMBER)

    def words(self, x, y, w, h, paragraphs, size=TEXT, fill=INK, bold=False, mono=False, align="l", anchor="t", spacing=1.0, gap=12, ground=None, line=None, r=0, inset=(0, 0, 0, 0), url=None):
        """A box with a text in it that is broken by itself. Returns the height that the text needs."""
        if isinstance(paragraphs, str):
            paragraphs = [paragraphs]
        need = height_of(paragraphs, size, w - inset[0] - inset[2], bold, mono, spacing, gap)
        if need > h - inset[1] - inset[3] + 1:
            sys.exit(f"{paragraphs[0]!r} needs {need:.0f} and has room for {h - inset[1] - inset[3]:.0f}")
        link = f'<a:hlinkClick r:id="{self.link("hyperlink", url, True)}"/>' if url else ""
        self.parts.append(self.shape("Text: " + re.sub(r"[`*]", "", paragraphs[0])[:40], (x, y, w, h), rounded(w, h, r), ground, line, 3 if line else 0, plain=not ground,
                                     text=body(paragraphs, size, fill, bold, mono, align, anchor, spacing, gap, inset, link=link)))
        return need

    def command(self, x, y, w, lines, size=SMALL):
        """A dark bar with a command in it. Returns its height."""
        lines = [lines] if isinstance(lines, str) else lines
        high = len(lines) * size * 1.164 * 1.1 + 26
        self.words(x, y, w, high, lines, size, PAPER, mono=True, anchor="ctr", spacing=1.1, gap=0, ground=DARK, r=10, inset=(18, 6, 6, 6))
        return high

    def picture(self, file, x, y, alt, w, h, part="all"):
        """A picture without its margin, as large as the room allows. Returns the size that it gets."""
        l, t, r, b, full = cut(file, part)
        room, w = w, min(w, h * (r - l) / (b - t))
        h = w * (b - t) / (r - l)
        x += (room - w) / 2
        PICTURES.setdefault(file.name, file)
        edge = f'<a:ln w="{round(1.5 * UNIT)}">{paint(INK)}<a:miter lim="800000"/></a:ln>' if part == "popup" else ""
        off = " ".join(f'{k}="{round(v * 100000)}"' for k, v in zip("ltrb", (l / full[0], t / full[1], 1 - r / full[0], 1 - b / full[1])))
        self.parts.append(f'<p:pic><p:nvPicPr>{self.known("Picture: " + file.stem, alt)}<p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr>'
                          f'<p:blipFill><a:blip r:embed="{self.link("image", "../media/" + file.name)}"/><a:srcRect {off}/><a:stretch><a:fillRect/></a:stretch></p:blipFill>'
                          f'<p:spPr>{frame(x, y, w, h)}{preset("rect")}{edge}</p:spPr></p:pic>')
        return w, h

    def table(self, x, y, widths, rows, high, name, alt):
        """A real table that is as high as given. The first row is its head."""
        needs = [max(height_of([text], SMALL, w - 24, i == 0 or j == 0, spacing=0.95) for j, (text, w) in enumerate(zip(row, widths))) for i, row in enumerate(rows)]
        spare = (high - sum(needs)) / (len(rows) - 0.5)
        if spare < 16:
            sys.exit(f"the table {name!r} is {16 - spare:.0f} too high in each row")
        heights = [need + (spare / 2 if i == 0 else spare) for i, need in enumerate(needs)]
        cell = lambda text, i, j: (body([text], SMALL, INK, bold=i == 0 or j == 0).replace("p:txBody", "a:txBody").split("<a:bodyPr")[0] + "<a:bodyPr/><a:lstStyle/>"
                                   + body([text], SMALL, INK, bold=i == 0 or j == 0, spacing=0.95).split("<a:lstStyle/>")[1].replace("p:txBody", "a:txBody"))
        edge = lambda side, on: f'<a:{side} w="{2 * UNIT}">{paint(INK if on == 2 else MANILA)}</a:{side}>' if on else f'<a:{side} w="0"><a:noFill/></a:{side}>'
        out = []
        for i, (row, high) in enumerate(zip(rows, heights)):
            cells = []
            for j, text in enumerate(row):
                cells.append(f'<a:tc>{cell(text, i, j)}<a:tcPr marL="0" marR="{24 * UNIT}" marT="{6 * UNIT}" marB="{6 * UNIT}" anchor="ctr">'
                             + edge("lnL", 0) + edge("lnR", 0) + edge("lnT", 0) + edge("lnB", 2 if i == 0 else 1) + "<a:noFill/></a:tcPr></a:tc>")
            out.append(f'<a:tr h="{round(high * UNIT)}">{"".join(cells)}</a:tr>')
        self.parts.append(f'<p:graphicFrame><p:nvGraphicFramePr>{self.known(name, alt)}<p:cNvGraphicFramePr><a:graphicFrameLocks noGrp="1"/></p:cNvGraphicFramePr><p:nvPr/></p:nvGraphicFramePr>'
                          f'{frame(x, y, sum(widths), sum(heights), "p")}<a:graphic><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/table"><a:tbl><a:tblPr firstRow="1"/><a:tblGrid>'
                          + "".join(f'<a:gridCol w="{round(w * UNIT)}"/>' for w in widths) + f'</a:tblGrid>{"".join(out)}</a:tbl></a:graphicData></a:graphic></p:graphicFrame>')

    def caption(self, text):
        """What has to be said about a picture, in small letters at the foot of the slide. Returns where it begins."""
        high = height_of([text], CAPTION, WIDE)
        self.words(LEFT, FLOOR - high, WIDE, high + 1, text, CAPTION, GREY)
        return FLOOR - high

    def names(self, y, names, ground, ink):
        """A row of names, each on a ground of its own, from edge to edge."""
        wide = [width_of(name, 28, True) for name in names]
        gap = 12
        room = (WIDE - gap * (len(names) - 1) - sum(wide)) / len(names)
        if room < 28:
            sys.exit(f"the names {names} do not fit into one row")
        x = LEFT
        for name, w in zip(names, wide):
            self.words(x, y, w + room, 58, name, 28, ink, True, align="ctr", anchor="ctr", ground=ground, r=12)
            x += w + room + gap


PICTURES = {}


def cut(file, part="all"):
    """The box of a picture in which something stands, and its full size.

    The margin has the colour of the slide, and the thin frame of a diagram and the
    logo below a window are of no use here. The popup is looked for: the only white
    ground that is higher than half of its window.
    """
    picture = Image.open(file).convert("RGBA")
    flat = Image.new("RGB", picture.size, PAPER)
    flat.paste(picture, mask=picture.getchannel("A"))
    w, h = flat.size
    framed = max(abs(a - b) for a, b in zip(flat.getpixel((w // 2, 1)), (0xEF, 0xDD, 0xB8))) < 9
    edge = 34 if framed else 0
    other = ImageChops.difference(flat, Image.new("RGB", flat.size, PAPER)).convert("L").point(lambda v: 255 if v > 9 else 0)
    if part == "popup":
        white = flat.convert("L").point(lambda v: 255 if v > 250 else 0)
        share = list(white.resize((w, 1), Image.Resampling.BOX).getdata())
        columns = [x for x in range(w) if share[x] > 115]
        if columns and columns[-1] - columns[0] > w / 5:
            x, top, low = columns[0] + 5, h // 2, h // 2
            while top and white.getpixel((x, top - 1)):
                top -= 1
            while low < h - 1 and white.getpixel((x, low + 1)):
                low += 1
            return columns[0] + 1, top + 1, columns[-1], low, (w, h)
        AMISS.append(f"{file.name}: the popup was not found in it, so the whole window is shown")
    left, _, right, _ = other.crop((edge, edge, w - edge, h - edge)).getbbox()
    _, top, _, low = other.crop((edge, edge, w - edge if framed else w // 2, h - edge)).getbbox()
    return left + edge, top + edge, right + edge, low + edge, (w, h)


# ---------------------------------------------------------------- what the documents say

AMISS = []  # what somebody has to look at


def plain(text):
    return re.sub(r"\s+", " ", re.sub(r"\[([^\]]*)\]\([^)]*\)", r"\1", text).replace("*", ""))


def said(docs, slide, *texts, file="README.md"):
    """A slide says nothing that the documents do not."""
    if file not in said.read:
        said.read[file] = plain((docs / file).read_text(encoding="utf-8"))
    for text in texts:
        if plain(text) not in said.read[file]:
            AMISS.append(f"{file} no longer says {text!r}. Look at the slide {slide!r}")


said.read = {}


# ---------------------------------------------------------------- the slides

FILMED = "The window frame and the thin lines round secrets and masks were added afterwards."


def opening(docs, shots):
    s = Slide("Keeps your real secrets away from AI tools.", ["Version 0.1, early. Linux is the tested system,\nmacOS and Windows are experimental."], layout=1, notes=(
        "claimtag keeps your real API keys and passwords away from AI tools. It is open source and runs on your own machine. "
        "I am going to show how it is used, how it is built and how it searches for secrets. At the end I say what it does not stop."))
    said(docs, s.title, "keeps your real API keys and passwords away from AI tools", "Version 0.1, one developer, no outside security review yet. Linux is the tested system; macOS and Windows support is experimental.")
    logo = (Path("docs/media") / "logo.svg").read_text(encoding="utf-8")
    s.draw(logo, "claimtag", "Logo", (560, 228, 760 / float(re.search(r'viewBox="0 0 ([\d.]+)', logo)[1])))
    s.parts.append(s.shape("The number on the tag: a mask", (TAG[0] - 15, 150, TAG[2], 680), preset("rect"), plain=True, text=body([MASK], 100, GREEN, True, True, "ctr", "ctr", more=' vert="vert270"')))
    return s


def problem(docs, shots):
    s = Slide("What it reads\ncan leave", ["An AI coding tool reads your files and runs commands.", "Your keys are in those files."], (
        "An AI coding tool works by reading your files and running commands. A key in .env ends up in what the tool knows. "
        "From there it can go to the model provider, into a log or into a commit. "
        "claimtag takes the other road: the key is not there to be read."))
    said(docs, s.title, "An AI coding tool works by reading your files and running commands. Your keys are in those files", "they can go to the model provider, into a log, into a commit",
         'Telling the tool "do not read `.env`" helps a little. It does not help when the tool runs `cat`, `grep`, `printenv` or your test suite.', "the key is not there to be read")
    p, y = Drawing(), 330
    p.pipe([(660, y), (838, y)])
    p.pipe([(980, y), (1206, y)])
    p.pipe([(980, y - 40), (1090, y - 40), (1090, 130), (1206, 130)])
    p.pipe([(980, y + 40), (1090, y + 40), (1090, 530), (1206, 530)])
    p.path(f"M524 {y - 112}H632L688 {y - 56}V{y + 112}H524Z", INK, 5, WHITE)
    p.path(f"M632 {y - 112}V{y - 56}H688", INK, 5)
    p.path(f"M550 {y - 76}H604M550 {y + 78}H650", GREY, 5)
    p.original(606, y, 92)
    p.text(606, y + 162, ".env", 35, bold=True, anchor="middle")
    p.box(842, y - 74, 148, 148, 18, WHITE, INK, 5)
    p.icon("ai", 916, y, 92)
    p.text(916, y + 122, "AI tool", 35, bold=True, anchor="middle")
    for cy, name in ((130, ["the service", "of its model"]), (y, ["a log"]), (530, ["a commit"])):
        p.original(1240, cy, 68)
        p.lines(1296, cy + (11 if len(name) == 1 else -8), name, 30, 38, room=260)
    s.draw(p, "A key stands in the file .env. A line leads from it to an AI tool, and from there three lines lead on: to the service of its model, into a log, and into a commit. The key goes along on each of them.")
    s.words(LEFT, 700, WIDE, 130, "“Do not read `.env`” helps a little. It does not help when the tool runs `cat`, `grep`, `printenv` or your test suite.", 35)
    return s


def idea(docs, shots):
    s = Slide("Like a\ncloakroom", ["You hand over the coat and get a number.", "Four words are all you need to know."], (
        "At a cloakroom you hand over your coat and keep a number. claimtag does the same with a secret: the vault keeps the original, and your files keep the mask. "
        "Nothing in a mask is derived from the secret, so there is nothing to work out from it. "
        "A binding says where the original may go, and you approve it with your passphrase."))
    said(docs, s.title, "random **masks**", "the **originals**, live in a local **vault** on your own machine", "A mask opens nothing.", "Nothing in a mask is derived from the secret.", "a binding is your approval of a destination")
    rows = [("original", "The real key or password.", "the coat"), ("vault", "Where it is kept: encrypted, on your own machine.", "the cloakroom"),
            ("mask", "What stands in your files. Random, and it opens nothing.", "the number"), ("binding", "Your approval of one place where it may go.", "the door it may leave by")]
    p, high = Drawing(), 203
    for i, (word, means, there) in enumerate(rows):
        y = TOP + high * i + high / 2
        if i:
            p.path(f"M{LEFT} {y - high / 2:g}H{LEFT + WIDE}", MANILA, 3)
        if word == "original":
            p.original(LEFT + 100, y, 112)
        elif word == "vault":
            p.box(LEFT + 24, y - 58, 152, 116, 16, INK)
            p.icon("lock", LEFT + 100, y - 2, 74, PAPER)
        elif word == "mask":
            p.tag(LEFT, y, MASK, 25, 72)
        else:
            p.disc(LEFT + 100, y, 52, WHITE, INK, 5)
            p.path(f"M{LEFT + 76} {y + 1:g}L{LEFT + 94} {y + 20:g}L{LEFT + 127} {y - 19:g}", INK, 9)
    s.draw(p, "Four drawings: an original is a red box with a key, the vault a dark box with a lock, a mask a green tag with a number on it, a binding a tick.")
    for i, (word, means, there) in enumerate(rows):
        y = TOP + high * i
        s.words(LEFT + 240, y + 34, 500, 58, word, WORD, bold=True)
        s.words(LEFT + 240, y + 90, 500, 90, means)
        s.words(LEFT + 772, y + 62, 280, 84, there, TEXT, align="ctr", anchor="ctr", ground=MANILA, r=12, inset=(10, 0, 10, 0), spacing=0.95)
    return s


def travels(docs, shots):
    s = Slide("How a secret\ntravels", ["Your project, the AI tool, git and a chat get the mask.", "The key goes to the service that you approved."], (
        "The key goes from the file into the vault, and a mask comes out. Your project, the AI tool, git and a chat see only that mask. "
        "Your app sends the mask to the broker in the vault, which checks who is calling and where the request goes. "
        "Then the vault puts the key in and makes the call itself, so the app never holds it."))
    said(docs, s.title, "Your project, the AI tool, git and a chat get the mask.", "The key goes into the vault, and from there to the service that you approved.", "Your app never holds the original.")
    _, h = s.picture(Path("docs/media/workflow.png"), LEFT, TOP + 44, "How a key travels, in six steps. The key goes from the file .env into the vault, and a mask comes out. The project, the AI tool, git and a chat see only the mask. "
                     "Your app sends the mask to the vault. The vault checks who asks and where the request goes, puts the key in and calls the approved service.", WIDE, 620)
    s.words(LEFT, TOP + 44 + h + 40, WIDE, 90, "This is the way of a secret that is in the vault. Those that it does not know are looked for as well: see “How it searches”.")
    return s


def steps(docs, shots):
    s = Slide("Five steps\nto use it", ["You type them once. After that your `.env` holds masks, and your app still works.", "One thing changes in the app: the address it calls."], (
        "These are the real commands. init and bind ask for your passphrase: a binding is your approval, and no program should be able to give it for you. "
        "claimtag run tells your app the address of the broker, and the app goes on sending the key from .env, which is now the mask. "
        "The last command shows every change to your AI tools first and asks."))
    all_steps = [("Create the vault and choose a passphrase", ["claimtag init"]), ("Put the secrets of a file into it, and masks into the file", ["claimtag import .env"]),
                 ("Say where a key may go", ["claimtag bind STRIPE_KEY --alias stripe \\", "  --host api.stripe.com --path /v1/ \\", "  --header Authorization --header-scheme Bearer"]),
                 ("Run your app through the broker", ["claimtag run -- npm start"]), ("Put the hooks into your AI tools", ["claimtag agents install all --user"])]
    said(docs, s.title, *(" ".join(line.rstrip("\\").strip() for line in lines) for _, lines in all_steps), "claimtag doctor", "You run a few commands once; after that your `.env` holds masks and your app still works.",
         "The one change to an app is the address it calls", "shows every change first and asks")
    p, y, at = Drawing(), TOP, []
    for n, (what, lines) in enumerate(all_steps, 1):
        p.step(n, LEFT + 26, y + 24)
        at.append(y)
        y += 48 + len(lines) * 28 * 1.164 * 1.1 + 26 + 20
    s.draw(p, name="Numbers")
    for (what, lines), y in zip(all_steps, at):
        s.words(LEFT + 76, y, WIDE - 76, 42, what)
        s.command(LEFT + 76, y + 48, WIDE - 76, lines, 28)
    s.words(LEFT + 76, FLOOR - 42, WIDE - 76, 42, "`claimtag doctor` says whether everything is in place.")
    return s


def before(docs, shots):
    s = Slide("Before\nand after", ["The values go into the vault. The file keeps their masks.", "Whoever reads the file now gets only masks."], (
        "At the top the file holds two secrets, both made up. claimtag import stores them in the vault and writes a mask where each one stood. "
        "An AI tool that reads this file, a commit that includes it, or a paste into a chat now carries only masks."))
    said(docs, s.title, "An AI tool that reads this file, a commit that includes it, or a paste into a chat now carries only masks.", "These are the real programs, recorded in a container without a network, with made-up secrets.",
         "random **masks**", "Nothing in a mask is derived from the secret.")
    low = s.caption("The real program in a container without a network, with made-up secrets. " + FILMED)
    _, h = s.picture(shots / "shot-import.png", LEFT, TOP, "A terminal. The file .env shows a payment key and a database password, both made up. claimtag import .env stores the two values and names their masks. "
              "Shown again, the file holds the two masks, which begin with ctag_.", WIDE, low - TOP - 110)
    s.words(LEFT, TOP + h + 40, WIDE, 52, "A mask is random. Nothing in it is derived from the secret.", 35)
    return s


def agent(docs, shots):
    s = Slide("What the AI\ntool gets", ["Claude Code reads `.env` and gets masks.", "The command that opens `~/.aws` is refused, and the tool is told why."], (
        "Claude Code is asked to deploy a project. It prints .env and gets two masks. "
        "Then it tries the login file of AWS, which cannot hold a mask, and the hook refuses that command and says why. "
        "Claude Code is the real program here, and only its model is played by a stand-in."))
    said(docs, s.title, "Claude Code reads `.env` and gets masks. The command that opens `~/.aws` is refused, and the tool is told why.", "Only the model of Claude Code is played by a stand-in")
    low = s.caption("The real Claude Code in a container without a network, with made-up secrets. A stand-in plays the model. Waiting is cut. " + FILMED)
    s.picture(shots / "shot-agent.png", LEFT, TOP, "Claude Code in a terminal, asked to deploy a project. Its command cat .env gets two masks that begin with ctag_. "
              "Its command cat ~/.aws/credentials is stopped, with the message of claimtag that ~/.aws is on the protected list and that it should ask the user if the file is really needed.", WIDE, low - TOP - 24)
    return s


def browser(docs, shots):
    s = Slide("In the\nbrowser", ["The extension looks at a text before the page gets it.", "It works on the chat sites of its list, and on any other site after one click.", "No real chat site was tried yet."], (
        "The extension works on the chat sites of the AI services on its list, on any other site after one click, and on every site if you turn that on. "
        "What the vault knows becomes its mask as you paste, type, drop or attach it. What only looks like a secret is your decision. "
        "What you see is a test page: a real chat site, Firefox and Edge were not tried yet."))
    said(docs, s.title, "The browser extension looks at a text before the page gets it.", "It works on the chat sites of the AI services on its list, on any other site after one click", "What the vault knows is replaced by its mask as you paste, type, drop or attach it.",
         "a real chat site; Firefox and Edge", "The state of the vault, the switches for this site, and what was found last.")
    chat, popup = shots / "shot-chat.png", shots / "shot-popup.png"
    low = s.caption("The real extension on a test page, in a container without a network, with made-up secrets. The window frames, the pointer and the thin lines round secrets and masks were added afterwards. Waiting is cut.")
    ratio = lambda box: (box[2] - box[0]) / (box[3] - box[1])
    gap, sides = 34, (ratio(cut(chat)), ratio(cut(popup, "popup")))
    left, right = ((WIDE - gap) * side / sum(sides) for side in sides)
    says = ["What the vault knows goes in as its mask.", "What only looks like a secret is asked about."], ["The popup: the vault, this site, and what was found last."]
    below = max(height_of(text, TEXT, wide, gap=12) for text, wide in zip(says, (left, right))) + 2
    high = min((WIDE - gap) / sum(sides), low - TOP - 26 - below - 20)
    s.picture(chat, LEFT, TOP, "A page with a message box. In the box, the value of PAYMENT_API_KEY is a mask that begins with ctag_. A panel of claimtag says that this paste looks like it holds a value under a name that says secret, "
              "and offers Insert masked, Insert as it is, and Cancel.", left, high)
    s.picture(popup, LEFT + left + gap, TOP, "The popup of claimtag's browser extension. It says that the vault is unlocked and that the site is protected. The switch Protect this site is on. "
              "Under Last found stand PAYMENT_API_KEY with its mask, and a value that was hidden.", right, high, "popup")
    s.words(LEFT, TOP + high + 26, left, below, says[0])
    s.words(LEFT + left + gap, TOP + high + 26, right, below, says[1])
    return s


def editor(docs, shots):
    s = Slide("In the\neditor", ["**Red:** an original from the vault.", "**Yellow:** a value that looks like a secret.", "One click puts in the mask."], (
        "The plugin marks a secret while you write. Red is an original from the vault, and yellow is a value that looks like a secret and that the vault does not know. "
        "One click puts the mask in, or a new secret into the vault. "
        "There are plugins for VS Code and the JetBrains IDEs, and a language server for other editors."))
    said(docs, s.title, "Red: an original from the vault. Yellow: a value that looks like a secret and that the vault does not know.", "put the mask in with one click, or a new secret into the vault",
         "The editor plugins are run inside VS Code and IntelliJ IDEA", "`claimtag lsp` is a language server for Neovim, Vim, Helix, Emacs, Sublime Text, Kate and others")
    low = s.caption("The real plugin in VS Code, in a container without a network, with made-up secrets. The window frame was added afterwards.")
    also = "Plugins for VS Code and JetBrains IDEs, run in VS Code and IntelliJ IDEA. For others a language server, not run in those editors."
    need = height_of([also], TEXT, WIDE)
    _, h = s.picture(shots / "shot-editor.png", LEFT, TOP, "VS Code with a file config.yml. A mask that begins with ctag_ has no mark. A mail password has a yellow line under it. A payment key has a red line under it "
                     "and a message that says that its original stands here, that whoever reads this file has it, and that its mask can take its place. The status bar counts two finds.", WIDE, low - TOP - need - 40)
    s.words(LEFT, TOP + h + 20, WIDE, need + 2, also)
    return s


def built(docs, shots):
    s = Slide("How it\nis built", ["One service holds the originals: `claimtagd`.", "It has two ways out of the machine: the broker and the gate."], (
        "claimtagd is the service with the vault in it, and it alone keeps originals. Your app reaches the broker in it, and an AI tool the gate. "
        "The terminal, git, the editor and the hooks go through the command claimtag, the browser through a small helper. "
        "The broker calls the services that you approved, with the key, and the gate passes text on to an AI service, without the secrets that it found."))
    said(docs, s.title, "its two ways out. The broker calls the services that you approved, with the key. The gate passes text on to an AI service, without the secrets that it found.")
    said(docs, s.title, "the only process that keeps originals", "The line in the picture is no firewall: your programs can still use the network themselves.", file="docs/ARCHITECTURE.md")
    s.picture(Path("docs/media/architecture.png"), LEFT, TOP, "The parts of claimtag on your machine. The service claimtagd holds the broker, the vault, the matcher, the audit log and the gate; in the vault file the originals are encrypted. "
              "Your app reaches the broker and an AI tool the gate, over 127.0.0.1. The browser extension goes through claimtag-host; the terminal, git, the editor and the hooks of the AI tool go through the command claimtag; "
              "both reach claimtagd over a local socket. Two lines leave the machine: from the broker to approved services, which get the original, and from the gate to AI services, which get masks. "
              "With claimtag run --isolated the AI tool is in a container whose only way out is claimtagd.", WIDE, 690)
    s.words(LEFT, FLOOR - 84, WIDE, 84, "The line round the machine is no firewall: your programs can still use the network themselves. An AI tool in the container cannot.")
    return s


def searches(docs, shots):
    s = Slide("How it\nsearches", ["What the vault knows is **compared**.", "The rest is **judged** by its looks, and a judgement can be wrong."], (
        "A line of text runs through two searches. The first compares it with every original in the vault, in clear and through ordinary encodings such as base64. "
        "The second looks for what the vault does not know: the shapes of 117 kinds of keys, and values in a place made for a secret. "
        "The first is certain, the second is a judgement: a password made of plain words in the middle of a sentence passes."))
    said(docs, s.title, "A secret from the vault is found for certain, in clear and through ordinary encodings (base64, hex, URL-encoding and others). One that the vault does not know is judged by its looks: the shapes of 117 kinds of keys",
         "through ordinary encodings up to three deep", "such as a password made of plain words in the middle of a sentence", "can reverse it, split it or encrypt it, and no matcher will know")
    _, h = s.picture(Path("docs/media/engine.png"), LEFT, TOP, "A line of text on its way to an AI tool runs through two searches. The first knows every original in the vault, also when it is encoded: a key in base64 becomes a mask. "
                     "The second looks for what the vault does not know, by 117 kinds of keys and by names and values: a password under the name DB_PASSWORD becomes a note that says that claimtag has hidden a value. "
                     "The number of a commit is only a hash and stays. A prompt or a commit with a secret in it is refused.", WIDE, 590)
    wide, top = (WIDE - 2 * 40) / 3, TOP + h + 34
    for i, (big, what) in enumerate((("117", "kinds of keys are known by their shape"), ("3 times", "encoded, a secret of the vault is still found"), ("Missed", "what looks like nothing, and a disguise on purpose"))):
        s.words(LEFT + i * (wide + 40), top, wide, 64, big, 45, bold=True)
        s.words(LEFT + i * (wide + 40), top + 66, wide, FLOOR - top - 66, what)
    return s


RUN = ["Claude Code", "Codex", "Gemini CLI", "OpenCode", "Kilo Code", "Cline"]
WRITTEN = ["Antigravity", "Qwen Code", "GitHub Copilot", "Kiro", "Droid", "Trae", "Grok Build", "Windsurf, Devin", "Crush", "Auggie", "goose", "Amp"]


def tools(docs, shots):
    s = Slide("Hooks in 18\nAI tools", ["claimtag writes the hooks for you. It shows every change first, and asks.", "What a hook may do differs from tool to tool."], (
        "claimtag writes the hooks of each tool for you, shows every change first and asks. Six of the eighteen were run for real with claimtag, with a stand-in for the model. "
        "What the other twelve get is written after each tool's own documentation and was not run with the real program. "
        "What a hook may do differs a lot from tool to tool, and the table is in docs/INTEGRATIONS.md."))
    if (len(RUN), len(WRITTEN)) != (6, 12):
        sys.exit("the slide says 6, 12 and 18: count the tools again")
    said(docs, s.title, "by hooks in eighteen AI coding tools", "Six of them were run for real with claimtag, with a stand-in for the model: Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code and Cline.",
         "What the others get is written after each tool's own documentation and was **not run with the real program**.",
         "Grok Build, Windsurf, Kiro, Droid, Trae, Auggie and goose do not let a hook change what a command prints.", "Crush, Auggie and goose let no hook stop a prompt.",
         "They refuse a call that opens `~/.ssh`, `~/.aws`", "They stop a prompt that holds a secret, and mask what a file or a command gives back, where the tool allows it.")
    y = TOP
    for head, rows, ground, ink in (("**6 were run for real,** with a stand-in for the model", [RUN], INK, PAPER), ("**12 follow their makers' documentation** and were not run", [WRITTEN[:6], WRITTEN[6:]], MANILA, INK)):
        s.words(LEFT, y, WIDE, 44, head)
        y += 62
        for names in rows:
            s.names(y, names, ground, ink)
            y += 72
        y += 46
    can = [("Refuse a call", "that opens a protected path, such as `~/.ssh`."), ("Stop a prompt", "that holds a secret. Not in Crush, Auggie and goose."),
           ("Mask an output", "of a command. Not in Grok Build, Windsurf, Kiro, Droid, Trae, Auggie and goose.")]
    y += 24
    line, wide = Drawing(), (WIDE - 2 * 40) / 3
    for i, (head, what) in enumerate(can):
        x = LEFT + i * (wide + 40)
        line.path(f"M{x:g} {y}H{x + wide:g}", INK, 3)
        s.words(x, y + 20, wide, 52, head, 35, bold=True)
        s.words(x, y + 76, wide, 170, what)
    s.draw(line, name="Lines")
    s.words(LEFT, FLOOR - 43, WIDE, 43, "Where a hook may do less, a gate helps: see the next slide.")
    return s


def others(docs, shots):
    s = Slide("The other\nways out", ["Hooks are one layer. A gate looks at every request to the model.", "On Linux there are also guards for the clipboard and for key files."], (
        "If a tool lets you set the address of its model, a gate looks at every request that goes there, and takes the secrets out of its text. "
        "In a container the tool has no network at all, and its only way out leads through the gate and to the hosts that you bound. "
        "The checks of git look at the files of a commit, at its message and at everything that a push would send. "
        "Everything here was run on Linux; macOS and Windows are experimental."))
    said(docs, s.title, "A gate looks at every request that a tool sends to the service of its model, and takes the secrets out of its text", "its only way out leads through the gate and to the hosts that you bound",
         "for the files of a commit, for its message, and for everything that a push would send", "the version control hooks with real git, Git LFS, Mercurial and Subversion", "The browser extension has Playwright tests against a real vault.",
         "A tool that lets you set no address for the service of its model has no gate.", "**Clipboard (Linux).**", "**Key files that cannot be masked (Linux, optional).**")
    said(docs, s.title, "plays a theft from inside the isolated run")
    said(docs, s.title, "Tried with the real Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code and Cline.", "Tried with the three tools and a stand-in for a model that was talked into stealing.", file="docs/THREAT-MODEL.md")
    rows = [("Where", "What stands there", "Tried with"),
            ("Gate", "Takes the secrets out of what an AI tool sends to its model", "The same six tools, with a stand-in for the model"),
            ("Container", "An AI tool without a network: only the gate and the hosts you bound. Linux, with Docker", "Claude Code, Codex and Gemini CLI, and a theft played from inside"),
            ("Chat sites", "The browser extension masks a secret, or asks you about it", "Chromium, on a test page. No real chat site"),
            ("Version control", "Stops a commit with a secret in it, and with git also a push", "Git, Mercurial and Subversion"),
            ("Editors", "Marks a secret and puts in its mask", "VS Code and IntelliJ IDEA")]
    s.table(LEFT, TOP, [226, 450, 376], rows, FLOOR - TOP, "Table: the other ways out", "Five ways on which a secret can leave, what claimtag puts there, and what it was tried with.")
    return s


def not_stopped(docs, shots):
    s = Slide("What it does\nnot stop", ["No tool can promise that nothing leaks, and this one does not.", "There was no outside security review yet."], (
        "Three things stay open in every version of this design. A tool that can run your app can use the key at the one place you approved; it cannot learn it, and the log records each use. "
        "A program that holds an original can turn it around, split it or encrypt it, and no search will know it. "
        "And malware with admin rights can read the vault's memory; the full list is in docs/THREAT-MODEL.md."))
    said(docs, s.title, "No tool can promise that nothing leaks, and this one does not", "Three things stay open in every version of this design.", "A tool that uses a key without seeing it.", "It cannot learn the key or send it elsewhere. The log records each use.",
         "A disguised secret, where an original is present.", "Malware with admin rights.", "can read the vault's memory while it is unlocked, replace the programs and record your passphrase",
         "**Pictures and PDFs.** Nothing here reads them.", "**Desktop apps, and sites the extension has no permission for.**", "**A secret that the vault does not know and that looks like nothing**")
    rows = [("A key that is used without being seen", "A tool that can run your app can use the key at the one place you approved. It cannot learn the key, and the log records each use."),
            ("A disguised secret", "A program that holds an original can turn it around, split it or encrypt it. No search will know it then."),
            ("Malware with admin rights", "It can read the vault's memory while the vault is unlocked, and record your passphrase.")]
    p, high = Drawing(), 218
    for i in range(3):
        y = TOP + high * i + high / 2
        if i:
            p.path(f"M{LEFT} {y - high / 2:g}H{LEFT + WIDE}", MANILA, 3)
        if i == 0:
            p.tag(LEFT, y, high=60, wide=92)
            p.cord([(LEFT + 96, y), (LEFT + 176, y)])
            p.original(LEFT + 216, y, 76)
        elif i == 1:
            for dy, word in ((-34, ORIGINAL), (34, ORIGINAL[::-1])):
                p.box(LEFT + 14, y + dy - 27, 230, 54, 0, RED_LIGHT if dy < 0 else PAPER, RED, 4, "" if dy < 0 else 'stroke-dasharray="9 8"')
                p.text(LEFT + 129, y + dy + 10, word, 28, RED, bold=True, mono=True, anchor="middle", room=220)
        else:
            p.box(LEFT + 14, y - 62, 230, 124, 14, DARK)
            p.text(LEFT + 38, y + 12, "root #", 40, PAPER, bold=True, mono=True)
            p.box(LEFT + 200, y - 20, 20, 42, 0, PAPER)
    s.draw(p, "Three drawings: a mask with an arrow to a key in use; a made-up key that is written backwards; a terminal whose prompt says root.")
    for i, (head, what) in enumerate(rows):
        y = TOP + high * i
        s.words(LEFT + 300, y + 22, WIDE - 300, 54, head, 35, bold=True)
        s.words(LEFT + 300, y + 76, WIDE - 300, 126, what)
    s.words(LEFT, TOP + 3 * high + 6, WIDE, 130, "**Also open:** pictures and PDFs, desktop apps, and a secret that the vault does not know and that looks like nothing.", ground=MANILA, r=12, anchor="ctr", inset=(28, 10, 28, 10))
    return s


def start(docs, shots):
    s = Slide("How to\nstart", ["Linux is the tested system.", "Version 0.1: early, one developer.", "MIT licence."], (
        "Everything is in the repository: the README, the documents and the programs. Nothing is in a registry or a store yet, so this install builds from the source. "
        "It needs Go and git, and no admin rights. "
        "If you only want to look, take the demo: it uses fake secrets in a throwaway folder and touches nothing of yours."))
    install = ["git clone https://github.com/parv06/claimtag.git", "cd claimtag && scripts/install.sh", "claimtag service install"]
    said(docs, s.title, "git clone https://github.com/parv06/claimtag.git cd claimtag scripts/install.sh", "claimtag service install", "You need Go and git: Go 1.27.5 or newer, or an older one from 1.21 on", "asks for admin rights", "go build -o bin/ ./cmd/... && scripts/demo.sh",
         "runs a demo with fake secrets in a throwaway folder and touches nothing of yours", "MIT. See LICENSE.", "builds into ~/.local/bin", "starts the vault at sign-in")
    s.words(LEFT, TOP + 8, WIDE, 84, "github.com/parv06/claimtag", 55, bold=True, url="https://github.com/parv06/claimtag")
    s.words(LEFT, 172, WIDE, 44, "**Install.** Needs Go (1.21 or newer) and git, and no admin rights.")
    high = s.command(LEFT, 228, WIDE, install, 30)
    s.words(LEFT, 228 + high + 16, WIDE, 84, "It builds the programs into `~/.local/bin`, and starts the vault when you sign in, after asking. Then the five steps.")
    s.words(LEFT, 536, WIDE, 44, "**Or only look:** a demo with fake secrets, in the same folder `claimtag`.")
    high = s.command(LEFT, 592, WIDE, "go build -o bin/ ./cmd/... && scripts/demo.sh", 30)
    s.words(LEFT, 592 + high + 16, WIDE, 44, "It works in a throwaway folder and touches nothing of yours.")
    s.words(LEFT, FLOOR - 43, WIDE, 43, "Reports from macOS and Windows are especially useful right now.")
    said(docs, s.title, "reports from macOS and Windows machines are especially useful right now")
    return s


SLIDES = [opening, problem, idea, travels, steps, before, agent, browser, editor, built, searches, tools, others, not_stopped, start]


# ---------------------------------------------------------------- the file

def tag_drawing(fill, edge, string):
    """The tag that hangs from the upper edge of a slide."""
    x, y, w, h = TAG
    p, mid = Drawing(), x + w / 2
    p.path(f"M{x + CUT} {y}H{x + w - CUT}L{x + w} {y + CUT}V{y + h}H{x}V{y + CUT}Z", edge or fill, 5 if edge else 1, fill)
    p.path(f"M{mid} 0V{y + 44}", string, 5, cap="butt")
    p.disc(mid, y + 46, 15, PAPER, string, 5)
    return p


def layouts():
    look = lambda size, bold=0, more="", anchor="t", spacing=100, fill="tx1", font="": (
        f'<a:bodyPr lIns="0" tIns="0" rIns="0" bIns="0" anchor="{anchor}"><a:noAutofit/></a:bodyPr><a:lstStyle><a:lvl1pPr marL="0" indent="0" {more}><a:lnSpc><a:spcPct val="{spacing}000"/></a:lnSpc>'
        f'<a:buNone/><a:defRPr sz="{points(size)}" b="{bold}"><a:solidFill><a:schemeClr val="{fill}"/></a:solidFill>{font}</a:defRPr></a:lvl1pPr></a:lstStyle>')
    first, second = Page(), Page()
    first.draw(tag_drawing(GREEN_LIGHT, GREEN, GREEN), name="Tag")
    first.holder("Title", 'type="ctrTitle"', (560, 440, 960, 180), look(60, 1, spacing=95), "What it does, in one sentence")
    first.holder("Subtitle", 'type="subTitle" idx="1"', (560, 650, 960, 120), look(TEXT), "What has to be said about it")
    second.draw(tag_drawing(MANILA, None, INK), name="Tag")
    line = Drawing()
    line.path(f"M{TAG[0]} 782H{TAG[0] + TAG[2]}", INK, 3, more='stroke-dasharray="8 8"', cap="butt")
    second.draw(line, name="Perforation")
    second.holder("Title", 'type="title"', (80, 138, 352, 130), look(TITLE, 1, spacing=90), "Two short lines")
    second.holder("Text", 'type="body" idx="1"', (80, 304, 344, 450), look(TEXT), "One thought, in one or two sentences")
    second.holder("Number", 'type="sldNum" sz="quarter" idx="12"', (TAG[0], 796, TAG[2], 46), look(CAPTION, 1, 'algn="ctr"', "ctr", font=f'<a:latin typeface="{MONO}" pitchFamily="49" charset="0"/>'),
                  words=NUMBER)
    out = []
    for page, name, kind in ((first, "Opening", ' type="title"'), (second, "Tag and room", ' userDrawn="1"')):
        page.link("slideMaster", "../slideMasters/slideMaster1.xml")
        out.append((page, f'{HEAD}<p:sldLayout {SPACES}{kind} preserve="1"><p:cSld name="{name}">{page.tree()}</p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>'))
    return out


def theme(name):
    fills = "<a:solidFill><a:schemeClr val=\"phClr\"/></a:solidFill>" * 3
    lines = "".join(f'<a:ln w="{w}"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln>' for w in (9525, 19050, 28575))
    font = f'<a:latin typeface="{SANS}" pitchFamily="34" charset="0"/><a:ea typeface=""/><a:cs typeface=""/>'
    return (f'{HEAD}<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="{name}"><a:themeElements><a:clrScheme name="{name}">'
            + "".join(f'<a:{n}><a:srgbClr val="{c[1:]}"/></a:{n}>' for n, c in THEME.items())
            + f'</a:clrScheme><a:fontScheme name="{name}"><a:majorFont>{font}</a:majorFont><a:minorFont>{font}</a:minorFont></a:fontScheme><a:fmtScheme name="{name}"><a:fillStyleLst>{fills}</a:fillStyleLst>'
            f'<a:lnStyleLst>{lines}</a:lnStyleLst><a:effectStyleLst>{"<a:effectStyle><a:effectLst/></a:effectStyle>" * 3}</a:effectStyleLst><a:bgFillStyleLst>{fills}</a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>')


GROUND = '<p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg1"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>'
MAP = '<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>'


def master():
    page = Page()
    page.holder("Title", 'type="title"', (80, 138, 352, 130), text="Title")
    page.holder("Text", 'type="body" idx="1"', (80, 304, 344, 450), text="Text")
    page.holder("Number", 'type="sldNum" sz="quarter" idx="4"', (TAG[0], 796, TAG[2], 46), words=NUMBER)
    style = lambda size, bold: "".join(f'<a:lvl{n}pPr marL="0" indent="0" algn="l"><a:spcBef><a:spcPts val="{0 if bold else 1080}"/></a:spcBef><a:buNone/><a:defRPr sz="{points(size)}" b="{bold}" kern="1200">'
                                       f'<a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+m{"j" if bold else "n"}-lt"/></a:defRPr></a:lvl{n}pPr>' for n in ((1,) if bold else range(1, 6)))
    for n in (1, 2):
        page.link("slideLayout", f"../slideLayouts/slideLayout{n}.xml")
    page.link("theme", "../theme/theme1.xml")
    return page, (f'{HEAD}<p:sldMaster {SPACES}><p:cSld>{GROUND}{page.tree()}</p:cSld>{MAP}<p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/><p:sldLayoutId id="2147483650" r:id="rId2"/></p:sldLayoutIdLst>'
                  f'<p:txStyles><p:titleStyle>{style(TITLE, 1)}</p:titleStyle><p:bodyStyle>{style(TEXT, 0)}</p:bodyStyle><p:otherStyle/></p:txStyles></p:sldMaster>')


def notes_page(text=None, n=0):
    """The page with what somebody could say to a slide; without a text the master of these pages."""
    page = Page()
    image = '<p:sp><p:nvSpPr>' + page.known("Slide") + '<p:cNvSpPr><a:spLocks noGrp="1" noRot="1" noChangeAspect="1"/></p:cNvSpPr><p:nvPr><p:ph type="sldImg"/></p:nvPr></p:nvSpPr><p:spPr>'
    if text is None:
        page.parts.append(image + '<a:xfrm><a:off x="685800" y="1143000"/><a:ext cx="5486400" cy="3086100"/></a:xfrm>' + preset("rect") + '<a:noFill/><a:ln w="12700"><a:solidFill><a:schemeClr val="tx2"/></a:solidFill></a:ln></p:spPr></p:sp>')
        page.parts.append(f'<p:sp><p:nvSpPr>{page.known("Notes")}<p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" sz="quarter" idx="1"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="685800" y="4400550"/>'
                          f'<a:ext cx="5486400" cy="3600450"/></a:xfrm>{preset("rect")}</p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-GB"/><a:t>Notes</a:t></a:r></a:p></p:txBody></p:sp>')
        page.link("theme", "../theme/theme2.xml")
        return page, (f'{HEAD}<p:notesMaster {SPACES}><p:cSld>{GROUND}{page.tree()}</p:cSld>{MAP}<p:notesStyle><a:lvl1pPr marL="0" algn="l"><a:defRPr sz="1400"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill>'
                      '<a:latin typeface="+mn-lt"/></a:defRPr></a:lvl1pPr></p:notesStyle></p:notesMaster>')
    page.parts.append(image + "</p:spPr></p:sp>")
    page.holder("Notes", 'type="body" idx="1"', text=text)
    page.link("notesMaster", "../notesMasters/notesMaster1.xml")
    page.link("slide", f"../slides/slide{n}.xml")
    return page, f'{HEAD}<p:notes {SPACES}><p:cSld>{page.tree()}</p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:notes>'


def write(slides, target):
    files, types = {}, []

    def add(name, xml, kind=None, page=None):
        files[name] = xml
        if kind:
            types.append(f'<Override PartName="/{name}" ContentType="application/vnd.openxmlformats-{kind}+xml"/>')
        if page:
            folder, _, last = name.rpartition("/")
            files[f"{folder}/_rels/{last}.rels"] = relations(page.links)

    def relations(links):
        return (f'{HEAD}<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">'
                + "".join(f'<Relationship Id="rId{i}" Type="{k if ":" in k else KIND + k}" Target={quoteattr(t)}{" TargetMode=" + chr(34) + "External" + chr(34) if out else ""}/>' for i, (k, t, out) in enumerate(links, 1)) + "</Relationships>")

    show, main = Page(), "officedocument.presentationml."
    show.link("slideMaster", "slideMasters/slideMaster1.xml")
    show.link("notesMaster", "notesMasters/notesMaster1.xml")
    ids = "".join(f'<p:sldId id="{255 + n}" r:id="{show.link("slide", f"slides/slide{n}.xml")}"/>' for n in range(1, len(slides) + 1))
    for name in ("presProps", "viewProps", "tableStyles"):
        show.link(name, name + ".xml")
    show.link("theme", "theme/theme1.xml")
    add("ppt/presentation.xml", f'{HEAD}<p:presentation {SPACES} saveSubsetFonts="1"><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst><p:notesMasterIdLst><p:notesMasterId r:id="rId2"/></p:notesMasterIdLst>'
        f'<p:sldIdLst>{ids}</p:sldIdLst><p:sldSz cx="{1600 * UNIT}" cy="{900 * UNIT}"/><p:notesSz cx="6858000" cy="9144000"/>'
        '<p:defaultTextStyle><a:lvl1pPr marL="0" algn="l"><a:defRPr sz="1800" kern="1200"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/><a:cs typeface="+mn-cs"/></a:defRPr></a:lvl1pPr></p:defaultTextStyle></p:presentation>', main + "presentation.main", show)
    page, xml = master()
    add("ppt/slideMasters/slideMaster1.xml", xml, main + "slideMaster", page)
    for n, (page, xml) in enumerate(layouts(), 1):
        add(f"ppt/slideLayouts/slideLayout{n}.xml", xml, main + "slideLayout", page)
    page, xml = notes_page()
    add("ppt/notesMasters/notesMaster1.xml", xml, main + "notesMaster", page)
    for n, s in enumerate(slides, 1):
        s.link("notesSlide", f"../notesSlides/notesSlide{n}.xml")
        if s.layout == 2:
            s.parts.append(s.parts.pop(2))  # the number is read last
        add(f"ppt/slides/slide{n}.xml", f'{HEAD}<p:sld {SPACES}><p:cSld>{s.tree().replace("‹#›", str(n))}</p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>', main + "slide", s)
        page, xml = notes_page(s.notes, n)
        add(f"ppt/notesSlides/notesSlide{n}.xml", xml, main + "notesSlide", page)
    for n in (1, 2):
        add(f"ppt/theme/theme{n}.xml", theme("claimtag"), "officedocument.theme")
    add("ppt/presProps.xml", f"{HEAD}<p:presentationPr {SPACES}/>", main + "presProps")
    add("ppt/viewProps.xml", f"{HEAD}<p:viewPr {SPACES}/>", main + "viewProps")
    add("ppt/tableStyles.xml", f'{HEAD}<a:tblStyleLst xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" def="{{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}}"/>', main + "tableStyles")
    add("docProps/core.xml", f'{HEAD}<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/">'
        "<dc:title>claimtag: keeps your real secrets away from AI tools</dc:title><dc:creator>claimtag</dc:creator><cp:lastModifiedBy>claimtag</cp:lastModifiedBy><dc:language>en-GB</dc:language></cp:coreProperties>")
    types.append('<Override PartName="/docProps/core.xml" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>')
    add("docProps/app.xml", f'{HEAD}<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties"><Application>claimtag</Application><Slides>{len(slides)}</Slides><Notes>{len(slides)}</Notes></Properties>',
        "officedocument.extended-properties")
    files["_rels/.rels"] = relations([("officeDocument", "ppt/presentation.xml", False), ("http://schemas.openxmlformats.org/package/2006/relationships/metadata/core-properties", "docProps/core.xml", False),
                                      ("extended-properties", "docProps/app.xml", False)])
    first = (f'{HEAD}<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>'
             f'<Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/>{"".join(types)}</Types>')
    with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED) as z:
        # One date for all parts: the same slides give the same file.
        for name, data in [("[Content_Types].xml", first), *files.items(), *((f"ppt/media/{n}", f.read_bytes()) for n, f in PICTURES.items())]:
            if isinstance(data, str):
                ET.fromstring(data)
            z.writestr(zipfile.ZipInfo(name, (1980, 1, 1, 0, 0, 0)), data, zipfile.ZIP_DEFLATED)


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit("usage: slides.py SCREENSHOTS DOCUMENTS TARGET.pptx")
    shots, docs = Path(sys.argv[1]), Path(sys.argv[2])
    needed = [Path("docs/media") / n for n in ("logo.svg", "workflow.png", "architecture.png", "engine.png")] + [shots / f"shot-{n}.png" for n in ("import", "agent", "chat", "popup", "editor")]
    missing = [str(f) for f in needed + [docs / "README.md"] if not f.is_file()]
    if missing:
        sys.exit("missing: " + ", ".join(missing))
    write([make(docs, shots) for make in SLIDES], sys.argv[3])
    for line in dict.fromkeys(AMISS):
        print("look: " + line, file=sys.stderr)
