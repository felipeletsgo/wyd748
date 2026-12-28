# WYD-Go documentation

This is the entry point for the repository's durable documentation. The code
has two source trees: [`../SOURCE/CLIENT/`](../SOURCE/CLIENT) is the client and
[`../SOURCE/SERVER/`](../SOURCE/SERVER) is the authoritative server.

## Map

The [documentation inventory](documentation-map.md) lists every document and
its role. The [topic catalog](documentation-catalog.json) assigns each active
topic to one document and routes historical documents to their current owners.

The current summaries, contracts and dated evidence have different owners. Start with [current state](current-state.md); consult the [release history](../.agents/research/release-history.md) for past receipts.

## Where to start

| Goal | Starting document |
| --- | --- |
| Resume work and distinguish source changes from the deployed release | [Current state](current-state.md) |
| Check the remaining launch gates | [Launch readiness](current-state.md#launch-readiness) |
| Select, assign or review the remaining launch work | [Launch execution plan](launch-plan.md) |
| Record and publish the promotion videos | [Launch video plan](launch-video-plan.md) |
| Track current player-reported gameplay defects and acceptance checks | [Gameplay bug register](bug-register.md) |
| Implement the planned death, CP, party EXP and guild transfer rules | [Combat penalty and party EXP plan](server/combat-penalty-plan.md) |
| Review reliability design and acceptance gates | [Server correction plan](server/server-correction-plan.md#validation-and-delivery-gates) |
| Choose and validate optimizations from the server source audit | [Server optimization plan](server/server-correction-plan.md#server-source-audit-optimization-plan) |
| Check implemented website features and remaining product-plan gaps | [Website feature status](server/website-feature-status.md) |
| Operate or extend the staff panel | [Staff operations and implementation plan](server/staff-operations.md) |
| Edit active NPC JSON definitions in PostgreSQL and apply them live | [Live NPC definition management](protocol/npc-definitions.md) |
| Enter Hidden Valley using an activated Hidden Ruins map | [Hidden Valley access contract](server/hidden-valley-access.md) |
| Review Rune Track rooms +0 through +6 and their independent event monsters | [Rune Track](server/rune-track.md) |
| Check Kibita's Mortal Soul exchanges and official server evidence | [Kibita Mortal Soul](server/kibita-soul.md) |
| Search monster and item drops inside the client | [In-game drop search](protocol/drop-list.md) |
| Find and manage parties inside the client | [Party manager](protocol/party-manager.md) |
| Show and manage the guild inside the client | [Guild board](protocol/guild-board.md) |
| Check how monster drops roll refinement and additional options | [Monster drop item options](server/drop-item-bonus.md) |
| Understand native server functions or logic | [REA server research index](<../references/decompilacao server/dlls/rea-analysis/README.md>) |
| Compare the supplied server 7.59 decompilation with current Go systems | [Server 7.59 map and gap analysis](<../references/decompilacao server/dlls/rea-analysis/maps/server-759-gap-analysis.md>) |
| Set up Windows development | [Windows environment](build-and-integration.md#windows-setup) |
| Start the server for the first time | [Root README](../README.md#quick-start-on-windows) |
| Operate the database, accounts, panel, network, and backups | [Server operations](server/operations.md) |
| Find, add, or move a server data file | [Server data layout](server/data-layout.md) |
| Publish the public player portal and isolate its VPS services | [Public portal and native VPS deployment](server/public-launch.md) |
| Publish client updates through the launcher | [WYD launcher and client patches](client/launcher.md) |
| Maintain shared EN/PT resources and the launcher language preference | [Multilingual client](client/multilingual-client.md) |
| Build and validate the server and client | [Build and integration](build-and-integration.md) |
| Understand the attribute contract | [Score](SCORE.md) |
| Track nonblocking critical persistence | [Critical persistence plan](server/critical-persistence-plan.md) |
| Check current S2 recovery gaps and their acceptance criteria | [Current recovery queue](server/critical-persistence-plan.md#current-gaps-and-acceptance-criteria) |
| Handle persistence containment without unsafe replay/unlock | [Critical persistence operation](server/operations.md#critical-persistence-operation) |
| Check stack quantities, Shift-split, merging and CP/name policy | [Inventory stacks and CP contract v1](client/inventory-stack-and-cp-contract.md) |
| Check open 7.48 adaptation work | [Client port](client/port-748.md), [opcode catalog](wire-opcode-catalog.md), and the flow records in `.agents/research/client748/` |
| Review client architecture, transport boundaries and upstream provenance | [Architecture map](architecture-map.md) |
| Understand C.C. buff scheduling and the supplied TMProject reference | [Combat Control](client/combat-control.md) |
| Find client source and review TMFieldScene/TMHuman refactoring | [TMProject source organization plan](client/tmproject-source-organization-plan.md) |
| Look up known protocols | [Opcode catalog](wire-opcode-catalog.md) |
| Check Cube question visibility, Big Cube ticket entry and return portal | [Instance question v1](protocol/instance-question.md) |
| Keep the Kefra hall mirror hidden until a persisted boss defeat | [Kefra portal visibility v1](protocol/kefra-portal.md) |
| Maintain documentation organization | [Repository rules](../AGENTS.md) and [inventory](documentation-map.md) |
| Work with Codex or Claude Code | [Agent environments](agent-environments.md) |
| Edit server messages or the channel message language | [Server messages](server/server-messages.md) |
| Check wars, towers, schedule, rewards, and commands | [Guild wars](guild-wars.md) |

## Historical and external references

- [Release history](../.agents/research/release-history.md) records earlier installations, activations, and checks.
- [November launch audit](server/prelaunch-audit-2026-11-26.md), [October source audit](client/full-source-audit-2026-10-03.md), and [S2 closure audit](server/s2-closure-audit-2026-10-07.md) preserve dated findings.
- [WYD Web Platform proposal](WYD-WEB-PLATAFORM.md) preserves the original product scope.
- [W2PP comparison](w2pp-go-gap-analysis.md) and [official Korean guides](GUIA/README.md) provide comparison material.
- The [inventory](documentation-map.md) lists the other historical plans, external references, and handoffs.

## Organization

- Before adding a document, look up its topic in the [catalog](documentation-catalog.json).
  Update the owner in place. Other documents link to its relevant section.
- Add a catalog entry only for a distinct topic. Use a stable topic ID and state
  the scope near the title. Place server, client, and wire topics under their matching directories.
- Put current deployment and launch gates in [current state](current-state.md).
  Put previous release receipts in [release history](../.agents/research/release-history.md).
- Put current bug disposition and remaining checks in the [bug register](bug-register.md).
  Update its row in the same change as the correction. Cite the evidence level.
  Keep source fixes with pending client acceptance in the queue. Move confirmed closures to Closed reports.
- When consolidating, move unique facts to the owner and update inbound links.
  Preserve dated evidence, reproduction details, and linked anchors.
- Mark a retired document as historical in the catalog. Start it with
  `> Historical record.` and link to the current owner in the same notice.
  Keep it out of the starting table. Add new evidence to the owning history or `.agents/research/`.
- Regenerate the [inventory](documentation-map.md) after changing paths, roles, or owners.
  Run the [layout gate](../tools/repository/Test-RepositoryLayout.ps1) and `git diff --check`.
- When touching the launcher or client port, move repeated dated notes to their evidence owners.
  Reconcile old audit findings by ID before adding current work to a queue.
- Architecture, status, protocol, client, and server documentation belongs in
  `DOCS/`.
- Technical evidence for agent work belongs in `.agents/research/`; handoffs
  belong in `.agents/handoffs/`.
- Operational skills belong in `.agents/skills/`. The root `CLAUDE.md` and
  `.claude/skills/` only point Claude Code to `AGENTS.md` and those skills.
- `SOURCE/CLIENT/` and `SOURCE/SERVER/` are reserved for source, assets, and data needed
  for execution or builds. Do not place documentation or temporary files there.
- `testdata/protocol/` contains canonical fixtures shared by client and
  server; do not duplicate the same frame in both source trees.
- Use [client resource compatibility](client/resource-compatibility-matrix.md)
  for asset evidence and [build and integration](build-and-integration.md) for build gates.

## Product principles

The target client is WYD 7.48 on Windows (Win32 x86, native Direct3D 11),
which is the only supported and distributed client platform; see the
[client platform decision](architecture-map.md#client-platform-decision-2026-12-12).
The available TMProject source is newer (7.69) and is adapted only when the
7.48 contract or a coordinated extension has been decided. The Go server
validates intentions, maintains authoritative state, and communicates with the
client through a shared packet and state contract.

Parity decisions must record native 7.48/Ghidra evidence. The documentation
map does not turn a reference into proof: each investigation's actual state is
recorded in its evidence record or corresponding report.

The owner confirmed the compatibility rule on 2026-10-03. Keep a working newer
structure when its documented and tested behavior satisfies the 7.48 contract.
Use the native form when no suitable equivalent works.
