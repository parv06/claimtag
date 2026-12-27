// The client for "claimtag lsp", which looks at the open files, asks the vault,
// and answers in the Language Server Protocol on standard input and output.
//
// What comes back are names, places and masks. No message holds an original.
import { spawn, type ChildProcess } from 'node:child_process';
import * as os from 'node:os';

export interface Position { line: number; character: number }
export interface Range { start: Position; end: Position }
export interface Mark { range: Range; severity: number; code: string; message: string }
export interface TextEdit { range: Range; newText: string }
export interface DocumentEdit { uri: string; version: number | null; edits: TextEdit[] }
export interface Fix {
  title: string;
  kind: string;
  preferred: boolean;
  edit?: DocumentEdit;
  command?: { command: string; arguments: unknown[] };
}
export type VaultState = 'open' | 'locked' | 'none' | 'down';
export interface Status { state: VaultState; secrets: number }

export interface Events {
  marks(uri: string, version: number | undefined, marks: Mark[]): void;
  state(state: VaultState): void;
  say(warning: boolean, text: string): void;
  edit(edit: DocumentEdit): Promise<boolean>;
  ended(): void;
}

interface Message {
  id?: number | string;
  method?: string;
  params?: any;
  result?: any;
}

const LIMIT = 64 << 20; // of one message
const PATIENCE = 10_000; // milliseconds for an answer

export class Server {
  private readonly process: ChildProcess;
  private readonly waiting = new Map<number, (result: any) => void>();
  private next = 1;
  private over = false;
  private bytes: Buffer[] = []; // what came and is no whole message yet
  private want = 0; // how much of it has to be there before it is worth a look
  readonly ready: Promise<boolean>;

  constructor(command: string, env: NodeJS.ProcessEnv, private readonly events: Events) {
    this.process = spawn(command, ['lsp'], { env, cwd: os.homedir(), stdio: ['pipe', 'pipe', 'ignore'], windowsHide: true });
    this.process.on('error', () => this.end());
    this.process.on('exit', () => this.end());
    this.process.stdin!.on('error', () => this.end());
    this.process.stdout!.on('data', (chunk: Buffer) => this.take(chunk));
    this.ready = this.ask('initialize', {
      processId: process.pid,
      rootUri: null,
      initializationOptions: { showsStatus: true },
      capabilities: {
        workspace: { applyEdit: true, workspaceEdit: { documentChanges: true } },
        textDocument: {
          publishDiagnostics: { versionSupport: true },
          codeAction: { codeActionLiteralSupport: { codeActionKind: { valueSet: ['quickfix', 'source.fixAll'] } } },
          hover: { contentFormat: ['markdown'] },
        },
      },
    }).then((result) => {
      if (!result) return false;
      this.tell('initialized', {});
      return true;
    });
  }

  open(uri: string, languageId: string, version: number, text: string) {
    this.tell('textDocument/didOpen', { textDocument: { uri, languageId, version, text } });
  }

  change(uri: string, version: number, text: string) {
    this.tell('textDocument/didChange', { textDocument: { uri, version }, contentChanges: [{ text }] });
  }

  save(uri: string) {
    this.tell('textDocument/didSave', { textDocument: { uri } });
  }

  close(uri: string) {
    this.tell('textDocument/didClose', { textDocument: { uri } });
  }

  async hover(uri: string, position: Position): Promise<{ text: string; range: Range } | null> {
    const r = await this.ask('textDocument/hover', { textDocument: { uri }, position: plain(position) });
    return r ? { text: String(r.contents.value), range: r.range } : null;
  }

  async fixes(uri: string, range: Range, only?: string): Promise<Fix[]> {
    const at = { start: plain(range.start), end: plain(range.end) };
    const r = await this.ask('textDocument/codeAction', { textDocument: { uri }, range: at, context: { diagnostics: [], ...(only ? { only: [only] } : {}) } });
    return ((r ?? []) as any[]).map((a) => ({
      title: a.title, kind: a.kind, preferred: !!a.isPreferred, edit: documentEdit(a.edit), command: a.command,
    }));
  }

  // run has the server do what a fix without an edit stands for. It then asks
  // for the edit by itself.
  async run(command: { command: string; arguments: unknown[] }) {
    await this.ask('workspace/executeCommand', { command: command.command, arguments: command.arguments });
  }

  async status(): Promise<Status | null> {
    return await this.ask('claimtag/status', {});
  }

  stop() {
    this.over = true; // nobody has to be told
    for (const done of this.waiting.values()) done(null);
    this.waiting.clear();
    this.process.stdin?.end(); // the server ends when its input does
  }

  private end() {
    if (this.over) return;
    this.stop();
    this.events.ended();
  }

  private send(message: Record<string, unknown>) {
    if (this.over || !this.process.stdin?.writable) return;
    const body = Buffer.from(JSON.stringify({ jsonrpc: '2.0', ...message }), 'utf8');
    this.process.stdin.write(`Content-Length: ${body.length}\r\n\r\n`);
    this.process.stdin.write(body);
  }

  private tell(method: string, params: unknown) {
    this.send({ method, params });
  }

  // ask resolves to null when there is no answer, whatever the reason.
  private ask(method: string, params: unknown): Promise<any> {
    if (this.over) return Promise.resolve(null);
    const id = this.next++;
    return new Promise((resolve) => {
      const timer = setTimeout(() => done(null), PATIENCE);
      const done = (result: any) => {
        clearTimeout(timer);
        this.waiting.delete(id);
        resolve(result ?? null);
      };
      this.waiting.set(id, done);
      this.send({ id, method, params });
    });
  }

  private take(chunk: Buffer) {
    this.bytes.push(chunk);
    if (this.bytes.reduce((n, b) => n + b.length, 0) < this.want) return;
    let all = Buffer.concat(this.bytes);
    for (;;) {
      const head = all.indexOf('\r\n\r\n');
      this.want = 0;
      if (head < 0) break;
      const length = Number(/^content-length: *(\d+)/im.exec(all.toString('latin1', 0, head))?.[1] ?? NaN);
      if (!(length <= LIMIT)) {
        this.process.kill();
        return this.end(); // not the protocol
      }
      const end = head + 4 + length;
      if (all.length < end) {
        this.want = end;
        break;
      }
      const body = all.toString('utf8', head + 4, end);
      all = all.subarray(end);
      let message: Message | undefined;
      try {
        message = JSON.parse(body);
      } catch {
        // not a message: the next one can be
      }
      if (message) this.handle(message);
    }
    this.bytes = all.length > 0 ? [all] : [];
  }

  private handle(m: Message) {
    if (this.over) return;
    if (m.method === undefined) {
      if (typeof m.id === 'number') this.waiting.get(m.id)?.(m.result);
      return;
    }
    const p = m.params;
    switch (m.method) {
      case 'textDocument/publishDiagnostics':
        return this.events.marks(p.uri, p.version, p.diagnostics);
      case 'claimtag/status':
        return this.events.state(p.state);
      case 'window/showMessage':
        return this.events.say(p.type <= 2, p.message);
      case 'workspace/applyEdit': {
        const edit = documentEdit(p.edit);
        const made = edit ? this.events.edit(edit) : Promise.resolve(false);
        void made.catch(() => false).then((applied) => this.send({ id: m.id, result: { applied } }));
      }
    }
  }
}

// plain takes the numbers out of an object of the editor's. VS Code's own range
// turns into a list when it is written as JSON.
function plain(p: Position): Position {
  return { line: p.line, character: p.character };
}

function documentEdit(edit: any): DocumentEdit | undefined {
  const one = edit?.documentChanges?.[0];
  return one ? { uri: one.textDocument.uri, version: one.textDocument.version, edits: one.edits } : undefined;
}
