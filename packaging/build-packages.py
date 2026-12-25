#!/usr/bin/env python3
"""Builds the npm package and the Python wheels from the programs GoReleaser built.

    goreleaser release --snapshot --clean
    python3 packaging/build-packages.py 0.1.0

It writes dist/npm/claimtag-<version>.tgz and dist/pypi/*.whl.
Nothing is uploaded.
"""
import base64
import hashlib
import json
import re
import shutil
import subprocess
import sys
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
DIST = ROOT / "dist"
PROGRAMS = ["claimtag", "claimtagd", "claimtag-host"]
# For each system and processor: the folder GoReleaser writes, the folder
# name inside the npm package (Node's own names for the system), and the
# wheel's platform tag. The programs are static, so the oldest tags are honest.
TARGETS = {
    ("linux", "amd64"): ("linux_amd64_v1", "linux-amd64", "manylinux2014_x86_64.manylinux_2_17_x86_64.musllinux_1_1_x86_64"),
    ("linux", "arm64"): ("linux_arm64_v8.0", "linux-arm64", "manylinux2014_aarch64.manylinux_2_17_aarch64.musllinux_1_1_aarch64"),
    ("darwin", "amd64"): ("darwin_amd64_v1", "darwin-amd64", "macosx_10_12_x86_64"),
    ("darwin", "arm64"): ("darwin_arm64_v8.0", "darwin-arm64", "macosx_11_0_arm64"),
    ("windows", "amd64"): ("windows_amd64_v1", "win32-amd64", "win_amd64"),
    ("windows", "arm64"): ("windows_arm64_v8.0", "win32-arm64", "win_arm64"),
}
SUMMARY = "Keeps real secrets away from AI tools: project files hold masks, a local vault holds the originals."


def file_name(name: str, target) -> str:
    return name + (".exe" if target[0] == "windows" else "")


def program(name: str, target) -> Path:
    path = DIST / f"{name}_{TARGETS[target][0]}" / file_name(name, target)
    if not path.exists():
        sys.exit(f"{path} is missing. Run: goreleaser release --snapshot --clean")
    return path


def build_npm(version: str) -> Path:
    out = DIST / "npm"
    stage = out / "package"
    shutil.rmtree(out, ignore_errors=True)
    shutil.copytree(ROOT / "packaging" / "npm", stage)
    for target in TARGETS:
        vendor = stage / "vendor" / TARGETS[target][1]
        vendor.mkdir(parents=True)
        for name in PROGRAMS:
            shutil.copy2(program(name, target), vendor / file_name(name, target))
            (vendor / file_name(name, target)).chmod(0o755)
    for extra in ("LICENSE", "NOTICE"):
        shutil.copy2(ROOT / extra, stage / extra)
    manifest = json.loads((stage / "package.json").read_text())
    manifest["version"] = version
    (stage / "package.json").write_text(json.dumps(manifest, indent=2) + "\n")
    done = subprocess.run(["npm", "pack", "--pack-destination", str(out)], cwd=stage, capture_output=True, text=True)
    if done.returncode != 0:
        sys.exit(done.stderr)
    return out / done.stdout.strip().splitlines()[-1]


def record_line(name: str, data: bytes) -> str:
    digest = base64.urlsafe_b64encode(hashlib.sha256(data).digest()).rstrip(b"=").decode()
    return f"{name},sha256={digest},{len(data)}"


def build_wheel(version: str, target) -> Path:
    out = DIST / "pypi"
    out.mkdir(parents=True, exist_ok=True)
    tag = f"py3-none-{TARGETS[target][2]}"
    info = f"claimtag-{version}.dist-info"
    readme = (ROOT / "packaging" / "pypi" / "README.md").read_text()
    files: list[tuple[str, bytes, int]] = []
    # Files under <name>.data/scripts are copied into the environment's bin
    # folder as they are: the programs land on the PATH with no wrapper.
    for name in PROGRAMS:
        files.append((f"claimtag-{version}.data/scripts/{file_name(name, target)}", program(name, target).read_bytes(), 0o755))
    metadata = "\n".join([
        "Metadata-Version: 2.1",
        "Name: claimtag",
        f"Version: {version}",
        f"Summary: {SUMMARY}",
        "License: Apache-2.0",
        "Keywords: secrets,security,ai,env,vault,mask",
        "Classifier: License :: OSI Approved :: Apache Software License",
        "Classifier: Operating System :: POSIX :: Linux",
        "Classifier: Operating System :: MacOS",
        "Classifier: Operating System :: Microsoft :: Windows",
        "Classifier: Topic :: Security",
        "Classifier: Programming Language :: Go",
        "Requires-Python: >=3.8",
        "Description-Content-Type: text/markdown",
        "",
        readme,
    ])
    wheel = "\n".join(["Wheel-Version: 1.0", "Generator: claimtag build-packages", "Root-Is-Purelib: false"]
                      + [f"Tag: py3-none-{t}" for t in TARGETS[target][2].split(".")] + [""])
    files.append((f"{info}/METADATA", metadata.encode(), 0o644))
    files.append((f"{info}/WHEEL", wheel.encode(), 0o644))
    files.append((f"{info}/licenses/LICENSE", (ROOT / "LICENSE").read_bytes(), 0o644))
    files.append((f"{info}/licenses/NOTICE", (ROOT / "NOTICE").read_bytes(), 0o644))
    record = "\n".join([record_line(n, d) for n, d, _ in files] + [f"{info}/RECORD,,", ""])
    files.append((f"{info}/RECORD", record.encode(), 0o644))

    path = out / f"claimtag-{version}-{tag}.whl"
    with zipfile.ZipFile(path, "w", zipfile.ZIP_DEFLATED) as z:
        for name, data, mode in files:
            entry = zipfile.ZipInfo(name, date_time=(2026, 1, 1, 0, 0, 0))  # a fixed date: the same input gives the same wheel
            entry.external_attr = (0o100000 | mode) << 16
            entry.compress_type = zipfile.ZIP_DEFLATED
            z.writestr(entry, data)
    return path


def wheel_version(version: str) -> str:
    """The version as Python packaging writes it: 1.2.3-rc.1 is 1.2.3rc1 there."""
    found = re.fullmatch(r"(\d+\.\d+\.\d+)(?:-rc\.(\d+))?", version)
    if not found:
        sys.exit(f"{version!r} is not a version this project releases: 1.2.3 or 1.2.3-rc.1")
    return found.group(1) + (f"rc{found.group(2)}" if found.group(2) else "")


def main() -> None:
    version = sys.argv[1] if len(sys.argv) > 1 else "0.1.0"
    for_wheels = wheel_version(version)
    print(build_npm(version).relative_to(ROOT))
    for target in TARGETS:
        print(build_wheel(for_wheels, target).relative_to(ROOT))


if __name__ == "__main__":
    main()
