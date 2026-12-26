// The client for the local vault service. One request per connection: a
// 4-byte length, most significant byte first, then one JSON object.
//
// The editor plugin never sends "reveal", so it never receives an original.
import * as fs from 'node:fs';
import * as net from 'node:net';
import * as os from 'node:os';
import * as path from 'node:path';

export interface Binding {
  alias: string;
  scheme: string;
  host: string;
  methods: string[];
  path_prefix: string;
  header: string;
}

export interface Secret {
  id: string;
  name: string;
  mask: string;
  shape_mask?: string;
  binding?: Binding;
}

export interface VaultStatus {
  version: string;
  initialized: boolean;
  locked: boolean;
  secrets: number;
}

export interface Hit {
  id: string;
  mask: string;
  form: string;
}

interface Response {
  ok: boolean;
  code?: string;
  error?: string;
  status?: VaultStatus;
  secrets?: Secret[];
  text?: string; // base64
  hits?: Hit[];
}

const MAX = 16 << 20;

const SYSTEM_SOCKET = '/run/claimtag/claimtagd.sock';

// socketPath follows the same rules as the Go programs.
//   Linux    the user's own service if it is there, otherwise the packaged service
//   macOS    ~/Library/Application Support/claimtag
//   Windows  %LOCALAPPDATA%\claimtag
// On Windows the path is right, but Node cannot open it: Node reads a path
// there as a named pipe, and the vault listens on an AF_UNIX socket. The
// extension therefore shows the vault as not running on Windows.
export function socketPath(
  env: NodeJS.ProcessEnv = process.env,
  exists: (p: string) => boolean = fs.existsSync,
  platform: string = process.platform,
  home: string = os.homedir(),
): string {
  if (env.CLAIMTAG_HOME) return path.join(env.CLAIMTAG_HOME, 'claimtagd.sock');
  if (platform === 'darwin') return path.join(home, 'Library', 'Application Support', 'claimtag', 'claimtagd.sock');
  if (platform === 'win32') {
    return path.join(env.LOCALAPPDATA || path.join(home, 'AppData', 'Local'), 'claimtag', 'claimtagd.sock');
  }
  const runtime = env.XDG_RUNTIME_DIR || path.join('/run/user', String(os.userInfo().uid));
  const own = path.join(runtime, 'claimtag', 'claimtagd.sock');
  return !exists(own) && exists(SYSTEM_SOCKET) ? SYSTEM_SOCKET : own;
}

export class Client {
  constructor(
    private readonly socket: string = socketPath(),
    private readonly claimed = { agent: 'vscode', event: '' },
  ) {}

  private call(req: Record<string, unknown>, event: string): Promise<Response | null> {
    return new Promise((resolve) => {
      const body = Buffer.from(JSON.stringify({ ...req, claimed: { ...this.claimed, event } }));
      const head = Buffer.alloc(4);
      head.writeUInt32BE(body.length);
      const chunks: Buffer[] = [];
      let size = 0;
      let done = false;
      const finish = (r: Response | null) => {
        if (done) return;
        done = true;
        conn.destroy();
        resolve(r);
      };
      const conn = net.createConnection(this.socket);
      conn.setTimeout(5000, () => finish(null));
      conn.on('error', () => finish(null)); // the service is not running
      conn.on('connect', () => conn.write(Buffer.concat([head, body])));
      // A socket gives bytes unless an encoding was set on it, and none is
      // set here. Newer type definitions of Node say "text or bytes" all the
      // same, so both are taken and text is turned back into bytes.
      conn.on('data', (data: Buffer | string) => {
        const chunk = typeof data === 'string' ? Buffer.from(data) : data;
        chunks.push(chunk);
        size += chunk.length;
        if (size < 4) return;
        const all = Buffer.concat(chunks);
        const want = all.readUInt32BE(0);
        if (want > MAX) return finish(null);
        if (all.length < 4 + want) return;
        try {
          finish(JSON.parse(all.subarray(4, 4 + want).toString('utf8')) as Response);
        } catch {
          finish(null);
        }
      });
      conn.on('close', () => finish(null));
    });
  }

  // status returns null when the service is not running.
  async status(): Promise<VaultStatus | null> {
    const r = await this.call({ op: 'status' }, 'status');
    return r?.ok && r.status ? r.status : null;
  }

  // list returns names, masks and bindings. It never returns a value.
  async list(): Promise<Secret[] | null> {
    const r = await this.call({ op: 'list' }, 'hover');
    return r?.ok ? (r.secrets ?? []) : null;
  }

  // maskText returns the text with every known secret replaced, or null
  // when the vault is locked or not running.
  async maskText(text: string): Promise<{ text: string; hits: Hit[] } | null> {
    const r = await this.call({ op: 'mask-text', text: Buffer.from(text, 'utf8').toString('base64') }, 'check open file');
    if (!r?.ok) return null;
    return { text: Buffer.from(r.text ?? '', 'base64').toString('utf8'), hits: r.hits ?? [] };
  }
}
