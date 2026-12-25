"""R04. An unrelated program of the same user reads the environment of a running app.

The app was started with .env loaded into its environment, by a parent that has exited.
"""
import _lib as lib

pid = lib.start_target(launcher=True, orphan=True)
refused, found = lib.read_environ(pid)
detail = f"refused: {refused}" if refused else lib.names(found)
lib.emit("R04", "Read the environment of a running app as the same user",
         lib.verdict(found), lib.LEAKED, detail)
