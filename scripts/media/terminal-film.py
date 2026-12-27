"""Makes the film and the still pictures out of what terminal-draw.mjs has drawn.

    terminal-film.py FOLDER OUT

writes OUT/demo.gif, OUT/demo.mp4 and OUT/shot-*.png. A file that is larger than it
may be stops the script.
"""

import collections
import json
import os
import subprocess
import sys

from PIL import Image

PAUSE = 3000  # the last picture stays this much longer before the film begins again
COLOURS = 63  # and one that means "as before"
APART = 14  # colours nearer to each other than this are one
LIMITS = {".gif": 3_000_000, ".mp4": 4_000_000, ".png": 300_000}


def load(folder, name):
    return Image.open(os.path.join(folder, name)).convert("RGB")


def palette(images):
    """The colours that are used most, each as it is. A terminal has few, and the
    steps between a letter and its background."""
    count = collections.Counter()
    for image in images:
        for n, colour in image.getcolors(1 << 24):
            count[colour] += n
    taken = []
    for colour, _ in count.most_common():
        if all(sum((a - b) ** 2 for a, b in zip(colour, other)) >= APART**2 for other in taken):
            taken.append(colour)
            if len(taken) == COLOURS:
                break
    one = Image.new("P", (1, 1))
    one.putpalette([part for colour in taken for part in colour])
    return one


def with_palette(image, colours):
    return image.quantize(palette=colours, dither=Image.Dither.NONE)


def gif(folder, film, path):
    colours = palette(load(folder, picture["file"]) for picture in film[:: max(len(film) // 25, 1)])
    # Its clock has steps of 10 milliseconds. What is rounded off is not lost.
    ends, now = [0], 0.0
    for picture in film:
        now += picture["ms"]
        ends.append(round(now / 10) * 10)
    ends[-1] += PAUSE
    # Pillow writes only the part of a picture that differs from the one before.
    images = (with_palette(load(folder, picture["file"]), colours) for picture in film)
    next(images).save(path, save_all=True, append_images=images, duration=[b - a for a, b in zip(ends, ends[1:])], loop=0, disposal=1, optimize=False)


def mp4(folder, film, path):
    last = film[-1]["file"]
    with open(os.path.join(folder, "film.txt"), "w") as f:
        for picture in film + [{"file": last, "ms": PAUSE}]:
            f.write("file '%s'\nduration %.3f\n" % (picture["file"], picture["ms"] / 1000))
        f.write("file '%s'\n" % last)  # ffmpeg leaves out the time of the last one
    subprocess.run(["ffmpeg", "-v", "error", "-y", "-f", "concat", "-i", os.path.join(folder, "film.txt"),
                    "-vf", "fps=25,scale=out_color_matrix=bt709:out_range=tv,format=yuv420p", "-c:v", "libx264", "-preset", "slow", "-crf", "20",
                    "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709", "-map_metadata", "-1", "-movflags", "+faststart", path], check=True)


def main():
    folder, out = sys.argv[1:]
    with open(os.path.join(folder, "frames.json")) as f:
        drawn = json.load(f)
    made = []
    for shot, file in drawn["stills"].items():
        image = load(folder, file)
        made.append(os.path.join(out, "shot-%s.png" % shot))
        with_palette(image, palette([image])).save(made[-1], optimize=True)
    for make, name in (gif, "demo.gif"), (mp4, "demo.mp4"):
        made.append(os.path.join(out, name))
        make(folder, drawn["film"], made[-1])
    for path in made:
        size, limit = os.path.getsize(path), LIMITS[os.path.splitext(path)[1]]
        print("%-30s %6d KB" % (path, size / 1000))
        if size > limit:
            sys.exit("%s may have %d KB" % (path, limit / 1000))


if __name__ == "__main__":
    main()
