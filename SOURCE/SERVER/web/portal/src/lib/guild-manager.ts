import type { components } from './api.generated';
type API = <T>(path: string, body?: Record<string, string>) => Promise<T>;
type Management = components['schemas']['PlayerGuildManagement'];
type MarkResult = components['schemas']['PlayerGuildMarkResult'];

export type GuildLocale = 'en' | 'pt';
export type GuildPanelState = 'hidden' | 'absent' | 'unavailable' | 'member' | 'marks-disabled' | 'leader';

const localeTags: Record<GuildLocale, string> = { en: 'en-US', pt: 'pt-BR' };
const pluralRules: Record<GuildLocale, Intl.PluralRules> = {
  en: new Intl.PluralRules('en-US'),
  pt: new Intl.PluralRules('pt-BR'),
};
const guildMessages: Record<GuildLocale, {
  heading: string;
  selectGuild: string;
  changed: string;
  confirmSave: (name: string) => string;
  confirmRemove: (name: string) => string;
  headingNamed: (name: string) => string;
  ranks: Record<number, string>;
  memberOne: (count: string) => string;
  memberOther: (count: string) => string;
  fame: (value: string) => string;
  leaderOnly: string;
  marksDisabled: string;
  unavailable: string;
  loading: string;
  retry: string;
  chooseImage: string;
  imageTooLarge: string;
  sendingMark: string;
  markSaved: string;
  markSaveFailed: string;
  markRemoved: string;
  markRemoveFailed: string;
}> = {
  en: {
    selectGuild: 'Select guild',
    changed: 'Guild details changed. Reload the guild before trying again.',
    confirmSave: name => `Save this mark for ${name}?`,
    confirmRemove: name => `Remove the mark from ${name}?`,
    heading: 'Guild',
    headingNamed: name => `Guild: ${name}`,
    ranks: { 9: 'Leader', 8: 'Officer', 7: 'Officer', 6: 'Officer', 0: 'Member' },
    memberOne: count => `${count} member`,
    memberOther: count => `${count} members`,
    fame: value => `Fame ${value}`,
    leaderOnly: 'Only the guild leader can change the guild mark.',
    marksDisabled: 'Guild marks are currently disabled on this server.',
    unavailable: 'Guild information is temporarily unavailable. Try again.',
    loading: 'Loading guild…',
    retry: 'Retry',
    chooseImage: 'Choose an image first.',
    imageTooLarge: 'The image must be 64 KB or smaller.',
    sendingMark: 'Sending the guild mark…',
    markSaved: 'Guild mark saved. Players see it when their game loads your guild again.',
    markSaveFailed: 'The guild mark could not be saved.',
    markRemoved: 'Guild mark removed.',
    markRemoveFailed: 'The guild mark could not be removed.',
  },
  pt: {
    selectGuild: 'Selecionar guilda',
    changed: 'Os dados da guilda mudaram. Recarregue a guilda e tente novamente.',
    confirmSave: name => `Salvar este emblema para ${name}?`,
    confirmRemove: name => `Remover o emblema de ${name}?`,
    heading: 'Guilda',
    headingNamed: name => `Guilda: ${name}`,
    ranks: { 9: 'Líder', 8: 'Oficial', 7: 'Oficial', 6: 'Oficial', 0: 'Membro' },
    memberOne: count => `${count} membro`,
    memberOther: count => `${count} membros`,
    fame: value => `Fama ${value}`,
    leaderOnly: 'Somente o líder da guilda pode alterar o emblema da guilda.',
    marksDisabled: 'Os emblemas de guilda estão desativados neste servidor no momento.',
    unavailable: 'As informações da guilda estão temporariamente indisponíveis. Tente novamente.',
    loading: 'Carregando guilda…',
    retry: 'Tentar novamente',
    chooseImage: 'Escolha uma imagem primeiro.',
    imageTooLarge: 'A imagem deve ter 64 KB ou menos.',
    sendingMark: 'Enviando o emblema da guilda…',
    markSaved: 'Emblema da guilda salvo. Os jogadores o verão quando o jogo carregar sua guilda novamente.',
    markSaveFailed: 'Não foi possível salvar o emblema da guilda.',
    markRemoved: 'Emblema da guilda removido.',
    markRemoveFailed: 'Não foi possível remover o emblema da guilda.',
  },
};

// A ready-to-use 16x12, 24-bit BMP is stored as is; other images are converted
// by the server. 64 KB matches the server limit.
const maxBytes = 64 * 1024;

export function resolveGuildLocale(preferred?: string): GuildLocale {
  const docLang = typeof document !== 'undefined' ? document.documentElement?.lang?.trim() ?? '' : '';
  const navLang = typeof navigator !== 'undefined' ? navigator.language?.trim() ?? '' : '';
  const tag = (preferred?.trim() || docLang || navLang || 'en').toLowerCase();
  return tag === 'pt' || tag.startsWith('pt-') ? 'pt' : 'en';
}

export function formatGuildMemberCount(count: number, locale?: string): string {
  const lang = resolveGuildLocale(locale);
  const messages = guildMessages[lang] ?? guildMessages.en;
  const formatted = count.toLocaleString(localeTags[lang]);
  return pluralRules[lang].select(count) === 'one'
    ? messages.memberOne(formatted)
    : messages.memberOther(formatted);
}

function errorStatus(error: unknown): number | undefined {
  if (typeof error === 'object' && error !== null && 'status' in error) {
    const status = (error as { status?: unknown }).status;
    if (typeof status === 'number' && Number.isInteger(status)) return status;
  }
  return undefined;
}

function base64(bytes: Uint8Array): string {
  let binary = '';
  for (let i = 0; i < bytes.length; i += 0x8000) binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(binary);
}

export class GuildManager {
  private selection?: Management | undefined;
  private picker?: HTMLSelectElement | undefined;
  private revision = 0;
  private busy = false;
  private leader = false;
  private marksEnabled = false;
  private state: GuildPanelState = 'hidden';
  constructor(private panel: HTMLElement, private title: HTMLElement, private details: HTMLElement,
    private preview: HTMLImageElement, private form: HTMLFormElement, private file: HTMLInputElement,
    private remove: HTMLButtonElement, private status: HTMLElement, private api: API,
    private retry?: HTMLButtonElement | undefined,
    private identity: () => string | undefined = () => 'active',
    private locale?: string | undefined) {
    form.addEventListener('submit', event => { event.preventDefault(); void this.upload(); });
    remove.addEventListener('click', () => { void this.clearMark(); });
    if (retry) {
      retry.textContent = this.text().retry;
      retry.addEventListener('click', () => { if (!retry.disabled) void this.load(); });
    }
  }
  get panelState(): GuildPanelState { return this.state; }
  private setState(state: GuildPanelState) {
    this.state = state;
    this.panel.dataset.state = state;
  }
  private text() {
    const lang = resolveGuildLocale(this.locale);
    return guildMessages[lang] ?? guildMessages.en;
  }
  private clearControls() {
    this.selection = undefined;
    this.picker = undefined;
    this.leader = false;
    this.marksEnabled = false;
    this.title.textContent = this.text().heading;
    this.details.replaceChildren();
    this.preview.hidden = true;
    this.preview.removeAttribute('src');
    this.form.hidden = true;
    this.form.reset();
    this.remove.hidden = true;
    this.setBusy(false);
  }
  clear() {
    this.revision++;
    this.setState('hidden');
    this.panel.hidden = true;
    this.clearControls();
    if (this.retry) {
      this.retry.textContent = this.text().retry;
      this.retry.hidden = true;
      this.retry.disabled = false;
    }
    this.report('');
  }
  private report(text: string, error = false) {
    this.status.textContent = text;
    this.status.dataset.error = String(error);
  }
  private setBusy(value: boolean) {
    this.busy = value;
    if (this.picker) this.picker.disabled = value;
    this.form.querySelectorAll<HTMLButtonElement | HTMLInputElement>('button, input').forEach(control => { control.disabled = value; });
    this.remove.disabled = value;
  }
  private showMark(mark: MarkResult['mark']) {
    if (mark) {
      this.preview.src = `${mark.url}?target=${encodeURIComponent(this.selection?.target ?? "")}&v=${encodeURIComponent(mark.updatedAt)}`;
      this.preview.hidden = false;
    } else {
      this.preview.hidden = true;
      this.preview.removeAttribute('src');
    }
    this.remove.hidden = !this.leader || !this.marksEnabled || !mark;
  }
  async load(target = '') {
    const owner = this.identity();
    if (!owner) { this.clear(); return; }
    const revision = ++this.revision;
    this.setBusy(true);
    const t = this.text();
    if (this.retry && !this.retry.hidden) {
      this.retry.textContent = t.retry;
      this.retry.disabled = true;
      this.report(t.loading);
    }
    try {
      const data = await this.api<Management>(target ? `/guild?target=${encodeURIComponent(target)}` : '/guild');
      if (target && data.target !== target) throw new Error(t.changed);
      if (revision !== this.revision || owner !== this.identity()) return;
      const lang = resolveGuildLocale(this.locale);
      const loc = guildMessages[lang] ?? guildMessages.en;
      const memberCount = data.guild.members.length;
      this.clearControls();
      this.panel.hidden = false;
      if (this.retry) {
        this.retry.hidden = true;
        this.retry.disabled = false;
      }
      this.selection = data;
      this.leader = data.leader;
      this.marksEnabled = data.marksEnabled;
      this.title.textContent = loc.headingNamed(data.guild.name);
      const line = document.createElement('p');
      line.className = 'muted';
      const rank = loc.ranks[data.rank] ?? loc.ranks[0];
      const fame = data.guild.fame.toLocaleString(localeTags[lang]);
      line.textContent = `${data.character} · ${rank} · ${formatGuildMemberCount(memberCount, lang)} · ${loc.fame(fame)}`;
      this.details.replaceChildren(line);
      if (data.choices?.length > 1) {
        const picker = document.createElement('select');
        picker.setAttribute('aria-label', loc.selectGuild);
        for (const choice of data.choices) {
          const option = document.createElement('option');
          option.value = choice.target;
          option.textContent = `${choice.name} · ${choice.character}`;
          option.disabled = !choice.target;
          picker.append(option);
        }
        picker.value = data.target;
        picker.addEventListener('change', () => { if (!this.busy) void this.load(picker.value); });
        this.picker = picker;
        this.details.append(picker);
      }
      this.form.hidden = !data.leader || !data.marksEnabled;
      this.showMark(data.mark);
      if (!data.marksEnabled) {
        this.setState('marks-disabled');
        this.report(loc.marksDisabled);
      } else if (!data.leader) {
        this.setState('member');
        this.report(loc.leaderOnly);
      } else {
        this.setState('leader');
        this.report('');
      }
    } catch (error) {
      if (revision !== this.revision || owner !== this.identity()) return;
      const status = errorStatus(error);
      if (status === 404 || status === 401) {
        this.clearControls();
        this.panel.hidden = true;
        if (this.retry) {
          this.retry.hidden = true;
          this.retry.disabled = false;
        }
        this.setState(status === 404 ? 'absent' : 'hidden');
        this.report('');
        return;
      }
      const loc = this.text();
      this.clearControls();
      this.panel.hidden = false;
      this.setState('unavailable');
      if (this.retry) {
        this.retry.textContent = loc.retry;
        this.retry.hidden = false;
        this.retry.disabled = false;
      }
      this.report(loc.unavailable, true);
    }
  }
  private rejectChange(error: unknown, fallback: string) {
    if (errorStatus(error) === 409 || errorStatus(error) === 403 || (error instanceof Error && error.message === this.text().changed)) {
      this.clearControls();
      this.setState('unavailable');
      if (this.retry) { this.retry.hidden = false; this.retry.disabled = false; }
      this.report(this.text().changed, true);
      return;
    }
    this.report(fallback, true);
  }
  private async upload() {
    const loc = this.text();
    const chosen = this.file.files?.[0];
    if (this.busy || !this.leader || !this.marksEnabled) return;
    if (!chosen) { this.report(loc.chooseImage, true); return; }
    if (chosen.size > maxBytes) { this.report(loc.imageTooLarge, true); return; }
    const revision = this.revision, owner = this.identity();
    const selected = this.selection;
    if (!selected?.target || !window.confirm(loc.confirmSave(selected.guild.name))) return;
    if (revision !== this.revision || owner !== this.identity() || this.busy) return;
    this.setBusy(true);
    this.report(loc.sendingMark);
    try {
      const bytes = new Uint8Array(await chosen.arrayBuffer());
      if (revision !== this.revision || owner !== this.identity()) return;
      const result = await this.api<MarkResult>('/guild/mark', { target: selected.target, image: base64(bytes) });
      if (result.target !== selected.target || result.guildId !== selected.guild.id) throw new Error(loc.changed);
      if (revision !== this.revision || owner !== this.identity()) return;
      this.showMark(result.mark);
      this.form.reset();
      this.report(loc.markSaved);
    } catch (error) {
      if (revision === this.revision && owner === this.identity()) {
        this.rejectChange(error, loc.markSaveFailed);
      }
    } finally {
      if (revision === this.revision && owner === this.identity()) this.setBusy(false);
    }
  }
  private async clearMark() {
    const loc = this.text();
    if (this.busy || !this.leader || !this.marksEnabled) return;
    const revision = this.revision, owner = this.identity();
    const selected = this.selection;
    if (!selected?.target || !window.confirm(loc.confirmRemove(selected.guild.name))) return;
    if (revision !== this.revision || owner !== this.identity() || this.busy) return;
    this.setBusy(true);
    try {
      const result = await this.api<MarkResult>('/guild/mark/delete', { target: selected.target });
      if (result.target !== selected.target || result.guildId !== selected.guild.id) throw new Error(loc.changed);
      if (revision !== this.revision || owner !== this.identity()) return;
      this.showMark(null);
      this.report(loc.markRemoved);
    } catch (error) {
      if (revision === this.revision && owner === this.identity()) {
        this.rejectChange(error, loc.markRemoveFailed);
      }
    } finally {
      if (revision === this.revision && owner === this.identity()) this.setBusy(false);
    }
  }
}
