# The file-open guard

`claimtag-guard` is a small root service for Linux. The kernel asks it before a protected file is opened or read. A program that an AI tool started is refused. Every other program is let through. Each attempt is logged with the program and what started it.

It is for the key files that cannot be masked, because other programs need the real thing in them: `~/.aws/credentials`, SSH private keys, cloud and registry tokens.

It is installed by the `.deb` and **off until you turn it on**. It is the only part of claimtag that runs as root.

## Why it exists

The AI-tool hooks stop the tool's own file reads, and they catch a shell command that names a protected path. A path that is put together when the command runs gets past them (`cat ~/.a''ws/credentials`, a script, a program that knows where keys live). The guard sits below all of that: it does not look at commands, it is asked by the kernel when the file is opened, whatever opened it.

## Turn it on

    sudo claimtag-guard check                      # reads the settings, says what they cover, changes nothing
    sudo systemctl enable --now claimtag-guard
    claimtag-guard status

To see first what it would refuse, without refusing anything, set `mode observe` in the settings, start it, work for a day, and read `sudo claimtag-guard log --denied`.

To turn it off: `sudo systemctl disable --now claimtag-guard`.

## Settings

`/etc/claimtag/guard.conf`, owned by root. One item per line:

| Line | Meaning |
| --- | --- |
| `~/.aws/credentials` | A file. `~` is the home folder of the owner in `/etc/claimtag/owner` |
| `~/.config/gcloud` | A folder: everything inside it, at any depth, also what appears later |
| `~/.ssh/id_*` | `*` and `?` stand for parts of one name |
| `!~/.ssh/*.pub` | Not this, although a line above covers it |
| `mode enforce` | Refuse and log. `mode observe` refuses nothing and logs what would be refused |
| `owner NAME` | Whose home folder `~` stands for; may be repeated. Without it, the owner of the vault |
| `agent NAME` | A further program to treat as an AI tool, by the name of its program file |
| `rescan 30` | How often, in seconds, everything is looked through again. What appears in the folders is noticed at once; the look is a second line behind that |

After a change: `sudo claimtag-guard check && sudo systemctl restart claimtag-guard`.

The packaged settings cover cloud credentials, SSH and GPG private keys and the usual token files. They leave `~/.npmrc` and `~/.docker/config.json` out, because `npm` and `docker` read them at every start and stop working for an AI tool when they are refused. Take the `#` away if they hold a token on your machine.

Which programs count as AI tools is the same list the vault uses (`internal/identity`): Claude Code, Codex, Cursor, Gemini CLI, GitHub Copilot's command line, aider and others, recognised by the program file, or by the script when they run inside Node or Python.

Two things to know about editors:

- **An editor that is an AI tool as a whole** (Cursor, Windsurf, Kiro, Antigravity) is on the list. Everything started from its built-in terminal then counts as started by the tool, also what you type there yourself. Run `aws`, `gcloud` and `ssh` from another terminal.
- **An AI extension inside a general editor** (Copilot or Cline in VS Code) runs its commands in the editor's terminal. The guard sees the editor there, not the extension, and refuses nothing. Add `agent code` to the settings to count everything started from VS Code; the same then holds for what you type in its terminal.

## What a refusal looks like

The program gets the kernel's ordinary error:

    $ cat ~/.aws/credentials
    cat: /home/you/.aws/credentials: Operation not permitted

and the log gets a line:

    $ sudo claimtag-guard log --denied
    2026-12-26 03:41:07  denied     open /home/you/.aws/credentials  by /usr/bin/cat (process 48211, user 1000)  <- bash <- claude  [Claude Code, process 47990]

The log is `/var/log/claimtag/guard.log`, readable by root and the group `adm`. It holds the time, the path, the program, the programs above it, and the tool. It never holds anything from the file: the guard does not read the files it guards. The file is limited to 16 MiB, with one older file kept.

`git push` over SSH keeps working for an AI tool when your key is loaded in an `ssh-agent`: `ssh` is refused the key file and asks the agent, which signs without handing the key out.

## What it stops

Each of these is a test in `e2e/guard_test.go`, run against the real kernel:

- A program that the AI tool starts, and one that such a program starts, to any depth.
- The AI tool itself.
- A program that **detached** from the tool: started in the background in a session of its own (`setsid`, `nohup`, `&`), with the tool ended. The guard follows the kernel's process events, so the link survives the parents.
- The file under another name: after a move, through a hard link, after a move to a name that the settings take out. The mark is on the file, not on the path.
- A file that appeared after the guard started. A file that is made in place (a new file in a protected folder, a file that a pattern names) is marked before its first byte is written: the kernel asks about the open that makes it. A file that is moved into place (the way many programs save), a new folder in a protected folder, and a listed path whose folders did not exist before are marked when they appear, about a millisecond later.
- A protected folder under another name: after it was renamed, and when the settings name it by a link.
- A read through a file that an ordinary program opened and handed on.
- 150 attempts at the same moment: none gets through, and no ordinary read is held back.

## What it does not stop

- **A program that something else starts on the tool's request.** The guard knows what a tool started, not what a tool asked for. A job given to `systemd-run`, `cron` or `at`, a container started through the Docker service, a command sent into another terminal, a line added to `~/.bashrc` or to a git hook that *you* run later: none of these is the tool's child. The same holds for any tool that looks at who started a program.
- **A program that is not on the list.** The tool is recognised by its program file. An AI tool the list does not know is an ordinary program until you add an `agent` line.
- **Anything while the guard is not running.** If the guard stops or crashes, the kernel lets every open through: it fails open, by the kernel's design. systemd starts it again within a second. A process that detached from its tool *before* the guard started is not linked to the tool either, so the unit starts early at boot.
- **Use of a key without reading it.** `ssh` through an agent, a cloud command through a credential helper: the tool can still act with your access. The guard protects the credential, not the access.
- **The first millisecond of a file that is moved into place.** Moving and linking a file needs no open, so the kernel does not ask. A program started by the tool that waits for exactly this moment, and gives the file a second name before the guard has marked it, can read it under that name. Programs that save by "write a new file, then rename it" open this moment at every save. A file that is made under a name the settings do not list, and then renamed, can also be read under its first name while it is being written.
- **A flood of process events.** If the machine starts processes faster than the guard can follow, the kernel drops events. The guard notices, says so in the journal and reads the process table again; a program that detached in that moment is no longer linked to its tool.
- **A rarely used system call.** A program that has already detached and then makes a child with `clone(CLONE_PARENT)` gets a child that the kernel reports as someone else's. Compiled code written for the purpose can do this; shells and ordinary programs do not.
- **Inside a container that has its own process numbers**, the kernel gives no process events. The guard says so at start (`claimtag-guard status` repeats it) and falls back to looking at a program's living parents: a detached program then gets through. This is measured too: the second run of `packaging/test-guard.sh`.
- **Memory mapping of a file that was handed over while open.** Reads are checked, mapped pages are not.
- **Root**, and anything that can stop the service or edit its settings.

It also has a cost you will notice: an AI tool can no longer run `aws`, `gcloud`, `kubectl` or `gh` with your stored login. That is the point of it, and the reason it is off until you decide.

## How it works

- **Asking.** Linux fanotify permission events (`FAN_OPEN_PERM`, `FAN_ACCESS_PERM`). The guard marks each protected file, and each folder that holds one, and the kernel then holds every open and read of them until the guard answers. The event queue has no limit: with a limit, a flood of opens would overflow it and the kernel would let the overflow through.
- **Noticing.** inotify reports what is made in a marked folder or moved into it, and what is made on the way to a listed path that does not exist yet. The guard marks it then. Every 30 seconds it also looks through everything again.
- **Who is asking.** The kernel gives the process and a handle on it. The guard reads its program file from `/proc` and checks through the handle that it is still the same process.
- **What started it.** The kernel's process events (the "proc connector") report every process start, program start and end. The guard hands the tool's name down at each start, so a child keeps it whatever becomes of its parents. It also looks at the living parents, which covers a shell that turned into the tool after it started something.
- **Answering quickly.** One loop reads, decides from memory and `/proc`, and answers; the log is written afterwards by another. Opens of unprotected files in the same folder are let through without a look at the process.
- **Answering whatever happens.** When the guard stops answering, the kernel lets everything through, so a program must not be able to make it wait. Finding out who asks has a limit of two seconds; after that the answer is no. A command line is read only where it can name the tool (a script run by Node or Python), with a limit of a quarter of a second, and a program whose command line cannot be read in that time is refused. A fault while answering is answered with no.
- **Staying alive.** The guard tells systemd every few seconds that it still answers: that no question is waiting, or that one was answered since the last time. A guard that is kept busy stays alive; one that answers nothing is started anew by systemd after 20 seconds, and the kernel releases every program that waited. systemd never gives up starting it, gives it a share of the processor that a user's programs cannot take away, and keeps it from being chosen when memory runs out.

The unit gives the service five capabilities and nothing else: to be asked by the kernel, to receive process events, to see other users' programs, to find files in your folders, and to hand its log to the group `adm`. It has no network access.

## What was tested

| Where | What | Result |
| --- | --- | --- |
| Ubuntu 24.04 container on kernel 7.0, as root with only the unit's five capabilities, sharing the machine's process table (`packaging/test-guard.sh`, first run) | Everything under "What it stops", with the regular look set an hour away so that only the marking at the moment of appearing can explain the result; observe mode, stopping, the status and log commands, the messages to systemd, a named pipe in a protected folder | Passes |
| The same in an ordinary container (second run) | The same, and that the guard reports the missing process events and that a detached program gets through | Passes |
| Ubuntu 24.04 container with a real systemd 255 as its first process (`packaging/test-units.sh`) | The `.deb` installed; the guard off after the install; started from the packaged unit with every hardening line in force; a stand-in AI tool refused the credentials and the private key and allowed the public key; an ordinary program allowed; started again within a second after `kill -9`; started again by the watchdog when it hangs, and the program that waited let go; `disable`; purge | Passes |
| This machine, as an ordinary user | The process tracker with real processes (`go test ./internal/proctrack/`); the time limits, with stand-ins for a program that does not answer (`go test ./internal/guard/ ./internal/identity/`) | Passes |

systemd rates the unit's exposure at 4.3 of 10 (`systemd-analyze security`); the vault's unit is at 1.5. The guard's rating is higher because it has to run as root with the right to be asked about file opens.

**Not tested:** a real install on a machine with real home folders, and a real AI tool against it (the tests use a copy of the shell under a tool's name); a program that really keeps the system from saying how it was started (on a current kernel no way to build one is known; the limits are tested with stand-ins); the race for the first millisecond of a file that is moved into place; systemd and process events together (a container that runs systemd has its own process numbers, so the kernel gives it no process events: the two were tested apart); a kernel older than 6.6; protected files on NFS, on FUSE file systems or in an encrypted home that is mounted at sign-in; SELinux systems; a machine under heavy load.
