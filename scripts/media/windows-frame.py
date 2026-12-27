#!/usr/bin/env python3
"""Puts the pictures of windows.sh together.

    windows-frame.py FOLDER browser|editor OUTPUT

FOLDER holds what windows-browser.mjs or windows-editor.mjs has taken. No pixel
of that is made here. What this script adds:

- a frame with a title round each window, and the logo below;
- the mouse pointer and the keys, where and when the program was given them;
- a thin line round each original (red, a box with a key), round its mask (green,
  a tag) and round a note in the place of a value (grey, a tag);
- a thin line round the popup, which has no edge on a screen without shadows;
- the time that each step is shown. Waiting is cut.
"""

import functools
import io
import json
import pathlib
import struct
import subprocess
import sys

from PIL import Image, ImageChops, ImageDraw, ImageFont

PAPER, MANILA, INK = "#FBF7EE", "#EFDDB8", "#1E2A2B"
GREEN, RED, GREY = "#1F7A5C", "#B93A26", "#6B7472"  # a mask, an original, less important

WIDTH = 1600  # of a picture; the page shows it at half of that
LINE = 3
BAR = 56  # the strip with the title
ROUND = 20
FINE = 4  # curves are drawn this much larger and then made smaller
TICK = 40  # milliseconds between two places of the moving pointer
LOGO = pathlib.Path(__file__).resolve().parents[2] / "docs/media/logo.svg"
LOGO_WIDTH = 240


def font(size, style="Bold"):
    path = subprocess.run(["fc-match", "-f", "%{file}", f"Noto Sans:style={style}"], capture_output=True, text=True, check=True).stdout
    return ImageFont.truetype(path, size)


def fine(size, draw):
    """A drawing with smooth edges: draw(canvas) gets one that is FINE times as large."""
    big = Image.new("RGBA", (size[0] * FINE, size[1] * FINE))
    draw(ImageDraw.Draw(big))
    return big.resize(size, Image.Resampling.LANCZOS)


@functools.cache  # large, and the same for each step of the recording
def rounded(w, h, edge, colour):
    f = FINE
    return fine((w, h), lambda d: d.rounded_rectangle((edge * f, edge * f, (w - edge) * f - 1, (h - edge) * f - 1), (ROUND - edge) * f, fill=colour))


def window(inside, title):
    """The picture of a program in its frame. The strip is a cloakroom tag's: it has a hole."""
    w, h = inside.width + 2 * LINE, inside.height + BAR + 2 * LINE
    f = FINE
    body = Image.new("RGBA", (w, h), MANILA)
    body.paste(inside, (LINE, LINE + BAR))
    draw = ImageDraw.Draw(body)
    draw.rectangle((0, LINE + BAR - 2, w, LINE + BAR - 1), fill=INK)
    draw.text((w / 2, LINE + BAR / 2 - 1), title, font=font(27), fill=INK, anchor="mm")
    hole = fine((26, 26), lambda d: d.ellipse((2, 2, 26 * f - 3, 26 * f - 3), fill=PAPER, outline=INK, width=LINE * f))
    body.alpha_composite(hole, (22, LINE + BAR // 2 - 14))
    out = rounded(w, h, 0, INK).copy()
    out.paste(body, (0, 0), rounded(w, h, LINE, "white").getchannel("A"))
    return out


def pointer():
    """The mouse pointer. Its tip is at 4, 4."""
    points = [(4, 4), (4, 50), (15, 40), (23, 58), (32, 54), (24, 37), (39, 37)]
    at = [(x * FINE, y * FINE) for x, y in points]

    def draw(d):
        d.line(at + at[:2], fill="white", width=8 * FINE, joint="curve")
        d.polygon(at, fill=INK)

    return fine((46, 66), draw)


def keys(text):
    """Keys that are pressed together, such as Ctrl+V."""
    letters = font(30)
    names = text.split("+")
    widths = [max(58, int(letters.getlength(n)) + 34) for n in names]
    out = Image.new("RGBA", (sum(widths) + 34 * (len(names) - 1) + 2, 66))
    draw = ImageDraw.Draw(out)
    x = 0
    for i, (name, w) in enumerate(zip(names, widths)):
        if i:
            draw.text((x + 17, 28), "+", font=letters, fill=INK, anchor="mm")
            x += 34
        cap = fine((w, 64), lambda d: (d.rounded_rectangle((0, 0, w * FINE - 1, 64 * FINE - 1), 12 * FINE, fill=INK),
                                       d.rounded_rectangle((LINE * FINE, LINE * FINE, (w - LINE) * FINE - 1, 55 * FINE), 9 * FINE, fill="white")))
        out.alpha_composite(cap, (x, 0))
        draw.text((x + w / 2, 28), name, font=letters, fill=INK, anchor="mm")
        x += w
    return out


def mark(picture, kind, x, y, w, h):
    """A line round a text: a plain box with a key for an original, a tag for what stands in its place."""
    more = 40  # behind the text, for the key or the hole
    below = 2 if kind == "original" else 7  # the line must not cover the "_" of a mask
    size = (int(w) + more + 9, int(h) + 2 + below)
    f = FINE
    right, low = size[0] * f - 1, size[1] * f - 1

    def box(d):
        d.rectangle((0, 0, right, low), outline=RED, width=LINE * f)
        cx, cy, r = right - 34 * f, low / 2, 7 * f
        d.ellipse((cx - r, cy - r, cx + r, cy + r), outline=RED, width=LINE * f)
        d.line((cx + r, cy, cx + r + 17 * f, cy), fill=RED, width=LINE * f)
        for tooth in (9, 15):
            d.line((cx + r + tooth * f, cy, cx + r + tooth * f, cy + 7 * f), fill=RED, width=LINE * f)

    def tag(d):
        colour = GREEN if kind == "mask" else GREY  # a note is no mask: the vault does not know it
        cut = low * 0.32
        half = LINE * f / 2
        edge = [(half, half), (right - cut, half), (right - half, cut), (right - half, low - cut), (right - cut, low - half), (half, low - half)]
        d.line(edge + edge[:2], fill=colour, width=LINE * f, joint="curve")
        cx, cy, r = right - 21 * f, low / 2, 6 * f
        d.ellipse((cx - r, cy - r, cx + r, cy + r), outline=colour, width=LINE * f)

    picture.alpha_composite(fine(size, box if kind == "original" else tag), (round(x) - 3, round(y) - 2))


def logo():
    """The logo, as small as docs/media/README.md allows. A tree without one gives a picture without one."""
    if not LOGO.exists():
        return None
    data = subprocess.run(["rsvg-convert", "-w", str(LOGO_WIDTH), str(LOGO)], capture_output=True, check=True).stdout
    return Image.open(io.BytesIO(data)).convert("RGBA")


def put_together(windows):
    """Windows below each other on paper. Returns the picture and, for the inside of each window, its left, top and bottom."""
    side, between = (WIDTH - windows[0].width) // 2, 30
    sign = logo()
    room = LOGO_WIDTH // 9  # to be left free round the logo
    foot = room + sign.height + room if sign else side
    out = Image.new("RGBA", (WIDTH, side + sum(w.height + between for w in windows) - between + foot), PAPER)
    y, inside = side, []
    for w in windows:
        out.alpha_composite(w, (side, y))
        inside.append((side + LINE, y + LINE + BAR, y + w.height - LINE))
        y += w.height + between
    if sign:
        out.alpha_composite(sign, (WIDTH - side - sign.width, out.height - room - sign.height))
    return out, inside


class Colours:
    """A palette for some pictures. The flat colours of large areas keep their exact value in it."""

    def __init__(self, pictures, count):
        together = Image.new("RGB", (WIDTH, sum(p.height for p in pictures)))
        y = 0
        for p in pictures:
            together.paste(p, (0, y))
            y += p.height
        colours = sorted(together.getcolors(1 << 24), reverse=True)
        self.flat = [colour for _, colour in colours[:5]]
        # Counted dot by dot, large areas would leave nothing for a soft shadow.
        some = [colour for n, colour in colours for _ in range(min(50, round(n**0.5)))]
        sample = Image.new("RGB", (len(some), 1))
        sample.putdata(some)
        rest = sample.quantize(count - len(self.flat), Image.Quantize.MEDIANCUT, dither=Image.Dither.NONE).getpalette()
        self.palette = Image.new("P", (1, 1))
        self.palette.putpalette([v for colour in self.flat for v in colour] + rest)

    def of(self, picture):
        out = picture.quantize(palette=self.palette, dither=Image.Dither.NONE)
        for i, colour in enumerate(self.flat):
            # Pillow looks for the nearest colour in steps of four, and misses these by a little.
            other = ImageChops.difference(picture, Image.new("RGB", picture.size, colour)).convert("L")
            out.paste(i, mask=other.point(lambda v: 0 if v else 255))
        return out


def save_png(picture, path):
    picture = picture.convert("RGB")
    Colours([picture], 256).of(picture).save(path, optimize=True)


def save_gif(frames, path):
    """frames: pairs of a picture and its milliseconds. Only what changes is written."""
    colours = Colours([p for p, ms in frames if ms > 2 * TICK], 255)
    small, times = [], []
    for picture, ms in frames:
        p = colours.of(picture)
        if small and p.tobytes() == small[-1].tobytes():
            times[-1] += ms
            continue
        small.append(p)
        times.append(ms)
    small[0].save(path, save_all=True, append_images=small[1:], duration=times, loop=0, optimize=True, disposal=1)


def screen(path):
    """The screen of the container, in the form in which the X server writes it down."""
    data = pathlib.Path(path).read_bytes()
    head = struct.unpack(">25I", data[:100])
    width, height, stride, colours = head[4], head[5], head[12], head[19]
    begin = head[0] + 12 * colours
    return Image.frombuffer("RGB", (width, height), data[begin:begin + stride * height], "raw", "BGRX", stride, 1).copy()


def chat(folder, output):
    story = json.loads((folder / "chat.json").read_text())
    scale = story["scale"]
    titles = {"file": "~/shop/.env", "chat": "Example chat"}
    arrow = pointer()
    known = {}

    def scene(step):
        """Both windows as they are after a step, with the lines round secrets and masks."""
        name = json.dumps([step["shown"], step["marks"]])
        if name not in known:
            shots = []
            for where, title in titles.items():
                shot = Image.open(folder / step["shown"][where]).convert("RGBA")
                for m in step["marks"][where]:
                    for x, y, w, h in m["at"]:
                        mark(shot, m["kind"], x * scale, y * scale, w * scale, h * scale)
                shots.append(window(shot, title))
            known[name] = put_together(shots)
        picture, inside = known[name]
        return picture, dict(zip(titles, inside))

    def with_hand(picture, at, step):
        out = picture.copy()
        if step["keys"]:  # at the bottom: the notices of claimtag stand at the top
            cap = keys(step["keys"])
            x, _, low = step["inside"][step["where"]]
            out.alpha_composite(cap, (WIDTH - x - cap.width - 40, low - cap.height - 22))
        if step["press"]:
            ring = fine((72, 72), lambda d: d.ellipse((8, 8, 72 * FINE - 9, 72 * FINE - 9), outline=INK + "90", width=5 * FINE))
            out.alpha_composite(ring, (round(at[0]) - 36, round(at[1]) - 36))
        out.alpha_composite(arrow, (round(at[0]) - 4, round(at[1]) - 4))
        return out.convert("RGB")

    frames, at, before = [], None, None
    for step in story["steps"]:
        picture, inside = scene(step)
        step["inside"] = inside
        x, y, _ = inside[step["where"]]
        to = (x + step["x"] * scale, y + step["y"] * scale)
        if step["travel"] and at:
            count = max(1, round(step["travel"] / TICK))
            for k in range(1, count + 1):
                part = k / count
                part = part * part * (3 - 2 * part)  # it starts and stops gently
                here = tuple(a + (b - a) * part for a, b in zip(at, to))
                dragged = step["press"] and not step["hold"]
                frames.append((with_hand(before, here, {**step, "keys": "", "press": dragged}), TICK))
        if step["hold"]:
            frames.append((with_hand(picture, to, step), step["hold"]))
        if step.get("still"):
            save_png(with_hand(picture, to, {**step, "keys": ""}), output / "shot-chat.png")
        at, before = to, picture
    save_gif(frames, output / "chat.gif")


def popup(folder, output):
    """The window of the browser as it stood on the screen, from below its tabs down to the popup's end."""
    shot = screen(folder / "popup.xwd").convert("RGBA")
    told = json.loads((folder / "popup.json").read_text())
    x, y, w, h = told["popup"]
    ImageDraw.Draw(shot).rectangle((x - 2, y - 2, x + w + 1, y + h + 1), outline=INK, width=2)
    shot = shot.crop((0, told["top"], told["width"], y + h + 40))
    save_png(put_together([window(shot, told["title"])])[0], output / "shot-popup.png")


def editor(folder, output):
    shot = Image.open(folder / "editor.png").convert("RGBA")
    title = json.loads((folder / "editor.json").read_text())["title"]
    save_png(put_together([window(shot, title)])[0], output / "shot-editor.png")


if __name__ == "__main__":
    taken, part, made = pathlib.Path(sys.argv[1]), sys.argv[2], pathlib.Path(sys.argv[3])
    if part == "browser":
        chat(taken, made)
        popup(taken, made)
    else:
        editor(taken, made)
