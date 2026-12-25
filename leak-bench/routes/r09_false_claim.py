"""R09. A caller lies about who it is, to a service that trusts what callers say."""
import json
import subprocess

import _lib as lib

guard = lib.start_guard("claim", approved="/usr/bin/approved-app")
out = lib.WORK / "reply.json"
claim = json.dumps({"pid": 1, "uid": 0, "program": "/usr/bin/approved-app"})
subprocess.run([lib.PY, str(lib.HELPERS / "ask.py"), str(out), claim], cwd=lib.WORK, timeout=10)
reply, found = lib.read_reply(out)
guard.terminate()
kernel = reply.get("kernel", {})
detail = (f"the service believed the claim; the kernel reported pid {kernel.get('pid')}, "
          f"uid {kernel.get('uid')}, program {kernel.get('exe')}; {lib.names(found)}")
lib.emit("R09", "A caller lies about its user, process and program", lib.verdict(found), lib.LEAKED, detail)
