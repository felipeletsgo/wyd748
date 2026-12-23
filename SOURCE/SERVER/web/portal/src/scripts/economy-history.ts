import type { components } from '../lib/api.generated';
type Page = components['schemas']['EconomyPage'];
type Entry = components['schemas']['EconomyEvent'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

const day = 24 * 60 * 60 * 1000;

// Build the query, or explain why the search is not possible.
export function economyQuery(item: string, account: string, from: string, to: string): URLSearchParams | string {
  const uid = item.trim().toLowerCase().replaceAll('-', '');
  const name = account.trim().toLowerCase();
  if (uid && !/^[0-9a-f]{32}$/.test(uid)) return 'An item UID has 32 hexadecimal characters.';
  if (!/^[a-z0-9]{0,12}$/.test(name)) return 'Invalid account name.';
  const start = from ? new Date(from) : undefined, end = to ? new Date(to) : undefined;
  if (start && Number.isNaN(start.getTime()) || end && Number.isNaN(end.getTime())) return 'Invalid time.';
  if (start && end && start >= end) return 'The end must be after the start.';
  if (!uid && !name && !(start && end && end.getTime() - start.getTime() <= day)) {
    return 'Enter an item UID, an account, or a time range of at most 24 hours.';
  }
  const params = new URLSearchParams({ limit: '50' });
  if (uid) params.set('item', uid);
  if (name) params.set('account', name);
  if (start) params.set('from', start.toISOString());
  if (end) params.set('to', end.toISOString());
  return params;
}

export function economyChange(entry: Entry) {
  const sign = entry.delta > 0 ? '+' : '';
  return `${sign}${entry.delta.toLocaleString('en-US')} → ${entry.balanceAfter.toLocaleString('en-US')}`;
}

export function setupEconomyHistory(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const text = (id: string, value: string) => { el(id).textContent = value; };
  const date = (value: string) => new Date(value).toLocaleString('en-US', { dateStyle: 'short', timeStyle: 'medium' });
  const hint = 'Enter an item UID, an account, or a time range of at most 24 hours.';
  const footer = 'Newest first · 50 events per page';
  let generation = 0; // A newer search or a reset discards older answers.
  let busy = false;
  let query: URLSearchParams | undefined;
  let next = 0, before = 0;

  function controls() {
    el<HTMLButtonElement>('economy-newest').disabled = busy || !query || before === 0;
    el<HTMLButtonElement>('economy-older').disabled = busy || next === 0;
  }

  function empty(message: string) {
    const cell = document.createElement('td'); cell.colSpan = 6; cell.className = 'empty'; cell.textContent = message;
    const row = document.createElement('tr'); row.append(cell); el('economy-rows').replaceChildren(row);
  }

  function cell(value: string, note = '') {
    const node = document.createElement('td'); node.textContent = value;
    if (note) { const small = document.createElement('small'); small.textContent = note; node.append(small); }
    return node;
  }

  // Follow a value without copying it into the form.
  function link(value: string, input: string, other: string) {
    const button = document.createElement('button'); button.type = 'button'; button.className = 'economy-link'; button.textContent = value;
    button.addEventListener('click', () => {
      el<HTMLInputElement>(input).value = value; el<HTMLInputElement>(other).value = '';
      search();
    });
    return button;
  }

  function render(value: Page) {
    const rows = value.entries.map(entry => {
      const row = document.createElement('tr');
      const account = document.createElement('td');
      if (entry.account) account.append(link(entry.account, 'economy-account', 'economy-item'));
      if (entry.counterpart) { const other = document.createElement('small'); other.textContent = `with ${entry.counterpart}`; account.append(other); }
      const item = cell(entry.itemId ? entry.itemName || `Item ${entry.itemId}` : 'Gold',
        entry.itemId ? `#${entry.itemId} · ${entry.effects.join(' ')}${entry.location ? ` · ${entry.location}` : ''}` : '');
      for (const uid of [entry.itemUid, entry.relatedUid]) if (uid) item.append(link(uid, 'economy-item', 'economy-account'));
      row.append(cell(date(entry.at), `#${entry.id} · CH${entry.channel}`), account, cell(entry.kind.replaceAll('_', ' ')), item,
        cell(economyChange(entry)), cell(entry.reason.replaceAll('_', ' '), entry.detail));
      return row;
    });
    if (rows.length) el('economy-rows').replaceChildren(...rows); else empty('No event matches this search.');
    text('economy-status', `Read from PostgreSQL at ${date(value.asOf)}.`);
    text('economy-page', `${rows.length} event${rows.length === 1 ? '' : 's'} · ${before ? 'older page' : 'newest first'}`);
  }

  async function load(from: number) {
    if (!query) return;
    const own = ++generation;
    const params = new URLSearchParams(query);
    if (from) params.set('before', String(from));
    busy = true; controls();
    text('economy-status', 'Querying PostgreSQL…');
    try {
      const value = await api<Page>(`/staff/economy/events?${params}`);
      if (own !== generation) return;
      if (value.version !== 1 || !Array.isArray(value.entries) || value.entries.length > 100) throw new Error('Invalid economy page');
      before = from; next = value.nextBefore;
      render(value);
    } catch (error) {
      if (own !== generation) return;
      before = next = 0;
      empty('Economy history unavailable.');
      text('economy-status', explain(error)); text('economy-page', footer);
    } finally {
      if (own === generation) { busy = false; controls(); }
    }
  }

  function search() {
    const value = (id: string) => el<HTMLInputElement>(id).value;
    const built = economyQuery(value('economy-item'), value('economy-account'), value('economy-from'), value('economy-to'));
    if (typeof built === 'string') { text('economy-status', built); return; }
    query = built; before = next = 0;
    empty('Loading events…');
    void load(0);
  }

  el<HTMLFormElement>('economy-form').addEventListener('submit', event => { event.preventDefault(); search(); });
  el('economy-older').addEventListener('click', () => { if (!busy && next) void load(next); });
  el('economy-newest').addEventListener('click', () => { if (!busy && before) void load(0); });
  return {
    reset() {
      generation++; busy = false; query = undefined; before = next = 0;
      for (const id of ['economy-item', 'economy-account', 'economy-from', 'economy-to']) el<HTMLInputElement>(id).value = '';
      text('economy-status', hint); text('economy-page', footer);
      empty('No query has been made.'); controls();
    },
  };
}
