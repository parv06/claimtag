# AI tool integrations

One program answers every tool's hooks: `claimtag hook --agent NAME`. It reads one event as JSON on standard input, decides with the same rules for every tool (`internal/hook/hook.go`), and answers in that tool's own format (`internal/hook/adapters*.go`).

Official pages were read on 25 December 2026. Where a page disagreed with the original design, the page won, and the difference is listed under each tool.

## The seven tools at a glance

| Tool | Stop a prompt | Refuse a tool call | Mask tool output | When the hook cannot run | Set up with |
| --- | --- | --- | --- | --- | --- |
| Claude Code | Yes | Yes | Yes, for every tool | The action is stopped (needs 2.1.295 or newer; before that it carried on) | The plugin in `plugins/claude-code`, then `claimtag agents install claude-code` |
| Codex | Yes | Yes | By replacing the result with a message that holds the masked text | Carries on | The plugin in `plugins/codex` |
| GitHub Copilot | No | Yes | Yes | The call is refused, except when the hook runs out of time | `claimtag agents install copilot` |
| Grok Build | Yes | Yes | MCP tools only; a warning otherwise | Carries on | `claimtag agents install grok-build` |
| Gemini CLI | Yes | Yes | By replacing the result with a message | Carries on | `claimtag agents install gemini-cli` |
| Windsurf | Yes | Yes | No; a warning | Carries on | `claimtag agents install windsurf` |
| Kiro | Yes | Yes | No; a warning | The call is refused | `claimtag agents install kiro` |

The only version this document can name is the one for Claude Code's `onFailure` setting. For the other six, the tool's own page gave no version for its hooks when it was read (25 and 26 December 2026), so use a current release. None of the seven was run against the hooks during the build: the adapters are tested against events written after each official page. The sections below give the details and the limits for each tool.

## What the hook does

| Moment | Action |
| --- | --- |
| Session start | Tells the model that claimtag has joined the session: what a mask is, that originals are not available, how to use the broker, and whether the vault is unlocked |
| Prompt submitted | If the prompt holds a known original, the prompt is stopped and the answer names the mask to use |
| Prompt submitted | If the prompt holds what looks like a secret and is not in the vault, the prompt is stopped. The answer names the line and the kind and never the value. `claimtag:allow` on that line lets it pass |
| Prompt submitted | If the prompt names a protected path with `@` (`@~/.ssh/id_ed25519`), the prompt is stopped: several tools put such a file into the conversation with no tool call for a hook to see |
| Before a tool call | Refuses a file tool or shell command that names a protected path: `~/.aws`, `~/.ssh`, `~/.config/gcloud`, paths added with `claimtag protect`, and claimtag's own folders (the vault, the log, the list of protected paths, the socket) |
| Before a tool call | Refuses a search that starts above a protected path, and a pattern that can name something inside one. See "How a tool call is checked against the protected list" |
| Before a tool call | Refuses a call whose input holds a known original (a file about to be written, a command about to run, a message about to be sent) |
| Before a tool call | Refuses a call that would write a note of claimtag's (`[hidden by claimtag: ...]`) into a file, or run it in a command: the note stands for a real value and would overwrite it |
| After a tool call | Replaces known originals in the output with masks, and what looks like a secret and is not in the vault with a note, where the tool lets a hook do that. The rules are in [DETECTION.md](DETECTION.md) |

If the vault is locked or not running, the protected paths are still refused, what looks like a secret is still hidden, and the session note says that the vault's own secrets are not recognised. A broken event gives no output and exit status 0: the hook command never fails on purpose. What happens when the command cannot run at all is each tool's own decision; see "When the hook itself fails".

Every refusal and every masked output is written to the audit log as `hook:<what>`, with the tool's name as a claim. The answer to the AI tool goes out first. The hook then gives the vault two seconds to take its notes; a vault that hangs loses the note, and the refusal stands.

## How a tool call is checked against the protected list

A protected path is refused whether the call names it or only reaches it. The check works on the call's text and on the folders of this machine; it runs nothing.

| What the call is | How it is read | Refused when |
| --- | --- | --- |
| A file tool (`Read`, `Edit`, `Write`, a notebook) | The path as the system would open it: links are followed, and `..` after a link means the folder above the place the link leads to | The path is a protected path or lies inside one |
| A search for file names (`Glob`) | The pattern, read from the folder the search starts in. `*` stands for any name, also one that starts with a dot; `**` for any number of folders; `{a,b}`, `?` and `[...]` are read as a shell reads them | The pattern can name a protected path or something inside one: `~/.ss*/*`, `*/*.pem` from the home folder, `**/*` from the home folder |
| A search of file contents (`Grep`) | The folder it starts in. Given none, that is the folder the AI tool works in | The folder is inside a protected path, or a protected path lies below it |
| A shell command | As a shell reads it: quotes and escapes taken off, `{a,b}` written out, `$HOME`, `$PWD` and variables set on the same line filled in, `cd` followed, a command inside `sh -c '...'` read as a command of its own | A word names a protected path, a pattern can name one, or a program that goes through a whole tree starts above one |
| A tool whose arguments are not known (an MCP tool, a tool newer than this version) | Every text in its input, however deep, is read as a path. A text under `command`, `cmd`, `script` and the like is read as a shell command, also when it is a list of words. A text under `code` and the like is searched for the protected paths. A tool that is a file search by its name (`search_files`, `directory_tree`) is treated as one | As above |

The programs that count as going through a whole tree: `find`, `bfs`, `fd`, `rg`, `ag`, `ack`, `ug`, `tree`, `du`, `ncdu`, `tar`, `7z`, `rsync`, `git grep`, and with the option that makes them do so `grep -r`, `ls -R`, `cp -r`, `scp -r`, `zip -r`, and on Windows `Get-ChildItem -Recurse`, `Copy-Item -Recurse`, `findstr /s`, `xcopy /s`, `robocopy /s`. The program is looked for where a shell would run it, also after `sudo`, `env`, `xargs`, `timeout` and their like, so `echo find` and `apt install tree` are not searches.

When a search is refused for starting above a protected path, the answer names the folder it started in and the protected path below it, and tells the model to name the folders it needs. Two consequences are worth knowing:

- **An AI tool that works in your home folder cannot search all of it.** `grep -r`, `find .` and `Glob **/*` there are refused, because `~/.ssh` and `~/.aws` lie below. A search of `~/projects` goes through.
- **A protected path inside a project stops searches of the whole project.** After `claimtag protect ./secrets`, `Grep` without a folder is refused in that project; `Grep` in `src` is not. Where you can, keep such files outside the project.

A link inside a project that leads into a protected path is followed for every path the call names, and for the links a wildcard matches on this machine (`cat inn*/id_ed25519`). A search of a whole tree does not follow the links in it, so `Glob **/*.py` in a project that holds such a link is let through, as the search programs themselves do not follow it either.

What this reading cannot see, and no reading of a command's text can:

- A path that only exists when the command runs: built by a program (`python3 -c "..."`), read from a file, or taken from a variable that was set earlier in the session.
- A program that goes through a tree and is not in the list above.
- A file that reaches the model without a tool call. See "Limits that hold for every tool".

On Linux the file-open guard (`claimtag-guard`) is the check that does not depend on reading text: it sees the file being opened, whoever asks. The hook is the layer in front of it.

Limits of the work the hook does for one call: at most 16,384 words of a command are looked up on disk (the rest is still read and compared with the protected list as text), a word longer than 4,096 bytes is not read as a path, 128 folders may be listed to follow wildcards through links, and 512 texts of an unknown tool's input are read as paths.

## Limits that hold for every tool

- **Shell commands are checked by reading their text.** A command can reach a file through a variable, a script, or a program that builds the path itself. The check catches the plain cases (`cat ~/.ssh/id_ed25519`, `$HOME`, `..`, a symbolic link, a path glued to a redirect) and nothing cleverer.
- **A hook runs as the user, beside the AI tool.** The tool, or a program it starts, can read a protected file without calling any tool the hook sees. The hook stops the ordinary route, not a determined one. See `THREAT-MODEL.md`.
- **A secret that the vault does not know is only judged by its looks.** One that looks like nothing passes. What the vault knows is found for certain, in clear or in an ordinary encoding (`PERFORMANCE.md`).
- **A stopped prompt was still typed.** It can remain in the tool's own history files on disk.
- **Sizes.** A tool's output is masked at any depth of its structure, in the names of fields as well as in values. One text of more than 8 MiB is not checked, because the vault takes no more in one message: the rest of the output is still masked, and the audit log gets a line (`hook:mask-output`, or `hook:check-input` for what a tool is about to write). For secrets the vault does not know, 8 MiB of each event are searched, which takes about a second and a half; the log says when there was more. An event of more than 32 MiB is not read at all. Before a tool runs, and for a prompt, such an event is refused with a message that says so, since nothing in it was judged; after a tool has run, its output goes on as it is and the log says so.
- **The `claimtag` command must be on PATH** for the hooks and the MCP server to start. What a tool does when it is not there is in the next section.
- **A program the tool starts can ask the vault for things.** `reveal`, `bind` and `remove` are refused to it, and `claimtag unprotect` refuses to run under it. `bind` and `reveal` need the passphrase as well, which is the gate that holds when the program has cut its link to the tool.

## When the hook itself fails

A guard that disappears without a word is worse than none, so this is what each tool does when the `claimtag` command is missing, crashes or runs out of time. Read on each tool's own page on 26 December 2026; none of it was tried against a live tool.

| Tool | Before a tool call | What claimtag sets | Time limit claimtag sets |
| --- | --- | --- | --- |
| Claude Code | Carries on, unless the hook says otherwise | `"onFailure": "block"` on the prompt, tool-call and output hooks: a failed hook stops the action. Needs Claude Code 2.1.295 or newer | 10 s; 20 s for output |
| Codex | Carries on. No setting changes that | Nothing to set | 10 s; 20 s for output |
| GitHub Copilot | Refuses the tool call when the hook cannot start or fails. Carries on when it runs out of time | Nothing to set | 10 s; 20 s for output |
| Grok Build | Carries on. A per-hook `failClosed` setting exists | Not set: the hook prints nothing when it has no objection, and whether Grok Build counts no output as a failure was not tried | 10 s; 20 s for output |
| Gemini CLI | Carries on. Exit status 2 is the only refusal | Nothing to set | 10 s; 20 s for output |
| Windsurf | Carries on | Nothing to set | 10 s; 20 s for output |
| Kiro | Refuses the tool call on any exit status other than 0 | Nothing to set | 10 s; 20 s for output |

If the Claude Code plugin ever locks you out (every prompt answered with `blocking because onFailure is "block"`): put the `claimtag` command back on PATH, or run `claude plugin disable claimtag`. A vault that is locked or not running does not count as a failure: the hook then answers as described above and the tool works.

## Claude Code

Sources: [plugins](https://code.claude.com/docs/en/plugins), [plugins reference](https://code.claude.com/docs/en/plugins-reference), [hooks](https://code.claude.com/docs/en/hooks), [permissions](https://code.claude.com/docs/en/permissions).

Files: `plugins/claude-code/` (`.claude-plugin/plugin.json`, `hooks/hooks.json`, `.mcp.json`) and the marketplace file `.claude-plugin/marketplace.json` at the top of the repository.

Load it:

    claude --plugin-dir /path/to/claimtag/plugins/claude-code          # one session
    claude plugin marketplace add /path/to/claimtag                    # or install
    claude plugin install claimtag@claimtag
    claimtag agents install claude-code                                # proposes the permission rules below

Check: `claude plugin validate plugins/claude-code` passes (one warning: no icon, which matters only for the public directory).

| Event | What the hook answers |
| --- | --- |
| `SessionStart` | `hookSpecificOutput.additionalContext` |
| `UserPromptSubmit` | `decision: "block"` with `reason`, and `suppressOriginalPrompt: true` so the prompt is not shown again |
| `PreToolUse` (all tools) | `hookSpecificOutput.permissionDecision: "deny"` with a reason |
| `PostToolUse` (all tools) | `hookSpecificOutput.updatedToolOutput`: the tool's own result with only the text inside it changed |

Differences from the original design, and limits:

- **Output can be replaced for every tool**, built-in and MCP, through `updatedToolOutput`. The design expected this for some tools only. The replacement must keep the tool's own structure, so the hook copies the structure and changes only strings. If Claude Code rejects a structure, it shows the model the original output: this fails open, and was not tested against a live session.
- **A failed tool call cannot be masked.** A command that exits with an error fires `PostToolUseFailure`, which can only add context. Its output reaches the model unmasked.
- **A prompt cannot be rewritten**, only stopped.
- **A file named with `@` in a prompt fires no tool hook.** The prompt hook stops a prompt that names a protected path that way. A file can also arrive as editor context or as a pasted path, which no hook sees: a `Read` deny rule covers those, which is why `claimtag agents install claude-code` proposes rules. `CLAUDE_CODE_DISABLE_FILE_MENTIONS=1` (Claude Code 2.1.299 or newer) switches `@` files off altogether.
- **On Linux, macOS and WSL Claude Code has no `Grep` and `Glob` tools by default.** It searches with `grep` and `find` through `Bash` (tools reference, read 26 December 2026). The two tools come back with `--tools` or `--allowedTools`, in subagents that list them, and when `Bash` is taken away. So on those systems the search check rests on the reading of shell commands, and on Windows on the tools' own arguments: `Glob` takes `pattern` and `path`, `Grep` takes `pattern`, `path`, `glob`, `type` and `output_mode`. A `Grep` is judged by the folder it starts in, whatever its `glob` says about names.
- **A plugin cannot carry permission rules.** `agents install` shows `Read(...)` and `Edit(...)` deny rules for every protected path and writes them to a settings file only after a yes. Default file: `~/.claude/settings.json`.
- **Hooks fail closed.** The prompt, tool-call and output hooks carry `"onFailure": "block"`: when the `claimtag` command is missing, crashes or runs out of time (10 seconds; 20 for output), Claude Code stops the prompt or the tool call and says why. Earlier versions of this plugin failed open. Needs Claude Code 2.1.295 or newer; what an older version does with the field was not tried. The session-start hook only adds a note and cannot stop anything.
- **Not verified:** the plugin was validated but not loaded into a live Claude Code session during the build.

## Codex

Sources: [build plugins](https://developers.openai.com/codex/plugins/build/), [hooks](https://developers.openai.com/codex/hooks) (now redirects to learn.chatgpt.com/docs/hooks).

Files: `plugins/codex/` (`.codex-plugin/plugin.json`, `hooks/hooks.json`, `.mcp.json`) and the marketplace file `.agents/plugins/marketplace.json`.

Load it:

    codex plugin marketplace add /path/to/claimtag

then install "claimtag" in the Codex app and approve its hooks with `/hooks`.

| Event | What the hook answers |
| --- | --- |
| `SessionStart` | `hookSpecificOutput.additionalContext` |
| `UserPromptSubmit` | `decision: "block"` with `reason` |
| `PreToolUse` | `hookSpecificOutput.permissionDecision: "deny"` with a reason |
| `PostToolUse` | `decision: "block"` with a `reason` that carries the masked output |

Differences from the original design, and limits:

- **Codex cannot rewrite tool output.** A hook can only replace the whole result with a message. The hook does that when the output holds an original, and puts the masked output into the message, so the model keeps the content.
- **Codex has no file-read tool.** Files are read and searched with shell commands, so the protected list is enforced only by the reading of commands described in "How a tool call is checked against the protected list". Patches (`apply_patch`) are checked by the files they name.
- **Some tools fire no hook**: hosted tools such as web search, and further input to a running command.
- **Codex runs no plugin hook until the user has approved it**, and asks again when the hook file changes.
- **A plugin with hooks is not accepted in the public Codex directory.** It stays a local install.
- **Not verified:** no validation command exists for Codex plugins. The wrapper key of `hooks/hooks.json`, the use of `.mcp.json` for a local command, and the manifest's `interface` block follow the page's description and were not loaded into Codex.

## The five further tools

These are set up per project with `claimtag agents install NAME --project DIR`. The command prints the file it would write, and writes it only after a yes (or with `--yes`). Where the file is shared with the user's own hooks, only claimtag's entries are added.

None of the five was run against the tool itself during the build. The adapters are tested against events written after each official page.

| Tool | Name | File written | Stop a prompt | Refuse a tool call | Mask tool output |
| --- | --- | --- | --- | --- | --- |
| GitHub Copilot | `copilot` | `.github/hooks/claimtag.json` | No | Yes | Yes |
| Grok Build | `grok-build` | `.cursor/hooks.json` (merged) | Yes | Yes | MCP tools only; a warning otherwise |
| Gemini CLI | `gemini-cli` | `.gemini/settings.json` (merged) | Yes | Yes | Yes, by replacing the result with a message |
| Windsurf | `windsurf` | `.devin/hooks.v1.json` (merged) | Yes | Yes | No; a warning |
| Kiro | `kiro` | `.kiro/hooks/claimtag.json` | Yes | Yes | No; a warning |

"A warning" means the secret has already reached the model, and the hook adds a note telling it not to repeat, store or send it. That is a request, not a protection.

The arguments of these tools' own file tools are read by name, as for a tool whose arguments are not known (see "How a tool call is checked against the protected list"). A file search that is given no folder starts in the folder the tool works in, and the hook treats it so when the tool's name is one of `grep`, `glob`, `rg`, `ripgrep`, `find`, `tree`, `search_file_content`, `grep_search`, `file_search`, `codebase_search`, `glob_file_search`, `find_files`, `search_files`, `directory_tree`, `find_by_name` and `semantic_search`. **Not verified:** these names were collected from the tools' pages and from memory, not checked one by one against each tool's current page. A search tool under another name is still refused when the call names a folder above a protected path, as long as its name holds `grep`, `search`, `glob`, `find`, `tree`, `codebase` or `walk`; given no folder, it is let through.

### GitHub Copilot

Source: [hooks reference](https://docs.github.com/en/copilot/reference/hooks-reference).

- Events do not carry their own name, so every hook passes it: `claimtag hook --agent copilot --event preToolUse`.
- Refusal: `{"permissionDecision": "deny", "permissionDecisionReason": ...}`. Output: `{"modifiedResult": {"resultType": "success", "textResultForLlm": ...}}`.
- **A command hook cannot stop or change a prompt.** Prompts are not checked.
- **Copilot fails closed.** A `preToolUse` hook that crashes or cannot start denies the tool call. On a machine without the `claimtag` command, a project with this hook file refuses every tool call. A timeout fails open.
- Not verified: the names of a tool's arguments are not on the page. The adapter takes `command` as the shell command and `path`, `file_path` or `filePath` as a file. MCP tools are not in the page's tool table.

### Grok Build (formerly Cursor)

Source: [hooks](https://docs.grok.com/build/agents-window/hooks). This is the Agents Window format; the Terminal UI reads other files (`.grok/hooks/`) and is not covered.

- Events used: `sessionStart`, `beforeSubmitPrompt`, `beforeShellExecution`, `beforeReadFile`, `beforeMCPExecution`, `preToolUse` (for `Write`), `postToolUse`.
- `beforeReadFile` carries the file's content, so a file that still holds an original is refused before the model sees it. This is the only tool where that is possible.
- Refusal: `{"permission": "deny", "user_message": ..., "agent_message": ...}`; a prompt: `{"continue": false, "user_message": ...}`.
- **Only MCP output can be replaced** (`updated_mcp_tool_output`). Shell output cannot.
- Hooks fail open, and project hooks run without a trust step.

### Gemini CLI

Sources: [hooks](https://geminicli.com/docs/hooks/), [reference](https://geminicli.com/docs/hooks/reference/).

- **The pages carry a notice that Gemini CLI was replaced by Antigravity CLI in June 2026.** The adapter follows the Gemini CLI format and was not tried with the newer tool.
- Events used: `SessionStart`, `BeforeAgent` (the prompt), `BeforeTool`, `AfterTool`.
- Refusal: `{"decision": "deny", "reason": ...}`. For `AfterTool` the same answer replaces the result with the reason, so the reason carries the masked output.
- Not verified: the names of a tool's arguments.

### Windsurf

Source: the [Cascade hooks page](https://docs.windsurf.com/windsurf/cascade/hooks) now redirects to the Devin documentation; the adapter follows the [hooks overview](https://docs.devin.ai/cli/extensibility/hooks/overview.md) there.

- Events used: `SessionStart`, `UserPromptSubmit`, `PreToolUse`, `PostToolUse`. Refusal: `{"decision": "block", "reason": ...}`.
- The event has no working folder; the adapter reads `DEVIN_PROJECT_DIR`.
- **Tool output cannot be replaced.**
- Not verified: whether a Windsurf build reads this file at all, and the fields for the prompt and for tool output, which are on a page that was not read.

### Kiro

Source: [hooks](https://kiro.dev/docs/hooks/) with its pages on types and actions.

- A refusal is the exit status 2 with the reason on standard error. The session note is plain text on standard output. The prompt comes in the environment variable `USER_PROMPT`.
- **Kiro's pages disagree** on which exit status blocks: one says any non-zero status, one says 2. The hook uses 2, which both accept.
- **Tool output cannot be replaced.**
- Not verified: the name of the prompt trigger (the file uses `UserPromptSubmit`), and the field that carries tool output.

## Ignore files

`claimtag ignore sync --project DIR` writes a managed block into the ignore files AI tools read, after showing the change. Lines outside the block are kept.

| File | Tool | How it was checked |
| --- | --- | --- |
| `.geminiignore` | Gemini CLI | official page |
| `.kiroignore` | Kiro | official page |
| `.cursorignore` | Grok Build | research notes only |
| `.codeiumignore` | Windsurf | research notes only |
| `.aiignore` | JetBrains AI Assistant, Junie | research notes only |

The block lists files that hold key material as a whole and cannot be masked (`*.pem`, `id_ed25519`, `*.tfstate` and so on), and registered protected paths inside the project. `.env` is not listed: it holds masks and tools may read it.

An ignore file is a request that a tool honours. It is not a barrier, and GitHub Copilot has none: its content exclusion is set in the repository or organisation settings.

## Version control

Git, Mercurial and Subversion have hooks of their own, and `claimtag precommit install` writes them. What each one stops, the official pages it rests on, and what gets around it: [VCS.md](VCS.md).

## Browsers and editors

| Where | Package | Tested how |
| --- | --- | --- |
| Chrome | `extension/` (`npm run package`) | Playwright, in its own Chromium, against a real vault: paste, typing, text drop, file drop and file choice, in a textarea, a one-line input and a contenteditable element, with and without the vault |
| Edge | the same code, its own zip | built, not run in Edge |
| Firefox | the same code, Manifest V3, its own zip | built, not run in Firefox |
| VS Code | `editors/vscode/` (`npm run package`) | unit tests, and the client against a real vault. Not run inside VS Code |
| JetBrains IDEs | `editors/jetbrains/` (`./gradlew buildPlugin`) | unit tests, and the client against a real vault. Plugin Verifier: compatible with IntelliJ IDEA 2026.3.2. Not run inside an IDE |

The browser extension reaches the vault through `claimtag-host`, which Chrome or Firefox starts. `claimtag browser install` writes the small file that allows it, after showing it. The bridge has two operations, "mask this text" and "what is the vault's state", and none that returns an original.
