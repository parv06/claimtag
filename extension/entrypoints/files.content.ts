import { AI_SITES } from '../lib/sites';

// This small script runs beside the page's own scripts, and holds and learns
// nothing. A page can make a file button without ever putting it into the
// page, and have the browser open it. What the user chooses is then told to
// that button alone, and the page script of claimtag never hears of it. So
// such a button is put into the page, out of sight, until a file was chosen.
export default defineContentScript({
  matches: AI_SITES,
  runAt: 'document_start',
  allFrames: true,
  matchAboutBlank: true,
  matchOriginAsFallback: true,
  world: 'MAIN',
  main() {
    const proto = HTMLInputElement.prototype;
    for (const name of ['click', 'showPicker'] as const) {
      const own = proto[name] as () => void;
      if (typeof own !== 'function') continue;
      Object.defineProperty(proto, name, {
        configurable: true,
        writable: true,
        value: function (this: HTMLInputElement) {
          if (this.type === 'file' && !this.isConnected && document.documentElement) {
            const place = document.createElement('div');
            place.hidden = true;
            document.documentElement.append(place);
            place.append(this);
            const over = new AbortController();
            const away = (e: Event) => {
              if (e.target !== this) return;
              over.abort();
              setTimeout(() => place.remove(), 0);
            };
            for (const event of ['change', 'cancel']) window.addEventListener(event, away, { capture: true, signal: over.signal });
          }
          return own.call(this);
        },
      });
    }
  },
});
