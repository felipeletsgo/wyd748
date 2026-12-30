import type { components } from '../lib/api.generated';
import { type API, type Explain, el, text } from './panel';
type Status = components['schemas']['ShutdownStatus'];
type Command = components['schemas']['ShutdownCommand'];
type Result = components['schemas']['ShutdownResult'];

const outcomes: Record<Result['code'], string> = {
  ok: 'O servidor confirmou a operação.',
  capability_required: 'Permissão retirada ou sessão vencida. Entre de novo.',
  server_maintenance: 'O servidor já está desligando.',
  operation_conflict: 'Este identificador já foi usado em outro comando.',
  operation_capacity: 'O limite de comandos desta execução foi atingido.',
  shutdown_unavailable: 'Este servidor não consegue agendar um desligamento.',
  already_scheduled: 'Já existe uma manutenção agendada.',
  not_scheduled: 'Nenhuma manutenção agendada.',
  stale_plan: 'O agendamento mudou. Revise o plano atual e confirme novamente.',
  already_started: 'O desligamento já começou e não pode mais ser cancelado.',
};

export function maintenanceConfirmation(action: 'schedule' | 'reschedule', mode: 'restart' | 'shutdown',
  minutes: number, reason: string): string {
  const restart = mode === 'restart';
  const verb = action === 'schedule' ? 'Agendar' : 'Reagendar';
  const operation = restart ? 'reinício' : 'desligamento';
  const question = verb + ' o ' + operation + ' do servidor em ' + minutes + ' min?';
  const warning = 'O servidor vai avisar todos os jogadores online e salvar o progresso de cada um.';
  const effect = restart
    ? 'O gerenciador de serviços vai reiniciar o servidor.'
    : 'O servidor ficará offline até que alguém o inicie novamente.';
  return [question, warning, effect, 'Motivo: ' + reason].join('\n');
}

// Compare whole seconds and fractional digits separately. Date truncates nanoseconds.
function maintenanceSeconds(at: string, asOf: string) {
  function parts(value: string) {
    const match = /^(.+T\d\d:\d\d:\d\d)(?:\.(\d{1,9}))?(Z|[+-]\d\d:\d\d)$/.exec(value);
    if (!match) throw new Error('Invalid maintenance timestamp');
    const seconds = Date.parse(match[1] + match[3]) / 1000;
    if (!Number.isFinite(seconds)) throw new Error('Invalid maintenance timestamp');
    return { seconds, nanos: Number((match[2] ?? '').padEnd(9, '0')) };
  }
  const deadline = parts(at), snapshot = parts(asOf);
  return Math.max(0, deadline.seconds - snapshot.seconds + Number(deadline.nanos > snapshot.nanos));
}

export function setupMaintenance(api: API, explain: Explain) {
  const path = '/staff/server/shutdown';
  let status: Status | undefined;
  let busy = false;
  let generation = 0;

  function canEdit() {
    return !busy && !!status?.available && status.scheduled && status.secondsRemaining > 0;
  }

  function clearSnapshot(message: string) {
    status = undefined;
    for (const id of ['maintenance-mode', 'maintenance-at', 'maintenance-actor', 'maintenance-asof']) text(id, '—');
    text('maintenance-state', 'Consulte o agendamento.');
    text('maintenance-message', message);
    el<HTMLSelectElement>('maintenance-kind').value = '';
    el<HTMLInputElement>('maintenance-minutes').value = '';
  }

  function controls() {
    el<HTMLButtonElement>('maintenance-refresh').disabled = busy;
    const canSchedule = !busy && !!status?.available && !status.scheduled;
    const canReschedule = canEdit();
    el<HTMLFieldSetElement>('maintenance-settings').disabled = !canSchedule && !canReschedule;
    el<HTMLButtonElement>('maintenance-schedule').disabled = !canSchedule;
    el<HTMLButtonElement>('maintenance-schedule').hidden = status?.scheduled === true;
    el<HTMLButtonElement>('maintenance-reschedule').disabled = !canReschedule;
    el<HTMLButtonElement>('maintenance-reschedule').hidden = status?.scheduled !== true;
    el<HTMLButtonElement>('maintenance-cancel').disabled = !canReschedule;
    el<HTMLInputElement>('maintenance-reason').disabled = !canSchedule && !canReschedule;
  }

  function render(value: Status) {
    if (value.version !== 1 || (value.scheduled && !value.at)) throw new Error('Invalid maintenance snapshot');
    value = { ...value, secondsRemaining: value.scheduled && value.at ? maintenanceSeconds(value.at, value.asOf) : 0 };
    const kind = el<HTMLSelectElement>('maintenance-kind');
    if (value.scheduled) {
      if (!/^[1-9][0-9]{0,18}$/.test(value.revision) || typeof value.revision !== 'string' ||
          (value.mode !== 'restart' && value.mode !== 'shutdown')) throw new Error('Invalid maintenance plan');
      if (value.revision !== status?.revision || !status.scheduled) kind.value = value.mode;
    } else if (status?.scheduled) {
      kind.value = '';
      el<HTMLInputElement>('maintenance-minutes').value = '';
    }
    status = value;
    const minutes = Math.floor(value.secondsRemaining / 60), seconds = value.secondsRemaining % 60;
    const locked = 'Prazo encerrado. Alterações bloqueadas.';
    const countdown = 'Agendado · ' + minutes + ' min ' + seconds + ' s restantes' + (value.loginsBlocked ? ' · acessos bloqueados' : '');
    text('maintenance-state', !value.available ? 'Indisponível neste processo'
      : !value.scheduled ? 'Sem agendamento' : value.secondsRemaining ? countdown : locked);
    text('maintenance-mode', value.scheduled ? (value.mode === 'restart' ? 'Reinício' : 'Desligamento') : '—');
    text('maintenance-at', value.at ? new Date(value.at).toLocaleString('pt-BR') : '—');
    text('maintenance-actor', value.scheduled ? `${value.actor} · ${value.reason}` : '—');
    text('maintenance-asof', `Leitura de ${new Date(value.asOf).toLocaleString('pt-BR')}. Sem atualização automática.`);
    controls();
  }

  async function refresh() {
    if (busy) return;
    const current = generation;
    busy = true; controls();
    try {
      const value = await api<Status>(path);
      if (current !== generation) return;
      render(value);
      text('maintenance-message', '');
    } catch (error) {
      if (current !== generation) return;
      clearSnapshot(explain(error));
    } finally { if (current === generation) { busy = false; controls(); } }
  }

  async function submit(command: Command) {
    const current = generation;
    busy = true; controls(); text('maintenance-message', 'Aguardando a confirmação do servidor…');
    try {
      const result = await api<Result>(path, 'POST', command);
      if (current !== generation) return;
      if (result.operationId !== command.operationId || !Object.hasOwn(outcomes, result.code)) throw new Error('Invalid maintenance receipt');
      render(result.status);
      text('maintenance-message', result.replayed ? 'Este comando já tinha sido processado; nada foi repetido. Confira o estado atual.' : outcomes[result.code]);
      if (result.code === 'ok') el<HTMLInputElement>('maintenance-reason').value = '';
    } catch (error) {
      if (current !== generation) return;
      clearSnapshot(`${explain(error)} Resultado não confirmado; atualize o estado antes de tentar de novo.`);
    } finally { if (current === generation) { busy = false; controls(); } }
  }

  function reason() {
    const input = el<HTMLInputElement>('maintenance-reason');
    const value = input.value.trim();
    if (!input.reportValidity() || [...value].length < 3 || /[\u0000-\u001f\u007f-\u009f]/u.test(value)) {
      text('maintenance-message', 'Escreva um motivo válido, com 3 a 200 caracteres.'); return undefined;
    }
    return value;
  }

  function submitSchedule(action: 'schedule' | 'reschedule') {
    if (busy || !status?.available || status.scheduled !== (action === 'reschedule')) return;
    if (action === 'reschedule' && !canEdit()) return;
    const minutes = Number(el<HTMLInputElement>('maintenance-minutes').value);
    const mode = el<HTMLSelectElement>('maintenance-kind').value as Command['mode'];
    const why = reason();
    if (!why) return;
    if (!Number.isInteger(minutes) || minutes < 1 || minutes > 1440) { text('maintenance-message', 'Escolha de 1 a 1440 minutos.'); return; }
    if (mode !== 'shutdown' && mode !== 'restart') {
      text('maintenance-message', 'Selecione o modo de manutenção.');
      return;
    }
    if (!window.confirm(maintenanceConfirmation(action, mode, minutes, why))) return;
    void submit({ version: 1, operationId: crypto.randomUUID(), action, ...(action === 'reschedule' ? { expectedRevision: status.revision } : {}), mode, delaySeconds: minutes * 60, reason: why });
  }

  el<HTMLFormElement>('maintenance-form').addEventListener('submit', event => {
    event.preventDefault();
    submitSchedule(status?.scheduled ? 'reschedule' : 'schedule');
  });
  el('maintenance-reschedule').addEventListener('click', () => submitSchedule('reschedule'));
  el('maintenance-cancel').addEventListener('click', () => {
    if (!status || !canEdit()) return;
    const why = reason();
    if (!why || !window.confirm(`Cancelar o ${status.mode === 'restart' ? 'reinício' : 'desligamento'} agendado? Os jogadores são avisados do cancelamento.\nMotivo: ${why}`)) return;
    void submit({ version: 1, operationId: crypto.randomUUID(), action: 'cancel', expectedRevision: status.revision, mode: '', delaySeconds: 0, reason: why });
  });
  el('maintenance-refresh').addEventListener('click', () => void refresh());
  return { refresh, reset() {
    generation++; busy = false;
    clearSnapshot('');
    el<HTMLInputElement>('maintenance-reason').value = '';
    controls();
  } };
}
