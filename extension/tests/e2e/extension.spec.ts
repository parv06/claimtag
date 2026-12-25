import { expect, test } from '@playwright/test';
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { dropFile, dropText, extensionDir, fixtures, got, paste, start, textOf, type World } from './harness';

const stripe = fixtures.secrets[0]!; // a fake key in a provider's format
const password = fixtures.secrets[1]!; // a fake password no format rule can know
const MASK = /ctag_[a-z0-9]{20,}/;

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
    expect((await got(w.page)).pasteSeen).toBe(0); // the page's own paste handler never saw the original
    await expect(w.page.locator('[data-claimtag-notice]')).toContainText(stripe.name);
  });

  test('pasted text without a secret arrives unchanged', async () => {
    await paste(w.page, '#box', 'an ordinary sentence, nothing to hide');
    await expect(w.page.locator('#box')).toHaveValue('an ordinary sentence, nothing to hide');
    await expect(w.page.locator('[data-claimtag-notice]')).toHaveCount(0);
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
      const notice = w.page.locator('[data-claimtag-notice]');
      await expect(notice).toContainText('Stripe secret key');
      expect((await textOf(w.page, sel)).trim()).toBe('');
      await notice.getByRole('button', { name: 'Insert masked' }).click();
      await expect.poll(() => textOf(w.page, sel)).toBe('p [Stripe secret key removed by claimtag] end');
    });

    test(`typing into ${name}: a notice offers to mask`, async () => {
      await w.page.focus(sel);
      await w.page.keyboard.type(`t ${stripe.value} end`);
      const notice = w.page.locator('[data-claimtag-notice]');
      await expect(notice).toContainText('Stripe secret key');
      await notice.getByRole('button', { name: 'Mask it' }).click();
      await expect.poll(() => textOf(w.page, sel)).toBe('t [Stripe secret key removed by claimtag] end');
    });

    test(`text dropped into ${name}: held back, then inserted masked`, async () => {
      await dropText(w.page, sel, `d ${stripe.value} end`);
      const notice = w.page.locator('[data-claimtag-notice]');
      await expect(notice).toContainText('Stripe secret key');
      await notice.getByRole('button', { name: 'Insert masked' }).click();
      await expect.poll(() => textOf(w.page, sel)).toBe('d [Stripe secret key removed by claimtag] end');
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
    const notice = w.page.locator('[data-claimtag-notice]');
    await expect(notice).toContainText('Stripe secret key');
    await expect(w.page.locator('#box')).toHaveValue(''); // nothing went in yet
    await notice.getByRole('button', { name: 'Insert masked' }).click();
    await expect(w.page.locator('#box')).toHaveValue('key [Stripe secret key removed by claimtag]');
  });

  test('the user can still insert the text as it is', async () => {
    await paste(w.page, '#box', `key ${stripe.value}`);
    await w.page.locator('[data-claimtag-notice]').getByRole('button', { name: 'Insert as it is' }).click();
    await expect(w.page.locator('#box')).toHaveValue(`key ${stripe.value}`);
  });

  test('a password with no known format is not recognised', async () => {
    await paste(w.page, '#box', `pw ${password.value}`);
    await expect(w.page.locator('#box')).toHaveValue(`pw ${password.value}`);
  });

  test('the popup says that only key formats are checked', async () => {
    const popup = await w.popup();
    await expect(popup.locator('#vault')).toContainText('only key formats are checked');
    await popup.close();
  });
});

test('the packaged manifest asks for no more than it says', () => {
  const m = JSON.parse(readFileSync(join(extensionDir.replace(/-test$/, ''), 'manifest.json'), 'utf8'));
  expect(m.manifest_version).toBe(3);
  expect([...m.permissions].sort()).toEqual(['activeTab', 'nativeMessaging', 'scripting', 'storage']);
  expect(m.host_permissions.every((h: string) => /^https:\/\/[a-z0-9.-]+\/\*$/.test(h))).toBe(true);
  expect(m.optional_host_permissions).toEqual(['https://*/*', 'http://*/*']);
  expect(m.content_security_policy.extension_pages).toContain("connect-src 'none'");
  expect(JSON.stringify(m)).not.toContain('127.0.0.1');
});
