# Version control

A secret in a commit that has left your machine is a secret to change at its provider: taking it out of the history afterwards does not reach the copies. So the checks here stand before a commit is recorded and before a push is sent.

    claimtag precommit install      # git or Mercurial: shows every line, asks, then writes the hooks
    claimtag precommit status
    claimtag precommit uninstall    # takes claimtag's lines out, and leaves the rest of a hook as it was

## What stops where

| System | On your side | On a server you run |
| --- | --- | --- |
| git | Three hooks: the files of a commit, its message, and everything a push sends | `claimtag scan --received` in a pre-receive hook |
| Git LFS | The same hooks: the file behind a pointer is read | No: a server is sent the pointer with the push, and the file on another way |
| Mercurial | One hook: the files and the message of a commit, which is taken back | Not built |
| Subversion | `claimtag scan --changed` by hand; the `svn` command has no hooks on your side. TortoiseSVN has, see below | `packaging/vcs/svn-pre-commit` |
| Jujutsu (`jj`) | By hand: `claimtag scan --commits` before `jj git push`, in a repository that has a `.git` folder. `jj` runs no git hooks | As for git |
| Fossil, Perforce, Bazaar and others | By hand: `claimtag scan FILE...` or `claimtag scan --project` | Not built |

Each check looks for the same three things:

- an original the vault knows, in clear and in the usual encodings. This needs an unlocked vault, and it is the only one of the three that is certain;
- a string with the shape of a well-known key;
- a value in a place made for a secret: under a name such as `DB_PASSWORD` or `apiKey`, in the login of an address, after the password option of a command. `DETECTION.md` lists the rules and what they miss.

What was found is named by its file, line and kind. The secret itself is never printed.

## git

| Hook | What it checks | Why it is there |
| --- | --- | --- |
| `pre-commit` | The staged content of every file that was added or changed, whatever its size | The usual case |
| `commit-msg` | The message. What `git commit -v` shows below its cut line is not part of it | An error text pasted into a message, with a token in it |
| `pre-push` | Every version of a file, and every message, in the commits that the other side does not have yet | A commit made with `--no-verify`, by a program that runs no hooks, during a rebase, or before the hooks were there. It also finds what one commit added and the next took out: no file holds it any more, and the push would still send it |

`--hooks pre-commit,pre-push` installs only those named. A hook file that is there keeps its lines: claimtag's go in after the first one. What git writes to a push hook is handed on to the lines that follow, so the hook of Git LFS works as before. A hook in another language is left alone, and the command prints the line to add by hand. `core.hooksPath` is followed.

A push check stops by itself after 20,000 versions of files or 1 GiB, and stops the push with it. For the first push of an old repository:

    CLAIMTAG_NO_SCAN_LIMIT=1 git push

With the [pre-commit framework](https://pre-commit.com) use the hooks `claimtag-scan` and `claimtag-message` from this repository, and `claimtag precommit install --hooks pre-push` for the push. The framework writes its own hook files; when it writes a push hook too, install claimtag's after it.

### The commits that are there already

    claimtag scan --commits                 # everything a branch, a tag or a stash leads to
    claimtag scan --commits v1.0..main      # a part of it
    claimtag scan --changed                 # not commits: the files the next commit would hold

If this finds a real secret in a repository that others can read, or that was ever pushed: **change it at its provider first.** Then store the new one with `claimtag add`. Rewriting the history is for tidiness; it does not make the old secret safe again.

### A server you run

A pre-receive hook sees every push, also from a machine without claimtag:

    #!/bin/sh
    PATH=/usr/local/bin:/usr/bin:/bin
    exec claimtag scan --received >&2

A server needs no vault for this, and should have none: one more machine that knows the secrets is one more to steal them from. Without a vault the check goes by shapes and names, and says so.

This works where you can place a hook: a plain git server, GitLab Self-Managed, GitHub Enterprise Server. GitHub's documentation gives all pre-receive hooks of one push five seconds together, so a large push can fail there for its time alone. On github.com and gitlab.com you cannot place one. There, GitHub's own push protection stops keys of providers it knows, and lets whoever pushes past it after giving a reason, unless the owner of the repository has set that otherwise.

## Mercurial

`claimtag precommit install` adds a `pretxncommit` hook to the repository's `.hg/hgrc`. It runs when the commit exists and can still be taken back. Only then is it certain what a commit holds: `hg commit FILE` and `hg commit --interactive` record less than what has changed on disk.

There is no check of `hg push`. A commit that was made around the hook, with `--config hooks.pretxncommit.claimtag=`, is not seen again.

## Subversion

A commit goes straight to the server, so the server's hook is the one that everybody passes:

    cp packaging/vcs/svn-pre-commit REPOSITORY/hooks/pre-commit
    chmod +x REPOSITORY/hooks/pre-commit

It needs the `claimtag` command and `svnlook` on the server, and no vault. Whoever commits sees what was found. `--exclude 'trunk/testdata/*'` in the hook sets a folder aside; a `.claimtagignore` in the repository is not read there, because whoever commits could write one.

On your side the vault knows your originals, and the check is a command:

    claimtag scan --changed && svn commit

TortoiseSVN has hooks on your side. In its settings, under "Hook Scripts", add one of the type "Pre-Commit Hook" for the folder of your working copies, with this command line and with both "Wait for the script to finish" and "Hide the script while running" ticked, as TortoiseSVN asks for a hook that may stop a commit:

    C:\path\to\claimtag.exe scan --tortoise-svn

TortoiseSVN adds four values to it: the files, the depth, the message and the folder. This was written from its documentation and tested by calling the command with such values, not inside TortoiseSVN.

## What gets around this

- **`git commit --no-verify` and `git push --no-verify`.** A hook on your own machine is a help, not a lock: whoever can run git can pass it by. This holds for an AI tool too. A server's hook closes it for a server you run.
- **A locked vault, or none.** Then originals are not known, and the checks go by shapes and names. They say so. `claimtag precommit install --require-vault` makes the hooks fail in that case.
- **A secret nobody told the vault about, that looks like nothing.** Random text with no telling name beside it, or a password that is a plain word (`DETECTION.md`, "What is not found").
- **A secret in a form that is not decoded**: encrypted, inside a picture, or in a format this version does not open.
- **A hook that is not there.** git does not share hooks: each clone needs `claimtag precommit install` once. `claimtag doctor` says when they are missing.
- **Submodules.** Each is a repository with hooks of its own.
- **`.claimtagignore`** is read from the folder as it is and can hide a shape. It cannot hide an original the vault knows, and the report names what was set aside.
- **Names.** The names of files, branches and tags, and the author's name, are not checked.

## How it was tested

`packaging/test-vcs.sh` runs all of the above except TortoiseSVN, `jj` and the hosted servers against git 2.43, Git LFS 3.4, Mercurial 6.7 and Subversion 1.14 in a container without a network. GitHub runs it with every push, and the tests that need only git on its Linux, macOS and Windows machines as well.

The pages this rests on, read on 26 December 2026: git's [githooks](https://git-scm.com/docs/githooks); the [specification of Git LFS](https://github.com/git-lfs/git-lfs/blob/main/docs/spec.md); `hg help config.hooks` of Mercurial 6.7; Subversion's [pre-commit hook](https://svnbook.red-bean.com/en/1.7/svn.ref.reposhooks.pre-commit.html); TortoiseSVN's [client side hook scripts](https://tortoisesvn.net/docs/release/TortoiseSVN_en/tsvn-dug-settings.html); Jujutsu's [Git compatibility](https://docs.jj-vcs.dev/latest/git-compatibility/); GitLab's [server hooks](https://docs.gitlab.com/administration/server_hooks/); GitHub's [pre-receive hooks](https://docs.github.com/en/enterprise-server@latest/admin/enforcing-policies/enforcing-policy-with-pre-receive-hooks/about-pre-receive-hooks) and [push protection](https://docs.github.com/en/code-security/concepts/secret-security/push-protection).
