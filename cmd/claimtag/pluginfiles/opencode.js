import * as zlib from 'node:zlib';

// One file for both versions of OpenCode: version 2 calls setup, version 1 and
// Kilo Code call server. Of two plugins with one id OpenCode 2 runs the first
// and lists the other as failed, so the plugin of a project has an id of its
// own.
export default {
  id: STRICT ? 'claimtag' : 'claimtag-project',
  setup: version2,
  server: version1,
};

// How long claimtag may take, in milliseconds. It gives up by itself earlier.
const QUICK = 10_000;
const LONG = 20_000;

// ---- OpenCode 2 ----

// What a hook may do differs. "execute.before" may throw, and the call is
// refused with that text. Everywhere else an error counts as a fault of the
// plugin: the action stops, but not tidily. So a refusal is written into the
// event where the event has a place for one. OpenCode reads the fields of an
// event again after the hook, and shares the objects below them with other
// parts of it, so what changes goes into a copy that is assigned.
async function version2(ctx) {
  // A plugin has no way to show the user something. This ends in the log.
  const say = (text) => console.warn(`claimtag: ${text}`);
  const home = ctx.location.directory;
  // Where the tool "cd" took a session. A plugin is not told.
  const folders = new Map();
  const at = (e) => folders.get(e.sessionID) ?? home;

  await ctx.tool.hook('execute.before', async (e) => {
    // A "cd" counts from the next step on, so a call that was made together
    // with it still runs in the folder before.
    for (const cwd of new Set([home, at(e)])) {
      await check({ event: 'before', cwd, tool: e.tool, input: e.input }, QUICK, say);
    }
  });

  await ctx.tool.hook('execute.after', async (e) => {
    const failed = e.status === 'error';
    const own = failed ? { message: textsOf(e.error), metadata: e.error?.metadata } : e.result;
    const moved = e.tool === 'cd' && !failed ? e.result?.output : null;
    try {
      const { output, note } = await check({ event: 'after', cwd: at(e), tool: e.tool, input: e.input, output: own }, LONG, say);
      // An error is replaced only when something in it changed: OpenCode looks
      // at its kind, too, for a question that the user answered with no.
      if (!failed) e.result = noted(output, note);
      else if (output !== own) e.error = { message: output.message.filter(Boolean).at(-1) ?? '', metadata: output.metadata };
    } catch (error) {
      if (failed) e.error = { message: instead(error) };
      else e.result = { content: [{ type: 'text', text: instead(error) }] };
    }
    // null is the way back to the first folder. A folder on another machine
    // ("name:/path") is not one that claimtag can look at.
    if (!isObject(moved) || !('cwd' in moved)) return;
    if (typeof moved.cwd === 'string' && path.isAbsolute(moved.cwd)) folders.set(e.sessionID, moved.cwd);
    else folders.delete(e.sessionID);
  });

  // An error is the only way to refuse a prompt. OpenCode then does not take it.
  await ctx.session.hook('prompt', async (e) => {
    const { prompt } = e;
    const own = prompt.files ?? [];
    const addresses = own.map((file) => file.uri);
    const { text, files } = await check({ event: 'prompt', cwd: at(e), text: prompt.text, files: addresses }, QUICK, say);
    if (text === prompt.text && files === addresses) return;
    const now = { ...prompt, text };
    if (prompt.files) now.files = remaining(own, files);
    for (const key of ['files', 'agents', 'skills']) {
      if (now[key]) now[key] = now[key].map((item) => placed(item, prompt.text, text));
    }
    e.prompt = now;
  });

  // Requests that cannot be changed any more once they are written: the
  // provider "claude-agent" hands them to a program of its own, without a
  // request that a hook could see, and requests to Amazon Bedrock are signed
  // before the hook sees them. For these the messages are cleaned before.
  const early = new Set(['claude-agent', 'amazon-bedrock']);
  const noteFor = notes();
  for (const name of ['context', 'compaction', 'generate', 'title']) {
    await ctx.session.hook(name, async (e) => {
      if (early.has(e.model.providerID)) {
        // The provider takes some of its texts from the options and from what
        // the parts of the system prompt carry with them, so all of it goes.
        const own = [{ role: 'system', content: e.system, options: e.options }, ...e.messages];
        try {
          const { messages } = await check({ event: 'request', cwd: at(e), messages: own }, LONG, say);
          if (messages !== own) {
            const [first, ...others] = messages;
            Object.assign(e, { system: first.content, options: first.options, messages: others });
          }
        } catch (error) {
          if (name !== 'title') throw error;
          e.result = ''; // no title, and no request for one
        }
      }
      if (name !== 'context') return;
      const text = await noteFor(e.sessionID, at(e), say);
      if (text && !e.system.some((part) => part.text === text)) e.system = [...e.system, { type: 'text', text }];
    });
  }

  await ctx.session.hook('http.request', async (e) => {
    if (e.response || !e.request.body) return;
    const { url, method, signal, headers: own } = e.request;
    try {
      const body = await bodyOf(e.request);
      // Without a text there is nothing that claimtag could be asked about.
      if (body === null && STRICT) throw new Error(STOPPED);
      if (body === null) return;
      const type = own.get('content-type') ?? '';
      const { body: clean } = await check({ event: 'request', cwd: at(e), body, type }, LONG, say);
      if (clean === body) return;
      if (/^AWS4-/.test(own.get('authorization') ?? '')) {
        const again = early.has(e.model.providerID) ? '' : ' Send the message again: from now on claimtag looks before that.';
        early.add(e.model.providerID);
        throw new Error(`claimtag found a secret in this request. It was signed before, so it cannot be changed any more and was stopped.${again}`);
      }
      // Both headers belong to the old body.
      const headers = new Headers(own);
      headers.delete('content-length');
      headers.delete('content-encoding');
      e.request = new Request(url, { method, headers, body: clean, signal });
    } catch (error) {
      e.response = refusal(error.message);
    }
  });

  // The same for a session that talks to its provider over a WebSocket. Here an
  // error is the right refusal: the frame is not sent, and not sent in another
  // way either. The hook is an experimental one that OpenCode may take away.
  try {
    await ctx.session.hook('experimental.ws.send', async (e) => {
      const { body } = await check({ event: 'request', cwd: at(e), body: e.frame, type: 'application/json' }, LONG, say);
      if (body !== e.frame) e.frame = body;
    });
  } catch {}
}

// notes keeps the note for the model of every session. The note has to be in
// every request, and it has to stay the same: the provider keeps the beginning
// of a request in its cache.
function notes() {
  const known = new Map();
  return async (session, cwd, say) => {
    if (!known.has(session)) {
      const note = await greeting(cwd, QUICK, say);
      if (!note) return '';
      known.set(session, note);
    }
    return known.get(session);
  };
}

// textsOf are the texts of an error and of the ones it was made from. OpenCode 2
// stores and shows the innermost one that has a text.
function textsOf(error) {
  const texts = [];
  for (let at = error; at !== undefined && at !== null && texts.length < 10; at = at.error) {
    texts.push(String(at.feedback ?? at.message ?? at));
  }
  return texts;
}

// remaining are the attached files that claimtag leaves in a prompt. It may
// have put another address in the place of one, or taken some out.
function remaining(files, addresses) {
  if (addresses.length === files.length) {
    return files.map((file, i) => (file.uri === addresses[i] ? file : { ...file, uri: addresses[i] }));
  }
  const left = [...addresses];
  return files.filter((file) => {
    const i = left.indexOf(file.uri);
    if (i >= 0) left.splice(i, 1);
    return i >= 0;
  });
}

// placed is a file, an agent or a skill with the place of its "@name" in the
// new text, because a mask moves what comes after it. The first "@name" of the
// old text is the first one of the new text, the second one is the second.
function placed(item, before, now) {
  const { mention, ...rest } = item;
  if (!mention?.text || now.slice(mention.start, mention.end) === mention.text) return item;
  let start = now.indexOf(mention.text);
  for (let i = before.indexOf(mention.text); i >= 0 && i < mention.start && start >= 0; i = before.indexOf(mention.text, i + 1)) {
    start = now.indexOf(mention.text, start + 1);
  }
  return start < 0 ? rest : { ...rest, mention: { ...mention, start, end: start + mention.text.length } };
}

// bodyOf reads the body of a request, or returns null when it is no text. A body
// can be read once, and OpenCode and other plugins still need it, so a copy is
// read.
async function bodyOf(request) {
  const decoders = {
    '': (bytes) => bytes,
    identity: (bytes) => bytes,
    gzip: zlib.gunzipSync,
    'x-gzip': zlib.gunzipSync,
    deflate: zlib.inflateSync,
    br: zlib.brotliDecompressSync,
    zstd: zlib.zstdDecompressSync,
  };
  try {
    let bytes = new Uint8Array(await request.clone().arrayBuffer());
    const codings = (request.headers.get('content-encoding') ?? '').toLowerCase().split(',');
    for (const name of codings.reverse()) bytes = decoders[name.trim()](bytes);
    return new TextDecoder('utf-8', { fatal: true }).decode(bytes);
  } catch {
    return null;
  }
}

// refusal answers a request in the place of the provider. The status and the
// header say that sending it again does not help, and every provider's reader
// finds the text in one of the fields.
function refusal(message) {
  const error = { type: 'invalid_request_error', code: 'claimtag', message };
  return new Response(JSON.stringify({ type: 'error', error, message }), {
    status: 400,
    headers: { 'content-type': 'application/json', 'x-should-retry': 'false' },
  });
}

// ---- OpenCode 1 and Kilo Code ----

// Here a hook gets the very object that is used afterwards and has to change it
// in place. An error refuses a call, a prompt or a request.
async function version1({ client, directory: cwd }) {
  // Nothing waits for the message, and nothing fails without it.
  const say = (message) => {
    Promise.resolve()
      .then(() => client.tui.showToast({ body: { message, variant: 'warning' } }))
      .catch(() => {});
  };
  const inPlace = (question, limit) => check({ cwd, ...question }, limit, say, true);
  const prompt = async (_, output) => {
    await inPlace({ event: 'prompt', parts: output.parts }, QUICK);
  };
  // Older versions do not tell the hook after a call what the call was.
  const calls = new Map();
  const noteFor = notes();

  return {
    'chat.message': prompt,
    'command.execute.before': prompt,

    'tool.execute.before': async ({ tool, callID }, output) => {
      const input = output.args;
      await inPlace({ event: 'before', tool, input }, QUICK);
      calls.set(callID, input);
      // A call that fails never gets to the hook after it.
      if (calls.size > 200) calls.delete(calls.keys().next().value);
    },

    'tool.execute.after': async ({ tool, callID, args }, output) => {
      const input = args ?? calls.get(callID);
      calls.delete(callID);
      if (!isObject(output)) return; // a subagent that failed has none
      try {
        const now = await inPlace({ event: 'after', tool, input, output }, LONG);
        for (const [key, value] of Object.entries(noted(output, now.note))) if (output[key] !== value) put(output, key, value);
      } catch (error) {
        // OpenCode's own tools answer with a text, an MCP server with parts.
        // The title and the metadata are for the screen, not for the model.
        const text = instead(error);
        if (Array.isArray(output.content)) output.content = [{ type: 'text', text }];
        else output.output = text;
        if (output.attachments) output.attachments = [];
      }
    },

    'experimental.chat.messages.transform': async (_, output) => {
      await inPlace({ event: 'request', messages: output.messages }, LONG);
    },

    'experimental.chat.system.transform': async ({ sessionID }, output) => {
      await inPlace({ event: 'request', system: output.system }, LONG);
      const note = await noteFor(sessionID, cwd, say);
      if (note && !output.system.includes(note)) output.system.push(note);
    },
  };
}
