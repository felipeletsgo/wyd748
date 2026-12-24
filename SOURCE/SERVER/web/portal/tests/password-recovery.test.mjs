import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { runLocalizedModule } from './portal-locale-fixture.mjs';
import test from 'node:test';
import ts from 'typescript';
import { portalDist as dist } from '../build-paths.mjs';

const compiled = ts.transpileModule(readFileSync(new URL('../src/lib/password-recovery.ts', import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const flush = () => new Promise(resolve => setImmediate(resolve));
const secret = '0123456789abcdef'.repeat(4);

function fixture(kind, { lang = 'en', hash = `#token=${secret}`, ready = true } = {}) {
  const calls = [], addresses = []; let challenge, isReady = ready;
  let responder = async () => ({ version: 1, status: 'accepted', username: 'Player1' });
  const form = { values: {}, handlers: {}, hidden: false, addEventListener(name, fn) { this.handlers[name] = fn; }, reset() { this.values = {}; },
    submit() { this.handlers.submit({ preventDefault() {} }); } };
  const button = { disabled: true }, status = { textContent: '', dataset: {} };
  class RegistrationChallenge {
    token = ''; resets = 0;
    constructor(_container, changed) { this.changed = changed; challenge = this; }
    async start() {}
    solve(value) { this.token = value; this.changed(); }
    reset() { this.token = ''; this.resets++; this.changed(); }
  }
  const context = { exports: {}, document: { documentElement: { lang } }, location: { hash, pathname: '/new-password/' },
    history: { replaceState: (_state, _title, url) => addresses.push(url) }, require: () => ({ RegistrationChallenge }),
    FormData: class { constructor(source) { this.values = { ...source.values }; } get(key) { return this.values[key] ?? null; } } };
  runLocalizedModule(compiled, context);
  const api = async (path, body) => { calls.push([path, { ...body }]); return responder(); };
  const controller = kind === 'ask' ? new context.exports.PasswordRecovery(form, button, status, {}, api, () => isReady)
    : new context.exports.PasswordReset(form, button, status, api, () => isReady);
  return { controller, form, button, status, calls, addresses, get challenge() { return challenge; },
    respond: value => { responder = value; }, ready: () => { isReady = true; controller.update(); } };
}
const refuse = (message, status, answered) => async () => { throw Object.assign(new Error(message), { status, answered }); };

test('the request needs a session and a verification token, and uses the token once', async () => {
  const f = fixture('ask', { lang: 'pt-BR', ready: false }); f.form.values = { email: 'one@example.com' };
  f.challenge.solve('token-1'); f.form.submit(); await flush();
  assert.equal(f.calls.length, 0); assert.equal(f.button.disabled, true);
  f.ready(); assert.equal(f.button.disabled, false);
  f.form.submit(); f.form.submit(); await flush();
  assert.deepEqual(f.calls, [['/password-reset', { email: 'one@example.com', locale: 'pt', turnstileToken: 'token-1' }]]);
  assert.match(f.status.textContent, /^Se alguma conta usa este endereço/); assert.equal(f.status.dataset.error, 'false');
  assert.equal(f.challenge.resets, 1); assert.equal(f.button.disabled, true); assert.deepEqual(f.form.values, {});
});
test('a refused request keeps the address and shows the reason after the verification resets', async () => {
  const f = fixture('ask'); f.form.values = { email: 'one@example.com' };
  f.respond(refuse('Please wait before trying again', 429));
  f.challenge.solve('token-1'); f.form.submit(); await flush();
  assert.equal(f.calls[0][1].locale, 'en');
  assert.equal(f.status.textContent, 'Please wait before trying again'); assert.equal(f.status.dataset.error, 'true');
  assert.equal(f.form.values.email, 'one@example.com');
});
test('the link changes the password once and leaves the address bar', async () => {
  const f = fixture('use', { ready: false });
  assert.equal(f.button.disabled, true); assert.deepEqual(f.addresses, []); f.ready();
  f.form.values = { newPassword: 'Changed99', newPasswordConfirmation: 'Changed98' }; f.form.submit(); await flush();
  assert.equal(f.calls.length, 0); assert.match(f.status.textContent, /do not match/);
  f.form.values = { newPassword: 'Changed99', newPasswordConfirmation: 'Changed99' }; f.form.submit(); await flush();
  assert.deepEqual(f.calls, [['/password-reset/complete', { token: secret, newPassword: 'Changed99', newPasswordConfirmation: 'Changed99' }]]);
  assert.match(f.status.textContent, /account Player1/); assert.equal(f.status.dataset.error, 'false');
  assert.equal(f.form.hidden, true); assert.deepEqual(f.addresses, ['/new-password/']); assert.deepEqual(f.form.values, {});
  f.form.submit(); await flush(); assert.equal(f.calls.length, 1);
});
test('a missing or spent link closes the form; a lost answer does not claim a result', async () => {
  for (const hash of ['', '#token=short', `#token=${secret}0`, `#other=${secret}`]) {
    const f = fixture('use', { hash });
    assert.equal(f.form.hidden, true, hash); assert.equal(f.status.dataset.error, 'true'); assert.equal(f.button.disabled, true);
  }
  for (const [code, message, expected, hidden, answered] of [
    [410, 'This link expired or was already used; request a new one', /expired/, true],
    [429, 'Please wait before trying again', /Please wait/, false],
    [503, 'Password change unavailable; your password did not change', /did not change/, false],
    [503, 'Service unavailable. Please try again later.', /not confirmed/, false, false],
    [502, 'Service unavailable', /not confirmed/, false], [undefined, 'timeout', /not confirmed/, false],
  ]) {
    const f = fixture('use'); f.respond(refuse(message, code, answered));
    f.form.values = { newPassword: 'Changed99', newPasswordConfirmation: 'Changed99' }; f.form.submit(); await flush();
    assert.match(f.status.textContent, expected); assert.equal(f.form.hidden, hidden); assert.equal(f.status.dataset.error, 'true');
    assert.deepEqual(f.form.values, {});
  }
});
test('the pages are private, translated and allowed to load the verification', () => {
  const page = path => readFileSync(new URL(`${path}/index.html`, dist), 'utf8');
  for (const path of ['forgot-password', 'new-password', 'register']) {
    assert.equal(page(path).includes('cloudflareinsights'), false, path);
    assert.equal(page(`pt/${path}`).includes('cloudflareinsights'), false, path);
  }
  assert.match(page('forgot-password'), /data-action="password_reset"/);
  assert.match(page('pt/forgot-password'), /Esqueceu a senha\?/); assert.match(page('pt/new-password'), /Criar uma nova senha/);
  assert.match(page('register'), /id="reg-email"[^>]*type="email"/);
  assert.equal(/id="reg-email"[^>]*\srequired/.test(page('register')), false);
  assert.match(page('pt/player'), /href="\/pt\/forgot-password\/"/);
  const caddy = readFileSync(new URL('../../../../../tools/deployment/vps/wyd-site.caddy', import.meta.url), 'utf8');
  for (const matcher of ['@standard not path', '@registration path']) {
    const paths = caddy.split('\n').find(line => line.trim().startsWith(matcher)).trim().split(/\s+/);
    for (const path of ['/forgot-password', '/forgot-password/', '/pt/forgot-password', '/pt/forgot-password/']) assert.ok(paths.includes(path), `${matcher} ${path}`);
  }
});
