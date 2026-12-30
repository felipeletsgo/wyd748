import assert from 'node:assert/strict';
import test from 'node:test';
import { loadPanel } from './panel-script.mjs';

const flush = () => new Promise(resolve => setImmediate(resolve));
const asOf = '2026-12-16T14:00:00Z';
const base = { version: 1, asOf };
const event = { ...base, epoch: 'a'.repeat(32), active: true, eventId: 'b'.repeat(32), itemId: 41,
  itemName: 'Stone', actor: 'Staff', startedAt: asOf, endsAt: null, endedBy: '' };
const boss = { id: 'test', name: 'Old', revision: 3, alive: false, mobId: 0, hp: 0, maxHp: 100,
  x: 0, y: 0, spawnX: 1, spawnY: 1, respawnAt: null, phase: 0 };
const row = { id: 4, channel: 2, since: asOf, accounts: ['Example'], shared: false, checkable: true };
const views = {
  'pvp-door': { ...base, available: true, locked: false, x: 10, y: 20 },
  'persistence-recovery': { ...base, released: 7, quarantined: [row] },
  bosses: { ...base, epoch: event.epoch, bosses: [boss] },
  quiz: { ...event, rewardQuantity: 2, rounds: 5, correct: 4, rewarded: 4, deliveryFailures: 0, nextRoundAt: null, roundClosesAt: null },
  'global-drop': { ...event, ratePercent: 5, maxDrops: 10, dropped: 1, reserved: 1, unresolved: 0 },
  'staff-notices': { ...base, notices: [] },
};
const buttons = { 'pvp-door': 'pvp-door-lock', 'persistence-recovery': 'persistence-recovery-check',
  bosses: 'bosses-body', quiz: 'quiz-stop', 'global-drop': 'event-stop', 'staff-notices': 'notice-form' };
class Element {
  children = []; handlers = {}; dataset = {}; textContent = ''; value = '';
  reportValidity() { return true; }
  addEventListener(type, fn) { this.handlers[type] = fn; }
  append(...items) { this.children.push(...items); }
  appendChild(item) { this.append(item); }
  replaceChildren(...items) { this.children = items; }
}
function panel(name) {
  const elements = new Map(), writes = [], reads = [];
  const el = id => {
    if (!elements.has(id)) elements.set(id, new Element());
    return elements.get(id);
  };
  let uuid = 0, response = () => views[name];
  const modules = new Map();
  const mod = loadPanel(name, { document: { getElementById: el,
    createElement: () => new Element(), querySelectorAll: () => [] }, HTMLButtonElement: Element,
    window: { confirm: () => true }, crypto: { randomUUID: () => 'operation-number-' + ++uuid } }, modules);
  const setup = mod[Object.keys(mod).find(key => key.startsWith('setup'))];
  const controller = setup(async (path, method, body) => {
    if (body) {
      assert.equal(method, 'POST');
      writes.push(structuredClone(body));
    } else reads.push(path);
    return response(body);
  }, error => error.code === 'capability_required' ? 'Sua conta não tem permissão.' : 'Request failed');
  el('notice-message').value = 'Welcome';
  el('notice-count').value = '1';
  for (const prefix of ['bosses', 'quiz', 'event', 'pvp-door', 'persistence-recovery']) el(prefix + '-reason').value = 'Update';
  const click = async (id = buttons[name]) => {
    const target = new Element();
    target.dataset.bossSummon = 'test';
    el(id).handlers[id.endsWith('-form') ? 'submit' : 'click']({ target, preventDefault() {} });
    await flush();
  };
  return { el, click, writes, reads, controller, APIError: modules.get('panel').APIError, respond(fn) { response = fn; } };
}

for (const name of ['pvp-door', 'persistence-recovery']) {
  for (const failure of ['lost', 'invalid']) test(name + ' retires snapshot after ' + failure, async () => {
    const f = panel(name);
    await f.controller.refresh();
    const action = f.el(buttons[name]);
    assert.equal(action.disabled, false);
    f.respond(cmd => {
      if (failure === 'lost') throw Error('no reply');
      const status = { ...views[name], locked: null, quarantined: [{ ...row, accounts: null }] };
      return { operationId: cmd.operationId, code: 'ok', status };
    });
    await f.click();
    assert.equal(action.disabled, true);
    assert.match(f.el(name + '-asof').textContent, /desatualizados/);
    f.respond(() => { throw Error('read failed'); });
    await f.controller.refresh();
    await f.click();
    assert.equal(f.writes.length, 1);
    assert.equal(f.el(name + '-refresh').disabled, false);
    f.respond(() => ({ ...views[name], locked: true, quarantined: [{ ...row, checkable: false }] }));
    await f.controller.refresh();
    assert.equal(action.disabled, true);
    if (name === 'pvp-door') assert.equal(f.el('pvp-door-open').disabled, false);
    f.respond(() => views[name]);
    await f.controller.refresh();
    assert.equal(action.disabled, false);
  });
}

for (const [name, prefix, malformed, display] of [
  ['quiz', 'quiz', { rounds: null, itemName: 'Wrong' }, 'quiz-item'],
  ['global-drop', 'event', { reserved: null, itemName: 'Wrong' }, 'event-item'],
  ['bosses', 'bosses', { bosses: [boss, { ...boss, id: 'other', maxHp: null }] }, 'bosses-body'],
  ['staff-notices', 'notice', { notices: [{ id: 1, message: 'Partial' }] }, 'notice-rows'],
]) test(name + ' keeps the same command until a valid receipt', async () => {
  const f = panel(name);
  await f.controller.refresh();
  const view = views[name];
  const ok = cmd => ({ operationId: cmd.operationId, replayed: true, code: 'ok', delivered: 3, view, status: view });
  const key = name === 'staff-notices' ? 'view' : 'status';
  const before = f.el(display).children[0] ?? f.el(display).textContent;
  const retry = prefix + '-retry';
  for (const bad of [{ [key]: { ...view, ...malformed } }, { operationId: 'other' }, { replayed: undefined },
    { code: 'constructor' }, { [key]: { ...view, asOf: 'invalid' } }]) {
    f.respond(cmd => ({ ...ok(cmd), ...bad }));
    await f.click(f.writes.length ? retry : undefined);
    assert.equal(f.el(retry).hidden, false);
    assert.equal(f.el(retry).disabled, false);
    assert.equal(f.el(display).children[0] ?? f.el(display).textContent, before);
  }
  f.respond(ok);
  await f.click(retry);
  assert.equal(f.el(retry).hidden, true);
  assert.equal(f.writes.length, 6);
  for (const command of f.writes) assert.deepEqual(command, f.writes[0]);
});

for (const switched of [false, true]) test('boss conflict changes ' + (switched ? 'epoch' : 'revision'), async () => {
  const f = panel('bosses');
  await f.controller.refresh();
  const status = { ...views.bosses, epoch: switched ? 'f'.repeat(32) : event.epoch, bosses: [{ ...boss, revision: 9 }] };
  f.respond(cmd => ({ operationId: cmd.operationId, code: 'stale_boss', replayed: false, status }));
  await f.click();
  assert.equal(f.reads.length, 1);
  assert.match(f.el('bosses-message').textContent, /estado do chefe mudou/);
  assert.equal(f.el('bosses-body').children[0].children[1].children[0].textContent, 'Revisão 9');
  await f.click();
  assert.equal(f.writes[1].expectedRevision, 9);
  assert.equal(f.writes[1].epoch, status.epoch);
  f.respond(() => views.bosses);
  await f.controller.refresh();
  assert.equal(f.reads.length, 2);
});

for (const name of Object.keys(views)) test(name + ' ignores a previous session receipt', async () => {
  const f = panel(name);
  await f.controller.refresh();
  const held = Promise.withResolvers();
  f.respond(() => held.promise);
  await f.click();
  assert.equal(f.writes.length, 1);
  f.controller.reset();
  f.respond(() => views[name]);
  await f.controller.refresh();
  const watch = { 'staff-notices': 'notice-message-status', 'global-drop': 'event-message' }[name] ?? name + '-message';
  const before = f.el(watch).textContent;
  held.resolve({ operationId: 'wrong-session' });
  await flush();
  assert.equal(f.el(watch).textContent, before);
});

test('L21 scheduled notice preserves the typed draft during delayed receipt recovery', async () => {
  const f = panel('staff-notices');
  const notice = { id: 5, nextAt: asOf, actor: 'GM', message: 'Welcome', remaining: 3, repeatEverySeconds: 600 };
  f.el('notice-delay').value = '1';
  f.el('notice-every').value = '10';
  f.el('notice-count').value = '3';
  const view = { ...base, notices: [notice] };
  const receipt = cmd => ({ operationId: cmd.operationId, code: 'ok', replayed: true, delivered: 0, view });
  const hold = Promise.withResolvers();
  f.respond(() => hold.promise);
  await f.click();
  f.el('notice-message').value = 'New draft';
  f.el('notice-message').handlers.input();
  hold.resolve({ ...receipt(f.writes[0]), view: { ...base, notices: [{ ...notice, nextAt: 'bad' }] } });
  await flush();
  assert.match(f.el('notice-message-status').textContent, /Resultado não confirmado/);
  for (const patch of [{ delivered: -1 }, { operationId: 'alien' }, { view: { ...base, notices: [notice, null] } }]) {
    f.respond(cmd => ({ ...receipt(cmd), ...patch }));
    await f.click('notice-retry');
    assert.equal(f.el('notice-submit').disabled, true);
    assert.equal(f.el('notice-retry').hidden, false);
    assert.equal(f.el('notice-rows').children.length, 0);
  }
  f.respond(receipt);
  await f.click('notice-retry');
  assert.equal(f.el('notice-message').value, 'New draft');
  assert.equal(f.el('notice-retry').hidden, true);
  assert.equal(f.el('notice-rows').children[0].children[1].textContent, 'Welcome');
  for (const body of f.writes) assert.deepEqual(body, f.writes[0]);
});

test('L21 a notice from the previous operator cannot replace a new pending notice', async () => {
  const f = panel('staff-notices');
  const old = Promise.withResolvers();
  f.respond(() => old.promise);
  await f.click();
  f.controller.reset();
  f.el('notice-message').value = 'Fresh';
  f.el('notice-count').value = '1';
  f.respond(() => { throw Error('lost'); });
  await f.click();
  old.resolve({ operationId: f.writes[0].operationId, code: 'ok', replayed: false, delivered: 2, view: views['staff-notices'] });
  await flush();
  assert.equal(f.el('notice-retry').hidden, false);
  await f.click('notice-retry');
  assert.deepEqual(f.writes[2], f.writes[1]);
  assert.notEqual(f.writes[0].operationId, f.writes[1].operationId);
});

test('L21 current-session mismatches cannot confirm or replace snapshots', async () => {
  for (const name of ['pvp-door', 'persistence-recovery', 'quiz', 'global-drop', 'bosses']) {
    const f = panel(name);
    await f.controller.refresh();
    f.respond(() => ({ operationId: 'unrelated', code: 'ok', replayed: true, status: views[name] }));
    await f.click();
    const prefix = name === 'global-drop' ? 'event' : name;
    if (name === 'pvp-door' || name === 'persistence-recovery') {
      assert.match(f.el(prefix + '-asof').textContent, /desatualizados/);
      await f.click();
      assert.equal(f.writes.length, 1);
    } else {
      assert.match(f.el(prefix + '-message').textContent, /não confirmado/);
      f.respond(cmd => ({ operationId: cmd.operationId, code: name === 'bosses' ? 'stale_boss' : 'ok',
        replayed: true, status: views[name] }));
      await f.click(prefix + '-retry');
      assert.equal(f.el(prefix + '-retry').hidden, true);
      assert.deepEqual(f.writes[0], f.writes[1]);
      if (name === 'bosses') assert.match(f.el('bosses-message').textContent, /versão exibida/);
    }
  }
});

test('L21 live boss conflict shows the revision and disallows another summon', async () => {
  const f = panel('bosses');
  await f.controller.refresh();
  const alive = { ...boss, alive: true, revision: 23, phase: 2, hp: 95, mobId: 421 };
  f.respond(cmd => ({ operationId: cmd.operationId, replayed: false, code: 'stale_boss',
    status: { ...views.bosses, bosses: [alive] } }));
  await f.click();
  const cell = f.el('bosses-body').children[0].children[1];
  assert.match(cell.children[0].textContent, /Revisão 23 · Mob 421 · fase 2/);
  await f.click();
  assert.equal(f.writes.length, 1);
  assert.equal(f.reads.length, 1);
});

test('L21 failed manual read keeps the actionable retry advice', async () => {
  for (const name of ['quiz', 'global-drop', 'bosses']) {
    const f = panel(name);
    await f.controller.refresh();
    f.respond(() => { throw Error('temporarily busy'); });
    await f.click();
    await f.controller.refresh();
    const prefix = name === 'global-drop' ? 'event' : name;
    assert.match(f.el(prefix + '-message').textContent, /Tente novamente/);
    assert.equal(f.el(prefix + '-retry').disabled, false);
    if (name === 'bosses') assert.equal(f.el('bosses-channel').disabled, true, 'a new channel would drop the pending command');
    f.respond(cmd => ({ operationId: cmd.operationId, code: 'ok', replayed: true, status: views[name] }));
    await f.click(prefix + '-retry');
    assert.deepEqual(f.writes[0], f.writes[1]);
    assert.equal(f.el(prefix + '-retry').hidden, true);
    if (name === 'bosses') assert.equal(f.el('bosses-channel').disabled, false);
  }
});

test('A refused command shows the reason and keeps the retry', async () => {
  for (const name of ['quiz', 'global-drop', 'bosses']) {
    const f = panel(name);
    await f.controller.refresh();
    f.respond(() => { throw new f.APIError(403, 'capability_required'); });
    await f.click();
    const prefix = name === 'global-drop' ? 'event' : name;
    assert.match(f.el(prefix + '-message').textContent, /^Sua conta não tem permissão\. .*Tente novamente/);
    assert.equal(f.el(prefix + '-retry').hidden, false);
    f.respond(() => { throw Error('connection lost'); });
    await f.click(prefix + '-retry');
    assert.match(f.el(prefix + '-message').textContent, /^Resultado não confirmado/);
    assert.deepEqual(f.writes[0], f.writes[1]);
  }
});
