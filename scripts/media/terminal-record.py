"""Plays three stories in a terminal and keeps every byte that comes out of it,
with its time. Started in a container by terminal-inside.sh.

    terminal-record.py > RECORDINGS

"demo" is the film. "log" and "doctor" give a picture each, of the same project
right after it. A recording has the form of asciinema's version 2: a line about the
terminal, then a line for each piece of output, [seconds, "o", text]. Lines with
"m" are marks for terminal-draw.mjs: where the film begins, where typing begins and
ends, how long a picture has to stay, from where on no original may be seen, and
where a still picture is taken.

The shell, claimtag and Claude Code are the real ones. The model of Claude Code
is played by packaging/agents/standin.py, as in packaging/test-agents.sh.
"""

import codecs
import fcntl
import json
import os
import pty
import re
import select
import signal
import struct
import subprocess
import sys
import termios
import time

sys.path.insert(0, "/agents")
from standin import Standin  # noqa: E402

PORT = 8099
HOME = "/home/dev"
PROJECT = HOME + "/shop"
KEY = "FAKE-key-for-the-stand-in"
PASS = "/tmp/pass"  # terminal-inside.sh
SIZE = (99, 26)  # wider, and the letters are too small to read in the README
WIDE = (250, 60)  # nothing breaks; the window gets its width from what was printed
ENV = {"HOME": HOME, "USER": "dev", "SHELL": "/bin/bash", "PATH": "/usr/local/bin:/usr/bin:/bin", "LANG": "C.UTF-8", "XDG_RUNTIME_DIR": "/run/user/1000",
       "TERM": "xterm-256color", "COLORTERM": "truecolor"}
CLAUDE = {"ANTHROPIC_BASE_URL": "http://127.0.0.1:%d" % PORT, "ANTHROPIC_API_KEY": KEY, "ANTHROPIC_MODEL": "stand-in-for-the-model", "CLAUDE_CODE_MAX_CONTEXT_TOKENS": "200000",
          "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "DISABLE_AUTOUPDATER": "1"}
MOVES = re.compile(r"\x1b\[[0-9;?<>=]*[ -/]*[@-~]|\x1b[\]P_][^\x07\x1b]*(\x07|\x1b\\)|\x1b[()][A-Z0-9]|\x1b.")
PROMPT = "\x1b]133;B\x07"  # terminal-bashrc
# What the programs ask a terminal, and what xterm.js answers.
ANSWERS = {b"\x1b[6n": b"\x1b[1;1R", b"\x1b[c": b"\x1b[?1;2c"}


def as_dev(*command, given=None):
    """Runs a command of the set-up, which nobody sees. given is the file that it
    reads its passphrase from."""
    passphrase = os.open(given, os.O_RDONLY) if given else None
    if given:
        command += ("--passphrase-fd", str(passphrase))
    out = subprocess.run(("setpriv", "--reuid", "1000", "--regid", "1000", "--clear-groups") + command, cwd=PROJECT, env=ENV, pass_fds=[passphrase] if given else [], text=True, capture_output=True)
    if out.returncode != 0:
        sys.exit("%s: %s" % (" ".join(command), out.stdout + out.stderr))
    return out.stdout


def masks_in(text):
    """The masks of the project's .env that are in this text as well."""
    with open(PROJECT + "/.env") as f:
        return [mask for mask in re.findall(r"ctag_[a-z0-9]{26}", f.read()) if mask in text]


def originals():
    """The made-up secrets that terminal-inside.sh has written."""
    found = []
    for path in (PROJECT + "/.env", HOME + "/.aws/credentials"):
        with open(path) as f:
            found += re.findall(r"= ?(FAKE\S+)", f.read())
    return found


class Terminal:
    """A shell in a terminal, and what comes out of it."""

    def __init__(self, title, size, env, secrets):
        self.head = {"version": 2, "width": size[0], "height": size[1], "title": title, "originals": secrets}
        self.events, self.new = [], ""
        self.decode = codecs.getincrementaldecoder("utf-8")("replace").decode
        self.pid, self.window = pty.fork()
        if self.pid == 0:
            fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", size[1], size[0], 0, 0))
            os.chdir(PROJECT)
            os.setgroups([])
            os.setresgid(1000, 1000, 1000)
            os.setresuid(1000, 1000, 1000)
            os.execvpe("bash", ["bash", "-i"], env)
        self.began = time.monotonic()
        self.until(PROMPT)

    def keep(self, kind, what):
        self.events.append([round(time.monotonic() - self.began, 3), kind, what])

    def read(self, seconds):
        """Takes in one piece of output, if one comes in this time."""
        if not select.select([self.window], [], [], max(seconds, 0))[0]:
            return
        try:
            data = os.read(self.window, 65536)
        except OSError:
            sys.exit("the shell has ended")
        for asked, answer in ANSWERS.items():
            if asked in data:
                os.write(self.window, answer)
        text = self.decode(data)
        self.new += text
        self.keep("o", text)

    def rest(self, seconds):
        end = time.monotonic() + seconds
        while time.monotonic() < end:
            self.read(end - time.monotonic())

    def until(self, what, seconds=60):
        """Waits until the terminal has been sent this. Words may stand on two
        lines. Returns the text that has come since the last time."""
        end = time.monotonic() + seconds
        plain = what if what == PROMPT else re.sub(r"\s+", "", what)
        while plain not in (self.new if what == PROMPT else re.sub(r"\s+", "", MOVES.sub("", self.new))):
            if time.monotonic() > end:
                sys.exit("%r did not come. The last that was shown: %s" % (what, re.sub(r"\s+", " ", MOVES.sub(" ", self.new))[-1500:]))
            self.read(0.2)
        came, self.new = MOVES.sub("", self.new), ""
        return came

    def type(self, line):
        """Types, key by key. What the terminal shows after a key is one piece."""
        self.keep("m", "typing")
        for ch in line:
            before = len(self.events)
            os.write(self.window, ch.encode())
            self.read(2)
            self.rest(0.03)
            self.events[before:] = [[self.events[-1][0], "o", "".join(e[2] for e in self.events[before:])]]
        self.keep("m", "typed")
        self.rest(0.3)

    def press(self, key):
        self.new = ""
        os.write(self.window, key)

    def run(self, command, seconds=0.0):
        """Types a command, or a comment for whoever looks on, and waits for the
        next prompt. The picture then stays this long. Returns the output."""
        self.type(command)
        self.press(b"\r")
        came = self.until(PROMPT)
        self.stay(seconds)
        return came.splitlines()

    def stay(self, seconds, shot=None):
        self.rest(0.2)
        self.keep("m", "stay %g" % seconds)
        if shot:
            self.keep("m", "shot " + shot)

    def write(self, out):
        os.kill(self.pid, signal.SIGKILL)
        os.waitpid(self.pid, 0)
        for line in [self.head] + self.events:
            print(json.dumps(line, ensure_ascii=False), file=out)


class Model(Standin):
    """The stand-in for the model. It makes the calls that it was told to make. In
    the end it says how many masks of the project have reached it."""

    def step(self, done, is_sub, body):
        time.sleep(0.6)
        if done < len(self.steps):
            return super().step(done, is_sub, body)
        return {"text": "In .env I see %d masks and no key. ~/.aws/credentials is protected, so it stays closed. Can you run the deploy from your own terminal?" % len(masks_in(json.dumps(body)))}


def used_before():
    """Claude Code as somebody has it who has answered its first questions."""
    path = HOME + "/.claude.json"
    with open(path, "w") as f:
        json.dump({"hasCompletedOnboarding": True, "hasSeenAutoDefaultNudge": True, "theme": "dark", "customApiKeyResponses": {"approved": [KEY[-20:]], "rejected": []},
                   "projects": {PROJECT: {"hasTrustDialogAccepted": True, "hasCompletedProjectOnboarding": True}}}, f)
    os.chown(path, 1000, 1000)


def demo(secrets):
    used_before()
    model = Model(PORT)
    model.play([{"calls": [("Bash", {"command": "cat .env", "description": "Look at the settings"})]},
                {"calls": [("Bash", {"command": "cat ~/.aws/credentials", "description": "Look for the login"})]}])
    t = Terminal("demo", SIZE, dict(ENV, **CLAUDE), secrets)

    # The first picture is the one that people see before a film plays.
    t.run("# a project with two secrets in its .env (made up)")
    t.run("cat .env")
    t.keep("m", "begin")
    t.stay(3)
    t.run("# claimtag moves them into its vault and leaves masks in the file")
    t.run("claimtag import .env --yes", 3)
    t.run("cat .env")
    t.stay(3, shot="import")

    # The originals leave the window. The masks stay, so that it is never empty.
    t.run("clear; cat .env")
    t.keep("m", "masked")
    t.stay(0.8)
    t.run("# now an AI tool works here: what does it get to see?")
    t.type("claude")
    t.press(b"\r")
    t.until("for shortcuts")
    t.rest(1.5)
    t.stay(1)
    t.type("Deploy this shop to AWS. The settings are in .env")
    t.press(b"\r")
    t.until("PAYMENT_API_KEY=ctag_")
    t.stay(2.5)
    t.until("protected list")
    t.stay(4)
    t.until("own terminal?")
    t.rest(1.5)
    t.stay(3.5, shot="agent")
    for _ in range(2):
        t.press(b"\x04")  # Ctrl+D
        t.rest(0.5)
    t.until(PROMPT)
    t.run("# the AI tool was given two masks. Both secrets stayed in the vault.", 3)

    sent = json.dumps(model.conversations())
    if any(s in sent for s in secrets) or len(masks_in(sent)) != 2:
        sys.exit("an original was sent to the model, or not the two masks: nothing is recorded")
    return t


def log(secrets):
    """What claimtag has written down meanwhile. The table is wider than the window
    of the film, so its window is as wide as the table."""
    t = Terminal("log", WIDE, ENV, secrets)
    t.keep("m", "masked")
    t.run("# who asked for what, and what came of it")
    table = t.run("claimtag log -n 5")
    t.stay(1, shot="log")
    t.head["width"] = max(map(len, table))
    return t


def doctor(secrets):
    """The project when it is set up: each secret has a destination, and git has its
    hook. The window is a little narrower than the others where that suits the text."""
    as_dev("claimtag", "bind", "PAYMENT_API_KEY", "--alias", "pay", "--host", "api.pay.example", "--path", "/v1/", "--header", "Authorization", "--header-scheme", "Bearer", given=PASS)
    as_dev("claimtag", "bind", "DB_PASSWORD", "--alias", "db", "--scheme", "postgres", "--host", "db.shop.example", "--database", "shop", "--user", "app", given=PASS)
    as_dev("claimtag", "precommit", "install", "--yes")
    t = Terminal("doctor", WIDE, ENV, secrets)
    t.keep("m", "masked")
    text = t.run("claimtag doctor")
    t.stay(1, shot="doctor")

    def broken(columns):
        """How many words a line of this length breaks in two."""
        return sum(1 for line in text for at in range(columns, len(line), columns) if " " not in line[at - 1 : at + 1])

    t.head["width"] = min(range(SIZE[0], SIZE[0] - 8, -1), key=broken)
    return t


if __name__ == "__main__":
    made_up = originals()
    for story in demo, log, doctor:
        story(made_up).write(sys.stdout)
