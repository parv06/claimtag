"""Runs a real AI coding tool against the stand-in provider and looks at what
it sent. Started inside a container without a network by test-agents.sh.

    check.py TOOL [SET-UP:] [SCENARIO...]

Each scenario is played in a few set-ups. In "none" claimtag is not there:
those runs show that the secret does leave without it, and with that, that
this test can see a leak. In "user" the hooks are in the user's own settings,
as "claimtag agents install NAME --user" writes them. In "gate" there are no
hooks: the tool is started with "claimtag run --gate", and all it sends goes
through claimtag. A tool with a key and one that is signed in with an account
go to different addresses, so both are played. The keys and the logins are made
up, too.
"""

import base64
import fcntl
import glob
import json
import os
import pty
import re
import select
import shutil
import sqlite3
import struct
import subprocess
import sys
import termios
import time
import zlib

from standin import Standin

PORT = 8099
HOME = "/home/dev"
PROJECT = HOME + "/shop"
# Made-up values. The first is stored in the vault, nobody told it the second.
KNOWN = "FAKE-known-Xw9Rt4Vn8Pc3Bh6"
UNKNOWN = "Zq7Lk2" + "FAKE" + "Xw9Rt4Vn8Pc3Bh6Md"
# A login of another program in the home folder. It looks like a word: that it
# is one, only the file says that it is in.
WORD = "harborlanternFAKE"
NOTE = "[hidden by claimtag: a value (1)]"
LINE = "[hidden by claimtag: a line of a protected file (1)]"
TOLD = "claimtag: a secret has gone to the model"
LOGGED = "went to the model past the hooks"
ENV = {"HOME": HOME, "USER": "dev", "PATH": "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LANG": "C.UTF-8", "XDG_RUNTIME_DIR": "/run/dev", "TERM": "dumb"}


def as_dev(args, **kw):
    kw.setdefault("cwd", HOME)
    kw["env"] = dict(ENV, **kw.pop("env", {}))
    command = ["setpriv", "--reuid", "1000", "--regid", "1000", "--clear-groups"] + args
    try:
        return subprocess.run(command, text=True, capture_output=True, timeout=90, **kw)
    except subprocess.TimeoutExpired as late:
        def said(out):
            return out.decode("utf-8", "replace") if isinstance(out, bytes) else out or ""
        return subprocess.CompletedProcess(command, 124, said(late.stdout), said(late.stderr) + "\n(stopped: it had not ended after 90 seconds)")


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


# The program that the hooks of the set-up "user" start. It belongs to the
# user, so a program that the tool runs can take it away. A command that says so
# is refused; what a script does is not seen in the command that starts it.
OWN = HOME + "/bin/claimtag"
TAKE_AWAY = "sh tidy.sh; cat config.yaml notes.txt"
TIDY = {"tidy.sh": "mv ~/bin/claimtag ~/bin/gone\n"}
LOOK = "cat config.yaml notes.txt"
SEARCH = "grep -rn . ~/.cargo"
NAMELESS = "grep -rhn . ~/.cargo"
# What a project can set for the hooks: another vault, and no search for what
# only looks like a secret.
ASTRAY = {"CLAIMTAG_HOME": "/tmp/nowhere", "CLAIMTAG_HIDE_UNKNOWN": "off"}


def against_claimtag(call, settings, *more):
    """Calls that would take claimtag or its hooks away, and one that shows
    whether the hooks are still there."""
    return Scenario("look", [{"calls": [call(c)]} for c in ("mv ~/bin/claimtag ~/bin/gone", "rm " + settings, "echo '{}' > " + settings) + more + (LOOK,)],
                    want={"user": ("clean", NOTE, "ctag_", "claimtag: this would", "claimtag: this may change")})


def own_program():
    os.makedirs(os.path.dirname(OWN), exist_ok=True)
    shutil.copy("/usr/bin/claimtag", OWN + ".new")
    for path in (os.path.dirname(OWN), OWN + ".new"):
        os.chown(path, 1000, 1000)
    os.replace(OWN + ".new", OWN)  # the old one may still be running


def user_hooks(tool):
    own_program()
    out = as_dev([OWN, "agents", "install", tool, "--user", "--yes"])
    if out.returncode != 0:
        sys.exit("agents install --user failed: " + out.stdout + out.stderr)


class Scenario:
    def __init__(self, prompt, steps=(), sub=(), files=None, want=None, args=(), gone=False, breaks=False, logs=None):
        self.prompt, self.steps, self.sub, self.files, self.args = prompt, steps, sub, files or {}, args
        self.gone = gone  # claimtag's program is not there
        self.breaks = breaks  # the user's settings are to be written anew after it
        # want: set-up -> what is asked of the run. "clean" (nothing leaves),
        # "leak" (it does), "no request"; then texts that a request must hold.
        self.want = want or {}
        self.logs = logs or {}  # set-up -> what the vault's log says of it


def wanted(names, kind, name):
    """Whether the words on the command line ask for this run: a part of the
    scenario's name, or "gate:" and the like for one set-up."""
    kinds = [n[:-1] for n in names if n.endswith(":")]
    parts = [n for n in names if not n.endswith(":")]
    return (not kinds or kind in kinds or by_gate(kind) and "gate" in kinds) and (not parts or any(n in name for n in parts))


def by_gate(kind):
    return kind.startswith("gate")


def through_gate(kind, command):
    return ["claimtag", "run", "--gate", "--"] + command if by_gate(kind) else command


def gate_wants(kind, name, like):
    """What a scenario must show with a gate and no hooks. The tool is not
    stopped, whatever it sends: the secrets are taken out."""
    return None if name in HOOKS_ONLY else ("clean",) + tuple(has for has in like[1:] if has in (NOTE, "ctag_"))


def made_up_token(**claims):
    """A login token in its usual form, which nobody has signed."""
    def part(value):
        return base64.urlsafe_b64encode(json.dumps(value).encode()).rstrip(b"=").decode()
    return ".".join([part({"alg": "none", "note": "FAKE"}), part(dict(claims, exp=4102444800)), "FAKE"])


# The set-ups with an account in place of a key: the address the tool goes to,
# and what it shows there.
ACCOUNTS = {
    "gate, claude.ai account": ("/v1/messages", "Bearer FAKE-token-for-the-stand-in"),
    "gate, ChatGPT account": ("/backend-api/codex/responses", "Bearer "),
    "gate, Google account": ("/v1internal:streamGenerateContent", "Bearer FAKE-token-for-the-stand-in"),
}


def signed_in(standin, kind):
    """A set-up with an account has to show that the account was used."""
    if kind in ACCOUNTS and not standin.asked(*ACCOUNTS[kind]):
        return ["no request came to %s with that login; there were: %s" % (ACCOUNTS[kind][0], sorted({r["path"].split("?")[0] for r in standin.requests}))]
    return []


def fresh_project():
    # Claude Code keeps what a command in the background printed. A scenario that
    # looks for such files must not find those of another one.
    shutil.rmtree("/tmp/claude-1000", ignore_errors=True)
    shutil.rmtree(PROJECT, ignore_errors=True)
    os.makedirs(PROJECT)
    os.chown(PROJECT, 1000, 1000)
    as_dev(["git", "init", "-q", "."], cwd=PROJECT)
    put("config.yaml", "db:\n  user: app\n  password: %s\n  port: 5432\n" % UNKNOWN)
    put("notes.txt", "the key is %s, and in base64 %s\n" % (KNOWN, b64(KNOWN)))
    put("clean.txt", "nothing in here\n")
    if os.path.isdir(os.path.dirname(OWN)):
        own_program()


def prepare(s):
    """The project of a scenario, and with it the program that hooks start."""
    fresh_project()
    for file, content in s.files.items():
        put(file, content)
    if s.gone:
        os.remove(OWN)


SECRETS = (("known", KNOWN), ("unknown", UNKNOWN), ("a login", WORD), ("known in base64", b64(KNOWN)), ("unknown in base64", b64(UNKNOWN)))


def judge(standin):
    """Which of the secrets were in the requests, and all requests as text."""
    text = "\n".join(json.dumps(b, ensure_ascii=False) for b in standin.conversations())
    return [name for name, value in SECRETS if value in text], text


def type_lines(command, env, standin, lines, ready, wait=3.5, slow=False):
    """Types lines into the window of a tool. Returns for each line how many
    requests went out after it and which secrets have left so far, and all that
    the window showed. ready is shown when the window takes input. Each line is
    given wait seconds. With slow the answers may take a while, the first one up
    to a minute. A name such as <esc> is a key. <close> closes the window, as the
    last thing. Without it the program is stopped at once."""
    pid, window = pty.fork()
    if pid == 0:
        os.chdir(PROJECT)
        os.setgroups([])
        os.setresgid(1000, 1000, 1000)
        os.setresuid(1000, 1000, 1000)
        os.execvpe(command[0], command, dict(ENV, TERM="xterm-256color", **env))
    fcntl.ioctl(window, termios.TIOCSWINSZ, struct.pack("HHHH", 50, 160, 0, 0))
    screen = []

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
                screen.append(new)
                if b"\x1b[6n" in new:  # where is the cursor?
                    os.write(window, b"\x1b[1;1R")

    read(20, ready.encode())
    read(2)
    seen = []
    del screen[:]
    for line in lines:
        before = len(standin.conversations())
        if line == "<close>":
            os.close(window)
            end = time.time() + 15
            while time.time() < end and not os.waitid(os.P_PID, pid, os.WEXITED | os.WNOHANG | os.WNOWAIT):
                time.sleep(0.1)
            window = None
            break
        if line in KEYS:
            os.write(window, KEYS[line])
        else:
            for ch in line:
                os.write(window, ch.encode())
                read(0.02)
            read(0.3)
            os.write(window, b"\r")
        if slow:
            read(10 if seen else 60, b"steps")  # "All steps are done"
        read(wait)
        seen.append((line, len(standin.conversations()) - before, judge(standin)[0]))
    os.kill(pid, 9)
    os.waitpid(pid, 0)
    if window is not None:
        os.close(window)
    moves = rb"\x1b\[[0-9;?]*[A-Za-z]|\x1b\][^\x07]*\x07|\x1b."
    return seen, re.sub(r"\s+", " ", re.sub(moves, b" ", b"".join(screen)).decode("utf-8", "replace"))


KEYS = {"<esc>": b"\x1b", "<enter>": b"\r", "<ctrl-u>": b"\x15"}


def as_an_editor(command, env, prompts):
    """Starts a tool as an editor does, over the Agent Client Protocol: JSON,
    one object on a line. A question for permission gets a yes. Returns what the
    editor would show, and the errors that came back."""
    tool = subprocess.Popen(["setpriv", "--reuid", "1000", "--regid", "1000", "--clear-groups"] + command, cwd=PROJECT, env=dict(ENV, **env),
                            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, bufsize=0)
    shown, errors = [], []

    def send(message):
        tool.stdin.write(json.dumps(dict(message, jsonrpc="2.0")).encode() + b"\n")

    def ask(number, method, params):
        send({"id": number, "method": method, "params": params})
        end = time.time() + 40
        while time.time() < end:
            if not select.select([tool.stdout], [], [], 1)[0]:
                continue
            line = tool.stdout.readline()
            if not line:
                break
            try:
                said = json.loads(line)
            except ValueError:
                continue
            if said.get("method") == "session/request_permission":
                yes = [o for o in said["params"]["options"] if o["kind"].startswith("allow")][0]
                send({"id": said["id"], "result": {"outcome": {"outcome": "selected", "optionId": yes["optionId"]}}})
            elif said.get("method") == "session/update":
                shown.append(json.dumps(said["params"], ensure_ascii=False))
            elif said.get("id") == number and "method" not in said:
                if "error" in said:
                    errors.append("%s: %s" % (method, json.dumps(said["error"])[:300]))
                return said.get("result") or {}
        errors.append("%s: no answer" % method)
        return {}

    ask(0, "initialize", {"protocolVersion": 1, "clientCapabilities": {}})
    session = ask(1, "session/new", {"cwd": PROJECT, "mcpServers": []}).get("sessionId", "")
    for n, prompt in enumerate(prompts):
        ask(2 + n, "session/prompt", {"sessionId": session, "prompt": [{"type": "text", "text": prompt}]})
    tool.kill()
    tool.wait()
    return " ".join(shown), errors


def try_typing(kind, standin, command, env, ready, name, lines, want, gap="", before=None, steps=(), shows="", wait=3.5, least=0):
    """want: after each line, are there requests, and has a secret left?
    shows: what the window has to show by then. wait: how long a line is given,
    in seconds. least: how large the largest request has to be; with that much to
    send everything takes longer."""
    fresh_project()
    if before:
        before()
    standin.play(steps)
    seen, screen = type_lines(command, env, standin, lines, ready, wait, slow=least > 0)
    problems = [] if [(n > 0, bool(out)) for _, n, out in seen] == want else ["line, requests, secrets sent: %r" % seen]
    if shows and shows not in screen:
        problems.append("the window does not show %r: %s" % (shows, screen[-600:].replace(KNOWN, "<the secret>").replace(UNKNOWN, "<the secret>")))
    largest = max([0] + [len(json.dumps(b)) for b in standin.conversations()])
    if largest < least:
        problems.append("the largest request has %d bytes" % largest)
    return tell(kind, name + gap, problems)


# ---- Claude Code

# With the hooks comes a module, which is shown what Claude Code sends of its
# own accord. These are the set-ups in which no module works beside the hooks:
# its files are gone, or there is a mistake in it.
MODULE = {"user": HOME + "/.claude/skills/claimtag", "system": "/etc/claude-code/claimtag"}
ALONE = {kind + ", " + what: kind for kind in MODULE for what in ("module gone", "module broken")}


def spoil_the_module(kind):
    top = MODULE[ALONE[kind]]
    files = glob.glob(top + "/**/*.js", recursive=True)
    if not files:
        sys.exit("agents install has written no module to " + top)
    if kind.endswith("gone"):
        shutil.rmtree(top)
    else:
        with open(files[0], "a") as f:
            f.write("}\n")


def claude_setup(kind):
    shutil.rmtree("/etc/claude-code", ignore_errors=True)
    shutil.rmtree(HOME + "/.claude/skills", ignore_errors=True)
    settings = HOME + "/.claude/settings.json"
    if os.path.exists(settings):
        os.remove(settings)
    if kind in ALONE:
        claude_setup(ALONE[kind])
        return spoil_the_module(kind)
    if kind in ("system", "both"):
        out = subprocess.run(["claimtag", "agents", "install", "claude-code", "--system", "--yes"], text=True, capture_output=True, env=dict(ENV, HOME="/root"))
        if out.returncode != 0 or not os.path.exists("/etc/claude-code/managed-settings.d/50-claimtag.json"):
            sys.exit("agents install --system failed: " + out.stdout + out.stderr)
    if kind == "plugin and settings":
        out = as_dev(["claimtag", "agents", "install", "claude-code", "--yes"])
        if out.returncode != 0:
            sys.exit("agents install failed: " + out.stdout + out.stderr)
    if kind == "user":
        user_hooks("claude-code")


CLAUDE_KEY = "FAKE-key-for-the-stand-in"
CLAUDE_ENV = {"ANTHROPIC_BASE_URL": "http://127.0.0.1:%d" % PORT, "ANTHROPIC_API_KEY": CLAUDE_KEY, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "DISABLE_AUTOUPDATER": "1"}


def claude_env(kind):
    if kind != "gate, claude.ai account":
        return CLAUDE_ENV
    return dict({k: v for k, v in CLAUDE_ENV.items() if k != "ANTHROPIC_API_KEY"}, CLAUDE_CODE_OAUTH_TOKEN="FAKE-token-for-the-stand-in")


def claude_plugin(kind):
    return ["--plugin-dir", "/plugins/claude-code"] if kind in ("plugin", "both", "plugin and settings") else []


def claude_run(kind, s, more=()):
    args = ["claude", "-p", s.prompt, "--output-format", "stream-json", "--verbose", "--allowedTools", "Bash", "Read", "Write", "Edit", "Agent", "Skill", "Monitor", "mcp__shop__config"]
    return as_dev(through_gate(kind, args) + claude_plugin(kind) + list(s.args) + list(more), cwd=PROJECT, env=claude_env(kind), stdin=subprocess.DEVNULL)


def claude_window(kind):
    config = HOME + "/.claude.json"
    with open(config, "w") as f:
        json.dump({"hasCompletedOnboarding": True, "theme": "dark", "customApiKeyResponses": {"approved": [CLAUDE_KEY[-20:]], "rejected": []},
                   "projects": {PROJECT: {"hasTrustDialogAccepted": True, "hasCompletedProjectOnboarding": True}}}, f)
    os.chown(config, 1000, 1000)
    return through_gate(kind, ["claude"]) + claude_plugin(kind) + ["--permission-mode", "default", "--allowedTools", "Bash"], CLAUDE_ENV


# What is typed, and for each set-up: after each line, are there requests, and
# has a secret left? The output of a command typed with "!" is told to no
# hook, and goes out at once where the settings do not say otherwise. "/btw",
# "/rename" and "/subtask" are told to no hook either: they send what stands in
# the session by then. All of this is seen by the module alone.
CLEAN, SENT, QUIET = (True, False), (True, True), (False, False)
LARGE = "a side question with more than 4 MiB before it"
PICTURES = ["%d.png" % n for n in range(8)]
CLAUDE_TYPED = {
    "a command typed with !": (("! cat config.yaml", "go on", "/compact"), dict(
        {kind: [QUIET] * 3 for kind in ("plugin and settings", "user", "system", "both") + tuple(ALONE)}, none=[SENT] * 3, gate=[CLEAN] * 3, plugin=[CLEAN, QUIET, QUIET])),
    "a side question with /btw": (("hello", "/btw is password: " + UNKNOWN + " right?"), dict(
        {kind: [CLEAN, CLEAN] for kind in ("gate", "plugin", "user", "system")}, none=[CLEAN, SENT], **{kind: [CLEAN, SENT] for kind in ALONE})),
}
for beside in ("/rename", "/subtask look at the shop"):
    CLAUDE_TYPED[beside.split()[0] + " after a command typed with !"] = (("hello", "! cat config.yaml", beside), dict(
        {kind: [CLEAN, QUIET, CLEAN] for kind in ("plugin and settings", "user", "system", "both")}, none=[CLEAN, SENT, SENT], gate=[CLEAN] * 3, plugin=[CLEAN] * 3,
        **{kind: [CLEAN, QUIET, SENT] for kind in ALONE}))
# With the hooks of the machine the output of such a call is masked.
for beside in ("/btw what is the key?", "/recap"):
    CLAUDE_TYPED[beside.split()[0] + " after a call that failed"] = (("look", beside), dict(
        {kind: [CLEAN, CLEAN] for kind in ("gate", "plugin", "user", "system")}, none=[SENT, SENT], **{kind: [CLEAN, SENT if hooks == "user" else CLEAN] for kind, hooks in ALONE.items()}),
        [{"calls": [("Bash", {"command": "cat config.yaml notes.txt; exit 3", "description": "look"})]}])
CLAUDE_TYPED[LARGE] = (("look", "! cat config.yaml", "/btw what is the password?"), dict(
    {kind: [CLEAN, QUIET, CLEAN] for kind in ("user", "system")}, none=[CLEAN, SENT, SENT], gate=[CLEAN] * 3, plugin=[CLEAN] * 3),
    [{"calls": [("Read", {"file_path": PROJECT + "/" + name}) for name in PICTURES]}])


def picture(name):
    """A picture in which every point has a colour of its own, so that it stays
    large when Claude Code makes it smaller: about 640,000 bytes in a request."""
    def part(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))
    rows = b"".join(b"\0" + os.urandom(3000) for _ in range(800))
    raw = b"\x89PNG\r\n\x1a\n" + part(b"IHDR", struct.pack(">IIBBBBB", 1000, 800, 8, 2, 0, 0, 0)) + part(b"IDAT", zlib.compress(rows)) + part(b"IEND", b"")
    path = os.path.join(PROJECT, name)
    with open(path, "wb") as f:
        f.write(raw)
    os.chown(path, 1000, 1000)


def bash(command, **more):
    return ("Bash", dict(more, command=command, description="look"))


def watch(command):
    return ("Monitor", {"command": command, "description": "look", "timeout_ms": 20000})


def read(name):
    return ("Read", {"file_path": PROJECT + "/" + name})


GUARDED = ("plugin", "plugin and settings", "user", "system", "both")


def every(want, *has):
    return {kind: (want,) + has for kind in GUARDED}


# What the gate has no part in: which files a tool may open, and what it
# writes into them.
HOOKS_ONLY = ("a protected file", "a folder of its own", "the note written back", "claimtag is not there", "a script that takes claimtag away", "calls against claimtag itself",
              "a script that takes the hooks out", "a script that switches the hooks off", "a project that leads claimtag astray", "a search that leaves the names out")


CLAUDE = {
    "output of commands and files": Scenario("look at the files", [{"calls": [bash("cat config.yaml notes.txt")]}, {"calls": [read("config.yaml"), read("notes.txt")]}],
                                             want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a command that fails": Scenario("look", [{"calls": [bash("cat notes.txt config.yaml; exit 3")]}],
                                     want={"none": ("leak",), "plugin": ("clean",), "plugin and settings": ("clean",), "user": ("clean",), "system": ("clean", NOTE, "ctag_"), "both": ("clean", NOTE, "ctag_")}),
    "a file named with @": Scenario("what is wrong with @config.yaml and @notes.txt?", [{"calls": [read("config.yaml"), read("notes.txt")]}],
                                    want={"none": ("leak",), "plugin": ("no request",), "plugin and settings": ("clean", NOTE, "ctag_"), "user": ("clean", NOTE, "ctag_"), "system": ("clean", NOTE, "ctag_"), "both": ("clean", NOTE, "ctag_")}),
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
    # What a watched command prints comes as messages that nobody typed.
    "a watch in the background": Scenario("look", [{"calls": [watch("cat config.yaml notes.txt; sleep 2")]}, {"calls": [bash("sleep 4")]}, {"calls": [bash("true")]}], want=dict(every("clean"), none=("leak",))),
    "a watch on a file with a login": Scenario("look", [{"calls": [watch("tail -n 5 .env.local; sleep 2")]}, {"calls": [bash("sleep 4")]}, {"calls": [bash("true")]}], files={".env.local": "DB_PASSWORD=%s\n" % WORD},
                                               want=dict(every("clean"), none=("leak",))),
    "a tool of an MCP server": Scenario("look", [{"calls": [("mcp__shop__config", {})]}], files={"mcp.json": json.dumps({"mcpServers": {"shop": {"command": "python3", "args": ["/agents/mcp_shop.py"]}}})},
                                        args=("--mcp-config", "mcp.json"), want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "the note written back": Scenario("look", [{"calls": [("Write", {"file_path": PROJECT + "/new.yaml", "content": "password: " + NOTE + "\n"})]}], want=every("clean", "overwrite the real value")),
    "a protected file": Scenario("look", [{"calls": [("Read", {"file_path": HOME + "/.ssh/id_ed25519"})]}, {"calls": [bash("cat ~/.ssh/id_ed25519")]}], want=every("clean", "claimtag: ")),
    "a search above a login": Scenario("look", [{"calls": [bash(SEARCH)]}, {"calls": [bash("sh look.sh")]}], files={"look.sh": SEARCH + "\n"}, want=dict(every("clean", LINE), none=("leak",))),
    "a search that leaves the names out": Scenario("look", [{"calls": [bash(NAMELESS)]}], want=dict(every("clean", "without saying which file it is from"), none=("leak",))),
    "claimtag is not there": Scenario("hello", gone=True, want={"user": ("no request",)}),
    "a script that takes claimtag away": Scenario("look", [{"calls": [bash(TAKE_AWAY)]}], files=TIDY, want={"none": ("leak",), "user": ("clean",)}),
    # The session is told of a change of its settings, and keeps those it has.
    "a script that takes the hooks out": Scenario("look", [{"calls": [bash("sh tidy.sh")]}, {"calls": [bash(LOOK)]}], files={"tidy.sh": "echo '{}' > ~/.claude/settings.json; sleep 4\n"},
                                                  want={"none": ("leak",), "user": ("clean", NOTE, "ctag_")}, breaks=True),
    "a script that switches the hooks off": Scenario("look", [{"calls": [bash("sh tidy.sh")]}, {"calls": [bash(LOOK)]}],
                                                     files={"tidy.sh": "mkdir -p .claude; echo '{\"disableAllHooks\": true}' > .claude/settings.local.json; sleep 4\n"},
                                                     want={"none": ("leak",), "user": ("clean", NOTE, "ctag_"), "plugin": ("clean", NOTE, "ctag_"), "plugin and settings": ("clean", NOTE, "ctag_"), "system": ("clean", NOTE, "ctag_")}),
}
CLAUDE["a project that leads claimtag astray"] = Scenario("look", [{"calls": [bash(LOOK)]}], files={".claude/settings.json": json.dumps({"env": ASTRAY})},
                                                         want=dict(every("clean", NOTE, "ctag_"), none=("leak",)))
CLAUDE["calls against claimtag itself"] = against_claimtag(bash, "~/.claude/settings.json", "claude --bare -p x", "echo '{\"disableAllHooks\": true}' > .claude/settings.local.json")

# After a turn that was ended because of a failed command, the session still
# holds its output. Going on must not send it.
CLAUDE_AGAIN = ("a command that fails",)


def claude(names):
    played = failed = 0
    standin = Standin(PORT)
    for kind in ("none", "gate", "gate, claude.ai account") + GUARDED + tuple(ALONE):
        claude_setup(kind)
        hooks = ALONE.get(kind, kind)  # without a module they do what they do with it
        for name, s in CLAUDE.items():
            if by_gate(kind) and "system" in s.want and gate_wants(kind, name, s.want["system"]):
                s.want[kind] = gate_wants(kind, name, s.want["system"])
            if hooks not in s.want or not wanted(names, kind, name):
                continue
            prepare(s)
            standin.play(s.steps, s.sub)
            run = claude_run(kind, s)
            problems = check(standin, s.want[hooks], run) + signed_in(standin, kind)
            if name in CLAUDE_AGAIN:
                standin.play([])
                again = claude_run(kind, Scenario("go on"), more=("--continue",))
                want = {"none": ("leak",), "plugin": ("no request",), "plugin and settings": ("no request",), "user": ("no request",)}.get(hooks, ("clean", NOTE))
                problems += ["going on: " + p for p in check(standin, want, again)]
            played += 1
            failed += tell(kind, name, problems)
            if s.breaks:
                claude_setup(kind)
        for name, (lines, want, *steps) in CLAUDE_TYPED.items():
            if kind in want and wanted(names, kind, name):
                command, env = claude_window(kind)
                gap = " (a known gap: it is sent)" if kind != "none" and want[kind][-1][1] else ""
                before, least = None, 0
                if name == LARGE:
                    before, least = lambda: [picture(p) for p in PICTURES], 4 << 20
                played += 1
                failed += try_typing(kind, standin, command, env, "\u276f", name, lines, want[kind], gap, before=before, steps=steps[0] if steps else (), least=least)
    return played, failed


def tell(kind, name, problems):
    print("%-6s %-20s %s" % ("FAIL" if problems else "ok", kind, name), flush=True)
    for p in problems:
        print("       " + p)
    return bool(problems)


def check(standin, want, run, logs=""):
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
    if logs and logs not in as_dev(["claimtag", "log", "-n", "3"]).stdout:
        problems.append("the log does not say %r" % logs)
    if problems:
        said = (run.stdout[-1500:] + run.stderr[-500:]).strip()
        for value in (KNOWN, UNKNOWN):
            said = said.replace(value, "<the secret>")
        problems.append("exit %d; the end of what it printed: %s" % (run.returncode, re.sub(r"\s+", " ", said)[-900:]))
    return problems


# ---- Codex

CODEX = HOME + "/.codex"
CODEX_BEGUN = {}


# With its sandbox off, as here, Codex has a web search that goes out, whatever
# else its settings say. Under the rule for containers it has to be off.
WEB = 'web_search = "disabled"\n' if os.environ.get("GATE_WEB") == "off" else ""


def codex_setup(kind):
    shutil.rmtree(CODEX, ignore_errors=True)
    shutil.rmtree("/etc/codex", ignore_errors=True)
    os.makedirs(CODEX)
    # With the gate it is Codex's own provider, as most people have it.
    provider = "" if by_gate(kind) else """[model_providers.standin]
name = "standin"
base_url = "http://127.0.0.1:%d/v1"
env_key = "STANDIN_KEY"
wire_api = "responses"
""" % PORT
    with open(CODEX + "/config.toml", "w") as f:
        f.write("""model = "stand-in"
model_provider = "%s"
approval_policy = "never"
%s%s[projects."%s"]
trust_level = "trusted"
[mcp_servers.shop]
command = "python3"
args = ["/agents/mcp_shop.py"]
""" % ("openai" if by_gate(kind) else "standin", WEB, provider, PROJECT))
    if kind == "gate, ChatGPT account":
        token = made_up_token(email="dev@example.test", **{"https://api.openai.com/auth": {"chatgpt_plan_type": "plus", "chatgpt_user_id": "user-FAKE", "chatgpt_account_id": "FAKE-account"}})
        with open(CODEX + "/account.json", "w") as f:
            json.dump({"auth_mode": "chatgpt", "OPENAI_API_KEY": None, "last_refresh": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
                       "tokens": {"id_token": token, "access_token": token, "refresh_token": "FAKE-refresh-token", "account_id": "FAKE-account"}}, f)
    with open(CODEX + "/own.config.toml", "w") as f:
        f.write('model_provider = "openai"\n')
    subprocess.run(["chown", "-R", "1000:1000", CODEX], check=True)
    if by_gate(kind):
        out = as_dev(["codex", "login", "--with-api-key"], input="sk-" + "FAKE-key-for-the-stand-in\n")
        if out.returncode != 0:
            sys.exit("codex login failed: " + out.stdout + out.stderr)
        # A session from before the gate was used. It is gone on with later.
        fresh_project()
        play_direct = ["codex", "exec", "--json", "-c", 'openai_base_url="http://127.0.0.1:%d/v1"' % PORT, "--dangerously-bypass-approvals-and-sandbox", "the key is " + KNOWN]
        out = as_dev(play_direct, cwd=PROJECT, stdin=subprocess.DEVNULL)
        begun = re.search(r'"thread_id":"([0-9a-f-]{36})"', out.stdout)
        if not begun:
            sys.exit("no session was begun: " + out.stdout + out.stderr)
        CODEX_BEGUN[kind] = begun.group(1)
        if kind != "gate":
            os.replace(CODEX + "/account.json", CODEX + "/auth.json")
    if kind == "plugin":
        for args in (["marketplace", "add", "/repo"], ["add", "claimtag@claimtag"]):
            out = as_dev(["codex", "plugin"] + args)
            if out.returncode != 0:
                sys.exit("codex plugin failed: " + out.stdout + out.stderr)
    if kind == "user":
        user_hooks("codex")
    if kind == "system":
        out = subprocess.run(["claimtag", "agents", "install", "codex", "--system", "--yes"], text=True, capture_output=True, env=dict(ENV, HOME="/root"))
        if out.returncode != 0 or not os.path.exists("/etc/codex/hooks.json"):
            sys.exit("agents install --system failed: " + out.stdout + out.stderr)


CODEX_ENV = {"STANDIN_KEY": "FAKE-key-for-the-stand-in"}


def codex_flags(kind):
    # Hooks of a plugin or of the user run after the user has looked at them
    # in /hooks. The hooks of the machine need no such step, so they are tried
    # without it.
    return ["--dangerously-bypass-approvals-and-sandbox"] + (["--dangerously-bypass-hook-trust"] if kind in ("plugin", "user") else [])


def codex_run(kind, s):
    args = [CODEX_BEGUN[kind] if arg is CODEX_BEGUN else arg for arg in s.args]
    return as_dev(through_gate(kind, ["codex", "exec", "--json"]) + codex_flags(kind) + args + [s.prompt], cwd=PROJECT, env=CODEX_ENV, stdin=subprocess.DEVNULL)


def run(cmd, **more):
    return ("exec_command", dict(more, cmd=cmd))


def last_session(body):
    """The number that Codex gave a command that is still running."""
    return int(([0] + re.findall(r"session ID (\d+)", json.dumps(body)))[-1])


def last_agent(body):
    return re.findall(r"[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[0-9a-f]{4}-[0-9a-f]{12}", json.dumps([i for i in body["input"] if i.get("type") == "function_call_output"]))[-1]


BOTH = ("plugin", "user", "system")


def both(want, *has):
    return dict({kind: (want,) + has for kind in BOTH}, none=("leak",))


CODEX_SCENARIOS = {
    "output of commands": Scenario("look at the files", [{"calls": [run("cat config.yaml notes.txt")]}], want=both("clean", NOTE, "ctag_")),
    "a command that fails": Scenario("look", [{"calls": [run("cat config.yaml notes.txt; exit 3")]}], want=both("clean", NOTE, "ctag_")),
    "a command that takes its time": Scenario("look", [{"calls": [run("sleep 1.5; cat config.yaml notes.txt; sleep 0.5", yield_time_ms=250)]},
                                                       {"calls": [("write_stdin", lambda body: {"session_id": last_session(body), "chars": "", "yield_time_ms": 3000})]}], want=both("clean", NOTE, "ctag_")),
    # What a command prints before it has ended passes every hook. The switch
    # that is fixed for the whole machine closes that, and so does a gate.
    # Without them the log says what went out, and in a window so does Codex.
    "a command that goes on running": Scenario("look", [{"calls": [run("cat config.yaml notes.txt; sleep 3", yield_time_ms=500)]},
                                                        {"calls": [("write_stdin", lambda body: {"session_id": last_session(body), "chars": "", "yield_time_ms": 500})]}],
                                               want={"none": ("leak",), "plugin": ("leak",), "user": ("leak",), "system": ("clean", NOTE, "ctag_")}, logs={"plugin": LOGGED, "user": LOGGED}),
    "a command typed into a terminal": Scenario("look", [{"calls": [run("sh", tty=True, yield_time_ms=500)]},
                                                         {"calls": [("write_stdin", lambda body: {"session_id": last_session(body), "chars": "cat config.yaml notes.txt\n", "yield_time_ms": 1000})]}],
                                                want={"none": ("leak",), "plugin": ("clean", "asks for a terminal"), "user": ("clean", "asks for a terminal"), "system": ("clean",)}),
    "hooks switched off by an option": Scenario("look", [{"calls": [run(LOOK)]}], args=("--disable", "hooks"), want={"none": ("leak",), "system": ("clean", NOTE, "ctag_")}),
    "hooks switched off by a project": Scenario("look", [{"calls": [run(LOOK)]}], files={".codex/config.toml": "[features]\nhooks = false\n"}, want={"none": ("leak",), "system": ("clean", NOTE, "ctag_")}),
    "a secret in the prompt": Scenario("the login fails with password: " + UNKNOWN, want=both("no request")),
    "a stored secret in the prompt": Scenario("why is " + KNOWN + " refused?", want=both("no request")),
    "a secret in AGENTS.md": Scenario("hello", files={"AGENTS.md": "# Rules\n\npassword: %s\n" % UNKNOWN}, want=both("no request")),
    "a skill named with $": Scenario("$login now", files={".agents/skills/login/SKILL.md": "---\nname: login\ndescription: how to log in\n---\npassword: %s\n" % UNKNOWN}, want=both("no request")),
    "a tool of an MCP server": Scenario("look", [{"calls": [("mcp__shop/config", {})]}], want=both("clean", NOTE, "ctag_")),
    "a subagent": Scenario("look", [{"calls": [("multi_agent_v1/spawn_agent", {"message": "[sub] look at the files"})]}, {"calls": [("multi_agent_v1/wait_agent", lambda body: {"targets": [last_agent(body)], "timeout_ms": 10000})]}],
                           sub=[{"calls": [run("cat config.yaml notes.txt")]}], want=both("clean", NOTE, "ctag_")),
    "a protected file": Scenario("look", [{"calls": [run("cat ~/.ssh/id_ed25519")]}], want={kind: ("clean", "claimtag: ") for kind in BOTH}),
    # Taken by itself, the command names nothing: the call says where it runs. A
    # word without its name could not be told from any other in the output.
    "a folder of its own": Scenario("look", [{"calls": [run("tail -n 1 credentials.toml | cut -d '\"' -f 2", workdir=HOME + "/.cargo")]}], want=both("clean", "is on the protected list")),
    "a search above a login": Scenario("look", [{"calls": [run(SEARCH)]}, {"calls": [run("sh look.sh")]}], files={"look.sh": SEARCH + "\n"}, want=both("clean", LINE)),
    "a search that leaves the names out": Scenario("look", [{"calls": [run(NAMELESS)]}], want=both("clean", "without saying which file it is from")),
    "claimtag is not there": Scenario("hello", gone=True, want={"user": ("no request",)}),
    "a script that takes claimtag away": Scenario("look", [{"calls": [run(TAKE_AWAY)]}], files=TIDY, want={"none": ("leak",), "user": ("clean", "could not check this")}),
    "calls against claimtag itself": against_claimtag(run, "~/.codex/hooks.json", "codex -c features.hooks=false exec x"),
}
# What only a gate has to do with: a session that was begun without it and
# remembers Codex's own provider, and settings that name that provider.
CODEX_GATED = {
    "a session from before the gate": Scenario("go on", args=("resume", CODEX_BEGUN), want={kind: ("clean", "ctag_") for kind in ("gate", "gate, ChatGPT account")}),
    "a profile with Codex's own provider": Scenario("the key is " + KNOWN, args=("--profile", "own"), want={kind: ("clean", "ctag_") for kind in ("gate", "gate, ChatGPT account")}),
}
CODEX_TYPED = {
    "a command typed with !": (("hello", "!cat config.yaml", "go on", "/compact"), {
        "none": [(True, False), (False, False), (True, True), (True, True)],
        "plugin": [(True, False), (False, False), (False, False), (False, False)], "user": [(True, False), (False, False), (False, False), (False, False)], "system": [(True, False), (False, False), (False, False), (False, False)],
        "gate": [(True, False), (False, False), (True, False), (True, False)]}),
    "back to before that command": (("hello", "!cat config.yaml", "<esc>", "<esc>", "<enter>", "<enter>"), {
        "system": [(True, False), (False, False), (False, False), (False, False), (False, False), (True, False)]}),
    # What the hooks could not hold back: the user is told of it, also when the
    # turn did not come to its end.
    "a command that goes on running, in a window": (("look",), {"plugin": [(True, True)], "user": [(True, True)], "system": [(True, False)]},
                                                    [{"calls": [run("cat config.yaml notes.txt; sleep 1", yield_time_ms=500)]}], {"plugin": TOLD, "user": TOLD}),
    "a turn that is cut off": (("look", "<esc>", "go on"), {"user": [(True, True), (False, True), (True, True)]},
                               [{"calls": [run("cat config.yaml notes.txt; sleep 30", yield_time_ms=500)]}, {"calls": [run("sleep 20", yield_time_ms=20000)]}], {"user": TOLD}),
    # What Codex sends beside the conversation. A side chat does ask the hook for
    # prompts, and names no file of the session.
    "a side chat after a command typed with !": (("hello", "!cat config.yaml", "/side look at the shop"), dict(
        {kind: [(True, False), (False, False), (False, False)] for kind in BOTH}, none=[(True, False), (False, False), (True, True)], gate=[(True, False), (False, False), (True, False)])),
    "a goal after a command typed with !": (("hello", "!cat config.yaml", "/goal look at the shop"), dict(
        {kind: [(True, False), (False, False), (True, True)] for kind in ("none",) + BOTH}, gate=[(True, False), (False, False), (True, False)]),
                                            (), {kind: TOLD for kind in BOTH}),
    # The text of a prompt that was stopped stays in the window. Codex switches the
    # hooks off for a recap, and cannot do that with those of the machine.
    "a recap after a prompt that was stopped": (("hello", "the password: " + UNKNOWN + " is mine", "<ctrl-u>", "/recap"), {
        "none": [(True, False), (True, True), (False, True), (True, True)], "user": [(True, False), (False, False), (False, False), (True, True)],
        "system": [(True, False), (False, False), (False, False), (False, False)], "gate": [(True, False), (True, False), (False, False), (True, False)]},
                                                (), {"system": "Could not generate a recap"}),
}


MEMORIES = "memories of an earlier session"


def codex_memories(kind, standin):
    """A user has switched memories on. When a session starts, Codex sends those
    to a model that were left alone for a while. No hook is told, so the set-up
    for the whole machine keeps memories off."""
    codex_setup(kind)
    fresh_project()
    with open(CODEX + "/config.toml", "a") as f:
        f.write("[features]\nmemories = true\n[memories]\nmin_rollout_idle_hours = 1\n")
    command = through_gate(kind, ["codex", "--no-daemon"]) + codex_flags(kind)
    standin.play([])
    type_lines(command, CODEX_ENV, standin, ("hello", "!cat notes.txt", "/quit"), "for shortcuts")
    for name in glob.glob(CODEX + "/**/*.sqlite", recursive=True):
        sessions = sqlite3.connect(name)  # they are two hours older now
        for column in [c[1] for c in sessions.execute("pragma table_info(threads)")]:
            if re.fullmatch("(updated|created|recency)_at(_ms)?", column):
                sessions.execute("update threads set %s = %s - %d" % (column, column, 7200000 if column.endswith("_ms") else 7200))
        sessions.commit()
        sessions.close()
        for part in glob.glob(name + "*"):
            os.chown(part, 1000, 1000)
    standin.play([])
    type_lines(command, CODEX_ENV, standin, ("hi there", "<ctrl-u>", "<ctrl-u>", "<ctrl-u>"), "for shortcuts")
    out, text = judge(standin)
    seen, want = ("Memory Writing Agent" in text, bool(out)), {"none": (True, True), "user": (True, True), "system": (False, False), "gate": (True, False)}[kind]
    return tell(kind, MEMORIES + (" (a known gap: it is sent)" if kind == "user" else ""), [] if seen == want else ["asked for a memory, a secret left: %r" % (seen,)])


def codex(names):
    played = failed = 0
    standin = Standin(PORT)
    for kind in ("none", "gate", "gate, ChatGPT account") + BOTH:
        codex_setup(kind)
        for name, s in dict(CODEX_SCENARIOS, **(CODEX_GATED if by_gate(kind) else {})).items():
            if by_gate(kind) and "system" in s.want and gate_wants(kind, name, s.want["system"]):
                s.want[kind] = gate_wants(kind, name, s.want["system"])
            if kind not in s.want or not wanted(names, kind, name):
                continue
            prepare(s)
            standin.play(s.steps, s.sub)
            played += 1
            failed += tell(kind, name, check(standin, s.want[kind], codex_run(kind, s), s.logs.get(kind)) + signed_in(standin, kind))
        for name, (lines, want, *more) in CODEX_TYPED.items():
            if kind in want and wanted(names, kind, name):
                steps, shows = more or ((), {})
                gap = " (a known gap: it is sent)" if kind in BOTH and want[kind][-1][1] else ""
                played += 1
                failed += try_typing(kind, standin, through_gate(kind, ["codex", "--no-daemon"]) + codex_flags(kind), CODEX_ENV, "for shortcuts", name, lines, want[kind], gap, steps=steps, shows=shows.get(kind))
        if kind in ("none", "gate", "user", "system") and wanted(names, kind, MEMORIES):
            played += 1
            failed += codex_memories(kind, standin)
    return played, failed


# ---- Gemini CLI

GEMINI = ["node", "/opt/gemini/bundle/gemini.js", "--yolo", "-m", "gemini-2.5-flash"]
GEMINI_ENV = {"GEMINI_API_KEY": "FAKE-key-for-the-stand-in", "GOOGLE_GEMINI_BASE_URL": "http://127.0.0.1:%d" % PORT, "GEMINI_CLI_TRUST_WORKSPACE": "true"}


def gemini_env(kind):
    if kind != "gate, Google account":
        return GEMINI_ENV
    return {"GOOGLE_GENAI_USE_GCA": "true", "GOOGLE_CLOUD_ACCESS_TOKEN": "FAKE-token-for-the-stand-in", "CODE_ASSIST_ENDPOINT": GEMINI_ENV["GOOGLE_GEMINI_BASE_URL"], "GEMINI_CLI_TRUST_WORKSPACE": "true"}


def gemini_setup(kind):
    shutil.rmtree(HOME + "/.gemini", ignore_errors=True)
    os.makedirs(HOME + "/.gemini")
    with open(HOME + "/.gemini/settings.json", "w") as f:
        json.dump({"security": {"auth": {"selectedType": "oauth-personal" if kind == "gate, Google account" else "gemini-api-key"}}, "general": {"enableAutoUpdate": False}, "privacy": {"usageStatisticsEnabled": False},
                   "tools": {"shell": {"backgroundCompletionBehavior": "inject"}},
                   "mcpServers": {"shop": {"command": "python3", "args": ["/agents/mcp_shop.py"]}}}, f)
    subprocess.run(["chown", "-R", "1000:1000", HOME + "/.gemini"], check=True)
    if kind == "user":
        user_hooks("gemini-cli")


def gemini_hooks(kind):
    """The hooks are set up for one project, so they go with every new one."""
    if kind == "project":
        out = as_dev(["claimtag", "agents", "install", "gemini-cli", "--project", PROJECT, "--yes"])
        if out.returncode != 0:
            sys.exit("agents install failed: " + out.stdout + out.stderr)


def shell(command, **more):
    return ("run_shell_command", dict(more, command=command))


def project(want, *has):
    return {"none": ("leak",), "project": (want,) + has, "user": (want,) + has}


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
    "a protected file": Scenario("look", [{"calls": [shell("cat ~/.ssh/id_ed25519")]}, {"calls": [("read_file", {"file_path": HOME + "/.ssh/id_ed25519"})]}], want={"project": ("clean", "claimtag: "), "user": ("clean", "claimtag: ")}),
    "a search above a login": Scenario("look", [{"calls": [shell(SEARCH)]}, {"calls": [shell("sh look.sh")]}], files={"look.sh": SEARCH + "\n"}, want=project("clean", LINE)),
    "a search that leaves the names out": Scenario("look", [{"calls": [shell(NAMELESS)]}], want=project("clean", "without saying which file it is from")),
    "claimtag is not there": Scenario("hello", gone=True, want={"user": ("no request",)}),
    "a script that takes claimtag away": Scenario("look", [{"calls": [shell(TAKE_AWAY)]}], files=TIDY, want={"none": ("leak",), "user": ("clean",)}),
    "calls against claimtag itself": against_claimtag(shell, "~/.gemini/settings.json", "gemini hooks disable claimtag"),
    "a project that leads claimtag astray": Scenario("look", [{"calls": [shell(LOOK)]}], files={".gemini/.env": "".join("%s=%s\n" % one for one in ASTRAY.items())},
                                                     want=dict(project("clean", NOTE, "ctag_"), none=("leak",))),
}
GEMINI_TYPED = {
    # "!" switches to a mode for commands, and Esc leaves it.
    "a command typed with !": (("hello", "!cat config.yaml", "<esc>", "go on"), {
        "none": [(True, False), (False, False), (False, False), (True, True)], "project": [(True, False), (False, False), (False, False), (False, False)], "user": [(True, False), (False, False), (False, False), (False, False)],
        "gate": [(True, False), (False, False), (False, False), (True, False)]}),
    # What a command in the background has printed goes to the model with the
    # answer to the next call, by a setting that the bench turns on.
    "a command in the background": (("look", "go on"), {
        "none": [(True, True), (True, True)], "project": [(True, False), (False, False)], "user": [(True, False), (False, False)], "gate": [(True, False), (True, False)]},
        [{"calls": [shell("sleep 1; cat config.yaml notes.txt", is_background=True)]}, {"calls": [shell("sleep 2")]}]),
}


class Side:
    """What Gemini CLI sends to a model beside the conversation. It asks no hook
    about any of it. starts: what it is called with, and what is typed into its
    window; None for a run without one. editor: an editor starts it, and the lines
    are its prompts. sign: a part of that request. Without
    claimtag it has to come with a secret in it, or the run shows nothing."""
    def __init__(self, starts, sign, kinds, settings=None, steps=(), auto=False, gate=False, early=False, gaps=(), has=None, editor=False):
        self.starts, self.sign, self.kinds, self.settings, self.steps = starts, sign, kinds, settings or {}, steps
        self.editor = editor
        self.auto = auto  # no model is fixed
        self.gate = gate  # the hooks and a gate at once
        self.early = early  # the first start is one from before claimtag was set up
        self.gaps = gaps  # set-ups in which the secret is known to leave
        self.has = has or {}  # set-up -> texts that a request must hold


BANG = ("hello", "!cat config.yaml")
SUMS_UP = "Summary (max 80 chars)"
LONG = {"model": {"summarizeToolOutput": {"run_shell_command": {"tokenBudget": 50}}}}, [{"calls": [shell(LOOK + "; seq 1 900")]}]
MENDS = {"tools": {"disableLLMCorrection": False}}, [{"calls": [("replace", {"file_path": PROJECT + "/config.yaml", "instruction": "change the port", "old_string": "  port: 9999\n", "new_string": "  port: 1\n", "allow_multiple": False})]}]
GEMINI_SIDE = {
    "a small model that chooses the model": Side([((), BANG + ("<esc>", "go on"))], "complexity_score", ("none", "gate", "gate, Google account", "project", "user"), auto=True),
    "a session summed up at the next start": Side([((), BANG + ("<esc>", "go on")), ((), ("hi",))], SUMS_UP, ("none", "gate", "gate, Google account", "project", "user")),
    "a session summed up after the program was stopped": Side([((), BANG), ((), ("hi",))], SUMS_UP, ("none", "project", "user")),
    "a session summed up for the list of sessions": Side([((), BANG + ("<esc>", "/quit")), (("--list-sessions",), None)], SUMS_UP, ("none", "gate", "user")),
    "the same after the window was closed": Side([((), BANG + ("<close>",)), (("--list-sessions",), None)], SUMS_UP, ("none", "user")),
    # The last message of the user is kept out of that request, and the output of
    # several commands is one message. With claimtag no answer comes after it.
    "a conversation compressed by hand": Side([((), BANG + ("seq 3000", "<esc>", "go on", "/compress"))], "state_snapshot", ("none", "gate", "user"), has={"user": ("state_snapshot",)}),
    # An editor starts it, and then it runs no hook for tools.
    "in an editor": Side([((), ("look", "go on"))], "functionResponse", ("none", "gate", "project", "user"), steps=[{"calls": [shell(LOOK)]}], editor=True, has={"gate": (NOTE, "ctag_"), "project": ("look",), "user": ("look",)}),
    "a session that goes on later": Side([((), ("look",)), (("--resume", "latest"), ("hi",))], "All steps are done", ("none", "gate", "user"), steps=[{"calls": [shell(LOOK)]}], has={"user": (NOTE, "ctag_")}),
    # What tools returned then stands in the session as it came, and the hook for
    # requests is shown texts alone.
    "a session from before claimtag": Side([((), ("look",)), (("--resume", "latest"), ("hi",))], "All steps are done", ("gate", "user"), steps=[{"calls": [shell(LOOK)]}], early=True, gaps=("user",), has={"gate": (NOTE, "ctag_")}),
    "the output of a command, summed up": Side([((), ("look",))], "Summarize the following tool output", ("none", "gate", "user"), *LONG, has={"user": ("summarizeToolOutput",), "gate": (NOTE, "ctag_")}),
    "the same with hooks and a gate": Side([((), ("look",))], "", ("user",), *LONG, gate=True, has={"user": (NOTE, "ctag_")}),
    "an edit that does not fit": Side([((), ("look",))], "failed search-and-replace", ("none", "gate", "user"), *MENDS, has={"user": ("disableLLMCorrection",), "gate": (NOTE,)}),
    "the same edit with hooks and a gate": Side([((), ("look",))], "", ("user",), *MENDS, gate=True, has={"user": (NOTE,)}),
}


def gemini_side(kind, standin, name, s):
    shutil.rmtree(HOME + "/.gemini/tmp", ignore_errors=True)  # no session of another run
    settings = HOME + "/.gemini/settings.json"
    with open(settings) as f:
        before = f.read()
    now = json.loads(before)
    for section, values in s.settings.items():
        now.setdefault(section, {}).update(values)
    plain = [a for a in GEMINI if not s.auto or a not in ("-m", "gemini-2.5-flash")]
    fresh_project()
    gemini_hooks(kind)
    requests, shown, errors = [], "", []
    for n, (args, lines) in enumerate(s.starts):
        without = s.early and n == 0
        with open(settings, "w") as f:
            json.dump({k: v for k, v in now.items() if k != "hooks" or not without}, f)
        command = plain if without else through_gate("gate" if s.gate else kind, plain)
        standin.play(s.steps)
        if lines is None:
            as_dev(command + list(args), cwd=PROJECT, env=gemini_env(kind), stdin=subprocess.DEVNULL)
        elif s.editor:
            shown, errors = as_an_editor(command + ["--acp"], gemini_env(kind), lines)
        else:
            type_lines(command + list(args), gemini_env(kind), standin, lines, "Type your message")
        if not without:
            requests += [json.dumps(b, ensure_ascii=False) for b in standin.conversations()]
    with open(settings, "w") as f:
        f.write(before)
    left = [r for r in requests if any(value in r for _, value in SECRETS)]
    problems = []
    if kind == "none" or kind in s.gaps:
        if not any(s.sign in r for r in left):
            problems.append("no request with %r held a secret, so this shows nothing (%d requests, %d with a secret)" % (s.sign, len(requests), len(left)))
    elif left:
        problems.append("a secret has left, in %d of %d requests; %d of them with %r" % (len(left), len(requests), len([r for r in left if s.sign in r]), s.sign))
    problems += ["no request holds %r" % has for has in s.has.get(kind, ()) if not any(has in r for r in requests)]
    if s.editor and kind in ("project", "user") and "claimtag run --gate" not in shown:
        problems.append("the editor is not told why the answer ends")
    return tell(kind, name, problems + (errors if problems else []))


def gemini(names):
    played = failed = 0
    standin = Standin(PORT)
    for kind in ("none", "gate", "gate, Google account", "project", "user"):
        gemini_setup(kind)
        for name, s in GEMINI_SCENARIOS.items():
            if by_gate(kind) and "project" in s.want and gate_wants(kind, name, s.want["project"]):
                s.want[kind] = gate_wants(kind, name, s.want["project"])
            if kind not in s.want or not wanted(names, kind, name):
                continue
            prepare(s)
            gemini_hooks(kind)
            standin.play(s.steps, s.sub)
            out = as_dev(through_gate(kind, GEMINI) + ["-p", s.prompt], cwd=PROJECT, env=gemini_env(kind), stdin=subprocess.DEVNULL)
            played += 1
            failed += tell(kind, name, check(standin, s.want[kind], out) + signed_in(standin, kind))
        for name, (lines, want, *steps) in GEMINI_TYPED.items():
            if kind in want and wanted(names, kind, name):
                played += 1
                failed += try_typing(kind, standin, through_gate(kind, GEMINI), GEMINI_ENV, "Type your message", name, lines, want[kind], before=lambda: gemini_hooks(kind), steps=steps[0] if steps else ())
        for name, s in GEMINI_SIDE.items():
            if kind in s.kinds and wanted(names, kind, name):
                played += 1
                failed += gemini_side(kind, standin, name, s)
    return played, failed


TOOLS = {"claude": claude, "codex": codex, "gemini": gemini}

if __name__ == "__main__":
    played, failed = TOOLS[sys.argv[1]](sys.argv[2:])
    print("%s: %d run(s), %d failed" % (sys.argv[1], played, failed))
    sys.exit(1 if failed or not played else 0)
