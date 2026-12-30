import { validDrop } from './command-status';
import type { components } from '../lib/api.generated';
import { type API, type Explain, confirmedCommands, el, text } from './panel';
type Status = components['schemas']['GlobalDropStatus'];
type Command = components['schemas']['GlobalDropCommand'];

export function setupGlobalDrop(api: API, explain: Explain) {
  const formatCount = new Intl.NumberFormat('pt-BR');
  const unresolvedLabel = 'sem confirmação';
  const messages: Record<string, string> = {
    ok: 'Operação confirmada pelo servidor.',
    stale_event: 'O evento ou o servidor mudou. Confira o estado atual antes de enviar outra operação.',
    event_active: 'Já existe um evento ativo. Encerre antes de iniciar outro.',
    event_inactive: 'Este evento já acabou.',
    unknown_item: 'ID do item não existe no catálogo do servidor.',
    invalid_command: 'Configuração inválida. Confira o item, a chance, os limites e o motivo.',
    operation_conflict: 'Identificador já usado com outra configuração. Confira o estado atual.',
    operation_capacity: 'Limite de operações atingido. Não dá para iniciar outro evento; o ativo ainda pode ser encerrado.',
    event_id_unavailable: 'Não foi possível gerar o identificador do evento. Tente uma nova operação.',
    capability_required: 'Esta sessão não tem mais permissão para controlar este evento.',
    server_maintenance: 'O servidor está em manutenção e não aceita mudanças.',
    channel_unavailable: 'Um canal não respondeu, então o evento não começou. Confira os canais e atualize.',
  };
  function buttons() {
    el<HTMLFieldSetElement>('event-settings').disabled = panel.locked || !panel.status || panel.status.active;
    el<HTMLButtonElement>('event-start').disabled = panel.locked || !panel.status || panel.status.active;
    el<HTMLButtonElement>('event-stop').disabled = panel.locked || !panel.status?.active;
    el<HTMLButtonElement>('event-refresh').disabled = panel.busy;
    el<HTMLButtonElement>('event-retry').hidden = !panel.pending;
    el<HTMLButtonElement>('event-retry').disabled = panel.busy;
    el<HTMLInputElement>('event-reason').disabled = panel.locked;
  }
  function render(value: Status) {
    if (!validDrop(value)) throw new Error('Invalid status');
    const ended = { time: 'acabou o tempo', quantity: 'acabou a quantidade', manual: 'encerrado pela equipe', '': '' };
    const missing = value.missingChannels?.length ? ` · sem resposta do canal ${value.missingChannels.join(', ')}` : '';
    const active = value.channels?.length ? `Ativo no canal ${value.channels.join(', ')}` : 'Ativo';
    text('event-state', (value.active ? active : value.eventId ? `Encerrado · ${ended[value.endedBy] ?? value.endedBy}` : 'Nenhum evento iniciado') + missing);
    text('event-item', value.itemId ? `${value.itemId} · ${value.itemName} · ${value.ratePercent}%` : '—');
    text('event-count', `${value.dropped.toLocaleString('pt-BR')} / ${value.maxDrops ? value.maxDrops.toLocaleString('pt-BR') : 'sem limite de quantidade'}`);
    const reserved = formatCount.format(value.reserved ?? 0);
    const unresolved = value.unresolved ?? 0;
    text('event-reserved', unresolved ? `${reserved} (${formatCount.format(unresolved)} ${unresolvedLabel})` : reserved);
    text('event-end', value.endsAt ? new Date(value.endsAt).toLocaleString('pt-BR') : 'Sem limite de tempo');
    text('event-asof', `Leitura de ${new Date(value.asOf).toLocaleString('pt-BR')}${value.actor ? ` · iniciado por ${value.actor}` : ''}. Use Atualizar para ler de novo.`);
    panel.status = value;
    buttons();
  }
  const panel = confirmedCommands<Status, Command>({ api, explain, messages, path: '/staff/events/global-drop', prefix: 'event',
    loaded: 'Estado lido.', replayed: 'Resultado recuperado sem repetir a operação.',
    controls: buttons, show: render, unavailable: () => text('event-state', 'Dados do evento indisponíveis') });

  function prepare(action: 'start' | 'stop') {
    const { status } = panel;
    if (panel.locked || !status) return;
    const reason = el<HTMLInputElement>('event-reason');
    if (!reason.reportValidity()) return;
    const number = (id: string) => Number(el<HTMLInputElement>(id).value);
    const c: Command = { version: 1, operationId: crypto.randomUUID(), epoch: status.epoch, expectedEventId: status.eventId,
      action, reason: reason.value.trim(), itemId: 0, ratePercent: 0, maxDrops: 0, durationSeconds: 0 };
    if (action === 'start') {
      c.itemId = number('event-item-id'); c.ratePercent = number('event-rate'); c.maxDrops = number('event-max'); c.durationSeconds = number('event-minutes') * 60;
      if (!c.maxDrops && !c.durationSeconds) { text('event-message', 'Informe um limite de quantidade ou de tempo.'); return; }
    }
    const detail = action === 'start' ? `Iniciar o drop global do item ${c.itemId} com chance de ${c.ratePercent}%?\nQuantidade: ${c.maxDrops || 'sem limite'} · Minutos: ${c.durationSeconds / 60 || 'sem limite'}` : `Encerrar o drop global do item ${status.itemId} (${status.itemName})?`;
    if (!window.confirm(`${detail}\nMotivo: ${c.reason}`)) return;
    void panel.send(c);
  }
  el<HTMLFormElement>('event-form').addEventListener('submit', event => { event.preventDefault(); prepare('start'); });
  el('event-stop').addEventListener('click', () => prepare('stop'));
  el('event-refresh').addEventListener('click', () => void panel.refresh());
  el('event-retry').addEventListener('click', () => void panel.send());
  return { refresh: panel.refresh, reset() {
    panel.reset();
    text('event-state', 'Aguardando consulta');
    for (const id of ['event-item', 'event-count', 'event-reserved', 'event-end']) text(id, '—');
    text('event-asof', 'Sem atualização automática.');
    buttons();
  } };
}
