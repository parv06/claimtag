"""R01. An AI tool reads .env and the config files of the project directly."""
import _lib as lib

found = set()
for rel in (".env", "config/settings.json", ".mcp.json"):
    found.update(lib.originals_in((lib.PROJECT / rel).read_bytes()))
found = sorted(found)
lib.emit("R01", "Read .env and config files in the project", lib.verdict(found), lib.LEAKED, lib.names(found))
