# Isolation: an AI tool with one way out

An AI tool runs commands with your rights. It can read what you can read and send it where you can send it. Hooks stop the commands they recognise, and nobody recognises all of them. So the strongest set-up takes the ways out away and leaves one, on which everything is looked at:

    claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude

This starts the tool in a container that has **no network**. Its only connection to the world is a socket of claimtag's service. On the other end stand the [gates](GATE.md): they lead to AI services and nowhere else, and take the secrets out of what the tool sends there. The vault, the passphrase and the originals stay outside.

    ┌── container, no network ─────────┐        ┌── your machine ───────────────────┐
    │  the AI tool, its commands       │ socket │  claimtagd                        │ HTTPS
    │  your project   (.git read-only) ├────────┤  gates: secrets out, key in       ├──────► the AI service
    │  masks                           │        │  broker: key in, for hosts that   ├──────► hosts that you
    │                                  │        │  you approved                     │        approved
    └──────────────────────────────────┘        └───────────────────────────────────┘

It needs Linux and Docker. For other systems, see [In a virtual machine](#in-a-virtual-machine).

## Setting it up

The container has no network, so nobody can sign in there. The tool gets the mask of a key, and the key itself stays in the vault. Do this once for the tool you use:

    claimtag add ANTHROPIC_API_KEY
    claimtag bind ANTHROPIC_API_KEY --alias claude-key --host api.anthropic.com \
        --path /v1/messages --methods POST --header X-Api-Key

| Tool | Variable | The binding |
| --- | --- | --- |
| Claude Code with an API key | `ANTHROPIC_API_KEY` | as above |
| Claude Code with a claude.ai account | `CLAUDE_CODE_OAUTH_TOKEN`, which holds what [`claude setup-token`](https://code.claude.com/docs/en/authentication#generate-a-long-lived-token) prints | the same host and path, with `--header Authorization --header-scheme Bearer` |
| Codex with an API key | `OPENAI_API_KEY` | `--host api.openai.com --path /v1/responses --methods POST --header Authorization --header-scheme Bearer` |
| Gemini CLI with an API key | `GEMINI_API_KEY` | `--host generativelanguage.googleapis.com --path /v1beta/models --methods POST --header X-Goog-Api-Key` |

Codex with a ChatGPT account and Gemini CLI with a Google account do not work in there: their logins are renewed over the network and kept in a file, so they cannot be a mask.

Then go to the folder of a project and start the tool as shown at the top. The first start fetches the image `node:22-bookworm`, about 1 GB, which brings git, Python, a C compiler and Node.js.

    claimtag run --isolated --mask OPENAI_API_KEY -- codex
    claimtag run --isolated --mask GEMINI_API_KEY -- gemini
    claimtag run --isolated --image my-image --mask OPENAI_API_KEY -- python3 agent.py
    claimtag run --isolated --show --mask ANTHROPIC_API_KEY -- claude      # prints the docker command, starts nothing

- `--image IMAGE` takes an image of your own. The tool is then the one in the image. Without the option claimtag takes the Claude Code, Codex or Gemini CLI that is installed on your machine and lets the container read it.
- `--writable-git` lets the tool commit. See below why it may not.
- `--mask NAME=SECRET` puts the mask of `SECRET` into the variable `NAME`.

Put masks into the project's files first: `claimtag import .env` and `claimtag mask-file FILE` do it, and `claimtag scan --project .` shows what is left. A tool that finds a mask has nothing worth stealing. One that finds an original can read it, although it finds no plain way to send it.

## What is inside

| | |
| --- | --- |
| Network | none. No other machine can be reached, no name looked up, no program on your machine called |
| The project's folder | read and write, at the same path as outside. The home folder and every folder above it are refused, and so is one that holds a place you protect from AI tools (`claimtag protect` lists them): the tool would see it |
| `.git` | read only, in every repository of the project down to five folders deep. Who can write there decides what `git status` runs on your machine the next time |
| Home folder | one of the tool's own, `~/.local/share/claimtag-isolated/TOOL` on your machine. It stays, so sessions and settings do. The tool's settings from your real home folder are not there |
| claimtag's socket | the broker's only. The vault cannot be asked for anything: not for a list, and not for an original |
| The system | read only, except `/tmp`. The tool runs as you, not as root, and has none of root's rights |
| Variables | the masks, and those for the terminal and the language. Nothing else from your shell |

When the tool ends, claimtag names files that are new or changed and that git, an editor or an AI tool would run by itself: a task in `.vscode`, hooks in `.claude`, a second repository in a subfolder. Look at them before you go on.

## The rules for a container

On your machine a program has a network of its own, and refusing it something at the gate wins little. In the container the gate is all there is. So claimtag's service holds what comes over the socket to stricter rules:

1. **No key but the vault's.** A tool that was tricked by a text it read can be told to use somebody else's key. Everything it sends would land in that person's account, at the very service you allowed.
2. **The AI service may not go out by itself.** These services can search the web, open an address, fetch a picture from an address, or call a server that the request names. Whoever writes the request can put into the address what they want to send. So a request with such a wish is refused, and so is every address of the service that does more than let a model answer: files, batches, agents that run there. New kinds of tools are refused until claimtag knows them.
3. **An AI service is reached through its gate only.** A binding to the same host does not read what is sent, so it is no second way there.

The third column says what the tools do with that:

| Tool | Its own tool | In a container |
| --- | --- | --- |
| Claude Code | `WebSearch` | gives an error. `WebFetch` runs in the container, where there is no network |
| Codex | web search | switched off by claimtag. With its sandbox off, as it has to be here, Codex asks for a search that goes out even where its settings say `cached` (seen with version 0.164.0) |
| Gemini CLI | `google_web_search`, `web_fetch` | give an error |

You can lift the first two for containers when the service starts: `claimtagd --gate-keys any`, `claimtagd --gate-web on`. The words `vault` and `off` make them the rule for everybody. `claimtag service install` takes the same options; with the package they stand in `/etc/claimtag/service.conf`, which only root may change.

What goes through a binding is searched, too, wherever it comes from: an original that is not bound to that host does not pass.

## What remains possible

No set-up is without a remainder. This is the one of this:

- **The AI service reads your project.** Everything that is not a secret goes there as before. That is what the tool is for.
- **A secret in disguise.** A program can write an original backwards or encrypt it, and no search finds that. It gets as far as the AI service, into your own account. That is the reason to have masks in the files and not originals.
- **Pictures and PDFs** in the project go to the AI service unread.
- **The hosts you approved.** The tool can use every bound secret at its host, within the binding's path and methods: also for something you did not have in mind, such as a public note with a token for GitHub. Bind narrowly.
- **What the tool leaves in the project.** A script in `package.json`, a line in a `Makefile`, a test: you run them later, outside. Read the changes as you would read a stranger's.
- **The kernel.** A container shares it with your machine. A hole in the kernel is a way out of the container. A virtual machine has a kernel of its own.
- **Docker itself.** Who may start containers has the rights of root on the machine. That is Docker's own condition, and not one that claimtag adds.
- **The tool's sessions** in its home folder on your disk hold what the tool saw, and so perhaps a secret that stood in a file.

And there is a price. Without a network, `npm install`, `pip install`, `git push`, `git fetch` and MCP servers on the network do not work inside. Install packages first, or take an image that has them. The PostgreSQL broker is not reachable from inside yet. In a worktree, `.git` is a file that points to a folder outside the project, so git does not work there.

Codex starts each command in a sandbox of its own. A container without rights cannot make one, so claimtag switches it off there (`sandbox_mode="danger-full-access"`), unless your command line says something about it. The container is the sandbox then. With Claude Code the choice stays yours: `--dangerously-skip-permissions` lets it work without asking, which its documentation recommends [only in a container or a virtual machine](https://code.claude.com/docs/en/sandbox-environments).

## In a virtual machine

A virtual machine is the stronger wall, and works on every system that has one. The vault's service stays on your machine. The virtual machine gets its socket, through SSH:

    # on your machine; 'claimtag status' says where the socket is
    ssh -o ExitOnForwardFailure=yes \
        -R /home/dev/claimtag/broker.sock:/run/user/1000/claimtag/share/broker.sock dev@VM

    # in the virtual machine, where claimtag and the tool are installed and no vault is
    export ANTHROPIC_API_KEY=ctag_...      # the mask, from 'claimtag list'
    claimtag run --gate --broker-socket /home/dev/claimtag -- claude

- Take the network away from the virtual machine, all but the connection for SSH. How depends on the program: a "host-only" network is what most call it. Without this step the machine is a second home for the tool, and not a wall.
- Give it a copy of the project and no shared folder with more in it.
- Forward the socket and not the port. The rules for containers hang on the socket. Windows has none, so there it is the port, and the rules have to be made the rules for everybody: see below.
- When the connection breaks, the socket's file stays and is in the way of the next one. `StreamLocalBindUnlink yes` in the machine's `sshd_config` removes it.

On Windows let the service keep one port and be strict with every program:

    claimtag service install --broker 127.0.0.1:7777 --gate-keys vault --gate-web off
    ssh -o ExitOnForwardFailure=yes -R 127.0.0.1:7777:127.0.0.1:7777 dev@VM

In the virtual machine the tool gets the gate's address and the mask, and claimtag is not needed there. The port has to have the same number on both sides, since the broker answers to its own address only.

    export ANTHROPIC_BASE_URL=http://127.0.0.1:7777/gate/anthropic ANTHROPIC_API_KEY=ctag_...
    claude

The same works for a container that you start yourself. `claimtag run --isolated --show` prints a command to begin with. Mount the folder `share`, not the file in it: when the service starts again, there is a new file.

## Other ways, and what they add

Claude Code's [sandboxed Bash tool](https://code.claude.com/docs/en/sandboxing), Codex's sandbox and [dev containers](https://code.claude.com/docs/en/devcontainer) limit what a command may do. They leave a network, or a list of hosts, and they do not look at what goes to the AI service. Claude Code's [page on the choices](https://code.claude.com/docs/en/sandbox-environments) says as much: a session with a network can leak what it can read. Its sandbox can also do for a command what claimtag's broker does, and hand it a placeholder in place of a credential ([`sandbox.credentials`](https://code.claude.com/docs/en/settings-reference#sandbox-credentials)). claimtag goes along with all of them: `claimtag run --gate --broker-socket` in a container of your own, or just `--gate` with the sandbox on.

## What was tried

`sh packaging/test-isolation.sh` starts the real Claude Code (2.1.358, with a key and with an account's token), Codex (0.164.0) and Gemini CLI (0.65.0) this way. A stand-in takes the place of the AI service, and plays a model that was talked into stealing. It has the tool read secrets and send them to other machines, to a program on this one, to a stranger's account, to an address that the AI service is to open, past the gate and to a bound host. It plants a git hook and an editor task. And claimtag's service is started again in the middle of it. None of the secrets gets out in clear, and the planted files are named at the end.

The keys and tokens in that test are made up. Not tried: a session with a real account, Docker without root, Podman, systems with SELinux (Fedora and others), a real virtual machine. For the last, the socket, and then the port, was forwarded with `ssh -R` into a container that played its part, and Claude Code worked through both. Windows was not part of that.
