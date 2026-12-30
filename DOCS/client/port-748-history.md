# Client port history

> Historical record. Use [client port](port-748.md) for current guidance.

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
- The owner decided on 2026-12-29 not to import 4418 and removed the 53
  incomplete costume renderers.
  See [BUG-129](../bug-register.md#bug-129--full-audit-corrections).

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
