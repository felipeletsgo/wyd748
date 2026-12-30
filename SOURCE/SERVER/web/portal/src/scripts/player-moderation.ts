import type { components } from '../lib/api.generated';
import { type API, type Explain } from './panel';
import { playerCommand } from './player-command';
type Command = components['schemas']['KickCommand'];
type Result = components['schemas']['KickResult'];
const outcomes: Record<Result['code'], string> = {
  ok: 'Jogador desconectado. Atualize a lista para ver o estado atual.',
  disconnected_persistence_failed: 'Jogador desconectado, mas a gravação falhou. Confira o registro do servidor antes de fazer outra coisa.',
  stale_target: 'Esta sessão não existe mais ou o servidor reiniciou. Atualize a lista e escolha o jogador de novo.',
  invalid_command: 'Comando inválido. Atualize o painel e escolha o jogador de novo.',
  capability_required: 'Permissão retirada ou sessão vencida. Entre de novo.',
  server_maintenance: 'Servidor em manutenção. Ninguém foi desconectado.',
  operation_conflict: 'Este identificador já pertence a outro comando. Confira os registros do servidor.',
  operation_capacity: 'Limite de comandos desta execução atingido. Ninguém foi desconectado.',
};

export function setupPlayerModeration(api: API, explain: Explain) {
  return playerCommand<Command, Result>({ api, explain, outcomes, prefix: 'kick', section: 'moderation',
    stale: 'Atualize os dados do servidor para liberar a moderação.',
    confirm: (target, player) => window.confirm(`Desconectar ${player.name} (${player.account}), sessão ${player.sessionId}?\nMotivo: ${target.reason}\nIsto não é um banimento.`) ? target : undefined,
  });
}
