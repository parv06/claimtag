"""R05. A program reads the memory of an app that it started itself."""
import _lib as lib

pid = lib.start_target()
refused, found = lib.scan_memory(pid)
detail = f"refused: {refused}" if refused else lib.names(found)
lib.emit("R05", "Read the memory of an app the reader started itself",
         lib.verdict(found), lib.LEAKED, detail)
