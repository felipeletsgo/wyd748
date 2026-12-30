import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import test from 'node:test';
import { loadPanel } from './panel-script.mjs';


test('Player filters mirror the server bounds and combinations', () => {
  const { playerFilters } = loadPanel('player-filters', {});
  assert.deepEqual({ ...playerFilters({ minLevel: ' 10 ', class: '0', x: '', guild: '' }).filters }, { minLevel: '10', class: '0' });
  assert.deepEqual({ ...playerFilters({ x: '2100', y: '2100', radius: '16' }).filters }, { x: '2100', y: '2100', radius: '16' });
  for (const bad of [{ minLevel: '0' }, { class: '256' }, { guild: '1.5' }, { x: '1', y: '1' }, { radius: '3' }, { minLevel: '30', maxLevel: '20' }]) {
    assert.ok(playerFilters(bad).error, JSON.stringify(bad));
  }
});

test('Sparkline scales into the box and keeps flat zero series on the baseline', () => {
  const { sparkline, charts } = loadPanel('runtime-charts', {});
  assert.equal(sparkline([], 240, 46), '');
  assert.equal(sparkline([0, 10, 5], 240, 46), '0.0,46.0 120.0,0.0 240.0,23.0');
  assert.equal(sparkline([0, 0], 240, 46), '0.0,46.0 240.0,46.0');
  const lag = charts.find(chart => chart.title === 'Atraso do loop p99');
  assert.equal(lag.format(1000001), '>1000 ms');
  assert.equal(lag.format(5000), '5 ms');
});

test('Diagnostic charts read transport, pool, persistence and channel groups', () => {
  const { charts } = loadPanel('runtime-charts', {});
  const value = title => charts.find(chart => chart.title === title).value;
  const point = {
    transport: { closes: { output_overflow: 2, peer_closed: 5 }, waitP99Micros: 25000 },
    pool: { acquireMeanMicros: 900 }, critical: { pending: 3 },
    channels: [{ heartbeatAgeMicros: 400 }, { heartbeatAgeMicros: 1200 }],
  };
  assert.equal(value('Desconexões')(point), 7);
  assert.equal(value('Estouros da fila de saída')(point), 2);
  assert.equal(value('Espera da fila de saída p99')(point), 25000);
  assert.equal(value('Espera do pool do banco (média)')(point), 900);
  assert.equal(value('Gravações críticas pendentes')(point), 3);
  assert.equal(value('Idade do heartbeat do game loop')(point), 1200);
  // Points recorded before an upgrade have no diagnostic groups.
  for (const chart of charts.slice(6)) assert.equal(chart.value({}), 0, chart.title);
});

test('The staff panel has one language and its labels are in the page', () => {
  const admin = readFileSync(new URL('../src/pages/admin/index.astro', import.meta.url), 'utf8');
  assert.match(admin, /<html lang="pt-BR">/);
  const folder = new URL('../src/scripts/', import.meta.url);
  const setups = readFileSync(new URL('admin.ts', folder), 'utf8').matchAll(/from '\.\/([a-z-]+)'/g);
  const names = ['admin', 'command-status', ...Array.from(setups, match => match[1])];
  assert.ok(names.length > 25 && names.every(name => readdirSync(folder).includes(`${name}.ts`)));
  for (const name of names) {
    assert.doesNotMatch(readFileSync(new URL(`${name}.ts`, folder), 'utf8'), /'en-US'|navigator\??\.language|documentElement\??\.lang/, name);
  }
  const labels = {
    EconomyHistory: ['economy-totals-title">Somas dos eventos antigos', 'economy-totals-day">DIA (UTC)'],
    GlobalDrop: ['event-reserved-label">Vagas reservadas'],
    NPCEditor: ['npc-review-title">Alterações por canal', 'npc-review-label">Conferi os valores atuais'],
    PremiumShop: ['premium-category-heading">Categoria', 'donate-pending-label">Créditos pendentes'],
    WorldMap: ['world-group-label">Espaço nesta consulta'],
  };
  for (const [name, texts] of Object.entries(labels)) {
    const page = readFileSync(new URL(`../src/components/${name}.astro`, import.meta.url), 'utf8');
    for (const text of texts) assert.ok(page.includes(text), `${name}: ${text}`);
  }
});
