import { Bridge } from '../lib/bridge';
import type { Found, MaskRequest, MaskResult, Message, Recent, Status } from '../lib/messages';
import { applyRules } from '../lib/rules';
import { EVERY_SITE } from '../lib/sites';

const EVERY_SITE_SCRIPT = 'claimtag-every-site';

export default defineBackground(() => {
  const bridge = new Bridge();

  async function allowList(): Promise<string[]> {
    const got = await chrome.storage.local.get('allow');
    return Array.isArray(got.allow) ? (got.allow as string[]) : [];
  }

  // remember keeps the last items for the popup: a name and a mask, never
  // the text that was checked. It lives in session storage and is gone when
  // the browser closes.
  async function remember(site: string, how: Recent['how'], found: Found[]) {
    const got = await chrome.storage.session.get('recent');
    const recent: Recent[] = Array.isArray(got.recent) ? (got.recent as Recent[]) : [];
    for (const f of found) recent.unshift({ at: Date.now(), site, how, what: `${f.name} → ${f.mask}` });
    await chrome.storage.session.set({ recent: recent.slice(0, 20) });
  }

  async function mask(req: MaskRequest, site: string): Promise<MaskResult> {
    if ((await allowList()).includes(site)) return { mode: 'allowed', text: req.text, found: [] };

    let note: string | undefined;
    const answer = await bridge.ask({ op: 'mask', text: req.text, site, how: req.how });
    if (answer?.ok && typeof answer.text === 'string') {
      const found = answer.found ?? [];
      if (found.length > 0) await remember(site, req.how, found);
      return { mode: 'vault', text: answer.text, found };
    }
    if (answer?.code === 'locked') note = 'The vault is locked, so only key formats were checked.';
    else if (answer?.code === 'too-large') note = 'The text was too large for the vault, so only key formats were checked.';

    // No vault: key formats only. The text is not changed here; the page
    // script offers the masked version to the user.
    const ruled = applyRules(req.text);
    if (ruled.found.length > 0) await remember(site, req.how, ruled.found);
    return { mode: 'rules', text: req.text, found: ruled.found, offer: ruled.text, note };
  }

  async function status(site?: string): Promise<Status> {
    const answer = await bridge.ask({ op: 'status' });
    const vault: Status['vault'] = !answer ? 'no-bridge' : !answer.running ? 'not-running' : answer.locked ? 'locked' : 'unlocked';
    const got = await chrome.storage.session.get('recent');
    return {
      vault,
      secrets: answer?.secrets ?? 0,
      everySite: await chrome.permissions.contains({ origins: EVERY_SITE }),
      allowed: site ? (await allowList()).includes(site) : false,
      recent: Array.isArray(got.recent) ? (got.recent as Recent[]) : [],
    };
  }

  // "Protect every site": once the browser has granted the wider permission,
  // the same page script is registered for every site. When the permission
  // is taken away, the registration goes too.
  async function syncEverySite() {
    const granted = await chrome.permissions.contains({ origins: EVERY_SITE });
    const registered = await chrome.scripting.getRegisteredContentScripts({ ids: [EVERY_SITE_SCRIPT] });
    if (granted && registered.length === 0) {
      await chrome.scripting.registerContentScripts([
        {
          id: EVERY_SITE_SCRIPT,
          js: ['content-scripts/content.js'],
          matches: EVERY_SITE,
          runAt: 'document_start',
          allFrames: true,
          persistAcrossSessions: true,
        },
      ]);
    } else if (!granted && registered.length > 0) {
      await chrome.scripting.unregisterContentScripts({ ids: [EVERY_SITE_SCRIPT] });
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
        case 'mask':
          return mask(msg, site);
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
        case 'sync-every-site':
          await syncEverySite();
          return status();
      }
    };
    work().then(reply, () => reply(null));
    return true; // the answer comes later
  });
});
