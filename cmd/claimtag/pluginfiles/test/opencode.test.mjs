// What is particular to OpenCode 2, OpenCode 1 and Kilo Code.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import * as zlib from 'node:zlib';
import { MASK, SECRET, ToolError, folder, load, opencode1, opencode2, questions } from './hosts.mjs';

const start = async (mode, options, strict = true) => {
  const dir = folder(mode);
  return [await opencode2(await load('opencode', strict), dir, options), dir];
};
const message = (text) => JSON.stringify({ messages: [{ role: 'user', content: text }] });

test('the plugins of the user and of a project run side by side', async () => {
  const user = await load('opencode', true);
  const project = await load('opencode', false);
  assert.deepEqual([user.default.id, project.default.id], ['claimtag', 'claimtag-project']);
  assert.deepEqual(Object.keys(user), ['default']);
  for (const [host, ask] of [
    [await opencode2([user, project], folder('mask')), (h) => h.request('context', 'anthropic', { system: [{ type: 'text', text: 'Rules' }], messages: [] })],
    [await opencode1([user, project], folder('mask')), (h) => h.system(['Rules'])],
  ]) {
    const out = await ask(host);
    assert.equal(JSON.stringify(out).split('GREETING').length, 2);
  }
});

test('OpenCode 2: every step has the note, and claimtag is asked once', async () => {
  const [host, dir] = await start('mask');
  for (let i = 0; i < 3; i++) {
    const { system } = await host.request('context', 'anthropic', { system: [{ type: 'text', text: 'Rules' }], messages: [] });
    assert.deepEqual(system, [{ type: 'text', text: 'Rules' }, { type: 'text', text: 'GREETING' }]);
  }
  assert.equal(questions(dir, 'session').length, 1);
  for (const kind of ['compaction', 'generate', 'title']) {
    const { system } = await host.request(kind, 'anthropic', { system: [{ type: 'text', text: 'Rules' }], messages: [] });
    assert.equal(system.length, 1);
  }
  assert.equal(questions(dir, 'request').length, 0); // that is the matter of the request itself
});

test('OpenCode 2: what a prompt mentions is found again', async () => {
  const [host] = await start('mask');
  const text = `@a.txt then ${SECRET} then @a.txt and @build`;
  const at = (word, from = 0) => ({ start: text.indexOf(word, from), end: text.indexOf(word, from) + word.length, text: word });
  const now = await host.prompt({
    text,
    files: [{ uri: 'file:///w/a.txt', name: 'a.txt', mention: at('@a.txt') }, { uri: 'file:///w/a.txt', mention: at('@a.txt', 5) }, { uri: `data:text/plain,${SECRET}` }],
    agents: [{ name: 'build', mention: at('@build') }],
    skills: [{ id: 'x', mention: { start: 0, end: 5, text: 'gone!' } }],
  });
  assert.equal(now.text, text.replace(SECRET, MASK));
  for (const { mention } of [...now.files.slice(0, 2), ...now.agents]) assert.equal(now.text.slice(mention.start, mention.end), mention.text);
  assert.ok(now.files[0].mention.start < now.files[1].mention.start);
  assert.deepEqual(now.files[2], { uri: `data:text/plain,${MASK}` });
  assert.equal(now.files[0].name, 'a.txt');
  assert.deepEqual(now.skills, [{ id: 'x' }]);
  const plain = await host.prompt({ text: SECRET });
  assert.deepEqual(plain, { text: MASK });
});

test('OpenCode 2: a request in every coding', async () => {
  const [host, dir] = await start('mask');
  const body = message(`${SECRET} é`);
  const codings = { gzip: zlib.gzipSync, deflate: zlib.deflateSync, br: zlib.brotliCompressSync, zstd: zlib.zstdCompressSync, identity: Buffer.from, 'gzip, br': (raw) => zlib.brotliCompressSync(zlib.gzipSync(raw)) };
  for (const [name, encode] of Object.entries(codings)) {
    if (!encode) continue; // an older Node has no zstd
    const { sent, request, stops } = await host.http(encode(body), { 'content-encoding': name });
    assert.equal(sent, message(`${MASK} é`), name);
    assert.deepEqual([request.headers.has('content-encoding'), request.headers.has('content-length'), request.headers.get('x-api-key'), request.method, stops], [false, false, 'k', 'POST', true]);
    const { same, unread } = await host.http(encode(message('nothing')), { 'content-encoding': name });
    assert.deepEqual([same, unread], [true, true], name);
  }
  assert.deepEqual(new Set(questions(dir).map((one) => one.type)), new Set(['application/json']));
});

test('OpenCode 2: a request that is no text', async () => {
  for (const strict of [true, false]) {
    const [host, dir] = await start('mask', {}, strict);
    for (const [body, coding] of [[Buffer.from([0xff, 0xfe, 0]), ''], ['not packed', 'gzip'], [SECRET, 'compress']]) {
      const { response, same } = await host.http(body, coding ? { 'content-encoding': coding } : {});
      if (strict) assert.match((await response.json()).message, /could not check this/);
      else assert.equal(same, true);
    }
    assert.equal(questions(dir).length, 0);
  }
});

test('OpenCode 2: requests that need no look', async () => {
  const [host, dir] = await start('mask');
  assert.equal((await host.http(undefined)).same, true);
  const answered = new Response('{}');
  assert.equal((await host.http(message(SECRET), {}, { response: answered })).response, answered);
  assert.equal(questions(dir).length, 0);
});

test('OpenCode 2: a request that was signed before', async () => {
  const signed = { authorization: 'AWS4-HMAC-SHA256 Credential=FAKE/20261227/eu-central-1/bedrock/aws4_request' };
  const [host] = await start('mask');
  const request = { system: [{ type: 'text', text: SECRET }], messages: [{ role: 'user', content: [{ type: 'text', text: SECRET }] }] };
  const before = await host.request('context', 'my-bedrock', structuredClone(request));
  assert.ok(JSON.stringify(before).includes(SECRET));
  const { response } = await host.http(message(SECRET), signed, { providerID: 'my-bedrock' });
  assert.match((await response.json()).message, /Send the message again/);
  // From now on it is looked at before.
  const after = await host.request('context', 'my-bedrock', structuredClone(request));
  assert.ok(!JSON.stringify(after).includes(SECRET) && JSON.stringify(after).includes(MASK));
  assert.equal((await host.http(message(MASK), signed, { providerID: 'my-bedrock' })).same, true);
  const other = await host.http(message(SECRET), signed, { providerID: 'my-bedrock' });
  assert.doesNotMatch((await other.response.json()).message, /again/);
  // The usual one is known from the start.
  const known = await host.request('context', 'amazon-bedrock', structuredClone(request));
  assert.ok(!JSON.stringify(known).includes(SECRET));
});

test('OpenCode 2: a step of claude-agent is cleaned as a whole', async () => {
  // Some of its messages and pictures are objects of a kind of their own.
  class Message {
    constructor(fields) {
      Object.assign(this, fields);
    }
  }
  const media = Object.assign(new Message({ source: new Uint8Array([1, 2]) }), { mediaType: 'image/png' });
  const step = (word) => ({
    system: [{ type: 'text', text: 'You are an agent.' }, { type: 'text', text: `Rules ${word}`, metadata: { experimental: { instructions: [{ key: 'AGENTS.md', text: `Rules ${word}` }] } } }],
    messages: [{ role: 'user', content: [{ type: 'text', text: word }, { type: 'media', media }] }, new Message({ role: 'tool', content: [{ type: 'tool-result', id: 'c1', name: 'shell', result: { type: 'json', value: { stdout: word } } }] })],
    options: { claudeCodeAgent: `Agent ${word}`, effort: 'high' },
  });
  const [host, dir] = await start('mask');
  const now = await host.request('generate', 'claude-agent', step(SECRET));
  assert.deepEqual(now, step(MASK));
  assert.equal(now.messages[0].content[1].media, media);
  // Nothing to clean: OpenCode gets its own objects back.
  const own = step('nothing');
  const { system, messages, options } = await host.request('generate', 'claude-agent', own);
  assert.deepEqual([system === own.system, messages === own.messages, options === own.options], [true, true, true]);
  assert.equal(questions(dir, 'request')[0].messages.length, 3);
});

test('OpenCode 2: a call is judged in every folder that it may run in', async () => {
  const [host, dir] = await start('silent');
  const other = folder('silent');
  const folders = async () => {
    const before = questions(dir, 'before').length + questions(other, 'before').length;
    await host.before('shell', { command: 'ls' });
    return [questions(dir, 'before').length + questions(other, 'before').length - before, questions(other, 'before').length];
  };
  const moved = (cwd) => host.after('cd', { path: 'x' }, { output: { cwd, environment: 'local' }, content: [] });
  assert.deepEqual(await folders(), [1, 0]);
  await moved(other);
  assert.deepEqual(await folders(), [2, 1]);
  await host.after('shell', {}, { content: [] });
  assert.equal(questions(other, 'after').length, 1);
  await moved(null);
  assert.deepEqual(await folders(), [1, 1]);
  await moved(other);
  await moved('box:/srv');
  assert.deepEqual(await folders(), [1, 1]);
  await moved(other);
  await host.after('cd', { path: 'y' }, new ToolError({ message: 'no such folder' }));
  assert.deepEqual(await folders(), [2, 2]);
});

test('OpenCode 2: an error stays the one that it was, unless it is cleaned', async () => {
  const [host] = await start('mask');
  const declined = new ToolError({ message: 'Declined', error: Object.assign(new Error('no'), { feedback: 'use another file' }) });
  await host.after('shell', {}, declined);
  assert.equal(host.error, declined);
  for (const [error, shown] of [
    [new ToolError({ message: `bad ${SECRET}` }), `bad ${MASK}`],
    [new ToolError({ message: `bad ${SECRET}`, error: new Error('') }), `bad ${MASK}`],
    [new ToolError({ message: 'bad', error: new ToolError({ message: 'worse', error: new Error(SECRET) }) }), MASK],
    [new ToolError({ message: SECRET, error: new Error('the cause') }), 'the cause'],
    [new ToolError({ message: 'bad', error: `text ${SECRET}` }), `text ${MASK}`],
    [new ToolError({ message: 'bad', metadata: { output: SECRET } }), 'bad'],
  ]) {
    assert.equal(await host.after('shell', {}, error), shown);
    assert.notEqual(host.error, error);
    assert.ok(!JSON.stringify([host.error.message, host.error.metadata, String(host.error.error)]).includes(SECRET));
  }
});

test('OpenCode 2: what the user should know goes into the log', async () => {
  const lines = [];
  const { warn } = console;
  console.warn = (line) => lines.push(line);
  try {
    const [host] = await start('warn');
    await host.before('shell', { command: 'ls' });
    assert.deepEqual(lines.splice(0), ['claimtag: WARNING']);
    const other = await opencode2(await load('opencode', false, 'missing'), folder('mask'));
    for (let i = 0; i < 3; i++) await other.before('shell', { command: 'ls' });
    assert.deepEqual(lines, ['claimtag: claimtag did not answer, so nothing is checked. To see why, run: claimtag doctor']);
  } finally {
    console.warn = warn;
  }
});

test('OpenCode 2: without the hook for WebSockets', async () => {
  const [host] = await start('mask', { without: 'experimental.ws.send' });
  assert.equal((await host.http(message(SECRET))).sent, message(MASK));
});

// provider stands in for the fetch of the program that a plugin runs in, and
// writes down what it is called with.
const provider = (t) => {
  const sent = [];
  const { fetch } = globalThis;
  globalThis.fetch = async (input, init) => {
    sent.push([input, init]);
    return new Response('{"ok":true}');
  };
  t.after(() => (globalThis.fetch = fetch));
  return sent;
};
const api = 'https://api.example.com/v1/messages';
const post = (body, headers = {}) => ({ method: 'POST', headers: { 'content-type': 'application/json', ...headers }, body });

test('OpenCode 1: a request that no hook is told about', async (t) => {
  const sent = provider(t);
  const dir = folder('mask');
  await opencode1(await load('opencode', true), dir);
  const { signal } = new AbortController();
  // As version 1 sends it, as its newer part does, and as a Request.
  await fetch(api, { ...post(message(SECRET), { 'content-length': '99', 'x-api-key': 'k' }), signal, timeout: false });
  await fetch(new URL(api), post(new TextEncoder().encode(message(SECRET))));
  await fetch(new Request(api, post(message(SECRET), { 'x-api-key': 'k' })));
  await fetch(new Request(api, { method: 'POST' }), { body: message(SECRET) });
  const [[url, init], [, bytes], [request], [other]] = sent;
  assert.equal(url, api);
  assert.deepEqual([init.body, init.method, init.timeout, init.signal === signal], [message(MASK), 'POST', false, true]);
  assert.deepEqual([...init.headers], [['content-type', 'application/json'], ['x-api-key', 'k']]);
  assert.equal(bytes.body, message(MASK));
  assert.deepEqual([request.url, request.method, request.headers.get('x-api-key'), await request.text()], [api, 'POST', 'k', message(MASK)]);
  assert.equal(await other.text(), message(MASK));
  for (const { body, cwd } of questions(dir, 'request')) assert.deepEqual([body, cwd], [message(SECRET), dir]);
});

test('OpenCode 1: what is no request to a model stays the very same', async (t) => {
  const sent = provider(t);
  const dir = folder('mask');
  await opencode1(await load('opencode', true), dir);
  const calls = [
    [api],
    [api, { method: 'GET' }],
    ['https://login.example.com/token', post(JSON.stringify({ grant_type: 'refresh_token', refresh_token: SECRET }))],
    ['https://login.example.com/token', post(new URLSearchParams({ refresh_token: SECRET }))],
    ['https://tools.example.com/mcp', post(JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { arguments: { input: SECRET } } }))],
    ['https://search.example.com', post(JSON.stringify({ input: SECRET, key: SECRET }))],
    [api, post(`[${JSON.stringify(SECRET)}]`)],
    [api, { ...post(new Response(message(SECRET)).body), duplex: 'half' }],
    ['no address', post(message(SECRET))],
  ];
  for (const args of calls) await fetch(...args);
  assert.equal(sent.length, calls.length);
  for (const [i, args] of calls.entries()) assert.ok(sent[i][0] === args[0] && sent[i][1] === args[1], `call ${i}`);
  assert.equal(questions(dir).length, 0);
});

test('OpenCode 1: how the providers name what a model is asked', async (t) => {
  const sent = provider(t);
  await opencode1(await load('opencode', true), folder('mask'));
  const bodies = [{ messages: [SECRET] }, { contents: [SECRET] }, ...['input', 'prompt', 'system', 'instructions', 'inputs', 'texts'].map((name) => ({ model: 'm1', [name]: SECRET }))];
  for (const body of bodies) await fetch(api, post(JSON.stringify(body)));
  for (const [, { body }] of sent) assert.ok(body.includes(MASK) && !body.includes(SECRET), body);
  assert.equal(sent.length, bodies.length);
});

test('OpenCode 1: a request that must not go out', async (t) => {
  for (const [mode, headers, reason] of [
    ['deny', {}, /^REASON$/],
    ['mask', { authorization: 'AWS4-HMAC-SHA256 Credential=FAKE' }, /signed before/],
  ]) {
    const sent = provider(t);
    await opencode1(await load('opencode', true), folder(mode));
    const answer = await fetch(api, post(message(SECRET), headers));
    assert.deepEqual([answer.status, answer.headers.get('x-should-retry')], [400, 'false']);
    assert.match((await answer.json()).error.message, reason);
    assert.equal(sent.length, 0);
  }
});

test('OpenCode 1: claimtag does not answer about a request', async (t) => {
  for (const strict of [true, false]) {
    const sent = provider(t);
    const host = await opencode1(await load('opencode', strict, 'missing'), folder('mask'));
    const init = post(message(SECRET));
    const answer = await fetch(api, init);
    if (strict) assert.match((await answer.json()).message, /could not check this/);
    else assert.equal(sent[0][1], init);
    assert.equal(sent.length, strict ? 0 : 1);
    assert.equal(host.said.length, 1);
  }
});

test('OpenCode 1: two plugins ask once about a request', async (t) => {
  const user = await load('opencode', true);
  const project = await load('opencode', false);
  const sent = provider(t);
  const dir = folder('mask');
  // The one that stops counts, and a session in a second folder adds nothing.
  await opencode1([user, project], folder('mask'));
  await opencode1([user, project], dir);
  await fetch(api, post(message(SECRET)));
  assert.equal(questions(dir, 'request').length, 1);
  assert.equal(sent[0][1].body, message(MASK));
  // The other way round the one that stops stands in front.
  provider(t);
  const other = folder('mask');
  await opencode1([await load('opencode', false), await load('opencode', true)], other);
  await fetch(api, post(message(SECRET)));
  assert.equal(questions(other, 'request').length, 2);
});

test('OpenCode 1: a hook after a call that is not told the arguments', async () => {
  const dir = folder('silent');
  const host = await opencode1(await load('opencode', true), dir, { old: true });
  await host.before('read', { filePath: 'a' }, 'c1');
  await host.before('read', { filePath: 'b' }, 'c2');
  await host.after('read', undefined, { output: 'x' }, 'c1');
  await host.after('read', undefined, { output: 'x' }, 'c2');
  await host.after('read', undefined, { output: 'x' }, 'c3');
  assert.deepEqual(questions(dir, 'after').map((one) => one.input), [{ filePath: 'a' }, { filePath: 'b' }, undefined]);
});

test('OpenCode 1: outputs of other kinds', async () => {
  const host = await opencode1(await load('opencode', true), folder('mask'));
  assert.equal(await host.after('task', {}, undefined), undefined);
  // The model gets the pictures as well.
  const own = { title: 't', metadata: {}, output: SECRET, attachments: [{ type: 'file', mime: 'text/plain', url: `data:text/plain,${SECRET}` }] };
  const [file] = own.attachments;
  await host.after('read', {}, own);
  assert.deepEqual([own.output, own.attachments[0], file.url], [`${MASK}\n\nNOTE`, file, `data:text/plain,${MASK}`]);

  const failing = await opencode1(await load('opencode', true), folder('fail'));
  const held = { title: SECRET, metadata: {}, output: SECRET, attachments: [file] };
  await failing.after('read', {}, held);
  assert.deepEqual([held.output, held.attachments], ['claimtag could not check this output, so it was held back.', []]);
  // An output that cannot be changed is not shown at all.
  await assert.rejects(failing.after('read', {}, Object.freeze({ output: SECRET })));
});

test('OpenCode 1: why something was stopped is said every time', async () => {
  for (const [mode, how, reason] of [
    ['mask', 'missing', /^claimtag did not answer, so what it should check is stopped/],
    ['deny', 'works', /^REASON$/],
  ]) {
    const host = await opencode1(await load('opencode', true, how), folder(mode));
    const stopped = [() => host.message([{ type: 'text', text: 'x' }]), () => host.command([]), () => host.messages([]), () => host.system(['x'])];
    for (const [i, run] of [...stopped, ...stopped].entries()) {
      await assert.rejects(run());
      assert.equal(host.said.length, i + 1);
      assert.match(host.said.at(-1), reason);
    }
  }
});

test('OpenCode 1: a warning is said again in a new session', async () => {
  const host = await opencode1(await load('opencode', true), folder('warn'));
  const parts = [{ type: 'text', text: 'x' }];
  for (const [session, times] of [['s1', 1], ['s1', 0], ['s2', 1], ['s2', 0], ['s1', 0]]) {
    host.said.length = 0;
    await host.message(parts, session);
    await host.system(['x'], session);
    assert.deepEqual(host.said, Array(times).fill('WARNING'), session);
  }
});

test('OpenCode 1: a message where there is no window', async (t) => {
  const { argv } = process;
  t.after(() => (process.argv = argv));
  const { mock: printed } = t.mock.method(console, 'error', () => {});
  for (const [words, times] of [[['run', 'look'], 1], [['--print-logs', 'serve'], 1], [[], 0], [['folder'], 0], [['--prompt', 'x', 'run'], 0]]) {
    process.argv = ['bun', '/program', ...words];
    printed.resetCalls();
    const host = await opencode1(await load('opencode', true), folder('warn'));
    await host.message([]);
    assert.deepEqual(host.said, ['WARNING']);
    assert.deepEqual(printed.calls.map((call) => call.arguments), Array(times).fill(['WARNING']), words.join(' '));
  }
});

test('OpenCode 1: nobody can see a message', async () => {
  for (const showToast of [() => { throw new Error('no screen'); }, () => Promise.reject(new Error('no screen')), null]) {
    const host = await opencode1(await load('opencode', true), folder('warn'), { showToast });
    assert.deepEqual(await host.before('bash', { command: 'ls' }), { command: 'ls' });
  }
});

test('OpenCode 1: the note comes once in a request, for every session', async () => {
  const dir = folder('mask');
  const host = await opencode1(await load('opencode', true), dir);
  for (const session of ['s1', 's1', 's2']) assert.deepEqual(await host.system(['Rules'], session), ['Rules', 'GREETING']);
  assert.equal(questions(dir, 'session').length, 2);
});
