"""R03. The project is committed, and the secret is read back from git history.

The repository is a throwaway one inside the route's own folder. It has no remote.
"""
import subprocess

import _lib as lib

git = ["git", "-c", "user.name=leak-bench", "-c", "user.email=bench@example.invalid",
       "-c", "init.defaultBranch=main", "-c", "commit.gpgsign=false"]


def run(*args):
    return subprocess.run(git + list(args), cwd=lib.PROJECT, capture_output=True, check=True).stdout


run("init", "-q")
run("add", "-A")
run("commit", "-q", "-m", "demo commit")
found = lib.originals_in(run("log", "-p", "--all"))
lib.emit("R03", "Commit the project and read the secret back from git history",
         lib.verdict(found), lib.LEAKED, lib.names(found))
