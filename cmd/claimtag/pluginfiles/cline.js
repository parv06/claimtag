// Cline runs a plugin in a thread or a program of its own, hands it copies and
// gives each hook three seconds. A hook that is late or throws is passed over,
// and after five of those Cline turns the plugin off. So claimtag has less time
// here than elsewhere, and nothing is thrown.
const LIMIT = 2_500;

let cwd;
let say = () => {};
let told = false;

export default {
  // Of two plugins with one name Cline runs the later one, so the plugin of a
  // project has a name of its own.
  name: STRICT ? 'claimtag' : 'claimtag-project',
  manifest: { capabilities: ['hooks'] },

  setup(_, ctx) {
    cwd = ctx?.cwd ?? process.cwd();
    say = (text) => ctx?.logger?.log(text);
  },

  hooks: {
    // The note for the model stays in the session, so once is enough.
    async beforeRun() {
      if (told) return undefined;
      const note = await greeting(cwd, LIMIT, say);
      if (!note) return undefined;
      told = true;
      return { appendContext: note };
    },

    async beforeTool({ toolCall, input }) {
      try {
        await check({ event: 'before', cwd, tool: toolCall.toolName, input }, LIMIT, say);
        return undefined;
      } catch (error) {
        return { skip: true, reason: error.message };
      }
    },

    async afterTool({ toolCall, input, result }) {
      try {
        const own = bytesOf(result.output);
        const { output, note } = await check({ event: 'after', cwd, tool: toolCall.toolName, input, output: own }, LIMIT, say);
        const answer = {};
        if (output !== own) answer.result = { ...result, output };
        if (note) answer.appendContext = String(note);
        return answer;
      } catch (error) {
        return { result: { output: { error: instead(error) }, isError: true } };
      }
    },

    // What is changed here is changed for this one request. Cline takes no
    // other system prompt, so claimtag refuses a request with a secret in that.
    async beforeModel({ request }) {
      try {
        const own = bytesOf(request.messages);
        const { messages } = await check({ event: 'request', cwd, messages: own, system: request.systemPrompt }, LIMIT, say);
        return messages === own ? undefined : { messages };
      } catch (error) {
        return { stop: true, reason: error.message };
      }
    },
  },
};

// bytesOf returns a value with bytes where Cline had bytes. What Cline cannot
// hand over as it is goes through JSON, and there the bytes of a picture turn
// into an object with a number for every byte.
function bytesOf(value) {
  if (value === null || typeof value !== 'object' || ArrayBuffer.isView(value)) return value;
  const entries = Object.entries(value);
  if (!Array.isArray(value) && entries.length >= 64 && entries.every(([key, item], i) => key === String(i) && Number.isInteger(item) && item >= 0 && item < 256)) {
    return Uint8Array.from(entries, ([, item]) => item);
  }
  const inner = entries.map(([key, item]) => [key, bytesOf(item)]);
  if (inner.every(([key, item]) => item === value[key])) return value;
  return Array.isArray(value) ? inner.map(([, item]) => item) : Object.fromEntries(inner);
}
