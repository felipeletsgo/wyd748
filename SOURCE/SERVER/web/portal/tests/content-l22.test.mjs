import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import test from 'node:test';
import ts from 'typescript';

const source = ts.transpileModule(readFileSync(new URL('../src/scripts/content-index.ts', import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const flush = () => new Promise(resolve => setImmediate(resolve));
function panel(lang, api) {
  const elements = new Map();
  const createElement = () => ({
    children: [], handlers: {}, addEventListener(k, cb) { this.handlers[k] = cb; },
    replaceChildren(...items) { this.children = items; }, append(child) { this.children.push(child); },
    querySelector() { return this.children[0]; }, focus() { this.focused = true; },
  });
  const el = id => {
    if (!elements.has(id)) elements.set(id, createElement());
    return elements.get(id);
  };
  const exports = {};
  vm.runInNewContext(source, { exports, URLSearchParams, document: { documentElement: { lang }, createElement, getElementById: el } });
  const controller = exports.setupContentIndex(api, () => 'Failure');
  const search = async value => {
    el('content-query').value = value;
    el('content-form').handlers.submit({ preventDefault() {} });
    await flush();
  };
  return { el, controller, search, ...exports, buttons: () => el('content-hits').children.map(row => row.children[0]) };
}
const response = (hits, nextCursor = '') => ({ version: 1, builtAt: '2026-12-16T12:00:00Z', hits, nextCursor });
const mob = { name: 'Carbunkle', key: 'Carb_Mstr6', kind: 'mob' };

for (const lang of ['en', 'pt-BR']) {
  test('L22 pagination and template identity ' + lang, async () => {
    const calls = [];
    const p = panel(lang, async url => {
      calls.push(url);
      if (url.includes('/mobs/')) return { kind: 'npc', level: 1, spawns: [], sells: [], drops: [] };
      return url.endsWith('cursor=next') ? response([mob]) : response([{ ...mob, key: 'Carb_Mstr1' }], 'next');
    });
    await p.search('Carbunkle');
    assert.match(p.buttons()[1].textContent, /Next page|Próxima página/);
    const next = p.buttons()[1];
    next.handlers.click(); next.handlers.click();
    await flush();
    assert.equal(calls.length, 2);
    assert.equal(p.buttons().length, 1);
    assert.equal(p.buttons()[0].focused, true);
    assert.match(p.buttons()[0].textContent, /Carb_Mstr6.*Carbunkle/);
    p.buttons()[0].handlers.click();
    await flush();
    assert.match(calls[2], /mobs\/Carb_Mstr6$/);
  });
  test('L22 service and quest roles ' + lang, () => {
    const { itemLines, mobLines } = panel(lang);
    const pt = lang !== 'en';
    const q = { id: 24, name: 'Unicornio' };
    const lines = itemLines({ soldBy: [], droppedBy: [], authoredBy: [{ npc: 'King', slot: 2 }],
      taughtBy: [{ npc: 'Master', slot: 9 }], quests: [
        { ...q, role: 'exchange_output', alternatives: [816, 817, 923] },
        { ...q, role: 'exchange_input', alternatives: [943] },
        { id: 18, name: 'Survivor', role: 'recharge', counter: 'Kefra entries', quantity: 3 },
      ] }, pt);
    assert.match(lines[0], /Skill taught|Habilidade/);
    assert.match(lines[1], /Authored only|sem venda/);
    assert.match(lines[2], pt ? /816 ou 817 ou 923/ : /816 or 817 or 923/);
    assert.match(lines[3], /\+6.*943/);
    assert.match(lines[4], /zero.*3.*Kefra/);
    const lesson = { name: 'Spell', slot: 19, itemId: 5017 };
    const master = mobLines({ level: 1, spawns: [], sells: [], drops: [], lessons: [lesson], stock: [lesson] }, pt);
    assert.equal(master.length, 2);
    assert.match(master[1], /Spell.*5017.*19/);
  });
}

test('L22 changed query, logout and expired cursor retire the old page', async () => {
  for (const mode of ['query', 'logout', 'rebuild']) {
    const held = Promise.withResolvers();
    const p = panel('en', url => url.includes('cursor=') ? held.promise : response([mob], 'next'));
    await p.search('Carb');
    p.buttons()[1].handlers.click();
    if (mode === 'query') {
      p.el('content-query').value = 'WYD Lottery';
      p.el('content-query').handlers.input();
    } else if (mode === 'logout') p.controller.reset();
    else held.reject({ code: 'invalid_cursor' });
    held.resolve(response([mob]));
    await flush();
    assert.equal(p.buttons().length, 0);
    if (mode === 'rebuild') assert.match(p.el('content-status').textContent, /Search again/);
  }
});
