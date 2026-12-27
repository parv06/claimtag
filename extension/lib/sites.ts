// The sites the extension runs on when it is installed: hosts whose main
// purpose is a chat with an AI model. A permission covers a whole host, and
// the browser shows every one of them to the person who installs the
// extension. On all of them a secret from the vault becomes a mask, in any
// text field and without a question. That is why github.com, for one, is not
// here: people enter keys there that have to work. For another site the popup
// has a switch that asks the browser for that one host, and one that asks for
// all of them.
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

// builtIn is the same list as it stands in the manifest.
export const builtIn = () => (chrome.runtime.getManifest().content_scripts ?? []).flatMap((c) => c.matches ?? []);

// granted is where the browser lets claimtag in now. It is asked with getAll:
// once "Protect every site" was on and is off again, Chrome's own contains
// says no for the built-in list, where the page scripts go on running.
export const granted = async () => (await chrome.permissions.getAll()).origins ?? [];

// patternOf names the site of a page as a permission does: the whole host,
// without a port. It is empty for a page that is no website.
export function patternOf(address = ''): string {
  try {
    const { protocol, hostname } = new URL(address);
    return /^https?:$/.test(protocol) ? `${protocol}//${hostname}/*` : '';
  } catch {
    return '';
  }
}

// beyond is what is in the first list and not in the second.
export function beyond(all: string[], known: string[]): string[] {
  return [...new Set(all)].filter((p) => !known.includes(p)).sort();
}

// covers says whether one of the patterns is about the site at this address.
export function covers(patterns: string[], address: string): boolean {
  const [, scheme, host] = /^(https?):\/\/([^/]+)\//.exec(patternOf(address)) ?? [];
  if (!scheme || !host) return false;
  return patterns.some((p) => {
    if (p === '<all_urls>') return true;
    const [, s, h = ''] = /^(\*|https?):\/\/([^/]+)\//.exec(p) ?? [];
    return (s === '*' || s === scheme) && (h === '*' || h === host || (h.startsWith('*.') && `.${host}`.endsWith(h.slice(1))));
  });
}
