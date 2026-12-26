import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { apply } from '../../lib/edits';
import { look } from '../../lib/engine';

// Made up. The halves are put together here, so that no scanner takes this
// file for a leak.
const stripe = 'sk_' + 'test_FAKEengineTEST4f8Kq2ZxW7pLm9';
const hide = async (text: string, name?: string) => apply(text, await look(text, name));

describe('the search, as the browser runs it', () => {
  it('finds a key, a password under its name and one inside an address', async () => {
    expect(await hide(`key ${stripe} end`)).toBe('key [hidden by claimtag: Stripe secret key (1)] end');
    expect(await hide('DB_PASSWORD=Xk29dLmQ81zPqR7v')).toBe('DB_PASSWORD=[hidden by claimtag: a value (1)]');
    expect(await hide('postgres://app:Xk29dLmQ81z@db.example.com/x')).toBe('postgres://app:[hidden by claimtag: a password inside an address (1)]@db.example.com/x');
  });

  it('says in full what it found', async () => {
    expect((await look('DB_PASSWORD=Xk29dLmQ81zPqR7v'))[0]!.name).toContain('a value under a name that says');
  });

  it('counts places the way JavaScript does', async () => {
    const text = `é€😀 token: ${stripe} 😀`;
    const [found] = await look(text);
    expect(text.slice(found!.start, found!.end)).toBe(stripe);
  });

  it('finds nothing in ordinary text', async () => {
    for (const text of ['', 'x', 'How do I sort a list of names in Python?', 'the password is wrong, please help']) expect(await look(text)).toEqual([]);
  });

  it('goes by the name of a file', async () => {
    const text = 'MAIL_PASSWORD=summer\n';
    expect((await look(text, '.env')).length).toBe(1);
  });

  it('takes a text of several megabytes, and the next one', async () => {
    const text = readFileSync(new URL('../../README.md', import.meta.url), 'utf8');
    const long = text.repeat(Math.ceil((3 << 20) / text.length));
    const started = performance.now();
    expect(await hide(`${long}\n${stripe}`)).toBe(`${long}\n[hidden by claimtag: Stripe secret key (1)]`);
    expect(performance.now() - started).toBeLessThan(10_000);
    expect(await hide(stripe)).toBe('[hidden by claimtag: Stripe secret key (1)]');
  });
});
