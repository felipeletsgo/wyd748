import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import test from 'node:test';
import ts from 'typescript';

const script = ts.transpileModule(readFileSync(new URL('../src/scripts/world-map.ts', import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const flush = () => new Promise(resolve => setImmediate(resolve));

function panel(lang) {
  const nodes = new Map(), dots = [], calls = [], selections = [];
  const context = { clearRect() { dots.length = 0; }, strokeRect() {},
    fillRect(x, y) { dots.push([x, y, this.fillStyle]); } };
  const createElement = () => ({
    value: '32', children: [], events: {}, attrs: {}, width: 1024, height: 1024,
    scrollIntoView() {}, getContext: () => context, setAttribute(k,v) { this.attrs[k] = v; },
    addEventListener(k,fn) { this.events[k] = fn; },
    replaceChildren(...children) { this.children = children; },
    append(...children) { this.children.push(...children); },
  });
  const el = id => {
    if (!nodes.has(id)) nodes.set(id, createElement());
    return nodes.get(id);
  };
  const exports = {};
  vm.runInNewContext(script, { exports, URLSearchParams,
    document: { documentElement: { lang }, createElement, getElementById: el } });
  const controller = exports.setupWorldMap(async path => {
    if (path.includes('/zone?')) throw Error('independent terrain unavailable');
    const next = Promise.withResolvers();
    calls.push(next);
    return next.promise;
  }, () => 'Unavailable', uid => selections.push(uid));
  const select = group => {
    el('world-group').value = String(group);
    el('world-group').events.change();
  };
  return { el, controller, calls, select, selections, dots };
}

function snapshot(groups) {
  return { version: 1, asOf: '2026-12-16T12:00:00Z', x: 2000, y: 2000, radius: 32, truncated: true,
    players: [0,1,2].map(group => ({ group, uid: 'key' + group, name: 'Hero' + group, level: 1,
      account: 'Account', sessionId: 5 + group, x: 2000, y: 2000 })),
    mobs: groups.map((group,i) => ({ group, id: i + 1, name: 'Mob' + i, hp: 1, maxHp: 2,
      npc: false, boss: false, x: 2004 + i * 4, y: 2000 })),
  };
}
for (const lang of ['en', 'pt-BR']) {
  test('L23 map labels and canvas isolate six assignments ' + lang, async () => {
    const f = panel(lang);
    for (const groups of [[0,1,2],[0,2,1],[1,0,2],[1,2,0],[2,0,1],[2,1,0]]) {
      f.controller.focus(2000,2000);
      assert.equal(f.el('world-group').disabled, true);
      assert.deepEqual(f.dots, []);
      f.calls.at(-1).resolve(snapshot(groups));
      await flush();
      assert.equal(f.el('world-group').value, '0');
      assert.equal(f.el('world-group').children.length, 3);
      for (const group of [0,1,2]) {
        f.select(group);
        const i = groups.indexOf(group);
        const rows = f.el('world-live').children;
        assert.equal(rows.length, 2);
        const label = group ? (lang === 'en' ? 'Private ' : 'Privado ') + group : lang === 'en' ? 'Public' : 'Público';
        assert.ok(rows[0].children[0].textContent.includes('Hero' + group));
        assert.ok(rows[0].children[0].textContent.endsWith(label));
        assert.ok(rows[1].textContent.includes('Mob' + i));
        assert.ok(rows[1].textContent.endsWith(label));
        assert.deepEqual(f.dots, [[500 + i,499,'#e0483a'],[499,499,'#3aa0ff']]);
        assert.equal(f.el('world-live-status').attrs['data-capped'], 'true');
        rows[0].children[0].events.click();
        assert.equal(f.selections.at(-1), 'key' + group);
      }
    }
    assert.equal(f.calls.length, 6);
    f.controller.reset();
    assert.equal(f.el('world-group-field').hidden, true);
    assert.equal(f.el('world-group').children.length, 0);
    assert.deepEqual(f.dots, []);
  });
}
test('L23 mob-only private group, stale reads and logout', async () => {
  const f = panel('en');
  const s = snapshot([1,1,1]);
  s.players = [];
  f.controller.focus(2000,2000);
  f.calls[0].resolve(s);
  await flush();
  assert.equal(f.el('world-group-field').hidden, true);
  assert.equal(f.dots.length, 3);
  assert.match(f.el('world-live').children[0].textContent, /Private 1/);
  f.controller.focus(2000,2000);
  f.controller.reset();
  f.calls[1].resolve(snapshot([0,1,2]));
  await flush();
  assert.equal(f.el('world-live').children.length, 0);
  assert.equal(f.el('world-group').disabled, true);
  assert.deepEqual(f.dots, []);
});

test('L23 PT group counts, accented labels and changed membership', async () => {
  const f = panel('pt-BR');
  const s = snapshot([2, 0, 2]);
  s.truncated = false;
  s.players.push({ ...s.players[1], name: 'João', uid: 'separate', x: 1996 });
  f.controller.focus(2000,2000);
  f.calls[0].resolve(s);
  await flush();
  const live = f.el('world-live');
  assert.equal(f.el('world-group-label').textContent, 'Espa\u00e7o nesta consulta');
  assert.equal(f.el('world-group').children.map(o => o.textContent).join('/'), 'P\u00fablico/Privado 1/Privado 2');
  assert.match(live.children[0].children[0].textContent, /P\u00fablico$/);
  assert.match(live.children[1].textContent, /Mob1.*P\u00fablico$/);
  for (const [group, count] of [[2,3],[1,2],[0,2],[1,2]]) {
    f.select(group);
    assert.equal(f.dots.length, count);
    assert.equal(live.children.length, count);
    assert.equal(f.el('world-live-status').attrs['data-capped'], 'false');
    if (group === 1) assert.match(live.children[1].children[0].textContent, /Jo\u00e3o.*Privado 1/);
  }
  f.controller.focus(2000,2000);
  assert.equal(f.el('world-group').children.length, 0);
  const updated = snapshot([0,0,1]);
  updated.players = [];
  f.calls[1].resolve(updated);
  await flush();
  assert.equal(f.el('world-group').value, '0');
  assert.equal(f.el('world-group').children.length, 2);
  assert.equal(f.dots.length, 2);
  f.select(1);
  assert.deepEqual(f.dots, [[502,499,'#e0483a']]);
  assert.equal(f.calls.length, 2);
});
