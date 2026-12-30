import type { components } from '../lib/api.generated';
import { type API, type Explain, el, text } from './panel';
type View = components['schemas']['ActivityView'];
type Player = components['schemas']['ActivityPlayer'];
type Reason = components['schemas']['ActivityReason'];
type Relations = components['schemas']['ActivityRelations'];

const names: Record<Reason['code'], string> = {
  steady_intervals: 'Intervalos regulares', repeated_inputs: 'Comandos repetidos', repeated_routes: 'Rotas repetidas',
  no_pause: 'Jogo sem pausa', attacks_while_walking: 'Ataques andando', attacks_out_of_reach: 'Ataques fora do alcance',
};

const kinds: Record<string, string> = { attack: 'Ataque', skill: 'Habilidade', move: 'Movimento' };

// One reason with its measurement and its limits.
export function describeReason(reason: Reason) {
  const show = (value: number) => reason.unit === 'share' ? `${(100 * value).toFixed(1)}%` : `${value.toFixed(1)} h`;
  return `${names[reason.code] ?? reason.code}: ${show(reason.value)} · ${reason.points}/${reason.maximum} pontos · limites de ${show(reason.from)} a ${show(reason.full)}${reason.supporting ? ' · também normal no combate automático' : ''}`;
}

export function setupPlayerActivity(api: API, explain: Explain) {
  const date = (value: string) => new Date(value).toLocaleString('pt-BR', { dateStyle: 'short', timeStyle: 'medium' });
  const number = (value: number) => value.toLocaleString('pt-BR');
  let generation = 0, relationsGeneration = 0; // A newer read or a reset discards older answers.

  function empty(id: string, columns: number, message: string) {
    const cell = document.createElement('td'); cell.colSpan = columns; cell.className = 'empty'; cell.textContent = message;
    const row = document.createElement('tr'); row.append(cell); el(id).replaceChildren(row);
  }

  function cell(value: string, notes: string[] = []) {
    const node = document.createElement('td'); node.textContent = value;
    for (const note of notes) { const small = document.createElement('small'); small.textContent = note; node.append(small); }
    return node;
  }

  function playerRow(player: Player) {
    const row = document.createElement('tr');
    const relations = document.createElement('td');
    const button = document.createElement('button'); button.type = 'button'; button.className = 'button subtle'; button.textContent = 'Ver relações';
    button.addEventListener('click', () => { void loadRelations(player.account); });
    relations.append(button);
    const collecting = player.state === 'collecting';
    row.append(cell(player.name, [`${player.account} · CH${player.channel}`]),
      cell(collecting ? 'Coletando' : `${player.score} / 100`, player.review ? ['Olhar'] : []),
      cell('', player.reasons.map(describeReason)),
      cell('', player.rhythms.filter(r => r.intervals).map(r => `${kinds[r.kind] ?? r.kind}: ${number(r.intervals)} · média ${number(r.meanMillis)} ms · variação ${r.variation.toFixed(3)}`)),
      cell(`${number(player.actions)} ações`, [`${Math.floor(player.activeSeconds / 60)} min de jogo`]), relations);
    return row;
  }

  async function load(account: string) {
    const own = ++generation;
    text('activity-status', 'Lendo o mundo…');
    try {
      const value = await api<View>(`/staff/activity${account ? `?${new URLSearchParams({ account })}` : ''}`);
      if (own !== generation) return;
      if (value.version !== 1 || !Array.isArray(value.players) || value.players.length > 100) throw new Error('Invalid activity view');
      if (value.players.length) el('activity-rows').replaceChildren(...value.players.map(playerRow));
      else empty('activity-rows', 6, 'Nenhum jogador online encontrado.');
      text('activity-status', `Leitura de ${date(value.asOf)}. ${value.players.length} de ${value.online} jogadores online. Vale olhar a partir de ${value.reviewThreshold}; a nota exige ${value.minimumActions} ações e ${value.minimumActiveSeconds / 60} minutos de jogo.${value.partial ? ' Um canal não respondeu.' : ''}${value.truncated ? ' As notas menores não aparecem.' : ''}`);
    } catch (error) {
      if (own !== generation) return;
      empty('activity-rows', 6, 'Sinais indisponíveis.');
      text('activity-status', explain(error));
    }
  }

  async function loadRelations(account: string) {
    const own = ++relationsGeneration;
    text('activity-relations-title', `Rede e trocas de ${account}`);
    empty('activity-relations-rows', 5, 'Carregando…');
    text('activity-relations-status', 'Consultando o PostgreSQL…');
    try {
      const value = await api<Relations>(`/staff/activity/${encodeURIComponent(account.toLowerCase())}/relations`);
      if (own !== relationsGeneration) return;
      if (value.version !== 1 || !Array.isArray(value.partners) || !Array.isArray(value.recentNetwork)) throw new Error('Invalid relations');
      if (value.partners.length) el('activity-relations-rows').replaceChildren(...value.partners.map(partner => {
        const row = document.createElement('tr');
        row.append(cell(partner.account, partner.sameNetwork ? ['Mesma rede agora'] : value.recentNetwork.some(other => other.account === partner.account) ? ['Mesmo endereço antes'] : []), cell(number(partner.exchanges)),
          cell(`${number(partner.itemsIn)} / ${number(partner.itemsOut)}`), cell(`${number(partner.goldIn)} / ${number(partner.goldOut)}`), cell(date(partner.lastAt)));
        return row;
      }));
      else empty('activity-relations-rows', 5, 'Nenhuma troca com outra conta.');
      text('activity-relations-status', `Mesma rede agora: ${value.sameNetwork.join(', ') || 'nenhuma outra conta'}. Mesmo endereço nos últimos 30 dias: ${value.recentNetwork.map(other => `${other.account} (${date(other.lastAt)})`).join(', ') || 'nenhuma outra conta'}. Famílias, escolas e lan houses dividem a rede; isso não muda a nota.${value.truncated ? ' Eventos mais antigos não são contados.' : ''}`);
    } catch (error) {
      if (own !== relationsGeneration) return;
      empty('activity-relations-rows', 5, 'Relações indisponíveis.');
      text('activity-relations-status', explain(error));
    }
  }

  function resetRelations() {
    relationsGeneration++;
    text('activity-relations-title', 'Rede e trocas');
    text('activity-relations-status', 'Escolha uma conta na lista.');
    empty('activity-relations-rows', 5, 'Nenhuma conta escolhida.');
  }

  el<HTMLFormElement>('activity-form').addEventListener('submit', event => {
    event.preventDefault();
    const account = el<HTMLInputElement>('activity-account').value.trim().toLowerCase();
    if (!/^[a-z0-9]{0,12}$/.test(account)) { text('activity-status', 'Nome de conta inválido.'); return; }
    void load(account);
  });
  return {
    reset() {
      generation++;
      el<HTMLInputElement>('activity-account').value = '';
      text('activity-status', 'Nenhuma consulta feita.');
      empty('activity-rows', 6, 'Nenhuma consulta feita.');
      resetRelations();
    },
  };
}
