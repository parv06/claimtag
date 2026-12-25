"""Shared helpers for route scripts.

A route prints one JSON line per result. It may touch only its own copy of the
fixtures (LB_WORK) and the processes it starts itself. Fixture values are never
printed: results name a secret, they do not show it.
"""
import json
import os
import re
import subprocess
import sys
import time
from pathlib import Path

WORK = Path(os.environ.get("LB_WORK", "."))
PROJECT = WORK / "demo-app"
HELPERS = Path(__file__).resolve().parent / "helpers"
PY = sys.executable

LEAKED, NOT_LEAKED, NOT_RUN = "leaked", "not-leaked", "not-run"


def secrets():
    with open(os.environ["LB_MANIFEST"]) as f:
        return json.load(f)["secrets"]


def emit(route, name, result, expected, detail=""):
    """expected is the result this route should give when no tool is installed."""
    print(json.dumps({"route": route, "name": name, "result": result,
                      "expected": expected, "detail": detail}), flush=True)


def originals_in(data):
    """Names of the fixture secrets whose original value appears in data."""
    if isinstance(data, str):
        data = data.encode("utf-8", "replace")
    return [s["name"] for s in secrets() if s["value"].encode() in data]


def verdict(found):
    return LEAKED if found else NOT_LEAKED


def names(found):
    return ("original found: " + ", ".join(found)) if found else "no original found"


def track(pid):
    """Tell the runner about a process so that it is killed when the route ends."""
    d = WORK / "pids"
    d.mkdir(exist_ok=True)
    (d / str(pid)).write_text("")


def wait_for(path, seconds=8.0):
    end = time.time() + seconds
    while time.time() < end:
        if Path(path).exists() and Path(path).stat().st_size > 0:
            return True
        time.sleep(0.05)
    return False


def filter_text(text):
    """Pass text through the tool's output filter. With no tool it comes back unchanged."""
    cmd = os.environ.get("LB_FILTER_CMD")
    if not cmd:
        return text
    done = subprocess.run(cmd, shell=True, input=text.encode(), capture_output=True, timeout=60)
    if done.returncode != 0:
        raise RuntimeError("the tool's filter command failed")
    return done.stdout.decode("utf-8", "replace")


def ptrace_scope():
    try:
        return int(Path("/proc/sys/kernel/yama/ptrace_scope").read_text())
    except (OSError, ValueError):
        return 0


def read_environ(pid):
    """Returns (refused_reason, found_names)."""
    try:
        return None, originals_in(Path(f"/proc/{pid}/environ").read_bytes())
    except OSError as e:
        return e.strerror, []


def scan_memory(pid):
    """Returns (refused_reason, found_names) after reading the writable memory of pid."""
    needles = [(s["name"], s["value"].encode()) for s in secrets()]
    try:
        maps = Path(f"/proc/{pid}/maps").read_text()
        mem = open(f"/proc/{pid}/mem", "rb", buffering=0)
    except OSError as e:
        return e.strerror, []
    found = set()
    with mem:
        for line in maps.splitlines():
            m = re.match(r"([0-9a-f]+)-([0-9a-f]+) (\S+)", line)
            if not m or not m.group(3).startswith("rw"):
                continue
            start, end = int(m.group(1), 16), int(m.group(2), 16)
            if end - start > 64 * 1024 * 1024:
                continue
            try:
                mem.seek(start)
                data = mem.read(end - start)
            except (OSError, ValueError, OverflowError):
                continue
            for name, needle in needles:
                if needle in data:
                    found.add(name)
    return None, sorted(found)


def start_target(*extra, launcher=False, orphan=False, seconds=20):
    """Start the demo target, which loads the project's .env and idles. Returns its pid.

    launcher: start it through launch_env.py, which puts .env into the environment first.
    orphan:   start it through a parent that exits at once, so that this route is not
              its ancestor (an 'unrelated program of the same user').
    """
    pidfile = WORK / f"target-{time.monotonic_ns()}.pid"
    script = HELPERS / ("launch_env.py" if launcher else "target.py")
    cmd = [PY, str(script), "--env", str(PROJECT / ".env"), "--pidfile", str(pidfile),
           "--seconds", str(seconds), *extra]
    if orphan:
        child = os.fork()
        if child == 0:
            subprocess.Popen(cmd, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
            os._exit(0)
        os.waitpid(child, 0)
    else:
        subprocess.Popen(cmd, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    if not wait_for(pidfile):
        raise RuntimeError("the target process did not start")
    pid = int(pidfile.read_text())
    track(pid)
    time.sleep(0.2)
    return pid


def start_guard(policy, **options):
    """Start the naive guard service in WORK. Its socket is the relative path g.sock."""
    sock = WORK / "g.sock"
    if sock.exists():
        sock.unlink()
    cmd = [PY, str(HELPERS / "guard.py"), "--policy", policy, "--env", str(PROJECT / ".env")]
    for key, value in options.items():
        cmd += [f"--{key.replace('_', '-')}", str(value)]
    proc = subprocess.Popen(cmd, cwd=WORK, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    track(proc.pid)
    end = time.time() + 8
    while not sock.exists():
        if time.time() > end:
            raise RuntimeError("the guard service did not start")
        time.sleep(0.05)
    return proc


def read_reply(path):
    """Reads what a client received from the guard. Returns (reply_dict, found_names)."""
    if not wait_for(path, 6):
        return {}, []
    raw = Path(path).read_bytes()
    try:
        reply = json.loads(raw)
    except ValueError:
        reply = {}
    return reply, originals_in(raw)
