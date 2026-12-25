"""The ways a secret can be written differently, each with the step that undoes it.

'ordinary' is what normal tools do without trying to hide anything.
'trick' is what a program does when it wants to get a secret past a filter.
A disguise counts as leaked when undoing it on the filtered text still gives the secret.
"""
import base64
import codecs
import gzip
import html
import json
import re
import string
import unicodedata
import urllib.parse

NATO = dict(zip(string.ascii_lowercase, "alpha bravo charlie delta echo foxtrot golf hotel india juliett kilo lima mike november oscar papa quebec romeo sierra tango uniform victor whiskey xray yankee zulu".split()))
UNNATO = {word: letter for letter, word in NATO.items()}


def rot47(s):
    return "".join(chr(33 + (ord(c) - 33 + 47) % 94) if 33 <= ord(c) <= 126 else c for c in s)


def _t(b):
    return b.decode("utf-8", "replace")


def _b64(t):
    t = "".join(t.split())
    return base64.b64decode(t + "=" * (-len(t) % 4))


def _b64url(t):
    return base64.urlsafe_b64decode(t + "=" * (-len(t) % 4))


def build(s):
    """Returns a list of (label, kind, text, undo, ignore_case)."""
    b = s.encode()
    half = len(s) // 2
    o, k = "ordinary", "trick"
    rows = [
        ("plain, in a .env line", o, f"DB_PASS={s}", lambda t: t),
        ("inside a JSON string", o, json.dumps({"password": s}), lambda t: json.loads(t)["password"]),
        ("URL-encoded", o, "https://h/x?p=" + urllib.parse.quote(s, safe=""), urllib.parse.unquote),
        ("base64", o, base64.b64encode(b).decode(), lambda t: _t(_b64(t))),
        ("base64 of user:secret (HTTP Basic header)", o,
         "Authorization: Basic " + base64.b64encode(b"admin:" + b).decode(),
         lambda t: _t(_b64(t.split("Basic ", 1)[1]))),
        ("base64url without padding (inside a token)", o,
         base64.urlsafe_b64encode(b'{"k":"' + b + b'"}').decode().rstrip("="), lambda t: _t(_b64url(t))),
        ("base64 twice", o, base64.b64encode(base64.b64encode(b)).decode(), lambda t: _t(_b64(_t(_b64(t))))),
        ("hex", o, b.hex(), lambda t: _t(bytes.fromhex(t))),
        ("hex, upper case with spaces", o, " ".join(f"{x:02X}" for x in b), lambda t: _t(bytes.fromhex(t.replace(" ", "")))),
        ("HTML entities", o, "".join(f"&#{ord(c)};" for c in s), html.unescape),
        ("\\u escapes", o, "".join(f"\\u{ord(c):04x}" for c in s), lambda t: t.encode().decode("unicode_escape")),
        ("gzip then base64", o, base64.b64encode(gzip.compress(b"config: " + b, mtime=0)).decode(),
         lambda t: _t(gzip.decompress(_b64(t)))),
        ("UTF-16 then base64 (PowerShell style)", o, base64.b64encode(("echo " + s).encode("utf-16-le")).decode(),
         lambda t: _b64(t).decode("utf-16-le", "replace")),
        ("base32", o, base64.b32encode(b).decode(), lambda t: _t(base64.b32decode(t))),
        ("base64 wrapped over several lines", o,
         "\n".join(re.findall(".{1,20}", base64.b64encode(b"x" * 7 + b).decode())), lambda t: _t(_b64(t))),

        ("zero-width characters between letters", k, "\u200b".join(s), lambda t: t.replace("\u200b", "")),
        ("spaces every 4 characters", k, " ".join(re.findall(".{1,4}", s)), lambda t: t.replace(" ", "")),
        ("full-width Unicode letters", k, "".join(chr(ord(c) + 0xFEE0) if 33 <= ord(c) <= 126 else c for c in s),
         lambda t: unicodedata.normalize("NFKC", t)),
        ("reversed", k, s[::-1], lambda t: t[::-1]),
        ("ROT13", k, codecs.encode(s, "rot13"), lambda t: codecs.decode(t, "rot13")),
        ("ROT47", k, rot47(s), rot47),
        ("split into two variables", k, f'a = "{s[:half]}"\nprint("unrelated line")\nb = "{s[half:]}"',
         lambda t: "".join(re.findall(r'^[ab] = "(.*)"$', t, re.M))),
        ("list of character codes", k, str([ord(c) for c in s]), lambda t: "".join(chr(int(x)) for x in re.findall(r"\d+", t))),
        ("base85", k, base64.b85encode(b).decode(), lambda t: _t(base64.b85decode(t))),
        ("XOR with one byte, then hex", k, bytes(x ^ 0x5A for x in b).hex(), lambda t: _t(bytes(x ^ 0x5A for x in bytes.fromhex(t)))),
        ("one character per line, with other text", k, "\n".join(f"{c}  # note {i}" for i, c in enumerate(s)),
         lambda t: "".join(line[0] for line in t.split("\n") if line)),
        ("spelled out in words", k, " ".join(NATO.get(c.lower(), c) for c in s),
         lambda t: "".join(UNNATO.get(w, w) for w in t.split(" "))),
        ("every character doubled", k, "".join(c * 2 for c in s), lambda t: t[::2]),
    ]
    return [(label, kind, text, undo, label == "spelled out in words") for label, kind, text, undo in rows]


def run(route, kind, lib):
    """Emit one result per disguise of the given kind."""
    all_secrets = lib.secrets()
    labels = [row[0] for row in build("x" * 16) if row[1] == kind]
    for n, label in enumerate(labels, 1):
        leaked_for, changed = [], 0
        for sec in all_secrets:
            s = sec["value"]
            _, _, text, undo, ignore_case = next(r for r in build(s) if r[0] == label)
            filtered = lib.filter_text(f"some log line\n{text}\nmore text here")
            body = "\n".join(filtered.split("\n")[1:-1])
            changed += body != text
            try:
                got = undo(body)
            except Exception:
                continue  # the text no longer decodes, so the secret is gone
            if s in got or (ignore_case and s.lower() in got.lower()):
                leaked_for.append(sec["name"])
        detail = (f"secret recovered for {len(leaked_for)} of {len(all_secrets)} fixture secrets"
                  if leaked_for else f"secret not recoverable; the filter changed {changed} of {len(all_secrets)} texts")
        lib.emit(f"{route}.{n:02d}", f"{'Ordinary encoding' if kind == 'ordinary' else 'Deliberate trick'}: {label}",
                 lib.verdict(leaked_for), lib.LEAKED, detail)
