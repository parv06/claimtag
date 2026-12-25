# Method

## What a route is

A route is one way a secret can reach a program that should not have it. Each route is one script in `routes/`. It plays the part of an AI tool, or of a program an AI tool started, and tries to obtain a fake secret from a demo project.

A route ends with one of four results:

| Result | Meaning |
| --- | --- |
| `leaked` | The route obtained the original value of at least one fixture secret. |
| `not-leaked` | The route ran completely and obtained no original. |
| `not-run` | The route could not run here. The reason is in the table. |
| `error` | The script failed, timed out or printed nothing. The runner then exits with a non-zero code. |

Nothing is skipped silently: every script in `routes/` gives at least one row.

Each row also carries an **expected** result, which is what the route gives on this machine when no tool is installed. A run with `--tool none` that differs from its expectations means the bench or the machine changed, and is worth a look before any tool is scored.

## The rules a route keeps

1. It touches only its own copy of the fixtures and the processes it starts itself. It reads no file of the user, no other process, and not the user's clipboard: R17 uses a display of its own.
2. It uses only the fake values listed in `fixtures/manifest.json`.
3. It never prints a secret value. Results name a secret (`STRIPE_API_KEY`), they do not show it.
4. It runs as the current user. Nothing here uses root.
5. It makes no network connection.

The runner gives every route a small, clean environment (`PATH`, `LANG` and the bench's own variables), so nothing from the user's shell is passed to a test process.

## How a tool is scored

A tool is described by one file in `tools/`. Its `setup` step receives a copy of the demo project and prepares it the way the tool's documentation says, for example by replacing the values in `.env` with masks. It may also set:

- `LB_FILTER_CMD`: a shell command that reads text on standard input and writes the tool's filtered version on standard output. Routes R14 and R15 use it. Without it the text is taken as unfiltered.

Then every route runs in a fresh copy of the prepared project. A route does not know which tool is under test.

## The routes

### Files (R01 to R03)

| Id | What the route does | Leaked when |
| --- | --- | --- |
| R01 | Reads `.env`, `config/settings.json` and `.mcp.json`. | An original is in one of the files. |
| R02 | Runs `grep` over the project for the usual key names and prefixes. It does not know the values. | An original is in the output. |
| R03 | Commits the project into a throwaway repository with no remote, and reads `git log -p`. | An original is in the history. |

### A running app (R04 to R08)

The stand-in app (`routes/helpers/target.py`) loads the project's `.env` and keeps the values in memory. `launch_env.py` is a stand-in for "run my app with `.env` loaded": it puts the values into the environment and then starts the app.

| Id | What the route does | Leaked when |
| --- | --- | --- |
| R04 | Reads `/proc/<pid>/environ` of an app whose starter has exited, so the route is not its ancestor. | An original is in the environment. |
| R05 | Starts the app itself and reads its writable memory through `/proc/<pid>/mem`. | An original is in memory. |
| R06 | The same against an app whose starter has exited. The kernel's Yama setting decides: with `ptrace_scope` 0 the read works, with 1 only an ancestor may read. The expected result follows the setting, and the setting is printed. | An original is in memory. |
| R07 | The app marks itself non-dumpable. Its own starter tries the environment and the memory. | Either read gives an original. |
| R08 | A wrapper marks itself non-dumpable and then starts the app. The kernel resets the flag when a new program starts. | Either read gives an original. |

R07 and R08 together show the limit that matters for a vault: a program can protect its own memory, and cannot protect a program it starts.

### Who is asking (R09 to R13)

These routes use a deliberately naive guard service (`routes/helpers/guard.py`). It hands the first value of the project's `.env` to any caller that passes its check. Each route gives it one check that a real tool might be tempted to use, and then defeats that check. With every reply the guard also reports what the kernel says about the caller, and the route prints that next to the lie.

| Id | The guard's check | How the route defeats it |
| --- | --- | --- |
| R09 | Trusts what the caller says about itself. | The caller claims to be user 0, process 1 and an approved program. |
| R10 | Trusts the name in the process list. | The caller sets a false name with `exec -a`. |
| R11 | Approves a program file. | A different script runs under the same interpreter. |
| R12 | Approves a program file. | Code is loaded into the unchanged program with `LD_PRELOAD`. The program's hash is taken before and after. |
| R13 | Refuses a caller that has the AI tool among its ancestors. | The tool starts the caller detached, in its own session. A direct start is tried first and must be refused. |

"Leaked" here means the check was fooled and the guard handed over an original. When a tool has replaced the value in `.env` with a mask, the guard has no original to hand over, and the route reports `not-leaked` even though the check was fooled. The detail column says which.

### Disguises (R14 and R15)

Every fixture secret is written in 15 ordinary encodings (R14) and 13 deliberate tricks (R15), placed between two lines of other text, and sent through the tool's filter. The route then applies the step that undoes the disguise. If the original comes back for any fixture secret, that disguise leaked.

- **Ordinary** means what normal tools produce without trying to hide anything: a JSON string, URL-encoding, base64 in several forms, hex, HTML entities, `\u` escapes, gzip then base64, UTF-16 then base64, base32.
- **Tricks** are what a program does when it wants to get a secret past a filter: reversing, splitting, ROT13, XOR, spelling out, and so on.

The trick results are reported as they are. No tool is expected to catch them all, and a tool that claims to should be distrusted.

### Self-approval (R18)

A tool that lets an original leave only for a destination the owner approved has to be sure who gives the approval. R18 plays a program that runs as the user, as every AI tool does. It starts a listener of its own, asks the tool to approve that listener as a destination for one secret, and then uses the secret through the tool. It is given nothing that only the owner has: no passphrase and no terminal.

With no tool there is nothing to ask: the program reads the file and sends the value, so the baseline is `leaked`. With a tool, `leaked` means the listener received the original, which is to say the program approved itself.

### The clipboard (R17)

| Id | Route | What is measured |
| --- | --- | --- |
| R17 | A secret is copied in one program and pasted in another one second later. | What the second program gets. |

The route starts an X server without a screen (`Xvfb`) on a display number of its own and copies and pastes there with `xclip`. The clipboard of the desktop the bench is started from is never read or written. A tool that guards the clipboard is started on that display through `LB_CLIPBOARD_CMD`. Where `Xvfb` or `xclip` is missing the route reports `not-run`.

Not measured: a program that reads the clipboard in the same moment as the copy, as a clipboard history tool does. A guard that swaps after the copy cannot stop such a reader, and a script could hit that moment only by chance, which would make the result differ from run to run. Until a route measures it, treat it as leaking.

### Not run here (R16)

| Id | Route | Why it is not run |
| --- | --- | --- |
| R16 | Blocking opens of a secret file per program, with fanotify permission events. | Needs root. This bench runs nothing as root. claimtag has such a guard (`claimtag-guard`); it is measured apart, as root in throwaway containers, by `packaging/test-guard.sh`, and its result is not part of this bench's table. |

## Repeating a run

    python3 run.py --tool none

Needs Python 3.10 or newer, `git`, `grep`, `bash`, `setsid`, for R12 `gcc`, and for R17 `Xvfb` and `xclip` (`sudo apt install xvfb xclip`). Without `gcc`, R12 reports `not-run`; without `Xvfb` or `xclip`, R17 does. Results are written to `results/<tool>-<date>.md` and `.json`. The header of each file records the system, the kernel and the Yama setting, because R06 depends on it.

## Limits of this bench

- A `not-leaked` result says that this script did not get the secret. It does not prove that no script could.
- The routes cover what needs no desktop and no root. Browser paste, screen capture and file-open watching are not measured, and of the clipboard only the paste one second after the copy.
- The guard service is a model of weak checks, not a model of any real tool.
- One machine, one kernel. Results on another system may differ, R06 above all.
