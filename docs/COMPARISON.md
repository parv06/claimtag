# claimtag next to other tools

Read this before you choose. Several good tools work on the same problem, and for many people one of them is the better choice. Their public pages were read on 25 December 2026, and all but those of LayerX and Harmonic again on 27 December. They change, so check them yourself. Nothing here was measured by running those tools.

## In one table

| Tool | What it is | Where it is stronger than claimtag | Where claimtag differs |
| --- | --- | --- | --- |
| [Contextia](https://github.com/sbr0nch/contextia) | Apache-2.0. Browser extension, command line, agent hooks and a local proxy between an agent and its AI service. | Published: on npm and in the browser stores, for all three systems. It finds many more kinds of personal data, and gives numbers for how well it finds secrets. | It works by rules, and by a list of values that you give it. claimtag takes the originals out of your files, keeps them in a locked vault, and lets a program use a key that it never holds. |
| [Varlock](https://github.com/dmno-dev/varlock) | MIT. A schema and loader for `.env` files: agents read the schema, not the values. It scans for leaks, and has a preview of a proxy that puts the key into a request on its way to the host. | The key can lie in the machine's security chip on all three systems (TPM, Secure Enclave), and be unlocked with a fingerprint or Windows Hello. claimtag uses the chip on Linux only, when you turn it on. | claimtag also covers chat pages and the clipboard, and its gates search what an AI tool sends to its model. |
| [1Password](https://www.1password.dev/get-started/secure-ai-access) | Environments, agent hooks, an MCP server and a credential broker, inside a paid password manager. | A known brand, audited, with team features, unlock by fingerprint or face, and vaults you may already use. | claimtag needs no account and runs only on your machine. |
| [OneCLI](https://github.com/onecli/onecli) | Apache-2.0. A vault and a gateway that attaches the key to an agent's requests. | Built for agent sessions and sandboxes, in the cloud or self-hosted, with ready connections to many services. A call can be made to wait until a person allows it. | claimtag adds the paste guard, the hooks and the masks in project files, and is one local program. Both reach PostgreSQL. |
| [Infisical Agent Vault](https://infisical.com/docs/documentation/platform/agent-vault/overview) | Access for agents to APIs, MCP servers, databases and SSH servers, part of the Infisical platform. The page of the older [separate program](https://github.com/Infisical/agent-vault) says not to start with that one any more. | A broker on a server, with team features and central control. | claimtag is local, and there is no service to run, to pay for or to trust. |
| LayerX, Harmonic | Browser extensions that companies deploy to control what staff paste into AI tools. | Central policy and reporting for a whole company. | claimtag is open, and one person can install it. |
| Gitleaks, TruffleHog, ggshield | Scanners that find secrets in code and history. ggshield also has hooks for AI coding tools. | Mature, with more rules. TruffleHog can ask the provider whether a key still works. | They tell a secret by its look, and ggshield asks GitGuardian's servers about it. claimtag keeps the originals out of the files, and sends nothing anywhere to check it. Use both. |

## What was not found together in any of them

- **Masking driven by a vault that knows your exact secrets**, in the browser, in agent hooks, in requests to a model and in files. A rule goes by the look of a text, so it misses a password that looks like nothing. A comparison with the vault does not, also when the secret is in base64 or another usual encoding. For secrets that the vault does not know, claimtag has rules too, with the same weakness.
- **One local tool with no account** that joins chat pages, project files, version control and a broker.
- **A test bench anyone can run** against any tool: `leak-bench/` holds each leak route as a script, and it reports the routes that still leak.

## What claimtag does not do, and others do

- **No key in hardware on macOS and Windows, and no unlock by fingerprint anywhere.** On Linux `claimtag tpm bind` ties the vault to the machine's TPM 2.0 chip, when you turn it on. On macOS and Windows the vault's key comes from your passphrase alone. Varlock can use the chip on all three; 1Password unlocks with Touch ID and with Windows Hello, there with the TPM if you want.
- **No team features**: no sharing, no central policy, no rotation, and no call that waits for a person's yes.
- **A clipboard guard and a file-open guard on Linux only.** The clipboard guard works on X11 and on GNOME under Wayland. The file-open guard is a root service that is off until you turn it on, and it refuses only what an AI tool itself started.
- **Young and unreviewed.** One author, no outside review of the cryptography, no release yet. On macOS and Windows only its tests have run, on machines at GitHub. A tool with years of use and an audit is the safer choice for anything that matters today.

## Which to choose

- You want to **find secrets already committed**: a scanner such as Gitleaks or TruffleHog.
- You are **a company that must control what staff paste**: LayerX or Harmonic.
- You **already use 1Password or Infisical**: start with their agent features.
- You want **hardware-bound keys for `.env` files on macOS or Windows**: Varlock.
- You want **one local, open tool that removes originals from the places an AI tool can read**, and you accept that it is new: claimtag.
