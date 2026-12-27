import { spawn } from 'node:child_process';
import { statSync } from 'node:fs';
import { homedir } from 'node:os';
import * as path from 'node:path';

// What the model and the user are told about something that was not checked.
const STOPPED = 'claimtag could not check this, so it was stopped.';
const HELD_BACK = 'claimtag could not check this output, so it was held back.';
const SILENT = `claimtag did not answer, so ${STRICT ? 'what it should check is stopped' : 'nothing is checked'}. To see why, run: claimtag doctor`;

// Whether claimtag answered the last time. The user is told once that it did
// not, and not at every step.
let answers = true;

// What claimtag warned the user of in its last answer. It is said once, again
// when it comes back after it was over, and at the start of every session.
let warned;

// check asks claimtag about something before it goes on, and returns the
// question as it may go on: a field that claimtag changed is changed, every
// other one is the very object that it was. It throws when the action has to
// stop, and the message of the error is the reason.
async function check(question, limit, say, inPlace = false) {
  const end = Date.now() + limit;
  let text;
  let answer = null;
  try {
    text = json(question);
    answer = await ask(text, end - Date.now(), say);
  } catch {
    // The question holds something that JSON cannot carry, such as a circle.
  }
  if (!answer) {
    if (STRICT) throw new Error(STOPPED);
    return question;
  }
  if (answer.deny) throw new Error(String(answer.deny));
  const now = { ...question, note: answer.note };
  const changed = Object.keys(question).filter((field) => Object.hasOwn(answer, field));
  if (changed.length === 0) return now;
  const sent = JSON.parse(text);
  for (const field of changed) now[field] = take(question[field], sent[field], answer[field], inPlace);
  return now;
}

// greeting asks for the text that the model gets at the start of a session.
// There is none when claimtag did not answer.
async function greeting(cwd, limit, say) {
  warned = undefined;
  const answer = await ask(json({ event: 'session', cwd }), limit, say);
  return answer?.context;
}

// How long claimtag may take when it did not answer the last time, in
// milliseconds. Every step of a tool asks several times, and a program that
// hangs would hold it up for more than a minute.
const AGAIN = 5_000;

// ask puts one question, as JSON, to claimtag and returns its answer, or null.
async function ask(question, limit, say) {
  const answer = await run(question, answers ? limit : Math.min(limit, AGAIN));
  if (!answer && answers) say(SILENT);
  answers = answer !== null;
  if (answer?.warn && answer.warn !== warned) say(String(answer.warn));
  if (answer) warned = answer.warn;
  return answer;
}

// run starts "claimtag hook" for one question. There is no answer (null) when
// the program cannot be started, ends with an error, takes too long or writes
// something else than a JSON object.
function run(question, limit) {
  return new Promise((resolve) => {
    let timer;
    const end = (answer) => {
      clearTimeout(timer);
      resolve(answer);
    };
    try {
      const program = find(PROGRAM, process.env, process.platform, process.arch, homedir(), isFile);
      const child = spawn(program, ['hook', '--agent', AGENT, ...(STRICT ? ['--strict'] : [])], {
        stdio: ['pipe', 'pipe', 'ignore'],
        windowsHide: true,
      });
      timer = setTimeout(() => {
        end(null);
        child.kill('SIGKILL');
      }, limit);
      const written = [];
      child.on('error', () => end(null));
      child.stdout.on('data', (piece) => written.push(piece));
      child.on('close', (status) => end(status === 0 ? object(Buffer.concat(written).toString('utf8')) : null));
      // A program that ends before it has read everything breaks the pipe. What
      // it answered is judged like any other answer.
      child.stdin.on('error', () => {});
      child.stdin.end(question);
    } catch {
      end(null);
    }
  });
}

// object reads an answer. Nothing at all means that there is nothing to say.
function object(text) {
  try {
    const value = text.trim() === '' ? {} : JSON.parse(text);
    return isObject(value) ? value : null;
  } catch {
    return null;
  }
}

// find returns the full path of the program. A name without a folder is looked
// up here and not by the system: Windows looks into the current folder first,
// and a project could hold a program of that name. For the same reason folders
// that PATH does not name in full are left out. The places where the installers
// put it come last, because a tool that was started from a menu may have been
// given another PATH than a terminal. On Windows npm puts a script on PATH,
// which only a shell can start; the program lies in a folder next to it.
function find(name, env, platform, arch, home, exists) {
  const windows = platform === 'win32';
  const p = windows ? path.win32 : path.posix;
  if (name !== p.basename(name)) return name;
  const onPath = (env.PATH ?? env.Path ?? '').split(p.delimiter).map((dir) => dir.replace(/^"(.*)"$/, '$1'));
  const usual = windows
    ? [p.join(env.LOCALAPPDATA || p.join(home, 'AppData', 'Local'), 'Programs', 'claimtag')]
    : [p.join(home, '.local', 'bin'), '/usr/local/bin', '/opt/homebrew/bin', '/usr/bin'];
  const files = windows
    ? [`${name}.exe`, p.join('node_modules', name, 'vendor', arch === 'arm64' ? 'win32-arm64' : 'win32-amd64', `${name}.exe`)]
    : [name];
  for (const dir of [...onPath, ...usual]) {
    if (!p.isAbsolute(dir)) continue;
    for (const file of files) if (exists(p.join(dir, file))) return p.join(dir, file);
  }
  throw new Error(`${name} was not found`);
}

function isFile(name) {
  try {
    return statSync(name).isFile();
  } catch {
    return false;
  }
}

// json writes a value as JSON. Bytes are left out: they are pictures and the
// like, and would become a long list of numbers.
function json(value) {
  return JSON.stringify(value, function (key, item) {
    const own = this[key];
    if (own instanceof ArrayBuffer || ArrayBuffer.isView(own)) return undefined;
    return typeof item === 'bigint' ? String(item) : item;
  });
}

// take returns the tool's own value with what claimtag changed in it. Then it
// reads the value again: if it is not what claimtag answered, the value counts
// as not checked. With inPlace the tool looks only at the object that it handed
// over, so everything has to end up in there.
function take(own, sent, clean, inPlace) {
  try {
    const now = lay(own, sent, clean, inPlace);
    if ((!inPlace || now === own) && same(JSON.parse(json(now)), clean)) return now;
  } catch {
    // An object of the tool that does not allow a change.
  }
  if (STRICT) throw new Error(STOPPED);
  return own;
}

// lay walks what was sent and what came back side by side and changes only what
// differs. The rest stays the very object that it was: a tool compares objects,
// and they can hold more than JSON shows, like the bytes of a picture. Without
// inPlace nothing of the tool's is changed: what differs goes into copies.
function lay(own, sent, clean, inPlace) {
  if (same(sent, clean)) return own;
  const lists = [own, sent, clean].every(Array.isArray) && own.length === clean.length && sent.length === clean.length;
  if (!lists && ![own, sent, clean].every(isObject)) return clean;
  const changed = [];
  for (const key of Object.keys(clean)) {
    if (Object.hasOwn(sent, key) && same(sent[key], clean[key])) continue;
    changed.push([key, Object.hasOwn(sent, key) ? lay(own[key], sent[key], clean[key], inPlace) : clean[key]]);
  }
  const gone = Object.keys(sent).filter((key) => !Object.hasOwn(clean, key));
  const change = (to) => changed.every(([key, value]) => put(to, key, value)) && gone.every((key) => Reflect.deleteProperty(to, key));
  // A frozen object, or a field that can only be read: the object around it
  // gets a copy.
  if (inPlace && change(own)) return own;
  const copy = copyOf(own);
  change(copy);
  return copy;
}

// put sets one field and says whether that worked. "__proto__" is a name like
// any other in JSON, but an assignment would change the kind of the object.
function put(to, key, value) {
  if (key !== '__proto__') return Reflect.set(to, key, value);
  return Reflect.defineProperty(to, key, { value, enumerable: true, writable: true, configurable: true });
}

function copyOf(own) {
  if (Array.isArray(own)) return [...own];
  const copy = Object.create(Object.getPrototypeOf(own));
  for (const key of Reflect.ownKeys(own)) {
    const { enumerable } = Object.getOwnPropertyDescriptor(own, key);
    Object.defineProperty(copy, key, { value: own[key], enumerable, writable: true, configurable: true });
  }
  return copy;
}

function isObject(value) {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

// same compares two values that came out of JSON.
function same(a, b) {
  if (a === b) return true;
  if (a === null || b === null || typeof a !== 'object' || typeof b !== 'object') return false;
  if (Array.isArray(a) !== Array.isArray(b)) return false;
  const keys = Object.keys(a);
  return keys.length === Object.keys(b).length && keys.every((key) => Object.hasOwn(b, key) && same(a[key], b[key]));
}

// noted adds claimtag's note for the model to an output: to a text, to a list
// of parts, or to the list or the text that an object holds.
function noted(output, note) {
  if (!note) return output;
  if (typeof output === 'string') return `${output}\n\n${note}`;
  if (Array.isArray(output)) return [...output, { type: 'text', text: String(note) }];
  if (!isObject(output)) return output;
  const key = ['content', 'output'].find((name) => Array.isArray(output[name]) || typeof output[name] === 'string');
  return key === undefined ? output : { ...output, [key]: noted(output[key], note) };
}

// instead is what stands in the place of an output that must not be shown.
function instead(error) {
  return error.message === STOPPED ? HELD_BACK : error.message;
}
