# Platforms

claimtag runs on Linux, macOS and Windows. The design is the same on all three: a local vault service, a command line, and a broker that makes the API call for your app. What differs is how each system is asked to do each job, and how far that job can be done.

**How far each one has been tested matters more than anything else on this page:**

| System | State |
| --- | --- |
| Linux | Unit tests, end-to-end tests with the real programs, the leak bench, an install-use-remove test of the `.deb` in a container, and a test of the package's two services under a real systemd, where the vault runs as a user of its own. Developed and run on Ubuntu 24.04. |
| macOS | **Experimental.** The code compiles and passes `go vet` for x86-64 and ARM64. The parts that only read text (the `lsof` reader, folder choice, the launchd file) have unit tests that run on Linux. It has not been run on a Mac by the author. The workflow "platforms" asks GitHub for a Mac of each processor and runs the tests there. In its first runs (25 December 2026) GitHub had no free machine for the job: it waited fifteen minutes twice and was ended. A second workflow, "platforms-retry", now starts such a job again up to three times, and the jobs also run once a week at a quiet hour; that workflow has not been seen to work yet. Its first form could not have: it looked at runs that failed, and a run whose only trouble is a job without a machine ends as cancelled. It now looks at both and goes by GitHub's own note on the job. On 26 December 2026 the tests ran on a real Mac for the first time (macOS 15, x86-64). 23 packages passed and 3 failed, with one test each. Two were tests that assumed Linux (a temporary folder behind a link, a time limit too short for that machine). The third showed a real fault: a caller that hung up before the vault looked came out with no process, and so with nothing against it (see the changelog, "Security"). All three are corrected, and the corrections have **not** run on a Mac yet. The ARM64 machine was given later that day (macOS 26): the same picture, with two of the three failures, the time limit having been enough there. Its tests of the service took almost seven minutes with the race detector on, against a limit of ten, so the job's limits were raised. In the afternoon of the same day the corrected code ran on both Macs: every unit test passed. The end-to-end tests then ran on a Mac for the first time and failed in four places, the same four on both machines. Two showed real faults, both about a folder that is reached through a link, as the temporary folder of macOS is: the rules written for Claude Code named the real folder only and no longer `~`, and `claimtag ignore sync` left a project's protected folders out of the ignore files. Two were tests that described Linux (the clipboard guard, and the handle to the caller's process that only Linux gives). All four are corrected and pass on Linux with the temporary folder put behind a link; they have **not** run on a Mac yet. |
| Windows | **Experimental.** The same: it compiles, passes `go vet`, and its table reader and path rules have unit tests that run on Linux. It has not been run on Windows by the author. The workflow "platforms" runs the unit tests on a Windows machine; the end-to-end tests do not run on Windows yet. Its first runs (25 December 2026) failed in four packages, each time because a test assumed Linux: a path written into JSON unescaped, a user number, a file mode, a link. Those tests were corrected and run under Wine. Wine is not Windows: it has no local sockets and keeps no access lists, so the tests that need either could not be run there. On 26 December 2026 the unit tests ran on a real Windows machine (Windows Server 2025): every package passed but one test of the hook, which showed that a protected file written with Windows' short names was not recognised. That is corrected, together with the other spellings Windows has for a path, and tested under Wine; the correction has **not** run on Windows yet, and the part about junctions cannot be tested under Wine at all. The next run, in the afternoon, had that test green and two others red. The test that compares the version numbers of all parts found no line to read: git on Windows had checked the files out with CRLF line endings. The repository now asks for LF in every checkout (`.gitattributes`). And a test of a caller that has ended waited ten minutes for a call that never came: Windows drops the call of a process that has ended before anything can take it, where Linux and macOS still deliver it. The test now has a time limit and says what holds on Windows. Neither correction has run on Windows yet. |

Until the experimental jobs are green and someone has used it on a real machine, treat macOS and Windows support as a preview.

## How each job is done

| Job | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Where the command line reaches the vault | Unix socket in `$XDG_RUNTIME_DIR/claimtag/` | Unix socket in `~/Library/Application Support/claimtag/` | AF_UNIX socket in `%LOCALAPPDATA%\claimtag\` |
| Who may connect | The socket file is for your user only (mode 0600) | The same | The folder has an access list of its own: you, the system account and Administrators |
| Who is calling, on the socket | `SO_PEERCRED` for the user, and a process handle (`SO_PEERPIDFD`, Linux 6.5+) | `LOCAL_PEERCRED` for the user, `LOCAL_PEERPID` for the process | The peer's process id (`SIO_AF_UNIX_GETPEERPID`), then the user from that process's token |
| Who is calling, on the broker | The kernel's socket table, `/proc/net/tcp` | The system's own `/usr/sbin/lsof`, once per connection | The system's connection table (`GetExtendedTcpTable`) |
| Who listens on a local destination, before an original goes there | The kernel's socket table and the open files of your processes | **Not looked up** | **Not looked up** |
| Keys kept out of swap | `mlock` | `mlock` | `VirtualLock` |
| Keys kept out of crash dumps | `MADV_DONTDUMP`, core dumps off | Core dumps off | Crash dialog off |
| Memory closed to your other programs | Yes: the process is marked non-dumpable | Mostly: debuggers are refused (`PT_DENY_ATTACH`) | **No** |
| Vault as a separate system user | Yes, with the `.deb` | No | No |
| Vault bound to the security chip | Optional: `claimtag tpm bind` uses the TPM 2.0 chip through `/dev/tpmrm0` (`CRYPTO.md`) | No | No |
| Key files closed to what an AI tool starts | Optional root service `claimtag-guard`: fanotify permission events and the kernel's process events (`GUARD.md`) | No | No |
| Start at sign-in (`claimtag service install`) | systemd user unit | launchd agent | A value under `HKCU\...\CurrentVersion\Run` |
| Vault file | `~/.local/share/claimtag/vault.json` | `~/Library/Application Support/claimtag/vault.json` | `%LOCALAPPDATA%\claimtag\vault.json` |
| Audit log | `~/.local/state/claimtag/audit.jsonl` | `~/Library/Logs/claimtag/audit.jsonl` | `%LOCALAPPDATA%\claimtag\audit.jsonl` |
| Protected-path list | `~/.config/claimtag/protected-paths` | `~/Library/Application Support/claimtag/protected-paths` | `%APPDATA%\claimtag\protected-paths` |
| Passphrase prompt | The terminal (`/dev/tty`) | The terminal (`/dev/tty`) | The console (`CONIN$`) |
| Passphrase from a script (`--passphrase-fd`) | Yes | Yes | No |
| Browser bridge is announced by | A file below `~/.config` (Firefox: `~/.mozilla`) | A file below `~/Library/Application Support` | A registry key that points at a file |
| Protected paths compared | Exactly | Without regard to upper and lower case | Without regard to case or to which slash is used |

Set `CLAIMTAG_HOME` to keep the socket, the vault, the log and the list in one folder of your choice, on every system.

## What is weaker outside Linux

Read these before you rely on macOS or Windows.

1. **No separate system user.** On Linux the `.deb` runs the vault as the user `claimtag`, so a program running as you cannot stop it, replace it or read its files. On macOS and Windows the vault runs as you. A program running as you can stop the vault, replace its programs and read the (encrypted) vault file. This is the same as the Linux development setup.

2. **Windows: your other programs can read the vault's memory.** Windows lets one program of a user read the memory of another program of the same user, and this version does not change that. While the vault is unlocked, a program running as you that sets out to read its memory can get the originals. `claimtag status` reports this. Lock the vault when you are not using it (`claimtag lock`), or use Linux for secrets where this matters.

3. **The caller's process is not pinned.** Linux gives the vault a handle to the calling process, so the program name in the log is known to belong to the caller. macOS and Windows give only a number, which is looked up a moment later. The *user* is certain on all three and is what the vault decides on; the program name in the audit log is best effort on macOS and Windows. On all three a caller whose process cannot be looked at, because it has ended or hung up, is turned away.

4. **macOS: the broker asks `lsof`.** macOS has no table of connections that a program may read without special rights. For each new connection to the broker, the vault runs the system's own `lsof` to find the caller. That costs time on the first request of a connection (not measured yet) and it finds only programs of your own user; anyone else is refused as unidentified.

5. **macOS and Windows: a local destination is not looked at.** On Linux the broker refuses to send an original to a program on this machine that an AI tool started (`BROKER.md`, "Destinations on this machine"). That lookup is not written for macOS and Windows yet. There, a binding to `127.0.0.1` or `localhost` reaches whichever program holds the port. The rule that a host name never leads to `::1` holds on all three. The packaged install on Linux is in the same position for another reason: the vault runs as a user of its own and cannot see which of your programs holds a port (`INSTALL.md`, "What the service may do").

6. **Windows needs a recent build.** AF_UNIX sockets need Windows 10 version 1803 or newer. Asking for the peer's process id needs a newer build still. On a build without it the vault cannot identify callers and refuses every request. That is the safe direction, but the tool is then of no use there.

7. **Windows: no passphrase from a script.** `--passphrase-fd` relies on numbered file descriptors, which Windows programs do not inherit in the same way. On Windows the passphrase is typed at the console.

8. **File rights on Windows.** Windows has no mode bits. When the vault creates its folder, it gives the folder an access list of its own with three entries: you, the system account and the Administrators group. The vault file, the socket and the log take their list from the folder. A folder that already exists is not changed: if you point `CLAIMTAG_HOME` at one that other users can open, `claimtag status` prints a warning and it is yours to fix. The same rule holds on Linux and macOS with mode 0700. This code has been compiled and run under Wine, which does not keep Windows access lists; its first real check is the Windows job in CI.

9. **Not available outside Linux:** the `.deb`, the separate-user service, and the `--owner` options of `claimtagd`.

10. **Windows: some names for a file are still not followed.** The hook asks Windows which file a path leads to, so short names, junctions, links, stream names and the prefixes `\\?\` and `\\.\` all end at the same protected file. Three things stay open. A path through a share of this machine is followed only when the machine is written `localhost` or `127.0.0.1`: its other names and addresses are not known to the hook, and nothing on a network path is opened to find out. A wildcard that matches a short name (`SSH~*`) is compared with the long names only. And a path by volume (`\\?\Volume{...}\` or `\\?\GLOBALROOT\...`) is not translated.

11. **macOS: a program is named by the path it was started with.** Linux tells the vault which file a process runs. macOS tells it the path the program was started with, which can be a link or, for a program started as `./tool`, a path that only makes sense in the folder it was started from. The log shows that path as it is. An AI tool is still recognised by the name of its program and by the script it runs, but the rules that go by where a tool is installed see less.

## Hooks, browsers and editors

- **AI tool hooks** are the same program on every system (`claimtag hook --agent NAME`). The files `claimtag agents install` writes are the same; the Copilot hook file carries both a `bash` and a `powershell` command. Which shell tool names each AI tool uses on Windows is taken from its documentation and has not been checked against the running tools.
- **Browser extension.** `claimtag browser install` writes the bridge's file where each system's browsers look for it, and on Windows also sets the registry key. The extension itself is the same package.
- **Editor plugins** look for the vault's socket in the same folders as the command line. The JetBrains plugin can open that socket on all three systems. The VS Code plugin cannot on Windows: Node reads a socket path there as a named pipe, and the vault listens on an AF_UNIX socket, so on Windows the VS Code plugin shows the vault as not running. Neither plugin has been run inside an editor on macOS or Windows.
