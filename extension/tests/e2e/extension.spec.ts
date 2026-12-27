import { expect, test } from '@playwright/test';
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { zip } from '../zip';
import { dropFile, dropText, extensionDir, fixtures, got, paste, pasteAll, reallyDrop, start, textOf, type World } from './harness';

const stripe = fixtures.secrets[0]!; // a fake key in a provider's format
const password = fixtures.secrets[1]!; // a fake password no format rule can know
const MASK = /ctag_[a-z0-9]{20,}/;

// Made up, and not in the vault. The halves are put together here, so that no
// scanner takes this file for a leak.
const unknown = 'ghp_' + 'FAKEunknownToTheVault4f8Kq2ZxW7pLm9a';
const NOTE = '[hidden by claimtag: GitHub token (1)]';
const pem = ['-----BEGIN ' + 'OPENSSH PRIVATE KEY-----', ...Array(6).fill('FAKEq7Zp2Kx9Vb4Nw8Rt6Ym3Lc5Hd1SgMIIEowIBAAKCAQEAx8Vb4Nw8Rt6Y'), '-----END ' + 'OPENSSH PRIVATE KEY-----', ''].join('\n');

const notice = (w: World) => w.page.locator('[data-claimtag-notice]');
const answer = (w: World, name: string) => notice(w).getByRole('button', { name }).click();

test.describe('with the vault', () => {
  let w: World;
  test.beforeAll(async () => {
    w = await start({ vault: true });
  });
  test.afterAll(async () => {
    await w?.close();
  });
  test.beforeEach(async () => {
    await w.page.goto(w.url);
  });

  test('a pasted secret arrives as its mask', async () => {
    await paste(w.page, '#box', `key: ${stripe.value} and ${password.value}`);
    await expect(w.page.locator('#box')).toHaveValue(/key: ctag_/);
    const value = await w.page.inputValue('#box');
    expect(value).not.toContain(stripe.value);
    expect(value).not.toContain(password.value);
    expect(value.match(new RegExp(MASK, 'g'))).toHaveLength(2);
    // The page's own listeners were given a paste, and the original was in none.
    const { pasted, early } = await got(w.page);
    expect(pasted).toEqual([value]);
    expect(early).toEqual([value]);
    await expect(notice(w)).toContainText(stripe.name);
  });

  test('pasted text without a secret arrives unchanged', async () => {
    await paste(w.page, '#box', 'an ordinary sentence, nothing to hide');
    await expect(w.page.locator('#box')).toHaveValue('an ordinary sentence, nothing to hide');
    await expect(notice(w)).toHaveCount(0);
  });

  test('a secret pasted into a rich editor arrives as its mask', async () => {
    await paste(w.page, '#rich', `token ${stripe.value}`);
    await expect(w.page.locator('#rich')).toContainText(MASK);
    expect(await w.page.locator('#rich').innerText()).not.toContain(stripe.value);
  });

  test('formatted clipboard content that hides a secret is not inserted', async () => {
    await w.page.focus('#rich');
    await w.page.evaluate((secret) => {
      const dt = new DataTransfer();
      dt.setData('text/plain', 'a harmless looking note');
      dt.setData('text/html', `<b>a harmless looking note</b><span title="${secret}"></span>`);
      document.querySelector('#rich')!.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }));
    }, stripe.value);
    await expect(w.page.locator('#rich')).toContainText('a harmless looking note');
    expect(await w.page.locator('#rich').innerHTML()).not.toContain(stripe.value);
  });

  test('formatted clipboard content without a secret keeps its formatting', async () => {
    await w.page.focus('#rich');
    await w.page.evaluate(() => {
      const dt = new DataTransfer();
      dt.setData('text/plain', 'bold words here');
      dt.setData('text/html', '<b>bold words here</b>');
      document.querySelector('#rich')!.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }));
    });
    await expect(w.page.locator('#rich b')).toHaveText('bold words here');
  });

  test('a typed secret is replaced when typing stops', async () => {
    await w.page.focus('#rich');
    await w.page.keyboard.type(`my password is ${password.value}`);
    await expect(w.page.locator('#rich')).toContainText(MASK);
    const text = await w.page.locator('#rich').innerText();
    expect(text).not.toContain(password.value);
    expect(text.startsWith('my password is ctag_')).toBe(true);
  });

  test('Enter is held until the message has been checked', async () => {
    await w.page.focus('#box');
    await w.page.keyboard.type(`deploy with ${stripe.value}`);
    await w.page.keyboard.press('Enter'); // at once, before the pause that starts a check
    await expect(w.page.locator('#box')).toHaveValue(/deploy with ctag_/);
    expect((await got(w.page)).sent).toEqual([]); // the original was not sent
    await w.page.keyboard.press('Enter');
    const sent = (await got(w.page)).sent;
    expect(sent).toHaveLength(1);
    expect(sent[0]).toMatch(/^deploy with ctag_/);
    expect(sent[0]).not.toContain(stripe.value);
  });

  test('Enter goes through when the message holds no secret', async () => {
    await w.page.focus('#box');
    await w.page.keyboard.type('hello there, friend');
    await w.page.keyboard.press('Enter');
    await expect.poll(async () => (await got(w.page)).sent).toEqual(['hello there, friend']);
  });

  test('a dropped text file is handed over as a masked copy', async () => {
    await dropFile(w.page, '#zone', '.env', `STRIPE=${stripe.value}\nDEBUG=1\n`);
    await expect.poll(async () => (await got(w.page)).files.length).toBe(1);
    const file = (await got(w.page)).files[0]!;
    expect(file.name).toBe('.env');
    expect(file.text).toMatch(/^STRIPE=ctag_[a-z0-9]+\nDEBUG=1\n$/);
  });

  test('a file chosen with the file button is attached as a masked copy', async () => {
    await w.page.setInputFiles('#file', { name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from(`pw ${password.value}`) });
    await expect.poll(async () => (await got(w.page)).files.length).toBe(1);
    const files = (await got(w.page)).files;
    expect(files[0]!.text).toMatch(/^pw ctag_/);
    expect(JSON.stringify(files)).not.toContain(password.value);
  });

  test('the popup shows the vault and the last masks, and stores no original', async () => {
    await paste(w.page, '#box', `x ${stripe.value}`);
    await expect(w.page.locator('#box')).toHaveValue(/x ctag_/);
    const popup = await w.popup();
    await expect(popup.locator('#vault')).toContainText('Vault unlocked');
    await expect(popup.locator('#vault')).toContainText(`${fixtures.secrets.length} in the vault`);
    await expect(popup.locator('#recent')).toContainText(stripe.name);
    const stored = await popup.evaluate(async () => JSON.stringify([await chrome.storage.local.get(), await chrome.storage.session.get()]));
    for (const s of fixtures.secrets) expect(stored).not.toContain(s.value);
    expect(stored).toMatch(MASK);
    await popup.close();
  });

  test('a site on the allow list is left alone, and protected again once it is taken off', async () => {
    const popup = await w.popup();
    await popup.evaluate(() => chrome.runtime.sendMessage({ kind: 'set-allowed', site: '127.0.0.1', allowed: true }));
    await paste(w.page, '#box', `allowed ${stripe.value}`);
    await expect(w.page.locator('#box')).toHaveValue(`allowed ${stripe.value}`);
    await popup.evaluate(() => chrome.runtime.sendMessage({ kind: 'set-allowed', site: '127.0.0.1', allowed: false }));
    await popup.close();
    await w.page.fill('#box', '');
    await paste(w.page, '#box', `again ${stripe.value}`);
    await expect(w.page.locator('#box')).toHaveValue(/again ctag_/);
  });
});

// Every kind of editable field, for each way text gets into it.
const FIELDS = [
  ['a textarea', '#box'],
  ['a one-line input', '#line'],
  ['a contenteditable element', '#rich'],
] as const;

test.describe('with the vault, in every kind of field', () => {
  let w: World;
  test.beforeAll(async () => {
    w = await start({ vault: true });
  });
  test.afterAll(async () => {
    await w?.close();
  });
  test.beforeEach(async () => {
    await w.page.goto(w.url);
  });

  for (const [name, sel] of FIELDS) {
    test(`paste into ${name}`, async () => {
      await paste(w.page, sel, `p ${stripe.value} end`);
      await expect.poll(() => textOf(w.page, sel)).toMatch(/^p ctag_[a-z2-7]{26} end$/);
    });

    test(`typing into ${name}`, async () => {
      await w.page.focus(sel);
      await w.page.keyboard.type(`t ${password.value} end`);
      await expect.poll(() => textOf(w.page, sel)).toMatch(/^t ctag_[a-z2-7]{26} end$/);
    });

    test(`text dropped into ${name}`, async () => {
      await dropText(w.page, sel, `d ${stripe.value} end`);
      await expect.poll(() => textOf(w.page, sel)).toMatch(/^d ctag_[a-z2-7]{26} end$/);
    });
  }

  test('Enter in a one-line input sends the form only after the check', async () => {
    await w.page.focus('#line');
    await w.page.keyboard.type(`find ${stripe.value}`);
    await w.page.keyboard.press('Enter');
    await expect(w.page.locator('#line')).toHaveValue(/^find ctag_/);
    expect((await got(w.page)).sent).toEqual([]);
    await w.page.fill('#line', '');
    await w.page.keyboard.type('plain search words');
    await w.page.keyboard.press('Enter');
    await expect.poll(async () => (await got(w.page)).sent).toEqual(['plain search words']);
  });
});

test.describe('a secret that the vault does not know', () => {
  let w: World;
  test.beforeAll(async () => {
    w = await start({ vault: true });
  });
  test.afterAll(async () => {
    await w?.close();
  });
  test.beforeEach(async () => {
    await w.page.goto(w.url);
  });

  test('is held back, and goes in masked when the user says so', async () => {
    await paste(w.page, '#box', `token ${unknown}`);
    await expect(notice(w)).toContainText('GitHub token');
    await expect(w.page.locator('#box')).toHaveValue('');
    await answer(w, 'Insert masked');
    await expect(w.page.locator('#box')).toHaveValue(`token ${NOTE}`);
    expect(JSON.stringify(await got(w.page))).not.toContain(unknown);
  });

  test('beside one that it knows: that one is masked in any case', async () => {
    await paste(w.page, '#box', `a ${stripe.value} b ${unknown} c`);
    await expect(notice(w)).toContainText(stripe.name);
    await answer(w, 'Insert as it is');
    await expect(w.page.locator('#box')).toHaveValue(new RegExp(`^a ctag_[a-z2-7]{26} b ${unknown} c$`));
    expect(JSON.stringify(await got(w.page))).not.toContain(stripe.value);
  });

  test('is not put in at all when the user says "Cancel"', async () => {
    await paste(w.page, '#box', `token ${unknown}`);
    await answer(w, 'Cancel');
    await expect(notice(w)).toHaveCount(0);
    await expect(w.page.locator('#box')).toHaveValue('');
  });

  test('a password is found by the name it stands under', async () => {
    await paste(w.page, '#box', 'DB_HOST=db\nDB_PASSWORD=Xk29dLmQ81zPqR7v\n');
    await expect(notice(w)).toContainText('a value under a name that says');
    await answer(w, 'Insert masked');
    await expect(w.page.locator('#box')).toHaveValue('DB_HOST=db\nDB_PASSWORD=[hidden by claimtag: a value (1)]\n');
  });

  test('a key with nothing beside it', async () => {
    const key = 'Zq7Lk2' + 'FAKE' + 'Xw9Rt4Vn8Pc3Bh6Md';
    for (const [text, after] of [[key, ''], [`log in with ${key} please`, ' please']]) {
      await w.page.goto(w.url);
      await paste(w.page, '#box', text!);
      await expect(notice(w)).toContainText('a value that looks made by a program');
      await answer(w, 'Insert masked');
      await expect(w.page.locator('#box')).toHaveValue(new RegExp(`\\[hidden by claimtag: a value \\(1\\)\\]${after}$`));
      expect(JSON.stringify(await got(w.page))).not.toContain(key);
    }
    await w.page.goto(w.url);
    await paste(w.page, '#box', '3dc9f34a7be1c09d5f2e88a4b6f1d2c3e4f5a6b7');
    await expect(w.page.locator('#box')).toHaveValue('3dc9f34a7be1c09d5f2e88a4b6f1d2c3e4f5a6b7');
  });

  test('all of a private key goes, not only its first line', async () => {
    await paste(w.page, '#box', `my key:\n${pem}thanks`);
    await answer(w, 'Insert masked');
    await expect(w.page.locator('#box')).toHaveValue('my key:\n[hidden by claimtag: private key block (1)]\nthanks');
  });

  test('the page is asked once about a value that is to stay', async () => {
    await w.page.focus('#box');
    await w.page.keyboard.type(`use ${unknown}`);
    await expect(notice(w)).toContainText('GitHub token');
    await w.page.keyboard.press('Enter'); // the question is still open
    expect((await got(w.page)).sent).toEqual([]);
    await answer(w, 'Leave it');
    await w.page.keyboard.type(' please');
    await w.page.waitForTimeout(700);
    await expect(notice(w)).toHaveCount(0);
    await w.page.keyboard.press('Enter');
    await expect.poll(async () => (await got(w.page)).sent).toEqual([`use ${unknown} please`]);
  });

  test('a question goes away with the text it is about', async () => {
    await w.page.focus('#box');
    await w.page.keyboard.type(`use ${unknown}`);
    await expect(notice(w)).toContainText('GitHub token');
    await w.page.keyboard.press('ControlOrMeta+a');
    await w.page.keyboard.type('something else');
    await expect(notice(w)).toHaveCount(0);
  });

  test('in a file with no ending in its name', async () => {
    await pasteAll(w.page, '#box', {}, [{ name: 'id_ed25519', text: pem }]);
    await expect(notice(w)).toContainText('private key block');
    expect((await got(w.page)).files).toEqual([]);
    await answer(w, 'Use a masked copy');
    await expect.poll(async () => (await got(w.page)).files.length).toBe(1);
    const [file] = (await got(w.page)).files;
    expect(file).toEqual({ name: 'id_ed25519', text: `[hidden by claimtag: private key block (1)]${'\n'.repeat(8)}` });
  });
});

test.describe('ways into a page', () => {
  let w: World;
  let files: string;
  test.beforeAll(async () => {
    w = await start({ vault: true });
    files = mkdtempSync(join(tmpdir(), 'claimtag-files-'));
  });
  test.afterAll(async () => {
    await w?.close();
    rmSync(files, { recursive: true, force: true });
  });
  test.beforeEach(async () => {
    await w.page.goto(w.url);
  });

  test('a paste with a picture beside the text, as from a spreadsheet', async () => {
    await pasteAll(w.page, '#box', { 'text/plain': `name\t${password.value}`, 'text/html': `<td>${password.value}</td>` }, [{ name: 'image.png', type: 'image/png', text: 'x' }]);
    await expect(w.page.locator('#box')).toHaveValue(/^name\tctag_/);
    expect(JSON.stringify(await got(w.page))).not.toContain(password.value);
  });

  test('a file that is pasted', async () => {
    await pasteAll(w.page, '#box', {}, [{ name: '.env', text: `STRIPE=${stripe.value}\n` }]);
    await expect.poll(async () => (await got(w.page)).files.length).toBe(1);
    expect((await got(w.page)).files[0]!.text).toMatch(/^STRIPE=ctag_[a-z2-7]{26}\n$/);
  });

  test('a paste outside every field, for a page that listens for one', async () => {
    await w.page.evaluate((secret) => {
      const dt = new DataTransfer();
      dt.setData('text/plain', `x ${secret}`);
      document.body.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }));
    }, stripe.value);
    await expect.poll(async () => (await got(w.page)).early.length).toBe(1);
    expect((await got(w.page)).early[0]).toMatch(/^x ctag_/);
  });

  test('an editor that does its own thing with a paste', async () => {
    await paste(w.page, '#own', `see ${stripe.value}`);
    await expect.poll(() => textOf(w.page, '#own')).toMatch(/^> see ctag_[a-z2-7]{26}$/);
  });

  test('an editor that keeps its own model of the text', async () => {
    await w.page.focus('#model');
    await w.page.keyboard.type(`first ${stripe.value} then ${password.value} last`);
    await expect.poll(() => w.page.evaluate(() => (window as unknown as { modelText(): string }).modelText())).toMatch(/^first ctag_[a-z2-7]{26} then ctag_[a-z2-7]{26} last$/);
    await w.page.keyboard.type('!'); // the cursor is where it was
    await expect.poll(() => textOf(w.page, '#model')).toMatch(/ last!$/);
  });

  test('a secret in two kinds of type', async () => {
    const half = password.value.length / 2;
    await w.page.evaluate(([a, b]) => {
      document.querySelector('#parts')!.innerHTML = `<p>one</p><p>it is <b>${a}</b><i>${b}</i> there</p><p>three</p>`;
    }, [password.value.slice(0, half), password.value.slice(half)]);
    await w.page.focus('#parts');
    await w.page.keyboard.press('ControlOrMeta+End');
    await w.page.keyboard.type('.');
    await expect.poll(() => textOf(w.page, '#parts')).toMatch(/^one\n+it is\sctag_[a-z2-7]{26}\sthere\n+three\.$/);
  });

  test('a field inside a part that hides its inside', async () => {
    const field = w.page.locator('#within');
    await field.focus();
    await w.page.keyboard.type(`t ${stripe.value}`);
    await expect(field).toHaveValue(/^t ctag_/);
    await field.fill('');
    await pasteAll(w.page, '#within', { 'text/plain': `p ${stripe.value}` });
    await expect(field).toHaveValue(/^p ctag_/);
  });

  test('an editor in a frame without an address', async () => {
    const body = w.page.frameLocator('#frame').locator('body');
    await body.click();
    await w.page.keyboard.type(`t ${stripe.value}`);
    await expect(body).toHaveText(/^t ctag_/);
  });

  test('a file button that is not in the page', async () => {
    const chooser = w.page.waitForEvent('filechooser');
    await w.page.click('#pick');
    await (await chooser).setFiles({ name: 'notes.txt', mimeType: 'text/plain', buffer: Buffer.from(`pw ${password.value}`) });
    await expect.poll(async () => (await got(w.page)).files.length).toBe(1);
    expect((await got(w.page)).files[0]!.text).toMatch(/^pw ctag_/);
  });

  test('the file button tells the page once, and an empty button until then', async () => {
    await w.page.setInputFiles('#file', [
      { name: 'a.txt', mimeType: 'text/plain', buffer: Buffer.from(`pw ${password.value}`) },
      { name: 'b.png', mimeType: 'image/png', buffer: Buffer.from('no text') },
    ]);
    await expect.poll(async () => (await got(w.page)).files.length).toBe(2);
    const { files: list, seen } = await got(w.page);
    expect(seen).toEqual(['input', 'change']);
    expect(list.map((f) => f.name).sort()).toEqual(['a.txt', 'b.png']);
    expect(JSON.stringify(list)).not.toContain(password.value);
  });

  test('a file in UTF-16, as Windows writes one', async () => {
    const path = join(files, 'export.txt');
    writeFileSync(path, Buffer.from(`\ufeffpw ${password.value}`, 'utf16le'));
    await w.page.setInputFiles('#file', path);
    await expect.poll(async () => (await got(w.page)).files.length).toBe(1);
    expect((await got(w.page)).files[0]!.text).toMatch(/^pw ctag_/);
  });

  test('a file of 3 MB is masked; one of 9 MB is held back', async () => {
    const line = 'a line of a log, with nothing in it\n';
    const big = join(files, 'big.log');
    writeFileSync(big, line.repeat((3 << 20) / line.length) + stripe.value);
    await w.page.setInputFiles('#file', big);
    await expect.poll(async () => (await got(w.page)).files.length, { timeout: 15_000 }).toBe(1);
    expect((await got(w.page)).files[0]!.text.slice(-60)).toMatch(/ctag_[a-z2-7]{26}$/);
    const huge = join(files, 'huge.log');
    writeFileSync(huge, line.repeat((9 << 20) / line.length));
    await w.page.setInputFiles('#file', huge);
    await expect(notice(w)).toContainText('huge.log is over 8 MB');
    expect((await got(w.page)).files).toHaveLength(1);
    await answer(w, 'Use the file as it is');
    await expect.poll(async () => (await got(w.page)).files.length).toBe(2);
  });

  test('an archive, a document and a database are looked into', async () => {
    const env = `NAME=shop\nSTRIPE=${stripe.value}\nDB_PASSWORD=Xk29dLmQ81zPqR7v\n`;
    const files = {
      'backup.zip': zip({ 'readme.txt': 'nothing in it', 'app/.env': env }),
      'plan.docx': zip({ 'word/document.xml': `<w:document><w:p><w:r><w:t>it is ${unknown.slice(0, 9)}</w:t></w:r><w:r><w:t>${unknown.slice(9)}</w:t></w:r></w:p></w:document>` }),
      'app.db': Buffer.from(`SQLite format 3\0\0\0alice${unknown}\0\0`),
    };
    const says = {
      'backup.zip': `backup.zip holds in app/.env: ${stripe.name}, a value under a name that says secret`,
      'plan.docx': 'plan.docx holds in word/document.txt: GitHub token',
      'app.db': 'app.db holds GitHub token',
    };
    for (const [name, buffer] of Object.entries(files)) {
      await w.page.setInputFiles('#file', { name, mimeType: '', buffer });
      await expect(notice(w)).toContainText(says[name as keyof typeof says]);
      await expect(notice(w)).toContainText('Nothing can be masked inside such a file.');
      expect((await got(w.page)).files).toEqual([]);
      await notice(w).getByRole('button', { name: 'Cancel' }).click();
    }
    expect((await got(w.page)).files).toEqual([]);
    await w.page.setInputFiles('#file', { name: 'app.db', mimeType: '', buffer: files['app.db'] });
    await notice(w).getByRole('button', { name: 'Use the file as it is' }).click();
    await expect.poll(async () => (await got(w.page)).files.map((f) => f.name)).toEqual(['app.db']);
  });

  test('a document with nothing in it goes through, and a PDF with a word about it', async () => {
    const clean = zip({ 'word/document.xml': '<w:document><w:p><w:r><w:t>Minutes of the meeting</w:t></w:r></w:p></w:document>' });
    await w.page.setInputFiles('#file', { name: 'minutes.docx', mimeType: '', buffer: clean });
    await expect.poll(async () => (await got(w.page)).files.map((f) => f.name)).toEqual(['minutes.docx']);
    await expect(notice(w)).toHaveCount(0);
    await w.page.setInputFiles('#file', { name: 'letter.pdf', mimeType: 'application/pdf', buffer: Buffer.from('%PDF-1.7\n\0\0') });
    await expect.poll(async () => (await got(w.page)).files.map((f) => f.name)).toEqual(['minutes.docx', 'letter.pdf']);
    await expect(notice(w)).toContainText('could not look through: letter.pdf: a PDF.');
  });

  test('a file and a folder that are really dropped', async () => {
    const dir = join(files, 'project');
    mkdirSync(dir, { recursive: true });
    writeFileSync(join(dir, '.env'), `STRIPE=${stripe.value}\n`);
    const box = (await w.page.locator('#zone').boundingBox())!;
    const cdp = await w.context.newCDPSession(w.page);
    const drop = async (path: string) => {
      const at = { x: box.x + 20, y: box.y + 20, data: { items: [], files: [path], dragOperationsMask: 1 } };
      for (const type of ['dragEnter', 'dragOver', 'drop'] as const) await cdp.send('Input.dispatchDragEvent', { type, ...at });
    };
    await drop(join(dir, '.env'));
    await expect.poll(async () => (await got(w.page)).files.length).toBe(1);
    expect((await got(w.page)).files[0]!.text).toMatch(/^STRIPE=ctag_/);
    await drop(dir);
    await expect(notice(w)).toContainText('held back a folder');
    expect((await got(w.page)).files).toHaveLength(1);
  });

  test('files that are dropped on the file button', async () => {
    const [one, two] = ['one.env', 'two.env'].map((name) => join(files, name));
    writeFileSync(one!, `STRIPE=${stripe.value}\n`);
    writeFileSync(two!, 'DEBUG=1\n');
    await reallyDrop(w.page, '#file', { files: [one!, two!] });
    await expect.poll(async () => (await got(w.page)).files.length).toBe(2);
    const { files: list, seen } = await got(w.page);
    expect(seen).toEqual(['input', 'change']);
    expect(list.find((f) => f.name === 'one.env')!.text).toMatch(/^STRIPE=ctag_[a-z2-7]{26}\n$/);
    expect(list.find((f) => f.name === 'two.env')!.text).toBe('DEBUG=1\n');
  });

  // The browser puts in what a person pastes, and nothing for a paste that a
  // script makes. So for a paste, it counts here that it was left alone.
  for (const [name, sel, text] of [
    ['a password', '#pass', password.value],
    ['a number', '#amount', '1234567890123'],
  ] as const) {
    test(`a field for ${name} gets what is pasted, dropped and typed there`, async () => {
      const left = await w.page.locator(sel).evaluate((el, t) => {
        const dt = new DataTransfer();
        dt.setData('text/plain', t);
        return el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }));
      }, text);
      expect(left).toBe(true);
      await reallyDrop(w.page, sel, { text });
      await expect(w.page.locator(sel)).toHaveValue(text);
      await w.page.fill(sel, '');
      await w.page.locator(sel).pressSequentially(text);
      await w.page.waitForTimeout(700); // longer than the pause that starts a check
      await expect(w.page.locator(sel)).toHaveValue(text);
      await expect(notice(w)).toHaveCount(0);
    });
  }

  for (const [name, sel] of [
    ['the button', '#send'],
    ['a part of the page that sends when it is clicked', '#sendtoo'],
  ] as const) {
    test(`a click on ${name}, before the text was checked`, async () => {
      await w.page.focus('#box');
      await w.page.keyboard.type(`deploy ${stripe.value}`);
      await w.page.click(sel);
      await expect(w.page.locator('#box')).toHaveValue(/^deploy ctag_/);
      expect((await got(w.page)).sent).toEqual([]);
      await w.page.click(sel);
      await expect.poll(async () => (await got(w.page)).sent.length).toBe(1);
      expect((await got(w.page)).sent[0]).toMatch(/^deploy ctag_/);
    });
  }

  test('a click goes through when there is nothing to hide', async () => {
    await w.page.focus('#box');
    await w.page.keyboard.type('hello there, friend');
    await w.page.click('#send');
    await expect.poll(async () => (await got(w.page)).sent).toEqual(['hello there, friend']);
    await w.page.focus('#line');
    await w.page.keyboard.type('plain search words');
    await w.page.click('#go');
    await expect.poll(async () => (await got(w.page)).sent).toEqual(['hello there, friend', 'plain search words']);
  });

  test('Enter that only begins a new line still does, when it was held', async () => {
    await w.page.focus('#lines');
    await w.page.keyboard.type('the first line');
    await w.page.keyboard.press('Enter');
    await expect(w.page.locator('#lines')).toHaveValue('the first line\n');
    await w.page.focus('#parts');
    await w.page.keyboard.press('ControlOrMeta+End');
    await w.page.keyboard.type(' and more');
    await w.page.keyboard.press('Enter');
    await expect(w.page.locator('#parts p')).toHaveCount(3);
  });

  test('typed in the middle of a text: the cursor stays there', async () => {
    await w.page.fill('#box', 'before  after');
    await w.page.locator('#box').evaluate((el) => (el as HTMLTextAreaElement).setSelectionRange(7, 7));
    await w.page.keyboard.type(password.value);
    await expect(w.page.locator('#box')).toHaveValue(/^before ctag_[a-z2-7]{26} after$/);
    await w.page.keyboard.type('X');
    await expect(w.page.locator('#box')).toHaveValue(/^before ctag_[a-z2-7]{26}X after$/);
  });
});

test.describe('a vault that cannot answer', () => {
  test('locked: the user is told once, and the search goes on', async () => {
    const w = await start({ vault: true });
    try {
      w.lock();
      await paste(w.page, '#box', 'nothing to see in this');
      await expect(notice(w)).toContainText('The vault is locked');
      await expect(w.page.locator('#box')).toHaveValue('nothing to see in this');
      await w.page.goto(w.url);
      await paste(w.page, '#box', `token ${unknown}`);
      await expect(notice(w)).toContainText('GitHub token');
      await expect(notice(w)).not.toContainText('locked');
      await answer(w, 'Cancel');
      w.unlock();
      await paste(w.page, '#box', `x ${password.value}`);
      await expect(w.page.locator('#box')).toHaveValue(/^x ctag_/);
      w.lock();
      await paste(w.page, '#line', 'nothing to see in this');
      await expect(notice(w)).toContainText('The vault is locked');
    } finally {
      await w.close();
    }
  });

  for (const bridge of ['silent', 'broken'] as const) {
    test(`a bridge that is ${bridge}: nothing goes in unseen`, async () => {
      const w = await start({ vault: false, bridge });
      try {
        await paste(w.page, '#box', `x ${password.value}`);
        await expect(notice(w)).toContainText('The vault did not answer', { timeout: 12_000 });
        await expect(w.page.locator('#box')).toHaveValue('');
        await answer(w, 'Insert as it is');
        await expect(w.page.locator('#box')).toHaveValue(`x ${password.value}`);
      } finally {
        await w.close();
      }
    });
  }
});

test.describe('without the vault, in every kind of field', () => {
  let w: World;
  test.beforeAll(async () => {
    w = await start({ vault: false });
  });
  test.afterAll(async () => {
    await w?.close();
  });
  test.beforeEach(async () => {
    await w.page.goto(w.url);
  });

  for (const [name, sel] of FIELDS) {
    test(`paste into ${name}: held back, then inserted masked`, async () => {
      await paste(w.page, sel, `p ${stripe.value} end`);
      await expect(notice(w)).toContainText('Stripe secret key');
      expect((await textOf(w.page, sel)).trim()).toBe('');
      await answer(w, 'Insert masked');
      await expect.poll(() => textOf(w.page, sel)).toBe('p [hidden by claimtag: Stripe secret key (1)] end');
    });

    test(`typing into ${name}: a notice offers to mask`, async () => {
      await w.page.focus(sel);
      await w.page.keyboard.type(`t ${stripe.value} end`);
      await expect(notice(w)).toContainText('Stripe secret key');
      await answer(w, 'Mask it');
      await expect.poll(() => textOf(w.page, sel)).toBe('t [hidden by claimtag: Stripe secret key (1)] end');
    });

    test(`text dropped into ${name}: held back, then inserted masked`, async () => {
      await dropText(w.page, sel, `d ${stripe.value} end`);
      await expect(notice(w)).toContainText('Stripe secret key');
      await answer(w, 'Insert masked');
      await expect.poll(() => textOf(w.page, sel)).toBe('d [hidden by claimtag: Stripe secret key (1)] end');
    });
  }
});

test.describe('without the vault (rules mode)', () => {
  let w: World;
  test.beforeAll(async () => {
    w = await start({ vault: false });
  });
  test.afterAll(async () => {
    await w?.close();
  });
  test.beforeEach(async () => {
    await w.page.goto(w.url);
  });

  test('a key in a known format is held back and a masked version is offered', async () => {
    await paste(w.page, '#box', `key ${stripe.value}`);
    await expect(notice(w)).toContainText('Stripe secret key');
    await expect(w.page.locator('#box')).toHaveValue(''); // nothing went in yet
    await answer(w, 'Insert masked');
    await expect(w.page.locator('#box')).toHaveValue('key [hidden by claimtag: Stripe secret key (1)]');
  });

  test('the user can still insert the text as it is', async () => {
    await paste(w.page, '#box', `key ${stripe.value}`);
    await answer(w, 'Insert as it is');
    await expect(w.page.locator('#box')).toHaveValue(`key ${stripe.value}`);
  });

  test('a password with no known format is not recognised', async () => {
    await paste(w.page, '#box', `pw ${password.value}`);
    await expect(w.page.locator('#box')).toHaveValue(`pw ${password.value}`);
  });

  test('a card number is asked about once the user has turned that on', async () => {
    const text = 'my card is 4532 0198 7654 3215'; // made up; its check digit is right
    await paste(w.page, '#box', text);
    await expect(w.page.locator('#box')).toHaveValue(text);
    const popup = await w.popup();
    await expect(popup.locator('#personal')).not.toBeChecked();
    await popup.locator('#personal').check();
    await expect.poll(() => popup.evaluate(async () => (await chrome.storage.local.get('personal')).personal)).toBe(true);
    await w.page.goto(w.url);
    await paste(w.page, '#box', text);
    await expect(notice(w)).toContainText('a payment card number');
    await answer(w, 'Insert masked');
    await expect(w.page.locator('#box')).toHaveValue('my card is [hidden by claimtag: a payment card number (1)]');
    await popup.locator('#personal').uncheck();
    await expect.poll(() => popup.evaluate(async () => (await chrome.storage.local.get('personal')).personal)).toBe(false);
    await popup.close();
  });

  test('the popup says that there is no vault, and that the search runs', async () => {
    const popup = await w.popup();
    await expect(popup.locator('#vault')).toContainText('No link to a vault');
    await expect(popup.locator('#search')).toContainText('What looks like a secret is found');
    // The heading is a picture. It is there, and a screen reader still finds the name.
    await expect(popup.getByRole('heading', { level: 1, name: 'claimtag' })).toBeVisible();
    expect(await popup.locator('h1 img').evaluate((img: HTMLImageElement) => img.naturalWidth)).toBeGreaterThan(0);
    await popup.close();
  });
});

test('the packaged manifest asks for no more than it says', () => {
  const m = JSON.parse(readFileSync(join(extensionDir.replace(/-test$/, ''), 'manifest.json'), 'utf8'));
  expect(m.manifest_version).toBe(3);
  expect([...m.permissions].sort()).toEqual(['activeTab', 'nativeMessaging', 'scripting', 'storage']);
  expect(m.host_permissions.every((h: string) => /^https:\/\/[a-z0-9.-]+\/\*$/.test(h))).toBe(true);
  expect(m.optional_host_permissions).toEqual(['https://*/*', 'http://*/*']);
  expect(m.content_security_policy.extension_pages).toBe("script-src 'self' 'wasm-unsafe-eval'; object-src 'none'; connect-src 'none'");
  expect(JSON.stringify(m)).not.toContain('127.0.0.1');
});
