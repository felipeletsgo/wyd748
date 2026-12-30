import { checkReceipt, commandCopy, validDoor } from './command-status';
import type { components } from '../lib/api.generated';
import { type API, type Explain, el, oneRequest, text, waiting } from './panel';
type Status = components['schemas']['PvPDoorStatus'];
type Command = components['schemas']['PvPDoorCommand'];
type Result = components['schemas']['PvPDoorResult'];

export function setupPvPDoor(api: API, explain: Explain) {
  const path = '/staff/world/pvp-door';
  const copy = commandCopy();
  function invalidate() {
    status = undefined;
    text('pvp-door-asof', copy.stale);
  }
  let status: Status | undefined;
  const request = oneRequest(setControls);
  const messages: Record<string, string> = {
    ok: 'O servidor aplicou a mudança.',
    unchanged: 'A porta já estava assim.',
    door_unavailable: 'A porta PvP não está carregada neste servidor.',
    invalid_command: 'Operação inválida. Confira o motivo e tente de novo.',
    capability_required: 'Esta sessão não tem mais permissão para controlar a porta PvP.',
    server_maintenance: 'O servidor está em manutenção e não aceita mudanças.',
  };

  function setControls() {
    el<HTMLButtonElement>('pvp-door-refresh').disabled = request.busy;
    el<HTMLInputElement>('pvp-door-reason').disabled = request.busy || !status;
    const ready = !request.busy && !!status?.available;
    el<HTMLButtonElement>('pvp-door-lock').disabled = !ready || !!status?.locked;
    el<HTMLButtonElement>('pvp-door-open').disabled = !ready || !status?.locked;
  }

  function render(value: Status) {
    if (!validDoor(value)) throw new Error('Invalid status');
    text('pvp-door-state', !value.available ? 'Indisponível' : value.locked ? 'Trancada (área PvP fechada)' : 'Aberta');
    text('pvp-door-asof', `Leitura de ${new Date(value.asOf).toLocaleString('pt-BR')}. O estado não se atualiza sozinho.`);
    status = value;
    setControls();
  }

  const refresh = () => request.run(() => api<Status>(path), value => {
    render(value);
    text('pvp-door-message', 'Estado da porta lido.');
  }, error => {
    invalidate();
    text('pvp-door-message', explain(error));
  });

  async function send(action: Command['action']) {
    if (request.busy || !status?.available || status.locked === (action === 'lock')) return;
    const reason = el<HTMLInputElement>('pvp-door-reason');
    if (!reason.reportValidity()) return;
    const command: Command = { version: 1, operationId: crypto.randomUUID(), action, reason: reason.value.trim() };
    if (!window.confirm(`${action === 'lock' ? 'Trancar' : 'Abrir'} a porta PvP de Armia?\nMotivo: ${command.reason}`)) return;
    text('pvp-door-message', waiting);
    await request.run(() => api<Result>(path, 'POST', command), result => {
      checkReceipt(result, command.operationId, messages);
      render(result.status);
      text('pvp-door-message', messages[result.code]);
    }, error => {
      invalidate();
      text('pvp-door-message', explain(error));
    });
  }

  el('pvp-door-refresh').addEventListener('click', () => void refresh());
  el('pvp-door-lock').addEventListener('click', () => void send('lock'));
  el('pvp-door-open').addEventListener('click', () => void send('open'));

  return { refresh, reset() {
    request.reset(); status = undefined;
    text('pvp-door-state', 'Não consultado'); text('pvp-door-message', ''); text('pvp-door-asof', 'Sem atualização automática.');
    setControls();
  } };
}
