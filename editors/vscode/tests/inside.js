// Runs inside VS Code itself, with the plugin loaded: packaging/test-vscode.sh
// starts it. What it found goes to standard output and to the file in REPORT.
const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const fs = require('node:fs');
const path = require('node:path');
const vscode = require('vscode');

const project = process.env.PROJECT;
const fixtures = JSON.parse(fs.readFileSync(process.env.FIXTURES, 'utf8'));
const [first, second] = fixtures.secrets;
const unknown = 'Zq81mPx4Lm2Xw9Tn' + 'FAKE';
const claimtag = (...args) => execFileSync(process.env.CLAIMTAG, args, { encoding: 'utf8' });
const maskOf = (name) => JSON.parse(claimtag('list', '--json')).find((s) => s.name === name).mask;

async function until(what, why) {
  const limit = Date.now() + 25_000;
  for (;;) {
    const got = await what();
    if (got) return got;
    if (Date.now() > limit) throw new Error(`waited too long: ${why}`);
    await new Promise((r) => setTimeout(r, 100));
  }
}
const marks = (doc) => vscode.languages.getDiagnostics(doc.uri).filter((d) => d.source === 'claimtag');
const marked = (doc, n) => until(() => marks(doc).length === n && marks(doc), `${n} mark(s) in ${doc.uri}, it has ${JSON.stringify(marks(doc))}`);
const show = async (name, text) => {
  const file = path.join(project, name);
  fs.writeFileSync(file, text);
  const doc = await vscode.workspace.openTextDocument(file);
  await vscode.window.showTextDocument(doc);
  return doc;
};
const type = async (doc, at, text) => {
  const edit = new vscode.WorkspaceEdit();
  edit.insert(doc.uri, at, text);
  assert(await vscode.workspace.applyEdit(edit));
};
const fixes = (doc, range, kind) => vscode.commands.executeCommand('vscode.executeCodeActionProvider', doc.uri, range, kind);
const press = async (action) => {
  if (action.edit) await vscode.workspace.applyEdit(action.edit);
  if (action.command) await vscode.commands.executeCommand(action.command.command, ...(action.command.arguments ?? []));
};

const steps = {
  'marks an original and what looks like a secret, each at its place': async () => {
    const doc = await show('app.conf', `# naïve 😀\nKEY=😀${first.value}\ndb_password = '${unknown}'\n`);
    const found = await marked(doc, 2);
    assert.deepEqual(found.map((d) => [doc.getText(d.range), d.severity, d.code]), [
      [first.value, vscode.DiagnosticSeverity.Error, 'claimtag.original'],
      [unknown, vscode.DiagnosticSeverity.Warning, 'claimtag.looks-like-a-secret'],
    ]);
  },
  'puts the mask in the place of the original': async () => {
    const doc = vscode.window.activeTextEditor.document;
    const all = await fixes(doc, marks(doc)[0].range);
    const fix = all.find((a) => a.title === `Replace with the mask of ${first.name}`);
    assert(fix?.isPreferred, `the fixes: ${all.map((a) => a.title)}`);
    await press(fix);
    assert.equal(doc.lineAt(1).text, `KEY=😀${maskOf(first.name)}`);
    await marked(doc, 1);
  },
  'says what the mask stands for': async () => {
    const doc = vscode.window.activeTextEditor.document;
    const hovers = await vscode.commands.executeCommand('vscode.executeHoverProvider', doc.uri, new vscode.Position(1, 12));
    const text = hovers.flatMap((h) => h.contents.map((c) => c.value ?? c)).join('\n');
    assert(text.includes(first.name), text);
  },
  'puts a new secret into the vault, and its mask into the file': async () => {
    const doc = vscode.window.activeTextEditor.document;
    const fix = (await fixes(doc, marks(doc)[0].range)).find((a) => a.title.startsWith('Put it into the vault as db_password'));
    assert(fix);
    await press(fix);
    await until(() => !doc.getText().includes(unknown), 'the value is replaced');
    assert.equal(doc.lineAt(2).text, `db_password = '${maskOf('db_password')}'`);
    await marked(doc, 0);
  },
  'puts the masks in on every save, by hand and by VS Code itself': async () => {
    const masked = `a = 1\nb = "${maskOf(second.name)}"\n`;
    const write = async (name) => {
      const doc = await show(name, 'a = 1\n');
      await type(doc, new vscode.Position(1, 0), `b = "${second.value}"\n`);
      return doc;
    };
    const saved = (doc) => until(() => fs.readFileSync(doc.uri.fsPath, 'utf8') === masked, `the file holds ${JSON.stringify(fs.readFileSync(doc.uri.fsPath, 'utf8'))}`);
    for (let k = 0; k < 40; k++) {
      const doc = await write(`saved${k}.conf`);
      await vscode.commands.executeCommand('workbench.action.files.save');
      await saved(doc);
      assert.equal(doc.getText(), masked);
    }
    const files = vscode.workspace.getConfiguration('files');
    await files.update('autoSaveDelay', 100, vscode.ConfigurationTarget.Global);
    await files.update('autoSave', 'afterDelay', vscode.ConfigurationTarget.Global);
    for (let k = 0; k < 10; k++) await saved(await write(`by-itself${k}.conf`));
    await files.update('autoSave', 'off', vscode.ConfigurationTarget.Global);
  },
  'replaces all by the command': async () => {
    const doc = await show('all.conf', `a=${first.value}\nb=${second.value}\nc=${first.value}\n`);
    await marked(doc, 3);
    await vscode.commands.executeCommand('claimtag.replaceAll');
    assert.equal(doc.getText(), `a=${maskOf(first.name)}\nb=${maskOf(second.name)}\nc=${maskOf(first.name)}\n`);
    await marked(doc, 0);
  },
  'looks at a text that is in no file yet': async () => {
    const doc = await vscode.workspace.openTextDocument({ content: `key: ${first.value}` });
    assert.equal(doc.uri.scheme, 'untitled');
    await marked(doc, 1);
  },
  'looks at the cells of a notebook': async () => {
    const cell = new vscode.NotebookCellData(vscode.NotebookCellKind.Code, `client = connect("${first.value}")`, 'python');
    const book = await vscode.workspace.openNotebookDocument('jupyter-notebook', new vscode.NotebookData([cell]));
    const doc = book.cellAt(0).document;
    assert.equal(doc.getText((await marked(doc, 1))[0].range), first.value);
  },
  'takes the marks of originals away while the vault is locked': async () => {
    const doc = await show('locked.conf', `a=${first.value}\npassword = 'Kw72nQv5Rt8Zx3LbFAKE'\n`);
    await marked(doc, 2);
    claimtag('lock');
    await vscode.commands.executeCommand('workbench.action.files.save');
    await until(() => marks(doc).every((d) => d.code !== 'claimtag.original'), 'the mark goes');
  },
  'starts the server again when it has ended': async () => {
    const before = execFileSync('pgrep', ['-f', 'claimtag lsp'], { encoding: 'utf8' }).trim();
    assert.match(before, /^\d+$/, `one server runs: ${before}`);
    process.kill(Number(before));
    const now = await until(() => {
      try {
        const pid = execFileSync('pgrep', ['-f', 'claimtag lsp'], { encoding: 'utf8' }).trim();
        return pid !== before && pid;
      } catch {
        return false;
      }
    }, 'a new server');
    assert.match(now, /^\d+$/);
    const doc = vscode.workspace.textDocuments.find((d) => d.uri.path.endsWith('locked.conf'));
    await until(() => marks(doc).length > 0, 'the open files are looked at again');
  },
};

exports.run = async () => {
  const lines = [`VS Code ${vscode.version}`];
  let failed = 0;
  try {
    await until(() => vscode.extensions.getExtension('claimtag.claimtag')?.isActive, 'the plugin starts');
    for (const [name, step] of Object.entries(steps)) {
      try {
        await step();
        lines.push(`ok    ${name}`);
      } catch (err) {
        failed++;
        lines.push(`FAIL  ${name}: ${err.message}`);
      }
    }
  } catch (err) {
    failed++;
    lines.push(`FAIL  ${err.message}`);
  }
  lines.push(`== ${failed} failed`);
  fs.writeFileSync(process.env.REPORT, lines.join('\n') + '\n');
  if (failed) throw new Error(`${failed} step(s) failed`);
};
