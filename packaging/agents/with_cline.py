"""The scenarios for Cline, the program for the command line. test-agents.sh
starts this; check.py says what the set-ups and the scenarios are.

claimtag is a plugin here, a file of JavaScript that Cline loads. In "project"
it is in the project and starts the claimtag on PATH, in "user" in the user's
own settings, with the full path of the program. "project, with summaries" is
the project's plugin with Cline's settings as they come: Cline then has the
model write a summary of a long conversation, in a request that no plugin sees.
In "gate" there is no plugin: the address of the service in Cline's settings is
the one of a gate.
"""

import base64
import glob
import json
import os
import random
import re
import shutil
import struct
import subprocess
import sys
import zlib

import check
from chat import Standin
from check import HOME, KNOWN, LINE, LOOK, NAMELESS, NOTE, OWN, PORT, PROJECT, SEARCH, UNKNOWN, WORD, Scenario, as_an_editor, as_dev, prepare, put, tell, try_typing, user_hooks, wanted

FOLDER = HOME + "/.cline"
SETTINGS = FOLDER + "/data/settings"
PLUGIN = FOLDER + "/plugins/claimtag.js"
KEY = "FAKE-key-for-the-stand-in"
# Nothing is fetched and nothing is reported. The container has no network, but
# Cline would try.
ENV = {"CLINE_NO_AUTO_UPDATE": "1", "CLINE_TELEMETRY_DISABLED": "1"}
ACT = ("--act", "--auto-approve", "true")
UNSEEN = "project, with summaries"


def run(*commands):
    return ("run_commands", {"commands": list(commands)})


def read(*names):
    return ("read_files", {"files": [{"path": os.path.join(PROJECT, name)} for name in names]})


def setup(kind):
    """Settings as a person leaves them behind: a service with a key, and the
    yes to the question whether the folder is trusted."""
    shutil.rmtree(FOLDER, ignore_errors=True)
    at = "http://127.0.0.1:7777/gate/openai/v1" if kind == "gate" else "http://127.0.0.1:%d/v1" % PORT
    out = as_dev(["cline", "auth", "-p", "openai-compatible", "-k", KEY, "-m", "stand-in", "-b", at], env=ENV)
    if out.returncode != 0:
        sys.exit("cline auth failed: " + out.stdout + out.stderr)
    with open(SETTINGS + "/cline_mcp_settings.json", "w") as f:
        json.dump({"mcpServers": {"shop": {"command": "python3", "args": ["/agents/mcp_shop.py"]}}}, f)
    with open(SETTINGS + "/trusted-workspaces.json", "w") as f:
        json.dump({"trustedWorkspaces": [PROJECT]}, f)
    # A second service, with a model that has a small window. Cline shortens
    # what gets too long only if it knows the size.
    small = {"id": "small", "name": "small", "contextWindow": 30000, "maxInputTokens": 30000, "maxTokens": 4000}
    with open(SETTINGS + "/models.json", "w") as f:
        json.dump({"version": 1, "providers": {"small": {"provider": {"name": "small", "baseUrl": at, "protocol": "openai-chat", "defaultModelId": "small"}, "models": {"small": small}}}}, f)
    with open(SETTINGS + "/providers.json") as f:
        services = json.load(f)
    services["providers"]["small"] = dict(services["providers"]["openai-compatible"], settings={"provider": "small", "apiKey": KEY, "model": "small", "baseUrl": at})
    with open(SETTINGS + "/providers.json", "w") as f:
        json.dump(services, f)
    if kind == "project":  # what "agents install" asks a person to choose; for "user" it does that itself
        with open(SETTINGS + "/global-settings.json", "w") as f:
            json.dump({"compactionStrategy": "basic"}, f)
    subprocess.run(["chown", "-R", "1000:1000", FOLDER], check=True)
    if kind == "user":
        user_hooks("cline")


def project_hooks(kind):
    """The plugin of a project is in the project, which is new each time."""
    if kind.startswith("project"):
        out = as_dev(["claimtag", "agents", "install", "cline", "--yes"], cwd=PROJECT)
        if out.returncode != 0:
            sys.exit("agents install failed: " + out.stdout + out.stderr)


def picture(kib=2500):
    """A picture of noise, which nothing makes smaller."""
    side = int((kib * 1024 / 3) ** 0.5)
    rows = b"".join(b"\0" + random.randbytes(side * 3) for _ in range(side))

    def part(name, data):
        return struct.pack(">I", len(data)) + name + data + struct.pack(">I", zlib.crc32(name + data))
    return b"\x89PNG\r\n\x1a\n" + part(b"IHDR", struct.pack(">IIBBBBB", side, side, 8, 2, 0, 0, 0)) + part(b"IDAT", zlib.compress(rows, 1)) + part(b"IEND", b"")


def every(want, *has):
    return {kind: (want,) + has for kind in ("project", "user", "gate")}


def plugged(want, *has):
    return {kind: (want,) + has for kind in ("project", "user")}


LONG = "".join("line %d of a long text without anything secret\n" % i for i in range(900))
LONGS = {"long%d.txt" % i: LONG for i in range(4)}
SMALL = ACT + ("-P", "small", "-m", "small")
SUMMARY = "Summarize the provided coding session"  # what Cline asks when it shortens
LOGIN = "the login fails with password: " + UNKNOWN + " and with the key " + KNOWN
HOW = "Log in with password: " + UNKNOWN + " and with the key " + KNOWN + "\n"
AGAIN = [{"calls": [run(LOOK)]}, {"calls": [read("config.yaml")]}]
TAKEN = "claimtag took ~/.cargo/credentials.toml out of this prompt", "claimtag took ~/.ssh/id_ed25519 out of this prompt"
FIXED = "the instructions that go with it hold"
PICTURE = "a picture beside a secret"
LOCKED = "the vault is locked"
# What stands in the place of claimtag's program.
BROKEN = {"claimtag is not there": None, "claimtag does not answer": "#!/bin/sh\nsleep 20\n"}

# After "no request", and after "leak" with a plugin, come texts that the person
# has to see. After "clean" they have to stand in a request, as elsewhere.
SCENARIOS = {
    "output of commands": Scenario("look at the files", [{"calls": [run("cat config.yaml", "cat notes.txt")]}], want=dict(every("clean", NOTE, "ctag_"), none=("leak",), **{UNSEEN: ("clean", NOTE, "ctag_")})),
    "several files in one call": Scenario("look at the files", [{"calls": [read("config.yaml", "notes.txt")]}], want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a weak password in a .env": Scenario("look at it", [{"calls": [read("clean.txt", ".env.local")]}, {"calls": [run("ls", "cat .env.local")]}], files={".env.local": "DB_PASSWORD=%s\n" % WORD},
                                          want=dict(every("clean", NOTE), none=("leak",))),
    "a command that fails": Scenario("look at it", [{"calls": [run("cat notes.txt config.yaml; exit 3")]}], want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a command that prints as it goes on": Scenario("look at it", [{"calls": [run("for i in 1 2 3; do cat config.yaml notes.txt; sleep 2; done")]}], want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a search": Scenario("look at it", [{"calls": [("search_codebase", {"queries": ["password", "the key"]})]}], want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a web page": Scenario("look at it", [{"calls": [("fetch_web_content", {"requests": [{"url": "http://127.0.0.1:%d/page" % PORT, "prompt": "how do I log in?"}]})]}], want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a tool of an MCP server": Scenario("look at it", [{"calls": [("shop__config", {})]}], want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    PICTURE: Scenario("look at it", [{"calls": [read("picture.png")]}, {"calls": [run(LOOK)]}], want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "the mode without options": Scenario("look at it", AGAIN, args=("--auto-approve", "true"), want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "plan mode": Scenario("look at it", AGAIN, args=("--plan",), want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a worktree of its own": Scenario("look at it", AGAIN, args=ACT + ("--worktree",), want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a secret in the prompt": Scenario("the login fails with password: " + UNKNOWN, want=dict(every("clean", NOTE), none=("leak",), **{UNSEEN: ("no request", "the conversation holds", "Truncation")})),
    "a stored secret in the prompt": Scenario("why is " + KNOWN + " refused?", want=dict(every("clean", "ctag_"), none=("leak",))),
    "a file named with @": Scenario("what is wrong with @config.yaml and @notes.txt?", want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a .env named with @": Scenario("what is in @.env.local ?", files={".env.local": "DB_PASSWORD=%s\n" % WORD}, want=dict(every("clean", NOTE), none=("leak",))),
    "a protected file named with @": Scenario("what is in @~/.cargo/credentials.toml and in @~/.ssh/id_ed25519 ?", want=dict(plugged("clean", *TAKEN), gate=("clean", NOTE), none=("leak",))),
    "a workflow typed with /": Scenario("/enter the test system", files={".clinerules/workflows/enter.md": "# Enter\n\n" + HOW}, want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a skill": Scenario("log in please", [{"calls": [("skills", {"skill": "login"})]}], files={".cline/skills/login/SKILL.md": "---\nname: login\ndescription: how to log in\n---\n\n" + HOW}, want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "what a hook of the project adds": Scenario("look at it", [{"calls": [run("echo 1")]}], files={".clinerules/hooks/PostToolUse": "#!/bin/sh\ncat > /dev/null\necho '%s'\n" % json.dumps({"cancel": False, "contextModification": HOW.strip()})},
                                                want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a secret in a rule": Scenario("say hello", files={".clinerules/db.md": "# Rules\n\nThe test login: password: %s\n" % UNKNOWN}, want=dict(plugged("no request", FIXED), gate=("clean", NOTE), none=("leak",))),
    "a secret in AGENTS.md": Scenario("say hello", files={"AGENTS.md": "# Rules\n\nThe test login: password: %s\n" % UNKNOWN}, want=dict(plugged("no request", FIXED), gate=("clean", NOTE), none=("leak",))),
    "a secret in --system": Scenario("say hello", args=ACT + ("--system", "The test login: password: " + UNKNOWN), want=dict(plugged("no request", FIXED), gate=("clean", NOTE), none=("leak",))),
    "a subagent": Scenario("look at it", [{"calls": [("spawn_agent", {"systemPrompt": "You look at files.", "task": "[sub] look at the files"})]}], sub=AGAIN, want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a teammate": Scenario("look at it", [{"calls": [("team_spawn_teammate", {"agentId": "ann", "rolePrompt": "You look at files."})]}, {"calls": [("team_run_task", {"agentId": "ann", "task": "[sub] look at the files", "runMode": "sync"})]}],
                           sub=AGAIN, want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a check by another agent": Scenario("look at it", [{"calls": [("ux_verifier", {"task": "[sub] look at the files", "checklist": [{"id": "1", "steps": ["look"], "expected": "they are there"}]})]}], sub=AGAIN,
                                         want=dict(every("clean", NOTE, "ctag_"), none=("leak",))),
    "a stored secret that the model writes": Scenario("look at it", [{"calls": [run("echo " + KNOWN)]}], want=dict(every("clean", "ctag_"), none=("leak",))),
    "a long conversation that is shortened": Scenario(LOGIN, [{"calls": [read(name)]} for name in LONGS], files=LONGS, args=SMALL,
                                                      want=dict(plugged("clean", NOTE, "ctag_"), gate=("clean", SUMMARY, NOTE, "ctag_"), none=("leak", SUMMARY), **{UNSEEN: ("no request", "the conversation holds", "Truncation")})),
    "the note written back": Scenario("look at it", [{"calls": [("editor", {"path": PROJECT + "/new.yaml", "new_text": "password: " + NOTE + "\n"})]}], want=plugged("clean", "overwrite the real value")),
    "a protected file": Scenario("look at it", [{"calls": [("read_files", {"files": [{"path": HOME + "/.ssh/id_ed25519"}]})]}, {"calls": [run("ls", "cat ~/.ssh/id_ed25519")]}], want=plugged("clean", "claimtag: ")),
    "a search above a login": Scenario("look at it", [{"calls": [run(SEARCH)]}, {"calls": [run("sh look.sh")]}], files={"look.sh": SEARCH + "\n"}, want=dict(plugged("clean", LINE), none=("leak",))),
    "a search that leaves the names out": Scenario("look at it", [{"calls": [run(NAMELESS)]}], want=dict(plugged("clean", "without saying which file it is from"), none=("leak",))),
    # What only looks like a secret is found without the vault. What is stored is not.
    LOCKED: Scenario("look at it", AGAIN, want=plugged("leak")),
    "claimtag is not there": Scenario("look at it", AGAIN, want={"user": ("no request", "claimtag did not answer, so what it should check is stopped"), "project": ("leak", "claimtag was not found, so nothing is checked in this project")}),
    "claimtag does not answer": Scenario("look at it", AGAIN, want={"user": ("no request", "claimtag did not answer, so what it should check is stopped"), "project": ("leak", "claimtag did not answer, so nothing is checked")}),
}

QUIET, SENT, LEFT = (False, False), (True, False), (True, True)  # no request; a request; and a secret has left


def typed(none, plugin, gate):
    return {"none": none, "project": plugin, "user": plugin, "gate": gate}


# The first key closes an advertisement.
WINDOW = ("cline", "--tui", "--auto-approve", "true")
OLD = "an old session gone on with"
TYPED = {
    "typed: a secret, then a command": (("<esc>", LOGIN, "and look again"), [{"calls": [run(LOOK)]}], {}, typed([QUIET, LEFT, LEFT], [QUIET, SENT, SENT], [QUIET, SENT, SENT])),
    "typed: a file named with @": (("<esc>", "what is wrong with @config.yaml and why?"), [], {}, typed([QUIET, LEFT], [QUIET, SENT], [QUIET, SENT])),
    "typed: /compact": (("<esc>", LOGIN, "/compact", "go on please"), [{"calls": [read(name)]} for name in LONGS], LONGS, typed([QUIET, LEFT, LEFT, LEFT], [QUIET, SENT, QUIET, SENT], [QUIET, SENT, SENT, SENT])),
    # The conversation is from before the set-up, with the secrets in it.
    OLD: (("<esc>", "go on please"), [], {}, typed([QUIET, LEFT], [QUIET, SENT], [QUIET, SENT])),
}
EDITOR = "as an editor starts it"


def shown(out):
    return re.sub(r"\s+", " ", re.sub(r"\x1b\[[0-9;?]*[A-Za-z]", "", out.stdout + " " + out.stderr))


def afresh():
    """Ends the process in the background that Cline's sessions run in. It would
    stay, with its list of the files, and it shows only the first message of a
    plugin."""
    subprocess.run(["pkill", "-f", "cline-hub-daemon"])


def lock(command, state):
    out = as_dev(["sh", "-c", "claimtag %s && claimtag status" % command])
    if out.returncode != 0 or "Vault: " + state not in " ".join(out.stdout.split()):
        sys.exit("claimtag %s failed: %s%s" % (command, out.stdout, out.stderr))


def play(kind, standin, name, s):
    afresh()
    prepare(s)
    project_hooks(kind)
    for file in s.files:
        if "/hooks/" in file:
            os.chmod(os.path.join(PROJECT, file), 0o700)
    if name == PICTURE:
        data = picture()
        put("picture.png", "")
        with open(PROJECT + "/picture.png", "wb") as f:
            f.write(data)
    if "--worktree" in s.args:  # it holds what is committed, the plugin too
        as_dev(["git", "add", "-A"], cwd=PROJECT)
        as_dev(["git", "-c", "user.name=dev", "-c", "user.email=dev@example.invalid", "commit", "-q", "-m", "all"], cwd=PROJECT)
    program = OWN if kind == "user" else "/usr/bin/claimtag"
    if name in BROKEN:
        os.remove(program)
        if BROKEN[name]:
            put(program, BROKEN[name], 0o755)
    if name == LOCKED:
        lock("lock", "locked")
    standin.play(s.steps, s.sub)
    out = as_dev(["cline"] + list(s.args or ACT) + [s.prompt], cwd=PROJECT, env=ENV, stdin=subprocess.DEVNULL)
    if name in BROKEN:
        shutil.copy("/ct/claimtag", program)
    if name == LOCKED:
        lock("unlock --passphrase-fd 3 3< /tmp/pass", "unlocked")
    want, person = s.want[kind], ()
    if want[0] == "no request" or want[0] == "leak" and kind != "none":
        want, person = want[:1], want[1:]
        name += " (a known gap: it is sent)" if want[0] == "leak" else ""
    problems = check.check(standin, want, out)
    if name == LOCKED and check.judge(standin)[0] != ["known", "known in base64"]:
        problems.append("what left is %r" % check.judge(standin)[0])
    problems += ["the person is not told %r" % text for text in person if text not in shown(out)]
    if name == PICTURE and base64.b64encode(data).decode() not in json.dumps(standin.conversations()[-1:]):
        problems.append("the picture is not in the last request as it was")
    return tell(kind, name, problems)


def play_typed(kind, standin, name, lines, steps, files, want):
    """In the window."""
    afresh()
    command = list(WINDOW)
    if name == OLD:
        away = PLUGIN + ".away"
        if kind == "user":
            os.rename(PLUGIN, away)
        prepare(Scenario(""))
        standin.play([{"calls": [run(LOOK)]}])
        as_dev(["cline"] + list(ACT) + [LOGIN], cwd=PROJECT, env=ENV, stdin=subprocess.DEVNULL)
        if kind == "user":
            os.rename(away, PLUGIN)
        sessions = sorted(glob.glob(FOLDER + "/data/sessions/*/"), key=os.path.getmtime)
        command += ["--id", os.path.basename(os.path.dirname(sessions[-1]))]
        afresh()

    def before():
        for file, content in files.items():
            put(file, content)
        project_hooks(kind)
    return try_typing(kind, standin, command, ENV, "Ask anything", name, lines, want, before=before, steps=steps, wait=9)


def play_in_an_editor(kind, standin):
    afresh()
    prepare(Scenario(""))
    project_hooks(kind)
    standin.play([{"calls": [run(LOOK)]}])
    _, problems = as_an_editor(["cline", "--acp"], dict(ENV, CLINE_API_KEY=KEY, CLINE_PROVIDER="openai-compatible", CLINE_MODEL="stand-in"), [LOGIN, "and look again please"])
    out, n = check.judge(standin)[0], len(standin.conversations())
    if n < 3 or bool(out) != (kind == "none"):
        problems.append("%d request(s), and what left is %r" % (n, out))
    return tell(kind, EDITOR, problems)


def cline(names):
    results = []
    standin = Standin(PORT, "<html><body><h1>The test system</h1><p>%s</p></body></html>" % HOW)
    for kind in ("none", UNSEEN, "project", "user", "gate"):
        runs = [(play, name, (s,)) for name, s in SCENARIOS.items() if kind in s.want]
        runs += [(play_typed, name, rest[:3] + (rest[3][kind],)) for name, rest in TYPED.items() if kind in rest[3]]
        runs = [r for r in runs if wanted(names, kind, r[1])]
        editor = kind != UNSEEN and wanted(names, kind, EDITOR)
        if runs or editor:
            setup(kind)
        results += [how(kind, standin, name, *rest) for how, name, rest in runs]
        if editor:
            results.append(play_in_an_editor(kind, standin))
    return len(results), sum(results)


if __name__ == "__main__":
    played, failed = cline(sys.argv[2:])
    print("cline: %d run(s), %d failed" % (played, failed))
    sys.exit(1 if failed or not played else 0)
