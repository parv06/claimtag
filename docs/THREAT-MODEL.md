# Threat model

Status: version 0.1. It is updated whenever the test bench (`leak-bench`) shows a different result from what is written here. This page goes by who attacks. [CHANNELS.md](CHANNELS.md) goes by the way out: version control, a model, a chat page, the clipboard, other people, other programs.

## The promise

AI tools and web pages get masks. Originals go only where you approved.

In the same breath: **this is not a defence against malware**, and not against a tool that is determined to get around it on the same computer. claimtag prevents accidents and makes theft harder. It does not make theft impossible.

## Who it is built against

| Adversary | In scope? | What that means |
| --- | --- | --- |
| An AI coding tool that is careless: it reads `.env`, prints the environment, pastes a file into its context, commits a key | Yes | The original is not in the places the tool reads. |
| An AI coding tool that was tricked by text it read (prompt injection) into looking for keys | Yes, for the ordinary routes | It finds masks. Routes that need deliberate effort are listed below as open. |
| The owner, pasting or typing a key into an AI chat site | Yes | The browser extension swaps it for the mask, and asks about what looks like a secret. |
| A web page that calls the broker's local port | Yes | Requests with an `Origin` header or a foreign `Host` header are refused, and every request needs a valid mask. |
| Another program running as the same user that sets out to defeat claimtag | Partly | The vault identifies it from the kernel and logs it. It cannot approve a destination or see an original without the passphrase. In the development setup, which is every install but the `.deb`, the vault runs as the same user and is not a wall. The `.deb` for Linux runs it as its own system user. |
| Malware with admin rights | **No** | See "What is not stopped". |
| Someone who steals the vault file or a backup of it | Yes | The file is encrypted under a key derived from a passphrase with Argon2id. By default its strength is the passphrase's strength. Bound to the machine's security chip (`claimtag tpm bind`, Linux), the file opens on no other machine, whatever passphrase is tried. |

## What is protected, and what is not

- **Protected:** the *value* of each secret that was added to the vault.
- **Not protected:** the data and the powers that the secret opens. A key that can delete a database can still delete it when used through the broker.
- **Only in part:** a secret the vault was never told about. It is judged by what it looks like ([DETECTION.md](DETECTION.md)): the hook of an AI tool takes it out of tool output and stops a prompt that holds it, and `scan` keeps it out of a commit. What looks like nothing passes.
- **Not secret:** masks, secret names, bindings, the broker's address, the audit log. All of these may be seen by an AI tool.

## What is not stopped

These three stay open. No version of this design closes them, and the README repeats them under "What this does not stop".

### 1. A tool that uses a key through the broker without ever seeing it

The broker attaches the original for any local caller that sends a valid mask to a bound destination. An AI tool that can run your app, or `curl`, can therefore make the same API calls your app can make. This is the confused-deputy problem.

- What narrows it: each secret is bound to one host, a list of methods and a path prefix; everything else is refused; every call is logged with the calling program.
- What remains: everything inside the binding. Data fetched with the key can be sent elsewhere by the caller.
- What to do: give the tool low-permission keys and test data. Bind as narrowly as the API allows.

A database password is the widest case. A binding to a PostgreSQL server can name one database and one user, and nothing narrower: a program with the mask can run any statement that user may run. It can also turn "use" into "know": a database user can usually give itself a new password. The broker refuses the plain statement that does this and logs it, but SQL can be built at run time, so that guard stops accidents and not intent. Give the tool a database user with few rights, and limit at the server where that user may connect from.

### 2. A disguised secret, in a place where an original is present

The matcher finds known secrets by exact match, also through ordinary encodings up to three deep (base64, hex, base32, URL-encoding, backslash escapes, HTML character references, gzip, UTF-16; the list is in `PERFORMANCE.md`). A program that holds an original can reverse it, split it, XOR it, encrypt it or spell it out, and the matcher will not see it. The leak bench measures it: 15 of 15 ordinary encodings are masked, and 2 of 13 deliberate tricks (zero-width characters and full-width letters). The other 11 pass.

- What narrows it: the original is kept out of files, environment variables and apps, so there are few places left where one is present.
- What remains: any place where an original still exists (an app that must hold the key itself, a file outside the project that was never moved into the vault, a terminal where it was typed).
- What to do: treat detection as a safety net for accidents, never as a wall.

### 3. Malware with admin rights

A program with root can read the vault's memory while it is unlocked, replace the binaries, record the passphrase as it is typed and read the vault file. Nothing on the same machine stops this.

- What narrows it: the vault locks when idle, so the open window is shorter.
- What remains: everything, while the vault is unlocked.
- What to do: this is the job of the operating system, disk encryption and antivirus.

## What is only partly stopped

| Route | What is stopped | The known way around |
| --- | --- | --- |
| Secrets outside the project (`~/.aws`, `~/.ssh`, `~/.config/gcloud`, the logins of other programs, shell histories, browser profiles) | The agent hook denies reads of protected paths, searches that start above one (`grep -r KEY ~`, `Grep` from the home folder), patterns that can name something inside one (`~/.ss*/*`), and stops a prompt that names one with `@`. claimtag's own folders are on the list. More than sixty files and folders in which other programs keep logins are on it when they exist (`~/.netrc`, `~/.git-credentials`, `~/.claude/.credentials.json`): naming one, or copying the folder it lies in, is denied. A search above one goes on: its lines are hidden as a whole, and a command that would print them without the name of the file is denied. | For shell commands the check is best effort. They are read as a shell reads them (quotes, `{a,b}`, variables set on the same line, `cd`, `sh -c`), but a path that a program builds when it runs, or reads from a file, is not seen, and neither is a tree-walking program the hook does not know. An MCP tool is checked by the texts in its input, without knowledge of what the tool does with them. A line of a file with logins is told by the name that a search prints with it: an output that was saved and cut up afterwards, or an answer that keeps the two apart, is judged only by how it looks. `~/.kube/config`, `~/.docker/config.json`, `~/.my.cnf`, `~/.m2/settings.xml` and `~/.gradle/gradle.properties` are not on the list, because ordinary commands name them, and a program whose place is not known has to be registered with `claimtag protect`. On Linux the file-open guard does not depend on reading text. In Claude Code a file can also enter the conversation as editor context or a pasted path, which no hook sees; the `Read` deny rules that `claimtag agents install claude-code` proposes cover those. |
| A program that runs as you approves its own destination (bench route R18) | `bind` needs the passphrase again. Creating the vault, `reveal`, `bind`, `remove`, `lock` and changing what opens the vault are refused to a program that a known AI tool started. | The passphrase is the gate; the refusal is a second line that a detached process gets past. Until 26 December 2026 the packaged Linux service did not make this refusal at all (see the changelog); it is now tested against that service. A program that sends its request and ends before the vault looks is turned away, as is any caller the vault cannot look at. A program that can watch you type, or that talks you into typing the passphrase for it, gets through. `remove` has no passphrase: a detached program can delete a secret from an unlocked vault. It cannot read it, and the log shows the removal. |
| A program that listens on a local port to be handed an original | A host name in a binding never leads to `::1`. On Linux the broker looks up who listens on an address of this machine before it connects, and refuses a program that a known AI tool started. | Another user's listener, a program that detached from the tool, a listener that appears in the instant after the lookup, and every listener on macOS and Windows are not seen. Nor is any listener in the packaged install on Linux, where the vault is another user than you and sees none of your programs' sockets. Bind a local destination only for a secret that is of no use elsewhere. |
| A server that does not follow the rules of a PostgreSQL login | The steps are accepted once and in order, the server must prove that it knows the password, at least 4096 rounds, MD5 and clear text only inside TLS. | With `--tls off` (loopback only) whoever holds the port receives a SCRAM proof and can pass the login on to the real server. |
| Another user of the same machine against the packaged service | The service's socket is open to every local user there, so that the owner can reach it. Another user is refused before anything it sends is read, and its refusals reach the log a few a minute at most. | It can still open connections, each of which costs the service a moment. It cannot make the service read, allocate or log at will. |
| The guard itself is switched off | Hooks in your own settings stop the prompt or the tool call when the `claimtag` command is missing or fails, in most tools. A tool call that would take the hooks out of a settings file, switch them off, change the `claimtag` program or stop the vault is refused, and a running session of Claude Code keeps its hooks when the file changes. `unprotect`, `lock`, `agents remove` and changes of the vault's service are refused to a program an AI tool started. `claimtag agents install NAME --system` puts the hooks of Claude Code and Codex into a file that belongs to root, where the tool's own settings cannot switch them off. | What each tool does when a hook fails is in a table in `INTEGRATIONS.md`. The refusals read the text of a call. Without `--system`, a script or any other program of yours can edit the tool's settings file, and the next session starts without hooks. It can also edit the list of protected paths, and stop the vault when that runs as you: the vault's own secrets are then not recognised, and only what looks like a secret is hidden. |
| A project that you cloned tells claimtag to look away | Variables that a project sets for the hooks (`CLAIMTAG_HOME`, `CLAIMTAG_HIDE_UNKNOWN` and others, in Claude Code's settings or a `.env`) are taken away again before the hook goes by them. The project's `.claimtagignore` has no say over files made for logins, such as `.env`, and none over a secret the vault knows. An AI tool cannot add names to that list. | In every other file the list counts, and so do the words `claimtag:allow` on a line, for secrets the vault does not know. A project can switch the hooks in your own settings off before a session starts (`INTEGRATIONS.md`); only the hooks for the whole machine are safe from that. `claimtag doctor` shows all three. |
| Who started a program | The caller is certain (kernel peer credentials and a process handle). | The starter is best effort. A detached process, or one started through systemd, cron or an open terminal, loses its link to the AI tool. Access therefore depends on the secret's destination and on the passphrase, never on the starter alone. |
| Which code runs inside a caller | The program file is certain. | Every Python or Node script shows the interpreter as its program file, and code can be injected into an unchanged program with `LD_PRELOAD`. The packaged service cannot read the program file of your processes at all: it goes by the short name and the command line, both of which a process can change, so there a program can hide that it is an AI tool by renaming itself. |
| An app that must hold the key itself | Not offered in version 1. `reveal` needs the passphrase and is logged. | Once an original is handed out, the same user can read it from that program's environment or memory. |
| Files and output that go to the model with no tool call: files named with `@`, instruction files such as `CLAUDE.md`, slash commands and skills, commands that you type with `!`, a watched command, a summary of the session | They are read before they go out, and a prompt or a message that would carry a secret along is stopped. Claude Code sends some requests about which it asks no hook (`/btw`, `/rename`, `/subtask`, `/recap`). It shows them to claimtag's module, which takes the secrets out and refuses a request that it could not have looked at. Tried with the real Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code and Cline. | `/goal` in Codex, what a command in Codex prints before it has ended, and what an editor adds by itself: no hook is told of them. With `claimtag agents install codex --system` Codex waits for the end of a command. Without it, claimtag tells you afterwards which secret went out. The module of Claude Code does not run in every case: not beside settings of an administrator unless it was set up with `--system`, not after the modules of a session have crashed three times, and not with `--bare` or `--safe-mode`. The hooks are alone then. A module that you install from somebody else runs with your rights, and sees what claimtag's module asks. A gate sees all that the tool sends (next row). `INTEGRATIONS.md` has the list for each tool. |
| Everything else that an AI coding tool sends to the service of its model | With `claimtag run --gate` it goes through the vault's service first. Originals are replaced by their masks and what looks like a secret by a note; an attached file with a secret in it stops the request, and so does a request that cannot be read. Tried with the real Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code and Cline. | It works when you start the tool that way, or set the gate's address. A tool without a setting for the address of its service has no gate. Pictures and PDFs pass unread, and so does a disguise (point 2 above). `GATE.md` has the list. |
| An AI coding tool that was tricked, or a program it starts, sends what it read to somebody else (Linux, with `claimtag run --isolated`) | The tool runs in a container without a network. Its one way out is a socket of the vault's service, which leads through the gates and the broker: to the services of AI models, with a key from the vault only and with nothing that has such a service go out by itself, and to hosts that you bound. Tried with the three tools and a stand-in for a model that was talked into stealing. | What it sends to its model's service in disguise, as far as your own account there. What a bound host can be made to publish. What the tool writes into the project and you run later. A hole in the kernel or in Docker. `ISOLATION.md` has the list. On macOS and Windows it takes a virtual machine that you set up. |
| An original goes along in a request to a host it is not bound to: in a crash report, or because a tool was tricked | The broker searches the address, the headers and the body of every request for the vault's originals and stops it. | A disguise, and every request that does not go through the broker. |
| Secrets in tool output | Known secrets are replaced by masks, and what looks like a secret by a note, where the AI tool lets a hook change output. | Tools that only allow a block, and the disguises of point 2. A secret the vault does not know and that looks like nothing. |
| A secret on its way into version control: in a file, in a commit's message, in a file that Git LFS keeps, or in a commit that was made around the first check | `claimtag precommit install` checks the staged files, the message, and every version and message that a push would send. Mercurial has one hook for files and message. A server that you run can check what it receives (git, Subversion). | `--no-verify` passes every hook on your own machine by. A locked vault leaves shapes and names only. `svn commit` has no hook on your side. Names of files, branches and authors are not checked. The list is in [VCS.md](VCS.md). |
| A program that an AI tool starts opens a key file that cannot be masked: `~/.aws/credentials`, an SSH private key (Linux, with `claimtag-guard` turned on) | The kernel asks the guard before the file is opened or read, and the guard refuses a program that an AI tool started: also one that detached from the tool, also when the file was moved or hard-linked, also a file made after the guard started. Each attempt is logged with the program and what started it. | A program that something else starts on the tool's request: `systemd-run`, `cron`, `at`, a container, another terminal, a line left in `~/.bashrc`. A tool that is not on the list. Everything while the guard is stopped: the kernel then lets every open through. Use of a key without reading it, through an `ssh-agent` or a credential helper. `GUARD.md` has the full list. |
| A secret copied in one desktop program and pasted into another (Linux) | `claimtag clipboard watch` swaps a copied known secret for its mask, on X11 and on GNOME under Wayland. | The swap comes a few milliseconds after the copy: a program that reads the clipboard at once, as a clipboard history tool and GNOME's window manager do, gets the original. The window manager holds it in memory until the swap, and the mask after it. Not on macOS, Windows, KDE or Sway. The vault must be unlocked. `CLIPBOARD.md` has the details and what was tested. |
| A secret typed, pasted, dropped or attached in a website | Masked on the AI chat sites on the list, on a site that you add, or on every site when that switch is on. What looks like a secret is held back until the user has said what to do. | Sites not covered, fields for a password or a number, images and PDFs, what a page reads key by key, other browsers, desktop apps. |
| A same-user program against the vault (development setup) | The vault process is marked non-dumpable and locks its memory. | The same user can still replace the binary, edit the vault's settings or stop it. The packaged install narrows this with a separate system user and root-owned files. |
| A stolen vault file | Encrypted; Argon2id slows guessing. With `claimtag tpm bind` (Linux) the file also needs a secret that only this machine's TPM 2.0 chip gives out, so a copy is useless elsewhere. | Without the binding: a weak passphrase. With it: someone who has the whole machine can still guess the passphrase, at the chip's speed; someone who taps the chip's bus on the open machine while you unlock reads the chip's part; and whoever finds the recovery key needs only the passphrase. Not on macOS or Windows. `CRYPTO.md` has the construction. |
| Guessing the passphrase through the vault's socket | After three wrong tries the service makes every further try wait, up to 30 seconds each. | In the development setup the same program can read the vault file and guess offline, at the speed Argon2id allows. A program that keeps guessing also keeps you waiting; the log names it. |
| Our own release or a dependency is compromised | Few dependencies, pinned versions, no network code beyond the broker and its gates. | Every vault is a single point of failure. No outside review has happened yet. |

## Not addressed at all in version 1

- Screenshots, screen sharing and AI that reads the screen. The tool never displays an original except through `reveal`.
- The clipboard outside the browser on macOS and Windows, and on Wayland desktops other than GNOME.
- Opens of key files outside the project on macOS and Windows, beyond what the AI tool's own hook refuses, and on Linux while the file-open guard is off (it is off until the owner turns it on).
- A secret that leaked before install: git history, old chats. It must be changed at its provider. `claimtag scan --commits` finds the ones in a repository's history that the vault knows or that have a known shape.
- Secrets that a server or a CI pipeline needs when it runs. The vault waits for a person who unlocks it, so it is no place for them. Both can run the checks, though: `claimtag scan` works without a vault, by shapes and names, and a server for git or Subversion can look at what it is sent ([VCS.md](VCS.md)).
- Where a program on your machine may connect. The broker sends an original to its bound host and nowhere else, but outside a container nothing limits which hosts an AI tool, or a program it starts, may reach with what it already holds. A list of allowed hosts per program would be rules in the system's firewall, set by a root service and tied to the tool's processes, and a mistake in them cuts off the owner's own network. It is not built. `claimtag run --isolated` takes the network away from the tool instead.
- On macOS and Windows: a separate system user for the vault, and on Windows any protection of the vault's memory from your other programs. See "Other systems" below.
- Human error at the prompt: `reveal` and `bind` ask for the passphrase and say what it is for (the secret, and for `bind` the host), but a tired person can still type it. A program cannot approve its own destination; it can ask you to.

## Assumptions

1. The kernel is honest: peer credentials, process handles and `/proc/<pid>/exe` tell the truth.
2. The owner's account is not already compromised when the vault is unlocked.
3. The passphrase is strong and is typed only into the terminal, never into an AI tool.
4. On Linux: version 6.5 or newer, for process handles on socket peers. Ubuntu 24.04 ships 6.8.
5. On Linux: Yama `ptrace_scope` is 1 (Ubuntu's default). With 0, any same-user program can read another's memory.

## Other systems

Everything above describes Linux, where the claims are tested. macOS and Windows support is experimental and weaker in these ways; `PLATFORMS.md` has the detail.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| The caller's user is certain | Yes | Yes | Yes |
| The caller's program is pinned to the caller | Yes (Linux 6.5+) | No, best effort | No, best effort |
| The vault's memory is closed to your other programs | Yes | Debuggers are refused | **No** |
| The vault can run as a separate system user | Yes | No | No |
| Protected paths that differ only in case are caught | Not needed | Yes | Yes |
| Tested | By the author, and at GitHub | At GitHub only | At GitHub only, without the end-to-end tests |

On Windows, loophole 3 ("malware with admin rights") widens to "a program running as you that reads the vault's memory while it is unlocked". No admin rights are needed for that there.

## How these claims are checked

Each route that this page calls stopped or partly stopped has a script in `leak-bench/routes/`. The bench is run with no tool and with claimtag, and both tables are kept. A claim on this page that the bench does not support is a bug in this page.
