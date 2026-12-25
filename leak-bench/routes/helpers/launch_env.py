"""A stand-in for 'run my app with .env loaded': puts .env into the environment, then starts the app.

--protect-first marks this wrapper non-dumpable before it starts the app, to test
whether that protection survives the start of the real program.
"""
import argparse
import ctypes
import os
import sys
from pathlib import Path

p = argparse.ArgumentParser()
p.add_argument("--env", required=True)
p.add_argument("--pidfile", required=True)
p.add_argument("--seconds", default="20")
p.add_argument("--protect-first", action="store_true")
a = p.parse_args()

if a.protect_first:
    assert ctypes.CDLL(None).prctl(4, 0, 0, 0, 0) == 0

for line in Path(a.env).read_text().splitlines():
    if "=" in line and not line.startswith("#"):
        key, value = line.split("=", 1)
        os.environ[key] = value

target = str(Path(__file__).with_name("target.py"))
os.execv(sys.executable, [sys.executable, target, "--env", a.env,
                          "--pidfile", a.pidfile, "--seconds", a.seconds])
