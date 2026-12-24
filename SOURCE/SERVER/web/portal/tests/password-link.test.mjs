import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import test from 'node:test';
import ts from 'typescript';

const source = ts.transpileModule(readFileSync(new URL('../src/scripts/password-link.ts', import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const page = readFileSync(new URL('../src/components/PasswordLink.astro', import.meta.url), 'utf8');

function setup(api) {
  const elements = new Map();
  const get = id => {
    assert.ok(page.includes(`id="${id}"`), `the page has no ${id}`);
    if (!elements.has(id)) elements.set(id, { value: '', textContent: '', hidden: id === 'password-link-result', disabled: false, handlers: {},
      addEventListener(name, fn) { this.handlers[name] = fn; }, reset() { get('password-link-account').value = ''; get('password-link-pin').value = ''; } });
    return elements.get(id);
  };
  const context = { exports: {}, document: { getElementById: get }, Date, Error, encodeURIComponent };
  vm.runInNewContext(source, context);
  const panel = context.exports.setupPasswordLink(api, error => error.message);
  const submit = (account = 'Player') => {
    get('password-link-account').value = account;
    get('password-link-pin').value = '123456';
    get('password-link-language').value = 'pt';
    return get('password-link-form').handlers.submit({ preventDefault() {} });
  };
  return { get, panel, submit };
}
const link = { version: 1, account: 'player', url: 'https://example.test/pt/new-password/#token=abc', expiresAt: '2026-12-23T12:30:00Z' };

test('The staff password link shows the link once and clears the PIN', async () => {
  const calls = [];
  const { get, panel, submit } = setup(async (...args) => { calls.push(args); return link; });
  await submit();
  assert.equal(JSON.stringify(calls), JSON.stringify([['/staff/accounts/player/password-link', 'POST', { version: 1, language: 'pt', adminPin: '123456' }]]));
  assert.equal(get('password-link-url').value, link.url);
  assert.equal(get('password-link-result').hidden, false);
  assert.equal(get('password-link-pin').value, '');
  assert.equal(get('password-link-submit').disabled, false);
  panel.reset();
  assert.equal(get('password-link-url').value, '');
  assert.equal(get('password-link-result').hidden, true);
});

test('The staff password link rejects invalid names and never shows a link for another account', async () => {
  let calls = 0;
  const { get, submit } = setup(async () => { calls++; return { ...link, account: 'other' }; });
  await submit('bad name');
  assert.equal(calls, 0);
  await submit();
  assert.equal(get('password-link-url').value, '');
  assert.match(get('password-link-status').textContent, /Invalid link response/);
});

test('A link that arrives after sign-out is discarded', async () => {
  let answer;
  const { get, panel, submit } = setup(() => new Promise(resolve => { answer = resolve; }));
  const pending = submit();
  panel.reset();
  answer(link);
  await pending;
  assert.equal(get('password-link-url').value, '');
  assert.equal(get('password-link-result').hidden, true);
  assert.equal(get('password-link-submit').disabled, false);
});
