import { activePortalLocale } from './portal-locale';

const { t } = activePortalLocale();
type API = <T>(path: string, body?: Record<string, string>) => Promise<T>;

// One request at a time. The form never keeps a password after a request.
export class PasswordChange {
  private revision = 0;
  private busy = false;
  constructor(private form: HTMLFormElement, private button: HTMLButtonElement, private status: HTMLElement,
    private api: API, private identity: () => string | undefined, private changed: () => void) {
    form.addEventListener('submit', event => { event.preventDefault(); void this.submit(); });
  }
  clear() {
    this.revision++;
    this.busy = false;
    this.button.disabled = false;
    this.form.reset();
    this.report('');
  }
  private report(text: string, error = false) {
    this.status.textContent = text;
    this.status.dataset.error = String(error);
  }
  async submit() {
    const identity = this.identity();
    if (this.busy || !identity) return;
    const data = new FormData(this.form);
    const body: Record<string, string> = {};
    for (const key of ['currentPassword', 'newPassword', 'newPasswordConfirmation']) body[key] = String(data.get(key) ?? '');
    if (body.newPassword !== body.newPasswordConfirmation) { this.report(t("passwords do not match"), true); return; }
    const revision = ++this.revision;
    this.busy = this.button.disabled = true;
    this.report(t("Changing your password…"));
    try {
      await this.api('/password', body);
      if (revision !== this.revision || identity !== this.identity()) return;
      this.report(t("Password changed. Your other website sessions ended."));
      this.changed();
    } catch (error) {
      if (revision !== this.revision || identity !== this.identity()) return;
      // Without an answer from the API, the change can still be complete.
      const { status: code, answered: fromApi } = error as { status?: number; answered?: boolean };
      const answered = fromApi !== false && code !== undefined && (code < 500 || code === 503);
      this.report(answered ? (error as Error).message
        : t("Password change not confirmed; sign in with the new password, or with the previous one if it fails"), true);
    } finally {
      if (revision === this.revision) {
        this.form.reset();
        this.busy = this.button.disabled = false;
      }
    }
  }
}
