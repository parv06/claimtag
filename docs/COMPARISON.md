# claimtag next to other tools

Read this before you choose. Several good tools work on the same problem, and for many people one of them is the better choice. Each project's public repository and site were read on 25 December 2026; they change, so check them yourself. Nothing here was measured by running those tools, except where it says so.

## In one table

| Tool | What it is | Where it is stronger than claimtag | Where claimtag differs |
| --- | --- | --- | --- |
| [Contextia](https://github.com/sbr0nch/contextia) | Apache-2.0. Browser extension, command line, agent hooks and a local proxy between an agent and its AI service. | Many more detection rules, published detection numbers, and paste masking that has been used on three systems. | It finds secrets by rules. claimtag knows your exact secrets, so it also finds them through encodings, and it takes the originals out of your files. |
| [Varlock](https://github.com/dmno-dev/varlock) | MIT. A schema and loader for `.env` files: agents read the schema, not the values. | The key is bound to the machine's security chip (TPM, Secure Enclave) and unlocked with a fingerprint or Windows Hello. claimtag has only a passphrase today. | claimtag also covers the browser, and its broker lets an app use a key that it never holds. |
| [1Password](https://www.1password.dev/get-started/secure-ai-access) | Environments, agent hooks, an MCP server and a credential broker, inside a paid password manager. | A known brand, audited, with team features, hardware unlock and vaults you may already use. | claimtag needs no account and runs only on your machine. |
| [OneCLI](https://github.com/onecli/onecli) | Apache-2.0. A vault and a gateway that attaches the key to an agent's requests. | Built for agent sessions and sandboxes, in the cloud or self-hosted. | claimtag adds the paste guard and masks in project files, and is one local tool. Both reach PostgreSQL. |
| [Infisical Agent Vault](https://github.com/Infisical/agent-vault) | An HTTP credential proxy for agents, part of the Infisical platform. | A server-side broker with team features and central control. | claimtag is local and has no service to pay for or to trust. |
| LayerX, Harmonic | Browser extensions that companies deploy to control what staff paste into AI tools. | Central policy and reporting for a whole company. | claimtag is open, and one person can install it. |
| Gitleaks, TruffleHog, ggshield | Scanners that find secrets already in code and history. | Mature rules, and they cover the history you already have. | They act after a secret is in a file. claimtag keeps it out. Use both. |

## What claimtag does that we did not find elsewhere

- **Masking driven by a vault that knows your exact secrets**, in the browser, in agent hooks and in files. Rule-based tools miss a password with no known format, and miss a key once it is base64-encoded.
- **One local tool with no account** that joins paste, project files and a broker.
- **A test bench anyone can run** against any tool: `leak-bench/` holds each leak route as a script, and it reports the routes that still leak.

## What claimtag does not do, and others do

- **A hardware-bound key on Linux only, and only when you switch it on.** `claimtag tpm bind` ties the vault to the machine's TPM 2.0 chip. On macOS and Windows the vault key comes from your passphrase alone. Varlock and 1Password bind theirs to the security chip on all three.
- **No team features**: no sharing, no central policy, no rotation.
- **A clipboard guard and a file-open guard on Linux only.** The clipboard guard works on X11 and on GNOME under Wayland. The file-open guard is a root service that is off until you turn it on, and it refuses only what an AI tool itself started.
- **Young and unreviewed.** One author, no outside review of the cryptography, no release yet, and macOS and Windows support that has not run on a real machine. A tool with years of use and an audit is the safer choice for anything that matters today.

## Which to choose

- You want to **find secrets already committed**: a scanner such as Gitleaks or TruffleHog.
- You are **a company that must control what staff paste**: LayerX or Harmonic.
- You **already use 1Password or Infisical**: start with their agent features.
- You want **hardware-bound keys for `.env` files on macOS or Windows**: Varlock.
- You want **one local, open tool that removes originals from the places an AI tool can read**, and you accept that it is new: claimtag.
