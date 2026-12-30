import { commandCopy, validBosses } from './command-status';
import type { components } from '../lib/api.generated';
import { type API, type Explain, confirmedCommands, el, text } from './panel';
type Status = components['schemas']['BossesStatus'];
type Boss = components['schemas']['BossStatus'];
type Command = components['schemas']['BossesCommand'];

export function setupBosses(api: API, explain: Explain) {
  const copy = commandCopy();
  const messages: Record<string, string> = {
    ok: 'O servidor invocou o chefe.',
    stale_boss: copy.conflict,
    boss_alive: 'O chefe já está vivo e não foi duplicado.',
    unknown_boss: 'Este chefe não está mais na configuração carregada.',
    spawn_failed: 'O servidor não conseguiu invocar o chefe. O horário de nascimento não mudou.',
    invalid_command: 'Operação inválida. Confira o motivo e consulte de novo.',
    operation_conflict: 'Este identificador já foi usado em outra operação. Confira o estado atual.',
    operation_capacity: 'Limite de operações desta execução atingido. Reinicie o servidor antes de invocar outros chefes.',
    capability_required: 'Esta sessão não tem mais permissão para invocar chefes.',
    server_maintenance: 'O servidor está em manutenção e não aceita mudanças.',
  };

  function setControls() {
    el<HTMLButtonElement>('bosses-refresh').disabled = panel.busy;
    el<HTMLButtonElement>('bosses-retry').hidden = !panel.pending;
    el<HTMLButtonElement>('bosses-retry').disabled = panel.busy;
    el<HTMLInputElement>('bosses-reason').disabled = panel.locked;
    // A new channel drops the pending command, so it waits for the answer.
    el<HTMLInputElement>('bosses-channel').disabled = panel.locked;
    document.querySelectorAll<HTMLButtonElement>('[data-boss-summon]').forEach(button => {
      const boss = panel.status?.bosses.find(item => item.id === button.dataset.bossSummon);
      button.disabled = panel.locked || !boss || boss.alive;
    });
  }

  function respawnLabel(boss: Boss) {
    if (boss.alive) return '—';
    if (!boss.respawnAt) return 'Sem horário';
    const at = new Date(boss.respawnAt);
    const remaining = Math.max(0, at.getTime() - Date.now());
    const totalSeconds = Math.ceil(remaining / 1000);
    const minutes = Math.floor(totalSeconds / 60);
    const seconds = totalSeconds % 60;
    return `${at.toLocaleString('pt-BR')} · em ${minutes} min ${seconds} s`;
  }

  function appendCell(row: HTMLTableRowElement, value: string, small?: string) {
    const cell = document.createElement('td');
    cell.textContent = value;
    if (small) {
      const detail = document.createElement('small');
      detail.textContent = small;
      cell.appendChild(detail);
    }
    row.appendChild(cell);
    return cell;
  }

  function render(value: Status) {
    if (!validBosses(value)) throw new Error('Invalid status');
    const body = el<HTMLTableSectionElement>('bosses-body');
    const rows: HTMLTableRowElement[] = [];
    if (!value.bosses.length) {
      const row = document.createElement('tr');
      const cell = document.createElement('td');
      cell.className = 'empty'; cell.colSpan = 7; cell.textContent = 'Nenhum chefe configurado.';
      row.appendChild(cell); rows.push(row);
    }
    for (const boss of value.bosses) {
      const row = document.createElement('tr');
      appendCell(row, boss.name || boss.id, boss.id);
      const details = [copy.revision + ' ' + boss.revision];
      if (boss.alive) details.push('Mob ' + boss.mobId);
      if (boss.alive && boss.phase) details.push('fase ' + boss.phase);
      appendCell(row, boss.alive ? 'Vivo' : 'Morto', details.join(' · '));
      appendCell(row, boss.alive ? `${boss.hp.toLocaleString('pt-BR')} / ${boss.maxHp.toLocaleString('pt-BR')}` : `0 / ${boss.maxHp.toLocaleString('pt-BR')}`);
      appendCell(row, boss.alive ? `${boss.x}, ${boss.y}` : '—');
      appendCell(row, `${boss.spawnX}, ${boss.spawnY}`);
      appendCell(row, respawnLabel(boss));
      const action = appendCell(row, '');
      const button = document.createElement('button');
      button.type = 'button'; button.className = 'button subtle boss-summon';
      button.dataset.bossSummon = boss.id; button.textContent = boss.alive ? 'Já está vivo' : 'Invocar chefe';
      action.replaceChildren(button);
      rows.push(row);
    }
    body.replaceChildren(...rows);
    text('bosses-asof', `Leitura de ${new Date(value.asOf).toLocaleString('pt-BR')}. O estado não se atualiza sozinho.`);
    panel.status = value;
    setControls();
  }

  const panel = confirmedCommands<Status, Command>({ api, explain, messages, path: '/staff/bosses', prefix: 'bosses',
    loaded: 'Estado dos chefes lido.', replayed: 'Resultado recuperado sem repetir a invocação.',
    controls: setControls, show: render });

  function prepare(bossId: string) {
    const { status } = panel;
    if (panel.locked || !status) return;
    const boss = status.bosses.find(item => item.id === bossId);
    if (!boss || boss.alive) return;
    const reason = el<HTMLInputElement>('bosses-reason');
    if (!reason.reportValidity()) return;
    const command: Command = { version: 1, operationId: crypto.randomUUID(), epoch: status.epoch, bossId: boss.id,
      expectedRevision: boss.revision, action: 'summon', reason: reason.value.trim() };
    if (!window.confirm(`Invocar ${boss.name || boss.id} em ${boss.spawnX}, ${boss.spawnY}?\nMotivo: ${command.reason}`)) return;
    void panel.send(command);
  }

  el('bosses-body').addEventListener('click', event => {
    const target = event.target;
    if (target instanceof HTMLButtonElement && target.dataset.bossSummon) prepare(target.dataset.bossSummon);
  });
  el('bosses-refresh').addEventListener('click', () => void panel.refresh());
  el('bosses-retry').addEventListener('click', () => void panel.send());

  return { refresh: panel.refresh, reset() {
    panel.reset();
    el('bosses-body').innerHTML = '<tr><td class="empty" colspan="7"><span>◇</span>Aguardando consulta<small>Use Atualizar chefes para carregar o estado atual.</small></td></tr>';
    text('bosses-asof', 'Sem atualização automática.');
    setControls();
  } };
}
