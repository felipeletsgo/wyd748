# Porting the buildable client to WYD-Go

Dated follow-up records are in the [client port history](port-748-history.md).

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
preserve it. Unequipped, dead and protected time remains excluded. The hour is
not saved: a new login starts it again, by design. Feed items can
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
passive, then the stack amount. Dionys crafts items for gold and shows no sale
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
A changed catalog price, passive or slot causes rejection, never a
different silent payment. Rejection sends the authoritative item and an EN/PT
notice. Reopen the shop to refresh its quote. Confirmed sales retain the
existing persisted `SendItem`/`UpdateEtc` publication and replay protection.
Critical reservations publish only after durable completion; uncertain results
keep their existing fences. The item UID remains server-owned and off-wire.

The Huntress selects Bargain (84) and right-clicks a Carry item. The client
captures the slot and item before opening the confirmation. Closing the panel,
changing the item, or leaving the field invalidates it. The server checks the
learned skill, mana, cooldown, item and gold cap. It uses the normal sale
price and commits the item, gold and mana together. Discount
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

## Capture and investigation workflow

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
The server still publishes entities within 40 cells on each axis; packet,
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

### Effect distances, 2027-01-02

`MODERNIZACAO_COMPATIVEL`. In the field, the camera view to the end of the fog limits
all effects, lights, water and arrows. `effect_visibility::InFieldView` owns this test.
`TMCamera::UpdateViewSectors` marks the 32-unit map sectors in the view.
`TreeNode::InCameraSector` accepts these sectors and the native sectors.
The ground draws each tile, so its baked shadows do not change with the distance.
Grass fades from 48 to 64 units from the camera. It has many small meshes, so it
does not follow the fog. Other scenes keep the native sectors.
[Cause, reproduction and cost](../bug-register.md#bug-136--effect-distances)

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
after the draw passes those checks. [Effect distances](#effect-distances-2027-01-02)
owns the leaf limits.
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

## Font raster width

Measure each Windows-1252 run before drawing its mask. Keep the shared bitmap
when the run fits. Use a temporary wider bitmap when it does not fit. Select
the original bitmap again before releasing the temporary one.

Use the uploaded width for texture coordinates. Keep the existing glyph size,
line breaks, caption bounds, and sampler. The wider raster adds memory only to
labels that need it.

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
`[DEMO] 1` in `config.txt` is the native value. The camera path plays one time (15, 12 or 29 seconds) and keeps its last view (`0x49DDC0`).
`[DEMO] 0` in `config.txt` keeps the native still camera.
The castle camera has a negative angle. Native 7.48 selects no map sector for a negative angle (`0x4EFEF1`), so it can hide the scenery.
`TMCamera::UpdateCameraPosition` turns the angle by 360 degrees first (`MODERNIZACAO_COMPATIVEL`). `D3D11FrameRendererTests --login-scene` checks the three scenes.

### Field sky

Server time in ten-minute parts, modulo 12, selects the sky in clear weather.
Parts 0 to 7 are day, 8 and 9 are sunset, and 10 and 11 are night. The native code is at `0x47B66D`.
Rain and snow use the rain sky at every hour. Dungeons keep their own sky.
The moon and the stars appear only at night.
The project draws 120 larger stars. Native 7.48 draws 20 small stars.

### Field ambience

The rules come from `0x4776C3`. A region is a square of 128 positions. All rows except the Kefra hall need clear server weather.

| Region and hour | Sound | Picture |
| --- | --- | --- |
| Open field | None | One particle each second |
| Open field, Noatum and class 4 at night | Loop `107` | Two yellow lights each second, not in the snow region |
| Regions (29, 22) and (30, 22) | Loop `114` | Another particle texture |
| Regions (28, 24) and (19, 12) | `367`, `368` or `369` at random | None |
| Noatum | None | Eight falling fireballs each two seconds |
| Noatum by day | `304` | Ten wind gusts, then a pause of 15 to 42 seconds |
| Noatum and class 4 at night | `111` each 25 seconds | None |
| Kefra hall (18, 30) | Loop `341` | None |
| Snow region outdoors, while its regional snow falls | `304` | The same gusts with texture `422` |

The fireballs are only a picture and cause no damage.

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
