import type { components } from '../lib/api.generated';
type Catalog = components['schemas']['PremiumCatalog'];
type CatalogItem = components['schemas']['PremiumCatalogItem'];
type CatalogCommand = components['schemas']['PremiumCatalogCommand'];
type CatalogResult = components['schemas']['PremiumCatalogResult'];
type Account = components['schemas']['DonateAccount'];
type CreditCommand = components['schemas']['DonateCreditCommand'];
type CreditResult = components['schemas']['DonateCreditResult'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

export function setupPremiumShop(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const text = (id: string, value: string) => { el(id).textContent = value; };
  const setOptionalText = (id: string, value: string) => {
    const node = document.getElementById(id);
    if (node) node.textContent = value;
  };
  const portuguese = [document.documentElement?.lang, globalThis.navigator?.language].some(lang => lang?.toLowerCase().startsWith('pt'));
  const categoryLabels = portuguese ? ['Destaque', 'Armia', 'Erion', 'Nifleheim'] : ['Featured', 'Armia', 'Erion', 'Nifleheim'];
  const categoryLabel = portuguese ? 'Categoria' : 'Category';
  text('premium-category-heading', categoryLabel);

  let sessionGeneration = 0;
  let catalog: Catalog | undefined;
  let rows: CatalogItem[] = [];
  let catalogReadRequest = 0;
  let catalogReadBusy: { session: number; request: number } | undefined;
  let catalogWriteRequest = 0;
  let catalogDraft = 0;
  let catalogWriteBusy: { session: number; request: number; draft: number } | undefined;

  let donateAccountGen = 0;
  let donateReadRequest = 0;
  const firstPage = el<HTMLButtonElement>('donate-first');
  const nextPage = el<HTMLButtonElement>('donate-next');
  text('donate-pending-label', portuguese ? 'Créditos pendentes' : 'Pending credits');
  firstPage.textContent = portuguese ? 'Primeira página' : 'First page';
  nextPage.textContent = portuguese ? 'Próximos créditos' : 'Next credits';
  let donateWriteRequest = 0;
  let donateDraft = 0;
  let selectedDonateAccount = '';
  let account: Account | undefined;
  let donateSubmission: { session: number; accountGen: number; target: string; request: number; draft: number } | undefined;
  let pendingCredit: { session: number; accountGen: number; draft: number; command: CreditCommand } | undefined;
  let lastCreditReceipt: {
    session: number;
    accountGen: number;
    account: string;
    creditId: number;
    amount: number;
    replayed: boolean;
    requestId: string;
  } | undefined;

  const isCatalogReadBusy = () =>
    catalogReadBusy !== undefined && catalogReadBusy.session === sessionGeneration && catalogReadBusy.request === catalogReadRequest;
  const isCatalogWriteBusy = () =>
    catalogWriteBusy !== undefined && catalogWriteBusy.session === sessionGeneration && catalogWriteBusy.request === catalogWriteRequest;
  const isDonateWriteBusy = () =>
    donateSubmission !== undefined && donateSubmission.session === sessionGeneration && donateSubmission.accountGen === donateAccountGen && donateSubmission.request === donateWriteRequest;
  const activePendingCredit = () =>
    pendingCredit !== undefined && pendingCredit.session === sessionGeneration && pendingCredit.accountGen === donateAccountGen && pendingCredit.command.account === selectedDonateAccount
      ? pendingCredit
      : undefined;

  const catalogMessages: Record<string, string> = {
    ok: 'Catalog saved. Players see it the next time they open the shop.',
    stale_catalog: 'Another staff member changed the catalog. The current version was loaded; review and save again.',
    unknown_item: 'One of the item IDs does not exist in the server item list.',
    invalid_command: 'Invalid catalog. Check cells (0–26, no repeats), item IDs, prices and the reason.',
    capability_required: 'This session no longer has permission to edit the catalog.',
    unavailable: 'The premium shop requires the server with PostgreSQL.',
  };
  const creditMessages: Record<string, string> = portuguese ? {
    ok: 'Crédito gravado no PostgreSQL. O servidor do jogo aplica uma vez separadamente.',
    unknown_account: 'Conta não encontrada.',
    request_conflict: 'Este identificador de solicitação já foi usado com outros valores. Inicie um novo crédito.',
    invalid_command: 'Crédito inválido. Verifique o valor e o motivo.',
    capability_required: 'Esta sessão não tem mais permissão para creditar donate.',
    unavailable: 'Donate requer o servidor com PostgreSQL.',
  } : {
    ok: 'Credit stored in PostgreSQL. The game server applies it once separately.',
    unknown_account: 'Account not found.',
    request_conflict: 'This request identifier was already used with different values. Start a new credit.',
    invalid_command: 'Invalid credit. Check the amount and the reason.',
    capability_required: 'This session no longer has permission to credit donate.',
    unavailable: 'Donate requires the server with PostgreSQL.',
  };
  const donateCopy = portuguese ? {
    noAccount: 'Nenhuma conta selecionada.',
    loadingAccount: 'Consultando conta no PostgreSQL…',
    refreshingAccount: 'Atualizando conta no PostgreSQL…',
    loadingRows: 'Carregando…',
    unavailableRows: 'Conta indisponível.',
    noLedger: 'Nenhuma alteração de saldo ainda.',
    loaded: (name: string) => `Conta ${name} carregada.`,
    invalidAccount: 'Informe um nome de conta válido em minúsculas.',
    waitingCredit: 'Aguardando confirmação do servidor…',
    blockedSwitch: (locked: string, requestId: string) =>
      `Resolva o crédito pendente de ${locked}${requestId ? ` (${requestId})` : ''} antes de selecionar outra conta.`,
    unconfirmed: (err: string, requestId: string) =>
      `${err} Resultado não confirmado. Use o botão de tentar novamente com o mesmo identificador (${requestId}).`,
    receipt: (creditId: number, amount: number, targetAccount: string, replayed: boolean) =>
      replayed
        ? `Comprovante de crédito #${creditId} (${targetAccount}, +${amount.toLocaleString('pt-BR')} · replay: sim). Já estava gravado no PostgreSQL e não foi repetido; o servidor do jogo aplica uma vez separadamente quando o jogador estiver online ou na próxima entrada no mundo.`
        : `Comprovante de crédito #${creditId} (${targetAccount}, +${amount.toLocaleString('pt-BR')} · replay: não). Gravado no PostgreSQL; o servidor do jogo aplica uma vez separadamente quando o jogador estiver online ou na próxima entrada no mundo.`,
  } : {
    noAccount: 'No account selected.',
    loadingAccount: 'Loading account from PostgreSQL…',
    refreshingAccount: 'Refreshing account from PostgreSQL…',
    loadingRows: 'Loading…',
    unavailableRows: 'Account unavailable.',
    noLedger: 'No balance changes yet.',
    loaded: (name: string) => `Account ${name} loaded.`,
    invalidAccount: 'Enter a valid lowercase account name.',
    waitingCredit: 'Waiting for server confirmation…',
    blockedSwitch: (locked: string, requestId: string) =>
      `Resolve the pending credit for ${locked}${requestId ? ` (${requestId})` : ''} before selecting another account.`,
    unconfirmed: (err: string, requestId: string) =>
      `${err} Outcome not confirmed. Use the retry button, which keeps the same identifier (${requestId}).`,
    receipt: (creditId: number, amount: number, targetAccount: string, replayed: boolean) =>
      replayed
        ? `Credit receipt #${creditId} (${targetAccount}, +${amount.toLocaleString('en-US')} · replay: yes). Already stored in PostgreSQL and not repeated; the game server applies it once separately when the player is online or at next world entry.`
        : `Credit receipt #${creditId} (${targetAccount}, +${amount.toLocaleString('en-US')} · replay: no). Stored in PostgreSQL; the game server applies it once separately when the player is online or at next world entry.`,
  };

  function buttons() {
    const catalogBusy = isCatalogReadBusy() || isCatalogWriteBusy();
    el<HTMLButtonElement>('premium-add').disabled = catalogBusy || !catalog?.available || rows.length >= 27;
    el<HTMLButtonElement>('premium-save').disabled = catalogBusy || !catalog?.available;
    el<HTMLButtonElement>('premium-refresh').disabled = catalogBusy;

    const creditBusy = isDonateWriteBusy();
    const unresolved = activePendingCredit();
    const donateReady = !!account && account.account.toLowerCase() === selectedDonateAccount;
    el<HTMLFieldSetElement>('donate-fields').disabled = creditBusy || !donateReady || !!unresolved;
    const donateSubmit = document.getElementById('donate-submit') as HTMLButtonElement | null;
    if (donateSubmit) donateSubmit.disabled = creditBusy || !donateReady || !!unresolved;
    const retry = el<HTMLButtonElement>('donate-retry');
    retry.hidden = !unresolved;
    retry.disabled = creditBusy || !unresolved;
  }

  function clearDonateLedger(emptyText: string) {
    const body = el('donate-ledger');
    const tr = document.createElement('tr');
    const td = document.createElement('td');
    td.colSpan = 5;
    td.className = 'empty';
    td.textContent = emptyText;
    tr.append(td);
    body.replaceChildren(tr);
  }

  function renderDonateReceipt() {
    if (lastCreditReceipt &&
        lastCreditReceipt.session === sessionGeneration &&
        lastCreditReceipt.accountGen === donateAccountGen &&
        lastCreditReceipt.account === selectedDonateAccount) {
      setOptionalText('donate-receipt', donateCopy.receipt(
        lastCreditReceipt.creditId,
        lastCreditReceipt.amount,
        lastCreditReceipt.account,
        lastCreditReceipt.replayed,
      ));
      return;
    }
    setOptionalText('donate-receipt', '');
  }

  // WEB-50: single reset helper for selection changes, failures and session teardown.
  function resetDonateAccountView(options: {
    clearReceipt: boolean;
    clearDraft: boolean;
    refreshStatus: string;
    ledgerEmpty: string;
    message?: string;
  }) {
    account = undefined;
    firstPage.hidden = nextPage.hidden = true;
    text('donate-page-status', '');
    for (const id of ['donate-name', 'donate-balance', 'donate-pending']) text(id, '—');
    clearDonateLedger(options.ledgerEmpty);
    if (options.clearReceipt) lastCreditReceipt = undefined;
    renderDonateReceipt();
    if (options.clearDraft) {
      donateDraft++;
      const amount = document.getElementById('donate-amount') as HTMLInputElement | null;
      const reason = document.getElementById('donate-reason') as HTMLInputElement | null;
      if (amount) amount.value = '';
      if (reason) reason.value = '';
    }
    setOptionalText('donate-refresh-status', options.refreshStatus);
    if (options.message !== undefined) text('donate-message', options.message);
    buttons();
  }

  function cell(content: HTMLElement) { const td = document.createElement('td'); td.append(content); return td; }
  function input(value: string | number, onChange: (value: string) => void, attrs: Record<string, string>) {
    const field = document.createElement('input');
    field.value = String(value);
    for (const [key, attr] of Object.entries(attrs)) field.setAttribute(key, attr);
    field.addEventListener('change', () => { catalogDraft++; onChange(field.value); });
    return field;
  }
  function renderRows() {
    const body = el('premium-rows');
    body.replaceChildren();
    if (!rows.length) {
      const tr = document.createElement('tr'); const td = document.createElement('td');
      td.colSpan = 7; td.className = 'empty'; td.textContent = catalog?.available ? 'Empty catalog. Add items to sell.' : 'Premium shop unavailable on this server.';
      tr.append(td); body.append(tr); return;
    }
    rows.forEach((row, index) => {
      const tr = document.createElement('tr');
      tr.append(cell(input(row.slot, v => { row.slot = Number(v); }, { type: 'number', min: '0', max: '26', 'aria-label': 'Cell' })));
      tr.append(cell(input(row.itemId, v => { row.itemId = Number(v); row.itemName = ''; }, { type: 'number', min: '1', max: '6499', 'aria-label': 'Item ID' })));
      const name = document.createElement('span'); name.textContent = row.itemName || '—'; tr.append(cell(name));
      const category = document.createElement('select'); category.setAttribute('aria-label', categoryLabel);
      categoryLabels.forEach((label, value) => {
        const option = document.createElement('option'); option.value = String(value); option.textContent = label; category.append(option);
      });
      category.value = String(row.category ?? 0);
      category.addEventListener('change', () => { catalogDraft++; row.category = Number(category.value) as CatalogItem['category']; });
      tr.append(cell(category));
      tr.append(cell(input(row.effects.join(','), v => {
        const parts = v.split(',').map(part => Number(part.trim()));
        row.effects = parts.length === 6 && parts.every(n => Number.isInteger(n) && n >= 0 && n <= 255) ? parts : row.effects;
      }, { 'aria-label': 'Effects', pattern: '^\\s*\\d{1,3}(\\s*,\\s*\\d{1,3}){5}\\s*$' })));
      tr.append(cell(input(row.price, v => { row.price = Number(v); }, { type: 'number', min: '1', max: '2000000000', 'aria-label': 'Price' })));
      const remove = document.createElement('button'); remove.type = 'button'; remove.className = 'button subtle'; remove.textContent = 'Remove';
      remove.addEventListener('click', () => { catalogDraft++; rows.splice(index, 1); renderRows(); buttons(); });
      tr.append(cell(remove));
      body.append(tr);
    });
  }
  function renderCatalog(value: Catalog) {
    catalog = value;
    rows = value.items.map(item => ({ ...item, effects: [...item.effects] }));
    text('premium-state', value.available
      ? `Catalog version ${value.catalogVersion}${value.updatedBy ? ` · saved by ${value.updatedBy} on ${new Date(value.updatedAt).toLocaleString('en-US')}` : ''}.`
      : 'The premium shop requires the server with PostgreSQL.');
    renderRows(); buttons();
  }
  async function refresh() {
    if (isCatalogReadBusy() || isCatalogWriteBusy()) return;
    const ownSession = sessionGeneration;
    const current = ++catalogReadRequest;
    catalogReadBusy = { session: ownSession, request: current };
    buttons();
    try {
      const value = await api<Catalog>('/staff/premium-shop');
      if (ownSession !== sessionGeneration || current !== catalogReadRequest) return;
      if (value.version !== 1) throw new Error('Invalid catalog');
      renderCatalog(value);
      text('premium-message', '');
    } catch (error) {
      if (ownSession !== sessionGeneration || current !== catalogReadRequest) return;
      text('premium-message', explain(error));
    } finally {
      if (ownSession === sessionGeneration && current === catalogReadRequest) {
        catalogReadBusy = undefined;
        buttons();
      }
    }
  }
  async function save() {
    if (isCatalogReadBusy() || isCatalogWriteBusy() || !catalog) return;
    const reason = el<HTMLInputElement>('premium-reason');
    if (!reason.reportValidity()) return;
    const command: CatalogCommand = { version: 1, expectedCatalogVersion: catalog.catalogVersion, reason: reason.value.trim(),
      items: rows.map(({ slot, itemId, effects, price, category }) => ({ slot, itemId, effects, price, category: category ?? 0 })) };
    const ownSession = sessionGeneration;
    const ownDraft = catalogDraft;
    const confirmedCatalog = catalog;
    if (!window.confirm(`Save ${command.items.length} item(s) to the premium catalog?\nReason: ${command.reason}`)) return;
    if (ownSession !== sessionGeneration || ownDraft !== catalogDraft || confirmedCatalog !== catalog ||
        isCatalogReadBusy() || isCatalogWriteBusy()) return;
    const ownRequest = ++catalogWriteRequest;
    catalogWriteBusy = { session: ownSession, request: ownRequest, draft: ownDraft };
    buttons();
    try {
      const result = await api<CatalogResult>('/staff/premium-shop', 'PUT', command);
      if (ownSession !== sessionGeneration || ownRequest !== catalogWriteRequest) return;
      if (result.code === 'ok' || result.code === 'stale_catalog') renderCatalog(result.catalog);
      if (result.code === 'ok' && ownDraft === catalogDraft && reason.value.trim() === command.reason) reason.value = '';
      text('premium-message', catalogMessages[result.code] ?? 'Unexpected result.');
    } catch (error) {
      if (ownSession !== sessionGeneration || ownRequest !== catalogWriteRequest) return;
      text('premium-message', `${explain(error)} Refresh the catalog to check whether it was saved.`);
    } finally {
      if (ownSession === sessionGeneration && ownRequest === catalogWriteRequest) {
        catalogWriteBusy = undefined;
        buttons();
      }
    }
  }
  function renderAccount(value: Account, cursor: string) {
    const after = cursor ? Number(cursor.split('.')[1]) : 0;
    const items = value.pending;
    if (items.length > 50 || items.some((p, i) => !Number.isSafeInteger(p.id) || p.id <= (i ? items[i - 1].id : after))
        || (value.nextPending !== undefined && (items.length !== 50 || value.nextPending !== value.account + '.' + items[49].id))) {
      throw new Error('Invalid pending credit page');
    }
    account = value;
    text('donate-name', value.account);
    text('donate-balance', value.balance.toLocaleString('en-US')
      + (value.debt ? ` (${portuguese ? 'dívida' : 'debt'} ${value.debt.toLocaleString('en-US')})` : ''));
    firstPage.hidden = !cursor;
    nextPage.hidden = !value.nextPending;
    const status = value.nextPending
      ? (portuguese ? 'Lista parcial. Há mais créditos.' : 'Partial list. More credits available.')
      : cursor ? (portuguese ? 'Última página.' : 'Last page.') : '';
    text('donate-page-status', status);
    const locale = portuguese ? 'pt-BR' : 'en-US';
    const lines = items.map(p => `#${p.id} · ${p.amount > 0 ? '+' : ''}${p.amount.toLocaleString(locale)} · ${p.actor || p.source}`);
    text('donate-pending', lines.join('\n') || (portuguese ? 'Nenhum crédito nesta página.' : 'No credits on this page.'));
    el('donate-pending').scrollTop = 0;
    const body = el('donate-ledger');
    body.replaceChildren();
    if (!value.ledger.length) {
      clearDonateLedger(donateCopy.noLedger);
    } else {
      for (const entry of value.ledger) {
        const tr = document.createElement('tr');
        const kind = { credit: 'Credit', purchase: 'Purchase', coin_use: 'Wyden coin', reversal: 'Refund or dispute' }[entry.kind] ?? entry.kind;
        for (const content of [new Date(entry.createdAt).toLocaleString('en-US'), kind,
          `${entry.delta > 0 ? '+' : ''}${entry.delta.toLocaleString('en-US')}`, entry.balanceAfter.toLocaleString('en-US'),
          [entry.itemId ? `${entry.itemId}${entry.itemName ? ` ${entry.itemName}` : ''}` : '', entry.character].filter(Boolean).join(' · ') || '—']) {
          const td = document.createElement('td'); td.textContent = content; tr.append(td);
        }
        body.append(tr);
      }
    }
    buttons();
  }
  async function lookup(rawName: string, cursor = '') {
    const name = rawName.trim().toLowerCase();
    if (!/^[a-z0-9]{1,12}$/.test(name)) {
      setOptionalText('donate-refresh-status', donateCopy.invalidAccount);
      return;
    }
    const unresolved = activePendingCredit();
    const lockedAccount = isDonateWriteBusy() ? donateSubmission!.target : unresolved?.command.account;
    if (lockedAccount && lockedAccount !== name) {
      el<HTMLInputElement>('donate-account').value = lockedAccount;
      setOptionalText('donate-refresh-status', donateCopy.blockedSwitch(lockedAccount, unresolved?.command.requestId ?? ''));
      return;
    }
    const isSwitch = name !== selectedDonateAccount;
    if (isSwitch) {
      donateAccountGen++;
      donateReadRequest++;
      donateWriteRequest++;
      donateSubmission = undefined;
      pendingCredit = undefined;
      selectedDonateAccount = name;
      resetDonateAccountView({
        clearReceipt: true,
        clearDraft: true,
        refreshStatus: donateCopy.loadingAccount,
        ledgerEmpty: donateCopy.loadingRows,
        message: '',
      });
    } else {
      setOptionalText('donate-refresh-status', donateCopy.refreshingAccount);
    }
    const ownSession = sessionGeneration;
    const ownAccountGen = donateAccountGen;
    const ownRequest = ++donateReadRequest;
    firstPage.disabled = nextPage.disabled = true;
    const suffix = cursor ? '?pendingCursor=' + encodeURIComponent(cursor) : '';
    try {
      const value = await api<Account>(`/staff/accounts/${encodeURIComponent(name)}/donate` + suffix);
      if (ownSession !== sessionGeneration || ownAccountGen !== donateAccountGen || ownRequest !== donateReadRequest || selectedDonateAccount !== name) return;
      if (!value || value.version !== 1 || typeof value.account !== 'string' || value.account.toLowerCase() !== name ||
          !Array.isArray(value.pending) || !Array.isArray(value.ledger)) {
        throw new Error('Invalid donate snapshot');
      }
      renderAccount(value, cursor);
      renderDonateReceipt();
      setOptionalText('donate-refresh-status', donateCopy.loaded(value.account));
    } catch (error) {
      if (ownSession !== sessionGeneration || ownAccountGen !== donateAccountGen || ownRequest !== donateReadRequest || selectedDonateAccount !== name) return;
      resetDonateAccountView({
        clearReceipt: isSwitch,
        clearDraft: false,
        refreshStatus: explain(error),
        ledgerEmpty: donateCopy.unavailableRows,
      });
    } finally {
      if (ownSession === sessionGeneration && ownAccountGen === donateAccountGen && ownRequest === donateReadRequest) {
        firstPage.disabled = nextPage.disabled = false;
        buttons();
      }
    }
  }
  async function sendCredit() {
    const pending = activePendingCredit();
    if (!pending || isDonateWriteBusy()) return;
    const { command } = pending;
    const ownSession = sessionGeneration;
    const ownAccountGen = donateAccountGen;
    const ownRequest = ++donateWriteRequest;
    const ownDraft = pending.draft;
    donateSubmission = { session: ownSession, accountGen: ownAccountGen, target: command.account, request: ownRequest, draft: ownDraft };
    buttons();
    text('donate-message', donateCopy.waitingCredit);
    try {
      const result = await api<CreditResult>(`/staff/accounts/${encodeURIComponent(command.account)}/donate`, 'POST', command);
      if (ownSession !== sessionGeneration || ownAccountGen !== donateAccountGen || ownRequest !== donateWriteRequest || selectedDonateAccount !== command.account) return;
      if (!result || typeof result.code !== 'string' || !Object.hasOwn(creditMessages, result.code) ||
          typeof result.replayed !== 'boolean' || (result.code === 'ok' && (!Number.isSafeInteger(result.creditId) || result.creditId < 1))) {
        throw new Error('Invalid credit receipt');
      }
      pendingCredit = undefined;
      if (result.code === 'ok') {
        lastCreditReceipt = {
          session: ownSession,
          accountGen: ownAccountGen,
          account: command.account,
          creditId: result.creditId,
          amount: command.amount,
          replayed: result.replayed,
          requestId: command.requestId,
        };
        renderDonateReceipt();
        if (ownDraft === donateDraft &&
            Number(el<HTMLInputElement>('donate-amount').value) === command.amount &&
            el<HTMLInputElement>('donate-reason').value.trim() === command.reason) {
          el<HTMLInputElement>('donate-amount').value = '';
          el<HTMLInputElement>('donate-reason').value = '';
        }
        text('donate-message', '');
        donateSubmission = undefined;
        buttons();
        void lookup(command.account);
      } else {
        text('donate-message', creditMessages[result.code]);
      }
    } catch (error) {
      if (ownSession !== sessionGeneration || ownAccountGen !== donateAccountGen || ownRequest !== donateWriteRequest || selectedDonateAccount !== command.account) return;
      text('donate-message', donateCopy.unconfirmed(explain(error), command.requestId));
    } finally {
      if (ownSession === sessionGeneration && ownAccountGen === donateAccountGen && ownRequest === donateWriteRequest) {
        donateSubmission = undefined;
        buttons();
      }
    }
  }
  el<HTMLInputElement>('premium-reason').addEventListener('input', () => { catalogDraft++; });
  el<HTMLInputElement>('donate-amount').addEventListener('input', () => { donateDraft++; });
  el<HTMLInputElement>('donate-reason').addEventListener('input', () => { donateDraft++; });
  el('premium-add').addEventListener('click', () => {
    catalogDraft++;
    const used = new Set(rows.map(row => row.slot));
    let slot = 0; while (used.has(slot) && slot < 26) slot++;
    rows.push({ slot, itemId: 3394, effects: [0, 0, 0, 0, 0, 0], price: 1000, category: 0 });
    renderRows(); buttons();
  });
  el('premium-refresh').addEventListener('click', () => void refresh());
  el<HTMLFormElement>('premium-form').addEventListener('submit', event => { event.preventDefault(); void save(); });
  firstPage.addEventListener('click', () => {
    if (!firstPage.hidden && !firstPage.disabled && account) void lookup(selectedDonateAccount);
  });
  nextPage.addEventListener('click', () => {
    if (!nextPage.disabled && account?.nextPending) void lookup(selectedDonateAccount, account.nextPending);
  });
  el<HTMLFormElement>('donate-lookup').addEventListener('submit', event => {
    event.preventDefault();
    const field = el<HTMLInputElement>('donate-account');
    if (field.reportValidity()) void lookup(field.value.trim().toLowerCase());
  });
  el<HTMLFormElement>('donate-form').addEventListener('submit', event => {
    event.preventDefault();
    if (!account || account.account.toLowerCase() !== selectedDonateAccount || activePendingCredit() || isDonateWriteBusy()) return;
    const amount = el<HTMLInputElement>('donate-amount');
    const reason = el<HTMLInputElement>('donate-reason');
    if (!amount.reportValidity() || !reason.reportValidity()) return;
    const targetAccount = account.account.toLowerCase();
    const command: CreditCommand = { version: 1, requestId: crypto.randomUUID(), account: targetAccount,
      amount: Number(amount.value), reason: reason.value.trim() };
    const binding = { session: sessionGeneration, accountGen: donateAccountGen, draft: donateDraft, command };
    if (!window.confirm(`Credit ${command.amount.toLocaleString('en-US')} donate to ${command.account}?\nReason: ${command.reason}`)) return;
    if (binding.session !== sessionGeneration || binding.accountGen !== donateAccountGen ||
        binding.draft !== donateDraft || activePendingCredit() || isDonateWriteBusy()) return;
    pendingCredit = binding;
    void sendCredit();
  });
  el('donate-retry').addEventListener('click', () => void sendCredit());
  return {
    refresh,
    reset() {
      sessionGeneration++;
      catalogReadRequest++;
      catalogWriteRequest++;
      catalogDraft++;
      catalog = undefined;
      rows = [];
      catalogReadBusy = undefined;
      catalogWriteBusy = undefined;

      donateAccountGen++;
      donateReadRequest++;
      donateWriteRequest++;
      selectedDonateAccount = '';
      donateSubmission = undefined;
      pendingCredit = undefined;
      el<HTMLInputElement>('donate-account').value = '';
      el<HTMLInputElement>('premium-reason').value = '';
      text('premium-state', 'Waiting for a query.');
      text('premium-message', '');
      renderRows();
      resetDonateAccountView({
        clearReceipt: true,
        clearDraft: true,
        refreshStatus: donateCopy.noAccount,
        ledgerEmpty: donateCopy.noAccount,
        message: '',
      });
    },
  };
}
