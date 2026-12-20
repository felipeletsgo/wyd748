import type { components } from '../lib/api.generated';
type Page = components['schemas']['AuditPage'];
type Entry = components['schemas']['AuditEntry'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

// Bounded one-line summary; values are rendered as text, never as HTML.
export function auditSummary(entry: Entry) {
  const parts = Object.entries(entry.details ?? {}).map(([key, value]) => `${key}=${typeof value === 'string' ? value : JSON.stringify(value)}`);
  const summary = parts.join(' · ');
  return summary.length > 240 ? `${summary.slice(0, 239)}…` : summary;
}

export function setupAuditLog(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const text = (id: string, value: string) => { el(id).textContent = value; };
  const date = (value: string) => new Date(value).toLocaleString('en-US', { dateStyle: 'short', timeStyle: 'medium' });
  let session = 0;
  let requestGeneration = 0;
  let filterGeneration = 0;
  let page: Page | undefined;
  let filters = { actor: '', action: '' };
  let before = 0;
  let activeRequest: { session: number; request: number; filter: number; before: number } | undefined;

  const isBusy = () => activeRequest !== undefined && activeRequest.session === session && activeRequest.request === requestGeneration;

  function controls() {
    const busy = isBusy();
    el<HTMLButtonElement>('audit-newest').disabled = busy || !page || before === 0;
    el<HTMLButtonElement>('audit-older').disabled = busy || !page?.nextBefore;
  }

  function empty(message: string) {
    const cell = document.createElement('td'); cell.colSpan = 5; cell.className = 'empty'; cell.textContent = message;
    const row = document.createElement('tr'); row.append(cell); el('audit-rows').replaceChildren(row);
  }

  function render(value: Page) {
    page = value;
    const rows = value.entries.map(entry => {
      const row = document.createElement('tr');
      const time = document.createElement('td'); time.textContent = date(entry.at);
      const id = document.createElement('small'); id.textContent = `#${entry.id} · ${entry.clientIp}`; time.append(id);
      row.append(time);
      for (const content of [entry.actor || '—', entry.action, entry.result]) {
        const cell = document.createElement('td'); cell.textContent = content; row.append(cell);
      }
      const details = document.createElement('td'); details.className = 'audit-details'; details.textContent = auditSummary(entry) || '—';
      row.append(details);
      return row;
    });
    if (rows.length) el('audit-rows').replaceChildren(...rows); else empty('No audit entries match this search.');
    text('audit-status', `Read from PostgreSQL at ${date(value.asOf)}.`);
    text('audit-page', `${value.entries.length} entr${value.entries.length === 1 ? 'y' : 'ies'} · ${before ? 'older page' : 'newest first'}`);
    controls();
  }

  async function load(nextBefore = 0, queryFilters = { ...filters }, ownFilter = filterGeneration) {
    const ownSession = session;
    const current = ++requestGeneration;
    activeRequest = { session: ownSession, request: current, filter: ownFilter, before: nextBefore };
    controls();
    text('audit-status', 'Querying PostgreSQL…');
    try {
      const params = new URLSearchParams({ limit: '50' });
      if (queryFilters.actor) params.set('actor', queryFilters.actor);
      if (queryFilters.action) params.set('action', queryFilters.action);
      if (nextBefore) params.set('before', String(nextBefore));
      const value = await api<Page>(`/staff/audit?${params}`);
      if (ownSession !== session || current !== requestGeneration || ownFilter !== filterGeneration) return;
      if (value.version !== 1 || !Array.isArray(value.entries) || value.entries.length > 100) throw new Error('Invalid audit page');
      before = nextBefore;
      render(value);
    } catch (error) {
      if (ownSession !== session || current !== requestGeneration || ownFilter !== filterGeneration) return;
      page = undefined;
      before = 0;
      empty('Audit history unavailable.');
      text('audit-status', explain(error));
      text('audit-page', 'Newest first · 50 entries per page');
    } finally {
      if (ownSession === session && current === requestGeneration) {
        activeRequest = undefined;
        controls();
      }
    }
  }

  el<HTMLFormElement>('audit-form').addEventListener('submit', event => {
    event.preventDefault();
    const actor = el<HTMLInputElement>('audit-actor').value.trim().toLowerCase();
    const action = el<HTMLInputElement>('audit-action').value.trim();
    if (!/^[a-z0-9]{0,12}$/.test(actor) || !/^[a-z0-9._-]{0,64}$/.test(action)) { text('audit-status', 'Invalid filter.'); return; }
    filterGeneration++;
    requestGeneration++;
    activeRequest = undefined;
    filters = { actor, action };
    page = undefined;
    before = 0;
    empty('Loading audit entries…');
    text('audit-page', 'Newest first · 50 entries per page');
    controls();
    void load(0, { actor, action }, filterGeneration);
  });
  el('audit-older').addEventListener('click', () => {
    if (isBusy() || !page?.nextBefore) return;
    void load(page.nextBefore, { ...filters }, filterGeneration);
  });
  el('audit-newest').addEventListener('click', () => {
    if (isBusy() || !page || before === 0) return;
    void load(0, { ...filters }, filterGeneration);
  });
  return {
    refresh() {
      if (isBusy()) return;
      void load(before, { ...filters }, filterGeneration);
    },
    reset() {
      session++; requestGeneration++; filterGeneration++;
      activeRequest = undefined; page = undefined; before = 0; filters = { actor: '', action: '' };
      el<HTMLInputElement>('audit-actor').value = ''; el<HTMLInputElement>('audit-action').value = '';
      text('audit-status', 'Waiting for a query.'); text('audit-page', 'Newest first · 50 entries per page');
      empty('No query has been made.'); controls();
    },
  };
}
