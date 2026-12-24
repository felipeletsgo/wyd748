import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import test from 'node:test';
import ts from 'typescript';

const source = ts.transpileModule(readFileSync(new URL('../src/scripts/player-activity.ts', import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const flush = () => new Promise(resolve => setImmediate(resolve));

function node() {
  return { value: '', disabled: false, textContent: '', className: '', type: '', colSpan: 0, children: [], handlers: {},
    append(...items) { this.children.push(...items); }, replaceChildren(...items) { this.children = items; },
    addEventListener(event, fn) { this.handlers[event] = fn; } };
}

function fixture() {
  const elements = new Map(), calls = [], answers = [];
  const element = id => { if (!elements.has(id)) elements.set(id, node()); return elements.get(id); };
  const context = { exports: {}, URLSearchParams, Date, Error, document: { getElementById: element, createElement: node } };
  vm.runInNewContext(source, context);
  const controller = context.exports.setupPlayerActivity(path => new Promise((resolve, reject) => {
    calls.push(path); answers.push({ resolve, reject });
  }), () => 'Request failed.');
  const submit = account => {
    element('activity-account').value = account;
    element('activity-form').handlers.submit({ preventDefault() {} });
  };
  return { controller, element, calls, answers, submit, exports: context.exports };
}

const words = item => [item.textContent, ...item.children.map(words)].join(' ');
const reason = (values = {}) => ({ code: 'attacks_while_walking', points: 40, maximum: 40, value: 0.62, unit: 'share', from: 0.1, full: 0.3, supporting: false, ...values });
const player = (values = {}) => ({ uid: 'u', name: '<b>Bot</b>', account: 'bot0001', channel: 1, sessionId: 5, state: 'scored', score: 70, review: true,
  actions: 400, activeSeconds: 300, rhythms: [{ kind: 'attack', intervals: 240, meanMillis: 1003, variation: 0.004, steadyShare: 1 },
    { kind: 'skill', intervals: 0, meanMillis: 0, variation: 0, steadyShare: 0 }], reasons: [reason()], ...values });
const view = players => ({ version: 1, asOf: '2026-12-22T10:00:00Z', reviewThreshold: 60, minimumActions: 150, minimumActiveSeconds: 180,
  online: 9, partial: true, truncated: false, players });

test('A reason shows its measurement, its limits and its origin', () => {
  const { describeReason } = fixture().exports;
  assert.equal(describeReason(reason()), 'Attacks while walking: 62.0% · 40/40 points · limits 10.0% to 30.0%');
  assert.match(describeReason(reason({ code: 'no_pause', value: 3.5, unit: 'hours', from: 2, full: 8, points: 3, maximum: 10, supporting: true })),
    /^Play without a pause: 3\.5 h · 3\/10 points · limits 2\.0 h to 8\.0 h · also normal in automatic combat$/);
});

test('Players render as text with score, reasons and values', async () => {
  const f = fixture();
  f.submit('bad name');
  assert.equal(f.calls.length, 0);
  f.submit(' Bot0001 ');
  assert.equal(f.calls[0], '/staff/activity?account=bot0001');
  f.answers[0].resolve(view([player(), player({ state: 'collecting', score: 0, review: false })]));
  await flush();
  const rows = f.element('activity-rows').children;
  assert.match(words(rows[0]), /<b>Bot<\/b>.*bot0001 · CH1.*70 \/ 100.*Review.*Attacks while walking: 62\.0%.*mean 1,003 ms/);
  assert.doesNotMatch(words(rows[0]), /skill:/);
  assert.match(words(rows[1]), /Collecting/);
  assert.doesNotMatch(words(rows[1]), /Review/);
  assert.match(f.element('activity-status').textContent, /2 of 9 online players.*Review starts at 60.*A channel did not answer/);
});

test('Relations stay context and show the shared network', async () => {
  const f = fixture();
  f.submit('');
  assert.equal(f.calls[0], '/staff/activity');
  f.answers[0].resolve(view([player()]));
  await flush();
  f.element('activity-rows').children[0].children[5].children[0].handlers.click();
  assert.equal(f.calls[1], '/staff/activity/bot0001/relations');
  f.answers[1].resolve({ version: 1, asOf: '2026-12-22T10:00:00Z', account: 'bot0001', sameNetwork: ['mule'], truncated: false,
    recentNetwork: [{ account: 'offline1', lastAt: '2026-12-20T10:00:00Z' }],
    partners: [{ account: 'mule', exchanges: 3, itemsIn: 0, itemsOut: 12, goldIn: 0, goldOut: 5000, lastAt: '2026-12-22T09:00:00Z', sameNetwork: true },
      { account: 'offline1', exchanges: 1, itemsIn: 1, itemsOut: 0, goldIn: 0, goldOut: 0, lastAt: '2026-12-20T09:00:00Z', sameNetwork: false }] });
  await flush();
  assert.match(words(f.element('activity-relations-rows')), /mule.*Same network now.*0 \/ 12.*0 \/ 5,000/);
  assert.match(words(f.element('activity-relations-rows')), /offline1.*Same address before/);
  assert.match(f.element('activity-relations-status').textContent, /now: mule.*last 30 days: offline1 \(.*does not change the score/);
});

test('A sign-out discards older answers and an error is shown', async () => {
  const f = fixture();
  f.submit('');
  f.controller.reset();
  f.answers[0].resolve(view([player()]));
  await flush();
  assert.match(words(f.element('activity-rows')), /No query has been made/);
  f.submit('');
  f.answers[1].reject(new Error('offline'));
  await flush();
  assert.equal(f.element('activity-status').textContent, 'Request failed.');
});
