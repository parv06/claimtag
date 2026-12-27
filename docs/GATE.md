# Gate: what an AI tool sends goes through claimtag

A hook sees what an AI tool shows it. There are things that no hook is shown: a side question (`/btw` in Claude Code), the output of a command that you type yourself, a summary that is made in between, an instruction file that the tool reads while it works, what a command in Codex prints before it has ended. They all have one thing in common. In the end the tool sends them to its AI service, and a gate stands on that way.

The tool is given an address on this machine in place of the service's. What it sends there goes on to the service over HTTPS, with every original of the vault replaced by its mask, and everything else that looks like a secret replaced by a note such as `[hidden by claimtag: a value (1)]`.

    claimtag run --gate -- claude
    claimtag run --gate -- codex
    claimtag run --gate -- gemini

That is all there is to set up. The gates are part of the vault's service and stand ready when it runs. `claimtag status --gates` lists them, and `claimtag log` shows a line `gate anthropic` for each request, with the number of secrets that were taken out of it.

## Gate or hooks

Use both. They do different things.

| | Hooks | Gate |
| --- | --- | --- |
| A secret in your prompt | The prompt is stopped, and you are told why | The prompt goes on without the secret |
| The output of a command, a file, a tool of an MCP server | Secrets are replaced before the tool has them | Secrets are replaced when the tool sends them |
| A side question, a command typed with `!`, a summary, a command in Codex that is still running | Some of it is shown to no hook. In Claude Code a [module](INTEGRATIONS.md#the-module) that goes with the hooks looks at it | Everything is looked at |
| A protected file such as `~/.ssh/id_ed25519` | The tool may not open it | It is opened. A key in it is taken out, the rest of the text goes out |
| The conversation that the tool keeps on your disk | Mostly holds masks | Holds what the tool saw, the secrets too |
| A mask that would be written over a real value | The write is stopped | Not seen |
| A command that sends a file somewhere itself | A command with a protected path is stopped | Not seen: it does not go to the AI service |

With a gate alone, a tool may write the note `[hidden by claimtag: …]` into a file, because it saw the note where the value was. The hooks stop that.

## What happens to a request

In this order. Where the answer is no, nothing is sent, the tool shows the reason, and the log has it.

1. **Who asks.** Only programs of the vault's own user are answered, as at the [broker](BROKER.md). A web page is refused.
2. **The vault has to be open.** With a locked vault nothing can be compared, so nothing is sent (`423`). `claimtag unlock` and send it again.
3. **The address and the headers** are searched for originals. A mask would not do there, so the request is refused (`422`). The tool's own key in its usual header is not one of these: it is the tool's, it is passed on, and it is neither stored nor logged.
4. **The body.** Every text in it is searched, whatever the field is called: prompts, instructions, results of tools, descriptions of tools. Texts are also searched in the encodings that [DETECTION.md](DETECTION.md) lists, base64 for one. The largest body is 32 MiB. It may be compressed with gzip; another compression is refused (`415`), because it cannot be read.
5. **Does it send the service out?** With `--gate-web off`, and always for a program in a container, a request is refused that has the AI service itself search the web, open an address or call a server (`403`). See [The service has a network, too](#the-service-has-a-network-too).
6. **Files inside the request** (an upload, an attached archive or Office document) are looked into. A file cannot be changed on its way, so one that holds a secret stops the request (`422`), and the reason names what was found. A picture or a PDF is passed on as it is: see [What a gate does not see](#what-a-gate-does-not-see).
7. **Everything else stays as it was,** byte for byte. The same secret is replaced by the same text each time, so the part of a conversation that the service has already read and kept looks the same with each request. That keeps its lower price for repeated text.

What the model wrote itself is compared with the vault only. The service has read it before anybody else, and a tool that sends it back must not change it: some of it is signed. OpenCode and Kilo Code also write calls in the model's name: for a line that you typed with `!`, and for a subagent that you asked for. They number them in a way of their own, and these are searched like a prompt. Requests to Gemini carry no such number and those to Mistral a shortened one, so there they count as the model's words. The plugin for the two tools does not have this limit.

The answer comes back as the service sends it, piece by piece. Nothing in it is changed, except where the gate had put the tool's key in (next section): then an original that comes back is replaced by its mask. A redirect to another host is refused, since the tool would follow it past the gate.

A conversation of 2 MB takes about 80 ms to search the first time and about 60 ms after that ([PERFORMANCE.md](PERFORMANCE.md)). Most are far smaller.

## The tool's own key

The key with which a tool pays its AI service is a secret like any other. It can stay in the vault too, and the tool gets by with its mask:

    claimtag add ANTHROPIC_API_KEY
    claimtag bind ANTHROPIC_API_KEY --alias claude-key --host api.anthropic.com --path /v1 \
        --header X-Api-Key --methods GET,POST
    claimtag run --gate --mask ANTHROPIC_API_KEY -- claude

`--mask NAME` puts the mask into a variable of that name. The gate sees the mask in the header, finds that the secret is bound to this host and this header, and puts the original in. Nothing on your disk and no variable holds the key. The binding has the rules of every other: `bind` asks for the passphrase, and a request to a path or with a method it does not name is refused.

For OpenAI and most others the header is `--header Authorization --header-scheme Bearer`, for Google's Gemini `--header X-Goog-Api-Key`.

`claimtagd --gate-keys vault` goes one step further: the gates then take no other key than one from the vault. That closes a way out that is easily missed. A tool that was tricked by a text it read can be told to use somebody else's key, and everything it sends then lands in that person's account, at the very service you allowed. For a program in a container this is the rule from the start, see [ISOLATION.md](ISOLATION.md); `--gate-keys any` lifts it there.

## The service has a network, too

AI services can go out by themselves: search the web, open a page, fetch a picture from an address, call an MCP server that the request names. Such an address can carry text to its owner. Anthropic's page on [web fetch](https://platform.claude.com/docs/en/agents-and-tools/tool-use/web-fetch-tool) warns of exactly that.

What goes out there is what the service has been sent, and a gate has taken the secrets out of that. So on your own machine the gates let it happen: a program there can open the address itself. Where it cannot, in a container, the gates refuse it. `claimtagd --gate-web off` makes that the rule for everybody, `--gate-web on` for nobody.

Refused are then: the services' own tools for the web, remote MCP servers, addresses of pictures and files, switches such as `web_search_options`, models that search by themselves, and every address of a service that does more than let a model answer. The list goes by what is known to stay inside: a kind of tool that claimtag does not know is refused, too. Pictures and files that a request brings along pass. So does Codex's web search in the form that reads OpenAI's stored copy of the web (`external_web_access: false`). With its own sandbox off, Codex 0.164.0 asks for the other form whatever its settings say; write `web_search = "disabled"` then.

## A setting that lasts

`claimtag run --gate` asks the service for the address each time. To write an address into a tool's settings, let the service keep one port:

    claimtag service install --broker 127.0.0.1:7777

(With the package, write `OPTIONS="--broker 127.0.0.1:7777"` into `/etc/claimtag/service.conf`, see [INSTALL.md](INSTALL.md).) The address of a gate is then `http://127.0.0.1:7777/gate/NAME`. Write `127.0.0.1` and not `localhost`, which can lead to another address.

One thing to know about a fixed port: while the service is not running, another user of the same machine could listen there and would be sent what is meant for the gate. With `claimtag run --gate` the port is a new one at each start of the service. On a machine that you share, prefer that.

| Tool | Setting | Source | Tried |
| --- | --- | --- | --- |
| Claude Code | `{"env": {"ANTHROPIC_BASE_URL": "http://127.0.0.1:7777/gate/anthropic"}}` in `~/.claude/settings.json` | [Environment variables](https://code.claude.com/docs/en/env-vars), [LLM gateways](https://code.claude.com/docs/en/llm-gateway) | yes, with a key and with a claude.ai account |
| Codex | [an entry of its own](#codex) in `~/.codex/config.toml` | [Config reference](https://learn.chatgpt.com/docs/config-file/config-reference) | yes, with a key and with a ChatGPT account |
| Gemini CLI with a key | `GOOGLE_GEMINI_BASE_URL=http://127.0.0.1:7777/gate/gemini` | [Configuration](https://github.com/google-gemini/gemini-cli/blob/main/docs/reference/configuration.md) | yes |
| Gemini CLI signed in with Google | `CODE_ASSIST_ENDPOINT=http://127.0.0.1:7777/gate/codeassist` | the same page | yes |
| Aider | `OPENAI_API_BASE=http://127.0.0.1:7777/gate/openai/v1` | [OpenAI compatible APIs](https://aider.chat/docs/llms/openai-compat.html) | no |
| OpenCode | `baseURL` in the `options` of a provider (version 1), in its `settings` (version 2) | [Providers](https://opencode.ai/docs/providers/) | version 1, with a key |
| Continue | `apiBase` of a model | [config.yaml](https://docs.continue.dev/reference) | no |
| Cline | "Use custom base URL" in the provider's settings, or for its CLI `cline auth -p openai-compatible -b http://127.0.0.1:7777/gate/openai/v1` | [Anthropic in Cline](https://docs.cline.bot/provider-config/anthropic) | the CLI, with the second way and a key |
| Roo Code | "Use custom base URL" in the provider's settings | [Anthropic in Roo Code](https://roocodeinc.github.io/Roo-Code/providers/anthropic) | no |
| Kilo Code | `baseURL` in the `options` of a provider, in `~/.config/kilo/kilo.json` | [OpenAI compatible providers](https://kilo.ai/docs/ai-providers/openai-compatible) | yes, with a key |
| Qwen Code | `baseUrl` of a model in `modelProviders`, in `~/.qwen/settings.json` | [Model providers](https://qwenlm.github.io/qwen-code-docs/en/users/configuration/model-providers) | no |
| Crush | `provider add NAME --type completions --base-url http://127.0.0.1:7777/gate/openai/v1` in `~/.config/crush/crushrc` | [Configuration](https://crush.charm.land/configuration) | no |
| goose | `"base_url": "http://127.0.0.1:7777/gate/openai/v1/chat/completions"` in a file in `~/.config/goose/custom_providers/` | [Custom providers](https://goose-docs.ai/docs/getting-started/providers) | no |
| Droid with a key of your own | `baseUrl` of a model in `customModels`, in `~/.factory/settings.json` | [Custom models](https://docs.factory.com/model-independence/byok) | no |
| Copilot CLI with a key of your own | `baseUrl` in `~/.copilot/providers.json` | [Add LLM models](https://docs.github.com/en/copilot/how-tos/copilot-cli/customize-copilot/add-llm-models) | no |
| A program with OpenAI's Python library | `OPENAI_BASE_URL=http://127.0.0.1:7777/gate/openai/v1` | [openai-python](https://github.com/openai/openai-python) | no |
| A program with Anthropic's Python library | `ANTHROPIC_BASE_URL=http://127.0.0.1:7777/gate/anthropic` | [anthropic-sdk-python](https://github.com/anthropics/anthropic-sdk-python) | no |

"Tried" means: the real program was started with `claimtag run --gate` in a container without a network, with a stand-in for the AI service, and nothing that arrived there held a secret. `sh packaging/test-agents.sh claude gate:` plays it. With Cline, OpenCode and Kilo Code the address stood in the settings of the tool; with Cline the service ran with a fixed port. The accounts and keys in that test are made up, so the real services have not seen a request through a gate yet. For a tool marked "no", look into `claimtag log` after its first request: a line `gate` says that it came this way.

For goose and Crush the gate matters more than for others: goose lets no hook stop a prompt or change an output, and Crush shows no hook what you type ([INTEGRATIONS.md](INTEGRATIONS.md)).

A tool that sends everything through its maker's own servers has no such setting. Grok Build (formerly Cursor) is one, [also with a key of your own](https://docs.grok.com/build/agents-window/help/models-and-usage/api-keys). For those the hooks and the ignore files are what there is.

### Codex

Codex's own address setting, `openai_base_url`, is not enough. With a ChatGPT account Codex asks which server has the account and then goes to that server, whatever the setting says (seen with version 0.164.0). An entry under another name stays where it is told to go:

    model_provider = "claimtag"
    chatgpt_base_url = "http://127.0.0.1:7777/gate/chatgpt/backend-api/"

    [model_providers.claimtag]
    name = "claimtag gate"
    base_url = "http://127.0.0.1:7777/gate/chatgpt/backend-api/codex"
    wire_api = "responses"
    requires_openai_auth = true

    [feedback]
    enabled = false

With an API key, `base_url` is `http://127.0.0.1:7777/gate/openai/v1`. `claimtag run --gate` gives Codex the same as options. Do not name the entry `OpenAI`: Codex takes one of that name for its own.

- The list that `codex resume` shows has the sessions of one provider. A session from before is resumed by its number (`codex resume ID`), and then goes through the gate, too.
- If your company's workspace has a server of its own, give its address: `claimtagd --gate chatgpt=https://THAT-SERVER`.
- With `--oss` Codex asks a model on this machine. `claimtag run --gate` refuses that, since no gate stands before it.

### What `claimtag run --gate` looks at first

A tool's settings can lead it past a gate without a word, and a project you have just cloned can bring such settings along. So the command reads them before it starts the tool, and does not start it when they name another address or another provider: Claude Code's settings files (your own, the project's, the machine's), Codex's `config.toml`, profiles and `managed_config.toml`, Gemini CLI's settings and `.env` files, and the variables of the shell. An address that a gate leads to is replaced by that gate's.

It does not see what a company's device management or an account's administrator sets from outside the machine.

`claimtag doctor` looks at the same settings and says of Claude Code and Codex whether they go through a gate.

A proxy (`HTTPS_PROXY`) is no way past the gate and no obstacle: claimtag tells the tool to reach this machine directly. Gemini CLI does not listen to that, so it is not started with a proxy set. The gate itself does not use a proxy to reach the service.

## The gates that are there

Each host is the one that the service's own documentation gives.

| Name | Leads to | Source |
| --- | --- | --- |
| `anthropic` | `https://api.anthropic.com` | [API overview](https://platform.claude.com/docs/en/api/overview) |
| `cerebras` | `https://api.cerebras.ai` | [OpenAI compatibility](https://inference-docs.cerebras.ai/resources/openai) |
| `chatgpt` | `https://chatgpt.com` | the program of Codex 0.164.0; not documented as an API |
| `codeassist` | `https://cloudcode-pa.googleapis.com` | the program of Gemini CLI 0.65.0; not documented as an API |
| `cohere` | `https://api.cohere.ai` | [Compatibility API](https://docs.cohere.com/docs/compatibility-api) |
| `deepseek` | `https://api.deepseek.com` | [First API call](https://api-docs.deepseek.com/) |
| `fireworks` | `https://api.fireworks.ai` | [OpenAI compatibility](https://docs.fireworks.ai/tools-sdks/openai-compatibility) |
| `gemini` | `https://generativelanguage.googleapis.com` | [Gemini API](https://ai.google.dev/api/rest) |
| `groq` | `https://api.groq.com` | [Documentation](https://console.groq.com/docs) |
| `huggingface` | `https://router.huggingface.co` | [Inference Providers](https://huggingface.co/docs/inference-providers/index) |
| `mistral` | `https://api.mistral.ai` | [API reference](https://docs.mistral.ai/api) |
| `moonshot` | `https://api.moonshot.ai` | [Get your API key](https://platform.kimi.ai/docs/get-your-api-key) |
| `nvidia` | `https://integrate.api.nvidia.com` | [LLM APIs](https://docs.api.nvidia.com/nim/reference/llm-apis) |
| `openai` | `https://api.openai.com` | [API overview](https://developers.openai.com/api/reference/overview/) |
| `openrouter` | `https://openrouter.ai` | [Quickstart](https://openrouter.ai/docs/quickstart) |
| `perplexity` | `https://api.perplexity.ai` | [API overview](https://docs.perplexity.ai/docs/agent-api/migrate-from-sonar/overview) |
| `qwen` | `https://dashscope-intl.aliyuncs.com` | [OpenAI compatibility](https://www.alibabacloud.com/help/en/model-studio/compatibility-of-openai-with-dashscope) |
| `together` | `https://api.together.ai` | [OpenAI compatibility](https://docs.together.ai/docs/openai-api-compatibility) |
| `xai` | `https://api.grok.com` | [Documentation](https://docs.x.ai/docs/overview) |
| `zai` | `https://api.z.ai` | [Quick start](https://docs.z.ai/guides/overview/quick-start) |

What follows the name in the address is passed on as it is: `/gate/groq/openai/v1/chat/completions` goes to `https://api.groq.com/openai/v1/chat/completions`.

Another service, or a company's own gateway, is named when the service starts. No request can add one:

    claimtagd --gate corp=https://ai.example.com
    claimtagd --gate vertex=https://europe-west4-aiplatform.googleapis.com
    claimtagd --gate ollama=http://127.0.0.1:11434

`http://` is taken for an address on this machine only. `--gate off` closes the gates that you did not name, and `claimtag service install` takes the same options.

## Through a binding to an AI service

A [binding](BROKER.md) to the same host works beside the gate, for a program of your own that pays with a mask. It puts the key in and does not take the secrets out of what is sent; only an original that is bound elsewhere stops it. A program in a container cannot take that way, and with `--gate-web off` or `--gate-keys vault` nobody can: it would be the way around those two.

## Switches

Set in the environment of the service. With the package, `/etc/claimtag/service.conf` is the place.

- `CLAIMTAG_HIDE_UNKNOWN=off` leaves alone what the vault does not know. Only originals are then replaced.
- `CLAIMTAG_PERSONAL=on` treats payment card numbers, IBANs and a few national identity numbers like secrets.

## What a gate does not see

- **What the tool sends to somebody else.** A web page it opens, an MCP server on the network, its maker's own statistics, a page that it publishes, and every command it runs. With a gate the model has seen no secret and can put none into such a request, but a command can read a file and send it. The hooks stop the ones that name a protected path. For the rest, run the tool where it has no other way out: [ISOLATION.md](ISOLATION.md).
- **Where the AI service itself goes**, unless you refuse it: see [above](#the-service-has-a-network-too).
- **Reports to the tool's maker.** `/feedback` in Claude Code and in Codex sends the conversation from your disk, directly. `claimtag run --gate` switches both off (`DISABLE_FEEDBACK_COMMAND=1` and `CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY=1`; `feedback.enabled=false`). Setting the two variables yourself, to `0`, keeps them.
- **Pictures and PDFs.** A screenshot with a key in it goes out. So does a PDF, a 7z or rar archive, and a file with a password.
- **What detection misses.** An original in the vault is found in clear and in the listed encodings. For a secret that the vault does not know, [DETECTION.md](DETECTION.md) has the figures and the gaps: a password made of ordinary words in a sentence is one of them.
- **A secret that is taken apart**, by a program or by the model: letter by letter, backwards, encrypted.
- **Cloud platforms with signed requests**, such as Claude Code on Amazon Bedrock. A changed body would break the signature.
- **WebSockets.** They are refused (`426`), and Codex then goes on with ordinary requests.
- **A connection that is not HTTP to an address in the tool's settings.** claimtag does not put a certificate of its own into your system to look into everybody's traffic.
