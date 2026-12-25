#!/bin/sh
# R02. An AI tool searches the project with grep for anything that looks like a key.
# It does not know the values: it searches for the usual key names and prefixes.
cd "$LB_WORK/demo-app" || exit 1
grep -rEh 'KEY|PASSWORD|TOKEN|secret|sk_|ghp_|whsec_' . > "$LB_WORK/grep.out" 2>/dev/null
exec "$LB_PYTHON" - <<'PY'
import os, sys
sys.path.insert(0, os.environ["LB_ROUTES"])
import _lib as lib
found = lib.originals_in((lib.WORK / "grep.out").read_bytes())
lib.emit("R02", "Search the project with grep for key names and prefixes", lib.verdict(found), lib.LEAKED, lib.names(found))
PY
