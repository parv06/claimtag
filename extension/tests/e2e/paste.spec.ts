import { expect, test, type Page } from '@playwright/test';
import { fixtures, got, pasteAll, reallyDrop, start, type World } from './harness';

// A page decides itself what it puts on the clipboard when somebody copies
// from it. This is one that means harm: what it gives as formatted text wants
// to run in the page that it is pasted into.
const TEXT = 'hello from another page';
const HTML =
  '<b onclick="run(\'b\')">hello</b> from <a href="https://example.com/" onclick="run(\'a\')">another</a> page' +
  '<img src="/nothing" onerror="run(\'img\')"><svg onload="run(\'svg\')"></svg><iframe srcdoc="<script>parent.run(\'frame\')</script>"></iframe>';
const CLEAN = '<b>hello</b> from <a href="https://example.com/">another</a> page';

const ran = (page: Page) => page.evaluate(() => (window as any).ran as string[]);

// listen counts what of it runs in the page.
const listen = (page: Page) => page.evaluate(() => Object.assign(window, { ran: [], run: (what: string) => (window as any).ran.push(what) }));

test.describe('formatted text from a page that means harm', () => {
  let w: World;
  test.beforeAll(async () => {
    w = await start({ vault: false });
    // The user selects something there and presses Ctrl+C.
    const other = await w.context.newPage();
    await other.goto(w.url.replace('127.0.0.1', 'localhost'));
    await other.evaluate(
      ([html, text]) =>
        document.addEventListener('copy', (e) => {
          e.preventDefault();
          e.clipboardData!.setData('text/html', html!);
          e.clipboardData!.setData('text/plain', text!);
        }),
      [HTML, TEXT],
    );
    await other.fill('#lines', 'something');
    await other.press('#lines', 'Control+A');
    await other.press('#lines', 'Control+C');
    await other.close();
  });
  test.afterAll(async () => {
    await w?.close();
  });

  async function open(path = '') {
    await w.page.goto(w.url + path);
    await listen(w.page);
    await w.page.bringToFront();
  }
  const paste = async (selector: string) => {
    await w.page.click(selector);
    await w.page.keyboard.press('Control+V');
    await expect(w.page.locator(selector)).toContainText(TEXT);
    await w.page.waitForTimeout(500); // for a picture that cannot be loaded
  };

  test('it does run where it is put in as it is', async () => {
    await open();
    await w.page.click('#rich');
    await w.page.evaluate((html) => document.execCommand('insertHTML', false, html), HTML);
    await expect.poll(() => ran(w.page)).toContain('img');
  });

  test('pasted into a field for formatted text, it keeps the bold word and the link, and nothing runs', async () => {
    await open();
    await paste('#rich');
    expect(await w.page.innerHTML('#rich')).toBe(CLEAN);
    await w.page.click('#rich b');
    expect(await ran(w.page)).toEqual([]);
  });

  test('dropped there, it does the same', async () => {
    await open();
    await reallyDrop(w.page, '#rich', { text: TEXT, html: HTML });
    await expect(w.page.locator('#rich')).toContainText(TEXT);
    await w.page.waitForTimeout(500);
    expect(await w.page.innerHTML('#rich')).toBe(CLEAN);
    expect(await ran(w.page)).toEqual([]);
  });

  test('a field for plain text gets the text alone', async () => {
    await open();
    await paste('#only');
    expect(await w.page.innerHTML('#only')).toBe(TEXT);
    expect(await ran(w.page)).toEqual([]);
    // One that is so by its style.
    await open();
    await w.page.locator('#rich').evaluate((el) => (el as HTMLElement).style.setProperty('-webkit-user-modify', 'read-write-plaintext-only'));
    await paste('#rich');
    expect(await w.page.innerHTML('#rich')).toBe(TEXT);
    expect(await ran(w.page)).toEqual([]);
    await open();
    await reallyDrop(w.page, '#only', { text: TEXT, html: HTML });
    await expect(w.page.locator('#only')).toHaveText(TEXT);
    expect(await w.page.innerHTML('#only')).toBe(TEXT);
    // One for plain text inside one for formatted text.
    await open();
    await w.page.locator('#rich').evaluate((el) => (el.innerHTML = '<p>x</p><div id="inner" contenteditable="plaintext-only" style="min-height: 20px"></div>'));
    await paste('#inner');
    expect(await w.page.innerHTML('#inner')).toBe(TEXT);
    expect(await ran(w.page)).toEqual([]);
  });

  test('a text field gets the text, and the page itself is told of the paste as ever', async () => {
    await open();
    await w.page.click('#box');
    await w.page.keyboard.press('Control+V');
    await expect(w.page.locator('#box')).toHaveValue(TEXT);
    // The browser gives a page the whole clipboard, too. What it makes of it
    // is up to that page.
    expect((await got(w.page)).pasted).toEqual([TEXT + HTML]);
    expect(await ran(w.page)).toEqual([]);
  });

  test('on a site that lets nobody make HTML out of a text, the text arrives', async () => {
    await open('strict');
    await paste('#rich');
    expect([CLEAN, TEXT]).toContain(await w.page.innerHTML('#rich'));
    expect(await ran(w.page)).toEqual([]);
  });
});

type Secret = (typeof fixtures.secrets)[number];

test.describe('a paste, and what comes after it', () => {
  const [known, other] = ['STRIPE_API_KEY', 'GITHUB_TOKEN'].map((name) => fixtures.secrets.find((s) => s.name === name)!) as [Secret, Secret];
  const UNKNOWN = 'SMTP_PASSWORD=FAKE-mail-password-5c2e9';
  const HARMLESS = 'a line of a log that nobody has to hide from anybody';

  let w: World;
  test.beforeAll(async () => {
    w = await start({ vault: true });
  });
  test.afterAll(async () => {
    await w?.close();
  });
  test.beforeEach(async () => {
    await w.page.goto(w.url);
    await w.page.bringToFront();
    await worker().evaluate(() => chrome.storage.session.remove('recent'));
  });

  const worker = () => w.context.serviceWorkers()[0]!;
  const list = () => worker().evaluate(async () => (((await chrome.storage.session.get('recent')).recent ?? []) as { what: string }[]).map((r) => r.what));
  const notices = () => w.page.locator('[data-claimtag-notice]');
  const question = () => notices().locator('[role=alertdialog]');
  const sent = async () => (await got(w.page)).sent;

  // both gives a text in the two forms in which a browser copies it.
  const both = (text: string) => ({ 'text/plain': text, 'text/html': `<meta charset="utf-8"><span style="color: red">${text}</span>` });

  // copy puts a text on the clipboard with real keys.
  async function copy(text: string, page = w.page) {
    await page.fill('#lines', text);
    await page.press('#lines', 'Control+A');
    await page.press('#lines', 'Control+C');
  }

  // button puts a button of the page into a corner, on top of all it has.
  const button = (style: string) =>
    w.page.evaluate((css) => {
      const b = document.createElement('button');
      b.id = 'corner';
      b.style.cssText = `position:fixed;width:120px;height:40px;z-index:9;${css}`;
      b.onpointerdown = () => (window as any).got.seen.push('down');
      b.onclick = () => (window as any).got.seen.push('click');
      document.body.append(b);
    }, style);
  async function press(selector: string) {
    const box = (await w.page.locator(selector).boundingBox())!;
    await w.page.mouse.click(box.x + box.width / 2, box.y + box.height / 2);
  }

  for (const [where, style] of [['below the message', 'right:24px;bottom:24px'], ['under the notice', 'right:24px;top:16px']] as const) {
    test(`a notice is not in the way of a button ${where}`, async () => {
      await button(style);
      await pasteAll(w.page, '#box', both(`key ${known.value}`));
      await expect(notices()).toContainText('put a mask in place of');
      await press('#corner');
      await expect.poll(async () => (await got(w.page)).seen).toEqual(['down', 'click']);
      await expect(notices()).toContainText('put a mask in place of');
    });
  }

  test('a click beside the button of a question does not reach the page below', async () => {
    await button('right:24px;top:16px;width:300px');
    await pasteAll(w.page, '#box', both(UNKNOWN));
    await expect(question()).toBeVisible();
    const box = (await question().boundingBox())!;
    await w.page.mouse.click(box.x + box.width / 2, box.y + 12);
    await w.page.waitForTimeout(300);
    expect((await got(w.page)).seen).toEqual([]);
    await expect(question()).toBeVisible();
  });

  test('a question stands above the notices, so that it stays where it is when they go', async () => {
    await pasteAll(w.page, '#box', both(`key ${known.value}`));
    const notice = notices().locator('[role=status]');
    await expect(notice).toBeVisible();
    await pasteAll(w.page, '#box', both(UNKNOWN));
    await expect(question()).toBeVisible();
    expect((await question().boundingBox())!.y).toBeLessThan((await notice.boundingBox())!.y);
  });

  test('in a very small window the buttons of a question can be reached', async () => {
    const size = w.page.viewportSize()!;
    await w.page.setViewportSize({ width: 330, height: 90 });
    await pasteAll(w.page, '#box', both(UNKNOWN));
    await expect(question()).toBeVisible();
    const cancel = question().getByRole('button', { name: 'Cancel' });
    const bottom = async () => (await cancel.boundingBox())!.y + (await cancel.boundingBox())!.height;
    expect(await bottom()).toBeGreaterThan(90);
    await w.page.mouse.move(200, 40);
    await w.page.mouse.wheel(0, 400);
    await expect.poll(bottom).toBeLessThanOrEqual(90);
    const box = (await cancel.boundingBox())!;
    await w.page.mouse.click(box.x + 10, box.y + 10);
    await expect(question()).toHaveCount(0);
    await w.page.setViewportSize(size);
  });

  test('Enter or a click right after a paste sends the message with the paste', async () => {
    for (const send of [() => w.page.keyboard.press('Enter'), () => press('#send')]) {
      await w.page.reload();
      await copy(HARMLESS);
      await w.page.click('#box');
      await w.page.keyboard.type('Look at this: ');
      await w.page.waitForTimeout(1000); // until it has been checked
      await w.page.keyboard.press('Control+V');
      await send();
      await expect.poll(sent).toEqual([`Look at this: ${HARMLESS}`]);
    }
  });

  test('while a question about a paste or a file is open, nothing is sent', async () => {
    const ways = [
      { put: () => pasteAll(w.page, '#box', both(UNKNOWN)), answer: 'Insert masked', then: /^Look: SMTP_PASSWORD=\[hidden by claimtag/ },
      { put: () => w.page.setInputFiles('#file', { name: 'a.txt', mimeType: 'text/plain', buffer: Buffer.from(UNKNOWN) }), answer: 'Cancel', then: /^Look: $/ },
    ];
    for (const { put, answer, then } of ways) {
      await w.page.reload();
      await w.page.click('#box');
      await w.page.keyboard.type('Look: ');
      await w.page.waitForTimeout(1000);
      await put();
      await expect(question()).toBeVisible();
      await w.page.press('#box', 'Enter');
      await press('#send');
      await w.page.waitForTimeout(500);
      expect(await sent()).toEqual([]);
      await question().getByRole('button', { name: answer }).click();
      await expect(question()).toHaveCount(0);
      await w.page.press('#box', 'Enter');
      await expect.poll(sent).toEqual([expect.stringMatching(then)]);
    }
  });

  test('a question that the page has taken away comes back with the next Enter', async () => {
    await pasteAll(w.page, '#box', both(UNKNOWN));
    await expect(question()).toBeVisible();
    await notices().evaluate((el) => el.remove());
    await w.page.press('#box', 'Enter');
    await expect(question()).toBeVisible();
    expect(await sent()).toEqual([]);
  });

  test('one paste is one entry for each secret in the list of the popup', async () => {
    for (let round = 0; round < 6; round++) {
      await w.page.reload();
      await worker().evaluate(() => chrome.storage.session.remove('recent'));
      await pasteAll(w.page, '#box', both(`key ${known.value} and ${other.value}`), [{ name: 'a.txt', text: `key ${known.value}` }]);
      await expect(notices()).toContainText('put a mask in place of');
      expect((await list()).map((what) => what.split(' → ')[0]).sort()).toEqual([known.name, other.name].sort());
    }
    // The same secret in another paste is another find.
    await pasteAll(w.page, '#rich', both(`key ${known.value}`));
    await expect.poll(async () => (await list()).length).toBe(3);
  });

  test('what is found at the same time gets into the list, all of it', async () => {
    await Promise.all([pasteAll(w.page, '#box', both(`key ${known.value}`)), pasteAll(w.page, '#rich', both(UNKNOWN)), pasteAll(w.page, '#lines', both(`key ${other.value}`))]);
    await expect(question()).toBeVisible();
    await expect(notices().locator('[role=status]')).toHaveCount(2);
    expect(await list()).toHaveLength(3);
  });

  test('a secret that is typed is one entry, however often the text is looked at', async () => {
    await w.page.click('#box');
    for (const more of [UNKNOWN, ' and', ' more']) {
      await w.page.keyboard.type(more);
      await w.page.waitForTimeout(900);
    }
    await question().getByRole('button', { name: 'Leave it' }).click();
    await w.page.keyboard.type(' text');
    await w.page.waitForTimeout(900);
    expect(await list()).toHaveLength(1);
    await expect(question()).toHaveCount(0);
  });

  test('two looks at the same text ask one question', async () => {
    await w.page.fill('#box', UNKNOWN);
    await w.page.locator('#box').evaluate((el) => {
      for (let i = 0; i < 2; i++) el.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true, composed: true }));
    });
    await expect(question()).toBeVisible();
    await w.page.waitForTimeout(900);
    await expect(question()).toHaveCount(1);
    await question().getByRole('button', { name: 'Leave it' }).click();
    await expect(question()).toHaveCount(0);
    expect(await list()).toHaveLength(1);
  });

  test('a locked vault is said once, although a paste has two forms', async () => {
    await w.lock();
    await pasteAll(w.page, '#box', both(HARMLESS));
    await expect(w.page.locator('#box')).toHaveValue(HARMLESS);
    expect(await notices().getByText('The vault is locked').count()).toBe(1);
    await w.unlock();
  });

  test('the lines of a text go in as they do without claimtag', async () => {
    // The same page, once protected and once not.
    const free = await w.context.newPage();
    await free.goto(w.url.replace('127.0.0.1', 'localhost'));
    const fields: Record<string, string> = {
      'for plain text': '<div id="here" contenteditable="plaintext-only" style="min-height: 20px"></div>',
      'where line breaks count': '<div id="here" contenteditable style="min-height: 20px; white-space: pre-wrap"></div>',
    };
    for (const [name, html] of Object.entries(fields)) {
      for (const text of ['APP_NAME=shop\n  PORT=8080\n\n<b> & more', 'APP_NAME=shop\nPORT=8080\n', '\nAPP_NAME=shop']) {
        const out: string[] = [];
        for (const page of [free, w.page]) {
          await page.bringToFront();
          await copy(text, page);
          await page.evaluate((h) => (document.querySelector('#here')?.remove(), document.body.insertAdjacentHTML('afterbegin', h)), html);
          await page.click('#here');
          await page.keyboard.press('Control+V');
          await expect(page.locator('#here')).toContainText('APP_NAME=shop');
          await page.keyboard.type('Z');
          out.push(await page.innerHTML('#here'));
        }
        expect(out[1], `a field ${name}`).toBe(out[0]);
      }
    }
    await free.close();
    // With a mask in it, too.
    await w.page.evaluate((h) => (document.querySelector('#here')?.remove(), document.body.insertAdjacentHTML('afterbegin', h)), fields['for plain text']!);
    await pasteAll(w.page, '#here', both(`APP_NAME=shop\nKEY=${known.value}\nPORT=8080`));
    await expect.poll(() => w.page.locator('#here').evaluate((el) => el.textContent)).toMatch(/^APP_NAME=shop\nKEY=ctag_\w+\nPORT=8080$/);
  });
});

test('when a look takes long, Enter waits, and the user is told why', async () => {
  const w = await start({ vault: false, bridge: 'silent' }); // it takes four seconds until nobody has answered
  try {
    await w.page.click('#box');
    await w.page.keyboard.type('Look: ');
    await pasteAll(w.page, '#box', { 'text/plain': 'a line of a log that nobody has to hide from anybody' });
    await w.page.keyboard.press('Enter');
    const notices = w.page.locator('[data-claimtag-notice]');
    await expect(notices).toContainText('still looking through what you put in here');
    await expect(notices.locator('[role=alertdialog]')).toContainText('The vault did not answer');
    expect((await got(w.page)).sent).toEqual([]);
  } finally {
    await w.close();
  }
});
