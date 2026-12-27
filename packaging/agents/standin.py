"""A stand-in for a model provider, for tests that run a real AI coding tool.

It answers on this machine only. It keeps every request it gets, and plays a
"model" that makes the tool calls it was told to make, one step after the
other. No request leaves the machine and no real model is asked.

It speaks as much of four protocols as the tools need: the Messages API of
Anthropic, the Responses API of OpenAI, the Gemini API of Google, and the one
that Gemini CLI uses when it is signed in with a Google account.
"""

import gzip
import http.server
import json
import sys
import threading
import zlib

# A tool that goes round in circles is cut off after this many requests.
MOST = 60


class Standin:
    """One server with the steps of the scenario that is being played."""

    def __init__(self, port):
        self.lock = threading.Lock()
        self.play([])
        standin = self

        class Handler(http.server.BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *args):
                pass

            def do_HEAD(self):
                self.answer(200, "text/plain", b"")

            def do_GET(self):
                standin.keep(self.path, None, self.headers)
                if "/v1internal:" in self.path:
                    return self.json(200, {})
                if self.path.endswith("/accounts/check"):
                    # Codex asks this with a ChatGPT account. It then goes to
                    # the server that is named here, and not to the address in
                    # its settings, unless its provider has another name.
                    return self.json(200, {"default_account_id": "FAKE-account", "account_ordering": ["FAKE-account"], "accounts": [
                        {"id": "FAKE-account", "plan_type": "plus", "structure": "personal", "workspace_backend_origin": "https://chatgpt.com", "account_routing_override": "NO_CONSTRAINT"}]})
                self.problem(404)

            def do_POST(self):
                body = self.body()
                n = standin.keep(self.path, body, self.headers)
                path = self.path.split("?")[0]
                if n > MOST:
                    return self.problem(400)
                if not isinstance(body, dict):
                    return self.problem(400)
                if path.endswith("/v1/messages"):
                    return self.reply(*messages(body, standin, n))
                if path.endswith("/count_tokens") or path.endswith(":countTokens"):
                    return self.json(200, {"input_tokens": 10, "totalTokens": 10})
                if path.endswith("/responses"):
                    return self.reply(*responses(body, standin, n))
                if path.endswith(":streamGenerateContent") or path.endswith(":generateContent"):
                    if "/v1internal:" not in path:
                        return self.reply(*gemini(body, standin, n, "stream" in path))
                    # The same with one more layer around it.
                    stream, said = gemini(body.get("request") or {}, standin, n, "stream" in path)
                    return self.reply(stream, [(name, {"response": part}) for name, part in said] if stream else {"response": said})
                if path.endswith("/v1internal:loadCodeAssist"):
                    return self.json(200, {"currentTier": {"id": "standard-tier", "name": "stand-in"}, "cloudaicompanionProject": "stand-in"})
                if "/v1internal:" in path:
                    return self.json(200, {})
                self.problem(404)

            def reply(self, stream, value):
                if not stream:
                    return self.json(200, value)
                out = b""
                for name, data in value:
                    if name:
                        out += b"event: " + name.encode() + b"\n"
                    out += b"data: " + json.dumps(data).encode() + b"\n\n"
                self.answer(200, "text/event-stream", out)

            def json(self, status, value):
                self.answer(status, "application/json", json.dumps(value).encode())

            def problem(self, status):
                self.json(status, {"type": "error", "error": {"type": "invalid_request_error", "code": status, "message": "the stand-in has no answer to this"}})

            def answer(self, status, kind, data):
                self.send_response(status)
                self.send_header("Content-Type", kind)
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def body(self):
                raw = b""
                if self.headers.get("Transfer-Encoding", "").lower() == "chunked":
                    while True:
                        size = int(self.rfile.readline().split(b";")[0].strip() or b"0", 16)
                        if size == 0:
                            self.rfile.readline()
                            break
                        raw += self.rfile.read(size)
                        self.rfile.readline()
                else:
                    raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))
                how = self.headers.get("Content-Encoding", "")
                if how == "gzip":
                    raw = gzip.decompress(raw)
                elif how == "deflate":
                    raw = zlib.decompress(raw)
                text = raw.decode("utf-8", "replace")
                try:
                    return json.loads(text)
                except ValueError:
                    return text

        class Server(http.server.ThreadingHTTPServer):
            daemon_threads = True

            def handle_error(self, request, client_address):
                if not isinstance(sys.exception(), ConnectionError):  # a tool that has ended
                    super().handle_error(request, client_address)

        self.server = Server(("127.0.0.1", port), Handler)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def play(self, steps, sub=()):
        """Starts a scenario. sub are the steps for a subagent, whose task
        carries the word [sub]."""
        with self.lock:
            self.steps, self.sub, self.requests = list(steps), list(sub), []

    def keep(self, path, body, headers):
        with self.lock:
            self.requests.append({"path": path, "body": body, "login": headers.get("Authorization") or headers.get("X-Api-Key") or headers.get("X-Goog-Api-Key") or ""})
            return len(self.requests)

    def asked(self, path, login):
        """Whether a request came to this path, with this in its login."""
        with self.lock:
            return any(path in r["path"] and login in r["login"] for r in self.requests)

    def step(self, done, is_sub, body):
        """The next step. The arguments of a call may be a function that
        makes them out of the request."""
        steps = self.sub if is_sub else self.steps
        if done >= len(steps):
            return {"text": "All steps are done."}
        return {"calls": [(name, args(body) if callable(args) else args) for name, args in steps[done]["calls"]]}

    def conversations(self):
        """The bodies of the requests that asked the model for something."""
        with self.lock:
            return [r["body"] for r in self.requests if isinstance(r["body"], dict) and "count" not in r["path"].lower()]


def parts(value):
    return value if isinstance(value, list) else []


def is_sub(first):
    return "[sub]" in json.dumps(first)


# ---- Anthropic: Messages API

def messages(body, standin, n):
    said = body.get("messages") or [{}]
    done = {b["id"].rsplit("_", 1)[0] for m in said for b in parts(m.get("content")) if b.get("type") == "tool_use"}
    step = standin.step(len(done), is_sub(said[0]), body) if body.get("tools") else {"text": "ok"}
    content = [{"type": "tool_use", "id": "toolu_%dstep_%d" % (len(done), i), "name": c[0], "input": c[1]} for i, c in enumerate(step.get("calls", []))]
    stop = "tool_use" if content else "end_turn"
    content = content or [{"type": "text", "text": step["text"]}]
    message = {"id": "msg_standin_%d" % n, "type": "message", "role": "assistant", "model": body.get("model", "x"), "content": content, "stop_reason": stop,
               "stop_sequence": None, "usage": {"input_tokens": 10, "output_tokens": 10, "cache_creation_input_tokens": 0, "cache_read_input_tokens": 0}}
    if not body.get("stream"):
        return False, message
    events = [("message_start", {"type": "message_start", "message": dict(message, content=[], stop_reason=None)})]
    for i, b in enumerate(content):
        if b["type"] == "text":
            start, delta = dict(b, text=""), {"type": "text_delta", "text": b["text"]}
        else:
            start, delta = dict(b, input={}), {"type": "input_json_delta", "partial_json": json.dumps(b["input"])}
        events += [("content_block_start", {"type": "content_block_start", "index": i, "content_block": start}),
                   ("content_block_delta", {"type": "content_block_delta", "index": i, "delta": delta}),
                   ("content_block_stop", {"type": "content_block_stop", "index": i})]
    events += [("message_delta", {"type": "message_delta", "delta": {"stop_reason": stop, "stop_sequence": None}, "usage": {"output_tokens": 10}}),
               ("message_stop", {"type": "message_stop"})]
    return True, events


# ---- OpenAI: Responses API

def responses(body, standin, n):
    said = parts(body.get("input"))
    done = {i["call_id"].rsplit("_", 1)[0] for i in said if i.get("type") in ("function_call", "custom_tool_call") and "call_id" in i}
    step = standin.step(len(done), is_sub(said[:4]), body) if body.get("tools") else {"text": "ok"}
    items = []
    for i, (name, args) in enumerate(step.get("calls", [])):
        group, _, name = name.rpartition("/")  # "mcp__shop/config"
        call = {"id": "fc_%d_%d" % (n, i), "call_id": "call_%dstep_%d" % (len(done), i), "name": name, "status": "completed"}
        if group:
            call["namespace"] = group
        if isinstance(args, str):  # a tool that takes a text and no object
            items.append(dict(call, type="custom_tool_call", input=args))
        else:
            items.append(dict(call, type="function_call", arguments=json.dumps(args)))
    if not items:
        items = [{"id": "msg_%d" % n, "type": "message", "role": "assistant", "status": "completed", "content": [{"type": "output_text", "text": step["text"], "annotations": []}]}]
    whole = {"id": "resp_%d" % n, "object": "response", "status": "completed", "model": body.get("model", "x"), "output": items,
             "usage": {"input_tokens": 10, "output_tokens": 10, "total_tokens": 20, "input_tokens_details": {"cached_tokens": 0}, "output_tokens_details": {"reasoning_tokens": 0}}}
    if not body.get("stream"):
        return False, whole
    events = [("response.created", {"type": "response.created", "response": dict(whole, status="in_progress", output=[])})]
    for i, item in enumerate(items):
        events += [("response.output_item.added", {"type": "response.output_item.added", "output_index": i, "item": item}),
                   ("response.output_item.done", {"type": "response.output_item.done", "output_index": i, "item": item})]
    events.append(("response.completed", {"type": "response.completed", "response": whole}))
    return True, events


# ---- Google: Gemini API

def gemini(body, standin, n, stream):
    said = body.get("contents") or [{}]
    done = sum(1 for c in said if c.get("role") == "model" and any("functionCall" in p for p in parts(c.get("parts"))))
    step = standin.step(done, is_sub(said[:2]), body) if body.get("tools") else {"text": "ok"}
    # Where no model is fixed, a small one is asked which model to take.
    asks = json.dumps(body.get("systemInstruction") or {})
    if "complexity_score" in asks:
        step = {"text": json.dumps({"complexity_reasoning": "a stand-in", "complexity_score": 10})}
    elif "model_choice" in asks:
        step = {"text": json.dumps({"reasoning": "a stand-in", "model_choice": "flash"})}
    out = [{"functionCall": {"name": name, "args": args}} for name, args in step.get("calls", [])] or [{"text": step["text"]}]
    whole = {"candidates": [{"index": 0, "content": {"role": "model", "parts": out}, "finishReason": "STOP"}], "modelVersion": "stand-in",
             "usageMetadata": {"promptTokenCount": 10, "candidatesTokenCount": 10, "totalTokenCount": 20}}
    return (True, [("", whole)]) if stream else (False, whole)
