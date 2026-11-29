# Gameplay bug register

Reviewed on 2026-11-26. This register owns the current status of each `BUG` ID.
Use [current state](current-state.md) for release identity and launch gates.

## Queue

This queue includes open reports and corrected reports that still need
acceptance. Use the row to decide the next step. The evidence sections preserve
the state observed on their dates.

The [November client audit matrix](../.agents/research/client748-audit-reconciliation-2026-11-26.md)
tracks engineering findings by their original IDs. The register keeps the
player reports and their field acceptance. Scene retirement work on C-13 does
not establish a new client result for BUG-013.

See [client source audit corrections](#client-source-audit-corrections)
for dispositions of the November 27 engineering findings.

Priority is provisional: P1 blocks an encounter or loses essential session
state; P2 affects feedback, presentation, or behavior requiring diagnosis.
The rows are grouped by affected flow, not permission to abandon work already
in progress. No publication or restart is authorized by this register.

| ID | Priority | Issue | Current status |
| --- | --- | --- | --- |
| BUG-012 | P1 | FelipeTr Unicorn injury while the HUD shows high HP and C.C. is set to 50% | Published in 7.48.018; included in baseline 7.48.100: publish intermediate mount HP to its owner; update C.C., bars and tooltip without rebuilding appearance. Client acceptance pending. Exact death sequence remains unlogged. |
| BUG-013 | P1 | Crash returning from field to server selection | Published in 7.48.018: detach retired-scene geometry, discard terminal lists without traversal and avoid dereferencing borrowed focus during destruction. Local client installed; repeated-transition acceptance pending. |
| BUG-014 | P1 | October 30 client stack overflow | Published in 7.48.018: exact patch-48016 image, RTTI and saved stack prove recursive TMScene destruction. No-reentry and bounded collector corrections pass regression checks. Client acceptance pending. |
| BUG-015 | P2 | Mount food appears to decrease before one equipped hour | Published in 7.48.018; included in baseline 7.48.100: an accepted slot-14 move clears the previous mount's deadline, including moves between ticks. Same-slot and rejected requests preserve the clock. One-hour interval was already correct; timed client acceptance pending. |
| BUG-016 | P2 | Character creation label overlaps the nickname field | Source corrected: place the localized name caption above the nickname input, within the creation panel. EN/PT visual acceptance pending. |
| BUG-017 | P2 | Party invite gives no feedback when the target already has a party | Source corrected: remove the silent client party-flag rejection and let the server return its existing localized already-in-party message. Gameplay acceptance pending. |
| BUG-018 | P2 | Same-party health bar uses dark green like the local player's | Source corrected: restore the confirmed roster flag after observer creation and InitObject. Existing frame rendering resolves the dark green party color. Reciprocal view acceptance pending. |
| BUG-019 | P2 | Same-party characters are not visible on the minimap | Source corrected: restore the yellow party minimap marker when the visible actor is recreated. No new tracking outside visibility was added. Gameplay acceptance pending. |
| BUG-020 | P2 | Buying a skill also triggers world movement | Source corrected: capture skill and confirmation hit bounds before dispatch; consume the event even if confirmation hides the panel. Gameplay acceptance pending. |
| BUG-021 | P2 | Slot machine malfunction | Source corrected: clip reel symbols to the three-row viewport and separate the localized bet label and amount. Existing authoritative five-line payout and failure tests pass. Visual acceptance pending. |
| BUG-022 | P2 | Level-quest tickets, misleading refusal and early Elf admission | The published payment uses one ticket per entry (4038–4042). Release `20261121T171126Z` reports missing tickets separately and starts Elf admission at displayed level 321. Automated checks passed. Updated gameplay acceptance is pending. |
| BUG-023 | P2 | Gold Angel leaves quest rewards in separate slots | Release `20261121T171126Z` includes consumable quest rewards 4117–4121 in Gold Angel loot grouping. Tests cover the five boss drops, an expired fairy, and one-unit consumption in the persistence proposal. Updated gameplay acceptance is pending. |
| BUG-024 | P2 | Gold coin drops do not auto-convert to currency | Shipped in 7.48.101. Direct monster coin drops use the same catalog and instance coin effects as ground pickup. Credit gold inside the kill transaction. Preserve the coin on the ground at the gold cap. Gameplay acceptance pending. |
| BUG-025 | P2 | NPC, player and ground-item labels overlap the drop-list window | Reopened after owner screenshots of 7.48.102. Revision 103 shipped gates for both actor render paths and hides existing labels on first open. Build and automated checks passed. The owner approved the local 103 candidate. Post-activation gameplay is unrecorded. |
| BUG-026 | P2 | H (Help) table opens off-center | Revision 104 centers the complete resource root like Quest. Build and automated checks passed. Revision 104 is published. Gameplay acceptance remains pending. See the [Help update](client/ui-windows.md#help-commands-and-centering--2026-11-08). |
| BUG-027 | P2 | Drop-list bonus and search mode are unclear | Published in 7.48.102: label base chance, chance with bonus, and the live personal bonus. Mode-specific prompts, no-result guidance, and disabled page controls clarify search state. Build and EN/PT locale checks passed; visual acceptance pending. |
| BUG-028 | P2 | Drop list includes NPC files with no active spawn source | The correction shipped in 7.48.102 and carried forward into 7.48.103. Index enabled generators, encounters, instances, and boss-summon sources. Exclude orphan templates from normal and global-event rows. Go tests and vet passed. Gameplay acceptance pending. |
| BUG-029 | P2 | Drop-list frame overlaps HUD; footer text and Close leave the artwork | Owner screenshots confirmed the defect in 102. Revision 103 shipped a 620x360 frame, actual HUD bounds, measured text limits, and the existing artwork's Close position. Build and automated checks passed. The owner approved the local 103 candidate. EN/PT and resolution coverage is unrecorded. |
| BUG-030 | P2 | Drop-list close/reopen can retain hidden focus or accept an old reply | Revision 103 releases focus in both keyboard modes and keeps request IDs across resets. Whitespace normalization agrees between localized item matching and the server. Focused automated checks passed. The owner approved the local 103 candidate. Specific lifecycle coverage is unrecorded. |
| BUG-031 | P2 | Fire Tiger mount lacks its native flames | Revision 107 shipped the mount effects. Local 7.48.118 captures show animated flames on the rider and observer mounts in both renderers. See the [mounted combat comparison](client/performance-and-visuals-plan.md#mounted-combat-comparison-2026-11-26). |
| BUG-032 | P2 | An incoming monster hit can display stale player MP | Fixed and tested in client 7.48.114. In-game acceptance is pending. |
| BUG-033 | P2 | Castle gates and cannons appear translucent from some positions | The render correction shipped in patch 48117. The Direct3D regression passed. Field acceptance is pending. See the [patch receipt](../.agents/research/release-748117-20261121.json). |
| BUG-034 | P2 | The Character icon is blank in the field menu | Patch 48115 is published. Automated checks passed. Field acceptance is pending. |
| BUG-035 | P2 | Grade-D weapons are missing in item grids and on equipped characters | Source corrected for revision 118. Release/Win32 build and architecture checks passed. Publication and in-game acceptance are pending. See the [rendering investigation](client/port-748.md#grade-d-weapon-rendering-2026-11-21). |
| BUG-036 | P2 | Overhead HP/MP strips show combat texture fragments | The DX9 rectangle draw restores texture state. The native DX11 strips stayed solid in the reviewed mounted EN/PT combat frames. See [native mounted combat](client/performance-and-visuals-plan.md#native-mounted-combat). |
| BUG-037 | P2 | The expanded minimap is too small and DX11 can retain missing tiles | Restored the native size in both clients. The native renderer retries unreadable tiles. See the [final DX11 audit corrections](client/performance-and-visuals-plan.md#final-dx11-audit-corrections). |
| BUG-038 | P2 | Fading static objects disappear under the NVIDIA alpha policy | Corrected the native threshold and compared intermediate opacity with DX9. Physical NVIDIA validation is pending. See the [final DX11 audit corrections](client/performance-and-visuals-plan.md#final-dx11-audit-corrections). |
| BUG-039 | P3 | The native renderer ignores the DXT texture setting | Both clients honor the launcher setting. See [texture validation](client/performance-and-visuals-plan.md#final-dx11-audit-corrections). |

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
| CS-084 | Corrected locally. `MODERNIZACAO_COMPATIVEL`. | `CFrame.cpp` transforms offsets for skeletons 54, 56, and 57 through the combined frame matrix. | **AUTOMATED TESTED.** The attachment probe checked rotation, translation, zero offset, and the separate rider matrix. Observe the affected attachments during movement and turning in game. |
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
- Build the Release Win32 `ClientIoProbe.vcxproj` test. Run
  `python -B build/temporary/client-build/client-audit-fixes/Run-ChannelStatusHttpProbe.py`.
  WinINet and the real cache passed the four loopback cases. See `batch11-io.log`.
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
  16-bit projections are native display packets only: party HP (`/100` above
  32,000, ratio preserved) and the Spirit's Seal capsule's stored base stats
  (32,767).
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
