import { execFile } from 'node:child_process';
import * as vscode from 'vscode';
import { Client, type Secret } from './client';
import { findSecrets, hoverText, maskAt, names, statusText } from './logic';

// The plugin stores no secret. It asks the local vault service over its
// socket, and what it keeps in memory is the list of names and masks.

const MAX_CHECK = 1 << 20; // larger files are not sent to the vault
const SOURCE = 'claimtag';

export function activate(context: vscode.ExtensionContext) {
  const client = new Client();
  let secrets: Secret[] = [];
  let unlocked = false;

  const diagnostics = vscode.languages.createDiagnosticCollection(SOURCE);
  const bar = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Right, 50);
  bar.command = 'claimtag.status';
  bar.show();
  context.subscriptions.push(diagnostics, bar);

  const enabled = () => vscode.workspace.getConfiguration('claimtag').get<boolean>('checkOpenFiles', true);

  async function refresh() {
    const status = await client.status();
    const shown = statusText(status);
    bar.text = shown.text;
    bar.tooltip = shown.tooltip;
    const now = !!status && status.initialized && !status.locked;
    if (now) secrets = (await client.list()) ?? [];
    if (now !== unlocked) {
      unlocked = now;
      if (!now) diagnostics.clear();
      else for (const doc of vscode.workspace.textDocuments) void check(doc);
    }
  }

  async function check(doc: vscode.TextDocument) {
    if (!unlocked || !enabled() || doc.uri.scheme !== 'file' || doc.getText().length > MAX_CHECK) {
      diagnostics.delete(doc.uri);
      return;
    }
    const version = doc.version;
    const text = doc.getText();
    const res = await client.maskText(text);
    if (doc.version !== version) return; // the file changed while the vault looked at it
    if (!res || res.hits.length === 0) {
      diagnostics.delete(doc.uri);
      return;
    }
    const which = names(res.hits, secrets);
    const found = findSecrets(text, res.text);
    const make = (range: vscode.Range, message: string) => {
      const d = new vscode.Diagnostic(range, message, vscode.DiagnosticSeverity.Warning);
      d.source = SOURCE;
      d.code = 'original-in-file';
      return d;
    };
    if (found === 'whole-file') {
      diagnostics.set(doc.uri, [make(new vscode.Range(0, 0, 0, 0), `This file holds a secret the vault knows (${which}). Run "claimtag: Replace every known secret in this file with its mask".`)]);
      return;
    }
    diagnostics.set(
      doc.uri,
      found.map((f) => make(new vscode.Range(f.line, f.start, f.line, f.end), `A secret the vault knows is written here in clear (in this file: ${which}). AI tools that read this file will see it.`)),
    );
  }

  // Replace with mask: the vault is asked again, so the replacement fits
  // the file as it is now.
  async function replace(doc: vscode.TextDocument, only?: vscode.Range) {
    const text = doc.getText();
    const res = await client.maskText(text);
    if (!res) return void vscode.window.showWarningMessage('claimtag: the vault is locked or not running.');
    const found = findSecrets(text, res.text);
    const edit = new vscode.WorkspaceEdit();
    if (found === 'whole-file') {
      edit.replace(doc.uri, new vscode.Range(doc.positionAt(0), doc.positionAt(text.length)), res.text);
    } else {
      for (const f of found) {
        const range = new vscode.Range(f.line, f.start, f.line, f.end);
        if (!only || range.intersection(only)) edit.replace(doc.uri, range, f.replacement);
      }
    }
    await vscode.workspace.applyEdit(edit);
  }

  const timers = new Map<string, ReturnType<typeof setTimeout>>();
  const later = (doc: vscode.TextDocument) => {
    const key = doc.uri.toString();
    clearTimeout(timers.get(key));
    timers.set(key, setTimeout(() => void check(doc), 600));
  };

  context.subscriptions.push(
    vscode.workspace.onDidOpenTextDocument((d) => void check(d)),
    vscode.workspace.onDidChangeTextDocument((e) => later(e.document)),
    vscode.workspace.onDidCloseTextDocument((d) => diagnostics.delete(d.uri)),

    vscode.languages.registerHoverProvider({ scheme: 'file' }, {
      provideHover(doc, pos) {
        const hit = maskAt(doc.lineAt(pos.line).text, pos.character, secrets);
        if (!hit) return undefined;
        return new vscode.Hover(new vscode.MarkdownString(hoverText(hit.secret)), new vscode.Range(pos.line, hit.start, pos.line, hit.end));
      },
    }),

    vscode.languages.registerCodeActionsProvider({ scheme: 'file' }, {
      provideCodeActions(doc, _range, ctx) {
        return ctx.diagnostics
          .filter((d) => d.source === SOURCE)
          .map((d) => {
            const action = new vscode.CodeAction('Replace with mask', vscode.CodeActionKind.QuickFix);
            action.diagnostics = [d];
            action.isPreferred = true;
            action.command = { command: 'claimtag.replaceAt', title: 'Replace with mask', arguments: [doc.uri, d.range] };
            return action;
          });
      },
    }, { providedCodeActionKinds: [vscode.CodeActionKind.QuickFix] }),

    vscode.commands.registerCommand('claimtag.replaceAt', async (uri: vscode.Uri, range: vscode.Range) => {
      await replace(await vscode.workspace.openTextDocument(uri), range.isEmpty ? undefined : range);
    }),
    vscode.commands.registerCommand('claimtag.replaceAll', async () => {
      const doc = vscode.window.activeTextEditor?.document;
      if (doc) await replace(doc);
    }),
    vscode.commands.registerCommand('claimtag.status', async () => {
      await refresh();
      void vscode.window.showInformationMessage(String(bar.tooltip ?? ''));
    }),

    // ignore sync: the command-line tool shows what it would write; the
    // files are written only after a yes here.
    vscode.commands.registerCommand('claimtag.ignoreSync', async () => {
      const folder = vscode.workspace.workspaceFolders?.[0]?.uri.fsPath;
      if (!folder) return void vscode.window.showWarningMessage('claimtag: open a folder first.');
      if (!vscode.workspace.isTrusted) return void vscode.window.showWarningMessage('claimtag: this folder is not trusted, so no file is written.');
      const command = vscode.workspace.getConfiguration('claimtag').get<string>('command', 'claimtag');
      const run = (args: string[]) =>
        new Promise<string>((resolve) => execFile(command, args, { timeout: 15000 }, (err, out, errOut) => resolve(err ? `claimtag could not run: ${errOut || err.message}` : out)));
      const preview = await run(['ignore', 'sync', '--project', folder]);
      if (!preview.includes('Nothing was written')) return void vscode.window.showInformationMessage(preview.trim().slice(0, 600));
      const answer = await vscode.window.showInformationMessage('claimtag: write the ignore files?', { modal: true, detail: preview.trim() }, 'Write');
      if (answer === 'Write') void vscode.window.showInformationMessage((await run(['ignore', 'sync', '--project', folder, '--yes'])).trim().split('\n').slice(-6).join('\n'));
    }),
  );

  void refresh();
  const poll = setInterval(() => void refresh(), 15000);
  context.subscriptions.push({ dispose: () => clearInterval(poll) });
}

export function deactivate() {}
