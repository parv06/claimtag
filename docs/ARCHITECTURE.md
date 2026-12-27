# Architecture

claimtag is a service with a vault in it, a command, and a small helper for the browser. This page shows how they work together. The words in the pictures are English only; the text below each says the same. What stays open is in [THREAT-MODEL.md](THREAT-MODEL.md).

## How a secret travels

![The way of a key in six steps, told below](media/workflow.png)

1. **Put the key in the vault.** `claimtag import .env` takes it out of the file.
2. **Get a mask.** `ctag_` and 26 random characters stand where the key was. Nothing in them is derived from it.
3. **These see only the mask:** your project, an AI tool that reads it, git, and a chat into which you paste from it.
4. **Your app sends the mask** to the broker in the vault, in the header where the key used to be.
5. **Who asks? Where to?** The broker looks at the user who is calling, and at the host, the method and the path. You approved those for this secret with `claimtag bind`; that is called a binding.
6. **The vault calls the service.** The broker puts the key in and makes the call itself. The app gets the answer, not the key.

The real key is called the original. In the pictures it is a red box with a key, and a mask is a green tag, as from a cloakroom. All this holds for a secret in the vault; the third picture is about the others, too.

## The parts

![The parts of claimtag and the lines between them, told below](media/architecture.png)

`claimtagd` is the service, and the only process that keeps originals. In it are the vault, the broker, the gates, the audit log, and the matcher, which finds originals in a text. The command `claimtag` has the hooks for AI tools, the language server for editors, the git checks and a filter for pipes. `claimtag-host` stands between the browser and the vault.

**On the disk.** In the vault file every original is encrypted; names, masks and bindings are readable. The audit log says who asked for what, and never holds a value.

**Out of the machine.** claimtag makes two kinds of network connection and no other. The broker calls the services that you approved. A gate passes on what an AI tool sends to its AI service, with masks and notes in place of secrets. The line in the picture is no firewall: your programs can still use the network themselves. An AI tool under `claimtag run --isolated` (Linux, Docker) cannot. It runs in a container without a network; a socket leads to the gates and the broker only: [ISOLATION.md](ISOLATION.md).

| Part | Who reaches it, and how | Folder | More |
| --- | --- | --- | --- |
| Service | `claimtag`, `claimtag-host`: a local socket | `cmd/claimtagd`, `internal/daemon` | [PROTOCOL.md](PROTOCOL.md) |
| Vault | the service only | `internal/vault`, `internal/keyseal` | [CRYPTO.md](CRYPTO.md) |
| Broker | your app: HTTP on `127.0.0.1` | `internal/broker` | [BROKER.md](BROKER.md) |
| Gates | an AI tool: HTTP on `127.0.0.1` | `internal/broker`, `internal/scrub` | [GATE.md](GATE.md) |
| Matcher | the service only | `internal/match` | [PERFORMANCE.md](PERFORMANCE.md) |
| Who is calling | the service only | `internal/identity` | [PLATFORMS.md](PLATFORMS.md) |
| Audit log | the service only | `internal/audit` | [SPEC.md](SPEC.md#10-audit-log) |
| Command, git checks, filter | you, git, pipes | `cmd/claimtag` | [SPEC.md](SPEC.md#7-command-line), [VCS.md](VCS.md) |
| Hooks | an AI tool: standard input and output | `internal/hook`, `plugins/` | [INTEGRATIONS.md](INTEGRATIONS.md) |
| Language server | an editor: the same | `internal/lsp`, `editors/` | [EDITORS.md](EDITORS.md) |
| Search for unknown secrets | gates, command, extension | `internal/detect`, `rules/` | [DETECTION.md](DETECTION.md) |
| Browser helper | the extension: native messaging | `cmd/claimtag-host`, `extension/` | [extension/README.md](../extension/README.md) |

Not in the picture: the MCP server (`internal/mcp`), and on Linux the guards for the [clipboard](CLIPBOARD.md) and for [files being opened](GUARD.md).

## One request through the broker

Your app sends `POST http://127.0.0.1:PORT/stripe/v1/charges` with the mask as its key.

1. The broker asks the system which user is calling. Another user is refused before a byte is read.
2. A request from a web page, one for a proxy, and a path with `..` in it are refused.
3. The vault has to be unlocked, `stripe` has to be the alias of a binding, and method and path have to lie in it. The header has to hold the mask of that very secret.
4. Address, headers and body are searched for other originals. One that is not bound to this host stops the request.
5. The original takes the place of the mask. The broker connects to the host itself, over verified TLS and through no proxy, and follows no redirect.
6. The answer goes back as it comes. An original in it becomes the mask.
7. The audit log gets an entry, also for a refusal: who asked, for which secret, which host, and the result.

A second broker does the same for PostgreSQL passwords.

## One tool call through a hook

An AI tool is about to run a command.

1. **Before it runs,** the tool starts `claimtag hook` and hands it the call.
2. The hook reads the command as a shell would, and refuses one that would open a protected path: `~/.ssh`, `~/.aws`, the logins of other programs, or what you added with `claimtag protect`.
3. It refuses a call that holds an original of the vault, and one that would take claimtag's hooks away.
4. A refusal says why. Otherwise the tool goes on as it would without claimtag, with its own questions to you. A check that takes longer than 7 seconds is a refusal.
5. **After it ran,** the tool hands the hook the output. Originals of the vault become masks. What else looks like a secret becomes a note.
6. The model gets the changed output, if the tool lets a hook change it. [INTEGRATIONS.md](INTEGRATIONS.md) lists the tools.
7. Refusals and masked outputs go to the audit log.

While the vault is locked, its secrets are not recognised, and the rest still works. A gate sees what no hook is shown; use both.

In Claude Code a module goes with the hooks. It is shown each request just before it leaves, has `claimtag filter --request` search the body by the rules of the gate, and changes what that names. A request that could not be searched does not leave.

## How text is searched

![A line of text runs through two searches, told below](media/engine.png)

The secrets are made up. As the output of a command, the hook turned the first line into the second:

- `key RkFLRS1rZXktN1Ey DB_PASSWORD=FAKE-harbor-84 commit 9f3c1e7a` <!-- claimtag:allow -->
- `key ctag_26qbtedfuvtlacx2f2mphvg3yb DB_PASSWORD=[hidden by claimtag: a value (1)] commit 9f3c1e7a`

1. **Known secrets.** `claimtagd` compares the text with every original in the vault, as it stands and decoded, up to three encodings deep. `RkFLRS1rZXktN1Ey` is base64 for `FAKE-key-7Q2`, which is in the vault. A mask takes its place.
2. **Unknown secrets.** The rest is judged by its looks. Encodings are undone, two layers deep. 117 kinds of keys are known by their shapes. A name such as `DB_PASSWORD=` says that a secret follows. The value has to look like one; a word, a hash or an example mostly does not. What is likely a secret becomes a note.
3. **What comes out** is a mask, a note, or the text as it was, here the number of a commit. A prompt or a commit with a secret in it is refused, where claimtag's hooks are in place and can stop it.

Only `claimtagd` can make the first search; the others ask it. The second is also in the command and in the extension, which asks you what to do with a find.

The first is a comparison, the second a judgement that can be wrong. A disguise gets past both: in the test bench the matcher recognises 15 of 15 ordinary encodings, and 2 of 13 tricks played on purpose.
