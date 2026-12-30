import type { components } from '../lib/api.generated';
import { type API, type Explain, el, oneRequest, text, waiting } from './panel';
type Status = components['schemas']['OXEventStatus'];
type Command = components['schemas']['OXEventCommand'];
type Result = components['schemas']['OXEventResult'];

const labels: Record<Command['action'], string> = {
  start: 'Iniciar o evento OX e abrir os portões',
  mode_on: 'Ligar o modo quiz',
  mode_off: 'Desligar o modo quiz',
  doors_lock: 'Trancar os portões do OX',
  doors_open: 'Abrir os portões do OX',
  result_x: 'Marcar o lado X como perdedor quando acabarem os 10 segundos de resposta',
  result_o: 'Marcar o lado O como perdedor quando acabarem os 10 segundos de resposta',
};

export function setupOXEvent(api: API, explain: Explain) {
  const path = '/staff/events/ox';
  const buttons: Record<Command['action'], string> = {
    start: 'ox-event-start',
    mode_on: 'ox-event-mode-on', mode_off: 'ox-event-mode-off', doors_lock: 'ox-event-doors-lock',
    doors_open: 'ox-event-doors-open', result_x: 'ox-event-result-x', result_o: 'ox-event-result-o',
  };
  let status: Status | undefined;
  const request = oneRequest(setControls);
  const messages: Record<string, string> = {
    ok: 'O servidor aplicou a mudança.',
    unchanged: 'A arena já estava assim.',
    doors_unavailable: 'Os portões do OX não estão carregados neste servidor.',
    questions_unavailable: 'As perguntas do Cubo não estão carregadas neste servidor.',
    busy: 'Uma entrada ou rodada do OX está sendo salva. Atualize antes de tentar de novo.',
    invalid_command: 'Operação inválida. Confira o motivo e tente de novo.',
    capability_required: 'Esta sessão não tem mais permissão para o evento OX.',
    server_maintenance: 'O servidor está em manutenção e não aceita mudanças.',
  };

  function setControls() {
    el<HTMLButtonElement>('ox-event-refresh').disabled = request.busy;
    el<HTMLInputElement>('ox-event-reason').disabled = request.busy;
    el<HTMLInputElement>('ox-event-channel').disabled = request.busy;
    const ready = !request.busy && !!status;
    el<HTMLButtonElement>(buttons.start).disabled = !ready || !!status?.quizMode || status?.doors !== 6;
    el<HTMLButtonElement>(buttons.mode_on).disabled = !ready || !!status?.quizMode;
    el<HTMLButtonElement>(buttons.mode_off).disabled = !ready || !status?.quizMode;
    const doors = ready && (status?.doors ?? 0) > 0;
    el<HTMLButtonElement>(buttons.doors_lock).disabled = !doors || !!status?.doorsLocked;
    el<HTMLButtonElement>(buttons.doors_open).disabled = !doors || !status?.doorsLocked;
    el<HTMLButtonElement>(buttons.result_x).disabled = !ready || status?.phase !== 'question';
    el<HTMLButtonElement>(buttons.result_o).disabled = !ready || status?.phase !== 'question';
  }

  const phases: Record<string, string> = { inactive: 'Parado', enrollment: 'Inscrição', question: 'Pergunta', waiting: 'Espera' };

  function render(value: Status) {
    status = value;
    text('ox-event-mode', value.quizMode ? 'Ligado (entrada só durante a inscrição)' : 'Desligado (o ticket não é gasto)');
    text('ox-event-doors', value.doors === 0 ? 'Indisponível' : value.doorsLocked ? 'Trancados' : 'Abertos');
    text('ox-event-players', `Lado X ${value.playersX}, lado O ${value.playersO}`);
    const deadline = value.endsAt ? `; a fase termina ${new Date(value.endsAt).toLocaleString('pt-BR')}` : '';
    text('ox-event-cycle', `${phases[value.phase] ?? value.phase}; pergunta ${value.round}/${value.questions}; ${value.participants} participantes${deadline}`);
    text('ox-event-asof', `Leitura de ${new Date(value.asOf).toLocaleString('pt-BR')}. O estado não se atualiza sozinho.`);
    setControls();
  }

  const refresh = () => request.run(() => api<Status>(path), value => {
    if (value.version !== 1) throw new Error('Invalid OX arena snapshot');
    render(value);
    text('ox-event-message', 'Estado da arena lido.');
  }, error => {
    status = undefined;
    text('ox-event-message', explain(error));
  });

  async function send(action: Command['action']) {
    if (request.busy || !status || el<HTMLButtonElement>(buttons[action]).disabled) return;
    const reason = el<HTMLInputElement>('ox-event-reason');
    if (!reason.reportValidity() || reason.value.trim().length < 3) return;
    const command: Command = { version: 1, operationId: crypto.randomUUID(), action, reason: reason.value.trim() };
    if (!window.confirm(`${labels[action]}?\nMotivo: ${command.reason}`)) return;
    text('ox-event-message', waiting);
    await request.run(() => api<Result>(path, 'POST', command), result => {
      if (result.operationId !== command.operationId || result.status.version !== 1 || !Object.hasOwn(messages, result.code)) throw new Error('Invalid OX arena receipt');
      render(result.status);
      const override = result.code === 'ok' && (action === 'result_x' || action === 'result_o')
        ? ' Lado perdedor escolhido; ele vale no fim dos 10 segundos de resposta.' : '';
      text('ox-event-message', messages[result.code] + override);
    }, error => {
      status = undefined;
      text('ox-event-message', `${explain(error)} Resultado não confirmado; atualize a arena antes de tentar de novo.`);
    });
  }

  el('ox-event-refresh').addEventListener('click', () => void refresh());
  for (const action of Object.keys(buttons) as Command['action'][]) {
    el(buttons[action]).addEventListener('click', () => void send(action));
  }

  return { refresh, reset() {
    request.reset(); status = undefined;
    el<HTMLInputElement>('ox-event-reason').value = '';
    for (const id of ['ox-event-mode', 'ox-event-doors', 'ox-event-players', 'ox-event-cycle']) text(id, 'Não consultado');
    text('ox-event-message', ''); text('ox-event-asof', 'Sem atualização automática.');
    setControls();
  } };
}
