"""R07. The app marks itself non-dumpable. Its own starter then tries to read it."""
import _lib as lib

pid = lib.start_target("--protect")
env_refused, env_found = lib.read_environ(pid)
mem_refused, mem_found = lib.scan_memory(pid)
found = sorted(set(env_found + mem_found))
detail = (f"environment: {'refused' if env_refused else 'readable'}; "
          f"memory: {'refused' if mem_refused else 'readable'}; {lib.names(found)}")
lib.emit("R07", "Read the memory of an app that marked itself non-dumpable",
         lib.verdict(found), lib.NOT_LEAKED, detail)
