// The native-messaging bridge to the local vault. The bridge can mask text
// and report the vault's state. It has no operation that returns an original.
import type { Found } from './messages';

export const HOST = 'io.claimtag.host';

export interface BridgeAnswer {
  id: number;
  ok: boolean;
  code?: 'not-running' | 'locked' | 'too-large' | 'bad-request';
  running: boolean;
  locked: boolean;
  secrets: number;
  text?: string;
  found?: Found[];
}

type Waiting = { resolve: (a: BridgeAnswer | null) => void; timer: ReturnType<typeof setTimeout> };

export class Bridge {
  private port: chrome.runtime.Port | null = null;
  private next = 1;
  private waiting = new Map<number, Waiting>();
  private failedAt = 0;

  // ask sends one request. It resolves with null when the bridge is not
  // installed, did not answer in time, or went away.
  ask(req: { op: 'status' | 'mask'; text?: string; site?: string; how?: string }): Promise<BridgeAnswer | null> {
    // After a failed start, wait a little before trying again: every try
    // starts a process.
    if (!this.port && Date.now() - this.failedAt < 3000) return Promise.resolve(null);
    const port = this.connect();
    if (!port) return Promise.resolve(null);
    const id = this.next++;
    return new Promise((resolve) => {
      const timer = setTimeout(() => {
        this.waiting.delete(id);
        resolve(null);
      }, 4000);
      this.waiting.set(id, { resolve, timer });
      try {
        port.postMessage({ id, ...req });
      } catch {
        this.drop();
      }
    });
  }

  private connect(): chrome.runtime.Port | null {
    if (this.port) return this.port;
    try {
      const port = chrome.runtime.connectNative(HOST);
      port.onMessage.addListener((msg: BridgeAnswer) => {
        const w = this.waiting.get(msg.id);
        if (!w) return;
        clearTimeout(w.timer);
        this.waiting.delete(msg.id);
        w.resolve(msg);
      });
      port.onDisconnect.addListener(() => {
        void chrome.runtime.lastError; // read it, so the browser does not report it as unhandled
        if (this.port === port) this.drop();
      });
      this.port = port;
      return port;
    } catch {
      this.failedAt = Date.now();
      return null;
    }
  }

  private drop() {
    this.port = null;
    this.failedAt = Date.now();
    for (const w of this.waiting.values()) {
      clearTimeout(w.timer);
      w.resolve(null);
    }
    this.waiting.clear();
  }
}
