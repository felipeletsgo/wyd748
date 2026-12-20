import type { components } from '../lib/api.generated';

type Zone = components['schemas']['ZoneInfo'];
type Snapshot = components['schemas']['MapSnapshot'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

export type LiveMobCategory = 'boss' | 'monster' | 'npc';
export type LiveCategoryTotals = {
  players: number;
  monsters: number;
  bosses: number;
  npcs: number;
  rows: number;
};

type Selection = { x: number; y: number; radius: number };
type StatusState = 'idle' | 'loading' | 'pending' | 'ready' | 'loaded' | 'empty' | 'unavailable';

// Map cells to canvas pixels: the terrain image has one pixel per 4x4 cells.
export const toPixel = (cell: number) => Math.floor(cell / 4);

// Floor continuous bitmap coordinates into the containing 4x4 cell block and clamp to 0..4095.
export const toCell = (pixel: number, scale: number) => {
  if (!Number.isFinite(pixel) || !Number.isFinite(scale) || scale <= 0) return 0;
  return Math.max(0, Math.min(4095, Math.floor(pixel * scale * 4)));
};

type BoxStyle = Partial<Pick<
  CSSStyleDeclaration,
  'borderLeftWidth' | 'borderRightWidth' | 'borderTopWidth' | 'borderBottomWidth' |
  'paddingLeft' | 'paddingRight' | 'paddingTop' | 'paddingBottom'
>>;

function parsePx(raw?: string): number {
  const value = raw ? Number.parseFloat(raw) : Number.NaN;
  return Number.isFinite(value) ? value : 0;
}

// Single content-box coordinate transform for both axes, scaling pre-zoom borders and padding by effective CSS zoom.
export function canvasEventToCell(
  canvas: HTMLCanvasElement,
  clientX: number,
  clientY: number,
  style?: BoxStyle,
): { x: number; y: number } {
  const box = canvas.getBoundingClientRect();
  const computed = style ?? (typeof globalThis.getComputedStyle === 'function' ? globalThis.getComputedStyle(canvas) : undefined);
  const rawZoom = canvas.currentCSSZoom;
  const cssZoom = Number.isFinite(rawZoom) && rawZoom > 0 ? rawZoom : 1;
  const borderLeft = computed ? parsePx(computed.borderLeftWidth) : (canvas.clientLeft ?? 0);
  const borderRight = computed ? parsePx(computed.borderRightWidth) : (canvas.clientLeft ?? 0);
  const borderTop = computed ? parsePx(computed.borderTopWidth) : (canvas.clientTop ?? 0);
  const borderBottom = computed ? parsePx(computed.borderBottomWidth) : (canvas.clientTop ?? 0);
  const padLeft = computed ? parsePx(computed.paddingLeft) : 0;
  const padRight = computed ? parsePx(computed.paddingRight) : 0;
  const padTop = computed ? parsePx(computed.paddingTop) : 0;
  const padBottom = computed ? parsePx(computed.paddingBottom) : 0;

  const insetLeft = (borderLeft + padLeft) * cssZoom;
  const insetRight = (borderRight + padRight) * cssZoom;
  const insetTop = (borderTop + padTop) * cssZoom;
  const insetBottom = (borderBottom + padBottom) * cssZoom;

  const contentLeft = box.left + insetLeft;
  const contentTop = box.top + insetTop;
  const contentWidth = box.width - insetLeft - insetRight;
  const contentHeight = box.height - insetTop - insetBottom;

  const scaleX = contentWidth > 0 ? canvas.width / contentWidth : 0;
  const scaleY = contentHeight > 0 ? canvas.height / contentHeight : 0;
  return {
    x: toCell(clientX - contentLeft, scaleX),
    y: toCell(clientY - contentTop, scaleY),
  };
}

// Single category rule shared by live rows and totals: bosses count with monsters; NPCs are separate.
export function classifyLiveMob(mob: Pick<Snapshot['mobs'][number], 'boss' | 'npc'>): LiveMobCategory {
  if (mob.boss) return 'boss';
  if (mob.npc) return 'npc';
  return 'monster';
}

export function zoneRows(zone: Zone): [string, string][] {
  const rows: [string, string][] = [
    ['Cell', `${zone.x}, ${zone.y}`],
    ['Terrain', zone.terrainLoaded ? `height ${zone.height} · attribute 0x${zone.attribute.toString(16).padStart(2, '0')}` : 'not loaded'],
    ['Movement', zone.blocked ? 'Blocked' : zone.walkable ? 'Walkable' : 'Not walkable'],
  ];
  const flags = [zone.teleportActivation && 'client teleport attribute', zone.newbieZone && 'newbie field'].filter(Boolean);
  if (flags.length) rows.push(['Flags', flags.join(' · ')]);
  if (zone.teleports.length) rows.push(['Portal', zone.teleports.map(t => `${t.name || 'unnamed'} → ${t.destX}, ${t.destY}${t.price ? ` (${t.price} gold)` : ''}`).join(' · ')]);
  if (zone.questZones.length) rows.push(['Quest zones', zone.questZones.join(', ')]);
  if (zone.clearAreas.length) rows.push(['Clear areas', zone.clearAreas.join(', ')]);
  if (zone.instances.length) rows.push(['Instance areas', zone.instances.map(i => i.name || i.id).join(', ')]);
  return rows;
}

function sameSelection(a: Selection, b: Selection): boolean {
  return a.x === b.x && a.y === b.y && a.radius === b.radius;
}

function parseRadius(raw: string): number {
  const value = Number(raw);
  return Number.isInteger(value) && value >= 1 && value <= 128 ? value : 64;
}

function isZoneEmpty(zone: Zone): boolean {
  return (
    !zone.terrainLoaded &&
    zone.teleports.length === 0 &&
    zone.questZones.length === 0 &&
    zone.clearAreas.length === 0 &&
    zone.instances.length === 0
  );
}

export function setupWorldMap(api: API, explain: (error: unknown) => string, onPlayer?: (uid: string) => void) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const canvas = el<HTMLCanvasElement>('world-canvas');
  const portuguese = [document.documentElement?.lang, globalThis.navigator?.language]
    .some(lang => lang?.toLowerCase().startsWith('pt'));
  const locale = portuguese ? 'pt-BR' : 'en-US';

  const plural = (n: number, singular: string, pluralWord: string) => `${n} ${n === 1 ? singular : pluralWord}`;

  const copy = portuguese ? {
    noSelection: 'Nenhuma célula selecionada.',
    invalidCell: 'Informe uma célula de 0 a 4095.',
    inspecting: (s: Selection) => `Inspecionando (${s.x}, ${s.y}) ±${s.radius}…`,
    pendingSelection: (current: Selection, next: Selection) =>
      `Inspecionando (${current.x}, ${current.y}) ±${current.radius} · última seleção pendente: (${next.x}, ${next.y}) ±${next.radius}.`,
    selected: (s: Selection) => `Seleção (${s.x}, ${s.y}) · raio ${s.radius}.`,
    terrainNotLoaded: 'Terreno: não carregado.',
    terrainLoading: 'Terreno: carregando…',
    terrainLoaded: 'Terreno: carregado.',
    terrainUnavailable: 'Terreno: indisponível. Verifique permissões ou a conexão do painel.',
    zoneNotQueried: 'Zona: não consultada.',
    zoneLoading: (s: Selection) => `Zona (${s.x}, ${s.y}): carregando…`,
    zoneQueued: (s: Selection) => `Zona (${s.x}, ${s.y}): aguardando seleção pendente…`,
    zoneLoaded: (s: Selection) => `Zona (${s.x}, ${s.y}): carregada.`,
    zoneEmpty: (s: Selection) => `Zona (${s.x}, ${s.y}): vazia (sem terreno ou regras estáticas carregadas).`,
    zoneUnavailable: (s: Selection, reason: string) => `Zona (${s.x}, ${s.y}): indisponível — ${reason}`,
    liveNotQueried: 'Ao vivo: não consultado.',
    liveLoading: (s: Selection) => `Ao vivo (${s.x}, ${s.y}) ±${s.radius}: carregando…`,
    liveQueued: (s: Selection) => `Ao vivo (${s.x}, ${s.y}) ±${s.radius}: aguardando seleção pendente…`,
    liveEmpty: (s: Selection, time: string) =>
      `Ao vivo (${s.x}, ${s.y}) ±${s.radius}: vazio (0 jogadores, 0 monstros, 0 NPCs) · ${time}`,
    liveLoaded: (s: Selection, totals: LiveCategoryTotals, truncated: boolean, time: string) => {
      const bossNote = totals.bosses > 0 ? ` (incl. ${plural(totals.bosses, 'boss', 'bosses')})` : '';
      const counts = `${plural(totals.players, 'jogador', 'jogadores')}, ${plural(totals.monsters, 'monstro', 'monstros')}${bossNote}, ${plural(totals.npcs, 'NPC', 'NPCs')}`;
      return truncated
        ? `Ao vivo (${s.x}, ${s.y}) ±${s.radius}: carregado (contagens parciais, lista limitada) — ${counts} exibidos · ${time}`
        : `Ao vivo (${s.x}, ${s.y}) ±${s.radius}: carregado — ${counts} · ${time}`;
    },
    liveUnavailable: (s: Selection, reason: string) => `Ao vivo (${s.x}, ${s.y}) ±${s.radius}: indisponível — ${reason}`,
    nothingOnline: 'Nada online nesta área.',
    playerRow: (p: Snapshot['players'][number]) => `Jogador ${p.name} · ${p.account} · nível ${p.level} · ${p.x}, ${p.y}`,
    mobRow: (kind: LiveMobCategory, m: Snapshot['mobs'][number]) =>
      `${kind === 'boss' ? 'Boss' : kind === 'npc' ? 'NPC' : 'Monstro'} ${m.name} #${m.id} · ${m.hp}/${m.maxHp} HP · ${m.x}, ${m.y}`,
  } : {
    noSelection: 'No cell selected.',
    invalidCell: 'Enter a cell from 0 to 4095.',
    inspecting: (s: Selection) => `Inspecting (${s.x}, ${s.y}) ±${s.radius}…`,
    pendingSelection: (current: Selection, next: Selection) =>
      `Inspecting (${current.x}, ${current.y}) ±${current.radius} · pending latest selection: (${next.x}, ${next.y}) ±${next.radius}.`,
    selected: (s: Selection) => `Selection (${s.x}, ${s.y}) · radius ${s.radius}.`,
    terrainNotLoaded: 'Terrain: not loaded.',
    terrainLoading: 'Terrain: loading…',
    terrainLoaded: 'Terrain: loaded.',
    terrainUnavailable: 'Terrain: unavailable. Check permissions or the panel connection.',
    zoneNotQueried: 'Zone: not queried.',
    zoneLoading: (s: Selection) => `Zone (${s.x}, ${s.y}): loading…`,
    zoneQueued: (s: Selection) => `Zone (${s.x}, ${s.y}): waiting for pending selection…`,
    zoneLoaded: (s: Selection) => `Zone (${s.x}, ${s.y}): loaded.`,
    zoneEmpty: (s: Selection) => `Zone (${s.x}, ${s.y}): empty (no terrain or static rules loaded).`,
    zoneUnavailable: (s: Selection, reason: string) => `Zone (${s.x}, ${s.y}): unavailable — ${reason}`,
    liveNotQueried: 'Live: not queried.',
    liveLoading: (s: Selection) => `Live (${s.x}, ${s.y}) ±${s.radius}: loading…`,
    liveQueued: (s: Selection) => `Live (${s.x}, ${s.y}) ±${s.radius}: waiting for pending selection…`,
    liveEmpty: (s: Selection, time: string) =>
      `Live (${s.x}, ${s.y}) ±${s.radius}: empty (0 players, 0 monsters, 0 NPCs) · ${time}`,
    liveLoaded: (s: Selection, totals: LiveCategoryTotals, truncated: boolean, time: string) => {
      const bossNote = totals.bosses > 0 ? ` (incl. ${plural(totals.bosses, 'boss', 'bosses')})` : '';
      const counts = `${plural(totals.players, 'player', 'players')}, ${plural(totals.monsters, 'monster', 'monsters')}${bossNote}, ${plural(totals.npcs, 'NPC', 'NPCs')}`;
      return truncated
        ? `Live (${s.x}, ${s.y}) ±${s.radius}: loaded (partial counts, list capped) — ${counts} shown · ${time}`
        : `Live (${s.x}, ${s.y}) ±${s.radius}: loaded — ${counts} · ${time}`;
    },
    liveUnavailable: (s: Selection, reason: string) => `Live (${s.x}, ${s.y}) ±${s.radius}: unavailable — ${reason}`,
    nothingOnline: 'Nothing online in this area.',
    playerRow: (p: Snapshot['players'][number]) => `Player ${p.name} · ${p.account} · level ${p.level} · ${p.x}, ${p.y}`,
    mobRow: (kind: LiveMobCategory, m: Snapshot['mobs'][number]) =>
      `${kind === 'boss' ? 'Boss' : kind === 'npc' ? 'NPC' : 'Monster'} ${m.name} #${m.id} · ${m.hp}/${m.maxHp} HP · ${m.x}, ${m.y}`,
  };

  let terrain: HTMLImageElement | undefined;
  let snapshot: Snapshot | undefined;
  let source: Snapshot | undefined;
  const groupField = el('world-group-field');
  const groupSelect = el<HTMLSelectElement>('world-group');
  const groupLabel = el('world-group-label');
  if (groupLabel) groupLabel.textContent = portuguese ? 'Espaço nesta consulta' : 'Space in this snapshot';

  function spaceName(group: number) {
    if (group === undefined) return portuguese ? 'Espaço desconhecido' : 'Unknown space';
    if (group === 0) return portuguese ? 'Público' : 'Public';
    return (portuguese ? 'Privado ' : 'Private ') + group;
  }

  function resetGroups() {
    snapshot = source = undefined;
    if (groupField) groupField.hidden = true;
    if (groupSelect) {
      groupSelect.disabled = true;
      groupSelect.replaceChildren();
      groupSelect.value = '';
    }
  }

  function selectGroup(s: Snapshot, group: number) {
    snapshot = { ...s, players: s.players.filter(p => p.group === group), mobs: s.mobs.filter(m => m.group === group) };
    const totals = renderLive(snapshot);
    const time = new Date(s.asOf).toLocaleTimeString(locale);
    if (totals.rows === 0 && !s.truncated) {
      setStatus('world-live-status', 'empty', copy.liveEmpty(s, time), { 'data-capped': 'false' });
    } else {
      setStatus('world-live-status', 'loaded', copy.liveLoaded(s, totals, Boolean(s.truncated), time), {
        'data-capped': s.truncated ? 'true' : 'false',
      });
    }
  }

  function installGroups(s: Snapshot) {
    const groups = [...new Set([...s.players, ...s.mobs].map(row => row.group))].sort((a, b) => a - b);
    source = s;
    if (groupSelect && groupField && groups.length > 1) {
      groupSelect.replaceChildren(...groups.map(group => {
        const option = document.createElement('option');
        option.value = String(group);
        option.textContent = spaceName(group);
        return option;
      }));
      groupSelect.value = String(groups[0]);
      groupSelect.disabled = false;
      groupField.hidden = false;
    }
    selectGroup(s, groups[0]);
  }

  groupSelect?.addEventListener('change', () => {
    if (!source || groupSelect.disabled) return;
    const group = Number(groupSelect.value);
    if (!source.players.some(p => p.group === group) && !source.mobs.some(m => m.group === group)) return;
    selectGroup(source, group);
    draw();
  });
  let sessionGeneration = 0;
  let selectionSeq = 0;
  let terrainRequest = 0;
  let active: { session: number; seq: number; selection: Selection } | undefined;
  let pending: { session: number; seq: number; selection: Selection } | undefined;

  function setStatus(id: string, state: StatusState, message: string, extra?: Record<string, string>) {
    const node = document.getElementById(id);
    if (!node) return;
    node.textContent = message;
    node.setAttribute('data-state', state);
    if (extra) {
      for (const [key, value] of Object.entries(extra)) node.setAttribute(key, value);
    }
  }

  function syncFields(selection: Selection) {
    el<HTMLInputElement>('world-x').value = String(selection.x);
    el<HTMLInputElement>('world-y').value = String(selection.y);
    el<HTMLSelectElement>('world-radius').value = String(selection.radius);
  }

  function clearInspectionDisplay() {
    resetGroups();
    el('world-zone').replaceChildren();
    el('world-live').replaceChildren();
    draw();
  }

  function draw() {
    const context = canvas.getContext('2d');
    if (!context) return;
    context.clearRect(0, 0, canvas.width, canvas.height);
    if (terrain) context.drawImage(terrain, 0, 0);
    if (!snapshot) return;
    const r = snapshot.radius;
    context.strokeStyle = '#ffffff';
    context.lineWidth = 1;
    context.strokeRect(toPixel(snapshot.x - r), toPixel(snapshot.y - r), Math.max(2, toPixel(2 * r)), Math.max(2, toPixel(2 * r)));
    const dot = (x: number, y: number, color: string) => {
      context.fillStyle = color;
      context.fillRect(toPixel(x) - 1, toPixel(y) - 1, 3, 3);
    };
    for (const mob of snapshot.mobs) {
      const kind = classifyLiveMob(mob);
      dot(mob.x, mob.y, kind === 'boss' ? '#ff9a1f' : kind === 'npc' ? '#c9c9c9' : '#e0483a');
    }
    for (const player of snapshot.players) dot(player.x, player.y, '#3aa0ff');
  }

  function renderZone(zone: Zone) {
    const rows = zoneRows(zone).map(([label, value]) => {
      const div = document.createElement('div');
      const dt = document.createElement('dt');
      dt.textContent = label;
      const dd = document.createElement('dd');
      dd.textContent = value;
      div.append(dt, dd);
      return div;
    });
    el('world-zone').replaceChildren(...rows);
  }

  // Single pass over the bounded response builds rows and category totals together.
  function renderLive(value: Snapshot): LiveCategoryTotals {
    const items: HTMLElement[] = [];
    const totals: LiveCategoryTotals = { players: 0, monsters: 0, bosses: 0, npcs: 0, rows: 0 };

    for (const player of value.players) {
      totals.players++;
      totals.rows++;
      const li = document.createElement('li');
      li.setAttribute('data-category', 'player');
      const link = document.createElement('button');
      link.type = 'button';
      link.className = 'button subtle';
      link.textContent = copy.playerRow(player) + ' · ' + spaceName(player.group);
      link.addEventListener('click', () => onPlayer?.(player.uid));
      li.append(link);
      items.push(li);
    }

    for (const mob of value.mobs) {
      const kind = classifyLiveMob(mob);
      totals.rows++;
      if (kind === 'boss') {
        totals.monsters++;
        totals.bosses++;
      } else if (kind === 'npc') {
        totals.npcs++;
      } else {
        totals.monsters++;
      }
      const li = document.createElement('li');
      li.setAttribute('data-category', kind);
      li.textContent = copy.mobRow(kind, mob) + ' · ' + spaceName(mob.group);
      items.push(li);
    }

    if (!items.length) {
      const li = document.createElement('li');
      li.textContent = copy.nothingOnline;
      items.push(li);
    }
    el('world-live').replaceChildren(...items);
    return totals;
  }

  async function runInspection(job: { session: number; seq: number; selection: Selection }) {
    active = job;
    const { x, y, radius } = job.selection;
    clearInspectionDisplay();
    setStatus('world-status', 'loading', copy.inspecting(job.selection));
    setStatus('world-zone-status', 'loading', copy.zoneLoading(job.selection));
    setStatus('world-live-status', 'loading', copy.liveLoading(job.selection), { 'data-capped': 'false' });

    const cell = new URLSearchParams({ x: String(x), y: String(y) });
    const area = new URLSearchParams({ x: String(x), y: String(y), radius: String(radius) });
    const [zone, live] = await Promise.allSettled([
      api<Zone>(`/staff/world/zone?${cell}`),
      api<Snapshot>(`/staff/world/map?${area}`),
    ]);

    if (job.session !== sessionGeneration) return;
    active = undefined;

    if (pending && pending.session === sessionGeneration) {
      const next = pending;
      pending = undefined;
      syncFields(next.selection);
      void runInspection(next);
      return;
    }

    if (job.seq !== selectionSeq) return;
    syncFields(job.selection);

    if (zone.status === 'fulfilled') {
      const z = zone.value;
      if (!z || z.version !== 1 || z.x !== x || z.y !== y) {
        el('world-zone').replaceChildren();
        setStatus('world-zone-status', 'unavailable', copy.zoneUnavailable(job.selection, explain(new Error('Invalid zone snapshot'))));
      } else {
        renderZone(z);
        if (isZoneEmpty(z)) {
          setStatus('world-zone-status', 'empty', copy.zoneEmpty(job.selection));
        } else {
          setStatus('world-zone-status', 'loaded', copy.zoneLoaded(job.selection));
        }
      }
    } else {
      el('world-zone').replaceChildren();
      setStatus('world-zone-status', 'unavailable', copy.zoneUnavailable(job.selection, explain(zone.reason)));
    }

    if (live.status === 'fulfilled') {
      const s = live.value;
      if (!s || s.version !== 1 || s.x !== x || s.y !== y || s.radius !== radius || !Array.isArray(s.players) || !Array.isArray(s.mobs)) {
        resetGroups();
        el('world-live').replaceChildren();
        setStatus('world-live-status', 'unavailable', copy.liveUnavailable(job.selection, explain(new Error('Invalid map snapshot'))), { 'data-capped': 'false' });
      } else {
        installGroups(s);
      }
    } else {
      resetGroups();
      el('world-live').replaceChildren();
      setStatus('world-live-status', 'unavailable', copy.liveUnavailable(job.selection, explain(live.reason)), { 'data-capped': 'false' });
    }

    setStatus('world-status', 'ready', copy.selected(job.selection));
    draw();
  }

  function requestInspect(x: number, y: number, radiusValue?: number) {
    const selection: Selection = {
      x,
      y,
      radius: radiusValue ?? parseRadius(el<HTMLSelectElement>('world-radius').value),
    };
    syncFields(selection);

    if (active && active.session === sessionGeneration) {
      if (!pending && sameSelection(active.selection, selection)) return;
      if (pending && sameSelection(pending.selection, selection)) return;
      pending = { session: sessionGeneration, seq: ++selectionSeq, selection };
      clearInspectionDisplay();
      setStatus('world-status', 'pending', copy.pendingSelection(active.selection, selection));
      setStatus('world-zone-status', 'loading', copy.zoneQueued(selection));
      setStatus('world-live-status', 'loading', copy.liveQueued(selection), { 'data-capped': 'false' });
      return;
    }

    void runInspection({ session: sessionGeneration, seq: ++selectionSeq, selection });
  }

  setStatus('world-status', 'idle', copy.noSelection);
  setStatus('world-terrain-status', 'empty', copy.terrainNotLoaded);
  setStatus('world-zone-status', 'idle', copy.zoneNotQueried);
  setStatus('world-live-status', 'idle', copy.liveNotQueried, { 'data-capped': 'false' });

  el('world-load').addEventListener('click', () => {
    const ownSession = sessionGeneration;
    const ownTerrain = ++terrainRequest;
    setStatus('world-terrain-status', 'loading', copy.terrainLoading);
    const image = new Image();
    image.onload = () => {
      if (ownSession !== sessionGeneration || ownTerrain !== terrainRequest) return;
      terrain = image;
      setStatus('world-terrain-status', 'loaded', copy.terrainLoaded);
      draw();
    };
    image.onerror = () => {
      if (ownSession !== sessionGeneration || ownTerrain !== terrainRequest) return;
      setStatus('world-terrain-status', 'unavailable', copy.terrainUnavailable);
    };
    image.src = '/api/v1/staff/world/terrain';
  });

  canvas.addEventListener('click', event => {
    const { x, y } = canvasEventToCell(canvas, event.clientX, event.clientY);
    requestInspect(x, y);
  });

  el<HTMLFormElement>('world-form').addEventListener('submit', event => {
    event.preventDefault();
    const rawX = el<HTMLInputElement>('world-x').value.trim();
    const rawY = el<HTMLInputElement>('world-y').value.trim();
    const x = /^\d+$/.test(rawX) ? Number(rawX) : Number.NaN;
    const y = /^\d+$/.test(rawY) ? Number(rawY) : Number.NaN;
    if (!Number.isInteger(x) || !Number.isInteger(y) || x < 0 || y < 0 || x > 4095 || y > 4095) {
      setStatus('world-status', 'unavailable', copy.invalidCell);
      return;
    }
    requestInspect(x, y);
  });

  return {
    focus(x: number, y: number) {
      const clampedX = Math.max(0, Math.min(4095, Math.floor(x)));
      const clampedY = Math.max(0, Math.min(4095, Math.floor(y)));
      document.getElementById('world')?.scrollIntoView({ block: 'start' });
      requestInspect(clampedX, clampedY);
    },
    reset() {
      sessionGeneration++;
      selectionSeq++;
      terrainRequest++;
      terrain = undefined;
      resetGroups();
      active = undefined;
      pending = undefined;
      draw();
      el('world-zone').replaceChildren();
      el('world-live').replaceChildren();
      setStatus('world-status', 'idle', copy.noSelection);
      setStatus('world-terrain-status', 'empty', copy.terrainNotLoaded);
      setStatus('world-zone-status', 'idle', copy.zoneNotQueried);
      setStatus('world-live-status', 'idle', copy.liveNotQueried, { 'data-capped': 'false' });
    },
  };
}
