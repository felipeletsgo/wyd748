# Auditoria estÃ¡tica W2PP x WYD-Go

> Historical record. Use [server operations](server/operations.md) for current guidance.

## Escopo e regra de evidÃªncia

Este documento consolida diferenÃ§as funcionais e arquiteturais observadas entre
o cÃ³digo legado em `W2PP/Code/TMSrv/` e o servidor atual em
`SOURCE/SERVER/internal/`. O objetivo Ã© identificar lacunas reais, diferenÃ§as
intencionais e extensÃµes especÃ­ficas do W2PP sem transformar o W2PP em fonte de
paridade para o WYD 7.48.

O W2PP Ã© apenas material comparativo. Para afirmar `PARIDADE_NATIVA`, a
autoridade continua sendo o client/runtime 7.48 e a evidÃªncia nativa registrada
por decompilaÃ§Ã£o/Ghidra. Uma rotina existente no W2PP pode ser customizaÃ§Ã£o,
experimento, cÃ³digo posterior ou comportamento incompatÃ­vel com o alvo 7.48.

Esta Ã© uma auditoria **estÃ¡tica**. Ela nÃ£o declara `CLIENT_TESTED` e nÃ£o implica
que cada fluxo listado foi exercitado em runtime.

Os comandos e caminhos de candidatos preservados nas seÃ§Ãµes de validaÃ§Ã£o sÃ£o
registros histÃ³ricos. NÃ£o os copie para novos builds. Use [build and
integration](build-and-integration.md), que envia executÃ¡veis Go para
`build/<task>/` na raiz.

### Estados usados

| Estado | Significado |
| --- | --- |
| `EQUIVALENTE` | O comportamento principal estÃ¡ representado nos dois projetos, sem divergÃªncia relevante encontrada nesta auditoria. |
| `DIFERENTE` | Ambos cobrem o domÃ­nio, mas contrato, lifecycle, persistÃªncia ou regras diferem. |
| `AUSENTE_NO_GO` | O fluxo especÃ­fico do W2PP nÃ£o tem implementaÃ§Ã£o correspondente encontrada no Go. |
| `W2PP_CUSTOM` | ExtensÃ£o especÃ­fica do W2PP; nÃ£o deve ser tratada automaticamente como lacuna do 7.48. |
| `INTENCIONALMENTE_REMOVIDO` | O comportamento existe ou existiu no legado, mas foi deliberadamente excluÃ­do do projeto atual. |
| `GO_ONLY/MODERNIZADO` | O Go possui controle ou arquitetura adicional sem equivalente direto relevante no W2PP auditado. |
| `NAO_VERIFICADO` | A origem/paridade nativa ainda precisa de evidÃªncia 7.48 antes de qualquer decisÃ£o de implementaÃ§Ã£o. |

## Resumo executivo

A comparaÃ§Ã£o nÃ£o sustenta a hipÃ³tese de que o WYD-Go esteja simplesmente
"faltando o W2PP". Uma parte considerÃ¡vel do que aparece como arquivo/handler no
W2PP foi redistribuÃ­da no Go entre `game`, `data`, `store`, `wire`, `control` e
`webadmin`, ou foi substituÃ­da por uma arquitetura autoritativa mais explÃ­cita.

The 2026-09-15 Extraction implementation is historical. The current 7.48 server ignores this command. Alchemy remains active.

Update, 2026-11-01: Colosseum N/M/A now has a Go runtime, schedule, waves,
gates, tier rules and staff controls. Its implementation is not absent;
see [Colosseum controls](server/website-feature-status.md#colosseum-and-ox-controls--2026-10-21).
Exact W2PP or native 7.48 equivalence remains a separate evidence question.
Arena Real and the complete Castle Zakum event retain their optional,
unverified scope. Do not promote W2PP-specific behavior to a 7.48 requirement.

NÃ£o sÃ£o lacunas: recompra desativada, visibilidade, ChangeCity/home city,
desafios entre jogadores, Cubo, guerras de guilda/torre, mounts bÃ¡sicos,
progressÃ£o em geral e os recursos modernos de quiz/global drop/WebAdmin. VÃ¡rios
mÃ³dulos do W2PP â€” donate/PIX, BattlePass, captcha, filtro de drop, teleport custom,
skins de montaria e compositores genÃ©ricos â€” sÃ£o extensÃµes prÃ³prias e opcionais.

## Matriz de protocolo e dispatcher

O `W2PP/Code/TMSrv/ProcessClientMessage.cpp` concentra handlers em um dispatcher
monolÃ­tico. O Go distribui o protocolo em handlers por domÃ­nio a partir de
`SOURCE/SERVER/internal/game/world.go` e arquivos especializados.

| DomÃ­nio / fluxo | W2PP | WYD-Go | Estado | Impacto / recomendaÃ§Ã£o |
| --- | --- | --- | --- | --- |
| Account secure | `_MSG_AccountSecure` valida modo/pacote e encaminha ao DBServer | autenticaÃ§Ã£o, sessÃ£o e persistÃªncia sÃ£o integradas Ã  arquitetura Go | `DIFERENTE` | NÃ£o portar o encaminhamento ao DBServer; comparar apenas os efeitos observÃ¡veis exigidos pelo 7.48. |
| Entidade fora de visÃ£o | `_MSG_NoViewMob` | `internal/game/visibility.go` e testes de visibilidade autoritativa | `GO_ONLY/MODERNIZADO` | NÃ£o Ã© handler ausente; comportamento foi realocado. |
| ChangeCity / cidade vinculada | `_MSG_ChangeCity.cpp` deriva a cidade de `TargetX/Y`; `DoRecall` lÃª os bits `0xC0` de Merchant | `playerHomeCitySpawn`, vÃ­nculo por passo confirmado e teleporte, `onChangeCity` idempotente | `GO_ONLY/MODERNIZADO` | Corrigida a dependÃªncia exclusiva do aviso do client; ver regressÃ£o abaixo. NÃ£o promover o destino planejado a posiÃ§Ã£o autoritativa. |
| Desafio entre jogadores | lÃ³gica antiga aparece em infraestrutura de ranking/duel; `_MSG_ReqRanking.cpp` ativo hoje sÃ³ consulta informaÃ§Ã£o | `onPlayerChallenge` em `protocol_misc.go`, modos 0..4, TTL, validaÃ§Ã£o de proximidade/visibilidade e proteÃ§Ã£o contra replay | `GO_ONLY/MODERNIZADO` | NÃ£o confundir `_MSG_ReqRanking` ativo com o lifecycle antigo comentado. |
| Recompra de item | opcode legado `0x3E8` | rejeiÃ§Ã£o explÃ­cita testada em `security_test.go` | `INTENCIONALMENTE_REMOVIDO` | NÃ£o reintroduzir. A decisÃ£o de produto Ã© nÃ£o ter recompra. |
| Quiz | handlers legados incluem `_MSG_AnswerQuiz` | evento autoritativo em `quiz.go`/`quiz_round.go`, UI coordenada, token por rodada, deadline e entrega server-side | `GO_ONLY/MODERNIZADO` | Manter o servidor como fonte da verdade; respostas forjadas/tardias/repetidas devem continuar invÃ¡lidas. |
| Integridade do client | sem equivalente direto relevante nesta comparaÃ§Ã£o | challenge/response coordenado e testes em `client_integrity*` | `GO_ONLY/MODERNIZADO` | Recurso de seguranÃ§a adicional do Go. |

### CorreÃ§Ã£o de vÃ­nculo de cidade â€” 2026-09-15

`MODERNIZACAO_COMPATIVEL`, sem mudanÃ§a de opcode ou layout. ComparaÃ§Ã£o solicitada
com `W2PP/Code/TMSrv/_MSG_ChangeCity.cpp`, `W2PP/Code/Basedef.cpp`
(`BASE_GetVillage` e `g_pGuildZone`) e `W2PP/Code/TMSrv/Server.cpp` (`DoRecall`):
os limites das quatro cidades e os bits de vÃ­nculo jÃ¡ correspondiam Ã  regra
comparada. A lacuna estava na atualizaÃ§Ã£o do vÃ­nculo, nÃ£o na escolha do spawn.

O Go descartava `0x291` fora da cidade, mesmo quando o client jÃ¡ havia entrado
visualmente e o movimento autoritativo ainda estava em andamento. O aviso do
client nÃ£o Ã© repetido a cada passo. Teleportes tambÃ©m gravavam a conta sem
alterar os bits de cidade. Isso preservava Nippleheim apÃ³s visitar Armia.

- `handlers.go`: estÃ¡gio dos bits de cidade pela posiÃ§Ã£o confirmada, commit
  com rollback dos dois scores e aviso repetido sem nova gravaÃ§Ã£o.
- `player_movement.go`: vÃ­nculo apÃ³s cada passo aceito, sem antecipar destinos
  bloqueados/cancelados; preserva a cidade atravessada mesmo se o lote termina
  fora dela. Falha de save permite nova tentativa no prÃ³ximo passo/aviso.
- `teleports.go`: posiÃ§Ã£o e vÃ­nculo participam do mesmo save/rollback.
- `quest.go`: teleporte de recompensa inclui o vÃ­nculo na transaÃ§Ã£o jÃ¡ existente,
  sem segundo commit independente de itens/contadores.
- `home_city_test.go`: aviso antecipado, quatro cidades, login da conta salva,
  renascimento, repetiÃ§Ã£o, rejeiÃ§Ãµes, passagem pela borda, falha/retry de save
  e commit/rollback de teleporte comum e de quest.

ValidaÃ§Ã£o: `STATICALLY VERIFIED` e `AUTOMATED TESTED`. Os testes novos de entrada
e teleporte falharam antes da correÃ§Ã£o e passaram depois; executados tambÃ©m
`go test -count=1 ./...`, `go vet ./...`,
`go build -o bin/tm-home-city.exe ./cmd/server` e `git diff --check`.
`WYD_TEST_POSTGRES_URL` estava configurada para a suÃ­te; a nova regressÃ£o de
quest usa store de teste e nÃ£o comprova sozinha o fluxo real do jogo. Candidato gerado em
`SOURCE/SERVER/bin/tm-home-city.exe`, sem substituir/reiniciar o `SOURCE/SERVER/tm.exe`
em execuÃ§Ã£o. `CLIENT_TESTED` pendente: visitar Armia partindo de Nippleheim,
sair/reentrar e morrer/renascer com o novo servidor instalado.

## Crafting e composiÃ§Ã£o

Go implements seven artisans and Alchemy. Validate ingredients and persist successful mutations before publication.

| Fluxo | W2PP | WYD-Go | Estado | Prioridade / decisÃ£o |
| --- | --- | --- | --- | --- |
| Alquimia | `W2PP/Code/TMSrv/_MSG_CombineItemAlquimia.cpp` e `GetMatchCombineAlquimia` | `onCombineAlquimia`: `0x2E1`/84 bytes, dez receitas, aprendizado, snapshot, refinaÃ§Ã£o, consumo e rollback testados | `GO_ONLY/MODERNIZADO` | Implementado; interaÃ§Ã£o in-game pendente. Sem custo de gold: `10 x level` pertence Ã  skill 85. |
| Extraction | W2PP | 0x2D4, 20 bytes | Historical | Compatibility no-op. Celestial extraction remains separate. |
| Dedekinto | `_MSG_CombineItemDedekinto.cpp` | sem peer direto estabelecido | `W2PP_CUSTOM` / `NAO_VERIFICADO` | NÃ£o portar atÃ© comprovar a origem 7.48; envolve evoluÃ§Ã£o/reset, taxas e transformaÃ§Ãµes de IDs. |
| Shany | `_MSG_CombineItemShany.cpp` | sem peer direto estabelecido | `W2PP_CUSTOM` / `NAO_VERIFICADO` | Fluxo aleatÃ³rio/configurÃ¡vel; tratar como opcional atÃ© evidÃªncia nativa. |
| Compositor genÃ©rico | `NewCompositor.cpp` | o Go possui compositor 7.48 especÃ­fico, nÃ£o o engine arbitrÃ¡rio DB/config-driven | `W2PP_CUSTOM` | NÃ£o Ã© substituto obrigatÃ³rio do compositor atual. |
| Jephi | `NewJephi.cpp` | nenhum peer direto estabelecido | `W2PP_CUSTOM` | Trocas/crafting especÃ­ficos (peÃ§as, gold, pÃ³s, soul etc.); avaliar como feature independente. |

### Historical skill review, 2026-09-15

The W2PP comparison documents historical behavior. The 7.48 dispatcher ignores 0x2D4.
The December 15 cleanup removed the dormant Extraction recipe and its preparation path.
Alchemy retains learned skill, account ownership, inventory snapshot and replay checks.
- A receita zero de Alquimia usa sucesso/validade separados: o W2PP confunde
  esse Ã­ndice com receita invÃ¡lida. NÃ£o foram copiados o RNG reiniciado por
  pedido nem o retorno sem save do ramo de quantidade bÃ´nus.
- `affects.go`: Desintoxicar preserva regeneraÃ§Ã£o positiva e usa aprendizado
  do conjurador para remover o efeito 32; Samaritano redireciona aggro hostil
  apenas no mesmo espaÃ§o de jogo. Limites de alvos e Limite da Alma tÃªm
  testes especÃ­ficos; o cooldown server-side de 102 Ã© de um segundo, mas
  isso nÃ£o comprova o comportamento da barra/cooldown no client.
- `skill_summons.go`: casting one learned BM summon skill creates one creature
  per learned type. Mastery affects attributes. Summons belong only to their
  owner and stay outside parties. A cast that creates no creature refunds MP;
  partial creation retains the charge. See [current rules](server/operations.md#bm-learned-summons-2026-11-08).
- PvP: defesa dobrada no cÃ¡lculo comum de skill, Ethereal com escolha entre
  queima de MP e dispel, e parry de Exterminar cobertos por testes. Propostas
  ofensivas para 79/86 foram descartadas: o catÃ¡logo 7.48 as define como buffs
  (`Affect` 37/31), agora exercitados pela rota real de cast.
- `TestAllSkillCatalogEntriesHaveClassifiedRoute` Ã© triagem das entradas
  0..103 (103 reservada), nÃ£o prova funcional de todas as passivas/affects.

ValidaÃ§Ã£o desta revisÃ£o: `go test -count=1 ./...`, `go vet ./...`,
`go build -o bin/server-skills-check.exe ./cmd/server` e testes focados com
`-race` de crafting, summons, Samaritano e Desintoxicar passaram. A variÃ¡vel
`WYD_TEST_POSTGRES_URL` estava configurada na suÃ­te; os novos testes de rollback
dos handlers usam store de teste, nÃ£o uma execuÃ§Ã£o de crafting pelo jogo.
O candidato nÃ£o foi instalado e nenhum servidor foi reiniciado.

No client, foi revisado o commit `92e16ad7` e reexecutado
`.agents/research/client748/skill-visual-audit.ps1`: 104 entradas, 89 ativas e
86.400 projeÃ§Ãµes de animaÃ§Ã£o, sem falhas nos checks cobertos. NÃ£o houve nova
ediÃ§Ã£o C++/asset nesta revisÃ£o, nem novo build C++. A evidÃªncia de build anterior
e as lacunas permanecem em
`../.agents/research/client748/flows/combat/skill-visual-dispatch.md`.
Ainda faltam inspeÃ§Ã£o dinÃ¢mica de partÃ­culas/poses (incluindo montaria),
efeitos criados fora do dispatcher, revisÃ£o semÃ¢ntica restante das passivas
e testes in-game de combate/crafting. `STATICALLY VERIFIED` e `AUTOMATED TESTED`
aplicam-se apenas aos checks descritos; nÃ£o declarar todas as skills corretas.

## Eventos e instÃ¢ncias

| Evento | W2PP | WYD-Go | Estado | Impacto / recomendaÃ§Ã£o |
| --- | --- | --- | --- | --- |
| Arena Real | `ArenaReal.cpp` contÃ©m scheduler/estado especÃ­fico | existe infraestrutura genÃ©rica de PvP/eventos, mas nÃ£o a mesma Arena Real | `AUSENTE_NO_GO` + `NAO_VERIFICADO` | Prioridade mÃ©dia/opcional atÃ© comprovar que o comportamento pertence ao alvo desejado. |
| Colosseum N/M/A | `CColiseu*` event state machines | Go runtime, schedule, waves, gates, tier restrictions and staff controls exist | `DIFERENTE` + `NAO_VERIFICADO` | Validate any claimed W2PP/native equivalence separately; use the current feature contract. |
| Castle Zakum | `CCastleZakum.cpp` | hÃ¡ gates, chaves, party, timers e bosses genÃ©ricos, nÃ£o o evento Zakum completo | `AUSENTE_NO_GO` + `NAO_VERIFICADO` | A infraestrutura reduz o custo, mas o evento continua especÃ­fico e opcional. |
| Cubo | `CCubo.cpp` | `big_cube.go` + `item_instances.go`: estÃ¡gios, instÃ¢ncia isolada, timers, contagem de mobs, quiz, EXP, persistÃªncia e recompensas | `DIFERENTE` / `GO_ONLY/MODERNIZADO` | NÃ£o tratar como ausÃªncia. Comparar regras pontuais somente se houver bug ou requisito concreto. |
| Drop global | extensÃ£o atual do projeto Go | `global_drop.go` + WebAdmin e testes | `GO_ONLY/MODERNIZADO` | Feature jÃ¡ implementada no modelo autoritativo do projeto. |

## Guildas, guerras e torre

O W2PP concentra a guerra de torre em `CWarTower.cpp`: scheduler por dia/hora,
countdown, spawn da torre, captura pela guilda que a mata, janela de guerra e
fama ao vencedor.

O Go possui implementaÃ§Ã£o substancial em `internal/game/guild_wars.go` e
arquivos de guilda relacionados, com estado persistido, agenda, notices, spawn e
captura de torre, restriÃ§Ãµes de proprietÃ¡rio, janela de batalha, recompensa de
fama, recuperaÃ§Ã£o apÃ³s restart e integraÃ§Ã£o com guerras de cidade. Os testes
`guild_war_test.go`, `guild_scheduled_wars_test.go` e
`guild_city_contract_test.go` exercitam partes importantes desse contrato.

| Fluxo | Estado | ObservaÃ§Ã£o |
| --- | --- | --- |
| DeclaraÃ§Ã£o de guerra entre guildas | `DIFERENTE` | O Go implementa `0xE0E`, valida autoria/alvo e lifecycle de declaraÃ§Ã£o recÃ­proca. |
| Guerra de torre agendada | `DIFERENTE` / modernizada | HÃ¡ equivalÃªncia semÃ¢ntica ampla, mas scheduler, persistÃªncia e lifecycle nÃ£o foram provados campo a campo idÃªnticos ao W2PP. |
| Guerra de cidade | `GO_ONLY/MODERNIZADO` em relaÃ§Ã£o ao recorte auditado | Integrada ao mesmo estado autoritativo de guerras no Go. |

O cÃ³digo e os testes atuais prevalecem sobre snapshots antigos de implementaÃ§Ã£o
ao avaliar guerras de guilda.

## Ranking, player info e duel

Esses itens precisam ser separados porque o W2PP mistura cÃ³digo ativo e
infraestrutura antiga:

- `_MSG_ReqRanking.cpp` ativo apenas chama `ConsultaInfoPlayer(conn, tDuel)` e
  retorna; a lÃ³gica antiga de duel no arquivo estÃ¡ comentada.
- `Server.cpp` ainda contÃ©m infraestrutura como `ProcessRanking`/`DoRanking`.
- `Ranking.cpp` e `RequestAlias.cpp` mantÃªm ranking/top-list e integraÃ§Ã£o com DB.
- O Go jÃ¡ tem `onPlayerChallenge` para convite/aceite de desafio, incluindo
  validaÃ§Ã£o de espaÃ§o de gameplay, visibilidade, TTL e proteÃ§Ã£o contra replay.

Portanto, `ReqRanking`, leaderboard/player-info e duelo nÃ£o devem ser
registrados como uma Ãºnica feature ausente. Cada consumidor deve ser comparado
separadamente quando houver requisito concreto.

## ExtensÃµes especÃ­ficas do W2PP

Os itens abaixo nÃ£o sÃ£o, por si, lacunas do WYD-Go. Eles devem ser tratados como
features opcionais e sÃ³ entram na trilha de paridade caso apareÃ§a evidÃªncia
nativa 7.48 independente.

| ExtensÃ£o W2PP | Fonte principal | Estado | ObservaÃ§Ã£o |
| --- | --- | --- | --- |
| Alias multiplexer | `RequestAlias.cpp` | `W2PP_CUSTOM` | Agrupa donate, mail, ranking, captcha, BattlePass, reconnect e outros serviÃ§os. |
| Teleporte arbitrÃ¡rio | `RequestTeleport.cpp` / handler correspondente | `W2PP_CUSTOM` | Coordenadas arbitrÃ¡rias, cooldown e restriÃ§Ãµes prÃ³prias; distinto de portals/teleports/admin teleport do Go. |
| Donate shop / Ruby | `DonateShop.cpp`, `_MSG_ReqShopDonate` | `W2PP_CUSTOM` | Camada de monetizaÃ§Ã£o especÃ­fica. |
| PIX / transferÃªncia de conta | `_MSG_SendPix`, `GeradorPix.cpp` | `W2PP_CUSTOM` | Campos SQL e fluxo de pagamento/transferÃªncia externos ao core 7.48. |
| reCaptcha | `reCaptcha.cpp` | `W2PP_CUSTOM` | Anti-bot/event-entry prÃ³prio. |
| Filtro/lista de drops | `FiltroDrop.cpp` e handlers de filtro/lista | `W2PP_CUSTOM` | UI/DB adicional. |
| Skins/trajes de montaria | `tMontarias.cpp`, `_MSG_SendTraje` | `W2PP_CUSTOM` | NÃ£o confundir com suporte bÃ¡sico a montarias, jÃ¡ existente no Go. |
| BattlePass | integraÃ§Ã£o via aliases/handlers custom | `W2PP_CUSTOM` | Sistema de progressÃ£o/monetizaÃ§Ã£o opcional. |
| `_MSG_ReqNPC` custom | `NewCompositor.cpp` | `W2PP_CUSTOM` | Roteia compositor genÃ©rico prÃ³prio. |
| Aposta Freyja / `0x3D1` | handler legado | `W2PP_CUSTOM` / stub inativo | O cÃ³digo auditado retorna manutenÃ§Ã£o em determinada regiÃ£o; nÃ£o Ã© gap de core significativo. |
| ItemLevel staged rewards | `ItemLevel.cpp` | `W2PP_CUSTOM` / `NAO_VERIFICADO` | ProgressÃ£o por chave interna, itens/buffs/sets especÃ­ficos; exigir evidÃªncia nativa antes de adotar. |

## Quests e progressÃ£o

`_MSG_Quest.cpp` no W2PP Ã© um switch monolÃ­tico com muitos caminhos. No Go a
progressÃ£o foi dividida entre `ascension.go`, `arch_crystals.go`, `celestial.go`,
`quest.go`, `quest_rewards.go` e respectivos testes.

Por isso, `_MSG_Quest` **nÃ£o deve ser classificado em bloco como ausente**.
Branches concretos ainda nÃ£o comparados permanecem `NAO_VERIFICADO`; quando uma
diferenÃ§a gerar bug/requisito real, a anÃ¡lise deve ser feita branch a branch e
confrontada com evidÃªncia nativa 7.48.

## Recursos existentes no Go sem peer direto relevante no W2PP

Estes recursos sÃ£o parte positiva da arquitetura atual e nÃ£o devem ser
eliminados para aproximar artificialmente os projetos:

- desafio/resposta de integridade do client (`0x1C1/0x2C2`);
- mensagens coordenadas `0x105/0x106`;
- quiz autoritativo com round token, deadline e proteÃ§Ã£o contra
  forge/late/replay;
- persistÃªncia PostgreSQL transacional/assÃ­ncrona com fences de estado;
- WebAdmin como control plane;
- evento de drop global configurÃ¡vel;
- controles administrativos de boss, kick e teleport;
- isolamento moderno e estado durÃ¡vel de instÃ¢ncias;
- contratos coordenados de score/HP ampliados e outras extensÃµes versionadas.

## Lacunas confirmadas priorizadas

| Prioridade | Lacuna | Estado | PrÃ³ximo gate correto |
| --- | --- | --- | --- |
| Alta | Alquimia | `GO_ONLY/MODERNIZADO` | Validar UI, receitas, falha e resultado persistido in-game com o candidato. |
| Historical | W2PP Extraction | Retired | Skip interactive recipe acceptance. Verify the compatibility no-op. |
| MÃ©dia/opcional | Arena Real | `AUSENTE_NO_GO` + `NAO_VERIFICADO` | Confirmar se pertence ao produto e ao alvo 7.48; entÃ£o modelar scheduler/estado. |
| Evidence review | Colosseum N/M/A | `DIFERENTE` + `NAO_VERIFICADO` | The event is implemented. Compare exact rules only for a named requirement or reproduction. |
| MÃ©dia/opcional | Castle Zakum | `AUSENTE_NO_GO` + `NAO_VERIFICADO` | Confirmar requisito/proveniÃªncia antes de montar o evento sobre gates/party/timers existentes. |

## Itens que exigem evidÃªncia nativa antes de decisÃ£o

NÃ£o devem ser convertidos diretamente em tarefas de implementaÃ§Ã£o apenas porque
existem no W2PP:

- Dedekinto;
- Shany;
- NewCompositor;
- NewJephi;
- Arena Real;
- Exact W2PP/native equivalence for the implemented Colosseum N/M/A;
- Castle Zakum;
- ItemLevel staged rewards;
- qualquer branch ainda nÃ£o comparado de `_MSG_Quest.cpp`;
- qualquer extensÃ£o de monetizaÃ§Ã£o/UI/anti-bot listada como `W2PP_CUSTOM`.

## Matriz consolidada de dispatcher W2PP x Go

Esta matriz registra os pontos de entrada observados nos dispatchers. A ausÃªncia
de um nome idÃªntico nÃ£o significa ausÃªncia funcional: no WYD-Go a separaÃ§Ã£o foi
feita por domÃ­nio e handlers menores.

| W2PP | Go / domÃ­nio | Estado | ObservaÃ§Ã£o |
| --- | --- | --- | --- |
| `_MSG_AccountLogin`, `_MSG_CharacterLogin` | `onLogin`, `onEnterWorld` | `DIFERENTE` | Mesmo domÃ­nio de autenticaÃ§Ã£o/entrada, com sessÃ£o e persistÃªncia prÃ³prias. |
| `_MSG_CreateCharacter`, `_MSG_DeleteCharacter`, `_MSG_CharacterLogout` | `onCreateCharacter`, `onDeleteCharacter`, `onCharacterLogout` | `DIFERENTE` | Lifecycle equivalente com validaÃ§Ãµes adicionais. |
| `_MSG_AccountSecure` | autenticaÃ§Ã£o/sessÃ£o Go | `DIFERENTE` | W2PP encaminha para DBServer; arquitetura Go nÃ£o replica o fluxo. |
| `_MSG_MessageChat`, `_MSG_MessageWhisper` | `onMessageChat`, `onMessageWhisper` | `DIFERENTE` | Mesmo recurso com regras de servidor diferentes. |
| `_MSG_Action`, `_MSG_Action2`, `_MSG_Action3`, `_MSG_Illusion` | `onMove` | `DIFERENTE` | Movimento foi reorganizado em comandos autoritativos. |
| `_MSG_ActionStop`, `_MSG_REQMobByID`, `_MSG_Motion` | `onActionStop`, `onREQMobByID`, `onMotion` | `DIFERENTE` | NÃ£o sÃ£o invenÃ§Ãµes Go; possuem equivalentes de opcode/proveniÃªncia. |
| `_MSG_UpdateScore` | descarte de update cliente | `GO_ONLY/MODERNIZADO` | O cliente nÃ£o atualiza estado autoritativo no Go. |
| `_MSG_NoViewMob` | `visibility.go` | `GO_ONLY/MODERNIZADO` | LÃ³gica redistribuÃ­da. |
| `_MSG_Restart`, `_MSG_Deprivate` | `onRestart`, guild handlers | `DIFERENTE` | Mesmo domÃ­nio com lifecycle prÃ³prio. |
| `_MSG_Challange`, `_MSG_ChallangeConfirm` | `onGuildChallenge` | `DIFERENTE` | Relacionado a guerra/cidade, nÃ£o ao duelo de jogador. |
| `_MSG_ReqTeleport`, `_MSG_RequestTeleport` | `onReqTeleport` + admin teleport | `DIFERENTE` | Teleportes arbitrÃ¡rios W2PP sÃ£o extensÃ£o prÃ³pria. |
| `_MSG_REQShopList`, `_MSG_Buy`, `_MSG_Sell` | `onUseNPC`, `onBuyItem`, `onSellItem` | `DIFERENTE` | W2PP mistura shop comum com donate em alguns caminhos. |
| `_MSG_Deposit`, `_MSG_Withdraw` | `onCargoGold` | `DIFERENTE` | Go valida NPC, limites e persistÃªncia transacional. |
| `_MSG_SendReqParty`, `_MSG_AcceptParty`, `_MSG_RemoveParty` | party handlers | `DIFERENTE` | DomÃ­nio presente com regras prÃ³prias. |
| `_MSG_TradingItem`, `_MSG_Trade`, `_MSG_QuitTrade` | trade handlers | `DIFERENTE` | Go possui rollback e fences de estado. |
| `_MSG_UpdateItem`, `_MSG_DropItem`, `_MSG_GetItem`, `_MSG_DeleteItem`, `_MSG_SplitItem` | item handlers | `DIFERENTE` | Mesmo domÃ­nio; validaÃ§Ã£o autoritativa modernizada. |
| `_MSG_UseItem`, `_MSG_ApplyBonus` | `onUseItem`, `onApplyBonus` | `DIFERENTE` | Fluxo equivalente com persistÃªncia prÃ³pria. |
| `_MSG_SendAutoTrade`, `_MSG_ReqBuy` | ghost shop | `DIFERENTE` | Compra automÃ¡tica existe com modelo diferente. |
| `_MSG_Rebuy` | rejeiÃ§Ã£o de opcode | `INTENCIONALMENTE_REMOVIDO` | Recompra foi removida do projeto. |
| `_MSG_CombineItem` | `onCombineCompositor` | `DIFERENTE` | Mesmo domÃ­nio, regras/configuraÃ§Ã£o diferentes. |
| `_MSG_CombineItemTiny`, `_MSG_CombineItemLindy`, `_MSG_CombineItemAgatha`, `_MSG_CombineItemAilyn`, `_MSG_CombineItemEhre`, `_MSG_CombineItemOdin` | compositores Go | `DIFERENTE` | Fluxos equivalentes modernizados. |
| `_MSG_CombineDedekinto`, `_MSG_CombineDedekinto2`, `_MSG_CombineItemShany` | sem fluxo especÃ­fico | `NAO_VERIFICADO` | Necessita validar se Ã© produto alvo ou customizaÃ§Ã£o. |
| W2PP Alchemy and Extraction | Alchemy runs. The 7.48 dispatcher ignores Extraction. | MODERNIZACAO_COMPATIVEL | Historical Extraction testing retired. |
| `_MSG_Quest` | quest/progressÃ£o Go | `DIFERENTE` | ComparaÃ§Ã£o deve ser feita por branch. |
| `_MSG_AnswerQuiz` | quiz autoritativo | `GO_ONLY/MODERNIZADO` | Go adiciona proteÃ§Ã£o contra replay/forgery. |
| `_MSG_InviteGuild`, `_MSG_GuildAlly`, `_MSG_War` | guild handlers | `DIFERENTE` | Guerra de guild possui implementaÃ§Ã£o moderna. |
| `_MSG_ReqRanking` | info/ranking commands | `DIFERENTE` | W2PP usa consulta de informaÃ§Ã£o; nÃ£o confundir com duelo. |
| `_MSG_PutoutSeal`, `_MSG_CapsuleInfo` | capsule handlers | `DIFERENTE` | Mesmo domÃ­nio com persistÃªncia server-side. |
| `_MSG_SendFiltro`, `_MSG_ReqDropList`, `_MSG_ReqdListNames` | nenhum equivalente direto | `W2PP_CUSTOM` | Sistema de filtro/lista adicional. |
| `_MSG_SendTraje` | suporte de montaria | `W2PP_CUSTOM` | Camada visual especÃ­fica. |
| `_MSG_ReqShopDonate`, `_MSG_SendPix`, `_MSG_ReqAlias` | web/admin/serviÃ§os | `W2PP_CUSTOM` | MonetizaÃ§Ã£o e serviÃ§os externos. |
| `_MSG_SendItemLevel`, `_MSG_SendJephi`, `_MSG_ReqNPC` | sem mapeamento direto | `W2PP_CUSTOM` / `NAO_VERIFICADO` | Requer decisÃ£o de produto. |

### Casos fora do switch principal W2PP

- Ping (`0x3A0`) e SysQuit (`0x3AE`) sÃ£o tratados fora da tabela principal; nÃ£o
  devem ser classificados como invenÃ§Ãµes Go.
- Firework, TOTO e sistemas de aposta possuem evidÃªncia parcial em mÃ³dulos
  legados; a equivalÃªncia exata com os handlers Go ainda deve ser confirmada.

### Casos desativados no W2PP

| Caso | SituaÃ§Ã£o encontrada |
| --- | --- |
| `_MSG_Motion` | Case existente com chamada comentada/desabilitada. |
| `_MSG_UpdateScore` | Case sem atualizaÃ§Ã£o ativa de gameplay. |
| `_MSG_MestreGrifo` | CÃ³digo comentado/desativado. |

## InventÃ¡rio de mÃ³dulos W2PP fora do dispatcher

| MÃ³dulo | ClassificaÃ§Ã£o |
| --- | --- |
| `ArenaReal.cpp` | `AUSENTE_NO_GO` + `NAO_VERIFICADO` |
| `CBatalhaReal.cpp` | Stub sem implementaÃ§Ã£o significativa encontrada. |
| `CCastleZakum.cpp` | `NAO_VERIFICADO` / evento especÃ­fico. |
| `CColiseuN/M/A.cpp` | `DIFERENTE` + `NAO_VERIFICADO`; Go Colosseum is implemented, exact equivalence is unproven. |
| `CCubo.cpp` | `DIFERENTE`; Go possui instÃ¢ncia moderna. |
| `CWarTower.cpp` | `DIFERENTE`; guerras de torre existem no Go com outro lifecycle. |
| `BattlePass.cpp` | `W2PP_CUSTOM` |
| `DonateShop.cpp` | `W2PP_CUSTOM` |
| `DropControl.cpp` | `DIFERENTE` no domÃ­nio de drop; regras especÃ­ficas `W2PP_CUSTOM`. |
| `DropList.cpp` | `W2PP_CUSTOM` |
| `EventoClick.cpp` | `W2PP_CUSTOM` / `NAO_VERIFICADO` |
| `Freeze.cpp` | UtilitÃ¡rio de limpeza, nÃ£o feature de gameplay. |
| `IPControl.cpp` | UtilitÃ¡rio anti-abuso. |
| `ItemLevel.cpp` | `W2PP_CUSTOM` / `NAO_VERIFICADO` |
| `MacroPerga.cpp` | `W2PP_CUSTOM` / `NAO_VERIFICADO` |
| `MailItem.cpp` | `W2PP_CUSTOM` |
| `MobKilled.cpp` | `DIFERENTE`; Go distribui recompensas e drops por domÃ­nio. |
| `Ranking.cpp` | Parcialmente coberto; comparar requisitos especÃ­ficos. |
| `RequestAlias.cpp` | `W2PP_CUSTOM` |

## Cobertura da auditoria

A auditoria cobre os handlers ativos encontrados no dispatcher W2PP, os handlers
principais do dispatcher Go e os mÃ³dulos externos que alteram gameplay. Itens
marcados como `NAO_VERIFICADO` permanecem deliberadamente fora de uma decisÃ£o de
implementaÃ§Ã£o atÃ© existir evidÃªncia do client nativo 7.48 ou requisito explÃ­cito
do produto.

## ConclusÃ£o operacional

Para prÃ³ximas correÃ§Ãµes de paridade, a ordem recomendada Ã©:

1. escolher uma lacuna funcional concreta desta matriz;
2. localizar o contrato observÃ¡vel correspondente no client nativo 7.48;
3. registrar a evidÃªncia necessÃ¡ria atÃ© `CONTRACT`;
4. implementar um patch pequeno no servidor/client afetado;
5. executar o gate proporcional e manter `CLIENT_TESTED` separado de build/teste
   automatizado.

Essa ordem evita importar bugs ou customizaÃ§Ãµes do W2PP e preserva o WYD-Go como
servidor autoritativo com contratos explÃ­citos.
