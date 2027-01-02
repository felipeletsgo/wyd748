// Editorial content is reviewed in Git and published with the static portal.
// Do not fill unknown values with estimates or describe planned systems as live.
export const clientRelease = {
  version: 2,
  clientVersion: '7.48.218',
  feedVersion: 48218,
  publishedAt: '2027-01-02' as string | null,
  launcherVersion: null,
  minimumLauncherVersion: null,
  fullClient: {
    clientVersion: '7.48.2',
    url: 'https://drive.google.com/file/d/1VNzYivklX0UkRxIBRGOOsEmv6jn42k6-/view?usp=drive_link' as string | null,
    // Size and digest identify the current owner-hosted Google Drive archive.
    sizeBytes: 261362963 as number | null,
    sha256: '331ccfe480143cfa20921c02007ca0dd50ecb54aa3ba16644c1b8ae2370bc94d' as string | null,
  },
  patch: { url: '/patch/patch-48218.zip' },
  // This is a website receipt, not a replacement for the legacy launcher feed.
  updateFeed: '/patch/update.htm',
} as const;

// News posts are Markdown files in src/content/news (one per post).
import { news } from './news';
import revisions from './release-index.json';
import { checkReleases } from './release-index';
export { news };

export const changelog = [
  { date: '2027-01-02', category: 'Client and server', title: 'Client 7.48.218 — farther view, field sounds and visual corrections', entries: [
    'Players, monsters and ground items appear at 40 tiles, not 32. Monsters start to walk at the same distance.',
    'Ground shadows, grass, trees, torches, lights, water and arrows no longer appear and disappear near you as you walk.',
    'One hit no longer repeats its sound.',
    'The field has the original ambient sounds and particles, and gusts of wind in the snow region.',
    'The Jackpot, spiders and worms have their original sounds again. The winning Jackpot cells blink.',
    'The Fire, Holy Touch and Thunderbolt skills have effects closer to the original ones.',
    'Each party member has an arrow that shows the direction.',
    'Poison and other periodic damage show their number.',
    'The lights of a login, teleport or logout no longer show the place of an invisible character.',
    'The bottom bar fills the complete width of the window at 1024 x 768.',
  ], titlePT: 'Cliente 7.48.218 — visão mais longe, sons do campo e correções visuais', entriesPT: [
    'Jogadores, monstros e itens no chão aparecem a 40 posições, e não mais a 32. Os monstros começam a andar nessa mesma distância.',
    'Sombras do chão, grama, árvores, tochas, luzes, água e flechas não aparecem e somem mais perto de você enquanto anda.',
    'Um único golpe não repete mais o som.',
    'O campo tem os sons e as partículas de ambiente originais, e rajadas de vento na região de neve.',
    'O Jackpot, as aranhas e os vermes voltaram a ter os sons originais. As casas premiadas do Jackpot piscam.',
    'As habilidades Fire, Holy Touch e Thunderbolt têm efeitos mais próximos dos originais.',
    'Cada membro do grupo tem uma seta que mostra a direção.',
    'O veneno e os outros danos contínuos mostram o número do dano.',
    'As luzes de entrada, teleporte e saída não mostram mais onde está um personagem invisível.',
    'A barra de baixo ocupa toda a largura da janela em 1024 x 768.',
  ] },
  { date: '2026-12-31', category: 'Client and server', title: 'Client 7.48.217 — guild window, summons and corrections', entries: [
    'A guild invitation now opens a window with Accept and Refuse. Only a player with citizenship can found a guild.',
    'A trash button beside the gold deletes the complete inventory after a confirmation. It replaces the typed command.',
    'Cast a Beast Master summon again to give the living creatures your present INT, CON and mastery.',
    'The Minor Dragon, the lizards and 33 more creatures have their original size again.',
    'The castle scene of the login screen shows its walls, columns and trees.',
    'The ten timed premium mounts absorb 20% of the damage.',
    'The mount master warns you before a treatment that can destroy the mount. A treatment that cannot work has no charge.',
    'Ctrl and right click on a shield in the bag exchanges it with the equipped shield.',
    'Kibita and all events use the Brasilia time. The exchange of Lac scrap for one hour of Soul ended.',
    'Area skills no longer hit your guild, allies or party by mistake.',
    'The Premium shop shows each item with an icon that is part of the game files.',
    'The base drop rate returns to 100%, the rate of the original game.',
  ], titlePT: 'Cliente 7.48.217 — janela da guild, evocações e correções', entriesPT: [
    'O convite de guild agora abre uma janela com Aceitar e Recusar. Só quem tem cidadania pode fundar uma guild.',
    'Uma lixeira ao lado do gold apaga todo o inventário depois de uma confirmação. Ela substitui o comando digitado.',
    'Use a evocação do Beast Master de novo para dar às criaturas vivas sua INT, CON e maestria atuais.',
    'O Dragão Menor, os lagartos e mais 33 criaturas voltaram ao tamanho original.',
    'A cena do castelo na tela de login mostra os muros, as colunas e as árvores.',
    'As dez montarias premium com prazo absorvem 20% do dano.',
    'O mestre de montarias avisa antes de um tratamento que pode destruir a montaria. Um tratamento impossível não é cobrado.',
    'Ctrl e botão direito em um escudo da mochila troca pelo escudo equipado.',
    'O Kibita e todos os eventos usam o horário de Brasília. A troca de resto de Lac por uma hora de Soul acabou.',
    'As habilidades em área não acertam mais sua guild, aliados ou grupo por engano.',
    'A loja Premium mostra cada item com um ícone que já vem nos arquivos do jogo.',
    'A taxa base de drop volta a 100%, a taxa do jogo original.',
  ] },
  { date: '2026-12-28', category: 'Client and server', title: 'Client 7.48.216 — guild board, sky and visual corrections', entries: [
    'The new guild board opens with the F key, beside the party tab. Leaders manage the members, and each member sees who is online and the last visit.',
    'Item icons now stay in their cells at wide resolutions.',
    'The sky has a new blue day, a sunset and a night with a moon and more stars.',
    'The fog and the horizon now match the sky, and more of the scenery appears in the distance.',
    'The login screen changes between three scenes, and the character size follows the original client.',
    'Refined armor, the camera angle, the chat, the speech balloon and the notices are closer to the original client.',
    'The Help pages have content in English and Portuguese. The E key uses a courage tonic, and the A key no longer changes the C.C mode.',
    'Monsters that you can see no longer stand still until you come closer.',
    'Fast actions no longer wait for the answer to the previous one.',
    'The spells of the TransKnight deal less damage to other players.',
  ], titlePT: 'Cliente 7.48.216 — quadro da guild, céu e correções visuais', entriesPT: [
    'O novo quadro da guild abre com a tecla F, ao lado da aba de grupo. Os líderes gerenciam os membros, e cada membro vê quem está online e a última visita.',
    'Os ícones dos itens agora ficam dentro dos espaços em resoluções largas.',
    'O céu tem um novo azul de dia, pôr do sol e noite com lua e mais estrelas.',
    'A neblina e o horizonte agora combinam com o céu, e mais cenário aparece ao longe.',
    'A tela de login alterna entre três cenas, e o tamanho dos personagens segue o cliente original.',
    'As armaduras refinadas, o ângulo da câmera, o chat, o balão de fala e os avisos estão mais próximos do cliente original.',
    'As páginas da Ajuda têm conteúdo em português e inglês. A tecla E usa o tônico de coragem, e a tecla A não muda mais o modo C.C.',
    'Os monstros que você já vê não ficam mais parados até você chegar perto.',
    'Ações rápidas não esperam mais a resposta da ação anterior.',
    'As magias do TransKnight causam menos dano em outros jogadores.',
  ] },
  { date: '2026-12-27', category: 'Client and server', title: 'Client 7.48.215 — PvP balance, honor shop and buffs', entries: [
    'Fights between players last longer. The damage uses a new calculation, and each class has its own balance.',
    'Between players, Mana Control moves 80% of the damage to MP. A Foema now gets 1 maximum MP for each INT point.',
    'HP and MP potions now have a 500 ms delay, also in C.C mode and with the Q key. The Great Potion has a 2-second delay.',
    'The Master of Honor is now in Armia, near Kibita. He sells for the honor that a ghost shop gives: 1 point for each 10 minutes.',
    'Buffs, food, experience boxes and equipped fairies no longer lose time while you are offline. Items of 7, 15 and 30 days keep their end date.',
    'You cannot attack a member of your guild or of your allied guild while both of you show the guild. Area skills follow this rule too.',
    'Instance monsters are now level 399.',
    'Lainy now sells the grade C armor of the Huntress.',
    'Repliction, Oriharucon powder and the hatch accelerator can now be traded. No Repliction has a resale value.',
    'Items that cannot be traded can no longer be dropped on the ground.',
  ], titlePT: 'Cliente 7.48.215 — equilíbrio do PvP, loja de honra e buffs', entriesPT: [
    'As lutas entre jogadores duram mais. O dano usa um cálculo novo e cada classe tem seu próprio equilíbrio.',
    'Entre jogadores, o Controle de Mana passa 80% do dano para o MP. A Foema agora ganha 1 de MP máximo por ponto de INT.',
    'As poções de HP e MP agora têm intervalo de 500 ms, também no modo C.C e na tecla Q. A Great Potion tem intervalo de 2 segundos.',
    'O Mestre de Honra agora fica em Armia, perto da Kibita. Ele vende pela honra que a loja fantasma dá: 1 ponto a cada 10 minutos.',
    'Buffs, comidas, baús de experiência e fadas equipadas não perdem mais tempo com você offline. Itens de 7, 15 e 30 dias mantêm a data de término.',
    'Não dá para atacar um membro da sua guild ou da guild aliada enquanto os dois mostram a guild. As magias em área também seguem essa regra.',
    'Os monstros das instâncias agora são de nível 399.',
    'A Lainy agora vende o set de classe C da Huntress.',
    'As Classes, a Poeira de Oriharucon e o Acelerador de Nascimento agora podem ser trocados. Nenhuma Classe tem valor de revenda.',
    'Itens que não podem ser trocados não podem mais ser jogados no chão.',
  ] },
  { date: '2026-12-26', category: 'Client and server', title: 'Client 7.48.214 — Repliction D resale', entries: [
    'Repliction D no longer has a resale value at NPCs.',
  ], titlePT: 'Cliente 7.48.214 — venda da Classe D', entriesPT: [
    'A Classe D não tem mais valor de venda nos NPCs.',
  ] },
  { date: '2026-12-26', category: 'Client and server', title: 'Client 7.48.213 — Repliction prices, experience and confirmation window', entries: [
    'Shop prices are now 2,000 gold for Repliction A, 5,000 for Repliction B and 10,000 for Repliction C. They have no resale value.',
    'Each monster now gives 350 base experience. We will adjust individual monsters later.',
    'Orc Lord no longer drops the Hecate Ring.',
    'The title and the message of the confirmation window are now centered.',
  ], titlePT: 'Cliente 7.48.213 — preços das Classes A, B e C, experiência e janela de confirmação', entriesPT: [
    'Na loja, a Classe A agora custa 2.000 de gold, a Classe B 5.000 e a Classe C 10.000. Elas não têm valor de revenda.',
    'Cada monstro agora dá 350 de experiência base. Vamos ajustar monstros individualmente depois.',
    'O Orc Lord não solta mais o Anel de Hecate.',
    'O título e a mensagem da janela de confirmação agora ficam centralizados.',
  ] },
  { date: '2026-12-26', category: 'Client and server', title: 'Client 7.48.212 — Performance, Noatum gates and Hell Gate', entries: [
    'The game no longer becomes slower after a visit to large water areas.',
    'Attackers can now hit and break the first three gates of the Noatum castle during the war.',
    'A click on a closed gate without its key shows a message and no longer disconnects the player.',
    'In the last Hell Gate room, monsters that cannot reach Dionys now move and attack the players.',
    'Lich Vatama has the correct lich mage appearance.',
  ], titlePT: 'Cliente 7.48.212 — desempenho, portões de Noatum e Portão Infernal', entriesPT: [
    'O jogo não fica mais lento depois de passar por áreas grandes de água.',
    'Os atacantes agora conseguem atingir e derrubar os três primeiros portões do castelo de Noatum durante a guerra.',
    'Clicar em um portão fechado sem a chave mostra um aviso e não desconecta mais o jogador.',
    'Na última sala do Portão Infernal, os monstros que não alcançam o Dionys agora se movem e atacam os jogadores.',
    'O Lich Vatama aparece com o visual correto de mago lich.',
  ] },
  { date: '2026-12-25', category: 'Client and server', title: 'Client 7.48.211 — Stacks, NPC prices and gold limit', entries: [
    'More items stack, such as runes, treasure boxes, lottery tickets, Return Scrolls and Warp Scrolls.',
    'Crafting NPCs and item use spend one unit from a stack. The rest stays in the inventory.',
    'NPC purchase and sale prices follow the number of units in the stack. Scrolls and potions have no resale value.',
    'Characters and Cargo now hold up to 4,000,000,000 gold.',
    'Silver bars cost their full gold value for every class.',
  ], titlePT: 'Cliente 7.48.211 — pilhas, preços de NPC e limite de gold', entriesPT: [
    'Mais itens empilham, como runas, baús do tesouro, cupons da sorte, Pergaminhos Retorno e Pergaminhos do Teleporte.',
    'Os NPCs de criação e o uso de itens gastam uma unidade da pilha. O resto fica no inventário.',
    'Os preços de compra e venda nos NPCs seguem a quantidade da pilha. Pergaminhos e poções não têm valor de revenda.',
    'Personagens e Cargo agora guardam até 4.000.000.000 de gold.',
    'As barras de prata custam o valor cheio em gold para todas as classes.',
  ] },
  { date: '2026-12-25', category: 'Client and server', title: 'Client 7.48.210 — Aligned texts and Gold Fairy grouping', entries: [
    'Buttons, titles and lists now show centered texts in server selection, character creation, character selection and the game windows.',
    'With the Gold Fairy equipped, essences, basic potions and other stackable drops group in the inventory.',
  ], titlePT: 'Cliente 7.48.210 — textos alinhados e agrupamento da Fada Dourada', entriesPT: [
    'Botões, títulos e listas agora mostram textos centralizados na seleção de servidor, na criação e na seleção de personagem e nas janelas do jogo.',
    'Com a Fada Dourada equipada, essências, poções básicas e outros drops acumuláveis se agrupam no inventário.',
  ] },
  { date: '2026-12-22', category: 'Client and server', title: 'Client 7.48.209 — Interface fixes and beta reset', entries: [
    'This beta update fixes the monster counter, the Water exit timer, the Griphon Master panel, the arrival camera, and the guild invitation button.',
    'The beta server started again with an empty database. Register a new account to play.',
  ], titlePT: 'Cliente 7.48.209 — correções de interface e reinício do beta', entriesPT: [
    'Esta atualização beta corrige o contador de monstros, o tempo de saída da Water, o painel do Griphon Master, a câmera na chegada e o botão de convite da guilda.',
    'O servidor beta recomeçou com o banco de dados vazio. Registre uma nova conta para jogar.',
  ] },
  { date: '2026-12-21', category: 'Client and server', title: 'Client 7.48.208 — Beta fixes', entries: [
    'This beta update fixes world rendering, dialog layout, and NPC interactions. The portal is available in English and Brazilian Portuguese.',
  ], titlePT: 'Cliente 7.48.208 — correções do beta', entriesPT: [
    'Esta atualização beta corrige a renderização do cenário, a exibição das mensagens e as interações com NPCs. O portal está disponível em inglês e português brasileiro.',
  ] },
  { date: '2026-12-20', category: 'Client and server', title: 'Client 7.48.207 — Beta fixes', entries: [
    'This beta update fixes inventory, NPC stores, guild marks, and the Windows client. Open WYDLauncher to install the update.',
  ], titlePT: "Cliente 7.48.207 — correções do beta", entriesPT: [
    'Esta atualização beta corrige o inventário, as lojas de NPCs, os emblemas de guilda e o cliente Windows. Abra o WYDLauncher para instalar a atualização.',
  ] },
  { date: '2026-12-13', category: 'Client and server', title: 'Client 7.48.206 — Equipment and skill costs', entries: [
    'Check the new equipment prices and mana costs for 28 skills. Walking into view no longer triggers a teleport effect.',
  ], titlePT: "Cliente 7.48.206 — equipamentos e custos de habilidades", entriesPT: [
    'Confira os novos preços de equipamentos e os custos de mana de 28 habilidades. Entrar no campo de visão de outro jogador deixou de causar o efeito de teleporte.',
  ] },
  { date: '2026-12-12', category: 'Client and server', title: 'Client 7.48.205 — Client settings and Training Camp', entries: [
    'The game restores missing client settings. Carbunkle offers buffs near Kibita. The Orc Chief no longer appears in the Training Camp.',
  ], titlePT: "Cliente 7.48.205 — configurações do cliente e Campo de Treinamento", entriesPT: [
    'O jogo restaura as configurações ausentes. O Carbunkle oferece buffs perto da Kibita. O Chefe Orc saiu do Campo de Treinamento.',
  ] },
  { date: '2026-12-12', category: 'Client and server', title: 'Client 7.48.204 — Party EXP and quest rewards', entries: [
    'Quest items now share EXP with other Mortals in the party through level 350. This update also fixes monster damage, double hits and Trainer II rewards.',
  ], titlePT: "Cliente 7.48.204 — EXP de grupo e recompensas de missões", entriesPT: [
    'Itens de quest agora compartilham EXP com os demais Mortais do grupo até o nível 350. A atualização também corrige o dano dos monstros, os golpes duplos e as recompensas do Treinador II.',
  ] },
  { date: '2026-12-11', category: 'Client and server', title: 'Client 7.48.203 — Combat and scene fixes', entries: [
    'The update includes fixes for combat, inventory, and scene changes.',
  ], titlePT: "Cliente 7.48.203 — correções de combate e de cena", entriesPT: [
    'A atualização inclui correções de combate, inventário e trocas de mapa.',
  ] },
  { date: '2026-12-03', category: 'Client and server', title: 'Client 7.48.202 — Starter rewards in Cargo', entries: [
    'New accounts receive three bound items in Cargo. Creating another character does not duplicate the rewards.',
  ], titlePT: "Cliente 7.48.202 — recompensas iniciais no Guarda-Cargas", entriesPT: [
    'Novas contas recebem três itens vinculados no Guarda-Cargas. Criar outro personagem não duplica os itens.',
  ] },
  { date: '2026-12-01', category: 'Client and server', title: 'Client 7.48.201 — First update for 7.48.2', entries: [
    'Both channels now require the first update after the full installation. Run WYDLauncher.exe before signing in.',
  ], titlePT: "Cliente 7.48.201 — primeira atualização do 7.48.2", entriesPT: [
    'Os dois canais exigem a primeira atualização após a instalação completa. Abra o WYDLauncher.exe antes de entrar.',
  ] },
  { date: '2026-12-01', category: 'Client and server', title: 'Client 7.48.2 — New full installation', entries: [
    'Download and extract the full client to a new folder. Open WYDLauncher.exe to check for updates.',
  ], titlePT: "Cliente 7.48.2 — nova instalação completa", entriesPT: [
    'Baixe e extraia o cliente completo em uma nova pasta. Abra o WYDLauncher.exe para verificar as atualizações.',
  ] },
  { date: '2026-12-01', category: 'Client and server', title: 'Client 7.48.118 — Direct3D 11 and instance recovery', entries: [
    'The client uses Direct3D 11. Each channel restores its own saved instance rooms when it restarts.',
  ], titlePT: "Cliente 7.48.118 — Direct3D 11 e recuperação de instâncias", entriesPT: [
    'O cliente usa Direct3D 11. Cada canal restaura suas próprias salas de instância salvas ao reiniciar.',
  ] },
  { date: '2026-11-21', category: 'Client and server', title: 'Client 7.48.117 — Mount descriptions and combat display', entries: [
    'Timed mount tooltips show the activation or expiration status. Combat damage numbers stay separate for each hit.',
  ], titlePT: "Cliente 7.48.117 — descrições de montarias e exibição de combate", entriesPT: [
    'As descrições das montarias temporárias indicam quando o prazo começa ou termina. Cada acerto continua exibindo seu próprio número de dano.',
  ] },
  { date: '2026-11-20', category: 'Client and server', title: 'Client 7.48.116 — Browse the Drop list', entries: [
    'Select a monster to see its drops or an item to see which monsters drop it.',
  ], titlePT: "Cliente 7.48.116 — navegação na lista de drops", entriesPT: [
    'Selecione um monstro para ver seus drops ou um item para ver quais monstros o soltam.',
  ] },
  { date: '2026-11-20', category: 'Client', title: 'Client 7.48.115 — Character menu icon', entries: [
    'The field menu shows the Character icon, including when you hover over it.',
  ], titlePT: "Cliente 7.48.115 — ícone de Personagem", entriesPT: [
    'O menu lateral exibe o ícone de Personagem, inclusive ao passar o mouse sobre ele.',
  ] },
  { date: '2026-11-20', category: 'Client and server', title: 'Client 7.48.114 — Mana and party invites', entries: [
    'The HUD keeps current mana between successive attacks and regeneration updates.',
    'Expired party invites clear from the roster. Unsupported PvP challenges display a message when accepted.',
  ], titlePT: "Cliente 7.48.114 — MP e convites de grupo", entriesPT: [
    'O HUD mantém o MP atual entre ataques consecutivos e atualizações de regeneração.',
    'Convites de grupo expirados saem da lista. Ao aceitar um desafio PvP indisponível, o jogo exibe uma mensagem.',
  ] },
  { date: '2026-11-13', category: 'Client and server', title: 'Client 7.48.113 — Party layout', entries: [
    'Read party listings in aligned columns and confirm leadership transfers and member removals by name.',
  ], titlePT: "Cliente 7.48.113 — layout da aba Grupo", entriesPT: [
    'Leia os grupos em colunas alinhadas e confira o nome do membro ao confirmar uma transferência de liderança ou expulsão.',
  ] },
  { date: '2026-11-13', category: 'Client and server', title: 'Client 7.48.112 — Party and Drop list', entries: [
    'Press H for the Party and Drop list tabs. Press P for Party or D for Drop list.',
    'Create, list and join parties. Leaders can set a password, transfer leadership and remove members.',
  ], titlePT: "Cliente 7.48.112 — grupos e lista de drops", entriesPT: [
    'Pressione H para ver as abas Party e Drop list. Use P para Party ou D para Drop list.',
    'Crie, liste e entre em grupos. Líderes podem definir uma senha, transferir a liderança e remover membros.',
  ] },
  { date: '2026-11-11', category: 'Client and server', title: 'Client 7.48.111 — client update', entries: [
    'Download guild emblems over HTTPS and reject incomplete images.',
  ], titlePT: "Cliente 7.48.111 — atualização do cliente", entriesPT: [
    'Baixa os emblemas de guilda por HTTPS e rejeita imagens incompletas.',
  ] },
  { date: '2026-11-10', category: 'Client and server', title: 'Client 7.48.110 — guard buff timers', entries: [
    'See Asder or Sophia at the start of the active buff bar. Hover over the icon for the remaining time.',
  ], titlePT: "Cliente 7.48.110 — duração dos bônus dos guardas", entriesPT: [
    'Veja Asder ou Sophia no início da barra de buffs. Passe o mouse sobre o ícone para consultar o tempo restante.',
  ] },
  { date: '2026-11-10', category: 'Client and server', title: 'Client 7.48.109 — movement, guards and Casino', entries: [
    'Improve click-to-move routes and show a marker when the client accepts a ground click.',
    'Choose Asder or Sophia as a guard for one hour. The buff bar shows the remaining time.',
    'Use the new Casino guide. The slot machine accepts bets up to one million gold and adds 10% of a lost bet to the jackpot.',
  ], titlePT: "Cliente 7.48.109 — movimento, guardas e Cassino", entriesPT: [
    'Melhora as rotas de movimento por clique e mostra um marcador quando o cliente aceita um clique no chão.',
    'Escolha Asder ou Sophia como guarda por uma hora. A barra de buffs mostra o tempo restante.',
    'Use o novo guia do Cassino. O caça-níquel aceita apostas de até um milhão de gold e destina 10% das apostas perdidas ao prêmio.',
  ] },
  { date: '2026-11-09', category: 'Client and server', title: 'Client 7.48.108 — progression, equipment and PvP', entries: [
    'Correct class attributes, progression points, mastery limits and Celestial and SubCelestial unlocks.',
    'Align equipment, mount and Angel bonuses with the Korean catalog. Correct excessive mana recovery from equipment.',
    'Correct Ancient weapon bonuses and PvP damage. Show PvP attack and defense in the item tooltip.',
    'Lower rain and snow volume so combat sounds are easier to hear.',
  ], titlePT: "Cliente 7.48.108 — evolução, equipamentos e PvP", entriesPT: [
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
  ], titlePT: "Cliente 7.48.107 — efeitos de combate, sons e ícones de capas", entriesPT: [
    'Restaura os efeitos e o alcance dos ataques das evocações do Beastmaster e os efeitos de ataque das montarias.',
    'Use o botão direito para pegar itens no chão quando um personagem ou monstro estiver sobre eles.',
    'Restaura efeitos de habilidades e do mundo, sons ambientes e o som da Poeira de Lac ao cair no chão.',
    'Corrige os ícones de 36 capas no inventário.',
  ] },
  { date: '2026-11-09', category: 'Client and server', title: 'Client 7.48.106 — Corrupted Crystal waves', entries: [
    'The large crystal breaks into five medium crystals. Defeat all five to release four small crystals from each.',
    'Each crystal scatters single units of Laktorerium Powder. A complete encounter drops 60 units.',
  ], titlePT: "Cliente 7.48.106 — ondas do Cristal Corrompido", entriesPT: [
    'O cristal grande se parte em cinco médios. Derrote os cinco para liberar quatro pequenos de cada um.',
    'Cada cristal espalha unidades de Poeira de Lac pelo chão. O ciclo completo rende 60 unidades.',
  ] },
  { date: '2026-11-08', category: 'Client and server', title: 'Client 7.48.105 — Corrupted Crystal aura and health', entries: [
    'The Corrupted Crystal has a persistent purple Lightning Storm aura and 100 million HP.',
    'Each event guardian and the Crystal Warden has 10 million HP.',
  ], titlePT: "Cliente 7.48.105 — aura e vida do Cristal Corrompido", entriesPT: [
    'O Cristal Corrompido tem uma aura roxa contínua do Trovão e 100 milhões de HP.',
    'Cada guardião do evento e o Orc Corrompido têm 10 milhões de HP.',
  ] },
  { date: '2026-11-08', category: 'Client and server', title: 'Client 7.48.104 — Corrupted Crystal', entries: [
    'Fight the Corrupted Crystal at X 1104, Y 1711. It cracks as its HP falls and shatters to release the guards.',
    'Defeat the guards and the Crystal Warden to earn its ground drop.',
    'Open the centered Help table with H to see player commands. The camera can zoom out farther.',
  ], titlePT: "Cliente 7.48.104 — Cristal Corrompido", entriesPT: [
    'Enfrente o Cristal Corrompido em X 1104, Y 1711. Ele racha ao perder vida e se despedaça para liberar os guardiões.',
    'Derrote os guardiões e o Orc Corrompido para receber o drop no chão.',
    'Abra a tabela de ajuda centralizada com H para ver os comandos. A câmera pode se afastar mais.',
  ] },
  { date: '2026-11-08', category: 'Client and server', title: 'Client 7.48.103 — drop search layout and interaction corrections', entries: [
    'Use a smaller drop-search window with text inside its columns and Close aligned with the frame button.',
    'Hide character and NPC names, shop signs, health bars and ground-item labels while the window is open.',
    'Clarify the selected tab, unavailable pages, loading, empty results and search failures.',
    'Improve searches with extra spaces and prevent an old response or hidden input focus from affecting a reopened window.',
    'Mandatory launcher update.',
  ], titlePT: "Cliente 7.48.103 — layout e controles da busca de drops", entriesPT: [
    'Janela menor, textos dentro das colunas e botão Fechar alinhado à moldura.',
    'Oculta nomes de personagens e NPCs, lojas, barras de vida e nomes de itens enquanto a droplist está aberta.',
    'Melhora as abas, a paginação e os avisos de busca; corrige espaços extras, respostas antigas e o foco ao fechar.',
    'Feche o jogo e atualize pelo launcher antes de conectar.',
  ] },
  { date: '2026-11-08', category: 'Client and server', title: 'Client 7.48.102 — drop search clarity and spawn filtering', entries: [
    'Initial world-label occlusion change; the remaining actor render path is corrected in 7.48.103.',
    'Show the personal drop bonus separately, clarify base and adjusted chances, and improve search modes, empty results and page controls.',
    'Exclude unused NPC templates from ordinary and global-event drop results; keep configured boss, encounter and instance sources.',
    'Mandatory launcher update.',
  ], titlePT: "Cliente 7.48.102 — clareza na busca de drops e filtro de fontes", entriesPT: [
    'A correção inicial dos nomes recebeu complemento na versão 7.48.103.',
    'Destaca o bônus pessoal, esclarece as chances e melhora os modos de busca, resultados vazios e paginação.',
    'Remove templates de NPC sem fonte ativa dos resultados comuns e de eventos globais; mantém as fontes configuradas de bosses, encontros e instâncias.',
    'Atualização obrigatória pelo launcher.',
  ] },
  { date: '2026-11-07', category: 'Client and server', title: 'Client 7.48.101 — drop search and gameplay corrections', entries: [
    'Press D to search drops by monster or item. View base chances and chances with your current drop bonus.',
    'Correct character-name layout, party feedback and visibility, skill-shop clicks and slot-machine layout.',
    'Restore quest entry tickets, collected-item stacking exclusive to the Golden Fairy, and direct gold-coin conversion.',
    'Mandatory launcher update.',
  ], titlePT: "Cliente 7.48.101 — busca de drops e correções no jogo", entriesPT: [
    'Aperte D para pesquisar drops por monstro ou item e consultar as chances básicas e com seu bônus atual.',
    'Corrige o campo de nome, mensagens e visualização do grupo, cliques na loja de skills e o layout do caça-níquel.',
    'Restaura os ingressos das quests, o agrupamento exclusivo da Fada Dourada e a conversão de moedas em gold.',
    'Atualização obrigatória pelo launcher.',
  ] },
  { date: '2026-11-02', category: 'Client and server', title: 'Client 7.48.100 — native HTTPS baseline', entries: [
    'Download the new full client from Google Drive. The native launcher uses HTTPS with certificate validation. Subsequent updates start at 7.48.101.',
  ], titlePT: "Cliente 7.48.100 — instalação com launcher nativo HTTPS", entriesPT: [
    'Baixe o novo cliente completo pelo Google Drive. O launcher nativo usa HTTPS com validação de certificado. Os próximos updates começam em 7.48.101.',
  ] },
  { date: '2026-11-02', category: 'Client and server', title: 'Client 7.48.018 — mandatory update', entries: [
    'Close the game and update through the adapted native launcher before connecting. Existing installations do not need the full-client download.',
  ], titlePT: "Cliente 7.48.018 — atualização obrigatória", entriesPT: [
    'Feche o jogo e atualize pelo launcher nativo adaptado antes de conectar. Quem já tem o cliente não precisa baixar a instalação completa.',
  ] },
  { date: '2026-11-01', category: 'Server', title: 'Server update — fewer disconnects and smoother play', entries: [
    'A short database delay cancels only the failed action instead of disconnecting the player.',
    'Crowded areas load over a few moments instead of overflowing the connection; the periodic save no longer pauses commands or nearby monsters.',
    'A lost connection is detected in about a minute, and a new sign-in waits for the previous session to close.',
    'No client update is needed.',
  ], titlePT: "Atualização do servidor — menos quedas e jogo mais fluido", entriesPT: [
    'Um atraso curto do banco cancela só a ação que falhou, sem desconectar o jogador.',
    'Áreas cheias carregam em alguns instantes, sem estourar a conexão; o salvamento periódico não pausa mais comandos nem monstros próximos.',
    'Uma conexão perdida é detectada em cerca de um minuto, e um novo login espera a sessão anterior fechar.',
    'O cliente pode continuar na versão atual.',
  ] },
  { date: '2026-10-31', category: 'Client and server', title: 'Client 7.48.017 — Cube questions and Mystic Land', entries: [
    'Cube: the room name closes after four seconds, and each question appears alone in a panel of the same size.',
    'Mystic Land: hits on patrolling monsters register along their whole route, and each monster returns five seconds after death.',
    'Mysterious Stone keeps the skill bar of each form and uses the Lactolerium icon. Two Weapon Fighting adds 10% + Trade/20, up to 26%.',
    'Every client update is mandatory.',
  ], titlePT: "Cliente 7.48.017 — perguntas do Cubo e Terra Mística", entriesPT: [
    'Cubo: o nome da sala some após quatro segundos, e cada pergunta aparece sozinha num painel do mesmo tamanho.',
    'Terra Mística: os golpes nos monstros que patrulham contam em toda a rota, e cada monstro volta cinco segundos após morrer.',
    'A Pedra Misteriosa mantém a barra de skills de cada forma e usa o ícone do Lactolerium. Empunhar Duas Armas soma 10% + Trade/20, até 26%.',
    'Atualização obrigatória pelo launcher.',
  ] },
  { date: '2026-10-30', category: 'Client and server', title: 'Client 7.48.016 — mana, spell effects and item timers', entries: [
    'Preserve high mana values in compact combat updates and correct Phoenix, Inferno, Meteor Storm, Blizzard, Resurrection and Holy Judgement effects.',
    'Correct Guardian Cannon targeting, Premium Nell item tooltips, full heal numbers and fairy timer labels and updates.',
    'Poison Mist applies four hits over 32 seconds. Iron Spear can hit one additional authorized enemy within one tile of its target.',
    'Every client update is mandatory.',
  ], titlePT: "Cliente 7.48.016 — MP, efeitos de magias e duração de itens", entriesPT: [
    'Preserva valores altos de mana e corrige efeitos de Fênix de Fogo, Inferno, Tempestade de Meteoro, Nevasca, Ressuscitar e Julgamento Divino.',
    'Corrige Canhão Guardião, tooltips no Premium Nell, números de cura e unidades e atualização do temporizador das fadas.',
    'Névoa Venenosa aplica quatro hits em 32 segundos. Lança de Ferro pode acertar um inimigo extra a até uma célula do alvo.',
    'Atualização obrigatória pelo launcher.',
  ] },
  { date: '2026-10-30', category: 'Client and server', title: 'Client 7.48.015 — equipment, skills and player reports', entries: [
    'Correct equipment critical stacking, Huntress skills, cape icons and lighting, Resurrection, Holy Judgement, Pursuit and summon area hits.',
    'Clear new Celestial skill bars, enable mount essence right click and add test amulets and 320-point crystals to ShopAmulet.',
    'Restore fast-fail crash dumps through Windows Error Reporting. Every client update is mandatory.',
  ], titlePT: "Cliente 7.48.015 — equipamentos, habilidades e relatos de jogadores", entriesPT: [
    'Corrige crítico dos equipamentos, habilidades da HT, capas, Ressurreição, Julgamento Divino, Perseguição e ataques de área contra evocações.',
    'Corrige a barra do Celestial, permite âmagos com botão direito e adiciona amuletos e cristais de 320 ao ShopAmulet.',
    'Restaura os relatórios de falha imediata pelo Windows Error Reporting. A atualização é obrigatória.',
  ] },
  { date: '2026-10-30', category: 'Client', title: 'Client 7.48.014 — Apprentice Mantle icon and color', entries: [
    'Correct the Apprentice Mantle inventory icon and keep its green appearance after citizenship.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.014 — ícone e cor do Manto do Aprendiz", entriesPT: [
    'Corrige o ícone do Manto do Aprendiz e mantém a aparência verde depois da cidadania.',
    'Atualização obrigatória: feche o jogo, abra o launcher e aguarde antes de se conectar.',
  ] },
  { date: '2026-10-30', category: 'Client', title: 'Client 7.48.013 — master cape icons and crash reporting', entries: [
    'Master Hekalotia, Akeronia and Adventurer capes now reuse their matching Elite cape icons in item grids. World appearance and item identity stay unchanged.',
    'Crash diagnostics no longer launch a second process to attach to the game; in-process crash capture remains enabled.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.013 — ícones de capas Mestre e relatórios de falha", entriesPT: [
    'As capas Mestre de Hekalotia, Akeronia e Aventureiro reutilizam o ícone correspondente das capas Elite no inventário e nos equipamentos.',
    'O diagnóstico de falhas não inicia mais um segundo processo anexado ao jogo; a captura de falhas dentro do cliente continua ativa.',
    'Todas as atualizações são obrigatórias. Feche o jogo e abra o launcher antes de conectar.',
  ] },
  { date: '2026-10-30', category: 'Client and server', title: 'Client 7.48.012 — player report corrections', entries: [
    'Potion and ration macros keep continuous attack; automatic buffs renew on the normal cooldown; Ethereal Explosion uses a one-second delay.',
    'The server blocks PvP outside PvP areas. Another player can damage a BeastMaster summon only under PvP rules; /dispensar removes your summons.',
    'Heal keeps the displayed Hold. Sephira Resurrection is offered on a right click while dead and always revives.',
    'Cube questions and notices follow the selected language. The green cape exchange returns with its Recall Scroll reward.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.012 — correções relatadas por jogadores", entriesPT: [
    'Corrige macros, Explosão Etérea, evocações do BM, PvP em área segura, Hold após Curar, Ressurreição, Cubo em português e a capa verde.',
    'Todas as atualizações são obrigatórias. Feche o jogo e abra o launcher antes de conectar.',
  ] },
  { date: '2026-10-29', category: 'Client and server', title: 'Client 7.48.011 — skills and combat corrections', entries: [
    'Update class skills, passives and English/Brazilian Portuguese descriptions to the reviewed server rules.',
    'Correct BeastMaster form switching, Thorn Wall collisions and damage, Rapid Hit targeting and continuous attack.',
    'Restore the Berserk weapon effect and the faces of Dancing Girl and Student Set costumes.',
    'Holy Judgement preserves at least 1 HP for a living caster. Cancellation blocks potions or removes Immunity.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.011 — correções de habilidades e combate", entriesPT: [
    'Atualiza habilidades, passivas e descrições EN/PT; corrige transformações, Vinha, Golpe Rápido, ataque contínuo e efeitos visuais.',
    'Julgamento Divino preserva pelo menos 1 HP. Cancelamento bloqueia poções ou remove Imunidade. Atualização obrigatória pelo launcher.',
  ] },
  { date: '2026-10-28', category: 'Client and server', title: 'Client 7.48.010 — city binding and return teleport', entries: [
    'Bind the last city reached through confirmed movement and use native city bounds and return areas.',
    'Return scrolls and restart use the bound city, with the owning guild territory taking priority.',
    'Correct persistence ordering that could disconnect a player when walking into a city.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.010 — vínculo com cidades e teleporte de retorno", entriesPT: [
    'Corrige a vinculação de cidade, o destino do retorno e a desconexão ao entrar na cidade. Atualização obrigatória pelo launcher.',
  ] },
  { date: '2026-10-27', category: 'Client and server', title: 'Client 7.48.009 — Premium Nell opening correction', entries: [
    'Accept the categorized shop catalog in the client packet dispatch so Premium Nell can open its embedded interface.',
    'Preserve the official layout, categories, prices, purchase validation and English/Brazilian Portuguese controls.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.009 — correção na abertura da Premium Nell", entriesPT: [
    'Corrige o recebimento do catálogo que impedia a abertura do Premium Nell. Atualização obrigatória pelo launcher.',
  ] },
  { date: '2026-10-26', category: 'Client and server', title: 'Client 7.48.008 — Premium Nell layout and categories', entries: [
    'Use the official store artwork and layout inside the game area, with a close button in the upper-right corner.',
    'Browse six items per page with search and Featured, Armia, Erion and Nifleheim categories, configurable in the catalog panel.',
    'The shop and category controls support English and Brazilian Portuguese; existing items remain in Featured until edited.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.008 — layout e categorias da Premium Nell", entriesPT: [
    'Premium Nell ocupa a área do jogo, com arte oficial, botão de fechar e categorias configuráveis no painel: Destaque, Armia, Erion e Nifleheim.',
    'Atualização obrigatória: feche o jogo e abra o launcher. A interface e as compras ainda precisam de confirmação dentro do jogo.',
  ] },
  { date: '2026-10-26', category: 'Client and server', title: 'Client 7.48.007 — Premium Nell startup correction', entries: [
    'Correct Premium Nell opening when WebView2 is installed by allowing its embedded shop page to load.',
    'Record the initialization stage and error code when the embedded interface fails.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.007 — correção na abertura da Premium Nell", entriesPT: [
    'Permite carregar a loja integrada da Premium Nell quando o WebView2 está instalado.',
    'Registra a etapa de inicialização e o código de erro quando a interface integrada falha.',
    'Todas as atualizações são obrigatórias. Feche o jogo e abra o launcher antes de conectar.',
  ] },
  { date: '2026-10-26', category: 'Client and server', title: 'Client 7.48.006 — Premium Nell and instance cleanup', entries: [
    'Open Premium Nell in an embedded WebView2 window with English and Brazilian Portuguese text, item details and purchase confirmation.',
    'Use the existing staff panel to manage the catalog; the server validates purchases and protects against duplicate requests.',
    'Create the browser only when opening Premium Nell and release it when closing the window. The native shop remains the fallback when WebView2 is unavailable.',
    'Remove retained monsters when an instance ends and include channel regression corrections and the reviewed NPC population.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.006 — Premium Nell e limpeza de instâncias", entriesPT: [
    'Abra a Premium Nell numa janela WebView2 com texto em inglês e português do Brasil, detalhes de itens e confirmação de compra.',
    'Use o painel da equipe para gerenciar o catálogo. O servidor valida as compras e protege contra solicitações duplicadas.',
    'O jogo cria o navegador ao abrir a loja e o libera ao fechar. Quando o WebView2 está indisponível, o jogo abre a loja nativa.',
    'O servidor remove monstros restantes no fim da instância, corrige os canais e inclui a população de NPCs revisada.',
    'Todas as atualizações são obrigatórias. Feche o jogo e abra o launcher antes de conectar.',
  ] },
  { date: '2026-10-26', category: 'Client and server', title: 'Client 7.48.005 — Gryphon travel and Perzen exchanges', entries: [
    'Correct Gryphon flight progression and deliver the current Help and NPC messages in English and Brazilian Portuguese.',
    'Enable Normal, Mystic and Arcane Perzen sphere exchanges on both channels for the corresponding 30-day horses.',
    'Preserve the manually reviewed NPC population and channel settings.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.005 — viagens de grifo e trocas de Perzen", entriesPT: [
    'Corrige o voo do grifo e inclui a ajuda e as mensagens dos NPCs em inglês e português do Brasil.',
    'Ativa as trocas das esferas Normal, Mística e Arcana de Perzen nos dois canais pelas montarias de 30 dias correspondentes.',
    'Preserva a população de NPCs revisada e as configurações dos canais.',
    'Todas as atualizações são obrigatórias. Feche o jogo e abra o launcher antes de conectar.',
  ] },
  { date: '2026-10-25', category: 'Client and server', title: 'Client 7.48.004 — channel 2 and official population', entries: [
    'Add channel 2 to server selection and support channel transfers with srv 1 and srv 2.',
    'Load the official 7.59 generator on channel 2 with templates adapted to the 7.48 client; incompatible items are removed.',
    'Include English and Brazilian Portuguese messages for the updated NPC services.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.004 — canal 2 e população oficial", entriesPT: [
    'Adiciona o canal 2 à seleção de servidores e permite transferências com srv 1 e srv 2.',
    'Carrega no canal 2 o gerador oficial 7.59 com modelos adaptados ao cliente 7.48 e remove itens incompatíveis.',
    'Inclui mensagens em inglês e português do Brasil para os serviços atualizados dos NPCs.',
    'Todas as atualizações são obrigatórias. Feche o jogo e abra o launcher antes de conectar.',
  ] },
  { date: '2026-10-24', category: 'Client and server', title: 'Client 7.48.003 — interface text legibility correction', entries: [
    'Restore original-size interface letters after the 7.48.002 text rendering regression.',
    'Handle overflow only in specific Character and Skill captions, using an ellipsis without shrinking glyphs.',
    'Every client update is mandatory. Close the game and run the launcher before connecting.',
  ], titlePT: "Cliente 7.48.003 — correção da legibilidade da interface", entriesPT: [
    'Restaura o tamanho original das letras após a regressão de exibição da versão 7.48.002.',
    'Aplica reticências a algumas legendas de personagem e habilidades longas, mantendo o tamanho das letras.',
    'Todas as atualizações são obrigatórias. Feche o jogo e abra o launcher antes de conectar.',
  ] },
  { date: '2026-10-24', category: 'Client and server', title: 'Client 7.48.002 — required update and text corrections', entries: [
    'Fit panel captions within their visible bounds and use consistent accented-text rendering and measurement.',
    'Validate quest subject levels before accessing the client table and describe -- correctly as global chat.',
    'Open the Colosseum inner gates with the first wave at minute 6; Colosseum monster hits deal at most 1 damage before absorption.',
    'Use STR/3 + DEX/8 for player physical attack; DEX no longer adds defense.',
    'Reserved legacy commands now return an explicit notice instead of becoming accidental whispers. These commands remain unavailable.',
    'Every client update is mandatory. Close the game and run the launcher before connecting; changing config.txt does not bypass the server check.',
  ], titlePT: "Cliente 7.48.002 — atualizações obrigatórias e correções de interface", entriesPT: [
    'Ajusta as legendas dos painéis e padroniza a exibição e a medição de texto com acentos.',
    'Valida o nível das missões antes de acessar as tabelas do cliente e identifica -- como conversa global.',
    'Abre os portões internos do Coliseu com a primeira onda no sexto minuto. Monstros do evento causam até 1 de dano antes da absorção.',
    'O ataque físico usa STR/3 + DEX/8. DEX deixou de somar defesa.',
    'Comandos antigos reservados exibem aviso de indisponibilidade e deixam de gerar mensagens privadas acidentais.',
    'Todas as atualizações são obrigatórias. Feche o jogo e abra o launcher antes de conectar. Editar config.txt não altera a verificação do servidor.',
  ] },
  { date: '2026-10-23', category: 'Client and server', title: 'Client 7.48.001 — new full client', entries: [
    'New full client with game text in English or Brazilian Portuguese, selected in the launcher.',
    'The launcher shows version 7.48.001 and the update history restarts from this client.',
    'Required update: the server accepts only client 7.48.001; older clients must download the new full client.',
  ], titlePT: "Cliente 7.48.001 — novo cliente completo", entriesPT: [
    'O novo cliente completo tem texto em inglês e português do Brasil. Selecione o idioma no launcher.',
    'O launcher mostra a versão 7.48.001. O histórico de atualizações recomeça nesta versão.',
    'O servidor exige o cliente 7.48.001. Quem usa uma versão anterior precisa baixar o cliente completo.',
  ] },
] as const;

checkReleases(revisions, changelog, news, clientRelease);

export const roadmap = [
  { state: 'Available', title: 'Accounts and player overview', detail: 'Register, sign in, view your saved characters and manage active website sessions.' },
  { state: 'Available', title: 'Downloads and level ranking', detail: 'Client download, launcher updates and a ranking from saved character snapshots.' },
  { state: 'Available', title: 'Guides and release information', detail: 'Getting started, troubleshooting, news, changelog and a versioned download receipt.' },
  { state: 'Testing', title: 'Gameplay and client parity', detail: 'Compatibility and visual fixes remain under testing. A build or automated test is not proof of every in-game flow.' },
  { state: 'Available', title: 'Item, skill and quest database', detail: 'Search server tables, inspect requirements and rewards, and follow related items.' },
  { state: 'Planned', title: 'Expanded game database', detail: 'Drops, crafting and the relations between NPCs, items and quests.' },
  { state: 'Planned', title: 'Events and world information', detail: 'Event schedules and boss information on this website.' },
  { state: 'Available', title: 'Password recovery and account security', detail: 'Change your password on this website, or recover it with the email address of the account.' },
  { state: 'Planned', title: 'Account support', detail: 'Support requests linked to your account.' },
  { state: 'Available', title: 'Guild pages and marks', detail: 'See public guild profiles. The leader changes the guild mark on this website.' },
  { state: 'Planned', title: 'Donations and marketplace', detail: 'Payments and the player marketplace are not open yet.' },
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
      { title: 'WYD-Go', paragraphs: ['The project pairs a 7.48-compatible Windows client with an authoritative Go game server. Character state and economy changes are validated by the server.'] },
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
      { title: 'How do I change or recover a password?', paragraphs: ['To change it, sign in on this website and open “Change password”. If you forgot it, use “Forgot your password?” on the login page. This works only for an account that has an email address. We never ask for your password in a message.'] },
    ],
  },
] as const;
