import type { components } from '../lib/api.generated';
type View = components['schemas']['NoticesView'];
type Command = components['schemas']['NoticeCommand'];
type Result = components['schemas']['NoticeResult'];
type MessageCommand = components['schemas']['PlayerMessageCommand'];
type MessageResult = components['schemas']['PlayerMessageResult'];
type Player = components['schemas']['Player'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

const noticeOutcomes: Record<Result['code'], string> = {
  ok: 'Notice accepted.',
  capability_required: 'Permission revoked or admin session expired. Sign in again.',
  server_maintenance: 'The server is shutting down; no notice was scheduled.',
  operation_conflict: 'This operation ID was already used for a different notice.',
  operation_capacity: 'The process-local receipt limit has been reached.',
  notice_capacity: 'Too many scheduled notices. Cancel one before adding another.',
  unknown_notice: 'That notice was already delivered or cancelled.',
};
const messageOutcomes: Record<MessageResult['code'], string> = {
  ok: 'Message queued for the player.',
  recipient_busy: 'The player queue is busy. The message was not queued.',
  unconfirmed: 'The server could not confirm the message.',
  stale_target: 'This session is no longer online or the server restarted. Refresh the player list.',
  capability_required: 'Permission revoked or admin session expired. Sign in again.',
  operation_conflict: 'This operation ID was already used for a different message.',
  operation_capacity: 'The process-local receipt limit has been reached.',
};
// Mirrors control.ValidNoticeText: the 7.48 client uses a legacy code page.
export const validNoticeText = (value: string) => value.length >= 1 && value.length <= 94 && value === value.trim() && /^[\x20-\x7e]+$/.test(value);

export function setupStaffNotices(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const text = (id: string, value: string) => { el(id).textContent = value; };
  const setOptionalText = (id: string, value: string) => {
    const node = document.getElementById(id);
    if (node) node.textContent = value;
  };
  const date = (value: string) => new Date(value).toLocaleString('en-US', { dateStyle: 'short', timeStyle: 'medium' });
  const path = '/staff/notices';
  const pt = [document.documentElement?.lang, globalThis.navigator?.language].some(lang => lang?.toLowerCase().startsWith('pt'));

  type BoundTarget = { key: string; player: Player; epoch: string };
  let sessionGeneration = 0;

  let scheduleReadRequest = 0;
  let scheduleReadBusy: { session: number; request: number } | undefined;
  let noticeDraft = 0;
  let scheduleMutationRequest = 0;
  let scheduleMutation:
    | { kind: 'send'; session: number; request: number; draft: number }
    | { kind: 'cancel'; session: number; request: number; noticeId: number; command: { version: 1; operationId: string } }
    | undefined;
  let pending: { session: number; draft: number; command: Command } | undefined;
  let cancelNeedsRefresh = false;

  let messageTargetGen = 0;
  let messageDraft = 0;
  let messageRequest = 0;
  let target: BoundTarget | undefined;
  let messageSubmission: { session: number; targetGen: number; targetKey: string; request: number; draft: number } | undefined;
  let unresolved: { session: number; targetGen: number; targetKey: string; target: BoundTarget; command: MessageCommand } | undefined;

  const isScheduleReading = () =>
    scheduleReadBusy !== undefined && scheduleReadBusy.session === sessionGeneration && scheduleReadBusy.request === scheduleReadRequest;
  const isScheduleMutating = () =>
    scheduleMutation !== undefined && scheduleMutation.session === sessionGeneration && scheduleMutation.request === scheduleMutationRequest;
  const activePendingNotice = () =>
    pending !== undefined && pending.session === sessionGeneration ? pending : undefined;
  const isMessageSubmitting = () =>
    messageSubmission !== undefined && messageSubmission.session === sessionGeneration && messageSubmission.targetGen === messageTargetGen && messageSubmission.request === messageRequest;
  const activeUnresolvedMessage = () =>
    unresolved !== undefined && unresolved.session === sessionGeneration &&
    unresolved.targetGen === messageTargetGen && target?.key === unresolved.targetKey
      ? unresolved
      : undefined;

  const receipts = pt ? {
    ok: 'Mensagem na fila do jogador.',
    recipient_busy: 'Fila do jogador ocupada. Mensagem não enviada.',
    unconfirmed: 'Envio sem confirmação.',
    stale_target: 'Sessão indisponível. Atualize a lista de jogadores.',
    capability_required: 'Verifique suas permissões e entre novamente.',
    operation_conflict: 'O identificador pertence a outra mensagem.',
    operation_capacity: 'Limite de comprovantes atingido.',
  } : messageOutcomes;
  const copy = pt ? {
    waiting: 'Aguardando confirmação do servidor…',
    waitingCancel: 'Aguardando confirmação do cancelamento…',
    scheduleUpdated: 'Agenda atualizada.',
    noScheduled: 'Nenhum aviso agendado.',
    scheduleNotQueried: 'Agenda não consultada.',
    cancelConfirmed: 'Aviso agendado cancelado.',
    cancelRecovered: 'Cancelamento já confirmado; o aviso agendado foi removido.',
    cancelUnconfirmed: (opId: string) =>
      `Cancelamento sem confirmação válida (${opId}). Atualize a agenda antes de cancelar novamente.`,
    cancelError: (err: string, opId: string) =>
      `${err} Cancelamento sem confirmação (${opId}). Atualize a agenda antes de cancelar novamente.`,
    noticeUnconfirmed: (err: string, opId: string) =>
      `${err} Resultado não confirmado. Use “Verificar / reenviar” para reenviar o mesmo aviso (${opId}).`,
    invalidAscii: 'Use de 1 a 94 caracteres ASCII imprimíveis (sem acentos ou emoji).',
    invalidTiming: 'Verifique o atraso, as entregas e o intervalo.',
    refreshForMessage: 'Atualize os dados do servidor integrado para enviar mensagens.',
    selectTargetHint: 'Selecione “Mensagem” na lista de jogadores online.',
    reconcileLabel: 'Confirmar verificação no registro',
    discardDraft: (from: Player, to: Player) =>
      `Descartar a mensagem não enviada para ${from.name} (${from.account}) e trocar para ${to.name} (${to.account})?`,
    reconcilePrompt: (opId: string) =>
      `Envio sem confirmação. Verifique o registro antes de iniciar outra mensagem. Continuar? ID ${opId}`,
  } : {
    waiting: 'Waiting for server confirmation…',
    waitingCancel: 'Waiting for cancellation confirmation…',
    scheduleUpdated: 'Schedule updated.',
    noScheduled: 'No scheduled notices.',
    scheduleNotQueried: 'Schedule not queried.',
    cancelConfirmed: 'Scheduled notice cancelled.',
    cancelRecovered: 'Cancellation receipt recovered; scheduled notice was cancelled.',
    cancelUnconfirmed: (opId: string) =>
      `Cancellation was not confirmed by a matching receipt and schedule view (${opId}). Refresh the schedule before cancelling again.`,
    cancelError: (err: string, opId: string) =>
      `${err} Cancellation not confirmed (${opId}). Refresh the schedule before cancelling again.`,
    noticeUnconfirmed: (err: string, opId: string) =>
      `${err} Outcome not confirmed. Use “Check / retry” to resend the same notice (${opId}).`,
    invalidAscii: 'Use 1 to 94 printable ASCII characters (no accents or emoji).',
    invalidTiming: 'Check the delay, deliveries and interval.',
    refreshForMessage: 'Refresh data from the integrated server to message players.',
    selectTargetHint: 'Select “Message” from the online player list.',
    reconcileLabel: 'Acknowledge audit check',
    discardDraft: (from: Player, to: Player) =>
      `Discard the unsent message for ${from.name} (${from.account}) and switch to ${to.name} (${to.account})?`,
    reconcilePrompt: (opId: string) =>
      `Delivery is unconfirmed. Check the audit log before starting another message. Continue? ID ${opId}`,
  };

  const reconcileButton = document.getElementById('player-message-reconcile') as HTMLButtonElement | null;
  if (reconcileButton) reconcileButton.textContent = copy.reconcileLabel;

  const status = (code: MessageResult['code'], id: string) =>
    text('player-message-status', receipts[code] + ' ID ' + id);

  function validNoticesView(value: unknown): value is View {
    if (!value || typeof value !== 'object') return false;
    const candidate = value as Partial<View>;
    if (candidate.version !== 1 || typeof candidate.asOf !== 'string' || !Number.isFinite(Date.parse(candidate.asOf)) || !Array.isArray(candidate.notices)) return false;
    return candidate.notices.every(notice =>
      !!notice && typeof notice === 'object' &&
      Number.isSafeInteger(notice.id) && notice.id >= 1 &&
      typeof notice.message === 'string' &&
      typeof notice.actor === 'string' &&
      typeof notice.nextAt === 'string' && Number.isFinite(Date.parse(notice.nextAt)) &&
      Number.isSafeInteger(notice.remaining) && notice.remaining >= 0 &&
      Number.isSafeInteger(notice.repeatEverySeconds) && notice.repeatEverySeconds >= 0,
    );
  }

  function normalizeTarget(player: Player, epoch?: string): BoundTarget | undefined {
    if (!player || typeof player !== 'object') return undefined;
    const account = typeof player.account === 'string' ? player.account.trim().toLowerCase() : '';
    const uid = typeof player.uid === 'string' ? player.uid.trim() : '';
    if (!epoch || !/^[a-f0-9]{32}$/.test(epoch) || !Number.isSafeInteger(player.sessionId) || player.sessionId < 1 || !uid || !/^[a-z0-9]{1,12}$/.test(account)) {
      return undefined;
    }
    return { key: `${account}|${uid}|${player.sessionId}|${epoch}`, player: { ...player, account, uid }, epoch };
  }

  function controls() {
    const mutating = isScheduleMutating();
    const pendingNotice = activePendingNotice();
    const reading = isScheduleReading();

    el<HTMLButtonElement>('notice-refresh').disabled = reading;
    el<HTMLButtonElement>('notice-submit').disabled = mutating || !!pendingNotice;
    el('notice-retry').hidden = !pendingNotice;
    el<HTMLButtonElement>('notice-retry').disabled = mutating || !pendingNotice;
    document.querySelectorAll?.<HTMLButtonElement>('.notice-cancel').forEach(button => {
      button.disabled = mutating || cancelNeedsRefresh;
    });

    const msgWriting = isMessageSubmitting();
    const msgUnresolved = activeUnresolvedMessage();
    el<HTMLFieldSetElement>('player-message-settings').disabled = msgWriting || !!msgUnresolved || !target;
    el<HTMLButtonElement>('player-message-submit').disabled = msgWriting || !!msgUnresolved || !target;
    if (reconcileButton) {
      reconcileButton.hidden = !msgUnresolved;
      reconcileButton.disabled = msgWriting || !msgUnresolved;
    }
  }

  function render(value: View) {
    if (!validNoticesView(value)) throw new Error('Invalid notice snapshot');
    const rows = value.notices.map(notice => {
      const row = document.createElement('tr');
      const every = notice.repeatEverySeconds ? ` · every ${Math.round(notice.repeatEverySeconds / 60)} min` : '';
      for (const content of [date(notice.nextAt), notice.message, `${notice.remaining}${every}`, notice.actor]) {
        const cell = document.createElement('td'); cell.textContent = content; row.append(cell);
      }
      const action = document.createElement('td');
      const cancel = document.createElement('button'); cancel.type = 'button'; cancel.className = 'button subtle notice-cancel'; cancel.textContent = 'Cancel';
      cancel.addEventListener('click', () => void cancelNotice(notice.id)); action.append(cancel); row.append(action);
      return row;
    });
    if (rows.length) el('notice-rows').replaceChildren(...rows);
    else {
      const cell = document.createElement('td'); cell.colSpan = 5; cell.className = 'empty'; cell.textContent = copy.noScheduled;
      const row = document.createElement('tr'); row.append(cell); el('notice-rows').replaceChildren(row);
    }
    controls();
  }

  async function refresh() {
    if (isScheduleReading()) return;
    const ownSession = sessionGeneration;
    const ownRequest = ++scheduleReadRequest;
    scheduleReadBusy = { session: ownSession, request: ownRequest };
    controls();
    try {
      const value = await api<View>(path);
      if (ownSession !== sessionGeneration || ownRequest !== scheduleReadRequest) return;
      if (!validNoticesView(value)) throw new Error('Invalid notice snapshot');
      cancelNeedsRefresh = false;
      render(value);
      setOptionalText('notice-schedule-status', copy.scheduleUpdated);
    } catch (error) {
      if (ownSession !== sessionGeneration || ownRequest !== scheduleReadRequest) return;
      setOptionalText('notice-schedule-status', explain(error));
    } finally {
      if (ownSession === sessionGeneration && ownRequest === scheduleReadRequest) {
        scheduleReadBusy = undefined;
        controls();
      }
    }
  }

  async function send() {
    const op = activePendingNotice();
    if (!op || isScheduleMutating()) return;
    const { command, draft: ownDraft } = op;
    const ownSession = sessionGeneration;
    const ownRequest = ++scheduleMutationRequest;
    scheduleMutation = { kind: 'send', session: ownSession, request: ownRequest, draft: ownDraft };
    controls();
    text('notice-message-status', copy.waiting);
    try {
      const result = await api<Result>(path, 'POST', command);
      if (ownSession !== sessionGeneration || ownRequest !== scheduleMutationRequest) return;
      if (!result || result.operationId !== command.operationId || typeof result.code !== 'string' ||
          !Object.hasOwn(noticeOutcomes, result.code) || typeof result.replayed !== 'boolean' ||
          !Number.isSafeInteger(result.delivered) || result.delivered < 0 || !validNoticesView(result.view)) {
        throw new Error('Invalid notice receipt');
      }
      scheduleReadRequest++;
      scheduleReadBusy = undefined;
      render(result.view);
      pending = undefined;
      const delivered = command.delaySeconds === 0 && result.code === 'ok' ? ` Shown to ${result.delivered} online player${result.delivered === 1 ? '' : 's'}.` : '';
      text('notice-message-status', `${noticeOutcomes[result.code]}${delivered}${result.replayed ? ' Receipt recovered; it was not sent twice.' : ''}`);
      if (result.code === 'ok' && ownDraft === noticeDraft &&
          el<HTMLInputElement>('notice-message').value.trim() === command.message &&
          Number(el<HTMLInputElement>('notice-delay').value) * 60 === command.delaySeconds &&
          Number(el<HTMLInputElement>('notice-count').value) === command.repeatCount &&
          (command.repeatCount <= 1 || Number(el<HTMLInputElement>('notice-every').value) * 60 === command.repeatEverySeconds)) {
        el<HTMLInputElement>('notice-message').value = '';
        el<HTMLInputElement>('notice-delay').value = '0';
        el<HTMLInputElement>('notice-count').value = '1';
        el<HTMLInputElement>('notice-every').value = '10';
      }
    } catch (error) {
      if (ownSession !== sessionGeneration || ownRequest !== scheduleMutationRequest) return;
      text('notice-message-status', copy.noticeUnconfirmed(explain(error), command.operationId));
    } finally {
      if (ownSession === sessionGeneration && ownRequest === scheduleMutationRequest) {
        scheduleMutation = undefined;
        controls();
      }
    }
  }

  async function cancelNotice(id: number) {
    if (isScheduleMutating() || cancelNeedsRefresh) return;
    const ownSession = sessionGeneration;
    const ownRequest = ++scheduleMutationRequest;
    const command = { version: 1 as const, operationId: crypto.randomUUID() };
    scheduleMutation = { kind: 'cancel', session: ownSession, request: ownRequest, noticeId: id, command };
    controls();
    text('notice-message-status', copy.waitingCancel);
    try {
      const result = await api<Result>(`${path}/${id}/cancel`, 'POST', command);
      if (ownSession !== sessionGeneration || ownRequest !== scheduleMutationRequest) return;
      const validId = !!result && result.operationId === command.operationId;
      const validCode = !!result && typeof result.code === 'string' && Object.hasOwn(noticeOutcomes, result.code);
      const validReplay = !!result && typeof result.replayed === 'boolean';
      const validView = !!result && validNoticesView(result.view);
      const removesTarget = result?.code === 'ok' || result?.code === 'unknown_notice';
      const stillPresent = validView && result.view.notices.some(notice => notice.id === id);
      if (!validId || !validCode || !validReplay || !validView || (removesTarget && stillPresent)) {
        // WEB-56: never infer cancellation from a code alone or an unrelated receipt.
        cancelNeedsRefresh = true;
        scheduleReadRequest++;
        scheduleReadBusy = undefined;
        text('notice-message-status', copy.cancelUnconfirmed(command.operationId));
        return;
      }
      scheduleReadRequest++;
      scheduleReadBusy = undefined;
      cancelNeedsRefresh = false;
      render(result.view);
      text('notice-message-status', result.code === 'ok'
        ? (result.replayed ? copy.cancelRecovered : copy.cancelConfirmed)
        : noticeOutcomes[result.code]);
    } catch (error) {
      if (ownSession !== sessionGeneration || ownRequest !== scheduleMutationRequest) return;
      cancelNeedsRefresh = true;
      scheduleReadRequest++;
      scheduleReadBusy = undefined;
      text('notice-message-status', copy.cancelError(explain(error), command.operationId));
    } finally {
      if (ownSession === sessionGeneration && ownRequest === scheduleMutationRequest) {
        scheduleMutation = undefined;
        controls();
      }
    }
  }

  for (const id of ['notice-message', 'notice-delay', 'notice-count', 'notice-every']) {
    const field = el<HTMLInputElement>(id);
    field.addEventListener('input', () => { noticeDraft++; });
    field.addEventListener('change', () => { noticeDraft++; });
  }
  const playerMessageInput = el<HTMLInputElement>('player-message-text');
  playerMessageInput.addEventListener('input', () => { messageDraft++; });
  playerMessageInput.addEventListener('change', () => { messageDraft++; });

  el<HTMLFormElement>('notice-form').addEventListener('submit', event => {
    event.preventDefault();
    if (activePendingNotice() || isScheduleMutating()) return;
    const message = el<HTMLInputElement>('notice-message').value.trim();
    const delay = Number(el<HTMLInputElement>('notice-delay').value);
    const count = Number(el<HTMLInputElement>('notice-count').value);
    const every = Number(el<HTMLInputElement>('notice-every').value);
    if (!validNoticeText(message)) { text('notice-message-status', copy.invalidAscii); return; }
    if (!Number.isInteger(delay) || delay < 0 || delay > 1440 || !Number.isInteger(count) || count < 1 || count > 100 ||
      (count > 1 && (!Number.isInteger(every) || every < 1 || every > 1440))) { text('notice-message-status', copy.invalidTiming); return; }
    const ownSession = sessionGeneration;
    const ownDraft = noticeDraft;
    const when = delay ? `in ${delay} minute${delay === 1 ? '' : 's'}` : 'now';
    const repeat = count > 1 ? `, ${count} times every ${every} minute${every === 1 ? '' : 's'}` : '';
    if (!window.confirm(`Send this notice to every online player ${when}${repeat}?\n\n${message}`)) return;
    if (ownSession !== sessionGeneration || activePendingNotice() || isScheduleMutating()) return;
    pending = {
      session: ownSession,
      draft: ownDraft,
      command: { version: 1, operationId: crypto.randomUUID(), message, delaySeconds: delay * 60, repeatCount: count, repeatEverySeconds: count > 1 ? every * 60 : 0 },
    };
    void send();
  });
  el('notice-retry').addEventListener('click', () => void send());
  el('notice-refresh').addEventListener('click', () => void refresh());

  reconcileButton?.addEventListener('click', () => {
    const pendingUnresolved = activeUnresolvedMessage();
    if (!pendingUnresolved || isMessageSubmitting()) return;
    const ownSession = sessionGeneration;
    const ownTargetGen = messageTargetGen;
    if (!window.confirm(copy.reconcilePrompt(pendingUnresolved.command.operationId))) return;
    if (ownSession !== sessionGeneration || ownTargetGen !== messageTargetGen || isMessageSubmitting() ||
        activeUnresolvedMessage()?.command.operationId !== pendingUnresolved.command.operationId) return;
    unresolved = undefined;
    messageTargetGen++;
    messageDraft++;
    el<HTMLInputElement>('player-message-text').value = '';
    text('player-message-status', '');
    controls();
  });

  el<HTMLFormElement>('player-message-form').addEventListener('submit', async event => {
    event.preventDefault();
    if (!target || isMessageSubmitting() || activeUnresolvedMessage()) return;
    const message = el<HTMLInputElement>('player-message-text').value.trim();
    if (!validNoticeText(message)) { text('player-message-status', copy.invalidAscii); return; }
    const boundTarget = target;
    const { player, epoch } = boundTarget;
    const command: MessageCommand = { version: 1, operationId: crypto.randomUUID(), epoch, uid: player.uid,
      account: player.account, expectedSessionId: player.sessionId, message };
    const ownSession = sessionGeneration;
    const ownTargetGen = messageTargetGen;
    const ownRequest = ++messageRequest;
    const ownDraft = messageDraft;
    messageSubmission = { session: ownSession, targetGen: ownTargetGen, targetKey: boundTarget.key, request: ownRequest, draft: ownDraft };
    controls();
    text('player-message-status', copy.waiting);
    try {
      const result = await api<MessageResult>(`/staff/players/${encodeURIComponent(player.uid)}/message`, 'POST', command);
      if (ownSession !== sessionGeneration || ownTargetGen !== messageTargetGen || ownRequest !== messageRequest || target?.key !== boundTarget.key) return;
      if (!result || result.operationId !== command.operationId || typeof result.code !== 'string' ||
          !Object.hasOwn(messageOutcomes, result.code) || typeof result.replayed !== 'boolean') {
        throw new Error('Invalid message receipt');
      }
      if (result.code === 'unconfirmed' || result.replayed) {
        unresolved = { session: ownSession, targetGen: ownTargetGen, targetKey: boundTarget.key, target: boundTarget, command };
      }
      status(result.code, command.operationId);
      if (result.code === 'ok' && !result.replayed && ownDraft === messageDraft &&
          el<HTMLInputElement>('player-message-text').value.trim() === command.message) {
        messageDraft++;
        el<HTMLInputElement>('player-message-text').value = '';
      }
    } catch {
      if (ownSession !== sessionGeneration || ownTargetGen !== messageTargetGen || ownRequest !== messageRequest || target?.key !== boundTarget.key) return;
      unresolved = { session: ownSession, targetGen: ownTargetGen, targetKey: boundTarget.key, target: boundTarget, command };
      status('unconfirmed', command.operationId);
    } finally {
      if (ownSession === sessionGeneration && ownTargetGen === messageTargetGen && ownRequest === messageRequest && target?.key === boundTarget.key) {
        messageSubmission = undefined;
        controls();
      }
    }
  });

  controls();

  return {
    refresh,
    selectPlayer(player: Player, epoch?: string) {
      if (isMessageSubmitting()) return false;
      const next = normalizeTarget(player, epoch);
      const pendingUnresolved = activeUnresolvedMessage();
      if (!next) {
        if (!pendingUnresolved) text('player-message-status', copy.refreshForMessage);
        return false;
      }
      const ownSession = sessionGeneration;
      const ownTargetGen = messageTargetGen;
      if (pendingUnresolved) {
        if (!window.confirm(copy.reconcilePrompt(pendingUnresolved.command.operationId))) return false;
        if (ownSession !== sessionGeneration || ownTargetGen !== messageTargetGen || isMessageSubmitting() ||
            activeUnresolvedMessage()?.command.operationId !== pendingUnresolved.command.operationId) return false;
        unresolved = undefined;
        messageDraft++;
        el<HTMLInputElement>('player-message-text').value = '';
      } else if (target && target.key !== next.key) {
        if (el<HTMLInputElement>('player-message-text').value.length > 0) {
          if (!window.confirm(copy.discardDraft(target.player, next.player))) return false;
          if (ownSession !== sessionGeneration || ownTargetGen !== messageTargetGen || isMessageSubmitting()) return false;
        }
        messageDraft++;
        el<HTMLInputElement>('player-message-text').value = '';
      } else if (target && target.key === next.key) {
        document.getElementById('player-message-form')?.scrollIntoView?.({ block: 'center' });
        el<HTMLInputElement>('player-message-text').focus?.();
        return true;
      }
      messageTargetGen++;
      target = next;
      text('player-message-target', `${next.player.name} · ${next.player.account} · session ${next.player.sessionId}`);
      text('player-message-status', '');
      controls();
      document.getElementById('player-message-form')?.scrollIntoView?.({ block: 'center' });
      el<HTMLInputElement>('player-message-text').focus?.();
      return true;
    },
    reset() {
      sessionGeneration++;
      scheduleReadRequest++;
      scheduleMutationRequest++;
      noticeDraft++;
      messageTargetGen++;
      messageDraft++;
      messageRequest++;
      scheduleReadBusy = undefined;
      scheduleMutation = undefined;
      pending = undefined;
      cancelNeedsRefresh = false;
      target = undefined;
      messageSubmission = undefined;
      unresolved = undefined;
      el<HTMLInputElement>('notice-message').value = '';
      el<HTMLInputElement>('notice-delay').value = '0';
      el<HTMLInputElement>('notice-count').value = '1';
      el<HTMLInputElement>('notice-every').value = '10';
      el<HTMLInputElement>('player-message-text').value = '';
      text('notice-message-status', '');
      setOptionalText('notice-schedule-status', '');
      text('player-message-status', '');
      text('player-message-target', copy.selectTargetHint);
      const cell = document.createElement('td'); cell.colSpan = 5; cell.className = 'empty'; cell.textContent = copy.scheduleNotQueried;
      const row = document.createElement('tr'); row.append(cell); el('notice-rows').replaceChildren(row);
      controls();
    },
  };
}
