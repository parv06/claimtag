// The fields of a page: what stands in them, and how to change it so that
// the page's own editor notices.
import { cleanHtml, textAsHtml } from './clean-html';
import { apply, inOrder, type Edit } from './edits';

export type Field = HTMLElement;

const TYPES = ['text', 'search', 'url', 'email', 'tel', ''];

// The two kinds of text field that are left alone. A site that asks for a
// password needs the original, and a mask is not a number.
const ALONE = ['password', 'number'];

export function plain(el: Element): el is HTMLTextAreaElement | HTMLInputElement {
  return el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement;
}

// editable returns the field that an event is about. path is the event's
// composedPath: it leads into the parts of a page that hide their inside.
export function editable(path: EventTarget[]): Field | null {
  const first = path[0];
  const el = first instanceof HTMLElement ? first : first instanceof Node ? first.parentElement : null;
  if (!el) return null;
  if (el instanceof HTMLTextAreaElement) return el;
  if (el instanceof HTMLInputElement) return TYPES.includes(el.type) ? el : null;
  if (!el.isContentEditable) return null;
  // The whole editor and not the paragraph in it.
  let host = el;
  while (host.parentElement?.isContentEditable) host = host.parentElement;
  return host;
}

// leftAlone says whether an event is about a field of those two kinds.
export function leftAlone(path: EventTarget[]): boolean {
  const el = path[0];
  return el instanceof HTMLInputElement && ALONE.includes(el.type);
}

interface Reading {
  text: string;
  parts: { node: Text; at: number }[]; // where each piece of text begins
}

const LINE = /^(?:block|flex|grid|list-item|table|table-row|flow-root)/;

// read returns a field's text the way a person sees it: with a line break
// between two paragraphs, and none between two words in different type.
export function read(el: Field): Reading {
  if (plain(el)) return { text: el.value, parts: [] };
  const parts: Reading['parts'] = [];
  let text = '';
  const lines = new Map<Element, boolean>();
  const isLine = (e: Element) => {
    let is = lines.get(e);
    if (is === undefined) lines.set(e, (is = LINE.test(getComputedStyle(e).display)));
    return is;
  };
  const walk = (node: Node) => {
    for (let child = node.firstChild; child; child = child.nextSibling) {
      if (child instanceof Text) {
        parts.push({ node: child, at: text.length });
        text += child.data;
      } else if (child instanceof HTMLBRElement) {
        text += '\n';
      } else if (child instanceof Element) {
        const line = isLine(child);
        if (line && text !== '' && !text.endsWith('\n')) text += '\n';
        walk(child);
        if (line && text !== '' && !text.endsWith('\n')) text += '\n';
      }
    }
  };
  walk(el);
  return { text: text.endsWith('\n') ? text.slice(0, -1) : text, parts };
}

export const textOf = (el: Field): string => read(el).text;

function selectionIn(el: Field): Selection | null {
  const root = el.getRootNode() as Document | (ShadowRoot & { getSelection?: () => Selection | null });
  return ('getSelection' in root && root.getSelection ? root.getSelection() : null) ?? el.ownerDocument.getSelection();
}

// spot finds a place in the text again in the page.
function spot(r: Reading, place: number, end: boolean): [Text, number] | null {
  for (let i = r.parts.length - 1; i >= 0; i--) {
    const p = r.parts[i]!;
    if (p.at < place || (p.at === place && !end) || i === 0) {
      const off = place - p.at;
      return off < 0 || off > p.node.data.length ? null : [p.node, off];
    }
  }
  return null;
}

const soon = () => new Promise<void>((r) => setTimeout(r, 0));

// put replaces one stretch of a rich field.
async function put(el: Field, r: Reading, e: Edit): Promise<void> {
  const from = spot(r, e.start, false);
  const to = spot(r, e.end, true);
  const selection = selectionIn(el);
  if (!from || !to || !selection) return;
  const range = el.ownerDocument.createRange();
  range.setStart(...from);
  range.setEnd(...to);
  selection.removeAllRanges();
  selection.addRange(range);
  await soon(); // an editor learns of a new selection a moment later
  // An editor that keeps the text in a model of its own changes the model
  // when it is told what is about to be typed, and stops the browser from
  // doing it. Every other one follows what the browser does.
  const about = new InputEvent('beforeinput', {
    bubbles: true, cancelable: true, composed: true, inputType: 'insertText', data: e.with, targetRanges: [new StaticRange(range)],
  } as InputEventInit);
  if (!from[0].dispatchEvent(about)) return soon();
  if (el.ownerDocument.execCommand('insertText', false, e.with)) return;
  range.deleteContents();
  range.insertNode(el.ownerDocument.createTextNode(e.with));
  el.dispatchEvent(new InputEvent('input', { bubbles: true, composed: true, inputType: 'insertReplacementText', data: e.with }));
}

function count(text: string, value: string): number {
  let n = 0;
  for (let at = text.indexOf(value); at >= 0; at = text.indexOf(value, at + value.length)) n++;
  return n;
}

// change makes the edits in a field, and says whether all of what was to go
// is gone. The cursor stays where the user has it.
export async function change(el: Field, list: Edit[]): Promise<boolean> {
  const edits = inOrder(list);
  const was = read(el);
  if (edits.length === 0) return true;
  const want = apply(was.text, edits);
  const shifted = (place: number) => {
    let to = place;
    for (const e of edits) if (e.end <= place) to += e.with.length - (e.end - e.start);
    return to;
  };

  if (plain(el)) {
    let cursor: number | null = null;
    try {
      cursor = el.selectionEnd;
      if ((el.getRootNode() as Document | ShadowRoot).activeElement === el) {
        for (const e of [...edits].reverse()) {
          el.setSelectionRange(e.start, e.end);
          el.ownerDocument.execCommand('insertText', false, e.with);
        }
      }
    } catch {
      /* a field of type "email" has no selection */
    }
    if (el.value !== want) {
      // The setter of the element itself: a framework puts its own in front
      // of it, and would take the change for one it has made.
      const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
      Object.getOwnPropertyDescriptor(proto, 'value')?.set?.call(el, want);
      el.dispatchEvent(new InputEvent('input', { bubbles: true, composed: true, inputType: 'insertReplacementText' }));
    }
    if (cursor !== null && el.value === want) {
      const at = shifted(cursor);
      el.setSelectionRange(at, at);
    }
    return el.value === want;
  }

  const selection = selectionIn(el);
  const focus = selection?.focusNode instanceof Text ? was.parts.find((p) => p.node === selection.focusNode) : undefined;
  const cursor = focus ? focus.at + selection!.focusOffset : was.text.length;
  for (const e of [...edits].reverse()) {
    // The editor may have drawn its text anew after the last change.
    const now = read(el);
    const value = was.text.slice(e.start, e.end);
    const at = now.text.slice(e.start, e.end) === value ? e.start : now.text.lastIndexOf(value);
    if (at >= 0) await put(el, now, { ...e, start: at, end: at + value.length });
  }
  await soon();
  const now = read(el);
  const at = spot(now, Math.min(shifted(cursor), now.text.length), true);
  if (at) selection?.collapse(...at);
  if (now.text === want) return true;
  // An editor may tidy up spaces. What counts is that the values are gone.
  return edits.every((e) => {
    const value = was.text.slice(e.start, e.end);
    const here = edits.filter((o) => was.text.slice(o.start, o.end) === value).length;
    return count(now.text, value) <= count(was.text, value) - here;
  });
}

// cursorPlace is the element that the cursor is in.
function cursorPlace(el: Field): Element {
  const at = selectionIn(el)?.focusNode;
  return (at && el.contains(at) ? (at instanceof Element ? at : at.parentElement) : null) ?? el;
}

// plainOnly says whether no formatted text belongs in a place: because of
// contenteditable="plaintext-only", or of a style that says the same.
function plainOnly(place: Element): boolean {
  if (place.closest<HTMLElement>('[contenteditable]')?.contentEditable === 'plaintext-only') return true;
  return getComputedStyle(place).getPropertyValue('-webkit-user-modify') === 'read-write-plaintext-only';
}

// linesCount says whether a line break in the text is one on the screen, too.
const linesCount = (place: Element) => !/^(normal|nowrap)?$/.test(getComputedStyle(place).whiteSpace);

// insert puts text into a field at the cursor. html is the same text with its
// format, in the words of the page that it was copied from. That page may mean
// harm, and insertHTML runs what the browser's own paste would take out. So it
// never gets html itself, only what cleanHtml makes of it.
//
// insertText makes a block of every line, and a page that asks for the text of
// the field then gets all lines in one. The browser's own paste makes blocks
// only where a line break in the text does not count. So elsewhere, and in
// every field for plain text, the lines go in as they are.
export function insert(el: Field, text: string, html?: string) {
  el.focus();
  const doc = el.ownerDocument;
  if (!plain(el)) {
    const place = cursorPlace(el);
    const noFormat = plainOnly(place);
    try {
      const formatted = html && !noFormat ? cleanHtml(html) : '';
      const lines = text.includes('\n') && (noFormat || linesCount(place)) ? textAsHtml(text) : '';
      if ((formatted || lines) && doc.execCommand('insertHTML', false, formatted || lines)) return;
    } catch {
      /* a site can forbid it (Trusted Types): then the text goes in without */
    }
  }
  if (doc.execCommand('insertText', false, text)) return;
  if (plain(el)) {
    el.setRangeText(text, el.selectionStart ?? el.value.length, el.selectionEnd ?? el.value.length, 'end');
    el.dispatchEvent(new InputEvent('input', { bubbles: true, composed: true, inputType: 'insertFromPaste', data: text }));
  }
}

// cursorAt puts the cursor where something was dropped.
export function cursorAt(el: Field, x: number, y: number) {
  const doc = el.ownerDocument as Document & {
    caretPositionFromPoint?: (x: number, y: number) => { offsetNode: Node; offset: number } | null;
  };
  const place = doc.caretPositionFromPoint?.(x, y);
  const range = place ? null : doc.caretRangeFromPoint?.(x, y);
  const node = place?.offsetNode ?? range?.startContainer;
  const offset = place?.offset ?? range?.startOffset ?? 0;
  if (!node) return;
  if (plain(el)) {
    if (node === el) el.setSelectionRange(offset, offset);
  } else if (el.contains(node)) {
    selectionIn(el)?.collapse(node, offset);
  }
}
