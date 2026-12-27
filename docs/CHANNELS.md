# Every way out

A secret leaves a machine on more ways than one. This page goes through them, one after the other: what claimtag closes, how, and what stays open. [THREAT-MODEL.md](THREAT-MODEL.md) has the same picture by attacker and by route, with the known way around each protection.

**There is no "100 %" here.** Every section says what is left, and [one of its own](#why-no-tool-can-promise-it) says why that is so for every tool of this kind.

| Way out | What stands in it | More |
| --- | --- | --- |
| [A file in the project](#files-in-the-project) | Masks in place of originals: there is nothing to read | [SPEC.md](SPEC.md) |
| [Git and other version control](#git-and-other-version-control) | Hooks before a commit and before a push, and a check on a server of your own | [VCS.md](VCS.md) |
| [What an AI coding tool sends to its model](#what-an-ai-coding-tool-sends-to-its-model) | Hooks in the tool, a gate in front of the model's service | [INTEGRATIONS.md](INTEGRATIONS.md), [GATE.md](GATE.md) |
| [What an AI coding tool sends to anybody else](#what-an-ai-coding-tool-sends-to-anybody-else) | A container without a network | [ISOLATION.md](ISOLATION.md) |
| [Chat pages](#chat-pages) | The browser extension | [extension](../extension/README.md) |
| [The clipboard](#the-clipboard) | A guard on Linux | [CLIPBOARD.md](CLIPBOARD.md) |
| [Key files and logins that cannot hold a mask](#key-files-and-logins-that-cannot-hold-a-mask) | The hooks, and on Linux a guard that the kernel asks, off until you turn it on | [GUARD.md](GUARD.md) |
| [Your own app, using a key](#your-own-app-using-a-key) | The broker: the app never holds the original | [BROKER.md](BROKER.md) |
| [Other people](#other-people) | Masks in what you share, and a passphrase that only you have | this page |
| [Other programs on the machine](#other-programs-on-the-machine) | A vault that asks the kernel who is calling; with the `.deb` a system user of its own | [THREAT-MODEL.md](THREAT-MODEL.md), [PLATFORMS.md](PLATFORMS.md) |
| [Copies of the vault file](#copies-of-the-vault-file) | Encryption, and on Linux the machine's security chip if you bind it | [CRYPTO.md](CRYPTO.md) |

One thing holds for all of them. **What the vault knows is compared; what it does not know is only judged by its looks.** So the first step on every way out is the same: put the secret into the vault, and its mask where it stood.

## Files in the project

`.env`, configuration, tests, notes: whatever lies in the project's folder is read by editors, AI tools, backups, search programs and colleagues.

- **Closed:** `claimtag import .env` stores the secrets of the file and leaves a random mask where each one stood. `claimtag mask-file FILE` does the second half for any other file. Who reads the file then has the mask. It was not made from the secret, so nothing can be worked out from it.
- **Open:** the places nobody has looked at yet. `claimtag scan --project` names them, and the rules have [gaps](DETECTION.md#what-is-not-found). An editor keeps the old text in its history and its backup files, and a disk keeps the blocks of an old file until it writes over them. A backup from last week holds last week's file.
- **Do:** what was in a file that others could read is changed at its provider. Masking it afterwards does not take it back.

## Git and other version control

- **Closed:** `claimtag precommit install` checks the files of a commit, its message, and everything that a push is about to send, also what one commit added and the next took out. Mercurial has one hook for files and message. A git or Subversion server that you run can check what it receives, and needs no vault for it.
- **Open:** `--no-verify`, which passes every hook on your own machine by, for you and for a tool. A locked vault, which leaves shapes and names only. A clone in which nobody has installed the hooks. `svn commit`, which has no hook on your side. A hosted service such as github.com, where you cannot place a hook of your own.
- **Do:** `claimtag scan --commits` once for each repository you have. A secret it finds in something that was pushed is changed first, and only then taken out of the history.

[VCS.md](VCS.md) has the table by system, and the list of what gets around it.

## What an AI coding tool sends to its model

This is the way that is used most, since it is what the tool is for. Two layers stand in it, and a third one in Claude Code.

**Hooks** see what the tool shows them: a prompt before it is sent, a tool call before it runs, its output before the model reads it. They stop a prompt with a secret in it, refuse a protected file, and put masks into output. How much of this a tool allows differs: the table in [INTEGRATIONS.md](INTEGRATIONS.md) has a row for each.

**A module** goes with the hooks in Claude Code. The tool shows it every request that it sends itself, also those about which it asks no hook, and the module takes the secrets out. [INTEGRATIONS.md](INTEGRATIONS.md#the-module) says when it does not run.

**A gate** stands in front of the service of the model. The tool is given its address in place of the service's, and every text it sends is searched on the way. For a gate it does not matter whether a hook was told.

- **Closed, with hooks:** the ordinary ways a file, a command's output or a prompt reaches the model. In Claude Code, with the module, also a side question, a recap and a name for the session. That was seen with the real Claude Code, Codex, Gemini CLI, OpenCode, Kilo Code and Cline, and a stand-in for the model. For the other tools it is tested against what their pages say, and not with the program.
- **Closed, with a gate:** everything the tool sends as text to the address that the gate stands in front of. That includes a side question, a summary, a title, a question to a smaller model about which model to use, and the other requests that a tool makes by itself and tells no hook about.
- **Open:**
  - **What no hook is told of, when there is no gate:** a side question in Claude Code where its module does not run, what a command in Codex prints before it has ended, what an editor adds to a prompt. Several tools do not let a hook change output either: claimtag refuses to have a file with a secret in it opened there, and a secret that a command prints in another way goes out.
  - **A project that switches the hooks off.** Some tools take that setting from the folder you have just cloned. `claimtag doctor` shows it. The hooks for the whole machine are out of a project's reach, and `claimtag run --gate` does not start a tool that the project's settings would lead past the gate.
  - **A tool that lets you set no address** for the service of its model has no gate.
  - **Pictures and PDFs** go out unread. A screenshot of a terminal is the usual case.
  - **A secret that the vault does not know and that looks like nothing**, such as a password of plain words in the middle of a sentence.
  - **A disguise.** Fifteen of fifteen ordinary encodings are recognised in the test bench, and two of thirteen tricks played on purpose. A program that turns a secret around, encrypts it or spells it out gets it past every search.
  - **The conversation on your disk.** Claude Code keeps it there in clear, as its page on [data usage](https://code.claude.com/docs/en/data-usage) says, and so do Codex and Gemini CLI. With hooks it mostly holds masks; with a gate alone it holds what the tool saw.
- **Do:** use both layers: `claimtag agents install all --user` for the hooks, `claimtag run --gate` or the gate's address in the tool's settings for the other. `claimtag doctor` says what is missing. A secret that has reached a model once is changed at its provider.

## What an AI coding tool sends to anybody else

An AI tool runs commands with your rights. What it can read it can send, to any address, and none of that passes the gate.

- **Closed, by there being nothing to take:** with masks in the files, a stolen project holds no key.
- **Closed, with `claimtag run --isolated`** (Linux, with Docker): the tool works in a container that has no network. One socket leads out, to the gates and to the hosts that you bound. For other systems there is a description of the same with a virtual machine.
- **Partly closed, without a container:** the hooks refuse a command that names a protected path, which they read as a shell would, and a call whose input holds an original, such as a message about to be sent. They do not see what a script does.
- **Open, in the container too:** what the tool sends to its model's service in disguise, into your own account there. What a host that you bound can be made to publish. What the tool writes into the project, and you run later. A hole in the kernel or in Docker.

**The makers of these tools build it the same way.** A placeholder is inside, and a program outside puts the real value into a request to an approved host: Claude Code's sandbox can do it ([`sandbox.credentials`](https://code.claude.com/docs/en/settings-reference#sandbox-credentials)), and so can [Codex in the cloud](https://learn.chatgpt.com/docs/environments/cloud-environments), the cloud agents of [Grok Build](https://cursor.com/docs/cloud-agent/http-secrets) and [Docker's sandboxes](https://docs.docker.com/sandboxes/credentials/injection/). A mask and the broker are this idea for your own machine, with one vault for all tools. The limits that Anthropic writes down for such set-ups hold here as well:

- With a network, a session can leak what it can read, [whatever the sandbox](https://code.claude.com/docs/en/sandbox-environments).
- A list of allowed host names can be [got around](https://code.claude.com/docs/en/agent-sdk/secure-deployment) where nobody looks into the encrypted connection. That is why the container here has no network at all, and not a list.
- A host that is allowed may take more than you meant. In a case that Anthropic [describes](https://www.anthropic.com/engineering/how-we-contain-claude), files left through its own service, the one address that had to be open, with a stranger's key and into the stranger's account. That is why the gates take no key but the vault's from a container.

## Chat pages

- **Closed:** the browser extension masks what you paste, type, drop or attach before the page has it, on the chat sites of its list, on a site that you add with one click, or on every site if you turn that on. It asks you about what looks like a secret and is not in the vault. It works without a vault as well, and then finds less.
- **Open:** sites that are not on the list and that you have not added. Fields for a password or a number, which are left alone. Pictures, PDFs, archives with a password. A site that reads the keys one by one as you type. A desktop app of the same service: no extension runs there. A browser without the extension, and the one on your phone.
- **Do:** paste and do not type. What is pasted is checked before the page gets it.

No test runs against a real chat site, and Firefox and Edge were not tried. The [extension's page](../extension/README.md) says what was.

## The clipboard

A copied secret goes wherever the next paste goes: a chat, a ticket, a terminal that is shared.

- **Closed, on Linux:** `claimtag clipboard install` starts a guard that swaps a copied secret of the vault for its mask. When you need the original for one paste, `claimtag clipboard copy NAME` gives it for one paste, against the passphrase.
- **Open:** the moment between the copy and the swap, in which a clipboard history can record the original. What the vault does not know. macOS, Windows, and Wayland desktops other than GNOME, where the guard does not work.

## Key files and logins that cannot hold a mask

`~/.aws/credentials`, an SSH key, the token that `gh` keeps: another program needs the real thing in there.

- **Closed, with hooks:** a tool call that names such a file, searches from above it, or uses a pattern that can lead into it is refused. So is one that names the file in which another program keeps its login. `claimtag protect PATH` adds places of your own.
- **Closed, on Linux, with the file-open guard:** the kernel asks the guard before such a file is opened, and it refuses every program that an AI tool has started, however it came to the path. It runs as root, and it is off until you turn it on.
- **Open:** without the guard, a path that a program builds while it runs. With it, a job that something else starts on the tool's request (`cron`, `systemd-run`, a container), and an AI tool that is not on its list. On macOS and Windows there is no such guard.
- **Open in every case:** using a key without reading it. A tool that may run `git push` can push with your key.

## Your own app, using a key

- **Closed:** the app holds the mask and sends its request to the broker. The broker checks host, method and path against what you approved, puts the original in and calls the host itself. PostgreSQL has a broker of its own. The original is in no variable and no log of your app, so a crash report cannot carry it away.
- **Open:** what the key may do at its host. A program that can send requests to the broker can use every bound secret there, for as long as the vault is unlocked. An app that needs the original itself, for a database other than PostgreSQL or to sign a request, has to be given it, and then it can be read out of that app.
- **Do:** give the key few rights at its provider and bind the narrowest path. Every request is in the log, with its host, its method and who sent it.

## Other people

- **Closed:** what you share holds masks: a repository, a configuration file, a folder in a synced drive. A mask is worth nothing on another machine. For a log or an error text that is to go into a ticket or a message, `claimtag filter < FILE` prints it with the vault's originals masked. It knows no others, so read it before you send it.
- **Closed:** an original comes out against your passphrase only (`reveal`, `clipboard copy`), and so does a new destination (`bind`). A vault that stands open is not enough for either.
- **Partly closed:** another user of the same machine. The vault answers its owner alone. With a [fixed port](GATE.md#a-setting-that-lasts) for a gate, another user could listen there while the service is down.
- **Open:** a photo of your screen, a shared screen, a call in which you read a key aloud. Nothing here sees that.
- **Open: you can be talked into it.** Somebody sends you a command to run or a prompt to paste, and asks for the passphrase "to go on". In an exercise at Anthropic one employee was brought to start such a prompt, and the model then sent cloud credentials away in [24 of 25 tries](https://www.anthropic.com/engineering/how-we-contain-claude). `bind` and `reveal` say what the passphrase is for. Read that line.

## Other programs on the machine

- **Closed, on Linux with the `.deb`:** the vault runs as a system user of its own. A program that runs as you cannot stop it, replace it, read its file or look into its memory.
- **Partly closed otherwise:** the vault asks the kernel who is calling, refuses what an AI tool started when an original or an approval is asked for, and writes down each request. On Linux its memory is closed to your other programs. On macOS that is mostly so, and on Windows it is not.
- **Open:** a program that records what you type gets the passphrase. A program with root's rights gets everything while the vault is unlocked. claimtag is no defence against malware.

## Copies of the vault file

- **Closed:** each secret is encrypted, and what opens the file is your passphrase, made slow to guess with Argon2id. A change to the file from outside is noticed at the next unlock. On Linux, `claimtag tpm bind` ties the vault to the machine's security chip, and then a copy opens nowhere else.
- **Open:** without the chip, a weak passphrase: who has the file can guess for as long as they like. The names of your secrets, their masks and where they may go stand in the file in clear. An old copy still opens with the passphrase of its day, and one put in the place of the new file is not noticed.

## Why no tool can promise it

"No secret can leave" would be a promise about every way out of a machine, every form of a text and every decision of a person. Nobody can keep it, and those who know the subject best say so.

**A search finds what it was made for.** In a [comparison of nine scanners](https://arxiv.org/abs/2307.00714) (2023) the one that missed least found 88 % of the secrets in the test, and the one that was right most often was right in 75 % of its reports. claimtag's own figures are in [DETECTION.md](DETECTION.md#measured), with the reason not to take them for a promise. And no search recognises a text that was disguised so that it would not be recognised.

**A model does what a text tells it, now and then.** A tool reads web pages, issues and files, and any of them can hold an instruction. OpenAI [does not expect](https://openai.com/index/hardening-atlas-against-prompt-injection/) this to be solved for good. The United Kingdom's NCSC [says](https://www.ncsc.gov.uk/blog-post/prompt-injection-is-not-sql-injection) that it may never be, and advises to limit the damage. Anthropic [writes](https://www.anthropic.com/engineering/how-we-contain-claude) that what is built into a model does not reach 100 %. [OWASP](https://genai.owasp.org/llmrisk/llm01-prompt-injection/) leaves open whether there is a sure way at all. When researchers let attacks adapt, they [got past twelve published defences](https://arxiv.org/abs/2510.09023), most of them in more than nine of ten tries. In [another study](https://arxiv.org/abs/2509.22040), up to 84 % of hidden instructions made AI editors run the attacker's command.

**A question is no wall.** People said yes to about 93 % of the permission prompts in Claude Code, by [Anthropic's count](https://www.anthropic.com/engineering/how-we-contain-claude). So claimtag does not rest on a yes where an original is at stake. It asks for the passphrase.

**A way that has to be open carries what it is given.** Without the service of its model an AI tool does nothing.

What does hold is simpler: **what is not there cannot be taken.** That is why claimtag begins with moving the originals out, and why everything else on this page is a second line behind it.

## What is left for you

1. Move the secrets into the vault, and look with `claimtag scan --project` whether any stayed behind.
2. Change at its provider what was ever in a file, a commit or a chat that others could read.
3. Give each key few rights, and bind it narrowly.
4. Choose a strong passphrase, and type it only into a terminal of your own.
5. Read what a tool changed before you run it or push it.
6. Run `claimtag doctor` after an update of a tool, and look into `claimtag log` now and then.
