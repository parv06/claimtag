import { chromium, type BrowserContext, type Page } from '@playwright/test';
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
// the page itself received.
const PAGE = `<!doctype html><meta charset="utf-8"><title>test chat</title>
<textarea id="box" rows="4" cols="60"></textarea>
<div id="rich" contenteditable="true" style="border:1px solid;min-height:40px"></div>
<form id="form"><input id="line" name="q" size="60"></form>
<input id="file" type="file">
<div id="zone" style="border:1px dashed;height:60px">drop here</div>
<script>
  window.got = { sent: [], files: [], pasteSeen: 0 };
  const read = (f) => f.text().then((t) => window.got.files.push({ name: f.name, text: t }));
  document.getElementById('box').addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); window.got.sent.push(e.target.value); }
  });
  document.getElementById('box').addEventListener('paste', () => window.got.pasteSeen++);
  document.getElementById('form').addEventListener('submit', (e) => { e.preventDefault(); window.got.sent.push(document.getElementById('line').value); });
  document.getElementById('file').addEventListener('change', (e) => { for (const f of e.target.files) read(f); });
  const zone = document.getElementById('zone');
  zone.addEventListener('dragover', (e) => e.preventDefault());
  zone.addEventListener('drop', (e) => { e.preventDefault(); for (const f of e.dataTransfer.files) read(f); });
</script>`;

export interface World {
  context: BrowserContext;
  page: Page;
  extensionId: string;
  url: string;
  popup(): Promise<Page>;
  close(): Promise<void>;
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

export async function start(opts: { vault: boolean }): Promise<World> {
  if (!existsSync(join(extensionDir, 'manifest.json'))) throw new Error('build the test extension first: npm run build:test');
  // The system's temporary folder (TMPDIR where it is set), and nothing
  // beside the repository.
  const tmpRoot = tmpdir();
  mkdirSync(tmpRoot, { recursive: true });
  const work = mkdtempSync(join(tmpRoot, 'x-'));
  const profile = join(work, 'profile');
  const env: NodeJS.ProcessEnv = { PATH: process.env.PATH, HOME: work, CLAIMTAG_HOME: join(work, 'ct') };
  let daemon: ChildProcess | undefined;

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
    const passFile = join(work, 'fake-passphrase');
    writeFileSync(passFile, fixtures.passphrase + '\n', { mode: 0o600 });
    claimtag(env, ['init'], '', passFile);
    rmSync(passFile);
    for (const s of fixtures.secrets) claimtag(env, ['add', s.name], s.value + '\n');
  }

  const server: Server = createServer((_req, res) => {
    res.writeHead(200, { 'content-type': 'text/html' });
    res.end(PAGE);
  });
  await new Promise<void>((r) => server.listen(0, '127.0.0.1', r));
  const address = server.address();
  const url = `http://127.0.0.1:${typeof address === 'object' && address ? address.port : 0}/`;

  const context = await chromium.launchPersistentContext(profile, {
    channel: 'chromium', // the bundled browser; it can load an unpacked extension without a window
    headless: true,
    args: [`--disable-extensions-except=${extensionDir}`, `--load-extension=${extensionDir}`],
    env: { ...process.env, ...env }, // the bridge inherits CLAIMTAG_HOME from the browser
  });
  const worker = context.serviceWorkers()[0] ?? (await context.waitForEvent('serviceworker'));
  const extensionId = new URL(worker.url()).hostname;

  if (opts.vault) {
    // The browser looks for the bridge's manifest inside its profile folder,
    // so the test writes nothing outside its own work folder.
    const dir = join(profile, 'NativeMessagingHosts');
    mkdirSync(dir, { recursive: true });
    writeFileSync(
      join(dir, 'io.claimtag.host.json'),
      JSON.stringify({
        name: 'io.claimtag.host',
        description: 'test',
        path: join(bin, 'claimtag-host'),
        type: 'stdio',
        allowed_origins: [`chrome-extension://${extensionId}/`],
      }),
    );
  }

  const page = await context.newPage();
  await page.goto(url);
  return {
    context,
    page,
    extensionId,
    url,
    async popup() {
      const p = await context.newPage();
      await p.goto(`chrome-extension://${extensionId}/popup.html`);
      return p;
    },
    async close() {
      await context.close();
      server.close();
      daemon?.kill();
      rmSync(work, { recursive: true, force: true });
    },
  };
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

export const got = (page: Page) =>
  page.evaluate(() => (window as unknown as { got: { sent: string[]; files: { name: string; text: string }[]; pasteSeen: number } }).got);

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

// textOf reads a field the way a person sees it.
export const textOf = (page: Page, selector: string) =>
  page.locator(selector).evaluate((el) => (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement ? el.value : (el as HTMLElement).innerText));
