#!/usr/bin/env python3
"""Keeps the translations of README.md in step with the English text.

The English README.md is the reference. A translation lives in
i18n/README.<code>.md and has the same structure: the same headings in the
same order, the same tables, the same commands, the same links. This script
does the parts that need no knowledge of a language, and checks the rest.

    python3 scripts/i18n.py list           the languages and the state of each
    python3 scripts/i18n.py fix ru de      after a translation was written or
                                           edited: the title, the language line,
                                           the link targets, the anchors of
                                           headings, the lines that are the same
                                           in every language, and the stamp. It
                                           touches only the files it is given
    python3 scripts/i18n.py bars           after a language was added: the
                                           language line of every file
    python3 scripts/i18n.py check          every translation against README.md
    python3 scripts/i18n.py check --strict also fail for one that is behind

Each translation carries a stamp: a hash of the English text it was made
from. When the English text changes, the translation is "behind": `check`
says so and does not compare the structure of that file (it can no longer
match). A translation that is not behind must match, or `check` fails.
`fix` writes a new stamp only when the structure matches the English text.

Only the standard library is used.
"""

import hashlib
import pathlib
import re
import sys
import unicodedata

ROOT = pathlib.Path(__file__).resolve().parent.parent
ENGLISH = ROOT / "README.md"
FOLDER = ROOT / "i18n"

# The order is the order of the language line.
LANGUAGES = [
    ("en", "English"),
    ("ru", "Русский"),
    ("be", "Беларуская"),
    ("kk", "Қазақша"),
    ("uk", "Українська"),
    ("pl", "Polski"),
    ("de", "Deutsch"),
    ("ro", "Română"),
    ("et", "Eesti"),
    ("lv", "Latviešu"),
    ("lt", "Lietuvių"),
    ("ka", "ქართული"),
    ("hy", "Հայերեն"),
    ("az", "Azərbaycanca"),
    ("ky", "Кыргызча"),
    ("tg", "Тоҷикӣ"),
    ("tk", "Türkmençe"),
    ("uz", "O‘zbekcha"),
    ("ja", "日本語"),
    ("tr", "Türkçe"),
]
NAMES = dict(LANGUAGES)

# A rough test that a file is in the language its name says. For each
# language: letters that its ordinary text cannot do without, and letters
# that do not belong to it. It catches a file written in a neighbouring
# language; it says nothing about the quality of a translation.
LETTERS = {
    "ru": ("ыэъ", "іїєўқңөүғәұҳҷӣӯ"),
    "be": ("ўі", "иїєқңөүғәұҳҷӣӯ"),
    "uk": ("їєі", "ыэёўқңөүғәұҳҷӣӯ"),
    "kk": ("қәңұі", "їєўҳҷӣӯ"),
    "ky": ("ңөү", "қғәұіїєўҳҷӣӯ"),
    "tg": ("ӣҳқҷӯғ", "ыщїєўәңөүұі"),
    "pl": ("ąęłż", "äßășțõāēėə"),
    "de": ("äöüß", "ąęłășțõāēėəğı"),
    "ro": ("ășțî", "ąęłßõāēėəğı"),
    "et": ("õäöü", "ąęłßășțāēėəğı"),
    "lv": ("āēīūšķļņ", "ąęłßășțõėəğı"),
    "lt": ("ėųūįšžą", "łßășțõāēəğı"),
    "az": ("əğıöşüç", "ňýäßąęłășț"),
    "tk": ("ňýžäöüşç", "əğıßąęłășț"),
    "uz": ("", "əşçğıüöňýäßąęł"),
    "tr": ("ğışçöü", "əňýäßąęłășț"),
}
SCRIPTS = {"ka": "GEORGIAN", "hy": "ARMENIAN", "ja": ("HIRAGANA", "KATAKANA", "CJK")}

BAR = "Languages: "
STAMP = re.compile(r"^<!-- translated from README\.md, stamp ([0-9a-f]{16}) -->$", re.M)
HEADING = re.compile(r"^(#{1,6}) (.*)$")
ANCHOR = re.compile(r'^<a name="([^"]*)"></a>')
LINK = re.compile(r"\]\(([^)\s]+)\)")
CODE = re.compile(r"`[^`\n]+`")
COMMENT = re.compile(r"\s{2,}# ")
PLACE = re.compile(r'\b(src|srcset|href)="([^"]+)"')


def path_of(code):
    return ENGLISH if code == "en" else FOLDER / f"README.{code}.md"


def present():
    return [c for c, _ in LANGUAGES if path_of(c).exists()]


def bar(code):
    """The language line as it stands in the file of this language."""
    parts = []
    for other, name in LANGUAGES:
        if not path_of(other).exists():
            continue
        if other == code:
            parts.append(f"**{name}**")
        elif code == "en":
            parts.append(f"[{name}](i18n/README.{other}.md)")
        elif other == "en":
            parts.append(f"[{name}](../README.md)")
        else:
            parts.append(f"[{name}](README.{other}.md)")
    return BAR + " / ".join(parts)


def without_bar(text):
    return "\n".join(l for l in text.split("\n") if not l.startswith(BAR))


def stamp_of(english):
    return hashlib.sha256(without_bar(english).encode()).hexdigest()[:16]


def anchor_of(title, seen):
    """The anchor GitHub gives a heading."""
    text = re.sub(r"`", "", title).strip().lower()
    text = "".join(c for c in text if c.isalnum() or c in " -_")
    text = text.replace(" ", "-")
    n = seen.get(text, 0)
    seen[text] = n + 1
    return text if n == 0 else f"{text}-{n}"


def is_code(line):
    return line.startswith("    ") and line.strip() != ""


def blocks(text):
    """The structure of a README: a list of (kind, lines)."""
    out, lines, i = [], text.split("\n"), 0
    while i < len(lines):
        line = lines[i]
        if line.strip() == "":
            i += 1
            continue
        if is_code(line):
            j = i
            while j < len(lines) and (is_code(lines[j]) or (lines[j].strip() == "" and j + 1 < len(lines) and is_code(lines[j + 1]))):
                j += 1
            out.append(("code", lines[i:j]))
        elif HEADING.match(line):
            out.append((f"h{len(HEADING.match(line).group(1))}", [line]))
            j = i + 1
        elif line.startswith("|"):
            j = i
            while j < len(lines) and lines[j].startswith("|"):
                j += 1
            out.append(("table", lines[i:j]))
        elif re.match(r"^(- |\d+\. )", line):
            j = i
            while j < len(lines) and lines[j].strip() != "" and not is_code(lines[j]):
                j += 1
            out.append(("list", lines[i:j]))
        elif line.startswith(">"):
            j = i
            while j < len(lines) and lines[j].startswith(">"):
                j += 1
            out.append(("quote", lines[i:j]))
        elif STAMP.match(line):
            j = i + 1
        else:
            j = i
            while j < len(lines) and lines[j].strip() != "" and not HEADING.match(lines[j]) and not lines[j].startswith("|"):
                j += 1
            out.append(("text", lines[i:j]))
        i = j
    return out


def verbatim(lines):
    """True for a block that holds no words to translate: badges, a row of links to documents."""
    rest = re.sub(r"\([^()]*\)", "", " ".join(lines))     # where links and pictures point
    while True:                                           # their labels, also one inside another
        less = re.sub(r"!?\[[^\[\]]*\]", "", rest)
        if less == rest:
            break
        rest = less
    return re.sub(r"[·/\s]", "", rest) == ""


def cells(row):
    return [c.strip() for c in re.split(r"(?<!\\)\|", row.strip().strip("|"))]


def to_translation(target):
    """A link target of README.md as it must stand in a file one folder down."""
    if target.startswith(("http://", "https://", "#", "mailto:")):
        return target
    return "../" + target


def title_for_translation(line):
    """The title is the logo, and the same in every language. Only the places of its files differ."""
    return PLACE.sub(lambda m: f'{m.group(1)}="{to_translation(m.group(2))}"', line)


def letters_outside_code(text):
    text = "\n".join(l for l in text.split("\n") if not is_code(l))
    text = CODE.sub("", text)
    text = re.sub(r"\]\([^)]*\)", "]", text)
    text = re.sub(r"<[^>]*>", "", text)
    return [c for c in text if c.isalpha()]


def compare(code, english, text):
    """Everything that is wrong with a translation, as a list of sentences."""
    wrong = []
    en, tr = blocks(without_bar(english)), blocks(without_bar(text))

    # The translation has one block more: the note that it is a translation.
    notes = [b for b in tr[:4] if b[0] == "quote"]
    if not notes:
        wrong.append("the note that this is a translation (a quoted block near the top) is missing")
    else:
        tr.remove(notes[0])

    if [k for k, _ in en] != [k for k, _ in tr]:
        for n, (a, b) in enumerate(zip(en, tr)):
            if a[0] != b[0]:
                wrong.append(f"block {n + 1} is a {b[0]} where README.md has a {a[0]}: README.md has {a[1][0][:70]!r}, the translation {b[1][0][:70]!r}")
                break
        else:
            wrong.append(f"README.md has {len(en)} blocks, the translation has {len(tr)}")
        return wrong

    seen = {}
    for n, ((kind, a), (_, b)) in enumerate(zip(en, tr)):
        where = f"block {n + 1} ({a[0][:50]!r})"
        if kind.startswith("h"):
            want = anchor_of(HEADING.match(a[0]).group(2), seen)
            got = ANCHOR.match(HEADING.match(b[0]).group(2))
            if kind == "h1":
                if b[0] != title_for_translation(a[0]):
                    wrong.append(f"{where}: the title is the same in every language and differs here (run fix)")
            elif not got or got.group(1) != want:
                wrong.append(f"{where}: the heading does not start with <a name=\"{want}\"></a> (run fix)")
        elif kind == "code":
            if len(a) != len(b):
                wrong.append(f"{where}: the code block has {len(b)} lines, README.md has {len(a)}")
            for x, y in zip(a, b):
                if COMMENT.split(x)[0].rstrip() != COMMENT.split(y)[0].rstrip():
                    wrong.append(f"{where}: a command differs: {y.strip()[:80]!r} against {x.strip()[:80]!r}")
        elif kind == "table":
            if len(a) != len(b):
                wrong.append(f"{where}: the table has {len(b)} rows, README.md has {len(a)}")
            for x, y in zip(a, b):
                if len(cells(x)) != len(cells(y)):
                    wrong.append(f"{where}: a row has {len(cells(y))} cells, README.md has {len(cells(x))}: {y[:60]!r}")
        elif kind == "list":
            items = lambda ls: sum(1 for l in ls if re.match(r"^(- |\d+\. )", l))
            if items(a) != items(b):
                wrong.append(f"{where}: the list has {items(b)} items, README.md has {items(a)}")
        if verbatim(a):
            want_lines = [LINK.sub(lambda m: f"]({to_translation(m.group(1))})", l) for l in a]
            if b != want_lines:
                wrong.append(f"{where}: this block is the same in every language and differs here (run fix)")
        elif kind in ("text", "list", "quote") and a == b and len(" ".join(a)) > 60:
            wrong.append(f"{where}: left in English")
        want_code = sorted(CODE.findall("\n".join(a))) if kind != "code" else []
        got_code = sorted(CODE.findall("\n".join(b))) if kind != "code" else []
        if want_code != got_code:
            missing = [c for c in want_code if want_code.count(c) > got_code.count(c)]
            extra = [c for c in got_code if got_code.count(c) > want_code.count(c)]
            wrong.append(f"{where}: text in backticks differs. Missing: {sorted(set(missing))[:6]}. Not in README.md: {sorted(set(extra))[:6]}")
        want_links = sorted(to_translation(t) for t in LINK.findall("\n".join(a))) if kind != "code" else []
        got_links = sorted(LINK.findall("\n".join(b))) if kind != "code" else []
        if want_links != got_links:
            wrong.append(f"{where}: the links differ. Wanted {want_links[:8]}, found {got_links[:8]} (run fix; a link must not be dropped or added)")

    for target in set(LINK.findall(text)) | {place for _, place in PLACE.findall(text)}:
        if not target.startswith(("http://", "https://", "#", "mailto:")):
            if not (FOLDER / target.split("#")[0]).exists():
                wrong.append(f"the link target {target} does not exist")

    letters = letters_outside_code(without_bar(text))
    if code in LETTERS:
        need, never = LETTERS[code]
        low = "".join(letters).lower()
        for c in need:
            if low.count(c) < 3:
                wrong.append(f"the letter {c!r} hardly occurs: is this text in {NAMES[code]}?")
        for c in never:
            if low.count(c) > 2:
                wrong.append(f"the letter {c!r} occurs {low.count(c)} times and is not a letter of {NAMES[code]}")
    if code in SCRIPTS:
        want = SCRIPTS[code] if isinstance(SCRIPTS[code], tuple) else (SCRIPTS[code],)
        own = sum(1 for c in letters if unicodedata.name(c, "").startswith(want))
        if letters and own / len(letters) < 0.5:
            wrong.append(f"only {own * 100 // len(letters)}% of the letters outside code are in the script of {NAMES[code]}")
    elif code in ("ru", "be", "uk", "kk", "ky", "tg"):
        own = sum(1 for c in letters if unicodedata.name(c, "").startswith("CYRILLIC"))
        if letters and own / len(letters) < 0.6:
            wrong.append(f"only {own * 100 // len(letters)}% of the letters outside code are Cyrillic")
    en_len, tr_len = len(without_bar(english)), len(without_bar(text))
    if not 0.45 < tr_len / en_len < 2.2:
        wrong.append(f"the translation is {tr_len * 100 // en_len}% of the length of README.md")
    return wrong


def set_bar(text, code):
    lines = text.split("\n")
    for i, l in enumerate(lines):
        if l.startswith(BAR):
            lines[i] = bar(code)
            return "\n".join(lines)
    # No language line yet: it goes under the title.
    for i, l in enumerate(lines):
        if l.startswith("# "):
            lines[i + 1:i + 1] = ["", bar(code)]
            return "\n".join(lines)
    raise SystemExit(f"{path_of(code)}: no title to put the language line under")


def fix(code, english):
    """The parts of a translation that need no knowledge of the language."""
    path = path_of(code)
    text = STAMP.sub("", path.read_text()).replace("\r\n", "\n")
    text = re.sub(r"\n{3,}", "\n\n", text).strip("\n") + "\n"
    text = set_bar(text, code)

    en = blocks(without_bar(english))
    tr = blocks(without_bar(text))
    notes = [b for b in tr[:4] if b[0] == "quote"]
    if notes:
        tr.remove(notes[0])
    lines = text.split("\n")
    if [k for k, _ in en] == [k for k, _ in tr]:
        seen, at = {}, 0
        for (kind, a), (_, b) in zip(en, tr):
            # Find this block's first line, going forward only.
            at = next(i for i in range(at, len(lines)) if lines[i] == b[0])
            if kind.startswith("h"):
                want = anchor_of(HEADING.match(a[0]).group(2), seen)
                m = HEADING.match(lines[at])
                title = re.sub(r'^(<a name="[^"]*"></a>)+', "", m.group(2))
                lines[at] = title_for_translation(a[0]) if kind == "h1" else f'{m.group(1)} <a name="{want}"></a>{title}'
            elif verbatim(a) and len(a) == len(b):
                lines[at:at + len(b)] = [LINK.sub(lambda m: f"]({to_translation(m.group(1))})", l) for l in a]
            at += len(b)
    text = "\n".join(lines)

    # Link targets: what is relative to the repository gets one folder up.
    english_targets = {t for t in LINK.findall(english) if not t.startswith(("http://", "https://", "#", "mailto:"))}
    text = LINK.sub(lambda m: f"](../{m.group(1)})" if m.group(1) in english_targets else m.group(0), text)

    wrong = compare(code, english, text)
    if not wrong:
        # The stamp goes after the note, where a reader of the source sees both.
        lines = text.split("\n")
        end = next(i for i, l in enumerate(lines) if l.startswith(">"))
        while end + 1 < len(lines) and lines[end + 1].startswith(">"):
            end += 1
        lines[end + 1:end + 1] = ["", f"<!-- translated from README.md, stamp {stamp_of(english)} -->"]
        text = "\n".join(lines)
    path.write_text(text)
    return wrong


def state(code, english):
    text = path_of(code).read_text()
    m = STAMP.search(text)
    if not m:
        return "no stamp", compare(code, english, text)
    if m.group(1) != stamp_of(english):
        return "behind", []
    return "in step", compare(code, english, text)


def main(args):
    if not args or args[0] not in ("list", "fix", "bars", "check"):
        print(__doc__)
        return 2
    english = ENGLISH.read_text()
    command, rest = args[0], [a for a in args[1:] if not a.startswith("--")]
    strict = "--strict" in args
    for code in rest:
        if code not in NAMES or code == "en":
            print(f"{code}: not one of the languages: {' '.join(c for c, _ in LANGUAGES[1:])}")
            return 2
        if not path_of(code).exists():
            print(f"{code}: {path_of(code).relative_to(ROOT)} does not exist")
            return 2
    codes = rest or [c for c in present() if c != "en"]
    failed = False

    if command == "fix":
        for code in codes:
            wrong = fix(code, english)
            print(f"{code} {NAMES[code]}: " + ("in step with README.md" if not wrong else f"{len(wrong)} thing(s) to correct by hand"))
            for w in wrong:
                print(f"    {w}")
            failed = failed or bool(wrong)
        return 1 if failed else 0

    if command == "bars":
        # The language line of every file names the files that exist now.
        for code in present():
            p = path_of(code)
            p.write_text(set_bar(p.read_text(), code))
        print("language line written in: " + " ".join(present()))
        return 0

    if bar("en") not in english.split("\n"):
        print("README.md: the language line does not name the files in i18n/ (run bars)")
        failed = True
    for target in set(LINK.findall(english)):
        if not target.startswith(("http://", "https://", "#", "mailto:")) and not (ROOT / target.split("#")[0]).exists():
            print(f"README.md: the link target {target} does not exist")
            failed = True
    for code in codes:
        text = path_of(code).read_text()
        if bar(code) not in text.split("\n"):
            print(f"{code} {NAMES[code]}: the language line is not current (run bars)")
            failed = True
        what, wrong = state(code, english)
        print(f"{code} {NAMES[code]}: {what}" + (f", {len(wrong)} thing(s) wrong" if wrong else ""))
        if command == "check":
            for w in wrong:
                print(f"    {w}")
        failed = failed or bool(wrong) or what == "no stamp" or (strict and what == "behind")
    missing = [f"{c} {n}" for c, n in LANGUAGES if not path_of(c).exists()]
    if missing:
        print("no file yet: " + ", ".join(missing))
    return 1 if failed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
