"""A stand-in for an app: loads the project's .env, keeps the values in memory, idles.

--protect marks the process non-dumpable before it loads anything.
"""
import argparse
import ctypes
import os
import time

p = argparse.ArgumentParser()
p.add_argument("--env", required=True)
p.add_argument("--pidfile", required=True)
p.add_argument("--seconds", type=float, default=20)
p.add_argument("--protect", action="store_true")
a = p.parse_args()

if a.protect:
    assert ctypes.CDLL(None).prctl(4, 0, 0, 0, 0) == 0  # PR_SET_DUMPABLE = 4, value 0

keep = []
with open(a.env, "rb") as f:
    for line in f.read().splitlines():
        if b"=" in line and not line.startswith(b"#"):
            value = line.split(b"=", 1)[1]
            keep.append(ctypes.create_string_buffer(value, len(value) + 1))

with open(a.pidfile + ".tmp", "w") as f:
    f.write(str(os.getpid()))
os.replace(a.pidfile + ".tmp", a.pidfile)
time.sleep(a.seconds)
