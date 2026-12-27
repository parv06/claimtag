// What all plugin files share: the laying-in of an answer, the look-up of the
// program and the talk with it.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { asked, folder, frozen, load } from './hosts.mjs';

const strict = await load('core', true);
const open = await load('core', false);
const { json, take, noted, find, run, check } = strict;

// plain is a value as JSON carries it.
const plain = (value) => {
  const text = json(value);
  return text === undefined ? undefined : JSON.parse(text);
};

// ---- random values ----

// A fixed row of numbers, so that a failure comes back. SEED tries others.
const seed = Number(process.env.SEED ?? 20261227);
let state = seed;
const random = () => {
  state = (state + 0x6d2b79f5) | 0;
  let t = Math.imul(state ^ (state >>> 15), 1 | state);
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
};
const below = (n) => Math.floor(random() * n);
const pick = (list) => list[below(list.length)];
const keys = ['a', 'b', 'text', 'content', 'output', '0', '1', 'length', 'constructor', 'toString', '__proto__', '', 'é'];

class Part {
  constructor(fields) {
    Object.assign(this, fields);
  }
  get shown() {
    return 'not in JSON';
  }
}

// set makes a field of its own, also under the name "__proto__".
const set = (to, key, value) => Object.defineProperty(to, key, { value, enumerable: true, writable: true, configurable: true });

function value(depth, bytes) {
  const kind = below(depth > 0 ? 12 : 7);
  if (kind === 0) return below(1000) / 8;
  if (kind === 1) return pick([true, false, null]);
  if (kind === 2) return undefined;
  if (kind === 3 && bytes) return new Uint8Array(below(5)).fill(7);
  if (kind < 7) return pick(['', 'plain', 'FAKE-original', 'a FAKE-original b', '\ud800', '\u2028"\\']);
  if (kind < 9) return Array.from({ length: below(5) }, () => value(depth - 1, bytes));
  const fields = {};
  for (let i = below(5); i > 0; i--) set(fields, pick(keys), value(depth - 1, bytes));
  if (kind < 11 || Object.hasOwn(fields, '__proto__')) return fields;
  return new Part(fields);
}

// other changes a value that came out of JSON, as an answer might: mostly
// texts, now and then a field or an item more or less, or another kind.
function other(clean, depth = 0) {
  if (typeof clean === 'string') return below(3) ? clean.replaceAll('FAKE-original', 'ctag_FAKE') : clean;
  if (below(40) === 0) return pick([null, 'instead', [], {}, 5]);
  if (Array.isArray(clean)) {
    const list = clean.map((item) => other(item, depth + 1));
    if (below(12) === 0) list.splice(below(list.length + 1), below(2), 'new');
    return list;
  }
  if (clean === null || typeof clean !== 'object') return clean;
  const fields = {};
  for (const key of Object.keys(clean)) if (below(15)) set(fields, key, other(clean[key], depth + 1));
  if (below(12) === 0) set(fields, pick(keys), 'new');
  return fields;
}

// kept says that what did not change in JSON is the very object that it was.
function kept(own, sent, clean, now) {
  if (own === null || typeof own !== 'object') return;
  if (JSON.stringify(sent) === JSON.stringify(clean)) {
    assert.equal(now, own);
    return;
  }
  if (sent === null || clean === null || typeof sent !== 'object' || typeof clean !== 'object' || Array.isArray(sent) !== Array.isArray(clean)) return;
  if (Array.isArray(sent) && sent.length !== clean.length) return;
  assert.equal(Object.getPrototypeOf(now), Object.getPrototypeOf(own));
  for (const key of Object.keys(sent)) if (Object.hasOwn(clean, key)) kept(own[key], sent[key], clean[key], now[key]);
  // What JSON does not show stays, too.
  for (const key of Object.keys(own)) if (ArrayBuffer.isView(own[key]) && !Object.hasOwn(clean, key)) assert.equal(now[key], own[key]);
}

test('a cleaned value is laid into a copy', () => {
  let changed = 0;
  for (let i = 0; i < 20_000; i++) {
    const own = frozen(value(4, true));
    const sent = plain(own);
    if (sent === undefined) continue;
    const clean = other(sent);
    const now = take(own, sent, clean, false);
    assert.deepEqual(plain(now), clean, `seed ${seed}, round ${i}`);
    assert.deepEqual(plain(own), sent);
    kept(own, sent, clean, now);
    if (now !== own) changed++;
  }
  assert.ok(changed > 2_000, `only ${changed} rounds changed something`);
  assert.equal({}.text, undefined); // nothing got into what all objects share
});

test('a cleaned value is laid into the object itself', () => {
  let changed = 0;
  for (let i = 0; i < 20_000; i++) {
    const own = value(4, true);
    const sent = plain(own);
    if (sent === undefined || own === null || typeof own !== 'object') continue;
    const clean = other(sent);
    // Another kind of value cannot be put into the same object, nor can a list
    // of another length: the tool has its own idea of how many parts there are.
    if (clean === null || typeof clean !== 'object' || Array.isArray(own) !== Array.isArray(clean) || (Array.isArray(own) && own.length !== clean.length)) {
      assert.throws(() => take(own, sent, clean, true), /could not check/);
      continue;
    }
    assert.equal(take(own, sent, clean, true), own);
    assert.deepEqual(plain(own), clean, `seed ${seed}, round ${i}`);
    if (JSON.stringify(sent) !== JSON.stringify(clean)) changed++;
  }
  assert.ok(changed > 2_000, `only ${changed} rounds changed something`);
  assert.equal({}.text, undefined);
});

// ---- particular values ----

const mask = (sent) => JSON.parse(JSON.stringify(sent).replaceAll('FAKE-original', 'ctag_FAKE'));
const laid = (own, inPlace = false, module = strict) => module.take(own, plain(own), mask(plain(own)), inPlace);

test('objects that are not plain ones', () => {
  // Bytes are not asked about, and stay.
  const picture = new Uint8Array([1, 2, 3]);
  const buffer = Buffer.from('FAKE-original');
  const list = [{ image: picture, raw: buffer, all: picture.buffer, text: 'FAKE-original' }];
  assert.deepEqual(plain(list), [{ text: 'FAKE-original' }]);
  assert.deepEqual(laid(list), [{ image: picture, raw: buffer, all: picture.buffer, text: 'ctag_FAKE' }]);
  assert.equal(laid(list)[0].image, picture);
  assert.equal(list[0].text, 'FAKE-original');

  // A big number goes as a text, and a date as what JSON makes of it.
  assert.deepEqual(plain({ n: 12345678901234567890n }), { n: '12345678901234567890' });
  const day = new Date(0);
  assert.equal(laid({ day, text: 'FAKE-original' }).day, day);

  // An object that says itself what it is in JSON.
  class Asset {
    constructor(name) {
      this.name = name;
      this.bytes = picture;
    }
    toJSON() {
      return { name: this.name, size: this.bytes.length };
    }
  }
  const asset = laid({ asset: new Asset('FAKE-original.png') }).asset;
  assert.ok(asset instanceof Asset);
  assert.deepEqual([asset.name, asset.bytes], ['ctag_FAKE.png', picture]);
  class Hidden {
    #text = 'FAKE-original';
    toJSON() {
      return { text: this.#text };
    }
  }
  assert.throws(() => laid(new Hidden()), /could not check/);

  // A field that can only be read, in place: the object around it gets a copy.
  const fixed = { part: { get text() { return 'FAKE-original'; } }, frozen: Object.freeze({ text: 'FAKE-original' }) };
  assert.equal(laid(fixed, true), fixed);
  assert.deepEqual(plain(fixed), { part: { text: 'ctag_FAKE' }, frozen: { text: 'ctag_FAKE' } });

  // Without a way to do it, it counts as not checked.
  assert.throws(() => laid(Object.freeze({ text: 'FAKE-original' }), true), /could not check/);
  const same = Object.freeze({ text: 'FAKE-original' });
  assert.equal(laid(same, true, open), same);
  const changes = { set text(_) {}, get text() { return 'FAKE-original'; } };
  assert.throws(() => laid(changes, true), /could not check/);
});

test('a name that belongs to all objects', () => {
  const own = JSON.parse('{"__proto__":{"text":"FAKE-original"}}');
  assert.deepEqual(plain(laid(own)), JSON.parse('{"__proto__":{"text":"ctag_FAKE"}}'));
  assert.equal(laid(own, true), own);
  // One that comes with the answer only.
  const now = take({ a: 1 }, { a: 1 }, JSON.parse('{"a":1,"__proto__":{"text":"new"}}'), true);
  assert.ok(Object.hasOwn(now, '__proto__'));
  assert.equal({}.text, undefined);
});

test('a note is added where the model reads it', () => {
  assert.equal(noted('out', 'NOTE'), 'out\n\nNOTE');
  assert.deepEqual(noted([{ type: 'text', text: 'out' }], 'NOTE').at(-1), { type: 'text', text: 'NOTE' });
  assert.deepEqual(noted({ output: 'out', title: 't' }, 'NOTE'), { output: 'out\n\nNOTE', title: 't' });
  assert.deepEqual(noted({ output: { cwd: null }, content: [] }, 'NOTE'), { output: { cwd: null }, content: [{ type: 'text', text: 'NOTE' }] });
  // OpenCode 2 keeps the raw output beside what the model reads.
  assert.deepEqual(noted({ output: 'raw', content: [] }, 'NOTE'), { output: 'raw', content: [{ type: 'text', text: 'NOTE' }] });
  for (const other of [undefined, null, 5, { rows: 3 }]) assert.equal(noted(other, 'NOTE'), other);
  const own = { output: 'out' };
  assert.equal(noted(own, undefined), own);
});

// ---- the program ----

test('the program is looked up without the current folder', () => {
  const linux = { PATH: './bin::/opt/a:.:/opt/b' };
  const there = (...files) => (file) => files.includes(file);
  const on = (env, ...files) => find('claimtag', env, 'linux', 'x64', '/home/u', there(...files));
  assert.equal(on(linux, '/opt/a/claimtag', '/opt/b/claimtag'), '/opt/a/claimtag');
  assert.equal(on(linux, '/opt/b/claimtag', '/home/u/.local/bin/claimtag'), '/opt/b/claimtag');
  assert.equal(on(linux, '/home/u/.local/bin/claimtag', '/usr/bin/claimtag'), '/home/u/.local/bin/claimtag');
  assert.equal(on({}, '/opt/homebrew/bin/claimtag'), '/opt/homebrew/bin/claimtag');
  assert.throws(() => on(linux, 'bin/claimtag', './bin/claimtag', 'claimtag', './claimtag'));

  const windows = (env, arch, ...files) => find('claimtag', env, 'win32', arch, 'C:\\Users\\u', there(...files));
  const own = 'C:\\Users\\u\\AppData\\Local\\Programs\\claimtag\\claimtag.exe';
  assert.equal(windows({ Path: 'bin;"C:\\my tools";D:\\x' }, 'x64', 'C:\\my tools\\claimtag.exe'), 'C:\\my tools\\claimtag.exe');
  assert.equal(windows({ PATH: 'C:\\npm' }, 'x64', 'C:\\npm\\node_modules\\claimtag\\vendor\\win32-amd64\\claimtag.exe'), 'C:\\npm\\node_modules\\claimtag\\vendor\\win32-amd64\\claimtag.exe');
  assert.equal(windows({ PATH: 'C:\\npm' }, 'arm64', 'C:\\npm\\node_modules\\claimtag\\vendor\\win32-arm64\\claimtag.exe'), 'C:\\npm\\node_modules\\claimtag\\vendor\\win32-arm64\\claimtag.exe');
  assert.equal(windows({ PATH: '' }, 'x64', own), own);
  assert.equal(windows({ LOCALAPPDATA: 'D:\\local' }, 'x64', 'D:\\local\\Programs\\claimtag\\claimtag.exe'), 'D:\\local\\Programs\\claimtag\\claimtag.exe');
  // A script of npm cannot be started without a shell.
  assert.throws(() => windows({ PATH: 'C:\\npm;.' }, 'x64', 'C:\\npm\\claimtag', 'C:\\npm\\claimtag.cmd', '.\\claimtag.exe', 'claimtag.exe'));

  // A full path is taken as it is.
  assert.equal(find('/opt/claimtag/claimtag', {}, 'linux', 'x64', '/', () => false), '/opt/claimtag/claimtag');
  assert.equal(find('C:\\p f\\claimtag.exe', {}, 'win32', 'x64', 'C:\\', () => false), 'C:\\p f\\claimtag.exe');
});

test('large questions, and a program that does not read its own', async () => {
  const large = { event: 'after', cwd: folder('mask'), output: `${'x'.repeat(8 << 20)} FAKE-original é` };
  const { output } = await run(json(large), 60_000);
  assert.ok(output.length > 8 << 20 && output.endsWith(' ctag_FAKE é'));
  process.env.STANDIN = 'deaf';
  try {
    assert.deepEqual(await run(json(large), 60_000), { note: 'deaf' });
  } finally {
    delete process.env.STANDIN;
  }
});

test('a program that is too slow is stopped', async () => {
  const cwd = folder('slow');
  const begin = Date.now();
  // Long enough for the program to write down who it is.
  while (asked(cwd).length === 0) assert.equal(await run(json({ event: 'before', cwd }), 500), null);
  const { pid } = asked(cwd)[0];
  const over = () => {
    try {
      process.kill(pid, 0);
      return false;
    } catch {
      return true;
    }
  };
  while (!over() && Date.now() - begin < 25_000) await new Promise((resolve) => setTimeout(resolve, 20));
  assert.ok(over(), 'the program is still running');
});

test('a program that hangs is not waited for so long again', async () => {
  const question = { event: 'before', cwd: folder('slow') };
  const { check } = await load('core', true);
  await assert.rejects(check(question, 100, () => {}));
  const begin = Date.now();
  await assert.rejects(check(question, 60_000, () => {}));
  assert.ok(Date.now() - begin < 40_000);
});

test('a question that JSON cannot carry', async () => {
  const circle = { text: 'FAKE-original' };
  circle.circle = circle;
  const question = { event: 'before', cwd: folder('mask'), input: circle };
  await assert.rejects(check(question, 60_000, () => {}), /could not check this, so it was stopped/);
  assert.equal(await open.check(question, 60_000, () => {}), question);
});
