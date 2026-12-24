import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { runLocalizedModule } from './portal-locale-fixture.mjs';
import test from 'node:test';
import ts from 'typescript';

const read = path => readFileSync(new URL(path, import.meta.url), 'utf8');
const compile = source => ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const compiled = compile(read('../src/lib/password-change.ts'));
const flush = () => new Promise(resolve => setImmediate(resolve));

function fixture(lang = 'en') {
  const calls = []; let identity = 'csrf-current', changed = 0;
  let responder = async () => ({ version: 1, status: 'changed' });
  const form = {
    values: {}, handlers: {}, addEventListener(name, fn) { this.handlers[name] = fn; }, reset() { this.values = {}; },
    submit() { this.handlers.submit({ preventDefault() {} }); },
  };
  const button = { disabled: false }, status = { textContent: '', dataset: {} };
  const context = { exports: {}, document: { documentElement: { lang } },
    FormData: class { constructor(source) { this.values = { ...source.values }; } get(key) { return this.values[key] ?? null; } } };
  runLocalizedModule(compiled, context);
  const controller = new context.exports.PasswordChange(form, button, status,
    async (path, body) => { calls.push([path, { ...body }]); return responder(); }, () => identity, () => { changed++; });
  const fill = (current, next, confirmation = next) => {
    form.values = { currentPassword: current, newPassword: next, newPasswordConfirmation: confirmation };
  };
  return { controller, form, button, status, calls, fill, respond: value => { responder = value; },
    identity: value => { identity = value; }, get changed() { return changed; } };
}
const refuse = (message, status, answered) => async () => { throw Object.assign(new Error(message), { status, answered }); };

test('a confirmed change clears the form and refreshes the session list', async () => {
  const f = fixture(); f.fill('Current1', 'Changed99'); f.form.submit();
  assert.equal(f.button.disabled, true);
  f.form.submit(); await flush();
  assert.deepEqual(f.calls, [['/password', { currentPassword: 'Current1', newPassword: 'Changed99', newPasswordConfirmation: 'Changed99' }]]);
  assert.match(f.status.textContent, /^Password changed/); assert.equal(f.status.dataset.error, 'false');
  assert.equal(f.changed, 1); assert.deepEqual(f.form.values, {}); assert.equal(f.button.disabled, false);
});
test('refusals show the API message and a lost answer does not claim a result', async () => {
  const f = fixture();
  for (const [status, message, expected, answered] of [
    [403, 'Current password is incorrect', /^Current password is incorrect$/],
    [503, 'Password change unavailable; your password did not change', /did not change/],
    [502, 'Service unavailable. Please try again later.', /not confirmed/],
    [503, 'Service unavailable. Please try again later.', /not confirmed/, false],
    [undefined, 'The operation timed out', /not confirmed/],
  ]) {
    f.fill('Current1', 'Changed99'); f.respond(refuse(message, status, answered)); f.form.submit(); await flush();
    assert.match(f.status.textContent, expected); assert.equal(f.status.dataset.error, 'true');
    assert.deepEqual(f.form.values, {}); assert.equal(f.button.disabled, false);
  }
  assert.equal(f.changed, 0);
});
test('a different confirmation or a missing session sends no password', async () => {
  const f = fixture(); f.fill('Current1', 'Changed99', 'Changed98'); f.form.submit(); await flush();
  assert.equal(f.status.textContent, 'passwords do not match');
  f.identity(undefined); f.fill('Current1', 'Changed99'); f.form.submit(); await flush();
  assert.equal(f.calls.length, 0);
});
test('an answer for a cleared session is discarded', async () => {
  const f = fixture(); let complete;
  f.respond(() => new Promise(resolve => { complete = resolve; }));
  f.fill('Current1', 'Changed99'); f.form.submit();
  f.controller.clear(); f.identity('other'); complete({}); await flush();
  assert.equal(f.status.textContent, ''); assert.equal(f.changed, 0); assert.equal(f.button.disabled, false);
});
test('every password phrase has a Portuguese translation', async () => {
  const phrases = { exports: {} };
  new Function('exports', compile(read('../src/lib/portal-pt.ts')))(phrases.exports);
  const page = read('../src/pages/player.astro');
  const section = page.slice(page.indexOf('id="password-view"'), page.indexOf('{t("Website sessions")}'));
  const used = [...(section + read('../src/lib/password-change.ts')).matchAll(/\bt\("([^"]+)"\)/g)].map(match => match[1]);
  const api = [...read('../../../internal/playerportal/password.go').matchAll(/(?:failure\(w, \d+, |unavailable = )"([^"]+)"/g)].map(match => match[1]);
  assert.ok(used.length > 8 && api.length > 6);
  for (const phrase of [...used, ...api]) assert.ok(Object.hasOwn(phrases.exports.default, phrase), phrase);
  const f = fixture('pt-BR'); f.fill('Current1', 'Changed99'); f.form.submit(); await flush();
  assert.match(f.status.textContent, /^Senha alterada/);
});
