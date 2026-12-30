import { test } from 'node:test';
import assert from 'node:assert/strict';
import { loadPanel } from './panel-script.mjs';

const { itemLines, mobLines } = loadPanel('content-index', {});

test('startup references distinguish channel, reservation and authored data', () => {
  const boot = [{ channel: 2, npc: 'Wolf', slot: 3, itemId: 412, kind: 'drop', source: 'reserved', owners: ['rune_track'] }];
  const item = itemLines({ boot, soldBy: [], droppedBy: [], quests: [] });
  const mob = mobLines({ boot, spawns: [], drops: [], sells: [] });
  assert.deepEqual(item, mob.slice(0, item.length));
  assert.match(item[1], /Canal 2.*Reservado.*rune_track.*412.*3/);
  assert.match(item[2], /original/);
});

test('authored-only stock stays visible after replacement', () => {
  const lines = itemLines({ boot: [], soldBy: [{ npc: 'Aki', slot: 7 }], droppedBy: [], quests: [] });
  assert.match(lines[0], /Sem registros/);
  assert.match(lines[2], /Aki.*7/);
});
