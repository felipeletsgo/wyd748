# Current project state

Reviewed on 2026-12-28 UTC. Use this page for the latest recorded deployment and
launch decisions. Use the owning documents for procedures and defect status.

## Active release 7.48.216 beta

Release `20261228T052320Z` became active at 05:24 UTC on 2026-12-28.
It uses commit `89a339c9f`. The GitHub server job passed on it. The other jobs passed on `fae314dc4`, which changes only one client test.
The launcher serves mandatory patch `48216`. Both channels require client
revision `0x07480010` or later in this release line. The portal advertises
7.48.216 in English and Brazilian Portuguese, with the public name WYD-Go.

This update kept the test database, at schema v28. It had two accounts and two characters at the activation. Four test accounts with 16 characters were added after it. Delete them before the launch. The daily backup timer is disabled at the owner's request.
The release keeps the email service. One real registration and one real recovery passed on 2026-12-24 with an earlier release.
The economy history keeps two days of detail, and its cut is on.
The donation page explains that Donate is a donation, by Pix only. A refund or dispute bans the account.
Operator alerts, payments and the Google Drive backup are off. Each one needs owner credentials or an activation step.
The base drop rate is 300 %, selected by the owner. See [`drop_rate`](server/operations.md#base-drop-rate).
A rollback to `20261226T053923Z` or an earlier release must also [restore the settings without `drop_rate`](../.agents/research/release-history.md#server-update-with-the-base-drop-rate--2026-12-26).
A rollback to `20261226T205720Z` or an earlier release must also remove the [offline lifetime fields](server/operations.md#equipment-and-effect-deadlines).
Releases `20261227T090215Z`, `20261226T205720Z`, `20261226T191506Z`, `20261226T170908Z`, `20261226T053923Z`, `20261226T042404Z`, `20261225T182705Z`, `20261225T064356Z`, `20261225T044815Z` and `20261224T215043Z` also use schema v28.
Releases `20261224T033152Z` and `20261222T025344Z` and their images remain on the VPS. They need schema v27 and v22, so a rollback also needs a new empty database.

Gameplay acceptance for this release on the VPS remains pending.
The [release receipt](../.agents/research/release-history.md#patch-48216--2026-12-28), the [previous patch receipt](../.agents/research/release-history.md#patch-48215--2026-12-27) and the [drop rate receipt](../.agents/research/release-history.md#server-update-with-the-base-drop-rate--2026-12-26) record the artifacts and the verification.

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

The Win32 revision 16 pair of the published 7.48.216 passed these checks. It has the [wide item icons](bug-register.md#bug-123--wide-item-icons) and the [native presentation corrections](bug-register.md#bug-124--native-presentation-differences). It also has the [guild board](protocol/guild-board.md), the new day sky and the [Help and shortcut corrections](bug-register.md#bug-125--selection-hall-help-and-character-size). It sends [small packets without delay](bug-register.md#bug-127--delayed-client-packets).
See the active release receipt for its crash capture evidence and the bug register for its visual checks.
The [candidate validation](bug-register.md#december-17-candidate-validation) records focused server and PostgreSQL checks.
The [December 18 follow-up](bug-register.md#december-18-candidate-validation) covers critical persistence, autosave, shutdown, hatchling recovery, and restored instance entry.
The December 18 Windows race sweep passed all 2,078 selected game and companion tests.
Another 96 service tests passed. Local PostgreSQL records cover all four required CI-02 integrations.
The [Windows inventory](bug-register.md#december-18-candidate-validation) matched 4,689 of 4,930 Go test functions to individual pass records.
The 7.48.209 source passed the unrestricted GitHub Go suite with PostgreSQL,
the storage race checks, vet and the server build.

## Source and release contracts

The [guild mark changes](server/website-feature-status.md#guild-marks) require the
new view on existing schema v22 installations. The activation verified portal read
access and the Caddy route. Unbound legacy marks require a new upload.

The [economy changes](bug-register.md#economy-review-december-2026) use revision 7
for patch `48207`. The visual fixes use `0x07480009` in published patch `48209`.

Published patch `48211` uses client revision 11 (`0x0748000B`). It adds the official stackable items and corrects the [sapphire pack](bug-register.md#bug-107--one-sapphire-pack-splits-into-ten).
Crafting NPCs [spend one unit from each stack](client/inventory-stack-and-cp-contract.md#fixed-composition-quantities).
NPC prices [follow the stack amount](client/inventory-stack-and-cp-contract.md#purchase-and-sale-prices), and scrolls and potions have no resale.
The [gold limit](client/inventory-stack-and-cp-contract.md#gold-limit) becomes 4,000,000,000 for each character and Cargo, and the Huntress pays the full price of silver bars.
The source uses client revision 17 for the unpublished [audit corrections](bug-register.md#bug-129--full-audit-corrections).
Published patch `48216` uses client revision 16 (`0x07480010`). It has the [guild board](protocol/guild-board.md) and the corrections of [BUG-123 to BUG-127](bug-register.md#bug-123--wide-item-icons).
Published patch `48215` uses client revision 15 (`0x0748000F`). It includes the [500 ms potion delay](server/combat-penalty-plan.md#potion-delay). `Lainy_` sells the Huntress grade C armor for the [grade C price](server/data-layout.md#equipment-prices-in-npc-shops).
The active server also pauses [buffs and equipped fairies offline](bug-register.md#bug-119--offline-lifetimes).
It sets the [instance monsters to level 399](server/data-layout.md#instance-monster-level).
It has the [honor merchant](server/operations.md#honor-merchant), the server [guild attack rule](bug-register.md#bug-120--guild-attack-rule) and the [7.59 damage between players](server/combat-penalty-plan.md#package-9-direct-pvp-damage) and the [PvP class balance](server/combat-penalty-plan.md#package-10-pvp-class-balance).
Published patch `48214` uses client revision 14 (`0x0748000E`). It removes the resale of Repliction D (`4019`). Published patch `48213` uses client revision 13 (`0x0748000D`). It has the Repliction prices and the [centered confirmation window](bug-register.md#bug-118--confirmation-window).
Published patch `48212` uses client revision 12 (`0x0748000C`). It has the [stream buffer correction](bug-register.md#bug-116--stream-buffer).
The active server also has the [Noatum gate](bug-register.md#bug-115--noatum-gates), [Hell Gate](bug-register.md#bug-114--idle-attackers-of-dionys) and [Lich Vatama](bug-register.md#bug-113--lich-vatama-model) corrections.

The active release has the [corrections of the final audit](../.agents/research/launch-audit-2026-12-22.md#final-audit-before-the-launch).

Published patch `48210` uses client revision 10 (`0x0748000A`). It corrects the
[interface texts](bug-register.md#bug-105--off-center-interface-texts) and the [Gold Fairy grouping](bug-register.md#bug-106--gold-fairy-drops-in-separate-slots).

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

The active server and the source use PostgreSQL schema v28, which adds the [history sums](server/staff-operations.md#economy-history-retention).
An installed v27 database needs a new empty database. The [upgrades from v22 to v27](server/operations.md#upgrade-an-installed-database) were removed.
The startup gate rejects other schemas before it fences game connections. See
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

Both deployed channels use a 350 EXP floor and a 2,500 base EXP ceiling for
monster kills. Each monster has 350 EXP. The owner will raise monsters individually. The global rate is 100%, with the existing 2% bonus per nearby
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
The owner confirmed that the beta is open to everyone until the switch to the launch server.
All beta accounts, characters and items will be erased at the official opening.
The owner set the opening for 2027-01-14 at 19:00, Brasília time. The [schedule](launch-plan.md#opening-schedule) does not waive a check.
The [launch execution plan](launch-plan.md) owns the order and acceptance of the remaining work.

| Acceptance | Evidence still required |
| --- | --- |
| Backup recovery | The owner disabled backups on the test server on 2026-12-22. The source now sends encrypted copies to Google Drive in place of Amazon S3. One synthetic copy passed with the real account on 2026-12-24. No server sends copies yet. Before launch, [turn on the backups](server/public-launch.md#database-backup), restore one copy on another computer, and verify the alert delivery. |
| Launch topology | [IN-009](bug-register.md#in-009--standalone-channels-share-durable-instance-rows) passed local PostgreSQL checks. Run both Linux channel processes. Verify login, durable save, instance recovery after restart, channel transfer and relogin. [Deployment procedure](server/public-launch.md) |
| QA content | Patches 48207 to 48209 supply launch-filtered catalogs. The 7.48.209 database started without accounts from the launch-filtered server data. Verify installation through the launcher. See [REL-03](bug-register.md#december-20-launch-catalog-review). |
| Final release artifacts | Match security and build checks to the executable hashes selected for launch. [Audit evidence](server/prelaunch-audit-2026-11-26.md#validation-and-release-evidence) |
| Character state rollback | Verify the selected rollback reader against an authorized launch database copy before activating writers with fractional effect deadlines. [Rollback census](server/operations.md#equipment-and-effect-deadlines) |
| Channel stop and boot | The VPS passed crash recovery, clean stop, relay recovery and a boot unit start on 2026-12-22. Verify shutdown and restart from the staff panel and one host reboot. [Procedure](server/public-launch.md#channel-stop-restart-and-boot) |
| Client address behind Cloudflare | The active Caddy configuration accepts `CF-Connecting-IP` only from Cloudflare networks. The player API received the visitor address and ignored forged headers on 2026-12-22. Verify registration quotas from two networks. [Contract](server/public-launch.md#client-address-behind-cloudflare) |
| Client and advertised content | The owner confirmed shop use, combat, player trade, and NPC purchases and sales for 7.48.207. Authenticated Windows DX11 sessions verified the local bow buff and field vegetation changes on loopback. Patch 48208 published these changes. VPS gameplay for 7.48.209 remains pending. [Bug register](bug-register.md#december-20-client-visual-follow-up) · [Client adaptation](client/port-748.md) |
| Hunting travel | The local Windows DX11 client verified the scroll order in EN and PT. Patch 48209 corrects the camera at the Hunter Troll landing ([BUG-078](bug-register.md#visual-follow-up--2026-12-22)). Check it on the VPS. [Travel acceptance](bug-register.md#december-20-travel-panel-acceptance) |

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

The [48208 deployment receipt](../.agents/research/release-history.md#patch-48208-beta-candidate--2026-12-21)
covers the release that the clean installation replaced.
The [48207 deployment receipt](../.agents/research/release-history.md#patch-48207-beta-candidate--2026-12-20)
covers the preceding Windows client, schema migration and gameplay verification.
The [48206 deployment receipt](../.agents/research/release-history.md#docker-compose-and-patch-48206--2026-12-13)
covers the previous release, launcher and backup evidence.
The [release and implementation history](../.agents/research/release-history.md#november-2026-release-records)
keeps the earlier rollout records, hashes, backups and acceptance notes.
