import type { components } from '../lib/api.generated';
import { auditSummary } from './audit-log';
type Logins = components['schemas']['AccountLogins'];
type Actions = components['schemas']['AccountActions'];
type Summary = components['schemas']['AccountSummary'];
type Notes = components['schemas']['AccountNotes'];
type Note = components['schemas']['AccountNote'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

// The account page joins the directory row with login history and staff
// actions. Each part loads independently so one missing permission does not
// hide the others.
// Parses "BUG-004, BUG-011" into distinct register IDs; undefined when invalid.
export function bugRefs(raw: string): string[] | undefined {
  const refs = raw.split(/[\s,]+/).map(ref => ref.trim().toUpperCase()).filter(Boolean);
  if (refs.length > 10 || refs.some(ref => !/^BUG-[0-9]{3,6}$/.test(ref)) || new Set(refs).size !== refs.length) return undefined;
  return refs;
}

export function setupAccountPage(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const date = (value: string) => new Date(value).toLocaleString('en-US', { dateStyle: 'short', timeStyle: 'medium' });
  const pt = [document.documentElement?.lang, globalThis.navigator?.language].some(lang => lang?.toLowerCase().startsWith('pt'));
  const copy = pt ? {
    idleStatus: 'Abra uma conta no diretório ou na lista de jogadores online.',
    querying: 'Consultando PostgreSQL…',
    loading: 'Carregando…',
    noAccount: 'Nenhuma conta aberta.',
    notLoaded: 'Conta não carregada.',
    noCharacters: 'Sem personagens.',
    charactersFromDir: 'Lista de personagens disponível ao abrir pelo diretório de contas.',
    loginsNote: 'Últimos 50 logins admitidos no jogo, mantidos por 90 dias.',
    loginsNoteNoIp: 'Últimos 50 logins admitidos no jogo, mantidos por 90 dias. Endereços IP exigem a permissão moderation.account.ip.',
    noLogins: 'Nenhum login registrado.',
    noActions: 'Nenhuma ação da equipe registrada para esta conta.',
    noNotes: 'Nenhuma nota de caso.',
    noteLength: 'Escreva de 3 a 2.000 caracteres.',
    noteBugs: 'Referências de bug devem seguir o formato BUG-004, no máximo 10.',
    noteSaving: 'Salvando nota…',
    noteAdded: 'Nota adicionada.',
    readAt: (at: string) => `Lido em ${at}.`,
    holdPending: (target: string) => `Aguarde a conclusão da nota pendente de ${target} antes de trocar de conta.`,
  } : {
    idleStatus: 'Open an account from the directory or the online player list.',
    querying: 'Querying PostgreSQL…',
    loading: 'Loading…',
    noAccount: 'No account open.',
    notLoaded: 'Account not loaded.',
    noCharacters: 'No characters.',
    charactersFromDir: 'Character list available when opened from the account directory.',
    loginsNote: 'Last 50 admitted game logins, kept 90 days.',
    loginsNoteNoIp: 'Last 50 admitted game logins, kept 90 days. IP addresses need the moderation.account.ip permission.',
    noLogins: 'No logins recorded.',
    noActions: 'No staff actions recorded for this account.',
    noNotes: 'No case notes.',
    noteLength: 'Write 3 to 2,000 characters.',
    noteBugs: 'Bug references must look like BUG-004, at most 10.',
    noteSaving: 'Saving note…',
    noteAdded: 'Note added.',
    readAt: (at: string) => `Read ${at}.`,
    holdPending: (target: string) => `Wait for the pending note on ${target} to finish before switching accounts.`,
  };

  let sessionGeneration = 0;
  let accountGeneration = 0;
  let readRequest = 0;
  let noteRequest = 0;
  let noteDraft = 0;
  let account = '';
  let summary: Summary | undefined;
  let notesReady = false;
  let readBusy: { session: number; accountGen: number; request: number } | undefined;
  let noteSubmission: { session: number; accountGen: number; target: string; request: number; draft: number } | undefined;

  const isReadBusy = () =>
    readBusy !== undefined && readBusy.session === sessionGeneration && readBusy.accountGen === accountGeneration && readBusy.request === readRequest;
  const isNoteBusy = () =>
    noteSubmission !== undefined && noteSubmission.session === sessionGeneration && noteSubmission.accountGen === accountGeneration && noteSubmission.request === noteRequest;

  function syncControls() {
    el<HTMLButtonElement>('account-refresh').disabled = !account || isReadBusy();
    el<HTMLButtonElement>('account-note-submit').disabled = !account || !notesReady || isNoteBusy();
  }

  function rows(id: string, columns: number, values: string[][], empty: string) {
    if (!values.length) {
      const cell = document.createElement('td'); cell.colSpan = columns; cell.className = 'empty'; cell.textContent = empty;
      const row = document.createElement('tr'); row.append(cell); el(id).replaceChildren(row);
      return;
    }
    el(id).replaceChildren(...values.map(cells => {
      const row = document.createElement('tr');
      for (const value of cells) { const cell = document.createElement('td'); cell.textContent = value; row.append(cell); }
      return row;
    }));
  }

  function renderCharacters() {
    rows('account-characters', 4, (summary?.characters ?? []).map(character => [String(character.slot + 1), character.name,
      `class ${character.class} · level ${character.level}`, character.evolution || 'mortal']),
      summary ? copy.noCharacters : copy.charactersFromDir);
  }

  function noteList(lines: string[]) {
    el('account-notes').replaceChildren(...lines.map(line => { const li = document.createElement('li'); li.textContent = line; return li; }));
  }

  function renderNotes(notes: Note[]) {
    noteList(notes.length ? notes.map(note => `${date(note.at)} · ${note.actor}${note.bugRefs.length ? ` · ${note.bugRefs.join(', ')}` : ''} — ${note.body}`) : [copy.noNotes]);
  }

  function clearAccountView(statusText: string, emptyRowsText: string, clearDraft: boolean) {
    notesReady = false;
    el('account-name').textContent = '—';
    el('account-status').textContent = statusText;
    el('account-logins-note').textContent = copy.loginsNote;
    for (const [id, columns] of [['account-characters', 4], ['account-logins', 3], ['account-actions', 5]] as const) {
      rows(id, columns, [], emptyRowsText);
    }
    el('account-notes').replaceChildren();
    if (clearDraft) {
      noteDraft++;
      el<HTMLTextAreaElement>('account-note-body').value = '';
      el<HTMLInputElement>('account-note-bugs').value = '';
      el('account-note-status').textContent = '';
    }
    syncControls();
  }

  async function load() {
    if (!account) return;
    const ownSession = sessionGeneration;
    const ownAccountGen = accountGeneration;
    const ownAccount = account;
    const currentRead = ++readRequest;
    readBusy = { session: ownSession, accountGen: ownAccountGen, request: currentRead };
    syncControls();
    el('account-status').textContent = copy.querying;
    const path = `/staff/accounts/${encodeURIComponent(ownAccount)}`;
    const [logins, actions, notes] = await Promise.allSettled([
      api<Logins>(`${path}/logins`),
      api<Actions>(`${path}/actions`),
      api<Notes>(`${path}/notes`),
    ]);
    if (ownSession !== sessionGeneration || ownAccountGen !== accountGeneration || currentRead !== readRequest || account !== ownAccount) return;

    const loginsValid = logins.status === 'fulfilled' && logins.value?.version === 1 && Array.isArray(logins.value.logins) &&
      typeof logins.value.account === 'string' && logins.value.account.toLowerCase() === ownAccount;
    const actionsValid = actions.status === 'fulfilled' && actions.value?.version === 1 && Array.isArray(actions.value.entries) &&
      typeof actions.value.account === 'string' && actions.value.account.toLowerCase() === ownAccount;
    const notesValid = notes.status === 'fulfilled' && notes.value?.version === 1 && Array.isArray(notes.value.notes) &&
      typeof notes.value.account === 'string' && notes.value.account.toLowerCase() === ownAccount;

    const loginsError = logins.status === 'rejected' ? logins.reason : new Error('Invalid logins snapshot');
    const actionsError = actions.status === 'rejected' ? actions.reason : new Error('Invalid actions snapshot');
    const notesError = notes.status === 'rejected' ? notes.reason : new Error('Invalid notes snapshot');

    if (!loginsValid && !actionsValid && !notesValid) {
      notesReady = false;
      summary = undefined;
      el('account-name').textContent = '—';
      el('account-logins-note').textContent = copy.loginsNote;
      rows('account-characters', 4, [], copy.notLoaded);
      rows('account-logins', 3, [], explain(loginsError));
      rows('account-actions', 5, [], explain(actionsError));
      noteList([explain(notesError)]);
      el('account-status').textContent = explain(loginsError);
    } else {
      el('account-name').textContent = ownAccount;
      renderCharacters();
      notesReady = notesValid;
      if (notesValid && notes.status === 'fulfilled') renderNotes(notes.value.notes);
      else noteList([explain(notesError)]);

      if (loginsValid && logins.status === 'fulfilled') {
        el('account-logins-note').textContent = logins.value.ipVisible ? copy.loginsNote : copy.loginsNoteNoIp;
        rows('account-logins', 3, logins.value.logins.map(login => [date(login.at), String(login.channel), login.clientIp || 'hidden']), copy.noLogins);
      } else {
        el('account-logins-note').textContent = copy.loginsNote;
        rows('account-logins', 3, [], explain(loginsError));
      }

      if (actionsValid && actions.status === 'fulfilled') {
        rows('account-actions', 5, actions.value.entries.map(entry => [date(entry.at), entry.actor || '—', entry.action, entry.result,
          auditSummary(entry) || '—']), copy.noActions);
      } else {
        rows('account-actions', 5, [], explain(actionsError));
      }

      const asOf = loginsValid && logins.status === 'fulfilled'
        ? logins.value.asOf
        : notesValid && notes.status === 'fulfilled'
          ? notes.value.asOf
          : actionsValid && actions.status === 'fulfilled'
            ? actions.value.asOf
            : '';
      el('account-status').textContent = asOf ? copy.readAt(date(asOf)) : explain(loginsError);
    }

    if (ownSession === sessionGeneration && ownAccountGen === accountGeneration && currentRead === readRequest) {
      readBusy = undefined;
      syncControls();
    }
  }

  el<HTMLTextAreaElement>('account-note-body').addEventListener('input', () => { noteDraft++; });
  el<HTMLInputElement>('account-note-bugs').addEventListener('input', () => { noteDraft++; });

  el<HTMLFormElement>('account-note-form').addEventListener('submit', async event => {
    event.preventDefault();
    if (!account || !notesReady || isNoteBusy()) return;
    const body = el<HTMLTextAreaElement>('account-note-body').value.trim();
    const rawBugs = el<HTMLInputElement>('account-note-bugs').value;
    const refs = bugRefs(rawBugs);
    if ([...body].length < 3 || [...body].length > 2000) { el('account-note-status').textContent = copy.noteLength; return; }
    if (!refs) { el('account-note-status').textContent = copy.noteBugs; return; }
    const ownSession = sessionGeneration;
    const ownAccountGen = accountGeneration;
    const ownAccount = account;
    const ownDraft = noteDraft;
    const ownRequest = ++noteRequest;
    noteSubmission = { session: ownSession, accountGen: ownAccountGen, target: ownAccount, request: ownRequest, draft: ownDraft };
    syncControls();
    el('account-note-status').textContent = copy.noteSaving;
    try {
      await api<Note>(`/staff/accounts/${encodeURIComponent(ownAccount)}/notes`, 'POST', { version: 1, body, bugRefs: refs });
      if (ownSession !== sessionGeneration || ownAccountGen !== accountGeneration || ownRequest !== noteRequest || account !== ownAccount) return;
      if (ownDraft === noteDraft && el<HTMLTextAreaElement>('account-note-body').value.trim() === body && el<HTMLInputElement>('account-note-bugs').value === rawBugs) {
        el<HTMLTextAreaElement>('account-note-body').value = '';
        el<HTMLInputElement>('account-note-bugs').value = '';
      }
      el('account-note-status').textContent = copy.noteAdded;
      noteSubmission = undefined;
      syncControls();
      void load();
    } catch (error) {
      if (ownSession !== sessionGeneration || ownAccountGen !== accountGeneration || ownRequest !== noteRequest || account !== ownAccount) return;
      el('account-note-status').textContent = explain(error);
    } finally {
      if (ownSession === sessionGeneration && ownAccountGen === accountGeneration && ownRequest === noteRequest) {
        noteSubmission = undefined;
        syncControls();
      }
    }
  });

  el('account-refresh').addEventListener('click', () => void load());

  return {
    open(name: string, row?: Summary, options?: { scroll?: boolean }) {
      const normalized = name.trim().toLowerCase();
      if (!/^[a-z0-9]{1,12}$/.test(normalized)) return false;
      if (isNoteBusy() && noteSubmission!.target !== normalized) {
        el('account-note-status').textContent = copy.holdPending(noteSubmission!.target);
        return false;
      }
      if (normalized === account) {
        if (typeof row?.username === 'string' && row.username.toLowerCase() === normalized) summary = row;
        if (options?.scroll !== false) document.getElementById('account')?.scrollIntoView?.({ block: 'start' });
        void load();
        return true;
      }
      accountGeneration++;
      readRequest++;
      noteRequest++;
      readBusy = undefined;
      noteSubmission = undefined;
      account = normalized;
      summary = typeof row?.username === 'string' && row.username.toLowerCase() === normalized ? row : undefined;
      clearAccountView(copy.querying, copy.loading, true);
      if (options?.scroll !== false) document.getElementById('account')?.scrollIntoView?.({ block: 'start' });
      void load();
      return true;
    },
    unresolvedAccount() {
      return isNoteBusy() ? noteSubmission!.target : undefined;
    },
    holdTarget(target: string) {
      el('account-note-status').textContent = copy.holdPending(target);
    },
    reset() {
      sessionGeneration++;
      accountGeneration++;
      readRequest++;
      noteRequest++;
      noteDraft++;
      readBusy = undefined;
      noteSubmission = undefined;
      account = '';
      summary = undefined;
      clearAccountView(copy.idleStatus, copy.noAccount, true);
    },
  };
}
