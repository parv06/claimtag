// Runs the client against a real vault service with fake secrets.
import { spawn, spawnSync, type ChildProcess } from 'node:child_process';
import { closeSync, existsSync, mkdirSync, mkdtempSync, openSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { afterAll, beforeAll, describe, expect, it } from 'vitest';
import { Client, socketPath } from '../src/client';
import { findSecrets, maskAt } from '../src/logic';

const repo = resolve(__dirname, '../../..');
const bin = process.env.CLAIMTAG_BIN ?? join(repo, 'bin');
const fixtures = JSON.parse(readFileSync(join(repo, 'fixtures/secrets.json'), 'utf8')) as { passphrase: string; secrets: { name: string; value: string }[] };

let work = '';
let daemon: ChildProcess | undefined;
let env: NodeJS.ProcessEnv = {};

function claimtag(args: string[], input = '', passFile = '') {
  const fd = passFile ? openSync(passFile, 'r') : undefined;
  const res = spawnSync(join(bin, 'claimtag'), fd === undefined ? args : [...args, '--passphrase-fd', '3'], {
    env, input, stdio: fd === undefined ? ['pipe', 'pipe', 'pipe'] : ['pipe', 'pipe', 'pipe', fd],
  });
  if (fd !== undefined) closeSync(fd);
  if (res.status !== 0) throw new Error(`claimtag ${args[0]} failed: ${res.stderr}`);
}

beforeAll(async () => {
  // The system's temporary folder (TMPDIR where it is set), and nothing
  // beside the repository.
  const tmp = tmpdir();
  mkdirSync(tmp, { recursive: true });
  work = mkdtempSync(join(tmp, 'v-'));
  env = { PATH: process.env.PATH, HOME: work, CLAIMTAG_HOME: join(work, 'ct') };
  mkdirSync(env.CLAIMTAG_HOME!);
  daemon = spawn(join(bin, 'claimtagd'), ['--broker', 'off'], { env, stdio: 'ignore' });
  const until = Date.now() + 10_000;
  while (!existsSync(socketPath(env))) {
    if (Date.now() > until) throw new Error('claimtagd did not start');
    await new Promise((r) => setTimeout(r, 50));
  }
  const passFile = join(work, 'fake-passphrase');
  writeFileSync(passFile, fixtures.passphrase + '\n', { mode: 0o600 });
  claimtag(['init'], '', passFile);
  rmSync(passFile);
  for (const s of fixtures.secrets) claimtag(['add', s.name], s.value + '\n');
});

afterAll(() => {
  daemon?.kill();
  if (work) rmSync(work, { recursive: true, force: true });
});

describe('the client against a real vault', () => {
  it('reads the status', async () => {
    const status = await new Client(socketPath(env)).status();
    expect(status).toMatchObject({ initialized: true, locked: false, secrets: fixtures.secrets.length });
  });

  it('lists names and masks, and no value', async () => {
    const list = (await new Client(socketPath(env)).list())!;
    expect(list.map((s) => s.name).sort()).toEqual(fixtures.secrets.map((s) => s.name).sort());
    const raw = JSON.stringify(list);
    for (const s of fixtures.secrets) expect(raw).not.toContain(s.value);
  });

  it('finds a known secret in a file and gives the mask to put there', async () => {
    const client = new Client(socketPath(env));
    const s = fixtures.secrets[0]!;
    const file = `# config\nSTRIPE=${s.value}\nDEBUG=1\n`;
    const res = (await client.maskText(file))!;
    expect(res.hits).toHaveLength(1);
    const found = findSecrets(file, res.text);
    expect(found).toHaveLength(1);
    const f = (found as Exclude<typeof found, string>)[0]!;
    expect(file.split('\n')[f.line]!.slice(f.start, f.end)).toBe(s.value);
    const list = (await client.list())!;
    expect(maskAt(res.text.split('\n')[1]!, 10, list)?.secret.name).toBe(s.name);
  });

  it('keeps text beyond ASCII intact', async () => {
    const res = (await new Client(socketPath(env)).maskText('naïve — 日本語 ✓'))!;
    expect(res).toEqual({ text: 'naïve — 日本語 ✓', hits: [] });
  });

  it('answers null when the vault is locked or not running', async () => {
    expect(await new Client(join(work, 'nothing.sock')).status()).toBeNull();
    claimtag(['lock']);
    const client = new Client(socketPath(env));
    expect(await client.maskText('x ' + fixtures.secrets[0]!.value)).toBeNull();
    expect((await client.status())?.locked).toBe(true);
  });
});
