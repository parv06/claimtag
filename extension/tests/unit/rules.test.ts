import { describe, expect, it } from 'vitest';
import samples from '../../../rules/examples.json';
import data from '../../../rules/formats.json';
import { apply } from '../../lib/edits';
import { applyRules } from '../../lib/rules';
import { AI_SITES } from '../../lib/sites';

const formats = (data as { formats: { id: string; name: string; pattern: string }[] }).formats.map((f) => ({
  ...f,
  example: (samples.examples as Record<string, string>)[f.id]!,
}));
const note = (name: string, n = 1) => `[hidden by claimtag: ${name} (${n})]`;

describe('key formats, for a browser that does not run the search', () => {
  it.each(formats.map((f) => [f.id, f] as const))('finds the example of %s', (_id, f) => {
    const text = `before ${f.example} after`;
    const found = applyRules(text);
    expect(found.length).toBeGreaterThan(0);
    const out = apply(text, found);
    expect(out).not.toContain(f.example);
    expect(out.startsWith('before ')).toBe(true);
  });

  it('leaves ordinary text and claimtag masks alone', () => {
    for (const text of ['hello world, nothing here', 'ctag_k3v7x2m4q5w6z3b6n5c4d2f7g3', 'const sk = getKey(); // sk_test', `GITHUB_TOKEN=ghp_${'x'.repeat(36)}`]) {
      expect(applyRules(text)).toEqual([]);
    }
  });

  it('replaces every occurrence, and gives equal values the same number', () => {
    const key = formats.find((f) => f.id === 'stripe-secret')!;
    const other = key.example.slice(0, -4) + 'ZZZZ';
    const text = `${key.example}\n${other}\n${key.example}`;
    expect(apply(text, applyRules(text))).toBe(`${note(key.name)}\n${note(key.name, 2)}\n${note(key.name)}`);
  });

  // The format knows the first line of a private key, and the key is in the
  // lines below it.
  const line = 'FAKEq7Zp2Kx9Vb4Nw8Rt6Ym3Lc5Hd1SgMIIEow+/IBAAKCAQEAx8Vb4Nw8Rt6Y';
  const pem = (kind: string, body: string, end = true) => `-----BEGIN ${kind}PRIVATE KEY-----\n${body}${end ? `\n-----END ${kind}PRIVATE KEY-----` : ''}`;
  it.each([
    ['whole', `see:\n${pem('RSA ', `${line}\n${line}\nab==`)}\nthanks a lot`, `see:\n${note('private key block')}\nthanks a lot`],
    ['with headers', `${pem('RSA ', `Proc-Type: 4,ENCRYPTED\nDEK-Info: AES-128-CBC,00FF\n\n${line}`)} end`, `${note('private key block')} end`],
    ['two of them', `${pem('', line)}\n${pem('EC ', `${line}x`)}`, `${note('private key block')}\n${note('private key block', 2)}`],
    ['cut off before its end', `${pem('OPENSSH ', `${line}\n${line}`, false)}\nWhat is wrong with it?`, `${note('private key block')}\nWhat is wrong with it?`],
    ['in JSON', JSON.stringify({ key: pem('', `${line}\n${line}\n`) }), `{"key":"${note('private key block')}"}`],
    ['in JSON, cut off', `{"key":"-----BEGIN PRIVATE KEY-----\\n${line}\\n${line}", "x": 1}`, `{"key":"${note('private key block')}", "x": 1}`],
  ])('takes out all of a private key: %s', (_name, text, want) => {
    expect(apply(text, applyRules(text))).toBe(want);
  });

  // JavaScript tries every way a pattern can match. A pattern with too many
  // ways would let a page's text stop the browser.
  it('is done with a long text in no time, whatever stands in it', () => {
    const slow: string[] = [];
    for (const f of formats) {
      const head = f.example.slice(0, Math.max(3, Math.floor(f.example.length / 2)));
      const texts = ['a', 'A', '0', '-', '_', '.', '/', ' ', 'aA0', 'eyJ', head].map((s) => s.repeat(Math.ceil(100_000 / s.length)));
      texts.push(`${f.example.slice(0, -1)}${'a'.repeat(100_000)}!`, `${head}${'0'.repeat(100_000)} `);
      for (const text of texts) {
        const started = performance.now();
        text.match(new RegExp(f.pattern, 'g'));
        const took = performance.now() - started;
        if (took > 500) slow.push(`${f.id}: ${Math.round(took)} ms on ${JSON.stringify(text.slice(0, 24))}…`);
      }
    }
    expect(slow).toEqual([]);
  });
});

describe('the built-in site list', () => {
  it('holds only https sites, one host each, no wildcard hosts', () => {
    expect(AI_SITES.length).toBeLessThan(20);
    for (const s of AI_SITES) expect(s).toMatch(/^https:\/\/[a-z0-9.-]+\/\*$/);
  });
});
