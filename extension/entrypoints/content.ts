import type { Found, How, MaskRequest, MaskResult } from '../lib/messages';
import { AI_SITES } from '../lib/sites';

// The page script. It watches paste, drop, file choice and typing in
// editable fields, and asks the background worker what to put there instead.
// It holds no secret and no list of secrets.

const MIN = 8; // shorter text is not checked
const MAX_FILE = 1 << 20; // larger files are not read
const TEXT_FILE = /\.(txt|env|json|ya?ml|toml|ini|cfg|conf|properties|md|csv|log|sh|py|js|ts|go|rb|php|java|xml|sql|tf|pem|key)$/i;

export default defineContentScript({
  matches: AI_SITES,
  runAt: 'document_start',
  allFrames: true,
  main() {
    const ours = new WeakSet<Event>(); // events this script sent itself
    const checked = new WeakMap<Element, string>(); // field → the text last checked

    function ask(text: string, how: How): Promise<MaskResult | null> {
      const req: MaskRequest = { kind: 'mask', text, how };
      return chrome.runtime.sendMessage(req).then(
        (r) => (r as MaskResult | null) ?? null,
        () => null, // the extension was reloaded or removed
      );
    }

    function editable(target: EventTarget | null): HTMLElement | null {
      let el = target instanceof Node ? (target instanceof HTMLElement ? target : target.parentElement) : null;
      if (!el) return null;
      if (el instanceof HTMLTextAreaElement) return el;
      if (el instanceof HTMLInputElement) {
        return ['text', 'search', 'url', 'email', 'tel', ''].includes(el.type) ? el : null;
      }
      const host = el.closest<HTMLElement>('[contenteditable=""],[contenteditable="true"],[contenteditable="plaintext-only"]');
      return host ?? null;
    }

    function insert(el: HTMLElement, text: string, html?: string) {
      el.focus();
      const isField = el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement;
      if (html && !isField && document.execCommand('insertHTML', false, html)) return;
      if (document.execCommand('insertText', false, text)) return;
      if (isField) {
        el.setRangeText(text, el.selectionStart ?? el.value.length, el.selectionEnd ?? el.value.length, 'end');
        el.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertFromPaste', data: text }));
      }
    }

    function fieldText(el: HTMLElement): string {
      return el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement ? el.value : (el.innerText ?? '');
    }

    // ---- the notice ------------------------------------------------------

    let noticeHost: HTMLElement | null = null;
    function notice(message: string, buttons: { label: string; run: () => void }[] = []) {
      noticeHost?.remove();
      const host = document.createElement('div');
      host.setAttribute('data-claimtag-notice', '');
      host.style.cssText = 'all:initial;position:fixed;right:16px;bottom:16px;z-index:2147483647';
      const root = host.attachShadow({ mode: 'open' });
      const box = document.createElement('div');
      box.setAttribute('role', 'status');
      box.style.cssText =
        'font:13px/1.4 system-ui,sans-serif;max-width:340px;padding:10px 12px;border-radius:8px;background:#1f2328;color:#fff;box-shadow:0 4px 16px rgba(0,0,0,.3)';
      const p = document.createElement('div');
      p.textContent = message;
      box.append(p);
      for (const b of buttons) {
        const btn = document.createElement('button');
        btn.textContent = b.label;
        btn.style.cssText = 'margin:8px 8px 0 0;padding:4px 10px;border:0;border-radius:6px;font:inherit;cursor:pointer;background:#fff;color:#1f2328';
        btn.addEventListener('click', () => {
          host.remove();
          b.run();
        });
        box.append(btn);
      }
      root.append(box);
      (document.body ?? document.documentElement).append(host);
      noticeHost = host;
      if (buttons.length === 0) setTimeout(() => host.remove(), 6000);
    }

    function names(found: Found[]): string {
      return found.map((f) => f.name).join(', ');
    }

    // deliver puts checked text into a field. In vault mode the masked text
    // goes in. In rules mode nothing goes in until the user has chosen.
    function deliver(el: HTMLElement, original: string, res: MaskResult | null, how: How, html?: string) {
      if (!res || res.found.length === 0) {
        insert(el, original, html);
      } else if (res.mode === 'vault') {
        insert(el, res.text);
        notice(`claimtag put a mask in place of: ${names(res.found)}`);
      } else {
        notice(`This ${how === 'drop' ? 'drop' : 'paste'} looks like it holds: ${names(res.found)}. ${res.note ?? ''}`, [
          { label: 'Insert masked', run: () => insert(el, res.offer ?? '') },
          { label: 'Insert as it is', run: () => insert(el, original, html) },
        ]);
      }
      checked.set(el, fieldText(el));
    }

    // ---- paste -----------------------------------------------------------

    document.addEventListener(
      'paste',
      (e) => {
        const el = editable(e.target);
        const text = e.clipboardData?.getData('text/plain') ?? '';
        if (!el || text.length < MIN) return;
        if ((e.clipboardData?.files.length ?? 0) > 0) return; // a pasted file or image is not text
        const html = e.clipboardData?.getData('text/html') || undefined;
        // The answer comes later, so the browser's own paste is stopped now
        // and the text is put in once it has been checked.
        e.preventDefault();
        e.stopImmediatePropagation();
        void ask(text, 'paste').then(async (res) => {
          // The formatted version of the clipboard can hold text the plain
          // version does not show. If a secret is in it, only the plain
          // text goes in.
          const rich = html && html.length >= MIN ? await ask(html, 'paste') : null;
          deliver(el, text, res, 'paste', rich && rich.found.length > 0 ? undefined : html);
        });
      },
      true,
    );

    // ---- drop ------------------------------------------------------------

    function isTextFile(f: File): boolean {
      return f.size <= MAX_FILE && (f.type.startsWith('text/') || f.type === 'application/json' || TEXT_FILE.test(f.name) || /^\.env/.test(f.name));
    }

    // checkFiles returns the files to hand on: each text file that held a
    // secret is replaced by a masked copy with the same name.
    async function checkFiles(files: File[], how: How): Promise<{ files: File[]; found: Found[]; offered: boolean }> {
      const out: File[] = [];
      const found: Found[] = [];
      let offered = false;
      for (const f of files) {
        if (!isTextFile(f)) {
          out.push(f);
          continue;
        }
        const text = await f.text();
        const res = text.length >= MIN ? await ask(text, how) : null;
        if (!res || res.found.length === 0) {
          out.push(f);
          continue;
        }
        found.push(...res.found);
        offered ||= res.mode === 'rules';
        const masked = res.mode === 'vault' ? res.text : (res.offer ?? '');
        out.push(new File([masked], f.name, { type: f.type, lastModified: f.lastModified }));
      }
      return { files: out, found, offered };
    }

    function transferOf(files: File[]): DataTransfer {
      const dt = new DataTransfer();
      for (const f of files) dt.items.add(f);
      return dt;
    }

    document.addEventListener(
      'drop',
      (e) => {
        if (ours.has(e) || !e.dataTransfer) return;
        const target = e.target as Element | null;
        const files = Array.from(e.dataTransfer.files);
        if (files.length > 0) {
          if (!files.some(isTextFile) || !target) return;
          e.preventDefault();
          e.stopImmediatePropagation();
          const init = { bubbles: true, cancelable: true, composed: true, clientX: e.clientX, clientY: e.clientY };
          void checkFiles(files, 'drop').then(({ files: checkedFiles, found, offered }) => {
            const send = (list: File[]) => {
              const again = new DragEvent('drop', { ...init, dataTransfer: transferOf(list) });
              ours.add(again);
              target.dispatchEvent(again);
            };
            if (found.length === 0) return send(files);
            if (!offered) {
              send(checkedFiles);
              return notice(`claimtag handed over a masked copy. Masked: ${names(found)}`);
            }
            notice(`A dropped file looks like it holds: ${names(found)}.`, [
              { label: 'Use a masked copy', run: () => send(checkedFiles) },
              { label: 'Use the file as it is', run: () => send(files) },
            ]);
          });
          return;
        }
        const el = editable(e.target);
        const text = e.dataTransfer.getData('text/plain');
        if (!el || text.length < MIN) return;
        e.preventDefault();
        e.stopImmediatePropagation();
        void ask(text, 'drop').then((res) => deliver(el, text, res, 'drop'));
      },
      true,
    );

    // ---- a file chosen with the file button ------------------------------

    document.addEventListener(
      'change',
      (e) => {
        const input = e.target;
        if (ours.has(e) || !(input instanceof HTMLInputElement) || input.type !== 'file' || !input.files) return;
        const files = Array.from(input.files);
        if (!files.some(isTextFile)) return;
        e.stopImmediatePropagation();
        void checkFiles(files, 'drop').then(({ files: checkedFiles, found, offered }) => {
          const send = (list: File[]) => {
            if (list !== files) input.files = transferOf(list).files;
            const again = new Event('change', { bubbles: true });
            ours.add(again);
            input.dispatchEvent(again);
          };
          if (found.length === 0) return send(files);
          if (!offered) {
            send(checkedFiles);
            return notice(`claimtag attached a masked copy. Masked: ${names(found)}`);
          }
          notice(`The chosen file looks like it holds: ${names(found)}.`, [
            { label: 'Use a masked copy', run: () => send(checkedFiles) },
            { label: 'Use the file as it is', run: () => send(files) },
          ]);
        });
      },
      true,
    );

    // ---- typing ----------------------------------------------------------

    // replaceIn puts the masked text into a field. In a rich editor each
    // text node is checked by itself, so the editor's structure is kept.
    async function replaceIn(el: HTMLElement, res: MaskResult) {
      const masked = res.mode === 'vault' ? res.text : (res.offer ?? '');
      if (el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement) {
        const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
        Object.getOwnPropertyDescriptor(proto, 'value')?.set?.call(el, masked);
        el.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertReplacementText' }));
        return;
      }
      const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
      const nodes: Text[] = [];
      for (let n = walker.nextNode(); n && nodes.length < 200; n = walker.nextNode()) nodes.push(n as Text);
      let changed = false;
      for (const node of nodes) {
        if (node.data.length < MIN) continue;
        const part = await ask(node.data, 'type');
        const next = part?.mode === 'vault' ? part.text : part?.mode === 'rules' ? part.offer : undefined;
        if (part && part.found.length > 0 && next !== undefined && next !== node.data) {
          node.data = next;
          changed = true;
        }
      }
      if (changed) el.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertReplacementText' }));
      else notice(`claimtag found ${names(res.found)} in this message but could not replace it here. Remove it before you send.`);
    }

    async function checkField(el: HTMLElement, how: How): Promise<boolean> {
      const text = fieldText(el);
      if (checked.get(el) === text) return false;
      checked.set(el, text);
      if (text.length < MIN) return false;
      const res = await ask(text, how);
      if (!res || res.found.length === 0) return false;
      if (res.mode === 'vault') {
        await replaceIn(el, res);
        notice(`claimtag put a mask in place of: ${names(res.found)}`);
      } else {
        notice(`This message looks like it holds: ${names(res.found)}. ${res.note ?? ''}`, [
          { label: 'Mask it', run: () => void replaceIn(el, res).then(() => checked.set(el, fieldText(el))) },
          { label: 'Leave it', run: () => {} },
        ]);
      }
      checked.set(el, fieldText(el));
      return true;
    }

    const timers = new WeakMap<Element, ReturnType<typeof setTimeout>>();
    document.addEventListener(
      'input',
      (e) => {
        const el = editable(e.target);
        if (!el) return;
        clearTimeout(timers.get(el));
        timers.set(el, setTimeout(() => void checkField(el, 'type'), 400));
      },
      true,
    );

    // Enter often sends the message. If the text changed since the last
    // check, Enter is held for the moment the check takes.
    document.addEventListener(
      'keydown',
      (e) => {
        if (ours.has(e) || e.key !== 'Enter' || e.shiftKey || e.isComposing) return;
        const el = editable(e.target);
        if (!el) return;
        const text = fieldText(el);
        if (text.length < MIN || checked.get(el) === text) return;
        e.preventDefault();
        e.stopImmediatePropagation();
        clearTimeout(timers.get(el));
        void checkField(el, 'send').then((found) => {
          if (found) return; // the user sees the notice and sends again
          const again = new KeyboardEvent('keydown', {
            key: 'Enter', code: 'Enter', keyCode: 13, which: 13, bubbles: true, cancelable: true, composed: true,
            ctrlKey: e.ctrlKey, metaKey: e.metaKey, altKey: e.altKey,
          });
          ours.add(again);
          const passed = (e.target as EventTarget).dispatchEvent(again);
          // In a one-line field the browser itself sends the form on Enter,
          // and it does that only for a key the user pressed. So the form is
          // sent here, unless the page handled the key.
          if (passed && el instanceof HTMLInputElement && el.form) el.form.requestSubmit();
        });
      },
      true,
    );
  },
});
