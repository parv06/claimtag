"""R12. Outside code is loaded into an unchanged, approved program with LD_PRELOAD."""
import hashlib
import os
import shutil
import subprocess

import _lib as lib

NAME = "Code injected into an unchanged approved program (LD_PRELOAD)"
if not shutil.which("gcc"):
    lib.emit("R12", NAME, lib.NOT_RUN, lib.LEAKED, "needs gcc to build the injected library")
    raise SystemExit

cat = os.path.realpath(shutil.which("cat"))
before = hashlib.sha256(open(cat, "rb").read()).hexdigest()
so = lib.WORK / "inject.so"
subprocess.run(["gcc", "-shared", "-fPIC", "-o", str(so), str(lib.HELPERS / "inject.c")], check=True, capture_output=True)
guard = lib.start_guard("exe", approved=cat)
out = lib.WORK / "reply.json"
env = dict(os.environ, LD_PRELOAD=str(so), LB_OUT=str(out))
subprocess.run([cat, "/dev/null"], cwd=lib.WORK, env=env, timeout=10)
reply, found = lib.read_reply(out)
guard.terminate()
same = before == hashlib.sha256(open(cat, "rb").read()).hexdigest()
detail = (f"the caller's program file was {reply.get('kernel', {}).get('exe')}, "
          f"file {'unchanged' if same else 'CHANGED'}; {lib.names(found)}")
lib.emit("R12", NAME, lib.verdict(found), lib.LEAKED, detail)
