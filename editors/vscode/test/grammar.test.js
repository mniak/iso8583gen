const assert = require('node:assert/strict');
const fs = require('node:fs');
const test = require('node:test');
const onig = require('vscode-oniguruma');
const { Registry } = require('vscode-textmate');
const grammar = require('../syntaxes/iso8583.tmLanguage.json');

test('highlighting recovers after unfinished strings and handles multiline comments', async () => {
  const wasm = fs.readFileSync(require.resolve('vscode-oniguruma/release/onig.wasm'));
  await onig.loadWASM(wasm.buffer.slice(wasm.byteOffset, wasm.byteOffset + wasm.length));
  const registry = new Registry({
    onigLib: Promise.resolve(onig),
    loadGrammar: async () => grammar
  });
  const language = await registry.loadGrammar(grammar.scopeName);
  let stack;
  function scope(line, text) {
    const result = language.tokenizeLine(line, stack);
    stack = result.ruleStack;
    const at = line.indexOf(text);
    return result.tokens.find(t => t.startIndex <= at && at < t.endIndex).scopes.at(-1);
  }
  assert.match(scope('message Request {', 'Request'), /^entity.name.type/);
  assert.match(scope('mti = "080', '080'), /^string/);
  assert.match(scope('2: pan llvar(', 'llvar'), /^storage.type/);
  assert.match(scope('/* type', 'type'), /^comment.block/);
  assert.match(scope('message */ 0x9F:', '0x9F'), /^constant.numeric/);
});
