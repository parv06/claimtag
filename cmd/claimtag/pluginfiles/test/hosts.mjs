// The parts of the AI tools that call a plugin, written after their public
// source (OpenCode at b8153252, Cline at 9989d143, Kilo Code) and, for Amp,
// after its plugin API reference. What a tool hands over frozen, as a copy or
// as a body that can be read once is like that here, and only what the tool
// reads back afterwards is read back.
import { mkdirSync, readFileSync, existsSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

export const SECRET = 'FAKE-original';
export const MASK = 'ctag_FAKE';

const made = process.env.CLAIMTAG_PLUGIN_FILES; // the files that the Go test wrote
let count = 0;

// load loads a plugin file anew. how is works, missing (the program that it
// names is not there), absent (no program of the name that it gives is there) or
// slow (it waits a short time only).
export const load = (tool, strict, how = 'works') =>
  import(`${pathToFileURL(join(made, `${tool}.${strict ? 'strict' : 'open'}.${how}.js`))}?${count++}`);

// folder makes a folder. Its name tells the program that stands in for claimtag
// what to answer.
export function folder(mode) {
  const dir = join(made, 'folders', `${process.pid}-${count++}`, mode);
  mkdirSync(dir, { recursive: true });
  return dir;
}

export function asked(dir) {
  if (!existsSync(join(dir, 'questions'))) return [];
  return readFileSync(join(dir, 'questions'), 'utf8').trimEnd().split('\n').map((line) => JSON.parse(line));
}

export const questions = (dir, event) => asked(dir).map((one) => one.question).filter((one) => !event || one.event === event);

export function frozen(value) {
  if (value !== null && typeof value === 'object' && !ArrayBuffer.isView(value) && !Object.isFrozen(value)) {
    Object.freeze(value);
    Reflect.ownKeys(value).forEach((key) => frozen(value[key]));
  }
  return value;
}

const listeners = () => {
  const all = {};
  return {
    add: (name, callback) => (all[name] ??= []).push(callback),
    // One after the other, with the same event.
    call: async (name, ...args) => {
      for (const callback of all[name] ?? []) await callback(...args);
    },
  };
};

// ---- OpenCode 2 ----

// Its errors, which are looked at by their kind.
export class ToolError extends Error {
  constructor({ message, error, metadata }) {
    super(message);
    if (error !== undefined) this.error = error;
    if (metadata !== undefined) this.metadata = metadata;
  }
}

export async function opencode2(plugins, directory, { without } = {}) {
  const hooks = listeners();
  const domain = (kind) => ({
    hook: async (name, callback) => {
      if (name === without) throw new Error(`Unknown hook: ${name}`);
      hooks.add(`${kind}.${name}`, callback);
      return { dispose: async () => {} };
    },
  });
  for (const { default: plugin } of [plugins].flat()) {
    await plugin.setup({ location: { directory, project: { id: 'p', directory, canonical: directory } }, tool: domain('tool'), session: domain('session') });
  }
  const at = { sessionID: 's1', agent: 'build' };
  const call = { ...at, messageID: 'm1', id: 'c1', codemode: false };
  const ofModel = (providerID) => ({ ...at, model: { providerID, id: 'm1' } });

  const host = {
    async before(tool, input) {
      const event = { ...call, tool, input: frozen(structuredClone(input)) };
      await hooks.call('tool.execute.before', event);
      return event.input;
    },

    // Returns the result, or the text of the error that is stored.
    async after(tool, input, end) {
      const how = end instanceof Error ? { status: 'error', error: end } : { status: 'completed', result: frozen(end) };
      const event = { ...call, tool, input: frozen(structuredClone(input)), ...how };
      await hooks.call('tool.execute.after', event);
      if (event.status === 'completed') return event.result;
      host.error = event.error instanceof ToolError ? event.error : new ToolError(event.error);
      return storedText(host.error);
    },

    async prompt(prompt) {
      const event = { ...at, messageID: 'm1', prompt: structuredClone(prompt), metadata: {}, delivery: 'steer' };
      await hooks.call('session.prompt', event);
      return event.prompt;
    },

    // The parts of the messages belong to the stored history, too.
    async request(kind, providerID, { system, messages, options = {} }) {
      const event = { ...ofModel(providerID), system: frozen(system), messages: frozen(messages), options: frozen(options), tools: {} };
      await hooks.call(`session.${kind}`, event);
      if (event.result === '') throw new Error('no title');
      return { system: event.system, messages: event.messages, options: event.options };
    },

    async http(body, headers = {}, { providerID = 'anthropic', response } = {}) {
      const own = body === undefined ? undefined : Buffer.from(body);
      const control = new AbortController();
      const request = new Request('https://api.example.com/v1/messages', {
        method: own ? 'POST' : 'GET',
        headers: { 'content-type': 'application/json', 'x-api-key': 'k', ...(own && { 'content-length': String(own.length) }), ...headers },
        body: own,
        signal: control.signal,
      });
      const event = { ...ofModel(providerID), kind: 'context', request, response };
      await hooks.call('session.http.request', event);
      if (event.response) return { response: event.response };
      // The very request that OpenCode made goes out with the body that it was
      // made from. Another plugin may still want to read the one in it.
      if (event.request === request) return { same: true, unread: !request.bodyUsed, sent: own?.toString() };
      control.abort();
      return { sent: await event.request.clone().text().catch(() => ''), request: event.request, stops: event.request.signal.aborted };
    },

    async frame(frame) {
      const event = { ...ofModel('openai'), frame };
      await hooks.call('session.experimental.ws.send', event);
      return event.frame;
    },
  };
  return host;
}

// What OpenCode 2 stores of an error: the text of its cause, if that has one.
function storedText(error) {
  if (!(error instanceof ToolError)) return error instanceof Error ? error.message : String(error);
  return error.error === undefined ? error.message : storedText(error.error) || error.message;
}

// ---- OpenCode 1 and Kilo Code ----

export async function opencode1(plugins, directory, { old = false, showToast } = {}) {
  const said = [];
  const hooks = listeners();
  for (const { default: plugin } of [plugins].flat()) {
    const given = {
      client: { tui: { showToast: showToast ?? (async ({ body }) => said.push(body.message)) } },
      project: { id: 'p' },
      worktree: directory,
      directory,
      experimental_workspace: { register() {} },
      get serverUrl() {
        return new URL('http://localhost:4096');
      },
      $: undefined,
    };
    for (const [name, callback] of Object.entries(await plugin.server(given, undefined))) hooks.add(name, callback);
  }
  const at = { sessionID: 's1', agent: 'build', model: { providerID: 'anthropic', modelID: 'm1' } };
  // OpenCode goes on with the objects that it gave to the hooks.
  return {
    said,
    async before(tool, args, callID = 'c1') {
      await hooks.call('tool.execute.before', { tool, sessionID: 's1', callID }, { args });
      return args;
    },
    async after(tool, args, output, callID = 'c1') {
      const call = { tool, sessionID: 's1', callID };
      await hooks.call('tool.execute.after', old ? call : { ...call, args }, output);
      return output;
    },
    async message(parts, sessionID = 's1') {
      await hooks.call('chat.message', { ...at, sessionID, messageID: 'm1' }, { message: { id: 'm1', role: 'user' }, parts });
      return parts;
    },
    async command(parts) {
      await hooks.call('command.execute.before', { command: 'init', sessionID: 's1', arguments: '' }, { parts });
      return parts;
    },
    async messages(messages) {
      await hooks.call('experimental.chat.messages.transform', {}, { messages });
      return messages;
    },
    async system(system, sessionID = 's1') {
      await hooks.call('experimental.chat.system.transform', { sessionID, model: at.model }, { system });
      return system;
    },
  };
}

// ---- Amp ----

export function amp(plugin, directory, { ui = true, cancels = true, reads = true } = {}) {
  const handlers = {};
  const said = [];
  plugin.default({
    logger: { log: (...args) => said.push(args.join(' ')) },
    system: { workspaceRoot: directory ? { toString: () => pathToFileURL(directory).href } : null },
    helpers: { filePathFromURI: (uri) => fileURLToPath(uri.toString()) },
    on: (name, handler) => {
      handlers[name] = handler;
      return { unsubscribe() {} };
    },
  });
  // Amp and the program that runs the plugins talk in JSON.
  const handOver = (value) => value && JSON.parse(JSON.stringify(value));
  // The messages of a thread stay in it when a turn is cancelled.
  const threads = new Map();
  const call = async (name, event) => {
    let cancelled = false;
    const messages = threads.get(event.thread.id) ?? [];
    const ctx = {
      logger: { log: (...args) => said.push(args.join(' ')) },
      ui: { notify: ui ? async (text) => said.push(text) : () => Promise.reject(new Error('Plugin UI is not available')) },
      thread: {
        id: event.thread.id,
        cancel: async () => {
          if (!cancels) throw new Error('not connected');
          cancelled = true;
        },
        messages: async ({ from = 'end', offset = 0, limit = 10 } = {}) => {
          if (!reads) throw new Error('not connected');
          const all = from === 'end' ? messages.toReversed() : messages;
          return structuredClone(all.slice(offset, offset + Math.min(limit, 20)));
        },
      },
    };
    return { answer: handOver(await handlers[name](frozen(handOver(event)), ctx)), cancelled };
  };
  return {
    said,
    threads,
    async before(tool, input) {
      const { answer } = await call('tool.call', { toolUseID: 'toolu_1', tool, input, thread: { id: 'T-1' } });
      if (answer.action === 'reject-and-continue') throw new Error(answer.message);
      if (answer.action !== 'allow') throw new Error(`unexpected answer: ${answer.action}`);
      return input;
    },
    async after(tool, input, end) {
      const own = { status: 'done', ...end };
      const { answer } = await call('tool.result', { toolUseID: 'toolu_1', tool, input, thread: { id: 'T-1' }, ...own });
      return answer ?? own;
    },
    async start(message, thread = 'T-1', id = `m${count++}`) {
      const messages = threads.get(thread) ?? [];
      threads.set(thread, [...messages.filter((one) => one.id !== id), { role: 'user', id, content: [{ type: 'text', text: message }] }]);
      const { answer, cancelled } = await call('agent.start', { thread: { id: thread }, id, message });
      return { started: !cancelled, added: answer.message?.content };
    },
  };
}

// ---- Cline ----

// What Cline does when something cannot be handed over as it is.
function jsonSafe(value) {
  if (value === null || typeof value !== 'object') return ['function', 'symbol', 'bigint'].includes(typeof value) ? undefined : value;
  if (typeof value.toJSON === 'function') return value.toJSON();
  if (Array.isArray(value)) return value.map((item) => jsonSafe(item) ?? null);
  return Object.fromEntries(Object.entries(value).map(([key, item]) => [key, jsonSafe(item)]).filter(([, item]) => item !== undefined));
}

export async function cline(plugin, directory, { limit = 60_000, handOver = structuredClone } = {}) {
  const said = [];
  const { manifest, setup, hooks } = plugin.default;
  if (!manifest.capabilities.includes('hooks')) throw new Error('not a plugin with hooks');
  await setup.call(plugin.default, {}, { cwd: directory, session: { id: 's1' }, logger: { log: (text) => said.push(text) } });
  const snapshot = { runId: 'r1', status: 'running', messages: [] };
  const host = {
    said,
    passedOver: 0, // hooks that were late or threw
    shown: [], // Cline shows a person the first error alone
    async call(name, payload) {
      let timer;
      const late = new Promise((_, reject) => {
        timer = setTimeout(() => reject(new Error('late')), limit);
      });
      try {
        return structuredClone(await Promise.race([hooks[name](handOver({ snapshot, ...payload })), late]));
      } catch (error) {
        if (host.passedOver++ === 0) host.shown.push(error.message);
        return undefined;
      } finally {
        clearTimeout(timer);
      }
    },
    async before(toolName, input) {
      const answer = await host.call('beforeTool', { tool: { name: toolName }, toolCall: { type: 'tool-call', toolCallId: 't1', toolName, input }, input });
      if (answer?.skip) throw new Error(answer.reason);
      return input;
    },
    async after(toolName, input, result) {
      const toolCall = { type: 'tool-call', toolCallId: 't1', toolName, input };
      const answer = await host.call('afterTool', { tool: { name: toolName }, toolCall, input, result, durationMs: 1 });
      return { ...(answer?.result ?? result), added: answer?.appendContext };
    },
    async model(request) {
      const answer = await host.call('beforeModel', { request: { tools: [], options: {}, ...request } });
      if (answer?.stop) throw new Error(answer.reason);
      return answer?.messages ?? request.messages;
    },
    start: () => host.call('beforeRun', {}),
    end: () => host.call('afterRun', { result: { status: 'completed' } }),
  };
  return host;
}

export const clineJSON = jsonSafe;
