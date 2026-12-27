import { expect, test, type Page } from '@playwright/test';
import { got, reallyDrop, start, type World } from './harness';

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
