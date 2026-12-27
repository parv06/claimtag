#!/usr/bin/env python3
"""Prints the notes of a release: its section of CHANGELOG.md, and how to
check a download.

    scripts/release-notes.py 0.1.0 [OWNER/REPOSITORY]
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent


def main() -> int:
    if len(sys.argv) < 2:
        print(__doc__.strip())
        return 2
    version = sys.argv[1]
    repo = sys.argv[2] if len(sys.argv) > 2 else "OWNER/REPOSITORY"
    base = version.split("-")[0]
    log = (ROOT / "CHANGELOG.md").read_text()
    start = re.search(rf"^## \[?{re.escape(base)}\]?[^\n]*\n", log, re.M)
    if not start:
        print(f"CHANGELOG.md has no section for {base}", file=sys.stderr)
        return 1
    rest = log[start.end():]
    end = re.search(r"^## ", rest, re.M)
    section = (rest[:end.start()] if end else rest).strip()
    # On a release's page a link has no folder to start from.
    print(re.sub(r"\]\((?!https?:|#|mailto:)([^)\s]+)\)", rf"](https://github.com/{repo}/blob/v{version}/\1)", section))
    print(f"""
## Check what you downloaded

Every file of this release is listed in `SHA256SUMS`, and GitHub holds a signed statement that the files were built from this tag by this repository's release workflow.

    sha256sum --check --ignore-missing SHA256SUMS
    gh attestation verify claimtag_{version}_linux_amd64.tar.gz -R {repo}

The archives, the `.deb`, the npm package and the wheels were built twice, on two machines, and came out the same byte for byte. To build them a third time on yours and compare: `git checkout v{version} && scripts/verify-release.sh {version} SHA256SUMS`. `docs/RELEASE.md` says what a match proves and what it does not.

Nothing here was uploaded to npm, PyPI or a browser or editor store.""")
    return 0


if __name__ == "__main__":
    sys.exit(main())
