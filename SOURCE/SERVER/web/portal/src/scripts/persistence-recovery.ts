import { checkReceipt, commandCopy, validRecovery } from './command-status';
import type { components } from '../lib/api.generated';
import { type API, type Explain, el, oneRequest, text, waiting } from './panel';
type Status = components['schemas']['PersistenceRecoveryStatus'];
type Command = components['schemas']['PersistenceRecheckCommand'];
type Result = components['schemas']['PersistenceRecheckResult'];

export function setupPersistenceRecovery(api: API, explain: Explain) {
  const path = '/staff/persistence/quarantine';
  const copy = commandCopy();
  function invalidate() {
    status = undefined;
    text('persistence-recovery-asof', copy.stale);
  }
  let status: Status | undefined;
  const request = oneRequest(setControls);
  const messages: Record<string, string> = {
    ok: 'Conferência iniciada. Atualize a lista em alguns segundos para ver as contas liberadas.',
    nothing_to_check: 'Nenhuma gravação em quarentena tem uma transação conhecida para conferir.',
    check_running: 'Já existe uma conferência em andamento. Atualize a lista em alguns segundos.',
    check_unavailable: 'O banco não consegue informar o estado da transação.',
    invalid_command: 'Operação inválida. Confira o motivo e tente de novo.',
    capability_required: 'Esta sessão não tem mais permissão para conferir a quarentena.',
  };

  const lastStatus: Record<string, string> = {
    committed: 'gravada', aborted: 'cancelada', 'in progress': 'em andamento', unknown: 'desconhecido', read_error: 'erro de leitura',
  };

  function setControls() {
    el<HTMLButtonElement>('persistence-recovery-refresh').disabled = request.busy;
    el<HTMLInputElement>('persistence-recovery-reason').disabled = request.busy || !status;
    el<HTMLButtonElement>('persistence-recovery-check').disabled = request.busy || !status?.quarantined.some((op) => op.checkable);
  }

  function render(value: Status) {
    if (!validRecovery(value)) throw new Error('Invalid status');
    const rows = value.quarantined.map((op) => {
      const item = document.createElement('li');
      const kind = op.shared ? 'objetos compartilhados: exige reiniciar'
        : op.checkable ? 'transação conhecida' : 'sem número da transação: exige reiniciar';
      const last = op.lastStatus ? `, último estado: ${lastStatus[op.lastStatus] ?? op.lastStatus}` : '';
      item.textContent = `#${op.id} canal ${op.channel}, desde ${new Date(op.since).toLocaleString('pt-BR')}: ` +
        `${op.accounts.join(', ') || 'nenhuma conta'} (${kind}${last})`;
      return item;
    });
    text('persistence-recovery-count', String(value.quarantined.length));
    text('persistence-recovery-released', String(value.released));
    el('persistence-recovery-list').replaceChildren(...rows);
    text('persistence-recovery-asof', `Leitura de ${new Date(value.asOf).toLocaleString('pt-BR')}. A lista não se atualiza sozinha.`);
    status = value;
    setControls();
  }

  const refresh = () => request.run(() => api<Status>(path), value => {
    render(value);
    text('persistence-recovery-message', 'Lista lida.');
  }, error => {
    invalidate();
    text('persistence-recovery-message', explain(error));
  });

  async function check() {
    if (request.busy || !status?.quarantined.some(op => op.checkable)) return;
    const reason = el<HTMLInputElement>('persistence-recovery-reason');
    if (!reason.reportValidity()) return;
    const command: Command = { version: 1, operationId: crypto.randomUUID(), reason: reason.value.trim() };
    text('persistence-recovery-message', waiting);
    await request.run(() => api<Result>(path, 'POST', command), result => {
      checkReceipt(result, command.operationId, messages);
      render(result.status);
      text('persistence-recovery-message', messages[result.code]);
    }, error => {
      invalidate();
      text('persistence-recovery-message', explain(error));
    });
  }

  el('persistence-recovery-refresh').addEventListener('click', () => void refresh());
  el('persistence-recovery-check').addEventListener('click', () => void check());

  return { refresh, reset() {
    request.reset(); status = undefined;
    text('persistence-recovery-count', 'Não consultado'); text('persistence-recovery-released', '–');
    el('persistence-recovery-list').replaceChildren();
    text('persistence-recovery-message', ''); text('persistence-recovery-asof', 'Sem atualização automática.');
    setControls();
  } };
}
