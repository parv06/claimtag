import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { build } from 'wxt';
import { AI_SITES } from '../../lib/sites';

const root = fileURLToPath(new URL('../..', import.meta.url));
const sorted = (list: string[]) => [...list].sort();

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
    const readme = readFileSync(join(root, 'README.md'), 'utf8');
    const rows = [...readme.matchAll(/^\| [^|]+ \| `([^`|]+)` \| \[[^\]]+\]\(https:\/\/[^)\s]+\)[^|]*\|$/gm)];
    expect(rows.map(([, host]) => `https://${host}/*`)).toEqual(AI_SITES);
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
  });
});
