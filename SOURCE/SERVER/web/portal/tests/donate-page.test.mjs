import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { runLocalizedModule } from './portal-locale-fixture.mjs';
import test from 'node:test';
import ts from 'typescript';

const read = path => readFileSync(new URL(path, import.meta.url), 'utf8');
const compile = source => ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
}).outputText;
const compiled = compile(read('../src/lib/donate-page.ts'));
const page = read('../src/pages/donate.astro');
const flush = async () => { for (let step = 0; step < 5; step++) await new Promise(resolve => setImmediate(resolve)); };
const id = '0f8fad5b-d9cb-469f-a165-70867728950e', other = '7c9e6679-7425-40de-944b-e07fc1f90ae7';
const checkout = 'https://checkout.stripe.com/c/pay/cs_test_1';
const shop = { version: 1, test: false, currency: 'brl', packages: [{ id: 'd1000', donate: 1000, amount: 1050 }] };
const order = (state, extra = {}) => ({ id, package: 'd1000', state, donate: 1000, reversedDonate: 0, amount: 1050, currency: 'brl',
  checkoutUrl: state === 'open' ? checkout : '', createdAt: '2026-12-23T12:00:00Z', ...extra });
const requested = order('requested', { donate: 0, amount: 0, currency: '' });
const list = (...orders) => [200, { version: 1, orders }];

class Element {
  children = []; handlers = {}; dataset = {}; attributes = {}; hidden = false; disabled = false; text = '';
  constructor(tag = 'div', focus = () => {}) { this.tag = tag; this.focus = () => focus(this); }
  get textContent() { return this.text + this.children.map(child => typeof child === 'string' ? child : child.textContent).join(''); }
  set textContent(value) { this.children = []; this.text = value; }
  append(...children) { this.children.push(...children); }
  replaceChildren(...children) { this.text = ''; this.children = children; }
  addEventListener(name, handler) { this.handlers[name] = handler; }
  setAttribute(name, value) { this.attributes[name] = value; }
  all(tag) { return this.children.flatMap(child => typeof child === 'string' ? [] : [...(child.tag === tag ? [child] : []), ...child.all(tag)]); }
}
async function fixture({ lang = 'en', search = '', packages = [200, shop], signedIn = true, orders = [list()], create = [201, { version: 1, order: requested }] } = {}) {
  const f = { posts: [], reads: 0, assigned: [], focused: undefined, orders, create, now: 0, timers: [], events: {} };
  const elements = new Map(), focus = node => { f.focused = node; };
  f.el = name => {
    if (!elements.has(name)) {
      assert.ok(page.includes(`id="donate-${name}"`), name);
      elements.set(name, Object.assign(new Element('div', focus), { hidden: new RegExp(`id="donate-${name}"[^>]*\\shidden`).test(page) }));
    }
    return elements.get(name);
  };
  const answer = value => {
    if (value instanceof Error) throw value;
    return { status: value[0], json: async () => { if (value[1] === undefined) throw new SyntaxError('invalid'); return structuredClone(value[1]); } };
  };
  const context = { exports: {}, URL, URLSearchParams, Intl, AbortSignal, performance: { now: () => f.now },
    require: spec => { assert.equal(spec, './account-sessions'); return { displayTime: value => value }; },
    setTimeout: (run, time) => { f.timers.push({ run, time }); },
    location: { search, assign: url => { f.assigned.push(url); }, reload() { f.reloaded = true; } },
    window: { addEventListener(name, handler) { f.events[name] = handler; } },
    document: { documentElement: { lang }, createElement: tag => new Element(tag, focus) },
    fetch: async (path, options) => {
      if (path === '/api/payment/v1/packages') return answer(packages);
      if (path === '/api/player/v1/session') return answer(signedIn instanceof Error ? signedIn : [200, { version: 1, authenticated: signedIn, username: signedIn ? 'Hero' : '', csrf: 'csrf-1' }]);
      assert.equal(path, '/api/player/v1/orders');
      if (options.method === 'POST') { f.posts.push({ headers: options.headers, body: JSON.parse(options.body) }); return answer(f.create); }
      f.reads++;
      return answer(f.orders.length > 1 ? f.orders.shift() : f.orders[0]);
    } };
  runLocalizedModule(compiled, context);
  f.exports = context.exports;
  f.text = name => f.el(name).textContent;
  f.tick = async () => { const timer = f.timers.shift(); assert.ok(timer, 'no timer'); f.now += timer.time; timer.run(); await flush(); return timer.time; };
  f.buyButton = () => f.el('packages').all('button')[0];
  f.pay = async () => { f.buyButton().handlers.click(); void f.el('pay').handlers.click(); await flush(); };
  void context.exports.mountDonate({ querySelector: selector => f.el(selector.replace('#donate-', '')) });
  await flush();
  return f;
}

test('unavailable payments show no purchase control', async () => {
  for (const packages of [[503, { version: 1, error: 'off' }], [404, undefined], [200, undefined], [204, shop], [200, { ...shop, version: 2 }],
    [200, { ...shop, packages: [] }], [200, { version: 1 }], [200, { ...shop, packages: [{ id: 'x', donate: 10, amount: 0 }] }], new TypeError('offline')]) {
    const f = await fixture({ packages, orders: [list(order('open'))] });
    assert.equal(f.text('status'), 'Payments are not available now'); assert.equal(f.el('shop').hidden, true);
    assert.equal(f.buyButton(), undefined); assert.equal(f.el('confirm').hidden, true);
    assert.equal(f.el('orders').children.length, 1); assert.equal(f.el('orders').all('a').length, 0);
  }
});
test('a visitor sees the packages and the account link but no buy button', async () => {
  const f = await fixture({ signedIn: false });
  assert.deepEqual(f.el('packages').children[0].children.map(cell => cell.textContent), ['1,000', 'R$10.50', '']);
  assert.equal(f.buyButton(), undefined); assert.equal(f.el('login').hidden, false); assert.equal(f.el('history').hidden, true);
  assert.equal(f.reads, 0); assert.equal(f.el('test').hidden, true);
  assert.match(page, /id="donate-login"[^>]*><a href=\{href\("\/player\/"\)\}/);
  const offline = await fixture({ signedIn: new TypeError('offline') });
  assert.match(offline.text('status'), /^Connection unavailable/); assert.equal(offline.buyButton(), undefined);
});
test('a purchase needs a confirmation, sends one order and opens the verified checkout', async () => {
  const f = await fixture({ packages: [200, { ...shop, test: true }], orders: [list(), list(requested), list(order('open'))] });
  assert.equal(f.el('test').hidden, false); assert.equal(f.buyButton().attributes['aria-label'], 'Donate and receive 1,000 Donate');
  f.buyButton().handlers.click();
  assert.equal(f.el('confirm').hidden, false); assert.equal(f.focused, f.el('confirm-title')); assert.equal(f.posts.length, 0);
  assert.deepEqual(['account', 'amount', 'price'].map(name => f.text(`confirm-${name}`)), ['Hero', '1,000', 'R$10.50']);
  f.el('cancel').handlers.click(); assert.equal(f.el('confirm').hidden, true); assert.equal(f.focused, f.buyButton());
  await f.pay(); void f.el('pay').handlers.click(); f.buyButton().handlers.click(); await flush();
  assert.equal(f.posts.length, 1); assert.equal(f.posts[0].headers['X-CSRF-Token'], 'csrf-1');
  assert.deepEqual(f.posts[0].body, { package: 'd1000', locale: 'en' });
  assert.equal(f.buyButton().disabled, true); assert.equal(f.el('pay').disabled, true); assert.deepEqual(f.assigned, []);
  assert.equal(await f.tick(), 2000); assert.deepEqual(f.assigned, [checkout]); assert.equal(f.timers.length, 0);
  f.events.pageshow({ persisted: true }); assert.equal(f.reloaded, true);
});
test('a refused order or an order that stays in preparation gives control back', async () => {
  for (const [status, expected] of [[422, /package is not available/], [429, /Donation limit reached/], [409, /is banned/], [403, /^Session expired/], [415, /was refused/]]) {
    const f = await fixture({ create: [status, { error: 'refused' }] }); await f.pay();
    assert.match(f.text('status'), expected); assert.equal(f.el('status').dataset.error, 'true');
    assert.equal(f.reads, 1); assert.equal(f.buyButton().disabled, false); assert.equal(f.focused, f.buyButton());
  }
  const ended = await fixture({ create: [401, { error: 'ended' }] }); await ended.pay();
  assert.match(ended.text('status'), /session ended/); assert.equal(ended.buyButton(), undefined); assert.equal(ended.el('login').hidden, false);
  const slow = await fixture({ orders: [list(requested)] }); await slow.pay();
  while (slow.timers.length) await slow.tick();
  assert.equal(slow.now, 60000); assert.match(slow.text('status'), /still being prepared/); assert.equal(slow.buyButton().disabled, false);
  const failed = await fixture({ orders: [list(), list(order('failed'))] }); await failed.pay();
  assert.match(failed.text('status'), /was refused/); assert.deepEqual(failed.assigned, []);
});
test('a lost answer never sends a second order and shows the order list', async () => {
  for (const create of [new TypeError('lost'), [502, undefined], [201, undefined], [200, { version: 1, order: requested }]]) {
    const f = await fixture({ create, orders: [list(), list(order('open'))] }); await f.pay();
    assert.equal(f.posts.length, 1); assert.equal(f.timers.length, 0); assert.deepEqual(f.assigned, []);
    assert.match(f.text('status'), /not confirmed\. Check your donations/); assert.equal(f.el('orders').all('a')[0].href, checkout);
    assert.equal(f.buyButton().disabled, false);
  }
  const f = await fixture({ create: new TypeError('lost'), orders: [list(), new TypeError('offline'), list(order('open'))] }); await f.pay();
  assert.match(f.text('status'), /Refresh your donations/); assert.equal(f.buyButton().disabled, true); assert.equal(f.focused, f.el('refresh'));
  f.el('refresh').handlers.click(); await flush(); assert.equal(f.buyButton().disabled, false); assert.equal(f.posts.length, 1);
});
test('only the exact HTTPS checkout host opens, and a changed package stops the purchase', async () => {
  for (const checkoutUrl of ['http://checkout.stripe.com/pay', 'https://checkout.stripe.com.evil.test/', 'https://evil.test/checkout.stripe.com', 'https://checkout.stripe.com:8443/',
    'https://checkout.stripe.com@evil.test/', 'javascript:alert(1)', '']) {
    const f = await fixture({ orders: [list(), list(order('open', { checkoutUrl }))] }); await f.pay();
    assert.deepEqual(f.assigned, [], checkoutUrl); assert.match(f.text('status'), /address is not valid/); assert.equal(f.el('orders').all('a').length, 0);
  }
  const f = await fixture({ orders: [list(), list(order('open', { amount: 9900 }))] }); await f.pay();
  assert.deepEqual(f.assigned, []); assert.match(f.text('status'), /package changed/);
});
test('the return page shows the state of the order and never claims a payment', async () => {
  const f = await fixture({ search: `?order=${id.toUpperCase()}`, orders: [list(order('open')), new TypeError('offline'), list(order('paid'))] });
  assert.equal(f.el('return').hidden, false); assert.match(f.text('return-status'), /not confirmed yet/);
  assert.equal(await f.tick(), 3000); assert.match(f.text('return-status'), /not confirmed yet/); assert.match(f.text('orders-status'), /unavailable/);
  await f.tick(); assert.match(f.text('return-status'), /^Payment confirmed\. Thank you for your support! The Donate arrives when your character is in the game/); assert.equal(f.timers.length, 0);
  for (const [state, expected] of [['expired', /without a payment/], ['failed', /refused/], ['review', /Contact the staff/], ['other', /unknown/]]) {
    assert.match((await fixture({ search: `?order=${id}`, orders: [list(order(state))] })).text('return-status'), expected);
  }
  const reversed = await fixture({ search: `?order=${id}`, orders: [list(order('paid', { reversedDonate: 1000 }))] });
  assert.equal(reversed.text('return-status'), 'Paid. 1,000 Donate of this donation was reversed.');
  assert.match((await fixture({ search: `?order=${other}`, orders: [list(order('paid'))] })).text('return-status'), /not in the recent donations of the account Hero/);
  const invalid = await fixture({ search: '?order=%3Cimg%3E' });
  assert.match(invalid.text('return-status'), /not valid/); assert.equal(invalid.reads, 1); assert.equal(invalid.timers.length, 0);
  assert.match((await fixture({ search: `?order=${id}`, signedIn: false })).text('return-status'), /^Sign in/);
  const late = await fixture({ search: `?order=${id}`, orders: [list(order('open'))] });
  while (late.timers.length) await late.tick();
  assert.equal(late.now, 120000); assert.match(late.text('return-status'), /not confirmed yet\. Refresh/);
});
test('the history shows amounts, reversals and a continue link, and keeps unchanged elements', async () => {
  const f = await fixture({ orders: [list(order('open'), order('paid', { id: other, reversedDonate: 250 }), requested)] });
  const rows = f.el('orders').children;
  assert.deepEqual(rows.map(row => row.children.map(cell => cell.textContent)), [
    ['2026-12-23T12:00:00Z', '1,000', 'R$10.50', 'Waiting for payment · Continue to payment'],
    ['2026-12-23T12:00:00Z', '1,000 · Reversed: 250', 'R$10.50', 'Paid'], ['2026-12-23T12:00:00Z', '—', '—', 'Preparing']]);
  f.el('refresh').handlers.click(); await flush(); assert.equal(f.el('orders').children, rows);
  assert.equal(f.exports.price(500, 'jpy'), '¥500');
});
test('every phrase has a Portuguese translation and Portuguese orders use the pt locale', async () => {
  const phrases = { exports: {} };
  new Function('exports', compile(read('../src/lib/portal-pt.ts')))(phrases.exports);
  const source = read('../src/lib/donate-page.ts');
  const used = [...(page + source).matchAll(/\bt\("([^"]+)"/g)].map(match => match[1]);
  assert.ok(used.length > 50);
  for (const phrase of [...used, 'Support the server']) assert.ok(Object.hasOwn(phrases.exports.default, phrase), phrase);
  assert.equal(/\bt\((?!")/.test(source), false); assert.equal(source.includes('innerHTML'), false);
  assert.match(read('../src/layouts/Public.astro'), /\['\/donate\/', 'Donate'\]/); assert.match(read('../src/pages/player.astro'), /href\("\/donate\/"\)/);
  const f = await fixture({ lang: 'pt-BR', orders: [list(), list(order('open'))] });
  assert.equal(f.el('packages').children[0].children[1].textContent.replace(/\s/g, ' '), 'R$ 10,50'); await f.pay();
  assert.deepEqual(f.posts[0].body, { package: 'd1000', locale: 'pt' }); assert.match(f.text('status'), /^Abrindo a página/); assert.deepEqual(f.assigned, [checkout]);
  assert.equal((await fixture({ lang: 'pt-BR', packages: [503, {}] })).text('status'), 'Os pagamentos não estão disponíveis agora');
});
