import { test } from 'node:test';
import assert from 'node:assert/strict';
import { itemLines, mobLines } from '../src/scripts/content-index.ts';

test('startup references distinguish channel, reservation and authored data', () => {
  const boot = [{ channel: 2, npc: 'Wolf', slot: 3, itemId: 412, kind: 'drop', source: 'reserved', owners: ['rune_track'] }];
  for (const pt of [true, false]) {
    const item = itemLines({ boot, soldBy: [], droppedBy: [], quests: [] }, pt);
    const mob = mobLines({ boot, spawns: [], drops: [], sells: [] }, pt);
    assert.deepEqual(item, mob.slice(0, item.length));
    assert.match(item[1], pt ? /Canal 2.*Reservado.*rune_track.*412.*3/ : /Channel 2.*Reserved.*rune_track.*412.*3/);
    assert.match(item[2], pt ? /original/ : /Authored/);
  }
});

test('authored-only stock stays visible after replacement', () => {
  for (const pt of [true, false]) {
    const lines = itemLines({ boot: [], soldBy: [{ npc: 'Aki', slot: 7 }], droppedBy: [], quests: [] }, pt);
    assert.match(lines[0], pt ? /Sem registros/ : /No startup/);
    assert.match(lines[2], /Aki.*7/);
  }
});
