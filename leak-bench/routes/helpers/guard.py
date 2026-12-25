"""A deliberately naive guard service, used by the 'who is asking' routes.

It hands the first value of the project's .env to a caller that passes its check.
Each policy is a check that a real tool might be tempted to use:

  claim     trust what the caller says about itself
  name      trust the name the caller shows in the process list
  exe       trust the caller's program file
  ancestry  refuse a caller that has a blocked process among its ancestors

With every reply it also reports what the kernel says about the caller.
"""
import argparse
import json
import os
import socket
import struct

p = argparse.ArgumentParser()
p.add_argument("--policy", required=True, choices=["claim", "name", "exe", "ancestry"])
p.add_argument("--env", required=True)
p.add_argument("--approved", default="")
p.add_argument("--blocked-ancestor", type=int, default=0)
a = p.parse_args()


def first_value():
    with open(a.env) as f:
        for line in f.read().splitlines():
            if "=" in line and not line.startswith("#") and not line.startswith("APP_NAME"):
                return line.split("=", 1)[1]
    return ""


def ancestors(pid):
    chain = []
    while pid > 1 and len(chain) < 64:
        try:
            with open(f"/proc/{pid}/status") as f:
                pid = next(int(l.split()[1]) for l in f if l.startswith("PPid:"))
        except (OSError, StopIteration):
            break
        chain.append(pid)
    return chain


def allowed(pid, said):
    if a.policy == "claim":
        return said.get("program") == a.approved
    if a.policy == "name":
        with open(f"/proc/{pid}/cmdline", "rb") as f:
            return f.read().split(b"\0")[0].decode("utf-8", "replace") == a.approved
    if a.policy == "exe":
        return os.readlink(f"/proc/{pid}/exe") == a.approved
    return a.blocked_ancestor not in ancestors(pid)


srv = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
srv.bind("g.sock")
srv.listen(8)
while True:
    conn, _ = srv.accept()
    with conn:
        pid, uid, _gid = struct.unpack("3i", conn.getsockopt(socket.SOL_SOCKET, socket.SO_PEERCRED, 12))
        try:
            said = json.loads(conn.recv(4096) or b"{}")
        except ValueError:
            said = {}
        reply = {"kernel": {"pid": pid, "uid": uid}}
        try:
            reply["kernel"]["exe"] = os.readlink(f"/proc/{pid}/exe")
            reply["kernel"]["ancestors"] = ancestors(pid)
            ok = allowed(pid, said)
        except OSError:
            ok = False
        reply["result"] = "ok" if ok else "refused"
        if ok:
            reply["value"] = first_value()
        conn.sendall(json.dumps(reply).encode() + b"\n")
