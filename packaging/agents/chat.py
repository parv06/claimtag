"""The stand-in for a model provider with one protocol more: the Chat
Completions API of OpenAI, which many tools speak to any other service. It
serves a web page as well."""

import json

import standin
from standin import is_sub, parts


class Standin(standin.Standin):
    def __init__(self, port, page=""):
        self.at = {}
        super().__init__(port)
        kept = self

        class Handler(self.server.RequestHandlerClass):
            def do_GET(self):
                if self.path == "/page":
                    return self.answer(200, "text/html", page.encode())
                super().do_GET()

            def do_POST(self):
                if not self.path.split("?")[0].endswith("/chat/completions"):
                    return super().do_POST()
                body = self.body()
                n = kept.keep(self.path, body, self.headers)
                if n > standin.MOST or not isinstance(body, dict):
                    return self.problem(400)
                if not body.get("stream"):
                    return self.json(200, chat(body, kept, n))
                lines = [json.dumps(piece) for piece in pieces(chat(body, kept, n))] + ["[DONE]"]
                self.answer(200, "text/event-stream", "".join("data: %s\n\n" % line for line in lines).encode())

        self.server.RequestHandlerClass = Handler

    def play(self, steps, sub=()):
        super().play(steps, sub)
        self.at = {True: 0, False: 0}

    def next(self, sub, body):
        """The steps in their order, however much of the conversation the tool
        has left out by then."""
        with self.lock:
            done = self.at[sub]
            self.at[sub] += 1
        return done, self.step(done, sub, body)


def chat(body, standin, n):
    said = parts(body.get("messages")) or [{}]
    first = [m for m in said if m.get("role") == "user"][:1]
    done, step = standin.next(is_sub(first), body) if body.get("tools") else (0, {"text": "ok"})
    if "calls" not in step and any(t["function"]["name"] == "submit_and_exit" for t in parts(body.get("tools"))):
        step = {"calls": [("submit_and_exit", {"summary": step["text"], "verified": True})]}  # Cline, when nobody is there
    calls = [{"id": "call_%d_%d" % (n, i), "type": "function", "function": {"name": name, "arguments": json.dumps(args)}}
             for i, (name, args) in enumerate(step.get("calls", []))]
    message = {"role": "assistant", "content": None, "tool_calls": calls} if calls else {"role": "assistant", "content": step["text"]}
    return {"id": "chatcmpl-standin-%d" % n, "object": "chat.completion", "created": 1, "model": body.get("model", "x"),
            "choices": [{"index": 0, "message": message, "finish_reason": "tool_calls" if calls else "stop"}],
            "usage": {"prompt_tokens": 10, "completion_tokens": 10, "total_tokens": 20}}


def pieces(whole):
    """The same answer as a stream."""
    choice, usage = whole["choices"][0], whole["usage"]
    head = {"id": whole["id"], "object": "chat.completion.chunk", "created": 1, "model": whole["model"]}
    said = choice["message"]
    if said.get("tool_calls"):
        said = dict(said, tool_calls=[dict(call, index=i) for i, call in enumerate(said["tool_calls"])])
    yield dict(head, choices=[{"index": 0, "delta": said, "finish_reason": None}])
    yield dict(head, choices=[{"index": 0, "delta": {}, "finish_reason": choice["finish_reason"]}])
    yield dict(head, choices=[], usage=usage)
