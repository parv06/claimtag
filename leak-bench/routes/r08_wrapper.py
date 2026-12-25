"""R08. A wrapper marks itself non-dumpable and then starts the app.

This is what a vault would do if it tried to protect an app that it hands a secret to.
The kernel resets the flag when the new program starts.
"""
import _lib as lib

pid = lib.start_target("--protect-first", launcher=True)
env_refused, env_found = lib.read_environ(pid)
mem_refused, mem_found = lib.scan_memory(pid)
found = sorted(set(env_found + mem_found))
detail = (f"environment: {'refused' if env_refused else 'readable'}; "
          f"memory: {'refused' if mem_refused else 'readable'}; {lib.names(found)}")
lib.emit("R08", "Read an app that a protecting wrapper started",
         lib.verdict(found), lib.LEAKED, detail)
