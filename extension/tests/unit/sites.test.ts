import { mkdirSync, mkdtempSync, readFileSync, rmdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { build, zip } from 'wxt';
import { AI_SITES, beyond, covers, EVERY_SITE, patternOf } from '../../lib/sites';

const root = fileURLToPath(new URL('../..', import.meta.url));
const sorted = (list: string[]) => [...list].sort();

// README.md has two tables: the list, and sites that the user can add.
const [listed, toAdd] = readFileSync(join(root, 'README.md'), 'utf8')
  .split('### A site that is not on the list')
  .map((part) => [...part.matchAll(/^\| [^|]+ \| `([^`|]+)` \| \[[^\]]+\]\(https:\/\/[^)\s]+\)[^|]*\|$/gm)].map(([, host]) => `https://${host}/*`)) as [string[], string[]];

// A wrong letter in the list leaves a site without protection, and nothing
// else would say so.
describe('the list of chat sites', () => {
  // The popup compares an entry with the address of the open page letter by
  // letter. So it has to be written the way the browser writes it.
  it.each(AI_SITES)('%s is one whole host on https', (entry) => {
    const { protocol, hostname } = new URL(entry.replace(/\*$/, ''));
    expect(protocol).toBe('https:');
    expect(hostname).toMatch(/^[a-z0-9-]+(\.[a-z0-9-]+)+$/);
    expect(entry).toBe(`https://${hostname}/*`);
  });

  it('names no site twice', () => {
    expect(sorted(AI_SITES)).toEqual(sorted([...new Set(AI_SITES)]));
  });

  it('is the list in README.md, where each site has a page of its maker', () => {
    expect(listed).toEqual(AI_SITES);
  });

  it('has none of the sites that README.md calls left out', () => {
    expect(toAdd).toHaveLength(11);
    for (const entry of toAdd) expect(patternOf(entry.replace(/\*$/, ''))).toBe(entry);
    expect(sorted([...new Set([...toAdd, ...AI_SITES])])).toEqual(sorted([...toAdd, ...AI_SITES]));
  });
});

describe('a site as a permission', () => {
  it.each([
    ['https://www.kimi.com/chat/1?q=2#3', 'https://www.kimi.com/*'],
    ['http://localhost:3000/', 'http://localhost/*'], // every port of the host
    ['http://[::1]:3000/', 'http://[::1]/*'],
    ['https://WWW.Example.com', 'https://www.example.com/*'],
    ['https://bücher.example/', 'https://xn--bcher-kva.example/*'],
    ['https://user:FAKE@example.com/', 'https://example.com/*'],
  ])('%s is %s', (address, pattern) => expect(patternOf(address)).toBe(pattern));

  it.each([undefined, '', 'null', 'about:blank', 'chrome://extensions/', 'file:///tmp/a.html', 'blob:https://example.com/1', 'data:text/html,x'])('%s is no website', (address) =>
    expect(patternOf(address)).toBe(''));

  it('is covered by its own pattern, by one for its scheme, and by nothing else', () => {
    const page = 'https://www.kimi.com';
    for (const p of ['https://www.kimi.com/*', 'https://*/*', '*://*/*', '*://*.kimi.com/*', 'https://*.kimi.com/*', 'https://*.www.kimi.com/*', '<all_urls>']) expect(covers([p], page), p).toBe(true);
    for (const p of ['http://www.kimi.com/*', 'http://*/*', 'https://kimi.com/*', 'https://imi.com/*', 'https://*.imi.com/*', 'https://www.kimi.com.example/*', 'file:///*']) expect(covers([p], page), p).toBe(false);
    expect(covers(['https://poe.com/*', 'https://www.kimi.com/*'], page)).toBe(true);
    expect(covers([], page)).toBe(false);
    for (const none of ['null', '', 'chrome://extensions']) expect(covers([...EVERY_SITE, '<all_urls>'], none), none).toBe(false);
  });
});

describe('where the page scripts have to be registered', () => {
  it('is what the browser has granted beyond the list', () => {
    expect(beyond(AI_SITES, AI_SITES)).toEqual([]);
    expect(beyond([...AI_SITES, 'https://www.kimi.com/*'], AI_SITES)).toEqual(['https://www.kimi.com/*']);
    // In one order and once, so that two answers of the browser can be compared.
    expect(beyond([...EVERY_SITE, 'https://a.example/*', ...AI_SITES, 'https://a.example/*'], AI_SITES)).toEqual(['http://*/*', 'https://*/*', 'https://a.example/*']);
  });
});

describe('the manifest that is built', () => {
  let out: string;
  beforeAll(() => void (out = mkdtempSync(join(tmpdir(), 'claimtag-manifest-'))));
  afterAll(() => rmSync(out, { recursive: true, force: true }));

  it.each(['chrome', 'edge', 'firefox'])('for %s holds exactly this list', { timeout: 120_000 }, async (browser) => {
    const { manifest } = await build({ root, outDir: out, browser, manifestVersion: 3 });
    expect(sorted(manifest.host_permissions as string[])).toEqual(sorted(AI_SITES));
    expect(manifest.content_scripts).toHaveLength(2);
    for (const script of manifest.content_scripts!) expect(sorted(script.matches!)).toEqual(sorted(AI_SITES));
    // WXT finds the icons by the names of their files, and says nothing when it finds none.
    expect(Object.keys(manifest.icons ?? {})).toEqual(['16', '32', '48', '96', '128']);
  });

  it('has an archive of the sources without what a failed test leaves behind', { timeout: 120_000 }, async () => {
    const left = ['test-results', 'playwright-report'].map((dir) => join(root, dir));
    const mine = 'left-by-a-unit-test';
    try {
      for (const dir of left) {
        mkdirSync(join(dir, mine), { recursive: true });
        writeFileSync(join(dir, mine, 'error-context.md'), 'x');
      }
      const files = await zip({ root, outDir: out, browser: 'firefox', manifestVersion: 3 });
      // A zip file holds the names of its files as they are.
      const archive = readFileSync(files.find((f) => f.endsWith('-sources.zip'))!);
      expect(archive.includes('wxt.config.ts')).toBe(true);
      expect(archive.includes(mine)).toBe(false);
    } finally {
      for (const dir of left) {
        rmSync(join(dir, mine), { recursive: true, force: true });
        try {
          rmdirSync(dir); // unless a browser test has left something there
        } catch {
          /* it has */
        }
      }
    }
  });
});
