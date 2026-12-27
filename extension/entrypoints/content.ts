import { apply, names, type Edit } from '../lib/edits';
import { change, cursorAt, editable, insert, leftAlone, plain, textOf, type Field } from '../lib/fields';
import { contentOf, hasNoText, transferOf } from '../lib/files';
import { arrive } from '../lib/here';
import type { Checked, CheckedFile, CheckFile, CheckRequest, How, Leave } from '../lib/messages';
import { Notices } from '../lib/notice';
import { AI_SITES, covers } from '../lib/sites';

// The page script. It holds back what is pasted, dropped, attached or typed,
// asks the background worker what is a secret in it, and hands on the rest.
// It has no secret and no list of secrets. What the user said to leave as it
// is, it remembers until the page is closed.

const MIN = 8; // shorter text is not checked
const PAUSE = 400; // milliseconds without a key before typed text is checked

// What is on its way into the page.
interface Load {
  strings: [string, string][]; // type and data, as in a DataTransfer
  files: File[];
}

// Looked is a load after the check, in two forms.
interface Looked {
  known: Edit[];
  guesses: Edit[];
  values: string[]; // what the guesses are about
  unsure: string[];
  asIs: Load; // with masks for the secrets in the vault
  safe: Load | null; // with a note for everything else, too. null: nothing is left
}

export default defineContentScript({
  matches: AI_SITES,
  runAt: 'document_start',
  allFrames: true,
  matchAboutBlank: true,
  matchOriginAsFallback: true,
  main() {
    const state = arrive(document.head ? 'late' : 'start'); // without a head no script of the page has run
    if (!state) return;
    const notices = new Notices();
    const ours = new WeakSet<Event>(); // events this script sent itself
    const checked = new WeakMap<Field, string>(); // field → the text last checked
    const fields = new Set<Field>(); // fields the user has been in
    const left = new Set<string>(); // values the user said to leave as they are
    const questions = new Map<Field, { text: string; close: () => void }>();
    const groups = new WeakMap<Field, number>(); // field → the group of what is found in it, until nothing is

    // On the window and before the page's own scripts have run: a listener
    // that comes later is not called for an event that is held back here.
    function on<K extends keyof WindowEventMap>(type: K, run: (e: WindowEventMap[K]) => void) {
      window.addEventListener(type, (e) => (!state!.on || ours.has(e) || notices.ours(e) ? undefined : run(e)), true);
    }

    // Nobody can take a script out of an open page. When the user takes the
    // permission for the site away, it has to stop by itself. It keeps its
    // place before the page's own listeners, for the case that it comes back.
    chrome.runtime.onMessage.addListener((msg: Leave) => {
      if (msg.kind !== 'leave' || !covers(msg.gone, self.origin) || covers(msg.still, self.origin)) return;
      state.on = false;
      for (const q of questions.values()) q.close();
      questions.clear();
    });

    function hold(e: Event) {
      e.preventDefault();
      e.stopImmediatePropagation();
    }

    // give sends an event of our own. It says whether the page left it to
    // the browser to do something with it.
    function give(target: EventTarget, e: Event): boolean {
      ours.add(e);
      return target.dispatchEvent(e);
    }

    async function ask(text: string, how: How, group: number, name?: string): Promise<Checked> {
      const nothing: Checked = { allowed: false, known: [], guesses: [] };
      if (text.length < MIN) return nothing;
      let res: Checked | null = null;
      try {
        const req: CheckRequest = { kind: 'check', text, how, name, group, left: [...left].filter((v) => text.includes(v)) };
        res = (await chrome.runtime.sendMessage(req)) as Checked | null;
      } catch {
        /* the extension was updated, switched off or removed */
      }
      if (!res) return { ...nothing, unsure: 'claimtag was updated or switched off. Reload this page.' };
      if (res.tell) notices.tell(res.tell);
      return res;
    }

    // askAbout looks into a file that is not plain text. It returns what the
    // user has to know before the file may go.
    const told = new Set<string>(); // files that were said not to be looked through
    async function askAbout(f: File, data: Uint8Array, how: How, group: number): Promise<string> {
      let res: CheckedFile | null = null;
      try {
        let letters = '';
        for (let i = 0; i < data.length; i += 0x8000) letters += String.fromCharCode(...data.subarray(i, i + 0x8000));
        const req: CheckFile = { kind: 'check-file', name: f.name, data: btoa(letters), how, group };
        res = (await chrome.runtime.sendMessage(req)) as CheckedFile | null;
      } catch {
        /* the extension was updated, switched off or removed */
      }
      if (!res) return 'claimtag was updated or switched off. Reload this page.';
      if (res.tell) notices.tell(res.tell);
      if (res.found.length > 0) {
        const more = res.found.length > 4 ? `; and ${res.found.length - 4} more files in it` : '';
        return `${f.name} holds ${res.found.slice(0, 4).join('; ')}${more}. Nothing can be masked inside such a file.`;
      }
      if (res.unsure) return `${f.name}: ${res.unsure}`;
      if (res.left.length > 0 && !told.has(f.name)) {
        told.add(f.name);
        const more = res.left.length > 3 ? ` and ${res.left.length - 3} more` : '';
        notices.tell(`claimtag could not look through: ${res.left.slice(0, 3).join('; ')}${more}.`);
      }
      return '';
    }

    // ---- what comes in as a whole: paste, drop, files ----------------------

    function stringsOf(data: DataTransfer): Load['strings'] {
      return [...data.types].filter((t) => t !== 'Files').map((t) => [t, data.getData(t)]);
    }

    function worthALook(load: Load, path: EventTarget[] = []): boolean {
      if (load.files.some((f) => !hasNoText(f))) return true;
      return !leftAlone(path) && load.strings.some(([, data]) => data.length >= MIN);
    }

    async function lookAt(load: Load, how: How): Promise<Looked> {
      const group = Math.random();
      const out: Looked = { known: [], guesses: [], values: [], unsure: [], asIs: load, safe: load };
      const note = (text: string, res: Checked) => {
        out.known.push(...res.known);
        out.guesses.push(...res.guesses);
        out.values.push(...res.guesses.map((g) => text.slice(g.start, g.end)));
        if (res.unsure && !out.unsure.includes(res.unsure)) out.unsure.push(res.unsure);
      };

      // Every form of the clipboard is looked at: the formatted one can hold
      // text that the plain one does not show. If there is something in any
      // of them, only the plain text goes on.
      let strings = load.strings;
      let safeStrings = load.strings;
      const answers = await Promise.all(load.strings.map(([, data]) => ask(data, how, group)));
      if (answers.some((a) => a.known.length + a.guesses.length > 0)) {
        let text = load.strings.find(([type]) => type === 'text/plain')?.[1] ?? '';
        let res = answers[load.strings.findIndex(([type]) => type === 'text/plain')];
        if (!res) {
          const html = load.strings.find(([type]) => type === 'text/html')?.[1] ?? '';
          text = new DOMParser().parseFromString(html, 'text/html').body.textContent ?? '';
          res = await ask(text, how, group);
        }
        if (answers.some((a) => a.known.length > 0)) strings = [['text/plain', apply(text, res.known)]];
        safeStrings = [['text/plain', apply(text, [...res.known, ...res.guesses])]];
      }
      load.strings.forEach(([, data], i) => note(data, answers[i]!));

      const asIs: File[] = [];
      const safe: File[] = [];
      for (const f of load.files) {
        if (hasNoText(f)) {
          asIs.push(f);
          safe.push(f);
          continue;
        }
        const content = await contentOf(f);
        if (!('text' in content)) {
          asIs.push(f);
          const why = 'packed' in content ? await askAbout(f, content.packed, how, group) : `${f.name} is over ${content.tooLarge} and was not looked through.`;
          if (why) out.unsure.push(why);
          else safe.push(f);
          continue;
        }
        const res = await ask(content.text, how, group, f.name);
        note(content.text, res);
        const copy = (edits: Edit[]) => (edits.length === 0 ? f : new File([apply(content.text, edits)], f.name, { type: f.type, lastModified: f.lastModified }));
        asIs.push(copy(res.known));
        if (!res.unsure) safe.push(copy([...res.known, ...res.guesses]));
      }
      out.asIs = { strings, files: asIs };
      const nothingLeft = load.files.length > 0 ? safe.length === 0 : out.unsure.length > 0 && out.guesses.length === 0;
      out.safe = nothingLeft ? null : { strings: safeStrings, files: safe };
      return out;
    }

    // take holds what comes in until it has been looked at.
    const looking = new Set<Promise<void>>();
    function take(load: Load, how: How, then: (l: Looked) => void) {
      const work = lookAt(load, how).then(then).finally(() => looking.delete(work));
      looking.add(work);
    }

    // settle hands a load on, after a question where one is needed.
    function settle(what: string, use: string, l: Looked, go: (load: Load) => void) {
      if (l.guesses.length === 0 && l.unsure.length === 0) {
        go(l.asIs);
        if (l.known.length > 0) notices.tell(`claimtag put a mask in place of: ${names(l.known)}`);
        return;
      }
      const say = [
        l.guesses.length > 0 ? `${what} looks like it holds: ${names(l.guesses)}.` : `${what} was held back.`,
        ...l.unsure,
        l.known.length > 0 ? `In any case, a mask goes in place of: ${names(l.known)}.` : '',
      ];
      const copy = l.asIs.files.length > 0;
      const safe = l.safe;
      notices.ask(say.filter(Boolean).join(' '), [
        ...(safe && l.guesses.length > 0 ? [{ label: copy ? 'Use a masked copy' : `${use} masked`, run: () => go(safe) }] : []),
        {
          label: copy ? 'Use the file as it is' : `${use} as it is`,
          run: () => {
            for (const v of l.values) left.add(v);
            go(l.asIs);
          },
        },
        { label: 'Cancel', run: () => {} },
      ]);
    }

    on('paste', (e) => {
      const data = e.clipboardData;
      if (!data) return;
      const load: Load = { strings: stringsOf(data), files: [...data.files] };
      const path = e.composedPath();
      if (!worthALook(load, path)) return;
      const el = editable(path);
      const target = path[0]!;
      // The answer comes later, so the page and the browser get nothing now.
      hold(e);
      take(load, 'paste', (l) =>
        settle(load.files.length > 0 ? 'This file' : 'This paste', 'Insert', l, (ok) => {
          const text = ok.strings.find(([type]) => type === 'text/plain')?.[1] ?? '';
          const html = ok.strings.find(([type]) => type === 'text/html')?.[1];
          // Many sites do their own thing with a paste: they turn a long one
          // into an attachment, or take a picture out of it. So they get one.
          const again = new ClipboardEvent('paste', { bubbles: true, cancelable: true, composed: true, clipboardData: transferOf(ok.files, ok.strings) });
          const whole = again.clipboardData?.getData('text/plain') === text;
          if (whole && !give(target, again)) return;
          if (el && text !== '') insert(el, text, html);
        }),
      );
    });

    let inside = false; // something that is in the page already is being dragged
    on('dragstart', () => void (inside = true));
    on('dragend', () => void (inside = false));
    on('drop', (e) => {
      const data = e.dataTransfer;
      if (!data || inside) return;
      if ([...data.items].some((i) => i.webkitGetAsEntry?.()?.isDirectory)) {
        hold(e);
        notices.tell('claimtag held back a folder: it cannot look through what is in it here. Drop the files themselves, or switch claimtag off for this site.');
        return;
      }
      const load: Load = { strings: stringsOf(data), files: [...data.files] };
      const path = e.composedPath();
      if (!worthALook(load, path)) return;
      const el = editable(path);
      const target = path[0]!;
      const { clientX, clientY, screenX, screenY } = e;
      hold(e);
      take(load, 'drop', (l) =>
        settle(load.files.length > 0 ? 'A dropped file' : 'This drop', 'Insert', l, (ok) => {
          const again = new DragEvent('drop', { bubbles: true, cancelable: true, composed: true, clientX, clientY, screenX, screenY, dataTransfer: transferOf(ok.files, ok.strings) });
          if (!give(target, again)) return;
          // A file button takes what is dropped on it, one file or several.
          if (target instanceof HTMLInputElement && target.type === 'file' && ok.files.length > 0) {
            target.files = transferOf(target.multiple ? ok.files : ok.files.slice(0, 1)).files;
            return filled(target);
          }
          if (!el) return;
          const text = ok.strings.find(([type]) => type === 'text/plain')?.[1] ?? '';
          if (text === '') return;
          el.focus();
          cursorAt(el, clientX, clientY);
          insert(el, text, ok.strings.find(([type]) => type === 'text/html')?.[1]);
        }),
      );
    });

    // filled tells the page that there are files in a file button. The browser
    // sends two events.
    function filled(input: HTMLInputElement) {
      give(input, new Event('input', { bubbles: true, composed: true }));
      give(input, new Event('change', { bubbles: true }));
    }

    // A file chosen with the file button.
    const turns = new WeakMap<HTMLInputElement, number>();
    const waiting = new WeakSet<HTMLInputElement>();
    function chosen(e: Event) {
      const input = e.composedPath()[0];
      if (!(input instanceof HTMLInputElement) || input.type !== 'file') return;
      if (e.type === 'change' && waiting.has(input)) return hold(e); // the first event has it
      const files = [...(input.files ?? [])];
      if (!worthALook({ strings: [], files })) return;
      hold(e);
      const turn = (turns.get(input) ?? 0) + 1;
      turns.set(input, turn);
      waiting.add(input);
      // Until then the page finds no file there, however it looks.
      if (!input.webkitdirectory) input.value = '';
      take({ strings: [], files }, 'drop', (l) => {
        if (turns.get(input) !== turn) return; // another file was chosen meanwhile
        waiting.delete(input);
        settle(files.length > 1 ? 'A chosen file' : 'The chosen file', 'Use', l, (ok) => {
          if (!input.webkitdirectory || ok.files.some((f, i) => f !== files[i])) input.files = transferOf(ok.files).files;
          filled(input);
        });
      });
    }
    on('change', chosen);

    // ---- typing ------------------------------------------------------------

    function settled(el: Field): boolean {
      if (questions.has(el)) return false;
      const text = textOf(el);
      return text.length < MIN || checked.get(el) === text;
    }

    function groupOf(el: Field): number {
      if (!groups.has(el)) groups.set(el, Math.random());
      return groups.get(el)!;
    }

    // checkField looks at what stands in a field. It says whether the user
    // has to see to something before the text may go.
    async function checkField(el: Field, how: How): Promise<boolean> {
      let changed = false;
      for (let round = 0; round < 6; round++) {
        const text = textOf(el);
        const question = questions.get(el);
        if (question) {
          if (question.text === text) return true;
          question.close();
          questions.delete(el);
        }
        if (text.length < MIN || checked.get(el) === text) return changed;
        const res = await ask(text, how, groupOf(el));
        // The user went on typing, or another look at the same text was
        // quicker and has asked already.
        if (textOf(el) !== text || questions.has(el)) continue;
        if (res.known.length > 0) {
          if (!(await change(el, res.known))) {
            notices.tell(`claimtag found ${names(res.known)} in this field and could not replace it here. Take it out before you send.`);
            return true;
          }
          changed = true;
          notices.tell(`claimtag put a mask in place of: ${names(res.known)}`);
          continue; // what else is in it is looked at in the text as it is now
        }
        if (res.guesses.length === 0 && !res.unsure) {
          checked.set(el, text);
          groups.delete(el);
          return changed;
        }
        const over = () => questions.delete(el);
        const close = notices.ask(
          [res.guesses.length > 0 ? `This text looks like it holds: ${names(res.guesses)}.` : 'This text was not looked through.', res.unsure ?? ''].filter(Boolean).join(' '),
          [
            ...(res.guesses.length > 0
              ? [
                  {
                    label: 'Mask it',
                    run: () => {
                      over();
                      void maskAll(el);
                    },
                  },
                ]
              : []),
            {
              label: 'Leave it',
              run: () => {
                over();
                for (const g of res.guesses) left.add(text.slice(g.start, g.end));
                checked.set(el, text);
              },
            },
          ],
        );
        questions.set(el, { text, close });
        return true;
      }
      return true; // it never stood still
    }

    async function maskAll(el: Field) {
      const res = await ask(textOf(el), 'type', groupOf(el));
      const done = await change(el, [...res.known, ...res.guesses]);
      if (!done) notices.tell(`claimtag could not replace ${names([...res.known, ...res.guesses])} here. Take it out before you send.`);
      void checkField(el, 'type');
    }

    const timers = new WeakMap<Field, ReturnType<typeof setTimeout>>();
    let composing = false; // a character is being put together, as in Japanese
    function later(el: Field) {
      clearTimeout(timers.get(el));
      timers.set(el, setTimeout(() => (composing ? later(el) : void checkField(el, 'type')), PAUSE));
    }
    on('compositionstart', () => void (composing = true));
    on('compositionend', () => void (composing = false));
    on('focusin', (e) => {
      const el = editable(e.composedPath());
      if (el) fields.add(el);
    });
    on('input', (e) => {
      chosen(e);
      const el = editable(e.composedPath());
      if (!el) return;
      fields.add(el);
      later(el);
    });

    // ---- sending -----------------------------------------------------------

    // underWay says whether something still has to get into the page: it is
    // being looked at, or the user is being asked about it.
    const underWay = () => looking.size > 0 || notices.asking;

    // mayGo says whether the page may send now. What was pasted, dropped or
    // chosen before comes first: whoever presses Enter right after a paste
    // means the message with it, and without this the page would get one half
    // of it now and the other half into the empty field.
    async function mayGo(list: () => Field[]): Promise<boolean> {
      const slow = setTimeout(() => notices.tell('claimtag is still looking through what you put in here. It goes on by itself.'), 1500);
      while (looking.size > 0) await Promise.allSettled(looking);
      clearTimeout(slow);
      const stopped = await Promise.all(list().map((el) => checkField(el, 'send')));
      if (!stopped.includes(true) && !notices.asking) return true;
      notices.shake(); // the user sees the question and sends again
      return false;
    }

    // Enter often sends the message. If the text changed since the last
    // check, Enter is held for the moment the check takes.
    on('keydown', (e) => {
      if (e.key !== 'Enter' || e.shiftKey || e.isComposing) return;
      const path = e.composedPath();
      const el = editable(path);
      if (!el || (settled(el) && !underWay())) return;
      hold(e);
      clearTimeout(timers.get(el));
      const { ctrlKey, metaKey, altKey } = e;
      void mayGo(() => [el]).then((ok) => {
        if (!ok) return;
        const again = new KeyboardEvent('keydown', {
          key: 'Enter', code: 'Enter', keyCode: 13, which: 13, bubbles: true, cancelable: true, composed: true, ctrlKey, metaKey, altKey,
        });
        if (!give(path[0]!, again) || ctrlKey || metaKey || altKey) return;
        // The page left the key to the browser, which acts only on a key
        // that the user pressed. So its part is done here.
        if (el instanceof HTMLInputElement) el.form?.requestSubmit();
        else el.ownerDocument.execCommand(plain(el) ? 'insertLineBreak' : 'insertParagraph');
      });
    });

    function open(within?: Node): Field[] {
      for (const el of fields) if (!el.isConnected) fields.delete(el);
      return [...fields].filter((el) => (!within || within.contains(el)) && !settled(el));
    }

    // A click can send, too, and no page says which button does. So while
    // there is text that has not been checked, or something is under way,
    // every click outside a field waits.
    on('click', (e) => {
      if (!e.isTrusted) return;
      const path = e.composedPath();
      if (editable(path)) return;
      if (open().length === 0 && !underWay()) return;
      hold(e);
      const { button, buttons, clientX, clientY, screenX, screenY, ctrlKey, shiftKey, altKey, metaKey, detail } = e;
      void mayGo(open).then((ok) => {
        if (!ok) return;
        give(path[0]!, new MouseEvent('click', {
          bubbles: true, cancelable: true, composed: true, view: window, button, buttons, clientX, clientY, screenX, screenY, ctrlKey, shiftKey, altKey, metaKey, detail,
        }));
      });
    });

    const passing = new WeakSet<HTMLFormElement>();
    on('submit', (e) => {
      const form = e.composedPath()[0];
      if (!(form instanceof HTMLFormElement) || passing.has(form)) return;
      if (open(form).length === 0) return;
      hold(e);
      const by = e.submitter;
      void mayGo(() => open(form)).then((ok) => {
        if (!ok) return;
        passing.add(form);
        form.requestSubmit(by);
        passing.delete(form);
      });
    });

    // In a page that was open before, the user can be in a field already.
    let at = document.activeElement;
    while (at?.shadowRoot?.activeElement) at = at.shadowRoot.activeElement;
    const el = at && editable([at]);
    if (el) fields.add(el);
  },
});
