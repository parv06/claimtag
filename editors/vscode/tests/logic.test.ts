import { describe, expect, it } from 'vitest';
import type { Secret } from '../src/client';
import { socketPath } from '../src/client';
import { findSecrets, hoverText, maskAt, MASK, statusText } from '../src/logic';

const mask = 'ctag_' + 'abcdefghijklmnopqrstuvwx27';
const secret: Secret = {
  id: '1', name: 'STRIPE_KEY', mask, shape_mask: 'sk_' + 'test_SHAPEshapeSHAPEshape0000',
  binding: { alias: 'stripe', scheme: 'https', host: 'api.stripe.com', methods: ['GET', 'POST'], path_prefix: '/v1/', header: 'Authorization' },
};

describe('findSecrets', () => {
  it('returns nothing for equal texts', () => expect(findSecrets('a\nb', 'a\nb')).toEqual([]));
  it('finds the changed part of each line', () => {
    const got = findSecrets('A=1\nKEY=FAKEoriginal # note\nB=2\nlast FAKEtwo', `A=1\nKEY=${mask} # note\nB=2\nlast ${mask}`);
    expect(got).toEqual([
      { line: 1, start: 4, end: 16, replacement: mask },
      { line: 3, start: 5, end: 12, replacement: mask },
    ]);
  });
  it('covers two secrets on one line with one finding', () => {
    const got = findSecrets('x FAKEone y FAKEtwo z', `x ${mask} y ${mask} z`);
    expect(got).toEqual([{ line: 0, start: 2, end: 19, replacement: `${mask} y ${mask}` }]);
  });
  it('applying the findings gives the masked text', () => {
    const original = 'a FAKEaaa\nb\nFAKEbbb c FAKEccc';
    const masked = `a ${mask}\nb\n${mask} c ${mask}`;
    const lines = original.split('\n');
    for (const f of findSecrets(original, masked) as Exclude<ReturnType<typeof findSecrets>, string>) {
      lines[f.line] = lines[f.line]!.slice(0, f.start) + f.replacement + lines[f.line]!.slice(f.end);
    }
    expect(lines.join('\n')).toBe(masked);
  });
  it('reports the whole file when a secret spans lines', () => {
    expect(findSecrets('-----BEGIN\nFAKE\n-----END', mask)).toBe('whole-file');
  });
});

describe('maskAt', () => {
  const line = `KEY=${mask} OTHER=${secret.shape_mask}`;
  it('finds a standard mask under the pointer', () => {
    expect(maskAt(line, 10, [secret])).toEqual({ secret, start: 4, end: 4 + mask.length });
  });
  it('finds a same-shape mask', () => expect(maskAt(line, line.length - 3, [secret])?.secret.name).toBe('STRIPE_KEY'));
  it('ignores other text and unknown masks', () => {
    expect(maskAt(line, 1, [secret])).toBeNull();
    expect(maskAt(line, 10, [])).toBeNull();
  });
  it('the mask pattern matches what the vault makes', () => {
    MASK.lastIndex = 0;
    expect(MASK.test(mask)).toBe(true);
  });
});

describe('what the user reads', () => {
  it('the hover names the secret and its binding, and never a value', () => {
    const text = hoverText(secret);
    expect(text).toContain('`STRIPE_KEY`');
    expect(text).toContain('`https://api.stripe.com/v1/`');
    expect(text).toContain('GET, POST');
    expect(hoverText({ ...secret, binding: undefined })).toContain('Not bound');
  });
  it('a name cannot inject Markdown', () => {
    expect(hoverText({ ...secret, name: 'x` [click](http://evil.example) `' })).not.toContain('`x` [click]');
  });
  it('the status bar tells the four states apart', () => {
    expect(statusText(null).text).toContain('not running');
    expect(statusText({ version: '', initialized: false, locked: true, secrets: 0 }).text).toContain('no vault');
    expect(statusText({ version: '', initialized: true, locked: true, secrets: 0 }).text).toContain('locked');
    expect(statusText({ version: '', initialized: true, locked: false, secrets: 3 }).text).toContain('claimtag: 3');
  });
});

describe('socketPath', () => {
  const own = '/run/u/claimtag/claimtagd.sock';
  const system = '/run/claimtag/claimtagd.sock';
  it('follows the rules of the Go programs', () => {
    expect(socketPath({ CLAIMTAG_HOME: '/x' }, () => true)).toBe('/x/claimtagd.sock');
    expect(socketPath({ XDG_RUNTIME_DIR: '/run/u' }, () => false)).toBe(own);
    expect(socketPath({ XDG_RUNTIME_DIR: '/run/u' }, (p) => p === system)).toBe(system);
    expect(socketPath({ XDG_RUNTIME_DIR: '/run/u' }, () => true)).toBe(own);
  });
  it('uses each system\'s own folder', () => {
    const none = () => false;
    expect(socketPath({}, none, 'darwin', '/Users/u')).toBe('/Users/u/Library/Application Support/claimtag/claimtagd.sock');
    expect(socketPath({}, none, 'win32', '/c/Users/u')).toBe('/c/Users/u/AppData/Local/claimtag/claimtagd.sock');
    expect(socketPath({ LOCALAPPDATA: '/d/local' }, none, 'win32', '/c/Users/u')).toBe('/d/local/claimtag/claimtagd.sock');
    // The packaged service's fixed path is tried on Linux only.
    expect(socketPath({}, (p) => p === system, 'darwin', '/Users/u')).not.toBe(system);
    expect(socketPath({}, (p) => p === system, 'win32', '/c/Users/u')).not.toBe(system);
    expect(socketPath({ CLAIMTAG_HOME: '/x' }, none, 'win32', '/c/Users/u')).toBe('/x/claimtagd.sock');
  });
});
