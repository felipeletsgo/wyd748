import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import test from 'node:test';
import ts from 'typescript';

const source = ts.transpileModule(readFileSync(new URL('../src/scripts/economy-history.ts', import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const flush = () => new Promise(resolve => setImmediate(resolve));
const uid = '0123456789abcdef0123456789abcdef';

function node() {
  return { value: '', disabled: false, textContent: '', className: '', type: '', colSpan: 0, children: [], handlers: {},
    append(...items) { this.children.push(...items); }, replaceChildren(...items) { this.children = items; },
    addEventListener(event, fn) { this.handlers[event] = fn; } };
}

function fixture(lang = 'en') {
  const elements = new Map(), calls = [], answers = [], totals = [];
  const element = id => { if (!elements.has(id)) elements.set(id, node()); return elements.get(id); };
  const context = { exports: {}, URLSearchParams, Date, Number, Error, document: { documentElement: { lang }, getElementById: element, createElement: node } };
  vm.runInNewContext(source, context);
  const controller = context.exports.setupEconomyHistory(path => new Promise((resolve, reject) => {
    if (path.startsWith('/staff/economy/totals?')) { totals.push({ path, resolve, reject }); return; }
    calls.push(path); answers.push({ resolve, reject });
  }), () => 'Request failed.');
  const submit = () => element('economy-form').handlers.submit({ preventDefault() {} });
  return { controller, element, calls, answers, totals, submit, exports: context.exports };
}

const event = (values = {}) => ({ id: 9, at: '2026-12-22T10:00:00Z', operationId: uid, channel: 1, reason: 'trade', detail: 'player trade',
  kind: 'transfer_in', account: 'buyer', characterUid: '', counterpart: 'seller', location: '', itemUid: uid, relatedUid: '', itemId: 801,
  itemName: '<b>Sword</b>', effects: [43, 9, 0, 0, 0, 0], expiresUnix: 0, delta: 1, balanceAfter: 1, ...values });
const page = (entries, nextBefore = 0) => ({ version: 1, asOf: '2026-12-22T10:00:01Z', entries, nextBefore });
const words = item => [item.textContent, ...item.children.map(words)].join(' ');

test('A search needs an item, an account or one day', () => {
  const { economyQuery } = fixture().exports;
  for (const input of [['', '', '', ''], ['abc', '', '', ''], ['', 'bad name', '', ''], ['', '', '2026-12-22T10:00', ''],
    ['', '', '2026-12-20T10:00', '2026-12-22T10:00'], ['', 'player', '2026-12-22T10:00', '2026-12-21T10:00']]) {
    assert.equal(typeof economyQuery(...input), 'string', input.join('|'));
  }
  assert.equal(economyQuery('01234567-89AB-cdef-0123-456789abcdef', '', '', '').get('item'), uid);
  assert.equal(economyQuery('', '', '2026-12-21T10:00', '2026-12-22T10:00').get('to'), new Date('2026-12-22T10:00').toISOString());
});

test('Events render as text and an identity continues the search', async () => {
  const f = fixture();
  f.element('economy-account').value = 'Buyer';
  f.submit();
  assert.equal(f.calls[0], '/staff/economy/events?limit=50&account=buyer');
  f.answers[0].resolve(page([event(), event({ id: 8, kind: 'gold', itemId: 0, itemName: '', itemUid: '', delta: -1500, balanceAfter: 20 })], 8));
  await flush();
  const rows = f.element('economy-rows').children;
  assert.match(words(rows[0]), /transfer in.*<b>Sword<\/b>/);
  assert.match(words(rows[1]), /Gold.*-1,500 → 20/);
  assert.equal(f.element('economy-older').disabled, false);
  f.element('economy-older').handlers.click();
  assert.equal(f.calls[1], '/staff/economy/events?limit=50&account=buyer&before=8');
  f.answers[1].resolve(page([event({ id: 3 })]));
  await flush();
  assert.equal(f.element('economy-older').disabled, true);
  assert.equal(f.element('economy-newest').disabled, false);
  const link = f.element('economy-rows').children[0].children[3].children.find(child => child.textContent === uid);
  link.handlers.click();
  assert.equal(f.calls[2], `/staff/economy/events?limit=50&item=${uid}`);
});

test('A sign-out discards the answer of an older search', async () => {
  const f = fixture();
  f.element('economy-item').value = uid;
  f.submit();
  f.controller.reset();
  f.answers[0].resolve(page([event()], 5));
  await flush();
  assert.match(words(f.element('economy-rows')), /No query has been made/);
  assert.equal(f.element('economy-older').disabled, true);
  f.element('economy-item').value = uid;
  f.submit();
  f.answers[1].reject(new Error('offline'));
  await flush();
  assert.equal(f.element('economy-status').textContent, 'Request failed.');
});

const total = (values = {}) => ({ day: '2026-12-20', month: false, reason: 'shop_sale', kind: 'destroy', itemId: 801, itemName: '<b>Sword</b>',
  events: 12, delta: -1200, from: '2026-12-20T01:00:00Z', to: '2026-12-20T02:00:00Z', ...values });
const sums = (entries, values = {}) => ({ version: 1, asOf: '2026-12-22T10:00:01Z', cutPaused: false, entries, nextOffset: 0, ...values });

test('An account search also reads its sums in their own list', async () => {
  const f = fixture();
  assert.match(f.element('economy-totals-status').textContent, /Search an account/);
  f.element('economy-account').value = 'Buyer';
  f.submit();
  assert.equal(f.totals[0].path, '/staff/economy/totals?account=buyer&limit=50&offset=0');
  f.totals[0].resolve(sums([total(), total({ day: '2026-08-01', month: true, kind: 'gold', itemId: 0, itemName: '', delta: 50 })], { nextOffset: 50 }));
  await flush();
  const rows = f.element('economy-totals-rows').children;
  assert.match(words(rows[0]), /2026-12-20 .*<b>Sword<\/b> #801 .*destroy .*shop sale .*12 .*-1,200/);
  assert.match(words(rows[1]), /2026-08 \(complete month\) .*Gold .*\+50/);
  assert.equal(f.element('economy-totals-page').textContent, '2 sums');
  f.element('economy-totals-older').handlers.click();
  assert.equal(f.totals[1].path, '/staff/economy/totals?account=buyer&limit=50&offset=50');
  f.totals[1].resolve(sums([], { cutPaused: true }));
  await flush();
  assert.match(f.element('economy-totals-status').textContent, /no sums.*audit found a difference/);
  assert.equal(f.element('economy-totals-older').disabled, true);
  assert.equal(f.element('economy-totals-newest').disabled, false);
  assert.equal(f.element('economy-rows').children[0].children[0].textContent, 'Loading events…');
});

test('An item search and a sign-out show no sums of an earlier account', async () => {
  const f = fixture();
  f.element('economy-account').value = 'buyer';
  f.submit();
  f.element('economy-account').value = ''; f.element('economy-item').value = uid;
  f.submit();
  f.totals[0].resolve(sums([total()]));
  await flush();
  assert.equal(f.totals.length, 1);
  assert.equal(f.element('economy-totals-rows').children.length, 0);
  f.element('economy-account').value = 'buyer';
  f.submit();
  f.totals[1].resolve(sums([total()]));
  await flush();
  assert.equal(f.element('economy-totals-rows').children.length, 1);
  f.controller.reset();
  assert.equal(f.element('economy-totals-rows').children.length, 0);
});

test('The sums use Portuguese and explain a failure', async () => {
  const f = fixture('pt-BR');
  assert.equal(f.element('economy-totals-title').textContent, 'Somas dos eventos antigos');
  assert.equal(f.element('economy-totals-older').ariaLabel, 'Somas mais antigas');
  f.element('economy-account').value = 'buyer';
  f.submit();
  f.totals[0].reject(new Error('offline'));
  await flush();
  assert.equal(f.element('economy-totals-status').textContent, 'As somas não estão disponíveis. Request failed.');
});
