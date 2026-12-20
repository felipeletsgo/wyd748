import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import test from 'node:test';
import ts from 'typescript';

const sources = Object.fromEntries(['sanctions', 'staff-notices', 'maintenance', 'audit-log'].map(name => [name,
  ts.transpileModule(readFileSync(new URL(`../src/scripts/${name}.ts`, import.meta.url), 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  }).outputText,
]));
const setups = { sanctions: 'setupSanctions', 'staff-notices': 'setupStaffNotices', maintenance: 'setupMaintenance', 'audit-log': 'setupAuditLog' };
const flush = () => new Promise(resolve => setImmediate(resolve));

function node(id = '') {
  return { id, value: '', disabled: false, hidden: false, textContent: '', className: '', type: '', colSpan: 0, children: [],
    handlers: {}, attributes: {}, selectedOptions: [{ textContent: '1 hour' }],
    reportValidity: () => true, scrollIntoView() {}, focus() {}, setAttribute(name, value) { this.attributes[name] = value; },
    append(...items) { this.children.push(...items); }, replaceChildren(...items) { this.children = items; },
    addEventListener(event, fn) { this.handlers[event] = fn; } };
}

function fixture(name, defaults = {}) {
  const elements = new Map(), calls = [], confirmations = [], prompts = [];
  let respond = async () => ({});
  const element = id => {
    if (!elements.has(id)) { const created = node(id); created.value = defaults[id] ?? ''; elements.set(id, created); }
    return elements.get(id);
  };
  let uuid = 0;
  const context = { exports: {}, Object, Number, Math, JSON, URLSearchParams, Date, Error,
    document: { documentElement: { lang: defaults.locale ?? "en" }, getElementById: element, createElement: () => node(), querySelectorAll: () => [] },
    crypto: { randomUUID: () => `operation-${String(++uuid).padStart(10, '0')}` },
    window: { confirm: message => { confirmations.push(message); return true; }, prompt: message => { prompts.push(message); return 'appeal accepted'; } },
  };
  vm.runInNewContext(sources[name], context);
  const controller = context.exports[setups[name]](
    async (path, method, body) => { calls.push({ path, method, body }); return respond(path, method, body); },
    () => 'Request failed.');
  return { controller, element, calls, confirmations, prompts, context, respond: handler => { respond = handler; } };
}

const sanctionView = (sanctions = []) => ({ version: 1, asOf: '2026-10-21T15:00:00Z', account: 'player', sanctions,
    active: sanctions.filter(s => s.active),
    activeBans: sanctions.filter(s => s.active && s.kind === 'ban').length,
    activeMutes: sanctions.filter(s => s.active && s.kind === 'mute').length });

test('Sanctions submit the selected kind and duration and retry with the same request ID', async () => {
  const f = fixture('sanctions');
  f.respond(async () => sanctionView());
  f.controller.open('Player'); await flush();
  assert.equal(f.calls[0].path, '/staff/accounts/player/sanctions');
  assert.equal(f.element('sanction-submit').disabled, false);
  f.element('sanction-kind').value = 'ban';
  f.element('sanction-duration').value = '1440';
  f.element('sanction-reason').value = 'Botting in Dungeon';
  let fail = true;
  f.respond(async (_path, method, command) => {
    if (method === 'GET') return sanctionView([{ id: 3, account: 'player', kind: 'ban', reason: command?.reason ?? '', actor: 'operator', durationMinutes: 1440,
      createdAt: '2026-10-21T15:00:00Z', expiresAt: '2026-10-22T15:00:00Z', revokedAt: null, revokedBy: '', revokeReason: '', active: true }]);
    if (fail) { fail = false; throw new Error('network'); }
    return { code: 'ok', replayed: true, live: 'applied', sanction: { id: 3, account: 'player', kind: 'ban' } };
  });
  f.element('sanction-form').handlers.submit({ preventDefault() {} }); await flush();
  const first = f.calls[1].body;
  assert.deepEqual({ ...first }, { version: 1, requestId: first.requestId, account: 'player', kind: 'ban', durationMinutes: 1440, reason: 'Botting in Dungeon' });
  assert.match(f.confirmations[0], /disconnects the account now/);
  assert.match(f.element('sanction-message').textContent, /Outcome not confirmed/);
  assert.equal(f.element('sanction-retry').hidden, false);
  f.element('sanction-retry').handlers.click(); await flush(); await flush();
  assert.equal(f.calls[2].body.requestId, first.requestId);
  assert.match(f.element('sanction-message').textContent, /no duplicate record created.*online sessions were updated/);
  assert.equal(f.element('sanction-retry').hidden, true);
});

test('Sanctions refuse an invalid account and an empty reason', async () => {
  const f = fixture('sanctions', { 'sanction-account': 'bad name!', 'sanction-reason': '  ' });
  f.element('sanction-lookup').handlers.submit({ preventDefault() {} });
  assert.equal(f.calls.length, 0);
  f.respond(async () => sanctionView());
  f.controller.open('player'); await flush();
  f.element('sanction-form').handlers.submit({ preventDefault() {} });
  assert.equal(f.calls.length, 1);
  assert.match(f.element('sanction-message').textContent, /valid reason/);
});

test('Notices reject non-ASCII text and convert minutes to seconds', async () => {
  const f = fixture('staff-notices', { 'notice-message': 'Evento às 20h', 'notice-delay': '5', 'notice-count': '3', 'notice-every': '10' });
  f.element('notice-form').handlers.submit({ preventDefault() {} });
  assert.equal(f.calls.length, 0);
  assert.match(f.element('notice-message-status').textContent, /printable ASCII/);
  f.element('notice-message').value = 'Double EXP at 20:00!';
  f.respond(async (_path, _method, command) => ({ operationId: command.operationId, code: 'ok', replayed: false, delivered: 0,
    view: { version: 1, asOf: '2026-10-21T15:00:00Z', notices: [] } }));
  f.element('notice-form').handlers.submit({ preventDefault() {} }); await flush();
  assert.deepEqual({ ...f.calls[0].body }, { version: 1, operationId: f.calls[0].body.operationId, message: 'Double EXP at 20:00!', delaySeconds: 300, repeatCount: 3, repeatEverySeconds: 600 });
  assert.match(f.confirmations[0], /in 5 minutes, 3 times every 10 minutes/);
  assert.equal(f.element('notice-message').value, '');
  f.element('notice-message').value = 'Server event now!'; f.element('notice-delay').value = '0'; f.element('notice-count').value = '1';
  f.element('notice-form').handlers.submit({ preventDefault() {} }); await flush();
  assert.equal(f.calls[1].body.repeatEverySeconds, 0);
});

test('Player messages bind the observed session and epoch', async () => {
  const f = fixture('staff-notices', { 'player-message-text': 'Please contact staff.' });
  const player = { uid: 'char-1', name: 'Hero', account: 'Player', sessionId: 9 };
  f.controller.selectPlayer(player, 'z'.repeat(32));
  await f.element('player-message-form').handlers.submit({ preventDefault() {} });
  assert.equal(f.calls.length, 0);
  assert.match(f.element('player-message-status').textContent, /Refresh data/);
  f.controller.selectPlayer(player, 'a'.repeat(32));
  f.respond(async (_path, _method, command) => ({ operationId: command.operationId, code: 'stale_target', replayed: false }));
  await f.element('player-message-form').handlers.submit({ preventDefault() {} });
  assert.equal(f.calls[0].path, '/staff/players/char-1/message');
  assert.equal(f.calls[0].body.account, 'player'); assert.equal(f.calls[0].body.expectedSessionId, 9);
  assert.match(f.element('player-message-status').textContent, /no longer online/);
});

const shutdownStatus = (overrides = {}) => ({ version: 1, asOf: '2026-10-21T15:00:00Z', scheduled: false, mode: '', at: null,
  secondsRemaining: 0, actor: '', reason: '', loginsBlocked: false, available: true, ...overrides });

test('Maintenance schedules and cancels with the authoritative envelope', async () => {
  const f = fixture('maintenance', { 'maintenance-kind': 'shutdown', 'maintenance-minutes': '15', 'maintenance-reason': 'Database upgrade' });
  f.respond(async () => shutdownStatus());
  await f.controller.refresh();
  assert.equal(f.element('maintenance-schedule').disabled, false);
  assert.equal(f.element('maintenance-cancel').disabled, true);
  const scheduled = shutdownStatus({ scheduled: true, revision: '7', mode: 'shutdown', at: '2026-10-21T15:15:00Z', secondsRemaining: 900, actor: 'operator', reason: 'Database upgrade' });
  f.respond(async (_path, _method, command) => ({ operationId: command.operationId, code: 'ok', replayed: false, status: scheduled }));
  f.element('maintenance-form').handlers.submit({ preventDefault() {} }); await flush();
  assert.deepEqual({ ...f.calls[1].body }, { version: 1, operationId: f.calls[1].body.operationId, action: 'schedule', mode: 'shutdown', delaySeconds: 900, reason: 'Database upgrade' });
  assert.match(f.confirmations[0], /stay offline until someone starts it again/);
  assert.equal(f.element('maintenance-schedule').disabled, true);
  assert.equal(f.element('maintenance-cancel').disabled, false);
  f.element('maintenance-reason').value = 'Upgrade postponed';
  f.respond(async (_path, _method, command) => ({ operationId: command.operationId, code: 'ok', replayed: false, status: shutdownStatus() }));
  f.element('maintenance-cancel').handlers.click(); await flush();
  assert.deepEqual({ ...f.calls[2].body }, { version: 1, operationId: f.calls[2].body.operationId, action: 'cancel', expectedRevision: '7', mode: '', delaySeconds: 0, reason: 'Upgrade postponed' });
});

test('Maintenance stays disabled without a process hook', async () => {
  const f = fixture('maintenance', { 'maintenance-reason': 'Patch' });
  f.respond(async () => shutdownStatus({ available: false }));
  await f.controller.refresh();
  assert.equal(f.element('maintenance-schedule').disabled, true);
  assert.match(f.element('maintenance-state').textContent, /Unavailable/);
});

test('Maintenance reschedules the pending plan without cancelling it first', async () => {
  const f = fixture('maintenance', { 'maintenance-kind': 'restart', 'maintenance-minutes': '20', 'maintenance-reason': 'Upgrade postponed' });
  const scheduled = shutdownStatus({ scheduled: true, revision: '7', mode: 'shutdown', at: '2026-10-21T15:15:00Z', secondsRemaining: 900 });
  f.respond(async () => scheduled);
  await f.controller.refresh();
  assert.equal(f.element('maintenance-reschedule').disabled, false);
  assert.equal(f.element('maintenance-settings').disabled, false);
  f.element('maintenance-kind').value = 'restart';
  f.respond(async (_path, _method, command) => ({ operationId: command.operationId, code: 'ok', replayed: false,
    status: { ...scheduled, secondsRemaining: 1200, mode: 'restart' } }));
  f.element('maintenance-reschedule').handlers.click(); await flush();
  const command = f.calls[1].body;
  assert.equal(command.action, 'reschedule');
  assert.equal(command.mode, 'restart');
  assert.equal(command.delaySeconds, 1200);
  assert.match(f.confirmations[0], /Reschedule a server restart in 20 min/);
});

test('Audit history filters, pages by keyset and summarizes details as text', async () => {
  const f = fixture('audit-log', { 'audit-actor': 'Operator', 'audit-action': 'account.sanction' });
  const entry = { id: 90, at: '2026-10-21T15:00:00Z', actor: 'operator', action: 'account.sanction', result: 'ok', requestId: 'r', clientIp: '127.0.0.1',
    method: 'POST', path: '/x', details: { kind: 'ban', reason: '<b>x</b>'.repeat(60) } };
  f.respond(async () => ({ version: 1, asOf: '2026-10-21T15:00:00Z', entries: [entry], nextBefore: 90 }));
  f.element('audit-form').handlers.submit({ preventDefault() {} }); await flush();
  assert.equal(f.calls[0].path, '/staff/audit?limit=50&actor=operator&action=account.sanction');
  assert.equal(f.element('audit-older').disabled, false);
  f.element('audit-older').handlers.click(); await flush();
  assert.equal(f.calls[1].path, '/staff/audit?limit=50&actor=operator&action=account.sanction&before=90');
  const summary = f.context.exports.auditSummary(entry);
  assert.ok(summary.startsWith('kind=ban · reason=<b>x</b>') && summary.length === 240 && summary.endsWith('…'));
});

test('L4 player receipts keep uncertain drafts and prevent implicit resubmission', async () => {
  for (const code of ['unconfirmed', 'timeout', 'mismatch', 'replay']) {
    const f = fixture('staff-notices', { locale: 'pt-BR', 'player-message-text': 'Review ID' });
    f.controller.selectPlayer({ uid: 'char-4', name: 'Mage', account: 'Beta', sessionId: 5 }, 'a'.repeat(32));
    f.respond(async (_path, _method, command) => {
      if (code === 'timeout') throw new Error('timeout');
      return { operationId: code === 'mismatch' ? 'other' : command.operationId,
        code: code === 'unconfirmed' ? code : 'ok', replayed: code === 'replay' };
    });
    const submit = () => f.element('player-message-form').handlers.submit({ preventDefault() {} });
    await submit();
    assert.equal(f.element('player-message-text').value, 'Review ID');
    assert.equal(f.element('player-message-submit').disabled, true);
    assert.ok(f.element('player-message-status').textContent.includes(f.calls[0].body.operationId));
    await submit();
    assert.equal(f.calls.length, 1);
  }
});

test('L12 time edits follow the displayed revision and reset clears intent', async () => {
  const f = fixture('maintenance', { 'maintenance-kind': 'restart', 'maintenance-minutes': '17', 'maintenance-reason': 'Move window' });
  const kind = f.element('maintenance-kind');
  const first = shutdownStatus({ revision: '1790000000000000001', scheduled: true, mode: 'shutdown', at: '2026-10-21T15:15:00Z', secondsRemaining: 900 });
  const current = { ...first, revision: '1790000000000000002', mode: 'restart' };
  f.respond(async () => first);
  await f.controller.refresh();
  assert.equal(kind.value, 'shutdown');
  kind.value = 'restart';
  await f.controller.refresh();
  assert.equal(kind.value, 'restart');
  kind.value = 'shutdown';
  f.respond(async (_, method, command) => ({ operationId: command.operationId, code: 'stale_plan', status: current }));
  f.element('maintenance-reschedule').handlers.click();
  await flush();
  assert.equal(f.calls.length, 3);
  assert.equal(f.calls[2].body.expectedRevision, first.revision);
  assert.equal(f.calls[2].body.mode, 'shutdown');
  assert.equal(kind.value, 'restart');
  assert.match(f.element('maintenance-message').textContent, /confirm again/);
  assert.equal(f.confirmations.length, 1);
  f.element('maintenance-cancel').handlers.click();
  await flush();
  assert.equal(f.calls[3].body.expectedRevision, current.revision);
  assert.equal(f.confirmations.length, 2);
  f.controller.reset();
  for (const id of ['maintenance-kind', 'maintenance-minutes', 'maintenance-reason']) assert.equal(f.element(id).value, '');
  f.respond(async () => first);
  await f.controller.refresh();
  assert.equal(kind.value, 'shutdown');
  assert.equal(f.calls.length, 5);
});

test('L12 stale Portuguese cancellation and missing revision fail closed', async () => {
  const f = fixture('maintenance', { locale: 'pt-BR', 'maintenance-reason': 'Nova janela' });
  const plan = shutdownStatus({ scheduled: true, mode: 'restart', at: '2026-10-21T15:15:00Z', secondsRemaining: 680 });
  f.respond(async () => plan);
  await f.controller.refresh();
  assert.equal(f.element('maintenance-cancel').disabled, true);
  f.respond(async () => ({ ...plan, revision: '12' }));
  await f.controller.refresh();
  f.respond(async (_, method, cmd) => ({ operationId: cmd.operationId, code: 'stale_plan', status: { ...plan, revision: '13', asOf: plan.at, secondsRemaining: 0 } }));
  f.element('maintenance-cancel').handlers.click();
  await flush();
  assert.match(f.element('maintenance-message').textContent, /agendamento mudou/);
  assert.equal(f.element('maintenance-reschedule').disabled, true);
  assert.equal(f.element('maintenance-cancel').disabled, true);
  assert.equal(f.calls.length, 3);
});

test('L12 boundary snapshot controls and peer drain remain consistent', async () => {
  for (const [fraction, editable] of [['000000001', true], ['000000002', false], ['000000003', false]]) {
    const f = fixture('maintenance', { 'maintenance-reason': 'Waiting on peer', 'maintenance-minutes': '12' });
    const plan = shutdownStatus({ scheduled: true, revision: '25', mode: 'restart', loginsBlocked: false,
      at: '2026-10-21T15:15:00.000000002Z', asOf: '2026-10-21T12:15:00.' + fraction + '-03:00', secondsRemaining: editable ? 0 : 10 });
    f.respond(async () => plan);
    await f.controller.refresh();
    assert.match(f.element('maintenance-state').textContent, editable ? /1 s remaining/ : /locked/);
    for (const id of ['maintenance-settings','maintenance-reschedule','maintenance-cancel','maintenance-reason']) assert.equal(f.element(id).disabled, !editable);
    if (!editable) {
      f.element('maintenance-reschedule').handlers.click();
      f.element('maintenance-form').handlers.submit({ preventDefault() {} });
      f.element('maintenance-cancel').handlers.click();
      assert.equal(f.calls.length, 1);
      assert.equal(f.confirmations.length, 0);
    }
  }
});

test('L12 failed read retires the prior snapshot and recovery retires the error', async () => {
  const f = fixture('maintenance');
  f.respond(async () => shutdownStatus({ revision: '444', scheduled: true, mode: 'restart', actor: 'staff', reason: 'Window', at: '2026-10-21T16:00:00Z' }));
  await f.controller.refresh();
  assert.match(f.element('maintenance-actor').textContent, /staff/);
  f.respond(async () => { throw new Error('timeout'); });
  await f.controller.refresh();
  for (const id of ['maintenance-mode','maintenance-at','maintenance-asof','maintenance-actor']) assert.equal(f.element(id).textContent, '—');
  for (const id of ['maintenance-reschedule','maintenance-cancel','maintenance-schedule']) assert.equal(f.element(id).disabled,true);
  assert.match(f.element('maintenance-message').textContent,/failed/);
  f.respond(async () => shutdownStatus({revision:'445'}));
  await f.controller.refresh();
  assert.equal(f.element('maintenance-message').textContent,'');
  assert.equal(f.element('maintenance-schedule').disabled,false);
  assert.equal(f.element('maintenance-actor').textContent,'—');
  assert.match(f.element('maintenance-asof').textContent,/Snapshot/);
});
