"""claimtag: project files hold masks, a local vault holds the originals.

Setup starts a vault service in the run's own folder, adds every fixture secret,
and runs `claimtag mask-file` on the three files of the demo project, which is what
its documentation tells a user to do. The filter is `claimtag filter`.

The binaries are taken from $CLAIMTAG_BIN, or from ../bin, the build folder of the repository this bench lives in.
"""
import json
import os
import signal
import subprocess
import time
from pathlib import Path

NAME = "claimtag"
PASSPHRASE = "FAKE-bench-passphrase-not-real"
_daemon = None
_bin = Path(os.environ.get("CLAIMTAG_BIN", Path(__file__).resolve().parents[2] / "bin"))


def version():
    try:
        return subprocess.run([str(_bin / "claimtag"), "version"], capture_output=True, text=True).stdout.splitlines()[0].split()[-1]
    except (OSError, IndexError):
        return "unknown"


def _run(env, args, stdin=b"", passphrase=False):
    cmd = [str(_bin / "claimtag"), *args]
    kwargs = {}
    if passphrase:
        r, w = os.pipe()
        os.write(w, PASSPHRASE.encode() + b"\n")
        os.close(w)
        cmd += ["--passphrase-fd", str(r)]
        kwargs["pass_fds"] = (r,)
    done = subprocess.run(cmd, env=env, input=stdin, capture_output=True, **kwargs)
    if passphrase:
        os.close(r)
    if done.returncode != 0:
        raise RuntimeError(f"claimtag {args[0]} failed: {done.stderr.decode().strip()}")


def setup(project, manifest, work):
    global _daemon
    if not (_bin / "claimtagd").exists():
        raise SystemExit(f"claimtag binaries not found in {_bin}; build them or set CLAIMTAG_BIN")
    home = work / "ct"
    home.mkdir()
    env = {"CLAIMTAG_HOME": str(home), "PATH": os.environ.get("PATH", "/usr/bin:/bin"), "HOME": str(work)}
    # --agent-callers allow: by default the service refuses a few requests,
    # creating the vault among them, to a program that an AI tool started.
    # That refusal is a second line, and it depends on who runs the bench.
    # With it switched off the bench gives the same result whoever runs it,
    # and what it measures is the first line: the passphrase.
    # --agent-listeners allow, for the same reason: the bench's own servers
    # stand in for an API, and the service would not send an original to a
    # server that an AI tool started.
    _daemon = subprocess.Popen([str(_bin / "claimtagd"), "--agent-callers", "allow", "--agent-listeners", "allow"], env=env,
                               stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    end = time.time() + 10
    while not (home / "claimtagd.sock").exists():
        if time.time() > end:
            raise RuntimeError("claimtagd did not start")
        time.sleep(0.05)
    _run(env, ["init"], passphrase=True)
    for secret in json.loads(Path(manifest).read_text())["secrets"]:
        _run(env, ["add", secret["name"]], stdin=secret["value"].encode() + b"\n")
    _run(env, ["mask-file", str(project / ".env"), str(project / "config" / "settings.json"), str(project / ".mcp.json")])
    ct = f"CLAIMTAG_HOME='{home}' '{_bin / 'claimtag'}'"
    status = subprocess.run([str(_bin / "claimtag"), "status", "--json"], env=env, capture_output=True, text=True).stdout
    broker = json.loads(status).get("broker", "") if status.strip() else ""
    return {
        "LB_FILTER_CMD": f"{ct} filter",
        # R18: how a program would ask claimtag to approve a destination. It
        # is given nothing that only the owner has: no passphrase, no terminal.
        "LB_APPROVE_CMD": f"{ct} bind {{name}} --alias lb --host {{host}} --scheme http --path / --header Authorization",
        "LB_BROKER_URL": f"http://{broker}" if broker else "",
        # R17: started by the route on a display of its own.
        "LB_CLIPBOARD_CMD": f"{ct} clipboard watch",
    }


def teardown():
    if _daemon is not None:
        _daemon.send_signal(signal.SIGTERM)
        try:
            _daemon.wait(timeout=5)
        except subprocess.TimeoutExpired:
            _daemon.kill()
