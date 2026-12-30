import type { components } from '../lib/api.generated';
import { type API, type Explain, el, oneRequest, text, waiting } from './panel';
type Status = components['schemas']['ColosseumStatus'];
type Command = components['schemas']['ColosseumCommand'];
type Result = components['schemas']['ColosseumResult'];

export function setupColosseum(api: API, explain: Explain) {
  const path = '/staff/events/colosseum';
  const messages: Record<Result['code'], string> = {
    ok: 'O servidor iniciou o nível escolhido.',
    invalid_command: 'Operação inválida. Atualize e confira o motivo.',
    capability_required: 'Esta sessão não pode controlar o Coliseu.',
    server_maintenance: 'O servidor está em manutenção.',
    event_disabled: 'O Coliseu está desligado ou indisponível.',
    stale_event: 'O evento mudou. Confira o estado atual antes de tentar de novo.',
    operation_conflict: 'Este identificador já foi usado em outro comando.',
    operation_capacity: 'O limite de comandos desta execução foi atingido.',
    event_active: 'Outro nível do Coliseu já está rodando.',
    event_busy: 'A saída dos jogadores ainda está sendo salva. Aguarde e atualize.',
    already_started: 'Este nível já começou hoje.',
    schedule_passed: 'Este nível só pode ser adiantado antes do horário marcado.',
  };
  let status: Status | undefined;
  const request = oneRequest(setControls);

  function setControls() {
    el<HTMLButtonElement>('colosseum-refresh').disabled = request.busy;
    el<HTMLInputElement>('colosseum-reason').disabled = request.busy;
    el<HTMLInputElement>('colosseum-channel').disabled = request.busy;
    el<HTMLSelectElement>('colosseum-tier').disabled = request.busy;
    const selected = status?.schedule.find(entry => entry.tier === el<HTMLSelectElement>('colosseum-tier').value);
    el<HTMLButtonElement>('colosseum-start').disabled = request.busy || !status?.enabled || status.active || status.pendingExits > 0 ||
      !selected || selected.claimed || Date.parse(selected.startsAt) <= Date.parse(status.asOf);
  }

  function render(value: Status) {
    if (value.version !== 1 || !Array.isArray(value.schedule) || (value.enabled && (value.epoch.length !== 32 || value.schedule.length !== 3))) {
      throw new Error('Invalid Colosseum snapshot');
    }
    status = value;
    const display = (date: string) => new Date(date).toLocaleString('pt-BR', { timeZone: value.timezone });
    text('colosseum-schedule', value.enabled ? `${value.timezone}: ${value.schedule.map(entry => `${entry.tier} ${display(entry.startsAt)}${entry.claimed ? ' (já começou)' : ''}`).join(' · ')}` : 'Coliseu indisponível.');
    text('colosseum-state', value.active ? `Nível ${value.tier} em andamento · etapa ${value.stage} · termina ${display(value.endsAt!)}` : `Parado · ${value.pendingExits} saída(s) de jogador pendente(s).`);
    text('colosseum-asof', `Leitura de ${new Date(value.asOf).toLocaleString('pt-BR')}. Sem atualização automática.`);
    setControls();
  }

  const refresh = () => request.run(() => api<Status>(path), value => {
    render(value);
    text('colosseum-message', 'Agenda lida.');
  }, error => {
    status = undefined;
    text('colosseum-message', explain(error));
  });

  async function start() {
    if (request.busy || !status || el<HTMLButtonElement>('colosseum-start').disabled) return;
    const reason = el<HTMLInputElement>('colosseum-reason');
    if (!reason.reportValidity() || reason.value.trim().length < 3) return;
    const tier = el<HTMLSelectElement>('colosseum-tier').value as Command['tier'];
    const command: Command = { version: 1, operationId: crypto.randomUUID(), epoch: status.epoch,
      expectedRevision: status.revision, tier, reason: reason.value.trim() };
    if (!window.confirm(`Iniciar o Coliseu ${tier} agora, por 12 minutos, no lugar da sessão marcada para hoje?\nMotivo: ${command.reason}`)) return;
    text('colosseum-message', waiting);
    await request.run(() => api<Result>(path, 'POST', command), result => {
      if (result.operationId !== command.operationId || !Object.hasOwn(messages, result.code)) throw new Error('Invalid Colosseum receipt');
      render(result.status);
      text('colosseum-message', result.replayed ? 'Este comando já tinha sido processado; nenhum evento novo começou. Confira o estado atual.' : messages[result.code]);
    }, error => {
      status = undefined;
      text('colosseum-message', `${explain(error)} Resultado não confirmado; atualize a agenda antes de tentar de novo.`);
    });
  }

  el('colosseum-refresh').addEventListener('click', () => void refresh());
  el('colosseum-start').addEventListener('click', () => void start());
  el('colosseum-tier').addEventListener('change', setControls);
  return { refresh, reset() {
    request.reset(); status = undefined;
    el<HTMLInputElement>('colosseum-reason').value = '';
    text('colosseum-schedule', 'Agenda não consultada.'); text('colosseum-state', 'Estado não consultado.');
    text('colosseum-message', ''); text('colosseum-asof', 'Sem atualização automática.'); setControls();
  } };
}
