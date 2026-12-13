# Gameplay bug register

Reviewed on 2026-12-04. This register owns the current status of each `BUG` ID.
Use [current state](current-state.md) for release identity and launch gates.

## Queue

The owner closed the visual review on 2026-12-04 and confirmed all corrections
in that round. **CLIENT-TESTED (owner visual acceptance).** The
[48202 receipt](../.agents/research/release-history.md#patch-48202) records the
release-level result. The rows track individual reports and remaining technical
checks. The evidence sections preserve the state observed on their dates.

The [November client audit matrix](../.agents/research/client748-audit-reconciliation-2026-11-26.md)
tracks engineering findings by their original IDs. The register keeps the
player reports and their field acceptance. Scene retirement work on C-13 does
not establish a new client result for BUG-013.

See [client source audit corrections](#client-source-audit-corrections)
for dispositions of the November 27 engineering findings and the
[November 30 Direct3D 11 post-migration audit](#direct3d-11-post-migration-audit--2026-11-30).

See [server source audit corrections](#server-source-audit-corrections)
for dispositions from the November 29 emulator audit.

The December 4 follow-up records the [starter items and Sephira exchange](#starter-items-and-sephira-exchange--2026-12-04)
and the [potion stack counter](#bug-055--potion-bar-counts-basic-stacks-as-one).

Priority is provisional: P1 blocks an encounter or loses essential session
state; P2 affects feedback, presentation, or behavior requiring diagnosis.
The rows are grouped by affected flow, not permission to abandon work already
in progress. No publication or restart is authorized by this register.

| ID | Priority | Issue | Current status |
| --- | --- | --- | --- |
| IN-009 | P1 | Separate channel processes share durable instance rows | Source corrected and verified with two local PostgreSQL-backed channel processes. Both channels restored only their own rooms after restart. Legacy row attribution remains a launch check. [Namespace evidence](#in-009--standalone-channels-share-durable-instance-rows) |
| BUG-012 | P1 | FelipeTr Unicorn injury while the HUD shows high HP and C.C. is set to 50% | Published in 7.48.018; included in baseline 7.48.100: publish intermediate mount HP to its owner; update C.C., bars and tooltip without rebuilding appearance. Owner visual acceptance recorded. Exact death sequence remains unlogged. |
| BUG-013 | P1 | Crash returning from field to server selection | Published in 7.48.018: detach retired-scene geometry, discard terminal lists without traversal and avoid dereferencing borrowed focus during destruction. Local client installed. Owner visual acceptance recorded. |
| BUG-014 | P1 | October 30 client stack overflow | Published in 7.48.018: exact patch-48016 image, RTTI and saved stack prove recursive TMScene destruction. No-reentry and bounded collector corrections pass regression checks. Owner visual acceptance recorded. |
| BUG-015 | P2 | Mount food appears to decrease before one equipped hour | Published in 7.48.018; included in baseline 7.48.100: an accepted slot-14 move clears the previous mount's deadline, including moves between ticks. Same-slot and rejected requests preserve the clock. The equipped interval is one hour. Owner visual acceptance recorded. |
| BUG-016 | P2 | Character creation name and click area sit beside the input box | Source corrected and Release build verified. Align the editable control with the drawn box. Owner visual acceptance recorded. [Alignment evidence](#bug-016--character-creation-name-alignment) |
| BUG-017 | P2 | Party invite gives no feedback when the target already has a party | Source corrected: remove the silent client party-flag rejection and let the server return its existing localized already-in-party message. Owner visual acceptance recorded. |
| BUG-018 | P2 | Same-party health bar uses dark green like the local player's | Source corrected: restore the confirmed roster flag after observer creation and InitObject. Existing frame rendering resolves the dark green party color. Owner visual acceptance recorded. |
| BUG-019 | P2 | Same-party characters are not visible on the minimap | Source corrected: restore the yellow party minimap marker when the visible actor is recreated. No new tracking outside visibility was added. Owner visual acceptance recorded. |
| BUG-020 | P2 | Buying a skill also triggers world movement | Source corrected: capture skill and confirmation hit bounds before dispatch; consume the event even if confirmation hides the panel. Owner visual acceptance recorded. |
| BUG-021 | P2 | Slot machine malfunction | Source corrected: clip reel symbols to the three-row viewport and separate the localized bet label and amount. Existing authoritative five-line payout and failure tests pass. Owner visual acceptance recorded. |
| BUG-022 | P2 | Level-quest tickets, misleading refusal and early Elf admission | The published payment uses one ticket per entry (4038–4042). Release `20261121T171126Z` reports missing tickets separately and starts Elf admission at displayed level 321. Automated checks passed. Owner visual acceptance recorded. |
| BUG-023 | P2 | Gold Angel leaves quest rewards in separate slots | Release `20261121T171126Z` includes consumable quest rewards 4117–4121 in Gold Angel loot grouping. Tests cover the five boss drops, an expired fairy, and one-unit consumption in the persistence proposal. Owner visual acceptance recorded. |
| BUG-024 | P2 | Gold coin drops do not auto-convert to currency | Shipped in 7.48.101. Direct monster coin drops use the same catalog and instance coin effects as ground pickup. Credit gold inside the kill transaction. Preserve the coin on the ground at the gold cap. Owner visual acceptance recorded. |
| BUG-025 | P2 | NPC, player and ground-item labels overlap the drop-list window | Reopened after owner screenshots of 7.48.102. Revision 103 shipped gates for both actor render paths and hides existing labels on first open. Build and automated checks passed. The owner approved the local 103 candidate. Post-activation gameplay is unrecorded. |
| BUG-026 | P2 | H (Help) table opens off-center | Revision 104 centers the complete resource root like Quest. Build and automated checks passed. Revision 104 is published. Owner visual acceptance recorded. See the [Help update](client/ui-windows.md#help-commands-and-centering--2026-11-08). |
| BUG-027 | P2 | Drop-list bonus and search mode are unclear | Published in 7.48.102: label base chance, chance with bonus, and the live personal bonus. Mode-specific prompts, no-result guidance, and disabled page controls clarify search state. Build and EN/PT locale checks passed; owner visual acceptance recorded. |
| BUG-028 | P2 | Drop list includes NPC files with no active spawn source | The correction shipped in 7.48.102 and carried forward into 7.48.103. Index enabled generators, encounters, instances, and boss-summon sources. Exclude orphan templates from normal and global-event rows. Go tests and vet passed. Owner visual acceptance recorded. |
| BUG-029 | P2 | Drop-list frame overlaps HUD; footer text and Close leave the artwork | Owner screenshots confirmed the defect in 102. Revision 103 shipped a 620x360 frame, actual HUD bounds, measured text limits, and the existing artwork's Close position. Build and automated checks passed. The owner approved the local 103 candidate. EN/PT and resolution coverage is unrecorded. |
| BUG-030 | P2 | Drop-list close/reopen can retain hidden focus or accept an old reply | Revision 103 releases focus in both keyboard modes and keeps request IDs across resets. Whitespace normalization agrees between localized item matching and the server. Focused automated checks passed. The owner approved the local 103 candidate. Specific lifecycle coverage is unrecorded. |
| BUG-031 | P2 | Fire Tiger mount lacks its native flames | Revision 107 shipped the mount effects. Local 7.48.118 captures show animated flames on the rider and observer mounts in both renderers. See the [mounted combat comparison](client/performance-and-visuals-plan.md#mounted-combat-comparison-2026-11-26). |
| BUG-032 | P2 | An incoming monster hit can display stale player MP | Fixed and tested in client 7.48.114. Owner visual acceptance recorded. |
| BUG-033 | P2 | Castle gates and cannons appear translucent from some positions | The render correction shipped in patch 48117. The Direct3D regression passed. Owner visual acceptance recorded. See the [patch receipt](../.agents/research/release-748117-20261121.json). |
| BUG-034 | P2 | The Character icon is blank in the field menu | Patch 48115 is published. Automated checks passed. Owner visual acceptance recorded. |
| BUG-035 | P2 | Grade-D weapons are missing in item grids and on equipped characters | Source corrected for revision 118. Release/Win32 build and architecture checks passed. Included in the 7.48.2 line. Owner visual acceptance recorded. See the [rendering investigation](client/port-748.md#grade-d-weapon-rendering-2026-11-21). |
| BUG-036 | P2 | Overhead HP/MP strips show combat texture fragments | The DX9 rectangle draw restores texture state. The native DX11 strips stayed solid in the reviewed mounted EN/PT combat frames. See [native mounted combat](client/performance-and-visuals-plan.md#native-mounted-combat). |
| BUG-037 | P2 | The expanded minimap is too small and DX11 can retain missing tiles | Restored the native size in both clients. The native renderer retries unreadable tiles. See the [final DX11 audit corrections](client/performance-and-visuals-plan.md#final-dx11-audit-corrections). |
| BUG-038 | P2 | Fading static objects disappear under the NVIDIA alpha policy | Corrected the native threshold and compared intermediate opacity with DX9. Physical NVIDIA validation is pending. See the [final DX11 audit corrections](client/performance-and-visuals-plan.md#final-dx11-audit-corrections). |
| BUG-039 | P3 | The native renderer ignores the DXT texture setting | Both clients honor the launcher setting. See [texture validation](client/performance-and-visuals-plan.md#final-dx11-audit-corrections). |
| BUG-040 | P2 | Items cannot move into the final six visible Cargo cells | Source corrected. Enable all 126 cells. PostgreSQL item moves verified. Owner visual acceptance recorded. [Cargo evidence](#bug-040--final-cargo-cells-reject-item-moves) |
| BUG-041 | P2 | A bright white effect obscures the player after an incoming hit | Source corrected. Limit the size, opacity, and duration of the incoming-hit effect. Owner visual acceptance recorded. [Impact evidence](#bug-041--white-flash-on-incoming-hit) |
| BUG-042 | P2 | Players above level 35 can enter the Training quest area | Source corrected. Restore the player's last allowed position when the server rejects the entry step. Owner visual acceptance recorded. [Training evidence](#bug-042--training-quest-area-admits-players-above-level-35) |
| BUG-043 | P2 | The player shop gives no usable insufficient-gold or self-purchase notice | Source corrected. Send the purchase rejection in the buyer's channel language. [Purchase notices](#bug-043--player-shop-insufficient-gold-notice) |
| BUG-044 | P3 | Occupied player-shop slots have the same background as empty slots | Source corrected. Shade occupied listings under the item icon. [Slot shading](#bug-044--player-shop-occupied-slot-shading) |
| BUG-045 | P3 | The red auto-attack bar starts off | Source corrected. Enable auto-attack and show its bar on field entry. [Auto-attack default](#bug-045--auto-attack-default) |
| BUG-046 | P3 | The second skill slot shows an icon while empty | Asset corrected. Remove the assigned grid texture. [Skill slot](#bug-046--empty-skill-slot-icon) |
| BUG-047 | P3 | Kibita hides the citizenship fee on refusal | Source corrected. Show the configured fee when gold is insufficient. [Citizenship fee](#bug-047--kibita-citizenship-fee) |
| BUG-048 | P3 | Perzen gives a generic item error | Source corrected. Name the sphere in the player's channel language. [Perzen prompt](#bug-048--perzen-sphere-prompt) |
| BUG-049 | P2 | GodGovernment has no service | The 7.48 client confirms a 100 Kill Point cost. The exact 7.48 server reward remains unverified. [Service evidence](#bug-049--godgovernment-service) |
| BUG-050 | P2 | Regional merchants lack fairy flashes and alchemy writs | Stock corrected locally. [Merchant evidence](#bug-050--regional-merchant-stock) |
| BUG-051 | P3 | Ehre and Aylin show displaced costs | Asset and captions corrected. [Artisan costs](#bug-051--artisan-cost-labels) |
| BUG-052 | P3 | Overhead resource fill extends past its frame | Bound the HP, MP, and mount fill to the panel. [Resource bars](#bug-052--overhead-resource-bar-bounds) |
| BUG-053 | P2 | Berialguard darkness makes the scene flash | Keep the aura active across render passes. Owner visual acceptance recorded. [Berialguard aura](#bug-053--berialguard-aura-flickers) |
| BUG-054 | P2 | Trainer II grants +7 and the Orc Emblem grants gold and EXP | Source corrected with +6 weapon bonuses and the one-time amulet. [Training rewards](#bug-054--training-camp-rewards) |
| BUG-055 | P3 | The potion bar counts a basic stack as one | Source corrected. Count the units in each HP and MP stack. [Potion counter](#bug-055--potion-bar-counts-basic-stacks-as-one) |
| BUG-056 | P2 | The Erion war tower appears outside combat | Source corrected. Reserve the legacy tower at the event anchor. [Tower evidence](#bug-056--erion-war-tower-spawns-outside-combat) |
| BUG-057 | P2 | The Erion tower arena blocks public walking | Source corrected. Allow public movement through the arena. [Movement evidence](#bug-057--erion-tower-arena-blocks-public-walking) |
| BUG-058 | P3 | Kefra Guard appears at full monster size | Corrected locally. Apply the miniature scale to face 363. [Guard scale](#bug-058--kefra-guard-size) |
| BUG-059 | P2 | Two Kefra bosses spawn in the public hall | Corrected locally. Keep one generator under the weekly reset. [Spawn evidence](#bug-059--duplicate-public-kefra-spawn) |
| BUG-060 | P3 | Redundant public Hazling and GargulaFogo groups | Corrected locally. Keep one copy of each identical group. [Regional spawn review](#bug-060--redundant-public-monster-groups) |
| BUG-061 | P3 | Monster labels expose template markers and conflicting spellings | Corrected locally. Use canonical visible labels and the shared Krill template. [Monster labels](#bug-061--monster-labels-expose-template-markers) |
| BUG-062 | P2 | Monsters stop patrolling near dead or hidden players | Active on both channels. In-game acceptance pending. [Monster patrol](#bug-062--monsters-stop-patrolling-near-dead-or-hidden-players) |
| BUG-063 | P2 | Resizing the game can leave a narrow view with empty space | Window creation and fullscreen return use the fixed launcher size. [Window sizing](#bug-063--game-window-size) |
| BUG-064 | P2 | A dead mortal below level 35 returns to town | Restart uses the Training Camp birth point while the character qualifies. [Training revival](#bug-064--training-camp-revival) |
| BUG-065 | P2 | Carb Invasor hits too hard against 700 defense | Corrected locally. [Monster physical damage](#bug-065--monster-physical-damage) |
| BUG-066 | P2 | The cape trial misses the reset and quest items drop too rarely | Corrected locally. [Quest cycle and drops](#bug-066--quest-cycle-and-drops) |
| BUG-067 | P2 | Double hits apply Roast Chicken only once | Corrected locally. [Courage per hit](#bug-067--courage-per-hit) |
| BUG-068 | P2 | Five quest items block trade and sale | Catalogs corrected locally. [Quest item trade](#bug-068--quest-item-trade) |
| BUG-069 | P2 | Trainer II accepts advanced weapons and gives physical damage to Glaive | Corrected locally. [Starter weapons](#bug-069--starter-weapons) |
| BUG-070 | P2 | Beginner buff NPCs show numbered template names | Active on both channels in 7.48.205. [Carbunkle labels](#bug-070--carbunkle-labels) |
| BUG-071 | P2 | Chefe Orc spawns inside the Training Camp | Active on both channels in 7.48.205. [Training Camp orcs](#bug-071--training-camp-orcs) |
| BUG-072 | P2 | Entering view plays a teleport effect on nearby players | Corrected locally. [Player view entry](#bug-072--player-view-entry) |
| BUG-073 | P2 | A missing target field prevents loading the skill catalog | Corrected locally. [Skill catalog](#bug-073--skill-catalog) |

### BUG-073 — Skill catalog

2026-12-13. `MODERNIZACAO_COMPATIVEL`. The loader rejected line 80 with
22 columns. Restore target type 0 for `Another_Soul` (ID 79), retaining
58 MP and delay 6. Synchronize [skill mana costs](client/combat-control.md#skill-mana-costs)
across both catalogs.

**AUTOMATED TESTED.** The loader accepts all 104 rows. The regression checks
each base cost against the client asset. Only the 28 intended mana fields
changed. In-game acceptance remains pending.

### BUG-072 — Player view entry

2026-12-12. `MODERNIZACAO_COMPATIVEL`. The server sent `ActionStop` with
`Effect=1` for each new player snapshot. The client handles that action
as a warp. [Player visibility](server/operations.md#systems) now sends the
position, vitals and any remaining walk without a teleport action.

**AUTOMATED TESTED.** Both regression tests reproduced the extra action
before the change. The corrected server passed boundary crossing, recovery
by ID, reentry, queue retry and revival checks. A real teleport plays once
for the traveler on both connections. In-game visual verification is pending.

### BUG-071 — Training Camp orcs

2026-12-12. `MODERNIZACAO_COMPATIVEL`. Two imported `Orc_Chief2` groups
used radius 8 at (2085, 1938) and (2125, 1936). Both centers have the
training attribute. The second group covers the reported (2120, 1940).
Remove only these [Training Camp groups](server/data-layout.md#training-camp-and-starter-weapon-exchange).
The castle already has a separate boss with the same visible name.

**AUTOMATED TESTED.** The shared population retains one gate boss at
(2533, 2157). Neither chief template has a route in the Training Camp.
The data suite and population startup test passed. In-game acceptance is pending.

### BUG-070 — Carbunkle labels

2026-12-12. `MODERNIZACAO_COMPATIVEL`. The six buff templates lacked an
explicit label. Set their visible name to `Carbunkle` and retain the internal
service keys. The [shared population](server/data-layout.md#launch-population)
adds a stationary buff point near Kibita.

**AUTOMATED TESTED.** The terrain and generator checks passed at (2130, 2102).
Two observers received the correct name on creation, recovery and reentry.
Clicking the new template applied all four buffs. In-game acceptance is pending.

### BUG-063 — Game window size

`MODERNIZACAO_COMPATIVEL`. The previous frame allowed edge dragging and
maximization. Create and restore the window with the same fixed frame. Reject
the Windows Size and Maximize commands. Use the launcher resolution for
the client area. [Window behavior](client/launcher.md#game-window-size)

**AUTOMATED TESTED.** Release x86 and the window source checks passed.
In-game drag, minimize, and fullscreen return checks remain pending.

### BUG-064 — Training Camp revival

`MODERNIZACAO_COMPATIVEL`. The login policy already uses the training birth
point below level 35. Apply that destination to death recall through the
existing server transition. Level 35 and above use city or guild recall.
[Training Camp contract](server/data-layout.md#training-camp-and-starter-weapon-exchange)

**AUTOMATED TESTED.** The server suite covers levels 34 and 35, living
recall, and revival after successful persistence. A rejected or indeterminate
write leaves the corpse in place. The focused race run passed.

### BUG-065 — Monster physical damage

2026-12-12. `MODERNIZACAO_COMPATIVEL`. The server added `STR/2 + DEX/4 + level`
to every physical hit. This added 262 attack to both Carb Invasor variants.
Use the [current attack](SCORE.md#monster-physical-damage) for each hit.

**STATICALLY VERIFIED.** The supplied TMSRVIN 7.59 routine at `0x4DECC0`
passes current attack to `0x4B71F0`. The score builder at `0x4BB4C0`
excludes face 231 from the player attribute bonus. This evidence covers
the supplied server build only.

**AUTOMATED TESTED.** At 700 defense, the two templates previously dealt
209–233 and 110–123 damage. `TestCarbInvasorPhysicalDamageAgainst700Defense`
checks that each of the 12 rolls removes 1 HP for both templates.
The restored Hell Gate v2 simulation now takes 209 full-contact rounds
at 24 damage per Skeleton hit. The current v3 encounter has separate tests.
In-game acceptance remains pending.

### BUG-066 — Quest cycle and drops

2026-12-12. `MODERNIZACAO_COMPATIVEL`. The cape room lacked a reset zone.
The slot rules also gave different chances to duplicate quest items.
Use the [shared timer and fixed percentages](server/data-layout.md#quest-item-drops-and-trade).

**AUTOMATED TESTED.** The level 116 test covers entry, the 599-second
boundary and recall at 600 seconds. The drop test checks all 100 outcomes
for each of 11 templates and compares the displayed chances.

### BUG-067 — Courage per hit

2026-12-12. `MODERNIZACAO_COMPATIVEL`. Apply the
[PvE bonus](SCORE.md#roast-chicken-and-double-hits) before doubling damage.
The old calculation added Courage once to the combined attack.

**AUTOMATED TESTED.** With 400 attack and 400 defense, the fixed roll
gives 1,198 per hit and 2,396 total. A successful minimum magic hit deals
2,001. Without Courage, a double hit repeats the full 1,000 damage.

### BUG-068 — Quest item trade

2026-12-12. `MODERNIZACAO_COMPATIVEL`. Remove the static trade lock for
[items 4038 through 4042](server/data-layout.md#quest-item-drops-and-trade)
in the server and all three client catalogs. Preserve instance bindings.

**AUTOMATED TESTED.** Player trades, shop purchases, merchant sales,
bound item rejection, EN and PT item records and checksums passed.
The release build compiled. Windows crash capture checks blocked local
installation. In-game acceptance remains pending.

### BUG-069 — Starter weapons

2026-12-12. `MODERNIZACAO_COMPATIVEL`. Trainer II checked staff motion
and accepted any weapon. Apply the [starter weapon rules](server/data-layout.md#training-camp-and-starter-weapon-exchange)
to future rewards. Leave previously saved items unchanged.

**AUTOMATED TESTED.** The installed catalog admits 14 weapons. Glaive
(847) receives +6 and 24 magic. Tests cover displayed levels 34 and 35,
the initial equipment of all classes, stronger bonuses, rejected inputs,
key retention and quest progress. PostgreSQL reload preserved the weapon
identity and magic bonus after the Unicornio exchange. The race run passed.

## Server source audit corrections

The November 29 audit covers emulator source at `95276538c09099b2e734415976987c6c707b4964`.
Keep its original findings and coverage as historical evidence. Record the
current disposition here after checking each ID against the worktree.

### High severity

| ID | Disposition | Changed flow and evidence | Validation |
| --- | --- | --- | --- |
| SE-001 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `celestial_capsule.go`, `critical_persistence_live_mutation.go`. Validate the empty selected slot and sidecar deletion proposal. Keep the selected identity through acknowledgement, then install the cleared slot and remove world ownership. | **STATICALLY VERIFIED. AUTOMATED TESTED** for commit with local PostgreSQL, certified rejection, admission failure, retry and disconnect during the write. **CLIENT-TESTED** pending. |
| CH-002 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `channel_wars.go`. Use the same citizenship rule for a shared cluster and configured remote channel peers. Preserve legacy single-channel admission. | **STATICALLY VERIFIED. AUTOMATED TESTED** for tower combat and medal eligibility in both topology configurations. **CLIENT-TESTED** pending. |
| GW-001 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `critical_persistence_guild_wars.go`. The committed start is a retryable intent until the tower exists. Keep the original deadline and publish the start after placement. | **STATICALLY VERIFIED. AUTOMATED TESTED** for blocked placement cells, ID exhaustion, restart, late acknowledgement and certified rejection. Recovery creates one tower. **CLIENT-TESTED** pending. |
| CE-001 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `colosseum.go`, `critical_persistence_kill_rewards.go`, `generator_respawn.go`, `world.go`. Close the arena on time and retain unpublished deaths through settlement. Rejection removes an expired mob. Commit grants the reward once and suppresses respawn. | **STATICALLY VERIFIED. AUTOMATED TESTED** for delayed commit, certified rejection and unrelated instance expiry. **CLIENT-TESTED** pending. |

### Login and entry

| ID | Disposition | Changed flow and evidence | Validation |
| --- | --- | --- | --- |
| HS-001 | Corrected locally. `EXTENSAO_COORDENADA`. | `source_client.go`, `PlayerMobName.h`, `TMFieldScene*.cpp`. The owner and observer receive the tagged thirteenth letter with the existing CP and PvP fields. An untagged player name uses the existing prefix. | **STATICALLY VERIFIED. AUTOMATED TESTED** for distinct names with the same prefix, CP, wire layout and the client decoder. **CLIENT-TESTED** pending for owner and observer displays. See the [field name contract](client/inventory-stack-and-cp-contract.md#player-display-names-in-the-field). |
| HS-002 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSelectCharScene*.cpp`, `critical_persistence_entry_test.go`. Lock selection during a manual request. Apply the confirmed slot and its guild before opening the field. A confirmed channel transfer uses the same slot and guild fields. | **STATICALLY VERIFIED. AUTOMATED TESTED** for the server confirmation and client transition guards. **CLIENT-TESTED** pending for entry with different guilds across slots and channel transfer. See the [entry confirmation](login-dispatch.md#character-entry-confirmation). |
| HS-003 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `source_client.go`. The confirmation projects slots 4–19 into its second shortcut segment. The client combines the two segments, then applies the complete update. | **STATICALLY VERIFIED. AUTOMATED TESTED** with twenty distinct slots through world entry. **CLIENT-TESTED** pending for the first visible frame. See the [wire catalog](wire-opcode-catalog.md#current-dispatch). |
| HS-004 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `security.go`, `handlers.go`, `login_replacement.go`. Keep the authentication phase while a former owner settles and through the fresh account read. A disconnect removes its own waiting request. | **STATICALLY VERIFIED. AUTOMATED TESTED** for waiting, fresh admission, timeout, disconnect, sanction changes and shutdown. **CLIENT-TESTED** pending. See the [W2 entry contract](server/server-correction-plan.md#w2--login-entry-and-authentication-capacity). |

### Player movement

**MV-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`security.go`, `player_movement.go`, and `terrain_route_heights.go` share one
diagonal step rule for route admission, reconstruction, and execution. One
orthogonal step from the origin must be walkable within the height limit.
The `CS-120` record supplies the corresponding client rule. See the
[movement contract](wire-opcode-catalog.md#current-dispatch).

**AUTOMATED TESTED.** Both blocked sides and unreachable side heights reject
the diagonal. A reachable side and flat terrain permit it. A terrain change
invalidates reused prefixes and stops queued movement before displacement.
The focused packages, full Go suite, `go vet`, layout, and local links passed.
The local route benchmark kept one allocation per operation. See
`build/server-audit-fixes/` for `mv-001-revision.txt`, `mv-001-before.log`,
`mv-001-{focused,full,vet,layout}.log`, and `mv-001-benchmark-{before,final}.log`.
**CLIENT-TESTED** pending for walking near walls and height changes.

### Party HP display

**PT-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`internal/wire/codec.go` uses the maximum HP to scale both display values.
Small pools keep their exact values. Larger pools fit the positive signed
range, and the current value stays bounded by the projected maximum.
See the [party packet contract](wire-opcode-catalog.md#current-dispatch).

**AUTOMATED TESTED.** Both invitation and roster frames preserve exact
values at the threshold. The tests cover a split threshold, half HP, full
HP, and zero HP at the stat cap. The game test verifies the invitation
from the normal party handler. The wire suite, focused game tests, and `go vet`
passed. See `build/server-audit-fixes/` for `pt-001-revision.txt` and
`pt-001-{before,wire,game,vet}.log`.
**CLIENT-TESTED** pending for the party health bar.

### Persistence and account directory

| ID | Disposition | Changed flow and evidence | Validation |
| --- | --- | --- | --- |
| CO-001 | Suspicion confirmed and corrected locally. `MODERNIZACAO_COMPATIVEL`. | `critical_persistence_sidecar_consumables.go`, `counters.go`. Recalculate the score for the Elite cape before saving and before a closed session's final snapshot. Restore the prior score after a synchronous rejection. | **STATICALLY VERIFIED. AUTOMATED TESTED** with held acknowledgement, full and partial HP, final snapshot, fresh entry, rejection and repeated use. The fresh entry restored the correct values in both before-fix cases. **CLIENT-TESTED** pending. See the [score contract](SCORE.md#authority). |
| PE-001 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `postgres.go`, `postgres_instance_rows.go`, `postgres_guild_rows.go`. Use the same sequence for export freshness and queue order. Keep the highest pending sequence per artifact. | **STATICALLY VERIFIED. AUTOMATED TESTED** for both rollback singletons and the single-process `Guilds.txt` export with a full queue. The file test also covers a write failure followed by a successful current export. See the [W8 storage contract](server/server-correction-plan.md#w8--p10-finer-instance-and-guild-ownership). |
| PE-002 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `postgres_critical_transaction.go`. Apply one reconciliation deadline to pool acquisition, status queries and retry delays. Keep the XID and the original unknown result on timeout. | **STATICALLY VERIFIED. AUTOMATED TESTED** with PostgreSQL for exhausted pool, slow second query, unknown outcome and both terminal outcomes. See the [W4 contract](server/critical-persistence-plan.md#w4-durable-record-decision-2026-11-01). |
| PE-004 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `postgres.go`, `internal/webadmin/`, `AccountDirectory.astro`, `openapi.yaml`. Accept 13 characters for search across the form, HTTP and database. Keep the 12-character cursor limit. | **STATICALLY VERIFIED. AUTOMATED TESTED** for HTTP bounds and a PostgreSQL lookup of two full names sharing a 12-character prefix. Manual staff-console acceptance pending. See the [staff operations contract](server/staff-operations.md#account-page-and-saved-items). |

The before-fix logs in `build/server-audit-fixes/` record the stale
retained score, the overwritten export requests, the over-budget pool wait,
and the rejected full-name searches. Filtered `go test -p 1` runs with the
disposable PostgreSQL database passed in `persistence-reliability-focused.log`
and `account-directory-focused.log`. The full Go suite (`go test -p 1
./... -count=1`), `go vet ./...`, and focused race tests in `game`, `store`,
and `webadmin` passed. See `persistence-reliability-{full,vet,race}.log`.
The portal passed `npm run generate`, `npm run check`, `npm run build`,
and `npm test` (117 tests).

### Startup validation

| Audit ID | Disposition | Change | Evidence |
| --- | --- | --- | --- |
| BO-001 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `cmd/server/main.go`, `world.go`, `npc_definitions.go`, `boss_spawn.go`, `corrupted_crystal.go`. Validate both worlds and reserve game listeners before fencing PostgreSQL. Restore authoritative state after the fence. | **STATICALLY VERIFIED. AUTOMATED TESTED** with a real incumbent PostgreSQL connection, invalid NPC roles, an occupied second port, and a valid replacement followed by a graceful shutdown. See the [W4 startup order](server/server-correction-plan.md#d2-ambiguous-commit-and-restart-safe-ownership). |
| BO-002 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `cmd/server/main.go`. Parse once, select the last parsed config path, and apply explicit overrides to the selected file. | **STATICALLY VERIFIED. AUTOMATED TESTED** for both flag prefixes and forms, repetition, overrides, malformed flags, and the argument boundary. See [build and integration](build-and-integration.md#server). |
| BO-003 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `server_config.go`, `cmd/server/main.go`. Check group staging on configured and effective addresses. Confirm loopback on the bound sockets. | **STATICALLY VERIFIED. AUTOMATED TESTED** for a public primary override, a public second listener, and a loopback pair. See [server operations](server/operations.md#run-the-load-test). |

`build/server-audit-fixes/bootstrap-before.log` shows the two candidate failures
that ended the incumbent connection. It also records the CLI and loopback
failures. The same startup scenarios passed in `bootstrap-entry.log`.
The full Go suite with PostgreSQL, focused race tests, `go vet`, and the
Linux amd64 build passed. See `bootstrap-full.log`, `bootstrap-race.log`,
`bootstrap-vet.log`, and `bootstrap-linux-build.log` in the same directory.
Linux service and game-client acceptance are pending.

### W9 process replacement

**CL-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`postgres_account_leases.go`, `postgres_channel_tickets.go`, `account_leases.go`,
and `cmd/server/main.go` tie renewals, login claims, and account writes to the
registered generation. Shutdown joins the heartbeat before releasing leases.
See the [W9 process contract](server/server-correction-plan.md#w9-phase-1-status--account-leases-2026-11-01-source-only).

**AUTOMATED TESTED.** `build/server-audit-fixes/lease-generation-before.log`
records renewal, plain login, ticket consumption, and account writes by a
replaced process. The PostgreSQL regression in `lease-generation-entry.log`
rejects all four, preserves channel 2's backend and existing lease, and admits
a new account on channel 2. `lease-generation-peer-recovery.log` repeats the
replacement with a stale peer heartbeat. The peer renews and claims again.
`lease-generation-takeover.log` verifies old snapshots across two processes.
The real server entry point exits when replaced and clears its generation
after a normal shutdown. The full Go suite with PostgreSQL, focused race tests,
`go vet`, and the Linux amd64 build passed. See `lease-generation-final-full.log`
and `lease-generation-final-race.log`.

The overlap test on PostgreSQL 18.6 started a replacement for channel 1 while
both channels served TCP sessions. The old process lost its generation and
lease and exited cleanly. The replacement admitted the original account.
Channel 2 kept its session and lease and admitted a new account during the
transition. See `cl-001-overlap/verification.log`,
`cl-001-requested-postgres.log`, and `cl-001-cl-002-requested-race.log`
under `build/server-audit-fixes/`. **CLIENT-TESTED** pending.

**CL-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`channel_migration.go`, `critical_persistence.go`, and `postgres_channel_tickets.go`
reserve the ticket before the final save and activate it for 30 seconds after
the commit. The actor queues the packet within 14 seconds of command ingress.
This leaves time for delivery and disconnect within the client's 15-second
window. A failed activation or late completion keeps the live source session.
See the [ticket contract](server/server-correction-plan.md#w9-phase-2-status--durable-channel-tickets-2026-11-01-source-only).

**AUTOMATED TESTED.** `channel-ticket-lifetime-before.log` records the expired
ticket rejection. `channel-ticket-focused.log` covers the held PostgreSQL
commit, activation after the reservation expires, destination entry with saved
gold, single use, source lease loss, and late actor completion. It also covers
the v20 upgrade and the existing packet layout. `channel-ticket-rollback.log`
verifies that rollback retains active tickets and clears pending reservations.
The full Go suite with PostgreSQL, focused race tests, `go vet`, and the Linux
amd64 build passed. See `channel-ticket-full.log` and `channel-ticket-race.log`.

A TCP test on PostgreSQL 18.6 held the account row during the final save.
The source delivered the ticket after the commit and closed the connection.
The destination entered the character, acquired the lease, and refused a
replayed ticket. See `cl-001-overlap/transfer-verification.log`,
`cl-002-requested-postgres.log`, and `cl-001-cl-002-requested-race.log`
under `build/server-audit-fixes/`.
**CLIENT-TESTED** pending.

### Instance shutdown and disconnect

| ID | Disposition | Change | Evidence |
| --- | --- | --- | --- |
| SD-001 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `shutdown.go`, `critical_persistence_instances.go`. Save dirty unreserved runtime rows. Keep the whole-aggregate fence and report unresolved writes. | **STATICALLY VERIFIED. AUTOMATED TESTED** with dirty rows in both channels and a quarantined room. PostgreSQL kept the fenced row and saved healthy rows. Whole-aggregate dirt stayed fenced. |
| SD-002 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `critical_persistence_lifecycle.go`, `critical_persistence_instance_departure.go`. Release a public-map session after its account save. For room members, acknowledge the affected rows before releasing ownership. | **STATICALLY VERIFIED. AUTOMATED TESTED** for public and peer-channel disconnect, shared runtime IDs, delayed acknowledgement, repeated disconnect, certified rejection and unknown outcome. **CLIENT-TESTED** pending. |

See the [W8 instance contract](server/server-correction-plan.md#w8--p10-finer-instance-and-guild-ownership).
The before-fix and focused PostgreSQL results are in
`build/server-audit-fixes/instance-shutdown-isolation-before.log` and
`instance-shutdown-isolation-focused.log`. The full Go suite with PostgreSQL,
focused race tests, and `go vet` passed. See `instance-shutdown-isolation-full.log`,
`instance-shutdown-isolation-race.log`, and `instance-shutdown-isolation-vet.log`.

### Instance catalog and restore

| ID | Disposition | Change and evidence |
| --- | --- | --- |
| DA-002 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `volatiles.go`, `volatile.go`, `instance_state.go`. **STATICALLY VERIFIED. AUTOMATED TESTED.** Reject conflicting layouts across named templates and every ticket source. Restore the exact `ConfigID` and preserve `RuntimeID`. Accept a legacy runtime key only when one layout matches. |
| DA-003 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `volatiles.go`. **STATICALLY VERIFIED. AUTOMATED TESTED.** Normalize mode, finish policy, state machine, and group keys before validation. Preserve group case. Verify required groups, distinct groups, and Rune Track stage validation. |

See the [data contract](server/data-layout.md) and `build/server-audit-fixes/`
for `instance-catalog-revision.txt`, `instance-catalog-repro.log`, and
`instance-catalog-focused.log`. The restore test loads split server data and
checks an exact default layout, a unique legacy key, and an ambiguous key.
The full Go suite passed with PostgreSQL 18.6. `go vet ./...`, layout, and
local links passed. See `instance-catalog-full.log` and
`instance-catalog-layout.log`.
**CLIENT-TESTED** pending for re-entry after an instance restore.

**HG-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`hell_gate_lifecycle.go` and `hell_gate_reward.go` checkpoint a successful
defense and its online character UIDs before they settle EXP. `instance_state.go`
restores only the pending reward and exit grace. The origin channel holds
deferred claims and commits each removal with the matching account update.
PostgreSQL reads all instance rows in one snapshot. A revoked generation
cannot restore a paid claim through an instance-only save. See the
[Hell Gate lifecycle](server/operations.md#systems).

**AUTOMATED TESTED.** PostgreSQL 18.6 preserved the pending defense across
process replacement and rejected settlement without a matching account lease.
A retry paid the present recipient. The absent recipient received EXP on return.
The peer channel kept its row. A restart after commit restored exit grace and
queued no second payment. The synchronous test excluded an offline member and
restored a proven reward after removal of its room template.
The focused race tests, full Go suite, `go vet`, layout, and local links passed.
See `build/server-audit-fixes/hell-gate-pending-defense-before.log` and
`hell-gate-reward-{revision.txt,race.log,full.log,vet.log,layout.log}`.
**CLIENT-TESTED** pending for delayed EXP feedback and room exit.

**HG-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`hell_gate_population.go` adds each replacement to the defense roster before
recomputing activation and publishing the mob. See the [Hell Gate lifecycle](server/operations.md#systems).

**AUTOMATED TESTED.** The original code left a distant replacement asleep.
After the fix, configured near and far anchors each produced one active
replacement that could target Dionys with stationary players. The focused
race test passed. See `build/server-audit-fixes/hg-002-before.log`,
`hg-002-rt-003-final-race.log`, and `hg-002-rt-003-revision.txt` in that directory.
The game and server command packages, `go vet`, layout, and local links
passed. See `hg-002-rt-003-{packages,vet,layout}.log` in the same directory.
**CLIENT-TESTED** pending for replacement movement in a live defense.

### Instance stage transitions

**IN-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`item_instances.go` restores the old stage with the player positions before submission.
`world.go` shares the prepared entity ID reservation between summons and room waves.
The actor installs the wave and publishes the room after acknowledgement.
Big Cube opens its next question with the full answer window after acknowledgement.
See the [W8 instance contract](server/server-correction-plan.md#w8--p10-finer-instance-and-guild-ownership).

**AUTOMATED TESTED.** The regression reproduced the new stage and mob in live
state during the blocked write. After the fix, a delayed commit publishes the
wave once. Certified rejection restores retry eligibility. An unknown outcome
isolates the room and accounts. The PostgreSQL 18.6 case commits the account
write, leaves Cube process-local, and preserves the same runtime key on the
peer channel. See `build/server-audit-fixes/in-001-{before.log,focused.log,revision.txt}`.
The full Go suite with PostgreSQL, focused race checks, `go vet`, layout, and
local links passed. See `in-001-{full,race,vet,layout}.log` in the same directory.
**CLIENT-TESTED** pending for the next-stage display and question prompt.

**IN-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`instance_quiz_cutoff.go` records each live character's choice at the deadline.
`world.go`, `player_movement.go`, and `critical_persistence_owner.go` capture
due choices before movement and completion effects. `item_instances.go` and `big_cube.go` reuse
the choices when the queue refuses or the store rejects an answer write.
See the [question timing contract](protocol/instance-question.md).

**AUTOMATED TESTED.** Cube and Big Cube kept the cutoff choice across a full
queue and a certified rejection. Steps due at the deadline counted even when
the next tick, packet, or write completion arrived late. Movement that crosses
the cutoff during dispatch also preserves the choice. In the PostgreSQL 18.6
case, a prior write held the room key through the deadline. The later answer
write persisted EXP from the cutoff choice after the player left that tile.
See `build/server-audit-fixes/in-002-{before.log,movement-crossing-before.log,final-focused.log,revision.txt}`.
The first full run reproduced the movement crossing. The final version passed
the complete game and server packages with PostgreSQL, the focused race checks,
`go vet`, layout, and local links. Every other package passed the full run.
See `in-002-{full,final-packages,final-race,final-vet,layout}.log`.
**CLIENT-TESTED** pending for the panel close and EXP feedback in the game.

**IN-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`critical_persistence_instance_reward.go`, `instance_state.go`, and
`water_ground_reward.go` keep the scroll in the channel runtime row when
the leader's Carry is full. Room closure retains the claim until expiry or
pickup. `critical_persistence_ground.go` removes the claim in the same
transaction that credits the account. See the [Water recovery contract](server/ground-items.md#water-scroll-recovery).

**AUTOMATED TESTED.** The baseline restored the completed room without its
scroll. PostgreSQL 18.6 rolled back the grant and the pickup on a late write
failure. Restoring World before grant acknowledgement recovered the original
scroll once. A second restore after room closure recovered it in the public
world. After the pickup commit, the account held that UID and restore found
no drop. A repeat pickup did not start another write. The focused race test
also covered expiry and retry after a blocked placement. See
`build/server-audit-fixes/in-003-{before.log,final-race.log,revision.txt}`.
The full Go suite, `go vet`, layout and local links passed. See
`in-003-{full,vet,layout}.log` in the same directory.
**CLIENT-TESTED** pending for scroll appearance and pickup after restart.

**IN-005. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`item_instances.go` retries completion of a cleared room with no combat
deadline. Expired combat, room, and schedule deadlines still take precedence.
See the [Cube room contract](protocol/instance-question.md#regular-mystic-and-arcane-cube-rooms).

**AUTOMATED TESTED.** The final monster kill left the room open in both baseline
cases. The fixed tick retried after a full queue and a certified rejection.
The accepted completion started one exit grace period. Focused race checks
also preserved combat and hard expiry. See
`build/server-audit-fixes/in-005-{before.log,race.log,revision.txt}`.
The game and server command packages, `go vet`, layout, and local links
passed. See `in-005-{packages,vet,layout}.log` in the same directory.
**CLIENT-TESTED** pending for final Cube exit after a delayed write.

### Rune Track objectives

**RT-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`rune_track.go`, `rune_track_reward.go`, `item_instances.go`, `uxmal.go`, and
`world.go` keep party retries independent. At minute 15 the room ends combat,
removes its population, and lets ready members exit while busy members wait.
An ungranted reward follows the character UID for the lifetime of the process.
See the [Rune Track contract](server/rune-track.md#schedule-admission-and-lifecycle).

**AUTOMATED TESTED.** Blocked maze terrain reproduced starvation of a second
party and the room update. PostgreSQL 18.6 held one account row while another
member exited and received a rune. A certified ledger rejection removed two
unpublished drops and preserved the claim. The next attempt published the two
protected drops once. Rejected writes also rotated the next party and freed
the deferred population update. See
`build/server-audit-fixes/rune-track-settlement-{before,postgres,race,full,vet,layout}.log`
and `rune-track-settlement-revision.txt` in that directory.
All packages passed across the full Go run and the isolated retry. The full
run received SQLSTATE `57P01` during `cmd/server` startup. That package passed
against a separate PostgreSQL 18.6 database. See
`rune-track-settlement-server-retry.log` in the same directory.
The RT-001 integration gate found a dependency on RT-003. A population retry
could create the Shadow destination before the movement pass consumed it in
the same tick. The corrected pass retains the route until the next movement
update. See `rune-track-settlement-{order-before,shadow}.log`.
**CLIENT-TESTED** pending for deferred award and exit visibility.

**RT-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`rune_track.go` retains failed Lich and Shadow placements. The room update in
`rune_track_population.go` retries during combat. It opens the hidden route
after Shadow spawns. See the [Rune Track contract](server/rune-track.md).

**AUTOMATED TESTED.** Blocked terrain reproduced the missing Lich and
premature Shadow route. Clearing the terrain after a failed retry restored
one objective population. The focused race run also covered all seven room
objectives and the installed-terrain maze passage. See
`build/server-audit-fixes/rt-003-before.log`, `hg-002-rt-003-final-race.log`,
and `hg-002-rt-003-revision.txt` in that directory.
The game and server command packages, `go vet`, layout, and local links
passed. See `hg-002-rt-003-{packages,vet,layout}.log` in the same directory.
**CLIENT-TESTED** pending for recovery and party movement in a live room.

**RT-005. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`kill_rewards.go` and `rune_track_population.go` capture eligibility at the
lethal hit. `critical_persistence_kill_rewards.go`, `critical_persistence.go`,
and `critical_persistence_fences.go` hold only the affected room through
the account write and prevent new kills after the cutoff.

**AUTOMATED TESTED.** The Amon kill crossed minute 15 before acknowledgement.
Confirmation recorded the objective before settlement. Certified rejection
restored the boss and left the objective unearned. Both outcomes kept the
room and mob while the write waited. See
`build/server-audit-fixes/rune-track-settlement-{race,full,vet,layout}.log`
and `rune-track-settlement-revision.txt` in that directory.
**CLIENT-TESTED** pending for presentation across the combat cutoff.

Audit batch closed RT-001 and RT-005. Next open item is DR-002.

### Global drop reservations

**DR-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`global_drop.go` retains the grant destination and owner until settlement.
`critical_persistence_kill_rewards.go`, `critical_persistence_owner.go`,
`critical_persistence_containment.go`, and `critical_persistence_quarantine.go`
settle inventory reservations from the exact write outcome. Shared objects
and accounts stay fenced. In `drops.go`, ground rewards count at registration.
The staff API and portal show reserved and unresolved slots. See the
[global drop controls](server/operations.md#start-the-server) and the
[W4 contract](server/server-correction-plan.md#w4--verified-recovery-and-stale-session-replacement).

**AUTOMATED TESTED.** A quantity-only event reproduced a stuck last slot in
`build/server-audit-fixes/dr-002-before.log`. The focused race run covered
pending, committed, aborted, and repeated outcomes, actor apply failure after
commit, and ground delivery that never registered. The PostgreSQL 18.6 test
saved the inventory grant and simulated loss of its acknowledgement. The
exact transaction check counted the grant once without replay or fence release.
See `dr-002-race-postgres.log` and `dr-002-revision.txt` in the same directory.
The full Go suite with PostgreSQL, `go vet`, layout and local links passed.
The portal type check, tests and build passed. See
`dr-002-{full-postgres,vet,layout,portal-check,portal-test,portal-build}.log`.
**CLIENT-TESTED** pending for live presentation in the game and embedded staff panel.

Audit batch closed DR-002. Next open item is BS-001.

### Configured boss placement

**BS-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`boss_spawn.go` verifies the selected public cell before allocating a mob ID.
Startup reports the boss and anchor if placement fails. A failed staff summon
keeps the existing deadline. A failed timed respawn schedules a retry.
See the [boss placement contract](server/boss-data.md#how-it-works).

**AUTOMATED TESTED.** Startup placed a boss on blocked terrain, and a staff
request placed one on a player. Both failures are in `bs-001-before.log`.
The focused tests confirm rejection without allocation or publication.
Opening one cell lets startup and the timed retry place one boss each.
The observer sees the retried spawn. See `bs-001-focused.log` and
`bs-001-revision.txt` under `build/server-audit-fixes/`.
The game package passed with local fixtures. The server entry point started
with the installed content and an isolated PostgreSQL 18.6 database.
Targeted `go vet`, layout and local links passed. See
`bs-001-{game,cmd-server,vet,layout}.log` in the same directory.
**CLIENT-TESTED** pending for live presentation of the boss respawn.

Audit batch closed BS-001. Next open item is BS-002.

### Boss add settlement

**BS-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`boss.go` marks a pending add for removal when its encounter ends. The mob
keeps its identity in `world.go` until its write settles.
`critical_persistence_kill_rewards.go` removes it on certified rejection.
A committed reward follows normal settlement. An unknown result stays under
containment. See [boss data](server/boss-data.md#how-it-works).

**AUTOMATED TESTED.** Two independent account writes reproduced an orphaned
add after the boss commit in `bs-002-before.log`. The focused race tests
covered commit, rejection, unknown outcome, and rejection during a live
encounter. PostgreSQL 18.6 committed the boss reward and rolled back the add
reward. Each observer received one removal for the rejected add.
See `bs-002-verified-race.log` and `bs-002-revision.txt` under
`build/server-audit-fixes/`. The full Go suite with PostgreSQL, `go vet`,
layout and diff checks passed. See `bs-002-{full,vet,layout}.log`.
**CLIENT-TESTED** pending for in-game removal.

Audit batch closed BS-002. Next open item is BS-004.

### Boss summon limits

**BS-004. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`boss_types.go` and `boss_profile.go` retain the configured group index.
`boss_actions.go` uses the same index for routine and phase summons.
`boss.go` and `boss_events.go` update the group count when adds enter or leave
the roster. The shield and encounter cleanup use the full roster.
See [boss data](server/boss-data.md#how-it-works).

**AUTOMATED TESTED.** A shield phase failed to fill the second group in
`bs-004-before.log`. The focused run filled two groups of the same NPC with
different caps and reused members created by the routine summon. A death
freed one slot in its own group. The shield cleared after both groups died.
See `bs-004-focused.log` and `bs-004-revision.txt` under
`build/server-audit-fixes/`. The game package, targeted `go vet`, layout and
diff checks passed. See `bs-004-{game,vet,layout}.log`.
**CLIENT-TESTED** pending for shield presentation.

Audit batch closed BS-004. Next open item is BS-005.

**BS-005. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`boss.go`, `boss_profile.go`, `boss_types.go` and `boss_events.go` keep
lower health thresholds pending while the guard shield is active.
A prior add death cannot interrupt the required cast. `boss_actions.go`
clears the shield if that cast finishes without guards.
See [boss data](server/boss-data.md#how-it-works).

**AUTOMATED TESTED.** A hit crossed 60% and 25% and canceled the guard
summon in `bs-005-before.log`. In `bs-005-focused.log`, the lower phase
waited for the last guard. A failed summon cleared the shield, a partial
summon kept it, and a prior add death left the required cast scheduled.
A simulated pending boss kill paused the cast until the boss could act.
See `bs-005-revision.txt` for the tested worktree hashes. These files are
under `build/server-audit-fixes/`.
**CLIENT-TESTED** pending for shield presentation.

Audit batch closed BS-005. Next open item is BS-006.

**BS-006. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`boss_events.go` skips live boss reactions on a lethal hit and still
records crystal damage. `boss.go` and
`critical_persistence_kill_rewards.go` hold an existing cast only during
an admitted kill write. A rejection restores HP and resumes the cast.
A commit removes the encounter through the normal kill path.
See [boss data](server/boss-data.md#how-it-works).

The package gate for BS-005 found that a dead mob could retain its guard
cast without an admitted kill. The BS-006 fixture verifies the shared cast
with a real queued kill and a dead mob without a queue reservation.

**AUTOMATED TESTED.** Physical attacks, Iron Spear follow-ups and
two-target skills ran boss reactions before the write in
`bs-006-before.log`. The focused race run verified commit and certified
rejection for all three. A subsequent nonlethal hit still triggers the
caster and the shield after rejection. PostgreSQL 18.6 over TCP verified
both outcomes for the skill batch and matched the persisted reward to
live state. The guard cast waited during a reserved kill and resumed only
after rejection. The invalid-schedule test that failed in
`bs-005-game.log` passed. See `bs-006-focused-race.log`,
`bs-006-postgres-version.log` and `bs-006-revision.txt` under
`build/server-audit-fixes/`. **CLIENT-TESTED** pending for presentation.
The full Go suite, `go vet ./...`, layout, links and scoped diff passed.
PostgreSQL-specific tests ran in the focused race check above. See
`bs-006-{full,vet,layout,diff}.log`.

Audit batch closed BS-006. Next open item is BS-007.

**BS-007. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`model/boss.go` rejects an explicit zero `max_hp`. `game/boss_spawn.go`
and `game/world.go` check effective boss HP and summon templates after
stored NPC overrides, before the World spawns the catalog. A summon
template must be hostile and have a score with positive maximum HP.
`game/boss_actions.go` checks the same rule at each cast after live edits.
See [boss data](server/boss-data.md#how-it-works).

**AUTOMATED TESTED.** `bs-007-before.log` reproduces zero maximum HP,
friendly and merchant adds, missing scores, and a live invalid edit.
`bs-007-focused.log` rejects these cases and verifies startup placement,
the four installed encounters and a positive HP override. See
`bs-007-revision.txt` for the worktree hashes. The logs are under
`build/server-audit-fixes/`. **CLIENT-TESTED** pending for presentation.
The full Go suite, `go vet ./...`, layout, links and scoped diff passed.
See `bs-007-{full,vet,layout,diff}.log`.

Audit batch closed BS-007. Next open item is CM-001.

### Combat calculations

**CM-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`combat.go`, `equipment.go` and `skills.go` use wide products for
magic scaling, with the original division order. The skill base ceiling
retains enough headroom for defense and the lowest damage roll.
See [canonical score](SCORE.md#contract).

**AUTOMATED TESTED.** `cm-001-before.log` records zero derived magic
attack and one damage with accepted Foema and Beastmaster scores.
`cm-001-focused.log` verifies both classes in PvE and PvP at the limit,
including timed mounts and finishers. A lower hit retains its defense
reduction. Wide signed arithmetic matches an exact-integer reference.
The same run passed ordinary spell and mount formula tests. The full Go
suite, vet, layout and scoped whitespace checks passed in the
`cm-001-{full,vet,layout,diff}.log` files.
See `cm-001-revision.txt` for hashes. These files are under
`build/server-audit-fixes/`. **CLIENT-TESTED** pending for presentation.

Audit batch closed CM-001. Next open item is CM-002.

**CM-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`skills.go` stages the Coin Armor charge, MP and recipient affect together.
The actor installs the committed cast against the retained player identities.
It publishes to connected players and starts the cooldown after acknowledgement.
See [Coin Armor persistence](server/critical-persistence-plan.md#coin-armor-persistence).

**AUTOMATED TESTED.** `cm-002-before.log` reproduced the charge without
the affect after a retained disconnect. `cm-002-focused.log` passed with
PostgreSQL 18.6 over TCP. It covers self casts, caster or party recipient
disconnect, live delivery, repeated requests and a sidecar constraint
rejection that rolls back the charge. It also checks the affect loaded
back from storage. See `cm-002-revision.txt` for source hashes.
These files are under `build/server-audit-fixes/`.
**CLIENT-TESTED** pending for presentation.

The full Go suite, vet, layout and scoped whitespace checks also passed.
See `cm-002-{full,vet,layout,diff}.log`.
The game package passed with the race detector and the TCP PostgreSQL fixture
enabled. See `cm-002-race.log`.

Audit batch closed CM-002. Next open item is CM-004.

**CM-004. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`skills.go`, `skill_pvp.go`, `affects.go` and `handlers.go` check a
destination in the displaced entity's gameplay space before moving it.
The cast's position search can return an occupied anchor when crowded.
Illusion applies the same collision check before spending MP.
See [skill movement](client/combat-control.md#server-skill-movement).

**AUTOMATED TESTED.** `cm-004-before.log` reproduced Party Summon
placing the recipient on the caster's tile in public and private spaces.
`cm-004-focused.log` passed crowded and open cases in both spaces,
including a public occupant ignored inside a private runtime. It also
covers Illusion, revival, PvP pulls and jumps, and guild-city restrictions.
See `cm-004-revision.txt` for hashes under `build/server-audit-fixes/`.
**CLIENT-TESTED** pending for presentation.

The full Go suite, vet, layout and scoped whitespace checks also passed.
See `cm-004-{full,vet,layout,diff}.log`.

Audit batch closed CM-004. Next open item is CM-006.

**CM-006. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`skill_summons.go` uses the encounter damage boundary in `boss_actions.go`.
The shield applies before HP changes. Effective damage triggers boss
reactions, with visuals and kill credit still attributed to the summon cast
and its owner.

**AF-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`affects.go` uses the same boundary for poison, Lightning Storm and
Elemental Stream. Apply the shield once and report the applied HP loss to
encounter rules. Lethal damage enters the existing reward settlement path.
See [boss encounters](server/boss-data.md#how-it-works).

**AUTOMATED TESTED.** `cm-006-af-001-before.log` reproduces missing
absorption and skipped thresholds. `cm-006-af-001-focused.log` covers
complete absorption, partial absorption, threshold crossing, one lethal
settlement and crystal contribution for all four sources. It also covers
summon reward admission and periodic hit limits. See
`cm-006-af-001-revision.txt` for hashes under `build/server-audit-fixes/`.
**CLIENT-TESTED** pending for presentation.

The full Go suite, vet, layout and scoped whitespace checks also passed.
See `cm-006-af-001-{full,vet,layout,diff}.log`.

Audit batch closed CM-006 and AF-001. Next open item is AF-002.

**AF-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`affects.go` resolves the PvP targets of a mixed lethal pulse before the
mob reward can reserve its caster. `skill_pvp.go` records combat deaths.
`cp.go`, `kill_rewards.go` and `critical_persistence_kill_rewards.go` stage
and settle mob rewards and PvP penalties in the same account transaction.
See [area pulse settlement](server/critical-persistence-plan.md#area-pulse-settlement).

**AUTOMATED TESTED.** `af-002-before.log` reproduced skipped PvP damage
after the mob died in either aura. The focused and race/PostgreSQL runs
cover nonlethal mixed damage, held mob rewards, both deaths in one
transaction, and unchanged state on a repeated tick. A constraint
rejected the victim write and rolled back both accounts. The actor
installed state only after acknowledgement. See `af-002-revision.txt`
and `af-002-{focused,race-postgres}.log` under `build/server-audit-fixes/`.
The PostgreSQL fixture used TCP. **CLIENT-TESTED** pending for presentation.

The full Go suite, vet, layout and scoped whitespace checks also passed.
See `af-002-{full,vet,layout,diff}.log`.

Audit batch closed AF-002. Next open item is AF-003.

**AF-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`charstate.go` retains the latest valid Soul Limit at reconnect. `affects.go`
refreshes the existing slot and applies its score bonus once, including for a
stored form with duplicate affects. `skills.go` rejects a new effect before
charging MP or starting cooldown when every slot holds another active effect.
`celestial.go` documents the existing preference for slot 15. The client
processes Soul Limit by affect type in every slot. See
[Soul Limit](server/kibita-soul.md#learn-soul-limit-with-a-secret-stone).

**AUTOMATED TESTED.** `soul_limit_reconnect_test.go` reproduced duplicate
effects, overwritten affects and the full-slot failure in `af-003-before.log`.
The race run on PostgreSQL 18.6 over TCP passed all eight reconnect and cast
scenarios for Mortals and Celestials. It also passed the stored-form score
regression and the slot, duration and cooldown checks in `skills_test.go`.
See `af-003-{race-postgres.log,revision.txt}` under `build/server-audit-fixes/`.
**CLIENT-TESTED** pending for presentation.

The full Go suite, vet, layout and scoped whitespace checks also passed.
See `af-003-{full,vet,layout,diff}.log`.

Audit batch closed AF-003. Next open item is AF-004.

**AF-004. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`affects.go` keeps each party or solo player's lethal periodic ticks in one
reward batch per runtime. The party size bounds the account participants.
Each pending death retains its tick, so a rejected write revives the mob with
its original deadline. `world.go` holds the next retry at the normal poison
interval. See [periodic mob kill settlement](server/critical-persistence-plan.md#periodic-mob-kill-settlement).

**AUTOMATED TESTED.** `af-004-before.log` shows the old batch with 66 accounts
rejected by the 64-account limit. `periodic_kill_settlement_test.go` verified
all 66 deaths settle, with the two party deaths sharing one write. The race
run on PostgreSQL 18.6 over TCP rejected one party member's account write,
rolled back both party rewards, and committed the unrelated solo reward.
The rejected mob retried its expired final tick and settled once. See
`af-004-{race-postgres.log,revision.txt}` under `build/server-audit-fixes/`.
**CLIENT-TESTED** pending for presentation.

The package gate in `af-004-full.log` found a shared-flow regression. An
immediate retry reserved the caster again and blocked an independent summon
tick. `af-004-vs-001-race-postgres.log` verifies that a certified rejection
allows the summon tick to resume, an uncertain outcome keeps containment,
and the party's final tick retries only at the poison interval. See
`af-004-vs-001-revision.txt` for the final worktree hashes.

**VS-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`visibility.go` checks observers in the old spatial window before replacing
the player's cell. `visibility_delta.go` removes stale avatars after a move
or runtime change, including when only the observer received its creation.
See [scene publication](server/server-correction-plan.md#w3--d3-output-pressure-and-visibility-publication).

**AUTOMATED TESTED.** `vs-001-before.log` reproduced the stale avatar on a
disjoint teleport and a same-position runtime change in `scene_test.go`.
The shared race run verified one removal in both cases, no removal for the
overlapping view, and continued scene publication after deferral. See
`af-004-vs-001-{race-postgres.log,revision.txt}` under `build/server-audit-fixes/`.
**CLIENT-TESTED** pending for presentation.

The full Go suite, vet, layout and scoped whitespace checks passed for AF-004
and VS-001. See `af-004-vs-001-{full,vet,layout,diff}.log`.

Audit batch closed AF-004 and VS-001. Next open item is VS-002.

**VS-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`session.go` admits each optional creation against the receiver's packet and
byte budgets under one enqueue lock. `listener.go` keeps room for four scene
packets and one control packet even at the smallest configured capacity.
`scene.go`, `visibility.go`, `visibility_delta.go` and `character_session.go`
defer optional creation and set visibility after acceptance. Required
updates and removals keep their overflow behavior. See
[scene publication](server/server-correction-plan.md#w3--d3-output-pressure-and-visibility-publication)
and [session operations](server/operations.md).

**AUTOMATED TESTED.** `vs-002-before.log` reproduced partial optional
publication and loss of the queue reserve. `vs-002-race.log` verified
packet and byte limits, concurrent enqueue, TCP writer order, dense arrivals
and delayed spawn of mobs, shops and drops. The shared VS-001 scenario covered
a congested stationary observer and a subject that left before the retry.
The accepted direction was removed and the deferred one stayed absent.
See `vs-002-revision.txt` under `build/server-audit-fixes/` for source hashes.
**CLIENT-TESTED** pending for presentation and dense live scenes.

Audit batch closed VS-002. Next open item is QZ-001.

**QZ-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`world.go` marks public-area occupants at the shared cutoff before the area
guard can replace their countdown. `quest_zone_guard.go` retries the recall
after the account releases its reservation. `spatial.go` retires that stay
when movement or a committed teleport leaves the area. `character_session.go`
clears the pending state during character teardown. See
[quest area reset recall](server/critical-persistence-plan.md#quest-area-reset-recall).

**AUTOMATED TESTED.** `qz-001-before.log` reproduced the early HUD clear.
`quest_zone_reset_postgres_test.go` held an account write across the cutoff,
forced PostgreSQL to reject the first recall, and confirmed a later commit.
The position and countdown changed only when the actor applied the result.
A later entrant received the next deadline. `quest_zone_timer_test.go`
verified an exit and immediate reentry on the room boundary. The focused race
run passed all six tests. See `qz-001-{race-postgres.log,revision.txt}` under
`build/server-audit-fixes/`.
**CLIENT-TESTED** pending for countdown presentation.

The full Go suite, vet, layout and scoped whitespace checks passed.
See `qz-001-{full,vet,layout,diff}.log`.

Audit batch closed QZ-001. Next open item is OX-001.

**OX-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`ox_runtime.go` captures each member's answer at the deadline and retains
it through admission delays and certified rejection. `instance_quiz_cutoff.go`,
`critical_persistence_owner.go`, `world.go` and `player_movement.go` capture
before movement or acknowledgement can change the position. `skills.go`
and `handlers.go` use the same deadline for forced steps. See
[public OX lifecycle](protocol/instance-question.md#automatic-public-ox).

**AUTOMATED TESTED.** `ox-001-before.log` reproduced a Party Summon changing
the answer while another instance write delayed settlement.
`ox_persistence_test.go` verified late walking and displacement rejection,
retry after a certified rejection, and a teleport acknowledgement that
changes position without changing the answer. The OX race suite passed with
controlled persistence workers. See `ox-001-{race.log,revision.txt}` under
`build/server-audit-fixes/`.
**CLIENT-TESTED** pending for movement and countdown presentation.

The full Go suite, vet, layout and scoped whitespace checks passed.
See `ox-001-{full,vet,layout,diff}.log`.

Audit batch closed OX-001. Next open item is CR-001.

**CR-001. Closed as specified behavior. STATICALLY VERIFIED.**
Both server paths consume each nonempty ingredient submitted to Alchemy on
an accepted roll. The [Alchemy migration contract](server/critical-persistence-plan.md#extraction-and-alchemy-migration-contract)
preserves this input rule. `TestCombineAlquimiaAllowsSagacidadeAndPreservesFirstUID`
explicitly checks extra ingredient consumption in `crafting_skills_test.go`.
Skill 84 returns without opening the mix panel in `TMFieldSceneSkills.cpp`.
The [opcode matrix](protocol/opcode-compatibility-matrix.md) records the
server-only `0x2E1` path. The integrated 7.48 client cannot submit this
composition through its skill UI.

Audit batch closed CR-001. Next open item is TI-001.

**TI-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`timed_items.go` and `equipment.go` track the next equipped mount deadline.
`world.go` checks it before gameplay, and `player_movement.go` ends the
boosted route at its cutoff. `client_protocol.go` and `visibility.go`
publish the score and appearance during pending writes. The acknowledgement
in `critical_persistence_owner.go` refreshes live scores before command
replay. `handlers.go` holds the expired slot for durable cleanup, and
`gameplay_space.go` retires deadline tracking on character exit. See
[timed equipment expiry](server/critical-persistence-plan.md#implemented-expiry-and-entry-preparation-migrations).

**AUTOMATED TESTED.** `ti-001-before.log` reproduced stale attack, magic
and movement between sweeps. The race run verified the route cutoff and
used PostgreSQL to hold an unrelated account write, reject the expiry, and
commit the retry. It checked the owner score, existing and fresh views,
rejected equipment moves, and removal only after acknowledgement.
See `ti-001-{race-postgres.log,revision.txt}` under `build/server-audit-fixes/`.
The full Go suite, `go vet`, layout and local link checks, and the scoped diff
check passed. See `ti-001-{full,vet,layout,diff}.log` in the same directory.
**CLIENT-TESTED** pending for movement and appearance.

Audit batch closed TI-001. Next open item is GU-003.

### Guild refresh

- **GU-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
  `guild_sync.go` defers results for each guild that commits during a reload.
  A delayed read previously removed a new guild and restored deleted or
  recreated guilds. The remaining rows apply from the same read.
  See `build/server-audit-fixes/guild-refresh-before.log`.
- **GU-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
  `postgres_guild_sync.go` requests a full reload after the first subscription
  and each resubscription. The initial subscription previously missed peer
  commits, and reconnect requested the reload before subscribing.
  See `build/server-audit-fixes/guild-listener-before.log`.

See the [W9 guild row contract](server/server-correction-plan.md#w9-phase-3-status--versioned-guild-rows-2026-11-01-source-only).

**AUTOMATED TESTED.** The focused suite covered stale positive and absent rows,
same-ID recreation, and unrelated row updates. PostgreSQL confirmed that
the first reload sees earlier peer commits and that a commit during the
reload reaches the listener. Tests also covered reconnect, cancellation,
and cross-process convergence. See `build/server-audit-fixes/guild-refresh-focused.log`
and `guild-refresh-race.log`. The full Go suite with PostgreSQL and `go vet`
passed. See `guild-refresh-full.log` and `guild-refresh-vet.log`.
**CLIENT-TESTED** pending.

**GU-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`guild.go`, `guild_invitation.go`, `world.go`, and `character_session.go`
bind each pending invite to its guild incarnation and clear it on character
switch. `critical_persistence_guild_commands.go` and
`critical_persistence_guild_membership.go` retain the invitation through
rejection and invalidate it after a committed dissolution. `guild_sync.go`
retires stale invitations after refresh, using the row delivery covered by
GU-002. `model/guild.go` persists the incarnation in the JSON payload.
`postgres_guild_rows.go` rejects a stale versioned update to a reused row.

**AUTOMATED TESTED.** `gu-003-before.log` shows the old invite joining the
replacement in a co-hosted channel. `gu-003-race-postgres.log` covers local
dissolution rollback, rejection of the old invite, and acceptance of a new
invite. `gu-003-guild-row-race.log` covers two PostgreSQL-backed channels
and reuse of the same ID, name, creation time, and row version. The stale
accept conflicts on the guild row before refresh. The refreshed actor discards
both invites and PostgreSQL preserves both accounts and the replacement guild.
See `gu-003-revision.txt` under `build/server-audit-fixes/` for source hashes.
The full Go suite, `go vet`, layout and local link checks, and the scoped diff
check passed. See `gu-003-{full,vet,layout,diff}.log` in the same directory.
**CLIENT-TESTED** pending.

Audit batch closed GU-003. Next open item is GU-004.

**GU-004. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`guild.go` clears incoming alliances and war declarations on last-member
departure. The detached plan includes every changed source guild in the same
versioned transaction as the departing account. See [guild wars](guild-wars.md).

**AUTOMATED TESTED.** `gu-004-baseline.log` shows registry validation rejecting
the original departure. `gu-004-race-postgres.log` covers a constraint failure
on the last changed row. PostgreSQL and the actor retain the departing member,
the dissolved guild, and both relations after rejection. The retry removes the
guild, clears both relations, and leaves an unrelated row and its version intact.
The focused race suite, game package vet, layout and local links, and scoped
diff check passed. See `gu-004-{race-postgres,vet,layout,diff}.log` and
`gu-004-revision.txt` under `build/server-audit-fixes/`. **CLIENT-TESTED** pending.

Audit batch closed GU-004. Next open item is GW-002.

**GW-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`model/guild_wars.go` selects the highest surviving bid for a vacant spot up
to summoning. Equal replacements use application order. `game/guild_wars.go`
and `critical_persistence_guild_wars.go` repair a saved vacancy before the
lineup locks. The departure transaction covered by GU-004 updates the affected
calendars. `guild.go` restores the inactive channel calendars on synchronous
save failure. See [City registration and combat](guild-wars.md#city-registration-and-combat).

**AUTOMATED TESTED.** `gw-002-before.log` shows a vacant challenger with two
paid bids. `gw-002-race-postgres.log` covers rollback, retry, the earlier of
two equal paid bids, and lineup lock at preparation. The channel already in
combat keeps its defender and settles without a substitute or fame refund.
The same run covers a synchronous rejection and recovery of a saved vacancy.
`go vet`, layout, local links, and the scoped diff check passed. See
`gw-002-{race-postgres,vet,layout,diff}.log` and `gw-002-revision.txt` under
`build/server-audit-fixes/`. **CLIENT-TESTED** pending.
The full Go suite passed. See `build/server-audit-fixes/gw-002-full.log`.

Audit batch closed GW-002. Next open item is GW-003.

**GW-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`guild_war_noatum.go` and `world.go` track the original public occupants
of each eviction phase. They pace retries while persistence is busy.
`spatial.go` and `character_session.go` retire the retry on arena or character
exit. A new phase replaces the candidate set. See
[Noatum runtime](guild-wars.md#noatum-and-player-challenge-runtime).

**AUTOMATED TESTED.** `gw-003-before.log` shows a PostgreSQL recall rejection
losing the retry. `gw-003-race-postgres.log` covers a held write, a certified
rejection, and one successful retry. It checks the live position after commit,
the durable entry state, and later arrivals and re-entry. Focused tests cover
zone exit, disconnect, character selection, and phase change. The full Go
suite, `go vet`, layout, local links, and the scoped diff check passed. See
`gw-003-{race-postgres,full,vet,layout,diff}.log` and `gw-003-revision.txt`
under `build/server-audit-fixes/`. **CLIENT-TESTED** pending.

Audit batch closed GW-003. Next open item is GU-005.

**GU-005. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`guild_kingdom.go` and `critical_persistence_guild_membership.go` check the
64-account atomic admission limit, including reciprocal trade partners.
`kingdom.go` and the English and Portuguese catalogs report an explicit
refusal before payment. `critical_persistence_kingdom.go` limits a same-kingdom
promotion to the leader's change. See the [kingdom contract](guild-wars.md#guild-kingdom-and-cape-membership).

**AUTOMATED TESTED.** The PostgreSQL race test rejects 65 participants before
payment, checks both notices, then admits 64 after a trade closes. A focused
test promotes the leader's cape above the guild transaction limit.

**GU-006. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`guild_kingdom.go` includes in-world accounts from both co-hosted channels.
`critical_persistence_fences.go` uses each participant's own channel for
trade checks. Each World publishes to its own observers. `handlers.go` and
`world.go` keep late guild entries in selection until the transaction settles.

**AUTOMATED TESTED.** A PostgreSQL rejection rolls back the guild, payment,
active cape, and inactive cape. One retry commits all four. The test checks
repeated input, the remote owner and observer, the other channel's visibility,
and entry after commit. See `gu-005-gu-006-race-postgres.log` and
`gu-005-gu-006-revision.txt` under `build/server-audit-fixes/` for both IDs.
The full Go suite, vet, layout, local links, and `git diff --check` passed.
See `gu-005-gu-006-{full,vet,layout,diff}.log` in the same directory.
**CLIENT-TESTED** pending for both IDs.

**CI follow-up, 2026-12-11.** The GU-006 PostgreSQL fixture checks both
character-entry rejection packets in order. It verifies the failure opcode,
the localized notice, and the open session for both admission checks.
**AUTOMATED TESTED.** The focused PostgreSQL fixture passed.

**JSON account directory validation, 2026-12-11.** `MODERNIZACAO_COMPATIVEL`.
The account-name lookup opens the configured path before reading entries.
A regular file now returns an error on Windows and Linux. An absent account
directory still returns an empty result. **AUTOMATED TESTED.** The store
regression checks the regular-file rejection and malformed account JSON.

Audit batch closed GU-005 and GU-006. Next open item is MC-001.

**MC-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`magic_chamber_runes.go` retains an earned
[BUG-010 rune bonus](#bug-010--magic-chamber-ground-markings) after failed
placement. `item_instances.go` keeps the room open and retries at most once
per second before the existing fourth-room deadline. The normal timeout closes
an expired room. A spawned guardian must die to complete the encounter.

**AUTOMATED TESTED.** `mc-001-before.log` shows early completion with blocked
terrain. `mc-001-focused.log` covers a repeated placement failure, one guardian
after recovery, and expiry without a reward or a guardian. See
`mc-001-revision.txt` under `build/server-audit-fixes/`. **CLIENT-TESTED** pending.
The full Go suite, vet, layout, local links, and scoped diff check passed.
See `mc-001-{full,vet,layout,diff}.log` in the same directory.

Audit batch closed MC-001. Next open item is CP-001.

**CP-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`cp.go` and `mount.go` stage lethal HP, mount longevity loss, CP and
experience debt in one write. `handlers.go`, `skills.go`, `skill_pvp.go`,
`affects.go` and `skill_summons.go` defer lethal damage and death publication.
`kill_rewards.go` and `critical_persistence_kill_rewards.go` reuse AF-002's
detached settlement for mixed kills. `critical_persistence_deferral.go`
discards recovery packets sent while the character is alive. See
[PvP lethal settlement](server/critical-persistence-plan.md#pvp-lethal-settlement).

**AUTOMATED TESTED.** `cp-001-final-race-postgres.log` covers a full queue,
certified PostgreSQL rollback, and a single successful retry for a swing
and mixed Iron Spear. It also covers the affected mixed-pulse contract,
held and indeterminate area deaths, summon credit, and war exemptions.
See `cp-001-revision.txt` under `build/server-audit-fixes/` for file hashes.
**CLIENT-TESTED** pending.

The first full suite exposed five combat fixtures without atomic account
writes. The lethal fixtures now use an atomic test store. The target-filter
fixture now tests nonlethal damage. See `cp-001-fixtures-revision.txt`.

Audit batch closed CP-001. Next open item is CR-004.

**CR-004. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`official_npc_services.go` checks the 160-second Magic Weapon grant on a copy
before rolling the weapon or consuming crystals. The EN and PT catalogs tell
the player why the exchange refused.

**AUTOMATED TESTED.** The full affect bar and stronger existing buff cases kept
the weapon, inventory, and effects intact. The affected NPC routes confirmed
the 160-second grant. See those passing cases in `cr-004-cr-005-first.log` and
see `cr-004-revision.txt` under `build/server-audit-fixes/` for file hashes.
**CLIENT-TESTED** pending.

Audit batch closed CR-004. Next open item is CR-005.

**CR-005. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`official_npc_services.go` commits the account and character sidecar together.
The owner receives the private affect timer after acknowledgement. CR-005
depends on CR-004 for the committed replacement and its timer. See
[seven-crystal weapon exchange](server/critical-persistence-plan.md#seven-crystal-weapon-exchange).

**AUTOMATED TESTED.** `cr-005-final-race-postgres.log` covers sidecar rejection
and rollback of the weapon and crystals, a successful retry, a repeated
click before acknowledgement, and one 160-second private timer. A fresh
World loaded the original expiry before any autosave. See
`cr-005-revision.txt` under `build/server-audit-fixes/` for file hashes.
**CLIENT-TESTED** pending.

Audit batch closed CR-005. Next open item is CE-002.

The full Go suite, vet, layout, local links, and scoped diff check passed for
CP-001, CR-004, and CR-005. See `cp-001-cr-004-cr-005-full.log` and
`cr-004-cr-005-{vet,layout,diff}.log` under `build/server-audit-fixes/`.

**CE-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Colosseum A saves the entry credit with the elixir debit in one account write.
The World spends the credit when the first wave opens for its holder.
A late acknowledgement cannot change another run's admission state.
The credit remains eligible for the next entry if combat never opens for that
character. An interrupted process can retain a credit whose use was unsaved.
See the [Colosseum contract](server/website-feature-status.md#colosseum-and-ox-controls--2026-10-21).

**AUTOMATED TESTED** with PostgreSQL. The arena closed at the deadline with a
payment pending, both alone and with another player paid. Both accounts
retained their unused credits on reload. The next run opened and used each
credit once. It took no additional elixirs. Certified rejection kept the
original item and no credit. The scenario covers the open dependency on
CE-001's deadline. **CLIENT-TESTED** pending.

Evidence is `build/server-audit-fixes/ce-002/focused.log`, SHA-256
`A1B9088EBBBE33ED514BDB25C767E4E81C461E8C6A05F5F0053D481853EFC77D`.
Source and test SHA-256 prefixes are `69D3D3816C7C` for `colosseum.go`,
`54C099C7A0DA` for `model.go`, `C4C844A08CCB` for `colosseum_test.go`,
and `10B5456D0341` for `colosseum_critical_test.go`.
The notice catalogs are `en.txt` (`23B06561103A`) and `pt.txt` (`08694B6103AA`).
The contract is in `website-feature-status.md` (`539F30F1FA7A`).
The focused PostgreSQL and language run with the race detector passed.
See `build/server-audit-fixes/ce-002/race.log` (SHA-256 prefix `FF727381D057`).

Audit batch closed CE-002. Next open item is AD-002.

**CE-004. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
The full Go suite found that a nameless slot with CE-002's credit could
serialize as empty. Include the credit in the character emptiness check.
**AUTOMATED TESTED.** The model suite rejects a nameless slot with a credit.
The failure is in `build/server-audit-fixes/ad-002/integration.log`
(`6CDD46BAC46A`), and the correction passed in
`build/server-audit-fixes/ce-002/model.log` (`54330C58D73F`).
Updated `model.go` SHA-256 starts with `742886034490`.

### Staff operation cancellation

**AD-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Map, instance, notice, player-message, and shutdown calls read World results
only after the completion signal. Canceled calls return a zero result.
Keep the operation receipt when the World finishes a command after cancellation.
See the [staff operations contract](server/staff-operations.md#world-queue-cancellation).

**AUTOMATED TESTED.** Cancel the request while the World runs notice
cancellation. The original caller received a partial result. The corrected
caller returned an empty result with the context error. The World completed
the command once and released its slot. World tests passed with the race
detector. Evidence is `build/server-audit-fixes/ad-002/before.log` (SHA-256
prefix `6C5D3546F044`) and `race.log` (`22215FF90FA4`) in the same directory.
Source and test SHA-256 prefixes are `6156A35F7CEA` for
`panel_world_reads.go`, `D2A75CAE7721` for `staff_ops.go`, and
`1F0223524F9F` for `staff_queue_coverage_test.go`. The staff operations
contract is `staff-operations.md` (`023AB821C974`).

Audit batch closed AD-002. Next open item is MO-001.

### Paid announcement mute

**MO-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Check the account mute before consuming a Shout or publishing its text.
See [sanctions](server/staff-operations.md#sanctions-ban-and-mute).

**AUTOMATED TESTED.** The original command consumed the item and sent the
message under an active mute. The corrected command kept the item, skipped
the save and sent an existing mute notice. Expiry restored the paid
announcement to the existing audience. Balance queries, label clearing and
save rejection checks passed. **CLIENT-TESTED** pending.

Evidence is `build/server-audit-fixes/mo-001/before.log` (`6249840D466E`)
and `focused.log` (`B04EB1F297E3`). Source, test and contract SHA-256
prefixes are `7175C2961F67` for `commands.go`, `F3D59683BF07` for
`shout_test.go`, and `3CF027A94ED6` for `staff-operations.md`.

Audit batch closed MO-001. Next open item is WA-001.

### Staff session address binding

**WA-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Check the normalized request address in the shared session reader.
All queued panel mutations use the same session and permission recheck.
See [staff sessions](server/staff-operations.md#staff-sessions).

**AUTOMATED TESTED.** A different address was refused without extending the
original session. The same address reconnected on another port and through
a trusted proxy chain. The execution check refused a changed address,
changed permissions and an idle session at expiry. The existing moderation
and premium route tests passed.

Evidence is `build/server-audit-fixes/wa-001/before.log` (`4FDEDDC91A88`)
and `focused.log` (`CBF0297AF48C`). The `source.sha256` manifest in that
directory lists the changed handlers, test, and contract (`60295BE3D169`).
The race-detector runs passed. See `race.log` (`8254E5CDCD1A`) and
`race-peer.log` (`63A7B9F9E20C`) in the same directory.
The full Go suite and vet passed. See `integration.log` (`0CE3DC8D2D84`)
and `vet.log` (`A651BF380954`) in that directory.

Audit batch closed WA-001. Next open item is TR-001.

### TCP option warning isolation

**TR-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Keep a separate warning limit for TCP keepalive and user timeout. A failed
socket option still lets the listener accept the connection.

**AUTOMATED TESTED.** Repeated socket option errors logged each warning once.
Successful keepalive on accepted sockets preserved the connection. The
platform user-timeout and socket failure tests passed with the race detector.
Evidence is `build/server-audit-fixes/tr-001/focused.log` (`F4D32291C8F2`).
SHA-256 prefixes are `DC472A68652A` for `tcp_options.go`, `1E0FA06361AE`
for `tcp_options_test.go`, and `EE18111DBFC1` for `operations.md`.

Audit batch closed TR-001. Next open item is MV-002.

### Player movement speed for observers

**MV-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Use the same range of 1 through 7 for server movement timing and player
Action frames. Keep the 52-byte frame and the speed field at offset 16.
Client source used: `TMHumanPackets.cpp` lines 140–227 accept speed 7 and
apply it to interpolation. Reuse the A13-07 audit evidence for the receiver.
The native equivalence claim is outside this correction.
See the [wire catalog](wire-opcode-catalog.md).

The owner selected 7 to give server route calculation room when a movement
packet from a player at speed 6 arrives late. The server can catch up on
already traveled steps at speed 7. Later steps use the player's server score.
See `game/player_movement.go`. The observed benefit under high latency
remains pending client acceptance.

**AUTOMATED TESTED.** The original server sent 6 when timing steps at 7.
The corrected server sent 6 and 7 at the respective rates for initial
publication, remaining route and a soft observer correction. Owner route
correction, packet bounds and load-test movement checks passed.
**CLIENT-TESTED** pending for observed interpolation.

Evidence is `build/server-audit-fixes/mv-002/before.log` (`35240D53090B`)
and `focused.log` (`83D503C98F98`). SHA-256 prefixes are `6F77F4949073`
for `codec.go`, `CA966505915F` for `security.go`, `7ACF9FAB5C86` for
`session_packets_test.go`, `E8D9881DEB3A` for `visibility_test.go`, and
`D28D0657EAD0` for `wire-opcode-catalog.md`.

Audit batch closed MV-002. Next open item is DA-001.

### Catalog price and line diagnostics

**DA-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Check catalog prices against the unsigned 32-bit range before conversion.
Allow zero. **AUTOMATED TESTED.** The loader kept zero and the maximum and
rejected the first value above the maximum. The active catalog loaded.

**DA-005. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Use the CSV parser's physical position for catalog errors.
**AUTOMATED TESTED.** The duplicate item after blank lines and a multiline
record moved from the wrong record number to its actual source line.

Evidence is `build/server-audit-fixes/da-001-da-005/before.log`
(`86F9B461DED3`) and `focused.log` (`D70F4BE41E9F`). SHA-256 prefixes
are `BB472AA25E94` for `catalog.go`, `59CCEBBD0506` for
`catalog_validation_coverage_test.go`, and `CC5C9D2E3EF7` for
`data-layout.md`.

Audit batch closed DA-001 and DA-005. Next open item is DA-004.

**DA-004. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Skip disabled blocks during whole-file instance expansion. Reject an explicit
block selection with the file and label. **AUTOMATED TESTED.** Whole-file
expansion skipped a complete and an incomplete disabled block. Explicit
selection rejected the disabled block in both modes. The installed Carta,
Nightmare, Hell Gate and Cube population checks passed.

Evidence is `build/server-audit-fixes/da-004/before.log` (`9BD3A92EC353`)
and `focused.log` (`B5FC69B01886`). SHA-256 prefixes are `98BB2B6B8374`
for `instance_generators.go`, `F28D5C2050D7` for its test, and
`8ABD42857359` for `data-layout.md`.

**Batch integration.** Go vet and the repository layout check passed. The
full PostgreSQL suite failed in the slow channel transfer test and the shared
Go/client receive fixture. Evidence is `build/server-audit-fixes/da-004` in
`integration.log` (`07DF27EC0573`), `vet.log` (`A651BF380954`) and
`layout.log` (`A63726E0DA1F`). See SV-001 and SV-002 for the gate failures.

**SV-001. Corrected locally. PostgreSQL test isolation.** The store lease
fixture only cleans its own `w9-test/store/%` registrations. The dependency
on CL-002 called for checking ticket refresh after a slow final save when
both packages run concurrently. **AUTOMATED TESTED.** The old cleanup removed
another package's sentinel. The replacement kept the sentinel and passed
both packages' focused tests for ten iterations on TCP PostgreSQL.
Evidence is `build/server-audit-fixes/sv-001/before.log` (`A4618DC3B6BA`)
and `focused.log` (`C296798BC297`). Test source prefix is `A624AD903B54`.

**SV-002. Corrected locally. Shared Action receive fixture.** The Go/client
fixture now expects speed 7 for a builder input of 8. The dependency on
MV-002 called for checking this fixture and its receiver. **AUTOMATED TESTED.**
All 72 Go fixtures matched byte for byte. The existing local C++ architecture
test executable passed with the updated fixture. No client product build was
required. Evidence is `build/server-audit-fixes/sv-002/go.log` (`57C4E9418584`)
and `client-architecture.log` (`6C8604F1AD36`). Fixture SHA-256 prefix is
`488791350675`. Client test executable prefix is `D2F2E08EA615`.

**SV-003. Corrected locally. Store channel ticket fixture namespace.** Ticket
fixtures failed with duplicate process keys after SV-001 narrowed cleanup.
The callers now use the same store namespace. **AUTOMATED TESTED.** Expiry,
single-consumer and activation rollback tests each passed five times on TCP
PostgreSQL. Evidence is `build/server-audit-fixes/dr-001/integration.log`
(`0BD0A70E4702`) and `build/server-audit-fixes/sv-003/focused.log`
(`C25EBCF237F7`). Test source prefix is `D544F4D18D98`.

**SV-004. Validated locally. Guild singleton validation gate.** The parallel
suite reported a registry mismatch in the recruitment rejection test. Its
fixture saves and restores the shared guild singleton. **AUTOMATED TESTED.**
The complete Go suite through BS-003 passed on TCP PostgreSQL with
`go test -p 1 ./... -count=1`. CM-003 passed its focused checks on the
later snapshot. Go vet, layout and local links passed on the later snapshot.
Evidence is `build/server-audit-fixes/sv-004` in `integration.log`
(`F2780E4A0654`), `vet.log` (`4056D4410030`) and `layout.log` (`A63726E0DA1F`).

**IN-004. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
First-wave admission uses the same generator search radius as later waves.
Retain the room bounds, gameplay space, and detached tile reservations.
**AUTOMATED TESTED.** Both paths rejected a generator with no free tile in
range and accepted the same free tile when the generator range covered it.
The explicit room bounds, instance ticket, and Cube tests passed.

Evidence is `build/server-audit-fixes/in-004/before.log` (`ACBE062721C1`)
and `focused.log` (`BF56F6B2FAFD`). SHA-256 prefixes are `4A1799F34DBA`
for `critical_persistence_instance_wave.go`, `C90666821C2A` for
`instance_reentry_test.go`, and `7F2AC82EF3A3` for `data-layout.md`.

**RT-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Close admission by cycle minute 15. An entry already admitted for persistence
still completes. Skip the preparation merchant, combat setup and unearned
runes after cutoff. Route confirmed participants through durable exit.
**AUTOMATED TESTED.** A returning leader and a previously rejected write
could not start entry at the cutoff. Held writes for rooms +1 and +6 confirmed
late and exited without rewards or a preparation merchant. The focused race
checks and Rune Track suite passed, including PostgreSQL reward settlement.

Evidence is `build/server-audit-fixes/rt-002` in `before.log` (`073544786360`),
`focused.log` (`E3040FBCD2D3`) and `race.log` (`C502E4FDBF71`). SHA-256
prefixes are `D32286384AC5` for `rune_track.go`, `91A62464BC70` for
`rune_track_test.go`, and `CCDF7E5162A0` for `rune-track.md`.

**DR-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Count and log ground delivery after placement succeeds. Name the loot source
in the verbose line. **AUTOMATED TESTED.** A failed placement left the event
quota and gameplay drop counter unchanged and produced no delivery line. A
coin at the gold cap logged the ground delivery with free inventory slots.
Successful delivery and event settlement checks passed.

Evidence is `build/server-audit-fixes/dr-001/before.log` (`8D02895F33F1`) and
`focused.log` (`A7283A9283C1`). SHA-256 prefixes are `3637A8BCE1AD` for
`drops.go`, `8DDFED7B346F` for `global_drop_test.go`, `02E7EAA4B8C4` for
`loot_receive_test.go`, and `F96D3E5A7158` for `operations.md`.

**BS-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Place area rewards on walkable public cells. Reuse the ground occupancy rule
for public items and permanent fixtures. **AUTOMATED TESTED.** Public and
private items shared a tile without displacing either item. The area reward
skipped blocked terrain, an existing public drop and a permanent fixture.
The configured boss lifecycle and ground placement checks passed.

Evidence is `build/server-audit-fixes/bs-003/before.log` (`B545884AC7F7`) and
`focused.log` (`4F6E19AB0E72`). SHA-256 prefixes are `CBADD3239312` for
`boss_spawn.go`, `59A98817F47D` for `ground_rules.go`, `D7B8BF55C30A` for
`boss_area_test.go`, and `66113D5CE5A2` for `ground-items.md`.

**CM-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Prepare Thorn Wall and allocate its entity ID before charging mana, clearing
Hide or starting cooldown. Publish the wall after the costs settle.
**AUTOMATED TESTED.** A cast with no ID left mana, cooldown and packets
unchanged. The next cast placed one wall and charged once. Placement,
lifecycle and ordinary skill attack checks passed.

Evidence is `build/server-audit-fixes/cm-003/before.log` (`B790A428EFD8`),
`focused.log` (`DAB38FEC1076`) and `vet.log` (`3B16607C8724`). SHA-256
prefixes are `E8E1AE0AE6EC` for `skills.go`, `BB6B8439E195` for
`skill_sephira.go`, `790D12183B11` for `skills_handler_coverage_test.go`,
`5482160BB608` for `commands_sephira_test.go` and `934A028A1D00` for
`npc-definitions.md`.

Audit batch closed DA-004, IN-004, RT-002, DR-001, BS-003 and CM-003. Next
open original item is TD-001. The audit has 85 of 110 confirmed items closed.
The remaining 25 are low severity. CH-001, CR-002 and GW-005 still require
validation.

**TD-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Bind each pending invitation to its recipient's session and character. Check
the deadline at acceptance and close a rejected attempt on both clients.
**AUTOMATED TESTED.** The invitation predicate rejected a changed session
and character. The trade handler opened the pair before the deadline and sent
the close packet at equality. Atomic settlement, rollback and race checks passed.

Evidence is `build/server-audit-fixes/td-001/validated.log` (`9429E57CDD5D`).
SHA-256 prefixes are `427B58A5047C` for `trade.go`, `AA3B76E92C11` for
`trade_test.go` and `2EF2C2946C8B` for `wire-opcode-catalog.md`.

Audit batch closed TD-001. Next open original item is SE-002.

**SE-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Check Carry for another filled Spirit's Seal before creating a capsule.
Refresh the selected item and direct the player to Cargo. **AUTOMATED TESTED.**
English and Portuguese fixtures retained both seals and the prior capsule
without calling persistence. The Portuguese case had full Cargo. The
catalog key and selection checks passed.

Evidence is `build/server-audit-fixes/se-002/before.log` (`F570AFB5E387`)
and `focused.log` (`BA496903E497`). SHA-256 prefixes are `83BE87602B51`
for `celestial_capsule.go`, `111EFCF44C2A` for its test, `64D399F61D62`
for `en.txt`, `9F64052B0CE5` for `pt.txt` and `5F787E070D6D` for the
wire catalog.

Audit batch closed SE-002. Next open original item is ST-003.

### Mastery balance on imported characters

**ST-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`stats.go` compares the full allocation with the mastery budget. A character
above budget has zero points available. The stored branch allocations stay
intact. The current score ceiling still applies to the derived balance.
See [progression operations](server/operations.md).

**AUTOMATED TESTED.** The regression uses a score accepted by player-state
validation. The old calculation gave it 95 points. The corrected calculation
gave zero and preserved all four allocations. Normal mastery, Celestial
budgets, bonus allocation, and equipment score recalculation also passed.
Evidence is `build/server-audit-fixes/st-003/before.log` (`F627491FA07E`)
and `focused.log` (`3858EB22510A`). SHA-256 prefixes are `B47F99026825`
for `stats.go`, `609BDCD8FCF7` for `stats_test.go`, and `E9E437BDB1F6` for
`operations.md`.

Audit batch closed ST-003. Next open original item is NC-001.

### Positive maximum HP for combat actors

**NC-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
`data.go` checks maximum HP for monsters and city guards before the server
admits their definitions. Source files, editor validation, stored definitions,
and live revisions share this check. The editor already blocks monster edits.
Ordinary NPCs still accept zero maximum HP. See [NPC definitions](protocol/npc-definitions.md).

**AUTOMATED TESTED.** Source loading rejects combat actors at zero maximum HP
and accepts the noncombat fixture. The editor rejects the guard change. The
World keeps the previous revision and HP for active and idle monsters and
existing guards. New spawns use the retained HP. Channel isolation, stock
updates, and editor acknowledgement passed in the same run. Evidence is
`build/server-audit-fixes/nc-001/before.log` (`3A2E8897F721`) and `focused.log`
(`D651644A0969`). SHA-256 prefixes are `3A8C4C947DED` for `data.go`,
`3D55E534486B` for `data_test.go`, `6BBA7DD092B7` for `npc_definitions_test.go`,
and `7DEF4A86AD03` for `npc-definitions.md`.

The batch suite found a diagnostic precedence regression for definitions with
an invalid client merchant override. The existing checks now report their
original errors first. The complete data package passed on `data.go`
`6A8269A77817`. Evidence is `diagnostic-order.log` (`29C0DB001F1A`).

Audit batch closed NC-001. Next open original item is CR-003.

### Cape appearance after composition

**CR-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Lindy's first unlock and Odin's cape refinement send `UpdateEquip` (`0x36B`)
after durable acknowledgement. The owner receives the equipped slot. Visible
players receive the committed appearance without a movement frame. The
client's `TMHumanPackets.cpp` applies the visual equipment from this packet.
See [the persistence contract](server/critical-persistence-plan.md#lindy-level-unlock-batch-contract).

**AUTOMATED TESTED.** Both recipes omitted the observer appearance before the
change. After it, the owner and observer received the committed appearance.
The route stayed published and re-entry included the new cape in `CreateMob`.
No appearance was sent while the write waited. Replay, admission rejection,
and disconnect coverage also passed with the race detector. **CLIENT-TESTED**
pending for in-game appearance while walking.
Evidence is `build/server-audit-fixes/cr-003/before.log` (`317021E8E79F`)
and `focused-race.log` (`3260544C510C`). SHA-256 prefixes are `388A20BA3598`
for `critical_persistence_lindy.go`, `BB7A6C9A214F` for its test, `834F6663728B`
for `critical_persistence_advanced_crafting.go`, `FFA275BA3DC0` for its test,
and `A18959F1DB3C` for `critical-persistence-plan.md`.

Audit batch closed CR-003. Next open original item is IN-006.

### Inventory settlement and trade cancellation

**IN-006. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Deletion, split, and Cargo movement reserve both sides of an active trade.
A committed change closes the trade before it confirms the item slots. A
rejected change preserves the items and both offers. A pending invitation
uses the identity recorded by TD-001. Settlement preserves the invite on
rejection and closes only the inviter's context on success. See the
[persistence contract](server/critical-persistence-plan.md#cargo-item-swap-migration-batch).

**AUTOMATED TESTED.** Certified rejection, successful retry, peer reservation,
unknown outcomes, disconnect and shutdown passed with the race detector.
The pending-invite scenario tested inventory settlement only. The unchanged
PostgreSQL account batch adapter also passed its store package in the TCP
suite through CR-003. The first batch suite had one NPC diagnostic failure,
corrected and verified in the data package under NC-001.
Evidence is `build/server-audit-fixes/in-006/before.log` (`51F63B2E58C6`),
`focused-race.log` (`9D72A80FB13C`), and
`build/server-audit-fixes/batch-through-cr-003/go-postgres.log` (`B4EB304C855D`).
SHA-256 prefixes are `7AE9A46AD010` for `critical_persistence_account_mutation.go`,
`4E0CCED0DB9D` for `critical_persistence_inventory.go`, `C5BFFA9F0534` for
`critical_persistence_cargo_items.go`, `A22C6D20B70E` for `inventory_handlers.go`,
`170918F0F947` for `handlers.go`, `6643EF237F86` for the inventory test,
`7B36148CCC8F` for the Cargo test, and `BB0879AC324C` for the persistence plan.

Audit batch closed IN-006. Next open original item is GS-001.

The full serial Go suite through IN-006 passed against local PostgreSQL over
TCP. The final run included NC-001's diagnostic order correction. Vet, layout,
and diff whitespace checks passed. Evidence is
`build/server-audit-fixes/batch-through-in-006/go-postgres.log` (`F7403AC0F843`)
and `layout.log` (`A63726E0DA1F`).

### Honor schedule for each ghost shop listing

**GS-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Each shop registration starts its own honor interval. The World tracks each
open listing by instance and removes its deadline on unregister. The schedule
stays outside the persisted shop snapshot. Reindexing the same instance retains
its deadline. See [player shop operations](server/operations.md).

**AUTOMATED TESTED.** A close and immediate reopen used to award honor at the
old deadline, including when a different character reused the player ID. The
replacement now receives its first point at its own deadline. A stale cleanup
leaves the replacement registered. A held honor write prevents closure,
certified rejection preserves the deadline, and commit sends one letter.
The critical shop purchase tests passed in the same race run. Evidence is
`build/server-audit-fixes/gs-001/before.log` (`119E8CA9CD95`) and
`focused-race.log` (`4A30A56AAF4C`). SHA-256 prefixes are `9D635D1EF74B`
for `world.go`, `7E1A84561C94` for `spatial.go`, `A664200E086A` for
`ghost_shop_honor.go`, `C7BCD1D19693` for its test, and `66C1BDE428CC`
for `operations.md`.

Audit batch closed GS-001. Next open original item is IN-007.

### Merchant sale and active trade

**IN-007. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Validate the merchant, quote, and balance before any trade settlement. Close
the trade only after the sale commits, then send item and gold snapshots.
Reuse IN-006's account write and TD-001's pending invitation binding. A taxed
sale keeps the account and treasury in one transaction. Reserve both accounts
for an active reciprocal trade and only the seller for a pending invitation.
See the [merchant sale contract](client/port-748.md#authoritative-item-use-and-merchant-display-2026-11-02).

**AUTOMATED TESTED.** The previous handler closed offers for a stale merchant,
a stale quote, and a taxed sale awaiting its write. The focused race run passed
sale rejection and retry, unchanged offers while a sale awaits acknowledgment,
and packet order after commit. The taxed fixture covered active trades and
pending invitations. PostgreSQL covered quoted sale commit and rollback,
multi-account writes, and combined guild and account transactions. Evidence is
`build/server-audit-fixes/in-007/before.log` (`7F9C27743C13`) and
`focused-race.log` (`A7AD53683355`). SHA-256 prefixes are `5919E18FB3B4` for
`handlers.go`, `93A7AFEC8D15` for `critical_persistence_shops.go`, and
`00C3FBF56841` for `critical_persistence_guild_membership.go`.

Audit batch closed IN-007. Next open original item is LO-001.

### Log pagination and helper availability

**LO-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Resume with `journalctl --cursor` and apply the time window while scanning.
The [systemd parser](https://github.com/systemd/systemd/blob/v257/src/journal/journalctl.c#L942-L944)
rejects combining `--cursor` with `--since`. A successful seek must resolve
the same cursor. Preserve context and command errors so the panel reports a
backend failure and keeps the current page position. See the
[staff log contract](server/staff-operations.md#server-logs-and-backup-status).

**AUTOMATED TESTED.** The baseline treated cancellation and command failure
as expiration. The focused race run covered these failures, a missing cursor,
an exact cursor at the end, window boundaries, and the panel's HTTP mapping.
The journal process test used a stub. A Linux journald smoke check is pending.
Evidence is `build/server-audit-fixes/lo-001/before.log` (`CB8BFAE4D33A`) and
`focused-race.log` (`8C333855DAB2`). SHA-256 prefixes are `E452937F4301`
for `journalctl.go` and `E12DA9FA2AE9` for `staff-operations.md`.

Audit batch closed LO-001. Next open original item is LO-002.

**LO-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Close the panel's established helper connection when the request context ends.
Keep the socket deadline and the existing transport error mapping. Cancel the
callback when the exchange finishes. See the
[staff log contract](server/staff-operations.md#server-logs-and-backup-status).

**AUTOMATED TESTED.** The baseline left a response read blocked after the
caller canceled. The focused race run interrupted a blocked request write and
closed three consecutive Unix connections while waiting for their replies.
Normal pagination and the panel helper tests passed. Evidence is
`build/server-audit-fixes/lo-002/before.log` (`1ED8A19EE00E`) and
`focused-race.log` (`3E03451D5EAE`). SHA-256 prefixes are `A80BC4C0B343`
for `server.go`, `FF693EB8DF2C` for `coverage_test.go`, and `0E575DBBBE64B`
for `staff-operations.md`.

Audit batch closed LO-002. Next open original item is VS-003.

**AUTOMATED TESTED.** The full Go suite passed through LO-002 against the
configured local PostgreSQL database over TCP. `go vet ./...`, repository
layout, and diff whitespace checks passed. Evidence is
`build/server-audit-fixes/batch-through-lo-002/go-postgres.log` (`5A57BFC02698`),
`vet.log` (`1A090EFC5D4C`), and `layout.log` (`A63726E0DA1F`).

### Offline shop recovery and gameplay space

**VS-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Missing-entity recovery and normal visibility share the offline shop
publication path. Check public gameplay space before building the packet,
even when visibility tracking still contains the shop. Recovery of an already
visible public shop uses the required send path. First publication keeps the
existing scene budget. See the [wire catalog](wire-opcode-catalog.md#current-dispatch).

**AUTOMATED TESTED.** The race run covered first publication and repeat
recovery of a public shop, suppression of duplicate normal publication,
and the repair publication guard after entering a private runtime at the
same position. Evidence is `build/server-audit-fixes/vs-003/focused-race.log`
(`7DB50C7237C5`). SHA-256 prefixes are `38DED4C5B2F9` for
`character_session.go`, `A409706F787F` for `visibility.go`, `BE878CA71C84`
for `visibility_integration_test.go`, and `B4F5B011A11E` for the wire catalog.
**CLIENT-TESTED** pending for recovery during a scene transition.

The same run passed the Go check that compares the client header and server
admission constants. Both source trees specify revision 118. The last recorded
activation remains revision 117. See [current state](current-state.md).
The affected game package passed vet. The repository layout check passed.

Audit batch closed IN-007, LO-001, LO-002, and VS-003. There are 96 closed
original defects and 14 open low-severity defects. Next open item is AD-001.

**AD-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Request each configured channel in parallel under the caller's deadline. Keep
rows and totals from responding channels and mark incomplete overviews as
partial. Preserve confirmed online accounts when a channel fails to answer.
Report unconfirmed presence as unknown. Extend the existing panel response
with an optional `partial` field. See the
[staff operations contract](server/staff-operations.md#player-filters-and-boss-phase).

**AUTOMATED TESTED.** The focused race run covered a missing peer, a reply
after the read ended, the partial HTTP responses, and healthy channels over
local PostgreSQL. Portal type checks, all 117 portal tests, and the production
build passed. The bundle contains the English and Portuguese status labels.
Evidence is `build/server-audit-fixes/ad-001/focused-race.log` (`E92320C4619F`),
`portal-check.log` (`7A8CE5511E48`), `portal-test.log` (`CEE2CD20891E`), and
`portal-build.log` (`97D464055171`). SHA-256 prefixes are `9CAA0CD3D7C9` for
`game/channel_staff.go`, `563B2262E606` for `game/control.go`, `230BB1E2EDFF`
for `control/control.go`, `745E5D3F9CDA` for `webadmin/handler.go`,
`CA8D0313ECEA` for `admin.ts`, `3314B99B7A0E` for `openapi.yaml`, and
`3418B46756F0` for `api.generated.ts`.

Audit batch closed AD-001. Next open original item is QT-001.

**QT-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Place item rewards after spending inputs in `game/quest.go` (`CB14EF5C821D`).
Roll back every mutation if a reward cannot fit.
**AUTOMATED TESTED.** Both bundled priest exchanges place the reward in the
released Carry slot. A partial stack or a second reward without space leaves
the original inventory and gold intact. See
`build/server-audit-fixes/qt-001-004/focused-race.log` (`3A5E98DD0D7B6`). The
passing cases used `game/quest_data_test.go` (`22C070C6B297`) and
`game/quest_execution_edges_coverage_test.go` (`373DF5FE488E`). The obsolete
precheck assertion was removed in `game/quest_test.go` (`D8F546855819`).

**QT-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
After persistence, send changed equipment slots to the owner. Refresh visible
equipment for the owner and nearby observers in the same gameplay space.
`game/quest.go` (`CB14EF5C821D`) uses the packet contract linked from CR-003.
CR-003 covered a cape and an Odin refinement. The quest now covers a weapon
and a whole kit. The client handlers remain in `TMHumanPackets.cpp` at
`OnPacketSendItem` and `OnPacketUpdateEquip`.
**AUTOMATED TESTED.** Verify staged rewards, delayed acknowledgement, owner
slot payloads, and observer visuals. A certified rejection retains the
original equipment and emits no equipment update. See
`build/server-audit-fixes/qt-001-004/trainer-publish-race.log` (`233AFBC357C2`)
and `game/quest_data_test.go` (`3A3CF08261DC`). The initial fixture failures
remain in `focused-race.log` (`3A5E98DD0D7B6`) and `trainer-race.log`
(`BA1806C6393E`). **CLIENT-TESTED** pending for the trainer visual update.

**QT-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Reject prerequisites that reach a cycle or depend on a repeatable quest in
`model/quest.go` (`FDCF92C767AF`). Check shared chains once.
**AUTOMATED TESTED.** The focused race log above shows a passing bundled quest
load and coverage for valid unordered chains, an indirect cycle, and a
repeatable prerequisite in `model/quest_test.go` (`7564E4FBEABF`).

**QT-004. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Cap total gold after widened addition in `game/quest.go` (`CB14EF5C821D`).
Reject oversized reward stacks in `model/quest.go` (`FDCF92C767AF`) and during
grant staging. **AUTOMATED TESTED.** The focused race log above shows passing
checks for maximum input gold, exactly 255 reward units, and rollback on an
oversized second reward. See `game/quest_execution_edges_coverage_test.go`
(`373DF5FE488E`) and `model/quest_test.go` (`7564E4FBEABF`). The
[quest contract](server/operations.md#systems) records reward limits and
prerequisites in `server/operations.md` (`9255A4862486`).

Audit batch closed QT-001, QT-002, QT-003, and QT-004. There are 101 closed
original defects and nine open low-severity defects. Next open original item
is GW-004.

The shared gate for AD-001 and the four quest changes passed `go test -p 1
./... -count=1` with PostgreSQL, `go vet ./...`, and the repository layout
and local-link check. Evidence under `build/server-audit-fixes/batch-through-qt-004/`
is `go-postgres.log` (`A47B34CC357B`), `vet.log` (`1A090EFC5D4C`), and
`layout.log` (`A63726E0DA1F`).

**GW-004. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Check pending recipients against committed PostgreSQL character identities on
a five-minute cadence while claims exist. Run the read off the actor. Remove
only absent UIDs in the active channel through the guild header transaction.
Keep pending claims when the read or the transaction fails. See the
[tower war contract](guild-wars.md#tower-war) (`18D0E41DF5DF`). Sources are
`game/guild_wars.go` (`3D641C15DAE7`), `game/guild_war_medals.go`
(`7E40F1DC814E`), `game/world.go` (`4204C5BE789B`), and
`store/postgres_war_medals.go` (`9560DD6C0680`).
**AUTOMATED TESTED.** Delete a character through the normal selection request
in an isolated PostgreSQL schema. Retain its claims until cleanup commits.
Remove that UID and an older orphan, retain the offline full-inventory
recipient, preserve the other channel, and verify idempotent replay. Evidence
is `build/server-audit-fixes/gw-004/postgres-race.log` (`79BDD33A1BD9`) and
`game/guild_war_medals_postgres_test.go` (`34496ED32AAF`).

Audit batch closed GW-004. There are 102 closed original defects and eight
open low-severity defects. Next open original item is CP-002.

**CP-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Defer the affected account after admission rejection in `game/cp.go`
(`59BD292038A6`). Keep the recovery deadline and let other due accounts
proceed on later ticks. Use the existing background delay. See the
[persistence migration sequence](server/critical-persistence-plan.md#migration-sequence)
(`82F47B39703D`). **AUTOMATED TESTED.** A full queue, shutdown and invalid
binding preserve CP and avoid a second submission before the delay. A second
account proceeds and the first retries once at its next eligible time. The
activated world also committed CP recovery through local PostgreSQL. Evidence
is `build/server-audit-fixes/cp-002-ar-001/focused-race.log` (`7FCDE99CE604`)
and `game/critical_persistence_cp_test.go` (`031F3AB45C3B`).

**AR-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Show the raw draw and effective conversion chance as separate values. Keep
the conversion thresholds and forced failure on roll 1. Changed files are
`game/arch_stone_conversion.go` (`CB3EC1F36D7C`), `game/consumables.go`
(`CBFAEE4E684E`), `game/critical_persistence_equipment_consumables.go`
(`296810F62600`), `language/en.txt` (`FF3AEBDDBD18`), and `language/pt.txt`
(`FC331950CCF8`). See the [operations contract](server/operations.md#systems)
(`2B1AC662CD16`). **AUTOMATED TESTED.** The same race log checks all 100 draws
for each stone, English and Portuguese notices, and rejection rollback. See
`game/player_reports_regression_test.go` (`14EC988F4F48`).

Audit batch closed CP-002 and AR-001. There are 104 closed original defects
and six open low-severity defects. Next open original item is CE-003.

The shared gate for GW-004, CP-002 and AR-001 passed the full Go suite with
PostgreSQL, vet, and the repository layout and local-link check. Evidence
under `build/server-audit-fixes/batch-through-ar-001/` is `go-postgres.log`
(`C6606E76A2A4`), `vet.log` (`1A090EFC5D4C`), and `layout.log`
(`A63726E0DA1F`).

**CE-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Expire manual start receipts after the existing staff retention period. Reject
stale revisions before reserving receipt space. An expired successful command
cannot start a second event because its revision changed at the first start.
See `game/colosseum_control.go` (`C8D86C084F06`) and the
[staff feature contract](server/website-feature-status.md#colosseum-and-ox-controls--2026-10-21)
(`D431D8B37934`). **AUTOMATED TESTED.** A full receipt cache replays current
replies. Advancing the clock past retention allows a fresh start and rejects
the old one as stale. The HTTP authorization flow passed. See
`build/server-audit-fixes/ce-003/receipt-race.log` (`15771FEB59FA`) and
`game/colosseum_control_test.go` (`F66F84C544C9`). The first run
(`1DC80286A382`) left the test stage active. The regression now advances
through the actual event expiry tick.

Audit batch closed CE-003. There are 105 closed original defects and five
open low-severity defects. Next open original item is IN-008.

**IN-008. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Reserve reciprocal trade participants after validation. Close the offers only
after the purchase commits. Use the existing slot write in
`game/critical_persistence_purchases.go` (`17C536C16BF9`). Apply the same order
to the synchronous path in `game/hell_store.go` (`D05AA868DA3A`). See the
[Hell Gate store contract](protocol/hell-gate-store.md#existing-persistence-path)
(`9215A9153868`). **AUTOMATED TESTED.** A stale merchant and a rejected write
preserve both offers. A real PostgreSQL commit preserves both until actor
acknowledgement and then closes the trade and publishes the purchase once.
Evidence is `build/server-audit-fixes/in-008/focused-postgres-race.log`
(`4F3CD0ACD610`) and `game/critical_persistence_purchases_test.go`
(`AF3C6D85384E`).

Audit batch closed IN-008. There are 106 closed original defects and four
open low-severity defects. Next open original item is LH-001.

The CE-003 and IN-008 follow-up gate passed package vet, the repository layout
and local-link check, and `git diff --check HEAD`. Evidence under
`build/server-audit-fixes/batch-through-in-008/` is `vet.log` (`1A090EFC5D4C`)
and `layout.log` (`A63726E0DA1F`).

**LH-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Give each World ownership of its login history worker. Close its queue at
shutdown and let it finish accepted writes within two seconds. Cancel overdue
writes and count shutdown drops separately from queue overflow. Keep the
World actor free to process shutdown work for other channels. See
[login history](server/staff-operations.md#account-page-and-saved-items).

**AUTOMATED TESTED.** A standalone World drained two records and closed its
worker before replying. Repeated shutdown succeeded. In a two-channel cluster,
a stalled write was cancelled, two records were counted as dropped, and the
other channel wrote its record. Nonblocking enqueue and PostgreSQL account
history passed with the race detector. Evidence is
`build/server-audit-fixes/lh-001/focused-race-postgres.log` (`44ED62C2FDAF`).
SHA-256 prefixes are `CA80C45B167B` for `game/login_history.go`, `0561EB39A61A`
for `game/world.go`, `EB0C562973B4` for `game/channel_cluster.go`, `4FAA64BF788A`
for `game/shutdown.go`, `4E65785DCD7B` for `game/login_history_coverage_test.go`,
`20596F8F5485` for `game/staff_ops_test.go`, and `3F219A22F667` for
`server/staff-operations.md`.

Audit batch closed LH-001. There are 107 closed original defects and three
open low-severity defects. Next open original item is WC-001.

**WC-001. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Use the World portal selector in the staff zone endpoint. Align the exact
block to the attribute grid. Apply the one-tile margin after all exact
matches. Return the selected configured route with its destination and fee.
See [cell rules](server/staff-operations.md#world-map-instances-and-content-index).

**AUTOMATED TESTED.** The authenticated zone endpoint returned the installed
Noatum route at its source, aligned edge, and diagonal margin. An exact
neighbor replaced the overlapping margin, and a tile outside the range had
an empty route list. The game selector, fee, coordinate bounds and portal
consumer tests passed. Evidence is
`build/server-audit-fixes/wc-001/portal-selection.log` (`7DD44DC2DB38`).
SHA-256 prefixes are `9F7140F4B423` for `model/teleport.go`, `7BAD2AE345AF`
for `model/model.go`, `8473A7A6E4EA` for `staffcontent/zones.go`,
`6DC6FCD4DC8A` for `game/teleports.go`, `90B43592F687` for `game/kefra.go`,
`CEAA95398864` for `game/kefra_access.go`, `C22FFCDDEF73` for
`game/hell_gate_portals.go`, `E2FCC1332BC5` for `game/teleports_test.go`,
`C3691862791B` for `game/big_cube_entry_test.go`, `E9197E9B8478` for
`game/kefra_access_test.go`, `0ACEE4F1DF5E` for `game/hidden_valley_test.go`,
`0B95BD9A9D83` for `webadmin/world_content_test.go`, and `FFBD75723119`
for `server/staff-operations.md`.

Audit batch closed WC-001. There are 108 closed original defects and two
open low-severity defects. Next open original item is WA-002.

**WA-002. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Use one GET and HEAD predicate for origin checks, read authorization and
dispatch. Let ServeMux enforce the configured write methods. Preserve CSRF
and content-type validation on mutations. See
[staff HTTP operations](server/staff-operations.md).

**AUTOMATED TESTED.** A loopback HTTP server returned status 200, JSON
headers, and an empty body for authenticated HEAD on the affected routes
and the read-only account directory. Missing authentication returned 401,
a write without CSRF returned 403, and HEAD on a write-only route returned
405. The race test passed. Evidence is
`build/server-audit-fixes/wa-002/head-race.log` (`57725C64E68B`).
The initial account directory fixture lacked its read capability
(`http-methods-race.log`, `A81924A8B425`). The other checks in that run passed.

SHA-256 prefixes in `internal/webadmin` are `C9CC041B3827` for `handler.go`,
`124FA815C7D7` for `bosses.go`, `24E7A6B5C37F` for `colosseum.go`,
`86871F2251BD` for `global_drop.go`, `13463598F8B3` for `npc_definitions.go`,
`FBE4C63025BC` for `ox_event.go`, `7174B42BF5E3` for
`persistence_recovery.go`, `3E2B026CA4BD` for `quiz.go`, `3D37B6EE44F1`
for `premium.go`, `A8DD37AD375E` for `world_content.go`, `ED6D0F34210B`
for `pvp_door.go`, `799866AE06AF` for `staff_ops.go`, and `E817B6B438BA`
for `read_methods_test.go`. The staff operations document is `4AF6591ADBC8`.

Audit batch closed WA-002. There are 109 closed original defects and one
open low-severity defect. Next open original item is WA-003.

**WA-003. Corrected locally. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Run audit and login retention separately from the audit writer. Cancel
retention on close. Give the writer five seconds to drain accepted entries.
Log backlog at the deadline. Count queue overflow and shutdown loss in
separate counters. Keep stderr as the audit authority. See
[audit history](server/staff-operations.md#audit-history).

**AUTOMATED TESTED.** A blocked retention call allowed new audit appends.
Graceful close cancelled that call and drained the writer. A stalled write
reported one queued entry at the deadline and counted two shutdown drops
after cancellation. The overflow, retention bounds, and PostgreSQL audit
history checks passed with the race detector. Evidence is
`build/server-audit-fixes/wa-003/retention-race-postgres.log` (`AD5E91325AF0`).

SHA-256 prefixes in `internal/webadmin` are `C96BE5C4E8A9` for `handler.go`,
`8DBC06C89A6E` for `staff_ops.go`, `09B2FD3CE245` for `account_history.go`,
`B14600819B93` for `audit_writer_edges_coverage_test.go`, `E3A9CDCDD4F8` for
`audit_reproducers_and_edges_test.go`, `12A61E6764BB` for `staff_ops_test.go`,
and `9E30CAB9CDCF` for `account_history_test.go`. The staff operations
document is `1464FDFD09D5`.

Audit batch closed WA-003. All 110 original defects have a closed disposition.
The remaining validation items are CH-001, CR-002, and GW-005. Next open
item is CH-001.

The LH-001 through WA-003 integration gate passed the full Go suite with
PostgreSQL, `go vet ./...`, the layout and local-link check, and
`git diff --check HEAD`. Evidence under
`build/server-audit-fixes/batch-through-wa-003/` is `go-postgres.log`
(`F01EE6942369`), `vet.log` (`E3B0C44298FC`), and `layout.log`
(`FE2BCACAD1FE`).

**CH-001. Expected behavior. STATICALLY VERIFIED.**
Keep the cap and exclusion of both challenge principals in
`game/player_challenge.go`. The supplied `TMSRVIN.c` lines 77244–77285
select the highest supporting level, apply the advanced formula, cap each
rating at 2, and compare the results for modes 1 and 2. The saved thunk map
resolves `0x4B1668` to `0x4C61D0`. The body at lines 20085–20088 checks
whether the final face digit exceeds 5. The reference executable SHA-256 is
`27EE313BB4B4D4A0D897DAC9A188D8249068CE701311CBDA1E24AD28C5E43642`.

Two rosters without support both rate 0. For full rosters a supporting
level of 10 and one of 300 produce the same cap. Ordinary level 1 rates 1.
Advanced level 1 rates 2. The Go adapter rates the roster admitted to the
match. The reference iterates party slots before arena placement. The
finding concerned the formula and the two principals. Source
`game/player_challenge.go` is `CFC9F5528CDF`. See the
[challenge contract](guild-wars.md#noatum-and-player-challenge-runtime)
(`D0656B1F3160`).

Audit batch resolved CH-001. Next open item is CR-002.

**CR-002. Suspicion confirmed and corrected locally. `MODERNIZACAO_COMPATIVEL`.**
**STATICALLY VERIFIED.** The supplied 7.59 `TMSRVIN.c` lines 50872–50923
change the Soul configuration, recalculate the score, and send it in the
same operation. The Go Ehre handler now recalculates an active Soul Limit
after the recipe commits. Keep the original effect expiration. Publish the
new score to the owner and observers. See the
[Soul Limit contract](server/kibita-soul.md#learn-soul-limit-with-a-secret-stone).

**AUTOMATED TESTED.** Synchronous and critical commits updated STR and INT
while keeping current HP and the same affect. While the database proposal
was held, the live configuration and score stayed unchanged. Rejections
kept the prior score. The owner and observer each received one score packet
on commit. Later damage-state recalculation preserved the settled bonuses.
The focused race test passed. Evidence is
`build/server-audit-fixes/cr-002/soul-score-race.log` (`E111FF8587FB`).
The first fixture inspected encrypted frames (`active-soul-race.log`,
`CAE4D8896048`). The existing Soul tests in that run passed.

SHA-256 prefixes are `10EB1E0C1865` for `game/crafting_advanced.go`,
`CB238192A31E` for `game/critical_persistence_advanced_crafting.go`,
`DEFE4F447643` for `game/critical_persistence_advanced_crafting_test.go`,
and `DB90DC27BCE6` for `server/kibita-soul.md`.
**CLIENT-TESTED** remains pending for score and effect presentation.

Audit batch resolved CR-002. Next open item is GW-005.

**GW-005. Expected behavior. STATICALLY VERIFIED. AUTOMATED TESTED.**
The final eligible Noatum observation defines the capture. The local 7.59
`TMSRVIN.c` checks eligibility at line 68586 and awards the seal at lines
68742–68784 in the same call. The reference executable SHA-256 is
`27EE313BB4B4D4A0D897DAC9A188D8249068CE701311CBDA1E24AD28C5E43642`.
`guild_war_noatum.go` submits the resulting capture as a guild transaction.
The actor publishes the committed result after it installs the new registry.
Player movement, death, and disconnect after submission leave that result valid.

`guild_war_noatum_postgres_test.go` checked a missed final observation,
followed by a valid capture. It delayed application of the PostgreSQL result
until the leader left the tile, died, and disconnected. Ownership and fame
changed once in the live and reloaded registries. Later samples queued no
write. `TestCastleDomainCriticalAcknowledgement` covers certified rejection.
The focused race run with PostgreSQL passed. Evidence is
`build/server-audit-fixes/gw-005/capture-ack-race-postgres.log` (`D230FE3374F4`).
The first fixture injected an extra completion and triggered the queue's
maintenance guard. The final fixture repeats normal samples after settlement.

The gameplay code retains the existing capture rule. Updated its description
in `guild_war_castle.go` and the [guild wars contract](guild-wars.md#noatum-and-player-challenge-runtime).
**CLIENT-TESTED** remains pending for seal and settlement presentation.

Audit batch resolved GW-005. All five validation items have a closed
disposition. No audit defect ID remains open.

### Server audit closeout

The audit covered 450 files and 99,721 lines in the daemon and its embedded
inputs at the recorded baseline. The inventory excluded 16,870 files and
2,900,546 text lines. These include installed dependencies, test inputs,
runtime data, generated files, documentation, and separate tools and portals.
The review has zero pending files and lines. See the historical inventory
and file ranges under `build/server-static-audit/`.

| Queue | Corrected locally | Specified or expected behavior | Open |
| --- | ---: | ---: | ---: |
| High severity | 4 | 0 | 0 |
| Medium severity | 60 | 1 | 0 |
| Low severity | 45 | 0 | 0 |
| Items initially requiring validation | 2 | 3 | 0 |
| Total | 111 | 4 | 0 |

The [server optimization plan](server/server-correction-plan.md#server-source-audit-optimization-plan)
assigns the 54 historical opportunities to delivery or backlog. **PE-036 is
closed.** The unreachable leader branch is absent. The guild membership check
still protects concurrent changes.
[Kingdom persistence](../SOURCE/SERVER/internal/game/critical_persistence_kingdom.go).

**STATICALLY VERIFIED.** The ordinary connection sequence aligns on the
7.48.118 source pair. The last documented activation is 7.48.117. See
[current state](current-state.md#source-and-candidate).

| Stage | Current source verdict |
| --- | --- |
| Endpoint and TCP | Matches for configured IPv4 addresses and game ports. |
| InitCode and framing | Matches on the four-byte little-endian InitCode, packet header, and login frame encoding. |
| Build admission | `0x20D` carries protocol 748 and build `0x02EC0076`. The server accepts that line at revision 118 or later. The selector requires four-character credentials. The authenticator also supports shorter legacy values. |
| Account authentication and selection | The actor keeps one authentication phase through settlement and reload. `0x10A` transitions the client to character selection. See HS-004. |
| Character selection and world entry | `0x213` requests the slot. `0x114` confirms the slot and its guild before the field opens. Player projections preserve the thirteenth name character and CP. See HS-001 and HS-002. |
| Initial field frames | Field setup precedes later world updates. The confirmation carries all 20 shortcuts across its two segments. See HS-003. |
| Optional integrity exchange | Request `0x1C1` and response `0x2C2` agree on the 24-byte frame. Runtime loading of the probe animation remains pending. |

**AUTOMATED TESTED.** The admission and entry tests passed in
`build/server-audit-fixes/handshake-focused-race.log` (`3AB4FDC99FFB`).
The Release client build with `-NoDeploy` and its architecture gate passed in
`client-entry-build.log` (`985E8C990E8B`) in the same directory. The client
artifact hash starts with `8EA1E5D60199`. See the later batch receipts for
server results and PostgreSQL scenarios.

The full Go suite with PostgreSQL and `go vet ./...` passed through WA-003.
After CR-002 and GW-005, `go test -p 1 ./internal/game ./internal/model -count=1`
passed with PostgreSQL in `build/server-audit-fixes/final/go-game-model-postgres.log`
(`2ABB2AF590E2`). Vet passed for both packages. The layout and local links
passed in `final/layout.log` (`FE2BCACAD1FE`). `git diff --check HEAD` passed.

**CLIENT-TESTED** remains pending for the exact 7.48.118 pair. Exercise
accepted and rejected login, both name views, delayed selection with distinct
guilds, the first shortcut display, and the optional integrity asset.
The MV-002 catch-up behavior under high latency also awaits in-game acceptance.

### Server optimization phase 1

**PE-045. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
Session issuance in `webadmin/handler.go` updates state under the mutex and
writes the response after release. Login uses the capabilities from the
verified staff record. See the [staff session contract](server/staff-operations.md#staff-sessions).

**STATICALLY VERIFIED. AUTOMATED TESTED.** Before the change, both anonymous
issuance and login blocked an unrelated staff recheck past the 250 ms fixture
limit. In both corrected cases the recheck returned while the response was
still held. Staff reads before the login response fell from two to one.
The focused race run also passed session capacity, expiry, address binding,
replacement, logout and revocation. Evidence under
`build/server-optimization-phase1/pe-045/` is `before.log` (`CAEF653DFCA1`)
and `after-race.log` (`B6B7B6C8DD18`). The timings describe the controlled
fixture. **CLIENT-TESTED** does not apply to this internal web change.

**CL-004. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
`game/channel_outbox.go` and `store/postgres_channel_messages.go` use separate
command and reply readers. Each delivers one page before reading another.
The forward cursor and short-page upper bound share a database snapshot.
The recent scan has a fixed upper ID. Reads and delivery observe cancellation.
See the [channel message contract](server/server-correction-plan.md#w9-phase-4-status--channel-messages-2026-11-01-source-only).

**STATICALLY VERIFIED. AUTOMATED TESTED.** Before the change the first
command was still waiting at 250 ms while the next read was held. After the
change all 500 commands of the first page arrived in order during that hold.
With a full actor queue, the reply arrived ahead of 1,505 queued commands.
All commands then arrived in order. The race tests with PostgreSQL covered
channel delivery, duplicate suppression, a blocked read deadline and a
late commit with a lower ID than the delivered cursor. A separate race test
canceled delivery while the actor queue was full and left the queue intact.
Evidence under `build/server-optimization-phase1/cl-004/` is `before.log` (`A8DD30526C55`),
`after-race-postgres.log` (`49275202FEB1`), `late-commit-postgres.log`
(`8826FDB04ED0`) and `cancel-delivery-race.log` (`3A57905133C2`).
The 250 ms bound is from the controlled fixture.
**CLIENT-TESTED** remains pending for player-visible cross-channel delivery.

**PE-010. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
`game/nightmare_run_history.go` keeps known party counters through the longest
applicable admission window and the existing combat recovery period. The actor
checks at most once per minute during its periodic instance flush. Pruning
waits for outstanding globals writes and persists through the channel's globals
row. See the [instance behavior](server/operations.md#systems).

**STATICALLY VERIFIED. AUTOMATED TESTED.** In the same PostgreSQL fixture, an
idle-channel flush originally left 173 counters and 8,089 serialized JSON bytes.
After pruning, reload returned 6 counters and 240 JSON bytes, also after 48 more
hourly occurrences. This measures the counter map only. The race tests covered
admission rejection across the hour, recovery cutoff, a repeated local-clock
window, queue rejection and retry, and neighbor-channel isolation. Untimed,
unknown and malformed keys survived reload. Evidence under
`build/server-optimization-phase1/pe-010/` is `before.log` (`668E13926606`) and
`after-race-postgres.log` (`7F9E9DACDE5D`). **CLIENT-TESTED** remains pending for
in-game admission and reconnect acceptance.

**Shared gates.** The full Go suite passed in 30 packages with PostgreSQL.
`go vet` and the repository layout and link checks passed. The receipts in
`build/server-optimization-phase1/` are `full-postgres.log` (`8A7DDC33DEC4`),
`vet.log` (`2095D5302E46`) and `layout.log` (`B324041CC88B`). The files validated
on `main` at `95276538c` are identified in `source-manifest.log` (`E6980E352F51`).
The existing local client settings warning remains in the layout receipt.

### Server optimization phase 2

**PE-025. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
The autosave slice filters by bucket and retry deadline before reading write
reservations. The account fence and queue admission read UIDs by character
index. The UID collection normalizes the account name once per account.

**STATICALLY VERIFIED. AUTOMATED TESTED.** Across five single-CPU runs, a slice
with 900 accounts and the selected bucket fenced went from 1,021.9 to 36.3 µs
median. The isolated four-character write fence went from 297.5 to 131.6 ns
median. Allocations stayed at zero for the slice and two for the isolated check.
The race tests covered bucket distribution, sibling and removed sidecar UIDs,
duplicate UID rejection, certified retry and PostgreSQL write ordering.
Evidence in `build/server-optimization-phase2/` uses the `pe-025-` prefix.

**PE-029. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
The timed item sweep finds expired slots before taking a snapshot. The proposal,
acknowledgement and synchronous fallback use the same removal list.

**STATICALLY VERIFIED. AUTOMATED TESTED.** Across five runs with 64 accounts
and no expired items, the staged sweep went from 547.8 to 56.0 µs median and
from 2,310,440 to 2,344 bytes per sweep. The synchronous sweep went from
331.7 to 53.5 µs median and from 1,315,112 to 2,344 bytes. Race tests covered
all item locations, paused fairies, refusal, retry, login rollback and held
or unknown writes. Evidence uses the `pe-029-` prefix.

**PE-033. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
The war economy checks the weekly calendar, legacy reset marker and bid
migration before cloning the registry.

**STATICALLY VERIFIED. AUTOMATED TESTED.** The idle economy heartbeat with
100 guilds and 24 members each went from 39.7 µs to 142.4 ns median and from
190,608 to 16 bytes across five runs. Race tests covered the upgrade baseline,
marker synchronization, registration close, weekly reset, channel scope,
acknowledgement and rejection. Evidence uses the `pe-033-` prefix.

**PE-005. PostgreSQL measurement complete. Ledger batching deferred.**
Three paired fixture runs exercised the normal batch save with a leased
four-character account and its sidecar. Idle saves skipped 24 of 25
transactions in each run. Changed EXP with identical items and names used
30 SQL calls per save, including 22 character and name calls, one ledger read
and zero ledger writes. Moving two items used 33 calls, including three ledger
writes. Median save time was 1.01 ms idle, 4.39 ms for EXP and 4.70 ms for
item moves. The existing eight-account ledger writer benchmark measured
44.75 ms median per batch. See `pe-005-postgres.log` for per-stage timings.

**AUTOMATED TESTED.** The normal save benchmark verifies the lease, commits,
skip behavior and expected ledger writes on PostgreSQL. Character and name
maintenance makes most SQL calls. The isolated writer does not measure
worker queueing, parking or contention under channel load. Keep production
SQL as it is until a matched profile shows where worker time goes.

**PE-024. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
`consumables.go` shares the restore calculation with staged writes.
`critical_persistence_basic_consumables.go` checks Cancellation, cooldown
and available HP or MP before making an account proposal. The live account
still changes only after a successful acknowledgement.

In five paired runs for a four-character account, median admission fell
from 6.62 to 0.55 µs at full resources, 6.54 to 0.57 µs under Cancellation
and 6.77 to 0.58 µs during cooldown. Each refusal fell from 36,320 to 576 B
and from ten to six allocations. Accepted admission measured 121.3 and
130.1 µs with overlapping run ranges and the same 147,240 B and 54
allocations. The benchmark alone does not establish an accepted-path change.

**AUTOMATED TESTED.** The focused race suite covered partial restoration,
clamping, the exact cooldown boundary, cancellation, inventory resync and
legacy rollback. The same run passed PostgreSQL commit and ledger rejection
for other staged consumables. Evidence uses the `pe-024-` prefix.

**PE-027. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
`critical_persistence_account_mutation.go` runs the producer check at
admission. It compares retained account, coin and trade state at settlement.
`indexed_use_items.go` copies the live character for Adamantite rollback
only on the synchronous path.

Median accepted admission fell from 115.3 to 19.3 µs and 110,768 to
75,024 B with one account. With a reciprocal trade it fell from 231.3 to
34.2 µs and 218,368 to 146,880 B. Producer refusal fell from 103.5 to
8.7 µs without trade and from 216.1 to 14.1 µs with trade. These benchmarks
measure admission and fixture cleanup without worker I/O.

**AUTOMATED TESTED.** The focused race suite verified the producer check at
admission and both settlement outcomes. It covered retained offers, stale
identity, unknown results, gate reservation and staged and synchronous
Adamantite settlement. Evidence uses the `pe-027-` prefix.

**WF-002. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
`wire/drop_list.go` checks the monster mask by byte. Item listings check
the reserved bits and copy only an accepted mask.

Median parser time fell from 5,812 to 289.7 ns for monster listings and
from 5,681 to 70.5 ns for item listings. A reserved tail bit fell from
5,877 to 49.1 ns and from eight to zero allocated bytes. Accepted queries
still allocate eight bytes for the fixture search text.

**STATICALLY VERIFIED.** Keep both versions, detail offsets, the result
layout and the existing parse-before-cooldown order.
**AUTOMATED TESTED.** The race suite verified each individual mask bit in
both versions and list modes. It also checked exact details, paging,
cooldown, malformed frames and the read-only actor path.
Evidence uses the `wf-002-` prefix.

**WF-001. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
`wire/codec.go` and `wire/skill_hits_wide.go` write the native prefix
and wide damage into one packet buffer.

Median physical attack serialization fell from 52.2 to 31.4 ns and
112 to 64 B. Flank fell from 56.4 to 35.6 ns and 128 to 80 B. Single
skills fell from 51.3 to 37.0 ns and 112 to 64 B. The 13-target skill
fell from 256 to 160 B with overlapping times of 198.0 and 199.7 ns.
All four cases use one allocation, down from two.

**STATICALLY VERIFIED. AUTOMATED TESTED.** The 38-packet corpus matched
the baseline SHA-256 `178725deef28ad1a7f1787a2120c4838ad29ac9d2506b658d260da64d0a1e0a4`.
The race suite covered layout, target order, overflow, misses, healing,
physical handlers and PvP across class pairs. Evidence uses the `wf-001-`
prefix. **CLIENT-TESTED** remains pending for live rendering.

**PE-013. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
`drops.go` reads citizenship, equipment gems and the Huntress passive
once, when the first eligible carry item is reached. It checks the timed
fairy at the original roll and item-option decision points.

For 32 eligible carry entries that miss, the median fell from 508.0 to
80.8 ns per entry. The fixture retained one allocation of 9,472 B per
kill. The fixed-seed fixture matched the baseline item effects, inventory,
ground fallback, gold cap, drop order and random draws with an active
fairy and with a fairy that expires during the kill.

**STATICALLY VERIFIED. AUTOMATED TESTED.** The focused race suite covered
ordinary loot, boss fallback, gems and fairy lifetime. The PostgreSQL
kill suite covered commit, rejection and lost acknowledgements after
each outcome. Evidence uses the `pe-013-` prefix.

**Shared gates.** The full Go suite passed in 30 packages with isolated
PostgreSQL. Vet, repository layout and local links passed. Evidence in
`build/server-optimization-phase2/` includes `full-postgres.log`
(`B45511F54E5A`), `vet.log` (`2095D5302E46`) and `layout.log`
(`B324041CC88B`). The layout receipt preserves the existing warning for
local client settings.

`source-manifest.log` (`7E84D4FEE5D1`) records the working source on
`main` at `95276538c` and Go 1.26.11 on Windows. The Go benchmarks
compare five single-CPU runs per variant in the same working tree.
Matched channel and room load, worker queueing and client rendering
remain pending. Use the local timings for the measured fixtures.

### Server optimization phase 3

Use `build/server-optimization-phase3/` for profiles, raw counters,
benchmark fixtures and test logs. The comparison starts from local
`main` at `95276538c09099b2e734415976987c6c707b4964`, with 392 tracked
changes and 54 untracked entries already present. Go 1.26.11 built the
server and load generator from this tree.

The TCP trial uses two loopback endpoints in one channel cluster, an
isolated PostgreSQL 18.6 schema per run, and 120 Foema bots per channel.
Each round uses a 36-second ramp, 110-second duration and 50% movement
mix. A plateau starts after ten consecutive full-population snapshots.
Each CPU profile spans 40 seconds. Compare counters over the same
window and sample retained heap after an explicit GC. Private room
fixtures execute the same game functions in two channel worlds.

**PE-009. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
Instance perception resolves the stage and center once per member scan.
Target selection uses the authoritative member iteration and keeps its
runtime, distance, visibility and tie checks.

**STATICALLY VERIFIED. AUTOMATED TESTED.** Five runs across two channel
worlds used six overlapping rooms per channel, 12 members and 36 mobs
per room, and 48 public players per channel. Median time fell from
211.55 to 140.85 µs per combined scan (33.4%). Both versions allocated
zero bytes and returned the same checksum. The race suite checked the
live target filter, the stage override, tie order, Hide expiry, public
visitors, concurrent chamber isolation and Nightmare cleanup.
See `focused-before.log`, `pe-009-candidate.log` and `pe-009-race.log` in
`build/server-optimization-phase3/`.

**PE-012. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
The Rune Track refill scan checks the generator label before reading
`mobsByID`. The live count uses the same HP and death checks.

**STATICALLY VERIFIED. AUTOMATED TESTED.** Five runs used two populated
rooms per channel, at 69 and 60 mobs, with the installed Uxmal generators.
Median time for the four refill passes fell from 403.82 to 164.21 µs
(59.3%). This fixture measures full rooms. It does not time new spawns.
The race suite passed production population validation, all seven room
objectives and objective marchers. See `focused-before.log`,
`pe-012-candidate.log` and `pe-012-race.log`.

**PE-016. Implemented and validated locally. `MODERNIZACAO_COMPATIVEL`.**
Prepared worlds index their own NPC definitions by normalized name. Each
key retains the first match and the pointer to the live channel definition.
Permanent generator binding keeps its existing exact-name precedence.

**STATICALLY VERIFIED. AUTOMATED TESTED.** The installed catalog, terrain
and Uxmal content produced 116 mobs per burst across two channels. In
five single-CPU runs, median time fell from 2.537 to 0.289 ms (88.6%).
Allocated bytes fell from 757,750 to 347,422 per burst. Allocations fell
from 27,249 to 344. The fixture has no socket observers. The race suite
checked aliases, first-match precedence, case, live updates, and pointer
ownership across channels. See `extra-focused-before.log`,
`pe-016-candidate.log` and `pe-016-race.log`.

#### Public two-channel comparison

The first four trials alternated the baseline and the two-change build
with PE-009 and PE-012. Two more trials checked the final build against
the baseline in reverse order. Each admitted all 240 bots and reported zero
unexpected disconnects or errors. The sampled windows had no world panics,
rejected or indeterminate durability outcomes, or empty pool acquisitions.

| Trial | Queue p99 (ms) | Handler p99 (ms) | Tick p99 (ms) | Loop lag p99 (ms) | Sampled CPU (s) | Allocated (MiB) | Retained (MiB) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Baseline 1 | 5 / 5 | 1 / 1 | 5 / 25 | 1 / 5 | 3.82 | 256.0 | 141.03 |
| PE-009 and PE-012, 1 | 5 / 5 | 1 / 1 | 10 / 10 | 1 / 10 | 4.82 | 250.3 | 145.17 |
| Baseline 2 | 5 / 5 | 1 / 1 | 5 / 10 | 5 / 5 | 3.74 | 248.6 | 149.28 |
| PE-009 and PE-012, 2 | 5 / 5 | 1 / 1 | 10 / 10 | 1 / 10 | 4.94 | 251.5 | 137.82 |
| Final with PE-016 | 1 / 5 | 1 / 1 | 5 / 10 | 5 / 5 | 4.16 | 256.2 | 137.78 |
| Baseline recheck | 5 / 5 | 1 / 1 | 10 / 10 | 1 / 5 | 4.17 | 249.1 | 153.82 |

Each latency pair reports channel 1 and 2 histogram upper bounds. The
writer and persistence worker account for much of the initial sampled
CPU difference. The Windows process counter measured 4.58 seconds
for the final build and 5.75 for the baseline recheck. The sampled CPU
increase did not recur with the final build. These runs establish
the public latency bounds and admission results. Treat global CPU and
heap effects as inconclusive. See `paired-summary.log`,
`public-cpu-crosscheck.log` and each trial's `comparison.json`.

PE-005 remains closed for the measured SQL decision. Across all six
trials, autosave worker p99 was in the 5–10 ms buckets. Queue p99 before
the worker used 25 ms in three rounds and 50, 100 and 225 ms in the others.
The public trace does not attribute that tail to ledger statements.
Keep the existing SQL decision.

#### Conditional backlog decisions

| ID | Disposition and evidence |
| --- | --- |
| PE-019 | Defer a live membership index. PE-009 removed the repeated member check and showed a gain without new state. Leave entry, restore, rollback and exit ownership as it is. |
| PE-011 | Defer. The TCP profile did not exercise offline Nightmare return hints or queued war medals. The UID lookup uses the channel index for hits and a repair scan for misses. Measure the real miss rate before changing that fallback. |
| PE-015 | Defer. The TCP cohort used movement and combat. It did not measure item transfer, inventory copy or mutation admission with trade. |
| PE-023 | Defer. The cohort did not measure accepted or rejected inventory consumable dispatch. A comparison must use the actual rule mix and include rejected uses. |
| PE-017 | Defer. The combat sample combines skills and movement. It does not isolate the area target set, ordering or deduplication cost. |
| PE-018 | Defer. The sample lacks representative lethal combat and cannot isolate duplicate collection of reward accounts. |
| PE-020 | Defer. The sample lacks isolated score derivation and target refresh measurements. |
| PE-007 | Defer. The public cohort does not write keyed instance state. Test a held write with unrelated runtimes in both supported process layouts before changing acknowledgement copies. |
| PE-032 | Defer. The separate tower fixture covers a stable war window. It does not exercise repeated combat membership resolution. |
| PE-034 | Defer. The stable war fixture has no large keyed guild write or retry. |
| PE-035 | Defer gate and tower indexing. Five runs with an active tower window, 7,000 mob entries and 400 ground items per channel spent 93.09 µs median across two once-per-second heartbeats. The fixture does not measure active siege actions. |
| TR-002 | Defer output diagnostics changes. The public profile measures the writer, whose cumulative samples include framing and I/O. It does not establish a material cost for timing buckets. |
| TR-003 | Defer inbound validation changes. Its cumulative cost was zero to two 10 ms CPU samples per 40-second window. Keep the current accepted frame variants. |
| PE-043 | Defer rate-key changes. Normal movement, combat and admission did not show a rate-key hotspot. Chat or deliberately rate-limited traffic needs its own measurement. |
| PE-040 | Defer catalog pools. The public cohort did not buy from the Hell Store. Keep the current ordered draw until purchase profiling supports a change. |

The PE-027 settlement follow-up measured the real acknowledgement callback
with four-character accounts. Five runs across two worlds took 205.05 µs
and 71,520 bytes per pair of single-account checks. Reciprocal trade took
433.41 µs and 143,040 bytes per pair. The fixture excludes database I/O,
reservation release and packet publication. This measures local allocation
cost. Trade settlement frequency under live load remains unknown. Keep
the existing comparator and the closed admission result. See
`extra-focused-before.log`.

#### Validation

**AUTOMATED TESTED.** The affected Go game package passed with the
local PostgreSQL test service configured. The package run excluded the
ten tests already covered by the three focused race runs. Package vet
passed. The PostgreSQL receipt confirms removal of the six TCP schemas.
See `game-postgres.log`, `vet.log` and `postgres-receipt.log`.
The source manifest and per-trial receipts record source and binary hashes.

**2026-12-01. AUTOMATED TESTED.** A focused server fixture attached two
worlds to one channel cluster and decoded encrypted outbound 7.48
frames from each session queue. A test clock controlled event ticks. The
fixture and separate race-test logs are in `build/server-optimization-phase3/`.

| ID | Result in channels 1 and 2 | Evidence |
| --- | --- | --- |
| PE-009 | Passed. The Magic Chamber monster acquired the nearest room member and sent one attack frame to each member. The public visitor on the same tile and the other channel received no frames. Both channels used the same runtime and actor IDs. | `pe-009-server-packets.log` |
| PE-012 | Passed. Both Rune Track members received the death frame before removal. The next tick published one replacement for installed generator 5802. A subsequent tick produced no duplicate. The public visitor and the other channel received no frames. | `pe-012-server-packets.log` |
| PE-016 | Passed. Both Rune Track members received one 328-byte creation frame from installed generator 5799. The name, mesh, level and HP matched the `HellAmonChief` definition. The public visitor and the other channel received no frames. | `pe-016-server-packets.log` |

**CLIENT-TESTED remains pending.** The native 7.48.118 client displayed
both local channel choices. The request shifted to server-side checks
before world entry. The gameplay checks used test sessions.

### Server optimization phase 4

On 2026-12-01, the inventory batch started from local `main` at
`95276538c09099b2e734415976987c6c707b4964`. The tree had 393 tracked
changes and 54 untracked entries. Go 1.26.11 built both sides of each
comparison. Nine matched pairs alternated run order on one logical
processor. Each fixture alternated between two channel worlds.
`build/server-optimization-phase4/` holds the fixture, source manifest,
binary hashes, raw pairs, summaries and validation logs.

#### PE-015 — Loot reception

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
An ordinary pickup writes only the selected Carry slot. Gold Fairy merges
stage visible slots and commit only when every remaining unit fits.
Automatic placement checks for space before generating or normalizing a
UID. Explicit ground pickup retains its existing identity path.

| Workload | Median before → after | Pairs faster |
| --- | ---: | ---: |
| Ground pickup into requested slot | 311.90 → 22.24 ns/op | 9/9 |
| New drop into last available slot in the fixture | 477.80 → 205.00 ns/op | 9/9 |
| New drop with full Carry | 261.60 → 33.54 ns/op | 9/9 |
| Gold Fairy multistack pickup | 911.00 → 870.10 ns/op | 5/9 |
| Gold Fairy full Carry rollback | 615.70 → 526.50 ns/op | 9/9 |

Full Carry dropped from 32 to 0 B/op for new loot and from 16 to 0
B/op for the failed Fairy merge. The successful multistack timing
overlapped run variation. The fixture measures inventory placement before
persistence or network delivery. See `pe-015-summary.log`.

**AUTOMATED TESTED.** The focused race run verified explicit and fallback
slots, UID, slot 63, stack merge and rollback, trade reservation and
duplicate pickup. The local PostgreSQL cases passed for committed global
loot recovery and Water ground reward restoration, certified rejection
and successful pickup. See `pe-015-validation.log`.

#### PE-023 — Consumable dispatch

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Resolve the installed volatile rule once after Fairy Flash. Reuse it for
OX, donation coins, critical dispatch and the synchronous fallback.
Keep handler order and the existing catalog and trade checks.

| Workload | Median before → after | Pairs faster |
| --- | ---: | ---: |
| Potion refused at full HP | 2.189 → 1.460 µs/op | 9/9 |
| Potion refused at full HP during trade | 2.458 → 1.700 µs/op | 9/9 |
| Chamber ticket refused | 7.822 → 6.839 µs/op | 9/9 |
| Unknown item refused | 0.986 → 0.376 µs/op | 9/9 |
| Potion admitted | 37.794 → 35.750 µs/op | 7/9 |
| Potion admitted during trade | 58.829 → 57.210 µs/op | 7/9 |

The clear gain was in rejected requests. Accepted potion timings
overlapped run variation. The fixture includes actor admission and a
synthetic reservation release for accepted requests. It excludes database
I/O and client rendering. See `pe-023-summary.log`.

**AUTOMATED TESTED.** The focused race run verified Fairy Flash, OX
admission, donation coins, missing catalog entries, instance tickets and
legacy refusals. Settlement tests covered held writes, rejection and
trade disconnect. PostgreSQL verified the native consumable commit and
ledger rejection paths through the dispatcher. See `pe-023-validation.log`.

The combined build and vet passed for the game and server command.
Separate consumer tests passed for shops, quiz rewards, war medals and
ascension recipes. See `server-build-hash.log`, `vet.log` and
`consumer-validation.log`.

**CLIENT-TESTED pending.** The acceptance checks used the 7.48 server
handlers and test sessions.

### Server optimization phase 5

On 2026-12-01, the area combat and rewards batch started from local
`main` at `95276538c09099b2e734415976987c6c707b4964`. The tree had 395
tracked changes and 54 untracked entries. Go 1.26.11 built both sides.
Nine pairs alternated build order on one logical processor. Each fixture
alternated two independent channel worlds in one process.
`build/server-optimization-phase5/` holds the fixtures, source and binary
hashes, raw results, and validation logs.

#### PE-017 — Area target selection

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Filter cone geometry before the typed sort. Keep the primary first and
sort secondary targets by distance and ID. Apply world eligibility and
line of sight before each secondary hit. Keep the Freeze Spiral summon
scan and its ID order.
[PvE](../SOURCE/SERVER/internal/game/skills.go#L591) ·
[PvP](../SOURCE/SERVER/internal/game/skill_pvp.go#L29)

| Workload | Median before → after | Pairs faster |
| --- | ---: | ---: |
| PvE sparse cone | 1.098 → 0.841 µs/op | 9/9 |
| PvE dense cone with private runtimes | 38.900 → 12.892 µs/op | 9/9 |
| PvE dense radial area | 7.142 → 6.723 µs/op | 6/9 |
| PvP sparse cone | 1.292 → 0.922 µs/op | 9/9 |
| PvP dense cone with private runtimes | 218.543 → 74.228 µs/op | 9/9 |
| PvP dense radial area | 8.384 → 7.480 µs/op | 9/9 |

All six cases used two fewer allocations per selection. The dense PvE
radial timing overlapped run variation. The fixture stops at target
selection and checks the ordered target IDs on both channels.
See `pe-017-summary.log` and `pe-017-paired.log`.

**AUTOMATED TESTED.** Focused race tests passed for the target cap, ID ties,
cone direction, blocked lines of sight, spatial lookup, private runtimes
and Freeze Spiral summons. See `pe-017-validation.log`.

#### PE-018 — Kill reward accounts

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Collect each distinct account pointer once. Keep the loot owner first,
including at the EXP cap, then retain the order of the eligible shares.
The roster has a 13-member limit.
[Account collection](../SOURCE/SERVER/internal/game/skills.go#L1090)

| Workload | Median before → after | Allocations before → after | Pairs faster |
| --- | ---: | ---: | ---: |
| Solo kill | 76.98 → 33.12 ns/op | 1 → 1 | 9/9 |
| Party of 13 | 1,010.00 → 153.70 ns/op | 8 → 1 | 9/9 |
| Party with duplicate and missing accounts | 646.90 → 102.40 ns/op | 8 → 1 | 9/9 |
| Four collections for a party of 13 | 3,998.00 → 572.90 ns/op | 32 → 4 | 9/9 |

The fixture measures account collection before account snapshots and
database I/O. It checks exact pointer identity and ordered membership
in both channel fixtures. See `pe-018-summary.log` and `pe-018-paired.log`.

**AUTOMATED TESTED.** Focused race tests passed for owner inclusion,
deduplication, one party transaction, rollback, room progress and packet
coalescing. Local PostgreSQL passed a multi-target boss batch and a
mixed PvE/PvP area pulse, including rejected writes. See
`pe-018-validation.log`.

#### PE-020 — Character score derivation

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Resolve eligible item definitions once per score calculation. Reuse the
existing effect formulas and share the computed weapon damage between the
TransKnight physical and magic branches. Keep target refresh for misses:
expiry can change a mount bonus before the next timed sweep.
[Score calculation](../SOURCE/SERVER/internal/game/equipment.go#L332)

| Workload | Median before → after | Pairs faster |
| --- | ---: | ---: |
| Score with sparse equipment | 10.583 → 2.899 µs/op | 9/9 |
| Score with equipped slots | 42.614 → 28.355 µs/op | 9/9 |
| PvP area cast, six misses | 375.580 → 313.781 µs/op | 9/9 |
| PvP area cast, three hits and three misses | 386.846 → 323.502 µs/op | 9/9 |

Allocation counts stayed equal in all four workloads. The PvP fixture
includes publication to test queues and drains those queues. It bypasses
client transport and rendering. See `pe-020-summary.log` and
`pe-020-paired.log`.

**AUTOMATED TESTED.** The four channel/cast cases produced equal score
and packet payload hashes before and after. The check compares packet
order and excludes transport checksum, key and timestamp. A separate
race test verified that a miss refreshes an expired mount score on both
channels and sends the expected owner and observer packets. The focused
race run covered equipment, refinement, class passives, timed mounts,
transformation, overkill and party experience. See `pe-020-validation.log`
and `pe-020-equivalent-publication.log`.

The final server executable and vet for the game and server command
passed. See `server-build-hash.log` and `vet.log`.

**CLIENT-TESTED pending.** This batch used server-side tests. The paired
fixtures represent local channel worlds and give no production rate or
client rendering measurements.

### Server optimization phase 6

On 2026-12-01, the identity lookup and publication batch started from
local `main` at `95276538c09099b2e734415976987c6c707b4964`. The tree had
395 tracked changes and 54 untracked entries. Go 1.26.11 built both sides.
Nine pairs alternated run order on one logical processor. Each workload
alternated two independent channel worlds in one process.
`build/server-optimization-phase6/` holds the fixtures, source and
binary hashes, raw measurements and validation logs.

#### PE-011 — Offline identity lookups

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Reuse one repair scan after the first index miss in larger Nightmare
return and war medal batches. The first miss uses normal lookup. The
repair map lives for one actor pass, retains only unindexed online
players and preserves recovery of stale or missing UID entries.
[Batch lookup](../SOURCE/SERVER/internal/game/gameplay_space.go#L131)

| Offline workload | Median before → after | Pairs faster |
| --- | ---: | ---: |
| Nightmare, 200 online and 4 offline | 10.520 → 7.546 µs/pass | 9/9 |
| Medals, 200 online and 4 offline | 10.269 → 7.460 µs/pass | 9/9 |
| Nightmare, 200 online and 40 offline | 102.265 → 9.625 µs/pass | 9/9 |
| Medals, 200 online and 40 offline | 104.996 → 8.381 µs/pass | 9/9 |
| Nightmare, 600 online and 100 offline | 814.917 → 28.053 µs/pass | 9/9 |
| Medals, 600 online and 100 offline | 812.750 → 26.471 µs/pass | 9/9 |

Eligible all-offline batches used one extra 48-byte allocation per pass.
With 20 players and one pending UID, medians increased by 8 ns for
Nightmare and 19 ns for medals. The timing ranges overlapped. The mixed
medal batch with one offline UID measured 9.865 → 9.527 µs/pass, within
run variation. The benchmark measures actor work before storage. Actual
queue sizes and miss rates under production load remain unmeasured.
See `pe-011-summary.log` and `pe-011-paired.log`.

**AUTOMATED TESTED.** Race tests covered stale, missing and empty
identities, reused actor IDs, reconnect restoration, reservation retry,
expiry, and medal delivery after rejection. The PostgreSQL test proved
commit and rejection with offline claims ahead of an unindexed online
recipient, no publication before acknowledgement, and preservation of
the other channel's claim. See `pe-011-validation.log`.

#### PE-019 — Runtime checks during player packet publication

**Implemented for player packet fan-out. `MODERNIZACAO_COMPATIVEL`.
STATICALLY VERIFIED.** Resolve the subject's runtime once per publication.
Check observer visibility before resolving observer membership. Continue
to use the authoritative runtime lookup for every eligible observer.
[Publication](../SOURCE/SERVER/internal/game/visibility.go#L717)

| Workload | Movement packet before → after | Vitals packet before → after | Pairs faster |
| --- | ---: | ---: | ---: |
| Public, 4 nearby players | 1.337 → 1.302 µs/op | 1.276 → 1.211 µs/op | 7/9 each |
| Public, 64 nearby players | 12.450 → 11.121 µs/op | 11.204 → 9.810 µs/op | 9/9 each |
| Public subject, 24 overlapping rooms | 61.739 → 20.070 µs/op | 60.427 → 18.411 µs/op | 9/9 each |
| Private subject, 24 overlapping rooms | 24.956 → 16.946 µs/op | 24.654 → 15.677 µs/op | 9/9 each |

Sparse measurements overlapped. Allocation counts stayed equal. The
fixture sends to session queues and drains them. The published gain
supports the caller-local change. A persistent membership index remains
conditional on measured residual cost and coverage of every transition.
See `pe-019-summary.log` and `pe-019-paired.log`.

**AUTOMATED TESTED.** Both channels passed exact recipient, packet order
and payload checks through public, private and challenge membership.
Cover stale visibility across rooms and eligible players not yet in view.
Focused race tests covered movement, room edges, deferred reciprocal
visibility, observer removal and Nightmare teardown.
See `pe-019-validation.log`.

The server build, targeted vet, link and layout checks, and scoped Git
whitespace check passed. See `server-build-hash.log`, `vet.log`,
`repository-layout.log` and `diff-check.log`.

**CLIENT-TESTED pending.** This batch used local server sessions and an
isolated PostgreSQL schema. Production tick impact and client rendering
remain unmeasured.

### Server optimization phase 7

On 2026-12-01, instance persistence work started from local `main` at
`95276538c09099b2e734415976987c6c707b4964`. The tree had 397 tracked
changes and 55 untracked entries. Go 1.26.11 built each variant.
Nine pairs alternated run order on one logical processor. Each workload
alternated two channel worlds. The separate layout used independent
owners and queues. The cluster layout used one shared owner and committed
root. See `build/server-optimization-phase7/` for exact source and binary
hashes, fixtures, raw pairs and validation logs.

#### PE-007 — Keyed instance persistence

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Queue copies and clustered acknowledgements retain the selected rows.
Worker and acknowledgement copies have independent ownership. A keyed
retained-state check copies the affected runtimes and compares their
membership. Dirty-row flushes construct only the selected durable
rows for a row-capable adapter. Keep full snapshots for whole-aggregate
writes and adapters that lack the row API. Keep deletion keys when
no runtime payload remains.
[Queue projection](../SOURCE/SERVER/internal/game/critical_persistence_instance_scope.go#L248) ·
[Scoped check](../SOURCE/SERVER/internal/game/critical_persistence_instance_scope.go#L146) ·
[Snapshot preparation](../SOURCE/SERVER/internal/game/instance_state.go#L40)

| First comparison, 128 rooms per world | Median before → after | Bytes per operation before → after |
| --- | ---: | ---: |
| Separate owners, keyed queue and completion | 24.044 → 3.812 µs | 58,338 → 1,904 |
| Shared owner, keyed queue and completion | 181.541 → 27.486 µs | 405,195 → 4,168 |
| Shared owner, retained-state check | 176.698 → 26.092 µs | 271,896 → 1,408 |

| Second comparison, scoped dirty snapshot added | Median before → after | Bytes per operation before → after |
| --- | ---: | ---: |
| Separate owners, 32 rooms per world | 34.514 → 3.060 µs | 32,593 → 2,944 |
| Separate owners, 128 rooms per world | 151.933 → 3.445 µs | 128,087 → 2,944 |
| Shared owner, 32 rooms per world | 45.335 → 11.658 µs | 34,857 → 5,208 |
| Shared owner, 128 rooms per world | 179.186 → 23.790 µs | 130,350 → 5,208 |

All displayed workloads were faster in all nine pairs. With one room
and a separate owner, the queue-only median increased from 1.417 to
1.655 µs and added 496 bytes per operation. The one-room dirty-flush
timing ranges overlapped. These measurements cover actor work before
database I/O, and the queue fixture delivers acknowledgement locally.
Confirmed departures still capture full before/proposed membership
to identify participants. Further redesign needs separate measurements
and equivalent transition coverage.
See `pe-007-summary.log` and `pe-007-rows-summary.log`.

**AUTOMATED TESTED.** Race tests verified detached worker and cluster
receipt state, whole writes, retained-state changes, dirty generations,
Water rewards and Hell Gate settlement. An isolated PostgreSQL test
held one runtime row. An unrelated runtime and the second channel
committed before release. The clustered channels reused one RuntimeID.
The separate-process test used distinct runtime IDs. Both paths
verified database deletion, certified rejection and fence release.
See `candidate-validation.log` and the namespace finding below.
The module test run passed and excluded the already proven focused
cases. The server build, vet, layout and scoped diff checks passed.
See `full-suite.log`, `server-build-hash.log`, `vet.log` and
`repository-layout.log`.

**CLIENT-TESTED pending.** The checks used server-side fixtures and
PostgreSQL. Client behavior and production tick times were outside
this measurement.

#### IN-009 — Standalone channels share durable instance rows

**Source corrected and locally accepted on 2026-12-01.**
The baseline used row channel 1 for keyed writes from both standalone
worlds. It also restored both worlds from the top-level instance state.
Both worlds can allocate the same RuntimeID from the same configuration.

The isolated baseline test generated `water-normal` in channel worlds
1 and 2. Both commits addressed row channel 1. The second stage replaced
the first, and no row existed for channel 2. A restart can therefore
restore the other channel's room state. The receipt is
`build/server-optimization-phase7/baseline-namespace.log`.
[Row channel](../SOURCE/SERVER/internal/game/critical_persistence_instance_scope.go#L27) ·
[Restore view](../SOURCE/SERVER/internal/game/channel_cluster.go#L214) ·
[RuntimeID allocation](../SOURCE/SERVER/internal/game/item_instances.go#L122)

**STATICALLY VERIFIED — MODERNIZACAO_COMPATIVEL.** A standalone world
uses its configured channel for keyed and whole writes, including
combined account writes and shutdown. Its PostgreSQL pool reads only
that channel, rejects foreign keys, and limits replacement and deletion
to its own rows. The in-process cluster and rollback export keep the
aggregate format. The correction retains existing rows in place.
[Restore and write view](../SOURCE/SERVER/internal/game/channel_cluster.go#L214) ·
[PostgreSQL write scope](../SOURCE/SERVER/internal/store/postgres_instance_rows.go#L94)

**AUTOMATED TESTED.** On PostgreSQL 18.6, two channel worker processes
committed the same RuntimeID with distinct owners, stages and globals.
The test covered atomic account writes, rollback after rejection of a
peer-channel key, concurrent keyed writes, scoped whole-state deletion, and
graceful shutdown. The replacement channel 1 restored stage 12 and
its three rooms. The replacement channel 2 restored stage 22 and its
two rooms. The concurrent rollback export logged one serialization
retry. The authoritative rows and restart assertions passed.
[PostgreSQL regression](../SOURCE/SERVER/internal/game/instance_channel_process_postgres_test.go#L22)

Two standalone server executables shared one disposable PostgreSQL 18.6
database over loopback TCP. The test restarted channel 2, then channel 1,
and checked that the other process stayed up during each restart. Both
replacement processes restored their own Water room and their own row for
the shared RuntimeID. The final query found two rows per channel, all with
the expected stages. The executable test used forced stops. The race test
above verified graceful shutdown saves. See
`build/server-audit-fixes/in-009/process-race.log` and
`build/server-audit-fixes/in-009/server-restarts.log`.

**Launch and client acceptance pending.** The old channel 1 namespace
can contain records written by either channel. Verify their ownership
against the launch database and backups before moving any record.
The local checks used Windows and disposable PostgreSQL data.

### Server optimization phase 8

On 2026-12-01, the guild batch started from local `main` at
`95276538c09099b2e734415976987c6c707b4964`. The tree had 401 tracked
changes and 55 untracked entries. Go 1.26.11 built each variant.
Nine pairs alternated run order on one logical processor. The combat
fixture alternated clustered and standalone peer channel contexts.
See `build/server-optimization-phase8/` for exact source and binary
hashes, fixtures, paired measurements and validation logs.

#### PE-032 — War combat membership

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Resolve canonical character membership once per player in tower, city
and Noatum combat decisions. Use that result for citizenship and realm
or guild identity. Keep the existing private runtime and arena checks.
[Channel citizenship](../SOURCE/SERVER/internal/game/channel_wars.go#L18)

| Workload | Median before → after | Pairs faster |
| --- | ---: | ---: |
| Tower PvP, 4 guilds | 1.661 → 0.876 µs | 9/9 |
| Tower PvP, 64 guilds | 26.252 → 12.912 µs | 9/9 |
| Tower PvP, 512 guilds | 202.024 → 96.334 µs | 9/9 |
| Tower attack checks, 512 guilds | 195.749 → 97.047 µs | 9/9 |
| City PvP, 512 guilds | 195.840 → 97.643 µs | 9/9 |

The tower attack case checks one admitted attacker and one refused
defender per operation. The fixture uses 16 members per guild and puts
the combatants at the end of the registry. All five cases allocated zero
heap bytes. The workload isolates rule evaluation before damage or I/O.
See `pe-032-summary.log` and `pe-032-paired.log`.

**AUTOMATED TESTED.** Race tests covered stale projected GuildID,
case-insensitive canonical names, removal and restoration of membership,
citizenship, private runtime, castle ownership, inactive windows, tower
damage and city combat.
See `pe-032-validation.log`.

#### PE-034 — Guild write planning

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Use a short pointer scan below 32 rows and build a temporary ID index
for each larger snapshot. Compare complete guilds and keep the first ID
match. Retain keys for the header, deletions, additions, alliances and
war targets.
[Guild plan](../SOURCE/SERVER/internal/game/critical_persistence_guild_scope.go#L43)

| Guilds | Header median before → after | Member median before → after | Member B/op | Member allocations |
| ---: | ---: | ---: | ---: | ---: |
| 4 | 8.746 → 8.651 µs | 7.427 → 7.094 µs | 2,064 → 1,168 | 13 → 5 |
| 32 | 63.346 → 61.268 µs | 61.100 → 60.570 µs | 8,336 → 3,552 | 69 → 11 |
| 128 | 258.877 → 236.704 µs | 259.714 → 239.087 µs | 29,840 → 10,976 | 261 → 11 |
| 512 | 1.319 → 0.945 ms | 1.347 → 0.947 ms | 115,856 → 38,112 | 1,029 → 11 |
| 2,048 | 11.863 → 3.855 ms | 11.684 → 3.850 ms | 459,920 → 148,944 | 4,101 → 23 |

Both cases improved in nine of nine pairs at 128 rows or more. The
small cases showed a consistent allocation drop. Timing ranges overlap
at four and 32 rows. The fixture alternates channel data and uses 16
members per guild. Member edits include two reference keys. Timings
cover plan construction and exclude snapshot preparation and database I/O.
See `pe-034-summary.log` and `pe-034-paired.log`.

**AUTOMATED TESTED.** Race checks covered reordered proposals, header
changes, new and deleted guilds, relationship keys and unrelated live
state. Two channel owners with separate PostgreSQL pools verified stale
dependency rejection without memory or database mutation, conflict
refresh and a successful retry with one publication. The test uses
an isolated schema and leaves unrelated rows unchanged.
See `pe-034-validation.log`.

#### PE-035 — War fixture scans

**Measured and deferred. STATICALLY VERIFIED.**
The prototype retains the current tower pointer and queries indexed
ground cells around each city arena. Keep the existing scans. The peak
median saving was 31.226 µs per channel at one heartbeat per second.
The prototype also adds three allocations per heartbeat and another
live reference to synchronize with tower removal.
[War heartbeat](../SOURCE/SERVER/internal/game/guild_wars.go#L159)

| State | Median before → prototype | Pairs faster | B/op | Allocations/op |
| --- | ---: | ---: | ---: | ---: |
| Idle | 4.941 → 1.457 µs | 9/9 | 240 → 296 | 5 → 8 |
| Active tower | 32.771 → 1.545 µs | 9/9 | 240 → 296 | 5 → 8 |
| Active city war | 4.910 → 1.576 µs | 9/9 | 240 → 296 | 5 → 8 |

**AUTOMATED TESTED.** Both variants used the installed item catalog,
terrain, 96 map objects, 12 arena gates and the Thor tower definition.
The fixture verified tower spawn and gate states. Each of the two
channels had 7,000 synthetic mob entries and 400 registered drops.
Each measured operation ran one channel heartbeat. The case excludes
active players, network I/O and calendar transitions. The combined
prototype stayed outside product code. Reconsider if a representative
profile shows material fixture cost.
See `pe-035-paired.log`, `pe-035-summary.log` and the smoke logs.

#### Shared server checks

**AUTOMATED TESTED.** The Go package suite, vet and the server build
passed after integration. The suite used default test settings. The
separate PostgreSQL conflict test used a disposable schema. Phase 8
validation covered the server.
See `full-suite.log`, `vet.log` and `server-build-hash.log`.

### Server optimization phase 9

On 2026-12-01, the transport batch started from local `main` at
`95276538c09099b2e734415976987c6c707b4964`. The tree had 404 tracked
changes and 55 untracked entries. Go 1.26.11 built all variants.
Each comparison uses nine pairs with alternating order and two
logical processors. See `build/server-optimization-phase9/` for source
and binary hashes, workload code, raw measurements and test results.

#### TR-002 — Output queue metrics

**Measured and deferred. STATICALLY VERIFIED.** The prototype prebinds
counter objects to bucket indexes. Keep the current metrics lookup.
The existing 240-client public trials on two channels recorded about
12.3 thousand output frames per second. At that rate the 23 ns per
frame saving from the serial case projects to about 0.29 ms of CPU per
second. The projection excludes socket and World activity. The public
profile attributes 0.02–0.04 s per 40 s to all expvar map increments.
It cannot isolate these two histograms.

| Queue case | Median before → prototype | Pairs faster | Allocations |
| --- | ---: | ---: | ---: |
| Two frames, alternating sessions | 428.5 → 382 ns | 9/9 | 0 → 0 |
| Bursts of 24 frames, two workers | 3.385 → 2.830 µs | 9/9 | 0 → 0 |

Each operation covers framing, enqueue, dequeue and writer batch
append. It excludes socket writes. The modest absolute saving does
not warrant a product change on the recorded load.

**AUTOMATED TESTED.** Prototype race checks verified exact depth and
wait counter increments, expvar types and published label boundaries.
See `tr-002-validation.log`, `tr-002-summary.log` and
`public-workload-context.log`.

#### TR-003 — Inbound frame validation

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Resolve the opcode and expected size once. Format a size description
only on rejection. Use the wire account-size constant in the gate.
The gate preserves phase checks, sale validation, integrity close
behavior and both confirmed variants of AttackOne and PremiumBuy.
[Inbound gate](../SOURCE/SERVER/internal/game/security.go#L100)

| Accepted command | Median before → after | Pairs faster | Reported allocations/op |
| --- | ---: | ---: | ---: |
| Movement and stop | 58.31 → 13.73 ns | 9/9 | 1 → 0 |
| Mixed combat sizes | 33.81 → 26.41 ns | 9/9 | 0 → 0 |
| Both premium purchase sizes | 14.44 → 14.50 ns | 6/9 | 0 → 0 |

The benchmark alternates two Worlds. It covers ingress only. Premium
timing remained within run variation. The combat batch mixes compact
and extended AttackOne with AttackTwo. Its average baseline allocation
count is below one and appears as zero in the Go benchmark output.
Previously recorded movement traffic was about 123–125 commands/s.
The measured per-command reduction projects to about 0.006 ms of CPU
per second for movement at that rate. Apply the change to simplify
the gate and remove temporary strings on accepted canonical frames.
See `tr-003-summary.log` and `tr-003-paired.log`.

**AUTOMATED TESTED.** Both channel contexts verified the two purchase
sizes, wrong size, wrong phase, account login and replay counters.
Existing checks covered confirmed 7.48 sizes, the opcode metrics
allowlist, movement, combat, quoted sale and integrity rejection.
All focused checks ran under the race detector. Validation covers
server ingress.
See `tr-003-validation.log`.

#### PE-043 — Chat and login rate keys

**Measured and deferred. STATICALLY VERIFIED.** The prototype defers
overflow-key formatting until an exact lookup misses. Keep the current
key logic. Activity above the configured chat rate retains the same
limits and notification state.

| Rate check | Median before → prototype | Pairs faster | Reported B/op | Reported allocations/op |
| --- | ---: | ---: | ---: | ---: |
| Existing account, global chat | 215.9 → 123.6 ns | 9/9 | 62 → 48 | 3 → 1 |
| Existing origin and account, login | 278.6 → 122.1 ns | 9/9 | 48 → 28 | 4 → 1 |
| Exact and shared keys at capacity | 94.49 → 60.13 ns | 9/9 | 2 → 1 | 1 → 0 |

The chat and login fixtures alternate two channel-local World states
with 120 existing accounts each. The at-capacity case alternates exact
and shared hits. Go reports integer averages, so the recorded zero
does not imply that shared hits allocate nothing.
The historical public cohort measured movement and combat. At the
default global chat allowance, 240 accounts could send 48 messages/s.
The measured check saving projects to about 4.4 µs of CPU and 672 bytes
of allocations per second in that scenario. This does not measure the
chat delivery path or claim a live chat rate. No recorded load supports
changing the current path.

**AUTOMATED TESTED.** A prototype race check covered independent channel
state, exact and shared counters at capacity, single notification,
normalization, expiry, clock rewind and invalid capacity.
See `pe-043-validation.log`, `pe-043-summary.log` and the paired logs.

#### Shared server checks

**AUTOMATED TESTED.** The Go package suite, vet and server build passed
with the TR-003 source change. Integration validation covered the
server. See `full-suite.log`, `vet.log` and `server-build-hash.log`.

### Server optimization phase 10

On 2026-12-01, the Hell Store work started from local `main` at
`95276538c09099b2e734415976987c6c707b4964`. The tree had 406 tracked
changes and 55 untracked entries. Go 1.26.11 built both variants.
Nine matched pairs alternated run order on one logical processor.
See `build/server-optimization-phase10/` for source and catalog hashes,
binary hashes, workload fixtures and measurements.

#### PE-040 — Public Hell Store pools

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.**
Build the ordered weapon, armor and amulet pools during World
preparation. The catalog in the benchmark has 3,154 definitions and yields
20 weapons, 120 pieces of armor and 12 amulets. Each World derives its pools
from its own catalog. The category, option and item draws keep their
existing order. [Public store contract](protocol/hell-gate-store.md#existing-public-merchant)

| Workload | Median before → after | Before and after ranges | Allocations/op |
| --- | ---: | ---: | ---: |
| Prepare a World | 89.6 → 358.6 µs | 87.9–93.6 and 319.7–378.3 µs | 105 → 114 |
| Select an item and its options | 67.985 µs → 53.97 ns | 63.268–70.967 µs and 53.46–55.92 ns | 3 → 0 |
| Submit 32 purchases in each of two channels | 7.430 → 1.059 ms | 7.087–7.811 and 1.036–1.098 ms | 3,460 → 3,264 |

Both purchase workloads improved in all nine pairs. Building the pools
adds 269 µs and 943 allocated bytes at World preparation in this workload.
The batch times dispatch and submission to the persistence worker. Database
I/O, response delivery and scheduler timing are outside the timed interval.
See `pe-040-summary.log` and `pe-040-paired.log`.

**AUTOMATED TESTED.** The deterministic receipt matched for item IDs,
effects and RNG arguments and results. It covers all four options in two
channels, sparse catalogs and unsupported options. The isolated PostgreSQL
race test used two pools and the prepared store path. It verified durable
grants and charges, rollback on worker rejection, reservation release,
retry with a distinct item UID and publication after acknowledgement.
See `draw-receipt.log` and `pe-040-validation.log`.

#### Shared server checks

**AUTOMATED TESTED.** All 30 Go packages passed. `go vet ./...` and the
server build passed. The full suite used default test settings. The
focused race test used local PostgreSQL with an isolated schema.
See `full-suite.log` and `server-build-hash.log`.

### Server optimization closeout

Server-side delivery is complete for all ten phases. The [optimization plan](server/server-correction-plan.md#server-source-audit-optimization-plan)
accounts for all 54 opportunities from the source audit. The phase records
hold the measurements, validation scope and limits for each item.

| Disposition | Items | Evidence or condition |
| --- | ---: | --- |
| Implemented and validated locally | 26 | Phases 1–10 record the changes and server-side checks. |
| Measured and deferred | 4 | PE-005, PE-035, TR-002 and PE-043 keep the current paths. |
| Previously closed | 1 | PE-036. The existing guild membership check remains in place. |
| Retained with a trigger | 23 | [Retained backlog](server/server-correction-plan.md#retained-backlog). |

The closeout used the existing evidence for phases 1–9. Native client and
deployment evidence remain in their owning records. The separate
[IN-009](#in-009--standalone-channels-share-durable-instance-rows) finding
was open at this closeout.

### Retained server optimization review

On 2026-12-01, this review started from local `main` at
`95276538c09099b2e734415976987c6c707b4964` with 406 tracked changes and 55
untracked entries. It covers the 23 conditional entries at phase 10 closeout.
The tests use Go 1.26.11. For hashes, fixtures, source deltas, benchmark
ranges and raw output, see `build/server-optimization-retained/`.
Three changes advanced after paired measurements. Two prototypes were
measured and deferred. The other 18 entries retain their stated triggers.

#### Decision for each entry

The phase 3 two-channel profiles and the existing 900-client load record
provide ordinary traffic context. These workloads do not cover the feature
populations, long service lifetimes or recovery events required below.
[Phase 3](#server-optimization-phase-3) · [900-client workload](../.agents/research/loadtest-900-pprof-20261119.md)

| ID | Current evidence and trigger |
| --- | --- |
| AU-001 | The shared scope row serializes atomic quotas. Compare transaction and lock latency when normal web traffic shows sustained waits. [Quota admission](../SOURCE/SERVER/internal/authlimit/limit.go#L53) |
| BO-004 | Measured and deferred. [Disabled staff panel at boot](#bo-004--disabled-staff-panel-at-boot) |
| CL-003 | Ticket issue removes old rows for the issuing account. Measure the age and size of retained rows once a representative transfer history is available. [Ticket store](../SOURCE/SERVER/internal/store/postgres_channel_tickets.go#L41) |
| MV-003 | Search already skips visited cells. Only the late stop fallback discards the reconstructed route. Measure the fallback frequency before changing it. [Stop validation](../SOURCE/SERVER/internal/game/security.go#L702) |
| PE-003 | Sequence keys stay live across writes. Measure heap against unique account and character churn over a representative process lifetime. [Write fences](../SOURCE/SERVER/internal/store/postgres_fence.go#L112) |
| PE-006 | The rollback export already drops superseded work. Require material export cost and an agreed freshness limit before batching committed requests. [Export](../SOURCE/SERVER/internal/store/postgres_instance_rows.go#L339) |
| PE-008 | Recovery serializes transaction status reads off the actor. Measure first and final release latency during a sustained quarantine backlog. [Quarantine check](../SOURCE/SERVER/internal/game/critical_persistence_quarantine.go#L43) |
| PE-014 | Staff authorization rechecks the file at execution. Measure actor delay during panel mutations before changing revocation or adding a snapshot. [Authorization](../SOURCE/SERVER/cmd/server/web_admin.go#L97) |
| PE-021 | The linear lookup runs only for filled Celestial seals. Measure representative capsule counts before expanding the duplicate-ID map. [Seal validation](../SOURCE/SERVER/internal/model/model.go#L915) |
| PE-022 | Measured and deferred. [Party roster](#pe-022--party-roster) |
| PE-026 | Sync and detached crafting still prepare some recipes separately. Bundle this consolidation with a recipe change that exercises both adapters and their outcome rules. [Craft preparation](../SOURCE/SERVER/internal/game/critical_persistence_advanced_crafting.go#L27) |
| PE-028 | Implemented and validated. [Guard perception](#pe-028--guard-perception) |
| PE-030 | Shop registration and removal already own the timer. One deadline scan remains. Measure real shop counts and due ratios before adding a scheduler. [Honor tick](../SOURCE/SERVER/internal/game/ghost_shop_honor.go#L22) |
| PE-031 | Similar staff commands validate IDs and reasons with different request fields. Consolidate matching rules during a related contract change. [Staff commands](../SOURCE/SERVER/internal/control/staff_ops.go#L69) |
| PE-037 | The detached death path builds the small fallback account list. Measure the residual allocation during representative lethal PvP bursts. [PvP death](../SOURCE/SERVER/internal/game/cp.go#L152) |
| PE-038 | Normal removal clears the rune entry and the stage sweep remains. Require proof for all replacement paths and repeated-room cost before removing the sweep. [Rune stage](../SOURCE/SERVER/internal/game/magic_chamber_runes.go#L70) |
| PE-039 | Implemented and validated. [Quiz rounds](#pe-039--quiz-rounds) |
| PE-041 | The private Dionys draw consumes the historical RNG sequence. Measure the accessory-table copy only if private store preparation becomes material. [Lottery](../SOURCE/SERVER/internal/game/hell_store_759.go#L49) |
| PE-042 | Browse and join still scan the player set on demand. Require observed directory traffic and a material scan cost before retaining another index. [Party directory](../SOURCE/SERVER/internal/game/party_manager.go#L137) |
| PE-044 | Boot resolves required and spawned names separately. The PostgreSQL sync has a demonstrated cost. Measure the resolver separately if startup profiling puts it on the remaining critical path. [NPC references](../SOURCE/SERVER/internal/game/npc_definitions.go#L49) |
| PE-046 | Staff search decodes an ID only for an item hit. Quest projection runs during index construction. Measure a panel search or projection bottleneck before changing its stored entries. [Staff search](../SOURCE/SERVER/internal/staffcontent/index.go#L291) |
| ST-001 | The JSON adapter is outside production admission. Inventory its fixture and recovery consumers when an owning maintenance task warrants a package change. [JSON store](../SOURCE/SERVER/internal/store/store.go#L406) |
| ST-002 | Implemented and validated. [PostgreSQL NPC sync](#st-002--postgresql-npc-sync) |

#### ST-002 — PostgreSQL NPC sync

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.** Update only
changed definitions and deactivate only missing active names. Keep the
per-channel transaction lock, exact keys, selector rebase and revision order.
[NPC definition management](protocol/npc-definitions.md#active-catalog)

| Two-channel workload | Median before → after | Row updates before → after |
| --- | ---: | ---: |
| Unchanged source | 920.0 → 744.0 ms | 2,676 → 0 |
| One source edit in each channel | 883.6 → 745.0 ms | 2,676 → 2 |
| Remove one active template in one channel | Separate row-count check | 1,337 → 1 |

The benchmark used the installed definitions for the 669 templates from
each channel's recorded boot. Both workloads improved in all seven pairs.
The unchanged pair allocated an additional 133,288 Go bytes per operation.
The timed operation is the sync for both channels, including SQL. Readiness
and server-wide WAL were outside this measurement.

**AUTOMATED TESTED.** The receipt verified add, edit, deactivation,
repetition, reactivation, an empty seed set, channel isolation and revisions.
The focused PostgreSQL race tests verified staff overrides, concurrent writes,
rollback on revision failure, cancellation and input rejection.
See `st-002-summary.log`, `st-002-receipt.log` and `st-002-validation.log`.

#### PE-022 — Party roster

**Measured and deferred. STATICALLY VERIFIED. AUTOMATED TESTED.** A prototype
reused encoded member data while giving each recipient a separate buffer.
Payloads and order matched for full rosters and suffix refreshes. Each measured
operation changed HP and published one roster refresh per channel.

| Players per party | Median before → prototype | Pairs faster | Allocations/op |
| ---: | ---: | ---: | ---: |
| 2 | 1.138 → 1.184 µs | 0/7 | 6 → 6 |
| 4 | 3.682 → 3.701 µs | 4/7 | 20 → 20 |
| 13 | 32.667 → 33.141 µs | 3/7 | 182 → 182 |

Retain the current encoding. See `pe-022-summary.log` and
`pe-022-receipt.log`.

#### PE-028 — Guard perception

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.** Keep the
candidate collection and reuse a local buffer for the guard scan. The shared
spatial query keeps the same filters. The guard keeps its taunt cadence and
the distance and ID tie order. [Guard scan](../SOURCE/SERVER/internal/game/contract_tank.go#L50)

| Nearby mobs per guard | Median before → after | Pairs faster | Bytes/op | Allocations/op |
| ---: | ---: | ---: | ---: | ---: |
| 12 | 9.315 → 7.640 µs | 7/7 | 4,096 → 0 | 8 → 0 |
| 48 | 26.647 → 24.770 µs | 6/7 | 4,096 → 0 | 8 → 0 |
| 75 | 48.584 → 47.252 µs | 5/7 | 13,312 → 9,216 | 16 → 8 |

Each operation runs eight guard scans on the installed terrain. The dense
case still grows its buffer. This measures guard perception and excludes
other tick work. **AUTOMATED TESTED.** Race checks verified eligible targets,
awakening, nearest-target selection, runtime and World isolation, Asder abilities,
Sophia healing, tank death and the shared area lookup.
See `pe-028-summary.log`, `pe-028-validation.log` and `pe-028-target-validation.log`.

#### PE-039 — Quiz rounds

**Implemented. `MODERNIZACAO_COMPATIVEL`. STATICALLY VERIFIED.** Build the
eligible distractors once per round. Shuffle a private fixed array for each
eligible player. Keep the draw sequence, question, answer index and token.
[Round preparation](../SOURCE/SERVER/internal/game/quiz_round.go#L74)

| Players per channel | Median before → after | Pairs faster | Allocations/op |
| ---: | ---: | ---: | ---: |
| 120 | 216.9 → 189.7 µs | 7/7 | 1,461 → 755 |
| 450 | 877.8 → 747.6 µs | 7/7 | 5,405 → 2,744 |

Each operation prepares and queues a round in both channels and drains the
local session queues. The larger case saves 49,250 allocated bytes per
operation. The fixture excludes socket I/O, rewards and the rest of the tick.
**AUTOMATED TESTED.** Race checks covered the round schedule and token
isolation. Across 32 seeded questions, the ordered options, answer slot and
subsequent random draw matched the previous algorithm. The check read the
published challenge. See `pe-039-summary.log` and `pe-039-validation.log`.

#### BO-004 — Disabled staff panel at boot

**Measured and deferred. STATICALLY VERIFIED. AUTOMATED TESTED.** The
prototype prepared panel inputs only when enabled. In seven paired boots
with the panel disabled, it removed a median 7.00 ms of preparation and
6,199,904 allocated bytes from that stage. Both instrumented variants
served `/admin/` and `/readyz` when enabled. The disabled panel stayed closed.
[Panel boot](../SOURCE/SERVER/cmd/server/main.go#L450)

Ten additional pairs used uninstrumented binaries with two Go processors
and the same optimized NPC sync. The median time to observe two Worlds in
local diagnostics rose from 2.437 to 2.507 s. The prototype was faster in
two pairs. Windows process CPU medians were 1.54 and 1.56 s. The readiness
ranges overlap. Keep the existing boot order until a representative run
shows a readiness or live memory benefit. See `bo-004-summary.log` and
`bo-004-ready-summary.log`.

#### Shared server checks

All 30 Go packages, `go vet ./...` and the server build passed. The full
suite used default settings. The focused PostgreSQL checks used disposable
local schemas. Prior phases kept their existing evidence. The measured
binary hashes remain in `verified-manifest.json` after executable cleanup.
This review validated the server locally.

The repository validator stopped on the absent `SOURCE/CLIENT/WYDLauncher`
directory. A scratch copy omitted that obsolete input and checked all 232
indexed documents and their local links. See `repository-layout-snapshot.log`.

### Premium catalog and credits

| ID | Disposition | Change |
| --- | --- | --- |
| PR-001 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `premium_shop.go` and `postgres_donate.go` page through a bounded pass. Start another pass to revisit deferred credits. |
| PR-002 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `premium_shop.go` installs higher revisions and settles only poll results. `critical_persistence.go` forwards the revision so `postgres_donate.go` can lock and validate it before purchase settlement. |
| PR-003 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `postgres_donate.go` reads the balance, pending credits, and ledger in one read-only snapshot. |
| PR-004 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `postgres_donate.go` rejects edits at the wire revision limit. `premium_control.go` reports a definite refusal with the existing result code. |

**STATICALLY VERIFIED.** See the [premium shop contract](protocol/premium-shop.md).
The before-fix scenarios are in `build/server-audit-fixes/premium-poll-before.log`
and `premium-store-before.log`.

**AUTOMATED TESTED.** PostgreSQL tests covered progress past capped credits,
retry of deferred credits, and a bounded pass with new inserts. The tests held
a concurrent catalog edit, verified that an old-price purchase rolled back,
and completed a fresh purchase at the new price. They also checked a
concurrent credit application during the staff summary and the last valid
catalog revision. The focused HTTP, game, and store tests passed with `-race`.
See `premium-corrections-focused.log` and `premium-corrections-race.log`.
The full Go suite with PostgreSQL and `go vet` passed. See
`premium-corrections-full.log` and `premium-corrections-vet.log`.
**CLIENT-TESTED** pending for catalog refresh and purchase feedback.

### Server character selection

| ID | Disposition | Change and evidence |
| --- | --- | --- |
| CS-001 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | **STATICALLY VERIFIED. AUTOMATED TESTED.** A certified logout rejection keeps the live character and sends the existing retry notice. A second request settles the logout. |
| CS-002 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | **STATICALLY VERIFIED. AUTOMATED TESTED.** Selection clears the quest-zone credential with its timers. Entry into the same or a different slot starts without the previous credential. |
| AU-002 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | **STATICALLY VERIFIED. AUTOMATED TESTED.** Deletion waits for the shared password budget off the world actor. The actor rejects stale results after slot, account, password, or session changes and after world entry. PostgreSQL removes the slot and sidecar before the actor publishes success. |

See the [selection contract](login-dispatch.md#character-deletion-in-the-748-release-candidate),
`build/server-audit-fixes/character-session-before.log`, and
`build/server-audit-fixes/character-session-focused.log`.
The full Go suite with PostgreSQL, focused race tests, and `go vet ./...` passed.
See `character-session-full.log`, `character-session-race.log`,
`character-session-hash-metrics-race.log`, and `character-session-vet.log`.
**CLIENT-TESTED** pending for logout retry, zone re-entry, and deletion feedback.

### Rune Track floor overlap

**RT-004. Expected behavior. STATICALLY VERIFIED.** The 7.59 reference applies
floor damage separately for each unprotected rectangle. The Go loop in
`rune_track_terrain.go` follows that rule. The server terrain data marks
684 overlap coordinates as walkable, including `(3385, 1300)` in four rectangles.
See the [Rune Track evidence](server/rune-track.md#provenance-and-reproduction).

## Client source audit corrections

Use the [November 27 audit](../.agents/research/client748-source-audit-2026-11-27.md)
for original findings and the [November 26 reconciliation](../.agents/research/client748-audit-reconciliation-2026-11-26.md)
for earlier evidence. The 22 P2 and 111 P3 findings each have a local
correction and automated evidence. Use the scenarios in each row for the
remaining game and hardware acceptance. The native DX11 candidate remains
in beta.

| ID | Disposition and scope | Files and evidence | Validation |
| --- | --- | --- | --- |
| CS-001 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `NewApp.cpp`, `TimerManager.cpp/.h`. Removed the unused local timer path. The server clock starts before scene owners. | **AUTOMATED TESTED.** Architecture startup contract and both Release builds passed. |
| CS-002 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `NewAppWindow.cpp` uses the activation word. | **AUTOMATED TESTED.** The lifecycle probe passed activation, click activation, and inactive notifications with and without the minimized bit. |
| CS-003 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `DeviceRecovery11.h`, `FrameRenderer11.cpp`, `TerrainTexture11.h`. Keep the first device-loss result and skip dependent draws. | **AUTOMATED TESTED.** WARP device-loss injection passed. In game, inject loss during effect texture upload, water overlay upload, and terrain upload. Confirm recovery and the next frame. |
| CS-004 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `DeviceFrame.h`, `RenderDevice.cpp`. Preserve the terminal DX9 presentation result and close the next frame. | **AUTOMATED TESTED.** The fake device confirmed orderly close without another frame or reset. Hardware removal is pending. |
| CS-005 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `D3DDevice.cpp`, `ScreenshotJpeg.cpp/.h`. Stage each image separately and publish with a nonreplacing rename. | **AUTOMATED TESTED.** Two concurrent WIC captures produced distinct files and preserved the original. Invalid input did not alter existing captures. |
| CS-006 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `RenderDevice.cpp/.h`, `RenderDeviceState.cpp`, `Sprite9.cpp/.h`, `FrameRenderer11.cpp/.h`, `TexturedDraw11.cpp/.h`, and `FrameBrightness.h`. Replace display gamma writes with a frame-local RGB gain. Remove `DesktopGamma.h`. | **STATICALLY VERIFIED.** No active renderer calls gamma-ramp APIs. **AUTOMATED TESTED.** DX9 HAL, DX11 WARP, and DX11 Iris Xe passed independent brightness, saturation, and coverage checks. In game, open two clients with brightness 25 and 75. Close both orders and check a desktop reference and the remaining window. |
| CS-007 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `ObjectManager.cpp` clears actor references only when the retiring node is an actor. | **AUTOMATED TESTED.** The owner probe checked scene, actor, and null retirement. In game, change scenes with actor effects still active. |
| CS-008 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMScene*.cpp/.h`, `TMFieldScene.cpp`, `TMFieldSceneSessionPackets.cpp`. Bind the first matching ticket to the queued request and use elapsed time. | **AUTOMATED TESTED.** Nine transfer checks and the Go transfer suites passed. Exercise a real client between two game processes with a clock near wrap and a delayed close. |
| CS-009 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `NewApp.cpp/.h`, `NewAppWindow.cpp`, `TimerManager.cpp`. Partial startup and normal exit release the renderer before window destruction. | **AUTOMATED TESTED.** The lifecycle probe released the mock renderer once in both paths. Renderer teardown after an injected real startup failure is pending. CS-006 removed the desktop ramp writes. |
| CS-010 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `NewApp.cpp` loads the music catalog before playback when music is enabled. | **AUTOMATED TESTED.** Music list parser and startup contract passed. Listen to dungeon track 7 with sound effects muted to confirm in-game selection. |
| CS-011 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `DirShow.cpp/.h`, `TMSelectServerScene.cpp`, `TMSelectCharScene.cpp`. Publish the track after playback starts and delay retries of the failed track. | **AUTOMATED TESTED.** Seven graph checks passed. In game, enter a zone with a temporarily unreadable track and confirm playback after recovery. |
| CS-012 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSceneGround.cpp`, `TMScene.cpp`, `TMFieldScene.cpp`, `TMFieldSceneWorld.cpp`. Restore the active dungeon class after neighbor prefetch and update weather after crossing. | **AUTOMATED TESTED.** Five terrain and weather checks passed. Cross from field 0711 to 0811 with snow enabled in each renderer. |
| CS-013 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMScene.cpp` applies the camera pose at the first, interior, and last exact keyframe ticks. | **AUTOMATED TESTED.** Four shipped camera path checks passed. Observe the selected character camera on both targets. |
| CS-014 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSelectCharScene*.cpp/.h`, `SControlContainer.cpp/.h`. Enter and the button share the creation guard. Settlement owns the pending request. | **AUTOMATED TESTED.** The creation probe passed 12 checks. Test keyboard and mouse creation, cancel, delayed reply, and reconnect with a real session. |
| CS-015 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSelectCharScene.cpp`, `SceneSafetyPolicy.h`, `ControlType.h`, `SControlBase.h`. Validate all required selection IDs and types before binding. | **AUTOMATED TESTED.** The stock layout passed. Each missing or incorrectly typed required control failed preflight. Verify selection and class menus in game. |
| CS-016 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSceneResources.cpp` uses the list capacity and the requested inclusive line range. | **AUTOMATED TESTED.** All 105 help rows load in base, EN, and PT. The portal and store ranges passed. Scroll to the final help entry in each locale in game. |
| CS-017 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSelectCharScene.cpp` and `TMSelectServerScene.cpp` keep local ownership until the terrain and objects load. | **AUTOMATED TESTED.** The production excerpts release both allocations on object-load failure and release terrain on terrain-load failure. Success transfers both nodes to the scene. In game, inject each resource failure in both selection scenes and confirm orderly exit. |
| CS-018 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMGroundQueries.cpp`, `TMSceneGround.cpp`. Each pick returns a hit from its ray or a miss. Scene selection ignores misses. | **AUTOMATED TESTED.** The probe covered hit, miss, and adjacent terrain. In game, click across a block boundary during Auto Run and repeat at a high camera angle. Check the click marker and destination. |
| CS-019 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSea.cpp/.h`, `TMGroundQueries.cpp`, `TMSceneGround.cpp`, `TMFloat.cpp`. Share the grid origin, vertex heights and frame tick. Keep a flat immersion height. | **AUTOMATED TESTED.** Both targets passed the Azran record, fractional interpolation, and fog and dungeon wave checks. In game, compare the moving float and ripple to the water near (2459.5, 1692.5). |
| CS-020 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMLight.cpp/.h`, `TMObjectContainer.cpp`, `TMScene.cpp`, `ObjectManager.cpp`, `NewApp.cpp`. Select the nearest visible lights each frame. Publish within device capacity. | **AUTOMATED TESTED.** Both stock `Field0816.dat` lights coexist on Iris Xe DX9 HAL and in the native frame input. In game, compare brightness while rotating the camera and while the block leaves the active set. |
| CS-021 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFloat.cpp` uses the base scene for its terrain queries. | **AUTOMATED TESTED.** The probe found 47 stock menu float records and ran the floating model and billboard paths. Observe the default server menu and a field with both types. |
| CS-022 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSea.cpp/.h`, `TMObjectContainer.cpp`, `TMGroundQueries.cpp`. Retain valid geometry and retry the DX9 mesh. Expose water queries only when the surface is available. | **AUTOMATED TESTED.** Eight injected creation failures released incomplete buffers. The next eligible attempt rebuilt the mesh. In game, inject DX9 buffer failure while approaching the Azran sea. Observe the water, camera, and float after recovery. |
| CS-023 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `AirMoveMotion.h`, `TMFieldSceneMovement.cpp`, `PacketViewTests.cpp`. Cap travel at each waypoint and skip zero-time updates. | **AUTOMATED TESTED.** All five routes reached their endpoints at 33 and 100 ms. The test gate also covers 16 ms. Observe route 2 and 4 landing at 10 FPS in game. |
| CS-024 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneMovement.cpp`, `TMFieldScene.cpp/.h`, `SceneDisconnectContractTests.cpp`. Accept Mode 1 before starting flight. Retry Mode 2 only after local queue rejection. | **AUTOMATED TESTED.** The probe checked both rejected sends, one accepted retry, death, and external teleport. The Go flight tests passed. Inject client send backpressure at takeoff and landing. Confirm the panel, rider, and server-owned endpoint after retry. |
| CS-025 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneInput.cpp`, `TMFieldScene.cpp/.h`, `FieldViewContractTests.cpp`. Suppress the keypad character by its scan code. Remove the cross-event latch. | **AUTOMATED TESTED.** All ten keypad characters are consumed. The first skill shortcut after an emote selects its slot in both keyboard modes. Repeat with a physical keyboard in game. |
| CS-026 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneInput.cpp`, `TMHuman.h`, `TMHumanPackets.cpp`. Arm the pending emote after queue acceptance. Match the owner echo and expire the guard after 1500 ms. | **AUTOMATED TESTED.** Rejection, retry, duplicate input, wrap, rewind, and an unrelated late echo passed. Observe the emote on the owner and observer after injected rejection and delayed delivery. |
| CS-027 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneAutomation.cpp`. Send the C.C. return through the checked ground route. The route commits prediction only after transport acceptance. | **AUTOMATED TESTED.** The return probe preserved state on rejection and delegated the retry to the ground route. The Go rejection test passed. Force rejection while returning to an anchor within ten cells. Compare owner and observer until the accepted retry arrives. |
| CS-028 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMUtil.cpp/.h`, `TMFieldSceneSkills.cpp`, `SGridInput.cpp`. Queue the request before prediction, facing, cooldown, and rotation. | **AUTOMATED TESTED.** Cast excerpts cover socket rejection, cadence, and accepted enqueue without flush. Source contracts cover the grid. In game, force rejection and retry through targeted, area, automatic, and grid casts. Verify effects and cooldown. |
| CS-029 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneCombat.cpp`, `TMFieldScene.h`, `TMFieldSceneInput.cpp`, `MountedCombatProbe.inl`. Distinguish retryable submission from an unhandled click. Commit attack progress only after acceptance. | **AUTOMATED TESTED.** Source contracts check click and repeat consumers and local echo ordering. In game, reject a click and a repeat. Confirm no ground movement and a hit on the retained target after recovery. |
| CS-030 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneSkills.cpp` scans the configured belt suffix once in cyclic order. | **AUTOMATED TESTED.** The audit probe checks sparse wrap and empty suffix on both pages. In game, verify that the belt highlight follows the rotated skill. |
| CS-031 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneCombat.cpp` applies the enqueued flag to both PK controls. | **AUTOMATED TESTED.** The production toggle probe covers rejection and accepted enable and disable. In game, compare the key and toolbar with the server's mode notice after queue recovery. |
| CS-032 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneCombatPackets.cpp` uses the distance limit only for floating numbers. | **AUTOMATED TESTED.** The production loop applies HP and reactions to distant and nearby targets in one frame, with a known or unresolved attacker. In game, observe that two-target frame through another player. |
| CS-033 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneCombatPackets.cpp`, `TMHuman.h`, `TMHumanEffects.cpp`, `TMArrow.cpp/.h`. Bind animation to its caster and copy the attack flag into delayed effects. | **AUTOMATED TESTED.** Observed normal and critical hits preserve the local flag. **STATICALLY VERIFIED.** The projectile stores the event flag. In game, interleave local and remote normal and critical attacks. Compare arrows in flight and at impact. |
| CS-034 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneCombatPackets.cpp` commits the Kefra push only after queue acceptance. | **AUTOMATED TESTED.** The push excerpt preserves target and run state on rejection. It applies the accepted route once. In game, confirm rider, stop coordinates, and observer movement during a rejected then accepted push. |
| CS-036 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMHumanCombat.cpp`, `ground_pickup_edges_test.go`, `critical_persistence_ground_test.go`. Send currency pickup with slot hint zero. Preserve the target and cooldown on queue failure. | **AUTOMATED TESTED.** The pickup probe and Go tests covered full Carry, queue rejection, retry, settlement, and rollback. In game, fill Carry, collect Gold Coin 454 after a queue rejection, and verify one balance credit and removal on the observer. |
| CS-037 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMHumanAnimation.cpp`, `TMHuman.cpp/.h`. Give each hand its own cooldown and record only effects added to the scene. | **AUTOMATED TESTED.** Both hands emit on the first eligible tick. Lost creation, exact deadlines, clock wrap, and rewind passed. In game, verify both flashes and particles on a two-hand attack. |
| CS-038 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMHumanEffects.cpp` runs Hydra's dedicated emitter and keeps its eye updates. | **AUTOMATED TESTED.** Both billboards emitted at the existing cadence. Eye updates and the retirement guard passed. Observe both heads at normal and low FPS in game. |
| CS-039 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMHumanEffects.cpp` projects the Mana Control shade on world X and Z. | **AUTOMATED TESTED.** Terrain sampled the caster's horizontal position across a block seam with a different altitude. Verify skill 46 on uneven terrain in game. |
| CS-040 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMHumanEffects.cpp` sets Skill Amplify visibility before adding the plane. | **AUTOMATED TESTED.** Hidden and visible creation passed. Capture the first rendered frame after applying the buff with buff effects hidden and shown. |
| CS-041 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMShade.cpp` samples the loaded neighbor that contains each vertex. It recomputes a fallback when the tile is missing. | **AUTOMATED TESTED.** The production probe checks the right-hand seam with both neighbors loaded, with the right tile missing, and without terrain. In game, cross that seam with a visible shade in each renderer. |
| CS-042 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMEffectBillBoard2.cpp/.h`, `EffectTiming.h`. Use one wrap-safe age for expiry, progress, and scale. | **AUTOMATED TESTED.** Tick zero, a backward correction, forward wrap, and exact expiry passed. Capture a timed ground plane across an injected 85 ms rewind. |
| CS-035 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMHumanPackets.cpp`, `SceneDisconnectContractTests.cpp`. Stage routes before changing the active waypoint, speed, or stop state. | **AUTOMATED TESTED.** Two rejected plans and a failed bridge preserve movement. A usable bridge and accepted local stop update commit. Compare a displaced remote actor and its observer during an obstructed reroute in game. |
| CS-043 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMEffectSkinMesh.cpp`. Use the wing skeleton cut. Bound actor animation lookups to the actor table. | **AUTOMATED TESTED.** The effect source regression and both Release builds passed. Observe all three delayed wings in game. |
| CS-044 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMHuman.cpp` hides the actor title and its bar during delayed deletion. | **AUTOMATED TESTED.** The owner probe confirmed hiding only the retiring actor's controls. In game, remove a visible target with a title banner and confirm it disappears immediately. |
| CS-045 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMHumanRender.cpp`, `TMHumanUI.cpp`. Look up common meshes only for IDs 2888 and 2889. | **AUTOMATED TESTED.** Ordinary actors leave the cache and its retention untouched. Both special IDs use the cache and missing assets fall back. Check actor drawing and mouse selection in game. |
| CS-046 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMEffectMeshRotate.cpp`, `TMSkillSpChange.cpp`, `EffectTiming.h`. Clamp the timed phase and expire after the configured lifetime. | **AUTOMATED TESTED.** Both effects survive a rewind and the exact deadline. Wrapped phase and expiry passed. Observe the orbital effect and the Spirit Change light across a clock correction in game. |
| CS-047 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMHumanAppearance.cpp`. Recompute the footprint class from the current skeleton. Use the fresh actor default for unclassified skeletons. | **AUTOMATED TESTED.** Fire Pogball uses class 1 with or without a prior Pumpkin Bat. Unknown and retiring actors passed. Check both mounts on terrain that shows footprints. |
| CS-048 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMHuman.h`, `TMHumanMounts.cpp`, `TMHumanRender.cpp`, `TMHumanAnimation.cpp`, `HumanStateSafetyTests.cpp`. Use the flight scale for the mesh, rider offsets, and animation. Preserve the equipped scale. | **AUTOMATED TESTED.** Both flight meshes use 0.90 axes at rider scale 0.90. The owner and scene guards passed. Compare flight appearance and the restored mount after arrival, death, and external teleport in game. |
| CS-049 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `MonsterVisualScale.h`, `SceneDisconnectContractTests.cpp`. Apply the visual ceiling to canonical unsigned CON and guard against a nonpositive scale. | **AUTOMATED TESTED.** All 65,536 word-range values, wider inputs, and nonpositive scale fallback passed. Spawn configured fixtures with CON 40000 and 63536. Compare both renderers and confirm their delivered score. |
| CS-050 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMCannon.cpp` sets the recoil pose before the item pick update. A new shot uses the authored base. | **AUTOMATED TESTED.** Recoil returned to base at the deadline, after a stalled frame, and across clock wrap. Muzzle and shade anchors matched on a second shot during recoil. Observe the kick, muzzle, and pointer selection in game. |
| CS-051 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMDrop.cpp/.h` starts the emitter clock on its first visible update and caps each step at 100 ms. | **AUTOMATED TESTED.** First visibility, re-entry, stall, rewind, and wrap passed. Observe a newly visible emitter and check its splash cadence and sound in game. |
| CS-052 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMGate.cpp` bounds the angle and commits the endpoint pose with the stable state. | **AUTOMATED TESTED.** Open, close, lock, stalled frame, deadline, rewind, and wrap passed. Ground mask and Go gate checks passed. Observe the first frame after a stall during an open and a lock in game. |
| CS-053 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFish.cpp`, `TMButterFly.cpp`. Use the matching light channel for each emissive component. | **AUTOMATED TESTED.** All RGB components match the expected material values under unequal light and backlight. Observe both actors under tinted field lighting in game. |
| CS-054 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMArrow.cpp/.h`. A scene-owned beam and its arrow clear the borrow when either dies. Update skips a beam marked for deletion. | **AUTOMATED TESTED.** The lifecycle probe exercised both destruction orders. Magic Arrow cancellation and map exit are pending in game. |
| CS-055 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMArrow.cpp` retires a projectile at expiry even when mesh lookup fails. | **AUTOMATED TESTED.** The lifecycle probe kept a missing-mesh projectile before expiry and retired it without impact at expiry. |
| CS-056 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMArrow.cpp` assigns the target position before emitting the impact. | **AUTOMATED TESTED.** The lifecycle probe checked a first update after expiry. Visual impact alignment under a stalled frame is pending. |
| CS-057 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `GroundItemCollision.h` clips each gate mask row to the current height window. | **AUTOMATED TESTED.** The native Kefra mask stamps all overlapping interior cells and restores the base when reopened. In game, observe owner and observer movement after close and open with the gate on the left window edge. |
| CS-058 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `SGridTooltip.cpp` uses the level requirement result for the level row. | **AUTOMATED TESTED.** The long Club tooltip probe displays red below the required level and white at the requirement. In game, verify the boundary in EN and PT. |
| CS-059 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneInventoryPackets.cpp` treats an empty pickup payload as an acknowledgement. The authoritative slot update owns inventory and grid changes. | **AUTOMATED TESTED.** The pickup probe covered occupied and empty slots, a legacy payload and the reserved slot. Gold Fairy merge and removal in game are pending. |
| CS-060 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneTrade.cpp`, `TMFieldScene.cpp`. Close the trade gold edit through the shared helper and invalidate its mode. | **AUTOMATED TESTED.** Both focus modes, queued confirmation after close, and an unrelated modal passed. Cancel from the peer with the gold edit focused, then type in chat in game. |
| CS-061 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `InventoryTransactionContract.h`, `SGridCommerce.cpp`, `SGridTooltip.cpp`, `premium_shop.go`. Translate between sparse grid cells and compact catalog slots. Deliver the committed item separately. | **AUTOMATED TESTED.** Purchases and prices map across all 27 cells. The Go settlement test covers slot 26 and its receipt. Force WebView2 failure and buy from both lower rows in game. |
| CS-062 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneMerchant.cpp`, `handlers.go`, `critical_persistence_shops.go`. Publish the committed Carry slot and gold regardless of server shop context. Apply the receipt through Carry replacement. | **AUTOMATED TESTED.** A held commit publishes the item and gold with the original server shop still bound. Switch to a different merchant during a delayed commit in game. |
| CS-063 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `SGridTooltip.cpp`, `SceneSafetyPolicy.h`, EN/PT `UIString.txt`, `client_locale_overrides.json`. Use row 339 with English fallback. | **AUTOMATED TESTED.** Both locale rows preserve the unsigned amount and fit the UI string buffer. Check the fallback tooltip in EN and PT in game. |
| CS-064 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `SGridTooltip.cpp`, grid and hover lifecycles, `TMFieldSceneInventoryPackets.cpp`. Clear old tooltip rows. Deduplicate read-only requests by capsule ID and update only the matching visible hover. | **AUTOMATED TESTED.** The scene probe preserved the current tooltip across a late reply, local enqueue rejection, timeout, and a modal. In game, hover a priced item and two filled seals in EN/PT. Delay and reorder the server replies and keep the cursor still. |
| CS-065 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `SGridTooltip.cpp`, `TooltipPolicy.h`, `TMScene.cpp`, `TMFieldScene.cpp/.h`. Display loading until clock synchronization. Refresh on reply and each displayed second. | **AUTOMATED TESTED.** The probe advanced a stationary tooltip from loading to 10:00 to 09:59 and checked the opening label. The unit test covered tick zero and wrap. In game, hold the cursor on each ticket schedule through synchronization and an opening boundary. |
| CS-066 | Corrected locally. `EXTENSAO_COORDENADA`. | `celestial_capsule.go`, `codec.go`, `CapsuleInfoContract.h`, `SGridTooltip.cpp`. Use a reserved word for skill ID zero in the existing 52-byte response. | **AUTOMATED TESTED.** Go tests distinguish an empty skill slot, the first TransKnight skill, and a mixed branch. The client probe draws skill zero and a legacy positive ID from the same reply. In game, inspect a seal with only the first TransKnight skill in EN/PT. |
| CS-067 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `SCursor.cpp` centers the copied sprite by its actual width and height. | **AUTOMATED TESTED.** The cursor probe passed rectangular and square sprites, resize, item offset, and the mesh route. In game, drag 24- and 32-pixel sprites at scale 1 and 2 and drop them into the grid on DX9 and native DX11. |
| CS-068 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `SCursor.cpp` clears the active cursor on destruction only if it owns the published reference. | **AUTOMATED TESTED.** The lifecycle probe destroyed the old and active cursors. Mouse input during a real scene initialization failure is pending. |
| CS-069 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `EventTranslator.cpp` uses a single context for status and conversion. Release it on every acquired path. [Win32 input context](https://learn.microsoft.com/en-us/windows/win32/api/imm/nf-imm-immgetcontext) | **AUTOMATED TESTED.** The production excerpt balanced open, closed, absent, and failed conversion queries. In game, alternate focus between edits while the Windows IME is closed and open. |
| CS-070 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `SEditableText.cpp`, `SControlContainer.cpp`, and `NewAppWindow.cpp` clear unfinished composition on focus loss and composition end. Committed text remains editable. [Win32 composition end](https://learn.microsoft.com/en-us/windows/win32/intl/wm-ime-endcomposition) | **AUTOMATED TESTED.** The probe checked active composition, focus loss, ended composition, and Backspace. In game, commit and cancel with a Windows IME, then return focus and press Backspace in both renderers. |
| CS-071 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `SButton.cpp` consumes the press and refreshes the skin before suppressing a callback. Measure the 500 ms interval with elapsed time. | **AUTOMATED TESTED.** A throttled release cleared the skin. A later release after an outside press did not activate the button. Rollover preserved the exact interval. Repeat on a modal and field button in game. |
| CS-072 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `SListBox.cpp/.h`, `SScrollBar.cpp`, and `TMFieldSceneInput.cpp` share the last viewport position, including an attached editor. Clamp both on mutation and resize. | **AUTOMATED TESTED.** The production probe covered fitting rows, a full final page, deletion, resize, attached editor, and emptying. In game, resize chat with Plus and scroll both a fitting and overflowing list. |
| CS-073 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneUI.cpp`, `TMFieldScene.cpp`, and `SListBox.cpp/.h` store the configured group and slot in the row. The field checks the endpoint and its population. | **AUTOMATED TESTED.** The production probe used a group with channels 1 and 3. Row 1 queued 3 and the current channel was rejected. Confirm both outcomes in that topology in game. |
| CS-074 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `ChannelStatusRequest.h`, `ChannelStatusCache.h`, `ServerStatus.h`, and `Basedef.h` / `BasedefSystem.cpp` read through EOF and require the configured population entries. `SceneSafetyPolicy.h` and EN/PT `UIString.txt` with the locale override provide feedback. | **AUTOMATED TESTED.** The production probe read two fragments and refused the channel at 700. Missing counts showed the unavailable message. The architecture regression checks exact fit, overflow, failed completion, and embedded NUL. Observe a split response and an unavailable feed in EN/PT in game. |
| CS-075 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneUI.cpp` submits one visible buff caption to the existing `SText` cache. Hide the tooltip on hover exit. | **AUTOMATED TESTED.** The production excerpt sent the final hovered caption, reused an unchanged caption, updated at the next second, and hid without clearing. Verify the live buff countdown and mask updates during a steady hover on both renderers. |
| CS-076 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneUI.cpp` transfers terrain and object ownership after both bootstrap loads. | **AUTOMATED TESTED.** The production excerpt releases failed loads and attaches successful loads once. In game, inject a missing initial terrain file and a malformed object file in separate runs and confirm orderly cleanup. |
| CS-077 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `NativeScoreHud.h` arms the hold explicitly and uses elapsed time for both repeat stages. `NativeScoreHudTests.cpp` covers timer rollover. | **AUTOMATED TESTED.** The regression checked short holds across rollover, both strict interval boundaries, release, and timestamp zero. The Go stat-point tests passed. In game, confirm a short hold produces one request and a long hold repeats until release. |
| CS-078 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TextureManager.cpp/.h` and `FrameRenderer11.cpp` share the effect mip-count policy. | **AUTOMATED TESTED.** Iris Xe DX9 HAL and DX11 WARP uploaded one Fire01 level at quality 0 and 9 and four at 10 and 30. Compare the receding effect at both settings in game. |
| CS-079 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `dsutil.cpp/.h` keep the shared sample refill pending until writing and unlocking succeed. | **AUTOMATED TESTED.** The probe rejected restore, lock, reset, read, and unlock failures. A duplicate retried the refill and played only after recovery. Induce a DirectSound buffer loss on a physical audio output and verify resumed effects in game. |
| CS-080 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `dsutil.cpp/.h` initialize waveform state and release each WinMM handle once. | **AUTOMATED TESTED.** WinMM closed one handle per malformed, reopened, and retired file. A valid file returned its original PCM bytes. |
| CS-081 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `dsutil.cpp/.h` validate the effects list before sound setup. `NewApp.cpp` uses the existing startup failure path and initializes music independently. | **AUTOMATED TESTED.** The loader reported missing, empty, and malformed lists. A valid list retained the path and channel count. Start with effects enabled and the sound list absent in a client fixture. Check the startup log and music. |
| CS-082 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMMesh.cpp`, `MsaLoad.h`, and `CMesh.cpp` use the full bounds scan and initialize every animated overlay UV. | **AUTOMATED TESTED.** The last vertex expanded `etc006.msa` to Z=0 and copied both `elfbow.msa` UVs. The color layout and a skin whose final vertex sets the radius passed. Check culling, picking, and inventory centering in game. |
| CS-083 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `MeshManager.cpp/.h` publish a common mesh after successful load and space retries by one second. Keep the file-open miss policy. | **AUTOMATED TESTED.** The transient open probe blocked publication and retries before the deadline, then loaded and reused the geometry. Confirm the visible mesh recovers after a transient runtime resource failure. |
| CS-084 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `CFrame.cpp` transforms offsets for skeletons 54, 56, and 57 through the combined frame matrix. | **AUTOMATED TESTED.** The attachment probe checked rotation, translation, zero offset, and the separate rider matrix. The December 2 follow-up corrected the third attachment output. [Follow-up](#native-client-audit-follow-up--2026-12-02). |
| CS-085 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `CMesh.cpp` uploads the normalized direction in a four-float DX9 constant with W=0. | **AUTOMATED TESTED.** The upload probe verified register 1, normalized XYZ, and W=0. The shipped skin shader instructions use the register for three-component lighting. |
| CS-086 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSkinMesh.cpp/.h` and `SkinAnimationIndex.h` track sampled and selected cuts separately. `TMHuman.cpp` explicitly restarts combo clips. | **AUTOMATED TESTED.** The probe selected twice before sampling, including a one-tick intermediate cut. Matrix and quaternion paths kept the earlier sample. Extent and explicit restart checks passed. Inspect mounted afterimages and restarted attack combos in game. |
| CS-087 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMEffectSWSwing.cpp/.h`, `CMesh.cpp`, `TMSkinMesh.cpp`. Remove the permanent enchant glow when the trail is replaced or its skin is retired. | **AUTOMATED TESTED.** Source contracts and both Release builds passed. Rebuild an enchanted weapon's skin in game to confirm one glow. |
| CS-088 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMEffectSWSwing.cpp` expires attack state before hidden and invisible exits. Both backends suppress hidden ribbons. | **AUTOMATED TESTED.** The lifecycle probe covered the expiry boundary. Skill 75 after a visible swing remains pending in game. |
| CS-089 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMEffectSWSwing.cpp`, `EffectVisualMath.h`. Decode the packed grade and rate. Reject any grade without a palette entry. | **AUTOMATED TESTED.** All 256 packed values were checked. The four valid grades keep their legacy colors. |
| CS-090 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMEffect.cpp/.h` apply camera rejection with radius and zoom padding. The affected skill and billboard updates retain their show policy. | **AUTOMATED TESTED.** The probe exercised both camera shapes, padding, hidden and non-field behavior, and an Ice Spear crossing into view. Check weapon trails, billboards, and moving spells at both camera edges in game. |
| CS-091 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMEffectFirework.cpp` gives colored quads alpha and selects texture and diffuse modulation in DX9. | **AUTOMATED TESTED.** The production color probe checked red, green, and the faded phase. Compare the colored and gray layers in both renderers in game. |
| CS-092 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMRain.cpp` and `TMSnow.cpp` recycle particles above their current fall floor in each camera state. | **AUTOMATED TESTED.** The rain probe observed one splash and a new fall without focus. The snow probe covered unfocused, focused, and server selection heights. Check a field focus transition during precipitation. |
| CS-093 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMDust.cpp` uses a padded fog distance for emission and the existing four-unit listener threshold for audio. | **AUTOMATED TESTED.** All three types skipped far emission, preserved their interval, and played sound only inside the listener range. Walk from out of view through the audible range of each emitter in game. |
| CS-094 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMEffectMesh.cpp` checks both DX9 buffers before changing device state. The draw still reaches the existing restore sequence. | **AUTOMATED TESTED.** The `EffectSafetyTests.cpp` source contract verified the guard and restore order. Inject missing geometry before a second effect and inspect the second draw in DX9. |
| CS-095 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFireEffect.cpp` clamps the float duration before conversion. | **AUTOMATED TESTED.** The production expression passed coincident, short, normal, long, and non-finite inputs. Observe a fire breath with nearly coincident source and target. |
| CS-096 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSkillMagicArrow.cpp/.h` and `TMSkillFreezeBlade.cpp/.h` keep one trail clock per effect. | **AUTOMATED TESTED.** Overlapping instances emitted independently. Arrow types 3 and 4 emitted no trail. Interval boundaries and tick wrap passed. Compare two simultaneous trails in game. |
| CS-097 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSkillHolyTouch.cpp` uses the Z offsets for the Z axis. | **AUTOMATED TESTED.** The production placement generated four distinct centers. Observe the four type-0 pillars in game. |
| CS-098 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSkillIceSpear.cpp` and `TMSkillMeteorStorm.cpp` apply the original impact offsets to the final target. | **AUTOMATED TESTED.** Ice Spear placed its burst at the target after a skipped flight frame. Meteor impact ignored stale flight height. Check both spells against a moving or vertically offset target. |
| CS-099 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSkillThunderBolt.cpp` initializes both positions of the second billboard. | **AUTOMATED TESTED.** Both layers used the target and original vertical offset. Observe the Corrupted Crystal bolt away from the map origin in game. |
| CS-100 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSkillMeteorStorm.cpp` shares a center for each level-2 particle, blast, and billboard group. | **AUTOMATED TESTED.** Four centers were distinct. Each group kept its height and lifetime. Observe the four bursts during a level-2 meteor impact in game. |
| CS-101 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMCamera.cpp/.h` calculate collision and map-edge distance for the current pose only. | **AUTOMATED TESTED.** The probe covered repeated collisions, near-horizontal pitch, large overlap, fixed camera, obstacle exit, and map-edge adjustment. Verify zoom input during and after a collision on raised terrain in game. |
| CS-102 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSky.cpp` renders each moon layer once after the star loop. | **AUTOMATED TESTED.** The probe counted 20 stars and two moon layers across night and transition states. Check moon brightness and fade in DX9 and native DX11. |
| CS-103 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSky.cpp` makes the server selection preset exclusive. | **AUTOMATED TESTED.** Server selection keeps both configured distances plus the shared offset. Demo, character selection, and open field use their own profiles. Check selection scenery and field transition. |
| CS-104 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `LightingProfile.h` rejects non-finite color records before assigning their channels. | **AUTOMATED TESTED.** `LightingProfileTests.cpp` checked NaN, infinity, preservation of previous channels, and the shipped file. |
| CS-105 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMHouse.cpp` uses visibility for type-4 particle emission. Sound retains its three-unit threshold. | **AUTOMATED TESTED.** The probe counted particles and sounds inside and outside camera and listening ranges. Check map object 607 while turning the camera with effects enabled. |
| CS-106 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `ClientDiagnostics.cpp` includes dimensions, scale, and logged rectangle precision in the layout signature. | **AUTOMATED TESTED.** Duplicate snapshots were suppressed. Width, height, scale, and fractional position changes emitted records. |
| CS-107 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `CrashCapture.h` uses the worker's path formatter during installation with the maximum filename length. | **AUTOMATED TESTED.** `CrashCaptureTests.cpp` accepted the last fitting temporary filename and rejected the next byte before the worker started. |
| CS-108 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFont3.cpp/.h` parse the prefix before bounding output. `ScreenQuads.h` allows the symbol, sign, and ten digits. | **AUTOMATED TESTED.** EXP 4,294,967,295, CP, and normal damage retained their glyphs. Check the full award on screen in EN and PT. |
| CS-109 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFont3.cpp` compares signed deltas for delayed activation and uses elapsed time for expiry. | **AUTOMATED TESTED.** An active number stayed visible across wrap and expired. A delayed number remained hidden until its normal visibility phase. |
| CS-110 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `RenderDevicePrimitives.cpp` uses existing legend scales at listed resolutions and cell-based dimensions elsewhere. | **AUTOMATED TESTED.** Submission passed at ten resolutions. Missing atlas and unsupported grades kept the base icon. Compare a shipped 2D legend item at 1280 × 720, 1600 × 900, and 1920 × 1080. |
| CS-111 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `Build-Client.ps1` stages and hashes both files before replacing either. It restores previous targets if the transaction fails. | **AUTOMATED TESTED.** Isolated fixtures checked both destination locks, missing input, rollback without an existing executable, staging contention, bad hashes, and repeat success. The installed client needs separate authorization. |
| CS-112 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `LanguageExtension.cpp`. Start uses the saved language without rewriting the preference. | **AUTOMATED TESTED.** The launcher fixture forwarded Start with read-only PT and with no preference file using EN. Real launcher-to-game startup is pending. |
| CS-113 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `PremiumNell.html`, `PremiumNellPageTests.mjs`. Restore focus to the equivalent category or page after redraw. Use the current page if the focused page disappears. | **AUTOMATED TESTED.** The page test preserves focus through category selection, page selection, catalog shrink, and search. In game, tab to the controls in WebView2 and use Enter or Space across consecutive redraws. |
| CS-114 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldScene.cpp/.h`, `TMFieldSceneEvents.cpp`, `QuizEventPacket.h`, `SceneSafetyPolicy.h`, `UIString.txt`, and `client_locale_overrides.json`. Keep the question and deadline on local queue rejection. | **AUTOMATED TESTED.** The production excerpt preserved the panel and showed the English fallback. The architecture gate loaded EN/PT row 340. In game, reject the local queue and resubmit before expiry in both languages. |
| CS-115 | Corrected locally. `EXTENSAO_COORDENADA`. | Quiz scene and packet files, `quiz_round.go`, `critical_persistence_quiz.go`, and `internal/wire/quiz.go`. Retry preserves the token and deadline. Reward admission reserves the attempt. | **AUTOMATED TESTED.** The client reopens the original choices and rejects stale and expired retry frames. The server fixture reports two queue refusals, settles one durable reward, and retains the fence after an indeterminate commit. In game, fill the local server's critical queue, receive Retry, clear the queue, and verify one reward within the same round in EN/PT. |
| CS-116 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldScene.cpp`, `TMFieldSceneEvents.cpp`, and `premium_firework.go`. Only an accepted enqueue closes the drawing. The server owns the inventory update. | **AUTOMATED TESTED.** The production excerpt preserved the drawing and stack after rejection. The accepted intent preserved slot and pattern bytes. Go tests checked consumption, rollback, and observer delivery. In game, try a full client queue and then retry with a stack, including its final item. |
| CS-117 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `ClientSettings.h` discards an overlong logical record and continues at the next line. | **AUTOMATED TESTED.** A long comment cannot set the idle cap. A malformed long setting is discarded. The last line without a newline still loads. |
| CS-118 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldSceneSocial.cpp/.h`, `TMHumanUI.cpp`, `TMHuman.cpp/.h`, and `TMItem.cpp`. Refresh visible marks by guild and channel. Remove the one-time binding flag. | **AUTOMATED TESTED.** The producer and completion probe passed retry, deduplication, timer wrap, and slot reuse. In game, keep a guild member in view through an HTTPS failure and a later successful retry. Force cache eviction and confirm the correct emblem and rank border on a player and a guild-marked ground item. |
| CS-119 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `Structures.h`, `TMGlobal.h`, `TMFieldSceneMovement.cpp`, locale row 343, and loader tests. The existing route uses its localized destination with English fallback. | **AUTOMATED TESTED.** The production loader and fallback passed for base, EN, and PT. In game, open the named prompt at `(1056,1724)` in EN and PT and confirm that the destination and both actions fit. |
| CS-120 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `BasedefWorld.cpp` and `HeightWindowBounds.h` exclude blocked height before the slope check. | **AUTOMATED TESTED.** The route probe covers all eight directions, a corner closed by two walls, and a valid diagonal. In game, walk from height 126 toward an adjacent blocked cell and verify the predicted and authoritative positions. |
| CS-121 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `BasedefWorld.cpp` shares a traversal between attack approach and exact target checks. | **AUTOMATED TESTED.** The production probe covers signed heights, corner walls, the first and final step, and out-of-window rejection. The server line-of-sight tests passed. In game, fire a physical attack and an area skill at targets on flat ground and across a final-step cliff. |
| CS-122 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `BasedefTables.h`, `CoreDataSafetyTests.cpp`, `native_audit_contract_test.go`. Match all 201 server Celestial EXP milestones. The HUD and selection screen use the corrected table. | **AUTOMATED TESTED.** The Go contract test compared every milestone. In game, confirm the EXP band and next threshold at displayed levels 199 and 200 on both screens. |
| CS-123 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMSelectServerScene.cpp/.h`, `SListBox.cpp/.h`, and `ServerEndpoint.h` resolve the daily configured slot before drawing the featured row. Confirmation and refresh keep that identity. | **AUTOMATED TESTED.** The production probe confirmed the featured label, group, endpoint, sparse rotation, refreshed order, and cleared selection after removal. Select a featured row and connect to its displayed physical group in a client fixture. |
| CS-124 | Corrected locally. `EXTENSAO_COORDENADA`. | `TMFieldSceneMix.cpp`, `FieldActionPending.h`, `ObjectManager.h`, `CPSock.h`, `TMScene.cpp`, `MessagePanelPacket.h`, `codec.go`, and the Go composition handlers. Bind completion to the sending connection and initiating panel opening. | **AUTOMATED TESTED.** The production excerpt probe covered failed enqueue, late completion after a panel switch or reopen, malformed replies, and scene reload. In game, delay Tiny's result, open Aylin and stage an item, then deliver Tiny's result. Repeat with the same panel reopened and with a certified rejection. |
| CS-125 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `AccountLoginAttempt.h` and `TMSelectServerScene.cpp/.h` enforce a 15-second monotonic deadline and close the socket before accepting a late reply. `SceneSafetyPolicy.h`, EN/PT `UIString.txt`, and the locale override define the retry notice. | **AUTOMATED TESTED.** The production scene excerpt closed the connection once and restored the controls. The architecture regression verifies the exact deadline, late reply, and retry window. Hold the socket open past the deadline, deliver a late reply, and retry in EN/PT in game. |
| CS-126 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `SGridInput.cpp`, `TMFieldScene.cpp/.h`, `SlotItemConfirmation.h`, `TMHumanPackets.cpp` and `TMFieldSceneInventoryPackets.cpp`. Capture the displayed item and cancel on changes. Check identity and each enqueue. | **AUTOMATED TESTED.** The extraction probe tested replacement, invalidation, cancellation, both queue failures and one successful confirmation. Inventory replacement during an open prompt is pending in game. |
| CS-127 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldScene.cpp` preserves the selected channel across refresh and sends the snapshotted slot with the existing `srv` request. Start migration grace only after enqueue succeeds. | **AUTOMATED TESTED.** The production selection probe preserved channel 3 across a repeated click. The Go channel transfer tests passed. Switch from channel 1 to channel 3, refresh during the countdown, and confirm the server receives channel 3. |
| CS-128 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldScene.cpp` applies the server's cap to the first mastery button. The localized cap notice and the allocation packet stay in use. | **AUTOMATED TESTED.** The probe covered level limits, both Celestial skill exceptions, one valid allocation, and rejection at the cap. In game, allocate the 200th point and confirm repeated clicks show the cap notice in EN/PT. |
| CS-129 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldScene.cpp`. Use the `all` shortcut only for prompts with an amount source. | **AUTOMATED TESTED.** Title `all` enters text validation. The four balance shortcuts still fill their amounts. Confirm the title and reopen the shop list in game. |
| CS-130 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `TMFieldScene.cpp` clears the submitted `exp` command and preserves focus. | **AUTOMATED TESTED.** Two consecutive submissions produce one toggle and one notice. Repeat in both keyboard modes and locales in game. |
| CS-131 | Corrected locally. `EXTENSAO_COORDENADA`. | `TMFieldSceneEvents.cpp`, `TMFieldScene.cpp/.h`, the shared reply state, `gamble.go`, and `critical_persistence_gamble.go`. Stop animation at timeout and release the socket slot only on a terminal response or reconnect. Row 344 supplies the localized wait notice. | **AUTOMATED TESTED.** The production excerpt probe covered timeout, rejection, switching reels, and late and malformed results. In game, hold the result for more than ten seconds, switch reels, then deliver it. Verify both jackpots, the second reel, and the next stake in EN/PT. |
| CS-132 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `Build-Client.ps1`, `WerCrashReporter.vcxproj`, `CrashCaptureTests.vcxproj`. The executable and reporter share the native Release output. The crash suite copy matches the native reporter hash. | **AUTOMATED TESTED.** Native and standard Release Win32 gates passed. Each current crash suite passed 151 checks. |
| CS-133 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `Build-Client.ps1` runs both native graphics executables and rejects nonzero results. | **AUTOMATED TESTED.** The WARP renderer and 140 current field-scene comparison rows passed against Iris Xe DX9 HAL. A gate probe confirmed each test's nonzero exit stops validation. |

### Independent final audit — 2026-11-28

The audit ran on `main` at `fbdd88b66c7a4a0957bc3acefa39cf24a38cb250` with
the existing local changes preserved. The source audit and this register each
contain CS-001 through CS-133. The priority split remains 22 P2 and 111 P3.

#### Per-ID disposition accounting

The primary disposition is assigned from the current row and its matching
source-audit entry. All 133 IDs have a current `AUTOMATED TESTED` marker.
`CS-006` and `CS-033` also have `STATICALLY VERIFIED` evidence.

| Primary disposition | IDs | Count |
| --- | --- | ---: |
| Corrected and proven | — | 0 |
| Corrected with automated validation | CS-001 through CS-133 | 133 |
| Already corrected previously | — | 0 |
| Partial | — | 0 |
| Pending | — | 0 |
| Reopened | — | 0 |
| Invalid evidence | — | 0 |

No CS row has an explicit current `CLIENT-TESTED` marker. Broader
`CLIENT-TESTED` receipts in the performance plan do not map one-to-one to these
IDs, and several use superseded hashes. They cannot close an individual CS row
without a current ID mapping. The final acceptance gate therefore remains
pending for CS-001 through CS-133. This is a separate acceptance gate, not a
second primary disposition. CS-124 and CS-131 have current production-excerpt,
`CriticalFlowTests` and `FieldSceneSafetyTests` coverage for rejection, timeout,
late and malformed replies. Their real-client flows remain pending.

The audit gate built and invoked both `D3D11RenderTests.exe` and
`D3D11FieldSceneTests.exe`. Its field output contained 140 comparison
rows across `metrics.csv`, equipment, combat, leaf, sky and water, sprite and
static-material outputs. Earlier references to 147 comparisons and 148 crash
checks belong to superseded receipts. See the
[current DX11 validation](client/performance-and-visuals-plan.md#native-runtime-branch-removal)
for the active gate and candidate hashes.

The reported regressions below are outside CS-001 through CS-133.

| ID | Disposition | Automated evidence | Gameplay acceptance |
| --- | --- | --- | --- |
| REG-001 | Corrected with automated validation. `MODERNIZACAO_COMPATIVEL`. | `TMHumanAppearance.cpp` now retains the catalog-driven weapon posture when either hand model is unavailable and uses a neutral swing length until the model loads. This prevents the default pose for TransKnight two-handed weapons and Foema Divine Fury when the empty hand has no mesh. `FieldSceneSafetyTests` checks the no-early-return contract. | **CLIENT-TESTED.** The owner confirmed the reported weapon poses in game. |
| REG-002 | Corrected with automated validation. `PARIDADE_NATIVA`. | `TMFieldSceneSkills.cpp` now stops skill 97 when no item-746 cannon is on the player tile and cannot fall through to `GetItemFromGround`. The server keeps the authoritative exact-tile `groundCannonAt` rule. `FieldSceneSafetyTests` covers the client gate, and the focused Go cannon suite covers no cannon, adjacent cannon, player-tile cannon, damage and reserved IDs. | **CLIENT-TESTED.** The owner confirmed the reported Guardian Cannon regression is fixed. |
| REG-003 | Corrected with automated validation. `PARIDADE_NATIVA`. | `mount_health::DisplayMaximum` and `DisplayCurrent` project every configured premium no-life mount as `1/1` for the HUD. Imported premium mounts now apply that projection during appearance materialization. `TMHumanUI.cpp` no longer hides the 3980–3999 range in either label-position path, so the full bar remains visible for timed and KR premium IDs. `CoreDataSafetyTests` covers the premium ranges and `FieldSceneSafetyTests` rejects the old visibility override and missing imported projection. Server item effects and ordinary mount HP remain unchanged. | **CLIENT-TESTED.** The owner confirmed the reported premium mount bar regression is fixed. |

### Regression correction evidence — 2026-11-28

- `ArchitectureTests.exe` passed 3,200,041 checks. The current client regression set covers REG-001 through REG-003.
- Focused Go cannon tests passed `TestSephiraCannonAndThornWallLifecycle`, `TestCriticalGroundCannonCannotUseReservedLoot`, `TestGuardianCannonHitsAuthorizedPlayerAndRequiresMapCannon`, `TestWorldEntityIDsReserveCannonAndPlayerRanges` and `TestAllocGroundItemIDCannonExhaustionIsBounded`.
- The native DX11 `-NoDeploy` build passed with client SHA-256 `01E568978546A268F60834135D63FE62081C2BACA7A5314B2B028BC30647ED4A` and reporter SHA-256 `8C16769611F6FBA2486B2DC7ABA243302FF7667EC0B253D429F6F3E70BD84A5E`.
- The DX9 reference `-NoDeploy` build passed with client SHA-256 `C47556D9A8F2DA7CA8EADDB53AB0FD52BE67F6A7E146E80FE6B12C9CB4E42CA1` and reporter SHA-256 `D4048C65827468BDBD989EC6D467A88B3AE97726632DB894D42AC7DB575B04DF`.
- **CLIENT-TESTED, owner confirmation.** On 2026-11-28, the owner confirmed the reported regressions are fixed in game, including the equipped fairy model. The tested executable hash and detailed scenario logs remain unrecorded.

### Direct3D 11 post-migration audit — 2026-11-30

Use the [November 30 DX11 audit](../.agents/research/client748-dx11-audit-2026-11-30.md)
for baseline findings, corrections, and clean-build evidence in the working
tree based on `95276538c09099b2e734415976987c6c707b4964`.

| ID | Priority | Disposition | Files and summary | Validation |
| --- | --- | --- | --- | --- |
| DX11-001 | P1 | Source corrected (`CM-031` follow-up). | Restore the SDK cull and blend values. Use named constants for the frame cull default and destination-color draws. | **STATICALLY VERIFIED** against the SDK. **AUTOMATED TESTED** on WARP. Client visuals pending. |
| DX11-002 | P1 | Source corrected. | Resolve DirectXTex and WebView2 bootstrap scripts from the repository root. Route launcher binaries and intermediates under `build/temporary/client-build/`. | **AUTOMATED TESTED.** Both cold bootstrap targets, the clean client build, both clean launcher builds, and launcher language tests passed. |
| DX11-003 | P2 | Source corrected. | Cache world sampler pairs by anisotropy and front mip setting until the pipeline is released. | **STATICALLY VERIFIED** for cache creation. **AUTOMATED TESTED** on WARP for state selection. Frame-time impact remains unmeasured. |
| DX11-004 | P2 | Source corrected (`CM-017`). | Restore legacy draw state after butterfly, actor, skin-effect, floating-object, fish, and ship draws. Restore cape blending after the additive body pass. | **AUTOMATED TESTED** for nested state restoration. Client visuals pending. [Actor and ambient follow-up](#b0805-shadow-body-blending-reaches-the-cape) |
| DX11-005 | P3 | Latent defect corrected. | Use `Range::FirstIndex()` for special and standard MSA draws. All 29 current special meshes start at face zero and cover 14,330 triangles. | **STATICALLY VERIFIED** against the assets. **AUTOMATED TESTED** on WARP with a nonzero first face. |

### Historical audit build evidence

- The audit used separate native DX11 and DX9 reference targets. Use the
  [active client build procedure](build-and-integration.md#client) for current candidates.
- Audit native executable SHA-256
  `01E568978546A268F60834135D63FE62081C2BACA7A5314B2B028BC30647ED4A`.
  Audit native reporter SHA-256
  `8C16769611F6FBA2486B2DC7ABA243302FF7667EC0B253D429F6F3E70BD84A5E`.
- Logs and the PowerShell gate probe are in the ignored
  `build/temporary/client-build/client-audit-fixes/` directory. The probe covers success
  and both independent graphics test failures.
- A fresh PE import scan for those exact hashes found `d3d11.dll` and
  `D3DCOMPILER_47.dll` in the game and no matching graphics imports in the
  reporter. The scan is in
  `build/temporary/client-build/client-audit-fixes/final-audit/current-native-imports.txt`.
- Verify the final candidate's package, loaded modules and gameplay on physical GPUs. Keep native DX11 in beta until the release gates pass.

### Startup and effect lifecycle evidence

- Both Release `-NoDeploy` builds passed. The architecture suite passed
  3,199,798 checks. The renderer and field comparison passed on WARP.
- The ignored `build/temporary/client-build/client-audit-fixes/` directory contains
  `batch02-native.log`, `batch02-dx9.log` and `batch02-lifecycle.log`.
  Run `python -B build/temporary/client-build/client-audit-fixes/Extract-LifecycleProbe.py`
  then `build/temporary/client-build/client-audit-fixes/Build-LifecycleProbe.cmd` to
  exercise the production excerpts with stubs. Both variants passed
  16 checks.

### Capture and inventory evidence

- Both Release `-NoDeploy` builds passed. Architecture passed 3,199,803
  checks. The native WARP renderer and field tests passed.
- Run `python -B build/temporary/client-build/client-audit-fixes/Extract-ItemProbes.py`,
  then `build/temporary/client-build/client-audit-fixes/Build-ItemProbes.cmd`. The pickup
  probe passed 12 checks. The extraction probe passed six. The `batch03-*`
  logs record the builds and probe results.
- The focused Go Gold Fairy, critical pickup and skill crafting tests passed.
  The Go wire suite passed. Run
  `go test ./internal/game -run 'Test(GoldFairy.*|CriticalGroundPickupDetachedCommitAndSharedReservation|Extracao.*|CombineExtracao.*|SkillCraft.*|CriticalSkillCraftDetachedBoundaryReplayAndTrade)$' -count=1`
  and `go test ./internal/wire -count=1` from `SOURCE/SERVER/`.

### Launcher evidence

- Run `pwsh -NoProfile -File tools/client-assets/Build-NativeLauncherLanguage.ps1 -NoDeploy`.
  The hidden dialog regression passed. All seven PE and bootstrap tests passed.
  Installation was disabled. See `batch04-launcher.log` in the ignored audit output.
- Launcher SHA-256 `85C9C648B389BE91CA348351590FCBEFA6752A4D4E849AFBBCB1F054CA12FDE2`.
  Extension SHA-256 `0F8BC374718102129C36DAE6490676A0CAA67D5F0EE8EA0DBE752D1F8A24B4DD`.

### Character creation and wing animation evidence

- Both Release `-NoDeploy` builds passed 3,199,863 architecture checks.
  See `batch04-dx9.log` and `batch04-native.log`. The native WARP graphics
  tests passed. The build executables had SHA-256 hashes
  `6882D26D31A612124358F696B3D545A5E4D2327C35731631B068DF7866E7D3FA` (DX9)
  and `F18DA7C1150B178DF8EEEC3DCBBEF4B5B88EA680696500E778190E53366D03C5` (DX11).
- Run `python -B build/temporary/client-build/client-audit-fixes/Extract-CreationProbe.py`
  and `build/temporary/client-build/client-audit-fixes/Build-CreationProbe.cmd`.
  The probe passed send failure, repetition, cancel, late success and timeout.
- From `SOURCE/SERVER/`, run
  `go test ./internal/game -run 'Test(CreateCharacterHandler.*|CharacterNameTakenUsesIndexOrStoreFallback|CriticalCreatedCharactersRewardsAndDisconnect)$' -count=1`
  and `go test ./internal/wire -count=1`. Both passed.
- **STATICALLY VERIFIED.** `mesh/BoneAni4.txt` binds skeleton 86 to one cut.
  The first entry for skeleton 86 in `ValidIndex.bin` selects `wg010001.ani`.

### Merchant and Nell evidence

- Both Release `-NoDeploy` builds passed 3,199,947 architecture checks,
  295 socket checks, and 148 crash checks. The native WARP graphics tests
  passed, including 147 image comparisons. See `batch05-dx9.log` and
  `batch05-native.log`.
  Executable SHA-256 values are
  `30DAA06555463632BF3FD3622524DAF8DC4F919F9D236E579C0B880017098B6F` (DX9)
  and `F7AB4BF81AE52D9C7043DDEA0099777A475069422474CD602EAA5A456B502372` (DX11).
- Run `python -B build/temporary/client-build/client-audit-fixes/Extract-ShopProbe.py`
  and `build/temporary/client-build/client-audit-fixes/Build-ShopProbe.cmd`.
  All 111 checks passed. The probe uses current click, tooltip, native
  receipt, and Carry replacement code. It covers a shop switch and replay.
- Run `python -B tools/client-assets/test_client_locales.py`. All 27 locale
  tests passed. See `batch05-locales.log` in the ignored audit output.
- The focused Go purchase tests passed with and without `-race`.
  Run `go test -race ./internal/game -run 'Test(CriticalShop.*|CriticalTaxedMerchantSettlement|ShopOpenBuyAndSellLifecycle|BuyItemCoversMerchantGridCatalogAndRollbackRejections|Premium.*)$' -count=1`
  from `SOURCE/SERVER/`. The tests cover settlement, rejection, replay, unknown
  outcomes, and the existing Donate ledger contract.
- Run `go test ./internal/game ./internal/wire -count=1` from `SOURCE/SERVER/`.
  Both package suites passed.

### Movement and AirMove evidence

- **STATICALLY VERIFIED.** Ground input still validates a pick before it sets the
  target and marker. AirMove keeps the `0xAD9` envelope and action handlers.
- Run `python -B build/temporary/client-build/client-audit-fixes/Extract-MovementProbes.py`
  and `build/temporary/client-build/client-audit-fixes/Build-MovementProbes.cmd`.
  The terrain and flight probe executes current production methods with test doubles.
  The movement and timing probes reuse audit batches 08 and 06, respectively.
  All passed. See `batch06-probes.log`.
- From `SOURCE/SERVER/`, run
  `go test ./internal/game -run 'Test(AirMove.*|OnUseNPCLeavesAirMoveWindowToClient|RejectedMovementStopsPendingRouteAndCorrectsOwner|DeadPlayerMovementDoesNotSendCorrection)$' -count=1`.
  The tests passed. They cover route start, matching completion, destination,
  premature end, death, teleport, logout, and movement correction.
- Both Release Win32 `-NoDeploy` builds passed the build gate commands above.
  Each passed 3,199,959 architecture checks, 295 socket checks, and 148 crash checks.
  The native WARP renderer passed. The field gate passed 147 comparisons against Iris Xe DX9 HAL.
  See `batch06-dx9.log` and `batch06-native.log`.
  Executable SHA-256 values are
  `2F8976BF8F879E56353FCEF6D4667905FEDB6D3D30C160AC7C80D2C0A0B3764B` (DX9)
  and `04097320CB0371F332BD830C29D19656511A0F90DFEA3ECD3049CB7D3CA4D88C` (DX11).
- **CLIENT-TESTED pending.** Use the four scenarios in the disposition table.

### Combat intent and hit evidence

- Run `python -B build/temporary/client-build/client-audit-fixes/Extract-CombatProbes.py`
  and `build/temporary/client-build/client-audit-fixes/Build-CombatProbes.cmd`.
  Submission excerpts and the targeted hit loop passed with test doubles.
  The updated audit rotation probe and 602,570 existing combat checks passed.
  See `batch07-probes.log`.
- From `SOURCE/SERVER/`, run
  `go test ./internal/game ./internal/wire -run 'Test(AcceptClientSkill.*|TeleportPKAndGuildChallengeHandlers|PhysicalAttackHandler.*|OnSkillAttackRejectsInvalidCastsBeforeResources|SkillAttackSupportHealsAndRejectsCooldown|TwoTargetSkillUsesOnlyTheExplicitValidatedSecondTarget|PvPAreaSkillCapsTargetsByDistanceThenPlayerID|Attack.*)$' -count=1`.
  Both packages passed. The packet formats and server contracts are unchanged.
- Both Release Win32 `-NoDeploy` builds passed. Each passed 3,199,967 architecture
  checks, 295 socket checks, and 148 crash checks.
  Native WARP renderer tests and 147 comparisons against Iris Xe DX9 HAL passed.
  See `batch07-dx9.log` and `batch07-native.log`.
  Executable SHA-256 values are
  `B843628000F85292CD74739C5866B0C6A6D9A687CB4F2CB58B5958ECD2E4BAFC` (DX9)
  and `E55126D16AFB8DE4561BE69442CAFAAE7E735713733510C8E29B9AA7DBDA6864` (DX11).
- **CLIENT-TESTED pending.** Use the seven scenarios in the disposition table.

### Quiz and premium firework evidence

- Run `python -B build/temporary/client-build/client-audit-fixes/Extract-QuizFireworkProbe.py`
  and `build/temporary/client-build/client-audit-fixes/Build-QuizFireworkProbe.cmd`.
  The updated x86 probe passed the three production paths with a stub queue.
  See `batch08-probe.log`.
- From `SOURCE/SERVER/`, run
  `go test ./internal/game ./internal/wire -run 'Test.*(Quiz|Firework)' -count=1`
  and `go test -race ./internal/game -run 'Test(CriticalQuiz|PremiumFirework)' -count=1`.
  Both commands passed. The persistence fixture controls admission and commit outcomes.
  See `batch08-go.log` and `batch08-race.log`.
- Both Release Win32 `-NoDeploy` gates passed, including 3,199,981 architecture
  checks, 295 socket checks, and 148 crash checks per target. The native WARP
  render and field comparison suites passed against the Iris Xe DX9 reference.
  See `batch08-dx9.log` and `batch08-native.log`. Executable SHA-256 values are
  `18A14DB686305E1DD1E60EA8AC52C5F76A6CB1AB0D4D9CCFC7819948681A114A` (DX9)
  and `1F18A793C254ED988DD642398D60065240048AFE5735CE9FB84CECDAF9644C68` (DX11).
- **CLIENT-TESTED pending.** Use the three scenarios in the disposition table.

### Terrain prediction and gate mask evidence

- Run `python -B build/temporary/client-build/client-audit-fixes/Extract-TerrainProbe.py`
  and `build/temporary/client-build/client-audit-fixes/Build-TerrainProbe.cmd`. The x86
  probe exercised the current route and sight helpers. See `batch09-probe.log`.
- From `SOURCE/SERVER/`, run
  `go test ./internal/model ./internal/game -run 'Test(Terrain.*|PhysicalAttackCannotCrossBlockedTerrain|SkillAOEDoesNotHitSecondaryAcrossBlockedLineOfSight|SkillPvPAOEDoesNotHitSecondaryAcrossBlockedLineOfSight|ClosedGroundMaskRejectsRouteUntilOpened|GatePersistenceControlsTerrainTransition|CSVFixturesUpdateServerTerrainLikeClient)$' -count=1`.
  Both packages passed. See `batch09-go.log`.
- Both Release Win32 `-NoDeploy` gates passed, including 3,199,984 architecture
  checks, 295 socket checks, and 148 crash checks per target. Native WARP
  rendering and the field comparison with Iris Xe DX9 also passed.
  See `batch09-dx9.log` and `batch09-native.log`. Executable SHA-256 values are
  `CAB613BDA68917C448ED1A6F9DF9BDDF5D6788C4C2ECF30F67D0EC69CB27AE08` (DX9)
  and `EC544D92E4E4CFD239FC8EAF89CF15E6B4A8CB3CEAF3699F0CC0432EFCB636B1` (DX11).
- **CLIENT-TESTED pending.** Use the scenarios for CS-057, CS-120, and CS-121.

### Terrain bootstrap and shade evidence

- Run `python -B build/temporary/client-build/client-audit-fixes/Extract-TerrainLifecycleProbe.py`
  and `build/temporary/client-build/client-audit-fixes/Build-TerrainLifecycleProbe.cmd`.
  The probe passed three load outcomes for each scene and three shade conditions.
  See `batch10-probe.log`.
- Both Release Win32 `-NoDeploy` gates passed, including 3,199,984 architecture
  checks, 295 socket checks, and 148 crash checks per target. The three existing
  terrain guards in `SceneDisconnectContractTests.cpp` now follow the local owner.
  Native WARP rendering and the field comparison with Iris Xe DX9 passed.
  See `batch10-dx9.log` and `batch10-native.log`. Executable SHA-256 values are
  `B847FB27B193DFC450A0E2874F3BEB998AF2C30FF07E215F728B429EC0CA862D` (DX9)
  and `C5696A745379E4F6B919729CA3A386E2F44C037C7B07482ECF32C003F3801046` (DX11).
- **CLIENT-TESTED pending.** Use the scenarios for CS-017, CS-041, and CS-076.

### Channel selection and authentication deadline evidence

- Run `python -B build/temporary/client-build/client-audit-fixes/Extract-ChannelLoginProbe.py`
  and `build/temporary/client-build/client-audit-fixes/Build-ChannelLoginProbe.cmd`.
  The adapted audit probe passed 12 production-excerpt checks. See `batch11-probe.log`.
- WinINet and the real cache passed four loopback cases in `batch11-io.log`.
  The former runner was `build/temporary/client-build/client-audit-fixes/Run-ChannelStatusHttpProbe.py`.
  Use the [current build gate](#b1910-the-build-omits-the-client-io-probe) to repeat the checks.
- From `SOURCE/SERVER/`, run `go test ./internal/game -run 'Test(ChannelTransfer|LoginOnlyAdmittedAccounts)' -count=1`.
  The focused server suite passed.
- Both Release Win32 `-NoDeploy` gates passed with 3,199,990 architecture
  checks, 295 socket checks, and 148 crash checks per target. The native WARP
  renderer passed, including 147 field comparisons against Iris Xe DX9 HAL.
  See `batch11-dx9.log` and `batch11-native.log`. Executable SHA-256 values are
  `24C4B986E16D0F74B918EC56CD6065729E132A71FFE5BB84C5FB81AB4A3E4867` (DX9)
  and `853BB1439690981BD253C1120D1FE96C762F4DE9BF27D5E1D64E30A2C6EC03FE` (DX11).
- **CLIENT-TESTED pending.** Use the scenarios for CS-073, CS-074, CS-123, CS-125, and CS-127.

### Input controls and field HUD evidence

- Run `python -B build/temporary/client-build/client-audit-fixes/Extract-InputAndHudProbe.py`
  and `build/temporary/client-build/client-audit-fixes/Build-InputAndHudProbe.cmd`.
  The adapted audit probe passed 23 production-excerpt checks. It uses
  simulated IME, controls, and tooltip mask updates. See `batch12-probe.log`.
- From `SOURCE/SERVER/`, run
  `go test ./internal/game -run 'Test(ApplyStatusConsumesPointAndDoesNotCompound|StatusPointsAreFixedByLevelAndSpentStats)$' -count=1`.
  Both stat-point tests passed.
- Both Release Win32 `-NoDeploy` gates passed. Each ran 3,199,998 architecture
  checks, 295 socket checks, and 148 crash checks. The native WARP tests passed
  with 147 field comparisons against Iris Xe DX9 HAL.
  See `batch12-dx9.log` and `batch12-native.log`. Executable SHA-256 values are
  `AEEDC3B904045D74EB060C0A6F946F8D7D86F73E0C26DF8CD45D2AD14747B9B7` (DX9)
  and `7915491BFE561E65AF785438DA514C834687F4337981748A73EA34AF7277D2CB` (DX11).
- **CLIENT-TESTED pending.** Use the scenarios for CS-069, CS-070, CS-071,
  CS-072, CS-075, and CS-077.

### Audio and render resource evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch13/Build-Probes.ps1`
  to reuse the audit's production-excerpt probes. Audio passed 19 checks.
  Mesh passed 23 focused and 155 resource checks. The mip probe passed five
  focused and 48 interface texture checks. See the three `*-probe.log` files.
  `fxc /dumpbin` found `dp3` at the only `c1` use in each of eight skin shaders.
  See `skin-shader-c1.log`.
- The historical builds used separate DX9 and DX11 targets. Both
  Release Win32 gates passed 3,200,000 architecture checks, 295 socket checks,
  and 148 crash checks. The native WARP renderer and 147 field comparisons
  against Iris Xe DX9 HAL passed. See `batch13/dx9-final.log` and
  `batch13/dx11-final.log` under `build/temporary/client-build/client-audit-fixes/`.
  Executable SHA-256 values are
  `DCA7981FF755EB94FABF66760C1EE3F5ED0BCE608E601D5E6627BCA5501F8013` (DX9)
  and `2ABF39286F1686A485D38157A475E3AB6B6C267761BCE22F9880B090108AA561` (DX11).
- **CLIENT-TESTED pending.** Use the individual rows for effect mip selection,
  audio recovery and startup, mesh recovery and bounds, attachments, and the DX9
  missing-geometry case.

### Animation, weather, and spell effect evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch14/Build-Probes.ps1`.
  The production probes passed 22 pose, three weather, and 33 effect checks.
  `-Probe effects` passed after the final change to the dust listener check.
- The historical builds used separate DX9 and DX11 targets. Both passed the asset,
  architecture (3,200,002 checks), socket (295), and crash reporter (148) gates.
  The DX11 renderer suite and 147 field comparisons passed on WARP against
  Iris Xe DX9 HAL. See `dx9-final.log` and `dx11-final.log` in the batch directory.
  Executable SHA-256 values are
  `73051A21D6A14C6877EED04AD4062AAE7BC58E47CCCB0C00C28CDCD081F83DA4` (DX9)
  and `547EF81B7C007732A04EC6E13BA72BFA12A050D034CD963B9257958D983A59F4` (DX11).
- **CLIENT-TESTED pending.** See CS-086, CS-090 through CS-093, and CS-095 through
  CS-100 for the animation, view edges, weather, and spell scenarios.

### Camera, sky, UI, and diagnostics evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch15/Build-Probes.ps1`.
  The production probes passed 15 camera and sky, four emitter, ten diagnostics
  and floating number, and 13 legend checks. See the `*-probe.log` files.
- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch15/Test-PairedInstall.ps1`.
  Eight isolated install checks passed. The fixture invokes the production
  install function against temporary files under the batch directory.
- The historical builds used separate DX9 and DX11 targets. Both gates passed
  the asset, architecture (3,200,004 checks), socket (295), and crash
  capture (151) suites. DX11 passed its WARP renderer suite and 147 field
  comparisons against Iris Xe DX9 HAL. See the two `*-final.log` files.
  Executable SHA-256 values are
  `99B144959600A1C2555B609C342F1AA94DE9B4E32DA7647AFC13643EAB201408` (DX9)
  and `C6D4F6D628330A2252FA06BFFB704850704F5BDB0FF92E2487A30F266C20A2AC` (DX11).
- **CLIENT-TESTED pending.** Use the visual scenarios in CS-101 through CS-103,
  CS-105, CS-108, and CS-110. The paired installer needs separate authorization.

### Device recovery and scene lifecycle evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch16/Build-Probes.ps1`.
  The production excerpts passed 18 scene, four owner and title, and seven
  DirectShow graph checks. The weather fixture uses the shipped terrain pair
  and models failed, fresh, and cached prefetch. The camera reads `SelCamAction.bin`.
- From `wydgo748`, run `go test ./internal/wire ./internal/game -run 'Test(Channel(Migration|Transfer|Ticket)|DurableChannelTicket)' -count=1 -v`.
  The Go wire and game tests passed, including a transfer between two processes
  with isolated PostgreSQL. The C++ probe exercises the client timer separately.
- The historical builds used separate DX9 and DX11 targets. Both builds passed the asset,
  architecture (3,200,010 checks), socket (295), and crash capture (151) suites.
  The native gate passed `D3D11RenderTests` on WARP and the automated field fixture
  against Iris Xe DX9 HAL. See `batch16/dx9-final.log` and `batch16/dx11-final.log`
  under `build/temporary/client-build/client-audit-fixes/`. Executable SHA-256 values are
  `C13B6B3E77E7CAA1229FE78C134A5787B248E52AAC44C3C8384E97C83FA7659B` (DX9)
  and `1EC08D144C0FA053DE5AFED47CD4F8CB056AE611DD9803947788B619BBFEE083` (DX11).
- **CLIENT-TESTED pending.** Use the scenarios in the rows for this batch.

### Water and floating scenery evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch17/Build-Probe.ps1`.
  The production excerpts passed 38 DX9 and nine native DX11 checks. The probe
  uses the shipped Azran grid and server menu records. DX9 failures use fake buffers.
  Wave sampling covers float-before-sea traversal and a failed animation upload.
- The historical builds used separate DX9 and DX11 targets. Both builds passed the asset, architecture
  (3,200,010 checks), socket (295), and crash capture (151) checks.
  The native gate passed the WARP renderer suite and all 147 field comparisons
  against Iris Xe DX9 HAL. See `batch17/dx9-final.log` and `batch17/dx11-final.log`
  under `build/temporary/client-build/client-audit-fixes/`. Executable SHA-256 values are
  `B14534034A802D9B933C8BF69221548CABBE83613A265C11EC34DEB879F8C16A` (DX9)
  and `6B5606CD1700C05753BAD444C7E846AAA143C1AFD411A9F7EDF1B4BF8A5B34BA` (DX11).
- **CLIENT-TESTED pending.** Use the scenarios in CS-019, CS-021, and CS-022.

### Scene lights and combat effect evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch18/Build-Probes.ps1`.
  The updated audit probes passed 20 effects checks, eight light checks on
  Iris Xe DX9 HAL, and seven native frame-input checks. The light probe reads
  both stock `Field0816.dat` lights and covers overflow, culling, and retirement.
  DX9 reserves two directional lights within the device's active-light limit.
  See [SetLight](https://learn.microsoft.com/en-us/windows/win32/api/d3d9/nf-d3d9-idirect3ddevice9-setlight).
- The historical builds used separate DX9 and DX11 targets. Both gates passed the asset,
  architecture (3,200,012 checks), socket (295), and crash capture (151) checks.
  The native gate passed the WARP renderer suite and 147 field comparisons
  against Iris Xe DX9 HAL. See `batch18/dx9-final.log` and `batch18/dx11-final.log`
  under `build/temporary/client-build/client-audit-fixes/`. Executable SHA-256 values are
  `854EF811FF35929F04EA05AED58BAD76BABB97BBF6022AD5E7D7D33FD9A5990C` (DX9)
  and `CDD582847ED3D48C24FD8AE637779F128A91BBA9FCD31EEFE83F373C35D2039C` (DX11).
- **CLIENT-TESTED pending.** See CS-020, CS-037 through CS-040, CS-042, and CS-046.

### Scenery animation and actor mesh evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch19/Build-Probes.ps1`.
  The updated audit probes passed 41 production excerpt checks and 471 existing
  ground-item checks. Before correction, 26 excerpt checks failed. See
  `probe-before.log` and `probe-after.log` in the same directory.
- From `SOURCE/SERVER/`, run `go test ./internal/game -run 'Test(GroundItemCreatePacketProjectsClientGateState|GatePersistenceControlsTerrainTransition|OpenGateStateReachesLateViewer|ColosseumGatesAndFirstWaveShareMinuteSixTick|SephiraCannonAndThornWallLifecycle|GuardianCannonHitsAuthorizedPlayerAndRequiresMapCannon|Client748InitItemsSpawnWithReservedCannonIDs)$' -count=1 -v`.
  All seven tests passed. See `server-contracts.log` in the batch directory.
  Server collision and shot authorization continue to use their existing contracts.
- The historical builds used separate DX9 and DX11 targets. Both gates passed. See `dx9.log`
  and `dx11.log` in the batch directory. Executable SHA-256 values are
  `B8879B01A17B3D52FDC7BEAB1F877B87C54E5A2B266F4797506F0D50DF147719` (DX9)
  and `A5C1814516FE348B2E8F479E2850E75839F6BCF8020F24EA067AADC84679EAA0` (DX11).
- **CLIENT-TESTED pending.** See CS-045 and CS-050 through CS-053.

### Mount projection and monster scale evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch20/Build-Probes.ps1`.
  The updated audit probe passed 18 mount and scale checks and 65,540 existing
  refinement checks. See `mounts.log` in the batch directory. The November 26
  reconciliation A15-11 covers restore of the mount flag and visual identity.
- Run `go test ./internal/game ./internal/wire -run 'Test(AirMove|EncodeClientScorePreservesCanonicalUint32Fields)' -count=1 -v` from `SOURCE/SERVER/`.
  Seven flight tests and the canonical score test passed. See `server-contracts.log`.
  Current source NPC templates have no five-digit CON. Commit `de87cd87`
  replaced Basilisk's historical word value 64736 with CON 1. See the
  [canonical score contract](SCORE.md#authority).
- The historical builds used separate DX9 and DX11 targets. Both gates passed. See `dx9.log`
  and `dx11.log` in the batch directory. Executable SHA-256 values are
  `FB7FA0BB556693C9E61616C5C1A7658144E56101DB5EF5418FC7968B122640A3` (DX9)
  and `D5BFC8CDF721C1F5F31793224CC54DDB07D73366DBD5ED26FE36A6C4BCC3037C` (DX11).
- **CLIENT-TESTED pending.** See CS-047 through CS-049.

### Keyboard emotes and cyclic return evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch21/Build-Probes.ps1`.
  The production input and cyclic return excerpts passed 25 checks. The 21-check
  baseline had 18 failures before correction. See `probe-before.log` and
  `probe-after.log`. See [WM_CHAR](https://learn.microsoft.com/en-us/windows/win32/inputdev/wm-char)
  for the character event scan code.
- From `SOURCE/SERVER/`, run `go test ./internal/game -run 'Test(Motion|ActionTarget748|RejectedMovementStopsPendingRouteAndCorrectsOwner)' -count=1 -v`.
  All six tests passed. See `server-contracts.log` and the
  [emote contract](client/port-748.md#motionemote-0x36a).
- The historical builds used separate DX9 and DX11 targets. Both gates passed. See `dx9.log`
  and `dx11.log` in the batch directory. Executable SHA-256 values are
  `D2909001E7C61FDA7C7330DEF3C38814E8DBFA14CF4E742BD8B9DBCF135C1B00` (DX9)
  and `F8CCE792DC78CF3129EB980FB47CD9A576C87843D3D24380CBF406E013F5CF2E` (DX11).
- **CLIENT-TESTED pending.** See CS-025 through CS-027.

### Resource loading and field prompt evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch22/Build-Probes.ps1`.
  The resource and modal probes passed 21 checks. The 20-check baseline had
  12 failures. See `probe-before.log` and `probe-after.log` in the batch directory.
- From `SOURCE/SERVER/`, run `go test ./internal/game -run 'Test(PlayerTradeRollbackCancelsBothSides|CriticalTradeCertifiedRejectionClosesOffersAndKeepsBothOnline|ParseAutoTradeUsesAuthoritativeCargo|AutoTradeToggleClosesTheRegisteredShop)$' -count=1 -v`.
  All four tests passed. See `server-contracts.log` in the batch directory.
- The historical builds used separate DX9 and DX11 targets. Both gates passed. See `dx9.log`
  and `dx11.log` in the batch directory. Executable SHA-256 values are
  `D66156FCB83FE52B098B23D107FB541B7E5069A71DA94CAE5A4EE607A102D0A5` (DX9)
  and `EDE11055A3F94EC76BEDEE15746D68C412E011941710BFECA5A12A0F0D8C945A` (DX11).
- **CLIENT-TESTED pending.** See CS-016, CS-060, CS-129, and CS-130.

### Ground pickup, tooltip color, and cursor evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch23/Build-Probes.ps1`.
  All 13 checks passed. The 11-check baseline had seven failures. See
  `probe-before.log` and `probe-after.log` in the batch directory.
- From `SOURCE/SERVER/`, run `go test ./internal/game -run 'Test(GroundCurrencyPickupCommitsOrRollsBack|GroundPickupRejectsFullInventoryWithoutMutation|CriticalGroundPickupDetachedCommitAndSharedReservation)$' -count=1`.
  All three passed with and without `-race`. See `server-contracts.log`
  and `server-race.log` in the batch directory.
- The historical builds used separate DX9 and DX11 targets. Both gates passed. See `dx9.log`
  and `dx11.log` in the batch directory. Executable SHA-256 values are
  `8F811EDFED2D578838D6C3B79B34CB7877F4EE15951F575A6904A7B9E9A35CE4` (DX9)
  and `41262CA9C32E98C8BADFD42DD4B3D09C94D3C4DC53A33050BA91278367EB912B` (DX11).
- **CLIENT-TESTED pending.** See CS-036, CS-058, and CS-067.

### Celestial experience and mastery evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch24/Build-Probes.ps1`.
  The production mastery handler passed ten checks. The baseline failed four.
  See `probe-before.log` and `probe-after.log` in the batch directory.
- From `SOURCE/SERVER/`, run `go test ./internal/game -run 'Test(NativeAuditCelestialExperienceThresholds|CelestialProgressionLocksAndExperienceCurve|CelestialSkillAndMasteryBudgets|MasteryCapFollowsEighthAndSecondarySkills|SecondaryMasteryCapAffectsOnlyItsBranch)$' -count=1 -v`.
  All five passed. The baseline contract check found a size mismatch and two
  mismatched milestones. See `server-contracts.log` in the batch directory.
- The historical builds used separate DX9 and DX11 targets. Both gates passed. See `dx9.log`
  and `dx11.log` in the batch directory. The first DX9 attempt shared the
  architecture test build with DX11 and failed on a locked log. The retry
  passed after the shared build finished. Executable SHA-256 values are
  `063116B7B7E3548DBD9FC11BA554226DAC6F2C7A5A1AB1E5EA8E2C463A3637E5` (DX9)
  and `BDAC3248AEBE2905D9C42F341E2D846545E73A70BE260699B07AFEEF03B10812` (DX11).
- **CLIENT-TESTED pending.** See CS-122 and CS-128.

### Nell keyboard and Kingdom War portal evidence

- Run `node --test SOURCE/CLIENT/TMProject748/tests/PremiumNellPageTests.mjs`.
  All 11 tests passed. The baseline failed the new focus regression. See
  `nell-before.log` and `nell-after.log` in `build/temporary/client-build/client-audit-fixes/batch25/`.
- Run `python -B tools/client-assets/test_client_locales.py ClientLocalesTests.test_ui_string_indices_preserve_current_contract`.
  The UI row, size, EN fallback file, and canonical digest checks passed. See
  `locales.log` in the batch directory. The architecture gate also loaded
  row 343 with the production loader and exercised English fallback.
- The historical builds used separate DX9 and DX11 targets. Both gates passed. See `dx9.log`
  and `dx11.log` in the batch directory. Executable SHA-256 values are
  `C3ED57F12B63E7781AF793FA303E9911B31A236EB2DB98A3078CC8672F49A564` (DX9)
  and `FD5B88837F4502C7F844F8CFCB81E671B0590F64C93C4B342AAD0C3F152FD0FB` (DX11).
  Both executables contain the exact updated `PremiumNell.html` resource.
- **CLIENT-TESTED pending.** See CS-113 and CS-119.

### Spirit's Seal and Nightmare tooltip evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch26/Build-Probe.ps1`.
  The extracted production hover, reply, and display paths passed all 17
  checks. See `probe.log` in the batch directory.
- From `SOURCE/SERVER/`, run `go test ./internal/game ./internal/wire -run 'Test(CapsuleInfo|CelestialCapsule|UseCelestialCapsule|NightmareTimeMessage)' -count=1 -v`.
  Eight tests passed, including capsule ownership and all response offsets.
  The skill zero regression failed for both learned cases with the previous
  projection. See `server-before.log` and `server-contracts.log`.
  The full `go test ./internal/wire -count=1` run also passed.
- The historical builds used separate DX9 and DX11 targets. Both builds and their gates passed.
  See `dx9.log` and `dx11.log` in the batch directory. Executable SHA-256 values are
  `6FE55D4376B7CB7FE25FD655950C55E8681073CF300AA319BF870089E85FA674` (DX9)
  and `D608CC0242EFD6B6870BDF63BD0D2681816F193B9B011EBF4D45FD82567C8AB3` (DX11).
- **CLIENT-TESTED pending.** See CS-064 through CS-066.

### Visible guild mark evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch27/Build-Probe.ps1`.
  All 16 production excerpt checks passed. See `probe.log` in that directory.
  The probe uses controlled time and mock texture loading. The architecture
  gate checks every affected label route and the four-worker limit.
- The historical builds used separate DX9 and DX11 targets. Both builds and their gates passed.
  See `dx9.log` and `dx11.log` in the batch directory. Executable SHA-256 values are
  `F53CFED8F45A71F02CD74B892D3DB142F6AC5DEABDFEE2C3377B57BB45169842` (DX9)
  and `BA67D0AED559CE2EA8BE668C0D516035DF976051F993EB048323B6E4B362965E` (DX11).
- **CLIENT-TESTED pending.** See CS-118.

### Frame brightness evidence

- The historical builds used separate DX9 and DX11 targets. Both builds and their gates passed.
  See `build/temporary/client-build/client-audit-fixes/batch28/dx9.log` and `dx11.log` in the same directory.
- The historical field comparison recorded the hardware frames under `batch28/hardware-frames/`.
  This run and the WARP gate used the DX9 HAL. They checked every pixel at
  five brightness levels, including clipped RGB, intact alpha, and coverage
  beyond the scene viewport. See `hardware.log` in the batch directory.
- Release executable SHA-256 values are `E757BA2B7113400CF2E24B325727DCE9B39646A9BBF4BC041E40E61AAD7322E8` (DX9)
  and `7D5F9B32B29954D572E6C558C5D24D9C252B82D757136DF789C5D3048AE598EF` (DX11).
- **CLIENT-TESTED pending.** See CS-006.

### Composition and Gamble response evidence

- Run `pwsh -NoProfile -File build/temporary/client-build/client-audit-fixes/batch29/Build-Probe.ps1`.
  The Win32 probe compiled the production submit, timeout, and receive paths.
  All 17 checks passed. The probe SHA-256 is
  `018F558DABBB90C627044448395609447940891555D32B9A190C50D458276342`.
- From `SOURCE/SERVER/`, run `go test -race ./internal/game ./internal/wire -run 'Test.*(Gamble|Compos|Craft|Tiny|Lindy|Aylin|Ehre|Odin|Agatha|FieldActionRejection)' -count=1`.
  Both packages passed. The fixtures verify packet bytes, rollback, pending
  duplicates, and PostgreSQL Gamble outcomes. See `go-race.log`.
  The full `go test ./...` and `go vet ./...` passed. See `go-final.log`
  and `go-vet.log` in the same directory.
- Run `go build -trimpath -o <output> ./cmd/server` from `SOURCE/SERVER/`.
  The local Windows executable under `build/client-audit-fixes/batch29/`
  has SHA-256 `709618BDB14EBE334B8B0F5D4CA630EE7DBD89DBBFDD35237B0A20F7833D3C5E`.
- The historical builds used separate DX9 and DX11 targets. The Architecture suite passed
  3,200,034 checks, including CP1252 locale loading and English fallback.
  The socket and crash tests passed 295 and 151 checks per target. The native
  gate also passed the WARP renderer and the DX9 HAL comparison on Iris Xe.
  See `native-dx11.log` and `dx9.log` in the same directory.
  Native executable and reporter SHA-256 values are
  `12D462A6787152D5C3A6AE6F975FDA9E654400112B3CA587CAA0626008A860C1` and
  `3B6B8C63C3076CC32BC64C6DEBD5FFFC053D79940582C23432DECEA858974AD6`.
  DX9 executable and reporter SHA-256 values are
  `DCB077FC8460D0547FF173C1946F39A3E8993A66C67AEF2806DDD5E99D9B61B0` and
  `D4048C65827468BDBD989EC6D467A88B3AE97726632DB894D42AC7DB575B04DF`.
- **CLIENT-TESTED pending.** See CS-124 and CS-131. The test fixtures use
  controlled replies. Validate each scenario with the coordinated server,
  both client targets, and the EN/PT notices during play.

## Closed reports

The owner confirmed BUG-001 through BUG-011 in the client on 2026-11-01.
This is owner-reported acceptance without a session log or capture.
Reopen the existing ID only for a new concrete reproduction.

| ID | Priority | Issue | Current status |
| --- | --- | --- | --- |
| BUG-001 | P2 | HIT/MISS feedback missing for the attacker | Closed: owner confirmed fixed in the client, 2026-11-01 |
| BUG-002 | P1 | Noatun gate closes unexpectedly and blocks return | Closed: owner confirmed fixed in the client, 2026-11-01 |
| BUG-003 | P1 | Hell Gate has no visible monsters after entry | Closed: owner confirmed fixed in the client, 2026-11-01 |
| BUG-004 | P2 | Blood Foema incoming damage reduction appears incorrect | Closed: owner confirmed current behavior is correct |
| BUG-005 | P2 | Blood Foema mana consumption/control appears inconsistent | Closed: owner confirmed current behavior is correct |
| BUG-006 | P2 | Divine Judgment deals damage without its visual effect | Closed: owner confirmed fixed in the client, 2026-11-01 |
| BUG-007 | P2 | Nightmare party entry and identification are not synchronized | Closed: owner confirmed fixed in the client, 2026-11-01 |
| BUG-008 | P1 | Nightmare reconnect loses party and encounter HUD state | Closed: owner confirmed fixed in the client, 2026-11-01 |
| BUG-009 | P1 | Magic Chamber monsters disappear or remain untargetable | Closed: owner confirmed fixed in the client, 2026-11-01 |
| BUG-010 | P2 | Magic Chamber entrance floor runes are missing | Closed: owner confirmed fixed in the client, 2026-11-01 |
| BUG-011 | P1 | Compounder and city guards attack players | Closed: owner confirmed fixed in the client, 2026-11-01 |

## November 7 correction evidence

Earlier delivery receipts cover [patch 48018](../.agents/research/release-748018.json),
[revision 101](../.agents/research/release-748101-20261108.json),
[the rejected visual check on revision 102](../.agents/research/release-748102-20261108.json),
and [the revision 103 follow-up](../.agents/research/release-748103-20261108.json).
The revision 103 owner approval applies to the installed local candidate.
Detailed scenario coverage and post-activation gameplay remain unrecorded in that receipt.

Historical static lead — BUG-018/019 (2026-11-03; superseded by the November 7 source correction below): `TMHuman` initializes `m_bParty` to zero
(`SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp:2576`). The observer
CreateMob path materializes a new human without resolving the party roster
(`SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneWorld.cpp:457-536`).
`OnPacketAddParty` sets `m_bParty` and creates
the minimap marker only when `GetHumanByID` already finds that human
(`SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSocial.cpp:286-291`).
Server view entry sends CreateMob, HP and
Stop (`SOURCE/SERVER/internal/game/visibility.go:193-201`); party roster entries use
separate 0x37D PartyMember packets (`SOURCE/SERVER/internal/game/party.go:182-197`).
If the roster arrives before the actor exists, its party flag and marker are
not reapplied when CreateMob later creates the actor. This can explain the
asymmetric view reported by the owner; the exact runtime sequence and native
7.48 behavior remain unverified.

Classification: `MODERNIZACAO_COMPATIVEL`. Existing wire formats and resource IDs remain intact.
Admission advances both source contracts from published revision 100 to candidate 101.
The candidate is not installed, published or active. No game was launched.

- BUG-016: indexed `SelCharScene2.bin` controls 5665/4626 share y=330. Separate their rows in the source initializer.
- BUG-017: `OnPgtPartyButton` silently discarded known party targets. The authoritative server already validates membership and supplies EN/PT text.
- BUG-018/019: retain the roster across actor removal. Reapply its confirmed membership and existing minimap color after `InitObject`.
- BUG-020: preserve the pre-dispatch hit, because confirmation can hide itself during the callback.
- BUG-021: `SReelPanel` exposed symbols at negative y and below row three. Clip texture and destination bounds together. Preserve the existing server payout system.
- BUG-022: owner-selected entry payments use native server scripts `13_350Quest__Gravekeeper.c` through `17_350Quest_Guard__.c` under `references/decompilacao server/dlls/TMSRV OFICIAL WYD BR ORIGINAL/DestinyServer-main/TMSRV2/run/Quest/`. Require and consume 4038/4039/4040/4041/4042 for Gravedigger/Gardener/Scout/Guard__/Envoy respectively. Other configured quest payments remain in force; do not invent tickets for free services.
- BUG-023: owner-selected Gold Angel rule extends the existing quantity contract. Server 7.59 `sub_507C60` confirms singleton powder handling, but its 120-unit cap and fairy eligibility differ. Keep this project's 255-unit stack contract and the owner's gold-only requirement; do not claim native 7.48 parity.

- BUG-024: use the existing `ground_gold` rule and `volatileGoldValue`; no coin denomination is inferred from its name.

Validation: client build with `-NoDeploy` and its test gates passed. Focused tests cover
paid-entry commit/rejection, gold-cap fallback, singleton powder grouping, stack residuals,
full inventories, detached ground-pickup commit/repetition, party, boss, global-drop and gamble flows.
The first full-suite run rejected missing MercZakum/MercCabuncle placements.
The owner confirmed these NPC removals were intentional. Update the population
check to validate retained positions and duplicate limits, without requiring removed services.
The final `go test ./...`, focused race checks, `go vet ./...`, and the server build passed.
The full-suite run used the configured isolated `WYD_TEST_POSTGRES_URL`.
Correction-only build SHA-256: `78E96DAADE29A8497FA51695BE7F476F6D5F79D1215901B6B23E01D130550C48`.
This dated build is superseded by the [drop-search candidate](protocol/drop-list.md#implementation-and-check-results), which includes these corrections.
Task logs are in ignored `build/bugs-016-024-*.log` and `build/temporary/client-build/bugs-016-024-build.log`.

Owner acceptance: check EN/PT creation and bet labels, reciprocal party view reentry,
join/leave and relogin, minimap marker removal, skill confirmation without movement,
slot outcomes against credited gold, all five paid entries, Gold Angel collection,
and direct coin drops with an empty or full inventory.

## Level-quest entry and rewards (2026-11-21)

- `MODERNIZACAO_COMPATIVEL`. The HUD displays `Score.Level + 1`. The corrected
  Elf minimum stores 320, matching displayed level 321 and the reward rule.
  Hydra accepts displayed levels 266–320. The EN/PT quest guides agree.
- The payment check gave the correct reason, but the NPC's level notice
  replaced it. Allow a missing-item message for all five paid entrances.
  Hydra names Scout's Mana (4041) in EN and Mana do Batedor in PT.
- `MODERNIZACAO_COMPATIVEL`. Quest drops 4117–4121 can lack `EF_AMOUNT`.
  Group single units and existing stacks with an active equipped Gold Angel.
  Preserve quantity limits and compatibility checks. Consume one unit per use.

Validation: the full Go suite, focused race checks, vet, and diff checks passed.
The tests use NPC and drop data, decode the EN/PT notices, and cover payment
and reward persistence. In-game acceptance is pending.

## Disconnect and performance audit — 2026-10-31

This section reviews the owner's D1–D5, D8–D11, P1–P4/P6–P8 and P10 reports
against the working tree at HEAD `e0ae4abc`, including pending persistence changes. Keep
these report IDs distinct from the gameplay BUG IDs above. These are failure
mechanisms and capacity limits, not a ranking of measured production causes.
This audit did not inspect the VPS or change product code, settings or services.
The reported transient connection timeout is not attributed to these findings.

Execution order, dependencies and per-item acceptance are in the
[server correction plan](server/server-correction-plan.md). This register remains the status queue.

### Accepted correction backlog

P1 means availability or retained-session risk; P2 means latency, capacity or
recovery work. These priorities do not certify occurrence in production.

| Report ID | Priority | Verified finding | Pending correction |
| --- | --- | --- | --- |
| D1 | P1 | A certified autosave rejection closes the participant and retains the account fence | Closed (owner-confirmed 2026-11-01): active since R1 (release 20261101T050356Z) with automated retry, duplicate, concurrency, disconnect and unknown-COMMIT tests; no rejection in VPS play or in the simulation of 600 players in two channel processes (build/w9-load-20261101/); owner approved |
| D2 | P1 | Pre-COMMIT timeout cleanup uses the expired operation context and can report an unknown outcome | Closed (owner-confirmed 2026-11-01): active since R1 with exact XID reconciliation and the closed-connection fix (hotfix 20261101T064639Z); real-TCP COMMIT loss before, during and after COMMIT and a crash under load passed on local PostgreSQL; 0 indeterminate writes in VPS play and simulation; owner approved |
| D3 | P1 | The default 256-packet output queue closes on overflow without a cause-specific diagnostic | Closed (owner-confirmed 2026-11-01): active since R1 (W0 causes, W3 batching, byte bound, deferred scene); real TCP accepted on local slow links (0 server closes, peak 77/256) and VPS play over a 250 ms link (peak 0–1/256); the 600-player simulation peaked at 195/256 with no overflow close |
| D4 | P2 | A blackholed socket can retain account ownership until transport detection and actor cleanup finish | Closed (owner-confirmed 2026-11-01): active since R1 (keepalive, TCP_USER_TIMEOUT, bounded wait for a settling owner); loopback blackhole and VPS Linux 6.8 kernel tests passed; owner approved |
| D5 | P1 | Handler panic leaves one World in maintenance while readiness can stay 200; tick panic can terminate the shared process | Closed (owner-confirmed 2026-11-01): tick recovery and readiness active since R1 (W5); channel processes active since R5 (release 20261101T165857Z); on the VPS, killing channel 2 left channel 1 on the same process and admitting new logins, and systemd restarted channel 2 |
| D8 | P1 | The configured critical-write deadline also bounds account reads; initial authentication storage errors use the invalid-credentials panel | Closed (owner-confirmed 2026-11-01): active since R1; simulation of 600 players in two channel processes (build/w9-load-20261101/) with 8 database connections per process: critical write p99 at most 25 ms, oldest pending write at most 17 ms, no admission rejection |
| D9 | P2 | Four shared authentication slots reject excess concurrent logins; password hashing competes for process CPU | Closed (owner-confirmed 2026-11-01): active since R1; simulation of 600 players in two channel processes (build/w9-load-20261101/): 600 logins in 60 s waited at most 1 ms for a password-hash slot, 0 busy refusals |
| D10 | P2 | The tracked game unit requires the PostgreSQL instance; explicit database stop/restart propagates to the game | Closed (owner-confirmed 2026-11-01): active since R1 (`Wants=` unit, restart limit, store recovery from W5); owner approved |
| D11 | P2 | Terminal player saves are sequential across the shared actor, within one 20-second process shutdown budget | Closed (owner-confirmed 2026-11-01): active since R1 (bounded final-save workers); 300 populated accounts drain in 191 ms in the W5 simulation; VPS shutdowns drained without failure |
| P1 | P2 | Both channels share one serialized gameplay actor | Closed (owner-confirmed 2026-11-01): each channel runs its own actor in its own process since R5 (release 20261101T165857Z); the 600-player simulation of two processes kept loop lag p99 at most 10 ms per channel |
| P2 | P2 | Autosave submits a full account snapshot and fences that account during persistence settlement | Closed (owner-confirmed 2026-11-01): active since R1 (W7); simulation of 600 players in two channel processes (build/w9-load-20261101/): 26,838 critical commits with p99 at most 25 ms and 25,137 unchanged autosaves skipped without SQL |
| P3 | P2 | The final login account reload and character-state entry read run on the shared gameplay actor | Closed (owner-confirmed 2026-11-01): active since R1 (W2); simulation of 600 players in two channel processes (build/w9-load-20261101/): 600 entry reloads off the actor with loop lag p99 at most 10 ms; owner approved |
| P6 metrics | P2 | Staff metrics omit pool statistics and detailed critical-write state; transport closes lack cause counters | Closed (owner-confirmed 2026-11-01): active since R1 (W0) in the staff Runtime metrics; transport close causes, pool and critical-write state observed in the simulation; owner approved |
| P7 / P4 | P2 | Mob activation repeats expensive target and runtime checks before exact distance rejection on movement | Closed (owner-confirmed 2026-11-01): active since R1 (W6); simulation of 600 players in two channel processes (build/w9-load-20261101/) at 300 players per channel: loop lag p99 at most 10 ms (max 33 ms), tick p99 at most 50 ms |
| P8 | P2 | Several routine PvP, missed-attack and pickup logs bypass gameplay summary mode on the actor | Closed (owner-confirmed 2026-11-01): active since release 20261101T050356Z; VPS play on 2026-11-01 logged one GAMEPLAY summary per minute (skills, kills, drops) and no per-event line |
| P10 | P2 | Guild and instance snapshots each use a singleton row and shared reservation; an instance reservation skips instance lifecycle work | Closed (owner-confirmed 2026-11-01): W8 active in R4 (release 20261101T145133Z); per-runtime and per-guild rows proven by PostgreSQL tests; 0 skipped instance ticks in the simulation of 600 players in two channel processes (build/w9-load-20261101/) |

## Historical diagnosis and correction evidence

The following sections preserve the diagnosis and implementation sequence. Pending, open and source-only statements apply to their recorded dates. The status tables above contain the later owner-confirmed decisions.

### Evidence and acceptance boundaries

**D1 — certified autosave rejection.**
[queueAccountAutoSave](../SOURCE/SERVER/internal/game/critical_persistence_autosave.go)
uses `submitCriticalWrite` without a rejection callback. The
[owner](../SOURCE/SERVER/internal/game/critical_persistence_owner.go) therefore
retains even an adapter-certified rejection, and production containment closes
the affected session. An audit overlay reproduced
`sessionClosed=true accountFenced=true quarantined=1`.

Accounts rotate across six 500 ms buckets, giving a nominal three-second
per-account cadence. The next eligible bucket can retry a fresh snapshot;
the next global slice need not contain that account. Do not simply ignore all
errors: settle only certified rejection with current bindings, preserve live
state, and retain uncertain outcomes. Acceptance must cover fresh-state retry,
duplicate completions, concurrent commands, disconnect and unknown COMMIT.

**D2 — deadline and outcome classification.**
[certifiedTransactionAttempt](../SOURCE/SERVER/internal/store/postgres_critical_transaction.go)
passes the same context to the callback, rollback and deferred cleanup. The
overlay reproduced `rollback outcome unknown: context deadline exceeded`,
with zero COMMIT calls and both rollback attempts using an expired context.
The configured 500 ms is the total operation budget, not a guaranteed time
spent in PostgreSQL or proof that COMMIT was attempted.

Use a separate bounded cleanup context. Prove that a pre-COMMIT callback cannot
commit independently or publish external effects before certifying rejection;
dispose of an unusable connection. A transport error during COMMIT requires a
different recovery path. PostgreSQL's
[pg_xact_status(xid8)](https://www.postgresql.org/docs/18/functions-info.html#FUNCTIONS-PG-SNAPSHOT)
can help reconcile a known transaction, but needs the correct top-level XID
for the exact attempt. It may return `in progress` or `NULL`; neither permits
unlock. A confirmed result still needs identity checks, durable-state reload
and coordinated account/shared-object cleanup before releasing fences.
Test real connection loss before, during and after COMMIT, late results,
repetition, crash/restart and later writes. The audit deadline probe uses a
context-aware test transaction; it is not PostgreSQL fault-injection evidence.

**D3 — output pressure and diagnostics.**
[Session.Send and writeLoop](../SOURCE/SERVER/internal/net/session.go) close on queue
overflow, write error, short write or deadline-setup failure. These branches
do not log the initiating cause; the reader may subsequently log closure.
The default queue size comes from
[listener.go](../SOURCE/SERVER/internal/net/listener.go), with 256 also selected in
the tracked deployment configuration. The overlay filled 256 slots and
confirmed closure on packet 257.

The expansion's arrival probe was rerun with the current map and generators:
50, 100 and 200 nearby synthetic players produced 220, 370 and 670 packets
for the arriving session. The probe uses a 65,536-packet queue without a TCP
writer. These counts confirm an oversized burst, not the queue depth with a
concurrent writer or a guaranteed disconnection threshold. Spawn randomness
also changes the counts slightly. Ranking this as the main production cause
still requires close-cause telemetry and real network load evidence.

The [October 26 investigation](../.agents/research/release-history.md#individual-disconnect-investigation--2026-10-26-channel-2-teleport)
already reproduced overflow during a 664-packet visibility transition with a
healthy loopback reader. Its historical population is not the current world.
War, Hell Gate and slow-link triggers remain plausible scenarios to test,
not separately reproduced causes. The writer calls `Conn.Write` per packet;
an exact syscall count has not been measured. Increasing capacity alone is
not a validated remedy. Acceptance must retain packet order and complete
entity create/update/removal, including large teleports and slow receivers.

**D4 — delayed dead-peer detection.** Authenticated reads have no idle
deadline. Go enables TCP keepalive by default, and the writer has a ten-second
write deadline; neither proves immediate detection while small writes still
fit the kernel buffer. No explicit `TCP_USER_TIMEOUT` is configured. Linux
[TCP documentation](https://man7.org/linux/man-pages/man7/tcp.7.html)
describes this option's bound for unacknowledged or unsent data. Exact detection
time and the VPS TCP settings were not measured in this audit.

[claimAccountSession](../SOURCE/SERVER/internal/game/handlers.go) retains account
ownership until actor disconnect cleanup; an existing test requires this even
when `Session.IsClosed()` is true. Network client-slot pruning is separate
from account ownership. Do not replace an existing session merely because a
new socket requests login. Any takeover must authenticate first, fence the old
owner, settle persistence/trade/instance cleanup and reject uncertain outcomes.
Test abrupt loss, network blackholes, slow legitimate links and repeated login.

**D5 — panic and readiness.**
[safeHandle](../SOURCE/SERVER/internal/game/world.go) recovers command-handler panic,
poisons online accounts in that World and sets `shuttingDown`. The process
stays alive, so `Restart=on-failure` does not act. The
[readiness callback](../SOURCE/SERVER/cmd/server/web_admin.go) only checks database
ping; it can therefore report success while gameplay admission is closed.
`ChannelCluster.run` calls `tick` without a panic recovery boundary, so an
unhandled tick panic terminates the process that hosts both channels.
The existing handler-panic test passed in the focused race run; tick process
termination is statically verified, not reproduced by crashing a live service.
Acceptance must check both channels, actor heartbeat, readiness failure,
partial-state suppression and the selected recovery policy. Do not resume a
partially mutated actor simply by recovering the panic.

**P1–P3 — actor and persistence latency.**
[ChannelCluster.run](../SOURCE/SERVER/internal/game/channel_cluster.go) serializes
both channels' command batches and ticks. Networking, authentication, HTTP,
persistence workers and Go runtime work can use other threads; saying the
whole server uses one core is inaccurate. `CPUQuota=150%` is a process CPU
ceiling, not a way to parallelize this actor. Shared account/guild ownership
must remain valid under any proposed channel split.

Autosave clones the account and character-state snapshot before worker
persistence. Reserved player commands wait until actor acknowledgement.
[PostgreSQL persistence](../SOURCE/SERVER/internal/store/postgres.go) writes account
JSON, character/name projections and an incremental item ledger. It does not
rewrite every unchanged item. The claimed 20–30 sequential SQL statements and
periodic visible stutters were not measured here; query count depends on
character count, changed items and projection state. Acceptance needs SQL
counts and command-latency percentiles with realistic populated accounts.

Initial account loading and password verification already run in an
authentication goroutine. P3 concerns the later `onLoginResult` account reload
after session reservation and
[loadCharStateInto](../SOURCE/SERVER/internal/game/charstate.go) during character
entry. These synchronous reads block the shared actor. Worker conversion must
preserve the fresh reload that prevents stale authentication snapshots from
restoring pre-trade items or gold.

### Expansion review and acceptance boundaries

**D8 — read deadline and login error mapping.**
[main.go](../SOURCE/SERVER/cmd/server/main.go) passes the critical timeout into the
whole PostgreSQL store. The tracked defaults select 500 ms and eight pool
connections. [LoadAccount](../SOURCE/SERVER/internal/store/postgres.go) uses that
same context for account reads, including pool acquisition and queries.
This is not a separate 500 ms allowance for each query. Four persistence
workers and four authentication slots can contend with other store users;
eight connections alone do not prove exhaustion.

An injected `context deadline exceeded` in the initial authentication result
reproduced the invalid-credentials panel. A later account reload and sanction
check already have different failure panels. Acceptance must cover each phase,
pool wait, database delay, retry and fresh-state admission. Pool increases and
longer read deadlines require measurements, not fixed untested values.

**D9 — authentication admission and CPU.**
[password.go](../SOURCE/SERVER/internal/account/password.go) creates hashes with
600,000 PBKDF2-SHA256 iterations. Verification uses the stored iteration count.
Unknown valid account names also run a hash to reduce account enumeration.
[onLogin](../SOURCE/SERVER/internal/game/handlers.go) rejects excess work when its
four shared slots are occupied; authentication already runs outside the actor.
The slots also cover account reads and sanction checks, not only hashing.
A local verification benchmark reproduced 132.8–133.5 ms per hash across three
runs. This is local elapsed time, not VPS throughput or a measured attack cost.

[Operational limits](../SOURCE/SERVER/internal/game/operational.go) already enforce
30 attempts per IP/minute and ten per account/minute with bounded key storage.
A burst can receive the busy panel; its production duration and CPU impact
remain unmeasured. Distributed attempts remain a capacity risk, not a proven
production attack. The report's ten-IP saturation claim is not established:
at 133 ms/hash, 300 attempts/minute consume about 0.67 CPU core on average,
before other work. Do not weaken password hashing or add unbounded queues.

**D10 — database service dependency.**
The tracked [unit](../tools/deployment/vps/wyd-game.service) has both `After=`
and `Requires=postgresql@18-main.service`. Explicit database stop/restart
propagates to the game according to the
[systemd dependency contract](https://www.freedesktop.org/software/systemd/man/latest/systemd.unit.html#Requires=).
`Requires=` does not propagate every unexpected database exit as `BindsTo=`
would. This is a template finding, not a verified effective VPS configuration.
Changing the dependency requires tested persistence-outage handling; merely
keeping the process alive does not resolve D1 or D2.

**D11 — final-save throughput.**
[persistShutdownState](../SOURCE/SERVER/internal/game/shutdown.go) saves eligible
account/character pairs one at a time, after accepted critical writes settle.
The cluster shares a deadline, and the process exits after the configured
20-second shutdown wait fails. The service's 30-second stop limit does not
extend that application budget. Unsaved terminal state is possible if total
drain time exceeds it. No safe player count or maximum loss window was measured;
the three-second autosave cadence does not bound the age of the last successful
save. Preserve pending-write ordering and uncertain outcomes in any new drain.

**P7 / P4 — activation hot path and measurements.**
The supplied 600-mob same-cell benchmark reproduced 450.5 microseconds per
`updatePlayerSpatial` call, with zero allocations, on an i5-12500H. It measures
activation maintenance, not a full movement handler or a visibility full scan.
The load probe reproduced a 300-player movement average of 327.2 microseconds,
with tick p50 6.65 ms and p99 21.93 ms. Movement runs before the measured tick;
these tick percentiles exclude that movement time, database work and real TCP.

A separate CPU profile attributed 52.1% cumulative samples to
`hasNearbyPlayerInGameplaySpace` in the load probe. The supplied predicate-order
overlay reduced the 300-player movement average to 161.0 microseconds in a
separate run. However, the compact 600-mob benchmark rose to 498.9 microseconds;
the improvement is workload-dependent. These are nondeterministic spawn/map
runs, not identical-state timing guarantees or VPS measurements.

The overlay changes only the predicate order in
[spatial.go](../SOURCE/SERVER/internal/game/spatial.go). Existing spatial boundary
and target-selection tests passed. Preserve an explicit nil guard: the prototype
reads `p.X` before `validMobTargetAt`, which previously rejected nil entries.
Target score validation and runtime-index lookup also have observable failure
or cache-repair behavior. Further acceptance must cover dead/hidden targets,
expired affects, public/private runtimes and index invariants before adoption.

**P8 — synchronous routine logging.**
[handlers.go](../SOURCE/SERVER/internal/game/handlers.go) directly logs ordinary
PvP hits, misses and pickups; [skill_pvp.go](../SOURCE/SERVER/internal/game/skill_pvp.go)
also bypasses [gameplay summary mode](../SOURCE/SERVER/internal/game/gameplay_logging.go).
These standard logger writes occur on the actor. They can add output latency
and log volume even when gameplay logging is quiet. Actual stalls or lost VPS
logs were not measured. Journald can drop a service's excess messages under
its [rate-limit settings](https://www.freedesktop.org/software/systemd/man/latest/journald.conf.html#RateLimitIntervalSec=);
the effective limit also depends on overrides and available journal disk space.

**P10 — aggregate reservation scope.**
[PostgreSQL storage](../SOURCE/SERVER/internal/store/postgres.go) writes complete
JSON snapshots to singleton `guild_state` and `instance_state` rows.
The [shared coordinator](../SOURCE/SERVER/internal/game/critical_persistence.go)
admits one write per corresponding aggregate through actor acknowledgement.
`criticalInstanceReserved` gates `tickItemInstances` and party-return processing
in [World.tick](../SOURCE/SERVER/internal/game/world.go); competing aggregate writes
return busy. Other gameplay ticks continue. The reservation can span several
ticks, not necessarily one, and a failed aggregate fence can retain it.
Absolute deadlines can be checked when lifecycle processing resumes; skipped
processing does not imply every timer is extended. Test both channels and
unrelated rooms, slow writes, rejection, unknown outcomes and concurrent guild
or account settlement before splitting aggregates.

**P6 metrics — corrected scope.**
[ReadRuntime](../SOURCE/SERVER/internal/control/runtime.go) already supplies staff
with lag, tick, command queue, transaction duration and async-store counters.
Some critical counters also exist in expvar, including quarantine and deferred
commands. The missing work is pool statistics, detailed critical queue/outcome
and latency coverage, staff exposure, and cause-specific transport counters.
This audit does not independently certify the deployed panel or sampler.

### Claims awaiting evidence or rejected as stated

| Report ID | Review | Required next evidence |
| --- | --- | --- |
| P4 | The expansion supplied the missing benchmark; the local cost is now reproduced and tracked with P7. Ordinary movement already uses spatial edge deltas | Keep activation maintenance distinct from visibility refresh; measure full movement and teleport paths separately |
| P6 | Tracked deployment sets `MemoryMax=1200M`, `CPUQuota=150%` and `TasksMax=128`; no explicit `GOMEMLIMIT` is present in tracked configuration. Private environment/drop-ins may differ. No memory/thread exhaustion was demonstrated | Inspect effective VPS settings, peak RSS/Go memory, thread counts and load before choosing limits |
| P6 metrics | The claim that metrics are invisible without `debug_address` is false. The authenticated staff sampler uses `control.ReadRuntime`, atomic counters and `runtime/metrics` independently | Closed: active since R1 (W0) in the staff Runtime metrics; transport close causes, pool and critical-write state observed in the simulation; owner approved |

### Audit validation

`STATICALLY VERIFIED`: the paths above and tracked configuration; no new wire,
economy or gameplay rule. Existing unrelated dirty work was preserved.
`AUTOMATED TESTED`: focused `go test -race -count=1` passed in game, net and
store. Temporary overlays reproduced D1, D2 and D3; existing outcome/retry,
writer, closed-session and handler-panic cases passed. Probes and logs remain
under ignored `build/disconnect-report-audit-20261031/`; product source was
not edited. The report's full-suite, vet and 23-package claim was not rerun or
independently certified here. No real database fault injection, VPS setting
inspection or client execution was performed. Fixes remain pending.

The expansion's supplied arrival, load and spatial benchmark probes were rerun
with temporary overlays. Logs, CPU profile and review probes remain under
ignored `build/server-audit-review-20261031/`. The supplied report's full-suite,
vet and broad race claims remain external results; its named full-test logs
were not present in the supplied artifact directory. No disposable database,
network load run, vulnerability download or client heartbeat test was added.
Focused race tests passed in game and store, including the injected login
failure, shared context budget, admission limits, instance serialization,
shutdown deadline and spatial boundaries. Account and control had no tests
matching that focused selection; their passing command status adds no coverage.
The password benchmark ran separately without the race detector.

### W0 diagnostics — source, 2026-10-31

Classification: `MODERNIZACAO_COMPATIVEL`. Packets, client revision, gameplay
rules, persisted formats and the staff authentication contract are unchanged.
The [correction plan](server/server-correction-plan.md#w0--diagnostics-and-reproducible-acceptance)
defines the scope. Nothing was published, installed or restarted.

- Transport: each session records its first close cause once. Reader, writer,
  overflow, admission and explicit server closes share the record. The
  [operations guide](server/operations.md#diagnose-a-disconnect) lists causes.
  Output rates, queue fill at enqueue, queue wait and refusals are published.
- Persistence: the game store pool, critical queue state, oldest pending age,
  worker outcomes and admission refusals are published. Panic, containment,
  maintenance and shutdown closes use their own causes.
- Actor: each channel publishes heartbeat age and lag, tick, command and
  queue-age distributions. The staff endpoint and Overview expose these groups.
- New defect fixed: both cluster channels shared one previous-tick time and
  overwrote the player, mob, queue and deferred gauges. Staff saw only the last
  ticked channel, and half the lag samples were near zero. Each channel now
  keeps its own values; process gauges are sums.
- P8: PvP hits and skills, misses, pickups, Illusion and summons use summary
  mode; verbose mode still writes each line. Player ground drops, admission
  rejections, invalid packets and persistence failures remain unconditional.
- Probes: `TestLoadProbe*` runs with `WYD_LOAD_PROBE=1`, a fixed seed, clock
  and tie order. Two runs queued 75, 225, 375 and 675 arrival packets for 0,
  50, 100 and 200 nearby players. These are actor counts, not TCP evidence.

`STATICALLY VERIFIED`: closed label sets, no account or session labels,
unchanged wire builders, and one close record per served session.
`AUTOMATED TESTED`: full `go test ./...` and `go vet ./...` with local PostgreSQL;
race runs for net, control, store, webadmin, game and cmd/server. The game race
run needs `-timeout 30m`; it took 605 s and exceeds the 10-minute default.
New tests cover each close cause, first-cause precedence, write timeout, pool
lifetime, critical outcomes, cluster lag and gauges, summary logging and charts.
`CLIENT-TESTED`: none. Pending: real network load test with a disposable
database, VPS inspection, bounded operation-ID records (W0 item 7) and activation.

### W1 certified rejection — source, 2026-10-31

Classification: `MODERNIZACAO_COMPATIVEL`. Packets, client revision and the
durable formats are unchanged. Nothing was published, installed or restarted.

- D2: rollback uses its own one-second cleanup context, never the expired
  operation context. COMMIT is the only durable boundary: a failure before it,
  including a failed rollback, is a certified rejection because callbacks use
  only their transaction. pgx discards the broken connection. A COMMIT error
  that pgconn marks as unsent is also a rejection. A COMMIT transport error
  stays unknown for W4. The total operation deadline still spans all retries.
- D1: autosave settles a certified rejection without closing the session.
  Live RAM stays current and the next eligible slice writes a fresh snapshot.
  Consecutive rejections wait 0, 6, 12, 24 and then 30 seconds per account.
- Producers: shops, Hell Store, cargo gold and items, skill learning, trade,
  equipment, personal shop, Lindy, advanced composition, character entry and
  channel transfer now resend the authoritative view and an existing EN/PT
  failure message. Trade closes both offers. CP recovery, egg incubation and
  timed expiry keep their state and retry later without a message.
- Unknown outcomes keep the existing containment and fences.

`STATICALLY VERIFIED`: every detached producer installs state only after
COMMIT; rejection continuations restore nothing and publish no success.
`AUTOMATED TESTED`: real PostgreSQL faults before COMMIT (callback error,
deadline during SQL, terminated backend, expired admission and exhausted
serialization retries) leave no row, no held lock and a clean pool. Game tests
cover autosave backoff and fresh retry, trade, cargo, merchant sale, Hell Store
and CP rejection. The updated equipment test keeps unknown outcomes contained.
Race runs passed for store and the critical game tests.
`CLIENT-TESTED`: none. Pending: W4 COMMIT-loss reconciliation and activation.

### W2 login and entry capacity — source, 2026-10-31

Classification: `MODERNIZACAO_COMPATIVEL`. Packets, client revision, password
strength and rate limits are unchanged. Nothing was published or restarted.

- D8: account and state reads use `database_read_timeout_ms` (default 3000),
  including pool acquisition, apart from the 500 ms critical write deadline.
  Read timeouts count in `postgres_read_failures_total`. Only invalid
  credentials or a missing account show the password error; storage failures
  show the temporary-unavailable message in the channel language.
- P3: the final account reload and the character sidecar read run on bounded
  workers. The actor keeps the account claim and pending state, then installs
  a result only for the same session, claim, sanction version and selection.
  Disconnect, shutdown and stale results release or ignore the read once.
  Repeated entry requests start no second read. Production enables this with
  `WithAsyncEntryReads`; direct handler tests run the same path inline.
- D9: `auth_hash_concurrency` now bounds PBKDF2 work only. Account and sanction
  reads run without a hash slot. A waiting attempt stops after two seconds or
  when its session closes and shows the busy message. Up to 16 attempts, or
  four per hash slot, may be in flight. The value 4 still awaits VPS tuning.
- Found and fixed: `account.Authenticate` used `os.IsNotExist`, which does not
  match the wrapped PostgreSQL not-found error. Missing accounts skipped the
  dummy hash, so response time revealed whether an account exists. The staff
  persistent-player read had the same check and reported a generic error.

`STATICALLY VERIFIED`: unchanged hash parameters and enumeration-equal work
for missing accounts; one claim release path for every reload outcome.
`AUTOMATED TESTED`: read budget with a held pool and an exhausted pool on
PostgreSQL; PT and EN login messages; async reload and entry with disconnect,
sanction change, replaced character, removed player and duplicate requests;
hash slot held only for hashing, refusal and session-close cancellation.
`CLIENT-TESTED`: none. Pending: VPS measurement of pool size and hash slots.

### W3 output pressure — source, 2026-10-31

Classification: `MODERNIZACAO_COMPATIVEL`. Packet contents, order and client
revision are unchanged; the 256-packet capacity stays the default.

- The writer joins packets already queued into one socket write of at most
  64 KiB. It never waits to fill a batch. `net_output_writes_total` counts
  socket writes next to `net_output_packets_total`.
- Each session also bounds retained output at 512 KiB; overflow by bytes or
  packets still closes with `output_overflow`.
- A full view refresh creates an entity only while more than a quarter of the
  receiver's queue is free. Otherwise the entity stays unpublished and the
  next tick refreshes the view again. Removals and updates are never deferred,
  and updates only reach created entities. A teleport recomputes the view,
  so stale creations are dropped. `world_scene_deferred_total` counts views
  that waited.
- Probe with the 256-packet queue and a writer that drains between ticks:
  0, 50, 100 and 200 nearby players completed in 0, 1, 1 and 3 ticks with a
  peak of 75, 192, 192 and 216 queued packets and no closure. Before W3 the
  200-player arrival queued 675 packets at once.

`STATICALLY VERIFIED`: removal and update paths unchanged; each direction of
a player pair is created independently. A failed enqueue still finalizes
before closing; no retryable payload is kept (the session closes).
`AUTOMATED TESTED`: coalesced writes keep order and frames over TCP; the byte
bound closes and releases retained bytes; a 120-mob arrival on a 64-packet
queue completes over ticks without an update to an uncreated entity; a
teleport drops pending creations and removes published ones.
`CLIENT-TESTED`: none. Pending: real TCP arrival, slow reader, blackhole and
guild-war traffic tests, and client confirmation of progressive scenes.

### W4 COMMIT reconciliation and stale sessions — source, 2026-10-31

Classification: `MODERNIZACAO_COMPATIVEL`. Packets, client revision and the
schema are unchanged. Nothing was published or restarted.

- D2: each certified attempt first reads `pg_current_xact_id()`. When COMMIT
  may have reached PostgreSQL but its reply was lost, the worker asks
  `pg_xact_status` for that exact transaction for up to three seconds before
  delivering the result. `committed` becomes success and `aborted` a certified
  rejection; `in progress`, NULL and read errors keep the unknown outcome and
  its containment. `postgres_commit_reconciled_total` counts each result.
- D4: game sockets use keepalive after 15 seconds idle, probing every five
  seconds up to four times, and `TCP_USER_TIMEOUT` of 30 seconds on Linux.
  Keys: `tcp_keepalive_idle_seconds`, `tcp_keepalive_interval_seconds`,
  `tcp_keepalive_count` and `tcp_user_timeout_seconds` (0 disables it).
  Before, Go and Linux defaults allowed about 150 seconds for an idle dead peer
  and about 15 minutes with unacknowledged data.
- D4: when the account's previous transport is already closed but its writes
  are still settling, a new login gets the temporary-unavailable message
  instead of "already playing". The duplicate-session policy is unchanged.

Not done: durable intent records and startup recovery for a process crash
during an unresolved write (items 3, 4 and 10). After a restart every account
and aggregate reloads from PostgreSQL, so only a COMMIT still running in the
old backend at that moment remains a narrow risk.

`STATICALLY VERIFIED`: an unresolved status never releases fences; the unknown
cause is quoted, not wrapped, so it cannot hide a reconciled rejection.
`AUTOMATED TESTED`: on PostgreSQL, a lost acknowledgement after a real commit
returns success and keeps the row; after a real abort it returns a certified
rejection with no row; an open transaction stays unknown. TCP options compile
for Linux and report "unsupported" on Windows; settling and live previous
sessions get distinct login answers.
`CLIENT-TESTED`: none. Pending: Linux kernel check of TCP_USER_TIMEOUT,
cable-loss and blackhole tests, durable crash recovery.

### W5 health and service lifecycle — source, 2026-10-31

Classification: `MODERNIZACAO_COMPATIVEL`. Packets and client revision are
unchanged. The effective VPS unit was not changed; only the tracked template.

- D5: a tick panic is now recovered like a handler panic. That World enters
  maintenance, poisons its RAM against saves and closes its sessions with the
  `panic` cause; the other channel keeps running. Before, a tick panic ended
  the process and both channels. `/readyz` now also returns 503 when any live
  channel is in maintenance or shutdown, or its actor heartbeat is older than
  five seconds. `/healthz` stays a process liveness check.
- D10: the game unit template uses `Wants=` and `After=` for PostgreSQL and
  stops retrying after five failed starts in five minutes. A fault proxy test
  drops every database connection: reads fail, writes are certified
  rejections, and the pool serves again when PostgreSQL returns.
- D11: final account saves are prepared on the actor as detached snapshots
  and written by bounded workers (`critical_persistence_workers`). Errors are
  still collected per account and reported as an incomplete shutdown.
  Locally, 24 saves of 10 ms took 255 ms sequentially and 63 ms on four workers.
- P6: no limit changed; `GOMEMLIMIT`, `TasksMax` and CPU quota still need VPS
  measurements.

`STATICALLY VERIFIED`: poisoned accounts are excluded before any final write;
readiness reads only atomics and never waits for World.
`AUTOMATED TESTED`: contained tick panic with the panic close cause; readiness
for live, stalled and maintenance channels; database outage and recovery through
a TCP proxy; bounded terminal-save concurrency.
`CLIENT-TESTED`: none. Pending: systemd restart budget and the real database
restart on a disposable service, populated-account drain measurement.

### W6 activation cost — source, 2026-10-31

Classification: `MODERNIZACAO_COMPATIVEL`. No target rule, activation radius,
runtime boundary or packet changed.

- Mob activation and nearest-target search now reject by exact distance (and,
  for targets, by the current best candidate) before the validity and runtime
  checks. The runtime lookup scans every item instance for a player outside
  instances; its index update is a cache recomputed from authoritative
  membership, so calling it less often does not change any result.
- Oracle: 20 seeded worlds with dead, hidden and instanced players, 200 queries
  each, match the previous filter order for activation and for nearest-target
  selection with and without an acceptance filter.
- Paired probe, five alternating runs at 300 players on the official map:
  movement cost 174–175 µs with the previous order, 115–118 µs with the new
  one (about −33%). Tick p50 stayed near 4 ms; tick p99 varied from 13 to 16 ms
  in both orders, with no consistent change. Local Windows timings only.

`AUTOMATED TESTED`: the oracle and the existing spatial and combat suites.
`CLIENT-TESTED`: none. Not started: cached eligibility or narrower invalidation,
which needs a defined invalidation contract first.

### W4–W9 follow-up — source, 2026-10-31

Classification: `MODERNIZACAO_COMPATIVEL`. Nothing was published or restarted.

- W4: the game store names its connections `wydgo-game/<instance>`. At startup
  it ends every backend of a previous game instance in the same database and
  waits until PostgreSQL removes them. An open transaction of the old process
  aborts; a finished COMMIT is visible before any account is read. Tools and
  panels use other names and are never ended.
- W4: an account-only quarantine whose store result names its transaction is
  checked every ten seconds with `pg_xact_status`. `committed` or `aborted`
  releases its account and character fences (`world_critical_quarantine_released_total`);
  the discarded RAM is never saved and the player signs in to the stored state.
  `in progress`, unknown and read errors keep every fence. Shared objects,
  guilds and instances stay fenced until restart.
- W5: with the production option a contained handler or tick panic requests
  one supervised restart (exit 75, the staff restart path). The unit template
  stops after five failed starts in five minutes.
- W7: measured on a populated account, a JSON fingerprint on the actor took
  757 µs and a snapshot DeepEqual 129 µs, too costly for the shared actor. The
  worker now skips a player-state batch identical to what this process last
  committed (`postgres_unchanged_writes_skipped_total`). Any other write of the
  account or sidecar clears the mark first; after 19 skips one write happens.
- W7 (items 2–6): the autosave is a background snapshot. It keeps the
  persistence boundary (disconnect, login, final save) but no longer defers
  the player's packets or stops mobs and kills against that player. A later
  critical write of a participant parks behind the snapshot and goes to a
  worker only after the snapshot is acknowledged (`world_critical_parked_total`),
  so writes of one account commit in submission order. A failed snapshot
  refuses its parked writes as certified rejections that never reached the
  store; a parked write that settles hands its fences back to the failed
  snapshot. A never-sent write that ends in containment is released at once;
  a released quarantine keeps the failed fence of another unresolved one.
  Identity changes during the snapshot (leaving the world, character change)
  no longer isolate the player.
- W8: not changed. Running skipped instance work inside completion delivery
  broke the instance-entry ordering test and was reverted.
- W9: the shared-ownership inventory is in the
  [correction plan](server/server-correction-plan.md#w9-item-1--shared-ownership-inventory-2026-10-31).
- G: blocked on the installed candidate and the owner's client tests.

`AUTOMATED TESTED`: on PostgreSQL, a new instance aborts the previous
instance's open transaction and leaves an unrelated pool backend alive; an
unchanged batch is skipped, a changed one and one after another write are
written, and the skip bound forces a write. Game tests cover one restart
request for two panicking Worlds, and a quarantine
kept while in progress and released for committed and aborted outcomes.
`CLIENT-TESTED`: none.

### W4/W5/W7 completion — 2026-11-01, active

Classification: `MODERNIZACAO_COMPATIVEL`. W0–W7 are active in release
`20261101T050356Z` (owner-authorized publication and restart, no player
online); see [current state](current-state.md).

- W4 item 10: staff with the new `game.persistence.recovery` capability read
  `GET /api/v1/staff/persistence/quarantine` (ID, channel, accounts, shared,
  checkable, last status) and request `POST` checks with a reason; the panel
  has a Quarantine section. The check uses the periodic final-status rule and
  is audited. The capability is not granted to any staff account by default.
- W4 items 1–4: recorded as satisfied by the per-attempt XID, PostgreSQL's
  commit status and the startup fence; see the
  [decision](server/critical-persistence-plan.md#w4-durable-record-decision-2026-11-01).
- W4/D4 items 4–6: a login behind a closed previous owner waits up to five
  seconds and then claims the account (`world_login_replacement_total`). An
  open previous session still gets the duplicate-login reply; a quarantined
  account gets the temporary-unavailable reply instead of "already playing".
- W5/D11: measured on the local PostgreSQL with populated accounts (see the
  correction plan). A first probe with items lacking UIDs produced
  serialization failures under four workers: each save created new item
  identities. Live items always carry a UID, and the realistic probe passed.
- W7: background autosave and parked writes, as recorded above.
- P1 measurement: the load probe records each channel's full cycle (moves
  plus tick), which is the wait it adds to the other channel on the shared
  goroutine: 2/6/12 ms p50 and 7/11/22 ms p99 at 50/150/300 players.
- P10 measurement: a two-channel instance aggregate of 10/50/100 runtimes
  (8 members each) is 7.7/37.9/75.7 KB and writes in 0.7/1.5/2.6 ms p50 on
  the local PostgreSQL. The reservation therefore lasts milliseconds; the new
  counter gives the production skip rate before W8 changes the schema.
- W6 item 5: one neighborhood read per recompute pass replaces one cell-map
  scan per mob. Oracle tests match the old scan; three paired probe runs at
  300 players moved from 112–114 µs to 59–60 µs per step.

`AUTOMATED TESTED`: queue parking, multiple predecessors, closed admission,
failed-snapshot refusal and fence hand-back; a trade parked behind a partner
autosave; the double fault; identity change during autosave; PostgreSQL row-lock
ordering (durable gold equals the newer write); staff status/recheck in the World
and over HTTP (capability, CSRF, revocation, audit); login wait, release, timeout
and quarantine replies; loopback TCP slow reader (1,500 ordered packets) and a
reader that stops reading (closed with `write_timeout`), five race repetitions.
On the VPS (Linux 6.8.0, temporary directory removed afterwards) the same TCP
tests and the kernel `TCP_USER_TIMEOUT` check passed.
`CLIENT-TESTED`: none.

### COMMIT-loss acceptance and closed-connection fix — 2026-11-01

Classification: `MODERNIZACAO_COMPATIVEL`. Found by the new real-TCP acceptance
test, after release `20261101T050356Z` activated W1.

- A proxy between the game store and PostgreSQL recognizes the frontend
  COMMIT message and drops the connection before or after PostgreSQL receives
  it. World, coordinator, store reconciliation and quarantine run unmodified.
- Defect: when the connection closed after COMMIT was sent, pgconn returned
  its "conn closed" lock error, which claims to be safe to retry. W1 trusted
  it and certified a rejection although PostgreSQL had committed. A producer
  with a rejection continuation could then undo committed effects in memory.
- Fix: "conn closed" no longer certifies an unsent COMMIT. The worker asks
  PostgreSQL for the exact transaction status: `committed` is success,
  `aborted` is a rejection, anything else stays unknown and quarantined.

`AUTOMATED TESTED` (local PostgreSQL, real TCP): an acknowledgement lost after
COMMIT reconciles as committed with no rejection; a COMMIT that never arrives
becomes a rejection and the next autosave writes the retained state; a lost
acknowledgement with the database unreachable quarantines the account by XID
and releases it on `committed`, and the durable state is the committed one.
A store test fails without the fix. Game-only hotfix release `20261101T064639Z` is active since
2026-11-01 06:46 UTC (owner-authorized restart, no player online; schema unchanged at v14).

Local acceptance run (`build/acceptance-20261101/acceptance-summary.md`): the
real server with production queue and persistence limits ran 60 direct bots
and 20 bots behind a 150 ms, 16 KB/s link for three minutes with no session
closed by the server, a peak output queue of 77/256 and 1,298 committed
critical writes with none rejected or unknown. A forced process kill under
load left no open transaction; all 80 accounts loaded and validated, and all
80 signed in again after the restart.

### VPS observation — 2026-11-01 08:23 UTC, read-only

Active hotfix release `20261101T064639Z` since 06:46:41 UTC: 0 restarts, 160 MB resident memory,
load average 0.05, two idle game backends. Since activation the journal shows no panic, no
indeterminate or quarantined write, no output overflow, an output queue high water of 1/256, and only
the four post-activation admission checks (revision 16 rejected twice, two credential checks). No
player entered the world after activation; the previous 14 days had 182 character-list deliveries.

A second sample at 14:44 UTC (7 h 58 min active) is unchanged: 0 restarts, 164 MB, no panic or failed
write, three handshake closes from unauthenticated connections, and still no player in the world. With
no player online, the owner then authorized R4, which is active since 14:51 UTC (release
`20261101T145133Z`, schema v20, no panic or error at start).

The pending VPS measurements of D2, D3, D8, D9, D11, P2, P6 and P7/P4 need real player traffic.
Repeat this read-only inspection after players return; it needs no restart.

### VPS measurement with the owner online — 2026-11-01 15:01–15:05 UTC, read-only

R4 release `20261101T145133Z`, one player (the owner) in the world over a 250 ms round trip, eight
30-second samples (evidence: `build/r4-20261101/live-sample.log`):

| Measure | Result |
| --- | --- |
| Game process | 0.6–0.9% CPU, 166–176 MB resident, 0 restarts |
| PostgreSQL | 1.5–1.8 commits/s, 0 rollbacks; 5–10 account and 1–6 character-state row writes per 30 s |
| Transport | Send queue at most 1 KB; output queue high water 0–1/256; no overflow or timeout close |
| Ownership | One account lease (the owner's); process heartbeat age 3–6 s |
| Journal since R4 | 1 login, 0 panics, 0 indeterminate, quarantined or failed critical writes; one GAMEPLAY summary per minute |

What one player proves: R4 serves play with the W1–W9 write paths, leases and per-row writes, with
no failure and a small footprint. What it cannot prove: pool sizing (D8), hash concurrency (D9),
shutdown drain with players (D11), autosave latency percentiles under load (P2), activation cost at
many players (P7/P4) and the instance skip rate (P10); these need more players. Loop lag, tick, pool
and critical-queue values are in the staff panel's Runtime metrics, which need a staff session; this
inspection used none.

### Load simulation — 2026-11-01, two channel processes, 600 players

The owner accepted simulation as the load evidence: more than a few players cannot be gathered for a
VPS test. Run: R4 code (commit `a88fff03`), two processes in channel-process mode on local
PostgreSQL with the production limits (8 database connections, 4 critical workers, 4 hash slots,
256-packet output queue, 400 connections per process; only the per-IP limits were raised because all
bots share 127.0.0.1). 300 bots per channel connected in 60 s and moved and attacked for 4 minutes
(about 70,000 attacks per channel). Evidence: `build/w9-load-20261101/`.

| Measure | Channel 1 | Channel 2 |
| --- | --- | --- |
| Players in world | 300 | 300 |
| Loop lag p50 / p99 / max | ≤1 ms / ≤5 ms / 33 ms | ≤1 ms / ≤10 ms / 14.5 ms |
| Tick p50 / p99 | ≤5 ms / ≤50 ms | ≤10 ms / ≤50 ms |
| Critical writes committed / p99 / oldest pending | 13,666 / ≤25 ms / 17 ms | 13,172 / ≤10 ms / 5 ms |
| Unchanged autosaves skipped | 12,797 | 12,340 |
| Hash-slot wait / busy refusals | ≤1 ms / 0 | ≤1 ms / 0 |
| Output queue high water / overflow closes | 195/256 / 0 | 194/256 / 0 |
| Indeterminate writes / panics | 0 / 0 | 0 / 0 |

Channel 2 had one certified rejection at start: both processes wrote the guild registry header at the
same time, the version check refused the second write, and channel 2 reloaded the row (W9 phase 3
working as designed). Seven bot read timeouts and all 600 closes happened at the planned end of the
run, from the bots; the server logged no timeout or overflow close.

### PvP and local load evidence, 2026-11-14 to 2026-11-15

The [PvP catalog matrix](../SOURCE/SERVER/internal/game/pvp_catalog_test.go)
covers IDs 0–102. It checks active casts and rejects direct use of passives.
See the [effect tests](../SOURCE/SERVER/internal/game/pvp_skill_effect_matrix_test.go)
for damage, resistance, control, and expiry checks. Go statement coverage
measures executed code. It does not establish skill balance or client acceptance.

The Mortal level 400 duel in `build/pvp-duel-mortal400-20261115/report.json`
uses fixed positions, restored HP, seven Foema damage spells, and separate
random streams. At a 900 ms physical attempt interval, Huntress hit 79.9% of
accepted attacks. Foema hit 19.7% of accepted spells without Concentration and
35.7% with it. The first mana rejection came at 91.1 s in the scripted rotation.
At 600 ms, the Go server accepted every other physical attempt. That schedule
produces a 1,200 ms effective interval in the simulation.

The saved 7.59 static review
(`references/decompilacao server/dlls/rea-analysis/results/attack-request-cadence-759-20261115.md`)
places the Core.dll hook before TMSRVIN dispatch. The hook rejects early
attacks using a 600-tick `_clock()` check. The TMSRVIN listing shows a separate
900-tick check against the packet timestamp with no immediate return at that
point. The original handler also enforces a separate skill delay. The checks
use different clocks. Effective native cadence and 7.48 client acceptance
remain unmeasured.

The local 180 s TCP run in `build/loadtest-route-verified-20261114/` reached
600 sessions across two channels in one server process and used 150 cohorts
of four clients. Sampling shows 600 sockets for about 144 s after ramp-up.
All bots entered with 100,003 HP, 100,001 defense, and 5 attack. The server
admitted 66,828 physical attacks out of 109,665 attempts against mobs.
The generator sent 49,274 movement plans, including 49,123 single-step plans,
and proposed 49,812 steps. The server recorded 4,896 executed steps.
It also recorded 22,633 movement stops at occupied destinations.
The generator reported zero unexpected disconnects.

The earlier ten-minute run in `build/loadtest-route-final-20261114/` reported
4,755,890 proposed steps and lacks the server-side executed-step counter.
Use these runs to describe their measured local workload. For VPS sizing,
repeat a representative plateau and measure WAN latency separately.
See [load test operations](server/operations.md#run-the-load-test).

## Reports and acceptance checks

### Repliction stack creation — 2026-12-01

- **STATICALLY VERIFIED.** The client sends the existing drag request for
  single items. The initial correction enabled unmarked units. A follow-up
  restores the [stack eligibility list](client/inventory-stack-and-cp-contract.md#authoritative-stack-policy).
  Both manual merges and Gold Fairy pickup check item type before quantity.
  Classification is `MODERNIZACAO_COMPATIVEL`.
- **AUTOMATED TESTED.** Normal Repliction A–E, catalog and approved shop packs,
  quantity limits, binding, and Carry and Cargo settlement are covered. The
  follow-up adds checks for an ineligible item with effect 61 in either slot,
  regular moves between Carry and Cargo, and Gold Fairy pickup. The preceding
  policy fails both new regressions. Focused race checks, the full Go suite
  with isolated PostgreSQL, `go vet ./...`, and the server build pass.
- **CLIENT-TESTED.** Pending. Drag two unmarked Grade B items together and
  confirm one stack shows two units. Add an unmarked Grade A to a stack of 59.

### Regressions reported after the DX11 migration

On 2026-12-01, the owner reported that the character creation name alignment
([BUG-016](#bug-016--character-creation-name-alignment)), final Cargo cells
([BUG-040](#bug-040--final-cargo-cells-reject-item-moves)), incoming hit effect
([BUG-041](#bug-041--white-flash-on-incoming-hit)), and Training quest entry
([BUG-042](#bug-042--training-quest-area-admits-players-above-level-35))
regressed after the DX11 migration. The first affected builds and any causal
link to the migration remain unverified.

### BUG-040 — Final Cargo cells reject item moves

- **Owner report, 2026-12-01.** The Cargo and Equipment panels are open.
  The owner cannot move items into the last six visible Cargo cells.
- **Superseded evidence.** The previous client covered six cells. Its build
  verified the old 120-slot limit. The owner confirmed that the six cells must
  work. See `build/temporary/client-build/post-dx11-bug-040-042-build.log`.
- **STATICALLY VERIFIED** (`EXTENSAO_COORDENADA`). The native 7.48 grid has
  14 rows of 9 cells. Remove the mask and enable indices 0 through 125.
  Keep the 128-entry account and login layouts. See the
  [Cargo move contract](client/inventory-stack-and-cp-contract.md#item-mouse-shortcuts--october-18-2026).
- **AUTOMATED TESTED.** PostgreSQL saved items in all six cells. The server
  withdrew them after account reload with their UIDs and effects intact.
  Indices 126 and 127 were rejected. See `build/cargo-126/postgres-tail.log`.
- **AUTOMATED TESTED.** The Release build verified cell mapping, swap and
  drop limits, and Direct3D 11 WARP gates. The Go race checks covered the
  PostgreSQL moves and the Player API. The login packet test verified
  slot 125 at its existing offset. See `build/cargo-126/client-build.log`
  and `build/cargo-126/go-race-postgres.log`.
- **INSTALLED LOCALLY, 2026-12-02.** `SOURCE/CLIENT/client748/WYD.exe`
  matches the verified Release SHA-256
  `CCC0C26AD2A062F050A3A6DA49FA1970F53DDA0A019AFED80FE018825D169389`.
- **CLIENT-TESTED.** Pending. Move items into and out of all six cells, then
  reopen Cargo after logging in again.
- **Release dependency.** Publish the client and activate the matching server.
  Before restoring a 120-slot server, clear indices 120 through 125 by moving
  their items to supported slots. The old server rejects accounts with items
  in those positions.

### BUG-041 — White flash on incoming hit

- **Owner report, 2026-12-01.** The effect still appears when the player takes
  a hit. The screenshot shows a bright white effect covering the character
  and nearby creatures during an encounter with Águia.
- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). `TMHuman::Punched`
  used an expanding 500 ms effect. Keep both impact textures. Draw a fixed-size
  flash with alpha blending and a 240 ms lifetime. The
  [earlier incoming-hit comparison](client/performance-and-visuals-plan.md#native-magic-arrow-isolation)
  used a mounted character and a War Boar.
- **AUTOMATED TESTED.** D3D11 WARP drew two overlapping flashes at peak opacity
  in a controlled view. Changed pixels fell from 188,442 to 15,710 for texture
  119 and from 283,515 to 24,300 for texture 120. Neither candidate produced a
  fully white pixel. See `build/temporary/client-build/post-dx11-bug-040-042-build.log`.
- **CLIENT-TESTED.** Pending. Capture an isolated Águia hit while the player
  stands idle. Check the effect's size, brightness, and duration.

### BUG-042 — Training quest area admits players above level 35

- **Owner report, 2026-12-01.** A character above level 35 can still enter
  the Training quest area. The report does not identify the entry route.
- **Historical evidence.** The [October 15 release receipt](server/public-launch.md#guild-marks-and-gameplay-release--2026-10-15)
  records the server's level-35 return and entry block for the training field.
- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The movement step
  already rejected entry at level 35 and above. It informed observers of the stop.
  Send the owner the existing `0x366` route correction before the localized notice.
- **AUTOMATED TESTED.** The shipped map boundary at `(2112,2052)` to
  `(2112,2051)` admits level 34. Levels 35 and 36 stay outside. The new test
  fails before the change because the owner does not receive the position correction.
  The game suite without PostgreSQL, wire tests, and `go vet` passed. The
  configured PostgreSQL test database still uses v21. The current server requires v22.
- **CLIENT-TESTED.** Pending. Walk across the boundary at levels 34, 35, and 36.
  Verify the corrected position and the notice for blocked entry.

### BUG-043 — Player-shop insufficient-gold notice

- **Owner report, 2026-12-01.** Confirming a purchase without enough gold gives
  no useful feedback in the player shop. The screenshot shows the same buyer
  and seller name.
- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Replace the client-indexed
  rejection with the existing `0x101` notice in the buyer's channel language.
  Use a separate notice when a buyer tries to purchase their own listing.
  See the [Auto Trade contract](client/port-748.md#auto-trade-listing-presentation-and-rejection).
- **AUTOMATED TESTED.** Both rejections send one localized panel in EN and PT.
  Balances, inventories, the listing, and persistence stay unchanged. The
  valid purchase also passed. See `build/temporary/client-build/player-shop-purchase-notices.log`.
- **CLIENT-TESTED.** Pending. Confirm a purchase above the buyer's balance on
  each channel. Check the notice and the unchanged listing. Repeat on an owned
  listing and check the self-purchase notice.

### BUG-044 — Player-shop occupied-slot shading

- **Owner report, 2026-12-01.** The native client darkens listings that contain
  items. The current client shows the same background in occupied and empty slots.
- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Draw a translucent shade
  under the occupied, priced slots of Auto Trade. Existing snapshot and sale
  handlers own the item visuals. See the [Auto Trade contract](client/port-748.md#auto-trade-listing-presentation-and-rejection).
- **AUTOMATED TESTED.** The architecture test verifies the empty-slot guard,
  slot ID range, positive price, and render order. The Release and WARP gates
  passed. See `build/temporary/client-build/player-shop-auto-target-build.log`.
- **CLIENT-TESTED.** Pending. Compare an occupied slot with an empty one.
  Verify that a sale clears the shading while the shop is open.

### BUG-045 — Auto-attack default

- **Owner request, 2026-12-01.** Start the game with the red T bar active.
- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Use the shared auto-attack
  setter after binding the bar. See the [auto-attack start state](client/combat-control.md#auto-attack-start-state).
- **AUTOMATED TESTED.** The Release architecture checks cover startup and the
  T toggle. See `build/temporary/client-build/player-shop-auto-target-build.log`.
- **CLIENT-TESTED.** Pending. Enter the world and toggle T twice. Check that the
  bar starts on, turns off, and comes back on.

### BUG-046 — Empty skill slot icon

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`, 2026-12-01).
  `client748/UI/FieldScene2.bin` grid 548 assigned texture 1. Set it to
  the empty value `-1` used by grids 547 and 549. Preserve the grid geometry
  and learned-skill slot.
- **AUTOMATED TESTED.** The layout test checks all three texture selectors.
  Release build-only passed, including the DX11 WARP gates.
- **CLIENT-TESTED.** Pending. Inspect the slot before and after learning its skill.

### BUG-047 — Kibita citizenship fee

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`, 2026-12-01).
  The quest denial in `internal/game/quest.go` masked insufficient gold.
  Send the configured fee (400,000 gold) in the channel language. Check
  existing citizenship before the balance.
- **AUTOMATED TESTED.** Test EN/PT notices with a changed fee. Verify that
  the denial leaves gold and citizenship intact.
- **CLIENT-TESTED.** Pending.

### BUG-048 — Perzen sphere prompt

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`, 2026-12-01).
  `internal/game/perzen.go` names the required item in the channel language.
  Keep sphere IDs 4128, 4129, and 4130 and the existing exchanges.
- **AUTOMATED TESTED.** Click each NPC without its sphere in EN and PT. Check
  the outgoing notice and confirm that the request does not save a mutation.
- **CLIENT-TESTED.** Pending.

### BUG-049 — GodGovernment service

- **STATICALLY VERIFIED** (2026-12-01). The user capture shows the Kill Point
  confirmation. Entry 348 in the active EN/PT `UI/strdef.bin` and the historical
  PT 7.48 table gives the cost of 100 Kill Points. `TMFieldSceneEvents.cpp`
  opens it for merchant low nibble 4 and face 271. `TMFieldScene.cpp` case 271
  sends `UseNPC` (0x28B, 20 bytes, target at 12, `ClickOk=0` at 16).
- The WYD Global 7.52 patch notes specify 100 Kill Points for +10 Chaos Points.
  WYD International's own rules also grant +10 Fame on that server.
  [WYD Global 7.52 notes](https://wydglobal.wordpress.com/2008/07/28/wyd-global-new-beginning/)
  [WYD International guide](https://wyd.international/guides/46/chaos-system-pk-system)
- **Historical 7.59 evidence.** `TMSRVIN.c` case 68 at lines 36124–36157 gates
  refinement by face 271 and the Hardcore flag. It spends Fame equal to 100
  times the current refinement and adds one level up to +9. This revises the
  earlier disposition that treated Divine evolution as a prerequisite here.
- **Pending.** The client confirms the cost and delegates the outcome to the
  server. The exact 7.48 reward, eligibility, and PvP award rules remain
  unverified. The Go NPC uses the neutral interaction and has no Kill Point
  exchange. No gameplay behavior changed in this verification.

### BUG-050 — Regional merchant stock

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`, 2026-12-01).
  Add Silver Flash at Farche in Erion. The project uses its existing Karden
  merchant Martine for Gold Flash. The official guide locates Gold Flash at
  Mai. Use the existing item catalog prices for both.
  [Official fairy guide](https://feedback.kersef.com/pt-br/knowledge-bases/21/articles/58182-guia-fadas)
- Add recovery items, a recall scroll, food, the lodestar gem, and Oriharucon
  Powder to Martine. Add the two alchemy writs (3445/3446) from the local
  7.59 Martin_ template. Add the recall scroll to Martin in Armia.
  [Official Nippleheim map](https://feedback.kersef.com/en/knowledge-bases/21/articles/20376-mapa-nippleheim)
  [Official Armia map](https://feedback.kersef.com/pt-br/knowledge-bases/21/articles/20375-mapa-armia)
- **AUTOMATED TESTED.** Open all three shops from their active spawn
  definitions. Check each added listing, slot mapping, price, and saved purchase.
- **CLIENT-TESTED.** Pending.

### BUG-051 — Artisan cost labels

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`, 2026-12-01).
  `FieldScene2.bin` gives Ehre and Aylin separate cost labels and values.
  Use Cost/Custo beside the field. Center each value inside its artwork.
- **AUTOMATED TESTED.** The layout test checks both rows and locales. Release
  build-only and DX11 WARP gates passed.
- **CLIENT-TESTED.** Pending. Inspect both costs at the reported game resolution.

The affected Go packages passed with PostgreSQL integration disabled for this
run. The configured test database has schema 21 and the code requires 22.
The new server tests also passed with the race detector. Build and test logs
are under `build/temporary/client-build/npc-ui-fixes/`.

### BUG-052 — Overhead resource bar bounds

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`, 2026-12-01).
  `TMHumanUI.cpp` subtracted the border after calculating the fill. A zero
  value produced a negative width and drew past the left edge. Use the inner
  width in `SProgressBar` for player HP, player MP, and mount HP. Apply the
  same calculation in both label layouts and keep both side margins.
- **AUTOMATED TESTED.** Release x86 build and DX11 WARP gates passed.
  Geometry checks cover empty, partial, and full values at three widths.
  The field gate checks empty HP and full MP pixels at their panel edges.
  Logs are under `build/temporary/client-build/overhead-resource-bars/`.
- **CLIENT-TESTED.** Pending. Check zero HP after death, zero MP, revival,
  and mount HP in the reported resolution.

### BUG-053 — Berialguard aura flickers

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`, 2026-12-01).
  The render state consumed the darkness flag before the next particle emission.
  `TMFieldSceneWorld.cpp` now updates the aura from live nearby guards each frame.
  `RenderDeviceState.cpp` reads the same aura state across render passes.
  The aura keeps its eight-tile radius and 500 ms release delay.
- **AUTOMATED TESTED.** The Release build passed the field contract and DX11
  WARP checks. The policy test covers repeated active passes and ground state
  restoration. See `build/temporary/client-build/berial-aura/release.log`.
- **CLIENT-TESTED.** Pending. Approach, circle, and leave a Berialguard.
  Check continuous darkness inside the radius and stable light after leaving.

### BUG-054 — Training Camp rewards

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`, 2026-12-01).
  Trainer II grants +6 and the weapon-family bonus. The Trainer Leader
  consumes the Orc Emblem and grants the Lovers' Amulet (1738).
  Both quests keep their existing completion records. The owner also
  requested the [Unicornio exchange](server/data-layout.md#training-camp-and-starter-weapon-exchange).
- **AUTOMATED TESTED.** The tests cover both weapon bonus types, delayed
  publication, write rejection, repeat claims, and the Unicornio spawn.
  PostgreSQL 18.6 retained the amulet, completion mark, and exchanged weapon.
  See `build/training-camp/race.log` and `build/training-camp/postgres-final.log`.
- **CLIENT-TESTED.** Pending for the trainer's item tooltip, the repeated
  amulet claim notice, and the Unicornio exchange near the entrance.

#### Starter items and Sephira exchange — 2026-12-04

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Trainer III applied
  `EF_SANC` to fairies and premium horses. The invalid effect occupied a
  wire pair needed by the timer. The live Gold Angel and Shire had valid
  24-hour and 72-hour deadlines. Trainer III now skips protected gear.
  Character entry repairs the invalid effect without replacing the item.
- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The committed
  first-equip response sends the activated mount's date immediately after
  the swap result. It retains the original packet format.
- **STATICALLY VERIFIED** (`EXTENSAO_COORDENADA`). The server catalog and all
  three client catalogs remove the seven exchange outputs' stat requirements.
- **AUTOMATED TESTED.** Focused tests exercise the installed Trainer III quest,
  the first-equip packet order, repair rollback and repeated entry. Locale
  checks compare the gameplay bytes in the client catalogs.
- **CLIENT-TESTED.** Pending for the corrected timers and weapon requirements.

### BUG-055 — Potion bar counts basic stacks as one

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The HUD receives the
  quantity from Carry. The basic HP and MP branches now use it and fall back
  to one for a single unstacked potion.
- **AUTOMATED TESTED.** A 60-unit HP stack displayed 1 before and 60 after.
  A seven-unit MP stack plus one loose potion displayed 2 before and 8 after.
  The HUD tests cover the existing boxed and special potion groups.
  The Release x86 client and both Direct3D 11 WARP gates passed.
  See `build/training-starter-timers/client-build-verified.log`.
- **CLIENT-TESTED.** Pending for the installed HUD.

### BUG-056 — Erion war tower spawns outside combat

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Generator `[1079]`
  created `EndlessTower` at startup. The existing guild-war reservation now
  includes that template at `(2507,1873)`. The event placement, schedule,
  and cleanup remain under the [war controller](guild-wars.md#tower-war).
- **AUTOMATED TESTED.** The production generator test failed for `EndlessTower`
  before the fix. It passes for both legacy records after the fix. The
  scheduled placement and finish checks exercise the event tower.
- **CLIENT-TESTED.** Pending on the VPS.

### BUG-057 — Erion tower arena blocks public walking

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The arena's citizenship
  check stopped the server position while the client kept walking. Remove the
  check from public walking. Keep the [Tower War requirements](guild-wars.md#tower-war)
  for the event and the existing City War battle room gates.
- **AUTOMATED TESTED.** On the installed terrain, the speed-3 route from
  `(2526,1920)` reaches `(2507,1911)` without a guild. A foreign guild member
  can walk after teleporting inside during combat. Both cases failed before
  the fix and passed in both channel topologies. City War, Tower War combat,
  medal eligibility, and command checks passed.
- **CLIENT-TESTED.** Pending after server activation.

### BUG-058 — Kefra Guard size

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). `CepraGuard` and
  `CepraGuard@` use face 363. The client now applies scale 0.36 to this face
  at spawn and on score updates. Kefra uses face 362 and keeps its CON scale.
  Its template uses 2,500 CON for a scale of 2.025, up 50% from 1.35.
  [Scale policy](../SOURCE/CLIENT/TMProject748/internal/game/entities/MonsterVisualScale.h)
- **AUTOMATED TESTED.** The architecture check covers faces 362, 363, and 364.
  The Release x86 build and both WARP gates passed. The installed `WYD.exe`
  matches SHA-256
  `84EE9BBEC564919C411B97B4C19FCACEF4DD206856EFD7BB627A00F62D553793`.
- **CLIENT-TESTED.** Visual comparison in Kefra Hall is pending.

### BUG-059 — Duplicate public Kefra spawn

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Public group 396 at
  (2366, 3932) created a second Kefra on startup. Remove that group and keep
  group 3856 at (2372, 3932) under the durable weekly defeat state.
  [Kefra generator](../SOURCE/SERVER/data/spawns/areas/kefra/NPCGener.txt)
- **AUTOMATED TESTED.** The hall population check failed with two bosses and
  passed with one. Both channels booted with the updated files. The world tick
  kept Kefra absent after defeat and brought one back at the Tuesday reset.
- **CLIENT-TESTED.** Pending in the active server release.

### BUG-060 — Redundant public monster groups

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Review all 15 regional
  generators. Remove duplicate groups 4092 (Hazling) and 4657 (GargulaFogo).
  Keep the eight duplicate pairs that supply quest items. Preserve the groups
  with different routes or respawn settings, including GargulaFogo 4658 and 4659.
  [Launch population](server/data-layout.md#launch-population)
- **AUTOMATED TESTED.** Compare the production parser output for all retained
  groups before and after compaction. Both channels booted with the updated
  population. Checks passed for event and instance ownership and Kefra reset.
- **CLIENT-TESTED.** Pending in the active server release.

### BUG-061 — Monster labels expose template markers

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Set visible labels from
  the supplied Brazilian NPC catalog. Use `Orc Medico` for the shaman family.
  Keep distinct combat and drop variants under their original template IDs.
  Replace 18 public `Crill_` references with `Krill` in the Training Camp.
  [NPC definitions](protocol/npc-definitions.md)
- **AUTOMATED TESTED.** The naming regression failed before the correction and
  passed after it. The packet test checked 5,632 monster references across
  the 15 regional files. The PostgreSQL test verified source refresh for
  inherited labels and preserved custom staff labels.
- **CLIENT-TESTED.** Pending in the active server release.

### BUG-062 — Monsters stop patrolling near dead or hidden players

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The activation scan,
  movement refresh, and instance member check used the attack target filter.
  Use player presence for all three. Keep the 16-tile activation radius,
  instance membership, and combat eligibility checks.
  [World behavior](server/operations.md#systems)
- **AUTOMATED TESTED.** All four cases reproduced the stopped patrol before
  the correction. They now verify movement along the route, no attack, and
  sleep after the player leaves the gameplay space. The server build, Go
  suite, and vet passed. The suite skipped PostgreSQL integration tests.
- **VPS ACTIVE.** Both channels run release `20261205T011444Z`.
  [Deployment evidence](../.agents/research/release-history.md#regional-spawns-and-monster-patrol--2026-12-04)
- **CLIENT-TESTED.** Pending in the active server release.

### Native client audit follow-up — 2026-12-02

| Finding | Disposition and evidence |
| --- | --- |
| Six artisan buttons send immediately | **Corrected.** `PARIDADE_NATIVA`. Open message 319 before sending. Confirm through the existing packet sender. Cancel or close the panel without sending. Use the same recipe checks and connection-scoped reply tracker. [Field controls](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L689) |
| Agatha, Tiny, and Ehre have empty descriptions | **Corrected.** `PARIDADE_NATIVA`. Bind controls 6184, 6439, and 6519 to the existing localized descriptions. [Field setup](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L1275) |
| Helper can retain hidden keyboard focus | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Use the same close path for the menu, Drop Search, and Party Manager. [Helper lifecycle](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScenePartyManager.cpp#L85) |
| Firework presets have no click action | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Populate all 100 cells with one of five original symbol patterns. Keep packet construction in the existing OK action. [Editor](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp#L300) |
| Snow Queen resolves all motions to cut zero | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Map both banks within their own skeleton rows. Preserve the verified absolute cut selection of the existing wolf and bear forms. The use of the second wolf and bear bank remains unverified. [Clip mapping](../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp#L328) |
| Imported costume parts fail to bind across body rigs | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Use the declared visual rig for imported costumes on the two player rigs. Select the same rig for the motion and weapon stance. Preserve the character class and legacy paths. [Costume rig](../SOURCE/CLIENT/TMProject748/internal/render/mesh/CostumeSelection.h#L34) |
| Shared frame meshes replace earlier parts, and legacy costume textures reach weapon slots | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Retain, link, draw, and release each part. Keep the separate hand attachment path and its texture. [Mesh restore](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp#L308) |
| CS-084 attachment position modifies actor opacity | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Store the third transformed offset in position 10 for rigs 54, 56, and 57. [Frame update](../SOURCE/CLIENT/TMProject748/internal/core/CFrame.cpp#L472) |
| Swing matrix sampling can exceed buffers | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Validate the clip, loaded frames, and parent indices. Bound the number of samples and handle an empty parent chain. [Swing matrix](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp#L796) |
| Asset loader and rendering edge cases | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Preserve the first character after mesh path separators. Accept texture name case differences after checking the legacy match. Bound mip levels. Use the registered hand-mesh capacity. Read compact texture tables with an empty first row. Distinguish the evidenced stamped skill-table layouts. [Asset decoders](../SOURCE/CLIENT/TMProject748/internal/core/WYD748Assets.cpp#L148) |
| Whisper split can inspect bytes after its text ends | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Split only messages longer than the existing text boundary. Preserve the character boundary check. [Chat](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneChat.cpp#L245) |

- **STATICALLY VERIFIED.** The native confirm calls cover all six controls.
  The active bundle contains nine valid description resources across base,
  EN, and PT. The costume inventory covers 1,622 bindings across 276
  player and costume combinations. The declared rigs contain each mesh
  owner and palette bone. The two affected animation banks provide
  20 wolf and bear clips and 22 Snow Queen clips. Client protocol, admission
  revision, packet layouts, and the Go implementation retain their current
  contracts.
- **AUTOMATED TESTED.** Release x86 build and local installation passed.
  Architecture, socket, crash capture, mounted combat receipts, and both
  D3D11 WARP gates passed. A mip fixture uses a 2x1 texture. Loader fixtures
  cover both equal-size skill layouts and a compact table with an empty
  first row. Focused Go tests cover artisan context, composition, premium
  fireworks, and build admission.
- **CLIENT-TESTED.** Pending. Accept artisan confirm and cancel in EN/PT,
  Helper focus after close, presets, Snow Queen movement and combat, and
  costume changes on mounted and unmounted owner and observer characters.
- **Compatibility status.** See the [subsequent candidate](#native-client-compatibility-follow-up--2026-12-02)
  for the field packets, quest notices, effects table, and scoped asset findings.

The installed `SOURCE/CLIENT/client748/WYD.exe` matches the tested build
SHA-256 `37FBDF25A1365B1A7E82E3E7E9AFEAED5C866A866EB1AC1DAEE725EFF88C9BAD`.
Logs are in `build/temporary/client-build/client-audit-fixes/2026-12-02/`.

### Native client compatibility follow-up — 2026-12-02

| Finding | Disposition and evidence |
| --- | --- |
| Wolf and bear select absolute animation cuts on foot | **Corrected.** `PARIDADE_NATIVA`. Native `0x51E1E8–0x51E222` selects the stance bank on foot. Mounted `0x51E021–0x51E044` uses absolute cuts. Native `0x51BD38–0x51BD62` selects bank zero for class 26. All 28 unmounted columns resolve to the same cuts with the active bank. The second bank has seven clips and remains selectable through the table. Both forms keep the original stance. [Animation](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAnimation.cpp#L108) |
| Level-up quest notices display a generic message or access an invalid level | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Bound the level search and select the latest reached subject. Use the EN/PT Quest Log title if the catalog has one subject at that level. Keep the generic notice for several subjects and give a dedicated notice file precedence when supplied. Preserve the current character and tier checks. The active EN and PT catalogs each have 41 entries and 21 levels with a unique subject. [Level notice](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L1344) |
| Native HP mode and long panel layouts rejected | **Corrected.** `PARIDADE_NATIVA`. Read the signed HP mode at byte 14 for the 16-byte packet (`0x488DE8`). Read four 96-byte lines for the 400-byte panel (`0x482623–0x482672`). Keep acceptance of the existing layouts of at least 18 and 528 bytes. This is a client receive change. [Decoder](../SOURCE/CLIENT/TMProject748/internal/wire/FieldNoticeContract.h#L7) |
| Wide effects table exceeds the cache capacity | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Accept 600 wide rows for the evidenced KR table. Preserve all row IDs and decode the active 512 compact rows. Limit lookup and retirement to the populated range. [Texture loading](../SOURCE/CLIENT/TMProject748/internal/render/resources/TextureManager.cpp#L283) |
| Rigid Fenrir mesh is suppressed | **Native behavior.** The active `bt010201.msh` is byte-identical to the native asset. It has zero influences and zero palette entries. The native renderer takes the ordinary branch for skeleton 42 and rejects zero influences at `0x4C4FD3` before the indexed draw. Keep the part hidden. [Renderer](../SOURCE/CLIENT/TMProject748/internal/render/mesh/CMesh.cpp#L119) |
| Old IDs 3993 through 3999 lack current mount definitions | **Already migrated.** The active server and client item catalogs leave these IDs unassigned. The import manifest maps the KR versions to current item IDs, including Blood Spider 6013 and Deer 6014. [Mount manifest](../tools/client-assets/inputs/Mounts-KR.json#L1180) |

- **STATICALLY VERIFIED.** Native references use `references/client748/WYDoriginal.exe`
  with SHA-256 `B545EA104DE50641E820F00B6BC54E4B2B14583ED75C7DCEC06F50BA5042619C`.
  The client changes preserve the server wire and admission contracts.
- **AUTOMATED TESTED.** Release x86, architecture, socket framing, crash capture,
  mounted combat receipts, and both D3D11 WARP gates passed. Regression cases
  cover the two field layouts, incomplete frames, text termination, both
  animation paths, quest-level bounds, and compact and wide effect tables.
- **CLIENT-TESTED.** Pending in-game checks for the affected animations and
  quest notices. The artisan, Helper, fireworks, Snow Queen, and costume
  checks listed for the previous candidate also require in-game acceptance.

The candidate installed in that round matched the tested build
SHA-256 `528A5DDF14231E87D2779F3CBF9D2095D14675CE4243B954F4352E9BE497ECD8`.
Logs are in `build/temporary/client-build/client-audit-fixes/2026-12-02-pending/`.

### Antigravity audit corrections — 2026-12-02

| Finding | Disposition |
| --- | --- |
| A01. Celestial sealing or extraction leaves the client in the field. | **Corrected.** `EXTENSAO_COORDENADA`. Publish all four slots and the account cargo after commit. Apply them before opening character selection. [Server settlement](../SOURCE/SERVER/internal/game/celestial_capsule.go#L263) |
| A02. Arch or Celestial evolution leaves stale selection data. | **Corrected.** `EXTENSAO_COORDENADA`. Reuse the committed snapshot and keep the authenticated connection. Ordinary logout, creation, and deletion keep their existing messages. [Selection contract](login-dispatch.md#return-after-a-committed-character-change) |
| A03. `/srv` fails to reconnect to the destination channel. | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Share the selector's request and ticket lifecycle. Protect an outstanding destination until its window ends. [Client request](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSessionPackets.cpp#L38) |

- **STATICALLY VERIFIED.** Both peers retain the 2,360-byte account snapshot.
  The header ID identifies the departing character. Older clients can return
  through `0x116`. The updated selection snapshot requires both new peers.
- **AUTOMATED TESTED.** The Go suite, vet, and executable build passed.
  Focused race tests checked commit, certified rejection, and normal logout.
  PostgreSQL 18.6 tests covered committed sealing, manual deletion, and channel
  transfer after a delayed save. The isolated schema was removed afterward.
  The Release x86 client passed architecture, socket, and both D3D11 WARP gates.
- **CLIENT-TESTED pending.** Check the four committed return flows and change
  channels through both the selector and `/srv` with the updated peers.

The `SOURCE/CLIENT/client748/WYD.exe` installed for that batch matched
SHA-256 `53343BF33E0B49859A3279A11B9EE871DDE9D0EA88C4DD01924E65F1DAEA7E8B`.
The local server build has SHA-256
`F21FC0F393107FCEBEFB0368D96BD7DE30459D070EBBF516F5F8C95DEFFB4D99`.
Logs are in `build/antigravity-audit/first-fixes/`.

#### A04. Manual skill does not approach an out-of-range target

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Direct and targeted area skills
  send the existing movement request. Resume the same skill and live target
  when each segment ends. See the [manual skill contract](client/combat-control.md#manual-skill-approach).
- **STATICALLY VERIFIED.** Keep the speed ceiling at 7 and retain the
  existing movement and attack formats. New movement orders, target removal,
  death, and forced relocation cancel the pending approach.
- **AUTOMATED TESTED.** The affected client suites and incremental Release
  x86 build passed. New checks cover approach geometry, both routing paths,
  retained intent, and cancellation. That batch installed `WYD.exe` with
  SHA-256 `6BF5C352269CF2E8791A8BDA9A56D7043A44EBB81497A412F9CC1B9401DF2D5F`.
  Logs are in `build/temporary/client-build/audit-a04/`.
- **CLIENT-TESTED pending.** Check a direct skill and a targeted area skill
  outside range. Repeat with Shift, a blocked path, and a new movement order.

**Follow-up, 2026-12-10.** The owner reports a cooldown without damage after
approach. The client can reach the final tile before the server. A full area
target list can also replace the clicked target with a secondary actor.
**STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The client allows time
for movement to settle, reserves the primary target, and waits for its
server result before showing the cast and cooldown.
[Manual skill approach](client/combat-control.md#manual-skill-approach)

**AUTOMATED TESTED.** The client fixture covers early visual arrival, a full
secondary list, and cooldown on a confirmed miss. The Go regression confirms
that an early cast spends no MP and an in-range cast deals damage and sends
the hit to the owner. Release x86, ArchitectureTests and the three DX11 WARP
suites passed. **CLIENT-TESTED pending.** Repeat the cast against a live
monster in the QA build.
- **Arrival follow-up, 2026-12-10.** The client could discard the cast if
  a cooldown or attack interval was still active. Keep the selected cast
  until both permit it. Validate the target and selected skill before retry.
  **AUTOMATED TESTED.** The field fixture retains the cast at the attack
  interval boundary and clears it if the target dies. Confirm damage in game.
- **Poison Mist follow-up, 2026-12-10.** `MODERNIZACAO_COMPATIVEL`.
  The server uses a moving monster's segment destination before the model
  reaches that tile on screen. The old client could play the cast against
  the interpolated position before the server accepted it.
  **STATICALLY VERIFIED.** Direct manual ranged casts use the reported monster
  tile and wait for the server result before showing the cast and cooldown.
  [Manual skill approach](client/combat-control.md#manual-skill-approach)
  **AUTOMATED TESTED.** The client fixture uses the runtime skill data and
  covers the movement request, hit result, HP, and cooldown. The Go game
  suite verifies immediate damage and a poison tick after eight seconds.
  Release x86, ArchitectureTests, and all three DX11 WARP suites passed.
  The local QA shortcut points to `WYD-QA-Nevoa.exe`. See the logs under
  `build/temporary/client-build/poison-mist/`.
  **CLIENT-TESTED pending.** Repeat with Poison Mist against a moving monster.
- **Held input follow-up, 2026-12-10.** `MODERNIZACAO_COMPATIVEL`.
  Repeated right-button samples could cancel the pending cast during travel.
  A failed attack enqueue at arrival could also discard the selected skill.
  **STATICALLY VERIFIED.** Preserve the queued cast through held input and
  retry a rejected enqueue while the selected skill and target remain valid.
  [Manual skill approach](client/combat-control.md#manual-skill-approach)
  **AUTOMATED TESTED.** The field fixture reproduces cancellation by held
  input and verifies recovery from a rejected direct or area attack enqueue.
  Release x86, ArchitectureTests, the three DX11 WARP suites, and the focused
  Go skill tests passed. The local QA shortcut now opens `WYD-QA-Cast.exe`.
  See `build/temporary/client-build/held-skill-approach/` for the logs.
  **CLIENT-TESTED pending.** Cast Poison Mist from outside its range and hold
  the right button until the character arrives.

#### M01. A frame keeps updating a replaced scene

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Stop the tree update after any
  callback that replaces the scene. Count effects only for the updated scene.
  See the [frame contract](client/port-748.md#scene-replacement-during-a-frame).
- **STATICALLY VERIFIED.** The countdown can replace the field from its root
  callback. Failed initialization clears the active scene. The frame checks
  identity before reading the next tree link or the effect root.
- **AUTOMATED TESTED.** A probe compiled the production frame method before
  and after the change. Three of five cases failed before. All five passed
  after, including root and child replacement, a null scene, and the next frame.
  Both source integration checks and the incremental Release x86 build passed.
  The installed `WYD.exe` matches SHA-256
  `C09BE0EBA4C9D9E928909471624CF89549B053ABB89A0D08EA1CF48B195ECE7F`.
  Logs are in `build/temporary/client-build/audit-m01/`.
- **CLIENT-TESTED pending.** Return from the field to server selection with
  items and effects visible, then enter the world again.

#### M02. Startup reads visual settings from the wrong directory

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Resolve the asset root before
  [loading both settings files](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L769).
- **STATICALLY VERIFIED.** The executable directory, explicit override, and
  invalid-path behavior follow the [startup contract](client/port-748.md#startup-configuration-root).
- **AUTOMATED TESTED.** A Windows probe used the production startup order,
  path resolver, and settings loaders. Three of five cases failed before the
  change. All five passed after it. The Release x86 build and the installed
  `WYD.exe` match SHA-256
  `AB0D5E0AA0765BC2564ACB3097677580E3DB7263448FB560460EF7897C204696`.
  Logs are in `build/temporary/client-build/audit-m02/`.
- **CLIENT-TESTED pending.** Start the installed game from a shortcut with a
  different working directory and check the local settings.

#### M03. The right-click item latch can survive release

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Clear the latch on native release
  and on a successful up sample. Set it from the right-click grid path.
  See the [input contract](client/port-748.md#input-on-release-and-deactivation).
- **STATICALLY VERIFIED.** The medal shortcut and item confirmations keep
  the item timer. Only a right-click grid action can set the latch.
- **AUTOMATED TESTED.** Three of six M03 checks failed before the fix.
  All six passed after it. They cover native release before coordinate
  conversion, polling fallback, a failed poll, and a held button.
  See `build/temporary/client-build/audit-m03-m04/after-input-probe.log`.
- **CLIENT-TESTED pending.** Use the medal shortcut. Right-click an inventory
  consumable, release outside the game window, and repeat inside the window.
  Wait for the item timer between separate actions.

#### M04. Keys can remain latched after Alt+Tab

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Reset transient input on window
  deactivation. Filter autorepeat in the scene's key-down path.
  See the [input contract](client/port-748.md#input-on-release-and-deactivation).
- **STATICALLY VERIFIED.** Window activation and the keyboard message handler
  own the reset and repeat gate. Keyboard modifiers are sampled again on input.
- **AUTOMATED TESTED.** Three of five M04 checks failed before the fix.
  All five passed after it. They cover deactivation, a new press, repeat,
  modifiers, and IME buffers. The shared modal mouse-release case also passed.
  See `build/temporary/client-build/audit-m03-m04/after-input-probe.log`.
- **CLIENT-TESTED pending.** Hold a movement key while switching away.
  Release it outside the game, refocus, and press that key again. Check Ctrl,
  Shift, and an active chat edit with IME.

The shared Release x86 build passed. The installed `WYD.exe` matches SHA-256
`350D4F9CB31DCA14099FD1DA8DC1B9E75204EB7857600FF159544821C317D893`.
Build and installation logs are in `build/temporary/client-build/audit-m03-m04/`.

#### M05. Keyboard input reaches the editor behind a confirmation

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Use the active modal for keyboard
  input in both modes. Keep the editor's focus independent of the modal.
  See the [confirmation contract](client/port-748.md#confirmation-keyboard-focus).
- **STATICALLY VERIFIED.** Modal capture precedes scene shortcuts and form
  submission. Hidden parents block edit input. The OK-only notice closes
  locally because its control ID is also used by the confirmation box.
- **AUTOMATED TESTED.** The focused probe found 19 failures in 25 before the
  correction. All 25 passed after it. The Release x86 build passed and the
  installed binary matches SHA-256
  `78697CD0E084640DCA7D3BCE10D2833CF77BCADCDA6D04F59618CB8DA09368D4`.
  Logs are in `build/temporary/client-build/audit-m05/`.
- **CLIENT-TESTED pending.** Open a confirmation while chat has focus.
  Type unrelated keys and cancel. Verify the chat draft and the next input.
  Check both keyboard modes and the OK-only notice during character selection.

#### M06. Insert sends a field request during character selection

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Keep Insert in the field.
  Character selection keeps its normal UI dispatch.
- **STATICALLY VERIFIED.** The client time query uses `0x334`. The server
  rejects that opcode during character selection. See the
  [phase check](../SOURCE/SERVER/internal/game/security.go#L67).
- **AUTOMATED TESTED.** The selection case failed before the change.
  Both the selection and field cases passed after it.
- **CLIENT-TESTED pending.** Press Insert during selection and in the field.

#### M07. Submitted whispers and commands remain in the chat editor

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Clear the editor on local
  success or transport acceptance. Retain rejected and composing text.
  See the [chat contract](client/port-748.md#field-shortcuts-and-chat-submission).
- **STATICALLY VERIFIED.** Normal, prefixed, whisper and command paths use
  the transport result. Delayed commands clear only a matching draft.
  The reply alias and destination history keep their existing format.
- **AUTOMATED TESTED.** Eighteen of 24 M07 checks failed before the change.
  All 24 passed after it. The two affected existing source assertions passed.
- **CLIENT-TESTED pending.** Send a whisper and a reply, then check the editor
  and recipient history. Check a rejected send and a delayed command.

The Release x86 build passed. The installed `WYD.exe` matches SHA-256
`FFAD9897FAE1014A1A2E8BC7F5E06FAA61CFAF56397D942977835C473960CA8E`.
Logs are in `build/temporary/client-build/audit-m06-m07/`.

#### M08. Artisans and commerce share an active Carry grid

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Close the previous panel before
  the next panel sets the Carry mode. See the
  [ownership contract](client/port-748.md#inventory-window-ownership).
- **STATICALLY VERIFIED.** Each visible peer uses its own close path.
  A hidden shop close preserves the active grid. Artisan staging requires
  the Carry mode of the visible artisan.
- **AUTOMATED TESTED.** The focused scene probe failed 75 of 106 checks
  before the change and passed all 106 afterward. It used source methods
  with stub controls for both transition directions, cleanup, and late
  closes. The six affected source-contract checks also passed.
- **CLIENT-TESTED pending.** Switch between an artisan with staged items
  and a trade. Repeat with AutoTrade, Cargo, a merchant, and Hell Gate.
  Verify that the previous panel closes and the new one accepts items.

The Release x86 build passed. The installed `WYD.exe` matches SHA-256
`9EEF8E28EC7B48D76CD7D06B3CB73229845A0CD44E088A51EBE1A64C09DDEBE9`.
Logs are in `build/temporary/client-build/audit-m08/`.

#### M09. Field window closure can leave pending input

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Escape cancels the active
  quantity prompt before closing a background panel. Mouse Cancel and
  parent closure use the same cleanup. See the
  [focus contract](client/port-748.md#confirmation-keyboard-focus).
- **STATICALLY VERIFIED.** Cancel clears the active selection, prompt
  background, edit composition, and focus. Successful AutoTrade listings
  keep their tint. Stock shop and Hell Gate close their own confirmations.
- **AUTOMATED TESTED.** Eleven of 13 focused checks failed before the change.
  All 13 passed afterward with source methods and stub controls. Nine focused
  source checks and the Release x86 build passed.
- **CLIENT-TESTED pending.** Open a split or price prompt. Hold Escape and
  check that the item and editor reset while the parent stays open. Press
  Escape again to close the parent. Check the merchant and Hell Gate dialogs.

The installed `WYD.exe` matches SHA-256
`9C65C9E0A3E2556A4024D7D146D47FCEBF3DEE3B3D5BEAC032F0CAB3ED6DD9B1`.
Logs are in `build/temporary/client-build/audit-m09/`.

#### M10. Resizing chat moves the scrollbar hit area away from the track

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Keep the bar width and anchor
  on resize. Use the edge of each arrow and the thumb size for scrolling.
  See [UI2 vertical scrollbar](client/port-748.md#ui2-vertical-scrollbar-2026-10-13).
- **STATICALLY VERIFIED.** The visible arrow and track bounds own drag input.
  The list yields those hits to its scrollbar. The wheel keeps its camera path.
- **AUTOMATED TESTED.** A focused probe with source methods and stub controls
  passed 43 of 300 checks before the correction and 300 afterward. It covered
  both UI modes, five scales, resize, drag endpoints, arrows, and outside hits.
  Another 33 focused checks, Release x86, and both D3D11 WARP gates passed.
- **CLIENT-TESTED pending.** Resize chat with `+`, scroll from end to end,
  test both arrows, and click beside the bar. Check camera zoom with the wheel.

The installed `WYD.exe` matches SHA-256
`61BBA9A2507290C391286895B95996326C4A7A7DD78F7FAB4555C1E6C2B25D79`.
Logs are in `build/temporary/client-build/audit-m10/`.

#### M11. Floating effects remain active after their field enters the cache

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Detach the lotus and water effects
  with their field. Restore them to the scene effect list on a cache hit.
  See [field cache](client/performance-and-visuals-plan.md#2-field-loading---implemented).
- **STATICALLY VERIFIED.** `TMFloat` retains both effects and releases them on
  destruction. Cache hits reuse the same nodes in load order. The neighbor
  and warp paths restore effects after the object container joins the scene.
- **AUTOMATED TESTED.** The focused probe used source lifecycle methods,
  scene tree links, and renderer stubs. It passed 15 of 40 checks before the
  correction and 40 afterward. It covered repeated visits, warp, eviction,
  cache disabled, rejection, and destruction. Release x86 and both WARP
  gates passed.
- **CLIENT-TESTED pending.** Leave and revisit a field with lotus or water
  effects. Check the effect positions and draw order across the boundary.

The installed `WYD.exe` matches SHA-256
`ADB28DD406CA518FB72EE479C98AD2A73008A4EA68350646FD33B8FD6CF122CD`.
Logs are in `build/temporary/client-build/audit-m11/`.

#### M12. Culling stops the orbital effect lifecycle

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Check the lifetime before visibility.
  Update the orbit and its billboard before testing the current position.
  See [rotating effects](client/performance-and-visuals-plan.md#native-rings-shields-and-rotating-effects-2026-11-26).
- **STATICALLY VERIFIED.** The actor can suppress both draws for the current
  frame. The next update checks the new position and visual settings.
  Hidden emissions do not accumulate. Persistent effects retain zero lifetime.
- **AUTOMATED TESTED.** The focused probe used production orbit, visibility,
  and cleanup methods with graphics stubs. It passed eight of 20 checks
  before the correction and all 20 afterward. It covered reentry, expiry,
  effect options, billboard position, and cleanup. Release x86 and both
  WARP gates passed.
- **CLIENT-TESTED pending.** Move an actor with Soul or rotating bones across
  the camera edge. Toggle effects and buffs. Check that the orbit and its
  billboard return together and that a timed Hunter effect expires offscreen.

The installed `WYD.exe` matches SHA-256
`08184E47FDAB2024ABFAA1CCC1B2C1C7584CB150CBEE5016B7159EC44FCF1A00`.
Logs are in `build/temporary/client-build/audit-m12/`.

#### M13. Retiring actors occupy skill target slots

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Reject retiring actors before
  manual or automatic selection, area priority, and secondary target writes.
  See [target identity](client/port-748.md#combat-target-identity-during-actor-retirement).
- **STATICALLY VERIFIED.** Skip the invalid full-width ID before conversion
  to `TargetID`. A real ID of 65535 remains valid. Keep resurrection identities,
  ground and caster markers, and all attack envelope sizes.
- **AUTOMATED TESTED.** Production selection and collector code ran with scene
  and geometry stubs. The primary and area probe passed 16 of 76 checks before
  the correction and all 76 afterward. Secondary selection passed two of six
  before and all six afterward. Release x86 passed.
- **CLIENT-TESTED pending.** Cast area and cone skills manually and with C.C.
  near a retiring actor and a valid target. Check resurrection on a registered
  corpse and a ground cast with no actor selected.

The installed `WYD.exe` matches SHA-256
`D9DB1945FAD723936F7BCBD7802AB790CEC255D615882B9C764E852EEE822DE8`.
Logs are in `build/temporary/client-build/audit-m13/`.

#### M14. Silent removal leaves or animates the old actor

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Retire remote actors on removal
  type 3 before portal or death handling. See the [reentry contract](client/port-748.md#silent-actor-removal-and-reentry).
- **STATICALLY VERIFIED.** [The handler](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L719)
  clears actor references and removes the ID from lookup before deferred deletion.
  The next creation can reuse the ID. Type 3 leaves the local actor in place.
- **AUTOMATED TESTED.** The probe ran production removal, lookup, and tree
  cleanup with scene and effect stubs. It passed 42 of 66 checks before the
  correction and all 66 afterward. The incremental Release x86 build passed.
- **CLIENT-TESTED pending.** Observe revival with two clients. Check that the
  corpse disappears without a portal and the living actor appears once. Check
  an observer who remains outside the new position's range.

The installed `WYD.exe` matches SHA-256
`3AD70B4574570E56B23683984CA0FA514EE8BD94B369F9769A0559DF8B674B26`.
Logs are in `build/temporary/client-build/audit-m14/`.

#### M15. Actor attachments reappear after effect hiding

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Apply the [attachment policy](client/port-748.md#actor-attachment-visibility)
  when the effect draws or emits particles.
- **STATICALLY VERIFIED.** Draw-time culling could replace the actor's visibility
  decision. The [skin effect](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSkinMesh.cpp#L176)
  checks its role. [Attached butterflies](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMButterFly.cpp#L130)
  check the actor policy. Shadow familiar cleanup and unrelated effects keep their paths.
- **AUTOMATED TESTED.** The focused probe passed 68 of 131 checks before the
  correction and all 131 afterward. It used production gates with draw stubs.
  Release x86 and both Direct3D 11 WARP gates passed.
- **CLIENT-TESTED pending.** Observe Shadow and its reveal from two clients.
  Toggle buff visuals while the protector and butterflies are present. Check
  that attachments resume when their condition clears.

The installed `WYD.exe` matches SHA-256
`4BF499EE87D488C081D110C2F822BF7D8E78DB84D24247D3413FF31E46C85238`.
Logs are in `build/temporary/client-build/audit-m15/`.

#### M16. Movement and automatic attacks mispredict physical attacks

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Stage the critical cursor until
  the send accepts the attack. Use the Spectral Force bit in the local copy.
  See the [physical prediction contract](client/port-748.md#local-physical-attack-prediction).
- **STATICALLY VERIFIED.** The [local copy](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp#L34)
  can include an eligible neutral Iron Spear target. The request keeps its
  existing envelope and secondary target. The server still selects real hits.
- **AUTOMATED TESTED.** Production attack send and preview blocks passed
  268 of 318 checks before the correction and all 318 afterward. The 48
  captured requests matched byte for byte at the send boundary. Release x86 passed.
- **CLIENT-TESTED pending.** Compare Spectral Force and Iron Spear during
  movement and C.C. Check the server's hit feedback against the local visual.

The installed `WYD.exe` matches SHA-256
`F06E04AF6FA12E97186EA94A34F2EC7E75AAE80D3FCA087BC8E20AB269EF1654`.
Logs are in `build/temporary/client-build/audit-m16/`.

#### B01. The close gate expires early when server time wraps

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. The [window handler](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp#L559)
  uses the same elapsed-time arithmetic as field countdowns.
- **STATICALLY VERIFIED.** The gate still delays close before 3000 ms and
  allows it at 3000 ms. Keep the acknowledgement and five-second fallback.
  See the [window close timing contract](client/port-748.md#window-close-timing-in-the-field).
- **AUTOMATED TESTED.** The production window handler with timer, network,
  and window stubs passed 12 of 14 checks before and all 14 after the change.
  The incremental Release x86 build passed.
- **CLIENT-TESTED pending.** Close the game window in the field and observe
  the normal confirmation or fallback.

The installed `WYD.exe` matches SHA-256
`83E53FA5D81A2FBA0BD03F6513FCC53FECF01FE73B92DA0ADDF12483810C7636`.
Logs are in `build/temporary/client-build/audit-b01/`.

#### B02. Active login disconnect leaves the retry controls disabled

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. The [login scene](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L738)
  enables OK and the password field as soon as an active attempt disconnects.
- **STATICALLY VERIFIED.** Reuse the connection failure message. The socket
  event path still checks stream ownership. A retired scene cannot resolve
  the active attempt. The authentication deadline keeps its own outcome.
- **AUTOMATED TESTED.** The focused callback probe passed seven of 13 checks
  before the change and all 13 afterward. It used the production attempt and
  event policies with UI stubs. The incremental Release x86 build passed.
- **CLIENT-TESTED pending.** Retry immediately after a channel closes during
  login. Check that OK and the password field are available.

The installed `WYD.exe` matches SHA-256
`4D5A92554A6B1BB8730701871D2881E60E9DFA00877C1786E1E19D34BFA013B3`.
Logs are in `build/temporary/client-build/audit-b02/`.

#### B03. Fairy shortcut offers a sale with no merchant

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Remove the unfulfillable sale
  confirmation from the default inventory grid. [Item shortcut contract](client/inventory-stack-and-cp-contract.md#item-mouse-shortcuts--october-18-2026).
- **STATICALLY VERIFIED.** The old action cleared the merchant ID. Quoted
  sales require a valid merchant and a Carry slot. Merchant sale controls
  still use `GRID_SELL`. Warehouse and equipment shortcuts keep their routes.
- **AUTOMATED TESTED.** The default-grid release probe passed 17 of 21
  checks before the change and all 21 afterward. It used production shortcut
  decisions with grid stubs. The incremental Release x86 build passed.
- **CLIENT-TESTED pending.** Try Shift + right click with a fairy and the
  warehouse closed. Check the normal sale when a merchant is open.

The installed `WYD.exe` matches SHA-256
`D2C8698DEC8A658FA73E440228ABBF01C19EBB35ED9DC4650498C3260CDA3262`.
Logs are in `build/temporary/client-build/audit-b03/`.

#### B04. Item tooltips disagree with item state and equipment rules

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Draw the critical bonus in opaque
  white. Show the current incubation delay or the ready message once per egg.
  Follow the evolution bypass and use the equip validator's offhand arithmetic.
  [Item tooltip contract](client/port-748.md#item-tooltip-state-and-requirements).
- **STATICALLY VERIFIED.** Read egg delay from the instance effect that the
  server writes. Share the existing client offhand calculation with the
  tooltip. The authoritative server rules and wire values remain the same.
- **AUTOMATED TESTED.** The focused probe passed 24 of 40 checks before the
  correction and all 40 afterward. Release x86 and both D3D11 WARP gates passed.
- **CLIENT-TESTED pending.** Hover over an incubating egg, a ready egg, and a
  weapon with critical bonus. Check the offhand text before and after evolution.

The installed `WYD.exe` matches SHA-256
`67717AC6FE1BE5574A47D2E8B225E78543617DA4CAECB1380CCAAF1A421CD630`.
Logs are in `build/temporary/client-build/audit-b04/`.

#### B05. Hell Gate Store accepts OK without a selection

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Open confirmation only for a
  visible store with an NPC target and one of the four purchase options.
  [Hell Gate store contract](protocol/hell-gate-store.md#native-client-flow).
- **STATICALLY VERIFIED.** M08 already closed Cargo through `CloseInventoryPeers`
  and kept Carry visible. The four purchase mappings and packet remain the same.
- **AUTOMATED TESTED.** The OK probe passed five of 12 checks before the fix
  and all 12 afterward. A separate probe passed both Cargo visibility cases.
  The incremental Release x86 build passed.
- **CLIENT-TESTED pending.** Open the store with Cargo open. Press OK before
  and after selection. Cancel the prompt and check that Carry stays available.

The installed `WYD.exe` matches SHA-256
`CD1907FBA3A26BBD72DAB6280F61CB9D202BFCAA5ECC3E959EEE80E2E017B661`.
Logs are in `build/temporary/client-build/audit-b05/`.

#### B06. Auto-trade price can apply to a replacement Cargo item

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Resolve the marked Cargo visual
  before parsing the price. Close the prompt and clear focus when the item
  is missing or replaced. [Auto-trade contract](client/port-748.md#auto-trade-visual-ownership).
- **STATICALLY VERIFIED.** The previous code already closed the prompt for an
  empty slot and valid price. A replacement in the same slot could receive
  that price. Cancel now restores only the visual marked by the prompt.
- **AUTOMATED TESTED.** The focused probe passed four of ten checks before the
  fix and all ten afterward. It covered missing items, replacement with equal
  or different bytes, focus, accepted prices, and rejected offer insertion.
  Both revised source checks and the incremental Release x86 build passed.
- **CLIENT-TESTED pending.** Select a timed Cargo item. Let it expire during
  the price prompt, then press OK. Confirm that another item cannot inherit
  the price.

The installed `WYD.exe` matches SHA-256
`5569B31653A8821EFCCA5EAA5A9D3F941CEE0B6EE48547D7C620898661348145`.
Logs are in `build/temporary/client-build/audit-b06/`.

#### B07. Freyja sends a generic notice over the donation prompt

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Accept the opening click for the
  live Rune Track +6 donation NPC without sending the generic notice.
  [Rune Track contract](server/rune-track.md#explicit-compatibility-adaptations).
- **STATICALLY VERIFIED.** The NPC handler still validates visibility and
  distance, closes trade, and clears previous service contexts. The client
  still opens the prompt. The amount request retains its existing rules.
- **AUTOMATED TESTED.** The native `0x28B` regression failed before the fix
  and passed afterward. It covered a reciprocal trade, repeated clicks,
  prior contexts, range, runtime, and the public fallback. Server build and
  `go vet ./internal/game` passed.
- **CLIENT-TESTED pending.** Click Freyja in Rune Track +6 preparation and
  check for a single amount prompt. The fix requires a server update.

Logs are in `build/temporary/client-build/audit-b07/`.

#### B08. Cache cleanup cadence fails at clock wrap

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Subtract the last sweep tick from
  the current unsigned tick. [Cache timing](client/performance-and-visuals-plan.md#client-resource-cleanup-intervals).
- **STATICALLY VERIFIED.** Texture sweeps still wait 900 ms. Common mesh
  sweeps still wait 1,200 ms. Each entry keeps its own age and lifetime rule.
- **AUTOMATED TESTED.** Both production methods passed eight of 12 checks
  before the correction and all 12 afterward. The probe covered early and
  delayed eviction across wrap and verified retention at the age boundary.
  The incremental Release x86 build passed. WARP gates do not execute these
  two methods. The probe uses a synthetic clock and resource doubles.
- **CLIENT-TESTED pending.** Observe resources in a live session across a
  `timeGetTime()` wrap.

The installed `WYD.exe` matches SHA-256
`A5E0B729EC8936F8AE66A838778A471BE3F655CDAF6F17216B9C3D198323B7AD`.
Logs are in `build/temporary/client-build/audit-b08/`.

#### B09. Wide text exceeds its font atlas

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Allocate a temporary wider GDI
  bitmap only for a run that requires it. Use the uploaded width in the UVs.
  [Font raster contract](client/port-748.md#font-raster-width).
- **STATICALLY VERIFIED.** Keep the existing line breaks and UI bounds.
  Preserve the global sampler and restore the shared bitmap after wide draws.
- **AUTOMATED TESTED.** GDI measured a 1,848-pixel run for a 1,024-pixel base
  atlas. The WARP probe passed five of nine checks before the fix and all nine
  afterward. The probe read back glyphs beyond the previous width. Both WARP
  gates, the revised source-contract check, and Release x86 passed.
- **CLIENT-TESTED pending.** Check a wide font at high UI scale, including
  bounded captions and a two-line field message.

The installed `WYD.exe` matches SHA-256
`FA1BA477D2CCF9B349CF8D6758876B0942E08394E8D8FDF1CB3318E4A058343F`.
Logs are in `build/temporary/client-build/audit-b09/`.

#### B10. Remote arrival effect uses raw terrain height

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Convert the remote arrival sample
  to world units before creating `TMEffectLevelUp`. [Arrival height](client/port-748.md#arrival-effect-height).
- **STATICALLY VERIFIED.** Keep the actor's positioning, local Warp resample,
  and Judgement offset. The `0x366` server `ActionStop` packet is unchanged.
- **AUTOMATED TESTED.** The focused probe passed eight of ten checks before
  and all ten afterward. It covered signed terrain values, local Warp,
  Judgement, Illusion, and hidden actors. Release x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Observe another player arriving on uneven terrain.

The installed `WYD.exe` matches SHA-256
`66DA4D1C2C7632A8EDD805D69731DA71D241E10B80094AB3005C8D27E6BC1C7A`.
Logs are in `build/temporary/client-build/audit-b10/`.

#### B11. Closed Kefra passage still offers travel

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Use the replicated passage state
  for the Uxmal confirmation. [Passage contract](protocol/kefra-portal.md#passage-confirmation).
- **STATICALLY VERIFIED.** The prompt waits for a valid open snapshot, like
  the visual. A closed snapshot cancels only that passage confirmation.
  The server remains authoritative for the request and price.
- **AUTOMATED TESTED.** The focused probe passed six of nine checks before
  the fix and all nine afterward. It covered the whole block, open and reset
  snapshots, neighboring portals, and unrelated confirmations. Release x86 passed.
- **CLIENT-TESTED pending.** Check the passage before defeat, after defeat,
  and when a reset arrives with the confirmation open.

The installed `WYD.exe` matches SHA-256
`6FF9F81C18CCE6D87CF2CFBA959DF64D63E5CAF942A15877283A5B9F1CE299BE`.
Logs are in `build/temporary/client-build/audit-b11/`.

#### B12. Local actor loses its ground shade after revival

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Share the shade initializer between
  creation and the local positive-HP revival transition.
  [Ground shade contract](client/port-748.md#ground-shade-after-revival).
- **STATICALLY VERIFIED.** Death clears the shade. Revival initializes only a
  missing shade at the actor position. Observer replacement and frame visibility
  follow their existing paths.
- **AUTOMATED TESTED.** The focused probe passed nine of 13 checks before the
  fix and all 13 afterward. It covered repeated death and revival, mounted shade,
  observer updates, special skins, and suppression. Both D3D11 WARP gates and
  Release x86 passed.
- **CLIENT-TESTED pending.** Check the ground shade after repeated death and
  revival with and without a mount. Compare the owner and observer views.

The installed `WYD.exe` matches SHA-256
`A9B294C95E7A48AC1781EC7BA767095AF92793964566BBBEDF564CF8271D23EC`.
Logs are in `build/temporary/client-build/audit-b12/`.

#### B13. Extraction particles lose the weapon height

- **Superseded on 2026-12-02.** The 7.48 game has Discount (83) and Bargain
  (84). The later-version Extraction action is disabled. The original particle
  validation below remains historical. See [client QA follow-up](#client-qa-follow-up--2026-12-02).

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Seed the gold particle trajectory
  from the weapon emission point. [Particle contract](client/port-748.md#extraction-particles).
- **STATICALLY VERIFIED.** Particle type 1 reads its starting height on each
  update. The shared integrator and extraction request path were untouched.
- **AUTOMATED TESTED.** The focused emitter and integrator probe passed seven
  of ten checks before the fix and all ten afterward. It checked first-frame
  height, descent, scatter, hide effects, and expiration. The Release x86 build
  and D3D11 render and field WARP gates passed.
- **CLIENT-TESTED pending.** Confirm the gold particles start at the weapon
  during Extraction (83) and disappear after their normal lifetime.

The installed `WYD.exe` matches SHA-256
`120553FF45E010460AABA543814F1154585D0DAF55F4A8E7AE34B28EF5377FCB`.
Logs are in `build/temporary/client-build/audit-b13/`.

#### B15. Mounted Dodge afterimages use rider scale and timing

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Use the rendered mount scale and
  frame interval in both Dodge paths. [Dodge contract](client/port-748.md#dodge-afterimages).
- **STATICALLY VERIFIED.** The movement trail and effect 89 use the mounted
  model, look, clip, scale, and frame interval. Each path keeps its original
  motion type, placement, and lifetime.
- **AUTOMATED TESTED.** The focused probe passed eight of 13 checks before the
  fix and all 13 afterward. It checked both Dodge paths, standard and imported
  mounts, rider fallback, and emission timing. The Release x86 build and both
  D3D11 WARP gates passed.
- **CLIENT-TESTED pending.** Cast Dodge and move while it is active. Compare
  the mount silhouette on standard and imported mounts, then check on foot.

The installed `WYD.exe` matches SHA-256
`E2B6B3CC13A7BCE33235768096FB352A7845AA90035892C9A1F10738098A29FF`.
Logs are in `build/temporary/client-build/audit-b15/`.

#### Remaining observations

The 34 confirmed audit items have corrections and automated evidence.
Gameplay acceptance remains pending where recorded in each entry.

| ID | Disposition |
| --- | --- |
| B14 | **Latent.** The Kefra branch writes a destination on the attacker. No reachable effect that uses this destination was confirmed for Kefra. [Destination assignment](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L1723) |
| V01 | **Observation pending.** Compare background music during track and scene changes with the window active and inactive. [Music playback](../SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp#L353) |
| V02 | **Observation pending.** Confirm an audio notification can reach the graph during release. [Notification registration](../SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp#L108) |

### Helper reopening and mounted effect 88 — 2026-12-02

| Finding | Disposition |
| --- | --- |
| The main menu reopens an empty Helper after closing Drop Search or Party Manager. | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Send the menu action through the keyboard toggle. It selects the first page on open and clears extension state on close. [Menu handler](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L2388) |
| Mounted Snick Attack (effect 88) applies the rider's clip and frame interval to each mount afterimage. | **Corrected.** `MODERNIZACAO_COMPATIVEL`. Use the active mount's clip and frame interval when the afterimage uses the mount mesh. On foot, keep the existing body clip and frame interval. [Effect dispatch](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L2028) |

- **STATICALLY VERIFIED.** Native `WYDoriginal.exe` (SHA-256
  `B545EA104DE50641E820F00B6BC54E4B2B14583ED75C7DCEC06F50BA5042619C`)
  checks for effect 88 at `0x50BD1C`. It copies the mount model and look at
  `0x50BED0–0x50BF32` but selects the rider's clip and timing at
  `0x50C04F–0x50C0C1`. The defect predates the DX11 port.
- **AUTOMATED TESTED.** Both new source regressions failed before the fix and
  passed after it. The focused UI and human-state suites, incremental Release
  x86 build, and both D3D11 WARP gates passed.
- **CLIENT-TESTED pending.** Close and reopen the Helper from each extension
  with the main menu. Cast Snick Attack while mounted and inspect the afterimages.

Installed `SOURCE/CLIENT/client748/WYD.exe` with verified SHA-256
`61C64EB4EAB5F5268A0A68856F5044188C2136B8EDD2B63C1533AD3F007A17A3`.
Logs are in `build/temporary/client-build/helper-mounted88-2026-12-02/`.

### Local visual acceptance setup — 2026-12-02

- **STATICALLY VERIFIED.** Load the optional [visual test spawns](../SOURCE/SERVER/data/spawns/NPCGenerVisualQA.txt)
  with `-gener-extra`. It adds [QAVisual](../SOURCE/SERVER/data/npcs/QAVisual.json)
  in Armia and a [Snow Queen target](../SOURCE/SERVER/data/npcs/QAQueen.json).
  The server does not load these spawns in its default configuration.
- **AUTOMATED TESTED.** The NPC and generator tests passed. On both local
  channels backed by the same isolated PostgreSQL database, the probe entered
  the world and received all 27 shop listings at (2092, 2101).
  A purchase on channel 1 delivered the KR Griffin to inventory.
  See `build/visual-qa-748/shop-probe-active.log` and `shop-purchase.log`.
- **CLIENT-TESTED (owner acceptance).** The owner approved the local visual
  round and requested one change to the starter rewards. The report does not
  identify the channels or list individual scenarios. The QA copy matches the
  Helper and mounted effect 88 candidate above.
- **Starter reward correction** (`MODERNIZACAO_COMPATIVEL`). The
  [starter reward set](server/data-layout.md#account-bound-quest-rewards)
  uses an account-bound Gold Angel for 24 equipped hours. Registration
  inserts the set once in the account's shared Cargo.
- **AUTOMATED TESTED.** PostgreSQL kept one set after concurrent web
  registrations. The restricted role could not inject different items.
  The game test confirmed the Gold Angel's timer, binding, and eligible
  loot grouping. See `build/visual-qa-748/starter-cargo-postgres-final.log`
  and `starter-cargo-effects.log`.
- **AUTOMATED TESTED on the VPS.** The 48202 release returned one starter set
  through the game protocol. Both characters shared the same items after
  relogin on channel 2. [Patch 48202 evidence](../.agents/research/release-history.md#patch-48202)

### Armia portal lights — 2026-12-02

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Armia's portal has four
  violet light objects of type 503. At player position (2102, 2099), the
  reported glow disappears while the teleport remains visible. Map lights
  of types 501 through 503 now bypass the ground camera bounds and use DX11
  quad clipping. The sector and distance draw limits still apply.
- **AUTOMATED TESTED.** Release x86 build, the map-light source regression,
  and both DX11 WARP gates passed for SHA-256
  `CD94FD3EED5ABC19BC0E666C208337EEE1FA5FAE65AFA1E2EEF0A071A4953AE6`.
  See `build/temporary/client-build/armia-map-lights.log`.
- The replacement uses the [shared field effect visibility](#shared-field-effect-visibility--2026-12-02).

### Shared field effect visibility — 2026-12-02

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Projectiles, trails,
  billboards, mesh effects, projected ground effects, and explosion
  emitters use a common camera test. It includes the effect bounds and
  follows the fog depth adjusted by zoom. The minimum depth is 45 world units.
  Map lights now use this path. Weather and effects tied to an actor use
  their existing visibility rules.
- **AUTOMATED TESTED.** The range cases cover both Armia coordinates, distant
  effects inside the view, and effects outside the camera. Both DX11 WARP
  gates passed. The QA shortcut uses the installed Release x86 build with
  SHA-256 `90A3E7B1D5F762C6E5008428B28F94809825FAFF4678F5DE19CFA192F3938171`.
  See `build/temporary/client-build/field-effect-range-final.log`.
- **CLIENT-TESTED pending.** Check the portal between (2102, 2099) and
  (2104, 2099). Check moving and ground effects at both edges and at distant
  points within the camera view.

### Combat visuals — 2026-12-01

| Report | Disposition | Client acceptance pending |
| --- | --- | --- |
| Thorn Wall (Vinha) shows the wrong light. | `PARIDADE_NATIVA`. Face the cast tile. Restore the fading character, light and shade to Resurrection (99). | Cast Thorn Wall on several tiles. Check the vine spawn and facing from the caster and observer. Verify Resurrection at the target. |
| A melee impact shows repeated arcs at different angles. | `PARIDADE_NATIVA`. Use one native 100 ms emission timer for both hands. | Check landed hits and misses with one weapon and two weapons. Compare playback from the defender and observer. |
| Recovery and other buffs stop the cast gesture early. | `MODERNIZACAO_COMPATIVEL`. Suppress equipment packets on ordinary support casts and buff expiry. Preserve equipment updates for form changes and form expiry. | Cast Recovery on self and an ally. Apply and refresh a buff during another actor's cast. Check the full gesture, HP, buff duration, form change, and expiry. |

- **STATICALLY VERIFIED.** The [effects matrix](client/effects-compatibility-matrix.md#combat-and-world-effects-audit-2026-11-09)
  records the native call sites and the server-to-client pose reset.
- **AUTOMATED TESTED.** Go packet tests cover owner and observer delivery on
  Recovery, Aura of Life, and form application, refresh, and expiry. The tests
  detect 12 unexpected equipment deliveries with the original send rules.
  The Release x86 build passed the architecture and both WARP DX11 gates.
  The full Go suite passed with `-p 1` after PostgreSQL sessions closed during
  the parallel run. `go vet ./...` passed.
  The logs are in `build/temporary/client-build/combat-visual-fixes/`.
- **CLIENT-TESTED.** Pending. The Windows client and Go server candidates
  were built locally. The installed client and running server were left as found.

### BUG-016 — Character creation name alignment

2026-12-01. Classification for this correction: `MODERNIZACAO_COMPATIVEL`.

- **STATICALLY VERIFIED.** The creation scene moved control 4626 left while
  `NewCharacter2.wyt` draws the box on the right. Match the edit rectangle to
  the texture at (104, 331), with a size of 116 by 15 UI pixels. Text and mouse
  focus use that rectangle. Keep the localized caption above the box.
- **AUTOMATED TESTED.** The selection regression checks the rectangle and
  the 13-character limit. Windows GDI measurements checked short names and
  wide 13-letter names with the caret at six UI scales. The Release build
  passed both WARP gates. Logs are in
  `build/temporary/client-build/bug-016-build.log` and
  `build/temporary/client-build/bug-016-layout.log`.
- **CLIENT-TESTED.** Pending EN/PT visual and click acceptance in the
  character creation scene.

### BUG-001 — Attacker HIT/MISS feedback

- Report: the defender sees hit/miss feedback, but the attacker does not see it
  correctly.
- Findings: authoritative physical and skill result builders already clear
  `FlagLocal`. The client preserves negative MISS sentinels when reading wide
  damage and permits floating feedback for the local attacker and target.
  The server view helpers include an eligible attacker who has the target in
  visibility; the same result packet is sent to other eligible observers.
  Neither a local-flag change nor a speculative broadcast is a supported fix.
- Re-checked 2026-10-20: player-versus-mob and PvP misses go to the whole view
  (attacker included) as `0x39D/52` with `FlagLocal=0` and `Dam[0]=-3`; skill
  misses use the same sentinel. The client's `ApplyTargetedAttackHits` draws
  "miss" for a local attacker when `FlagLocal=0`. Monster misses against a
  player are sent as zero damage and draw no text by design. No static defect
  remains; a capture of one failing case (attack type, skill, target type,
  attacker/target positions) is needed.
- Next check: follow one actual result packet through delivery, target lookup,
  floating-text creation and rendering on both participants.
- Acceptance: attacker and target see the correct result for hits and misses,
  without duplicates or changing damage. Check a nearby observer separately
  against the established visibility policy.

### BUG-002 — Noatun gate state and collision

- Report: the gate closes unexpectedly and prevents normal return to town.
- Findings: no automatic close writer was found in the inspected server
  lifecycle. Castle key IDs 15/16 initialize open; client creation and
  incremental updates use different state encodings. The native 7.48 gate
  frame also closes locally when the *movement target* is over 33 tiles away,
  even if the player and gate are still adjacent. WYD-Go item visibility follows
  actual position at 32 tiles, so it need not resend an object closed this way.
  The client source now leaves gate state and collision to server packets and
  visibility removal. This is an intentional `MODERNIZACAO_COMPATIVEL`, not a
  native-parity claim. See the [gate evidence record](../.agents/research/client748/flows/gameplay/gate-target-distance-closure.md).
- Validation: `Build-Client.ps1 -NoDeploy` passed, including the source contract
  check; candidate SHA-256 is
  `A4C78CFA74786F6A9573B5887A09D73DDE37888873BB4A80E3A1F6AF3C40A5FC`.
  The installed `SOURCE/CLIENT/client748/WYD.exe` is still a different build
  (`B20510B20D34651D206C72340B96D2B7314D56B19072AC25678D37183889DE3D`).
- Next check: in the exact installed candidate test a distant click while
  beside an open gate, actual view exit
  and reentry, relogin, and a legitimate war-related close. If it still fails,
  capture server gate state, client state, packets, and collision mask.
- Acceptance: the gate's presentation and passability agree with authoritative
  state, including after leaving/reentering view and reconnecting. Intended
  war-related closures must remain intact.

### BUG-003 — Hell Gate population visibility

- Report: killing the entry spider produces a remaining-monster counter, but
  searching the entrance finds no monsters and the internal portals do nothing.
- Confirmed causes: the entry and arena are disconnected terrain components;
  walkable spawn coordinates alone did not establish reachability. The client
  also ignored portal tiles absent from its named portal table. The former
  encounter skipped corridor bosses, used four minutes for both admission and
  combat, and finished by clearing a wave around `Aki` instead of defending Dionys.
- Native boundary: the 7.48 `FUN_004776c3` uses generic message row 43 for an
  unknown portal index; confirmation `FUN_004640e5` sends the ordinary 16-byte
  `0x290` request with zero reserved data. The client now follows that prompt
  path with bounded table reads. See the [portal evidence record](../.agents/research/client748/flows/transport/hell-gate-portals.md).
  This bounded prompt change is `PARIDADE_NATIVA`, with compatibility-safe
  guards. It does not establish native parity for the whole event.
- Encounter research: the [official Hell Zone guide](https://feedback.kersef.com/pt-br/knowledge-bases/21/articles/46666-hell-zone)
  describes preparation, three corridor bosses, four rooms, a selected Lich and
  protecting Dionys until the deadline. The official KR notices
  [1071](https://www.wyd2.co.kr/news/news_view.asp?cIdx=1071&nK=notice) and
  [1160](https://www.wyd2.co.kr/news/news_view.asp?cIdx=1160&nK=notice) address
  opening times and Dionys health, not a complete historical 7.48 encounter.
  None establishes the exact timers, populations, HP or reward used here.
- Explicit owner choices: twenty minutes total, including two minutes of
  preparation and eighteen active minutes; 10,000,000 completion EXP per eligible
  connected participant, subject to normal progression caps. Existing minute-0/30
  scheduling and ticket IDs 3328/3329 remain compatible. The guide's individual
  admission requirement is not proof that the existing party-ticket contract
  should be removed; that contract is preserved, not claimed as native parity.
- Published version-2 server reconstruction (`MODERNIZACAO_COMPATIVEL`, unchanged wire):
  version-2 configuration, three server-selected corridor bosses, four rooms of
  nine guards, one Lich per cleared room, and a single server-selected correct
  Lich. An incorrect boss/Lich does not permanently lock the remaining route.
  Three authoritative entrance portals become usable after the correct corridor
  boss dies. Destinations are reachable arena tiles and cannot cross instances.
  Dionys must remain alive until the absolute deadline; thirty attackers are
  replenished when cleared, without healing him. His death fails the encounter.
- Dedicated data: fifteen instance-only `NPCGener/HellGate.txt` blocks and five
  definitions: `HG_Spider`, `HG_Corridor`, `HG_Skeleton`, `HG_Lich`, `HG_Dionys`.
  Generator selectors, bounded placement, wire-name limits and native terrain
  reachability are checked. Occupying Dionys's anchor relocates him nearby
  without overlapping a player or crossing a wall. Persisted loader keys and
  `tipo` values are retained for compatibility.
- Balance is a project choice, not a native constant: the owner subsequently
  requested 400,000 HP for the entry spider, every corridor boss and every
  Lich; both maximum and initial HP now use that value. The owner's 10,000
  average magical damage means damage per cast, not DPS. The owner clarified a rotation of
  different spells every 900 milliseconds, not repeated use of one skill
  every six seconds. With an immediate first cast, each boss requires forty
  casts and approximately 35.1 seconds. This estimate does not change server
  attack intervals or individual skill cooldowns.
  Faster spell rotation, actual mana, resistance and movement can change those
  times. The worst random selection requires eight bosses including the entry
  spider (three corridors and four Liches), approximately 280.8 seconds of
  boss damage under that rotation, excluding guards and travel. This is not a
  measured FelipeTr gameplay run. Friendly Dionys has
  150,000 HP and 200 defense so defending him is not an AFK-safe minimum-damage
  exercise; contact pressure and travel still require gameplay validation.
- Persistence: protector HP survives restoration without healing/resurrection.
  EXP and the reward marker are committed together in synchronous and detached
  critical-persistence paths; failures roll back and retries cannot duplicate
  the reward. The committed marker survives the post-deadline exit grace.
  Completion EXP does not refill empty HP/MP. Reconnect and instance isolation
  retain the existing authoritative membership contracts.
- Delivery: source and focused automated checks; client candidate built with
  `Build-Client.ps1 -NoDeploy`. No local runtime installation, gameplay launch,
  commit or push was performed. Subsequently published as patch 10034 and
  activated in server release `20261017T221343Z` with authorized game/API
  restart. All 7,344 active payload hashes, executable identities, readiness
  and public delivery checks passed. Full Go tests/vet and portal build,
  60 tests and Astro checks passed; gameplay acceptance remains pending.
- Earlier integration validation: `go test ./internal/game ./internal/data -count=1` passed
  (10.563s / 2.306s); scoped `go vet` passed. These include reachable terrain,
  phase transitions, protector death/restore, deadline reward/rollback,
  occupied portals, instance isolation and detached persistence. The full-contact
  defense simulation applies the production formula to thirty installed
  Skeletons: deterministic first hit 114 and estimated survival 66 seconds.
  It deliberately excludes travel, line of sight and player intervention.
  The client build passed architecture (1,240,477 checks), socket receive (231),
  crash capture (83) and launcher (56) gates. Candidate path and hash are in
  [current state](../.agents/research/release-history.md#previous-release--2026-10-17-hell-gate-route-and-defense-patch-10034).
- HP/route follow-up: `go test ./internal/game ./internal/data -run '^TestHellGate' -count=1 -v`
  passed (game 0.622s, data 0.163s); output is in
  `build/hell-gate/route-hp-tests.log`. All three configured destinations belong
  to the same traversable arena component. Installed-data request tests cover
  each entrance portal during both populated room and protection phases,
  unoccupied arrival, unchanged membership/price and reachability of all actors.
  Both maximum and initial boss HP are checked; friendly Dionys is unchanged.
- Acceptance still pending: use the exact candidate in game, enter through the
  scheduled ticket flow, traverse all phases/portals, and test owner/observers,
  party visibility, reconnect, Dionys pressure, failure and deadline reward.
  Verify practical solo clear time and mana using FelipeTr's magical setup.

#### Historical correction — 2026-10-18, version 3

- Authority and scope: the owner supplied historical server material under
  `references/decompilacao server/`. The 7.59 folder contains
  `descompilacao tmsrv 7.59/TMSRVIN/TMSRVIN.c`, SHA-256
  `F8C064D7B3E73600B244A743A1D3CC3F6E4DB66F2B44364367A2E1E825E664CD`.
  The version attribution comes from the supplied collection; it is not an
  independently matched 7.48 server binary. The supplied 6.13 material contains
  a symbol map and explanatory text, not enough implementation to reconstruct
  Hell Gate. This is not evidence that 6.13 lacked the event.
- Proven 7.59 sequence: `sub_578700` at `0x00578700` creates entry generator
  334, selects one of three corridor bosses (335–337), then creates room guards
  (342–377). It selects `first = rand() % 4` and
  `second = (first + rand() % 3 + 1) % 4`: two distinct rooms, including adjacent
  pairs, not one Lich or an always-opposite pair. The death progression inside
  `0x0057F530` releases each room's Lich (338–341) after its nine guard groups
  clear. Both selected Liches must die before Dionys (333) and the defense phase
  begin. Unselected Lich deaths do not permanently lock the event.
- Proven portal boundary: the historical `0x290` handler normalizes coordinates
  with `& 0xFFFC`. At X 1756, only the selected source at Y 3616, 3644 or 3672
  is accepted after the correct corridor boss dies. The other entrances stay
  closed. The existing 7.48 client request and prompt evidence above still
  apply; no new packet, client executable or asset is required.
- Implemented adaptation: installed instance data now selects version 3. It
  restores the distinct random Lich pair and selected entrance, consumes invalid
  instance requests before any global portal fallback, and retains exact runtime
  membership. Replayed deaths cannot count twice. Snapshots record the encounter
  version, selected corridor, pair and completed Liches. Unversioned published
  timed snapshots and explicit version-2 snapshots resume with their old rules;
  a restart neither rerolls their selection nor silently upgrades them. Invalid
  masks, invalid corridor selections and version-3-to-2 configuration downgrades
  are rejected before rebuilding the encounter.
- Historical populations, requested in the owner's follow-up: the bundled
  `DestinyServer-main/TMSRV/run/NPCGener.txt` supplies six corridor escorts
  (390–395), 36 four-member room groups (342–377, 144 guards), three mage escorts
  per Lich (338–341), twelve individual defense generators (378–389) and another
  24 ten-member groups (6023–6046), totaling 252 defense attackers. Leaders and
  followers retain their historical equipment distinctions. Dedicated template
  names retain their conservative 12-byte naming budget within the 16-byte NPC
  field (15 text bytes plus NUL). Spawn anchors are preserved with a
  bounded four-tile placement range; exact original dispersal is not claimed.
- Objective AI: version-3 defense attackers remain awake without nearby players,
  ignore the ordinary home leash, and march toward the live same-runtime Dionys
  using a cached terrain-aware reverse route. Dynamic occupancy delays movement
  rather than allowing passage through another actor. Each casualty queues its
  own original spawn anchor and NPC for replacement on the next event tick;
  temporary capacity/occupancy failure retries once per tick. Surviving mobs,
  protector HP and the absolute deadline are not reset. No replacement occurs
  after expiry or protector death. This cadence is an explicit bounded
  adaptation, not evidence for an exact historical generator interval.
- Dionys shop: head 51 restores the existing native 7.48 panel and 24-byte
  0x2BD request. Same-instance membership, visibility/range, protection phase,
  live tracked protector and deadline are authoritative purchase requirements.
  The supplied 7.59 functions and rate tables provide 20 weapons, 40 armor
  items, 14 accessories and their random options. The public merchant retains
  its earlier reconstruction. Gold/item changes and success packets use the
  critical persistence path; duplicate pending requests cannot reroll. See the
  [store contract](protocol/hell-gate-store.md) for exact evidence and limits.
- Lich visuals: `HG_Lich` now has exactly the face item of the existing
  `KR_Sand_Lich.json` definition: 4088 with effects `[43,7,0,0,0,0]`. The active
  item catalog gives class 57, mapped by `BASE_DefineSkinMeshType` to skeleton
  type 12; `mesh/BoneAni4.txt` selects `mesh/rc01`. All 15 existing `rc01`
  skeleton, animation, mesh and texture resources match the supplied
  `references/WYD_KR 7.70+/mesh/` files byte-for-byte. No historical binary was
  patched and no runtime asset was replaced. This verifies resource selection,
  not the rendered result; visual acceptance remains pending.
- Classification: `EXTENSAO_COORDENADA`, the requested historical 7.59 behavior
  adapted over the unchanged 7.48 wire contract. This is not `PARIDADE_NATIVA`
  for the complete event and does not supersede explicit owner choices.
- Preserved project settings: twenty minutes total (two admission, eighteen
  active), minute-0/30 scheduling, ticket IDs 3328/3329 and party admission,
  configured boss/protector HP and defense, existing purchase prices and the
  10,000,000 completion-EXP policy. The initial publication reused ordinary
  skeleton score/loot; the local follow-up below replaces those six templates.
  Existing deadline, failure, reward persistence and isolation checks remain in
  force. Published version-2 snapshots retain thirty attackers and their prior
  replenishment/puzzle behavior; new version-3 runs use the extended population.
- Historical differences not imported: 7.59 starts active phases around minute
  4, sends 1,500 seconds, and recalls players near minute 29 of each half-hour.
  The bundled generator/rate files have not been independently matched to the
  decompiled binary and are used as the owner-requested secondary 7.59 data.
  Their historical origin does not establish a native-7.48 server equivalent.
  Exact historical schedule, boss balance, occupancy fallback and replacement
  interval remain outside this adaptation. Infantry balance, formation offsets
  and Dionys sales are addressed by the local follow-up below.
- Validation: complete `go test ./... -count=1` and `go vet ./...` passed.
  Focused Hell Gate tests cover all twelve ordered pair draws, all selected
  entrances/phases, installed-terrain reachability, duplicate deaths, progress
  serialization, version-2 upgrade preservation and invalid restoration state,
  configuration budgets and empty groups, all 252 defense origins, full march
  to protector damage, occupancy waiting, replacements and terminal states.
  Store tests cover weight boundaries, deterministic options, valid catalog
  IDs, lifecycle/runtime refusals, save failures, detached proposals and
  deduplication. The full suite initially caught six oversized NPC names; these
  were shortened and the complete suite then passed without relaxing the limit.
  Logs are in `build/hell-gate-historical/`. Subsequently published with owner
  authorization in server release `20261018T171412Z`, with game/API restart,
  all 7,352 active payload hashes and readiness verified. No gameplay run,
  client build, commit or push was performed for this correction.
- Remaining acceptance: start a new version-3 encounter and verify entry,
  selected entrance, both selected Liches, observers/party, reconnect, Dionys
  survival/failure, approaching/replacement mobs, shop purchases in each
  category, the rendered Sand Lich and the existing deadline reward with the
  active release. The follow-up below has separate automated coverage and is
  now published, but has not been tested in the client.

#### Infantry, formation and Dionys sale follow-up — 2026-10-18

- Delivery: published in release `20261018T234132Z`, after explicit owner
  authorization for publication/restart. All 7,385 active payload hashes,
  running game/API executables, readiness and private configuration preservation
  were verified. Release `20261018T171412Z` predates this follow-up.
  Classification remains `EXTENSAO_COORDENADA`: historical 7.59 adaptation over
  unchanged 7.48 packets, not complete native-7.48 event parity.
- Six event-only templates now import the bundled `TMSRV/run/npc` binary data,
  including score, EXP, gold, equipment, Carry holes/options and skill bars.
  Ordinary field monsters and restored version-2 `HG_Skeleton` are unchanged.
  `cmd/runetrack759 -hell-gate` provides the repeatable importer; default
  Rune Track import behavior is unchanged.

  | Event template | Historical source | Level | HP | Attack | Defense | EXP | Gold |
  | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
  | HG_CorrSkel | Skeleton_ | 350 | 26,000 | 850 | 1,600 | 5,000 | 500 |
  | HG_SkelArch | SkeletonArcher | 399 | 24,000 | 3,600 | 1,820 | 5,500 | 500 |
  | HG_SkelMage | SkeletonMage | 399 | 32,000 | 3,600 | 1,850 | 5,500 | 500 |
  | HG_SkelWar | Guer_Caveira | 110 | 8,100 | 468 | 1,236 | 1,500 | 500 |
  | HG_SkelSpear | SpearSkeleton | 399 | 21,000 | 3,410 | 1,940 | 5,500 | 500 |
  | HG_SkelGuard | EsqGuerreiro | 399 | 22,000 | 3,600 | 1,700 | 10,900 | 0 |

- Version-3 owned `HG_SkelMage` uses the historical single-roll 50/35/15 skill
  windows and imported bar `[32,33,32,255]`. Damage uses monster Attack against
  defense and compressed elemental resistance, not player spell scaling or an
  added magic-attack score. Existing hit accuracy, melee reach, attack interval,
  terrain and runtime isolation remain in force. Players and the live tracked
  Dionys receive the supported skill packet. This is not full historical AI.
- Inline groups now use the twelve historical formation-zero offsets from
  `sub_514310` and `byte_63C300/301`. Leader/follower groups anchor followers on
  the actual placed leader. Separate follower-only groups retain their declared
  anchor. Occupied tiles still use the project's bounded placement fallback.
  Replacements retain each casualty's original formation anchor, not its last
  combat position. Group counts and the 252-actor defense budget are unchanged.
- Dionys and the public head-51 store accept the existing 0x37A sale request
  without an ordinary shop session. Full-width slot validation, authoritative
  interaction/lifecycle checks and existing critical persistence remain in
  force. Only Dionys applies the historical quarter-price adjustment. See the
  [store contract](protocol/hell-gate-store.md) for thresholds and economic limits.
- Preserved choices and gaps: event schedule/duration, calibrated boss/protector
  HP/defense, shop prices and completion reward are unchanged. Other boss stats
  are not imported. Exact historical generator-call/replacement cadence remains
  unproven; deadline-bounded next-tick replacement is still a project adaptation.
  A full historical balance/AI or gameplay-parity claim would be premature.
- Validation: complete `go test ./... -count=1` and `go vet ./...` passed after
  production changes. A subsequent test-only addition passed focused combat and
  sale tests. Coverage includes six data goldens, independence from field/v2
  monsters, Carry/options, formation anchors, caster selection/damage,
  player/protector targeting, member isolation, deadline expiry and sales/S2.
  Pending: actual client traversal/combat/purchases/sales. Publication and
  game/API restart are verified separately in the current-state receipt.
- Build/repository checks: `go build` for `./cmd/server` passed. The temporary
  candidate at `build/hell-gate759/wyd-server.exe` had SHA-256
  `A88B6B9E4A28CBA695966FD3D9B482112ADF28E13ADF6EB1F7F45D1B389D3478`;
  no installed runtime was replaced. Cleanup was blocked by execution policy;
  the candidate remains at that exact path.
  `git diff --check` passed. The layout validator remains blocked by preexisting
  `SOURCE/CLIENT/TMProject748/build/`, a stack-overflow audit Markdown file under
  `SOURCE/CLIENT/client748/dumps/`, and `crash-monitor-p31348.log` in that directory.
  Those unrelated files were preserved. Cleanup of the seven temporary JSON
  files under `build/hell-gate759/infantry/` was also blocked. The cleanup was
  not retried through another mechanism; source identities are recorded below.
- Source identity: `TMSRVIN.c` uses the SHA-256 recorded above. Binary NPC
  SHA-256 values, from the supplied historical `TMSRV/run/npc` directory:

  | Source | SHA-256 |
  | --- | --- |
  | Skeleton_ | `56b7d998bc04873662e16dc954d4feb73abbceed6ce32c8a3e98a96587042972` |
  | SkeletonArcher | `480f9de65a9e90bb23031af7a4bf55416774905408c053ce07308f4965525106` |
  | SkeletonMage | `a0183083eaf730b8adeb1c78ce740babda893d44093658961ee7b9b31aad2fcc` |
  | Guer_Caveira | `d5087d7f502e35fb896da8fc5385dbdbc8c91259ff1e603500f306d2102a846e` |
  | SpearSkeleton | `4b102e0109a30bdc3fb3708344c31f5f87775c61e56c62a08dfa43d82a58822f` |
  | EsqGuerreiro | `affa16d2802ba19b478e3d21434293bd06f328cc29bdcb1ead8e6b2de47e8db7` |

### BUG-004 — Blood Foema incoming damage

- Report: incoming attacks appear to deal full damage despite expected
  resistance/reduction.
- Findings: Mana Control (affect 18) currently absorbs up to 90% of incoming
  damage into MP at 1:1, after other mitigation; an MP deficit spills into HP.
  This is an existing project rule, not a proposed rebalance. Existing tests
  cover physical, magical, multi-hit, boss, summon and poison damage.
- Owner decision (2026-10-20): current Blood Foema behavior is correct; no
  correction or additional reproduction is requested for this report.
- Reopen only for a new concrete counterexample with the exact skill/affect,
  MP, HP, attacker and damage type.
- Acceptance: observed HP/MP changes and displayed damage match the established
  rule with full, partial and empty MP. Do not invent new balance values.

### BUG-005 — Blood Foema mana behavior

- Report: mana consumption/control appears inconsistent; the specific cast and
  resource sequence have not been identified.
- Findings: Mana Control does not discount casting costs. Holy Judgment's HP
  sacrifice bypasses incoming-damage absorption by design in the current rule.
- Owner decision (2026-10-20): current Blood Foema behavior is correct; no
  correction or additional reproduction is requested for this report.
- Reopen only for a new concrete counterexample with a named skill, active
  affects and before/after HP/MP values.
- Acceptance: casting costs and incoming-damage absorption each follow their
  own validated contract without duplicate resource deductions.

### BUG-032 — Stale player MP on incoming monster hits

- Report (2026-11-09). A level-400 Foema with Mana Control regained MP rapidly
  during Tauron combat with zero potions in the HUD.
- `AUTOMATED TESTED`. The saved equipment and the active release's item catalog
  reproduced 10,107 maximum MP. Mithril Robe Gloves +9 contributed 54 MP
  regeneration points. The [server pulse](../SOURCE/SERVER/internal/game/regen.go)
  restores up to 4,558 MP every three seconds with those gloves, or 10 without them.
- Controlled hits of 461 and 500 after other mitigation consumed 414 and 450 MP.
  The server sent both deductions in its HP/MP snapshots. The next regeneration
  pulse restored the missing 864 MP. Keep BUG-004 and BUG-005 closed.
- `STATICALLY VERIFIED`. Revision 113 stored maximum MP in `m_nReqMP`.
  An incoming hit could briefly use that value as current MP, including
  without Mana Control.
- `AUTOMATED TESTED`. The [snapshot handler](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp)
  stores current MP, and the [hit handler](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp)
  applies explicit MP drain to the current value. The Release client tests and
  server attack and regeneration regression passed.
- Patch 48114 includes the fix. See the [release receipt](../.agents/research/release-748114-20261120.json).
- Acceptance. Display each confirmed MP deduction until a later authoritative
  update changes it. Verify successive hits between pulses in the real client.

### BUG-033 — Castle gates and cannons appear translucent

- Report (2026-11-20). The screenshot shows see-through gate leaves and
  cannons beside opaque masonry. The owner reports a change with position.
- `STATICALLY VERIFIED`. The castle gate (mesh 121) and cannon (mesh 1607)
  use opaque textures. Both draw through the shared Direct3D device.
  A preceding draw can leave additive blending active.
- `AUTOMATED TESTED`. The gate and cannon draw with alpha blending disabled.
  Each draw restores the incoming state for the next scene node.
  An offscreen Direct3D 9 test reproduced background color bleed with the
  inherited blend. The fixture pixel matched its source color after the change.
  The following draw retained the original additive blend. The Win32 Release
  build passed the architecture, socket receive, and crash capture suites.
- `MODERNIZACAO_COMPATIVEL`. The change is local to client rendering.
- Acceptance. Walk around the castle entrances and cannons from both sides.
  Rotate and zoom the camera. Check doors during movement, and check cannon
  smoke, muzzle flash, shadows, and nearby drops.

### BUG-034 — Character icon is blank in the field menu

- Report (2026-11-20). The `Personagem (C)` tooltip appears over an empty
  first slot in the field menu.
- `STATICALLY VERIFIED`. The atlas contains the Character icon. The opaque
  selector remained visible over it. The screenshot center matches the selector
  color. The [menu evidence](../.agents/research/client748/flows/ui/system-menu-initial-layout.md#bug-034--character-icon) records the native hover path.
- `MODERNIZACAO_COMPATIVEL`. The client hides the selector until hover and draws
  it before the seven menu icons. The existing controls handle clicks and `C`.
- `AUTOMATED TESTED`. The local Win32 Release build passed. A pixel composition
  check reproduced the blank tile and preserved all seven atlas icons on hover.
- Patch `48115` ships the fix. See the [release receipt](../.agents/research/release-748115-20261120.json).
- Field acceptance is pending. Open the menu after login, hover all seven buttons,
  and open and close Character with the mouse and `C`.

### BUG-006 — Divine Judgment visual effect

- Report: damage and HP cost occur, but the corresponding animation/effect is
  absent.
- Findings: skill 30 already creates `TMSkillJudgement`. Local requests dispatch
  a `FlagLocal=1` preview; authoritative local results suppress duplicate cast
  visuals. The native 7.48 attack dispatcher (`FUN_00489a3e`) allocates the
  corresponding effect for skill 30, and its constructor (`FUN_004e6590`)
  confirms the same 300 ms controller lifetime and base texture 124. The
  result gate and controller lifetime alone do not explain the missing effect.
- Next check: trace the reproduced local request/preview and effect ownership,
  lifetime and assets against native 7.48 evidence before changing dispatch.
- Acceptance: the proper effect plays through for the caster and observers,
  with one authoritative damage/resource application and no unrelated flash
  interrupting the cast.

### BUG-007 — Nightmare party state on entry

- Report: a character entering while already in a party temporarily appears
  ungrouped; green party-member identification is missing until a delayed update.
- Additional requirement: a Group Nightmare ticket must transport the eligible
  party together into the same runtime, preserving social membership. Individual
  tickets must not transport other party members.
- Expected: party identity is available as members become visible on entry.
- Cause: joining an already-open shared zone refreshed each player's view
  before all party spatial positions were updated, retained previous movement,
  and omitted the party roster refresh after actor publication.
- Implemented: shared-zone joins now use the same post-commit batch relocation
  as initial entry: clear previous movement, register every position, reconcile
  visibility, then publish party identity. Existing eligibility, shared-tier
  runtime, schedule, capacity and ticket rules remain unchanged. Classification:
  `MODERNIZACAO_COMPATIVEL`; no client packet change.
- Validation: the new regression reproduced stale movement on shared entry in
  Normal, Mystic and Arcane before the fix and passed afterward. Tests cover
  initial and later party admission, immediate bidirectional visibility and
  party roster delivery, unchanged deadline, solo tickets, and critical
  persistence commit/rejection without premature movement or publication.
- Delivery: source and automated validation only; no publication or restart.
  Reconnection and encounter HUD recovery remain separately tracked in BUG-008.
- Acceptance: enter N/M/A with an existing party and verify immediate party
  identification on both sides, without movement or a periodic refresh; repeat
  with another party entering an already-open zone in the installed client.

### BUG-008 — Nightmare reconnect synchronization

- Report: after a disconnect, the character returns inside the encounter, but
  party information, protected-NPC information and remaining time are missing.
- Expected: reconnection restores current authoritative party membership and
  encounter HUD state; it must not reset the timer or revive protected NPCs.
- Confirmed causes: character entry reattached the stable UID to its runtime
  without replaying the encounter HUD; disconnect removed social party
  membership without retaining a return identity.
- Implemented (`MODERNIZACAO_COMPATIVEL`): replay the existing timer/protected-NPC
  packets after EnterWorld and actor visibility. Restore the original party by
  stable character UID and exact live runtime/party identity when a slot is
  available; never evict another member or reuse a recycled actor ID. A
  disconnected leader does not displace the promoted current leader. Explicit
  party dissolution cancels restoration. Persistence acknowledgement precedes
  disconnect party cleanup; reserved party mutations defer restoration to World.
- Entry semantics remain distinct: a group ticket requires the leader, consumes
  only the leader's ticket and transports eligible members together; a solo
  ticket transports and charges only its user. Recovery charges neither.
- Automated coverage: leader/member reconnect with two/three-person parties,
  admission/combat deadlines, current protected-NPC losses, mutual actor
  visibility and party identity replay, full/dissolved parties, expired/replaced
  runtimes, recycled actor IDs, an entirely disconnected party, solo recovery,
  leader-only ticket consumption and critical disconnect acknowledgement.
  Run `go test ./internal/game -run '^TestNightmare(Reconnect|GroupTicket)' -count=1`.
- Scope: social party return hints are process-local, like parties themselves;
  this does not add party persistence across a server process restart.
- Delivery: source and automated checks only; no client build, publication,
  service restart or in-game confirmation in this change.
- Acceptance: after reconnect, both the returning player and connected members
  see correct party state; the returning player sees the actual remaining time
  and current protected-NPC state without waiting for a kill or moving. Also
  check expired instances and a party changed while the player was disconnected.

### BUG-009 — Magic Chamber disappearing and ghost monsters

- Reports: monsters appear late, disappear/reappear, sometimes never return even
  after movement, or exist only visually and cannot be attacked. All Carta
  difficulties and rooms were previously reported affected. The latest Carta N
  report includes monsters disappearing permanently in the final room, blocking
  completion.
- Previous partial correction: explicit room centers/bounds and full visibility
  reconciliation at logical room edges were published in server release
  `20261017T145456Z`; focused regressions passed. This is not proof that the
  reported encounter now completes. The latest report's exact running client
  and server versions have not been verified.
- Latest request: a party must enter and remain in one execution; individual
  entry must not pull other party members into that execution.
- Implemented: Magic Chamber now allocates an independent runtime identity per
  run, like private Water executions, instead of reusing the configuration ID
  or rejecting unrelated runs through a global occupancy lock. Exact runtime
  ownership still gates visibility, collision and targeting. This does not make
  Magic Chamber resumable after disconnect or change its ticket party policy:
  default tickets accept a solo player or the leader's party; an explicitly
  solo rule admits only its user, including a nonleader already in a party.
- Relocation: after an entry commit or room transition, all members' spatial
  indices advance before any visibility reconciliation. Old air/published
  movement is cleared so actor creation cannot replay a previous-room route.
  The existing party roster is replayed after visibility creation to restore
  immediate party identification. Critical persistence publishes nothing before
  the commit acknowledgement. No new client packet is introduced.
- Classification: `MODERNIZACAO_COMPATIVEL`; internal authoritative isolation
  and publication ordering, not a claim of new native 7.48 parity evidence.
- Validation: concurrent parties at identical room coordinates remain isolated,
  preserve mutual visibility through a room transition and target only their
  own monsters. Solo admission while socially grouped stays separate; commit-
  acknowledged group and solo entry paths are covered. The complete
  `internal/game`, `internal/data` and `internal/model` test packages passed.
  The obsolete data assertion requiring a global Magic Chamber lock was updated
  to require independent executions while retaining all four rooms/final boss.
- Delivery: source and data only; no candidate build, publication, restart or
  in-game execution. The earlier disappearing-monster report remains open until
  the original encounter is verified in gameplay; ground markings are BUG-010.
- Next check: verify artifacts/version and reproduce the original room flow;
  compare live server actors, membership/bounds, visibility delivery and client
  actor lifecycle. Distinguish invisible live mobs from stale client-only actors.
- Acceptance: complete every configured room and the final room in Carta N/M/A
  without an unattackable live remainder. Include stationary viewing, movement,
  room transitions, repeated entry, and party participants; visibility repair
  must not create duplicate actors, rewards or kills.

### BUG-010 — Magic Chamber ground markings

- Report: colored runes appear at random on the floor near the Magic Chamber
  entrance in the native client, but are missing from the current client.
- Findings (2026-10-20, static): the historical secret-room ticket is accepted
  only at `(1045..1047, 1689..1691)` (7.59 `TMSRVIN.c`), so the entrance is in
  `Field0813`; the rooms are in `Field0628`. Every object type near the entrance
  (503 braziers, 1596 at the exact entrance tile, 1585–1647, 1697, 658) and in
  the rooms (6/7 butterflies and bats, 532, 1520, 1540–1542 wall glows) takes
  the same branch in the native loader `FUN_00541065` and in
  `TMObjectContainer::Load`. The native field frame (`FUN_004776c3`) only hides
  a control in zone (6,28) and spawns ambient particles elsewhere; the
  environment-effect consumer `FUN_00489618` knows only effect 32. No random
  floor-rune generator was found in the decompiled corpus.
- Correction (2026-10-21, owner capture): the runes are the Rune_Slate
  objects (items 1733–1736, meshes 989–992, `EF_GROUND` 6), already in the
  native 7.48 `InitItem` rows 20–35 and in `data/init_items.csv`: one 2x2
  block per room at (786,3676), (844,3676), (844,3620) and (786,3634). The
  7.48 client (`TMGate`, special case for meshes 989–992) sinks a slate below
  the floor while open and shows it with its glow while closed/locked. WYD-Go
  created them open, so they never appeared. The 7.59 TMSRV rolls a color 1–4
  when each room starts (`sub_561F90`) and shows in every block cell k as room
  k's rune (item 1732+color, state 3) (`sub_561E80`), so up to four runes of
  random colors appear. Implemented per run (`magic_chamber_runes.go`): the
  rune is rolled once per room when the stage starts, members see their run's
  lit slates (locked, height 0, no collision), and other viewers keep the open
  fixtures; already-visible slates are re-sent after a roll. Test:
  `TestMagicChamberRuneSlatesFollowTheViewersRun`.
- Rune bonus boss (owner request, 2026-10-21; 7.59 `sub_561F90`, generators
  97/123/140): the leader's Voucher_Courage (1732, slot 10) limits the roll to
  colors 1–3; without it the Arcane chamber (ticket 1731) always rolls 4 and
  Normal/Mystic roll 1–4. When the fourth room and its completion boss are
  cleared and the runes include colors 1, 2 and 3, `runeBonusSpawns` summons
  one bonus boss at (806,3621) and the run finishes when it dies. Mobs, with
  the 7.59 appearance and the chamber's EXP-only rules (1 damage, no drops),
  3x the room-4 boss HP and 2x its EXP: Normal `MCN_CruelZak` (CruelZakum,
  3,000 HP, 400,000 EXP), Mystic `MCM_Gargoyle` (WiseGagoilKing, 12,000 HP,
  600,000 EXP), Arcane `MCA_Rujeper` (RujeperKing, 30,000 HP, 1,000,000 EXP).
  The inert 7.59 HP marker item 1936 was removed from their equipment. Tests:
  `TestMagicChamberRuneBonusBossFollowsTheCompletionBoss`,
  `TestMagicChamberWithoutTheThreeRunesFinishesAfterTheBoss`,
  `TestMagicChamberRuneRollRules`, `TestMagicChamberRuneBonusBossesAreConfigured`.
  Run state is process-local: a restart forgets the rolled runes.
- Native mechanism (2026-10-20, Ghidra over the whole binary): the only users
  of the rune textures `pattern01..04` (effect rows 91–94) are `TMSkillFlash`
  (`FUN_004e3610`), the per-character affect auras (`FUN_00506f9d`) and
  `TMSkillTownPortal` (`FrameMove` `FUN_004eeb0d`, texture 94, 700 ms, 1.5).
  The teleport handler (`FUN_005284a0`) creates one `TMSkillTownPortal`
  (`FUN_004ee730`) at each arriving character's destination before `Warp`.
  The runes seen at the Carta N/M/A arrival are these one-second arrival
  portals, one per member, at the members' spread positions; that is why
  their number and placement vary. WYD-Go already sends `0x366` Effect=1 for
  every Carta entry and room move (`publishInstanceMemberRelocation`, ticket
  entry), and `OnPacketIllusion` creates the same portal; source and native
  match, including the pre-`Warp` height lookup.
- Correction: the owner-requested hall generator shipped in patch 10037
  (`EntranceRunesPolicy`, Field0813) is not native. It used wrong texture
  rows (82–85, counted names instead of the 264-byte rows) and drew white
  squares. It is removed in source; the next client patch must ship the
  removal.
- Next check: identify the native 7.48 floor effect and its random trigger,
  assets, position and lifetime. Keep this separate from monster visibility unless a
  common cause is demonstrated.
- Acceptance: the colored runes appear at the native entrance location with
  the proven random timing and are removed at the proper lifecycle boundary.

### BUG-011 — Friendly Compounder and city guards

- Report: Compounder attacks nearby players; city guards must attack monsters,
  never players.
- Cause: Compounder, Guard and Guard_ definitions were classified as ordinary
  hostile monsters, so they entered player-targeting AI.
- Implemented: Compounder is a passive NPC. Guard and Guard_ are friendly NPCs
  with an explicit `city_guard` combat role, not a role inferred from their
  names or appearance. Their server AI targets only live public hostile
  monsters within the existing acquisition, attack and home-leash limits.
  Player summons, private-instance actors, friendly NPCs and guild-war towers
  are excluded. Ordinary player-damage boundaries also reject friendly NPCs,
  even if a stale target survives. Guard kills grant no player loot or EXP.
- Compatibility: legacy NPC JSON keys and persisted type values are retained;
  only the three specific definitions change classification. Monster balance,
  appearance and other guard-named merchants/dungeon monsters are unchanged.
  Classification: `MODERNIZACAO_COMPATIVEL`.
- Validation: actual definitions load as friendly roles; tests verify guard
  acquisition/monster damage, player immunity through direct stale-target
  calls, excluded targets, passive Compounder and guard activation without
  nearby players. The complete game/data/model test packages passed.
- Delivery: source and data only, not published or gameplay-tested.
- Acceptance: approach Compounder and every affected city guard with two
  players, including after reconnect; neither player takes NPC damage. Bring
  an eligible hostile monster into guard range and observe pursuit, damage,
  death and return to guard duty without player rewards.

## Validation and closure

The preceding diagnosis ran existing focused Go tests for Hell Gate progression,
restore, collision isolation and entry-window lifecycle; Mana Control resource
splits, depletion, casting costs, combat paths, mounts and lethal cases; and
physical double/critical MISS encoding. They passed but did not reproduce or
close these player reports. No gameplay fixes or new build were produced by
that diagnostic batch.

For each issue, record source changes, focused regression results, candidate and
installed artifacts, publication/activation, and actual gameplay evidence
separately when available. A deployment or successful build alone cannot close
a visual or encounter-completion report. Keep unresolved items open and update
this file instead of creating another parallel bug list.

<a id="additional-player-reports"></a>
## Additional reports and correction history — October 2026

Merged from the former additional-report list. Statements about pending work and delivery describe their recorded dates. They do not reopen owner-accepted BUG IDs or establish current status for the other reports.

<a id="additional-player-reports-additional-player-reports"></a>

This dated appendix retains additional requests and correction evidence. BUG-001–BUG-011 use the status table at the start of this register.
The feature rows below retain their own dates and do not assert current delivery.

- Party request stops the C.C. macro (reported 2026-10-23, pending
  reproduction): with the macro attacking, receiving a party request makes
  the character stop attacking. Static review of the client request handler,
  the `-938` notice panel, the macro loop and the server invite state found
  no cause (see [current state](current-state.md)). Next step: reproduce
  with `WYD748_TRACE_PACKETS=1` set before starting `WYDLauncher.exe` and
  compare the outgoing attack opcodes in `client-debug.log` before and after
  the incoming `0x37F`.

<a id="additional-player-reports-status--2026-10-20-patches-1003710038-published-gameplay-pending"></a>
### Status — 2026-10-20 (patches 10037–10038 published; gameplay pending)

| Report | Status |
| --- | --- |
| Experience messages | Already available: typing `exp` in chat toggles the XP chat lines (`FieldChatSubmitPolicy`). |
| Ctrl + right-click equip | Already implemented (`ItemShortcutPolicy`, Action::Equipment). |
| Huntress Backpack (85) | Implemented: the skill opens Cargo locally from anywhere; the server accepts Cargo moves and gold without a banker for a living Huntress who learned it (`hasBackpack`). The server no longer treats 85 as the W2PP gold shield. |
| Coin Armor (86) | Gold cost (Trade x 100) moved from 85 to 86; defense Trade/10 per the 7.48 skill help; C.C. rebuffs 86 instead of 85. |
| Enchant Frost (74) with claws | Owner rule: rejected with a claw on client and server; Hide in Shadow (75) and Another Soul (79) no longer require a bow. |
| Celestial conversion buffs | Item buffs (potions, food, Sephira) survive Celestial creation and form changes; skill buffs stay with their form. Account-wide buffs are a new mechanic awaiting approval. |
| Guild leader medal (`guildoff`, `"`) | Already implemented as in W2PP (`guildoff`/`guildon` mask guild and rank for self and observers); needs a reproduction. |
| Greater/Lesser Exchange Stone (774/775) | Implemented from the 7.59 DBSRV (`FUN_00471210`): with 774 and 775 in `Equip[13]` of two characters of the account, the next login swaps their names and removes both stones. Guild members must leave their guild first. |
| Adamantite (E) → (LE) | Owner rule implemented: only D sets (uniques 8/17/27/37) can become Legendary; E sets (10/20/30/40) are rejected without consuming the ore. |
| Blood Foema | Owner confirmed the current behavior is correct; no correction needed. |
| Magic Chamber floor runes | Native Rune_Slate objects lit per run, plus the 7.59 rune bonus boss (colors 1, 2 and 3 summon MCN_CruelZak/MCM_Gargoyle/MCA_Rujeper after room 4); see BUG-010. |
| Divine Judgment | See [bug register](bug-register.md); identify the native visual trigger and assets before changing the client. |
| Black Foema Lightning, Noatun gate | Lightning Storm tick damage and the client's local gate close are corrected in source; automated checks passed, but gameplay acceptance remains pending. |
| Offline shop honor | Owner rule implemented: an open ghost shop earns its owner 1 honor every 10 minutes, with the letter "You received 1 honor." The counter is persisted before the schedule advances or the letter is sent; a failed save rolls the counter back and retries on the next tick. Source and automated tests only. |

AUTOMATED TESTED (2026-10-20): `go vet ./...`,
`go test -count=1 -p 1 ./...`, the portal's 60 tests, and
`Build-Client.ps1 -NoDeploy` passed after the boss-data corrections
(3,282,438 architecture checks). The candidate and public patch 10038
executable SHA-256 is
`B2417172F15E968E26A6F6B1BB8451F2CE7125476000CE3295079EE01FF54A27`.
The server is active at `/srv/wyd-go/releases/20261020T230245Z`.
Local installation and actual gameplay/`CLIENT_TESTED` remain pending.

<a id="additional-player-reports-follow-up--2026-10-20"></a>
### Follow-up — 2026-10-20

- Repliction descriptions: all ten distributed 7.48 `itemhelp.dat` records
  (4016–4025) contain GBK Chinese text that the current client renders as
  corrupted characters. The client now replaces only these records at load
  time with English descriptions of the current server behavior: matching
  grade, armor-only use, replacement of both bonuses, preservation of
  refinement, and the normal/premium +6/+9 limits. The original asset is
  unchanged. Architecture regression checks cover all ten headings, both
  limits, and tooltip line widths. Source only; visual acceptance pending.
- Rake pants 30 damage/7 critical: the owner's estimated item is Rake pants
  +10, but no item capture is available and the reported 25.3%/15.4% values
  match a +11 multiplier in the current formulas, not +10. The owner thinks
  this may already be corrected. Do not change refinement or critical
  arithmetic without a fresh reproduction identifying the actual item,
  refinement, and option bytes.
- Grade-E Repliction appearance: the distributed 7.48 `ItemList.bin` maps
  item 4020 to the grade-D mesh 2837; item 4025 already uses the distinct
  grade-E mesh 2860 (`smel05.msa`). The client loader now maps 4020 to 2860
  when it encounters the old row, and the server catalog agrees. The loader
  regression test covers D, E, and permanent E. This is a coordinated source
  correction; the shipped binary asset is unchanged, and the rebuilt client
  and in-game appearance still need validation before publication.
- Glory Ankh critical at +9: the server now applies the client-source
  position-mask (`Pos & 0xF00`) effective refinement promotion to item
  attributes without changing stored refinement. The catalog's base 5% now
  becomes 10% at +9 instead of 9.5%; ordinary equipment keeps its existing
  calculation. `TestAccessoryPositionRefinementBonus` covers +8, +9, +10,
  +15, and a non-accessory control. This is supported by the current client
  source and the reported expectation; native 7.48 runtime validation and
  in-game acceptance remain pending. Source only, not published.
- Tiny weapon option transfer: the fixed 100% chance was replaced in server
  source with the donor-ID/refinement table recovered from the bundled 7.59
  `TMSRVIN.exe` decompilation. Opcode `0x3C0` calls the `0x4B24C3`
  jump thunk, which targets the table reader at `0x4DB0C0`; the same handler
  tests `rand() % 100 <= threshold`. The binary SHA-256 is
  `27EE313BB4B4D4A0D897DAC9A188D8249068CE701311CBDA1E24AD28C5E43642`.
  Effective chances are 26/38/43%, 30/42/48%, and 34/46/54% for the three
  donor-ID tiers at +9/+10/+11 or higher, respectively. The effective values
  include the native `rand() % 100 <= threshold` comparison. Unsupported
  donors and donors below +9 are rejected; the target and catalyst must be
  exactly +9. `TestTinyChanceFromServer759Table`,
  `TestTinyRecipeUsesDonorTierAndRefinement`, the Tiny persistence tests, and
  `go test -count=1 ./internal/game` passed. This is a requested adaptation
  from later-server evidence, not proven native 7.48 parity. It is source-only,
  unpublished, and pending in-game verification.
- Eighth skill fee (owner correction): Mortal 5,000,000 gold; Arch
  50,000,000 gold; Celestial/SubCelestial 100,000,000 gold. The server now
  validates and deducts the fee by evolution for any branch's eighth skill.
  `TestUltimateSkillCostByEvolution` covers insufficient and exact balances;
  `go test -count=1 ./...` passed. Source only; not published or
  tested in game.
- Master capes (Celestial/SubCelestial): generic refining powder is rejected;
  their dedicated Odin composition remains available. Focused normal and
  critical-persistence tests passed. Source only.
- Capture lineage (owner correction): the fourth mastery grants neither HP nor
  defense. The earlier 2 HP/0.5 defense per point (and the interim 3 HP/1
  defense) was the reported bug and is removed; TK magic still uses the higher
  of the second and fourth masteries. `TestFourthMasteryAddsNoHPOrDefense`.
  Source only.
- Uxmal position: the NPC generator moved from (1057,1717) to the Rune Track
  entrance (3297,1693), as in the 7.59 `NPCGener.txt` generator 5661.
  `TestUxmalStandsAtTheRuneTrackEntrance` checks the position and walkability.
  Source only.
- Rune Track admission correction (2026-10-21): an entry with no eligible
  party member now remains in `entry` instead of advancing to `preparation`.
  `TestRuneTrackEmptyEntryStaysPending` covers the fail-closed path. Source
  only.
- Limit test item (owner request, 2026-10-20): `Limit_Test_Amulet` (6015)
  reuses the Crystal Amulet (563) appearance, has no level requirement, is
  untradeable (`EF_NOTRADE`) and adds 100000 STR/INT/DEX/CON in the server
  catalog. ShopAmulet sells it for 1,000 gold. Test:
  `TestLimitTestAmuletAddsAttributesAndIsSold`. Remove it after the limit tests.
- 32-bit limits (`EXTENSAO_COORDENADA`): the client catalog effect value is now
  32-bit in memory (`STRUCT_STATICEFFECT`, runtime `STRUCT_ITEMLIST` 204 bytes)
  while `ItemList.bin` keeps the native 140-byte rows. `ItemListWide.csv`
  (`index,effect id,value`) carries every server catalog value outside 16 bits;
  `TestItemListWideMatchesServerCatalog` keeps both sides equal, and the
  client loader rejects malformed files atomically. The client build and patch
  builder also fail closed when this required sidecar is absent. Audit: the
  server score is
  35 uint32 fields (cap 2,000,000,000), HP/MP travel in 32-bit `SetHpMp`, and
  real damage in the 32-bit DMGX tail. The client's last 16-bit narrowings were
  removed: local pending HP (`m_nReqHP`, which truncated HP above 65,535 and
  capped heals at 100,000) and the big-HP-pool `short` cast. The floating hit
  number no longer disappears above 1,000,000. Heals now carry their real
  32-bit amount in the DMGX slot (`wideTailValue`, client `ReadHeal`) instead of
  the 32,767 prefix word. EXP is uint32 on both sides with no server cap; the
  gain text no longer passes a 64-bit value to an `int` format. Remaining
  16-bit projections cover the [party HP display](#party-hp-display) and the
  Spirit's Seal capsule's stored base stats (32,767). PT-001 supersedes the
  earlier party HP projection.
- World bosses moved (owner request, 2026-10-20): Black Archmage (3910,3418),
  Guardian of the Ruins (3806,4019), Demon Lord (731,3173), Ancient
  Necromancer (2083,347). Four Armia NPCs at y=2095 (ArchmageGate 2093,
  GuardianGate 2096, DemonGate 2104, NecroGate 2107) clone the Gravedigger
  confirmation window and run free repeatable quests 19–22 that teleport to
  the entrances (3893,3418), (3792,4006), (711,3169) and (2087,328). The boss
  files' comments are translated. Test: `TestBossGatesTeleportToTheBossEntrances`.
- Gate audit (2026-10-21). `init_items.csv` row = 7.59 `g_pInitItem` index - 1.
  Startup rule here and in W2PP: KEYID 1–14 locked, everything else open.
  | Rows | Gate (item, KEYID) | Key / controller | Expected (W2PP, 7.59) | Current |
  | --- | --- | --- | --- | --- |
  | 46–48 | Training field gates (458/459/461, 2–4) | First/Second/Final_Gate_Key 451–453 | locked; key opens; relocks | fixed: relocks 10 s after opening (owner rule), never on a player in the mask |
  | 49–52 | Orc castle gates (462–464/468, 5–8) | Orc castle keys 465–467/469 | same | fixed: 10 s relock |
  | 53–61 | Zakum castle gates (757–761, 10–14) | Dragon_Emblem 751, Phoenix_Emblem 752/754–756 | same | fixed: 10 s relock |
  | 45 | South_Gate (457, 1) at (64,64) | no key | locked map-corner dummy | locked (correct) |
  | 0–11 | City-war arena gates (471, 9), 3 per city | `SetArenaDoor` (city 0–3: Armia, Azran, Erion, Nippleheim) | locked; open while the battle runs | fixed: open from +6 to +31 min of city-war combat, locked otherwise |
  | 12–13 | Colosseum Steel_Window (472, 9) | `SetColoseumDoor`, Battle Royale | open at startup, locked by the event | fixed: open at startup; the Colosseum locks them from minute 5 to 17 (no Battle Royale event yet) |
  | 14–18 | Colosseum gates (471, 9) | `SetColoseumDoor2`, Colosseum event | locked, opened by the event | fixed: Colosseum opens them with wave 1 at minute 6 and locks them at minute 17 |
  | 35–40 | OX quiz gates (471, 9) | 7.59 `sub_561C10` | locked, driven by the OX event | fixed: staff panel "OX arena" (`game.event.ox`) locks/opens them |
  | 41–44 | Noatum castle gates (773/800, 15/16) | `SetCastleDoor`, castle war | open; locked during the castle war | always open (no castle battle) |
  | 66–70 | Victory's_Tower (3145) | 7.59 init (`EF_GROUND` 8) | 7.59 locked; W2PP open | open (sunk) — confirm 7.48 |
  | 71–72 | Gate_Of_Time (4101, 19) | 7.59 init + `sub_578CE0` | 7.59 locked; not in W2PP | open — confirm 7.48 |
  | 73–74 | Slot machines (4102/4103, 20) | `gamble.go` | open, interactive | working |
  | 19–34 | Rune slates (1733–1736, 17) | Magic Chamber | per-run lit slates | working |
  | — | PvP door (4143 First_Gate, 21) at (2123,2143) | 7.59 GM `pkgate` (1 locks, 0 opens) | open; closed only by a GM | fixed: server-only fixture, staff panel "PvP door" (`game.world.pvp-door`) |
- Colosseum (7.59 TMSRV `sub_567780`, 2026-10-21): every day at
  EventHour+1/+2/+3 (`colosseum_event_hour`, default 17, guild-war timezone),
  which gives N/M/A starts at 18:05/19:05/20:05 by default.
  Colosseum N (mortals only), M (no Celestials) and A (one Elixir_Notice 3170
  each from the 60 scanned carry slots, `_NN_Need_Elixer` and recall
  otherwise; a pending or rejected charge is retried every tick) run from
  `data/NPCGener/Coliseu{N,M,A}.txt` with the 16 `COL_*` monsters. Minute 5
  locks the steel windows and filters the arena, waves spawn at minutes 6, 9,
  11, 13 and 15 (3–5 GenerateMob calls per label). Owner rule (2026-10-23):
  the inner gates open in the same minute-6 transition, before wave 1 spawns.
  Minute 17 moves players out to (2615,1727) (the dead are
  revived and their corpse removed, through the critical persistence
  coordinator in production), reopens the windows, locks the gates and
  deletes the event mobs. N/M keep recalling ineligible classes that walk in,
  skipping players with a pending write. The base NPCGener arena spawns
  (MinuteGenerate -1) are reserved for the event; the generator files load
  only while `colosseum_enabled` is true. Project choice: a server that misses
  minutes 5–6 skips that hour instead of firing every missed wave at once. The
  daily reset runs before the tier guard, so the completed stage cannot leak
  into the next day's first scheduled tier. The staff panel can advance a
  selected tier with `game.event.colosseum`; the same admission, elixir,
  wave and exit rules run for 12 minutes from the early start. An early start
  replaces that tier's scheduled session for the same local day in the current
  process. Day claims and operation receipts are not durable across restarts.
  Active events, pending player exits, claimed tiers and passed schedules block
  a new start; epoch/revision checks and receipts fence stale or repeated
  commands. Owner rule (2026-10-23): all event-generator monsters in N/M/A
  deal at most 1 damage per physical or spell hit, before player absorption;
  zero-damage results remain zero. Other monsters sharing those templates
  retain their damage. PvP retains the existing PK-mode requirement. These
  internal server adjustments are `MODERNIZACAO_COMPATIVEL`, not a native
  7.48 parity claim, and require no client change. Tests: `TestColosseum*`.
  Source and automated tests only; deployment and gameplay validation pending.
- OX arena (7.59 `quizmode`, `quizdoor`, `quizresultx`, `quizresulto`): staff
  panel "OX arena" (`game.event.ox`). "Start OX event" enables quiz mode and
  opens all six gates in one World command. Starting an already enabled event
  does not reopen gates locked for an active question. OX has no automatic
  schedule. With quiz mode on the Entrance_Ticket
  1737 is spent and teleports to the `quizArena` (1340,1492) of its
  instances.json rule 51; with quiz mode off it keeps this
  project's Big Cube ticket (instances.json rule 51) instead of the 7.59
  `_NN_Only_quiz_time` reply. Results move the losing side to (1341,1465) and
  revive the dead there. Tests: `TestOX*`, `TestOXEventHTTPAuthCSRFAndRevocation`.
- Elixir_Notice (3170) shared volatile 91 with Mount_Recovery_Potion, so using
  it raised an equipped mount to level 100. It is now `no_direct_use` (server
  rule and client route `Interaction`).
- Throwing Knife (94): the current skill catalog and client/server cooldown
  paths both use five seconds. The reported +9 glove interaction still needs
  native 7.48 verification; no cooldown change was made.
- Earring +10: the current server source uses a 16% success chance. The +11
  chance remains unverified and must not be treated as a native value.
- Mana Control: the owner keeps the 90% MP absorption rule.
- Lightning Storm (37): each 8-second tick now hits as a Thunderbolt (33) cast
  by the owner (W2PP ProcessAffect Type 22), instead of the bare affect value
  (about 300). Test: `TestLightningStormTickHitsAsThunderbolt`.
- PvP skill effects (`MODERNIZACAO_COMPATIVEL`). Poison Mist (40) takes its
  periodic value from `TickType` and deals four ticks at 8/16/24/32 seconds.
  Lightning Storm (37) and Elemental Stream (54) now use their periodic
  Thunderbolt (33) and Anger of Gnom (52) attacks against eligible PvP targets.
  The pulses exclude party and guild allies. They share the six-target limit
  with PvE, which fills slots first. Enchant Frost (74) gives damaging bow hits
  a 50% chance to apply
  the 7.48 Blizzard movement penalty. This applies the recovered 7.59
  hit rule to the 7.48 catalog. The help's separate attack-speed penalty
  still needs native 7.48 evidence. Automated tests use catalog entries
  and combat packets. Client acceptance is pending.
- Native client checks (7.48 Ghidra): the `guildoff` control 299 and the
  `'`/`"` key match the native (`FUN_004662c5`, `FUN_0045288b`). Holy
  Judgement (30) uses the native TMSkillJudgement type 0, constructor,
  destructor and visual gate (`FUN_00489a3e`, `FUN_004e6590`, `FUN_004e74b5`,
  `FUN_004e754b`); no static defect found, an in-game capture is needed.
- Noatun gate lead: `TMGate::FrameMove` marks a gate closed and unauthorized
  beyond 33 tiles and applies closed collision until the server resends it;
  server item view range is 32. The 7.48 native export confirms that local
  behavior. Source correction removes only the target-distance close/delete;
  authoritative gate updates and visibility removal remain intact. The
  `-NoDeploy` client build and source contract test passed; the candidate
  `build/temporary/client-build/TMProject748/Release/WYD.exe` has SHA-256
  `A4C78CFA74786F6A9573B5887A09D73DDE37888873BB4A80E3A1F6AF3C40A5FC`.
  It was not installed or tested in game; see the [gate evidence record](../.agents/research/client748/flows/gameplay/gate-target-distance-closure.md).
- Premium no-life mount HUD: the client projected zero `EF_MOUNTHP` for timed
  and KR premium mount items, leaving a one-pixel yellow residue in the bar.
  `mount_health::DisplayMaximum` and `DisplayCurrent` now project these items
  as full for the HUD only. Ordinary mount HP and server gameplay values are
  unchanged. A follow-up regression found two UI paths that hid IDs 3980–3999
  after the full projection. The hide was removed. CoreDataSafetyTests covers
  IDs 3980, 3990, 4216 and 6007, and FieldSceneSafetyTests checks both the
  projection and visibility contract. The native DX11 build passed. Candidate
  hashes and checks are in the
  [current DX11 receipt](client/performance-and-visuals-plan.md#native-runtime-branch-removal).
  See the [regression correction evidence](#regression-correction-evidence--2026-11-28) for the owner confirmation.


### November 2 mount and crash evidence

Correction receipt: `build/temporary/client-build/mount-crash-20261102/REPORT.md`.
The original November 2 EXE/PDB pair is preserved beside the report.
The October 30 image was recovered from `build/patch/patch-48016.zip`.
Its RSDS, timestamp and image size match the dump. Static calls and the saved
TMScene vtable identify recursive retirement without substituting current symbols.
The new Release client is installed locally. Go tests, vet and focused race checks pass.
The server correction is built locally; no account change or server restart occurred.
Food points decrease hourly. C.C. can use inventory feed more often to heal damage;
inventory feed consumption and the food-point timer are different operations.

## Client QA follow-up — 2026-12-02

- **Mount name and egg tooltip.** `MODERNIZACAO_COMPATIVEL`. Adult mounts
  display their catalog names. The obsolete format read quiz text as the name
  and interpreted the food value as an item reference. The PT string table now
  localizes required level and incubation time. The EN table keeps its original
  rows. [Mount tooltip](../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L1134)
- **Bargain and retired Extraction.** `EXTENSAO_COORDENADA`. Skill 84 uses
  a confirmed Carry sale. The version-1 quote reserves merchant ID 0 for
  Bargain. The server commits the item, gold and mana together. Skill 83
  remains Discount. The 7.56+ Extraction request has no action in 7.48.
  [Quote contract](client/port-748.md#authoritative-item-use-and-merchant-display-2026-11-02)
- **Rapid Hit.** `MODERNIZACAO_COMPATIVEL`. PvP sends the damage entries in
  one wide attack frame. The 7.48 client schedules each number from its entry
  index. Total damage and the lethal settlement order keep their existing
  authority. PvE stops damage at zero HP. The KR 7.70+ catalog uses skill 79
  for this attack. `FUN_004f1260` keeps one target and `FUN_00559250` builds
  three to six staggered effects. The KR binary SHA-256 is
  `71D2E7746831FAE932313602CFE827575FA3C2A0C61D3566142563B2814C872A`.
  [PvP publication](../SOURCE/SERVER/internal/game/skill_pvp.go#L368)
- **Keyboard.** The WASD movement step in the QA guide was incorrect.
  Movement uses mouse input. The active key bindings remain W for MP, A for
  Combat Control, S for skills, and D for Drop Search.
  [Keyboard controls](client/ui-windows.md#helper-shortcut-audit-and-corrections--2026-10-18)

**AUTOMATED TESTED.** PostgreSQL confirmed Bargain commit and rejection.
Focused race checks covered duplicate submission and indeterminate outcomes.
The QA TCP client observed the item removal and credit. The PvP matrix
confirmed six distinct damage entries against each class. The full Go suite
passed on an isolated PostgreSQL v22 schema. The PT table comparison and the
D3D11 render and field WARP gates passed. Release x86 was built through the
solution and installed with SHA-256
`F07C321CFE73B6E5955D8101777D4E3A929404E5B307F5D6C33168EEBA300EAE`.

**CLIENT-TESTED pending.** Use the feedback QA client on ports 18381 and 18382.
It has a separate database and a high-HP target for the six impacts.

## Consolidated client audit — 2026-12-03

### G05. Private chat routes by the text prefix

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Command and character lookup run
  first. An explicit recipient uses private delivery. The receive handlers
  use the channel color before filtering or removing a chat prefix.
  [Server](../SOURCE/SERVER/internal/game/commands.go#L207) ·
  [Packet contract](wire-opcode-catalog.md)
- **AUTOMATED TESTED.** Ten recipient and prefix cases failed before the
  change and passed afterward. The same cases passed with race detection.
  Two channel worlds in one test process verified the PostgreSQL v22 outbox
  route in an isolated schema. The client probe passed 32 checks, with 12
  failures before the change. Channel and command regression tests passed.
- **CLIENT-TESTED pending.** Send each prefix as private text to a character
  on the same or another channel. Check the recipient, bystander, chat
  filter and literal prefix with the sender in and out of view.

### G08. Numeric editing events can submit an operation

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Only Enter invokes the active
  prompt confirmation from the editor. The OK and Cancel controls keep
  their own paths. [Client](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L1274)
- **AUTOMATED TESTED.** The probe compiled the production dispatch block.
  It passed 128 checks, with 49 failures before the change. It covered
  editor events, the existing blocked mode, and the dead-player guard.
- **CLIENT-TESTED pending.** Fill amount, price, split and donation prompts.
  Edit the text or navigate. Confirm an operation with Enter or OK.

### Build and validation evidence

- The Release x86 solution build passed ArchitectureTests, SocketReceiveTests,
  and CrashCaptureTests. The asset gate in the wrapper rejected a prior
  `TMHuman.cpp` hash mismatch. The solution build used the same active project.
  Two stale test anchors were updated. The chat draft now explicitly initializes
  to its existing default of an empty string.
- The local `SOURCE/CLIENT/client748/WYD.exe` matches the built executable.
  SHA-256 `A0604C2E40EAE7D631B852D64AF28536E805DDE6C665B4C85ED4B4E36AB49ECD`.
- Go vet and the server build passed. The full Go suite with PostgreSQL
  reported failures outside the changed flows. The default local test
  database has schema v21, and some fixtures copy its public tables even
  when given a v22 search path. The run also recorded a load-test bootstrap
  failure and a server process connection loss. The focused G05 PostgreSQL
  test used its own v22 tables.
- Evidence is in `build/gemini-audit-review/phase1/`. The local candidate
  uses the current compiled admission identity. The next release revision
  is assigned in the first commit for the next mandatory patch.

### G01. Entry refusal keeps character selection locked

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. A terminal entry refusal
  sends the 12-byte `0x119` signal before the localized notice. The
  selector settles only a pending request. It keeps the existing button
  cooldown. A second request during a character state read cannot queue
  another result. [Entry contract](login-dispatch.md#character-entry-confirmation)
- **STATICALLY VERIFIED.** The same session can retry after a known
  refusal. Abandoned read results are ignored. An indeterminate write uses
  the existing quarantine and disconnect path. The transfer destination
  remains in the scope of G02.
- **AUTOMATED TESTED.** Synchronous and certified refusals previously sent
  only the notice. A different-slot duplicate could also send a notice
  while the first read was pending. The focused Go tests now verify packet
  order, duplicate suppression, a successful retry on the same session,
  stale read handling, and indeterminate containment. The focused race
  checks and Go vet passed. The cross-language fixture covers the exact
  Go frame through the C++ receive gate.
- **Builds.** The Go game and wire package regression suites passed with
  PostgreSQL integration disabled and the completed focused cases skipped.
  The Go server build, C++ architecture and socket tests, and Release x86
  solution build passed. The standard local installation received
  `WYD.exe` with SHA-256
  `1703EA7E8B11C335EACEECEFBEF3D8350F6956D46B8BB0B9EBEFD7A20D84AF99`.
  Evidence is in `build/gemini-audit-review/g01/`.
- **CLIENT-TESTED pending.** Observe the notice on the selector and retry
  entry over the same connection. Test the destination transfer separately
  with G02.

### G10. Transfer transport failure leaves the field active

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. After source disconnect, the
  client consumes the saved ticket once and validates the candidate endpoint.
  Endpoint, connection and login queue failures use the same path to close the
  socket and show the connection notice in server selection. A destination
  disconnect before entry uses that path too. The `0x114` reply publishes the
  destination channel and endpoint. [Transfer contract](login-dispatch.md#in-world-channel-transfer)
- **STATICALLY VERIFIED.** The candidate uses the existing 116-byte login
  envelope, compiled build identity and opaque ticket. The socket dispatcher
  discards events from the previous connection. The notice uses the current
  locale and transfers with the message panel.
- **AUTOMATED TESTED.** The extracted production transport flow used the
  actual ticket, endpoint and login contracts with simulated socket outcomes.
  Of 41 checks, nine failed before the change and all passed after it. Cases
  cover a wrong ticket while connected, an invalid saved ticket, invalid
  group, incomplete endpoint, invalid port, failed connect, failed queue,
  asynchronous disconnect and successful confirmation.
- **Build.** The architecture tests and incremental Release x86 solution
  build passed. The installed game executable matches the build with SHA-256
  `EB87D169A44A9749739F36DC15F483744A30663A5E13ADDF4777E9E0FC6FD1C1`.
  Prior socket and server package checks cover the unchanged transport and
  server. Evidence is in `build/gemini-audit-review/g10/`.
- **CLIENT-TESTED pending.** Verify the notice and recovery in the game, then
  exercise the destination account and entry phases on two channels with G02.

### G02. Destination admission keeps the old field active

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Separate the destination
  account snapshot from the character result. The account snapshot precedes
  automatic entry, including after an Exchange Stones commit or certified
  rejection. The automatic request uses the normal entry dispatcher with a
  complete header. A recoverable character refusal keeps the destination
  socket for selection. [Contract](login-dispatch.md#in-world-channel-transfer)
- **STATICALLY VERIFIED.** The current socket and scene own the attempt.
  A general notice keeps the attempt pending. Pre-authentication refusal,
  EOF and timeout return to server selection. After the account snapshot,
  `0x119` opens the destination's character selector and the localized
  `0x101` follows. A matching `0x114` enters the field. The old channel's
  in-field selection return remains separate.
- **AUTOMATED TESTED.** The Go baseline reproduced missing-slot refusal and
  entry loss behind the Exchange Stones reservation. The fixed cases and
  pre-authentication checks passed with race detection. The pre-authentication
  cases cover maintenance, rate limit and busy workers, with manual retries
  still available. The Go suite with PostgreSQL-specific cases disabled,
  `go vet`, and the server build passed.
- **PostgreSQL TCP.** Two separate channel processes shared PostgreSQL 18.6.
  A destination character-state read failure produced `0x10A`, `0x119` and
  the localized `0x101` in order. The account lease stayed on channel 2.
  After the read recovered, `0x213` on the same TCP stream received `0x114`.
  A transfer back received the destination `0x10A` and `0x114` without a
  manual character request. Channel 1 acquired the lease. The disposable
  PostgreSQL and both test processes stopped after the check.
- **Client build.** The extracted client logic passed 26 state checks. The
  architecture suite, D3D11 field WARP gate and Release x86 solution build
  passed. The local installation matches the built `WYD.exe` with SHA-256
  `1A062B63E5FCB97BE36654753D532ABEA3934388874480D1ACF23CAC3CB21D06`.
  Evidence is in `build/gemini-audit-review/g02/`.
- **CLIENT-TESTED pending.** Check the notice after a refused transfer and
  retry character selection without logging in again. Check a normal
  transfer in both directions with the installed game client.

### G26. Source refusal leaves channel transfer pending

- **Corrected locally.** `EXTENSAO_COORDENADA`. The client shows a localized
  notice for a duplicate `/srv` request. A refusal from the source releases
  the matching wait before the ticket and shows the server's reason.
  [Transfer contract](login-dispatch.md#in-world-channel-transfer)
- **STATICALLY VERIFIED.** The tagged `0x334` and `0x101` preserve their sizes.
  The server sends the receipt only when the request opts in. Plain notices,
  stale receipts and receipts after a saved ticket preserve the pending state.
  Older servers still use the existing 15-second wait.
- **AUTOMATED TESTED.** The baseline missed receipts for synchronous refusal,
  reservation conflict and activation failure. The fixed cases passed with
  race detection. The Go suite with PostgreSQL cases disabled and the focused
  cases omitted, `go vet` and the server build passed. The first race run
  also selected a historical integration case and found a schema mismatch
  in the default external database. The isolated PostgreSQL check below covers G26.
- **PostgreSQL TCP.** Two channel processes shared an isolated PostgreSQL
  18.6 database. A reservation conflict sent the localized refusal with the
  correct request ID. The source kept the same account lease and the other
  reservation. After the fixture removed that reservation, the same TCP
  connection retried and received one `0x52A` before EOF. Both test processes
  and PostgreSQL stopped after the check.
- **Client build.** The extracted client path consumed the captured TCP
  receipt and passed 14 state checks. Architecture, D3D11 field WARP and
  Release x86 passed. The installed `WYD.exe` matches the build with SHA-256
  `312114A1CE53FAA95F78337C8D1E85891430259F29EDF80EC6BE02403CBD4A2E`.
  Evidence is in `build/gemini-audit-review/g26/`.
- **CLIENT-TESTED pending.** Observe localized feedback for a duplicate and
  a refused request. Retry on the same channel when the restriction clears.

### R01. Periodic clock correction after channel migration

- **Latent in this checkout.** The receive loop retains the previous correction
  timestamp across an accepted clock rebase. Its correction branch requires
  `m_nAdjustTime != 0`. Scene construction and terrain changes are its only
  writers, and all set zero. Successful login and migration still set the
  estimated server clock from the accepted packet independently.
  [Receive loop](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp#L509)
  · [Scene flag](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.h#L152)
  · [Migration rebase](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSessionPackets.cpp#L296)
- **STATICALLY VERIFIED.** Reopen if a production caller enables periodic
  correction. At that point verify the cadence across a rebase and signed
  drift across the 32-bit Tick wrap. The existing guard stays in effect.

### G06. Carry snapshots close unrelated inventory panels

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. A full inventory update
  refreshes the contents and Coin. Visible Trade closes and restores Carry.
  Other panels keep their visibility and mode. A valid artisan reservation
  keeps its highlight. An invalid recipe clears its staging and preview while
  the artisan stays open and any queued reply keeps its owner.
  [Inventory ownership](client/port-748.md#inventory-window-ownership)
- **STATICALLY VERIFIED.** The handler still accepts only the local human's
  snapshot. It copies 64 items and projects 63 cells. It clears the trade
  flags before closure to suppress an extra cancellation. Carry item prompts
  release their targets before the grid removes the old objects. Cargo sales
  keep their own target. The packet and both trade emitters keep their format.
- **AUTOMATED TESTED.** A probe of the production receive path used simulated
  controls. Nine checks failed before the change. All 13 passed after it.
  Cases cover five inventory peers, hidden Carry, visible Trade, artisan slot
  changes, split and sale prompts, remote actors, and the missing-grid path.
  The architecture suite, D3D11 field WARP and Release x86 passed. Installed
  `WYD.exe` SHA-256 is
  `9511E0C4E48C2DD3F8F54918C21F008CE4632171862E6A51EB8C5EFBBADEA9D5`.
  Evidence is in `build/gemini-audit-review/g06/`.
- **CLIENT-TESTED pending.** Make consecutive purchases at a shop that sends
  a full inventory update. Refresh Carry with a recipe staged and confirm the
  kept or cleared staging on the visible artisan panel.

### G18. Shift-click overrides an artisan reservation

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Open a split only in the
  ordinary Carry grid. Both opening and confirmation check the live slot
  and the visible artisan's staged positions. The split editor releases
  its own highlight on cancel. A mount HP byte cannot open the editor.
  [Split contract](client/inventory-stack-and-cp-contract.md#quantity-and-split-ui)
- **STATICALLY VERIFIED.** The client checks the staged item and its source
  slot independently of visual color. A replaced visual cannot confirm a
  split. An eligible source uses the existing `0x2E5` and server update.
- **AUTOMATED TESTED.** Six cases failed in the ten-check baseline. The
  expanded probe passed all 17 checks. It covers a rebuilt Carry visual,
  reserved and free slots, quantities, focus, confirmation, repeat, cancel,
  replacement, and ineligible items. The architecture suite, D3D11 field
  WARP and Release x86 passed. Installed `WYD.exe` SHA-256 is
  `B07612523717D6A41C5474FD0B6852DEA8778DD4A01620BE54073D8CDFE99DA1`.
  Evidence is in `build/gemini-audit-review/g18/`.
- **CLIENT-TESTED pending.** Shift-click a reserved stack while the artisan
  is open. Close the artisan and split the released stack in Carry.

### G19. Hell Gate purchases reject fragmented Carry space

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. All four categories find
  an empty logical cell in the current Carry snapshot before sending `0x2BD`.
  The shop stays open for consecutive purchases. A full inventory gives
  local feedback. A stale confirmation cannot target a different merchant.
  [Hell Gate purchase contract](protocol/hell-gate-store.md#native-client-flow)
- **STATICALLY VERIFIED.** The client uses the 63 visible slots and keeps
  item display independent of capacity. The server owns slot validation,
  payment and inventory mutation. The 24-byte packet keeps its layout.
- **AUTOMATED TESTED.** The extracted confirmation path reproduced the
  weapon, armor and random category failures with one isolated slot. All 14
  checks passed after the change, including consecutive purchases, full
  Carry, empty selection and stale merchant. Architecture and incremental
  Release x86 passed. The installed `WYD.exe` SHA-256 is
  `DF32DE5F84AF118411E5BB63134573FAF3E43DD30306F75EC860E5B57B8DCCB2`.
  Evidence is in `build/gemini-audit-review/g19/`.
- **CLIENT-TESTED pending.** Buy an item with one isolated Carry slot. Verify
  the item and gold update, then repeat with a new empty slot.

### G20. Death and NPC removal leave stale interactions active

- **Closed.** `MODERNIZACAO_COMPATIVEL`. Local death dismisses
  incompatible confirmations before respawn. An NPC prompt carries its owner
  separately from its action argument. Actor removal or loss of range closes
  its interaction. Cargo opened through Backpack stays available when a
  banker leaves. [Inventory ownership](client/port-748.md#inventory-window-ownership)
- **STATICALLY VERIFIED.** Death cleanup runs only for the local field actor.
  Confirmation rechecks NPC range and death state before sending. Queued
  composition, gamble, and premium responses keep their existing ownership.
  Normal NPC interactions use eight tiles and Freyja uses sixteen, matching
  the current server checks. The server retains its own validations.
- **AUTOMATED TESTED.** The focused probe reproduced a stale sale prompt
  blocking respawn. All 17 checks passed with cleanup enabled. Cases include
  unrelated removal, matching despawn, an absent apprentice, rebind,
  Backpack, both distance limits, and pending results. Architecture and
  Release x86 passed for the installed build. The D3D11 field WARP gate
  passed before the final distance adjustment. Installed `WYD.exe` SHA-256 is
  `C3D4EC48D87CDF98ADB85AE92D3EFF0F8898962A8B05BE5757E56B74DCE1C629`.
  Evidence is in `build/gemini-audit-review/g20/`.
- **Follow-up corrected.** `MODERNIZACAO_COMPATIVEL`. Close the scroll and
  griffon selectors on death. Reject confirmation before starting the timer.
  Bind apprentice purchases and city-war confirmations to their own NPC.
  Despawn and loss of range now clear those prompts.
- **Follow-up AUTOMATED TESTED.** Ten focused checks passed after eight
  baseline failures. The portal countdown and apprentice packet controls
  passed on both builds. Evidence is in
  `build/temporary/client-build/g20-g16-g12-followup/g20-*.log`.
- **CLIENT-TESTED, 2026-12-03.** The owner approved G20 in the QA batch.

### G33. Freyja reuses input from another prompt

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. The localized donation
  prompt opens with a fresh draft, decimal wire limit and clean focus state.
  An active confirmation or numeric prompt keeps its owner.
  [Rune Track donation contract](server/rune-track.md)
- **STATICALLY VERIFIED.** Confirmation checks the original NPC and requires
  a positive affordable amount. The request still uses `0x3D1`, 16 bytes.
  The server retains its checks and applies the donation cap after admission.
- **AUTOMATED TESTED.** Four checks failed on the existing prompt. The new
  probe passed 18 checks in each locale, including cancelled and out-of-range
  input, repeated confirmation, explicit `all` and fallback. Architecture,
  Release x86 and the costume dependency check passed. The broader asset
  audit stops at an existing `TMHuman.cpp` classification hash mismatch.
  The affected locale rows and invalid-amount text passed individual checks.
  Installed `WYD.exe` SHA-256 is
  `D128AD53ED9DDEF8E568CD10FBB38E0DB3F6C211F9998AC666B93BA7E81411F1`.
  Evidence is in `build/gemini-audit-review/g33/`.
- **CLIENT-TESTED pending.** Open Freyja after a cancelled text-entry prompt.
  Check the label, enter a legal amount and observe the committed gold update.

### G09. The retired field overwrites selection EXP

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. A normal logout updates
  EXP in the selected slot while the field is active. Scene destruction
  leaves the account snapshot alone. A delayed `0x116` cannot write through a
  retired scene. [Logout contract](login-dispatch.md#return-after-a-committed-character-change)
- **STATICALLY VERIFIED.** The existing four-slot `0x10A` stays authoritative
  after a structural change. The local `0x116` fallback uses the slot index,
  including when two entries share a name. The server format is unchanged.
- **AUTOMATED TESTED.** Two checks failed before the correction. All six
  passed after it. Cases cover the four-slot snapshot, late acknowledgement,
  destruction, duplicate names, normal logout, invalid slots and a pending
  channel transfer. Architecture and Release x86 passed. Installed `WYD.exe`
  SHA-256 is `61C825C0EA6915BC3F4D942EC8019D08496A4C87AFDA01E8BE7D31FB6EA1FEB5`.
  Evidence is in `build/gemini-audit-review/g09/`.
- **CLIENT-TESTED pending.** Check EXP after ordinary logout and after a
  committed character change with two slots that share the same name.

### R03. Ordinary logout leaves selection data stale

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Ordinary logout now uses
  the committed return path. It sends the four-slot `0x10A` snapshot before
  `0x116`, then accepts character entry on the same account connection.
  [Logout contract](login-dispatch.md#return-after-a-committed-character-change)
- **STATICALLY VERIFIED.** The server publishes the snapshot only after the
  save succeeds. The selector reads the bound city from `Score.Merchant`
  bits 7 and 6. It uses the existing localized city names. The entry
  position rules and both packet formats stay unchanged.
- **AUTOMATED TESTED.** The baseline returned a 12-byte acknowledgement
  without the snapshot. Six focused race cases and the additional
  indeterminate-save case passed. The cases verify publication after the
  commit, the correct slot, a preserved sibling, rejection, quarantine,
  and world cleanup. The remaining Go suite without PostgreSQL and `go vet`
  passed. On PostgreSQL 18.6, two channels started on the same database.
  The first channel sent the committed city, gold, and EXP over TCP in the
  expected order and accepted entry on the same socket again. The client
  consumer passed seven checks with a captured TCP snapshot. Architecture
  and Release x86 passed. Installed `WYD.exe` SHA-256
  is `34D6C64A123BAD7BCCCDBAEF04BECA8A732C13069F41DB95FABF3E7C046C4744`.
  Evidence is in `build/gemini-audit-review/r03/`.
- **CLIENT-TESTED pending.** Change the bound city and gold. Log out to
  selection, check the slot details, and reenter the field.

### G07. Delayed relocation closes the shared chat bar

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. After `/relo`, Chat Mode
  keeps the editor ready. Shortcut Mode closes only its own editor and
  releases its focus. The shared chat bar stays visible.
  [Field chat contract](client/port-748.md#field-shortcuts-and-chat-submission)
- **STATICALLY VERIFIED.** Relocation and delayed kingdom commands retain
  separate drafts. Completion clears a matching draft after transport
  acceptance. Changes to the text, active IME composition, and another
  control's focus survive completion. The timer and packet layout stay the same.
- **AUTOMATED TESTED.** Seven cases failed in the baseline probe. All 14
  passed after the change, including both keyboard modes, an active
  confirmation, transport failure, and overlapping delays. Architecture and
  Release x86 passed. Installed `WYD.exe` SHA-256 is
  `B7D71F7232C770A6634FE610FF2E5AB9EA696DF630885D38157409EA9FADF202`.
  Evidence is in `build/gemini-audit-review/g07/`.
- **CLIENT-TESTED pending.** Complete `/relo` in both keyboard modes. During
  the countdown, start typing a new message or open a confirmation.

### G31. Empty Enter leaves the chat editor visible in Shortcut Mode

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Empty Enter closes the
  editor and releases its focus in Shortcut Mode. Chat Mode keeps the
  editor active. [Field chat contract](client/port-748.md#field-shortcuts-and-chat-submission)
- **STATICALLY VERIFIED.** One close routine handles empty Enter, the field
  key fallback, and delayed relocation. It preserves the shared chat bar.
  A fresh Enter can reopen the editor. A held Enter or another active editor
  cannot transfer focus to it.
- **AUTOMATED TESTED.** Six baseline failures passed after the change. The
  probe passed 10 checks, including modal priority and IME composition.
  The 14 relocation checks passed again because that path now uses the
  shared routine. Architecture and Release x86 passed. Installed `WYD.exe`
  SHA-256 is `E618EFF7CD02B8B6C874236DB90877DEF026B8F00AE9DED2B3AADD734F5851DC`.
  Evidence is in `build/gemini-audit-review/g31/`.
- **CLIENT-TESTED pending.** Open the editor in Shortcut Mode. Hold Enter
  with an empty line, then press it again. Repeat an empty Enter in Chat Mode.

### G32. Slash input can reuse a relocation target or corrupt the body

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Read the slash name at
  its actual position in the edit buffer. `/relo` starts a countdown only
  when it receives one target within the existing name field limit.
  [Field chat contract](client/port-748.md#field-shortcuts-and-chat-submission)
- **STATICALLY VERIFIED.** Invalid relocation input leaves the target,
  countdown, and draft untouched. Whisper text starts after the actual
  delimiter. The `0x334` layout, name-only lookup, and locale aliases stay
  the same. The current Go dispatcher has no `/relo` gameplay handler.
- **AUTOMATED TESTED.** Six cases failed in the baseline probe. All 14
  checks passed after the change, including the 13-byte name, spacing, and
  Portuguese encoded text. Architecture and Release x86 passed. Installed
  `WYD.exe` SHA-256 is `A39EEBDA8C2F9CE6ED35357DC549BCE588DF0AEFC0374EFB202BB96F4483603B`.
  Evidence is in `build/gemini-audit-review/g32/`.
- **CLIENT-TESTED pending.** Send a whisper with spaces after the slash.
  Submit `/relo` with no target and check that no countdown starts.

### G17. Literal whisper names show a reply label

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. The client shows `r`
  and `re` as the names sent, using the ordinary whisper row.
  [Field chat contract](client/port-748.md#field-shortcuts-and-chat-submission)
- **STATICALLY VERIFIED.** The server looks up the literal recipient. The
  client keeps the same name, body, query, and command dispatch in `0x334`.
  It adds the local row after transport acceptance. Bounded formatting
  retains both rows for a long body.
- **AUTOMATED TESTED.** Four baseline cases showed the false reply label.
  All ten checks passed after the change. The additional maximum-width
  case preserved both chat rows. Architecture and Release x86 passed.
  Installed `WYD.exe` SHA-256 is
  `3D4C580A0D8F1B10C54B794B1EABFC892AA0F96FA062BCB7DD714D1F08CFDA4C`.
  Evidence is in `build/gemini-audit-review/g17/`.
- **CLIENT-TESTED pending.** Submit `/r` and `/re` with a body. Check the
  displayed destination. Verify a normal whisper and a name-only lookup.

### G11. Escape acts behind the delete-password prompt

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Escape uses the same
  cancellation action as button 921 when the password prompt is visible.
  [Character deletion contract](login-dispatch.md#character-deletion-in-the-748-release-candidate)
- **STATICALLY VERIFIED.** Cancellation clears the password and its IME
  draft. It closes the prompt and releases focus. It keeps the current
  character selected and sends no deletion request. A held Escape cannot
  act on the screen behind the prompt.
- **AUTOMATED TESTED.** Four baseline failures passed after the change.
  All ten checks passed, including modal priority and explicit confirmation
  in the original 44-byte format. Architecture and Release x86 passed.
  Installed `WYD.exe` SHA-256 is
  `F35B8515DC9D47300042F75949456D621820F1AC23EFBA40EB6A5F0E033287E8`.
  Evidence is in `build/gemini-audit-review/g11/`.
- **CLIENT-TESTED pending.** Open the delete-password prompt and type test
  text. Hold Escape, verify the selection, and reopen the prompt.

### G27. Escape leaves an informational notice open

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Escape dismisses a
  visible OK-only notice without an operation listener.
  [Dialog contract](client/port-748.md)
- **STATICALLY VERIFIED.** Hiding the box releases its mouse capture and
  modal routing. Editor focus and modal registration remain available.
  Dialogs with an operation listener use their existing actions.
- **AUTOMATED TESTED.** Two baseline checks failed. All 11 passed after
  the change, including repeat Escape, reopening, mouse OK, and decision
  callbacks. Architecture and Release x86 passed. Installed `WYD.exe`
  SHA-256 is `7010A2543ABF08F7D975B9604091F7CF418E126B4759AAB4D466D525A2788DA6`.
  Evidence is in `build/gemini-audit-review/g27/`.
- **CLIENT-TESTED pending.** Dismiss a character-selection notice with
  Escape. Reopen a notice and verify OK. Verify Escape in a decision box.

### G23. Overflow can erase an accented character in a full editor

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. The game window reads
  UTF-16 character messages and dispatches exact Windows-1252 bytes. A full
  editor preserves its text and composition. [Input contract](client/port-748.md#input-on-release-and-deactivation)
- **STATICALLY VERIFIED.** The keyboard and IME result use one conversion
  path. Unrepresentable characters produce no input event. Backspace removes
  a single committed byte outside composition. Name and password limits,
  focus, submission, and the native child paste destination use the existing
  routes.
- **AUTOMATED TESTED.** The baseline reproduced the erased accent. A window
  probe passed 20 checks on Windows-1252 and 21 in a UTF-8 process. It used
  the production message and edit handlers. It also covered an IME result
  decoded from a Windows-932 pair and the native child paste route.
  Architecture and Release x86 passed. Installed `WYD.exe` SHA-256 is
  `F0F3353089BCA8F149A21D3C59B4CF28CE0309BA0247749FFD024DD371F45976`.
  Evidence is in `build/gemini-audit-review/g23/`.
- **CLIENT-TESTED pending.** Fill chat to its byte limit with an accent at
  the end. Type another character and check Backspace and submission. Check
  the name and password editors and the native paste route.

### G03. C.C. loses a physical target between attacks

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. A physical target
  within pursuit range stays selected while the attack interval runs.
  [Combat Control scheduling](client/combat-control.md#cc-physical-attack-interval)
- **STATICALLY VERIFIED.** A waiting attempt sends neither an attack nor a
  route. Death, removal, and ineligibility still release the target.
  Acquisition adopts a target after an accepted send. The attack timer,
  packet layout, and speed 7 route calculation use their existing paths.
- **AUTOMATED TESTED.** Seven checks failed in the baseline. All 20 passed
  after the change. The probe used the physical C.C. tick and attack method
  with test actors and a transport fixture. It covered a return route after
  target loss, resumed attack and pursuit, transport refusal, and timer wrap.
  Architecture and Release x86 passed. Installed `WYD.exe` SHA-256 is
  `221A835F62C5F694FC4C5347008A34C9BA4FC3550B263B41E4395332F13428FF`.
  Evidence is in `build/gemini-audit-review/g03/`.
- **CLIENT-TESTED pending.** Enable physical C.C. with return to anchor and
  fight a mob away from the anchor. Check the interval between hits, then
  verify return after the mob dies or leaves range.

### G04. Cursor hover can redirect or block a C.C. self buff

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. C.C. supplies the caster
  as the explicit target for Magic Shield, Skill Amplify, and Samaritan.
  [Combat Control scheduling](client/combat-control.md#compatibility-adjustments)
- **STATICALLY VERIFIED.** The client and Go catalogs agree on the target
  types. The automatic scan applies the type 2 and Samaritan rules. Manual,
  area, party, and summon requests retain their target and validation paths.
- **AUTOMATED TESTED.** Nine baseline checks failed. All 30 passed after
  the change. The probe executed the buff scan, target selection, and direct
  packet preparation with the loaded catalog. It covered hovered actors,
  manual ally casts, area dispatch, cooldown, mana, and transport refusal.
  Architecture and Release x86 passed. Installed `WYD.exe` SHA-256 is
  `6DC0341C8C22905CB01BFFE07C0B67100B5F90B325D046E0EED1C760978FC62A`.
  Evidence is in `build/gemini-audit-review/g04/`.
- **CLIENT-TESTED pending.** In C.C., cast the three buffs with the cursor
  over a mob and over a nearby player. Then cast an ally buff manually.

### G21. A rejected automatic cast can use a ground object

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. C.C. rejects failed casts
  without initiating pickup, ground item updates, or Gamble. The manual
  right-click path keeps these actions. Portal travel keeps its movement
  and confirmation path. [Combat Control](client/combat-control.md#cc-ground-interactions)
- **STATICALLY VERIFIED.** Direct automatic attacks return on range and
  path rejection. Scheduled buffs and summons send the automatic invocation
  to `SkillUse`. This method permits ground fallback only for a manual
  invocation without an explicit actor. Pickup and wire formats remain intact.
- **AUTOMATED TESTED.** The baseline failed 20 of 30 focused checks. All 30
  passed after the change. The probe ran the affected cast and input blocks
  with the production ground handler. It used controlled geometry and
  recorded pickup calls, Gamble, `0x374`, timer state, and skill requests.
  Successful manual interactions and the three G04 self targets passed.
  Architecture passed 3,196,329 checks. Release x86 built and the installed
  `WYD.exe` matched `7FD23D28AB8E25F553AA498061BFB5A14791C94B72E76073604AF7C74BCED61E`.
  Evidence is in `build/gemini-audit-review/g21/`.
- **CLIENT-TESTED pending.** Let C.C. reject a cast with a ground item under
  the cursor. Right-click the item and confirm the manual action. Confirm
  portal travel and a valid attack on a target in range.

### G22. Physical attack checks the attacker's guard selector

- **Latent under the current catalog.** `MoveAttack` and `MAutoAttack` read
  the attacker's merchant selector. The manual click already checks the
  target's selector. C.C. already rejects equal nonzero cape sides before
  the suspect branch.
- **STATICALLY VERIFIED.** The 1,034 source NPC definitions contain one
  client selector 15, `Mestre_Hab`. It is a service NPC. The loader limits
  explicit client selectors to NPCs. Attackable guards use selector 0.
  The dynamically spawned war tower also uses selector 0. The server checks
  tower eligibility by battle, space, guild, and kingdom. Its guard kingdom
  check governs initial aggro. It preserves retaliation.
- [Manual click](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombat.cpp#L186)
  · [C.C. attack](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp#L1086)
  · [NPC rules](../SOURCE/SERVER/internal/model/model.go#L1234)
  · [Tower rules](../SOURCE/SERVER/internal/game/guild_wars.go#L334)
- Reopen with an active attacker or attackable target that reaches this
  selector check and changes the result of an otherwise valid attack.
  The static inventory is in `build/gemini-audit-review/g22/catalog.log`.

### G14. Skill approach survives a local transition

- **Closed.** `MODERNIZACAO_COMPATIVEL`. Local relocation, death
  of the selected target, and opening portal UI discard the previous
  approach. [Manual skill approach](client/combat-control.md#manual-skill-approach)
- **STATICALLY VERIFIED.** The local `OnPacketIllusion` branch clears the
  approach before position reset. Route correction and target removal keep
  their existing cancellation. Portal checks clear only on show. The route
  implementation and speed ceiling of 7 retain their A04 evidence.
- **AUTOMATED TESTED.** Six baseline checks failed. All 17 passed after the
  change. The probe used production reset, resume, and portal code. It
  distinguished a local warp from a remote warp, target death from another
  death, and a visible portal from a deferred or rejected opening. It also
  verified a new cast and unrelated queued movement. Architecture passed
  3,196,331 checks. Release x86 built and the installed `WYD.exe` matched
  `61CE9A9D16447677FDFFC4215CC378FD93CD85140C65F0BE7595367EE808248E`.
  Evidence is in `build/gemini-audit-review/g14/`.
- **Follow-up corrected.** `MODERNIZACAO_COMPATIVEL`. An accepted skill 110
  push clears the pending approach before applying movement. A blocked route
  or failed send preserves the approach.
  [Push handler](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L2238)
  [Skill resume](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp#L2117)
- **Follow-up AUTOMATED TESTED.** Two baseline cases failed. All seven passed
  after the fix. The cases cover direct and nearby pushes, the movement packet,
  blocked routes, send failure, distance, and independent queued movement.
  Evidence is in `build/temporary/client-build/g14-r06-followup/g14-*.log`.
- **Follow-up build.** Release x86 passed after the R06 edit was reverted.
  Source comparison confirmed G14 as the only change from that baseline.
  The game and QA copies of `WYD.exe` match SHA-256
  `7B6ACFBE6C21979EDFE8134966E598A3F15D4EB0408E36DDA7105DD5C8FF57BE`.
  Evidence is in `build/temporary/client-build/g14-only-followup/`.
- **QA fixture.** The current Kefra attack path emits physical attacks.
  The isolated fixture in `build/client-qa-audit/kefra/` maps Ice Spear on
  QAEmpurrao to a non-damaging skill 110 cast. The caster and observer both
  received the original single-target cast and monster slide in the TCP check.
  [Server attack path](../SOURCE/SERVER/internal/game/mob_combat.go#L338)
- **QA area scenario.** The owner confirmed the single-target slide in the
  client. The separate local channel 2 now uses one area cast. Both sessions
  received one skill 110 cast and four monster slides with no damage. The mob
  outside the area stayed in place. Reentry restored the targets. Evidence is
  in `build/client-qa-audit/kefra/area/smoke.log`.
- **QA routing verified.** The manual retest used the single-target server on
  port 18381. The client QA override now offers only the area server on port
  18382. Evidence is in `build/client-qa-audit/kefra/area/client-routing-area-only.log`.
- **CLIENT-TESTED, 2026-12-03.** The owner confirmed the area push in the QA
  client and approved G14 in the batch. The QA server recorded the manual
  casts on port 18382 in `build/client-qa-audit/kefra/area/server.stderr.log`.

### G15. Residual actors affect Iron Spear and local routing

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. The three physical
  attack consumers skip dead and retiring actors during secondary searches.
  Local route occupancy skips retired actors and the route owner. Both
  searches visit the last attached actor.
- **STATICALLY VERIFIED.** Secondary targets require positive HP. Route
  occupancy retains active NPCs independently of HP. Existing faction,
  PvP, prediction, packet, and server damage rules still apply.
  [Local attack prediction](client/port-748.md#local-physical-attack-prediction)
  · [Route contract](client/combat-control.md#manual-skill-approach)
- **AUTOMATED TESTED.** Thirteen baseline checks failed. All 17 passed after
  the change. The probe used the three production target loops, the local
  prediction helper, and route occupancy. It covered each retirement flag,
  zero HP, final actors, the route owner, and an ineligible party member.
  Architecture passed 3,196,334 checks. Release x86 built and the installed
  `WYD.exe` matched `C530C027B5C482792938DCF46BCE492D211911AAC67CBCAF234C0E67B8A0DD31`.
  Evidence is in `build/gemini-audit-review/g15/`.
- **CLIENT-TESTED pending.** Test Iron Spear with an active and a disappearing
  actor behind the primary. Move through a tile vacated during removal.
  Confirm an active NPC still shortens the local route.

### G28. Arena revival can lose the local ground shade

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Retain the local shade
  recovery through a warp. Recover the shade once after positive `0x181`
  vitals. Preserve the existing animation and shade settings.
  [Ground shade contract](client/port-748.md#ground-shade-after-revival)
- **STATICALLY VERIFIED.** A dead arena exit sends `0x366/52` then `0x181/28`
  with HP 1 to its owner. A durable exit publishes those packets after the
  world applies the commit. Corpse removal uses the source view at publication.
  The new actor supplies the observer's vitals. A rejected critical exit
  sends no warp. Indeterminate writes still enter containment.
- **AUTOMATED TESTED.** Go regression tests cover owner and observer packets,
  a late observer, direct and critical exits, OX round settlement, and failures.
  Race checks passed. Isolated PostgreSQL 18.6 and the game TCP listener
  confirmed both packet order and the absence of output before the world ack
  for Coliseum and the OX arena guard. The persisted HP is 1 with the neutral
  entry coordinates. The active warp destination remains session state.
  The client probe passed all ten scenarios. Architecture, both D3D11 WARP
  gates, and Release x86 passed. The installed `WYD.exe` matched SHA-256
  `93CE72510E8DA5BAD1CE8D01CC247B6E16DD48A997D04A6E8757FD27A5908697`.
  The Go suite passed with the default v21 database setting cleared. Go vet
  and the server build passed. Evidence is in `build/gemini-audit-review/g28/`.
- **CLIENT-TESTED pending.** Exit Coliseum and OX while dead. Confirm the
  local shade appears at the destination. Move the revived character and
  verify its appearance from a second client.

### G29. A remote warp places the actor above the arrival effect

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Initialize the remote
  actor and its mount at the world height used by the arrival effect.
  [Remote warp height](client/port-748.md#remote-warp-height)
- **STATICALLY VERIFIED.** `InitPosition` installs the sampled height as the
  current and desired height. `SetPosition` also installs it on the active mesh.
  The local warp resamples terrain after loading. Special Judgement keeps its
  offset. The G14 cancellation still runs before position initialization.
- **AUTOMATED TESTED.** The positioning probe passed seven checks, including
  three that failed before the fix. It uses the production position and mesh
  methods with controlled terrain samples. It covers a remote actor on foot
  and mounted, flat terrain, local warp, and the special arrival offset.
  Architecture, both D3D11 WARP gates, and Release x86 passed. The installed
  `WYD.exe` matched SHA-256
  `025D1E01A43FAF74FDD64ECEB3BEB066C571443CFAACA056F907076438EC9BF3`.
  Evidence is in `build/gemini-audit-review/g29/`.
- **CLIENT-TESTED pending.** Watch a second client arrive on sloped ground on
  foot and mounted. Confirm the model starts at the effect's ground height.

### G16. Undetected Shadow leaves footprints and stale hover

- **Closed.** `MODERNIZACAO_COMPATIVEL`. Apply one observer policy
  to footprint emission and cursor targeting. Clear matching hover on
  visibility changes from affect and detection updates.
  [Shadow visibility](client/port-748.md#shadow-footprints-and-hover)
- **STATICALLY VERIFIED.** Input can consume hover from the last completed
  scene pass. Score affects and the observer's reveal status now clear that
  hover when its actor becomes hidden. Footprints use the same visibility rule.
  Existing footprints retain their original lifetime and terrain restrictions.
- **AUTOMATED TESTED.** All 14 probe scenarios passed after seven baseline
  failures. The probe uses production footprint code and transition guards with
  controlled actor states. Architecture, both D3D11 WARP gates, and Release x86
  passed. The installed `WYD.exe` matched SHA-256
  `C7D1C26AEBD9CFCCC7D693F584924EB7AD7982A68F4BAB00543798DD6816BD5C`.
  Evidence is in `build/gemini-audit-review/g16/`.
- **Follow-up corrected.** `MODERNIZACAO_COMPATIVEL`. The trail respects
  observer visibility at update and draw. Active sparks check their actor at
  draw and stop drawing if the actor is removed.
- **Follow-up AUTOMATED TESTED.** Nine focused checks passed after five
  baseline failures. Cases cover hidden actors, reveal, the local caster,
  existing sparks, an active weapon enchant, and owner removal. Evidence is
  in `build/temporary/client-build/g20-g16-g12-followup/g16-*.log`.
- **CLIENT-TESTED, 2026-12-03.** The owner approved G16 in the QA batch.

### G12. Terrain picking fallback samples the wrong mask cell

- **Closed.** `MODERNIZACAO_COMPATIVEL`. Check the mask cell at the
  fallback ray hit. Reject the blocked value and let each block own its cells.
  [Terrain picking mask](client/port-748.md#terrain-picking-mask)
- **STATICALLY VERIFIED.** The loader writes four mask cells per terrain tile.
  The old fallback read tile indices as mask indices. Both triangles now use
  the hit position and keep the existing tile height tolerance and view check.
- **AUTOMATED TESTED.** The probe passed all eight scenarios after three
  baseline failures. It uses the production ray, projection, terrain query,
  and scene query. It covers the shipped `Field0129.trn`, ordinary ground,
  both triangles, signed and blocked heights, autorun, and a region seam.
  Architecture, the D3D11 field WARP gate, and Release x86 passed. The installed
  `WYD.exe` matched SHA-256
  `AADA4D65D44BBC8959B357819263E3181B021EB6A2B43AF4933E5836A86C701E`.
  Evidence is in `build/gemini-audit-review/g12/`.
- **Follow-up corrected.** `MODERNIZACAO_COMPATIVEL`. Cap both exclusive
  fallback bounds at 64 so the search includes tile 63.
- **Follow-up AUTOMATED TESTED.** The five new ray cases failed before and
  passed after. They cover both mask cells on each final edge and the corner.
  Evidence is in `build/temporary/client-build/g20-g16-g12-followup/g12-*.log`.
- **G20, G16, and G12 follow-up build.** Release x86 and the D3D11 render
  and field WARP gates passed. The game and QA copies of `WYD.exe` match
  SHA-256 `21F9860ED8054B791027E8A36476CD28CB3C3A1373C66B115AD0AA14DF97A821`.
  Build, WARP, and install logs are in `build/temporary/client-build/g20-g16-g12-followup/`.
- **CLIENT-TESTED, 2026-12-03.** The owner approved G12 in the QA batch.

### G24. A new music track starts at the renderer's default volume

- **Confirmed and corrected locally.** `MODERNIZACAO_COMPATIVEL`. Apply the
  window's focus policy to each new music renderer before `Run`. Abort the
  start if the volume write fails.
  [Music volume contract](client/port-748.md#music-volume-and-graph-notifications)
- **STATICALLY VERIFIED.** The first track, normal zone changes, and
  `PlayMusic2` reach the same start path. Regular field music updates require
  an active window. Selection scenes can request music independently.
- **AUTOMATED TESTED.** The isolated DirectShow probe measured the live
  renderer at the `Run` boundary. Before the fix, it reported 0 during all
  tested starts, including the inactive window. After the fix it reported
  -2500 with focus and -10000 without it. Focus restoration, disabled music,
  injected render failure and injected volume failure passed. The probe used
  silent WAV fixtures and dispatched the production activation logic.
  Architecture and Release x86 passed. Evidence is in
  `build/gemini-audit-review/g24-g25/`.
- **CLIENT-TESTED pending.** Test shipped tracks with the saved volume low.
  Change scenes while minimized and restore the game window.

### G25. Delayed music notifications can restart a stopped graph

- **Confirmed and corrected locally.** `MODERNIZACAO_COMPATIVEL`. Route
  notifications by playback cycle. Unregister and drain events after stop.
  Preserve normal playback loops for the current graph.
  [Graph notification contract](client/port-748.md#music-volume-and-graph-notifications)
- **STATICALLY VERIFIED.** DirectShow posts a window message separately from
  its event queue. The message carries the cycle value in `lParam`. A message
  can arrive after its graph stops or is released.
  [SetNotifyWindow](https://learn.microsoft.com/en-us/windows/win32/api/control/nf-control-imediaeventex-setnotifywindow)
- **AUTOMATED TESTED.** Real completion events restarted a stopped graph
  before the fix. A message posted by a destroyed graph could also consume a
  completion from its replacement. After the fix, both cases passed. The
  replacement with a longer track already passed before the fix. Current
  completions still loop, and messages with no manager remain harmless.
  Architecture and Release x86 passed. The installed `WYD.exe` for G24 and
  G25 matched SHA-256
  `1A4A6554031DDEDDDEED1080AB36E15608448721FBBF50BA3882FC351FA6090A`.
  Evidence is in `build/gemini-audit-review/g24-g25/`.
- **CLIENT-TESTED pending.** Change zones or return to selection as a track
  ends. Confirm that the current track loops and the prior track stays stopped.

### G30. The Kefra effect branch writes the attacker's destination

- **Latent under the shipped rules.** The secondary branch writes the
  attacker's position field while it schedules the target's event.
  The same packet has already assigned the current skill to the attacker.
- **STATICALLY VERIFIED.** Recovery and Haste target players in the active
  support flow. The shipped summon spell lists do not give those skills to a
  caster that targets Kefra. Thunderbolt uses a separate branch. Slow Slash can
  enter the Kefra branch. Both Slow Slash effects use a start position and the
  target pointer when creating the visual.
  [Attack events](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp)
  [Slow Slash](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp)
  [Support targets](../SOURCE/SERVER/internal/game/affects.go)
- **AUTOMATED TESTED.** Seven production-excerpt checks confirmed the write,
  the earlier effect replacement, and the two scheduled Slow Slash visuals.
  Assigning the midpoint to the target in the fixture produced identical
  visual constructor arguments. Evidence is in `build/gemini-audit-review/g30/`.
- Reopen if a supported cast can apply a destination-reading effect to Kefra.

### R06. Reported magic critical number lifetime

- **Closed as a false positive for WYD-Go 7.48.** Critical hits are physical
  only. Spell result packets leave the critical flag clear. The reported
  number is in a legacy client branch outside the supported combat flow.
  [Combat rule](client/combat-control.md#critical-hits)
  [Spell packet](../SOURCE/SERVER/internal/wire/codec.go#L787)
  [Physical packet](../SOURCE/SERVER/internal/wire/codec.go#L641)
- **Superseded evidence.** The previous probe supplied the critical flag on
  a synthetic spell result. Its logs and build receipt remain in
  `build/temporary/client-build/g14-r06-followup/`. The timing edit was reverted.
  See the [G14 build](#g14-skill-approach-survives-a-local-transition).

### G34. An initial weapon drop on the secondary hand uses the wrong slot

- **Confirmed and corrected.** Native grid 339 redirects the first weapon to
  main slot 6. The adapter used a later-client control ID for that decision.
  A two-handed weapon was rejected when dropped on the secondary hand, even
  when it met the requirements and both slots were empty.
- **STATICALLY VERIFIED.** The preview and drop now check the same slot. The
  regular 20-byte swap applies the redirect. Shields and eligible second weapons
  still use slot 7. Ctrl-right uses its existing input path.
  [Native evidence](../.agents/research/client748/flows/ui/secondary-hand-weapon-drop.md)
- **AUTOMATED TESTED.** Twelve checks passed after four baseline failures. Every
  preview sent zero packets. Each valid drop sent a single swap with the expected
  equipment and Carry slots. Architecture, WARP field and Release x86 passed.
  The installed `WYD.exe` matched SHA-256
  `775C9DE8FED7F9C07AB78CE99B905BA4094AD3AE38B4FA892CEEC31C9DB6AB2D`.
  Evidence is in `build/gemini-audit-review/g34/`.
- **Follow-up.** The old release path sent two swaps for one gesture. See
  [R08](#r08-a-mouse-release-sends-two-inventory-swaps).
- **CLIENT-TESTED pending.** Drop a two-handed weapon on the secondary hand
  with both slots empty. Then check a shield and two compatible weapons.

### R04. Portal selection can interrupt an item interaction

- **Confirmed and corrected.** `MODERNIZACAO_COMPATIVEL`. While editing trade
  gold, a click outside the editor could reach Griphon Master at `(2115, 2080)`.
  The flight selector closed the trade and discarded the draft. Starting trade
  or an artisan interaction could also leave an earlier portal selector visible.
- **STATICALLY VERIFIED.** The editor owns the entire mouse event. Item panel
  owners cancel a visible portal selector. Button close and Escape clear the
  staged selection. A hidden selector cannot confirm. The confirmed scroll
  countdown retains its item check.
  [Portal selection and item panels](client/port-748.md#portal-selection-and-item-panels)
- **AUTOMATED TESTED.** Eleven checks passed after six baseline failures. The
  harness executes the production input gate, panel transition, close callback
  and confirmation guard with controlled UI state. Architecture, WARP field
  and Release x86 passed. The installed `WYD.exe` matched SHA-256
  `D92555BAF2378BC63E7A173188E9067DA469EAFB38A73F8A0726AD23322B88E4`.
  Evidence is in `build/gemini-audit-review/r04/`.
- **CLIENT-TESTED pending.** With trade gold open beside Griphon Master, click
  the NPC outside the editor. Verify the draft and trade remain active.
  Open a hunting scroll selector, accept a trade, and check that no warp starts.

### R08. A mouse release sends two inventory swaps

- **Confirmed in game on the R04 candidate.** The `qainicio` session logged
  30 accepted swaps in 15 identical pairs. The second swap restored the
  original positions. Examples cover Carry, Cargo, and unequip.
- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. G34 removed the release
  of the pending drag source. The grid now claims that source before sending
  a swap. The nested scene dispatch and the outer mouse release share it.
  The swap packet, equipment routing, and server rules retain their formats
  and validation. [Swap handler](../SOURCE/CLIENT/TMProject748/internal/ui/SGridCommerce.cpp#L1046)
- **AUTOMATED TESTED.** Eight focused checks passed after reproducing the
  duplicate send. Cases cover Carry, Cargo, cross-storage, unequip, two-handed
  weapon, shield and same-cell drops. Independent releases still send one
  swap each. Architecture tests and the incremental Release x86 build passed.
  Both local installations match SHA-256
  `27873BCC8A650A43FD3EC3A35883630EBE0586D56ABE9C1E05E3877A5788730E`.
  Evidence is in `build/client-qa-audit/swap-*.log`.
- **CLIENT-TESTED pending.** Reopen the QA client. Move an item between two
  Carry cells, unequip to a free Carry cell, and change a Cargo slot at the
  warehouse. Each valid release must apply once.

### R09. Celestial capes reuse the Elite icons

- **Observed in QA.** QAOrigem displayed the Elite icon for the Master cape
  in the equipment window. The item preview forced mesh 27 and texture 27
  for item 3199, with equivalent overrides for items 3197 and 3198.
- **Corrected locally.** `PARIDADE_NATIVA`. The item grid uses mesh 2880 and
  catalog textures 31, 32, and 33 for the three Master capes. The native
  constructor at `0x0040D13E` uses the catalog texture for that mesh.
  [Item preview](../SOURCE/CLIENT/TMProject748/internal/ui/GridItemPresentation.h#L11)
- **AUTOMATED TESTED.** The grid tests, asset audit, both Direct3D WARP gates,
  and Release x86 passed. Base, EN, and PT catalogs resolve the three textures
  in both local copies. Installed `WYD.exe` SHA-256 is
  `8AAA7FDBD9002D6046AFEDC25704CF6779CB67362D37329E9977F754B6F4FBF5`.
  Evidence is in `build/temporary/client-build/celestial-cape-icon/`.
- **CLIENT-TESTED pending.** Reopen the QA client and inspect QAOrigem's cape
  in Equipment and Carry.

## Deep client audit follow-up — 2026-12-03

### DA-01. Entry waits for a deleted character

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. After the deletion snapshot,
  deferred entry for the empty slot receives the existing `0x119` refusal
  and localized notice. The client holds its entry lock until this result.
  Entry that starts before password verification keeps its existing priority.
  [Selection contract](login-dispatch.md#character-entry-confirmation)
- **AUTOMATED TESTED.** The focused regression failed without a reply
  before the change and passed after it. The race check passed. PostgreSQL
  18.6 with an isolated v22 schema confirmed commit, selection snapshot,
  refusal, an empty slot, and a session that stays open.
  Evidence is in `build/gemini-deep-audit-20261203/da-01-*.log`.
- **Release validation.** The selection harness verifies the localized refusal
  for an invalid slot. It also verifies that closed and quarantined sessions
  stay silent. The Go suite passed in `build/client-7482/patch-48202/go-test-final.log`.

### DA-02. Score updates reset the owner buff clock

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. Only the full owner affect
  snapshot sets the clock for the HUD and automatic recast. Score packets
  still update the compact visual affects. The server retains expiry ownership.
  [Combat Control](client/combat-control.md#compatibility-adjustments)
- **AUTOMATED TESTED.** The client architecture check verifies the two
  packet paths, the HUD read, and the automatic recast read.

### DA-03. Combat Control spends feed while its control is off

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. At 0%, Combat Control skips both
  automatic feed triggers. Positive settings keep the two triggers and
  priority. Manual feeding remains available. The EN/PT controls retain
  their existing labels.
  [Combat Control priority](client/combat-control.md#existing-scheduling-policy)
- **AUTOMATED TESTED.** The client architecture check covers the off gate
  and the existing consumable order.

### DA-04. A party refresh interrupts password editing

- **Corrected.** `MODERNIZACAO_COMPATIVEL`. The open password edit stays
  enabled during a pending refresh. Confirmation remains gated on the
  reply. Group revision checks still cancel stale prompts.
  [Party Manager flow](protocol/party-manager.md#player-flow)
- **AUTOMATED TESTED.** The client architecture check verifies edit
  availability and pending confirmation.

### Build and acceptance

The Release x86 client build and architecture suite passed. The same
graphics paths passed both WARP gates. The installed `client748/WYD.exe`
matches SHA-256
`80D2E1BE7069342AC1E5E12C4B7EB78020BBEAD87AFA8FB3949CA93ADB2275A0`.
The local server executable compiled successfully. Build evidence is in
`build/gemini-deep-audit-20261203/client-fixes*.log`.

**CLIENT-TESTED (owner visual acceptance, 2026-12-04).** The owner confirmed
the corrections from this review. The later [48202 receipt](../.agents/research/release-history.md#patch-48202)
records build provenance, server activation, and the owner decision.

## Client audit follow-up — 2026-12-09

### B08#03. The final ground waypoint exceeds the route bound

- **STATICALLY VERIFIED.** The route table holds 48 waypoints. Its producer
  repeats the destination in unused entries. At index 47, interpolation and
  terrain sampling read past the table, and facing could use index zero.
  The reported gameplay crash remains unconfirmed.
- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. At index 47, position,
  terrain, facing, arrival, and route recalculation reuse the final waypoint.
  [Movement policy](../SOURCE/CLIENT/TMProject748/internal/game/entities/HumanMovementPolicy.h)
- **AUTOMATED TESTED.** Release Win32 `ArchitectureTests` passed 3,196,348
  checks. The route test covers short-route padding and a composed route at
  capacity. Source checks cover the frame and both recalculation paths.
  The Release x86 client target compiled and linked.
- **CLIENT-TESTED pending.** Check final position, facing, and height at the
  end of short and long ground routes. Check a new move immediately after arrival.

### B13#01. Skeleton initialization leaves undefined state

- **STATICALLY VERIFIED.** Construction cleared 80 of 100 frame aliases.
  Restore already cleared the full table before loading bones. Mount, cape,
  and effect readers can see the output matrix when rendering returns early.
- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Initialize all aliases to
  null and set the attachment output matrix to identity at construction and
  restore. The frame renderer still writes the resolved attachment transform.
  [Skeleton initialization](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp)
- **AUTOMATED TESTED.** A constructor probe with prefilled storage failed
  before the fix and passed after it. The Release x86 target and both WARP
  suites passed. `ArchitectureTests` passed 3,196,352 checks, including a
  sparse hierarchy with bone ID 79 and checks for attachment initialization.
- **CLIENT-TESTED pending.** Inspect mounted actors and capes when they first
  appear and after a scene transition.

### B01#01. Failed mesh startup enters server selection

- **STATICALLY VERIFIED.** The prior close request was queued. The same frame
  still entered server selection with a partially initialized mesh manager.
- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Dispatch the existing
  close handler immediately. Skip scene transition and remaining frame work.
  [Startup loop](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp)
- **AUTOMATED TESTED.** An isolated probe executed the production startup
  branch with simulated success and failure. Failure requests close once and
  skips scene and frame work. Success enters server selection once. The
  Release x86 target compiled and linked. `ArchitectureTests` checks that
  the failure branch closes and skips server selection.
- **CLIENT-TESTED pending.** Verify server selection on a normal launch and
  cleanup after a controlled asset initialization failure in a test copy.

### B18#01. The mix description loader rejects list boxes

- **STATICALLY VERIFIED.** `SListBox` records its type. The base getter
  returned `NONE` for every control, so the mix loader rejected valid lists.
- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Return the control's
  recorded type and keep the loader's list-box check.
  [Control type getter](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp)
- **AUTOMATED TESTED.** A production-excerpt probe loaded five, four, and
  three description rows in EN and PT. The production resolver selected EN
  in an isolated fixture without PT files.
- **CLIENT-TESTED pending.** Open the three artisan panels in EN and PT.

### B18#02. A click outside a checkbox toggles its value

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Require a hit before
  changing the checked value, focus, or event notification.
  [Checkbox input](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SCheckBox.cpp)
- **AUTOMATED TESTED.** The container and checkbox probe covers inside and
  outside edges, focus, notification count, and disabled controls.

### B18#03. Mouse events pass through an active modal

- **STATICALLY VERIFIED.** The modal root restricted initial dispatch, but
  traversal could reach a sibling when the root had no children. An
  unhandled event could still reach field actions, and Ctrl-right could
  bypass the container.
- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Keep dispatch within
  the modal subtree. Consume the current event if it dismisses the modal.
  Route Ctrl-right through the active modal before field actions.
  [Container input](../SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp)
- **AUTOMATED TESTED.** A production-excerpt probe covers sibling isolation,
  field fallthrough, Ctrl-right, dismissal, and the next click.
- **CLIENT-TESTED pending.** Close a modal over the field. Verify that world
  actions resume on the next click and covered controls stay inactive.

### B11#01. Item tooltip height uses an undefined font member

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Use the last row's
  initialized layout height with the existing padding. Remove the unused
  font member.
  [Tooltip height](../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp)
- **AUTOMATED TESTED.** The sizing probe covers four scale factors from
  1.0 to 2.0. `ArchitectureTests` passed 3,196,356 checks. Both WARP suites
  passed. The Release x86 client compiled and linked with all four UI fixes.
- **CLIENT-TESTED pending.** Inspect item and skill tooltips near the screen
  edges at supported scales in EN and PT.

### B09#02. Actor labels can overwrite shared mount HUD visibility

- **STATICALLY VERIFIED.** Both label paths could update the field's shared
  mount controls for any rendered actor. The current compact field layout
  leaves these controls unbound. The reported flicker remains unconfirmed.
- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Use one visibility rule
  in both paths. Only the local actor can update the shared controls.
  [Mount HUD visibility](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp)
- **AUTOMATED TESTED.** A production-excerpt probe checks an unmounted
  observer, a partial layout, air movement, and local dismount.
- **CLIENT-TESTED pending.** Verify mounted and unmounted actors together in
  a layout that binds the optional HUD controls.

### B08#02. Equipment materialization can write another actor's mount HUD

- **STATICALLY VERIFIED.** The regular mount and dismount branches cast the
  current scene before checking its type. The imported mount branch checked
  the scene type. All three paths lacked a shared HUD owner check. Audited
  live callers materialize the field owner. The selection preview uses a
  separate path, so its reported type confusion remains unconfirmed.
- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Check field type and
  local ownership before accessing shared controls. Update each available
  control. Each actor still updates its own overhead mount bar.
  [Equipment materialization](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAppearance.cpp)
- **AUTOMATED TESTED.** Production excerpts cover regular and imported
  mounts, local and remote dismount, partial controls, scene reentry, and
  a selection scene. `ArchitectureTests` passed 3,196,358 checks.
- **CLIENT-TESTED pending.** Verify local mount, dismount, relogin, and
  character preview.

### B06#01. Font brightness adjustment forces opacity

- **STATICALLY VERIFIED.** The only caller passes alpha in the high byte.
  The old packer forced opacity. The caller's top-byte mask excludes the
  reported blue-channel corruption.
- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Preserve the incoming
  alpha bits when packing the adjusted RGB channels.
  [Font color adjustment](../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont2.cpp)
- **AUTOMATED TESTED.** The `StoreText` probe covers transparent, partial,
  and opaque input at the threshold and above it. Both WARP suites passed.
  The field suite measured the three alpha cases in the font mask draw.
  Release x86 compiled with all three color assertions and the mount HUD fixes.
- **CLIENT-TESTED pending.** Inspect text at default and high brightness.

### B03#01. NPC appearance selects an unsupported price unit

- **Partial.** The merchant click overwrites both inferred currency flags.
  The suggested branch change would label Gold purchases with another unit.
  AkeMerchant uses face 59 and helm 1257. MileageTrader uses face 58 and
  helm 1110. Both select the normal merchant route. The quote and purchase
  use Gold. Only flag 1 selects alternate tooltip text.
  [AkeMerchant](../SOURCE/SERVER/data/npcs/AkeMerchant.json)
  [MileageTrader](../SOURCE/SERVER/data/npcs/MileageTrader.json)
  [Merchant handler](../SOURCE/SERVER/internal/game/handlers.go)
- **AUTOMATED TESTED.** The Go merchant tests cover normal Gold settlement,
  native shop classification, skill-master precedence, and premium routing.
  Keep the existing price behavior.

### B03#02. Short field text rows reuse a previous description

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. The field loader uses
  the shared line validator and parses each valid row into a fresh color.
  Preserve the row width, leading space, file selection, and row limit.
  [Field loader](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp)
- **AUTOMATED TESTED.** The production-excerpt probe covers valid rows,
  blank and short records, an invalid color, CRLF, and a final unterminated
  line. ArchitectureTests and Release x86 passed.
- **CLIENT-TESTED pending.** Inspect help and mix descriptions in EN and PT.

### B03#03. Party removal leaves stale labels and minimap markers

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. A targeted removal
  clears the matching actor and row. The server sends zero to clear the
  roster. A managed party or reconnect can retain one member.
  [Client removal](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSocial.cpp)
  [Server roster](../SOURCE/SERVER/internal/game/party.go)
- **AUTOMATED TESTED.** The production-excerpt probe covers targeted and
  repeated removals, a retained member, missing actors, and a full clear.
  A castle team marker regains its team color. Neutral party markers clear.
  The Go party contract tests and Release x86 passed.
- **CLIENT-TESTED pending.** Inspect both clients after removal, disband,
  and reconnect. Check neutral and team markers in the castle.

### B01#06. Shout messages leak when the chat list is absent

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Allocate and
  insert the shout row only when the chat list exists. Remove the unreachable
  flow return and the unused local.
  [Shout handler](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp)
- **STATICALLY VERIFIED.** The allocation is inside the chat-list guard. The
  handler returns from each field and non-field branch.
- **AUTOMATED TESTED.** SceneDisconnectContractTests verifies the allocation
  order and the absence of the unreachable return. ArchitectureTests passed
  3,196,439 checks. The Release x86 target compiled and linked.
- **CLIENT-TESTED pending.** Receive a shout while the chat list is absent,
  then reopen chat and receive a normal message.

### B17#01. Mix Carry drops enter cube and delete handlers

- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Mix 3 and Mix 6 reuse
  grid values 17 and 23. Use the Carry control identity before either
  special handler. Keep receptacle staging ahead of the drop dispatch.
  [Drop routing](../SOURCE/CLIENT/TMProject748/internal/ui/SGridCommerce.cpp)
- **AUTOMATED TESTED.** The production-excerpt probe covers both Carry
  routes, staging precedence, the original non-Carry handlers, and a missing
  cursor. ArchitectureTests and Release x86 passed.
- **CLIENT-TESTED pending.** Open Mix 3 and Mix 6. Move an item within Carry,
  then stage and remove it through the mix control.

### B18#13. Conditional draw-list cleanup leaves dangling geometry

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove cursor
  and text geometry whenever its layer is active. Do not depend on the
  current cursor style or comma mode after the frame list was built.
  [Cursor cleanup](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SCursor.cpp)
  [Text cleanup](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SText.cpp)
- **STATICALLY VERIFIED.** The destructors now inspect each queued geometry's
  `nLayer` and remove it from the owning scene list. The active state may
  change before destruction without leaving a list entry.
- **AUTOMATED TESTED.** UiModeContractTests guards both destructor contracts.
  ArchitectureTests passed 3,196,438 checks. Release x86 and both WARP gates
  passed.
- **CLIENT-TESTED pending.** Change cursor pickup state and comma text mode
  after a frame update, then close the owning scene.

### B04b#04. Mix item deletion leaves shared UI aliases

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Clear hover,
  drag, sale and cursor aliases before deleting mix clones. Reset the hover
  index and detach the cursor when it owns the deleted clone. Check the mix
  packet before removing a staged item.
  [Mix cleanup](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMix.cpp)
  [Shared cleanup](../SOURCE/CLIENT/TMProject748/internal/app/scenes/FieldActionPolicy.h)
- **STATICALLY VERIFIED.** `ClearNativeMix`, `RefreshNativeMixPreview` and
  `TryRemoveNativeMixItem` all use the shared release path. A missing packet
  now returns before `PickupItem`.
- **AUTOMATED TESTED.** The production-excerpt probe covers panel clearing,
  preview refresh, missing packets, original inventory ownership, aliases,
  cursor detachment and repeated cleanup. FieldActionSafetyTests covers the
  same alias contract. ArchitectureTests passed 3,196,436 checks. Release
  x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Stage and remove items in every mix panel.
  Close and reopen a panel while an item is attached to the cursor.

### B09#01. Negative 0x18A display branch allocates an empty number

- **Partial, duplicate of CL-008.** The negative branch builds empty text.
  The sole server producer sends Aura of Life recovery with a nonnegative
  display value. The native handler also draws recovery for positive gain.
  Keep the agreed recovery presentation.
  [Prior review](../.agents/research/client748-source-audit-2026-11-27.md)
  [Aura recovery trace](../.agents/research/client748/flows/combat/persistent-buff-visuals.md)
- **AUTOMATED TESTED.** Go tests passed for the recovery frame, healing at
  full HP, and rejection for a dead actor.

### B08#01. Both melee effect branches stamp the same timer

- **Duplicate of the December 1 melee report.** The original uses the same
  actor timer for both hands in `FUN_00517231`. The branches read it at
  `0x0051843A` and `0x00519457`. Both stamp it on the skip path as well
  as the emit path at `0x00519159` and `0x00519CA5`.
  Preserve the shared timing decision for repeated arcs.
  [Prior decision and client acceptance](#combat-visuals--2026-12-01)
- **AUTOMATED TESTED.** ArchitectureTests checks the wrap-safe elapsed
  helper and the shared timer sites. Playback at different frame rates
  remains a client acceptance check.

### B08#04. Mounted walk scales the rider interval

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Both clients
  select the animation table interval for monster motion after a successful
  clip selection. The mounted human walk path differed. Scale the computed
  mount interval through the existing mount scale helper.
  [Native interval evidence](../.agents/research/client748/flows/movement/mounted-walk-frame-interval.md)
- **AUTOMATED TESTED.** The excerpt failed on the baseline and passed after
  the change. It covers different speed and scale values, a dismount and
  a missing mount mesh. ArchitectureTests and Release x86 passed.
- **CLIENT-TESTED pending.** Compare walking, running and transitions on
  the rider and observer clients.

### B19#01–04. Audit test fixtures and missing assertions

- **Corrected.** The three tracked fixtures match HEAD. Go and C++ loaded
  them from root `testdata/protocol/` with an initially absent `build/`.
  [First delivery](../.agents/handoffs/client748-audit-correction-plan.md#first-delivery--recover-the-shared-packet-tests)
- **Corrected.** The portal assertion extracts the named method. The Hell Gate
  assertion checks both anchors and their order before taking a substring.
  [Portal assertion](../SOURCE/CLIENT/TMProject748/tests/FieldSceneSafetyTests.cpp)
  [Hell Gate assertions](../SOURCE/CLIENT/TMProject748/tests/HellStoreClickContractTests.cpp)
- **AUTOMATED TESTED.** Removing each anchor in an isolated excerpt reports
  its named failure. ArchitectureTests passed with both anchors present.

### B17#02. Auto Trade layer assignment during insertion

- **Disproved.** `AddRenderControlItem` records the draw layer after
  successful insertion. The grid destructor uses that layer to remove
  the geometry. Removal scans all layers for an existing entry.
  The Auto Trade call uses this same insertion path.
  [Grid owner](../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp)
  [Draw-list API](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp)
- **AUTOMATED TESTED.** ArchitectureTests covers insertion, cross-layer
  duplicates, removal, and repeated removal.

### B16#01. Selection Judgement keeps a mesh beyond its controller

- **Corrected, MODERNIZACAO_COMPATIVEL.** Type 1 now gives its scene-owned
  mesh the controller's 300 ms lifetime. Preserve the 3000 ms animation
  cycle and the independent lifetimes of other types.
  [Effect implementation](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillJudgement.cpp)
- **AUTOMATED TESTED.** The lifetime probe failed before the correction.
  It passed ten selection cycles, a finite combat variant, and scene teardown.
  EffectSafetyTests, Release x86, and both WARP gates passed.
- **CLIENT-TESTED pending.** Repeat character selection and compare the
  selection and combat effects in the game.

### B13#02. Deferred weapon trails retain a skin mesh pointer

- **Corrected, MODERNIZACAO_COMPATIVEL.** Skin destruction and trail
  replacement clear both links before marking the trail and glow for
  deletion. Validate the owner and skeleton slot before creating a trail.
  [Trail owner](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp)
- **AUTOMATED TESTED.** The lifetime probe reproduced the stale pointer.
  It passed owner destruction, replacement, repeated retirement, and
  cleanup without a manager. EffectSafetyTests, Release x86, and both
  WARP gates passed.
- **CLIENT-TESTED pending.** Check repeated weapon swaps and scene changes
  with enchanted weapons on both hands.

### B14#04–05. Tree and leaf state persists into later DX11 draws

- **Corrected, MODERNIZACAO_COMPATIVEL.** Scope the tree alpha reference
  and the leaf draw state. Restore the incoming values after each draw.
  [Tree draw](../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMTree.cpp)
  [Leaf draw](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMLeaf.cpp)
- **AUTOMATED TESTED.** A production excerpt reproduced altered state
  in both draw orders. Both orders now restore state. WARP preserved the
  next object's semitransparent pixels for both tree alpha references.
  ArchitectureTests, field WARP, and Release x86 passed.
- On 2026-12-10, the [explicit DX11 skin pass](#b1012-ambient-skins-use-implicit-render-state)
  superseded the leaf scope. Keep the original fade, blend, depth behavior,
  and texture-alpha mode. The leaf draw no longer writes shared slots.
- **CLIENT-TESTED pending.** Compare successive vegetation and effects
  on a physical GPU.

### B01#03. Packet clock correction is inactive in current scenes

- **Disproved for the current client flow.** The legacy correction uses
  absolute unsigned comparisons. Its scene gate, `m_nAdjustTime`, defaults
  to zero and every assignment keeps it at zero. The live login and field
  synchronization use their own `SetServerTime` calls.
  [Packet dispatch](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp)
  [Scene gate](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneGround.cpp)
  [Field synchronization](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSessionPackets.cpp)
- **STATICALLY VERIFIED.** Preserve the packet path's `GetServerTime` call.
  It updates the shared clock used to stamp outgoing packets.
  [Outgoing stamp](../SOURCE/CLIENT/TMProject748/internal/platform/windows/CPSock.cpp)

### B01#04. The logo halves overlap at 1600 pixels

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Place the
  left half one scaled panel width before the center. Place the right half
  at the center. Keep the original panel dimensions and vertical offsets.
  [Scene layout](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp)
- **STATICALLY VERIFIED.** The shipped and reference `logo1.wyt` and
  `logo2.wyt` match by hash. They have separate 256-pixel quads and zero
  texture destination offset. The registered native layout uses the
  special 1600 branch. The separation changes that branch deliberately.
  [Native layout record](../.agents/research/client748/flows/ui/server-selection-layout-lifecycle.md)
- **AUTOMATED TESTED.** The source probe reproduced the overlap. It now
  verifies adjacent halves and matching heights at widths 800, 1024,
  1280, and 1600. Release x86, ArchitectureTests, socket receive, and all
  three WARP gates passed. The verified executable is installed for local QA.
- **CLIENT-TESTED pending.** Compare the logo at 1600 and 1280 on the
  selection screen. Check the center seam and the complete artwork.

### B01#05. Login and selection fades miss their endpoints

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Apply the
  final color to the selection root and login artwork after the deadline.
  The login captions keep their translucent button background so the
  underlying artwork stays visible. Remove overwritten color writes.
  [Scene fades](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp)
  [Presentation contract](client/port-748.md#asset-loaders)
- **STATICALLY VERIFIED.** The login panel uses texture set `-162` and
  the two caption hit areas use `-2`. The negative set paths read the
  draw color. Making the captions opaque would cover part of the artwork.
  [UI quad submission](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp)
- **AUTOMATED TESTED.** The shared probe failed nine baseline checks and
  passed 53 after both changes. It covers the first frame at the deadline,
  a late frame, tick wrap, normal interpolation, and return endpoints.
  [Architecture contracts](../SOURCE/CLIENT/TMProject748/tests/SceneDisconnectContractTests.cpp)
- **CLIENT-TESTED pending.** Select a channel and verify that the login
  artwork and captions reach full visibility. Press Escape and check
  the returned server list.

### B01#07. The character class index stays in range

- **Disproved.** The quotient branch requires a signed remainder of `1`.
  Negative inputs have a nonpositive remainder and use the fallback. The
  other branch requires a remainder from `6` to `9` and subtracts `6`.
  The final upper check keeps the index in the four-entry array.
  [Character selection](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharSceneInput.cpp)
- **AUTOMATED TESTED.** The production index calculation stayed within
  bounds for all 65,536 signed item indices.

### B11#02. The 2D refinement overlay has no shipped atlas

- **Disproved for the distributed client.** The nine scale presets limit a
  legacy 2D draw with an atlas. The shipped texture table leaves slot 338
  empty. The mesh-backed item renderer has its own refinement draw.
  [Sprite draw](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp)
  [Item routing](../SOURCE/CLIENT/TMProject748/internal/ui/SGridItem.cpp)
- **STATICALLY VERIFIED.** The shipped EN and PT tables contain no rows with
  a sprite, valid texture index, and positive catalog equipment position.
  Instance effects can also supply the position. No affected stock item
  was identified in those tables.
  [Item position](../SOURCE/CLIENT/TMProject748/internal/core/BasedefItems.cpp)
- **AUTOMATED TESTED.** A production-excerpt probe with an injected atlas
  reproduced the resolution limit. The production adapter could not load
  the atlas from the distributed texture table. Asset inspection confirmed
  the empty slot. Preserve the renderer for this finding.

### B11#03. The timer constructor publishes an uninitialized clock

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Application
  startup already seeded the clock before creating scene owners. Seed it
  in the constructor before publishing the shared pointer. Keep packet
  synchronization and the scene delay on their existing paths.
  [Clock](../SOURCE/CLIENT/TMProject748/internal/platform/windows/TimerManager.cpp)
  [Startup](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp)
- **AUTOMATED TESTED.** The architecture check verifies constructor and
  startup ordering. The production fixture reads the clock before its first
  explicit synchronization and checks the initial timestamp and elapsed time.
  [Production fixture](../SOURCE/CLIENT/TMProject748/tests/D3D11FrameRendererTests.cpp)

### B11#04. Device defaults and startup activation have different owners

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Initialize
  the base device dimensions, color depth, and TNT flag. The audit's null
  application access already had a guard. Remove the unpaired pause counter.
  `NewApp` owns activation at device startup and finalization.
  [Device defaults](../SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DDevice.h)
  [Application startup](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp)
- **AUTOMATED TESTED.** The production adapter fixture verified base
  construction without an application and checked all four defaults.

### B11#05. Animated numbers assume valid text and lifecycle state

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Guard absent text
  before reading typed glyphs. Initialize the render scale. Hide and retire
  expired nodes before calculating progress. Limit the alpha conversion to
  its valid range. Remove the unused speed and delay fields.
  [Animated font](../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont3.cpp)
- **STATICALLY VERIFIED.** Reviewed callers pass text and a positive lifetime.
  The normal first frame keeps the node hidden until `FrameMove` sets its
  scale. The reported first-frame failure remains unproven in that flow.
- **AUTOMATED TESTED.** The production-excerpt probe failed six cases on the
  prior code and passed all 15 after correction. It covers start, midlife,
  skipped expiry, zero lifetime, tick wrap, critical motion, and alpha bounds.
  The production adapter checked absent text, initial scale, and delayed
  visibility. Release x86, ArchitectureTests, SocketReceiveTests, and all
  three WARP gates passed.
  [Production fixture](../SOURCE/CLIENT/TMProject748/tests/D3D11FrameRendererTests.cpp)
- **CLIENT-TESTED pending.** Compare ordinary and critical damage numbers
  and experience text through appearance, motion, fade, and removal.

### B11#06. Failed mesh initialization publishes an incomplete manager

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Keep the
  allocation local during initialization. Publish the owner and shared
  pointer together after all assets load. Failed attempts delete the
  partial data. Finalization clears both pointers and the readiness flag.
  [Startup and teardown](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp)
  [Mesh resources](../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp)
- **AUTOMATED TESTED.** The fixture checked two failed attempts with missing
  assets, recovery with the installed assets, reuse, and finalization.
  [Mesh startup fixture](../SOURCE/CLIENT/TMProject748/tests/D3D11FrameRendererTests.cpp#L121)

### B11#07. Music startup can retain a partial graph

- **Confirmed in part, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Check path conversion before replacing the current graph. Clean the
  candidate graph after a failed filter, volume, or run operation. Use
  `CleanGraph` to stop playback with the existing `FAILED` check.
  [Music startup](../SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp)
- **STATICALLY VERIFIED.** Both application constructors request one
  channel. Focus events use channel zero. The audit's nonzero channel
  and invalid count paths need synthetic inputs. Guard construction,
  stop, and volume indexes. The earlier cleanup removed `GetVolume`.
  [Earlier retirement](#b1117-unused-directshow-methods-and-state)
  [Music contract](client/port-748.md#music-volume-and-graph-notifications)
- **AUTOMATED TESTED.** The production-method probe injected conversion,
  source filter, pin, render, volume, and playback failures. It verifies
  cleanup, recovery, the saved focus volume, and acceptance of `S_FALSE`
  when stopping. Release x86 and ArchitectureTests passed.
- **CLIENT-TESTED pending.** Switch regions, let a track loop, and switch
  window focus. Verify the track and configured volume.

### B11#10. DirectSound setup leaves partial state and masks buffer errors

- **Confirmed in part, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Publish the manager after device and listener setup. Release partial
  interfaces on failure. Discard old cached sounds before device retry.
  Skip empty buffer slots when applying volume, stopping, or resetting.
  Stop and reset retain the first failure and visit the remaining buffers.
  [Device and buffer operations](../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp)
- **STATICALLY VERIFIED.** Published sounds already require all buffer
  allocations to succeed. Sparse buffer tests exercise a defensive path.
  Active `Play` callers pass priority and flags or use the defaults. Keep
  their volume policy. `SetSoundVolumeByIndex` and `CStreamingSound` were
  removed in the earlier cleanup.
  [Audio retirement](#b1118-unused-audio-paths-and-wav-reader-lifecycle)
- **AUTOMATED TESTED.** The combined audio probe failed 18 of 37 baseline
  cases. It passes all 44 checks with successful and rejected setup,
  retry, null buffers, and different HRESULT failures. ArchitectureTests
  passed 3,201,844 checks and SocketReceiveTests passed 295.
  [Regression contracts](../SOURCE/CLIENT/TMProject748/tests/DeviceResourceSafetyTests.cpp)
- **CLIENT-TESTED pending.** Change effects volume, replay overlapping
  combat sounds, and verify that weather attenuation still applies.

### B11#09. Draw and picking paths accept invalid dependencies

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Skip affected
  primitive draws when a required renderer, texture, glyph buffer, or control
  is absent. Reject invalid viewports or camera matrices before returning a
  ray. Ground picking returns its miss value. Item, gate, and character
  picking clear their own hover state.
  [Primitive draws](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp)
  [Camera ray](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDeviceState.cpp)
- **AUTOMATED TESTED.** The production adapter checked absent draw inputs,
  centered and offset rays, invalid camera state, ground misses, and recovery.
  Release x86, ArchitectureTests, SocketReceiveTests, and all three WARP gates
  passed. The standalone WER gate remains pending.
  [Camera and primitive fixture](../SOURCE/CLIENT/TMProject748/tests/D3D11FrameRendererTests.cpp#L56)
- **CLIENT-TESTED pending.** Verify server selection and resume from a
  minimized window. Check terrain, ground items, gates, and characters after
  restoring the window and resizing the client.

### B12#03. Startup retains a renderer after pipeline creation fails

- **Partial, corrected, MODERNIZACAO_COMPATIVEL.** Startup now destroys
  the incomplete renderer before returning failure and logs the original
  HRESULT. Existing `BeginFrame` recovery already releases resources and
  tries to open again when its retry budget permits.
  [Startup owner](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp)
  [Frame recovery](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp)
- **AUTOMATED TESTED.** With injected pipeline failures, the production
  excerpts verified startup cleanup, error propagation, and repeated
  recovery with backoff. ArchitectureTests and Release x86 passed.
  The injected failures used stand-in device and pipeline objects.

### B12#04. Font quads retain the earlier top-edge coordinates

- **STATICALLY VERIFIED, partial.** The right top corner samples
  half a texel below the left. The pre-DX11 `TMFont2::Render` calls
  `RenderDevice::RenderRectC` with the same four UV coordinates at
  `48fe8a794`. The review did not establish a visual defect in this
  sampling. Keep the existing coordinates until a visual comparison
  establishes the expected change.
  [Font draw](../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont2.cpp#L329)
  [Quad coordinates](../SOURCE/CLIENT/TMProject748/internal/render/ScreenQuads.h#L26)
- **AUTOMATED TESTED.** The WARP field suite passed the current EN/PT
  font draws and reduced-stroke filtering. Coverage checks establish
  that text renders. They do not compare individual glyph edges.

### B10#13 and B19#08. Ground item lock helper has no production caller

- **Retired.** Removed the unused `WithLockedVertices` template and its
  mock-only checks. Keep the A16-08 assertion on the native DX11 draw.
  [Ground item assertions](../SOURCE/CLIENT/TMProject748/tests/HumanStateSafetyTests.cpp)
- **AUTOMATED TESTED.** ArchitectureTests and Release x86 passed. The
  field WARP gate passed ground item refinement and both dye modes.

### B12#02. Minimap and guild mark uploads drop device loss

- **Corrected, MODERNIZACAO_COMPATIVEL.** Route both uploads through
  the renderer's frame result. Treat removal and reset as device loss.
  Keep the previous minimap view and interval after ordinary upload failures.
  Retain guild bitmaps so the next device can recreate their views.
  [Texture uploads](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TextureUpload11.cpp)
  [Frame recovery](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp)
- **AUTOMATED TESTED.** Production upload excerpts with stand-in device
  calls reproduced the dropped errors. They verified both minimap creation
  stages, guild upload, retry, preservation of the last view, and cache release.
  Release x86 and both WARP gates passed. The field gate verified partial
  minimap pixels, suppression after a recorded loss, and guild view recreation.
- **CLIENT-TESTED pending.** Verify minimap and guild marks after device
  loss during gameplay. The injected results do not prove a hardware loss.

### B14#03. Terrain query helpers accept coordinates outside their arrays

- **Partial, corrected, MODERNIZACAO_COMPATIVEL.** The scene already checks
  which block contains the requested position. The terrain loader already
  calculates interior normals and copies them to the block borders.
  Guard direct queries before conversion or array access. Preserve the
  scene's default tile type and the normal helper's upward fallback.
  [Terrain queries](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundQueries.cpp)
  [Normal construction](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGround.cpp)
- **AUTOMATED TESTED.** A production excerpt with checked arrays reproduced
  reads outside the arrays. The corrected probe passed 16,384 surface
  attributes, 3,844 interior normals, block edges, and nonfinite inputs.
  ArchitectureTests, both WARP gates, and Release x86 passed.
- **CLIENT-TESTED pending.** Compare footsteps and terrain lighting at
  block transitions during gameplay.

### B09#10. Route replanning selects a waypoint after the last slot

- **Duplicate of B08#03.** Both `TMHuman::GetRoute` and `OnPacketMove`
  use `ground_route::NextWaypoint` after halfway progress. The helper
  returns slot 47 at the last waypoint.
  [Movement correction](#b0803-the-final-ground-waypoint-exceeds-the-route-bound)
  [Local replanning](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMovement.cpp)
  [Packet replanning](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp)

### B16#04. Fire visibility postpones controller expiry

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Advance expiry
  before visibility. Release both follow aliases after halfway progress.
  Use the existing clamped age for the controller and shade.
  [Fire controller](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillFire.cpp)
  [Shade expiry](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMShade.cpp)
- **STATICALLY VERIFIED.** Ordinary clock progression already cleared the
  owner before shade expiry. The reported stale shade sequence requires
  additional conditions. A clock step before the shade's creation tick
  underflowed its old unsigned age. Hidden controllers could retain their
  follow aliases and postpone expiry. The scene still owns the shade.
- **AUTOMATED TESTED.** The production-excerpt probe reproduced early shade
  retirement before correction. The corrected probe preserved visible
  emission, exact lifetime boundaries, independent shade fading, and clock
  wrap. Hidden expiry and halfway detachment passed. Permanent timing and
  source contracts guard the corrected ordering. ArchitectureTests passed
  3,196,428 checks. Release x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Verify Fire following, fade, repeated casts,
  owner removal, and scene changes in gameplay. WARP does not execute the
  production Fire controller.

### B06#07. A child destructor invalidates the saved sibling pointer

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The parent
  saved the next child before deletion. A child destructor could destroy
  that sibling and leave the saved pointer invalid. Read the current first
  child after each deletion. Preserve child unlinking and subtree ownership.
  [Tree destructor](../SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp)
- **AUTOMATED TESTED.** The production-excerpt probe failed on the old
  destructor when one child removed its next sibling. The corrected probe
  passed. ArchitectureTests now compiles the production TreeNode source.
  Its regression covers 64 repeated teardown cycles, sibling removal,
  surviving links, nested descendants, and an unlinked subtree. All checks,
  the Release x86 build, and both WARP gates passed.
  [Production node regression](../SOURCE/CLIENT/TMProject748/tests/TreeNodeTests.cpp)
- **CLIENT-TESTED pending.** Exercise repeated scene changes and exit during
  active effects. The isolated test proves the destructive sibling case,
  but does not establish its frequency in gameplay.

### B06#03. DirectInput setup leaks interfaces after a failed step

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Route each
  DirectInput setup failure through `EventTranslator::Finalize` so every
  interface created before the failure is released.
  [Input setup](../SOURCE/CLIENT/TMProject748/internal/core/EventTranslator.cpp)
- **STATICALLY VERIFIED.** `InitializeInputDevice` releases the existing
  mouse and DirectInput interfaces after each failed setup call. `Finalize`
  remains safe before acquisition completes.
- **AUTOMATED TESTED.** UiModeContractTests guards the cleanup path.
  ArchitectureTests passed 3,196,440 checks. The Release x86 target compiled
  and linked.
- **CLIENT-TESTED pending.** Exercise mouse device creation, data format and
  cooperative-level failures on a test machine.

### B09#20. Avatar transformation allocates an arrow without a scene container

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Check the
  current scene and effect container before creating avatar transformation
  arrows. Remove the redundant post-allocation checks.
  [Avatar transformation](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp)
- **STATICALLY VERIFIED.** The guard runs before the first allocation in the
  type-one transformation path. A missing scene or container returns without
  creating an unattached arrow.
- **AUTOMATED TESTED.** EntitySafetyTests guards the production method order.
  ArchitectureTests passed 3,196,441 checks. The Release x86 target compiled
  and linked.
- **CLIENT-TESTED pending.** Trigger avatar transformation during scene
  replacement and confirm that the effect appears after the new scene loads.

### B10#11. Item billboards leak without a scene container

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The item
  initialization path created the 28 billboard effects for item `1727` even
  when the field scene or its effect container was absent. Reinitialization
  also replaced old effect pointers before releasing them. Release attached
  nodes through the object manager and delete unattached nodes directly. Skip
  all new effect allocations until a live container exists.
  [Item effects](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMItem.cpp)
- **STATICALLY VERIFIED.** `InitObject` releases the special effect and each
  billboard before reinitialization. Special and item-`1727` billboards are
  allocated only when the field effect container exists. A missing scene or
  container leaves no new effect pointer.
- **AUTOMATED TESTED.** EntitySafetyTests guards the allocation and release
  ordering. ArchitectureTests passed 3,196,442 checks. Release x86 compiled
  and linked. D3D11RenderTests and D3D11FieldSceneTests passed under WARP.
- **CLIENT-TESTED pending.** Exercise item `1727` creation, repeated
  initialization, scene replacement and field teardown on a physical client.

### B10#02. Arrow impact effects lose the flight direction

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. `TMArrow` moved
  `m_vecCurrentPos` to the target before calling `ReleaseEffect`. The impact
  routine then normalized the difference between target and current position,
  producing a zero vector for the shade offset, critical particle velocity
  and slash billboard rotation axis. Use the target minus start segment.
  [Arrow impact](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp)
- **STATICALLY VERIFIED.** `ReleaseEffect` now derives both horizontal
  components from `m_vecStartPos` and keeps the endpoint for the impact
  position. Zero-length arrows still produce the existing zero direction.
- **AUTOMATED TESTED.** EntitySafetyTests guards the production expression
  and rejects the old current-position expression. ArchitectureTests passed
  3,196,443 checks. Release x86 compiled and linked. D3D11RenderTests and
  D3D11FieldSceneTests passed under WARP.
- **CLIENT-TESTED pending.** Exercise normal and critical arrows at multiple
  ranges and heights, including the first frame at impact and scene changes.

### B10#03. Arrow and beam timing fails at the tick wrap

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Absolute
  tick comparisons stopped arrow flight and blocked beam updates across
  the 32-bit wrap. The beam also used zero to mark shortening as inactive.
  Use elapsed time and retain zero as a valid shortening tick.
  [Arrow timing](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp)
  [Beam timing](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard3.cpp)
- **STATICALLY VERIFIED.** Flight and impact use the same frame tick.
  Ordinary and spinning projectiles retain their respective expiry
  boundaries. A retired beam stops updating its vertices. This also
  resolves the `TMEffectBillBoard3` part of B15#06.
- **AUTOMATED TESTED.** The production-excerpt probe failed 10 of 15
  checks against HEAD and passed all 15 against the working tree. It
  covered motion, impact, retraction at tick zero, clock correction,
  repeat-free expiry, and a projectile without a mesh. ArchitectureTests
  passed 3,196,447 checks. Release x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Verify arrow travel, impact, and beam
  retraction in a physical client session with controlled ticks.

### B10#06. A gate can retain the glow from its previous mesh

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  `OnPacketCreateItem` can reinitialize a gate with the same item ID.
  `InitGate` previously retired the old glow only when the replacement
  mesh also used a glow. Retire it before switching on the valid mesh.
  [Field caller](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneWorld.cpp)
  [Gate effects](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMGate.cpp)
- **STATICALLY VERIFIED.** The gate owns a distinct glow pointer. A valid
  replacement or gate destruction detaches and retires that glow. An
  invalid item keeps the previous glow. Allocation requires a scene effect
  container. The base item retains its own effect. The server's rune slate
  refresh removes the old object before sending its replacement. That
  refresh provides no evidence of an in-place change in gameplay.
  [Rune slate refresh](../SOURCE/SERVER/internal/game/magic_chamber_runes.go)
- **AUTOMATED TESTED.** The production-excerpt probe failed three of seven
  checks against HEAD and passed all eight against the working tree. It
  covered four glow colors, replacement, removal, repeated initialization,
  missing container, base item ownership, and destruction. ArchitectureTests
  passed 3,196,449 checks. Release x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Verify gate refresh, transition height, and
  scene exit. A live gate-to-gate mesh change remains unobserved.

### B15#01. The sword swing draw keeps the earlier transform

- **Confirmed, corrected locally.** `PARIDADE_NATIVA`. The stock
  client submits the composed Z spin and preserves the first two
  mesh textures. The DX11 draw now uses the composed matrix, the native
  force 4 Y angle and length multiplier, and the original texture
  override of 201 on layer three.
  [Native evidence](../.agents/research/client748/flows/combat/sword-force-render.md)
  [Swing force](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L230)
  [Swing draw](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L175)
- **AUTOMATED TESTED.** The prior excerpt failed 51 of 75 matrix
  comparisons. The corrected excerpt passed all 75 and all 77 draw
  metadata checks. It covered forces 1 through 5, tick wrap, hidden
  effects, and unavailable meshes. ArchitectureTests passed
  3,196,514 checks. Release x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Verify local and observed force swings.

### B15#02. Snick Attack uses the captured target position

- **STATICALLY VERIFIED.** The motion 6 owner branch reads the effect's
  own Z coordinate. Its only producer passes a null owner and supplies
  the target position. The familiar constructor's sixth level uses
  motion 5. Preserve the working heading. [Snick Attack](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L2020)
  [Familiar setup](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L1064)
  [Direction](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSkinMesh.cpp#L553)

### B15#03. Spirit Change recomputes wing color each frame

- **STATICALLY VERIFIED.** The wing producer sets fade mode 2 for all
  three wings. FrameMove calculates base color from elapsed progress
  before applying the motion 10 multiplier. The multiplier uses that
  frame's base color. [Wing setup](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillSpChange.cpp#L29)
  [Frame color](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSkinMesh.cpp#L303)
- **AUTOMATED TESTED.** A production-excerpt probe compared sparse and
  frequent updates at the same elapsed time. All 90 checks passed
  across three wing layers and six phases.
- **STATICALLY VERIFIED.** Combat effects 48 and 49 supply color indices
  0 and 1. Effect 50 supplies index 2. The named motion paths initialize
  their skin before scene insertion. Invalidation retains the skin
  object. No live null-skin or invalid-color path was found.
  [Combat producers](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L1768)
  [Skin initialization](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSkinMesh.cpp#L102)
  [Invalidation](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSkinMesh.cpp#L670)

### B15#04. The water check filters mask 127 on local maps

- **Previous review, local impact unconfirmed.** The type 1
  map dust can produce a splash. Adding 0.25 before comparison prevents
  detection of mask 127. The preceding water check requires a water
  surface above 12.7 for that mask. The review deferred the height correction.
  [Map emitter](../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp#L840)
  [Splash](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectDust.cpp#L135)
  [Water height check](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneGround.cpp#L652)
  [Surface test](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundQueries.cpp#L355)
- **STATICALLY VERIFIED.** A file scan covered 119 local field object
  files and the character object file. It found 424 dust emitters and
  138 water records. The highest water record was about 0.8.
- **Corrected, 2026-12-10.** `MODERNIZACAO_COMPATIVEL`. Check the
  integer mask before applying the offset. Mask 127 uses splash height
  0.25. Keep the water query and all other mask heights.
  [Splash height](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectDust.cpp#L155)
- **AUTOMATED TESTED.** The production calculation matched the former
  height for 383 other inputs and reached 0.25 for mask 127.
  ArchitectureTests and all three WARP graphics gates passed in Release x86.
- **CLIENT-TESTED pending.** Verify the splash on a water surface that
  reaches the mask 127 path.

### B15#05. A clock correction can retire the charge effect early

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The only live
  constructor call creates charge type 0. A clock step backward previously
  retired that effect early. Use elapsed age for progress. The same
  arithmetic preserves the scheduled tick for the dormant type 2 branch.
  [Charge timer](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectCharge.cpp)
  [Combat caller](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp)
- **AUTOMATED TESTED.** The production-excerpt probe verifies rewind, the
  exact deadline, retirement, and a future type 2 start.
- **CLIENT-TESTED pending.** Verify the type 0 charge during combat with
  a controlled clock adjustment.

### B15#06. A clock correction disrupts core effect timers

- **Confirmed with scope correction, corrected locally.**
  `MODERNIZACAO_COMPATIVEL`. The general billboard failed on forward wrap.
  Unsigned elapsed calculations in the other listed effects failed on
  clock step-back. Shade and beam now stop updating after retirement.
  [Shade correction](#b1604-fire-visibility-postpones-controller-expiry)
  [Beam correction](#b1003-arrow-and-beam-timing-fails-at-the-tick-wrap)
  [Billboard timer](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard.cpp)
- **STATICALLY VERIFIED.** General billboard, mesh and start share an
  elapsed clock for effects that can loop indefinitely. Billboard rotation
  consumers sample the same age. Dust, firework, level-up, particle, spark
  and spark 2 preserve their original expiry boundaries. Swing attack
  state accepts tick zero and clears after its existing 1,500 ms deadline.
  [Elapsed clock](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/EffectTiming.h)
  [Swing update](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp)
- **AUTOMATED TESTED.** The combined B15#05–06 production-excerpt probe
  failed 16 of 27 checks against HEAD and passed all 27 after correction.
  ArchitectureTests passed 3,196,479 checks, including the attack packet
  adapter, elapsed-clock recovery, and long-running cycle cases. Release
  x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Verify field effects, combat transitions,
  and scene exit under a controlled clock adjustment.

### B15#07. Mesh effect sectors skip animation and share scale

- **STATICALLY VERIFIED.** The field loader attaches animated meshes to
  sector keys. Draws checked nine keys, and frame updates checked four.
  The draw also wrote instance scale to the mesh cache.
  [Field effect setup](../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp#L805)
  [Mesh cache](../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp#L508)
- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Share the nine-key
  visibility test. Retire finite effects before the sector return. Pass
  instance scale to the existing transform overload. Preserve the
  unkeyed path and mesh 506 in character selection.
  [Mesh effect](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectMesh.cpp#L39)
  [Transform](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMMesh.cpp#L64)
- **AUTOMATED TESTED.** The production-excerpt probe passed 37 of 66
  checks before the correction and all 67 afterward. It covered all
  sectors, expiry boundaries, re-entry, clock corrections, and scale
  isolation. The extra check covered a missing scene. ArchitectureTests
  passed 3,196,512 checks. Release x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Verify field effects during sector changes
  and simultaneous draws of instances with different scales.

### B15#08. Skin effect invalidation retains the live skins

- **STATICALLY VERIFIED.** Invalidation releases frame mesh data.
  Both skin objects retain their configuration. Restore rebuilds their
  frame data. The type 0 guard affects an absent secondary object.
  The live initialization paths create the secondary skin before use.
  [Effect restore](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSkinMesh.cpp#L654)
  [Skin invalidation](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp#L732)
  [Frame invalidation](../SOURCE/CLIENT/TMProject748/internal/core/CFrame.cpp#L52)
- **STATICALLY VERIFIED.** Motion 3 receives its start angle in the
  follow-up producer. Motion 4 receives it from combat effect 50.
  Both assignments precede scene insertion. Keep the existing setup.
  [Follow-up](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSkinMesh.cpp#L74)
  [Combat effect](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L1810)

### B15#09. The unused billboard light path has two owners

- **STATICALLY VERIFIED.** Only the declaration and definition referred
  to `SetLightMap`. It attached a shade to the scene tree and kept a raw
  pointer for direct deletion. Scene destruction can delete an attached
  shade before the billboard that points to it.
- **Corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove the unused
  virtual method, shade member, and related lifetime code. Independent
  skill shade producers still attach their effects to the scene.
  [Billboard](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard.cpp)
  [Scene tree](../SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp)
  [Active Fire shade](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillFire.cpp#L25)
- **AUTOMATED TESTED.** Source scan found no surviving declaration or
  caller. ArchitectureTests passed 3,196,511 checks. Release x86 and
  both WARP gates passed.

### B08#05. Shadow body blending reaches the cape

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Keep the
  Jewel Glasses visibility rule and the additive body and mount pass.
  Set normal cape blending before drawing the cape and actor effects.
  Remove the repeated checks after the visibility gate. Initialize the
  gold armor pass from the scene's default blend factors and reset body
  alpha on each draw.
  [Actor render](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanRender.cpp)
  [Default world state](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDeviceState.cpp)
  [Prior DX11 state audit](../.agents/research/client748-dx11-audit-2026-11-30.md#dx11-004--shared-render-state-within-a-frame)
- **AUTOMATED TESTED.** The extracted production draw states reproduced
  cape carryover and stale gold armor inputs. All 896 scenarios passed
  after the correction, including the ambient draws below.
- **CLIENT-TESTED pending.** Compare the remote shadow with and without
  Jewel Glasses. Check body, mount, cape, and gold armor in both clients.

### B08#06. Character draws use active blend and alpha inputs

- **Partial report, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The
  native renderer uses the shared values for blend, alpha cutoff, depth,
  and inherited effects. Keep these inputs and name the blend factors
  and comparison functions. Every active resolution selects 32 bits.
  Use the existing 32-bit character threshold `0xAA` directly.
  [Resolution table](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp)
  [DX11 consumer](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L976)

### B08#07. Device restoration drops the actor's costume and special skin

- **Confirmed in the restore path, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Missing body
  meshes use the same costume, expanded class, special skin, and scale rules
  as initial creation. Invalidate the cape and mount with the body. The traced
  scene traversal runs during startup, before actors exist. Impact on live
  device recovery remains unverified.
  [Actor restoration](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp)
  [Device contract](client/performance-and-visuals-plan.md#actor-skin-restoration-and-animation-timing)
- **AUTOMATED TESTED.** Two architecture checks reproduced the mismatched
  construction and attachment invalidation. The production-excerpt probe
  verified body recreation, the class 63 flags, and reusable attachments.
  Release x86, the costume catalog check, and three WARP suites passed.
- **CLIENT-TESTED pending.** Check initial appearance and run animation with
  a costume and cape on a mounted actor. Repeat after a graphics recovery.

### B08#08. Motion completion reads the wrong skeleton for costumes

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Read validated
  cut lengths from the rendered body. Use the mount's cut for visible mounted
  death. Preserve the existing visible and hidden timing adjustments.
  [Frame update](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp)
  [Animation index checks](../SOURCE/CLIENT/TMProject748/internal/render/mesh/SkinAnimationIndex.h)
- **AUTOMATED TESTED.** Two architecture checks failed before the correction.
  The shared probe passed 23 cases for B08#07 and B08#08. It covered the
  imported costume rig, mount cut, loaded count, and fixed table bounds.
- **CLIENT-TESTED pending.** Check Double Attack and mounted death with a
  costume that changes the rendered skeleton. Verify one respawn prompt.

### B08#09. Compact Berserk data can set the owner's Dilpunch flag

- **Partial report, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Full owner
  affect updates already clear Dilpunch on expiry. Remove the compact update's
  write because its slot order can differ from the full array. Keep the
  Berserk speed visual. Remove the unused Life Drain flag and repeated reset.
  [Owner affect consumer](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp)
  [Combat contract](client/combat-control.md#compatibility-adjustments)
- **AUTOMATED TESTED.** The owner-state regression failed on the previous
  code. The corrected source contract checks both the full and compact paths.
  ArchitectureTests passed all 3,201,778 checks for this batch.
- **CLIENT-TESTED pending.** Apply and expire the Dilpunch jewel effect. Check
  skill selection while compact score updates arrive during both states.

### B08#10. Actor overlays require available controls

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Use the same
  HP pool for the overhead and target bars. Refresh the target bar on
  score, vitals, and damage updates. Skip absent controls during actor
  updates and drawing. Use the existing terrain lighting when the sky
  is absent. Set the avatar dust color after allocation succeeds.
  [Overlay contract](client/ui-compatibility-matrix.md#actor-health-overlays)
- **AUTOMATED TESTED.** New source checks reproduced the resource pool
  mismatch and missing guards. A production-excerpt probe verified normal
  and expanded pools, death, missing controls, and visibility cleanup.
- **CLIENT-TESTED pending.** Target a mob with expanded HP. Deal damage
  through death. Compare its overhead and target bars.

### B08#11. Legacy costume routes contain unused writes and item cases

- **Partial report, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove
  catalog mesh and skin writes that the legacy selector always overwrites
  before mesh construction. Keep the imported renderer and native base
  costume look order.
  [Native base-costume evidence](../.agents/research/client748/inventory/costume-native-contract.md#base-costume-type-4-texture-selection-2026-12-09)
- **STATICALLY VERIFIED.** The root, PT, and EN item lists have empty records
  for 4378, 4382, 4417, 6301, and 6400. The Go catalog has no rows for those
  IDs. The only legacy selector call excludes 6301 and 6400. Keep the
  dormant case values and the native base renderer's HelmSkin behavior.
- **AUTOMATED TESTED.** The ordering contract and published costume table
  checks passed. The table covers 143 items, 135 renderers, and 187 textures.
- **CLIENT-TESTED pending.** Equip and remove the Skeleton Set and one
  imported costume. Compare the actor's appearance and cape.

### B08#12. Travel effects and motion use unchecked intervals

- **Partial report, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Field
  speed inputs already use 1 through 7, and skin playback handles zero
  frame intervals. The selection preview reads its speed from a local
  record. Bound the calculated movement intervals before conversion.
  Use positive intervals for dust, footprints, and haste.
  [Animation timing contract](client/performance-and-visuals-plan.md#actor-skin-restoration-and-animation-timing)
- **AUTOMATED TESTED.** The production-excerpt probe passed 884 combined
  overlay and timing checks for B08#10 and B08#12. It compared ordinary
  motion cadence with the legacy calculation and covered zero speed,
  negative intervals, and a small positive divisor. ArchitectureTests
  passed 3,201,789 checks. Release x86 and both WARP suites passed.
- **CLIENT-TESTED pending.** Compare walking, running, and effects on foot
  and while mounted. Include the character preview in the check.

### B09#03. Iron Spear secondary player filters disagree

- **Partial report, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Click,
  movement, and automatic attacks share the player filter. Require PK cells
  outside towns and exclude party members. With PK off, use a valid announced
  enemy guild. The server resolves and authorizes the actual target.
  [Combat contract](client/combat-control.md#iron-spear-secondary-player-filter)
- **STATICALLY VERIFIED.** The old castle filter contains conflicting tests.
  `g_bCastleWar` has no active producer that enables it, and `IsInCastleZone`
  returns zero. The live city war uses the announced enemy guild.
  [City-war evidence](../.agents/research/client748/flows/combat/skill-motion-and-secondary-targets.md#current-mapping)
- **AUTOMATED TESTED.** Source checks cover all three attack paths. The
  production-excerpt probe checks both cells, PK mode, party status, and
  valid versus placeholder guild values. Six focused Go regressions passed.
- **CLIENT-TESTED pending.** Attack by click, after movement, and through
  C.C. Check party, town-boundary, and announced enemy-guild targets.

### B09#04. Hit reactions leave HP bars stale or access absent controls

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Project the
  resolved owner HP into both field bars outside air travel. Project normal
  or expanded observer HP into the overhead and target bars. Skip missing
  controls, remove the impossible negative test, and format unsigned vitals.
  [Overlay contract](client/ui-compatibility-matrix.md#actor-health-overlays)
- **AUTOMATED TESTED.** Six new source checks for this lot failed before the
  changes. The corrected ArchitectureTests passed 3,201,792 checks. The
  production-excerpt probe passed 1,038 combined cases, including missing
  scenes and controls, air travel, wide HP, zero HP, and recovery. Release
  x86 and both WARP gates passed. The verified executable is installed locally.
- **CLIENT-TESTED pending.** Take a hit on foot and while mounted. Check
  owner and observer bars when a target takes damage and dies.

### B09#05. Golem skin 2 follows the original particle guard

- **Native behavior verified.** The mesh-1 emitter requires skin 0. Both
  examined 7.48 binaries exit before the internal skin-2 branch. The finding
  identifies unreachable code in both builds. Preserve the Golem appearance.
  [Instruction evidence](../.agents/research/client748/flows/world/golem-effect-variant.md)

### B09#06. BM avatar afterimages use an unsigned interval

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The six
  layers subtract up to 20 milliseconds from the source interval. An unsigned
  underflow can freeze a clone. A zero interval previously used the skin
  animation fallback of 30 milliseconds. Clamp the clone interval to one
  millisecond and keep all positive differences.
  [Animation policy](../SOURCE/CLIENT/TMProject748/internal/game/entities/HumanVisualPolicy.h)
- **AUTOMATED TESTED.** The source check failed before the fix. The new
  checks cover all six layers and source intervals from 0 to 256 milliseconds.
  The production excerpt preserves the animation cut, lifetime, scale, and
  valid cadence. It also covers missing source and clone meshes.
  [Afterimage regression](../SOURCE/CLIENT/TMProject748/tests/HumanStateSafetyTests.cpp)
- **CLIENT-TESTED pending.** Trigger the BeastMaster avatar's third variant.
  Check all six afterimages while standing, moving, and mounted.

### B09#07. Effect deadlines wrap at the server tick boundary

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. A wrapped
  deadline could play early or disappear at tick zero. Store a pending
  deadline separately from its tick value. Keep strict playback after the
  deadline and avatar completion after 1,250 milliseconds. Preserve the
  local cast timestamp rule and follow-up spacing across the wrap.
  [Effect clock](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/EffectTiming.h)
  [Cast scheduling](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp)
- **AUTOMATED TESTED.** The source check failed before the fix. The new
  cases cover a deadline at tick zero, the exact boundary, a double-hit delay,
  and avatar completion across the wrap. In-game cadence remains pending.
  [Effect timing regression](../SOURCE/CLIENT/TMProject748/tests/HumanStateSafetyTests.cpp)

### B09#08. Optional effect meshes and billboards need local guards

- **Confirmed in part, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  The only `RenderEffect` caller already requires the body skin. Guard
  the frame and hide paths that can reach optional skin and billboard fields.
  Apply clone and attachment settings when the skin exists. Keep particle
  emission and follow-ups active during a partial effect setup.
  [Render entry](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanRender.cpp)
  [Effect setup](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp)
  [Effect progression](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSkinMesh.cpp)
- **AUTOMATED TESTED.** The source check failed before the fix. ArchitectureTests
  passed 3,201,798 checks. The production-excerpt probe passed 47 checks
  for missing meshes and billboards, weapon resets, and BM afterimages.
  Both WARP gates and Release x86 passed. The build is installed in the
  repository client. The standalone WER gate remains pending.
- **CLIENT-TESTED pending.** Check Soul, familiars, and Protector when
  buff effects are hidden and enabled again. Repeat after graphics recovery.

### B09#09. Mount setup assumes the rider mesh exists

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Apply the
  rider's cape position when the body mesh exists. Preserve the mount
  restore, scale, animation interval, and Fire Tiger flames.
  [Mount setup](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMounts.cpp)
- **AUTOMATED TESTED.** The source check failed on the baseline. The
  production excerpt covered all three cape positions, an absent rider
  mesh, and dismount cleanup. Both WARP gates passed.
  [Mount regression](../SOURCE/CLIENT/TMProject748/tests/HumanStateSafetyTests.cpp)
- **CLIENT-TESTED pending.** Check the rider and cape for mount skin 20
  and Fire Tiger. Dismount and repeat after graphics recovery.

### B09#11. The Carry update copies the inventory array onto itself

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  The destination and source of the full-array copy alias. Remove that
  copy. Keep the server item snapshot and projection through the active grid.
  [Carry update](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp)
- **AUTOMATED TESTED.** The source check failed on the baseline. The
  production excerpt set and cleared the first, middle, and final test
  slots. Every other slot kept its bytes. The receive suite passed 295 checks.
  [Carry regression](../SOURCE/CLIENT/TMProject748/tests/SceneDisconnectContractTests.cpp)
- **CLIENT-TESTED pending.** Replace and clear items on different inventory
  pages. Verify the cells and quantities.

### B09#12. Guild and summon updates assume actor controls exist

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Keep guild metadata and summon state when optional controls are absent.
  Hide an existing badge when guild membership ends. Bind the badge in
  the field when the shop sign is absent or hidden.
  [Score and clan packets](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp)
  [Guild refresh](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp)
- **AUTOMATED TESTED.** Two source checks failed on the baseline. The
  production excerpt covered badge removal, shop visibility, scene types,
  and summon updates with and without a name label. Release x86 passed and
  the build is installed in the repository client.
  [Control regression](../SOURCE/CLIENT/TMProject748/tests/HumanStateSafetyTests.cpp)
- **CLIENT-TESTED pending.** Check a guild badge before, during, and after
  a shop session. Verify the green summon border and guild removal.

### B09#13. Actor packets assume field objects and compare a wrapping deadline

- **Confirmed, corrected locally.** Classify as MODERNIZACAO_COMPATIVEL.
  Reject destinations outside the active 4,096-cell world before an actor
  applies movement, correction, or warp. Preserve the existing frame size.
  [Action receiver](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp)
  [World dimensions](../SOURCE/SERVER/internal/model/terrain.go)
- Check the scene type before accessing warp or visual-effect state. Skip
  unavailable effect publications. Keep relocation, local mana, animation,
  and air-move cleanup for valid warps. Clear the party list during actor
  removal even when the local actor is absent.
- Keep the date request tick separately from the unset state. Compare
  elapsed server time at the existing one-hour boundary.
- **AUTOMATED TESTED.** Five checks failed before correction. The excerpt
  checks cover the world endpoints, affected action routes, and date
  refresh across wrap, tick zero, and backwards clock adjustment.
  A separate 130-check warp probe covered owner and observer positions,
  hidden actors, missing effects, mana, camera, and air-move cleanup.
  The Go wire suite and five server movement and arrival tests passed.
  Release x86 passed and the build is installed in the repository client.
- **CLIENT-TESTED pending.** Verify movement, a built-in portal and Illusion
  from the owner and observer views. Verify party member removal.

### B09#14. Actor whispers count the sender name twice

- **Confirmed, corrected locally.** Classify as MODERNIZACAO_COMPATIVEL.
  Apply the 55-byte limit to the formatted row. Preserve all tail bytes
  when the encoding boundary falls before the row limit. Keep the separate
  field handler's body limit, channel filters, and colors.
  [Actor whisper](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp)
  [Shared rows](../SOURCE/CLIENT/TMProject748/internal/application/ChatListRows.h)
- **AUTOMATED TESTED.** The source check failed before correction.
  Production excerpts preserved text and colors at 54, 55, and 56 bytes
  with the existing double-byte boundary rule.
- **CLIENT-TESTED pending.** Send a whisper from a visible character near
  the row limit. Check both rows and the PT accents.

### B09#15. Character hover evaluates sound after changing hover state

- **Confirmed, corrected locally.** Classify as MODERNIZACAO_COMPATIVEL.
  Evaluate the entry from the previous hover state. Play sound 52 for the
  selected actor outside the field when the sound is idle. Clear stale
  self-hover on exit or close rejection. Include summon ID 1000 in priority.
  [Actor hover](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp)
- **AUTOMATED TESTED.** The source check failed before correction. The
  production excerpt covered entry, steady hover, exit, an active sound,
  close rejection, and field priority. Both WARP gates passed.
- **CLIENT-TESTED pending.** Hover over a character preview, move away, and
  return. Check the selection cue and target switching in the field.

### B09#16. Common mesh label visibility and bar positions diverge

- **Partially confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Use separate HP and MP positions for common meshes. Hide both bars for
  the hovered boss case. Share the final name, shop, mount, and guild rules
  between both layouts.
- **STATICALLY VERIFIED.** Both render paths already checked the mandatory
  controls in `UpdateLabelPosition`. The guild panel stays optional. Limit
  access to the layout methods to that entry point. Hide the complete label
  set when an actor is hidden. Apply the same rule during timed chat updates.
  [Layouts](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp)
  [Chat visibility](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp)
- **AUTOMATED TESTED.** ArchitectureTests passed 3,201,813 checks. Production
  excerpts covered mounted and unmounted bars, shop signs, boss hover,
  guild marks, and shadow detection. Both WARP gates passed.
- **CLIENT-TESTED pending.** Test a common mesh on foot and mounted. Toggle
  names. Check boss hover, a shop sign, and active chat during concealment.

### B09#17. Overhead chat assumes a name label and unbounded text

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Guard the
  input text, chat control, and timer. Measure the text actually assigned
  to the chat control. Copy up to 255 bytes and terminate the string.
  The guild scene guard was corrected in [B09#12](#b0912-guild-and-summon-updates-assume-actor-controls-exist).
  [Overhead chat](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp)
- **AUTOMATED TESTED.** The source check failed on the baseline. The
  production excerpt passed absent input and control checks, the 40/41
  byte sizing boundary, long input, and PT bytes. All 295 receive checks passed.
- **CLIENT-TESTED pending.** Send short and long overhead messages in EN
  and PT. Check the text, size, and display duration.

### B09#18. Automatic physical pursuit lacks a step limit

- **Confirmed bound gap, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Both attack paths use the same approach calculation. Reject negative
  range and stop after 501 steps, the previous manual limit. Keep the
  established distance metric and route validation.
- **STATICALLY VERIFIED.** Current callers already require a local actor.
  Both methods now guard the scene and that actor at entry.
  [Physical pursuit](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp)
- **AUTOMATED TESTED.** The source checks passed. The production excerpt
  matched the previous manual approach at 25,350 position and range
  combinations. It also checked negative range and the 501/502-step boundary.
- **CLIENT-TESTED pending.** Test click pursuit and C.C. against eligible
  targets inside and outside attack range. Check Shift, fixed mode, and walls.

### B09#19. Legacy death smoke blending on Intel adapters

- **False positive for modern Intel GPUs.** The DXGI adapter classifier enables
  the Intel override for named 810 and 82810 devices. Keep the class 44 smoke
  blend and its named legacy exceptions.
  [Adapter classifier](../SOURCE/CLIENT/TMProject748/internal/platform/windows/AdapterQuirks.h)
  [Death effect](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp)
- **AUTOMATED TESTED.** The architecture suite distinguishes UHD and Iris Xe
  from 82810 and checks the Savage4 flag.

### B09#21. Hunter avatar effects lose their initial height offset

- **Confirmed offset loss, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Keep both constructor heights. Use the mounted position on the horizontal
  axes. Keep the live owner-follow and detached-origin rules.
  [Hunter effect](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp)
  [Rotation update](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectMeshRotate.cpp)
- **STATICALLY VERIFIED.** Heal events 27 and 29 use the same effect. Remove
  the unused local variant. The effect constructor ignores its variant input.
  [Heal constructor](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillHeal.cpp)
- **AUTOMATED TESTED.** The creation probe reproduced the second effect's
  offset loss on foot and mounted. Both cases now retain the 1.5-unit offset.
  The architecture suite and both WARP gates passed.
- **CLIENT-TESTED pending.** Observe variant 1 on foot and mounted. Check the
  initial emission and the orbit that follows. Check both heal events.

### B09#22. Legacy Carnival Mount selects missing meshes

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Use a visual
  table for the 82 supported selectors. Retain the full item ID path, the
  merchant guard, and the existing effective values for the other selectors.
  Preserve selector 44's fourth mesh and the separate previous refinement.
  Keep unresolved original values at their current effective values.
- **STATICALLY VERIFIED.** The owner and observer paths still use the selector.
  Selector 41 referenced missing meshes `hs010120.msh` and `hs010220.msh`.
  Use the available base horse with the same +13 glow as item 4220.
  [Mount selection](client/port-748.md#kr-costume-mount-import-second-batch-2026-10-14)
  [Legacy visual table](../SOURCE/CLIENT/TMProject748/internal/game/entities/HumanVisualPolicy.h)
- **AUTOMATED TESTED.** The production excerpt compared 257 selectors and six
  merchant states. All 1,539 other snapshots matched byte for byte. The three
  accepted selector 41 cases used the fallback. The probe checked its assets.
- **CLIENT-TESTED pending.** Use a replay that selects costume 41. Check the
  horse body and glow on the owner and observer clients. Compare the full item
  ID path and check selector 44's fourth part.

### B09#23. Ground movement assumes the current scene is the field

- **Confirmed defensive gap, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Clear pending ground input for a missing scene, a non-field scene, or a
  foreign actor. Validate ownership before the field cast. Calculate speed
  without a scene. Update the shared speed only for the local actor.
  Remove the unused mount-death argument from every speed call.
  [Ground movement](client/port-748.md#continuous-ground-clicks-at-short-range)
- **STATICALLY VERIFIED.** The live caller already runs in the field.
  Preserve route cadence, flying guards, skill approach, and score/UI order.
- **AUTOMATED TESTED.** The production excerpts cover pending movement,
  scene types, ownership, flying, route failures, and the exact cadence
  boundary. The architecture suite passes the skill and movement checks.
- **CLIENT-TESTED pending.** Hold a ground click, switch maps, and relog.
  Check normal movement and speed on foot and mounted.

### B09#24. RMB, Coin, and unbound equipment slots have distinct contracts

- **RMB and grid cleanup already complete locally.** The receive boundary
  rejects `0x1CF`. Slots 16 and 17 have no bound grid. Keep both structural
  positions for authoritative `0x182` snapshots.
  [RMB retirement](#b0110-regional-and-encode-handlers-have-no-active-flow)
  [Unbound equipment grids](#b04b10-unbound-equipment-and-inventory-grids-duplicate-state)
  [Single-slot update](client/port-748.md#single-slot-update-destination-validation)
- **Coin removal is a false positive.** Stock 7.48 dispatches `0x3AF` to
  the owner Gold update. Keep the reader and its 16-byte minimum. Validate
  local ownership and dependencies before writing the balance.
  `MODERNIZACAO_COMPATIVEL`.
  [Coin evidence and limits](protocol/opcode-compatibility-matrix.md#native-coin-receive-compatibility)
- **AUTOMATED TESTED.** The production excerpt checks missing dependencies,
  preview, field, owner, and observer. The architecture suite keeps the size
  checks and RMB rejection. The Go wire tests check the Gold snapshot bytes.
- **CLIENT-TESTED pending.** Replay `0x3AF` on the field owner. Check the
  balance and redraw. Use a shop or Carry update to check the Go Gold path.

### B10#01. The castle-zone stub adds redundant tests

- **Partially confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  The virtual helper returned zero for every actor. The current combat and
  skill paths had 18 calls. Remove the helper and simplify those predicates.
- **STATICALLY VERIFIED.** The packet `0x3AC` updates `g_bCastleWar2` for
  Noatum. The audit does not establish broken Noatum combat. Keep the map
  check in `IsInCastleZone2` and the coordinate and cape checks in
  `TMHuman::MoveAttack`.
  [Combat targeting](client/combat-control.md#iron-spear-secondary-player-filter)
  [Saved native trace](../.agents/research/client748/flows/gameplay/source-todo-native-review.md)
  [Noatum runtime](guild-wars.md#noatum-and-player-challenge-runtime)
- **AUTOMATED TESTED.** The excerpt check accounts for all 18 call sites
  and compares the simplified predicates at five war-state values. The
  architecture and focused Go war and summon combat tests passed.
- **CLIENT-TESTED pending.** Check normal PK targeting, announced enemy
  guild targeting, and the Noatum phase transition in the field.

### B10#05. A visible ship can lack its animated skin

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Advance
  animation only when the ship is visible and its skin exists. Use the
  frame tick until the timer manager is available.
  [Ship frame update](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMShip.cpp#L61)
- **AUTOMATED TESTED.** The production-method probe passed 72 combinations
  of sector, visibility, skin, and timer state. The architecture and both
  WARP gates passed.
- **CLIENT-TESTED pending.** Check ship animation on entry and after
  returning to its field.

### B10#07. Ground-item methods can read outside the catalog

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The packet
  handler already rejects invalid definition IDs. Apply its `1..6499` rule
  again at direct initialization, object setup, and rendering. Preserve
  the previous valid item if a direct update has an invalid ID.
- **STATICALLY VERIFIED.** Copy at most the fixed catalog name length and
  terminate the display label. Bound the localized Coin label and keep its
  existing amount conversion and resource key.
  [Ground item presentation](client/performance-and-visuals-plan.md#native-ground-item-meshes-2026-11-26)
  [Entity implementation](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMItem.cpp)
- **AUTOMATED TESTED.** Production excerpts cover all 65,536 signed index
  values at the three entry points and seven label cases. The architecture,
  receive, ground-item packet, and WARP checks passed.
- **CLIENT-TESTED pending.** Check a normal item name, a guild item name,
  and a Coin bundle with a value above 255 in the field.

### B10#08. Static field objects skip native fade and cull cases

- **Partially confirmed, corrected locally.** `PARIDADE_NATIVA`. A flagged
  object can fade in any field sector. Unflagged objects can fade in the
  native sectors, with reverse culling when the camera check returns 2.
  Require sector row 28 for both columns 13 and 14.
- **STATICALLY VERIFIED.** Native dungeon emissive lighting uses the blended
  red value for all three channels. The reported RGB defect is a false positive.
  [Native fade and lighting trace](../.agents/research/client748/flows/gameplay/source-todo-native-review.md#static-object-and-ground-entity-follow-up)
  [Static draw](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp)
- **AUTOMATED TESTED.** The extracted fade and cull logic matched the native
  decisions in 42,624 cases. The old predicate differed in 10,332 cases.
  Release x86, ArchitectureTests, and both WARP gates passed.
- **CLIENT-TESTED pending.** Rotate the camera around flagged scenery and
  unflagged scenery in a native fade sector. Check the fade and visible faces.

### B10#09. Overlapping ground-item and gate conditions

- **Confirmed unreachable, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Remove the dead branches. Native grade 4 at refinement +10 uses the dye
  path. Items 4026–4029 keep the glow for 4012–4050. Items 3447 and 3448
  keep the placement for 3140–3550. Gate mesh 1749 skips hover geometry.
  [Native item and gate trace](../.agents/research/client748/flows/gameplay/source-todo-native-review.md#static-object-and-ground-entity-follow-up)
  [Items](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMItem.cpp)
  [Gates](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMGate.cpp)
- **AUTOMATED TESTED.** The old and new placement and refinement excerpts
  agreed in all 48,210 comparisons. The gate hover contract and both WARP
  gates passed.
- **CLIENT-TESTED pending.** Check ground-item placement and glow and hover
  gates that use meshes 1749 and 2784.

### B10#10. Gate and cannon defaults and ambient mesh restoration

- **Partially confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Start gates closed with their normal geometry. Initialize the cannon's
  direction to its zero-heading values. Apply the original scale and frame
  period when fish or butterfly restoration creates a skin.
- **STATICALLY VERIFIED.** The butterfly start vector already initializes
  all coordinates to zero through `TMVector3`. The skin resource restore
  preserves the scale and frame period on existing skins.
  [Fish](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMFish.cpp)
  [Butterfly](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMButterFly.cpp)
- **AUTOMATED TESTED.** The production excerpts reproduced seven old
  first-restore failures. All 18 creation and restore scenarios passed,
  including repeated restoration of the same skin. ArchitectureTests
  and both WARP gates passed.
- **CLIENT-TESTED pending.** Observe fish and butterflies after field graphics
  recovery. Check a closed gate and the first cannon shot after field entry.

### B10#04. Fish and ship draws change subsequent draws

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Scope the
  fish alpha reference and ship blend enable. Also restore the fog slot
  set by the skin render. Draw both skins with their existing local values.
  [Fish](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMFish.cpp)
  [Ship](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMShip.cpp)
  [Skin draw](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp)
- **AUTOMATED TESTED.** The extracted fish and ship draws failed state
  restoration before the fix. They now preserve the incoming values for
  successful draws and skipped ambient draws. Both WARP gates passed.
  ArchitectureTests passed 3,202,316 checks. SocketReceiveTests passed 295.
  [Render source contracts](../SOURCE/CLIENT/TMProject748/tests/SceneDisconnectContractTests.cpp)
- **CLIENT-TESTED pending.** Observe fish, ships, and nearby transparent
  effects in the same field.
- The [explicit ambient skin pass](#b1012-ambient-skins-use-implicit-render-state)
  supersedes the scoped slots for these two entities.

### B10#12. Ambient skins use implicit render state

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Pass
  blend, depth, and alpha cutout to the DX11 skin draw. Keep fish cutout
  at 0xAA, ship blend opaque, and butterfly type 2 depth writes enabled
  when depth testing is enabled.
- **STATICALLY VERIFIED.** Every resolution entry in `NewApp` passes 32
  bits into the active render device. The skin cutout uses the comparison
  mode and preserves its texture exceptions. The explicit draws skip the
  shared fog slot write. Other skins still inherit their established state.
  [Ambient skin contract](client/performance-and-visuals-plan.md#native-animated-world-objects-2026-11-26)
  [Skin draw](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp)
- **AUTOMATED TESTED.** The production WARP adapter rendered identical pixels
  with equivalent inherited and explicit passes. The next draw used its own
  state. All incoming slots matched after the draws. The Release x86 build,
  architecture tests, receive tests, and two WARP gates passed.
- **CLIENT-TESTED pending.** Observe fish, both butterfly blend modes,
  ships, and nearby effects in the field.

### B10#14. Legacy adapter branches in world entities

- **Confirmed cleanup, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Use smooth additive color on the projectile, default cannon smoke, and
  the standard ground-item refinement and dye operations.
- **STATICALLY VERIFIED.** Device creation requires feature level 11_0.
  DXGI classifies the actual adapter after device creation. Other renderer
  consumers still read the adapter flags through their existing contracts.
  [Device creation](../SOURCE/CLIENT/TMProject748/internal/platform/windows/WindowDevice11.cpp)
  [Ground-item layers](../SOURCE/CLIENT/TMProject748/internal/game/entities/GroundItemPresentation.h)
- **AUTOMATED TESTED.** The ground-item policy matched the former standard
  path in 16,777,216 grade and legend cases. The field fixture passed on
  WARP and Intel Iris Xe, including projectile and dye draws.
- **CLIENT-TESTED pending.** Observe a colored projectile, cannon fire,
  and refined and dyed items on the ground.

### B15#10–11. The DX11 draws translate legacy state values

- **STATICALLY VERIFIED.** The state setter stores values in memory.
  DrawSkin translates blend, depth, and alpha inputs for DX11. The
  skin scope restores the modified slots. Fog uses the scene flag.
  [State setter](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDeviceState.cpp#L13)
  [Skin draw](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L976)
  [State scope](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderStateScope.h#L30)
  [Fog disposition](#b1305-dx11-consumes-the-shared-fog-render-state)
- **STATICALLY VERIFIED.** The shade and rotating mesh translate all
  three winding modes into their DX11 draw styles. The requested
  argument changes are refactors. No visual defect was established.
  [Shade](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMShade.cpp#L215)
  [Rotating mesh](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectMeshRotate.cpp#L120)

### B15#12. The rotating mesh uses bounded inputs in active paths

- **STATICALLY VERIFIED, partial.** The derived radius shadows the base
  radius. Both initialize to 1.0 and the derived member has no later
  writer. The two constructor periods are 1,000 and 2,000 ms.
  [Base radius](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffect.cpp#L9)
  [Rotating mesh](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectMeshRotate.cpp#L15)
- **STATICALLY VERIFIED.** The bone path uses the default alpha mode.
  Bright type 1 bypasses the sine fade. The bright type 2 producer
  sets scale 6.5 with mesh index -1. The mesh lookup rejects the
  index before the fade can run. Preserve these active paths.
  [Bone](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp#L1334)
  [Soul](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L950)
  [Timed effect](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L2535)

### B15#13. Level-up callers use only three effect types

- **STATICALLY VERIFIED, disproved for current callers.** Six creation
  sites pass constants 0, 1, or 2. The signed remainder retains
  those values. A negative lookup index requires an unsupported caller.
  [Constructor](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectLevelUp.cpp#L15)
  [Type 0](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L498)
  [Type 1](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L2010)
  [Type 2](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L1752)

### B15#14. The sword swing index fits after unsigned division

- **STATICALLY VERIFIED, disproved.** Dividing the largest unsigned
  32-bit value by 100 gives 42,949,672 before conversion to int.
  Active swing age is at most 1,500 ms and the lowest nonzero
  frame rate is 1. Their scaled term is at most 45,000.
  The existing limit of 47 protects the matrix lookup.
  [Attack expiry](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L212)
  [Matrix lookup](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L561)

### B15#15. Hidden rain can create splashes and billboard visibility uses the previous radius

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Rain
  spawning uses the same visibility condition as its draw and audio.
  Hidden drops continue to recycle. Existing splashes can finish
  their 700 ms lifetime. The billboard computes its current radius
  before it updates visibility.
  [Rain presentation](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMRain.cpp#L67)
  [Splash gate](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMRain.cpp#L134)
  [Billboard radius](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard2.cpp#L187)
- **AUTOMATED TESTED.** The old excerpt spawned a splash in all three
  hide modes. The corrected excerpt suppressed new splashes in each
  mode and preserved drop recycling, visible splashes, water height,
  indoor and area filtering, and inactive timing. ArchitectureTests
  checks the radius order. Release x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Verify rain and audio through idle and
  background transitions in the field.

### B15#16. The weather presentation header was absent from the project

- **Confirmed, corrected locally.** Added the existing header to the
  project and its Internal Render filter.
  [Project](../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj#L266)
  [Filter](../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj.filters#L547)
- **AUTOMATED TESTED.** XML checks verified one declaration in each
  file and confirmed the header exists. Release x86 built successfully.

### B15#17. Type 15 billboards can use an undefined rotation angle

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Human
  attack effects create type 15 billboards with camera alignment off.
  The orbit path supplied position and yaw, then read an unset angle
  for a second rotation. Apply the progress-based spin for type 14.
  Type 15 keeps its base yaw and orbit. Type 13 keeps its base yaw.
  [Billboard creation](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAnimation.cpp#L1030)
  [Billboard transform](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard.cpp#L501)
- **AUTOMATED TESTED.** The prior transform failed with a seeded NaN.
  The corrected transform keeps the expected matrix for types 13, 14,
  and 15. The probe also preserves the orbit displacement.
  ArchitectureTests, Release x86, and both WARP gates passed.
  [Permanent source check](../SOURCE/CLIENT/TMProject748/tests/EffectSafetyTests.cpp)
- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. A timed
  shade with no creation clock starts on its first update. It uses the
  supplied frame time when the timer is absent. Tick zero stays valid.
  Startup creates the timer before the object manager. Teardown retains
  it until the object manager releases its effects.
  [Shade update](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMShade.cpp#L247)
  [Timer and object owner](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L415)
- **AUTOMATED TESTED.** The shade probe covers the active clock,
  missing clock, zero tick, wrap, exact expiry, and persistent shadows.
  Remove the billboard camera rotation that the next matrix call replaced.
- **STATICALLY VERIFIED, cleanup applied.** Keep the particle's random draw.
  Remove the write-only velocity and slope, unused mesh pointer, and redundant
  particle render override. Each beam caller supplied equal widths. Pass one
  width and keep the same geometry for both quads. Retain the level-up variants,
  dust material output, and shade clock. Remove redundant shade index zeroing.
  [Particle updates](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectParticle.cpp#L55)
  [Beam quads](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard3.cpp)
- **AUTOMATED TESTED.** The comparison matched 60 shade cases and 24 beam
  cases. ArchitectureTests passed 3,202,314 checks. Release x86 and both WARP
  gates passed. Verify attack and shade presentation in the game client.

### B15#18. Sword trail scratch values and the skin effect angle

- **STATICALLY VERIFIED, cleanup applied.** Remove the unused color setter,
  scratch matrices, indices, and interpolation. Keep the live rotations,
  trail vertices, and timed emissions.
  [Trail update](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp)
- **Partial, cleanup applied.** The skin effect supplies its own heading and
  updates the base angle through `SetAngle`. Keep both roles. Keep the random
  draw that sets the sequence for later particles. Remove unused locals and
  members.
  [Skin effect frame](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSkinMesh.cpp#L498)
  [Base angle setter](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp#L52)
- **AUTOMATED TESTED.** The source comparison matched the live trail
  statements and random call order. Release x86, ArchitectureTests, and both
  WARP gates passed. Observe the trail and skin particles in the game client.

### B07b#07. The crystal appearance header shares packet values

- **STATICALLY VERIFIED, proposed move rejected.** The header holds the three
  face IDs from CreateMob and the skill and motion values from the Crystal's
  attack packet. The client uses those values to identify the correct actor
  and pulse. Keep the header with the wire contracts.
  [Client packet checks](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L1400)
  [Server values](../SOURCE/SERVER/internal/game/corrupted_crystal.go#L17)
- **AUTOMATED TESTED.** The focused Go Crystal suite and the client
  architecture checks passed. The pulse test checks the encoded skill and
  motion. Client compile-time checks cover the three face IDs and scales.
  [Go pulse test](../SOURCE/SERVER/internal/game/corrupted_crystal_test.go#L305)
  [Client appearance test](../SOURCE/CLIENT/TMProject748/tests/RuntimeAssetLimitsTests.cpp#L37)

### B07b#03. Hometown binding uses confirmed server positions

- **Confirmed, compatibility retained.** The active client uses no sender for
  `0x291`. Keep its header and layout check for the notification that Go still
  accepts. Confirmed movement and teleports already bind the hometown.
  [Wire contract](wire-opcode-catalog.md)
  [Field history](client/port-748.md#october-7-field-compatibility-follow-up)
- **AUTOMATED TESTED.** Four Go tests passed. They cover confirmed position,
  duplicate notifications, reload, recall, teleport settlement, and rollback.
  [Hometown tests](../SOURCE/SERVER/internal/game/home_city_test.go)
  [Notification tests](../SOURCE/SERVER/internal/game/handlers_coverage_test.go)

### B07b#04. Migration tickets preserve their existing numeric prefix grammar

- **Compatibility retained.** The client parses a bounded `*%d` prefix
  and retains the opaque suffix. A regression explicitly accepts a sign and
  whitespace there. Chat uses a separate strict decimal parser. Keep the
  positive channel and capacity checks on both paths.
  [Parser](../SOURCE/CLIENT/TMProject748/internal/wire/ServerMigrationPacket.h)
  [Regression](../SOURCE/CLIENT/TMProject748/tests/ReceivedPacketDispatchMessagesAndServerListTests.cpp)

### B07b#05. Bet increments use bounded amounts

- **Partial.** The sole live caller starts at 1,000. Its signed steps have
  a magnitude of at most 100,000. The bet stays within 1,000 through 1,000,000,
  so the addition fits. If the wallet decreases below the selection, an
  increase preserves that selection. A decrease still works. Submission
  checks both the bet range and the current balance before sending.
  [Adjustment](../SOURCE/CLIENT/TMProject748/internal/wire/GamblePacket.h)
  [Submission](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp)
- **AUTOMATED TESTED.** The probe ran 35,000 input combinations across all
  selectable bets, actual button steps, and representative balances. It also
  checked both buttons after a wallet decrease.

### B07b#06. Live packet contracts had unused declarations

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Route the
  war letters through the shared prompt mapping. Assert the ground-item
  removal packet size and ID offset against the live packet structure.
  [War letter routing](../SOURCE/CLIENT/TMProject748/internal/ui/SGridInput.cpp#L777)
  [Ground item layout](../SOURCE/CLIENT/TMProject748/internal/core/BasedefLimits.h#L122)
- **AUTOMATED TESTED.** All signed 16-bit item indices preserve prompt
  selection and the generic item-use result, including an absent owner and
  a failed use. The server wire suite and focused war letter and ground item
  tests passed. Client architecture and socket receive checks passed.

### B01#20. Scene locals and redundant resource branches

- **Confirmed in part, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Limit terrain scratch storage to its owner. Keep the height comparison
  and share the optional minimap tint. Remove unreachable allocation checks
  and redundant message branches. Keep resource rollback on allocation failure.
  [Terrain scene](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneGround.cpp)
  [Resource loading](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneResources.cpp)
- **STATICALLY VERIFIED.** The discarded timer result still updates the
  clock and can report drift. Keep the call and the local weather date.
  Remove unused locals, headers, and the duplicate login opcode check.
  [Group list](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp)
  [Clock update](../SOURCE/CLIENT/TMProject748/internal/platform/windows/TimerManager.cpp#L27)
- **AUTOMATED TESTED.** The production excerpt comparison preserves dungeon
  and world warp effects, optional panels, help colors, and class queries.
  Release x86 and ArchitectureTests passed after moving the date declaration.
  SocketReceiveTests and both WARP gates passed.

### B01#19. Unused scene members and live camera triggers

- **Confirmed in part, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Remove state with zero readers and three permanently hidden text controls.
  Keep the active IME controls, resource captions, and server packet scene ID.
  [Shared scene](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp)
  [Character selection](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp)
- **STATICALLY VERIFIED.** The active character panel permits dragging.
  Closing it can preserve the dragged position. Keep the camera triggers
  and their clock updates. The probe reaches the lower trigger coordinate
  at a 900-pixel viewport with UI scale 1.1.
  [Panel drag](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SPanel.cpp#L46)
  [Selection input](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharSceneInput.cpp#L634)
- **CLIENT-TESTED pending.** Select a character, drag and close its detail
  panel, then select another. Verify the camera, IME, and login notices.

### B14#20. Sun update overload and unused visibility field

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove the
  uncalled parameterless overload and unused visibility field. Scene traversal
  uses the inherited timed update. The sun still renders its flare chain.
  [Sun scene element](../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSun.h)
- **AUTOMATED TESTED.** Both WARP gates passed. The field suite drew the sun
  flare at both tested times. Physical client acceptance remains pending.

### B14#22. Terrain and world code retains unused state

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove the
  overwritten render bounds and unused world state. This removes 2 KiB
  from each ground instance. Use the 97 configured terrain attachment
  rules directly. Other fields still require both neighbor files per side.
  [Render bounds](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundRender.cpp)
  [Terrain attachment](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundAttach.cpp)
- **AUTOMATED TESTED.** All 623,700 render window comparisons and 256 mask
  cases matched. The 7,857 configured attachment cases made no file queries.
  All 405 fallback cases preserved queries and flags. ArchitectureTests and
  both WARP gates passed. Rollback still checks tiles, normals, links, and
  candidate disposal.
  [Scene rollback](../SOURCE/CLIENT/TMProject748/tests/SceneDisconnectContractTests.cpp)
- **CLIENT-TESTED pending.** Cross a sector border and pan at maximum zoom.

### B14#21. The type 10 house draw has no producer

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove the
  unassigned type 10 render branch and unused ground height. Keep the
  draw paths for regular buildings and type 11.
  [Object loader](../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp)
  [House renderer](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMHouse.cpp)
- **AUTOMATED TESTED.** All 65,536 loader inputs excluded house type 10.
  Release x86 and both WARP gates passed. Physical client acceptance is pending.

### B17#17. Merchant quotes and immutable item footprints

- **Partial report, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Freeze
  the eight item footprints and remove unused native sale includes. Keep
  the native volatile effect assertion and the active server quote preview.
  [Item grid](../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.h)
  [Server quote](../SOURCE/CLIENT/TMProject748/internal/ui/ServerSaleQuote.h)
- **AUTOMATED TESTED.** All eight footprint pairs matched. The grid, quote,
  and focused Go sale and tax tests passed. Shop acceptance is pending.
  [Grid tests](../SOURCE/CLIENT/TMProject748/tests/GridInsertionTests.cpp)

### B16#06. Skill visuals can impact early or move backward

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. A server
  clock step backward could end a visual early, create an early impact,
  or produce negative flight progress. Use elapsed time in the seventeen
  named skill effects. The Fire controller already used elapsed time
  for expiry. Its repeat emissions now use the same clock rules.
  [Clock helpers](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/EffectTiming.h)
  [Combat effect callers](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp)
- **STATICALLY VERIFIED.** Bash, Double Swing and Ice Spear retain their
  impact boundaries. Magic Arrow stays at its origin when the clock
  crosses before launch. Town Portal clamps billboard height before
  creation. Repeat emissions preserve the initial delay and the exclusive
  interval after each emission.
  [Double Swing](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillDoubleSwing.cpp)
  [Magic Arrow](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillMagicArrow.cpp)
- **AUTOMATED TESTED.** The probe ran the seventeen production update
  methods with controlled time and stand-ins for rendering and scene
  nodes. HEAD failed 23 of 30 checks. All 30 passed after correction.
  ArchitectureTests passed 3,196,499 checks. Release x86 and both WARP
  gates passed.
- **CLIENT-TESTED pending.** Verify impact timing, projectile travel,
  and portal height during field play with controlled clock corrections.

### B16#07. Skill effect scene references and terrain lookup

- **Partial.** `MODERNIZACAO_COMPATIVEL`. Freeze Blade and Explosion2
  used unnecessary downcasts for `TMScene::GroundGetMask`. Both call the
  base method directly. Explosion2 keeps its existing scene check.
  [Freeze Blade](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillFreezeBlade.cpp)
  [Explosion2](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillExplosion2.cpp)
- **STATICALLY VERIFIED.** `TMScene` creates the effect container before
  the manager publishes the scene. Frame dispatch requires an active
  scene and stops as soon as a callback replaces it. The teardown call
  to `EffectFrameMove` counts nodes without calling their update methods.
  No path with an absent scene or container was found in the named
  constructors and updates. Keep their current dispatch guards.
  [Object manager](../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp)
  [Scene setup and teardown](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp)
- **AUTOMATED TESTED.** Release x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Verify the two effects on uneven terrain.

### B16#03. Instant Meteor Storm emits a projectile trail

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Levels 9
  and 10 fell through to the projectile path after impact and deferred
  removal. The skill 104 bomb creates a level 10 effect. Return after
  removal so the controller creates no further particles.
  [Attack dispatch](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp)
  [Meteor update](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillMeteorStorm.cpp)
- **AUTOMATED TESTED.** The probe compiled the production update with
  the real emission clock and stand-ins for scene, particles, and impact.
  The previous update failed four of eight cases. The new update passed
  all eight, including ordinary trails and expiry. ArchitectureTests
  passed 3,196,500 checks. Release x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Verify the skill 104 bomb impact and the
  ordinary Meteor Storm trail in the field.

### B16#05. Meteor Storm quadrant interval differs from adjacent quadrants

- **Partial.** `MODERNIZACAO_COMPATIVEL`. The 2,120 ms value is an emission
  interval. Rename the field to state its role and unit. An 800 ms
  lifetime limits this quadrant to its first emission.
- **STATICALLY VERIFIED.** Two native 7.48 binaries create the center
  explosion with a 210 ms interval. Their branches do not create the
  four quadrant explosions used by the active source. The intended
  quadrant cadence remains unresolved. Preserve all five intervals.
  [Native observations](../.agents/research/client748/flows/combat/player-reported-skill-effects.md#level-2-impact-cadence)

### B13#10. Mesh loader failures can change active mask data

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Read the
  complete mask table and checksum into temporary storage. Verify the
  wrapping checksum before decoding and replacing the active table.
  Reject a missing or incomplete animation index before selecting clips.
  Log the affected file and failure. Startup retains its existing alert.
  [Mesh loader](../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp)
  [Startup handler](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp)
- **STATICALLY VERIFIED.** The previous loader changed the active mask
  table before detecting a checksum mismatch. A zero checksum cannot
  match the checksum range for a zero-padded 4,096-mask table. The
  installed animation index points to real clips that the all-zero
  table skips. The only current `LoadCommonMesh` caller already checked
  indices. The direct entry now rejects invalid indices before slot access.
- **AUTOMATED TESTED.** The focused probe compiled the production loader
  methods and passed 20 cases. The previous methods failed seven of the
  19 comparable cases. The shipped assets load with identical decoded
  mask bytes. Tests cover short rows and checksums, missing files,
  rejection without state changes, recovery, and mesh slot boundaries.
  ArchitectureTests passed 3,196,503 checks. Release x86 and both WARP
  gates passed.
- **CLIENT-TESTED pending.** Verify normal startup and animated actors
  on the installed candidate.

### B13#03. Skeleton 44 emissive pulse jumps after its first draw

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Use the
  shared elapsed-age clock for the 3,000 ms pulse. Preserve the emissive
  range and update the material before the draw.
  [Skin render](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp)
- **STATICALLY VERIFIED.** Both native 7.48 binaries use a reversed
  unsigned tick difference. At one millisecond it wraps to phase 2,295.
  The DX11 draw consumes this material's emissive RGB.
  [Native evidence](../.agents/research/client748/flows/world/skin-pulse-root-transform.md)
- **AUTOMATED TESTED.** The render method probe passed 14 phase samples,
  including tick zero, a full cycle, tick wrap, and a backward clock
  correction. The previous method diverged in 10 samples.
  ArchitectureTests passed 3,196,505 checks. Release x86 and both WARP
  gates passed.
- **CLIENT-TESTED pending.** Observe `mesh\bl01` from its first draw
  across one or more complete pulses.

### B13#04. Skeleton 48 scale calculation is discarded

- **Confirmed dead calculation, removed locally.** `MODERNIZACAO_COMPATIVEL`.
  Keep the translation set before skeleton selection. Use the existing
  instance scale in the ordinary root transform.
  [Skin render](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp)
- **STATICALLY VERIFIED.** The following translation and rotation
  overwrote both matrices that received factor 0.85. Both native
  7.48 executables use the caller's scale on the ordinary path.
  [Native evidence](../.agents/research/client748/flows/world/skin-pulse-root-transform.md)
- **AUTOMATED TESTED.** The previous and current render methods produced
  identical results in 112 transform comparisons with matrix stand-ins.
  These cover skeleton 48, the skeleton 47 override, the protected
  skeleton 45 clips, and the base-matrix path. Release x86,
  ArchitectureTests, and both WARP gates passed.
- **CLIENT-TESTED pending.** Check `mesh\CP01` placement and scale
  through its usual render paths.

### B13#05. DX11 consumes the shared fog render state

- **Partial, retain the write.** The DX11 skin and equipment draws read
  the device fog flag directly. The render-state write also updates the
  mirror used by the ground, lit-effect, and inherited-effect draw paths.
  Confirm draw-order isolation before removing the write.
  [Skin render](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp)
  [DX11 consumers](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp)

### B13#06–08. Mesh format names and retired device helpers

- **B13#06, corrected locally.** Use `msa_load::NormalUvFvf` for
  position, normal, and one UV set. The format value stays 274 and the
  stride check stays eight floats. The focused probe verifies the value.
  [Mesh format](../SOURCE/CLIENT/TMProject748/internal/render/mesh/MsaLoad.h#L16)
  [Native geometry](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMMesh.cpp#L179)
- **B13#07, corrected locally.** Remove the mesh manager's no-op
  restore method and its two calls. No subclass overrides it. Startup
  still checks native device, texture, font, and mesh initialization.
  [Device startup](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp#L153)
- **B13#08, cleanup.** The scoped restore, COM buffer loader, and UV
  buffer predicate have test calls. Native mesh paths use CPU data and
  DX11 resources. Retire those helpers with their obsolete test fixtures
  as a separate cleanup change.
  [COM fixture](../SOURCE/CLIENT/TMProject748/tests/AuditSafetyTests.cpp#L103)
  [Restore and UV fixtures](../SOURCE/CLIENT/TMProject748/tests/DeviceResourceSafetyTests.cpp#L270)

### B13#09. Three active mesh headers were absent from the project

- **Confirmed, corrected locally.** Register `ApprenticeMantleTint.h`,
  `NativeMountGlow.h`, and `RefinementGlowTexture.h` in the project and
  the Internal Render filter.
  [Project entries](../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj#L720)
- **AUTOMATED TESTED.** XML checks found each existing header once in
  both files. Release x86 and both WARP suites passed.

### B13#12. Skin bounds metadata and the swing skeleton guard

- **Partial, keep the current behavior.** B13#02 already checks both
  skeleton bounds before reading the hand table. The `.msh` loader
  leaves the positive constructor value on all-negative axes. A scan
  found 213 X axes, 249 Y axes, and 128 Z axes in the 1,597 shipped
  skin files. The minimum already supplies the largest magnitude on
  these axes. The review found no draw or picking consumer of those
  skin maximums. The common mesh maximums have separate consumers.
  [Skin loader](../SOURCE/CLIENT/TMProject748/internal/render/mesh/CMesh.cpp)
  [Swing lifetime correction](#b1302-deferred-weapon-trails-retain-a-skin-mesh-pointer)

### B13#13. Static mesh loads can publish invalid geometry

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Validate
  indices and referenced positions before moving geometry into the mesh.
  Exclude unreferenced non-finite positions from bounds. Use the existing
  load failure path to clear geometry and avoid publishing a cache entry.
  [Loader](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMMesh.cpp)
  [Geometry validation](../SOURCE/CLIENT/TMProject748/internal/render/mesh/MsaLoad.h)
  [Cache](../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp)
- **STATICALLY VERIFIED.** The previous loader validated range spans.
  DX11 indexes the uploaded vertex buffer directly. `hs1001.msa`
  and `jwal21.msa` contain one and two unused non-finite vertices,
  respectively. Rejecting all such vertices would discard both meshes.
  [DX11 indexed draw](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp)
- **AUTOMATED TESTED.** The focused fixture covers an index equal to
  vertex count, referenced NaN and infinity, and unused positions.
  The production bounds routine accepted 1,871 shipped `.msa` files.
  Their six bounds match the previous calculation bit for bit.
  ArchitectureTests passed 3,196,508 checks. Release x86 and both WARP
  gates passed. The costume table and strict asset reference checks passed.
  [Regression fixtures](../SOURCE/CLIENT/TMProject748/tests/DeviceResourceSafetyTests.cpp)
- **CLIENT-TESTED pending.** Check field objects and inventory models
  during authorized gameplay acceptance.

### B13#11. Costume type 4 repeats a texture prefix

- **Partial, preserve the native mapping.** Both 7.48 executables repeat
  the `ch0201` test. The first branch consumes that prefix. A replacement
  with `ch0202` would change the part number in the selected texture.
  The live item 4155 uses skeleton 0 and the `ch01` prefix.
  [Native evidence](../.agents/research/client748/inventory/costume-native-contract.md#base-costume-type-4-texture-selection-2026-12-09)
  [Current mapping](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMeshCostumes.cpp)
- **AUTOMATED TESTED.** The strict asset audit and generated costume
  table verification passed. The texture route remains statically verified.

### B13#14–17. Mesh cleanup and active fallback paths

- **B13#14, cleaned up.** Give the object-mask key table one owner in
  `MeshManager.cpp`. Keep its bytes and its reader unchanged.
  [Object-mask reader](../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp#L445)
- **B13#15, partial.** Remove the second `mt010124.wyt` branch and the
  repeated `God2Exception` condition. Item 4152 still selects type 1 through
  the older handler. Keep the legacy handlers and mantle calculation.
  [Texture selection](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp)
  [Costume fallback](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMeshCostumes.cpp#L294)
- **B13#16, partial.** Remove the intermediate frame-table size write.
  The loader publishes the checked allocation size. `LoadMesh` reads
  `m_nSkinMeshIndex` to access the live cache. Keep the animation clock
  source and current field layout.
  [Frame loader](../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp)
  [Skin mesh cache](../SOURCE/CLIENT/TMProject748/internal/render/mesh/CMesh.cpp#L125)
- **B13#17, cleaned up.** Remove 21 unused includes across `CMesh.cpp`,
  `TMMesh.cpp`, and `TMSkinMeshCostumes.cpp`. Keep the scene checks in
  `CMesh::InitEffect`.
- **AUTOMATED TESTED.** Release x86 built successfully. ArchitectureTests
  passed 3,196,523 checks, including the 1,597-file skin mesh corpus.

### B12#01. The 3D inventory control bounds the refinement texture grade

- **Disproved for the active producer.** The item label uses the raw
  refinement. The 3D control clamps the texture grade to 12 before
  writing `nTextureIndex`. The cursor copies that control value.
  Both draw routes pass the stored grade through `RenderForUI`.
  Grades 13 to 15 cannot reach the claimed palette offsets from these routes.
  [Grid control](../SOURCE/CLIENT/TMProject748/internal/ui/SGridItem.cpp)
  [Cursor copy](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SCursor.cpp)
  [3D draw dispatch](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp)

### B12#05. Texture release callers supply bounded slots

- **Partial, retain the current API.** Three DX11 release methods and
  the guild mark release method rely on caller bounds. UI, model, and
  environment cleanup iterate their matching capacities. Effect cleanup
  uses a count initialized to its capacity and reduced for empty rows.
  Guild mark reset and eviction use indices from the 64-slot table.
  No active invalid index was identified.
  [Texture management](../SOURCE/CLIENT/TMProject748/internal/render/resources/TextureManager.cpp)
  [Guild mark eviction](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSocial.cpp)

### B12#06. Terrain and water producers fit within pipeline limits

- **STATICALLY VERIFIED, disproved for active paths.** Each ground
  pass clears the tile vector and visits at most 64 by 64 cells.
  It can submit at most 4,096 tiles, which the pipeline accepts.
  [Ground traversal](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundRender.cpp#L127)
  [Ground reset](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.h#L81)
  [Pipeline limit](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.h#L54)
- **STATICALLY VERIFIED.** Water validates both grid dimensions as
  1 through 255 before generating vertices and indices. It submits
  four through 65,536 vertices and six through 390,150 indices.
  Both ranges fit the stream limits. The report describes invalid
  direct inputs outside this producer.
  [Water grid limits](../SOURCE/CLIENT/TMProject748/internal/render/world/objects/ObjectFileRecordLayout.h#L38)
  [Water initialization](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMSea.cpp#L92)
  [Stream validation](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L554)

### B12#07. Missing skin dye textures disable the base alpha cutout

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Use
  the dye shader and its alpha override only when the mask, sheen,
  and palette all load. Incomplete sets preserve the base alpha
  reference and use modulation with the available mask. With no
  mask, the fallback uses the base texture alone. Device loss
  still aborts the draw through the existing failure check.
  [Skin texture selection](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L1043)
- **AUTOMATED TESTED.** The compiled production excerpt exercised
  all eight texture availability combinations and three alpha
  references, including non-dye controls. The earlier excerpt failed
  21 of 48 checks. The corrected excerpt passed all 48.
  ArchitectureTests passed 3,196,515 checks. Release x86 and both
  WARP gates passed. The render gate verified alpha rejection with
  and without a fallback mask.
  [Render regression](../SOURCE/CLIENT/TMProject748/tests/D3D11RenderTests.cpp#L318)
- **CLIENT-TESTED pending.** Verify skinned dye and cutout edges in
  the field on a physical GPU.

### B12#08. The camera shifts signed sector coordinates

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Pack all
  nine keys with unsigned 32-bit arithmetic. Keep the existing add
  and the published signed bit pattern for the visibility consumers.
  [Camera producer](../SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.cpp)
  [Object visibility](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp)
- **STATICALLY VERIFIED.** A reversed sector pair at the origin can
  produce a negative coordinate. Shifting a negative signed coordinate
  is undefined in C++17. Clamping the sector would change key matches
  used by field objects and effects.
- **AUTOMATED TESTED.** The probe compared 99 keys against the prior
  compiled code and an independent arithmetic model. It also passed
  49 full-width input combinations. The C++17 compiler rejected the
  previous signed shift in a constant expression. ArchitectureTests
  passed 3,196,509 checks. Release x86 and both WARP gates passed.
- **CLIENT-TESTED pending.** Check field visibility as the camera
  crosses sector and map boundaries.

### B12#09. World draws use an initialized pipeline and bind samplers twice

- **STATICALLY VERIFIED, partial.** The low-level mesh draw lacks some
  argument guards and the stream draw lacks a layout guard. Production
  calls come from active frames after pipeline creation. Cached mesh
  geometry is published after buffer creation. The direct invalid-input
  cases were not established in an active call.
  [Pipeline creation](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L182)
  [Geometry creation](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L309)
  [Mesh draw](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L504)
  [Stream draw](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L554)
- **Confirmed redundant state bind.** The generic bind sets sampler
  slots 0 and 1, and the world and terrain passes replace both before
  drawing. The second bind supplies the correct surface samplers.
  Treat removal of the first bind as a performance change.
  [Generic bind](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L813)
  [Terrain bind](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L657)

### B12#10. Ground and static objects draw in the full canvas pass

- **STATICALLY VERIFIED, no active subviewport failure.** The main
  scene sets the full viewport before the traversal that draws ground
  and static objects. The creation preview uses a smaller viewport
  after that traversal. Its only target is a sample human and the
  preview draws that actor directly through its override.
  [Render order](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L688)
  [Preview render](../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L708)
  [Preview target](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharSceneInput.cpp#L517)
  [Human render](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanRender.cpp#L23)

### B12#11. Texture extent rounding can wrap and loop

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The
  rounding helper returns zero when the next power of two exceeds the
  unsigned range. Decoders already cap both dimensions at 4,096, so
  the defect affects direct unsupported inputs.
  [Decode and extent](../SOURCE/CLIENT/TMProject748/internal/render/resources/TextureDecode.cpp#L130)
- **AUTOMATED TESTED.** The prior excerpt exceeded a one-second
  deadline at `0x80000001`. The corrected excerpt returned zero.
  The WARP field suite passed edge checks and ordinary rounding.
  Release x86 built with zero errors and warnings.
  [Extent checks](../SOURCE/CLIENT/TMProject748/tests/D3D11FieldSceneTests.cpp)

### B12#12. A zero-size minimap request can change the atlas cache

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The
  atlas rejects zero dimensions before cache changes and tile copies.
  A null device was already rejected. The active client uses atlas
  dimensions of 256 or 512.
  [Atlas validation](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TextureUpload11.cpp#L111)
  [Atlas caller](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L265)
- **STATICALLY VERIFIED.** The production font caller registers its
  mask in the renderer's device-resource cache. Release of that cache
  destroys the mask on device teardown. No active path bypasses that
  ownership to reuse an old font texture.
  [Font cache](../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont2.cpp#L270)
  [Device cache](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/DeviceResources11.h)
- **AUTOMATED TESTED.** WARP rejected zero dimensions and a null
  device. A valid partial atlas kept its pixels and retry deadline.
  Both 256- and 512-pixel composition tests passed. Release x86 built
  with zero errors and warnings.
  [Minimap tests](../SOURCE/CLIENT/TMProject748/tests/D3D11FieldSceneTests.cpp#L248)

### B12#13. Texture cache initialization and retirement assume a loaded renderer

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. All
  texture rows start initialized and keep the default alpha marker.
  Retirement resolves the renderer once per scan and handles its absence.
  UI and effect failures identify the failed list in the log.
  [Texture initialization and retirement](../SOURCE/CLIENT/TMProject748/internal/render/resources/TextureManager.cpp#L21)
- **STATICALLY VERIFIED.** Normal startup loads and resets the texture
  rows before the first scan. A missing device is a lifecycle edge case.
  Empty slot release is idempotent. The scan keeps the active effect
  count, unsigned elapsed time, and the strict expiry comparison.
  [Startup order](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp#L166)
  [Texture list reset](../SOURCE/CLIENT/TMProject748/internal/core/WYD748Assets.cpp#L184)
- **AUTOMATED TESTED.** The probe checks defaults, failure logs, the
  899 ms and 900 ms boundaries, timer wrap, and renderer absence and
  recovery. The prior scan used extra lookups. ArchitectureTests,
  Release x86, and both WARP gates passed.
- **CLIENT-TESTED pending.** Verify texture reuse after an idle interval
  and a scene change.

### B12#14. Camera startup writes a target field with no readers

- **STATICALLY VERIFIED, no active defect.** `InitCamera` overwrites
  `m_fWantLength` after `SetViewMode(1)`. The field has no readers.
  Active zoom uses `m_fSightLength`. Startup creates the render device
  before the object manager creates the camera. Teardown releases the
  object manager before the render device.
  [Camera initialization](../SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.cpp#L39)
  [Device and object lifecycle](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L364)
  [Camera owner](../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L42)

### B12#15–16. Native draws still consume the shared render state

- **STATICALLY VERIFIED, architecture finding.** The renderer
  translates the shared state into DX11 blend, cull, and depth
  values. Equipment and skin use the same depth decision as
  `WorldDepth(reference, true)`. Effect meshes also allow an
  explicit depth override and select their own write permission.
  Keep that behavior during any later consolidation.
  [State translation](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/LegacyDrawState11.h)
  [Effect depth selection](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L513)
  [Existing state disposition](#b151011-the-dx11-draws-translate-legacy-state-values)
- **STATICALLY VERIFIED, retain the fog write.** The camera updates
  the mirror that the ground and some effect draws read. Skin
  and equipment read the device flag. Removing the camera write
  would leave some draws with stale state.
  [Camera fog write](../SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.cpp#L442)
  [Existing fog disposition](#b1305-dx11-consumes-the-shared-fog-render-state)

### B12#17–20. Render cleanup has active compatibility constraints

- **B12#17, partial.** Startup still reads DXT and mip levels from the
  client configuration. DX11 opens an adapter and applies detected
  quirks. Skin invalidation calls `CFrame::InvalidateDeviceObjects`
  to release CPU meshes. Retain these paths during bug correction.
  [Settings](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L215)
  [DX11 adapter](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L187)
  [Mesh cleanup caller](../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp#L732)
- **B12#18, cleanup.** `TurnView` has no caller. The listed camera
  fields have no active value changes. The focus adjustment reads a
  constant zero. No active camera failure follows from these fields.
  [Camera fields](../SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.h)
  [Focus adjustment](../SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.cpp#L90)
- **B12#19, cleanup.** Texture decode populates three fields without
  readers. Any memory reduction must preserve the 264-byte and 528-byte
  disk records and their decode offsets.
  [Texture tables](../SOURCE/CLIENT/TMProject748/internal/core/WYD748Assets.cpp#L235)
- **B12#20, cleanup.** The light radius member and texture-only base
  color have no active consumers. Shader modes 4 and 5 still use the
  numeric order of the enum. Retain their values during any removal.
  [Light fields](../SOURCE/CLIENT/TMProject748/internal/render/lighting/TMLight.h)
  [Shader mode values](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L168)

### B12#21. Four active render headers were absent from the project

- **Confirmed, corrected locally.** Add `DeviceRecovery11.h`,
  `TerrainTexture11.h`, `ModelTextureDirectory.h`, and `ScreenTexture.h`
  to the project and the Internal Render filter.
  [Project](../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj#L380)
  [Filter](../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj.filters#L817)
- **AUTOMATED TESTED.** XML checks found one declaration per header
  in each file and verified all four paths. Release x86 built.

### B14#01. Night sky layers use different update and draw conditions

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Update and
  draw the 20 stars and two moon layers under one condition for night,
  night entry, and eligible dawn. Restore opaque moon color when night
  entry ends. Keep the rain texture and selection scene filters.
  [Sky layer condition](../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSky.cpp#L19)
- **STATICALLY VERIFIED.** The field weather caller produces transitions
  10 and 11. Character selection sets state 3 and skips sky rendering.
  The active field has no producer for the night phases. The historical
  CS-102 fix counted the moon layers once per draw.
  [Field weather transition](../SOURCE/CLIENT/TMProject748/internal/render/effects/weather/WeatherPresentation.h#L49)
  [Character selection](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp#L140)
  [Earlier local checks](#camera-sky-ui-and-diagnostics-evidence)
- **AUTOMATED TESTED.** The focused probe checks night entry, steady
  night, opaque completion, dawn, rain, dungeons, and character selection.
  ArchitectureTests, Release x86, and both WARP suites passed. A field
  night check needs a scenario that supplies a night phase.

### B14#02. Terrain culling projects Y with the width shift

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Use the
  viewport height for both Y projection and the vertical bounds. The
  current client initializes both shifts to zero and only resets them.
  Unequal shifts exposed both false culling and false inclusion.
  [Terrain culling](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundRender.cpp#L203)
- **AUTOMATED TESTED.** The probe covers equal and unequal shifts,
  depth rejection, and horizontal clipping. The combined world and shade
  probe found six failures before the changes and passed all 28 checks
  after them. ArchitectureTests passed 3,196,520 checks. Release x86 and
  both WARP suites passed. Field acceptance remains pending.

### B14#06. Floating objects lose their water update interval

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Place the
  water effect on initialization. Sample its position after 500 ms and
  record each sampling tick. Reuse attached effects on repeated
  initialization. Set type 3 skin scale, speed, and phase on first creation
  through either entry point.
  [Floating objects](../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMFloat.cpp)
- **AUTOMATED TESTED.** The probe covers initial placement, cadence, tick wrap,
  attachment, and restoration. It also checks missing scene and effect
  handling. Field acceptance remains pending.

### B14#07. Leaf placement needs a scene and full terrain color wraps to zero

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Reject
  object loading without an active scene. Keep the per-record ground
  guard. Clamp a full terrain channel to 255 and keep the existing
  conversion for intermediate byte values.
  [Object loading and color conversion](../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp)
- **AUTOMATED TESTED.** The probe covers full and intermediate terrain
  colors and all 256 encoded channel values. ArchitectureTests checks the
  scene and ground guards. Leaf placement and tint in game remain pending.

### B14#08. Floating object draws still consume shared render state

- **Partial cleanup.** Remove the float draw's alpha reference and
  vertex fog mode writes. Its alpha comparison always passes. Keep the
  blend, depth, alpha comparison, and fog enable settings used by DX11.
  [Floating object draw](../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMFloat.cpp)
  [DX11 draw consumers](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp)

### B14#09. Tree emission uses the red input for green and blue

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Use each
  light channel for its own emissive channel. Preserve skeleton 87's
  fixed emissive color.
  [Tree color update](../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMTree.cpp)
- **AUTOMATED TESTED.** The combined floating object, terrain color, and
  tree probe found 11 failures in 22 baseline checks. All 27 checks passed
  after correction. ArchitectureTests passed 3,196,523 checks. Release x86
  and both WARP suites passed. Field acceptance remains pending.

### B16#02. Double Swing submits its ground light twice

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Let scene
  traversal submit the attached shade through `TMShade::Render`. Its
  background, effect, and visibility guards apply to the single draw.
  Keep its existing attachment and retirement.
  [Double Swing](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillDoubleSwing.cpp)
  [Shade render](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMShade.cpp)
- **AUTOMATED TESTED.** The probe checks one shade draw, both hide flags,
  culling, and the missing-mesh path. ArchitectureTests checks scene
  ownership and retirement. Gameplay brightness and expiry remain pending.

### B14#10. The field fog profile starts from the table each frame

- **STATICALLY VERIFIED.** Native frame update at `0x548f27` loads the
  base fog end before evaluating the angle. The current source selects
  34 or 32.9 before scene and sight offsets. Preserve these values.
  A persistent interpolation would change the field's visible range.
  [Native evidence](../.agents/research/client748/flows/gameplay/source-todo-native-review.md#dungeon-lighting-and-field-fog-follow-up)

### B14#11. Terrain loading can proceed after a rejected startup checksum

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Initialize
  terrain state during construction. Require a valid first `cdata.bin`
  read before opening the map. Report through the scene when available.
  Leave the first-load check active after failure so a later load can retry.
  [Terrain loader](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGround.cpp)
  [Asset checksum contract](../.agents/research/client748/flows/world/cdata-load-integrity.md)
- **AUTOMATED TESTED.** The probe checks missing, short, and invalid data,
  successful retry, subsequent loads, and the absent scene path.
  ArchitectureTests checks that rejection precedes tile loading.

### B14#12. House water setup reads its material before assignment

- **Partial, corrected initialization.** `MODERNIZACAO_COMPATIVEL`.
  Initialize the auxiliary mesh to the existing default 280. Assign
  diffuse alpha before copying it to specular alpha. The DX11 surface
  lighting path consumes diffuse alpha.
  [House water](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMHouse.cpp)
  [DX11 material conversion](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L43)

### B14#13. Leaf skin restoration can use the default animation rate

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Set 80 FPS
  when either entry point creates the skin. Prepare material values at
  draw time. Sample terrain color only inside the existing tinted region.
  Keep the existing emissive colors and distance fade.
  [Leaf animation and material](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMLeaf.cpp)
- **AUTOMATED TESTED.** The probe compares creation and direct restoration
  and checks repeated restore. The WARP scene gate covers three leaf fade stages.
  In-game animation and lighting remain pending.

### B14#14. Snow uses a fixed winding in the world pass

- **Partial cleanup.** The world pass sets counterclockwise culling
  before it traverses scene objects. Pass that winding directly to the
  snow draw. House roofs still use inherited source blend and their local
  alpha threshold. Point-light type stays in the shared light record.
  [Snow draw](../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSnow.cpp)
  [World state](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDeviceState.cpp)
  [Roof blend](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMHouse.cpp)

### B14#15. Dungeon class 1 ignores the focused character's region

- **Confirmed, corrected locally.** `PARIDADE_NATIVA`. Select the class 1
  lighting profile from the camera focus. Use cell coordinates on both
  axes. Keep the default profile when focus is absent.
  [Native boundary](../.agents/research/client748/flows/gameplay/source-todo-native-review.md#dungeon-lighting-and-field-fog-follow-up)
  [Sky update](../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSky.cpp)
- **AUTOMATED TESTED.** The probe checks native fog and clear colors at
  region edges and with no focus. The combined probe found 14 baseline
  failures in 23 checks. It passed all 24 checks after correction.
  ArchitectureTests passed 3,196,527 checks. Release x86 and both WARP
  gates passed. Physical client acceptance remains pending.

### B14#16–17. Terrain checksum storage and project entries

- **B14#16, cleaned up.** Move the checksum table to `TMGround.cpp` with
  the same 2,048 values. Remove the retired `.trn` checksum comment and
  `TMGroundData.cpp`. Keep the active `cdata.bin` integrity gate.
- **B14#17, cleaned up.** Register `TerrainTextureCoordinates.h` in the
  project and filters. It already serves terrain loading and scene tests.
  [Client project](../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj)
- **AUTOMATED TESTED.** Release x86 built without warnings or errors.

### B16#08. Meteor Storm overwrites its first alpha selection

- **Partial cleanup, statically verified.** Remove the first alpha writes.
  The type branch sets both values before scene insertion. Keep the three
  later selections. DX11 applies quirks from the DXGI adapter name.
  [Meteor Storm](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillMeteorStorm.cpp)
  [Adapter name matching](../SOURCE/CLIENT/TMProject748/internal/platform/windows/AdapterQuirks.h)

### B16#09. Double Swing changes the shared mesh scale

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Pass the
  per-level scale to the transform. Leave the cached mesh scale intact.
  Level 2 uses its mesh scale. Level 3 keeps its existing skip.
  [Double Swing](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillDoubleSwing.cpp)
- **AUTOMATED TESTED.** The probe checks interleaved draws, unchanged shared
  scale, local tint, and the no-draw variant. ArchitectureTests verifies
  the explicit scale transform. Field appearance remains pending.

### B16#10. Cancellation culls before following its owner

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Advance expiry
  before culling. Test visibility once at the final pose. Bound Cancellation
  with meshes 501 and 502, their scale, and their offset. Preserve the usual
  shield radius from mesh 704.
  [Shield and Cancellation](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillMagicShield.cpp)
- **AUTOMATED TESTED.** The probe covers a moving owner, mounted pose,
  normal shield height, and hidden expiry. ArchitectureTests checks the
  pose and expiry order. Field visibility and appearance remain pending.

### B16#11. Spirit Change uses the native packed particle color

- **Partial cleanup, statically verified.** Remove the unnecessary owner
  cast and zero green term from the shade tint. The reference executables
  multiply the packed particle color by progress before conversion. The
  active type 1 producer and particle constructor pass that word through.
  [Spirit Change](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillSpChange.cpp)
  [Native color evidence](../.agents/research/client748/flows/combat/skill-visual-dispatch.md#spirit-change-particle-color-2026-12-09)

### B16#12. Fire overwrites four billboard colors before insertion

- **Cleanup, statically verified.** Remove the four overwritten writes
  and the unused float conversion. Keep the random draw and final tint.
  The billboard color setter only writes the vertex colors and channels.
  [Fire trail](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillFire.cpp)
  [Billboard color setter](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard.cpp)

### B16#13. Magic Arrow updates its mesh twice in some frames

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Apply the
  variant offset and angle before one mesh update. Keep trail emission
  independent of that update. Remove overwritten start and target writes
  from Magic Arrow, Meteor Storm, and Slow Slash.
  [Magic Arrow](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillMagicArrow.cpp)
- **AUTOMATED TESTED.** The probe checks all six type inputs across emission,
  movement between emissions, and impact. ArchitectureTests checks the
  final pose order and update count. Field projectile checks remain pending.

### B16#14. Freeze Blade resolves the same texture name each frame

- **Partial, corrected lookup.** `MODERNIZACAO_COMPATIVEL`. Reuse the
  per-instance index after a successful lookup. Retry negative results.
  GPU texture invalidation preserves the model texture directory.
  [Freeze Blade](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillFreezeBlade.cpp)
  [Texture manager](../SOURCE/CLIENT/TMProject748/internal/render/resources/TextureManager.cpp)
- **STATICALLY VERIFIED.** Billboard and shade draws have separate hide
  rules. Billboard textures 45, 56, and 60 and billboard 2 fade mode 4 have
  explicit exceptions. Uniform suppression would change active cues and
  can change emission timing. Keep those rules pending visual evidence.
  [Billboard rules](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard.cpp)
  [Billboard 2 rules](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard2.cpp)
- **AUTOMATED TESTED.** The probe checks failed lookup, retry, cached index
  zero, and the other variant. ArchitectureTests checks the retry guard.

### B16#15–16. Skill effects retain unused state and legacy variants

- **B16#15, cleanup.** Remove 23 write-only members and their assignments.
  Keep active constructor decisions and input signatures. Slow Slash
  uses one spread constant with the existing random range.
- **B16#16, partial cleanup.** Remove repeated or unused `TMShade.h`
  includes and a base render call that returns success without a draw.
  The traced producers do not select Judgement 6, Fire 7/8, Magic Arrow
  3/4, Meteor Storm 5/6/9, or Holy Touch 2. Keep those legacy cases.
  [Skill effects](../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/)

The skill render probe found 29 baseline failures and passed all 41 checks
after correction. It runs the production methods against a test renderer and
scene. ArchitectureTests passed 3,196,531 checks. Release x86 built with zero
warnings and errors. Both WARP gates passed for the shared render paths.
Standard WER checks, client installation, and gameplay remain pending.

### B17#03. Capsule tooltip can overstate partial quest progress

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Display the
  highest set quest flag. The former overlapping masks displayed four for
  every nonzero progress flag. The active producer sends zero or `0x1000`.
  Both values keep their current display. The packet layout stays the same.
  [Client decoding](../SOURCE/CLIENT/TMProject748/internal/wire/CapsuleInfoContract.h)
  [Server projection](../SOURCE/SERVER/internal/game/celestial_capsule.go)
- **AUTOMATED TESTED.** The client covers single and cumulative flags and
  unrelated bits. The Go tests cover the active projection and wire layout.

### B17#04. Blocked grid overlays extend outside the item cells

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Place the
  overlay at the item origin. Use its current cell footprint on both axes.
  Use the skill icon's actual position for its cooldown overlay. Remove the
  unused background cell array and keep zeroed occupancy storage.
  [Grid draw and lifetime](../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp)
- **AUTOMATED TESTED.** ArchitectureTests checks the overlay geometry and
  occupancy ownership. Both WARP gates passed for shared render paths.
  Physical UI scaling and the skill belt remain pending.

### B17#05. The purchase throttle can intercept Carry stack splitting

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Route the
  Shift press to the clicked Carry grid before purchase handling. Require
  an empty hand cursor. Set the shared prompt's signed amount digit limit.
  Remove the encryption write, which has no reader. Keep quantity and item
  ownership checks on prompt acceptance and on the server.
  [Grid input](../SOURCE/CLIENT/TMProject748/internal/ui/SGridInput.cpp)
  [Prompt acceptance](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp)
- **AUTOMATED TESTED.** ArchitectureTests checks prompt routing, early
  rejection and the shared edit limits. The Go split tests cover quantity,
  slot snapshots, rejection and repeated requests. Game input is pending.

### B17#06. Mix slot lookup and drawing use different grid types

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Use the
  shared centered-receptacle predicate for selection and both lookups. Skip
  vacant entries before probing a regular grid. Preserve the distinction
  between footprint and origin lookup.
  [Grid lookup](../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp)
- **AUTOMATED TESTED.** The probe calls all three methods for each native
  mix type and covers a sparse Carry list and multi-cell lookup.

### B17#07. Grid input compares wrapped deadlines and changes the caster ID

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Apply the
  elapsed tick check to buy and right-click skill gates. Start purchase
  cooldowns only on purchase grids. Track the valid purchase tick zero.
  Use the queued caster ID in the local preview. Skill and attack clocks
  keep the field scene's shared unset value of zero.
  [Purchase and skill input](../SOURCE/CLIENT/TMProject748/internal/ui/SGridInput.cpp)
  [Field time policy](../SOURCE/CLIENT/TMProject748/internal/app/scenes/FieldActionPolicy.h)
- **AUTOMATED TESTED.** The probe covers startup, exact interval, and both
  sides of tick wrap. ArchitectureTests checks the right-click call path
  and caster ID. Skill prediction in game remains pending.

### B17#08. Commerce paths assume a complete grid and prompt

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Guard the
  catalog index, prompt and chat controls, and dependent mix item. Validate
  both sides of a generic drop before reading their abilities. Use the
  resolved endpoint for the quoted sale. Detach after the local send accepts
  the request. Preserve the drag after local rejection. Authoritative
  inventory and balance updates remain server-owned.
  [Commerce routes](../SOURCE/CLIENT/TMProject748/internal/ui/SGridCommerce.cpp)
  [Send acceptance](../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMUtil.cpp)
- **AUTOMATED TESTED.** The probe covers the resolved Carry slot, successful
  queueing, local rejection, absent prompt and normal confirmation. The Go
  merchant tests cover the standard purchase flow. Shop acceptance remains pending.

### B17#09. Two tooltip routes bypass the row and catalog bounds

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Guard the
  optional name control. Use bounded rows for mix help and item 3444. Check
  skill indices and attribute labels before lookup. Share the shop price
  format so the 3444 listing uses the active premium slot price. Keep the
  packed item's catalog price for the ordinary 3444 description.
  [Tooltip paths](../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp)
- **AUTOMATED TESTED.** The probe covers Gold, the fixed tax group, MP,
  the unsupported currency fallback, and Donate. Localized UI layout and
  gameplay prices remain pending.

### B02#01. Field controls have duplicate dispatch branches

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The compatibility
  dispatcher returns before eleven duplicated branches can run. Remove
  those branches and keep the existing handlers and event priority.
- The distributed `FieldScene2.bin` has one record each for close IDs
  368, 533, 1913, and 668. None of its 711 records uses the three later
  close aliases. Field events keep their resource IDs, and Escape emits
  the native IDs. Remove the unused fallback branches.
- **AUTOMATED TESTED.** The source contract detected all 14 branches in the
  baseline. The current suite checks the native close guards, button reset,
  inventory cascade, and chat event order. ArchitectureTests passed 3,201,800 checks.
- **CLIENT-TESTED pending.** Recheck X and Escape in the three native panels.
  Open Combat Control, Quest Log, and AutoTrade from the field menu.
  [Dispatcher](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp)
  [Event routing](../SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp)
  [Native close checks](../SOURCE/CLIENT/TMProject748/tests/UiModeContractTests.cpp)

### B02#07. Field dispatch admits obsolete packets

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The prior batch retired
  Donate, tower state, play information, and the EXP panel. The active `0x1D0`
  route forwarded to the shop handler. Its old RMB flag behavior was absent.
  Retire that alias and `0x755` at the receive boundary. The current Go producer
  search and saved native receive census contain neither opcode.
- Remove the commented daily reward dispatch. Remove the `ESCENE_DEMO`
  exclusion from field teardown. Active scene constructors assign field,
  server selection, character selection, or none. Keep the live BGM exclusions.
  [Historical and current packet contracts](protocol/opcode-compatibility-matrix.md#retired-field-routes-2026-12-09)
  [Receive checks](../SOURCE/CLIENT/TMProject748/tests/ReceivedPacketDispatchSelectionTests.cpp)
- **B07b#01, partial.** Six of twelve listed receive opcodes now reject
  before dispatch in this batch. The
  [regional and encode follow-up](#b0110-regional-and-encode-handlers-have-no-active-flow)
  completes the other six.
- **AUTOMATED TESTED.** The former and extended envelopes caused eight
  failing checks in the baseline. The current suite rejects both sizes and
  accepts the canonical shop list. SocketReceiveTests passed 295 checks.
  The Go wire suite and focused Water and shop tests passed. The Release x86
  client compiled and the installed executable matches the build hash.

### B01#10. Regional and encode handlers have no active flow

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. SMS has no caller.
  Regional playtime only writes unused fields. The rating splash is disabled
  before its first branch. Keep the logos, camera initialization, billing,
  timed notices, chat, and live server selection paths.
- **B07b#01, complete locally.** Remove `0x1CF`, `0x7DB`, `0xBFF`, `0x7BE`,
  `0xFBC`, and `0x13BD` at the receive boundary. Remove the additional
  regional `0xADA` handler. The Go server has no producer for these routes.
  The saved native census records the three encode variants. Their adapted
  handlers only returned. Native `0xBBF` remains unsupported.
  [Opcode evidence and sizes](protocol/opcode-compatibility-matrix.md#retired-field-routes-2026-12-09)
  [Receive checks](../SOURCE/CLIENT/TMProject748/tests/ReceivedPacketDispatchSelectionTests.cpp)
  [Live scene checks](../SOURCE/CLIENT/TMProject748/tests/FieldSceneSafetyTests.cpp)
- **AUTOMATED TESTED.** The baseline failed 39 checks. The updated client
  rejects exact and extended frames without dispatch or mutation. The live
  scene and notification checks pass. ArchitectureTests passed 3,201,764
  checks. SocketReceiveTests passed 295 checks. The Go wire, login, channel
  transfer, and premium shop tests passed. The Release x86 solution built.
  The installed client matches the executable hash in the audit plan.
- **CLIENT-TESTED pending.** Check the logos, background camera, channel
  selection, login, and notices on arrival in the field.

### B05#07. Client structures and Donate state have no consumers

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Remove 28 types with
  references confined to the same unused declarations. Remove `LojaDonate`
  and its unused vector. The earlier Donate fix retired the information
  vector and whisper command. Retain the active premium shop pair.
- **B06#11.** Remove the remaining two write-only temporary arrays. Earlier
  batches removed the listed private bonus, cash, Donate, and HUD state.
  [Struct definitions](../SOURCE/CLIENT/TMProject748/internal/core/BasedefStructs.h)
  [Premium shop contract](protocol/premium-shop.md#packets)

### B01#09. The demo scene has no transition

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Remove the inert demo
  scene and its project entries. Keep field entry and reload, server selection,
  and character selection. The remaining numeric state values are unchanged.
- **B06#12, B05#14.** Remove unreachable states and unused RMB and playtime
  fields. Remove the playtime struct and both structs tied to the demo scene.
  The server selection background keeps its active actor and camera paths.
  [Scene factory](../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp)
- **B10#19, B14#19.** The scene retirement also removed the demo-only object
  visibility, sky, and terrain branches.
  [Object visibility](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp)
  [Sky](../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSky.cpp)
  [Terrain](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundRender.cpp)
- **AUTOMATED TESTED.** The WARP render and field scene suites passed.

### B02#06. Summon formatting uses unbounded writes

- **Partial impact, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Bound
  the writes to the 128-byte prompt and 96-byte whisper body. The request
  handler terminates the 16-byte name at byte 15. In the shipped default, EN,
  and PT tables, row 228 uses one `%s` and produces at most 46 bytes. The
  supported payloads already fit both destinations.
  [Name source](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp)
  [Prompt and acceptance](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp)
  [Whisper layout](../SOURCE/CLIENT/TMProject748/internal/wire/WhisperMessagePacket.h)
- **AUTOMATED TESTED.** Both source contracts failed before the change and
  passed after it. The architecture text tests and Go wire suite passed.
- **CLIENT-TESTED pending.** Check the prompt and acceptance when the runtime
  provides a summon request. The current Go packet paths have no producer.

### B04a#01. Fixed melee acquisition skips the final actor

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The actor
  container uses a null-terminated list. Inspect the last actor even when it
  is the only node. Keep self and delayed removal exclusions. Fixed mode
  returns after the in-range scan, before pursuit.
  [Actor insertion](../SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp)
  [Combat Control contract](client/combat-control.md#cc-physical-attack-interval)
- **AUTOMATED TESTED.** The extracted production loop missed a singleton and
  the eligible tail in the baseline. Both cases passed after the fix. The
  probe also checked self, removal flags, and blocked pursuit.
- **CLIENT-TESTED pending.** Use physical C.C. in Fixed mode. Check a single
  enemy within attack range and an enemy beyond it.

### B05#03. Height projection can access a missing destination and wrap world coordinates

- **Partial impact, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Both
  production callers supply a 256-tile window and startup requires the shared
  height file. The old copy already blocked outside cells with a loaded map.
  Reject a missing destination or invalid size. Mark outside cells blocked
  directly and apply bit 2 only within the world bounds.
  [Height projection](../SOURCE/CLIENT/TMProject748/internal/core/Basedef.cpp)
  [Shared height contract](client/port-748.md#shared-static-route-maps)
- **AUTOMATED TESTED.** The probe reproduced the outside-cell issue with the
  shared payload absent. The corrected probe checked all four edges, masks,
  stride, invalid dimensions, an extreme origin, and null input. Both WARP
  suites passed.
- **CLIENT-TESTED pending.** Cross a terrain seam near a world edge with
  route prediction enabled.

### B05#01. An unused damage query skips the equipped main hand

- **Confirmed, dormant.** `BASE_GetMobAbility` skips slot 6 for type 2 and
  skips slot 7 when empty. The live callers request only 3, 26, 27, and 53.
  Keep this dormant defect open for any future type 2 consumer. The server
  owns combat damage.
  [Client ability query](../SOURCE/CLIENT/TMProject748/internal/core/BasedefCombat.cpp)
  [Authoritative equipment score](../SOURCE/SERVER/internal/game/equipment.go)

### B05#02. Legacy premium mount preview range differs in two queries

- **Partial, no active item affected.** The static and unrefined queries stop
  at 3994. The legacy server loader accepts definitions through 3999. The
  live mount catalog configures legacy IDs 3980 through 3989. All client rows
  from 3993 through 3999 decode to zero, and the server item catalog has no
  rows for them. The active KR mounts use their imported IDs.
  [Ability queries](../SOURCE/CLIENT/TMProject748/internal/core/BasedefItems.cpp)
  [Active mount catalog](../SOURCE/SERVER/data/content/mounts.json)
  [KR migration](#native-client-compatibility-follow-up--2026-12-02)

### B05#04. Tooltip requirement color omits the Soul Limit check

- **Partial impact, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The class
  line and equip action share the transformation check and the learned Soul
  Limit flag. Remove one duplicate item comparison and an unused grade.
  The compact client catalog, wide overrides, and server catalog have no
  `EF_TRANS=3` definition. The Go equip handler uses the current catalog's
  position, class, and stat rules.
  [Tooltip contract](client/port-748.md#item-tooltip-state-and-requirements)
  [Go equip check](../SOURCE/SERVER/internal/game/equipment.go#L612)
- **AUTOMATED TESTED.** The production-branch probe checked 20 combinations
  of transformation requirement, progression, and learned skill. Go equipment
  and offhand tests passed. Database-dependent cases require an isolated database.
- **CLIENT-TESTED pending.** Compare the EN/PT requirement color with the equip
  result using a fixture that supplies an `EF_TRANS=3` item.

### B06#08. Weapon trail setup assumes a complete frame hierarchy

- **Partial impact, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Initialize
  root ancestry to the existing zero terminator. Check the rig range before
  hand lookup and require a root before configuring either trail. Remove the
  extra affine translation. The trail overwrites its interpolated translation
  with the hand anchor before producing vertices.
  [Frame renderer](../SOURCE/CLIENT/TMProject748/internal/core/CFrame.cpp)
  [Trail interpolation](../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp)
- **AUTOMATED TESTED.** A probe linked the production matrix code and exercised
  both hand branches against a mesh stub. Ten cases passed, covering missing
  parents, missing roots, invalid rigs, single transforms, and preserved ribbon
  coordinates. Both WARP suites passed.
- **CLIENT-TESTED pending.** Observe both hands with visible weapon trails
  through an attack and equipment swap on a physical GPU.

### B06#09. Camera shake amplifies vertical motion and retires on clock rewind

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The original
  x86 code feeds identical arguments into both sine calls. Match that waveform.
  Clamp the elapsed time for rendering and retirement. Keep the field-entry
  camera endpoints and exact expiry boundaries.
  [Original waveform evidence](../.agents/research/client748/flows/world/camera-earthquake-waveform.md)
  [Camera contract](client/port-748.md#field-camera-distance-2026-11-08)
- **AUTOMATED TESTED.** The probe checked seven ordinary samples, clock rewind,
  unsigned wrap, entry zoom, and both retirement boundaries. ArchitectureTests
  failed five new combined checks before the batch and passed all 3,201,773
  afterward. Both WARP suites passed.
- **CLIENT-TESTED pending.** Trigger a camera shake and cross a field transition.

### B06#10. The Water macro has no producer

- **STATICALLY VERIFIED.** The private `0x755` envelope was the only callback
  into the client macro. Remove the callback, strategies, factory and singleton.
  The Go server continues Water through the active scroll and reward flow.
  [Server recovery](server/ground-items.md#water-scroll-recovery)
- **B04a#02, B05#05.** The Water handler and `stWaterScrollMacro` are gone.
  The prior field route retirement removed the other three packet structs.

### B05#06. Unused packet declarations remain in Basedef

- **STATICALLY VERIFIED.** The current source and tools contain no consumers
  of the eight listed structs or the `MSG_CombineItemLindyAlt_Opcode` constant.
  Remove the nine declarations with the commented `0x671` branch.
  [Packet definitions](../SOURCE/CLIENT/TMProject748/internal/core/BasedefPackets.h)

### B17#10. The HUD compatibility header includes itself

- **Superseded partial cleanup.** The earlier pass removed the self-include.
  The tower handler and Water macro still named the global at that time.
- **STATICALLY VERIFIED.** The tower handler was removed in the earlier
  route retirement. The Water macro was the last reader. Retire the header,
  global and project entries with the macro.
  [Water macro disposition](#b0610-the-water-macro-has-no-producer)

### B17#11. Unsupported item uses can show a green drop preview

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Use the
  same unsupported-item predicate in the item-use preview and drop.
  Remove the three later-client green highlight branches. The direct
  shop and item placement previews keep their existing routes.
  [Item-use preview](../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp)
  [Shared rejection policy](../SOURCE/CLIENT/TMProject748/internal/ui/UnsupportedItemFeatures.h)
- **STATICALLY VERIFIED.** The shared check precedes all green item-use
  paths. Drag preview acceptance with real items remains pending.

The grid commerce probe found ten failures in 17 baseline checks and passed
all 25 current checks. ArchitectureTests passed 3,196,539 checks. The Go
capsule, split, and purchase tests passed. Release x86 built with zero
warnings and errors. Both WARP gates passed. The standard WER gate,
installation and gameplay acceptance remain pending.

### B18#04. Constructors write through caller-owned text

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Copy and
  bound both captions before replacing underscores. Preserve the single
  blank placeholder and leave the caller's buffer intact.
  [Button](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SButton.cpp)
  [Editable text](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SEditableText.cpp)

### B18#05. Buttons hide permanent captions after pointer exit

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Draw the
  permanent caption on the first visible frame. Keep it visible across
  pointer exit. Ordinary captions still follow hover.
  [Button input and draw](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SButton.cpp)

### B18#06. Control input assumes a scene and capture owner

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Check the
  optional container before mouse capture, release, or focus changes.
  Preserve another control's capture or focus. Modal release uses the
  guarded panel route.
  [Panel](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SPanel.cpp)
  [Focus](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SEditableText.cpp)
  [Modal input](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SMessageBox.cpp)

### B18#07. List input reaches absent or off-screen rows

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Guard
  Page Up and Page Down when the list has no scrollbar. Give the scrollbar
  first access. Select only populated rows inside the visible range.
  Discard the unused hover row.
  [List input](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SListBox.cpp)

### B18#08. Centered amounts measure the padded color layers

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Center the
  complete amount and compensate for proportional padding at each color
  boundary. If measurement fails, use the control center as a shared origin.
  `resource_text::Measure` already cleared the output size on entry.
  [Text layout](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SText.cpp)
  [Text measurement](../SOURCE/CLIENT/TMProject748/internal/platform/windows/ResourceTextGdi.h)

### B18#09. Layered amounts rasterize the base text twice

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Complete
  the four groups before the raster calls. Preserve group colors and delimiter
  placement. Each layer receives one call per update.
  [Text update](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SText.cpp)

### B18#10. Progress controls can project a negative fill

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Initialize
  both dimensions and permit missing atlas metadata. Show an empty fill for
  a nonpositive maximum. Bound valid values before projecting the fill.
  [Progress bar](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SProgressBar.cpp)

### B18#11. Editable text refresh can override its assigned color

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Use the
  assigned color for both text refresh and caret draws. The editor saves a
  blocked character without issuing event 8. Keep the current character
  limit and review the dormant event path with its callers.
  [Edit control](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SEditableText.cpp)
  [List editor](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SListBox.cpp)

### B18#12. Dialog text and panel visibility have incomplete default paths

- **Partial, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Accept an
  absent first message and preserve wrapping for supplied text. Expose both
  visibility overloads on the message panel. The application starts the
  timer before scene construction and destroys scene owners before the timer.
  [Message box](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SMessageBox.cpp)
  [Message panel](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SMessagePanel.h)
  [Application lifecycle](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp)

### B18#14. Three widgets allocate controls outside their display paths

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove
  the detached party panel and the unused second notification text. Carry
  the visible notification text and timing across scene changes.
- Remove the always-hidden reel layer. Preserve the nine result cells and
  the order of the visible siblings.
  [Party rows](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SListBox.cpp)
  [Scene notifications](../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp)
  [Reel composition](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SReelPanel.cpp)

### B18#15. The scrollbar layout header was absent from the project

- **Confirmed, corrected locally.** Register the existing header in the client
  project and the UI controls filter.
  [Client project](../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj)
  [Client filters](../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj.filters)

### B18#16. Two controls retain inactive layout branches

- **Confirmed, corrected locally.** Startup and global initialization select
  UI mode 2. Remove the inactive dialog and vertical scrollbar branches.
  Preserve the active textures, hit geometry, child order, and horizontal
  scrollbar layout.
- Delete the commented grid insertion example. The live grid method remains
  the caller's entry point.
  [Startup mode](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp)
  [Dialogs](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SMessageBox.cpp)
  [Scrollbars](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SScrollBar.cpp)
  [Grid insertion](../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp)

### B18#17. Control update and draw paths contain unused work

- **Confirmed cleanup.** Remove the unused row scan and editor self-assignment.
  Check each row pointer before drawing. Remove the no-op progress reset and
  discard the scrollbar's unused listener interface and empty draw override.
- Keep the scrollbar's outgoing change events. Let text input use the
  identical base mouse and IME hooks.
  [List drawing](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SListBox.cpp)
  [Scroll events](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SScrollBar.cpp)
  [Base input hooks](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp)

### B18#18. Control classes retain unused members and accessors

- **Partial cleanup.** Remove the unused accessors and state from the
  controls. The discarded unique ID counter had no reader. The discarded
  reel result, prize, and bet fields had only writes. The handler still
  applies stop positions and winning lines.
- Keep the real-position and real-size setters for their active callers.
  Reuse the existing event 8 constant in the list handler. Retain the
  remaining named image and layout values.
  [Control interfaces](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.h)
  [Reel state](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SReelPanel.h)
  [Reel result handler](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp)

### UI control correction validation

- **STATICALLY VERIFIED.** Traced the input owners and retained the active
  selection, color, and progress paths. The project and filter reference the
  same existing header.
- **AUTOMATED TESTED.** A C++ probe compiled production excerpts. The
  baseline failed eight of 30 checks. The current code passed all 36 checks,
  including six optional-owner and invalid-geometry cases. ArchitectureTests
  passed 3,196,548 checks. Release x86 built with zero warnings and errors.
  Both WARP gates passed.
  [Architecture contracts](../SOURCE/CLIENT/TMProject748/tests/UiModeContractTests.cpp)
- **CLIENT-TESTED pending.** Check dialog input, caption display, editable
  colors, page keys, and monetary text in gameplay. The standard WER gate
  and installation remain pending.

### UI control cleanup validation

- **STATICALLY VERIFIED.** All remaining references to the removed control
  state were writes or wrappers with no callers. The message panel still
  transfers its visible text on scene change.
- **AUTOMATED TESTED.** The production-excerpt probe produced 175 matching
  records for dialog children, scrollbar geometry and callbacks, notification
  composition, and reel visibility. Each reel used nine fewer allocations.
  Each notification panel used one fewer. ArchitectureTests passed
  3,196,551 checks. Release x86 built with zero warnings and errors.
  Both WARP suites passed.
  [Architecture contracts](../SOURCE/CLIENT/TMProject748/tests/UiModeContractTests.cpp)
- **CLIENT-TESTED pending.** Check the party row, notification transfer,
  dialog clicks, chat resizing, and reels in gameplay.

### B19#05. WARP tests omit the production frame adapter

- **Confirmed, corrected locally.** Build the production renderer with a
  console test entry point and select WARP. Keep hardware as the game
  default. Permit the isolated renderer to run without gameplay owners.
  Skip the skin outline when its scene or object manager is absent.
  `MODERNIZACAO_COMPATIVEL`.
- **AUTOMATED TESTED.** Read back HUD, font mask, and rotated minimap
  pixels. Check inventory tint and verify pixels from static, equipment,
  and skinned meshes. Inject a failed draw result and verify that the
  reopened device redraws retained geometry and recreates the atlas.
- Release x86, the existing WARP suites, and the adapter WARP suite
  passed. Physical GPU and gameplay acceptance remain pending.
  [Adapter test](../SOURCE/CLIENT/TMProject748/tests/D3D11FrameRendererTests.cpp)
  [Build gate](build-and-integration.md#client)

- **Automated recheck, 2026-12-10.** The Release x86 solution and all three
  WARP test targets built. All three tests passed in the interactive session.
  The standard build script stopped earlier at the crash capture gate.
  Windows Error Reporting was disabled by policy. The fast-fail and heap
  corruption cases each lacked a crash record and minidump.

### B19#06. The opt-in audit gate includes obsolete checks

- **Confirmed, corrected locally.** Remove the environment switch and the
  retired Direct3D 9 assertion. Run the equipment slot, memo bounds, and
  promotion target checks on every architecture run.
- At this stage, the SMS memo path stopped after one bounded three-row write.
  The [regional follow-up](#b0110-regional-and-encode-handlers-have-no-active-flow)
  removed the uncalled helper.
  Check the current WebView local origin and action parsing order. The
  existing stack split test covers AUDIT-CPP-06.
- **AUTOMATED TESTED.** ArchitectureTests passed 3,196,555 checks with
  and without the former opt-in variable.
  [Assertions](../SOURCE/CLIENT/TMProject748/tests/FieldSceneSafetyTests.cpp)
  [Stack split](#b1705-the-purchase-throttle-can-intercept-carry-stack-splitting)

### B04b#01. The legacy donate shop has no server route

- **Confirmed, corrected locally.** Retire `0x301` on the wire and in
  the field dispatcher. Remove its unused selection state and whisper sender.
  The coordinated Premium Nell request, purchase, and result packets own
  the active shop flow. `MODERNIZACAO_COMPATIVEL`.
- **STATICALLY VERIFIED.** The Go source and saved native opcode census
  have no producer or native site for the retired opcode.
  [Protocol retirement](protocol/opcode-compatibility-matrix.md#retired-field-routes-2026-12-09)
  [Premium contract](protocol/premium-shop.md#packets)

### B04b#02. The legacy experience notice clears the chat editor

- **Confirmed, corrected locally.** The initial review found that
  `0x5000` cleared the chat editor and focus. Retire this route with
  `0x457` and `0x2132`. The latter two wrote data without readers.
  Remove the unused packet types and client state.
  `MODERNIZACAO_COMPATIVEL`.
- **STATICALLY VERIFIED.** Go uses `0x337` and `0x338` for experience.
  Tower War publishes its announcements through the regular message contracts.
  The prior receive gate already required each retired route's minimum length.
  [Tower War contract](guild-wars.md#tower-war)
  [Receive boundary](../SOURCE/CLIENT/TMProject748/internal/wire/ReceivedPacketDispatch.h)

### Validation for the four retired field routes

- **AUTOMATED TESTED.** The receive test had 16 failures on the prior
  gate. It checks both the former minimum and an extended frame for each
  retired opcode. The revised gate rejects the frames without delivery or
  mutation. ArchitectureTests passed 3,195,990 checks. The Go wire suite
  and focused Premium Nell, Tower War, and experience tests passed.
  The affected client target compiled in Release x86.
- **CLIENT-TESTED pending.** Gameplay acceptance requires an authorized
  client run.
  [Dispatch regression](../SOURCE/CLIENT/TMProject748/tests/ReceivedPacketDispatchSelectionTests.cpp)

### B04b#03. Trade finds the native character and inventory buttons

- **False positive, statically verified.** The shipped `FieldScene2.bin`
  has buttons `293` and `294` under parent `292`. The control lookup
  resolves `B_CHAR` and `B_EQUIP`
  to those buttons through the shared aliases. Trade opening deselects
  both controls when present.
- **AUTOMATED TESTED.** An isolated test compiled the two production lookup
  functions. Both native IDs and both aliases returned their controls.
  An exact live ID took precedence. A deleted control allowed fallback.
  [Control census](../.agents/research/client748/inventory/ui-matrix.tsv)
  [Trade open](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneTrade.cpp#L64)
  [Lookup](../SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp#L389)

### B04b#05. The drop cooldown is shared across field scenes

- **Confirmed, corrected locally.** Give each field scene its own unsigned
  timestamp. Track a drop attempt at tick zero and allow the first valid
  attempt immediately. Preserve the inclusive 1,000 ms interval and the
  existing Carry and Cargo position fields. `MODERNIZACAO_COMPATIVEL`.
- **STATICALLY VERIFIED.** Relogin and channel transfer construct a fresh
  field scene. The prior subtraction already used unsigned arithmetic.
  Use the shared elapsed-time policy for wrap and small backward corrections.
  [Field transition](../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L741)
  [Drop timing](server/ground-items.md#rules)
- **AUTOMATED TESTED.** The isolated production drop method failed four
  baseline checks and passed all 13 current checks. These cover two scene
  instances, tick zero, clock wrap, a backward step and packet fields.
  Four Go ground-drop tests passed, including source preservation on rejection
  and disconnect during persistence.

### B04b#06. Merchant classification repeats a type-15 outcome

- **Partially confirmed, corrected locally.** `m_dwID` is unsigned. The
  mouse caller already requires the player and ground. Centralize the
  classification and guard the player and ground lookups where needed.
  Remove the type-15 town and equipment reads. They did not change the
  classification. `MODERNIZACAO_COMPATIVEL`.
- **STATICALLY VERIFIED.** Preserve auto-trade popup priority, trade
  descriptions, face and sector exceptions, and merchant values 8 through
  15 for IDs below 1000. The removed town lookup could also set a
  terrain diagnostic during hit-testing.
  [Merchant lookup](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp#L25)
- **AUTOMATED TESTED.** Compare the prior and revised classifiers across
  73,728 initialized cases. All results match. Focused checks also cover
  a missing player or ground, missing hover and popup priority.

### B04b#07. Automatic consumables report success without a send attempt

- **Confirmed, corrected locally.** Reject a wrong `EF_VOLATILE` value
  before sending or refreshing the HUD. The automatic cycle can proceed to
  its next task. Guard missing owners and incomplete inventory entries.
  Keep capsule name validation active when the notice panel is absent.
  `MODERNIZACAO_COMPATIVEL`.
- **STATICALLY VERIFIED.** Keep the valid Carry search order, item positions
  and shared 200 ms cooldown. After a send attempt, keep the cooldown because
  a socket flush can fail after enqueue. Inventory changes on server
  snapshots. [Inventory paths](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventory.cpp#L635)
  [UseItem contract](wire-opcode-catalog.md#current-dispatch)
- **AUTOMATED TESTED.** The probe found three false success returns on the
  baseline. The combined merchant and item-use probe passed all 24 checks.
  Eight focused Go tests passed for item-use rejection and resync, mount
  feed, tickets and capsules.

### Validation for drop timing, merchant classification and item use

- **AUTOMATED TESTED.** The field contract tests cover the per-scene drop
  clock and reject ineligible consumables before a packet or HUD refresh.
  ArchitectureTests passed 3,195,994 checks. The affected client target
  compiled in Release x86.
  [Field regressions](../SOURCE/CLIENT/TMProject748/tests/FieldViewContractTests.cpp)
- **CLIENT-TESTED pending.** Confirm drop after login and channel transfer,
  merchant interactions and automatic item order in an authorized client run.

### B03#04. The skill-master click repeats an unreachable shop branch

- **Confirmed, removed locally.** The first type-3 branch calls the skill
  master handler and returns. Remove the repeated type-3 shop request.
  The focused probe confirms one skill-master call and a separate shop
  request for ordinary merchants.
  [NPC click routing](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L456)

### B03#05. Player IDs can reach the merchant quest route

- **Confirmed, corrected locally.** Require an NPC ID before the quest
  and fallback challenge routes. Preserve player-shop handling.
  `MODERNIZACAO_COMPATIVEL`.
- **STATICALLY VERIFIED.** Keep type 8 on the existing quest route.
  Its later challenge branch was unreachable. The current server admits
  city-war collectors with exact merchant type 6. Balmus, Kara, and
  Empis all use that type. The native wire record covers the challenge
  handshake. [Collector check](../SOURCE/SERVER/internal/game/guild_economy.go#L32)
  [Native challenge contract](../.agents/research/client748/flows/transport/challenge-confirm-request.md)

### B04b#08. The quest prompt accepts ID zero

- **Confirmed, corrected locally.** Reject IDs below 1000 and a missing
  object manager at the quest handler. The two head-58 rules share the
  same prompt and target fields. Keep both merchant conditions.
  `MODERNIZACAO_COMPATIVEL`.
- **STATICALLY VERIFIED.** The old dispatcher could pass ID zero when
  the target's merchant nibble was 8 through 15. The audit's unconditional
  prompt claim applies only after the earlier quest rules fall through.
  [Quest click](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp#L891)

### B04b#09. The later-client bag pages never bind

- **Confirmed, removed locally.** Retire the Japanese bag-page method,
  its two calls, and five fields. The active 7.48 scene has one 63-slot
  Carry grid. The old second-page texture branch could never run.
  [Field resource census](../.agents/research/client748/inventory/ui-matrix.tsv)
- **STATICALLY VERIFIED.** The live bodies of both item and score handlers
  match after removing the inert calls. The mount HP fast path and item
  guards now use live source anchors.
  [Item update checks](../SOURCE/CLIENT/TMProject748/tests/SceneDisconnectContractTests.cpp#L883)

### Validation for NPC click routing and inventory page cleanup

- **AUTOMATED TESTED.** The production-method probe reports 26 baseline
  failures and passes all 40 checks after correction. It covers player
  and zero IDs, absent scene ownership, dialogs, air travel, player shops,
  rune donation, and both request layouts. ArchitectureTests passed
  3,195,996 checks. Release x86 compiled. Eight Go NPC and challenge tests
  and the SendItem fixture test passed.
- **CLIENT-TESTED pending.** Confirm quest, skill-master, and city collector
  clicks and inventory updates during an authorized client run.

### B04b#10. Unbound equipment and inventory grids duplicate state

- **Confirmed, removed locally.** Remove the two unbound equipment pointers
  and the redundant Carry and Cargo arrays. Use the bound Carry grid for
  pickup notices, grid mode updates, and trade highlight restoration.
  `MODERNIZACAO_COMPATIVEL`.
- **STATICALLY VERIFIED.** Necklace still binds to control 354. Alternate
  controls 1048976 and 1048977 remain empty, nonselectable, and hidden when
  present. The audit's slot-rejection claim applies to transactions. The
  `0x182` update can still store authoritative items in positions 16 and 17
  without binding a visual grid.
  [Grid binding](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventory.cpp#L49)
  [Equipment evidence](../.agents/research/client748/flows/ui/equipment-slot-compatibility.md)
  [Single-slot update](client/port-748.md#single-slot-update-destination-validation)

### B03#06 and B02#02. The item-sale password prompt has no caller

- **Duplicate findings, removed locally.** Remove `VisibleInputPass`, its
  mode 11 submit branch, the unbound sell grid pointer, and the inert
  `SellItem2` method. The old submit branch dereferenced the pointer, but
  the only method that selected mode 11 had no callers.
- **STATICALLY VERIFIED.** Shop pricing, guild naming, and stack splitting
  keep their active input modes and shared controls. Character deletion
  keeps its separate password flow.
  [Field input dispatch](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp)
  [Merchant panels](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp)

### B17#12. Grid controls retain unused modes and fields

- **Partially confirmed, cleaned up locally.** Remove five unused fields
  and four grid modes with no producer. The native mix receptacle modes and
  their presentation remain active. `SellItem2` shares the password cleanup.
- **STATICALLY VERIFIED.** The resource reader interprets `BinGrid.nType`
  as an item type. Keep the resource mappings to equipment positions 16 and
  17 for alternate layouts and leave the corresponding controls disabled.
  [Resource reader](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneResources.cpp)
  [Grid control](../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp)

### Validation for inventory grid and password cleanup

- **AUTOMATED TESTED.** The before-and-after probe matched all 1,305 cases
  for pickup, grid modes, equipment controls, and trade highlighting. All
  four packet-handler comparisons differ only in the removal of redundant
  null assignments. ArchitectureTests passed 3,195,997 checks. The Release
  x86 client and both WARP suites passed.
- **AUTOMATED TESTED.** Sixteen focused Go tests passed. They cover sale
  acknowledgement and rollback, drop and swap admission, legacy equipment
  migration, Necklace, and the two wire layouts.
- **CLIENT-TESTED pending.** Verify pickup, trade close, merchant prompts,
  and equipment refresh in an authorized client run. The solution build and
  standalone test executables required no game launch.

### B03#07. The experience notice assumes all chat controls exist

- **Confirmed, corrected locally.** The local experience display command
  can run with no notice list. Allocate a notice row only when the list
  exists. Clear the editor and restore focus independently when available.
  Keep the existing key mode rule for focus. `MODERNIZACAO_COMPATIVEL`.
- **STATICALLY VERIFIED.** The command reaches this method through the chat
  editor. A missing editor is therefore a defensive check in this method.
  The notice text, color, and experience toggle retain their previous values.
  [System notice](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneChat.cpp#L272)

### B03#08. The guild prompt assumes the input panel exists

- **Confirmed, corrected locally.** Check the control container, panel,
  caption, and edit before recording the promotion target or changing modes.
  Keep the dimming background optional. `MODERNIZACAO_COMPATIVEL`.
- **STATICALLY VERIFIED.** Use native caption 630 and edit 627. The lookup
  already translated the later IDs to those controls on the shipped layout.
  The mode-8 submit path keeps its identity check and existing packet.
  [Guild prompt](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSocial.cpp#L181)
  [Control aliases](../SOURCE/CLIENT/TMProject748/internal/core/WYD748Assets.cpp#L1091)

### Validation for optional chat and guild controls

- **AUTOMATED TESTED.** The focused field contract suite reported four
  baseline failures, then passed all 52 checks. A probe of the production
  methods passed 48 combinations of missing controls and key modes.
  Three Go tests passed for channel ownership, promotion rejection and
  rollback, and recipient language.
  [Field tests](../SOURCE/CLIENT/TMProject748/tests/FieldSceneChatContractTests.cpp#L63)
- **CLIENT-TESTED pending.** Verify experience notices and the guild
  promotion editor in an authorized client run.

### Local visual audit follow-up, 2026-12-09

- **Ground drop. Confirmed, corrected locally.** The owner observed pickup
  during the drop press. The channel 1 log recorded drop and pickup of item
  410 in the same second for objects 10074, 10076, and 10077. Each pair
  contains two committed operations. The client suppresses repeats and the
  field release for the press that started the drop.
  [Drop lifecycle](client/port-748.md#confirmed-item-drop-lifecycle)
- **Warehouse. Confirmed, corrected locally.** The client log records clicks
  on the type 2 NPC 1015. The owner saw the warehouse open and close without
  an approach notice. The client now checks range before opening and shows
  the localized notice on rejection. The range check also closes an open
  warehouse when the player leaves.
  [UI contract](client/ui-windows.md#input-and-hud-behavior)
- **Guild menu. Confirmed, corrected locally.** The screenshot shows
  `Líder` on all three promotion buttons. The server log records
  `QaMembro` reaching sub-leader rank 6 at 19:00:36. The three buttons
  now use the localized sub-leader caption. The existing controls and
  promotion contract retain their IDs.
  [UI contract](client/ui-windows.md#input-and-hud-behavior)
- **STATICALLY VERIFIED.** The three changes are
  `MODERNIZACAO_COMPATIVEL`. They use the existing drop, NPC range, and
  guild promotion contracts.
- **AUTOMATED TESTED.** The input and warehouse probe passed all 10 cases.
  The baseline failed eight. Release x86 compiled. ArchitectureTests
  passed 3,196,012 checks, and SocketReceiveTests passed 295 checks.
  The 50 selected Go regressions passed for loot, Cargo, NPC range, and
  guild promotion.
- **CLIENT-TESTED.** The owner approved the other checks performed in the
  first session. The three corrected paths await a new client run. The
  verified build was installed after the open clients released `WYD.exe`.
  [Visual acceptance plan](../.agents/handoffs/client748-audit-correction-plan.md#local-visual-session)

### NPC and panel routing follow-up, 2026-12-09

- **B04b#11, confirmed and corrected.** Shany has head 67 and merchant
  value 101 at (3655, 3117). That click opened shared mix panel 5 in
  mode 1. Every submission in that mode failed before enqueue. The
  alternate route and its merchant hit test are removed. Lindy, Odin,
  and the six-slot Compositor retain their inputs and packet routes.
  Both shipped field resources use button 1375 and omit the later 65859
  alias. The active button dispatch now follows those resources.
  [Wire contract](wire-opcode-catalog.md#retired-and-incomplete-legacy-paths)
- **B03#09, confirmed and corrected.** The channel panel tolerates
  missing optional controls. It hides the active message and opens the
  list for the current group. The fallback requires a player, socket,
  and timer before starting the existing quit request.
  [Channel selection](client/port-748.md#channel-selection-and-login-timeout-2026-11-28)
- **B04b#13, confirmed cleanup.** The player interaction menu retains its
  blank caption. Remove the discarded formatted title and rectangle check.
- **STATICALLY VERIFIED.** The lot is `MODERNIZACAO_COMPATIVEL`. The
  current spawn data, native resource IDs, and server dispatch define
  the active routes. The native alternate packet remains documented.
- **AUTOMATED TESTED.** Four new architecture checks failed on the baseline.
  All 3,196,016 checks passed after the correction. The production-method
  probe passed 29 cases for mix and channel UI, including absent controls.
  Both field resources parsed. Focused Go data and game contracts passed.
  Release x86 compiled and the local install matched the built executable.
- **CLIENT-TESTED pending.** Click Shany and the supported artisans.
  Open the channel panel from the field and confirm the configured rows.
  Verify the interaction menu still opens for a second player.
  [Visual acceptance plan](../.agents/handoffs/client748-audit-correction-plan.md#remaining-visual-acceptance)

### Field input and cooldown follow-up, 2026-12-09

- **B02#04, confirmed and corrected.** Party skill selection uses the
  elapsed attack interval for both branches. Trade confirmation uses
  one sampled tick and opens at 2,000 ms. Valid wrap and small backward
  corrections preserve both cooldown boundaries.
  [Trade contract](client/port-748.md#first-trade-check-acknowledgement)
- **B04a#29, confirmed and corrected.** Open the portal list with an
  optional skill panel. Close the skill panel when present.
  [Portal window contract](client/port-748.md#portal-selection-and-item-panels)
- **B06#02, confirmed and corrected.** The translator checks the virtual
  key table index before reading state in each key handler.
  [Input lifecycle](client/port-748.md#input-on-release-and-deactivation)
- **STATICALLY VERIFIED.** The three changes are
  `MODERNIZACAO_COMPATIVEL`. The server still validates trade and skill
  requests through their existing contracts.
- **AUTOMATED TESTED.** Five new architecture checks failed on the baseline.
  All 3,196,023 checks passed after the changes. Focused Go trade and skill
  consumer tests passed. Release x86 compiled and matched the local install.
- **CLIENT-TESTED pending.** Check movement and hotkeys, portal selection
  with Skill open, party skill selection, and repeated trade confirmation.

### Server clock correction follow-up, 2026-12-09

- **B07a#02, confirmed and corrected.** A backward step after the instance
  timer starts preserves its duration. The HUD still expires at the
  configured number of seconds.
- **B07a#03, partial and corrected.** A backward step preserves the skill
  gate and overlay. The helper now rejects nonpositive durations.
  Its live catalog path already clamps delay to a positive value.
- **B07a#04, confirmed and corrected.** Automatic buffs retain their
  affect units and recast delay during a backward step.
- **B07a#05, confirmed and corrected.** Send cadence, queued movement, and
  physical attack retry preserve the wait during a backward step.
- **STATICALLY VERIFIED.** The lot is `MODERNIZACAO_COMPATIVEL`. These
  paths use the existing scene countdown tolerance for small backward
  steps. Each path keeps its duration, comparison boundary, and clock source.
  [Elapsed time contract](client/port-748.md#server-clock-corrections)
- **AUTOMATED TESTED.** The baseline failed all eight new timing checks.
  ArchitectureTests passed 3,196,031 checks after the changes.
  SocketReceiveTests passed all 295 checks. The focused Go run passed
  104 tests and subtests for trade, instance entry, skill, and movement.
  Release x86 compiled and matched the local install.
- **CLIENT-TESTED pending.** Check instance countdown, skill overlays,
  automatic buffs, and movement during ordinary local play. Clock
  correction and natural wrap have automated boundary cases.

### Scene lookup and notice transfer follow-up, 2026-12-09

- **B06#04, confirmed and corrected.** Actor and item lookups return no
  match without an active scene. An empty type root cannot reach a sibling
  with a matching ID from another control or entity tree.
- **B06#05, partial and corrected.** Both panels and both text controls
  gate notice transfer. Ordinary scene creation supplies them. B18#14
  already removed the second text field. Missing notice controls leave
  the outgoing scene eligible for cleanup.
- **B06#06, confirmed and corrected.** The generic ID lookup traverses
  and returns `TreeNode*`. The retained ID deletion overload delegates
  to the shared pointer path. Source review found no live caller of that
  overload.
- **STATICALLY VERIFIED.** The lot is `MODERNIZACAO_COMPATIVEL`. Live
  matches keep preorder and deleted subtrees remain excluded. Notice
  transfer keeps its existing timing. [Scene contract](client/port-748.md#scene-replacement-during-a-frame)
- **AUTOMATED TESTED.** Four new source-contract checks failed against
  the baseline. ArchitectureTests passed 3,196,035 checks after the fix.
  An isolated probe of the production methods passed 57 checks, including
  missing roots, nested live nodes, deleted subtrees, optional notices,
  and a second replacement before deferred cleanup. SocketReceiveTests
  passed 295 checks. The Release x86 build matched the local installation.
- **CLIENT-TESTED pending.** Enter the field, return to character or
  channel selection, and enter again. Confirm normal actor and ground
  item selection and check whether a current notice survives the change.

### Field control and guild menu follow-up, 2026-12-09

- **B02#03, confirmed and corrected.** The historical Portuguese client
  shows control 817 in the guild submenu. The active client immediately
  hid it. Show it for a leader targeting another valid guild. The prompt
  and confirmation repeat the same check. The common invite now sets its
  final visibility directly. Both shipped resources define it as a
  button, whose input handler does not acquire panel drag capture.
- **B02#05, partial and corrected.** Guard alternate close controls,
  the optional message-list panel, the chat editor, and the party list.
  The active field binds the message-list panel by ID `669`. `TMScene`
  constructs the separate timed-notice panel before field layout loads.
  This construction covers the reported timed-notice accesses. Both
  field resources omit RPS controls `1616` through `1619`.
- The later control pass retired the unused alternate close branches.
  [Native close disposition](#b0201-field-controls-have-duplicate-dispatch-branches)
- **B02#08, RPS group only.** Remove four unbound RPS members with their
  three unusable whisper handlers.
  [Later field-state review](#b0208-unread-field-scene-state)
- **STATICALLY VERIFIED.** The lot is `MODERNIZACAO_COMPATIVEL`. The
  declaration uses existing 20-byte `0xE0E` and the captured nonzero guild
  ID. The server retains admission and persistence. [Native visibility evidence](../.agents/research/client748/flows/ui/player-interaction-menu-lifecycle.md#guild-submenu-visibility)
  [Current declaration contract](client/port-748.md#guild-declaration-menu)
- **AUTOMATED TESTED.** Six initial regression checks failed on the
  baseline. The final run passed 3,196,042 architecture checks and 295
  socket checks. The production-method probe passed 51 checks for menu,
  prompt, confirmation, rejection, and loss of rank. Focused Go game and
  wire tests passed. Release x86 compiled and matched the local install.
- **CLIENT-TESTED pending.** Confirm that an eligible leader sees the
  declaration button with another guild and that it opens the existing
  prompt. Check cancel, an ineligible leader or member, invitation
  captions, and party chat in the local client.

### Party preview and field UI follow-up, 2026-12-09

- **B02#09, confirmed and corrected.** Keep the caster ID in the local
  copy of the party-skill packet. Packet handling already used
  `AttackerID`, so the scene ID did not redirect the effect. Reject
  nonpositive tiles before tracing. Use the shared attribute lookup for
  both valid tiles after line-of-sight and range checks. Preserve the
  existing restriction on casting into an area with attribute `0x40`.
- **B02#10, whisper and fireworks corrected.** Count the full whisper
  prefix once against the first row and keep character pairs intact.
  IDs 8706 through 8805 map to 100 firework cells. ID 8806 was consumed
  by the dispatcher, but the existing index guard prevented an array
  access. Creation, dispatch, and update now use the array size.
- **B02#10, affect tooltip corrected.** Format the captured duration
  with a bounded buffer. The sole caller already checked the player and
  affect slot. The encoded duration cannot yield a zero prefix. Compute
  seconds without signed overflow and skip blink arithmetic for long
  effects. Keep existing duration codes and localized templates.
- **B02#10, Cargo cleanup.** Remove the obsolete second-panel branch
  from the money button. No active layout binds that panel. The
  reported prompt closure was unreachable. Cargo and trade retain
  their original actions and precedence.
- **STATICALLY VERIFIED.** The lot is `MODERNIZACAO_COMPATIVEL`. Existing
  packet layouts, localization resource IDs, and server authority apply.
  [Whisper contract](client/port-748.md#field-shortcuts-and-chat-submission)
- **AUTOMATED TESTED.** The previous whisper code failed the row width
  check. The final production-excerpt probe passed 79,006 checks with
  undefined-behavior checks enabled. It used EN and PT format fixtures.
  ArchitectureTests passed 3,196,049 checks and SocketReceiveTests
  passed 295. Eight focused Go game and wire tests passed. Release x86
  compiled and matched the local install.
- **CLIENT-TESTED pending.** Check party casting and blocked paths,
  whisper rendering, short and encoded affect durations, first and
  last firework cells, and the Cargo and trade gold prompts.

### Combat shortcuts, secondary targets, and experience, 2026-12-09

- **B04a#03, confirmed and corrected.** Magic C.C. now uses the same
  belt slot check and byte decoder as `AutoSkillUse`. The old
  conversion could wrap reserved bytes into valid skill IDs before
  the target scan. Extended valid skill IDs still decode directly.
  [Combat scheduling](client/combat-control.md#compatibility-adjustments)
- **B04a#06, unreachable branch removed.** The outer test already
  established the inner guild mismatch. Keep the same exit for that
  state. The current client only initializes `g_bCastleWar` to zero.
  The cannon state uses the separate `g_bCastleWar2` flag. The saved
  native evidence describes movement attack; it does not establish the
  proposed click-attack rule. A future client Castle War state needs
  its own contract before the dormant filters can change.
  [Native movement record](../.agents/research/client748/flows/gameplay/source-todo-native-review.md)
  [Server summon admission](../SOURCE/SERVER/internal/game/gameplay_space.go#L272)
- **B04a#07, active part corrected.** The click and movement paths
  could predict a secondary player hit in a safe cell or on a party
  member. Require both players in PK cells and skip party members.
  The alleged inverted Castle War zone branch has no active flag
  producer. The server selects the actual secondary target and applies
  its own party, cell, gameplay-space, and line-of-sight rules.
  [Prediction contract](client/port-748.md#local-physical-attack-prediction)
  [Server target selection](../SOURCE/SERVER/internal/game/handlers.go#L2612)
- **B04a#08, confirmed and corrected.** Show EXP gain only when EXP
  increases. An update that only changes CP still updates score and
  displays any CP loss.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Existing target,
  attack packet, localization, and server contracts apply.
- **AUTOMATED TESTED.** The production-excerpt comparison covered
  65,581 cases. It reproduced 2,040 shortcut mismatches, ten secondary
  target mismatches, and one EXP mismatch on the baseline. All passed
  after correction. The 24 summon cases matched both versions.
  ArchitectureTests passed 3,196,053 checks, SocketReceiveTests passed
  295, and nine focused Go combat tests passed. Release x86 matched the
  local install.
- **CLIENT-TESTED pending.** Verify Magic C.C. with populated and empty
  slots. Compare Iron Spear previews against a party member, a player in
  a safe cell, and a valid target. Check that a CP-only update omits
  `Exp +0`.

### Attack recovery and effect placement, 2026-12-09

- **B04a#10, proposed fix rejected.** The Portuguese 7.48 executable
  uses the same local-target test and requires both `> 55` and `> 63`
  otherwise. Remove the redundant comparison. The client and server
  retain recovery, hit processing, request layout, and visibility rules.
  [Native selector](../.agents/research/client748/flows/transport/missing-entity-request.md#attack-recovery-selector-2026-12-09)
- **B04a#11, confirmed and corrected.** The magic critical caption
  lasts 2,100 ms for the first value and 3,100 ms for the second.
  Use the attack's critical flag to calculate the duration.
- **B04a#12–13, confirmed and corrected.** Write the existing
  Kefra midpoint into the target's pending effect. The displacement
  gate uses elapsed time across server tick wrap and short backward
  resync. Route acceptance still precedes the local movement update.
- **B04a#14, confirmed and corrected.** The native spark fallback
  reads the last resolved target position from the same packet.
  Retain that state across slots. Skip effects if the scene has no
  effect container. [Native spark branch](../.agents/research/client748/flows/combat/skill-visual-dispatch.md#kefra-spark-destination-lifetime-2026-12-09)
- **B04a#15, confirmed and corrected.** Give each resolved target
  its own Judgement center and four Freeze Blade offsets. Keep the
  existing vertical offsets and arrow path.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The client changes
  visual timing, placement, and an elapsed-time gate. Packet sizes,
  resources, and server damage authority remain the same.
  [Client contract](client/port-748.md#targeted-attack-effect-placement)
- **AUTOMATED TESTED.** The isolated production-excerpt comparison
  passed 806 checks. It reproduced 133 failures across the five
  corrected findings and matched recovery in both runs. Release x86,
  3,196,059 architecture checks, 295 socket checks, both WARP gates,
  and seven focused Go tests passed. The local install matched Release.
- **CLIENT-TESTED pending.** Compare critical numbers across attackers.
  Observe the Kefra impact and displacement with a local fixture.
  Use a packet fixture with resolved and absent slots for fallback
  sparks and two resolved targets for skill 114.

### Combat scene ownership and air-travel landing, 2026-12-09

- **B04a#16, reported field leak rejected.** The base scene constructor
  allocates and attaches the effect and floating-text containers before
  packet dispatch. The dispatcher requires the current scene. Scene
  rotation retires the old scene and tree teardown releases its children.
  The catalog's null-container path has no producer in this field flow.
- **B04a#17, cleanup applied.** Remove three impossible negative checks
  on unsigned HP, an obsolete caption block, and unused effect locals.
  The HP helpers still saturate at zero. Skill 111 reads its zero direction
  when initializing the Freeze Blade effect. Keep that initialization.
- **B04a#18, confirmed and corrected.** Clamp the scaled landing step to
  the local terrain height. Cover raised, level, and negative terrain.
  Keep the existing landing and completion timing.
- **B04a#19, cleanup applied in part.** Name each reachable flight phase.
  Remove the entry with no writer, the unused landing difference, and the
  dead list counter. The Quest panel binds and selects all four subject
  lists. Keep their resource loads.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Preserve the five
  route definitions, `0xAD9` modes and layout, and server destination
  authority. Death and external teleport still cancel a pending arrival.
  [Client contract](client/port-748.md#air-travel-landing)
- **AUTOMATED TESTED.** The 630-case landing comparison reproduced 200
  failures in the previous calculation and zero in the corrected one.
  ArchitectureTests passed 3,196,062 checks. SocketReceiveTests passed
  295 checks. Release x86, both WARP gates, and eight focused Go tests
  passed. The local install matched the Release executable.
- **CLIENT-TESTED pending.** Watch a full flight on the installed client.
  Check the last descent, terrain contact, and return to ground controls.

### Skill movement and explicit secondary targets, 2026-12-09

- **B04a#20, confirmed and corrected.** Walking or running skips manual
  area dispatch. Targeted casts keep the pickup fallback. The automatic cast
  entry also rejects walking and running. Its existing scan gate remains.
- **B04a#21, confirmed in part and corrected.** The native PK gate also
  blocks the later war comparisons. Share the explicit second-target scan.
  Add the existing city-war enemy snapshot as the only PK-off exception.
  Retain the party and PK cell exclusions. The active client has no writer
  that enables the old castle-war flag. Go still validates both targets.
- **B04a#22, cleanup applied.** Assign primary-target coordinates to the
  variables that the automatic area geometry and request read. Both active
  callers supply the selected target position, so the catalog did not
  demonstrate a visible coordinate mismatch in the current flow.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Preserve request
  sizes, wire modes, resources, and server authority.
  [Client contract](client/port-748.md#skill-movement-and-explicit-secondary-targets)
  [Native evidence](../.agents/research/client748/flows/combat/skill-motion-and-secondary-targets.md)
- **AUTOMATED TESTED.** Release x86 and 3,196,068 architecture checks
  passed. SocketReceiveTests passed 295 checks. The four focused Go tests
  covered the battle announcement, secondary admission with PK off, and
  rejected candidates. The local install matched the Release executable.
- **CLIENT-TESTED pending.** Try an area skill while walking and running,
  then cast from a stop. Exercise the announced enemy as a second target
  in a city battle with PK off. Verify that party and safe cells still block it.

### Skill shortcuts, swing effects, and cast results, 2026-12-09

- **B04a#23, confirmed in part and corrected.** Check the actor, object
  manager, and cursor before replacing a shortcut. The server rejects high
  shortcut IDs for playable classes. Unsigned class subtraction would turn
  128 and 133 into valid class-3 shortcuts 92 and 97. Keep the current encoding.
  [Shortcut wire contract](../.agents/research/client748/flows/transport/short-skill-snapshot-contract.md)
- **B04a#24, confirmed and corrected.** Preserve the full attack skill ID
  in the swing table lookup. Local weapon previews emit IDs 151 to 153.
  The selector still uses the default for physical attacks and invalid IDs.
- **B04a#25, confirmed and corrected.** Automatic Heal reports failure if
  range, line of sight, or the cell attribute blocks it. The automatic scan
  can pass over that target. A queued cast still advances its cooldown.
- **B04a#26, confirmed in part and corrected.** Check elapsed time before
  plotting an Illusion Move route. The one-second boundary stays strict.
  The castle-war branch comparison differs from the physical attack path.
  Its flag has no enabling writer in the active client. Keep that predicate.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Packet layouts,
  learned skill values, and texture IDs keep their existing meanings.
  [Client contract](client/port-748.md#skill-shortcut-swing-and-cast-checks)
- **AUTOMATED TESTED.** Four source checks failed against the baseline.
  Release x86 and 3,196,072 architecture checks passed. SocketReceiveTests passed
  295 checks. Both WARP gates and 13 swing-selector cases passed.
  Focused Go tests passed for the shortcut filter and wire snapshot.
- **CLIENT-TESTED pending.** Install the build after the open client exits.
  Check the swing on a weapon that emits a local
  preview ID above 127. Check that automatic Heal skips a blocked target
  and still casts on an eligible target.

### Ranges of portal, shortcut, and camera controls, 2026-12-09

- **B04a#27 and B03#17, confirmed and corrected.** Remove the unbound second
  class-skill grid and commented costume restrictions. Keep the bound class
  and special skill grids. Remove the discarded item-type query and local.
  F11 scans one 9×7 Carry grid. It checks each item's payload before use.
- **B04a#28, confirmed cleanup.** Remove the empty skill method, unused
  values, pure distance call, and unreachable war-guild check.
- **B04a#30, confirmed and corrected.** The loader empties the list before
  populating it. Load the selected ten-row portal page once. Keep message
  rows 310 through 315 and the existing title fallback.
- **B04a#31, confirmed in part and corrected.** Sky visibility checks allow
  a missing scene sky. All preset branches set the button state to zero.
  Replace the unused state member with that value.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Preserve skill slots,
  portal row IDs, preset values, and F11 item snapshot and packet fields.
  [Native skill binding](../.agents/research/client748/flows/ui/skill-belt-page-selection.md)
  [Portal contract](client/port-748.md#portal-selection-and-item-panels)
- **AUTOMATED TESTED.** Four source checks failed on the baseline. Release
  x86, 3,196,076 architecture checks, 295 socket checks, and both WARP gates
  passed. The game was open during validation. Installation is pending.
- **CLIENT-TESTED pending.** Open a portal page and switch camera presets
  on the installed build. Use F11 with two eligible items in Carry.

### B04b#12. Legacy event state and active instance counts

- **Partial, corrected.** Remove the unbound event panel and its write-only
  state. Remove the empty local quest text and its teleport callback. Keep
  the quest start counter's `0 / max` display using the packet value.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Both event notice
  envelopes still reach the field and are consumed. No Go producer uses
  `0x7B1`, `0x19C`, `0x1C2`, `0x3BB`, `0x3CF`, or `0x3D0`. Keep the five
  compatibility handlers that still change UI state. Keep the active timer,
  objective counter, timed question, and quiz routes.
  [Protocol](protocol/opcode-compatibility-matrix.md#legacy-event-notices-and-counters-2026-12-09)
  [Counter evidence](../.agents/research/client748/flows/ui/instance-runtime-counter-controls.md)
- **AUTOMATED TESTED.** The baseline failed the three new event checks.
  ArchitectureTests, Release x86, both WARP gates, the wire suite, and the
  focused game suite passed after the change.
- **CLIENT-TESTED pending.** Confirm the quest countdown and the instance
  objective count during arrival, expiry, and departure. Answer a live quiz.

### B04b#14. Field packet and UI owners

- **Partial, corrected.** Cargo money requires a live local owner. Release
  incomplete swap visuals before the confirmed model update. Rebuild the
  missing icon from the model. A quit acknowledgment belongs to the field
  and can close only an existing application window with a pending quit.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Guard the relevant
  event, shop, and transfer ingress. Preserve packet sizes, identity and
  generation checks, and the transfer state machine. Private transfer
  helpers run under their existing socket and scene owners.
  [Cargo and swap](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp)
  [Session confirmations](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSessionPackets.cpp)
- **AUTOMATED TESTED.** The baseline failed the swap and quit checks. Source
  comparison confirmed that all three cargo guards were absent. The compiled
  handler probe passed 15 cases. ArchitectureTests and Release x86 passed.
- **CLIENT-TESTED pending.** Verify deposit, withdrawal, visual swap, channel
  transfer, and quit in the local game.

### B04b#15. Trade and shop duplicate state

- **Partial, corrected.** Share the equipment lock for Trade and AutoTrade.
  Remove the repeated skill-panel hide and the unused shop and coupon flags.
  Format pickup gold once for all three displays. Remove the repeated castle
  assignment and six unused includes.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Keep the merchant packet
  route and its grid guard. The sound manager still needs `DirShow.h`. Item
  3442 has catalog type 19. Its instance effects can select other types, so
  the premium firework keeps its destination and sound handling.
  [Trade](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneTrade.cpp)
  [Pickup](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp)
  [Item effect rules](../SOURCE/CLIENT/TMProject748/internal/core/NativeItemVolatile.h)
- **AUTOMATED TESTED.** The architecture suite checked the trade lock,
  merchant guards, and firework item types 19, 15, and 13. The receive suite
  passed 295 checks. Release x86, both WARP gates, and the focused Go tests
  for trade, pickup, and fireworks passed. The architecture suite passed
  3,202,316 checks for this lot.
- **CLIENT-TESTED pending.** Open and close Trade and AutoTrade with a Carry
  item selected. Check equipment locks, a merchant list, and picked-up gold.

### B03#19. Unused HUD bindings

- **Confirmed, corrected.** Remove unused HUD and Help aliases. Hide and
  disable controls 318 and 319 during initialization. Remove their later
  selection branches because both saved pointers were always null.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. All score refreshes call
  the same score and learned-skill projectors. The Help lists and quest close
  control still use their resource IDs.
  [Score and field initialization](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp)
- **AUTOMATED TESTED.** The architecture suite checked the active score
  projection, Help bindings, and combat-mode controls.
- **CLIENT-TESTED pending.** Compare the compact HUD and character score after
  changing equipment. Open Help, close the quest, and cycle combat modes.

### B07a#11. Obsolete casting warning policy

- **Confirmed, corrected.** Remove the unused warning helper. Use the named
  movement values in the active C.C. branches. Preserve the live warning
  intervals and stored values.
  [C.C. modes](../SOURCE/CLIENT/TMProject748/internal/application/CCModePolicy.h)
  [Live warning policy](../SOURCE/CLIENT/TMProject748/internal/app/scenes/FieldActionPolicy.h)
- **AUTOMATED TESTED.** The live warning policy passed first-warning,
  repeat-interval, and timer-wrap checks.

### B07a#12. Unreachable whisper truncation

- **Confirmed, corrected.** The whisper guard accepts names of one through
  fifteen bytes. Remove the truncation step for names of sixteen bytes or
  more. Preserve relocation, packet preparation, and history order.
  [Whisper policy](../SOURCE/CLIENT/TMProject748/internal/application/FieldChatSubmitPolicy.h)
- **AUTOMATED TESTED.** Name boundaries and guard order passed.

### B07a#13. Unused mount projection and packet wrapper

- **Confirmed, corrected.** Remove the unused mount multiplier and the
  uncalled packet dispatch wrapper. Test the live damage projection and
  packet gate. Preserve borrowed-view delivery in the receive pipeline.
  [Damage preview](../SOURCE/CLIENT/TMProject748/internal/application/SkillDamagePreview.h)
  [Receive dispatch](../SOURCE/CLIENT/TMProject748/internal/wire/ReceivedPacketDispatch.h)
- **AUTOMATED TESTED.** Damage rounding, healing, overflow, and complete,
  incomplete, and null packet views passed.

### B07a#10. Unused scene helpers

- **Confirmed, corrected.** Remove the uncalled HTTPS helper and the scene
  span counter. Test the production clipping rule for range, phase, and
  offscreen spans.
  [Scene policy](../SOURCE/CLIENT/TMProject748/internal/application/SceneSafetyPolicy.h)
- **AUTOMATED TESTED.** Clipping bounds, offscreen spans, and phase passed.

### B05#19. Unused Basedef startup and mutation paths

- **Confirmed, corrected.** Remove the unused numeric language index,
  subeffect table, TOTO count, text filters, and system-key stubs. Remove
  the uncalled local item-amount and effect writers. Pass only the inputs
  used by `BASE_UpdateItem2` at its four callers.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The `EN` and `PT`
  preference and text fallback remain active. Startup still attempts the
  server list, skill table, and item catalog in order. Character-name
  validation and chat packet construction still use the same text. Gate
  state stays in the actor update, and the collision mask uses the same height.
  [Basedef contracts](basedef-documentation.md#observed-source-gaps)
  [Chat](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp)
  [Gate update](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp)
- **AUTOMATED TESTED.** The before-and-after probe matched the three load
  calls and their combined status for 125 cases. ArchitectureTests covered
  server-list precedence, invalid data, locale fallback, chat order, and
  ground-item collision. SocketReceiveTests passed 295 checks. Release x86
  and the focused Go wire and game tests passed.
- **CLIENT-TESTED pending.** Start in EN and PT. Send chat and a whisper,
  then check an open and a closed gate in the field.

### B05#20. Redundant item color calculations

- **Confirmed, corrected.** Read the item position once. Remove the repeated
  effect branch and the checks already resolved by an earlier branch.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. After remapping effects
  45 and 46, all 49 effect IDs are distinct. Preserve scan order, thresholds,
  and the color of the highest eligible tier.
  [Item color](../SOURCE/CLIENT/TMProject748/internal/core/BasedefAppearance.cpp)
- **AUTOMATED TESTED.** The before-and-after probe compared 12,730,368 option
  inputs and 100,001 item inputs. Outputs matched for all inputs. Both WARP
  suites passed, including inventory and ground-item rendering.
- **CLIENT-TESTED pending.** Compare tooltips and ground labels for items
  with effects below, at, and above a color threshold.

### B05#17. Unused color macros and trade limit

- **Confirmed, corrected.** Remove 48 unused macros and the unused
  `MAX_TRADE`. Declare the seven colors used by the client as constants
  with their original ARGB values.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The active trade sizes
  use separate limits. The retained colors keep their existing names and values.
  [Client limits](../SOURCE/CLIENT/TMProject748/internal/core/BasedefLimits.h)
- **AUTOMATED TESTED.** ArchitectureTests and both WARP suites passed.

### B05#18. Unused tables and duplicated declarations

- **Confirmed, corrected.** Remove the unused item grid and mount HP tables.
  Give the other eight tables shared definitions across translation units.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The active Carry
  footprint and mount health policy retain their own data. Comparison with
  the baseline found the same eight table dimensions and initializers.
  [Client tables](../SOURCE/CLIENT/TMProject748/internal/core/BasedefTables.h)
- **AUTOMATED TESTED.** ArchitectureTests checked Celestial level thresholds,
  mount HP, and ground-item mask behavior.

### B05#21. Unused structures and Basedef includes

- **Confirmed, corrected.** Remove the retired text-filter structures,
  unused `stIDDis`, and headers with no consumers in the Basedef units.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Preserve the server-list
  reader in its owning unit and the item queries and geometry APIs.
  [Client structures](../SOURCE/CLIENT/TMProject748/internal/core/Structures.h)
  [Server-list loader](../SOURCE/CLIENT/TMProject748/internal/core/Basedef.cpp)
- **AUTOMATED TESTED.** ArchitectureTests passed 3,202,316 checks and its
  type and wire layout assertions.

### B06#20. Unused IME and camera state

- **Confirmed, corrected.** Remove the unused IME status method and buffers,
  the unread IME window title, and the duplicate camera checks. Keep the
  composition result buffer, the IME context lifecycle, and DirectInput release.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The camera still consumes
  each valid sample once. The minimum distance retains 1.2 for the ordinary
  case and 2.5 for the applicable mounted case. The active alphanumeric
  conversion acquires and releases the same context.
  [Input translator](../SOURCE/CLIENT/TMProject748/internal/core/EventTranslator.cpp)
- **AUTOMATED TESTED.** Before-and-after comparisons matched all 512 camera
  cases, including missing owners and consumed samples. ArchitectureTests
  covered the context lifecycle and active IME calls. Both WARP gates passed.
- **CLIENT-TESTED pending.** Compose text, change focus, and verify zoom and
  middle-button rotation on foot and while mounted.

### B06#21. Object manager effect count and unused state

- **Confirmed, corrected.** Rename `EffectFrameMove` to `CountActiveEffects`.
  Remove the unused total and the uncalled finalizer. Remove unused fields and
  the visual-control flag that always enabled rendering.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The FPS overlay retains
  the active count. Both existing callers keep their scene and visibility
  checks. Control rendering retains the active scene and container guards.
  [Object manager](../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp)
  [FPS overlay](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp)
- **AUTOMATED TESTED.** Before-and-after results matched for 294,912 counts
  across null roots, subtrees, and deleted nodes. The scene ownership checks
  and both WARP gates passed.
- **CLIENT-TESTED pending.** Show the FPS overlay while adding and removing
  effects. Change scenes and check the count and control display.

### B06#22. Unused globals and shared client tables

- **Partial, corrected.** Remove unread globals, the unopened packet dump,
  and the retired PK flag writer. Retain the live clock adjustment and packet
  dispatch. Share the item effect positions, portal table, and hand bone table.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The `_min` literal still
  sets mesh cache durations. The camera, trees, event UI, and guild labels
  still read their flags. The three shared tables retain their entries and
  the portal names still reference the message table.
  [Client globals](../SOURCE/CLIENT/TMProject748/internal/core/TMGlobal.h)
  [Packet dispatch](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp)
- **AUTOMATED TESTED.** ArchitectureTests covered the portal table, mesh
  presentation, and log lifecycle. SocketReceiveTests passed 295 checks.

### B06#23. Frame assignment, locale path, and header cleanup

- **Partial, corrected.** Remove the overwritten matrix assignment. Normalize
  the locale path once. Remove two unused resource defines, the unused I/O
  stream include, and the global chrono literal import.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The path allowlist still
  uses `<iterator>` for its array bounds. The accelerator table uses the
  compiled resource IDs. The product still resolves PT, then EN, then the
  original asset path.
  [Frame projection](../SOURCE/CLIENT/TMProject748/internal/core/CFrame.cpp)
  [Locale resolver](../SOURCE/CLIENT/TMProject748/internal/core/ClientLanguage.h)
- **AUTOMATED TESTED.** ArchitectureTests covered locale selection and fallback.
  Release x86, native launcher language tests, and both WARP gates passed.
  The compiled accelerator, application icon, menu, and dialog resources
  matched the previous executable byte for byte.

### B10#18. Helpers used only by tests

- **Confirmed, corrected.** Remove the unused click wrapper and generic table
  reader. Test the live respawn policy. Keep the existing mount health tests
  that call the production contract.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The field still offers
  the respawn prompt for the existing click and timer paths.
  [Respawn policy](../SOURCE/CLIENT/TMProject748/internal/game/entities/DeathMotionPolicy.h)
  [Mount health](../SOURCE/CLIENT/TMProject748/internal/application/MountHealthContract.h)
- **AUTOMATED TESTED.** ArchitectureTests passed 3,202,314 checks, including
  the held-action, dead-player, town, and mount health checks.

### B10#17. Unreachable projectile branches and unused entity calculations

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The critical flag is
  constant for the projectile. Both critical billboards use the same final
  color and scale velocity. Projectile direction still feeds the impact effects.
  Remove unused calculations from item, gate, and object queries.
  [Projectile source](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp)
- **AUTOMATED TESTED.** The before and after impact outputs matched across
  120 cases. The cases cover critical hits, colors, avatar state, and hit targets.

### B09#25. Unused combat queries and repeated guards

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Remove a read-only
  attacker lookup with no effect body, an unused item lookup, and redundant
  guards. Keep the first shadow guard and the separate automatic attack guard.
  [Combat source](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp)

### B09#26. Unused values in actor effects

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The only caller of the
  dark-night effect requires class 25. Allocate each storm billboard once.
  Keep both random draws whose results are discarded. Each advances the generator.
  [Actor effects](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp)
- **AUTOMATED TESTED.** The before and after outputs matched at the timing
  boundary and for mounted and unmounted storm effects. The draw count matched.

### B09#27. Unused route calculations and active demo routes

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Remove two unused
  calculations and a commented log. Keep demo routes because `ObjectManager`
  creates the demo scene. Keep both clock readings. `GetServerTime` samples
  time on every call and updates timer state. The readings serve separate gates.
  [Route logic](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMovement.cpp)
  [Clock](../SOURCE/CLIENT/TMProject748/internal/platform/windows/TimerManager.cpp)
- **Current state, 2026-12-10.** The later scene retirement removed the
  demo-only route conditions. The clock observations still apply.
  [Demo scene retirement](#b0109-the-demo-scene-has-no-transition)

### B09#28. Unreachable packet control flow and score update order

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Remove unreachable
  `break` statements and redundant guards. Use the declared Action2 opcode.
  The quest-end flag is already absent. `UpdateScore` can write `CurrentScore`
  between the packet copies. Keep the existing score update order.
  [Packet handlers](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp)
  [Score update](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp)
- **AUTOMATED TESTED.** Packet dispatch cases and return targets matched.
  SocketReceiveTests passed all 295 checks.

### B09#29. Unsigned actor IDs and label dimensions

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Simplify unsigned
  comparisons while keeping the existing thresholds. Keep the active demo path.
  Use integer calculations for the bounded chat widths.
  [Label source](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp)
- **Current state, 2026-12-10.** The later scene retirement removed the
  demo-only label condition. The existing ID thresholds and bounded chat
  width calculation remain.
  [Demo scene retirement](#b0109-the-demo-scene-has-no-transition)
- **AUTOMATED TESTED.** The before and after widths and heights matched for
  194 chat inputs, including the 40-to-41 character boundary and deleted actors.

The Release x86 build, 3,202,314 architecture checks, and both WARP gates
passed for B10#17 and B09#25–29. In-game acceptance remains pending.

### B10#15. Entity methods without callers

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Remove the channel war
  stub, object serializer, and leaf animation setters for fish and butterflies.
  The active scene builds these entities without calling those methods.
  [Entity source](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp)
- **AUTOMATED TESTED.** The architecture suite checks `RegisterMask` directly.
  Its bounds assertions no longer depend on the deleted serializer.
  [Mask regression](../SOURCE/CLIENT/TMProject748/tests/SceneDisconnectContractTests.cpp)

### B10#16. Unread entity fields and the cannon fire flag

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Remove unread fields from
  ship, item, and fish. The item counter is already absent. The cannon's
  automatic flag stayed zero. Keep the scene-triggered shot and recoil.
  [Cannon source](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMCannon.cpp)
- **AUTOMATED TESTED.** The before and after cannon outputs matched in 504 cases.
  The cases cover shot flags, castle state, recoil boundaries, and clock wrap.

### B11#19. Unused socket, clock, math, and path code

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Remove unreachable socket
  code and unread header locals. Keep framing and the rolling key path.
  Remove unused clock storage, math helpers, and path constants. The active
  timer and rendering math retain their calculations.
  [Socket source](../SOURCE/CLIENT/TMProject748/internal/platform/windows/CPSock.cpp)
  [Timer source](../SOURCE/CLIENT/TMProject748/internal/platform/windows/TimerManager.cpp)
- **AUTOMATED TESTED.** The rebuilt SocketReceiveTests passed 295 checks.
  Both WARP gates passed.

### B11#17. Unused DirectShow methods and state

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Remove 16 manager methods
  and six channel methods with no live callers. Remove the write-only castle
  track index and unused ASF window field. Keep the active track reset.
  The before and after bodies of 11 live graph and playback methods matched.
  [DirectShow source](../SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp)
- **CLIENT-TESTED pending.** Check track changes, looping, and volume in game.

### B11#18. Unused audio paths and WAV reader lifecycle

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Remove the uninstantiated
  streaming class and unused audio methods. The only WAV open caller reads
  files. Keep its fallback to embedded `WAVE` and `WAV` resources.
  [DirectSound source](../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp)
- **AUTOMATED TESTED.** The extracted production reader ran 59 Windows MMIO
  checks before and after the cleanup. PCM, extended formats, both resource
  types, end of file, reset, repeated close, and failure recovery passed.
- **CLIENT-TESTED pending.** Listen for gameplay sound effects in game.

### Distant field terrain and monster wake range, 2026-12-09

- **Confirmed in part and corrected.** The screenshot shows a sharp edge
  beyond the terrain. The client has separate limits for tile drawing and
  neighbor preload. Extended zoom increases both. Derived links skip two
  reachable neighbors whose terrain files lack object data.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The Go server wakes
  ordinary mobs within 20 cells in the same gameplay space. It already
  publishes actors to radius 32 on each axis. Shared wire, acquisition,
  attack, leash, scripted protection, and donation rules retain their limits.
  [Field terrain](client/port-748.md#terrain-coverage-at-extended-zoom-2026-12-09)
  [World operations](server/operations.md#systems)
- **AUTOMATED TESTED.** The public movement case failed at 20 tiles before
  the change. The private room case checks wake at 20, target selection
  at 16, and exclusion of nonmembers. Release x86, 3,201,839 architecture
  checks, both WARP gates, the Go suite, and the server build passed.
- **CLIENT-TESTED pending.** Repeat the reported view at maximum zoom.
  Walk toward each sector edge, pan across the seam, and check the terrain
  and scenery. Observe patrol at 20 tiles and sleep at 21 in the same space.

The December 10 QA screenshot still shows an abrupt distant edge outdoors.
Extend fog, the terrain window and sector preload together. Recheck the Armia
plaza at the same camera angle, in clear weather and rain, and pan across a
sector boundary. [Outdoor draw distance](client/port-748.md#outdoor-draw-distance-2026-12-10)

**AUTOMATED TESTED.** Release x86, the terrain bounds checks and all three
Direct3D 11 WARP suites passed. The owner camera angle remains a game check.

The owner reproduced the edge in Armia after the distance increase. The outdoor
sky dome wrote depth at its physical radius, masking distant terrain. The DX11
sky now tests depth at the far plane without writing it. The WARP test reproduced
the occlusion before the fix and passed with sky before and after distant
terrain. In-game comparison at the reported camera position remains pending.
[Outdoor draw distance](client/port-748.md#outdoor-draw-distance-2026-12-10)

The later Armia captures confirm the scenery fix and show heavy fog behind
the plaza. Move the ordinary outdoor fog band farther out. Extend the far
clip, terrain radius, and sector prefetch in the same change.
Release x86 and all three WARP suites passed. The frame fixture makes a mesh
visible at depth 82, where the previous outdoor fog hid it.
[Current outdoor distances](client/port-748.md#outdoor-draw-distance-2026-12-10)

### Field scenery disappears when the camera turns, 2026-12-10

- **Confirmed and corrected locally.** Screenshots show missing walls,
  fountain, and statues while the terrain and nearby actors stay visible.
  The camera could exclude the entire cell when its first object returned
  without drawing. The static-object bounds also ignored mesh rotation and scale.
- **STATICALLY VERIFIED.** The Armia sector contains wall meshes 1516 and
  1518 and the fountain mesh 1520 in cell (66, 65). Field scenery now uses
  its DX11 draw transform for visibility. Each object draws independently.
  [Client contract](client/port-748.md#field-scenery-visibility-2026-12-10)
- **AUTOMATED TESTED.** Release x86 and all three DX11 WARP suites passed.
  The frame test covers an excluded cell, a failed first draw, and rotated
  scaled geometry that still intersects the view. ArchitectureTests passed
  3,202,830 checks.
  [Frame regression](../SOURCE/CLIENT/TMProject748/tests/D3D11FrameRendererTests.cpp)
- **CLIENT-TESTED.** The owner confirmed the scenery correction in Armia
  with eight captures at different camera angles. The new draw distance
  still needs a game check at the same position in clear weather and rain.

### Followers after the Gravedigger teleport, 2026-12-09

- **Confirmed and corrected locally.** The quest moves the player from the
  Gravedigger near `(2375, 2104)` to `(2398, 2105)`. The old server sent a walk
  to observers who could see both positions. The client could reject that
  route until a later position update. Instance entry also left the hatchling
  at its old coordinates after the player's position changed.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Publish each active
  follower at the destination with its existing ID and state. Reuse scene
  removal and creation packets. Respect runtime membership and queue limits.
  The mounted character updates the adult mount's position with the rider.
  [Follower contract](server/operations.md#followers-during-teleport)
  [Relocation](../SOURCE/SERVER/internal/game/skill_summons.go)
- **AUTOMATED TESTED.** The two reproductions failed before the fix. After
  the fix, the Gravedigger entry delivers destination snapshots to the owner and
  arrival viewers. The instance entry moves the hatchling and removes it from
  the public view during the same transition. The full Go suite, focused race
  checks, `go vet`, and the server build passed.
  [Regression tests](../SOURCE/SERVER/internal/game/skill_summons_test.go)
- **Persistence recheck, 2026-12-10.** The Gravedigger test also covers the
  critical write path with a test store. Each case covers a BM summon with
  either an equipped adult mount or a hatchling. The rider and followers
  stay at the source until acknowledgement. A rejected write preserves the
  scene and ticket. On success, the destination observer receives the rider
  and mount in one snapshot. The owner and observer receive the warp before
  follower creation. Followers keep their IDs and HP.
- **Local verification, 2026-12-10.** Twelve focused tests passed, including
  all six Gravedigger cases. The candidate hash matched the audit plan. The
  local listeners on ports 8281 and 8282 still used the earlier visual QA build.
- **CLIENT-TESTED pending.** Enter and leave the quest with a BM summon and a
  hatchling. Repeat while riding an adult mount. Check the first visible
  frame after the teleport and the view of another character.

### Hatchling during city recall, 2026-12-09

- **Confirmed and corrected locally.** Synchronous city recall sent only the
  rider's position. Publish the rider and followers through the shared warp
  path after applying the city position and removing the old membership.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The acknowledged recall
  and instance entry already use the shared path. The adult mount moves with
  the rider's position in the client.
  [Follower contract](server/operations.md#followers-during-teleport)
- **AUTOMATED TESTED.** The hatchling stayed in the old runtime before the
  fix. The test now checks its identity, HP, city position, and visibility
  for the owner and both viewers. The destination snapshot follows the rider
  warp. The focused race suite passed three runs. The full Go suite,
  `go vet`, and server build passed.
  [Recall regression](../SOURCE/SERVER/internal/game/skill_summons_test.go)
- **CLIENT-TESTED pending.** Recall to town with a hatchling. Repeat while
  riding an adult mount. Check the arrival in both clients.

### Follower publication during a warp, 2026-12-09

- **Confirmed and corrected locally.** A scene refresh could create a distant
  follower at its old position before the owner warp. Uxmal also sent two
  warps to the same rider during first-room entry.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Skip follower creation at
  the old positions during teleport refresh. Publish the follower in the
  destination after the rider warp. Keep Thorn Wall at its cast position.
  [Follower contract](server/operations.md#followers-during-teleport)
- **AUTOMATED TESTED.** Both regressions failed before the fix and passed after
  it. Recall tests check that the same hatchling keeps its HP and moves only
  after acknowledgement. Other cases cover Gravedigger entry and room members.
  The Go suite, focused race checks, `go vet`, and server build passed.
  [Hatchling regression](../SOURCE/SERVER/internal/game/skill_summons_test.go)
  [Uxmal regression](../SOURCE/SERVER/internal/game/uxmal_test.go)
  [Recall settlement](../SOURCE/SERVER/internal/game/critical_persistence_recall_test.go)
- **CLIENT-TESTED pending.** Enter and leave Gravedigger with a BM summon or
  hatchling. Repeat while riding. Check the first frame on arrival.

### Mounts during Illusion and Player Challenge, 2026-12-09

- **Confirmed and corrected locally.** Illusion left the hatchling at its
  old coordinates. Entering or returning from a challenge could remove it.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Publish Illusion before
  follower snapshots. Carry the same passive hatchling across the arena
  boundary. Apply the existing removal policy to the other summons.
  [Teleport contract](server/operations.md#followers-during-teleport)
- **AUTOMATED TESTED.** Both regressions reproduced before the fix. Tests
  cover blocked Illusion, packet order, the hatchling's ID and HP, removal
  from the public view, and return after the duel. The ordinary warp test
  checks the adult mount in the destination rider snapshot.
  The Go suite, three focused race runs, `go vet`, and server build passed.
  PostgreSQL integration tests that require a configured fixture remain pending.
  [Illusion](../SOURCE/SERVER/internal/game/forced_skill_movement_test.go)
  [Duel](../SOURCE/SERVER/internal/game/protocol_misc_test.go)
  [Ridden mount](../SOURCE/SERVER/internal/game/skill_summons_test.go)
- **CLIENT-TESTED pending.** Check the owner and observer at arrival, then
  repeat on return from the arena.

### Hatchling during the Bless Revival warp, 2026-12-09

- **Confirmed and corrected locally.** Bless Revival sent the party member's
  new position while the hatchling stayed near the death site.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Use the shared warp when
  a valid landing tile exists. Publish the member's position first and place
  the same hatchling beside the member.
  [Follower contract](server/operations.md#followers-during-teleport)
  [Bless Revival](../SOURCE/SERVER/internal/game/affects.go)
- **AUTOMATED TESTED.** The skill test reproduced the stranded hatchling.
  It now checks identity, HP, destination, and packet order for the revived
  member and the caster. The full Go suite, three focused race runs,
  `go vet`, and server build passed. Tests that require an isolated
  PostgreSQL fixture remain pending.
  [Regression test](../SOURCE/SERVER/internal/game/skills_handler_coverage_test.go)
- **CLIENT-TESTED pending.** Use Bless Revival on a party member with a
  hatchling. Check both clients as the member arrives beside the Foema.

### Hatchling visibility during group teleports, 2026-12-09

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. A member
  could receive another member's hatchling before receiving their own warp.
  Send all committed member warps before publishing the followers.
  [Group warp](../SOURCE/SERVER/internal/game/item_instances.go)
  [Follower contract](server/operations.md#followers-during-teleport)
- **AUTOMATED TESTED.** The instance test reproduced the packet ordering
  failure. It now checks both members for one hatchling snapshot after
  their own warp. It also checks the destination runtime and public view.
  Mounted rider, Gravedigger, recall, and Bless Revival regressions passed.
  The Go suite, three focused race runs, `go vet`, and the server build
  passed. Tests that need an isolated PostgreSQL fixture remain pending.
  [Warp regression](../SOURCE/SERVER/internal/game/skill_summons_test.go)
- **CLIENT-TESTED pending.** Teleport two members together with an equipped
  hatchling. Check both views on arrival. Repeat with a ridden adult mount.

### Hatchling during the Explosion Bash warp, 2026-12-09

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. The caster's
  jump left the hatchling behind in PvE and PvP. Use the shared warp after
  validating and applying the landing position.
  [Follower contract](server/operations.md#followers-during-teleport)
  [PvE jump](../SOURCE/SERVER/internal/game/skills.go)
  [PvP jump](../SOURCE/SERVER/internal/game/skill_pvp.go)
- **AUTOMATED TESTED.** Both cases reproduced the failure. The tests now verify
  identity and HP. The caster and an observer receive the destination snapshot
  after the warp. The Go suite, three focused race runs, `go vet`, and the
  server build passed. The isolated PostgreSQL fixture was unavailable.
  [Regression test](../SOURCE/SERVER/internal/game/forced_skill_movement_test.go)
- **CLIENT-TESTED pending.** Use Explosion Bash with a hatchling against a
  monster and a player. Check both views on arrival. Repeat while riding.

### Mounts during group exits, 2026-12-09

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Synchronous
  instance expiry published hatchlings before clearing their room membership.
  Cube, Big Cube, and OX could publish a hatchling before another member's
  warp, or omit its snapshot for that member.
- **STATICALLY VERIFIED.** Use the same warp and follower order for the
  group. Commit the instance exit and distinct landing tiles together.
  Release rejected destinations and keep indeterminate writes contained.
  [Follower contract](server/operations.md#followers-during-teleport)
  [Group publication](../SOURCE/SERVER/internal/game/teleports.go)
  [Instance expiry and Cube](../SOURCE/SERVER/internal/game/item_instances.go)
  [Big Cube](../SOURCE/SERVER/internal/game/big_cube.go)
  [OX](../SOURCE/SERVER/internal/game/ox_runtime.go)
- **AUTOMATED TESTED.** All four paths reproduced the failure before the
  change. The regression checks both clients' destination snapshots, the
  hatchlings' identities and HP, and retry after a rejected exit. The queued
  expiry test checks acknowledgement, rejection, and an unknown outcome.
  The full Go suite, three focused race runs, `go vet`, and the build passed.
  Five focused integration tests passed on isolated PostgreSQL 16.
  [Group exit regression](../SOURCE/SERVER/internal/game/skill_summons_test.go)
  [Queued expiry regression](../SOURCE/SERVER/internal/game/critical_persistence_kill_expiry_test.go)
- **CLIENT-TESTED pending.** Leave the same instance on two clients with
  hatchlings. Check each player's view as both hatchlings arrive.

### Hatchling during the Divine Fury warp, 2026-12-10

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. A successful
  Divine Fury pull moved the player and left its hatchling at the source.
  Publish the displaced player through the shared warp path after validating
  the landing tile. Keep the same follower ID and HP.
  [Follower contract](server/operations.md#followers-during-teleport)
  [PvP pull](../SOURCE/SERVER/internal/game/skill_pvp.go)
- **AUTOMATED TESTED.** The open landing case reproduced the stranded
  hatchling. The regression checks that the target and caster receive its
  destination snapshot after the warp. An occupied landing leaves both
  positions in place and sends neither update. The focused race tests passed
  three runs, including Gravedigger entry, mounted travel, and group exits.
  The full Go suite, server build, and `go vet` passed.
  [Regression test](../SOURCE/SERVER/internal/game/forced_skill_movement_test.go)
- **CLIENT-TESTED pending.** Recheck the Gravedigger warp and the Divine Fury
  pull on the updated local server. Check the hatchling and repeat while mounted.

### Mounts on crowded teleport arrival, 2026-12-10

- **Confirmed, corrected locally.** A crowded destination could fill the
  optional scene queue before the server recreated the hatchling.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Retire stale actors,
  send the rider warp, and publish relocatable followers ahead of destination
  mobs, shops, and ground items. In a group, send all member warps first.
  Runtime membership limits visibility. Keep the control packet reserve.
  [Follower contract](server/operations.md#followers-during-teleport)
  [Warp order](../SOURCE/SERVER/internal/game/teleports.go)
- **AUTOMATED TESTED.** A destination with 120 mobs deferred the hatchling
  before the correction. The regression checks the same ID and HP, the
  removal and destination snapshot, and retry of the remaining scene.
  The full Go suite, three focused race runs, six tests on isolated
  PostgreSQL 16, `go vet`, and the server build passed. The OX group case
  passed 30 repetitions.
  [Crowded-arrival regression](../SOURCE/SERVER/internal/game/scene_test.go)
- **CLIENT-TESTED pending.** Activate the local candidate. Enter and leave
  Gravedigger with BM summons and a hatchling. Repeat while riding an adult
  mount. Check the first visible frame on the owner and observer clients.

### Hatchling arrival among players, 2026-12-10

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Nearby player
  snapshots could fill the scene queue and defer the hatchling after a warp.
- **STATICALLY VERIFIED.** Retire stale players and mobs before the warp.
  Defer incoming player snapshots on the rider's connection until after the
  followers. Preserve the rider warp before follower updates for observers.
  Keep the control reserve and runtime visibility checks.
  [Warp visibility](../SOURCE/SERVER/internal/game/visibility.go)
  [Follower contract](server/operations.md#followers-during-teleport)
- **AUTOMATED TESTED.** A destination with 16 players and 120 mobs deferred
  the hatchling before the correction. The regression checks that its ID and
  HP persist, its old view clears, and both clients receive it after the
  rider warp. All deferred actors then appear. Three focused race runs cover
  the mounted rider, Gravedigger, recall, group exits, Illusion, Bless Revival,
  and combat warps. The full Go suite, six tests on isolated PostgreSQL 16,
  `go vet`, and the server build passed.
  [Crowded scene regression](../SOURCE/SERVER/internal/game/scene_test.go)
- **CLIENT-TESTED pending.** Enter and leave Gravedigger with a hatchling
  and BM summons. Repeat with an adult mount and a second client observing.

### Hatchlings during crowded group arrival, 2026-12-10

- **Confirmed, corrected locally.** Group travelers could fill each other's
  scene queues with player snapshots before the server published a hatchling.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Send all member warps
  before recreating followers. Load newly visible group members afterward on
  each arriving connection. Observers already at the destination keep the
  rider snapshot and warp before follower updates.
  [Follower contract](server/operations.md#followers-during-teleport)
  [Group publication](../SOURCE/SERVER/internal/game/teleports.go)
- **AUTOMATED TESTED.** A warp with 16 travelers reproduced the deferred
  hatchling. The regression checks the same ID, HP, and destination. It checks
  packet order on the rider and observer connections, then retries the scene.
  The full Go suite, three focused race runs, six isolated PostgreSQL 16 tests,
  `go vet`, and the server build passed.
  [Regression](../SOURCE/SERVER/internal/game/scene_test.go)
- **CLIENT-TESTED pending.** Enter and leave Gravedigger with a BM summon and
  hatchling. Repeat while riding an adult mount and during a group teleport.

### Owned followers during teleport scene retry, 2026-12-10

- **Confirmed, corrected locally.** A full optional queue deferred the
  hatchling and BM summon. As slots opened, the scene retry filled them with
  nearby monsters before it could publish the followers.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Prioritize the owner's
  nearby followers during a scene retry. Use existing visibility checks,
  optional queue limits, and control reserve. Apply the same runtime boundary.
  [Scene order](../SOURCE/SERVER/internal/game/visibility.go)
  [Follower contract](server/operations.md#followers-during-teleport)
- **AUTOMATED TESTED.** The regression reproduced the delay with two free
  scene slots after a disjoint warp. Both followers now use those slots.
  The test verifies their destination after the warp, the hatchling's HP,
  and publication of the remaining scene. The full Go suite, three focused
  race runs, `go vet`, and the Windows server build passed.
  [Regression](../SOURCE/SERVER/internal/game/scene_test.go)
- **Acceptance recheck, 2026-12-10.** Nine focused tests passed. They cover
  the mounted rider snapshot, Gravedigger, city recall, private rooms, group
  travel, and scene retry. A local rebuild matched the candidate SHA-256.
  [Mounted rider and Gravedigger](../SOURCE/SERVER/internal/game/skill_summons_test.go)
- **CLIENT-TESTED pending.** Activate the local candidate, then enter and
  leave Gravedigger with a BM summon and hatchling. Repeat while riding.
  Check the arrival on the player's client and on a second client.

### B19#09. Missing source anchors can pass ordering checks

- **Confirmed, partially corrected locally.** Require both source anchors before
  comparing their positions. Apply the shared checks to the inventory
  tint, field entry, actor cleanup, and login contracts.
- The stricter check exposed an obsolete portal assertion. Check snapshot
  validation before queueing. Check that the delayed request avoids a
  local inventory decrement.
  [Ordering helpers](../SOURCE/CLIENT/TMProject748/tests/SourceMethod.h)
  [Field source contracts](../SOURCE/CLIENT/TMProject748/tests/FieldSceneSafetyTests.cpp)

- **Review recheck, 2026-12-10.** `A07-05` still compares two raw search
  results in the character deletion contract. It passes if only the control
  reload anchor goes missing. Require both anchors within the deletion handler.
- **Corrected, 2026-12-10.** Scope `A07-05` to `HandleCharacterDeleted`.
  Require selection reset, control refresh, and model reload in order.
  [Character deletion check](../SOURCE/CLIENT/TMProject748/tests/FieldSceneSafetyTests.cpp#L326)
- **AUTOMATED TESTED.** The intact handler passed, and removal of each
  statement caused the focused check to fail. Release x86 ArchitectureTests
  passed 3,202,827 checks.

### B19#10. The build omits the client I/O probe

- **Confirmed, corrected locally.** Build the existing diagnostic project in
  Debug and Release with warnings as errors. Use each configuration's CRT.
  Run the loopback HTTP and asset cache checks before the crash gate.
- **AUTOMATED TESTED.** Seven cases passed in each Win32 configuration.
  Check the maximum accepted body, oversized and embedded-null responses,
  asynchronous feed acceptance and rejection, and the asset retry at expiry.
  [Test runner](../SOURCE/CLIENT/TMProject748/tests/test_client_io_probe.py)
  [Build gate](build-and-integration.md#client)

### B19#11. Standalone test build settings differ

- **Confirmed, corrected locally.** Build and run the WARP pipeline and
  field scene tests in the selected Win32 configuration. Enable level four
  and warnings as errors for the socket test code.
- **STATICALLY VERIFIED.** Keep the production warning policy for the
  separate legacy socket translation unit. The two Winsock deprecation
  warnings remain visible.
- **AUTOMATED TESTED.** The two WARP suites and all 295 socket checks
  passed in Debug and Release. Physical GPU acceptance remains pending.
  [Socket project](../SOURCE/CLIENT/TMProject748/tests/SocketReceiveTests.vcxproj)
  [Build gate](build-and-integration.md#client)

### B19#12. Test data lookup depends on the working directory

- **Confirmed, corrected locally.** Look for the locale resources and
  Go packet fixture from both the working directory and test executable.
  Share the executable-relative lookup with the wire fixture tests.
- **AUTOMATED TESTED.** Running outside the repository reproduced three
  locale failures and two fixture failures. The revised architecture runner
  passed all 3,196,551 checks from both the repository and the system
  temporary directory.
  [Fixture lookup](../SOURCE/CLIENT/TMProject748/tests/TestFixturePath.h)
  [Locale coverage](../SOURCE/CLIENT/TMProject748/tests/CriticalFlowTests.cpp)
  [Go packet corpus](../SOURCE/CLIENT/TMProject748/tests/RemediationImprovementsTests.cpp)

### B19#13. The manual combat probe keeps its receipt open

- **Partial report, corrected locally.** The probe has a dedicated build
  and reads disposable credentials from the environment. Keep the fixed
  loopback arena. Close the receipt on normal shutdown and preserve
  exclusive creation, writer exclusion, and per-record flush.
- Repair the stale source anchor and keep instrumented output under the
  repository's disposable build directory.
- **AUTOMATED TESTED.** The prior receipt failed the teardown check.
  The updated function passed creation, writer exclusion, teardown,
  existing-file preservation, and missing-session checks. The three
  receipt matcher tests passed. The isolated Release Win32 probe compiled.
  **CLIENT-TESTED pending.** The instrumented executable requires launch
  approval for an isolated arena run.
  [Probe source](../SOURCE/CLIENT/TMProject748/tests/MountedCombatProbe.inl)
  [Probe build](../SOURCE/CLIENT/TMProject748/tests/Build-MountedCombatProbe.ps1)

### B19#14. The terrain oracle omits shipped fallback fields

- **Confirmed coverage gap.** Keep the branch-chain comparison for the
  table refactor. Check the 26 shipped 7.48 fields that use the neighbor
  fallback against fixed flags and their terrain files.
- **AUTOMATED TESTED.** All 26 asset cases passed. The architecture suite
  passed 3,196,580 checks. Native collision and field traversal remain
  outside the file-presence test.
  [Terrain test](../SOURCE/CLIENT/TMProject748/tests/GroundAttachTableTests.cpp)
  [Terrain rule provenance](client/port-748.md#terrain-borders-and-map-objects-2026-10-14)

### B19#15–17. The architecture suite retains duplicate and stale test text

- **Confirmed cleanup.** Test the item-list path once per ancestor. Remove
  the redundant sampling operand and moved trade comment. Describe the
  native configuration fixture and use English dispatch diagnostics.
- **AUTOMATED TESTED.** ArchitectureTests passed 3,196,555 checks after
  the cleanup.
  [Item-list lookup](../SOURCE/CLIENT/TMProject748/tests/LegacyDWeaponVisualTests.cpp)
  [Frame sampling](../SOURCE/CLIENT/TMProject748/tests/DeviceResourceSafetyTests.cpp)
  [Configuration fixture](../SOURCE/CLIENT/TMProject748/tests/ClientConfigAssetTests.cpp)
  [Dispatch assertions](../SOURCE/CLIENT/TMProject748/tests/ReceivedPacketDispatchActionsAndInventoryTests.cpp)

### Cleanup claims with active consumers

- **B11#13, partial.** `D3DDevice::Initialize` calls `DisplayErrorMsg`
  when its setup fails. Preserve that startup diagnostic.
  [Startup error path](../SOURCE/CLIENT/TMProject748/internal/platform/windows/D3DDevice.cpp)
- **B07a#01 and B19#07, corrected locally.** Retire the Direct3D 9 adapters
  that only the mock tests called. Preserve the CPU minimap copy and mesh
  validation. [Validation](#retired-direct3d-9-test-adapters)

### Retired Direct3D 9 test adapters

- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The active minimap
  upload uses `Build` and `Copy`. The active mesh loader uses `ReadExact`
  and the existing payload checks. Remove the obsolete format, lock, and
  buffer ownership helpers. Keep the test of a short file read at the
  production `ReadExact` entry point.
  [Minimap upload](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TextureUpload11.cpp)
  [Mesh loader](../SOURCE/CLIENT/TMProject748/internal/render/mesh/CMesh.cpp)
  [Regression checks](../SOURCE/CLIENT/TMProject748/tests/AuditSafetyTests.cpp)
- **AUTOMATED TESTED.** Release x86, 3,202,826 architecture checks, and 295
  receive checks passed. The architecture suite checked 1,597 mesh files.
  Three WARP gates passed, including 256- and 512-pixel minimaps, partial
  atlas retry, minimap rotation, and skinned mesh submission. The installed
  client keeps the DLL imports and has SHA-256
  `C46CCDE4FBCECA50EE5EF531186BA212D8AFFFC94609E12BC0263981966ECD6C`.
- **CLIENT-TESTED pending.** The existing terrain and rendering batch covers
  minimap orientation and landmark alignment.

### B01#02. Character selection applies different legend grades by slot

- **Confirmed and corrected locally.** The seven grade-four fallback branches
  were unreachable. Selection kept grade zero for six slots even when the
  same item had a high-refinement variant in the field.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Use the field legend
  rule for helmet, armor, and both hands. Preserve a valid variant on a
  grade-zero weapon. The raw +10 and higher encodings carry a variant.
  [Appearance contract](client/port-748.md#character-selection-equipment-preview-2026-12-10)
  [Selection source](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp)
- **AUTOMATED TESTED.** The baseline failed at raw refinement 230 and grade
  zero. The production-excerpt probe passed 200,704 checks across seven
  slots, grades 0–7, all raw refinement bytes, and plain and dyed effects.
  ArchitectureTests and the render, field, and production frame WARP gates
  passed.
- **CLIENT-TESTED pending.** Compare the same refined equipment in selection
  and in the field. Check both hands and grade-four and grade-zero equipment.

### B01#08. The Visual Studio project repeats paths and omits headers

- **Confirmed project metadata drift.** Reduce the shared compile include
  list from 88 entries to 40. Register 50 omitted headers and add 72 missing
  filter entries. Move header groups before `Microsoft.Cpp.targets`.
- **STATICALLY VERIFIED.** Keep one Direct3D 11 and OLE dependency in the
  evaluated chain. Remove the unused Debug ODBC libraries. Keep both socket
  libraries. The installed client imports `recv` from `WSOCK32.dll` and
  `WSAIoctl` from `WS2_32.dll`. Keep the Debug target name, C standard and SDK
  paths. Preserve include search order and compiler settings for all
  172 translation units.
  [Client project](../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj)
  [Visual Studio filters](../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj.filters)
- **AUTOMATED TESTED.** Compare evaluated compile metadata and target
  properties in Debug and Release. Both x86 solution builds passed. All
  428 internal headers have a project entry and an IDE filter. The installed
  Release build retains the verified DLL import set.

### Header registration findings from six audit sections

- **Confirmed metadata gaps.** B06#19, B07a#14, B07b#02, B11#21 and B17#16
  are covered by the full header registration check in B01#08. Register
  `WerCrashCapture.h` in the standalone reporter project as well.
  [Visual Studio filters](../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj.filters)
  [Standalone reporter](../SOURCE/CLIENT/TMProject748/WerCrashReporter.vcxproj)
- **B10#20, partial.** Register the four entity headers. The project
  compiles `TMDrop.cpp` from the entity folder and resolves the weather
  header through the existing include path. Defer relocation to a source
  organization change.
  [Header and build evidence](#b0108-the-visual-studio-project-repeats-paths-and-omits-headers)

### B11#08. Repeated process and thread IDs can discard crash dumps

- **Confirmed and corrected locally.** The old reporter reused one name per
  process and thread pair. A previous dump with that name prevented publishing
  a new capture with the same IDs.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Try the original name
  and numbered alternatives. Reserve temporary files exclusively and publish
  the completed dump without replacing an existing file. Retry name collisions
  within 32 attempts and log other failures.
  [Reporter source](../SOURCE/CLIENT/TMProject748/internal/platform/diagnostics/WerCrashModule.cpp)
  [Reporter operation](client/launcher.md#crash-reporter-registration-maintenance)
- **AUTOMATED TESTED.** The old production method lost the second capture.
  The new method preserves repeated captures and a held temporary file. It
  reports simulated write failure and name exhaustion. The probe uses the
  Windows file APIs and a mock dump writer. The x86 reporter builds and
  exports the three existing callbacks.
- **CLIENT-TESTED pending.** Out-of-process WER invocation and real dump
  capture remain pending.


### B07a#06. Empty chat history counts as submitted messages

- **Confirmed and corrected locally.** Empty timestamps rejected the first four
  submissions when server time started within the four-second flood window.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Count real submissions,
  including timestamp zero. Keep the fourth-previous comparison, unsigned
  clock wrap, and the existing history update for blocked submissions.
  [Submission policy](../SOURCE/CLIENT/TMProject748/internal/application/FieldChatSubmitPolicy.h)
- **AUTOMATED TESTED.** The old policy rejected all four startup cases.
  The regression covers the fifth attempt, the exact window boundary, recorded
  zero, wrap, and the same results as the old policy after the history fills.
  [Chat regression](../SOURCE/CLIENT/TMProject748/tests/FieldChatSubmitPolicyTests.cpp)
- **CLIENT-TESTED pending.** Check chat admission and recall after login.

### B07a#08. A standalone mix-help header increments the loaded count

- **Confirmed and corrected locally.** The reader counted a header-only record
  without storing it. Commit the header once when the first body row arrives.
  Keep valid body lines from a file truncated after the first body row.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Preserve icon, title, row
  color, and localized rendering.
  [Mix-help reader](../SOURCE/CLIENT/TMProject748/internal/application/MixHelpRecord.h)
- **AUTOMATED TESTED.** The header-only case failed on the baseline. Complete,
  header-only, and partial-body cases passed after the correction.
  [Parser regression](../SOURCE/CLIENT/TMProject748/tests/PlatformSafetyTests.cpp)

### B03#10 and B03#11. HUD fallback and Jackpot layout

- **Confirmed and corrected locally.** An empty hold-point locale row displayed
  a blank value. Use the existing English fallback and bounded formatting.
  Scale the Jackpot offset from ten logical pixels. Guard the optional
  control container.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Keep the locale row and
  placeholders. Keep the bet amount and caption in separate bounds.
  [Field UI](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp)
  [Jackpot layout](client/ui-windows.md#jackpot)
- **AUTOMATED TESTED.** The production excerpts reproduced the blank fallback
  and position mismatch at three non-unit scales. The corrected checks cover
  four scales, absent controls, a localized row, and a terminated long row.
- **CLIENT-TESTED pending.** Check the hold-point value and Jackpot alignment
  with the EN and PT packs at two UI scales.

### B03#12. Guild mark eviction uses the wrong empty-slot sentinel

- **Partially confirmed and corrected locally.** Live callers filter zero
  packed guild values before lookup. A direct cache test shows that an empty
  slot could be selected and an idle zero-key slot skipped. The only caller
  previously reset the slot again when allocating a mark.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Use the negative sentinel.
  Clear timers, pending identity, and queued work when a slot is evicted.
  The active worker retains its request until completion. Completion verifies
  the current slot and request before it publishes a mark.
  [Guild mark cache](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSocial.cpp)
- **AUTOMATED TESTED.** The production excerpt keeps the recent mark and its
  queue entry. It evicts the idle mark, clears only its state, and leaves
  completion ownership with the worker.
- **CLIENT-TESTED pending.** Observe guild marks during scene reentry.

### B03#13. Localized party and drop captions can exceed 64 bytes

- **Confirmed and corrected locally.** The maximum locale row and its
  suffix require more than 64 bytes. Use 96-byte buffers and bounded
  formatting for leader, roster, and drop bonus labels.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Retain the language
  rows, English fallback, member name, party count, and signed bonus.
  [Party captions](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScenePartyManager.cpp)
  [Drop caption](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneDropList.cpp)
- **AUTOMATED TESTED.** A length check confirms the old buffer limit.
  The corrected paths keep the full 63-byte locale rows, 16-byte name,
  maximum roster count, and both signed bonus limits. The probe did not
  invoke the previous formatter with oversize input.
- **CLIENT-TESTED pending.** Read the leader, roster, and signed drop bonus
  captions in both languages.

### B02#11 and B05#08. Retired download and formatting code

- **B02#11 confirmed cleanup.** Remove the commented download method and
  the two unused scene fields. The active WinINet worker and completion
  queue remain in the guild mark implementation.
- **B05#08 no live defect found.** Remove the declaration and definition
  of `strfmt`. The active client source and tests had no caller.
- **STATICALLY VERIFIED.** Source search and the affected build cover
  the removed code.
  [Field scene](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp)
  [Core text](../SOURCE/CLIENT/TMProject748/internal/core/BasedefText.cpp)

### B07a#07. Large-pool healing can exceed the supplied maximum

- **No live defect found.** The helper accepts healing above the synthetic
  large pool maximum. The client activates this pool only for a mob that
  receives `ReqHp == 1` in `0x336`. Both current server producers send zero
  in that field. Normal wide HP uses the authoritative score.
- **STATICALLY VERIFIED.** The server allocates a zero-filled packet.
  `UpdateScore` writes zero explicitly and `MobScore` keeps the zero field.
  The client initializes the large pool to zero and only refreshes it when
  already active. Preserve the existing projection while this path is inactive.
  [Server producers](../SOURCE/SERVER/internal/wire/source_client.go)
  [Client score handler](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp)
- **AUTOMATED TESTED.** A standalone probe reproduced the overshoot with
  an injected large pool. Three wire tests passed for the pending HP field
  and the canonical player and mob scores.
  [Player field regression](../SOURCE/SERVER/internal/wire/session_packets_test.go)
  [Canonical score checks](../SOURCE/SERVER/internal/wire/source_client_test.go)


### B06#15. IME startup and conversion use incomplete input state

- **Partially confirmed and corrected locally.** Initialize the stored window
  and use it for both IME binding and notification. A failed conversion query
  previously passed an undefined sentence mode to the setter. Skip the write
  when the query fails and release the acquired context.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The normal caller binds
  the game window before IME startup. All current viewport-shift assignments
  write zero. Preserve the existing right-button bounds.
  [Input implementation](../SOURCE/CLIENT/TMProject748/internal/core/EventTranslator.cpp)
  [Input contract](client/ui-windows.md#input-and-hud-behavior)
- **AUTOMATED TESTED.** The production-method probe reproduced three IME
  failures. It checks window identity, failed conversion, context release,
  missing context, and sentence mode on success.
- **CLIENT-TESTED pending.** Check login and character naming with IME.

### B06#16. Client startup publishes partial resource rows

- **Partially confirmed and corrected locally.** Initialize character ID,
  Cargo gold, trade and composition requests, guild IDs, and account and
  memo storage. Guild names already had initial values. The reported RMB
  and error-message members have been retired.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Read complete 52-byte
  resource rows before publishing them. Reject incomplete rows, excessive
  rows, and names without a terminator. Preserve the previous table on failure.
  Startup logs the failure and retains an empty table. The legacy name
  lookup has no active caller.
  [Startup implementation](../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp)
  [Asset contract](client/port-748.md#asset-loaders)
- **AUTOMATED TESTED.** The previous method accepted a partially written
  row. The new loader preserves all 2,048 distributed rows byte for byte
  and clears the unused destination rows. Tests also cover malformed
  and oversized input, retained state, and compact success.
  [Runtime asset checks](../SOURCE/CLIENT/TMProject748/tests/RuntimeAssetLimitsTests.cpp)

### B06#17. Asset loads can change state after rejecting input

- **Partially confirmed and corrected locally.** A compact texture table
  with too many rows and two rejected skill loads changed their destination.
  Validate format and capacity before clearing or writing it. Reject a
  truncated executable path before using it as the asset directory.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Preserve aligned legacy
  and modern records, trailer detection, file-name fallback, and IDs.
  The checksum narrowing claim has no live failure path. On the Windows
  target, the successful file reader obtains a nonnegative 32-bit `long` from
  `ftell`. The checksum payload is smaller than that length.
  [Asset readers](../SOURCE/CLIENT/TMProject748/internal/core/WYD748Assets.cpp)
- **AUTOMATED TESTED.** Three table cases failed on the baseline. The startup
  probe reproduced truncated-path acceptance. The corrected cases passed.
  ArchitectureTests passed 3,202,888 checks. The WARP render and field gates,
  costume check, and x86 Release build passed.
- **Asset audit.** Refresh three fingerprints after rechecking the two
  texture remaps, the conditional mantle, and the active costume selection.
  The audit found no missing required files or unclassified references.
  [Source classifications](../tools/client-assets/inputs/SourceReferenceClassifications.json)
- **CLIENT-TESTED pending.** Check startup and open the field on the new
  local build with the distributed assets.

### B01#11. The preview log labels the familiar as a costume

- **Partially confirmed and corrected locally.** Log the same costume slot
  used by the preview. Remove the unused local guild mask. Keep the guild
  value from character selection.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The sample constructor
  calls `TMHuman::Init`, which clears its color table. Remove the redundant
  fill that used the cleared `Sanc4` as its byte value.
  [Selection implementation](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp)
  [Appearance contract](client/port-748.md#character-selection-equipment-preview-2026-12-10)
- **AUTOMATED TESTED.** The preview diagnostic check failed with a familiar
  slot read and passed with the costume slot read. The existing equipment
  lookup and refinement checks passed.
- **CLIENT-TESTED pending.** Inspect a selected character with different
  costume and familiar items. Open character creation and compare the samples.

### B01#12. Server selection retains unbound controls and a field log call

- **Partially confirmed and corrected locally.** Initialize control pointers
  and startup state. Use the empty aggregate group sentinel until group
  construction succeeds. Remove the console print of the selected endpoint.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The inverted packet
  log guard has no observable effect in server selection. The packet logger
  needs a local player. The terrain loader already logs its failure. Remove
  the redundant call and keep critical failure and early return.
  [Server selection](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp)
  [Terrain loader](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGround.cpp)
- **AUTOMATED TESTED.** The architecture checks cover early resource
  rejection, initialization defaults, and mask publication order.
- **CLIENT-TESTED pending.** Open login, select a channel, and return to the
  server list.

### B01#15. Server selection walks an inactive demo actor list

- **Confirmed, removed locally.** The actor file opens were commented out.
  Their file pointer stayed null. The active initializer always selected
  `Field1616` and its east neighbor. Remove the empty actor pipeline and
  retain the active terrain, camera path, and sound cleanup.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. `DemoCamAction4.bin`
  remains the camera input. No callers outside the selector use its demo
  actor methods.
  [Selection assets](client/port-748.md#asset-loaders)
- **AUTOMATED TESTED.** The scene checks passed with the active terrain
  attach and camera start in order. The render and field WARP gates passed.
- **CLIENT-TESTED pending.** Check the moving background, login controls,
  and server selection after returning from character selection.

### B05#09. Name separator offsets come from the input string

- **Disproved for current callers.** All three callers find the separator
  with `strchr` and subtract the start of the same string after checking the
  result. The helper receives an offset within the input string.
- **STATICALLY VERIFIED.** Preserve the two-byte character check. The audit
  describes a hypothetical caller that passes an independent offset.
  [String helper](../SOURCE/CLIENT/TMProject748/internal/core/BasedefText.cpp)
  [Party list caller](../SOURCE/CLIENT/TMProject748/internal/ui/controls/SListBox.cpp)

### B05#11. Local attack prediction supplies a double-critical output

- **Disproved for current callers.** Every call passes the address of the
  `DoubleCritical` field in its attack packet. The earlier progress pointer
  is optional. Callers supply the required output.
- **STATICALLY VERIFIED.** The helper initializes that output before computing
  the local prediction. Keep its call contract.
  [Prediction](../SOURCE/CLIENT/TMProject748/internal/core/BasedefCombat.cpp)
  [Attack callers](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp)
  [Field caller](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombat.cpp)

### B08#17. Periodic clock adjustments are inactive for human effects

- **Disproved for the reported cause.** All scene assignments keep
  `m_nAdjustTime` zero. The reported backward 85 ms adjustment cannot
  occur through the current packet route.
- **STATICALLY VERIFIED.** Accepted login and channel transfer packets set
  the time base before replacing the scene. A natural tick wrap retains the
  modulo elapsed time for the listed short visual intervals. Preserve their
  thresholds on the active route.
  [Clock evidence](#b0103-packet-clock-correction-is-inactive-in-current-scenes)
  [Field transfer](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSessionPackets.cpp)

### B05#10. Raw monster HP item values can produce a gem variant

- **Partially confirmed and corrected locally.** The three monster HP item
  IDs keep their raw values. Values below 230 can enter the color decoder and
  return a false variant. Require an encoded value before calculating color.
  A missing item returns no variant. Current callers supply an item address.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. A missing variant keeps
  the base grade in selection, the field, ground items, and grids. Preserve
  all four encoded variants and explicit refinement precedence. The server
  still uses the raw value for those HP items.
  [Color decoder](../SOURCE/CLIENT/TMProject748/internal/core/BasedefAppearance.cpp)
  [Server refinement](../SOURCE/SERVER/internal/game/equipment.go)
- **AUTOMATED TESTED.** A probe of the product routines checked 10,752
  combinations. It found 3,960 baseline mismatches and none after correction.
  It checks both effect families, all effect slots, missing input, and raw
  refinement preservation.
- **CLIENT-TESTED pending.** Compare normal and dyed +10 variants in the
  inventory, on the ground, in selection, and in the field.

### B08#13. Human material copies repeat after buff tinting

- **Partially confirmed and corrected locally.** Remove four repeated mount
  material copies and three unused local color assignments. Keep the shared
  cape and mount updates and the early class 56 return.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Native field emission
  uses the red contribution for all channels. The current character preview
  uses alpha from the texture for its body, mount, and cape.
  [Native material trace](../.agents/research/client748/flows/combat/persistent-buff-visuals.md#human-material-assignment-2026-12-10)
  [Material and preview calls](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanRender.cpp)
  [DX11 alpha selection](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp)
- **AUTOMATED TESTED.** The render, field, and production frame WARP tests
  passed. The production gate checks the skin pass and following draw.
- **CLIENT-TESTED pending.** Compare the preview and mounted buff tints.

### B17#15. Failed grid visual construction can leave an item copy allocated

- **Confirmed and corrected locally.** Hold each copied item while the visual
  is created. After construction, the visual owns the item. After insertion,
  the destination grid owns the visual.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Apply the ownership
  transfer to the reported grid, trade, composition, and skill shortcut
  paths. Publish the local offer or shortcut after successful insertion.
  [Grid ownership](client/port-748.md#inventory-window-ownership)
  [Trade and shortcut flows](../SOURCE/CLIENT/TMProject748/internal/ui/SGridCommerce.cpp)
- **AUTOMATED TESTED.** An injected throwing allocation or constructor
  left the previous item copy allocated. The corrected route releases both
  failures. The probe also covers null input, rejected insertion, and
  accepted insertion with all item bytes preserved.
- **CLIENT-TESTED pending.** Move items through Carry and Cargo, stage a
  trade and composition item, and replace a skill shortcut.

### B03#20. Field startup records contain literal newline escapes

- **Confirmed and corrected locally.** Write a CRLF at the end of each of
  the four startup records. The logger writes the format result as supplied.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Preserve the log fields
  and the return path for successful, missing, and malformed startup data.
  [Field startup](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp)
  [Logger](../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMLog.cpp)
- **AUTOMATED TESTED.** Verify the four formatted line endings and compare
  the preceding text with the baseline.
- **CLIENT-TESTED pending.** Verify the field startup line in the game log.

### B01#14 and B06#14. Scene restore traversal starts with an empty scene

- **Confirmed, corrected locally.** Startup created the object manager and
  called two scene traversals. Its constructor had already cleared the scene.
  Remove both calls and the unreferenced traversals.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The native renderer
  handles device loss. Ground and skin meshes still initialize through
  concrete scene and entity calls.
  [Startup](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp)
  [DX11 contract](client/performance-and-visuals-plan.md#active-dx11-startup-and-render-state-2026-12-10)

### B05#15 and B11#11. Transformed UI vertex arrays have no draw callers

- **Confirmed, corrected locally.** Remove five write-only arrays and the
  dual-UV vertex type. Remove reciprocal W from the remaining sun flare
  vertex. The flare renderer uses position, UV, and color.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The flare still
  supplies its position, UV, color, and winding in the same order. The UI
  builds its quads per draw. The removed arrays have no readers or disk layout.
  [Flare submission](../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp)

### B11#12. The world block writes unused fixed-function state

- **Confirmed, corrected locally.** Remove unreachable inventory branches,
  write-only states, and unused constants. The inventory lighting helpers
  still serve the native inventory pass.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Preserve active state
  IDs, fog distances, field aura, and anisotropy. The vendor alpha-reference
  branch is read by the renderer and remains active.
  [World block](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDeviceState.cpp)
- **AUTOMATED TESTED.** The production-excerpt probe matched active state,
  lights, fog, filtering, and return values in 1,536 cases. It confirmed
  the removal of 3,072 unused writes across those cases.

### B11#14. UI crop endpoints lose texture precision on NVIDIA

- **Confirmed, corrected locally.** The adapter classifier put NVIDIA
  devices on the quantized path. Divide the crop endpoints by the texture
  dimensions for every adapter. Preserve the half-texel inset and rotations.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The draw still uses
  the atlas and tint alpha with its existing blend and sampler.
  [UI crop](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp)
- **AUTOMATED TESTED.** The probe reproduced UV differences in 486 prior
  NVIDIA cases. All 1,944 current quad and style comparisons matched the
  previous general adapter path. Both missing-input guards passed.
- **Physical GPU recheck, 2026-12-10.** DXGI selected the NVIDIA GeForce
  RTX 3050 Laptop GPU at feature level 11_0. The production Direct3D 11
  pipeline rendered the former and current crop methods against an exact
  half-texel reference. The test cropped a 7 × 9 region from an 8192 × 16
  atlas. The former method differed at 32,404 pixels. The current method
  matched all 49,152 frame pixels. The one-off probe and log are in
  `build/temporary/client-build/audit-nvidia-crop/`.
- **CLIENT-TESTED pending.** Check the login and field UI with the installed
  client on NVIDIA during the graphics startup batch.

### B11#15 and B11#16. Retired display operations and duplicate device fields

- **Confirmed, corrected locally.** Remove four unused display methods,
  their desktop state, and the write-only render fields. Update the
  inherited FPS field from the existing sampler. Remove the uninitialized
  `fps` flag write and retain the plain command's local input handling.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The DXGI window path
  applies the configured display settings. Diagnostics, effect density, animation, and
  the `/fps` overlay read the same sampled FPS value.
  [Window setup](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp)
  [Frame diagnostics](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp)

### B14#18. Sky restore is empty and leaf skips target retired adapters

- **Confirmed, corrected locally.** Remove the empty sky override and leaf
  checks for GeForce2 MX, GeForce4 MX, and Intel 810. The DX11 window requires
  feature level 11_0. The leaf draw keeps its scene, key, and distance checks.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. These flags come from
  the named adapter descriptions. Hardware and WARP use the same leaf path.
  [Adapter classifier](../SOURCE/CLIENT/TMProject748/internal/platform/windows/AdapterQuirks.h)
  [Leaf draw](../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMLeaf.cpp)

### DX11 startup and render state validation

- **AUTOMATED TESTED.** Release x86 and 3,202,892 architecture checks passed.
  The three WARP tests passed. They cover device recovery, the minimap atlas,
  fonts, preview lighting, and field materials. All 58 required assets resolved.
  Layout and local links passed with the existing local settings warning.
- **Local installation.** The verified x86 executable has the same DLL imports
  as its predecessor. Its installed SHA-256 is
  `13ACFA91458BEF125C25296ADA78B2E5310F1C66BDB172EDBD106C501CC200BB`.
- **CLIENT-TESTED pending.** Open selection and enter the field. Resize and
  restore the window. On NVIDIA, inspect atlas edges, the minimap, vegetation,
  and sun flare. Toggle `/fps`. The separate WER gate remains pending.

### B01#13. Retired Win32 template and locale-bound cursors

- **Partially confirmed, corrected locally.** The menu, About dialog,
  template strings, small icon, and two About accelerators have no consumers.
  Remove the generic bitmap draw and create handlers. Resource 171 is absent.
  Keep the game accelerator table and the owner message handler for Premium Nell.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The application
  icon and game accelerator table keep IDs 107 and 109. Move cursor IDs 129
  and 130 to the neutral resource group. Keep their paths and file bytes.
  [Executable resources](../SOURCE/CLIENT/TMProject748/TMProject.rc)

### B01#16. The legacy preview viewport is unreachable

- **Confirmed, corrected locally.** UI mode stays at 2. Remove the alternate
  viewport and its focus-height field and writer. Keep the active preview's
  sample selection, stat display, and draw order.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The main frame still
  draws the scene and then UI controls in the same viewport order.
  [Frame draw](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp)
  [Character selection contract](client/port-748.md#character-selection-equipment-preview-2026-12-10)

### B01#17. Unused scene methods and resource name lookup

- **Confirmed, corrected locally.** Remove five unreferenced methods and the
  two calls to the empty `SaveHeightMap`. The PK stub was already absent.
  Retire the startup read of the name table after removing its sole reader.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Scene controls still
  load from binary layouts with numeric IDs. The shipped `UI/RC.bin` and
  its format checks remain available. Both terrain rebuilds still refresh
  ground actors after the attribute and gate maps are prepared.
  [Binary scene loader](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneResources.cpp)
  [Terrain rebuild regression](../SOURCE/CLIENT/TMProject748/tests/UiModeContractTests.cpp)

### B01#18. Unused window setup and write-only fields

- **Partially confirmed, corrected locally.** Remove the empty `NewClientB.h`
  placeholder and both project entries. Remove the unused display query,
  old command case, unused locals, and write-only fields.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. The IME byte comparison
  is live. It selects values sent to `WM_IME_SETCONTEXT` during activation and
  language changes. Preserve both choices pending native IME evidence.
  [Window event handler](../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp)

### B06#18. Three TreeNode stubs have no callers

- **Confirmed, corrected locally.** Remove `OnCommand`, `SetupGeomInformation`,
  and `InitTexture`. There are no overrides or callers.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Active packet, input,
  frame, and draw dispatch still uses the existing tree methods.
  [Tree node interface](../SOURCE/CLIENT/TMProject748/internal/core/TreeNode.h)

### B05#16. An unused header type duplicates the packet header

- **Confirmed, corrected locally.** Remove the unused `_MSG`, `MSG_HSTANDARD`,
  `_PCKHEADER`, and the empty packing pair.
- **STATICALLY VERIFIED.** `MODERNIZACAO_COMPATIVEL`. Live packets keep
  `MSG_STANDARD`, their field types and offsets, and the active size checks.
  [Shared header](../SOURCE/CLIENT/TMProject748/CommonFiles/SharedStructs.h)

### Character and window startup validation

- **AUTOMATED TESTED.** Map both executables as data for comparison.
  All 53 game accelerators match. Win32 loads both neutral cursor resources
  with their original images and hotspots. The application icon and ten
  Premium Nell resources match byte for byte.
- **AUTOMATED TESTED.** The frame source comparison matched the active UI
  path, both terrain rebuilds, and activation and IME messages. The ground
  contract checks each live gate-map copy before the actor refresh.
  Release x86, 3,202,892 architecture checks, 295 receive checks, all three
  WARP gates, and the Go wire package passed. All 58 required assets
  resolved. The costume table, layout, and local links passed.
- **Local installation.** `WYD.exe` is x86 and its DLL imports match the
  preceding build. The installed SHA-256 is
  `42B60554ADF45556D82B65FA3EB94F3BEAA1ABC0AFC0B68B34FF0EEDAEF77B8A`.
- **CLIENT-TESTED pending.** Open character creation and hover each sample.
  Check both cursors, an active shortcut, and a gate after a terrain reload.
  Repeat the cursor check in EN and PT. The separate WER gate remains pending.

### B02#12 and B02#13. Field scene storage and unreachable statements

- **Partially confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Remove the uncalled grid helper, unused warning rectangles, constant
  inventory predicate, and unreachable stops in packet dispatch. The three
  legacy globals and their writes were already absent.
- **STATICALLY VERIFIED.** Delete and sale requests keep the same Carry and
  Cargo slot values. Share the castle bounds. Keep the music bounds and all
  five flight destinations in their owning source files. Clear the same
  36 bytes of the portal request with its type size.
  [Field scene](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp)
  [Flight destinations](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp)

### B03#14. Toto shortcuts target unbound controls

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove both
  keyboard handlers and the unused button pointers. Field initialization keeps
  panel 8961 hidden. Retain the existing event and commerce handlers.
- **STATICALLY VERIFIED.** The original keyboard guards always returned zero.
  The active character-input handlers keep their order.
  [Field input](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp)
  [Shortcut reference](client/ui-windows.md)

### B03#15 and B03#16. Chat has unused controls and transient state

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove the
  kingdom toggle's unbound controls and five overwritten whisper formats.
  Keep the active whisper, party, and guild button states and mail formatting.
- **STATICALLY VERIFIED.** Remove the unread channel flags and chat timestamp.
  Keep every clock read that refreshes `CurrentTime` for outgoing packets.
  [Chat](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneChat.cpp)
  [Clock](../SOURCE/CLIENT/TMProject748/internal/platform/windows/TimerManager.cpp)

### B03#18. Guild mark downloads repeat BMP validation

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove the
  unread counter and format the same name in the fixed 128-byte array.
  Use the bitmap reader's validated length before texture creation.
- **STATICALLY VERIFIED.** The worker rejects incomplete, oversized, and
  malformed bodies. The render-thread pump still checks request identity,
  slot ownership, and texture creation before clearing the retry state.
  [Guild mark pump](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSocial.cpp)
  [Bitmap reader](../SOURCE/CLIENT/TMProject748/internal/ui/GuildMarkDownload.h)

### B04a#04 and B04a#05. Combat Control retains unused widget paths

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove the
  fallback widgets and unbound skill-panel children. Keep all thresholds,
  target resets, cyclic positions, locale labels, and skill-bar sizing.
- **STATICALLY VERIFIED.** The live C.C. initializer creates the only widget
  set. Mount health still uses the equipped index. Remove the unused attack
  range calculation. Retain the hit-position check.
  [Combat Control](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneAutomation.cpp)

### B04a#09. Mounted speed refresh calls an empty routine

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove the
  empty `SetPosPKRun` and keep `SetSpeed` in the same owner branch. Keep the
  initial attack prohibition and compute the distance to the target once.
  [Mount update](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMounts.cpp)
  [Physical attack](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombat.cpp)

### Field controls and chat validation

- **AUTOMATED TESTED.** Compiled production excerpts matched 6,272 chat
  cases, 5,760 Combat Control states, and 343 guild mark names. The chat
  probe compared rows, colors, memo visibility, and clock updates.
  ArchitectureTests passed 3,202,890 checks. SocketReceiveTests passed 295.
  Release x86 and all three WARP gates passed.
- **Local installation.** The x86 executable keeps the same DLL imports.
  The installed SHA-256 is
  `8539A4D7B80F84A0F8082C7E1C5D7125F429024D1FD971BE03DF33E4E35030FC`.
- **CLIENT-TESTED pending.** Cycle chat channels, use a whisper and the
  camera shortcut, and observe a guild mark. Change the C.C. movement mode
  and thresholds. Check an ordinary physical attack and mounted speed.

### B05#12. Null vector addition dereferences the operand

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. A null
  pointer operand leaves the destination unchanged. Vector addition and
  multiplication assignments return the destination reference.
- **AUTOMATED TESTED.** The regression covers a null operand, pointer and
  value additions, and chained multiplication. Release x86 verifies the
  active callers with the revised return types.
  [Vector types](../SOURCE/CLIENT/TMProject748/internal/core/Structures.h)
  [Regression](../SOURCE/CLIENT/TMProject748/tests/CoreDataSafetyTests.cpp)

### B05#13. Numeric control IDs are reused across scene resources

- **Partially confirmed.** Fifteen numbers have multiple symbolic names.
  The census found 1,897 names without a C, C++, or RC reference among
  2,200 declarations. Leave the aliases in the resource namespace.
- **STATICALLY VERIFIED.** The scene loader uses each scene's own control
  container. The server-selection logo IDs 311 and 312 have no field
  records in the shipped Scene2 layout. Field ID 313 is a button. Field ID
  1376 is text. No other shared number produced a record in the three
  loaded Scene2 fixtures. The collision claim concerns symbolic names.
- **AUTOMATED TESTED.** The production binary size parser walked all 818
  records from Field, Select Character, and Select Server. The normal
  architecture gate checked the shipped locale captions and loaders.
  [Control IDs](../SOURCE/CLIENT/TMProject748/internal/core/ResourceControl.h)
  [Per-scene loader](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneResources.cpp)

### B08#14. Two actor visual methods have no callers

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove
  `GetBloodColor` and `UnSetCitizenMantle`. The active visual setup still
  uses its existing entry points.
  [Actor appearance](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAppearance.cpp)

### B08#15. The actor stores unused visual and movement state

- **Partially confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Remove unread fields, the unused DirectSound descriptor, and the forced
  rotation branch. Its state was only assigned zero. The retained branch
  applies the same angle interpolation before setting the actor angle.
- **STATICALLY VERIFIED.** The native score handler still reads `m_usHP`
  under its request condition. Preserve this member pending separate score
  contract evidence. The owner-affect packet keeps Dilpunch and Jewel
  Glasses. Its removed jewel flags had no readers.
  [Actor](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp)
  [Score and owner affects](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp)

### B08#18. The first monster ID misses the corpse height offset

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Include ID
  1000 in the offset range. Keep the delayed-deletion marker's previous
  behavior. Remove tautological comparisons and use one map-sector helper.
- **AUTOMATED TESTED.** Extract the production conditions and compare
  every 16-bit ID and the delayed-deletion marker. Only ID 1000 changes.
  [Actor movement and corpse height](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp)

### B11#20. Invalid diagnostic inputs can interrupt the client

- **Partially confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Accept a null I/O category as an ordinary asset record. Bound both UI
  diagnostic formats. Allow all finite float coordinates in the window
  signature buffer. Use the established up vector for an invalid normal.
- **STATICALLY VERIFIED.** The terrain caller forms nondegenerate triangles.
  Startup sets font size. The renderer reads face and weight when the GDI
  resources need creation. Windows CRT shutdown closes the trace streams.
  Samples also flush both streams during execution.
- **AUTOMATED TESTED.** The production calculation matched 65,536 valid
  terrain triangles and returned a finite up vector for degenerate and
  overflow cases. The layout probe fitted four maximum-magnitude floats.
  The trace emitted the expected asset and channel rows plus the frame CSV.
  [Trace](../SOURCE/CLIENT/TMProject748/internal/platform/diagnostics/PerfTrace.cpp)
  [Layout probe](../SOURCE/CLIENT/TMProject748/internal/platform/diagnostics/ClientDiagnostics.cpp)
  [Font setup](../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp)

### B17#13. The effect header retains unreferenced costume macros

- **Confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`. Remove six
  unused costume aliases and correct the guard comment. Keep equipment
  effect IDs 91 and 92 because the server equipment catalog recognizes them.
  [Client constants](../SOURCE/CLIENT/TMProject748/internal/ui/ItemEffect.h)
  [Server catalog consumer](../SOURCE/SERVER/internal/game/equipment.go)

### Actor and diagnostics validation

- **AUTOMATED TESTED.** Release x86, 3,202,893 architecture checks, 295
  receive checks, and all three WARP gates passed. All 58 required assets
  resolved. The costume table and the three loaded Scene2 layouts passed.
- **Local installation.** The executable keeps the previous DLL imports.
  Its installed SHA-256 is
  `5D0C30B0255A6F0ECB2EA5B785994C95E718DAEC80AC060CE8DC1E3D3A486A7B`.
- **CLIENT-TESTED pending.** Observe movement, costume and mantle display,
  and the corpse height of mob ID 1000. Use local actors and an observer.

### B06#13. An absent hand bone matches the skeleton root

- **Partially confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Ignore empty hand entries for skeletons 54, 56, and 57. Remove the
  duplicate bone 5 check and unused vectors for skeletons 45 and 46.
- **STATICALLY VERIFIED.** The shipped bone animation table lists all
  eleven reported skeleton IDs, including 54, 56, and 57. Keep their
  animation and attachment paths. The table alone cannot establish
  where each model appears during gameplay.
- **AUTOMATED TESTED.** The production branch matched the previous result
  for nonzero bone IDs through 1024. Bone zero stopped writing the hand
  attachment on each of the three rigs. The probe ran 3,075 checks.
  [Frame update](../SOURCE/CLIENT/TMProject748/internal/core/CFrame.cpp)
  [Shipped skeleton table](../SOURCE/CLIENT/client748/mesh/BoneAni4.txt)

### B07a#09. The client casting gate admits unsupported skill IDs

- **Partially confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Limit player casting and shortcut binding to IDs 0 through 103. Preserve
  the existing class and learned-bit checks in that range. Keep the wider
  spell table for its other consumers.
- **STATICALLY VERIFIED.** The Go catalog uses 104 rows. The server stores
  and sends the secondary learned mask and uses it for mastery limits.
  Keep the client mastery reads and the snapshot fields.
- **AUTOMATED TESTED.** The client decision table covers ordinary,
  special, and out-of-range skills. The mastery checks cover IDs 200,
  204, and 208. Six focused Go catalog, wire, and game tests passed.
  [Client policy](../SOURCE/CLIENT/TMProject748/internal/application/SkillValidityPolicy.h)
  [Server catalog size](../SOURCE/SERVER/internal/model/model.go)
  [Snapshot](../SOURCE/SERVER/internal/wire/source_client.go)
  [Mastery limits](../SOURCE/SERVER/internal/game/stats.go)

### B08#16. Actor animation, appearance, and score retain unused state

- **Partially confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Remove duplicate attack timing writes, unreachable visual branches,
  and unused values in animation, mount appearance, and score display.
  Remove unused arguments from the internal motion and score methods.
- **STATICALLY VERIFIED.** Attack motions already set the same base rider
  timing before the swing effects. Footstep playback keeps the sound
  selected before the removed writes. Keep the active terrain sound
  mapping and dust texture selection. The height-2 guard was already gone.
  [Actor animation](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAnimation.cpp)
  [Actor appearance](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAppearance.cpp)
  [Actor and score](../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp)

### B17#14. Item-grid methods and controls retain unused state

- **Partially confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Remove the unread selection flag and container marker. Keep item hit
  tests, slot rules, and the last matching item. Remove dead tooltip and
  composition code. Keep the Cargo block before the equipment shortcut.
  Use one removal branch for both skill belt icon types.
- **STATICALLY VERIFIED.** Tooltip admission covers catalog IDs below 6500
  and mix-help IDs 10000 through 11499. The mix-help branch returns before
  the redundant range check. Only the field Cargo control uses the Cargo
  role. The item button temporaries had already been removed.
- **AUTOMATED TESTED.** The compiled before-and-after grid lookups gave
  identical results across 12,276 comparisons. These cover empty slots,
  overlapping items, equipment, and centered composition slots.
  [Item lookup](../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp)
  [Mouse and skill shortcuts](../SOURCE/CLIENT/TMProject748/internal/ui/SGridInput.cpp)
  [Tooltip](../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp)
  [Composition](../SOURCE/CLIENT/TMProject748/internal/ui/SGridCommerce.cpp)

### Final P3 audit validation

- **AUTOMATED TESTED.** The Release x86 solution built. ArchitectureTests
  passed 3,202,896 checks and SocketReceiveTests passed 295. All three WARP
  gates passed. All 58 required assets resolved, and the costume and
  repository layout checks passed. The three packet fixtures match HEAD.
- **Hardware recheck, 2026-12-10.** `D3D11RenderTests` and
  `D3D11FieldSceneTests` returned zero on Intel Iris Xe at feature level
  11_0. The field harness verified terrain, water, the minimap, item
  materials, and combat overlays. The generated frames and metrics are in
  `build/temporary/client-build/p3-audit-close/field-hardware-evidence/`.
  [Render tests](../SOURCE/CLIENT/TMProject748/tests/D3D11RenderTests.cpp)
  [Field scene tests](../SOURCE/CLIENT/TMProject748/tests/D3D11FieldSceneTests.cpp)
- **Local installation.** Installed `WYD.exe` in the repository client.
  Its DLL imports match the previous build. SHA-256 is
  `E23F2BBDB837CAD162AA63D47DA43E3738B46824D926A19B00268D4385B72705`.
- **CLIENT-TESTED pending.** Recheck mounted attacks, footsteps, item
  selection and tooltips, and skill shortcuts in game. Check the NVIDIA UI
  in game after the [physical crop recheck](#b1114-ui-crop-endpoints-lose-texture-precision-on-nvidia).
- **Standalone WER pending.** The machine and user Windows policies both
  report `Disabled=1`. The crash capture gate needs a WER-enabled environment.

### B02#08. Unread field scene state

- **Partially confirmed, corrected locally.** `MODERNIZACAO_COMPATIVEL`.
  Remove 149 unreferenced fields and 57 fields written only by the constructor.
  Retire the unused second Cargo panel and its three guarded reads. The
  current client opens, closes, and updates Cargo through one panel.
- **STATICALLY VERIFIED.** Review the current declarations and all source
  and test references. The removed constructor stores only initialize
  constants or zero memory. The TOTO panel has no active binding. Keep its
  buy path because the server supports the corresponding 7.48 request.
  [Field scene](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.h)
  [Field initialization](../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp)
  [TOTO server handler](../SOURCE/SERVER/internal/game/handlers.go)
- **AUTOMATED TESTED.** Release x86, 3,202,896 architecture checks and 295
  receive checks passed. The render, field scene, and frame renderer WARP
  gates passed. All 58 required assets resolved. Two Go tests verified TOTO
  purchase persistence and rollback. The installed client keeps the DLL
  imports and has SHA-256
  `74B2E10504811363F9A3FDBC5EAAB4D304E01D937A509D088C793B03FD6A39EC`.
- **CLIENT-TESTED pending.** Open Cargo nearby, then move out of range.
  Verify that the panel closes and that it can reopen after returning.
