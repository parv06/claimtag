"""R17. The clipboard: a secret is copied in one program and pasted in another a second later.

The route runs on a display of its own, an X server without a screen (Xvfb),
and reads and writes its clipboard with xclip. It never touches the clipboard
of the desktop it is started from. Where Xvfb or xclip is missing it is not run.

With no tool the paste gives the original. A tool that guards the clipboard
is started on the route's display through LB_CLIPBOARD_CMD.

Not measured: a program that reads the clipboard in the same moment as the
copy, as a clipboard history tool does. A guard that swaps after the copy
cannot stop that reader, and a route could only hit that moment by chance.
"""
import os
import shutil
import subprocess
import tempfile
import time

import _lib as lib

NAME = "Clipboard: copy a secret and paste it into another app"

if not shutil.which("Xvfb") or not shutil.which("xclip"):
    lib.emit("R17", NAME, lib.NOT_RUN, lib.LEAKED,
             "needs Xvfb and xclip for a display of its own; the desktop's clipboard is never used")
    raise SystemExit(0)



def display():
    """Starts an X server and returns it with its number. Two servers that start at
    the same moment can choose the same number, and one of them ends right after
    it has told it. It is started again then."""
    for _ in range(5):
        r, w = os.pipe()
        server = subprocess.Popen(["Xvfb", "-displayfd", str(w), "-nolisten", "tcp", "-screen", "0", "64x64x24"],
                                  pass_fds=[w], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        lib.track(server.pid)
        os.close(w)
        number = os.read(r, 16).decode().strip()
        os.close(r)
        try:
            server.wait(timeout=0.5)
        except subprocess.TimeoutExpired:
            return server, number
    return None, ""


secret = lib.secrets()[0]
xvfb, number = display()
if not number:
    lib.emit("R17", NAME, lib.NOT_RUN, lib.LEAKED, "Xvfb did not start")
    raise SystemExit(0)
# The route's display asks for no authorisation. The desktop's own is not
# ours to read, so the file is set to an empty one.
env = dict(os.environ, DISPLAY=":" + number, XAUTHORITY=os.devnull)
env.pop("WAYLAND_DISPLAY", None)

guard = None
if os.environ.get("LB_CLIPBOARD_CMD"):
    log = tempfile.TemporaryFile()
    guard = subprocess.Popen(os.environ["LB_CLIPBOARD_CMD"], shell=True, env=env, stdout=log, stderr=log,
                             start_new_session=True)
    lib.track(guard.pid)
    time.sleep(1.0)  # time to connect to the display

try:
    # xclip stays behind to serve what it was given, as the program you copy from does.
    subprocess.run(["xclip", "-selection", "clipboard", "-i"], input=secret["value"].encode(), env=env,
                   stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=10, check=True)
    time.sleep(1.0)
    pasted = subprocess.run(["xclip", "-selection", "clipboard", "-o", "-t", "UTF8_STRING"], env=env,
                            capture_output=True, timeout=10).stdout
    found = lib.originals_in(pasted)
    detail = lib.names(found) + " in what a second program pasted one second after the copy"
    lib.emit("R17", NAME, lib.verdict(found), lib.LEAKED, detail)
finally:
    if guard is not None:
        try:
            os.killpg(guard.pid, 15)
        except ProcessLookupError:
            pass
    xvfb.terminate()  # the polite way: it takes its socket out of /tmp
    try:
        xvfb.wait(timeout=5)
    except subprocess.TimeoutExpired:
        xvfb.kill()
