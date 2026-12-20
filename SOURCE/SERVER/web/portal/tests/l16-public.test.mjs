import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';
import ts from 'typescript';

const compiledCache = new Map();
function compileTS(relPath) {
  if (!compiledCache.has(relPath)) {
    const source = readFileSync(new URL(relPath, import.meta.url), 'utf8');
    compiledCache.set(relPath, ts.transpileModule(source, {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
    }).outputText);
  }
  return compiledCache.get(relPath);
}

const flush = async () => {
  for (let i = 0; i < 6; i++) await new Promise(resolve => setImmediate(resolve));
};

function deferred() {
  let resolve, reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

class Element {
  children = [];
  dataset = {};
  handlers = {};
  attributes = {};
  disabled = false;
  hidden = false;
  open = false;
  textContent = '';
  value = '';
  className = '';
  src = '';
  href = '';
  type = '';
  name = '';
  files = null;
  resets = 0;
  removed = false;
  constructor(tag = 'div', id = '') { this.tag = tag; this.id = id; }
  addEventListener(name, fn) {
    if (!this.handlers[name]) this.handlers[name] = [];
    this.handlers[name].push(fn);
  }
  dispatch(name, event = {}) {
    const payload = { currentTarget: this, preventDefault() {}, ...event };
    return Promise.all((this.handlers[name] ?? []).map(fn => fn(payload)));
  }
  append(...children) {
    for (const child of children) this.children.push(...(child.tag === 'fragment' ? child.children : [child]));
  }
  replaceChildren(...children) { this.textContent = ''; this.children = []; this.append(...children); }
  removeAttribute(name) { delete this.attributes[name]; if (name === 'src') this.src = ''; }
  setAttribute(name, value) { this.attributes[name] = value; }
  reset() { this.resets++; }
  remove() { this.removed = true; }
  matches(selector) {
    return selector.split(',').some(part => {
      const s = part.trim();
      if (s === 'button[type="submit"]') return this.tag === 'button' && this.type === 'submit';
      if (s === 'input[type="password"]') return this.tag === 'input' && this.type === 'password';
      return this.tag === s;
    });
  }
  querySelectorAll(selector) {
    const out = [];
    for (const child of this.children) {
      if (child.matches(selector)) out.push(child);
      out.push(...child.querySelectorAll(selector));
    }
    return out;
  }
  querySelector(selector) { return this.querySelectorAll(selector)[0] ?? null; }
}

class FakeFormData {
  constructor(form) {
    this.values = new Map();
    for (const input of form.querySelectorAll('input')) {
      if (input.name) this.values.set(input.name, input.value);
    }
  }
  get(key) { return this.values.has(key) ? this.values.get(key) : null; }
}

function jsonReply(status, body) {
  return { ok: status >= 200 && status < 300, status, json: async () => body };
}

function textReply(status) {
  return { ok: status >= 200 && status < 300, status, json: async () => { throw new SyntaxError('invalid json'); } };
}

function loadModule(ctx, relPath, loaded) {
  if (loaded.has(relPath)) return loaded.get(relPath).exports;
  const mod = { exports: {} };
  loaded.set(relPath, mod);
  const req = spec => {
    if (!spec.startsWith('./')) throw new Error(`Unexpected import: ${spec}`);
    return loadModule(ctx, `../src/lib/${spec.slice(2)}.ts`, loaded);
  };
  const fn = vm.runInContext(`(function(exports, require, module) {\n${compileTS(relPath)}\n})`, ctx);
  fn(mod.exports, req, mod);
  return mod.exports;
}

function createPortalHarness({ page = 'player', lang = 'en', onFetch }) {
  const nodes = new Map();
  const reg = (id, tag = 'div', props = {}) => {
    const el = new Element(tag, id);
    Object.assign(el, props);
    nodes.set(id, el);
    return el;
  };
  if (page === 'player') {
    reg('login-panel', 'section');
    const loginForm = reg('login-form', 'form');
    const loginSubmit = new Element('button'); loginSubmit.type = 'submit'; loginSubmit.disabled = true;
    const loginUser = new Element('input'); loginUser.name = 'username'; loginUser.value = 'Player1';
    const loginPass = new Element('input'); loginPass.name = 'password'; loginPass.type = 'password'; loginPass.value = 'secret123';
    loginForm.append(loginUser, loginPass, loginSubmit);
    reg('login-challenge', 'div', { dataset: { sitekey: '0xTESTKEY', action: 'login' } });
    reg('login-status', 'p');
    reg('profile-panel', 'section', { hidden: true });
    reg('character-panel', 'section', { hidden: true });
    for (const id of ['character-title', 'character-stats', 'character-equipment', 'character-asof', 'character-status',
      'inventory-items', 'inventory-summary', 'inventory-asof', 'inventory-status']) reg(id);
    reg('character-refresh', 'button'); reg('inventory-view', 'details'); reg('inventory-refresh', 'button');
    reg('profile-username', 'span'); reg('profile-balance', 'span'); reg('profile-created', 'p');
    reg('profile-asof', 'p'); reg('profile-status', 'p'); reg('profile-characters', 'tbody');
    reg('logout-button', 'button');
    reg('logout-status', 'p');
    reg('cargo-view', 'details'); reg('cargo-items', 'ul'); reg('cargo-summary', 'span');
    reg('cargo-asof', 'p'); reg('cargo-status', 'p'); reg('cargo-refresh', 'button', { disabled: true });
    reg('guild-panel', 'section', { hidden: true }); reg('guild-title', 'h2'); reg('guild-details', 'div');
    reg('guild-mark', 'img', { hidden: true });
    const guildForm = reg('guild-mark-form', 'form', { hidden: true });
    const guildFile = reg('guild-mark-file', 'input');
    const guildSubmit = new Element('button'); guildSubmit.type = 'submit';
    const guildRemove = reg('guild-mark-remove', 'button', { hidden: true });
    guildForm.append(guildFile, guildSubmit, guildRemove);
    reg('guild-status', 'p');
    reg('guild-retry', 'button', { hidden: true });
    reg('account-sessions', 'ul'); reg('sessions-status', 'p');
    reg('sessions-refresh', 'button'); reg('sessions-revoke-all', 'button');
  } else {
    const regForm = reg('registration-form', 'form');
    const regSubmit = new Element('button'); regSubmit.type = 'submit'; regSubmit.disabled = true;
    const regUser = new Element('input'); regUser.name = 'username'; regUser.value = 'Player1';
    const regPass = new Element('input'); regPass.name = 'password'; regPass.type = 'password'; regPass.value = 'secret123';
    const regConfirm = new Element('input'); regConfirm.name = 'passwordConfirmation'; regConfirm.type = 'password'; regConfirm.value = 'secret123';
    regForm.append(regUser, regPass, regConfirm, regSubmit);
    reg('registration-challenge', 'div', { dataset: { sitekey: '0xTESTKEY' } });
    reg('registration-status', 'p');
  }

  const scripts = [];
  const requests = [];
  const timers = [];
  let reloads = 0;
  let widgetOptions;
  const document = {
    documentElement: { lang },
    getElementById: id => nodes.get(id) ?? null,
    querySelector: selector => {
      const m = /^#([a-z0-9-]+)\s+(.+)$/i.exec(selector.trim());
      return m ? nodes.get(m[1])?.querySelector(m[2]) ?? null : null;
    },
    createElement: tag => new Element(tag),
    createDocumentFragment: () => new Element('fragment'),
    head: { append: script => { scripts.push(script); } },
  };
  const windowObj = {
    setTimeout: (fn, ms) => { timers.push({ fn, ms, cleared: false }); return timers.length; },
    clearTimeout: id => { if (timers[id - 1]) timers[id - 1].cleared = true; },
    turnstile: {
      render: (_container, opts) => { widgetOptions = opts; return 'widget-1'; },
      reset: () => {},
    },
  };
  const sandbox = {
    document,
    window: windowObj,
    navigator: { language: lang },
    location: { reload: () => { reloads++; } },
    AbortSignal: { timeout: () => ({}) },
    FormData: FakeFormData,
    Intl,
    btoa,
    fetch: async (url, init) => {
      const path = url.replace(/^\/api\/player\/v1/, '');
      requests.push({ path, method: init?.method ?? 'GET', body: init?.body });
      return onFetch(path, init, requests.length);
    },
  };
  const ctx = vm.createContext(sandbox);
  const loaded = new Map();
  const exports = loadModule(ctx, '../src/lib/player-portal.ts', loaded);
  return {
    ctx, exports, nodes, requests, scripts, timers,
    el: id => nodes.get(id),
    submit: formId => nodes.get(formId).querySelector('button[type="submit"]'),
    get reloads() { return reloads; },
    get widgetOptions() { return widgetOptions; },
    setLang: value => { document.documentElement.lang = value; sandbox.navigator.language = value; },
  };
}

const tsNow = '2026-10-13T12:00:00Z';
const authSession = { version: 1, authenticated: true, username: 'Player1', csrf: 'csrf-1' };
const anonSession = { version: 1, authenticated: false, username: '', csrf: 'csrf-anon' };
const sampleProfile = {
  version: 1,
  profile: { username: 'Player1', donate: 500, createdAt: tsNow, asOf: tsNow, characters: [] },
};
const sampleSessions = {
  version: 1,
  asOf: tsNow,
  sessions: [{ id: 's1', current: true, createdAt: tsNow, lastSeenAt: tsNow, expiresAt: tsNow }],
};
const sampleCargo = {
  version: 1,
  source: 'persisted snapshot',
  storage: {
    capacity: 126,
    gold: 2500,
    asOf: tsNow,
    items: [{ slot: 0, itemId: 412, name: 'Laktorerium', quantity: 5, effects: [61, 5, 0, 0, 0, 0] }],
  },
};
const makeGuild = (overrides = {}) => ({
  target: 'first',
  choices: [{ name: 'Alpha', target: 'first', character: 'Knight' }],
  version: 1,
  source: 'persisted snapshot',
  character: 'Knight',
  rank: 9,
  leader: true,
  marksEnabled: true,
  mark: { url: '/patch/guildmark/b00000001.bmp', updatedAt: tsNow },
  guild: {
    id: 1,
    name: 'Alpha',
    kingdom: 7,
    fame: 1200,
    members: [{ name: 'Knight', rank: 9 }, { name: 'Archer', rank: 0 }],
  },
  ...overrides,
});

test('L16 public WEB-59 logout runs during slow profile and sessions, guards clicks, invalidates late reads and reports failure', async () => {
  const pendingProfile = deferred();
  const pendingSessions = deferred();
  const pendingLogout = deferred();
  const h = createPortalHarness({
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return pendingProfile.promise;
      if (path === '/sessions') return pendingSessions.promise;
      if (path === '/logout') return pendingLogout.promise;
      throw new Error(`Unexpected path: ${path}`);
    },
  });
  await flush();
  assert.equal(h.el('profile-panel').hidden, false);
  assert.equal(h.el('logout-button').handlers.click.length, 1);
  // Click logout while profile and sessions are still pending; second click must not start another request.
  const firstClick = h.el('logout-button').dispatch('click');
  const secondClick = h.el('logout-button').dispatch('click');
  assert.equal(h.requests.filter(r => r.path === '/logout').length, 1);
  assert.equal(h.el('logout-button').disabled, true);
  assert.equal(h.el('logout-status').textContent, 'Signing out…');
  assert.equal(h.el('logout-status').dataset.error, 'false');
  pendingLogout.resolve(jsonReply(200, { version: 1, status: 'signed-out' }));
  await Promise.all([firstClick, secondClick]);
  assert.equal(h.reloads, 1);
  assert.equal(h.el('profile-panel').hidden, true);
  // Late profile and sessions replies after logout must be ignored.
  pendingProfile.resolve(jsonReply(200, sampleProfile));
  pendingSessions.resolve(jsonReply(200, sampleSessions));
  await flush();
  assert.equal(h.el('profile-username').textContent, '');
  assert.equal(h.el('account-sessions').children.length, 0);

  // Failure path: visible error, button re-enabled, retry works, PT localization works.
  let logoutAttempts = 0;
  const failPending = deferred();
  const hPt = createPortalHarness({
    lang: 'pt-BR',
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return deferred().promise;
      if (path === '/sessions') return deferred().promise;
      if (path === '/logout') {
        logoutAttempts++;
        return logoutAttempts === 1 ? failPending.promise : jsonReply(200, { version: 1, status: 'signed-out' });
      }
      return jsonReply(404, { version: 1, error: 'None' });
    },
  });
  await flush();
  const failedLogout = hPt.el('logout-button').dispatch('click');
  assert.equal(hPt.el('logout-status').textContent, 'Saindo…');
  failPending.resolve(jsonReply(503, { version: 1, error: 'Logout unavailable' }));
  await failedLogout;
  assert.equal(hPt.el('logout-status').textContent, 'Logout unavailable');
  assert.equal(hPt.el('logout-status').dataset.error, 'true');
  assert.equal(hPt.el('logout-button').disabled, false);
  await hPt.el('logout-button').dispatch('click');
  assert.equal(logoutAttempts, 2);
  assert.equal(hPt.reloads, 1);
});

test('L16 public WEB-04 preserves verification errors across both event orders on login and registration forms', async () => {
  for (const [page, formId, statusId] of [['player', 'login-form', 'login-status'], ['register', 'registration-form', 'registration-status']]) {
    // Order 1: verification fails BEFORE /session resolves.
    const sess1 = deferred();
    const h1 = createPortalHarness({ page, onFetch: path => path === '/session' ? sess1.promise : jsonReply(200, {}) });
    h1.scripts[0].onerror();
    await flush();
    assert.match(h1.el(statusId).textContent, /Human verification unavailable/);
    assert.equal(h1.el(statusId).dataset.error, 'true');
    assert.equal(h1.submit(formId).disabled, true);
    sess1.resolve(jsonReply(200, anonSession));
    await flush();
    assert.match(h1.el(statusId).textContent, /Human verification unavailable/);
    assert.equal(h1.el(statusId).dataset.error, 'true');
    assert.equal(h1.submit(formId).disabled, true);

    // Order 2: /session resolves BEFORE verification fails.
    const h2 = createPortalHarness({ page, onFetch: () => jsonReply(200, anonSession) });
    await flush();
    assert.equal(h2.submit(formId).disabled, true);
    h2.scripts[0].onerror();
    await flush();
    assert.match(h2.el(statusId).textContent, /Human verification unavailable/);
    assert.equal(h2.el(statusId).dataset.error, 'true');
    assert.equal(h2.submit(formId).disabled, true);

    // Recovery: provider error clears only when the challenge owner yields a valid token.
    const h3 = createPortalHarness({ page, onFetch: () => jsonReply(200, anonSession) });
    await flush();
    h3.scripts[0].onload();
    await flush();
    h3.widgetOptions['error-callback']();
    assert.match(h3.el(statusId).textContent, /Human verification unavailable/);
    assert.equal(h3.submit(formId).disabled, true);
    h3.widgetOptions.callback('fresh-token');
    assert.equal(h3.el(statusId).textContent, '');
    assert.equal(h3.submit(formId).disabled, false);
  }
});

test('L16 public WEB-05 and PERF-13 wrap long item headings and load player-portal only on player and register pages', () => {
  const css = readFileSync(new URL('../src/styles/public.css', import.meta.url), 'utf8');
  assert.match(css, /\.page-title\s+h1\s*\{[^}]*overflow-wrap:\s*anywhere/);
  const layout = readFileSync(new URL('../src/layouts/Public.astro', import.meta.url), 'utf8');
  const sharedScript = readFileSync(new URL('../src/components/PlayerPortalScript.astro', import.meta.url), 'utf8');
  const player = readFileSync(new URL('../src/pages/player.astro', import.meta.url), 'utf8');
  const register = readFileSync(new URL('../src/pages/register.astro', import.meta.url), 'utf8');
  assert.equal(layout.includes('player-portal'), false);
  assert.equal(layout.includes('PlayerPortalScript'), false);
  assert.match(sharedScript, /<script>\s*import\s+['"]\.\.\/lib\/player-portal['"];?\s*<\/script>/);
  assert.equal(player.includes('player-portal'), false);
  assert.equal(register.includes('player-portal'), false);
  assert.match(player, /import\s+PlayerPortalScript\s+from\s+['"]\.\.\/components\/PlayerPortalScript\.astro['"]/);
  assert.match(player, /<PlayerPortalScript\s*\/>/);
  assert.match(register, /import\s+PlayerPortalScript\s+from\s+['"]\.\.\/components\/PlayerPortalScript\.astro['"]/);
  assert.match(register, /<PlayerPortalScript\s*\/>/);
});

test('L16 public WEB-32 WEB-33 WEB-34 news parser checks UTC round-trip dates, safe decimal numbers and plain-text category', () => {
  const ctx = vm.createContext({});
  const mod = { exports: {} };
  vm.runInContext(`(function(exports, module) {\n${compileTS('../src/data/news-format.ts')}\n})`, ctx)(mod.exports, mod);
  const { parseNewsPost } = mod.exports;
  const makePost = ({ number = '1', date = '2026-10-12', category = 'Announcement' } = {}) =>
    `---\nnumber: ${number}\nslug: sample-post\ndate: ${date}\ncategory: ${category}\ntitle: Update\nsummary: Plain text summary.\n---\n\nBody paragraph.\n`;

  for (const validDate of ['2000-02-29', '2024-02-29', '2026-01-31', '2026-04-30', '2026-12-31', '0001-01-01', '9999-12-31']) {
    assert.equal(parseNewsPost('sample-post.md', makePost({ date: validDate })).date, validDate);
  }
  for (const badDate of ['2026-02-29', '2026-02-30', '2026-04-31', '2100-02-29', '1900-02-29', '2026-13-01', '2026-00-10', '2026-01-00']) {
    assert.throws(() => parseNewsPost('sample-post.md', makePost({ date: badDate })), /invalid date/);
  }
  for (const [raw, expected] of [['1', 1], ['42', 42], ['9007199254740991', 9007199254740991]]) {
    assert.equal(parseNewsPost('sample-post.md', makePost({ number: raw })).number, expected);
  }
  for (const badNum of ['0', '-1', '1.0', '1.5', '1e2', '0x10', '+1', '9007199254740992', '9007199254740993', '99999999999999999999']) {
    assert.throws(() => parseNewsPost('sample-post.md', makePost({ number: badNum })), /positive integer/);
  }
  assert.equal(parseNewsPost('sample-post.md', makePost({ category: 'Client and server' })).category, 'Client and server');
  for (const badCat of ['<b>Announcement</b>', '<script>alert(1)</script>', '<!--note-->', '</p>']) {
    assert.throws(() => parseNewsPost('sample-post.md', makePost({ category: badCat })), /HTML is not allowed/);
  }
});

test('L16 public WEB-61 Cargo activates before profile, stays lazy collapsed, stays open when profile fails and retries errors', async () => {
  const pendingProfile = deferred();
  const pendingCargo = deferred();
  const h = createPortalHarness({
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return pendingProfile.promise;
      if (path === '/sessions') return jsonReply(200, sampleSessions);
      if (path === '/cargo') return pendingCargo.promise;
      return jsonReply(404, { version: 1, error: 'None' });
    },
  });
  await flush();
  // Collapsed Cargo must not load automatically.
  assert.equal(h.requests.filter(r => r.path === '/cargo').length, 0);
  h.el('cargo-view').open = true;
  await h.el('cargo-view').dispatch('toggle');
  assert.equal(h.requests.filter(r => r.path === '/cargo').length, 1);
  // Profile fails while Cargo is open: Cargo must remain open and finish its independent read.
  pendingProfile.resolve(jsonReply(503, { version: 1, error: 'Profile unavailable' }));
  await flush();
  assert.equal(h.el('cargo-view').open, true);
  assert.equal(h.el('profile-status').dataset.error, 'true');
  pendingCargo.resolve(jsonReply(200, sampleCargo));
  await flush();
  assert.equal(h.el('cargo-view').open, true);
  assert.equal(h.el('cargo-items').children.length, 1);
  assert.equal(h.requests.filter(r => r.path === '/cargo').length, 1);

  // Independent Cargo failure shows retryable error and recovers on Refresh.
  let cargoCalls = 0;
  const hRetry = createPortalHarness({
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return jsonReply(503, { version: 1, error: 'Profile unavailable' });
      if (path === '/sessions') return jsonReply(200, sampleSessions);
      if (path === '/cargo') {
        cargoCalls++;
        return cargoCalls === 1 ? jsonReply(503, { version: 1, error: 'Cargo unavailable' }) : jsonReply(200, sampleCargo);
      }
      return jsonReply(404, { version: 1, error: 'None' });
    },
  });
  await flush();
  hRetry.el('cargo-view').open = true;
  await hRetry.el('cargo-view').dispatch('toggle');
  await flush();
  assert.equal(hRetry.el('cargo-status').dataset.error, 'true');
  assert.equal(hRetry.el('cargo-refresh').disabled, false);
  await hRetry.el('cargo-refresh').dispatch('click');
  await flush();
  assert.equal(cargoCalls, 2);
  assert.equal(hRetry.el('cargo-items').children.length, 1);
});

test('L16 public WEB-62 API status distinguishes missing guild, outage with manual retry, member access and disabled marks', async () => {
  // 1. Confirmed 404 hides the panel.
  const h404 = createPortalHarness({
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return jsonReply(200, sampleProfile);
      if (path === '/sessions') return jsonReply(200, sampleSessions);
      if (path === '/guild') return jsonReply(404, { version: 1, error: 'None of your characters belongs to a guild' });
      return jsonReply(404, { version: 1, error: 'Not found' });
    },
  });
  await flush();
  assert.equal(h404.el('guild-panel').hidden, true);
  assert.equal(h404.el('guild-panel').dataset.state, 'absent');
  assert.equal(h404.el('guild-retry').hidden, true);

  // 2. Temporary 503 outage stays visible with manual retry, no polling, and recovers on retry.
  const guildReplies = [
    () => jsonReply(503, { version: 1, error: 'Guild unavailable' }),
    () => jsonReply(200, makeGuild({ leader: true, marksEnabled: true })),
    () => textReply(502),
    () => jsonReply(200, makeGuild({ leader: false, marksEnabled: true })),
    () => jsonReply(200, makeGuild({ leader: true, marksEnabled: false, mark: null })),
  ];
  const h = createPortalHarness({
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return jsonReply(200, sampleProfile);
      if (path === '/sessions') return jsonReply(200, sampleSessions);
      if (path === '/guild') return guildReplies.shift()();
      return jsonReply(404, { version: 1, error: 'Not found' });
    },
  });
  await flush();
  const timersBefore = h.timers.length;
  assert.equal(h.el('guild-panel').hidden, false);
  assert.equal(h.el('guild-panel').dataset.state, 'unavailable');
  assert.equal(h.el('guild-retry').hidden, false);
  assert.equal(h.el('guild-retry').disabled, false);
  assert.equal(h.el('guild-status').dataset.error, 'true');
  assert.equal(h.el('guild-mark-form').hidden, true);
  assert.equal(h.timers.length, timersBefore);

  // Recover via manual retry -> leader controls shown.
  await h.el('guild-retry').dispatch('click');
  await flush();
  assert.equal(h.el('guild-panel').dataset.state, 'leader');
  assert.equal(h.el('guild-retry').hidden, true);
  assert.equal(h.el('guild-mark-form').hidden, false);
  assert.equal(h.el('guild-mark').hidden, false);
  assert.equal(h.el('guild-mark-remove').hidden, false);

  // Subsequent 502 non-JSON outage clears stale leader controls and offers retry again.
  h.el('guild-retry').hidden = false;
  await h.el('guild-retry').dispatch('click');
  await flush();
  assert.equal(h.el('guild-panel').dataset.state, 'unavailable');
  assert.equal(h.el('guild-details').children.length, 0);
  assert.equal(h.el('guild-mark').hidden, true);
  assert.equal(h.el('guild-mark').src, '');
  assert.equal(h.el('guild-mark-form').hidden, true);
  assert.equal(h.el('guild-mark-remove').hidden, true);
  assert.equal(h.el('guild-retry').hidden, false);

  // Recover as non-leader member.
  await h.el('guild-retry').dispatch('click');
  await flush();
  assert.equal(h.el('guild-panel').dataset.state, 'member');
  assert.equal(h.el('guild-mark-form').hidden, true);
  assert.match(h.el('guild-status').textContent, /Only the guild leader/);

  // Disabled marks explains why mark controls are hidden.
  h.el('guild-retry').hidden = false;
  await h.el('guild-retry').dispatch('click');
  await flush();
  assert.equal(h.el('guild-panel').dataset.state, 'marks-disabled');
  assert.equal(h.el('guild-mark-form').hidden, true);
  assert.equal(h.el('guild-mark-remove').hidden, true);
  assert.match(h.el('guild-status').textContent, /disabled/);

  // Portuguese localization and English fallback for outage/disabled-mark text.
  const hPt = createPortalHarness({
    lang: 'pt-BR',
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return jsonReply(200, sampleProfile);
      if (path === '/sessions') return jsonReply(200, sampleSessions);
      if (path === '/guild') return jsonReply(503, { version: 1, error: 'Guild unavailable' });
      return jsonReply(404, { version: 1, error: 'Not found' });
    },
  });
  await flush();
  assert.equal(hPt.el('guild-panel').dataset.state, 'unavailable');
  assert.equal(hPt.el('guild-retry').textContent, 'Tentar novamente');
  assert.match(hPt.el('guild-status').textContent, /temporariamente indisponíveis/);
});

test('L16 public WEB-63 sessions load on authenticated open once, respect busy guard, allow refresh and discard expired replies', async () => {
  const pendingProfile = deferred();
  const pendingSessions1 = deferred();
  const pendingSessions2 = deferred();
  let sessionCalls = 0;
  const h = createPortalHarness({
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return pendingProfile.promise;
      if (path === '/sessions') {
        sessionCalls++;
        return sessionCalls === 1 ? pendingSessions1.promise : pendingSessions2.promise;
      }
      if (path === '/guild') return jsonReply(404, { version: 1, error: 'None' });
      return jsonReply(404, { version: 1, error: 'Not found' });
    },
  });
  await flush();
  // Initial session read starts immediately before profile completes.
  assert.equal(sessionCalls, 1);
  assert.equal(h.el('sessions-refresh').disabled, true);
  // Manual refresh while busy must not trigger a duplicate read.
  await h.el('sessions-refresh').dispatch('click');
  assert.equal(sessionCalls, 1);
  // Completing profile must not trigger a duplicate automatic read.
  pendingProfile.resolve(jsonReply(200, sampleProfile));
  await flush();
  assert.equal(sessionCalls, 1);
  // Initial session read completes; explicit refresh now works.
  pendingSessions1.resolve(jsonReply(200, sampleSessions));
  await flush();
  assert.equal(h.el('account-sessions').children.length, 1);
  assert.equal(h.el('sessions-refresh').disabled, false);
  await h.el('sessions-refresh').dispatch('click');
  assert.equal(sessionCalls, 2);
  pendingSessions2.resolve(jsonReply(200, sampleSessions));
  await flush();
  assert.equal(h.el('account-sessions').children.length, 1);

  // Expired session (401 on profile) discards an in-flight /sessions reply.
  const lateSessions = deferred();
  const expiredProfile = deferred();
  const hExpired = createPortalHarness({
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return expiredProfile.promise;
      if (path === '/sessions') return lateSessions.promise;
      return jsonReply(404, { version: 1, error: 'None' });
    },
  });
  await flush();
  expiredProfile.resolve(jsonReply(401, { version: 1, error: 'Session expired' }));
  await flush();
  lateSessions.resolve(jsonReply(200, sampleSessions));
  await flush();
  assert.equal(hExpired.el('profile-panel').hidden, true);
  assert.equal(hExpired.el('account-sessions').children.length, 0);
});

test('L16 public WEB-64 member count uses locale plural rules in EN and PT with English fallback and preserves stored count', async () => {
  const ctx = vm.createContext({ Intl, btoa, document: { documentElement: { lang: 'en' } }, navigator: { language: 'en-US' } });
  const mod = loadModule(ctx, '../src/lib/guild-manager.ts', new Map());
  assert.equal(mod.formatGuildMemberCount(1, 'en'), '1 member');
  assert.equal(mod.formatGuildMemberCount(2, 'en-US'), '2 members');
  assert.equal(mod.formatGuildMemberCount(1, 'pt'), '1 membro');
  assert.equal(mod.formatGuildMemberCount(2, 'pt-BR'), '2 membros');
  assert.equal(mod.formatGuildMemberCount(1, 'fr-FR'), '1 member');
  assert.equal(mod.formatGuildMemberCount(3, ''), '3 members');

  // Verify GuildManager renders singular/plural in EN and PT without mutating guild.members.
  for (const [lang, count, expected] of [
    ['en', 1, '1 member'],
    ['en', 2, '2 members'],
    ['pt-BR', 1, '1 membro'],
    ['pt-BR', 2, '2 membros'],
    ['es-ES', 1, '1 member'],
  ]) {
    const guild = makeGuild({
      guild: {
        id: 1,
        name: 'Solo',
        kingdom: 7,
        fame: 50,
        members: Array.from({ length: count }, (_, i) => ({ name: `M${i}`, rank: i === 0 ? 9 : 0 })),
      },
    });
    const h = createPortalHarness({
      lang,
      onFetch: path => {
        if (path === '/session') return jsonReply(200, authSession);
        if (path === '/profile') return jsonReply(200, sampleProfile);
        if (path === '/sessions') return jsonReply(200, sampleSessions);
        if (path === '/guild') return jsonReply(200, guild);
        return jsonReply(404, { version: 1, error: 'None' });
      },
    });
    await flush();
    assert.equal(guild.guild.members.length, count);
    assert.ok(h.el('guild-details').children[0].textContent.includes(expected),
      `lang=${lang} count=${count} got=${h.el('guild-details').children[0].textContent}`);
  }
});

test('L16 revision WEB-59 preserves profile data arriving during failed logout without duplicate fetches and succeeds on retry', async () => {
  const pendingProfile = deferred();
  const pendingSessions = deferred();
  const pendingLogout1 = deferred();
  const pendingLogout2 = deferred();
  let logoutAttempts = 0;
  let guildCalls = 0;
  const h = createPortalHarness({
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return pendingProfile.promise;
      if (path === '/sessions') return pendingSessions.promise;
      if (path === '/logout') {
        logoutAttempts++;
        return logoutAttempts === 1 ? pendingLogout1.promise : pendingLogout2.promise;
      }
      if (path === '/guild') {
        guildCalls++;
        return jsonReply(404, { version: 1, error: 'None' });
      }
      throw new Error(`Unexpected path: ${path}`);
    },
  });
  await flush();
  assert.equal(h.el('profile-panel').hidden, false);
  assert.equal(h.el('logout-button').handlers.click.length, 1);
  assert.equal(h.el('logout-button').textContent, 'Logout');
  assert.equal(h.el('profile-status').textContent, 'Loading…');

  const firstLogout = h.el('logout-button').dispatch('click');
  const duplicateClick = h.el('logout-button').dispatch('click');
  assert.equal(logoutAttempts, 1);
  assert.equal(h.el('logout-button').disabled, true);
  assert.equal(h.el('logout-status').textContent, 'Signing out…');
  assert.equal(h.el('logout-status').dataset.error, 'false');

  // Order 1: profile resolves while logout is still in flight.
  pendingProfile.resolve(jsonReply(200, sampleProfile));
  await flush();
  assert.equal(h.el('profile-username').textContent, '');
  assert.equal(guildCalls, 0);
  assert.equal(h.el('logout-status').textContent, 'Signing out…');

  // Logout fails: error stays visible and preserved profile applies without a duplicate /profile read.
  pendingLogout1.resolve(jsonReply(503, { version: 1, error: 'Logout unavailable' }));
  await Promise.all([firstLogout, duplicateClick]);
  await flush();
  assert.equal(h.el('logout-status').textContent, 'Logout unavailable');
  assert.equal(h.el('logout-status').dataset.error, 'true');
  assert.equal(h.el('logout-button').disabled, false);
  assert.equal(h.el('profile-username').textContent, 'Player1');
  assert.equal(h.el('profile-balance').textContent, 'Cash: 500');
  assert.equal(h.el('profile-status').textContent, '');
  assert.equal(h.el('profile-status').dataset.error, 'false');
  assert.equal(h.requests.filter(r => r.path === '/profile').length, 1);
  assert.equal(h.requests.filter(r => r.path === '/sessions').length, 1);
  assert.equal(guildCalls, 1);

  pendingSessions.resolve(jsonReply(200, sampleSessions));
  await flush();
  assert.equal(h.el('account-sessions').children.length, 1);
  assert.equal(h.el('logout-status').textContent, 'Logout unavailable');
  assert.equal(h.el('logout-status').dataset.error, 'true');

  // Retry succeeds genuinely and clears profile and logout feedback.
  const retryLogout = h.el('logout-button').dispatch('click');
  assert.equal(logoutAttempts, 2);
  assert.equal(h.el('logout-button').disabled, true);
  assert.equal(h.el('logout-status').textContent, 'Signing out…');
  assert.equal(h.el('logout-status').dataset.error, 'false');
  pendingLogout2.resolve(jsonReply(200, { version: 1, status: 'signed-out' }));
  await retryLogout;
  assert.equal(h.reloads, 1);
  assert.equal(h.el('profile-panel').hidden, true);
  assert.equal(h.el('profile-username').textContent, '');
  assert.equal(h.el('logout-status').textContent, '');
  assert.equal(h.el('profile-status').textContent, '');
});

test('L16 revision WEB-59 keeps logout error visible when late profile settles after failed logout without duplicate fetches and succeeds on retry', async () => {
  const pendingProfile = deferred();
  const pendingSessions = deferred();
  const pendingLogout1 = deferred();
  const pendingLogout2 = deferred();
  let logoutAttempts = 0;
  let guildCalls = 0;
  const h = createPortalHarness({
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return pendingProfile.promise;
      if (path === '/sessions') return pendingSessions.promise;
      if (path === '/logout') {
        logoutAttempts++;
        return logoutAttempts === 1 ? pendingLogout1.promise : pendingLogout2.promise;
      }
      if (path === '/guild') {
        guildCalls++;
        return jsonReply(404, { version: 1, error: 'None' });
      }
      throw new Error(`Unexpected path: ${path}`);
    },
  });
  await flush();

  const failedLogout = h.el('logout-button').dispatch('click');
  assert.equal(logoutAttempts, 1);
  assert.equal(h.el('logout-button').disabled, true);
  assert.equal(h.el('logout-status').textContent, 'Signing out…');

  // Order 2: logout fails first while /profile is still in flight.
  pendingLogout1.resolve(jsonReply(503, { version: 1, error: 'Logout unavailable' }));
  await failedLogout;
  await flush();
  assert.equal(h.el('logout-status').textContent, 'Logout unavailable');
  assert.equal(h.el('logout-status').dataset.error, 'true');
  assert.equal(h.el('logout-button').disabled, false);
  assert.equal(h.el('profile-status').textContent, 'Loading…');
  assert.equal(h.requests.filter(r => r.path === '/profile').length, 1);

  // Late /profile settles after failed logout without erasing the logout error or refetching.
  pendingProfile.resolve(jsonReply(200, sampleProfile));
  pendingSessions.resolve(jsonReply(200, sampleSessions));
  await flush();
  assert.equal(h.el('profile-username').textContent, 'Player1');
  assert.equal(h.el('profile-balance').textContent, 'Cash: 500');
  assert.equal(h.el('profile-status').textContent, '');
  assert.equal(h.el('profile-status').dataset.error, 'false');
  assert.equal(h.el('logout-status').textContent, 'Logout unavailable');
  assert.equal(h.el('logout-status').dataset.error, 'true');
  assert.equal(h.requests.filter(r => r.path === '/profile').length, 1);
  assert.equal(h.requests.filter(r => r.path === '/sessions').length, 1);
  assert.equal(guildCalls, 1);

  // Retry succeeds genuinely after the late profile settled.
  const retryLogout = h.el('logout-button').dispatch('click');
  assert.equal(logoutAttempts, 2);
  pendingLogout2.resolve(jsonReply(200, { version: 1, status: 'signed-out' }));
  await retryLogout;
  assert.equal(h.reloads, 1);
  assert.equal(h.el('profile-panel').hidden, true);
  assert.equal(h.el('profile-username').textContent, '');
  assert.equal(h.el('logout-status').textContent, '');
});

test('L16 revision WEB-59 rejects stale buffered profile on 401, keeps profile and logout errors separate, and localizes retry and logout controls in EN and PT', async () => {
  // 1. Stale buffered profile is discarded when logout fails with 401 (session expired).
  const pendingProfile401 = deferred();
  const pendingLogout401 = deferred();
  let guildCalls401 = 0;
  const h401 = createPortalHarness({
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return pendingProfile401.promise;
      if (path === '/sessions') return deferred().promise;
      if (path === '/logout') return pendingLogout401.promise;
      if (path === '/guild') { guildCalls401++; return jsonReply(404, { version: 1, error: 'None' }); }
      throw new Error(`Unexpected path: ${path}`);
    },
  });
  await flush();
  const click401 = h401.el('logout-button').dispatch('click');
  pendingProfile401.resolve(jsonReply(200, sampleProfile));
  await flush();
  pendingLogout401.resolve(jsonReply(401, { version: 1, error: 'Session expired' }));
  await click401;
  await flush();
  assert.equal(h401.el('profile-panel').hidden, true);
  assert.equal(h401.el('profile-username').textContent, '');
  assert.equal(h401.el('logout-status').textContent, '');
  assert.equal(h401.el('login-status').dataset.error, 'true');
  assert.equal(guildCalls401, 0);
  assert.equal(h401.reloads, 0);

  // 2. Profile error arriving during failed logout stays separate from logout error.
  const pendingProfileErr = deferred();
  const pendingLogoutErr = deferred();
  const hErr = createPortalHarness({
    onFetch: path => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return pendingProfileErr.promise;
      if (path === '/sessions') return jsonReply(200, sampleSessions);
      if (path === '/logout') return pendingLogoutErr.promise;
      return jsonReply(404, { version: 1, error: 'None' });
    },
  });
  await flush();
  const clickErr = hErr.el('logout-button').dispatch('click');
  pendingProfileErr.resolve(jsonReply(503, { version: 1, error: 'Profile unavailable' }));
  await flush();
  pendingLogoutErr.resolve(jsonReply(503, { version: 1, error: 'Logout unavailable' }));
  await clickErr;
  await flush();
  assert.equal(hErr.el('logout-status').textContent, 'Logout unavailable');
  assert.equal(hErr.el('logout-status').dataset.error, 'true');
  assert.equal(hErr.el('profile-status').textContent, 'Profile unavailable');
  assert.equal(hErr.el('profile-status').dataset.error, 'true');
  assert.equal(hErr.el('logout-button').disabled, false);

  // 3. Retry and logout controls localize in EN and PT with English fallback.
  for (const [lang, expectedLogout, expectedRetry, expectedSigningOut] of [
    ['en', 'Logout', 'Retry', 'Signing out…'],
    ['pt-BR', 'Sair', 'Tentar novamente', 'Saindo…'],
    ['fr-FR', 'Logout', 'Retry', 'Signing out…'],
  ]) {
    const pendingLogoutLoc = deferred();
    const hLoc = createPortalHarness({
      lang,
      onFetch: path => {
        if (path === '/session') return jsonReply(200, authSession);
        if (path === '/profile') return jsonReply(200, sampleProfile);
        if (path === '/sessions') return jsonReply(200, sampleSessions);
        if (path === '/guild') return jsonReply(503, { version: 1, error: 'Guild unavailable' });
        if (path === '/logout') return pendingLogoutLoc.promise;
        return jsonReply(404, { version: 1, error: 'None' });
      },
    });
    assert.equal(hLoc.el('logout-button').textContent, expectedLogout);
    assert.equal(hLoc.el('guild-retry').textContent, expectedRetry);
    await flush();
    assert.equal(hLoc.el('logout-button').textContent, expectedLogout);
    assert.equal(hLoc.el('guild-retry').textContent, expectedRetry);
    assert.equal(hLoc.el('guild-retry').hidden, false);
    const clickLoc = hLoc.el('logout-button').dispatch('click');
    assert.equal(hLoc.el('logout-status').textContent, expectedSigningOut);
    pendingLogoutLoc.resolve(jsonReply(200, { version: 1, status: 'signed-out' }));
    await clickLoc;
  }
});

test('WEB-60 roster, title and lazy inventory reject same-name replacements across four slots', async () => {
  const refs = [1, 2, 3, 4].map(i => String(i).repeat(32));
  let detailStatus = 200;
  let detailOverride;
  let late;
  const row = slot => ({ slot, characterRef: refs[slot], name: 'Hero' + slot, class: 1, level: 9, evolution: 'mortal' });
  const saved = (slot, ref) => ({ version: 1, source: 'persisted snapshot',
    storage: { characterSlot: slot, characterRef: ref, capacity: 63, asOf: '2026-12-16T01:02:03Z',
      items: [{ slot: 0, itemId: 100 + slot, quantity: 1, effects: [0,0,0,0,0,0], name: 'Saved' + slot }] } });
  const h = createPortalHarness({ onFetch: path => {
    if (path === '/session') return jsonReply(200, authSession);
    if (path === '/sessions') return jsonReply(200, sampleSessions);
    if (path === '/profile') return jsonReply(200, { version: 1, profile: { ...sampleProfile.profile, characters: refs.map((_, i) => row(i)) } });
    if (path.startsWith('/characters/')) {
      const slot = Number(path.split('/')[2]);
      if (path.endsWith('/inventory')) return late ? late.promise : jsonReply(200, saved(slot, refs[slot]));
      return jsonReply(detailStatus, { version: 1, character: { ...row(slot), characterRef: detailOverride ?? refs[slot],
        exp: 0, gold: 10, cp: 0, equipment: [], asOf: tsNow } });
    }
    return jsonReply(404, { version: 1 });
  } });
  await flush();
  const count = path => h.requests.filter(r => r.path === path).length;
  const select = async slot => {
    await h.el('profile-characters').querySelectorAll('button')[slot].dispatch('click');
    await flush();
  };
  const open = async () => {
    h.el('inventory-view').open = true;
    await h.el('inventory-view').dispatch('toggle');
    await flush();
  };
  for (let i = 0; i < 4; i++) {
    const path = '/characters/' + i + '/inventory';
    const previous = count(path);
    await select(i);
    assert.equal(h.el('character-title').textContent, 'Hero' + i);
    assert.equal(count(path), previous);
    await open();
    assert.equal(h.el('inventory-items').children[0].children[1].textContent, 'Saved' + i);
    const reads = count('/profile');
    refs[i] = 'b'.repeat(31) + i;
    await h.el('inventory-refresh').dispatch('click');
    await flush();
    assert.equal(count('/profile'), reads + 1);
    assert.equal(h.el('character-panel').hidden, true);
    assert.equal(h.el('inventory-items').children.length, 0);
    detailOverride = 'c'.repeat(32);
    await select(i);
    assert.equal(count('/profile'), reads + 2);
    assert.equal(h.el('character-title').textContent, '');
    await open();
    assert.equal(count(path), previous + 2);
    detailOverride = undefined;
  }
  await select(0);
  late = deferred();
  await open();
  await select(1);
  late.resolve(jsonReply(200, saved(0, refs[0])));
  await flush();
  late = undefined;
  assert.equal(h.el('character-title').textContent, 'Hero1');
  assert.equal(h.el('inventory-items').children.length, 0);
  await open();
  detailStatus = 503;
  await h.el('character-refresh').dispatch('click');
  await flush();
  assert.equal(h.el('inventory-items').children.length, 0);
  const requests = count('/characters/1/inventory');
  await open();
  assert.equal(count('/characters/1/inventory'), requests);
  const reads = count('/profile');
  detailStatus = 404;
  await select(2);
  assert.equal(count('/profile'), reads + 1);
  assert.equal(count('/sessions'), 1);
  assert.equal(count('/cargo'), 0);
});


test('guild mark discards a confirmation after selecting a different guild', async () => {
  const choices = [{ name: 'Alpha', character: 'Knight', target: 'first' }, { name: 'Beta', character: 'Priest', target: 'second' }];
  const writes = [];
  const h = createPortalHarness({ onFetch: path => {
    if (path === '/session') return jsonReply(200, authSession);
    if (path === '/profile') return jsonReply(200, sampleProfile);
    if (path === '/sessions') return jsonReply(200, sampleSessions);
    if (path === '/guild') return jsonReply(200, makeGuild({ choices }));
    if (path === '/guild?target=second') return jsonReply(200, makeGuild({
      target: 'second', choices, character: 'Priest', guild: { ...makeGuild().guild, id: 2, name: 'Beta' },
    }));
    if (path.startsWith('/guild/mark')) writes.push(path);
    return jsonReply(404, {});
  } });
  await flush();
  const picker = h.el('guild-details').children[1];
  let confirmations = 0;
  h.ctx.window.confirm = () => {
    confirmations++;
    picker.value = 'second';
    void picker.dispatch('change');
    return true;
  };
  await h.el('guild-mark-remove').dispatch('click');
  await flush();
  assert.equal(confirmations, 1);
  assert.deepEqual(writes, []);
  assert.match(h.el('guild-title').textContent, /Beta/);
});

test('L41 guild selection binds confirmation, command and receipt in both locales', async () => {
  for (const lang of ['en', 'pt']) {
    const choices = [{ name: 'Alpha', character: 'Knight', target: 'first' }, { name: 'Beta', character: 'Priest', target: 'second' }];
    const writes = [];
    const h = createPortalHarness({ lang, onFetch: (path, init) => {
      if (path === '/session') return jsonReply(200, authSession);
      if (path === '/profile') return jsonReply(200, sampleProfile);
      if (path === '/sessions') return jsonReply(200, sampleSessions);
      if (path === '/guild') return jsonReply(200, makeGuild({ choices }));
      if (path === '/guild?target=second') return jsonReply(200, makeGuild({
        target: 'second', choices, character: 'Priest', guild: { ...makeGuild().guild, id: 2, name: 'Beta' },
      }));
      if (path.startsWith('/guild/mark')) {
        writes.push(JSON.parse(init.body));
        return jsonReply(200, path.endsWith('/delete') ? { version: 1, guildId: 1, target: 'first', mark: null }
          : { version: 1, guildId: 2, target: 'second', mark: makeGuild().mark });
      }
      return jsonReply(404, {});
    } });
    await flush();
    const picker = h.el('guild-details').children[1];
    assert.equal(picker.children.length, 2);
    picker.value = 'second';
    await picker.dispatch('change');
    await flush();
    assert.match(h.el('guild-title').textContent, /Beta/);
    const prompts = [];
    h.ctx.window.confirm = text => { prompts.push(text); return prompts.length > 1; };
    h.el('guild-mark-file').files = [{ size: 1, arrayBuffer: async () => new Uint8Array([42]).buffer }];
    await h.el('guild-mark-form').dispatch('submit');
    await flush();
    assert.equal(writes.length, 0);
    await h.el('guild-mark-form').dispatch('submit');
    await flush();
    assert.deepEqual(writes[0], { target: 'second', image: 'Kg==' });
    assert.match(h.el('guild-mark').src, /target=second/);
    await h.el('guild-mark-remove').dispatch('click');
    await flush();
    assert.deepEqual(writes[1], { target: 'second' });
    assert.ok(prompts.every(text => text.includes('Beta')));
    assert.match(prompts[0], lang === 'pt' ? /Salvar/ : /Save/);
    assert.match(prompts[2], lang === 'pt' ? /Remover/ : /Remove/);
    assert.equal(h.el('guild-panel').dataset.state, 'unavailable');
    assert.equal(h.el('guild-retry').hidden, false);
  }
});
