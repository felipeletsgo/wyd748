import type { components } from '../lib/api.generated';
type Page = components['schemas']['LogPage'];
type Backups = components['schemas']['BackupStatus'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

export const levels = ['emerg', 'alert', 'crit', 'error', 'warning', 'notice', 'info', 'debug'];

// Builds the request for one page; the window is fixed when the newest page
// loads so older pages stay inside it.
export function logQuery(source: string, since: Date, until: Date, priority: string, query: string, cursor = '') {
  const params = new URLSearchParams({ source, since: since.toISOString(), until: until.toISOString(), priority, limit: '200' });
  if (query) params.set('query', query);
  if (cursor) params.set('cursor', cursor);
  return params;
}

export function setupServerLogs(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  let session = 0;
  let logRequest = 0;
  let backupRequest = 0;
  let scope: { source: string; since: Date; until: Date; priority: string; query: string } | undefined;
  let next = '';
  let entryCount = 0;
  let logBusy: { session: number; request: number } | undefined;
  let backupBusy: { session: number; request: number } | undefined;

  const isLogBusy = () => logBusy !== undefined && logBusy.session === session && logBusy.request === logRequest;
  const isBackupBusy = () => backupBusy !== undefined && backupBusy.session === session && backupBusy.request === backupRequest;

  function setEmpty(message: string) {
    const empty = document.getElementById('logs-empty');
    if (!empty) return;
    empty.textContent = message;
    empty.hidden = !message;
  }

  function setBackupReceipt(last: string, size: string, restore: string) {
    el('backup-last').textContent = last;
    el('backup-size').textContent = size;
    el('backup-restore').textContent = restore;
  }

  function syncLogControls() {
    const busy = isLogBusy();
    el<HTMLButtonElement>('logs-submit').disabled = busy;
    el<HTMLButtonElement>('logs-older').disabled = busy || !next;
  }

  function render(page: Page, append: boolean) {
    const rows = page.entries.map(entry => {
      const row = document.createElement('tr');
      const at = new Date(entry.time);
      const time = document.createElement('td'); time.textContent = at.toISOString().replace('T', ' ').slice(0, 19);
      const local = document.createElement('small'); local.textContent = at.toLocaleString('en-US'); time.append(local);
      const level = document.createElement('td'); level.textContent = levels[entry.priority] ?? String(entry.priority);
      if (entry.priority <= 3) level.className = 'log-error'; else if (entry.priority === 4) level.className = 'log-warning';
      const message = document.createElement('td'); message.className = 'log-message'; message.textContent = entry.message;
      row.append(time, level, message);
      return row;
    });
    if (append) {
      el('logs-rows').append(...rows);
      entryCount += page.entries.length;
    } else {
      el('logs-rows').replaceChildren(...rows);
      entryCount = page.entries.length;
    }
    next = page.nextCursor ?? '';
    setEmpty(!next && entryCount === 0 ? 'No entries in this window.' : '');
    const suffix = !next
      ? ' · start of the window reached'
      : entryCount === 0
        ? (page.truncated ? ' · page ended early by the scan limit with no matches yet; use Older to continue' : ' · no matches yet; use Older to continue')
        : (page.truncated ? ' · page ended early by the scan limit; use Older to continue' : '');
    el('logs-status').textContent = `${entryCount} line(s) shown${suffix}.`;
  }

  async function load(append: boolean) {
    if (!scope || (append && (isLogBusy() || !next))) return;
    const ownSession = session;
    const current = ++logRequest;
    const activeScope = scope;
    const cursor = append ? next : '';
    logBusy = { session: ownSession, request: current };
    if (!append) {
      next = '';
      entryCount = 0;
      el('logs-rows').replaceChildren();
      setEmpty('');
    }
    syncLogControls();
    el('logs-status').textContent = 'Reading logs…';
    try {
      const page = await api<Page>(`/staff/logs?${logQuery(activeScope.source, activeScope.since, activeScope.until, activeScope.priority, activeScope.query, cursor)}`);
      if (ownSession !== session || current !== logRequest) return;
      if (page.version !== 1 || !Array.isArray(page.entries)) throw new Error('Invalid log page');
      render(page, append);
    } catch (error) {
      if (ownSession !== session || current !== logRequest) return;
      if (!append) { next = ''; entryCount = 0; el('logs-rows').replaceChildren(); setEmpty(''); }
      el('logs-status').textContent = explain(error);
    } finally {
      if (ownSession === session && current === logRequest) {
        logBusy = undefined;
        syncLogControls();
      }
    }
  }

  async function refreshBackups() {
    if (isBackupBusy()) return;
    const ownSession = session;
    const current = ++backupRequest;
    backupBusy = { session: ownSession, request: current };
    el<HTMLButtonElement>('backup-refresh').disabled = true;
    try {
      const value = await api<Backups>('/staff/backups');
      if (ownSession !== session || current !== backupRequest) return;
      if (value.version !== 1) throw new Error('Invalid backup status');
      const backup = value.backup, restore = value.restoreTest;
      const last = backup ? `${new Date(backup.at).toLocaleString('en-US')} · ${backup.archive}` : 'No backup receipt recorded';
      const size = backup?.bytes
        ? `${(backup.bytes / 1048576).toFixed(1)} MiB · ${backup.sha256 ? `${backup.sha256.slice(0, 16)}…` : '—'}`
        : (backup?.sha256 ? `${backup.sha256.slice(0, 16)}…` : '—');
      const restoreText = restore ? `${new Date(restore.at).toLocaleString('en-US')} · ${restore.restoredAccounts ?? 0} accounts restored` : 'No restore test recorded';
      setBackupReceipt(last, size, restoreText);
    } catch (error) {
      if (ownSession !== session || current !== backupRequest) return;
      setBackupReceipt(explain(error), 'Unavailable', 'Unavailable');
    } finally {
      if (ownSession === session && current === backupRequest) {
        backupBusy = undefined;
        el<HTMLButtonElement>('backup-refresh').disabled = false;
      }
    }
  }

  el<HTMLFormElement>('logs-form').addEventListener('submit', event => {
    event.preventDefault();
    const minutes = Number(el<HTMLSelectElement>('logs-window').value);
    const until = new Date();
    scope = { source: el<HTMLSelectElement>('logs-source').value, since: new Date(until.getTime() - minutes * 60000), until,
      priority: el<HTMLSelectElement>('logs-priority').value, query: el<HTMLInputElement>('logs-query').value.trim() };
    void load(false);
  });
  el('logs-older').addEventListener('click', () => void load(true));
  el('backup-refresh').addEventListener('click', () => void refreshBackups());
  return {
    refreshBackups,
    reset() {
      session++; logRequest++; backupRequest++;
      scope = undefined; next = ''; entryCount = 0; logBusy = undefined; backupBusy = undefined;
      el<HTMLButtonElement>('logs-submit').disabled = false;
      el<HTMLButtonElement>('logs-older').disabled = true;
      el<HTMLButtonElement>('backup-refresh').disabled = false;
      el('logs-status').textContent = 'Not queried. Times are shown in UTC and in your local time.';
      el('logs-rows').replaceChildren();
      setEmpty('No query has been made.');
      setBackupReceipt('—', '—', '—');
    },
  };
}
