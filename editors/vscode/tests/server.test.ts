// Runs the client against the real "claimtag lsp" and a real vault service with
// fake secrets.
import { spawn, spawnSync, type ChildProcess } from 'node:child_process';
import { chmodSync, closeSync, existsSync, mkdirSync, mkdtempSync, openSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { Server, type DocumentEdit, type Events, type Mark, type TextEdit, type VaultState } from '../src/server';

const repo = resolve(__dirname, '../../..');
const bin = process.env.CLAIMTAG_BIN ?? join(repo, 'bin');
const fixtures = JSON.parse(readFileSync(join(repo, 'fixtures/secrets.json'), 'utf8')) as { passphrase: string; secrets: { name: string; value: string }[] };
const unknown = 'Zq81mPx4Lm2Xw9Tn' + 'FAKE';

let work = '';
let daemon: ChildProcess | undefined;
let env: NodeJS.ProcessEnv = {};
let passFile = '';

function claimtag(args: string[], input = '', pass = false): string {
  const fd = pass ? openSync(passFile, 'r') : undefined;
  const res = spawnSync(join(bin, 'claimtag'), fd === undefined ? args : [...args, '--passphrase-fd', '3'], {
    env, input, stdio: fd === undefined ? ['pipe', 'pipe', 'pipe'] : ['pipe', 'pipe', 'pipe', fd],
  });
  if (fd !== undefined) closeSync(fd);
  if (res.status !== 0) throw new Error(`claimtag ${args[0]} failed: ${res.stderr}`);
  return res.stdout.toString();
}

const maskOf = (name: string) => (JSON.parse(claimtag(['list', '--json'])) as { name: string; mask: string }[]).find((s) => s.name === name)!.mask;

beforeAll(async () => {
  const tmp = tmpdir();
  mkdirSync(tmp, { recursive: true });
  work = mkdtempSync(join(tmp, 'v-'));
  env = { PATH: process.env.PATH, HOME: work, CLAIMTAG_HOME: join(work, 'ct') };
  mkdirSync(env.CLAIMTAG_HOME!);
  // The tests may have been started by an AI tool, which cannot create a vault.
  daemon = spawn(join(bin, 'claimtagd'), ['--broker', 'off', '--agent-callers', 'allow'], { env, stdio: 'ignore' });
  const until = Date.now() + 10_000;
  while (!existsSync(join(env.CLAIMTAG_HOME!, 'claimtagd.sock'))) {
    if (Date.now() > until) throw new Error('claimtagd did not start');
    await new Promise((r) => setTimeout(r, 50));
  }
  passFile = join(work, 'fake-passphrase');
  writeFileSync(passFile, fixtures.passphrase + '\n', { mode: 0o600 });
  claimtag(['init'], '', true);
  for (const s of fixtures.secrets) claimtag(['add', s.name], s.value + '\n');
});

afterAll(() => {
  daemon?.kill();
  if (work) rmSync(work, { recursive: true, force: true });
});

// An editor that writes down what it is told.
class Editor implements Events {
  readonly server: Server;
  readonly all: unknown[] = [];
  states: VaultState[] = [];
  said: string[] = [];
  edits: DocumentEdit[] = [];
  gone = 0;
  apply = true;
  private latest = new Map<string, Mark[]>();
  private wake: (() => void)[] = [];

  constructor(command = join(bin, 'claimtag'), environment = env) {
    this.server = new Server(command, environment, this);
  }
  private note(...what: unknown[]) {
    this.all.push(...what);
    for (const w of this.wake.splice(0)) w();
  }
  marks(uri: string, _version: number | undefined, marks: Mark[]) { this.latest.set(uri, marks); this.note(uri, marks); }
  state(state: VaultState) { this.states.push(state); this.note(state); }
  say(_warning: boolean, text: string) { this.said.push(text); this.note(text); }
  async edit(edit: DocumentEdit) { this.edits.push(edit); this.note(edit); return this.apply; }
  ended() { this.gone++; this.note('ended'); }

  async until<T>(what: () => T | undefined | false): Promise<T> {
    const limit = Date.now() + 10_000;
    for (;;) {
      const got = what();
      if (got) return got;
      if (Date.now() > limit) throw new Error(`waited too long; so far: ${JSON.stringify(this.all).slice(0, 600)}`);
      await Promise.race([new Promise<void>((r) => this.wake.push(r)), new Promise((r) => setTimeout(r, 200))]);
    }
  }
  async look(uri: string, text: string): Promise<Mark[]> {
    this.latest.delete(uri);
    this.server.open(uri, 'plaintext', 1, text);
    return this.until(() => this.latest.get(uri));
  }
}

const cut = (text: string, m: { range: Mark['range'] }) => {
  const lines = text.split('\n');
  expect(m.range.start.line).toBe(m.range.end.line);
  return lines[m.range.start.line]!.slice(m.range.start.character, m.range.end.character);
};
const apply = (text: string, edits: TextEdit[]) => {
  const lines = text.split('\n');
  for (const e of [...edits].reverse()) {
    const l = lines[e.range.start.line]!;
    lines[e.range.start.line] = l.slice(0, e.range.start.character) + e.newText + l.slice(e.range.end.character);
  }
  return lines.join('\n');
};

describe('the client against the real server and a real vault', () => {
  const one = fixtures.secrets[0]!;

  it('marks an original at its place, beyond ASCII too, and puts its mask there', async () => {
    const e = new Editor();
    expect(await e.server.ready).toBe(true);
    const text = `# naïve 日本語 😀\nSTRIPE=😀${one.value} # ✓\nDEBUG=1\n`;
    const marks = await e.look('file:///work/app.conf', text);
    expect(marks.map((m) => [m.code, m.severity, cut(text, m)])).toEqual([['claimtag.original', 1, one.value]]);
    expect(marks[0]!.message).toContain(one.name);
    const fixes = await e.server.fixes('file:///work/app.conf', marks[0]!.range);
    expect(fixes.map((f) => [f.title, f.kind, f.preferred])).toEqual([[`Replace with the mask of ${one.name}`, 'quickfix', true]]);
    expect(fixes[0]!.edit!.version).toBe(1);
    const masked = apply(text, fixes[0]!.edit!.edits);
    expect(masked).toBe(text.replace(one.value, maskOf(one.name)));
    // The range of VS Code is an object that writes itself down as a list.
    const own = Object.assign(Object.create({ toJSON: () => ['start', 'end'] }), marks[0]!.range);
    expect(await e.server.fixes('file:///work/app.conf', own)).toHaveLength(1);
    const all = await e.server.fixes('file:///work/app.conf', marks[0]!.range, 'source.fixAll.claimtag');
    expect(all).toHaveLength(1);
    e.server.change('file:///work/app.conf', 2, masked);
    const hover = await e.server.hover('file:///work/app.conf', { line: 1, character: 20 });
    expect(hover!.text).toContain(one.name);
    expect(cut(masked, hover!)).toBe(maskOf(one.name));
    expect(await e.server.hover('file:///work/app.conf', { line: 2, character: 1 })).toBeNull();
    expect(JSON.stringify(e.all)).not.toContain(one.value);
    e.server.stop();
  });

  it('marks what only looks like a secret, and stores it on a click', async () => {
    const e = new Editor();
    const text = `db_password = '${unknown}'\nagain('${unknown}')\n`;
    const marks = await e.look('untitled:Untitled-1', text);
    expect(marks[0]).toMatchObject({ code: 'claimtag.looks-like-a-secret', severity: 2 });
    expect(cut(text, marks[0]!)).toBe(unknown);
    const fix = (await e.server.fixes('untitled:Untitled-1', marks[0]!.range))[0]!;
    expect(fix.title).toBe('Put it into the vault as db_password, and its mask here');
    expect(JSON.stringify(fix)).not.toContain(unknown);
    await e.server.run(fix.command!);
    const edit = await e.until(() => e.edits[0]);
    expect(apply(text, edit.edits)).toBe(text.replaceAll(unknown, maskOf('db_password')));
    await e.until(() => e.said.find((s) => s.includes('db_password is in the vault, and its mask is in the file')));
    expect(JSON.stringify(e.all)).not.toContain(unknown);
    e.server.stop();
  });

  it('leaves alone what the vault does not know when it is told to', async () => {
    const e = new Editor(undefined, { ...env, CLAIMTAG_HIDE_UNKNOWN: 'off' });
    expect(await e.look('file:///work/b.conf', `api_key = 'Kw72nQv5Rt8Zx3LbFAKE'\n`)).toEqual([]);
    e.server.stop();
  });

  it('says how the vault is, and looks again when it was opened', async () => {
    const e = new Editor();
    await e.look('file:///work/app.conf', `x = "${one.value}"\n`);
    expect(await e.server.status()).toEqual({ state: 'open', secrets: fixtures.secrets.length + 1 });
    claimtag(['lock']);
    expect((await e.server.status())!.state).toBe('locked');
    await e.until(() => e.states.at(-1) === 'locked');
    claimtag(['unlock'], '', true);
    const before = e.all.length;
    expect((await e.server.status())!.state).toBe('open');
    await e.until(() => JSON.stringify(e.all.slice(before)).includes('claimtag.original'));
    expect(e.said).toEqual([]); // the status bar says it
    e.server.stop();
  });

  it('ends quietly when it is stopped, and says so when the program ends or is not there', async () => {
    const quiet = new Editor();
    await quiet.server.ready;
    quiet.server.stop();
    expect(await quiet.server.status()).toBeNull();
    await new Promise((r) => setTimeout(r, 200));
    expect(quiet.gone).toBe(0);

    const missing = new Editor(join(work, 'nothing'));
    expect(await missing.server.ready).toBe(false);
    expect(missing.gone).toBe(1);

    if (process.platform !== 'win32') {
      // An older claimtag does not know the command and ends. Another program
      // prints what is not the protocol.
      for (const script of ['#!/bin/sh\nexit 1\n', '#!/bin/sh\nprintf "Content-Length: x\\r\\n\\r\\n"\nsleep 30\n']) {
        const file = join(work, `other${script.length}`);
        writeFileSync(file, script);
        chmodSync(file, 0o755);
        const other = new Editor(file);
        expect(await other.server.ready).toBe(false);
        expect(other.gone).toBe(1);
      }
    }
  });
});
