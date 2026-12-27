// The part of windows.sh that plays a person at the browser. It runs in the
// container, with real clicks and keys, the clipboard of the screen there, the
// built extension and a real vault. It takes a picture of each step, and
// windows-frame.py puts them together.
import { execFileSync } from 'node:child_process';
import { copyFileSync, readFileSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:https';
import { createRequire } from 'node:module';

const { chromium } = createRequire('/node_modules/')('playwright-core');
const OUT = '/out';
const SITE = 'https://chat.example/'; // a name that nobody can own
const FILE = `${process.env.HOME}/shop/.env`;
const PROFILE = '/tmp/profile';
const KNOWN = 'FAKE-payment-key-of-the-demo-shop'; // in the vault: windows-inside.sh put it there
const UNKNOWN = 'FAKE-mail-password-5c2e9';
writeFileSync(FILE, `APP_NAME=shop\nPAYMENT_API_KEY=${KNOWN}\nSMTP_PASSWORD=${UNKNOWN}\n`);

const until = async (what, why) => {
  for (const end = Date.now() + 15_000; Date.now() < end; await new Promise((r) => setTimeout(r, 50))) {
    const got = await what();
    if (got) return got;
  }
  throw new Error(`waited too long: ${why}`);
};

// ---- the browser, with the extension ---------------------------------------

process.on('uncaughtExceptionMonitor', () => grab('failed'));
const grab = (name) => copyFileSync('/tmp/screen/Xvfb_screen0', `${OUT}/${name}.xwd`);
const server = createServer({ key: readFileSync('/cert/key.pem'), cert: readFileSync('/cert/cert.pem') }, (_, res) => {
  res.writeHead(200, { 'content-type': 'text/html; charset=utf-8' });
  res.end(readFileSync('/media/windows-chat.html'));
});
await new Promise((r) => server.listen(443, '127.0.0.1', r));

const context = await chromium.launchPersistentContext(PROFILE, {
  executablePath: '/chromium/chrome',
  headless: false,
  viewport: null,
  ignoreDefaultArgs: ['--enable-automation'],
  args: [
    '--test-type', // no line about the other switches
    '--force-device-scale-factor=2',
    `--window-size=${process.env.WINDOW}`,
    '--window-position=0,0',
    '--disable-extensions-except=/extension',
    '--load-extension=/extension',
    '--enable-unsafe-extension-debugging', // lets this script press the extension's button
    '--host-resolver-rules=MAP chat.example 127.0.0.1',
    `--ignore-certificate-errors-spki-list=${readFileSync('/cert/pin', 'utf8').trim()}`,
  ],
  env: { ...process.env, LD_LIBRARY_PATH: process.env.LIBS },
});
const worker = context.serviceWorkers()[0] ?? (await context.waitForEvent('serviceworker'));
const id = new URL(worker.url()).hostname;
execFileSync('claimtag', ['browser', 'install', '--browser', 'chromium', '--extension-id', id, '--dir', `${PROFILE}/NativeMessagingHosts`, '--yes']);

const browser = await context.browser().newBrowserCDPSession();
const targets = async (type) => (await browser.send('Target.getTargets', { filter: [{ type }] })).targetInfos;

// openPopup presses the extension's button in the toolbar. Playwright does not
// see the popup as a page, so it is reached through the debugging protocol.
async function openPopup(page) {
  await page.bringToFront();
  const tab = (await targets('tab')).find((t) => t.url === page.url());
  await browser.send('Extensions.triggerAction', { id, targetId: tab.targetId });
  const find = async () => (await targets('page')).find((t) => t.url === `chrome-extension://${id}/popup.html`);
  const { targetId } = await until(find, 'the popup');
  const { sessionId } = await browser.send('Target.attachToTarget', { targetId, flatten: false });
  const waiting = new Map();
  browser.on('Target.receivedMessageFromTarget', (e) => {
    const answer = JSON.parse(e.message);
    waiting.get(answer.id)?.(answer.result);
  });
  const send = (method, params) =>
    new Promise((done) => {
      waiting.set(waiting.size + 1, done);
      void browser.send('Target.sendMessageToTarget', { sessionId, message: JSON.stringify({ id: waiting.size, method, params }) });
    });
  const run = async (expression) => (await send('Runtime.evaluate', { expression, returnByValue: true })).result.value;
  await until(() => run(`document.querySelector('#site').textContent`), 'what the popup says');
  return {
    run,
    async click(selector) {
      const [x, y] = await run(`(() => { const b = document.querySelector('${selector}').getBoundingClientRect(); return [b.x + b.width / 2, b.y + b.height / 2]; })()`);
      for (const type of ['mousePressed', 'mouseReleased']) await send('Input.dispatchMouseEvent', { type, x, y, button: 'left', clickCount: 1 });
    },
    async close() {
      await browser.send('Target.closeTarget', { targetId });
      await until(async () => !(await find()), 'the popup to go');
    },
  };
}

// The user puts this one site under protection, in the popup. The browser then
// asks whether the extension may read the site. Nobody can press that button
// from here, so the yes is given before, on the browser's page of extensions.
const settings = await context.newPage();
await settings.goto('chrome://extensions/');
await settings.evaluate(([i, host]) => chrome.developerPrivate.addHostPermission(i, host), [id, `${SITE}*`]);
await settings.evaluate((i) => chrome.developerPrivate.updateExtensionConfiguration({ extensionId: i, pinnedToToolbar: true }), id);
const chat = await context.newPage();
await chat.goto(SITE);
await settings.close();
for (const p of context.pages()) if (p !== chat) await p.close();
const popup = await openPopup(chat);
await popup.click('#own');
await until(() => popup.run(`document.querySelector('#own').checked && document.querySelector('#site').textContent.includes('protected from now on')`), 'the switch');
await popup.close();
await chat.reload();

// ---- a paste, step by step ---------------------------------------------------

// The file, as the browser shows a text, in a window of its own.
const opened = context.waitForEvent('page');
await browser.send('Target.createTarget', { url: `file://${FILE}`, newWindow: true });
const pages = { file: await opened, chat };
const cdp = {};
await pages.file.waitForLoadState();
for (const [name, page] of Object.entries(pages)) {
  const [width, height] = JSON.parse(process.env.PAGES)[name];
  cdp[name] = await context.newCDPSession(page);
  await cdp[name].send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: Number(process.env.SCALE), mobile: false });
}

// placeOf returns the rectangles of a text in a page. The text of a field is
// measured in a copy of the field, which is gone again before the next picture.
const placeOf = (page, text) =>
  page.evaluate((t) => {
    const box = document.querySelector('textarea');
    let from = document.querySelector('pre');
    if (box) {
      const { x, y } = box.getBoundingClientRect();
      from = document.createElement('div');
      from.textContent = box.value;
      const { font, letterSpacing, width } = getComputedStyle(box);
      Object.assign(from.style, { position: 'fixed', left: `${x}px`, top: `${y - box.scrollTop}px`, whiteSpace: 'pre-wrap', overflowWrap: 'break-word', font, letterSpacing, width });
      document.body.append(from);
    }
    const node = from.firstChild;
    const at = node?.data.indexOf(t) ?? -1;
    const range = document.createRange();
    if (at >= 0) {
      range.setStart(node, at);
      range.setEnd(node, at + t.length);
    }
    const out = at < 0 ? [] : [...range.getClientRects()].map((r) => [r.x, r.y, r.width, r.height]);
    if (box) from.remove();
    return out;
  }, text);

const steps = [];
const marks = { file: [], chat: [] };
const shown = {};
// step notes what the person did, and what both windows look like after it.
// travel and hold are the milliseconds that windows-frame.py gives it.
async function step(where, [x, y], { travel = 0, hold = 0, keys = '', press = false, still = false } = {}) {
  for (const name of Object.keys(pages)) {
    if (name !== where && shown[name]) continue;
    shown[name] = `${name}-${String(steps.length).padStart(2, '0')}.png`;
    const { data } = await cdp[name].send('Page.captureScreenshot', { format: 'png' });
    writeFileSync(`${OUT}/${shown[name]}`, Buffer.from(data, 'base64'));
  }
  steps.push({ where, x, y, travel, hold, keys, press, still, shown: { ...shown }, marks: structuredClone(marks) });
}

// copyLines drags the mouse over a part of the file and presses Ctrl+C.
async function copyLines(from, end, travel) {
  const { mouse, keyboard } = pages.file;
  await mouse.move(...from);
  await step('file', from, { travel, hold: 120 });
  await mouse.down();
  let at = from;
  for (let k = 1; k <= 8; k++) {
    at = from.map((c, i) => c + ((end[i] - c) * k) / 8);
    await mouse.move(...at);
    await step('file', at, { travel: 60, press: true });
  }
  await mouse.up();
  await keyboard.press('Control+C');
  await step('file', at, { hold: 850, keys: 'Ctrl+C' });
}

const box = chat.locator('#box');
const b = await box.boundingBox();
const rest = [b.x + b.width * 0.45, b.y + b.height * 0.84]; // on the third line, which stays free for the second paste

marks.file.push({ kind: 'original', at: await placeOf(pages.file, KNOWN) }, { kind: 'original', at: await placeOf(pages.file, UNKNOWN) });
const beside = async (text, side) => {
  const [[x, y, width, height]] = await placeOf(pages.file, text);
  return [side === 'left' ? x - 3 : x + width + 3, y + height / 2];
};
const lastLine = await beside('SMTP_PASSWORD=', 'left');
await step('chat', [rest[0] + 60, rest[1] - 120], { hold: 700 });

// A secret that the vault knows.
await copyLines(await beside('APP_NAME=', 'left'), lastLine, 500);
await chat.mouse.click(...rest);
await step('chat', rest, { travel: 450, hold: 250, press: true });
await chat.keyboard.press('Control+V');
const mask = (await until(async () => /ctag_\w+/.exec(await box.inputValue()), 'the mask'))[0];
marks.chat.push({ kind: 'mask', at: await placeOf(chat, mask) });
await step('chat', rest, { hold: 3000, keys: 'Ctrl+V' });
await chat.waitForTimeout(6500); // the notice goes by itself
await step('chat', rest);

// One that it does not know.
await copyLines(await beside(UNKNOWN, 'right'), lastLine, 450);
await chat.mouse.click(...rest);
await step('chat', rest, { travel: 450, hold: 200, press: true });
await chat.keyboard.press('Control+V');

// The notice hides its inside from the page. The debugging protocol sees it.
await cdp.chat.send('DOM.enable');
const button = await until(async () => {
  const { nodes } = await cdp.chat.send('DOM.getFlattenedDocument', { depth: -1, pierce: true });
  const label = nodes.find((n) => n.nodeValue === 'Insert masked');
  return label && (await cdp.chat.send('DOM.getBoxModel', { nodeId: label.parentId })).model.content;
}, 'the question');
await step('chat', rest, { hold: 2100, keys: 'Ctrl+V', still: true });
const yes = [(button[0] + button[2]) / 2, (button[1] + button[5]) / 2 + 4];
await chat.mouse.move(...yes);
await step('chat', yes, { travel: 500, hold: 250, press: true });
await chat.mouse.click(...yes);
const note = (await until(async () => /\[hidden by [^\]]+\]/.exec(await box.inputValue()), 'the text with the note'))[0];
marks.chat.push({ kind: 'note', at: await placeOf(chat, note) });
await step('chat', yes, { hold: 2800 });

const text = await box.inputValue();
if (text.includes(KNOWN) || text.includes(UNKNOWN)) throw new Error('an original is in the page: these pictures must not be used');
writeFileSync(`${OUT}/chat.json`, JSON.stringify({ steps, scale: Number(process.env.SCALE) }, null, 1));

// ---- the browser's window with the popup ---------------------------------------

await pages.file.close();
await cdp.chat.send('Emulation.clearDeviceMetricsOverride');
const shot = await openPopup(chat);
await chat.waitForTimeout(1000);
grab('popup');
const place = await shot.run('[screenX, screenY, innerWidth, innerHeight, devicePixelRatio]');
const [top, width, title] = await chat.evaluate(() => [screenY, outerWidth, document.title]);
const dots = place.pop();
writeFileSync(`${OUT}/popup.json`, JSON.stringify({ popup: place.map((v) => v * dots), top: (top + 42) * dots, width: width * dots, title }));
await context.close();
process.exit(0);
