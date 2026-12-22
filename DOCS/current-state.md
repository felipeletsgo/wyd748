# Current project state

Reviewed on 2026-12-22 UTC. Use this page for the latest recorded deployment and
launch decisions. Use the owning documents for procedures and defect status.

## Active release 7.48.208 beta

Release `20261222T002414Z` became active at 00:30:16 UTC on 2026-12-22.
The launcher serves mandatory patch `48208`. Both channels require client
revision `0x07480008` or later in this release line. The portal advertises
7.48.208 in English and Brazilian Portuguese.

The two game channels and player API passed readiness. PostgreSQL stayed
online at schema v22. The production backup passed an isolated restore on
the same schema. The restored snapshot contained zero reserved QA items and
zero seals requiring recovery.

Windows DX11 build, WARP and crash capture checks passed for the published pair.
Gameplay acceptance for 7.48.208 remains pending.
The [release receipt](../.agents/research/release-history.md#patch-48208-beta-candidate--2026-12-21)
records the exact artifacts, deployment verification and rollback requirements.

## Public portal and launcher routes

The [guild mark route](bug-register.md#guild-mark-route-activation) reaches the player API through Caddy.
The public endpoint honors `no-store`. Client acceptance still needs a published mark.

The official portal serves English at `/` and Brazilian Portuguese at `/pt/`.
Production browser checks passed for Portuguese registration, sign-in, and sign-out.
The [portal publication receipt](../.agents/research/release-history.md#bilingual-public-portal--2026-12-20)
records the independent website activation and verification.
The [Cloudflare zone rehearsal](../.agents/research/release-history.md#cloudflare-zone-waf-rehearsal--2026-12-21)
verified the custom WAF rule over HTTP and HTTPS and a full test launcher update.
The [official Cloudflare activation](../.agents/research/release-history.md#official-cloudflare-free-activation--2026-12-21)
moved authoritative DNS for `forjago.com` to Cloudflare Free. The official
portal now proxies through Cloudflare with the Free-plan WAF active. Root web
records and `wyd.forjago.com` are proxied. iCloud MX, DKIM and TXT records are
DNS only. Game channels remain direct TCP services on ports 8281 and 8282.
Cloudflare Web Analytics measures public pages on both `forjago.com` and
`wyd.forjago.com`. Account, registration and administration pages exclude the
analytics script. Cloudflare automatic injection is disabled because the Free
plan does not support path exclusions. Both origins install the beacon manually
on public pages. The [analytics receipt](../.agents/research/release-history.md#public-cloudflare-web-analytics--2026-12-21)
records the scope, the bilingual privacy notices, and verification for both
hostnames.

The launcher patch feed uses HTTPS. Caddy redirects HTTP requests to the
HTTPS host with status 308. The Caddy reload receipt and post-change checks
appear in the release history.

## Pre-activation validation

The locally installed Win32 revision 9 candidate is the next local patch after
the published 7.48.208 pair. See the active release receipt for its crash
capture evidence and the bug register for the candidate's visual checks.
The [candidate validation](bug-register.md#december-17-candidate-validation) records focused server and PostgreSQL checks.
The [December 18 follow-up](bug-register.md#december-18-candidate-validation) covers critical persistence, autosave, shutdown, hatchling recovery, and restored instance entry.
The December 18 Windows race sweep passed all 2,078 selected game and companion tests.
Another 96 service tests passed. Local PostgreSQL records cover all four required CI-02 integrations.
The [Windows inventory](bug-register.md#december-18-candidate-validation) matched 4,689 of 4,930 Go test functions to individual pass records.
The 7.48.208 commit passed the unrestricted GitHub Go suite with PostgreSQL,
the storage race checks, vet and the server build.

## Source and release contracts

The [guild mark changes](server/website-feature-status.md#guild-marks) require the
new view on existing schema v22 installations. The activation verified portal read
access and the Caddy route. Unbound legacy marks require a new upload.

The [economy changes](bug-register.md#economy-review-december-2026) use revision 7
for patch `48207`. The local visual fixes use `0x07480009` for unpublished patch `48209`.

The active release includes the [skill mana costs](client/combat-control.md#skill-mana-costs),
[player visibility correction](bug-register.md#bug-072--player-view-entry),
[Sephira requirements](bug-register.md#bug-074--sephira-requirements) and
[NPC equipment prices](server/data-layout.md#equipment-prices-in-npc-shops).
The ItemList has one base price. The sale handlers still pay 25% before modifiers.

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

The active server carries followers during ordinary warps, Illusion,
Player Challenge, Bless Revival, Divine Fury, and group exits. It queues
followers before loading the destination scene on the rider's client and keeps
that priority on a scene retry. In-game acceptance is pending.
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
| Backup recovery | The 48208 archive passed restore, ownership and write/read after reopening. Verify retained copies, rotation and operator alert delivery on independent hosts. [Restore procedure](server/public-launch.md#database-restore-rehearsal) |
| Launch topology | [IN-009](bug-register.md#in-009--standalone-channels-share-durable-instance-rows) passed local PostgreSQL checks. Run both Linux channel processes. Verify login, durable save, instance recovery after restart, channel transfer and relogin. [Deployment procedure](server/public-launch.md) |
| QA content | Patches 48207 and 48208 supply launch-filtered catalogs. The restored production snapshot contained zero reserved items in accounts, projections and shops, and zero active QA NPC definitions. Verify installation through the launcher. See [REL-03](bug-register.md#december-20-launch-catalog-review). |
| Final release artifacts | Match security and build checks to the executable hashes selected for launch. [Audit evidence](server/prelaunch-audit-2026-11-26.md#validation-and-release-evidence) |
| Character state rollback | Verify the selected rollback reader against an authorized launch database copy before activating writers with fractional effect deadlines. [Rollback census](server/operations.md#equipment-and-effect-deadlines) |
| Channel stop and boot | The source keeps both channels stopped after a staff shutdown and restores the panel relay after a restart. Activate the Compose files and boot unit on the VPS, then verify shutdown, restart and host boot. [Procedure](server/public-launch.md#channel-stop-restart-and-boot) |
| Client address behind Cloudflare | The source accepts `CF-Connecting-IP` only from Cloudflare networks. The active Caddy configuration still needs this change. Load it on the VPS and verify per-network quotas with two networks. [Contract](server/public-launch.md#client-address-behind-cloudflare) |
| Client and advertised content | The owner confirmed shop use, combat, player trade, and NPC purchases and sales for 7.48.207. Authenticated Windows DX11 sessions verified the local bow buff and field vegetation changes on loopback. Patch 48208 published these changes. VPS gameplay for 7.48.208 remains pending. [Bug register](bug-register.md#december-20-client-visual-follow-up) · [Client adaptation](client/port-748.md) |
| Hunting travel | The local Windows DX11 client verified the scroll order in EN and PT. Check the launch database and resolve the camera defect at the Hunter Troll landing. [Travel acceptance](bug-register.md#december-20-travel-panel-acceptance) |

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

Use [checked Compose recovery](server/public-launch.md#compose-recovery) for app and portal rollback.
Retain the mandatory revision. Check client admission before selecting a rollback image.
Verify the selected backup separately if database restoration is necessary. Follow [server operations](server/operations.md) and
[Compose deployment](server/public-launch.md#compose-deployment) for authorized work.

## Historical records

The [48207 deployment receipt](../.agents/research/release-history.md#patch-48207-beta-candidate--2026-12-20)
covers the preceding Windows client, schema migration and gameplay verification.
The [48206 deployment receipt](../.agents/research/release-history.md#docker-compose-and-patch-48206--2026-12-13)
covers the previous release, launcher and backup evidence.
The [release and implementation history](../.agents/research/release-history.md#november-2026-release-records)
keeps the earlier rollout records, hashes, backups and acceptance notes.
