import { execFile } from 'node:child_process';
import { existsSync } from 'node:fs';
import * as os from 'node:os';
import * as vscode from 'vscode';
import { findCommand, statusText, type Shown } from './logic';
import { Server, type DocumentEdit, type Range } from './server';

// The plugin stores no secret and sees none. "claimtag lsp" looks at the texts
// and says where something stands; the plugin shows it.

const SOURCE = 'claimtag';
const FIX_ALL = vscode.CodeActionKind.SourceFixAll.append('claimtag');
const MAX_CHARS = 16 << 20; // longer texts are not sent to the server
const REST = 200; // milliseconds without a change before a text is sent
const POLL = 15_000;

// Texts that a person writes in: files here and on another machine, new ones,
// and the cells of a notebook.
const FOLLOWED = [{ scheme: 'file' }, { scheme: 'untitled' }, { scheme: 'vscode-remote' }, { scheme: 'vscode-notebook-cell' }];

export function activate(context: vscode.ExtensionContext) {
  const diagnostics = vscode.languages.createDiagnosticCollection(SOURCE);
  const bar = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Right, 50);
  bar.command = 'claimtag.status';
  bar.show();
  context.subscriptions.push(diagnostics, bar);

  const setting = <T>(name: string, otherwise: T) => vscode.workspace.getConfiguration('claimtag').get<T>(name, otherwise);
  const command = () => findCommand(setting('command', 'claimtag'), process.env, existsSync, process.platform, process.arch, os.homedir());

  let server: Server | undefined;
  const told = new Set<string>(); // the texts that the server has
  const changed = new Map<string, { doc: vscode.TextDocument; timer: NodeJS.Timeout }>();

  const show = (status: Shown) => {
    const s = statusText(status);
    bar.text = s.text;
    bar.tooltip = s.tooltip;
  };

  const followed = (doc: vscode.TextDocument) => FOLLOWED.some((f) => f.scheme === doc.uri.scheme);
  const open = (doc: vscode.TextDocument) => {
    if (!server || !followed(doc) || !setting('checkOpenFiles', true)) return;
    const text = doc.getText();
    if (text.length > MAX_CHARS) return;
    told.add(doc.uri.toString());
    server.open(doc.uri.toString(), doc.languageId, doc.version, text);
  };
  const close = (doc: vscode.TextDocument) => {
    const key = doc.uri.toString();
    clearTimeout(changed.get(key)?.timer);
    changed.delete(key);
    if (told.delete(key)) server?.close(key);
    diagnostics.delete(doc.uri);
  };
  // flush sends a text that has changed and is waiting for a rest.
  const flush = (doc: vscode.TextDocument) => {
    const key = doc.uri.toString();
    const waiting = changed.get(key);
    if (!waiting) return;
    clearTimeout(waiting.timer);
    changed.delete(key);
    if (!told.has(key)) return open(doc);
    const text = doc.getText();
    if (text.length > MAX_CHARS) return close(doc);
    server?.change(key, doc.version, text);
  };

  const find = (uri: string) => vscode.workspace.textDocuments.find((d) => d.uri.toString() === uri);
  const range = (r: Range) => new vscode.Range(r.start.line, r.start.character, r.end.line, r.end.character);
  const workspaceEdit = (edit: DocumentEdit) => {
    const out = new vscode.WorkspaceEdit();
    const uri = find(edit.uri)?.uri ?? vscode.Uri.parse(edit.uri, true);
    for (const e of edit.edits) out.replace(uri, range(e.range), e.newText);
    return out;
  };

  async function start() {
    if (server) return;
    const program = command();
    if (!program) return show('missing');
    const env = { ...process.env };
    if (!setting('markUnknown', true)) env.CLAIMTAG_HIDE_UNKNOWN = 'off';
    const mine: Server = new Server(program, env, {
      marks(uri, version, marks) {
        const doc = find(uri);
        if (!doc || (version !== undefined && version !== doc.version)) return; // newer ones will follow
        diagnostics.set(doc.uri, marks.map((m) => {
          const d = new vscode.Diagnostic(range(m.range), m.message, m.severity === 1 ? vscode.DiagnosticSeverity.Error : m.severity === 2 ? vscode.DiagnosticSeverity.Warning : vscode.DiagnosticSeverity.Information);
          d.source = SOURCE;
          d.code = m.code;
          return d;
        }));
      },
      state: () => void refresh(),
      say(warning, text) {
        void (warning ? vscode.window.showWarningMessage(text) : vscode.window.showInformationMessage(text));
      },
      async edit(edit) {
        const doc = find(edit.uri);
        return !!doc && doc.version === edit.version && vscode.workspace.applyEdit(workspaceEdit(edit));
      },
      ended() {
        if (server !== mine) return;
        stop();
        show('ended');
      },
    });
    server = mine;
    if (!(await mine.ready) || server !== mine) return;
    for (const doc of vscode.workspace.textDocuments) open(doc);
    await refresh();
  }

  function stop() {
    server?.stop();
    server = undefined;
    told.clear();
    for (const c of changed.values()) clearTimeout(c.timer);
    changed.clear();
    diagnostics.clear();
  }

  async function refresh() {
    const now = await server?.status();
    if (now) show(now);
  }

  // masks is the change that puts a mask in the place of every original in a
  // text. It is there only when there is one, and when the text is still the
  // one that was looked at.
  async function masks(doc: vscode.TextDocument): Promise<DocumentEdit | undefined> {
    flush(doc);
    if (!told.has(doc.uri.toString())) return undefined;
    const whole = { start: { line: 0, character: 0 }, end: { line: doc.lineCount, character: 0 } };
    const edit = (await server?.fixes(doc.uri.toString(), whole, FIX_ALL.value))?.find((f) => f.edit)?.edit;
    return edit?.version === doc.version ? edit : undefined;
  }

  // check looks at a file once more when it has been saved. VS Code drops the
  // change of a plugin without a word when something else came in between.
  const rounds = new Map<string, number>();
  async function check(doc: vscode.TextDocument) {
    const key = doc.uri.toString();
    const edit = await masks(doc);
    const round = (rounds.get(key) ?? 0) + 1;
    if (!edit || round > 3) return void rounds.delete(key);
    rounds.set(key, round);
    await vscode.workspace.applyEdit(workspaceEdit(edit));
    await doc.save(); // which leads here again
  }

  context.subscriptions.push(
    { dispose: stop },
    vscode.workspace.onDidOpenTextDocument(open),
    vscode.workspace.onDidCloseTextDocument(close),
    vscode.workspace.onDidChangeTextDocument((e) => {
      const key = e.document.uri.toString();
      if (!server || !followed(e.document) || e.contentChanges.length === 0) return;
      clearTimeout(changed.get(key)?.timer);
      changed.set(key, { doc: e.document, timer: setTimeout(() => flush(e.document), REST) });
    }),
    // Asked before every save, one that VS Code makes by itself too.
    vscode.workspace.onWillSaveTextDocument((e) => {
      if (!setting('maskOnSave', false) || !followed(e.document)) return;
      e.waitUntil(masks(e.document).then((edit) => (edit?.edits ?? []).map((t) => vscode.TextEdit.replace(range(t.range), t.newText))));
    }),
    vscode.workspace.onDidSaveTextDocument((doc) => {
      flush(doc);
      if (!told.has(doc.uri.toString())) return;
      server?.save(doc.uri.toString());
      if (setting('maskOnSave', false)) void check(doc);
    }),
    vscode.workspace.onDidChangeConfiguration((e) => {
      if (!e.affectsConfiguration('claimtag')) return;
      stop();
      void start();
    }),

    vscode.languages.registerHoverProvider(FOLLOWED, {
      async provideHover(doc, position) {
        flush(doc);
        if (!told.has(doc.uri.toString())) return undefined;
        const h = await server?.hover(doc.uri.toString(), position);
        return h ? new vscode.Hover(new vscode.MarkdownString(h.text), range(h.range)) : undefined;
      },
    }),

    vscode.languages.registerCodeActionsProvider(FOLLOWED, {
      async provideCodeActions(doc, at, ctx) {
        flush(doc);
        if (!told.has(doc.uri.toString())) return [];
        const fixes = (await server?.fixes(doc.uri.toString(), at, ctx.only?.value)) ?? [];
        return fixes.map((f) => {
          const action = new vscode.CodeAction(f.title, f.kind === FIX_ALL.value ? FIX_ALL : vscode.CodeActionKind.QuickFix);
          action.isPreferred = f.preferred;
          action.diagnostics = ctx.diagnostics.filter((d) => d.source === SOURCE);
          if (f.edit) action.edit = workspaceEdit(f.edit);
          if (f.command) action.command = { title: f.title, command: 'claimtag.fix', arguments: [f.command] };
          return action;
        });
      },
    }, { providedCodeActionKinds: [vscode.CodeActionKind.QuickFix, FIX_ALL] }),

    vscode.commands.registerCommand('claimtag.fix', (what: { command: string; arguments: unknown[] }) => server?.run(what)),
    vscode.commands.registerCommand('claimtag.replaceAll', async () => {
      const doc = vscode.window.activeTextEditor?.document;
      if (!doc) return;
      const edit = await masks(doc);
      if (edit) await vscode.workspace.applyEdit(workspaceEdit(edit));
      else if (told.has(doc.uri.toString())) void vscode.window.showInformationMessage('claimtag: no original that the vault knows was found in this file.');
      else void vscode.window.showWarningMessage('claimtag: this file is not checked, so nothing was replaced.');
    }),
    vscode.commands.registerCommand('claimtag.status', async () => {
      if (!server) await start();
      await refresh();
      void vscode.window.showInformationMessage(String(bar.tooltip ?? ''));
    }),

    // ignore sync: the command-line tool shows what it would write; the
    // files are written only after a yes here.
    vscode.commands.registerCommand('claimtag.ignoreSync', async () => {
      const folder = vscode.workspace.workspaceFolders?.[0]?.uri;
      if (folder?.scheme !== 'file') return void vscode.window.showWarningMessage('claimtag: open a folder on this machine first.');
      if (!vscode.workspace.isTrusted) return void vscode.window.showWarningMessage('claimtag: this folder is not trusted, so no file is written.');
      const program = command();
      if (!program) return void vscode.window.showWarningMessage(statusText('missing').tooltip);
      const run = (args: string[]) =>
        new Promise<string>((resolve) => execFile(program, args, { timeout: 15000 }, (err, out, errOut) => resolve(err ? `claimtag could not run: ${errOut || err.message}` : out)));
      const preview = await run(['ignore', 'sync', '--project', folder.fsPath]);
      if (!preview.includes('Nothing was written')) return void vscode.window.showInformationMessage(preview.trim().slice(0, 600));
      const answer = await vscode.window.showInformationMessage('claimtag: write the ignore files?', { modal: true, detail: preview.trim() }, 'Write');
      if (answer === 'Write') void vscode.window.showInformationMessage((await run(['ignore', 'sync', '--project', folder.fsPath, '--yes'])).trim().split('\n').slice(-6).join('\n'));
    }),
  );

  void start();
  // The vault can be opened in a terminal, and the server can have ended.
  const poll = setInterval(() => void (server ? refresh() : start()), POLL);
  context.subscriptions.push({ dispose: () => clearInterval(poll) });
}

export function deactivate() {}
