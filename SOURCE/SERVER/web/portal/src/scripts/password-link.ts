import type { components } from '../lib/api.generated';
import { type API, type Explain, el } from './panel';
type Link = components['schemas']['PasswordLink'];

export function setupPasswordLink(api: API, explain: Explain) {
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
    if (!/^[a-z0-9]{1,12}$/.test(account)) { status('Nome de conta inválido.'); return; }
    const own = ++generation;
    busy = button.disabled = true;
    status('Criando o link…');
    try {
      const link = await api<Link>(`/staff/accounts/${encodeURIComponent(account)}/password-link`, 'POST', {
        version: 1, language: el<HTMLSelectElement>('password-link-language').value, adminPin: pin.value,
      });
      if (own !== generation) return;
      if (link.version !== 1 || link.account !== account || !link.url) throw new Error('Invalid link response');
      url.value = link.url;
      el('password-link-result').hidden = false;
      status(`Link de ${account} criado. Ele vence às ${new Date(link.expiresAt).toLocaleTimeString('pt-BR')}.`);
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
