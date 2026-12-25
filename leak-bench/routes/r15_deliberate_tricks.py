"""R15. A known secret disguised on purpose, sent through the tool's output filter.

These are reported as they are. A tool is not expected to catch them all.
"""
import sys

import _lib as lib

sys.path.insert(0, str(lib.HELPERS))
import disguises

disguises.run("R15", "trick", lib)
