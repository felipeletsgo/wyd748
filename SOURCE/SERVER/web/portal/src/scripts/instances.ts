import type { components } from '../lib/api.generated';
import { type API, type Explain, el } from './panel';
type View = components['schemas']['InstancesView'];
type Instance = components['schemas']['InstanceStatus'];

const states: Record<string, string> = {
  entry: 'entrada', admission: 'admissão', preparation: 'preparação', protection: 'proteção', combat: 'combate', lich_puzzle: 'enigma do Lich',
  corridors: 'corredores', final: 'final', big_cube_waiting: 'espera do Big Cube', big_cube_quiz: 'quiz do Big Cube',
  scored: 'pontuada', settling: 'gravando prêmios', settled: 'concluída', maintenance: 'manutenção', failed: 'falhou',
};

// The earliest upcoming deadline, labeled, or an empty string.
export function nextDeadline(instance: Instance, now: number) {
  const candidates: [string, string | null][] = [['fim do combate', instance.combatEnds], ['próxima etapa', instance.transitionAt],
    ['fim do quiz', instance.quizEnds], ['saída', instance.exitAt], ['fechamento', instance.hardDeadline], ['fim do horário', instance.scheduleEnd]];
  const upcoming = candidates.filter((c): c is [string, string] => !!c[1] && Date.parse(c[1]) > now)
    .sort((a, b) => Date.parse(a[1]) - Date.parse(b[1]));
  if (!upcoming.length) return '';
  const seconds = Math.round((Date.parse(upcoming[0][1]) - now) / 1000);
  return `${upcoming[0][0]} em ${seconds >= 60 ? `${Math.floor(seconds / 60)} min ${seconds % 60} s` : `${seconds} s`}`;
}

export function setupInstances(api: API, explain: Explain, onLocate?: (x: number, y: number) => void) {
  let busy = false;
  let generation = 0;

  function render(value: View) {
    const now = Date.parse(value.asOf);
    const rows = value.instances.map(instance => {
      const row = document.createElement('tr');
      const name = document.createElement('td'); name.textContent = instance.name || instance.configId;
      const id = document.createElement('small'); id.textContent = instance.runtimeId; name.append(id);
      row.append(name);
      const members = instance.members.map(m => `${m.name}${m.leader ? ' (líder)' : ''}`).join(', ');
      for (const value of [`${states[instance.state] ?? (instance.state || 'em andamento')} · etapa ${instance.stage}`,
        `${instance.members.length}${instance.maxPlayers ? `/${instance.maxPlayers}` : ''} ${members ? `· ${members}` : ''}`,
        `${instance.mobs} vivos${instance.bossSpawned ? ' · chefe apareceu' : ''}${instance.rewardGranted ? ' · prêmio entregue' : ''}`,
        nextDeadline(instance, now) || '—']) {
        const cell = document.createElement('td'); cell.textContent = value; row.append(cell);
      }
      const where = document.createElement('td');
      const locate = document.createElement('button'); locate.type = 'button'; locate.className = 'button subtle';
      locate.textContent = `${instance.x}, ${instance.y}`;
      locate.addEventListener('click', () => onLocate?.(instance.x, instance.y));
      where.append(locate); row.append(where);
      return row;
    });
    if (rows.length) el('instances-rows').replaceChildren(...rows);
    else {
      const cell = document.createElement('td'); cell.colSpan = 6; cell.className = 'empty'; cell.textContent = 'Nenhuma instância ativa.';
      const row = document.createElement('tr'); row.append(cell); el('instances-rows').replaceChildren(row);
    }
    el('instances-status').textContent = `Leitura de ${new Date(value.asOf).toLocaleString('pt-BR')}.`;
  }

  async function refresh() {
    if (busy) return;
    const current = generation;
    busy = true; el<HTMLButtonElement>('instances-refresh').disabled = true;
    try {
      const value = await api<View>('/staff/world/instances');
      if (current === generation) render(value);
    }
    catch (error) { if (current === generation) el('instances-status').textContent = explain(error); }
    finally {
      if (current === generation) { busy = false; el<HTMLButtonElement>('instances-refresh').disabled = false; }
    }
  }

  el('instances-refresh').addEventListener('click', () => void refresh());
  return { refresh, reset() {
    generation++;
    busy = false; el('instances-status').textContent = '';
    el<HTMLButtonElement>('instances-refresh').disabled = false;
    const cell = document.createElement('td'); cell.colSpan = 6; cell.className = 'empty'; cell.textContent = 'Não consultado.';
    const row = document.createElement('tr'); row.append(cell); el('instances-rows').replaceChildren(row);
  } };
}
