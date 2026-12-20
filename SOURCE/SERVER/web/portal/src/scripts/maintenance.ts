import type { components } from '../lib/api.generated';
type Status = components['schemas']['ShutdownStatus'];
type Command = components['schemas']['ShutdownCommand'];
type Result = components['schemas']['ShutdownResult'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

const outcomes: Record<Result['code'], string> = {
  ok: 'The server confirmed the operation.',
  capability_required: 'Permission revoked or admin session expired. Sign in again.',
  server_maintenance: 'The server is already shutting down.',
  operation_conflict: 'This operation ID was already used for a different command.',
  operation_capacity: 'The process-local receipt limit has been reached.',
  shutdown_unavailable: 'This server process cannot schedule a shutdown.',
  already_scheduled: 'Maintenance is already scheduled.',
  not_scheduled: 'No maintenance is scheduled.',
  stale_plan: 'The maintenance plan changed. Review the current plan and confirm again.',
  already_started: 'The shutdown has already started and can no longer be cancelled.',
};

export function maintenanceConfirmation(action: 'schedule' | 'reschedule', mode: 'restart' | 'shutdown',
  minutes: number, reason: string, pt: boolean): string {
  const restart = mode === 'restart';
  const verb = action === 'schedule' ? (pt ? 'Agendar' : 'Schedule') : (pt ? 'Reagendar' : 'Reschedule');
  const operation = restart ? (pt ? 'reinício' : 'restart') : (pt ? 'desligamento' : 'shutdown');
  const question = pt ? verb + ' o ' + operation + ' do servidor em ' + minutes + ' min?'
    : verb + ' a server ' + operation + ' in ' + minutes + ' min?';
  const warning = pt ? 'O servidor vai avisar todos os jogadores online e salvar o progresso de cada um.'
    : 'The server will warn all online players and save their progress.';
  const effect = restart
    ? (pt ? 'O gerenciador de serviços vai reiniciar o servidor.' : 'The service manager will restart the server.')
    : (pt ? 'O servidor ficará offline até que alguém o inicie novamente.' : 'The server will stay offline until someone starts it again.');
  return [question, warning, effect, (pt ? 'Motivo: ' : 'Reason: ') + reason].join('\n');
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

export function setupMaintenance(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const text = (id: string, value: string) => { el(id).textContent = value; };
  const path = '/staff/server/shutdown';
  const portuguese = [document.documentElement?.lang, globalThis.navigator?.language].some(lang => lang?.toLowerCase().startsWith('pt'));
  text('maintenance-reschedule', portuguese ? 'Reagendar' : 'Reschedule');
  let status: Status | undefined;
  let busy = false;
  let generation = 0;

  function canEdit() {
    return !busy && !!status?.available && status.scheduled && status.secondsRemaining > 0;
  }

  function clearSnapshot(message: string) {
    status = undefined;
    for (const id of ['maintenance-mode', 'maintenance-at', 'maintenance-actor', 'maintenance-asof']) text(id, '—');
    text('maintenance-state', portuguese ? 'Consulte o agendamento.' : 'Refresh the maintenance status.');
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
    const locked = portuguese ? 'Prazo encerrado. Alterações bloqueadas.' : 'Deadline reached. Changes locked.';
    const countdown = portuguese
      ? 'Agendado · ' + minutes + ' min ' + seconds + ' s restantes' + (value.loginsBlocked ? ' · acessos bloqueados' : '')
      : 'Scheduled · ' + minutes + ' min ' + seconds + ' s remaining' + (value.loginsBlocked ? ' · logins closed' : '');
    text('maintenance-state', !value.available ? (portuguese ? 'Indisponível neste processo' : 'Unavailable in this process')
      : !value.scheduled ? (portuguese ? 'Sem agendamento' : 'Not scheduled') : value.secondsRemaining ? countdown : locked);
    text('maintenance-mode', value.scheduled ? (value.mode === 'restart' ? 'Restart' : 'Shutdown') : '—');
    text('maintenance-at', value.at ? new Date(value.at).toLocaleString('en-US') : '—');
    text('maintenance-actor', value.scheduled ? `${value.actor} · ${value.reason}` : '—');
    text('maintenance-asof', `Snapshot from ${new Date(value.asOf).toLocaleString('en-US')}. No automatic refresh.`);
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
    busy = true; controls(); text('maintenance-message', 'Waiting for server confirmation…');
    try {
      const result = await api<Result>(path, 'POST', command);
      if (current !== generation) return;
      if (result.operationId !== command.operationId || !Object.hasOwn(outcomes, result.code)) throw new Error('Invalid maintenance receipt');
      render(result.status);
      text('maintenance-message', result.replayed ? 'Previously processed command; nothing was repeated. Review the current status.' : result.code === 'stale_plan' && portuguese ? 'O agendamento mudou. Revise o plano atual e confirme novamente.' : outcomes[result.code]);
      if (result.code === 'ok') el<HTMLInputElement>('maintenance-reason').value = '';
    } catch (error) {
      if (current !== generation) return;
      clearSnapshot(`${explain(error)} Outcome not confirmed; refresh the status before trying again.`);
    } finally { if (current === generation) { busy = false; controls(); } }
  }

  function reason() {
    const input = el<HTMLInputElement>('maintenance-reason');
    const value = input.value.trim();
    if (!input.reportValidity() || [...value].length < 3 || /[\u0000-\u001f\u007f-\u009f]/u.test(value)) {
      text('maintenance-message', 'Enter a valid reason with 3 to 200 characters.'); return undefined;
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
    if (!Number.isInteger(minutes) || minutes < 1 || minutes > 1440) { text('maintenance-message', 'Choose 1 to 1440 minutes.'); return; }
    if (mode !== 'shutdown' && mode !== 'restart') {
      text('maintenance-message', portuguese ? 'Selecione o modo de manutenção.' : 'Select a maintenance mode.');
      return;
    }
    if (!window.confirm(maintenanceConfirmation(action, mode, minutes, why, portuguese))) return;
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
    if (!why || !window.confirm(`Cancel the scheduled ${status.mode}? Players are told it was cancelled.\nReason: ${why}`)) return;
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
