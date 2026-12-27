// The part of windows.sh that plays a person in VS Code. It runs in the
// container, with the plugin installed as anybody would install it and a real
// vault, and takes one picture: the pointer rests on an original in a file.
import { execFileSync, spawn } from 'node:child_process';
import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { createRequire } from 'node:module';

const { chromium } = createRequire('/node_modules/')('playwright-core');
const { HOME, VSCODE, LIBS } = process.env;
const KNOWN = ['FAKE-payment-key-of-the-demo-shop', 'FAKE-demo-db-password-77e1']; // in the vault: windows-inside.sh put them there
const UNKNOWN = 'FAKE-mail-password-5c2e9';
const [width, height] = JSON.parse(process.env.PAGE);
const scale = Number(process.env.SCALE);

process.on('uncaughtExceptionMonitor', () => copyFileSync('/tmp/screen/Xvfb_screen0', '/out/failed.xwd'));
const until = async (what, why) => {
  for (const end = Date.now() + 40_000; Date.now() < end; await new Promise((r) => setTimeout(r, 100))) {
    const got = await Promise.resolve(what()).catch(() => null);
    if (got) return got;
  }
  throw new Error(`waited too long: ${why}`);
};

// The file has all three: a mask, a value that the vault does not know, and an
// original that somebody has just written into it.
const file = `${HOME}/shop/config.yml`;
writeFileSync(file, `app: shop
port: 8080

database:
  host: db.internal
  password: ${KNOWN[1]}

mail:
  host: smtp.internal
  password: ${UNKNOWN}
`);
execFileSync('claimtag', ['mask-file', file], { stdio: 'ignore' });
writeFileSync(file, `${readFileSync(file, 'utf8')}
payment:
  api_key: ${KNOWN[0]}`);

mkdirSync(`${HOME}/.config/Code/User`, { recursive: true });
writeFileSync(`${HOME}/.config/Code/User/settings.json`, JSON.stringify({
  'telemetry.telemetryLevel': 'off',
  'update.mode': 'none',
  'extensions.autoCheckUpdates': false,
  'workbench.startupEditor': 'none',
  // Nothing but the file: a small picture has no room for more.
  'chat.disableAIFeatures': true,
  'workbench.secondarySideBar.defaultVisibility': 'hidden',
  'workbench.activityBar.location': 'hidden',
  'workbench.layoutControl.enabled': false,
  'window.commandCenter': false,
  'window.titleBarStyle': 'native', // the title stands in the frame that windows-frame.py makes
  'window.menuBarVisibility': 'hidden',
  'breadcrumbs.enabled': false,
  'editor.minimap.enabled': false,
  'editor.hover.above': false,
  'editor.scrollBeyondLastLine': false,
  'editor.fontFamily': 'DejaVu Sans Mono',
  'editor.fontSize': 15,
}));
const env = { ...process.env, LD_LIBRARY_PATH: LIBS };
execFileSync(`${VSCODE}/code`, [`${VSCODE}/resources/app/out/cli.js`, '--install-extension', '/claimtag.vsix'], { env: { ...env, ELECTRON_RUN_AS_NODE: '1' }, stdio: 'ignore' });
spawn(`${VSCODE}/code`, [
  '--no-sandbox', '--disable-gpu', '--password-store=basic', '--disable-workspace-trust', '--skip-release-notes',
  '--force-device-scale-factor=2', '--remote-debugging-port=9222', `${HOME}/shop`, file,
], { env, stdio: 'ignore' });

const code = await until(() => chromium.connectOverCDP('http://127.0.0.1:9222'), 'VS Code');
const page = await until(() => code.contexts()[0].pages().find((p) => p.url().includes('workbench')), 'its window');
const cdp = await code.contexts()[0].newCDPSession(page);
await cdp.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: scale, mobile: false });
await until(() => page.evaluate(() => document.querySelector('.squiggly-error') && document.querySelector('.squiggly-warning') && /claimtag: 2/.test(document.querySelector('.statusbar')?.textContent)), 'the marks and the entry in the status bar');

// The pointer goes to the original and stays there.
const at = await page.evaluate((text) => {
  for (const line of document.querySelectorAll('.view-line')) {
    const words = document.createTreeWalker(line, NodeFilter.SHOW_TEXT);
    for (let node = words.nextNode(); node; node = words.nextNode()) {
      if (!node.data.includes(text)) continue;
      const { x, y, width, height } = node.parentElement.getBoundingClientRect();
      return [x + width * 0.35, y + height / 2];
    }
  }
  return null;
}, KNOWN[0]);
if (!at) throw new Error('the original is not to be seen');
await page.mouse.move(at[0] + 40, at[1] - 60);
await page.mouse.move(...at, { steps: 8 });
await until(() => page.evaluate(() => /original of PAYMENT_API_KEY/.test(document.querySelector('.monaco-hover:not(.hidden)')?.textContent)), 'the message');
await page.waitForTimeout(1500);
const { data } = await cdp.send('Page.captureScreenshot', { format: 'png' });
writeFileSync('/out/editor.png', Buffer.from(data, 'base64'));
writeFileSync('/out/editor.json', JSON.stringify({ title: await page.title() }));
process.exit(0);
