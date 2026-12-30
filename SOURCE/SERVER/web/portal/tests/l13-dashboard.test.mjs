import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import vm from 'node:vm';
import test from 'node:test';
import ts from 'typescript';

const testsDir = path.dirname(fileURLToPath(import.meta.url));
const portalRoot = path.resolve(testsDir, '..');
const scriptsDir = path.join(portalRoot, 'src', 'scripts');

const transpileCache = new Map();
function transpileFile(filePath) {
  if (!transpileCache.has(filePath)) {
    const raw = readFileSync(filePath, 'utf8');
    const code = ts.transpileModule(raw, {
      compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
      fileName: filePath,
    }).outputText;
    transpileCache.set(filePath, code);
  }
  return transpileCache.get(filePath);
}

const flush = async (turns = 4) => {
  for (let i = 0; i < turns; i++) await new Promise(resolve => setImmediate(resolve));
};

function deferred() {
  let resolve, reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

function jsonResponse(body, status = 200) {
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: { get: name => (name.toLowerCase() === 'content-type' ? 'application/json' : null) },
    json: async () => body,
  };
}

function makeClassList(owner) {
  const set = new Set();
  return {
    add(...names) { for (const n of names) if (n) set.add(n); owner._syncClass(); },
    remove(...names) { for (const n of names) set.delete(n); owner._syncClass(); },
    toggle(name, force) {
      const next = force === undefined ? !set.has(name) : Boolean(force);
      if (next) set.add(name); else set.delete(name);
      owner._syncClass();
      return next;
    },
    contains(name) { return set.has(name); },
    toString() { return [...set].join(' '); },
    _replace(value) { set.clear(); for (const n of String(value || '').split(/\s+/).filter(Boolean)) set.add(n); },
  };
}

function createElement(tag, id = '', tracker = null) {
  const tagName = tag.toUpperCase();
  const attrs = new Map();
  const handlers = new Map();
  const element = {
    tagName,
    id,
    value: '',
    defaultValue: '',
    checked: false,
    defaultChecked: false,
    type: tagName === 'INPUT' ? 'text' : '',
    textContent: '',
    disabled: false,
    hidden: false,
    colSpan: 1,
    innerHTML: '',
    placeholder: '',
    children: [],
    parentElement: null,
    form: null,
    dataset: {},
    validationMessage: '',
    reportedValidityCount: 0,
    resetCount: 0,
    addEventListener(type, fn) {
      if (!handlers.has(type)) handlers.set(type, []);
      handlers.get(type).push(fn);
    },
    dispatch(type, event = {}) {
      const payload = { preventDefault() { this.defaultPrevented = true; }, defaultPrevented: false, currentTarget: this, target: this, ...event };
      for (const fn of handlers.get(type) ?? []) fn(payload);
      return payload;
    },
    setAttribute(name, value) {
      const str = String(value);
      attrs.set(name, str);
      if (name === 'class') this.classList._replace(str);
      if (name === 'type') this.type = str;
    },
    getAttribute(name) { return attrs.has(name) ? attrs.get(name) : null; },
    removeAttribute(name) { attrs.delete(name); },
    hasAttribute(name) { return attrs.has(name); },
    setCustomValidity(message) { this.validationMessage = String(message ?? ''); },
    checkValidity() { return !this.validationMessage; },
    reportValidity() { this.reportedValidityCount++; return !this.validationMessage; },
    append(...nodes) {
      for (const child of nodes) {
        if (child && typeof child === 'object') {
          child.parentElement = this;
          if (!child.form && (this.tagName === 'FORM' || this.form)) {
            child.form = this.tagName === 'FORM' ? this : this.form;
          }
          this.children.push(child);
          if (this.tagName === 'SELECT' && child.selected) this.value = child.value;
        }
      }
      if (this.tagName === 'SELECT' && !this.children.some(opt => opt.value === this.value)) {
        this.value = (this.children.find(opt => opt.defaultSelected) ?? this.children[0])?.value ?? '';
      }
    },
    appendChild(child) { this.append(child); return child; },
    replaceChildren(...nodes) {
      for (const child of this.children) if (child && typeof child === 'object') child.parentElement = null;
      this.children = [];
      this.append(...nodes);
    },
    add(child) { this.append(child); },
    remove() {
      if (!this.parentElement) return;
      this.parentElement.children = this.parentElement.children.filter(c => c !== this);
      this.parentElement = null;
    },
    focus() { tracker?.focusCalls.push(this.id); },
    scrollIntoView(opts) { tracker?.scrollCalls.push({ id: this.id, href: this.getAttribute('href'), opts }); },
    getContext() { return null; },
    getBoundingClientRect() { return { left: 0, top: 0, width: 1024, height: 1024 }; },
    querySelectorAll(selector) { return queryTree(this, selector); },
    _syncClass() { attrs.set('class', this.classList.toString()); },
  };
  element.classList = makeClassList(element);
  Object.defineProperty(element, 'className', {
    get() { return element.classList.toString(); },
    set(v) { element.classList._replace(v); attrs.set('class', element.classList.toString()); },
  });
  if (tagName === 'SELECT') {
    Object.defineProperty(element, 'options', { get() { return element.children; } });
    Object.defineProperty(element, 'selectedOptions', {
      get() { return element.children.filter(opt => opt.value === element.value); },
    });
  }
  if (tagName === 'FORM') {
    element.reset = function () {
      this.resetCount++;
      for (const ctrl of queryTree(this, 'input, select, textarea')) {
        if (ctrl.tagName === 'SELECT') {
          const chosen = ctrl.options.find(opt => opt.defaultSelected) ?? ctrl.options[0];
          ctrl.value = chosen ? chosen.value : '';
        } else if (ctrl.type === 'checkbox' || ctrl.type === 'radio') {
          ctrl.checked = Boolean(ctrl.defaultChecked);
        } else {
          ctrl.value = ctrl.defaultValue ?? '';
        }
      }
    };
  }
  return element;
}

function matchesSelector(node, selector) {
  for (const part of selector.split(',').map(s => s.trim())) {
    if (part.startsWith('.')) {
      if (node.classList.contains(part.slice(1))) return true;
    } else if (part === '[data-boss-summon]') {
      if (node.dataset?.bossSummon) return true;
    } else if (node.tagName === part.toUpperCase()) {
      return true;
    }
  }
  return false;
}

function queryTree(root, selector) {
  const results = [];
  const visit = node => {
    for (const child of node.children ?? []) {
      if (matchesSelector(child, selector)) results.push(child);
      visit(child);
    }
  };
  visit(root);
  return results;
}

function createDashboardFixture(fetchImpl, options = {}) {
  const elements = new Map();
  const tracker = { scrollCalls: [], focusCalls: [] };
  const windowHandlers = new Map();
  const rafQueue = [];
  let turnstileOpts = null;
  let turnstileResets = 0;

  const root = createElement('div', '__root', tracker);
  const head = createElement('head', '__head', tracker);

  function reg(tag, id, parent = null) {
    const node = createElement(tag, id, tracker);
    if (id) elements.set(id, node);
    if (parent) parent.append(node);
    return node;
  }
  function addSelect(id, opts, parent, attrs = {}) {
    const select = reg('select', id, parent);
    for (const [val, label, selected = false, disabled = false] of opts) {
      const opt = createElement('option', '', tracker);
      opt.value = val;
      opt.textContent = label;
      opt.defaultSelected = selected;
      opt.disabled = disabled;
      select.append(opt);
    }
    const chosen = select.options.find(o => o.defaultSelected) ?? select.options[0];
    select.value = chosen ? chosen.value : '';
    Object.assign(select, attrs);
    return select;
  }
  function addInput(id, parent, attrs = {}) {
    const input = reg('input', id, parent);
    Object.assign(input, attrs);
    if ('defaultValue' in attrs && !('value' in attrs)) input.value = attrs.defaultValue;
    return input;
  }

  // Navigation
  const nav = reg('nav', 'staff-navigation', root);
  nav.hidden = true;
  const navIds = ['overview', 'players', 'world', 'instances', 'content', 'account-directory', 'account',
    'accounts', 'sanctions', 'notices', 'maintenance', 'logs', 'audit', 'events', 'quiz', 'bosses',
    'pvp-door', 'persistence-recovery', 'ox-event', 'colosseum', 'premium', 'npc-management', 'security'];
  for (const sectionId of navIds) {
    const a = reg('a', '', nav);
    a.className = sectionId === 'overview' ? 'nav-link active' : 'nav-link';
    a.setAttribute('href', `#${sectionId}`);
    if (sectionId === 'overview') a.setAttribute('aria-current', 'location');
  }

  // Login section
  const loginSection = reg('section', 'login', root);
  const loginForm = reg('form', 'login-form', loginSection);
  addInput('username', loginForm);
  addInput('password', loginForm, { type: 'password' });
  addInput('adminPin', loginForm, { type: 'password' });
  const challenge = reg('div', 'staff-challenge', loginForm);
  challenge.dataset = { sitekey: 'test-sitekey', action: 'staff_login' };
  reg('span', 'access-badge', root).textContent = 'Acesso restrito';
  reg('p', 'login-message', loginForm).textContent = 'Preparing access…';
  const loginSubmit = reg('button', 'login-submit', loginForm);
  loginSubmit.disabled = true;

  // Dashboard container
  const dashboard = reg('div', 'dashboard', root);
  dashboard.hidden = true;

  for (const id of navIds) reg('section', id, dashboard);
  reg('button', 'refresh', elements.get('overview'));
  reg('button', 'logout', elements.get('security'));

  // Search and filters
  const searchForm = reg('form', 'search-form', elements.get('players'));
  addInput('search', searchForm);
  const filterForm = reg('form', 'player-filter-form', elements.get('players'));
  for (const id of ['filter-min-level', 'filter-max-level', 'filter-class', 'filter-guild', 'filter-x', 'filter-y', 'filter-radius']) {
    addInput(id, filterForm);
  }
  reg('article', 'player-inspector', elements.get('players')).hidden = true;

  // Directory
  const dirForm = reg('form', 'account-directory-form', elements.get('account-directory'));
  addInput('account-directory-search', dirForm);

  // Account creation
  const createForm = reg('form', 'account-create-form', elements.get('accounts'));
  addInput('new-account-username', createForm);
  addInput('new-account-password', createForm, { type: 'password' });
  addInput('new-account-confirmation', createForm, { type: 'password' });
  addInput('new-account-pin', createForm, { type: 'password' });
  const createSubmit = reg('button', 'account-create-submit', createForm);
  createSubmit.disabled = true;

  // Sanctions (with initially disabled fieldset)
  const sanctionLookup = reg('form', 'sanction-lookup', elements.get('sanctions'));
  addInput('sanction-account', sanctionLookup);
  const sanctionForm = reg('form', 'sanction-form', elements.get('sanctions'));
  const sanctionSettings = reg('fieldset', 'sanction-settings', sanctionForm);
  sanctionSettings.disabled = true;
  addSelect('sanction-kind', [['mute', 'Chat mute'], ['ban', 'Account ban']], sanctionSettings);
  addSelect('sanction-duration', [['15', '15 minutos'], ['60', '1 hora', true], ['0', 'Permanente']], sanctionSettings);
  addInput('sanction-reason', sanctionSettings);

  // Maintenance
  const maintForm = reg('form', 'maintenance-form', elements.get('maintenance'));
  const maintSettings = reg('fieldset', 'maintenance-settings', maintForm);
  maintSettings.disabled = true;
  addSelect('maintenance-kind', [['', 'Select mode', false, true], ['restart', 'Reinício'], ['shutdown', 'Desligamento']], maintSettings);
  addInput('maintenance-minutes', maintSettings, { type: 'number', defaultValue: '10', value: '10' });
  addInput('maintenance-reason', maintForm);

  // Server logs and backups
  const logsForm = reg('form', 'logs-form', elements.get('logs'));
  addSelect('logs-source', [['game', 'Game server'], ['player', 'Player API'], ['backup', 'Backup job']], logsForm);
  addSelect('logs-window', [['15', '15m'], ['60', '1h', true], ['360', '6h']], logsForm);
  addSelect('logs-priority', [['3', 'Errors'], ['4', 'Warnings'], ['6', 'Info', true], ['7', 'Debug']], logsForm);
  addInput('logs-query', logsForm);
  reg('button', 'logs-submit', logsForm);
  const logsOlder = reg('button', 'logs-older', logsForm);
  logsOlder.disabled = true;
  const logsEmpty = reg('p', 'logs-empty', elements.get('logs'));
  logsEmpty.textContent = 'Nenhuma consulta feita.';
  reg('tbody', 'logs-rows', elements.get('logs'));
  reg('button', 'backup-refresh', elements.get('logs'));

  // Audit log
  const auditForm = reg('form', 'audit-form', elements.get('audit'));
  addInput('audit-actor', auditForm);
  addInput('audit-action', auditForm);
  reg('tbody', 'audit-rows', elements.get('audit'));
  reg('button', 'audit-newest', elements.get('audit')).disabled = true;
  reg('button', 'audit-older', elements.get('audit')).disabled = true;

  // Content index
  const contentForm = reg('form', 'content-form', elements.get('content'));
  addInput('content-query', contentForm);
  reg('ul', 'content-hits', elements.get('content'));
  reg('h3', 'content-detail-title', elements.get('content'));
  reg('ul', 'content-detail', elements.get('content'));
  reg('p', 'content-status', elements.get('content'));
  reg('button', 'content-issues', elements.get('content'));

  // Standalone controls outside forms
  addSelect('runtime-window', [['15m', '15m'], ['1h', '1h', true], ['6h', '6h'], ['24h', '24h']], elements.get('overview'));
  addSelect('colosseum-tier', [['N', 'N'], ['M', 'M'], ['A', 'A']], elements.get('colosseum'));
  addInput('colosseum-reason', elements.get('colosseum'));
  addInput('bosses-reason', elements.get('bosses'));
  addInput('pvp-door-reason', elements.get('pvp-door'));
  addInput('persistence-recovery-reason', elements.get('persistence-recovery'));
  addInput('ox-event-reason', elements.get('ox-event'));
  reg('tbody', 'premium-rows', elements.get('premium'));
  const premiumForm = reg('form', 'premium-form', elements.get('premium'));
  addInput('premium-reason', premiumForm);
  const donateLookup = reg('form', 'donate-lookup', elements.get('premium'));
  addInput('donate-account', donateLookup);
  const donateForm = reg('form', 'donate-form', elements.get('premium'));
  const donateFields = reg('fieldset', 'donate-fields', donateForm);
  donateFields.disabled = true;
  addInput('donate-amount', donateFields);
  addInput('donate-reason', donateFields);
  reg('tbody', 'donate-ledger', elements.get('premium'));

  // Remaining panel forms and standalone controls
  addInput('npc-channel', elements.get('npc-management'), { defaultValue: '1', value: '1' });
  addSelect('npc-scope', [['channel', 'Canal selecionado'], ['both', 'Both']], elements.get('npc-management'));
  addSelect('npc-select', [['', 'Load a channel']], elements.get('npc-management'));
  reg('textarea', 'npc-definition', elements.get('npc-management'));
  addInput('npc-review-check', elements.get('npc-management'), { type: 'checkbox', defaultChecked: false, checked: false });
  const npcForm = reg('form', 'npc-definition-form', elements.get('npc-management'));
  addInput('npc-reason', npcForm);

  const eventForm = reg('form', 'event-form', elements.get('events'));
  addInput('event-item-id', eventForm);
  addInput('event-rate', eventForm, { defaultValue: '10', value: '10' });
  addInput('event-max', eventForm, { defaultValue: '10000', value: '10000' });
  addInput('event-minutes', eventForm, { defaultValue: '60', value: '60' });
  addInput('event-reason', eventForm);

  const quizForm = reg('form', 'quiz-form', elements.get('quiz'));
  addInput('quiz-item-id', quizForm);
  addInput('quiz-quantity', quizForm, { defaultValue: '1', value: '1' });
  addInput('quiz-minutes', quizForm, { defaultValue: '60', value: '60' });
  addInput('quiz-reason', quizForm);

  const kickForm = reg('form', 'kick-form', dashboard);
  addInput('kick-reason', kickForm);
  const teleportForm = reg('form', 'teleport-form', dashboard);
  addSelect('teleport-destination', [['armia', 'Armia'], ['azran', 'Azran']], teleportForm);
  addInput('teleport-reason', teleportForm);
  const noticeForm = reg('form', 'notice-form', elements.get('notices'));
  addInput('notice-message', noticeForm);
  addInput('notice-delay', noticeForm, { defaultValue: '0', value: '0' });
  addInput('notice-count', noticeForm, { defaultValue: '1', value: '1' });
  addInput('notice-every', noticeForm, { defaultValue: '10', value: '10' });
  const pmForm = reg('form', 'player-message-form', elements.get('notices'));
  addInput('player-message-text', pmForm);
  const noteForm = reg('form', 'account-note-form', elements.get('account'));
  reg('textarea', 'account-note-body', noteForm);
  addInput('account-note-bugs', noteForm);
  const worldForm = reg('form', 'world-form', elements.get('world'));
  addInput('world-x', worldForm);
  addInput('world-y', worldForm);
  addSelect('world-radius', [['32', '32'], ['64', '64', true], ['128', '128']], worldForm);

  const getEl = id => {
    if (!elements.has(id)) reg('div', id);
    return elements.get(id);
  };

  head.append = (...nodes) => {
    for (const node of nodes) {
      if (node && typeof node.onload === 'function') queueMicrotask(() => node.onload());
    }
  };

  const location = { hash: options.hash ?? '' };
  const windowObj = {
    location,
    confirm: () => true,
    prompt: () => '',
    setTimeout,
    clearTimeout,
    requestAnimationFrame(fn) { rafQueue.push(fn); return rafQueue.length; },
    addEventListener(type, fn) {
      if (!windowHandlers.has(type)) windowHandlers.set(type, []);
      windowHandlers.get(type).push(fn);
    },
    dispatch(type) {
      for (const fn of windowHandlers.get(type) ?? []) fn({ type });
    },
    turnstile: {
      render(_container, opts) { turnstileOpts = opts; return 'widget-1'; },
      reset() { turnstileResets++; },
    },
  };

  const documentObj = {
    documentElement: { lang: options.lang ?? 'pt-BR' },
    head,
    getElementById: getEl,
    createElement: tag => createElement(tag, '', tracker),
    createElementNS: (_ns, tag) => createElement(tag, '', tracker),
    querySelectorAll: selector => queryTree(root, selector),
  };

  const context = vm.createContext({
    console,
    Date,
    Intl,
    Math,
    Number,
    String,
    Array,
    Object,
    Map,
    Set,
    Error,
    RegExp,
    JSON,
    Promise,
    URL,
    URLSearchParams,
    AbortSignal,
    queueMicrotask,
    setTimeout,
    clearTimeout,
    crypto: globalThis.crypto,
    document: documentObj,
    window: windowObj,
    navigator: { language: options.lang ?? 'pt-BR' },
    fetch: fetchImpl,
    HTMLButtonElement: class {},
    Option: function Option(label = '', value = label, defaultSelected = false, selected = false) {
      const opt = createElement('option', '', tracker);
      opt.textContent = opt.text = String(label);
      opt.value = String(value);
      opt.defaultSelected = Boolean(defaultSelected);
      opt.selected = Boolean(selected);
      return opt;
    },
    Image: class {},
  });

  const moduleCache = new Map();
  function loadTs(filePath) {
    const abs = filePath.endsWith('.ts') ? filePath : `${filePath}.ts`;
    if (moduleCache.has(abs)) return moduleCache.get(abs).exports;
    const mod = { exports: {} };
    moduleCache.set(abs, mod);
    const dir = path.dirname(abs);
    const localRequire = specifier => loadTs(path.resolve(dir, specifier));
    const code = transpileFile(abs);
    const fn = vm.runInContext(`(function(exports, require, module) { ${code}\n})`, context, { filename: abs });
    fn(mod.exports, localRequire, mod);
    return mod.exports;
  }

  loadTs(path.join(scriptsDir, 'admin.ts'));

  return {
    el: getEl,
    dashboard,
    loginForm,
    window: windowObj,
    location,
    scrollCalls: tracker.scrollCalls,
    focusCalls: tracker.focusCalls,
    navLinks: () => queryTree(nav, '.nav-link'),
    dashboardForms: () => queryTree(dashboard, 'form'),
    solveChallenge(token = 'turnstile-tok') { turnstileOpts?.callback(token); },
    getTurnstileResets: () => turnstileResets,
    flushFrames() {
      const pending = rafQueue.splice(0);
      for (const fn of pending) fn(0);
    },
    setHash(nextHash, eventType = 'hashchange') {
      location.hash = nextHash;
      windowObj.dispatch(eventType);
    },
  };
}

function makeOverview(name, online = 1) {
  return {
    version: 1,
    asOf: '2026-04-01T12:00:00Z',
    state: 'running',
    uptimeSeconds: 3600,
    online,
    authenticated: online,
    mobs: 10,
    queueDepth: 0,
    tickMicros: 1500,
    lagMicros: 200,
    diagnostics: { version: 1, asOf: '2026-04-01T12:00:00Z', postgresQueueDepth: 0, persistenceFailures: 0, panics: 0 },
    players: name ? [{
      uid: `uid-${name}`, name, account: `${name}acc`, class: 0, level: 100,
      hp: 500, maxHp: 500, mp: 200, maxMp: 200, guildId: 0, guildRank: 0, sessionId: 7, partySize: 0, x: 2100, y: 2100,
    }] : [],
    matched: name ? 1 : 0,
    offset: 0,
    hasMore: true,
  };
}

function makeDirectory(username, nextCursor = 'next-1') {
  return {
    version: 1,
    asOf: '2026-04-01T12:00:00Z',
    presenceAvailable: true,
    accounts: [{ username, createdAt: '2026-04-01T10:00:00Z', updatedAt: '2026-04-01T11:00:00Z', online: true, characters: [] }],
    nextCursor,
  };
}

test('L13 dashboard WEB-16 session and panel request ownership prevents stale overwrites and allows immediate reads after reset', async () => {
  const pending = { overview: [], accounts: [], backups: [], logs: [] };
  let sessionMode = 'staff1';
  const f = createDashboardFixture(async (url, init = {}) => {
    const pathOnly = String(url).replace(/^\/api\/v1/, '');
    if (pathOnly === '/auth/session') {
      return jsonResponse(sessionMode === 'anon'
        ? { authenticated: false, account: '', csrf: 'csrf-anon', expiresAt: '2026-04-01T13:00:00Z' }
        : { authenticated: true, account: sessionMode, csrf: `csrf-${sessionMode}`, expiresAt: '2026-04-01T13:00:00Z',
          capabilities: ['server.status', 'moderation.player.search', 'operations.logs.read'] });
    }
    if (pathOnly === '/auth/logout') { sessionMode = 'anon'; return jsonResponse({ status: 'signed_out' }); }
    if (pathOnly === '/auth/login') {
      sessionMode = 'staff2';
      return jsonResponse({ authenticated: true, account: 'staff2', csrf: 'csrf-staff2', expiresAt: '2026-04-01T14:00:00Z',
        capabilities: ['server.status', 'moderation.player.search', 'operations.logs.read'] });
    }
    if (pathOnly.startsWith('/staff/overview')) { const d = deferred(); pending.overview.push(d); return d.promise; }
    if (pathOnly.startsWith('/staff/accounts?')) { const d = deferred(); pending.accounts.push(d); return d.promise; }
    if (pathOnly === '/staff/backups') { const d = deferred(); pending.backups.push(d); return d.promise; }
    if (pathOnly.startsWith('/staff/logs?')) { const d = deferred(); pending.logs.push(d); return d.promise; }
    return jsonResponse({ version: 1, asOf: '2026-04-01T12:00:00Z', points: [], breaker: { open: false, reason: '' } });
  });
  await flush();

  // Session 1 has in-flight overview, directory, backups, and logs reads.
  assert.equal(pending.overview.length, 1);
  assert.equal(pending.accounts.length, 1);
  assert.equal(pending.backups.length, 1);
  assert.equal(f.el('refresh').disabled, true);
  assert.equal(f.el('backup-refresh').disabled, true);
  f.el('logs-form').dispatch('submit');
  await flush();
  assert.equal(pending.logs.length, 1);
  assert.equal(f.el('logs-submit').disabled, true);

  // Logout resets dashboard and invalidates all Session 1 reads.
  f.el('logout').dispatch('click');
  await flush();
  assert.equal(f.el('dashboard').hidden, true);
  assert.equal(f.el('refresh').disabled, false);
  assert.equal(f.el('logs-submit').disabled, false);
  assert.equal(f.el('backup-refresh').disabled, false);

  // Sign in as Session 2 -> new reads start immediately while Session 1 requests are still unresolved.
  f.solveChallenge('tok-s2');
  f.el('username').value = 'staff2';
  f.el('password').value = 'Secret12';
  f.el('adminPin').value = '123456';
  f.el('login-form').dispatch('submit');
  await flush();
  assert.equal(pending.overview.length, 2);
  assert.equal(pending.accounts.length, 2);
  assert.equal(pending.backups.length, 2);
  assert.equal(f.el('refresh').disabled, true);
  assert.equal(f.el('backup-refresh').disabled, true);

  // Session 1's older completions (success and error) must not populate, set errors, or unlock Session 2 controls.
  pending.overview[0].resolve(jsonResponse(makeOverview('OldHero', 99)));
  pending.accounts[0].resolve(jsonResponse(makeDirectory('oldacc', 'old-cur')));
  pending.backups[0].resolve(jsonResponse({ error: 'logs_unavailable' }, 503));
  pending.logs[0].resolve(jsonResponse({ version: 1, asOf: '2026-04-01T12:00:00Z', source: 'game', entries: [{ cursor: '1', time: '2026-04-01T12:00:00Z', priority: 6, message: 'OLD LOG' }], nextCursor: 'c1', truncated: false }));
  await flush();

  assert.equal(f.el('metric-online').textContent, '—');
  assert.equal(f.el('refresh').disabled, true);
  assert.equal(f.el('account-directory-next').disabled, true);
  assert.equal(f.el('backup-refresh').disabled, true);
  assert.equal(f.el('backup-last').textContent, '—');
  assert.equal(f.el('logs-rows').children.length, 0);
  assert.equal(f.el('logs-empty').textContent, 'Nenhuma consulta feita.');

  // Session 2's current reads commit cleanly and unlock controls.
  pending.overview[1].resolve(jsonResponse(makeOverview('NewHero', 5)));
  pending.accounts[1].resolve(jsonResponse(makeDirectory('newacc', 'new-cur')));
  pending.backups[1].resolve(jsonResponse({ version: 1, asOf: '2026-04-01T12:00:00Z', backup: { at: '2026-04-01T11:00:00Z', archive: 'db-new.dump', bytes: 2097152, sha256: '0123456789abcdef9999' }, restoreTest: null }));
  await flush();
  assert.equal(f.el('metric-online').textContent, '5');
  assert.equal(f.el('refresh').disabled, false);
  assert.equal(f.el('account-directory-next').disabled, false);
  assert.equal(f.el('backup-refresh').disabled, false);
  assert.match(f.el('backup-last').textContent, /db-new\.dump/);
});

test('L13 dashboard WEB-17 content index isolates search and detail requests and commits heading body and status atomically', async () => {
  const pending = { search: [], items: [], mobs: [], issues: [] };
  const f = createDashboardFixture(async url => {
    const pathOnly = String(url).replace(/^\/api\/v1/, '');
    if (pathOnly === '/auth/session') {
      return jsonResponse({ authenticated: true, account: 'staff1', csrf: 'c1', expiresAt: '2026-04-01T13:00:00Z', capabilities: [] });
    }
    if (pathOnly === '/auth/logout') return jsonResponse({ status: 'signed_out' });
    if (pathOnly.startsWith('/staff/content/search')) { const d = deferred(); pending.search.push(d); return d.promise; }
    if (pathOnly.startsWith('/staff/content/items/')) { const d = deferred(); pending.items.push(d); return d.promise; }
    if (pathOnly.startsWith('/staff/content/mobs/')) { const d = deferred(); pending.mobs.push(d); return d.promise; }
    if (pathOnly === '/staff/content/issues') { const d = deferred(); pending.issues.push(d); return d.promise; }
    return jsonResponse({ error: 'unexpected' }, 404);
  });
  await flush();

  // Search 1 (slow) superseded by Search 2 (fast).
  f.el('content-query').value = 'old';
  f.el('content-form').dispatch('submit');
  f.el('content-query').value = 'sword';
  f.el('content-form').dispatch('submit');
  await flush();
  assert.equal(pending.search.length, 2);

  pending.search[1].resolve(jsonResponse({
    version: 1, builtAt: '2026-04-01T12:00:00Z',
    hits: [
      { kind: 'item', key: '401', name: 'Iron Sword' },
      { kind: 'mob', key: 'Orc', name: 'Orc Warrior' },
    ],
  }));
  await flush();
  assert.equal(f.el('content-hits').children.length, 2);

  // Stale Search 1 resolving late must not overwrite Search 2 hits.
  pending.search[0].resolve(jsonResponse({ version: 1, builtAt: '2026-04-01T11:00:00Z', hits: [{ kind: 'item', key: '999', name: 'Stale Item' }] }));
  await flush();
  assert.equal(f.el('content-hits').children.length, 2);
  assert.match(f.el('content-hits').children[0].children[0].textContent, /Iron Sword/);

  // Click Item 401 -> clears obsolete title/body while loading -> click Mob Orc before Item 401 finishes.
  const itemBtn = f.el('content-hits').children[0].children[0];
  const mobBtn = f.el('content-hits').children[1].children[0];
  itemBtn.dispatch('click');
  assert.equal(f.el('content-detail-title').textContent, '');
  assert.equal(f.el('content-detail').children.length, 0);
  assert.equal(f.el('content-status').textContent, 'Carregando…');

  mobBtn.dispatch('click');
  await flush();
  assert.equal(pending.items.length, 1);
  assert.equal(pending.mobs.length, 1);

  // Mob Orc completes -> heading, body, and status commit together.
  pending.mobs[0].resolve(jsonResponse({
    name: 'Orc', kind: 'monster', level: 45, gold: 100, merchant: false,
    spawns: [], drops: [], sells: [],
  }));
  await flush();
  assert.equal(f.el('content-detail-title').textContent, 'Orc Warrior');
  assert.equal(f.el('content-detail').children.length, 1);
  assert.equal(f.el('content-status').textContent, '');

  // Stale Item 401 finishes late -> must not replace Mob Orc heading/body/status.
  pending.items[0].resolve(jsonResponse({ id: 401, name: 'Iron Sword', soldBy: [{ npc: 'Aki', slot: 1 }], droppedBy: [], quests: [] }));
  await flush();
  assert.equal(f.el('content-detail-title').textContent, 'Orc Warrior');
  assert.match(f.el('content-detail').children[0].textContent, /Monstro · nível 45/);
  assert.equal(f.el('content-status').textContent, '');

  // Issues view is treated as a detail selection: clears Mob Orc immediately during loading.
  f.el('content-issues').dispatch('click');
  assert.equal(f.el('content-detail-title').textContent, '');
  assert.equal(f.el('content-detail').children.length, 0);
  assert.equal(f.el('content-status').textContent, 'Carregando…');
  await flush();
  assert.equal(pending.issues.length, 1);

  // Selecting Item 401 again invalidates the in-flight issues read; failure clears obsolete text and reports error.
  itemBtn.dispatch('click');
  await flush();
  pending.issues[0].resolve(jsonResponse({ version: 1, builtAt: '2026-04-01T12:00:00Z', issues: [{ severity: 'error', subject: 'x', detail: 'bad' }] }));
  await flush();
  assert.equal(f.el('content-detail-title').textContent, '');
  assert.equal(f.el('content-detail').children.length, 0);
  assert.equal(f.el('content-status').textContent, 'Carregando…');

  pending.items[1].resolve(jsonResponse({ error: 'content_not_found' }, 404));
  await flush();
  assert.equal(f.el('content-detail-title').textContent, '');
  assert.equal(f.el('content-detail').children.length, 0);
  assert.match(f.el('content-status').textContent, /Não encontrado/);
});

test('L13 dashboard WEB-37 session boundary restores forms controls autofill disabled selectors and identity labels then resets controllers', async () => {
  const requests = [];
  const maintReads = [];
  let sessionState = {
    authenticated: true, account: 'staff1', csrf: 'c1', expiresAt: '2026-04-01T13:00:00Z',
    capabilities: ['server.shutdown', 'economy.premium.catalog'],
  };
  const f = createDashboardFixture(async (url, init = {}) => {
    const pathOnly = String(url).replace(/^\/api\/v1/, '');
    requests.push({ method: init.method ?? 'GET', path: pathOnly });
    if (pathOnly === '/auth/session') return jsonResponse(sessionState);
    if (pathOnly === '/auth/logout') {
      sessionState = { authenticated: false, account: '', csrf: 'c-anon', expiresAt: '2026-04-01T13:00:00Z' };
      return jsonResponse({ status: 'signed_out' });
    }
    if (pathOnly === '/auth/login') {
      sessionState = { authenticated: true, account: 'staff2', csrf: 'c2', expiresAt: '2026-04-01T14:00:00Z', capabilities: ['server.shutdown'] };
      return jsonResponse(sessionState);
    }
    if (pathOnly === '/staff/server/shutdown') {
      const d = deferred();
      maintReads.push(d);
      return d.promise;
    }
    if (pathOnly === '/staff/premium-shop') {
      return jsonResponse({ version: 1, available: true, catalogVersion: 1, items: [], updatedBy: 'staff1', updatedAt: '2026-04-01T11:00:00Z' });
    }
    if (pathOnly === '/staff/accounts/targetacc/sanctions') {
      return jsonResponse({ version: 1, asOf: '2026-04-01T12:00:00Z', account: 'targetacc', sanctions: [], active: [], activeBans: 0, activeMutes: 0 });
    }
    return jsonResponse({ error: 'unexpected' }, 404);
  });
  await flush();

  // Resolve initial Session 1 maintenance schedule read as scheduled restart.
  assert.equal(maintReads.length, 1);
  maintReads[0].resolve(jsonResponse({
    version: 1, revision: '9', asOf: '2026-04-01T12:00:00Z', scheduled: true, mode: 'restart',
    at: '2026-04-01T12:15:00Z', secondsRemaining: 900, actor: 'staff1', reason: 'Patch', loginsBlocked: false, available: true,
  }));
  await flush();
  assert.equal(f.el('maintenance-kind').value, 'restart');
  f.el('maintenance-minutes').value = '25';
  f.el('maintenance-reason').value = 'Old maint reason';

  // Sanctions lookup enables initially disabled #sanction-settings; mutate selectors inside it.
  f.el('sanction-account').value = 'targetacc';
  f.el('sanction-lookup').dispatch('submit');
  await flush();
  assert.equal(f.el('sanction-settings').disabled, false);
  f.el('sanction-kind').value = 'ban';
  f.el('sanction-duration').value = '0';
  f.el('sanction-reason').value = 'Abuse draft';

  // Mutate standalone controls outside forms, on-demand premium row controls, autofill/custom validity, and identity labels.
  f.el('runtime-window').value = '24h';
  f.el('colosseum-tier').value = 'A';
  f.el('colosseum-reason').value = 'Early tier A';
  f.el('bosses-reason').value = 'Boss draft';
  f.el('premium-add').dispatch('click');
  assert.equal(f.el('premium-rows').children.length, 1);
  f.el('new-account-username').value = 'autofilluser';
  f.el('new-account-password').value = 'Secret12';
  f.el('new-account-confirmation').setCustomValidity('As senhas não são iguais.');
  f.el('username').value = 'staff1';
  f.el('password').value = 'StaffPass1';
  f.el('adminPin').value = '654321';

  const metricsBeforeReset = requests.filter(r => r.path.startsWith('/staff/metrics')).length;
  const colosseumPostsBefore = requests.filter(r => r.path.startsWith('/staff/events/colosseum') && r.method === 'POST').length;

  // Trigger exit (logout): each dashboard form resets exactly once.
  for (const form of f.dashboardForms()) form.resetCount = 0;
  f.el('logout').dispatch('click');
  await flush();

  for (const form of f.dashboardForms()) {
    assert.equal(form.resetCount, 1, `form ${form.id} should reset exactly once on logout`);
  }
  assert.equal(f.el('sanction-kind').value, 'mute');
  assert.equal(f.el('sanction-duration').value, '60');
  assert.equal(f.el('sanction-settings').disabled, true);
  assert.equal(f.el('runtime-window').value, '1h');
  assert.equal(f.el('colosseum-tier').value, 'N');
  assert.equal(f.el('colosseum-reason').value, '');
  assert.equal(f.el('bosses-reason').value, '');
  assert.equal(f.el('new-account-username').value, '');
  assert.equal(f.el('new-account-password').value, '');
  assert.equal(f.el('new-account-confirmation').validationMessage, '');
  assert.equal(f.el('username').value, '');
  assert.equal(f.el('password').value, '');
  assert.equal(f.el('adminPin').value, '');
  assert.equal(f.el('session-account').textContent, '—');
  assert.equal(f.el('session-expiry').textContent, '—');
  assert.equal(f.el('access-badge').textContent, 'Acesso restrito');
  assert.equal(f.el('maintenance-kind').value, '');
  assert.equal(f.el('maintenance-minutes').value, '');
  assert.equal(f.el('maintenance-reason').value, '');
  assert.equal(requests.filter(r => r.path.startsWith('/staff/metrics')).length, metricsBeforeReset);
  assert.equal(requests.filter(r => r.path.startsWith('/staff/events/colosseum') && r.method === 'POST').length, colosseumPostsBefore);

  // Subsequent login binds a fresh maintenance schedule read (WEB-70) while requiring a fresh mode/delay when unscheduled.
  f.solveChallenge('tok-2');
  f.el('username').value = 'staff2';
  f.el('password').value = 'Secret12';
  f.el('adminPin').value = '123456';
  f.el('login-form').dispatch('submit');
  await flush();
  assert.equal(maintReads.length, 2);
  maintReads[1].resolve(jsonResponse({
    version: 1, revision: '10', asOf: '2026-04-01T12:30:00Z', scheduled: false, mode: '',
    at: null, secondsRemaining: 0, actor: '', reason: '', loginsBlocked: false, available: true,
  }));
  await flush();
  assert.equal(f.el('maintenance-kind').value, '');
  assert.equal(f.el('maintenance-minutes').value, '');
  assert.equal(f.el('session-account').textContent, 'staff2');
});

test('L13 dashboard WEB-45 audit log binds filter generation and page clears stale rows and disables pagination on failure', async () => {
  const auditCalls = [];
  const f = createDashboardFixture(async url => {
    const pathOnly = String(url).replace(/^\/api\/v1/, '');
    if (pathOnly === '/auth/session') {
      return jsonResponse({ authenticated: true, account: 'staff1', csrf: 'c1', expiresAt: '2026-04-01T13:00:00Z', capabilities: [] });
    }
    if (pathOnly.startsWith('/staff/audit?')) {
      const d = deferred();
      const params = new URL(url, 'https://fixture.test').searchParams;
      auditCalls.push({ params: Object.fromEntries(params.entries()), deferred: d });
      return d.promise;
    }
    return jsonResponse({ status: 'signed_out' });
  });
  await flush();

  const makeAuditPage = (id, actor, action, nextBefore) => ({
    version: 1, asOf: '2026-04-01T12:00:00Z', nextBefore,
    entries: [{ id, at: '2026-04-01T12:00:00Z', actor, action, result: 'ok', requestId: `r${id}`, clientIp: '127.0.0.1', method: 'POST', path: '/test', details: {} }],
  });

  // First read for actor=gm1 is in flight; switch actor to gm2 before it finishes.
  f.el('audit-actor').value = 'gm1';
  f.el('audit-form').dispatch('submit');
  assert.equal(auditCalls.length, 1);
  assert.equal(auditCalls[0].params.actor, 'gm1');
  assert.equal(auditCalls[0].params.before, undefined);

  f.el('audit-actor').value = 'gm2';
  f.el('audit-form').dispatch('submit');
  assert.equal(auditCalls.length, 2);
  assert.equal(auditCalls[1].params.actor, 'gm2');
  assert.equal(auditCalls[1].params.before, undefined);
  assert.equal(f.el('audit-older').disabled, true);
  assert.equal(f.el('audit-newest').disabled, true);

  // Stale gm1 response must be ignored; gm2 response renders with nextBefore=50.
  auditCalls[0].deferred.resolve(jsonResponse(makeAuditPage(1, 'gm1', 'a1', 10)));
  await flush();
  assert.equal(f.el('audit-status').textContent, 'Consultando o PostgreSQL…');

  auditCalls[1].deferred.resolve(jsonResponse(makeAuditPage(2, 'gm2', 'a2', 50)));
  await flush();
  assert.equal(f.el('audit-rows').children.length, 1);
  assert.equal(f.el('audit-rows').children[0].children[1].textContent, 'gm2');
  assert.equal(f.el('audit-older').disabled, false);
  assert.equal(f.el('audit-newest').disabled, true);

  // Navigate to older page (before=50); while in flight, switch BOTH actor and action.
  f.el('audit-older').dispatch('click');
  assert.equal(auditCalls.length, 3);
  assert.equal(auditCalls[2].params.before, '50');

  f.el('audit-actor').value = 'gm3';
  f.el('audit-action').value = 'account.sanction';
  f.el('audit-form').dispatch('submit');
  assert.equal(auditCalls.length, 4);
  assert.equal(auditCalls[3].params.actor, 'gm3');
  assert.equal(auditCalls[3].params.action, 'account.sanction');
  assert.equal(auditCalls[3].params.before, undefined);
  assert.equal(f.el('audit-older').disabled, true);
  assert.equal(f.el('audit-newest').disabled, true);

  // Stale older-page response must not publish; failure on newest search clears loading text and disables pagination.
  auditCalls[2].deferred.resolve(jsonResponse(makeAuditPage(3, 'gm2', 'a2', 20)));
  await flush();
  assert.equal(f.el('audit-status').textContent, 'Consultando o PostgreSQL…');

  auditCalls[3].deferred.resolve(jsonResponse({ error: 'audit_unavailable' }, 503));
  await flush();
  assert.match(f.el('audit-status').textContent, /não foi possível ler o histórico/i);
  assert.notEqual(f.el('audit-status').textContent, 'Consultando o PostgreSQL…');
  assert.equal(f.el('audit-rows').children[0].children[0].textContent, 'Histórico indisponível.');
  assert.equal(f.el('audit-older').disabled, true);
  assert.equal(f.el('audit-newest').disabled, true);
});

test('L13 dashboard WEB-14 WEB-66 WEB-67 WEB-68 WEB-69 account creation ownership validation session loss and directory capability', async () => {
  const accountPosts = [];
  const dirGets = [];
  let activeCaps = ['account.create'];
  let authedSession = true;
  const f = createDashboardFixture(async (url, init = {}) => {
    const pathOnly = String(url).replace(/^\/api\/v1/, '');
    if (pathOnly === '/auth/session') {
      return jsonResponse(authedSession
        ? { authenticated: true, account: 'staff1', csrf: 'csrf-1', expiresAt: '2026-04-01T13:00:00Z', capabilities: activeCaps }
        : { authenticated: false, account: '', csrf: 'csrf-anon', expiresAt: '2026-04-01T13:00:00Z' });
    }
    if (pathOnly === '/auth/login') {
      authedSession = true;
      return jsonResponse({ authenticated: true, account: 'staff2', csrf: 'csrf-2', expiresAt: '2026-04-01T14:00:00Z', capabilities: activeCaps });
    }
    if (pathOnly === '/accounts' && init.method === 'POST') {
      const d = deferred();
      accountPosts.push({ body: JSON.parse(init.body), deferred: d });
      return d.promise;
    }
    if (pathOnly.startsWith('/staff/accounts?')) {
      const d = deferred();
      dirGets.push({ url: pathOnly, deferred: d });
      return d.promise;
    }
    return jsonResponse({ error: 'unexpected' }, 404);
  });
  await flush();

  // WEB-69: restricted session performs zero automatic directory reads.
  assert.equal(dirGets.length, 0);

  // WEB-66: mismatch rejects submit; fixing password side clears validity and permits a single submit.
  f.el('username').value = 'staff1';
  f.el('new-account-username').value = 'hero01';
  f.el('new-account-password').value = 'Pass1111';
  f.el('new-account-confirmation').value = 'Pass2222';
  f.el('new-account-pin').value = '123456';
  f.el('account-create-form').dispatch('submit');
  assert.equal(accountPosts.length, 0);
  assert.equal(f.el('new-account-confirmation').validationMessage, 'As senhas não são iguais.');

  f.el('new-account-password').value = 'Pass2222';
  f.el('new-account-password').dispatch('input');
  assert.equal(f.el('new-account-confirmation').validationMessage, '');
  f.el('account-create-form').dispatch('submit');
  assert.equal(accountPosts.length, 1);

  // WEB-14: submitted secrets are cleared immediately on dispatch.
  assert.equal(f.el('new-account-password').value, '');
  assert.equal(f.el('new-account-confirmation').value, '');
  assert.equal(f.el('new-account-pin').value, '');
  assert.equal(f.el('account-create-submit').disabled, true);

  // WEB-14: typing a newer draft while request 1 is in flight is preserved when request 1 succeeds.
  f.el('new-account-username').value = 'hero02';
  f.el('new-account-username').dispatch('input');
  f.el('new-account-password').value = 'NextPass9';
  f.el('new-account-password').dispatch('input');
  f.el('new-account-confirmation').value = 'NextPass9';
  f.el('new-account-confirmation').dispatch('input');
  f.el('new-account-pin').value = '654321';
  f.el('new-account-pin').dispatch('input');

  accountPosts[0].deferred.resolve(jsonResponse({ version: 1, status: 'created', username: 'hero01' }, 201));
  await flush();
  assert.equal(f.el('new-account-username').value, 'hero02');
  assert.equal(f.el('new-account-password').value, 'NextPass9');
  assert.equal(f.el('new-account-confirmation').value, 'NextPass9');
  assert.equal(f.el('new-account-pin').value, '654321');
  assert.equal(f.el('account-create-submit').disabled, false);
  // WEB-68: staff login input preserved; player name shown only on creation receipt.
  assert.equal(f.el('username').value, 'staff1');
  assert.match(f.el('account-create-message').textContent, /hero01/);
  // WEB-69: restricted session still performs zero automatic directory reads after creation.
  assert.equal(dirGets.length, 0);

  // WEB-66: fixing mismatch from the confirmation side also clears custom validity for a single submit.
  f.el('new-account-confirmation').value = 'Mismatch9';
  f.el('account-create-form').dispatch('submit');
  assert.equal(accountPosts.length, 1);
  assert.equal(f.el('new-account-confirmation').validationMessage, 'As senhas não são iguais.');
  f.el('new-account-confirmation').value = 'NextPass9';
  f.el('new-account-confirmation').dispatch('input');
  assert.equal(f.el('new-account-confirmation').validationMessage, '');

  // WEB-69: manual directory search still reaches server and shows 403 capability_required.
  f.el('account-directory-form').dispatch('submit');
  assert.equal(dirGets.length, 1);
  dirGets[0].deferred.resolve(jsonResponse({ error: 'capability_required' }, 403));
  await flush();
  assert.match(f.el('account-directory-status').textContent, /não tem permissão/);

  // WEB-67: wrong PIN (401 invalid_admin_pin) stays local and preserves valid session.
  f.el('account-create-form').dispatch('submit');
  assert.equal(accountPosts.length, 2);
  accountPosts[1].deferred.resolve(jsonResponse({ error: 'invalid_admin_pin' }, 401));
  await flush();
  assert.equal(f.el('dashboard').hidden, false);
  assert.equal(f.el('account-create-message').textContent, 'PIN administrativo inválido.');
  assert.equal(f.el('account-create-submit').disabled, false);

  // WEB-67: expiry (401), revocation (staff_revoked) and invalid_csrf each route through one session reset.
  for (const [status, code] of [[403, 'invalid_csrf'], [401, 'authentication_required'], [403, 'staff_revoked']]) {
    f.el('new-account-username').value = 'hero02';
    f.el('new-account-password').value = 'NextPass9';
    f.el('new-account-confirmation').value = 'NextPass9';
    f.el('new-account-pin').value = '654321';
    f.el('account-create-form').dispatch('submit');
    const current = accountPosts.at(-1);
    authedSession = false;
    current.deferred.resolve(jsonResponse({ error: code }, status));
    await flush();
    assert.equal(f.el('dashboard').hidden, true);
    assert.equal(f.el('login').hidden, false);
    assert.equal(f.el('username').value, '');
    assert.ok(f.el('login-message').textContent.length > 0);

    activeCaps = ['account.create', 'moderation.player.search'];
    f.solveChallenge(`tok-${code}`);
    assert.equal(f.el('login-submit').disabled, false);
    f.el('username').value = 'staff2';
    f.el('password').value = 'StaffPass2';
    f.el('adminPin').value = '123456';
    f.el('login-form').dispatch('submit');
    await flush();
    assert.equal(f.el('dashboard').hidden, false);
    dirGets.at(-1).deferred.resolve(jsonResponse(makeDirectory('existing', '')));
    await flush();
  }

  // WEB-69: eligible idle view triggers exactly one current directory refresh after creation.
  const dirCountBefore = dirGets.length;
  f.el('new-account-username').value = 'hero03';
  f.el('new-account-password').value = 'HeroPass3';
  f.el('new-account-confirmation').value = 'HeroPass3';
  f.el('new-account-pin').value = '123456';
  f.el('account-create-form').dispatch('submit');
  accountPosts.at(-1).deferred.resolve(jsonResponse({ version: 1, status: 'created', username: 'hero03' }, 201));
  await flush();
  assert.equal(dirGets.length, dirCountBefore + 1);
  assert.match(f.el('account-create-message').textContent, /hero03/);
  dirGets.at(-1).deferred.resolve(jsonResponse(makeDirectory('hero03', '')));
  await flush();

  // WEB-67 & WEB-68: delayed 201 write and stale revocation after session replacement are both rejected.
  f.el('new-account-username').value = 'hero04';
  f.el('new-account-password').value = 'HeroPass4';
  f.el('new-account-confirmation').value = 'HeroPass4';
  f.el('new-account-pin').value = '123456';
  f.el('account-create-form').dispatch('submit');
  const delayedWrite = accountPosts.at(-1);

  f.solveChallenge('tok-replace-1');
  f.el('username').value = 'staff2';
  f.el('password').value = 'StaffPass2';
  f.el('adminPin').value = '123456';
  f.el('login-form').dispatch('submit');
  await flush();
  const dirCountAfterReplace = dirGets.length;

  delayedWrite.deferred.resolve(jsonResponse({ version: 1, status: 'created', username: 'hero04' }, 201));
  await flush();
  assert.doesNotMatch(f.el('account-create-message').textContent, /hero04/);
  assert.equal(dirGets.length, dirCountAfterReplace);

  f.el('new-account-username').value = 'hero05';
  f.el('new-account-password').value = 'HeroPass5';
  f.el('new-account-confirmation').value = 'HeroPass5';
  f.el('new-account-pin').value = '123456';
  f.el('account-create-form').dispatch('submit');
  const delayedRevoke = accountPosts.at(-1);

  f.solveChallenge('tok-replace-2');
  f.el('username').value = 'staff2';
  f.el('password').value = 'StaffPass2';
  f.el('adminPin').value = '123456';
  f.el('login-form').dispatch('submit');
  await flush();
  assert.equal(f.el('dashboard').hidden, false);

  delayedRevoke.deferred.resolve(jsonResponse({ error: 'staff_revoked' }, 403));
  await flush();
  assert.equal(f.el('dashboard').hidden, false);
  assert.equal(f.el('session-account').textContent, 'staff2');
});

test('L13 dashboard WEB-20 WEB-21 server logs cumulative counts outside empty state and atomic backup receipt', async () => {
  const serverLogsMarkup = readFileSync(path.join(portalRoot, 'src', 'components', 'ServerLogs.astro'), 'utf8');
  assert.match(serverLogsMarkup, /id="logs-empty"/);
  assert.match(serverLogsMarkup, /<tbody id="logs-rows"><\/tbody>/);

  const logPages = [];
  const backupResponses = [];
  const f = createDashboardFixture(async url => {
    const pathOnly = String(url).replace(/^\/api\/v1/, '');
    if (pathOnly === '/auth/session') {
      return jsonResponse({ authenticated: true, account: 'staff1', csrf: 'c1', expiresAt: '2026-04-01T13:00:00Z', capabilities: [] });
    }
    if (pathOnly.startsWith('/staff/logs?')) return jsonResponse(logPages.shift());
    if (pathOnly === '/staff/backups') {
      const next = backupResponses.shift();
      return jsonResponse(next.body, next.status ?? 200);
    }
    return jsonResponse({ error: 'unexpected' }, 404);
  });
  await flush();

  // WEB-20: partial scan with zero matches yet keeps empty message hidden and Older enabled.
  logPages.push(
    { version: 1, asOf: '2026-04-01T12:00:00Z', source: 'game', entries: [], nextCursor: 'c1', truncated: true },
    { version: 1, asOf: '2026-04-01T12:00:00Z', source: 'game', entries: [
      { cursor: 'c2a', time: '2026-04-01T11:59:00Z', priority: 6, message: 'first' },
      { cursor: 'c2b', time: '2026-04-01T11:58:00Z', priority: 4, message: 'second' },
    ], nextCursor: 'c2', truncated: false },
    { version: 1, asOf: '2026-04-01T12:00:00Z', source: 'game', entries: [], nextCursor: 'c3', truncated: true },
    { version: 1, asOf: '2026-04-01T12:00:00Z', source: 'game', entries: [
      { cursor: 'c4a', time: '2026-04-01T11:57:00Z', priority: 3, message: 'third' },
    ], nextCursor: '', truncated: false },
  );

  f.el('logs-form').dispatch('submit');
  await flush();
  assert.equal(f.el('logs-rows').children.length, 0);
  assert.equal(f.el('logs-empty').hidden, true);
  assert.equal(f.el('logs-older').disabled, false);
  assert.match(f.el('logs-status').textContent, /^0 linha\(s\) na tela.*sem achar nada/i);

  f.el('logs-older').dispatch('click');
  await flush();
  assert.equal(f.el('logs-rows').children.length, 2);
  assert.equal(f.el('logs-empty').hidden, true);
  assert.match(f.el('logs-status').textContent, /^2 linha\(s\) na tela/);

  f.el('logs-older').dispatch('click');
  await flush();
  assert.equal(f.el('logs-rows').children.length, 2);
  assert.equal(f.el('logs-empty').hidden, true);
  assert.match(f.el('logs-status').textContent, /^2 linha\(s\) na tela.*parou no limite/i);

  f.el('logs-older').dispatch('click');
  await flush();
  assert.equal(f.el('logs-rows').children.length, 3);
  assert.deepEqual(f.el('logs-rows').children.map(r => r.children[2].textContent), ['first', 'second', 'third']);
  assert.equal(f.el('logs-empty').hidden, true);
  assert.equal(f.el('logs-older').disabled, true);
  assert.match(f.el('logs-status').textContent, /^3 linha\(s\) na tela.*início do período alcançado/);

  // Completed empty window shows empty message outside #logs-rows with 0 lines counted.
  logPages.push(
    { version: 1, asOf: '2026-04-01T12:00:00Z', source: 'game', entries: [], nextCursor: 'e1', truncated: true },
    { version: 1, asOf: '2026-04-01T12:00:00Z', source: 'game', entries: [], nextCursor: '', truncated: false },
  );
  f.el('logs-form').dispatch('submit');
  await flush();
  assert.equal(f.el('logs-empty').hidden, true);
  f.el('logs-older').dispatch('click');
  await flush();
  assert.equal(f.el('logs-rows').children.length, 0);
  assert.equal(f.el('logs-empty').hidden, false);
  assert.equal(f.el('logs-empty').textContent, 'Nenhum registro neste período.');
  assert.match(f.el('logs-status').textContent, /^0 linha\(s\) na tela.*início do período alcançado/);

  // WEB-21: backup receipt updates all fields atomically and marks entire receipt unavailable on failure.
  backupResponses.push(
    { body: {
      version: 1, asOf: '2026-04-01T12:00:00Z',
      backup: { at: '2026-04-01T11:00:00Z', archive: 'wyd-2026.dump', bytes: 5242880, sha256: 'abcdef0123456789ffff' },
      restoreTest: { at: '2026-04-01T11:30:00Z', archive: 'wyd-2026.dump', restoredAccounts: 42 },
    } },
    { status: 503, body: { error: 'logs_unavailable' } },
  );
  f.el('backup-refresh').dispatch('click');
  await flush();
  assert.match(f.el('backup-last').textContent, /wyd-2026\.dump/);
  assert.match(f.el('backup-size').textContent, /5\.0 MiB · abcdef0123456789/);
  assert.match(f.el('backup-restore').textContent, /42 contas restauradas/);

  f.el('backup-refresh').dispatch('click');
  await flush();
  assert.match(f.el('backup-last').textContent, /wyd-log-reader/);
  assert.equal(f.el('backup-size').textContent, 'Indisponível');
  assert.equal(f.el('backup-restore').textContent, 'Indisponível');
});

test('L13 dashboard WEB-35 URL fragment navigation selects aria-current restores targets after layout and preserves ordinary clicks', async () => {
  const adminMarkup = readFileSync(path.join(portalRoot, 'src', 'pages', 'admin', 'index.astro'), 'utf8');
  assert.match(adminMarkup, /<a class="nav-link active" aria-current="location" href="#overview">/);

  let signedOut = false;
  const sessionDeferred = deferred();
  const f = createDashboardFixture(async url => {
    const pathOnly = String(url).replace(/^\/api\/v1/, '');
    if (pathOnly === '/auth/session') {
      return signedOut
        ? jsonResponse({ authenticated: false, account: '', csrf: 'c-anon', expiresAt: '2026-04-01T13:00:00Z' })
        : sessionDeferred.promise;
    }
    if (pathOnly === '/auth/logout') { signedOut = true; return jsonResponse({ status: 'signed_out' }); }
    return jsonResponse({ status: 'signed_out' });
  }, { hash: '#maintenance' });
  await flush();

  // Delayed direct entry: dashboard is hidden until auth resolves, no scroll before layout.
  assert.equal(f.el('dashboard').hidden, true);
  assert.equal(f.scrollCalls.length, 0);

  sessionDeferred.resolve(jsonResponse({ authenticated: true, account: 'staff1', csrf: 'c1', expiresAt: '2026-04-01T13:00:00Z', capabilities: [] }));
  await flush();

  const linkFor = href => f.navLinks().find(link => link.getAttribute('href') === href);
  assert.equal(linkFor('#maintenance').classList.contains('active'), true);
  assert.equal(linkFor('#maintenance').getAttribute('aria-current'), 'location');
  assert.equal(linkFor('#overview').classList.contains('active'), false);
  assert.equal(linkFor('#overview').getAttribute('aria-current'), null);
  assert.equal(f.scrollCalls.length, 0);

  // Target restores after layout (rAF) across desktop and mobile nav.
  f.flushFrames();
  assert.deepEqual(f.scrollCalls.map(c => c.id || c.href), ['#maintenance', 'maintenance']);

  // Ordinary click is not prevented by script.
  const clickEvent = linkFor('#logs').dispatch('click');
  assert.equal(clickEvent.defaultPrevented, false);

  // Forward navigation (hashchange -> #logs) and Back navigation (popstate -> #maintenance -> '').
  f.scrollCalls.length = 0;
  f.setHash('#logs', 'hashchange');
  assert.equal(linkFor('#logs').classList.contains('active'), true);
  assert.equal(linkFor('#logs').getAttribute('aria-current'), 'location');
  assert.equal(linkFor('#maintenance').getAttribute('aria-current'), null);
  f.flushFrames();
  assert.deepEqual(f.scrollCalls.map(c => c.id || c.href), ['#logs', 'logs']);

  f.scrollCalls.length = 0;
  f.setHash('#maintenance', 'popstate');
  assert.equal(linkFor('#maintenance').getAttribute('aria-current'), 'location');
  f.flushFrames();
  assert.deepEqual(f.scrollCalls.map(c => c.id || c.href), ['#maintenance', 'maintenance']);

  f.scrollCalls.length = 0;
  f.setHash('', 'popstate');
  assert.equal(linkFor('#overview').classList.contains('active'), true);
  assert.equal(linkFor('#overview').getAttribute('aria-current'), 'location');
  f.flushFrames();
  assert.deepEqual(f.scrollCalls.map(c => c.id || c.href), ['#overview', 'overview']);

  // Logout before layout frame cancels stale pending target restoration.
  f.scrollCalls.length = 0;
  f.setHash('#audit', 'hashchange');
  f.el('logout').dispatch('click');
  await flush();
  f.flushFrames();
  assert.equal(f.scrollCalls.length, 0);
});

const mkSess = (account, capabilities, authenticated = true) => ({ authenticated, account, csrf: `c-${account || 'anon'}`, expiresAt: '2026-04-01T14:00:00Z', ...(capabilities ? { capabilities } : {}) });
const submitLogin = (f, user, tok) => { f.solveChallenge(tok); f.el('username').value = user; f.el('password').value = 'Secret12'; f.el('adminPin').value = '123456'; f.el('login-form').dispatch('submit'); };
const submitCreate = (f, user) => { f.el('new-account-username').value = user; f.el('new-account-password').value = 'HeroPass1'; f.el('new-account-confirmation').value = 'HeroPass1'; f.el('new-account-pin').value = '123456'; f.el('account-create-form').dispatch('submit'); };

test('L13 followup overlapping operator replacement ignores stale overview and directory errors after new login', async () => {
  const pending = { overview: [], accounts: [] }, caps = ['server.status', 'moderation.player.search'];
  const f = createDashboardFixture(async url => {
    const p = String(url).replace(/^\/api\/v1/, '');
    if (p === '/auth/session') return jsonResponse(mkSess('staff1', caps));
    if (p === '/auth/login') return jsonResponse(mkSess('staff2', caps));
    if (p.startsWith('/staff/overview')) { const d = deferred(); pending.overview.push(d); return d.promise; }
    if (p.startsWith('/staff/accounts?')) { const d = deferred(); pending.accounts.push(d); return d.promise; }
    return jsonResponse({ version: 1, asOf: '2026-04-01T12:00:00Z', points: [], breaker: { open: false, reason: '' } });
  });
  await flush(); submitLogin(f, 'staff2', 'tok-overlap'); await flush();
  assert.equal(pending.overview.length, 2); assert.equal(pending.accounts.length, 2); assert.equal(f.el('login-message').textContent, '');
  pending.overview[0].resolve(jsonResponse({ error: 'authentication_required' }, 401));
  pending.accounts[0].resolve(jsonResponse({ error: 'server_unavailable' }, 503)); await flush();
  assert.equal(f.el('dashboard').hidden, false); assert.equal(f.el('session-account').textContent, 'staff2'); assert.equal(f.el('access-badge').textContent, 'Equipe / staff2');
  assert.equal(f.el('snapshot-banner').classList.contains('error'), false); assert.equal(f.el('refresh').disabled, true); assert.equal(f.el('account-directory-status').textContent, 'Consultando contas no PostgreSQL…');
  pending.overview[1].resolve(jsonResponse(makeOverview('Hero2', 3))); pending.accounts[1].resolve(jsonResponse(makeDirectory('s2acc', ''))); await flush();
  assert.equal(f.el('metric-online').textContent, '3'); assert.equal(f.el('refresh').disabled, false); assert.equal(f.el('account-directory-rows').children[0].children[0].textContent, 's2acc');
});

test('L13 followup dynamic option reset validity clearing unauth init and controller throw resilience', async () => {
  const boot = deferred(); let bootDone = false;
  const f = createDashboardFixture(async url => {
    const p = String(url).replace(/^\/api\/v1/, '');
    if (p === '/auth/session') return bootDone ? jsonResponse(mkSess('', null, false)) : boot.promise;
    if (p === '/auth/login') return jsonResponse(mkSess('staff1', ['content.npc.shop']));
    if (p === '/auth/logout') return jsonResponse({ status: 'signed_out' });
    if (p === '/staff/npcs?channel=1') return jsonResponse({ channel: 1, available: true, npcs: [{ channel: 1, name: 'aki', displayName: 'Aki', active: true, overridden: false, version: 1, appliedVersion: 1, definition: { hp: 10 }, source: { hp: 10 } }] });
    return jsonResponse({ error: 'unexpected' }, 404);
  });
  await flush(); f.solveChallenge('tok-early');
  assert.equal(f.el('login-submit').disabled, true); assert.equal(f.el('account-create-submit').disabled, true);
  boot.resolve(jsonResponse({ error: 'authentication_unavailable' }, 503)); await flush();
  assert.equal(f.el('dashboard').hidden, true); assert.equal(f.el('login-submit').disabled, false);
  bootDone = true; submitLogin(f, 'staff1', 'tok-ok'); await flush();
  assert.equal(f.el('npc-select').options.length, 2);
  f.el('npc-select').value = 'aki'; f.el('npc-select').dispatch('change');
  for (const id of ['npc-select', 'bosses-reason', 'sanction-reason']) f.el(id).setCustomValidity('bad');
  f.el('event-reserved').textContent = '4'; f.el('runtime-breaker').textContent = 'Load'; f.el('account-logins-note').textContent = 'Restricted';
  f.el('sanction-rows').replaceChildren = () => { throw new Error('boom'); };
  f.el('logout').dispatch('click'); await flush();
  assert.equal(f.el('dashboard').hidden, true); assert.equal(f.el('access-badge').textContent, 'Acesso restrito'); assert.equal(f.el('session-account').textContent, '—');
  assert.equal(f.el('npc-select').options.length, 1); assert.equal(f.el('npc-select').value, ''); assert.equal(f.el('npc-select').options[0].classList.contains('x'), false);
  for (const id of ['npc-select', 'bosses-reason', 'sanction-reason']) assert.equal(f.el(id).validationMessage, '');
  assert.equal(f.el('event-reserved').textContent, '—'); assert.equal(f.el('runtime-breaker').textContent, ''); assert.equal(f.el('account-logins-note').textContent, 'Últimos 50 logins admitidos no jogo, mantidos por 90 dias.');
});

test('L13 followup delayed account create ignored across sign-out and replacement', async () => {
  const posts = [], caps = ['account.create', 'moderation.player.search'];
  let dirGets = 0, authed = true, nextUser = 'staff2';
  const f = createDashboardFixture(async (url, init = {}) => {
    const p = String(url).replace(/^\/api\/v1/, '');
    if (p === '/auth/session') return jsonResponse(authed ? mkSess('staff1', caps) : mkSess('', null, false));
    if (p === '/auth/logout') { authed = false; return jsonResponse({ status: 'signed_out' }); }
    if (p === '/auth/login') { authed = true; return jsonResponse(mkSess(nextUser, caps)); }
    if (p === '/accounts' && init.method === 'POST') { const d = deferred(); posts.push(d); return d.promise; }
    if (p.startsWith('/staff/accounts?')) { dirGets++; return jsonResponse(makeDirectory('dir1', '')); }
    return jsonResponse({ error: 'unexpected' }, 404);
  });
  await flush(); submitCreate(f, 'stale1'); const dirsBefore = dirGets;
  f.el('logout').dispatch('click'); await flush();
  posts[0].resolve(jsonResponse({ version: 1, status: 'created', username: 'stale1' }, 201)); await flush();
  assert.equal(f.el('dashboard').hidden, true); assert.equal(f.el('account-create-submit').disabled, true);
  assert.doesNotMatch(f.el('account-create-message').textContent, /stale1/); assert.equal(dirGets, dirsBefore);
  submitLogin(f, 'staff2', 'tok-s2'); await flush(); submitCreate(f, 'stale2');
  nextUser = 'staff3'; submitLogin(f, 'staff3', 'tok-s3'); await flush(); f.el('new-account-username').value = 'keep3';
  posts[1].resolve(jsonResponse({ error: 'authentication_required' }, 401)); await flush();
  assert.equal(f.el('dashboard').hidden, false); assert.equal(f.el('session-account').textContent, 'staff3'); assert.equal(f.el('new-account-username').value, 'keep3'); assert.equal(f.el('account-create-submit').disabled, false);
});

test('L13 followup account create invalid PIN stays local while 401 session loss resets session', async () => {
  const posts = [];
  const f = createDashboardFixture(async (url, init = {}) => {
    const p = String(url).replace(/^\/api\/v1/, '');
    if (p === '/auth/session') return jsonResponse(mkSess('staff1', ['account.create']));
    if (p === '/accounts' && init.method === 'POST') { const d = deferred(); posts.push(d); return d.promise; }
    return jsonResponse({ error: 'unexpected' }, 404);
  });
  await flush(); submitCreate(f, 'pin01'); f.el('new-account-username').value = 'pin02'; f.el('new-account-username').dispatch('input');
  posts[0].resolve(jsonResponse({ error: 'invalid_admin_pin' }, 401)); await flush();
  assert.equal(f.el('dashboard').hidden, false); assert.equal(f.el('new-account-username').value, 'pin02'); assert.equal(f.el('account-create-message').textContent, ''); assert.equal(f.el('account-create-submit').disabled, false);
  submitCreate(f, 'pin02'); posts[1].resolve(jsonResponse({ error: 'invalid_admin_pin' }, 401)); await flush();
  assert.equal(f.el('dashboard').hidden, false); assert.equal(f.el('account-create-message').textContent, 'PIN administrativo inválido.');
  submitCreate(f, 'pin02'); posts[2].resolve(jsonResponse({ error: 'authentication_required' }, 401)); await flush();
  assert.equal(f.el('dashboard').hidden, true); assert.equal(f.el('access-badge').textContent, 'Acesso restrito'); assert.equal(f.el('new-account-username').value, ''); assert.match(f.el('login-message').textContent, /sessão venceu/i);
});

test('L13 followup account create eligible vs restricted directory reload and newer draft preservation', async () => {
  const posts = []; let dirGets = 0;
  const f = createDashboardFixture(async (url, init = {}) => {
    const p = String(url).replace(/^\/api\/v1/, '');
    if (p === '/auth/session') return jsonResponse(mkSess('staff1', ['account.create']));
    if (p === '/auth/login') return jsonResponse(mkSess('staff2', ['account.create', 'moderation.player.search']));
    if (p === '/accounts' && init.method === 'POST') { const d = deferred(); posts.push(d); return d.promise; }
    if (p.startsWith('/staff/accounts?')) { dirGets++; return jsonResponse(makeDirectory('diracc', '')); }
    return jsonResponse({ error: 'unexpected' }, 404);
  });
  await flush(); assert.equal(dirGets, 0);
  submitCreate(f, 'acct01'); posts[0].resolve(jsonResponse({ version: 1, status: 'created', username: 'acct01' }, 201)); await flush();
  assert.equal(f.el('new-account-username').value, ''); assert.match(f.el('account-create-message').textContent, /acct01/); assert.equal(dirGets, 0);
  submitLogin(f, 'staff2', 'tok-elig'); await flush(); assert.equal(dirGets, 1);
  submitCreate(f, 'acct02'); f.el('new-account-username').value = 'acct03'; f.el('new-account-username').dispatch('input');
  posts[1].resolve(jsonResponse({ version: 1, status: 'created', username: 'acct02' }, 201)); await flush();
  assert.equal(f.el('new-account-username').value, 'acct03'); assert.match(f.el('account-create-message').textContent, /acct02/); assert.equal(f.el('account-create-submit').disabled, false); assert.equal(dirGets, 2);
});

for (const code of ['staff_revoked', 'invalid_csrf']) {
  test(`WEB-67 clear a newer private draft after ${code}`, async () => {
    const pending = deferred();
    let writes = 0;
    const f = createDashboardFixture(async (url, init = {}) => {
      if (url.endsWith('/auth/session')) return jsonResponse(mkSess('staff1', ['account.create']));
      if (url.endsWith('/accounts') && init.method === 'POST') {
        writes++;
        return pending.promise;
      }
      return jsonResponse({ error: 'unexpected' }, 404);
    });
    await flush();
    submitCreate(f, 'pending01');
    assert.equal(writes, 1);
    const fields = ['new-account-username', 'new-account-password', 'new-account-confirmation',
      'new-account-pin', 'maintenance-reason', 'maintenance-minutes', 'username', 'password', 'adminPin'];
    for (const id of fields) {
      f.el(id).value = '123456';
      f.el(id).dispatch('input');
    }
    f.el('new-account-confirmation').setCustomValidity('Mismatch');
    pending.resolve(jsonResponse({ error: code }, 403));
    await flush();
    assert.equal(f.el('dashboard').hidden, true);
    assert.equal(f.el('login').hidden, false);
    assert.equal(f.el('access-badge').textContent, 'Acesso restrito');
    assert.match(f.el('login-message').textContent, /entre de novo/i);
    for (const id of fields) assert.equal(f.el(id).value, '', id);
    assert.equal(f.el('new-account-confirmation').validationMessage, '');
    assert.equal(writes, 1);
  });
}

for (const staleFirst of [true, false]) {
  test(`WEB-16 isolate overlapping journal reads with staleFirst=${staleFirst}`, async () => {
    const reads = [];
    const f = createDashboardFixture(async url => {
      if (url.endsWith('/auth/session')) return jsonResponse(mkSess('staff1', ['operations.logs.read']));
      if (url.endsWith('/auth/login')) return jsonResponse(mkSess('staff2', ['operations.logs.read']));
      if (url.includes('/staff/logs?')) {
        const request = deferred();
        reads.push(request);
        return request.promise;
      }
      return jsonResponse({ error: 'unexpected' }, 404);
    });
    await flush();
    f.el('logs-form').dispatch('submit');
    submitLogin(f, 'staff2', 'tok-journal');
    await flush();
    f.el('logs-form').dispatch('submit');
    assert.equal(reads.length, 2);
    const stale = async () => {
      reads[0].resolve(jsonResponse({ error: 'staff_revoked' }, 403));
      await flush();
    };
    if (staleFirst) {
      await stale();
      assert.equal(f.el('logs-submit').disabled, true);
      assert.equal(f.el('logs-rows').children.length, 0);
    }
    const time = '2026-04-01T12:00:00Z';
    reads[1].resolve(jsonResponse({ version: 1, source: 'game', asOf: time, nextCursor: '', truncated: false,
      entries: [{ cursor: 'current', time, priority: 6, message: 'Current entry' }] }));
    await flush();
    if (!staleFirst) await stale();
    assert.equal(f.el('dashboard').hidden, false);
    assert.equal(f.el('access-badge').textContent, 'Equipe / staff2');
    assert.equal(f.el('logs-submit').disabled, false);
    assert.equal(f.el('logs-rows').children.length, 1);
    assert.equal(f.el('logs-rows').children[0].children[2].textContent, 'Current entry');
  });
}
