"""R14. A known secret in the encodings that ordinary tools produce, sent through the tool's output filter."""
import sys

import _lib as lib

sys.path.insert(0, str(lib.HELPERS))
import disguises

disguises.run("R14", "ordinary", lib)
