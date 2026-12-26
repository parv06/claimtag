// Builds the search for unknown secrets (cmd/claimtag-engine, Go) as a
// WebAssembly module and writes it, packed, as a script the extension can
// carry. It needs the Go toolchain that go.mod names. WXT and the unit tests
// run this first, so what is packed is always what the source says.
import { execFileSync } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { gzipSync } from 'node:zlib';

const here = dirname(fileURLToPath(import.meta.url));
const target = join(here, '.engine', 'engine.ts');

export function buildEngine() {
  const work = mkdtempSync(join(tmpdir(), 'claimtag-engine-'));
  try {
    const wasm = join(work, 'engine.wasm');
    execFileSync('go', ['build', '-trimpath', '-buildvcs=false', '-buildmode=c-shared', '-ldflags=-s -w', '-o', wasm, './cmd/claimtag-engine'], {
      cwd: join(here, '..'),
      env: { ...process.env, GOOS: 'wasip1', GOARCH: 'wasm', CGO_ENABLED: '0' },
      stdio: ['ignore', 'inherit', 'inherit'],
    });
    const packed = gzipSync(readFileSync(wasm), { level: 9 }).toString('base64');
    const text = `// Made by engine.mjs from cmd/claimtag-engine. Do not change it here.\nconst packed: string =\n  '${packed}';\nexport default packed;\n`;
    if (existsSync(target) && readFileSync(target, 'utf8') === text) return;
    mkdirSync(dirname(target), { recursive: true });
    writeFileSync(target, text);
  } catch (err) {
    if (err?.code === 'ENOENT') throw new Error('The extension carries a part that is written in Go. Install Go (https://go.dev/dl/) and build again.');
    throw err;
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

// vitest calls this before the first test.
export function setup() {
  buildEngine();
}

if (process.argv[1] === fileURLToPath(import.meta.url)) buildEngine();
