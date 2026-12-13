# Current project state

Reviewed on 2026-12-13. Use this page for the latest recorded deployment and
launch decisions. Use the owning documents for procedures and defect status.

## Active release 7.48.205

Release `20261212T174404Z` runs both game channels and the player API in the
`wyd` Docker Compose project. The update retained the private PostgreSQL 18.6
instance at schema v22. The final backup restored with four accounts and
five characters. Existing beta accounts remain valid.

The public launcher retains `48200` through `48204` and serves mandatory patch
`48205`. Both channels require build `0x07480005` or later in this release line.
The native launcher updated a disposable `48200` installation. Both the game
executable and the [settings template](client/launcher.md#client-settings-template)
matched the patch. The [full-client download](https://wyd.forjago.com/download/)
continues to use the 7.48.2 baseline. See the
[release receipt](../.agents/research/release-history.md#docker-compose-and-patch-48205--2026-12-12).

## Source and candidate

The unpublished candidate pairs client revision 6 with server minimum
`0x07480006`. It includes the [skill mana costs](client/combat-control.md#skill-mana-costs)
and the [player visibility correction](bug-register.md#bug-072--player-view-entry).
Publish and verify mandatory patch `48206` with `WYD.exe` and `SkillData.bin`
before activating the matching server.

The deployed [quest item catalogs](server/data-layout.md#quest-item-drops-and-trade)
allow trade for items 4038 through 4042 on both sides.

The previous launcher feed and patches, including `48118`, are in the VPS
patch archive. The successor to the 7.48.2 baseline keeps the current protocol
and prefix. See the [reset procedure](client/launcher.md#7482-full-client-reset).

The server installs PostgreSQL schema v22 in an empty database. The startup
gate rejects legacy schemas before it fences game connections. See
[database setup](server/operations.md#prepare-postgresql) and the
[v22 candidate evidence](../.agents/research/release-history.md#postgresql-v22-beta-candidate-for-7482).

The source contains shutdown containment corrections, the effective `wyd_game`
restore gate, and the Go dependency updates. It also implements the PvP
challenge, the Noatum battle, and event-controlled tower spawns. The regression
for the Star Gem and Warp Scroll uses the actual 7.48 assets and EN/PT catalogs.
See the [launch audit snapshot](server/prelaunch-audit-2026-11-26.md#candidate-corrections),
[guild wars](guild-wars.md#noatum-and-player-challenge-runtime), and
[server operations](server/operations.md).

The local server candidate carries followers during ordinary warps, Illusion,
Player Challenge, Bless Revival, Divine Fury, and group exits. It queues
followers before loading the destination scene on the rider's client and keeps
that priority on a scene retry. The local QA ports still serve the earlier
`build/temporary/audit-visual-20261209/tm.exe` build as of 2026-12-10.
Activation of `build/temporary/mount-teleport/wyd-server-mount-follower-retry.exe`
and in-game acceptance are pending.
[Scene retry validation](bug-register.md#owned-followers-during-teleport-scene-retry-2026-12-10)
[Group arrival validation](bug-register.md#hatchlings-during-crowded-group-arrival-2026-12-10)
[Player crowd validation](bug-register.md#hatchling-arrival-among-players-2026-12-10)
[Crowded arrival validation](bug-register.md#mounts-on-crowded-teleport-arrival-2026-12-10)
[Follower validation](bug-register.md#follower-publication-during-a-warp-2026-12-09)
[Mount validation](bug-register.md#mounts-during-illusion-and-player-challenge-2026-12-09)
[Bless Revival validation](bug-register.md#hatchling-during-the-bless-revival-warp-2026-12-09)
[Group exit validation](bug-register.md#mounts-during-group-exits-2026-12-09)
[Divine Fury validation](bug-register.md#hatchling-during-the-divine-fury-warp-2026-12-10)

## Launch configuration

Both deployed channels use a 500 EXP floor and a 2,500 base EXP ceiling for
monster kills. The global rate is 100%, with the existing 2% bonus per nearby
party member. The standard population excludes the Korean preview mobs in Armia
PvP and loads the test NPCs only with an explicit QA overlay. Ordinary monsters
and Rune Track and Colosseum enemies drop Oriharukon and Laktorerium scraps in
place of powders. Mount eggs and essences above required level 200 are removed
from the carry drops. The owner will review each monster's remaining loot.
The launch configuration disables the four scripted world bosses. The Corrupted
Crystal starts once per channel on Mondays at 22:00 São Paulo time and retains
its Laktorerium Powder rewards. The Kefra template has 1,000,000 HP and his
attacks deal no player damage. See [population](server/data-layout.md#launch-population) and
[launch experience and drops](server/operations.md#launch-experience-balance).

On 2026-12-04, activation applied the launch profiles and data together.
The shared installed generator excludes 50 QA groups and 16 Korean preview
groups from the previous release. PostgreSQL shows the effective Kefra
definition on both channels with 1,000,000 HP and zero attack. See the
[deployment evidence](../.agents/research/release-history.md#launch-configuration--2026-12-04).

## Launch readiness

Keep the release in beta until these checks have evidence for the selected candidate.

| Acceptance | Evidence still required |
| --- | --- |
| Backup recovery | Restore a recent authorized archive as `wyd_game`. Record ownership, write and read after reopening. The synthetic local rehearsal verified the gate. [Restore procedure](server/public-launch.md#database-restore-rehearsal) |
| Launch topology | [IN-009](bug-register.md#in-009--standalone-channels-share-durable-instance-rows) passed local PostgreSQL checks. Run both Linux channel processes. Verify login, durable save, instance recovery after restart, channel transfer and relogin. [Deployment procedure](server/public-launch.md) |
| QA content | Exclude dormant QA-only NPC templates and items from the final launch package. The deployed shared generator excludes the known QA groups. On 2026-12-04, the preflight query found no matching QA item IDs, crystal effect pairs, known QA names, Premium Nell entries, or active NPC overrides. |
| Final release artifacts | Match security and build checks to the executable hashes selected for launch. [Audit evidence](server/prelaunch-audit-2026-11-26.md#validation-and-release-evidence) |
| Compose migration | The VPS runs the `wyd` project. Both channels, the player API, the Caddy relays and PostgreSQL passed readiness. [Compose deployment](server/public-launch.md#compose-deployment) |
| Client and advertised content | The native launcher extracted patch `48205`. Record in-game acceptance and Windows crash capture for the selected executable. [Bug register](bug-register.md#queue) · [Client adaptation](client/port-748.md) |

The [bug register](bug-register.md#queue) owns current report status.
The [persistence plan](server/critical-persistence-plan.md#current-gaps-and-acceptance-criteria)
owns recovery gaps. The [server correction plan](server/server-correction-plan.md#validation-and-delivery-gates)
owns reliability validation.

The [271-record client audit reconciliation](../.agents/research/client748-audit-reconciliation-2026-11-26.md)
records current source checks, historical receipts and acceptance limits.
The native DX11 client and Linux server packages are verified locally. The
client remains in beta pending loaded-module evidence in game for its exact
hash and the final cleanup. See the
[native client verification](client/performance-and-visuals-plan.md#native-build-and-package-verification)
and the [Linux server package verification](build-and-integration.md#linux-server-package-verification).

## Rollback and operations

Verify the launcher feed, admission minimum and running releases before
rollback. Restore the selected Compose database backup with the matching
release. Follow [server operations](server/operations.md) and
[Compose deployment](server/public-launch.md#compose-deployment) for authorized work.

## Historical records

The [release and implementation history](../.agents/research/release-history.md#november-2026-release-records)
keeps the earlier rollout records, hashes, backups and acceptance notes.
