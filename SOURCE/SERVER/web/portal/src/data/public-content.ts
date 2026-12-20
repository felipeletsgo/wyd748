// Editorial content is reviewed in Git and published with the static portal.
// Do not fill unknown values with estimates or describe planned systems as live.
export const clientRelease = {
  version: 2,
  clientVersion: '7.48.207',
  feedVersion: 48207,
  publishedAt: '2026-12-20' as string | null,
  launcherVersion: null,
  minimumLauncherVersion: null,
  fullClient: {
    clientVersion: '7.48.2',
    url: 'https://drive.google.com/file/d/1VNzYivklX0UkRxIBRGOOsEmv6jn42k6-/view?usp=drive_link' as string | null,
    // Size and digest identify the current owner-hosted Google Drive archive.
    sizeBytes: 261362963 as number | null,
    sha256: '331ccfe480143cfa20921c02007ca0dd50ecb54aa3ba16644c1b8ae2370bc94d' as string | null,
  },
  patch: { url: '/patch/patch-48207.zip' },
  // This is a website receipt, not a replacement for the legacy launcher feed.
  updateFeed: '/patch/update.htm',
} as const;

// News posts are Markdown files in src/content/news (one per post).
import { news } from './news';
import revisions from './release-index.json';
import { checkReleases } from './release-index';
export { news };

export const changelog = [
  { date: '2026-12-20', category: 'Client and server', title: 'Client 7.48.207 — Beta fixes', entries: [
    'This beta update fixes inventory, NPC stores, guild marks, and the Windows client. Open WYDLauncher to install the update.',
    'Esta atualização beta corrige o inventário, as lojas de NPCs, os emblemas de guilda e o cliente Windows. Abra o WYDLauncher para instalar a atualização.',
  ] },
  { date: '2026-12-13', category: 'Client and server', title: 'Client 7.48.206 — Equipment and skill costs', entries: [
    'Check the new equipment prices and mana costs for 28 skills. Walking into view no longer triggers a teleport effect.',
    'Confira os novos preços de equipamentos e os custos de mana de 28 habilidades. Entrar no campo de visão de outro jogador deixou de causar o efeito de teleporte.',
  ] },
  { date: '2026-12-12', category: 'Client and server', title: 'Client 7.48.205 — Client settings and Training Camp', entries: [
    'The game restores missing client settings. Carbunkle offers buffs near Kibita. The Orc Chief no longer appears in the Training Camp.',
    'O jogo restaura as configurações ausentes. O Carbunkle oferece buffs perto da Kibita. O Chefe Orc saiu do Campo de Treinamento.',
  ] },
  { date: '2026-12-12', category: 'Client and server', title: 'Client 7.48.204 — Party EXP and quest rewards', entries: [
    'Quest items now share EXP with other Mortals in the party through level 350. This update also fixes monster damage, double hits and Trainer II rewards.',
    'Itens de quest agora compartilham EXP com os demais Mortais do grupo até o nível 350. A atualização também corrige o dano dos monstros, os golpes duplos e as recompensas do Treinador II.',
  ] },
  { date: '2026-12-11', category: 'Client and server', title: 'Client 7.48.203 — Combat and scene fixes', entries: [
    'The update includes fixes for combat, inventory, and scene changes.',
    'A atualização inclui correções de combate, inventário e trocas de mapa.',
  ] },
  { date: '2026-12-03', category: 'Client and server', title: 'Client 7.48.202 — Starter rewards in Cargo', entries: [
    'New accounts receive three bound items in Cargo. Creating another character does not duplicate the rewards.',
    'Novas contas recebem três itens vinculados no Guarda-Cargas. Criar outro personagem não duplica os itens.',
  ] },
  { date: '2026-12-01', category: 'Client and server', title: 'Client 7.48.201 — First update for 7.48.2', entries: [
    'Both channels now require the first update after the full installation. Run WYDLauncher.exe before signing in.',
    'Os dois canais exigem a primeira atualização após a instalação completa. Abra o WYDLauncher.exe antes de entrar.',
  ] },
  { date: '2026-12-01', category: 'Client and server', title: 'Client 7.48.2 — New full installation', entries: [
    'Download and extract the full client to a new folder. Open WYDLauncher.exe to check for updates.',
    'Baixe e extraia o cliente completo em uma nova pasta. Abra o WYDLauncher.exe para verificar as atualizações.',
  ] },
  { date: '2026-12-01', category: 'Client and server', title: 'Client 7.48.118 — Direct3D 11 and instance recovery', entries: [
    'The client uses Direct3D 11. Each channel restores its own saved instance rooms when it restarts.',
    'O cliente usa Direct3D 11. Cada canal restaura suas próprias salas de instância salvas ao reiniciar.',
  ] },
  { date: '2026-11-21', category: 'Client and server', title: 'Client 7.48.117 — Mount descriptions and combat display', entries: [
    'Timed mount tooltips show the activation or expiration status. Combat damage numbers stay separate for each hit.',
    'As descrições das montarias temporárias indicam quando o prazo começa ou termina. Cada acerto continua exibindo seu próprio número de dano.',
  ] },
  { date: '2026-11-20', category: 'Client and server', title: 'Client 7.48.116 — Browse the Drop list', entries: [
    'Select a monster to see its drops or an item to see which monsters drop it.',
    'Selecione um monstro para ver seus drops ou um item para ver quais monstros o soltam.',
  ] },
  { date: '2026-11-20', category: 'Client', title: 'Client 7.48.115 — Character menu icon', entries: [
    'The field menu shows the Character icon, including when you hover over it.',
    'O menu lateral exibe o ícone de Personagem, inclusive ao passar o mouse sobre ele.',
  ] },
  { date: '2026-11-20', category: 'Client and server', title: 'Client 7.48.114 — Mana and party invites', entries: [
    'The HUD keeps current mana between successive attacks and regeneration updates.',
    'Expired party invites clear from the roster. Unsupported PvP challenges display a message when accepted.',
    'O HUD mantém o MP atual entre ataques consecutivos e atualizações de regeneração.',
    'Convites de grupo expirados saem da lista. Ao aceitar um desafio PvP indisponível, o jogo exibe uma mensagem.',
  ] },
  { date: '2026-11-13', category: 'Client and server', title: 'Client 7.48.113 — Party layout', entries: [
    'Read party listings in aligned columns and confirm leadership transfers and member removals by name.',
    'Leia os grupos em colunas alinhadas e confira o nome do membro ao confirmar uma transferência de liderança ou expulsão.',
  ] },
  { date: '2026-11-13', category: 'Client and server', title: 'Client 7.48.112 — Party and Drop list', entries: [
    'Press H for the Party and Drop list tabs. Press P for Party or D for Drop list.',
    'Create, list and join parties. Leaders can set a password, transfer leadership and remove members.',
    'Pressione H para ver as abas Party e Drop list. Use P para Party ou D para Drop list.',
    'Crie, liste e entre em grupos. Líderes podem definir uma senha, transferir a liderança e remover membros.',
  ] },
  { date: '2026-11-11', category: 'Client and server', title: 'Client 7.48.111 — client update', entries: [
    'Download guild emblems over HTTPS and reject incomplete images.',
    'Baixa os emblemas de guilda por HTTPS e rejeita imagens incompletas.',
  ] },
  { date: '2026-11-10', category: 'Client and server', title: 'Client 7.48.110 — guard buff timers', entries: [
    'See Asder or Sophia at the start of the active buff bar. Hover over the icon for the remaining time.',
    'Veja Asder ou Sophia no início da barra de buffs. Passe o mouse sobre o ícone para consultar o tempo restante.',
  ] },
  { date: '2026-11-10', category: 'Client and server', title: 'Client 7.48.109 — movement, guards and Casino', entries: [
    'Improve click-to-move routes and show a marker when the client accepts a ground click.',
    'Choose Asder or Sophia as a guard for one hour. The buff bar shows the remaining time.',
    'Use the new Casino guide. The slot machine accepts bets up to one million gold and adds 10% of a lost bet to the jackpot.',
    'Melhora as rotas de movimento por clique e mostra um marcador quando o cliente aceita um clique no chão.',
    'Escolha Asder ou Sophia como guarda por uma hora. A barra de buffs mostra o tempo restante.',
    'Use o novo guia do Cassino. O caça-níquel aceita apostas de até um milhão de gold e destina 10% das apostas perdidas ao prêmio.',
  ] },
  { date: '2026-11-09', category: 'Client and server', title: 'Client 7.48.108 — progression, equipment and PvP', entries: [
    'Correct class attributes, progression points, mastery limits and Celestial and SubCelestial unlocks.',
    'Align equipment, mount and Angel bonuses with the Korean catalog. Correct excessive mana recovery from equipment.',
    'Correct Ancient weapon bonuses and PvP damage. Show PvP attack and defense in the item tooltip.',
    'Lower rain and snow volume so combat sounds are easier to hear.',
    'Corrige atributos de classe, pontos de evolução, limites de maestria e desbloqueios de Celestial e Subcelestial.',
    'Ajusta os bônus de equipamentos, montarias e Anjos com base no catálogo coreano e corrige a recuperação excessiva de mana por equipamento.',
    'Corrige os adicionais das armas Anct e o dano PvP. Exibe Ataque PvP e Defesa PvP na descrição do item.',
    'Reduz o volume da chuva e da neve para facilitar a audição dos sons de combate.',
  ] },
  { date: '2026-11-09', category: 'Client and server', title: 'Client 7.48.107 — combat effects, sounds and cape icons', entries: [
    'Restore attack effects and attack range for Beastmaster summons and restore mount attack visuals.',
    'Pick up ground items with the right mouse button when a character or monster covers them.',
    'Restore skill and world effects, ambient sounds and the ground-drop sound for Laktorerium Powder.',
    'Correct the inventory icons for 36 capes.',
    'Restaura os efeitos e o alcance dos ataques das evocações do Beastmaster e os efeitos de ataque das montarias.',
    'Use o botão direito para pegar itens no chão quando um personagem ou monstro estiver sobre eles.',
    'Restaura efeitos de habilidades e do mundo, sons ambientes e o som da Poeira de Lac ao cair no chão.',
    'Corrige os ícones de 36 capas no inventário.',
  ] },
  { date: '2026-11-09', category: 'Client and server', title: 'Client 7.48.106 — Corrupted Crystal waves', entries: [
    'The large crystal breaks into five medium crystals. Defeat all five to release four small crystals from each.',
    'Each crystal scatters single units of Laktorerium Powder. A complete encounter drops 60 units.',
    'O cristal grande se parte em cinco médios. Derrote os cinco para liberar quatro pequenos de cada um.',
    'Cada cristal espalha unidades de Poeira de Lac pelo chão. O ciclo completo rende 60 unidades.',
  ] },
  { date: '2026-11-08', category: 'Client and server', title: 'Client 7.48.105 — Corrupted Crystal aura and health', entries: [
    'The Corrupted Crystal has a persistent purple Lightning Storm aura and 100 million HP.',
    'Each event guardian and the Crystal Warden has 10 million HP.',
    'O Cristal Corrompido tem uma aura roxa contínua do Trovão e 100 milhões de HP.',
    'Cada guardião do evento e o Orc Corrompido têm 10 milhões de HP.',
  ] },
  { date: '2026-11-08', category: 'Client and server', title: 'Client 7.48.104 — Corrupted Crystal', entries: [
    'Fight the Corrupted Crystal at X 1104, Y 1711. It cracks as its HP falls and shatters to release the guards.',
    'Defeat the guards and the Crystal Warden to earn its ground drop.',
    'Open the centered Help table with H to see player commands. The camera can zoom out farther.',
    'Enfrente o Cristal Corrompido em X 1104, Y 1711. Ele racha ao perder vida e se despedaça para liberar os guardiões.',
    'Derrote os guardiões e o Orc Corrompido para receber o drop no chão.',
    'Abra a tabela de ajuda centralizada com H para ver os comandos. A câmera pode se afastar mais.',
  ] },
  { date: '2026-11-08', category: 'Client and server', title: 'Client 7.48.103 — drop search layout and interaction corrections', entries: [
    'Use a smaller drop-search window with text inside its columns and Close aligned with the frame button.',
    'Hide character and NPC names, shop signs, health bars and ground-item labels while the window is open.',
    'Clarify the selected tab, unavailable pages, loading, empty results and search failures.',
    'Improve searches with extra spaces and prevent an old response or hidden input focus from affecting a reopened window.',
    'Janela menor, textos dentro das colunas e botão Fechar alinhado à moldura.',
    'Oculta nomes de personagens e NPCs, lojas, barras de vida e nomes de itens enquanto a droplist está aberta.',
    'Melhora as abas, a paginação e os avisos de busca; corrige espaços extras, respostas antigas e o foco ao fechar.',
    'Mandatory launcher update. Feche o jogo e atualize pelo launcher antes de conectar.',
  ] },
  { date: '2026-11-08', category: 'Client and server', title: 'Client 7.48.102 — drop search clarity and spawn filtering', entries: [
    'Initial world-label occlusion change; the remaining actor render path is corrected in 7.48.103.',
    'Show the personal drop bonus separately, clarify base and adjusted chances, and improve search modes, empty results and page controls.',
    'Exclude unused NPC templates from ordinary and global-event drop results; keep configured boss, encounter and instance sources.',
    'A correção inicial dos nomes recebeu complemento na versão 7.48.103.',
    'Destaca o bônus pessoal, esclarece as chances e melhora os modos de busca, resultados vazios e paginação.',
    'Remove templates de NPC sem fonte ativa dos resultados comuns e de eventos globais; mantém as fontes configuradas de bosses, encontros e instâncias.',
    'Mandatory launcher update. Atualização obrigatória pelo launcher. In-game acceptance remains pending.',
  ] },
  { date: '2026-11-07', category: 'Client and server', title: 'Client 7.48.101 — drop search and gameplay corrections', entries: [
    'Press D to search drops by monster or item. View base chances and chances with your current drop bonus.',
    'Correct character-name layout, party feedback and visibility, skill-shop clicks and slot-machine layout.',
    'Restore quest entry tickets, collected-item stacking exclusive to the Golden Fairy, and direct gold-coin conversion.',
    'Aperte D para pesquisar drops por monstro ou item e consultar as chances básicas e com seu bônus atual.',
    'Corrige o campo de nome, mensagens e visualização do grupo, cliques na loja de skills e o layout do caça-níquel.',
    'Restaura os ingressos das quests, o agrupamento exclusivo da Fada Dourada e a conversão de moedas em gold.',
    'Mandatory launcher update. Atualização obrigatória pelo launcher. In-game acceptance remains pending.',
  ] },
  { date: '2026-11-02', category: 'Client and server', title: 'Client 7.48.100 — native HTTPS baseline', entries: [
    'Download the new full client from Google Drive. The native launcher uses HTTPS with certificate validation. Subsequent updates start at 7.48.101.',
    'Baixe o novo cliente completo pelo Google Drive. O launcher nativo usa HTTPS com validação de certificado. Os próximos updates começam em 7.48.101.',
  ] },
  { date: '2026-11-02', category: 'Client and server', title: 'Client 7.48.018 — mandatory update', entries: [
    'Close the game and update through the adapted native launcher before connecting. Existing installations do not need the full-client download.',
    'Feche o jogo e atualize pelo launcher nativo adaptado antes de conectar. Quem já tem o cliente não precisa baixar a instalação completa.',
  ] },
  { date: '2026-11-01', category: 'Server', title: 'Server update — fewer disconnects and smoother play', entries: [
    'A short database delay cancels only the failed action instead of disconnecting the player.',
    'Crowded areas load over a few moments instead of overflowing the connection; the periodic save no longer pauses commands or nearby monsters.',
    'A lost connection is detected in about a minute, and a new sign-in waits for the previous session to close.',
    'Um atraso curto do banco cancela só a ação que falhou, sem desconectar o jogador.',
    'Áreas cheias carregam em alguns instantes, sem estourar a conexão; o salvamento periódico não pausa mais comandos nem monstros próximos.',
    'Uma conexão perdida é detectada em cerca de um minuto, e um novo login espera a sessão anterior fechar.',
    'No client update is needed. Não é preciso atualizar o cliente. Gameplay acceptance remains pending.',
  ] },
  { date: '2026-10-31', category: 'Client and server', title: 'Client 7.48.017 — Cube questions and Mystic Land', entries: [
    'Cube: the room name closes after four seconds, and each question appears alone in a panel of the same size.',
    'Mystic Land: hits on patrolling monsters register along their whole route, and each monster returns five seconds after death.',
    'Mysterious Stone keeps the skill bar of each form and uses the Lactolerium icon. Two Weapon Fighting adds 10% + Trade/20, up to 26%.',
    'Cubo: o nome da sala some após quatro segundos, e cada pergunta aparece sozinha num painel do mesmo tamanho.',
    'Terra Mística: os golpes nos monstros que patrulham contam em toda a rota, e cada monstro volta cinco segundos após morrer.',
    'A Pedra Misteriosa mantém a barra de skills de cada forma e usa o ícone do Lactolerium. Empunhar Duas Armas soma 10% + Trade/20, até 26%.',
    'Every client update is mandatory. Atualização obrigatória pelo launcher. Gameplay acceptance remains pending.',
  ] },
  { date: '2026-10-30', category: 'Client and server', title: 'Client 7.48.016 — mana, spell effects and item timers', entries: [
    'Preserve high mana values in compact combat updates and correct Phoenix, Inferno, Meteor Storm, Blizzard, Resurrection and Holy Judgement effects.',
    'Correct Guardian Cannon targeting, Premium Nell item tooltips, full heal numbers and fairy timer labels and updates.',
    'Poison Mist applies four hits over 32 seconds. Iron Spear can hit one additional authorized enemy within one tile of its target.',
    'Preserva valores altos de mana e corrige efeitos de Fênix de Fogo, Inferno, Tempestade de Meteoro, Nevasca, Ressuscitar e Julgamento Divino.',
    'Corrige Canhão Guardião, tooltips no Premium Nell, números de cura e unidades e atualização do temporizador das fadas.',
    'Névoa Venenosa aplica quatro hits em 32 segundos. Lança de Ferro pode acertar um inimigo extra a até uma célula do alvo.',
    'Every client update is mandatory. Atualização obrigatória pelo launcher. Gameplay acceptance remains pending.',
  ] },
  { date: '2026-10-30', category: 'Client and server', title: 'Client 7.48.015 — equipment, skills and player reports', entries: [
    'Correct equipment critical stacking, Huntress skills, cape icons and lighting, Resurrection, Holy Judgement, Pursuit and summon area hits.',
    'Clear new Celestial skill bars, enable mount essence right click and add test amulets and 320-point crystals to ShopAmulet.',
    'Restore fast-fail crash dumps through Windows Error Reporting. Every client update is mandatory.',
    'Corrige crítico dos equipamentos, habilidades da HT, capas, Ressurreição, Julgamento Divino, Perseguição e ataques de área contra evocações.',
    'Corrige a barra do Celestial, permite âmagos com botão direito e adiciona amuletos e cristais de 320 ao ShopAmulet.',
    'Atualização obrigatória pelo launcher. Automated checks passed; actual gameplay acceptance remains pending.',
  ] },
  { date: '2026-10-30', category: 'Client', title: 'Client 7.48.014 — Apprentice Mantle icon and color', entries: [
    'Correct the Apprentice Mantle inventory icon and keep its green appearance after citizenship.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'Corrige o ícone do Manto do Aprendiz e mantém a aparência verde depois da cidadania.',
    'Atualização obrigatória: feche o jogo, abra o launcher e aguarde antes de se conectar.',
    'Automated checks passed; actual gameplay acceptance remains pending.',
  ] },
  { date: '2026-10-30', category: 'Client', title: 'Client 7.48.013 — master cape icons and crash reporting', entries: [
    'Master Hekalotia, Akeronia and Adventurer capes now reuse their matching Elite cape icons in item grids. World appearance and item identity stay unchanged.',
    'Crash diagnostics no longer launch a second process to attach to the game; in-process crash capture remains enabled.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'As capas Mestre de Hekalotia, Akeronia e Aventureiro reutilizam o ícone correspondente das capas Elite no inventário e nos equipamentos.',
    'O diagnóstico de falhas não inicia mais um segundo processo anexado ao jogo; a captura de falhas dentro do cliente continua ativa.',
    'Automated checks passed; actual gameplay acceptance remains pending.',
  ] },
  { date: '2026-10-30', category: 'Client and server', title: 'Client 7.48.012 — player report corrections', entries: [
    'Potion and ration macros keep continuous attack; automatic buffs renew on the normal cooldown; Ethereal Explosion uses a one-second delay.',
    'The server blocks PvP outside PvP areas. Another player can damage a BeastMaster summon only under PvP rules; /dispensar removes your summons.',
    'Heal keeps the displayed Hold. Sephira Resurrection is offered on a right click while dead and always revives.',
    'Cube questions and notices follow the selected language. The green cape exchange returns with its Recall Scroll reward.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'Corrige macros, Explosão Etérea, evocações do BM, PvP em área segura, Hold após Curar, Ressurreição, Cubo em português e a capa verde.',
    'Automated checks passed; actual gameplay acceptance remains pending.',
  ] },
  { date: '2026-10-29', category: 'Client and server', title: 'Client 7.48.011 — skills and combat corrections', entries: [
    'Update class skills, passives and English/Brazilian Portuguese descriptions to the reviewed server rules.',
    'Correct BeastMaster form switching, Thorn Wall collisions and damage, Rapid Hit targeting and continuous attack.',
    'Restore the Berserk weapon effect and the faces of Dancing Girl and Student Set costumes.',
    'Holy Judgement preserves at least 1 HP for a living caster. Cancellation blocks potions or removes Immunity.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'Atualiza habilidades, passivas e descrições EN/PT; corrige transformações, Vinha, Golpe Rápido, ataque contínuo e efeitos visuais.',
    'Julgamento Divino preserva pelo menos 1 HP. Cancelamento bloqueia poções ou remove Imunidade. Atualização obrigatória pelo launcher.',
    'Automated checks passed; actual gameplay acceptance remains pending.',
  ] },
  { date: '2026-10-28', category: 'Client and server', title: 'Client 7.48.010 — city binding and return teleport', entries: [
    'Bind the last city reached through confirmed movement and use native city bounds and return areas.',
    'Return scrolls and restart use the bound city, with the owning guild territory taking priority.',
    'Correct persistence ordering that could disconnect a player when walking into a city.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'Corrige a vinculação de cidade, o destino do retorno e a desconexão ao entrar na cidade. Atualização obrigatória pelo launcher.',
    'Automated client, server and database checks passed; actual gameplay acceptance remains pending.',
  ] },
  { date: '2026-10-27', category: 'Client and server', title: 'Client 7.48.009 — Premium Nell opening correction', entries: [
    'Accept the categorized shop catalog in the client packet dispatch so Premium Nell can open its embedded interface.',
    'Preserve the official layout, categories, prices, purchase validation and English/Brazilian Portuguese controls.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'Corrige o recebimento do catálogo que impedia a abertura do Premium Nell. Atualização obrigatória pelo launcher.',
    'Automated regression checks passed; opening, closing and purchases still require in-game confirmation.',
  ] },
  { date: '2026-10-26', category: 'Client and server', title: 'Client 7.48.008 — Premium Nell layout and categories', entries: [
    'Use the official store artwork and layout inside the game area, with a close button in the upper-right corner.',
    'Browse six items per page with search and Featured, Armia, Erion and Nifleheim categories, configurable in the catalog panel.',
    'The shop and category controls support English and Brazilian Portuguese; existing items remain in Featured until edited.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'Premium Nell ocupa a área do jogo, com arte oficial, botão de fechar e categorias configuráveis no painel: Destaque, Armia, Erion e Nifleheim.',
    'Atualização obrigatória: feche o jogo e abra o launcher. A interface e as compras ainda precisam de confirmação dentro do jogo.',
    'Automated checks passed; the updated embedded interface and purchases require in-game confirmation.',
  ] },
  { date: '2026-10-26', category: 'Client and server', title: 'Client 7.48.007 — Premium Nell startup correction', entries: [
    'Correct Premium Nell opening when WebView2 is installed by allowing its embedded shop page to load.',
    'Record the initialization stage and error code when the embedded interface fails.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'Automated checks passed; opening, closing and purchases still require in-game confirmation.',
  ] },
  { date: '2026-10-26', category: 'Client and server', title: 'Client 7.48.006 — Premium Nell and instance cleanup', entries: [
    'Open Premium Nell in an embedded WebView2 window with English and Brazilian Portuguese text, item details and purchase confirmation.',
    'Use the existing staff panel to manage the catalog; the server validates purchases and protects against duplicate requests.',
    'Create the browser only when opening Premium Nell and release it when closing the window. The native shop remains the fallback when WebView2 is unavailable.',
    'Remove retained monsters when an instance ends and include channel regression corrections and the reviewed NPC population.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'Automated checks and publication do not replace in-game acceptance of WebView2, purchases and instance transitions.',
  ] },
  { date: '2026-10-26', category: 'Client and server', title: 'Client 7.48.005 — Gryphon travel and Perzen exchanges', entries: [
    'Correct Gryphon flight progression and deliver the current Help and NPC messages in English and Brazilian Portuguese.',
    'Enable Normal, Mystic and Arcane Perzen sphere exchanges on both channels for the corresponding 30-day horses.',
    'Preserve the manually reviewed NPC population and channel settings.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'Actual Gryphon travel and Perzen exchange acceptance remain pending in-game confirmation.',
  ] },
  { date: '2026-10-25', category: 'Client and server', title: 'Client 7.48.004 — channel 2 and official population', entries: [
    'Add channel 2 to server selection and support channel transfers with srv 1 and srv 2.',
    'Load the official 7.59 generator on channel 2 with templates adapted to the 7.48 client; incompatible items are removed.',
    'Include English and Brazilian Portuguese messages for the updated NPC services.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'Automated checks passed; in-game channel transfer and complete NPC service validation remain pending.',
  ] },
  { date: '2026-10-24', category: 'Client and server', title: 'Client 7.48.003 — interface text legibility correction', entries: [
    'Restore original-size interface letters after the 7.48.002 text rendering regression.',
    'Handle overflow only in specific Character and Skill captions, using an ellipsis without shrinking glyphs.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
    'Automated checks passed; in-game visual confirmation remains pending.',
  ] },
  { date: '2026-10-24', category: 'Client and server', title: 'Client 7.48.002 — required update and text corrections', entries: [
    'Fit panel captions within their visible bounds and use consistent accented-text rendering and measurement.',
    'Validate quest subject levels before accessing the client table and describe -- correctly as global chat.',
    'Open the Colosseum inner gates with the first wave at minute 6; Colosseum monster hits deal at most 1 damage before absorption.',
    'Use STR/3 + DEX/8 for player physical attack; DEX no longer adds defense.',
    'Reserved legacy commands now return an explicit notice instead of becoming accidental whispers. These commands remain unavailable.',
    'Every client update is mandatory. Close the game and run the launcher before connecting; changing config.txt does not bypass the server check.',
    'Automated checks passed; real-client confirmation remains pending.',
  ] },
  { date: '2026-10-23', category: 'Client and server', title: 'Client 7.48.001 — new full client', entries: [
    'New full client with game text in English or Brazilian Portuguese, selected in the launcher.',
    'The launcher shows version 7.48.001 and the update history restarts from this client.',
    'Required update: the server accepts only client 7.48.001; older clients must download the new full client.',
    'Automated checks passed; real-client confirmation remains pending.',
  ] },
] as const;

checkReleases(revisions, changelog, news, clientRelease);

export const roadmap = [
  { state: 'Available', title: 'Accounts and player overview', detail: 'Register, sign in, view your saved characters and manage active website sessions.' },
  { state: 'Available', title: 'Downloads and level ranking', detail: 'Client download, launcher updates and a ranking from saved character snapshots.' },
  { state: 'Available', title: 'Guides and release information', detail: 'Getting started, troubleshooting, news, changelog and a versioned download receipt.' },
  { state: 'Testing', title: 'Gameplay and client parity', detail: 'Compatibility and visual fixes remain under testing. A build or automated test is not proof of every in-game flow.' },
  { state: 'Available', title: 'Item, skill and quest database', detail: 'Search server tables, inspect requirements and rewards, and follow related items.' },
  { state: 'Planned', title: 'Expanded game database', detail: 'Drops, crafting and full NPC relationships need validated public projections.' },
  { state: 'Planned', title: 'Events and world information', detail: 'Public schedules, boss information and guild projections need reliable server-owned data.' },
  { state: 'Planned', title: 'Password recovery and account security', detail: 'Verified recovery channels and a password-change flow that cannot be overwritten by game saves.' },
  { state: 'Planned', title: 'Guild tools and support', detail: 'Account-owned support requests and guild operations with explicit permissions.' },
  { state: 'Planned', title: 'Rewards, donations and marketplace', detail: 'Durable delivery, reconciliation and item custody are required before transactions can be enabled.' },
] as const;

export const playPages = [
  {
    slug: 'getting-started', title: 'Getting started', summary: 'From a new account to your first character.',
    sections: [
      { title: '1. Create your account', paragraphs: ['Register on this website and complete human verification. Your account name contains 4–12 letters or digits; new passwords contain 8–10 printable ASCII characters without spaces. The website and game use the same credentials.'] },
      { title: '2. Install the client', paragraphs: ['Download the full client and extract the entire archive to a folder you can write to. Keep the assets and executables together. An incremental patch is not a complete installation.'] },
      { title: '3. Update and launch', paragraphs: ['Open WYDLauncher.exe, wait for updates and press Start. Use Settings for resolution and window mode. Do not launch an old project.exe from another installation.'] },
      { title: '4. Enter the world', paragraphs: ['Sign in, create a character and enter the game. Your account panel and ranking show saved snapshots, so they may lag behind your latest actions.'] },
    ],
  },
  {
    slug: 'server', title: 'Server information', summary: 'What this test environment currently provides.',
    sections: [
      { title: 'WYD 7.48', paragraphs: ['The project pairs a 7.48-compatible Windows client with an authoritative Go game server. Character state and economy changes are validated by the server.'] },
      { title: 'Accounts and progression', paragraphs: ['Each game account has up to four character slots. The character panel displays the saved class, level and evolution. Mortal, Arch, Celestial and Subcelestial are represented in the current ranking.'] },
      { title: 'Testing status', paragraphs: ['Client compatibility and gameplay are still being validated. Availability of a feature does not mean every interaction has completed in-game testing. Follow the changelog for concrete changes.'] },
      { title: 'Rates and schedules', paragraphs: ['This page does not publish unverified rates, level caps or event schedules. Check in-game information until those values have an authoritative public feed.'] },
    ],
  },
  {
    slug: 'classes', title: 'Classes', summary: 'Four character classes are available at creation.',
    sections: [
      { title: 'TransKnight', paragraphs: ['A combat-focused class. Inspect the in-game skill descriptions and equipment requirements before choosing a build.'] },
      { title: 'Foema', paragraphs: ['A magic-focused class with Holy Magic, Black Magic and Special Magic skill groups. Exact costs and effects are shown by the game.'] },
      { title: 'BeastMaster', paragraphs: ['A class built around its distinct combat and transformation skills. Use the in-game skill tree as the source for your current build.'] },
      { title: 'Huntress', paragraphs: ['Shown as Hunter in some client screens. Its skill groups include Weapon Mastery, Survival, Trade and Capture.'] },
      { title: 'Build guidance', paragraphs: ['The Database lists base skill costs from the current server tables. Skill-specific rules and character bonuses may change actual costs and effects; use the in-game descriptions for your build.'] },
    ],
  },
  {
    slug: 'rules', title: 'Account and testing guidelines', summary: 'Keep your account safe and make bug reports useful.',
    sections: [
      { title: 'Protect your credentials', paragraphs: ['Do not share passwords, verification tokens or staff PINs. Use a password you do not use on another service. A screenshot of an error should never contain your credentials.'] },
      { title: 'Use the official download', paragraphs: ['Use the download linked from this website and update through the included launcher. Do not mix files from unrelated clients or bypass updates by editing the version counter.'] },
      { title: 'Report problems responsibly', paragraphs: ['Record the time, character, region and steps that caused a problem. Report duplication or account-access vulnerabilities privately to the server operator, without exploiting them or publishing other players’ data.'] },
      { title: 'Testing is still in progress', paragraphs: ['The roadmap distinguishes available features from planned work. These guidelines do not announce new penalties, a wipe policy or guarantees about future progression.'] },
    ],
  },
  {
    slug: 'faq', title: 'Frequently asked questions', summary: 'Installation, updates, sign-in and saved characters.',
    sections: [
      { title: 'Which executable should I open?', paragraphs: ['Open WYDLauncher.exe. It updates the client and starts WYD.exe. An older project.exe may not include current fixes.'] },
      { title: 'Human verification is unavailable', paragraphs: ['Reload the page and allow the Cloudflare verification challenge for this website. If a privacy extension blocks it, allow the challenge on this site only. Do not disable your browser security globally. If it still fails, try again later.'] },
      { title: 'I reached the registration limit', paragraphs: ['The short registration quota is five attempts per hour per network; other protective limits also apply. People sharing an internet connection may share that quota. Wait before trying again; changing account names does not reset it.'] },
      { title: 'The client reports missing files or cannot initialize', paragraphs: ['Re-extract the complete official package into a new writable folder, then run the launcher. Preserve your old folder until the new installation works. Do not download individual DLLs from unknown websites or turn off antivirus protection.'] },
      { title: 'My level or character is not updated on the website', paragraphs: ['The account panel and ranking read saved data, not a live view of your character. The panel shows the last persisted timestamp. The ranking also has a short cache and is ordered by evolution, level and experience.'] },
      { title: 'Does website logout disconnect the game?', paragraphs: ['No. Website sessions and game connections are separate. Logging out of all website sessions also does not log you out of the staff panel.'] },
      { title: 'How do I change or recover a password?', paragraphs: ['Self-service password change and recovery are not available yet. Do not send your current password or use a third-party recovery page.'] },
    ],
  },
] as const;
