# Porting the buildable client to WYD-Go

## Status

This tree adapts the imported TMProject source to a Windows-only Win32 client
with a native Direct3D 11 renderer. It uses the WYD-Go 7.48 protocol, ABI, UI,
and assets. Windows is the sole supported and distributed client platform; see
the [client platform decision](../architecture-map.md#client-platform-decision-2026-12-12)
and [upstream provenance](../architecture-map.md#upstream-provenance). The
[native build and package verification](performance-and-visuals-plan.md#native-build-and-package-verification)
records current acceptance.

The launcher starts `WYD.exe` from its client directory. Earlier records
refer to `project.exe`, the name used for the local candidate until
October 11, 2026. The current build writes to
`build/temporary/client-build/`. Use the
[build and packaging procedure](../build-and-integration.md#client)
for the artifacts and local release packages.

An authorized local install stages and verifies the executable and crash
reporter together. If replacement or verification fails, it restores both
previous files. If rollback fails, recover from `client748/.wyd-install/`
before retrying. See [local install evidence](../bug-register.md#camera-sky-ui-and-diagnostics-evidence).

The adapted source includes the drop-list query/result path and the
versioned sale quote. Revision 103 shipped the drop-list layout correction.
Use [current state](../current-state.md) for the source revision, published
patch, live server minimum, and validation status.
Repurchase and numeric AccountLock remain unsupported; war letters, alternate
mix, and account transfer are not implemented end to end. See the
[opcode catalog](../wire-opcode-catalog.md#retired-and-incomplete-legacy-paths)
and the [revision 103 receipt](../../.agents/research/release-748103-20261108.json).

### November source audit reconciliation

The [November 27 source audit](../../.agents/research/client748-source-audit-2026-11-27.md)
records current file coverage, new findings and validation limits.

The [reconciliation matrix](../../.agents/research/client748-audit-reconciliation-2026-11-26.md)
tracks the original 271 records by ID, current evidence and remaining check.
Use its dispositions for the November 1 audit. The October 3 source audit is
a separate snapshot. Keep field acceptance in the [bug register](../bug-register.md).

Source checks confirm the deferred movement path, authoritative item use, the
Help resource loader and the Hydra render dispatch. Verify those flows in the
client. Draw cadence and field measurements are tracked in the
[performance plan](performance-and-visuals-plan.md).

The follow-up restores native dungeon bounds (A25-08) and Judgment
rotation (A22-07). After-images use a typed base owner (A21-06).
The guild-mark queue limits active downloads to four (C-12).
Visible player and ground-item labels rebind by guild and channel (CS-118).
An unchanged label retries a failed download after five minutes.
If the cache is full, it can reuse a slot after one second without a label
request or a draw. A late result cannot change the replacement slot.
See the [audit evidence and checks](../../.agents/research/client748-audit-reconciliation-2026-11-26.md#follow-up-on-partial-and-unverified-items).

### C-11 graphics dependency

The historical revision 118 Direct3D 9 candidate replaced D3DX9 with
DirectXMath, DirectXTex, and Windows Imaging Component. It preserved the
mesh and animation record layouts, texture wrappers, and shader profiles.
Use the [C-11 evidence](../../.agents/research/client748-audit-reconciliation-2026-11-26.md#c-11-candidate)
for the artifact and comparison results. The
[Direct3D 11 migration history](performance-and-visuals-plan.md#direct3d-11-migration)
records its replacement.

### Character selection equipment preview (2026-12-10)

Selection uses the field legend rule for helmet, armor, and both hands.
Read the variant from the raw refinement effect. Apply it to grades zero
through four at +10 or higher. Keep the base grade for ordinary refinement.
Read the preview costume and its diagnostic value from the same equipment
slot. The character constructor initializes sample armor and weapon colors.
Draw the samples through the active scene container. Character creation uses
UI mode 2 and keeps sample picking, statistics, and selection on that path.
See the [selection regression](../bug-register.md#b0102-character-selection-applies-different-legend-grades-by-slot)
and [field appearance contract](../../.agents/research/client748/flows/ui/update-equip-visual-contract.md).

### Eight native-source corrections (2026-11-02)

Classification: `MODERNIZACAO_COMPATIVEL`. Packet layouts remain unchanged.
These corrections shipped in revision 18 and carried forward into baseline
7.48.100. Existing coordinated skill-book and MagicAttack policies remain.
Native 7.59 TMSRVIN supplies server arithmetic; it does not establish 7.48 parity.
Core.dll evidence was consulted without resolving an independent gameplay root.
Native receipts remain under `references/decompilacao server/dlls/rea-analysis/results/audit-eight-corrections-20261102/`.

| Audit IDs | Implemented behavior | Remaining acceptance |
| --- | --- | --- |
| A09-09 | Two workers fetch channel status; the UI reads a bounded cache and applies completed revisions | Selection and field channel changes, delayed/unavailable endpoint, scene changes |
| A09-01, A05-08 | C++ and Go share damage/mana/cooldown fixtures; live face, mastery, equipment and mount data feed the preview | All classes, transformation, weather, special skills and authoritative rejections |
| A15-02 | Queue the latest movement intent; predict only after socket enqueue succeeds; retain the native one-second send gate | Speeds 1–7, repeated clicks, stop, failed sends, teleport, death and relogin |
| A09-07, A09-06, A09-08 | Apply native offhand 130% requirements and refinement rules; match mount HP to the original catalog ID | Requirement boundaries, refined tooltips, feeding and mount remaps |
| A14-05 | Align full/compact dyed refinement, legend grades, post-color snapshots and Wild Fenrir scale | Owner/observer, dye +9/+10/+15, transformation, visibility re-entry and relogin |
| C-22 family | Use elapsed-time 30 Hz cosmetic emission with bounded catch-up | Matched 30/60/144 FPS captures, density, audio and allocation counts |
| C-31 | Cache confirmed missing paths for five seconds; bound the cache to 1,024 entries | Loader fallback and assets added during a session |
| C-13, A25-09 | Remove cleanup re-entry from scene destruction; clear borrowed scene pointers; validate native cdata checksum on first load | Repeated transitions, logout, field exit and corrupt-file startup |

TMSRVIN roots: `0x4C3DE0` damage, `0x4C1190` mana, `0x4B7FD0` item ability,
`0x4B97F0` refinement and `0x4BE6D0` requirements. Native 7.48 evidence resolves
[movement](../../.agents/research/client748/flows/movement/deferred-route-intent.md),
[ground integrity](../../.agents/research/client748/flows/world/cdata-load-integrity.md)
and [appearance](../../.agents/research/client748/flows/ui/update-equip-visual-contract.md).
The 30 Hz emitter policy is a compatible correction, not a recovered server frequency.
The preview estimates base damage; target defense, resistance, critical rolls and
server rejection still determine the applied result.

STATICALLY VERIFIED and AUTOMATED TESTED are recorded in
`build/client-native-corrections-20261102/REPORT.md`. The owner reported several
minutes of farming without apparent failures: partial OWNER-REPORTED CLIENT-TESTED.
The field-to-server-selection crash and mount incidents reported later that day
now have tested source corrections. See BUG-012–BUG-015 in the
[bug register](../bug-register.md#queue). New gameplay acceptance remains pending.
Evidence: `build/temporary/client-build/mount-crash-20261102/REPORT.md`.

### Item tooltip state and requirements

Show critical bonus text in opaque white. Read an egg's incubation delay from
its instance effect. A positive value shows the hours remaining. A missing or
zero value shows the localized ready message.

Use `BASE_GetOffhandRequirement` for secondary-hand requirements. Eligible
weapons use 130% of the base value, rounded down. Highlight level and stat
requirements as met when the evolution rule bypasses them. Keep the class
check separate.
Use the same transformation check for the class line and the equip action.
An item with `EF_TRANS=3` requires advanced evolution and learned Soul Limit.

The hand grids share the [native weapon drop contract](../../.agents/research/client748/flows/ui/secondary-hand-weapon-drop.md).

The owner authorized local installation on November 2; the installed hash matches the validated build.
Patch 48018 and server release `20261102T233404Z` were published and active at
that time. The subsequent native-launcher baseline 7.48.100 includes these
corrections.
The alternative source launcher was removed at the owner's request; see
the [retirement receipt](../../.agents/research/native-launcher-retirement-20261102.json).
See the [release receipt](../../.agents/research/release-748018.json).

### Channel selection and login timeout (2026-11-28)

The A09-09 status cache now accepts bounded numeric responses through end of stream.
Both channel lists keep the physical destination across status refresh.
Each response must include the population entries for the group's configured
slots represented in the feed. Preserve the existing two calendar fields.
Unreported populations remain unknown. Login uses the selected endpoint.
The field requests only a different channel in the connected group with a known
population below 700. The `srv` command retains server authority.

The in-field selector can populate the current group with optional controls absent.
The immediate quit fallback requires the local actor, socket, and timer.
[Channel panel checks](../bug-register.md#npc-and-panel-routing-follow-up-2026-12-09)

The login scene closes the connection when authentication has no outcome within
15 seconds. The scene restores retry controls and shows the localized notice.
See the [client audit evidence](../bug-register.md#channel-selection-and-authentication-deadline-evidence).

If the active stream closes before the deadline, restore the password field
and OK in that callback. Show the same failure notice as a synchronous error.
Socket dispatch filters stale notifications. The login scene resolves the
attempt only after the current scene accepts the disconnect.

### Mount and scene-retirement corrections (2026-11-02)

Classification: `MODERNIZACAO_COMPATIVEL`. Revision 18 and existing wire layouts remain.
The server publishes Equip[14] after each accepted nonlethal mount HP change.
The client updates HP, tooltip and selection state without rebuilding the living
mount's appearance. Death, revival and non-HP changes keep the full projection path.
C.C. therefore reads authoritative intermediate HP through its existing threshold logic.

Food consumes one point per complete eligible equipped hour. Accepted mount-slot
moves reset the previous deadline after commit; rejected and same-slot requests
preserve it. Unequipped, dead and protected time remains excluded. Feed items can
also heal combat HP, independently of the hourly food-point decrease.

Scene retirement discards borrowed draw lists before destruction. Terminal list
disposal and focus cleanup do not dereference destroyed controls. Render cleanup
retains its original scene until deferred retirement. The October 30 exact-image
investigation confirms the recursive destruction already removed by the earlier batch.

The published revision-18 client SHA-256 is
`F8E4F9A2D73458C0B72072F9EF5F53F110C2EFD0A6D7CC9EB03FB3587DBCC3B8`.
The local baseline-100 installation is recorded in the
[baseline receipt](../../.agents/research/client-baseline-748100-20261102.json).
Release checks and Go full/vet/focused race checks pass. The server artifact is
`build/mount-crash-20261102/wyd-game.exe`. The matching Linux server is active
in release `20261102T233404Z`; all installed payload and running process hashes passed verification.
Real-client acceptance requires repeated account/server transitions, C.C. 50%
under combat, and a timed one-hour food test after server activation.

### Scene replacement during a frame

The frame update captures the active scene before visiting its tree. After each
node callback, it checks scene identity before reading child or sibling links.
If the scene changed, stop the traversal and skip the effect count. A valid
replacement starts its update on the next frame. Scene retirement stays deferred.

Object lookups start at the active scene or at its actor or item root. Return
no match during scene teardown or when the requested root is absent. Skip
deleted branches and stop at the starting root. The generic lookup returns
the matching tree node for the shared deletion path.

Copy the outgoing notice only when both scenes provide a panel and its text
control. Retain the text, visibility, start tick, and existing six-second
duration extension. Schedule the outgoing scene for cleanup even if the
notice cannot transfer.

### Window close timing in the field

The initial close sends the delayed server notification when the field is ready.
Later close messages can finalize at 3000 ms of elapsed server time, including
across timer wrap. An early acknowledgement retains the existing field fallback
after five seconds. A close during incomplete setup can proceed without a timer.

### Authoritative item use and merchant display (2026-11-02)

Item-use classification: `MODERNIZACAO_COMPATIVEL`. Existing item-use packets
and server payment rules are unchanged. Native optimistic presentation is
deliberately superseded. Quoted sales use `EXTENSAO_COORDENADA` v1.

HP, MP, special potions, mount food, tickets, direct use, portal confirmation,
targeted use and capsule confirmation keep inventory unchanged until server
snapshots arrive. Rejection and send failure cannot remove a visual item.
The existing 200 ms request cooldown remains. Repeated requests during a
critical reservation remain silent until its durable completion publishes state.
Bounded malformed destinations, dead players and empty sources now receive
their authoritative source slot. Invalid source addresses are never truncated.

Sale tooltips follow current Go payment rules: quarter catalog price for one unit, Huntress
passive, integer city tax, then the stack amount. Dionys crafts items for gold and shows no sale
quote. Items 412
and ability-185 items no longer display unsupported native quote overrides.
The server retains all permission, persistence, inventory and gold-cap checks.
The historical `NativeSaleQuote.h` records native arithmetic; it no longer
defines this integrated tooltip. Ctrl-sale and confirmation send opcode
`0x7F40`, version 1, exactly 32 bytes. All integers are little-endian:

| Offset | Size | Field |
| --- | --- | --- |
| 0 | 12 | Existing message header |
| 12 | 2 | Version, must be 1 |
| 14 | 2 | Merchant ID, or 0 for Bargain |
| 16 | 2 | Source place, must be Carry 1 |
| 18 | 2 | Source slot, 0..62 |
| 20 | 4 | Expected net payment |
| 24 | 8 | Expected item index and all six effect bytes |

The confirmation displays the full stack payment from the current merchant policy.
Match the displayed amount, item bytes, merchant and Carry slot before sending.
Use the [server resale rules](../server/critical-persistence-plan.md) for pack exclusions and quantity.
The server recalculates payment and compares the item before persistence.
A changed tax, catalog price, passive or slot causes rejection, never a
different silent payment. Rejection sends the authoritative item and an EN/PT
notice. Reopen the shop to refresh its quote. Confirmed sales retain the
existing persisted `SendItem`/`UpdateEtc` publication and replay protection.
Critical reservations publish only after durable completion; uncertain results
keep their existing fences. The item UID remains server-owned and off-wire.

The Huntress selects Bargain (84) and right-clicks a Carry item. The client
captures the slot and item before opening the confirmation. Closing the panel,
changing the item, or leaving the field invalidates it. The server checks the
learned skill, mana, cooldown, item and gold cap. It uses the normal sale
price before town tax and commits the item, gold and mana together. Discount
(83) stays passive. The later-version Extraction request has no action in 7.48.

Admission revision 18 gates the coordinated client/server candidate. Revision
17 is the last published revision, so no second revision is allocated here.
The legacy 20-byte `0x37A` handler remains for compatibility; the current UI
does not fall back to it. Its native response envelope is unchanged.
Publish the client patch before activating this server minimum. Rollback
requires the previously verified compatible client/server pair.

Source: `ServerSaleQuote.h`, `SGridTooltip.cpp`, item-use scene handlers and
`SOURCE/SERVER/internal/game/consumables.go`. Validation and remaining runtime gates:
`build/client-pending-corrections-20261102/REPORT.md`. Earlier dated receipts
remain historical. The later eight-correction candidate is now installed locally.

### Current build gates (2026-11-02)

Dated sections below keep the counts and results of their own builds. Do not
read them as the current gate.

- Latest Release candidate (revision 18, including the eight corrections above):
  ArchitectureTests 3,201,550 checks, SocketReceiveTests 295,
  CrashCaptureTests 148 and launcher tests 66 passed.
  Updater integration passed 120 checks. Asset classification passed all 218 references.
  Evidence: `build/client-native-corrections-20261102/REPORT.md`.
- The eight-correction executable is installed locally with a verified backup.
  Its hash is `295570C073626424B2E04FD37DF11FE038C76859C05AD4D04B9FA005FE80A683`.
  The owner reported several minutes of farming without apparent failures.
  Targeted acceptance remains pending; see `owner-farm-acceptance.json` in the task receipt directory.
  Evidence: `build/client-native-corrections-20261102/local-installation.json`.
- The last published client remains revision 17 in the
  [release receipt](../../.agents/research/release-748017.json). Its older gate
  counts and the 198 crash checks from October 17-18 describe those builds.
- Check counts include enumerated loops. They are not a coverage measure.
  Source-text contract checks are code-shape evidence (`STATICALLY VERIFIED`),
  not gameplay or pixel acceptance. Executed fixtures and behavior tests are
  `AUTOMATED TESTED`.
- Debug: the initial C2440 allocator failure in `UIBinaryTests.cpp` was fixed.
  The official `Build-Client.ps1 -Configuration Debug -NoDeploy` gate then
  passed, with 3,188,907 architecture checks, 295 socket checks, 148 crash checks
  and 58 launcher checks. The later improvement batch also passed Debug.
  These Debug artifacts predate the final channel-list correction. Evidence:
  `build/tmproject748-remediation-20261101/verification-continuation.json` and
  `build/tmproject748-improvements-20261101/REPORT.md`.
- The asset audit now runs inside `Build-Client.ps1`; see the
  [asset audit status](../README.md#organization).

The owner subsequently accepted the fifteen supplied manual stages and two
special scenarios on the installed Release candidate. The receipt is
`build/tmproject748-channel-list-20261101/owner-client-acceptance.json`.
This is owner-reported client acceptance, not closure of every native evidence,
measurement or partial-contract limit below. See the
[November 2 baseline and local-client history](../../.agents/research/release-history.md#november-2-baseline-and-local-client-history) for local versus
published status.

## Recent integrated contracts and validation limits

The October 7 source/tests and documentation are published in
[`83a94da7`](https://github.com/felipeletsgo/wyd748/commit/83a94da7c531ebdebe2ccc2faedbc35b3bbffd0a).
Use the following current records instead of treating older audit failures or
uncommitted-batch descriptions as the live implementation queue:

- [Inventory stacks and CP contract v1](inventory-stack-and-cp-contract.md):
  effect 61 quantity rendering, split-caption fallback, authoritative merging,
  CP rewards/refresh and the deliberate white-NPC name policy. Native palette
  evidence and product-policy changes are distinguished in that contract.
- [S2 closure audit](../server/s2-closure-audit-2026-10-07.md): shared-object
  settlement, indefinite account containment and detached instance visibility
  corrections passed the integrated Go race/PostgreSQL batch; verified recovery
  after unknown outcomes is still open.
- [Performance and visuals plan](performance-and-visuals-plan.md): implemented
  weather/cache/light-profile work retains its recorded measurements and its
  separate field-crossing, weather/damage, tuning and accumulation gates.
- Shutdown double free (2026-10-07): leaving the game from the field crashed in
  `RtlFreeHeap` because `NewApp::Finalize` freed the bone animation buffers and
  `~MeshManager` freed them again. Both now call the idempotent
  `MeshManager::ReleaseBoneAnimations`, which clears the pointers; the minidump
  was symbolized against the build PDB and `UiModeContractTests` guards the
  single release. Exit from the field is pending a user client test.

The user reported apparently correct gameplay on October 7. This is not a new
agent-executed test, an exhaustive acceptance matrix, or a reason to promote
unexercised catalog entries to `CLIENT_TESTED`. The sections below retain the
limits of each proven flow; unresolved sale policy, legacy opcode and asset
evidence must not be closed merely because the general session looked correct.

### October 7 field compatibility follow-up

Reviewed on 2026-11-09. `83a94da7` removed the legacy field initializer,
input branch, and frame branch. The parent already used the compact branches
with `FieldScene2`. The legacy bodies prove available source, but do not
prove the effects appeared in a prior 7.48 build.

| Flow | Removed legacy behavior | Restored source |
| --- | --- | --- |
| Ground click | Create, place, and animate the three marker effects | `PARIDADE_NATIVA`. Reuse meshes 316/317 and texture 232 for ground movement. [Native trace](../../.agents/research/client748/flows/movement/ground-click-marker.md) |
| Ground route | Keep retrying the clicked destination | `MODERNIZACAO_COMPATIVEL`. Keep the latest click, continue at the last real step, and apply routes after send admission. [7.48 and KR traces](../../.agents/research/client748/flows/movement/deferred-route-intent.md) |
| Zone music | Select the music track on entering a town or region | `PARIDADE_NATIVA`. Use the town, field, dungeon, and castle rules from `FUN_004776C3` with the existing BGM graph. |
| Flash, skill 26 | Animate the full-screen fade panel | `MODERNIZACAO_COMPATIVEL`. Keep the black tint from the removed client code. Use the 10% and 90% timing points from `FUN_004776C3`. |
| Kefra death | Advance the timed thunder, dust, and final poison effects | `PARIDADE_NATIVA`. Tick the nine bursts from `FUN_0047E49D` in the loaded boss room. The portal uses a [separate state contract](../protocol/kefra-portal.md). |

`0x291` was removed with the old zone tick. Go binds the hometown from
confirmed position. The missing client send does not disable hometown binding.
The 2026-11-10 static follow-up traced the removed ambient branches in native
`FUN_004776C3`. The current field tick has no equivalent for these triggers:

- Sound 341, `Kheprafx.wav`, starts in dungeon sector `(18, 30)` and stops
  on exit. The active audio file matches the native file.
- The desert wind uses sound 304 and texture 193. Wind in the exposed snow
  region uses sound 304 and texture 422.
- A separate desert emitter sends eight moving pappus meshes per cycle,
  about every two seconds. The native tick calls `FUN_004E7610` with type 3.
  `TMSkillMagicArrow` still supports type 3 and mesh 505
  (`Effect/pappus.msa`), but the field no longer calls it.
- The outdoor tick emits floating pappus with texture 95. Sectors `(29, 22)`
  and `(30, 22)` use texture 2 for that emitter.
- At night or during the transition to night, the field emits paired
  particles with textures 56 and 60 outside the snow region. The current
  field weather path has no clock-driven transition to dusk or night.
  Restore that trigger before relying on the native night states.

The seven effect files above match the stock Portuguese files by SHA-256.
Rain, snow, terrain lava and map-object dust still have separate emitters.
Preserve those paths and the existing graphics settings.

The native desert bounds are X `8..12` and Y `11..14`. In
`TMGround::SetPos`, the upper X check compares Y to 12. Correct the bounds
before restoring the desert triggers. Verify entry and exit, scene changes,
and effect and sound settings in the game.

The current source has separate implementations for the quest countdown,
quiz event, premium firework, and drop list. The removed Mission panel lacked
7.48 resources. The deleted AutoKick stub did not apply any filter, and Go
does not send its opcode. These removals do not establish current regressions.

Scope: field initializer, input, frame, and removed field entry points. The
review compared the parent, commit, current source, and cached native 7.48
exports. It did not cover every change in the commit. In-game acceptance is pending.

### Continuous ground clicks at short range

On 2026-11-11, the ground-click route adopted a 100 ms send interval.
At speed 7, a two-tile route takes about 284 ms. The prior one-second
interval could hold the next intent until well after the route ended.
The field still plans near a step boundary. It retains the latest target
and applies the route after the socket queue accepts it. Repeated samples
of the same tile do not request a fresh replan.

Only the local field actor can continue a pending ground route. Clear the
target when scene ownership ends. Calculate each actor's speed independently.
Update the shared local speed only when the scene owns that actor.
[Scene-transition checks](../bug-register.md#b0923-ground-movement-assumes-the-current-scene-is-the-field)

This is a compatible modernization of the existing 52-byte `0x366`
contract. The server validates the route and advances authoritative
steps at the character's speed. In-game verification of held ground clicks
at two and three tiles remains pending.

## Memory safety and crash capture, 2026-10-17

Classification: `MODERNIZACAO_COMPATIVEL`. Memory/lifetime corrections and
diagnostics; no packet, asset format or skill-rule changes. This batch was
built from the existing dirty working tree at base commit `de87cd87`, not an
isolated release commit. Other changes in that tree are not certified here.

The October 13 Mana Control incident recorded `0xC00000FD` (stack overflow)
and an empty dump. Windows subsequently recorded an access violation inside
`dbgcore.dll` during capture. This proves that capture failed, not which
gameplay function caused the original overflow. The original empty dump and
logs must remain evidence; the skill crash is not considered resolved.

The October 17 local review also found three readable access-violation dumps
(including execution at an address outside loaded modules), and seven Windows
heap-corruption events (`0xC0000374`) without corresponding crash captures.
The available PDBs do not match those dumps' recorded PDB ages. Consequently,
the historical faulting functions and the original heap writer remain
unidentified. An exception reported in `ntdll.dll` is not evidence that Windows
caused the corruption. The supplied audit and original dumps were not edited.

### Implemented safety corrections

- Geometry unlinking updates both head and tail and clears the removed link.
  Duplicate insertion and invalid draw layers are rejected. Previously,
  removing/deleting the last icon in a nonempty list left a dangling tail;
  the next insertion wrote through that freed object. This is a concrete
  use-after-free defect, not proof that it caused every recorded heap crash.
- Item swapping validates the attached item, backing item, grid, cell size
  and geometry before dereferencing them. Synchronous commerce mouse
  redispatch has a scoped reentry guard.
- Carry/cargo drop confirmation no longer rebuilds the character skin and
  effects. Equipment changes retain familiar and appearance refreshes.
- Attack handling validates skill indices before table access, preserves
  physical attack index `-1` without indexing the skill table, and checks the
  attacker's skin before double-critical animation access.
- Skin restoration validates hierarchy size, IDs, parent ordering, part count
  and path prefix before indexing frame storage. Separate frame ownership
  retains every allocation, including the duplicate IDs legitimately present
  in the active wing assets; lookup slots are not owners. Mesh/texture path
  formatting is bounded.
- Tree attachment rejects self/ancestor cycles and duplicate child insertion,
  and unlinks a node before reparenting or sibling insertion. Double Swing's
  follow-up effect is created at natural expiry, not from its destructor
  while its effect container is being destroyed.
- Animation-sound records use bounded, checked parsing and staged table
  replacement. Minimap records and portal labels are bounded; malformed
  physical lines cannot trap the parser in a non-progressing loop. UI traversal
  checks for a missing parent before reading its position.

The audit's Mana Control particle-rate concern remains a separate performance
and gameplay-validation item. Its native visual emission was not reduced as
a speculative crash fix. These changes do not establish that every recursive
traversal, asset loader or effect in the client is memory-safe.

### Capture and investigation workflow

`internal/platform/diagnostics/CrashCapture.h` prepares a dedicated worker
and loads system DbgHelp at startup. The main thread reserves 64 KiB for
exception handling. The filter copies the original exception/context into
preallocated storage and signals the worker, with a ten-second wait limit.
It does not load DLLs, format text or write files on the exhausted stack.
Other overflow-prone application threads must reserve their own exception
stack at thread entry. The test covers both main-thread and secondary-thread
overflow; it does not establish that every application thread is instrumented.

The source candidate for client 7.48.013 retires the external
`CrashMonitor.h` collector in response to the Defender report. Published
clients through 7.48.012 launched the same executable with
`--wyd-crash-monitor` and attached to the game using `DebugActiveProcess`.
The candidate starts no helper and keeps only the in-process filter and worker
above. A fail-fast termination can bypass that filter and may not produce a
dump.

In-process captures use UTC time, milliseconds, PID and the faulting thread ID
in names under `dumps/` beside the executable. Dumps are created exclusively
as `.dmp.partial`, checked for nonempty output and flushed before being renamed
to `.dmp`. Failures retain partial evidence and report Windows error codes;
they never report an empty file as a successful dump.

`client-debug.log`, beside the executable, prefixes records with UTC time,
PID, thread ID and elapsed milliseconds. Startup records identify the loaded
executable, module base and compilation time. Crash records add the exception
code/address, module base/RVA, faulting/capture thread IDs and dump result/path.
Access violations record the attempted operation/address. Skill-grid self-buff
use records send and local-prediction begin/end stages, using numeric skill,
control and opcode IDs only. `WYD748_TRACE_PACKETS` remains opt-in metadata
tracing; no packet payloads, passwords or chat are added by these hooks.
An exception address outside a committed image is labeled `<unmapped>` with
zero module base/RVA, rather than falsely attributed to the game executable.

For investigation, collect the dump, log and the exact executable/PDB pair
from that build before rebuilding. Minidumps can contain private process
memory even though the diagnostic hooks do not log credentials: do not post
them publicly. A different build's PDB cannot reliably symbolize the crash.

### Validation and delivery state

The integrated Release build through `Build-Client.ps1 -NoDeploy` passed:

- Architecture: **1,263,718 checks** and static assertions, including list,
  attachment, reentry, parser and frame-boundary regressions. Every active
  `BoneAni4.txt` hierarchy passes the production frame validator, including
  duplicate-ID wings. The complete active animation-sound and minimap tables
  also pass their production row parsers. This expanded runtime-asset test was
  rerun after the full build; no client source changed after that build.
- Socket receive: **231 checks**; launcher: **56 checks**.
- Crash capture: **198 checks, zero failures**. Isolated processes produce
  readable dumps for main/secondary-thread overflow, access violation and
  external fail-fast capture. Tests verify original exception/thread/context,
  module/thread streams, separate capture thread/process and bounded test
  termination. Missing directories and a simulated disk-full writer do not
  publish a successful dump. External normal and handled-exception paths
  produce no dump. A freed-tail regression protects the removed icon's page
  against access before inserting its replacement.
- The `0xC0000374` collector test raises that exact fatal status using
  `RaiseFailFastException`. It tests capture, **not actual allocator corruption
  or reproduction of the game's unknown heap write**.
- Costume dependencies and shader gates pass. Existing Winsock deprecation
  warnings for `inet_addr` and `WSAAsyncSelect` remain nonblocking.

Candidate: `build/temporary/client-build/TMProject748/Release/WYD.exe`, SHA-256
`784DE7CD7F1DF968C52CEBBA58375412A35F14B102A8BD40121D5E6B89517B3D`.
Its matching `WYD.pdb` SHA-256 is
`478F00F6893B5CC8CFD041891C45901F8543A61C1D2D16181596A3DA460053D4`.
Preserve this pair before another build if it will be used for crash diagnosis.
The installed `SOURCE/CLIENT/client748/WYD.exe` remains unchanged, SHA-256
`4183973219F67EC0F22D29276E42541DD9793FA1EB0A54BADFF7919938F60C41`.
No game process was launched, stopped or replaced; no launcher patch or VPS
release was published.

Status: `AUTOMATED TESTED` and built candidate, **not `CLIENT_TESTED`**.
Pending acceptance includes Mana Control activation/removal, repeated
drag/swap/drop with equipment and carry/cargo, scene transitions, relogin,
winged models and orderly exit using the exact candidate. A new heap failure
requires its matching EXE/PDB, dump and both logs; historical crash closure
and unrestricted release readiness are not claimed.

Repository validation: the scoped diff whitespace check passes. The layout
validator still fails on two pre-existing locations: the user-supplied audit
under `SOURCE/CLIENT/client748/dumps/` and `SOURCE/CLIENT/TMProject748/build/`. Neither
was created by this batch; neither was moved or deleted. This layout failure
is separate from the successful client build and automated checks.

Cleanup of this batch's generated output was blocked by execution policy;
no alternate deletion method was attempted. The following ignored locations
remain and can be removed later without deleting the user's original dumps
or the current incremental build:

- `build/temporary/client-build/tests/Release/crash-capture-tests-26568-636432828/`
- `build/temporary/client-build/tests/Release/crash-capture-tests-32372-636540109/`
- `build/temporary/client-build/tests/Release/crash-capture-tests-29380-636730281/`
- `build/crash-hardening/` (build log).

### Correction plan update, 2026-10-18

This is the active crash-correction queue. It incorporates the supplied
`crashes-cliente-2026-10-18.md` audit and the subsequent source review. The
audit examined committed `de87cd8`, not the later uncommitted safety batch
described above. Preserve the original audit; its recommendations are evidence
to assess, not authorization to change configuration or publish a release.
The initial plan was documentation-only. The continuation below records source
corrections and a fresh automated build; it does not renew earlier gameplay proof.

#### Baseline and evidence limits

- Already implemented locally: commerce mouse reentry protection, geometry
  head/tail repair and duplicate-insertion checks, attack-index/skin guards,
  skin hierarchy validation and allocation ownership, tree attachment guards,
  bounded table parsing, and external crash collection. Reuse their recorded
  automated coverage unless a dependent change invalidates it. None closes the
  original Mana Control, item-drop or heap-corruption incident by itself.
- The first continuation repairs unchecked texture dimensions and row pitch,
  surface cleanup on format replacement, guild-name destination indices, and
  network strings used as formatting templates. Remaining coverage limits are
  listed per batch below; these defects are not historical crash attribution.
- Actor/effect lifetime, scene transitions, resource recovery and other loader
  findings remain investigation items until their reachable lifecycle and
  failure are established. Do not label the entire audit reproduced.
- Small frames in a different compiler's static analysis do not prove that
  infinite recursion is the only explanation for `0xC00000FD`. Record actual
  exception parameters, stack and matching symbols before attributing a crash.
- The external collector supersedes the audit's claim that only WER can capture
  fast-fail exits. WER is an optional diagnostic fallback, not a completed or
  mandatory machine-wide configuration change. The simulated `0xC0000374` test
  proves collection, not repair of a real allocator overwrite.

#### Ordered implementation batches

The batches are **partially implemented**, not collectively complete. Keep
corrections contract-preserving; for an unmapped wire/layout boundary, resolve
only that missing 7.48 evidence before adaptation. Do not invent packet sizes
or remove supported legacy behavior.

1. **P0 — Minimap texture copying and surface lifetime.** Repair
   `TextureManager::GenerateTexture` and its `TMGround::SetMiniMapData` caller
   path. Validate indices, actual source/destination descriptions, formats,
   rectangles, arithmetic and both lock results. Use each surface's `Pitch`,
   not an assumed tightly packed width. Recreate an incompatible destination
   with the required dimensions, reacquire its surface and balance locks and
   COM references on every failure; never release the locked source in place
   of the destination. Tests must cover an undersized 128x128 destination,
   padded rows, both dynamic resolutions, edge/out-of-range rectangles, format
   replacement and failed create/get-surface/lock operations. Client acceptance:
   hide/show the minimap, cross terrain blocks repeatedly, and repeat after
   device recovery. This is a candidate heap-corruption path, not a proven
   explanation of the historical dumps.

   **Source implemented; automated copy/lock tests passed.** The production
   copy uses actual surface descriptions, supports padded 16/32-bit rows and
   bounded legacy half-resolution sampling, recreates incompatible destinations,
   and releases acquired surfaces. Successful locks are balanced even when a
   driver returns a null pixel pointer; destination-lock failure unlocks the
   source. Regression tests cover 256/512 destinations, the 128x128 mismatch,
   incompatible formats, clipped/overflowing rectangles, row/adjacent sentinels,
   and failed locks/unlocks. Full COM create/get-surface/get-description failure
   injection and real device/minimap acceptance remain pending.
2. **P0 — Received-packet and text boundaries.** Inventory the audit's handled
   but unmigrated opcodes against current consumers and their existing guards.
   Add proven size/discriminant checks before casts, payload writes or decode;
   validate embedded indices and bounded text termination. Start with guild
   names (`0x1D6`), summon (`0x3B2`), event lines (`0x7B1`) and the alternate shop
   path (`0x1D0`). Replace network-controlled format templates in party/summon
   and remove or bound the redundant long-whisper formatting. Tests must use
   header-only/truncated/oversized frames, mismatched metadata, invalid guild
   indices, nonterminated names, maximum-length whispers and literal percent
   characters. Assert rejection before mutation, preserve adjacent-frame
   sentinels and retain valid native/variable-sized packet coverage. Include
   transport callback reentry and borrowed-buffer lifetime in this review.

   **Consumer-boundary guards and text fixes implemented; focused tests passed.**
   Twenty-four unmigrated opcodes now require at least the last field accessed
   by the current consumer, with matching header/view metadata. These minima
   are source-derived safety checks, not newly proven exact native wire sizes;
   larger legacy frames remain accepted where no exact contract applies.
   Existing exact/variable packet validation is retained. Guild slots are
   bounded, fixed-width fields are terminated, summon/party names are data
   rather than format strings, and whisper/memo formatting truncates safely.
   Tests exercise every shorter prefix, invalid slots, nonterminated fields,
   literal percent characters, long text and adjacent-frame sentinels. Transport
   callback reentry and borrowed-buffer lifetime are addressed by the second
   continuation below; arbitrary application teardown inside a modal callback
   remains outside that transport guarantee.
3. **P1 — Device loss and per-frame UI cleanup.** Trace creation, partial
   failure, invalidation and restoration of all render-target textures and
   surfaces, including `D3DPOOL_DEFAULT` resources. Release owned resources
   before reset and rebuild without leaving borrowed mesh pointers dangling.
   Complete UI-list cleanup for every early return in `NewApp::RenderScene`;
   the existing head/tail fix does not prove this abort lifecycle is safe.
   Tests must cover failed begin/end/reset/restore, repeated recovery, resource
   release counts, aborted frames followed by control deletion, and insertion
   across draw layers. Client acceptance: fullscreen Alt+Tab, minimize/restore
   and resolution changes, with active effects and pending actor removal.

   **UI abort cleanup implemented; broader resource recovery pending.** A scoped
   cleanup in `NewApp::RenderScene` discards non-owning UI links on every return,
   including failed begin/end, state setup and skipped UI rendering. Container
   teardown clears links before deleting controls. A node cannot enter a second
   draw layer; removal searches its actual layer even after its layer field
   changes. Regression tests exercise failed/aborted multi-segment frames,
   cross-layer insertion, tail repair, deletion and next-frame requeue. These
   test seams do not prove all scene-transition or render-resource lifetimes.
   Render-target/default-pool ownership, borrowed meshes and gameplay recovery
   remain pending.

   The 2026-11-01 audit identified the unused `D3DPOOL_DEFAULT` targets (C-29).
   The current resource-release path clears the default-pool boundary. It keeps
   managed mesh ownership across reset (A23-01), including borrowed effect
   meshes (A21-09). Saved isolated Direct3D reset evidence and source checks
   are in the [reconciliation](../../.agents/research/client748-audit-reconciliation-2026-11-26.md#item-by-item-record).
   Integrated device-loss and scene recovery remain pending.
4. **P1 — Actor, effect and scene lifetime.** Trace delayed deletion through
   lookup, packet delivery, effect creation and final owner detachment;
   include nested effect containers, delayed actors after device recovery,
   local-player death/removal and scene changes during traversal. Verify
   item-removal lookup cannot select an actor sharing its numeric ID. Add
   regressions for packets arriving during removal, new effects after detach,
   local-player protection, item/actor ID collisions, and repeated scene
   transition/relogin/teardown. Prove the intended delayed-visibility behavior
   before changing lookup policy. Exercise owner and observer paths separately.

   **Partial lifetime correction implemented in the second continuation.**
   Final owner detachment now iterates all descendants, including nested effect
   containers and effects attached after initial retirement, without recursive
   stack consumption. ID-based deletion shares that path. Ground-item removal
   resolves only the item container, preventing an actor/item numeric-ID
   collision from deleting the actor. `TMHuman::DelayDelete` preserves the local
   field actor for HUD/resurrection/logout and rejects unavailable parent/timer/
   manager dependencies; remote and selection retirement remain enabled.
   Pure regressions cover nested/unrelated owners, subtree boundaries, a
   10,000-level tree and the local/remote/selection policy. Source-binding tests
   verify production integration, not execution of the full scene lifecycle.
   Scene transitions during traversal, repeated transition/relogin/teardown,
   owner/observer gameplay and delayed actors after device recovery remain open.
5. **P2 — Remaining loader/UI bounds and effect pressure.** Triage the audit's
   `CMesh` palette/allocation/lock handling, mesh filenames, string-table NUL
   termination, tooltip line count, guild-mark index 64, editable-list limits,
   `SText` copy/caller mutation, item-price indices, character-slot indices,
   motion/level indices, world-effect rectangle limits, optional UI pointers
   and scene casts. Keep the guild-dialog target lifetime in scope. Add focused
   malformed-input and allocation-failure regressions for each confirmed path.
   Recheck recursive skeleton traversal against the validated hierarchy limits
   without redoing the completed skin-ID fix. Measure Mana Control node count,
   emission rate and cleanup cost at bounded/unbounded FPS and with multiple
   actors; do not change native visuals as a speculative crash workaround.

   **The `SText` and bounded `CMesh` loading subtasks are implemented locally.** Constructor
   and updates prepare bounded local text without changing the caller's buffer.
   Comma grouping avoids `atoi` overflow and fixed-size temporary overflows;
   null updates also clear segmented text. Tests cover immutable literals,
   tight input buffers, grouping/zero/space behavior and long digit strings.
   The third continuation below adds mesh payload validation and transactional
   buffer/cache publication. Other loader/UI/index and effect-pressure findings
   remain pending; this does not close device recovery or mesh lifetime work.

#### Continuation validation, 2026-10-18

Classification: `MODERNIZACAO_COMPATIVEL`. No wire layout, server rule, skill
visual or runtime asset was changed by this crash-boundary continuation.
The build includes the existing dirty tree at base `de87cd8789bef3165babbdf41fe1f86bc449106a`;
passing it does not certify unrelated changes in that tree.

- `pwsh -NoProfile -File SOURCE/CLIENT/Build-Client.ps1 -Configuration Release -NoDeploy`
  completed successfully: 3,263,747 architecture checks and static assertions,
  231 socket checks, 198 isolated crash-capture checks and 56 launcher checks.
  Costume and skin-shader gates passed. Two nonblocking C4996 warnings remain
  for the existing `inet_addr` and `WSAAsyncSelect` APIs in the socket test build.
- Built candidate: `build/temporary/client-build/TMProject748/Release/WYD.exe`, SHA-256
  `8F1E95377995A6C773761D30AE5E3C5DA07A6A6AAD249CB9752CF7020DA4CAAB`.
  Matching build PDB: `build/temporary/client-build/TMProject748/Release/WYD.pdb`, SHA-256
  `6B6EAC20D68653E4258E4192DCDA6DA1A1027665BEE4DE69BED5B97ECE47C838`.
  Retain this pair for diagnostics until a later build replaces it; these paths
  are current incremental outputs, not a separately archived release.
- The candidate still depends on the current 7.48 runtime assets/configuration
  and compatible server contracts. No asset package, server binary or Go rule
  was produced by this batch. The installed `SOURCE/CLIENT/client748/WYD.exe` was
  not replaced; its observed SHA-256 is
  `4183973219F67EC0F22D29276E42541DD9793FA1EB0A54BADFF7919938F60C41`.
- State: **source corrected / automated checks passed / candidate built**.
  Installation, launcher publication, VPS update and `CLIENT_TESTED` acceptance
  are pending and were not attempted. No game was started or stopped.
- `git diff --check` passed. Repository layout validation remains blocked by
  pre-existing paths: `SOURCE/CLIENT/client748/dumps/TMProject748_STACK_OVERFLOW_AUDIT_2026-10-17.md`
  and generated output under `SOURCE/CLIENT/TMProject748/build/`. Neither was moved
  or removed as part of this correction.
- Cleanup of this continuation's generated fixtures/log was rejected by
  execution policy. No alternate deletion method was attempted. Remaining
  ignored paths: `build/temporary/client-build/tests/Release/crash-capture-tests-31336-639862375/`
  and `build/crash-boundary-hardening/`. Original dumps and current incremental
  EXE/PDB outputs were preserved.
- Next: continue render-resource/actor/effect lifetimes and the remaining P2
  bounds after the serialized transport correction below. Real Mana Control, item-drop and
  `0xC0000374` incidents remain open until matching crash/gameplay evidence
  establishes their causes; synthetic collection tests do not close them.

#### Second continuation: serialized transport and actor references, 2026-10-18

Classification: `MODERNIZACAO_COMPATIVEL`; no wire, asset, server or skill-visual
contract change. A modal window can pump another Winsock notification while a
packet handler still borrows the receive buffer. `CPSock::DispatchNetworkEvent`
now defers nested read/write/connect/close/error notifications until that
handler returns. Close/reconnect advances the stream generation, discards
queued old events and stops draining the old stream. `NewApp::OnNetworkMessage`
uses this boundary while retaining envelope validation, clock adjustment,
packet recording and scene-disconnect notification.

Production socket loopback tests exercise nested encrypted frames, close/error
notification ordering, malformed framing and reconnect while an old close is
queued. They verify stable borrowed bytes and callback depth one: **281 checks
passed**. Updated architecture and production source-binding tests passed
**3,273,759 checks plus static assertions**. An initial test compile exposed a
fixture identifier collision; the next run identified an obsolete source-order
assertion after moving the receive loop. Both tests were corrected, including
the full method signature required by the source extractor, before the passing
run. No game executable was used for these isolated tests.

The user is testing the prior Release candidate. Its EXE/PDB and the installed
runtime must not be overwritten by this continuation. The integration build
therefore uses the solution's separate Debug output, without deployment. A
Debug build is compilation evidence, not a fresh integrated Release gate or
`CLIENT_TESTED` acceptance. The original Mana Control, item-drop and real
`0xC0000374` root causes remain unconfirmed. The next isolated investigation is
render-target/default-pool and borrowed-mesh recovery, followed by the `CMesh`
loader and the remaining UI/index bounds; do not declare the audit closed.

- Integration command: MSBuild `SOURCE/CLIENT/WYDESTINY.sln /t:Build
  /p:Configuration=Debug /p:Platform=x86 /m /nologo /v:minimal`; exit 0.
  No build errors were reported. The socket test build retains the two existing
  nonblocking C4996 API warnings; those APIs were not replaced by this batch.
- Separate candidate: `build/temporary/client-build/TMProject748/Debug/WYDestiny.exe`,
  SHA-256 `6B48AA4EB471CA885822E6D31B144BB7163434EAB4330F5266D6CD426B02203C`.
  Its `WYDestiny.pdb` SHA-256 is
  `40AE4EEE55AE3DB5FD46174E91152D4CBD03B4C855726EF02CAAAED113BCBF54`.
  It depends on the existing 7.48 runtime/configuration and compatible server;
  no corresponding asset or server package was produced.
- Release EXE/PDB and installed runtime hashes were rechecked against the
  preceding receipt and remain identical. No client was started/stopped,
  installed or published; no server change/restart, commit or push occurred.
- `git diff --check` passed. The layout validator still reports the same two
  pre-existing out-of-place documentation/build paths recorded above. They and
  the previously policy-blocked cleanup targets were left untouched. This
  continuation created only current incremental outputs under `build/temporary/client-build/`;
  no new crash fixtures, staging downloads or scratch files were retained.

#### Third continuation: bounded skin-mesh loading, 2026-10-18

Classification: `MODERNIZACAO_COMPATIVEL`. This batch preserves the existing
mesh format and bounds calculation. No runtime asset, wire layout, server rule
or skill visual was changed. Native research was not reopened for this internal
memory-safety correction.

`CMesh::LoadMesh` previously trusted file palette counts while allocating only
160 bytes for names and exposing a fixed 40-entry bone binding array. Header
reads, size multiplication, GPU creation/locking and payload reads could also
fail without a complete rollback. The loader now checks the full payload size,
palette capacity, influence count, stride, triangle indices, finite positions
and cache filename before publishing a mesh. Temporary allocations and COM
buffers are owned until all reads, validation and unlocks succeed. Missing files
do not consume a cache slot. Constructor initialization and render-time binding
checks prevent rendering with an incomplete bone palette. Borrowed mesh/frame
ownership is documented; general device recovery remains pending.

- Focused Release architecture target: **3,281,408 checks plus static assertions
  passed**. Cases include every truncation before the minimum valid payload,
  palette/count/product overflow, invalid positions/indices and injected create,
  lock, read, validation and unlock failures. COM rollback and lock/unlock balance
  are checked with test buffers; these are not real device-loss tests.
- The same production validation helpers accepted **all 1,596 current `.msh`
  runtime files**. This establishes compatibility for the checked payload,
  position, palette and index constraints, not visual or animation acceptance.
  Source-binding tests verify integration before allocation/cache publication
  and missing-bone checks before rendering.
- Debug solution integration build passed (MSBuild, Debug/x86, exit 0); no
  errors or warnings were reported by that incremental build. Its current
  `build/temporary/client-build/TMProject748/Debug/WYDestiny.exe` SHA-256 is
  `6E9354A24C48FD675BB1F6C671DF8F6BD771BC154E1B7F0AC9FE8641FF3BCCC8`;
  matching `WYDestiny.pdb` SHA-256 is
  `800232109AA6D2D3198BF47396302AB1680E310F7F603729980885FF96DCC7D7`.
  These incremental outputs supersede the second continuation's Debug pair;
  the earlier hashes are historical, not an archived candidate. Runtime assets,
  configuration and compatible server dependencies are unchanged.
- The first continuation's Release EXE/PDB and installed runtime hashes were
  rechecked and remain unchanged. No client was installed, started or stopped;
  no publication, VPS change, restart, commit or push was attempted.
- No new scratch files or fixtures were retained. Existing policy-blocked
  cleanup targets and user-provided audit/dump files remain untouched.
- `git diff --check` passed. Layout validation exited 1 on the same pre-existing
  misplaced audit and generated `SOURCE/CLIENT/TMProject748/build/` paths recorded
  above; neither was removed or relocated by this batch.

State: **source corrected / focused checks passed / separate Debug built**.
The original Mana Control, item-drop and `0xC0000374` causes remain unconfirmed.
Next: transactional render-resource recovery and borrowed-mesh/scene lifetime,
then the remaining UI/index bounds and measured effect pressure. A fresh
integrated Release gate and scenario-specific gameplay tests remain required
before accepting these newer source batches in the user's runtime.

#### Completion and release gates

- For each batch: demonstrate the failing boundary with a focused regression,
  apply the smallest correction, then run the affected tests/target. Run one
  integrated Release build after the executable batch, not after every edit;
  broaden checks only when changed dependencies or failures require it.
- Preserve the exact candidate EXE/PDB pair before replacing build outputs.
  Record its hashes and dependencies. If a real heap failure remains, collect
  its dump and logs; consider an isolated diagnostic build or scoped heap
  instrumentation to catch the first invalid write. Do not enable global
  instrumentation or claim root-cause closure from a synthetic status test.
- Keep source completion, automated checks, built candidate, local installation,
  launcher publication, active VPS release and gameplay acceptance separate.
  Installation, client interruption, publication/restart and commit/push need
  their own authorized scope. Do not repeat already valid capture tests or
  deploy merely to update this plan.
- Gameplay acceptance must identify the executable and scenario: Mana Control
  by icon/right-click and shortcut, drag/swap/drop, long text/party/summon,
  minimap reload, device recovery, actor removal, relogin and orderly exit.
  A clean session is not proof that every historical crash is fixed. Close
  each incident only with evidence specific to its original reproduction.

## Field camera distance, 2026-11-08

Classification: `MODERNIZACAO_COMPATIVEL`. Published revision 104 includes
the Help update and this camera adjustment. Client acceptance remains pending.

Field entry and the normal camera preset now use distance 22, previously 20.
The mouse wheel permits distance 24, previously 20. These values increase the
default distance by 10% and the maximum by 20%. The entry animation ends at 22.
Dungeon transitions retain the new maximum and synchronize the target distance.
The alternate presets, camera angles, wheel direction and near limits retain
their existing values.

Fixed terrain bounds and both ground cursor queries add one tile ring at
distance 22 and two at 24. Each tile spans two world units. Existing terrain
clamps remain in use. Terrain paths that already follow camera distance and
the existing zoom-dependent fog adjustment also follow the new distance.
The server still publishes entities within 32 cells on each axis; packet,
combat and interaction rules have no changes.

`STATICALLY VERIFIED`: field initialization, preset selection, entry animation,
dungeon transitions, terrain bounds and ground cursor query consumers.
The existing native wheel mapping remains the input contract described below;
the new distances are a compatible tuning choice, without a native parity claim.

`AUTOMATED TESTED`: zoom progression past 20, maximum clamping, zoom return,
both camera settings, both rotation settings, mounted and unmounted near limits,
and bounded terrain padding. See the
[camera validation receipt](../../.agents/research/zoom-camera-20261108.json)
for build results and artifact identity.

`CLIENT-TESTED`: pending. Check field entry, wheel zoom, camera preset cycling,
mounted movement, map and dungeon transitions, ground clicks near screen edges,
terrain seams and fog at supported aspect ratios. Measure frame time with the
larger view before publication.

Ordinary camera shake applies the same damped sine offset to both base
angles. Sample effect age with signed tick differences so a clock
correction retains the effect and a natural wrap preserves elapsed time.
The entry transition reaches its preset at three seconds. It retires
after five seconds. Ordinary shake retires after one second.
[Original waveform evidence](../../.agents/research/client748/flows/world/camera-earthquake-waveform.md)

### Terrain coverage at extended zoom, 2026-12-09

The field draws a wider terrain window above camera distance 20. At the
default zoom, neighbor preload starts within 30 units of a sector edge.
At maximum zoom, it starts within 36 units. Ground picking and sector
switches keep their existing distances. The two active slots retain the
current sector and one neighbor. Corner selection keeps the loaded neighbor
until the other edge is clearly closer.

Unlisted neighbors need both their terrain (`.trn`) and object (`.dat`)
files. The explicit map links still use their existing flags. For actual
map boundaries, terrain ends at the last available sector.
[Validation and visual check](../bug-register.md#distant-field-terrain-and-monster-wake-range-2026-12-09)

### Outdoor draw distance, 2026-12-10

`MODERNIZACAO_COMPATIVEL`. In ordinary outdoor gameplay, fog starts 24 world
units beyond the legacy profile and ends 32 units beyond it. The far clip is 115.
The terrain window uses a minimum radius of 38 tiles and starts looking for a
neighbor within 64 world units of each sector edge. Dungeon and underwater
views keep their existing bounds. Camera zoom and ground picking keep their
existing distances. The outdoor settings affect terrain and scenery; actor
publication still uses the channel's existing visibility range.

The repeated Armia capture identified a separate depth limit. The sky dome
extends about 50 world units from the camera at its outdoor scale. Its DX11
pass inherited depth writes and could hide ground behind that radius. Project
the dome onto the far plane and test depth without writing it. This keeps the
sky behind terrain and scenery in either draw order. The login scene is the
exception: it keeps the native dome depth, because its shorter fog would show the
ground beyond the dome as a dark band.

From client revision 16, the field fog uses the `Horizon` color of the sky state,
not the native sky color. The scene does not draw ground past the fog end, and
far scenery dissolves in the last 30% of the fog range, but not under water. The sky takes the fog
color from the camera height down. The rules apply to each region with an open sky
(`terrain_region::HasOpenSky`), which includes the desert. On 2026-12-27 both
clients showed the same rain sky from the same camera. The native fog is nearer,
and its rain covers a smaller area with fewer drops.

The scene also draws the nearest side blocks and the diagonal block that the
attached pair does not contain. These background blocks are for display only:
collision, height, picking and the minimap ignore them. A block loads when the
player is less than 64 units from it, one block per frame, and stays until 72
units. The scene keeps three blocks. When they are in use, a new block replaces the
farthest one only when it is 4 units nearer, so a step across the center loads nothing. A closed side, a dungeon block or a missing file is not shown. The diagonal
block needs both adjacent blocks; without one, its cut side shows in the air. The attach
step takes a background block instead of loading it again. Released blocks go to
the `FieldCache`.

### Field scenery visibility, 2026-12-10

`MODERNIZACAO_COMPATIVEL`. Test a static field mesh against the view frustum
with the same translation, rotation, and scale used for its DX11 draw.
Reject a mesh when all its bounds are outside one clip plane or beyond
the end of active fog. Keep the cell's objects as independent siblings so
one skipped draw cannot hide a wall or fountain in the same cell.
Keep camera keys for legacy updates and specialized effects that still use them.
[Regression and in-game check](../bug-register.md#field-scenery-disappears-when-the-camera-turns-2026-12-10)

#### Field vegetation visibility, 2026-12-20

`MODERNIZACAO_COMPATIVEL`. Cull animated field vegetation with its DX11 skin
bounds, the active view, and the existing distance limit. Update animation
after the draw passes those checks. Keep the existing leaf opacity curve.
[Regression and acceptance](../bug-register.md#december-20-client-visual-follow-up)

## Input on release and deactivation

Only right-click inventory actions set the right-button latch. Clear it on a
native right-button release or a successful mouse sample with the button up.
A failed sample preserves the latch. Keyboard and confirmation item actions
use the existing item timer.

Clear held keys, mouse state, and modifiers when the window deactivates.
Dispatch only fresh presses to the scene's key-down handler. Keep accelerator
dispatch and IME composition separate from character input.
Reject key indices outside the virtual key table before reading press state.

The game window receives typed and IME result characters as UTF-16. Convert
each exact Windows-1252 character before scene dispatch. Ignore characters
that require a replacement. At the edit limit, preserve the stored text and
IME draft. Outside composition, Backspace removes one stored byte. Keep the
existing byte limits and validation for names, passwords, and chat.

## Confirmation keyboard focus

Route keyboard input to the active message box in both keyboard modes.
Use the same modal priority for mouse and keyboard. Keep the editor focus
while the box is open. An explicitly cleared or hidden editor receives no input.

Enter and Y confirm. N and Escape cancel boxes that have a Cancel button.
Ignore held-key repeats in the box. Include the field restrictions for Enter
on trade and challenge invitations. Escape dismisses an OK-only notice
locally when the box has no action listener. Keep the previous editor focus.

Cancel the field quantity prompt before closing a background panel. A held
Escape key must not close the next window. Escape, Cancel, and owner closure
use the same routine. It clears the edit, its focus, and the prompt selection.
It restores a live split or price highlight. It keeps the tint of a published
offer. Restore continuous chat focus only when its editor is visible and no
other editor has focus.

### Portal selection and item panels

Opening the portal list hides the skill panel when present. The portal list
remains available with the skill panel absent. Read one ten-row page from
the localized portal table each time the selection opens. Match the row
coordinates to the ordered destinations for items 3432 through 3437 in
`data/content/volatiles.json`. Keep the route table in `TravelSelection.h`
and all localized tables aligned with those choices. A failed read or
insufficient capacity clears the list, hides the panel and blocks confirmation.
Show hunting coordinates under `X / Y` in both locales. Use left-click to
select a row. Consume the right-button release that can follow inventory open.

The active gold or price editor owns the mouse for the entire event. Clicks
outside the editor cannot reach a field target while that editor is open.

Open a competing item panel through its existing owner. Close a visible portal
selector and discard its unconfirmed scroll or flight selection without sending
an action. The countdown retains an already confirmed scroll. Handle Escape
and the close button through the same selection cleanup.
Close the selection on local death and reject confirmation while dead.

## Server clock corrections

`TimerManager` seeds the estimated server clock before publishing its shared
pointer. Login and field packets synchronize that estimate.

Instance countdown, skill cooldowns, automatic buffs, and send cadence share
the elapsed-time calculation in `SceneCountdown.h`. Queued movement and
physical attack retry use the same calculation. It preserves positive
elapsed time through wrap and treats a backward correction under 6,000 ms
as zero elapsed time.
[Timer checks](../bug-register.md#server-clock-correction-follow-up-2026-12-09)

## Field shortcuts and chat submission

Send the Insert time request only in the field. Character selection processes
the key through its UI handler.

Route chat edit events only when the field editor is bound. For party chat,
require a party list with at least one entry. Alternate inventory and character
close events update their toggle only when both controls exist. Keep the
current focus if the message-list panel is absent.

Keep a chat draft while the IME composes text or transport rejects a message.
Clear committed text after a local command succeeds or transport accepts it.
Update local chat rows only after acceptance for immediate sends. Keep the
typed history. Show `r` and `re` as literal names because the server uses
literal lookup for both. For delayed `king` and `relo` commands,
keep one draft per command. Clear its text only after transport acceptance,
with a matching editor and no active IME composition. After `relo`, Chat
Mode keeps the editor visible. Shortcut Mode closes the editor if it owns
focus and no confirmation is active. Keep the shared chat bar and history
visible.

Count the sender and recipient prefix once against the 55-byte first row
of an outgoing whisper. Put the remaining body on a second row. Keep a
double-byte pair together at the split.

Use the same close behavior for Enter on an empty field chat editor. A held
Enter does not reopen it. The next press opens the editor in Shortcut Mode.
Keep Enter with the active confirmation or other text editor.

Find the slash-command name at its actual position in the edit buffer.
Keep the bytes after the first separator as the message body. A name with
no body still requests character information. Start the client `/relo`
countdown only for a single nonempty target of at most 15 bytes. An invalid
submission keeps the current draft and any earlier countdown. The current
Go command dispatcher has no relocation handler for `/relo`.

### Guild declaration menu

Control 817 appears in the guild submenu for a leader targeting a different
valid guild. Recheck eligibility before opening and confirming the prompt.
The confirmation uses the selected guild ID and the existing `0xE0E` packet.
The server verifies leadership and persists a successful declaration.
A declaration prompt requires a nonzero target because `0` requests cancellation.
The invite submenu hides the declaration control before showing rank choices.

## Input and layout review, 2026-10-10

This batch reviews the current dirty tree, not only the last published commit.
The native Character bindings, uniform UI scaling, minimap transformations and
selected-direction zoom correction were already present; they are not new work
from this review. Automated checks do not establish that every native control
is populated, clickable or visually aligned in the installed executable.

Corrections in this batch (`MODERNIZACAO_COMPATIVEL`, no wire/asset change):

- `EventTranslator` initializes mouse/button/control-modifier state and clears
  movement deltas before polling. A failed DirectInput read discards the sample,
  tries reacquisition once per frame and cannot repeat the preceding wheel or
  rotation movement. Camera processing consumes a successful sample only once
  and checks the scene/camera lifetime before dereferencing. This restores the
  successful-read gate in the existing native `FUN_004aec3d` evidence while
  avoiding an unbounded acquisition loop.
- `CameraZoomDistance` isolates the existing direction correction for behavior
  tests: both camera settings, both rotation settings, near/far limits, large
  scroll deltas and stationary input. Failed polling and recovery exercise the
  production polling helper with a fake device, not a connected physical mouse.
- The Party button hint is positioned from its width instead of accumulating
  an X offset every time `PositionCompatPartyPanel` runs. The first placement
  remains unchanged. Tests cover repeated placement at five UI scales.
- `ClientSettings` accepts complete Auto/numeric values with whitespace or
  trailing comments, rejecting suffix junk, overflow and non-finite scales.
  A rejected line preserves the preceding valid value. This is the modern
  options parser; native `config.txt` and RC binary formats are unchanged.

Validation: `ArchitectureTests` passed 1,152,749 checks and static assertions;
`SocketReceiveTests` passed 231 checks. The Release client build passed via
`pwsh -NoProfile -ExecutionPolicy Bypass -File SOURCE/CLIENT/Build-Client.ps1 -NoDeploy`.
Asset/shader gates also passed. The socket test build still reports the existing
`inet_addr` and `WSAAsyncSelect` deprecation warnings. Status is `STATICALLY
VERIFIED` and `AUTOMATED TESTED`, not `CLIENT-TESTED`. Only the build artifact
was produced; the installed `client748/project.exe` was not replaced.

Changed files: new `internal/core/CameraInput.h`; existing
`internal/core/{EventTranslator.cpp,EventTranslator.h,ClientSettings.h,UiLayout.h}`,
`internal/app/scenes/TMFieldSceneUI.cpp`, `TMProject748.vcxproj` and
`tests/{ClientSettingsTests.cpp,UiModeContractTests.cpp,FieldViewContractTests.cpp}`
under `SOURCE/CLIENT/TMProject748/`, plus this document and the UI evidence record.
No files were removed. Repository layout/local links and research schema passed;
`git diff --check` found no whitespace errors. Pre-existing edits were preserved.

Remaining acceptance/research boundaries:

- Execute scroll in both directions, near/far limits, Alt+Tab recovery and
  middle-button rotation in the built client. Verify the deliberate existing
  direction correction with `CAMERAVIEW`/`CAMERAROTATE` combinations.
- Reopen Party repeatedly and hover its hint at 800x600, 1024x768 and a
  widescreen resolution; inspect Character fields, Inventory, modal placement
  and hitboxes at automatic and fixed scales. Prior captures do not validate
  this batch.
- RC structural preflight, unsafe geometry, texture-set references and
  control-tree allocation-failure rollback are covered by the follow-ups
  below. Indexed-caption bounds, startup failures and the three shipped Scene2
  caption tables are also covered. The font-upload continuation covers texture
  failures and RC button/text caption rejection. The GDI follow-up covers
  transactional font creation, partial cleanup and repeated restore/release.
  The device-restore follow-up covers failed state submissions, cache retries,
  texture-binding invalidation and required restore-result propagation.
  Actual Direct3D reset, other graphics-resource failures, visual geometry acceptance and captions
  outside these resources remain pending.
  The IME candidate layout has been adapted;
  its remaining runtime gates are recorded in the
  [UI evidence record](../../.agents/research/client748/flows/ui/field-ui-scale-and-anchors.md).
- War letters, alternate mix and account transfer retain their existing
  incomplete-integration status. This batch does not implement those flows or
  claim exhaustive native-client parity.

### IME candidate layout follow-up, 2026-10-10

Native `FUN_00493e70` creates one candidate row at `(28, H - 20)`, sized
`300x16`, widened to 350 below a physical viewport width of 800. The source
already formatted candidates into one line, but still constructed the later
client's ten narrow rows on the right. `TMScene` now creates only the first
row, starts it hidden and registers it with the existing control container.
The spare pointers remain null and their consumers already check for null.

`ImeCandidateLayout` preserves the native mode-2 geometry at scale 1
(`PARIDADE_NATIVA`) and applies the existing uniform-scale product policy at
other scales (`MODERNIZACAO_COMPATIVEL`). Native PE constants and constructor
arguments are recorded in the UI evidence linked above; the prior X = 30
documentation was corrected to the proven value 28.

`UiModeContractTests` adds 164 checks for geometry, viewport thresholds,
scaling and production bindings. `ArchitectureTests` passed 1,153,253 checks
and static assertions. Live CJK IME rendering, paging, focus and composition
remain pending; these checks do not establish `CLIENT_TESTED`. No assets,
wire contracts or server behavior were changed. The changed source files are
`internal/core/UiLayout.h`, `internal/app/scenes/TMScene.cpp` and
`tests/UiModeContractTests.cpp`; no files were removed.

### RC parser follow-up, 2026-10-10

Classification: `MODERNIZACAO_COMPATIVEL`. Record sizes, control IDs, native
resource bytes and packet contracts are unchanged. This batch does not add a
new native widget or claim that all native functions are implemented.

- `ResolveRCBinaryPath` replaces unchecked suffix arithmetic. Null, short,
  extensionless and oversized paths fail without writing outside the buffer.
  Directory underscores no longer remove characters from the scene name. The
  existing optional three-character filename suffix remains supported.
- `ValidateRCStream` checks every tag and payload before `ReadRCBin` constructs
  any controls. It rejects empty/truncated resources, unknown record types,
  absent or forward parents, invalid indexed captions, unterminated inline
  captions and editable-text limits outside the actual 256-byte destination.
  The input is held read-only with write sharing denied during validation and
  construction. Failure logs the file, byte offset, control and reason.
- Existing parents and compatibility aliases remain accepted. Duplicate raw
  IDs are deliberately retained: the shipped FieldScene2 and SelCharScene2
  files contain duplicates, and exact-ID-first lookup is existing behavior.
  A missing parent no longer silently creates an unattached control from a
  malformed resource. This batch supplied preflight protection; the later
  construction continuation adds allocation-failure rollback. Rendering-resource
  failure handling remains outside both batches.

Validation: `ArchitectureTests` passed **1,153,089 checks**, including 340 new
checks since the input/layout batch, all nine supported RC record types in
both caption layouts, rejection cases, stream-position restoration, aliases,
duplicates and the actual FieldScene2/SelCharScene2/SelServerScene2 files.
Source-binding checks require preflight before control dispatch. One test-only
unsafe-copy warning was fixed before the passing run. The incremental Release
solution build passed without new warnings; the earlier socket and asset gates
remain applicable because their code and inputs were unchanged.

Commands: MSBuild `tests/ArchitectureTests.vcxproj /t:Build
/p:Configuration=Release /p:Platform=Win32`, `ArchitectureTests.exe`, and
MSBuild `SOURCE/CLIENT/WYDESTINY.sln /t:Build /p:Configuration=Release
/p:Platform=x86`. No deployment or client execution was performed. Status:
`STATICALLY VERIFIED`, `AUTOMATED TESTED`, and `BUILD_VERIFIED`; not
`CLIENT-TESTED`.

Changed files in this follow-up: `internal/ui/UIBinary.h`,
`internal/app/scenes/TMSceneResources.cpp`, new `tests/UIBinaryTests.cpp`,
`tests/{ArchitectureTests.vcxproj,PacketViewTests.cpp,SceneDisconnectContractTests.cpp}`
under `SOURCE/CLIENT/TMProject748/`, and this document. No files were removed.

### RC geometry preflight continuation, 2026-10-11

Classification: `MODERNIZACAO_COMPATIVEL`. The RC record ABI, identifiers,
resource bytes and supported control types are unchanged. No native function
or packet contract is added by this internal loader hardening.

`ValidateRCStream` now rejects negative width/height for all nine record
types before widget construction. Grids additionally require positive cell
counts and extents, a signed-int-safe rows-by-columns product, and array byte
sizes representable by the target's `size_t`. The live loader supplies
`sizeof(GeomControl)` rather than assuming a renderer structure size; both
the render-cell array and the integer occupancy array are checked. Lists
require nonnegative capacity, a positive visible-row count and nonzero
height, preventing the actual divisors in their rendering and hit testing
from becoming zero. Existing list capacity clamping remains unchanged.

Coordinates are not restricted to the viewport, passive zero-sized controls
remain legal, and an empty list can retain its visible-row layout. These are
not arbitrary geometry normalization rules or evidence of visual parity.
The existing whole-file preflight still restores the stream position and
rejects malformed input before creating any controls.

Tests exercise both indexed and inline-caption layouts, all nine record
types, negative sizes, zero divisors, signed multiplication overflow,
allocation byte-size boundaries, offscreen placement and retained list
clamping. The newly rejected geometry cases failed against the preceding
implementation. The shipped FieldScene2, SelCharScene2 and SelServerScene2
fixtures still pass. A production binding check requires the renderer cell
size to be supplied before control dispatch.

Changed files: `internal/ui/UIBinary.h`,
`internal/app/scenes/TMSceneResources.cpp`, `tests/UIBinaryTests.cpp` and
`tests/SceneDisconnectContractTests.cpp` under `SOURCE/CLIENT/TMProject748/`,
plus this document. No files were removed. Existing dirty-tree work remains
preserved. Validation commands are MSBuild
`tests/ArchitectureTests.vcxproj /t:Build /p:Configuration=Release
/p:Platform=Win32`, `ArchitectureTests.exe`, and MSBuild
`SOURCE/CLIENT/WYDESTINY.sln /t:Build /p:Configuration=Release /p:Platform=x86`.

The focused suite passed 1,153,490 checks and static assertions, including 196
new checks in this batch. Repository layout/local links passed with 186
documents indexed; the scoped whitespace and English-text checks passed.
The incremental Release build passed without new warnings. Only the build artifact was updated;
there was no deployment or client execution. Status is `STATICALLY VERIFIED`,
`AUTOMATED TESTED` and `BUILD_VERIFIED`, not `CLIENT-TESTED`. Geometry checks
do not guarantee available heap memory; the following continuation covers
control-tree rollback when construction fails. Live visual acceptance remains
pending.

### RC construction rollback continuation, 2026-10-11

Classification: `MODERNIZACAO_COMPATIVEL`. RC bytes, IDs, caption layouts,
widget order and packet contracts are unchanged. This is internal loader
recovery, not a new native feature or a claim of exhaustive client parity.

`ReadRCBin` now owns its file handle for the entire preflight/construction
scope. Before creating controls, `RCControlTransaction` snapshots the child
heads of the existing tree. RC loading only prepends children and never
removes or reparents existing nodes: on an early return or allocation exception,
the checkpoint deletes newly attached subtrees while retaining old controls,
sibling order and backlinks. Rollback allocates no memory. Only successful
completion commits the new controls; failure to allocate the checkpoint itself
leaves the tree untouched.

All nine RC helpers retain a local control owner until parent attachment
succeeds. Grid occupancy/render arrays, button font/tooltip and the container's
cursor/root retain local ownership across successive allocations. Scrollbar
panels become owned tree children immediately, in the original insertion order.
Panel/progress-bar destruction also tolerates a null current scene during
unwinding. The shared font-buffer loader owns its asset handle through allocation
and complete reads (see the font-upload continuation). Existing successfully allocated font-cache data remains
shared; the transaction covers control-tree construction, not all scene state.

Tests add 106 checks using the production transaction template with an intrusive
tree fixture: empty/populated roots, nested parents, each construction-failure
boundary, checkpoint-allocation failures, successful commits and a failed later
load preserving an earlier commit. Live source-binding checks require the
checkpoint, commit, file owner, all nine helper owners and constructor cleanup
paths. These are simulated allocation/read-failure boundaries and source
bindings, not fault injection into actual DirectX widget constructors.

The focused suite passed **1,153,596 checks** and static assertions. The
incremental Release solution build passed without new warnings. Repository
layout/local links passed with 186 documents indexed; scoped whitespace and
English-text checks passed. Commands:
MSBuild `tests/ArchitectureTests.vcxproj /t:Build /p:Configuration=Release
/p:Platform=Win32`, `ArchitectureTests.exe`, and MSBuild
`SOURCE/CLIENT/WYDESTINY.sln /t:Build /p:Configuration=Release /p:Platform=x86`.
Only the ignored build artifact was updated; the installed `project.exe` was
not overwritten and the client was not launched. Status: `STATICALLY VERIFIED`,
`AUTOMATED TESTED`, `BUILD_VERIFIED`; not `CLIENT-TESTED`. Existing renderer/font
paths that signal failure through return values or HRESULTs do not become
transactional through exception handling. The font-upload continuation below
covers font texture return/HRESULT failures; other graphics-resource failures
and live visual acceptance remain pending.

Changed files under `SOURCE/CLIENT/TMProject748/`: new
`internal/ui/RCControlTransaction.h`, `internal/app/scenes/TMSceneResources.cpp`,
`internal/ui/{SGrid.cpp,SControlContainer.cpp}`,
`internal/ui/controls/{SButton.cpp,SScrollBar.cpp,SPanel.cpp,SProgressBar.cpp}`,
`internal/platform/windows/TMFont2.cpp`,
`tests/{UIBinaryTests.cpp,SceneDisconnectContractTests.cpp}`, plus this document.
No files were removed; other dirty-tree work was preserved.

### Indexed-caption loading continuation, 2026-10-11

Classification: `MODERNIZACAO_COMPATIVEL`. Resource bytes, string IDs, inline
caption layouts and wire contracts are unchanged. No new captions were invented
for controls whose text is intentionally empty or supplied dynamically.

Two loader gaps were corrected:

- `ReadUIString` now propagates the transactional table loader's result.
  Startup reports a missing/invalid `UIString.txt` and stops before device/scene
  construction instead of continuing with an empty table.
- RC preflight and caption copying now use the actual 500-row `g_UIString`
  array. The unrelated `MAX_STRING` message-table limit is 2000 and previously
  admitted out-of-bounds caption reads. The production copy helper rejects
  negative/out-of-range indexes, missing nonzero rows and unterminated rows
  without modifying the destination. Index zero retains its intentional blank
  caption; bounded truncation remains supported. A construction-time rejection
  uses the existing RC transaction to unwind newly attached controls.

The current `FieldScene2`, `SelCharScene2` and `SelServerScene2` contain 709,
85 and 22 complete records, respectively. Every button/text index resolves in
the shipped UI table; there are no missing nonzero caption rows in these three
resources. A durable test loads the real table and walks all three binary files
through the production caption-copy helper. This does not prove later-version
widgets, inline captions, dynamic labels, rendering or visual placement.

The focused suite adds 505 checks and passes **1,154,101 checks**, including
static assertions. It covers the actual table boundary (including indexes 500
and 1999), blank/dynamic rows, absent/unterminated captions, short destinations,
missing/empty table files, unchanged destination state after rejection, all
shipped Scene2 references and source bindings for startup failure propagation.
Startup bindings are not execution of the GUI failure path.

Validation commands: MSBuild `tests/ArchitectureTests.vcxproj /t:Build
/p:Configuration=Release /p:Platform=Win32`, `ArchitectureTests.exe`, MSBuild
`SOURCE/CLIENT/WYDESTINY.sln /t:Build /p:Configuration=Release /p:Platform=x86`,
and `tools/repository/Test-RepositoryLayout.ps1`. The incremental Release build
passed without new warnings; layout/local links passed with 186 documents
indexed. Scoped English-text and whitespace checks passed. Status:
`STATICALLY VERIFIED`, `AUTOMATED TESTED`, `BUILD_VERIFIED`; not `CLIENT-TESTED`.

Changed files under `SOURCE/CLIENT/TMProject748/`:
`internal/ui/UIBinary.h`, `internal/core/{Basedef.cpp,Basedef.h}`,
`internal/app/scenes/{NewApp.cpp,TMSceneResources.cpp}` and
`tests/{UIBinaryTests.cpp,SceneDisconnectContractTests.cpp}`, plus this document.
No files or assets were removed. Installed `client748/project.exe` was not
overwritten and the client was not launched. Visual acceptance remains pending.

### Font texture failure continuation, 2026-10-11

Classification: `MODERNIZACAO_COMPATIVEL`. String IDs, wrapping limits, RC
layouts, texture format and packet contracts are unchanged. No native asset
or historical executable was modified. This is failure handling, not evidence
of visual parity or a fix for every missing in-game label.

`TMFont2::SetText` now rejects missing device/GDI resources and invalid mask
extents before rasterization. It checks GDI results, uses a valid black brush,
and supplies the explicit length of the non-terminated space buffer instead of
reading beyond it with `strlen`. Both texture-creation paths check their
HRESULT and release partial/failed textures. The production `UploadMask` helper
checks level format/extent, lock status, bits, positive pitch, row capacity and
pitched extent overflow before writing. A successful lock is unlocked exactly
once, including malformed results; a failed lock is never written or unlocked.
Unlock failure propagates and discards the texture. `Render` stops after a failed
retry instead of drawing an absent or incomplete texture.

The shared font seed loader owns its file handle throughout allocation and
reading. Missing, prefix-only and incomplete reads do not publish cache bytes
or length. The existing four-byte prefix skip, binary payload and 18-byte TGA
trailer area are preserved; previously uninitialized trailer padding is zeroed.
This loader does not validate TGA encoding: that remains the D3DX loader's role.

RC button/text construction checks nonempty caption texture readiness before
attachment, including button alternate text. Failure returns while the local
widget owner and existing RC tree checkpoint can unwind new controls. Empty
captions remain valid. Nonvirtual readiness methods add no instance fields or
virtual-table entries. Deferred editable-text rendering and other widget
graphics-resource failure paths are not covered by these two RC checks.

The focused suite passes **1,154,550 checks** and static assertions, adding 449
checks. It exercises the production upload helper with a simulated texture API:
all 256 alpha inputs, padded rows and guards, null/invalid/overflowing extents,
description failures, incompatible format/dimensions, failed and malformed
locks, unlock rejection, retry and partial-row uploads. Seed tests cover missing
and truncated files, retained prior state, binary payload/trailer preservation
and byte-identical loading of the real runtime `UI/minimap.wyt`. Source bindings
check production calls and RC rejection placement. These are not actual GDI or
Direct3D driver fault injection, nor execution of a widget failure in the GUI.

Commands: MSBuild `tests/ArchitectureTests.vcxproj /t:Build
/p:Configuration=Release /p:Platform=Win32`, `ArchitectureTests.exe`, MSBuild
`SOURCE/CLIENT/WYDESTINY.sln /t:Build /p:Configuration=Release /p:Platform=x86`,
and `tools/repository/Test-RepositoryLayout.ps1`. The incremental Release build
passed without new warnings. Status: `STATICALLY VERIFIED`, `AUTOMATED TESTED`,
`BUILD_VERIFIED`; not `CLIENT-TESTED`. No installation or client launch occurred.
GDI creation/cleanup coverage was subsequently added by the follow-up below.
Actual Direct3D reset, other widget/resource failures and live visual acceptance
remain pending.

Changed files under `SOURCE/CLIENT/TMProject748/`: new
`internal/platform/windows/FontTextureUpload.h` and
`tests/FontTextureUploadTests.cpp`; updated
`internal/platform/windows/{TMFont2.cpp,TMFont2.h}`,
`internal/ui/controls/{SText.h,SButton.h}`, `internal/app/scenes/TMSceneResources.cpp`,
`tests/{SceneDisconnectContractTests.cpp,PacketViewTests.cpp,ArchitectureTests.vcxproj}`
and `TMProject748.vcxproj`, plus this document. No files were removed; other
dirty-tree work was preserved.

### Font raster width

Measure each Windows-1252 run before drawing its mask. Keep the shared bitmap
when the run fits. Use a temporary wider bitmap when it does not fit. Select
the original bitmap again before releasing the temporary one.

Use the uploaded width for texture coordinates. Keep the existing glyph size,
line breaks, caption bounds, and sampler. The wider raster adds memory only to
labels that need it.

### Font GDI lifecycle follow-up, 2026-10-11

Classification: `MODERNIZACAO_COMPATIVEL`. The top-down square 32-bit DIB,
font height/weight/face, `CreateFontA` flags, white text and black background
are preserved. No wire, instance layout, native asset or historical binary
was changed; existing successful-path evidence was reused.

Font resources are now created locally and published only after the DC,
bitmap/storage, font, both selections and both colors succeed. Failure rolls
back partial ownership; cleanup deletes the DC before its selected objects.
Every invalidation clears the pixel view and DIB metadata. If cleanup itself
fails, unreleased handles remain owned for a later retry, without being treated
as a usable font cache. Failed old cleanup prevents replacement allocations.
Finalization also cleans partial initialization state when the base restored
flag was never set, and guards gamma operations against a missing device,
application, window or window DC.

`RestoreDeviceObjects` now returns the actual failed sprite HRESULT instead of
`S_OK`, rejects a missing device and propagates `GetDeviceCaps` failure. GDI
creation failure returns `E_FAIL`, allowing the existing base restore/reset
caller to invalidate partial device objects. The font configuration reader
bounds the 128-byte face and rejects numeric overflow while retaining the
legacy first-token face and nonpositive-weight fallback. Missing files keep
the existing default-face/current-weight behavior.

The focused suite passes **1,154,804 checks** and static assertions, adding 254
checks. Failure-injection tests exercise each creation/selection/color boundary,
bitmap-without-storage, invalid extents, complete/partial caches, cleanup order,
repeated invalidation, retry and failures during cleanup/rollback. Configuration
tests cover empty/truncated input, first-token faces, oversized faces, malformed
weights, overflow and fallback. Sixteen real Win32 GDI create/release cycles
verify bitmap storage, selected objects, colors and top-down row order using
an off-screen pixel write. `GetObject` reports a normalized height on this
machine; the row-order assertion uses actual GDI coordinates rather than
assuming that the returned header retains a negative height.

Commands: MSBuild `tests/ArchitectureTests.vcxproj /t:Build
/p:Configuration=Release /p:Platform=Win32`, `ArchitectureTests.exe`, MSBuild
`SOURCE/CLIENT/WYDESTINY.sln /t:Build /p:Configuration=Release /p:Platform=x86`,
and `tools/repository/Test-RepositoryLayout.ps1`. The incremental Release build
passed without new warnings. Status: `STATICALLY VERIFIED`, `AUTOMATED TESTED`,
`BUILD_VERIFIED`; not `CLIENT-TESTED`. No installation, window or game launch
occurred. Real GDI resource tests are not Direct3D driver fault injection or a
device-loss/reset run. The ignored font-reset, world-transform and
vertex-shader initialization results are covered by the device-restore
follow-up below. Other widget/resource failures remain separate follow-ups.
Live UI acceptance remains pending under
the existing restriction on visual client testing.

Changed files under `SOURCE/CLIENT/TMProject748/`: new
`internal/platform/windows/FontGdiResources.h` and
`tests/FontGdiResourcesTests.cpp`; updated
`internal/platform/windows/RenderDevice.cpp`,
`tests/{PacketViewTests.cpp,ArchitectureTests.vcxproj}` and `TMProject748.vcxproj`,
plus this document. No files were removed; existing dirty-tree work was preserved.

### Direct3D restore and state-cache follow-up, 2026-10-11

Classification: `MODERNIZACAO_COMPATIVEL`. Successful state values, shader
formats/declarations, initialization order, public signatures, instance layout,
wire contracts and assets are unchanged. This internal failure-handling batch
reuses the existing rendering boundary; it makes no new native-parity claim.

The four `RenderDevice` cached setters previously published their requested
value before checking the Direct3D result. A rejected change could then be
skipped on retry. `RenderStateCache.h` publishes only accepted submissions,
preserves the last known value after rejection, and checks device/table bounds.
The existing all-bits numeric sentinel can also be a real parameter value;
such values are always submitted instead of being mistaken for a cache hit.
The helper accepts the existing unsigned 32-bit arrays without changing their
types or dimensions.

Non-owning texture bindings are forgotten before resource invalidation.
Restoration explicitly unbinds the eight cache-supported stages and publishes
each null binding only after acceptance; the previous unchecked loop also
attempted unsupported stages 8 and 9. Failed/unvisited slots remain unknown,
so even a null-binding retry reaches the device. The unknown pointer token is
comparison-only and cannot be submitted through the helper. No texture
ownership is introduced.

`DeviceRestore.h` checks normal/large font reset, world-state initialization
and vertex-shader initialization in their original order. Font HRESULTs are
preserved; the legacy integer initialization failures return `E_FAIL`.
`InitializeRenderingState` now reports failed world-transform submission.
The existing base initialization/reset caller invalidates partial objects
after a failed restore instead of setting its restored flag. Invalidation also
releases all four effect vertex declarations alongside their shaders, matching
their existing finalization ownership and avoiding loss of those references
when shaders are recreated.

The focused suite passes **1,156,871 checks** and static assertions, adding
2,067 checks. Production-helper tests cover all 256 render, 8x29 texture-stage
and 8x14 sampler cache entries, rejection/retry/cache hits, preserved accepted
values, sentinel collisions, invalid indices, missing devices, every failed
unbind slot, partial binding state, repeated unbind and pre-reset-pointer
rebinding. Table-boundary tests use a fake device, not a claim that every enum
or parameter is accepted by a real driver. Restore tests cover optional fonts,
every required-stage failure, exact HRESULTs, ordering, short-circuiting and
successful retry. Source checks bind those helpers and declaration cleanup to
the production methods. No actual Direct3D reset or driver fault injection was
performed.

Commands: MSBuild `tests/ArchitectureTests.vcxproj /t:Build
/p:Configuration=Release /p:Platform=Win32`, `ArchitectureTests.exe`, MSBuild
`SOURCE/CLIENT/WYDESTINY.sln /t:Build /p:Configuration=Release /p:Platform=x86`,
`tools/repository/Test-RepositoryLayout.ps1` and scoped `git diff --check`.
The incremental Release build passed without new warnings. Status:
`STATICALLY VERIFIED`, `AUTOMATED TESTED`, `BUILD_VERIFIED`; not
`CLIENT-TESTED`. No installation, window or game launch occurred.

The shader file/buffer allocation, short-read and partial-batch cleanup gaps
were addressed by the follow-up below. Remaining work: base-device back-buffer acquisition checks; other unchecked
viewport/render-block/font-loss calls; actual device-loss/reset and UI visual
acceptance when the existing testing restriction is lifted. Checking the
shader initializer's return does not prove that its internal error paths are
complete. Public void setters still do not propagate errors to draw callers.

Changed files under `SOURCE/CLIENT/TMProject748/`: new
`internal/platform/windows/{RenderStateCache.h,DeviceRestore.h}` and
`tests/{RenderStateCacheTests.cpp,DeviceRestoreTests.cpp}`; updated
`internal/platform/windows/{RenderDevice.cpp,RenderDeviceState.cpp}`,
`tests/{SceneDisconnectContractTests.cpp,PacketViewTests.cpp,ArchitectureTests.vcxproj}`
and `TMProject748.vcxproj`, plus this document. No files were removed; existing
dirty-tree work was preserved.

### Shader reading and resource publication follow-up, 2026-10-11

Classification: `MODERNIZACAO_COMPATIVEL`. The eight skin, four effect vertex
and six pixel shader paths, bytecode, declarations, projection register and
unsupported-pixel fallback remain unchanged. Public signatures, instance
layout, assets and wire contracts are unchanged. This internal ownership and
failure-handling work reuses the established rendering boundary; it does not
claim newly researched native parity.

`ShaderResources.h` reads shader files through a checked production helper.
It rejects failed, too short, unaligned or oversized 64-bit lengths before
allocation, checks allocation results and buffer outputs, handles segmented
reads, rejects premature EOF/read errors and unexpected trailing bytes, and
checks file closure. A stage/version-prefix and final END envelope check
precedes creation. Local ownership releases the code buffer and closes the
file on failure, including a non-null allocation output returned with a failed
HRESULT. These are file/envelope checks, not a full instruction/operand parser:
Direct3D creation retains semantic validation. Arbitrary malformed bytecode
inside an otherwise valid envelope is not proven safe by this batch.

`RenderDeviceShaders.cpp` checks device presence and capability-query results.
Readiness now requires every shader and declaration, not only slot zero.
Missing entries rebuild their whole family into locally owned arrays, keeping
previous resources intact on failure. Vertex initialization publishes both
skin and effect families only after required reads, declarations, shaders and
projection-constant submission succeed; pixel initialization similarly
publishes only a complete six-shader family. Publication releases replaced
resources, and failure releases all pending outputs. Mode flags are updated
only after successful vertex initialization. The unsupported-pixel path still
disables PS 1.1 and keeps its existing 64-pixel shadow fallback.

The focused suite passes **1,157,409 checks** and static assertions, adding
538 checks. New tests exercise the production read/ownership helper with
missing files, invalid lengths, allocation failure and invalid outputs,
segmented reads, truncated/growing files, read/close failure, wrong stage/END,
byte preservation and cleanup. All 18 required runtime shader fixtures are
accepted byte for byte; missing fixtures fail rather than skip. Batch tests
enumerate every readiness combination for the existing 8/4/6-slot families,
pending-resource failure at each position, preserved previous resources,
retry, replacement, repeated publication and final release. Source checks
bind these helpers and publication ordering to the actual initializer methods.
The failure seams use fake IO/COM-style objects, not a real graphics driver.

Commands: MSBuild `tests/ArchitectureTests.vcxproj /t:Build
/p:Configuration=Release /p:Platform=Win32`, `ArchitectureTests.exe`, MSBuild
`SOURCE/CLIENT/WYDESTINY.sln /t:Build /p:Configuration=Release /p:Platform=x86`,
`tools/repository/Test-RepositoryLayout.ps1` and scoped `git diff --check`.
The incremental Release build passed without warnings. Status:
`STATICALLY VERIFIED`, `AUTOMATED TESTED`, `BUILD_VERIFIED`; not
`CLIENT-TESTED`. No installation, window or game launch occurred.

Base-device back-buffer acquisition is addressed by the follow-up below.
Remaining work: other unchecked viewport/render-block/font-loss calls;
bytecode instruction-boundary hardening
if arbitrary shader-file corruption must be supported; actual shader startup,
device-loss/reset and UI visual acceptance after the existing testing
restriction is lifted. These checks do not close the overall compatibility
or native-function implementation effort.

Changed files under `SOURCE/CLIENT/TMProject748/`: new
`internal/platform/windows/ShaderResources.h` and `tests/ShaderResourcesTests.cpp`;
updated `internal/platform/windows/RenderDeviceShaders.cpp`,
`tests/{SceneDisconnectContractTests.cpp,PacketViewTests.cpp,ArchitectureTests.vcxproj}`
and `TMProject748.vcxproj`, plus this document. No files were removed; existing
dirty-tree work was preserved.

### Base-device back-buffer and recreation follow-up, 2026-10-11

Classification: `MODERNIZACAO_COMPATIVEL`. Checked API results and temporary
COM ownership preserve the existing rendering boundary, public signatures,
instance layout, assets and wire contracts. The existing
[screenshot evidence](../../.agents/research/client748/flows/ui/screenshot-capture.md)
is reused: Print Screen, `ScreenShot\\Capture%04d.jpg`, JPG encoding, collision
search and the requirement for an existing directory are unchanged. No new
native parity claim or catalog promotion is made.

`DeviceBackBuffer.h` initializes acquisition outputs, rejects a missing device
or a successful result without a surface, propagates failing HRESULTs and
releases every non-null surface output, including an output returned with a
failed HRESULT. Descriptions are queried into a local value and published
only on success, preserving the last valid descriptor after a partial write
or failure. Capture never invokes the encoder after failed acquisition and
releases the reference after either encoder success or failure.

`D3DDevice.cpp` uses these helpers for initialization, reset and capture.
Initialization also checks device presence and capability-query failure before
initializing scene resources. Reset cannot reach restoration or publish
restored readiness after a failed back-buffer query. Capture retains the
existing failure log. Both initialization fallback and adapter/type recreation
retain the Direct3D factory across full cleanup; previously cleanup released
the factory before `Initialize3DEnvironment()` reused it. Final teardown still
releases the retained reference. Failed device creation with a non-null output
also enters cleanup rather than leaking that output.

Validation: **1,157,976 checks PASS**, static assertions PASS, adding 567
checks. Fake surface/device tests cover successful and failed acquisition,
null outputs, partial descriptor writes, exact error propagation, preservation
and replacement of the cached descriptor, retry, missing devices, encoder
failure, scope release and refusal to overwrite an already owned reference.
Fake factory tests cover repeated retry cleanup, reference balance and final
release. Source checks bind acquisition ordering, initialization/reset failure
gates, capture format/logging and both factory-retention callers to production.
These tests do not execute the real device initialization/reset/window flow or
a graphics driver.

Commands: MSBuild `tests/ArchitectureTests.vcxproj /t:Build
/p:Configuration=Release /p:Platform=Win32`, `ArchitectureTests.exe`, MSBuild
`SOURCE/CLIENT/WYDESTINY.sln /t:Build /p:Configuration=Release /p:Platform=x86`,
`tools/repository/Test-RepositoryLayout.ps1` and scoped `git diff --check`.
The incremental Release build passed without warnings. Status:
`STATICALLY VERIFIED`, `AUTOMATED TESTED`, `BUILD_VERIFIED`; not
`CLIENT-TESTED`. No installation, window or game launch occurred.

Remaining work: ignored invalidation/font-loss HRESULTs and other unchecked
viewport/render-block calls; instruction-boundary validation inside shader
envelopes if arbitrary corruption must be supported; real driver startup,
fallback/reset and screenshot acceptance after the existing visual-testing
restriction is lifted. The legacy screenshot search at its numbering limit
is not changed or newly certified by this batch. This does not close the
overall compatibility or native-function implementation effort.

Changed files under `SOURCE/CLIENT/TMProject748/`: new
`internal/platform/windows/DeviceBackBuffer.h` and `tests/DeviceBackBufferTests.cpp`;
updated `internal/platform/windows/D3DDevice.cpp`,
`tests/{SceneDisconnectContractTests.cpp,PacketViewTests.cpp,ArchitectureTests.vcxproj}`
and `TMProject748.vcxproj`, plus this document. No files were removed; existing
dirty-tree work was preserved.

### Frame failure and recovery follow-up, 2026-10-11

Classification: `MODERNIZACAO_COMPATIVEL`. This batch changes internal failure
handling, not gameplay, packet layouts, assets, public signatures, instance
layout or the successful character-preview/control rendering order. No new
native parity claim or catalog promotion is made.

`DeviceFrame.h` gives `RenderDevice::Lock` and `Unlock` strict 0/1 results.
Previously an unexpected cooperative-level or failed-reset HRESULT could be
returned as a nonzero integer and mistaken for successful scene entry. Clear,
BeginScene, EndScene and Present failures now stop their dependent operations;
both device-lost and not-reset results schedule recovery. A recovery attempt
never opens a scene. Failed preparation/reset remains retryable, and a device
that becomes cooperative while resources remain unrestored retries reset
instead of drawing with incomplete resources. Windowed reset preparation
checks factory/adapter presence and queries the display mode into a temporary
value, preserving the prior settings/format on query failure.

`NewApp::RenderScene` checks required dependencies and uses a local scene owner
for every Lock/Unlock segment. Failed scene entry prevents world/control draw;
reported view/state-block failures abort the frame; a failed segment exit
prevents later segments/presentation. An early return closes only a scene that
was opened successfully and does not present it. The redundant application
cooperative-level check is removed so recovery belongs to the device helper.
The preview's existing placement between segments is preserved, not newly
certified by these tests. Public void viewport/state-cache setters still do
not propagate every underlying API error; those remain separate work.

Validation: **1,158,370 checks PASS**, static assertions PASS, adding 394
checks. Fake devices cover combinations of cooperative level, resource
readiness, reset preparation/reset failure, clear/begin/end/present results,
missing devices, failed-reset retry after cooperation returns, next-frame
resumption, exact scene ownership, early returns, and single presentation
across multiple segments. Source checks bind the helpers, display-mode
publication and application failure gates to production callers. These are
isolated and source-contract checks, not execution of the application loop or
a real graphics driver.

Commands: MSBuild `tests/ArchitectureTests.vcxproj /t:Build
/p:Configuration=Release /p:Platform=Win32`, `ArchitectureTests.exe`, MSBuild
`SOURCE/CLIENT/WYDESTINY.sln /t:Build /p:Configuration=Release /p:Platform=x86`,
`tools/repository/Test-RepositoryLayout.ps1` and scoped whitespace checks.
The test build initially rejected a shadowed local test variable under `/WX`;
renaming that variable resolved it. The final test and incremental Release
builds passed without warnings. Status: `STATICALLY VERIFIED`,
`AUTOMATED TESTED`, `BUILD_VERIFIED`; not `CLIENT-TESTED`. No installation,
window or game launch occurred.

Changed files under `SOURCE/CLIENT/TMProject748/`: new
`internal/platform/windows/DeviceFrame.h` and `tests/DeviceFrameTests.cpp`;
updated `internal/platform/windows/RenderDevice.cpp`,
`internal/app/scenes/NewApp.cpp`,
`tests/{SceneDisconnectContractTests.cpp,PacketViewTests.cpp,ArchitectureTests.vcxproj}`
and `TMProject748.vcxproj`, plus this document. No files were removed; existing
dirty-tree work was preserved. Remaining gates include invalidation/font-loss
failure handling, viewport/state-block API propagation, preview segmentation
and real-driver recovery acceptance once visual testing is permitted. This
batch does not close the overall development/parsing/native-function effort.

### UI texture-set follow-up, 2026-10-10

Classification: `MODERNIZACAO_COMPATIVEL`. `UI\UITextureSetList.txt` keeps its
format and content; no asset, RC resource or wire contract changed.

- `TextureManager::InitUITextureSetList` previously used one `fscanf` loop:
  an index at or above 600 was skipped without consuming its rows (the next
  header read then desynchronized), negative indices wrote before the table,
  and a block shorter than its `ItemCount` left the remaining entries
  uninitialized. It now reads the whole file and installs the result of
  `ui_texture_set::Parse` (`internal/render/resources/UITextureSetList.h`).
  Invalid blocks are skipped together with their rows, short blocks keep only
  the rows they have, extra rows are dropped, a repeated index replaces the
  earlier block without leaking it, and anomalies are logged once. The
  set 526 icon-grid override is unchanged.
- Every consumer now resolves a state through `UITextureCoordAt`, which rejects
  absent sets, null rows, negative states and `index == nCount`; the renderer
  previously accepted `index == nCount` and read one entry past the set. Covered
  consumers: both `RenderGeomRectImage` paths, `SProgressBar`, the `TMGround`
  minimap (set 11) and the `TMFont3` digit glyphs.
- The shipped list has 446 sets in 0..456, no duplicates and texture slots
  0..261. Set 198 (`chat_sel2`) declares 5 rows and contains 4; it now has
  `nCount` 4, so a fifth state draws nothing instead of uninitialized
  coordinates.

Validation: `UITextureSetListTests` adds 13 checks covering CRLF/LF parsing,
skipped, short, long and malformed blocks, duplicates, the coordinate guard,
the shipped list and every texture-set reference in FieldScene2,
SelCharScene2 and SelServerScene2 (all resolve). `Build-Client.ps1 -NoDeploy`
passed: `ArchitectureTests` 1,153,266 checks and static assertions,
`SocketReceiveTests` 231 checks. No deployment or client execution was
performed. Status: `STATICALLY VERIFIED`, `AUTOMATED TESTED`; not
`CLIENT-TESTED`.

Changed files: new `internal/render/resources/UITextureSetList.h` and
`tests/UITextureSetListTests.cpp`;
`internal/render/resources/{TextureManager.h,TextureManager.cpp}`,
`internal/platform/windows/{RenderDevicePrimitives.cpp,TMFont3.cpp}`,
`internal/ui/controls/SProgressBar.cpp`,
`internal/render/world/terrain/TMGround.cpp`,
`TMProject748.vcxproj` and `tests/{ArchitectureTests.vcxproj,PacketViewTests.cpp}`
under `SOURCE/CLIENT/TMProject748/`, and this document. No files were removed.

### UI texture-set review and continuation, 2026-10-11

The continuation in Claude added the line-based texture-set parser and guards
in the renderer, progress bar, minimap and damage-number drawing described
above. This review preserves that work and closes two remaining boundaries
(`MODERNIZACAO_COMPATIVEL`, no native resource or wire changes):

- `TMFont3` still read glyph widths directly in three constructor paths before
  the guarded draw method ran. Missing rows could therefore fail while laying
  out plain, experience or critical damage text. All three paths now use
  `UITextureGlyphAdvance`, which resolves the guarded coordinate and reserves
  the existing unsupported-character gap when a glyph is absent. Valid glyphs
  retain their prior scaling multiplication and integer rounding order. Drawing
  continues to skip absent glyphs.
- Header conversion did not check `strtol` overflow on Win32, rejected the
  valid lower signed integer boundary, and accepted suffixes hidden after a
  NUL byte. Coordinate conversion also accepted a NUL-hidden eighth field.
  Conversion now checks `ERANGE`, the full string extent and signed limits;
  rejected headers leave their output unchanged. Block-level index/count
  validation remains responsible for rejecting negative or oversized values.

Four regression cases failed before these corrections and passed afterwards.
`UITextureSetListTests` adds 28 checks for these cases, valid glyph scaling and
missing/short/null sets. `ArchitectureTests` passed 1,153,294 checks and static
assertions, including the existing shipped UI and Scene2 fixtures. Live damage
text, CJK IME interaction and the broader input/layout acceptance scenarios
remain pending; automated tests do not establish `CLIENT_TESTED`.

The incremental Release solution build also passed with no new warnings.
Commands: MSBuild `tests/ArchitectureTests.vcxproj /t:Build
/p:Configuration=Release /p:Platform=Win32`, `ArchitectureTests.exe`, MSBuild
`SOURCE/CLIENT/WYDESTINY.sln /t:Build /p:Configuration=Release /p:Platform=x86`,
`tools/repository/Test-RepositoryLayout.ps1` and scoped `git diff --check`.
Layout/local links passed for 186 indexed documents and the whitespace check
passed. The generated artifact is `build/temporary/client-build/TMProject748/Release/WYD.exe`;
no deployment or game execution was performed.

Changed files in this review: `internal/render/resources/UITextureSetList.h`,
`internal/platform/windows/TMFont3.cpp`, `tests/UITextureSetListTests.cpp` and
this document. No files were removed. The earlier Claude socket/asset test
results are retained as prior evidence; their inputs were not changed by this
review. The installed `client748/project.exe` remains the October 7 candidate.

## 7.48 asset profile

### Startup configuration root

Resolve the asset root before loading `ClientSettings.txt` and
`Env/Lighting.txt`. Use `WYD_ASSET_ROOT` when set to a valid directory.
Without an override, use the executable directory. If a configured path
cannot be opened, keep the incoming working directory. Each missing settings
file uses its own defaults. Keep the incoming directory if the executable
path lookup fails or returns a truncated path.

### Asset loaders

The buildable client can read `SOURCE/CLIENT/client748/` directly through
`WYD_ASSET_ROOT`. Its loaders explicitly recognize and translate:

- 7.48 texture tables with 264-byte records into the 528-byte in-memory
  TMProject representation;
- `UITextureList.bin` as the legacy name of `UITextureListN.bin`;
- `SkillData.bin` with 104 records of 96 bytes;
- `strdef.bin` with 440 strings of 128 bytes, leaving later, nonexistent rows
  empty;
- the 18 precompiled DirectX 9 shaders required by the renderer (`skinmesh`,
  `vseffect`, and `pseffect`), imported from the official `WYDESTINY` runtime
  at the same TMProject commit;
- the 7.48-only server selection screen in `SelServerScene2.bin`, including
  runtime composition of the six `NewUI_ServerList_*` and
  `NewUI_ChannelList_*` panels absent from the RC file. Initialize controls before
  loading assets. The local minute selects one of three
  [login scenes](#login-scenes).
  Terrain failures stop scene creation before the mask is read;
- the optional parser for old RC records with inline captions, retained for
  legacy resources without replacing the main 7.48 screen;
- `sn.bin` as a fixed binary table of 11 names and 11 group orders, instead
  of the text format expected by newer TMProject. The selection scene loads
  and validates this file before creating controls; the old text read during
  app startup was removed;
- bounds on optional names, groups, and endpoints in initial selection and
  channel switching, based on the actual local table dimensions. Channel 10
  remains valid in `serverlist.bin`. If no safe optional name exists, the UI
  uses the channel number. An aggregate source outside the table is rejected
  without reading adjacent memory. Empty or unterminated endpoints clear the
  local destination instead of retaining a previous IP. This is
  `MODERNIZACAO_COMPATIVEL` and does not change the wire contract;
- the same compacted visible row for each server group's background, label,
  and click target. This keeps groups aligned when there are gaps and retains
  the positions of the dense 7.48 configuration without changing the wire;
- adjacent logo halves at 1600 pixels, using the scaled panel width and
  the existing vertical position;
- the final color on the selection root, every group background, both logo
  halves, and the login artwork after their transition. The two login caption
  controls use a translucent background over the baked button frames;
- `config.txt` as the named 7.48 configuration, preserving resolution,
  window mode, UI variant, camera, cursor, audio, and animation without
  overrides.

Validate skill and resource records and compact texture table capacity
before changing the destination table. On rejection, retain its prior data.

Load the scene controls from their numeric IDs in the binary UI layouts.
The `UI/RC.bin` name table serves the 52-byte format regression and the
shipped asset corpus. Scene startup uses the binary layouts directly.
[Scene loader evidence](../bug-register.md#b0117-unused-scene-methods-and-resource-name-lookup)

`ItemList.bin`, `ValidIndex.bin`, `object.bin`, `serverlist.bin`, and
`AttributeMap.dat` match the sizes consumed by the code or have only an
additional checksum ignored by the loader. Asset checks should follow the
loaders, the `wyd-client748-assets` skill, and
`tools/client-assets/Audit-ClientAssets.ps1`, which distinguishes declared
debt from unclassified missing references and casing mismatches. The current
build is described in [Build and integration](../build-and-integration.md).

The client reads `serverlist.local.bin` when it exists and `serverlist.bin`
otherwise. It rejects an invalid or unreadable local table. See
[local client connection](../build-and-integration.md#local-client-connection)
for the development server groups.

A missing literal source reference alone does not prove that a 7.48 asset is
missing. In particular, `TMSkinMesh::SetCostume` still contains later-source
paths and paths overlapping the cataloged KR collection. The
`SourceMissingUnclassified` bucket is diagnostic for prioritizing research;
do not fabricate assets, remove `case` branches, or turn that bucket into a
parity gate without confirming the active flow and resource provenance.

The original 7.48 client did not have these shaders because its executable
used another rendering path. They are a runtime dependency of the buildable
client. Their compatibility with vertex declarations still needs validation
alongside the renderer; this reorganization performed neither visual
validation nor an automated shader-hash gate.

The TMProject render-target initializer was also corrected to use
`D3DPOOL_DEFAULT`, required by DirectX 9 for textures with
`D3DUSAGE_RENDERTARGET`. The imported code used `D3DPOOL_MANAGED` and
allocated the source texture twice, causing initialization failure and a leak
before the first scene.

### Login scenes

`LoginScenePolicy.h` owns the scene list, the record checks and the schedule.
`TMSelectServerScene` selects the scene once, when the login opens.

| Minute modulo 3 | Terrain in `Env/` | Camera in `UI/` | Actors in `UI/` | Schedule |
| --- | --- | --- | --- | --- |
| 0 | `Character` | `DemoCamAction2.bin` | `demo2.bin`, 45 | Charge at 5 s, sound at 7 s, front rows leave at 14 s |
| 1 | `Field0813` and its east sector | `DemoCamAction3.bin` | `demo3.bin`, 28 | None |
| 2 | `Field0813` | `DemoCamAction4.bin` | `demo4.bin`, 9 | Level-up motion at 12 s and 20 s |

An actor record has 60 bytes. Its last fields are the angle, the speed and an unused motion.
The client rejects a record with an item outside the item table.
A missing terrain, camera or actor file selects the still view of `Field1616`.
The native selection is at `0x4A8F70` and the schedule at `0x4AAFEE`.
The day of the month modulo 4 selects the login sky: day, clouds with snow, sunset or night.
`[DEMO] 0` in `config.txt` keeps the native still camera.

### Field sky

Server time in ten-minute parts, modulo 12, selects the sky in clear weather.
Parts 0 to 7 are day, 8 and 9 are sunset, and 10 and 11 are night. The native code is at `0x47B66D`.
Rain and snow use the rain sky at every hour. Dungeons keep their own sky.
The moon and the stars appear only at night.
The project draws 120 larger stars. Native 7.48 draws 20 small stars.

## Cataloged costumes: selection and loading

The `Equip[13] -> TMHuman::InitObject -> TMSkinMesh::RestoreDeviceObjects`
flow now uses the full costume ID and the `Costumes-KR.json` table. Of 135
items, 130 select the 129 cataloged renderers; five base costumes delegate to
an existing renderer. Imported costumes bypass the later `SetCostume` switch.
Items outside the collection retain the existing path; absence from the
catalog alone does not justify removal.

Selection preserves the current skeleton and its variants, and uses skeleton
parity to choose King and TopRanker variants. An internal marker isolates
imported renderers from NPC types; it is not sent over the protocol. The six
parts are resolved by index, with no shared cursor: an empty part zero keeps
the native face, other empty parts are omitted, and parts outside the table,
such as weapons, retain the original path. There is no new runtime JSON parser
or change to score, bonuses, or server authority.

Classification: `MODERNIZACAO_COMPATIVEL` in source, reusing data already
validated as `PARIDADE_NATIVA`. Evidence for this work:

- Native binary/Ghidra and studied decompilation: used through the
  [KR costume record](../../.agents/research/client748/inventory/costume-native-contract.md),
  including selection, the internal marker, and skeleton/face preservation;
  no new analysis or historical-binary patch execution.
- 7.48 assets: used; manifest, 774 parts, and dependencies checked.
- Current TMProject: used to integrate selection and loading. Its later
  hardcoded mapping contradicts the manifest for imported costumes with
  different types or paths, not for the entire renderer.
- WYD-Go and tests: used; current equipment projection and slot 13 consumption
  inspected, focused client tests added. No wire change and no new server suite
  run in this batch.
- Additional guides: not applicable; no new contract was introduced.

### Slot 13 familiars and special skills (2026-10-12)

Two regressions from the 7.69 `UpdateScoreUI` replacement were restored from
native evidence (`PARIDADE_NATIVA`, decompiled 7.48 functions already in the
local corpus; no new Ghidra run):

- Familiars: native `FUN_00486808` (equipment swap), `FUN_004a626e`
  (character selection) and `FUN_00485d43` copy `Equip[13]` into the human's
  familiar field, and `FUN_00506f9d` builds Imp (753), Naiads (769),
  Grewpain (1726) and the Angels (3900..3908). The client had zeroed the
  familiar in every projection on the assumption that slot 13 was only a
  costume, so equipped familiars never appeared. `TMHuman::SetFamiliarItem`
  now publishes slot 13 as the familiar for the local player, other players
  and character selection, and disposes a changed pet. Costumes moved to slot
  12 (see the costume-slot extension below). A shadowed player's released
  familiar pointer is also cleared.
- Special skills: `FUN_004431e4` projects `LearnedSkill` bits 24..31 into the
  4x2 skill-panel grid 571 as items 5096..5103 (UI mode 2). The compat
  projection covered only bits 0..23, so Sephira books (Conjure Cannon, Thorn
  Wall, Resurrect, Cancellation, Spectral Force) were learned and saved by the
  server but never appeared in the client. `UpdateCompatLearnedSkillUI` now
  fills those slots (`NativeSpecialSkills.h`) and also clears a slot whose bit
  was removed.

- Inventory X: native `FUN_004662c5` routes control `0x170` to the
  `FUN_00447691` cascade. The client only hid the Inventory panel, so a Cargo
  opened with it stayed open; `case 368` now runs `SetVisibleInventory`.

Validation: `UiModeContractTests.cpp` and the drop-handler contract in
`SceneDisconnectContractTests.cpp`; `Build-Client.ps1 -NoDeploy` passed.
Pending: `CLIENT-TESTED` for all three (equip/unequip a familiar, learn and
drag a special skill, close Cargo through the Inventory X).

### WYD-Go extensions: costume slot, expiry display, timed horses (2026-10-12)

Classification: `EXTENSAO_COORDENADA`. Contracts live in
`SOURCE/SERVER/internal/model/costume_slot.go` and `timed_display.go`, and in
`SOURCE/CLIENT/TMProject748/internal/application/NativeCostumeSlot.h`.

- Costume slot. Native 7.48 equips costumes and familiars in slot 13 and the
  guild medal in slot 12. Medals are server-side state here, so costumes move
  to slot 12 and a costume and a familiar can be worn together. A costume is
  an item-list row with mesh 36 and position 8192 (the 135 costumes, the same
  set as `Costumes-KR.json` plus the base sets); the server catalog loader and
  the client `ItemList.bin` loader both remap its position to 4096. Character
  entry moves a costume persisted in slot 13 to an empty slot 12 with its UID
  and deadline, in the same write as timed-item activation; an occupied slot
  12 leaves it in place. Costume lifetimes now run in slot 12. The client draws
  the costume from slot 12 for the local player, CreateMob and character
  selection, and the medal-gated F action ignores a costume in slot 12.
- Expiry display. `ExpiresUnix` stays server-only. `wire.PutItem` projects it
  into empty effect pairs of the wire copy, the fields the native tooltip
  (`FUN_00418828`) reads: Angels 3900..3979 get day/hour/minute
  (EF_WDAY/EF_HOUR/EF_MIN); other timed items get day/year-2000/month
  (EF_WDAY/EF_YEAR/EF_WMONTH). Times use the server process time zone (`TZ`
  in the unit). Preserve occupied pairs. Keep projected bytes out of persistence.
  Periodic equipment refresh sends running relative durations. State changes send fixed dates.
  `Item.WireEqual` accepts the echoed projection in trade, shops and crafting,
  so a forged byte still fails. The client tooltip shows the date for every
  costume, including imported KR rows above 4420.
- Timed horses 3980..3989. Their item-list rows (client and server) carry no
  lifetime or stats; the client drew stats from `g_pMountBonus2`, while the
  server granted nothing: no speed (Run Mode had no effect), no bonus and no
  expiry. `data/content/mounts.json` now has a `premium` table mirroring those rows
  (attack, magic %, evasion, resistance, final speed 6) plus the lifetime
  encoded in each name. Activation, expiry and score use it.

#### Timed mounts and Fairy Flash upgrades (2026-11-21)

- `MODERNIZACAO_COMPATIVEL`. The timed mount tooltip renders the projected
  date only when all three fields are present. Stock displays its duration
  from item help. The protocol carries no time of day for mounts. Mount help
  follows computed stats and reserves the last row for the price. The
  Thoroughbred descriptions cover the 3-, 15-, and 30-day variants in EN/PT.
  First equip sends the date in the slot snapshot after the server confirms
  the durable move. The fairy tooltip uses the projected hours and minutes
  of equipped time, including for bound fairies.
- `EXTENSAO_COORDENADA`. Use Silver Flash (3451) on an equipped, active Red
  Fairy. Use Gold Flash (3452) on an equipped, active Silver Fairy (3914).
  The normal right-click item packet uses an empty target. The World saves
  the consumed Flash and upgraded fairy together. The fairy keeps its UID
  and expiry. Publish the inventory, equipment and appearance after the
  save acknowledgement. Reuse Silver Water Scroll automation and Gold
  (3915) loot stacking for items that support quantities.
- `AUTOMATED TESTED`. Go covers both upgrades, all Red variants, expiry,
  invalid targets, repeated requests, write rejection, and owner updates.
  The client build gates check date formatting and matching EN/PT resources.
  In-game acceptance remains pending.
- The D-grade weapon finding is recorded below. The earlier probe tested
  standard variants and did not load the affected runtime item rows.
- `NEEDS_EVIDENCE`. Casino floor meshes 1834/1835 drew in the hidden probe.
  Terrain textures 194/195 uploaded with one and four mips.
  `Field3131.dat` matches the native copy. The post-teleport state and
  actual camera at the black-floor position remain unverified.

Validation: Go `model`, `data` and `game` tests for remapping, migration,
coexistence with a familiar, deadline preservation, projection, echoed and
forged wire items, the premium table and its rejections, and horse
speed/bonus/expiry; full `go vet ./...` and `go test -race ./...` passed.
Client contracts in `UiModeContractTests.cpp`; `Build-Client.ps1 -NoDeploy`
passed. Pending: `CLIENT-TESTED` (equip a costume in slot 12 next to an Angel,
tooltip dates, Run Mode on a Shire Horse) and deployment of server + client
together, since an old client cannot equip costumes in slot 12.

#### Grade-D weapon rendering (2026-11-21)

Classification: `MODERNIZACAO_COMPATIVEL` (client-only visual fallback).

`FIXED_AND_TESTED` (BUG-035). The owner reported missing D-grade weapon icons
in shops and inventory, and a missing equipped Mjollnir after patch 48117.

- `STATICALLY VERIFIED`. The runtime `ItemList.bin` rows for IDs `2103`,
  `2106`, `2113`, `2116`, `2123`, and `2133` have mesh index `0`. Those IDs
  appeared in the optional shop stock before the 2026-12-16 correction.
  ART-04 removed eleven entries for these six IDs and 3337 through 3339 from
  ShopWeaponsD2, ShopUse20A, TestEhre and TestOdinExtra. Keep the catalogs
  and aliases for existing items. The same-named standard weapons have valid
  meshes `36`, `38`, `31`, `39`, `32`, and `34`. `SetPacketEquipItem` uses the
  runtime mesh field for both hand models; grid items use it for 3D icons.
- `FIXED`. `LegacyDWeaponVisuals.h` supplies only the missing mesh and texture
  from each matching standard weapon during item-list loading. It preserves
  D-grade IDs, names, stats, effects, and any mesh already defined by a later
  table. Mjollnir D (`2116`) keeps its own damage data and uses mesh `39`.
  The shared item catalog remains intact so existing inventory IDs stay valid.
- `AUTOMATED TESTED`. Tests load the actual runtime `ItemList.bin`, verify all
  six mesh aliases, confirm a defined mesh is not overwritten, and check that
  Mjollnir D retains its separate damage value. Release/Win32 `-NoDeploy`
  passed: 3,203,162 architecture checks, 295 socket checks, and 148 crash
  capture checks. The Release client candidate was built successfully.
- The owner reported that the weapon appeared during this investigation, before
  this corrected candidate was installed. In-game acceptance for this build
  remains pending; verify one D weapon in the shop, inventory, and equipped
  field view. The installed client was not replaced or launched.

### Terrain borders and map objects (2026-10-14)

`MODERNIZACAO_COMPATIVEL`, client only.

- Region attachment. `TMGroundAttachTable.h` is the 7.69 `SetAttatchEnable`
  branch chain; 26 of the 123 shipped KR fields are absent from it, among them
  (4,24) and (5,24). Unmatched regions kept stale or zero flags, so
  `TMGround` walled every border with a 15-tile mask (players stopped at
  x 655). Regions outside the table now attach each side whose neighbour ships
  `Env/FieldXXYY.trn` and keep the native edge wall otherwise
  (`ground_attach::FromNeighbours`). Two table regions close a side toward a KR
  region, but neither border has a walkable tile.
- Map objects after teleport. `MSG_CreateItem` can arrive before the warp that
  loads its region. `OnPacketCreateItem` then took the height from the old
  window's clamped edge (or failed for gates), leaving gates, towers and
  obelisks buried, and the gate mask was written outside the window and lost on
  rebuild. `TMScene::RefreshGroundObjects` runs after both height-window
  rebuilds: it re-seats every object inside the new window with the
  `OnPacketCreateItem` height rules and re-stamps gate collision from the
  height last received (`TMGate::m_nMaskHeight`).
- Server fixture state (wydgo748). TMSrv creates every map fixture open and
  locks only keyed gates with `EF_KEYID` 1..14 (W2PP reference, matching the
  user-reported live behaviour). `spawnInitItems` previously stamped every
  fixture closed, including the Noatum castle gate (800, key 16) at
  (1075,1711), so the server rejected movement through an open passage and
  disconnected the player after 12 route violations. Open fixtures now leave
  the base terrain untouched. This server has no Noatum castle war, so the
  castle gates stay open.

Validation: `GroundAttachTableTests` and `UiModeContractTests` checks,
`init_items_748_test.go` initial states, full Go suite and vet,
`Build-Client.ps1 -NoDeploy` (1,200,855 checks). Pending: `CLIENT-TESTED`.

### Terrain picking mask

The first terrain picking pass uses one-unit mask cells. The fallback compares
the two-unit terrain tile's mean height with the mask cell at the ray hit.
The fallback rejects blocked cells and leaves the right and bottom seams to
the neighboring blocks. It keeps the existing one-unit height tolerance and
camera and autorun checks.
The search includes the final tile on both axes with an exclusive bound of 64.

### Music volume and graph notifications

Set the music renderer volume after connecting the track and before running it.
Use the saved volume when the window is active and mute it when inactive.
Abort the start if the renderer rejects the volume. Focus changes still
update the current renderer.

Validate the path conversion before clearing the current graph. Clear the
candidate graph if connecting the filters, setting volume, or running fails.
Publish the DirectSound effects manager after device and listener setup.
Release partial interfaces on failure. During buffer operations, skip empty
slots and keep the first failing HRESULT from stop or reset.

Register each playback cycle with its own window notification value. Ignore
messages from earlier cycles. Stop invalidates the value, removes the window
registration, and drains the graph's queued events. A current completion seeks
to the start and registers the next cycle.

### UI2 vertical scrollbar (2026-10-13)

`PARIDADE_NATIVA` from the exported native constructor `FUN_0040586f`. In UI
mode 2 a vertical `SScrollBar` (the left chat-list bar uses x offset -5)
attaches up 423 (10x17, `0xAAAA00FF`), down 424 at `height - 17 + 7`, thumb
425 (8x17 at x+1) and track 426 (10 x height), in that order. The source used
the 7.69 sets 174..176 and 510; 510 is absent from the 7.48
`UITextureSetList.txt`, so the chat list showed a stray block without a track.
Classic mode and horizontal bars keep their previous path. Pending:
`CLIENT-TESTED` for the chat list and other scrolling lists.

Follow-up, 2026-10-17: `MODERNIZACAO_COMPATIVEL` fixes the Helper down arrow
appearing below its window at non-unit UI scales. `SControl` scales constructor
coordinates, but the scrollbar passed its already-scaled height into the down
panel constructor, applying scale twice. `scrollbar_layout::DownArrowY` now
receives resource units during construction and physical pixels during resize
through `ScrollbarLayout.h`. The native 17-unit button and 7-unit texture
offset are unchanged. Five-scale geometry tests and production source bindings
cover initial placement and chat growth; they are not visual gameplay proof.
`Build-Client.ps1 -NoDeploy` passed 1,240,466 architecture checks, socket 231,
crash capture 83, launcher 56 and Release/x86 compilation. No runtime install
or publication occurred. Open Helper at 800x600, 1024x768 and 1280x960, scroll
to both ends, and grow/shrink chat to complete the in-game validation.

Follow-up M10. `MODERNIZACAO_COMPATIVEL`. Resize the list and bar separately.
Keep the bar width and its left or right anchor. Size the chat height and
bottom gap in UI pixels. Use the arrow edges and thumb size to place the
thumb and map pointer movement to rows. The list leaves scrollbar clicks to
its child. The scrollbar consumes left-button input only over its controls.
The mouse wheel retains its camera zoom path.

Texture-set audit (same date). `UI/UITextureSetList.txt` is unchanged since
import, defines 446 sets (0..456) and is a superset of the OnGame list (only
65 and 200 differ). Every set referenced by an RC file exists. Definition
findings, none on an active path: 11 is the dynamic 384-pixel minimap; 65
reads 64x128 DXT `.wys` textures; 30, 142, 169, 174 and 177 overrun their
256-pixel atlas by one texel; 388/389 reach y=294 on a 256-pixel atlas but
are referenced by no RC, source or exported native call; 427 (chat filter
indicators) has zero-size rects, which the stretch renderer draws as one
texel colour, so it is native data, not a defect. Source literals absent from
7.48 are reserved or unreachable: 550..559 are registered in
`TextureManager::InitUITextureSetList` for C.C., 527/528/548/549 belonged to the
removed Japanese bag pages, 553 to the disabled age-rating panel, 510 only to
the classic scrollbar branch and -489 to grid cells that are never drawn
(`m_bDrawGrid` is always 0). Sets used with a 7.69 meaning were only the
scrollbar's 174..176/510, now replaced; 199/200, 375, 350..356, 423..426, 446
and the message-box sets match native constructor calls or their 7.48 names.

### Minimap orientation (2026-10-13)

`PARIDADE_NATIVA`. The native minimap control stores -45 degrees, matching the
45-degree default camera; the direction arrow (`m_fAngle - 3*pi/4`) and the
`TMHuman` party markers (0.7071 rotation) assume that frame. Commit `0d1f1fb0`
set the panel to 0 degrees because rotating the quad turned the square crop
into a diamond outside the border, which left the map rotated against the 3D
view and the markers. A terrain/minimap overlay of region 17,28 confirmed the
`UI/m*.wyt` tiles and the crop are correct (the player stood in a doorway), so
only the presentation angle was wrong. The panel now stays axis-aligned and
`RenderDevice` rotates the sampled texture by -45 degrees for that registered
control only. Pending: `CLIENT-TESTED`, including the expanded map near tile
edges, where the rotated corners may sample past the composed 3x3 tiles.

Party and kingdom markers use the same crop span and rotation as the minimap.
Their offsets start at the rendered panel center. Hide a marker when its square
would extend past the panel. Compact and expanded views use the local actor as
their reference.

### Imported costume and mount presentation (2026-10-13)

Grid and ground icons resolve `BASE_GetMeshIndex` through `mesh/MeshList.txt`.

- Costumes. Mesh 36 is the costume identity in the slot contract, but it
  resolves to `sword16.msa`, so every costume looked like a sword.
  `BASE_GetMeshIndex` now presents any `costume_slot::IsCostume` row with
  `costume_slot::IconMesh` (2885, `skeltonmt.msa`), the mesh WYD KR's
  `ItemList.bin` assigns to its costumes. Item data and the mesh-36 contract are
  unchanged (`MODERNIZACAO_COMPATIVEL`, client only).
- KR mounts. The 59 materialized `Mounts-KR.json` rows were cloned from the
  Shire_Horse face row and kept its bush mesh (7, `bnsh05.msa`) and model class
  43. Class 43 omits the BeastMaster bit, so the server rejected those mounts
  for BeastMasters and the tooltip printed a partial class list. Both
  `SOURCE/SERVER/data/catalog/itemlist.csv` and `SOURCE/CLIENT/client748/ItemList.bin` now use the
  timed-horse icon (2821, `ches15.msa`) and `EF_CLASS 255`, matching WYD KR and
  the native mounts. Mount visuals still come from the imported item table.
- Tooltip. A KR mount row keeps `EF_RUNSPEED 6` as the server's final mounted
  speed. The generic tooltip clamped it into "Moving Speed Increase : 2"; the
  run-speed line is now omitted for every mount-slot item.
- LavaGolem (4084) and LavaGrub (4085) were invisible: their KR face rows
  select `mo010104.msh` and `gb010102.msh`, which exist in neither the shipped
  client nor the local WYD KR/OnGame references. LavaGolem's KR row already
  resolved to the Water_Golem (Aquagolem) texture `mo010104.wys`; at the user's
  request it now uses the complete Water_Golem look (mesh 1, texture 2) in both
  catalogs. LavaGrub likewise uses the only shipped grub look, Purple_Worm
  (mesh 0, texture 0), at the user's request.

Validation: `ServerNameAssetTests.cpp` checks the 59 mount rows, both icon
meshes in `MeshList.txt` and the shipped files; `UiModeContractTests.cpp`
checks the icon and tooltip paths; Go `internal/data` pins the catalog rows and
the client/server mesh match. `Build-Client.ps1 -NoDeploy` and
`go test ./...` passed. Pending: `CLIENT-TESTED` for both icons, the mount
tooltip and a BeastMaster equipping a KR mount, plus a launcher patch carrying
`WYD.exe` and `ItemList.bin` together with the server catalog.

`tools/client-assets/Export-CostumeTable.ps1` emits the C++ table for review;
`-Check` compares the compiled header with the manifest and checks referenced
files. This gate runs once per `Build-Client.ps1` invocation, before tests or
candidate installation.

Batch validation: Release build, table and dependencies checked, and 35,239
automated assertions passed. The candidate was installed with SHA-256
`9021B1FAAB444CBE85EE7141368C14890969A51499829848DE360752BC5B5E3F`.
On 2026-09-12, the user confirmed that costumes worked in game:
`CLIENT_TESTED` for the exercised flow, as well as `BUILD_VERIFIED` and
`AUTOMATED_TESTED`. That confirmation does not distinguish every item/body,
remote observer, logout/relogin, or transformation, and does not imply
exhaustive coverage of that matrix.

## Contracts

1. `model.Score` remains the sole authority for attributes.
2. `STRUCT_SCORE` is 140 bytes: 35 uint32 fields in the current coordinated
   contract.
3. Score fields received from the client never drive gameplay.
4. Additional attributes are part of score directly; no sidecar is active.
5. Migrate each packet with size and offset tests on both sides.
6. `SOURCE/CLIENT/client748/WYD.exe` is the only executable candidate; the
   historical 7.48 binary is a read-only Ghidra reference.

### Rule for comparing versions

TMProject 7.69 may provide candidate architecture and algorithms. For legacy
boundaries, native 7.48/Ghidra remains the primary evidence. Classifications
and gates are in [AGENTS.md](../../AGENTS.md).

Compatible modernization preserves the proven contract. A coordinated
extension may change it when both ends are explicitly adapted and tested.
Neither should be presented as native parity. Later assets require validation
of formats, resources, loaders, and observable flow; absence from the native
client does not justify automatic removal.

Failure to read an RC file aborts initialization of a 7.48 scene. The
`FieldScene2.bin` HUD fallback applies only to a successfully loaded resource
that lacks modern control `66817`; an invalid resource must not be treated as
a legitimate layout variant.

The missing-attacker path retains the frame's attacker coordinates for
effect fallback. It asks for the actor if the receiving player is a
target or the dispatched skill index exceeds 63. The request uses the
existing `0x369/16` contract and server visibility and gameplay-space
checks. Client-side recovery remains pending.
[Native request and selector](../../.agents/research/client748/flows/transport/missing-entity-request.md#attack-recovery-selector-2026-12-09)

Attack rendering also bounds every damage-entry loop by the target capacity
of its opcode: one for `0x39D`, two for `0x39E`, and thirteen for `0x36C`.
The existing receive gate already verifies those native prefix sizes before
calling the scene. The bound prevents a valid short frame from making a
visual effect read entries beyond its payload; it does not change the wire
format or server-calculated damage. This is `MODERNIZACAO_COMPATIVEL`, using
the recorded native capacities in
[attack-frame-envelope](../../.agents/research/client748/flows/transport/attack-frame-envelope.md).

### Targeted attack effect placement

Magic critical numbers use the critical attack flag to select their
duration. Schedule the Kefra-target midpoint on the target's own pending
effect. Check elapsed server time before rolling the Kefra displacement.

Cache the most recent resolved target position within each Kefra attack
packet. A later unresolved slot can use it for an ambient spark. Skill 114
centers Judgement and Freeze Blade on each resolved target independently.
[Kefra spark evidence](../../.agents/research/client748/flows/combat/skill-visual-dispatch.md#kefra-spark-destination-lifetime-2026-12-09)

### Skill shortcut, swing, and cast checks

Check the local actor, object manager, and cursor before replacing a shortcut.
The server filters shortcut bytes against learned class and special skills.
The coordinated 36-byte form bar (0x7F4A) carries 20 shortcut bytes at offset 12.
The DWORD at offset 32 carries the active skill class in bits 30–31 and a nonzero sequence in bits 0–29.
Echo the complete token on edits. Reject mismatched tokens and return the current bar.
On form changes, apply the class before expanding both pages and applying the learned mask.
Face equipment affects appearance and equipment rules. It cannot assign a skill class.
Deploy both ends together. The old receiver ignores the class bits.

Refresh HUD 1030 and Character 1104 together after selection, rotation, assignment, removal or form acknowledgement.
Use the same adjusted mana cost for Illusion eligibility and the local preview. Authoritative vitals replace the preview.
End local approach timing at the last distinct waypoint of the composed route. Keep endpoint padding for interpolation.
Keep the full attack skill ID through the swing texture lookup. Use the
default player texture for the physical attack sentinel and invalid IDs.

Reject automatic Heal for an out-of-range or obstructed target, or when
its target cell blocks the cast. Report success after the send accepts it.
Illusion Move waits until more than 1,000 ms elapse on the server clock.

### Combat target identity during actor retirement

Manual and automatic skill requests check actor identity before target selection.
Skip deleted or retiring actors and IDs outside the attack target field range.
Check the full ID before conversion to the packet's 16-bit field. A registered
player corpse stays targetable until the server removes it. The death animation
does not start the NPC corpse timer. Ground and self casts keep their
existing markers. The server still validates the requested target.

### Skill movement and explicit secondary targets

While the actor walks or runs, skip skill requests and keep the manual pickup
fallback. Use the resolved primary-target coordinates for automatic area aim.
For skills 12, 16, and 28, share the adjacent secondary scan. Offer a player
in a PK cell outside the caster's party when PK mode is on or the player
belongs to the enemy guild announced for the city battle. The server still
checks both targets, range, line of sight, and battle participation.
[Motion and targeting evidence](../../.agents/research/client748/flows/combat/skill-motion-and-secondary-targets.md)

### Local physical attack prediction

Commit the critical cursor only after the send accepts the request. Encode
Spectral Force as bit 3 of the local visual flags, and reserve bit 2 for flank.
For movement and automatic attacks, the local Iron Spear preview can include
one eligible neutral monster behind the primary target when its second slot is
free. All secondary searches skip dead and retiring actors. The neutral
target fallback remains local. For a secondary player target, both players
must stand in PK cells and belong to different parties or have no party.
The server selects and validates actual targets and calculates damage.

### Silent actor removal and reentry

Removal type 3 retires a remote actor without starting a death or portal effect.
Clear references and remove its ID from lookup before the next packet. The
object manager defers deletion of that object. A creation packet can register
the same ID before cleanup. Repeated creation for a live actor updates its
metadata. The local actor uses its own death, revival, and relocation messages.

### Ground shade after revival

Death removes the ground shade. A positive HP update that revives the local actor
restores its shade at the actor position. Creation and revival share the same device,
effect, skin, and mount rules. The normal frame update applies terrain and actor
visibility. Observers create the shade with the replacement actor.

The local actor retains its pending shade recovery if a warp clears the death
motion before vitals arrive. Positive `0x181` vitals consume this recovery once.
The warp keeps its own animation. A score update can arrive between the warp and
the vitals without losing the pending recovery.

Colosseum and OX send `0x366/52` before the owner's `0x181/28` with HP 1.
Durable exits publish both after the world applies the commit. Observers receive
the living actor and its vitals through normal scene creation. A rejected exit
keeps the local corpse in place. An indeterminate result keeps the persistence
quarantine.

### Remote warp height

Remote warp placement converts the destination ground mask to world units
before positioning the actor or mount. The arrival effect uses the same
height. Local warps keep their terrain reload and resample the destination
after the reload. The special Judgement arrival keeps its height offset.

### Extraction particles

After the client queues both extraction requests, the weapon swing emits gold
particles. Each particle stores its sampled weapon position before the first
update. It descends from that position during its existing lifetime.

### Dodge afterimages

The moving Dodge buff and effect 89 use the live mount's scale and frame
interval when they draw the mount. Both use the existing mount clip. On foot,
they use the rider's scale, frame interval, and body clip.

### Actor attachment visibility

Hide the protector, familiar, and attached butterflies when actor effects are
hidden. The local Shadow actor keeps its attachments. Reveal glasses can show
the remote actor's body. Its attachments follow the effect policy. Hide buff
visuals suppresses the protector and attached butterflies. A suppressed skin
attachment stops emitting new particles. Ambient butterflies and temporary
skill meshes follow their existing rules.

### Shadow footprints and hover

New footprints follow the same visibility rule as cursor targeting. The local
Shadow actor and observers with reveal glasses can see these footprints.
Observers without detection see no new footprints. Earlier footprints keep
their original lifetime. General hide takes priority over reveal glasses.

When an affect or detection update hides the hovered actor, clear that actor's
hover before the next input event. Clear only its own hover state.

Apply the same observer rule to weapon trails and sparks. Skip emissions
while the actor is hidden. Recheck existing sparks at draw time.

### Single-slot update destination validation

`TMHuman::OnPacketSendItem` rejects unsupported storage types before bag UI,
slot writes, or character appearance updates. Previously, a frame with a type
other than Equip (0), Carry (1), or Cargo (2) bypassed every slot branch but
still reached `InitObject`, which destroys and rebuilds the character mesh.
The shared predicate now validates both the type and signed position against
the actual destination array capacity. It preserves all existing valid slots,
including additional equipment, reserved Carry, and Cargo storage positions.

The equipment array has 18 entries. SendItem can store positions 16 and 17
without a visual grid. Item transactions use their own slot checks. The
field scene disables alternate controls 1048976 and 1048977 when present.
The native Necklace view remains bound to control 354.
[Equipment-slot evidence](../../.agents/research/client748/flows/ui/equipment-slot-compatibility.md)

This is `MODERNIZACAO_COMPATIVEL`, reusing the unchanged 24-byte `0x182`
envelope in
[SendItem local update](../../.agents/research/client748/flows/ui/send-item-local-update.md).
It does not change server packets or claim native rejection behavior. Tests
execute 70 type/position boundary combinations and three empty-capacity cases;
a source-contract check verifies rejection before UI, model, and mesh updates.
These checks do not execute the DirectX scene. The server split-response tests
remain applicable because valid Carry destinations and wire bytes are unchanged.
`Build-Client.ps1 -Configuration Release -NoDeploy` passed with 58,274
architecture checks and 221 socket checks. The built artifact is updated in
`build/temporary/client-build/`; no runtime executable was installed and no game was launched.

The 2026-10-01 Cargo correction also makes its visual grid optional: the
accepted slot is copied first, and an unbound grid skips only pickup and
replacement, not the shared appearance, score-UI, and hover finalization.
This is `MODERNIZACAO_COMPATIVEL`, not a claim of native null-grid safety.
Three source-contract regressions cover ordering and completion; the
missing-grid regression failed before the patch. The incremental no-deploy
Release build passed with 60,990 architecture checks and 221 socket checks.
DirectX execution and native indirect-call ownership remain pending in the
same research record; no runtime executable was installed.

### Confirmed item-drop lifecycle

The drop press suppresses polled left-button repeats through release.
UI controls still receive that release before the field consumes it.
A new press can pick up the item immediately.
[Visual follow-up](../bug-register.md#local-visual-audit-follow-up-2026-12-09)

The `0x175/28` handler commits the confirmed Equip, Carry, or Cargo removal
even when the corresponding visual grid is missing. It now tolerates a
missing cursor and releases any removed grid item before checking for the
local character renderer. Hover, last-dragged, and sell/split aliases to that
item are cleared before destruction; aliases to other items are retained.
A missing local character skips only the remaining presentation refresh,
not the authoritative slot update or ownership cleanup.

This is `MODERNIZACAO_COMPATIVEL`, reusing the native envelope and ownership
evidence in the
[drop-confirmation contract](../../.agents/research/client748/flows/ui/drop-confirmation-contract.md).
Packet layout, valid slot ranges, and server persistence/confirmation order
are unchanged. Two source-contract regressions failed before the patch and
passed afterward. These checks protect cleanup and guard ordering; they do
not execute the DirectX scene or prove an in-client drop interaction.
The incremental `Build-Client.ps1 -Configuration Release -NoDeploy` build
passed with 52,032 architecture checks and 221 socket checks. The candidate
was neither installed nor run; the drop lifecycle has source-contract and
build coverage, not `CLIENT_TESTED` status.

### Legacy sale-handler safety

`TMFieldScene::OnPacketSell` now bounds Equip/Carry indices before indexing
the model or grid array, tolerates absent merchant/equipment controls, and
clears matching hover, drag, sell-dialog, and cursor aliases before deleting
the detached visual. An incomplete visual without an item payload is still
released, without crediting gold. An absent local renderer no longer makes
the final appearance refresh dereference a null pointer. The duplicated
price calculation was consolidated without changing its arithmetic.

This is `MODERNIZACAO_COMPATIVEL`, based on the current grid ownership
contract: `PickupItem`/`PickupAtItem` transfer ownership, while the item
destructor does not clear interaction aliases. The existing
[equipment-slot policy](../../.agents/research/client748/flows/ui/equipment-slot-compatibility.md)
remains in force. This is not a native-parity claim for the sale response.
The current Go `onSellItem` persists the sale and sends `SendItem` followed
by `UpdateEtc`; it does not send this inherited `0x37A` response. Server
authority, persistence, prices, and outgoing packets were unchanged by that
client safety patch.

Three source-contract regressions failed before the patch and passed after
it. The incremental `Build-Client.ps1 -Configuration Release -NoDeploy`
build passed with 52,035 architecture checks and 221 socket checks. No files
were removed, and the executable was neither installed nor run. These are
source/build checks, not execution of the DirectX sale UI.

The initial receive guard protected the inherited callback's memory reads
with a minimum 20-byte representation. The 2026-09-30
[native sale-envelope record](../../.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md)
now closes the exact-size question: the recovered native field receiver
`FUN_00492e7d` dispatches `0x37A` to `FUN_00487e23`, and the size-policy
case in `FUN_0055890a` requires exactly 20 bytes. The packet-receiver
vtable slot and payload word offsets/signedness are recorded with focused
instruction evidence. The response is not merely inferred from its name
or the client request structure.

`LegacySalePacket.h` keeps the unchanged representation and offset assertions.
`ExpectedSize(0x37A)` is now 20, and the shared fixed-size receive policy
requires matching metadata/embedded opcodes and exact declared/actual lengths.
This envelope restriction is `PARIDADE_NATIVA`; the shared fail-closed gate
and ownership protections remain `MODERNIZACAO_COMPATIVEL`. Larger consistent
frames no longer reach the lengthless handler. No server response was added.

Five regression failures demonstrated that 21-, 24-, and 65,535-byte frames
were delivered before the exact-size patch and that the size policy was missing.
The fixed little-endian 20-byte fixture, all truncated prefixes, null storage,
mismatched discriminants, inconsistent lengths, oversized frames, and
unaligned immutable storage are covered. The updated architecture suite
passes 58,666 checks; the socket suite passes 221. Five focused Go merchant,
rejection, city-tax, and persistence-rollback tests pass without server changes.
`Build-Client.ps1 -Configuration Release -NoDeploy` completed the integrated
incremental build. Existing compiler warnings remain in unchanged legacy
source; this is not a warning-free build. The artifact stays in the ignored
build directory and the installed `project.exe` was not replaced.

Remaining boundary after the envelope trace: full downstream native grid/UI
and price parity was not established by that trace alone. The detachment
continuation below resolves the grid/cursor subset, not the complete UI.
The current server's snapshot-based sale
does not exercise this legacy callback. No visual client execution or
installation was performed; the record remains `CONTRACT`, not `CLIENT_TESTED`.

The subsequent arithmetic inspection reused the existing native instruction
export: the response truncates the quarter catalog price, applies integer
two-thirds for quarter prices `5001..10000`, and halves those above `10000`.
The common equipment/Carry price block in `OnPacketSell` contains these bands, while Go
`onSellItem` uses a straight quarter price before its passive and city-tax
adjustments. That response evidence alone does not establish the complete
shop policy. The native loads use x87 `FILD`/`FMUL`. The response now uses
the same ordinary integer calculation as the quote through `NativeSalePrice.h`,
removing intermediate float32 rounding while preserving the existing index
guard and lifecycle. Fixtures cover the discontinuities, `16777223`, and
`INT_MAX`; the response does not receive the quote-only ability-185/item-412
overrides. Negative-price policy and final balance overflow remain outside
this arithmetic correction.
See the existing record's
[response arithmetic](../../.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md#response-price-arithmetic)
for addresses, exact boundaries, and the remaining adaptation requirements.

The 2026-10-01 quote continuation traces native grid type 3 and corrects
`SGridControl::MouseOver` through `NativeSaleQuote.h`: ordinary quarter-price
bands, the full-price ability-185 override, item 412 fixed at 800000, item 413
using ordinary bands, and the existing zero-catalog message condition. Integer
division preserves native nonnegative price precision without float32 rounding.
The quote now uses a fixed type-38 lookup proven from the native helper:
signed catalog words and instance bytes, the inclusive 3200..3300 exclusion,
catalog-only mount domains 2330..2389 and 3980..3999, and no refinement scaling.
The query is now shared in `NativeItemVolatile.h`: `BASE_GetItemAbility`
delegates only `EF_VOLATILE` to it, so existing item initialization, movement,
pickup, and use callers no longer retain a separate 7.69 type-38 calculation.
Other ability types, static/no-refinement helpers, and consumer state machines
are unchanged and are not approved by this focused evidence.
See the same record's
[sale quote arithmetic](../../.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md#sale-quote-arithmetic)
and [type-38 lookup contract](../../.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md#type-38-ability-used-by-the-quote).
Server payment remains unchanged, including the current item-412 quote/payment
mismatch; authoritative special-item/passive/tax policy is still pending.
The latest no-deploy incremental build passed with 60,987 architecture checks
(154 quote arithmetic checks, 2134 shared lookup checks, an exclusive type-38
routing regression, and eighteen response arithmetic/routing checks), 221 socket checks, and
asset/shader gates. No
candidate was installed or visually tested; no `CLIENT_TESTED` claim is made.
The published server tests in `aa5e88fb` characterize 98 current-payment
scenarios, including price-band boundaries, special items, merchant passive,
tax, rollback/retry, replay, caps, and encrypted snapshots. They do not settle
the pending authoritative payment policy and were not rerun for this client-only batch.

The subsequent server ingress correction (`64336041`) reads the complete
source type and position words at bytes 14/16 before sale dispatch. Carry
type `1` and positions `0..62` remain the allowed domain. Low-byte aliases
such as type `0x0101`, position `0x0100`, and negative words no longer sell a
different slot; other invalid sources cannot cancel a live trade before
rejection. The [same evidence record](../../.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md)
links the retained native 20-byte request builder and the ingress regressions.
This is `MODERNIZACAO_COMPATIVEL`: no request format, price, persistence
ordering, or confirmation opcode changed. Tests through `World.handle`
cover eight rejections without side effects, valid edge slots, replay, and
save rollback. The full Go suite and vet passed for that batch; these results
are reused for this documentation update, not rerun as client validation.

The native grid/cursor continuation now resolves the ownership transition:
the concrete grid vptr binds footprint/origin detachment to `FUN_0040f3a3`
and `FUN_0040f55d`. They clear occupancy, compact the list, and transfer the
visual to the caller without destroying it. Existing `PickupItem` and
`PickupAtItem` already match this core behavior; safe clipping and pickup
mesh scaling remain deliberate adaptations.

The global receiver previously described as a manager is actually the cursor:
its constructor publishes `DAT_005ccec0`, and exact slot `+0x98` resolves to
`FUN_0040a147`, the native counterpart of `SCursor::DetachItem`. It clears
the attachment and resets pickup style, with no model/score/appearance update.
The existing sale handler intentionally clears only aliases to the sold visual
before deletion, preserving unrelated interactions instead of copying native
unconditional cursor clearing. No functional patch or build is needed for this
resolved subset. The [evidence record](../../.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md#grid-detachment-and-ownership-transfer)
retains the concrete slots, functions, and remaining score/appearance, resource
binding, economic-policy, and real-client gates. This is static verification,
not `CLIENT_TESTED` status.

The appearance continuation resolves the native `FUN_00480a83` wrapper's
preservation gate, ability-41 copies, and refresh call order. The existing
`UpdateMyHuman` has corresponding steps; eighteen source-contract checks at
that stage protected their order without rewriting production code. The incremental
Release/Win32 architecture target passed 61,154 checks. Native callee behavior,
the enclosing human ABI, full score refresh, and
real rendering remain open. The [wrapper evidence](../../.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md#appearance-refresh-wrapper)
does not establish full appearance parity or `CLIENT_TESTED` status. No client
installation, product rebuild, or unchanged Go validation was repeated.

The refinement continuation resolves the isolated sixteen-byte `SANC_INFO`
layout, concrete human virtual slots `+0x38/+0x40`, and the scene's `Equip[4]`
refinement refresh. Seventeen layout assertions and two additional checks
passed in the incremental Release/Win32 architecture target (61,156 checks).
It also exposed a preservation difference: native refresh saves active
refinement, while the earlier `UpdateMyHuman` saved the old-state cache used
by costume/shadow lifecycle consumers. Initialization mutates active
refinement, so these snapshots are not interchangeable.
The [refinement evidence](../../.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md#refinement-layout-and-concrete-initialization-targets)
records the concrete bindings, inherited-stack continuations, and next gate;
complete appearance parity and real-client execution remain open.

The active-snapshot correction now uses `AppearanceRefinementRefresh.h` in
the actual wrapper. It preserves all sixteen active bytes before rebuilding,
restores only under the native nonzero-first-byte/head-not-32 gate, and leaves
the newly populated packet cache available to unchanged shadow-exit consumers.
Thirty-five new state/source checks cover distinct active/cache values,
cleared input, unsigned first-byte boundaries, head-index exceptions, all
sixteen bytes, repetition, and exactly one rebuild per refresh. With the
consolidated wrapper checks, Release/Win32 architecture validation passed
61,188 checks; the integrated `-NoDeploy` build also passed 221 socket checks
and costume/shader gates. This closes snapshot selection, not the remaining
initialization/costume/shadow rendering gates. No client was installed or run,
and no unchanged Go suite or native export was repeated.

The next orientation correction resolves concrete human slot `+0x48` and
its base virtual dispatch. Native left-weapon ability 21 equal to 101
preserves mesh pitch both mounted and unmounted; ordinary meshes retain
pitch reversal and the mounted full-turn addition. `HumanAnglePolicy.h`
now supplies both guarded production branches without changing logical
movement angles or mounted rider reset. Seventy-nine new checks include
the exact native float bits and weapon-101 bit-preserving pass-through.
Release/Win32 architecture validation passed 61,267 checks; the integrated
`-NoDeploy` build passed 221 socket checks and costume/shader gates.
The [angle evidence](../../.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md#concrete-angle-dispatch-and-weapon-101-exception)
also resolves the matched costume row/parity selector, which already matches
the candidate and requires no asset edit. Full costume post-processing,
enclosing ABI, and real-client rendering remain open. No client was installed
or run, and no unchanged Go suite was repeated.

The base-costume continuation now corrects IDs `4153..4156` after catalog/type
selection and before skin replacement. `BaseCostumeLook.h` applies the native
face/body meshes, zero skins, and six-part refinement/grade clearing while
preserving helmet skin and both weapons. Unrelated IDs and masked aliases
remain unchanged. The [native evidence](../../.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md)
retains the exact instructions and field bindings. Eighty-nine new checks and
seventeen look-layout assertions passed; Release/Win32 architecture validation
passed 61,356 checks, and the integrated `-NoDeploy` build passed 221 socket
checks and costume/shader gates. Class/skeleton selection, skin construction,
enclosing ABI, and real-client rendering remain open. No client was installed
or run; no assets or authoritative server behavior changed.

### First trade-check acknowledgement

The local confirm button opens after 2,000 elapsed milliseconds. The party
skill click uses the exclusive 1,000 ms attack interval. Both comparisons
handle tick wrap and small backward corrections.
[Field input checks](../bug-register.md#field-input-and-cooldown-follow-up-2026-12-09)

The [native acknowledgement contract](../../.agents/research/client748/flows/transport/trade-check-confirmation-contract.md)
now resolves `0x386` to human receiver `FUN_0052EAA9`, its concrete vtable
binding, and consumer `FUN_0052E684`. The consumer looks up control 617
(`TMB_TRADE_MYCHECK`) through the resolved container lookup and writes a
32-bit selected flag. It does not transfer items or gold. The old evidence
record's byte-write and unresolved-consumer descriptions were incorrect.

The active 12-byte header-only contract and optional-UI guards already match
this transition. The first server check acknowledges the owner and sends the
checked `0x383/156` offer to the peer; the second check remains an atomic
server-owned transaction. Published tests in `e92c5749` cover repetition,
revocation, fifteen rejection scenarios, exact decrypted recipient/envelopes,
and absence of first-check transfers or persistence. These unchanged results
are reused, not rerun for a documentation/comment-only batch.

The native size-policy body has a `0x386/12` entry, but its external invocation
remains unresolved; this is not proof of a live native transport rejection
path. Two-client trade, cancellation, disconnect, and logout/relogin remain
pending runtime gates. The acknowledgement record is `CONTRACT`, not
`CLIENT_TESTED`.

### Trade session consumers and emitters

The [native session trace](../../.agents/research/client748/flows/transport/trade-session-envelope.md)
now resolves human dispatch for `0x383` to `FUN_0052DC5D` and `0x384` to
`FUN_0052E2F6`. The offer consumer reads fifteen eight-byte items, gold at
148, check at 152, and opponent at 154. The closure clears local opponent,
check, and hover state before scene-type and panel checks. The previous
adapted handler returned early when the UI container was absent, retaining
stale local trade state. It now skips only visual cleanup in that case,
while preserving null scene/model and local-human guards.

Closing the trade invalidates its gold prompt. If the edit is open, the
shared prompt close also clears the draft and restores the configured focus.

The approval controls show the selected texture only while that side is
checked. Hover and press keep the unchecked texture for an unchecked control.
Offer changes clear the displayed approvals even with the pointer stationary.
This presentation change is `MODERNIZACAO_COMPATIVEL`.

This cleanup-order fix is `MODERNIZACAO_COMPATIVEL`; no packet, asset, or
server rule changed. Four source-contract regressions protect the order and
guards; two assertions failed before the fix. ArchitectureTests now passes
58,670 checks, SocketReceiveTests passes 221, and the incremental Release
`-NoDeploy` build passed with existing legacy warnings. The installed
executable was not replaced or run.

The complete Carry snapshot copies all 64 items and Coin even without an
inventory grid. It clears the trade flags before closing a visible Trade and
restores ordinary Carry after Trade closes. The flag order prevents an extra
cancellation. See the [native Carry contract](../../.agents/research/client748/flows/ui/carry-snapshot-contract.md)
and the [current inventory ownership contract](#inventory-window-ownership).

The previous UI2 cascade adaptation invoked the inventory toggle and closed
the other panels. G06 supersedes that behavior. Historical evidence from the
cascade adaptation includes six focused source assertions, ArchitectureTests,
SocketReceiveTests, and an incremental Release build. Native offer-removal,
other UI profiles and runtime window lifecycle remain open.

The outgoing continuation now traces invitation, acceptance, item insertion,
gold, check, and closure sends. Native insertion searches fifteen local slots,
copies eight-byte items, and writes the low byte of Carry position `x+9*y`;
hiding resets the empty positions to `0xFF`. Item/gold changes revoke checks,
and check toggling is throttled by 2000 ms. Send call sites independently
confirm `0x383/156` and `0x384/12`; the native size-policy body's external
invocation is still unresolved.

The record remains `TRACED`, not full interaction parity: the traced native
local-offer click branch returns without removing an item, whereas the active
client supports removal through an unchanged, server-validated offer snapshot.
Preserve that supported behavior and the active source/visual-ownership
safeguards; neither is to be deleted solely to match a native no-op. Resolve a
different reachable native removal route before claiming parity. The
additional pickup/drop and move routes construct item-use/sale/belt/move
packets rather than a direct trade-offer send; the right-button guards exclude
local offer slots. The drop fallback's scene delegation is now resolved:
Field calls the base scene, which forwards to the concrete container's mouse
callback and consumes a processed event. The container traverses live visible
controls; it is not a separate trade emitter. The separate cursor-world-drop
branch requires left-button down and constructs `0x272/32`, not an offer
removal. Current scene/container code already preserves the traced processed
return; no input source change is needed for this evidence batch. These scoped
findings do not prove global absence.

The offer-field continuation now separates insertion and invitation copying
from Field initialization and full panel cleanup. `DAT_013B71E8` stores a
pointer: the fields are offsets from the loaded ObjectManager, not from the
global's address. The initializer clears the entire 156-byte offer and marks
all fifteen positions empty; both inspected hide branches also perform full
cleanup. An apparent `+0xCE4` write in another function is float UI geometry
on its incoming receiver, not the manager's offer-position array. The record
and focused emitter export retain the decisive receiver/mutation instructions.
This does not establish single-item removal or its absence. A further native
removal trace needs a concrete manager alias/helper path or a native runtime
interaction supplying a new entry; do not repeat the same field query or
already inspected grid/scene roots. Preserve the active server-validated
removal behavior, keep its native-parity claim open, and do not let that
specific evidence gap block independent adaptation fronts.
Full native input-domain proof and two-client lifecycle validation remain
pending. This continuation changed evidence/documentation only, so previous product tests
and builds were not repeated; source checks are not client observations.

### Party intention validation

The server's internal invitation parser now accepts only the recorded
44-byte `0x37F` envelope and its DWORD target at `+40`. Public ingress already
enforced that size; the later-source 48-byte/WORD-at-`+44` fallback was unused
in the live flow and has been removed. Zero and values above `0xFFFF` remain
invalid invitation targets.

The 16-byte `0x37E` removal intention validates the complete DWORD at `+12`
before narrowing to a live entity identity. High-word aliases previously
selected a different member or became a voluntary leave after truncation.
They now leave membership, leadership, persistence, and publication unchanged.
Canonical zero/self leave and leader-authorized removal retain their existing
behavior, including leadership transfer and the encrypted clear/remove frames.

This is `MODERNIZACAO_COMPATIVEL`, reusing the existing
[Party contract](../../.agents/research/client748/flows/ui/party-panel-layout-lifecycle.md).
No packet layout, client callback, experience formula, or persistence contract
changed. Regression tests reproduced six removal aliases and later invitation
envelopes before the fix; coverage also checks repetition, borrowed request
bytes, exact handler envelope rejection, valid boundary IDs, and canonical
leave/removal. Existing invitation, expiry, permissions, party experience,
gameplay-space, and buff consumers remain covered. These are automated server
checks only: no client was built, installed, or run, and the overall 7.48 port
and language migration remain incomplete.

### Inventory window ownership

Keep local grid item copies owned while their visual controls are constructed.
Transfer the visual only after Carry or Cargo, trade, composition, or a
skill shortcut accepts it. A rejected insertion preserves the existing slots.

`CloseInventoryPeers` releases visible panels before a new panel sets the
Carry mode. Each window uses its own close function. The six artisan
windows clear staged items, previews, and confirmation state on close.
Artisan staging checks the Carry mode before it attaches an item.

`0x185` rebuilds Carry without running the inventory toggle. The packet keeps
the current shop, Gamble, AutoTrade, Cargo, or artisan window. It cancels
confirmations and editors that own a replaced Carry item. Cargo prompts keep
their own target. After rebuild, an artisan retains a staged slot if the
eight item bytes still match. A changed slot clears that recipe and preview,
keeps the window mode, and preserves ownership of any outstanding response.
This behavior is `MODERNIZACAO_COMPATIVEL`.

Release AutoTrade before changing Carry visibility. Its close uses that
visibility to distinguish selling from browsing. Seller mode can keep Cargo
as a paired panel. An inactive stock-shop close leaves the current Carry
mode and visibility in place. Keep an in-flight Premium Nell browser
purchase reserved until its response arrives.

Closing a visible merchant or Hell Gate store cancels its own confirmation.
Cancel an inventory item confirmation when the parent closes. A late close
for a hidden merchant leaves another window and its confirmation in place.

On local death, dismiss incompatible confirmations and inventory peers.
Bind skill apprentice purchases and city-war confirmations to their NPC.
Discard the pending city-war request when its NPC despawns or leaves range.
Preserve return-to-town and Resurrection prompts. Keep the result of a
submitted composition, bet, or Premium Nell purchase bound to its request.
NPC removal closes only the panels and prompts that own that actor ID.
The client also checks distance every 200 ms while an NPC interaction is
active. Use eight tiles for regular interactions and sixteen for Freyja's
donation. A lost banker clears its target. Backpack can keep Cargo open.
The server still validates distance, visibility, player state, and space.

### Auto-trade browse target validation

The [coordinated shop contract](../wire-opcode-catalog.md#ghost-shop-control-v1) supersedes the historical 0x397 response below.

The existing 16-byte `0x39A ReqTradeList` carries a DWORD target at `+12`.
The server now validates the complete value as a nonzero `uint16` identity
before looking up the ghost shop. Previously the lookup narrowed it first,
allowing high-word aliases to bind the buyer and publish an unrelated shop
snapshot. Rejected values leave the previous browse binding intact and send
no shop list; valid values still require a nearby registered shop and its
matching live owner binding.

This is `MODERNIZACAO_COMPATIVEL`: the request and 196-byte `0x397` response,
virtual clone identity, listing data, purchase validation, and persistence
contract are unchanged. It is not a new native-parity claim. Regression tests
first reproduced three high-word aliases through `World.handle`, then verified
their rejection, repeated invalid requests, borrowed-buffer preservation, and
the canonical encrypted response at both a normal ID and `0xFFFF`. Lifecycle
tests retain the dead/out-of-world buyer, range, missing-shop/owner, and stale
owner-binding rejections. The focused ghost-shop suite also covers purchase,
insufficient gold, atomic rollback, and stock exhaustion. This establishes
automated server coverage only; no client was built, installed, or run.

### Auto-trade visual ownership

`TMFieldScene::OnPacketItemSold` preserves the documented
[native item-sold contract](../../.agents/research/client748/flows/ui/item-sold-contract.md)
for `0x39B`: only the visible shop with the matching clone and an in-range
listing slot is affected. The delta clears its item, carry mapping, and price
even when its optional grid is absent, and hides the corresponding price label.
The server sends no replacement snapshot after each sale. Repeated deltas are
idempotent; an already absent visual needs no deletion. This internal state
synchronization is `MODERNIZACAO_COMPATIVEL`, with no wire change. The sale
notification, snapshot replacement, seller preparation, and both panel-close paths use
`WYD748_ReleaseAutoTradeItem` for detached visuals. Before deletion it clears
matching hover, drag, and sell-dialog aliases and detaches a matching cursor
item through `DetachItem`, which also resets the pickup cursor style. Null
items leave unrelated interaction state unchanged. Snapshot replacement
releases the old visual before allocating a new one; panel closure retains
the existing cargo highlighting, twelve-slot cleanup, and state reset.
Seller preparation restores cargo highlighting before releasing each visual
through the same helper. The price prompt owns the marked visual at the
selected Cargo slot. Confirm the visual and its item payload before reading
the price. Cancel a stale selection through the coin prompt close path.
On cancel, restore only the marked visual. A new visual in that slot requires
a new price selection.

This is `MODERNIZACAO_COMPATIVEL`. Packet layout, server authority, pricing rules,
and shop snapshots are unchanged. Source-contract checks cover all five
cleanup call sites, the shared helper's guards and release ordering, and the
cargo payload guard before offer creation. Executable policy tests cover
clearing each of the twelve offers, preserving other offers, repeated deltas,
and invalid indices; source checks connect that policy to the UI handler.
The incremental
`Build-Client.ps1 -Configuration Release -NoDeploy` build passed with
58,068 architecture checks and 221 socket checks. These checks establish
`AUTOMATED TESTED` policy and source-contract coverage, not execution of the DirectX
shop lifecycle. The candidate was neither installed nor run; a two-client
purchase while hovering or selecting a listing remains a pending runtime
gate, including repeated notifications and shop close/reopen behavior.

### Auto-trade purchase confirmation

The purchase dialog retains a control ID, not a copy of the selected offer.
Previously `SendReqBuy` used that ID to read the current snapshot without
bounds checks: a replacement snapshot could redirect an old confirmation to
a different item, price, or seller. Snapshot replacement and panel closure
now invalidate purchase-dialog message `646` and its argument. An item-sold
notification invalidates only the matching slot's confirmation. Other dialogs
are preserved, and hiding an already hidden dialog does not steal UI focus.

Before reading listing arrays, `SendReqBuy` resolves controls `653..664` for
the native UI (`653..662` for the imported resource), rejects missing local
state or a hidden shop, and requires a present listing visual and a nonempty,
positive-price offer. Resource-ID static assertions tie the resolver to the
active control constants. The existing request fields and layout are unchanged;
the Go `onReqBuyAutoTrade` remains authoritative for the shop, item, price,
tax, account state, persistence, and rejection of stale purchases.

This is `MODERNIZACAO_COMPATIVEL`, not a new native-parity claim. Executable
policy tests cover control boundaries, unsigned overflow, all twelve-by-twelve
selected/sold slot combinations, unrelated dialogs, and invalidation inputs.
Source-contract checks cover the cancellation and send paths. The incremental
`Build-Client.ps1 -Configuration Release -NoDeploy` gate passed with 53,577
architecture checks and 221 socket checks. No server contract changed, so
unchanged server tests were not rerun. `CLIENT_TESTED` remains pending: no
game was launched, no candidate installed, and no real purchase was made.

### Auto-trade listing presentation and rejection

`MODERNIZACAO_COMPATIVEL`. The server sends the catalog's insufficient-gold
text in the buyer's channel language through the existing `0x101` panel.
An attempt to buy an owned listing produces its own localized notice. Both
rejections occur before an inventory update or a persistence reservation.

The client draws a translucent black overlay under the item in each occupied,
priced Auto Trade slot. Empty slots use the original panel texture. Removing
an item from the grid also removes its overlay on the next frame.

### Auto-trade publication validation

The publish button checks the complete twelve-item `MSG_AutoTrade` array
through `field_interaction::HasAutoTradeOffers`. The inherited ten-slot scan
incorrectly rejected a shop whose only remaining offer occupied slot 10 or
11 (zero-based). Empty shops still fail locally. The existing
[native envelope](../../.agents/research/client748/flows/transport/auto-trade-envelope.md)
remains `0x397`, 196 bytes, with twelve offers; server validation is unchanged.
This is `MODERNIZACAO_COMPATIVEL`, not a new packet or parity claim.

The price prompt rejects zero before reserving Cargo or populating a listing.
Previously zero passed local validation, occupied a slot, and caused the server
to reject publication. The prompt remains open and focused for correction,
using existing message IDs. `IsValidAutoTradePrice` accepts
1 through the [gold limit](inventory-stack-and-cp-contract.md#gold-limit), which is also
the server's independently validated ceiling. No tax or purchase accounting changed.

The title prompt treats `all` as text. Only prompts with a balance source
interpret the same word as an amount shortcut.

Opening the price prompt now validates its caption, edit control, and Cargo
slot before changing the item highlight, prompt mode, or selected position.
The shared stack-split entry also rejects missing scene/container, item data,
or prompt controls before reserving its item. Existing control-ID aliases
already resolve native controls 626/627/630; no resource remapping was needed.
This is internal failure-path hardening (`MODERNIZACAO_COMPATIVEL`), with no
wire or server change. Source-contract checks enforce the validation order;
they do not execute the DirectX dialog or prove runtime interaction.

Stack-split entry now checks the pointer hit and exact Carry-grid identity
before selecting an item. The container broadcasts mouse events to visible
controls, and cell-coordinate truncation is not a hit test; previously an
outside Shift-click could select an unintended source. Prompt controls are
resolved before selection, and an already-visible shared prompt rejects the
new intent without replacing its selected item or mode. Source-contract tests
cover both rejection paths. This preserves the existing split packet and
authoritative server validation; it is not a new native-parity claim.

Split confirmation now establishes membership in the live Carry grid before
dereferencing the non-owning selection. A removed source closes the prompt;
invalid quantities keep it focused for correction. The shared quantity policy
requires a byte-sized stack and leaves both resulting stacks nonempty, so zero
is no longer sent to the server. Confirmation and cancellation both clear the
split mode and pointer and restore the highlight only for an item still owned
by the grid. Neither path removes an item or edits its quantity locally.
The existing 24-byte `0x2E5` request is unchanged. Executable policy tests cover
quantity boundaries and invalid/foreign grid selections; source checks connect
those policies to the scene's send and close paths. The focused Go command
`go test ./internal/game -run 'Test(SplitItem|DeleteItem)' -count=1` passed,
including malformed requests, full Carry, quantity boundaries, independent
UIDs, repetition against the remaining quantity, and save rollback. Persistence
tests use the existing in-memory store double, not a live database. Real dialog
execution remains untested and is not inferred from these checks.

`TestSplitItemOutboundSlotSnapshots` adds 18 executable server scenarios across
the first, middle, and last visible Carry slots, all three `EF_AMOUNT` effect
positions, and successful/failed saves. It observes the persistence boundary
before any confirmation is queued, checks both stacks in the account snapshot,
then decrypts the two actual `Session.Send` frames. Each must be a 24-byte
`0x182` addressed to the player, source slot first and destination second, with
the exact authoritative item index and all six effect bytes. A failed save must
restore both slots and send their original contents, including the empty
destination. UID and timestamp metadata remain outside the eight-byte wire
item. `go test ./internal/game -run '^TestSplitItem' -count=1` passed for this
test-only addition; the existing client frame gate and local slot application
are unchanged, so the earlier client build remains applicable. This does not
execute the C++ scene or validate a live database transaction.

`AUTOMATED TESTED`: executable client policy tests cover all 4,096 occupancy
patterns and negative item sentinels; a source-contract check ties the policy
to publication before sending. Go tests accept an isolated offer in each of
the twelve slots, preserve its cargo position and price, and reject empty
shops and forged items. Price policy tests cover zero, negative values, the
prompt ceiling, and 64-bit extremes; source checks verify rejection before
listing mutation. Go tests cover price boundaries in all twelve slots and
prove parsing leaves Cargo unchanged for accepted and rejected requests.
The focused parser/purchase suite and incremental
`Build-Client.ps1 -Configuration Release -NoDeploy` passed (58,200 architecture
checks and 221 socket checks). No candidate was installed or game launched;
publishing and buying a final-slot offer remains a pending client runtime gate.

## TCP buffering

`CPSock` compacts only the consumed prefix before receiving more bytes and
retains the full unread suffix, including a read that exactly fills the
remaining capacity. A stale asynchronous notification returning
`WSAEWOULDBLOCK` preserves the connection; orderly shutdown still reports
disconnection. Framing validates the size and waits for the entire packet
before it consumes a rolling receive key. Production never configures that
key: `CPSock` zeroes `RecvQueue` and has no setter, so only the socket tests
exercise the rolling receive path.

This is `MODERNIZACAO_COMPATIVEL`: packet sizes, encryption, opcodes, and
server behavior are unchanged. It is independent of the user's resolved
connection failure caused by an incorrectly configured IP address.

Outbound appends also reclaim the already-sent prefix before checking queue
capacity, retaining the encrypted pending suffix without changing its bytes
or order. Automatic sends consume a configured rolling key only after the
frame is accepted into the queue, not on local size/capacity/socket rejection.
A partial flush does not undo an accepted frame's key. The Go server's
`wire.CharList` currently sends zero `SecretCode` bytes and therefore does
not activate rolling keys; the capacity correction applies in that mode too.
Explicit-key sends remain independent of the automatic sequence.

Flushes reject invalid cursors without erasing the queue and return failure
for definitive Winsock errors. Positive short writes continue until the
queue drains or `WSAEWOULDBLOCK` retains the unsent suffix. The active connection
entry point subscribes to `FD_WRITE` and accepts event registration only on
its zero success result. `NewApp` routes notifications through the tested
socket dispatcher: write-ready retries pending bytes, events for a different
socket are ignored, and read EOF, close, or event errors use the existing
scene disconnect notification. A repeated close after cleanup is ignored.
The event/error decoding and write retry rules follow Microsoft's
[WSAAsyncSelect contract](https://learn.microsoft.com/en-us/windows/win32/api/winsock/nf-winsock-wsaasyncselect).

These outbound changes are also `MODERNIZACAO_COMPATIVEL`, not a new native
parity claim. Production C++ and the Go login contract were inspected; the
existing cipher and key derivations are unchanged. No new native/Ghidra or
asset research was needed for this internal queue-state correction.

`SocketReceiveTests` compiles the production socket implementation and covers
every split of an encrypted frame, repeated incomplete reads, buffer
compaction, exact-capacity reads, would-block, and peer shutdown using local
TCP. Outbound regressions reproduce rejection and capacity failures before
the fix, then verify unchanged pending ciphertext, decoded frame order and
payload, key progression, explicit keys, and zero-SecretCode operation.
Additional tests reproduce the previous false-success send error and invalid
cursor data loss, then cover bounded real TCP backpressure, exact-byte retry
delivery, synthetic event dispatch, fatal retry errors, and failed event
registration without creating a window. Actual Windows message delivery and
scene behavior in the game remain untested; synthetic notifications do not
establish those gates. Socket identity filtering covers different handles.
While a new stream connects, only `FD_CONNECT` is accepted, so queued read,
write or close messages of a closed socket with a reused handle value are
ignored; a stale `FD_CONNECT` or a synchronously completed connect remains
indistinguishable. A graceful `FD_CLOSE` first drains bytes still in the
socket, delivers complete frames, then disconnects once. The receive
allocation has 64 KiB of zeroed slack after the 128 KiB window. These three
items are source changes from 2026-11-01 (A18-03, A18-04, A18-05); the
`SocketReceiveTests` gate and client acceptance are pending. Both login connection paths now
queue the raw four-byte `InitCode` through the same output buffer as encrypted
frames. A short send or `WSAEWOULDBLOCK` retains the unsent handshake prefix
before the first frame; a definitive send error closes the socket. Loopback
tests verify the handshake bytes, frame ordering and decoding, rejection of a
duplicate handshake, and definitive send failure. The Go session test accepts
a split `InitCode` followed by the first frame in the same write. Actual
asynchronous Windows notification delivery remains a client-runtime gate.
Closing or destroying a socket now releases any live handle and clears the
previous session's cursors, queued keys, and counters before a reconnect.
Focused tests cover that teardown and an idempotent second close.
The unused `StartListen` server-listener path, `ReadMessage2` alternate
parser, `SingleConnect` duplicate connection path, explicit-key send facade,
and send-queue compaction facade were removed after checking their callers.
The active client still uses the same outbound socket owner for login, field
traffic, and migration;
the native 7.48 socket-owner record supports that boundary. This removal
does not alter handshake bytes, packet framing, or server behavior.
Malformed frame length, rolling keyword, or checksum now closes the stream
and notifies the scene through its existing disconnect path. Previously the
read loop stopped without closing, so an invalid frame could be retried at
the same cursor on later notifications. This is compatible error handling;
valid packet bytes and dispatch behavior are unchanged. Parser tests cover
all three errors, and a source contract checks close-before-notify ordering.
The parser also returns no packet view when checksum validation fails, so a
caller cannot accidentally treat that rejected frame as dispatchable.
`Build-Client.ps1` runs this gate before building or installing a candidate.
Validation: 221 socket checks, 52,020 architecture checks, the focused Go
handshake tests, and the incremental Release `-NoDeploy` build passed. Status:
`AUTOMATED TESTED`, not `CLIENT-TESTED`; the game was neither installed nor
executed for this batch.

## Motion/emote `0x36A`

The native 7.48 client sends a 20-byte emote request and waits for its own
returned frame before allowing the next emote. The server validates a living
character, accepts only ordinary motions with zero Parm, replaces the claimed
ID and Direction with authoritative values, and echoes to the owner and
visible observers. A dead character cannot use this route to restart an
animation. The death transition also clears any pending emote because its
late response is intentionally ignored; otherwise revival could leave emote
input blocked. Scene-owned effects are allocated only while their container
exists, avoiding a leak if that container is absent. The
[native flow record](../../.agents/research/client748/flows/transport/motion-emote-roundtrip.md)
holds the wire offsets and evidence; client execution remains pending.

The adapted client starts the pending emote and key cooldown after the socket
queue accepts the request. The owner echo must match the motion and use zero
Parm. The pending gate expires after 1500 ms. The legacy frame has no request
ID, so identical motions share the same echo value. A keypad character uses
its own scan code for suppression. A subsequent skill shortcut works as usual.

### Legacy skin animation dispatch

The skin-31 attack remap in `TMHuman::SetAnimation` previously cast motion
values `4`, `5`, and `6` to pointers and wrote through them, causing an invalid
low-address access whenever this branch ran. `SkinMotionPolicy.h` now changes
the enum value instead: attacks 1/2/3 select attacks 4/5/6. Other attacks,
travel, death, and emotes remain unchanged, as do other skins. This is
`MODERNIZACAO_COMPATIVEL`: an internal memory-safety correction preserving
the source's existing selection rule, not new native-parity evidence. No
packet, animation table, asset, server state, or ownership contract changes.
The source regression failed before the correction. Executable tests cover
all three remaps and unchanged motions for skin 31 and four other skins.
`Build-Client.ps1 -Configuration Release -NoDeploy` passed with 61,136
architecture checks, 221 socket checks, shader/asset gates, and the incremental
production build. Repository layout/local links and `git diff --check` also
passed. Status: `STATICALLY VERIFIED` / `AUTOMATED TESTED`, not `CLIENT-TESTED`.
The installed executable was not replaced; visible skin-31 attacks in the
running client remain pending.

## Active score layout

### Zero-HP death transition

The server sends the authoritative `0x181` vitals snapshot before `0x338`
kill confirmation on lethal mob damage. The source client now enters `Die()`
when a valid vitals snapshot sets HP to zero, even if kill confirmation is
delayed or absent. A later `0x338` remains idempotent through `Die()`'s
existing guard. Pending travel motion may not restart a dead character's run
animation. These are coordinated-client resilience changes, not claims that
native 7.48 derives death from `0x181`.

The numeric HP cell and the textured HP orb are separate controls. The native
compact HUD has a main HP progress control (`TMP_HP_PROGRESS`) and a translucent
overlay (`TMP_HP_PROGRESS_TR`). Progress reaching zero does not suppress the
controls' panel art; the overlay also uses a negative texture set. Both vitals
updates and score refreshes now hide both visuals at zero HP and restore them
when HP becomes positive. No asset bytes or general renderer behavior changed.
The field scene can open the respawn prompt when the death animation finishes,
and its mouse handler has a click fallback.
The compact 7.48 input adapter previously discarded dead-player clicks before
that fallback; it now preserves the same dead-player, familiar, and town checks.
The route rejection preceding the logged death has no proven causal link to
kill confirmation or respawn.

The later screenshot still showed looping movement and no respawn prompt after
death. `Die()` previously truncated future route points but left active route
indices and movement state in place, so `FrameMove` could continue advancing
the route. It now freezes the route at the current position. It also enforces
the one-shot death animation and resets its start time after `SetAnimation`:
that method can return early if the mesh rejects the death clip, otherwise
leaving the previous run animation's loop state in place and preventing the
completion callback that opens the prompt. Late non-revival motion packets are
ignored while dead. These are source-level resilience fixes; the screenshot
alone cannot identify which of these paths occurred at runtime.

The source build and architecture tests passed (51,987 checks). The Release
candidate containing the death-state, HP-orb, input-adapter, route-correction,
and shared-terrain changes was copied to `client748/project.exe` with matching
SHA-256 `7F5430279644A8B285BBBE1F04628B6B8C49DBF3528047C0379C39862255E96E`.
The server game and wire package tests passed. Death animation, orb appearance,
route correction, and respawn interaction in the running client remain untested.

The native field tick also sends a 12-byte `0x289` recall request if the
character remains dead for more than three minutes outside the restricted
town tiles. The compact 7.48 scene previously returned before that fallback;
both scene lifecycles now share the timed decision and send a zero-initialized
request once. The server still decides whether revival is valid. The Release
`-NoDeploy` build and 51,995 architecture checks passed for this change, but
the resulting executable has not been installed or tested in the running
client. This does not prove that the earlier five-second prompt or visible
death effects work.

The five-second prompt countdown now uses its own recall start time instead
of the unrelated server-selection timer. After sending `0x289`, the pending
flag also prevents the portal effect from replaying during the remaining
timer-cleanup interval. This is a source-level lifecycle correction; it does
not change the packet or claim a completed in-client respawn test.

The same recall request no longer clears `m_cDie` or starts the revival
animation locally. A rejected or lost request therefore leaves the character
dead; only the server's positive-HP `0x181` response clears that state and
starts the revival animation. The request-time effect remains cosmetic. A
source contract check covers the separation, but a running-client respawn
test remains pending.

The server death publisher includes the victim in its nearby-player query;
`TestPublishPlayerDeathReachesVictimAndVisibleObservers` covers delivery to
the victim and observers. The client kill-confirmation handler now also
handles an attacker absent from the local scene when formatting the
resurrection-item notice. Neither static contract proves the visible death
or respawn interaction without an in-client test.

The same kill-confirmation path now skips an unavailable inventory grid or
item backing record and omits the optional resurrection-item notice when its
Help list is unavailable. This prevents a partial FieldScene2 resource load
from dereferencing a missing control during death; it does not alter the
server's kill or restart packets. The Release `-NoDeploy` build and 52,002
architecture checks passed. The resulting executable was not installed or
tested in the running client.

The base scene creates and registers the respawn message box for both field
lifecycles. The compact 7.48 tick previously returned before the regular HUD
code that dismissed this modal prompt after authoritative HP recovery. That
dismissal now runs before the lifecycle split and applies only to message 11.
This is covered by a source contract check; visible dismissal still requires
an in-client test.

During air travel, the `0x181` handler previously updated the local entity's
HP but skipped the ObjectManager score along with the temporarily suppressed
HUD redraw. The compact respawn prompt and recovered-HP dismissal read that
score, so a lethal snapshot could leave them looking at stale HP. The handler
now copies only the four resolved HP/MP fields for the local character even
while air travel is active, preserving unrelated score fields. Nonlethal
in-flight HUD redraws remain gated. A lethal snapshot now enters `Die()`
before that visual gate: death cancels flight, so the same `0x181` redraws
the local HP bar at zero instead of waiting for another packet. Air-travel
completion also no longer restores a pre-death animation over the corpse. The server
already handles death during air travel without granting its pending destination.
This `MODERNIZACAO_COMPATIVEL` changes neither the 28-byte vitals contract nor
the `0x289` restart request. A source contract guards the ordering; client
execution remains unavailable. A subsequent client-side flight fix captures
the preflight visual origin and explicitly cancels the route during death,
including death signals that arrive before HP reaches zero. It discards the
pending displacement, restores the origin and mount, and skips the flight-end
packet. An unrelated server-authoritative teleport instead keeps the new
position, discards only the flight displacement, and likewise skips the
flight-end packet. Ordinary arrival still uses the existing 7.48 start/end
wire contract. The server now clears its pending route when publishing the
death, without waiting for the next client packet; a late end still cannot
grant the destination. The shared player-movement path also refuses to publish
an `ActionStop` (`0x367`) route at zero HP and discards any pending route before
another authoritative step can advance. Focused tests cover a late stop, an
in-flight route, and normal routing after HP recovery. This is
`MODERNIZACAO_COMPATIVEL`; source and
pure-state client checks and focused server tests cover the branches, but
the running-client appearance remains unverified. Air-travel start now leaves
state untouched when the scene's effect container is unavailable; ordinary
completion skips its cosmetic effect if that owner disappeared, while still
sending the existing end packet. The wire and server destination rules remain
unchanged. The death clip's optional particle, class-specific death effects,
and recall, teleport, and relocation countdown visuals also allocate only
while the scene owns an effect container. Missing cosmetic ownership cannot
suppress the recall packet, death sound, or death-state transition.

The final incremental Release `-NoDeploy` build and 52,018 architecture
checks passed for this batch. The executable was not installed or run.

### Air-travel landing

The client descends toward the current terrain height during the landing
phase. Each frame scales the descent by elapsed time and floors it at the
terrain height. Completion keeps the existing phase timing and sends the
existing flight-end request. The server still authorizes the destination.

### Arrival effect height

Place the remote arrival effect at the signed terrain sample times 0.1.
Use the resampled height after local Warp. Keep the established Judgement
offset, actor motion, and packet format.

### Shared static route maps

The rejected `0x366` route at 2026-09-23 16:59:35 ended at `(3647,3112)`.
The server's `data/world/maps/HeightMap.dat` records blocked height `127` there,
but the client terrain tile plus static object masks reconstruct height `-88`.
The client originally accepted that destination, while the server refused it.
The denial preceded the lethal hit; it does not by itself explain the missing
death/respawn UI.

The 7.48 client's `Env/AttributeMap.dat` is the more populated attribute
asset: its consumed 1,048,576-byte payload has 97,102 nonzero cells, versus
88,069 in the former server asset. It contains 9,033 populated cells absent
from the server asset; none are populated only in the server asset. The older
server asset also had 206 bit patterns not contained in the corresponding
client bytes, including 193 server-only blocked cells. The choice is therefore
the 7.48 client payload, not a bitwise union of potentially conflicting maps.
The client retains its four-byte asset trailer, which its loader ignores;
the server stores exactly the consumed payload. The server asset SHA-256 is
`995FAC5A89E14B2A08DC39B4E922DF33FD7AB31E52763A1E7598F41BFED09C4E`.

The server's 16,777,216-byte `HeightMap.dat` is the complete world-height
source. The client has only 96 terrain tiles, so reconstructing a global map
from those tiles would erase or block regions that still exist on the server.
An exact copy is packaged at `SOURCE/CLIENT/client748/Env/HeightMap.dat`. Client
startup rejects a missing or malformed copy. `BASE_ApplyAttribute` projects
the shared global heights into each route window at initial load and during
neighbor transitions. Attribute bit 2 blocks in-world cells. The projection
marks cells beyond the 4096-tile world boundary as blocked before consulting
the attribute map. It requires a destination and a size within the row stride.
The terrain tile and object masks provide rendering geometry. Dynamic collision
changes are separate. The shared height payload SHA-256 is
`B83A9DE78A32A79FC2647699EB44BE1561BED62FBC48EAA7165BA26C1297C640`.

Field and selection startup keep terrain and object nodes local until both
loads succeed. The scene tree owns them after attachment. Each terrain
shade vertex samples the loaded block at its coordinates. When that block
is missing, the shade uses the nearest edge of the current tile.

Route prediction rejects blocked destinations before testing signed height.
A diagonal requires a reachable orthogonal neighbor. Attack prediction
checks the origin, every transition, and the target on the same grid line.
A height difference of 8 rejects a step. Two blocked neighbors close a corner.
Approach checks can return the last reachable cell at a cliff. Exact checks
reject the target. The server still validates each route and attack.

**WYD KR maps (2026-10-06).** The client `Env/AttributeMap.dat` payload, its
`HeightMap.dat` and the server `data/world/maps` copies are now the WYD KR maps,
byte for byte (product decision: the 7.48 version is modernized with the KR
world data). Same formats and bit meanings (`0x01` town, `0x02` blocked,
`0x08` house, `0x10` portal, `0x40` PK). Relative to 7.48 the KR attribute map
adds 28 portal cells (Noatum `(1052,1708)` <-> Karden Outpost `(3648,3108)`,
Kingdom War Field `(1056,1724)`), removes the PK bit from the dungeon fields
and adjusts town areas; the KR height map differs mostly in fields without
7.48 terrain, plus small changes in Fields 2611 and 1830 (Kefra hall walls).
The Kingdom War Field prompt uses `UIString` row 343. A missing locale row
uses the English destination name.
Of 8,258 server points checked, only NPCGener `(1988,1754)` changed, from
blocked to walkable. The client trailer is `BASE_GetSum` of the payload
(`0x027B1D17`). Attribute payload SHA-256 `B527E85E712DE4FDDF0CE9C833CC089B5E032E15055797C9456D87FAEB54264F`, height
`032E5A1F6433F4DDC9559E6565C139782423A6A67A2875BD82E7D8FC5BD00740`. The
hashes quoted above are the earlier 7.48 identities.

**WYD KR terrain (2026-10-06, `MODERNIZACAO_COMPATIVEL`, client only).** The
whole client `Env` folder (except the attribute/height maps above) now comes
from WYD KR: 123 `Field*.trn`, 119 `Field*.dat`, `Character.trn`,
`EnvTextureList3.bin` and the tile textures; `Mesh/MeshList.txt`,
`Mesh/MeshTextureList.bin`, `object.bin` and the 614 meshes/textures they
reference but the 7.48 runtime lacked were added. No wire or server data
changes. Format deltas handled in source:

- KR `.trn` tiles keep 12 bytes but store `u16` texture indices:
  `[0]` height, `[1]` tile coord, `[2]` mask coord, `[3]` reserved,
  `[4-5]` tile index, `[6-7]` mask index, `[8-11]` color (7.48: byte indices
  at `[1]`/`[3]`). `FileTileInfo` lives in `TerrainTileMapReader.h`.
- `EnvTextureList3.bin` is a 2048-entry modern list: front tiles at
  `index + 10` (10..283), mask tiles at `index + 1024` (7.48: `+ 256`); the
  fixed mask textures move from 344/`nIndex + 286` to `1024 + 88` and
  `nIndex + 1024 + 30` (same `MTile` files). `MAX_ENV_TEXTURE` is 2048.
- `MeshTextureList.bin` has 3048 entries (`MAX_MODEL_TEXTURE` 3048).
- `MeshList.txt` uses indices up to 3097; `MAX_COMMON_MESH` is 3200. With the
  previous 3048 the loader rejected the whole list and the client stopped at
  startup ("Initialize Mesh Manager Failed"). The limits now live in
  `RuntimeAssetLimits.h`, and `RuntimeAssetLimitsTests` checks the shipped
  files against them.
- `object.bin` has 4096 masks with the same encryption and checksum
  (`MAX_OBJECT_MASK` 4096); the first 2048 decoded masks match 7.48 except one.

KR files not loaded by the source (`Field0815/0816/0915/0916.trn` with empty
names and `.map` files) were copied as is. Still missing in both 7.48 and KR:
81 MeshList entries (for example `abox01/02.msa`, referenced by KR fields)
and 162 mesh textures; their objects are skipped as before. SHA-256:
`EnvTextureList3.bin` `8EDD784FA526FD23CA3952C11D3C0AE026808140140E4C5FBE7575A7B669C5B2`,
`object.bin` `2086031704EDCD84D7A714A5E3A413E0EC0D9E9757BBF8400C8E017CC6AD32C0`,
`MeshTextureList.bin` `B553CE580BF73EC5A4D00BDD1D87C6EE71554AA3158A83BDA72DC55CA055FD64`,
`MeshList.txt` `137B706F371444B3D885B1320F00D4571B150D61AB79EC6D51B86B3DA6CC5BCF`.

Run `pwsh -NoProfile -File tools/client-assets/Sync-TerrainMaps.ps1` to check
both asset identities; use `-Apply` only to regenerate the derived copies.
`Compare-TerrainCollision.ps1 -RequireParity` compares the route maps and
also reports the original tile/object reconstruction. In the 41-by-41 area
around `(3647,3112)`, all 1,681 static route cells and their route-height
edges now agree; the legacy terrain/object reconstruction still differs in
height at 36 cells. With the same attribute mask on both surfaces, 12 of
those cells are walkable in the reconstructed terrain but blocked in the
shared route map. Another 24 cells are walkable in both maps but have
different heights (at most six height units). No cell is blocked only in the
reconstructed terrain. A wider 81-by-81 sample around `(3648,3136)` also has
zero static route-map disagreements. At the rejected destination, both route
maps now read `127`; the original terrain/object reconstruction reads `-88`.
These are asset and source checks, not an executed-client observation. The
route-map identity prevents this static mismatch from producing different
client/server route decisions, but the rendered terrain and static route
surface are not equivalent in this sample. Dynamic collision and visible
death/respawn behavior remain unverified in the executable client.

The server now overlays permanent ground-object collision onto its private
HeightMap copy during world creation. Object identity, position, and rotation
come from the 96-row `SOURCE/SERVER/data/world/init_items.csv`; mask geometry comes from
the active client's `g_pGroundMask[10][4][6][6]`. A gate opening clears those
cells only after key consumption is persisted, matching the `0x374` update
sent to observers. Automated tests compare all 1,440 mask cells against the
client source, reject overlaps among the CSV objects, and check route blocking,
successful opening, and persistence rollback. The exact 5,760-byte table
also matches both native 7.48 executables at file offset `0x001BED50`;
`FUN_005554CC` references its VA `0x005BED50`. The automated test pins the
native table hash, so the active client/server mask geometry has native
evidence. The client collision primitive rejects invalid mask indices,
invalid rotations, and missing height data. It applies each mask cell
that overlaps the interior of the current window. Opening restores the
immutable height for those cells. Automated tests cover a clipped left
edge. In-game gate transitions at the window edge remain pending.

The server now stops any pending authoritative route and sends its current
position to the owner when it rejects a `0x366` route. This is a coordinated
client/server extension using the existing 52-byte `0x366` action envelope
with `Effect=8`, zero speed, an empty route, and equal position and target.
The paired source client resets its local route at the authoritative position
without calling the teleport handler, clearing death state, or creating warp
effects. Corrections arriving after death are ignored by the client; dead
players do not receive new corrections from the server. This effect value must
not be sent to an unmodified native client: its generic illusion handler would
interpret the value as a teleport. The server does not accept a blocked
destination or advance its own position. Focused tests cover the packet,
rejection, and dead-player guard. This is a desynchronization safeguard, not a
map fix or evidence that death and respawn UI works in the running client.

The [canonical contract](../SCORE.md) replaces the historical 48-byte layout.
The current size is protected by `static_assert` in
`SOURCE/CLIENT/TMProject748/internal/core/WYD748Compat.cpp` and by the encoder and
tests in `SOURCE/SERVER/internal/wire/score.go` and `score_test.go`. Changes must
also cover every packet embedding the score.

## Quest countdown and fairy duration audit (2026-10-12)

Classification: `EXTENSAO_COORDENADA` for public quest-zone countdowns;
`MODERNIZACAO_COMPATIVEL` for the remaining-time projection and timer lifecycle.
The existing 16-byte `0x3A1` envelope carries a positive duration at offset 12
with signal ID `0x7530`; zero hides the counter. Native dispatch evidence is
recorded in `.agents/research/client748/flows/ui/instance-runtime-counter-controls.md`.
Native HUD construction and teardown remain untraced, so this is not a claim
of complete native visual parity.

Quest admission sends the rounded-up seconds until the existing global
ten-minute reset, not a new personal ten-minute allowance. Leaving the public
zone or its reset sends zero once. Private instance membership owns the same
HUD and is excluded from public quest admission, guards and reset recalls.
Retiring a previous quest flag must not erase an instance countdown.
Character logout clears the flag before another character reuses the session.
The client updates the counter every frame, clamps expired durations to zero,
handles unsigned tick wrap, and hides it when the scene lifecycle ends.

Fairies use remaining days, hours and minutes rather than an absolute expiry
date or an extra unrelated hour suffix. Expiry effects are a wire-copy
projection; authoritative item identity, expiry metadata and stack quantities
remain unchanged. Item echoes tolerate only those presentation differences.

Audit corrections include instance/quest HUD ownership, character-state reset,
and serialized append-only launcher publication. New tests cover admission,
exit, reset, instance overlap, closed sessions, deadline rounding, timer expiry
and wrap, and immutable item projection. Client Release `-NoDeploy` passed
1,158,490 architecture checks, 231 socket checks and 56 source-launcher checks.
The final asset gate passed 1,159,824 architecture checks. Four new sound-table
entries referenced absent files (`menu04-B.wav`, `fireball.wav`, `firearrow.wav`
and `weath03.wav`); they were removed rather than replaced with unrelated audio.
All 333 remaining entries reference existing runtime files. The legacy repeated
ID 220 is preserved; dependency validation does not redefine loader ordering.
No audio listening or native audio-equivalence claim is made.
The source launcher is not the deployed legacy launcher and is not included in
the live patch. Executed-client visual validation remains pending.

The full Go race run passed every package except one game test that exposed
the missing character-reset flag. A JSON game rerun isolated that single
failure; all other game tests, including PostgreSQL committed-disconnect
recovery, passed without race reports. After fixing the reset, focused race
tests for character reset, quest timers and wire projection passed, and
`go vet ./...` passed. This is reused integration evidence plus a verified
repair, not a claim that the entire suite was rerun after the repair. Portal
tests (four), type checking and production build passed; admin-PIN tests
(four) passed. Player settings were excluded from the commit and patch.

## Mount rider offsets (2026-10-14)

Riders sank into several imported KR mounts (for example KR Iceland Wolf 6011)
because `TMHuman::Render` used 7.69 offsets that know none of the KR mount
types. `MountRiderOffset.h` now reproduces both native binaries:

- Native 7.48 `WYD.exe` `0x504040..0x5042bd`: rules for mount types 20, 25,
  28, 29 and the class-40 rider; everything else uses the default
  `(-0.37s, 1/s, 0.2s)`.
- KR `WYD.exe` `0x5588cc..0x558db0` (x87 constants stored as doubles): extra
  meshes for 20/29 and types 31, 34, 35, 38, 41, 48..53 and 59. The sequence
  was emulated over 580,800 input combinations; the port matches all of them.

Native mount items (`m_bImportedMountVisual == false`) keep the 7.48 rules for
types 20/25/28/29; imported KR visuals and costume mounts use the KR rules.
The removed 7.69 adjustments had also shifted native type 20/29 riders.
Classification: `PARIDADE_NATIVA` for native mounts, KR-binary evidence for
imported ones. `MountRiderOffsetTests.cpp` checks 33 emulator vectors, the
native cases and the render wiring. Visual confirmation in game is pending.

## KR costume mount import, second batch (2026-10-14)

An audit of the KR `ItemList.bin` (164-byte rows, XOR `0x5A`) found 46 KR
costume mounts (4236..4299) missing from the import table. Their visuals come
from KR `MountDataV.bin` (28-byte rows: type, mesh0..2, skin0..2, sanc0..2,
float scale), selected by the KR item's field at offset 64. 39 have every
mesh and texture in the shipped client and their textures are already
registered in `MeshTextureList.bin`; they were imported with their KR indices:
4236..4240, 4242, 4243, 4250, 4251 and 4270..4299. Seven lack meshes in both
the client and the KR reference and stay out: 4244..4249 and 4252.

- Server: `itemlist.csv`/`Itemname.csv` rows clone the KR mount premium
  contract (icon 2821, `EF_CLASS 255`); shops ShopKRMt02/03 were filled to 27
  and the new ShopKRMt04 (generator 5226, Armia 2116,2104) sells the rest.
- Client: `ItemList.bin` rows, `Mounts-KR.json` (with `visualSource`) and the
  `kImportedMounts` table. Tests: 98 KR mounts in the catalog, shops and
  `ItemList.bin`, and a visual row for every new item.

A final review compared every visual row with `MountDataV.bin`. The KR timed
and premium mounts (6000..6014, sources 2962..2964 and 3975..3999) also select
their visual through field 64, and their rows had been shifted: for example
Dragon_Red drew a tiger and Iceland Wolf used the tiger skeleton instead of
the wolf (`wf01`, type 28). Those rows and 4233/4234 (Barbarian Horse/Boar)
now use the KR data; every model, texture and texture registration exists.
6003 (Immortal Courser) was wrongly marked as missing assets and is now
available, for 99 KR mounts in total. The authentic Carnival Mount (4220)
meshes `hs010120.msh` and `hs010220.msh` are absent from the supplied assets.
The full item ID and legacy selector 41 use the base `hs01` horse with +13 glow.
The legacy table keeps the existing visuals for the other 81 selectors.
Item 4225 keeps the KR executable's 0.9 scale. Its data lists 1.0.
Bone lists for every mount type match KR.
[Fallback verification](../bug-register.md#b0922-legacy-carnival-mount-selects-missing-meshes)

### Equipped mount effects (2026-11-09)

The adapted client restores the 7.48 Fire Tiger flames for items 2379 and
3990. It also uses the KR skin render dispatch for the Iceland Wolf (6011),
Dragon Lich (6012), and both Death Shadow variants (4191 and 4192). The wolf
emits pale mist, the dragon emits green particles, and both horses emit hoof
flames. The effects use the equipped mesh's bones and existing textures.
[Static evidence and validation](../../.agents/research/client748/flows/ui/mount-species-effects.md).

## Costume audit and refinement lock (2026-10-14)

- Refinement: costumes (`model.IsCostumeDef`) and every familiar-slot item
  (`Pos` bit 13: fairies, Firals, Angels) reject Ori/Lac refinement and Odin
  refinement in both the direct and the critical-persistence paths; the
  powder is kept. Fairy Water keeps its native fixed-target rule (+6 on
  Naiads/Grewpain). Tests: `refine_locked_test.go`.
- Missing textures: eleven imported renderers (4470, 4472..4475, 4485..4490)
  use `ch0101282..302.wys`, which the shipped `MeshTextureList.bin` never
  registered, so they drew untextured. `CostumeTable.generated.h` now exports
  the manifest textures and `InitModelTextureList` appends any missing
  row (`model_texture_748::RegisterTextures`, all-or-nothing, existing IDs
  preserved). No asset was patched.
- Correction, 2026-10-15: resolving `.wyt` to registered `.wys` names was
  insufficient for eight ShopCostum06 costumes. Types 6..11 must not delegate
  to native costume selection: only types 1..5 do. IDs 4157..4162 and KR
  4187/4188 now select explicit imported manifest renderers. Twenty-four missing
  part meshes were copied from the KR reference, with matching SHA-256 values;
  eleven additional texture registrations use alpha mode A. The manifest now
  has 143 items, 135 renderers and 187 texture dependencies. Catalog, ItemList
  and ShopCostum06 (generator 5227, Armia 2117,2104) identities are preserved.
  This is imported-asset adaptation, not native 7.48 parity. In-game rendering
  remains unverified; this local correction is not in the earlier publication.
- Still unavailable: 21st Hero's Costume (4418, type 231 has no renderer) and
  the KR rows whose meshes exist in neither client.

## Minimap header and BM transformations (2026-10-14)

- Minimap header: the empty band above the compact UI2 map is the native
  header (control 6136). WYD.exe binds 6136/6137 at `0x43fa91` and writes
  `"%s-%d"` (server group name, channel) into 6137 at `0x47a336`;
  `FUN_0044ca65` shows it at (0, -19) in the compact map and hides it when
  expanded. The port had hidden it as a placeholder; it now shows the label.
  The compact coordinates follow the native `"X: %4d  Y: %4d"` at (13, 120)
  inside the map; the expanded map keeps its row below (`PARIDADE_NATIVA` for
  the compact layout).
- Wolf/Bear animations: both forms use skin type 3 (`wb01`). MeshManager never
  fills `m_sAnimationArray[3]`, so the unmounted `SetAnimation` branch turned
  every motion into frame 0: the form slid and never attacked. That branch now
  reads the AniSound4 file indices directly, as the mounted branch already did.
- Transformation glow: the server now refines the transformed face as W2PP
  `GetCurrentScore` Type 16 does: `((Nature + level*2)/3 - BaseSanc)/12`,
  clamped 0..9, with BaseSanc 15/60/115/155/155 and +399 levels above Arch.
  This follows the W2PP reference, not recorded native-server evidence.

## Armia birth point and Arch hometown (2026-10-14)

- Armia birth point: the Armia city exit (login, recall and death respawn for
  Armia-bound characters, and the city-war exit) is now 2091,2100. Each
  login/recall/respawn picks a random walkable tile within ±5 on both axes
  (`World.homeCitySpawn`, private random source so gameplay rolls are not
  consumed). Mortals below level 35 still use the W2PP beginner field.
- Arch in the ice city: `character_templates.json` stored `merchant: 192`,
  hometown bits 3 = Nippleheim. Beginners hid it, but an Arch (never a
  beginner) inherited it and was born in Nippleheim. The template now stores
  0 (Armia) and `createArch` clears the hometown bits. Characters created
  earlier keep bits 3 until they bind a city with ChangeCity.

## Kingdom guard aggro (2026-10-14)

Kingdom guards (Aberes, K's GuardChief, Magician, Pikeman, Virago, Wizard,
Field Combatant and their `_` variants) wear Hekalotia 734/736 or Akelonia
735/737 capes. Like W2PP `GetEnemyFromView` (`g_pClanTable`), a guard no
longer picks a player of its own kingdom (cape via `KingdomFromCape`) as a new
target; it still targets the other kingdom and neutral players, and still
retaliates when attacked. Server only; test `kingdom_guard_test.go`.

## Transformation kept after face updates (2026-10-14)

Kibita citizenship and kingdom changes send `SendItem` for equipment slot 0
with the real face (citizenship metadata lives there). The client rebuilds the
owner's body from that face, so an active BM transformation vanished while
its affect icon remained. The server now re-sends the owner's visual
equipment (`restoreTransformationView`, only while affect 16 is active).
Test: `TestCitizenshipKeepsActiveTransformationVisible`.

## FPS and ping under the minimap (2026-10-14)

A WYD-Go HUD addition (`MODERNIZACAO_COMPATIVEL`, no wire change), hidden by
default and toggled by the local `/fps` chat command (never sent to the
server): a text row under the minimap coordinates shows `FPS: n  Ping: n ms`, refreshed every
500 ms. FPS is `RenderDevice::m_fFPS`; ping is the game socket's smoothed TCP
round-trip time from Windows `SIO_TCP_INFO` (`CPSock::RoundTripMs`, links
`Ws2_32.lib`), shown as `--` when unavailable. The row sits under the map
when the UI2 compact coordinates are inside it, otherwise under their row.

From client revision 16, the game socket sets `TCP_NODELAY`.
See [delayed client packets](../bug-register.md#bug-127--delayed-client-packets).

## Local instance, equipment and inventory follow-up (2026-10-15)

The client batch is published in patch 10027, with the native icon halo
follow-up in 10028; server changes remain local.
Internal lifecycle changes are `MODERNIZACAO_COMPATIVEL`; existing packet
layouts are unchanged. Other changed flows still lack in-game acceptance.
The owner's subsequent 10027 screenshot confirms that the dull-icon report
persists, including Glihtning Stone. The inventory-lighting change must not be
described as a successful visual repair. Patch 10028 restores the separate
native per-item halo omitted by SGridControlItem, plus its sine pulse,
alpha retention and UV. Automated tests/build passed; visual acceptance
of 10028 remains pending. No server restart was performed.

- `TMFieldSceneWorld.cpp::OnPacketCreateMob` replaces a remote actor marked
  dying, delayed-removal or deleted before accepting its new CreateMob state.
  A live duplicate and the local player retain their existing handling.
  `EntityReentryPolicy.h` and dispatch tests cover these decisions. Server tests
  retain the last five living instance monsters, remove/recreate them at the
  visibility boundary, and exclude outsiders. Small movement within the same
  visible set intentionally does not resend CreateMob. A second disappearance
  cause is not excluded without reproduction in the game.
- `TMHumanAppearance.cpp::SetWeaponType` now refreshes the current motion and
  loop after selecting a different weapon posture. Previously InitObject could
  initialize the new skin with the old two-weapon posture, then CheckWeapon
  changed only the index. `WeaponPoseRefresh.h` and presentation tests cover
  dual-to-single transitions, unchanged posture and absent mesh. This targets
  the reported Balmung/Neorion and two-Balmung removal cases; item mapping and
  handedness are unchanged. See the existing equipment evidence record
  `.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md`.
- `TMMesh::RenderForUI` ordinary refinement now uses native texture
  `233 + gradeLookup[grade]` on normal hardware and `233 + grade` on legacy
  hardware. Native `FUN_004bbcb5` and the existing lookup in `NativeMountGlow.h`
  establish this `PARIDADE_NATIVA` delta; tests cover grades 0..12 in both paths.
  This lookup alone does not address the general dull-icon report: item 3140 is unrefined,
  mesh 2721 (`mesh/junsin.msa`), texture offset zero and legend zero, so it
  takes the native Render(0, offset) branch before that lookup. Its active mesh
  matches both available OnGame and KR reference copies.
- The shared dull-icon render-state divergence is now corrected:
  native `FUN_0042e8a1` selects block 3 (verified from the native push/call
  instructions), while the port selected world block 1. The restored inventory
  profile uses fixed white main light, 0.6 fill light, white ambient and the
  native alpha cutoffs, independent of map darkness. It maps to internal block
  4 because the port already uses block 3 for a separate 2D setup. No textures
  or extra glow layers were added. World lighting and special meshes remain
  unchanged. Visual confirmation, including Glihtning Stone, remains pending.

AUTOMATED TESTED: ArchitectureTests 1,209,240 checks and incremental Release/x86
solution build passed; manifest validation passed. Final local artifact identity
and the separate server gates are recorded in [current state](../current-state.md).
No executable was installed in the runtime and no game was launched.

## Odin level-40 composition and receptacle alignment (2026-10-17)

Local source correction, not a published patch or gameplay acceptance:

- `OdinComposition.h`, called by `TMFieldSceneMix.cpp::DoNativeMix`, accepts
  the existing ordered server recipe: slots 0/1 Locked Seal (4127), slot 2
  Magic's Seal (5135), then Fehu (5113), Mannaz (5129), Thurisaz (5112),
  Ansuz (5110). Wire slot 7 remains empty. Previously the client accepted only
  four powders after the seals, rejecting the level-40 recipe before sending
  `0x2D2`. The powder-based cape recipe remains accepted. Packet size, Carry
  positions and server-side item/UID/progression validation are unchanged.
- The user's explicit progression rule removes both the 200-Fame requirement
  and its consumption from Celestial level-40 unlocking, in both legacy and
  detached critical-persistence paths. Existing Fame balances remain unchanged.
  Classification: `MODERNIZACAO_COMPATIVEL` for correcting this existing recipe
  contract. This is an explicit project rule, not a claim of native recipe
  parity. The user's Fame-at-level-500 rule is not implemented or redefined by
  this patch; no other unlock's requirements were changed.
- Native `FUN_0040fc3e` centers all six mix receptacle types 12/14/16/18/20/22.
  The inherited 7.69 enum names hid the missing 16/18/20/22 selection in the
  port. Odin uses type 20. These now reach the existing centered mesh/sprite/
  label path without changing item scale, assets or input regions.
  Classification: `PARIDADE_NATIVA`; see the updated evidence record
  `.agents/research/client748/flows/ui/grid-item-mesh-scale.md`.

Validation: focused `TestOdin*` and `TestCriticalAdvancedCraft*` passed with
`go test -count=1 ./internal/game -run '^Test(Odin|CriticalAdvancedCraft)'`.
Coverage includes zero/absent/insufficient/surplus Fame, ordered ingredients,
preserved cape composition, replay, reciprocal trade, persistence rejection/
unknown outcomes, disconnect and shutdown. ArchitectureTests: 1,240,536 checks;
socket: 231; crash capture: 83; launcher: 56; all passed. Release/Win32 candidate
built with `Build-Client.ps1 -NoDeploy`; SHA-256
`8D811FF60B70D8ADAE4AB37E89BC6A6268235035D9574142D1F9A43359ED10F1` at
`build/temporary/client-build/TMProject748/Release/WYD.exe`. No runtime installation, game
launch, VPS release, restart or launcher publication. Real-client Odin layout,
drag/removal, close/reopen, successful unlocking and relogin remain pending.

Repository-wide checks are not globally green: the research validator accepts
the changed grid evidence record but reports missing sections in the unrelated
`persistent-buff-visuals.md` and `instance-runtime-counter-controls.md` records.
The layout validator reports the existing `SOURCE/CLIENT/TMProject748/build/`
directory (created earlier at 18:10, outside the permitted output root). It was
not created or removed by this change. Full diagnostics:
`build/odin-correction/research-validation.log` and
`build/odin-correction/repository-layout.log`, both validator exits 1.
Scoped `git diff --check` and the English-text inspection passed. No global
release-readiness claim follows from the successful Odin tests/build.
Cleanup of this run's disposable crash-test evidence was rejected by execution
policy; no alternate deletion method was attempted. Leftover directory:
`build/temporary/client-build/tests/Release/crash-capture-tests-28740-634458171/`.
The candidate remains in the normal incremental build output; no runtime or
player data was deleted.

## Costume faces: Dancing_Girl and Student_Set (2026-10-29)

A female Huntress in Student_Set (4183) showed a head and neck without a face.

- Root cause: `Costumes-KR.json` left part 0 empty for renderer types 25
  (Dancing_Girl, 4175) and 33 (Student_Set, 4183). An empty part 0 keeps the
  native face. These costumes ship their own face (`ch0101105.msh`,
  `ch0101114.msh`, head bone only). Their part 1 mesh is a torso with a neck
  and head shell, which hides the native face.
- Native evidence: WYD KR `SetCostume` cases `0x19` and `0x21` load the `01`
  face mesh into part 0. See the
  [KR costume record](../../.agents/research/client748/inventory/costume-native-contract.md).
- Affected: items 4175 and 4183, class mask 10 (FoemaHuntress: FM and HT).
  Both use one renderer for every skeleton and body variant.
- Not affected: types 131..138 and 271..274 keep an empty part 0. KR has no
  `01` face asset for them.
- Fix: the manifest now carries both face parts, and the generated table was
  regenerated. `Export-CostumeTable.ps1` rejects an empty part 0 when a
  matching `chXX01<id>.msh` exists. No asset or wire change.

Classification: `PARIDADE_NATIVA` for the imported KR renderer data.
`STATICALLY VERIFIED`: KR disassembly, asset bones, table check.
`AUTOMATED TESTED`: `CostumeSelectionTests.cpp` pins both faces and the
twelve native-face types; `Build-Client.ps1 -NoDeploy` passed.
Pending: `CLIENT-TESTED` for FM and HT in both costumes, owner and observer.

## Adaptation sequence

1. Confirm the native flow and the historical reference SHA in Ghidra 7.48.
2. Locate corresponding callers, callees, structs, and assets in live source.
3. Adapt a small packet group or window at a time, removing an incompatible
   path only when evidence and a replacement contract exist.
4. Protect wire/ABI with `static_assert` and byte-for-byte tests.
5. Validate assets and compile. If installation is part of the gate, confirm
   the SHA-256 of `SOURCE/CLIENT/client748/WYD.exe`. With `-NoDeploy`, record
   only the artifact in `build/temporary/client-build/` and the pending installation.
6. Test owner, observer, failure, and relogin before promoting behavior.

Do not change several structural packets at once: `STRUCT_SCORE` is embedded
in larger structures, so each change needs a corpus and test for the final
packet. Never add protocol-variant selection during authentication or
elsewhere; this source implements only the 7.48 contract.

## Heap failure in chat list, patch 10042 (2026-10-23)

This incident and the hardening notes below describe older clients that used
the external collector. The 7.48.013 source candidate removes that collector;
its historical dumps and logs remain evidence for the original incident.

Evidence: `SOURCE/CLIENT/client748/dumps/client-crash-20261023-001533-597-p22476-t34116.dmp`
and `crash-monitor-p22476.log`, written by the external collector for the
installed patch 10042 client (`WYD.exe` SHA-256 `7F8C10E4…E033A9`, PDB GUID
`95ae9d6e26e8994791c45942dba8e6f7` age 438). Code `0xC0000374` was raised in
`ntdll`; Windows' heap failure record reports failure type 8 (block not busy)
for user block `0x1B360228`: the client freed an already free block.

The original age-438 PDB was overwritten by later builds. Commit `379dcd93`'s
client source was rebuilt in isolation; its `.text` is 100% identical to the
crashed executable, so that PDB symbolizes it exactly. It is stored with the
original executable in
`build/temporary/client-build/crash-symbols/7F8C10E433E97526525FBDE42DA5458C93F31359CCC686CB01D35E89EDE033A9/`
(load the PDB with a mismatch allowance; GUID/age differ, code does not).

Main thread, from the heap failure record's own stack trace:
`CPSock::DispatchNetworkEvent` → `ObjectManager::OnPacketEvent` →
`TMHuman::OnPacketEvent` (0x333) → `TMHuman::OnPacketMessageChat` →
`SListBox::AddItem` (full list: `SAFE_DELETE(m_pItemList[0])`) →
`TreeNode` scalar deleting destructor → `operator delete`. The deleted object
already carried the base `TreeNode` vtable, consistent with an item whose
destructor had run before. The triggering line was an ordinary short chat
message. The 10042 client changes do not touch chat or list ownership.

The dump type (`MiniDumpNormal | DataSegs | ThreadInfo | UnloadedModules |
FullMemoryInfo`) contains no heap memory, so the chat list, its item array and
the first deletion cannot be inspected. Root cause: **unidentified**. Some
code freed an item still referenced by the chat list's `m_pItemList`. No
concurrent thread was in chat or list code at capture time.

### Follow-up hardening (local source, 2026-10-23)

Classification: `MODERNIZACAO_COMPATIVEL`; no wire, asset or UI layout change.

- Both dump writers (in-process `CrashCapture.h` and the external
  `CrashMonitor.h` used for `0xC0000374`) add
  `MiniDumpWithIndirectlyReferencedMemory`, so the next heap failure keeps
  the heap objects that stack values point to (the list, its items, the
  packet) without capturing the whole heap.
- `SListBox` item ownership moved to `internal/ui/ListBoxItems.h`: a null or
  already listed item is refused without being deleted, so one pointer can
  never be owned twice; removal by index or pointer nulls the vacated slot;
  a list without capacity deletes the refused item instead of writing before
  the array; a capacity that shrank keeps the newest items. This closes one
  possible double-free path; it does not prove the cause of the recorded
  crash.
- Tests: `ListBoxItemsTests` (ownership, rotation, removal, edge capacities
  and a source contract that `SListBox` owns items only through the header)
  in ArchitectureTests; CrashCaptureTests requires a heap marker referenced
  only from the faulting stack in both the `access` (in-process) and
  `external-access` (external monitor) dumps. Removing the flag from both
  writers makes both checks fail. The synthetic `external-heap-status` case
  is not used for this check: its `RtlCaptureContext` context reports an
  outer frame on x86 without frame pointers, so `main`'s locals lie outside
  its dumped stack; a real fault carries the true stack pointer.

`Build-Client.ps1 -NoDeploy` passed: ArchitectureTests 3,171,473 checks,
SocketReceiveTests 281, CrashCaptureTests 200 (0 failures), launcher 56.
Candidate `build/temporary/client-build/TMProject748/Release/WYD.exe` SHA-256
`4D83048D1A543A6963365D6B36E42D04E55E55244A4949D5A53EF1EFCE506089`, PDB
`AC2C6E97514E0888501B13D2B10DA2DD6CE5FE869FB7154B46FA115521888B95`. The
working tree also contained other sessions' uncommitted client UI edits,
which this candidate includes. The installed `SOURCE/CLIENT/client748/WYD.exe`
is unchanged (patch 10042, `7F8C10E4…`). Not published, not `CLIENT_TESTED`.
