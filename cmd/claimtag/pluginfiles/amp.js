export const description = 'Takes secrets out of what tools return, and stops messages and tool calls that would show one to the model. It asks the program claimtag on this computer.';

// How long claimtag may take, in milliseconds. It gives up by itself earlier.
const QUICK = 10_000;
const LONG = 20_000;

// Amp hands a hook a copy and takes what the hook returns. What it does with a
// hook that throws is not described, so none of these does.
export default function claimtag(amp) {
  const root = amp.system.workspaceRoot;
  const cwd = root ? amp.helpers.filePathFromURI(root) : process.cwd();
  // There may be nobody who could read the message ("amp -x").
  const sayIn = (ctx) => (text) => {
    done(() => ctx.logger.log(text));
    done(() => ctx.ui.notify(text));
  };

  amp.on('tool.call', async ({ tool, input }, ctx) => {
    try {
      await check({ event: 'before', cwd, tool, input }, QUICK, sayIn(ctx));
      return { action: 'allow' };
    } catch (error) {
      return { action: 'reject-and-continue', message: error.message };
    }
  });

  amp.on('tool.result', async ({ tool, input, status, error, output }, ctx) => {
    if (error === undefined && output === undefined) return undefined;
    // The model gets the text of an error, too.
    const own = status === 'done' ? output : { error, output };
    try {
      const { output: now, note } = await check({ event: 'after', cwd, tool, input, output: own }, LONG, sayIn(ctx));
      const shown = noted(now, note);
      if (shown === own) return undefined;
      return status === 'done' ? { status, output: shown } : { status, ...shown };
    } catch (failure) {
      const text = instead(failure);
      return { status: status === 'done' ? 'error' : status, error: text, output: text };
    }
  });

  // A plugin cannot change or remove a message, it can only keep Amp from
  // starting to work on it. The message stays in the thread, and Amp sends the
  // whole thread with the next one. So the older messages are looked at again
  // after a stop, and in a thread that this process has not seen before: it may
  // have been stopped there before Amp was started anew.
  const threads = new Map(); // by id: 'clean' or 'stopped'
  const told = new Set();

  amp.on('agent.start', async ({ thread, id, message }, ctx) => {
    const say = sayIn(ctx);
    const before = threads.get(thread.id);
    try {
      const older = before === 'clean' ? [] : await olderTexts(ctx.thread, id, before === 'stopped');
      await check({ event: 'prompt', cwd, text: [message, ...older].join('\n\n'), files: [] }, QUICK, say);
      threads.set(thread.id, 'clean');
    } catch (error) {
      threads.set(thread.id, 'stopped');
      const over = await done(() => ctx.thread.cancel());
      if (!over) say(`${error.message} But Amp did not let claimtag stop the message, so the model may have it.`);
      else if (error.message === STOPPED) say(STOPPED);
      else say(`${error.message} As long as the message is in this thread, Amp would send it with the next one: edit it, or start a new thread.`);
      return {};
    }
    // The note for the model stays in the thread, so once is enough.
    if (told.has(thread.id)) return {};
    const note = await greeting(cwd, QUICK, say);
    if (!note) return {};
    told.add(thread.id);
    return { message: { content: note } };
  });
}

// olderTexts returns what the user wrote in a thread before the message with the
// given id. Amp hands out twenty messages at a time. When it does not and one of
// them was stopped, that one counts as being there still.
async function olderTexts(thread, message, stopped) {
  const texts = new Map();
  try {
    for (let known = -1; known < texts.size; ) {
      known = texts.size;
      for (const { id, role, content } of await thread.messages({ from: 'end', offset: known, limit: 20 })) {
        texts.set(id, role === 'user' ? content.map((part) => part.text ?? '').join('\n') : '');
      }
    }
  } catch {
    if (stopped) throw new Error('claimtag stopped a message in this thread and cannot see whether it is still there.');
  }
  texts.delete(message);
  return [...texts.values()].filter(Boolean);
}

// done does something and says whether it worked.
async function done(action) {
  try {
    await action();
    return true;
  } catch {
    return false;
  }
}
