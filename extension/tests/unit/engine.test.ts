import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { apply } from '../../lib/edits';
import { look, open } from '../../lib/engine';
import { zip } from '../zip';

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

describe('a file that is not plain text', () => {
  const what = async (data: Buffer, name: string) => {
    const got = await open(data, name);
    return { found: got.files.filter((f) => f.finds.length > 0).map((f) => `${f.path}: ${f.text.slice(f.finds[0]!.start, f.finds[0]!.end)}`), left: got.left };
  };

  it('is opened: an archive, a document, a database', async () => {
    const files = { 'a.txt': 'nothing in it', 'app/.env': 'DB_PASSWORD=Xk29dLmQ81zPqR7v\n' };
    expect(await what(zip(files), 'backup.zip')).toEqual({ found: ['app/.env: Xk29dLmQ81zPqR7v'], left: [] });
    expect(await what(zip({ 'in/b.zip': zip(files) }), 'c.zip')).toEqual({ found: ['in/b.zip!/app/.env: Xk29dLmQ81zPqR7v'], left: [] });
    const word = `<w:document><w:p><w:r><w:t>key ${stripe.slice(0, 12)}</w:t></w:r><w:r><w:t>${stripe.slice(12)}</w:t></w:r></w:p></w:document>`;
    expect(await what(zip({ 'word/document.xml': word }), 'plan.docx')).toEqual({ found: [`word/document.txt: ${stripe}`], left: [] });
    expect(await what(Buffer.from(`SQLite format 3\0\0\0alice ${stripe}\0\0`), 'app.db')).toEqual({ found: [`app.db: ${stripe}`], left: [] });
  });

  it('says what it could not look through', async () => {
    expect(await what(zip({ 'x.7z': '7z\xbc' }), 'a.zip')).toEqual({ found: [], left: [] });
    expect(await what(Buffer.from('%PDF-1.7\n'), 'letter.pdf')).toEqual({ found: [], left: ['letter.pdf: a PDF'] });
    expect(await what(Buffer.from('PK\x03\x04 not really'), 'b.zip')).toEqual({ found: [], left: ['b.zip: damaged'] });
  });
});
