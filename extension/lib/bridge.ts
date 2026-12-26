// The native-messaging bridge to the local vault. The bridge can say what to
// mask in a text, which values are masks, and what the vault's state is. It
// has no operation that returns an original.
import type { Edit } from './edits';

export const HOST = 'io.claimtag.host';

export interface BridgeAnswer {
  id: number;
  ok: boolean;
  code?: 'not-running' | 'locked' | 'too-large' | 'failed' | 'bad-request';
  running: boolean;
  locked: boolean;
  secrets: number;
  edits?: Edit[];
  masks?: boolean[];
}

export interface BridgeRequest {
  op: 'status' | 'mask' | 'masks';
  text?: string;
  values?: string[];
  site?: string;
  how?: string;
}

// Why there is no answer. none: no bridge is set up in this browser. failed:
// there is one, and it did not answer.
export type Silence = 'none' | 'failed';

type Waiting = { resolve: (a: BridgeAnswer | Silence) => void; timer: ReturnType<typeof setTimeout> };

export class Bridge {
  private port: chrome.runtime.Port | null = null;
  private next = 1;
  private waiting = new Map<number, Waiting>();
  private failedAt = 0;
  private why: Silence = 'none';

  // ask sends one request. It always resolves: with the answer, or with the
  // reason why there is none.
  async ask(req: BridgeRequest): Promise<BridgeAnswer | Silence> {
    const first = await this.once(req);
    // A bridge that went away, because the vault was updated or the machine
    // slept, is started again once.
    return first === 'failed' && !this.port ? this.once(req, true) : first;
  }

  private once(req: BridgeRequest, again = false): Promise<BridgeAnswer | Silence> {
    // After a failed start, wait a little before trying again: every try
    // starts a process.
    if (!again && !this.port && Date.now() - this.failedAt < 3000) return Promise.resolve(this.why);
    const port = this.connect();
    if (!port) return Promise.resolve(this.why);
    const id = this.next++;
    return new Promise((resolve) => {
      // A long text takes a while: about a second for 8 MB.
      const patience = 4000 + (req.text?.length ?? 0) / 500;
      const timer = setTimeout(() => {
        this.waiting.delete(id);
        resolve('failed');
      }, patience);
      this.waiting.set(id, { resolve, timer });
      try {
        port.postMessage({ id, ...req });
      } catch {
        this.drop('failed');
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
        // Chrome and Edge give the reason here, Firefox on the port.
        const reason = chrome.runtime.lastError?.message ?? (port as { error?: { message?: string } }).error?.message ?? '';
        if (this.port !== port) return;
        this.drop(/not found|no such native|forbidden/i.test(reason) ? 'none' : 'failed');
      });
      this.port = port;
      return port;
    } catch {
      this.why = 'none';
      this.failedAt = Date.now();
      return null;
    }
  }

  private drop(why: Silence) {
    this.port = null;
    this.failedAt = Date.now();
    this.why = why;
    for (const w of this.waiting.values()) {
      clearTimeout(w.timer);
      w.resolve(why);
    }
    this.waiting.clear();
  }
}
