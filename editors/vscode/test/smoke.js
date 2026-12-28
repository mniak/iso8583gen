const assert = require('node:assert/strict');
const path = require('node:path');
const vscode = require('vscode');

exports.run = async () => {
  const file = path.resolve(__dirname, 'invalid.iso8583');
  const doc = await vscode.workspace.openTextDocument(file);
  assert.equal(doc.languageId, 'iso8583');
  await vscode.window.showTextDocument(doc);
  await new Promise((resolve, reject) => {
    const timeout = setTimeout(() => reject(new Error('No diagnostics from iso8583lsp')), 15000);
    const check = () => {
      if (vscode.languages.getDiagnostics(doc.uri).length) {
        clearTimeout(timeout);
        listener.dispose();
        resolve();
      }
    };
    const listener = vscode.languages.onDidChangeDiagnostics(check);
    check();
  });

  const content = `package demo;
type Trace=fixed(6) numeric ascii;
message Request { 11: stan Trace; }
message Response { 11: stan Trace; }`;
  const buffer = await vscode.workspace.openTextDocument({ language: 'iso8583', content });
  await vscode.window.showTextDocument(buffer);
  const pos = buffer.positionAt(content.indexOf('stan Trace') + 5);
  const run = (cmd, ...args) => vscode.commands.executeCommand(`vscode.execute${cmd}Provider`, buffer.uri, ...args);
  const defs = await run('Definition', pos);
  assert.equal(defs[0].range.start.line, 1);
  assert.equal((await run('Reference', pos)).length, 3);
  assert.equal((await vscode.commands.executeCommand('vscode.executeDocumentHighlights', buffer.uri, pos)).length, 3);
  assert.equal((await run('DocumentRename', pos, 'TraceNumber')).get(buffer.uri).length, 3);
  const local = buffer.positionAt(content.indexOf('stan'));
  assert.equal((await run('DocumentRename', local, 'sequence')).get(buffer.uri).length, 1);
  assert.ok((await run('Hover', pos)).length);
  assert.ok((await run('CompletionItem', pos)).items.some(item => item.label === 'Trace'));
  assert.ok((await run('DocumentSymbol')).some(item => item.name === 'Request'));
  assert.ok((await run('FormatDocument', { tabSize: 2, insertSpaces: true })).length);
};
