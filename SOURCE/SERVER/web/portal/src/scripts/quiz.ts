import { validQuiz } from './command-status';
import type { components } from '../lib/api.generated';
import { type API, type Explain, confirmedCommands, el, text } from './panel';
type Status = components['schemas']['QuizStatus'];
type Command = components['schemas']['QuizCommand'];

export function setupQuiz(api: API, explain: Explain) {
  const messages: Record<string, string> = {
    ok: 'Operação confirmada pelo servidor.',
    stale_event: 'O evento ou o servidor mudou. Confira o estado atual antes de enviar outra operação.',
    event_active: 'Já existe um evento ativo. Encerre antes de iniciar outro.',
    event_inactive: 'Este evento já acabou.',
    event_busy: 'Um prêmio ainda está sendo salvo. Aguarde e tente encerrar de novo.',
    unknown_item: 'ID do item não existe no catálogo do servidor.',
    invalid_command: 'Configuração inválida. Confira o item, a quantidade, a duração e o motivo.',
    operation_conflict: 'Identificador já usado com outra configuração. Confira o estado atual.',
    operation_capacity: 'Limite de operações desta execução atingido. Não dá para iniciar outro evento; o ativo ainda pode ser encerrado.',
    capability_required: 'Esta sessão não tem mais permissão para controlar este evento.',
    event_id_unavailable: 'Não foi possível gerar o identificador do evento. Tente uma nova operação.',
    server_maintenance: 'O servidor está em manutenção e não aceita mudanças.',
    channel_unavailable: 'Um canal não respondeu, então o evento não começou. Confira os canais e atualize.',
  };
  function buttons() {
    el<HTMLFieldSetElement>('quiz-settings').disabled = panel.locked || !panel.status || panel.status.active;
    el<HTMLButtonElement>('quiz-start').disabled = panel.locked || !panel.status || panel.status.active;
    el<HTMLButtonElement>('quiz-stop').disabled = panel.locked || !panel.status?.active;
    el<HTMLButtonElement>('quiz-refresh').disabled = panel.busy;
    el<HTMLButtonElement>('quiz-retry').hidden = !panel.pending;
    el<HTMLButtonElement>('quiz-retry').disabled = panel.busy;
    el<HTMLInputElement>('quiz-reason').disabled = panel.locked;
  }
  function render(value: Status) {
    if (!validQuiz(value)) throw new Error('Invalid status');
    const ended = { time: 'acabou o tempo', quantity: 'acabou a quantidade', manual: 'encerrado pela equipe', '': '' };
    const missing = value.missingChannels?.length ? ` · sem resposta do canal ${value.missingChannels.join(', ')}` : '';
    const active = value.channels?.length ? `Ativo no canal ${value.channels.join(', ')}` : 'Ativo';
    text('quiz-state', (value.active ? active : value.eventId ? `Encerrado · ${ended[value.endedBy] ?? value.endedBy}` : 'Nenhum evento iniciado') + missing);
    text('quiz-item', value.itemId ? `${value.itemId} · ${value.itemName} · ${value.rewardQuantity} por resposta certa` : '—');
    text('quiz-count', `${value.rounds} perguntas · ${value.correct} certas · ${value.rewarded} premiadas · ${value.deliveryFailures} falhas de entrega`);
    text('quiz-end', value.endsAt ? new Date(value.endsAt).toLocaleString('pt-BR') : '—');
    text('quiz-next', value.active && value.nextRoundAt ? new Date(value.nextRoundAt).toLocaleTimeString('pt-BR') : '—');
    text('quiz-asof', `Leitura de ${new Date(value.asOf).toLocaleString('pt-BR')}${value.actor ? ` · iniciado por ${value.actor}` : ''}. Use Atualizar para ler de novo.`);
    panel.status = value;
    buttons();
  }
  const panel = confirmedCommands<Status, Command>({ api, explain, messages, path: '/staff/events/quiz', prefix: 'quiz',
    loaded: 'Estado lido.', replayed: 'Resultado recuperado sem repetir a operação.',
    controls: buttons, show: render, unavailable: () => text('quiz-state', 'Dados do evento indisponíveis') });

  function prepare(action: 'start' | 'stop') {
    const { status } = panel;
    if (panel.locked || !status) return;
    const reason = el<HTMLInputElement>('quiz-reason');
    if (!reason.reportValidity()) return;
    const number = (id: string) => Number(el<HTMLInputElement>(id).value);
    const c: Command = { version: 1, operationId: crypto.randomUUID(), epoch: status.epoch, expectedEventId: status.eventId,
      action, reason: reason.value.trim(), itemId: 0, rewardQuantity: 0, durationSeconds: 0 };
    if (action === 'start') {
      c.itemId = number('quiz-item-id'); c.rewardQuantity = number('quiz-quantity'); c.durationSeconds = number('quiz-minutes') * 60;
    }
    const detail = action === 'start' ? `Iniciar um quiz de ${c.durationSeconds / 60} minutos?\nPrêmio por resposta certa: ${c.rewardQuantity} unidade(s) do item ${c.itemId}. Uma pergunta por minuto, com 10 segundos para responder.` : `Encerrar o quiz e fechar a pergunta atual?`;
    if (!window.confirm(`${detail}\nMotivo: ${c.reason}`)) return;
    void panel.send(c);
  }
  el<HTMLFormElement>('quiz-form').addEventListener('submit', event => { event.preventDefault(); prepare('start'); });
  el('quiz-stop').addEventListener('click', () => prepare('stop'));
  el('quiz-refresh').addEventListener('click', () => void panel.refresh());
  el('quiz-retry').addEventListener('click', () => void panel.send());
  return { refresh: panel.refresh, reset() {
    panel.reset();
    text('quiz-state', 'Aguardando consulta');
    for (const id of ['quiz-item', 'quiz-count', 'quiz-end', 'quiz-next']) text(id, '—');
    text('quiz-asof', 'Sem atualização automática.');
    buttons();
  } };
}
