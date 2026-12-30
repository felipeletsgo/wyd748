# Combat Control scheduling

## Scope and reference

The current C.C. window, buttons, thresholds and movement controls are retained.
The owner's revised request replaces the KR-client investigation with the
existing client and the supplied
[TMProject GameAuto implementation](https://github.com/MacedaoRG/w2Project-SeitTbNao/blob/dea5ab067887eb4ef42795ea1daaa9bd65623d05/Projects/TMProject/TMFieldScene.cpp#L23726).
The reviewed revision is `dea5ab067887eb4ef42795ea1daaa9bd65623d05`.
Its `GameAuto` routine is an algorithm reference, not proof of 7.48 parity.
No reference executable, UI resource or newer structure layout is imported.

Classification: `MODERNIZACAO_COMPATIVEL`. Scheduling uses existing item and
skill intentions; the server still validates mana, cooldowns, equipment,
targets and effects. No opcode, packet layout or server buff duration changes.
The established [C.C. input flow](../../.agents/research/client748/flows/ui/cc-auto-combat-state-sync.md)
and [attack envelope](../../.agents/research/client748/flows/transport/attack-frame-envelope.md)
remain applicable to those unchanged boundaries.

## Scheduling

### Auto-attack start state

`MODERNIZACAO_COMPATIVEL`. A new field scene enables T auto-attack after binding
the red bar. The same setter updates the attack flag and the indicator when
the player presses T or clicks its button. C.C. retains its separate state.

### C.C. physical attack interval

Keep a live, eligible target within pursuit range while the attack interval
runs. Wait without sending an attack or issuing a route. When the interval
ends, use the usual attack and pursuit checks. A dead, removed, or ineligible
target releases the selection and permits the configured return route.
During acquisition, adopt a target after a successful attack send.
The initial physical scan includes the final eligible actor in the list.
Fixed mode ends acquisition before it can issue a pursuit route.
Both click and C.C. attacks check the field and local actor before pursuit.
Use the current combat distance metric. Reject negative range and an approach
that needs more than 501 steps. Route validation still checks the terrain.
[Pursuit regression](../bug-register.md#b0918-automatic-physical-pursuit-lacks-a-step-limit)

### Iron Spear secondary player filter

Click, movement, and automatic attacks use one player filter. Both actors
need PK cells outside towns. Party members are excluded. With PK mode off,
the client can offer a member of the announced enemy guild. The server
selects the target and validates the battle, party, and gameplay space.

The field uses its existing coordinate and cape checks for castle targeting.
Noatum receives its phase through `0x3AC`, which updates `g_bCastleWar2`.

### One rule for area targets

`MODERNIZACAO_COMPATIVEL`. All area skills use one target rule. The cone skill
94 also uses it: it skips the own guild, allied guilds, the party, merchants,
towns, and closed targets. The Iron Spear computes its second cell the same way
in a click, a pursuit, and an automatic attack.
Automatic Heal All sends nothing without a member in range, and the skill bar
continues. Automatic Backpack sends no packet without an effect. Rapid Hit
centers on its target. The server still validates each target.
[Corrections](../bug-register.md#bug-129--full-audit-corrections)

### C.C. ground interactions

A rejected automatic attack, buff, or summon leaves ground interactions
idle. The right-click path keeps pickup, ground object interaction, and
Gamble available while C.C. runs. The movement and confirmation path still
owns portal travel.

### Auto-attack MP release fix (2026-10-28)

Classification: `MODERNIZACAO_COMPATIVEL`. Players reported an inverted T bar:
with auto-attack on, a click attacked once. `TMHuman::OnPacketSetHpMp`
released the retained target at zero MP while auto-attack was on. WYD-Go sends
0x181 for a mob after each nonfatal hit, and most mobs have MaxMP 0. The
handler now releases the target only at zero HP. The owner's always-retain
rule below is unchanged, so a click continues with the bar shown or hidden.
Client revision 11 carries the change.

AUTOMATED TESTED: source contract in `FieldViewContractTests.cpp`.
CLIENT-TESTED pending: continuous attack with the T bar on and off.

### Manual physical target continuation (2026-10-17)

Classification: `MODERNIZACAO_COMPATIVEL`. Per the owner's explicit rule,
a valid physical click retains that enemy until death or cancellation,
independently of C.C. and without selecting a replacement enemy. The compact
field frame had omitted retained-target retries. It now schedules them at
200 ms intervals through the existing `MobAttack` path, preserving its
guild/party, PK, town, merchant, range and route validation. The existing
1000 ms client packet gate and authoritative 900 ms server gate are unchanged.
An attempt during cooldown retains the selected enemy without sending early.

Manual movement, skill use and toggling native autoattack off clear the
selection through existing input paths. Death, delayed removal, transitions
and enabling C.C. cancel the retained target; C.C. keeps its own scheduler.
Movement in progress suspends retries rather than rebuilding the route each
frame. A kill confirmation clears only the selected victim, regardless of
who killed it, not an unrelated surviving target. No MP requirement is added
to physical attacks.

The local native decompilation `FUN_004776c3` contains a 200 ms retained-target
retry into `FUN_0051a939` while native autoattack is enabled. Reusing that
scheduling interval does not prove parity for the owner's always-retain-on-
click choice. No opcode, packet layout, server cadence or damage formula
changed. Existing wire evidence remains applicable.

AUTOMATED TESTED: retry/cancellation and unsigned-wrap policy plus frame,
validation-path and victim-cleanup source contracts passed. Release/x86
compiled with `Build-Client.ps1 -NoDeploy`: architecture 1,240,451 checks,
socket 231, crash capture 83, launcher 56; asset/shader checks passed.
CLIENT-TESTED remains pending for melee/ranged combat, pursuit, cooldown
retargeting, manual cancellation, third-party kills, transitions and C.C.
No runtime installation, client launch, publication or restart was performed.

### Manual skill approach

A manual targeted skill can approach a visible target outside cast range.
Targeted area skills with a primary range check use the same movement path.
Use Shift with the cast to stay in place. A blocked line or failed route
cancels the approach. After each segment, validate the target and skill again
before casting or sending another segment. If the attack interval or skill
cooldown is active on arrival, keep the cast until both permit it.
Allow one movement step beyond the displayed arrival for server movement to
settle. Use the player's current tile for the resumed range check. A targeted
area cast reserves the first packet entry for the selected target. Start the
animation and cooldown when the server returns that cast, including a miss.

Manual direct ranged skills on normal monsters use the destination from the
latest movement packet for range, line of sight, and approach. The monster
still moves smoothly on screen. Even for a cast already in range, the client
starts its animation and cooldown when the server returns the attack result.

A new movement or skill order cancels the pending approach. Local death,
target death or removal, and local forced relocation also clear it. Opening
a portal confirmation or destination list cancels the previous approach.
Holding the right mouse button preserves the selected cast during approach.
If the attack cannot enter the send queue at arrival, retry the same cast
while the target and selection remain valid.
An accepted skill 110 push from Kefra clears the approach before local movement.
A blocked route or failed send preserves the approach.
Combat Control keeps its own movement scheduler and can use consumables
during a manual approach.
The route retains its speed ceiling of 7, packet format, and send cadence.
The server still checks skill range and line of sight.
The local route checks the last attached actor and skips the local actor,
dead actors, and actors pending removal. Active NPCs can occupy a cell.

### Critical hits

Only physical attacks can critically hit in WYD-Go 7.48.

### Skill mana costs

Keep the base MP cost in column 4 of the 23-column server table.
Match each skill ID to its 96-byte record in the client `SkillData.bin`.
The record stores `ManaSpent` at byte offset 8 as a little-endian signed
integer. Each byte uses XOR `0x5A`. Both sides apply mastery and mana
savings after reading this value.

`TestSkillDataManaMatchesClient` checks all 104 records, including the null
row. The December 13 adjustment reduces 28 base costs. It preserves targets,
delays, effects, action records and skill IDs.

### Skill-name alignment (2026-10-16)

Skill identity is its numeric ID, not a translated label. The active client
displays skill-item names from `Itemname.bin` (item ID = 5000 + skill ID),
while its gameplay parameters load from `SkillData.bin`. The ignored local
`client748/SkillData.csv` is not a runtime input. The server loads its tracked
`SOURCE/SERVER/data/catalog/SkillData.csv`, including names used in diagnostics.

The server CSV names now match all 103 defined skill labels in the client's
item-name resource and the matching server item-name catalog. The null row
103 remains `NULL`. The local CSV was aligned as well. Only names changed;
the first 22 columns, skill IDs, binary assets and gameplay rules did not.
This is a compatible metadata correction, not a new native-mechanics claim.

Notable corrections are 37 = `Lightning_Storm` (Foema/Black Magic),
79 = `Another_Soul` (Huntress/Survival), 13 = `Growth`, 74 = `Enchant_Frost`,
75 = `Hide_In_Shadow`, 85 = `Backpack`, and 86 = `Coin_Armor`.
The old CSV labels must not be used to infer a skill's behavior: a
non-aggressive timed affect alone does not establish that it belongs in
automatic buff renewal. The requested SkillData-based C.C. selection revision
is still pending; the existing scheduling policy below has not changed.

`TestSkillDataNamesMatchClientItemNames` checks the server CSV against the
decoded 68-byte client name records. This uses tracked runtime resources;
it does not depend on the ignored local CSV or a handwritten duplicate list.

AUTOMATED TESTED: all `internal/data` tests passed after this correction.
STATICALLY VERIFIED: all 104 rows retain their first 22 columns from HEAD;
the local and server CSVs match exactly, and `git diff --check` passed for
the tracked changes. No executable rebuild was needed because no source or
client runtime binary changed. No publication, restart or client execution
was performed for this metadata correction.

### Existing scheduling policy

`TMFieldSceneAutomation.cpp::GameAuto` follows the reference's priority:

1. Stop during death, scene teardown and logout/town/teleport transitions.
2. At the existing consumable scheduling opportunity, try mount HP feed,
   player HP potion, player MP potion, then hunger feed. A setting of 0%
   disables both automatic feeding triggers. At other settings, hunger
   between 1 and 5 can trigger feeding regardless of mount HP.
3. Scan all ten slots of the inactive skill belt, from left to right, for
   automatic buffs. The selected attack suffix does not limit this scan.
4. Process summon skills 56..63 using their 80-second repeat interval.
5. Support mode stops here; physical and magic modes continue to their
   existing attack/target/movement paths.

Use [IsAutomaticBuff and BuffAffectSkill](../../SOURCE/CLIENT/TMProject748/internal/application/CCModePolicy.h)
for candidate membership and shared affect identity. The ordinary scan checks
for a missing affect or at most three remaining eight-second units. It applies
the normal skill cooldown and mana checks without a separate mastery timer.
Summons also require available mana and a ready skill cooldown.

A cast timestamp change ends the scan. Keep `IncSkillSel` rotation when
automatic attack selection is enabled. Otherwise restore the previous selection.
A handled request alone does not prove that the server applied the effect.

## Compatibility adjustments

- The client does not decrement stored affect `Time`. Remaining time is
  derived from the full owner affect snapshot's arrival time. A compact
  score update refreshes the visual affect state without changing that clock.
- The full owner affect snapshot sets and clears the Dilpunch jewel flag
  for skill requests. The compact Berserk entry controls the Speed Up visual.
- The automatic scan targets the caster for catalog target type 2 and for
  Samaritan. This keeps the automatic cast independent of the cursor.
  Manual targeting and area, party, and summon requests use their own rules.
- `SkillUse` can report handled input without casting. Only a change in its
  cast timestamp ends this frame's buff scan. A failed candidate restores
  selection and allows the next candidate; there is no blanket ten-second
  failed-attempt retry delay.
- Magic mode checks the selected slot before reading the belt. It uses the
  same shortcut decoder as manual and automatic skill use. Empty and invalid
  shortcut bytes stop the attack scan before class, mana, and cooldown checks.

### Server skill movement

The server checks the final destination in the displaced entity's gameplay
space. An occupied or unwalkable search fallback cancels displacement.
The rest of an accepted pull, jump or revival still resolves. Illusion
requires a valid destination in the caster's space before it spends MP or
starts the cooldown.

## Validation and delivery

STATICALLY VERIFIED and AUTOMATED TESTED on 2026-10-15:

- Focused policy tests cover buff membership, mastery groups, transform
  identity, hunger, duration caps, refresh boundaries and unsigned tick wrap.
- Source-contract tests check consumable/buff/support ordering and that only
  a cast ends the buff frame.
- `Build-Client.ps1 -NoDeploy` passed the integrated architecture tests
  (1,228,375 checks), socket tests (231), crash capture tests (83), launcher
  tests (56), asset/shader checks and the Release/x86 client build.
- Candidate SHA-256:
  `0B0EB676E192DB1626B03EC38E8FA06DE1F6235CF5EC9F4B4557F12E21CB7DD6`.

No runtime executable was replaced, no client patch was published and no VPS
deployment/restart was performed. CLIENT-TESTED remains pending for long-run
buff renewal, mixed attack/buff belts, low mana, support-only operation,
mount feeding and teleport/death transitions. Automated checks do not prove
those visual/in-game flows.
