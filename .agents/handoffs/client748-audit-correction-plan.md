# Client 7.48 audit correction plan

Prepared on 2026-12-09 for the working tree on main at 59d414cb7. All 22 reported P1 entries have local dispositions. The packet fixture tests passed. Gameplay acceptance is pending.

## Current position

- **First delivery.** The three shared fixtures were recovered and tested from an absent `build/` directory.
- **Ordered product work.** Rows 1 through 8 have local dispositions and automated validation. Their gameplay checks remain pending.
- **Conditional work.** All 398 catalog entries have a disposition. The last four cover actor animation, item grids, skeleton attachments, and skill admission. [Final P3 validation](../../DOCS/bug-register.md#final-p3-audit-validation)
- **Acceptance gate.** The latest Release x86 build is installed in the repository client. Gameplay acceptance is pending. The solution path deferred the standalone WER gate. [Visual session](#local-visual-session)

## First delivery — recover the shared packet tests

`build/` holds disposable output. Git tracks the three packet fixtures under root `testdata/protocol/`. Both test readers resolve that corpus from the repository. The first delivery recovered the fixtures from the working-tree deletions.

1. Check the pending deletions and look for a versioned replacement corpus. Run `go test ./internal/wire` from `SOURCE/SERVER` to establish the baseline. Record its exit status and first causal failure.
2. Keep one versioned corpus outside `build/`. Use the existing `testdata/protocol/` location and recover the exact Git bytes if no replacement exists. If the corpus moved, update both readers together.
3. Preserve both Kefra states and the 24-byte SendItem example. Keep assertions for decoded fields, frame size, and oversized input. Use expected bytes independent of the encoder under test.
4. Run the Go wire package and the client architecture tests. Use `pwsh -File SOURCE/CLIENT/Build-Client.ps1 -NoDeploy` for the standard client check. Record unrelated baseline failures separately.
5. Verify the same tests from a clean environment with no pre-existing `build/` output. Use an isolated build environment if the working directory contains local artifacts. Close the lot when both readers load the same versioned frames and the assertions pass without cached inputs.

Sources include the [canonical corpus contract](../../DOCS/wire-opcode-catalog.md), [C++ fixture reader](../../SOURCE/CLIENT/TMProject748/tests/ReceivedPacketDispatchTestSupport.h), [Kefra client test](../../SOURCE/CLIENT/TMProject748/tests/KefraPortalTests.cpp), [ground item client test](../../SOURCE/CLIENT/TMProject748/tests/ReceivedPacketDispatchGroundItemsTests.cpp), [Kefra wire test](../../SOURCE/SERVER/internal/wire/kefra_portal_test.go), and [Go fixture reader and SendItem test](../../SOURCE/SERVER/internal/wire/send_item_contract_test.go).

### First delivery results

- **STATICALLY VERIFIED.** Restored all three files from HEAD. Their Git blob hashes match HEAD. The `build/` directory was absent before validation.
- **AUTOMATED TESTED.** The focused Go tests initially failed on missing files. After restoration, `go test -count=1 -v ./internal/wire` passed, including Kefra and SendItem. Release Win32 `ArchitectureTests` passed 3,196,345 checks. `SocketReceiveTests` passed 295 checks.
- **AUTOMATED TESTED.** `D3D11RenderTests` and `D3D11FieldSceneTests` passed under WARP when built and run directly.
- **Pending.** The standard client script exited at `CrashCaptureTests` with four failures. The Windows policy disables Windows Error Reporting. The `fastfail` and `heap-corruption` cases produced neither an external crash log nor a minidump. Approval through the standard script requires a WER-enabled test environment. Client gameplay acceptance remains pending.

## Triage before each product change

- Take one Gemini ID or one group with the same cause. Record the current symbol, caller, input, expected result, observed result, and existing bug ID.
- Start with the 22 reported P1 entries. Four concern test code or fixture availability. Track their impact on validation separately from player impact.
- Trace through the actual caller, including scene, owner, input dispatch, and resource selection. Check the current bug register for earlier corrections.
- Mark each claim confirmed, partial, duplicate, disproved, or pending. For a partial finding, specify exactly which effect remains unproven.
- Use existing 7.48 evidence for parity claims. Record compatible internal fixes as MODERNIZACAO_COMPATIVEL when applicable. Verify server contracts before changing protocol behavior.
- Continue triage of the remaining catalog by impact while confirmed fixes proceed. Count distinct causes separately from the 398 submitted entries.

## Ordered product work

Each row is an independently reviewable change. Implement a correction when its evidence and acceptance condition agree.

| Order and finding | Evidence to collect and smallest correction | Acceptance |
| --- | --- | --- |
| 1. Movement, B08#03 | Corrected locally. The final slot reuses the endpoint for interpolation, facing, terrain, arrival, and route recalculation. [Bug record](../../DOCS/bug-register.md#b0803-the-final-ground-waypoint-exceeds-the-route-bound) | Release x86 and the route boundary tests passed. In-game position, facing, and height remain pending. |
| 2. Skeleton, B13#01 | Corrected locally. Restore already cleared every alias. Initialization now covers all aliases and gives attachments an identity matrix until the renderer writes the pose. [Bug record](../../DOCS/bug-register.md#b1301-skeleton-initialization-leaves-undefined-state) | Constructor probe, Release x86, and WARP passed. Mounted actor and cape placement in game remain pending. |
| 3. Startup, B01#01 | Corrected locally. InitMeshManager failure closes the window before scene transition and remaining frame work. [Bug record](../../DOCS/bug-register.md#b0101-failed-mesh-startup-enters-server-selection) | The startup probe verified the failure and success branches. Full window cleanup and server selection in game remain pending. |
| 4. Controls and tooltip, B18#01–03 and B11#01 | Corrected locally. List boxes report their type, checkboxes require a hit, and the modal owns its mouse events. Tooltip height uses the initialized row. [Bug records](../../DOCS/bug-register.md#b1801-the-mix-description-loader-rejects-list-boxes) | Probes cover click routing, dismissal, localized mix rows, and tooltip sizing. Architecture, WARP, and Release x86 passed. In-game UI acceptance is pending. |
| 5. Mount HUD, B09#02 and B08#02 | Corrected locally. The compact layout leaves the shared controls unbound. Both label paths and equipment materialization now require the field owner for shared writes. [Bug records](../../DOCS/bug-register.md#b0902-actor-labels-can-overwrite-shared-mount-hud-visibility) | Production-excerpt probes cover observers, partial controls, dismount, reentry, and preview scene isolation. In-game acceptance is pending. |
| 6. Font color, B06#01 | Corrected locally. Preserve the top alpha byte while packing the brightness-adjusted RGB. [Bug record](../../DOCS/bug-register.md#b0601-font-brightness-adjustment-forces-opacity) | The brightness probe and WARP font draw passed for transparent, partial, and opaque colors. In-game acceptance is pending. |
| 7. Shop, mix and party, B03#01–03 and B17#01 | Verified Gold settlement. Corrected the field text loader, party removal, and Carry drop routing. [Bug records](../../DOCS/bug-register.md#b0301-npc-appearance-selects-an-unsupported-price-unit) | The Go checks, focused C++ probe, ArchitectureTests, and Release x86 passed. In-game acceptance is pending. |
| 8. Combat presentation, B09#01 and B08#01/#04 | Verified the Aura of Life producer and the native shared melee timer. Kept the monster table cadence and corrected the mounted walk interval. [Bug records](../../DOCS/bug-register.md#b0901-negative-0x18a-display-branch-allocates-an-empty-number) | The aura contracts, mounted walk probe, ArchitectureTests, and Release x86 passed. In-game acceptance is pending. |

## Conditional work after the first lots

- **Lifetime.** Verified Auto Trade layer assignment. Corrected the selection Judgement mesh lifetime and deferred weapon trail links. Probes cover repeated cycles, teardown, replacement, and absent manager cleanup. In-game selection and weapon swaps remain pending. [Bug records](../../DOCS/bug-register.md#b1702-auto-trade-layer-assignment-during-insertion)
- **Fire and scene teardown.** Corrected Fire expiry before visibility and shade timing during clock corrections. Tree destruction now reads the live child list after each deletion. The permanent node regression uses production source. Gameplay fade and scene acceptance remain pending. [Fire record](../../DOCS/bug-register.md#b1604-fire-visibility-postpones-controller-expiry) [Tree record](../../DOCS/bug-register.md#b0607-a-child-destructor-invalidates-the-saved-sibling-pointer)
- **Mix clone cleanup.** Corrected shared alias cleanup and missing-packet ordering in all native mix deletion paths. The focused probe and ArchitectureTests cover cursor detachment, hover reset, original inventory ownership and repeated cleanup. Gameplay panel acceptance remains pending. [Bug record](../../DOCS/bug-register.md#b04b04-mix-item-deletion-leaves-shared-ui-aliases)
- **UI draw-list cleanup.** Corrected cursor and auxiliary text removal after state changes. Source contracts cover both destructors. Gameplay scene teardown remains pending. [Bug record](../../DOCS/bug-register.md#b1813-conditional-draw-list-cleanup-leaves-dangling-geometry)
- **Scene message cleanup.** Corrected shout allocation when the chat list is absent. The source contract covers the no-list path and unreachable return. Gameplay chat teardown remains pending. [Bug record](../../DOCS/bug-register.md#b0106-shout-messages-leak-when-the-chat-list-is-absent)
- **Input setup cleanup.** Corrected DirectInput failure paths to release partial interfaces. The source contract covers every setup stage. Hardware failure injection remains pending. [Bug record](../../DOCS/bug-register.md#b0603-directinput-setup-leaks-interfaces-after-a-failed-step)
- **Avatar transformation.** Corrected the type-one transformation path to check scene ownership before allocation. The entity contract covers the allocation order. Scene replacement acceptance remains pending. [Bug record](../../DOCS/bug-register.md#b0920-avatar-transformation-allocates-an-arrow-without-a-scene-container)
- **Item billboard lifetime.** Corrected the item effect path to release old billboard nodes before reinitialization and allocate only when a field effect container exists. EntitySafetyTests covers the ordering. Scene teardown and item `1727` acceptance remain pending. [Bug record](../../DOCS/bug-register.md#b1011-item-billboards-leak-without-a-scene-container)
- **Arrow impact direction.** Corrected `TMArrow::ReleaseEffect` to derive the impact direction from the original segment after the current position snaps to the target. EntitySafetyTests covers the source contract. Critical projectile acceptance remains pending. [Bug record](../../DOCS/bug-register.md#b1002-arrow-impact-effects-lose-the-flight-direction)
- **Arrow and beam timing.** Corrected elapsed time across the 32-bit tick wrap and clock corrections. A beam can start retraction at tick zero. The probe covers ordinary, spinning, and meshless projectiles. Physical client acceptance remains pending. [Bug record](../../DOCS/bug-register.md#b1003-arrow-and-beam-timing-fails-at-the-tick-wrap)
- **Gate glow lifetime.** Corrected the current glow retirement before a valid gate mesh change and on destruction. A missing effect container still allows gate initialization. The probe verifies the four colors and the base item effect. In-game gate refresh and scene exit remain pending. [Bug record](../../DOCS/bug-register.md#b1006-a-gate-can-retain-the-glow-from-its-previous-mesh)
- **Core effect timing.** Corrected the active charge and the ten remaining timers in B15#06. The type 2 charge delay has no live caller. Preserve the billboard's exact expiry boundary, repeating cycles, and attack swing start at tick zero. The focused probe covers rewind, wrap, deadlines, and long elapsed time. Physical client acceptance remains pending. [Charge record](../../DOCS/bug-register.md#b1505-a-clock-correction-can-retire-the-charge-effect-early) [Core effects record](../../DOCS/bug-register.md#b1506-a-clock-correction-disrupts-core-effect-timers)
- **Skill effects timing.** Corrected progress, expiry, and repeat emissions across clock corrections. The probe covers natural impact, flight and portal height, first emission, and strict timing boundaries. Physical client acceptance remains pending. [Bug record](../../DOCS/bug-register.md#b1606-skill-visuals-can-impact-early-or-move-backward)
- **DX11.** Corrected tree and leaf state restoration, direct startup cleanup, and device loss propagation for minimap and guild marks. Tested draw order, alpha cutout, partial minimap pixels, and failure recovery. Other DX11 catalog claims require independent verification. [State restoration](../../DOCS/bug-register.md#b140405-tree-and-leaf-state-persists-into-later-dx11-draws) [Upload recovery](../../DOCS/bug-register.md#b1202-minimap-and-guild-mark-uploads-drop-device-loss)
- **Test diagnostics.** Corrected B19#03–04. The portal and Hell Gate checks report their named assertion when an anchor is missing. [Bug record](../../DOCS/bug-register.md#b190104-audit-test-fixtures-and-missing-assertions)
- **Cleanup.** Retired the unused ground item lock helper. Verified active startup error and minimap copy consumers. Audit further removals against virtual calls, build inputs, resource bindings, tests, and Go packet consumers. [Bug records](../../DOCS/bug-register.md#b1013-and-b1908-ground-item-lock-helper-has-no-production-caller)
- **Terrain bounds.** Guarded the terrain tile-type and normal helpers. Existing scene selection and terrain loading already constrain their calls. The focused probe preserved valid interior normals and surface attributes. [Bug record](../../DOCS/bug-register.md#b1403-terrain-query-helpers-accept-coordinates-outside-their-arrays)
- **Skill timing and scene references.** B16#06 passed all 30 focused checks. B16#07 found two unnecessary casts. The scene dispatch and teardown paths keep their existing ownership. [Skill timing](../../DOCS/bug-register.md#b1606-skill-visuals-can-impact-early-or-move-backward) [Scene references](../../DOCS/bug-register.md#b1607-skill-effect-scene-references-and-terrain-lookup)
- **Meteor Storm.** B16#03 now stops the instant effect after impact. B16#05 identifies the quadrant interval but has no established replacement value. ArchitectureTests, Release x86, and both WARP gates passed. Field acceptance remains pending. [Instant impact](../../DOCS/bug-register.md#b1603-instant-meteor-storm-emits-a-projectile-trail) [Quadrant interval](../../DOCS/bug-register.md#b1605-meteor-storm-quadrant-interval-differs-from-adjacent-quadrants)
- **Mesh asset loading.** B13#10 checks both reads and the checksum before publishing object masks. The required animation index must open and read completely. Direct mesh loading checks both index bounds. ArchitectureTests, Release x86, and both WARP gates passed. [Bug record](../../DOCS/bug-register.md#b1310-mesh-loader-failures-can-change-active-mask-data)
- **Skin material and transform.** B13#03 uses elapsed time for the skeleton 44 emissive pulse. B13#04 preserves the previous rendered transform. B13#05 confirms the shared fog consumers. ArchitectureTests, Release x86, and both WARP gates passed. Physical client acceptance remains pending. [Pulse](../../DOCS/bug-register.md#b1303-skeleton-44-emissive-pulse-jumps-after-its-first-draw) [Scale](../../DOCS/bug-register.md#b1304-skeleton-48-scale-calculation-is-discarded) [Fog](../../DOCS/bug-register.md#b1305-dx11-consumes-the-shared-fog-render-state)
- **Static mesh geometry.** B13#13 rejects invalid indices and referenced non-finite positions before cache publication. Two shipped meshes retain unused vertices with non-finite positions. ArchitectureTests, Release x86, both WARP gates, and the strict asset checks passed. The asset audit hashes now cover the reviewed skin and movement source changes. [Skin bounds](../../DOCS/bug-register.md#b1312-skin-bounds-metadata-and-the-swing-skeleton-guard) [Geometry](../../DOCS/bug-register.md#b1313-static-mesh-loads-can-publish-invalid-geometry)
- **Costumes and texture slots.** B13#11 keeps the native type 4 mapping. B12#01 found a producer clamp on the inventory texture grade. B12#05 found bounded callers on all four release paths. [Costumes](../../DOCS/bug-register.md#b1311-costume-type-4-repeats-a-texture-prefix) [Inventory](../../DOCS/bug-register.md#b1201-the-3d-inventory-control-bounds-the-refinement-texture-grade) [Release](../../DOCS/bug-register.md#b1205-texture-release-callers-supply-bounded-slots)
- **Camera visibility keys.** B12#08 packs all nine keys with unsigned arithmetic. The probe preserved key bits at the origin, in ordinary sectors, and during the special focus adjustment. ArchitectureTests, Release x86, and both WARP gates passed. Field acceptance remains pending. [Bug record](../../DOCS/bug-register.md#b1208-the-camera-shifts-signed-sector-coordinates)
- **Mesh effect sectors and scale.** B15#07 updates all nine visible sectors, retires timed effects before culling, and keeps draw scale local. The probe passed 67 checks. ArchitectureTests, Release x86, and both WARP gates passed. Gameplay acceptance remains pending. [Bug record](../../DOCS/bug-register.md#b1507-mesh-effect-sectors-skip-animation-and-share-scale)
- **Skin effects and water splash.** B15#02 found an unused owner branch. B15#03 verified fade recomputation and bounded inputs. B15#04 confirmed the comparison error and found that the water check prevents it on the scanned maps. [Direction](../../DOCS/bug-register.md#b1502-snick-attack-uses-the-captured-target-position) [Fade and inputs](../../DOCS/bug-register.md#b1503-spirit-change-recomputes-wing-color-each-frame) [Splash](../../DOCS/bug-register.md#b1504-the-water-check-filters-mask-127-on-local-maps)
- **Skin effect restore.** B15#08 found that invalidation retains both skin objects. The two motion paths that read the start angle have assignments before scene insertion. [Bug record](../../DOCS/bug-register.md#b1508-skin-effect-invalidation-retains-the-live-skins)
- **Billboard light ownership.** B15#09 removes an unused virtual method and its shade pointer. The scene already owns the active shade paths. [Bug record](../../DOCS/bug-register.md#b1509-the-unused-billboard-light-path-has-two-owners)
- **Legacy render state.** B15#10–11 verify the DX11 consumers of the shared render state. [DX11 state](../../DOCS/bug-register.md#b151011-the-dx11-draws-translate-legacy-state-values)
- **Sword-force draw.** The stock instructions proved the Z spin and force 4 transform. The prior draw failed 51 of 75 matrix checks. The corrected draw passed all 75 and all 77 draw metadata checks. The third layer keeps texture 201. [Sword swing](../../DOCS/bug-register.md#b1501-the-sword-swing-draw-keeps-the-earlier-transform)
- **Rotating mesh, level-up, and swing inputs.** B15#12 verified the shadowed radius and the bounded rotation inputs. B15#13 verified the six level-up callers. B15#14 verified unsigned division before the swing index conversion. [Rotating mesh](../../DOCS/bug-register.md#b1512-the-rotating-mesh-uses-bounded-inputs-in-active-paths) [Level-up](../../DOCS/bug-register.md#b1513-level-up-callers-use-only-three-effect-types) [Swing index](../../DOCS/bug-register.md#b1514-the-sword-swing-index-fits-after-unsigned-division)
- **Rain and project registration.** B15#15 suppresses new splashes in all three hide modes. The focused test preserves drop recycling and visible splashes after rain resumes. B15#16 adds the existing header to the project and filter. ArchitectureTests passed 3,196,514 checks. Release x86 and both WARP gates passed. Field acceptance remains pending. [Rain and radius](../../DOCS/bug-register.md#b1515-hidden-rain-can-create-splashes-and-billboard-visibility-uses-the-previous-radius) [Project entry](../../DOCS/bug-register.md#b1516-the-weather-presentation-header-was-absent-from-the-project)
- **World draws and preview.** B12#09 confirmed a redundant sampler bind and traced active world draws to the initialized pipeline. B12#10 traced ground and static objects to the full canvas pass. [World pipeline](../../DOCS/bug-register.md#b1209-world-draws-use-an-initialized-pipeline-and-bind-samplers-twice) [Viewport](../../DOCS/bug-register.md#b1210-ground-and-static-objects-draw-in-the-full-canvas-pass)
- **Texture extent and minimap cache.** B12#11 returns zero for an unrepresentable texture extent. B12#12 rejects zero dimensions before changing the minimap cache. The prior overflow case exceeded the probe deadline. Both WARP gates passed, including the invalid inputs and minimap retry. Release x86 built with zero errors and warnings. [Extent](../../DOCS/bug-register.md#b1211-texture-extent-rounding-can-wrap-and-loop) [Minimap cache](../../DOCS/bug-register.md#b1212-a-zero-size-minimap-request-can-change-the-atlas-cache)
- **Font and draw counts.** B12#04 matches the pre-DX11 font coordinates. Both terrain and water fit the DX11 limits in B12#06. [Font](../../DOCS/bug-register.md#b1204-font-quads-retain-the-earlier-top-edge-coordinates) [Terrain and water](../../DOCS/bug-register.md#b1206-terrain-and-water-producers-fit-within-pipeline-limits)
- **Skin dye fallback.** B12#07 keeps the base alpha threshold for missing masks, sheen, or palettes. The production excerpt improved from 21 failures to 48 passing checks. ArchitectureTests passed 3,196,515 checks. Release x86 and both WARP gates passed. The physical-GPU check remains pending. [Skin dye](../../DOCS/bug-register.md#b1207-missing-skin-dye-textures-disable-the-base-alpha-cutout)
- **Shared render-state consumers.** B12#15–16 verify the DX11 translation and the camera fog write. Keep the existing callers and draw-specific depth overrides. [Render state](../../DOCS/bug-register.md#b121516-native-draws-still-consume-the-shared-render-state)
- **Texture retirement, camera and headers.** B12#13 initializes every row and queries the renderer once per scan. B12#14 has no active camera defect. B12#17–20 record cleanup dispositions. B12#21 registers four headers. [Cache](../../DOCS/bug-register.md#b1213-texture-cache-initialization-and-retirement-assume-a-loaded-renderer) [Camera](../../DOCS/bug-register.md#b1214-camera-startup-writes-a-target-field-with-no-readers) [Cleanup](../../DOCS/bug-register.md#b121720-render-cleanup-has-active-compatibility-constraints) [Project entries](../../DOCS/bug-register.md#b1221-four-active-render-headers-were-absent-from-the-project)
- **Billboard transform.** B15#17 keeps the orbit and yaw for type 15 and limits the progress-based spin to type 14. The combined texture and billboard probe found five failures before the fixes and passed 23 checks afterward. ArchitectureTests passed 3,196,517 checks. Release x86 and both WARP gates passed. Physical client acceptance remains pending. [Billboard](../../DOCS/bug-register.md#b1517-type-15-billboards-can-use-an-undefined-rotation-angle)
- **World rendering and shades.** B14#01 aligns night updates and draws without adding a field night schedule. B14#02 uses the same viewport height for terrain projection and clipping. B15#17 uses the first frame time when a timed shade has no creation clock. The probe had six prior failures and passed all 28 checks after correction. ArchitectureTests passed 3,196,520 checks. Release x86 and both rebuilt WARP gates passed. [Sky](../../DOCS/bug-register.md#b1401-night-sky-layers-use-different-update-and-draw-conditions) [Terrain](../../DOCS/bug-register.md#b1402-terrain-culling-projects-y-with-the-width-shift) [Shade](../../DOCS/bug-register.md#b1517-type-15-billboards-can-use-an-undefined-rotation-angle)
- **Mesh and effect cleanup.** B13#06–09 preserve the mesh format value, remove a no-op restore, trace the test-only helpers, and register three headers. B15#18 records the live angle roles and the effect of the random draw. [Mesh format](../../DOCS/bug-register.md#b130608-mesh-format-names-and-retired-device-helpers) [Project entries](../../DOCS/bug-register.md#b1309-three-active-mesh-headers-were-absent-from-the-project) [Effect cleanup](../../DOCS/bug-register.md#b1518-sword-trail-scratch-values-and-the-skin-effect-angle)
- **Floating objects, terrain color, and trees.** B14#06 preserves the effects across reinitialization and advances the sampling tick. B14#07 checks scene ownership and clamps the full terrain channel. B14#08 preserves active DX11 state. B14#09 uses separate emissive channels. The probe found 11 baseline failures and passed all 27 checks after correction. ArchitectureTests passed 3,196,523 checks. Release x86 and both WARP suites passed. Field acceptance remains pending. [Floating objects](../../DOCS/bug-register.md#b1406-floating-objects-lose-their-water-update-interval) [Terrain color](../../DOCS/bug-register.md#b1407-leaf-placement-needs-a-scene-and-full-terrain-color-wraps-to-zero) [Draw state](../../DOCS/bug-register.md#b1408-floating-object-draws-still-consume-shared-render-state) [Tree color](../../DOCS/bug-register.md#b1409-tree-emission-uses-the-red-input-for-green-and-blue)
- **Mesh cleanup.** B13#14–17 give the object-mask table one definition, remove repeated code and unused includes, and preserve the type 1 costume route. The skin mesh corpus and Release x86 build passed. [Mesh cleanup](../../DOCS/bug-register.md#b131417-mesh-cleanup-and-active-fallback-paths)
- **Double Swing and terrain.** B16#02 submits the ground light once. B14#11 rejects terrain loading on invalid startup data. B14#12–14 address water initialization, leaf recovery, and snow winding. B14#15 restores the native class 1 region profiles. B14#10 preserves the field fog profile. B14#16–17 consolidate checksum storage and register the texture coordinate header. The probe found 14 baseline failures and passed all 24 checks after correction. ArchitectureTests passed 3,196,527 checks. Release x86 and both WARP gates passed. Field acceptance remains pending. [Double Swing](../../DOCS/bug-register.md#b1602-double-swing-submits-its-ground-light-twice) [Terrain loading](../../DOCS/bug-register.md#b1411-terrain-loading-can-proceed-after-a-rejected-startup-checksum) [Dungeon lighting](../../DOCS/bug-register.md#b1415-dungeon-class-1-ignores-the-focused-characters-region)

- **Skill effect draws.** B16#09 keeps Double Swing scale local. B16#10 culls Cancellation at the final pose. B16#13 updates the Arrow mesh once. B16#14 retries failed texture lookups and keeps the resolved index. B16#11 retains the native packed color. B16#08, #12, #15, and #16 record bounded cleanup. The probe found 29 baseline failures and passed all 41 checks after correction. ArchitectureTests passed 3,196,531 checks. Release x86 and both WARP gates passed. Field acceptance remains pending. [Double Swing](../../DOCS/bug-register.md#b1609-double-swing-changes-the-shared-mesh-scale) [Cancellation](../../DOCS/bug-register.md#b1610-cancellation-culls-before-following-its-owner) [Magic Arrow](../../DOCS/bug-register.md#b1613-magic-arrow-updates-its-mesh-twice-in-some-frames)

- **Grid and commerce.** B17#03 corrects partial quest display. B17#04–07 cover overlays, stack split, mix slots and input timing. B17#08–09 guard commerce and tooltip paths. B17#10 removes a self-include while keeping packet consumers. B17#11 fixes the item-use preview. The probe found ten baseline failures and passed 25 current checks. ArchitectureTests passed 3,196,539 checks. The Go contract checks, Release x86, and both WARP gates passed. Gameplay acceptance remains pending. [Grid display](../../DOCS/bug-register.md#b1704-blocked-grid-overlays-extend-outside-the-item-cells) [Commerce](../../DOCS/bug-register.md#b1708-commerce-paths-assume-a-complete-grid-and-prompt) [Tooltip](../../DOCS/bug-register.md#b1709-two-tooltip-routes-bypass-the-row-and-catalog-bounds)

- **UI controls.** B18#04–12 cover caption ownership, mouse routing, list bounds, text alignment, raster calls, progress fill, editable text, and dialogs. B18#15 registers the scrollbar layout header. B18#17 removes unused work and records the remaining cleanup. The probe failed eight of 30 baseline checks and passed all 36 current checks. ArchitectureTests passed 3,196,548 checks. Release x86 and both WARP gates passed. Gameplay acceptance remains pending. [Control changes](../../DOCS/bug-register.md#b1804-constructors-write-through-caller-owned-text) [Validation](../../DOCS/bug-register.md#ui-control-correction-validation)

- **UI control cleanup.** B18#14 and B18#16–18 remove unused controls, layout branches, and state. The production-excerpt probe produced 175 matching layout and event records. The reel uses nine fewer allocations. The notification panel uses one fewer. Release x86 and both WARP suites passed. [Cleanup records](../../DOCS/bug-register.md#b1814-three-widgets-allocate-controls-outside-their-display-paths)

- **Architecture tests.** B19#09 rejects missing source anchors and updates the stale portal assertion. B19#12 locates fixtures from the executable when the working directory has no copy. The architecture runner passed 3,196,551 checks from the repository and the system temporary directory. [Order checks](../../DOCS/bug-register.md#b1909-missing-source-anchors-can-pass-ordering-checks) [Fixture paths](../../DOCS/bug-register.md#b1912-test-data-lookup-depends-on-the-working-directory)

- **Renderer and audit gates.** B19#05 runs the production frame adapter on WARP with mesh and screen readback and recovery. B19#06 promotes current assertions into the default suite. B19#14 checks the 26 shipped terrain fallback cases. B19#15–17 clean up the test runner. Release x86, the three WARP gates, and 3,196,580 architecture checks passed. [Frame adapter](../../DOCS/bug-register.md#b1905-warp-tests-omit-the-production-frame-adapter) [Audit gate](../../DOCS/bug-register.md#b1906-the-opt-in-audit-gate-includes-obsolete-checks) [Ground attachment](../../DOCS/bug-register.md#b1914-the-terrain-oracle-omits-shipped-fallback-fields)

- **I/O, test configurations, and manual probe.** B19#10 adds seven loopback and asset cases to the build. B19#11 passes both WARP suites and 295 socket checks in each Win32 configuration. B19#13 closes the receipt stream and restores the manual probe build path. Receipt lifecycle, matcher tests, and the isolated Release Win32 probe build passed. [Client I/O gate](../../DOCS/bug-register.md#b1910-the-build-omits-the-client-io-probe) [Test settings](../../DOCS/bug-register.md#b1911-standalone-test-build-settings-differ) [Combat probe](../../DOCS/bug-register.md#b1913-the-manual-combat-probe-keeps-its-receipt-open)

- **Inactive field routes.** B04b#01–02 retire the old shop callback, tower-war snapshot, play information, and experience panel. The regression found 16 failures before the correction. Release x86 and 3,195,990 architecture checks passed. The Go wire suite and focused shop, experience, and tower-war tests passed. [Route disposition](../../DOCS/bug-register.md#b04b01-the-legacy-donate-shop-has-no-server-route) [Protocol decision](../../DOCS/protocol/opcode-compatibility-matrix.md#retired-field-routes-2026-12-09)

- **Trade button IDs.** B04b#03 is a false positive. Lookup resolves the two compatibility aliases to the native controls. The lookup test passed. [Trade evidence](../../DOCS/bug-register.md#b04b03-trade-finds-the-native-character-and-inventory-buttons)

- **Drop, merchants and automatic items.** B04b#05–07 preserve packet layouts and valid item and merchant selections. The drop and merchant/item probes passed 13 and 24 checks. The merchant comparison matched 73,728 initialized cases. Twelve focused Go tests and 3,195,994 architecture checks passed. The Release x86 client compiled. [Drop timing](../../DOCS/bug-register.md#b04b05-the-drop-cooldown-is-shared-across-field-scenes) [Merchant classification](../../DOCS/bug-register.md#b04b06-merchant-classification-repeats-a-type-15-outcome) [Item-use result](../../DOCS/bug-register.md#b04b07-automatic-consumables-report-success-without-a-send-attempt)

- **NPC clicks and inventory pages.** B03#04–05 remove duplicate skill-master handling and limit quest routing to NPC IDs. B04b#08 guards the quest prompt. B04b#09 removes two inert inventory page calls. The probe found 26 baseline failures and passed all 40 current checks. Release x86 compiled. Nine Go tests and 3,195,996 architecture checks passed. [NPC routing](../../DOCS/bug-register.md#b0305-player-ids-can-reach-the-merchant-quest-route) [Inventory page cleanup](../../DOCS/bug-register.md#b04b09-the-later-client-bag-pages-never-bind)

- **Inventory grids and sale password.** B04b#10 keeps packet slot limits and Necklace. B03#06 and B02#02 share the retired password branch. B17#12 keeps the alternate resource type mapping. The regression matched 1,305 cases. Release x86, both WARP suites, 3,195,997 architecture checks, and sixteen focused Go tests passed. [Grid binding](../../DOCS/bug-register.md#b04b10-unbound-equipment-and-inventory-grids-duplicate-state) [Password prompt](../../DOCS/bug-register.md#b0306-and-b0202-the-item-sale-password-prompt-has-no-caller) [Grid state](../../DOCS/bug-register.md#b1712-grid-controls-retain-unused-modes-and-fields)

- **Optional chat and guild controls.** B03#07 guards the local experience notice. B03#08 checks the panel and both native controls before saving the promotion target. The focused suite found four baseline failures and passed all 52 checks after correction. The production-method probe passed 48 combinations. Three focused Go promotion tests passed. [Experience notices](../../DOCS/bug-register.md#b0307-the-experience-notice-assumes-all-chat-controls-exist) [Guild prompt](../../DOCS/bug-register.md#b0308-the-guild-prompt-assumes-the-input-panel-exists)

- **Artisan and panel routing.** B04b#11 removes the unsupported Shany mix route. B03#09 preserves channel selection with missing optional controls. B04b#13 removes discarded menu work. Release x86, ArchitectureTests, and focused Go checks passed. [Bug records](../../DOCS/bug-register.md#npc-and-panel-routing-follow-up-2026-12-09)

- **Field input and cooldowns.** B02#04 preserves the exact cast and trade cooldown boundaries. B04a#29 guards the optional skill panel when opening the portal list. B06#02 bounds keyboard input. Release x86 and 3,196,023 architecture checks passed. [Bug records](../../DOCS/bug-register.md#field-input-and-cooldown-follow-up-2026-12-09)

- **Server clock corrections.** B07a#02–05 retain the instance countdown, skill overlay, automatic buff delay, and action cadence after a small backward clock step. All eight new timing checks reproduced the baseline behavior. ArchitectureTests passed 3,196,031 checks after the correction. [Bug records](../../DOCS/bug-register.md#server-clock-correction-follow-up-2026-12-09)

- **Scene lookups and notices.** B06#04–06 bound lookups to their roots, guard notice transfer, and return tree nodes from the generic ID lookup. Four new checks failed against the baseline. ArchitectureTests passed 3,196,035 checks and the production-method probe passed 57 checks. [Bug records](../../DOCS/bug-register.md#scene-lookup-and-notice-transfer-follow-up-2026-12-09)

- **Field controls and guild declaration.** B02#03 restores the declaration button for eligible leaders. B02#05 guards optional field controls. The RPS part of B02#08 is complete. ArchitectureTests passed 3,196,042 checks. The guild flow probe passed 51 checks. [Bug records](../../DOCS/bug-register.md#field-control-and-guild-menu-follow-up-2026-12-09)

- **Party preview and field UI.** B02#09 keeps the caster ID and validates the zone lookup. B02#10 corrects whisper wrapping, firework events, and affect tooltip duration. It also removes an unreachable Cargo prompt branch. Release x86, 3,196,049 architecture checks, 295 socket checks, and 79,006 production-excerpt checks passed. [Bug records](../../DOCS/bug-register.md#party-preview-and-field-ui-follow-up-2026-12-09)

- **Combat shortcuts, secondary targets, and experience.** B04a#03 aligns the magic C.C. shortcut decoder. B04a#06 removes an unreachable comparison. B04a#07 guards both physical secondary target paths against party and safe-cell hits. B04a#08 omits the zero-EXP notification. Release x86, 3,196,053 architecture checks, 295 socket checks, 65,581 excerpt checks, and nine focused Go tests passed. [Bug records](../../DOCS/bug-register.md#combat-shortcuts-secondary-targets-and-experience-2026-12-09)

- **Attack recovery and effect placement.** B04a#10 retains the verified recovery predicate. B04a#11–15 correct critical caption timing, Kefra effect ownership, the displacement gate, fallback sparks, and skill 114 placement. Release x86, 3,196,059 architecture checks, 295 socket checks, 806 excerpt checks, both WARP gates, and seven Go tests passed. [Bug records](../../DOCS/bug-register.md#attack-recovery-and-effect-placement-2026-12-09)

- **Combat scene ownership and air-travel landing.** B04a#16 has no reachable null owner in field packet dispatch. B04a#17 removes dead attack code. B04a#18–19 clamp landing to terrain and name reachable phases. The 630-case comparison reproduced 200 previous failures and passed every case after the correction. Release x86, ArchitectureTests, SocketReceiveTests, both WARP gates, and eight focused Go tests passed. [Bug records](../../DOCS/bug-register.md#combat-scene-ownership-and-air-travel-landing-2026-12-09)

- **Skill movement and explicit secondary targets.** B04a#20 gates area casts during walk and run. B04a#21 offers the announced city-war enemy through the shared second-target scan. B04a#22 makes the automatic area aim assignment explicit. Release x86, ArchitectureTests, and four focused Go tests passed. [Bug records](../../DOCS/bug-register.md#skill-movement-and-explicit-secondary-targets-2026-12-09)

- **Skill shortcuts, swing effects, and cast results.** B04a#23 guards shortcut owners. B04a#24 keeps the full swing ID. B04a#25 reports blocked automatic Heal as failure. B04a#26 checks the Illusion Move interval. Release x86, ArchitectureTests, SocketReceiveTests, both WARP gates, the swing probe, and focused Go tests passed. [Bug records](../../DOCS/bug-register.md#skill-shortcuts-swing-effects-and-cast-results-2026-12-09)

- **Shortcut, portal, and camera controls.** B04a#27–28 and B03#17 remove unused skill and key paths. B04a#30 loads one portal page. B04a#31 guards the optional sky. Release x86, ArchitectureTests, SocketReceiveTests, and both WARP gates passed. [Bug records](../../DOCS/bug-register.md#ranges-of-portal-shortcut-and-camera-controls-2026-12-09)

- **Field event and packet ownership.** B04b#12 removes unused panel and timer state. B04b#14 guards cargo, swap visuals, quit, and affected scene ingress. ArchitectureTests passed 3,202,362 checks. Release x86, both WARP gates, SocketReceiveTests, and the 15-case handler probe passed. [Event state](../../DOCS/bug-register.md#b04b12-legacy-event-state-and-active-instance-counts) [Packet owners](../../DOCS/bug-register.md#b04b14-field-packet-and-ui-owners)

- **Trade, HUD, and unused policies.** B04b#15 reuses equipment locks and removes duplicate state. Keep the firework paths because item effects can change its type. B03#19 removes unused HUD bindings. B07a#10–13 removes unused helpers and tests their active counterparts. Release x86, 3,202,316 architecture checks, 295 receive checks, both WARP gates, and the focused Go tests passed. [Trade record](../../DOCS/bug-register.md#b04b15-trade-and-shop-duplicate-state) [HUD record](../../DOCS/bug-register.md#b0319-unused-hud-bindings)

- **Client startup, item colors, and shared tables.** B05#19 removes unused loaders and stubs. B05#20 preserves item color output with fewer queries. B05#17–18 and B05#21 remove unused declarations, tables, and includes. The comparison passed 12,830,494 cases. The eight active tables retain every value. Release x86, ArchitectureTests, SocketReceiveTests, both WARP gates, and focused Go tests passed. [Startup record](../../DOCS/bug-register.md#b0519-unused-basedef-startup-and-mutation-paths) [Color record](../../DOCS/bug-register.md#b0520-redundant-item-color-calculations)

- **Client input, effects, and shared runtime state.** B06#20–23 removes unused IME state, object-manager fields, globals, and overwritten assignments. Keep the active mesh cache literal and accelerator resources. B10#18 removes test-only helpers and exercises the existing policies. The comparisons matched 512 camera cases and 294,912 effect counts. Release x86, ArchitectureTests, SocketReceiveTests, the launcher language tests, and both WARP gates passed. [Input record](../../DOCS/bug-register.md#b0620-unused-ime-and-camera-state) [Effect count](../../DOCS/bug-register.md#b0621-object-manager-effect-count-and-unused-state)

- **Entities, platform helpers, and audio.** B10#15–16 removes unused methods and fields. B11#17–19 removes unused audio and platform code. Windows MMIO passed 59 checks before and after the WAV cleanup. All 504 cannon comparisons matched. Release x86, 3,202,314 architecture checks, 295 socket checks, and both WARP gates passed. [Entity record](../../DOCS/bug-register.md#b1015-entity-methods-without-callers) [Audio record](../../DOCS/bug-register.md#b1118-unused-audio-paths-and-wav-reader-lifecycle)

- **Core visual effects and Crystal packet values.** B15#17–18 remove unused fields and operations. The active trail statements, random call order, 60 shade cases, and 24 beam cases match. B07b#07 keeps the Crystal's packet values in the wire header. Release x86, 3,202,314 architecture checks, 295 socket checks, both WARP gates, and the focused Go Crystal suite passed. [Core effects](../../DOCS/bug-register.md#b1517-type-15-billboards-can-use-an-undefined-rotation-angle) [Crystal](../../DOCS/bug-register.md#b07b07-the-crystal-appearance-header-shares-packet-values)

- **Wire declarations, scene state, and sun update.** B07b#06 binds the live item and packet declarations. B01#20 and B01#19 remove unused state and preserve active clock updates and draggable-panel camera triggers. B14#20 removes the uncalled sun overload. The excerpt comparison matched 262,972 cases. Release x86, ArchitectureTests, SocketReceiveTests, both WARP gates, and focused Go tests passed. [Wire record](../../DOCS/bug-register.md#b07b06-live-packet-contracts-had-unused-declarations) [Scene record](../../DOCS/bug-register.md#b0119-unused-scene-members-and-live-camera-triggers) [Sun record](../../DOCS/bug-register.md#b1420-sun-update-overload-and-unused-visibility-field)

- **Terrain bounds, house types, and item footprints.** B14#22 preserves render windows, masks, and the fallback attachment checks. B14#21 removes the unused type 10 path. B17#17 freezes the existing item footprints and keeps the active server quote. Release x86, 3,202,314 architecture checks, 295 receive checks, both WARP gates, and the focused Go sale suite passed. [Terrain record](../../DOCS/bug-register.md#b1422-terrain-and-world-code-retains-unused-state) [House record](../../DOCS/bug-register.md#b1421-the-type-10-house-draw-has-no-producer) [Grid and sale record](../../DOCS/bug-register.md#b1717-merchant-quotes-and-immutable-item-footprints)

- **Actor and ambient render state.** B08#05 restores normal cape blending and initializes gold armor inputs. B08#06 keeps the active DX11 bridge and fixes the character threshold at the configured 32-bit value. B10#04 scopes fish and ship state. All 896 extracted draw-state scenarios and both WARP gates passed. [Shadow record](../../DOCS/bug-register.md#b0805-shadow-body-blending-reaches-the-cape) [Character inputs](../../DOCS/bug-register.md#b0806-character-draws-use-active-blend-and-alpha-inputs) [Ambient state](../../DOCS/bug-register.md#b1004-fish-and-ship-draws-change-subsequent-draws)

- **Field controls and inactive packets.** B02#01 removes eleven shadowed branches and three unused close fallbacks. B02#07 retires `0x1D0` and `0x755`. B04a#02, B05#05–06, B06#10, and B17#10 remove the dependent legacy code and declarations. B07b#01 records six retired opcodes and six pending decisions. The baseline failed 22 new checks. All passed after the change. ArchitectureTests passed 3,201,800 checks. SocketReceiveTests passed 295 checks. The Go wire suite and focused Water and shop tests passed. [Controls](../../DOCS/bug-register.md#b0201-field-controls-have-duplicate-dispatch-branches) [Receive decisions](../../DOCS/bug-register.md#b0207-field-dispatch-admits-obsolete-packets)
- **Legacy scenes, types, and receive routes.** B05#07 removes 28 unused structs and the remaining Donate vector and type. B01#10 completes B07b#01, including the native encode variants left as stubs in this client. B01#09 removes the unreachable demo factory and files. B06#11–12 and B05#14 cover the dependent globals, scene states, and types. The baseline failed 39 checks. ArchitectureTests passed 3,201,764 checks, SocketReceiveTests passed 295, and both WARP gates passed. The Go wire, login, transfer, and premium shop tests passed. [Receive disposition](../../DOCS/bug-register.md#b0110-regional-and-encode-handlers-have-no-active-flow) [Demo disposition](../../DOCS/bug-register.md#b0109-the-demo-scene-has-no-transition)

- **Summon text, C.C. acquisition, and height projection.** B02#06 bounds the visible text and whisper body. B04a#01 includes the final eligible actor in the in-range scan. B05#03 checks the destination and blocks outside cells before reading attributes. ArchitectureTests failed four new checks on the baseline and passed all 3,201,768 after the changes. The production-code probe showed three failures before the changes and passed 13 afterward. The socket suite passed 295 checks, both WARP gates passed, and the Go wire suite passed. B05#01 has an unused damage query defect. B05#02 concerns unassigned mount IDs. [Summon text](../../DOCS/bug-register.md#b0206-summon-formatting-uses-unbounded-writes) [Fixed acquisition](../../DOCS/bug-register.md#b04a01-fixed-melee-acquisition-skips-the-final-actor) [Height projection](../../DOCS/bug-register.md#b0503-height-projection-can-access-a-missing-destination-and-wrap-world-coordinates) [Damage query](../../DOCS/bug-register.md#b0501-an-unused-damage-query-skips-the-equipped-main-hand) [Mount IDs](../../DOCS/bug-register.md#b0502-legacy-premium-mount-preview-range-differs-in-two-queries)

- **Item requirements, weapon trails, and camera shake.** B05#04 shares the existing transformation and Soul Limit check with the tooltip. B06#08 validates the frame hierarchy and shares the hand transform with the trail. B06#09 restores the original shake waveform and clamps the camera ages. Five new architecture checks failed on the baseline. All 3,201,773 passed after the changes. The camera and equipment probe passed 35 checks. The weapon probe passed 10. Both WARP gates and focused Go equipment tests passed. [Tooltip](../../DOCS/bug-register.md#b0504-tooltip-requirement-color-omits-the-soul-limit-check) [Weapon trails](../../DOCS/bug-register.md#b0608-weapon-trail-setup-assumes-a-complete-frame-hierarchy) [Camera shake](../../DOCS/bug-register.md#b0609-camera-shake-amplifies-vertical-motion-and-retires-on-clock-rewind)

- **Actor restoration, timing, and Dilpunch.** B08#07 shares body mesh construction between initial creation and graphics restoration. B08#08 validates rendered body and mount animation cuts. B08#09 leaves the Dilpunch jewel state with full owner affect updates. Five architecture checks failed before the corrections. All 3,201,778 passed afterward. The production-excerpt probe passed 23 checks. [Restoration](../../DOCS/bug-register.md#b0807-device-restoration-drops-the-actors-costume-and-special-skin) [Animation timing](../../DOCS/bug-register.md#b0808-motion-completion-reads-the-wrong-skeleton-for-costumes) [Dilpunch](../../DOCS/bug-register.md#b0809-compact-berserk-data-can-set-the-owners-dilpunch-flag)

- **Actor overlays, costume triage, and cadence.** B08#10 projects normal and expanded HP into both actor bars and guards absent controls. B08#11 removes overwritten costume writes and records the five empty item IDs. B08#12 bounds movement intervals and preserves ordinary cadence. Five source checks failed before the changes. ArchitectureTests passed 3,201,789 checks afterward. The production-excerpt probe passed 884 checks. [Overlays](../../DOCS/bug-register.md#b0810-actor-overlays-require-available-controls) [Costumes](../../DOCS/bug-register.md#b0811-legacy-costume-routes-contain-unused-writes-and-item-cases) [Cadence](../../DOCS/bug-register.md#b0812-travel-effects-and-motion-use-unchecked-intervals)

- **Iron Spear, hit reactions, and the Golem look.** B09#03 shares the secondary player filter across click, movement, and C.C. attacks. B09#04 projects HP after a hit and guards absent controls. B09#05 matches the Golem emitter in both examined 7.48 binaries. ArchitectureTests passed 3,201,792 checks. The production-excerpt probe passed 1,038 cases and six focused Go regressions passed. [Iron Spear](../../DOCS/bug-register.md#b0903-iron-spear-secondary-player-filters-disagree) [HP](../../DOCS/bug-register.md#b0904-hit-reactions-leave-hp-bars-stale-or-access-absent-controls) [Golem](../../DOCS/bug-register.md#b0905-golem-skin-2-follows-the-original-particle-guard)

- **BM afterimages, effect deadlines, and optional resources.** B09#06 keeps all six intervals positive. B09#07 preserves scheduled tick zero and the avatar delay. B09#08 guards available resources and keeps independent effects. Three source checks failed on the baseline. ArchitectureTests passed 3,201,798 checks after the fixes. The production excerpt passed 47 checks and both WARP gates passed. [Afterimages](../../DOCS/bug-register.md#b0906-bm-avatar-afterimages-use-an-unsigned-interval) [Clock](../../DOCS/bug-register.md#b0907-effect-deadlines-wrap-at-the-server-tick-boundary) [Resources](../../DOCS/bug-register.md#b0908-optional-effect-meshes-and-billboards-need-local-guards)

- **Mount setup, Carry, and actor labels.** B09#09 keeps mount setup active with an absent rider mesh. B09#11 removes a self-copy from the inventory slot update. B09#12 keeps guild and summon state when labels are absent. Four checks failed on the baseline. ArchitectureTests passed 3,201,802 checks. The production excerpts passed 540 checks and both WARP gates passed. [Mount](../../DOCS/bug-register.md#b0909-mount-setup-assumes-the-rider-mesh-exists) [Carry](../../DOCS/bug-register.md#b0911-the-carry-update-copies-the-inventory-array-onto-itself) [Labels](../../DOCS/bug-register.md#b0912-guild-and-summon-updates-assume-actor-controls-exist)

- **Actor packets, whispers, and hover.** B09#13 gates world destinations and optional field state. B09#14 preserves whisper bytes at the formatted row boundary. B09#15 uses the previous hover state for the selection cue. Seven checks failed on the baseline. ArchitectureTests passed 3,201,809 checks. The production excerpts passed 321 checks. Both WARP gates and 295 receive checks passed. [Actor packets](../../DOCS/bug-register.md#b0913-actor-packets-assume-field-objects-and-compare-a-wrapping-deadline) [Whisper](../../DOCS/bug-register.md#b0914-actor-whispers-count-the-sender-name-twice) [Hover](../../DOCS/bug-register.md#b0915-character-hover-evaluates-sound-after-changing-hover-state)

- **Actor labels, overhead chat, and physical pursuit.** B09#16 shares the visibility rules and separates common mesh bars. B09#17 bounds chat and guards its control. B09#18 shares the bounded route approach. ArchitectureTests passed 3,201,813 checks. Production excerpts passed 25,398 checks. Both WARP gates and 295 receive checks passed. [Labels](../../DOCS/bug-register.md#b0916-common-mesh-label-visibility-and-bar-positions-diverge) [Chat](../../DOCS/bug-register.md#b0917-overhead-chat-assumes-a-name-label-and-unbounded-text) [Pursuit](../../DOCS/bug-register.md#b0918-automatic-physical-pursuit-lacks-a-step-limit)

- **Death smoke, Hunter effects, and mount costumes.** B09#19 is a false positive for current Intel GPUs. B09#21 retains the initial height offset and keeps both heal IDs on the shared effect. B09#22 preserves the current legacy selector map and applies the available horse model for selector 41. The production excerpts confirmed the mounted and unmounted height fix and compared 1,542 mount states. The architecture, receive, and WARP suites passed. [Death smoke](../../DOCS/bug-register.md#b0919-legacy-death-smoke-blending-on-intel-adapters) [Effects](../../DOCS/bug-register.md#b0921-hunter-avatar-effects-lose-their-initial-height-offset) [Mounts](../../DOCS/bug-register.md#b0922-legacy-carnival-mount-selects-missing-meshes)

- **Ground movement, speed, and Coin.** B09#23 checks the field and actor before continuing a ground route. Speed still derives from the actor's score. B09#24 retains the native `0x3AF` reader with owner and state guards. RMB and the unbound grids were already retired. The architecture runner passed 3,201,827 checks. The production excerpts passed 56 cases. All 295 receive checks and seven focused Go wire tests passed. [Movement](../../DOCS/bug-register.md#b0923-ground-movement-assumes-the-current-scene-is-the-field) [Coin](../../DOCS/bug-register.md#b0924-rmb-coin-and-unbound-equipment-slots-have-distinct-contracts)

- **Castle, ships, and ground items.** B10#01 removes 18 calls to the constant-zero helper. Keep the castle coordinate and cape checks and the Noatum receiver. B10#05 skips ship animation without a skin. B10#07 keeps invalid catalog IDs outside direct entity updates and bounds item and Coin labels. The architecture suite passed 3,201,832 checks. All 295 receive checks, both WARP gates, five focused Go tests, and the production excerpts passed. [Castle](../../DOCS/bug-register.md#b1001-the-castle-zone-stub-adds-redundant-tests) [Ship](../../DOCS/bug-register.md#b1005-a-visible-ship-can-lack-its-animated-skin) [Ground items](../../DOCS/bug-register.md#b1007-ground-item-methods-can-read-outside-the-catalog)

- **Static objects, ground items, gates, and ambient entities.** B10#08 restores native fading and culling and retains the native dungeon light formula. B10#09 removes the unreachable item and gate cases. B10#10 initializes gate and cannon fields and uses the same fish and butterfly skin setup at creation and recovery. ArchitectureTests passed 3,201,837 checks. The production excerpts, 295 receive checks, and both WARP gates passed. [Static objects](../../DOCS/bug-register.md#b1008-static-field-objects-skip-native-fade-and-cull-cases) [Ground items and gates](../../DOCS/bug-register.md#b1009-overlapping-ground-item-and-gate-conditions) [Entity defaults and restoration](../../DOCS/bug-register.md#b1010-gate-and-cannon-defaults-and-ambient-mesh-restoration)

- **Ambient DX11 draws and old adapter branches.** B14#05 had a complete state scope. Its leaf draw and the B10#12 fish, butterfly, and ship draws now use explicit state. B10#14 removes retired adapter branches from projectile, cannon, and ground-item draws. The ground-item differential matched 16,777,216 cases. ArchitectureTests passed 3,201,838 checks. The render and field gates passed on WARP. The field gate also passed on Intel Iris Xe. [Leaves](../../DOCS/bug-register.md#b140405-tree-and-leaf-state-persists-into-later-dx11-draws) [Ambient skins](../../DOCS/bug-register.md#b1012-ambient-skins-use-implicit-render-state) [Adapter branches](../../DOCS/bug-register.md#b1014-legacy-adapter-branches-in-world-entities)

- **Device startup and picking.** B11#04 initializes the base device state and removes the unpaired pause counter. B11#06 publishes the mesh manager after initialization. B11#09 checks draw dependencies and rejects invalid camera rays before hit testing. The production adapter verified mesh retry, valid picking, and invalid inputs. Both other WARP gates and the Release x86 build passed. ArchitectureTests passed 3,201,838 checks and SocketReceiveTests passed 295 checks. [Device defaults](../../DOCS/bug-register.md#b1104-device-defaults-and-startup-activation-have-different-owners) [Mesh startup](../../DOCS/bug-register.md#b1106-failed-mesh-initialization-publishes-an-incomplete-manager) [Picking](../../DOCS/bug-register.md#b1109-draw-and-picking-paths-accept-invalid-dependencies)

- **Sprite refinement, animated numbers, and clock startup.** B11#02 reproduces the scale limit with an injected atlas. The distributed texture table leaves that slot empty. Preserve the renderer. B11#03 seeds the clock before publication. B11#05 checks absent text and bounds the node lifetime and opacity. The font probe passed 15 cases after six baseline failures. [Overlay](../../DOCS/bug-register.md#b1102-the-2d-refinement-overlay-has-no-shipped-atlas) [Clock](../../DOCS/bug-register.md#b1103-the-timer-constructor-publishes-an-uninitialized-clock) [Animated numbers](../../DOCS/bug-register.md#b1105-animated-numbers-assume-valid-text-and-lifecycle-state)
- **Inactive drift and character classes.** B01#03's adjustment is disabled in all current scenes. The B01#07 probe verified the class index for every signed 16-bit input. [Drift](../../DOCS/bug-register.md#b0103-packet-clock-correction-is-inactive-in-current-scenes) [Class index](../../DOCS/bug-register.md#b0107-the-character-class-index-stays-in-range)
- **Protocol compatibility and demo retirement.** B07b#03 retains the hometown notification layout alongside server position updates. Four Go tests passed. B07b#04 preserves the tested ticket grammar. B07b#05 stays within the bet range in 35,000 probe cases. B10#19 and B14#19 are covered by the earlier scene retirement. [Hometown](../../DOCS/bug-register.md#b07b03-hometown-binding-uses-confirmed-server-positions) [Tickets](../../DOCS/bug-register.md#b07b04-migration-tickets-preserve-their-existing-numeric-prefix-grammar) [Bets](../../DOCS/bug-register.md#b07b05-bet-increments-use-bounded-amounts) [Retirement](../../DOCS/bug-register.md#b0109-the-demo-scene-has-no-transition)

- **Server selection presentation.** B01#04 separates the logo halves at 1600. B01#05 applies the fade endpoints and preserves the login caption backgrounds. The production probe failed nine checks on the baseline and passed all 53 after the changes. [Logo](../../DOCS/bug-register.md#b0104-the-logo-halves-overlap-at-1600-pixels) [Fades](../../DOCS/bug-register.md#b0105-login-and-selection-fades-miss-their-endpoints)
- **Music and sound effects.** B11#07 cleans a failed track start and validates the destination channel and path. B11#10 releases incomplete device setup and preserves the first buffer error. The probe failed 18 baseline checks and passed all 44 after the changes. Release x86, ArchitectureTests, and SocketReceiveTests passed. [Music](../../DOCS/bug-register.md#b1107-music-startup-can-retain-a-partial-graph) [DirectSound](../../DOCS/bug-register.md#b1110-directsound-setup-leaves-partial-state-and-masks-buffer-errors)

- **Chat, mix help, and field UI.** B07a#06 and B07a#08 correct initial chat admission and the loaded record count. B03#10 and B03#11 restore the text fallback and scale the Jackpot offset. B03#12 fixes the guild mark sentinel and eviction state. B03#13 bounds localized party and drop captions. B02#11 and B05#08 remove retired code. The production excerpts passed 27 checks after 10 failures on the baseline. Both WARP gates and the 295 socket checks passed. [Chat](../../DOCS/bug-register.md#b07a06-empty-chat-history-counts-as-submitted-messages) [Mix help](../../DOCS/bug-register.md#b07a08-a-standalone-mix-help-header-increments-the-loaded-count) [HUD and Jackpot](../../DOCS/bug-register.md#b0310-and-b0311-hud-fallback-and-jackpot-layout) [Guild mark](../../DOCS/bug-register.md#b0312-guild-mark-eviction-uses-the-wrong-empty-slot-sentinel) [Captions](../../DOCS/bug-register.md#b0313-localized-party-and-drop-captions-can-exceed-64-bytes) [Cleanup](../../DOCS/bug-register.md#b0211-and-b0508-retired-download-and-formatting-code)

- **Large-pool healing.** B07a#07 has a synthetic helper failure. The current server's score producers leave the activation field zero. The active gameplay route has no reported defect. Three focused Go wire tests passed. [Score evidence](../../DOCS/bug-register.md#b07a07-large-pool-healing-can-exceed-the-supplied-maximum)

- **Asset loading and input startup.** B06#15 binds IME to one window and checks conversion. B06#16 initializes startup data and validates resource rows. B06#17 preserves valid tables on rejection and rejects a truncated executable path. Three table checks and five startup checks reproduced failures. ArchitectureTests, both WARP gates, and the asset audit passed. [IME](../../DOCS/bug-register.md#b0615-ime-startup-and-conversion-use-incomplete-input-state) [Resource list](../../DOCS/bug-register.md#b0616-client-startup-publishes-partial-resource-rows) [Asset loads](../../DOCS/bug-register.md#b0617-asset-loads-can-change-state-after-rejecting-input)

- **Character and server selection.** B01#11 fixes the costume in diagnostics and removes redundant sample color and guild operations. B01#12 initializes scene state and removes an inactive field log call. B01#15 retires demo actors while preserving the live background. Five source checks failed before the changes. ArchitectureTests, both WARP gates, and the asset audit passed. [Preview](../../DOCS/bug-register.md#b0111-the-preview-log-labels-the-familiar-as-a-costume) [Startup](../../DOCS/bug-register.md#b0112-server-selection-retains-unbound-controls-and-a-field-log-call) [Background](../../DOCS/bug-register.md#b0115-server-selection-walks-an-inactive-demo-actor-list)

- **Inactive caller claims.** B05#09 receives offsets derived by searching the same input. B05#11 always receives the local attack output address. B08#17's periodic adjustment remains disabled. [Name separator](../../DOCS/bug-register.md#b0509-name-separator-offsets-come-from-the-input-string) [Critical output](../../DOCS/bug-register.md#b0511-local-attack-prediction-supplies-a-double-critical-output) [Visual timers](../../DOCS/bug-register.md#b0817-periodic-clock-adjustments-are-inactive-for-human-effects)

- **Grid ownership, refinement, and materials.** B17#15 transfers the copy only after visual construction and grid acceptance. B05#10 keeps the base grade if no gem variant is encoded. B08#13 removes repeated copies and keeps the native emission and current preview alpha path. B03#20 repairs four field log line endings. ArchitectureTests, three WARP gates, and the asset audit passed. [Grid](../../DOCS/bug-register.md#b1715-failed-grid-visual-construction-can-leave-an-item-copy-allocated) [Refinement](../../DOCS/bug-register.md#b0510-raw-monster-hp-item-values-can-produce-a-gem-variant) [Material](../../DOCS/bug-register.md#b0813-human-material-copies-repeat-after-buff-tinting) [Field log](../../DOCS/bug-register.md#b0320-field-startup-records-contain-literal-newline-escapes)

- **DX11 startup and rendering.** B01#14 and B06#14 remove empty startup traversals. B05#15 and B11#11 remove unused vertex arrays. B11#12 removes unread DX9 state. B11#14 uses exact crop endpoints on all adapters. B11#15–16 remove retired display operations and duplicate state. B14#18 removes an empty sky override and leaf skips for obsolete adapters. The quad probe passed 1,944 comparisons. The state probe matched 1,536 cases. [Startup](../../DOCS/bug-register.md#b0114-and-b0614-scene-restore-traversal-starts-with-an-empty-scene) [State](../../DOCS/bug-register.md#b1112-the-world-block-writes-unused-fixed-function-state) [UI crop](../../DOCS/bug-register.md#b1114-ui-crop-endpoints-lose-texture-precision-on-nvidia)

- **Character and window startup.** B01#13 keeps the game accelerators and moves both cursor groups to neutral. B01#16 retains the active preview. B01#17 retires unused scene methods and the resource-name lookup. B01#18 removes the empty header and unused window setup while preserving the live IME path. B06#18 removes unreferenced tree stubs. B05#16 removes a duplicate unused packet header. [Resources](../../DOCS/bug-register.md#b0113-retired-win32-template-and-locale-bound-cursors) [Preview](../../DOCS/bug-register.md#b0116-the-legacy-preview-viewport-is-unreachable) [Scene methods](../../DOCS/bug-register.md#b0117-unused-scene-methods-and-resource-name-lookup) [Window cleanup](../../DOCS/bug-register.md#b0118-unused-window-setup-and-write-only-fields)

- **Field controls and chat.** B02#12/#13 remove dead field storage and statements. B03#14/#15/#16/#18 remove inert controls and repeated chat and guild-mark work. B04a#04/#05/#09 remove unused automatic combat and mount paths. The compared chat, Combat Control, and guild mark cases matched. [Validation](../../DOCS/bug-register.md#field-controls-and-chat-validation)

- **Actor, resources, and diagnostics.** B05#12 guards vector addition. B05#13 verifies the shared control numbers in loaded scenes. B08#14/#15/#18 remove inactive actor state and include mob ID 1000 in the corpse offset. B11#20 bounds diagnostic input. B17#13 removes unused costume aliases. [Validation](../../DOCS/bug-register.md#actor-and-diagnostics-validation)

- **Final P3 lot.** B06#13 guards empty hand references. B07a#09 bounds casting and keeps the secondary mastery mask. B08#16 and B17#14 remove unused actor and grid state. [Skeleton](../../DOCS/bug-register.md#b0613-an-absent-hand-bone-matches-the-skeleton-root) [Skill admission](../../DOCS/bug-register.md#b07a09-the-client-casting-gate-admits-unsupported-skill-ids) [Actor](../../DOCS/bug-register.md#b0816-actor-animation-appearance-and-score-retain-unused-state) [Grid](../../DOCS/bug-register.md#b1714-item-grid-methods-and-controls-retain-unused-state)

The bug register addresses all 398 catalog IDs, including repeated causes.
The coverage recheck found 338 IDs in section headings with records and 60
in grouped entries. Partial findings and client acceptance remain open.

- **Field scene follow-up.** B02#08 removes unread member state and the
  unbound second Cargo panel. Keep the TOTO interface path and its request
  contract. The two native Meteor Storm captures only establish the center
  explosion interval, so B16#05 keeps the current quadrant intervals.
  [Field state](../../DOCS/bug-register.md#b0208-unread-field-scene-state)
  [Meteor Storm](../../DOCS/bug-register.md#b1605-meteor-storm-quadrant-interval-differs-from-adjacent-quadrants)

- **Direct3D follow-up.** B07a#01 and B19#07 remove the retired adapters.
  The automated checks cover the active minimap and mesh loader paths.
  [Direct3D validation](../../DOCS/bug-register.md#retired-direct3d-9-test-adapters)

## Local visual session

On 2026-12-09, the Release x86 solution compiled after the chat and guild
changes. ArchitectureTests passed 3,196,001 checks. SocketReceiveTests passed
295 checks. The installed `WYD.exe` matched SHA-256
`D3630DF0F19D171B09682D4887E06BBFE10F7A6968094FB5CF39F055D74E5900`.
The previous local client files have a backup in the QA output directory.

The server runs from `SOURCE/SERVER/` on `127.0.0.1:8281` and `:8282`.
Its PostgreSQL cluster uses `127.0.0.1:55432` and a fresh `visualqa` database.
The first session used a loopback server-list override. The file is currently
absent. The last observed game session connected to the VPS on port 8281. Restore the
override before the next local session. Population counts can show as
unavailable on loopback. [Local connection procedure](../../DOCS/build-and-integration.md#local-client-connection)

The prior `WYD.exe` included the core visual effect cleanup.
Its verified SHA-256 was
`ABC39DCDBF4BE9BBD998C371D0C72B4B448C3828AD8B20EB14F9679D61B1C920`.
The backup at `build/temporary/client-build/core-effects-audit/WYD.before-core-effects.exe`
retains the prior entity, platform, and audio lot with SHA-256
`173509F80E4F837D10D5352173E571BB5B2E555DA1922ABC68E6455BE7AF5BC0`.
The game remained closed during installation. The installed crash reporter
already matched the build.

The prior `WYD.exe` included the wire, scene state, and sun cleanup.
Its SHA-256 is `6D4AF3A3AED3F173DDC2D69364EE708D537681F35AE5E07754430BA89EDC6B87`.
The backup at
`build/temporary/client-build/scene-wire-cleanup/WYD.before-scene-wire-cleanup.exe`
matches the prior hash above. The solution built directly. The game remained
closed and the standalone Windows Error Reporting gate was skipped.
The prior `WYD.exe` included the terrain, house, and grid cleanup.
Its SHA-256 is `4D3D44211F914EE61F56F3BF020582B52A83B32FF51BA7A62C8C08DBD0879D1F`.
The backup at
`build/temporary/client-build/world-grid-cleanup/WYD.before-world-grid-cleanup.exe`
matches the prior hash.
The prior Release x86 `WYD.exe` included the actor and ambient draw fixes.
Its SHA-256 is `3B98896616076148557B280080988E274962B2C72239BDDE003C2AEFC2307613`.
The backup at
`build/temporary/client-build/draw-state-audit/WYD.before-draw-state-audit.exe`
matches the terrain, house, and grid build. ArchitectureTests passed 3,202,316
checks. SocketReceiveTests passed 295 checks. Both WARP gates passed.
The game remained closed. The solution build skipped the standalone WER test.
The rebuilt reporter changed 10 timestamp and CodeView bytes. The installed
reporter retains the prior hash.
The prior Release x86 `WYD.exe` includes the field control and packet cleanup.
Its SHA-256 is `0E1A33A9D423AD4775E912A56DB071E2F96621D01FBA985A52A288018E61AEDD`.
The backup at
`build/temporary/client-build/field-route-retirement/WYD.before-field-route-retirement.exe`
matches the actor and ambient draw build. The solution built directly.
The game remained closed and the standalone WER gate was skipped.
The rebuilt reporter changed only timestamp and CodeView age bytes.
The installed reporter retains the prior hash.
The prior Release x86 `WYD.exe` includes the legacy scene removal and
the final regional and encode route decisions. Its SHA-256 is
`9DC6A63DE31892D83E6116BB9CB3BC1DC9307D83182D3529947685CDB77A7FBE`.
The backup at
`build/temporary/client-build/legacy-scene-retirement/WYD.before-legacy-scene-retirement.exe`
matches the field control and packet build. Direct solution build and both
WARP gates passed. The standalone WER gate remains pending. The rebuilt
reporter differs by 10 timestamp and CodeView age bytes. The installed
reporter retains the prior hash. The game remained closed.
The prior Release x86 `WYD.exe` includes the summon, fixed acquisition,
and height projection corrections. Its SHA-256 is
`691A78A3E8D3A1EF355F75D3C8AC5E170DBF71829E8465D044795E5065717D7E`.
The backup at
`build/temporary/client-build/field-acquisition-audit/WYD.before-field-acquisition-audit.exe`
matches the legacy scene removal build. The solution and both WARP gates
passed. The standalone WER gate remains pending. The rebuilt reporter
differs by 10 timestamp and CodeView age bytes. The installed reporter retains
its prior hash. The game remained closed.
The prior Release x86 `WYD.exe` included the item requirement, weapon
trail, and camera shake changes. Its SHA-256 was
`DB2901A5C0B2254CAD2277F089D87E68E9A53F56EF01CC014BF5ABA8E67F82BC`.
The backup at
`build/temporary/client-build/attachment-camera-audit/WYD.before-attachment-camera-audit.exe`
matches the summon, fixed acquisition, and height projection build.
The solution and both WARP gates passed. The standalone WER gate remains
pending. The rebuilt reporter differs by 10 timestamp and CodeView age bytes.
The installed reporter retains its prior hash. The game remained closed.
The prior Release x86 `WYD.exe` included actor restoration, animation
timing, and Dilpunch ownership. Its SHA-256 was
`BCB5012C95890A58780F22EB3AA429A81053D3562BE25B4708343D0277DBECED`.
The backup at
`build/temporary/client-build/skin-restore-audit/WYD.before-skin-restore-audit.exe`
matches the prior lot. The solution and three WARP gates passed. The standalone
WER gate remains pending. The reporter matched after normalizing 10 PE debug
metadata bytes. The game remained closed.
The previous Release x86 `WYD.exe` included actor overlay guards, costume
cleanup, and safe movement intervals. Its SHA-256 is
`FAA04ED6176AC2AEBB7BC47EFD96858635428734D7BEC03DB32DB0EAA996AEBA`.
The backup at
`build/temporary/client-build/actor-ui-timing-audit/WYD.before-actor-ui-timing-audit.exe`
matches the actor restoration lot. The solution, architecture tests, and both
WARP suites passed. The standalone WER gate remains pending. The rebuilt
reporter matches the installed reporter after PE metadata normalization.
The game remained closed.

The prior Release x86 `WYD.exe` included the Iron Spear player filter
and hit-reaction HP projection. Its SHA-256 was
`0464F370B47E11F42E45F15F7EDFF93B93AF7FE5076C09B5220E9A5D2E486887`.
The backup at
`build/temporary/client-build/received-combat-golem-audit/WYD.before-received-combat-golem-audit.exe`
matches the previous build. Release x86, the architecture suite, 295 receive
checks, and both WARP gates passed. The standalone WER gate remains pending.
The rebuilt reporter matches the installed reporter after PE metadata
normalization. The game remained closed.

The prior Release x86 `WYD.exe` included the BM afterimage timing,
effect deadlines, and optional resource guards. Its SHA-256 was
`A03C04995E4436CDBBDAD111DE92043C2A0302B65C0AA0DBA62665635FF76238`.
The backup at
`build/temporary/client-build/avatar-effects-audit/WYD.before-avatar-effects-audit.exe`
matches the Iron Spear and hit-reaction build. The solution, 3,201,798
architecture checks, 47 production-excerpt checks, 295 receive checks,
and both WARP gates passed. The rebuilt reporter matches the installed
reporter after PE metadata normalization. The standalone WER gate and
gameplay acceptance remain pending.

The prior Release x86 `WYD.exe` included the mount setup, Carry
update, and guild and summon label guards. Its SHA-256 was
`DD233CA090DE35336E70F3FCD3E8CCCC116051D013A0D25EF542BDC3D0C19B94`.
The backup at
`build/temporary/client-build/mount-inventory-guild-audit/WYD.before-mount-inventory-guild-audit.exe`
matches the BM afterimage build. The solution, 3,201,802 architecture
checks, 540 production-excerpt checks, 295 receive checks, and both WARP
gates passed. The rebuilt reporter matches after PE metadata normalization.
The standalone WER gate and gameplay acceptance remain pending.

The prior Release x86 `WYD.exe` included the actor packet,
whisper, and hover changes. Its SHA-256 is
`74F535BC6E22C3F3A79F3395AB1C5BD1F8E34BF89B4BD087A2546FC1443F6EAC`.
The backup at
`build/temporary/client-build/actor-packets-hover-audit/WYD.before-actor-packets-hover-audit.exe`
matches the mount setup and inventory build. The solution, 3,201,809
architecture checks, 321 production-excerpt checks, 295 receive checks,
and both WARP gates passed. The Go wire suite and five focused gameplay
tests passed. The reporter matches after PE metadata normalization.
The standalone WER gate and gameplay acceptance remain pending.

The previous Release x86 `WYD.exe` included the actor label, overhead chat,
and physical pursuit changes. Its SHA-256 was
`FB64713270ED1060D6A710F6802F119850530F8A0A60E457C9BBFC69D60978C3`.
The backup at
`build/temporary/client-build/actor-label-pursuit-audit/WYD.before-actor-label-pursuit-audit.exe`
matches the previous build. The solution, 3,201,813 architecture checks,
25,398 production-excerpt checks, 295 receive checks, and both WARP gates
passed. The installed reporter matches after PE metadata normalization.
The standalone WER gate and gameplay acceptance remain pending.

The previous Release x86 `WYD.exe` added the Hunter effect and legacy costume
corrections. Its SHA-256 was
`29473CDE823D548540097534B19D3711DEAEFC566572CC8FCF7AB047A746173E`.
The backup at
`build/temporary/client-build/mount-effect-audit/WYD.before-mount-effect-audit.exe`
matches the actor label build. The solution, 3,201,817 architecture checks,
295 receive checks, and both WARP gates passed. The installed reporter matches
after PE metadata normalization. The standalone WER gate and gameplay
acceptance remain pending.

The prior Release x86 `WYD.exe` adds the ground movement, speed, and Coin
guards. Its SHA-256 is
`DAE24565A73B55C8BBF6980287E40B378AFB72F43BB73395705C551D941F1C2A`.
The backup at
`build/temporary/client-build/movement-coin-audit/WYD.before-movement-coin-audit.exe`
matches the Hunter and costume build. The solution, architecture, receive,
and focused Go wire tests passed. The installed reporter matches after PE
metadata normalization. Gameplay acceptance and the standalone WER gate
remain pending.

The installed Release x86 `WYD.exe` includes the castle, ship, and ground item
follow-up. Its SHA-256 is
`E876F0578E49953DFBF3B6E01A85D83F9026E5C5AC90E2CFC4963442144472FA`.
The backup at
`build/temporary/client-build/castle-ship-item-audit/WYD.before-castle-ship-item-audit.exe`
matches the prior build. The solution, architecture, receive, Go, and both
WARP checks passed. The installed reporter matches after PE metadata
normalization. Gameplay acceptance and the standalone WER gate remain pending.

On 2026-12-10, the static fade, ground item, gate, cannon, and ambient entity
lot superseded the castle and ship candidate. The installed Release x86
`WYD.exe` matches SHA-256
`9E7DD6A36E9FD9349BB700D00FBF8D497F9B76A804989426E52B0CAC703EC740`.
The prior executable is backed up at
`build/temporary/client-build/static-entity-audit/WYD.before-static-entity-audit.exe`.
Both WARP gates and the client solution, architecture, receive, and excerpt
checks passed. The standalone WER gate and gameplay checks remain pending.

On 2026-12-10, the explicit DX11 skin pass superseded the static entity
candidate. The installed Release x86 `WYD.exe` matches SHA-256
`BD303584850672B37CDDC835784F14BE05E69C1193547838BCDC276B551A1240`.
The backup is
`build/temporary/client-build/ambient-skin-pass-audit/WYD.before-ambient-skin-pass-audit.exe`.
The production WARP adapter confirmed identical pixels for equivalent skin
passes and independent state on the next draw. The field fixture passed
on WARP and Intel Iris Xe. The Release x86 build, architecture, and receive
checks passed. Gameplay and the standalone WER gate remain pending.

On 2026-12-10, the device startup and picking lot superseded the explicit
DX11 skin pass candidate. That Release x86 `WYD.exe` matches
SHA-256 `CE1F2827A1CB17892136D7B6696ECCA6AF2632CCEB7CFFABB7CB08DEBB79EE18`.
The backup at
`build/temporary/client-build/device-start-picking-audit/WYD.before-device-start-picking-audit.exe`
matches the previous client. The production WARP fixture and the render and
field WARP gates passed. The installed reporter matches after PE metadata
normalization. Gameplay and the standalone WER gate remain pending.

On 2026-12-10, the animated-number and timer startup lot superseded device
startup and picking. The installed Release x86 `WYD.exe` matches SHA-256
`82CF3A4D9B1F6B6B53301C9E4A8706C99C373A1DDFFDBD6786DE8150D593331A`.
The backup at
`build/temporary/client-build/refinement-font-clock-audit/WYD.before-font-clock-audit.exe`
matches the previous installed client. ArchitectureTests passed 3,201,838
checks and SocketReceiveTests passed 295. All three WARP gates passed. The
installed reporter matches after PE metadata normalization. Gameplay and the
standalone WER gate remain pending.

On 2026-12-10, the server selection presentation lot superseded the
animated-number and clock startup build. The installed `WYD.exe` matches
SHA-256 `7191F8974AEE394D5C29BFBE44918EC89B12D3320C8CA39CFCF41B22599A9D3C`.
The backup is
`build/temporary/client-build/server-select-presentation-audit/WYD.before-server-select-presentation.exe`.
ArchitectureTests passed 3,201,841 checks, SocketReceiveTests passed 295,
and all three WARP gates passed. The installed reporter matches after PE
metadata normalization. Gameplay and the standalone WER gate remain pending.

On 2026-12-10, the audio lifecycle lot superseded the server selection
build. The installed `WYD.exe` matches SHA-256
`A547F682764051B6A41AD7C564EF8BDC89C8A283CF8BDA2D29E80C53371348FA`.
The backup is
`build/temporary/client-build/audio-lifecycle-audit/WYD.before-audio-lifecycle.exe`.
The production-method probe passed 44 checks with simulated interfaces.
ArchitectureTests passed 3,201,844 checks and SocketReceiveTests passed 295.
The installed reporter matches after PE metadata normalization. Audio
playback in game and the standalone WER gate remain pending.

On 2026-12-10, the remaining P2 lot superseded the audio lifecycle build.
The preceding P2 install used `WYD.exe` SHA-256
`B94D236499ED22BFC5720BE3EE080E8A5C6C767CCA5924F69B567BC93FCA935C`.
It installed `WydCrashReporter.dll` SHA-256
`ADF7626813F4D868B20805F9654AEFB79E3A61F62CFBB3958D8F8E5A209D2342`.
Backups are in `build/temporary/client-build/remaining-p2-audit/`. Debug
and Release x86 built successfully. ArchitectureTests passed 3,201,844
checks. SocketReceiveTests passed 295. The render, field, and production
frame WARP gates passed. Two focused probes reproduced the baseline failures
and passed with the fixes. Gameplay and the standalone WER gate remain pending.
[Selection evidence](../../DOCS/bug-register.md#b0102-character-selection-applies-different-legend-grades-by-slot)
[Project evidence](../../DOCS/bug-register.md#b0108-the-visual-studio-project-repeats-paths-and-omits-headers)
[Reporter evidence](../../DOCS/bug-register.md#b1108-repeated-process-and-thread-ids-can-discard-crash-dumps)

The prior P3 interface build of `WYD.exe` had SHA-256
`B812D795F5B736FB68920B9CD577510A1092647373A14FF7332AFA04A34B8539`.
The executable keeps the verified DLL imports and uses the previously verified
reporter. The prior executable is backed up in
`build/temporary/client-build/p3-interface-boundaries/WYD.exe.before`.
ArchitectureTests passed 3,202,880 checks. Both WARP gates, all 295 socket
checks, the 27-check interface probe, and the EN/PT locale-row checks passed.
Gameplay and the standalone WER gate remain pending.

The prior P3 asset loader build of `WYD.exe` had SHA-256
`5677A194BCD5D11662B8F49743C34C11119E06ABB6D56A92C13CE026E93593D4`.
The install keeps the verified reporter. Its backup of the previous client is
`build/temporary/client-build/p3-asset-loaders/WYD.exe.before`.
ArchitectureTests passed 3,202,888 checks and the startup probe passed 12.
Both WARP gates passed. The asset audit checked 7,866 assets and found all 58
required files. The costume check passed. Gameplay and standalone WER remain
pending.

The prior P3 selection Release x86 build of `WYD.exe` had SHA-256
`ED215137693AB7CA9AE9F014F3639022F3FCE0B033DE6A854465EF398BC1CC44`.
The executable uses the verified reporter. The prior executable is backed up
in `build/temporary/client-build/p3-selection-scenes/WYD.exe.before`.
ArchitectureTests passed 3,202,889 checks. The render and field WARP gates
passed. The asset audit found all 58 required files. The build used the
solution directly. Gameplay and standalone WER remain pending.

The prior P3 material and grid Release x86 build was installed in
`SOURCE/CLIENT/client748/`. `WYD.exe` matches SHA-256
`8F9AD7F2B57A5856D7D07B11AADD481CC5BD77E65C7A4DCAD425777BD2F26924`.
The build uses the verified reporter. The backup of the prior executable is
`build/temporary/client-build/p3-material-grid/WYD.exe.before`.
ArchitectureTests passed 3,202,892 checks. The grid and refinement probe
reproduced both allocation leaks and 3,960 color mismatches. The corrected
probe passed including all 10,752 refinement combinations. The render, field,
and production WARP gates passed. The asset audit found all 58 required files.
Gameplay and standalone WER remain pending.

The prior DX11 startup and render state Release x86 build was installed in
`SOURCE/CLIENT/client748/WYD.exe`. Its SHA-256 is
`13ACFA91458BEF125C25296ADA78B2E5310F1C66BDB172EDBD106C501CC200BB`.
The rollback copy is in `build/temporary/client-build/p3-dx11-legacy/WYD.exe.before`.
The x86 check and DLL import comparison passed. The build passed 3,202,892
architecture checks and three WARP gates. The asset audit found all 58
required files. Gameplay and standalone WER remain pending.
[Validation record](../../DOCS/bug-register.md#dx11-startup-and-render-state-validation)

The character and window startup Release x86 build is installed in
`SOURCE/CLIENT/client748/WYD.exe`. Its SHA-256 is
`42B60554ADF45556D82B65FA3EB94F3BEAA1ABC0AFC0B68B34FF0EEDAEF77B8A`.
The rollback copy is in `build/temporary/client-build/p3-scene-startup/WYD.exe.before`.
The resource probe verified 53 unchanged game accelerators and both neutral
cursors. The architecture, socket, WARP, Go wire, and asset checks passed.
Gameplay and standalone WER remain pending.
[Validation record](../../DOCS/bug-register.md#character-and-window-startup-validation)

The field-control lot superseded the startup build on 2026-12-10. Release x86,
3,202,890 architecture checks, 295 socket tests, and all three WARP gates
passed. The local executable keeps the previous DLL imports. Its SHA-256 is
`8539A4D7B80F84A0F8082C7E1C5D7125F429024D1FD971BE03DF33E4E35030FC`.
The rollback copy is in `build/temporary/client-build/p3-field-control/WYD.exe.before`.
[Validation record](../../DOCS/bug-register.md#field-controls-and-chat-validation)

The actor and diagnostics lot superseded the field-control build. Release x86,
3,202,893 architecture checks, 295 socket checks, three WARP gates, and the
asset and costume checks passed. Its installed SHA-256 is
`5D0C30B0255A6F0ECB2EA5B785994C95E718DAEC80AC060CE8DC1E3D3A486A7B`.
The rollback copy is in `build/temporary/client-build/p3-actor-diagnostics/WYD.exe.before`.
[Validation record](../../DOCS/bug-register.md#actor-and-diagnostics-validation)

The P3 validation build preceded the field scene follow-up.
Release x86, 3,202,896 architecture checks, 295 receive checks, three WARP
gates, and six focused Go tests passed. Its installed SHA-256 is
`E23F2BBDB837CAD162AA63D47DA43E3738B46824D926A19B00268D4385B72705`.
The rollback copy is in `build/temporary/client-build/p3-audit-close/WYD.exe.before`.
The Direct3D 11 render and field scene suites also passed on Intel Iris Xe
at feature level 11_0. Both local Windows policies disable WER.
[Validation record](../../DOCS/bug-register.md#final-p3-audit-validation)

The field scene follow-up preceded the Direct3D cleanup build.
Release x86, 3,202,896 architecture checks, 295 receive checks, three WARP
gates, 58 required assets, and two TOTO Go tests passed. Its installed
SHA-256 is `74B2E10504811363F9A3FDBC5EAAB4D304E01D937A509D088C793B03FD6A39EC`.
The rollback copy is in `build/temporary/client-build/audit-field-state/WYD.exe.before`.
[Field scene evidence](../../DOCS/bug-register.md#b0208-unread-field-scene-state)

The Direct3D cleanup build is installed as `SOURCE/CLIENT/client748/WYD.exe`.
Release x86, 3,202,826 architecture checks, 1,597 mesh files, 295 receive
checks, and three WARP gates passed. Its SHA-256 is
`C46CCDE4FBCECA50EE5EF531186BA212D8AFFFC94609E12BC0263981966ECD6C`.
The rollback copy is in `build/temporary/client-build/audit-retired-dx9/WYD.exe.before`.
[Direct3D validation](../../DOCS/bug-register.md#retired-direct3d-9-test-adapters)

The NVIDIA crop test passed on a physical RTX 3050 Laptop GPU. The former
crop differed at 32,404 pixels. The corrected crop matched all 49,152 pixels.
The in-game UI recheck remains pending in the graphics startup batch.
[Physical crop record](../../DOCS/bug-register.md#b1114-ui-crop-endpoints-lose-texture-precision-on-nvidia)

The installed client also includes the
[terrain and monster wake follow-up](../../DOCS/bug-register.md#distant-field-terrain-and-monster-wake-range-2026-12-09).
The server candidate `build/temporary/mount-teleport/wyd-server.exe` includes
this update and follower publication for teleports, Illusion, and Player
Challenge. Its SHA-256 is
`E81CDA8A39710A7D1A8F6FBC588034EB908F7BF5515C84C85585C3C3093C37D4`.
The prior candidate `build/temporary/mount-teleport/wyd-server-follower-warp.exe`
also carried the hatchling during the Bless Revival warp. Its SHA-256 is
`36C4D550824BFDB1710F0832F4578CB15E7EDD9A99A24798838C309FF70C960A`.
The prior `build/temporary/mount-teleport/wyd-server-group-warp.exe`
sends every group member's warp before publishing the followers.
Its SHA-256 is `2B6719957742CD395D7557841D827182B4EEA2EB013DD62828FBF263BFA58953`.
The prior `build/temporary/mount-teleport/wyd-server-mount-warp.exe` also
places the hatchling beside the caster after the Explosion Bash warp.
Its SHA-256 is `6E05B29A76B69F976974EEED66B4C7BB58D7BCEF97779B9F734296EDA4E4D2B2`.
The prior `build/temporary/mount-teleport/wyd-server-mount-group-exit.exe`
includes the instance-expiry, Cube, Big Cube, and OX fixes.
Its SHA-256 is `F2C04A046600533D444AE39D098F7FB54B1890F152830AED67C3B775B9F88DC5`.
The four regressions reproduced the failure. The new checks cover follower
identity, HP, visibility, rejection, retry, and indeterminate settlement.
The full Go suite, three focused race runs, `go vet`, and the server build passed.
Five focused PostgreSQL 16 tests passed on a disposable local database.
The mounted rider, Gravedigger followers, group exit, private-room hatchling,
and city recall regressions passed again on 2026-12-10.
The prior `build/temporary/mount-teleport/wyd-server-mount-arrival.exe`
includes the Divine Fury correction and prioritizes followers ahead of mobs,
shops, and ground items after each warp. Its SHA-256 is
`7260CB00E2CCE06CCD0EF518C17A44038C131B6376400C305CB5BD2DDDF172EB`.
The full Go suite, focused race checks, PostgreSQL checks, and build passed.
The prior `build/temporary/mount-teleport/wyd-server-mount-peer-arrival.exe`
prioritizes followers during individual arrival. Its SHA-256 is
`3C7000AD874771768C18513AA26EE92383AB2A5DC94FEE3BFD65B8F426D918AC`.
It delivers the followers before loading other players on the rider's client.
Observers receive the rider warp before the followers. The full Go suite,
three focused race runs, six isolated PostgreSQL tests, `go vet`, and the
server build passed.
The prior `build/temporary/mount-teleport/wyd-server-mount-group-peer-arrival.exe`
prioritizes followers before new group peers. Its SHA-256 is
`6FBC084A78057FD6BD452A18FBED18240527BE9E6C3E17145AC088C74359A766`.
Use `build/temporary/mount-teleport/wyd-server-mount-follower-retry.exe`
for acceptance. It keeps the priority for owned followers when the scene
queue fills during a warp. Its SHA-256 is
`B6D467180887DBE2F47704A61C3C1B320638AACE6BE7A9340B61DBD0832FAF27`.
Local ports 8281 and 8282 still serve the earlier visual QA executable.
The 2026-12-10 recheck confirmed both listeners. Nine focused tests passed,
including the mounted rider snapshot and Gravedigger arrival. The rebuilt
server matched the candidate SHA-256.
The Gravedigger regression now covers critical write acknowledgement and
rejection for an adult mount and a hatchling. It checks the ticket, mount
equipment, follower identity and HP, and destination packet order for the
owner and observer. The adult mount arrives in the rider snapshot. This test
change uses the same server candidate.
Local runtime activation and in-game acceptance are pending.
[Gravedigger entry evidence](../../DOCS/bug-register.md#followers-after-the-gravedigger-teleport-2026-12-09)
[Scene retry evidence](../../DOCS/bug-register.md#owned-followers-during-teleport-scene-retry-2026-12-10)
[Group arrival evidence](../../DOCS/bug-register.md#hatchlings-during-crowded-group-arrival-2026-12-10)
[Player crowd evidence](../../DOCS/bug-register.md#hatchling-arrival-among-players-2026-12-10)
[Crowded arrival evidence](../../DOCS/bug-register.md#mounts-on-crowded-teleport-arrival-2026-12-10)
[Follower contract](../../DOCS/server/operations.md#followers-during-teleport)
[Group exit evidence](../../DOCS/bug-register.md#mounts-during-group-exits-2026-12-09)
[Bless Revival regression](../../DOCS/bug-register.md#hatchling-during-the-bless-revival-warp-2026-12-09)
[Group warp regression](../../DOCS/bug-register.md#hatchling-visibility-during-group-teleports-2026-12-09)
[Explosion Bash regression](../../DOCS/bug-register.md#hatchling-during-the-explosion-bash-warp-2026-12-09)

The ignored `build/temporary/audit-visual-20261209/` directory holds the
launcher shortcut, test account credentials, logs, and backup. Use `QaLider`
and `QaMembro` together in channel 1. Use `QaReserva` to repeat promotion.
All three start in Armia with a Necklace, potion stacks, and the `VisualQA`
guild. The server store verified each password hash and character snapshot.

`Abrir-teste-visual.cmd` installs the verified loopback list when opened.
The list selects ports 8281 and 8282. The shortcut stops if a different
local override exists. The preflight verified the installed executable,
the two listeners, and the staged list. An isolated test also covered
repeated setup, a conflicting override, and a missing list. The live
runtime has no local override until the shortcut installs it. Move
`serverlist.local.bin` out of the client runtime before returning to the VPS.

| Check | Action | Expected result |
| --- | --- | --- |
| Experience notices | Send `exp` twice without the slash, a few seconds apart. | The chat shows OFF and ON in turn. The editor clears after each command. |
| Necklace and Carry | Move Mystic Amulet from the Necklace slot to Carry and back. Close the character and inventory windows, then relog. | The same item appears once in the correct slot. Later equipment grids or bag pages remain absent. |
| Item quantity | Shift-click the 20 Healing Potions in Carry. Cancel once. Reopen and split 5. | The caption and quantity field appear. Cancel preserves 20. Confirm produces 15 and 5. |
| Merchant sale | Open Arkanaun at (2087, 2113). Sell one spare item and buy one item. | The sale updates Gold and removes one item. Purchase fills Carry. No sale password prompt appears. |
| Field panel controls | Open Inventory, Character, and Skills. Close each with X and Escape. Toggle Combat Control, Quest Log, and AutoTrade. | Each button opens its panel once. Closing resets the selected button. Inventory close also closes Cargo and Shop. |
| Drop and pickup | Pick up the spare recall scroll in Carry. Left-click an open tile while Carry stays visible, then collect the scroll. | The ground item disappears on pickup. Exactly one scroll returns to Carry. |
| Player trade | Ctrl-right-click the second character and open Trade. Offer an item. Cancel, then repeat and confirm on both clients. | Cancel clears the red tint and preserves both inventories. Confirm transfers the item once. |
| Guild promotion | As `QaLider`, Ctrl-right-click `QaMembro`. Open Guild and select a sub-leader slot. Cancel once, reopen, enter `QaMembro`, and confirm. | The editor opens and accepts input. Cancel leaves the rank unchanged. Confirm promotes the named member. |
| Local channels | Return to selection and enter channel 2 after completing the shared tests in channel 1. | Channel 2 opens independently. Committed equipment, inventory, and rank persist. |
| Air-travel landing | Choose a destination at Air Station. Watch the last descent and move the character after arrival. | The rider stops at terrain height, restores normal ground motion, and arrives at the server-confirmed position. |
| Skill movement | Try an area skill while walking and running. Stop, then repeat the same action. | Movement sends no skill request. The cast works from a stop when the usual requirements are met. |
| City-war secondary player | During a city battle with PK off, use Double Swing with two registered enemies in line. | Both eligible targets can take damage. A party member or safe-cell target remains excluded. |
| Castle and Noatum | Check targeting with PK on and off. Observe a Noatum phase change. | Normal and enemy-guild targeting follow the active rules. The phase still updates in the client. |
| Ship animation | Enter a field with a ship. Leave and return to the same field. | The visible ship resumes its animation when its skin loads. |
| Ground item labels | Inspect an ordinary dropped item, a guild item, and a Coin bundle above 255. | The names and guild colors display correctly. The Coin label shows the full amount. |
| Static fade and ambient restoration | Rotate the camera around flagged scenery and unflagged scenery in a native fade sector. Observe fish and butterflies after graphics recovery. | The scenery fades and presents the expected faces. Fish and butterflies retain scale and animation speed. |
| Ambient draw state and world effects | Walk through leaf fade with nearby transparent surfaces. Observe fish, butterfly variants, and a ship. Inspect a colored projectile, cannon fire, and refined and dyed items. | The draw order preserves each effect's normal transparency, blend, and depth. The ground items retain their glow and dye colors. |
| Ground item and gate geometry | Inspect the glow of items 4026–4029 and the placement of items 3447–3448. Hover gates with meshes 1749 and 2784. | The items retain their native glow or placement. Mesh 1749 clears hover. Mesh 2784 uses its normal hover offset. |
| Mounts and BM summons | Enter and leave the Gravedigger quest with a BM summon and hatchling. Recall to town. Repeat while riding. Teleport two group members with a hatchling. | The rider's mount arrives with the rider. The summon and hatchling appear beside their owner on arrival. Check both views after the group teleport and removal from the old area. |
| Mounts in special warps | Use Illusion with a hatchling. Enter and finish a Player Challenge with a hatchling. | The hatchling appears next to the rider on each arrival. The arena hides it from public viewers. |
| Mounts in Bless Revival | Revive a party member with a hatchling using Bless Revival. | Both clients show the hatchling beside its owner after the warp. |
| Mounts in Explosion Bash | Use Explosion Bash against a monster and an eligible player with a hatchling equipped. Repeat while riding. | The hatchling appears next to the caster on arrival. The ridden mount moves with the caster. Check both views. |
| Mounts in Divine Fury | As a TransKnight, use Divine Fury on an eligible player with a hatchling. Repeat with the target riding an adult mount. | The target's hatchling arrives beside its owner. A ridden mount arrives with the target. Check both clients. |
| Mounts on group exit | Use two clients with hatchlings. Let the same instance expire or answer the same Cube, Big Cube, or OX question incorrectly. | Watch each client's arrival. Both hatchlings appear in the destination beside their owners. |
| Costumes and mounted animation | Wear an imported costume that selects a different skeleton. Attack and die while mounted. Repeat after graphics recovery if available. | The costume and eligible cape keep their appearance. The death animation reaches the corpse pose and opens one respawn prompt. |
| Carnival Mount and Hunter effects | Use a replay for legacy selectors 41 and 44. Cast Hunter avatar variant 1 on foot and mounted. Trigger heal events 27 and 29. | Selector 41 shows the base horse and glow. Selector 44 keeps its fourth mesh. The two Hunter effects start at their own heights. Both heal events use the same effect. |
| Dilpunch with score updates | Apply and expire the jewel effect while receiving compact score updates. Repeat the same skill input in both states. | Full owner affect updates control the jewel behavior. Compact Berserk updates still show the Speed Up effect. |
| Owner and target HP | Take a hit on foot and while mounted. Target a mob with expanded HP, damage it until death, and move the cursor away. | Both owner HP bars follow the displayed value. The mob's overhead and target bars agree. The labels clear once the actor is hidden. |
| Movement intervals | Walk and run on foot and while mounted. Compare the character preview, avatar dust, and footprints. | Ordinary speeds keep their cadence. Effects continue without a stopped or excessively fast animation. |
| Ground route ownership and Gold | Hold a ground click while changing maps. Relog and move on foot and mounted. Buy or sell an item. Replay `0x3AF` in a separate fixture. | The old route clears on transition. The local actor uses its score speed. Gold updates once and refreshes the field panel. |
| Avatar and optional effects | Trigger the BeastMaster's third avatar variant on foot and mounted. Toggle buff effects with Soul, a familiar, and Protector active. Repeat after graphics recovery when available. | The six afterimages play, and the avatar finish effect follows its usual delay. Visible effects hide and return with their controls. |
| Rider cape and Fire Tiger | Ride a mount that uses skin 20. Repeat with Fire Tiger. Dismount and repeat after graphics recovery when available. | The cape sits on the rider. Fire Tiger shows its flames while mounted. Flames clear on dismount. |
| Inventory slot and actor labels | Replace and clear items on different inventory pages. Observe a guild badge before, during, and after a personal shop session. Check an allied summon. | The affected cells and quantities agree with the snapshot. The guild badge returns when the shop closes. The summon shows its green border. |
| Actor packets, whispers, and hover | Compare portal and Illusion arrivals on owner and observer clients. Send long whispers from a visible character. Hover over a character preview, leave it, then return. | Valid arrivals preserve movement and effects. Whisper rows keep the complete text. The selection cue plays on each entry when idle. |
| Actor labels and overhead chat | Compare common and animated actors with names enabled and disabled. Observe a personal shop, a boss, and a concealed actor with active overhead chat. Send short and long messages in EN and PT. | HP and MP stay separate. Names follow the toggle. The shop sign stays visible. The concealed actor shows neither name nor chat bubble. Chat text and timing stay consistent. |
| Physical pursuit | Click a target outside attack range. Repeat with C.C., then hold Shift or enable fixed mode. Check a wall between player and target. | Pursuit reaches attack range using a valid route. Shift, fixed mode, and blocked terrain still restrict movement. |

The owner approved the other checks performed in this session. The log
confirms equipment changes, stack splits, trade cancel and settlement, and
promotion to rank 6. The screenshot confirms both EXP notices. Record the
channel 2 result separately when observed.

### Recheck the three reported issues

Run these cases on the corrected local build. Use `QaReserva` or another
eligible member for a new promotion.

| Check | Action | Pass condition |
| --- | --- | --- |
| Drop and pickup | Drop one spare scroll and hold the left button until the ground item appears. Release, then click again. Repeat with plain right-click pickup. | The scroll stays on the ground during hold and release. A separate click returns exactly one scroll to Carry. |
| Warehouse | Click the Armia warehouse NPC from beyond eight tiles. Approach, click again, deposit and withdraw one spare item. While the warehouse is open, walk away. | The distant click shows the approach notice without a panel flash. Cargo opens nearby, transfers the item once, and closes when the player leaves range. |
| Guild rank caption | Open the Guild invite menu as `QaLider`. Inspect the three promotion buttons in PT and EN. Open one prompt, cancel, then repeat and confirm with an eligible member. | The three buttons read **Sublíder** in PT and **Sub-leader** in EN. Cancel preserves the rank. Confirmation promotes the intended member. |

[Log evidence and correction record](../../DOCS/bug-register.md#local-visual-audit-follow-up-2026-12-09)

The corrected Release x86 build compiled at
`build/temporary/client-build/TMProject748/Release/WYD.exe`. Its SHA-256 is
`7F406923CFCACFEAC045AA1839B50F687974C6BFA58C2B7C0422C36B09F06EE6`.
Installation first waited for the three open clients. The next lot
verified the install and then installed the artisan and channel panel
corrections as SHA-256
`17A1922B3C882E0E4A1C034CE386EB41CE016CEDF31E0D786C7CFFCB7C3376E9`.
Use the [current local client](#local-visual-session), the local server, and
the same accounts for the recheck. Use the follower server candidate for
the separate teleport tests after local activation.

The layout check originally flagged the ignored loopback override.
It now allows that exact filename. Layout and local links passed.

### Remaining visual acceptance

Use the same local build for each batch. Keep acceptance pending until
someone observes the expected result. Run each flow once in the default
layout. Repeat affected captions and clipped controls in the other locale
and at a second window size.

| Batch | Related audit work | Action and pass condition | Setup |
| --- | --- | --- | --- |
| 1. Startup and session | B01, B06#04–06, B06#15–17, login, field exit, channel handoff | Confirm both login logos and background camera motion. Check IME input on login and character naming. Open the first field and check textures and the skill panel. Enter channel 1, return to selection, and enter channel 2. Check saved slots and rank, target and ground item selection, notices, and clean exit. Drag and close the character detail panel. | Existing accounts and distributed assets. Use a separate fixture for timeout or missing startup data. |
| 1a. Character preview | B01#11, B01#16 | Select an equipped character and open character creation. Check the existing character's costume and familiar. Hover each class sample and verify selection and statistics. | Character with distinct costume and familiar items. |
| 2. Travel and movement | B04a, B07a, B08, camera, actor and scene lifecycle | Walk a route around terrain. Change direction near the last waypoint. Open the portal list with Skill open. Travel and return. Verify facing, foot height, input, and actor removal. Open one timed instance and verify its countdown. | Existing accounts and an eligible instance character. Use a second client to observe arrival and departure. |
| 3. Mount and attachments | B08, B09, B13 | Mount, walk, stop, dismount, and reenter while another player watches. Verify cadence, rider and cape placement, and ownership of mount HUD changes where those controls are present. | Character with an eligible mount and cape, plus an observer. |
| 3a. Refinement and material | B05#10, B08#13, B17#15 | Compare ordinary and dyed +10 equipment in selection, Carry, the field, and on the ground. Check mounted buff tints. Move a Carry item to Cargo, stage a trade and composition item, and replace a skill shortcut. | Eligible equipment, mount, buff, and two local characters. |
| 4. Combat and skill effects | B02, B07a, B08, B09, B15, B16 | Compare melee hits against two monsters. Cast Meteor Storm, Double Swing, and an owner-following effect where available. Verify impact timing, motion, light, and retirement. Check cooldown overlays, one party cast, death, revival, and target release. | Local combat characters with the affected skills. Capture a short clip if timing is uncertain. |
| 5. Terrain, camera, and rendering | B12–B15, minimap | Rotate and zoom across sector boundaries, water, vegetation, and a fog transition. Compare minimap direction and visible landmarks. Check night layers and weather in a map where each effect is active. | Physical GPU. Use maps with the affected assets and configured weather. |
| 6. HUD, tooltips, and prompts | B02, B06, B11, B17, B18 | Inspect item tooltips and capsule progress. Use hotkeys, chat scrolling, a quantity editor, and a modal. In trade, repeat confirmation within two seconds, then retry after two seconds. Verify text, focus, click ownership, and the confirm delay. | Existing accounts plus a quest capsule for that check. |
| 7. NPC, mix, and party | B03, B04b, B17, B18 | Repeat near and far interactions with a shop, skill master, and quest NPC. Verify Shany leaves the mix panel closed. Load a supported mix description, recover ingredients, and complete a valid mix. Form a party and remove one member. | Existing accounts for NPC and party. Use spare eligible ingredients for mix. |
| 8. Consumables and automatic actions | B04b, B17 | Trigger eligible HP and MP potions and mount feed, then repeat without an eligible item. Verify the displayed counts, score, and mount state follow completed actions. | Prepared potion and mount feed stacks. |
| 9. Guild declaration | B02#03 | Open the guild submenu as a leader facing another guild. Verify the declaration prompt, cancel it, then confirm with a disposable pair. Repeat as a member and against a guildless target. Recheck the invitation buttons. | Two disposable local guilds for confirmation. Use existing accounts for the invitation recheck. |
| 10. Party skills and whisper | B02#09–10 | Cast a supported skill from the party list. Repeat with a blocked path. Send a short whisper and one near the row limit with long names. Verify the sender echo shows each part once and the receiver gets the complete message. | Two party members and one eligible caster. |
| 11. Affect duration, fireworks, and gold | B02#10 | Hover a short and a long affect. Check the duration. Select the first and last cells in the firework editor. Open the gold prompt in Cargo and trade. Verify its label, focus, and action in each. | Characters with effects, custom fireworks, and gold. |
| 12. C.C., Iron Spear, and EXP | B04a#03, #07–08, B09#03 | Run Magic C.C. with a usable and an empty slot. Compare Iron Spear while standing, moving, and in C.C. Place a party member, a player in a safe cell, and an eligible target behind the primary target in turn. Verify there is no secondary preview on protected players. Repeat with PK off against an announced city-war enemy. Trigger a CP-only update and check that it omits `Exp +0`. | Caster, Huntress with Iron Spear, and players near a PK cell boundary. |
| 13. Magic critical and Kefra effects | B04a#11–15 | Compare critical magic numbers from two caster IDs. Observe Kefra impact and displacement with a local fixture. Check that fallback sparks follow the last actor within their packet and that skill 114 places its ground effects at both resolved targets. | Two casters, Kefra, and a replay fixture for mixed or absent target slots. |
| 14. Actor and ambient blending | B08#05–06, B10#04 | Observe a shadowed character with and without Jewel Glasses. Check body, mount, cape, and gold armor. Inspect transparency near fish and ships. | Two local clients, eligible equipment, and water with ambient actors. |
| 15. Fixed melee, world edges, and summon text | B02#06, B04a#01, B05#03 | In Fixed physical C.C., attack a lone eligible enemy in reach. Verify the character stays put when the target is out of range. Cross a loaded terrain seam near the world edge. Check the prompt name in EN and PT when a summon request is available. | A field character with C.C. and a compatible summon request fixture. The current Go server has no summon request producer. |
| 16. Equipment, trails, and camera shake | B05#04, B06#08–09 | Compare the requirement color with equip eligibility. Observe the trail on both hands through attacks and equipment swaps. Trigger an ordinary shake, then verify the field-entry camera transition. | A fixture for `EF_TRANS=3`, a character with eligible weapons, and a physical GPU. |
| 17. Graphics startup and picking | B01#13–14, B01#17–18, B06#14, B11#04, B11#06, B11#09, B11#11–16, B14#18 | Open server selection and enter the field. Minimize, restore, and resize. Inspect UI crops, minimap, vegetation, and sun flare. Toggle `/fps` and use one configured hotkey. Check both native cursors. Hover a character, gate, and dropped item. Click an open tile and confirm the selected destination. | The repository client and a field character near a gate and ground item. Use NVIDIA for the texture crop recheck. |
| 18. Server selection presentation | B01#04–05 | Open server selection at 1600 pixels, then repeat at 1280. Select a channel and press Escape from login. Check the logo seam and the complete login artwork and captions. | The installed repository client and a configured channel. |
| 19. Refined equipment preview | B01#02 | Compare the same armor and weapons in character selection and in the field. Include ordinary refinement, +10 and higher variants, plain and dyed equipment, and both hands. | The installed repository client and characters with grade-zero and grade-four equipment. |
| 19. Music and sound effects | B11#07 and B11#10 | Switch regions, wait for a track to loop, and switch window focus. Change effects volume and trigger overlapping combat sounds. Verify that rain and snow stay quieter. | The installed repository client, enabled music and effects, and a field character. |
| Chat, captions, and Jackpot | B07a#06, B03#10–13 | Send four quick chat messages, check the fifth is limited, and recall a sent message. Read hold points, the roster leader, and drop bonus. Open Jackpot at two UI scales. Reenter a scene with visible guild marks. | Local client with EN and PT, a party, and a character near the Jackpot and guild mark flows. |

Keep parser failures, missing controls, packet sizes, queue rejection,
timer wrap, resource bounds, and persistence fault cases in automated
checks. Record the build, account, channel, action, result, and supporting
screenshot or log for each manual batch.

## Verification and recovery

1. Record the branch, HEAD and scoped diff before editing. Preserve existing local work. Establish a baseline for the affected test first.
2. Use a focused regression test that fails on the old behavior when practical. Include the successful path and the relevant boundary or failure path.
3. Build incrementally through [Build-Client.ps1](../../SOURCE/CLIENT/Build-Client.ps1) using PowerShell 7. Use -NoDeploy for an isolated build check. When the standalone WER gate is deferred, build the solution directly and run the affected tests. Run the affected WARP gates for rendering changes.
4. For shared wire changes, check both implementations, packet sizes and rejection cases. Expand Go validation for shared integration.
5. If a new failure appears, stop that lot, compare with its baseline, and isolate the smallest change. Revert only the lot's own edits when necessary.
6. Update the [bug register](../../DOCS/bug-register.md) with each correction. Record static verification, automated test results and authorized client acceptance separately. Record exact pending checks and reasons.
7. Install the verified build in the repository client for acceptance. Request authority before launching the game. Record physical GPU results separately from WARP.

## Definition of done

A correction closes when its existing caller exercises the intended behavior, the focused regression passes, the affected target builds, and the bug record links the evidence. Keep unresolved visual acceptance explicit. Track disproved or duplicate findings with their evidence so later batches can skip them.
