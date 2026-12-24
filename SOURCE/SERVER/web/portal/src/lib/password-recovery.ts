import { RegistrationChallenge } from './registration-challenge';
import { activePortalLocale } from './portal-locale';

const { t, lang } = activePortalLocale();
type API = <T>(path: string, body?: Record<string, string>) => Promise<T>;

function report(status: HTMLElement, text: string, error = false) {
  status.textContent = text;
  status.dataset.error = String(error);
}

// Asks for the message with the link. The answer is equal for every address.
export class PasswordRecovery {
  private busy = false;
  private challengeError = false;
  private challenge: RegistrationChallenge;
  constructor(private form: HTMLFormElement, private button: HTMLButtonElement, private status: HTMLElement,
    container: HTMLElement, private api: API, private ready: () => boolean) {
    this.challenge = new RegistrationChallenge(container, error => this.update(error));
    form.addEventListener('submit', event => { event.preventDefault(); void this.submit(); });
    void this.challenge.start().catch(error => this.update((error as Error).message));
  }
  update(error?: string) {
    this.button.disabled = !this.ready() || !this.challenge.token || this.busy;
    if (error) {
      this.challengeError = true;
      report(this.status, error, true);
    } else if (this.challenge.token && this.challengeError) {
      this.challengeError = false;
      report(this.status, '');
    }
  }
  async submit() {
    if (this.busy || !this.ready() || !this.challenge.token) return;
    const email = String(new FormData(this.form).get('email') ?? '');
    this.busy = this.button.disabled = true;
    report(this.status, t("Sending…"));
    try {
      await this.api('/password-reset', { email, locale: lang === 'pt-BR' ? 'pt' : 'en', turnstileToken: this.challenge.token });
      this.form.reset();
      report(this.status, t("If an account uses this address, we are sending a message with a link. It can take some minutes. Check the spam folder too."));
    } catch (error) {
      report(this.status, (error as Error).message, true);
    } finally {
      this.busy = false;
      this.challenge.reset();
    }
  }
}

// Uses the link once. The browser never sends the fragment by itself.
export class PasswordReset {
  private busy = false;
  private token: string;
  constructor(private form: HTMLFormElement, private button: HTMLButtonElement, private status: HTMLElement,
    private api: API, private ready: () => boolean) {
    this.token = /^#token=([0-9a-f]{64})$/.exec(location.hash)?.[1] ?? '';
    form.addEventListener('submit', event => { event.preventDefault(); void this.submit(); });
    if (!this.token) this.finish(t("Open the link from the email message to create a new password."), true);
  }
  update() { this.button.disabled = !this.ready() || !this.token || this.busy; }
  private finish(text: string, error = false) {
    this.token = '';
    this.form.hidden = true;
    history.replaceState(null, '', location.pathname);
    report(this.status, text, error);
  }
  async submit() {
    if (this.busy || !this.ready() || !this.token) return;
    const data = new FormData(this.form);
    const body: Record<string, string> = { token: this.token };
    for (const key of ['newPassword', 'newPasswordConfirmation']) body[key] = String(data.get(key) ?? '');
    if (body.newPassword !== body.newPasswordConfirmation) { report(this.status, t("passwords do not match"), true); return; }
    this.busy = this.button.disabled = true;
    report(this.status, t("Changing your password…"));
    try {
      const result = await this.api<{ username: string }>('/password-reset/complete', body);
      this.finish(t("Password changed for account {name}. Sign in with the new password.", { name: result.username }));
    } catch (error) {
      const { status: code, answered } = error as { status?: number; answered?: boolean };
      if (code === 410) this.finish((error as Error).message, true);
      // Without an answer from the API, the change can still be complete.
      else report(this.status, answered !== false && code !== undefined && (code < 500 || code === 503) ? (error as Error).message
        : t("Password change not confirmed; sign in with the new password, or with the previous one if it fails"), true);
    } finally {
      this.form.reset();
      this.busy = false;
      this.update();
    }
  }
}
