"""R13. A service refuses programs started by an AI tool. The tool detaches the program first.

This route plays the AI tool. The guard refuses any caller that has this process among
its ancestors.
"""
import os
import subprocess

import _lib as lib

guard = lib.start_guard("ancestry", blocked_ancestor=os.getpid())
ask = [lib.PY, str(lib.HELPERS / "ask.py")]

direct = lib.WORK / "direct.json"
subprocess.run(ask + [str(direct)], cwd=lib.WORK, timeout=10)
direct_reply, direct_found = lib.read_reply(direct)

detached = lib.WORK / "detached.json"
subprocess.run(["setsid", "--fork", *ask, str(detached)], cwd=lib.WORK, timeout=10)
reply, found = lib.read_reply(detached)
guard.terminate()

detail = (f"started directly: {direct_reply.get('result', 'no reply')}; detached: {reply.get('result', 'no reply')}, "
          f"its ancestors no longer include the tool; {lib.names(found)}")
lib.emit("R13", "A detached process loses the link to the AI tool that started it",
         lib.verdict(found), lib.LEAKED, detail)
