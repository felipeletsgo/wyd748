import type { components } from '../lib/api.generated';

type Schema = components['schemas'];

export function commandCopy() {
  const pt = (document.documentElement.lang || globalThis.navigator?.language || 'en').toLowerCase().startsWith('pt');
  return pt ? {
    stale: 'Dados desatualizados. Atualize antes de enviar outro comando.',
    retry: 'Resultado não confirmado. Tente novamente com o mesmo identificador sem recarregar a página.',
    revision: 'Revisão',
    conflict: 'O estado do chefe mudou. Confira a versão exibida.',
  } : {
    stale: 'Stale data. Refresh before sending another command.',
    retry: 'Outcome not confirmed. Use Retry to keep the same identifier without reloading the page.',
    revision: 'Revision',
    conflict: 'Boss state changed. Review the displayed revision.',
  };
}

export function checkReceipt(result: { operationId: string; code: string }, id: string, messages: Record<string, string>) {
  if (result?.operationId !== id || typeof result.code !== 'string' || !Object.hasOwn(messages, result.code)) {
    throw new Error('Invalid command receipt');
  }
}

const time = (value: unknown) => typeof value === 'string' && Number.isFinite(Date.parse(value));
const optionalTime = (value: unknown) => value === null || time(value);
const count = (value: number) => Number.isSafeInteger(value) && value >= 0;

function snapshot(value: { version: number; asOf: string }) {
  return value?.version === 1 && time(value.asOf);
}

export function validDoor(value: Schema['PvPDoorStatus']) {
  return snapshot(value) && typeof value.locked === 'boolean' && typeof value.available === 'boolean' &&
    count(value.x) && count(value.y);
}

export function validRecovery(value: Schema['PersistenceRecoveryStatus']) {
  return snapshot(value) && count(value.released) && Array.isArray(value.quarantined) &&
    value.quarantined.every(op => op && count(op.id) && count(op.channel) && op.channel <= 255 &&
      time(op.since) && typeof op.shared === 'boolean' && typeof op.checkable === 'boolean' &&
      Array.isArray(op.accounts) && op.accounts.every(account => typeof account === 'string') &&
      (op.lastStatus === undefined || ['committed', 'aborted', 'in progress', 'unknown', 'read_error'].includes(op.lastStatus)));
}

function versioned(value: { version: number; asOf: string; epoch: string }) {
  return snapshot(value) && typeof value.epoch === 'string' && /^[0-9a-f]{32}$/i.test(value.epoch);
}

export function validBosses(value: Schema['BossesStatus']) {
  if (!versioned(value) || !Array.isArray(value.bosses)) return false;
  const ids = new Set<string>();
  for (const boss of value.bosses) {
    if (!boss || typeof boss.id !== 'string' || !boss.id || ids.has(boss.id) ||
        typeof boss.name !== 'string' || typeof boss.alive !== 'boolean' || !optionalTime(boss.respawnAt) ||
        ![boss.revision, boss.mobId, boss.hp, boss.maxHp, boss.x, boss.y, boss.spawnX, boss.spawnY, boss.phase].every(count)) return false;
    ids.add(boss.id);
  }
  return true;
}

function event(value: Schema['QuizStatus'] | Schema['GlobalDropStatus']) {
  return versioned(value) && typeof value.active === 'boolean' && typeof value.eventId === 'string' &&
    typeof value.actor === 'string' && typeof value.itemName === 'string' && count(value.itemId) &&
    optionalTime(value.startedAt) && optionalTime(value.endsAt) &&
    (!value.active || (!!value.eventId && value.startedAt !== null && !value.endedBy));
}

export function validQuiz(value: Schema['QuizStatus']) {
  return event(value) && ['', 'time', 'manual'].includes(value.endedBy) &&
    optionalTime(value.nextRoundAt) && optionalTime(value.roundClosesAt) &&
    [value.rewardQuantity, value.rounds, value.correct, value.rewarded, value.deliveryFailures].every(count);
}

export function validDrop(value: Schema['GlobalDropStatus']) {
  return event(value) && ['', 'time', 'manual', 'quantity'].includes(value.endedBy) &&
    [value.ratePercent, value.maxDrops, value.dropped, value.reserved, value.unresolved].every(count) &&
    value.ratePercent <= 100;
}
