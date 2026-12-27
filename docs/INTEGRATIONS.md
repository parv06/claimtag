# AI tool integrations

One program answers every tool's hooks: `claimtag hook --agent NAME`. It reads one event as JSON on standard input, decides with the same rules for every tool (`internal/hook/hook.go`), and answers in that tool's own format (`internal/hook/adapters*.go`, `internal/hook/family.go`).

Four tools start no program for a hook. OpenCode, Kilo Code, Amp and Cline load a plugin, which is a file of JavaScript, and call the functions in it. claimtag writes that file (`cmd/claimtag/pluginfiles/`). It decides nothing by itself: it asks the same program and does what the answer says (`internal/hook/plugged.go`). Where this page says "hook" or "hook file", this plugin is meant too.

Hooks are the first of three layers. A [gate](GATE.md) looks at what a tool sends to the service of its model, whatever a hook was told; [isolation](ISOLATION.md) takes every other way out from the tool. They go together.

Official pages were read between 25 and 27 December 2026. Where a page disagreed with the original design, the page won, and the difference is listed under each tool.

## The eighteen tools at a glance

| Tool | `NAME` | Stop a prompt | Refuse a tool call | Mask tool output |
| --- | --- | --- | --- | --- |
| Claude Code | `claude-code` | Yes | Yes | Yes, for every tool. After a command that failed only with the hooks for the whole machine; otherwise the turn ends before such output is sent |
| Codex | `codex` | Yes | Yes | By replacing the result with a message that holds the masked text. What a command prints before it has ended goes out unmasked, except with the hooks for the whole machine: see [Codex](#codex) |
| Gemini CLI | `gemini-cli` | Yes, and every request to the model | Yes | By replacing the result with a message that holds the masked text |
| Antigravity | `antigravity` | Yes, and every request to the model | Yes | Yes, as text |
| Qwen Code | `qwen-code` | Yes | Yes | Yes |
| GitHub Copilot | `copilot` | No. What the vault knows, and what looks like a secret, is replaced in it | Yes | Yes |
| OpenCode | `opencode` | No. A secret in it is replaced, and an attached file with one is taken out or masked. The same look goes to [each request to the model](#opencode) | Yes | Yes |
| Kilo Code | `kilo` | As in OpenCode | Yes | Yes |
| Cline: its CLI, SDK and Kanban, [not the extensions for editors](#cline) | `cline` | No. A secret in it is replaced in each request to the model | Yes | Yes |
| Amp | `amp` | Yes: the turn is ended before the model works on it. The message [stays in the thread](#amp) | Yes, for tools that run on your machine | Yes, for the same tools |
| Grok Build | `grok-build` | Yes | Yes | What MCP tools return; a warning otherwise |
| Windsurf, Devin | `windsurf` | Yes | Yes | No; a warning |
| Kiro | `kiro` | Yes | Yes | No; a warning |
| Droid | `droid` | Yes | Yes | No; a warning |
| Trae | `trae` | Yes | Yes | No; a warning |
| Crush | `crush` | No: no hook is shown a prompt | Yes | Yes |
| Auggie | `auggie` | No; a line in the log | Yes | No; a warning |
| goose | `goose` | No; a line in the log | Yes | No; a line in the log |

"A warning" means that the secret has already reached the model. The hook then tells the model not to repeat, store or send it, which is a request and not a protection, and the log gets a line with the secret's name. For these tools a call that opens a file with a secret in it is refused beforehand. For the tools in the last three rows, and for every tool whose column says "No", a [gate](GATE.md) does what the hook cannot, where the tool takes the address of one.

Six of the eighteen were run for real, with a stand-in for the model: Claude Code 2.1.358, Codex 0.164.0, Gemini CLI 0.65.0, OpenCode 1.19.6, Kilo Code 7.11.3 and the CLI of Cline, 3.0.77. See "Tried with the real programs". The adapters for the other twelve are tested against events written after each official page, and the hook files that claimtag writes are started in a test the way the tool's page says. The four plugins are loaded in Node.js by a small stand-in for the tool. **Not one of the twelve was run with its real program.** The sections below give the details and the limits for each tool.

## Setting it up

    claimtag agents list                       # the tools, and which of them are on this machine
    claimtag agents install all --user         # hooks for every AI tool found here, in your own settings
    claimtag agents install NAME --user        # the same for one tool
    claimtag agents install NAME               # hooks in this project (--project DIR for another one)
    claimtag agents remove NAME                # take them out again; also "all", --user, --system

Each command shows the change before it writes anything, and writes after a yes (`--yes` says it beforehand). In a file that holds something else already, only claimtag's entries are added, renewed or taken out; the rest of the text stays as it is, down to its blank lines. A file with comments in it is left alone, and the command prints what to put in by hand. A hook that starts claimtag together with something else is left alone as well, and named. Without `--user` the commands say no to the home folder itself: hooks for a project would take the place of your own there.

`--user` and a project are two different things:

| | In your own settings (`--user`) | In a project |
| --- | --- | --- |
| Holds for | every project you open, also one you cloned a minute ago | this project, for everybody who works on it |
| The hook starts | claimtag by its full path | `claimtag`, wherever it is on the PATH |
| When claimtag is missing or fails | the action is stopped, as far as the tool can do that | the tool carries on, because people without claimtag work on the project too |

Your own settings are the better place. For Claude Code and Codex the [plugins](#claude-code) do the same and bring the MCP server along; `claimtag agents install claude-code` and `codex` without `--user` point to them. Take one of the two ways, not both: the hook would run twice.

| Tool | In a project | In your own settings |
| --- | --- | --- |
| Claude Code | the plugin | `~/.claude/settings.json` |
| Codex | the plugin | `~/.codex/hooks.json` |
| Gemini CLI | `.gemini/settings.json` | `~/.gemini/settings.json` |
| Antigravity | `.agents/hooks.json` | `~/.gemini/config/hooks.json` |
| Qwen Code | `.qwen/settings.json` | `~/.qwen/settings.json` |
| GitHub Copilot | `.github/hooks/claimtag.json` | `~/.copilot/hooks/claimtag.json` |
| Grok Build | `.cursor/hooks.json` | `~/.cursor/hooks.json` |
| Windsurf, Devin | `.devin/hooks.v1.json` | `~/.config/devin/config.json`, on Windows `%APPDATA%\devin\config.json` |
| Kiro | `.kiro/hooks/claimtag.json` | `~/.kiro/hooks/claimtag.json`, which only the command line reads |
| Droid | `.factory/hooks.json` ([or another](#droid-factory)) | `~/.factory/settings.local.json` |
| Trae | `.trae/hooks.json` | `~/.trae/hooks.json` |
| Crush | `crush.json` | `~/.config/crush/crush.json` |
| Auggie | `.augment/settings.json` | `~/.augment/settings.json` |
| goose | `.agents/plugins/claimtag/` | `~/.agents/plugins/claimtag/` |
| OpenCode | `.opencode/plugins/claimtag.js` | `~/.config/opencode/plugins/claimtag.js` |
| Kilo Code | `.kilo/plugin/claimtag.js` | `~/.config/kilo/plugin/claimtag.js` |
| Amp | `.amp/plugins/claimtag-project.js` | `~/.config/amp/plugins/claimtag.js` |
| Cline | `.cline/plugins/claimtag.js` | `~/.cline/plugins/claimtag.js` |

`CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `COPILOT_HOME`, `GEMINI_CLI_HOME`, `QWEN_HOME`, `CLINE_DIR`, for Crush `CRUSH_GLOBAL_CONFIG`, and for Crush, OpenCode, Kilo Code and Amp `XDG_CONFIG_HOME` are followed when they hold a full path. Run the command where the tool gets the same ones.

The last four files are plugins. Such a file belongs to claimtag as a whole, and its first line says so. If a file of that name is there and claimtag did not write it, the command leaves it as it is and tells you.

`claimtag doctor` looks at all of this: which tools are here, whether their hooks are in place, whether the program that a hook starts is still there, and whether a setting switches the hooks off.

**Before you remove claimtag, take the hooks out**: `claimtag agents remove all --user`. Most of these tools would stop every prompt otherwise. An AI tool cannot run that command: claimtag refuses it when an AI tool has started it.

## What the hook does

| Moment | Action |
| --- | --- |
| Session start | Tells the model that claimtag has joined the session: what a mask is, that originals are not available, how to use the broker, and whether the vault is unlocked |
| Prompt submitted | If the prompt holds a known original, the prompt is stopped and the answer names the mask to use |
| Prompt submitted | If the prompt holds what looks like a secret and is not in the vault, the prompt is stopped. The answer names the line and the kind and never the value. `claimtag:allow` on that line lets it pass |
| Prompt submitted | If the prompt names a protected path with `@` (`@~/.ssh/id_ed25519`), the prompt is stopped: several tools put such a file into the conversation with no tool call for a hook to see |
| Prompt submitted | Where a prompt can be changed and not stopped (GitHub Copilot, OpenCode, Kilo Code), a secret in it is replaced by its mask, or by a note when the vault does not know it. OpenCode and Kilo Code hand over the attached files as well. One that is protected is taken out, and so is one with a secret in it whose text cannot be changed there. A line in the prompt says which file and why |
| Prompt submitted | Reads the files that go with the prompt although nobody calls a tool for them, and stops the prompt when one holds a secret. The same look goes to output that stands in the session unmasked. See "What reaches the model without a tool call" |
| Before the session is summed up (`/compact`) | The same look at the session, in Claude Code and Codex: the whole conversation is sent for the summary |
| Before each request to the model | Gemini CLI shows a hook the texts it is about to send, and Antigravity what was typed. A request that holds a secret is stopped. OpenCode, Kilo Code and Cline show the whole request and take a changed one: what the vault knows is replaced by its mask in it, and what looks like a secret by a note. A request that cannot be looked at is stopped |
| When a session begins or ends | Gemini CLI only: an earlier session that holds a secret gets a summary, so that it is not sent to a model for one. See [Gemini CLI](#gemini-cli) |
| A message that the tool makes by itself | Claude Code hands on what a watched command prints (`Monitor`) in such messages. They are judged like the output of that command. One that holds a secret is kept back; the watch goes on |
| Before a tool call | Refuses a file tool or shell command that names a protected path: `~/.aws`, `~/.ssh`, `~/.config/gcloud`, paths added with `claimtag protect`, the files in which other programs keep their logins (see "Logins of other programs"), and claimtag's own folders (the vault, the log, the list of protected paths, the socket). An address such as `file:///home/me/.ssh/id_ed25519` is read as the path it stands for |
| Before a tool call | Refuses a search that starts above a protected path, and a pattern that can name something inside one. See "How a tool call is checked against the protected list" |
| Before a tool call | Refuses a call whose input holds a known original (a file about to be written, a command about to run, a message about to be sent) |
| Before a tool call | Refuses a call that would write a note of claimtag's (`[hidden by claimtag: ...]`) into a file, or run it in a command: the note stands for a real value and would overwrite it |
| Before a tool call | Refuses a command of Codex that asks for a terminal: no hook is told what is typed into it later |
| After a tool call | Replaces known originals in the output with masks, and what looks like a secret and is not in the vault with a note, where the tool lets a hook do that. The rules are in [DETECTION.md](DETECTION.md) |
| At the end of a turn | Codex only: looks once more at all that the model was given in the turn. A secret that went past the hooks is named to you and in the log, so that you can replace it |

If the vault is locked or not running, the protected paths are still refused, what looks like a secret is still hidden, and the session note says that the vault's own secrets are not recognised. Where a tool lets no hook change an output, the note tells the model that too, and what to do with a secret that it sees there.

No answer of claimtag's ever says "allow" where that would skip the tool's own question to you.

Every refusal and every masked output is written to the audit log as `hook:<what>`, with the tool's name as a claim. Two entries mean that something went wrong and carry the result "error": `hook:see-output` and `hook:see-prompt` say that a secret went to the model because the tool lets no hook stop it, and they name the secret, so that you know which one to replace; `hook:check-event` says that an event could not be looked at, and whether it was stopped. The answer to the AI tool goes out first. The hook then gives the vault two seconds to take its notes; a vault that hangs loses the note, and the refusal stands.

## How a tool call is checked against the protected list

A protected path is refused whether the call names it or only reaches it. The check works on the call's text and on the folders of this machine; it runs nothing.

| What the call is | How it is read | Refused when |
| --- | --- | --- |
| A file tool (`Read`, `Edit`, `Write`, a notebook) | The path as the system would open it: links are followed, and `..` after a link means the folder above the place the link leads to | The path is a protected path or lies inside one |
| A search for file names (`Glob`) | The pattern, read from the folder the search starts in. `*` stands for any name, also one that starts with a dot; `**` for any number of folders; `{a,b}`, `?` and `[...]` are read as a shell reads them | The pattern can name a protected path or something inside one: `~/.ss*/*`, `*/*.pem` from the home folder, `**/*` from the home folder |
| A search of file contents (`Grep`) | The folder it starts in. Given none, that is the folder the AI tool works in | The folder is inside a protected path, or a protected path lies below it |
| A shell command | In the folder that it runs in (see below), and as a shell reads it: quotes and escapes taken off, `{a,b}` written out, `$HOME`, `$PWD` and variables set on the same line filled in, `cd` followed, a here-document read as the text it is, a command inside `sh -c '...'` or `$(...)` read as a command of its own | A word names a protected path, a pattern can name one, or a program that goes through a whole tree starts above one |
| A program in a command (`python3 -c`, a here-document for `node`) | Its text is searched for the protected paths, also for one that is put together in a common way: `home + "/.ssh/id"`, `join(home, '.ssh')`, `"$X"/.ssh/id` | It names a protected path |
| A tool whose arguments are not known (an MCP tool, a tool newer than this version) | Every text in its input, however deep, is read as a path. A text under `command`, `cmd`, `script` and the like is read as a shell command, also when it is a list of words. A text under `code` and the like is read as a program. A tool that is a file search by its name (`search_files`, `directory_tree`) is treated as one | As above |

**The folder a command runs in.** Many tools let a call name it in an argument of its own: `{"command": "grep -r KEY .", "workdir": "/home/me"}`. Of the shell tools of Codex, OpenCode and Kilo Code (`workdir`), Gemini CLI (`dir_path`) and Grok Build (`working_directory`) it is known that they go by it, so the command is read there. What another tool does with its arguments is not known. There the command is read in the folder the tool works in, and in every folder that a text of the call names, whatever the argument is called.

A `*` in a command is a product, a regular expression or the end of a comment more often than a pattern for file names, and a guard that is in the way of ordinary work gets switched off. So it counts for as much as the shell would make of it:

- Without quotes it is read in the folder that the command runs in, and it does not stand for a dot at the start of a name: `ls *` in the home folder lists `~/.ssh` in no shell. It does when the command says so (`shopt -s dotglob`, `setopt globdots`, zsh's `*(D)`), when the pattern ends on a name such as `id_rsa` or `credentials`, and on Windows, where such names are not hidden. A shell that was told so in its start-up file is not known to the hook.
- In quotes and in programs it counts when it spells a part of a protected name and has a folder in it (`'~/.ss*/*'`, `glob(".aw*/cred*")`), or ends on one of those names (`"*/id_rsa"`).

A name such as `.ssh` or `.aws/credentials` without a folder in front is also tried in the home folder, because `git -C ~`, a `cd` to a folder that is not known and a program can all mean that one. One name alone (`echo .aws >> .gitignore`) is taken for the one in the project, unless something in the command points elsewhere.

A protected name in a text that no program opens is no reason to refuse: the message of `git commit -m`, the title and body that `gh` and `glab` are given, what `grep`, `rg` or `git log -S` look for, what `echo` and `printf` print, and a here-document that `cat` or `tee` writes to a file. Such a text is left out only where it is certain that nothing opens what it names:

- Every program in the line, and each of its options, has to be one that is known to run nothing and to open only what it is given by name. With any other, the text is read like the rest: `echo ~/.ssh/id_rsa | xargs cat`, `cat $(echo ~/.ssh/id_rsa)`, and a script that is written and then run are refused.
- A text that goes into a file which another program reads by itself (below `.git`, a git hook, a `config`, `package.json`) is read like the rest.
- A line with an error in it, a quote that is left open, and quotes that the shells do not read alike: no text is left out. On Windows that goes for every single quote outside a here-document, because cmd.exe has none.
- A comment (`# as in ~/.ssh/config`) is read both ways. Most shells pass over it. A zsh that somebody types into runs what follows, and an AI tool that uses the terminal of an editor types into one.

A variable that the line does not set, and the output of a command, are read as any text and as nothing at all: `cat ~/.ss"$X"h/id_rsa`, `grep -r $(cat list) ~`.

On Windows a line with a backslash is read in two ways: as PowerShell and cmd.exe do, to which it is part of a path, and as Git Bash does, which takes it away. `gr\ep -r x ~` and `cat ~/.s\sh/id_rsa` are refused.

The programs that count as going through a whole tree: `find`, `bfs`, `fd`, `rg`, `ag`, `ack`, `ug`, `rgrep`, `tree`, `du`, `ncdu`, `tar`, `7z`, `rar`, `rsync`, `rclone`, `git grep`, `aws s3 sync`, `gsutil rsync`, `docker cp`, `kubectl cp`, `python3 -m zipfile` and `-m tarfile`, and with the option that makes them do so `grep -r`, `ls -R`, `cp -r`, `scp -r`, `diff -r`, `zip -r`, `gzip -r`, `zstd -r`, `aws s3 cp --recursive`, `gsutil cp -r`, and on Windows `Get-ChildItem -Recurse`, `Copy-Item -Recurse`, `findstr /s`, `xcopy /s`, `robocopy /s`. The option counts in every form these programs take: `-rn`, `-1R`, `-rA3`, `--recurs`, `-d recurse`. A folder that comes through a pipe counts, too: `echo ~ | xargs grep -r x`. The folder that a copy goes to is not one that it reads: `cp -r x .` passes everywhere. The program is looked for where a shell would run it, also after `sudo`, `env`, `xargs`, `timeout` and their like, so `echo find` and `apt install tree` are not searches.

When a search is refused for starting above a protected path, the answer names the folder it started in and the protected path below it, and tells the model to name the folders it needs. Two consequences are worth knowing:

- **An AI tool that works in your home folder cannot search all of it.** `grep -r`, `find .` and `Glob **/*` there are refused, because `~/.ssh` and `~/.aws` lie below. A search of `~/projects` goes through.
- **A protected path inside a project stops searches of the whole project.** After `claimtag protect ./secrets`, `Grep` without a folder is refused in that project; `Grep` in `src` is not. Where you can, keep such files outside the project.

### Logins of other programs

Git, npm, the command-line programs of the clouds, browsers and the AI tools themselves keep logins in files of their own all over the home folder, and shells keep what was typed into them. Those that exist on your machine are protected without being registered; `claimtag protect` without a path lists them. The places that are looked for:

| Kind | Places below the home folder |
| --- | --- |
| Git and code hosts | `.git-credentials`, `.config/git/credentials`, `.netrc` (`_netrc` on Windows), the logins of `gh` and `glab` |
| Package registries | `.npmrc`, `.yarnrc.yml`, `.pypirc`, Cargo's, RubyGems' and Composer's login files |
| Clouds and hosting | `.azure`, `.oci`, `.aliyun`, and the login files of Terraform, Vault, `s3cmd`, `gsutil`, `rclone`, `doctl`, Fly.io, Wrangler, Netlify, Vercel, Supabase, ngrok and Stripe |
| Data | `.pgpass` (`pgpass.conf` on Windows), `.mylogin.cnf`, Databricks, Snowflake, Kaggle, Hugging Face |
| Keys and password managers | GnuPG's private keys, `.password-store`, 1Password's and Bitwarden's command-line programs, SOPS, wallets of Bitcoin, Ethereum, Foundry, Solana and Electrum, the system's keyring or keychain |
| AI tools | The logins of Claude Code, Codex, Gemini CLI, Qwen Code, GitHub Copilot, Cline, OpenCode, Kilo Code, Amp and Auggie |
| What was typed | The histories of bash, zsh, fish and PowerShell, and of the consoles of Python, Node.js, `psql`, `mysql` and `redis-cli` |
| Browsers | The default profile of Chrome, Chromium, Edge and Brave, and the profiles of Firefox |

They are treated differently from the folders above in four points, because the folders they lie in are worked with every day:

- **A search that starts above one goes on, and the lines of that file are hidden.** `rg derive ~/.cargo` and `find ~/.claude -name '*.md'` pass. A line that comes from such a file is hidden as a whole, whatever stands in it: `[hidden by claimtag: a line of a protected file (1)]`. claimtag goes by the name that a search prints in front of a line, above a group of lines or in a diff, so it does not have to guess whether a word is a password. The same goes for the output of a script and for one that was saved and is read again. There `NAME: TEXT`, which is how programs complain about a file, is left alone.
- **A command that would print such a line without the name of its file is refused,** and so is one that takes the file along. The answer says what to leave out. The forms are in the table below.
- **`.npmrc` and `.yarnrc.yml` are names that projects have, too.** They count where they surely lead to the home folder: `~/.npmrc` does, `cd "$DIR" && cat .npmrc` does not.
- **You can take one off the list:** `claimtag unprotect ~/.npmrc`, or a whole folder with `claimtag unprotect ~/.config/gh`. `claimtag protect` with the same path puts it back. An AI tool cannot do either. `~/.aws`, `~/.ssh` and `~/.config/gcloud` always stay.

| Refused where such a file lies below the folder | Examples |
| --- | --- |
| The search leaves the names out, or prints them in a form that is not read | `grep -rh`, `rg -I`, `grep -rZ`, `rg --json` |
| Another program changes the lines | `grep -rn token ~/.cargo \| cut -d: -f3-`, and the same with `sed`, `awk`, `tr`, `grep -o` or `while read`. `head`, `tail`, `sort`, `uniq`, `wc`, `grep` and `cut -c1-200` leave the names where they are and pass |
| The files are opened one by one | `find ~/.cargo -type f \| xargs cat`, `cat $(find ~/.cargo -type f)`, `find ~/.cargo -exec ...`, `cat ~/.cargo/$f` |
| Everything goes along | `cp -r ~/.cargo x`, `tar czf x.tgz ~/.claude`, `diff -r ~/.cargo x` |

A command that says it looks at other names only passes: `find ~/.claude -name '*.md' -exec cat {} +`, `grep -rh --include='*.md' x ~/.claude`.

What this does not see: an output that is saved and cut up afterwards (`grep -rn token ~/.cargo > x; cut -d: -f3- x`), a variable that the shell itself shortens (`${x##*:}`), a search written in a program, what the settings file of a search program says (`RIPGREP_CONFIG_PATH`), and an MCP server that puts the name into one field of its answer and the line into another. What such an output holds is judged by how it looks, like every other.

Some files with logins are left out, because ordinary commands have to name them: `~/.kube/config` (`kubectl --kubeconfig`), `~/.docker/config.json`, `~/.my.cnf` (`mysql --defaults-file`), `~/.m2/settings.xml` and `~/.gradle/gradle.properties`. What a command prints from them is masked; register them with `claimtag protect` if you want them refused. A second browser profile, a place that a variable such as `CARGO_HOME` moves, and programs that are not named here have to be registered, too. **Not verified:** part of these places come from the programs' own documentation, the others from general knowledge; only OpenCode 1.19.6 and Kilo Code 7.11.3 were started to see where they write. Both keep their logins in `auth.json`, and their database of the sessions has columns for tokens, so that is on the list as well.

### Links, and what this reading cannot see

A link inside a project that leads into a protected path is followed for every path the call names, and for the links a wildcard matches on this machine (`cat inn*/id_ed25519`). A search of a whole tree does not follow the links in it, so `Glob **/*.py` in a project that holds such a link is let through, as the search programs themselves do not follow it either.

What this reading cannot see, and no reading of a command's text can:

- A path that only exists when the command runs: built by a program in another way than those above, read from a file, or taken from a variable that was set earlier in the session.
- A program that goes through a tree and is not in the list above.
- A login of another program whose lines come without its name: see the end of "Logins of other programs".
- A file that reaches the model without a tool call. That is what the next section is about.

On Linux the file-open guard (`claimtag-guard`) is the check that does not depend on reading text: it sees the file being opened, whoever asks. The hook is the layer in front of it.

**This reading is held against real shells.** `packaging/test-shells.sh` changes command lines at random, runs every one that the hook allows in bash, dash, zsh and busybox, also typed into bash and zsh as into a terminal, and watches whether the protected file was opened. The checks of this repository play the same 8,000 lines at every push, 27,000 runs, and once more with the reading that the hook has on Windows. New lines still find a form now and then: some 180,000 of them on 27 December 2026 found eleven. Ten are written in a way that hardly anybody uses (`eval '$t'"$1"X grep -r x ~`, `{echo -r x ~;a= }|xargs grep`), and one was plain: `git diff --no-index DIR ~`, which prints what is in two folders. Like all that the runs before had found, these are closed and stand in the tests. There will be others. What such a run cannot show: fish, ksh, PowerShell and cmd.exe were not run, and it only makes lines out of the pieces it is given.

Limits of the work the hook does for one call: at most 16,384 words of a command (4,096 on Windows) are looked up on disk, those of the command itself before those of a text in it (the rest is still read and compared with the protected list as text), a word longer than 4,096 bytes is not read as a path, 128 folders may be listed to follow wildcards through links, 512 texts of an unknown tool's input are read as paths, and the system is asked for the home folders of 8 other users (`~name`).

**A check that takes too long is a refusal.** Most tools run a call when a hook has not answered in time. claimtag gives itself 7 seconds before a call or a prompt, and 10 after a call, which is less than the tools wait. A call or a prompt that could not be checked by then is refused (`hook:deny-late` in the log), and for an output the hook fails, with what that means in each tool (see below). An ordinary check takes a few thousandths of a second.

The arguments of a tool are read by name where the tool's page gives the names, and otherwise as for a tool whose arguments are not known. A file search that is given no folder starts in the folder the AI tool works in, and the hook treats it so when the tool's name is one of `grep`, `glob`, `rg`, `ripgrep`, `find`, `tree`, `search_file_content`, `grep_search`, `file_search`, `codebase_search`, `glob_file_search`, `find_files`, `search_files`, `directory_tree`, `find_by_name`, `semantic_search` and `search_codebase`. **Not verified:** these names were collected from the tools' pages and from memory, not checked one by one against each tool's current page. A search tool under another name is still refused when the call names a folder above a protected path, as long as its name holds `grep`, `search`, `glob`, `find`, `tree`, `codebase` or `walk`; given no folder, it is let through.

## What reaches the model without a tool call

A tool call is the ordinary way for a file to reach the model, and there is a hook on each side of it. There are other ways, and this is what each tool does by itself. The files are read and judged like the output of a tool: what the vault knows, what looks like a secret, and `claimtag:allow` on a line to say that it is none. When one holds a secret, the prompt is stopped, nothing is sent, and the answer names the file, the line and the kind.

| What goes along | In which tools | What claimtag does |
| --- | --- | --- |
| A file named with `@` in a prompt | Claude Code, Gemini CLI, Grok Build, Qwen Code, Amp, Kiro's command line. Droid's page does not say what becomes of such a file; claimtag treats it as sent. Codex and Antigravity put in the path alone | Stops the prompt. Better: `claimtag agents install claude-code` sets `CLAUDE_CODE_DISABLE_FILE_MENTIONS=1`. Claude Code then hands over the path, the model reads the file with a tool, and gets it masked |
| A file named with `@` in a prompt | Cline | Takes a protected file out of the request, and masks what the others hold |
| A file attached to a prompt, also with `@` | OpenCode, Kilo Code | Takes a protected file out. In a file with a secret the secret is masked where the tool hands over its text (OpenCode 1, Kilo Code). Otherwise the file is taken out, and the prompt tells the model to open it with a tool, where it comes masked |
| Instruction files: `CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, `QWEN.md`, rules and steering files, in the project, in the folders above it and in your home folder, with the files that they name | All of the tools whose prompt a hook can stop. OpenCode, Kilo Code and Cline | Stops the prompt. In OpenCode and Kilo Code the secret is replaced in the request. In Cline the request is stopped, because no plugin can change its instructions. For the `CLAUDE.md` or `GEMINI.md` of a folder further down, which is loaded when a tool opens a file there, the call is refused; the same in Droid, Trae and Amp |
| The text behind `/name` | Claude Code, Qwen Code, Droid, Codex (its old prompts) | Stops the prompt |
| The text of a skill | Claude Code (`/name`, the `Skill` tool), Qwen Code, Droid, Codex (`$name`) | Stops the prompt, or refuses the call |
| What a command in the text of a skill prints (`` !`cat config.yaml` ``) | Claude Code | Refuses the command when a file that it prints holds a secret. No hook can change what such a command prints |
| What a command prints that you type with `!` | Claude Code, Codex, Gemini CLI | No hook is told of it. The output stays in the session until your next prompt, and that prompt is stopped. In Claude Code this holds with the setting `respondToBashCommands: false`, which `claimtag agents install claude-code` writes. Without it the output is sent at once. In OpenCode and Kilo Code the line and its output are masked in the next request. Of the other tools it is not known |
| What a tool asks a model for beside the conversation: a title, a summary, a commit message, a better prompt, a name for a branch | OpenCode 1, Kilo Code | The hooks for plugins are not told of most of these. claimtag's plugin looks at them on their way out of the program: see [OpenCode](#opencode) |
| The last turns, sent to a small model that chooses the model for a prompt | Gemini CLI, as long as no model is fixed | Stops the prompt when the session holds a secret. That small model is asked after the hook for prompts and before the one for requests, so the session is looked at with the prompt |
| An earlier session, sent to a model for a summary when the next one begins, and for `--list-sessions` | Gemini CLI | No hook is told of it. A session that has a summary is not sent, so one that holds a secret gets a summary from claimtag |
| The output of a command, or a whole file, sent on the side because a setting says so | Gemini CLI (`model.summarizeToolOutput`, `tools.disableLLMCorrection`) | Refuses the calls that it is about: see [Gemini CLI](#gemini-cli) |
| What a tool returned, where an editor starts the program (`gemini --acp`) | Gemini CLI | It runs no hook for tools there. The request that would carry a secret is stopped, and so is every further prompt of that conversation: see [Gemini CLI](#gemini-cli) |
| A summary of a conversation that gets too long, or of `/compact` | Cline | No plugin is asked. `claimtag agents install cline --user` has Cline cut the conversation instead. Without that setting a request with a secret in the conversation is stopped: see [Cline](#cline) |
| What a watched command prints | Claude Code (`Monitor`) | Keeps the message back that holds the secret. Claude Code shows you the reason. The model is not told that something is missing |
| What a command prints before it has ended | Codex. It waits 10 seconds, or as long as the model asks for, and then hands on what is there | No hook is told of it. The hooks for the whole machine have Codex wait for the end of each command, and then it is masked. With the other hooks you are told at the end of the turn which secret went out |
| What the model types into a running command | Codex | Refuses a command that asks for a terminal. Without one nothing can be typed into it |
| Requests beside the conversation: a side chat, a recap, a name for the session, a goal, a memory | Claude Code, Codex | Stops those that ask a hook. Some do not. Of these Claude Code shows each one to claimtag's [module](#the-module), which takes the secrets out. In Codex some stay open. The lists are under [Claude Code](#claude-code) and [Codex](#codex) |
| What a call that failed prints | Claude Code, Qwen Code | Claude Code: with the hooks for the whole machine it is masked. Otherwise the turn is ended before the output is sent, and a later prompt in that session is stopped too. Qwen Code: the turn is ended, and `/clear` starts a new session |
| A file that is read with a tool whose output no hook can change | Grok Build, Windsurf, Kiro, Droid, Trae, Auggie, goose | Refuses the call when the file holds a secret, for the tool's own file reader and for a shell command that names the file (`cat`, `grep`, `sed` and their like) |

What stays open here:

- **Commands of Codex that send the session and ask no hook**: `/goal` and, but for the hooks for the whole machine, `/recap`. The output of a `!` command goes out with them. The list is under [Codex](#codex). A [gate](GATE.md) takes the secrets out: `claimtag run --gate -- codex`.
- **The same in Claude Code where claimtag's module does not run**: `/btw`, `/subtask`, `/recap` and `/rename`. The section on [the module](#the-module) says when that is. A gate does not depend on it: `claimtag run --gate -- claude`.
- **A command in Codex that goes on running**, with the plugin or with hooks in your own settings. Two things close it: `claimtag agents install codex --system`, and `claimtag run --gate -- codex`. In Claude Code and Gemini CLI the same was tried and does not get past the hooks. Of the other tools it is not known.
- **`gemini --list-sessions` after a crash.** No hook runs there. When Gemini CLI was killed, or the computer went off, after a `!` command had printed a secret, and this list is the next thing you ask for, that session is sent for a summary. A new start in the window looks at the earlier sessions first.
- **A server of OpenCode or Kilo Code that was running before claimtag was set up** (`opencode serve`, `kilo serve`). It does not load the plugin, not even for a new session. Stop it and start it again.
- **Tool calls in the newer engine of OpenCode 1 and Kilo Code.** Their server has a second way to run a session (`/api/session`), which the windows of both do not use. Its requests are looked at, and secrets are masked in them. Its tool calls run without a word to any plugin, so a protected file can be opened there. Of its content only that is taken out which the vault knows or which looks like a secret.
- **A summary in Cline that is asked for in spite of the setting**: with `--compaction agentic` on the command line, and for a session that Cline takes over from another tool. See [Cline](#cline).
- **Tools that run on Amp's servers.** See [Amp](#amp).
- **The output of a call that failed, in GitHub Copilot, Crush, Grok Build, Droid and goose.** Droid tells no hook of such a call; a shell command that ends with an error counts as one there. The others have an event of its own for it, in which a hook can add a text and change nothing. claimtag asks for none of these events, so what such a call printed goes to the model as it is, and the log does not say so. This comes from the tools' pages and was not tried.
- **What you type in Crush, goose and Auggie.** See the table at the top. A gate looks at it.
- **What an editor adds by itself**, such as the selected text or an open file. No hook of any of these tools is shown it before it is sent.
- **The files with the session belong to the tool.** None of Claude Code, Codex and Gemini CLI promises that their form stays as it is. If it changes, the look at the session finds nothing. `packaging/test-agents.sh` shows it. For the other tools the session is not looked at.
- **At most 400 instruction files, 100 files named in one prompt, and 8 MiB in all** are searched for secrets the vault does not know. A prompt that names more is stopped.

## Hooks for every user of a machine

    claimtag agents install claude-code --system
    claimtag agents install codex --system
    claimtag agents remove all --system

The command shows the files it would write. Their place belongs to root (to the administrator on Windows), so without those rights it prints the line with `sudo` for you to run, and the line that takes it back. It never asks for a password.

| Tool | File |
| --- | --- |
| Claude Code | `managed-settings.d/50-claimtag.json` in `/etc/claude-code` (Linux, WSL), `/Library/Application Support/ClaudeCode` (macOS) or `C:\Program Files\ClaudeCode`, and beside that folder one called `claimtag` with [the module](#the-module) |
| Codex | `hooks.json` and `requirements.toml` in `/etc/codex`, or in `%ProgramData%\OpenAI\Codex`. What is in them already is kept |

What it adds over the plugin and over hooks in your own settings:

- A user, or a program that runs as the user, cannot switch the hooks off in the settings of the tool. Neither can a project. For Codex that takes the line `hooks = true` among its [requirements](https://learn.chatgpt.com/docs/enterprise/managed-configuration). Without it the option `--disable hooks`, or one line in the `.codex/config.toml` of a project that you have trusted, ended these hooks, too (seen with version 0.164.0).
- Codex waits for the end of each command, so that its hook for output sees all of it. That is the line `unified_exec = false` among the requirements. The price: you and the model see what a command prints when it has ended, and a server has to run in the background with its output in a file. The model is told so at the start of a session. If an administrator has set `unified_exec = true` there, it stays, and the command says what that means.
- Codex's memories stay off, with the line `memories = false` among the requirements. They are off as Codex comes. A user who switches them on has it send earlier sessions to a model, and no hook is asked: what a `!` command printed in them went out (seen with version 0.164.0). If an administrator has set `memories = true` there, it stays, and the command says what that means.
- Claude Code runs these hooks after some calls that failed, too, and takes a changed output from them. Other hooks are only told.
- Where an administrator has settings, Claude Code asks no module of a user about its own requests. The module that comes with these hooks is asked: it counts as the organisation's.
- Codex runs them without asking each user to look at them first.

What to know:

- The file names the program with its full path. It has to be one that every user may run and no user may change, so a program inside a home folder is refused.
- **If that program is missing, Claude Code and Codex stop every prompt and every call**, for every user. Run `claimtag agents remove all --system` before you remove claimtag. Removing the `.deb` does it for you.
- Where an organisation sends its settings from a server, Claude Code ignores this file. `/status` in Claude Code shows which settings are in force. Requirements that an organisation sends to Codex, or sets through the management of its devices, come before the file here. `claimtag doctor` sees neither.
- With the plugin as well, each hook runs twice. That does no harm, and the plugin brings the MCP server.

Others of the eighteen have a place for a whole machine too (`/etc/github-copilot/policy.d`, `/etc/cursor/hooks.json`, `/etc/augment/settings.json`, `/etc/qwen-code/settings.json`, `/etc/crush/crush.json`, `/etc/opencode/plugins`). claimtag does not write there yet.

## Tried with the real programs

    sh packaging/test-agents.sh claude
    sh packaging/test-agents.sh codex
    sh packaging/test-agents.sh gemini
    sh packaging/test-agents.sh cline
    sh packaging/test-agents.sh opencode
    sh packaging/test-agents.sh kilo

Each command puts the program that is installed on your machine into a container without a network, for reading only. A stand-in for the model's provider runs inside and keeps every request. The tool gets a home folder of its own, a made-up key and made-up secrets: no account is used and nothing is sent to anybody. Each scenario is played without claimtag first, which shows that the secret does leave then.

Seen on 27 December 2026 with Claude Code 2.1.358, Codex 0.164.0 and Gemini CLI 0.65.0, with the plugin, with hooks in the user's own settings, with hooks for the whole machine and for Gemini CLI with hooks in a project: no request held a secret, in clear or in base64, in any of these: output of commands, of file tools, of an MCP server, of a subagent, of a command that failed, of one in the background, of one that is watched; a secret in the prompt; a file named with `@`; instruction files; slash commands and skills; a command typed with `!`; `/compact`; `/btw`, `/rename`, `/subtask` and `/recap` in Claude Code, also with more than 4 MiB of conversation before them; a side chat of Codex. Known gaps are scenarios too and are shown as gaps. In Claude Code they are the same four commands where the module is not there or has a mistake in it; the hooks did there what they do with it. In Codex: what a command prints before it has ended, `/goal` after a typed command, `/recap` after a stopped prompt, and memories. The hooks for the whole machine close these of Codex but for `/goal`. With the plugin and with hooks in the user's own settings the output of a running command goes out; the log names the secret then, and so does the window of Codex, also after a turn that was cut off with Esc.

Some scenarios are about claimtag itself, with hooks in the user's own settings. The program is not there from the start, or a script that the model runs takes it away in the middle of a session: all three tools then stopped before anything was sent. Calls that would take the program or the hooks away, or start a session without hooks, were refused. In Claude Code a script also took the hooks out of the settings while the session ran, and another one switched all hooks off in the project: the session kept its hooks, and what came after was masked. Without claimtag's hook for `ConfigChange` the secrets left in both of these. A project whose own settings lead claimtag to another vault is played as well, with Claude Code and Gemini CLI.

The same scenarios are played with a [gate](GATE.md) and no hooks (`sh packaging/test-agents.sh claude gate:`), with a key and with an account, and no request held a secret. `/btw` is closed there. In all set-ups together the test has 353 runs with Claude Code, 127 with Codex and 103 with Gemini CLI. `sh packaging/test-isolation.sh` plays the theft that a [container](ISOLATION.md) is there to stop.

The CLI of Cline, 3.0.77, was run on the same day with the plugin in a project, with the plugin in the user's own settings and with a gate, 151 runs in all. No request held a secret in any of these: output of commands, of one that failed and of one that prints as it goes on; several files in one call; a search; a web page; a tool of an MCP server; a subagent, a teammate and a check by another agent; a secret in the prompt and in the instructions; a file named with `@`; a workflow, a skill, and what a hook of the project adds; a picture beside a secret, which arrived as it was; plan mode and the mode without options; a worktree of its own; a conversation that got too long, and `/compact`; an old session that is gone on with; typed in the window, and with Cline started the way an editor does it. Without claimtag the secret left in each of them. With claimtag's program missing, or with one that does not answer, the plugin in the user's own settings stopped every request, and the one in a project let them go and said so. With the vault locked, what looks like a secret was hidden and the stored one went out, as it does with every tool then.

OpenCode 1.19.6 and Kilo Code 7.11.3 were played the same way, on 27 December 2026 on Linux: with the plugin in the user's settings, with the one in a project, and with a gate and no plugin. No request held a secret, in clear or in base64, in any of these: output of commands, of file tools, of searches, of an MCP server, of a subagent, of a call that failed; a secret in the prompt; files named with `@` or given with `--file`; `AGENTS.md` and the files that the settings name; commands and skills; a line typed with `!` and what it printed; `/compact` and a session that sums itself up; a session from before claimtag; the title of a session, in OpenCode also from a small model; a prompt that waits while another one runs; in Kilo Code also a command in the background, the search through older sessions, a commit message, a better prompt and a name for a branch. They were started with `run`, in their window, as a server, and by an editor (`acp`). In all set-ups together these were 173 runs with OpenCode and 193 with Kilo Code.

Also played with these two: claimtag is not there, or does not answer. With the plugin in the user's settings nothing was sent then, and the reason was shown. With the one in a project the tool went on and said that it is not protected. With the vault stopped or locked both went on, what looks like a secret was hidden all the same, and the person was told that the stored secrets are not protected. After a script that the model ran had taken claimtag away, nothing more was sent. After one had taken the plugin out of its folder, the session kept it. A project brought a plugin of the same name along, emptied the list of plugins, or asked in its `.env` for a start without plugins: the user's plugin stayed. With `--pure` the secrets left, as it says below.

Not tried: the other twelve tools, OpenCode 2, the desktop apps and editor extensions of these six, Windows and macOS, and any version but these.

## Limits that hold for every tool

- **Shell commands are checked by reading their text.** A command can reach a file through a variable, a script, or a program that builds the path itself. The check catches the plain cases (`cat ~/.ssh/id_ed25519`, `$HOME`, `..`, a symbolic link, a path glued to a redirect) and nothing cleverer.
- **A hook runs as the user, beside the AI tool.** The tool, or a program it starts, can read a protected file without calling any tool the hook sees. The hook stops the ordinary route, not a determined one. In a [container](ISOLATION.md) there is nowhere to take it. See `THREAT-MODEL.md`.
- **A secret that the vault does not know is only judged by its looks.** One that looks like nothing passes. What the vault knows is found for certain, in clear or in an ordinary encoding (`PERFORMANCE.md`).
- **A stopped prompt was still typed.** It can remain in the tool's own history files on disk.
- **Sizes.** A tool's output is masked at any depth of its structure, in the names of fields as well as in values. One text of more than 8 MiB is not checked, because the vault takes no more in one message: the rest of the output is still masked, and the audit log gets a line (`hook:mask-output`, or `hook:check-input` for what a tool is about to write). For secrets the vault does not know, 8 MiB of each event are searched, which takes about a second and a half; the log says when there was more. An event of more than 32 MiB is not read at all. Before a tool runs, and for a prompt, such an event is refused with a message that says so, since nothing in it was judged; after a tool has run, its output goes on as it is and the log says so.
- **The hooks of a plugin or a project need the `claimtag` command on PATH**, and so does the MCP server. A tool that you start from the desktop may have another PATH than your terminal. Hooks in your own settings name the program by its full path.
- **A program the tool starts can ask the vault for things.** `reveal`, `bind`, `remove` and `lock` are refused to it, and `claimtag unprotect`, `claimtag agents remove` and `claimtag service install` and `uninstall` refuse to run under it. `bind` and `reveal` need the passphrase as well, which is the gate that holds when the program has cut its link to the tool.
- **An AI tool can reach its own settings.** A call that would take claimtag's hooks out of them is refused: see [What an AI tool may do with its own settings](#what-an-ai-tool-may-do-with-its-own-settings). A script can still do it, and then the next session starts without. Only the hooks for the whole machine are out of reach.

## When the hook itself fails

A guard that disappears without a word is worse than none. `claimtag hook --strict` ends with status 1 when it could not look at an event (it cannot be read, it is of a kind this version does not know, it is too large), and the hook files are written so that this, a crash and a missing program stop the action, as far as the tool has a way to say so. Without `--strict`, as in a project, the event goes on and the log says so (`hook:check-event`). A vault that is locked or not running is not a failure: the hook then answers as described above and the tool works. In OpenCode, Kilo Code, Amp and Cline you are told so once in each session, with the command that opens it.

What happens with hooks in your own settings, and with the plugins for Claude Code and Codex:

| Tool | When claimtag is missing or fails | When it runs out of time | By |
| --- | --- | --- | --- |
| Claude Code | the prompt or the tool call is stopped | the same | `"onFailure": "block"` |
| Qwen Code | the prompt or the tool call is stopped | the same | `"onFailure": "block"` |
| Droid | the prompt or the tool call is stopped | the same | `"onFailure": "block"` |
| Grok Build | the prompt, the tool call or the reading of a file is stopped | the same | `"failClosed": true` |
| Crush | the tool call is stopped | the same | `"on_error": "deny"` |
| goose | the tool call is stopped | the same | `"on_failure": "block"` |
| GitHub Copilot | the tool call is stopped | carries on | what Copilot does by itself |
| Codex | the prompt or the tool call is stopped | carries on | the command line, which ends with status 2 |
| Gemini CLI | the prompt, the request or the tool call is stopped | carries on | the same |
| Windsurf, Devin | the prompt or the tool call is stopped | carries on | the same |
| Kiro | the prompt or the tool call is stopped | carries on | the same |
| Trae | the prompt or the tool call is stopped | carries on | the same |
| Auggie | the tool call is stopped | carries on | the same |
| Antigravity | the turn or the tool call is stopped | carries on | the command line, which prints a refusal |
| OpenCode, Kilo Code | the prompt, the request or the tool call is stopped | the same | the plugin, which takes no answer for a refusal |
| Amp | the turn or the tool call is stopped | the same | the same |
| Cline | the request or the tool call is stopped | the same | the same |

The time limits that claimtag sets are 10 seconds, and 20 for output; 12 for the group of results in Qwen Code, which waits 15. Cline passes over a plugin that has not answered after 3 seconds, and switches it off after five times in a row, so there claimtag gives up earlier than that. claimtag's own limits are shorter: see "How a tool call is checked against the protected list".

Seen with the real program for Claude Code, Codex, Gemini CLI, Cline, OpenCode and Kilo Code; the rest is what each tool's page says. **On Windows** Codex, Gemini CLI, Windsurf, Kiro, Trae and Auggie carry on when claimtag is missing or fails: what the shells that they use there make of the longer command line was not tried, so they get the plain one. The four plugins start claimtag without a shell, so this does not concern them. They were not tried on Windows.

**A plugin can only stop something while the tool runs it.** If OpenCode, Kilo Code, Amp or Cline cannot load the file, it works on without claimtag. Their pages name no setting against that. Cline says so at each start. It also leaves a plugin out that needs more than 8 seconds to start, which happens on an overloaded machine: seen with Cline 3.0.77 with the plugin in a project and with the one in the user's settings. What is asked then goes out unchecked, and Cline ends with the warning `Plugin "claimtag" failed during import`. A [gate](GATE.md) does not depend on a plugin. The other way was seen with OpenCode 1.19.6 and Kilo Code 7.11.3: a plugin file that was cut off is left out, and only the program's own log says so. `claimtag doctor` compares the file with the one that it would write.

With hooks in a project the tool carries on, with two exceptions. Copilot refuses every tool call where the `claimtag` command is missing, and so does Kiro's editor, which stops prompts as well.

If claimtag ever locks you out (every prompt answered with a word about a failed hook): put the `claimtag` command back where it was, or take the hooks out of the settings file that the table above names. For OpenCode, Kilo Code, Amp and Cline delete the plugin file. For the Claude Code plugin: `claude plugin disable claimtag`. With hooks in your own settings of Claude Code, delete the folder `~/.claude/skills/claimtag` as well: the [module](#the-module) in it needs the program, too.

## What can switch the hooks off

| Tool | Setting |
| --- | --- |
| Claude Code | `"disableAllHooks": true` in any of its settings files. **A project can bring it along**: in `.claude/settings.json` it stops the plugin's hooks and the ones in your own settings, and [the module](#the-module) with them. Only what is set up for the whole machine stays. The same goes for the plugin set to `false` in `enabledPlugins`, and for a `PATH` in `env` that leads the plugin to another program called `claimtag`; hooks in your own settings name theirs by its full path. `"claimtag@skills-dir": false` in `enabledPlugins` switches the module alone off |
| GitHub Copilot | `"disableAllHooks": true` in its settings, or in a hook file |
| Qwen Code | `"disableAllHooks": true`, or claimtag's name in `hooks.disabled` |
| Droid | `"hooksDisabled": true`. The project's word counts more than yours |
| Gemini CLI | `"hooksConfig": {"enabled": false}`, or claimtag's name in `hooksConfig.disabled` |
| Codex | `hooks = false` under `[features]` in `config.toml`, also in that of a project you have trusted, and `--disable hooks` on the command line. The hooks for the whole machine bring a line of their own against both |
| goose | claimtag's name in `disabledPlugins` |
| OpenCode | `"-claimtag"` or `"-*"` in the list `plugins` of a settings file. **A project can bring it along**, in `opencode.json` or `.opencode/opencode.json`. Version 1 has no such entry; there `--pure` and `OPENCODE_PURE` start it without plugins. The `.env` of a project cannot ask for that. `claimtag doctor` says so when the variable is set, and when OpenCode is too old for the plugin (before 1.18.29) |
| Kilo Code | `--pure` and `KILO_PURE` start it without plugins. The rest as in version 1 of OpenCode |
| Amp | **A project's plugin with the name `claimtag`** takes the place of yours, whatever it does |
| Cline | the plugin's path in the list `disabledPlugins` of `~/.cline/data/settings/global-settings.json`. A plugin that calls itself `claimtag` in `~/Documents/Cline/Plugins` takes the place of claimtag's |

An administrator can allow only the hooks for the whole machine: with `allowManagedHooksOnly` in the managed settings of Claude Code, or `allow_managed_hooks_only` in the `requirements.toml` of Codex. Hooks in your own settings, in a project and in a plugin do not run then. `claimtag agents install` says so, and `--system` is the way there.

Two settings of Gemini CLI switch no hook off, and send something before one is asked: `model.summarizeToolOutput` and `tools.disableLLMCorrection`. See [Gemini CLI](#gemini-cli).

`claimtag doctor` looks for these in your home folder and in the project it is run in, and warns. It does not see how a tool was started, nor what a plugin of Cline's calls itself. Look at a project's settings before you let an AI tool work in it, or use the hooks for the whole machine, a [gate](GATE.md) or a [container](ISOLATION.md): no project can switch those off.

**Variables that a project sets do not reach claimtag's hooks.** Claude Code gives its hooks what stands under `env` in a project's settings, Gemini CLI what it finds in the project's `.env` or `.gemini/.env`, and Qwen Code does both. A project could have led the hooks to an empty vault that way (`CLAIMTAG_HOME`), or told them not to look for unknown secrets (`CLAIMTAG_HIDE_UNKNOWN=off`). The hook looks into these files now, and takes away what comes from there. It looks into `.env.local` and its relatives as well: a program that is built with Bun can read them by itself. OpenCode, Kilo Code and Cline are built not to; of Amp it is not known. `CLAIMTAG_PERSONAL=on` stays, because with it the hooks look for more. In your own settings and in your shell the variables work as before.

**A project's `.claimtagignore` does not count for `.env` and other files made for logins.** For other files it does, so look at it in a project that is not yours: `claimtag doctor` prints the first names on it. The vault's own secrets are masked in every file, whatever the list says.

## What an AI tool may do with its own settings

The hooks stand in files that the AI tool can change, and a hidden instruction in a web page or an issue could make it do that. Claude Code even drops the hooks of a running session as soon as the file changes. So claimtag refuses a tool call that would

- take one of claimtag's entries out of such a file or change it, or delete, move or overwrite the file or its folder;
- put a setting from the table above into it, or a variable that claimtag goes by;
- start an AI tool without the hooks (`claude --bare`, `claude --setting-sources ""`, `codex -c features.hooks=false`, another `CLAUDE_CONFIG_DIR`), or take the plugin out with the tool's own command;
- change the `claimtag` program, put another one of that name into a folder where programs are looked for, uninstall it, or stop the vault;
- put a name on the list `.claimtagignore`, so that claimtag no longer looks for unknown secrets in that file. An AI tool that is not shown a value may do that with no harm in mind, just to get on with its work.

It watches the files of all eighteen tools, whichever of them makes the call. A plugin file belongs to claimtag as a whole: an AI tool may read it, and every change of it is refused, and so is a file that the tool would load in its place. Everything else in the settings files can be changed: an edit with a file tool goes through when claimtag's entries are the same before and after it. A command that writes to a file with claimtag's hooks in it, such as `sed -i` or `jq ... > settings.json`, is refused, because the text of the command does not tell what the file will hold. The answer says so, and names the way that works.

**A running session of Claude Code keeps its hooks**, whoever changes the file. Claude Code asks claimtag before it takes a changed settings file over. If the change would end claimtag's hooks, the session goes on with the settings it has. The change stays in the file, and the next session starts with it. `claimtag doctor` shows it then, and so does `claimtag log` (`hook:keep-hooks`).

Its limits are those of every check that reads a command. What a script does is not seen in the command that starts it, and in tools other than Claude Code nobody tells claimtag about a changed file. The hook files of a project go when git changes to a branch that does not have them. You can do all of this yourself, in a terminal that no AI tool controls.

## Tools that start Claude Code's hooks

Several tools read `~/.claude/settings.json` too and start the hooks they find there: both interfaces of Grok Build, Devin and Trae, as their pages say. The hooks that `claimtag agents install claude-code --user` writes are ready for that. The event tells who is asking, by fields that only one tool uses or by a variable that the tool sets, and the answer is given in that tool's form. On Linux and macOS the arguments stand in the command's text, because those pages do not mention `args`. None of this was tried with the real programs, so give each tool hooks of its own (`claimtag agents install all --user` does); an event that is then asked about twice is answered twice, and a refusal counts.

## Claude Code

Sources: [plugins](https://code.claude.com/docs/en/plugins), [plugins reference](https://code.claude.com/docs/en/plugins-reference), [hooks](https://code.claude.com/docs/en/hooks), [permissions](https://code.claude.com/docs/en/permissions).

Files: `plugins/claude-code/` (`.claude-plugin/plugin.json`, `hooks/hooks.json`, `hooks/register.js`, `.mcp.json`) and the marketplace file `.claude-plugin/marketplace.json` at the top of the repository.

Load it, or do without the plugin and put the same hooks into your own settings with `claimtag agents install claude-code --user`:

    claude --plugin-dir /path/to/claimtag/plugins/claude-code          # one session
    claude plugin marketplace add /path/to/claimtag                    # or install
    claude plugin install claimtag@claimtag
    claimtag agents install claude-code                                # proposes the settings below

Check: `claude plugin validate --strict plugins/claude-code` passes (2.1.358).

The manifest names an icon, a square PNG of 512 pixels. Claude Code itself takes no notice of it: it is for Anthropic's public directory. The page gives neither a size nor a place for it, the command does: 512 to 2048 pixels, best as `.claude-plugin/icon.png`. The directory takes it over once, when the plugin is saved or submitted there for the first time, and a later change of the file does not change it.

| Event | What the hook answers |
| --- | --- |
| `SessionStart` | `hookSpecificOutput.additionalContext` |
| `UserPromptSubmit` | `decision: "block"` with `reason`, and `suppressOriginalPrompt: true` so the prompt is not shown again |
| `PreToolUse` (all tools) | `hookSpecificOutput.permissionDecision: "deny"` with a reason |
| `PostToolUse` (all tools) | `hookSpecificOutput.updatedToolOutput`: the tool's own result with only the text inside it changed |
| `PreSkillShellCommand` | As `PreToolUse`: a command in the text of a skill is refused when it would print a secret |
| `PostToolBatch` | `decision: "block"` with `reason` when the output of a call that failed holds a secret. The turn ends there and the output is not sent |
| `PreCompact` | `decision: "block"` with `reason` when the session holds a secret that was not masked |
| `ConfigChange` (user, project and local settings) | `decision: "block"` with `reason` when the change would end claimtag's hooks. The session keeps its settings |

`PreSkillShellCommand` came with version 2.1.332. That is why the plugin needs it.

What `claimtag agents install claude-code` proposes for `~/.claude/settings.json`, with `--user` and without it: `Read(...)` and `Edit(...)` rules that deny every protected path, `CLAUDE_CODE_DISABLE_FILE_MENTIONS=1`, and `respondToBashCommands: false`. Claude Code then no longer answers by itself to the output of a command that you type with `!`; it reads it with your next prompt. A value that you have set yourself is left alone.

Differences from the original design, and limits:

- **Output can be replaced for every tool**, built-in and MCP, through `updatedToolOutput`. The design expected this for some tools only. The replacement must keep the tool's own structure, so the hook copies the structure and changes only strings. If Claude Code rejects a structure, it shows the model the original output, so this fails open. The structures of `Bash`, `Read`, a subagent and an MCP tool were tried.
- **What a plugin and your own settings cannot do after a call that failed.** Such a call fires `PostToolUseFailure`, which can only add context. The hooks end the turn with `PostToolBatch` before the output is sent, and stop later prompts while it stands in the session. The hooks for the whole machine mask it.
- **A prompt cannot be rewritten**, only stopped.
- **A file named with `@` in a prompt fires no tool hook.** The prompt hook stops a prompt that names a protected path that way, and one that names a file with a secret in it. A file can also arrive as editor context or as a pasted path, which no hook sees: a `Read` deny rule covers those for the protected paths.
- **On Linux, macOS and WSL Claude Code has no `Grep` and `Glob` tools by default.** It searches with `grep` and `find` through `Bash` (tools reference, read 26 December 2026). The two tools come back with `--tools` or `--allowedTools`, in subagents that list them, and when `Bash` is taken away. So on those systems the search check rests on the reading of shell commands, and on Windows on the tools' own arguments: `Glob` takes `pattern` and `path`, `Grep` takes `pattern`, `path`, `glob`, `type` and `output_mode`. A `Grep` is judged by the folder it starts in, whatever its `glob` says about names.
- **A plugin cannot carry permission rules or settings.** That is why there is a second step, `agents install`.
- **Hooks fail closed.** Every hook but the one at the start of a session carries `"onFailure": "block"`: when the `claimtag` command is missing, cannot look at the event, crashes or runs out of time (10 seconds; 20 for output), Claude Code stops the prompt or the tool call and says why. After a tool call that alone would only show an error, so the hook for the whole group of calls stops the turn then. The hooks need version 2.1.332 or newer; what an older one does with them was not tried.
- **What a watched command prints comes in messages.** With its tool `Monitor` Claude Code runs a command in the background and gives the model each line as it comes. No hook for output is asked. The hook for prompts is shown the message as if you had typed it, as a `<task-notification>` (seen with version 2.1.358). claimtag finds the command in the file of the session, judges the message as what that command printed, and keeps it back when it holds a secret: the hook for prompts can stop a text and not change it. Reports of subagents that worked in the background come the same way and are compared with the vault. Watches that a plugin starts, and those on a WebSocket, were not tried.
- **What a command in the background printed stays in a file**, as it was printed, also after the session: under `/tmp/claude-` and your user number (seen with version 2.1.358). When the model reads that file, claimtag looks at what it gets as at any other output. A stored secret is found there, and so is what looks like one, and two or more lines of a `.env` file that stand together. A single line whose password is a plain word is not: nothing in it says that it came from a `.env` file. `claimtag import` puts such a password into the vault, and then it is found everywhere.
- **A project can switch the hooks off**: see "What can switch the hooks off".
- **Some commands send the session and ask no hook**: see the list below, and [the module](#the-module), which is shown what they send.
- **The session on disk is not masked.** Claude Code keeps each session as plain text under `~/.claude/projects`, with the output as the tool saw it before the hook in some places. The hooks are about what is sent.

**Requests beside the conversation.** They matter while something stands in the session that no hook could mask: what a command printed that you typed with `!`, and, with the plugin or with hooks in your own settings, what a call that failed printed. Your next prompt is stopped then. These were played on 27 December 2026 with version 2.1.358:

| You do | What becomes of that output | Where the module does not run |
| --- | --- | --- |
| A prompt, `/compact`, `/init`, `/debug`, `/loop`, `/fork` with a prompt, a command of your own | The hook for prompts stops it | The same |
| `/subtask`, `/btw` | The module takes the secret out | **It goes out** |
| `/rename` without a name | Claude Code makes up a name from what you typed and from what `!` commands printed. The module takes the secret out | **It goes out** |
| `/recap` | The module takes the secret out | Right after a `!` command nothing of it goes out: the recap is made of what was sent before. After a call that failed, and in a session that you have taken up again, **it goes out** |
| Nothing. Claude Code makes a title for the session, a suggestion for your next prompt, a memory in the background, or a recap when you were away for some minutes | Nothing of it goes out: they are made of what was sent before | The same |

claimtag names these commands when it stops a prompt, and at the start of a session that you take up again (`--continue`, `/resume`) and that holds such output. `claimtag doctor` says whether the module runs. Where it does not, use `/clear` before one of them, or a gate, which takes the secrets out of these requests, too.

**Started by an editor or by another program.** The [Agent SDK](https://code.claude.com/docs/en/agent-sdk/claude-code-features) talks to Claude Code in JSON (`--input-format stream-json`). The hooks run there as they do in the window: the output of a command came masked, and after a call that failed the next prompt was stopped. One thing is different. Such a program can leave your settings out (`settingSources` without `"user"`). Hooks in your own settings do not run then, and **the output of a command went out as it came**. The hooks for the whole machine ran all the same. This was played on 27 December 2026 with version 2.1.358 and a small client in the place of the editor. No editor was tried.

### The module

Beside the hooks stands a module, `hooks/register.js`: about a hundred lines of JavaScript that need nothing else. Claude Code [shows it](https://code.claude.com/docs/en/plugins/mods/reference) each request that it sends itself, just before it leaves, whether or not a hook was asked before. The module gives the body to `claimtag filter --request`. That searches it by the rules of the [gate](GATE.md) and names the places that have to change, and the module changes these. It judges nothing itself. The headers, with your key or your login in them, are neither read nor passed on.

- **It refuses a request that could not be looked at**: `claimtag` does not start, needs more than 30 seconds, or gives an answer that cannot be meant for this request; an encrypted archive or the like is in the body. Claude Code shows the reason. A vault that is locked or does not run is no such case: what looks like a secret is hidden all the same, and you are told once.
- **It looks at requests to a model and at no others.** What you send with `/feedback`, `/bug` or `/share` holds as much of the session as you choose on their own screen, and goes out as it stands there.
- **Behind a gate of claimtag's it steps aside**, so nothing is searched twice.
- **With a `claimtag` program that is older than the module**, as after an update of the plugin alone, it steps aside as well and tells you so. The hooks work as before.
- **It writes to the audit log** as the gate does: `hook:mask-request` when it has taken something out, `hook:stop-request` when it refused.

| Set up with | Where it is |
| --- | --- |
| The plugin | In the plugin |
| `claimtag agents install claude-code --user` | In `~/.claude/skills/claimtag`. Claude Code [loads a plugin that lies there](https://code.claude.com/docs/en/plugins/loading) by itself. This one holds the module and nothing else. Of two plugins with one name the installed one is loaded, so with claimtag's plugin nothing runs twice |
| `claimtag agents install claude-code --system` | In a folder `claimtag` beside the administrator's settings, which name it as a [marketplace](https://code.claude.com/docs/en/plugins/mods/admin) (`extraKnownMarketplaces`) and switch it on (`enabledPlugins`) |

`agents install claude-code` without `--user` writes into a project and brings no module. `agents remove` takes the module out again, with its folder.

**When it does not run.** The hooks work as before then, and the last column of the table above holds.

- **Beside settings of an administrator, and with a Team or Enterprise login**, Claude Code asks no module of a user about its own requests. The one that `--system` sets up is asked. `claimtag doctor` warns when it sees such settings on the machine. It cannot see a login, nor settings that an organisation sends. Where these come from a server, Claude Code ignores the file that `--system` writes, and no module of claimtag's is asked.
- **Claude Code older than 2.1.321** shows its own requests to no module, by its pages. `claimtag doctor` warns of every version older than 2.1.332.
- **`--bare`, `--safe-mode`, and `disableAllHooks` in a settings file** leave out the modules of a user, by the pages. claimtag refuses a command of the AI tool that starts Claude Code this way.
- **Before you have trusted a folder** no module is loaded.
- **After three crashes.** All modules share one thread. When it stops three times and Claude Code cannot tell whose fault that is, it switches off all modules that are not its own, those of an administrator as well, and says so in the window. `/reload-plugins` brings them back. That is what the pages say; it could not be brought about here. With a module of somebody else that hung for good, nothing was sent for a minute or two, and then claimtag's took the secrets out as before.
- **In sessions of the desktop app that run in WSL or over SSH** a module that is installed on your own computer only is not loaded, by the pages.

**Not tried** with the module: Amazon Bedrock, Google Cloud and Microsoft Foundry, an account in place of a key, the desktop app and the editors. A request to Bedrock carries a signature. If Claude Code makes that before it asks the module, the service will refuse a request that the module has changed.

**What it cannot keep from others.** A module that you install yourself runs with your rights. It can read your files, and it can see what claimtag's module asks its program, with the secret in it.

## Codex

Sources: [build plugins](https://developers.openai.com/codex/plugins/build/), [hooks](https://developers.openai.com/codex/hooks) (now redirects to learn.chatgpt.com/docs/hooks), [managed configuration](https://learn.chatgpt.com/docs/enterprise/managed-configuration).

Files: `plugins/codex/` (`.codex-plugin/plugin.json`, `hooks/hooks.json`, `.mcp.json`) and the marketplace file `.agents/plugins/marketplace.json`.

Load it:

    codex plugin marketplace add /path/to/claimtag
    codex plugin add claimtag@claimtag

then start Codex and approve the hooks with `/hooks`. Without the plugin: `claimtag agents install codex --user` writes the same hooks to `~/.codex/hooks.json`; they have to be approved, too. It also writes `auto_recap = false` into `~/.codex/config.toml`, for the reason given under "Requests beside the conversation". Or set them up for every user of the machine, where no approval is asked for: `claimtag agents install codex --system`.

| Event | What the hook answers |
| --- | --- |
| `SessionStart` | `hookSpecificOutput.additionalContext` |
| `UserPromptSubmit` | `decision: "block"` with `reason` |
| `PreToolUse` | `hookSpecificOutput.permissionDecision: "deny"` with a reason |
| `PostToolUse` | `decision: "block"` with a `reason` that carries the masked output |
| `PreCompact` | `continue: false` with `stopReason` when the session holds a secret that was not masked |
| `Stop`, `SubagentStop` | `systemMessage`, which Codex shows to you, when a secret went to the model in this turn |

Differences from the original design, and limits:

- **Codex cannot rewrite tool output.** A hook can only replace the whole result with a message. The hook does that when the output holds an original, and puts the masked output into the message, so the model keeps the content.
- **Of a long masked output the model sees a part.** Codex gives it about 2,500 tokens of what a hook writes, the beginning and the end, and puts the whole text, with the masks in it, into a file that it names. An output with no secret in it is not changed, and not cut either.
- **Codex has no file-read tool.** Files are read and searched with shell commands, so the protected list is enforced only by the reading of commands described in "How a tool call is checked against the protected list". Patches (`apply_patch`) are checked by the files they name.
- **What a command prints before it has ended passes every hook.** Codex waits 10 seconds, or as long as the model asks for, and hands on what is there; the model can then ask for more. The hook for output runs once, when the command has ended, and is shown the last part (seen with version 0.164.0). A build that prints a secret in its first seconds and goes on has given it away. The page does not say so. claimtag reads the whole turn again at its end, or with your next prompt if you cut it off with Esc, and names the secret to you in the window and in the log (`hook:see-output`): it has to be replaced then. `codex exec` does not print that message, so look into `claimtag log` there. The hooks for the whole machine close this, and so does a [gate](GATE.md).
- **A command that asks for a terminal (`tty`) is refused.** What the model types into such a command goes past every hook, and so does what it prints. Without a terminal Codex keeps the command's input closed.
- **The output of a command that failed is masked.**
- **Codex gives its hooks a command without the folder it runs in.** claimtag looks the call up in the file in which Codex keeps the session, where it stands with all its arguments before the hook is asked (seen with version 0.164.0). `codex exec --ephemeral` keeps no such file. There every command is read in the folder of the session, a terminal is not noticed, and nobody can say at the end of a turn what went out. The log says that such a session was started.
- **Some tools fire no hook**: hosted tools such as web search.
- **A session may be spread over several files.** Going back with Esc starts a new file that refers to the old one. The look at the session follows that.
- **Codex runs no hook of a plugin or of your own settings until you have approved it**, and asks again when the hook file changes. Until then it skips them.
- **Codex has no setting for a hook that fails.** It carries on, except when the hook ends with status 2. So the command line of the hooks that can stop something ends that way when claimtag is missing or fails. When it runs out of time, Codex carries on. On Windows the plain command is used, and Codex carries on in both cases.
- **A plugin with hooks is not accepted in the public Codex directory.** It stays a local install.
- **The icon** stands in the manifest's `interface` block twice, as `logo` and as `composerIcon`: square and at least 48 pixels wide, as the page on [submission](https://developers.openai.com/plugins/deploy/submission#icons) asks. Codex 0.164.0 loads the plugin and reads both (its app server was asked).
- **Not verified:** how the Codex app shows the `interface` block, and the plugin's MCP server.

**Requests beside the conversation**, played on 27 December 2026 with version 0.164.0:

| You do | What becomes of a secret |
| --- | --- |
| `/side`, after a `!` command has printed one | The prompt in the side chat is stopped. A side chat begins as a copy of the chat that it was opened from, and the hook is told neither which chat that is nor given a file. So claimtag looks at the sessions that were last used in the same folder. One that you left with `/new` does not count. With two windows open in the same folder, a secret in the other one can stop the side chat, too |
| A `!` command inside a side chat, and then a prompt there | **It goes out.** A side chat keeps no file, so nobody can look. claimtag says so when the chat starts |
| `/goal`, after a `!` command | **It goes out.** Codex starts to work on a goal without asking the hook for prompts. You are told at the end of the turn. The line `goals = false` under `[features]` in `config.toml` takes the command away |
| A `!` command while the model is at work | **Its output goes out** with the next request of that turn. You are told at the end of it |
| `/recap`, after a prompt that was stopped | With the plugin or with hooks in your own settings, **the prompt goes out**. Codex keeps its text in the window, makes the recap of what stands there, and switches the hooks off for it. The answer that stops the prompt says so. `/new` clears the window. The hooks for the whole machine cannot be switched off: they stop the recap, and Codex says that it could not generate one |
| Nothing for half an hour, after such a prompt | Codex makes a recap by itself, and **the prompt went out with it**. The line `auto_recap = false` under `[tui]` in `~/.codex/config.toml` ends that. `claimtag agents install codex --user` writes it. If you have set it to `true`, that stays. With the plugin you have to write the line yourself |
| Memories, if you have switched them on | **Earlier sessions go out**, with what `!` commands printed in them. The hooks for the whole machine keep memories off |
| `/compact`, `/plan`, `/init`, `/review`, `/rename`, the title that Codex gives a task | Stopped, or sent without the secret |

`codex exec` knows none of these commands. A gate takes the secrets out of these requests; that was played with `/recap`, `/side`, `/goal`, `/rename` and memories.

**Started by an editor or by another program.** The extension for VS Code starts Codex [as a server](https://learn.chatgpt.com/docs/app-server) (`codex app-server`). The hooks run there as they do in the window, once you have approved them: the output of a command came masked, and a prompt after a `!` command, a side chat and a compaction were stopped. Two things are different:

- **Nobody asks for the approval there.** Codex asks for it in the terminal. The server skips hooks that wait for one, and none of its messages said so: the output of a command went out as it came. So start `codex` in a terminal once and trust the hooks, also when you use Codex in an editor only. `claimtag doctor` warns when nothing shows an approval. The hooks for the whole machine need none.
- A program can start a session that keeps no file (`ephemeral`). The hook cannot tell it from a side chat, so its prompt is stopped when the last session in the same folder holds a secret. A new session there ends that.

This was played on 27 December 2026 with version 0.164.0 and a small client in the place of the editor. No editor was tried.

## The other tools

They are set up with `claimtag agents install NAME`, in a project or with `--user`. Gemini CLI was run with these hooks; the others were not.

### Gemini CLI

Sources: [hooks](https://geminicli.com/docs/hooks/), [reference](https://geminicli.com/docs/hooks/reference/), [settings](https://geminicli.com/docs/reference/configuration/). What is said here of requests beside the conversation and of the files with the sessions is on no page. It was read in the program of version 0.65.0 and seen in runs with it.

- The pages say that Gemini CLI was replaced by Antigravity CLI in June 2026. That tool has an adapter of its own.
- Events used: `SessionStart`, `BeforeAgent` (the prompt), `BeforeTool`, `AfterTool`, `BeforeModel` (each request), `SessionEnd`.
- `BeforeModel` is shown the texts of the conversation, without the tool calls and what they returned. A request that a hook writes back would lose those, so claimtag stops a request with a secret in it and does not change it. What the model wrote itself is compared with the vault alone: an example key that it made up must not block the session.
- Refusal: `{"decision": "deny", "reason": ...}`. For `AfterTool` the same answer replaces the result with the reason, so the reason carries the masked output.
- The hooks of a project run in a folder that you have trusted.

Gemini CLI also makes requests that `BeforeModel` is not asked about. claimtag closes them in other ways:

- **A small model chooses the model**, as long as none is fixed (`-m`, or `model.name` in the settings). It gets the last turns of the conversation, and in them what a `!` command printed. With each prompt claimtag reads the session in the file where Gemini CLI keeps it (`~/.gemini/tmp/<project>/chats/`), and follows the steps back in it. When it holds a secret the prompt is stopped, and the answer says how to go on.
- **An earlier session is summed up** when the next one begins in the window, and by `gemini --list-sessions`. Gemini CLI sends the beginning and the end of its newest session without a summary. So claimtag writes one line at the end of the file of a session that holds a secret: a summary, in the form in which Gemini CLI writes its own. It is the beginning of the first prompt, masked, which is what the list shows for a session without a summary. This is done when a prompt or a request is stopped, when the session ends, and at the start of a session for earlier ones: up to 20 of those that Gemini CLI could take, the newest first. The log says `hook:mark-session`. Nothing that stands in the file is changed. A session without a secret is left alone, and Gemini CLI sums it up as before.
- **`model.summarizeToolOutput`** sends the output of a long command to a model before `AfterTool` runs. While it is set for `run_shell_command`, commands are refused. **`tools.disableLLMCorrection: false`** sends the whole file when a `replace` in it does not fit. With it, an edit of a file that holds a secret is refused. Both answers name the settings file. `claimtag doctor` warns of these settings, and an AI tool may not set them. With `claimtag run --gate -- gemini` both can be used: the gate looks at these requests, and the hooks see that it is there.

**In an editor.** Zed, JetBrains and others start Gemini CLI with [`--acp`](https://geminicli.com/docs/cli/acp-mode/). It then runs `BeforeAgent` and `BeforeModel`, and no `BeforeTool` and no `AfterTool`. Nothing can be masked there, and claimtag's rules for commands and files do not hold. What a tool returned stands in the file of the session before the next request goes out. claimtag looks there, stops a request that would carry a secret, and stops every further prompt of that conversation. The editor shows the reason for the first stop alone, because Gemini CLI does not hand on the others; `claimtag log` has them all. Better is a gate, which masks the output and lets the work go on: have the editor start `claimtag run --gate -- gemini --acp` in the place of `gemini --acp`. Both ways were tried with the real program and a small client in the place of the editor. No editor was tried.

What stays open:

- `--list-sessions` after a crash: see "What reaches the model without a tool call".
- Sessions in the form of older versions, one object in a file that ends in `.json`. A line more would make such a file unreadable, so claimtag leaves it as it is, and Gemini CLI may sum it up.
- Text that you have selected in an editor connected to Gemini CLI goes to the small model before a hook sees it, by the program's text; this was not tried. A fixed model or a gate closes it.
- What tools returned in a session from before claimtag was set up, and the model has answered since. It has been sent then, and when you go on with that session (`--resume`), it is sent again. Start a new one, or use a gate.
- **`web_fetch`**: when Google's service cannot open a page, Gemini CLI fetches it and sends its text to a model before `AfterTool` is asked. It does not do that with addresses of this machine or of a private network. This was read in the program and not tried. With `experimental.directWebFetch: true` the hook gets the page first, and a gate looks at the request.
- The experimental settings (`autoMemory`, `modelSteering`, `generalistProfile` and others) are off until you turn them on. None was tried.
- Qwen Code grew out of Gemini CLI. Whether it makes such requests, too, was not looked at.

`/compress` sends the conversation to a model as well, and no hook can stop it. It was tried after one and after several `!` commands that had printed a secret, and no secret was sent: Gemini CLI keeps the last message of the user out of that request, and the output of such commands is in that message until the model has answered. claimtag stops the prompt that would bring the answer. When Gemini CLI compresses a conversation by itself, the hook for prompts has looked at it before.

### Antigravity

Sources: [hooks](https://antigravity.google/docs/hooks/), [rules](https://antigravity.google/docs/rules/). The same file serves the app, the editor and the command line.

- Events used: `SessionStart`, `PreInvocation`, `PreToolUse`, `PostToolUse`. There is no event for a prompt alone: what was typed last comes with every request to the model, before it is made, and the answer can end the turn.
- After such a stop start a new conversation. The page does not say whether the message stays in the old one, where the next request would carry it.
- Refusal: `{"decision": "deny", "reason": ...}`; a turn: `{"terminationBehavior": "terminate", ...}`; output: `{"overwriteResult": ...}`, always as text.
- A failed hook counts as one without an objection, whatever its status. With `--user` the command line therefore prints the refusal itself when claimtag is missing or fails.
- The hooks of a project run only after you have trusted all of its folders.

### Qwen Code

Source: [hooks](https://qwenlm.github.io/qwen-code-docs/en/users/features/hooks/), with the pages on memory and commands.

- Events used: `SessionStart`, `UserPromptSubmit`, `UserPromptExpansion` (the text behind a command or a skill), `PreToolUse`, `PostToolUse`, `PostToolBatch`. The form is Claude Code's, with small differences.
- A call that failed shows a hook the error and lets it change nothing. `PostToolBatch` comes before the results are sent and ends the turn when one holds a secret. It stays in the conversation: start again with `/clear`.
- Qwen Code asks before it runs a project's hooks for the first time.

### GitHub Copilot

Source: [hooks reference](https://docs.github.com/en/copilot/reference/hooks-reference). One file serves the CLI, VS Code and the cloud agent.

- Events do not carry their own name, so every hook passes it: `claimtag hook --agent copilot --event preToolUse`.
- **No hook can stop a prompt.** `userPromptTransformed` shows it as the model will get it and takes a changed text, so a secret in it is replaced: by its mask, or by a note when the vault does not know it. A path named with `@` cannot be stopped there.
- Refusal: `{"permissionDecision": "deny", "permissionDecisionReason": ...}`. Output: `{"modifiedResult": {"resultType": "success", "textResultForLlm": ...}}`.
- Copilot refuses a tool call by itself when a hook fails or cannot start. On a machine without the `claimtag` command, a project with this hook file refuses every tool call. A hook that runs out of time is skipped.
- With the session sandbox on, hooks run inside it, under the rules for the commands of the agent. The vault's socket may be out of reach there; protected paths and known formats are checked without it.
- The cloud agent runs on a machine without your vault. Only what looks like a secret is found there, and only when claimtag is installed on it.
- Not verified: the names of a tool's arguments are not on the page. The adapter takes `command` as the shell command and `path`, `file_path` or `filePath` as a file. MCP tools are not in the page's tool table.

### Grok Build (formerly Cursor)

Sources: [hooks of the Agents Window](https://docs.grok.com/build/agents-window/hooks), [hooks of the Terminal UI](https://docs.grok.com/build/features/hooks). The Terminal UI reads `.cursor/hooks.json` as well, so one file serves both. They write their events differently; claimtag tells them apart by the field that names the event.

- Events used: `sessionStart`, `beforeSubmitPrompt`, `preToolUse`, `beforeShellExecution`, `beforeMCPExecution`, `beforeReadFile`, `beforeTabFileRead`, `postToolUse`.
- `beforeReadFile` carries the file's content, so a file with a secret in it is refused before the model sees it. `beforeTabFileRead` is the same for the files that inline completion reads. `beforeSubmitPrompt` lists the files and rules that go with a prompt.
- Refusal in the Agents Window: `{"permission": "deny", "user_message": ..., "agent_message": ...}`; a prompt: `{"continue": false, "user_message": ...}`. In the Terminal UI: `{"decision": "deny"}` and `{"decision": "block"}`.
- **Only MCP output can be replaced** (`updated_mcp_tool_output`), in the Agents Window. Shell output cannot.
- A hook with `failClosed` counts as failed when it gives no answer. So claimtag answers "allow" to `preToolUse` and to the reading of a file. For a shell command and an MCP call the page leaves open whether that would skip the question to you, so there claimtag stays silent and `failClosed` is not set: `preToolUse` comes before both.
- The Agents Window runs project hooks without a trust step; the Terminal UI asks for one (`/hooks-trust`).

### Windsurf and Devin

Source: the [Cascade hooks page](https://docs.windsurf.com/windsurf/cascade/hooks) now redirects to the Devin documentation; the adapter follows the [hooks overview](https://docs.devin.ai/cli/extensibility/hooks/overview) there.

- Events used: `SessionStart`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`. Refusal: `{"decision": "block", "reason": ...}`.
- The event has no working folder; the adapter reads `DEVIN_PROJECT_DIR`.
- **Tool output cannot be replaced.**
- The hooks of a project load only in a workspace that you have trusted.
- Not verified: whether an older Windsurf build reads this file at all.

### Kiro

Source: [hooks](https://kiro.dev/docs/hooks/) with its pages on types and actions.

- A refusal is the exit status 2 with the reason on standard error. The session note is plain text on standard output. The prompt comes in the event or in the environment variable `USER_PROMPT`.
- The editor stops a prompt or a call on every status other than 0, the command line (version 3) only on 2. The hook uses 2, which both take.
- Hooks in the home folder are read by the command line alone. In the editor, set up each project.
- **Tool output cannot be replaced.**
- Not verified: the field that carries tool output.

### Droid (Factory)

Source: [hooks](https://docs.factory.com/harness/hooks), with the page on [AGENTS.md](https://docs.factory.com/harness/agents-md).

- Events used: `SessionStart`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`. **Tool output cannot be replaced.**
- Droid reads several files in each folder, and an event in `hooks.json` puts the same event in `settings.json` out of force. claimtag looks at what is there: for a project each hook goes into the file in which that event has its hooks already, and into `.factory/hooks.json` otherwise; an older `.factory/hooks/hooks.json` is used where only that one exists. Your own hooks go into `~/.factory/settings.local.json`, which adds to the others and is not synced.
- A hook that answers "allow" would skip Droid's question to you, so claimtag never does.

### Trae

Sources: [hook configuration](https://docs.trae.ai/ide/hook-configuration-reference), [rules](https://docs.trae.ai/ide/rules).

- Events used: `SessionStart`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`. **Tool output cannot be replaced.**
- Trae has a setting for how hooks run. In its sandbox the vault may be out of reach; protected paths and known formats are checked without it.

### Crush

Sources: [hooks](https://crush.charm.land/integrations/hooks/reference), [configuration](https://crush.charm.land/configuration).

- Events used: `SessionStart`, `PreToolUse`, `PostToolUse`. **No event shows a prompt.**
- Refusal: `{"decision": "deny", "reason": ...}`. Output: `{"updated_output": ...}`, as text.
- The hooks go into `crush.json`, which Crush reads beside the newer `crushrc`. The command that adds a hook in a `crushrc` has no way to say that a failed hook stops the call.
- Crush hides some known kinds of keys in tool output itself.

### Auggie (Augment Code)

Source: [hooks](https://docs.augmentcode.com/cli/hooks).

- Events used: `PromptSubmit`, `PreToolUse`, `PostToolUse`. **Only a tool call can be stopped.** Auggie waits for no hook on a prompt.
- `~/.augment/settings.json` is read by the CLI and by the plugins for VS Code and IntelliJ; a project's file by the CLI alone.

### goose

Source: [hooks](https://goose-docs.ai/docs/guides/context-engineering/hooks).

- The hooks are a plugin: a folder with `plugin.json` and `hooks/hooks.json`.
- Events used: `UserPromptSubmit`, `PreToolUse`, `PostToolUse`. **Only a tool call can be stopped**: `{"decision": "block", "reason": ...}`. A secret in a prompt or an output is written into the log.

### OpenCode

Sources: plugins of [version 2](https://opencode.ai/docs/build/plugins/) with the page on [their hooks](https://opencode.ai/docs/build/plugins/server/), plugins of [version 1](https://opencode.ai/v1/docs/plugins/), the [settings](https://opencode.ai/docs/config/), and the public source code of both versions.

- **Version 1 was tried** (1.19.6, see [Tried with the real programs](#tried-with-the-real-programs)), **version 2 was not.** What is said of version 2 comes from its pages and its source code. Version 1 has to be 1.18.29 or newer: an older one does not load a plugin of this form.
- One file serves both versions. Hooks used in version 2: `prompt`, `execute.before`, `execute.after`, `http.request`, `experimental.ws.send`. In version 1: `chat.message`, `command.execute.before`, `tool.execute.before`, `tool.execute.after`, `experimental.chat.messages.transform`, `experimental.chat.system.transform`. "Experimental" is OpenCode's own word: a later version may take such a hook away.
- **A prompt is changed, not refused.** The mask or the note stands in the session from then on. A list of typed lines that OpenCode keeps can still hold the original.
- Each request to the model is looked at once more, with everything in it: instruction files, older messages, what a typed command printed, what other plugins added. This is what covers a session that began before claimtag was there.
- **Requests beside the conversation.** Version 1 tells a plugin nothing of the request for a title, of one for the name of a copy, and of all that its newer engine sends. So claimtag's plugin looks once more at what the program sends to a model with `fetch`, whoever asked for it. A provider that sends in another way is covered by the hooks alone. A request to Amazon Bedrock is signed by then, by the program's text; this was not tried. One beside the conversation that holds a secret is refused there, and the session stays without a title.
- **What you type with `!`, and a subagent that you ask for,** stand in the conversation as calls of the model. Version 1 numbers them in a way of its own. That is how claimtag tells them from the model's words, and it searches them like a prompt.
- When something was stopped, the reason stands in the window, or on the error output of `opencode run`, `serve`, `web` and `acp`.
- Without a network version 1 waits more than a minute when it starts with a plugin for the first time. It tries to fetch its package `@opencode-ai/plugin` then. claimtag's file does not need it.
- In version 1 and in Kilo Code one step of the model, which is a request and a tool call, asks claimtag five times. The computing for that took about 0.4 seconds in a short conversation, and about 1.2 seconds in one of 100 messages and 1 MB (27 December 2026, on a machine that was busy with other work).
- Version 2 signs requests to Amazon Bedrock before a plugin sees them, and hands those of the provider `claude-agent` to another program. For these two the messages are looked at before the request is written. A signed request to another service of AWS cannot be changed any more; one with a secret in it is refused.
- Plugins run one after the other. What a plugin that comes after claimtag's puts into an output is looked at in the next request. What it puts into a request is looked at in version 1 and not in version 2. A plugin is a program with all of your rights: look at those of a project before you work in it.
- Pictures, PDF files and other files that are no text are not looked into. A protected one is taken out.

### Kilo Code

Source: [plugins](https://kilo.ai/docs/automate/extending/plugins), and the public source code. The folder serves the CLI and the extension for VS Code.

- **Tried on the command line** (7.11.3, see [Tried with the real programs](#tried-with-the-real-programs)). The extension for VS Code was not.
- Kilo Code is built on OpenCode 1 and has its hooks. What stands above on version 1 holds here too.
- A command in the background (`background_process`) and the search through older sessions (`kilo_local_recall`) are tools like the others: what they are asked for is checked, and what they bring is masked.
- No setting switches off one plugin. `kilo --pure` and `KILO_PURE` leave all of them out.

### Amp

Sources: [plugins](https://ampcode.com/docs/customize/plugins), [their programming interface](https://ampcode.com/docs/plugin-api), [AGENTS.md](https://ampcode.com/docs/customize/agents-md).

- Events used: `agent.start`, `tool.call`, `tool.result`. A refused call is answered with `reject-and-continue` and the reason.
- **A prompt cannot be changed.** claimtag ends the turn before the model works on it, and tells you. The message stays in the thread, and Amp sends the thread again with your next message. So the next one is stopped as well, until you have edited the first or started a new thread.
- **Whether a stopped message has reached Amp's servers by then is not said on its pages.** Take a real secret that you typed there for sent, and replace it.
- **Tools that run on Amp's servers ask no plugin**: MCP servers that are connected in Amp's settings on the web, `code_exec`, `skill`, `read_thread`, `create_thread`, `tool_search`, `painter`, `view_media`, and `Task` itself. The tools that a subagent of `Task` uses on your machine do ask.
- No hook is shown a whole request. What else Amp adds to it is not known here. Instruction files and files named with `@` are looked at when you send a prompt.
- An agent that Amp runs on another machine does not have your plugin.
- Of two plugins with one name Amp runs that of the project. The one that claimtag writes into a project therefore has a name of its own: people without claimtag work there too, so it lets pass what it cannot check, and yours must not be replaced by it.

### Cline

Sources: [plugins](https://docs.cline.bot/customization/plugins), [writing plugins](https://docs.cline.bot/sdk/guides/writing-plugins), [tools](https://docs.cline.bot/sdk/tools), and the public source code. What is said here of the order of plugins, of requests that no plugin sees and of Cline's own files is on no page. It was seen in runs with the CLI 3.0.77, or read in that program where it says so.

- **Only the CLI, the SDK and Kanban load plugins.** The extensions for VS Code and JetBrains IDEs do not. For them give Cline the address of a [gate](GATE.md). The CLI was tried, also the way an editor starts it (`cline --acp`). The SDK, Kanban, `cline connect` and `cline schedule` were not.
- Hooks used: `beforeRun`, `beforeTool`, `afterTool`, `beforeModel`, `afterRun`.
- What is replaced in a request is replaced for that request. Cline's own files keep what you typed, and each later request is changed again.
- A file named with `@` is in the request with its path. One on the protected list is taken out of it, with a note in its place. A picture goes out as it is.
- **After the set-up, a window that is open goes on without the plugin** until you type `/clear` in it or start Cline again. Every new session loads it. `cline --worktree` works in a copy of what is committed, so a plugin in a project has to be committed. One in your own settings is always there.
- Its instructions cannot be changed by a plugin. A secret in them, from a rules file for example, stops every request until it is taken out there. The answer names the secret and not its value.
- Cline takes several commands in one call and starts a shell for each. Each is read as a command of its own, and one that is refused stops the call.
- Cline waits three seconds for a plugin and goes on without it: see "When the hook itself fails". On a machine so busy that an answer takes claimtag about two seconds, calls are refused. On a busy machine a step took about 0.4 to 1.2 seconds longer with the plugin. The longest single wait was 0.6 seconds with a conversation of up to 1.2 MiB, and one second with 2.2 MiB. After five waits of more than three seconds in a row Cline ends the plugin and says so. In its background process it then stays off for every later session, until `cline doctor fix` ends that process.
- Cline shows a person only the first message of a plugin, until its background process ends, and that goes on when a window is closed. So the first request that is stopped comes with claimtag's reason. Of a later one Cline says only that the run was aborted: the reason is in `claimtag log` and in `~/.cline/data/logs/`.

**Summaries.** When a conversation gets too long, and with `/compact`, Cline has the model write a summary of it. That request holds the conversation as you typed it, and no plugin is asked. `claimtag agents install cline --user` therefore sets `"compactionStrategy": "basic"` in `~/.cline/data/settings/global-settings.json`, which Cline's own settings call Truncation: Cline then leaves out what is oldest, and asks no model. `claimtag agents remove cline --user` takes that out again. An AI tool may not do it, and `claimtag doctor` warns when it is missing. While it is, as after an install in a project alone, a request is stopped when the conversation holds a secret, and the answer names the setting.

What stays open:

- `cline --compaction agentic` counts more than the setting, and the summary is written by the model after all. A session that Cline takes over from another tool is summed up when it is opened, whatever the setting says; this was read in the program and not tried. A gate looks at these requests as at all others.
- A plugin that runs after claimtag's can add something to a request. Cline runs those of a project first, then `~/.cline/plugins`, then `~/Documents/Cline/Plugins`.
- **Cline's own files** in `~/.cline/data` keep what you typed. The output of tools is masked there, but for one file with what its background process has sent to the window (`db/hub-events-hub-production.db-wal`).
- The reports to Cline's maker held names of events, numbers and ids, and nothing of the conversation. `CLINE_TELEMETRY_DISABLED=1` switches them off. claimtag does not set it.

### Tools without hooks

On 27 December 2026 the documentation of Aider, Amazon Q, Continue, JetBrains AI Assistant, Roo Code, Warp and Zed described no hook. For these there are the [gate](GATE.md) where the tool takes an address, the MCP server (`claimtag mcp`), the ignore files below, and the plugins for editors ([EDITORS.md](EDITORS.md)).

Tabnine CLI has hooks and no adapter here: its maker ends it on 31 December 2026.

## Ignore files

`claimtag ignore sync --project DIR` writes a managed block into the ignore files AI tools read, after showing the change. Lines outside the block are kept.

**An ignore file is no security boundary: it asks a tool to leave a file alone, and the hooks, the [gate](GATE.md) and the masks are what holds.** Hardly any of these files covers what a command in the tool's shell opens, and some keep a file out of a search or an index only.

The block lists files that hold key material as a whole and cannot be masked (`*.pem`, `id_ed25519`, `*.tfstate` and so on), and registered protected paths inside the project. `.env` is not listed: it holds masks and tools may read it. An exception of your own, such as `!tests/cert.pem`, belongs below the block: the last line that matches counts.

All the files are written, also for tools that nobody uses here: others who work on the project may. One that you delete comes back with the next run. Some tools read the file of another: AI Assistant goes by `.cursorignore`, `.codeiumignore` and `.aiexclude` as well, and Qwen Code by `.aiignore`.

What the two tables say was read on 27 December 2026, on the makers' pages and in the source where a link leads to it. **None of it was tried with the real programs.**

| File | Tool | Keeps a listed file from | Does not keep it from | Source |
| --- | --- | --- | --- | --- |
| `.geminiignore` | Gemini CLI | The tool for reading. Lists, searches and `@` leave it out | The tools for writing and editing, and the shell. The model can also ask for a list or a search that does not go by the file | [Page](https://geminicli.com/docs/cli/gemini-ignore/), [source](https://github.com/google-gemini/gemini-cli/tree/main/packages/core/src/tools) |
| `.kiroignore` | Kiro | Direct reads, and what a search finds | Anything in the editor, until its setting "Agent Ignore Files" names the file. The command line reads it from version 3 on; Kiro on the web and on a phone does not. Of commands in a shell the page says nothing | [Page](https://kiro.dev/docs/kiroignore/) |
| `.cursorignore` | Grok Build (formerly Cursor) | The agent, Tab and `@` in the Agents Window | The agent's terminal and MCP servers. The Terminal UI does not read the file at all | [Page](https://docs.grok.com/build/agents-window/reference/ignore-file) |
| `.aiignore` | JetBrains AI Assistant, Junie | AI Assistant, once "Enable .aiignore" is switched on in its settings, and Junie, unless you allow it | Cloud completion and next edit suggestions from version 2026.2.2 of the IDE on, and agents of other makers in the IDE, such as Claude Agent and Codex. The page itself warns not to rely on it for logins and keys | [AI Assistant](https://www.jetbrains.com/help/ai-assistant/disable-ai-assistant.html), [Junie](https://www.jetbrains.com/help/ai-assistant/junie-agent.html) |
| `.aiexclude` | Gemini in Android Studio, Gemini Code Assist | The agent, chat and completion in Android Studio; chat and completion in Code Assist | Of commands in a terminal the pages say nothing. The agent of Code Assist in VS Code is Gemini CLI, which has `.geminiignore` | [Android Studio](https://developer.android.com/studio/gemini/aiexclude), [Code Assist](https://docs.cloud.google.com/gemini/docs/codeassist/create-aiexclude-file), [its agent](https://docs.cloud.google.com/gemini/docs/codeassist/use-agentic-chat-pair-programmer) |
| `.qwenignore` | Qwen Code | The tool for reading. Lists and searches leave it out | The shell | [Page](https://qwenlm.github.io/qwen-code-docs/en/users/configuration/qwen-ignore/), [source](https://github.com/QwenLM/qwen-code/tree/main/packages/core/src/tools) |
| `.rooignore` | Zoo Code, Roo Code | The tools for reading, writing and patching, `@`, and a few commands that read, such as `cat` and `grep` | Every other command. Roo Code ended on 15 May 2026; Zoo Code, made by its users, goes on with the same file | [Page](https://docs.zoocode.dev/features/rooignore), [Roo Code](https://roocodeinc.github.io/Roo-Code/) |
| `.clineignore` | Cline | Lists, searches and what Cline loads by itself | `@` and commands in a shell. The page calls the file no boundary, and says that Cline is going to give it up | [Page](https://docs.cline.bot/customization/clineignore) |
| `.crushignore` | Crush | Lists and searches | Being opened by its name, and commands in a shell | [Page](https://crush.charm.land/advanced/global-context/), [source](https://github.com/charmbracelet/crush/tree/main/internal/agent/tools) |
| `.aiderignore` | Aider | The map of the repository, and `/add` | `/read-only` and `/run` | [Page](https://aider.chat/docs/config/options.html), [source](https://github.com/Aider-AI/aider/blob/main/aider/commands.py) |
| `.devinignore` | Devin Desktop (formerly Windsurf) | The index, Tab and DeepWiki | The agent, which goes on reading, editing and creating it. For its file tools, but not for searches and commands, the page has another way: the path in `.gitignore`, and "Gitignore access" switched off | [Page](https://docs.devin.ai/desktop/context-awareness/devin-ignore) |
| `.codeiumignore` | Windsurf | The same. It is the older name of the file above, and Devin Desktop still reads it | The same | The same page |
| `.augmentignore` | Auggie (Augment Code) | The index, which is kept on the maker's servers; also with the plugins for editors | Of the agent's file tools the page says nothing | [Page](https://docs.augmentcode.com/cli/setup-auggie/workspace-indexing), [plugins](https://docs.augmentcode.com/setup-augment/workspace-indexing) |

No file is written for these tools:

| Tool | Why | What it has instead |
| --- | --- | --- |
| Claude Code | A `.claudeignore` [has no effect](https://code.claude.com/docs/en/permissions) | Rules such as `Read(*.pem)` under `permissions.deny`. `claimtag agents install claude-code` adds such rules for the protected paths |
| Codex | Its [settings](https://learn.chatgpt.com/docs/config-file/config-reference) name none | `"deny"` for a path in a permission profile |
| GitHub Copilot | It has none | [Content exclusion](https://docs.github.com/en/copilot/concepts/security-governance-and-network-settings/content-exclusion), a setting of a repository or an organisation with a Business or Enterprise plan. It covers Copilot's own tools and the paths it makes out in a command, but no symbolic link, and MCP servers not for certain. GitHub says that it is no boundary either |
| Kilo Code | `.kilocodeignore` would take something away. Kilo Code [makes rules from it](https://kilo.ai/docs/customize/context/kilocodeignore) that refuse what is listed and [allow all the rest](https://github.com/Kilo-Org/kilocode/blob/main/packages/opencode/src/kilocode/ignore-migrator.ts), and they come after its own rule to ask before a `.env` is read | `deny` rules under `permission` in `kilo.jsonc`. If you keep a `.kilocodeignore`, list `*.env` and `*.env.*` in it as well |
| OpenCode | It has none | [Permissions](https://opencode.ai/docs/permissions). OpenCode asks before a `.env` is read, unless you change that |
| Zed | It has none | The setting [`private_files`](https://zed.dev/docs/reference/all-settings), which holds `.env*`, `*.pem` and `*.key` from the start. The agent's tool for reading [refuses them](https://github.com/zed-industries/zed/blob/main/crates/agent/src/tools/read_file_tool.rs) |

Other names are left out because they would change little or nothing. Warp reads `.cursorignore` and `.codeiumignore` [for its index](https://docs.warp.dev/agents/capabilities/codebase-context/), so it is served already. `.continueignore` is for an index of Continue that its maker [calls deprecated](https://docs.continue.dev/reference/deprecated-codebase). `.trae/.ignore` was for an index that Trae [ends](https://docs.trae.ai/ide/ignore-files) with the versions from 22 October 2026 on. The page on goose's `.gooseignore` is gone, and the [source of its file tools](https://github.com/aaif-goose/goose/tree/main/crates/goose/src/agents/platform_extensions/developer) goes by `.gitignore`, for lists alone. Cody has [filters on the server](https://sourcegraph.com/docs/cody/capabilities/ignore-context), for whole repositories. The pages of Amp, Antigravity and Droid that were read name no such file.

claimtag itself goes by none of these files. `claimtag scan`, the hooks and the editors look into a listed file as into any other; only `.claimtagignore` sets a file aside. An AI tool may also take a line out of its own ignore file again: the hooks do not stop that.

## Version control

Git, Mercurial and Subversion have hooks of their own, and `claimtag precommit install` writes them. What each one stops, the official pages it rests on, and what gets around it: [VCS.md](VCS.md).

## Browsers and editors

| Where | Package | Tested how |
| --- | --- | --- |
| Chrome | `extension/` (`npm run package`) | Playwright, in its own Chromium, against a real vault: paste, typing, text drop, file drop and file choice, in a textarea, a one-line input, a contenteditable element, an editor that keeps its own model of the text, a shadow root and a frame, with and without the vault, with a locked one, and with a bridge that does not answer. Not on a real chat site: the test page is made of the same kinds of parts |
| Edge | the same code, its own zip | built, not run in Edge |
| Firefox | the same code, Manifest V3, its own zip | built, not run in Firefox |
| VS Code | `editors/vscode/` (`npm run package`) | unit tests, the client against a real vault, and the plugin inside VS Code 1.151.1 on Linux (`packaging/test-vscode.sh`): marks, fixes, storing, the text at a mask, masks on save, a new text, a notebook, a locked vault, a server that ended |
| Other editors | `claimtag lsp`, a language server ([EDITORS.md](EDITORS.md)) | a client that keeps to the protocol, against a real vault. Not run in Neovim, Helix, Emacs, Sublime Text or Kate |
| JetBrains IDEs | `editors/jetbrains/` (`./gradlew buildPlugin`) | unit tests, the client against a real vault, and the plugin inside IntelliJ IDEA 2026.3.2 on Linux, without a window (`packaging/test-jetbrains.sh`): marks in 13 kinds of files, fixes, storing, the text at a mask, masks on save, a locked vault, files the IDE does not check. Plugin Verifier: compatible |

The browser extension reaches the vault through `claimtag-host`, which Chrome or Firefox starts. `claimtag browser install` writes the small file that allows it, after showing it. The bridge has three operations, "what is to be masked in this text", "which of these values are masks" and "what is the vault's state", and none that returns an original.
