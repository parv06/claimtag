// Every hook of every tool, with every answer that claimtag can give or fail
// to give.
import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { MASK, SECRET, ToolError, amp, asked, cline, folder, load, opencode1, opencode2 } from './hosts.mjs';

const STOPPED = 'claimtag could not check this, so it was stopped.';
const HELD_BACK = 'claimtag could not check this output, so it was held back.';

const answers = {
  silent: 'nothing to say',
  empty: 'nothing to say',
  warn: 'nothing to say',
  mask: 'changed',
  deny: 'refused',
  fail: 'no answer',
  garbage: 'no answer',
  list: 'no answer',
  slow: 'no answer',
  missing: 'no answer',
};

const text = `KEY=${SECRET}\nand more`;
const picture = { type: 'file', uri: 'data:image/png;base64,iVBORw0KGgo=', mime: 'image/png' };

// A request to the model as OpenCode 2 holds it before it is written.
const step = () => ({
  system: [{ type: 'text', text: 'You are an agent.' }, { type: 'text', text: 'Rules', metadata: { experimental: { instructions: [{ key: 'AGENTS.md', text }] } } }],
  messages: [{ role: 'user', content: [{ type: 'text', text }] }, { role: 'tool', content: [{ type: 'tool-result', id: 'c1', name: 'shell', result: { type: 'text', value: text } }] }],
  options: { claudeCodeAgent: { prompt: text } },
});

const ofOpenCode2 = {
  'a call': { before: true, run: (h) => h.before('shell', { command: `echo ${SECRET}` }) },
  'an output': { after: true, run: (h) => h.after('shell', { command: 'env' }, { output: { stdout: text }, content: [{ type: 'text', text }, picture], metadata: { exit: 0 } }) },
  'a failed call': { after: true, noNote: true, run: (h) => h.after('shell', { command: 'env' }, new ToolError({ message: 'It failed', error: new Error(text) })) },
  'a prompt': { run: (h) => h.prompt({ text, files: [{ uri: 'file:///work/a.txt' }] }) },
  'a request': {
    run: async (h) => {
      const { response, sent } = await h.http(JSON.stringify({ messages: [{ role: 'user', content: text }] }));
      if (!response) return sent;
      assert.equal(response.status, 400);
      assert.equal(response.headers.get('x-should-retry'), 'false');
      const { type, error, message } = await response.json();
      assert.deepEqual([type, error.type, error.message], ['error', 'invalid_request_error', message]);
      throw new Error(message);
    },
  },
  'a frame': { run: (h) => h.frame(JSON.stringify({ type: 'response.create', input: text })) },
  'a step of claude-agent': { run: (h) => h.request('context', 'claude-agent', step()) },
  'a summary of claude-agent': { run: (h) => h.request('compaction', 'claude-agent', step()) },
  'a text of claude-agent': { run: (h) => h.request('generate', 'claude-agent', step()) },
  'a title of claude-agent': { quiet: 'no title', run: (h) => h.request('title', 'claude-agent', step()) },
};

const ofOpenCode1 = {
  'a call': { before: true, run: (h) => h.before('bash', { command: `echo ${SECRET}` }) },
  'an output': { after: true, run: (h) => h.after('bash', { command: 'env' }, { title: 'env', metadata: { exit: 0 }, output: text }) },
  'an output of an MCP server': { after: true, run: (h) => h.after('db_query', { sql: 'select 1' }, { content: [{ type: 'text', text }, { type: 'image', data: 'iVBORw0KGgo=', mimeType: 'image/png' }], metadata: {} }) },
  'a prompt': { run: (h) => h.message([{ type: 'text', text }, { type: 'file', mime: 'text/plain', url: 'file:///work/a.txt' }]) },
  'a command': { run: (h) => h.command([{ type: 'text', text }]) },
  'a request': { run: (h) => h.messages([{ info: { role: 'user' }, parts: [{ type: 'text', text }] }, { info: { role: 'assistant' }, parts: [{ type: 'tool', state: { status: 'completed', output: text } }] }]) },
  'the instructions': { run: (h) => h.system([`Rules\n${text}`]) },
};

const ofAmp = {
  'a call': { before: true, run: (h) => h.before('shell_command', { command: `echo ${SECRET}` }) },
  'an output': { after: true, run: (h) => h.after('shell_command', { command: 'env' }, { output: text }) },
  'an output in parts': { after: true, run: (h) => h.after('mcp__db__query', {}, { output: [{ type: 'text', text }] }) },
  'an output in an object': { after: true, run: (h) => h.after('shell_command', {}, { output: { output: text, exitCode: 0 } }) },
  'a failed call': { after: true, run: (h) => h.after('shell_command', {}, { status: 'error', error: text, output: 'x' }) },
  'a message': {
    fixed: true, // Amp takes no other text
    run: async (h) => {
      const { started } = await h.start(text);
      if (!started) throw new Error(h.said.join('\n'));
      return text;
    },
  },
};

const ofCline = {
  'a call': { before: true, run: (h) => h.before('run_commands', { commands: [`echo ${SECRET}`] }) },
  'an output': { after: true, run: (h) => h.after('run_commands', { commands: ['env'] }, { output: [{ query: 'env', result: text, success: true }] }) },
  'a failed call': { after: true, run: (h) => h.after('run_commands', {}, { output: { error: text }, isError: true }) },
  'a request': { run: (h) => h.model({ systemPrompt: 'Rules', messages: [{ role: 'user', content: [{ type: 'text', text }] }, { role: 'tool', content: [{ type: 'tool-result', toolCallId: 't1', toolName: 'x', output: text }] }] }) },
};

console.warn = () => {}; // where the plugin for OpenCode 2 writes to

const hosts = [
  ['OpenCode 2', 'opencode', opencode2, ofOpenCode2],
  ['OpenCode 1', 'opencode', opencode1, ofOpenCode1],
  ['Kilo Code', 'kilo', opencode1, ofOpenCode1],
  ['Amp', 'amp', async (...args) => amp(...args), ofAmp],
  ['Cline', 'cline', cline, ofCline],
];

// Several at a time: most of it is waiting for the program.
describe('every answer', { concurrency: 4 }, () => {
  for (const [title, tool, make, actions] of hosts) {
    for (const strict of [true, false]) {
      test(`${title}${strict ? ', strict' : ''}`, async () => {
        for (const [mode, what] of Object.entries(answers)) {
          const plugin = () => load(tool, strict, ['slow', 'missing'].includes(mode) ? mode : 'works');
          await Promise.all(Object.entries(actions).map(async ([name, action]) => {
            if (action.fixed && what === 'changed') return;
            const dir = folder(mode);
            const host = await make(await plugin(), dir);
            await one(host, action, strict, what, `${name}, ${mode}`);
            if (host.passedOver !== undefined) assert.equal(host.passedOver, 0);
            for (const { args } of asked(dir)) assert.deepEqual(args, ['hook', '--agent', tool, ...(strict ? ['--strict'] : [])]);
            if (!host.said) return; // OpenCode 2
            assert.equal(host.said.some((line) => line.includes('claimtag did not answer')), what === 'no answer', `${name}, ${mode}: ${host.said}`);
            assert.equal(host.said.includes('WARNING'), mode === 'warn', `${name}, ${mode}: ${host.said}`);
          }));
        }
      });
    }
  }
});

// one does an action and compares what came of it with what claimtag answered.
async function one(host, { before, after, noNote, quiet, run }, strict, what, where) {
  let out;
  let why;
  try {
    out = JSON.stringify(await run(host));
  } catch (error) {
    if (error instanceof assert.AssertionError) throw error;
    why = error.message;
  }
  if ((what === 'refused' && !after) || (what === 'no answer' && strict && !after)) {
    assert.equal(out, undefined, where);
    assert.ok(why.includes(quiet ?? (what === 'refused' ? 'REASON' : STOPPED)), `${where}: ${why}`);
    return;
  }
  assert.equal(why, undefined, where);
  if (what === 'no answer' && strict) {
    assert.ok(out.includes(HELD_BACK) && !out.includes(SECRET), `${where}: ${out}`);
  } else if (what === 'changed' && !before) {
    assert.ok(out.includes(MASK) && !out.includes(SECRET), `${where}: ${out}`);
    assert.equal(out.includes('NOTE'), after === true && !noNote, `${where}: ${out}`);
  } else {
    assert.ok(out.includes(SECRET) && !out.includes(MASK), `${where}: ${out}`);
  }
}

test('the user hears once that claimtag does not answer, and again after it did', async () => {
  for (const [title, tool, make, actions] of hosts) {
    if (title === 'OpenCode 2') continue; // a plugin cannot tell anybody
    const dir = folder('fail');
    const host = await make(await load(tool, false), dir);
    const heard = async (times) => {
      host.said.length = 0;
      for (let i = 0; i < times; i++) await actions['a call'].run(host);
      return host.said.filter((line) => line.includes('claimtag did not answer')).length;
    };
    assert.equal(await heard(3) > 0, true, title);
    assert.equal(await heard(3), 0, title);
    process.env.STANDIN = 'deaf'; // an answer after all
    assert.equal(await heard(1), 0, title);
    delete process.env.STANDIN;
    assert.equal(await heard(3) > 0, true, title);
  }
});

test('the user hears a warning once, and again when it comes back', async () => {
  for (const [title, tool, make, actions] of hosts) {
    if (title === 'OpenCode 2') continue; // a plugin cannot tell anybody
    const host = await make(await load(tool, true), folder('warn'));
    const once = title === 'Amp' ? 2 : 1; // there it stands in the log as well
    const heard = async (times) => {
      host.said.length = 0;
      for (let i = 0; i < times; i++) await actions['a call'].run(host);
      return host.said.filter((line) => line === 'WARNING').length;
    };
    assert.equal(await heard(3), once, title);
    assert.equal(await heard(3), 0, title);
    process.env.STANDIN = 'deaf'; // it is over
    assert.equal(await heard(1), 0, title);
    delete process.env.STANDIN;
    assert.equal(await heard(3), once, title);
  }
});

test('every question is one of the contract', async () => {
  const known = {
    session: ['cwd event'],
    before: ['cwd event input tool'],
    after: ['cwd event input output tool'],
    prompt: ['cwd event files text', 'cwd event parts'],
    request: ['body cwd event type', 'cwd event messages', 'cwd event system', 'cwd event messages system'],
  };
  for (const [title, tool, make, actions] of hosts) {
    for (const [name, { run }] of Object.entries(actions)) {
      const dir = folder('silent');
      await run(await make(await load(tool, true), dir));
      const all = asked(dir);
      assert.ok(all.length > 0, `${title}, ${name}`);
      for (const { question } of all) {
        assert.ok(known[question.event].includes(Object.keys(question).sort().join(' ')), `${title}, ${name}: ${Object.keys(question)}`);
        assert.equal(question.cwd, dir);
      }
    }
  }
});
