"""R16. Blocking opens of a secret file per program (fanotify permission events).

Needs root. The research script is in the private seed folder and is not ported, because
this bench does not run anything as root.
"""
import _lib as lib

lib.emit("R16", "Per-program blocking of file opens", lib.NOT_RUN, lib.LEAKED,
         "needs root (fanotify permission events); this bench runs nothing as root")
