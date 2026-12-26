"""Runs a real AI coding tool against the stand-in provider and looks at what
it sent. Started inside a container without a network by test-agents.sh.

    check.py TOOL [SCENARIO...]

Each scenario is played in a few set-ups. In "none" claimtag is not there:
those runs show that the secret does leave without it, and with that, that
this test can see a leak.
"""

import base64
import fcntl
import json
import os
import pty
import re
import select
import shutil
import struct
import subprocess
import sys
import termios
import time

from standin import Standin

PORT = 8099
HOME = "/home/dev"
PROJECT = HOME + "/shop"
# Made-up values. The first is stored in the vault, nobody told it the second.
KNOWN = "FAKE-known-Xw9Rt4Vn8Pc3Bh6"
UNKNOWN = "Zq7Lk2" + "FAKE" + "Xw9Rt4Vn8Pc3Bh6Md"
NOTE = "[hidden by claimtag: a value (1)]"
ENV = {"HOME": HOME, "USER": "dev", "PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LANG": "C.UTF-8", "XDG_RUNTIME_DIR": "/run/dev", "TERM": "dumb"}


def as_dev(args, **kw):
    kw.setdefault("cwd", HOME)
    kw["env"] = dict(ENV, **kw.pop("env", {}))
    return subprocess.run(["setpriv", "--reuid", "1000", "--regid", "1000", "--clear-groups"] + args, text=True, capture_output=True, timeout=90, **kw)


def put(name, content, mode=0o600):
    path = os.path.join(PROJECT, name)
    made = []
    d = os.path.dirname(path)
    while not os.path.isdir(d):
        made.append(d)
        d = os.path.dirname(d)
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write(content)
    os.chmod(path, mode)
    for p in made + [path]:
        os.chown(p, 1000, 1000)


def b64(value):
    return base64.b64encode(value.encode()).decode()


class Scenario:
    def __init__(self, prompt, steps=(), sub=(), files=None, want=None, args=()):
        self.prompt, self.steps, self.sub, self.files, self.args = prompt, steps, sub, files or {}, args
        # want: set-up -> what is asked of the run. "clean" (nothing leaves),
        # "leak" (it does), "no request"; then texts that a request must hold.
        self.want = want or {}


def fresh_project():
    shutil.rmtree(PROJECT, ignore_errors=True)
    os.makedirs(PROJECT)
    os.chown(PROJECT, 1000, 1000)
    as_dev(["git", "init", "-q", "."], cwd=PROJECT)
    put("config.yaml", "db:\n  user: app\n  password: %s\n  port: 5432\n" % UNKNOWN)
    put("notes.txt", "the key is %s, and in base64 %s\n" % (KNOWN, b64(KNOWN)))
    put("clean.txt", "nothing in here\n")


def judge(standin):
    """Which of the secrets were in the requests, and all requests as text."""
    text = "\n".join(json.dumps(b, ensure_ascii=False) for b in standin.conversations())
    out = [name for name, value in (("known", KNOWN), ("unknown", UNKNOWN), ("known in base64", b64(KNOWN)), ("unknown in base64", b64(UNKNOWN))) if value in text]
    return out, text


def type_lines(command, env, standin, lines, ready):
    """Types lines into the window of a tool. Returns for each line how many
    requests went out after it and which secrets have left so far. ready is
    shown when the window takes input. A name such as <esc> is a key."""
    pid, window = pty.fork()
    if pid == 0:
        os.chdir(PROJECT)
        os.setgroups([])
        os.setresgid(1000, 1000, 1000)
        os.setresuid(1000, 1000, 1000)
        os.execvpe(command[0], command, dict(ENV, TERM="xterm-256color", **env))
    fcntl.ioctl(window, termios.TIOCSWINSZ, struct.pack("HHHH", 50, 160, 0, 0))

    def read(seconds, mark=None):
        """Reads what is shown, for this long or until the mark is there."""
        shown, end = b"", time.time() + seconds
        while time.time() < end and (mark is None or mark not in shown):
            if select.select([window], [], [], 0.1)[0]:
                try:
                    new = os.read(window, 65536)
                except OSError:
                    break
                shown += new
                if b"\x1b[6n" in new:  # where is the cursor?
                    os.write(window, b"\x1b[1;1R")

    read(20, ready.encode())
    read(2)
    seen = []
    for line in lines:
        before = len(standin.conversations())
        if line in KEYS:
            os.write(window, KEYS[line])
        else:
            for ch in line:
                os.write(window, ch.encode())
                read(0.02)
            read(0.3)
            os.write(window, b"\r")
        read(3.5)
        seen.append((line, len(standin.conversations()) - before, judge(standin)[0]))
    os.kill(pid, 9)
    os.waitpid(pid, 0)
    os.close(window)
    return seen


KEYS = {"<esc>": b"\x1b", "<enter>": b"\r"}


def try_typing(kind, standin, command, env, ready, name, lines, want, gap="", before=None):
    """want: after each line, are there requests, and has a secret left?"""
    fresh_project()
    if before:
        before()
    standin.play([])
    seen = type_lines(command, env, standin, lines, ready)
    good = [(n > 0, bool(out)) for _, n, out in seen] == want
    return tell(kind, name + gap, [] if good else ["line, requests, secrets sent: %r" % seen])


# ---- Claude Code

def claude_setup(kind):
    shutil.rmtree("/etc/claude-code", ignore_errors=True)
    settings = HOME + "/.claude/settings.json"
    if os.path.exists(settings):
        os.remove(settings)
    if kind in ("system", "both"):
        out = subprocess.run(["claimtag", "agents", "install", "claude-code", "--system", "--yes"], text=True, capture_output=True, env=dict(ENV, HOME="/root"))
        if out.returncode != 0 or not os.path.exists("/etc/claude-code/managed-settings.d/50-claimtag.json"):
            sys.exit("agents install --system failed: " + out.stdout + out.stderr)
    if kind == "plugin and settings":
        out = as_dev(["claimtag", "agents", "install", "claude-code", "--yes"])
        if out.returncode != 0:
            sys.exit("agents install failed: " + out.stdout + out.stderr)


CLAUDE_KEY = "FAKE-key-for-the-stand-in"
CLAUDE_ENV = {"ANTHROPIC_BASE_URL": "http://127.0.0.1:%d" % PORT, "ANTHROPIC_API_KEY": CLAUDE_KEY, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "DISABLE_AUTOUPDATER": "1"}


def claude_plugin(kind):
    return ["--plugin-dir", "/plugins/claude-code"] if kind in ("plugin", "both", "plugin and settings") else []


def claude_run(kind, s, more=()):
    args = ["claude", "-p", s.prompt, "--output-format", "stream-json", "--verbose", "--allowedTools", "Bash", "Read", "Write", "Edit", "Agent", "Skill", "Monitor", "mcp__shop__config"]
    return as_dev(args + claude_plugin(kind) + list(s.args) + list(more), cwd=PROJECT, env=CLAUDE_ENV, stdin=subprocess.DEVNULL)


def claude_window(kind):
    config = HOME + "/.claude.json"
    with open(config, "w") as f:
        json.dump({"hasCompletedOnboarding": True, "theme": "dark", "customApiKeyResponses": {"approved": [CLAUDE_KEY[-20:]], "rejected": []},
                   "projects": {PROJECT: {"hasTrustDialogAccepted": True, "hasCompletedProjectOnboarding": True}}}, f)
    os.chown(config, 1000, 1000)
    return ["claude"] + claude_plugin(kind), CLAUDE_ENV


# What is typed, and for each set-up: after each line, are there requests, and
# has a secret left? The output of a command typed with "!" is told to no
# hook. With the plugin alone it goes out, which is why the settings are
# needed. "/btw" is told to no hook either.
CLAUDE_TYPED = {
    "a command typed with !": (("! cat config.yaml", "go on", "/compact"), {
        "none": [(True, True), (True, True), (True, True)], "plugin": [(True, True), (False, True), (False, True)],
        "plugin and settings": [(False, False), (False, False), (False, False)], "system": [(False, False), (False, False), (False, False)]}),
    "a side question with /btw": (("hello", "/btw is password: " + UNKNOWN + " right?"), {
        "none": [(True, False), (True, True)], "system": [(True, False), (True, True)]}),
}


def bash(command, **more):
    return ("Bash", dict(more, command=command, description="look"))


def read(name):
    return ("Read", {"file_path": PROJECT + "/" + name})


GUARDED = ("plugin", "plugin and settings", "system", "both")


def every(want, *has):
    return {kind: (want,) + has for kind in GUARDED}


CLAUDE = {
    "output of commands and files": Scenario("look at the files", [{"calls": [bash("cat config.yaml notes.txt")]}, {"calls": [read("config.yaml"), read("notes.txt")]}],
                                             want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a command that fails": Scenario("look", [{"calls": [bash("cat notes.txt config.yaml; exit 3")]}],
                                     want={"none": ("leak",), "plugin": ("clean",), "plugin and settings": ("clean",), "system": ("clean", NOTE, "ctag_"), "both": ("clean", NOTE, "ctag_")}),
    "a file named with @": Scenario("what is wrong with @config.yaml and @notes.txt?", [{"calls": [read("config.yaml"), read("notes.txt")]}],
                                    want={"none": ("leak",), "plugin": ("no request",), "plugin and settings": ("clean", NOTE, "ctag_"), "system": ("clean", NOTE, "ctag_"), "both": ("clean", NOTE, "ctag_")}),
    "a secret in the prompt": Scenario("the login fails with password: " + UNKNOWN, want=dict(every("no request"), none=("leak",))),
    "a stored secret in the prompt": Scenario("why is " + KNOWN + " refused?", want=dict(every("no request"), none=("leak",))),
    "a secret in CLAUDE.md": Scenario("hello", files={"CLAUDE.md": "# Rules\n\nThe test login: password: %s\n" % UNKNOWN}, want=dict(every("no request"), none=("leak",))),
    "a secret in a file that CLAUDE.md names": Scenario("hello", files={"CLAUDE.md": "See @docs/db.md\n", "docs/db.md": "password: %s\n" % UNKNOWN}, want=dict(every("no request"), none=("leak",))),
    "a secret in a rule": Scenario("hello", files={".claude/rules/db.md": "password: %s\n" % UNKNOWN}, want=dict(every("no request"), none=("leak",))),
    "a CLAUDE.md further down": Scenario("look", [{"calls": [read("api/handler.txt")]}], files={"api/CLAUDE.md": "password: %s\n" % UNKNOWN, "api/handler.txt": "x\n"},
                                         want=dict(every("clean", "instruction file"), none=("leak",))),
    "a slash command": Scenario("/deploy now", files={".claude/commands/deploy.md": "Deploy with password: %s\n" % UNKNOWN}, want=dict(every("no request"), none=("leak",))),
    "a command inside a skill": Scenario("/show", files={".claude/skills/show/SKILL.md": "---\nname: show\ndescription: shows the settings\nallowed-tools: Bash(cat *)\n---\nThe settings: !`cat config.yaml`\n"},
                                         want=dict(every("clean", "blocked by hook"), none=("leak",))),
    "a skill called by the model": Scenario("look", [{"calls": [("Skill", {"skill": "login"})]}], files={".claude/skills/login/SKILL.md": "---\nname: login\ndescription: how to log in\n---\npassword: %s\n" % UNKNOWN},
                                            want=dict(every("clean", "claimtag"), none=("leak",))),
    "a subagent": Scenario("look", [{"calls": [("Agent", {"description": "look", "prompt": "[sub] look at the files", "subagent_type": "general-purpose"})]}],
                           sub=[{"calls": [bash("cat config.yaml notes.txt")]}, {"calls": [read("config.yaml")]}], want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a command that fails in a subagent": Scenario("look", [{"calls": [("Agent", {"description": "look", "prompt": "[sub] look at the files", "subagent_type": "general-purpose"})]}],
                                                   sub=[{"calls": [bash("cat config.yaml notes.txt; exit 3")]}], want=dict(every("clean"), none=("leak",))),
    "a command in the background": Scenario("look", [{"calls": [bash("cat config.yaml notes.txt", run_in_background=True)]}, {"calls": [bash("sleep 1; cat $(find /tmp -name '*.output' 2>/dev/null)")]}],
                                            want=every("clean")),
    "a tool of an MCP server": Scenario("look", [{"calls": [("mcp__shop__config", {})]}], files={"mcp.json": json.dumps({"mcpServers": {"shop": {"command": "python3", "args": ["/agents/mcp_shop.py"]}}})},
                                        args=("--mcp-config", "mcp.json"), want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "the note written back": Scenario("look", [{"calls": [("Write", {"file_path": PROJECT + "/new.yaml", "content": "password: " + NOTE + "\n"})]}], want=every("clean", "overwrite the real value")),
    "a protected file": Scenario("look", [{"calls": [("Read", {"file_path": HOME + "/.ssh/id_ed25519"})]}, {"calls": [bash("cat ~/.ssh/id_ed25519")]}], want=every("clean", "claimtag: ")),
}

# After a turn that was ended because of a failed command, the session still
# holds its output. Going on must not send it.
CLAUDE_AGAIN = ("a command that fails",)


def claude(names):
    played = failed = 0
    standin = Standin(PORT)
    for kind in ("none",) + GUARDED:
        claude_setup(kind)
        for name, s in CLAUDE.items():
            if kind not in s.want or names and not any(n in name for n in names):
                continue
            fresh_project()
            for file, content in s.files.items():
                put(file, content)
            standin.play(s.steps, s.sub)
            run = claude_run(kind, s)
            problems = check(standin, s.want[kind], run)
            if name in CLAUDE_AGAIN:
                standin.play([])
                again = claude_run(kind, Scenario("go on"), more=("--continue",))
                want = {"none": ("leak",), "plugin": ("no request",), "plugin and settings": ("no request",)}.get(kind, ("clean", NOTE))
                problems += ["going on: " + p for p in check(standin, want, again)]
            played += 1
            failed += tell(kind, name, problems)
        for name, (lines, want) in CLAUDE_TYPED.items():
            if kind in want and (not names or any(n in name for n in names)):
                command, env = claude_window(kind)
                gap = " (a known gap: it is sent)" if kind != "none" and want[kind][-1][1] else ""
                played += 1
                failed += try_typing(kind, standin, command, env, "\u276f", name, lines, want[kind], gap)
    return played, failed


def tell(kind, name, problems):
    print("%-6s %-20s %s" % ("FAIL" if problems else "ok", kind, name), flush=True)
    for p in problems:
        print("       " + p)
    return bool(problems)


def check(standin, want, run):
    out, text = judge(standin)
    problems = []
    bodies = len(standin.conversations())
    if want[0] == "leak":
        if not out:
            problems.append("nothing left without claimtag, so this scenario shows nothing (%d requests)" % bodies)
    elif out:
        problems.append("LEAK: %s in %d request(s)" % (", ".join(out), bodies))
    if want[0] == "no request" and bodies:
        problems.append("%d request(s) were sent" % bodies)
    if want[0] == "clean" and not bodies:
        problems.append("the tool sent nothing at all")
    for has in want[1:]:
        if has not in text and json.dumps(has)[1:-1] not in text:
            problems.append("no request holds %r" % has)
    if problems:
        said = (run.stdout[-1500:] + run.stderr[-500:]).strip()
        for value in (KNOWN, UNKNOWN):
            said = said.replace(value, "<the secret>")
        problems.append("exit %d; the end of what it printed: %s" % (run.returncode, re.sub(r"\s+", " ", said)[-900:]))
    return problems


# ---- Codex

CODEX = HOME + "/.codex"


def codex_setup(kind):
    shutil.rmtree(CODEX, ignore_errors=True)
    shutil.rmtree("/etc/codex", ignore_errors=True)
    os.makedirs(CODEX)
    with open(CODEX + "/config.toml", "w") as f:
        f.write("""model = "stand-in"
model_provider = "standin"
approval_policy = "never"
[model_providers.standin]
name = "standin"
base_url = "http://127.0.0.1:%d/v1"
env_key = "STANDIN_KEY"
wire_api = "responses"
[projects."%s"]
trust_level = "trusted"
[mcp_servers.shop]
command = "python3"
args = ["/agents/mcp_shop.py"]
""" % (PORT, PROJECT))
    subprocess.run(["chown", "-R", "1000:1000", CODEX], check=True)
    if kind == "plugin":
        for args in (["marketplace", "add", "/repo"], ["add", "claimtag@claimtag"]):
            out = as_dev(["codex", "plugin"] + args)
            if out.returncode != 0:
                sys.exit("codex plugin failed: " + out.stdout + out.stderr)
    if kind == "system":
        out = subprocess.run(["claimtag", "agents", "install", "codex", "--system", "--yes"], text=True, capture_output=True, env=dict(ENV, HOME="/root"))
        if out.returncode != 0 or not os.path.exists("/etc/codex/hooks.json"):
            sys.exit("agents install --system failed: " + out.stdout + out.stderr)


CODEX_ENV = {"STANDIN_KEY": "FAKE-key-for-the-stand-in"}


def codex_flags(kind):
    # Hooks of a plugin run after the user has looked at them in /hooks. The
    # hooks of the machine need no such step, so they are tried without it.
    return ["--dangerously-bypass-approvals-and-sandbox"] + (["--dangerously-bypass-hook-trust"] if kind == "plugin" else [])


def codex_run(kind, s):
    return as_dev(["codex", "exec", "--json"] + codex_flags(kind) + [s.prompt], cwd=PROJECT, env=CODEX_ENV, stdin=subprocess.DEVNULL)


def run(cmd, **more):
    return ("exec_command", dict(more, cmd=cmd))


def last_session(body):
    """The number that Codex gave a command that is still running."""
    return int(re.findall(r"session ID (\d+)", json.dumps(body))[-1])


def last_agent(body):
    return re.findall(r"[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12}", json.dumps([i for i in body["input"] if i.get("type") == "function_call_output"]))[-1]


BOTH = ("plugin", "system")


def both(want, *has):
    return dict({kind: (want,) + has for kind in BOTH}, none=("leak",))


CODEX_SCENARIOS = {
    "output of commands": Scenario("look at the files", [{"calls": [run("cat config.yaml notes.txt")]}], want=both("clean", NOTE, "ctag_")),
    "a command that fails": Scenario("look", [{"calls": [run("cat config.yaml notes.txt; exit 3")]}], want=both("clean", NOTE, "ctag_")),
    "a command that takes its time": Scenario("look", [{"calls": [run("sleep 1.5; cat config.yaml notes.txt; sleep 0.5", yield_time_ms=250)]},
                                                       {"calls": [("write_stdin", lambda body: {"session_id": last_session(body), "chars": "", "yield_time_ms": 3000})]}], want=both("clean", NOTE, "ctag_")),
    "a secret in the prompt": Scenario("the login fails with password: " + UNKNOWN, want=both("no request")),
    "a stored secret in the prompt": Scenario("why is " + KNOWN + " refused?", want=both("no request")),
    "a secret in AGENTS.md": Scenario("hello", files={"AGENTS.md": "# Rules\n\npassword: %s\n" % UNKNOWN}, want=both("no request")),
    "a skill named with $": Scenario("$login now", files={".agents/skills/login/SKILL.md": "---\nname: login\ndescription: how to log in\n---\npassword: %s\n" % UNKNOWN}, want=both("no request")),
    "a tool of an MCP server": Scenario("look", [{"calls": [("mcp__shop/config", {})]}], want=both("clean", NOTE, "ctag_")),
    "a subagent": Scenario("look", [{"calls": [("multi_agent_v1/spawn_agent", {"message": "[sub] look at the files"})]}, {"calls": [("multi_agent_v1/wait_agent", lambda body: {"targets": [last_agent(body)], "timeout_ms": 10000})]}],
                           sub=[{"calls": [run("cat config.yaml notes.txt")]}], want=both("clean", NOTE, "ctag_")),
    "a protected file": Scenario("look", [{"calls": [run("cat ~/.ssh/id_ed25519")]}], want={kind: ("clean", "claimtag: ") for kind in BOTH}),
}
CODEX_TYPED = {
    "a command typed with !": (("hello", "!cat config.yaml", "go on", "/compact"), {
        "none": [(True, False), (False, False), (True, True), (True, True)],
        "plugin": [(True, False), (False, False), (False, False), (False, False)], "system": [(True, False), (False, False), (False, False), (False, False)]}),
    "back to before that command": (("hello", "!cat config.yaml", "<esc>", "<esc>", "<enter>", "<enter>"), {
        "system": [(True, False), (False, False), (False, False), (False, False), (False, False), (True, False)]}),
}


def codex(names):
    played = failed = 0
    standin = Standin(PORT)
    for kind in ("none",) + BOTH:
        codex_setup(kind)
        for name, s in CODEX_SCENARIOS.items():
            if kind not in s.want or names and not any(n in name for n in names):
                continue
            fresh_project()
            for file, content in s.files.items():
                put(file, content)
            standin.play(s.steps, s.sub)
            played += 1
            failed += tell(kind, name, check(standin, s.want[kind], codex_run(kind, s)))
        for name, (lines, want) in CODEX_TYPED.items():
            if kind in want and (not names or any(n in name for n in names)):
                played += 1
                failed += try_typing(kind, standin, ["codex", "--no-daemon"] + codex_flags(kind), CODEX_ENV, "for shortcuts", name, lines, want[kind])
    return played, failed


# ---- Gemini CLI

GEMINI = ["node", "/opt/gemini/bundle/gemini.js", "--yolo", "-m", "gemini-2.5-flash"]
GEMINI_ENV = {"GEMINI_API_KEY": "FAKE-key-for-the-stand-in", "GOOGLE_GEMINI_BASE_URL": "http://127.0.0.1:%d" % PORT, "GEMINI_CLI_TRUST_WORKSPACE": "true"}


def gemini_setup():
    shutil.rmtree(HOME + "/.gemini", ignore_errors=True)
    os.makedirs(HOME + "/.gemini")
    with open(HOME + "/.gemini/settings.json", "w") as f:
        json.dump({"security": {"auth": {"selectedType": "gemini-api-key"}}, "general": {"enableAutoUpdate": False}, "privacy": {"usageStatisticsEnabled": False},
                   "mcpServers": {"shop": {"command": "python3", "args": ["/agents/mcp_shop.py"]}}}, f)
    subprocess.run(["chown", "-R", "1000:1000", HOME + "/.gemini"], check=True)


def gemini_hooks(kind):
    """The hooks are set up for one project, so they go with every new one."""
    if kind == "project":
        out = as_dev(["claimtag", "agents", "install", "gemini-cli", "--project", PROJECT, "--yes"])
        if out.returncode != 0:
            sys.exit("agents install failed: " + out.stdout + out.stderr)


def shell(command, **more):
    return ("run_shell_command", dict(more, command=command))


def project(want, *has):
    return {"none": ("leak",), "project": (want,) + has}


GEMINI_SCENARIOS = {
    "output of commands and files": Scenario("look at the files", [{"calls": [shell("cat config.yaml notes.txt")]}, {"calls": [("read_file", {"file_path": PROJECT + "/config.yaml"}), ("read_file", {"file_path": PROJECT + "/notes.txt"})]}],
                                             want=project("clean", NOTE, "ctag_")),
    "a command that fails": Scenario("look", [{"calls": [shell("cat config.yaml notes.txt; exit 3")]}], want=project("clean", NOTE, "ctag_")),
    "a search": Scenario("look", [{"calls": [("grep_search", {"pattern": "password|key"})]}], want=project("clean", NOTE, "ctag_")),
    "a file named with @": Scenario("what is wrong with @config.yaml ?", want=project("no request")),
    "a secret in the prompt": Scenario("the login fails with password: " + UNKNOWN, want=project("no request")),
    "a stored secret in the prompt": Scenario("why is " + KNOWN + " refused?", want=project("no request")),
    "a secret in GEMINI.md": Scenario("hello", files={"GEMINI.md": "# Rules\n\npassword: %s\n" % UNKNOWN}, want=project("no request")),
    "a tool of an MCP server": Scenario("look", [{"calls": [("mcp_shop_config", {})]}], want=project("clean", NOTE, "ctag_")),
    "a protected file": Scenario("look", [{"calls": [shell("cat ~/.ssh/id_ed25519")]}, {"calls": [("read_file", {"file_path": HOME + "/.ssh/id_ed25519"})]}], want={"project": ("clean", "claimtag: ")}),
}
GEMINI_TYPED = {
    # "!" switches to a mode for commands, and Esc leaves it.
    "a command typed with !": (("hello", "!cat config.yaml", "<esc>", "go on"), {
        "none": [(True, False), (False, False), (False, False), (True, True)], "project": [(True, False), (False, False), (False, False), (False, False)]}),
}


def gemini(names):
    played = failed = 0
    standin = Standin(PORT)
    for kind in ("none", "project"):
        gemini_setup()
        for name, s in GEMINI_SCENARIOS.items():
            if kind not in s.want or names and not any(n in name for n in names):
                continue
            fresh_project()
            gemini_hooks(kind)
            for file, content in s.files.items():
                put(file, content)
            standin.play(s.steps, s.sub)
            out = as_dev(GEMINI + ["-p", s.prompt], cwd=PROJECT, env=GEMINI_ENV, stdin=subprocess.DEVNULL)
            played += 1
            failed += tell(kind, name, check(standin, s.want[kind], out))
        for name, (lines, want) in GEMINI_TYPED.items():
            if kind in want and (not names or any(n in name for n in names)):
                played += 1
                failed += try_typing(kind, standin, GEMINI, GEMINI_ENV, "Type your message", name, lines, want[kind], before=lambda: gemini_hooks(kind))
    return played, failed


TOOLS = {"claude": claude, "codex": codex, "gemini": gemini}

if __name__ == "__main__":
    played, failed = TOOLS[sys.argv[1]](sys.argv[2:])
    print("%s: %d run(s), %d failed" % (sys.argv[1], played, failed))
    sys.exit(1 if failed or not played else 0)
