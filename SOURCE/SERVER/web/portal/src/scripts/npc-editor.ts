import type { components } from '../lib/api.generated';

type API = <T>(path: string, method?: string, body?: unknown) => Promise<T>;
type NPC = components['schemas']['NPCDefinitionView'];
type Catalog = components['schemas']['NPCDefinitionCatalog'];
type Result = components['schemas']['NPCDefinitionResult'];

// Preserve array positions. Object property order does not change a definition.
function changedFields(before: unknown, after: unknown) {
  const changes = new Map<string, string>();
  function visit(a: unknown, b: unknown, path: string) {
    if (a === b) return;
    const left = a && typeof a === 'object' ? a as Record<string, unknown> : undefined;
    const right = b && typeof b === 'object' ? b as Record<string, unknown> : undefined;
    if ((left || right) && (left || a === undefined) && (right || b === undefined) &&
        (!left || !right || Array.isArray(left) === Array.isArray(right))) {
      const keys = new Set([...Object.keys(left ?? {}), ...Object.keys(right ?? {})]);
      if (keys.size || (left && right)) {
        for (const key of keys) {
          const field = Array.isArray(left ?? right) ? '[' + key + ']' : '[' + JSON.stringify(key) + ']';
          visit(left && Object.hasOwn(left, key) ? left[key] : undefined,
            right && Object.hasOwn(right, key) ? right[key] : undefined, path + field);
        }
        return;
      }
    }
    changes.set(path, (JSON.stringify(a) ?? '∅') + ' → ' + (JSON.stringify(b) ?? '∅'));
  }
  visit(before, after, '$');
  return changes;
}

// The submitted JSON already parsed. Track separators only in the root stock array.
function selectStock(editor: HTMLTextAreaElement, slot: number) {
  editor.focus();
  let depth = 0, stock = false, start = 0, position = 1;
  for (const match of editor.value.matchAll(/"(?:\\.|[^"\\])*"|[\[\]{},:]/g)) {
    const token = match[0], offset = match.index!;
    if (depth === 1 && token.startsWith('"')) {
      stock = JSON.parse(token).toLowerCase() === 'vende';
    }
    if (stock && depth === 2 && (token === ',' || token === ']')) {
      if (position++ === slot) {
        const row = editor.value.slice(start, offset);
        editor.setSelectionRange(start + row.length - row.trimStart().length, start + row.trimEnd().length);
        return;
      }
      start = offset + 1;
    }
    if (token === '[' || token === '{') {
      if (stock && depth === 1 && token === '[') start = offset + 1;
      depth++;
    } else if (token === ']' || token === '}') depth--;
  }
}

export function setupNPCEditor(api: API, explain: (error: unknown) => string) {
  const el = <T extends HTMLElement = HTMLElement>(id: string) => document.getElementById(id) as T;
  const text = (id: string, value: string) => { el(id).textContent = value; };
  const portuguese = document.documentElement.lang.toLowerCase().startsWith('pt') || navigator.language.toLowerCase().startsWith('pt');
  const copy = portuguese ? {
    title: 'Gerenciamento de NPCs', nav: 'NPCs', refresh: 'Atualizar', channel: 'Canal', loadChannel: 'Carregar canal', select: 'NPC ativo',
    waiting: 'Aguardando consulta.', help: 'Edite o JSON completo de um NPC ativo. O servidor valida e aplica a mudança somente neste canal.',
    json: 'JSON do NPC', reason: 'Motivo da alteração', reasonHint: 'Ex.: adicionar item solicitado', save: 'Salvar e aplicar', restore: 'Restaurar JSON de origem',
    unavailable: 'Este canal não está conectado a um servidor com PostgreSQL.', noNPCs: 'Nenhum NPC ativo editável foi encontrado neste canal.',
    selectNPC: 'Selecione um NPC.', source: 'Dados de origem', edited: 'Editado no PostgreSQL', lastSaved: 'Última alteração',
    saved: 'Definição salva e aplicada neste canal.', pending: 'Definição salva. Aguardando aplicação no canal; atualize para consultar.',
    applied: 'Aplicado', pendingState: 'Aplicação pendente', loadFirst: 'Carregue o canal selecionado antes de editar.',
    stale: 'Outro administrador alterou este NPC. A versão atual foi carregada; revise antes de salvar.',
    unknownNPC: 'Este NPC não está mais ativo neste canal.', notEditable: 'Este template não pode ser editado como NPC.',
    invalidSlot: 'Posição inválida na lista de habilidades', invalid: 'JSON inválido ou contém campos/valores não permitidos. Confira a estrutura e os itens.',
    permission: 'Esta sessão não tem permissão para editar NPCs.', unexpected: 'Resultado inesperado.',
    parse: 'O JSON contém erro de sintaxe.', discard: 'Descartar as alterações não salvas?',
    confirmSave: 'Salvar e aplicar esta definição no canal', confirmRestore: 'Restaurar a definição de origem no canal',
    invalidChannel: 'Informe um canal entre 1 e 255.', busy: 'O servidor está ocupado. Tente novamente.', saving: 'Salvando definição…',
    scope: 'Aplicar em', thisChannel: 'Canal selecionado', bothChannels: 'Ambos os canais (1 e 2)',
    helpBoth: 'Edite um NPC nos canais 1 e 2. O salvamento é conjunto; a aplicação é confirmada em cada canal.',
    confirmBothSave: 'Salvar e aplicar esta definição nos canais 1 e 2?', confirmBothRestore: 'Restaurar a definição de origem nos canais 1 e 2?',
    savedBoth: 'Definição salva e aplicada nos dois canais.', pendingBoth: 'Definição salva nos dois canais. Aguardando aplicação; confira as versões por canal.',
    peerMissing: 'Carregue os canais 1 e 2 com este NPC ativo antes de editar ambos.',
  } : {
    title: 'NPC management', nav: 'NPCs', refresh: 'Refresh', channel: 'Channel', loadChannel: 'Load channel', select: 'Active NPC',
    waiting: 'Waiting for a query.', help: 'Edit the complete JSON for an active NPC. The server validates and applies the change only to this channel.',
    json: 'NPC JSON', reason: 'Reason for the change', reasonHint: 'E.g. add requested item', save: 'Save and apply', restore: 'Restore source JSON',
    unavailable: 'This channel is not connected to a server with PostgreSQL.', noNPCs: 'No active editable NPCs were found in this channel.',
    selectNPC: 'Select an NPC.', source: 'Source definition', edited: 'Edited in PostgreSQL', lastSaved: 'Last changed',
    saved: 'Definition saved and applied to this channel.', pending: 'Definition saved. Waiting for channel application; refresh to check.',
    applied: 'Applied', pendingState: 'Application pending', loadFirst: 'Load the selected channel before editing.',
    stale: 'Another staff member changed this NPC. The current version was loaded; review it before saving.',
    unknownNPC: 'This NPC is no longer active in this channel.', notEditable: 'This template cannot be edited as an NPC.',
    invalidSlot: 'Invalid skill list position', invalid: 'Invalid JSON or disallowed fields/values. Check the structure and item references.',
    permission: 'This session cannot edit NPCs.', unexpected: 'Unexpected result.',
    parse: 'The JSON contains a syntax error.', discard: 'Discard unsaved changes?',
    confirmSave: 'Save and apply this definition to channel', confirmRestore: 'Restore the source definition in channel',
    invalidChannel: 'Enter a channel from 1 to 255.', busy: 'The server is busy. Try again.', saving: 'Saving definition…',
    scope: 'Apply to', thisChannel: 'Selected channel', bothChannels: 'Both channels (1 and 2)',
    helpBoth: 'Edit an NPC in channels 1 and 2. Saving is atomic; application is confirmed separately for each channel.',
    confirmBothSave: 'Save and apply this definition to channels 1 and 2?', confirmBothRestore: 'Restore the source definition in channels 1 and 2?',
    savedBoth: 'Definition saved and applied to both channels.', pendingBoth: 'Definition saved to both channels. Waiting for application; check each channel version.',
    peerMissing: 'Load channels 1 and 2 with this NPC active before editing both.',
  };
  let catalog: Catalog | undefined;
  let selected: NPC | undefined;
  let peerCatalog: Catalog | undefined;
  let loadedBoth = false;
  let originalJSON = '';
  let busy = false;
  let generation = 0;

  function explainNPCError(error: unknown) {
    const code = error && typeof error === 'object' && 'code' in error ? String((error as { code: unknown }).code) : '';
    if (code === 'npc_unavailable') return copy.unavailable;
    if (code === 'invalid_channel') return copy.invalidChannel;
    if (code === 'control_busy') return copy.busy;
    return explain(error);
  }

  const channelInput = el<HTMLInputElement>('npc-channel');
  const npcSelect = el<HTMLSelectElement>('npc-select');
  const editor = el<HTMLTextAreaElement>('npc-definition');
  const scopeInput = el<HTMLSelectElement>('npc-scope');

  const reasonInput = el<HTMLInputElement>('npc-reason');
  const review = el('npc-review');
  const reviewed = el<HTMLInputElement>('npc-review-check');
  const reviewCancel = el<HTMLButtonElement>('npc-review-cancel');
  const conflict = el('npc-conflict');
  const unknown = portuguese ? 'Aplicação desconhecida' : 'Application unknown';
  function clearConflict() {
    conflict.hidden = true;
    text('npc-current', '');
  }
  function application(npc: NPC) {
    if (npc.applicationUnknown) return unknown;
    return npc.appliedVersion >= npc.version ? copy.applied : copy.pendingState;
  }
  let preview = '';

  function clearReview() {
    preview = '';
    review.hidden = true;
    reviewed.checked = false;
    text('npc-review-changes', '');
  }

  function reviewBoth(primary: NPC, peer: NPC, proposed?: NPC['definition']) {
    const changes = changedFields(primary.definition, proposed ?? primary.source);
    const other = changedFields(peer.definition, proposed ?? peer.source);
    const only = portuguese ? 'SOMENTE NESTE CANAL' : 'ONLY ON THIS CHANNEL';
    const section = (npc: NPC, rows: Map<string,string>, opposite: Map<string,string>) => [
      copy.channel + ' ' + npc.channel + ' · v' + npc.version,
      ...(rows.size ? Array.from(rows, ([field, value]) =>
        (opposite.has(field) ? '' : only + ' · ') + field + '  ' + value)
        : [portuguese ? 'Sem mudanças' : 'No changes']),
    ].join('\n');
    const lines = section(primary, changes, other) + '\n\n' + section(peer, other, changes);
    const key = JSON.stringify([primary.name, primary.channel, peer.channel, primary.version, peer.version, !!proposed, lines]);
    if (preview !== key) {
      clearReview();
      preview = key;
      text('npc-review-changes', lines);
      review.hidden = false;
    }
    if (reviewed.checked) return true;
    text('npc-editor-message', portuguese
      ? 'Confira os dois canais, marque a confirmação e repita a ação.'
      : 'Review both channels, check the confirmation box and repeat the action.');
    review.scrollIntoView?.({ block: 'nearest' });
    return false;
  }

  function localize() {
    text('npc-conflict-title', portuguese ? 'Valores atuais por canal. Revise o rascunho acima.' : 'Current values by channel. Review your draft above.');
    text('npc-merge', portuguese ? 'Revisei e combinei as alterações' : 'I reviewed and merged my draft');
    text('npc-discard', portuguese ? 'Descartar rascunho' : 'Discard draft');
    text('npc-review-title', portuguese ? 'Alterações por canal' : 'Changes by channel');
    text('npc-review-label', portuguese ? 'Conferi os valores atuais e propostos nos dois canais.' : 'I reviewed the current and proposed values on both channels.');
    reviewCancel.textContent = portuguese ? 'Cancelar' : 'Cancel';
    text('npc-management-title', copy.title);
    text('npc-editor-eyebrow', portuguese ? 'CONTEÚDO DO JOGO' : 'GAME CONTENT');
    text('npc-management-nav-label', copy.nav);
    el<HTMLButtonElement>('npc-editor-refresh').textContent = copy.refresh;
    text('npc-channel-label', copy.channel); el<HTMLButtonElement>('npc-channel-load').textContent = copy.loadChannel;
    text('npc-select-label', copy.select); text('npc-editor-help', copy.help); text('npc-definition-label', copy.json);
    text('npc-reason-label', copy.reason); el<HTMLInputElement>('npc-reason').placeholder = copy.reasonHint;
    el<HTMLButtonElement>('npc-save').textContent = copy.save; el<HTMLButtonElement>('npc-restore').textContent = copy.restore;
    text('npc-scope-label', copy.scope); text('npc-scope-channel', copy.thisChannel); text('npc-scope-both', copy.bothChannels);
  }

  function dirty() { return !conflict.hidden || editor.value.trim() !== originalJSON; }
  function channelMatches() { return !!catalog && Number(channelInput.value) === catalog.channel && loadedBoth === (scopeInput.value === 'both'); }
  function peerNPC() { return peerCatalog?.npcs.find(npc => npc.name === selected?.name); }
  function canEdit() { return !!catalog?.available && !!selected?.active && channelMatches() && (!loadedBoth || (!!peerCatalog?.available && !!peerNPC()?.active)); }
  function targetState() {
    const views = selected ? [selected, ...(loadedBoth && peerNPC() ? [peerNPC()!] : [])] : [];
    text('npc-target-state', loadedBoth ? views.map(npc => [
      copy.channel + ' ' + npc.channel, 'v' + npc.version,
      ...(npc.applicationUnknown ? [] : [copy.applied + ' v' + npc.appliedVersion]), application(npc),
    ].join(' · ')).join(' | ') : '');
  }
  function updateButtons() {
    const hasNPC = canEdit();
    el<HTMLButtonElement>('npc-editor-refresh').disabled = busy;
    el<HTMLButtonElement>('npc-channel-load').disabled = busy;
    channelInput.disabled = busy;
    scopeInput.disabled = busy;
    npcSelect.disabled = busy || !catalog?.available || !channelMatches();
    editor.disabled = busy || !hasNPC;
    reasonInput.disabled = busy || !hasNPC;
    reviewed.disabled = busy || !hasNPC;
    reviewCancel.disabled = busy || !hasNPC;
    el<HTMLButtonElement>('npc-save').disabled = !conflict.hidden || busy || !hasNPC;
    el<HTMLButtonElement>('npc-restore').disabled = !conflict.hidden || busy || !hasNPC || !(selected?.overridden || (loadedBoth && peerNPC()?.overridden));
  }

  function applyNPC(npc?: NPC) {
    clearReview();
    reasonInput.value = '';
    clearConflict();
    text('npc-reason-error', '');
    selected = npc;
    if (npc) {
      for (const option of Array.from(npcSelect.options)) {
        if (option.value === npc.name) option.text = npc.displayName + ' · ' + npc.name;
      }
    }
    originalJSON = npc ? JSON.stringify(npc.definition, null, 2) : '';
    editor.value = originalJSON;
    const state = npc
      ? `${copy.channel} ${npc.channel} · ${npc.overridden ? copy.edited : copy.source} · v${npc.version} · ${application(npc)}${npc.updatedAt ? ` · ${copy.lastSaved} ${npc.updatedBy || 'staff'} · ${new Date(npc.updatedAt).toLocaleString()}` : ''}`
      : copy.selectNPC;
    text('npc-editor-state', state);
    text('npc-editor-message', '');
    targetState();
    updateButtons();
  }

  async function refresh() {
    const channel = Number(channelInput.value);
    const both = scopeInput.value === 'both';
    if (!Number.isInteger(channel) || channel < 1 || channel > 255) {
      if (!channelMatches()) { clearReview(); reasonInput.value = ''; updateButtons(); }
      text('npc-editor-message', copy.invalidChannel);
      return;
    }
    if (both && channel !== 1 && channel !== 2) { clearReview(); reasonInput.value = ''; text('npc-editor-message', copy.peerMissing); updateButtons(); return; }
    if (dirty() && !window.confirm(copy.discard)) { scopeInput.value = loadedBoth ? 'both' : 'channel'; updateButtons(); return; }
    const current = ++generation;
    catalog = undefined; peerCatalog = undefined; applyNPC(undefined); npcSelect.replaceChildren();
    busy = true; updateButtons();
    try {
      const [value, peer] = await Promise.all([
        api<Catalog>(`/staff/npcs?channel=${channel}`),
        both ? api<Catalog>(`/staff/npcs?channel=${channel === 1 ? 2 : 1}`) : Promise.resolve(undefined),
      ]);
      if (current !== generation) return;
      if (value.channel !== channel || (both && peer?.channel !== (channel === 1 ? 2 : 1))) throw new Error('Channel response mismatch');
      catalog = value; peerCatalog = peer; loadedBoth = both; selected = undefined;
      text('npc-editor-help', both ? copy.helpBoth : copy.help);
      npcSelect.replaceChildren(new Option(value.available ? copy.selectNPC : copy.unavailable, ''));
      for (const npc of value.npcs) npcSelect.add(new Option(`${npc.displayName} · ${npc.name}`, npc.name));
      applyNPC(undefined);
      if (!value.available) text('npc-editor-state', copy.unavailable);
      else if (!value.npcs.length) text('npc-editor-state', copy.noNPCs);
      text('npc-editor-message', '');
    } catch (error) {
      if (current === generation) text('npc-editor-message', explainNPCError(error));
    } finally {
      if (current === generation) { busy = false; updateButtons(); }
    }
  }

  async function save(restoreSource: boolean) {
    if (!selected || !catalog || busy || !conflict.hidden) return;
    if (!channelMatches()) { text('npc-editor-message', copy.loadFirst); return; }
    if (!canEdit()) { text('npc-editor-message', loadedBoth ? copy.peerMissing : copy.loadFirst); return; }
    let definition: NPC['definition'] | undefined;
    if (!restoreSource) {
      try {
        const parsed: unknown = JSON.parse(editor.value);
        if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('NPC JSON must be an object');
        definition = parsed as NPC['definition'];
      } catch {
        text('npc-editor-message', copy.parse);
        return;
      }
    }
    const reason = reasonInput.value.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '');
    const length = [...reason].length;
    if (length < 3 || length > 200 || /[\p{Cc}\p{Cs}]/u.test(reason)) {
      const error = portuguese ? 'Informe um motivo de 3 a 200 caracteres sem controles.' : 'Enter a reason with 3 to 200 characters and no control characters.';
      text('npc-reason-error', error);
      text('npc-editor-message', '');
      reasonInput.focus?.();
      return;
    }
    text('npc-reason-error', '');
    if (loadedBoth && !reviewBoth(selected, peerNPC()!, definition)) return;
    const confirmedGeneration = generation;
    const confirmedNPC = selected;
    const confirmedCatalog = catalog;
    if (!window.confirm(loadedBoth ? (restoreSource ? copy.confirmBothRestore : copy.confirmBothSave) : `${restoreSource ? copy.confirmRestore : copy.confirmSave} ${catalog.channel}?`)) return;
    if (generation !== confirmedGeneration || busy || selected !== confirmedNPC || catalog !== confirmedCatalog) return;
    const current = ++generation;
    let rejectedStock = 0;
    busy = true; updateButtons(); text('npc-editor-message', copy.saving);
    const command: components['schemas']['NPCDefinitionCommand'] = {
      version: 1, channel: catalog.channel, expectedVersion: selected.version, name: selected.name,
      reason, restoreSource, ...(definition ? { definition } : {}),
      ...(loadedBoth ? { targets: ([1, 2] as const).map(channel => ({ channel, expectedVersion: (selected!.channel === channel ? selected! : peerNPC()!).version })) } : {}),
    };
    try {
      const result = await api<Result>(`/staff/npcs/${encodeURIComponent(selected.name)}`, 'PUT', command);
      if (current !== generation) return;
      if (result.code === 'ok' || result.code === 'saved_pending' || result.code === 'stale_version') {
        if (peerCatalog && result.npcs) {
          for (const npc of result.npcs) {
            if (npc.channel !== peerCatalog.channel || npc.name !== selected.name) continue;
            const index = peerCatalog.npcs.findIndex(entry => entry.name === npc.name);
            if (index >= 0) peerCatalog.npcs[index] = npc;
          }
        }
        const draft = editor.value;
        const draftReason = reasonInput.value;
        const index = catalog.npcs.findIndex(npc => npc.name === result.npc.name);
        if (index >= 0) catalog.npcs[index] = result.npc;
        applyNPC(result.npc);
        if (result.code === 'stale_version') {
          editor.value = draft;
          reasonInput.value = draftReason;
          const currentViews = [result.npc, ...(loadedBoth && peerNPC() ? [peerNPC()!] : [])];
          text('npc-current', currentViews.map(view => copy.channel + ' ' + view.channel + ' · v' + view.version +
            '\n' + JSON.stringify(view.definition, null, 2)).join('\n\n'));
          conflict.hidden = false;
          text('npc-editor-message', copy.stale);
        } else {
          const confirmed = result.code === 'ok' && !result.npc.applicationUnknown &&
            result.npc.appliedVersion >= result.npc.version && (!loadedBoth || [1, 2].every(channel =>
              result.npcs?.some(npc => npc.channel === channel && npc.name === selected?.name &&
                !npc.applicationUnknown && npc.appliedVersion >= npc.version)));
          text('npc-editor-message', loadedBoth ? (confirmed ? copy.savedBoth : copy.pendingBoth) : (confirmed ? copy.saved : copy.pending));
        }
      } else {
        const slot = result.invalidStockSlot ?? 0;
        if (result.code === 'invalid_definition' && Number.isInteger(slot) && slot > 0 && slot <= 64) {
          text('npc-editor-message', (portuguese ? 'Item inválido na posição ' : 'Invalid stock item at position ') +
            slot + ' (vende[' + (slot - 1) + ']).');
          if (!restoreSource) rejectedStock = slot;
          return;
        }
        const messages: Record<string, string> = {
          unknown_npc: copy.unknownNPC, not_editable: copy.notEditable, invalid_definition: result.invalidSlot ? copy.invalidSlot + ' ' + result.invalidSlot + '.' : copy.invalid,
          invalid_command: copy.invalid, capability_required: copy.permission, unavailable: copy.unavailable,
        };
        text('npc-editor-message', messages[result.code] ?? copy.unexpected);
      }
    } catch (error) {
      if (current === generation) text('npc-editor-message', explainNPCError(error));
    } finally {
      if (current === generation) {
        busy = false;
        updateButtons();
        if (rejectedStock) selectStock(editor, rejectedStock);
      }
    }
  }

  localize();
  clearConflict();
  reasonInput.addEventListener('input', () => text('npc-reason-error', ''));
  el('npc-merge').addEventListener('click', () => {
    if (busy || conflict.hidden || !canEdit()) return;
    clearConflict();
    clearReview();
    text('npc-editor-message', '');
    updateButtons();
  });
  el('npc-discard').addEventListener('click', () => {
    if (!busy && !conflict.hidden) applyNPC(selected);
  });
  clearReview();
  channelInput.addEventListener('input', () => { if (busy) return; clearReview(); reasonInput.value = ''; updateButtons(); text('npc-editor-message', channelMatches() ? '' : copy.loadFirst); });
  scopeInput.addEventListener('change', () => { if (!busy) void refresh(); });
  editor.addEventListener('input', () => { if (busy) return; clearReview(); updateButtons(); });
  reviewCancel.addEventListener('click', () => { if (!busy) { clearReview(); text('npc-editor-message', ''); } });
  el<HTMLButtonElement>('npc-editor-refresh').addEventListener('click', () => void refresh());
  el<HTMLButtonElement>('npc-channel-load').addEventListener('click', () => void refresh());
  npcSelect.addEventListener('change', event => {
    if (busy) return;
    const next = catalog?.npcs.find(npc => npc.name === (event.currentTarget as HTMLSelectElement).value);
    if (dirty() && !window.confirm(copy.discard)) {
      npcSelect.value = selected?.name ?? '';
      return;
    }
    applyNPC(next);
    if (loadedBoth && selected && !canEdit()) text('npc-editor-message', copy.peerMissing);
  });
  el<HTMLFormElement>('npc-definition-form').addEventListener('submit', event => { event.preventDefault(); void save(false); });
  el<HTMLButtonElement>('npc-restore').addEventListener('click', () => void save(true));
  return {
    refresh, reset() {
      clearReview(); reasonInput.value = ''; channelInput.value = '1';
      clearConflict();
      text('npc-reason-error', '');
      generation++; catalog = undefined; peerCatalog = undefined; selected = undefined; originalJSON = ''; busy = false; loadedBoth = false; scopeInput.value = 'channel';
      npcSelect.replaceChildren(new Option(copy.selectNPC, '')); editor.value = '';
      text('npc-editor-help', copy.help); targetState();
      text('npc-editor-state', copy.waiting); text('npc-editor-message', ''); updateButtons();
    }
  };
}
