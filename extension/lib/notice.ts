// The notices in the corner of a page. A question stays until it is
// answered; everything else goes after a few seconds.
//
// They stand at the top. At the bottom, chat pages have the field for the
// message and its button, and that is what the user goes for right after a
// paste. Wherever a notice stands, a click goes through it to the page. A
// question takes the clicks on it: who misses its button by a hair must not
// press one of the page that cannot be seen.

export interface Choice {
  label: string;
  run: () => void;
}

const MOST = 4; // notices at one time, questions aside

export class Notices {
  private host: HTMLElement | null = null;
  private root: ShadowRoot | null = null;

  // asking says whether a question is open.
  get asking(): boolean {
    return !!this.root?.querySelector('[role=alertdialog]');
  }

  // ours says whether an event belongs to a notice and not to the page.
  ours(e: Event): boolean {
    return !!this.host && e.composedPath().includes(this.host);
  }

  tell(message: string) {
    const box = this.box(message, 'status');
    setTimeout(() => this.away(box), 6000);
  }

  // ask shows a question. It returns a function that takes it away.
  ask(message: string, choices: Choice[]): () => void {
    const box = this.box(message, 'alertdialog');
    for (const c of choices) {
      const button = document.createElement('button');
      button.textContent = c.label;
      button.style.cssText = 'margin:8px 8px 0 0;padding:4px 10px;border:0;border-radius:6px;font:inherit;cursor:pointer;background:#fff;color:#1f2328';
      button.addEventListener('mousedown', (e) => e.preventDefault()); // the cursor stays in the field
      button.addEventListener('click', (e) => {
        if (!e.isTrusted) return; // a person answers, not the page
        this.away(box);
        c.run();
      });
      box.append(button);
    }
    return () => this.away(box);
  }

  // shake draws the eye to the questions that are open. The page can have
  // taken them away with what stood around them.
  shake() {
    if (this.asking) this.place();
    for (const box of this.root?.querySelectorAll('[role=alertdialog]') ?? []) {
      box.animate([{ transform: 'none' }, { transform: 'translateX(-8px)' }, { transform: 'translateX(8px)' }, { transform: 'none' }], { duration: 160, iterations: 2 });
    }
  }

  // place puts the notices into the topmost place in the page, also over a
  // dialog that is open.
  private place() {
    const over = document.querySelector('dialog:modal') ?? document.body ?? document.documentElement;
    if (this.host!.parentNode !== over) over.append(this.host!);
  }

  private box(message: string, role: string): HTMLElement {
    if (!this.host) {
      this.host = document.createElement('div');
      this.host.setAttribute('data-claimtag-notice', '');
      // In a small window or frame a long question can be scrolled: its
      // buttons are at its end.
      this.host.style.cssText =
        'all:initial;position:fixed;top:0;right:0;max-height:100%;box-sizing:border-box;padding:8px 16px 20px;overflow:auto;z-index:2147483647;pointer-events:none';
      // Closed, so that the page cannot read which secrets a notice names.
      // The tests have to read it.
      this.root = this.host.attachShadow({ mode: import.meta.env.MODE === 'test' ? 'open' : 'closed' });
    }
    this.place();
    const old = [...this.root!.querySelectorAll('[role=status]')];
    for (const o of old.slice(0, Math.max(0, old.length - MOST + 1))) o.remove();
    const box = document.createElement('div');
    box.setAttribute('role', role);
    box.setAttribute('aria-live', role === 'status' ? 'polite' : 'assertive');
    box.style.cssText =
      `font:13px/1.4 system-ui,sans-serif;max-width:340px;margin-top:8px;padding:10px 12px;border-radius:8px;background:#1f2328;color:#fff;box-shadow:0 4px 16px rgba(0,0,0,.3);overflow-wrap:anywhere;pointer-events:${role === 'status' ? 'none' : 'auto'}`;
    const p = document.createElement('div');
    p.textContent = message;
    box.append(p);
    // Questions come first. Below a notice that goes, one would move up from
    // under the pointer.
    this.root!.insertBefore(box, role === 'status' ? null : this.root!.querySelector('[role=status]'));
    return box;
  }

  private away(box: HTMLElement) {
    box.remove();
    if (this.root && this.root.childElementCount === 0) this.host?.remove();
  }
}
