// The search for unknown secrets: the same Go code that guards AI tools and
// commits (cmd/claimtag-engine), as a WebAssembly module. It gets a clock and
// random numbers from here. It can open no file and no connection.
import packed from '../.engine/engine';
import type { Edit } from './edits';

interface Exports {
  memory: WebAssembly.Memory;
  _initialize(): void;
  room(n: number): number;
  look(name: number, n: number, personal: number): number;
  open(name: number, n: number, personal: number): number;
  answer(): number;
}

const NO_FILE = 8; // the code for "this file is not open": the answer to everything about files

function start(module: WebAssembly.Module): Exports {
  let memory: WebAssembly.Memory;
  const view = () => new DataView(memory.buffer);
  const nothing = (count: number, size: number) => {
    view().setUint32(count, 0, true);
    view().setUint32(size, 0, true);
    return 0;
  };
  const system: Record<string, (...args: never[]) => number> = {
    args_sizes_get: nothing,
    args_get: () => 0,
    environ_sizes_get: nothing,
    environ_get: () => 0,
    clock_time_get: (_clock: number, _precision: bigint, at: number) => {
      view().setBigUint64(at, BigInt(Math.round(performance.now() * 1e6)), true);
      return 0;
    },
    random_get: (at: number, n: number) => {
      crypto.getRandomValues(new Uint8Array(memory.buffer, at, n));
      return 0;
    },
    // What the module writes, it writes when it fails. It goes nowhere.
    fd_write: (_fd: number, parts: number, n: number, written: number) => {
      let sum = 0;
      for (let i = 0; i < n; i++) sum += view().getUint32(parts + 8 * i + 4, true);
      view().setUint32(written, sum, true);
      return 0;
    },
    sched_yield: () => 0,
    poll_oneoff: () => 0,
    proc_exit: () => {
      throw new Error('the search ended');
    },
  };
  const imports: Record<string, (...args: never[]) => number> = {};
  for (const i of WebAssembly.Module.imports(module)) imports[i.name] = system[i.name] ?? (() => NO_FILE);
  const instance = new WebAssembly.Instance(module, { wasi_snapshot_preview1: imports });
  const exports = instance.exports as unknown as Exports;
  memory = exports.memory;
  exports._initialize();
  return exports;
}

let compiled: Promise<WebAssembly.Module> | null = null;
let running: Exports | null = null;

async function compile(): Promise<WebAssembly.Module> {
  const letters = atob(packed);
  const bytes = new Uint8Array(letters.length);
  for (let i = 0; i < letters.length; i++) bytes[i] = letters.charCodeAt(i);
  const stream = new Blob([bytes]).stream().pipeThrough(new DecompressionStream('gzip'));
  return WebAssembly.compile(await new Response(stream).arrayBuffer());
}

// What open found in a file that is not plain text.
export interface Opened {
  files: { path: string; text: string; finds: Edit[] }[];
  left: string[]; // "path: reason", for what was not looked through
}

// ask gives the module a name and a text or a file, and returns its answer.
// It fails when the module cannot run: a browser can be set up to refuse
// WebAssembly.
async function ask(what: 'look' | 'open', body: Uint8Array, name: string, personal: boolean): Promise<unknown> {
  compiled ??= compile();
  const module = await compiled;
  running ??= start(module);
  const engine = running;
  try {
    const head = new TextEncoder().encode(name);
    const at = engine.room(head.length + body.length);
    const memory = new Uint8Array(engine.memory.buffer, at, head.length + body.length);
    memory.set(head);
    memory.set(body, head.length);
    const n = engine[what](head.length, head.length + body.length, personal ? 1 : 0);
    if (n < 0) throw new Error('the search gave no answer');
    return JSON.parse(new TextDecoder().decode(new Uint8Array(engine.memory.buffer, engine.answer(), n)));
  } catch (err) {
    running = null; // it is in no state to go on: the next text gets a new one
    throw err;
  }
}

// look says what to put in the place of everything in text that looks like a
// secret, and of the numbers of people when personal is set. name is the
// file's name when the text is a file.
export async function look(text: string, name = '', personal = false): Promise<Edit[]> {
  return (await ask('look', new TextEncoder().encode(text), name, personal)) as Edit[];
}

// open looks into an archive, an Office document or any other file that is
// not plain text.
export async function open(file: Uint8Array, name: string, personal = false): Promise<Opened> {
  return (await ask('open', file, name, personal)) as Opened;
}
