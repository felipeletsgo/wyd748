import type { components } from '../lib/api.generated';
type Link = components['schemas']['PasswordLink'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

export function setupPasswordLink(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const button = el<HTMLButtonElement>('password-link-submit');
  const url = el<HTMLInputElement>('password-link-url');
  let generation = 0; // A sign-out discards an answer that arrives later.
  let busy = false;
  const status = (text: string) => { el('password-link-status').textContent = text; };
  function hideLink() { url.value = ''; el('password-link-result').hidden = true; }

  el<HTMLFormElement>('password-link-form').addEventListener('submit', async event => {
    event.preventDefault();
    if (busy) return;
    const account = el<HTMLInputElement>('password-link-account').value.trim().toLowerCase();
    const pin = el<HTMLInputElement>('password-link-pin');
    hideLink();
    if (!/^[a-z0-9]{1,12}$/.test(account)) { status('Invalid account name.'); return; }
    const own = ++generation;
    busy = button.disabled = true;
    status('Creating link…');
    try {
      const link = await api<Link>(`/staff/accounts/${encodeURIComponent(account)}/password-link`, 'POST', {
        version: 1, language: el<HTMLSelectElement>('password-link-language').value, adminPin: pin.value,
      });
      if (own !== generation) return;
      if (link.version !== 1 || link.account !== account || !link.url) throw new Error('Invalid link response');
      url.value = link.url;
      el('password-link-result').hidden = false;
      status(`Link for ${account} created. It expires at ${new Date(link.expiresAt).toLocaleTimeString('en-US')}.`);
    } catch (error) {
      if (own === generation) status(explain(error));
    } finally {
      pin.value = '';
      if (own === generation) busy = button.disabled = false;
    }
  });
  url.addEventListener('focus', () => url.select());

  return {
    reset() {
      generation++;
      busy = button.disabled = false;
      el<HTMLFormElement>('password-link-form').reset();
      hideLink();
      status('');
    },
  };
}
