#!/usr/bin/env python3
"""Refuses a release whose parts disagree about the version.

    scripts/check-version.py 0.1.0          the version of a release
    scripts/check-version.py 0.1.0-rc.1     a release candidate of 0.1.0

Every manifest that carries a version must carry the same one, and
CHANGELOG.md must have a section for it. Changes nothing.
"""
import json
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
JSON_MANIFESTS = [
    "extension/package.json",
    "editors/vscode/package.json",
    "plugins/claude-code/.claude-plugin/plugin.json",
    "plugins/codex/.codex-plugin/plugin.json",
]


def main() -> int:
    if len(sys.argv) != 2:
        print(__doc__.strip())
        return 2
    version = sys.argv[1]
    found = re.fullmatch(r"(\d+\.\d+\.\d+)(-rc\.\d+)?", version)
    if not found:
        print(f"{version!r} is not a version this project releases: 1.2.3 or 1.2.3-rc.1")
        return 1
    # A browser extension and an editor plugin cannot say "release
    # candidate": their manifests carry the plain version.
    base = found.group(1)
    wrong = []
    for name in JSON_MANIFESTS:
        have = json.loads((ROOT / name).read_text()).get("version")
        print(f"{'ok   ' if have == base else 'WRONG'} {name}: {have}")
        if have != base:
            wrong.append(name)
    gradle = "editors/jetbrains/build.gradle.kts"
    line = re.search(r'^version = "([^"]*)"$', (ROOT / gradle).read_text(), re.M)
    have = line.group(1) if line else None
    print(f"{'ok   ' if have == base else 'WRONG'} {gradle}: {have}")
    if have != base:
        wrong.append(gradle)
    # The programs carry the version with "-dev" in the source; the release
    # build sets the number. The source must be the source of this release.
    for name, pattern in [("internal/daemon/daemon.go", r'^var Version = "([^"]*)"$'),
                          ("cmd/claimtag-guard/main_linux.go", r'^var version = "([^"]*)"$')]:
        line = re.search(pattern, (ROOT / name).read_text(), re.M)
        have = line.group(1) if line else None
        print(f"{'ok   ' if have == base + '-dev' else 'WRONG'} {name}: {have}")
        if have != base + "-dev":
            wrong.append(name)
    heading = re.search(rf"^## \[?{re.escape(base)}\]?(\s|$)", (ROOT / "CHANGELOG.md").read_text(), re.M)
    print(f"{'ok   ' if heading else 'WRONG'} CHANGELOG.md: {'has' if heading else 'has no'} section \"## {base}\"")
    if not heading:
        wrong.append("CHANGELOG.md")
    if wrong:
        print(f"\nNot ready for {version}. Bring these in line first: {', '.join(wrong)}")
        return 1
    print(f"\nEvery part says {base}.")
    return 0


if __name__ == "__main__":
    sys.exit(main())
