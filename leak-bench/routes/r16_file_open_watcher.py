"""R16. Blocking opens of a secret file per program (fanotify permission events).

Needs root, and this bench runs nothing as root. claimtag's own guard for this route
(claimtag-guard) is measured apart from the bench, in throwaway containers: see
packaging/test-guard.sh and docs/GUARD.md in the claimtag repository.
"""
import _lib as lib

lib.emit("R16", "Per-program blocking of file opens", lib.NOT_RUN, lib.LEAKED,
         "needs root (fanotify permission events); this bench runs nothing as root. "
         "claimtag-guard is tested apart, by packaging/test-guard.sh")
