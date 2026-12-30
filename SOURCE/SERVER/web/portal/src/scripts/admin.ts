import type { components } from '../lib/api.generated';
import { APIError } from './panel';
import { RegistrationChallenge } from '../lib/registration-challenge';
import { setupGlobalDrop } from './global-drop';
import { setupQuiz } from './quiz';
import { setupBosses } from './bosses';
import { setupPvPDoor } from './pvp-door';
import { setupPersistenceRecovery } from './persistence-recovery';
import { setupOXEvent } from './ox-event';
import { setupColosseum } from './colosseum';
import { setupPremiumShop } from './premium-shop';
import { setupNPCEditor } from './npc-editor';
import { setupPlayerModeration } from './player-moderation';
import { setupPlayerTeleport } from './player-teleport';
import { setupSanctions } from './sanctions';
import { setupPasswordLink } from './password-link';
import { setupStaffNotices } from './staff-notices';
import { setupMaintenance } from './maintenance';
import { setupAuditLog } from './audit-log';
import { setupEconomyHistory } from './economy-history';
import { setupPlayerActivity } from './player-activity';
import { setupRuntimeCharts } from './runtime-charts';
import { playerFilters } from './player-filters';
import { setupAccountPage } from './account-page';
import { setupPlayerStorage } from './player-storage';
import { setupServerLogs } from './server-logs';
import { setupWorldMap } from './world-map';
import { setupInstances } from './instances';
import { setupContentIndex } from './content-index';

type Session = components['schemas']['Session'];
type AccountCreateResponse = components['schemas']['AccountCreateResponse'];
type AccountDirectory = components['schemas']['AccountDirectory'];
type AccountSummary = components['schemas']['AccountSummary'];
type Overview = components['schemas']['Overview'];
type Player = components['schemas']['Player'];
type PersistentPlayer = components['schemas']['PersistentPlayer'];
const el = <T extends HTMLElement = HTMLElement>(id: string) => {
  const element = document.getElementById(id);
  if (!element) throw new Error(`Missing UI element: ${id}`);
  return element as T;
};
const text = (id: string, value: string | number) => { el(id).textContent = String(value); };
const date = (value: string) => new Date(value).toLocaleString('pt-BR', { dateStyle: 'short', timeStyle: 'medium' });
const channelCopy = {
  partial: 'Consulta parcial',
  partialDetail: 'Alguns canais não responderam. A lista e os totais incluem os canais que responderam.',
  partialEmpty: 'Nenhum jogador nesta página dos canais que responderam.',
  presence: { online: 'Online', offline: 'Offline', unknown: 'Desconhecida' },
  incompletePresence: 'A presença de algumas contas ficou sem confirmação.',
};
let session: Session | undefined;
let loginReady = false;
let initPending = false;
let loginSubmitting = false;
let challengeError = '';
let sessionGeneration = 0;
let initRequest = 0;
const loginChallenge = new RegistrationChallenge(el('staff-challenge'), error => {
  challengeError = error ?? '';
  updateLogin();
  if (error) text('login-message', error);
});
function updateLogin() { el<HTMLButtonElement>('login-submit').disabled = initPending || (!session && !loginReady) || !loginChallenge.token || loginSubmitting; }
let snapshot: Overview | undefined;
let overviewRequest = 0;
let overviewBusy: { session: number; request: number } | undefined;
let offset = 0;
let search = '';
let filters: Record<string, string> = {};
const filterInputs: Record<string, string> = { minLevel: 'filter-min-level', maxLevel: 'filter-max-level', class: 'filter-class', guild: 'filter-guild', x: 'filter-x', y: 'filter-y', radius: 'filter-radius' };
let inspectedUID: string | undefined;
let persistentRequest = 0;
let directorySnapshot: AccountDirectory | undefined;
let directorySearch = '';
let directoryCursor = '';
let directoryHistory: string[] = [];
let directoryRequest = 0;
let directoryBusy: { session: number; request: number } | undefined;
let accountCreateRequest = 0;
let accountCreateDraft = 0;
let accountCreateBusy: { session: number; request: number } | undefined;
let navScrollToken = 0;
const isOverviewBusy = () => overviewBusy !== undefined && overviewBusy.session === sessionGeneration && overviewBusy.request === overviewRequest;
const isDirectoryBusy = () => directoryBusy !== undefined && directoryBusy.session === sessionGeneration && directoryBusy.request === directoryRequest;
const isAccountCreateBusy = () => accountCreateBusy !== undefined && accountCreateBusy.session === sessionGeneration && accountCreateBusy.request === accountCreateRequest;

const messages: Record<string, string> = {
  invalid_credentials: 'Conta, senha ou PIN inválidos, ou acesso não autorizado.',
  invalid_admin_pin: 'PIN administrativo inválido.',
  human_verification_required: 'Conclua a verificação humana antes de entrar.',
  human_verification_failed: 'A verificação humana falhou ou venceu. Faça de novo.',
  username_unavailable: 'Este nome de conta já está em uso.',
  validation_error: 'Confira a conta, a senha e a confirmação com as regras do client 7.48.',
  registration_unavailable: 'Criar conta só funciona no painel integrado ao servidor do jogo.',
  registration_busy: 'Outros cadastros estão em andamento. Aguarde e tente de novo.',
  registration_failed: 'Não foi possível salvar a conta no PostgreSQL. Tente de novo.',
  invalid_csrf: 'Sua sessão de acesso venceu. Entre de novo.',
  authentication_required: 'Sua sessão venceu. Entre de novo.',
  staff_revoked: 'A autorização desta conta mudou. Entre de novo ou fale com um administrador.',
  capability_required: 'Sua conta não tem permissão para esta ação.',
  moderation_unavailable: 'A moderação exige o painel integrado ao servidor do jogo.',
  rate_limited: 'Muitas tentativas. Aguarde antes de tentar de novo.',
  invalid_channel: 'Este canal não está disponível.',
  control_busy: 'O servidor está processando outro pedido. Aguarde e tente de novo.',
  invalid_query: 'Busca inválida. Confira o texto e os limites.',
  invalid_target: 'O jogador escolhido não tem uma identidade salva válida.',
  persistent_not_found: 'Não há estado salvo para este personagem.',
  persistent_unavailable: 'Não foi possível ler o estado salvo no PostgreSQL.',
  server_unavailable: 'Não foi possível consultar o servidor. Isso não confirma que o jogo está fora do ar.',
  invalid_snapshot: 'O servidor enviou dados incompatíveis com este painel. Atualize os dois para a mesma versão.',
  staff_unavailable: 'Não foi possível verificar a autorização da equipe.',
  authentication_unavailable: 'O serviço de contas está indisponível. Tente mais tarde.',
  invalid_host: 'O endereço do painel não é o configurado no serviço.',
  invalid_origin: 'A origem do painel não é a configurada no serviço.',
  events_unavailable: 'Os eventos exigem o painel integrado ao servidor do jogo.',
  premium_unavailable: 'A loja premium exige o painel integrado ao servidor do jogo e o PostgreSQL.',
  npc_unavailable: 'Editar NPC exige o painel integrado ao servidor do jogo e o PostgreSQL.',
  unknown_account: 'Conta não encontrada.',
  staff_target: 'Esta conta é da equipe. O painel não cria link para ela.',
  recovery_unavailable: 'Não foi possível criar o link de senha. Tente de novo.',
  invalid_account: 'Nome de conta inválido.',
  invalid_id: 'Identificador inválido. Recarregue a lista.',
  sanctions_unavailable: 'As punições exigem o painel integrado ao servidor do jogo e o PostgreSQL.',
  notices_unavailable: 'Os avisos exigem o painel integrado ao servidor do jogo.',
  shutdown_unavailable: 'Agendar manutenção exige o painel integrado ao servidor do jogo.',
  audit_unavailable: 'Não foi possível ler o histórico no PostgreSQL. O registro do servidor continua guardando cada ação.',
  economy_unavailable: 'Não foi possível ler o histórico de itens e gold no PostgreSQL.',
  relations_unavailable: 'Não foi possível ler a rede e as trocas desta conta no PostgreSQL.',
  temporarily_unavailable: 'O servidor está sobrecarregado, então buscas, filtros e outras páginas estão em pausa. A primeira página continua disponível; tente de novo em instantes.',
  metrics_unavailable: 'O histórico de carga exige o painel integrado ao servidor do jogo.',
  history_unavailable: 'O histórico da conta exige o painel integrado ao servidor do jogo e o PostgreSQL.',
  storage_unavailable: 'Não foi possível ler os itens salvos no PostgreSQL.',
  logs_unavailable: 'Os registros precisam do serviço wyd-log-reader, que só roda na VPS.',
  cursor_expired: 'Essas linhas já saíram do registro. Carregue as mais recentes de novo.',
  content_unavailable: 'O índice de conteúdo exige o painel integrado ao servidor do jogo.',
  content_not_found: 'Não encontrado nos dados carregados do jogo.',
  world_unavailable: 'Ver o mundo agora exige o painel integrado ao servidor do jogo.',
};
function explain(error: unknown) {
  return error instanceof APIError ? (messages[error.code] ?? 'O serviço não conseguiu concluir o pedido. Tente de novo.') : 'Não foi possível conectar ao painel. Confira a conexão e tente de novo.';
}
function isSessionLoss(error: unknown): error is APIError {
  if (!(error instanceof APIError)) return false;
  if (error.code === 'invalid_admin_pin' || error.code === 'invalid_credentials') return false;
  return error.code === 'authentication_required' || error.code === 'staff_revoked' || error.code === 'invalid_csrf' || error.status === 401;
}
function endSession(message: string) {
  session = undefined;
  loginReady = true;
  initPending = false;
  try { resetSnapshot(true); } finally {
    showSession();
    text('login-message', message);
    loginChallenge.reset();
    updateLogin();
  }
}
function handleSessionLoss(error: unknown, ownSession: number) {
  if (ownSession !== sessionGeneration || !session?.authenticated || !isSessionLoss(error)) return false;
  endSession(explain(error));
  return true;
}
async function api<T>(path: string, method = 'GET', body?: unknown): Promise<T> {
  const ownSession = sessionGeneration;
  const wasAuthenticated = !!session?.authenticated;
  const response = await fetch(`/api/v1${path}`, {
    method, credentials: 'same-origin', cache: 'no-store', signal: AbortSignal.timeout(12000),
    headers: method === 'GET' ? {} : { 'Content-Type': 'application/json', 'X-CSRF-Token': session?.csrf ?? '' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!response.headers.get('Content-Type')?.includes('application/json')) throw new Error('Unexpected service response');
  const value = await response.json();
  if (!response.ok) {
    const error = new APIError(response.status, value.error ?? 'request_failed');
    if (wasAuthenticated && path.startsWith('/staff/')) handleSessionLoss(error, ownSession);
    throw error;
  }
  return value as T;
}
const globalDropPanel = setupGlobalDrop(api, explain);
const quizPanel = setupQuiz(api, explain);
// Each channel owns these events, so the request names the selected channel.
function onChannel<T extends { reset(): void }>(prefix: string, setup: (request: typeof api, explainError: typeof explain) => T) {
  const input = el<HTMLInputElement>(`${prefix}-channel`);
  const panel = setup((path, method, body) => api(`${path}?channel=${encodeURIComponent(input.value)}`, method, body), explain);
  input.addEventListener('change', () => panel.reset());
  return panel;
}
const bossesPanel = onChannel('bosses', setupBosses);
const pvpDoorPanel = setupPvPDoor(api, explain);
const recoveryPanel = setupPersistenceRecovery(api, explain);
const oxEventPanel = onChannel('ox-event', setupOXEvent);
const colosseumPanel = onChannel('colosseum', setupColosseum);
const premiumPanel = setupPremiumShop(api, explain);
const npcEditorPanel = setupNPCEditor(api, explain);
const moderationPanel = setupPlayerModeration(api, explain);
const teleportPanel = setupPlayerTeleport(api, explain);
const accountPanel = setupAccountPage(api, explain);
const sanctionsPanel = setupSanctions(api, explain, account => { selectAccount(account, { scrollTo: 'sanctions' }); });
const passwordLinkPanel = setupPasswordLink(api, explain);
const noticesPanel = setupStaffNotices(api, explain);
const maintenancePanel = setupMaintenance(api, explain);
const auditPanel = setupAuditLog(api, explain);
const economyPanel = setupEconomyHistory(api, explain);
const activityPanel = setupPlayerActivity(api, explain);
const runtimePanel = setupRuntimeCharts(api, explain);
function selectAccount(rawAccount: string, options?: { summary?: AccountSummary; scrollTo?: 'account' | 'sanctions' }) {
  const normalized = rawAccount.trim().toLowerCase();
  if (!/^[a-z0-9]{1,12}$/.test(normalized)) return false;
  const lockedBySanctions = sanctionsPanel.unresolvedAccount();
  const lockedByAccount = accountPanel.unresolvedAccount();
  const locked = lockedBySanctions || lockedByAccount;
  if (locked && locked !== normalized) {
    sanctionsPanel.holdTarget(locked);
    if (lockedByAccount) accountPanel.holdTarget(locked);
    return false;
  }
  const scrollTo = options?.scrollTo ?? 'account';
  sanctionsPanel.open(normalized, { scroll: scrollTo === 'sanctions' });
  accountPanel.open(normalized, options?.summary, { scroll: scrollTo === 'account' });
  return true;
}
const storagePanel = setupPlayerStorage(api, explain);
const logsPanel = setupServerLogs(api, explain);
const worldPanel = setupWorldMap(api, explain, uid => { el<HTMLInputElement>('search').value = uid; void query(0, uid); document.getElementById('players')?.scrollIntoView({ block: 'start' }); });
const instancesPanel = setupInstances(api, explain, (x, y) => worldPanel.focus(x, y));
const contentPanel = setupContentIndex(api, explain);
const hasCapability = (...caps: string[]) =>
  !session?.capabilities || caps.some(cap => session?.capabilities?.includes(cap));
const canSearchDirectory = () => !!session?.authenticated && hasCapability('moderation.player.search');
function currentFragment() {
  const raw = (window.location.hash || '').replace(/^#/, '');
  if (!raw) return '';
  try { return decodeURIComponent(raw); } catch { return raw; }
}
function afterLayout(fn: () => void) {
  if (typeof window.requestAnimationFrame === 'function') window.requestAnimationFrame(() => fn());
  else queueMicrotask(fn);
}
function syncSectionNavigation(restoreTarget: boolean) {
  const fragment = currentFragment();
  const links = Array.from(document.querySelectorAll<HTMLAnchorElement>('.nav-link'));
  const matched = fragment ? links.find(link => link.getAttribute('href') === `#${fragment}`) : undefined;
  const activeLink = matched ?? (!fragment ? (links.find(link => link.getAttribute('href') === '#overview') ?? links[0]) : undefined);
  for (const item of links) {
    const selected = item === activeLink;
    item.classList.toggle('active', selected);
    if (selected) item.setAttribute('aria-current', 'location');
    else item.removeAttribute('aria-current');
  }
  if (!restoreTarget || !session?.authenticated || el('dashboard').hidden) return;
  const targetId = fragment || 'overview';
  const token = ++navScrollToken;
  afterLayout(() => {
    if (token !== navScrollToken || !session?.authenticated || el('dashboard').hidden) return;
    activeLink?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
    document.getElementById(targetId)?.scrollIntoView?.({ block: 'start' });
  });
}
function refreshStaffOps() {
  if (hasCapability('server.notice')) void noticesPanel.refresh();
  if (hasCapability('server.shutdown')) void maintenancePanel.refresh();
  if (hasCapability('server.status')) void runtimePanel.refresh();
  if (hasCapability('operations.logs.read')) void logsPanel.refreshBackups();
}
function refreshAuthorizedPanels(nextOffset = 0, dirCursor = directoryCursor) {
  if (hasCapability('server.status', 'moderation.player.search')) void query(nextOffset);
  if (canSearchDirectory()) void loadDirectory(dirCursor);
  if (hasCapability('game.event.global-drop')) void globalDropPanel.refresh();
  if (hasCapability('game.event.quiz')) void quizPanel.refresh();
  if (hasCapability('game.boss.summon')) void bossesPanel.refresh();
  if (hasCapability('game.world.pvp-door')) void pvpDoorPanel.refresh();
  if (hasCapability('game.persistence.recovery')) void recoveryPanel.refresh();
  if (hasCapability('game.event.ox')) void oxEventPanel.refresh();
  if (hasCapability('game.event.colosseum')) void colosseumPanel.refresh();
  if (hasCapability('economy.premium.catalog')) void premiumPanel.refresh();
  if (hasCapability('content.npc.shop')) void npcEditorPanel.refresh();
  refreshStaffOps();
}
function showSession() {
  const authenticated = session?.authenticated ?? false;
  const dashboard = el('dashboard');
  const wasHidden = dashboard.hidden;
  el<HTMLButtonElement>('account-create-submit').disabled = !authenticated;
  el('login').hidden = authenticated;
  dashboard.hidden = !authenticated;
  el('staff-navigation').hidden = !authenticated;
  text('access-badge', authenticated ? `Equipe / ${session!.account}` : 'Acesso restrito');
  if (authenticated) {
    text('session-account', session!.account);
    text('session-expiry', `Vence em ${date(session!.expiresAt)} · ou com 15 min sem uso`);
    syncSectionNavigation(wasHidden && Boolean(currentFragment()));
  } else {
    text('session-account', '—');
    text('session-expiry', '—');
  }
}
function resetControl(control: HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement) {
  if (typeof control.setCustomValidity === 'function') control.setCustomValidity('');
  if (control.form) return;
  if ('options' in control) {
    const options = Array.from(control.options ?? []);
    const chosen = options.find(opt => opt.defaultSelected) ?? options[0];
    control.value = chosen ? chosen.value : '';
  } else if ('checked' in control && (control.type === 'checkbox' || control.type === 'radio')) {
    control.checked = Boolean(control.defaultChecked);
  } else {
    control.value = control.defaultValue ?? '';
  }
}
function resetDashboardControls() {
  const dashboard = el('dashboard');
  for (const form of dashboard.querySelectorAll<HTMLFormElement>('form')) form.reset();
  for (const control of dashboard.querySelectorAll<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>('input, select, textarea')) {
    resetControl(control);
  }
}
function resetLoginForm() {
  const form = el<HTMLFormElement>('login-form');
  form.reset();
  for (const id of ['username', 'password', 'adminPin']) {
    const input = el<HTMLInputElement>(id);
    if (typeof input.setCustomValidity === 'function') input.setCustomValidity('');
    input.value = '';
  }
}
function resetSnapshot(clearLogin = false) {
  sessionGeneration++;
  initRequest++;
  initPending = false;
  overviewRequest++;
  directoryRequest++;
  persistentRequest++;
  accountCreateRequest++;
  accountCreateDraft++;
  navScrollToken++;
  overviewBusy = undefined;
  directoryBusy = undefined;
  accountCreateBusy = undefined;

  resetDashboardControls();
  if (clearLogin) resetLoginForm();

  text('session-account', '—');
  text('session-expiry', '—');
  text('account-create-message', 'A conta pode entrar no jogo assim que for criada.');
  text('filter-message', 'Os filtros valem junto com a busca. Uma área precisa de X, Y e raio.');
  const donateLedger = document.getElementById('donate-ledger');
  if (donateLedger) {
    const cell = document.createElement('td'); cell.colSpan = 5; cell.className = 'empty'; cell.textContent = 'Nenhuma conta escolhida.';
    const row = document.createElement('tr'); row.append(cell); donateLedger.replaceChildren(row);
  }
  const eventReserved = document.getElementById('event-reserved'); if (eventReserved) eventReserved.textContent = '—';
  const loginsNote = document.getElementById('account-logins-note'); if (loginsNote) loginsNote.textContent = 'Últimas 50 entradas aceitas no jogo, guardadas por 90 dias.';
  const runtimeBreaker = document.getElementById('runtime-breaker'); if (runtimeBreaker) runtimeBreaker.textContent = '';

  for (const panel of [
    globalDropPanel, quizPanel, bossesPanel, pvpDoorPanel, recoveryPanel, oxEventPanel,
    colosseumPanel, premiumPanel, npcEditorPanel, moderationPanel, teleportPanel, sanctionsPanel,
    passwordLinkPanel, noticesPanel, maintenancePanel, auditPanel, economyPanel, activityPanel, runtimePanel, accountPanel, storagePanel,
    logsPanel, worldPanel, instancesPanel, contentPanel,
  ]) {
    try { panel.reset(); } catch { /* isolate one panel reset failure */ }
  }

  snapshot = undefined; offset = 0; search = ''; filters = {};
  for (const id of Object.values(filterInputs)) el<HTMLInputElement>(id).value = '';
  closeInspector();
  el<HTMLInputElement>('search').value = '';
  el<HTMLButtonElement>('refresh').disabled = false;
  for (const id of ['metric-online','metric-auth','metric-mobs','metric-queue','world-uptime','world-tick','world-lag','diagnostics-asof','postgres-queue','persistence-failures','world-panics','player-count','snapshot-time']) text(id,'—');
  text('world-state','Não consultado');
  text('snapshot-state','Aguardando consulta');
  text('snapshot-detail','Use Atualizar dados. Não há atualização automática.');
  el('snapshot-banner').classList.remove('error');
  emptyRows('Nenhuma consulta feita.');
  updatePagination();
  resetDirectory();
}
async function init() {
  const ownSession = sessionGeneration;
  const requestId = ++initRequest;
  initPending = true;
  updateLogin();
  try {
    const nextSession = await api<Session>('/auth/session');
    if (ownSession !== sessionGeneration || requestId !== initRequest) return;
    session = nextSession;
    loginReady = true;
    showSession(); text('login-message', challengeError);
    if (session.authenticated) { refreshAuthorizedPanels(0, ''); }
  } catch (error) {
    if (ownSession !== sessionGeneration || requestId !== initRequest) return;
    session = undefined; loginReady = true; showSession(); text('login-message', explain(error));
  } finally {
    if (ownSession === sessionGeneration && requestId === initRequest) {
      initPending = false;
      updateLogin();
      el<HTMLButtonElement>('account-create-submit').disabled = !session?.authenticated;
    }
  }
}
function emptyRows(message: string) {
  const cell = document.createElement('td'); cell.colSpan = 6; cell.className = 'empty'; cell.textContent = message;
  const row = document.createElement('tr'); row.append(cell); el('player-rows').replaceChildren(row);
}
function closeInspector() {
  inspectedUID = undefined;
  persistentRequest++;
  el('player-inspector').hidden = true;
  for (const id of ['inspector-name','inspector-account','inspector-uid','inspector-session','inspector-class-level','inspector-hp','inspector-mp','inspector-guild','inspector-party','inspector-position','inspector-asof']) text(id,'—');
  clearPersistent();
}
function clearPersistent(state = 'Aguardando consulta') {
  text('persistent-state',state); text('persistent-asof','—');
  for (const id of ['persistent-class-level','persistent-evolution','persistent-hp','persistent-mp','persistent-attack','persistent-defense','persistent-attributes','persistent-points','persistent-position','persistent-gold','persistent-exp','persistent-cp']) text(id,'—');
}
function renderPersistent(player: PersistentPlayer) {
  text('persistent-state','Consulta concluída'); text('persistent-asof',date(player.asOf));
  text('persistent-class-level',`ID ${player.class} · nível ${player.level}`);
  text('persistent-evolution',player.evolution || 'mortal');
  text('persistent-hp',`${player.hp} / ${player.maxHp}`); text('persistent-mp',`${player.mp} / ${player.maxMp}`);
  text('persistent-attack',`${player.attack} / ${player.magicAttack}`); text('persistent-defense',player.defense);
  text('persistent-attributes',`${player.str} / ${player.int} / ${player.dex} / ${player.con}`);
  text('persistent-points',`${player.statusPoints} / ${player.masteryPoints} / ${player.skillPoints}`);
  text('persistent-position',`${player.x}, ${player.y}`); text('persistent-gold',player.gold.toLocaleString('pt-BR'));
  text('persistent-exp',`${player.exp.toLocaleString('pt-BR')} / ${player.hold.toLocaleString('pt-BR')}`); text('persistent-cp',player.cp);
}
async function loadPersistent(player: Player) {
  const ownSession = sessionGeneration;
  const requestId = ++persistentRequest;
  clearPersistent('Consultando o PostgreSQL…');
  try {
    const params = new URLSearchParams({account: player.account});
    const value = await api<PersistentPlayer>(`/staff/players/${encodeURIComponent(player.uid)}/persistent?${params}`);
    if (ownSession !== sessionGeneration || requestId !== persistentRequest || inspectedUID !== player.uid) return;
    if (value.version !== 1 || value.uid !== player.uid || value.account.toLowerCase() !== player.account.toLowerCase()) throw new Error('Invalid persistent state');
    renderPersistent(value);
  } catch (error) {
    if (ownSession !== sessionGeneration || requestId !== persistentRequest || inspectedUID !== player.uid) return;
    if (handleSessionLoss(error, ownSession)) return;
    clearPersistent(explain(error));
  }
}
function showInspector(player: Player, asOf = snapshot?.asOf) {
  inspectedUID = player.uid;
  text('inspector-name',player.name);
  text('inspector-account',player.account);
  text('inspector-uid',player.uid);
  text('inspector-session',player.sessionId || '—');
  text('inspector-class-level',`ID ${player.class} · nível ${player.level}`);
  text('inspector-hp',`${player.hp} / ${player.maxHp}`);
  text('inspector-mp',`${player.mp} / ${player.maxMp}`);
  text('inspector-guild',player.guildId ? `ID ${player.guildId} · posto ${player.guildRank}` : 'Sem guild');
  text('inspector-party',player.partySize ? `${player.partySize} membro${player.partySize === 1 ? '' : 's'}` : 'Sem grupo');
  text('inspector-position',`${player.x}, ${player.y}`);
  text('inspector-asof',asOf ? date(asOf) : '—');
  el('player-inspector').hidden = false;
  storagePanel.show(player.uid,player.account);
  void loadPersistent(player);
}
function render(data: Overview) {
  text('metric-online',data.online); text('metric-auth',data.authenticated); text('metric-mobs',data.mobs); text('metric-queue',data.queueDepth);
  text('world-state',data.state === 'running' ? 'Funcionando' : 'Em manutenção');
  text('world-uptime',`${Math.floor(data.uptimeSeconds / 3600)}h ${Math.floor(data.uptimeSeconds % 3600 / 60)}min`);
  text('world-tick',`${(data.tickMicros / 1000).toFixed(2)} ms`); text('world-lag',`${(data.lagMicros / 1000).toFixed(2)} ms`);
  text('diagnostics-asof',date(data.diagnostics.asOf)); text('postgres-queue',data.diagnostics.postgresQueueDepth);
  text('persistence-failures',data.diagnostics.persistenceFailures); text('world-panics',data.diagnostics.panics);
  text('snapshot-state',data.partial ? channelCopy.partial : 'Consulta concluída');
  text('snapshot-detail',data.partial ? channelCopy.partialDetail : 'Dados do momento da leitura. Atualize para ler de novo.');
  text('snapshot-time',date(data.asOf));
  el('snapshot-banner').classList.remove('error'); text('player-count',data.matched);
  const rows = data.players.map(player => {
    const row = document.createElement('tr');
    const name = document.createElement('td'); name.textContent = player.name;
    const uid = document.createElement('small'); uid.textContent = player.uid; name.append(uid); row.append(name);
    // Unknown class IDs remain visible rather than guessing a legacy class mapping.
    for (const value of [player.account,`ID ${player.class}`,String(player.level),`${player.x}, ${player.y}`]) {
      const cell = document.createElement('td'); cell.textContent = value; row.append(cell);
    }
    const action = document.createElement('td');
    const inspect = document.createElement('button'); inspect.type = 'button'; inspect.className = 'button subtle inspector-open'; inspect.textContent = 'Detalhes';
    inspect.setAttribute('aria-controls','player-inspector'); inspect.addEventListener('click',() => showInspector(player,data.asOf)); action.append(inspect); row.append(action);
    const kick = document.createElement('button'); kick.type = 'button'; kick.className = 'button subtle'; kick.textContent = 'Desconectar';
    kick.setAttribute('aria-controls','moderation'); kick.addEventListener('click',() => moderationPanel.select(player,data.moderationEpoch)); action.append(kick);
    const teleport = document.createElement('button'); teleport.type = 'button'; teleport.className = 'button subtle'; teleport.textContent = 'Teleportar';
    teleport.setAttribute('aria-controls','player-teleport'); teleport.addEventListener('click',() => teleportPanel.select(player,data.moderationEpoch)); action.append(teleport);
    const message = document.createElement('button'); message.type = 'button'; message.className = 'button subtle'; message.textContent = 'Mensagem';
    message.setAttribute('aria-controls','notices'); message.addEventListener('click',() => noticesPanel.selectPlayer(player,data.moderationEpoch)); action.append(message);
    const sanction = document.createElement('button'); sanction.type = 'button'; sanction.className = 'button subtle'; sanction.textContent = 'Conta';
    const locate = document.createElement('button'); locate.type = 'button'; locate.className = 'button subtle'; locate.textContent = 'Mapa';
    locate.setAttribute('aria-controls','world'); locate.addEventListener('click',() => worldPanel.focus(player.x,player.y)); action.append(locate);
    sanction.setAttribute('aria-controls','account'); sanction.addEventListener('click',() => { selectAccount(player.account, { scrollTo: 'account' }); }); action.append(sanction);
    return row;
  });
  if (rows.length) el('player-rows').replaceChildren(...rows);
  else if (data.partial) emptyRows(channelCopy.partialEmpty);
  else emptyRows(data.matched ? 'Esta página está vazia. Recomece a busca pela primeira página.' : 'Nenhum jogador online encontrado nesta busca.');
  if (inspectedUID) {
    const current = data.players.find(player => player.uid === inspectedUID);
    if (current) showInspector(current,data.asOf); else closeInspector();
  }
  updatePagination();
}
function updatePagination() {
  const busy = isOverviewBusy();
  el<HTMLButtonElement>('previous').disabled = busy || !snapshot || offset === 0;
  el<HTMLButtonElement>('next').disabled = busy || !snapshot?.hasMore;
  text('page-info',snapshot ? `${snapshot.players.length ? offset + 1 : 0}–${offset + snapshot.players.length} de ${snapshot.matched} · Cada página faz uma nova consulta` : 'Até 50 jogadores por consulta · Ordem por UID');
}
function emptyDirectory(message: string) {
  const cell = document.createElement('td'); cell.colSpan = 5; cell.className = 'empty'; cell.textContent = message;
  const row = document.createElement('tr'); row.append(cell); el('account-directory-rows').replaceChildren(row);
}
function resetDirectory() {
  directoryRequest++;
  directorySnapshot = undefined;
  directorySearch = '';
  directoryCursor = '';
  directoryHistory = [];
  directoryBusy = undefined;
  el<HTMLInputElement>('account-directory-search').value = '';
  text('account-directory-status','Aguardando consulta.');
  text('account-directory-page','Até 20 contas por consulta · Ordem por conta');
  emptyDirectory('Nenhuma consulta feita.');
  updateDirectoryPagination();
}
function updateDirectoryPagination() {
  const busy = isDirectoryBusy();
  el<HTMLButtonElement>('account-directory-previous').disabled = busy || directoryHistory.length === 0;
  el<HTMLButtonElement>('account-directory-next').disabled = busy || !directorySnapshot?.nextCursor;
}
function characterSummary(account: AccountSummary) {
  const cell = document.createElement('td');
  if (!account.characters.length) {
    cell.textContent = 'Sem personagens';
    cell.className = 'account-characters-empty';
    return cell;
  }
  const list = document.createElement('div'); list.className = 'account-characters';
  for (const character of account.characters) {
    const item = document.createElement('div'); item.className = 'account-character';
    const name = document.createElement('strong'); name.textContent = character.name;
    const details = document.createElement('small');
    details.textContent = `posição ${character.slot + 1} · classe ${character.class} · nível ${character.level} · ${character.evolution || 'mortal'}`;
    item.append(name,details); list.append(item);
  }
  cell.append(list);
  return cell;
}
function renderDirectory(data: AccountDirectory) {
  const rows = data.accounts.map(account => {
    const row = document.createElement('tr');
    const username = document.createElement('td'); username.textContent = account.username;
    const created = document.createElement('small'); created.textContent = `Criada em ${date(account.createdAt)}`; username.append(created);
    const presence = document.createElement('td');
    const badge = document.createElement('span');
    const status = account.online ? 'online' : data.presenceAvailable ? 'offline' : 'unknown';
    badge.className = `presence-badge ${status}`;
    badge.textContent = channelCopy.presence[status]; presence.append(badge);
    const updated = document.createElement('td'); updated.textContent = date(account.updatedAt);
    const actions = document.createElement('td');
    const sanctions = document.createElement('button'); sanctions.type = 'button'; sanctions.className = 'button subtle'; sanctions.textContent = 'Abrir conta';
    sanctions.setAttribute('aria-controls','account'); sanctions.addEventListener('click',() => { selectAccount(account.username, { summary: account, scrollTo: 'account' }); }); actions.append(sanctions);
    row.append(username,presence,characterSummary(account),updated,actions);
    return row;
  });
  if (rows.length) el('account-directory-rows').replaceChildren(...rows);
  else emptyDirectory('Nenhuma conta encontrada nesta busca.');
  text('account-directory-status', data.presenceAvailable
    ? `Dados salvos lidos em ${date(data.asOf)}. O servidor confirmou a presença.`
    : `${date(data.asOf)}. ${channelCopy.incompletePresence}`);
  text('account-directory-page', `${data.accounts.length} conta${data.accounts.length === 1 ? '' : 's'} nesta página`);
  updateDirectoryPagination();
}
async function loadDirectory(nextCursor = directoryCursor, nextSearch = directorySearch, history = directoryHistory) {
  if (isDirectoryBusy()) return;
  const ownSession = sessionGeneration;
  const requestId = ++directoryRequest;
  directoryBusy = { session: ownSession, request: requestId };
  updateDirectoryPagination(); text('account-directory-status','Consultando contas no PostgreSQL…');
  try {
    const params = new URLSearchParams({search: nextSearch,cursor: nextCursor,limit: '20'});
    const value = await api<AccountDirectory>(`/staff/accounts?${params}`);
    if (ownSession !== sessionGeneration || requestId !== directoryRequest) return;
    if (value.version !== 1 || !value.asOf || !Array.isArray(value.accounts) || value.accounts.length > 20) throw new APIError(200,'invalid_snapshot');
    directorySnapshot = value; directorySearch = nextSearch; directoryCursor = nextCursor; directoryHistory = history; renderDirectory(value);
  } catch (error) {
    if (ownSession !== sessionGeneration || requestId !== directoryRequest) return;
    if (handleSessionLoss(error, ownSession)) return;
    text('account-directory-status',explain(error));
  } finally {
    if (ownSession === sessionGeneration && requestId === directoryRequest) {
      directoryBusy = undefined;
      updateDirectoryPagination();
    }
  }
}
async function query(nextOffset = 0, nextSearch = search, nextFilters = filters) {
  if (isOverviewBusy()) return;
  const ownSession = sessionGeneration;
  const requestId = ++overviewRequest;
  overviewBusy = { session: ownSession, request: requestId };
  el<HTMLButtonElement>('refresh').disabled = true; updatePagination();
  text('snapshot-state','Consultando o servidor…');
  text('snapshot-detail',snapshot ? 'Os dados anteriores continuam na tela até a resposta chegar.' : 'Aguardando a leitura do mundo.');
  try {
    const value = await api<Overview>(`/staff/overview?${new URLSearchParams({search: nextSearch,offset: String(nextOffset),...nextFilters})}`);
    if (ownSession !== sessionGeneration || requestId !== overviewRequest) return;
    if (value.version !== 1 || value.diagnostics?.version !== 1 || !value.diagnostics.asOf || !Array.isArray(value.players) || value.players.length > 50 || !['running','maintenance'].includes(value.state)) throw new APIError(200, 'invalid_snapshot');
    snapshot = value; offset = value.offset; search = nextSearch; filters = nextFilters; render(value);
  } catch (error) {
    if (ownSession !== sessionGeneration || requestId !== overviewRequest) return;
    if (handleSessionLoss(error, ownSession)) return;
    el('snapshot-banner').classList.add('error');
    text('snapshot-state',snapshot ? 'A consulta falhou · dados anteriores' : 'Dados indisponíveis');
    text('snapshot-detail',explain(error));
  } finally {
    if (ownSession === sessionGeneration && requestId === overviewRequest) {
      overviewBusy = undefined;
      el<HTMLButtonElement>('refresh').disabled = false;
      updatePagination();
    }
  }
}
const clearPasswordMismatch = () => {
  el<HTMLInputElement>('new-account-password').setCustomValidity('');
  el<HTMLInputElement>('new-account-confirmation').setCustomValidity('');
};
el<HTMLFormElement>('account-create-form').addEventListener('submit', async event => {
  event.preventDefault();
  const button = el<HTMLButtonElement>('account-create-submit');
  if (isAccountCreateBusy() || button.disabled || !session?.authenticated) return;
  const username = el<HTMLInputElement>('new-account-username');
  const password = el<HTMLInputElement>('new-account-password');
  const confirmation = el<HTMLInputElement>('new-account-confirmation');
  const pin = el<HTMLInputElement>('new-account-pin');
  clearPasswordMismatch();
  if (password.value !== confirmation.value) {
    confirmation.setCustomValidity('As senhas não são iguais.');
    confirmation.reportValidity();
    return;
  }
  const ownSession = sessionGeneration;
  const ownDraft = accountCreateDraft;
  const requestId = ++accountCreateRequest;
  const payload = {
    username: username.value,
    password: password.value,
    passwordConfirmation: confirmation.value,
    adminPin: pin.value,
  };
  password.value = '';
  confirmation.value = '';
  pin.value = '';
  accountCreateBusy = { session: ownSession, request: requestId };
  button.disabled = true;
  text('account-create-message','Criando a conta com segurança…');
  try {
    const result = await api<AccountCreateResponse>('/accounts','POST',payload);
    if (ownSession !== sessionGeneration || requestId !== accountCreateRequest) return;
    if (ownDraft === accountCreateDraft) {
      el<HTMLFormElement>('account-create-form').reset();
      clearPasswordMismatch();
    }
    text('account-create-message',`Conta ${result.username} criada. Ela já pode entrar no jogo.`);
    if (canSearchDirectory()) void loadDirectory('',directorySearch,[]);
  } catch (error) {
    if (ownSession !== sessionGeneration || requestId !== accountCreateRequest) return;
    if (handleSessionLoss(error, ownSession)) return;
    text('account-create-message', ownDraft === accountCreateDraft ? explain(error) : '');
  } finally {
    if (ownSession === sessionGeneration && requestId === accountCreateRequest) {
      accountCreateBusy = undefined;
      button.disabled = !session?.authenticated;
    }
  }
});
el<HTMLInputElement>('new-account-username').addEventListener('input', () => { accountCreateDraft++; });
el<HTMLInputElement>('new-account-password').addEventListener('input', () => { accountCreateDraft++; clearPasswordMismatch(); });
el<HTMLInputElement>('new-account-confirmation').addEventListener('input', () => { accountCreateDraft++; clearPasswordMismatch(); });
el<HTMLInputElement>('new-account-pin').addEventListener('input', () => { accountCreateDraft++; });
el<HTMLFormElement>('login-form').addEventListener('submit', async event => {
  event.preventDefault(); const button = el<HTMLButtonElement>('login-submit');
  if (button.disabled || !loginChallenge.token || loginSubmitting) return;
  const usernameInput = el<HTMLInputElement>('username');
  const passwordInput = el<HTMLInputElement>('password');
  const pinInput = el<HTMLInputElement>('adminPin');
  const credentials = {
    username: usernameInput.value,
    password: passwordInput.value,
    adminPin: pinInput.value,
    turnstileToken: loginChallenge.token,
  };
  passwordInput.value = '';
  pinInput.value = '';
  initRequest++; initPending = false;
  loginSubmitting = true; updateLogin();
  text('login-message','Conferindo os dados de acesso…');
  try {
    if (!session) session = await api<Session>('/auth/session');
    session = await api<Session>('/auth/login','POST',credentials);
    loginReady = true;
    resetSnapshot(true); showSession(); text('login-message', '');
    if (!currentFragment() || currentFragment() === 'overview') el<HTMLButtonElement>('refresh').focus();
    refreshAuthorizedPanels(0, '');
  } catch (error) {
    text('login-message',explain(error)); if (error instanceof APIError && error.code === 'invalid_csrf') session = undefined;
  } finally {
    passwordInput.value = ''; pinInput.value = ''; loginSubmitting = false; loginChallenge.reset(); updateLogin();
  }
});
el('logout').addEventListener('click',async () => {
  const button = el<HTMLButtonElement>('logout');
  const ownSession = sessionGeneration;
  button.disabled = true;
  try {
    await api('/auth/logout','POST',{});
    if (ownSession !== sessionGeneration) return;
    endSession('');
    await init();
  } catch(error) {
    if (ownSession !== sessionGeneration) return;
    if (isSessionLoss(error)) { endSession(''); await init(); }
    else {text('snapshot-state','Não foi possível encerrar a sessão');text('snapshot-detail',explain(error));el('snapshot-banner').classList.add('error');}
  } finally {button.disabled = false;}
});
el('refresh').addEventListener('click',() => { refreshAuthorizedPanels(0, directoryCursor); });
el<HTMLFormElement>('search-form').addEventListener('submit',event => {event.preventDefault();void query(0,el<HTMLInputElement>('search').value.trim());});
el<HTMLFormElement>('player-filter-form').addEventListener('submit',event => {
  event.preventDefault();
  const raw = Object.fromEntries(Object.entries(filterInputs).map(([name,id]) => [name,el<HTMLInputElement>(id).value]));
  const parsed = playerFilters(raw);
  if (!parsed.filters) { text('filter-message',parsed.error ?? 'Filtros inválidos.'); return; }
  text('filter-message',Object.keys(parsed.filters).length ? 'Filtros aplicados à próxima consulta.' : 'Nenhum filtro definido.');
  void query(0,el<HTMLInputElement>('search').value.trim(),parsed.filters);
});
el('filter-clear').addEventListener('click',() => {
  for (const id of Object.values(filterInputs)) el<HTMLInputElement>(id).value = '';
  text('filter-message','Filtros limpos.');
  void query(0,search,{});
});
el('previous').addEventListener('click',() => void query(Math.max(0,offset-50)));
el('next').addEventListener('click',() => void query(offset+50));
el('inspector-close').addEventListener('click',closeInspector);
el<HTMLFormElement>('account-directory-form').addEventListener('submit',event => {
  event.preventDefault();
  void loadDirectory('',el<HTMLInputElement>('account-directory-search').value.trim().toLowerCase(),[]);
});
el('account-directory-previous').addEventListener('click',() => {
  if (!directoryHistory.length) return;
  const history = directoryHistory.slice(0,-1);
  void loadDirectory(directoryHistory[directoryHistory.length-1] ?? '',directorySearch,history);
});
el('account-directory-next').addEventListener('click',() => {
  const next = directorySnapshot?.nextCursor;
  if (!next) return;
  void loadDirectory(next,directorySearch,[...directoryHistory,directoryCursor]);
});
window.addEventListener('hashchange', () => syncSectionNavigation(true));
window.addEventListener('popstate', () => syncSectionNavigation(true));
syncSectionNavigation(false);
void init();
void loginChallenge.start().catch(error => {
  challengeError = error instanceof Error ? error.message : 'Verificação humana indisponível.';
  text('login-message', challengeError);
});
