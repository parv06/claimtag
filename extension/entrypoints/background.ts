import { Bridge } from '../lib/bridge';
import { apply, before, names, type Edit } from '../lib/edits';
import { look, open, type Opened } from '../lib/engine';
import type { Checked, CheckedFile, CheckFile, CheckRequest, How, Message, Recent, Status } from '../lib/messages';
import { applyRules } from '../lib/rules';
import { EVERY_SITE } from '../lib/sites';

const EVERY_SITE_SCRIPTS = ['claimtag-every-site', 'claimtag-every-site-files'];

export default defineBackground(() => {
  const bridge = new Bridge();
  let searchWorks = true; // until it was seen not to

  async function allowList(): Promise<string[]> {
    const got = await chrome.storage.local.get('allow');
    return Array.isArray(got.allow) ? (got.allow as string[]) : [];
  }

  // personal says whether the numbers of people are looked for, too: cards,
  // bank accounts, identity numbers. It is off until the user turns it on.
  async function personal(): Promise<boolean> {
    const got = await chrome.storage.local.get('personal');
    return got.personal === true;
  }

  // remember keeps the last items for the popup: a name and a mask, never
  // the text that was checked. It lives in session storage and is gone when
  // the browser closes.
  async function remember(site: string, how: How, edits: Edit[]) {
    if (edits.length === 0) return;
    const got = await chrome.storage.session.get('recent');
    const recent: Recent[] = Array.isArray(got.recent) ? (got.recent as Recent[]) : [];
    const lines = [...new Set(edits.map((e) => `${e.name} → ${e.with.trimEnd()}`))].slice(0, 20);
    for (const what of lines) recent.unshift({ at: Date.now(), site, how, what });
    await chrome.storage.session.set({ recent: recent.slice(0, 20) });
  }

  // search looks for what nobody has told the vault about.
  async function search(text: string, name = ''): Promise<{ edits: Edit[]; full: boolean }> {
    try {
      const edits = await look(text, name, await personal());
      searchWorks = true;
      return { edits, full: true };
    } catch {
      searchWorks = false;
      return { edits: applyRules(text), full: false };
    }
  }

  // The badge on the button says when the vault's own secrets are not
  // recognised. The page says it once until the vault is open again.
  async function vaultState(open: boolean): Promise<boolean> {
    const got = await chrome.storage.session.get('closed');
    if (!!got.closed === !open) return false;
    await chrome.storage.session.set({ closed: !open });
    await chrome.action.setBadgeText({ text: open ? '' : '!' });
    return !open;
  }

  interface FromVault {
    known: Edit[];
    open: boolean; // the vault has looked through the text
    unsure?: string;
    tell?: string;
  }

  // askVault looks for the secrets that are in the vault.
  async function askVault(text: string, site: string, how: How): Promise<FromVault> {
    const answer = await bridge.ask({ op: 'mask', text, site, how });
    const out: FromVault = { known: [], open: false };
    if (typeof answer === 'string') {
      if (answer === 'failed') out.unsure = 'The vault did not answer, so its secrets were not looked for.';
    } else if (answer.ok) {
      out.known = answer.edits ?? [];
      out.open = true;
      await vaultState(true);
    } else if (answer.code === 'locked' || answer.code === 'not-running') {
      const state = answer.code === 'locked' ? 'locked. Run "claimtag unlock"' : 'not running. Start claimtagd';
      if (await vaultState(false)) out.tell = `The vault is ${state}, or your own secrets are not recognised in this browser. What looks like a secret is still found.`;
    } else {
      out.unsure = answer.code === 'too-large' ? 'It is too large for the vault to look through.' : 'The vault could not look through it.';
    }
    return out;
  }

  // noMasks takes out what is a mask: one can have the shape of a key. The
  // vault knows its own.
  async function noMasks<T extends { value: string }>(list: T[], site: string, how: How): Promise<T[]> {
    if (list.length === 0) return list;
    const answer = await bridge.ask({ op: 'masks', values: list.slice(0, 1000).map((e) => e.value), site, how });
    return typeof answer !== 'string' && answer.masks ? list.filter((_, i) => !answer.masks![i]) : list;
  }

  async function check(req: CheckRequest, site: string): Promise<Checked> {
    if ((await allowList()).includes(site)) return { allowed: true, known: [], guesses: [] };
    const vault = await askVault(req.text, site, req.how);
    const out: Checked = { allowed: false, known: vault.known, guesses: [], unsure: vault.unsure, tell: vault.tell };
    const masked = apply(req.text, out.known);
    let { edits } = await search(masked, req.name);
    if (vault.open) edits = await noMasks(edits.map((e) => ({ ...e, value: masked.slice(e.start, e.end) })), site, req.how);
    // In a file the lines behind a secret keep their numbers. In a message
    // the empty lines would only be in the way.
    out.guesses = before(edits, out.known).map(({ start, end, name, ...e }) => ({ start, end, name, with: req.name ? e.with : e.with.trimEnd() }));
    await remember(site, req.how, [...out.known, ...out.guesses]);
    return out;
  }

  // checkFile looks into a file that is not plain text.
  async function checkFile(req: CheckFile, site: string): Promise<CheckedFile> {
    const out: CheckedFile = { allowed: false, found: [], left: [] };
    if ((await allowList()).includes(site)) return { ...out, allowed: true };
    let opened: Opened;
    try {
      const letters = atob(req.data);
      opened = await open(Uint8Array.from(letters, (c) => c.charCodeAt(0)), req.name, await personal());
      searchWorks = true;
    } catch {
      searchWorks = false;
      return { ...out, unsure: 'This browser does not run the search that looks into such a file.' };
    }
    out.left = opened.left;

    // The vault gets the texts of many small files at once.
    const batches: Opened['files'][] = [];
    let size = Infinity;
    for (const f of opened.files) {
      if (size + f.text.length > 2 << 20) {
        batches.push([]);
        size = 0;
      }
      batches.at(-1)!.push(f);
      size += f.text.length + 1;
    }
    for (const batch of batches) {
      const vault = await askVault(batch.map((f) => f.text).join('\n'), site, req.how);
      out.unsure ??= vault.unsure;
      out.tell ??= vault.tell;
      let from = 0;
      for (const f of batch) {
        const known = vault.known.filter((e) => e.start < from + f.text.length && e.end > from).map((e) => ({ ...e, start: e.start - from, end: e.end - from }));
        from += f.text.length + 1;
        let guesses = f.finds.filter((g) => !known.some((k) => k.start < g.end && g.start < k.end)).map((g) => ({ ...g, value: f.text.slice(g.start, g.end) }));
        if (vault.open) guesses = await noMasks(guesses, site, req.how);
        if (known.length + guesses.length === 0) continue;
        out.found.push((f.path === req.name ? '' : `in ${f.path}: `) + names([...known, ...guesses]));
        await remember(site, req.how, [...known, ...guesses]);
      }
    }
    return out;
  }

  async function status(site?: string): Promise<Status> {
    const answer = await bridge.ask({ op: 'status' });
    let vault: Status['vault'];
    if (typeof answer === 'string') vault = answer === 'none' ? 'no-bridge' : 'failed';
    else vault = !answer.running ? 'not-running' : answer.locked ? 'locked' : 'unlocked';
    if (vault === 'unlocked') await vaultState(true);
    const got = await chrome.storage.session.get('recent');
    return {
      vault,
      secrets: typeof answer === 'string' ? 0 : answer.secrets,
      search: searchWorks,
      everySite: await chrome.permissions.contains({ origins: EVERY_SITE }),
      allowed: site ? (await allowList()).includes(site) : false,
      personal: await personal(),
      recent: Array.isArray(got.recent) ? (got.recent as Recent[]) : [],
    };
  }

  // "Protect every site": once the browser has granted the wider permission,
  // the same page scripts are registered for every site. When the permission
  // is taken away, the registration goes too.
  async function syncEverySite() {
    const granted = await chrome.permissions.contains({ origins: EVERY_SITE });
    const registered = await chrome.scripting.getRegisteredContentScripts({ ids: EVERY_SITE_SCRIPTS });
    if (granted && registered.length < EVERY_SITE_SCRIPTS.length) {
      if (registered.length > 0) await chrome.scripting.unregisterContentScripts({ ids: registered.map((r) => r.id) });
      const all = { matches: EVERY_SITE, runAt: 'document_start', allFrames: true, persistAcrossSessions: true } as const;
      await chrome.scripting.registerContentScripts([
        { ...all, matches: [...all.matches], id: EVERY_SITE_SCRIPTS[0]!, js: ['content-scripts/content.js'], matchOriginAsFallback: true },
        { ...all, matches: [...all.matches], id: EVERY_SITE_SCRIPTS[1]!, js: ['content-scripts/files.js'], matchOriginAsFallback: true, world: 'MAIN' },
      ]);
    } else if (!granted && registered.length > 0) {
      await chrome.scripting.unregisterContentScripts({ ids: registered.map((r) => r.id) });
    }
  }
  chrome.permissions.onAdded.addListener(() => void syncEverySite());
  chrome.permissions.onRemoved.addListener(() => void syncEverySite());
  chrome.runtime.onInstalled.addListener(() => void syncEverySite());

  chrome.runtime.onMessage.addListener((msg: Message, sender, reply) => {
    // Only this extension's own pages and page scripts are answered.
    if (sender.id !== chrome.runtime.id) return false;
    const fromPage = sender.tab?.url ?? sender.url ?? '';
    let site = '';
    try {
      site = new URL(fromPage).hostname;
    } catch {
      /* no site */
    }
    const work = async (): Promise<unknown> => {
      switch (msg.kind) {
        case 'check':
          return check(msg, site);
        case 'check-file':
          return checkFile(msg, site);
        case 'status':
          return status(msg.site);
        case 'set-allowed': {
          // Only the extension's own pages may change the allow list, never
          // the script that runs inside a web page.
          if (!sender.url?.startsWith(chrome.runtime.getURL(''))) return null;
          const list = (await allowList()).filter((s) => s !== msg.site);
          if (msg.allowed) list.push(msg.site);
          await chrome.storage.local.set({ allow: list });
          return status(msg.site);
        }
        case 'set-personal':
          if (!sender.url?.startsWith(chrome.runtime.getURL(''))) return null;
          await chrome.storage.local.set({ personal: msg.on });
          return status(msg.site);
        case 'sync-every-site':
          await syncEverySite();
          return status();
      }
    };
    work().then(reply, () => reply(null));
    return true; // the answer comes later
  });
});
