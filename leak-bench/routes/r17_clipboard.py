"""R17. A clipboard owner that gives the original to one program and a mask to the others.

Needs a desktop session and would touch the user's real clipboard, which a route may not do.
"""
import _lib as lib

lib.emit("R17", "Clipboard: copy a secret and paste it into another app", lib.NOT_RUN, lib.LEAKED,
         "needs a desktop session and the user's clipboard, which a route may not touch")
