import type { components } from '../lib/api.generated';
type Search = components['schemas']['ContentSearch'];
type Item = components['schemas']['ContentItem'];
type Mob = components['schemas']['ContentMob'];
type Issues = components['schemas']['ContentIssues'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

// The server reports the effective rate the World rolls (level band, special
// slots, cap) before the killer's drop bonus; zero or always means every kill.
export const chance = (oneIn: number, always = false) => always || oneIn <= 0 ? 'every kill' : `1 in ${oneIn.toLocaleString('en-US')}`;
const base = (oneIn: number, baseOneIn?: number) => baseOneIn && baseOneIn !== oneIn ? ` (base 1 in ${baseOneIn.toLocaleString('en-US')})` : '';
function dropChance(drop: components['schemas']['ContentMobItem'] | Item['droppedBy'][number], perKill = false) {
  if (drop.fixedPercent) return `${drop.fixedPercent}% per kill`;
  const rate = drop.oneIn ?? 0;
  const suffix = perKill && !drop.always && rate > 0 ? ' per kill' : '';
  return chance(rate, drop.always) + suffix + base(rate, drop.baseOneIn);
}
const roles: Record<string, string> = { leader: 'leader', follower: 'follower', both: 'leader and follower' };
const reservations: Record<string, string> = { item_instance: 'item instance', colosseum: 'Colosseum' };

function questRole(q: Item['quests'][number], pt: boolean) {
  const ids = q.alternatives?.join(pt ? ' ou ' : ' or ');
  switch (q.role) {
    case 'exchange_input': return pt ? 'Arma +6 equipada por ' + ids : 'Exchange equipped +6 weapon for ' + ids;
    case 'exchange_output': return pt ? 'Receba com uma destas armas +6 equipadas: ' + ids : 'Receive for one equipped +6 weapon from ' + ids;
    case 'recharge': {
      const counter = pt && q.counter === 'Kefra entries' ? 'entradas em Kefra' : q.counter;
      return pt ? 'Consome 1 apenas com saldo zero para adicionar ' + q.quantity + ' ' + counter
        : 'Consumes 1 only at zero balance to add ' + q.quantity + ' ' + counter;
    }
    default: return pt ? { required: 'necessário', consumed: 'consumido', reward: 'recompensa' }[q.role] : q.role;
  }
}

function bootLines(rows: Item['boot'], pt: boolean) {
  if (!rows) return [];
  if (!rows.length) return pt
    ? ['Sem registros na inicializa\u00e7\u00e3o.', 'Cadastro original']
    : ['No startup references.', 'Authored data'];
  const source = pt
    ? { referenced: 'Com referência de spawn', reserved: 'Reservado', unreferenced: 'Sem referência de spawn' }
    : { referenced: 'Spawn reference', reserved: 'Reserved', unreferenced: 'No spawn reference' };
  const kind = pt
    ? { drop: 'Drop', sale: 'Venda', lesson: 'Treino', stock: 'Estoque', template: 'Modelo' }
    : { drop: 'Drop', sale: 'Sale', lesson: 'Lesson', stock: 'Stock', template: 'Template' };
  return [
    pt ? 'Dados na inicialização. A disponibilidade atual pode mudar.' : 'Startup snapshot. Current availability may differ.',
    ...rows.map(r => [
      (pt ? 'Canal ' : 'Channel ') + r.channel, r.npc, source[r.source], ...(r.owners ?? []),
      kind[r.kind], ...(r.kind === 'template' ? [] : ['#' + r.itemId, 'slot ' + r.slot]),
    ].join(' · ')),
    pt ? 'Cadastro original' : 'Authored data',
  ];
}

export function itemLines(item: Item, pt = false) {
  return [
    ...bootLines(item.boot, pt),
    ...(item.taughtBy ?? []).map(s => (pt ? 'Habilidade ensinada por ' : 'Skill taught by ') + s.npc + ' · ' + s.slot),
    ...(item.authoredBy ?? []).filter(s => !item.soldBy.some(row => row.npc === s.npc) &&
      !item.taughtBy?.some(row => row.npc === s.npc && row.slot === s.slot))
      .map(s => (pt ? 'Cadastro sem venda · ' : 'Authored only · ') + s.npc + ' · ' + s.slot),
    ...item.soldBy.map(s => (item.boot ? (pt ? 'Venda \u00b7 ' : 'Sale \u00b7 ') : 'Sold by ') + `${s.npc} (slot ${s.slot})`),
    ...item.droppedBy.map(d => (item.boot ? (pt ? 'Drop \u00b7 ' : 'Drop \u00b7 ') : 'Dropped by ') + `${d.mob} · carry slot ${d.slot} · ${dropChance(d, true)}`),
    ...item.quests.map(q => (pt ? 'Missão ' : 'Quest ') + q.name + ' (#' + q.id + ') · ' + questRole(q, pt)),
  ];
}

export function mobLines(mob: Mob, pt = false) {
  return [
    ...bootLines(mob.boot, pt),
    `${mob.kind === 'monster' ? 'Monster' : 'NPC'} · level ${mob.level}${mob.gold ? ` · gold ${mob.gold}` : ''}${mob.merchant ? ' · merchant' : ''}`,
    ...mob.spawns.map(s => `${s.reserved ? `Reserved for ${reservations[s.reserved] ?? s.reserved} (no open-world spawn): ` : 'Spawns via '}NPCGener[${s.generator}] as ${roles[s.role] ?? s.role} at ${s.x}, ${s.y} · up to ${s.maxMobs}${s.enabled ? '' : ' · disabled'}`),
    ...mob.drops.map(d => (mob.boot ? (pt ? 'Drop \u00b7 ' : 'Drop \u00b7 ') : 'Drops ') + `${d.name || d.itemId} (${d.itemId}) · slot ${d.slot} · ${dropChance(d)}`),
    ...(mob.lessons ?? []).map(d => (pt ? 'Ensina habilidade ' : 'Teaches skill ') + d.name + ' (' + d.itemId + ') · ' + d.slot),
    ...(mob.stock ?? []).filter(d => !mob.sells.length && !mob.lessons?.some(l => l.slot === d.slot))
      .map(d => (pt ? 'Cadastro sem venda · ' : 'Authored only · ') + d.name + ' (' + d.itemId + ') · ' + d.slot),
    ...mob.sells.map(d => (mob.boot ? (pt ? 'Venda \u00b7 ' : 'Sale \u00b7 ') : 'Sells ') + `${d.name || d.itemId} (${d.itemId}) · slot ${d.slot}`),
  ];
}

export function setupContentIndex(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const pt = document.documentElement?.lang?.toLowerCase().startsWith('pt') ?? false;
  const input = el<HTMLInputElement>('content-query');
  let session = 0;
  let searchRequest = 0;
  let detailRequest = 0;
  let selectedDetailKey = '';
  let searchBusy: { session: number; request: number } | undefined;
  let detailBusy: { session: number; request: number } | undefined;

  function syncBusy() {
    el('content-hits').setAttribute?.('aria-busy', String(searchBusy !== undefined && searchBusy.session === session && searchBusy.request === searchRequest));
    el('content-detail').setAttribute?.('aria-busy', String(detailBusy !== undefined && detailBusy.session === session && detailBusy.request === detailRequest));
  }

  function list(id: string, lines: string[]) {
    el(id).replaceChildren(...lines.map(line => { const li = document.createElement('li'); li.textContent = line; return li; }));
  }

  function commitDetail(title: string, lines: string[], status: string) {
    el('content-detail-title').textContent = title;
    list('content-detail', lines);
    el('content-status').textContent = status;
  }

  async function openDetail(selectionKey: string, load: () => Promise<{ title: string; lines: string[] }>) {
    const ownSession = session;
    const requestId = ++detailRequest;
    selectedDetailKey = selectionKey;
    detailBusy = { session: ownSession, request: requestId };
    syncBusy();
    commitDetail('', [], 'Loading…');
    try {
      const detail = await load();
      if (ownSession !== session || requestId !== detailRequest || selectedDetailKey !== selectionKey) return;
      commitDetail(detail.title, detail.lines, '');
    } catch (error) {
      if (ownSession !== session || requestId !== detailRequest || selectedDetailKey !== selectionKey) return;
      commitDetail('', [], explain(error));
    } finally {
      if (ownSession === session && requestId === detailRequest) {
        detailBusy = undefined;
        syncBusy();
      }
    }
  }

  function open(kind: string, key: string, name: string) {
    return openDetail(`${kind}:${key}`, async () => {
      if (kind === 'item') {
        const item = await api<Item>(`/staff/content/items/${encodeURIComponent(key)}`);
        const lines = itemLines(item, pt);
        return { title: name, lines: lines.length ? lines : ['Not sold, dropped or used by any quest in the loaded data.'] };
      }
      const mob = await api<Mob>(`/staff/content/mobs/${encodeURIComponent(key)}`);
      return { title: name, lines: mobLines(mob, pt) };
    });
  }

  function clearSearch() {
    searchRequest++;
    detailRequest++;
    selectedDetailKey = '';
    searchBusy = detailBusy = undefined;
    el('content-hits').replaceChildren();
    commitDetail('', [], '');
    syncBusy();
  }

  input.addEventListener('input', clearSearch);
  el<HTMLFormElement>('content-form').addEventListener('submit', event => {
    event.preventDefault();
    clearSearch();
    void search(input.value.trim());
  });

  async function search(query: string, cursor = '') {
    if (!query) return;
    const ownSession = session;
    const requestId = ++searchRequest;
    searchBusy = { session: ownSession, request: requestId };
    syncBusy();
    el('content-status').textContent = pt ? 'Pesquisando…' : 'Searching…';
    try {
      const params = new URLSearchParams({ q: query });
      if (cursor) params.set('cursor', cursor);
      const result = await api<Search>('/staff/content/search?' + params);
      if (ownSession !== session || requestId !== searchRequest) return;
      const items = result.hits.map(hit => {
        const li = document.createElement('li');
        const button = document.createElement('button'); button.type = 'button'; button.className = 'button subtle';
        const identity = hit.kind === 'item' ? 'Item ' + hit.key : (pt ? 'Modelo ' : 'Template ') + hit.key;
        button.textContent = hit.key === hit.name ? identity : identity + ' · ' + hit.name;
        button.addEventListener('click', () => void open(hit.kind, hit.key, hit.name));
        li.append(button); return li;
      });
      if (!items.length) { const li = document.createElement('li'); li.textContent = pt ? 'Nenhum resultado.' : 'No match.'; items.push(li); }
      if (result.nextCursor) {
        const row = document.createElement('li');
        const next = document.createElement('button');
        next.type = 'button';
        next.className = 'button subtle';
        next.textContent = pt ? 'Próxima página' : 'Next page';
        next.addEventListener('click', () => {
          if (searchBusy || session !== ownSession || input.value.trim() !== query) return;
          detailRequest++;
          detailBusy = undefined;
          commitDetail('', [], '');
          void search(query, result.nextCursor);
        });
        row.append(next);
        items.push(row);
      }
      el('content-hits').replaceChildren(...items);
      if (cursor) items[0]?.querySelector('button')?.focus();
      el('content-status').textContent = (pt ? 'Índice gerado em ' : 'Index built ') +
        new Date(result.builtAt).toLocaleString(pt ? 'pt-BR' : 'en-US') + '.';
    } catch (error) {
      if (ownSession !== session || requestId !== searchRequest) return;
      if (cursor && error && typeof error === 'object' && 'code' in error && error.code === 'invalid_cursor') {
        clearSearch();
        el('content-status').textContent = pt ? 'O índice mudou. Pesquise novamente.' : 'The index changed. Search again.';
      } else el('content-status').textContent = explain(error);
    } finally {
      if (ownSession === session && requestId === searchRequest) {
        searchBusy = undefined;
        syncBusy();
      }
    }
  }
  el('content-issues').addEventListener('click', () => {
    void openDetail('issues', async () => {
      const result = await api<Issues>('/staff/content/issues');
      return {
        title: `${result.issues.length} unresolved reference(s)`,
        lines: result.issues.map(i => `${i.severity.toUpperCase()} · ${i.subject} · ${i.detail}`),
      };
    });
  });
  return { reset() {
    session++; searchRequest++; detailRequest++; selectedDetailKey = '';
    searchBusy = undefined; detailBusy = undefined;
    el<HTMLInputElement>('content-query').value = '';
    for (const id of ['content-hits', 'content-detail']) el(id).replaceChildren();
    el('content-detail-title').textContent = ''; el('content-status').textContent = '';
    syncBusy();
  } };
}
