// Cline runs a plugin in a program of its own, hands it copies and gives each
// hook three seconds. A hook that is late or throws is passed over, and after
// five of those in a row Cline turns the plugin off. So claimtag has less time
// here than elsewhere, and an error is thrown only to be seen: see tell.
const LIMIT = 2_500;

let cwd;
let log = () => {};
let greeted = false;

// Cline shows a person neither what a plugin writes into its log nor why it
// stopped a request. It does show the first error of a hook, and goes on as if
// nothing was answered. So claimtag throws one error, where no answer is lost.
// Later errors are not shown until Cline's background process ends, so the first
// one says where to look.
let news = '';
let told = false;

function say(text) {
  log(text);
  news ||= text;
}

function tell() {
  if (!news || told) return;
  told = true;
  throw new Error(`${news.replace(/\.$/, '')}. Cline shows only the first message of a plugin. When a later run is aborted, see: claimtag log`);
}

export default {
  // Of two plugins with one name Cline runs one only, so the plugin of a project
  // has a name of its own.
  name: STRICT ? 'claimtag' : 'claimtag-project',
  manifest: { capabilities: ['hooks'] },

  // An error in here is shown at every start and leaves the plugin out. The one
  // of a project has nothing to do on a computer without claimtag.
  setup(_, ctx) {
    cwd = ctx?.cwd ?? process.cwd();
    log = (text) => ctx?.logger?.log(text);
    if (STRICT) return;
    try {
      find(PROGRAM, process.env, process.platform, process.arch, homedir(), isFile);
    } catch (error) {
      throw new Error(`${error.message}, so nothing is checked in this project`);
    }
  },

  hooks: {
    // The note for the model stays in the session, so once is enough.
    async beforeRun() {
      const note = greeted ? undefined : await greeting(cwd, LIMIT, say);
      if (!note) return tell();
      greeted = true;
      return { appendContext: note };
    },

    afterRun: tell,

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
        const own = withoutPictures(result.output);
        const { output, note } = await check({ event: 'after', cwd, tool: toolCall.toolName, input, output: own }, LIMIT, say);
        const answer = {};
        if (output !== own) answer.result = { ...result, output: withPictures(output) };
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
        const own = withoutPictures(request.messages);
        const { messages } = await check({ event: 'request', cwd, messages: own, system: request.systemPrompt }, LIMIT, say);
        return messages === own ? undefined : { messages: withPictures(messages) };
      } catch (error) {
        log(error.message);
        if (!news || error.message !== STOPPED) news = error.message;
        return { stop: true, reason: error.message };
      }
    },
  },
};

// claimtag cannot read a picture. It only looks whether something from the vault
// is in the letters of one, and for large pictures that takes longer than Cline
// waits. So with more letters than this the pictures stay here.
const PICTURES = 400_000;

class Picture {
  constructor(own) {
    this.own = own;
  }

  toJSON() {
    return undefined;
  }
}

// What a PNG, a JPEG, a GIF and a WebP begin with, in base64.
const pictures = /^(iVBORw0KGgo|\/9j\/|R0lGOD|UklGR)/;

const isPicture = (owner, item) => owner.type === 'image' && typeof item === 'string' && pictures.test(item);

function letters(value) {
  if (value === null || typeof value !== 'object' || ArrayBuffer.isView(value)) return 0;
  return Object.values(value).reduce((sum, item) => sum + (isPicture(value, item) ? item.length : letters(item)), 0);
}

// withoutPictures puts a Picture in the place of each picture that stays here: a
// text in base64, or bytes. What Cline cannot hand over as it is goes through
// JSON, and there bytes turn into an object with a number for every byte.
function withoutPictures(value, many = letters(value) > PICTURES) {
  if (value === null || typeof value !== 'object') return value;
  if (ArrayBuffer.isView(value)) return new Picture(value);
  const entries = Object.entries(value);
  if (!Array.isArray(value) && entries.length >= 64 && entries.every(([key, item], i) => key === String(i) && Number.isInteger(item) && item >= 0 && item < 256)) {
    return new Picture(Uint8Array.from(entries, ([, item]) => item));
  }
  return replaced(value, entries, ([, item]) => (many && isPicture(value, item) ? new Picture(item) : withoutPictures(item, many)));
}

// withPictures puts them back.
function withPictures(value) {
  if (value instanceof Picture) return value.own;
  if (value === null || typeof value !== 'object' || ArrayBuffer.isView(value)) return value;
  return replaced(value, Object.entries(value), ([, item]) => withPictures(item));
}

// replaced returns the value itself when nothing in it is to be replaced.
function replaced(value, entries, by) {
  const now = entries.map((entry) => [entry[0], by(entry)]);
  if (now.every(([key, item]) => item === value[key])) return value;
  return Array.isArray(value) ? now.map(([, item]) => item) : Object.fromEntries(now);
}
