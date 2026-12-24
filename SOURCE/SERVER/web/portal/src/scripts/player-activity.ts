import type { components } from '../lib/api.generated';
type View = components['schemas']['ActivityView'];
type Player = components['schemas']['ActivityPlayer'];
type Reason = components['schemas']['ActivityReason'];
type Relations = components['schemas']['ActivityRelations'];
type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;

const names: Record<Reason['code'], string> = {
  steady_intervals: 'Steady intervals', repeated_inputs: 'Repeated inputs', repeated_routes: 'Repeated routes',
  no_pause: 'Play without a pause', attacks_while_walking: 'Attacks while walking', attacks_out_of_reach: 'Attacks out of reach',
};

// One reason with its measurement and its limits.
export function describeReason(reason: Reason) {
  const show = (value: number) => reason.unit === 'share' ? `${(100 * value).toFixed(1)}%` : `${value.toFixed(1)} h`;
  return `${names[reason.code] ?? reason.code}: ${show(reason.value)} · ${reason.points}/${reason.maximum} points · limits ${show(reason.from)} to ${show(reason.full)}${reason.supporting ? ' · also normal in automatic combat' : ''}`;
}

export function setupPlayerActivity(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const text = (id: string, value: string) => { el(id).textContent = value; };
  const date = (value: string) => new Date(value).toLocaleString('en-US', { dateStyle: 'short', timeStyle: 'medium' });
  const number = (value: number) => value.toLocaleString('en-US');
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
    const button = document.createElement('button'); button.type = 'button'; button.className = 'button subtle'; button.textContent = 'Show relations';
    button.addEventListener('click', () => { void loadRelations(player.account); });
    relations.append(button);
    const collecting = player.state === 'collecting';
    row.append(cell(player.name, [`${player.account} · CH${player.channel}`]),
      cell(collecting ? 'Collecting' : `${player.score} / 100`, player.review ? ['Review'] : []),
      cell('', player.reasons.map(describeReason)),
      cell('', player.rhythms.filter(r => r.intervals).map(r => `${r.kind}: ${number(r.intervals)} · mean ${number(r.meanMillis)} ms · variation ${r.variation.toFixed(3)}`)),
      cell(`${number(player.actions)} actions`, [`${Math.floor(player.activeSeconds / 60)} min of play`]), relations);
    return row;
  }

  async function load(account: string) {
    const own = ++generation;
    text('activity-status', 'Reading the World snapshot…');
    try {
      const value = await api<View>(`/staff/activity${account ? `?${new URLSearchParams({ account })}` : ''}`);
      if (own !== generation) return;
      if (value.version !== 1 || !Array.isArray(value.players) || value.players.length > 100) throw new Error('Invalid activity view');
      if (value.players.length) el('activity-rows').replaceChildren(...value.players.map(playerRow));
      else empty('activity-rows', 6, 'No online player matches.');
      text('activity-status', `Snapshot from ${date(value.asOf)}. ${value.players.length} of ${value.online} online players. Review starts at ${value.reviewThreshold}; a score needs ${value.minimumActions} actions and ${value.minimumActiveSeconds / 60} minutes of play.${value.partial ? ' A channel did not answer.' : ''}${value.truncated ? ' Lower scores are not listed.' : ''}`);
    } catch (error) {
      if (own !== generation) return;
      empty('activity-rows', 6, 'Evidence unavailable.');
      text('activity-status', explain(error));
    }
  }

  async function loadRelations(account: string) {
    const own = ++relationsGeneration;
    text('activity-relations-title', `Network and exchanges of ${account}`);
    empty('activity-relations-rows', 5, 'Loading…');
    text('activity-relations-status', 'Querying PostgreSQL…');
    try {
      const value = await api<Relations>(`/staff/activity/${encodeURIComponent(account.toLowerCase())}/relations`);
      if (own !== relationsGeneration) return;
      if (value.version !== 1 || !Array.isArray(value.partners) || !Array.isArray(value.recentNetwork)) throw new Error('Invalid relations');
      if (value.partners.length) el('activity-relations-rows').replaceChildren(...value.partners.map(partner => {
        const row = document.createElement('tr');
        row.append(cell(partner.account, partner.sameNetwork ? ['Same network now'] : value.recentNetwork.some(other => other.account === partner.account) ? ['Same address before'] : []), cell(number(partner.exchanges)),
          cell(`${number(partner.itemsIn)} / ${number(partner.itemsOut)}`), cell(`${number(partner.goldIn)} / ${number(partner.goldOut)}`), cell(date(partner.lastAt)));
        return row;
      }));
      else empty('activity-relations-rows', 5, 'No exchange with another account.');
      text('activity-relations-status', `Same network now: ${value.sameNetwork.join(', ') || 'no other account'}. Same address in the last 30 days: ${value.recentNetwork.map(other => `${other.account} (${date(other.lastAt)})`).join(', ') || 'no other account'}. Families, schools and internet cafes share a network; it does not change the score.${value.truncated ? ' Older events are not counted.' : ''}`);
    } catch (error) {
      if (own !== relationsGeneration) return;
      empty('activity-relations-rows', 5, 'Relations unavailable.');
      text('activity-relations-status', explain(error));
    }
  }

  function resetRelations() {
    relationsGeneration++;
    text('activity-relations-title', 'Network and exchanges');
    text('activity-relations-status', 'Select an account in the list.');
    empty('activity-relations-rows', 5, 'No account selected.');
  }

  el<HTMLFormElement>('activity-form').addEventListener('submit', event => {
    event.preventDefault();
    const account = el<HTMLInputElement>('activity-account').value.trim().toLowerCase();
    if (!/^[a-z0-9]{0,12}$/.test(account)) { text('activity-status', 'Invalid account name.'); return; }
    void load(account);
  });
  return {
    reset() {
      generation++;
      el<HTMLInputElement>('activity-account').value = '';
      text('activity-status', 'No query has been made.');
      empty('activity-rows', 6, 'No query has been made.');
      resetRelations();
    },
  };
}
