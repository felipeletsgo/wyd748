import type { components } from '../lib/api.generated';
import { type API, type Explain, el } from './panel';
type Search = components['schemas']['ContentSearch'];
type Item = components['schemas']['ContentItem'];
type Mob = components['schemas']['ContentMob'];
type Issues = components['schemas']['ContentIssues'];

// The server reports the effective rate the World rolls (level band, special
// slots, cap) before the killer's drop bonus; zero or always means every kill.
export const chance = (oneIn: number, always = false) => always || oneIn <= 0 ? 'toda morte' : `1 em ${oneIn.toLocaleString('pt-BR')}`;
const base = (oneIn: number, baseOneIn?: number) => baseOneIn && baseOneIn !== oneIn ? ` (base 1 em ${baseOneIn.toLocaleString('pt-BR')})` : '';
function dropChance(drop: components['schemas']['ContentMobItem'] | Item['droppedBy'][number], perKill = false) {
  if (drop.fixedPercent) return `${drop.fixedPercent}% por morte`;
  const rate = drop.oneIn ?? 0;
  const suffix = perKill && !drop.always && rate > 0 ? ' por morte' : '';
  return chance(rate, drop.always) + suffix + base(rate, drop.baseOneIn);
}
const roles: Record<string, string> = { leader: 'líder', follower: 'seguidor', both: 'líder e seguidor' };
const reservations: Record<string, string> = { item_instance: 'instância aberta por item', colosseum: 'Coliseu' };

function questRole(q: Item['quests'][number]) {
  const ids = q.alternatives?.join(' ou ');
  switch (q.role) {
    case 'exchange_input': return 'Arma +6 equipada por ' + ids;
    case 'exchange_output': return 'Receba com uma destas armas +6 equipadas: ' + ids;
    case 'recharge': {
      const counter = q.counter === 'Kefra entries' ? 'entradas em Kefra' : q.counter;
      return 'Consome 1 apenas com saldo zero para adicionar ' + q.quantity + ' ' + counter;
    }
    default: return { required: 'necessário', consumed: 'consumido', reward: 'recompensa' }[q.role];
  }
}

function bootLines(rows: Item['boot']) {
  if (!rows) return [];
  if (!rows.length) return ['Sem registros na inicializa\u00e7\u00e3o.', 'Cadastro original'];
  const source = { referenced: 'Com referência de spawn', reserved: 'Reservado', unreferenced: 'Sem referência de spawn' };
  const kind = { drop: 'Drop', sale: 'Venda', lesson: 'Treino', stock: 'Estoque', template: 'Modelo' };
  return [
    'Dados na inicialização. A disponibilidade atual pode mudar.',
    ...rows.map(r => [
      'Canal ' + r.channel, r.npc, source[r.source], ...(r.owners ?? []),
      kind[r.kind], ...(r.kind === 'template' ? [] : ['#' + r.itemId, 'posição ' + r.slot]),
    ].join(' · ')),
    'Cadastro original',
  ];
}

export function itemLines(item: Item) {
  return [
    ...bootLines(item.boot),
    ...(item.taughtBy ?? []).map(s => 'Habilidade ensinada por ' + s.npc + ' · ' + s.slot),
    ...(item.authoredBy ?? []).filter(s => !item.soldBy.some(row => row.npc === s.npc) &&
      !item.taughtBy?.some(row => row.npc === s.npc && row.slot === s.slot))
      .map(s => 'Cadastro sem venda · ' + s.npc + ' · ' + s.slot),
    ...item.soldBy.map(s => (item.boot ? 'Venda \u00b7 ' : 'Vendido por ') + `${s.npc} (posição ${s.slot})`),
    ...item.droppedBy.map(d => (item.boot ? 'Drop \u00b7 ' : 'Cai de ') + `${d.mob} · posição ${d.slot} · ${dropChance(d, true)}`),
    ...item.quests.map(q => 'Missão ' + q.name + ' (#' + q.id + ') · ' + questRole(q)),
  ];
}

export function mobLines(mob: Mob) {
  return [
    ...bootLines(mob.boot),
    `${mob.kind === 'monster' ? 'Monstro' : 'NPC'} · nível ${mob.level}${mob.gold ? ` · gold ${mob.gold}` : ''}${mob.merchant ? ' · vendedor' : ''}`,
    ...mob.spawns.map(s => `${s.reserved ? `Reservado para ${reservations[s.reserved] ?? s.reserved} (não nasce no mundo aberto): ` : 'Nasce por '}NPCGener[${s.generator}] como ${roles[s.role] ?? s.role} em ${s.x}, ${s.y} · até ${s.maxMobs}${s.enabled ? '' : ' · desligado'}`),
    ...mob.drops.map(d => (mob.boot ? 'Drop \u00b7 ' : 'Dropa ') + `${d.name || d.itemId} (${d.itemId}) · posição ${d.slot} · ${dropChance(d)}`),
    ...(mob.lessons ?? []).map(d => 'Ensina habilidade ' + d.name + ' (' + d.itemId + ') · ' + d.slot),
    ...(mob.stock ?? []).filter(d => !mob.sells.length && !mob.lessons?.some(l => l.slot === d.slot))
      .map(d => 'Cadastro sem venda · ' + d.name + ' (' + d.itemId + ') · ' + d.slot),
    ...mob.sells.map(d => (mob.boot ? 'Venda \u00b7 ' : 'Vende ') + `${d.name || d.itemId} (${d.itemId}) · posição ${d.slot}`),
  ];
}

export function setupContentIndex(api: API, explain: Explain) {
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
    commitDetail('', [], 'Carregando…');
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
        const lines = itemLines(item);
        return { title: name, lines: lines.length ? lines : ['Nos dados carregados, ninguém vende, dropa ou usa este item em missão.'] };
      }
      const mob = await api<Mob>(`/staff/content/mobs/${encodeURIComponent(key)}`);
      return { title: name, lines: mobLines(mob) };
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
    el('content-status').textContent = 'Pesquisando…';
    try {
      const params = new URLSearchParams({ q: query });
      if (cursor) params.set('cursor', cursor);
      const result = await api<Search>('/staff/content/search?' + params);
      if (ownSession !== session || requestId !== searchRequest) return;
      const items = result.hits.map(hit => {
        const li = document.createElement('li');
        const button = document.createElement('button'); button.type = 'button'; button.className = 'button subtle';
        const identity = hit.kind === 'item' ? 'Item ' + hit.key : 'Modelo ' + hit.key;
        button.textContent = hit.key === hit.name ? identity : identity + ' · ' + hit.name;
        button.addEventListener('click', () => void open(hit.kind, hit.key, hit.name));
        li.append(button); return li;
      });
      if (!items.length) { const li = document.createElement('li'); li.textContent = 'Nenhum resultado.'; items.push(li); }
      if (result.nextCursor) {
        const row = document.createElement('li');
        const next = document.createElement('button');
        next.type = 'button';
        next.className = 'button subtle';
        next.textContent = 'Próxima página';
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
      el('content-status').textContent = 'Índice gerado em ' +
        new Date(result.builtAt).toLocaleString('pt-BR') + '.';
    } catch (error) {
      if (ownSession !== session || requestId !== searchRequest) return;
      if (cursor && error && typeof error === 'object' && 'code' in error && error.code === 'invalid_cursor') {
        clearSearch();
        el('content-status').textContent = 'O índice mudou. Pesquise novamente.';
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
        title: `${result.issues.length} referência(s) sem solução`,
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
