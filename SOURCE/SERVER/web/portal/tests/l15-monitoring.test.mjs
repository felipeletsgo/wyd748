import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import test from 'node:test';
import ts from 'typescript';

function transpile(relPath) {
  return ts.transpileModule(readFileSync(new URL(relPath, import.meta.url), 'utf8'), {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  }).outputText;
}

const sources = {
  runtimeCharts: transpile('../src/scripts/runtime-charts.ts'),
  worldMap: transpile('../src/scripts/world-map.ts'),
};

const flush = async () => {
  await new Promise(resolve => setImmediate(resolve));
  await new Promise(resolve => setImmediate(resolve));
};

function deferred() {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
}

function createDom(lang = 'en') {
  const nodes = new Map();
  const drawCalls = [];
  let canvasRect = { left: 0, top: 0, width: 1026, height: 1026 };
  let canvasStyle = {
    borderLeftWidth: '1px',
    borderRightWidth: '1px',
    borderTopWidth: '1px',
    borderBottomWidth: '1px',
    paddingLeft: '0px',
    paddingRight: '0px',
    paddingTop: '0px',
    paddingBottom: '0px',
  };

  function makeElement(tag = 'div') {
    const attrs = {};
    const el = {
      tagName: tag.toUpperCase(),
      children: [],
      value: '',
      textContent: '',
      className: '',
      disabled: false,
      hidden: false,
      width: 1024,
      height: 1024,
      clientLeft: 1,
      clientTop: 1,
      attrs,
      listeners: {},
      append(...items) { this.children.push(...items); },
      replaceChildren(...items) { this.children = [...items]; },
      setAttribute(name, value) { this.attrs[name] = String(value); this[name] = String(value); },
      getAttribute(name) { return this.attrs[name] ?? null; },
      addEventListener(type, fn) {
        if (!this.listeners[type]) this.listeners[type] = [];
        this.listeners[type].push(fn);
      },
      dispatch(type, event = { preventDefault() {} }) {
        for (const fn of this.listeners[type] ?? []) fn(event);
      },
      getBoundingClientRect: () => ({ ...canvasRect }),
      getContext: () => ({
        strokeStyle: '',
        fillStyle: '',
        lineWidth: 1,
        clearRect: (...args) => drawCalls.push({ op: 'clearRect', args }),
        drawImage: (...args) => drawCalls.push({ op: 'drawImage', args }),
        strokeRect: (...args) => drawCalls.push({ op: 'strokeRect', args }),
        fillRect(x, y, w, h) { drawCalls.push({ op: 'fillRect', args: [x, y, w, h], color: this.fillStyle }); },
      }),
      scrollIntoView() {},
    };
    return el;
  }

  const node = id => {
    if (!nodes.has(id)) nodes.set(id, makeElement());
    return nodes.get(id);
  };

  const document = {
    documentElement: { lang },
    getElementById: node,
    createElement: makeElement,
    createElementNS: (_ns, tag) => makeElement(tag),
  };

  return {
    document,
    node,
    drawCalls,
    setCanvasGeometry(rect, style) {
      canvasRect = { ...rect };
      if (style) canvasStyle = { ...canvasStyle, ...style };
    },
    getComputedStyle: () => ({ ...canvasStyle }),
  };
}

function loadModule(code, dom) {
  const images = [];
  class MockImage {
    constructor() {
      this.src = '';
      this.onload = null;
      this.onerror = null;
      images.push(this);
    }
  }
  const context = {
    exports: {},
    document: dom.document,
    navigator: { language: dom.document.documentElement.lang },
    window: { getComputedStyle: dom.getComputedStyle },
    getComputedStyle: dom.getComputedStyle,
    URLSearchParams,
    Image: MockImage,
  };
  vm.runInNewContext(code, context);
  return { exports: context.exports, images };
}

function makePoint(overrides = {}) {
  return {
    at: '2026-12-16T12:00:00Z',
    samples: 1,
    spanSeconds: 10,
    players: 12,
    mobs: 400,
    queueDepth: 2,
    loopLagP99Micros: 5000,
    tickP99Micros: 1000,
    queueAgeP99Micros: 1000,
    commandsPerSecond: 15,
    budgetExceeded: 0,
    panics: 0,
    postgresQueueDepth: 1,
    postgresFailures: 0,
    postgresTxMicros: 2000,
    heapBytes: 64 * 1048576,
    goroutines: 40,
    gcCycles: 1,
    transport: {
      closes: { peer_closed: 2, output_overflow: 1 },
      refused: 0,
      outputPacketsPerSecond: 100,
      outputBytesPerSecond: 8000,
      queueP99Percent: 25,
      queueMaxPercent: 25,
      waitP99Micros: 5000,
    },
    pool: {
      acquired: 1,
      idle: 3,
      total: 4,
      max: 10,
      acquireMeanMicros: 1500,
      emptyAcquires: 0,
      emptyWaitMicros: 0,
      canceled: 0,
    },
    critical: {
      pending: 0,
      queued: 0,
      running: 0,
      quarantined: 0,
      deferred: 0,
      oldestMicros: 0,
      durationP99Micros: 1000,
      outcomes: {},
      admissionRejected: {},
    },
    channels: [{
      channel: 1,
      players: 12,
      queueDepth: 2,
      deferred: 0,
      loopLagP99Micros: 5000,
      tickP99Micros: 1000,
      commandP99Micros: 1000,
      queueAgeP99Micros: 1000,
      heartbeatAgeMicros: 2000,
    }],
    ...overrides,
  };
}

function makeHistory(win, points, overrides = {}) {
  return {
    version: 1,
    asOf: '2026-12-16T12:10:00Z',
    window: win,
    intervalSeconds: 10,
    points,
    breaker: { open: false, reason: '' },
    ...overrides,
  };
}

function makeZone(x, y, overrides = {}) {
  return {
    version: 1,
    x,
    y,
    terrainLoaded: true,
    height: 12,
    attribute: 0x00,
    walkable: true,
    blocked: false,
    teleportActivation: false,
    newbieZone: false,
    teleports: [],
    questZones: [],
    clearAreas: [],
    instances: [],
    ...overrides,
  };
}

function makeMapSnapshot(x, y, radius, overrides = {}) {
  return {
    version: 1,
    asOf: '2026-12-16T12:10:00Z',
    x,
    y,
    radius,
    players: [],
    mobs: [],
    truncated: false,
    ...overrides,
  };
}

test('L15 monitoring WEB-07 generation-bound range switches, both arrival orders, failures and session reset', async () => {
  const windows = ['15m', '1h', '6h', '24h'];
  const playersByWindow = { '15m': 15, '1h': 60, '6h': 360, '24h': 1440 };

  for (const reverseOrder of [false, true]) {
    const dom = createDom('en');
    dom.node('runtime-window').value = '1h';
    const requests = [];
    const mod = loadModule(sources.runtimeCharts, dom);
    const panel = mod.exports.setupRuntimeCharts(async path => {
      const d = deferred();
      requests.push({ path, d });
      return d.promise;
    }, err => (err instanceof Error ? err.message : 'Request failed'));

    for (const from of windows) {
      for (const to of windows) {
        if (from === to) continue;
        requests.length = 0;
        dom.node('runtime-window').value = from;
        dom.node('runtime-window').dispatch('change');
        assert.equal(requests.length, 1);
        assert.equal(requests[0].path, `/staff/metrics?window=${from}`);

        // Switch immediately to target range while previous request is in flight.
        dom.node('runtime-window').value = to;
        dom.node('runtime-window').dispatch('change');
        assert.equal(requests.length, 2);
        assert.equal(requests[1].path, `/staff/metrics?window=${to}`);
        assert.equal(dom.node('runtime-grid').children.length, 0);
        assert.equal(dom.node('runtime-breaker').hidden, true);

        const firstResp = makeHistory(from, [makePoint({ players: playersByWindow[from] })], {
          breaker: { open: true, reason: 'loop_lag' },
        });
        const secondResp = makeHistory(to, [makePoint({ players: playersByWindow[to] })]);

        if (reverseOrder) {
          requests[1].d.resolve(secondResp);
          await flush();
          requests[0].d.resolve(firstResp);
          await flush();
        } else {
          requests[0].d.resolve(firstResp);
          await flush();
          assert.equal(dom.node('runtime-grid').children.length, 0);
          requests[1].d.resolve(secondResp);
          await flush();
        }

        const cards = dom.node('runtime-grid').children;
        assert.equal(cards.length, 12);
        assert.equal(cards[0].children[0].children[1].textContent, playersByWindow[to].toLocaleString('en-US'));
        assert.equal(dom.node('runtime-breaker').hidden, true);
      }
    }

    // Load 1h with active breaker, switch to 24h and fail: never retain 1h cards or breaker.
    requests.length = 0;
    dom.node('runtime-window').value = '1h';
    dom.node('runtime-window').dispatch('change');
    requests[0].d.resolve(makeHistory('1h', [makePoint({ players: 77 })], { breaker: { open: true, reason: 'persistence_backlog' } }));
    await flush();
    assert.equal(dom.node('runtime-grid').children.length, 12);
    assert.equal(dom.node('runtime-breaker').hidden, false);

    dom.node('runtime-window').value = '24h';
    dom.node('runtime-window').dispatch('change');
    assert.equal(dom.node('runtime-grid').children.length, 0);
    assert.equal(dom.node('runtime-breaker').hidden, true);
    assert.equal(dom.node('runtime-breaker').textContent, '');

    requests[1].d.reject(new Error('metrics unavailable'));
    await flush();
    assert.equal(dom.node('runtime-grid').children.length, 0);
    assert.equal(dom.node('runtime-breaker').hidden, true);
    assert.equal(dom.node('runtime-status').textContent, 'metrics unavailable');
    assert.equal(dom.node('runtime-refresh').disabled, false);

    // Session reset invalidates in-flight response.
    dom.node('runtime-window').value = '15m';
    dom.node('runtime-window').dispatch('change');
    const inFlight = requests.at(-1);
    panel.reset();
    assert.equal(dom.node('runtime-status').textContent, 'Not queried.');
    inFlight.d.resolve(makeHistory('15m', [makePoint({ players: 99 })]));
    await flush();
    assert.equal(dom.node('runtime-grid').children.length, 0);
    assert.equal(dom.node('runtime-status').textContent, 'Not queried.');
  }
});

test('L15 monitoring WEB-08 aggregation span, operators and incomplete final groups across windows', async () => {
  for (const lang of ['en', 'pt-BR']) {
    const dom = createDom(lang);
    const mod = loadModule(sources.runtimeCharts, dom);
    let reply;
    const panel = mod.exports.setupRuntimeCharts(async () => reply, () => 'error');

    // 1. Raw readings (15m / post-restart)
    dom.node('runtime-window').value = '15m';
    reply = makeHistory('15m', [makePoint({ samples: 1, spanSeconds: 10 })], {
      aggregation: {
        rawSamples: 1,
        groupSize: 1,
        downsampled: false,
        groupSpanSeconds: 10,
        lastGroupSamples: 1,
        lastGroupSpanSeconds: 10,
        partialLastGroup: false,
        seriesOperators: {
          players: 'raw',
          'transport.closes': 'raw',
          'pool.acquireMeanMicros': 'raw',
          'channels.heartbeatAgeMicros': 'raw',
        },
      },
    });
    await panel.refresh();
    const rawCards = dom.node('runtime-grid').children;
    assert.equal(rawCards[0].getAttribute('data-operator'), 'raw');
    assert.equal(rawCards[0].getAttribute('data-partial-last'), 'false');
    assert.match(rawCards[0].children[0].children[3].textContent, lang === 'en' ? /Raw reading · 10s/ : /Leitura bruta · 10s/);

    // 2. Partially filled ring in 6h with incomplete final group (groupSize=2, trailing 1 sample = 10s)
    dom.node('runtime-window').value = '6h';
    reply = makeHistory('6h', [
      makePoint({ at: '2026-12-16T12:00:00Z', samples: 2, spanSeconds: 20 }),
      makePoint({ at: '2026-12-16T12:00:10Z', samples: 1, spanSeconds: 10 }),
    ], {
      aggregation: {
        rawSamples: 361,
        groupSize: 2,
        downsampled: true,
        groupSpanSeconds: 20,
        lastGroupSamples: 1,
        lastGroupSpanSeconds: 10,
        partialLastGroup: true,
        seriesOperators: {
          players: 'max',
          loopLagP99Micros: 'max',
          'transport.closes': 'sum',
          'transport.closes.output_overflow': 'sum',
          'pool.acquireMeanMicros': 'mean',
          'channels.heartbeatAgeMicros': 'max',
        },
      },
    });
    await panel.refresh();
    const mergedCards = dom.node('runtime-grid').children;
    const bySeries = Object.fromEntries(mergedCards.map(c => [c.getAttribute('data-series'), c]));
    assert.equal(bySeries.players.getAttribute('data-operator'), 'max');
    assert.equal(bySeries['transport.closes'].getAttribute('data-operator'), 'sum');
    assert.equal(bySeries['pool.acquireMeanMicros'].getAttribute('data-operator'), 'mean');
    assert.equal(bySeries['channels.heartbeatAgeMicros'].getAttribute('data-operator'), 'max');
    assert.equal(bySeries['transport.closes'].getAttribute('data-partial-last'), 'true');
    assert.equal(bySeries['transport.closes'].getAttribute('data-group-span'), '20');
    assert.equal(bySeries['transport.closes'].getAttribute('data-last-group-span'), '10');
    assert.match(
      bySeries['transport.closes'].children[0].children[3].textContent,
      lang === 'en' ? /Total per group · 20s \(2 samples\) · last group partial: 10s \(1 sample\)/ : /Total por grupo · 20s \(2 amostras\) · último grupo parcial: 10s \(1 amostra\)/,
    );
    assert.match(
      bySeries['pool.acquireMeanMicros'].children[0].children[3].textContent,
      lang === 'en' ? /Mean per group/ : /Média por grupo/,
    );
    assert.match(
      dom.node('runtime-status').textContent,
      lang === 'en' ? /last group partial: 10s \(1 sample\)/ : /último grupo parcial: 10s \(1 amostra\)/,
    );

    // 3. Full 24h ring with complete 4m groups
    dom.node('runtime-window').value = '24h';
    reply = makeHistory('24h', [makePoint({ samples: 24, spanSeconds: 240 })], {
      aggregation: {
        rawSamples: 8640,
        groupSize: 24,
        downsampled: true,
        groupSpanSeconds: 240,
        lastGroupSamples: 24,
        lastGroupSpanSeconds: 240,
        partialLastGroup: false,
        seriesOperators: { players: 'max', 'transport.closes': 'sum', 'pool.acquireMeanMicros': 'mean' },
      },
    });
    await panel.refresh();
    const dayCards = dom.node('runtime-grid').children;
    assert.equal(dayCards[0].getAttribute('data-partial-last'), 'false');
    assert.match(dayCards[0].children[0].children[3].textContent, /4m \(24/);
  }
});

test('L15 monitoring WEB-09 typed duration formatting distinguishes p99 overflow from measured durations', async () => {
  const dom = createDom('en');
  const mod = loadModule(sources.runtimeCharts, dom);
  const { formatDurationMicros, setupRuntimeCharts } = mod.exports;

  // Histogram p99 keeps >1000 ms overflow sentinel
  assert.equal(formatDurationMicros(1000000, 'histogram-p99', 'en-US'), '1,000 ms');
  assert.equal(formatDurationMicros(1000001, 'histogram-p99', 'en-US'), '>1000 ms');
  assert.equal(formatDurationMicros(60000000, 'histogram-p99', 'en-US'), '>1000 ms');

  // Measured durations distinguish 1,000.001, 1,500, 9,000 and 60,000 ms
  assert.equal(formatDurationMicros(1000001, 'measured-duration', 'en-US'), '1,000.001 ms');
  assert.equal(formatDurationMicros(1500000, 'measured-duration', 'en-US'), '1,500 ms');
  assert.equal(formatDurationMicros(9000000, 'measured-duration', 'en-US'), '9,000 ms');
  assert.equal(formatDurationMicros(60000000, 'measured-duration', 'en-US'), '60,000 ms');

  const measuredCases = [
    { micros: 1000001, expected: '1,000.001 ms' },
    { micros: 1500000, expected: '1,500 ms' },
    { micros: 9000000, expected: '9,000 ms' },
    { micros: 60000000, expected: '60,000 ms' },
  ];

  dom.node('runtime-window').value = '15m';
  let reply;
  const panel = setupRuntimeCharts(async () => reply, () => 'error');

  for (const tc of measuredCases) {
    reply = makeHistory('15m', [
      makePoint({
        loopLagP99Micros: 1000001,
        pool: { acquired: 1, idle: 3, total: 4, max: 10, acquireMeanMicros: tc.micros, emptyAcquires: 0, emptyWaitMicros: 0, canceled: 0 },
        channels: [{ channel: 1, players: 1, queueDepth: 0, deferred: 0, loopLagP99Micros: 1000, tickP99Micros: 1000, commandP99Micros: 1000, queueAgeP99Micros: 1000, heartbeatAgeMicros: tc.micros }],
      }),
    ]);
    await panel.refresh();
    const bySeries = Object.fromEntries(dom.node('runtime-grid').children.map(c => [c.getAttribute('data-series'), c]));
    assert.equal(bySeries.loopLagP99Micros.children[0].children[1].textContent, '>1000 ms');
    assert.equal(bySeries['pool.acquireMeanMicros'].children[0].children[1].textContent, tc.expected);
    assert.equal(bySeries['channels.heartbeatAgeMicros'].children[0].children[1].textContent, tc.expected);
  }
});

test('L15 monitoring WEB-18 single active inspection, coalesced latest selection and reset invalidation', async () => {
  const dom = createDom('en');
  dom.node('world-radius').value = '64';
  const calls = [];
  const mod = loadModule(sources.worldMap, dom);
  const panel = mod.exports.setupWorldMap(async path => {
    const d = deferred();
    calls.push({ path, d });
    return d.promise;
  }, err => (err instanceof Error ? err.message : 'Request failed'));

  // Trigger A (100, 100, r=64) -> 1 active inspection (1 zone + 1 map call)
  dom.node('world-x').value = '100';
  dom.node('world-y').value = '100';
  dom.node('world-form').dispatch('submit');
  assert.equal(calls.length, 2);
  assert.equal(calls[0].path, '/staff/world/zone?x=100&y=100');
  assert.equal(calls[1].path, '/staff/world/map?x=100&y=100&radius=64');

  // While A is active, submit intermediate B (200, 200), C (300, 300), then final D (400, 400, r=128)
  dom.node('world-x').value = '200';
  dom.node('world-y').value = '200';
  dom.node('world-form').dispatch('submit');
  dom.node('world-x').value = '300';
  dom.node('world-y').value = '300';
  dom.node('world-form').dispatch('submit');
  dom.node('world-radius').value = '128';
  dom.node('world-x').value = '400';
  dom.node('world-y').value = '400';
  dom.node('world-form').dispatch('submit');

  // Capacity respected: NO additional API calls while A is active, intermediate B & C coalesced into D
  assert.equal(calls.length, 2);
  assert.equal(dom.node('world-status').getAttribute('data-state'), 'pending');
  assert.match(dom.node('world-status').textContent, /\(400, 400\) ±128/);

  // Resolve A -> A's results are discarded and D starts immediately
  calls[0].d.resolve(makeZone(100, 100, { questZones: ['OldZoneA'] }));
  calls[1].d.resolve(makeMapSnapshot(100, 100, 64, {
    players: [{ uid: 'p-a', name: 'StaleA', account: 'a', level: 10, x: 100, y: 100, sessionId: 1 }],
  }));
  await flush();

  assert.equal(calls.length, 4);
  assert.equal(calls[2].path, '/staff/world/zone?x=400&y=400');
  assert.equal(calls[3].path, '/staff/world/map?x=400&y=400&radius=128');
  assert.equal(dom.node('world-zone').children.length, 0);
  assert.equal(dom.node('world-live').children.length, 0);

  // Resolve D -> inputs, zone, markers and live list all match D
  dom.drawCalls.length = 0;
  calls[2].d.resolve(makeZone(400, 400, { questZones: ['FinalZoneD'] }));
  calls[3].d.resolve(makeMapSnapshot(400, 400, 128, {
    players: [{ uid: 'p-d', name: 'FinalD', account: 'd', level: 99, x: 404, y: 408, sessionId: 2 }],
  }));
  await flush();

  assert.equal(dom.node('world-x').value, '400');
  assert.equal(dom.node('world-y').value, '400');
  assert.equal(dom.node('world-radius').value, '128');
  assert.match(dom.node('world-zone').children.map(r => r.children.map(c => c.textContent).join(':')).join('|'), /FinalZoneD/);
  assert.match(dom.node('world-live').children[0].children[0].textContent, /FinalD/);
  assert.ok(dom.drawCalls.some(c => c.op === 'strokeRect' && c.args[0] === Math.floor((400 - 128) / 4)));

  // Reset invalidates both active inspection and pending selection
  dom.node('world-radius').value = '32';
  dom.node('world-x').value = '500';
  dom.node('world-y').value = '500';
  dom.node('world-form').dispatch('submit');
  dom.node('world-x').value = '600';
  dom.node('world-y').value = '600';
  dom.node('world-form').dispatch('submit');
  assert.equal(calls.length, 6);

  panel.reset();
  calls[4].d.resolve(makeZone(500, 500));
  calls[5].d.resolve(makeMapSnapshot(500, 500, 32));
  await flush();

  assert.equal(calls.length, 6); // pending (600, 600) was NEVER started
  assert.equal(dom.node('world-zone').children.length, 0);
  assert.equal(dom.node('world-live').children.length, 0);
  assert.equal(dom.node('world-status').getAttribute('data-state'), 'idle');
});

test('L15 monitoring WEB-19 WEB-40 independent terrain/zone/live statuses and unified live categories', async () => {
  for (const lang of ['en', 'pt-BR']) {
    const dom = createDom(lang);
    dom.node('world-radius').value = '64';
    const queue = [];
    const mod = loadModule(sources.worldMap, dom);
    mod.exports.setupWorldMap(async path => {
      const d = deferred();
      queue.push({ path, d });
      return d.promise;
    }, err => (err instanceof Error ? err.message : 'Request failed'));

    // 1. Unified single-pass categories + capped partial counts preserved across terrain load & failure
    dom.node('world-x').value = '2100';
    dom.node('world-y').value = '2100';
    dom.node('world-form').dispatch('submit');
    queue[0].d.resolve(makeZone(2100, 2100));
    queue[1].d.resolve(makeMapSnapshot(2100, 2100, 64, {
      truncated: true,
      players: [
        { uid: 'u1', name: 'Hero1', account: 'acc1', level: 100, x: 2100, y: 2100, sessionId: 1 },
        { uid: 'u2', name: 'Hero2', account: 'acc2', level: 200, x: 2101, y: 2101, sessionId: 2 },
      ],
      mobs: [
        { id: 1, name: 'Kefra', x: 2102, y: 2102, hp: 5000, maxHp: 5000, boss: true, npc: false },
        { id: 2, name: 'BossNpc', x: 2103, y: 2103, hp: 3000, maxHp: 3000, boss: true, npc: true },
        { id: 3, name: 'Boar', x: 2104, y: 2104, hp: 100, maxHp: 100, boss: false, npc: false },
        { id: 4, name: 'Merchant', x: 2105, y: 2105, hp: 999, maxHp: 999, boss: false, npc: true },
        { id: 5, name: 'Guard', x: 2106, y: 2106, hp: 999, maxHp: 999, boss: false, npc: true },
      ],
    }));
    await flush();

    // 2 players + 3 monsters (2 bosses + 1 normal; BossNpc counted with monsters, never double-counted as NPC) + 2 NPCs = 7 rows
    const liveRows = dom.node('world-live').children;
    assert.equal(liveRows.length, 7);
    assert.equal(liveRows.filter(r => r.getAttribute('data-category') === 'player').length, 2);
    assert.equal(liveRows.filter(r => r.getAttribute('data-category') === 'boss').length, 2);
    assert.equal(liveRows.filter(r => r.getAttribute('data-category') === 'monster').length, 1);
    assert.equal(liveRows.filter(r => r.getAttribute('data-category') === 'npc').length, 2);

    const cappedLiveStatus = dom.node('world-live-status').textContent;
    assert.equal(dom.node('world-live-status').getAttribute('data-state'), 'loaded');
    assert.equal(dom.node('world-live-status').getAttribute('data-capped'), 'true');
    assert.match(cappedLiveStatus, lang === 'en' ? /partial counts, list capped/ : /contagens parciais, lista limitada/);
    assert.match(cappedLiveStatus, lang === 'en' ? /2 players, 3 monsters \(incl\. 2 bosses\), 2 NPCs/ : /2 jogadores, 3 monstros \(incl\. 2 bosses\), 2 NPCs/);
    assert.equal(dom.node('world-zone-status').getAttribute('data-state'), 'loaded');

    // Terrain load succeeds -> terrain status updates independently; live cap notice stays intact!
    dom.node('world-load').dispatch('click');
    assert.equal(dom.node('world-terrain-status').getAttribute('data-state'), 'loading');
    mod.images.at(-1).onload();
    assert.equal(dom.node('world-terrain-status').getAttribute('data-state'), 'loaded');
    assert.equal(dom.node('world-live-status').textContent, cappedLiveStatus);
    assert.equal(dom.node('world-live-status').getAttribute('data-capped'), 'true');

    // 2. Live failure preserved through terrain failure, while Zone stays loaded
    dom.node('world-x').value = '2110';
    dom.node('world-y').value = '2110';
    dom.node('world-form').dispatch('submit');
    queue[2].d.resolve(makeZone(2110, 2110));
    queue[3].d.reject(new Error('rate limited'));
    await flush();
    assert.equal(dom.node('world-zone-status').getAttribute('data-state'), 'loaded');
    assert.equal(dom.node('world-live-status').getAttribute('data-state'), 'unavailable');
    const failedLiveStatus = dom.node('world-live-status').textContent;
    assert.match(failedLiveStatus, /rate limited/);

    dom.node('world-load').dispatch('click');
    mod.images.at(-1).onerror();
    assert.equal(dom.node('world-terrain-status').getAttribute('data-state'), 'unavailable');
    assert.equal(dom.node('world-live-status').textContent, failedLiveStatus);
    assert.equal(dom.node('world-zone-status').getAttribute('data-state'), 'loaded');

    // 3. Independent empty states for Zone and Live
    dom.node('world-x').value = '10';
    dom.node('world-y').value = '20';
    dom.node('world-form').dispatch('submit');
    queue[4].d.resolve(makeZone(10, 20, { terrainLoaded: false }));
    queue[5].d.resolve(makeMapSnapshot(10, 20, 64));
    await flush();
    assert.equal(dom.node('world-zone-status').getAttribute('data-state'), 'empty');
    assert.equal(dom.node('world-live-status').getAttribute('data-state'), 'empty');
  }
});

test('L15 monitoring WEB-65 content-box coordinate transform across widths, zooms, borders and exact form entry', async () => {
  const dom = createDom('en');
  dom.node('world-radius').value = '64';
  const calls = [];
  const mod = loadModule(sources.worldMap, dom);
  const { canvasEventToCell, setupWorldMap } = mod.exports;
  setupWorldMap(async path => {
    calls.push(path);
    const params = new URLSearchParams(path.split('?')[1]);
    const x = Number(params.get('x'));
    const y = Number(params.get('y'));
    if (path.startsWith('/staff/world/zone')) return makeZone(x, y);
    return makeMapSnapshot(x, y, Number(params.get('radius')));
  }, () => 'error');

  const geometries = [
    { name: 'desktop 1x', rect: { left: 40, top: 80, width: 1026, height: 1026 }, border: 1 },
    { name: 'tablet 50%', rect: { left: 24.5, top: 64.25, width: 514, height: 514 }, border: 1 },
    { name: 'zoomed fractional DPR 1.25', rect: { left: 17.6, top: 103.2, width: 616.4, height: 616.4 }, border: 1 },
    { name: 'asymmetric 2px border', rect: { left: 12, top: 20, width: 644, height: 484 }, border: 2 },
  ];

  const blocks = [
    { bx: 0, by: 0 },
    { bx: 525, by: 530 },
    { bx: 1023, by: 1023 },
  ];

  for (const g of geometries) {
    const style = {
      borderLeftWidth: `${g.border}px`,
      borderRightWidth: `${g.border}px`,
      borderTopWidth: `${g.border}px`,
      borderBottomWidth: `${g.border}px`,
    };
    dom.setCanvasGeometry(g.rect, style);
    const contentW = g.rect.width - g.border * 2;
    const contentH = g.rect.height - g.border * 2;

    for (const { bx, by } of blocks) {
      for (const frac of [0.05, 0.5, 0.95]) {
        const clientX = g.rect.left + g.border + ((bx + frac) * contentW) / 1024;
        const clientY = g.rect.top + g.border + ((by + frac) * contentH) / 1024;
        calls.length = 0;
        dom.node('world-canvas').dispatch('click', { clientX, clientY });
        await flush();

        const displayedX = Number(dom.node('world-x').value);
        const displayedY = Number(dom.node('world-y').value);
        assert.equal(Math.floor(displayedX / 4), bx, `${g.name} frac=${frac} x=${displayedX}`);
        assert.equal(Math.floor(displayedY / 4), by, `${g.name} frac=${frac} y=${displayedY}`);
        assert.equal(calls[0], `/staff/world/zone?x=${displayedX}&y=${displayedY}`);
        assert.equal(calls[1], `/staff/world/map?x=${displayedX}&y=${displayedY}&radius=64`);
      }
    }

    // Border clicks clamp cleanly to [0, 4095]
    const topLeftBorder = canvasEventToCell(dom.node('world-canvas'), g.rect.left + 0.1, g.rect.top + 0.1, style);
    assert.deepEqual({ ...topLeftBorder }, { x: 0, y: 0 });
    const bottomRightBorder = canvasEventToCell(dom.node('world-canvas'), g.rect.left + g.rect.width - 0.1, g.rect.top + g.rect.height - 0.1, style);
    assert.deepEqual({ ...bottomRightBorder }, { x: 4095, y: 4095 });
  }

  // Exact numeric form entry preserves non-multiple-of-4 coordinates in both requests
  calls.length = 0;
  dom.node('world-x').value = '2101';
  dom.node('world-y').value = '2103';
  dom.node('world-form').dispatch('submit');
  await flush();
  assert.equal(calls[0], '/staff/world/zone?x=2101&y=2103');
  assert.equal(calls[1], '/staff/world/map?x=2101&y=2103&radius=64');

  // Invalid form entries are rejected without issuing API requests
  calls.length = 0;
  dom.node('world-x').value = '';
  dom.node('world-y').value = '4096';
  dom.node('world-form').dispatch('submit');
  assert.equal(calls.length, 0);
  assert.equal(dom.node('world-status').getAttribute('data-state'), 'unavailable');
});

test('L15 monitoring WEB-36 responsive filter actions and event toolbar layout rules', () => {
  const css = readFileSync(new URL('../src/styles/admin.css', import.meta.url), 'utf8');
  const worldAstro = readFileSync(new URL('../src/components/WorldMap.astro', import.meta.url), 'utf8');
  const runtimeAstro = readFileSync(new URL('../src/components/RuntimeCharts.astro', import.meta.url), 'utf8');

  // Filter actions occupy a full wrapping row and controls can shrink
  assert.match(css, /\.player-filter-actions\{[^}]*grid-column:1\/-1[^}]*flex-wrap:wrap[^}]*min-width:0/);
  assert.match(css, /\.player-filter-actions \.button\{[^}]*min-width:0[^}]*max-width:100%[^}]*white-space:normal/);
  // Event toolbars stack before the sidebar leaves insufficient room for two columns (<=960px)
  assert.match(css, /@media\(max-width:960px\)\{\.bosses-toolbar\{grid-template-columns:minmax\(0,1fr\)\}\.bosses-toolbar \.button\{min-width:0\}\}/);
  assert.match(css, /\.event-actions \.button\{[^}]*min-width:0[^}]*max-width:100%[^}]*white-space:normal/);

  // Markup contracts preserved with independent WorldMap status fields
  for (const id of ['world-status', 'world-terrain-status', 'world-zone-status', 'world-live-status', 'world-zone', 'world-live', 'world-canvas']) {
    assert.match(worldAstro, new RegExp(`id="${id}"`));
  }
  for (const id of ['runtime-window', 'runtime-refresh', 'runtime-breaker', 'runtime-grid', 'runtime-status']) {
    assert.match(runtimeAstro, new RegExp(`id="${id}"`));
  }
});

test('L15 revision WEB-65 fractional non-square viewport with unequal borders/padding, exact form coordinates and invalid form', async () => {
  const dom = createDom('en');
  dom.node('world-radius').value = '32';
  const calls = [];
  const mod = loadModule(sources.worldMap, dom);
  const { canvasEventToCell, setupWorldMap } = mod.exports;
  setupWorldMap(async path => {
    calls.push(path);
    const params = new URLSearchParams(path.split('?')[1]);
    const x = Number(params.get('x'));
    const y = Number(params.get('y'));
    if (path.startsWith('/staff/world/zone')) return makeZone(x, y);
    return makeMapSnapshot(x, y, Number(params.get('radius')));
  }, () => 'error');

  // Fractional, non-square viewport with unequal borders and unequal padding on all four edges.
  const rect = { left: 33.75, top: 71.25, width: 792.75, height: 541.25 };
  const style = {
    borderLeftWidth: '3px',
    borderRightWidth: '7px',
    borderTopWidth: '5px',
    borderBottomWidth: '11px',
    paddingLeft: '14.5px',
    paddingRight: '6px',
    paddingTop: '9.5px',
    paddingBottom: '13px',
  };
  dom.setCanvasGeometry(rect, style);

  const contentLeft = rect.left + 3 + 14.5;
  const contentTop = rect.top + 5 + 9.5;
  const contentWidth = rect.width - 3 - 7 - 14.5 - 6;
  const contentHeight = rect.height - 5 - 11 - 9.5 - 13;

  // Interior clicks through getComputedStyle exclude unequal borders and padding on both axes.
  const cases = [
    { bx: 17, fx: 0.375, expectedX: 69, by: 811, fy: 0.625, expectedY: 3246 },
    { bx: 901, fx: 0.125, expectedX: 3604, by: 123, fy: 0.875, expectedY: 495 },
  ];
  for (const tc of cases) {
    const clientX = contentLeft + ((tc.bx + tc.fx) * contentWidth) / 1024;
    const clientY = contentTop + ((tc.by + tc.fy) * contentHeight) / 1024;
    calls.length = 0;
    dom.node('world-canvas').dispatch('click', { clientX, clientY });
    await flush();

    const displayedX = Number(dom.node('world-x').value);
    const displayedY = Number(dom.node('world-y').value);
    assert.equal(displayedX, tc.expectedX);
    assert.equal(displayedY, tc.expectedY);
    assert.equal(calls[0], `/staff/world/zone?x=${tc.expectedX}&y=${tc.expectedY}`);
    assert.equal(calls[1], `/staff/world/map?x=${tc.expectedX}&y=${tc.expectedY}&radius=32`);
  }

  // Clicks inside unequal padding/borders clamp to [0, 4095] via getComputedStyle without realm mismatch.
  const topLeftPadding = canvasEventToCell(dom.node('world-canvas'), rect.left + 3 + 7, rect.top + 5 + 4);
  assert.deepEqual({ ...topLeftPadding }, { x: 0, y: 0 });
  const bottomRightPadding = canvasEventToCell(dom.node('world-canvas'), rect.left + rect.width - 7 - 3, rect.top + rect.height - 11 - 6);
  assert.deepEqual({ ...bottomRightPadding }, { x: 4095, y: 4095 });

  // Exact integer coordinates entered via form reach both zone and map requests unchanged.
  for (const [x, y] of [['1357', '2469'], ['0', '4095']]) {
    calls.length = 0;
    dom.node('world-x').value = x;
    dom.node('world-y').value = y;
    dom.node('world-form').dispatch('submit');
    await flush();
    assert.equal(dom.node('world-x').value, x);
    assert.equal(dom.node('world-y').value, y);
    assert.equal(calls.length, 2);
    assert.equal(calls[0], `/staff/world/zone?x=${x}&y=${y}`);
    assert.equal(calls[1], `/staff/world/map?x=${x}&y=${y}&radius=32`);
    assert.equal(dom.node('world-status').getAttribute('data-state'), 'ready');
  }

  // Invalid form inputs (decimal, negative, non-numeric, above max) are rejected with zero API calls.
  for (const [badX, badY] of [['12.5', '100'], ['-1', '100'], ['12a', '100'], ['4096', '0']]) {
    calls.length = 0;
    dom.node('world-x').value = badX;
    dom.node('world-y').value = badY;
    dom.node('world-form').dispatch('submit');
    await flush();
    assert.equal(calls.length, 0);
    assert.equal(dom.node('world-status').getAttribute('data-state'), 'unavailable');
    assert.equal(dom.node('world-status').textContent, 'Enter a cell from 0 to 4095.');
  }
});

test('L15 scale WEB-65 inherited CSS zoom content-box insets, stale/absent fallback and API URLs', async () => {
  const dom = createDom('en');
  dom.node('world-radius').value = '64';
  const calls = [];
  const mod = loadModule(sources.worldMap, dom);
  const { canvasEventToCell, setupWorldMap } = mod.exports;
  setupWorldMap(async path => {
    calls.push(path);
    const params = new URLSearchParams(path.split('?')[1]);
    const x = Number(params.get('x'));
    const y = Number(params.get('y'));
    if (path.startsWith('/staff/world/zone')) return makeZone(x, y);
    return makeMapSnapshot(x, y, Number(params.get('radius')));
  }, () => 'error');

  const canvas = dom.node('world-canvas');
  const style = {
    borderLeftWidth: '4px',
    borderRightWidth: '8px',
    borderTopWidth: '6px',
    borderBottomWidth: '10px',
    paddingLeft: '16px',
    paddingRight: '8px',
    paddingTop: '12px',
    paddingBottom: '14px',
  };
  const preInset = { left: 20, right: 16, top: 18, bottom: 24 };
  const preContent = { width: 512, height: 256 };
  const preBox = {
    width: preContent.width + preInset.left + preInset.right,
    height: preContent.height + preInset.top + preInset.bottom,
  };

  // Zoom above 1 and below 1 on the same canvas: getBoundingClientRect reflects zoom while computed insets stay pre-zoom.
  const zoomScenarios = [
    {
      label: 'zoom 1.25 (>1)',
      zoom: 1.25,
      origin: { left: 24, top: 40 },
      clicks: [
        { expectedX: 100, expectedY: 200 },
        { expectedX: 3980, expectedY: 3950 },
      ],
    },
    {
      label: 'zoom 0.75 (<1)',
      zoom: 0.75,
      origin: { left: 18, top: 30 },
      clicks: [
        { expectedX: 48, expectedY: 96 },
        { expectedX: 4064, expectedY: 4048 },
      ],
    },
  ];

  for (const sc of zoomScenarios) {
    const rect = {
      left: sc.origin.left,
      top: sc.origin.top,
      width: preBox.width * sc.zoom,
      height: preBox.height * sc.zoom,
    };
    dom.setCanvasGeometry(rect, style);
    canvas.currentCSSZoom = sc.zoom;

    const insetLeft = preInset.left * sc.zoom;
    const insetRight = preInset.right * sc.zoom;
    const insetTop = preInset.top * sc.zoom;
    const insetBottom = preInset.bottom * sc.zoom;
    const contentLeft = rect.left + insetLeft;
    const contentTop = rect.top + insetTop;
    const contentWidth = rect.width - insetLeft - insetRight;
    const contentHeight = rect.height - insetTop - insetBottom;

    for (const pt of sc.clicks) {
      const clientX = contentLeft + ((pt.expectedX + 0.5) / 4096) * contentWidth;
      const clientY = contentTop + ((pt.expectedY + 0.5) / 4096) * contentHeight;
      calls.length = 0;
      canvas.dispatch('click', { clientX, clientY });
      await flush();

      assert.equal(Number(dom.node('world-x').value), pt.expectedX, `${sc.label} x`);
      assert.equal(Number(dom.node('world-y').value), pt.expectedY, `${sc.label} y`);
      assert.equal(calls.length, 2, `${sc.label} call count`);
      assert.equal(calls[0], `/staff/world/zone?x=${pt.expectedX}&y=${pt.expectedY}`, `${sc.label} zone URL`);
      assert.equal(calls[1], `/staff/world/map?x=${pt.expectedX}&y=${pt.expectedY}&radius=64`, `${sc.label} map URL`);
    }

    // Points inside the zoomed insets clamp to [0, 4095] on all four edges.
    const nearTopLeft = canvasEventToCell(canvas, contentLeft - 0.5, contentTop - 0.5);
    assert.deepEqual({ ...nearTopLeft }, { x: 0, y: 0 }, `${sc.label} top-left inset clamp`);
    const nearBottomRight = canvasEventToCell(canvas, contentLeft + contentWidth + 0.5, contentTop + contentHeight + 0.5);
    assert.deepEqual({ ...nearBottomRight }, { x: 4095, y: 4095 }, `${sc.label} bottom-right inset clamp`);
  }

  // Removing or invalidating currentCSSZoom after non-unit zoom never keeps stale zoom and falls back to 1.
  const unitRect = { left: 20, top: 32, width: preBox.width, height: preBox.height };
  dom.setCanvasGeometry(unitRect, style);
  const unitContentLeft = unitRect.left + preInset.left;
  const unitContentTop = unitRect.top + preInset.top;

  // Absent property fallback via integrated click + both API URLs.
  delete canvas.currentCSSZoom;
  calls.length = 0;
  canvas.dispatch('click', {
    clientX: unitContentLeft + ((1234 + 0.5) / 4096) * preContent.width,
    clientY: unitContentTop + ((2345 + 0.5) / 4096) * preContent.height,
  });
  await flush();
  assert.equal(Number(dom.node('world-x').value), 1234);
  assert.equal(Number(dom.node('world-y').value), 2345);
  assert.equal(calls.length, 2);
  assert.equal(calls[0], '/staff/world/zone?x=1234&y=2345');
  assert.equal(calls[1], '/staff/world/map?x=1234&y=2345&radius=64');

  // Invalid / non-positive / non-finite values fall back to 1 without retaining prior zoom.
  const fallbackClientX = unitContentLeft + ((2468 + 0.5) / 4096) * preContent.width;
  const fallbackClientY = unitContentTop + ((1357 + 0.5) / 4096) * preContent.height;
  canvas.currentCSSZoom = Number.NaN;
  calls.length = 0;
  canvas.dispatch('click', { clientX: fallbackClientX, clientY: fallbackClientY });
  await flush();
  assert.equal(Number(dom.node('world-x').value), 2468);
  assert.equal(Number(dom.node('world-y').value), 1357);
  assert.equal(calls.length, 2);
  assert.equal(calls[0], '/staff/world/zone?x=2468&y=1357');
  assert.equal(calls[1], '/staff/world/map?x=2468&y=1357&radius=64');

  for (const invalidZoom of [undefined, null, 0, -1.25, Number.POSITIVE_INFINITY, Number.NEGATIVE_INFINITY, '1.5', 1]) {
    canvas.currentCSSZoom = invalidZoom;
    const cell = canvasEventToCell(canvas, fallbackClientX, fallbackClientY);
    assert.deepEqual({ ...cell }, { x: 2468, y: 1357 }, `fallback zoom=${String(invalidZoom)}`);
  }
});
