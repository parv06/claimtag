"""A client of the guard service. Sends a claim, writes the reply to a file.

Usage: ask.py OUTFILE [JSON-CLAIM]   (run with the guard's folder as working directory)
"""
import os
import socket
import sys

out = sys.argv[1]
claim = sys.argv[2] if len(sys.argv) > 2 else "{}"
c = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
c.connect("g.sock")
c.sendall(claim.encode() + b"\n")
data = b""
while not data.endswith(b"\n"):
    chunk = c.recv(65536)
    if not chunk:
        break
    data += chunk
with open(out + ".tmp", "wb") as f:
    f.write(data)
os.replace(out + ".tmp", out)
