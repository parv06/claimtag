import { chromium, expect, type BrowserContext, type Page } from '@playwright/test';
import { spawn, spawnSync, type ChildProcess } from 'node:child_process';
import { closeSync, existsSync, mkdirSync, openSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer, type Server } from 'node:http';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = dirname(fileURLToPath(import.meta.url));
export const repo = resolve(here, '../../..');
export const extensionDir = resolve(here, '../../.output/chrome-mv3-test');
const bin = process.env.CLAIMTAG_BIN ?? join(repo, 'bin');

// Fake values from fixtures/secrets.json. None of them opens anything.
export const fixtures = JSON.parse(readFileSync(join(repo, 'fixtures/secrets.json'), 'utf8')) as {
  passphrase: string;
  secrets: { name: string; value: string }[];
};

// The test page stands in for a chat site. window.got records everything
// the page itself received. It has the kinds of fields and buttons that such
// sites are made of.
const PAGE = `<!doctype html><meta charset="utf-8"><title>test chat</title>
<textarea id="box" rows="4" cols="60"></textarea> <button id="send">Send</button> <div id="sendtoo">Send, too</div>
<div id="rich" contenteditable="true" style="border:1px solid;min-height:40px"></div>
<form id="form"><input id="line" name="q" size="60"> <button id="go">Go</button></form>
<input id="file" type="file" multiple> <button id="pick">Attach</button>
<div id="zone" style="border:1px dashed;height:60px">drop here</div>
<div id="own" contenteditable="true" style="border:1px solid;min-height:40px"></div>
<div id="model" contenteditable="true" style="border:1px solid;min-height:40px;white-space:pre-wrap"></div>
<div id="parts" contenteditable="true" style="border:1px solid"><p>one</p><p>two</p></div>
<x-field id="shadow"></x-field>
<iframe id="frame" width="400" height="60"></iframe>
<textarea id="lines" rows="3"></textarea>
<input id="pass" type="password"> <input id="amount" type="number">
<div id="only" contenteditable="plaintext-only" style="border:1px solid;min-height:20px"></div>
<script>
  window.got = { sent: [], files: [], pasted: [], early: [], seen: [] };
  const $ = (id) => document.getElementById(id);
  const read = (f) => f.text().then((t) => window.got.files.push({ name: f.name, text: t }));
  const text = (e) => e.clipboardData.getData('text/plain') + e.clipboardData.getData('text/html');
  // A page's first listener for a paste, before all others.
  window.addEventListener('paste', (e) => { if (e.isTrusted || text(e)) window.got.early.push(text(e)); }, true);
  const send = () => window.got.sent.push($('box').value);
  $('box').addEventListener('keydown', (e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); send(); } });
  $('box').addEventListener('paste', (e) => { window.got.pasted.push(text(e)); for (const f of e.clipboardData.files) read(f); });
  $('send').addEventListener('click', send);
  $('sendtoo').addEventListener('click', send);
  $('form').addEventListener('submit', (e) => { e.preventDefault(); window.got.sent.push($('line').value); });
  for (const event of ['input', 'change']) $('file').addEventListener(event, (e) => { window.got.seen.push(event); if (event === 'change') for (const f of e.target.files) read(f); });
  $('pick').addEventListener('click', () => {
    const input = document.createElement('input'); // never put into the page
    input.type = 'file';
    input.onchange = () => { for (const f of input.files) read(f); };
    input.click();
  });
  const zone = $('zone');
  zone.addEventListener('dragover', (e) => e.preventDefault());
  zone.addEventListener('drop', (e) => { e.preventDefault(); for (const f of e.dataTransfer.files) read(f); });

  // An editor that does its own thing with a paste.
  $('own').addEventListener('paste', (e) => {
    e.preventDefault();
    const p = document.createElement('p');
    p.textContent = '> ' + e.clipboardData.getData('text/plain');
    $('own').append(p);
  });

  // An editor that keeps its text in a model, draws every word by itself, and
  // undoes what others change in the page.
  {
    const el = $('model');
    let text = '', drawing = false;
    const place = (node, offset) => { const r = document.createRange(); r.setStart(el, 0); r.setEnd(node, offset); return r.toString().length; };
    const draw = (cursor) => {
      drawing = true;
      el.replaceChildren(...(text.match(/\\S+|\\s+/g) || []).map((w) => { const s = document.createElement('span'); s.textContent = w; return s; }));
      let left = cursor;
      for (const s of el.childNodes) {
        if (left <= s.textContent.length) { getSelection().collapse(s.firstChild, left); break; }
        left -= s.textContent.length;
      }
      setTimeout(() => (drawing = false), 0);
    };
    el.addEventListener('beforeinput', (e) => {
      e.preventDefault();
      const r = e.getTargetRanges()[0];
      const from = place(r.startContainer, r.startOffset), to = place(r.endContainer, r.endOffset);
      const typed = e.inputType.startsWith('insert') ? (e.data ?? (e.dataTransfer ? e.dataTransfer.getData('text/plain') : '')) : '';
      text = text.slice(0, from) + typed + text.slice(to);
      draw(from + typed.length);
      el.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: e.inputType, data: typed }));
    });
    new MutationObserver(() => { if (!drawing && el.textContent !== text) draw(text.length); }).observe(el, { childList: true, characterData: true, subtree: true });
    window.modelText = () => text;
  }

  customElements.define('x-field', class extends HTMLElement {
    constructor() { super(); this.attachShadow({ mode: 'open' }).innerHTML = '<textarea id="within" rows="2"></textarea>'; }
  });
  $('frame').contentDocument.designMode = 'on';
</script>`;

export interface World {
  context: BrowserContext;
  page: Page;
  extensionId: string;
  url: string;
  popup(): Promise<Page>; // in a tab of its own
  button(address?: string): Promise<Popup>; // over the page, as after a click on the button
  settings(): Promise<Settings>;
  restart(): Promise<void>; // the browser is closed and opened again, with the same profile
  lock(): void;
  unlock(): void;
  close(): Promise<void>;
}

// Popup is the popup that the browser itself opens over a page. Playwright
// does not see it as a page, so it is reached through the debugging protocol.
export interface Popup {
  run<T>(code: string): Promise<T>;
  text(selector: string): Promise<string>;
  shown(selector: string): Promise<boolean>;
  ticked(selector: string): Promise<boolean>;
  click(selector: string): Promise<void>;
  errors: string[];
  close(): Promise<void>;
}

async function openPopup(context: BrowserContext, page: Page, extensionId: string, address = page.url()): Promise<Popup> {
  const browser = await context.browser()!.newBrowserCDPSession();
  const targets = async (type: string) => (await browser.send('Target.getTargets', { filter: [{ type }] })).targetInfos;
  await page.bringToFront();
  const tab = async () => (await targets('tab')).find((t) => t.url === address)?.targetId ?? '';
  await expect.poll(tab, `a tab with ${address}`).not.toBe('');
  await browser.send('Extensions.triggerAction', { id: extensionId, targetId: await tab() });
  const isPopup = (t: { url: string }) => t.url === `chrome-extension://${extensionId}/popup.html`;
  await expect.poll(async () => (await targets('page')).filter(isPopup).length).toBe(1);
  const { targetId } = (await targets('page')).find(isPopup)!;
  const { sessionId } = await browser.send('Target.attachToTarget', { targetId, flatten: false });

  const errors: string[] = [];
  const waiting = new Map<number, (answer: any) => void>();
  browser.on('Target.receivedMessageFromTarget', (e) => {
    const msg = JSON.parse(e.message);
    if (msg.id) waiting.get(msg.id)?.(msg);
    if (msg.method === 'Runtime.exceptionThrown') errors.push(msg.params.exceptionDetails.exception?.description ?? msg.params.exceptionDetails.text);
    if (msg.method === 'Runtime.consoleAPICalled') errors.push(JSON.stringify(msg.params.args));
  });
  let id = 0;
  const send = (method: string, params: object = {}) =>
    new Promise<any>((done, fail) => {
      waiting.set(++id, done);
      browser.send('Target.sendMessageToTarget', { sessionId, message: JSON.stringify({ id, method, params }) }).catch(fail);
    });
  await send('Runtime.enable');
  const run = async <T>(code: string): Promise<T> => {
    const { result } = await send('Runtime.evaluate', { expression: code, awaitPromise: true, returnByValue: true });
    if (result.exceptionDetails) throw new Error(result.exceptionDetails.exception?.description ?? 'the popup threw');
    return result.result.value;
  };
  const find = (selector: string) => `document.querySelector(${JSON.stringify(selector)})`;
  // It has asked everybody when the line about the site is there.
  await expect.poll(() => run<string>(`${find('#site')}.textContent`)).not.toBe('');
  return {
    run,
    errors,
    text: (selector) => run(`${find(selector)}.textContent`),
    shown: (selector) => run(`${find(selector)}.checkVisibility()`),
    ticked: (selector) => run(`${find(selector)}.checked`),
    // A real press of the mouse: the browser asks for a permission only then.
    async click(selector) {
      const at = await run<{ x: number; y: number }>(`(() => { const b = ${find(selector)}.getBoundingClientRect(); return { x: b.x + b.width / 2, y: b.y + b.height / 2 }; })()`);
      for (const type of ['mousePressed', 'mouseReleased']) await send('Input.dispatchMouseEvent', { type, ...at, button: 'left', clickCount: 1 });
    },
    async close() {
      // It closes by itself when another tab comes to the front.
      await browser.send('Target.closeTarget', { targetId }).catch(() => null);
      await expect.poll(async () => (await targets('page')).filter(isPopup).length).toBe(0);
      await browser.detach();
    },
  };
}

// Settings is the browser's own page for its extensions, on which the user
// can give and take what an extension may read.
export interface Settings {
  let(host: string): Promise<void>;
  take(host: string): Promise<void>;
  reload(): Promise<void>;
}

async function openSettings(context: BrowserContext, extensionId: string): Promise<Settings> {
  const call = async (name: string, ...args: unknown[]) => {
    const page = await context.newPage();
    await page.goto('chrome://extensions/');
    await page.evaluate(([n, a]) => (window as any).chrome.developerPrivate[n as string](...(a as unknown[])), [name, args]);
    await page.close();
  };
  return {
    let: (host) => call('addHostPermission', extensionId, host),
    take: (host) => call('removeHostPermission', extensionId, host),
    async reload() {
      await call('updateProfileConfiguration', { inDeveloperMode: true }); // or it stays switched off
      await call('reload', extensionId, { failQuietly: true });
    },
  };
}

function claimtag(env: NodeJS.ProcessEnv, args: string[], input = '', passphraseFile = '') {
  // The fake passphrase goes in on its own file descriptor, never as an argument.
  const fd = passphraseFile ? openSync(passphraseFile, 'r') : undefined;
  const res = spawnSync(join(bin, 'claimtag'), fd === undefined ? args : [...args, '--passphrase-fd', '3'], {
    env,
    input,
    stdio: fd === undefined ? ['pipe', 'pipe', 'pipe'] : ['pipe', 'pipe', 'pipe', fd],
  });
  if (fd !== undefined) closeSync(fd);
  if (res.status !== 0) throw new Error(`claimtag ${args[0]} failed: ${res.stderr}`);
}

// bridge "silent" is one that never answers, "broken" one that ends at once.
export async function start(opts: { vault: boolean; bridge?: 'silent' | 'broken' }): Promise<World> {
  if (!existsSync(join(extensionDir, 'manifest.json'))) throw new Error('build the test extension first: npm run build:test');
  // The system's temporary folder (TMPDIR where it is set), and nothing
  // beside the repository.
  const tmpRoot = tmpdir();
  mkdirSync(tmpRoot, { recursive: true });
  const work = mkdtempSync(join(tmpRoot, 'x-'));
  const profile = join(work, 'profile');
  const env: NodeJS.ProcessEnv = { PATH: process.env.PATH, HOME: work, CLAIMTAG_HOME: join(work, 'ct') };
  let daemon: ChildProcess | undefined;
  const passFile = join(work, 'fake-passphrase');

  if (opts.vault) {
    mkdirSync(env.CLAIMTAG_HOME!);
    // --agent-callers allow: creating a vault is refused to a program that an
    // AI tool started, and an AI tool may be what runs these tests.
    daemon = spawn(join(bin, 'claimtagd'), ['--broker', 'off', '--agent-callers', 'allow'], { env, stdio: 'ignore' });
    const until = Date.now() + 10_000;
    while (!existsSync(join(env.CLAIMTAG_HOME!, 'claimtagd.sock'))) {
      if (Date.now() > until) throw new Error('claimtagd did not start');
      await new Promise((r) => setTimeout(r, 50));
    }
    writeFileSync(passFile, fixtures.passphrase + '\n', { mode: 0o600 });
    claimtag(env, ['init'], '', passFile);
    for (const s of fixtures.secrets) claimtag(env, ['add', s.name], s.value + '\n');
  }

  const server: Server = createServer((req, res) => {
    // A site can forbid that HTML is made out of a text.
    const strict = req.url === '/strict' ? { 'content-security-policy': "require-trusted-types-for 'script'" } : {};
    res.writeHead(200, { 'content-type': 'text/html', ...strict });
    res.end(PAGE);
  });
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
  const address = server.address();
  const url = `http://127.0.0.1:${typeof address === 'object' && address ? address.port : 0}/`;

  const launch = () =>
    chromium.launchPersistentContext(profile, {
      channel: 'chromium', // the bundled browser; it can load an unpacked extension without a window
      headless: true,
      // The last one lets a test press the extension's button.
      args: [`--disable-extensions-except=${extensionDir}`, `--load-extension=${extensionDir}`, '--enable-unsafe-extension-debugging'],
      // The bridge inherits CLAIMTAG_HOME from the browser. Without a screen
      // the browser has a clipboard of its own, and cannot reach the machine's.
      env: { ...process.env, ...env, DISPLAY: '', WAYLAND_DISPLAY: '' },
    });
  const context = await launch();
  const worker = context.serviceWorkers()[0] ?? (await context.waitForEvent('serviceworker'));
  const extensionId = new URL(worker.url()).hostname;

  if (opts.vault || opts.bridge) {
    let host = join(bin, 'claimtag-host');
    if (opts.bridge) {
      host = join(work, 'bridge.sh');
      // The silent one keeps its output open. Without that the browser takes
      // it for one that has ended.
      writeFileSync(host, opts.bridge === 'silent' ? '#!/bin/sh\nexec cat 3>&1 >/dev/null\n' : '#!/bin/sh\nexit 1\n', { mode: 0o700 });
    }
    // The browser looks for the bridge's manifest inside its profile folder,
    // so the test writes nothing outside its own work folder.
    const dir = join(profile, 'NativeMessagingHosts');
    mkdirSync(dir, { recursive: true });
    writeFileSync(
      join(dir, 'io.claimtag.host.json'),
      JSON.stringify({
        name: 'io.claimtag.host',
        description: 'test',
        path: host,
        type: 'stdio',
        allowed_origins: [`chrome-extension://${extensionId}/`],
      }),
    );
  }

  const page = await context.newPage();
  await page.goto(url);
  const world: World = {
    context,
    page,
    extensionId,
    url,
    async popup() {
      const p = await world.context.newPage();
      await p.goto(`chrome-extension://${extensionId}/popup.html`);
      return p;
    },
    button: (address) => openPopup(world.context, world.page, extensionId, address),
    settings: () => openSettings(world.context, extensionId),
    async restart() {
      await world.context.close();
      world.context = await launch();
      world.page = await world.context.newPage();
    },
    lock: () => claimtag(env, ['lock']),
    unlock: () => claimtag(env, ['unlock'], '', passFile),
    async close() {
      await world.context.close();
      server.close();
      daemon?.kill();
      rmSync(work, { recursive: true, force: true });
    },
  };
  return world;
}

// paste sends a paste event that carries text, as the browser does. The
// machine's own clipboard is not touched.
export async function paste(page: Page, selector: string, text: string) {
  await page.focus(selector);
  await page.evaluate(
    ([sel, t]) => {
      const dt = new DataTransfer();
      dt.setData('text/plain', t!);
      document.querySelector(sel!)!.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }));
    },
    [selector, text],
  );
}

export async function dropFile(page: Page, selector: string, name: string, text: string) {
  await page.evaluate(
    ([sel, n, t]) => {
      const dt = new DataTransfer();
      dt.items.add(new File([t!], n!, { type: 'text/plain' }));
      document.querySelector(sel!)!.dispatchEvent(new DragEvent('drop', { dataTransfer: dt, bubbles: true, cancelable: true }));
    },
    [selector, name, text],
  );
}

interface Got {
  sent: string[];
  files: { name: string; text: string }[];
  pasted: string[]; // what the field's own listener for a paste was given
  early: string[]; // the same for a listener on the window
  seen: string[]; // events of the file button
}

export const got = (page: Page) => page.evaluate(() => (window as unknown as { got: Got }).got);

// pasteAll sends a paste event with several kinds of data and with files.
export async function pasteAll(page: Page, selector: string, strings: Record<string, string>, files: { name: string; type?: string; text: string }[] = []) {
  await page.locator(selector).evaluate(
    (el, [data, list]) => {
      const dt = new DataTransfer();
      for (const [type, text] of Object.entries(data)) dt.setData(type, text);
      for (const f of list) dt.items.add(new File([f.text], f.name, { type: f.type ?? '' }));
      (el as HTMLElement).focus();
      el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true, composed: true }));
    },
    [strings, files] as const,
  );
}

// dropText sends a drop event that carries text, as when a selection is dragged into a field.
export async function dropText(page: Page, selector: string, text: string) {
  await page.evaluate(
    ([sel, t]) => {
      const dt = new DataTransfer();
      dt.setData('text/plain', t!);
      document.querySelector(sel!)!.dispatchEvent(new DragEvent('drop', { dataTransfer: dt, bubbles: true, cancelable: true }));
    },
    [selector, text],
  );
}

// reallyDrop has the browser itself drop text or files on a part of the page,
// so that it does its own part of the work, too.
export async function reallyDrop(page: Page, selector: string, what: { text?: string; html?: string; files?: string[] }) {
  const box = (await page.locator(selector).boundingBox())!;
  const cdp = await page.context().newCDPSession(page);
  const items = [];
  if (what.text !== undefined) items.push({ mimeType: 'text/plain', data: what.text });
  if (what.html !== undefined) items.push({ mimeType: 'text/html', data: what.html });
  const at = { x: box.x + 5, y: box.y + 5, data: { items, files: what.files ?? [], dragOperationsMask: 1 } };
  for (const type of ['dragEnter', 'dragOver', 'drop'] as const) await cdp.send('Input.dispatchDragEvent', { type, ...at });
  await cdp.detach();
}

// textOf reads a field the way a person sees it.
export const textOf = (page: Page, selector: string) =>
  page.locator(selector).evaluate((el) => (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement ? el.value : (el as HTMLElement).innerText));
