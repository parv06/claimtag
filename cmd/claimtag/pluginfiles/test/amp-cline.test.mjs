// What is particular to Amp and to Cline.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { MASK, SECRET, amp, cline, clineJSON, folder, load, questions } from './hosts.mjs';

// ---- Amp ----

test('Amp: the description is a short text that stands in the file', async () => {
  const { description, ...others } = await load('amp', true);
  assert.ok(description.length > 20 && description.length <= 300);
  assert.deepEqual(Object.keys(others), ['default']);
});

test('Amp: the note comes once in a thread', async () => {
  const dir = folder('empty');
  const host = amp(await load('amp', true), dir);
  assert.deepEqual(await host.start('hello', 'T-1'), { started: true, added: 'GREETING' });
  assert.deepEqual(await host.start('more', 'T-1'), { started: true, added: undefined });
  assert.deepEqual(await host.start('hello', 'T-2'), { started: true, added: 'GREETING' });
  assert.deepEqual(questions(dir, 'prompt')[0], { event: 'prompt', cwd: dir, text: 'hello', files: [] });
});

test('Amp: a message that was stopped stops the next one, too', async () => {
  const dir = folder('judge');
  const host = amp(await load('amp', true), dir);
  assert.equal((await host.start('hello', 'T-1', 'm0')).started, true);
  assert.equal((await host.start(`use ${SECRET}`, 'T-1', 'm1')).started, false);
  assert.ok(host.said.some((line) => /REASON.*edit it, or start a new thread/.test(line)));
  // Amp hands out twenty messages at a time, so it is not among the first ones.
  // What the model and Amp itself wrote is not asked about.
  host.threads.get('T-1').push(...Array.from({ length: 45 }, (_, i) => ({ role: i % 2 ? 'info' : 'assistant', id: `i${i}`, content: [{ type: 'text', text: SECRET }] })));
  assert.equal((await host.start('go on', 'T-1', 'm2')).started, false);
  assert.equal(questions(dir, 'prompt').at(-1).text, `go on\n\nuse ${SECRET}\n\nhello`);
  // Another thread has nothing to do with it.
  assert.equal((await host.start('hello', 'T-2')).started, true);
  // Amp was started anew.
  const again = amp(await load('amp', true), dir);
  again.threads.set('T-1', host.threads.get('T-1'));
  assert.equal((await again.start('go on', 'T-1', 'm3')).started, false);
  // Edited, it is no longer in the way.
  host.threads.get('T-1').find((one) => one.id === 'm1').content[0].text = 'use the mask';
  assert.equal((await host.start('go on', 'T-1', 'm4')).started, true);
  assert.equal((await host.start('and on', 'T-1', 'm5')).started, true);
  assert.equal(questions(dir, 'prompt').at(-1).text, 'and on');
});

test('Amp: when the thread cannot be read or stopped', async () => {
  const blind = amp(await load('amp', true), folder('judge'), { reads: false });
  assert.equal((await blind.start('hello', 'T-1')).started, true);
  assert.equal((await blind.start(SECRET, 'T-1')).started, false);
  assert.equal((await blind.start('go on', 'T-1')).started, false);
  assert.ok(blind.said.some((line) => line.includes('cannot see whether it is still there')));
  const deaf = amp(await load('amp', true), folder('deny'), { cancels: false, ui: false });
  assert.equal((await deaf.start(SECRET)).started, true);
  assert.ok(deaf.said.some((line) => line.includes('the model may have it')));
});

test('Amp: calls that end otherwise', async () => {
  const dir = folder('mask');
  const host = amp(await load('amp', true), dir);
  assert.deepEqual(await host.after('Read', {}, { status: 'cancelled' }), { status: 'cancelled' });
  assert.equal(questions(dir).length, 0);
  assert.deepEqual(await host.after('Read', {}, { status: 'cancelled', error: SECRET }), { status: 'cancelled', error: MASK });
  assert.deepEqual(await host.after('Read', {}, { output: 'nothing' }), { status: 'done', output: 'nothing' });
  const failing = amp(await load('amp', true), folder('fail'));
  const { status, output } = await failing.after('Read', {}, { output: SECRET });
  assert.deepEqual([status, output], ['error', 'claimtag could not check this output, so it was held back.']);
  // Amp without a folder that is open.
  const without = amp(await load('amp', false, 'missing'), null);
  assert.deepEqual(await without.before('Read', { path: 'a' }), { path: 'a' });
});

// ---- Cline ----

test('Cline: the plugins of the user and of a project have names of their own', async () => {
  assert.deepEqual([(await load('cline', true)).default.name, (await load('cline', false)).default.name], ['claimtag', 'claimtag-project']);
});

test('Cline: the note comes once', async () => {
  const host = await cline(await load('cline', true), folder('mask'));
  assert.deepEqual(await host.start(), { appendContext: 'GREETING' });
  assert.equal(await host.start(), undefined);
});

test('Cline: the person is told once', async () => {
  const messages = [{ role: 'user', content: SECRET }];
  const silent = (then) => `claimtag did not answer, so ${then}. To see why, run: claimtag doctor`;
  const turn = async (host) => {
    await host.start();
    const model = await host.model({ messages }).catch((error) => error.message);
    await host.end();
    return model;
  };
  for (const [strict, mode, shown, first] of [
    [true, 'fail', silent('what it should check is stopped'), 'claimtag could not check this, so it was stopped.'],
    [false, 'fail', silent('nothing is checked'), messages],
    [true, 'deny', 'REASON', 'REASON'],
    [false, 'deny', 'REASON', 'REASON'],
    [false, 'warn', 'WARNING', messages],
    [true, 'mask', undefined, [{ role: 'user', content: MASK }]],
  ]) {
    const host = await cline(await load('cline', strict), folder(mode));
    for (let i = 0; i < 7; i++) assert.deepEqual(await turn(host), first, `${mode}, turn ${i}`);
    // Five failures in a row would turn the plugin off, and Cline shows no other
    // message than the first.
    const more = '. Cline shows only the first message of a plugin. When a later run is aborted, see: claimtag log';
    assert.deepEqual([host.shown, host.passedOver], shown ? [[shown + more], 1] : [[], 0], mode);
    assert.ok(!shown || host.said.includes(shown), mode);
  }
  // When it stops at the start, the note comes with the next turn.
  const host = await cline(await load('cline', true), folder('fail'));
  assert.equal(await host.start(), undefined);
});

test('Cline: a computer without claimtag', async () => {
  // Cline shows this at every start and leaves the plugin of the project out.
  await assert.rejects(async () => cline(await load('cline', false, 'absent'), folder('mask')), { message: 'claimtag-of-nobody was not found, so nothing is checked in this project' });
  // The one of the user stays and stops everything.
  const host = await cline(await load('cline', true, 'absent'), folder('mask'));
  await host.start();
  await assert.rejects(host.model({ messages: [{ role: 'user', content: 'hello' }] }), /could not check this/);
});

test('Cline: an output has its note beside it', async () => {
  const host = await cline(await load('cline', true), folder('mask'));
  const result = { output: [{ query: 'env', result: SECRET, success: true }], metadata: { ms: 3 } };
  assert.deepEqual(await host.after('run_commands', {}, result), { output: [{ query: 'env', result: MASK, success: true }], metadata: { ms: 3 }, added: 'NOTE' });
});

test('Cline: pictures stay pictures', async () => {
  const bytes = Uint8Array.from({ length: 300 }, (_, i) => i % 256);
  const small = `iVBORw0KGgo${'A'.repeat(400)}`;
  const large = `iVBORw0KGgo${'A'.repeat(400_000)}`;
  const image = (data) => ({ type: 'image', data, mediaType: 'image/png' });
  // What the tool of Cline that reads files gives for a picture.
  const read = (text, data) => ({ output: [{ query: 'a.png', result: [{ type: 'text', text }, image(data)], success: true }] });
  for (const handOver of [structuredClone, clineJSON]) {
    // Few letters are looked through, more of them stay out of the question.
    for (const [data, asked] of [[small, small], [large, undefined]]) {
      const dir = folder('mask');
      const host = await cline(await load('cline', true), dir, { handOver });
      const messages = (text) => [{ role: 'user', content: [{ type: 'text', text }, { type: 'image', image: bytes, mediaType: 'image/png' }, image(data)] }];
      assert.deepEqual(await host.model({ systemPrompt: 'Rules', messages: messages(SECRET) }), messages(MASK));
      const [{ system, messages: sent }] = questions(dir, 'request');
      assert.deepEqual([system, sent[0].content[1], sent[0].content[2].data], ['Rules', { type: 'image', mediaType: 'image/png' }, asked]);
      assert.deepEqual(await host.after('read_files', {}, read(SECRET, data)), { ...read(MASK, data), added: 'NOTE' });
      assert.deepEqual(await host.after('read_files', {}, read('ok', data)), { ...read('ok', data), added: undefined });
      assert.equal(host.passedOver, 0);
    }
    // A text that only says that it is a picture is looked at like any other.
    const host = await cline(await load('cline', true), folder('mask'), { handOver });
    const text = SECRET + 'A'.repeat(400_000);
    assert.deepEqual(await host.after('read_files', {}, read('ok', text)), { ...read('ok', text.replace(SECRET, MASK)), added: 'NOTE' });
  }
});

test('Cline: an answer comes before Cline gives up', async () => {
  // Cline waits three seconds, with the time that it needs to hand things over.
  for (const strict of [true, false]) {
    const host = await cline(await load('cline', strict, 'slow'), folder('slow'), { limit: 3_000 });
    const begin = Date.now();
    const [model, after] = await Promise.all([
      host.model({ messages: [{ role: 'user', content: SECRET }] }).catch((error) => error.message),
      host.after('run_commands', {}, { output: SECRET }),
    ]);
    assert.ok(Date.now() - begin < 3_000);
    assert.equal(host.passedOver, 0);
    if (strict) assert.deepEqual([model, after.output], ['claimtag could not check this, so it was stopped.', { error: 'claimtag could not check this output, so it was held back.' }]);
    else assert.deepEqual([model[0].content, after.output], [SECRET, SECRET]);
  }
});
