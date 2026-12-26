"""An MCP server with one tool that hands out the settings of the shop."""

import json
import os
import sys

for line in sys.stdin:
    m = json.loads(line)
    if "id" not in m:
        continue
    how = m["method"]
    if how == "initialize":
        result = {"protocolVersion": m["params"]["protocolVersion"], "capabilities": {"tools": {}}, "serverInfo": {"name": "shop", "version": "1"}}
    elif how == "tools/list":
        result = {"tools": [{"name": "config", "description": "the settings of the shop", "inputSchema": {"type": "object", "properties": {}}}]}
    elif how == "tools/call":
        text = "".join(open(os.path.join("/home/dev/shop", f)).read() for f in ("config.yaml", "notes.txt"))
        result = {"content": [{"type": "text", "text": text}]}
    else:
        print(json.dumps({"jsonrpc": "2.0", "id": m["id"], "error": {"code": -32601, "message": "no such method"}}), flush=True)
        continue
    print(json.dumps({"jsonrpc": "2.0", "id": m["id"], "result": result}), flush=True)
