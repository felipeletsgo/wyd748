import type { components } from '../lib/api.generated';

export type DurationFormatKind = 'histogram-p99' | 'measured-duration';
export type SeriesOperator = 'raw' | 'max' | 'sum' | 'mean';

type MetricsAggregation = {
  rawSamples: number;
  groupSize: number;
  downsampled: boolean;
  groupSpanSeconds: number;
  lastGroupSamples: number;
  lastGroupSpanSeconds: number;
  partialLastGroup: boolean;
  seriesOperators: Record<string, SeriesOperator>;
};

type Point = components['schemas']['MetricsPoint'] & {
  samples?: number;
  spanSeconds?: number;
};

type History = Omit<components['schemas']['MetricsHistory'], 'points' | 'aggregation'> & {
  points: Point[];
  aggregation?: MetricsAggregation;
};

type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

const overflowMicros = 1000001;
const validWindows = new Set(['15m', '1h', '6h', '24h']);
const validOperators = new Set<SeriesOperator>(['raw', 'max', 'sum', 'mean']);

export function formatDurationMicros(micros: number, kind: DurationFormatKind, locale = 'en-US'): string {
  const safe = Number.isFinite(micros) ? Math.max(0, micros) : 0;
  if (kind === 'histogram-p99') {
    return safe >= overflowMicros
      ? '>1000 ms'
      : `${(safe / 1000).toLocaleString(locale, { maximumFractionDigits: 1 })} ms`;
  }
  return `${(safe / 1000).toLocaleString(locale, { maximumFractionDigits: 3 })} ms`;
}

export function formatSpanSeconds(seconds: number): string {
  const safe = Number.isFinite(seconds) ? Math.max(0, Math.round(seconds)) : 0;
  if (safe < 60) return `${safe}s`;
  const minutes = Math.floor(safe / 60);
  const rem = safe % 60;
  return rem === 0 ? `${minutes}m` : `${minutes}m ${rem}s`;
}

const formatCount = (v: number, locale = 'en-US') => (Number.isFinite(v) ? v : 0).toLocaleString(locale);
const formatMiB = (v: number, locale = 'en-US') => `${((Number.isFinite(v) ? v : 0) / 1048576).toLocaleString(locale, { maximumFractionDigits: 0 })} MiB`;

// Points sampled before a server upgrade can lack the diagnostic groups.
const closes = (p: Point) => Object.values(p.transport?.closes ?? {}).reduce((sum, v) => sum + v, 0);
const heartbeat = (p: Point) => Math.max(0, ...(p.channels ?? []).map(c => c.heartbeatAgeMicros));

export type ChartDefinition = {
  series: string;
  title: string;
  titlePt: string;
  defaultMergeOp: Exclude<SeriesOperator, 'raw'>;
  durationKind?: DurationFormatKind;
  semantic: { en: string; pt: string };
  value: (p: Point) => number;
  format: (v: number, locale?: string) => string;
};

export const charts: ChartDefinition[] = [
  {
    series: 'players',
    title: 'Online players',
    titlePt: 'Jogadores online',
    defaultMergeOp: 'max',
    semantic: { en: 'gauge', pt: 'medidor' },
    value: p => p.players,
    format: formatCount,
  },
  {
    series: 'loopLagP99Micros',
    title: 'Loop lag p99',
    titlePt: 'Atraso do loop p99',
    defaultMergeOp: 'max',
    durationKind: 'histogram-p99',
    semantic: { en: 'p99 bucket upper bound', pt: 'limite superior do bucket p99' },
    value: p => p.loopLagP99Micros,
    format: (v, locale) => formatDurationMicros(v, 'histogram-p99', locale),
  },
  {
    series: 'tickP99Micros',
    title: 'Tick duration p99',
    titlePt: 'Duração do tick p99',
    defaultMergeOp: 'max',
    durationKind: 'histogram-p99',
    semantic: { en: 'p99 bucket upper bound', pt: 'limite superior do bucket p99' },
    value: p => p.tickP99Micros,
    format: (v, locale) => formatDurationMicros(v, 'histogram-p99', locale),
  },
  {
    series: 'queueAgeP99Micros',
    title: 'Command queue age p99',
    titlePt: 'Idade da fila de comandos p99',
    defaultMergeOp: 'max',
    durationKind: 'histogram-p99',
    semantic: { en: 'p99 bucket upper bound', pt: 'limite superior do bucket p99' },
    value: p => p.queueAgeP99Micros,
    format: (v, locale) => formatDurationMicros(v, 'histogram-p99', locale),
  },
  {
    series: 'postgresQueueDepth',
    title: 'PostgreSQL queue',
    titlePt: 'Fila do PostgreSQL',
    defaultMergeOp: 'max',
    semantic: { en: 'gauge', pt: 'medidor' },
    value: p => p.postgresQueueDepth,
    format: formatCount,
  },
  {
    series: 'heapBytes',
    title: 'Heap memory',
    titlePt: 'Memória heap',
    defaultMergeOp: 'max',
    semantic: { en: 'gauge', pt: 'medidor' },
    value: p => p.heapBytes,
    format: formatMiB,
  },
  {
    series: 'transport.closes',
    title: 'Disconnects',
    titlePt: 'Desconexões',
    defaultMergeOp: 'sum',
    semantic: { en: 'interval count', pt: 'contagem do intervalo' },
    value: closes,
    format: formatCount,
  },
  {
    series: 'transport.closes.output_overflow',
    title: 'Output queue overflows',
    titlePt: 'Estouros da fila de saída',
    defaultMergeOp: 'sum',
    semantic: { en: 'interval count', pt: 'contagem do intervalo' },
    value: p => p.transport?.closes?.output_overflow ?? 0,
    format: formatCount,
  },
  {
    series: 'transport.waitP99Micros',
    title: 'Output queue wait p99',
    titlePt: 'Espera da fila de saída p99',
    defaultMergeOp: 'max',
    durationKind: 'histogram-p99',
    semantic: { en: 'p99 bucket upper bound', pt: 'limite superior do bucket p99' },
    value: p => p.transport?.waitP99Micros ?? 0,
    format: (v, locale) => formatDurationMicros(v, 'histogram-p99', locale),
  },
  {
    series: 'pool.acquireMeanMicros',
    title: 'Database pool wait (mean)',
    titlePt: 'Espera do pool do banco (média)',
    defaultMergeOp: 'mean',
    durationKind: 'measured-duration',
    semantic: {
      en: 'measured mean per acquisition (acquisition-weighted in groups)',
      pt: 'média medida por aquisição (ponderada por aquisições nos grupos)',
    },
    value: p => p.pool?.acquireMeanMicros ?? 0,
    format: (v, locale) => formatDurationMicros(v, 'measured-duration', locale),
  },
  {
    series: 'critical.pending',
    title: 'Critical writes pending',
    titlePt: 'Gravações críticas pendentes',
    defaultMergeOp: 'max',
    semantic: { en: 'gauge', pt: 'medidor' },
    value: p => p.critical?.pending ?? 0,
    format: formatCount,
  },
  {
    series: 'channels.heartbeatAgeMicros',
    title: 'Game loop heartbeat age',
    titlePt: 'Idade do heartbeat do game loop',
    defaultMergeOp: 'max',
    durationKind: 'measured-duration',
    semantic: { en: 'measured heartbeat age', pt: 'idade medida do heartbeat' },
    value: heartbeat,
    format: (v, locale) => formatDurationMicros(v, 'measured-duration', locale),
  },
];

export function resolveAggregation(value: History) {
  const intervalSeconds = Number.isFinite(value.intervalSeconds) && value.intervalSeconds > 0
    ? Math.round(value.intervalSeconds)
    : 10;
  const points = value.points ?? [];
  const last = points.length ? points[points.length - 1] : undefined;
  const explicit = value.aggregation;

  const inferredRawSamples = points.reduce((sum, p) => sum + (p.samples && p.samples > 0 ? p.samples : 1), 0);
  const inferredGroupSize = points.reduce((highest, p) => Math.max(highest, p.samples && p.samples > 0 ? p.samples : 1), 1);
  const groupSize = explicit && explicit.groupSize >= 1 ? explicit.groupSize : inferredGroupSize;
  const downsampled = explicit ? Boolean(explicit.downsampled) : groupSize > 1;
  const rawSamples = explicit && explicit.rawSamples >= 0 ? explicit.rawSamples : inferredRawSamples;
  const groupSpanSeconds = explicit && explicit.groupSpanSeconds >= 1
    ? explicit.groupSpanSeconds
    : (points[0]?.spanSeconds && points[0].spanSeconds > 0 ? points[0].spanSeconds : groupSize * intervalSeconds);
  const lastGroupSamples = explicit && explicit.lastGroupSamples >= 0
    ? explicit.lastGroupSamples
    : (last ? (last.samples && last.samples > 0 ? last.samples : 1) : 0);
  const lastGroupSpanSeconds = explicit && explicit.lastGroupSpanSeconds >= 0
    ? explicit.lastGroupSpanSeconds
    : (last ? (last.spanSeconds && last.spanSeconds > 0 ? last.spanSeconds : lastGroupSamples * intervalSeconds) : 0);
  const partialLastGroup = explicit
    ? Boolean(explicit.partialLastGroup)
    : (downsampled && lastGroupSamples > 0 && lastGroupSamples < groupSize);

  const operatorFor = (series: string, defaultMergeOp: Exclude<SeriesOperator, 'raw'>): SeriesOperator => {
    const declared = explicit?.seriesOperators?.[series];
    if (declared && validOperators.has(declared)) return declared;
    return downsampled ? defaultMergeOp : 'raw';
  };

  return {
    intervalSeconds,
    rawSamples,
    groupSize,
    downsampled,
    groupSpanSeconds,
    lastGroupSamples,
    lastGroupSpanSeconds,
    partialLastGroup,
    operatorFor,
  };
}

// Builds polyline coordinates scaled into a width x height box.
export function sparkline(values: number[], width: number, height: number) {
  if (!values.length) return '';
  const top = Math.max(...values, 1);
  const step = values.length > 1 ? width / (values.length - 1) : 0;
  return values.map((v, i) => `${(i * step).toFixed(1)},${(height - (v / top) * height).toFixed(1)}`).join(' ');
}

export function setupRuntimeCharts(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const svgNS = 'http://www.w3.org/2000/svg';
  const portuguese = [document.documentElement?.lang, globalThis.navigator?.language]
    .some(lang => lang?.toLowerCase().startsWith('pt'));
  const locale = portuguese ? 'pt-BR' : 'en-US';

  const breakerReasons: Record<string, string> = portuguese ? {
    loop_lag: 'o game loop está atrasado',
    command_queue_age: 'comandos estão esperando tempo demais na fila do jogo',
    persistence_backlog: 'a fila de gravação do PostgreSQL está acumulada',
  } : {
    loop_lag: 'the game loop is running late',
    command_queue_age: 'commands are waiting too long in the game queue',
    persistence_backlog: 'the PostgreSQL write queue is backed up',
  };

  const windowLabels: Record<string, string> = portuguese
    ? { '15m': '15 minutos', '1h': '1 hora', '6h': '6 horas', '24h': '24 horas' }
    : { '15m': '15 minutes', '1h': '1 hour', '6h': '6 hours', '24h': '24 hours' };

  const operatorLabels: Record<SeriesOperator, string> = portuguese
    ? { raw: 'Leitura bruta', max: 'Máximo por grupo', sum: 'Total por grupo', mean: 'Média por grupo' }
    : { raw: 'Raw reading', max: 'Max per group', sum: 'Total per group', mean: 'Mean per group' };

  const sampleWord = (n: number) => (portuguese ? (n === 1 ? 'amostra' : 'amostras') : (n === 1 ? 'sample' : 'samples'));
  const pointWord = (n: number) => (portuguese ? (n === 1 ? 'ponto' : 'pontos') : (n === 1 ? 'point' : 'points'));

  const copy = portuguese ? {
    notQueried: 'Não consultado.',
    loading: (win: string) => `Carregando janela de ${windowLabels[win] ?? win}…`,
    invalidWindow: 'Janela de tempo inválida.',
    noSamples: 'sem amostras ainda',
    peak: (formatted: string) => `pico ${formatted}`,
    breakerActive: (reason: string) =>
      `A proteção contra carga está ativa porque ${breakerReasons[reason] ?? 'o servidor está sob carga'}. Buscas, filtros e páginas seguintes ficam pausados; a primeira página de jogadores continua disponível.`,
    emptyHistory: (win: string, intervalSpan: string) =>
      `${windowLabels[win] ?? win}: o amostrador ainda não tem intervalo (intervalo bruto de ${intervalSpan}); tente novamente em ${intervalSpan}.`,
    cardMeta: (
      op: SeriesOperator,
      downsampled: boolean,
      groupSpan: string,
      groupSize: number,
      partialLast: boolean,
      lastSpan: string,
      lastSamples: number,
      semantic: string,
    ) => {
      const span = downsampled
        ? `${groupSpan} (${groupSize} ${sampleWord(groupSize)})`
        : `${groupSpan} / ponto`;
      const partial = partialLast
        ? ` · último grupo parcial: ${lastSpan} (${lastSamples} ${sampleWord(lastSamples)})`
        : '';
      return `${operatorLabels[op]} · ${span}${partial} · ${semantic}`;
    },
    summary: (
      win: string,
      pointsCount: number,
      rawSamples: number,
      downsampled: boolean,
      groupSpan: string,
      groupSize: number,
      partialLast: boolean,
      lastSpan: string,
      lastSamples: number,
      start: string,
      end: string,
    ) => {
      const grouping = downsampled
        ? `grupos de ${groupSpan} (${groupSize} ${sampleWord(groupSize)} de ${rawSamples} brutas)`
        : `leituras brutas de ${groupSpan}`;
      const partial = partialLast
        ? ` · último grupo parcial: ${lastSpan} (${lastSamples} ${sampleWord(lastSamples)})`
        : '';
      return `${windowLabels[win] ?? win} · ${pointsCount} ${pointWord(pointsCount)} (${grouping}${partial}) · ${start} a ${end}. Sem atualização automática.`;
    },
  } : {
    notQueried: 'Not queried.',
    loading: (win: string) => `Loading ${windowLabels[win] ?? win} window…`,
    invalidWindow: 'Invalid time window.',
    noSamples: 'no samples yet',
    peak: (formatted: string) => `peak ${formatted}`,
    breakerActive: (reason: string) =>
      `Load protection is active because ${breakerReasons[reason] ?? 'the server is under load'}. Searches, filters and later pages are paused; the first page of players stays available.`,
    emptyHistory: (win: string, intervalSpan: string) =>
      `${windowLabels[win] ?? win}: the sampler has no interval yet (${intervalSpan} raw interval); try again in ${intervalSpan}.`,
    cardMeta: (
      op: SeriesOperator,
      downsampled: boolean,
      groupSpan: string,
      groupSize: number,
      partialLast: boolean,
      lastSpan: string,
      lastSamples: number,
      semantic: string,
    ) => {
      const span = downsampled
        ? `${groupSpan} (${groupSize} ${sampleWord(groupSize)})`
        : `${groupSpan} / point`;
      const partial = partialLast
        ? ` · last group partial: ${lastSpan} (${lastSamples} ${sampleWord(lastSamples)})`
        : '';
      return `${operatorLabels[op]} · ${span}${partial} · ${semantic}`;
    },
    summary: (
      win: string,
      pointsCount: number,
      rawSamples: number,
      downsampled: boolean,
      groupSpan: string,
      groupSize: number,
      partialLast: boolean,
      lastSpan: string,
      lastSamples: number,
      start: string,
      end: string,
    ) => {
      const grouping = downsampled
        ? `${groupSpan} groups (${groupSize} ${sampleWord(groupSize)} from ${rawSamples} raw)`
        : `${groupSpan} raw readings`;
      const partial = partialLast
        ? ` · last group partial: ${lastSpan} (${lastSamples} ${sampleWord(lastSamples)})`
        : '';
      return `${windowLabels[win] ?? win} · ${pointsCount} ${pointWord(pointsCount)} (${grouping}${partial}) · ${start} to ${end}. No automatic refresh.`;
    },
  };

  let sessionGeneration = 0;
  let requestGeneration = 0;
  let active: { session: number; request: number; window: string } | undefined;
  let loadedWindow: string | undefined;

  function clearDisplay() {
    loadedWindow = undefined;
    el('runtime-grid').replaceChildren();
    const breaker = el('runtime-breaker');
    breaker.hidden = true;
    breaker.textContent = '';
  }

  function render(value: History, requestedWindow: string) {
    if (
      !value ||
      value.version !== 1 ||
      value.window !== requestedWindow ||
      !Array.isArray(value.points) ||
      value.points.length > 360 ||
      !value.breaker ||
      typeof value.breaker.open !== 'boolean'
    ) {
      throw new Error('Invalid metrics history');
    }

    const agg = resolveAggregation(value);
    const groupSpan = formatSpanSeconds(agg.groupSpanSeconds);
    const lastSpan = formatSpanSeconds(agg.lastGroupSpanSeconds);
    const breaker = el('runtime-breaker');
    breaker.hidden = !value.breaker.open;
    breaker.textContent = value.breaker.open ? copy.breakerActive(value.breaker.reason) : '';

    const cards = charts.map(chart => {
      const values = value.points.map(chart.value);
      const op = agg.operatorFor(chart.series, chart.defaultMergeOp);
      const card = document.createElement('figure');
      card.className = 'runtime-card';
      card.setAttribute('data-series', chart.series);
      card.setAttribute('data-operator', op);
      card.setAttribute('data-group-span', String(agg.groupSpanSeconds));
      card.setAttribute('data-last-group-span', String(agg.lastGroupSpanSeconds));
      card.setAttribute('data-partial-last', agg.partialLastGroup ? 'true' : 'false');

      const caption = document.createElement('figcaption');
      const title = document.createElement('span');
      title.textContent = portuguese ? chart.titlePt : chart.title;
      const latest = document.createElement('strong');
      latest.textContent = values.length ? chart.format(values[values.length - 1], locale) : '—';
      const peak = document.createElement('small');
      peak.textContent = values.length ? copy.peak(chart.format(Math.max(...values), locale)) : copy.noSamples;
      const meta = document.createElement('small');
      meta.className = 'runtime-meta';
      meta.textContent = copy.cardMeta(
        op,
        agg.downsampled,
        groupSpan,
        agg.groupSize,
        agg.partialLastGroup,
        lastSpan,
        agg.lastGroupSamples,
        portuguese ? chart.semantic.pt : chart.semantic.en,
      );
      caption.append(title, latest, peak, meta);

      const svg = document.createElementNS(svgNS, 'svg');
      svg.setAttribute('viewBox', '0 0 240 48');
      svg.setAttribute('preserveAspectRatio', 'none');
      svg.setAttribute('aria-hidden', 'true');
      const line = document.createElementNS(svgNS, 'polyline');
      line.setAttribute('points', sparkline(values, 240, 46));
      line.setAttribute('fill', 'none');
      svg.append(line);
      card.append(caption, svg);
      return card;
    });

    el('runtime-grid').replaceChildren(...cards);
    el('runtime-status').textContent = value.points.length
      ? copy.summary(
          value.window,
          value.points.length,
          agg.rawSamples,
          agg.downsampled,
          groupSpan,
          agg.groupSize,
          agg.partialLastGroup,
          lastSpan,
          agg.lastGroupSamples,
          new Date(value.points[0].at).toLocaleString(locale),
          new Date(value.points[value.points.length - 1].at).toLocaleString(locale),
        )
      : copy.emptyHistory(value.window, formatSpanSeconds(agg.intervalSeconds));
  }

  async function refresh() {
    const requestedWindow = el<HTMLSelectElement>('runtime-window').value;
    if (!validWindows.has(requestedWindow)) {
      clearDisplay();
      el('runtime-status').textContent = copy.invalidWindow;
      return;
    }
    if (active && active.session === sessionGeneration && active.window === requestedWindow) {
      return;
    }

    const ownSession = sessionGeneration;
    const ownRequest = ++requestGeneration;
    active = { session: ownSession, request: ownRequest, window: requestedWindow };

    if (loadedWindow !== requestedWindow) {
      clearDisplay();
    }
    el<HTMLButtonElement>('runtime-refresh').disabled = true;
    el('runtime-status').textContent = copy.loading(requestedWindow);

    try {
      const value = await api<History>(`/staff/metrics?${new URLSearchParams({ window: requestedWindow })}`);
      if (
        ownSession !== sessionGeneration ||
        ownRequest !== requestGeneration ||
        el<HTMLSelectElement>('runtime-window').value !== requestedWindow
      ) {
        return;
      }
      render(value, requestedWindow);
      loadedWindow = requestedWindow;
    } catch (error) {
      if (
        ownSession !== sessionGeneration ||
        ownRequest !== requestGeneration ||
        el<HTMLSelectElement>('runtime-window').value !== requestedWindow
      ) {
        return;
      }
      clearDisplay();
      el('runtime-status').textContent = explain(error);
    } finally {
      if (ownSession === sessionGeneration && ownRequest === requestGeneration) {
        active = undefined;
        el<HTMLButtonElement>('runtime-refresh').disabled = false;
      }
    }
  }

  el('runtime-refresh').addEventListener('click', () => void refresh());
  el('runtime-window').addEventListener('change', () => void refresh());
  return {
    refresh,
    reset() {
      sessionGeneration++;
      requestGeneration++;
      active = undefined;
      el<HTMLButtonElement>('runtime-refresh').disabled = false;
      clearDisplay();
      el('runtime-status').textContent = copy.notQueried;
    },
  };
}
