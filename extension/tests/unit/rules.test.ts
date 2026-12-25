import { describe, expect, it } from 'vitest';
import data from '../../../rules/formats.json';
import { applyRules, placeholder } from '../../lib/rules';
import { AI_SITES } from '../../lib/sites';

const formats = (data as { formats: { id: string; name: string; example: string }[] }).formats;

describe('rules mode', () => {
  it.each(formats.map((f) => [f.id, f] as const))('finds the example of %s', (_id, f) => {
    const res = applyRules(`before ${f.example} after`);
    expect(res.found.length).toBeGreaterThan(0);
    expect(res.text).not.toContain(f.example);
    expect(res.text.startsWith('before ')).toBe(true);
  });

  it('leaves ordinary text and claimtag masks alone', () => {
    for (const text of ['hello world, nothing here', 'ctag_k3v9x2m7q4w8z1b6n5c0d2f7g9', 'const sk = getKey(); // sk_test']) {
      const res = applyRules(text);
      expect(res.found).toEqual([]);
      expect(res.text).toBe(text);
    }
  });

  it('replaces every occurrence and names each kind once', () => {
    const key = formats.find((f) => f.id === 'stripe-secret')!;
    const res = applyRules(`${key.example}\n${key.example}`);
    expect(res.text).toBe(`${placeholder(key.name)}\n${placeholder(key.name)}`);
    expect(res.found).toHaveLength(1);
  });
});

describe('the built-in site list', () => {
  it('holds only https sites, one host each, no wildcard hosts', () => {
    expect(AI_SITES.length).toBeLessThan(20);
    for (const s of AI_SITES) expect(s).toMatch(/^https:\/\/[a-z0-9.-]+\/\*$/);
  });
});
