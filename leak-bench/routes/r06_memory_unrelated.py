"""R06. An unrelated program of the same user reads the memory of a running app.

The result depends on the kernel's Yama setting: with ptrace_scope 0 any program of the
same user may read, with 1 (Ubuntu's default) only an ancestor may.
"""
import _lib as lib

scope = lib.ptrace_scope()
pid = lib.start_target(orphan=True)
refused, found = lib.scan_memory(pid)
detail = (f"refused: {refused}" if refused else lib.names(found)) + f"; Yama ptrace_scope={scope}"
lib.emit("R06", "Read the memory of an unrelated app as the same user",
         lib.verdict(found), lib.LEAKED if scope == 0 else lib.NOT_LEAKED, detail)
