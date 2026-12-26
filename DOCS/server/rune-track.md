# Rune Track: rooms +0 through +6

## Delivery boundary

The authoritative Go server implements the seven-room event from the supplied
7.59 server decompilation and companion runtime data. The active configuration
is `SOURCE/SERVER/data/content/instances.json`, Uxmal version `759`. The older version-zero
path remains available for existing configuration fixtures.

Classification: `MODERNIZACAO_COMPATIVEL`. Historical 7.59 gameplay is the
algorithm source, **not** proof of native 7.48 gameplay parity. The existing
7.48 environment-effect envelope has its own independently traced
[native contract](../../.agents/research/client748/flows/transport/environment-effect-contract.md).
No client source, resource, opcode or packet layout was changed.

Status on 2026-10-18: source, automated validation and VPS deployment complete.
After explicit owner authorization to publish and restart, release
`20261018T234132Z` activated at 23:41:35 UTC, disconnecting three established
game connections. Game/API processes, all 7,385 payload hashes, readiness and
unchanged private configuration were verified. See the
[delivery receipt](../../.agents/research/release-history.md#previous-release--2026-10-18-hell-gate-and-rune-track).
The existing launcher patch remains 10035; no client executable was changed.
Actual client/gameplay validation remains pending. This document does not
declare a global client/server release ready.

## Schedule, admission and lifecycle

- Registration opens at minutes 16–19, 36–39 and 56–59 of the server clock.
  Registration is closed throughout hour 00 and from 23:30 onward.
- The leader clicks Uxmal with ticket `5134` in the first 60 inventory slots.
  The first matching ticket's refinement selects room +0 through +6; the full
  slot is consumed, as in the historical flow. Invalid refinements are rejected.
- A party needs its leader and at least one eligible member, up to the existing
  13-player party limit. Eligible characters must be alive at the entrance
  `(3275,1673)`–`(3318,1712)`, have stable character UIDs and belong to no other
  instance. Duplicate registrations are rejected.
- Registration does not teleport the party immediately. At the next minute
  00, 20 or 40, the server resolves the registered leader's current eligible
  party and moves it into the room. Remain at the entrance until that time.
- Preparation lasts through the first 30 seconds. Combat starts at second 31;
  Amon appears at cycle minute 5. Settlement and cleanup start at minute 15.
- The server stops new admissions at minute 15. Entry confirmed after the
  cutoff proceeds to durable exit without starting combat or awarding runes.
- Parties in one room share one exact runtime space and compete over its
  objectives. Different rooms and the public map remain isolated. Arrival
  positions are terrain/collision checked and reserved across every party,
  including rooms whose historical starting coordinates coincide.
- Ownership uses both entity ID and character UID, not coordinates or a reused
  player ID. Registered-member leader transfer updates event leadership.
  Reject voluntary roster changes while the room is reserved. Apply mandatory
  succession after settlement. At registration commit, use the original party's
  current leader only if the registered ID and character UID still match.
- A blocked arrival or award leaves that party's action pending. Other parties
  and room updates continue. Rotate the first party after a queued action.
- At minute 15, cancel pending combat moves and block new Thorn Walls. Remove
  the event population and placed walls after pending kills resolve. The durable
  exit returns ready members to `(3297,1685)` while busy members wait for a later
  exit. A new cycle can open its own runtime while an earlier exit waits.
- Move ungranted awards to character UID claims at settlement. Deliver each
  independently on the public map. Reserve fallback ground drops, then publish
  them with owner protection after confirmation. For room and deferred drops,
  start both protection and expiry at publication.

Choose the rune, ticket and gold of each claim once. The channel's row in
`instance_channel_state` saves them beside the Hell Gate claims, with a
`runeTrack` field. Keep the room open until that save commits. A planned
restart also saves claims that still wait for it.

- One transaction pays the account and removes its claim. After a restart, the
  server restores only unpaid claims.
- Deliver one claim at a time, because all claims of a channel share one row.
- A certified rejection keeps the claim. The delay before a retry increases
  from 1 to 30 seconds for that character.
- An unknown commit keeps the claim and reserves the row until a restart. The
  restart reads the true result. Until then, all other writes of that row wait:
  claims, Jackpot bets and Nightmare counts. A room with awards stays open.
- A claim stays on the channel of its room. The character receives it there,
  on the public map, while it is online and has no pending write or trade.
- Character deletion retires the claims in the same transaction. A claim blocks
  Celestial sealing.

The runtime is process-local: registration and encounter progress are not
restart-resumable. An award becomes durable at settlement or when the room pays
it during combat. Character, ticket, gold, relocation and reward writes use
the existing critical-persistence coordinator. Detached writes keep proposed
state and packets hidden until confirmation; rejection rolls back for retry,
and an unknown outcome retains containment instead of issuing another grant.
This integration does not change the deployment's S2 enablement policy.

Capture the kill's room, party and eligibility at the lethal hit. An accepted
kill holds its own room until persistence resolves. A pre-cutoff kill can
complete an objective after minute 15. Certified rejection restores the mob
and leaves the objective unearned. The cutoff prevents new lethal actions.

## Rooms and objectives

The launch carry table uses Oriharukon and Laktorerium scraps in place of
powders. See [launch loot rules](operations.md#launch-experience-balance).

| Room | Party capacity | Generator labels | Objective |
| --- | ---: | --- | --- |
| +0 | 2 | 5662–5714 | Lich selection: killing the matching party Lich succeeds with probability 1/8; failure or the other Lich regenerates it. One winning party closes both Liches. |
| +1 | 3 | 5715–5774 | Tower defense: invaders march toward living towers. At settlement, a party wins only if its tower survived and its leader is alive. |
| +2 | 3 | 5798–5857 | Amon: the boss appears five minutes after cycle start. Arriving invaders heal it by 2,000 HP, capped at 1,280,000. Only party leaders may remain in the central boss area. The killing party wins. |
| +3 | 3 | 5957–5984 | Sulrang: killing Sulrang can reveal one mage when none is active. Mage kills score points. At settlement the highest strictly positive score wins; the first registered party wins an equal-score tie. |
| +4 | 4 | 5858–5907 | Labyrinth: one hidden generator among 5863–5902 opens the route to Shadow. Clearing applicable groups toggles floor danger. The party that defeats Shadow wins. |
| +5 | 3 | 5908–5956 | Balrog: ten portal rectangles use the historical destination probabilities. A portal consumes one full powder slot (`4032`) from the leader and moves that party. The Balrog-killing party wins. |
| +6 | 3 | 5775–5797, 5985–5988 | Golden rabbits: each party collects toward its target. Donations reduce its target from 100 to a minimum of 50. Completing a target can summon the Rabbit King. Its killing party receives runes and the historical gold award; arriving Zakums reduce counters without going below zero. |

Rune Track anchors periodic work to scheduled seconds. After a stall, advance to the next future boundary and apply at most one due update per activity.

Return Amon to a free tile inside its arena. Defer the return while every tile is blocked.
Remove Amon from its previous view before publishing its new position to room members.
Skip players with pending account writes. Submit at most one boundary relocation per pass.

The labyrinth uses 34 decoded floor rectangles. On each pulse, every
unprotected rectangle subtracts 25% of maximum HP from each player inside it.
Overlapping rectangles apply separately, with a nonlethal floor of 1,000 HP
bounded by maximum HP. A registered leader inside a rectangle protects that
rectangle. Send the existing `0x3A2` effect 32 only to nearby event members.

The +5 portals are configured in the event runtime, not in the general map
teleport list. During combat, every fifteenth event update (approximately
15 seconds), a living party leader inside a portal rectangle can activate
it with powder `4032` in one of the first 60 inventory slots. The destination
draw and party movement follow the room rules; inventory consumption and
movement publish only after persistence succeeds. The +4 hidden objective
instead schedules automatic party movement to Shadow at `(3351, 1335)`;
it does not require portal powder.

Reserve a distinct walkable cell in the room for each departing member until acknowledgement.
Refuse the entire move and preserve the powder if the party cannot fit.
Keep unrelated room movement independent of the reservation.

During combat, a failed Lich or Shadow placement retries on the room update.
The hidden group's party receives the route only after Shadow spawns.

Every winning member receives one independent, uniform random draw from the
complete configured rune pool for that room. Draws use replacement: two or
more players may receive the same rune. Neither party registration slot,
member position nor the number of eligible members restricts the pool. A
party with only one, two or three remaining eligible members can draw every
rune in the room's pool; the minimum admission party size is unchanged.

| Room | Possible rune item IDs | Chance per rune per member |
| --- | --- | --- |
| +0 | 5110–5114 | 1/5 |
| +1 | 5112–5117 | 1/6 |
| +2 | 5115–5120 | 1/6 |
| +3 | 5121–5126 | 1/6 |
| +4 | 5124–5130 | 1/7 |
| +5 | 5118–5123 | 1/6 |
| +6 | 5128–5133 | 1/6 |

These pools preserve the union of historically possible rewards in each room,
without adding or removing rune IDs. For rooms below +6, the leader also
receives the next-refinement ticket. The +6 gold award is
`500000 * floor(2 * (sum(collected) + winningTarget) / 3)`, subject to the
existing character gold cap. A completed party cannot receive a second award.

## Independent event population

Seven files under `SOURCE/SERVER/data/spawns/instances/` contain the 327 historical
generator blocks. Labels, templates, routes, timing, limits and coordinates stay unchanged.
The `uxmal.roomGenerators` array selects one file per entry refinement:

| Entry refinement | Encounter | File | Generator groups |
| --- | --- | --- | --- |
| +0 | Lich | `RuneTrack0.txt` | 53 |
| +1 | Tower Defense | `RuneTrack1.txt` | 60 |
| +2 | Amon | `RuneTrack2.txt` | 60 |
| +3 | Sulrang | `RuneTrack3.txt` | 28 |
| +4 | Labyrinth | `RuneTrack4.txt` | 50 |
| +5 | Balrog | `RuneTrack5.txt` | 49 |
| +6 | Golden Rabbits and trial guardians | `RuneTrack6.txt` | 27 |

The active combined file was removed. The loader rejects missing, repeated,
misplaced or incomplete room populations before runtime admission. The extraction
tool also writes the seven files. Ticket IDs, refinements and durations are unchanged.
They are owned by the event runtime, not the ordinary public-map scheduler.
The general population no longer includes the 323 matching public-map copies.
Two further imported copies, Valdor and Bragi, used new labels and escaped
the earlier label-based check. They are removed from the public file too.
Startup reserves event spawn origins independently of labels and template aliases.
The same check applies to active-definition registration, preventing public
copies from bypassing event ownership after a later import.
This includes both Lich King groups, labels 5662 and 5663. They spawn only
through their room lifecycle after registration, entry, and preparation.
`MinuteGenerate` retains the current NPCGener timing unit of 12 seconds.
Spawned groups are staged as a whole and require available walkable tiles;
failed allocation does not publish a partial group.

Thirty new `RT_*.json` templates under `SOURCE/SERVER/data/npcs/` contain the
historical event EXP, stats, equipment, skills and carry/drop-slot data. They
do not alias or edit the ordinary monsters' definitions. Their independent
carry arrays retain empty slot positions and item effects. For example,
`RT_LichKing` has level 499, defense 5,350, attack 5,600, HP 32,000 and base
EXP reward 8,500 from the supplied 1,024-byte NPC record. The launch profile
sets its base reward to 2,500. [Launch experience balance](operations.md#launch-experience-balance)

The owner selected CON 2,000 for `RT_LichKing` on 2026-12-26, because the Liches of the +0 room were too small.
The supplied NPC record has CON 2,500. The [size policy of 2026-10-22](../../.agents/research/release-history.md#local-follow-up--2026-10-22-monster-con-and-maximum-visual-size) decreased it to 100 with other ordinary monsters.
This selection replaces that policy only for `RT_LichKing`. `TestProductionMonsterCONPolicy` records the exception.
The client multiplies the monster size by `0.9 × (1 + CON / 2,000)`, so the scale changes from 0.945 to 1.8.
CON does not change the HP, attack or defense of a monster. This is an `EXTENSAO_COORDENADA` without a client patch. It is active on the VPS since 2026-12-26.
A later import must keep the selected CON and base reward.

The existing JSON key `tipo` and enum value `monstro` are retained as
established loader/persistence identifiers, not new player-facing text.

Combat, EXP distribution and drop rolls still use the authoritative server's
existing engines. Independent historical inputs do not imply that every
7.59 combat/drop probability formula has been ported or validated in 7.48.

The fourteen event templates with nonempty skill bars now execute them during
combat. One percentile draw selects attack slots 0/1/2 with 50/35/15 percent
windows; an empty selected slot keeps the physical attack, without a reroll.
All imported fourth slots are empty, so no healing behavior is invented.
This selection follows historical `sub_4DECC0`, not player spell semantics:
monster attack versus defense and compressed elemental resistance feed the
existing supported skill-hit packet. Reach, hit accuracy, attack deadlines and
damage application keep the current server contract. Historical accessory
bonuses and complete monster AI/balance parity are not claimed by this fix.
Owned room actors cannot attack before second 31, at or after minute 15,
while settlement is active, or behind an unresolved instance reservation.
Public-world monsters and other instance skill selection are unchanged.
Room +1's historical invaders have empty bars and retain physical tower attacks;
the shared skill path also supports a configured tower attacker without
writing Hell Gate's protected-NPC state.

## Explicit compatibility adaptations

- Historical fixed global arrays and map-coordinate ownership become bounded
  room-local state, exact-runtime membership and stable character references.
  The +4 room retains four parties; +0 retains two, and the others three.
- Explicit product choice: historical `sub_585BC0` already draws randomly,
  but restricts the four-item pool using the party's room slot, not the
  recipient's position in its member list. The requested fairness change
  instead gives every eligible member equal access to the room's entire
  historical reward union. This is not claimed as historical reward parity.
- The historical +6 donation accepts gold before combat, but its Freyja spawn
  occurs at combat initialization. The adaptation makes Freyja available
  during preparation so the existing merchant-9 gold prompt is reachable.
  The opening `0x28B` click checks the NPC and closes trade. It returns without
  a generic notice for Freyja in her own Rune Track +6 runtime. The separate
  `0x3D1` amount request applies the donation rules.
  Only the registered leader may donate while alive and near Freyja. The
  supplied amount must first be affordable. Cap it at 50 million.
  Reject fractional millions after the cap. Debit one million per point.
  Only the three valid room party indexes are accepted.
- The client opens a fresh numeric editor with the localized donation label.
  It preserves an active prompt. Confirmation requires a positive signed
  wire amount within the current Carry balance and a live Freyja target.
  Cancel and loss of the target clear the draft. The server applies the cap
  and remains authoritative for admission, payment and the objective.
- Full-inventory rewards use the existing owned, instance-local ground-item
  fallback instead of silently losing the historical reward. Ground allocation,
  character changes and the party completion marker share the same grant;
  nothing is visible or collectible before persistence confirmation.
- Relocations use valid unoccupied terrain near the historical destination.
  Cleanup uses the configured entrance rather than the historical ID-parity
  scatter. No reconnect entitlement or restart replay is invented.
- Server messages are English. Historical binary names are converted to short
  `RT_` names within the original conservative 12-byte naming budget (the NPC
  wire field supports 15 text bytes plus NUL); item IDs, generator
  IDs, equipment effects and refinement bytes remain unchanged.

## Provenance and reproduction

Read-only research root:
`references/decompilacao server/descompilacao tmsrv 7.59/`.

| Input | SHA-256 |
| --- | --- |
| `TMSRVIN/TMSRVIN.c` | `F8C064D7B3E73600B244A743A1D3CC3F6E4DB66F2B44364367A2E1E825E664CD` |
| `DestinyServer-main/TMSRV2/run/TMSRVIN.exe` | `27EE313BB4B4D4A0D897DAC9A188D8249068CE701311CBDA1E24AD28C5E43642` |
| `DestinyServer-main/TMSRV2/run/NPCGener.txt` | `6A5FF788BF9AE2C66D050421A644054C5E277EB874AF3109E4944EFD99C369A8` |
| Historical combined extraction `RuneTrack759.txt` (superseded) | `82C9A738155D0955D08B44861A98DF4FBC30208E5914C7CD3B1C62E8E0F7BD1E` |

Anchors in that decompilation:

- Merchant 72 admission: lines 36167–36360; global cycle: 70453–70485.
- Settlement `sub_5843D0`: 83949–83983; initialization `sub_584530`:
  83992–84040; room entry `sub_5847E0`: 84065–84122.
- Objective death handling `sub_5849B0`: 84144–84260; periodic room logic
  `sub_584F00`: 84280–84500; cleanup `sub_585990` / `sub_585AC0`:
  84536–84588; rewards `sub_585BC0`: 84600–84720.
- Floor overlap: `sub_584F00` calls the damage helper for each unprotected
  rectangle at lines 84454–84459. Thunk `0x4B2C3E` resolves to `sub_5619F0`.
  That helper checks inclusive bounds and updates current HP at lines
  69735–69752 on each call.
- Donation through `0x3D1`: 64385–64425; leader transfer: 76287.
- Generator population `sub_514310`: 44232 onward; event ID registration
  `sub_589AE0`: 86504–86520. Floor rectangles come from the executable's
  table at VA `0x646FA8`.

### Targeted REA cross-check

On 2026-10-19, REA 6.7.0 with Ghidra 12.1.2 produced address-based
pseudocode and instruction-flow evidence for the same SHA-256 inputs above:

- `Core.dll!0x1002DF30` (`ev_8274301e3572279283e70956cd8de083a5a771fde1fd353c63c7089ee5f3e7db`)
  computes `DAT_1074EBDC + 0x191E` and calls the resulting code address.
  With the startup value `0x4B1000`, this resolves to the executable thunk at
  `0x4B291E`, which jumps to `0x514310`. The static call path is coherent; it
  is not a function-pointer dereference mismatch.
- `TMSRVIN.exe!0x514310`
  (`ev_a24b2c81140d704eb9e82f8d618b95515b6ad30e1812c9db8577749803dcd4f4`)
  is `GenerateMob`: its first argument is validated as an index from 0 through
  6999 and used to read the generator record at a `0xDC8` stride. The returned
  decompile was limited to its first 5,000 tokens, so this confirms the
  function role and initial path, not every spawn branch.
- `Core.dll!0x10008CF0`
  (`ev_a65cf9c4046d2f469d434e8efa9e53500588a9828d25da8f7df4a1fac742818a`)
  handles a guarded boss-teleport callback: it invokes the player helper with
  `0xD13/0x535`, calls `GenerateMob(0x16E2, 0, 0)`, then checks up to twelve
  candidate slots before notifying eligible nearby players. In this call,
  `0x16E2` is monster index 5858; this occurrence is not evidence of a packet
  opcode. Any packet use of the same number remains unlocated and must be
  traced independently.
- `TMSRVIN.exe!0x585BC0`
  (`ev_055f72cf90b85f6ea0cde5a68d33511da5838d6cebdcb2c131d3b49c233a5cdd`)
  independently confirms two settlement paths. For the resolved group root,
  stored indexes map as `0..1 -> 1`, `2..4 -> 2`, `5..7 -> 3`, `8..10 -> 6`,
  `11..13 -> 4`, and `14..17 -> 5`; indexes `18..21` have no mapped code and
  skip this root-only reward path. A mapped result builds an 8-byte item record
  with item ID `5134` (`Clue_Of_Runes`, `0x140E`), attribute byte `0x2B`, and
  the mapped code, then calls the item-slot helper. The helper attempts to
  place that record in the first eligible empty inventory slot and invokes
  `FUN_005045E0`, which builds a 24-byte `0x182` inventory-update buffer and
  passes it to the transport helper. This is static evidence of an update
  attempt, not proof of runtime delivery or client application. The direct
  `FUN_004D7850` dossier shows the wrapper forwarding the buffer to
  `FUN_004D6F40`, invoking `FUN_004D7570`, and returning its result; existing
  transport evidence traces this chain to Winsock `send`. That establishes a
  static socket-send path, not successful runtime delivery or client handling.
  If no eligible slot is available, it emits message ID `0x56` and returns
  failure. The root's item reward is therefore a proven native insertion
  attempt, but a successful grant is conditional on an eligible empty slot.
  Slots 0–29 are always eligible; slots 30–44 and 45–59 are gated by
  `Traveling_Bag` item code `3467` (`0xD8B`) in the two bag records at offsets
  `+0x1E0` and `+0x1E8`, respectively. For each matching group member, a
  separate `rand() % 4` offset is added to the root's stored index, and the
  result is added to `5110`; if the sum reaches 24, the offset is rerolled as a
  fresh `rand() % 4`. The root qualifies for this member path too, so it can
  receive both `Clue_Of_Runes` and a regular rune. This supports the documented
  room/group-index pool behavior, rather than selection by each recipient's
  member-list position. The helper and slot predicate are documented in the
  [REA runtime map](<../../references/decompilacao server/dlls/rea-analysis/maps/rea-server-759-runtime-map.md>).
- `TMSRVIN.exe!0x584C70`
  (`ev_263e7f27646ad7867089a0fbcabe394d2305088eceb94ea43bc044fb80d15b54`)
  resolves inside `FUN_005849B0`, the objective-death handler, rather than to a
  packet-dispatch entry. It reads the defeated actor's template ID and calls
  `FUN_00585BC0` when that ID equals `0x16E2`. This confirms the monster-ID use
  in this branch; it does not establish whether an inbound opcode also uses
  that numeric value.
- The saved receive-window pseudocode for `TMSRVIN.exe!0x518790`
  (`ev_804c037ce971e4be2857e3cd2c15df659ff91466a787087456148bf43327fad3`)
  receives socket data and calls `FUN_00519CA0`. Its instruction-flow record
  (`ev_14da12a13766379cd884793af6559aec2b578801bd04e37e5a379430c55fb1a8`)
  reads the command word at packet offset `+4`; the guarded dispatch tables and
  explicit branches top out at `0xFDE`. A value of `0x16E2` takes the shared
  epilogue at `0x5548F5`, not a command-specific handler. Therefore, `0x16E2`
  is not an inbound command in this observed player-socket receive path. This
  does not rule out unrelated transports or internal call paths.

These are static pseudocode observations, not proof of runtime patching,
successful in-game teleport, or full native parity. The `0x16E2` monster ID is
now distinguished from the observed player-socket command namespace; any
separate transport or internal route using the same number remains untraced.

The reproducible converter is `SOURCE/SERVER/cmd/runetrack759`. Run from
`SOURCE/SERVER/`, specifying the read-only source and an ignored staging output:

```powershell
go run ./cmd/runetrack759 -source '../references/decompilacao server/descompilacao tmsrv 7.59/DestinyServer-main/TMSRV2/run' -output '../build/rune-track759/import'
```

It extracts only the event labels and their referenced NPCs, rejects an
unexpected NPC binary size or unrepresentable EXP/skills, emits independent
templates and a source-NPC SHA-256 manifest, and does not install them. Review
the staged data before applying a later import; historical input changes
invalidate the current import evidence. Delete disposable staging afterward.

## Automated checks and remaining gameplay checks

Passed on 2026-10-18 from `SOURCE/SERVER/`:

```text
go test ./...
go vet ./...
```

Coverage includes production data loading, all 327 generators and 30
independent aliases, seven room objectives and rewards, four-party +4
capacity, shared-coordinate arrivals, registration and UID reuse, leader
transfer, donations, floor damage/protection/effect bytes, portal consumption,
objective invader AI, real installed terrain and final cleanup. Inline and
queued persistence cases cover rollback/retry, no publication before commit,
no duplicate rewards and containment for unknown commit outcomes. Converter
tests verify independent binary offsets, inventory holes and overflow failures.
Wire tests verify the literal native effect layout.

Reward tests cover all seven literal room pools, every party slot, member
reordering, one to three eligible recipients, every selectable rune,
independent draws, allowed duplicates and completion without a second draw.

Additional focused verification on 2026-10-18:

```text
go test ./internal/game -run '^TestRuneTrack|^TestStoreGoldRequest' -count=1
```

Combat follow-up: `go test ./...` and `go vet ./...` passed after the skill-bar
dispatcher correction. The focused
`Test(RuneTrack759|HellGate759|RuneTrackObjectiveMarchers)` selection passed
with a fresh run. Coverage checks all 100 percentile outcomes for all fourteen
production caster templates, real-dispatch skill and physical packets,
leader/member publication, public-observer isolation, attack deadlines,
combat-window expiry, missing skills and actor ownership. A configured-copy
tower caster checks objective death without contaminating Hell Gate state;
the production tower invader definitions are not modified for that test.
No client was launched and no deployment is implied by these results.

Portal coverage checks all ten rectangles and all 71 random outcome slots
against the installed terrain, including walkable, distinct party arrivals
and movement packets for both leader and member. Rejection cases cover a
dead leader, member-only activation, missing powder and powder outside the
first 60 slots. The +4 hidden passage test verifies arrival at Shadow and
retry after a persistence failure.

Freyja coverage checks that generator `5775` already exists during +6
preparation, and that the actual NPC publication carries head `51` and
merchant `9`. A 16-byte `0x3D1` confirmation passes through inbound validation
and world dispatch, deducts 50 million gold, lowers the target to 50 and
publishes the committed gold update. Member donations, insufficient funds
and repeated confirmations do not change the balance. The existing rollback
test separately checks persistence failure and retry.

The native gold prompt route is statically traced through `FUN_0045ee28`
(head 51, merchant 9, coin mode 7) and `FUN_004662c5` (16-byte `0x3D1`,
amount at offset 12), and is connected in the active client source. This is
an amount-entry panel used for the room donation, not a separate roulette
window. Static tracing and server tests do not prove that the installed
client displayed or submitted that panel in a live session.

Repository-wide checks have unrelated existing failures: the research
validator reports a missing `Gaps` section in
`.agents/research/client748/flows/combat/persistent-buff-visuals.md` (the new
environment-effect record passes). The layout validator reports
`SOURCE/CLIENT/client748/dumps/TMProject748_STACK_OVERFLOW_AUDIT_2026-10-17.md`,
`SOURCE/CLIENT/TMProject748/build/` and
`SOURCE/CLIENT/client748/dumps/crash-monitor-p31348.log` outside their permitted
locations. These pre-existing files were preserved; the documentation index
was updated successfully. These failures are not gameplay acceptance.

Cleanup limitation: execution policy rejected deletion of
`C:\Users\xereca\Documents\PROJETOS\wyd-go\build\rune-track759\import`.
Its 32 disposable import files remain in the sanctioned ignored build root;
no alternative deletion mechanism was attempted. They are not runtime inputs.

Still pending: launch the exact installed client/server artifacts and play
each room with multiple parties; verify leader/member/public-observer
visibility, incremental spawns/deaths, objective AI paths, merchant-9 donation
prompt, portal and floor visuals, all reward routes, scene transitions,
disconnect/relogin behavior and final exit. Automated tests are not
`CLIENT_TESTED`, and no gameplay acceptance is inferred from them.
