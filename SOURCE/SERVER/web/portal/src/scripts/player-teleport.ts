import type { components } from '../lib/api.generated';
import { type API, type Explain, el } from './panel';
import { playerCommand } from './player-command';
type Command = components['schemas']['TeleportCommand'];
type Result = components['schemas']['TeleportResult'];
const outcomes: Record<Result['code'], string> = {
  ok: 'Jogador teleportado. Atualize a lista para ver o estado atual.',
  persistence_failed: 'Não foi possível salvar. A posição anterior foi restaurada; confira o registro do servidor.',
  player_busy: 'O jogador está morto, em troca, com loja pessoal aberta ou com a gravação bloqueada. Nenhum teleporte foi feito.',
  restricted_area: 'O jogador está em uma instância ou arena de guerra. Use a saída do próprio evento.',
  destination_unavailable: 'O destino está bloqueado ou sem espaço livre por perto. Nenhum teleporte foi feito.',
  stale_target: 'Esta sessão não existe mais ou o servidor reiniciou. Atualize a lista e escolha o jogador de novo.',
  invalid_command: 'Comando inválido. Atualize o painel e escolha o jogador de novo.',
  capability_required: 'Permissão retirada ou sessão vencida. Entre de novo.',
  server_maintenance: 'Servidor em manutenção. Nenhum teleporte foi feito.',
  operation_conflict: 'Este identificador já pertence a outro comando. Confira os registros do servidor.',
  operation_capacity: 'Limite de comandos desta execução atingido. Nenhum teleporte foi feito.',
};

const destinations: Record<Command['destination'], string> = { armia: 'Armia', azran: 'Azran', erion: 'Erion', nippleheim: 'Nippleheim' };

export function setupPlayerTeleport(api: API, explain: Explain) {
  const destination = el<HTMLSelectElement>('teleport-destination');
  return playerCommand<Command, Result>({ api, explain, outcomes, prefix: 'teleport', section: 'player-teleport',
    stale: 'Atualize os dados do servidor para liberar o teleporte.',
    extra: destination, clear() { destination.value = 'armia'; },
    confirm(target, player) {
      const chosen = destination.value as Command['destination'];
      if (!Object.hasOwn(destinations, chosen)) { el('teleport-message').textContent = 'Escolha uma cidade válida.'; return; }
      if (!window.confirm(`Teleportar ${player.name} (${player.account}), sessão ${player.sessionId}, para ${destinations[chosen]}?\nMotivo: ${target.reason}\nO servidor recusa estados e destinos que não permitem teleporte.`)) return;
      return { ...target, destination: chosen };
    },
    detail(result) {
      const placed = result.x >= 1 && result.x <= 4095 && result.y >= 1 && result.y <= 4095;
      if (!Number.isInteger(result.x) || !Number.isInteger(result.y) || (result.code === 'ok' ? !placed : result.x !== 0 || result.y !== 0)) throw new Error('Invalid coordinates');
      return result.code === 'ok' ? ` X: ${result.x} · Y: ${result.y}.` : '';
    },
  });
}
