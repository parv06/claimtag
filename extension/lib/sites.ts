// The sites the extension runs on when it is installed. This is the whole
// list, and the only place it is written. Every other site needs the
// "Protect every site" switch in the popup, which asks the browser for the
// wider permission.
export const AI_SITES = [
  'https://chatgpt.com/*',
  'https://chat.openai.com/*',
  'https://claude.ai/*',
  'https://gemini.google.com/*',
  'https://aistudio.google.com/*',
  'https://copilot.microsoft.com/*',
  'https://grok.com/*',
  'https://www.perplexity.ai/*',
  'https://chat.deepseek.com/*',
  'https://chat.mistral.ai/*',
  'https://poe.com/*',
];

export const EVERY_SITE = ['https://*/*', 'http://*/*'];
