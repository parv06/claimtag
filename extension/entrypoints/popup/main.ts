import type { Message, Status } from '../../lib/messages';
import { AI_SITES, EVERY_SITE } from '../../lib/sites';

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;

function send(msg: Message): Promise<Status | null> {
  return chrome.runtime.sendMessage(msg).then((r) => r as Status | null, () => null);
}

const vaultText: Record<Status['vault'], [string, string]> = {
  unlocked: ['good', 'Vault unlocked: its secrets are masked.'],
  locked: ['warn', 'Vault locked: its secrets are not recognised. Run "claimtag unlock".'],
  'not-running': ['warn', 'Vault not running: its secrets are not recognised.'],
  'no-bridge': ['warn', 'No link to a vault. To have your own secrets masked, run "claimtag browser install".'],
  failed: ['warn', 'The vault does not answer: its secrets are not recognised.'],
};

const searchText: Record<'full' | 'formats', [string, string]> = {
  full: ['good', 'What looks like a secret is found, and you are asked.'],
  formats: ['warn', 'This browser does not run the search for secrets. Only well-known key formats are found.'],
};

function inBuiltInList(url: URL): boolean {
  return AI_SITES.some((p) => p === `${url.protocol}//${url.hostname}/*`);
}

async function main() {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  let url: URL | null = null;
  try {
    url = tab?.url ? new URL(tab.url) : null;
  } catch {
    url = null;
  }
  const site = url && /^https?:$/.test(url.protocol) ? url.hostname : '';

  const show = (s: Status | null) => {
    if (!s) return;
    const [cls, text] = vaultText[s.vault];
    $('vault').className = `line ${cls}`;
    $('vault').textContent = s.vault === 'unlocked' ? `${text} (${s.secrets} in the vault)` : text;
    const [searchClass, search] = searchText[s.search ? 'full' : 'formats'];
    $('search').className = `line ${searchClass}`;
    $('search').textContent = search;
    const covered = !!url && (s.everySite || inBuiltInList(url));
    $('site').textContent = !site
      ? 'This page is not a website.'
      : s.allowed
        ? `${site}: left alone, at your request.`
        : covered
          ? `${site}: protected.`
          : `${site}: not protected. It is not in the built-in list.`;
    $<HTMLInputElement>('allow').checked = s.allowed;
    $<HTMLInputElement>('allow').disabled = !site;
    $<HTMLInputElement>('every').checked = s.everySite;
    $<HTMLInputElement>('personal').checked = s.personal;
    $('every-hint').textContent = s.everySite
      ? 'On: pages opened from now on are protected. Reload pages that are already open.'
      : 'Off: only the AI chat sites in the built-in list are protected.';
    const list = $('recent');
    list.replaceChildren();
    if (s.recent.length === 0) {
      const li = document.createElement('li');
      li.className = 'hint';
      li.textContent = 'Nothing yet.';
      list.append(li);
    }
    for (const r of s.recent.slice(0, 8)) {
      const li = document.createElement('li');
      li.textContent = `${r.what} (${r.how}, ${r.site})`;
      list.append(li);
    }
  };

  show(await send({ kind: 'status', site }));

  $<HTMLInputElement>('allow').addEventListener('change', async (e) => {
    show(await send({ kind: 'set-allowed', site, allowed: (e.target as HTMLInputElement).checked }));
  });

  $<HTMLInputElement>('personal').addEventListener('change', async (e) => {
    show(await send({ kind: 'set-personal', on: (e.target as HTMLInputElement).checked, site }));
  });

  // The browser shows its own permission question. It must be asked here,
  // in answer to the click.
  $<HTMLInputElement>('every').addEventListener('change', async (e) => {
    const want = (e.target as HTMLInputElement).checked;
    if (want) await chrome.permissions.request({ origins: EVERY_SITE }).catch(() => false);
    else await chrome.permissions.remove({ origins: EVERY_SITE }).catch(() => false);
    show(await send({ kind: 'sync-every-site' }));
    show(await send({ kind: 'status', site }));
  });
}

void main();
