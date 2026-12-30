import type { components } from '../lib/api.generated';
import { type API, type Explain, el, oneRequest, waiting } from './panel';

type Player = components['schemas']['Player'];
type Target = { version: 1; operationId: string; epoch: string; uid: string; account: string; expectedSessionId: number; reason: string };
type Receipt = { operationId: string; code: string; replayed: boolean };

/** Sends one confirmed command to the selected player session. */
export function playerCommand<Command extends Target, Result extends Receipt>(options: {
  api: API; explain: Explain; prefix: string; section: string; outcomes: Record<Result['code'], string>; stale: string;
  extra?: { disabled: boolean }; clear?: () => void;
  confirm: (target: Target, player: Player) => Command | undefined; detail?: (result: Result) => string;
}) {
  const { api, explain, prefix, outcomes } = options;
  const form = el<HTMLFormElement>(`${prefix}-form`);
  const reason = el<HTMLInputElement>(`${prefix}-reason`);
  const submit = el<HTMLButtonElement>(`${prefix}-submit`);
  const retry = el<HTMLButtonElement>(`${prefix}-retry`);
  const targetLabel = el(`${prefix}-target`);
  const message = el(`${prefix}-message`);
  let selected: { player: Player; epoch: string } | undefined;
  let pending: Command | undefined;
  const request = oneRequest(controls);
  function controls() {
    reason.disabled = request.busy || !!pending || !selected;
    submit.disabled = reason.disabled;
    if (options.extra) options.extra.disabled = reason.disabled;
    retry.hidden = !pending;
    retry.disabled = request.busy;
  }
  function clear() {
    reason.value = ''; message.textContent = '';
    options.clear?.();
    controls();
  }
  async function send() {
    if (!pending || request.busy) return;
    const command = pending;
    message.textContent = waiting;
    await request.run(() => api<Result>(`/staff/players/${encodeURIComponent(command.uid)}/${prefix}`, 'POST', command), result => {
      if (result.operationId !== command.operationId || !Object.hasOwn(outcomes, result.code) || typeof result.replayed !== 'boolean') throw new Error('Invalid receipt');
      const detail = options.detail?.(result) ?? '';
      pending = undefined;
      selected = undefined;
      message.textContent = `${outcomes[result.code as Result['code']]}${detail}${result.replayed ? ' Resultado recuperado; a ação não foi repetida.' : ''} Operação: ${result.operationId}`;
    }, error => {
      // Never replace an uncertain command with a new ID or a new target.
      message.textContent = `${explain(error)} Resultado não confirmado. Use “Conferir / repetir” com o mesmo jogador e a mesma operação (${command.operationId}).`;
    });
  }
  form.addEventListener('submit', event => {
    event.preventDefault();
    if (!selected || pending || request.busy || !form.reportValidity()) return;
    const justification = reason.value.trim();
    if ([...justification].length < 3 || /[\u0000-\u001f\u007f-\u009f]/u.test(justification)) { message.textContent = 'Escreva um motivo válido, com 3 a 200 caracteres.'; return; }
    const { player, epoch } = selected;
    pending = options.confirm({ version: 1, operationId: crypto.randomUUID(), epoch, uid: player.uid,
      account: player.account.toLowerCase(), expectedSessionId: player.sessionId, reason: justification }, player);
    void send();
  });
  retry.addEventListener('click', () => { void send(); });
  return {
    select(player: Player, epoch?: string) {
      if (pending || request.busy) { message.textContent = 'Resolva a operação pendente antes de escolher outro jogador.'; return; }
      if (!epoch || !/^[a-f0-9]{32}$/.test(epoch) || !Number.isSafeInteger(player.sessionId) || player.sessionId < 1) { message.textContent = options.stale; return; }
      selected = { player: { ...player }, epoch };
      targetLabel.textContent = `${player.name} · ${player.account} · UID ${player.uid} · sessão ${player.sessionId}`;
      clear();
      el(options.section).scrollIntoView({ block: 'center' });
      reason.focus();
    },
    reset() {
      request.reset(); pending = undefined; selected = undefined;
      targetLabel.textContent = 'Nenhum jogador escolhido.';
      clear();
    },
  };
}
