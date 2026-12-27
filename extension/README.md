# claimtag browser extension

Keeps secrets out of web pages: it masks them as you paste, type, drop or attach. Chrome, Edge and Firefox, Manifest V3, built with [WXT](https://wxt.dev).

![Screen recording of two windows. Two lines of a .env file are copied and pasted into the message box of a page. The box gets APP_NAME=shop and, in the place of the payment key, a mask that begins with ctag_. Then a line with a mail password is pasted. claimtag asks first, and after a click on Insert masked the box gets a note, hidden by claimtag, in the place of the password.](../docs/media/chat.gif)
*A test page, a real browser and made-up secrets. Waiting is cut, and the thin lines round secrets and masks were added afterwards.*

## What it does

| You do this | A secret that is in your vault | What looks like a secret and is not in it |
| --- | --- | --- |
| Paste or drop text | The mask goes in, in its place | It is held back, and you are asked: masked, as it is, or not at all |
| Type | It is replaced when you stop typing | You are asked whether to mask it |
| Paste, drop or attach a file of plain text (up to 8 MB) | The page gets a masked copy | You are asked: a masked copy, the file as it is, or neither |
| The same with a zip or tar archive, a Word, Excel, PowerPoint or OpenDocument file, a database, a program (up to 32 MB) | You are asked: the file as it is, or not at all. Nothing can be masked inside such a file | The same |

Enter, and a click anywhere outside the field, wait while a changed text is checked, and while something that you pasted, dropped or chose is looked at. So a message goes with what you have just put into it. While a question is open, neither sends anything: answer it, then send again.

What claimtag has to say stands at the top right of the page. A notice goes after a few seconds, and a click goes through it to the page. A question stays until you answer it.

The page is given a paste or a file only after the check, and then in a form with the masks in it. The original is in nothing that the page can read. The exceptions are fields for a password or a number: they are left alone.

Many sites do something of their own with a paste. Where a site leaves it to the browser, claimtag puts the text in. In a field for formatted text it keeps bold and italic type, headings, lists, tables, code and the addresses of links; colours, sizes and pictures stay behind. The page that you copied from decides what stands on the clipboard as formatted text, and it could hide a script in it. So claimtag takes over none of it as it is, and makes it anew from a short list (`lib/clean-html.ts`).

**What looks like a secret** is found by the same search that guards the AI tools and commits ([docs/DETECTION.md](../docs/DETECTION.md)): keys of well-known services, passwords under a name or inside an address, private keys, and more. It runs inside the extension, as a WebAssembly module built from this repository, so it works with no vault on the machine. If a browser refuses WebAssembly, well-known key formats are still found, and the popup says so.

**The secrets in your vault** are found when `claimtagd` is running and unlocked, and the bridge is set up:

    claimtag browser install --extension-id <id shown on chrome://extensions>
    claimtag browser install --browser firefox

While the vault is locked, a mark on the button says so, and so does the page, once. When the vault does not answer, or a text is too large for it, nothing goes in until you say so.

The bridge (`claimtag-host`) can ask the vault what to mask in a text, which values are masks, and what its state is. It has no operation that returns an original.

![The popup of claimtag's browser extension, open on a page. It says that the vault is unlocked and that the site is protected. The switch Protect this site is on. Under Last found stand PAYMENT_API_KEY with its mask, and a value that was hidden.](../docs/media/shot-popup.png)

## Where it runs

On these chat sites, and nowhere else until you say so. The browser names them when you install the extension. `lib/sites.ts` has the same list.

| Site | Address | Its maker names it on |
| --- | --- | --- |
| ChatGPT | `chatgpt.com` | [help.openai.com](https://help.openai.com/en/articles/6783457-what-is-chatgpt) |
| ChatGPT, address before; it leads to the new one | `chat.openai.com` | [github.com/openai](https://github.com/openai/chatgpt-retrieval-plugin) |
| Claude | `claude.ai` | [support.claude.com](https://support.claude.com/en/articles/8114491-get-started-with-claude) |
| Gemini | `gemini.google.com` | [support.google.com](https://support.google.com/gemini/answer/13275745) |
| Google AI Studio | `aistudio.google.com` | [its documentation](https://aistudio.google.com/docs/ai-studio-quickstart) |
| Gemini Notebook, once NotebookLM | `notebook.google.com` | [support.google.com](https://support.google.com/gemininotebook/answer/16206563) |
| Microsoft Copilot | `copilot.com` | [blogs.microsoft.com](https://blogs.microsoft.com/), in the menu |
| Microsoft Copilot, address before; some links still open there | `copilot.microsoft.com` | [microsoft.com](https://www.microsoft.com/en-us/microsoft-365/copilot-learning-center) |
| Microsoft Copilot Chat, for work | `copilot.cloud.microsoft` | [learn.microsoft.com](https://learn.microsoft.com/en-us/copilot/plan/copilot-overview) |
| The same, address before | `m365.cloud.microsoft` | [learn.microsoft.com](https://learn.microsoft.com/en-us/copilot/manage/manage-copilot-chat) |
| Meta AI | `www.meta.ai` | [ai.meta.com](https://ai.meta.com/blog/meta-llama-3-1/) |
| Grok | `grok.com` | [docs.grok.com](https://docs.grok.com/overview) |
| Perplexity | `www.perplexity.ai` | [docs.perplexity.ai](https://docs.perplexity.ai/docs/resources/faq) |
| DeepSeek | `chat.deepseek.com` | [deepseek.com](https://www.deepseek.com/) |
| Mistral Vibe, once le Chat | `chat.mistral.ai` | [help.mistral.ai](https://help.mistral.ai/en/articles/682992-le-chat-is-now-vibe) |
| Poe | `poe.com` | [creator.poe.com](https://creator.poe.com/docs/external-applications/openai-compatible-api) |
| Qwen | `chat.qwen.ai` | [github.com/QwenLM](https://github.com/QwenLM/Qwen3) |
| Kimi, outside China | `www.kimi.ai` | [moonshot.ai](https://www.moonshot.ai/) |
| Z.ai | `chat.z.ai` | [github.com/zai-org](https://github.com/zai-org/GLM-4.5) |

The pages were read on 27 December 2026 to be sure of the addresses. The extension was not tried on any of the real sites.

A permission always covers a whole host. So a host is on the list when it is made for a chat with an AI model, and not when it is much more than that. You can add a site that is left out yourself, see [below](#a-site-that-is-not-on-the-list):

- **Hosts that are much more than a chat.** On most of them you also enter keys that have to work, and claimtag would put a mask in their place: [GitHub](https://docs.github.com/en/actions/how-tos/write-workflows/choose-what-workflows-do/use-secrets) with its Copilot, [Hugging Face](https://huggingface.co/docs/hub/spaces-overview) with HuggingChat, [OpenRouter](https://openrouter.ai/docs/guides/overview/auth/byok), [Lovable](https://docs.lovable.dev/features/secrets), [Bolt](https://support.bolt.new/bolt-cloud/database/secrets), [v0](https://v0.app/docs/projects) and [Replit](https://docs.replit.com/core-concepts/project-editor/app-setup/secrets). The playgrounds of the OpenAI and Claude platforms share a host with the keys, bills and settings of an organisation.
- **Copilot inside other programs.** Of Microsoft 365, only the two hosts of the Copilot app are on the list. [Outlook and Teams](https://learn.microsoft.com/en-us/microsoft-365/enterprise/urls-and-ip-address-ranges), for example, have hosts of their own.
- **More chats,** so that the list you have to agree to stays short. Eleven of them are below.

"Also ask about card, bank account and identity numbers" in the popup is off until you turn it on.

On a covered site, every text field is covered, and not only the chat. Where you enter a key that the site is to use itself, such as the [secrets of an app](https://aistudio.google.com/docs/aistudio-build-mode) in Google AI Studio, the site would get a mask for a secret from your vault. Tick "Leave this site alone" in the popup for that moment.

### A site that is not on the list

Open it, click on claimtag's button and tick **Protect this site**. The browser then asks you about this one host. From your yes on, a secret from your vault becomes a mask in every text field of the site, and what looks like a secret is held back until you have answered. That is what you want in a chat. It is not what you want where you enter a key that has to work: tick "Leave this site alone" there, or do not add the site.

The site stays covered when the browser is closed and opened again, and after an update of the extension. The same box takes it back, and so does the browser's own page for the extension. claimtag keeps no list of these sites: it asks the browser what is granted, so the popup shows what is true.

These chats are one click away. Their makers name the addresses on these pages, read on 27 December 2026. The extension was not tried on them either.

| Site | Address | Its maker names it on |
| --- | --- | --- |
| Duck.ai | `duck.ai` | [duckduckgo.com](https://duckduckgo.com/duckduckgo-help-pages/duckai) |
| Doubao | `www.doubao.com` | [seed.bytedance.com](https://seed.bytedance.com/en/) |
| Genspark | `www.genspark.ai` | [mainfunc.ai](https://mainfunc.ai/) |
| Manus | `manus.im` | [its documentation](https://manus.im/docs/introduction/welcome) |
| Venice | `venice.ai` | [docs.venice.ai](https://docs.venice.ai/overview/about-venice) |
| Arena, once LMArena | `arena.ai` | [its blog](https://arena.ai/blog/lmarena-is-now-arena) |
| Kimi, in China | `www.kimi.com` | [github.com/MoonshotAI](https://github.com/MoonshotAI/Kimi-K2) |
| Lumo | `lumo.proton.me` | [proton.me](https://proton.me/lumo) |
| GigaChat | `giga.chat` | [developers.sber.ru](https://developers.sber.ru/docs/ru/gigachat/guides/main) |
| Alice | `alice.yandex.ru` | [its help pages](https://alice.yandex.ru/support/ru/) |
| MiniMax | `agent.minimax.io` | [minimax.io](https://www.minimax.io/) |

Good to know:

- **A page that was open before your yes** is covered from then on, but claimtag comes into it after the page's own scripts. A page that listens on its window for what you paste can then see it before claimtag does. Text that you had typed is checked when you send it, if you are still in its field. Load the page again, and claimtag is there first. The popup says when this is needed.
- The permission is for the host in the address bar. A chat box that a site shows in a frame from another host is not covered by it.
- "Protect every site" asks the browser for all sites at once, and means the same for each of them. While it is on, the switch for one site is not shown. Pages that are open are covered when they are loaded again.
- The browser lets no extension into its own pages and its store. The popup has no switch there.

## What it does not do

- It does not read pictures and sound, and says nothing about them.
- It does not look through PDFs, 7z and rar archives, files with a password, or Office files of the kind before 2007. They go in as they are, and it says once for each that it could not look.
- It holds back a dropped folder, and does not look into it.
- It does not look at a field for a password or a number. What you type, paste or drop there arrives as it is, because a site that asks for your password needs the original.
- It does not see a desktop app, or a page it has no permission for.
- It does not see a file that a site opens in another way than with a file button, a paste or a drop.
- A site that reads keystrokes one by one has seen a typed secret before it is replaced. A paste is checked before the page gets it; typing is not. In an editor that draws its text as a picture, typed text is not seen at all.
- What looks like nothing is not found: a made-up password in the middle of a sentence, for example.
- Text shorter than 8 characters is not checked.
- It makes no network request, loads no remote code and collects nothing.

## Build and test

    npm install
    npm run build        # .output/chrome-mv3
    npm test             # type check, unit tests, browser tests
    npm run package      # zip files for Chrome, Edge and Firefox

The build needs [Go](https://go.dev/dl/), because the search is written in it (`cmd/claimtag-engine`). `engine.mjs` compiles it each time, so no compiled file is kept in the repository.

The browser tests load the extension into Playwright's own Chromium, start a real `claimtagd` with fake secrets, and use a local page as the chat site. That page has the kinds of fields and buttons such sites are made of: an editor with a paste of its own, one that keeps its text in a model, fields in a shadow root and in a frame, a file button that is never put into the page. They need the Go programs built first (`go build -o bin/ ./cmd/...` in the folder above).

A unit test builds the extension for the three browsers and compares the hosts in each manifest with the list above.

"Protect this site" and "Protect every site" are tested with the popup that the browser opens for its button, and with a press of the mouse in it. No test can answer the browser's own question for a permission. So the tests first let the site in on the browser's page for extensions. The browser then says yes to the extension without a question, and everything after it is tested: the page that is open, a restart, an extension that is loaded anew, both ways to take it back, and sites that are covered twice.

Not tested: the browser's question itself, and what a no in it does to the popup; the Firefox and Edge packages, which are built but were not run in those browsers; and any real chat site.
