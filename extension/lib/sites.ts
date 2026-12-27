// The sites the extension runs on when it is installed: hosts whose main
// purpose is a chat with an AI model. A permission covers a whole host, and
// the browser shows every one of them to the person who installs the
// extension. On all of them a secret from the vault becomes a mask, in any
// text field and without a question. That is why github.com, for one, is not
// here: people enter keys there that have to work. Every other site needs the
// "Protect every site" switch in the popup, which asks the browser for the
// wider permission.
//
// A wrong letter here would leave a site without protection, and nobody would
// be told. So README.md has the same list, with the page on which each maker
// names the address, and a test compares the two.
export const AI_SITES = [
  'https://chatgpt.com/*',
  'https://chat.openai.com/*',
  'https://claude.ai/*',
  'https://gemini.google.com/*',
  'https://aistudio.google.com/*',
  'https://notebook.google.com/*',
  'https://copilot.com/*',
  'https://copilot.microsoft.com/*',
  'https://copilot.cloud.microsoft/*',
  'https://m365.cloud.microsoft/*',
  'https://www.meta.ai/*',
  'https://grok.com/*',
  'https://www.perplexity.ai/*',
  'https://chat.deepseek.com/*',
  'https://chat.mistral.ai/*',
  'https://poe.com/*',
  'https://chat.qwen.ai/*',
  'https://www.kimi.ai/*',
  'https://chat.z.ai/*',
];

export const EVERY_SITE = ['https://*/*', 'http://*/*'];
