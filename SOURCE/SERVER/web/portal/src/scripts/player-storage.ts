import type { components } from '../lib/api.generated';
import { type API, type Explain, el } from './panel';
type Storage = components['schemas']['CharacterStorage'];
type Item = components['schemas']['StaffStoredItem'];

const slots = ['Rosto', 'Elmo', 'Armadura', 'Calça', 'Luvas', 'Botas', 'Arma', 'Escudo',
  'Acessório 1', 'Acessório 2', 'Acessório 3', 'Acessório 4', 'Acessório 5', 'Acessório 6', 'Montaria', 'Capa'];

// One line per item: slot, catalog name (or ID) and raw effect pairs.
export function itemLine(item: Item, slotName?: string) {
  // A zero first byte can still encode a nonzero mount HP or longevity.
  const pairs = item.effects.some(byte => byte !== 0) ? [0, 2, 4].map(i => `${item.effects[i]}:${item.effects[i + 1]}`) : [];
  return `${slotName ?? `#${item.slot + 1}`} · ${item.name || `item ${item.itemId}`} (${item.itemId})${pairs.length ? ` · efeitos ${pairs.join(' ')}` : ''}`;
}

// Saved items load on request only: opening the inspector stays one read.
export function setupPlayerStorage(api: API, explain: Explain) {
  let target: { uid: string; account: string } | undefined;
  let generation = 0;

  function list(id: string, lines: string[], empty: string) {
    const items = (lines.length ? lines : [empty]).map(line => { const li = document.createElement('li'); li.textContent = line; return li; });
    el(id).replaceChildren(...items);
  }

  function clear(state: string) {
    el('storage-state').textContent = state;
    for (const id of ['storage-equipment', 'storage-inventory', 'storage-cargo']) el(id).replaceChildren();
  }

  async function load() {
    if (!target) return;
    const current = ++generation;
    const { uid, account } = target;
    el<HTMLButtonElement>('storage-load').disabled = true;
    clear('Consultando o PostgreSQL…');
    try {
      const value = await api<Storage>(`/staff/players/${encodeURIComponent(uid)}/storage?${new URLSearchParams({ account })}`);
      if (current !== generation) return;
      if (value.version !== 1 || value.uid !== uid) throw new Error('Invalid storage snapshot');
      el('storage-state').textContent = `Salvo em ${new Date(value.asOf).toLocaleString('pt-BR')} · gold ${value.gold.toLocaleString('pt-BR')} · gold do baú ${value.cargoGold.toLocaleString('pt-BR')}`;
      list('storage-equipment', value.equipment.map(item => itemLine(item, slots[item.slot])), 'Sem equipamento.');
      list('storage-inventory', value.inventory.map(item => itemLine(item)), 'Inventário vazio.');
      list('storage-cargo', value.cargo.map(item => itemLine(item)), 'Baú vazio.');
    } catch (error) {
      if (current !== generation) return;
      clear(explain(error));
    } finally { if (current === generation) el<HTMLButtonElement>('storage-load').disabled = false; }
  }

  el('storage-load').addEventListener('click', () => void load());
  return {
    show(uid: string, account: string) {
      if (target?.uid === uid) return;
      generation++; target = { uid, account: account.toLowerCase() };
      el<HTMLButtonElement>('storage-load').disabled = false;
      clear('Não carregado. Os itens salvos só são lidos quando você pede.');
    },
    reset() {
      generation++; target = undefined;
      el<HTMLButtonElement>('storage-load').disabled = true;
      clear('Não carregado.');
    },
  };
}
