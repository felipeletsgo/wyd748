import type { components } from '../lib/api.generated';
type Page = components['schemas']['EconomyPage'];
type Entry = components['schemas']['EconomyEvent'];
type TotalsPage = components['schemas']['EconomyTotalsPage'];
type Total = components['schemas']['EconomyTotal'];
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

const totalsText = {
  en: {
    title: 'Sums of older events', day: 'DAY (UTC)', item: 'ITEM', kind: 'EVENT', reason: 'REASON', events: 'EVENTS', change: 'CHANGE',
    newest: 'Newest sums', older: 'Older sums', gold: 'Gold', month: 'complete month', loading: 'Reading the sums…', none: 'This account has no sums.',
    hint: 'Search an account to read its sums. The server replaces old events by sums, without the exact time or the item UID.',
    paused: 'The history cut is stopped, because an audit found a difference.',
    unavailable: 'The sums are not available.', page: (count: number) => `${count} sum${count === 1 ? '' : 's'}`,
  },
  pt: {
    title: 'Somas dos eventos antigos', day: 'DIA (UTC)', item: 'ITEM', kind: 'EVENTO', reason: 'MOTIVO', events: 'EVENTOS', change: 'MUDANÇA',
    newest: 'Somas mais novas', older: 'Somas mais antigas', gold: 'Gold', month: 'mês completo', loading: 'Lendo as somas…', none: 'Esta conta não tem somas.',
    hint: 'Pesquise uma conta para ver as somas. O servidor troca eventos antigos por somas, sem o horário exato nem o UID do item.',
    paused: 'A limpeza do histórico está parada, porque uma conferência achou uma diferença.',
    unavailable: 'As somas não estão disponíveis.', page: (count: number) => `${count} soma${count === 1 ? '' : 's'}`,
  },
};

// The sums have their own list, search and pages. They never mix with events.
function setupEconomyTotals(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(`economy-totals-${id}`) as T;
  const portuguese = [document.documentElement?.lang, globalThis.navigator?.language].some(lang => lang?.toLowerCase().startsWith('pt'));
  const copy = totalsText[portuguese ? 'pt' : 'en'], locale = portuguese ? 'pt-BR' : 'en-US';
  for (const id of ['title', 'day', 'item', 'kind', 'reason', 'events', 'change'] as const) el(id).textContent = copy[id];
  for (const id of ['newest', 'older'] as const) el(id).ariaLabel = copy[id];
  let generation = 0, busy = false, account = '', offset = 0, next = 0;

  function show(status: string, page = '') {
    el('status').textContent = status; el('page').textContent = page;
    el<HTMLButtonElement>('newest').disabled = busy || offset === 0;
    el<HTMLButtonElement>('older').disabled = busy || next === 0;
  }

  function render(total: Total) {
    const row = document.createElement('tr');
    const day = total.month ? `${total.day.slice(0, 7)} (${copy.month})` : total.day;
    const item = total.itemId ? `${total.itemName || `Item ${total.itemId}`} #${total.itemId}` : copy.gold;
    const change = `${total.delta > 0 ? '+' : ''}${total.delta.toLocaleString(locale)}`;
    for (const value of [day, item, total.kind.replaceAll('_', ' '), total.reason.replaceAll('_', ' '), total.events.toLocaleString(locale), change]) {
      const cell = document.createElement('td'); cell.textContent = value; row.append(cell);
    }
    return row;
  }

  async function load(from: number) {
    const own = ++generation;
    busy = true; show(copy.loading);
    try {
      const value = await api<TotalsPage>(`/staff/economy/totals?${new URLSearchParams({ account, limit: '50', offset: String(from) })}`);
      if (own !== generation) return;
      if (value.version !== 1 || !Array.isArray(value.entries) || value.entries.length > 100) throw new Error('Invalid economy sums');
      busy = false; offset = from; next = value.nextOffset;
      el('rows').replaceChildren(...value.entries.map(render));
      show([value.entries.length ? '' : copy.none, value.cutPaused ? copy.paused : ''].filter(Boolean).join(' '), copy.page(value.entries.length));
    } catch (error) {
      if (own !== generation) return;
      busy = false; offset = next = 0;
      el('rows').replaceChildren();
      show(`${copy.unavailable} ${explain(error)}`);
    }
  }

  function search(name: string) {
    account = name; generation++; busy = false; offset = next = 0;
    el('rows').replaceChildren();
    if (account) void load(0); else show(copy.hint);
  }
  el('older').addEventListener('click', () => { if (!busy && next) void load(next); });
  el('newest').addEventListener('click', () => { if (!busy && offset) void load(0); });
  search('');
  return search;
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
  const searchTotals = setupEconomyTotals(api, explain);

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
    searchTotals(built.get('account') ?? '');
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
      searchTotals('');
    },
  };
}
