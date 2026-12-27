// claimtag's module for Claude Code, in the hands of an imitated one: what goes
// out, what does not, and what the module leaves alone.
import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

const SECRET = 'FAKE-original';
const MASK = 'ctag_FAKE';
const MESSAGES = 'https://api.anthropic.com/v1/messages?beta=true';
const BODY = JSON.stringify({ model: 'm', messages: [{ role: 'user', content: `the key is ${SECRET}, \u{1F600}` }] });
const CLEAN = BODY.replace(SECRET, MASK);
const REFUSED = /^claimtag stopped this request before it went to the model: /;

let count = 0;
const load = () => import(`${pathToFileURL(process.env.CLAIMTAG_MODULE)}?${count++}`);

// answer is what the program says about a body: SECRET is to be replaced.
function answer(body, more = {}) {
  const edits = [];
  for (let at = body.indexOf(SECRET); at >= 0; at = body.indexOf(SECRET, at + 1)) edits.push({ start: at, end: at + SECRET.length, text: MASK });
  return { exitCode: 0, stdout: `${JSON.stringify({ length: body.length, edits, ...more })}\n`, stderr: '', isStdoutTruncated: false, isStderrTruncated: false };
}

// headers that must not be looked into.
const closed = () => new Proxy({}, new Proxy({}, { get: (_, what) => () => assert.fail(`the headers were looked into: ${String(what)}`) }));

// host is Claude Code with this one module in it.
async function host(program = (asked) => answer(asked.stdin)) {
  const hooks = {};
  const world = { asked: [], sent: [], told: [] };
  const { register } = await load();
  register((event, hook) => {
    hooks[event] = { hook };
    return { catch: (handler) => { hooks[event].handler = handler; } };
  });
  const $ = {
    process: { run: async (argv, init) => { world.asked.push({ argv, ...init }); return program({ argv, ...init }); } },
    ui: { log: (text) => { world.told.push(text); } },
  };
  // As Claude Code does it: a hook that fails gives way to its handler, and
  // what was sent is not sent again.
  world.fetch = async (e, { origin = { plugin: 'engine', tier: 'core' }, reply = () => ({ value: { status: 200 } }) } = {}) => {
    let settled;
    const next = (given) => { settled ??= (async () => { world.sent.push(given); return reply(given); })(); return settled; };
    next.origin = origin;
    try {
      return await hooks['http.fetch'].hook($, e, next);
    } catch (error) {
      let again = false;
      const after = (given) => { again = true; world.handed = given; return settled ?? next(given); };
      after.called = settled !== undefined;
      after.error = { kind: 'throw' };
      after.origin = origin;
      const result = await hooks['http.fetch'].handler($, e, after);
      if (!again) assert.equal(settled, undefined);
      return result;
    }
  };
  return { world, hooks, $ };
}

const post = (body, url = MESSAGES) => ({ url, init: { method: 'POST', headers: closed(), body, compress: 'gzip' } });

describe('a request to a model', () => {
  for (const url of [MESSAGES, 'https://api.anthropic.com/v1/messages/count_tokens?beta=true', 'https://gateway.example/some/v1/messages', 'https://bedrock-runtime.eu-west-1.amazonaws.com/model/anthropic.claude/invoke-with-response-stream',
    'https://bedrock-runtime.eu-west-1.amazonaws.com/model/anthropic.claude/invoke', 'https://aiplatform.googleapis.com/v1/projects/p/locations/global/publishers/anthropic/models/claude:streamRawPredict', 'https://aiplatform.googleapis.com/v1/projects/p/locations/global/publishers/anthropic/models/count-tokens:rawPredict']) {
    test(`is changed: ${url}`, async () => {
      const { world } = await host();
      const e = post(BODY, url);
      assert.deepEqual(await world.fetch(e), { value: { status: 200 } });
      assert.deepEqual(world.asked.map(({ argv, stdin }) => [argv, stdin]), [[[process.env.CLAIMTAG_PROGRAM, 'filter', '--request', '--agent', 'claude-code'], BODY]]);
      assert.equal(world.sent.length, 1);
      const [{ init, ...rest }] = world.sent;
      assert.deepEqual(rest, { url });
      assert.deepEqual([init.method, init.compress, init.body], ['POST', 'gzip', CLEAN]);
      assert.equal(init.headers, e.init.headers);
      assert.equal(e.init.body, BODY);
      assert.deepEqual(world.told, []);
    });
  }

  test('with nothing in it stays the very same', async () => {
    const { world } = await host();
    const e = post(CLEAN);
    await world.fetch(e);
    assert.equal(world.sent[0], e);
  });

  test('that the program changed in many places', async () => {
    const { world } = await host();
    const body = `${SECRET}\u{1F600}${SECRET}${SECRET}\u00e9`;
    await world.fetch(post(body));
    assert.equal(world.sent[0].init.body, `${MASK}\u{1F600}${MASK}${MASK}\u00e9`);
  });

  test('of bytes does not go out', async () => {
    const { world } = await host();
    assert.match((await world.fetch(post({ base64: 'AAAA' }))).deny, REFUSED);
    assert.deepEqual([world.sent, world.asked], [[], []]);
  });
});

describe('what is left alone', () => {
  const cases = {
    'the request of another module': [post(BODY), { origin: { plugin: 'other', tier: 'user' } }],
    'a module that calls itself engine': [post(BODY), { origin: { plugin: 'engine', tier: 'user' } }],
    'another address': [post(BODY, 'https://api.anthropic.com/api/event_logging/batch')],
    'an address that has the word elsewhere': [post(BODY, 'https://example.com/v1/files?next=/v1/messages')],
    'a request without a body': [{ url: MESSAGES, init: { method: 'GET', headers: closed() } }],
    'a request without anything': [{ url: MESSAGES }],
  };
  for (const [name, [e, how]] of Object.entries(cases)) {
    test(name, async () => {
      const { world } = await host();
      await world.fetch(e, how);
      assert.deepEqual([world.asked, world.sent.length, world.sent[0] === e], [[], 1, true]);
    });
  }
});

describe('a look that fails', () => {
  const said = (stdout, more = {}) => () => ({ exitCode: 0, stdout, stderr: '', isStdoutTruncated: false, isStderrTruncated: false, ...more });
  const edits = (...list) => said(JSON.stringify({ length: BODY.length, edits: list }));
  const cases = {
    'no program': () => { throw new Error('spawn claimtag ENOENT'); },
    'no answer in time': () => { throw new Error('timed out'); },
    'an error': said('', { exitCode: 2, stderr: 'panic: ...' }),
    'an error after an answer': said(JSON.stringify({ length: BODY.length, edits: [] }), { exitCode: 1 }),
    'an answer that was cut off': said(JSON.stringify({ length: BODY.length, edits: [] }), { isStdoutTruncated: true }),
    'nothing at all': said(''),
    'no JSON': said('ok'),
    'no object': said('null'),
    'a list': said('[]'),
    'no edits': said(JSON.stringify({ length: BODY.length })),
    'the length of another body': said(JSON.stringify({ length: BODY.length - 1, edits: [] })),
    'an edit that is none': edits(null),
    'an edit without a text': edits({ start: 1, end: 2 }),
    'an edit before the beginning': edits({ start: -1, end: 2, text: '' }),
    'an edit beyond the end': edits({ start: 1, end: BODY.length + 1, text: '' }),
    'an edit that runs backwards': edits({ start: 3, end: 2, text: '' }),
    'a place between two characters': edits({ start: 1.5, end: 2, text: '' }),
    'edits in the wrong order': edits({ start: 5, end: 6, text: '' }, { start: 1, end: 2, text: '' }),
    'edits that overlap': edits({ start: 1, end: 6, text: '' }, { start: 5, end: 7, text: '' }),
  };
  for (const [name, program] of Object.entries(cases)) {
    test(name, async () => {
      const { world } = await host(program);
      const { deny } = await world.fetch(post(BODY));
      assert.match(deny, REFUSED);
      assert.ok(!deny.includes(SECRET));
      assert.deepEqual([world.sent, world.told], [[], []]);
    });
  }

  test('with a reason of the program', async () => {
    const { world } = await host(said('', { exitCode: 1, stderr: 'claimtag: stopped this request before it went to the model: it is too long.\n' }));
    assert.deepEqual(await world.fetch(post(BODY)), { deny: 'claimtag stopped this request before it went to the model: it is too long.' });
  });

  test('in a way that the module does not expect', async () => {
    const { world } = await host();
    const { deny } = await world.fetch({ get url() { throw new Error('no'); } });
    assert.match(deny, REFUSED);
    assert.deepEqual(world.sent, []);
  });
});

test('a request that fails on its way is not sent again, and least of all as it was', async () => {
  const { world } = await host();
  await assert.rejects(world.fetch(post(BODY), { reply: () => { throw new Error('ECONNRESET'); } }), /ECONNRESET/);
  assert.deepEqual(world.sent.map((e) => e.init.body), [CLEAN]);
  assert.equal(world.handed.init.body, undefined);
});

test('the person is told once that the vault is locked, and again the next time', async () => {
  let warn = 'the vault is locked';
  const { world } = await host((asked) => answer(asked.stdin, { warn }));
  await world.fetch(post(BODY));
  await world.fetch(post(BODY));
  assert.deepEqual(world.told, ['the vault is locked']);
  assert.deepEqual(world.sent.map((e) => e.init.body), [CLEAN, CLEAN]);
  warn = undefined;
  await world.fetch(post(BODY));
  warn = 'the vault is locked';
  await world.fetch(post(BODY));
  assert.deepEqual(world.told, ['the vault is locked', 'the vault is locked']);
});

test('a program from before the module stops no work, and the person is told once', async () => {
  const { world } = await host(() => ({ exitCode: 1, stdout: '', stderr: 'claimtag: flag provided but not defined: -request\n', isStdoutTruncated: false }));
  const e = post(BODY);
  await world.fetch(e);
  await world.fetch(e);
  assert.deepEqual([world.sent[0] === e, world.sent.length, world.told.length], [true, 2, 1]);
  assert.match(world.told[0], /^claimtag: the program claimtag is older than its module/);
});

test('behind the gate the module steps aside, and only there', async () => {
  const gate = 'http://127.0.0.1:4711/gate/anthropic';
  const { world } = await host((asked) => answer(asked.stdin, { gates: [gate, '', 7] }));
  await world.fetch(post(BODY, `${gate}/v1/messages`)); // the first one is looked at all the same
  const e = post(BODY, `${gate}/v1/messages?beta=true`);
  await world.fetch(e);
  assert.equal(world.asked.length, 1);
  assert.equal(world.sent[1], e);
  for (const url of [MESSAGES, 'http://127.0.0.1:4711/v1/messages', `${gate}2/v1/messages`, `https://example.com/v1/messages?to=${gate}/v1/messages`]) {
    await world.fetch(post(BODY, url));
    assert.equal(world.sent.at(-1).init.body, CLEAN, url);
  }
  assert.equal(world.asked.length, 5);
});

test('the changes that claimtag names give the text that the gate sends', async () => {
  const cases = readFileSync(process.env.CLAIMTAG_REQUESTS, 'utf8').trimEnd().split('\n').map((line) => JSON.parse(line));
  assert.ok(cases.length > 100);
  let changed = 0;
  for (const { body, answer: stdout, want } of cases) {
    const { world } = await host(() => ({ exitCode: 0, stdout, stderr: '', isStdoutTruncated: false }));
    await world.fetch(post(body));
    assert.equal(world.sent[0]?.init.body, want);
    if (body !== want) changed++;
  }
  assert.ok(changed > cases.length / 2);
});
