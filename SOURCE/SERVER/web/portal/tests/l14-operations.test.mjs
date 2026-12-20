import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import test from 'node:test';
import ts from 'typescript';

function transpile(relPath) {
  return ts.transpileModule(readFileSync(new URL(relPath, import.meta.url), 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  }).outputText;
}

const sources = {
  auditLog: transpile('../src/scripts/audit-log.ts'),
  accountPage: transpile('../src/scripts/account-page.ts'),
  sanctions: transpile('../src/scripts/sanctions.ts'),
  premiumShop: transpile('../src/scripts/premium-shop.ts'),
  staffNotices: transpile('../src/scripts/staff-notices.ts'),
};

const flush = async () => {
  await new Promise(resolve => setImmediate(resolve));
  await new Promise(resolve => setImmediate(resolve));
};

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

function createDom(lang = 'en') {
  const nodes = new Map();
  function makeElement(tag = 'div') {
    const el = {
      tagName: tag.toUpperCase(),
      children: [],
      value: '',
      textContent: '',
      className: '',
      disabled: false,
      hidden: false,
      colSpan: 1,
      listeners: {},
      append(...items) { this.children.push(...items); },
      replaceChildren(...items) { this.children = [...items]; },
      setAttribute(name, value) { this[name] = value; },
      addEventListener(type, fn) {
        if (!this.listeners[type]) this.listeners[type] = [];
        this.listeners[type].push(fn);
      },
      dispatch(type, event = { preventDefault() {} }) {
        for (const fn of this.listeners[type] ?? []) fn(event);
      },
      reportValidity: () => true,
      scrollIntoView() {},
      focus() {},
    };
    return el;
  }
  const node = id => {
    if (!nodes.has(id)) nodes.set(id, makeElement());
    return nodes.get(id);
  };
  function collectByClass(root, cls, out) {
    if (!root || typeof root !== 'object') return;
    if (typeof root.className === 'string' && root.className.split(/\s+/).includes(cls)) out.push(root);
    for (const child of root.children ?? []) collectByClass(child, cls, out);
  }
  const document = {
    documentElement: { lang },
    getElementById: node,
    createElement: makeElement,
    querySelectorAll(selector) {
      if (!selector.startsWith('.')) return [];
      const cls = selector.slice(1);
      const out = [];
      for (const root of nodes.values()) collectByClass(root, cls, out);
      return out;
    },
  };
  return { document, node, nodes };
}

function loadModule(code, dom, options = {}) {
  let seq = 0;
  const confirms = [];
  const prompts = [];
  const auditExports = {};
  if (options.withAuditLog) {
    vm.runInNewContext(sources.auditLog, { exports: auditExports, document: dom.document, navigator: { language: dom.document.documentElement.lang } });
  }
  const context = {
    exports: {},
    require: id => {
      if (id === './audit-log') return auditExports;
      throw new Error(`Unexpected require: ${id}`);
    },
    document: dom.document,
    navigator: { language: dom.document.documentElement.lang },
    window: {
      confirm: msg => {
        confirms.push(msg);
        return options.confirm ? options.confirm(msg) : true;
      },
      prompt: msg => {
        prompts.push(msg);
        return options.prompt ? options.prompt(msg) : 'Verified staff reason';
      },
    },
    crypto: {
      randomUUID: () => `00000000-0000-4000-8000-${String(++seq).padStart(12, '0')}`,
    },
  };
  vm.runInNewContext(code, context);
  return { exports: context.exports, confirms, prompts };
}

function rowTexts(tbody) {
  return tbody.children.map(tr => tr.children.map(td => {
    const sub = td.children.map(c => c.textContent).filter(Boolean).join(' ');
    return [td.textContent, sub].filter(Boolean).join(' ').trim();
  }));
}

const VALID_EPOCH = '0123456789abcdef0123456789abcdef';
const OTHER_EPOCH = 'fedcba9876543210fedcba9876543210';

function makeSanctionsView(account, sanctions = []) {
  return { version: 1, asOf: '2026-12-16T01:00:00Z', account, sanctions,
    active: sanctions.filter(s => s.active).sort((a, b) => b.id - a.id),
    activeBans: sanctions.filter(s => s.active && s.kind === 'ban').length,
    activeMutes: sanctions.filter(s => s.active && s.kind === 'mute').length };
}

function makeSanction(id, account, kind, overrides = {}) {
  return {
    id,
    account,
    kind,
    reason: 'Violation reason',
    actor: 'gm1',
    durationMinutes: 60,
    createdAt: '2026-12-16T00:00:00Z',
    expiresAt: '2026-12-16T01:00:00Z',
    revokedAt: null,
    revokedBy: '',
    revokeReason: '',
    active: true,
    ...overrides,
  };
}

function makeDonateAccount(account, balance, pending = [], ledger = []) {
  return { version: 1, account, balance, pending, ledger };
}

function makeNoticesView(notices = []) {
  return { version: 1, asOf: '2026-12-16T01:00:00Z', notices };
}

function makeScheduledNotice(id, message = 'Maintenance soon') {
  return {
    id,
    message,
    actor: 'gm1',
    nextAt: '2026-12-16T02:00:00Z',
    remaining: 1,
    repeatEverySeconds: 0,
  };
}

function makePlayer(overrides = {}) {
  return {
    uid: 'uid-alice',
    name: 'AliceHero',
    account: 'alice',
    class: 1,
    level: 200,
    hp: 100,
    maxHp: 100,
    mp: 100,
    maxMp: 100,
    guildId: 0,
    guildRank: 0,
    sessionId: 101,
    partySize: 0,
    x: 2100,
    y: 2100,
    ...overrides,
  };
}

test('L14 operations WEB-13 sanctions identity binding, reset, same-account edits, cancellation and reconciliation hold', async () => {
  const dom = createDom('en');
  dom.node('sanction-kind').value = 'mute';
  dom.node('sanction-duration').value = '60';
  dom.node('sanction-duration').selectedOptions = [{ textContent: '1 hour' }];

  let confirmAnswer = false;
  const pendingGets = [];
  const posts = [];
  let postAction = async () => { throw new Error('network'); };

  const mod = loadModule(sources.sanctions, dom, { confirm: () => confirmAnswer });
  const panel = mod.exports.setupSanctions(async (path, method = 'GET', body) => {
    if (method === 'POST') {
      posts.push({ path, body });
      return postAction(path, body);
    }
    const d = deferred();
    pendingGets.push({ path, d });
    return d.promise;
  }, err => (err instanceof Error ? err.message : 'Request failed'));

  // Manual lookup with mixed case normalizes account
  dom.node('sanction-account').value = 'Alice';
  dom.node('sanction-lookup').dispatch('submit');
  assert.equal(pendingGets[0].path, '/staff/accounts/alice/sanctions');
  assert.equal(dom.node('sanction-submit').disabled, true);
  assert.equal(dom.node('sanction-settings').disabled, true);
  pendingGets[0].d.resolve(makeSanctionsView('alice', [makeSanction(1, 'alice', 'mute')]));
  await flush();
  assert.equal(dom.node('sanction-target').textContent, 'alice');
  assert.equal(dom.node('sanction-submit').disabled, false);

  // Edit draft fields and cancel confirmation -> draft retained, no POST
  dom.node('sanction-kind').value = 'ban';
  dom.node('sanction-kind').dispatch('change');
  dom.node('sanction-duration').value = '1440';
  dom.node('sanction-duration').dispatch('change');
  dom.node('sanction-reason').value = 'Repeated griefing';
  dom.node('sanction-reason').dispatch('input');
  dom.node('sanction-form').dispatch('submit');
  assert.equal(posts.length, 0);
  assert.equal(dom.node('sanction-kind').value, 'ban');
  assert.equal(dom.node('sanction-duration').value, '1440');
  assert.equal(dom.node('sanction-reason').value, 'Repeated griefing');

  // Same-account read retains draft edits
  panel.refresh();
  pendingGets[1].d.resolve(makeSanctionsView('alice', [makeSanction(1, 'alice', 'mute')]));
  await flush();
  assert.equal(dom.node('sanction-kind').value, 'ban');
  assert.equal(dom.node('sanction-duration').value, '1440');
  assert.equal(dom.node('sanction-reason').value, 'Repeated griefing');

  // Linked lookup to bob clears previous history, draft fields (kind/duration/reason), target and disables submit until ready
  panel.open('Bob');
  assert.equal(dom.node('sanction-target').textContent, '—');
  assert.equal(dom.node('sanction-kind').value, 'mute');
  assert.equal(dom.node('sanction-duration').value, '60');
  assert.equal(dom.node('sanction-reason').value, '');
  assert.equal(dom.node('sanction-submit').disabled, true);
  assert.equal(dom.node('sanction-settings').disabled, true);
  assert.doesNotMatch(JSON.stringify(rowTexts(dom.node('sanction-rows'))), /Violation reason/);

  // Failure between accounts keeps bob cleared and disabled
  pendingGets[2].d.reject(new Error('Account not found.'));
  await flush();
  assert.equal(dom.node('sanction-target').textContent, '—');
  assert.equal(dom.node('sanction-submit').disabled, true);
  assert.equal(dom.node('sanction-reason').value, '');
  assert.match(dom.node('sanction-status').textContent, /Account not found/);

  // Load alice again and create an unconfirmed command awaiting reconciliation
  panel.open('alice');
  pendingGets[3].d.resolve(makeSanctionsView('alice', []));
  await flush();
  confirmAnswer = true;
  dom.node('sanction-kind').value = 'ban';
  dom.node('sanction-duration').value = '1440';
  dom.node('sanction-reason').value = 'Confirmed exploit';
  dom.node('sanction-form').dispatch('submit');
  await flush();
  assert.equal(posts.length, 1);
  const firstRequestId = posts[0].body.requestId;
  assert.equal(dom.node('sanction-retry').hidden, false);

  // Attempting to switch to carol while awaiting reconciliation is blocked and does not discard command
  assert.equal(panel.open('carol'), false);
  assert.equal(dom.node('sanction-account').value, 'alice');
  assert.equal(dom.node('sanction-retry').hidden, false);
  assert.equal(pendingGets.length, 4);

  // Retry resends identical requestId; operator reset clears everything including kind/duration/reason
  const retryDef = deferred();
  postAction = () => retryDef.promise;
  dom.node('sanction-retry').dispatch('click');
  assert.equal(posts.length, 2);
  assert.equal(posts[1].body.requestId, firstRequestId);

  panel.reset();
  assert.equal(dom.node('sanction-target').textContent, '—');
  assert.equal(dom.node('sanction-kind').value, 'mute');
  assert.equal(dom.node('sanction-duration').value, '60');
  assert.equal(dom.node('sanction-reason').value, '');
  assert.equal(dom.node('sanction-retry').hidden, true);
  assert.equal(dom.node('sanction-submit').disabled, true);
  retryDef.resolve({ code: 'ok', replayed: false, live: 'applied', sanction: makeSanction(9, 'alice', 'ban') });
  await flush();
  assert.equal(dom.node('sanction-message').textContent, '');
});

test('L14 operations WEB-14 per-form submission records, independent reads, draft preservation and dual arrival orders', async () => {
  // 1. Account page note form: independent read refresh during pending write, draft preservation, session isolation
  const accDom = createDom('en');
  const accReads = [];
  const accPosts = [];
  const accMod = loadModule(sources.accountPage, accDom, { withAuditLog: true });
  const accPanel = accMod.exports.setupAccountPage(async (path, method = 'GET', body) => {
    const d = deferred();
    if (method === 'POST') accPosts.push({ path, body, d });
    else accReads.push({ path, d });
    return d.promise;
  }, () => 'Request failed');

  accPanel.open('alice');
  accReads[0].d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'alice', ipVisible: true, logins: [] });
  accReads[1].d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'alice', entries: [] });
  accReads[2].d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'alice', notes: [] });
  await flush();
  assert.equal(accDom.node('account-note-submit').disabled, false);

  // Submit note, then trigger a read refresh while POST is in flight and edit draft
  accDom.node('account-note-body').value = 'Initial investigation note';
  accDom.node('account-note-bugs').value = 'BUG-004';
  accDom.node('account-note-form').dispatch('submit');
  assert.equal(accPosts.length, 1);
  assert.equal(accDom.node('account-note-submit').disabled, true);

  // Read refresh finishes first: must NOT unlock pending submit or clear note status
  accDom.node('account-refresh').dispatch('click');
  accReads[3].d.resolve({ version: 1, asOf: '2026-12-16T01:01:00Z', account: 'alice', ipVisible: true, logins: [] });
  accReads[4].d.resolve({ version: 1, asOf: '2026-12-16T01:01:00Z', account: 'alice', entries: [] });
  accReads[5].d.resolve({ version: 1, asOf: '2026-12-16T01:01:00Z', account: 'alice', notes: [] });
  await flush();
  assert.equal(accDom.node('account-note-submit').disabled, true);
  assert.match(accDom.node('account-note-status').textContent, /Saving note/);

  // Operator edits draft during pending write -> preserved when POST finishes
  accDom.node('account-note-body').value = 'Follow-up draft while saving';
  accDom.node('account-note-body').dispatch('input');
  accPosts[0].d.resolve({ id: 1, at: '2026-12-16T01:01:05Z', actor: 'gm1', body: 'Initial investigation note', bugRefs: ['BUG-004'] });
  await flush();
  assert.equal(accDom.node('account-note-body').value, 'Follow-up draft while saving');
  assert.equal(accDom.node('account-note-status').textContent, 'Note added.');
  assert.equal(accDom.node('account-note-submit').disabled, false);

  // 2. Staff notices: delayed & recovered notices with edited text/timing + both arrival orders across sessions
  const nDom = createDom('en');
  nDom.node('notice-delay').value = '5';
  nDom.node('notice-count').value = '2';
  nDom.node('notice-every').value = '15';
  const nCalls = [];
  const nMod = loadModule(sources.staffNotices, nDom);
  const nPanel = nMod.exports.setupStaffNotices(async (path, method = 'GET', body) => {
    const d = deferred();
    nCalls.push({ path, method, body, d });
    return d.promise;
  }, err => (err instanceof Error ? err.message : 'Request failed'));

  // Operator 1 submits notice, refresh starts concurrently and arrives FIRST
  nDom.node('notice-message').value = 'First scheduled notice';
  nDom.node('notice-form').dispatch('submit');
  assert.equal(nCalls.length, 1);
  assert.equal(nDom.node('notice-submit').disabled, true);
  nDom.node('notice-refresh').dispatch('click');
  assert.equal(nCalls.length, 2);
  nCalls[1].d.resolve(makeNoticesView([]));
  await flush();
  // Read refresh must not unlock pending submit or erase waiting status
  assert.equal(nDom.node('notice-submit').disabled, true);
  assert.match(nDom.node('notice-message-status').textContent, /Waiting for server confirmation/);

  // Initial send fails -> pending recovery kept; operator edits text AND timing before clicking Retry
  nCalls[0].d.reject(new Error('timeout'));
  await flush();
  assert.equal(nDom.node('notice-retry').hidden, false);
  nDom.node('notice-message').value = 'Edited follow-up notice';
  nDom.node('notice-message').dispatch('input');
  nDom.node('notice-delay').value = '10';
  nDom.node('notice-delay').dispatch('input');
  nDom.node('notice-every').value = '20';
  nDom.node('notice-every').dispatch('change');

  // Recover via Retry -> sends original command, recovers receipt, preserves edited text & timing
  nDom.node('notice-retry').dispatch('click');
  assert.equal(nCalls.length, 3);
  assert.equal(nCalls[2].body.operationId, nCalls[0].body.operationId);
  assert.equal(nCalls[2].body.message, 'First scheduled notice');
  assert.equal(nCalls[2].body.delaySeconds, 300);
  nCalls[2].d.resolve({
    operationId: nCalls[0].body.operationId,
    code: 'ok',
    replayed: true,
    delivered: 0,
    view: makeNoticesView([makeScheduledNotice(7, 'First scheduled notice')]),
  });
  await flush();
  assert.equal(nDom.node('notice-message').value, 'Edited follow-up notice');
  assert.equal(nDom.node('notice-delay').value, '10');
  assert.equal(nDom.node('notice-every').value, '20');
  assert.match(nDom.node('notice-message-status').textContent, /Receipt recovered/);

  // Cross-session isolation in BOTH arrival orders (old session completes before AND after new session)
  nDom.node('notice-message').value = 'Op1 notice';
  nDom.node('notice-delay').value = '0';
  nDom.node('notice-count').value = '1';
  nDom.node('notice-form').dispatch('submit');
  const op1Call = nCalls.at(-1);
  // Session switches to Operator 2
  nPanel.reset();
  nDom.node('notice-message').value = 'Op2 notice';
  nDom.node('notice-form').dispatch('submit');
  const op2Call = nCalls.at(-1);
  assert.equal(nDom.node('notice-submit').disabled, true);

  // Order 1: Operator 1's old request rejects BEFORE Operator 2 finishes -> ignored completely
  op1Call.d.reject(new Error('old session lost'));
  await flush();
  assert.equal(nDom.node('notice-submit').disabled, true);
  assert.equal(nDom.node('notice-message').value, 'Op2 notice');
  assert.match(nDom.node('notice-message-status').textContent, /Waiting for server confirmation/);

  // Operator 2 finishes cleanly
  op2Call.d.resolve({ operationId: op2Call.body.operationId, code: 'ok', replayed: false, delivered: 3, view: makeNoticesView([]) });
  await flush();
  assert.equal(nDom.node('notice-message').value, '');
  assert.match(nDom.node('notice-message-status').textContent, /Shown to 3 online players/);

  // Order 2: Start Op2 second request, switch to Op3, Op3 finishes FIRST, then Op2 resolves AFTER -> ignored
  nDom.node('notice-message').value = 'Op2 late notice';
  nDom.node('notice-form').dispatch('submit');
  const op2Late = nCalls.at(-1);
  nPanel.reset();
  nDom.node('notice-message').value = 'Op3 active draft';
  nDom.node('notice-message').dispatch('input');
  op2Late.d.resolve({ operationId: op2Late.body.operationId, code: 'ok', replayed: false, delivered: 1, view: makeNoticesView([makeScheduledNotice(99, 'Leaked')]) });
  await flush();
  assert.equal(nDom.node('notice-message').value, 'Op3 active draft');
  assert.equal(nDom.node('notice-message-status').textContent, '');
  assert.doesNotMatch(JSON.stringify(rowTexts(nDom.node('notice-rows'))), /Leaked/);
});

test('L14 operations WEB-15 coordinated account selection across Account Page and Sanctions panels', async () => {
  // Verify admin.ts wires coordinated selectAccount across linked and manual paths
  const adminSrc = readFileSync(new URL('../src/scripts/admin.ts', import.meta.url), 'utf8');
  assert.match(adminSrc, /function selectAccount\(/);
  assert.match(adminSrc, /setupSanctions\(api, explain, account => \{ selectAccount\(account, \{ scrollTo: 'sanctions' \}\); \}\)/);
  assert.match(adminSrc, /selectAccount\(player\.account, \{ scrollTo: 'account' \}\)/);
  assert.match(adminSrc, /selectAccount\(account\.username, \{ summary: account, scrollTo: 'account' \}\)/);

  const dom = createDom('en');
  dom.node('sanction-kind').value = 'mute';
  dom.node('sanction-duration').value = '60';
  dom.node('sanction-duration').selectedOptions = [{ textContent: '1 hour' }];

  const requests = [];
  const api = async (path, method = 'GET', body) => {
    const d = deferred();
    requests.push({ path, method, body, d });
    return d.promise;
  };
  const explain = err => (err instanceof Error ? err.message : 'Request failed');

  const accMod = loadModule(sources.accountPage, dom, { withAuditLog: true });
  const accountPanel = accMod.exports.setupAccountPage(api, explain);
  let sanctionsPanel;
  function selectAccount(rawAccount, summary) {
    const normalized = rawAccount.trim().toLowerCase();
    const locked = sanctionsPanel.unresolvedAccount() || accountPanel.unresolvedAccount();
    if (locked && locked !== normalized) {
      sanctionsPanel.holdTarget(locked);
      if (accountPanel.unresolvedAccount()) accountPanel.holdTarget(locked);
      return false;
    }
    sanctionsPanel.open(normalized, { scroll: false });
    accountPanel.open(normalized, summary, { scroll: false });
    return true;
  }
  const sanMod = loadModule(sources.sanctions, dom);
  sanctionsPanel = sanMod.exports.setupSanctions(api, explain, acct => selectAccount(acct));

  // Rapid switches: alice -> bob before alice finishes; alice's stale reads must not overwrite bob
  selectAccount('Alice');
  const aliceReqs = requests.splice(0);
  selectAccount('Bob');
  const bobReqs = requests.splice(0);

  // Bob resolves first
  for (const r of bobReqs) {
    if (r.path.endsWith('/sanctions')) r.d.resolve(makeSanctionsView('bob', [makeSanction(2, 'bob', 'ban')]));
    else if (r.path.endsWith('/logins')) r.d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'bob', ipVisible: true, logins: [] });
    else if (r.path.endsWith('/actions')) r.d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'bob', entries: [] });
    else r.d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'bob', notes: [{ id: 5, at: '2026-12-16T01:00:00Z', actor: 'gm1', body: 'Bob note', bugRefs: [] }] });
  }
  await flush();

  // Delayed alice responses arrive AFTER bob -> ignored in both panels
  for (const r of aliceReqs) {
    if (r.path.endsWith('/sanctions')) r.d.resolve(makeSanctionsView('alice', [makeSanction(1, 'alice', 'mute', { reason: 'Stale Alice' })]));
    else if (r.path.endsWith('/logins')) r.d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'alice', ipVisible: true, logins: [] });
    else if (r.path.endsWith('/actions')) r.d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'alice', entries: [] });
    else r.d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'alice', notes: [{ id: 1, at: '2026-12-16T01:00:00Z', actor: 'gm1', body: 'Stale Alice note', bugRefs: [] }] });
  }
  await flush();
  assert.equal(dom.node('account-name').textContent, 'bob');
  assert.equal(dom.node('sanction-target').textContent, 'bob');
  assert.equal(dom.node('account-notes').children[0].textContent.includes('Bob note'), true);
  assert.doesNotMatch(JSON.stringify(rowTexts(dom.node('sanction-rows'))), /Stale Alice/);

  // Failed switch to missing account clears both panels and disables write controls
  dom.node('sanction-account').value = 'missing';
  dom.node('sanction-lookup').dispatch('submit');
  const missingReqs = requests.splice(0);
  assert.equal(missingReqs.length, 4);
  for (const r of missingReqs) r.d.reject(new Error('Account not found.'));
  await flush();
  assert.equal(dom.node('account-name').textContent, '—');
  assert.equal(dom.node('sanction-target').textContent, '—');
  assert.equal(dom.node('account-note-submit').disabled, true);
  assert.equal(dom.node('sanction-submit').disabled, true);

  // Load bob, start an in-flight note write -> manual sanctions lookup for alice is blocked across BOTH panels
  selectAccount('bob');
  for (const r of requests.splice(0)) {
    if (r.path.endsWith('/sanctions')) r.d.resolve(makeSanctionsView('bob', []));
    else if (r.path.endsWith('/logins')) r.d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'bob', ipVisible: true, logins: [] });
    else if (r.path.endsWith('/actions')) r.d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'bob', entries: [] });
    else r.d.resolve({ version: 1, asOf: '2026-12-16T01:00:00Z', account: 'bob', notes: [] });
  }
  await flush();
  dom.node('account-note-body').value = 'Pending note on bob';
  dom.node('account-note-form').dispatch('submit');
  const pendingNote = requests.splice(0)[0];
  assert.equal(pendingNote.method, 'POST');

  dom.node('sanction-account').value = 'alice';
  dom.node('sanction-lookup').dispatch('submit');
  assert.equal(requests.length, 0);
  assert.equal(dom.node('account-name').textContent, 'bob');
  assert.equal(dom.node('sanction-target').textContent, 'bob');
  assert.equal(dom.node('sanction-account').value, 'bob');

  pendingNote.d.resolve({ id: 9, at: '2026-12-16T01:05:00Z', actor: 'gm1', body: 'Pending note on bob', bugRefs: [] });
  await flush();
});

test('L14 operations WEB-38 player message target binding, draft disposition, GAME-10 hold and no automatic resend', async () => {
  const dom = createDom('en');
  let confirmReply = false;
  const posts = [];
  const mod = loadModule(sources.staffNotices, dom, { confirm: () => confirmReply });
  const panel = mod.exports.setupStaffNotices(async (path, method = 'GET', body) => {
    const d = deferred();
    posts.push({ path, method, body, d });
    return d.promise;
  }, () => 'Request failed');

  const alice = makePlayer({ uid: 'uid-alice', name: 'AliceHero', account: 'Alice', sessionId: 101 });
  const aliceReconnect = makePlayer({ uid: 'uid-alice', name: 'AliceHero', account: 'Alice', sessionId: 202 });
  const bob = makePlayer({ uid: 'uid-bob', name: 'BobHero', account: 'bob', sessionId: 303 });

  // Reject invalid/stale target before any binding
  assert.equal(panel.selectPlayer(alice, 'bad-epoch'), false);
  assert.equal(dom.node('player-message-submit').disabled, true);

  // Bind alice, type draft, then attempt idle switch to bob or reconnected session -> confirm draft disposal
  assert.equal(panel.selectPlayer(alice, VALID_EPOCH), true);
  dom.node('player-message-text').value = 'Please step out of the portal';
  dom.node('player-message-text').dispatch('input');

  // Declining disposal keeps alice and draft intact (checked for both another player and changed sessionId/epoch)
  confirmReply = false;
  assert.equal(panel.selectPlayer(bob, VALID_EPOCH), false);
  assert.equal(panel.selectPlayer(aliceReconnect, VALID_EPOCH), false);
  assert.equal(panel.selectPlayer(alice, OTHER_EPOCH), false);
  assert.match(dom.node('player-message-target').textContent, /alice · session 101/);
  assert.equal(dom.node('player-message-text').value, 'Please step out of the portal');

  // Confirming disposal clears draft explicitly and switches target
  confirmReply = true;
  assert.equal(panel.selectPlayer(bob, VALID_EPOCH), true);
  assert.match(dom.node('player-message-target').textContent, /bob · session 303/);
  assert.equal(dom.node('player-message-text').value, '');

  // Submit to bob: target change during in-flight request is rejected without extra sends
  dom.node('player-message-text').value = 'Contact staff please';
  dom.node('player-message-text').dispatch('input');
  dom.node('player-message-form').dispatch('submit');
  assert.equal(posts.length, 1);
  assert.equal(posts[0].body.account, 'bob');
  assert.equal(posts[0].body.expectedSessionId, 303);
  assert.equal(posts[0].body.epoch, VALID_EPOCH);
  const opId = posts[0].body.operationId;
  assert.equal(panel.selectPlayer(alice, VALID_EPOCH), false);
  assert.equal(posts.length, 1);

  // Timeout/error enters GAME-10 unconfirmed state: NO automatic resend, operation reference preserved
  posts[0].d.reject(new Error('timeout'));
  await flush();
  assert.equal(posts.length, 1);
  assert.equal(dom.node('player-message-submit').disabled, true);
  assert.equal(dom.node('player-message-settings').disabled, true);
  assert.equal(dom.node('player-message-reconcile').hidden, false);
  assert.match(dom.node('player-message-status').textContent, new RegExp(opId));

  // Stale target update while unresolved is rejected WITHOUT losing unresolved state or operation ID
  confirmReply = true;
  assert.equal(panel.selectPlayer(alice, 'not-an-epoch'), false);
  assert.match(dom.node('player-message-status').textContent, new RegExp(opId));
  assert.equal(dom.node('player-message-reconcile').hidden, false);

  // Declining GAME-10 confirm holds target and operation ID
  confirmReply = false;
  assert.equal(panel.selectPlayer(alice, VALID_EPOCH), false);
  assert.match(dom.node('player-message-target').textContent, /bob · session 303/);
  assert.match(dom.node('player-message-status').textContent, new RegExp(opId));
  assert.equal(posts.length, 1);

  // Explicit GAME-10 reconciliation clears unresolved state and draft, then switches cleanly without resending
  confirmReply = true;
  assert.equal(panel.selectPlayer(alice, VALID_EPOCH), true);
  assert.equal(posts.length, 1);
  assert.equal(dom.node('player-message-text').value, '');
  assert.equal(dom.node('player-message-reconcile').hidden, true);
  assert.match(dom.node('player-message-target').textContent, /alice · session 101/);
  assert.equal(dom.node('player-message-submit').disabled, false);
});

test('L14 operations WEB-48 donate retry outside disabled fieldset, pointer/keyboard recovery and unresolved lock', async () => {
  // Verify component HTML places donate-submit and donate-retry OUTSIDE the disabled fieldset
  const astro = readFileSync(new URL('../src/components/PremiumShop.astro', import.meta.url), 'utf8');
  const fieldsetClose = astro.indexOf('</fieldset>', astro.indexOf('id="donate-fields"'));
  const retryPos = astro.indexOf('id="donate-retry"');
  const submitPos = astro.indexOf('id="donate-submit"');
  assert.ok(fieldsetClose > 0 && retryPos > fieldsetClose && submitPos > fieldsetClose);

  const dom = createDom('en');
  const calls = [];
  const mod = loadModule(sources.premiumShop, dom);
  mod.exports.setupPremiumShop(async (path, method = 'GET', body) => {
    const d = deferred();
    calls.push({ path, method, body, d });
    return d.promise;
  }, err => (err instanceof Error ? err.message : 'Request failed'));

  // Load alice
  dom.node('donate-account').value = 'alice';
  dom.node('donate-lookup').dispatch('submit');
  calls[0].d.resolve(makeDonateAccount('alice', 500));
  await flush();
  assert.equal(dom.node('donate-fields').disabled, false);
  assert.equal(dom.node('donate-submit').disabled, false);

  // Submit credit; response goes missing (network timeout)
  dom.node('donate-amount').value = '1000';
  dom.node('donate-reason').value = 'Receipt 4801';
  dom.node('donate-form').dispatch('submit');
  assert.equal(calls.length, 2);
  const original = calls[1].body;
  assert.equal(original.account, 'alice');
  assert.equal(original.amount, 1000);
  calls[1].d.reject(new Error('network timeout'));
  await flush();

  // Fieldset & submit disabled, Retry visible & enabled outside fieldset
  assert.equal(dom.node('donate-fields').disabled, true);
  assert.equal(dom.node('donate-submit').disabled, true);
  assert.equal(dom.node('donate-retry').hidden, false);
  assert.equal(dom.node('donate-retry').disabled, false);

  // Attempt to switch account to bob while unresolved is blocked
  dom.node('donate-account').value = 'bob';
  dom.node('donate-lookup').dispatch('submit');
  assert.equal(calls.length, 2);
  assert.equal(dom.node('donate-account').value, 'alice');
  assert.equal(dom.node('donate-name').textContent, 'alice');

  // Pointer recovery (click) starts ONE in-flight retry; concurrent click/keyboard activation is ignored while in-flight
  dom.node('donate-retry').dispatch('click');
  assert.equal(calls.length, 3);
  assert.equal(dom.node('donate-retry').disabled, true);
  // Second concurrent attempt while in-flight must not send another POST
  dom.node('donate-retry').dispatch('click');
  assert.equal(calls.length, 3);
  assert.equal(calls[2].body.requestId, original.requestId);
  assert.equal(calls[2].body.amount, original.amount);
  assert.equal(calls[2].body.account, original.account);

  // First retry also drops -> Retry re-enables; keyboard activation (Enter/Space on native button triggers click) recovers
  calls[2].d.reject(new Error('still offline'));
  await flush();
  assert.equal(dom.node('donate-retry').disabled, false);
  // Native <button type="button"> outside disabled fieldset fires click on Enter/Space when focused & enabled
  assert.equal(dom.node('donate-retry').hidden, false);
  assert.equal(dom.node('donate-retry').disabled, false);
  dom.node('donate-retry').dispatch('click');
  assert.equal(calls.length, 4);
  assert.equal(calls[3].body.requestId, original.requestId);
  assert.equal(calls[3].body.amount, 1000);
  assert.equal(calls[3].body.account, 'alice');

  calls[3].d.resolve({ code: 'ok', creditId: 77, replayed: true });
  await flush();
  assert.equal(dom.node('donate-retry').hidden, true);
  assert.equal(calls.filter(c => c.method === 'POST').length, 3);
  assert.equal(calls.at(-1).method, 'GET');
  assert.equal(calls.at(-1).path, '/staff/accounts/alice/donate');
});

test('L14 operations WEB-49 dedicated account-bound donate credit receipt, separate refresh status and storage vs application', async () => {
  for (const lang of ['en', 'pt-BR']) {
    const dom = createDom(lang);
    const calls = [];
    const mod = loadModule(sources.premiumShop, dom);
    const panel = mod.exports.setupPremiumShop(async (path, method = 'GET', body) => {
      const d = deferred();
      calls.push({ path, method, body, d });
      return d.promise;
    }, err => (err instanceof Error ? err.message : 'Request failed'));

    // Load alice and approve first credit (replayed: false)
    dom.node('donate-account').value = 'alice';
    dom.node('donate-lookup').dispatch('submit');
    calls[0].d.resolve(makeDonateAccount('alice', 0));
    await flush();

    dom.node('donate-amount').value = '250';
    dom.node('donate-reason').value = 'Receipt 4901';
    dom.node('donate-form').dispatch('submit');
    calls[1].d.resolve({ code: 'ok', creditId: 501, replayed: false });
    await flush();

    const receiptText = dom.node('donate-receipt').textContent;
    assert.match(receiptText, /#501/);
    assert.match(receiptText, lang === 'en' ? /replay: no/ : /replay: não/);
    assert.match(receiptText, /PostgreSQL/);
    assert.match(receiptText, lang === 'en' ? /game server applies it once separately/ : /servidor do jogo aplica uma vez separadamente/);

    // Post-credit refresh succeeds -> receipt preserved, refresh status updated separately, no extra POST
    calls[2].d.resolve(makeDonateAccount('alice', 0, [{ id: 501, amount: 250, reason: 'Receipt 4901', source: 'staff', actor: 'gm1', createdAt: '2026-12-16T01:00:00Z' }]));
    await flush();
    assert.equal(dom.node('donate-receipt').textContent, receiptText);
    assert.match(dom.node('donate-refresh-status').textContent, /alice/);
    assert.equal(calls.filter(c => c.method === 'POST').length, 1);

    // Same-account refresh fails -> refresh status shows error, receipt is STILL preserved, no extra POST
    dom.node('donate-lookup').dispatch('submit');
    calls[3].d.reject(new Error('db busy'));
    await flush();
    assert.equal(dom.node('donate-refresh-status').textContent, 'db busy');
    assert.equal(dom.node('donate-receipt').textContent, receiptText);
    assert.equal(calls.filter(c => c.method === 'POST').length, 1);

    // Reload alice and record a replay receipt (replayed: true)
    dom.node('donate-lookup').dispatch('submit');
    calls[4].d.resolve(makeDonateAccount('alice', 250));
    await flush();
    dom.node('donate-amount').value = '500';
    dom.node('donate-reason').value = 'Receipt 4902';
    dom.node('donate-form').dispatch('submit');
    calls[5].d.resolve({ code: 'ok', creditId: 502, replayed: true });
    await flush();
    assert.match(dom.node('donate-receipt').textContent, /#502/);
    assert.match(dom.node('donate-receipt').textContent, lang === 'en' ? /replay: yes/ : /replay: sim/);
    calls[6].d.resolve(makeDonateAccount('alice', 250));
    await flush();
    assert.match(dom.node('donate-receipt').textContent, /#502/);

    // Account change clears receipt
    dom.node('donate-account').value = 'bob';
    dom.node('donate-lookup').dispatch('submit');
    assert.equal(dom.node('donate-receipt').textContent, '');
    calls[7].d.resolve(makeDonateAccount('bob', 100));
    await flush();
    assert.equal(dom.node('donate-receipt').textContent, '');

    // Session reset also clears receipt
    dom.node('donate-amount').value = '100';
    dom.node('donate-reason').value = 'Receipt 4903';
    dom.node('donate-form').dispatch('submit');
    calls[8].d.resolve({ code: 'ok', creditId: 503, replayed: false });
    await flush();
    assert.match(dom.node('donate-receipt').textContent, /#503/);
    panel.reset();
    assert.equal(dom.node('donate-receipt').textContent, '');
  }
});

test('L14 operations WEB-50 unified donate account-view reset across switches, failures, logout and session replacement', async () => {
  const dom = createDom('en');
  const calls = [];
  const mod = loadModule(sources.premiumShop, dom);
  const panel = mod.exports.setupPremiumShop(async (path, method = 'GET', body) => {
    const d = deferred();
    calls.push({ path, method, body, d });
    return d.promise;
  }, err => (err instanceof Error ? err.message : 'Request failed'));

  // Load alice with balance, pending, and ledger rows
  dom.node('donate-account').value = 'alice';
  dom.node('donate-lookup').dispatch('submit');
  calls[0].d.resolve(makeDonateAccount(
    'alice',
    1200,
    [{ id: 10, amount: 300, reason: 'Promo', source: 'staff', actor: 'gm1', createdAt: '2026-12-16T01:00:00Z' }],
    [{ id: 1, delta: 1200, balanceAfter: 1200, kind: 'credit', itemId: 0, character: 'AliceHero', createdAt: '2026-12-16T00:30:00Z' }],
  ));
  await flush();
  assert.equal(dom.node('donate-name').textContent, 'alice');
  assert.equal(dom.node('donate-balance').textContent, '1,200');
  assert.match(dom.node('donate-pending').textContent, /\+300/);
  assert.match(JSON.stringify(rowTexts(dom.node('donate-ledger'))), /1,200/);
  dom.node('donate-amount').value = '999';
  dom.node('donate-reason').value = 'Draft for alice';

  // Failed switch to bob clears all labels, ledger rows, draft and disables controls immediately
  dom.node('donate-account').value = 'bob';
  dom.node('donate-lookup').dispatch('submit');
  assert.equal(dom.node('donate-name').textContent, '—');
  assert.equal(dom.node('donate-balance').textContent, '—');
  assert.equal(dom.node('donate-pending').textContent, '—');
  assert.equal(dom.node('donate-amount').value, '');
  assert.equal(dom.node('donate-reason').value, '');
  assert.equal(dom.node('donate-fields').disabled, true);
  assert.equal(dom.node('donate-submit').disabled, true);
  assert.doesNotMatch(JSON.stringify(rowTexts(dom.node('donate-ledger'))), /1,200|AliceHero/);

  calls[1].d.reject(new Error('Account not found.'));
  await flush();
  assert.equal(dom.node('donate-name').textContent, '—');
  assert.equal(dom.node('donate-balance').textContent, '—');
  assert.equal(dom.node('donate-pending').textContent, '—');
  assert.equal(dom.node('donate-fields').disabled, true);
  assert.equal(dom.node('donate-submit').disabled, true);
  assert.doesNotMatch(JSON.stringify(rowTexts(dom.node('donate-ledger'))), /1,200|AliceHero/);

  // Load bob, then simulate expired session / logout / replacement session via reset() while a read is in flight
  dom.node('donate-account').value = 'bob';
  dom.node('donate-lookup').dispatch('submit');
  calls[2].d.resolve(makeDonateAccount('bob', 750, [], [{ id: 2, delta: 750, balanceAfter: 750, kind: 'credit', itemId: 0, character: 'BobHero', createdAt: '2026-12-16T00:45:00Z' }]));
  await flush();
  dom.node('donate-amount').value = '500';
  dom.node('donate-reason').value = 'Before logout';
  dom.node('donate-lookup').dispatch('submit');
  const staleRead = calls[3];

  panel.reset();
  assert.equal(dom.node('donate-name').textContent, '—');
  assert.equal(dom.node('donate-balance').textContent, '—');
  assert.equal(dom.node('donate-pending').textContent, '—');
  assert.equal(dom.node('donate-amount').value, '');
  assert.equal(dom.node('donate-reason').value, '');
  assert.equal(dom.node('donate-fields').disabled, true);
  assert.equal(dom.node('donate-submit').disabled, true);
  assert.doesNotMatch(JSON.stringify(rowTexts(dom.node('donate-ledger'))), /750|BobHero/);

  // Late response from old session cannot repopulate replacement session
  staleRead.d.resolve(makeDonateAccount('bob', 750, [], [{ id: 2, delta: 750, balanceAfter: 750, kind: 'credit', itemId: 0, character: 'BobHero', createdAt: '2026-12-16T00:45:00Z' }]));
  await flush();
  assert.equal(dom.node('donate-name').textContent, '—');
  assert.equal(dom.node('donate-fields').disabled, true);
  assert.doesNotMatch(JSON.stringify(rowTexts(dom.node('donate-ledger'))), /750|BobHero/);
});

test('L14 operations WEB-52 sanctions separate durable and live wording for apply, revoke, replay and overlapping restrictions', async () => {
  for (const lang of ['en', 'pt-BR']) {
    const dom = createDom(lang);
    dom.node('sanction-kind').value = 'mute';
    dom.node('sanction-duration').value = '60';
    dom.node('sanction-duration').selectedOptions = [{ textContent: '1 hour' }];

    let nextPost;
    let currentView = makeSanctionsView('alice', []);
    const mod = loadModule(sources.sanctions, dom);
    const panel = mod.exports.setupSanctions(async (_path, method = 'GET') => {
      if (method === 'POST') return nextPost();
      return currentView;
    }, () => 'Request failed');

    panel.open('alice');
    await flush();

    // Apply: applied, offline, pending
    for (const live of ['applied', 'offline', 'pending']) {
      dom.node('sanction-reason').value = `Apply ${live}`;
      nextPost = async () => ({ code: 'ok', replayed: false, live, sanction: makeSanction(10, 'alice', 'mute') });
      dom.node('sanction-form').dispatch('submit');
      await flush();
      const msg = dom.node('sanction-message').textContent;
      assert.match(msg, lang === 'en' ? /Durable record:/ : /Registro permanente:/);
      assert.match(msg, lang === 'en' ? /Live notification:/ : /Notificação ao vivo:/);
      if (live === 'pending') {
        // Resolve live_pending cleanly before next case
        nextPost = async () => ({ code: 'ok', replayed: true, live: 'applied', sanction: makeSanction(10, 'alice', 'mute') });
        dom.node('sanction-retry').dispatch('click');
        await flush();
      }
    }

    // Overlapping restrictions: two active mutes (#11 and #12); revoking #11 leaves #12 active in authoritative view
    const mute11 = makeSanction(11, 'alice', 'mute', { reason: 'Spam 1' });
    const mute12 = makeSanction(12, 'alice', 'mute', { reason: 'Spam 2' });
    for (const [live, replayed] of [['applied', false], ['offline', false], ['pending', false], ['applied', true]]) {
      currentView = makeSanctionsView('alice', [mute11, mute12]);
      panel.refresh();
      await flush();
      const revokeBtn = dom.document.querySelectorAll('.sanction-revoke')[1];
      nextPost = async () => {
        currentView = makeSanctionsView('alice', [
          { ...mute11, active: false, revokedAt: '2026-12-16T01:10:00Z', revokedBy: 'gm1', revokeReason: 'Verified staff reason' },
          mute12,
        ]);
        return { code: 'ok', replayed, live, sanction: { ...mute11, active: false, revokedAt: '2026-12-16T01:10:00Z' } };
      };
      revokeBtn.dispatch('click');
      await flush();
      const msg = dom.node('sanction-message').textContent;
      assert.match(msg, lang === 'en' ? /Durable record:/ : /Registro permanente:/);
      assert.match(msg, lang === 'en' ? /Live notification:/ : /Notificação ao vivo:/);
      // Must NEVER claim removed sanction applies at next login
      assert.doesNotMatch(msg, /the sanction applies at its next login|the stored sanction still applies|sanção salva (entra em vigor|continua valendo)/i);
      // Must avoid claiming all restrictions are cleared when the loaded view still reports mute active (#12)
      assert.doesNotMatch(msg, /no restrictions remain|account is unmuted|sem restrições/i);
      assert.match(dom.node('sanction-status').textContent, lang === 'en' ? /Active mutes: 1/ : /Silenciamentos ativos: 1/);
      if (replayed) {
        assert.match(msg, lang === 'en' ? /already revoked/ : /já estava revogado/);
      }
      if (live === 'pending') {
        assert.equal(dom.node('sanction-retry').hidden, false);
        nextPost = async () => ({ code: 'ok', replayed: true, live: 'applied', sanction: { ...mute11, active: false } });
        dom.node('sanction-retry').dispatch('click');
        await flush();
      }
    }
  }
});

test('L14 operations WEB-53 sanctions explicit recovery for apply and revoke, replay, concurrent updates, selection change and expired session', async () => {
  const dom = createDom('en');
  dom.node('sanction-duration').selectedOptions = [{ textContent: '1 hour' }];

  const calls = [];
  const mod = loadModule(sources.sanctions, dom);
  const panel = mod.exports.setupSanctions(async (path, method = 'GET', body) => {
    const d = deferred();
    calls.push({ path, method, body, d });
    return d.promise;
  }, err => (err instanceof Error ? err.message : 'Request failed'));

  // 1. Apply returns live: 'pending' -> recovery resubmits exact requestId without creating a new restriction
  panel.open('alice');
  calls.shift().d.resolve(makeSanctionsView('alice', []));
  await flush();

  dom.node('sanction-kind').value = 'ban';
  dom.node('sanction-duration').value = '60';
  dom.node('sanction-reason').value = 'Ban for cheat';
  dom.node('sanction-form').dispatch('submit');
  const applyCall1 = calls.shift();
  const reqId = applyCall1.body.requestId;
  applyCall1.d.resolve({ code: 'ok', replayed: false, live: 'pending', sanction: makeSanction(20, 'alice', 'ban') });
  await flush();
  // Post-apply reload arrives with concurrent update -> must NOT drop recovery button or WEB-52 message
  calls.shift().d.resolve(makeSanctionsView('alice', [makeSanction(20, 'alice', 'ban'), makeSanction(21, 'alice', 'mute')]));
  await flush();
  assert.equal(dom.node('sanction-retry').hidden, false);
  assert.equal(dom.node('sanction-retry').disabled, false);
  assert.equal(dom.node('sanction-submit').disabled, true);

  // Click recovery -> sends exact same requestId to /sanctions; definitive live result stops recovery
  dom.node('sanction-retry').dispatch('click');
  const applyCall2 = calls.shift();
  assert.equal(applyCall2.path, '/staff/accounts/alice/sanctions');
  assert.equal(applyCall2.body.requestId, reqId);
  applyCall2.d.resolve({ code: 'ok', replayed: true, live: 'applied', sanction: makeSanction(20, 'alice', 'ban') });
  await flush();
  calls.shift().d.resolve(makeSanctionsView('alice', [makeSanction(20, 'alice', 'ban'), makeSanction(21, 'alice', 'mute')]));
  await flush();
  assert.equal(dom.node('sanction-retry').hidden, true);
  assert.match(dom.node('sanction-message').textContent, /already saved.*no duplicate record created/i);
  assert.match(dom.node('sanction-message').textContent, /online sessions were updated immediately/i);

  // 2. Revoke returns live: 'pending' -> recovery resubmits exact revocation target without a second durable change
  const revokeBtn = dom.document.querySelectorAll('.sanction-revoke')[1];
  revokeBtn.dispatch('click');
  const revokeCall1 = calls.shift();
  assert.equal(revokeCall1.path, '/staff/accounts/alice/sanctions/20/revoke');
  revokeCall1.d.resolve({ code: 'ok', replayed: false, live: 'pending', sanction: makeSanction(20, 'alice', 'ban', { active: false, revokedAt: '2026-12-16T01:20:00Z' }) });
  await flush();
  calls.shift().d.resolve(makeSanctionsView('alice', [makeSanction(20, 'alice', 'ban', { active: false, revokedAt: '2026-12-16T01:20:00Z', revokedBy: 'gm1' }), makeSanction(21, 'alice', 'mute')]));
  await flush();
  assert.equal(dom.node('sanction-retry').hidden, false);

  dom.node('sanction-retry').dispatch('click');
  const revokeCall2 = calls.shift();
  assert.equal(revokeCall2.path, '/staff/accounts/alice/sanctions/20/revoke');
  assert.equal(revokeCall2.body.kind, 'ban');
  assert.equal(revokeCall2.body.account, 'alice');
  revokeCall2.d.resolve({ code: 'ok', replayed: true, live: 'offline', sanction: makeSanction(20, 'alice', 'ban', { active: false, revokedAt: '2026-12-16T01:20:00Z' }) });
  await flush();
  calls.shift().d.resolve(makeSanctionsView('alice', [makeSanction(21, 'alice', 'mute')]));
  await flush();
  assert.equal(dom.node('sanction-retry').hidden, true);
  assert.match(dom.node('sanction-message').textContent, /already revoked.*no second durable change/i);
  assert.match(dom.node('sanction-message').textContent, /will not take effect at next login/i);

  // 3. Identity change stops live_pending recovery
  const muteRevokeBtn = dom.document.querySelectorAll('.sanction-revoke')[0];
  muteRevokeBtn.dispatch('click');
  calls.shift().d.resolve({ code: 'ok', replayed: false, live: 'pending', sanction: makeSanction(21, 'alice', 'mute', { active: false }) });
  await flush();
  calls.shift().d.resolve(makeSanctionsView('alice', []));
  await flush();
  assert.equal(dom.node('sanction-retry').hidden, false);
  panel.open('bob');
  assert.equal(dom.node('sanction-retry').hidden, true);
  calls.shift().d.resolve(makeSanctionsView('bob', [makeSanction(30, 'bob', 'mute')]));
  await flush();

  // 4. Expired operator session (reset) stops recovery and discards in-flight recovery response
  dom.document.querySelectorAll('.sanction-revoke')[0].dispatch('click');
  const bobRevoke1 = calls.shift();
  bobRevoke1.d.resolve({ code: 'ok', replayed: false, live: 'pending', sanction: makeSanction(30, 'bob', 'mute', { active: false }) });
  await flush();
  calls.shift().d.resolve(makeSanctionsView('bob', []));
  await flush();
  dom.node('sanction-retry').dispatch('click');
  const bobRetry = calls.shift();
  panel.reset();
  assert.equal(dom.node('sanction-retry').hidden, true);
  bobRetry.d.resolve({ code: 'ok', replayed: true, live: 'applied', sanction: makeSanction(30, 'bob', 'mute', { active: false }) });
  await flush();
  assert.equal(dom.node('sanction-message').textContent, '');
  assert.equal(calls.length, 0);
});

test('L14 operations WEB-56 notice cancellation binding, combined receipt/view validation, refresh gate and replacement session', async () => {
  const dom = createDom('en');
  const calls = [];
  const mod = loadModule(sources.staffNotices, dom);
  const panel = mod.exports.setupStaffNotices(async (path, method = 'GET', body) => {
    const d = deferred();
    calls.push({ path, method, body, d });
    return d.promise;
  }, err => (err instanceof Error ? err.message : 'Request failed'));

  const n1 = makeScheduledNotice(1, 'Event alpha');
  const n2 = makeScheduledNotice(2, 'Event beta');

  // Load initial schedule with two notices
  panel.refresh();
  calls.shift().d.resolve(makeNoticesView([n1, n2]));
  await flush();
  assert.equal(dom.document.querySelectorAll('.notice-cancel').length, 2);

  // 1. Never infer cancellation from code 'ok' alone (missing/invalid view OR view still containing cancelled ID)
  dom.document.querySelectorAll('.notice-cancel')[0].dispatch('click');
  const badViewCall = calls.shift();
  badViewCall.d.resolve({ operationId: badViewCall.body.operationId, code: 'ok', replayed: false, delivered: 0, view: makeNoticesView([n1, n2]) });
  await flush();
  // Previous view stays unconfirmed, all cancel buttons disabled until refresh
  assert.match(JSON.stringify(rowTexts(dom.node('notice-rows'))), /Event alpha/);
  assert.equal(dom.document.querySelectorAll('.notice-cancel').every(b => b.disabled), true);
  // Attempting fresh cancel while refresh gate is active sends nothing
  dom.document.querySelectorAll('.notice-cancel')[0].dispatch('click');
  assert.equal(calls.length, 0);

  // Schedule refresh clears gate and re-enables cancel buttons
  dom.node('notice-refresh').dispatch('click');
  calls.shift().d.resolve(makeNoticesView([n1, n2]));
  await flush();
  assert.equal(dom.document.querySelectorAll('.notice-cancel').every(b => !b.disabled), true);

  // 2. Unrelated result (mismatched operationId) leaves previous view unconfirmed and requires refresh
  dom.document.querySelectorAll('.notice-cancel')[0].dispatch('click');
  const mismatchCall = calls.shift();
  mismatchCall.d.resolve({ operationId: 'unrelated-operation-id', code: 'ok', replayed: false, delivered: 0, view: makeNoticesView([n2]) });
  await flush();
  assert.match(JSON.stringify(rowTexts(dom.node('notice-rows'))), /Event alpha/);
  assert.equal(dom.document.querySelectorAll('.notice-cancel').every(b => b.disabled), true);

  dom.node('notice-refresh').dispatch('click');
  calls.shift().d.resolve(makeNoticesView([n1, n2]));
  await flush();

  // 3. Missing result (network error): older refresh started BEFORE uncertainty cannot clear the gate
  dom.node('notice-refresh').dispatch('click');
  const oldRefresh = calls.shift();
  dom.document.querySelectorAll('.notice-cancel')[0].dispatch('click');
  const missingCall = calls.shift();
  missingCall.d.reject(new Error('connection reset'));
  await flush();
  assert.equal(dom.document.querySelectorAll('.notice-cancel').every(b => b.disabled), true);
  oldRefresh.d.resolve(makeNoticesView([n1, n2]));
  await flush();
  assert.equal(dom.document.querySelectorAll('.notice-cancel').every(b => b.disabled), true);

  // Fresh refresh after uncertainty unlocks cancellation
  dom.node('notice-refresh').dispatch('click');
  calls.shift().d.resolve(makeNoticesView([n1, n2]));
  await flush();
  assert.equal(dom.document.querySelectorAll('.notice-cancel').every(b => !b.disabled), true);

  // 4. Valid cancellation (matching operationId, ok, valid view without cancelled ID) updates view and keeps remaining enabled
  dom.document.querySelectorAll('.notice-cancel')[0].dispatch('click');
  const validCall = calls.shift();
  assert.equal(validCall.path, '/staff/notices/1/cancel');
  validCall.d.resolve({ operationId: validCall.body.operationId, code: 'ok', replayed: false, delivered: 0, view: makeNoticesView([n2]) });
  await flush();
  assert.doesNotMatch(JSON.stringify(rowTexts(dom.node('notice-rows'))), /Event alpha/);
  assert.match(JSON.stringify(rowTexts(dom.node('notice-rows'))), /Event beta/);
  assert.equal(dom.document.querySelectorAll('.notice-cancel').length, 1);
  assert.equal(dom.document.querySelectorAll('.notice-cancel')[0].disabled, false);

  // 5. Replacement session ignores late cancellation result from old session
  dom.document.querySelectorAll('.notice-cancel')[0].dispatch('click');
  const oldSessionCancel = calls.shift();
  panel.reset();
  panel.refresh();
  const newSessionRead = calls.shift();
  newSessionRead.d.resolve(makeNoticesView([makeScheduledNotice(5, 'New session notice')]));
  await flush();
  oldSessionCancel.d.resolve({ operationId: oldSessionCancel.body.operationId, code: 'ok', replayed: false, delivered: 0, view: makeNoticesView([]) });
  await flush();
  assert.match(JSON.stringify(rowTexts(dom.node('notice-rows'))), /New session notice/);
  assert.equal(dom.document.querySelectorAll('.notice-cancel')[0].disabled, false);
});

test('L14 revision WEB-38 initial controls, player draft, choice, late timeout, manual reconciliation and next target', async () => {
  const dom = createDom('en');
  let confirmReply = false;
  const posts = [];
  const mod = loadModule(sources.staffNotices, dom, { confirm: () => confirmReply });
  const panel = mod.exports.setupStaffNotices(async (path, method = 'GET', body) => {
    const d = deferred();
    posts.push({ path, method, body, d });
    return d.promise;
  }, () => 'Request failed');

  // Setup initializes controls consistently with disabled markup before any interaction
  assert.equal(dom.node('player-message-settings').disabled, true);
  assert.equal(dom.node('player-message-submit').disabled, true);
  assert.equal(dom.node('player-message-reconcile').hidden, true);
  assert.equal(dom.node('player-message-reconcile').disabled, true);
  assert.equal(dom.node('notice-retry').hidden, true);
  assert.equal(dom.node('notice-retry').disabled, true);

  const alice = makePlayer({ uid: 'uid-alice', name: 'AliceHero', account: 'alice', sessionId: 101 });
  const bob = makePlayer({ uid: 'uid-bob', name: 'BobHero', account: 'bob', sessionId: 303 });

  // Bind alice, type draft, decline switch and reject invalid epoch without losing target or draft
  assert.equal(panel.selectPlayer(alice, VALID_EPOCH), true);
  assert.equal(dom.node('player-message-submit').disabled, false);
  dom.node('player-message-text').value = 'Stay outside the arena';
  dom.node('player-message-text').dispatch('input');
  dom.node('player-message-text').dispatch('change');

  confirmReply = false;
  const confirmsBefore = mod.confirms.length;
  assert.equal(panel.selectPlayer(bob, VALID_EPOCH), false);
  assert.equal(mod.confirms.length, confirmsBefore + 1);
  assert.equal(panel.selectPlayer(bob, 'bad-epoch'), false);
  assert.equal(mod.confirms.length, confirmsBefore + 1);
  assert.match(dom.node('player-message-target').textContent, /alice · session 101/);
  assert.equal(dom.node('player-message-text').value, 'Stay outside the arena');

  // Submit to alice, block switch while in flight, then suffer late timeout
  dom.node('player-message-form').dispatch('submit');
  assert.equal(posts.length, 1);
  const op1 = posts[0].body.operationId;
  confirmReply = true;
  assert.equal(panel.selectPlayer(bob, VALID_EPOCH), false);
  assert.equal(posts.length, 1);

  posts[0].d.reject(new Error('timeout'));
  await flush();
  assert.equal(posts.length, 1);
  assert.match(dom.node('player-message-target').textContent, /alice · session 101/);
  assert.equal(dom.node('player-message-text').value, 'Stay outside the arena');
  assert.match(dom.node('player-message-status').textContent, new RegExp(op1));
  assert.equal(dom.node('player-message-settings').disabled, true);
  assert.equal(dom.node('player-message-submit').disabled, true);
  assert.equal(dom.node('player-message-reconcile').hidden, false);
  assert.equal(dom.node('player-message-reconcile').disabled, false);

  // Declining manual reconciliation preserves target, draft and unresolved pointer
  confirmReply = false;
  dom.node('player-message-reconcile').dispatch('click');
  assert.match(dom.node('player-message-target').textContent, /alice · session 101/);
  assert.equal(dom.node('player-message-text').value, 'Stay outside the arena');
  assert.match(dom.node('player-message-status').textContent, new RegExp(op1));
  assert.equal(dom.node('player-message-reconcile').hidden, false);
  assert.equal(dom.node('player-message-submit').disabled, true);

  // Confirming manual reconciliation clears unresolved pointer and draft, keeps alice ready, does not resend
  confirmReply = true;
  dom.node('player-message-reconcile').dispatch('click');
  assert.equal(posts.length, 1);
  assert.equal(dom.node('player-message-reconcile').hidden, true);
  assert.equal(dom.node('player-message-reconcile').disabled, true);
  assert.equal(dom.node('player-message-text').value, '');
  assert.equal(dom.node('player-message-status').textContent, '');
  assert.match(dom.node('player-message-target').textContent, /alice · session 101/);
  assert.equal(dom.node('player-message-settings').disabled, false);
  assert.equal(dom.node('player-message-submit').disabled, false);

  // Switch cleanly to next target bob without extra confirm and deliver fresh message
  const confirmsBeforeNext = mod.confirms.length;
  assert.equal(panel.selectPlayer(bob, VALID_EPOCH), true);
  assert.equal(mod.confirms.length, confirmsBeforeNext);
  assert.match(dom.node('player-message-target').textContent, /bob · session 303/);
  dom.node('player-message-text').value = 'Move to Armia';
  dom.node('player-message-text').dispatch('input');
  dom.node('player-message-form').dispatch('submit');
  assert.equal(posts.length, 2);
  assert.equal(posts[1].body.account, 'bob');
  assert.notEqual(posts[1].body.operationId, op1);
  posts[1].d.resolve({ operationId: posts[1].body.operationId, code: 'ok', replayed: false });
  await flush();
  assert.equal(dom.node('player-message-text').value, '');
  assert.equal(dom.node('player-message-reconcile').hidden, true);
  assert.equal(dom.node('player-message-submit').disabled, false);

  // Late timeout from previous session after reset cannot corrupt next session target, draft or unresolved pointer
  dom.node('player-message-text').value = 'Old session message';
  dom.node('player-message-form').dispatch('submit');
  const oldSessionPost = posts[2];
  panel.reset();
  assert.equal(panel.selectPlayer(alice, VALID_EPOCH), true);
  dom.node('player-message-text').value = 'Fresh session draft';
  dom.node('player-message-text').dispatch('input');
  oldSessionPost.d.reject(new Error('late timeout'));
  await flush();
  assert.match(dom.node('player-message-target').textContent, /alice · session 101/);
  assert.equal(dom.node('player-message-text').value, 'Fresh session draft');
  assert.equal(dom.node('player-message-status').textContent, '');
  assert.equal(dom.node('player-message-reconcile').hidden, true);
  assert.equal(dom.node('player-message-submit').disabled, false);
});

test('L14 revision notice send and cancel cross-form overlap, retry serialization, refresh and draft protections', async () => {
  const dom = createDom('en');
  dom.node('notice-delay').value = '5';
  dom.node('notice-count').value = '2';
  dom.node('notice-every').value = '15';
  const calls = [];
  const mod = loadModule(sources.staffNotices, dom);
  const panel = mod.exports.setupStaffNotices(async (path, method = 'GET', body) => {
    const d = deferred();
    calls.push({ path, method, body, d });
    return d.promise;
  }, err => (err instanceof Error ? err.message : 'Request failed'));

  const n1 = makeScheduledNotice(1, 'Notice alpha');
  const n2 = makeScheduledNotice(2, 'Notice beta');
  panel.refresh();
  calls.shift().d.resolve(makeNoticesView([n1, n2]));
  await flush();
  assert.equal(dom.document.querySelectorAll('.notice-cancel').length, 2);

  // 1. In-flight notice send blocks cancel while keeping independent refresh intact
  dom.node('notice-message').value = 'Scheduled event';
  dom.node('notice-form').dispatch('submit');
  const send1 = calls.shift();
  assert.equal(send1.path, '/staff/notices');
  assert.equal(dom.node('notice-submit').disabled, true);
  assert.equal(dom.document.querySelectorAll('.notice-cancel').every(b => b.disabled), true);
  dom.document.querySelectorAll('.notice-cancel')[0].dispatch('click');
  assert.equal(calls.length, 0);

  dom.node('notice-refresh').dispatch('click');
  const read1 = calls.shift();
  assert.equal(read1.method, 'GET');
  read1.d.resolve(makeNoticesView([n1, n2]));
  await flush();
  assert.equal(dom.node('notice-submit').disabled, true);
  assert.equal(dom.document.querySelectorAll('.notice-cancel').every(b => b.disabled), true);
  assert.match(dom.node('notice-message-status').textContent, /Waiting for server confirmation/);

  // 2. Failed send -> edited draft + pending retry preserved; in-flight cancel blocks retry and new submit
  send1.d.reject(new Error('timeout'));
  await flush();
  assert.equal(dom.node('notice-retry').hidden, false);
  assert.equal(dom.node('notice-retry').disabled, false);
  assert.equal(dom.document.querySelectorAll('.notice-cancel').every(b => !b.disabled), true);

  dom.node('notice-message').value = 'Edited next notice';
  dom.node('notice-message').dispatch('input');
  dom.node('notice-delay').value = '10';
  dom.node('notice-delay').dispatch('input');
  dom.node('notice-every').value = '20';
  dom.node('notice-every').dispatch('change');

  dom.document.querySelectorAll('.notice-cancel')[0].dispatch('click');
  const cancel1 = calls.shift();
  assert.equal(cancel1.path, '/staff/notices/1/cancel');
  assert.equal(dom.node('notice-retry').disabled, true);
  assert.equal(dom.node('notice-submit').disabled, true);
  assert.equal(dom.document.querySelectorAll('.notice-cancel').every(b => b.disabled), true);

  const confirmsBefore = mod.confirms.length;
  dom.node('notice-retry').dispatch('click');
  dom.node('notice-form').dispatch('submit');
  assert.equal(calls.length, 0);
  assert.equal(mod.confirms.length, confirmsBefore);

  cancel1.d.resolve({ operationId: cancel1.body.operationId, code: 'ok', replayed: false, delivered: 0, view: makeNoticesView([n2]) });
  await flush();
  assert.equal(dom.node('notice-retry').hidden, false);
  assert.equal(dom.node('notice-retry').disabled, false);
  assert.equal(dom.node('notice-submit').disabled, true);
  assert.equal(dom.document.querySelectorAll('.notice-cancel').length, 1);
  assert.equal(dom.document.querySelectorAll('.notice-cancel')[0].disabled, false);

  // 3. In-flight retry blocks cancel, then recovers receipt without wiping edited draft
  dom.node('notice-retry').dispatch('click');
  const retry1 = calls.shift();
  assert.equal(retry1.path, '/staff/notices');
  assert.equal(retry1.body.operationId, send1.body.operationId);
  assert.equal(retry1.body.message, 'Scheduled event');
  assert.equal(dom.document.querySelectorAll('.notice-cancel')[0].disabled, true);
  dom.document.querySelectorAll('.notice-cancel')[0].dispatch('click');
  assert.equal(calls.length, 0);

  const n3 = makeScheduledNotice(3, 'Scheduled event');
  retry1.d.resolve({ operationId: send1.body.operationId, code: 'ok', replayed: true, delivered: 0, view: makeNoticesView([n2, n3]) });
  await flush();
  assert.equal(dom.node('notice-retry').hidden, true);
  assert.equal(dom.node('notice-submit').disabled, false);
  assert.equal(dom.document.querySelectorAll('.notice-cancel').length, 2);
  assert.equal(dom.document.querySelectorAll('.notice-cancel').every(b => !b.disabled), true);
  assert.equal(dom.node('notice-message').value, 'Edited next notice');
  assert.equal(dom.node('notice-delay').value, '10');
  assert.equal(dom.node('notice-every').value, '20');
  assert.match(dom.node('notice-message-status').textContent, /Receipt recovered/);

  // 4. In-flight cancel when idle blocks fresh notice submit without prompting confirm
  dom.document.querySelectorAll('.notice-cancel')[0].dispatch('click');
  const cancel2 = calls.shift();
  assert.equal(dom.node('notice-submit').disabled, true);
  const confirmsBeforeIdle = mod.confirms.length;
  dom.node('notice-form').dispatch('submit');
  assert.equal(calls.length, 0);
  assert.equal(mod.confirms.length, confirmsBeforeIdle);
  cancel2.d.resolve({ operationId: cancel2.body.operationId, code: 'ok', replayed: false, delivered: 0, view: makeNoticesView([n3]) });
  await flush();
  assert.equal(dom.node('notice-submit').disabled, false);
});

test('L14 revision WEB-52/53 sanctions setup controls, definite rejections with empty live, mismatched removal and live pending recovery', async () => {
  const dom = createDom('en');
  dom.node('sanction-kind').value = 'ban';
  dom.node('sanction-duration').value = '60';
  dom.node('sanction-duration').selectedOptions = [{ textContent: '1 hour' }];

  const calls = [];
  const mod = loadModule(sources.sanctions, dom);
  const panel = mod.exports.setupSanctions(async (path, method = 'GET', body) => {
    const d = deferred();
    calls.push({ path, method, body, d });
    return d.promise;
  }, err => (err instanceof Error ? err.message : 'Request failed'));

  // Setup initializes controls consistently with disabled markup
  assert.equal(dom.node('sanction-settings').disabled, true);
  assert.equal(dom.node('sanction-submit').disabled, true);
  assert.equal(dom.node('sanction-retry').hidden, true);
  assert.equal(dom.node('sanction-retry').disabled, true);

  const zeroSanction = {
    id: 0,
    account: '',
    kind: '',
    reason: '',
    actor: '',
    durationMinutes: 0,
    createdAt: '0001-01-01T00:00:00Z',
    expiresAt: null,
    revokedAt: null,
    revokedBy: '',
    revokeReason: '',
    active: false,
  };
  const mute11 = makeSanction(11, 'alice', 'mute', { reason: 'Spam 1' });
  const mute12 = makeSanction(12, 'alice', 'mute', { reason: 'Spam 2' });

  panel.open('alice');
  calls.shift().d.resolve(makeSanctionsView('alice', [mute11, mute12]));
  await flush();

  // 1. Definite non-ok HTTP 200 with empty live ('') releases retry instead of trapping operator
  dom.node('sanction-kind').value = 'ban';
  dom.node('sanction-duration').value = '60';
  dom.node('sanction-reason').value = 'Conflict check';
  dom.node('sanction-form').dispatch('submit');
  const conflictPost = calls.shift();
  conflictPost.d.resolve({ code: 'operation_conflict', replayed: false, live: '', sanction: zeroSanction });
  await flush();
  assert.equal(dom.node('sanction-retry').hidden, true);
  assert.equal(dom.node('sanction-retry').disabled, true);
  assert.equal(panel.unresolvedAccount(), undefined);
  assert.match(dom.node('sanction-message').textContent, /already used for a different sanction/i);
  calls.shift().d.resolve(makeSanctionsView('alice', [mute11, mute12]));
  await flush();

  dom.document.querySelectorAll('.sanction-revoke')[0].dispatch('click');
  const unknownRevoke = calls.shift();
  unknownRevoke.d.resolve({ code: 'unknown_sanction', replayed: false, live: '', sanction: zeroSanction });
  await flush();
  assert.equal(dom.node('sanction-retry').hidden, true);
  assert.equal(dom.node('sanction-retry').disabled, true);
  assert.equal(panel.unresolvedAccount(), undefined);
  assert.match(dom.node('sanction-message').textContent, /no longer exists/i);
  calls.shift().d.resolve(makeSanctionsView('alice', [mute11, mute12]));
  await flush();

  // 2. On ok, require non-empty live, matching account, kind and positive safe ID before confirming/releasing
  dom.node('sanction-kind').value = 'ban';
  dom.node('sanction-duration').value = '60';
  dom.node('sanction-reason').value = 'Strict receipt check';
  dom.node('sanction-form').dispatch('submit');
  const applyPost = calls.shift();
  const reqId = applyPost.body.requestId;

  const badApplyReceipts = [
    { code: 'ok', replayed: false, live: '', sanction: makeSanction(41, 'alice', 'ban') },
    { code: 'ok', replayed: false, live: 'applied', sanction: makeSanction(41, 'bob', 'ban') },
    { code: 'ok', replayed: false, live: 'applied', sanction: makeSanction(41, 'alice', 'mute') },
    { code: 'ok', replayed: false, live: 'applied', sanction: makeSanction(0, 'alice', 'ban') },
    { code: 'ok', replayed: false, live: 'applied', sanction: makeSanction(Number.MAX_SAFE_INTEGER + 1, 'alice', 'ban') },
  ];
  applyPost.d.resolve(badApplyReceipts[0]);
  await flush();
  assert.equal(dom.node('sanction-retry').hidden, false);
  assert.equal(panel.unresolvedAccount(), 'alice');
  assert.equal(dom.node('sanction-reason').value, 'Strict receipt check');
  assert.match(dom.node('sanction-message').textContent, /Outcome not confirmed/);
  assert.equal(calls.length, 0);

  for (const receipt of badApplyReceipts.slice(1)) {
    dom.node('sanction-retry').dispatch('click');
    const retryPost = calls.shift();
    assert.equal(retryPost.body.requestId, reqId);
    retryPost.d.resolve(receipt);
    await flush();
    assert.equal(dom.node('sanction-retry').hidden, false);
    assert.equal(panel.unresolvedAccount(), 'alice');
    assert.equal(dom.node('sanction-reason').value, 'Strict receipt check');
    assert.match(dom.node('sanction-message').textContent, /Outcome not confirmed/);
    assert.equal(calls.length, 0);
  }

  // Valid apply with live: 'pending' confirms durable save and retains live_pending recovery
  dom.node('sanction-retry').dispatch('click');
  const livePendingApply = calls.shift();
  assert.equal(livePendingApply.body.requestId, reqId);
  livePendingApply.d.resolve({ code: 'ok', replayed: false, live: 'pending', sanction: makeSanction(41, 'alice', 'ban') });
  await flush();
  assert.equal(dom.node('sanction-reason').value, '');
  assert.equal(dom.node('sanction-retry').hidden, false);
  assert.equal(dom.node('sanction-retry').disabled, false);
  assert.equal(panel.unresolvedAccount(), undefined);
  calls.shift().d.resolve(makeSanctionsView('alice', [makeSanction(41, 'alice', 'ban'), mute11, mute12]));
  await flush();

  dom.node('sanction-retry').dispatch('click');
  const liveAppliedRetry = calls.shift();
  assert.equal(liveAppliedRetry.body.requestId, reqId);
  liveAppliedRetry.d.resolve({ code: 'ok', replayed: true, live: 'applied', sanction: makeSanction(41, 'alice', 'ban') });
  await flush();
  assert.equal(dom.node('sanction-retry').hidden, true);
  assert.equal(panel.unresolvedAccount(), undefined);
  calls.shift().d.resolve(makeSanctionsView('alice', [mute11, mute12]));
  await flush();

  // 3. Mismatched removal ID must not confirm or release until exact revoked ID is returned
  dom.document.querySelectorAll('.sanction-revoke')[1].dispatch('click');
  const badRevoke = calls.shift();
  assert.equal(badRevoke.path, '/staff/accounts/alice/sanctions/11/revoke');
  badRevoke.d.resolve({
    code: 'ok',
    replayed: false,
    live: 'applied',
    sanction: makeSanction(12, 'alice', 'mute', { active: false, revokedAt: '2026-12-16T01:30:00Z' }),
  });
  await flush();
  assert.equal(dom.node('sanction-retry').hidden, false);
  assert.equal(dom.node('sanction-retry').disabled, false);
  assert.equal(panel.unresolvedAccount(), 'alice');
  assert.match(dom.node('sanction-message').textContent, /Revocation not confirmed for sanction #11/);
  assert.equal(calls.length, 0);
  assert.equal(panel.open('bob'), false);

  dom.node('sanction-retry').dispatch('click');
  const goodRevoke = calls.shift();
  assert.equal(goodRevoke.path, '/staff/accounts/alice/sanctions/11/revoke');
  goodRevoke.d.resolve({
    code: 'ok',
    replayed: false,
    live: 'applied',
    sanction: makeSanction(11, 'alice', 'mute', { active: false, revokedAt: '2026-12-16T01:31:00Z' }),
  });
  await flush();
  assert.equal(dom.node('sanction-retry').hidden, true);
  assert.equal(panel.unresolvedAccount(), undefined);
  assert.match(dom.node('sanction-message').textContent, /Mute #11 revoked in PostgreSQL/);
  calls.shift().d.resolve(makeSanctionsView('alice', [mute12]));
  await flush();
  assert.equal(panel.open('bob'), true);
});

for (const lang of ['en', 'pt-BR']) {
  test(`WEB-52 pending revocation keeps history separate from older active bans (${lang})`, async () => {
    const dom = createDom(lang);
    const mod = loadModule(sources.sanctions, dom);
    const mute = makeSanction(88, 'alice', 'mute', { durationMinutes: 120, expiresAt: '2026-12-16T02:00:00Z' });
    const ban = makeSanction(1, 'alice', 'ban', { durationMinutes: 0, expiresAt: null });
    const revoked = { ...mute, active: false, revokedAt: '2026-12-16T01:10:00Z', revokedBy: 'gm1' };
    let writes = 0;
    const panel = mod.exports.setupSanctions(async (_path, method = 'GET') => {
      if (method === 'POST') {
        writes++;
        return { code: 'ok', replayed: writes > 1, live: 'pending', sanction: revoked };
      }
      const recent = Array.from({ length: 49 }, (_, i) => makeSanction(87 - i, 'alice', 'mute', { active: false }));
      return { ...makeSanctionsView('alice', [writes ? revoked : mute, ...recent]),
        asOf: writes ? '2026-12-16T01:11:00Z' : '2026-12-16T01:00:00Z',
        active: writes ? [ban] : [mute, ban], activeBans: 1 };
    }, String);
    panel.open('alice');
    await flush();
    dom.document.querySelectorAll('.sanction-revoke')[0].dispatch('click');
    for (const expected of [1, 2]) {
      await flush();
      assert.equal(writes, expected);
      const message = dom.node('sanction-message').textContent;
      assert.match(message, /#88/);
      assert.match(message, lang === 'en' ? /remains in the history.*will not apply/ : /permanece no histórico.*não valerá/);
      assert.doesNotMatch(message, /removed from storage|removido do banco/i);
      assert.match(dom.node('sanction-status').textContent, lang === 'en'
        ? /Active bans: 1 · Active mutes: 0/ : /Banimentos ativos: 1 · Silenciamentos ativos: 0/);
      assert.equal(dom.document.querySelectorAll('.sanction-revoke').length, 1);
      if (expected === 1) dom.node('sanction-retry').dispatch('click');
    }
  });
}

test('WEB-51 active pages keep older restrictions actionable beyond expired history', async () => {
  for (const lang of ['en', 'pt-BR']) {
    const dom = createDom(lang);
    const mod = loadModule(sources.sanctions, dom);
    const history = Array.from({ length: 50 }, (_, i) => makeSanction(101 - i, 'alice', 'ban', { active: false }));
    const active = Array.from({ length: 51 }, (_, i) => makeSanction(51 - i, 'alice', 'mute'));
    const calls = [];
    mod.exports.setupSanctions(async path => {
      calls.push(path);
      const page = { ...makeSanctionsView('alice', history), activeMutes: 51 };
      if (path.endsWith('?activeBefore=2')) return { ...page, active: active.slice(50) };
      return { ...page, active: active.slice(0, 50), nextActiveBefore: 2 };
    }, String);
    dom.node('sanction-account').value = 'alice';
    dom.node('sanction-lookup').dispatch('submit');
    await flush();
    assert.match(dom.node('sanction-status').textContent, lang === 'en' ? /Active mutes: 51/ : /Silenciamentos ativos: 51/);
    const buttons = cls => dom.document.querySelectorAll(cls);
    assert.equal(buttons('.sanction-revoke').length, 50);
    const next = buttons('.sanction-page')[0];
    next.dispatch('click');
    next.dispatch('click');
    await flush();
    assert.deepEqual(calls, ['/staff/accounts/alice/sanctions', '/staff/accounts/alice/sanctions?activeBefore=2']);
    assert.equal(buttons('.sanction-revoke').length, 1);
    buttons('.sanction-page')[0].dispatch('click');
    await flush();
    assert.equal(buttons('.sanction-revoke').length, 50);
  }
});

test('WEB-51 an old page cannot revoke after refresh and an incomplete active view fails closed', async () => {
  const dom = createDom('en');
  const calls = [];
  const mod = loadModule(sources.sanctions, dom, { prompt: () => 'Appeal accepted' });
  let snapshot = makeSanctionsView('alice', [makeSanction(11, 'alice', 'ban'), makeSanction(52, 'alice', 'mute')]);
  const panel = mod.exports.setupSanctions(async path => {
    calls.push(path);
    return snapshot;
  }, () => 'Incomplete snapshot');
  panel.open('alice');
  await flush();
  const stale = dom.document.querySelectorAll('.sanction-revoke')[1];
  snapshot = makeSanctionsView('alice', [makeSanction(52, 'alice', 'mute')]);
  panel.refresh();
  await flush();
  stale.dispatch('click');
  assert.equal(calls.length, 2);
  delete snapshot.active;
  panel.refresh();
  await flush();
  assert.equal(dom.document.querySelectorAll('.sanction-revoke').length, 0);
  assert.equal(dom.node('sanction-status').textContent, 'Incomplete snapshot');
  assert.equal(dom.node('sanction-submit').disabled, true);
});

test('WEB-47 pages list credit IDs, isolate changed accounts and discard late reads', async () => {
  for (const lang of ['pt-BR', 'en']) {
    const dom = createDom(lang);
    const calls = [];
    const mod = loadModule(sources.premiumShop, dom);
    const panel = mod.exports.setupPremiumShop(async path => {
      const d = deferred();
      calls.push({ path, d });
      return d.promise;
    }, () => 'Unavailable');
    const lookup = name => {
      dom.node('donate-account').value = name;
      dom.node('donate-lookup').dispatch('submit');
    };
    const credits = Array.from({ length: 51 }, (_, i) => ({ id: 201 + i, amount: 3000, actor: 'operator', source: 'staff' }));
    const first = { ...makeDonateAccount('alice', 30, credits.slice(0, 50)), nextPending: 'alice.250' };
    const next = dom.node('donate-next');
    const start = dom.node('donate-first');
    const status = dom.node('donate-page-status');
    const list = dom.node('donate-pending');
    lookup('alice');
    calls.shift().d.resolve(first);
    await flush();
    assert.equal(start.hidden, true);
    assert.equal(next.hidden, false);
    assert.match(status.textContent, lang === 'en' ? /Partial list/ : /Lista parcial/);
    assert.match(list.textContent, lang === 'en' ? /#201 · \+3,000/ : /#201 · \+3\.000/);
    assert.match(list.textContent, /#250 /);
    next.dispatch('click');
    next.dispatch('click');
    assert.equal(calls.length, 1);
    assert.equal(calls[0].path, '/staff/accounts/alice/donate?pendingCursor=alice.250');
    calls.shift().d.resolve(makeDonateAccount('alice', 40, credits.slice(50)));
    await flush();
    assert.match(list.textContent, /^#251 /);
    assert.equal(next.hidden, true);
    assert.equal(start.hidden, false);
    assert.equal(dom.node('donate-balance').textContent, '40');
    start.dispatch('click');
    assert.equal(calls[0].path, '/staff/accounts/alice/donate');
    calls.shift().d.resolve(first);
    await flush();
    next.dispatch('click');
    const late = calls.shift();
    lookup('bob');
    assert.equal(next.hidden, true);
    assert.equal(list.textContent, '—');
    assert.equal(calls[0].path, '/staff/accounts/bob/donate');
    calls.shift().d.resolve(makeDonateAccount('bob', 80));
    await flush();
    late.d.resolve(makeDonateAccount('alice', 40, credits.slice(50)));
    await flush();
    assert.equal(dom.node('donate-name').textContent, 'bob');
    assert.equal(status.textContent, '');
    assert.doesNotMatch(list.textContent, /#251/);
    lookup('bob');
    calls.shift().d.resolve({ ...first, account: 'bob' });
    await flush();
    assert.equal(next.hidden, true);
    assert.equal(list.textContent, '—');
    panel.reset();
    assert.equal(start.hidden, true);
  }
});
