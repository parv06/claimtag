import { look, type Here } from '../../lib/here';
import type { Message, Status } from '../../lib/messages';
import { beyond, builtIn, covers, EVERY_SITE, granted, patternOf } from '../../lib/sites';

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

// What the browser says about the page that is open.
interface Open {
  shut: boolean; // no extension gets into it, as in the browser's stores
  script: Here['since'] | null; // whether the page script is in it, and since when
  covered: boolean; // the browser lets claimtag into this site
  own: boolean; // and was asked for this site alone
}

async function main() {
  const [tab] = await chrome.tabs.query({ active: true, currentWindow: true });
  // The address is missing for a page that is none of the extension's business.
  const pattern = patternOf(tab?.url);
  const site = pattern && new URL(tab!.url!).hostname;
  const listed = builtIn().includes(pattern);

  async function openPage(): Promise<Open> {
    const now = await granted();
    const out: Open = { shut: true, script: null, covered: covers(now, tab?.url ?? ''), own: now.includes(pattern) };
    if (!pattern) return out;
    try {
      // The click on the button lets the popup ask the page, whatever site it is.
      const [top] = await chrome.scripting.executeScript({ target: { tabId: tab!.id! }, func: look, injectImmediately: true });
      out.script = top?.result ?? null;
      out.shut = false;
    } catch {
      /* the browser refuses */
    }
    return out;
  }

  function siteText(s: Status, page: Open): string {
    if (!site) return 'This page is not a website.';
    if (page.shut) return `${site}: the browser lets no extension into this page.`;
    if (s.allowed) return `${site}: left alone, at your request.`;
    if (page.script === 'late') return `${site}: protected from now on. Load this page again, so that claimtag starts before the page's own scripts.`;
    if (page.script) return `${site}: protected.`;
    if (page.covered) return `${site}: not protected yet. Load this page again.`;
    return listed ? `${site}: not protected. The browser's settings keep claimtag out of it.` : `${site}: not protected. It is not in the built-in list.`;
  }

  const showPage = (s: Status, page: Open) => {
    $('site').textContent = siteText(s, page);
    // The switch for this one site is there when it changes something: not on
    // the built-in list, and not under "Protect every site".
    $('own-part').hidden = page.shut || s.everySite || (page.covered && (listed || !page.own));
    $<HTMLInputElement>('own').checked = page.own;
    $('own-hint').textContent = page.own
      ? 'On: a secret from your vault becomes a mask in every text field of this site, also where you enter a key that has to work.'
      : 'Off: the browser asks you about this one site. After your yes, a secret from your vault becomes a mask in every text field of it, also where you enter a key that has to work.';
  };

  const show = (s: Status) => {
    const [cls, text] = vaultText[s.vault];
    $('vault').className = `line ${cls}`;
    $('vault').textContent = s.vault === 'unlocked' ? `${text} (${s.secrets} in the vault)` : text;
    const [searchClass, search] = searchText[s.search ? 'full' : 'formats'];
    $('search').className = `line ${searchClass}`;
    $('search').textContent = search;
    $<HTMLInputElement>('allow').checked = s.allowed;
    $<HTMLInputElement>('allow').disabled = !site;
    $<HTMLInputElement>('every').checked = s.everySite;
    $<HTMLInputElement>('personal').checked = s.personal;
    $('every-hint').textContent = s.everySite
      ? 'On: pages opened from now on are protected. Reload pages that are already open.'
      : 'Off: the AI chat sites in the built-in list are protected, and the sites that you add one by one.';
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

  const refresh = async (answer = send({ kind: 'status', site })) => {
    const s = await answer;
    if (!s) return;
    show(s);
    showPage(s, await openPage()); // the page can take its time
  };

  $<HTMLInputElement>('allow').addEventListener('change', (e) => {
    void refresh(send({ kind: 'set-allowed', site, allowed: (e.target as HTMLInputElement).checked }));
  });

  $<HTMLInputElement>('personal').addEventListener('change', (e) => {
    void refresh(send({ kind: 'set-personal', on: (e.target as HTMLInputElement).checked, site }));
  });

  // The browser shows its own permission question. It must be asked here, in
  // answer to the click. The question can close the popup; the background
  // worker then does the rest without it.
  const no = () => false;
  $<HTMLInputElement>('own').addEventListener('change', async (e) => {
    const what = { origins: [pattern] };
    const done = (e.target as HTMLInputElement).checked ? chrome.permissions.request(what) : chrome.permissions.remove(what);
    if (await done.catch(no)) await send({ kind: 'sync-sites', ...what });
    await refresh();
  });

  $<HTMLInputElement>('every').addEventListener('change', async (e) => {
    const what = { origins: EVERY_SITE };
    if ((e.target as HTMLInputElement).checked) {
      if (await chrome.permissions.request(what).catch(no)) await send({ kind: 'sync-sites', ...what });
      return refresh();
    }
    // With every site Chrome takes back the single ones that the user added,
    // too. It had a yes for them and gives them again without a question.
    const single = beyond(await granted(), [...builtIn(), ...EVERY_SITE]);
    if (await chrome.permissions.remove(what).catch(no)) {
      const lost = beyond(single, await granted());
      if (lost.length > 0) await chrome.permissions.request({ origins: lost }).catch(no);
      await send({ kind: 'sync-sites', origins: [...EVERY_SITE, ...lost] });
    }
    await refresh();
  });

  await refresh();
}

void main();
