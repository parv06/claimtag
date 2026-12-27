import { expect, test } from '@playwright/test';
import { fixtures, got, paste, start, type Popup, type World } from './harness';

// The built-in list of the test build has the test page as 127.0.0.1. The same
// page as localhost stands for a site that is not on it.
const SITE = 'http://localhost/*';
const LISTED = 'http://127.0.0.1/*';
const EVERY = ['http://*/*', 'https://*/*'];
const stripe = fixtures.secrets[0]!;
const MASK = /ctag_[a-z0-9]{20,}/;

// Nobody can answer the browser's own question here. The browser does not put
// it for what the user has let in on its settings page before: the extension
// has to ask all the same, and is told yes at once.
async function known(w: World, ...hosts: string[]) {
  const settings = await w.settings();
  for (const host of hosts) await settings.let(host);
}

// What the browser has, asked of the browser itself.
async function inBrowser(w: World) {
  const p = await w.popup();
  const out = await p.evaluate(async () => ({
    granted: (await chrome.permissions.getAll()).origins!.filter((o) => /localhost|127|\/\/\*/.test(o)).sort(),
    scripts: (await chrome.scripting.getRegisteredContentScripts()).map((s) => s.matches!.sort().join(' ')),
  }));
  await p.close();
  return out;
}

// given pastes a key into the page and says what the page's own listeners got
// of it: that of the field, and the page's first one on the window.
async function given(w: World) {
  await w.page.evaluate(() => Object.assign((window as any).got, { pasted: [], early: [] }));
  await paste(w.page, '#box', `key ${stripe.value}`);
  await expect.poll(async () => (await got(w.page)).pasted.length).toBeGreaterThan(0);
  await w.page.waitForTimeout(200); // for one that comes twice
  const { pasted, early } = await got(w.page);
  expect(pasted).toHaveLength(1);
  return { field: pasted[0]!, window: early.join(' ') };
}

async function press(w: World, box: '#own' | '#every' | '#allow'): Promise<Popup> {
  const popup = await w.button();
  const before = await popup.text('#site');
  await popup.click(box);
  await expect.poll(() => popup.text('#site')).not.toBe(before);
  return popup;
}

test.describe('a site that is not on the list', () => {
  let w: World;
  let site: string;
  test.beforeAll(async () => {
    w = await start({ vault: true });
    site = w.url.replace('127.0.0.1', 'localhost');
    await known(w, SITE, ...EVERY);
  });
  test.afterAll(async () => {
    await w?.close();
  });
  test.beforeEach(async () => {
    const p = await w.popup();
    await p.evaluate(async (more) => {
      const origins = (await chrome.permissions.getAll()).origins!.filter((o) => more.includes(o));
      if (origins.length > 0) await chrome.permissions.remove({ origins });
    }, [SITE, ...EVERY]);
    await p.evaluate(() => chrome.runtime.sendMessage({ kind: 'set-allowed', site: 'localhost', allowed: false }));
    await p.close();
    await expect.poll(() => inBrowser(w)).toEqual({ granted: [LISTED], scripts: [] });
    await w.page.goto(site);
  });

  test('is protected from the click on, without loading it again', async () => {
    expect((await given(w)).field).toContain(stripe.value);
    let popup = await w.button();
    expect(await popup.text('#site')).toBe('localhost: not protected. It is not in the built-in list.');
    expect(await popup.shown('#own')).toBe(true);
    expect(await popup.ticked('#own')).toBe(false);
    const means = /^(On|Off): .*a secret from your vault becomes a mask in every text field/;
    expect((await popup.text('#own-hint')).match(means)?.[1]).toBe('Off');

    await popup.click('#own');
    await expect.poll(() => popup.text('#site')).toContain('localhost: protected from now on. Load this page again');
    expect(await popup.ticked('#own')).toBe(true);
    expect((await popup.text('#own-hint')).match(means)?.[1]).toBe('On');
    expect(popup.errors).toEqual([]);
    await popup.close();
    const late = await given(w);
    expect(late.field).toMatch(MASK);
    expect(late.window).toContain(stripe.value); // why the popup says to load it again
    expect(await inBrowser(w)).toEqual({ granted: [LISTED, SITE], scripts: [SITE, SITE] });

    // Loaded again, claimtag is there before the page's own scripts.
    await w.page.reload();
    const { field, window } = await given(w);
    expect(field).toMatch(MASK);
    expect(window).toMatch(MASK);
    expect(window).not.toContain(stripe.value);
    popup = await w.button();
    expect(await popup.text('#site')).toBe('localhost: protected.');
    await popup.close();
  });

  test('a key that was typed before the click does not go out by a button after it', async () => {
    await w.page.locator('#box').pressSequentially(stripe.value);
    await (await press(w, '#own')).close();
    await w.page.click('#send'); // held back: the user sees the mask first
    await expect(w.page.locator('#box')).toHaveValue(MASK);
    await w.page.click('#send');
    await expect.poll(async () => (await got(w.page)).sent.length).toBe(1);
    expect((await got(w.page)).sent[0]).toMatch(MASK);
  });

  test('is protected as well when the browser\'s question closes the popup', async () => {
    const popup = await w.button();
    await popup.run('chrome.runtime.sendMessage = () => new Promise(() => {})'); // the popup gets no further
    await popup.click('#own');
    await expect.poll(() => inBrowser(w)).toEqual({ granted: [LISTED, SITE], scripts: [SITE, SITE] });
    await popup.close();
    await expect.poll(async () => (await given(w)).field).toMatch(MASK);
  });

  test('is given back in the popup, and an open page gets no masks from then on', async () => {
    await (await press(w, '#own')).close();
    await w.page.reload();
    expect((await given(w)).field).toMatch(MASK);
    const popup = await press(w, '#own');
    expect(await popup.text('#site')).toContain('localhost: not protected.');
    expect(await popup.ticked('#own')).toBe(false);
    expect(popup.errors).toEqual([]);
    await popup.close();
    expect((await given(w)).field).toContain(stripe.value);
    expect(await inBrowser(w)).toEqual({ granted: [LISTED], scripts: [] });
    await w.page.reload();
    expect((await given(w)).field).toContain(stripe.value);

    // And a second yes in the same page starts it again.
    await (await press(w, '#own')).close();
    expect((await given(w)).field).toMatch(MASK);
  });

  test('is gone when the browser takes the permission away', async () => {
    await (await press(w, '#own')).close();
    await (await w.settings()).take(SITE);
    await expect.poll(() => inBrowser(w)).toEqual({ granted: [LISTED], scripts: [] });
    expect((await given(w)).field).toContain(stripe.value);
    const popup = await w.button();
    expect(await popup.text('#site')).toContain('localhost: not protected.');
    expect(await popup.ticked('#own')).toBe(false);
    await popup.close();
    await known(w, SITE); // as it was
  });

  test('a no to the browser\'s question changes nothing', async () => {
    const popup = await w.button();
    await popup.run('chrome.permissions.request = async () => false');
    await popup.click('#own');
    await expect.poll(() => popup.ticked('#own')).toBe(false);
    expect(await popup.text('#site')).toContain('localhost: not protected.');
    expect(popup.errors).toEqual([]);
    await popup.close();
    expect(await inBrowser(w)).toEqual({ granted: [LISTED], scripts: [] });
  });

  test('can be left alone like any other', async () => {
    await (await press(w, '#own')).close();
    let popup = await press(w, '#allow');
    expect(await popup.text('#site')).toBe('localhost: left alone, at your request.');
    expect(await popup.ticked('#own')).toBe(true);
    await popup.close();
    expect((await given(w)).field).toContain(stripe.value);
    popup = await press(w, '#allow');
    await popup.close();
    expect((await given(w)).field).toMatch(MASK);
  });

  test('has no switch of its own under "Protect every site", and one again after it', async () => {
    await (await press(w, '#own')).close();
    let popup = await w.button();
    await popup.click('#every');
    await expect.poll(() => popup.shown('#own')).toBe(false);
    expect(await popup.ticked('#every')).toBe(true);
    expect(popup.errors).toEqual([]);
    await popup.close();
    // The list, the site of its own and every site: one script in each page.
    expect(await inBrowser(w)).toEqual({ granted: [LISTED, ...EVERY, SITE].sort(), scripts: Array(2).fill([...EVERY, SITE].sort().join(' ')) });
    for (const address of [site, w.url]) {
      await w.page.goto(address);
      const { field, window } = await given(w);
      expect(field).toMatch(MASK);
      expect(window).toMatch(MASK);
      expect(window.match(/ctag_/g)).toHaveLength(1);
    }

    await w.page.goto(site);
    popup = await w.button();
    await popup.click('#every');
    await expect.poll(() => popup.shown('#own')).toBe(true);
    expect(await popup.ticked('#own')).toBe(true);
    expect(await popup.text('#site')).toBe('localhost: protected.');
    await popup.close();
    expect(await inBrowser(w)).toEqual({ granted: [LISTED, SITE], scripts: [SITE, SITE] });
    expect((await given(w)).field).toMatch(MASK);
    await w.page.goto(w.url);
    expect((await given(w)).window).toMatch(MASK); // the list is as it was, too
  });

  test('under "Protect every site" the popup says what an open page still needs', async () => {
    const popup = await press(w, '#every');
    expect(await popup.text('#site')).toBe('localhost: not protected yet. Load this page again.');
    await popup.close();
    await w.page.reload();
    const after = await w.button();
    expect(await after.text('#site')).toBe('localhost: protected.');
    expect(await after.shown('#own')).toBe(false);
    await after.click('#every');
    await expect.poll(() => after.text('#site')).toContain('localhost: not protected.');
    await after.close();
    expect((await given(w)).field).toContain(stripe.value);
  });

  test('a site on the list has no switch, until the browser keeps claimtag out of it', async () => {
    await w.page.goto(w.url);
    let popup = await w.button();
    expect(await popup.text('#site')).toBe('127.0.0.1: protected.');
    expect(await popup.shown('#own')).toBe(false);
    await popup.close();

    await (await w.settings()).take(LISTED);
    await expect.poll(async () => (await inBrowser(w)).granted).toEqual([]);
    popup = await w.button();
    expect(await popup.text('#site')).toBe("127.0.0.1: not protected. The browser's settings keep claimtag out of it.");
    expect(await popup.shown('#own')).toBe(true);
    await popup.close();
    expect((await given(w)).field).toContain(stripe.value);

    // Given back there, the open page goes on as if nothing had been.
    await (await w.settings()).let(LISTED);
    await expect.poll(async () => (await inBrowser(w)).granted).toEqual([LISTED]);
    popup = await w.button();
    expect(await popup.text('#site')).toBe('127.0.0.1: protected.');
    expect(await popup.shown('#own')).toBe(false);
    await popup.close();
    expect((await given(w)).field).toMatch(MASK);
    expect(await inBrowser(w)).toEqual({ granted: [LISTED], scripts: [] });
  });

  test('a page that no extension gets into has no switch, and no error', async () => {
    const pages = {
      'chrome://version/': 'This page is not a website.',
      'about:blank': 'This page is not a website.',
      // Nobody answers there. The page that says so is the browser's own.
      'http://localhost:1/': 'localhost: the browser lets no extension into this page.',
    };
    for (const [address, text] of Object.entries(pages)) {
      // The browser's own page comes a moment after the other was given up.
      await w.page.goto(address).catch(() => w.page.waitForURL('chrome-error://chromewebdata/'));
      const popup = await w.button(address);
      expect(await popup.text('#site'), address).toBe(text);
      expect(await popup.shown('#own'), address).toBe(false);
      expect(popup.errors, address).toEqual([]);
      await popup.close();
    }
  });
});

test.describe('a site that was added stays so', () => {
  test('when the browser is closed and opened again, and when the extension is loaded anew', async () => {
    test.slow(); // three starts in one test
    const w = await start({ vault: true });
    try {
      const site = w.url.replace('127.0.0.1', 'localhost');
      await known(w, SITE);
      await w.page.goto(site);
      await (await press(w, '#own')).close();

      await w.restart();
      await expect.poll(() => inBrowser(w)).toEqual({ granted: [LISTED, SITE], scripts: [SITE, SITE] });
      await w.page.goto(site);
      expect((await given(w)).window).toMatch(MASK);
      const popup = await w.button();
      expect(await popup.text('#site')).toBe('localhost: protected.');
      expect(await popup.ticked('#own')).toBe(true);
      await popup.close();

      await (await w.settings()).reload();
      await expect.poll(() => inBrowser(w).catch(() => null)).toEqual({ granted: [LISTED, SITE], scripts: [SITE, SITE] });
      await w.page.goto(site);
      expect((await given(w)).window).toMatch(MASK);
    } finally {
      await w.close();
    }
  });
});
