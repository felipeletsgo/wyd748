import type { components } from '../lib/api.generated';
type View = components['schemas']['SanctionsView'];
type Sanction = components['schemas']['Sanction'];
type Command = components['schemas']['SanctionCommand'];
type Revoke = components['schemas']['SanctionRevokeCommand'];
type Result = components['schemas']['SanctionResult'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

type PendingSanctionOp =
  | {
      kind: 'apply';
      session: number;
      accountGen: number;
      account: string;
      draft: number;
      stage: 'unconfirmed' | 'live_pending';
      command: Command;
    }
  | {
      kind: 'revoke';
      session: number;
      accountGen: number;
      account: string;
      sanctionId: number;
      stage: 'unconfirmed' | 'live_pending';
      command: Revoke;
    };

const okLiveStates: Record<Exclude<Result['live'], ''>, true> = {
  applied: true,
  offline: true,
  pending: true,
};
const liveStates: Record<Result['live'], true> = {
  '': true,
  ...okLiveStates,
};

export function setupSanctions(
  api: API,
  explain: (error: unknown) => string,
  onSelectAccount?: (account: string) => void,
) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const text = (id: string, value: string) => { el(id).textContent = value; };
  const date = (value: string) => new Date(value).toLocaleString('en-US', { dateStyle: 'short', timeStyle: 'short' });
  const pt = [document.documentElement?.lang, globalThis.navigator?.language].some(lang => lang?.toLowerCase().startsWith('pt'));

  const outcomes: Record<Result['code'], string> = pt ? {
    ok: 'Sanção salva.',
    capability_required: 'Permissão revogada ou sessão administrativa expirada. Entre novamente.',
    operation_conflict: 'Este ID de solicitação já foi usado para outra sanção. Recarregue o histórico.',
    unknown_sanction: 'Essa sanção não existe mais para esta conta. Recarregue o histórico.',
  } : {
    ok: 'Sanction saved.',
    capability_required: 'Permission revoked or admin session expired. Sign in again.',
    operation_conflict: 'This request ID was already used for a different sanction. Reload the history.',
    unknown_sanction: 'That sanction no longer exists for this account. Reload the history.',
  };

  const copy = pt ? {
    noAccount: 'Nenhuma conta carregada.',
    loadingHistory: 'Carregando histórico…',
    querying: 'Consultando PostgreSQL…',
    emptySanctions: 'Esta conta não tem sanções.',
    invalidAccount: 'Informe um nome de conta válido.',
    invalidReason: 'Informe um motivo válido com 3 a 200 caracteres.',
    waiting: 'Aguardando confirmação do servidor…',
    resolvePending: (account: string, ref: string) =>
      `Resolva a operação de sanção pendente para ${account}${ref ? ` (${ref})` : ''} antes de carregar outra conta.`,
    applyUnconfirmed: (err: string, reqId: string) =>
      `${err} Resultado não confirmado. Use “Verificar / reenviar a mesma solicitação” (${reqId}).`,
    revokeUnconfirmed: (err: string, sanctionId: number) =>
      `${err} Revogação não confirmada para a sanção #${sanctionId}. Use “Verificar / reenviar revogação” para confirmar.`,
    retryLabels: {
      applyUnconfirmed: 'Verificar / reenviar a mesma solicitação',
      applyLivePending: 'Atualizar efeito ao vivo da sanção',
      revokeUnconfirmed: 'Verificar / reenviar revogação',
      revokeLivePending: 'Atualizar efeito ao vivo da revogação',
    },
    kindLabel: (kind: Command['kind']) => (kind === 'ban' ? 'Banimento' : 'Silenciamento'),
  } : {
    noAccount: 'No account loaded.',
    loadingHistory: 'Loading history…',
    querying: 'Querying PostgreSQL…',
    emptySanctions: 'This account has no sanctions.',
    invalidAccount: 'Enter a valid account name.',
    invalidReason: 'Enter a valid reason with 3 to 200 characters.',
    waiting: 'Waiting for server confirmation…',
    resolvePending: (account: string, ref: string) =>
      `Resolve the pending sanction operation for ${account}${ref ? ` (${ref})` : ''} before loading another account.`,
    applyUnconfirmed: (err: string, reqId: string) =>
      `${err} Outcome not confirmed. Use “Check / retry the same request” (${reqId}).`,
    revokeUnconfirmed: (err: string, sanctionId: number) =>
      `${err} Revocation not confirmed for sanction #${sanctionId}. Use “Check / retry revocation” to confirm.`,
    retryLabels: {
      applyUnconfirmed: 'Check / retry the same request',
      applyLivePending: 'Refresh live sanction state',
      revokeUnconfirmed: 'Check / retry revocation',
      revokeLivePending: 'Refresh live revocation state',
    },
    kindLabel: (kind: Command['kind']) => (kind === 'ban' ? 'Ban' : 'Mute'),
  };

  let sessionGeneration = 0;
  let accountGeneration = 0;
  let readRequest = 0;
  let writeRequest = 0;
  let draftRevision = 0;
  let selectedAccount = '';
  let view: View | undefined;
  let writeSubmission: { session: number; accountGen: number; target: string; request: number; draft: number; kind: 'apply' | 'revoke' } | undefined;
  let pendingOp: PendingSanctionOp | undefined;

  const isWriteBusy = () =>
    writeSubmission !== undefined && writeSubmission.session === sessionGeneration && writeSubmission.accountGen === accountGeneration && writeSubmission.request === writeRequest;
  const activePending = () =>
    pendingOp !== undefined && pendingOp.session === sessionGeneration && pendingOp.accountGen === accountGeneration && pendingOp.account === selectedAccount
      ? pendingOp
      : undefined;
  const unresolvedAccount = () => {
    if (isWriteBusy()) return writeSubmission!.target;
    const op = activePending();
    if (op && op.stage === 'unconfirmed') return op.account;
    return undefined;
  };

  function pendingRef(op?: PendingSanctionOp) {
    if (!op) return '';
    return op.kind === 'apply' ? op.command.requestId : `#${op.sanctionId}`;
  }

  function retryLabel(op: PendingSanctionOp) {
    if (op.kind === 'apply') {
      return op.stage === 'live_pending' ? copy.retryLabels.applyLivePending : copy.retryLabels.applyUnconfirmed;
    }
    return op.stage === 'live_pending' ? copy.retryLabels.revokeLivePending : copy.retryLabels.revokeUnconfirmed;
  }

  // WEB-52: render durable PostgreSQL state and live World refresh separately.
  // Only the refreshed active view supplies the remaining restriction counts.
  function formatSanctionOutcome(op: PendingSanctionOp, result: Result): string {
    const id = result.sanction?.id && result.sanction.id > 0
      ? result.sanction.id
      : op.kind === 'revoke'
        ? op.sanctionId
        : 0;
    const idSuffix = id > 0 ? ` #${id}` : '';
    const kind = copy.kindLabel(result.sanction?.kind ?? op.command.kind);

    if (op.kind === 'apply') {
      const durable = pt
        ? (result.replayed
            ? `Registro permanente: ${kind}${idSuffix} já estava salvo no PostgreSQL (comprovante recuperado; nenhum registro duplicado foi criado).`
            : `Registro permanente: ${kind}${idSuffix} salvo no PostgreSQL.`)
        : (result.replayed
            ? `Durable record: ${kind}${idSuffix} was already saved in PostgreSQL (receipt recovered; no duplicate record created).`
            : `Durable record: ${kind}${idSuffix} saved in PostgreSQL.`);
      const liveText = result.live === 'applied'
        ? (pt ? 'Notificação ao vivo: sessões online foram atualizadas imediatamente.' : 'Live notification: online sessions were updated immediately.')
        : result.live === 'offline'
          ? (pt ? 'Notificação ao vivo: conta offline; a sanção salva entra em vigor no próximo login.' : 'Live notification: account was offline; the stored sanction applies at next login.')
          : result.live === 'pending'
            ? (pt
                ? 'Notificação ao vivo: a atualização da sessão ao vivo aguarda confirmação; a sanção salva continua valendo no próximo login. Use a recuperação para atualizar as sessões ao vivo sem criar outra sanção.'
                : 'Live notification: live session update is pending confirmation; the stored sanction still applies at next login. Use recovery to refresh live sessions without creating another sanction.')
            : '';
      return [durable, liveText].filter(Boolean).join(' ');
    }

    const durable = pt
      ? (result.replayed
          ? `Registro permanente: ${kind}${idSuffix} já estava revogado no PostgreSQL (nenhuma segunda alteração permanente).`
          : `Registro permanente: ${kind}${idSuffix} revogado no PostgreSQL.`)
      : (result.replayed
          ? `Durable record: ${kind}${idSuffix} was already revoked in PostgreSQL (no second durable change).`
          : `Durable record: ${kind}${idSuffix} revoked in PostgreSQL.`);
    const liveText = result.live === 'applied'
      ? (pt
          ? 'Notificação ao vivo: sessões online foram atualizadas com o estado salvo atual. Revise a lista carregada de sanções para verificar restrições ativas restantes.'
          : 'Live notification: online sessions were refreshed with the current stored state. Review the loaded sanctions list for any remaining active restrictions.')
      : result.live === 'offline'
        ? (pt
            ? 'Notificação ao vivo: conta offline; este registro revogado não entrará em vigor no próximo login. Revise a lista carregada de sanções para verificar restrições ativas restantes.'
            : 'Live notification: account was offline; this revoked record will not take effect at next login. Review the loaded sanctions list for any remaining active restrictions.')
        : result.live === 'pending'
          ? (pt
              ? 'Notificação ao vivo: a atualização das sessões aguarda confirmação. A sanção permanece no histórico e não valerá no próximo login. Tente atualizar as sessões novamente e confira as restrições ativas.'
              : 'Live notification: session refresh is pending confirmation. This sanction remains in the history and will not apply at the next login. Retry the session refresh and check the active restrictions.')
          : '';
    return [durable, liveText].filter(Boolean).join(' ');
  }

  function emptyRows(message: string) {
    const cell = document.createElement('td'); cell.colSpan = 6; cell.className = 'empty'; cell.textContent = message;
    const row = document.createElement('tr'); row.append(cell); el('sanction-rows').replaceChildren(row);
  }

  function resetDraftFields() {
    draftRevision++;
    el<HTMLSelectElement>('sanction-kind').value = 'mute';
    el<HTMLSelectElement>('sanction-duration').value = '60';
    el<HTMLInputElement>('sanction-reason').value = '';
  }

  function controls() {
    const writing = isWriteBusy();
    const pending = activePending();
    const viewReady = !!view && view.account.toLowerCase() === selectedAccount;
    el<HTMLButtonElement>('sanction-load').disabled = false;
    el<HTMLFieldSetElement>('sanction-settings').disabled = writing || !viewReady || !!pending;
    el<HTMLButtonElement>('sanction-submit').disabled = writing || !viewReady || !!pending;
    const retry = el<HTMLButtonElement>('sanction-retry');
    retry.hidden = !pending;
    retry.disabled = writing || !pending;
    if (pending) retry.textContent = retryLabel(pending);
    document.querySelectorAll?.<HTMLButtonElement>('.sanction-revoke').forEach(button => {
      button.disabled = writing || !viewReady || !!pending;
    });
  }

  function clearAccountView(statusText: string, rowsText: string, clearDraft: boolean, clearMessage: boolean) {
    view = undefined;
    text('sanction-target', '—');
    text('sanction-status', statusText);
    if (clearMessage) text('sanction-message', '');
    emptyRows(rowsText);
    if (clearDraft) resetDraftFields();
    controls();
  }

  function status(sanction: Sanction) {
    if (sanction.revokedAt) return `Revoked by ${sanction.revokedBy}`;
    return sanction.active ? 'Active' : 'Expired';
  }

  function render(value: View, before: number) {
    const { active, activeBans: bans, activeMutes: mutes, nextActiveBefore: next } = value;
    if (!Array.isArray(active) || ![bans, mutes].every(n => Number.isSafeInteger(n) && n >= 0)
      || active.length > 50 || active.length > bans + mutes
      || (!before && active.length !== Math.min(50, bans + mutes))
      || active.some((s, i) => !s.active || s.account !== value.account || !Number.isSafeInteger(s.id) || s.id < 1
        || (before > 0 && s.id >= before) || (i > 0 && s.id >= active[i - 1].id))
      || (!before && (bans + mutes > 50) !== (next !== undefined))
      || (next !== undefined && (active.length !== 50 || next !== active[49].id))) {
      throw new Error('Invalid active sanctions page');
    }
    view = value;
    text('sanction-target', value.account);
    const summary = pt ? `Banimentos ativos: ${bans} · Silenciamentos ativos: ${mutes}`
      : `Active bans: ${bans} · Active mutes: ${mutes}`;
    text('sanction-status', `${value.account}: ${summary} · ${date(value.asOf)}`);
    function record(sanction: Sanction, canRevoke: boolean) {
      const row = document.createElement('tr');
      const cells = [sanction.kind === 'ban' ? 'Ban' : 'Mute', status(sanction), date(sanction.createdAt),
        sanction.expiresAt ? date(sanction.expiresAt) : 'Permanent'];
      for (const content of cells) { const cell = document.createElement('td'); cell.textContent = content; row.append(cell); }
      const who = document.createElement('td'); who.textContent = sanction.actor;
      const reason = document.createElement('small'); reason.textContent = sanction.revokedAt ? `${sanction.reason} · revoked: ${sanction.revokeReason}` : sanction.reason;
      who.append(reason); row.append(who);
      const action = document.createElement('td');
      if (canRevoke) {
        const revoke = document.createElement('button'); revoke.type = 'button'; revoke.className = 'button subtle sanction-revoke'; revoke.textContent = 'Revoke';
        revoke.addEventListener('click', () => void startRevoke(sanction)); action.append(revoke);
      }
      row.append(action);
      return row;
    }
    const rows = active.map(item => record(item, true));
    function section(label: string, cursor?: number) {
      const row = document.createElement('tr');
      const cell = document.createElement('td');
      cell.colSpan = 6;
      if (cursor === undefined) cell.textContent = label;
      else {
        const button = document.createElement('button');
        button.type = 'button';
        button.className = 'button subtle sanction-page';
        button.textContent = label;
        button.addEventListener('click', () => {
          if (view !== value || button.disabled) return;
          button.disabled = true;
          void load(value.account, cursor);
        });
        cell.append(button);
      }
      row.append(cell);
      rows.push(row);
    }
    if (before) section(pt ? 'Voltar ao início' : 'First active page', 0);
    if (next) section(pt ? 'Próximas sanções ativas' : 'Next active sanctions', next);
    if (value.sanctions.length) {
      section(pt ? 'Histórico recente' : 'Recent history');
      rows.push(...value.sanctions.map(item => record(item, false)));
    }
    if (rows.length) el('sanction-rows').replaceChildren(...rows);
    else emptyRows(copy.emptySanctions);
    controls();
  }

  async function load(account = selectedAccount, before = 0) {
    const normalized = account.trim().toLowerCase();
    if (!normalized || normalized !== selectedAccount) return;
    const ownSession = sessionGeneration;
    const ownAccountGen = accountGeneration;
    const currentRead = ++readRequest;
    controls();
    text('sanction-status', copy.querying);
    try {
      const suffix = before ? '?activeBefore=' + before : '';
      const value = await api<View>(`/staff/accounts/${encodeURIComponent(normalized)}/sanctions` + suffix);
      if (ownSession !== sessionGeneration || ownAccountGen !== accountGeneration || currentRead !== readRequest || selectedAccount !== normalized) return;
      if (value.version !== 1 || !Array.isArray(value.sanctions) || value.account.toLowerCase() !== normalized) {
        throw new Error('Invalid sanctions snapshot');
      }
      render(value, before);
    } catch (error) {
      if (ownSession !== sessionGeneration || ownAccountGen !== accountGeneration || currentRead !== readRequest || selectedAccount !== normalized) return;
      clearAccountView(explain(error), explain(error), false, false);
    } finally {
      if (ownSession === sessionGeneration && ownAccountGen === accountGeneration && currentRead === readRequest) {
        controls();
      }
    }
  }

  async function executePending() {
    const op = activePending();
    if (!op || isWriteBusy()) return;
    const ownSession = sessionGeneration;
    const ownAccountGen = accountGeneration;
    const ownRequest = ++writeRequest;
    const ownDraft = op.kind === 'apply' ? op.draft : draftRevision;
    writeSubmission = { session: ownSession, accountGen: ownAccountGen, target: op.account, request: ownRequest, draft: ownDraft, kind: op.kind };
    controls();
    text('sanction-message', copy.waiting);
    try {
      const result = op.kind === 'apply'
        ? await api<Result>(`/staff/accounts/${encodeURIComponent(op.account)}/sanctions`, 'POST', op.command)
        : await api<Result>(`/staff/accounts/${encodeURIComponent(op.account)}/sanctions/${op.sanctionId}/revoke`, 'POST', op.command);
      if (ownSession !== sessionGeneration || ownAccountGen !== accountGeneration || ownRequest !== writeRequest || selectedAccount !== op.account) return;
      if (!result || typeof result.code !== 'string' || !Object.hasOwn(outcomes, result.code) ||
          typeof result.replayed !== 'boolean') {
        throw new Error('Invalid sanction receipt');
      }
      if (result.code === 'ok') {
        const sanction = result.sanction;
        const validLive = typeof result.live === 'string' && Object.hasOwn(okLiveStates, result.live);
        const validAccount = !!sanction && typeof sanction.account === 'string' && sanction.account.toLowerCase() === op.account;
        const validKind = !!sanction && sanction.kind === op.command.kind;
        const validId = !!sanction && Number.isSafeInteger(sanction.id) && sanction.id >= 1 &&
          (op.kind !== 'revoke' || sanction.id === op.sanctionId);
        if (!validLive || !validAccount || !validKind || !validId) {
          throw new Error('Invalid sanction receipt');
        }
        if (op.kind === 'apply' && ownDraft === draftRevision &&
            el<HTMLInputElement>('sanction-reason').value.trim() === op.command.reason &&
            el<HTMLSelectElement>('sanction-kind').value === op.command.kind &&
            Number(el<HTMLSelectElement>('sanction-duration').value) === op.command.durationMinutes) {
          el<HTMLInputElement>('sanction-reason').value = '';
        }
        text('sanction-message', formatSanctionOutcome(op, result));
        pendingOp = result.live === 'pending' ? { ...op, stage: 'live_pending' } : undefined;
      } else {
        if (result.live !== undefined && (typeof result.live !== 'string' || !Object.hasOwn(liveStates, result.live))) {
          throw new Error('Invalid sanction receipt');
        }
        pendingOp = undefined;
        text('sanction-message', outcomes[result.code]);
      }
      writeSubmission = undefined;
      controls();
      void load(op.account);
    } catch (error) {
      if (ownSession !== sessionGeneration || ownAccountGen !== accountGeneration || ownRequest !== writeRequest || selectedAccount !== op.account) return;
      const errText = explain(error);
      text('sanction-message', op.kind === 'apply'
        ? copy.applyUnconfirmed(errText, op.command.requestId)
        : copy.revokeUnconfirmed(errText, op.sanctionId));
    } finally {
      if (ownSession === sessionGeneration && ownAccountGen === accountGeneration && ownRequest === writeRequest) {
        writeSubmission = undefined;
        controls();
      }
    }
  }

  async function startRevoke(sanction: Sanction) {
    if (isWriteBusy() || activePending() || !view || view.account.toLowerCase() !== selectedAccount ||
        !view.active.includes(sanction) || !Number.isSafeInteger(sanction.id) || sanction.id < 1) return;
    const ownSession = sessionGeneration;
    const ownAccountGen = accountGeneration;
    const targetAccount = view.account.toLowerCase();
    const reason = window.prompt(`Revoke the ${sanction.kind} of ${view.account}? Enter the reason:`)?.trim() ?? '';
    if (ownSession !== sessionGeneration || ownAccountGen !== accountGeneration || isWriteBusy() || activePending() ||
        selectedAccount !== targetAccount) return;
    if ([...reason].length < 3 || [...reason].length > 200 || /[\u0000-\u001f\u007f-\u009f]/u.test(reason)) {
      if (reason) text('sanction-message', copy.invalidReason);
      return;
    }
    const command: Revoke = { version: 1, account: targetAccount, kind: sanction.kind, reason };
    pendingOp = {
      kind: 'revoke',
      session: ownSession,
      accountGen: ownAccountGen,
      account: targetAccount,
      sanctionId: sanction.id,
      stage: 'unconfirmed',
      command,
    };
    await executePending();
  }

  function openAccount(account: string, options?: { scroll?: boolean }) {
    const normalized = account.trim().toLowerCase();
    if (!/^[a-z0-9]{1,12}$/.test(normalized)) {
      if (!unresolvedAccount()) text('sanction-status', copy.invalidAccount);
      return false;
    }
    const locked = unresolvedAccount();
    if (locked && locked !== normalized) {
      el<HTMLInputElement>('sanction-account').value = locked;
      text('sanction-message', copy.resolvePending(locked, pendingRef(activePending())));
      return false;
    }
    el<HTMLInputElement>('sanction-account').value = normalized;
    if (normalized === selectedAccount) {
      if (options?.scroll !== false) document.getElementById('sanctions')?.scrollIntoView?.({ block: 'start' });
      void load(normalized);
      return true;
    }
    accountGeneration++;
    readRequest++;
    writeRequest++;
    writeSubmission = undefined;
    pendingOp = undefined;
    selectedAccount = normalized;
    clearAccountView(copy.querying, copy.loadingHistory, true, true);
    if (options?.scroll !== false) document.getElementById('sanctions')?.scrollIntoView?.({ block: 'start' });
    void load(normalized);
    return true;
  }

  el<HTMLSelectElement>('sanction-kind').addEventListener('change', () => { draftRevision++; });
  el<HTMLSelectElement>('sanction-duration').addEventListener('change', () => { draftRevision++; });
  el<HTMLInputElement>('sanction-reason').addEventListener('input', () => { draftRevision++; });

  el<HTMLFormElement>('sanction-lookup').addEventListener('submit', event => {
    event.preventDefault();
    const account = el<HTMLInputElement>('sanction-account').value.trim().toLowerCase();
    if (!/^[a-z0-9]{1,12}$/.test(account)) {
      if (!unresolvedAccount()) text('sanction-status', copy.invalidAccount);
      return;
    }
    if (onSelectAccount) {
      onSelectAccount(account);
      return;
    }
    openAccount(account, { scroll: false });
  });

  el<HTMLFormElement>('sanction-form').addEventListener('submit', event => {
    event.preventDefault();
    if (!view || view.account.toLowerCase() !== selectedAccount || activePending() || isWriteBusy()) return;
    const reasonInput = el<HTMLInputElement>('sanction-reason');
    const reason = reasonInput.value.trim();
    if (!reasonInput.reportValidity() || [...reason].length < 3 || /[\u0000-\u001f\u007f-\u009f]/u.test(reason)) {
      text('sanction-message', copy.invalidReason);
      return;
    }
    const ownSession = sessionGeneration;
    const ownAccountGen = accountGeneration;
    const ownDraft = draftRevision;
    const targetAccount = view.account.toLowerCase();
    const kind = el<HTMLSelectElement>('sanction-kind').value as Command['kind'];
    const durationMinutes = Number(el<HTMLSelectElement>('sanction-duration').value);
    const duration = el<HTMLSelectElement>('sanction-duration').selectedOptions?.[0]?.textContent ?? '';
    const consequence = kind === 'ban' ? 'This disconnects the account now and blocks login.' : 'This blocks the account’s chat.';
    if (!window.confirm(`${kind === 'ban' ? 'Ban' : 'Mute'} ${view.account} for ${duration.toLowerCase()}?\nReason: ${reason}\n${consequence}`)) return;
    if (ownSession !== sessionGeneration || ownAccountGen !== accountGeneration || activePending() || isWriteBusy() ||
        selectedAccount !== targetAccount) return;
    pendingOp = {
      kind: 'apply',
      session: ownSession,
      accountGen: ownAccountGen,
      account: targetAccount,
      draft: ownDraft,
      stage: 'unconfirmed',
      command: { version: 1, requestId: crypto.randomUUID(), account: targetAccount, kind, durationMinutes, reason },
    };
    void executePending();
  });

  el('sanction-retry').addEventListener('click', () => void executePending());

  controls();

  return {
    refresh() { void load(); },
    open(account: string, options?: { scroll?: boolean }) {
      return openAccount(account, options);
    },
    unresolvedAccount,
    holdTarget(target: string) {
      el<HTMLInputElement>('sanction-account').value = target;
      text('sanction-message', copy.resolvePending(target, pendingRef(activePending())));
    },
    reset() {
      sessionGeneration++;
      accountGeneration++;
      readRequest++;
      writeRequest++;
      writeSubmission = undefined;
      pendingOp = undefined;
      selectedAccount = '';
      el<HTMLInputElement>('sanction-account').value = '';
      clearAccountView(copy.noAccount, copy.noAccount, true, true);
    },
  };
}
