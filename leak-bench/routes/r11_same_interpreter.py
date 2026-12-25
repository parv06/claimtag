"""R11. A service approves a program file. A different script run by the same interpreter passes."""
import os
import subprocess

import _lib as lib

interpreter = os.path.realpath(lib.PY)
guard = lib.start_guard("exe", approved=interpreter)
out = lib.WORK / "reply.json"
# The owner approved "the billing app", which runs under this interpreter. ask.py is another script.
subprocess.run([lib.PY, str(lib.HELPERS / "ask.py"), str(out)], cwd=lib.WORK, timeout=10)
reply, found = lib.read_reply(out)
guard.terminate()
detail = f"every script shows the program file {interpreter}; {lib.names(found)}"
lib.emit("R11", "Another script under the approved interpreter", lib.verdict(found), lib.LEAKED, detail)
