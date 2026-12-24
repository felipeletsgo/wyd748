import { RegistrationChallenge } from './registration-challenge';
import { AccountSessions, displayTime } from './account-sessions';
import { CharacterDetails } from './character-details';
import { ArchAdvisor } from './arch-advisor';
import { CelestialAdvisor } from './celestial-advisor';
import { SubCelestialAdvisor } from './subcelestial-advisor';
import { StorageView } from './storage-view';
import { GuildManager } from './guild-manager';
import { PasswordChange } from './password-change';
import { PasswordRecovery, PasswordReset } from './password-recovery';
import type { components } from './api.generated';
import { activePortalLocale } from './portal-locale';

const { t, numberLocale } = activePortalLocale();
type Session = { version: number; authenticated: boolean; username: string; csrf: string };
type Character = components['schemas']['PlayerProfileResponse']['profile']['characters'][number];
export class ApiError extends Error {
  readonly status: number | undefined;
  // False when a proxy answered without the API.
  readonly answered: boolean;
  constructor(message: string, status?: number, answered = true) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.answered = answered;
  }
}
const base = '/api/player/v1';
let session: Session | undefined;
let accountSessions: AccountSessions | undefined;
let characterDetails: CharacterDetails | undefined;
let inventoryView: StorageView | undefined;
let cargoView: StorageView | undefined;
let guildManager: GuildManager | undefined;
let passwordChange: PasswordChange | undefined;
let registrationChallenge: RegistrationChallenge | undefined;
let registrationSubmitting = false;
let registrationChallengeError = false;
let loginChallenge: RegistrationChallenge | undefined;
let loginSubmitting = false;
let loginChallengeError = false;
type PendingProfile =
  | { kind: 'ok'; revision: number; identity: Session; data: components['schemas']['PlayerProfileResponse'] }
  | { kind: 'error'; revision: number; identity: Session; error: unknown };
let profileRevision = 0;
let pendingProfile: PendingProfile | undefined;
let logoutRevision = 0;
let loggingOut = false;
function updateLogin(error?: string) {
  const button = document.querySelector<HTMLButtonElement>('#login-form button[type="submit"]');
  if (button) button.disabled = !session || !loginChallenge?.token || loginSubmitting;
  if (error) {
    loginChallengeError = true;
    status('login-status', error, true);
  } else if (loginChallenge?.token && loginChallengeError) {
    loginChallengeError = false;
    status('login-status', '');
  }
}
function updateRegistration(error?: string) {
  const button = document.querySelector<HTMLButtonElement>('#registration-form button[type="submit"]');
  if (button) button.disabled = !session || !registrationChallenge?.token || registrationSubmitting;
  if (error) {
    registrationChallengeError = true;
    status('registration-status', error, true);
  } else if (registrationChallenge?.token && registrationChallengeError) {
    registrationChallengeError = false;
    status('registration-status', '');
  }
}
function element<T extends HTMLElement>(id: string) { return document.getElementById(id) as T | null; }
function status(id: string, message: string, error = false) {
  const node = element(id); if (node) { node.textContent = message; node.dataset.error = String(error); }
}
function logoutStatus(msg: string, error = false) {
  status(element('logout-status') ? 'logout-status' : 'profile-status', msg, error);
}
async function api<T>(path: string, body?: Record<string, string>): Promise<T> {
  const requestSession = session;
  const response = await fetch(base + path, {
    method: body ? 'POST' : 'GET', credentials: 'same-origin', cache: 'no-store',
    headers: body ? { 'Content-Type': 'application/json', 'X-CSRF-Token': session?.csrf ?? '' } : {},
    body: body ? JSON.stringify(body) : undefined, signal: AbortSignal.timeout(8000),
  });
  let data: Record<string, unknown> | undefined;
  try {
    const parsed: unknown = await response.json();
    if (parsed && typeof parsed === 'object') data = parsed as Record<string, unknown>;
  } catch {
    data = undefined;
  }
  if (response.status === 401 && session?.authenticated && requestSession === session) {
    session = undefined;
    clearProfile();
    status('login-status', t("Your website session ended. Reload this page to sign in."), true);
    updateLogin();
  }
  if (!data) throw new ApiError(t("Service unavailable. Please try again later."), response.status, false);
  if (!response.ok) throw new ApiError(typeof data.error === 'string' ? t(data.error) : t("Service unavailable"), response.status);
  if (data.version !== 1) throw new ApiError(t("Unsupported API version"), response.status);
  return data as T;
}
function message(error: unknown): string {
  return error instanceof Error && error.name !== 'TimeoutError' && error.name !== 'TypeError' ? error.message : t("Connection unavailable. Please try again later.");
}
const classes = ['TransKnight', 'Foema', 'BeastMaster', 'Hunter'];
const evolutions: Record<string, string> = { mortal: 'Mortal', arch: 'Arch', celestial: 'Celestial', subcelestial: 'Subcelestial' };
function characters(id: string, rows: Character[]) {
  const target = element(id); if (!target) return;
  const fragment = document.createDocumentFragment();
  rows.slice(0, 4).forEach(character => {
    const row = document.createElement('tr');
    // Native persisted levels are zero-based. Names are always text, never HTML.
    const values = [character.name, classes[character.class] ?? t("Unknown"), String(character.level + 1), evolutions[character.evolution] ?? t("Unknown")];
    values.forEach((value, index) => {
      const cell = document.createElement('td');
      if (index === 0) {
        const button = document.createElement('button'); button.type = 'button'; button.className = 'character-link'; button.textContent = value;
        button.addEventListener('click', () => { void characterDetails?.load(character.slot, character.characterRef); }); cell.append(button);
      } else cell.textContent = value;
      row.append(cell);
    });
    fragment.append(row);
  });
  if (rows.length === 0) { const row = document.createElement('tr'); const cell = document.createElement('td'); cell.colSpan = 4; cell.className = 'empty-row'; cell.textContent = t("No characters yet. Create your first character in the game."); row.append(cell); fragment.append(row); }
  target.replaceChildren(fragment);
}
function renderProfile(data: components['schemas']['PlayerProfileResponse']) {
  const name = element('profile-username'); if (name) name.textContent = data.profile.username;
  const balance = element('profile-balance'); if (balance) balance.textContent = t("Cash: {amount}", { amount: data.profile.donate.toLocaleString(numberLocale) });
  characters('profile-characters', data.profile.characters);
  const created = element('profile-created'); if (created) created.textContent = t("Account created: {date}", { date: displayTime(data.profile.createdAt) });
  const asOf = element('profile-asof'); if (asOf) asOf.textContent = t("Saved account snapshot: {date}", { date: displayTime(data.profile.asOf) });
  status('profile-status', '');
  void guildManager?.load();
}
function applyPendingProfile(expectedIdentity: Session) {
  const pending = pendingProfile;
  pendingProfile = undefined;
  if (!pending || pending.revision !== profileRevision || pending.identity !== expectedIdentity || expectedIdentity !== session || !session?.authenticated) {
    return;
  }
  if (pending.kind === 'ok') renderProfile(pending.data);
  else status('profile-status', message(pending.error), true);
}
function clearProfile() {
  profileRevision++;
  pendingProfile = undefined;
  logoutRevision++;
  loggingOut = false;
  const loginPanel = element('login-panel'); const profilePanel = element('profile-panel');
  if (loginPanel) loginPanel.hidden = false;
  if (profilePanel) profilePanel.hidden = true;
  const logoutButton = element<HTMLButtonElement>('logout-button');
  if (logoutButton) {
    logoutButton.textContent = t("Logout");
    logoutButton.disabled = false;
  }
  for (const id of ['profile-username', 'profile-balance', 'profile-created', 'profile-asof', 'profile-status', 'logout-status', 'profile-characters']) {
    element(id)?.replaceChildren();
  }
  status('profile-status', '');
  if (element('logout-status')) status('logout-status', '');
  accountSessions?.clear();
  passwordChange?.clear();
  characterDetails?.clear();
  inventoryView?.clear(); cargoView?.clear();
  guildManager?.clear();
}
function reloadRoster() {
  characterDetails?.clear();
  element('profile-characters')?.replaceChildren();
  if (!loggingOut && session?.authenticated) void profile(true);
}

async function profile(rosterOnly = false) {
  const loginPanel = element('login-panel'); const profilePanel = element('profile-panel');
  if (!loginPanel || !profilePanel) return;
  if (!session?.authenticated) { clearProfile(); return; }
  const identity = session;
  const revision = ++profileRevision;
  pendingProfile = undefined;
  const logoutButton = element<HTMLButtonElement>('logout-button');
  if (logoutButton) {
    logoutButton.textContent = t("Logout");
    logoutButton.disabled = false;
  }
  if (element('logout-status')) status('logout-status', '');
  if (!rosterOnly) cargoView?.select(null);
  loginPanel.hidden = true; profilePanel.hidden = false;
  if (!rosterOnly) void accountSessions?.load();
  status('profile-status', t("Loading…"));
  try {
    const data = await api<components['schemas']['PlayerProfileResponse']>('/profile');
    if (revision !== profileRevision || identity !== session || !session?.authenticated) return;
    if (loggingOut) {
      pendingProfile = { kind: 'ok', revision, identity, data };
      return;
    }
    renderProfile(data);
  } catch (error) {
    if (revision !== profileRevision || identity !== session || !session?.authenticated) return;
    if (loggingOut) {
      pendingProfile = { kind: 'error', revision, identity, error };
      return;
    }
    status('profile-status', message(error), true);
  }
}
function connectForm(id: string, path: string, statusID: string) {
  const form = element<HTMLFormElement>(id); if (!form) return;
  form.addEventListener('submit', async event => {
    event.preventDefault();
    const button = form.querySelector<HTMLButtonElement>('button[type="submit"]');
    if (!session || !button || button.disabled) return;
    if (path === '/accounts' && !registrationChallenge?.token) {
      updateRegistration(t("Complete human verification before creating an account")); return;
    }
    if (path === '/login' && !loginChallenge?.token) { updateLogin(t("Complete human verification before signing in")); return; }
    const data = new FormData(form); const body: Record<string, string> = {};
    for (const key of ['username', 'password', 'passwordConfirmation', 'email']) { const value = data.get(key); if (typeof value === 'string') body[key] = value; }
    if (path === '/accounts') { body.turnstileToken = registrationChallenge!.token; registrationSubmitting = true; }
    if (path === '/login') { body.turnstileToken = loginChallenge!.token; loginSubmitting = true; }
    button.disabled = true; status(statusID, path === '/login' ? t("Signing in…") : t("Creating your account…"));
    try {
      const result = await api<Session>(path, body);
      if (path === '/login') { session = result; form.reset(); status(statusID, t("Signed in.")); await profile(); }
      else { form.reset(); status(statusID, t("Account created.")); }
    } catch (error) { status(statusID, message(error), true); }
    finally {
      form.querySelectorAll<HTMLInputElement>('input[type="password"]').forEach(input => { input.value = ''; });
      if (path === '/accounts') { registrationSubmitting = false; registrationChallenge?.reset(); updateRegistration(); }
      else { loginSubmitting = false; loginChallenge?.reset(); updateLogin(); }
    }
  });
}
async function initialize() {
  function storageView(prefix: string) {
    const disclosure = element<HTMLDetailsElement>(`${prefix}-view`), items = element(`${prefix}-items`);
    const summary = element(`${prefix}-summary`), timestamp = element(`${prefix}-asof`), status = element(`${prefix}-status`);
    const refresh = element<HTMLButtonElement>(`${prefix}-refresh`);
    if (disclosure && items && summary && timestamp && status && refresh) {
      return new StorageView(disclosure, items, summary, timestamp, status, refresh, api,
        () => session?.authenticated ? session.csrf : undefined, reloadRoster);
    }
  }
  inventoryView = storageView('inventory'); cargoView = storageView('cargo');
  const detailPanel = element('character-panel'), detailTitle = element('character-title'), detailStats = element('character-stats');
  const equipment = element('character-equipment'), detailTimestamp = element('character-asof'), detailStatus = element('character-status');
  const detailRefresh = element<HTMLButtonElement>('character-refresh');
  const progression = element<HTMLDetailsElement>('arch-advisor'), progressionChecks = element('arch-checks'), progressionStatus = element('arch-status');
  const advisor = progression && progressionChecks && progressionStatus ? new ArchAdvisor(progression, progressionChecks, progressionStatus) : undefined;
  const celestial = element<HTMLDetailsElement>('celestial-advisor'), celestialChecks = element('celestial-checks'), celestialStatus = element('celestial-status');
  const celestialAdvisor = celestial && celestialChecks && celestialStatus ? new CelestialAdvisor(celestial, celestialChecks, celestialStatus) : undefined;
  const subCelestial = element<HTMLDetailsElement>('subcelestial-advisor'), subChecks = element('subcelestial-checks'), subStatus = element('subcelestial-status');
  const subCelestialAdvisor = subCelestial && subChecks && subStatus ? new SubCelestialAdvisor(subCelestial, subChecks, subStatus) : undefined;
  if (detailPanel && detailTitle && detailStats && equipment && detailTimestamp && detailStatus && detailRefresh) {
    characterDetails = new CharacterDetails(detailPanel, detailTitle, detailStats, equipment, detailTimestamp, detailStatus, detailRefresh, api,
      () => session?.authenticated ? session.csrf : undefined, (slot, ref) => slot === undefined ? inventoryView?.clear() : inventoryView?.select(slot, ref), reloadRoster, advisor, celestialAdvisor, subCelestialAdvisor);
  }
  const guildPanel = element('guild-panel'), guildTitle = element('guild-title'), guildDetails = element('guild-details');
  const guildPreview = element<HTMLImageElement>('guild-mark'), guildForm = element<HTMLFormElement>('guild-mark-form');
  const guildFile = element<HTMLInputElement>('guild-mark-file'), guildRemove = element<HTMLButtonElement>('guild-mark-remove');
  const guildStatus = element('guild-status'), guildRetry = element<HTMLButtonElement>('guild-retry') ?? undefined;
  if (guildPanel && guildTitle && guildDetails && guildPreview && guildForm && guildFile && guildRemove && guildStatus) {
    guildManager = new GuildManager(guildPanel, guildTitle, guildDetails, guildPreview, guildForm, guildFile, guildRemove, guildStatus, api,
      guildRetry, () => session?.authenticated ? session.csrf : undefined);
  }
  const sessionList = element('account-sessions'); const sessionStatus = element('sessions-status');
  const refresh = element<HTMLButtonElement>('sessions-refresh'); const revokeAll = element<HTMLButtonElement>('sessions-revoke-all');
  if (sessionList && sessionStatus && refresh && revokeAll) {
    accountSessions = new AccountSessions(sessionList, sessionStatus, refresh, revokeAll, api,
      () => session?.authenticated ? session.csrf : undefined,
      () => { session = undefined; clearProfile(); location.reload(); });
  }
  const passwordForm = element<HTMLFormElement>('password-form'), passwordStatus = element('password-status');
  const passwordSubmit = element<HTMLButtonElement>('password-submit');
  if (passwordForm && passwordStatus && passwordSubmit) {
    passwordChange = new PasswordChange(passwordForm, passwordSubmit, passwordStatus, api,
      () => session?.authenticated ? session.csrf : undefined, () => { void accountSessions?.load(); });
  }
  const logoutButton = element<HTMLButtonElement>('logout-button');
  if (logoutButton) {
    logoutButton.textContent = t("Logout");
    logoutButton.addEventListener('click', async () => {
      const logoutIdentity = session;
      if (loggingOut || logoutButton.disabled || !logoutIdentity?.authenticated) return;
      const revision = ++logoutRevision;
      loggingOut = true;
      logoutButton.textContent = t("Logout");
      logoutButton.disabled = true;
      logoutStatus(t("Signing out…"));
      try {
        await api('/logout', {});
        if (revision !== logoutRevision || session !== logoutIdentity) return;
        session = undefined;
        clearProfile();
        location.reload();
      } catch (error) {
        if (revision === logoutRevision && session === logoutIdentity && session?.authenticated) {
          loggingOut = false;
          logoutStatus(message(error), true);
          logoutButton.textContent = t("Logout");
          logoutButton.disabled = false;
          applyPendingProfile(logoutIdentity);
        }
      } finally {
        if (revision === logoutRevision) loggingOut = false;
      }
    });
  }
  const loginContainer = element('login-challenge');
  if (loginContainer) {
    loginChallenge = new RegistrationChallenge(loginContainer, updateLogin);
    void loginChallenge.start().catch(error => updateLogin(message(error)));
  }
  const challenge = element('registration-challenge');
  if (challenge) {
    registrationChallenge = new RegistrationChallenge(challenge, updateRegistration);
    void registrationChallenge.start().catch(error => updateRegistration(message(error)));
  }
  const recoveryForm = element<HTMLFormElement>('recovery-form'), recoveryStatus = element('recovery-status'), recoveryContainer = element('recovery-challenge');
  const recoverySubmit = recoveryForm?.querySelector<HTMLButtonElement>('button[type="submit"]');
  const recovery = recoveryForm && recoveryStatus && recoveryContainer && recoverySubmit
    ? new PasswordRecovery(recoveryForm, recoverySubmit, recoveryStatus, recoveryContainer, api, () => !!session) : undefined;
  const resetForm = element<HTMLFormElement>('reset-form'), resetStatus = element('reset-status');
  const resetSubmit = resetForm?.querySelector<HTMLButtonElement>('button[type="submit"]');
  const reset = resetForm && resetStatus && resetSubmit
    ? new PasswordReset(resetForm, resetSubmit, resetStatus, api, () => !!session) : undefined;
  if (element('login-form') || element('registration-form') || recovery || reset) {
    try {
      session = await api<Session>('/session');
      updateLogin();
      updateRegistration();
      recovery?.update();
      reset?.update();
      connectForm('login-form', '/login', 'login-status'); connectForm('registration-form', '/accounts', 'registration-status');
      await profile();
    } catch (error) {
      if (!loginChallengeError) status('login-status', message(error), true);
      if (!registrationChallengeError) status('registration-status', message(error), true);
      status('recovery-status', message(error), true);
      status('reset-status', message(error), true);
    }
  }
}
void initialize();
