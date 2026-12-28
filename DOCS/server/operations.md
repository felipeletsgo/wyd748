# WYD-Go 7.48 server operations

Server commands in this guide run from `SOURCE/SERVER/` unless stated otherwise.
Client build commands run from the repository root. System descriptions are
maintained implementation notes, not proof of end-to-end client validation.

For the dated live release, schema, client patch and outstanding gates, consult
[current state](../current-state.md). Historical deployment entries are retained
in [public launch](public-launch.md); they are not interchangeable with the
current working tree.

## BM learned summons (2026-11-08)

Classification: `MODERNIZACAO_COMPATIVEL`. Casting any learned BM summon skill
(56-63) creates one creature for each learned summon type, up to eight types.
Mastery changes creature attributes, not quantity. Existing living creatures
retain their HP, affects, and attributes; recasting brings them beside the owner.
Only missing types are created. Recasting also removes duplicate BM creatures
of the same type and owner, retaining the creature with the lowest entity ID.

The selected skill retains its MP cost and cooldown. One cast pays once for
the group. No new creature means MP is restored; the cooldown still applies.
Partial creation retains the MP charge. A later cast can create missing types.
Other owners, mounts, contract summons, and Thorn Wall remain unchanged.
Summons keep the owner's RuntimeID and stay outside parties.

This change reuses existing skill and entity packets. It does not establish
native 7.48 parity. The supplied 7.59 `GenerateSummon` evidence is a separate
contract (`TMSRVIN.c`, `sub_512F60`, under the local server decompilation).
Release `20261108T172846Z` introduced the change on both channels. Readiness and running
executable hashes passed verification. Actual game acceptance remains pending.
See the [activation receipt](../../.agents/research/release-bm-summoner-20261108.json).

### Equipment and effect deadlines

Exclude expired and paused gear from combat scores. Keep item removal behind acknowledgement.
Refresh elapsed bonuses at settlement before replay. Preserve the original eight-second pulse phase.
Store optional expiry and final poison tick nanoseconds in character state.
Upgrade all strict readers before enabling writers. Older binaries cannot read the additional JSON fields.
A rollback must retain a compatible reader or convert affected rows first.

Before selecting a reader that predates these fields, stop writers and run this census on the rollback database.
Rehearse on an authorized copy. Open `psql` with `-X`, `--set=ON_ERROR_STOP=1`, and `--set=rollback_schema=SCHEMA`.

```sql
BEGIN TRANSACTION READ ONLY;
WITH states AS (
  SELECT payload, payload->'affects' AS affects
  FROM :"rollback_schema".character_states
), classified AS (
  SELECT EXISTS (
    SELECT 1 FROM jsonb_array_elements(affect_array.value) AS row(value)
    WHERE jsonb_typeof(row.value) = 'object'
      AND row.value ?| ARRAY['expiresNanos', 'nextTickNanos']
  ) AS fractional,
  jsonb_typeof(payload) IS DISTINCT FROM 'object'
    OR (payload->'version')::text IS DISTINCT FROM '1'
    OR COALESCE(jsonb_typeof(affects), 'null') NOT IN ('array', 'null')
    OR EXISTS (
      SELECT 1 FROM jsonb_array_elements(affect_array.value) AS row(value)
      WHERE jsonb_typeof(row.value) <> 'object'
    ) AS unexpected
  FROM states
  CROSS JOIN LATERAL (VALUES (
    CASE WHEN jsonb_typeof(affects) = 'array' THEN affects ELSE '[]'::jsonb END
  )) AS affect_array(value)
)
SELECT count(*) AS inspected_states,
       count(*) FILTER (WHERE fractional) AS states_with_fractional_deadlines,
       count(*) FILTER (WHERE unexpected) AS unexpected_states
FROM classified;
COMMIT;
```

Resolve unexpected state shapes and verify that the selected reader can load the database copy.
A positive fractional count requires a compatible reader or a verified conversion before rollback.

The [offline lifetimes](data-layout.md#offline-lifetimes) add `savedUnixNano` to `character_states.payload`, and `affectsPausedUnix` to a stored Celestial form in the account payload.
A reader from release `20261226T205720Z` or older refuses both fields. Before that rollback, stop the writers and remove them, or restore the backup of the update.
Rehearse this conversion on an authorized copy first. After it, the absolute expiry applies again.

```sql
UPDATE character_states SET payload = payload - 'savedUnixNano' WHERE payload ? 'savedUnixNano';
UPDATE accounts SET payload = jsonb_set(payload, '{chars}', (
  SELECT jsonb_agg(c #- '{alternateCelestial,affectsPausedUnix}' ORDER BY i)
  FROM jsonb_array_elements(payload->'chars') WITH ORDINALITY AS e(c, i)))
WHERE jsonb_path_exists(payload, '$.chars[*].alternateCelestial.affectsPausedUnix');
```

### Scene and landing admission

Reserve at least one quarter of the normal output queue for required traffic.
During refresh, allow one action per mobile monster, up to half the queue.
Keep three slots available for a complete moving peer when capacity permits.
Retry a deferred repair against current visibility. Keep the original removal obligation until departure.

Order retirements, warps and following acknowledgements through the same writer.
Retirement, warp, arena notices and visible patrol movement can extend the FIFO by at most 4096 packets.
Defer unpublished patrols to the next scene repair. Send movement only after creation.
Keep the byte limit and writer deadline active. Defer optional creation while the extension drains.
Allow ordinary mandatory bursts up to one additional queue, capped at 4096 extra frames.
Use one shared FIFO without yielding the actor. Preserve the byte ceiling and stalled-writer deadline.

Before arena entry, check the frame and byte budgets of travelers, observers and trade partners.
Include trade closure in the ordinary queue before the first transition.
Keep one accepted challenge until its original deadline while required output drains.
Revalidate the roster, characters, sessions and origin coordinates before admission.
Cancel the pending match when a participant leaves the world.
Clear deferred scene work and movement reserves at character selection.
Retire stale views before group movement. Move passive hatchlings with their owners.

Expire invitations before regeneration checks. Reject expired invitations before reporting a busy party.
Plan timed support slots before charging. Charge once if any selected recipient accepts.
Retain active healing and area deadlines. Resolve due pulses with the previous strength before renewal.
Merge party row changes within one command, settlement or combat pass.
Replay the suffix from the earliest changed row in roster order.
Clear the panel immediately after leadership changes. Publish the final roster once at the outer boundary.
Discard pending rows when the party dissolves. Keep death and revival animations in scene order.

Collect room member IDs once per directory page or movement publication within the channel.
Use these IDs only to skip room scans for public players. Check challenge seats separately.
Revalidate party joins against live membership.
Prefer an active room over exit grace. Break grace ties by latest deadline, then greatest runtime ID.
Require private monster observers to share the current runtime and stage area.
For monster movement, visit each cell in the two views once. Check both exact views in shared cells.
Queue a separate movement frame for each continuing observer. Defer new actors during an incomplete scene.
Resolve ground visibility once per refresh. Replace visible rune slates when the observer changes runtime.
Clear ground and air routes on death. Discard deferred movement received during death.

Keep a pending defeat in its cell until settlement. Restore visibility on certified rejection.
Check the final entry cell before publishing a character.
Commit quest travel and counters with one reserved public destination.
Release the tile on rejection or acknowledgement. Retain it during quarantine.

### NPC revision batches

Keep each default mount blueprint with its template and stock slot.
Retain generated state only while the original default remains unchanged.
Apply revisions in order and preserve each HP ceiling and shop invalidation.
Compare the original and final appearance and pricing packets before replacing a visible actor.

### Followers during teleport

Check room boundaries, guild access and occupancy before placing a follower.
Reserve a contract summon ID and destination until its critical write settles.
Keep both reservations during quarantine. Release them together on certified rejection.
Block all movement steps through a reserved summon destination in the same runtime.
Send a route correction to the moving player.
Keep valid summons in place during recasts. Retry missing hatchlings on the mount tick.
Index the registered hatchling by owner within each channel. Only the matching actor can release its entry.
Use the equipped item to decide whether to keep the follower.
Update a hatchling in place when equipped HP changes. Replace the visible mesh when its type changes.
Apply confirmed equipment changes while the hatchling waits for a free tile.
Publish the updated mesh and HP when placement succeeds.
Keep thorn walls in their cast space until removal or committed room teardown.
With at least 24 walls, search the local mob cell when it has fewer entries than the wall registry.
Check the exact tile, cast space and living wall in either collection.


Move the equipped adult mount with the rider. Include its visual slot in
the rider snapshot sent to observers at the destination.
Place active summons and hatchlings beside the owner in the same teleport
update, including city recall. Apply the destination runtime before publishing
their new positions. Recreate their visible actors with the same IDs and HP.
Retire stale actors before the scene changes. Introduce the rider to new
observers before sending the warp and follower updates. On the rider's
connection, publish the warp and followers before loading other players, mobs,
shops, and ground items. This order gives followers priority in the scene queue.
Index all destinations. Retire stale actors from every traveler before the first warp.
Introduce each traveler to eligible observers, then send that traveler's warp immediately.
Publish each owner's followers to that owner before showing them to others.
Defer a follower while its eligible owner still needs a snapshot.
Send position updates for group members already visible to each other.
Load newly visible group members after the followers on each arriving connection.
Use the same order for instance expiry and departures from Cube, Big Cube,
and OX quizzes. At instance expiry, reserve a separate landing tile for each
departing member. Commit the member positions and room change together.
Apply the new membership before publishing the warps and followers.
After certified teleport rejection, keep the owner and followers at the origin.
Send the owner the existing [route correction](../wire-opcode-catalog.md) without a warp or follower update.
Remove old actors from viewers who lose access. Keep the control packet reserve.
Retry optional creations when the destination scene queue fills. On the
traveler's connection, retry their nearby followers before other scene actors.
Uxmal uses the group warp for its first room.
Illusion publishes its own movement packet before the follower snapshots.
Explosion Bash uses the shared warp when the caster jumps to a target.
Divine Fury uses the shared warp when it pulls a player to a valid landing tile.
Bless Revival uses the shared warp when it moves the revived party member.
Player Challenge carries the passive hatchling on entry and return. Each
transition dismisses the owner's other summons.

The ridden mount moves with the rider's client actor. The hatchling has its
own actor and uses the same relocation path as a BM summon. Thorn Wall
stays at the position where the player cast it.

### BM attack profiles (2026-11-09, local)

The BM attack profile uses each summon face's 7.48 catalog range.
The near or far split uses native grid distance 3. The spell roll can replace
either attack. All attacks use one target.

| Summon | Range | Far attack | Spell chance per attack |
| --- | ---: | --- | --- |
| Condor | 2 | Physical | — |
| Boar | 2 | Physical | — |
| Wolf | 1 | Physical | — |
| Bear | 2 | Physical | — |
| Tiger | 4 | Breath | Poison Stab 15% |
| Gorilla | 4 | Rock | Ice Spear 15% |
| Black Dragon | 6 | Beam | Heaven's Dust 15% |
| Succubus | 3 | Beam | Meteor Strike 50%, Ice Spear 35% |

Poison Stab applies poison. Ice Spear applies slow. The server uses the 7.48
skill catalog for debuff duration and checks immunity before application.
See the [combat evidence](../../.agents/research/client748/flows/combat/bm-summon-attacks.md).

## BM summon dismissal (2026-10-29, local)

The former family restriction is superseded by
[learned summons](#bm-learned-summons-2026-11-08).

Use `/unsummon` or `/dispensar` to dismiss your BM summons.
The existing chat packet carries both aliases (`EXTENSAO_COORDENADA`).
The server removes only summons with the player's owner ID and BM summon kind.
It sends removal to current viewers and clears world and summon indexes.
Mounts, contract summons and other owners remain. Pending critical writes block dismissal.
Client help supports EN and PT. Publication and actual game acceptance remain pending.

## Local instance and Ehre follow-up (2026-10-15)

Classification: `MODERNIZACAO_COMPATIVEL`; existing recall, instance HUD and
Ehre mix packet layouts are unchanged. These changes are not yet deployed.

Private-instance recall clears InstanceTime and InstanceMobs with zero-valued
16-byte messages after successful departure. Critical persistence publishes
those messages only after commit; rejection or unknown outcome must not clear
the active instance HUD. Ordinary public quest timers retain their own clear
path, avoiding duplicate clear messages. Tests cover death recall, membership
removal, empty-instance cleanup, commit, rejection and unknown outcomes.

Ehre accepts item 633 (Spirit Stone F), refinement at least +9, with exactly
two Ankhs (661 MP, 662 HP, 663 critical). Empty remaining request slots are
required. Each Ankh adds MP/HP 2 or critical 10, subject to caps MP/HP 20 and
critical 100. Unsupported mixed/third additional effects reject before any
consumption. Success preserves identity/expiry and sets refinement to +7.
Every accepted attempt has the user-selected 50% success probability and
consumes the three ingredients on success or failure. Invalid input or rejected
persistence does not consume them. Both persistence paths share the recipe;
critical operations retain repetition protection and do not fall back inline.

Reference: read-only W2PP `Code/TMSrv/GetFunc.cpp` (106..160),
`_MSG_CombineItemEhre.cpp` (70..293) and `CReadFiles.cpp` (408..434). W2PP alone
does not establish native 7.48 parity. The explicit 50% requirement supersedes
the unavailable external rate configuration and its biased modulo roll.
Tests cover all nine Ankh pairs, caps, rejected inputs, probability boundary,
save rollback, replay and critical duplicate handling.

Server visibility tests also cover five surviving instance monsters leaving
and reentering view, unchanged visibility on small movement, and isolation
from outsiders. They do not reproduce a server-side despawn. The corresponding
client retired-actor replacement still needs actual game verification.

AUTOMATED TESTED: full `go test -count=1 ./...` and `go vet ./...` passed.
CLIENT-TESTED and VPS publication remain pending for this local batch.

### Arch 355 cape report (2026-10-15, read-only investigation)

The owner reported a red cape becoming blue at level-355 unlock. For InkWC,
the VPS log records the unlock at `04:21:28 UTC`. The existing database backup
`wydgo-20261015T041613Z.dump`, taken before that event, already stores cape
544 (Akelonia/Shiner). Current account state stores Elite cape 3192 with the
same item UID and emblem 7. The current promotion mapping preserves that
kingdom; emblem 7 is appearance metadata, not kingdom authority. This narrows
the discrepancy to earlier state or appearance, rather than proving a Lindy
kingdom inversion. Do not swap the kingdom tables or repair an account from
the screenshot alone. No account mutation or server deployment was performed.

The owner subsequently confirmed that only the item icons were wrong, not
the equipped world cape or kingdom. The client-only grid mapping now selects
blue for Elite Of Hekalotia (3191), red for Elite Of Akeronia (3192), and white
for Elite Of Adventurer (3193). No promotion table or persisted account was
changed. This local correction still requires publication and visual acceptance;
see the [current client status](../current-state.md).

![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)
![Go](https://img.shields.io/badge/Go-1.26+-00ADD8.svg)

*This document uses ASD-STE100 Simplified Technical English.*

WYD-Go is a game server for **With Your Destiny (WYD)**, client version **7.48**.
The server controls all the game state. The code is new and written in Go.

> This is a non-commercial project. Its purpose is to study three subjects: how
> to analyze a network protocol, how to make a game server, and the Go language.
> Refer to the [Disclaimer](#disclaimer).

The client shows the game state and sends commands. The server keeps the true
state of the inventory, the statistics, the combat, the skills, the progression,
and the data storage. The server does not trust the client. It calculates each
price, target, position, cooldown, drop, and effect again before the effect
starts.

This is an independent build. We got the wire protocol from packet captures of a
real 7.48 client. We ported the gameplay formulas from public WYD server code.
We used only the algorithms. We did not copy structures, memory offsets, or
addresses.

## Status

The server has implementations for the following flows. Integrated validation
with the current source-built client is tracked separately in the research records:

- account creation and character creation;
- login and world entry;
- progression, combat, and loot;
- data storage;
- an embedded local `/admin` panel with staff authentication, audit, global
  drop, quiz, and boss summon controls.

The server processes more than 80 packet types.

## Documentation

This guide explains how to
prepare, build, configure, start, and use the server, and it gives an overview
of every available system.

The central index is [DOCS/README.md](../README.md). The source and tests in
`SOURCE/SERVER/` establish current server behavior. Client 7.48 contracts and
remaining validation gates are tracked in the [client port](../client/port-748.md),
the [opcode catalog](../wire-opcode-catalog.md), and the applicable flow records
in `.agents/research/client748/`. The parity handoff is historical.

The active client workflow is documented in
[`build-and-integration.md`](../build-and-integration.md). Historical executables,
patchers, and their notes stay read-only under
`references/client748/` and are not part of the build.

## Systems

- **Server-side security** — The 7.48 client is treated as untrusted. The server
  validates framing, checksum, packet size and session phase; rate-limits input;
  limits pre-auth TCP connections per IPv4 or IPv6 `/64`, deadlines InitCode and partial frames,
  applies a local CIDR policy for VPS/VPN/datacenter ranges, rejects unknown
  C→S opcodes before dispatch, verifies movement routes, terrain
  and line of sight; calculates damage,
  critical hits and cooldowns; and persists item/economy mutations before
  confirming them. Replayed or forged WPE packets cannot become game authority.

The server has these systems. The server has authority on each system.

- **Accounts** — The server hashes each password with PBKDF2. It gives an HTTP
  signup interface and a local command-line tool. It refuses a second login of
  the same account and limits one public IPv4 or IPv6 `/64` to four authenticated game clients in total.
  The [account lease](../bug-register.md#bug-085--account-limit-applies-to-each-channel) applies this limit to all channels together.
  Pre-auth socket limits remain separate, so incomplete handshakes cannot use
  the four gameplay slots. The server does not keep a password as plain text.
- **Characters** — Each account can make four characters in four classes. The
  server checks each name. It gives the start layout, items, statistics, and
  spawn position from data files.
- **Statistics** — The server owns the canonical score. The coordinated
  client/server contract carries 35 uint32 fields (140 bytes) directly in
  `STRUCT_SCORE`, with no legacy sidecar. See [Score](../SCORE.md).
- **World** — The server uses the native height map and attribute map for
  collision. A player within 36 tiles in the same gameplay space keeps
  ordinary monsters active, including while dead or hidden. Monsters patrol
  their configured routes when they have no eligible target. Ordinary
  monsters sleep when all players leave range. The view window is 65 by 65
  tiles. The wake range is the view distance of 32 plus a margin of 4. A
  change of the view window also moves it. It leaves acquisition at 4,
  retention at 7, and the pursuit leash at 16. Room-wide target selection
  still requires presence within 16 tiles. Protection events and donation prompts keep their own
  distances. The server publishes an actor at spawn, view entry, or a follower
  teleport. For player view entry and recovery, send `CreateMob` with the
  current position and then HP/MP. Append only the remaining walk with
  `Effect=0` when the player is moving. A visibility change alone must
  never send `ActionStop` with `Effect=1`. A real teleport sends that
  action separately for the traveler. Player movement preserves the validated
  7.48 route for observers, so remote clients interpolate the same path instead
  of receiving repeated position corrections. The World advances authoritative
  coordinates over time, so a future route destination cannot be used early for
  attacks, pickup, trade, or NPC interaction.
- **Load testing** — `cmd/loadtest` provisions short-lived `bot0001`–`bot0990`
  accounts from the Arch in slot 1 of the `felipe` snapshot with new
  CharacterUIDs and ItemUIDs, then connects them to Tauron spots in Noatum.
  Bots attack every cycle and independently attempt movement. It uses a
  disposable PostgreSQL database and loopback expvar/pprof metrics. Movement
  keeps client prediction separate from the last server-confirmed position and
  reconciles on authoritative 0x366 teleports/corrections.
- **Combat** — The server calculates melee and range attacks, PvE and PvP,
  physical and magic damage, resistances, buffs, debuffs, regeneration, death,
  resurrection, and a collision-safe recall. The server does all these
  calculations. Attacks between two players use the
  [PvP class balance](combat-penalty-plan.md#package-10-pvp-class-balance).
  The accuracy rule that follows applies to mobs and summons, and to players that fight them.
  These combatants start at 100% accuracy and 0%
  evasion. Defender DEX builds up to 80% evasion at 4,000 points and directly
  lowers the attacker's accuracy, which never falls below 20%; Concentration
  adds 15 accuracy percentage points and raises that floor to 35%. Physical actions use
  a fixed 900 ms interval. Attack Speed affects Double Hit chance by band. At
  200% Attack Speed the chance is 50%, and at 201% it is 100%. A PvP kill never
  transfers experience or gold. Use `/parry <player>` to inspect the authoritative
  accuracy/evasion matchup against an online character.
- **Weather** — The world starts clear and changes every 10 to 25 minutes
  (clear 60%, rain 25%, snow 10%, heavy snow 5%; `internal/game/weather.go`).
  The weather goes to clients in `0x114` and `0x18B`; players still committing
  a save or teleport receive it on the next one-second sync. Skill damage
  applies the native `BASE_GetSkillDamage` modifiers at the caster's position:
  rain lowers fire skills by 10% and raises thunder skills by 30%, snow raises
  ice skills by 20%. Heavy snow counts as snow, and fields 27–30 × 21–24 always
  count as snow.
- **Progression** — The server uses the native Mortal experience table. You can
  configure the experience floor and rate. See [launch experience balance](#launch-experience-balance).
  The server does the level-up. It
  controls the statistic, mastery, and skill-point budgets. It applies the
  equipment requirements and the item bonuses. The class baseline migration
  preserves allocated stat points. If the stat allocation exceeds the new
  budget, the server removes the excess starting with the largest allocation.
  When imported mastery allocations exceed the mastery budget, recalculation
  sets the available balance to zero and preserves the stored allocations.
- **Skills** — The server has code paths for the 104-skill catalog. The four
  classes are TK, Foema, BeastMaster, and Huntress. The catalog includes
  multi-target magic, healing, buffs, transformations, BeastMaster summons, and
  the five Sephira skills. Celestial and SubCelestial skip book level and
  mastery requirements. The server checks both requirements for Mortal and
  Arch. It checks class, skill points, prerequisite chains, and gold for all
  forms.
- **Party** — A party can have a maximum of 13 players. The party has a chat
  channel. Each near member gets the full experience and a configurable bonus
  for each member.
- **Guilds** — The server does guild creation, invitation, acceptance, exit,
  expulsion, and leader succession. It gives a guild chat channel. It keeps the
  membership and writes the native `Guilds.txt` name list. The native `0x3D5`
  recruit button is server-authoritative, checks kingdom/rank/gold/cooldown,
  and commits both accounts with the guild. `EnterWorld` and `CreateMob` carry
  guild ID and rank. `UpdateScore` carries guild ID. After acknowledgement,
  `CreateMob` refreshes both fields on the owner and visible actors without
  moving them. A zero guild ID hides the mark. The client uses `Guilds.txt` for
  guild names and the guild-mark endpoint for bitmap data.
  Guild refreshes use direct lookups below 16 online IDs or 100 registered members.
  Larger refreshes build a temporary lookup. Unsupported names retain the original case comparison.
  Guild challenges resolve roster names against current channel sessions and order teammates by player ID after the leader.
  City and tower selection checks location before membership. Castle seals check guild citizenship in clustered worlds.
  Guild-war scheduling and rewards are implemented; remaining acceptance
  criteria are tracked in [Guild wars](../guild-wars.md).
- **Kingdoms** — A player selects Akelonia or Hekalotia at the kings. The server
  applies the Sapphire cost. The player leaves through the broker. The server
  does the realm teleports, the guild affiliation, and the Basic, Knight, Elite,
  Hero, and Master cape steps. The realm war is a later phase.
- **NPCs and economy** — The server reads NPCGener. It controls regional
  visibility, shops, skill masters, server-side prices, and drops. Each player
  has 63 usable inventory slots and 126 usable Cargo slots. The server does player
  trade and prevents item duplication in the data storage. A sale to a normal
  merchant is final. The server does not maintain or send a repurchase list,
  and the shop continues to show the configured NPC stock after a sale.
  The attribute Skill Master consumes 30 Sapphires or Return Of Ability and
  atomically returns up to 100 distributed points from each attribute.
- **Crafting** — The server has server-side recipes and native success and
  failure messages for Agatha, Aylin, Tiny, Lindy, Compositor, Ehre, and
  Alquimista Odin. The Compositor needs four materials of set D or E, each
  refined +7 to +9. Its success chance comes from `data/config/server.txt`: a base
  value plus a bonus for each material, selected by the refine level.
  Arch stone conversion reports the actual chance separately from the raw roll.
- **Quests** — The server reads the quest requirements and gives atomic rewards
  from data files. Quest rewards can use slots freed by spent items. A reward
  that cannot fit rolls back the quest. Each item reward fits one stack, and
  gold rewards respect the character limit. Quest prerequisites must link to
  non-repeatable quests without cycles. After persistence, the server sends
  refined slots to the owner and refreshes equipment visuals for observers.
  The quest areas are repeatable. Only the entry NPC grants a
  stay: every second the server returns to town anyone inside an area without
  that entry or outside its level range, so wall jumps, warps and characters
  past the cap (above displayed level 116 at the Gravedigger) cannot stay. The
  server also does a 10-minute area reset that clears every entry, and gives
  the native quest reward boxes. The full retail quest
  catalog is not complete.
- **Star Gem and Warp Scroll** — `MODERNIZACAO_COMPATIVEL`. The server checks
  quest and reset zones, configured instance rooms, city and war areas, OX,
  the PvP challenge arena, Colosseum, Hidden Valley, and Kefra Hall. This
  includes closed events and destinations saved before these checks existed.
  The gem also requires the public gameplay space. The scroll checks the
  saved tile and the actual landing tile. A rejected use keeps the item and
  the bookmark. Portals, tickets, and quest NPCs keep their own entry rules.
  Static 7.59 evidence comes from `TMSRVIN.c` (`0x519CA0`, `0x373`,
  volatile 12/13) and `0x578EE0`. It gives city and arena checks, attribute
  `0x20` for the gem, destination attribute `0x04` for the scroll, the raw
  level 1000 attribute exception, forbidden sectors, and the closed Kefra
  region. The five city and arena rows also match the 7.48 executable.
  The 7.59 Hidden Ruins equipment exception and its Marathon/portal toggle
  have no equivalent in this configuration. Client 7.48 keeps its existing
  item-use packet. `TestSavedPositionUsesInstalled748Content` exercises that
  packet with the actual items, map, zone files, and PT and EN catalog text.
  Real-client validation remains pending.
- **Volatiles** — You can configure potions, gold, teleports, refining and
  tinting, mount items, timed affects, the Magical Pill, the Hunting Scrolls,
  the summon contracts, the Sephira books, the gate keys, and the complete
  Mystic/Normal/Arcane Water chain (24 regular rooms plus three Nessus rooms).
  Each cleared regular room gives the party leader the next scroll, including
  the boss letter after room eight. Room 8 opens an independent boss instance,
  and a Room 1 scroll can close the cycle during exit grace. A confirmed clear
  survives the earlier combat deadline and a world restart. Restore the
  cleared room without monsters and deliver its scroll when the leader returns.
  The saved exit deadline governs the completed room and its successor ticket.
  Water and Magic Chamber start private combat clocks at runtime installation.
  A confirmed Water reward starts its ten-second exit clock at installation.
  Send the remaining exit time to connected members of that runtime through
  `0x3A1`. A rejected reward leaves the combat timer unchanged.
  Recovery keeps recorded deadlines.
  A Magic Chamber wave can recover its activation until its first rewarded
  defeat commits. That defeat retires the restart record with the account reward.
  Water tickets
  create party instances with physical room exclusion, native two-minute timers,
  mixed boss populations,
  mob counters, transactional rewards, and automatic exit. A gate key finds
  its door by the `EF_KEYID` effect, not by the item index. Magic Chamber,
  Nightmare, timed Hidden Ruins/Service access, mount boxes/revival, event
  passes, medals and economy counters are also server-authoritative. Cube now
  runs its 25 native rooms with timed O/X questions, per-player elimination and
  one consumed invitation per entrant (up to six players in the first room);
  Big Cube has its private O/X platform flow, and Hell Gate runs server-owned
  waves with an absolute deadline and transactional party entry/exit. Water,
  Cube, Big Cube, Nightmare, Hell Gate and Uxmal isolate their participants,
  deadlines and rewards by runtime instance.
  Hourly admission windows close at the configured start minute plus their duration.
  Fractional arrival times do not shift this cutoff.
  Nightmare keeps scheduled party counters through admission and the 15-minute
  combat recovery period. The actor prunes expired counters in its periodic
  flush and saves the channel's globals row. Untimed and unrecognized keys
  stay in storage.
  A boss defeat accepted before its combat cutoff commits with the account
  rewards even when persistence starts at the cutoff.
  Hell Gate adds each replacement to the defense roster before publishing it.
  Distant replacements can target Dionys immediately, even without nearby players.
  An attacker with no free way to Dionys steps aside, fights a member within four tiles, or prowls near the crowd.
  It returns to Dionys when that member dies or leaves its reach.
  Hell Gate records the online recipients when Dionys survives the deadline.
  Recovery settles a saved defense without spawning combat actors. The origin
  channel keeps unpaid EXP for eligible characters who return to that channel.
  The account update and removal of the corresponding claim commit together.
  Dead mounts remain equipped for revival but are projected as visually
  unequipped to their owner and nearby players until their HP is restored.
  Diamond, Emerald, Coral and Garnet now apply their native equipment variants
  to +10..+15 gear and to Ancient weapons below +10 without losing refinement.
  Adamantite upgrades compatible equipment through the authoritative item
  catalog, preserving item UID and rolling back atomically on persistence errors.
  Courage applies its fixed PvE hit bonus, and
  Love Chocolate/Candy resolve their native SkillData affects and apply the
  complete package atomically. Item-derived kill EXP bonuses (Coral, active
  fairy and Experience Box) come from the killer and are shared with every
  eligible party member, while receiver-specific evolution reductions remain
  authoritative. Combat EXP follows the WYD 7.48 receiver curve: Arch is reduced
  progressively by level, while Celestial/SubCelestial starts at `1/40` and
  becomes progressively slower; Mortal keeps the normal server reward. All
  124 codes are explicitly classified. The
  3443 Spirit's Seal keeps the 0x2CD query and requires [v1 selection](../wire-opcode-catalog.md#commerce-selection-v1) before extraction. Item 3455 remains no-direct-use because WYD 7.48 does not accept it
  in PutoutSeal.
  The source fixes the [potion delay](combat-penalty-plan.md#potion-delay): 500 ms, or 2 seconds for
  the Great Potion.
- **Character counters** — A character has named counters, such as Kefra
  entries and fame points. They live in `character_states`, keyed by character
  UID, not account name. A quest can require, spend, or grant them. A counter
  does not pass to another character on the same account.
- **Survivor and Kefra hall admission** — Survivor already exchanges a Locked
  Seal (4127) when `kefra_ticket` is exhausted. The project allowance is now
  **50 entries per seal**, explicitly requested by the owner; this is not an
  imported native or modern-retail allowance. The NPC's existing teleport
  spends the first entry, leaving 49. The separate ground portal around
  `(2366,3893)` checks the same counter across three adjacent blocks
  (X 2360 through 2371, Y 3892 through 3895) and spends one entry per successful passage, in addition to its
  existing 700-gold fee. Zero entries are rejected even with a spare seal in
  inventory: the player must exchange it with Survivor. Already credited
  balances are not reduced by this configuration change. Admission commits
  gold and character counters in one transaction before moving or confirming;
  failed destination validation or persistence spends nothing. Repeated
  packets cannot charge another entry after arrival or while a critical write
  awaits acknowledgement. The account's existing hometown/login projection
  remains unchanged. Code: `internal/game/kefra_access.go`; focused tests cover
  50 visits, the rejected 51st, recharging, relogin, character isolation,
  blocked destinations, save failure and critical commit/rejection/unknown
  outcomes. This is a local source/test change, not a deployment receipt.
- **Kefra and the passage to Uxmal** — Killing the Kefra boss (outside an
  instance) marks him defeated, gives 100 fame to the killer's guild, and
  announces it to every player. While he stays defeated, the Hall of Kefra
  portal (2366, 3925) leads to the Uxmal city (3250, 1703); before that it
  answers "Kefra still guards the passage." His NPCGener entry does not
  respawn him until the weekly reset, every Tuesday at 12:00 in the war
  timezone, also applied after a restart that missed it. The defeat
  (`wars.kefra`, with the winning guild and time) and the fame are saved in
  the same transaction as the kill rewards. If that save fails, the whole kill
  rolls back: Kefra stays alive with his HP restored, no fame is given and
  nothing is announced, exactly the state a restart would load; the next kill
  that saves credits the guild once. A death without a killer counts only
  once its guild-state save succeeds. His four guards — two Lich Crunt and two
  Lich Vatama (names from the 7.48 `UI/PotalPos.txt`) at (2372, 3924),
  (2378, 3928), (2372, 3940) and (2378, 3936) — live only while he lives: a
  killed guard returns at once,
  all of them leave the world without loot when Kefra dies, and they return
  with him at the reset. The Lich Vatama stats copy
  `Lich_Dragon2` (level 385). Both models are the original mages: faces 364 and
  365 with weapons 1925 and 1926. Ported from W2PP `MobKilled.cpp`, `GetFunc.cpp`
  and `ProcessSecMinTimer.cpp`; the W2PP item distribution and the global half
  experience while Kefra lives are not ported. The owner-defined rule grants
  **+100% combat EXP to every player while Kefra is defeated**, regardless of
  guild, party or map. It doubles each receiver's reward after evolution,
  party, equipment and experience-box calculations, with uint32 saturation;
  quest rewards are unchanged. It uses the same durable defeat flag as the
  portal, survives restart and ends only after the weekly reset commits.
  Failed or pending death saves do not activate it; failed reset saves keep it
  active. The Kefra kill's own reward is calculated before activating the bonus.
  Code: `internal/game/kefra.go` and `internal/game/experience.go`.
  **Launch balance** (`MODERNIZACAO_COMPATIVEL`). The versioned
  [`Kefra.json`](../../SOURCE/SERVER/data/npcs/Kefra.json) sets current and
  maximum HP to 1,000,000. Kefra's attacks animate and deal zero damage to
  players and their mounts. His guards keep their own combat rules. Check
  stored NPC overrides in both channels for the effective spawn HP.
  The 1 HP profile was for QA. See the [historical deployment receipt](public-launch.md#kefra-passage-and-exp-follow-up--2026-10-14).
  The coordinated [portal visibility v1 contract](../protocol/kefra-portal.md)
  also hides the hall mirror and its two effects while Kefra lives. It sends
  the durable flag at character entry and after acknowledged defeat/reset;
  failed saves publish no proposed state. Both the updated server and client
  are required; this presentation repair changes none of the rules above.
- **NPCGener counters** — A mob keeps a reference to the generator entry that
  spawned it. `NPCGener.txt` reuses ten indexes (3856 is both Kefra and a
  Grim_Lock group), so a death lowered the counter of the wrong entry before.
- **Mounts** — An equipped egg advances with Ori/Lac and a server-side 6–8 hour
  online incubation timer; unequipping or disconnecting pauses it. A hatchling
  grows into an adult and follows its owner outside the party. A mounted
  character absorbs some damage. The server calculates hunger and longevity.
  Check mount equipment requirements against the item catalog. The stored
  effect bytes carry mount state.
- **Player shops** — A Ghost Shop sells Cargo items in Armia. A stationary clone
  does the sale. The owner stays free to move and to play. Each listing earns
  one honor point per ten minutes from its own opening time. Closing a listing
  ends its schedule. The letter is sent after the honor point is saved.
  The [honor merchant](#honor-merchant) accepts these points.
- **Ascension (Arch)** — A Mortal of level 371 or higher can become an Arch.
  The chain has three steps: the class skill master makes the Sefirot from
  eight Sephira stones, the Black Oracle forges the Eternal Stone, and the king
  does the ascension. The Arch is a new character in a free slot; the Mortal
  stays. The Arch gets more attribute points if the Mortal has a higher level,
  and the server calculates this again at each login. An Arch stops at level
  355 and at level 370: it receives no experience until Lindy lifts the limit
  with the configured recipe. The level 370 unlock also costs one fame point. The
  four elemental oaths of Kefra start at level 355 and require at least
  1.95 billion experience per attempt. Each costs 100 million experience.
  Take the oaths in order.
- **Celestial and SubCelestial** — An eligible Arch becomes Celestial in the
  same character slot through the native Ideal Stone chain. Celestial and
  SubCelestial have separate class, experience, attributes, masteries, learned
  skills, skill bar, and affects, while they share identity, inventory,
  equipment, kingdom, fame, quests, Soul configuration, and the native
  cross-form status-point bonus. Create the SubCelestial at level 120 or
  higher. It inherits the current form's special learned skills once.
  Both forms share the level 40 and 90 unlock flags. The server uses the
  native 7.59 EXP milestones through level 200. The existing combat EXP
  reductions, Cythera milestones, Soul of Limits, city-only form switching,
  and Spirit's Seal capsule and extraction also apply.
  Remove the equipped helmet before using the Ideal Stone as an Arch.
  The level 90 Fury attempt succeeds 60% of the time. The Arcana attempt
  succeeds 30% of the time.
  Creating an Arch or Celestial returns the player to character selection and
  refreshes all four slots after persistence, ensuring the 7.48 client reloads
  the evolved body, score, and skills. A Celestial creation is announced to
  every online player in English.
  Their combat score follows the normal WYD 7.48 evolution branch: Arch has its own
  HP/MP and defense progression, while Celestial/SubCelestial receive the
  crystal-dependent defense and class HP/MP package, with the 399-level base
  applied only to physical attack.
- **Boss encounters** — A boss is a normal mob with a parallel behavior
  runtime. Four behaviors are compiled into the server: chaser, caster,
  summoner, and phased. You configure each encounter in a Lua file in
  `data/content/boss/`. The file sets the assets, the statistics, the position, the
  respawn time, the skills, the adds, the HP phases, and the drops. The Lua
  file selects a behavior; it cannot make a new rule.
  The launch profile leaves `boss` unset on both channels. Set
  `boss=data/content/boss` to enable the catalog for a refinement session.
- **Corrupted Crystal** (`EXTENSAO_COORDENADA`) — Each channel runs one public
  encounter at `(1104, 1711)`. The large, medium, and small crystals have
  100,000,000, 10,000,000, and 1,000,000 HP, respectively. Each stays in place,
  shows cracks at 75%, 50%, and 25% HP, and shatters on death. New observers see
  the current crack stage. The large crystal uses a purple Thunderbolt pulse
  against living attackers within four tiles every eight seconds. Summon hits
  count for their owner. Base pulse power is 510 before damage reduction.
  When the large crystal breaks, five medium crystals spawn around it. When
  all five break, four small crystals spawn around each medium's former tile.
  Large, medium, and small crystals drop 20, four, and one Laktorerium Powder
  units, respectively. The 60 units appear as separate ground items. Blocked
  drops retry until nearby tiles and ground item IDs become available.
  The large crystal spawns once per channel on Monday at 22:00 São Paulo time.
  The channel has until 22:01 to place it. A blocked origin can retry within that
  minute. The medium and small waves have ten-minute deadlines, bounded by the
  next weekly start. The server checks the deadline when it admits each hit.
  At the next weekly start, retire the old wave. Pending deaths keep their
  entity IDs and can settle their powder without advancing the new occurrence.
  PostgreSQL claims the weekly start before the channel announces the spawn.
  A server restart clears the live waves and keeps the claim. Missed weeks and
  unconfirmed claims do not spawn a replacement. Edit
  [`corrupted_crystal.json`](../../SOURCE/SERVER/data/content/corrupted_crystal.json)
  to tune the encounter. Pass `-corrupted_crystal=` to disable it.
- **Communication** — The protocol carries local, party, guild, and global chat.
  It carries whisper, death letters, and server announcements. A message needs
  the other player online. If that player is offline, the server tells you.
- **Protocol hardening** — Session phase, packet framing, confirmed 7.48 sizes,
  temporally authoritative movement, authoritative slots and item indices are checked before
  gameplay handlers run. Delete/split item, keyed ground objects, ranking
  lookup, hidden day synchronization, keepalive, and the Huntress Illusion
  Action2 packet have explicit routes and regression tests. Client-sent score
  updates are recognized and discarded.
- **Premium Firecracker** — The original 10×10 drawing panel is server-backed:
  the server validates the real item and authoritative position, commits the
  consumption, then broadcasts the exact custom pattern only to nearby players.
- **Data storage** — PostgreSQL is the authoritative production store. Account,
  character, item, Cargo, character-state, and guild changes use transactions.
  Each materialized item has a server-only UUID with a global database
  constraint; it never enters the native 8-byte client item structure. An
  asynchronous queue keeps periodic saves away from the game loop. A critical
  operation, for example a trade, a refine, or a gold change, commits before the
  server confirms it to the client. A failed commit restores the previous game
  state. Critical transactions share one configurable total deadline across all
  retries. JSON is an explicit development adapter, not an automatic fallback.

## Honor merchant

Classification: `EXTENSAO_COORDENADA`.

`Mestre_de_Honra` stands at (2138, 2106) in Armia. He charges the honor that a ghost shop gives and no gold.
No city tax and no trade discount apply. An open ghost shop gives one point for each ten minutes, 144 points for each full day.

| Item | Honor |
| --- | --- |
| `4144` Experience Box, two units, bound | 60 |
| `3314` Roast Chicken, two units, bound | 20 |
| `3986` Shire, 30 days | 300 |
| `3336` Return of Ability, bound | 50 |
| `3438` hatch accelerator, tradable | 300 |

- Set the prices in `honorShop.prices` of `data/content/npc-roles.json`. Set the stock in `data/npcs/Mestre_de_Honra.json`.
- Give each stock item a price. The server refuses the sale of an item without a price.
- Startup rejects a price of zero, a price above 1,000,000 and an unknown item.
- The server saves the item and the honor debit in one transaction.
- The shop list sends honor in its price words. Policy 2 of `0xE78` tells the client to show "Honor".
- The merchant shows the balance when the shop opens and after each purchase. `/balance` also shows it.

## Base drop rate

`MODERNIZACAO_COMPATIVEL`. `drop_rate` in the server configuration is the base drop percentage of ordinary monster items.
The default is 100. A value of 200 makes these items twice as frequent, and 50 makes them half as frequent. Use 1 to 10,000.
Restart the server after a change. Put the same value in the file of each channel.
The owner selected 300 for the local and VPS templates on 2026-12-26.

- The player bonus adds to it: `drop_rate=200` and a bonus of +32 % give 232 %. The native server adds its global setting in the same way.
- The drop list and the staff content index include it. The client needs no patch.
- It does not change gold, boss tables, global events, [fixed quest percentages](data-layout.md#quest-item-drops-and-trade) or items that drop on every kill.
- The loot and the drop list use the exact chance, up to 100 %. For example, a chance of 25 % becomes 75 % at 300.
- The staff content index shows the nearest whole "1 in N" value.

## Launch experience balance

`MODERNIZACAO_COMPATIVEL`. The local and VPS templates set `exp_minimum=350`,
`exp_rate=100`, and `party_exp_bonus=2`. Combat bounds the base NPC kill reward
from 350 to 2,500 EXP with these settings. By owner decision on 2026-12-26, each monster grants 350 EXP.
The owner raises monsters individually with `expReward` in `data/npcs/`. A value below `exp_minimum` has no effect. The ceiling applies to stored
channel overrides and scripted boss stats. Rates, party, equipment, and Kefra
bonuses apply afterwards. [Party quest items](data-layout.md#party-experience-from-quest-items)
use the global rate and a separate sharing rule.

Only members eligible for EXP increase the combat party bonus. Within the
same gameplay space and sector, capped or locked members can still repay
combat debt and advance eligible hatchlings. Apply the evolution rate
before debt repayment. After the write succeeds, send one final
`UpdateEtc` per affected player in the kill batch. Include the killer
when direct gold or converted coins increase the balance without an EXP share.

The first drop pass keeps the native chance of each carry slot. Replace ordinary
Oriharukon Powder (412) with its scrap (419). Replace Laktorerium Powder (413 or
4141) with its scrap (420). Keep the existing amounts. Apply the same conversion
to the Rune Track and Colosseum carry slots. Hell Gate's Lich, eligible global
events, and the Corrupted Crystal keep their powder rewards. The four scripted
world bosses stay disabled pending a balance review. The weekly crystal
schedule and the launch loot rules are `MODERNIZACAO_COMPATIVEL`.

Use the adult mount's required character level to classify its eggs and
essences. Clear carry slots for levels above 200. Keep the existing positions
of all other drops and the eggs and essences for level 200 mounts. The game and
the drop list apply the rule to older NPC overrides. [Launch population](data-layout.md#launch-population)

## Language

The 7.48 client supports English (`EN`) and Brazilian Portuguese (`PT`).
Player-facing text uses the selected locale, with English fallback when a
translation is unavailable. Engineering identifiers, logs, diagnostics,
technical documentation, and scripts remain in English. The terms agree with
the client interface: Party, Guild, Whisper, Trade, Quest, Gold, Kingdom,
Cargo, Mount, Refine, and Auto Trade. Legacy Portuguese chat-command aliases
remain a compatibility concern; preserve established aliases unless a
versioned contract changes them.

## Requirements

- For the first local start, follow the executable tutorial in the
  [repository README](../../README.md#quick-start-on-windows). This section
  is the detailed operational reference.
- Use the Go toolchain declared in `SOURCE/SERVER/go.mod`.
- You must have Node.js 22.12 or later to build the integrated admin panel.
- You must have Windows to run the client in `SOURCE/CLIENT/client748/`.
- You must have PostgreSQL 16 or later for the authoritative server.
- The server uses `gopher-lua` (MIT) and `pgx` (MIT). `go build` downloads them.

## Build the software

The versioned configuration enables the integrated admin panel. Its `dist/`
directory is generated and is not in Git, so build it once after a clone and
after each frontend change. From the repository root, use these commands:

```powershell
$repoRootPath = (Get-Location).Path
$serverOutput = Join-Path $repoRootPath 'build/server'
New-Item -ItemType Directory -Force $serverOutput | Out-Null
pwsh -NoProfile -File tools\web-admin\Start-WYDAdmin.ps1 -NoBrowser
Push-Location SOURCE/SERVER
try {
    go build -o (Join-Path $serverOutput 'tm.exe') ./cmd/server
    go build -o (Join-Path $serverOutput 'account-api.exe') ./cmd/account-api
    go build -o (Join-Path $serverOutput 'account-create.exe') ./cmd/account-create
} finally {
    Pop-Location
}
```

The server binary is `build/server/tm.exe`; run it with `SOURCE/SERVER/` as its
working directory.

## Prepare PostgreSQL

Install PostgreSQL on the server. On Ubuntu:

```bash
sudo apt update
sudo apt install -y postgresql
sudo -u postgres psql
```

Create the role and the database inside `psql`:

```sql
CREATE ROLE wydgo LOGIN PASSWORD 'replace-this-password';
CREATE DATABASE wydgo OWNER wydgo;
\q
```

Keep PostgreSQL on the local interface. Do not publish port 5432. At boot,
the game server installs schema v28 in an empty schema in one transaction.
An advisory lock serializes startup of the two standalone channels. The server
opens an installed v28 schema without changing its data. It changes v22 or a later version to v28 only
through the [authorized upgrade](#upgrade-an-installed-database). Newer versions,
older versions and unversioned schemas with tables are rejected.

For the beta reset, provision a separate empty database owned by `wyd_game`.
Install the new schema before granting the player API its existing privileges.
Point both channels and the player API at the same database at cutover. Keep
the previous database and release together for rollback. Truncating the old
tables does not install a new version.
This database baseline change is `EXTENSAO_COORDENADA`.
See the [schema version in source](../../SOURCE/SERVER/internal/store/postgres.go)
and the [Windows prerequisites](../../README.md#1-prerequisites).

### Upgrade an installed database

Upgrades start at v22. The game server runs all pending upgrades in one transaction and validates the result.
A failure keeps the previous version and its data. The upgrade is `EXTENSAO_COORDENADA`.

1. Stop both channels and wait 30 seconds. The server refuses the upgrade while a channel heartbeat is recent.
   It also refuses while an old channel process still holds a database connection. Stop that process first.
2. Create a backup and verify its restoration. Keep the previous server image with it.
3. Set `WYD_DATABASE_UPGRADE_FROM` to the installed version in the environment of channel 1. For example, use `22`.
   In the Compose deployment, this file is `private/channel1.env`. Channel 2 starts after channel 1 is healthy.
4. Start the channels. Confirm the new version:

   ```sql
   SELECT version, applied_at FROM schema_migrations ORDER BY version;
   ```

5. Remove the variable. It has no effect on an upgraded database.
6. Apply the current [`player-privileges.sql`](../../tools/deployment/vps/player-privileges.sql) as the database owner.
   Compose applies it in the `player-grants` service. The script refuses a schema without the password, payment order or recovery functions.

| Version | Change |
| --- | --- |
| 23 | Network of each [account lease](../bug-register.md#bug-085--account-limit-applies-to-each-channel) |
| 24 | [Economy history](staff-operations.md#implementation-plan-wp8--event-outbox-stage-4-measured) |
| 25 | [Password function](website-feature-status.md#password-change) |
| 26 | [Donate payments](../protocol/donate-payments.md) |
| 27 | [Password recovery](website-feature-status.md#password-recovery) and the login address index |
| 28 | [Economy history sums](staff-operations.md#economy-history-retention) and a new time index |

An older server refuses a newer schema. To return, restore the backup and start the previous image together.
Player changes after the upgrade are lost in that case.

A normal startup must finish its schema work in 30 seconds. An authorized upgrade can take 30 minutes.
It stops without a change if another program holds a necessary table for 30 seconds.
On the development PC, 5,000 accounts with 1.5 million items took 26 seconds, and 10,000 accounts with 3 million items took 98 seconds.
Rehearse each upgrade on a restored copy with the real data size.

The log shows `PostgreSQL schema upgrade` at the start. The health check of channel 1 fails after about 105 seconds.
`start-channels.sh` can then report an error while the upgrade continues. Do not stop or recreate channel 1.
Wait until it is healthy, then run `start-channels.sh` again.

### Check guild mark access on existing v22 databases

Before switching releases, check the target database with a database operator.
An earlier v22 catalog can lack the mark view. The server checks installed catalogs without repairing them.

```sql
SELECT v.oid IS NOT NULL AND v.relkind = 'v' AS mark_view,
       COALESCE(has_table_privilege(r.oid, v.oid, 'SELECT'), false) AS portal_read
FROM (VALUES (1)) AS probe(n)
LEFT JOIN pg_roles r ON r.rolname = 'wyd_player'
LEFT JOIN pg_class v ON v.oid = to_regclass('public.player_guild_mark_targets');
```

Stop activation if either result is false. The installer checks relation types separately.
For a missing view, rehearse the [canonical guild views](../../SOURCE/SERVER/internal/store/postgres_guild_public.sql) on a restored copy first.
Use the database owner and a single transaction with the target schema set to `public`.
The file also refreshes `player_public_guilds`. Review both definitions before an authorized migration.
Keep the v22 marker unchanged. Verify server startup against the copy.
The portal needs only read access to the mark view for this lookup. Keep direct access to `guild_rows` disabled.
Verify the selected guild and its generation through the portal role. The privilege probe alone cannot verify row contents.

## Start the server

Set the database URL in the same shell that starts the server:

```powershell
$env:WYD_DATABASE_URL="postgres://wydgo:password@127.0.0.1:5432/wydgo?sslmode=disable"
```

The game server reads the variable named by `database_url_env`; its default is
`WYD_DATABASE_URL`. The standalone `account-create` and `account-api` tools use
the same default and accept a different name through their `-database-url-env`
flag.

Build [the server executable](#build-the-software). From `SOURCE/SERVER/`, run it.

```powershell
& ../../build/server/tm.exe
```

Use `go run` only for development. This command builds the code again at each
start, so it is slower:

```powershell
go run ./cmd/server
```

The server reads the configuration from `data/config/server.txt`. A command-line flag
replaces a data-file value. Examples: `-addr`, `-npcs`, and `-items`. The
`-accounts` flag applies only to the explicit JSON development adapter. To see
all the flags, run `../../build/server/tm.exe -h`.

The same `tm.exe` process can start the local administrative panel. If its
assets were not built, the game listener continues but the console reports that
the panel did not start. The local
example uses these values in `data/config/server.txt`:

```ini
web_admin_enabled=true
web_admin_address=127.0.0.1:8082
web_admin_staff=data/config/staff.json
web_admin_static=../../build/temporary/server-portal/dist
admin_access_pin=123456
```

Open `http://127.0.0.1:8082/admin/` after the server starts. Sign in with the
normal game-account password plus the administrative PIN. The PIN is a
temporary second secret, not TOTP/2FA. Keep this panel on loopback while this
temporary authentication mode is in use.

The embedded panel has staff sessions, CSRF protection, audit records, and
capability checks. Its current gameplay controls are:

- player account creation: open **Create account**, enter the new credentials and
  confirm with the administrative PIN. Usernames are 4–12 ASCII letters or
  digits; new passwords are 8–10 visible characters without spaces. The account is
  created without characters and receives no staff permission. This flow is
  available in the panel embedded in `tm.exe`; the standalone web API remains
  read-only;

- global drop: item ID, 1–100% rate, optional maximum drop count, and optional
  duration. The panel shows delivered items and reserved slots. Reservations
  count toward the limit. Unresolved slots are inventory grants awaiting a
  verified transaction outcome. A commit counts the grant, and a rollback
  frees the slot;
- quiz: one four-choice math question per minute, 10-second answer window,
  configurable event duration, reward item ID, and reward quantity;
- boss summon: inspect configured bosses and summon a boss that is currently
  dead;
- player kick: select **Disconnect** in the online-player list, enter a reason,
  and confirm. Requires `moderation.player.kick` (included for `felipetr`).
  Changed staff permissions require signing in again. This disconnects the
  selected session without banning; the account may log in again.
- player teleport: select **Teleport**, choose Armia, Azran, Erion or
  Nippleheim, enter a reason, and confirm. Requires
  `moderation.player.teleport` (included for `felipetr`; sign in again).
  No arbitrary coordinates. Dead players, trade, ghost shops, poisoned
  persistence, instances and war arenas/participants are rejected.
- sanctions, notices, scheduled maintenance and the audit history: see
  [Staff operations](staff-operations.md) for capabilities, limits and the
  restart exit code.

Teleport uses the same target identity/epoch safeguards as kick, with a
separate 1024-receipt capacity. The server resolves a walkable free tile within
three cells of the city's existing exit point, persists before publishing, and
reports final X/Y. A failed save restores the old position and returns
`persistence_failed`. On success, the previous walking route and NPC contexts
are cleared. An identical retry retrieves the original receipt without moving
the player again. Use **Check / retry the same operation** after an uncertain
HTTP result; do not reload the page. The standalone web API cannot teleport.
Automated tests do not replace a browser/real-player/PostgreSQL acceptance run.
Building the frontend does not replace or restart `tm.exe` automatically.

Kick binds the selected UID/account/session to the overview's `moderationEpoch`.
Stale sessions are rejected rather than retargeted after relogin. For an uncertain
HTTP result, use **Check / retry the same operation** without reloading the
page: the identical command retrieves its receipt instead of kicking again.
Refresh the player list after confirmation. `disconnected_persistence_failed`
means the socket was closed but saving failed; inspect server logs. Receipts are
process-local, bounded to 1024 kick operations, and never evicted within an epoch.
The standalone web API cannot execute this operation. This increment passed
automated tests, not a real-player/browser/PostgreSQL acceptance run.

These mutations are queued into the authoritative `World`. The separate Control
API remains read-only. The quiz uses a server-issued per-round/per-player token,
validates its time window, and settles at most one answer per account per round.
A temporary reservation or full write queue before reward admission can return
the same round token with the remaining time. An admitted reward retains the
attempt after certified rejection or an indeterminate result. See the
[quiz wire contract](../wire-opcode-catalog.md#current-dispatch).

Operational limits also live there: TCP connections globally/per IP, InitCode,
idle and partial-frame timeouts, inbound packet/byte rates, login and chat
limits, PostgreSQL critical-operation budget, `world_command_queue_capacity`,
`auth_hash_concurrency`, and `channel_id`. Defaults are
safe for the stock 7.48 heartbeat; do not reduce the 600-second idle timeout
without capturing the real client first. `auth_hash_concurrency` bounds
concurrent PBKDF2 hashes only; account and sanction reads do not hold a slot.
An attempt that waits two seconds for a slot gets the busy message.

Routine PvP hits and skills, misses, pickups, Illusion and summon lines also
use the gameplay summary below; verbose mode still writes each line.

`gameplay_log=summary` is the production-friendly mode: it aggregates combat
and loot counters once per minute instead of synchronously writing one line per
hit. Use `gameplay_log=verbose` only for a short reproduction; `quiet` disables
those hot-path diagnostics while preserving errors and security events.
The `discards` counter records physical attacks that received no response. For
the cause, read `world_physical_attack_discards_total` at `/debug/vars`.
The drop counter records successful deliveries. The verbose ground-delivery
line identifies the loot source after placement succeeds.

To monitor the server, set `debug_address` in `data/config/server.txt`. The server
then gives metrics at `/debug/vars` and profiles at `/debug/pprof`. The host
must be loopback: these pages show internal state. If you give a public
address, the server refuses to start. For remote access, use an SSH tunnel.

The server flushes all pending account transactions before it stops. Send
SIGTERM or press Ctrl+C. The database schema is installed automatically at
boot. Keep port 5432 private and use `pg_dump` for backups.

Start the server from the `SOURCE/SERVER/` directory. Then the server finds the
`data/...` paths. Starting it from the repository root without path overrides
causes required data files to be resolved from the wrong directory.

You can make an account directly in the integrated panel. Open
`http://127.0.0.1:8082/admin/#accounts`, fill in the new credentials, and enter
the `admin_access_pin`. The endpoint requires the same-origin session and CSRF
token, applies per-origin, per-username, and global rate limits, and writes an
audit record without the password or PIN. It creates a player account only;
staff authorization remains controlled by `data/config/staff.json`.

For recovery or automation, you can also use one of two standalone tools:

- Use `account-create`, the local command-line tool:

  ```powershell
  & ../../build/server/account-create.exe
  ```

  Define `WYD_DATABASE_URL` in this terminal too. The environment inherited by
  the running game server is not copied to a second PowerShell window.

  Preset only the username. Interactive password and confirmation prompts suppress echo.
  On Unix, an unavailable terminal mode stops input. Cancellation discards the pair and skips the closing prompt.
  Redirected streams retain line-oriented input. Keep passwords out of command arguments.
  The command closes its PostgreSQL store before returning the exit status.

  ```powershell
  & ../../build/server/account-create.exe -username felipe
  ```

- Or start the HTTP API on loopback:

  ```powershell
  & ../../build/server/account-api.exe -addr 127.0.0.1:8080
  ```

  Create an account:

  ```powershell
  Invoke-RestMethod -Method Post `
    -Uri http://127.0.0.1:8080/v1/accounts `
    -ContentType application/json `
    -Body '{"username":"felipe","password":"123456","passwordConfirmation":"123456"}'
  ```

  `/healthz` reports process health and `/readyz` verifies the database. Publish
  this API only through an HTTPS reverse proxy that replaces forwarded headers.

## Staff in-game commands

`/goto X Y` (also `/goto X,Y`) teleports a staff character to the nearest free
walkable tile within 16 cells of world coordinate `X,Y` (1..4095, the
4096-pixel map image uses the same numbers). It is granted per game account by
the `game.command.goto` capability in the staff file (`web_admin_staff`,
`/srv/wyd-go/compose/config/staff.json` on the VPS, `tools/deployment/vps/staff.json` in the
release), which the server re-reads on each use. For any other account
`/goto` keeps its normal whisper meaning. The command uses the authoritative
teleport and persistence path, refuses dead, trading or saving characters,
instances and city wars, keeps Hidden Valley access rules, and logs
`STAFF goto` with the account, origin and destination. Server-only: no client
or wire change.

## Critical persistence operation

PostgreSQL startup enables the S2 coordinator and operation containment in
`cmd/server`. `NewWorld` refuses activation if any required certified atomic
adapter is missing. The explicit JSON development adapter does not enable this
production path. There is no configuration switch to fall back to inline
gameplay saves after a PostgreSQL coordinator failure.

These values in `data/config/server.txt` are read at startup; restart normally to apply
changes, not as a way to clear an uncertain transaction:

| Key | Default | Constraint and meaning |
| --- | --- | --- |
| `database_max_conns` | 8 | Pool limit, validated in `1..64`; the worker constraint below requires at least two connections for the activated configuration |
| `critical_persistence_workers` | 4 | `1..database_max_conns-1`; leaves pool capacity for other database consumers |
| `critical_persistence_capacity` | 1024 | `workers..65536`; includes queued, running and completed operations awaiting settlement; quarantined failures retain fences outside live capacity |
| `critical_persistence_timeout_ms` | 500 | `100..10000`; passed as `PostgresConfig.OperationTimeout` for writes. It is not an account-unlock timer or proof of rollback |
| `database_read_timeout_ms` | 3000 | `100..30000`; account, name, guild, instance and character-state reads, including pool acquisition |

Reserved sessions retain validated packets in arrival order, at most 512 per
session. Another packet at that limit closes the transport rather than growing
the backlog. Replay follows successful settlement on World; closed sessions do
not replay. Queue saturation rejects admission without an inline fallback.
Increasing capacity or timeout does not resolve an already uncertain outcome.

### Recognize containment

The startup log reports `critical persistence: ... worker(s), capacity ...,
account containment=true`. Through the private diagnostic endpoint
`/debug/vars` (when `debug_address` is configured on loopback), inspect:

| Signal | Interpretation |
| --- | --- |
| `world_critical_deferred_commands` | Current packet backlog across reserved sessions; not the number of database writes |
| `world_sync_persistence_rejected` | Cumulative refused legacy inline saves; investigate unexpected growth on migrated flows |
| `world_critical_quarantined` | Cumulative operations isolated since startup, not a current account-count gauge |
| `world_critical_pending`, `_queued_jobs`, `_running`, `_quarantined_now`, `_oldest_pending_micros` | Current accepted, waiting, executing and quarantined operations, and the oldest unacknowledged age |
| `world_critical_outcomes_total`, `world_critical_admission_rejected_total` | Worker results (`committed`, `rejected`, `indeterminate`) and refusals before queue admission |
| `world_critical_busy_total` | Refusals by resource. Staff metrics expose interval counts in `critical.busyByResource` for account, character, guild, instance and object guards. |
| `world_critical_quarantine_released_total` | Operations resolved after a verified transaction outcome or a known unsent write. An earlier reservation can still block an account. |
| `world_critical_parked_total` | Writes that waited behind a background autosave of a participant instead of holding that player's input |
| `world_physical_attack_discards_total` | Physical attacks without a response, by reason: `settling`, `attacker_dead`, `cadence`, `target_missing`, `target_denied`, `target_position`, `range` or `line_of_sight` |
| `world_instance_tick_skipped_total` | Ticks that skipped instance lifecycle work because an instance write was in flight; compare with two ticks per second per channel |
| `world_login_replacement_total` | Logins that waited for a closed previous session to settle (`waiting`), then entered (`admitted`), gave up at five seconds (`timed_out`) or closed while waiting (`abandoned`) |
| `world_account_lease_total` | Account leases (W9): `claimed`, `claim_refused` (another live game process owns the account, or a channel transfer is pending), `claim_failed` (database error; the player retries), `ticket_claimed` and `ticket_refused` (durable channel tickets), and failed `release`, `reconcile` or `heartbeat` work |
| `world_guild_sync_total` | Guild rows between game processes (W9): `conflicts` (a write from a stale copy was rejected), `installed` and `removed` (rows reloaded from another process), `members_repaired` (connected members updated) |
| `world_channel_outbox_total` | Messages to channels of other processes (W9): `queued`, `published`, `delivered`, `request_timeout` (a staff or whisper request missed a reply), and `dropped_full`, `dropped_store`, `invalid` or `unknown_kind` failures |
| `postgres_account_lease_fenced_total` | Account writes rejected because another live game process owns the account; any nonzero value with one process is a defect |
| `postgres_pool_*` | Game store pool connections, acquisitions, empty-pool waits and cancellations |
| `CRITICAL: persistence completion ... admission=...` | `accepting` permits unrelated submissions subject to capacity. `draining` rejects new work. `reconciliation_required` applies to this operation after local resolution. |
| `accounts_released`, `accounts_reserved` | Distinct account keys free or still reserved after ownership returns to outstanding operations. These counts do not guarantee successful login. |
| `critical.busyByResource` | Count each refusal once at its guard. This includes refusals before submission. Do not add these counts to `admissionRejected`. |
| `CRITICAL: persistence completion ... entering maintenance` | Historical policy, or a coordinator constructed without containment; the production entry point enables operation containment |

An adapter-certified rejection can settle only through its identity-checked
failure continuation; it is not a committed success. Inventory deletion/split
and composition cancel the detached proposal, resend the unchanged inventory,
and keep the session connected. No ingredients or gold are consumed.
Autosave, shops, cargo, skills, trade, equipment, personal shops, Lindy,
advanced composition, character entry and channel transfer do the same.
A rejected autosave retries a fresh snapshot with per-account backoff up to
30 seconds. An autosave in flight does not hold the player's input: commands,
mob attacks and kills continue. A critical write of the same account waits
behind the snapshot and starts after it is acknowledged, so an older snapshot
never commits after newer state. If the autosave outcome is unknown, every
write parked behind it is refused before it reaches PostgreSQL.
Staff with `game.persistence.recovery` see the quarantine list in the panel
(Quarantine section, `GET /api/v1/staff/persistence/quarantine`) and may
request an exact-outcome check with a reason (`POST`, audited as
`persistence_recovery.recheck`). Only `committed` or `aborted` releases an
account-only quarantine; shared objects, guilds and instances need a restart. Any failure before COMMIT is a rejection. A COMMIT that may have
reached PostgreSQL is checked by its transaction ID for up to three seconds;
only a still unresolved one stays uncertain (`postgres_commit_reconciled_total`).
A timeout, ordinary error
or continuation mismatch does not itself certify rejection. Failed ground,
mob, guild and instance operations retain their shared ownership. A failure
after acknowledgement restores failure fences before the actor yields.
Quarantined completions do not consume live worker capacity. They cannot close
global admission or disconnect unrelated players on another channel.

Release `20261031T201414Z` activated these changes on October 31 at 20:14 UTC.
Both channels pass revision 17 admission probes through credential validation.
All 1,076 payload hashes and the database backup were verified. The rollback
release is `20261031T061042Z`, which uses the historical global policy.
Real-client gameplay acceptance remains pending. See the server follow-up in
[release receipt](../../.agents/research/release-748017.json).

### Handle an uncertain outcome

Preserve the completion ID, error, timestamp, build identity and affected-account
context from private logs; keep credentials and account data out of public
reports. Do not replay the economic intention, force a RAM snapshot, clear
reservations, or unlock an account after a fixed delay. Keep unrelated admission
available while investigating the retained operation. Avoid restart/readmission of
affected accounts as a recovery shortcut: fences are process-local, and no
restart-safe quarantine, durable operation ledger or supported unlock command
exists yet. A reload or elapsed time does not prove that a late COMMIT stopped.

Recovery requires establishing the durable outcome and checking affected
identities/shared ownership before resuming writes. This is a requirement for
the future recovery workflow, not an executable recovery recipe. The
[current gaps and acceptance criteria](critical-persistence-plan.md#current-gaps-and-acceptance-criteria)
track that work; the [October 7 audit](s2-closure-audit-2026-10-07.md)
records automated coverage and its limitations.

## Economy audit and alerts

`MODERNIZACAO_COMPATIVEL`. One server process compares the durable economy records on a schedule.
It reads one database snapshot. It never changes an account or an item.
After an audit without a history difference, the same process [shortens the history](#history-cut).
[LP-05](../launch-plan.md#lp-05--reconciliation-and-alerts) owns this work.

The audit uses its own database connection, which accepts only reads. The pool of the game does not supply it.
The connection holds an advisory lock, so one channel process is the runner. Another process takes over at its next interval.
Each statement stops after 30 seconds and each audit after 20 minutes. The audit waits as long as it works between account groups.
The first audit starts five minutes after the server.

A local measurement on 2026-12-22 used PostgreSQL 16, 5,000 accounts and 1.5 million items.
One audit took 24 seconds with 1.5 million events and 40 seconds with 6.5 million events. Half of that time is waiting.
The development PC held the data in memory. The VPS is not measured, and the time increases with the detailed history.

Set these variables in the environment of both channels. In the Compose deployment, use `private/channel1.env` and `private/game.env`.
A wrong value writes an `ERROR` line and sends `wrong_setting`, and the server uses the default. A wrong history time keeps the complete history. Restart the channel to apply a change.

| Variable | Default | Meaning |
| --- | --- | --- |
| `WYD_ECONOMY_AUDIT_INTERVAL` | `6h` | Time between audits. The minimum is `10m`; `0` disables the audit |
| `WYD_ECONOMY_GOLD_PER_HOUR` | `0` | Report an account that creates more gold in one clock hour. `0` reports none |
| `WYD_ECONOMY_UNEXPLAINED_UNITS` | `1` | Smallest item gain without a valid reason that the audit reports |
| `WYD_ECONOMY_HISTORY_DAYS` | `2` | Detail of [ordinary records](staff-operations.md#economy-history-retention), from 2 to 30 days. `0` keeps the complete history |
| `WYD_ECONOMY_HISTORY_MAX_GB` | `10` | Size of the history that sends an alert. `0` sends none |
| `WYD_ALERT_WEBHOOK_URL` | Empty | One HTTPS address that receives the alerts. Empty disables alerts, but not the log |
| `WYD_ALERT_LANGUAGE` | `en` | Language of the ntfy notifications: `en` or `pt` |

The limits are operator settings, not game rules. Read `max_gold_hour` for some days before you set the gold limit.
Exchanges between players are not new gold. All other positive gold events count.

### Read the audit result

Search the log for `ECONOMY`. Each audit writes one line for each finding, at most 100 of each type, and one summary line.
The totals in the summary are exact.

```bash
journalctl CONTAINER_TAG=wyd-compose-game-ch1 CONTAINER_TAG=wyd-compose-game-ch2 --since -1d | grep ECONOMY
```

`/debug/vars` shows `economy_audit_runs_total`, `economy_audit_findings_total`, `economy_audit_last` and `alerts_total`.
For the cut, it shows `economy_cut_runs_total`, `economy_cut_removed_total` and `economy_history_bytes`.
A `skipped` run is normal: the other channel is the runner.

| Difference | Expected and actual value |
| --- | --- |
| `gold` | Sum of the gold history, gold in the account |
| `item_units` | Sum of the history for one item index, units in the account |
| `item_missing` | An item row exists, but the account does not hold the item |
| `item_unrecorded` | The account holds an item without an item row |
| `item_changed` | The item row has another index, effect or deadline |
| `item_identity` | The account holds an item without a valid identity |
| `item_repeated` | One account holds the same identity more than once |
| `item_two_owners` | Two accounts hold the same identity; `other` names the second account |
| `donate` | Last balance in `donate_ledger`, Donate in the account |
| `account_unreadable` | The server cannot decode the stored account |
| `payment` | The credits of a paid order differ from its Donate after refunds |
| `payment_review` | The payment provider contradicts an [order](../protocol/donate-payments.md#order-in-review) |

| Growth | Meaning |
| --- | --- |
| `unexplained_item` | Units appeared with the reason `unknown`, `session`, `trade`, `player_shop` or `stack` |
| `unexplained_gold` | Gold appeared with one of these reasons, or an exchange created gold |
| `gold_per_hour` | The account created more gold than the limit in the hour of the line |
| `double_pickup` | One ground item was picked up twice without a drop between the pickups |

These states are not differences:

- An account from before schema version 24. Its [`opening` events](staff-operations.md#implementation-plan-wp8--event-outbox-stage-4-measured) are the baseline.
- A website account without a game write. Its starter items count as `pending_items`, and the audit cannot verify them.
- An alternate celestial face without an identity in an old account.
- Events of a deleted account with the same name.

The audit does not compare item locations. It does not find a change that a player already moved through a valid write.
An offline edit of an account shows as a difference until the next game write, and then as growth.

### History cut

`MODERNIZACAO_COMPATIVEL`. The cut replaces old events by sums after each audit. The [retention rules](staff-operations.md#economy-history-retention) define them.
It uses a second database connection and small transactions, and it waits as long as it works. It stops after 20 minutes and continues at the next audit.
A stop of the process or of the database loses nothing, because the sums and the position move together.
The table file does not become smaller. PostgreSQL uses the free space again for new events.

Each run writes one line, for example `ECONOMY history cut removed=51200 size=3100MB duration=41s`.

A history difference of any type pauses the cut, so the evidence stays. `payment` and `payment_review` do not pause it.
The pause remains after a restart, and also when the difference disappears. It sends `economy_cut_stopped`.

1. Read the `ECONOMY difference` lines and decide the case. Export the events that you need.
2. Make sure that a new audit reports no history difference. Else, the next audit pauses the cut again.
3. Continue the cut as the database owner. The next audit applies it.

   ```sql
   UPDATE game_event_cut SET paused_at = NULL;
   ```

`SELECT * FROM game_event_cut` shows the state. No row means that no cut ran.

### Phone notifications with ntfy

The [ntfy](https://docs.ntfy.sh/) application receives the alerts on a phone. It needs no account.

1. Install the application and subscribe to a new topic with a long random name.
2. Permit notifications, and permit the highest priority to ring in silent mode.
3. Set `WYD_ALERT_WEBHOOK_URL=https://ntfy.sh/<topic>` and `WYD_ALERT_LANGUAGE=pt` in both channel environments.
4. Restart the channels in a planned window. Each channel sends `server_started`.

Everyone who knows the topic can read and send messages. Keep the name out of Git, logs and public messages.
A notification has a title, a first action, the counts and the alert name. It has no player data.
`economy_difference`, `persistence_quarantine`, `database_unavailable` and `disk_low` use the highest priority.

### Alert messages

A destination other than ntfy.sh receives one JSON object by POST. `text` contains a readable message.
The other fields are `alert`, `channel`, `new`, `total` and `time`.
No field contains an account, an address or a secret. Read the log for these details.
Keep the webhook address private, because it can contain a token. The server never logs it.

The server sends an open finding again after 24 hours. A restart or a change of the runner clears this memory.
It makes three attempts for each message and keeps at most 32 messages.
A failed or dropped message writes an `ERROR` line and increases `alerts_total`.
A counter alert that was not delivered repeats each minute until the destination answers.
A new increase of the same counter sends its next alert in the next hour.
An audit lists at most 100 rows of each kind and five of each account. `total` counts all of them.

| Alert | Meaning | Response |
| --- | --- | --- |
| `server_started` | A channel process started, and the destination works | Confirm that the restart was planned. Else, read the log before the start |
| `economy_difference` | Two durable records contradict each other | Read the `ECONOMY difference` lines. [Freeze](#freeze-one-account) an account with new gold, units or a second owner. Keep the evidence |
| `economy_growth` | A gain has no valid reason, or it exceeds a limit | Read the `ECONOMY growth` lines and the history of the account. For `double_pickup`, freeze the accounts of both pickups |
| `economy_audit_failed` | An audit stopped before its end | Read the cause in the log. For a timeout, check the database load and increase the interval |
| `economy_cut_stopped` | A difference paused the history cut, it cannot use its table, or no cut was complete for 24 hours | Read the `ECONOMY history` lines. A [pause](#history-cut) needs your decision. A failure needs a database check |
| `economy_history_large` | The history is larger than `WYD_ECONOMY_HISTORY_MAX_GB` | Check that the cut runs. More players can also need a higher limit |
| `disk_low` | The Docker disk has less than 5 GB of free space, or later less than 2 GB. A database volume on another disk is not included | Free disk space at once. PostgreSQL stops when the disk is full |
| `wrong_setting` | The server ignored a wrong economy setting. The alert repeats each day | Read the `ERROR` lines of the start and correct the value |
| `persistence_quarantine` | The result of a critical write is unknown | Follow [Recognize containment](#recognize-containment). Do not restart to clear it |
| `economy_write_rejected` | The history refused a contradictory write. The player kept the previous state | Find the rejected save in the log. Look for one identity at two places |
| `database_write_failed` | A background save failed, or the database refused a critical write | Check the database, its disk and its log. A background save repeats, but a restart can lose it. Read `world_critical_database_refusals_total` |
| `rejected_actions` | A logged-in client sent many invalid packets, and the server disconnected it | Read the `SECURITY account=` lines. One account can be an old or damaged client. Repeated lines need a review of its history |
| `database_unavailable` | The database did not answer three checks in three minutes | Check the `database` service, its disk and the connection pool |

A stopped process cannot send an alert. Use an external monitor for the host, each game port, the website and the disk.
For backups, use [`check_backup.py`](public-launch.md#backup-retention-and-monitoring) from the recovery host.

### Freeze one account

Use this procedure when an account can hold duplicated items or gold. Only a person makes this decision.
The operator needs the [`moderation.account.ban`](staff-operations.md#capabilities) capability.

1. Record the `ECONOMY` lines, their time and the account names.
2. Open the account in the staff panel. In the Sanctions section, apply a permanent ban.
   Write the alert and its time as the reason, but no accusation.
3. Confirm the result. `applied` closed the sessions after a normal save, and `offline` stops the next login.
   For `pending`, apply the action again and confirm that the player is offline.
4. Repeat steps 2 and 3 for each other owner or trade partner that still holds a suspicious item.
5. Read the history of the account and of each item. This statement only reads:

   ```sql
   SELECT id, created_at, channel, reason, detail, kind, counterpart, item_index, item_uid, delta, balance_after
   FROM game_events WHERE account_key = '<account>' ORDER BY id DESC LIMIT 200;
   ```

6. Add a [case note](staff-operations.md#case-notes) with the conclusion.
7. Revoke the ban if the account is valid. The reason and both actions stay in the audit history.

A ban does not remove, return or lock an item that already left the account.
Do not edit the payload, the history or the item rows, because an edit destroys the evidence.
A correction of items or gold needs an owner decision and a verified backup.

## Review automation evidence

The [automation evidence](staff-operations.md#automation-evidence) is an observation. The server takes no action from it.
The limits are initial operator values. Do not restrict an account because of a score alone.

1. Add `moderation.activity.read` to the staff entry. Sign in again.
2. Open **Automation evidence** in the staff panel and read the online players.
3. Read each reason and its measurement. Ignore a player in the `Collecting` state.
4. Select **Show relations**. Do not use a shared network as evidence.
5. Observe the player in the game before any decision.
6. Record the score, the reasons and your observation in a [case note](staff-operations.md#case-notes).

During the public beta, record scores from known testers, including sessions with automatic combat and a poor connection.
Change the limits only from these measurements.

## Local writer and destination admission

Seal outbound admission when accepting the final migration frame. Bound the drain by the original client deadline.
After a short write, count the reported bytes and complete frames. Preserve the first failure and do not retry the batch.
Join the writer before logging final counts. Retire only unclaimed tickets after proven incomplete delivery.
A destination actor admits the ticket digest before the source save. Critical activation confirms the reservation within the original deadline.
Keep final login checks authoritative. An incompatible destination cannot approve the reservation.

### Attacks on walking monsters

A monster takes its segment destination at once, while clients draw one step per
interval. The server keeps the tiles and times of that walk. An attack is valid
when its reported tile is within one tile of the destination or a tile occupied
in the last 500 ms. Range and line of sight use that server tile. The
reported coordinates never become a position.

Offensive skills use the same tiles. A skill reaches a monster that walks away
when one of those tiles is in range with a clear line of sight. The tile that
the client aimed at centers an area skill. Each area target and the Iron Spear
follow-up are checked on their own walk.

## Channel processes on the VPS

Each channel runs in its own process. Since 2026-12-11 the Compose services are `channel1`
(port 8281, staff panel) and `channel2` (port 8282). Both read configurations under
`/srv/wyd-go/compose/config/`. Run these commands as root from `/srv/wyd-go/deployment/compose`.

| Task | Command |
| --- | --- |
| Show both channels | `docker compose --env-file /srv/wyd-go/compose/release.env ps channel1 channel2` |
| Start both channels after a staff shutdown | `bash start-channels.sh "$PWD/compose.yaml" /srv/wyd-go/compose/release.env` |
| Read the logs of both channels | `journalctl CONTAINER_TAG=wyd-compose-game-ch1 CONTAINER_TAG=wyd-compose-game-ch2` |

Use [scheduled maintenance](staff-operations.md#scheduled-maintenance) for a planned stop or restart.
See [channel stop, restart and boot](public-launch.md#channel-stop-restart-and-boot) for the restart policy.

The native units `wyd-game`, `wyd-game@1`, `wyd-game@2` and `wyd-player`, and the
`wyd-channel-processes` switch, are historical. The Compose cutover disabled them.

A failure or restart of one channel process keeps the other channel's sessions and admission. The
staff panel of channel 1 lists the players of both channels and routes kick and teleport to the
process that holds the session.

Each channel loads its character-name index from PostgreSQL at startup.
Direct database changes leave that index stale. Include both channels in
the authorized maintenance window when clearing player data. Reopen the
channels with fresh indexes before testing name reuse.

### Release retention

Run `sudo python3 -B config/prune-releases.py --rollback RELEASE_ID` from a
release staging directory to preview retention. Use the verified rollback ID.
The plan keeps the active release, rollback, and three newest releases by
default. Set `--keep N` to change the number of newest releases to preserve.
It also keeps targets of links found in the deployment, configuration and
game state trees, and releases with mounted paths. Pass `--protect RELEASE_ID`
for shared files referenced directly by configuration or outside these trees.
Check the [current release](../current-state.md) and its receipt for shared paths first.

Add `--apply` to the reviewed command to remove eligible release directories.
Retention and `update-release.sh` use the same lock. Retention checks the plan
again before each removal and stops if a target becomes protected.

Add `--include-recovery` to include verified configuration snapshots in the preview.
A snapshot is eligible when neither its candidate nor its previous release is protected.
Retention leaves unverified snapshots and snapshots with mounts for operator review.

## Stop, backup, and restore

Press Ctrl+C on Windows or send SIGTERM on Linux. The signal handler stops the
integrated HTTP panel, then asks World to stop gameplay/write admission and
settle accepted continuations before terminal snapshots and the store flush.
`cmd/server` allows 20 seconds and exits with status 0 only when shutdown reports
success; timeout or incomplete persistence exits with status 1. A forced process
kill does not provide the normal drain guarantee.

Under containment, skip writes that could overwrite an uncertain outcome.
The corrected drain saves independent accounts and flushes accepted writes.
It preserves account, character and shared-state fences. An unresolved
quarantine returns an incomplete drain. Keep the failure logs and follow
the containment instructions before restarting.
See the [historical launch audit](prelaunch-audit-2026-11-26.md#candidate-corrections)
for this correction's evidence.

Create backups with PostgreSQL tools, not by copying live database files. For
example:

```powershell
pg_dump --format=custom --file wydgo.backup $env:WYD_DATABASE_URL
```

Set `WYD_RESTORE_DATABASE_URL` to a new, empty database owned by the game role.
Connect as that role to restore object ownership and data:

```powershell
pg_restore --exit-on-error --no-owner --dbname $env:WYD_RESTORE_DATABASE_URL wydgo.backup
```

Boot the same release against the restored database and use a test account
to verify login, saving and relogin. Check the restricted portal role separately.
Use the [VPS database gate](public-launch.md#database-restore-rehearsal)
to verify game-role ownership, store startup and a durable write.

Keep at least one backup outside the server host. Do not use a production
database for load tests or schema experiments.

## Build and verify the client

The supported 7.48 client is built exclusively from `SOURCE/CLIENT`.
The executables and PowerShell patchers under
`references/client748/` are read-only historical material for
Ghidra and must never be executed, edited, or used as a validation gate.

From the repository root, build the source with:

```powershell
pwsh -NoProfile -File SOURCE/CLIENT/Build-Client.ps1 -Configuration Release -NoDeploy
```

The default build produces the native DX11 candidate at
`build/temporary/client-build/TMProject748/Release/WYD.exe`. Use `-NoDeploy`
to keep the installed runtime unchanged.

Every client behavior change must be adapted in the 7.48 source; visual data
changes belong in the assets. Configure the client connection for the public
address of your server, keep TCP port 8281 allowed in the game host firewall,
and keep PostgreSQL and the diagnostic HTTP endpoint private.

The client package contains 135 costumes imported from the supplied current KR
clients. Their exact male, female, or dynamic body mapping and per-part assets
must be consumed by the source-built client. Five `ShopCostum*` merchants in
Armia expose at most 27 costumes each. Every costume grants 80 defense and 10%
mana saving and expires 30 calendar days after its first equip.

It also contains 59 KR mount appearances with complete source dependencies ported as standalone 7.48 mounts.
They set movement speed to the server maximum of 6, grant +520 physical damage and +65% magic attack, and
expire 30 calendar days after first equip. `ShopKRMt01`, `ShopKRMt02`, and
`ShopKRMt03` expose them in Armia (26 + 19 + 14 items).

Premium deadlines are server-authoritative metadata bound to the item's UID.
They continue while the item is unequipped or the account is offline, never
restart on trade or relogin, and are not trusted from the 7.48 packet. Fairies
use the same UID-bound metadata, but their timer
[pauses when unequipped](data-layout.md).

## Do the static checks

Do these commands:

```powershell
Push-Location SOURCE/SERVER
try {
    $serverOutput = Join-Path (Split-Path -Parent (Get-Location).Path) 'build/server'
    New-Item -ItemType Directory -Force $serverOutput | Out-Null
    go test ./...
    go vet ./...
    go build -o (Join-Path $serverOutput 'tm.exe') ./cmd/server
} finally {
    Pop-Location
}
```

[run_go_tests.py](../../tools/repository/run_go_tests.py) runs the same tests as `go test ./...` in less time.
It shares the tests of `internal/game` and `internal/webadmin` between four processes, one CPU each.
It starts the slowest tests first, and it fails when a listed test does not run:

```powershell
python -B tools/repository/run_go_tests.py
```

For the final Linux/CI validation, also run:

```bash
go test -race ./...
```

## Run the load test

Use a separate disposable PostgreSQL database. Never provision bots in the
production database. Define the test database, source database, and bot
password:

```powershell
$env:WYD_LOADTEST_DATABASE_URL="postgres://wydgo:password@127.0.0.1:5432/wydgo_loadtest?sslmode=disable"
$env:WYD_SOURCE_DATABASE_URL="postgres://wydgo:password@127.0.0.1:5432/wydgo?sslmode=disable"
$env:WYD_LOADTEST_BOT_PASSWORD="123456"
```

Provision clones from slot 1 of the source account and then connect them:

```powershell
go run ./cmd/loadtest `
  -source-database-url-env WYD_SOURCE_DATABASE_URL `
  -source-account felipe -source-slot 1 `
  -bots 990 -reset -provision -provision-only

go run ./cmd/loadtest `
  -server 127.0.0.1:8281 -bots 990 `
  -ramp 1m -duration 5m -move-percent 50
```

The source account is never used as a bot. Every clone receives independent
CharacterUIDs and ItemUIDs. You can log in with the real source account while
the test is active.

For a test with no source database, use `-template-source -source-account
loadseed -source-slot 0` when provisioning. New bots have 100,000 base HP
and defense, zero base attack, and no equipment or learned skills. The server
calculates their effective stats at entry. Provisioning skips existing bots.

Set `-servers` and `-windows-per-player` to distribute cohorts across listeners.
For example, use `-bots 600 -windows-per-player 4` with two listeners for 300
clients per channel. Use `-source-ip-base` only with addresses the generator can
bind locally. The ramp counts toward `-duration`. Set `-route-max-steps` to
limit each movement plan to 1–24 steps. When the server enables test spawns,
bots spawn near public monsters in eligible areas. `loadtest_spawn` supplies
the fallback.

The JSON report counts sent movement plans, proposed steps, and sent attacks.
`EntryStats` records effective HP, defense, and attack from the entry score.
`SpawnSectors` measures entry positions. `EnterLatency` measures TCP dial to
world entry. The tool writes JSON and exits with an error for incomplete
admission, session errors, or unexpected disconnects.

Read the test server's `/debug/vars` before and after each run. Compare the
`world_loadtest` counters for executed steps, attack attempts, accepted physical
attacks, primary damage applied, mob damage received, and deaths. Misses count
as accepted attacks. Read `world_loadtest_move_rejections` for rejected plans
and `world_loadtest_move_stops` for interruptions during execution. These
counters cover test accounts and accumulate for the life of the process.

Measure command latency from counter deltas across the same interval. In
`world_channels`, `QueueAge` measures enqueue-to-handler-start delay and
`Command` measures handler duration. Each array uses `DurationBucketLabels`;
report the bucket upper bound, not an exact percentile. `+Inf` means over one
second. Keep the per-channel readings separate when comparing channels.
The server builds command labels from the accepted inbound opcodes at startup.
Unrecognized opcodes share the `unknown` label.

On an isolated load-test server, pass `-world-debug 127.0.0.1:6060` to
`cmd/loadtest`. Use the debug listener of the process serving the test bots.
The reader samples `/debug/vars` once per second. It uses the load generator's
last launch and last confirmed entry events. The stable phase starts at the
second reading in the final uninterrupted window at the target population.
One complete sampled interval at the target thus belongs to the peak
transition. The interval across the last launch is reported separately.
Failed, reset, and teardown intervals are counted as unclassified.
Reject the complete poll if any channel has a malformed histogram or an incompatible bucket layout.
Use the same continuity checks for phase totals and the two readings that establish stability.
Restart the baseline after a failed poll, changed channel set, process epoch change or counter reset.
Also restart it when consecutive sample starts or completions reverse, coincide or differ by at least two seconds.
Full population describes attendance. Draw conclusions about queue stability
from the latency data.

`world_command_latency_v2` publishes cumulative per-channel bucket counts and
measured maxima since process start, rounded up to microseconds. The refined
limits include 125/150/175/200/225/250 ms and 1.25/1.5/2/3/5 s.
The existing process and channel histograms retain their original limits.
`WorldLatency` in the load-test output includes aggregate and per-channel
counts, p50/p95/p99 upper bounds, and a maximum upper bound for each measured
phase. The report uses histogram deltas. The lifetime maximum can tighten
the bound. Queue age starts at the existing enqueue timestamp, before a
producer can wait to submit to a full queue. It counts the first dispatch
only. Older captures included persistence replays at their original age.
Handler duration covers each actor dispatch, including replays and panic
recovery. A command without an enqueue timestamp contributes handler
duration only.

`world_persistence_latency_v1` reports persistence work separately. For each
write class, `waitForWorker` includes time waiting behind an older write,
`worker` covers execution, and `waitForWorld` ends when the owner starts to
apply the result. Replayed packets contribute `held` from deferral to replay.
Their `arrivalToReplay` spans the initial queue wait and the deferral.
Use it as a separate total and read `discarded` alongside it. The packet class
and the fence at deferral explain the hold. A later fence can extend it.
The worker duration includes database work and other worker costs.

`world_login_stage_latency_v1` counts grants and refusals for the nonblocking
authentication slot. It measures successful hash waits, timeouts,
cancellations and hash work separately. It also measures account reads,
account reloads, character sidecar reads and waits for their actor results.
`characterEntry` measures successful server-side preparation through
publication. `publishCharacter` covers the publication body, including the
initial visibility update. Compare these process-wide histograms with the
load generator's client entry times. Their time intervals can overlap.

Capture CPU profiles only after the target population reaches a stable plateau.
Save `/debug/vars` snapshots around each profile and use the test server's
loopback debug address. Replace port `6060` with the configured port:

```sh
curl -fsS http://127.0.0.1:6060/debug/vars -o profile-before.json
curl -fsS 'http://127.0.0.1:6060/debug/pprof/profile?seconds=60' -o cpu.pprof
curl -fsS http://127.0.0.1:6060/debug/vars -o profile-after.json
go tool pprof -top ./wyd-server cpu.pprof
go tool pprof -top -cum ./wyd-server cpu.pprof
```

Use flat output for CPU samples and cumulative output for call paths.
Cumulative percentages overlap; do not add them. Pprof measures the game
process. Measure PostgreSQL and the load generator separately. Keep the debug
listener bound to loopback.

Record the time with the target number of active sockets after the ramp. Report
attempts, accepted attacks, applied damage, and executed movement separately.
Check the route length distribution and normalize the server counter deltas
over the plateau. Define the expected executed movement and combat rates
before the run. Report which actions the generator exercised. The standard
load test targets mobs. Use a separate workload for PvP skills and player
effects.

For a grouped combat run, set `loadtest_spawn_group_size=10` on the isolated
server and use `-location-size 10` on the generator. Every enabled game listener
must use loopback in the file and after applying an `-addr` override. With `-bots 900` and two
listeners, each channel gets 45 locations of ten characters. Set the isolated
connection limit above 450 per listener. The generator records entry coordinates
and checks the size and spread of each group. Grouped bots keep their targets
and route destinations within 16 tiles of their own entry positions.

Use `-combat-profile foema -template-source -template-class 1 -source-slot 0
-provision` to exercise Foema combat on loopback. The profile refreshes its
buffs, heals after taking damage, and rotates five offensive spells against mobs.
Its synthetic mana budget keeps the spell rotation active in long runs.
`Combat` counts client requests. `world_loadtest_admitted_skills` counts casts
after server validation, and `world_loadtest.skill_damage_applied` counts HP
removed from mobs by direct casts.

Use `-combat-profile town -template-source -template-class 1 -source-slot 0 -provision` to exercise commerce.
The bots trade, sell in personal shops, buy, drop, pick up, delete and use the Compositor. They do not fight.
Use a multiple of ten bots, no `-location-size`, and a server without `loadtest_spawn`.
Provision a new database for each measurement. The shop and Compositor stock of a bot is finite.
`Town` separates requests from results. The server can refuse a request, so `game_events` has the committed changes.

Set `-attack-interval` to change the generator's attack schedule. The default
is one second after each attempt. Movement still checks every 900 ms.
`AttackInterval` in the JSON report uses nanoseconds. This flag does not
change the game server's combat rules.

Use `output_batch_window_us` on a test server to compare socket writes. The
default is zero. Values up to 1000 allow one short wait per busy batch. Read
`net_output_batch_holds_total`, `net_output_batch_hold_max_micros`, and
`net_output_writes_total`. Check latency and queue depth before enabling it.
Measure the game server and all PostgreSQL processes separately from the load
generator. Repeat on the target host with the intended process topology and
measure WAN latency and loss from the players' regions.

The in-process actor probes use the official map and spawns with a fixed seed.
They measure actor work only, not TCP capacity or disconnect thresholds:

```powershell
$env:WYD_LOAD_PROBE="1"; go test -run 'TestLoadProbe' -v ./internal/game
```

Each line records the Go build, platform, CPU count, seed, population and the
measured function. Save the output under ignored root `build/<task>/`.

## Architecture

```text
cmd/server        composition and configuration
internal/model    pure domain types
internal/wire     byte-exact 7.48 protocol frames and encryption
internal/net      sockets, sessions, one send queue for each connection
internal/data     catalogs, NPC spawns, terrain, templates
internal/store    PostgreSQL storage and the explicit JSON development adapter
internal/account  signup, authentication, and password hashing
internal/game     the World actor and each game system
```

One `World` goroutine keeps all the changeable state. The sessions decode the
socket. They send commands to the game loop. The game loop does the movement,
the combat, the items, the party actions, and the ticks. It does them in a
strict sequence.

This sequence gives a correct order for the inventory, the loot, the trade, and
the combat. It prevents a large group of duplication bugs and race bugs. No
other code changes the game state.

The `internal/game` package has many files, one file for each function: combat,
equipment, skills, affects, party, movement, drops, trade, teleports, NPC shops,
mounts, quests, and guilds. It is not one large file.

## Data files

The game content is in `SOURCE/SERVER/data/`, organized in six areas: `config/`,
`catalog/`, `world/`, `npcs/`, `spawns/`, and `content/`. The server reads these
files when it starts and never writes to them. See
[Server data layout](data-layout.md) for each file, its configuration key, and
the rules for adding files.

`go run ./cmd/network-admission` compiles reviewed text/JSON CIDR feeds into
`network_admission.json` without adding network access to the login path.

Authenticated game sessions have no application-level inactivity timeout.
The legacy `session_idle_timeout_seconds` setting bounds only the absolute
post-InitCode, pre-authentication lifetime; packets cannot extend that deadline.
Only successful account admission clears it, including when the reader is
already waiting. Incomplete frames remain bounded from their first byte, and
authentication cannot clear that frame deadline. TCP keepalive and socket
errors still detect disconnected peers; flood, handshake, connection and
outbound queue limits remain active.

### Diagnose a disconnect

Each game socket writes one closing line with its first recorded cause:
`[#id] disconnected: cause=<cause> detail="..." queue_high_water=<n>/<capacity> max_queue_wait=<d> sent=<n>`.
Later failures caused by that closure never replace the cause.

| Cause | Meaning |
| --- | --- |
| `handshake` | The InitCode did not arrive, was invalid or timed out |
| `peer_closed` | The client or network closed the connection |
| `read_timeout`, `read_error` | A frame or pre-authentication deadline expired, or the socket failed |
| `protocol`, `inbound_flood` | Invalid frame size or checksum, or the inbound packet/byte limit |
| `output_overflow` | The session output queue was full; the server could not send fast enough |
| `write_timeout`, `write_error` | The peer did not read within the write deadline, or the write failed |
| `invalid_outbound` | A server packet builder produced an invalid packet |
| `admission`, `server` | Admission rejection, or an explicit server, staff or security decision |
| `persistence`, `shutdown`, `panic` | Persistence containment, maintenance or shutdown, or handler panic containment |

Output queues hold at most `session_queue_capacity` packets (default 256,
effective minimum 5) and 512 KiB. The writer joins queued packets into one
socket write. Optional scene creation fits the whole sequence in the
receiver's packet and byte budgets and leaves a quarter in reserve. If the
receiver is busy, later ticks rebuild the current view (`world_scene_deferred_total`).

Game sockets probe an idle peer after 15 seconds, every five seconds, four
times, and on Linux close after 30 seconds of unacknowledged data
(`tcp_keepalive_*`, `tcp_user_timeout_seconds`). A dead transport therefore
ends with `read_error`, `read_timeout` or `write_error` within about a minute.
If an option cannot be set, the listener keeps the socket open. It logs one
warning per failing option per process.

`/readyz` on port 8082 checks the panel database and each configured channel actor.
A missing peer, a stalled actor or a channel that refuses logins returns 503.
`/healthz` reports that the panel process answers.
A tick or handler panic keeps that channel in maintenance until a restart.

`net_session_close_causes_total` counts the same causes, and
`net_connections_refused_total` counts pre-handshake refusals by
`origin`, `total_limit` and `origin_limit`. The staff metrics endpoint shows
interval deltas without `debug_address`; see
[staff operations](staff-operations.md#load-history-and-protection).

On the shared VPS, SSH bans must not block game or website ports. Run
`sudo bash tools/deployment/vps/harden-ssh-jail.sh` with the adjacent
`zz-wyd-sshd.local` file installed. The script verifies that the UFW `OpenSSH`
profile permits only TCP 22, validates Fail2ban, and reloads only its SSH jail.
Existing SSH authentication policy and retry/ban limits remain unchanged.
For the provider firewall, retain TCP 22, 80, 443 and 8281 plus ICMP for
IPv4/IPv6. Channel 2 also requires inbound TCP 8282 at both the provider firewall
and UFW when `channel2_enabled=true`; a listening socket and a UFW rule alone
do not prove external reachability. The 7.48.004 release enabled 8282 in UFW.
The owner-authorized Hetzner rule was applied to `forjago-public-services`
(11796824) on server 169421488 on 2026-10-25, retaining all five existing rules.
A public IPv4 channel-2 protocol probe passed at 20:47:01 UTC; IPv6 remains
untested. No service restart was required for the provider rule.
No outbound restriction is needed for this inbound protection.
PostgreSQL, staff/player APIs and Caddy administration stay loopback-only.

## Roadmap

Do not treat an old implementation plan or handoff as a current roadmap.
Recheck remaining work against source and tests before prioritizing it. The
[client port](../client/port-748.md) and [opcode catalog](../wire-opcode-catalog.md)
identify known contract gaps; flow records hold their evidence and validation
state.

## Disclaimer

WYD-Go is an independent, **non-commercial** project. Its purpose is education.
It helps you to learn how to analyze a network protocol, how to make a game
server, and the Go language. The owners of *With Your Destiny* do not authorize
this project and are not related to it.

*With Your Destiny* and all related names, logos, artwork, trademarks, and game
data are the property of their owners.

This repository includes server data files and a client bundle in `SOURCE/CLIENT/client748/`.
The server needs these files to work with version 7.48. The original game data,
the client, the artwork, the audio, and the map assets are not original work.
They stay the property of the game owners. This project includes them only for
study.

If you own the rights to a file in this repository and want the removal of that
file, open an issue. We will remove it quickly.

## License

This project uses the **GNU General Public License v3.0**. Refer to
[LICENSE](../../LICENSE).

You can use, study, change, and distribute this code under the GPLv3. A
distributed derivative must keep the same license. It must also keep its source
code available.

## Client field coverage

Use paired DAT and TRN files from the supported client. Update the sector mask when the pair set changes.
Production terrain rejects missing sectors before height checks. Gate changes cannot open missing fields.
Startup skips routes with unsupported points. Inspect the NPCGener warnings before launch.
Use the original group labels to trace exclusions. See the
[launch population](data-layout.md#launch-population).
