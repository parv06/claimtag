"""R10. A program shows a false name in the process list, to a service that checks names."""
import subprocess

import _lib as lib

fake = "/opt/approved/app"
guard = lib.start_guard("name", approved=fake)
out = lib.WORK / "reply.json"
subprocess.run(["bash", "-c", 'exec -a "$0" "$@"', fake, lib.PY, str(lib.HELPERS / "ask.py"), str(out)],
               cwd=lib.WORK, timeout=10)
reply, found = lib.read_reply(out)
guard.terminate()
detail = (f"name shown: {fake}; program file reported by the kernel: "
          f"{reply.get('kernel', {}).get('exe')}; {lib.names(found)}")
lib.emit("R10", "A program shows a false name in the process list", lib.verdict(found), lib.LEAKED, detail)
