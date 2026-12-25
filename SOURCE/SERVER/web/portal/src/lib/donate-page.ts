import { displayTime } from './account-sessions';
import { activePortalLocale } from './portal-locale';

const { t, lang, numberLocale } = activePortalLocale();
type Session = { authenticated: boolean; username: string; csrf: string };
type Package = { id: string; donate: number; amount: number };
type Shop = { test: boolean; currency: string; packages: Package[] };
type Order = Package & { state: string; reversedDonate: number; currency: string; checkoutUrl: string; createdAt: string };

const states: Record<string, { label: string; message: string }> = {
  requested: { label: t("Preparing"), message: t("Your donation is being prepared.") },
  open: { label: t("Waiting for payment"), message: t("The payment is not confirmed yet. This page checks again automatically.") },
  paid: { label: t("Paid"), message: t("Payment confirmed. Thank you for your support! The Donate arrives when your character is in the game.") },
  expired: { label: t("Expired"), message: t("This donation ended without a payment. Start a new donation to try again.") },
  failed: { label: t("Failed"), message: t("This donation was refused. Start a new donation to try again.") },
  review: { label: t("In review"), message: t("This donation needs a review. Contact the staff.") },
};
const unknown = { label: t("Unknown"), message: t("The state of this donation is unknown. Contact the staff.") };
const orderState = (order: Order) => Object.hasOwn(states, order.state) ? states[order.state] : unknown;
const pending = (order: Order) => order.state === 'requested' || order.state === 'open';
const uuid = /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i;
const currencyCode = /^[a-z]{3}$/i;
const quantity = (value: number) => value.toLocaleString(numberLocale);
const wait = (time: number) => new Promise<void>(resolve => { setTimeout(resolve, time); });

class RequestError extends Error {
  constructor(readonly status?: number) { super('Request failed'); }
}
async function request<T>(path: string, csrf?: string, body?: Record<string, string>): Promise<T> {
  const response = await fetch(path, {
    method: body ? 'POST' : 'GET', credentials: 'same-origin', cache: 'no-store',
    headers: body ? { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf ?? '' } : {},
    body: body ? JSON.stringify(body) : undefined, signal: AbortSignal.timeout(8000),
  });
  if (response.status !== (body ? 201 : 200)) throw new RequestError(response.status);
  const data = await response.json();
  if (data?.version !== 1) throw new RequestError();
  return data as T;
}
async function loadShop(): Promise<Shop | undefined> {
  try {
    const shop = await request<Shop>('/api/payment/v1/packages');
    const positive = (value: number) => Number.isSafeInteger(value) && value > 0;
    return typeof shop.test === 'boolean' && currencyCode.test(shop.currency) && shop.packages.length > 0
      && shop.packages.every(item => typeof item.id === 'string' && item.id && positive(item.donate) && positive(item.amount)) ? shop : undefined;
  } catch { return undefined; }
}
// The amount uses the smallest unit of the currency.
export function price(amount: number, currency: string): string {
  if (!currencyCode.test(currency)) return '—';
  const format = new Intl.NumberFormat(numberLocale, { style: 'currency', currency });
  return format.format(amount / 10 ** (format.resolvedOptions().maximumFractionDigits ?? 2));
}
export function checkoutAddress(value: string): string | undefined {
  try {
    const url = new URL(value);
    return url.protocol === 'https:' && url.host === 'checkout.stripe.com' ? url.href : undefined;
  } catch { return undefined; }
}

export async function mountDonate(root: HTMLElement) {
  const find = <T extends HTMLElement = HTMLElement>(id: string) => root.querySelector<T>(`#donate-${id}`)!;
  const pay = find<HTMLButtonElement>('pay'), cancel = find<HTMLButtonElement>('cancel'), refresh = find<HTMLButtonElement>('refresh');
  const returned = new URLSearchParams(location.search).get('order');
  let shop: Shop | undefined, session: Session | undefined, buyButtons: HTMLButtonElement[] = [];
  let selected: { item: Package; button: HTMLButtonElement } | undefined;
  let busy = false, unconfirmed = false, late = false, reading = 0, watching = 0, rendered = '';

  function report(id: string, text: string, error = false) {
    const node = find(id);
    if (node.textContent !== text) node.textContent = text;
    node.dataset.error = String(error);
  }
  function update() {
    for (const button of [...buyButtons, pay]) button.disabled = busy || unconfirmed;
    cancel.disabled = busy;
  }
  function row(...values: (string | Node)[]) {
    const line = document.createElement('tr');
    for (const value of values) { const cell = document.createElement('td'); cell.append(value); line.append(cell); }
    return line;
  }
  function render() {
    find('test').hidden = !shop?.test;
    find('shop').hidden = !shop;
    find('login').hidden = !!session;
    find('history').hidden = !session;
    if (!session) find('confirm').hidden = true;
    buyButtons = [];
    find('packages').replaceChildren(...(shop?.packages ?? []).map(item => {
      if (!session) return row(quantity(item.donate), price(item.amount, shop!.currency), '');
      const button = document.createElement('button');
      button.type = 'button'; button.className = 'button'; button.textContent = t("Support");
      button.setAttribute('aria-label', t("Donate and receive {amount} Donate", { amount: quantity(item.donate) }));
      button.addEventListener('click', () => select(item, button));
      buyButtons.push(button);
      return row(quantity(item.donate), price(item.amount, shop!.currency), button);
    }));
    update();
  }
  function renderOrders(orders: Order[]) {
    // An unchanged list keeps its elements, so a poll does not move the keyboard focus.
    const content = JSON.stringify(orders);
    if (content === rendered) return;
    rendered = content;
    find('orders').replaceChildren(...orders.map(order => {
      const state = document.createElement('div'), donate = document.createElement('div');
      state.append(orderState(order).label);
      const address = shop && order.state === 'open' ? checkoutAddress(order.checkoutUrl) : undefined;
      if (address) {
        const link = document.createElement('a');
        link.href = address; link.textContent = t("Continue to payment");
        state.append(' · ', link);
      }
      donate.append(order.currency ? quantity(order.donate) : '—');
      if (order.reversedDonate) donate.append(' · ', t("Reversed: {amount}", { amount: quantity(order.reversedDonate) }));
      return row(displayTime(order.createdAt), donate, price(order.amount, order.currency), state);
    }));
  }
  function renderReturn(orders: Order[]) {
    if (!returned || !uuid.test(returned)) return;
    const order = orders.find(item => item.id === returned.toLowerCase());
    if (!order) report('return-status', t("This donation is not in the recent donations of the account {account}.", { account: session!.username }), true);
    else if (order.state === 'paid' && order.reversedDonate) report('return-status', t("Paid. {amount} Donate of this donation was reversed.", { amount: quantity(order.reversedDonate) }));
    else if (late && pending(order)) report('return-status', t("The payment is not confirmed yet. Refresh your donations in some minutes."));
    else report('return-status', orderState(order).message, !pending(order) && order.state !== 'paid');
  }
  function endSession() {
    session = undefined; rendered = ''; find('orders').replaceChildren();
    render();
    report('status', t("Your website session ended. Sign in again."), true);
    if (returned) report('return-status', t("Sign in to see this donation."), true);
  }
  async function loadOrders(): Promise<Order[] | undefined> {
    const current = ++reading;
    try {
      const { orders } = await request<{ orders: Order[] }>('/api/player/v1/orders');
      if (!Array.isArray(orders)) throw new RequestError();
      if (current !== reading || !session) return undefined;
      renderOrders(orders); renderReturn(orders);
      report('orders-status', orders.length ? '' : t("No donations yet."));
      unconfirmed = false; update();
      return orders;
    } catch (error) {
      if (current !== reading || !session) return undefined;
      if ((error as RequestError).status === 401) endSession();
      else report('orders-status', t("Your donations are unavailable now. Try Refresh."), true);
      return undefined;
    }
  }
  // Result: true when done, false at the time limit, undefined after a newer watch or the end of the session.
  async function watch(every: number, limit: number, done: (orders: Order[]) => boolean): Promise<boolean | undefined> {
    const current = ++watching, end = performance.now() + limit;
    for (;;) {
      const orders = await loadOrders();
      if (current !== watching || !session) return undefined;
      if (orders && done(orders)) return true;
      if (performance.now() + every > end) return false;
      await wait(every);
      if (current !== watching || !session) return undefined;
    }
  }
  function select(item: Package, button: HTMLButtonElement) {
    if (busy || unconfirmed || !session || !shop) return;
    selected = { item, button };
    find('confirm-account').textContent = session.username;
    find('confirm-amount').textContent = quantity(item.donate);
    find('confirm-price').textContent = price(item.amount, shop.currency);
    report('status', '');
    find('confirm').hidden = false;
    find('confirm-title').focus();
  }
  function closeConfirm() {
    find('confirm').hidden = true;
    if (session && selected) (selected.button.disabled ? refresh : selected.button).focus();
    selected = undefined;
  }
  // Result: true when the browser leaves this page.
  async function buy(item: Package, currency: string, csrf: string): Promise<boolean> {
    let order: Order;
    try {
      order = (await request<{ order: Order }>('/api/player/v1/orders', csrf, { package: item.id, locale: lang === 'pt-BR' ? 'pt' : 'en' })).order;
      if (!uuid.test(order?.id)) throw new RequestError();
    } catch (error) {
      const status = (error as RequestError).status ?? 0;
      if (status === 401) endSession();
      else if (status === 403) report('status', t("Session expired; reload this page"), true);
      else if (status === 409) report('status', t("This account is banned and cannot donate. Contact the staff."), true);
      else if (status === 422) report('status', t("This package is not available now. Reload this page."), true);
      else if (status === 429) report('status', t("Donation limit reached. Use an open donation below, or try again later."), true);
      else if (status >= 400 && status < 500) report('status', t("The donation was refused. Try again later."), true);
      else {
        // The order can exist without an answer. Never send it again automatically.
        unconfirmed = true;
        const orders = await loadOrders();
        if (session) report('status', orders ? t("The donation was not confirmed. Check your donations below before you try again.")
          : t("The donation was not confirmed. Refresh your donations before you try again."), true);
      }
      return false;
    }
    const done = await watch(2000, 60000, orders => {
      order = orders.find(found => found.id === order.id) ?? order;
      return order.state !== 'requested';
    });
    if (done === undefined) return false;
    if (!done) report('status', t("Your donation is still being prepared. Refresh your donations in a moment."), true);
    else if (order.state !== 'open') report('status', orderState(order).message, order.state !== 'paid');
    else {
      const address = checkoutAddress(order.checkoutUrl);
      if (!address) report('status', t("The payment address is not valid. Do not pay, and contact the staff."), true);
      else if (order.donate !== item.donate || order.amount !== item.amount || order.currency.toLowerCase() !== currency.toLowerCase()) {
        report('status', t("The package changed. Check the new donation below before you pay."), true);
      } else {
        report('status', t("Opening the payment page…"));
        location.assign(address);
        return true;
      }
    }
    return false;
  }

  pay.addEventListener('click', async () => {
    if (busy || unconfirmed || !selected || !session || !shop) return;
    // The purchase replaces the automatic check of a returned order.
    busy = late = true; update();
    report('status', t("Creating your donation…"));
    if (await buy(selected.item, shop.currency, session.csrf)) return;
    busy = false; update();
    closeConfirm();
  });
  cancel.addEventListener('click', () => { if (!busy) closeConfirm(); });
  refresh.addEventListener('click', () => { void loadOrders(); });
  // The browser can restore this page with a finished purchase after the Back button.
  window.addEventListener('pageshow', event => { if (event.persisted) location.reload(); });

  report('status', t("Loading…"));
  let connected = true;
  [shop, session] = await Promise.all([loadShop(), request<Session>('/api/player/v1/session')
    .then(found => found.authenticated ? found : undefined, () => { connected = false; return undefined; })]);
  render();
  const offline = t("Connection unavailable. Please try again later.");
  if (!shop) report('status', t("Payments are not available now"), true);
  else report('status', connected ? '' : offline, !connected);
  if (returned === null) { if (session) await loadOrders(); return; }
  find('return').hidden = false;
  if (!uuid.test(returned)) report('return-status', t("This donation link is not valid."), true);
  else if (!session) report('return-status', connected ? t("Sign in to see this donation.") : offline, true);
  else {
    report('return-status', t("Loading…"));
    const done = await watch(3000, 120000, orders => {
      const order = orders.find(item => item.id === returned.toLowerCase());
      return !order || !pending(order);
    });
    if (done === false) {
      late = true;
      if (!await loadOrders() && session) report('return-status', t("The payment is not confirmed yet. Refresh your donations in some minutes."));
    }
    return;
  }
  if (session) await loadOrders();
}
