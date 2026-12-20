import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import test from 'node:test';
import ts from 'typescript';

const source = ts.transpileModule(readFileSync(new URL('../src/scripts/npc-editor.ts', import.meta.url), 'utf8'), {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const flush = () => new Promise(resolve => setImmediate(resolve));
function fixture(lang = 'en', code = 'ok', options = {}) {
  const elements = new Map(), writes = [], confirmations = [], reads = [];
  const node = id => {
    if (!elements.has(id)) elements.set(id, { value: '', textContent: '', disabled: false, checked: false, hidden: false, handlers: {}, children: [],
      addEventListener(type, fn) { this.handlers[type] = fn; }, replaceChildren(...children) { this.children = children; },
      get options() { return this.children; }, add(child) { this.children.push(child); } });
    return elements.get(id);
  };
  const npc = { name: 'Aki', displayName: 'Aki', channel: 1, version: 1, appliedVersion: 1, active: true,
    overridden: false, definition: { name: 'Aki' }, source: { name: 'Aki' }, updatedBy: '' };
  let failLoad = false;
  const context = { exports: {}, document: { getElementById: node, documentElement: { lang } }, navigator: { language: lang },
    window: { confirm: s => { confirmations.push(s); return options.confirm ? options.confirm(s) : true; } }, Option: class { constructor(label, value) { this.text = label; this.value = value; } } };
  vm.runInNewContext(source, context);
  const controller = context.exports.setupNPCEditor(async (url, method, body) => {
    if (method === 'PUT') {
      writes.push(body);
      if (options.put) return options.put(body);
	  const views = (body.targets ?? [{ channel: body.channel, expectedVersion: body.expectedVersion }]).map(target => ({ ...npc, channel: target.channel, version: target.expectedVersion + 1, appliedVersion: code === 'ok' ? target.expectedVersion + 1 : target.expectedVersion, overridden: true }));
      return { code, npc: views.find(entry => entry.channel === body.channel), npcs: views };
    }
	reads.push(url);
    if (failLoad) throw new Error('Unavailable');
    if (options.get) return options.get(npc, url);
	const channel = Number(new URL(url, 'https://fixture.test').searchParams.get('channel'));
    return { version: 1, available: true, channel, npcs: [{ ...npc, channel, version: channel === 2 ? 4 : npc.version }] };
  }, () => 'Request failed');
  node('npc-channel').value = '1';
  node('npc-scope').value = 'channel';
  async function load(name = 'Aki', reason = 'Update stock') {
    await controller.refresh();
    node('npc-select').value = name;
    node('npc-select').handlers.change({ currentTarget: node('npc-select') });
    node('npc-reason').value = reason;
  }
  async function save() { node('npc-definition-form').handlers.submit({ preventDefault() {} }); await flush(); }
  async function restore() { node('npc-restore').handlers.click(); await flush(); }
  async function reviewAndSave() {
    await save();
    assert.equal(node('npc-review').hidden, false);
    assert.equal(node('npc-review-check').checked, false);
    node('npc-review-check').checked = true;
    await save();
  }
  async function reviewAndRestore() {
    await restore();
    assert.equal(node('npc-review').hidden, false);
    assert.equal(node('npc-review-check').checked, false);
    node('npc-review-check').checked = true;
    await restore();
  }
  return { node, controller, writes, confirmations, reads, load, save, restore, reviewAndSave, reviewAndRestore, npc, fail() { failLoad = true; } };
}

for (const lang of ['en', 'pt-BR']) {
	for (const code of ['ok', 'saved_pending']) {
		test(`${lang}: both-channel ${code} keeps versions and acknowledgement separate`, async () => {
			const f = fixture(lang, code); f.node('npc-scope').value = 'both'; await f.load(); await f.reviewAndSave();
			assert.equal(f.reads.length, 2); assert.equal(f.writes.length, 1);
			assert.deepEqual(JSON.parse(JSON.stringify(f.writes[0].targets)), [{ channel: 1, expectedVersion: 1 }, { channel: 2, expectedVersion: 4 }]);
			assert.match(f.confirmations.at(-1), /1.*2/);
			assert.match(f.node('npc-target-state').textContent, /1.*v2.*2.*v5/);
			assert.match(f.node('npc-editor-message').textContent, code === 'ok' ? (lang === 'en' ? /applied to both/ : /aplicada nos dois/) : (lang === 'en' ? /Waiting for application/ : /Aguardando aplicação/));
		});
	}
}

test('a missing or unavailable peer prevents a partial edit', async () => {
	for (const missing of ['unavailable', 'absent']) {
		const f = fixture('en', 'ok', { get: async (npc, url) => {
			const channel = Number(new URL(url, 'https://fixture.test').searchParams.get('channel'));
			return { version: 1, channel, available: channel === 1 || missing !== 'unavailable', npcs: channel === 2 ? [] : [npc] };
		} });
		f.node('npc-scope').value = 'both'; await f.load(); await f.save();
		assert.equal(f.node('npc-save').disabled, true); assert.equal(f.writes.length, 0);
		assert.match(f.node('npc-editor-message').textContent, /Load channels 1 and 2/);
	}
});

test('a batch acknowledgement cannot hide pending application in its peer', async () => {
	let npc;
	const f = fixture('en', 'ok', { put: async () => ({ code: 'ok', npc: { ...npc, version: 2, appliedVersion: 2 }, npcs: [
		{ ...npc, version: 2, appliedVersion: 2 }, { ...npc, channel: 2, version: 5, appliedVersion: 4 },
	] }) });
	npc = f.npc; f.node('npc-scope').value = 'both'; await f.load(); await f.reviewAndSave();
	assert.match(f.node('npc-editor-message').textContent, /Waiting for application/);
	assert.match(f.node('npc-target-state').textContent, /2.*v5.*v4.*Application pending/);
});

test('a batch stale response updates both expected versions without retry', async () => {
	const f = fixture('en', 'stale_version'); f.node('npc-scope').value = 'both'; await f.load(); await f.reviewAndSave();
	assert.equal(f.writes.length, 1); assert.match(f.node('npc-editor-message').textContent, /Another staff member/);
	assert.equal(f.node('npc-reason').value, 'Update stock'); assert.equal(f.node('npc-review').hidden, true);
	f.node('npc-merge').handlers.click();
  f.node('npc-reason').value = 'Retry after stale version';
	await f.reviewAndSave(); assert.equal(f.writes.length, 2);
	assert.deepEqual(JSON.parse(JSON.stringify(f.writes[1].targets)), [{ channel: 1, expectedVersion: 2 }, { channel: 2, expectedVersion: 5 }]);
});

test('changing scope without loading cannot submit old target versions', async () => {
	const f = fixture(); await f.load(); f.node('npc-scope').value = 'both'; await f.save();
	assert.equal(f.writes.length, 0); assert.match(f.node('npc-editor-message').textContent, /Load the selected channel/);
});

test('declining a scope change preserves unsaved content and loaded scope', async () => {
	const f = fixture('en', 'ok', { confirm: () => false }); await f.load();
	f.node('npc-definition').value = '{"name":"Aki","gold":9}'; f.node('npc-scope').value = 'both';
	f.node('npc-scope').handlers.change(); await flush();
	assert.equal(f.node('npc-scope').value, 'channel'); assert.match(f.node('npc-definition').value, /gold/);
	assert.equal(f.reads.length, 1); assert.equal(f.node('npc-save').disabled, false);
});

test('batch restore carries both versions and excludes local JSON', async () => {
	const f = fixture(); f.node('npc-scope').value = 'both'; await f.load();
	f.node('npc-definition').value = '{broken'; await f.reviewAndRestore();
	assert.equal(f.writes.length, 1); assert.equal(f.writes[0].restoreSource, true);
	assert.equal('definition' in f.writes[0], false); assert.equal(f.writes[0].targets.length, 2);
});

test('reset clears the previous session channel statuses and scope', async () => {
	const f = fixture(); f.node('npc-scope').value = 'both'; await f.load();
	assert.match(f.node('npc-target-state').textContent, /Channel 2/);
	f.controller.reset();
	assert.equal(f.node('npc-target-state').textContent, ''); assert.equal(f.node('npc-scope').value, 'channel');
	assert.match(f.node('npc-editor-help').textContent, /only to this channel/);
});

test('invalid JSON never submits a definition', async () => {
  const f = fixture(); await f.load();
  for (const value of ['{', 'null', '[]', '12']) {
    f.node('npc-definition').value = value; await f.save();
    assert.equal(f.writes.length, 0);
    assert.match(f.node('npc-editor-message').textContent, /syntax error/);
  }
});

test('declining confirmation leaves edits local', async () => {
  const f = fixture('en', 'ok', { confirm: () => false }); await f.load();
  f.node('npc-definition').value = '{"name":"Aki","gold":5}'; await f.save();
  assert.equal(f.writes.length, 0);
  assert.match(f.node('npc-definition').value, /gold/);
});

test('NPC editor discards a confirmation from a replaced session', async () => {
  const f = fixture('en', 'ok', { confirm: () => { f.controller.reset(); return true; } });
  await f.load();
  f.node('npc-definition').value = '{"name":"Aki","gold":5}';
  await f.save();
  assert.equal(f.confirmations.length, 1);
  assert.equal(f.writes.length, 0);
  assert.equal(f.node('npc-definition').value, '');
});

test('reset ignores a delayed successful save from the previous session', async () => {
  let resolve;
  const f = fixture('en', 'ok', { put: () => new Promise(done => { resolve = done; }) });
  await f.load(); await f.save();
  assert.equal(f.node('npc-save').disabled, true);
  f.controller.reset();
  resolve({ code: 'ok', npc: { ...f.npc, version: 2, appliedVersion: 2 } }); await flush();
  assert.equal(f.node('npc-definition').value, '');
  assert.equal(f.node('npc-save').disabled, true);
  assert.equal(f.node('npc-editor-message').textContent, '');
});

test('reset ignores a delayed catalog from the previous session', async () => {
  let resolve;
  const f = fixture('en', 'ok', { get: () => new Promise(done => { resolve = done; }) });
  const loading = f.controller.refresh(); f.controller.reset();
  resolve({ version: 1, available: true, channel: 1, npcs: [f.npc] }); await loading;
  assert.equal(f.node('npc-select').children.length, 1);
  assert.equal(f.node('npc-save').disabled, true);
  assert.equal(f.node('npc-definition').value, '');
});

test('stale version loads the current definition without automatically saving again', async () => {
  const f = fixture('en', 'stale_version'); await f.load(); await f.save();
  assert.equal(f.writes.length, 1);
  assert.equal(f.writes[0].expectedVersion, 1);
  assert.match(f.node('npc-editor-message').textContent, /Another staff member/);
  assert.equal(f.node('npc-reason').value, 'Update stock');
  f.node('npc-merge').handlers.click();
  f.node('npc-reason').value = 'Retry after review';
  await f.save(); assert.equal(f.writes[1].expectedVersion, 2);
});

test('source restore sends the version and excludes edited JSON', async () => {
  const f = fixture(); await f.load();
  f.node('npc-definition').value = '{broken';
  f.node('npc-restore').handlers.click(); await flush();
  assert.equal(f.writes.length, 1);
  assert.equal(f.writes[0].restoreSource, true);
  assert.equal(f.writes[0].expectedVersion, 1);
  assert.equal('definition' in f.writes[0], false);
});

test('an ok response with an unconfirmed applied version stays pending', async () => {
  let npc;
  const f = fixture('en', 'ok', { put: async () => ({ code: 'ok', npc: { ...npc, version: 2, appliedVersion: 1 } }) });
  npc = f.npc; await f.load(); await f.save();
  assert.match(f.node('npc-editor-message').textContent, /Waiting for channel application/);
});

test('changing channel blocks stale edits, including programmatic submits', async () => {
  const f = fixture(); await f.load();
  f.node('npc-channel').value = '2';
  f.node('npc-channel').handlers.input();
  assert.equal(f.node('npc-save').disabled, true);
  assert.equal(f.node('npc-definition').disabled, true);
  assert.equal(f.node('npc-reason').value, '');
  await f.save(); assert.equal(f.writes.length, 0);
  f.node('npc-channel').value = '1'; f.node('npc-channel').handlers.input();
  assert.equal(f.node('npc-reason').value, '');
  f.node('npc-reason').value = 'Confirm channel 1';
  await f.save(); assert.equal(f.writes.length, 1);
  assert.equal(f.writes[0].channel, 1);
  assert.match(f.confirmations.at(-1), /channel 1\?/);
});

test('a failed channel load cannot leave the old catalog editable', async () => {
  const f = fixture(); await f.load(); f.fail();
  await f.controller.refresh(); await f.save();
  assert.equal(f.writes.length, 0); assert.equal(f.node('npc-save').disabled, true);
});

for (const lang of ['en', 'pt-BR']) {
  test(`${lang}: pending persistence does not claim actor application`, async () => {
    const f = fixture(lang, 'saved_pending'); await f.load(); await f.save();
    assert.match(f.node('npc-editor-message').textContent, lang === 'en' ? /Waiting for channel application/ : /Aguardando aplicação/);
    assert.match(f.node('npc-editor-state').textContent, lang === 'en' ? /Application pending/ : /Aplicação pendente/);
  });
  test(`${lang}: acknowledgement confirms the applied version`, async () => {
    const f = fixture(lang); await f.load(); await f.save();
    assert.match(f.node('npc-editor-message').textContent, lang === 'en' ? /saved and applied/ : /salva e aplicada/);
  });
}

function makeTwoChannelCatalog(primaryChannel, primaryOverridden = true, peerOverridden = true) {
  const source = {
    name: 'Aki',
    gold: 100,
    skillBar: [10, 20, 30],
    vende: [{ itemId: 1001, price: 10 }, { itemId: 1002, price: 20 }],
  };
  const ch1Def = primaryOverridden
    ? { name: 'Aki', gold: 100, skillBar: [10, 20, 30], vende: [{ itemId: 1001, price: 10 }, { itemId: 1002, price: 20 }] }
    : structuredClone(source);
  const ch2Def = peerOverridden
    ? { name: 'Aki', gold: 500, skillBar: [10, 20, 30], vende: [{ itemId: 1001, price: 10 }, { itemId: 1002, price: 25 }, { itemId: 9001, price: 999 }] }
    : structuredClone(source);
  const byChannel = {
    1: {
      name: 'Aki', displayName: 'Aki', channel: 1, version: 1, appliedVersion: 1, active: true,
      overridden: primaryChannel === 1 ? primaryOverridden : peerOverridden,
      definition: primaryChannel === 1 ? ch1Def : ch2Def,
      source: structuredClone(source), updatedBy: '',
    },
    2: {
      name: 'Aki', displayName: 'Aki', channel: 2, version: 4, appliedVersion: 4, active: true,
      overridden: primaryChannel === 2 ? primaryOverridden : peerOverridden,
      definition: primaryChannel === 2 ? ch1Def : ch2Def,
      source: structuredClone(source), updatedBy: '',
    },
  };
  return { source, byChannel };
}

for (const lang of ['en', 'pt-BR']) {
  test(`L12 NPC ${lang}: reason validation rejects short, long, blank and control characters while retaining input`, async () => {
    const reasonPattern = lang === 'en' ? /3 to 200/ : /3 a 200/;
    for (const scope of ['channel', 'both']) {
      for (const primary of [1, 2]) {
        const f = fixture(lang);
        f.node('npc-channel').value = String(primary);
        f.node('npc-scope').value = scope;
        await f.load('Aki', '');
        for (const bad of ['', '   ', 'ab', 'a'.repeat(201), 'fix\x07stock', 'line1\nline2', 'tab\treason']) {
          f.node('npc-reason').value = bad;
          await f.save();
          assert.equal(f.writes.length, 0);
          assert.equal(f.confirmations.length, 0);
          assert.equal(f.node('npc-review').hidden, true);
          assert.equal(f.node('npc-reason').value, bad);
          assert.match(f.node('npc-reason-error').textContent, reasonPattern);
        }
      }
    }
  });

  test(`L12 NPC ${lang}: reason clears on target, scope, channel, refresh, reset and acknowledged storage`, async () => {
    const twoNPCs = async (npc, url) => {
      const channel = Number(new URL(url, 'https://fixture.test').searchParams.get('channel'));
      const version = channel === 2 ? 4 : 1;
      return {
        version: 1, available: true, channel,
        npcs: [
          { ...npc, name: 'Aki', displayName: 'Aki', channel, version, appliedVersion: version },
          { ...npc, name: 'Bia', displayName: 'Bia', channel, version: version + 1, appliedVersion: version + 1, definition: { name: 'Bia' }, source: { name: 'Bia' } },
        ],
      };
    };

    // Target change clears reason and review
    const fTarget = fixture(lang, 'ok', { get: twoNPCs });
    fTarget.node('npc-scope').value = 'both';
    await fTarget.load('Aki', 'Adjust Aki stock');
    await fTarget.save();
    assert.equal(fTarget.node('npc-review').hidden, false);
    fTarget.node('npc-select').value = 'Bia';
    fTarget.node('npc-select').handlers.change({ currentTarget: fTarget.node('npc-select') });
    assert.equal(fTarget.node('npc-reason').value, '');
    assert.equal(fTarget.node('npc-review').hidden, true);

    // Scope change clears reason (both directions) while declining dirty discard retains it
    const fScope = fixture(lang, 'ok', { get: twoNPCs });
    await fScope.load('Aki', 'Single channel edit');
    fScope.node('npc-scope').value = 'both';
    fScope.node('npc-scope').handlers.change();
    await flush();
    assert.equal(fScope.node('npc-reason').value, '');
    assert.equal(fScope.node('npc-review').hidden, true);
    fScope.node('npc-select').value = 'Aki';
    fScope.node('npc-select').handlers.change({ currentTarget: fScope.node('npc-select') });
    fScope.node('npc-reason').value = 'Shared edit reason';
    fScope.node('npc-scope').value = 'channel';
    fScope.node('npc-scope').handlers.change();
    await flush();
    assert.equal(fScope.node('npc-reason').value, '');

    const fDeclineScope = fixture(lang, 'ok', { get: twoNPCs, confirm: () => false });
    await fDeclineScope.load('Aki', 'Keep dirty reason');
    fDeclineScope.node('npc-definition').value = '{"name":"Aki","gold":7}';
    fDeclineScope.node('npc-scope').value = 'both';
    fDeclineScope.node('npc-scope').handlers.change();
    await flush();
    assert.equal(fDeclineScope.node('npc-scope').value, 'channel');
    assert.equal(fDeclineScope.node('npc-reason').value, 'Keep dirty reason');

    // Channel input change clears reason and review (both primary 1 -> 2 and 2 -> 1)
    for (const [from, to] of [['1', '2'], ['2', '1']]) {
      const fChan = fixture(lang, 'ok', { get: twoNPCs });
      fChan.node('npc-channel').value = from;
      fChan.node('npc-scope').value = 'both';
      await fChan.load('Aki', 'Channel edit');
      await fChan.save();
      assert.equal(fChan.node('npc-review').hidden, false);
      fChan.node('npc-channel').value = to;
      fChan.node('npc-channel').handlers.input();
      assert.equal(fChan.node('npc-reason').value, '');
      assert.equal(fChan.node('npc-review').hidden, true);
    }

    // Refresh clears reason and review
    const fRefresh = fixture(lang, 'ok', { get: twoNPCs });
    fRefresh.node('npc-scope').value = 'both';
    await fRefresh.load('Aki', 'Before refresh');
    await fRefresh.save();
    assert.equal(fRefresh.node('npc-review').hidden, false);
    fRefresh.node('npc-editor-refresh').handlers.click();
    await flush();
    assert.equal(fRefresh.node('npc-reason').value, '');
    assert.equal(fRefresh.node('npc-review').hidden, true);

    // Reset clears reason and review
    const fReset = fixture(lang, 'ok', { get: twoNPCs });
    fReset.node('npc-scope').value = 'both';
    await fReset.load('Aki', 'Before reset');
    await fReset.save();
    fReset.node('npc-review-check').checked = true;
    fReset.controller.reset();
    assert.equal(fReset.node('npc-reason').value, '');
    assert.equal(fReset.node('npc-review').hidden, true);
    assert.equal(fReset.node('npc-review-check').checked, false);

    // Acknowledged storage (ok and saved_pending) clears reason across both scopes and primaries 1 and 2
    for (const code of ['ok', 'saved_pending']) {
      for (const scope of ['channel', 'both']) {
        for (const primary of [1, 2]) {
          const fAck = fixture(lang, code);
          fAck.node('npc-channel').value = String(primary);
          fAck.node('npc-scope').value = scope;
          await fAck.load('Aki', 'Store new stock');
          if (scope === 'both') await fAck.reviewAndSave();
          else await fAck.save();
          assert.equal(fAck.writes.length, 1);
          assert.equal(fAck.writes[0].reason, 'Store new stock');
          assert.equal(fAck.node('npc-reason').value, '');
          assert.equal(fAck.node('npc-review').hidden, true);
          assert.equal(fAck.node('npc-review-check').checked, false);
          // Second submit without fresh reason is refused
          await fAck.save();
          assert.equal(fAck.writes.length, 1);
        }
      }
    }
  });
}

test('L12 NPC reason locks while submitting and stays retained on same-edit rejection', async () => {
  // Locked while submitting (both single-channel and shared, primary 1 and 2)
  for (const [scope, primary] of [['channel', 1], ['both', 2]]) {
    let resolvePut;
    const f = fixture('en', 'ok', { put: () => new Promise(done => { resolvePut = done; }) });
    f.node('npc-channel').value = String(primary);
    f.node('npc-scope').value = scope;
    await f.load('Aki', 'Locked while saving');
    if (scope === 'both') await f.reviewAndSave();
    else await f.save();
    assert.equal(f.writes.length, 1);
    assert.equal(f.node('npc-reason').disabled, true);
    assert.equal(f.node('npc-definition').disabled, true);
    assert.equal(f.node('npc-save').disabled, true);
    assert.equal(f.node('npc-restore').disabled, true);
    assert.equal(f.node('npc-review-check').disabled, true);
    assert.equal(f.node('npc-review-cancel').disabled, true);
    assert.equal(f.node('npc-channel').disabled, true);
    assert.equal(f.node('npc-scope').disabled, true);
    assert.equal(f.node('npc-select').disabled, true);
    assert.equal(f.node('npc-editor-refresh').disabled, true);
    assert.equal(f.node('npc-channel-load').disabled, true);
    // Programmatic events while busy cannot clear reason or review
    f.node('npc-channel').handlers.input();
    f.node('npc-scope').handlers.change();
    f.node('npc-select').handlers.change({ currentTarget: f.node('npc-select') });
    f.node('npc-review-cancel').handlers.click();
    assert.equal(f.node('npc-reason').value, 'Locked while saving');
    const views = [
      { ...f.npc, channel: 1, version: 2, appliedVersion: 2, overridden: true },
      { ...f.npc, channel: 2, version: 5, appliedVersion: 5, overridden: true },
    ];
    resolvePut({ code: 'ok', npc: views.find(v => v.channel === primary), npcs: views });
    await flush();
    assert.equal(f.node('npc-reason').disabled, false);
    assert.equal(f.node('npc-reason').value, '');
  }

  // Retained on same-edit rejections (parse error, server domain codes, thrown errors, declined confirm)
  const rejections = [
    { reply: { code: 'invalid_definition', invalidSlot: 4 }, match: /Invalid skill list position 4\./ },
    { reply: { code: 'invalid_command' }, match: /Invalid JSON or disallowed/ },
    { reply: { code: 'capability_required' }, match: /cannot edit NPCs/ },
    { reply: { code: 'unavailable' }, match: /PostgreSQL/ },
    { error: { code: 'control_busy' }, match: /server is busy/ },
    { error: new Error('network'), match: /Request failed/ },
  ];
  for (const scenario of rejections) {
    const f = fixture('en', 'ok', {
      put: async () => {
        if (scenario.error) throw scenario.error;
        return { ...scenario.reply, npc: f.npc };
      },
    });
    await f.load('Aki', 'Keep this reason');
    f.node('npc-definition').value = '{"name":"Aki","gold":42}';
    await f.save();
    assert.equal(f.writes.length, 1);
    assert.equal(f.node('npc-reason').value, 'Keep this reason');
    assert.equal(f.node('npc-definition').value, '{"name":"Aki","gold":42}');
    assert.equal(f.node('npc-reason').disabled, false);
    assert.match(f.node('npc-editor-message').textContent, scenario.match);
  }

  // Client-side JSON syntax error retains reason and allows fixing and retrying
  const fSyntax = fixture('en');
  await fSyntax.load('Aki', 'Fix gold price');
  fSyntax.node('npc-definition').value = '{broken';
  await fSyntax.save();
  assert.equal(fSyntax.writes.length, 0);
  assert.equal(fSyntax.node('npc-reason').value, 'Fix gold price');
  fSyntax.node('npc-definition').value = '{"name":"Aki","gold":55}';
  await fSyntax.save();
  assert.equal(fSyntax.writes.length, 1);
  assert.equal(fSyntax.writes[0].reason, 'Fix gold price');
  assert.equal(fSyntax.node('npc-reason').value, '');
});

test('L12 NPC delayed responses are ignored after reset without overwriting a new session', async () => {
  // Delayed PUT ok/saved_pending/stale_version/error after reset cannot touch a new session
  for (const outcome of ['ok', 'saved_pending', 'stale_version', 'reject']) {
    let settleFirst;
    let firstDone = false;
    const f = fixture('en', 'ok', {
      put: () => {
        if (!firstDone) {
          firstDone = true;
          return new Promise((resolve, reject) => { settleFirst = { resolve, reject }; });
        }
        return new Promise(() => {});
      },
    });
    f.node('npc-scope').value = 'both';
    await f.load('Aki', 'Old session reason');
    await f.reviewAndSave();
    assert.equal(f.writes.length, 1);
    f.controller.reset();
    assert.equal(f.node('npc-reason').value, '');
    assert.equal(f.node('npc-review').hidden, true);

    // Start a fresh session and type a new reason
    await f.load('Aki', 'New session reason');
    f.node('npc-definition').value = '{"name":"Aki","gold":99}';
    if (outcome === 'reject') {
      settleFirst.reject({ code: 'control_busy' });
    } else {
      const views = [
        { ...f.npc, channel: 1, version: 2, appliedVersion: outcome === 'ok' ? 2 : 1, overridden: true },
        { ...f.npc, channel: 2, version: 5, appliedVersion: outcome === 'ok' ? 5 : 4, overridden: true },
      ];
      settleFirst.resolve({ code: outcome, npc: views[0], npcs: views });
    }
    await flush();
    assert.equal(f.node('npc-reason').value, 'New session reason');
    assert.equal(f.node('npc-definition').value, '{"name":"Aki","gold":99}');
    assert.equal(f.node('npc-editor-message').textContent, '');
    assert.equal(f.node('npc-save').disabled, false);
  }

  // Delayed GET rejection after reset is ignored
  let rejectGet;
  const fGet = fixture('en', 'ok', {
    get: () => new Promise((_, reject) => { rejectGet = reject; }),
  });
  const loading = fGet.controller.refresh();
  fGet.controller.reset();
  rejectGet({ code: 'npc_unavailable' });
  await loading;
  await flush();
  assert.equal(fGet.node('npc-editor-message').textContent, '');
  assert.equal(fGet.node('npc-save').disabled, true);
});

for (const lang of ['en', 'pt-BR']) {
  for (const primary of [1, 2]) {
    test(`L12 NPC ${lang} primary ${primary}: shared save reviews per-channel arrays and peer-only stock before atomic write`, async () => {
      const { byChannel } = makeTwoChannelCatalog(primary, true, true);
      const peerChannel = primary === 1 ? 2 : 1;
      const f = fixture(lang, 'ok', {
        get: async (_npc, url) => {
          const channel = Number(new URL(url, 'https://fixture.test').searchParams.get('channel'));
          return { version: 1, available: true, channel, npcs: [structuredClone(byChannel[channel])] };
        },
      });
      f.node('npc-channel').value = String(primary);
      f.node('npc-scope').value = 'both';
      await f.load('Aki', 'Rebalance merchant stock');
      assert.equal(f.node('npc-review-title').textContent, lang === 'en' ? 'Changes by channel' : 'Alterações por canal');
      assert.equal(f.node('npc-review-label').textContent, lang === 'en' ? 'I reviewed the current and proposed values on both channels.' : 'Conferi os valores atuais e propostos nos dois canais.');
      assert.equal(f.node('npc-review-cancel').textContent, lang === 'en' ? 'Cancel' : 'Cancelar');

      // Reorder object properties and modify multiple array positions; omit peer-only stock index 2
      f.node('npc-definition').value = JSON.stringify({
        vende: [{ price: 10, itemId: 1005 }, { price: 30, itemId: 1002 }],
        skillBar: [10, 99, 30, 40],
        gold: 200,
        name: 'Aki',
      });
      await f.save();
      assert.equal(f.writes.length, 0);
      assert.equal(f.confirmations.length, 0);
      assert.equal(f.node('npc-review').hidden, false);
      assert.equal(f.node('npc-review-check').checked, false);
      assert.match(f.node('npc-editor-message').textContent, lang === 'en' ? /Review both channels/ : /Confira os dois canais/);

      const diff = f.node('npc-review-changes').textContent;
      const chWord = lang === 'en' ? 'Channel' : 'Canal';
      const onlyTag = lang === 'en' ? 'ONLY ON THIS CHANNEL' : 'SOMENTE NESTE CANAL';
      const primaryVersion = primary === 1 ? 1 : 4;
      const peerVersion = peerChannel === 1 ? 1 : 4;
      const [primarySection, peerSection] = diff.split('\n\n');
      assert.match(primarySection, new RegExp(`${chWord} ${primary} · v${primaryVersion}`));
      assert.match(primarySection, /\$?\["gold"\]  100 → 200/);
      assert.match(primarySection, /\["vende"\]\[0\]\["itemId"\]  1001 → 1005/);
      assert.match(primarySection, /\["vende"\]\[1\]\["price"\]  20 → 30/);
      assert.match(primarySection, /\["skillBar"\]\[1\]  20 → 99/);
      assert.match(primarySection, /\["skillBar"\]\[3\]  ∅ → 40/);
      assert.doesNotMatch(primarySection, /\["vende"\]\[0\]\["price"\]/);

      assert.match(peerSection, new RegExp(`${chWord} ${peerChannel} · v${peerVersion}`));
      assert.match(peerSection, /\["gold"\]  500 → 200/);
      assert.match(peerSection, /\["vende"\]\[0\]\["itemId"\]  1001 → 1005/);
      assert.match(peerSection, /\["vende"\]\[1\]\["price"\]  25 → 30/);
      assert.match(peerSection, new RegExp(`${onlyTag} · \\$\\["vende"\\]\\[2\\]\\["itemId"\\]  9001 → ∅`));
      assert.match(peerSection, new RegExp(`${onlyTag} · \\$\\["vende"\\]\\[2\\]\\["price"\\]  999 → ∅`));

      // Repeating save without explicit checkbox check still sends nothing
      await f.save();
      assert.equal(f.writes.length, 0);
      assert.equal(f.confirmations.length, 0);

      // Explicit confirmation allows atomic save preserving primary and target versions
      f.node('npc-review-check').checked = true;
      await f.save();
      assert.equal(f.confirmations.length, 1);
      assert.equal(f.writes.length, 1);
      assert.equal(f.writes[0].channel, primary);
      assert.equal(f.writes[0].expectedVersion, primaryVersion);
      assert.equal(f.writes[0].restoreSource, false);
      assert.equal(f.writes[0].reason, 'Rebalance merchant stock');
      assert.deepEqual(JSON.parse(JSON.stringify(f.writes[0].targets)), [
        { channel: 1, expectedVersion: 1 },
        { channel: 2, expectedVersion: 4 },
      ]);
      assert.equal(f.node('npc-reason').value, '');
      assert.equal(f.node('npc-review').hidden, true);
      assert.equal(f.node('npc-review-check').checked, false);
    });

    test(`L12 NPC ${lang} primary ${primary}: shared restore reviews per-channel source diffs including peer-only stock`, async () => {
      // Primary matches source (overridden: false); only peer is overridden with peer-only stock
      const { byChannel } = makeTwoChannelCatalog(primary, false, true);
      const peerChannel = primary === 1 ? 2 : 1;
      const primaryVersion = primary === 1 ? 1 : 4;
      const peerVersion = peerChannel === 1 ? 1 : 4;
      const f = fixture(lang, 'ok', {
        get: async (_npc, url) => {
          const channel = Number(new URL(url, 'https://fixture.test').searchParams.get('channel'));
          return { version: 1, available: true, channel, npcs: [structuredClone(byChannel[channel])] };
        },
      });
      f.node('npc-channel').value = String(primary);
      f.node('npc-scope').value = 'both';
      await f.load('Aki', 'Restore shared source');
      assert.equal(f.node('npc-restore').disabled, false);

      // Broken local JSON does not block shared restore review
      f.node('npc-definition').value = '{broken';
      await f.restore();
      assert.equal(f.writes.length, 0);
      assert.equal(f.confirmations.length, 0);
      assert.equal(f.node('npc-review').hidden, false);
      assert.equal(f.node('npc-review-check').checked, false);

      const diff = f.node('npc-review-changes').textContent;
      const chWord = lang === 'en' ? 'Channel' : 'Canal';
      const onlyTag = lang === 'en' ? 'ONLY ON THIS CHANNEL' : 'SOMENTE NESTE CANAL';
      const noChanges = lang === 'en' ? 'No changes' : 'Sem mudanças';
      const [primarySection, peerSection] = diff.split('\n\n');
      assert.match(primarySection, new RegExp(`${chWord} ${primary} · v${primaryVersion}`));
      assert.match(primarySection, new RegExp(noChanges));
      assert.match(peerSection, new RegExp(`${chWord} ${peerChannel} · v${peerVersion}`));
      assert.match(peerSection, new RegExp(`${onlyTag} · \\$\\["gold"\\]  500 → 100`));
      assert.match(peerSection, new RegExp(`${onlyTag} · \\$\\["vende"\\]\\[1\\]\\["price"\\]  25 → 20`));
      assert.match(peerSection, new RegExp(`${onlyTag} · \\$\\["vende"\\]\\[2\\]\\["itemId"\\]  9001 → ∅`));
      assert.match(peerSection, new RegExp(`${onlyTag} · \\$\\["vende"\\]\\[2\\]\\["price"\\]  999 → ∅`));

      f.node('npc-review-check').checked = true;
      await f.restore();
      assert.equal(f.writes.length, 1);
      assert.equal(f.writes[0].restoreSource, true);
      assert.equal('definition' in f.writes[0], false);
      assert.equal(f.writes[0].channel, primary);
      assert.equal(f.writes[0].expectedVersion, primaryVersion);
      assert.deepEqual(JSON.parse(JSON.stringify(f.writes[0].targets)), [
        { channel: 1, expectedVersion: 1 },
        { channel: 2, expectedVersion: 4 },
      ]);
      assert.equal(f.node('npc-reason').value, '');
      assert.equal(f.node('npc-review').hidden, true);
    });
  }
}

test('L12 NPC shared review invalidates on edits, action switch and version changes', async () => {
  const { byChannel } = makeTwoChannelCatalog(2, true, true);
  let putCount = 0;
  const f = fixture('en', 'ok', {
    get: async (_npc, url) => {
      const channel = Number(new URL(url, 'https://fixture.test').searchParams.get('channel'));
      return { version: 1, available: true, channel, npcs: [structuredClone(byChannel[channel])] };
    },
    put: async body => {
      putCount++;
      if (putCount === 1) {
        // Peer (channel 1) version advanced from 1 to 2 while primary (channel 2) stayed at 4
        const updatedCh1 = { ...structuredClone(byChannel[1]), version: 2, appliedVersion: 2 };
        const updatedCh2 = { ...structuredClone(byChannel[2]), version: 4, appliedVersion: 4 };
        return { code: 'stale_version', npc: updatedCh2, npcs: [updatedCh1, updatedCh2] };
      }
      const views = body.targets.map(t => ({
        ...structuredClone(byChannel[t.channel]),
        version: t.expectedVersion + 1,
        appliedVersion: t.expectedVersion + 1,
        overridden: true,
      }));
      return { code: 'ok', npc: views.find(v => v.channel === body.channel), npcs: views };
    },
  });
  f.node('npc-channel').value = '2';
  f.node('npc-scope').value = 'both';
  await f.load('Aki', 'First edit');

  // 1. Invalidate via editor input event
  f.node('npc-definition').value = JSON.stringify({ name: 'Aki', gold: 150, skillBar: [10, 20, 30], vende: [{ itemId: 1001, price: 10 }, { itemId: 1002, price: 20 }] });
  await f.save();
  f.node('npc-review-check').checked = true;
  f.node('npc-definition').value = JSON.stringify({ name: 'Aki', gold: 175, skillBar: [10, 20, 30], vende: [{ itemId: 1001, price: 10 }, { itemId: 1002, price: 20 }] });
  f.node('npc-definition').handlers.input();
  assert.equal(f.node('npc-review').hidden, true);
  assert.equal(f.node('npc-review-check').checked, false);
  await f.save();
  assert.equal(f.writes.length, 0);
  assert.match(f.node('npc-review-changes').textContent, /100 → 175/);

  // 2. Invalidate on direct value edit without input event
  f.node('npc-review-check').checked = true;
  f.node('npc-definition').value = JSON.stringify({ name: 'Aki', gold: 190, skillBar: [10, 20, 30], vende: [{ itemId: 1001, price: 10 }, { itemId: 1002, price: 20 }] });
  await f.save();
  assert.equal(f.writes.length, 0);
  assert.equal(f.node('npc-review-check').checked, false);
  assert.match(f.node('npc-review-changes').textContent, /100 → 190/);

  // 3. Invalidate when switching from save review to restore
  f.node('npc-review-check').checked = true;
  await f.restore();
  assert.equal(f.writes.length, 0);
  assert.equal(f.node('npc-review-check').checked, false);

  // 4. Invalidate on version change (stale_version) and carry updated peer version
  await f.reviewAndSave();
  assert.equal(f.writes.length, 1);
  assert.match(f.node('npc-editor-message').textContent, /Another staff member/);
  assert.equal(f.node('npc-review').hidden, true);
  assert.equal(f.node('npc-review-check').checked, false);
  assert.equal(f.node('npc-reason').value, 'First edit');
  f.node('npc-merge').handlers.click();
  f.node('npc-reason').value = 'Retry with updated peer version';
  await f.save();
  assert.equal(f.writes.length, 1);
  assert.match(f.node('npc-review-changes').textContent, /Channel 1 · v2/);
  assert.match(f.node('npc-review-changes').textContent, /Channel 2 · v4/);
  f.node('npc-review-check').checked = true;
  await f.save();
  assert.equal(f.writes.length, 2);
  assert.equal(f.writes[1].channel, 2);
  assert.equal(f.writes[1].expectedVersion, 4);
  assert.deepEqual(JSON.parse(JSON.stringify(f.writes[1].targets)), [
    { channel: 1, expectedVersion: 2 },
    { channel: 2, expectedVersion: 4 },
  ]);
});

test('L12 NPC shared review cancel and declined confirmation send nothing', async () => {
  for (const primary of [1, 2]) {
    const { byChannel } = makeTwoChannelCatalog(primary, true, true);
    let allowConfirm = false;
    const f = fixture('en', 'ok', {
      confirm: () => allowConfirm,
      get: async (_npc, url) => {
        const channel = Number(new URL(url, 'https://fixture.test').searchParams.get('channel'));
        return { version: 1, available: true, channel, npcs: [structuredClone(byChannel[channel])] };
      },
    });
    f.node('npc-channel').value = String(primary);
    f.node('npc-scope').value = 'both';
    await f.load('Aki', 'Cancel test reason');
    const edited = JSON.stringify({ name: 'Aki', gold: 333, skillBar: [10, 20, 30], vende: [{ itemId: 1001, price: 10 }] });
    f.node('npc-definition').value = edited;

    // Cancel from review panel on save sends nothing and resets review while keeping edits and reason
    await f.save();
    assert.equal(f.node('npc-review').hidden, false);
    f.node('npc-review-check').checked = true;
    f.node('npc-review-cancel').handlers.click();
    assert.equal(f.writes.length, 0);
    assert.equal(f.confirmations.length, 0);
    assert.equal(f.node('npc-review').hidden, true);
    assert.equal(f.node('npc-review-check').checked, false);
    assert.equal(f.node('npc-review-changes').textContent, '');
    assert.equal(f.node('npc-definition').value, edited);
    assert.equal(f.node('npc-reason').value, 'Cancel test reason');

    // Declining final confirmation on save sends nothing
    await f.reviewAndSave();
    assert.equal(f.confirmations.length, 1);
    assert.equal(f.writes.length, 0);
    assert.equal(f.node('npc-definition').value, edited);
    assert.equal(f.node('npc-reason').value, 'Cancel test reason');

    // Cancel from review panel and declined confirmation on restore both send nothing
    await f.restore();
    assert.equal(f.node('npc-review').hidden, false);
    f.node('npc-review-cancel').handlers.click();
    assert.equal(f.node('npc-review').hidden, true);
    assert.equal(f.writes.length, 0);
    await f.reviewAndRestore();
    assert.equal(f.confirmations.length, 2);
    assert.equal(f.writes.length, 0);
  }
});

test('L12 NPC single-channel primary 1 and 2 preserve version checks without shared review', async () => {
  for (const lang of ['en', 'pt-BR']) {
    for (const primary of [1, 2]) {
      const f = fixture(lang);
      f.node('npc-channel').value = String(primary);
      await f.load('Aki', 'Single channel update');
      await f.save();
      assert.equal(f.node('npc-review').hidden, true);
      assert.equal(f.writes.length, 1);
      assert.equal(f.writes[0].channel, primary);
      assert.equal(f.writes[0].expectedVersion, primary === 1 ? 1 : 4);
      assert.equal('targets' in f.writes[0], false);
      assert.equal(f.writes[0].reason, 'Single channel update');
      assert.equal(f.node('npc-reason').value, '');

      f.node('npc-reason').value = 'Single channel restore';
      await f.restore();
      assert.equal(f.node('npc-review').hidden, true);
      assert.equal(f.writes.length, 2);
      assert.equal(f.writes[1].restoreSource, true);
      assert.equal(f.writes[1].channel, primary);
      assert.equal(f.writes[1].expectedVersion, primary === 1 ? 2 : 5);
      assert.equal('targets' in f.writes[1], false);
      assert.equal(f.node('npc-reason').value, '');
    }
  }
});

for (const lang of ['en', 'pt-BR']) {
  test('L20 conflict review and selector ' + lang, async () => {
    const f = fixture(lang, 'ok', { put: async body => {
      const stale = f.writes.length === 1;
      const label = stale ? 'Current' : body.restoreSource ? 'Aki' : 'Merged';
      const npc = { ...f.npc, version: body.expectedVersion + 1, displayName: label,
        definition: { name: 'Aki', label }, overridden: !body.restoreSource };
      return { code: stale ? 'stale_version' : 'saved_pending', npc };
    } });
    await f.load();
    const draft = '{"name":"Aki","label":"Mine"}  ';
    const editor = f.node('npc-definition'), select = f.node('npc-select');
    editor.value = draft;
    await f.save();
    assert.equal(editor.value, draft);
    assert.equal(f.node('npc-reason').value, 'Update stock');
    assert.match(f.node('npc-current').textContent, /Current/);
    assert.equal(select.options[1].text, 'Current · Aki');
    assert.equal(f.node('npc-save').disabled, true);
    await f.save(); await f.restore();
    assert.equal(f.writes.length, 1);
    editor.value = draft.replace('Mine', 'Merged');
    f.node('npc-merge').handlers.click();
    await f.save();
    assert.equal(f.writes[1].expectedVersion, 2);
    for (const label of ['Merged', 'Aki']) {
      if (label === 'Aki') { f.node('npc-reason').value = 'Restore source'; await f.restore(); }
      assert.equal(select.value, 'Aki');
      assert.equal(select.options[1].text, label + ' · Aki');
      assert.equal(JSON.parse(editor.value).label, label);
      assert.match(f.node('npc-editor-state').textContent, lang === 'en' ? /Application pending/ : /Aplicação pendente/);
    }
  });
  test('L20 unknown peer and conflict cleanup ' + lang, async () => {
    for (const reset of [true, false]) {
      const f = fixture(lang, 'ok', { put: async () => {
        const npc = { ...f.npc, version: 3, definition: { label: 'Primary' } };
        return { code: 'stale_version', npc, npcs: [npc, { ...npc, channel: 2, version: 6,
          appliedVersion: 0, applicationUnknown: true, definition: { label: 'Peer' } }] };
      } });
      f.node('npc-scope').value = 'both';
      await f.load();
      f.node('npc-definition').value = '{"label":"unsaved"}';
      await f.reviewAndSave();
      assert.match(f.node('npc-current').textContent, /Primary[\s\S]*Peer/);
      assert.match(f.node('npc-target-state').textContent, lang === 'en' ? /Application unknown/ : /Aplicação desconhecida/);
      assert.doesNotMatch(f.node('npc-target-state').textContent, /v0/);
      if (reset) f.controller.reset(); else f.node('npc-discard').handlers.click();
      assert.equal(f.node('npc-current').textContent, '');
      assert.equal(f.node('npc-reason').value, '');
      assert.equal(f.node('npc-definition').value, reset ? '' : JSON.stringify({ label: 'Primary' }, null, 2));
      assert.equal(f.writes.length, 1);
    }
  });
  test('L20 Unicode reason at submission ' + lang, async () => {
    for (const action of ['restore', 'save']) {
      const f = fixture(lang);
      f.npc.overridden = true;
      await f.load();
      for (const reason of ['😀é', 'ok\u0080x', '😀'.repeat(201), '\u0085 \u0085', 'ab\ud800']) {
        f.node('npc-reason').value = reason;
        await f[action]();
        assert.match(f.node('npc-reason-error').textContent, /3 (to|a) 200/);
      }
      assert.equal(f.writes.length + f.confirmations.length, 0);
      for (const reason of ['á😀é', '😀'.repeat(200)]) {
        f.node('npc-reason').value = '\u0085' + reason + '\u3000';
        await f[action]();
        assert.equal(f.writes.at(-1).reason, reason);
      }
    }
  });
}

test('L20 stock row selection respects nested data and original draft', async () => {
  for (const lang of ['en', 'pt-BR']) {
    for (const slot of [1, 3, 64]) {
      const f = fixture(lang, 'ok', { put: async () => ({ code: 'invalid_definition', invalidStockSlot: slot }) });
      await f.load();
      const editor = f.node('npc-definition');
      const item = '{"index":65000,"eff":[1,2,3],"note":"],\\""}';
      const draft = '{"extra":{"vende":[0]},"vende":[\n  ' + Array(64).fill(item).join(',\n  ') + '\n]}';
      editor.value = draft;
      let selection;
      editor.focus = () => assert.equal(editor.disabled, false);
      editor.setSelectionRange = (a,b) => { selection = [a,b]; };
      await f.save();
      const start = draft.indexOf(item) + (slot - 1) * (item.length + 4);
      assert.deepEqual(selection, [start, start + item.length]);
      assert.equal(editor.value, draft);
      assert.equal(f.node('npc-editor-message').textContent,
        (lang === 'en' ? 'Invalid stock item at position ' : 'Item inválido na posição ') + slot + ' (vende[' + (slot - 1) + ']).');
    }
  }
});
