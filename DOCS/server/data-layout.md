# Server data layout

`SOURCE/SERVER/data/` holds the authored inputs of the game server. The server reads
them at startup. It never writes to this directory. The root contains only the
six areas below; `tools/repository/Test-RepositoryLayout.ps1` rejects loose files.

```text
SOURCE/SERVER/data/
├─ config/    operational profiles; values change per environment
├─ catalog/   native 7.48 tables that must match the client
├─ world/     terrain maps and fixed world objects
├─ npcs/      one JSON template per NPC or monster
├─ spawns/    generator files: where and how many entities appear
└─ content/   gameplay rules and event definitions
```

## Rules

- Classify a file by what it is, not by its format.
- Keep native file names (`itemlist.csv`, `NPCGener.txt`, `SkillData.csv`).
  Only their directory belongs to this layout.
- Put files the server writes while running outside `data/`. The local
  `Guilds.txt` export goes to `SOURCE/SERVER/runtime/`, which Git ignores.
- The committed guild export uses tab, space, tab before a full name that
  contains spaces or reaches 12 bytes. The client reads the full ASCII name
  after this separator. Ordinary rows keep the primary name and legacy aliases.
- Standalone startup queues a fresh guild export. Peer channels reconcile the
  same committed directory through their shared export worker.
- Persist accounts, characters, and guilds in PostgreSQL. `data/` has no
  account or character state.
- Change a path in one place: the default in
  `SOURCE/SERVER/internal/data/server_config.go`, then the profiles in
  `data/config/` and `tools/deployment/vps/server.txt`.

## Areas

| Area | Files | Configuration key |
|---|---|---|
| `config/` | `server.txt` (local profile), `server-loadtest.txt` | `-config` flag |
| | `staff.json` (local staff accounts) | `web_admin_staff` |
| | `network_admission.json` | `network_admission` |
| | `client_integrity.json` | `client_integrity` |
| `catalog/` | `itemlist.csv`, `Itemname.csv`, `ItemEffect.h`, `SkillData.csv` | `items`, `itemnames`, `itemeffects`, `skills` |
| `world/` | `maps/HeightMap.dat`, `maps/AttributeMap.dat` | `heightmap`, `attributemap` |
| | `teleports.ini` | `teleports` |
| | `init_items.csv` (gates, doors, cannons, towers) | `init_items` |
| `npcs/` | `<template>.json`, shared by both channels | `npcs` |
| `spawns/` | `NPCGener.txt` (shared NPCs, allies, and world markers) | `npcgener` |
| | `areas/index.txt` and `areas/<area>/NPCGener.txt` (shared public populations) | area index beside `NPCGener.txt` |
| | `NPCGenerTest.txt`, `NPCGenerVisualQA.txt` (opt-in test populations) | `-gener-extra` flag |
| | `instances/*.txt` (Carta, Coliseu, Cube, Hell Gate, Nightmare, Rune Track) | `instance_generators` |
| | `events/RvR.txt` (inactive source groups; not loaded or packaged) | none until the event is implemented |
| `content/` | `quests.json`, `quest_zones.json` | `quests`, `quest_zones` |
| | `droprate.json`, `repliction.json`, `mounts.json`, `character_templates.json` | key of the same name |
| | `volatiles.json`, `instances.json` | `volatiles`, `instances` |
| | `boss/*.lua` (one encounter per file) | `boss` (unset at launch) |
| | `corrupted_crystal.json` ([Corrupted Crystal](operations.md)) | `-corrupted_crystal` flag |
| | `language/en.txt`, `language/pt.txt` ([server messages](server-messages.md)) | `language_dir` |

Catalog prices must fit an unsigned 32-bit integer. Zero is valid.
Catalog validation reports physical file lines. For a field validation
error in a multiline record, it reports the first field's line.

Generator references inside `content/instances.json` are file names relative to
`instance_generators` (for example `"CartaA.txt"`). The Colosseum loads
`ColiseuN/M/A.txt` from the same directory.
Instance expansion skips `#*` blocks when it loads a whole file.
An explicit selection of a disabled block reports the file and label.

Both channels load `NPCGener.txt` first. The server then reads `areas/index.txt`
from the same directory and loads the listed areas in order. Add one area
directory name per line. Blank lines and `#` comments are allowed. Use lowercase
letters, numbers, and hyphens for area names. Each area contains an `NPCGener.txt`.
The server assigns unique runtime indices across the base file and all areas.
Bracketed source labels keep their original values. A missing listed area or
duplicate name stops initialization. A single file can still run without an
area index. Release packaging checks that every listed file is present.

Use one descriptive comment per spawn group. Omit fields that match parser
defaults. Before removing a duplicate public group, check quest drops and
event ownership as well as the coordinates, route, and respawn settings.

Each saved `ConfigID` identifies one validated room layout across named
templates and default, item, and code rules. Aliases can share this ID when
their definitions match after reference expansion and normalization.
Restore keeps the saved `RuntimeID`. If the saved `ConfigID` is unavailable,
restore accepts the legacy runtime key only when one layout matches.

The loader trims group keys and preserves their case. It trims and lowercases
mode, finish policy, and state machine values before validation.
A shared timed zone requires a shared group. A state machine must use
different keys for its shared and exclusive groups.

Keep Rune Track generators in `instances/RuneTrack0.txt` through `RuneTrack6.txt`.
The `uxmal.roomGenerators` array maps these files to entry refinements +0 through +6.
Keep each room's generators in its own file; reject misplaced or duplicate labels.
The general population must not reuse their spawn origins, even under new labels.
Startup reserves these origins before public registration and population creation.
Keep Cube generators exclusively in `instances/CubeN.txt`, `CubeM.txt`, and
`CubeA.txt`, with 25 rooms per tier. Each stage selects its own file and block.
The loader reads definitions at startup; only instance activation creates mobs.
Room teardown removes the owned population. These files never join public respawn.
Keep the public Arnold merchant; its Cube header does not make it a combat wave.
Armia invasion groups (`Inv_Gremilin` and `Inv_Lobo`) are removed; this event
has no active lifecycle in this project.

Cube stages use `generatorMode: "initial_group"`. This mode requires fixed
`MinGroup`/`MaxGroup`, and expands one leader plus that many followers, capped
by `MaxNumMob`. Different leader and follower templates remain separate spawns.
The Normal final group has one `OrcTrooper@` and five `Carbunkle@` followers;
its capacity of 100 does not mean 100 creatures per activation. Other generator
consumers retain their existing capacity-based expansion when this mode is absent.
The first wave and later waves both search a generator's `StartRange` from its
start position, with a four-tile minimum and the room bounds applied.

Keep the RvR combat population in `events/RvR.txt` until its lifecycle exists.
RvR means Realm versus Realm: Hekalotia (red) against Akelonia (blue).
Preserved RvR routes do not define a schedule or authorize automatic spawning.
The RvR merchants and Cargo Keeper use the shared NPC file.

`internal/npccontent` validates explicit template references after content loads.
Missing references fail initialization with their content path. Display text and
other metadata never select templates. See [live NPC management](../protocol/npc-definitions.md)
for channel scopes and the PostgreSQL editing contract.

## Launch population

The shared generator files serve both channels. They exclude the 16 Korean boss
and monster preview groups from Armia PvP. The four scripted world bosses are
disabled in the launch profile. Their Lua files and NPC templates are available
for later balance work.

The shared generator omits the Premium Nell spawn at (2101, 2100).

Both channels use eight beginner buff points. Group 6052 places one stationary
`Carb_Mstr5` near Kibita at (2130, 2102). All six templates use the public
name `Carbunkle` in EN and PT. Keep `Carb_Mstr1` through `Carb_Mstr6` as
interaction keys. The visible name alone does not identify a buff NPC.

Kefra Hall has one public boss generator, group 3856 at (2372, 3932).
The durable defeat state blocks spawning until the Tuesday 12:00 reset in
the war timezone. See [Kefra passage](../protocol/kefra-portal.md#mechanic-and-authority).

The launch population uses one copy of the Hazling group at (964, 3786).
Eight other identical pairs drop items required by quests and keep their population.

Group 3091 returns to (154, 3788), the same tile as its start and intermediate points.
The launch catalog excludes the groups below until the listed terrain is available.

| Area | Group labels | Missing client fields |
| --- | --- | --- |
| Armia | 1206, 1207 | `Field1815` |
| Dungeon | 3507, 3508 | `Field0530` |
| Dungeon | 4181, 4182 | `Field2526` |
| Underworld | 4622, 4655 | `Field2929` |
| Underworld | 4623 | `Field2727` |
| Underworld | 4656, 4658, 4659 | `Field2728` |
| Underworld | 4686 | `Field1229` |

Use `-gener-extra data/spawns/NPCGenerTest.txt` for the optional Armia shops and
test service NPCs. The file contains the 50 groups moved from the main
population and the seven existing equipment shops. The launch profile leaves the
overlay off. `NPCGenerVisualQA.txt` remains available for dedicated visual tests.

## Instance monster level

The owner set the instance monsters to level 399 on 2026-12-26. Classification: `EXTENSAO_COORDENADA`.
The rule covers Water, Nightmare, Magic Chamber, Cube, Hell Gate, Rune Track, Colosseum and the quest zones.
Monsters that already had a higher level keep it. NPCs in these areas do not change.
Only `score.level` changes. HP, attack, defense, EXP and drop lists do not change.
Level selects the band of the drop slot rate and the gold rate, so some rare slots change by hundredths of a percent.
The level has two other effects. A hatchling mount gets experience from each of these monsters, also in the beginner quest zones.
The gold chance of Bragi, Heimdall, Valdor and Vidar changes from 1/3 to 1/19, and of `Orc_Guerreiro@` from 1/10 to 1/19.

Use a dedicated template for an instance monster. `HG_SkelWar` is the Hell Gate copy of `Guer_Caveira`, and the dungeon monster keeps level 110.
`TestInstanceMonstersReachTheOwnerLevel` checks the level and rejects templates shared with the open world.
The historical importer writes the source levels. Set the level again after an import.

## Public portal routes

Use world/teleports.ini for the public routes. Keep each source in its marked 4 by 4 block.
Dungeon 1 returns from the block at (744,3816). The three Kefra Hall blocks share one entry rule.
Keep Hell Gate corridors under the instance owner. Other unassigned flags do not open public travel dialogs.
Use the locale map in internal/data/portal_routes_test.go for destination names.
From SOURCE/SERVER, set WYD_GENERATE_PORTAL_ROUTES to 1 and run the following command to update PortalRoutes.h.

    go test -count=1 -run '^TestL6PortalRouteProjection$' ./internal/data

Unset the variable for validation. The test checks map agreement, route ownership and exact generated bytes.

## Catalog amounts for scrolls

Use the catalog amount before assigning an item UID. The Apprentice Cape
exchange grants ten uses of Recall Scroll 411. Martine uses the same
100-use bundles as the other vendors for items 3432 through 3436.
See the [local audit record](../bug-register.md#economy-review-december-2026).

## Equipment prices in NPC shops

`MODERNIZACAO_COMPATIVEL`. The 14 equipment shops in the launch population
offer 145 distinct weapons, shields and armor pieces. Use `EF_ITEMLEVEL`
to select the base price for these items. Set grade A (1) to 5,000 gold,
grade B (2) to 15,000 and grade C (3) to 40,000. Keep the price in column
six of `catalog/itemlist.csv` and offset 128 of each client item record.
Apply the same price to the base, EN and PT catalogs.

The shop uses the item ID, so the price applies to every copy of the item.
City taxes and merchant skills still modify purchase prices.
`Smith__`, `Rapein_`, `Arnod_` and `Lainy_` sell the grade C armor of TransKnight, Foema, BeastMaster and Huntress.
Exclude test shops, nonmerchant inventories and items available only as rewards.

## Guard summon letters

The Esther letter (3972) uses an item rule in `content/volatiles.json`.
The guard draws nearby idle monsters and monsters targeting its owner.
It takes their attacks while it stays near its owner in the same runtime.
Scripted bosses and protected encounters keep their own targeting.
This behavior is a `MODERNIZACAO_COMPATIVEL` that uses the current item and combat packets.

## Training Camp and starter weapon exchange

`MODERNIZACAO_COMPATIVEL`. The server uses the existing NPC interaction and
inventory packets. Both channels load the quests and Unicornio spawn.

- The Training Camp excludes the two imported `Orc_Chief2` groups.
  Orc Castle retains its separate
  `CheifOrc_` gate boss at (2533, 2157).
- Mortals below displayed level 35 revive at the Training Camp birth point
  `(2112, 2042)` on Restart. The server selects a nearby free tile if needed.
  At level 35, revival uses the existing city or guild return point. The
  training return preserves the bound city and uses the existing revive save.
- Public entry and revival check the final landing tile. Only mortals below
  displayed level 35 can land in the Training Camp.
- Trainers I through III use the field admission rule at confirmation. Only Mortals below displayed level 35 qualify.
  Keep accepted writes valid during the field exit. The exterior Trainer Leader still accepts level 35.
- For Trainer II, equip a grade A
  weapon (`EF_ITEMLEVEL = 1`) sold by Galford or equipped at character
  creation. Check the template ID against the channel's current data.
  A rejected attempt preserves the key, weapon and quest progress.
  Set an eligible weapon to +6. Positive base `EF_MAGIC` grants 24 magic
  even when the weapon also has physical damage. Other eligible weapons
  receive 54 damage. Keep stronger bonuses of the same type and leave
  weapons above +6 alone.
- Trainer III raises eligible equipment below +6 to +6. Preserve all effect
  bytes at or above +6. Eligible items already at the target satisfy the quest.
  Keep the existing face slot rule. Skip eggs, young and adult mounts, timed
  horses, fairies and other protected equipment. Use the dedicated egg handler
  for incubation.
- The Trainer Leader consumes Orc Emblem (524) and grants the Lovers' Amulet
  (1738) once per character. The existing completion mark covers repeat clicks
  and already completed characters. The quest keeps its level and evolution gates.
- Unicornio stands at (2110, 2083) near the entrance. Equip a supported +6 weapon
  and leave one visible inventory slot free. The replacement keeps +6, the
  item identity and its additional effects. It goes to inventory.

The current exchange outputs are 920, 921, 938, 939, 940, 942 and 943.
These weapons and items 941, 944 and 945 have zero level and attribute
requirements. Keep their class masks and equipment slots. Match the five
requirement fields in the server CSV and the base, EN and PT client catalogs.

The exchange table is `rewards.weaponExchange` in `content/quests.json`.
The listed Galford weapons map by family. The Ash Bow also maps to Skull Bow.
Both quest item changes and completion marks use the existing atomic save.

## Quest item drops and trade

`model.CarryDropForSlot` selects the first matching carry slot for each
fixed drop. Roll once per kill, independent of level and drop bonuses.
Keep the ordinary slot rules for other items.

| Item | NPC templates | Chance |
| --- | --- | --- |
| 4038 | `Rei_Gremlin`, `Rei_Gremlin_`, `Chefe_Krill`, `Chefe_Krill_`, `Javali`, `Lobo` | 10% |
| 4039 | `Dreadtaurs`, `Dreadtaurs_`, `Carb_High`, `Carb_High_` | 10% |
| 4080 | `Rei_Taurus@` | 30% |

`Knighthood_Guard` uses the shared ten-minute quest cycle. Clear the
trial room and its east passage at the same deadline. Admission keeps the
existing level range.

Items 4038 through 4042 allow player trades, personal shops and merchant
sales. An explicit binding on an individual item still takes precedence.

## Party experience from quest items

`MODERNIZACAO_COMPATIVEL`. Apply this rule only to consumed `quest_reward`
items 4117 through 4121. The user keeps the full individual reward,
including gold and any active personal EXP multiplier. Keep the existing
consumption level ranges in `content/volatiles.json`.

Each other online Mortal in the same party, channel and gameplay space
receives one tenth of the item EXP after the global rate. Round down.
Ignore combat sectors, party size, personal bonuses and combat debt.
Do not transfer gold. A recipient can start below level 40.
Displayed level 350 is the last eligible level. Limit the grant to the
EXP needed to reach displayed level 351.

| Item | User EXP at 100% before personal bonuses | EXP per other eligible member |
| --- | ---: | ---: |
| 4117 | 70,000 | 7,000 |
| 4118 | 140,000 | 14,000 |
| 4119 | 320,000 | 32,000 |
| 4120 | 640,000 | 64,000 |
| 4121 | 1,300,000 | 130,000 |

Reserve the affected accounts and write them in one transaction.
Reject a busy batch without consuming the item. Quarantine an uncertain
commit. Publish EXP, level, CP and roster changes after acknowledgement.
A recipient trading with the user appears only once in the write.
Keep unrelated trades open.

The supplied TMSRVIN 7.59 decompilation shows individual settlement in
volatile case 191 (`TMSRVIN.c`, lines 60691–60738). It does not establish
the party percentage. The owner specified the sharing rule.

## Account-bound quest rewards

`MODERNIZACAO_COMPATIVEL`. Set `accountBound` on a `rewards.items` entry in
`content/quests.json`. The server uses the existing `EF_NOTRADE` effect (111).
Premium horses use their catalog binding. Other rewards carry the effect
on the item instance.

An item with effect 111 in the catalog cannot be traded, listed in a personal
shop, or dropped on the ground. The owner added the drop rule on 2026-12-27.
The player can still sell it to an NPC or delete it. Monster loot of these
items keeps the normal ground and pickup rules. The Repliction grades, `412` and
`3438` are free of effect 111 by [owner decision](../client/inventory-stack-and-cp-contract.md#purchase-and-sale-prices).

Split stacks retain the effect. Identical stacks merge only when their bindings match.

Players can use, equip, and keep bound items in their account's shared Cargo.
The server rejects trades, player-shop sales, NPC sales, and ground drops.
A filled Spirit's Seal with bound items also stays within its original account.

New accounts receive a three-day Shire Horse, five Roast Chickens, and a Gold
Angel with 24 equipped hours in their shared Cargo. The Gold Angel groups
eligible loot while equipped and active. Registration inserts the account
and its starter Cargo together. The unique account key prevents repeated
delivery, including concurrent registrations. Character creation and
deletion do not grant rewards. Existing accounts keep their current Cargo.

At character entry, the server removes invalid refinement from existing
fairies and premium horses through the same durable account write. Their
item UIDs, binding and lifetimes stay with the original items.

```json
[
  {"index": 3980, "accountBound": true},
  {"index": 3314, "amount": 5, "accountBound": true},
  {"index": 3915, "accountBound": true, "fairyDays": 1}
]
```

Both timers start at first equip. The horse uses an absolute deadline.
The fairy timer runs only while the fairy is equipped and the character is in the world. A Flash upgrade preserves its binding
and remaining time. The normal fairy keeps its catalog duration.
The public portal submits empty Cargo. Its PostgreSQL registration trigger
creates the same items with database-generated identities. Apply the current
[`player-privileges.sql`](../../tools/deployment/vps/player-privileges.sql) to
enable this behavior on an existing portal database. The script needs the current
schema version. The trigger also refuses a registration that sets the row version
or `history_gold`, the start of the economy history.
Other account registration paths populate the Cargo in Go.

**STATICALLY VERIFIED.** The effect uses the existing item and PostgreSQL formats.
**AUTOMATED TESTED.** The checks cover grant rollback, repeat claims on the same
character, stack splits, fairies, trade, sale, drop, and PostgreSQL reload.
Evidence is under `build/immovable-items/`.
**CLIENT-TESTED.** Pending for the configured rewards and notices in game.

### Offline lifetimes

A buff spends its time only while its character is in the world. This includes skill buffs, potions, food, experience boxes, transformations and debuffs.
An equipped fairy follows the same rule. A character that waits in the selection screen is offline.

Set `calendarExpiry` in `data/content/volatiles.json` for a buff that keeps its end date. The 7, 15 and 30-day items use it: 3358–3366 and 3378.
The loader refuses it for another action and for a buff that accumulates.
Premium mounts, costumes and access passes also keep their dates.

The live state uses absolute deadlines. Each saved copy records the instant of the save, and entry moves the deadlines by the time offline.
The autosave rounds this instant down to one minute, so an idle character does not cause a write every three seconds.
After a crash, a character can recover at most that minute and the time since the last save.
A character state from an older release has no instant and keeps its absolute expiry. Read the [rollback rule](operations.md#equipment-and-effect-deadlines) before activation.

## Consumers outside the game server

- `cmd/web-export` and `internal/webcatalog` read `catalog/` and
  `content/quests.json`, `content/quest_zones.json` from the data root. The
  exported `sources[].file` values are paths relative to that root.
- `cmd/player-api -data-dir` receives the data root and reads `catalog/`.
- `tools/deployment/Build-VpsRelease.ps1` packages runtime inputs, including
  network admission and client integrity JSON from `config/`. The VPS profile
  and staff file ship from `tools/deployment/vps/`.
- `tools/client-assets/Sync-TerrainMaps.ps1` writes `world/maps/`.

## Deployment compatibility

Use a full release for the first migration to this layout. Update the game,
player API, and operational profile together. Preserve private settings explicitly.

Packages include `game/data-layout.version`. Game-only activation requires the
installed and incoming markers to match. It also checks configured data paths
against the incoming archive before backup, replacement, or restart. Missing
markers, obsolete keys, or missing configured inputs require a full release.

Build a reviewed source commit with `Build-VpsRelease.ps1 -SourceCommit <commit>`.
The builder checks extracted files against the selected Git blobs. The default source is HEAD. Uncommitted files
and prebuilt portal output are outside the build. Use `AdditionalRuntimeData`
only for allowed content present in the selected commit.

Each package keeps `source.tar` and `release-manifest.json` beside the release archive.
The manifest records the commit, tree, source archive digest, both client
admission contracts, tool versions, payload and deployment configuration hashes.
Version 3 also records the database test executable in full releases.
Python writes the archive in a fixed path order, with fixed modes and timestamps.
Upload the complete staging bundle for the first layout migration.

## Classification

`MODERNIZACAO_COMPATIVEL`: the layout changes only server-side paths. It does not
change packets, persisted values, resource IDs, or the client.
