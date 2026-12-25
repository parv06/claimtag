import type { Message, Status } from '../../lib/messages';
import { AI_SITES, EVERY_SITE } from '../../lib/sites';

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;

function send(msg: Message): Promise<Status | null> {
  return chrome.runtime.sendMessage(msg).then((r) => r as Status | null, () => null);
}

const vaultText: Record<Status['vault'], [string, string]> = {
  unlocked: ['good', 'Vault unlocked: known secrets are masked.'],
  locked: ['warn', 'Vault locked: only key formats are checked. Run "claimtag unlock".'],
  'not-running': ['warn', 'Vault not running: only key formats are checked.'],
  'no-bridge': ['warn', 'No link to the vault: only key formats are checked. Run "claimtag browser install".'],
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
