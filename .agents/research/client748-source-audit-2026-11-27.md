# Client 7.48 source audit, 2026-11-27

**Complete.** Batches 01 through 34 cover 755 of 755 files and 175,205 of 175,205 lines.
The audit covers source, startup, shutdown, failure handling and both renderer
configurations. The working tree on `main` includes local changes over
`fbdd88b66c7a4a0957bc3acefa39cf24a38cb250`.

## Inventory and coverage method

The local inventory is `SOURCE/CLIENT/build/source-audit-2026-11-27/inventory.csv`.
Its SHA-256 is `e26d6f6f78622262b4f24de53ce027dc4b6d1bbc5012a997cbae893dc3153776`.
The original snapshot is retained as `inventory-intake.csv` in the same directory.
Batch 04 refreshed the pending field graphics test after the leaf regression
changed. The prior inventory remains in `inventory-before-batch04.csv`.
The inventory records each path, scope decision and reason. Source rows include
physical line counts and SHA-256 values for the working-tree bytes. It includes
tracked files and non-ignored local additions. The separate `ignored-paths.txt`
records ignored roots and files present at intake.

| Scope | Files | Lines | Treatment |
| --- | ---: | ---: | --- |
| Client source and build inputs | 635 | 144,489 | Review C++, shared headers, resources with code, build metadata and scripts. |
| Launcher and language extension | 8 | 541 | Review the available first-party launcher source and its build inputs. |
| Tests, test build inputs and probes | 112 | 30,175 | Review the first-party sources, including what they exercise and omit. |
| Bundled Microsoft DirectX SDK | 285 | — | Exclude SDK internals and libraries. Audit application usage and build selection. |
| Assets, configuration and fixtures | 8,518 | — | Exclude data from source-line totals. Inspect relevant formats, records and consumers. |
| Local `client748/WYDdx9.exe` | 1 | — | Exclude the binary from source counts. Trace its build and runtime references. |

Build outputs, restored third-party inputs, installed binaries and local runtime
data are excluded from source coverage. Review how MSBuild obtains and links
the DirectXTex and WebView2 inputs. Follow referenced tools outside `SOURCE/CLIENT/`
and Go packet contracts when needed to explain client behavior. Count coverage
only for the client files in scope. Record any source or dependency that is
unavailable when tracing a boundary.

The [November reconciliation](client748-audit-reconciliation-2026-11-26.md)
routes prior issues. Use it to match findings and reuse evidence for unchanged
contracts. Coverage below records every in-scope path. Read every line of the
named range and follow the relevant definitions and callers. Cross-check each
file hash before reusing coverage. If a file changes, recheck the affected
flows and map the new line ranges.

## New confirmed findings

### CS-001 — P3: Startup reads an uninitialized timer base

**STATICALLY VERIFIED.** The constructor forces `m_bUsingQPF` to zero and leaves
`m_fBaseTime` and `m_fStopTime` unset. On each normal client start,
`NewApp` constructs the timer and calls `StartTimer`. The fallback then reads
both fields in a compound assignment. The undefined read affects both builds.
Current server-time consumers use separate DWORD fields, so the observed code
does not establish gameplay drift or a crash. Initialize the clock fields
before first use. Confirm whether the unused local base and QPF branch can be
removed. Add a construction and first-start check.
[Timer constructor](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TimerManager.cpp#L6)
[First read](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TimerManager.cpp#L41)
[Startup caller](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L443)

### CS-002 — P3: A minimized inactive window can restore background music

**STATICALLY VERIFIED.** For a minimized `WA_INACTIVE` notification, the
activation word is zero and the minimized word is nonzero. The window procedure
compares the full `wParam` to zero. It enters the active branch, restores
background music volume and leaves field music updates enabled. Both builds
share the handler. Compare `LOWORD(wParam)` with `WA_INACTIVE`. Cover activation,
click activation and both inactive combinations in a focused check. The exact
notification sequence for minimize and Alt+Tab remains a runtime check.
[Window handler](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp#L347)
[Field music guard](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneWorld.cpp#L42)
[Microsoft WM_ACTIVATE contract](https://learn.microsoft.com/en-us/windows/win32/inputdev/wm-activate)

### CS-003 — P3: Some native draw paths overwrite the first device-loss result

**STATICALLY VERIFIED.** `MeshTexture` records device removal or reset in
`drawResult_`. The effect-mesh path can then draw with a null base view and
replace that error with the mesh draw result. The water path similarly
continues after an overlay upload failure. With matching sampler state, the
pipeline issues void context calls and returns `S_OK`. The render loop can
continue after the failed upload and can attribute the error to a later call.
The present path can still detect the removed device. Preserve the first
failure and stop the affected draw. Add a focused test for an upload failure
with cached samplers. Physical device-loss behavior remains unverified.
[Texture upload](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L428)
[Effect mesh](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L537)
[Water overlay](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L666)
[Pipeline draw](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L497)

- **Batch 31, additional entry point.** The terrain cache also handles device
  removal and reset as generic texture failures. It returns a null view without
  retaining the failing result. The terrain caller then skips the tile.
  Preserve the device failure for the frame and keep retry throttling for
  ordinary I/O or decode failures. The existing retry test covers temporary
  I/O and bad data. It does not inject device failure.
  [Cache](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TerrainTexture11.h#L13)
  [Upload](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TextureUpload11.cpp#L48)
  [Terrain caller](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L319)
  [Existing test](../../SOURCE/CLIENT/TMProject748/tests/D3D11RenderTests.cpp#L148)

### CS-004 — P3: A DX9 presentation failure can bypass recovery

**STATICALLY VERIFIED, AUTOMATED TESTED.** The DX9 frame helper marks the
device lost only for `D3DERR_DEVICELOST` and `D3DERR_DEVICENOTRESET`.
If the first failure comes from `Present` as `D3DERR_DEVICEREMOVED`,
the helper returns false without setting the lost flag. The next frame skips
the cooperative-level check and the terminal close path. A fake device
confirmed that another frame can begin with no cooperative-level check.
Keep the presentation result and route terminal failures to close or
recreation. Preserve the recoverable reset path. Physical removal was not
tested.
[DX9 frame helper](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/DeviceFrame.h#L8)
[Recovery caller](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp#L432)
[Microsoft Present return values](https://learn.microsoft.com/en-us/windows/win32/api/d3d9/nf-d3d9-idirect3ddevice9-present)

### CS-005 — P2: Concurrent captures can overwrite a screenshot

**STATICALLY VERIFIED, AUTOMATED TESTED.** Both renderers share the
screenshot name selection and JPEG writer. The read-only existence check
does not claim the name. Two clients can choose the same path before
either opens it for writing. A controlled interleaving used the WIC
writer twice on the selected path. Both calls succeeded and the second
replaced the first image. Failure cleanup also deletes the selected path
without an ownership check. Claim names exclusively or publish a unique
temporary file with a non-replacing rename. Restrict cleanup to owned files.
[Name selection (D3DDevice.cpp:975)](../../references/client748/dx9-retired/runtime-branches.zip)
[Write and cleanup](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/ScreenshotJpeg.cpp#L19)

### CS-006 — P3: Windowed clients can leave the desktop gamma changed

**STATICALLY VERIFIED, AUTOMATED TESTED.** The saved ramp belongs to one
process. Two clients can capture different starting ramps when both set
non-neutral brightness. If the first client closes first, it restores the
original ramp. The second client then restores the first client's ramp.
The probe used two saved-ramp objects and one fake desktop. Closing both
clients left the ramp at 60 instead of the original 50. Use per-window
brightness to keep independent clients from changing the same display.
Verify the affected driver path separately. This extends A19-05.
[Windowed ramp capture](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDeviceState.cpp#L74)
[Ramp restore](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDeviceState.cpp#L92)
[November reconciliation](client748-audit-reconciliation-2026-11-26.md#item-by-item-record)
[Microsoft gamma ramp contract](https://learn.microsoft.com/en-us/windows/win32/api/wingdi/nf-wingdi-setdevicegammaramp)

### CS-007 — P3: Scene retirement downcasts a non-actor node

**STATICALLY VERIFIED.** Scene retirement passes a `TMScene` to
`ObjectManager::DeleteObject`. General node deletion casts it to the sibling
type `TMObject` before clearing actor owners in the current scene.
Owner cleanup currently compares the resulting pointer. The review
establishes an invalid downcast during a normal scene change.
Limit that cleanup to actor nodes, or pass a base identity for comparisons.
Keep null-owner handling separate because it clears every matching attachment.
Test retirement and legitimate actor cleanup. No crash was reproduced.
[Retired scene deletion](../../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L870)
[Owner cleanup](../../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L892)
[Attachment traversal](../../SOURCE/CLIENT/TMProject748/internal/core/TreeAttachment.h#L22)

### CS-008 — P3: Channel transfer rejects a valid reply near timer wrap

**STATICALLY VERIFIED.** The field starts a transfer timer and stores a
received ticket for the socket-close callback. The callback compares
the 32-bit absolute deadline with the current time. At start
`0xfffffff0` and current time `0xfffffff2`, the deadline wraps to
`0x3a88`. The check rejects the ticket after two milliseconds and
returns to server selection. Compare unsigned elapsed time with the
15-second limit. Keep an explicit pending state so tick zero is valid.
Cover the boundary and clear the ticket after use. No live transfer at
rollover was attempted.
[Transfer timer](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L4449)
[Pending ticket](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSessionPackets.cpp#L101)
[Deadline check](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp#L450)

### CS-009 — P2: Failed startup can skip desktop brightness restoration

**STATICALLY VERIFIED.** The renderer can set windowed desktop gamma before
input, IME and WinSock initialize. If one of those steps fails, the entry
point returns before the message loop. It never destroys the app or calls
`Finalize`, which normally destroys the renderer and restores the saved
ramp. This also skips resource cleanup for both builds. The display impact
requires non-neutral brightness and a driver that accepts the ramp change.
Unify startup failure and normal teardown. Restore state while the window
handle is valid. Inject a post-render initialization failure and check that
it restores the ramp once. Real desktop state was not changed for this audit.
[Late startup failures](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L430)
[Entry point](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L844)
[Ramp changes](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDeviceState.cpp#L72)
[Ramp restoration](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp#L359)

### CS-010 — P3: Muting effects changes the background music selection

**STATICALLY VERIFIED, AUTOMATED TESTED.** Config loads separate
`SOUND` and `MUSIC` values. Startup reads `Music.txt` only when
effects are enabled. Music can still play with effects off, but it uses
the compiled paths. The shipped row for track 7 points to
`dungeon01.mp3`. The compiled path points to `dungeon02.mp3`.
The probe used the real parser and confirmed that both tracks exist.
Load the music list when music is enabled. Test stock track selection
with effects muted and enabled. Playback was not compared in-game.
[Startup branches](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L399)
[Music paths](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp#L29)
[Shipped music list](../../SOURCE/CLIENT/client748/Music.txt#L8)
[Track selection](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneWorld.cpp#L55)

### CS-011 — P3: A failed music transition can leave a zone silent

**STATICALLY VERIFIED.** `PlayMusic` records the new track before it stops
the old graph and opens the next file. The method ignores the open result.
`PlaySoundA` also ignores the result of starting playback. A failed open
or decoder error leaves the old graph stopped. The field compares the wanted
track with the recorded index every frame and skips the failed track while
the zone still selects it. Return the graph result. Record success after
playback starts and bound retry frequency. Test one failed open and a
successful retry while the player stays in the same zone.
[Track state and switch](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp#L332)
[Graph open and start](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp#L273)
[Zone music dispatch](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneWorld.cpp#L79)

### CS-012 — P3: Preloading a neighbor can change the current field's weather

**STATICALLY VERIFIED, AUTOMATED TESTED.** A successfully loaded neighbor
publishes its dungeon class through `SetPos`. Cache hits publish the
same value. The current ground still points to the original field until
the player crosses the border. The next weather update combines the
player's original coordinates with the neighbor's class. The probe confirmed
that shipped field (7, 11) can attach (8, 11). The neighbor changes the class
from 0 to 3, so the weather resolver changes snow to rain one field early.
Use the active field class when resolving local weather and keep temporary
terrain state local to the load. Check prefetch, cache reuse and actual
crossing. The probe did not drive the game across the boundary.
[Neighbor load](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneGround.cpp#L113)
[Load class](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGround.cpp#L112)
[Current ground switch](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp#L1039)
[Weather class input](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneWorld.cpp#L439)

### CS-013 — P3: Camera interpolation skips exact keyframes

**STATICALLY VERIFIED, AUTOMATED TESTED.** The active character-selection
camera excludes both ends of every interval. The final-pose branch also
excludes equality. If a frame lands exactly on a keyframe, the pose keeps
its prior values. The predicate probe used the shipped selection path.
It chose a pose at ticks 1299 and 1301 and skipped tick 1300. Assign each
keyframe to one interval and apply the final pose at equality. Reject
zero-length intervals before division. Timing and visual impact in-game
remain unverified.
[Camera activation](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp#L573)
[Interpolation bounds](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp#L1131)
[Final pose](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp#L1179)

### CS-014 — P2: Enter can submit a character outside the creation button gate

**STATICALLY VERIFIED.** The button blocks mouse submission while disabled.
Enter calls the same handler directly when the nickname edit has focus.
The handler checks the name and class but skips the enabled state and
the creation mode. The return path hides the panel without clearing focus
or the sampled class target. Enter can submit twice while a request is
pending or submit after leaving creation with a valid name still in the edit.
The server rejects an occupied slot or duplicate name. A first valid
request can still create a character. Apply one submission guard to both
input paths. Clear creation focus and intent when leaving the mode.
Check duplicate presses, cancellation, local send failure and server rejection.
[Keyboard submission](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharSceneInput.cpp#L397)
[Creation handler](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharSceneInput.cpp#L92)
[Panel exit](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp#L551)
[Mouse submission](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SButton.cpp#L136)
[Server admission](../../SOURCE/SERVER/internal/game/handlers.go#L427)

### CS-015 — P3: Selection preflight omits required text controls and types

**STATICALLY VERIFIED.** RC preflight checks records and parent links.
The selection gate then checks only the presence of a short ID list.
The character-details handler accesses 18 text bindings outside that list
without checking the pointers. A layout missing one of those controls can
load successfully and fail when the user selects a character. Controls of
the wrong type also pass the presence test. The shipped layout has all
18 controls as text. Bind all required IDs with type checks at scene
initialization. Keep optional controls separate. Extend the stock-resource
test to cover the complete binding contract.
[Selection gate](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp#L82)
[Required IDs](../../SOURCE/CLIENT/TMProject748/internal/application/SceneSafetyPolicy.h#L290)
[Stat bindings](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharSceneInput.cpp#L699)
[Mastery captions](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharSceneInput.cpp#L849)
[Existing test scope](../../SOURCE/CLIENT/TMProject748/tests/FieldSceneSafetyTests.cpp#L176)

### CS-016 — P3: Command help drops four shipped rows in EN and PT

**STATICALLY VERIFIED, AUTOMATED TESTED.** The command help requests rows
0 through 255 and sets capacity to 256. The loader breaks after inserting
row 101. The probe used the production line parser and the stock base,
EN and PT resources. Each has 105 valid rows, so each loses four.
Let the caller set the insertion limit. Retain the requested file range
and the list capacity. Verify the last row in each shipped locale and
keep the short ranges used by the portal and store views.
[Help call](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L783)
[Loader limit](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneResources.cpp#L840)

### CS-017 — P3: A failed character scene leaves its terrain unowned

**STATICALLY VERIFIED.** The scene allocates terrain before it can load
the map or object records. It attaches the terrain only after both loads
succeed. A failed load destroys the scene and posts a close event. The
tree frees linked children and the field cache frees its own entries.
Neither owns the selection terrain on this path. The process exit bounds
the leak. Give the load a local owner until it attaches the terrain.
Cover failure of both loads.
[Terrain allocation and attachment](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp#L105)
[Object load failure](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp#L381)
[Failed scene disposal](../../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L820)
[Tree ownership](../../SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp#L28)

**Batch 32, additional entry point.** Server selection allocates its terrain
before loading the map. It attaches it only after the object list loads.
Either failure leaves that terrain outside the scene tree. The object list
has its own tree attachment in the object-load failure branch.
[Server selection](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L291)

### CS-018 — P2: A terrain miss can reuse an earlier move target

**STATICALLY VERIFIED.** All terrain blocks share one static hit position.
When the mask test misses, a high camera angle or Auto Run skips the
fallback scan and returns that position. If the prior hit is near the
current player's height, scene selection accepts it before it can inspect
another block. Field input uses that hit to set the move target and place
the click marker. The effect can cross regions or scenes. Return a fresh
miss from each block and select only hits from the current ray.
Cover a valid hit followed by a miss and a neighbor hit during Auto Run.
[Shared result](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundQueries.cpp#L11)
[Miss path](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundQueries.cpp#L223)
[Neighbor selection](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneGround.cpp#L296)
[Move target](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L138)

### CS-019 — P3: Floating props sample a different wave from the water mesh

**STATICALLY VERIFIED.** Open water spaces its mesh vertices two units
apart. The query uses a different spatial frequency, twice the amplitude
and an integer rectangle origin. Both backends share these formulas.
Floating scenery and its effects therefore move against a different
surface. Sample the same surface as the mesh, with the same origin and
interpolation. Keep the flat immersion check separate.
**AUTOMATED TESTED.** The isolated calculation uses the stock Azran
14 × 14 sea at (2459.5, 1692.5). At X = 2447.5 and phase zero, the mesh
offset is −0.050 and the query returns −0.171. Visual impact in game is pending.
[Vertex spacing](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMSea.cpp#L190)
[Query](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMSea.cpp#L322)
[Mesh height](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMSea.cpp#L392)
[Float consumer](../../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMFloat.cpp#L106)

### CS-020 — P3: Field point lights overwrite one slot and keep stale values

**STATICALLY VERIFIED.** A scene resets the slot counter to two. Object
loading advances the counter only during character selection. In the field,
each visible light writes the same slot, so traversal order determines which
light survives. A culled light leaves its previous value in that slot.
Destroying any light from an evicted block clears the shared slot.
DX9 uses device slot two. DX11 publishes into the first CPU array entry.
Select and publish visible lights per frame within the renderer's capacity.
Clear unused entries and remove slot mutations from individual destructors.
**AUTOMATED TESTED.** The asset probe found multiple lights in nine of 119
accepted field files. `Field0816.dat` has two about eight units apart.
Brightness and transition behavior in those fields are pending.
[Scene counter](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp#L184)
[Slot allocation](../../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp#L730)
[Light release and update](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMLight.cpp#L39)
[Native lighting input](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L79)

### CS-021 — P3: Floating scenery downcasts the server menu to a field scene

**STATICALLY VERIFIED.** The server menu loads `Field1616.dat` by default.
Its object loader creates float nodes for types 3 and 5. On update these
nodes downcast the current scene to `TMFieldScene` even though the object
is a `TMSelectServerScene`. This is undefined behavior on a normal startup
path. The methods this path invokes belong to `TMScene`. Call through the
base scene and check the menu and field paths.
**AUTOMATED TESTED.** The asset probe found 47 matching float records in
`Field1616.dat`. It did not run the scene.
[Default scene map](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L278)
[Float construction](../../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp#L363)
[Downcast](../../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMFloat.cpp#L99)

### CS-022 — P3: A failed DX9 sea load still registers the water area

**STATICALLY VERIFIED.** Failure to create or lock a valid sea grid
releases the mesh and returns failure. The container ignores that result,
builds the water rectangle, and publishes the node. Queries use the
rectangle and height alone, while drawing needs the mesh. A resource
failure can produce water effects or an underwater camera with no visible
surface. Keep logical water separate from transient resources. Report a
missing mesh and rebuild it or use a visible fallback. Cover each buffer
failure and recovery with a valid map record. The normal DX11 initialization
path uses CPU geometry and does not take this DX9 buffer branch.
[DX9 failure cleanup](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMSea.cpp#L265)
[Publication](../../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp#L166)
[Water query](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMGroundQueries.cpp#L373)
[Camera consumer](../../SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.cpp#L267)

### CS-023 — P2: Low frame rate can keep AirMove on one waypoint

**AUTOMATED TESTED.** AirMove scales speed by the elapsed frame time.
The waypoint test checks tolerance at the proposed full step, then can
halve both movements. At 100 ms per frame, the resulting step can cross
the waypoint in both directions without advancing the route. The probe
ran the production stepping helpers and the five shipped routes. All five
arrived at 33 ms. At 100 ms, route indexes 2 and 4 remained on their first
waypoint after 10,000 frames. The constant-speed control also oscillated.
The server keeps flight active until completion and gates regular input.
Clamp movement to the remaining distance and advance on arrival. Cover
all five routes at several frame intervals and after a stalled frame.
Live flight behavior remains pending.
[Waypoint calculation](../../SOURCE/CLIENT/TMProject748/internal/game/entities/AirMoveMotion.h#L56)
[Flight advancement](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp#L515)
[Server flight gate](../../SOURCE/SERVER/internal/game/world.go#L2498)

### CS-024 — P2: A rejected AirMove send leaves client and server out of sync

**STATICALLY VERIFIED.** The start path changes the mount and enters
flight before checking local delivery. The finish path restores the
mount and leaves flight before submitting mode 2. Both call a wrapper
that discards queue rejection. If the server accepted start and the
client fails to enqueue finish, the server still gates normal actions.
The client has already exited its finish phase, so that phase cannot
retry. Submit start before applying cosmetics. Keep a pending finish
until local acceptance and reconcile with the authoritative destination.
Test each local rejection and recovery independently of server denial.
[Start](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp#L586)
[Finish](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp#L630)
[Send result](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMUtil.cpp#L31)
[Server completion](../../SOURCE/SERVER/internal/game/airmove.go#L91)

### CS-025 — P3: A Ctrl-emote consumes the next skill shortcut

**STATICALLY VERIFIED.** The Ctrl+numpad accelerator sets `m_bNumPad`.
The message loop skips character translation for a handled accelerator.
The next Ctrl+digit skill command then clears that flag and exits before
selection. Scope suppression to the character event paired with a
numpad key. Exercise both keyboard modes and a Ctrl-emote followed by
one Ctrl+digit. Runtime keyboard validation remains pending.
[Accelerator bindings](../../SOURCE/CLIENT/TMProject748/TMProject.rc#L65)
[Key translation](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L584)
[Numpad latch](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L1509)
[Skill selection guard](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L1170)

### CS-026 — P3: An emote enqueue failure blocks later emotes

**STATICALLY VERIFIED.** The handler marks the emote pending before
calling the void send wrapper. The next emote is blocked until the
pending motion clears. A local rejection produces no server echo.
The same scene can keep the latch until death or reconstruction. Set
the pending state only after queue acceptance. Bound the wait for an
echo and cover a rejected local enqueue followed by a valid emote.
[Pending guard](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L1463)
[Send ordering](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L1509)
[Echo consumption](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L595)
[Server echo](../../SOURCE/SERVER/internal/game/character_session.go#L386)

### CS-027 — P3: Cyclic combat movement commits a locally rejected route

**STATICALLY VERIFIED.** While returning to its anchor, cyclic combat
overwrites the actor's last sent target with the scene's next position.
It sends through the void wrapper, applies a local move and advances
the movement timestamp. This also happens when the limiter or queue
rejects the request. The actor can appear at the anchor and leave the
retry branch while the server remains at the prior position. Reuse
the validated movement path and commit local state after enqueue.
Cover a rejection while returning from a nearby cell.
[Cyclic return](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneAutomation.cpp#L375)
[Local movement update](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneAutomation.cpp#L397)
[Checked movement send](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMovement.cpp#L409)

### CS-028 — P2: A rejected skill request still commits the cast

**STATICALLY VERIFIED.** Manual and automatic targeted and area casts
discard `SendOneMessage`'s result. Local effects, cooldown and skill
rotation still advance. Manual area casts preview before enqueue.
The transport can refuse the request through cadence or the socket queue.
`GameAuto` reads the changed cooldown as a completed cast. Share a
checked submit path and commit prediction and timers after acceptance.
Test rejected and accepted casts across both targeting paths and modes.
[Manual target](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSkills.cpp#L586)
[Manual area](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSkills.cpp#L1449)
[Auto target](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSkills.cpp#L1928)
[Auto area](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSkills.cpp#L2371)
[Automation result](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneAutomation.cpp#L336)

The skill panel's right-click path also starts prediction and updates the
cooldown when the send fails.
[Skill grid cast](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridInput.cpp#L584)

### CS-029 — P2: A rejected physical attack can become a ground click

**STATICALLY VERIFIED.** An eligible physical attack returns zero on
local send rejection. The click handler interprets zero as an unhandled
target. With a valid ground pick and no merchant action, it starts a move
and clears the combat target. A scheduled repeat also clears its target
on the same return value. Distinguish handled, retryable and invalid
targets. Preserve the current enqueue guard on the local attack echo.
[Attack result](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombat.cpp#L495)
[Click fallback](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L128)
[Repeat fallback](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombat.cpp#L118)

### CS-030 — P3: A sparse skill belt can stall automatic rotation

**AUTOMATED TESTED.** `IncSkillSel` searches empty slots only to the page
end before restoring the previous slot. With six cycling slots and
skills in slots 4 and 7, the first step reaches 7 and all later steps stay
there. The second belt page behaves the same. The isolated probe compiles
the source function and confirms the stall and a populated-end control.
Scan the configured suffix once in cyclic order. Cover both pages,
empty slots across the wrap and no eligible skill.
[Rotation](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSkills.cpp#L2854)

### CS-031 — P3: A failed PK toggle leaves the client in the new mode

**STATICALLY VERIFIED.** `SetPK` changes the flag and panel state before
the void send facade. On local queue rejection, target selection uses the
new flag while the server retains the old one. The server's response to
an accepted toggle is a message panel. Stage the intended flag, commit
it and update both controls after enqueue. Test a failed toggle and a
second accepted toggle from the retained state.
[Client toggle](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombat.cpp#L649)
[Server mode](../../SOURCE/SERVER/internal/game/teleports.go#L205)

### CS-032 — P2: A distant target can stop authoritative hit processing

**STATICALLY VERIFIED.** The targeted hit loop returns for the entire
frame when a resolved actor exceeds the client distance gate of 20.
HP projection and reactions after that slot are skipped. The server
publishes a shared target list to viewers within its wider visibility
window. A distant first target and a nearer subsequent target can share
one observer frame. Separate state application from number visibility.
Test a distant target followed by a nearby target and an unknown caster.
The observed client effect and correction timing still need field evidence.
[Distance early return](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L370)
[Skill publication](../../SOURCE/SERVER/internal/game/skills.go#L965)
[View window](../../SOURCE/SERVER/internal/game/visibility.go#L12)

### CS-033 — P3: Observed critical hits overwrite the local attack flag

**STATICALLY VERIFIED.** A projected targeted hit sets the local actor's
critical flag using the observed hit. This includes two remote actors when
effect numbers are visible. Number rendering also clears the flag for
ordinary hits. Local weapon effects and projectile impacts sample it later,
so the result can depend on a nearby unrelated attack. Use per-attack
flags for impact effects. Test interleaved local and remote hit results.
[Targeted hit flag writes](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L568)
[Animation consumer](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAnimation.cpp#L960)
[Arrow impact consumer](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp#L667)

### CS-034 — P3: Kefra displacement applies a rejected local route

**STATICALLY VERIFIED.** The displacement branch changes target and run
state, stages a stop location, submits movement and ignores the result.
A local rejection still advances the move time and applies the movement
event locally. Keep route staging separate and apply it after local
acceptance. Test rejection and success with a resolved route. Runtime
parity for Kefra's push behavior remains pending.
[Route and local state](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L2226)
[Rejected-send boundary](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L2268)

### CS-035 — P2: Rejected route correction restarts movement on an old waypoint

**STATICALLY VERIFIED, AUTOMATED TESTED.** When a remote actor's packet start
differs from the local position, the handler can get a partial local route.
If the fallback from the packet start also rejects the destination, neither
attempt replaces the route. The handler still calls `MoveTo` with the old
second waypoint and resets the movement clock. An isolated probe executes
the production handler with those two planner results and observes the
old waypoint. Its success control uses the new route. Publish movement and
stop-state changes only after installing an accepted route. Test correction
with an actor already past its first waypoint. In-game frequency is pending.
[Route fallback](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L193)
[Unconditional movement restart](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L243)
[Movement destination and clock](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMovement.cpp#L103)

### CS-036 — P3: Manual coin pickup requires an empty Carry cell

**STATICALLY VERIFIED, AUTOMATED TESTED.** A full Carry grid returns
`(-1, -1)`. The first half of the client condition rejects that result
before it checks whether the item is currency. The probe executes the
production pickup routine and observes no request from a full bag. Its
free-cell control emits the request. The server validates the slot field
but credits currency to the balance in both persistence paths without
using a cell. Recognize currency before checking grid capacity and send a
valid slot hint for that wire request. Keep the ordinary item capacity
check and the server's gold and ownership rules. Verify pickup of a
shipped coin with all visible slots full in game.
[Client capacity check](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp#L419)
[Grid result](../../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp#L604)
[Slot boundary](../../SOURCE/SERVER/internal/game/handlers.go#L2616)
[Currency persistence](../../SOURCE/SERVER/internal/game/critical_persistence_ground.go#L33)

### CS-037 — P3: The left attack-effect path suppresses the right effect

**STATICALLY VERIFIED, AUTOMATED TESTED.** During attack animation near the
target, an eligible left-hand branch refreshes the shared effect timestamp
on every visit. It writes even when its own 100 ms gate prevents emission.
The right-hand path then checks that same stamp in the same frame. Where
both paths qualify, the right-side flash and particles are suppressed. The
initial zero gate also suppresses the first eligible effect. An isolated
probe uses the original timer checks and assignments with a simulated clock.
It observes the suppression and emits on the right when no left write
precedes it. Set each effect's timestamp only after emission. Scope the
guard to its intended strike or hand and verify a two-hand attack sequence.
In-game timing and visual impact remain pending.
[Left gate](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAnimation.cpp#L886)
[Left write before right branch](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAnimation.cpp#L1093)
[Right gate and flash](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAnimation.cpp#L1147)
[Initial timer](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp#L355)

### CS-038 — P3: Hydra never reaches its dedicated emitter

**STATICALLY VERIFIED, AUTOMATED TESTED.** The actor render dispatch selects
the eye-fire update for every class 23 actor before the Hydra branch. The
existing Hydra function therefore cannot create its periodic billboards.
The probe evaluates both production predicates and confirms that class 23
takes the first branch with either tested face. Put the dedicated dispatch
before the broad condition or narrow that condition. Preserve any eye-fire
update that belongs to Hydra. Verify the emitted density in the field.
This reopens A15-08.
[Earlier branch](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L110)
[Hydra dispatch](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L141)
[Hydra emitter](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L3003)

### CS-039 — P3: Mana Control passes caster altitude to its ground light

**STATICALLY VERIFIED, AUTOMATED TESTED.** Skill 46 constructs its start
point as world X, altitude, world Z. It passes the altitude as the second
ground coordinate when creating the cast light. The shade uses that
coordinate as world Z. The probe executes the call and shade placement with
distinct altitude and world Z and observes the misplaced light origin.
Pass a horizontal position, as the nearby target-based shade does. Buff
state and server rules use other paths. Field appearance remains pending.
[Cast light](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L1757)
[Ground axis](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMShade.cpp#L85)
[Skill catalog](../../SOURCE/SERVER/data/catalog/SkillData.csv#L47)

### CS-040 — P3: Skill Amplify can flash with buff effects hidden

**STATICALLY VERIFIED, AUTOMATED TESTED.** When the buff-only option is
active, the hide pass skips a Skill Amplify plane that does not exist yet.
The later creation path inserts the plane with its base visibility enabled.
It becomes hidden on the next actor update. The probe uses the production
creation, hide and visibility decisions and observes that transition. Set
the initial visibility using the same policy as Aurora. Verify the first
frame after applying the buff with the buff-only option enabled.
[Hide order](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L368)
[Aurora initialization](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L589)
[Skill Amplify initialization](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L664)
[Buff-only command](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L2616)

### CS-041 — P3: Terrain shades sample the first neighbor even on another edge

**STATICALLY VERIFIED, AUTOMATED TESTED.** When a shade vertex is outside the
current terrain block, placement selects the first non-null neighbor. A
loaded left neighbor can prevent a vertex in the right neighbor from
receiving its new height. The probe calls the production placement method
with both neighbors and observes a stale height. Removing the unrelated left
neighbor makes the same vertex take the right height. Select the block by
the sample coordinates. Define a height fallback when no block covers the
vertex. Both graphics backends consume this geometry. In-game seam behavior
remains pending.
[Tile selection](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMShade.cpp#L146)
[Shared geometry submission](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMShade.cpp#L217)
[Terrain streaming](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneGround.cpp#L164)

### CS-042 — P3: A clock correction can make timed ground planes enormous

**STATICALLY VERIFIED, AUTOMATED TESTED.** When the estimated server tick
steps behind a billboard's creation tick, the fade treats its age as its
lifetime. The scale uses the unsigned subtraction directly. A probe models
the client's 85 ms backward correction and observes an inflated scale.
It also observes fade and scale using different ages at a 32-bit wrap.
Use one elapsed value for expiry, fade and scale. Clamp a negative age and
preserve the real elapsed time across a wrap. The graphics impact of the
correction remains pending in game.
[Fade and expiry age](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard2.cpp#L124)
[Scale age](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard2.cpp#L225)
[Clock correction](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp#L525)
[Existing elapsed helper](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/EffectTiming.h#L9)

### CS-043 — P2: Spirit Change wings use a clip table outside their model domain

**STATICALLY VERIFIED.** The regular Spirit Change visual builds wings
with skeleton 86. Its wing update selects a clip from the 60-row actor
animation table using that skeleton number. The skeleton loader and the
actor animation table have different domains. Consequently, successful
wing creation does not make the frame update's lookup valid. The invalid
read can select an incorrect clip or terminate the client. Select the
clip from the wing skeleton's supported cuts and validate it before use.
Audit the other effect-specific clip selections for the same domain
mix-up. The client outcome and intended wing clip remain unverified.
[Spirit Change dispatch](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L2023)
[Wing creation](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillSpChange.cpp#L28)
[Wing motion update](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSkinMesh.cpp#L586)
[Table domains](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.h#L38)

### CS-044 — P3: A removed actor can leave its target banner visible

**STATICALLY VERIFIED, AUTOMATED TESTED.** If a field actor is removed
with its title and HP banner already visible, delayed deletion hides the
ordinary controls and leaves the title control visible. The actor skips
label updates while retained for up to ten seconds. The banner belongs
to the independent control container and can still enter the draw list.
The isolated probe executes the retirement visibility statements and
actor render guard. Retire all actor controls together when removal
starts. Verify removal of a hovered target and a targeted boss while
another target remains in view.
[Scene control ownership](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp#L325)
[Removal handler](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L853)
[Retirement visibility](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp#L3326)
[Delay](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp#L1503)
[Render guard](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanRender.cpp#L36)
[Control traversal](../../SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp#L328)

### CS-045 — P3: Actor picking and drawing touch unused common meshes

**STATICALLY VERIFIED, AUTOMATED TESTED.** Both methods obtain common
mesh data for the left-hand index, then use it only for the two
special meshes. The lookup can load an unrelated asset, refresh its
retention and overwrite the shared mesh's model/effect flag. The probe
runs the real cache method with a simulated loader and observes the
load and retention update for an ordinary index. Test the two special
indices before consulting the cache and retain the fallback when their
asset is unavailable. Measure the field cost separately.
[Actor drawing](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanRender.cpp#L77)
[Actor picking](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp#L89)
[Common mesh cache](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp#L517)

### CS-046 — P3: A clock correction can end timed SP effects early

**STATICALLY VERIFIED, AUTOMATED TESTED.** The timed rotating effect and
Spirit Change light compute progress by subtracting unsigned ticks.
A backward correction just after creation yields a large elapsed time,
so both paths enqueue deletion before their visible lifetime passes.
The probe tests the production comparisons under a backward correction,
ordinary time and a forward wrap. Apply signed elapsed time to expiry
and clamp phase during a backward correction. This shares the clock
boundary with CS-042 and has a separate expiry consequence. Field
frequency and appearance are pending.
[Timed orbital effect](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectMeshRotate.cpp#L216)
[Spirit Change light lifetime](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillSpChange.cpp#L104)
[Clock correction](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp#L525)

### CS-047 — P3: Some mounts keep the previous footprint class

**STATICALLY VERIFIED, AUTOMATED TESTED.** The Fire Pogball (item 4216)
selects skeleton 49, which has no assignment in `GetLegType`. A rider
who switches from the Pumpkin Bat (item 4213) keeps footprint class 0.
A fresh rider on the same mount keeps the constructor's class 1. The
footprint emitter skips class 0 in terrain that permits footprints. The probe
runs the complete production lookup and imported-mount selector. Set
a deterministic footprint class for each supported skeleton and a
fallback for unclassified models. The intended art and field output
are pending.
[Imported models](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMounts.cpp#L229)
[Classification](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAppearance.cpp#L1474)
[Actor refresh](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp#L1073)
[Footprint emission](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp#L2146)

### CS-048 — P3: AirMove uses the scale of the previous mount

**STATICALLY VERIFIED, AUTOMATED TESTED.** The dismount branch clears
the mounted flag and retains the scale. AirMove selects model 40 and
clears its look. Mesh creation still multiplies by the retained scale.
The probe measures axes of 0.90 for a fresh unmounted rider and 0.45
after a Pumpkin Bat dismount. Both use the same 0.90 rider scale. Give the
temporary flight visual separate appearance state and preserve the
equipped mount state across normal finish, interruption and teleport.
The visible flight appearance is pending.
[Empty equipment branch](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAppearance.cpp#L1428)
[Flight state](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp#L586)
[Mesh scale](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMounts.cpp#L17)
[Existing flight completion](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp#L630)

### CS-049 — P3: Supported NPC CON can produce a nonpositive scale

**STATICALLY VERIFIED, AUTOMATED TESTED.** The current server accepts
unsigned 32-bit NPC CON and carries it into the coordinated CreateMob
score. The client applies the signed conversion of a historical word
to a positive current value between 32768 and 65535. The existing cap
only limits the upper bound. The probe measures a scale of -10.5912
for CON 40000 and zero for CON 63536. Normalize historical encodings
at ingestion or otherwise distinguish their provenance. Keep a
strictly positive render scale and preserve the combat score. Shipped
template incidence and the visible model outcome are pending.
[NPC validation](../../SOURCE/SERVER/internal/data/data.go#L135)
[Validated CON](../../SOURCE/SERVER/internal/model/model.go#L217)
[NPC score clone](../../SOURCE/SERVER/internal/model/model.go#L1242)
[Visibility snapshot](../../SOURCE/SERVER/internal/game/visibility.go#L40)
[Canonical wire score](../../SOURCE/SERVER/internal/wire/score.go#L17)
[Actor spawn calculation](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneWorld.cpp#L519)
[Scale policy](../../SOURCE/CLIENT/TMProject748/internal/game/entities/MonsterVisualScale.h#L28)
[Existing historical conversion test](../../SOURCE/CLIENT/TMProject748/tests/SceneDisconnectContractTests.cpp#L1863)

### CS-050 — P3: Cannon recoil can leave the model and pick area displaced

**STATICALLY VERIFIED, AUTOMATED TESTED.** The recoil update writes
the position only while elapsed time is below 500 ms. If the next
frame crosses that boundary, the last displaced position stays until
another update writes it. The probe starts at 100.50, reaches 100.20
during recoil and retains 100.20 after the transition. The item
render and picking paths use the displaced position. Restore the base
position on completion and keep the shot anchor consistent. Confirm
the visible kick and return in the field.
[Cannon firing flag](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L1391)
[Recoil update](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMCannon.cpp#L23)
[Item pick geometry](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMItem.cpp#L775)

### CS-051 — P3: An ambient drop starts by integrating world uptime

**STATICALLY VERIFIED, AUTOMATED TESTED.** The map loader adds each
new drop emitter with a zero previous tick. Its first visible update
uses elapsed server time since zero. At tick 20000 a drop starting
at height 5 reaches -155, compared with 4.872 for a 16 ms step.
This can send fresh drops below the impact plane and bunch the next
respawn and splash cycle. Initialize the local clock on activation
and bound the step after a missed or backward tick. Field frequency
and sound output remain pending.
[Map object registration](../../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp#L827)
[Initial clock](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMDrop.cpp#L11)
[Drop update](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMDrop.cpp#L94)
[Server clock read](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TimerManager.cpp#L56)

### CS-052 — P3: A completed gate can overshoot for one frame

**STATICALLY VERIFIED, AUTOMATED TESTED.** The server open update
enters the opening transition. The client computes its angle before
checking the one-second limit. The isolated update at 1250 ms
commits the open state with angle 112.50 degrees. The following
update snaps to 90 degrees. The closing and locking branches use the
same unchecked elapsed time. Clamp elapsed time and write the end
angle with the stable state. Collision updates use the packet state
through a separate path. The visible frame after a stall is pending.
[Server update contract](../../SOURCE/SERVER/internal/game/ground_item_packet.go#L31)
[Client transition entry](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp#L200)
[Gate angle update](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMGate.cpp#L333)

### CS-053 — P3: Fish and butterfly emission use the red light term for all channels

**STATICALLY VERIFIED, AUTOMATED TESTED.** Both update methods preserve
separate RGB inputs for diffuse light, then use the red term for the
green and blue emissive components. The probe supplies unequal RGB
inputs with neutral backlight and gets equal emissive components.
The skin paths consume the assigned material. Use the matching
channel for each component. Color under non-neutral field lighting
remains pending.
[Fish material](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMFish.cpp#L110)
[Butterfly material](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMButterFly.cpp#L288)
[DX9 skin material](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/CMesh.cpp#L1084)
[DX11 skin material](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L816)

### CS-054 — P2: An arrow can retain an expired beam reference

**STATICALLY VERIFIED.** The effect container owns both nodes. A beam
can queue its own destruction. The arrow retains its beam pointer and
uses it in the update and impact paths. The beam destructor leaves
the arrow's reference set. Independent expiry and client clock changes
can violate the lifetime assumed by the arrow's time checks. Detach
the pointer when the beam retires, or model the beam as an owned
child with an explicit handoff for its fade. A gameplay crash has
not been demonstrated.
[Beam attachment](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp#L207)
[Borrowed beam use](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp#L562)
[Beam expiry](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard3.cpp#L149)
[Deferred destruction](../../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L1029)

### CS-055 — P3: An unavailable mesh prevents a projectile from expiring

**STATICALLY VERIFIED, AUTOMATED TESTED.** Both renderer configurations
return from the update before the expiry check when the common mesh
is unavailable. The scene traversal treats a zero return as a child
traversal decision. It leaves the arrow registered. Unavailable
assets can keep a projectile in the tree, repeating the lookup and
retaining its owned effect until scene teardown. The isolated test
checks both unavailable and available asset responses. Keep expiry
independent of asset loading, with a defined fallback for visual
failure. Runtime frequency and cost remain pending.
[Mesh gate](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp#L428)
[Expiry path](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp#L494)
[Scene traversal](../../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L377)

### CS-056 — P3: Projectile impacts can appear before the target point

**STATICALLY VERIFIED, AUTOMATED TESTED.** On the first update at or
after expiry, the arrow emits impact effects before updating its
position. Generic impact visuals read the previous sample. The probe
uses a target at 12.00 and measures impacts at 11.00 after one
mid-flight update and 10.00 when the first update is at expiry.
Set the visual endpoint before emitting impact effects. Hits and
damage remain under the server contract. The visible displacement
is pending.
[Projectile creation](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L2237)
[Position update and expiry](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp#L494)
[Generic impact position](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp#L658)

### CS-057 — P3: A clipped gate can skip valid collision cells

**STATICALLY VERIFIED, AUTOMATED TESTED.** If a gate footprint starts
left of the active height window, the first rejected column ends
each row. Other columns of the same row can be inside the valid
window. The probe places the existing mask 9 footprint one cell
inside the left edge. The valid cell is neither stamped on close nor
restored on open. Clip each mask row to the valid column interval.
Keep the interior, base height and wholly off-window behavior.
Field incidence across shipped gate positions remains pending.
[Mask bounds](../../SOURCE/CLIENT/TMProject748/internal/core/GroundItemCollision.h#L13)
[Server update consumer](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp#L200)
[Window rebuild](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneGround.cpp#L883)
[Existing Kefra mask fixture](../../SOURCE/CLIENT/TMProject748/tests/ReceivedPacketDispatchGroundItemsTests.cpp#L16)

### CS-058 — P3: The long tooltip colors its level row with the class flag

**STATICALLY VERIFIED, AUTOMATED TESTED.** The item requirement helper
computes level and class separately. The level row reads the class
flag. The Club (item 801) requires level 2 with all classes allowed.
The isolated test reports white at both level 1 and level 2. The
shipped root, EN and PT catalog rows carry the same requirement.
Use the level flag for that row and keep the class row on the class
flag. Check the long tooltip in both locales.
[Level flag](../../SOURCE/CLIENT/TMProject748/internal/core/BasedefItems.cpp#L739)
[Level row](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L1518)
[Shipped Club definition](../../SOURCE/SERVER/data/catalog/itemlist.csv#L676)

### CS-059 — P2: A stack pickup leaves an extra Carry grid entry

**STATICALLY VERIFIED, AUTOMATED TESTED.** The active peer sends a
pickup acknowledgement with an empty item followed by each changed
slot. With the Gold Fairy, the first affected slot can already contain
a stack. The acknowledgement appends an empty visual to that occupied
cell. The slot snapshot removes only the first entry and adds the real
item. The isolated probe leaves one extra entry after the stack is
cleared. The empty-slot control leaves zero. Repeated merges can consume
the grid's 128 visual slots independently of its 63 inventory cells.
Treat the active peer's empty item as an acknowledgement. Let the
authoritative slot update replace the cached item and its visual.
Retain the separate path only for a peer that sends an item payload.
The game-session presentation and incidence remain pending.
[Server merge rule](../../SOURCE/SERVER/internal/game/loot_receive.go#L20)
[Zero-item acknowledgement](../../SOURCE/SERVER/internal/wire/codec.go#L654)
[Client insertion](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp#L166)
[Visual-list capacity](../../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.h#L106)
[First-match removal](../../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp#L762)
[Authoritative slot update](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L1021)

### CS-060 — P3: A closed trade can leave keyboard focus in its hidden gold field

**STATICALLY VERIFIED.** Opening a trade gold prompt gives the shared
edit field focus. A peer can cancel the trade before the player submits.
The close handler hides the prompt panel and leaves the edit focused.
The container forwards character events directly to that focused edit,
which can consume input while its parent is hidden. Use the prompt
close helper when cancelling the trade. Restore chat focus according
to the active key mode and invalidate the closed prompt intent.
In-game keyboard and IME behavior remain pending.
[Trade gold prompt](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L2950)
[Peer cancellation](../../SOURCE/SERVER/internal/game/trade.go#L521)
[Close dispatch](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L2195)
[Trade panel close](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneTrade.cpp#L153)
[Panel visibility](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SPanel.cpp#L126)
[Focused edit dispatch](../../SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp#L210)
[Edit input gate](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SEditableText.cpp#L94)
[Prompt cleanup](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventory.cpp#L381)

### CS-061 — P2: The native Nell fallback cannot buy from two catalog rows

**STATICALLY VERIFIED, AUTOMATED TESTED.** If WebView2 fails, Nell opens
the native grid. Its rows start at visual positions 0, 27 and 54.
The click and price tooltip pass those positions to a catalog with
27 consecutive entries. A stocked cell in either lower row shows
zero Donate and submits no request. The probe covers all 27 entries
and reproduces the omission for slots 9 through 26.
Changing only the request would still fail to display a committed
purchase. The server returns the compact slot in the native completion,
and the client accepts only sparse shop positions. Map the cell to
the compact slot for prices and requests. Deliver the settled item
with an authoritative snapshot or explicitly translate the confirmation.
Preserve the ordinary merchant position contract. Test browser failure
and later catalog rows in a real game session.
[Native fallback](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp#L619)
[Native grid positions](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp#L240)
[Click position](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridCommerce.cpp#L61)
[Tooltip position](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L660)
[Compact client contract](../../SOURCE/CLIENT/TMProject748/internal/wire/PremiumShopPacket.h#L169)
[Compact server catalog](../../SOURCE/SERVER/internal/game/premium_shop.go#L93)
[Purchase completion](../../SOURCE/SERVER/internal/game/premium_shop.go#L232)
[Native confirmation guard](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp#L412)

### CS-062 — P2: Switching shops can hide a completed purchase

**STATICALLY VERIFIED, AUTOMATED TESTED.** After a normal purchase
request, the player can close that shop and click another merchant.
The click changes the local merchant ID before it sends the new list
request. The server defers that request while the purchase is pending,
so the old merchant can still own the server context when the write
completes. Its fallback sends item and gold snapshots only when the
server context changed. The client drops the valid confirmation on
the changed local merchant ID. The completed purchase remains in the
server inventory, and the client can show stale inventory and gold
until a refresh. The isolated consumer probe reproduces that loss.
Deliver the committed item and gold independently of panel state.
Apply the slot update idempotently, and retain the guard against
copying an unrelated merchant's displayed item. A timed game-session
reproduction remains pending.
[Local close](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp#L119)
[Merchant click](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L530)
[Peer command deferral](../../SOURCE/SERVER/internal/game/world.go#L2476)
[Completion and snapshot guard](../../SOURCE/SERVER/internal/game/critical_persistence_shops.go#L34)
[Confirmation filtering](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp#L417)

### CS-063 — P3: Nell's native Donate price stays in English in PT

**STATICALLY VERIFIED.** Open Nell in PT when the embedded browser
fails and hover a priced item in the native grid. The tooltip uses a
literal English price label. Put the format in the EN and PT resources
with an unsigned amount placeholder. Check both locales in the native
fallback. The game-session presentation remains pending.
[Locale and fallback selection](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMerchant.cpp#L618)
[English price label](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L660)

### CS-064 — P3: An uncached Spirit's Seal can show the previous tooltip

**STATICALLY VERIFIED, AUTOMATED TESTED.** Hover a priced shop item,
then hover a filled Spirit's Seal without a cached reply. The panel
becomes visible before the capsule path runs. That path requests the
capsule and returns before the common row reset. The previous item's
text can remain visible. Mouse moves over that seal also repeat the
query while it is pending. The reply populates the cache and does
not redraw the visible tooltip. Clear the panel on a capsule change,
show a pending state and deduplicate requests per capsule. Refresh
only if the reply matches the current hover. Check the transition and
out-of-order replies in game.
[Panel activation](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L202)
[Capsule dispatch before row reset](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L244)
[Missing cache and early return](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L872)
[Reply cache](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp#L553)

### CS-065 — P3: The Nightmare countdown stays stale under a stationary pointer

**STATICALLY VERIFIED, AUTOMATED TESTED in isolation.** Hover a
normal Nightmare ticket and keep the pointer still. The first hover
calculates from zero wall time before a reply. The clock reply
updates the scene fields. Only a mouse move runs the tooltip composer,
so the displayed countdown can remain at its initial value even
after synchronization. The probe first displays 00:00, then shows
10:00 and 09:59 on later compositions with an authoritative clock.
Refresh the visible ticket when the clock arrives and once per
displayed second. Keep request throttling and show a waiting state
before synchronization. Confirm the stationary pointer and entry
window transitions in game.
[Mouse-driven update](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridInput.cpp#L82)
[Clock request and zero-time estimate](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L419)
[Clock reply](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp#L653)
[Normal ticket schedule](../../SOURCE/SERVER/data/content/instances.json#L4564)

### CS-066 — P3: The seal summary cannot represent the first TransKnight skill

**STATICALLY VERIFIED, AUTOMATED TESTED.** The server writes global
skill IDs into a zero-initialized array. For class 0, learned bit 0
maps to global skill 0, which is also the empty slot marker. The client
skips that value. A seal with this skill in its selected summary
omits the skill name. The overlay test confirms that a character
with only that skill has the same summary as a character with no
skills. Keep the character data and resolve the display ambiguity
through a coordinated contract with an explicit empty marker.
Preserve legacy packet decoding and test old and new peers. The in-game
tooltip remains unverified.
[Skill projection](../../SOURCE/SERVER/internal/game/celestial_capsule.go#L140)
[Wire encoding](../../SOURCE/SERVER/internal/wire/codec.go#L125)
[Displayed skill range](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L1798)

### CS-067 — P3: Dragged UI sprites use a fixed pickup offset

**STATICALLY VERIFIED, AUTOMATED TESTED.** Drag a 32-pixel sprite item
or use scaled UI geometry. The grid sizes the icon under the active
UI scale. The shared cursor copies that rectangle and subtracts 12
pixels on both axes. At 100% scale the centre is 4 pixels below and
right of the intended anchor. At 200% scale it is 20 pixels away on
each axis. The probe also covers the centred 24-pixel control and
the mesh route. Offset each sprite axis by half of its copied extent.
Keep the item-local offset and the mesh route. Confirm visual alignment
and the drop target with a real client.
[Item sprite size](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridItem.cpp#L74)
[Cursor mesh and sprite positions](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SCursor.cpp#L69)

### CS-068 — P2: Failed scene initialization leaves a dangling cursor reference

**STATICALLY VERIFIED.** A new control container publishes its cursor
through the global pointer. If scene initialization fails, the manager
clears the current scene and deletes that scene and its cursor. The
cursor destructor leaves the pointer set. The failure handler shows a
modal error before posting window close. The window handlers can still
use the pointer if a mouse message arrives. Both renderers forward
mouse movement through the translator, which updates the cursor before
the current-scene check. The system cursor path also reads it directly.
Clear the global only when the destroyed cursor owns it, or resolve the
cursor through the live scene in both handlers. Check the failed-scene
state and ordinary scene replacement. The message timing in a real
client remains unverified.
[Failed scene and deferred close](../../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L815)
[Cursor publication and destructor](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SCursor.cpp#L20)
[Cursor owner](../../SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp#L30)
[Window mouse handler](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp#L94)
[Shared mouse translator](../../SOURCE/CLIENT/TMProject748/internal/core/EventTranslator.cpp#L566)

### CS-069 — P3: Closing the IME leaves an unbalanced input-context borrow

**STATICALLY VERIFIED, AUTOMATED TESTED in isolation.** Focus changes
can call the alphanumeric routine while the IME is closed and the
window still has a context. The routine obtains one context, then uses
a second balanced borrow to check whether it is open. A closed IME
skips the block that releases the first borrow. Three calls left three
unreleased borrows in the probe. Open and absent contexts balanced.
Use one context for the status and conversion operations. Release it
on every exit after acquisition. Effects on the Windows IME remain
unmeasured.
[Focus dispatch](../../SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp#L238)
[Unbalanced context](../../SOURCE/CLIENT/TMProject748/internal/core/EventTranslator.cpp#L144)
[Microsoft input-context contract](https://learn.microsoft.com/en-us/windows/win32/api/imm/nf-imm-immgetcontext)

### CS-070 — P3: A stale IME composition can consume Backspace

**STATICALLY VERIFIED, AUTOMATED TESTED in isolation.** If an edit
receives nonempty composition, then loses and regains focus before an
empty composition reaches it, Backspace consumes the key and preserves
the committed text. Focus changes leave the pending bytes in the old
edit. The composition-end handler hides the auxiliary labels and
leaves those bytes in place. The probe reproduced the blocked key and
recovered after delivering an empty update. Clear the old edit state
on focus loss and composition end. Test the committed-text and cancel
paths with a Windows IME in both renderers.
[Composition and key guard](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SEditableText.cpp#L131)
[Focus setter](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SEditableText.cpp#L293)
[Current-focus routing](../../SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp#L220)
[Composition-end handler](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewAppWindow.cpp#L210)
[Microsoft composition-end message](https://learn.microsoft.com/en-us/windows/win32/intl/wm-ime-endcomposition)

### CS-071 — P3: A throttled release can activate a button on a later click

**STATICALLY VERIFIED, AUTOMATED TESTED in isolation.** Releasing a
second click within 500 ms suppresses the callback and leaves the
button pressed. The pressed skin remains while hovered. After the
threshold, pressing elsewhere and releasing over this button activates
it without a new press on that button. The container dispatches
releases to visible controls and the probe reproduces the extra
callback. Clear the press before throttling, update the skin on
release, and use elapsed-time comparison for wrap. Verify one shared
modal control and one field button in game.
[Button release and debounce](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SButton.cpp#L124)
[Pressed skin](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SButton.cpp#L207)
[Mouse dispatch](../../SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp#L77)

### CS-072 — P3: Scroll can hide a row when the entire list fits

**STATICALLY VERIFIED, AUTOMATED TESTED in isolation.** The scrollbar
uses the item count as its maximum. The list caps the first row one
position beyond the last full page, even in read-only mode. The probe
shows six fitting rows become five after Down. Scrolling a nine-row
list with six visible rows also leaves a blank row at the end. The
shipped field resource has 16 scrollbar lists created with editing
disabled, including chat list 5377. Bound the position to the last
valid viewport, with an extra row only for a visible editor. Align the
scrollbar's range and returned position. Verify both controls on list
resize and removal.
[Scroll update and notifications](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SScrollBar.cpp#L132)
[Viewport clamp](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SListBox.cpp#L340)
[Visible-row calculation](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SListBox.cpp#L430)
[Asset-loaded read-only lists](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneResources.cpp#L678)
[Field chat binding](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L958)

### CS-073 — P3: Field channel rows lose their actual destination

**AUTOMATED TESTED.** The field list skips empty endpoint slots. Its
row constructor receives the channel number and discards it. The
selection callback uses row index plus one. With slots 1 and 3
populated, selecting the row labeled 3 schedules channel 2.
The countdown sends that value to the current server, which routes it
through the channel-transfer handler. An absent, current or ineligible
destination can reject the transfer. An eligible destination can be
different from the selected one. The decoded versioned table has
contiguous slots 1 and 2 in group 0. The sparse case uses a fixture.

Fix: retain each row's real destination and use it for the request.
Reuse the login selector's sparse-row policy for ordinary groups.
Validate the destination and availability when the user selects a row.

[Row creation](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L2371)
[Row constructor](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SListBox.cpp#L138)
[Selection](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L1838)
[Send](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L4445)
[Server destination](../../SOURCE/SERVER/internal/game/channel_migration.go#L133)

### CS-074 — P3: A short successful read drops channel status entries

**AUTOMATED TESTED.** Fetch treats the first successful WinINet read as
the full body and closes the request. The cache publishes the prefix as
a success. The field list leaves omitted counts at zero. Its click
handler admits a row with that count. The fixture splits the response
before a count of 700. The complete response blocks the corresponding
row, while the prefix schedules a transfer. Server admission still
decides whether to accept the request.

Fix: read into bounded storage through end of stream. Reject overflow
and transport failure. Validate required status entries before cache
publication and distinguish unknown counts from zero.

[Transport](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/ChannelStatusRequest.h#L19)
[Cache](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/ChannelStatusCache.h#L32)
[Field parse](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L2335)
[Selection](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L1844)
[Microsoft stream contract](https://learn.microsoft.com/en-us/windows/win32/api/wininet/nf-wininet-internetreadfile)

### CS-075 — P3: A hovered buff rebuilds its text mask twice per frame

**STATICALLY VERIFIED.** The affect update clears the tooltip text
before it checks hover. The same update writes the tooltip again when
the pointer remains on an active icon. After the first hovered frame,
both writes change the cached string even if the displayed second stays
the same. Each change rasterizes through GDI and uploads a mask when the
device is ready. This adds two mask updates per steady hovered frame
on both backends. Frame time and GPU cost remain unmeasured.

Fix: compute the visible caption once. Update it only when the caption
changes. Hide the tooltip when hover ends.

[Per-frame call](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L4250)
[Clear](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L2197)
[Repopulate](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L2237)
[Text cache](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SText.cpp#L89)
[DX11 mask upload](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont2.cpp#L220)
[DX9 texture upload](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont2.cpp#L267)

### CS-076 — P3: Initial field terrain failure abandons an unowned allocation

**STATICALLY VERIFIED.** The initial field setup allocates terrain and
returns immediately when the map cannot open or fails validation. It
has yet to attach the terrain to the owning scene tree or add it to
the field cache. Failure cleanup deletes the scene and its owned nodes
and clears the cache. The detached allocation survives until process
exit. The failure path initiates client shutdown.

Fix: keep temporary ownership until terrain and object data load.
Transfer both to the scene tree only after successful initialization.

[Allocation and failure](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L1395)
[Ownership transfer](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L1422)
[Scene cleanup](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMScene.cpp#L387)
[Cache cleanup](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneGround.cpp#L991)
[Tree cleanup](../../SOURCE/CLIENT/TMProject748/internal/core/TreeNode.cpp#L28)

### CS-077 — P3: Score hold-to-repeat fires early near clock rollover

**AUTOMATED TESTED.** The repeat policy compares the current 32-bit
tick with a deadline calculated by addition. Near rollover the sum
wraps and passes the comparison before 1,500 ms. The probe arms the
repeat after 64 ms and fires after a 176 ms hold. An ordinary hold of
the same length stays inactive. The scene dispatches the stat button
event on a repeat tick. The server still validates the requested point.

Fix: compare unsigned elapsed time against both delays. Use an explicit
armed state so tick zero is a valid timestamp. Extend the existing
timing test across rollover.

[Live dispatch](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L2020)
[Timing policy](../../SOURCE/CLIENT/TMProject748/internal/ui/NativeScoreHud.h#L93)
[Existing timing checks](../../SOURCE/CLIENT/TMProject748/tests/NativeScoreHudTests.cpp#L485)

### CS-078 — P3: DX11 effects lose texture mip levels

**AUTOMATED TESTED.** At mip quality 30, DX9 loads four levels for an
effect texture. DX11 requests one level for every effect texture.
The effect stream uses a DX11 sampler that permits mip selection.
The probe loads the shipped Fire01 effect in both APIs at quality 30.
DX9 HAL allocates four levels. DX11 WARP allocates one. A single level
can increase aliasing when an effect recedes. Its visibility in game
remains pending.

Fix with a shared effect mip count and matching downsample filter.
Cover the uploaded levels at high and low texture quality.

[DX9 load policy](../../SOURCE/CLIENT/TMProject748/internal/render/resources/TextureManager.cpp#L645)
[DX11 load policy](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L417)
[DX11 effect stream](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L451)
[DX11 sampler](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L680)

### CS-079 — P3: Sound playback skips a failed refill on retry

**AUTOMATED TESTED.** DirectSound restoration clears the lost status.
The client reloads the waveform only when that call reports a restore.
If refill fails after restoration, the first play returns the error.
The next play sees a restored buffer and skips the refill. It can
submit a buffer without valid samples. The probe injects a refill
failure and verifies that the next call reaches playback. Audible
behavior on a real driver remains pending.

Keep the refill pending until the samples are written successfully.
Account for duplicate buffers that share sample storage.

[Restore status](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp#L347)
[Refill failures](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp#L412)
[Playback path](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp#L512)
[Microsoft buffer restoration contract](https://learn.microsoft.com/en-us/previous-versions/windows/desktop/mt708934(v=vs.85))

### CS-080 — P3: WAV read cleanup can close one handle twice

**STATICALLY VERIFIED.** When waveform header parsing fails, Open
closes the WinMM handle and retains its value. The caller abandons the
waveform. Its destructor enters Close and submits that value again.
Read cleanup also accesses the uninitialized write bookkeeping flags.
The read path never sets them. The effect of the duplicate close on
the platform remains untested.

Clear the handle when its owner closes it. Return from read cleanup
before accessing write bookkeeping. Initialize the state for both modes.

[Caller ownership](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp#L208)
[Construction and destruction](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp#L809)
[Read failure](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp#L872)
[Close](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp#L896)

### CS-081 — P3: Missing sound list leaves effects silently unavailable

**STATICALLY VERIFIED.** Audio initialization skips the effects list if
its file cannot open. It reports success when the DirectSound listener
initializes. A new manager has an empty list. Requests then return
without loading any effect. This applies with sound enabled in the
client. Music has its own initialization path.

Report an unavailable effects list through the audio initialization
path. Define whether to continue in an observable degraded mode.

[Sound initialization](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L405)
[List open and success](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp#L79)
[Effect lookup](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp#L257)

### CS-082 — P3: Mesh loaders omit the last vertex from their bounds scan

**AUTOMATED TESTED.** The common mesh loader scans through the
penultimate vertex. Seeds from the second vertex cover every position
only for two-vertex meshes. The shipped etc006.msa ends at Z=0.
The loaded minimum Z is 0.028175. The bounds feed culling, picking
and inventory centering. The same loop prepares the second UV set.
In the shipped elfbow.msa, the last indexed vertex retains a zero
overlay UV despite its nonzero base UV. The DX11 upload copies this
second UV set. Some draws derive overlay UVs from the base UV.
The skin loader also skips the last position in its bounds scan.
That path is static evidence. The visual effect in game remains pending.

Scan every loaded vertex. Initialize the second UV set for the full
vertex buffer. Verify bounds and overlay coordinates with both layouts.

[Common mesh scan](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMMesh.cpp#L843)
[DX11 UV transfer](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMMesh.cpp#L670)
[Inventory center](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMMesh.cpp#L345)
[Culling](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp#L470)
[Skin bounds](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/CMesh.cpp#L934)

### CS-083 — P3: Common mesh cache keeps transient load failures alive

**AUTOMATED TESTED.** The cache publishes a mesh before LoadMsa completes.
Failure only clears its effect flag. Every later cache hit updates the
retention timestamp and returns the empty mesh. Frequent consumers can
keep the mesh invisible for as long as the asset stays in view. The
probe fails one file open, restores access and observes a cache hit
without another open. The same asset subsequently loads when called
directly. Both renderers use the common cache.

Publish only a successful load. Rate-limit retries and retain the
check for absent assets. Treat DX9 buffer upload failures as retryable.

[Failed load](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp#L496)
[Lookup and timestamp](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp#L517)
[Eviction](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp#L424)
[Inventory lookup](../../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp#L157)
[File retry policy](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/AssetFileOpen.h#L23)

### CS-084 — P3: Three skeletons publish local attachment offsets as world positions

**AUTOMATED TESTED.** Skeletons 54, 56 and 57 assign attachment slots
from local offsets. Bone 8 writes the constant offset (0.4, 0.2, 0).
Other selected bones can write zeros. All three shipped skeletons
contain bone 8. The probe applies a translated matrix and verifies
that the stored attachment does not follow it. Which effects consume
these particular slots in a live encounter remains pending.

Transform the local offset by the combined frame matrix before
publishing it. Preserve the separate rider matrix and alpha logic.

[Combined frame](../../SOURCE/CLIENT/TMProject748/internal/core/CFrame.cpp#L291)
[Attachment assignment](../../SOURCE/CLIENT/TMProject748/internal/core/CFrame.cpp#L491)
[Reference world transform](../../SOURCE/CLIENT/TMProject748/internal/core/CFrame.cpp#L416)
[Active skin mapping](../../SOURCE/CLIENT/TMProject748/internal/core/BasedefAppearance.cpp#L133)

### CS-085 — P3: DX9 skin lighting supplies three floats for a four-float constant

**STATICALLY VERIFIED.** The DX9 skin draw passes a 12-byte direction
vector to SetVertexShaderConstantF with a count of one register.
That API reads four floats per register. The source object cannot
supply the fourth component. This is a CPU-side out-of-bounds read.
The effect of the fourth component on a particular skin shader
remains unmeasured.

Pass a four-float constant with an explicit fourth component. Use
the shader definition to select its value. Keep the normalized XYZ.

[Constant upload](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/CMesh.cpp#L691)
[Vector size](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderMath.h#L70)
[Microsoft constant upload contract](https://learn.microsoft.com/en-us/windows/win32/api/d3d9/nf-d3d9-idirect3ddevice9-setvertexshaderconstantf)

### CS-086 — P3: Repeated animation selection can blend from the wrong clip

**STATICALLY VERIFIED.** SetAnimation keeps the last sampled offset but
immediately updates the selected clip base. Two selections before the
next pose update pair the earlier sample offset with the intervening
clip base. Smooth animation can then read a sample outside that clip.
The mounted afterimage branch can make consecutive selections. The
effect on the rendered pose for currently shipped transitions remains
pending.

Track the last sampled pose separately from the requested clip.
Validate the previous and current sample against their own extents.
Cover consecutive selections and a short intermediate clip.

[Selected clip update](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp#L755)
[Previous pose read](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp#L574)
[Consecutive selections](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L648)

### CS-087 — P3: Rebuilding a weapon trail leaves its enchant glow in the scene

[TMEffectSWSwing.cpp:556](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L556)
attaches the enchant glow directly to the scene effect container.
[CMesh.cpp:1049](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/CMesh.cpp#L1049)
retires the old trail alone when it creates the replacement.
[TMEffectSWSwing.cpp:65](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L65)
has an empty destructor. [TMEffectBillBoard.cpp:219](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard.cpp#L219)
only expires effects with a finite lifetime.

- **Trigger and impact.** Rebuild an active enchanted weapon's skin and
  replace its trail within the same scene. The retired glow can remain at
  the last position until scene cleanup. The replacement can add a second
  glow. Both backends use the same attachment logic.
- **Evidence.** STATICALLY VERIFIED. The restore path rebuilds the hand
  at [TMSkinMesh.cpp:412](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp#L412).
  The actor updates the glow through the current trail only
  ([TMHumanEffects.cpp:316](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L316)).
  Visual confirmation remains pending.
- **Suggested correction.** Retire the glow with the trail during live
  replacement. Use the same ownership contract during scene teardown.

### CS-088 — P3: A hidden weapon trail can keep its previous ribbon and never expire

[TMEffectSWSwing.cpp:605](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L605)
returns on the hide flag before it clears expired attack state.
[TMEffectSWSwing.cpp:69](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L69)
checks the attack timer, actor visibility and draw state. Both draw branches
can submit the retained ribbon without consulting the hide flag.

- **Trigger and impact.** Enter a skill that hides the trail while an
  earlier swing has drawable geometry. The scene sets the hide flag in
  [TMFieldSceneSkills.cpp:3065](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSkills.cpp#L3065).
  The previous ribbon can persist with stale geometry. The same branch
  retains the Sword Force state after its usual lifetime.
- **Evidence.** AUTOMATED TESTED. An isolated C++ probe compiled the
  current update guard and render gates. The ordinary control cleared
  its state at expiry and submitted zero draws. The hidden case retained
  its timer and force state and reached one draw call. The probe records
  draw eligibility. Visual confirmation remains pending.
- **Suggested correction.** Advance expiry independently of visibility.
  Clear per-attack draw state when hiding the ribbon and when starting
  or expiring an attack.

### CS-089 — P2: Weapon refinement sparks use a palette index outside its bounds

[TMEffectSWSwing.cpp:783](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L783)
accepts a packed range wider than the four entries in its palette.
[TMHumanAppearance.cpp:128](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAppearance.cpp#L128)
builds that value from the loaded item grade and weapon refinement.

- **Trigger and impact.** An accepted mixed-spark value outside the palette
  domain reaches the color lookup during a weapon swing. The out-of-bounds
  read can produce an incorrect color or terminate the client. It is in
  the update path shared by DX9 and DX11.
- **Evidence.** STATICALLY VERIFIED. Source comparison establishes the
  missing bounds check. A read-only count of 3,154 named records confirms
  the shipped item table contains grades beyond this palette. The audit
  did not establish a playable loadout that reaches the faulty read.
- **Suggested correction.** Decode the grade and refinement separately.
  Validate the derived palette index at the lookup and omit unsupported
  sparks. Retain existing valid colors.

### CS-090 — P3: Base effect visibility passes both camera rejection paths

[TMEffect.cpp:47](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffect.cpp#L47)
checks the camera limits, then returns visible even when the position fails
them. The weapon trail relies on this result before drawing
([TMEffectSWSwing.cpp:80](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L80)).

- **Trigger and impact.** A field effect is enabled but outside the tested
  camera area. Consumers without a separate range guard can submit draws
  and perform visual updates outside those bounds.
- **Evidence.** STATICALLY VERIFIED. The false result is reachable only
  through the show flag in a field scene. The frame-time impact and intended
  padding at the edge of the screen remain unmeasured.
- **Suggested correction.** Separate conservative draw culling from
  movement and expiry. Check moving effects and transitions across the
  camera bounds before enforcing the draw cull.

### CS-091 — P3: Additive firework draws drop their selected color

[TMEffectFirework.cpp:114](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectFirework.cpp#L114)
packs RGB and leaves alpha at zero. The DX11 batch blends its colored
vertices with source alpha. The paired gray vertices carry nonzero alpha.

- **Trigger and impact.** Draw a firework during its colored phase. The
  colored quads contribute zero in DX11. The gray quads can still appear.
  The DX9 route also selects alpha modulation and uses source-alpha
  blending. Its exact stage state depends on the preceding draw.
- **Evidence.** AUTOMATED TESTED. The production color expression
  generated a full-intensity red sample with alpha zero. The alpha
  calculation produced a zero colored blend factor and 0.667 for gray.
  [Shader multiplication](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L163)
  and [blend state](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L431)
  establish the native behavior. A game capture and the DX9 stage state
  remain unverified.
- **Suggested correction.** Give colored quads an explicit alpha or select
  the intended texture-alpha policy. Compare the colored and gray phases.

### CS-092 — P3: Rain drops stop recycling when the camera has no focus

[TMRain.cpp:188](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMRain.cpp#L188)
update uses ground height zero without a focused actor. The landing
branch changes the horizontal offsets but only resets height with focus.

- **Trigger and impact.** Leave rain active without a focused camera
  until drops reach the fallback floor. Each landed drop stays there and
  repeatedly enters the splash branch. The field normally sets focus
  during player setup. The duration of an unfocused field transition
  remains unverified in game.
- **Evidence.** AUTOMATED TESTED. The isolated probe compiled the current
  update method. A drop reached y=-0.284 and stayed there through two
  updates without focus. It reset to y=12 with a focused actor.
- **Suggested correction.** Use a common fall height and respawn height
  for focused and unfocused placement. Check that a fall emits at most
  one landing attempt.

- **Snow follow-up.** [TMSnow.cpp:227–243](../../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSnow.cpp#L227)
  also leaves a landed flake in place without focus outside server
  selection. An isolated update kept a flake at y=-1 until focus
  returned. Server selection retains its separate respawn path.

### CS-093 — P3: Distant dust objects schedule particles and sound

[TMDust.cpp:28](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMDust.cpp#L28)
computes visibility and discards the result. The type 0 and 1 branches
check sound playback state and the emission timer. They lack the listener
distance check used by type 2.

- **Trigger and impact.** An active map dust object outside the visible
  area reaches its randomized emission cycle. It can allocate effect
  nodes and request sound. The sound request can occupy the same sample
  used by a nearby emitter.
- **Evidence.** STATICALLY VERIFIED. The live map loader instantiates
  both types
  ([TMObjectContainer.cpp:795](../../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp#L795)).
  The scene update visits active nodes without a visibility check
  ([ObjectManager.cpp:377](../../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L377)).
  Allocation rate and audible impact remain unmeasured.
- **Suggested correction.** Gate ambient work with a conservative range
  and use listener distance for audio. Keep the existing emission cadence
  for nearby dust.

### CS-094 — P3: A DX9 mesh effect exits with modified device state on failure

[TMEffectMesh.cpp:74](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectMesh.cpp#L74)
changes blend, cull, fog, depth, lighting and texture-stage settings.
The missing vertex buffer exits at line 152. The restore code is later
in the draw.

- **Trigger and impact.** Draw a visible effect whose common mesh is
  cached but has no vertex buffer. Later DX9 draws can inherit the
  effect's state until another path resets it.
- **Evidence.** STATICALLY VERIFIED. [MeshManager.cpp:489](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/MeshManager.cpp#L489)
  can publish a mesh after its resource load fails. CS-083 records that
  cache failure. This path leaves device state modified on the return.
  The candidate's DX11 branch omits these DX9 changes.
- **Suggested correction.** Check the required resource before changing
  device state. Use the existing effect state restore pattern for
  failures after the first state change.

### CS-095 — P3: A short fire breath path converts negative time to unsigned

[TMFireEffect.cpp:28](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMFireEffect.cpp#L28)
subtracts an offset and converts the result before applying its limits.

- **Trigger and impact.** The source bone and the target point are close
  enough that the duration falls outside the conversion domain. The
  conversion has undefined behavior. The later clamp cannot guarantee
  a valid short visual lifetime.
- **Evidence.** STATICALLY VERIFIED. [TMHumanCombat.cpp:736](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp#L736)
  supplies the bone position and target without a minimum separation.
  The occurrence of this distance in normal combat remains unobserved.
- **Suggested correction.** Clamp the duration in floating-point form,
  then convert it. Keep the minimum for short visual trails and preserve
  the existing maximum.

### CS-096 — P3: Concurrent spell effects share one emission timer

[TMSkillMagicArrow.cpp:262](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillMagicArrow.cpp#L262)
and [TMSkillFreezeBlade.cpp:239](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillFreezeBlade.cpp#L239)
use function-local static timestamps. Arrow types 3 and 4 advance the
timestamp even though they do not emit a trail in this block.

- **Trigger and impact.** Update overlapping spell effects in the same
  frame. An early effect can suppress particles for later effects. A
  non-emitting arrow can consume the interval before an arrow with a trail.
- **Evidence.** AUTOMATED TESTED. The isolated source probe reproduced
  both cases. Two freeze effects at the same tick produced one burst.
  A type 3 arrow prevented the type 0 trail until the next interval.
  The behavior precedes backend drawing and changes no combat damage.
- **Suggested correction.** Give each trail emitter its own bounded
  cadence. Keep any scene-wide particle budget explicit.

### CS-097 — P3: Holy Touch places two pillars at the same point

[TMSkillHolyTouch.cpp:18–30](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillHolyTouch.cpp#L18)
defines two offset arrays and reads the X array on both axes.

- **Trigger and impact.** Play the type 0 effect selected by
  [TMFieldSceneCombatPackets.cpp:1263](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L1263).
  Two pillars start at the same point. The other pillars also use the
  wrong Z offsets.
- **Evidence.** AUTOMATED TESTED. The original expressions returned three
  distinct horizontal positions for four pillars. Final pixels and native
  parity remain unverified.
- **Suggested correction.** Read the second array for the Z offset and
  check the four positions before drawing.

### CS-098 — P3: Projectile impacts can use a position from the previous frame

[TMSkillIceSpear.cpp:149–161](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillIceSpear.cpp#L149)
updates position only before expiry. The impact constructor reads that
last position at [TMSkillIceSpear.cpp:55](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillIceSpear.cpp#L55).
The meteor impact also mixes its target X/Z with the last flight height
at [TMSkillMeteorStorm.cpp:202–203](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillMeteorStorm.cpp#L202).

- **Trigger and impact.** Advance across the end of a flight between
  frames. A short ice spear or a long frame interval can place the
  burst visibly short of its target. A falling meteor can place its
  billboard higher than the endpoint.
- **Evidence.** AUTOMATED TESTED for the ice spear coordinate. A target
  at X=522 produced an impact at X=516 after the next update reached
  expiry. The meteor height mismatch is STATICALLY VERIFIED. Visual
  severity depends on the frame interval and the effect variant.
- **Suggested correction.** Use the final effect target when creating an
  impact. Apply each effect's existing vertical offset to that target.

### CS-099 — P3: The second Thunder Bolt layer starts at the map origin

[TMSkillThunderBolt.cpp:36](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillThunderBolt.cpp#L36)
sets the second billboard's start position, then writes the first
billboard's current position again.

- **Trigger and impact.** Play a Thunder Bolt effect away from the
  origin, such as the
  [Corrupted Crystal effect](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L1440).
  The second layer remains away from the intended effect. Ground
  alignment can change its height and leaves its horizontal position intact.
- **Evidence.** AUTOMATED TESTED. The extracted assignments put the
  first layer at the target and left the second layer at its default
  coordinates. [TMEffectBillBoard.cpp:21–46](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard.cpp#L21)
  sets particle type zero and an origin position. The particle-position
  switch at [line 327](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard.cpp#L327)
  does not move this type to its start position.
- **Suggested correction.** Initialize both positions on the second
  billboard before attaching it.

### CS-100 — P3: Three level-2 meteor explosions share one quadrant

[TMSkillMeteorStorm.cpp:363–411](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillMeteorStorm.cpp#L363)
defines particle and explosion pairs. The third quadrant coordinates are
copied into the preceding two explosion constructors.

- **Trigger and impact.** Trigger the level-2 meteor variant created at
  [TMFieldSceneCombatPackets.cpp:1415](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L1415).
  Two sets of particles have no corresponding flame burst. Three
  flame bursts overlap in the positive X/Z quadrant.
- **Evidence.** AUTOMATED TESTED. The original constructor arguments set
  three explosion centers to the same point. The paired particle centers
  were distinct. Color, opacity and native parity remain unverified.
- **Suggested correction.** Reuse one position per particle and
  explosion pair. Preserve each effect's established timing.

### CS-101 — P3: A camera collision can replace the requested zoom distance

[TMCamera.cpp:321–352](../../SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.cpp#L321)
shortens the view for a terrain collision. For a negative pitch, the
fallback saves the adjusted distance minus 0.5 as the correction.
Subtracting that correction leaves 0.5 regardless of the previous zoom.

- **Trigger and impact.** Rotate or move near raised terrain with the
  camera pitched down. The current frame uses the shortened view.
  The next frame can start from the collapsed distance. The zoom
  input path also reads that distance.
- **Evidence.** AUTOMATED TESTED. The compiled branch used 9.5 for the
  collision view and retained 0.5 from an initial distance of 10.
  [NewApp.cpp:742–745](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L742)
  uses the corrected pose in both backends. Live camera recovery and
  the frequency of affected terrain positions remain unverified.
- **Suggested correction.** Keep requested zoom separate from the
  temporary collision distance. Bound the collision result before
  computing the pose and handle pitches close to horizontal.

### CS-102 — P3: The moon draws both layers once for each star

[TMSky.cpp:217–224](../../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSky.cpp#L217)
renders the same two moon billboards inside the 20-star loop.
The update path at
[TMSky.cpp:589–601](../../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSky.cpp#L589)
updates each moon layer once.

- **Trigger and impact.** Render a visible night sky or a qualifying
  transition. The client calls each moon renderer 20 times per frame.
  When both layers are visible, their extra draws spend GPU time and
  can amplify the blended image.
- **Evidence.** AUTOMATED TESTED. The extracted draw loop made 20 star
  calls and 40 moon-layer calls. Visibility, final pixels and frame-time
  cost were not measured.
- **Suggested correction.** Draw the moon layers once after the stars.
  Compare brightness before settling the existing color values.

### CS-103 — P3: Open-field fog replaces the server selection preset

[TMSky.cpp:394–441](../../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSky.cpp#L394)
sets a server selection fog pair, then enters a separate conditional.
Its last branch applies the open-field preset to that selection scene.

- **Trigger and impact.** Open server selection. The configured fog start
  uses the field preset before the common offset. Selection scenery can
  start fading nearer to the camera.
- **Evidence.** AUTOMATED TESTED. The original branch selected 21 after
  the offset instead of 24. The selection camera pitch came from
  [TMSelectServerScene.cpp:348–350](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L348).
  The visible difference remains unverified.
- **Suggested correction.** Select one fog preset per scene. Apply shared
  offsets and water overrides after that selection.

### CS-104 — P3: Lighting configuration accepts non-finite color values

[LightingProfile.h:48–60](../../SOURCE/CLIENT/TMProject748/internal/render/world/sky/LightingProfile.h#L48)
tests numeric bounds after conversion. A NaN value compares false to
both bounds and is stored. The sky consumes the profile when it sets
or blends the sun and fill colors.

- **Trigger and impact.** Load a manually edited lighting profile with a
  non-finite sun or fill component. The lighting state receives a value
  outside the documented color range. The result can vary by renderer.
- **Evidence.** AUTOMATED TESTED. The source parser accepted a non-finite
  sun channel. [NewApp.cpp:833](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L833)
  loads the profile at startup.
  [TMSky.cpp:510–514](../../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSky.cpp#L510)
  uses those values in interpolation. The shipped profile passed its test.
- **Suggested correction.** Require finite values before the range check.
  Preserve the previous color for the rejected record.

### CS-105 — P3: Hidden type-4 structures still emit particles

[TMHouse.cpp:430–443](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMHouse.cpp#L430)
updates visibility before the effect branches. The type-4 branch at
[TMHouse.cpp:612–665](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMHouse.cpp#L612)
does not use that result.

- **Trigger and impact.** Keep a loaded type-4 structure outside the
  camera view while effects are enabled. It can continue spawning
  billboards and particle emitters on each 200 ms interval.
- **Evidence.** STATICALLY VERIFIED.
  [TMObjectContainer.cpp:409–411](../../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp#L409)
  maps map object 607 to type 4. The container attaches the node at
  [line 996](../../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp#L996).
  [ObjectManager.cpp:385–395](../../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L385)
  ticks the node without a visibility gate. GPU cost remains unmeasured.
- **Suggested correction.** Apply an emitter visibility or distance budget.
  Keep the existing distance check for sound independently.

### CS-106 — P3: Layout telemetry omits a screen size change

[ClientDiagnostics.cpp:230–249](../../SOURCE/CLIENT/TMProject748/internal/platform/diagnostics/ClientDiagnostics.cpp#L230)
deduplicates integer rectangles and the container address. It records screen
dimensions and scale only after that filter. The frame loop passes the
current values. [NewApp.cpp:645–647](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L645)

- **Trigger and impact.** Resize the client while sampled rectangles stay
  in place. The missing sample can obscure layout regression evidence.
- **Evidence.** AUTOMATED TESTED. Two calls using 1024 × 768 and
  1280 × 960 with equal rectangles produced one record.
- **Suggested correction.** Include screen dimensions and UI scale in the
  comparison. Match rectangle precision to the layout checks that use the log.

### CS-107 — P3: The crash worker accepts a directory with insufficient filename space

[CrashCapture.h:163–175](../../SOURCE/CLIENT/TMProject748/internal/platform/diagnostics/CrashCapture.h#L163)
checks directory length. The dump path later appends a timestamped name and a
temporary suffix. [CrashCapture.h:73–84](../../SOURCE/CLIENT/TMProject748/internal/platform/diagnostics/CrashCapture.h#L73)

- **Trigger and impact.** Start from a long executable directory that
  passes startup validation. The worker can report readiness while its
  dump path exceeds the buffer. [ClientDiagnostics.cpp:264–287](../../SOURCE/CLIENT/TMProject748/internal/platform/diagnostics/ClientDiagnostics.cpp#L264)
- **Evidence.** AUTOMATED TESTED. A synthetic 233-character directory
  passed worker setup. The path formatter rejected the completed name
  before file I/O. The probe exercised the local worker in a normal process.
- **Suggested correction.** Validate both complete names during setup
  and share the path budget with the dump writer.

### CS-108 — P3: Floating experience text drops digits from large awards

[TMFont3.cpp:66–68](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont3.cpp#L66)
limits the raw string before the legacy experience prefix is processed.
[TMFont3.cpp:107–132](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont3.cpp#L107)

- **Trigger and impact.** Render a large experience award. The floating
  number can understate the award. The combat path still receives the
  original value and formats the chat message separately. [TMFieldSceneCombat.cpp:616–625](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombat.cpp#L616)
- **Evidence.** AUTOMATED TESTED. The floating renderer kept six award
  digits from the string `Exp +1234567`.
- **Suggested correction.** Parse the prefix and sign before bounding the
  glyphs. Define how to display the full range accepted by the award field.

### CS-109 — P3: A floating number can outlive its timer after 32-bit wrap

[TMFont3.cpp:302–314](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont3.cpp#L302)
compares current and scheduled timestamps as absolute values before
updating visibility. Expiry also depends on passing that comparison.
[TMFont3.cpp:351–355](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont3.cpp#L351)

- **Trigger and impact.** Let a floating number cross the wrap of the
  32-bit server clock. It can stay hidden and skip expiry until time
  catches up or the scene removes it. [TimerManager.cpp:56–60](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TimerManager.cpp#L56)
- **Evidence.** AUTOMATED TESTED. A number created at `0xffffff00`
  stayed hidden and skipped expiry at `0x345` and `0x1000`.
- **Suggested correction.** Use wrap-safe elapsed time for the short
  start delay and lifetime. Check visibility before and after wrap.

### CS-110 — P3: The 2D item legend overlay skips configured resolutions

The legend draw requires width 1600 before entering its resolution branches.
The 1280, 1024, 800 and 640 branches inside that block cannot run.
[RenderDevicePrimitives.cpp:870–952](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp#L870)

- **Trigger and impact.** Draw a stretched inventory icon with a supported
  legend overlay at 1280 × 720. The base icon draws, but the legend overlay
  is omitted. This path is shared by DX9 and DX11. The grid selects the
  stretch renderer for 2D items and supplies catalog grade or item color.
  [SGridItem.cpp:39–51](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridItem.cpp#L39)
  [SGridItem.cpp:101–132](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridItem.cpp#L101)
- **Evidence.** AUTOMATED TESTED. The current geometry branch with a
  synthetic legend 116 and available atlas submitted one overlay at
  1600 × 900 and zero at 1280 × 720 and 1920 × 1080. The probe counted
  draws before GPU submission. A shipped item's visual result is pending.
- **Suggested correction.** Remove the contradictory width gate. Derive
  an overlay scale from the actual cell outside the documented display presets.

### CS-111 — P3: A failed local install leaves a mixed executable and reporter pair

The script copies and verifies the reporter before copying the client.
It does not restore the reporter when the later copy fails.
[Build-Client.ps1:132–141](../../SOURCE/CLIENT/Build-Client.ps1#L132)

- **Trigger and impact.** Run the authorized local install with destination
  `WYD.exe` locked. The command reports failure after replacing the reporter,
  while the old executable remains installed. The compatibility impact
  depends on the changes in the reporter.
- **Evidence.** AUTOMATED TESTED. The extracted copy block ran against
  isolated text fixtures with a locked destination. SHA-256 showed the
  old executable bytes and the new reporter bytes after the failure.
  The installed client directory was outside the fixture.
- **Suggested correction.** Validate and stage the pair. Restore the
  previous pair if any replacement or verification fails.

### CS-112 — P2: Launcher Start requires a preference rewrite even when the language is saved

The launcher calls `SaveSelection` for each Start click. Save opens a new
temporary file before replacing the preference, even when the existing
preference already equals the selection.
[LanguageExtension.cpp:26–35](../../SOURCE/CLIENT/NativeLauncher/LanguageExtension.cpp#L26)
[LanguageExtension.cpp:44–51](../../SOURCE/CLIENT/NativeLauncher/LanguageExtension.cpp#L44)
[ClientLanguage.h:37–51](../../SOURCE/CLIENT/TMProject748/internal/core/ClientLanguage.h#L37)

- **Trigger and impact.** Click Start with an already saved language when
  the preference cannot be rewritten. The subclass consumes the click
  and never calls the native Start handler. This adds a write requirement
  even when the current command has no preference change.
- **Evidence.** STATICALLY VERIFIED. The failure returns from the subclass
  before its original procedure call. The existing launcher tests cover a
  writable preference and verify that Start reaches the original handler.
  They do not exercise the read-only preference case.
  [LanguageExtensionTests.cpp:48–65](../../SOURCE/CLIENT/NativeLauncher/LanguageExtensionTests.cpp#L48)
- **Suggested correction.** Track unsaved changes. Keep Start available
  when the existing preference or the default already matches.

### CS-113 — P3: Nell's category and page buttons replace their focused elements

Category and page clicks call `render()`. It clears both navigation
containers and creates all buttons again. It does not restore focus.
[PremiumNell.html:78–86](../../SOURCE/CLIENT/TMProject748/Resources/PremiumNell.html#L78)

- **Trigger and impact.** Use the keyboard to activate a category or
  page button. Its focused DOM element is removed, interrupting
  repeated keyboard navigation. Live WebView focus behavior is pending.
- **Evidence.** STATICALLY VERIFIED. The existing page test invokes the
  handlers on mock nodes and checks state. Its node fixture has no
  focus tracking. [PremiumNellPageTests.mjs:10–25](../../SOURCE/CLIENT/TMProject748/tests/PremiumNellPageTests.mjs#L10)
- **Suggested correction.** Update the active button without replacing it,
  or restore focus to the new element that represents the same action.

### CS-114 — P3: An enqueue failure closes the quiz before the answer leaves the client

The click handler hides the panel. Answer creation consumes the active
round, then the void packet helper discards the enqueue result.
[TMFieldScene.cpp:1775–1783](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L1775)
[QuizEventPacket.h:71–79](../../SOURCE/CLIENT/TMProject748/internal/wire/QuizEventPacket.h#L71)
[TMUtil.cpp:41–60](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMUtil.cpp#L41)

- **Trigger and impact.** Select a quiz answer before expiry while the local
  network queue rejects it. The server receives no answer and a second
  click cannot submit during the remaining time.
- **Evidence.** AUTOMATED TESTED. The x86 probe ran the current click,
  answer and send code with a stub queue. It recorded one send attempt,
  zero queued frames, a hidden panel and an inactive round.
- **Suggested correction.** Consume the round after successful enqueue.
  Keep the original deadline and show local send failure on rejection.

### CS-115 — P2: A retryable quiz reward rejection leaves no way to answer again

The client closes its round on enqueue. The server can decline reward
admission while preserving the participant's right to submit again.
Its EN and PT messages tell the player to retry before expiry.
[TMFieldScene.cpp:1775–1783](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L1775)
[critical_persistence_quiz.go:80–89](../../SOURCE/SERVER/internal/game/critical_persistence_quiz.go#L80)
[en.txt:230](../../SOURCE/SERVER/data/content/language/en.txt#L230)
[pt.txt:227](../../SOURCE/SERVER/data/content/language/pt.txt#L227)

- **Trigger and impact.** Submit a correct answer during a retryable
  persistence admission refusal. The server accepts a valid later
  submission, but the client has consumed the round and hidden the panel.
- **Evidence.** AUTOMATED TESTED. The server test retries after the
  earlier write settles. The isolated client probe demonstrates that
  successful enqueue consumes the round before a reply. Static review
  found no retry transition for the busy message. The same challenge
  token is rejected as a duplicate. End-to-end game confirmation is pending.
  [critical_persistence_quiz_test.go:109](../../SOURCE/SERVER/internal/game/critical_persistence_quiz_test.go#L109)
  [QuizEventPacket.h:57–79](../../SOURCE/CLIENT/TMProject748/internal/wire/QuizEventPacket.h#L57)
  [TMFieldSceneEvents.cpp:717–737](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp#L717)
- **Suggested correction.** Use a versioned, token-correlated status for
  confirmed non-admission. Restore the round under its original deadline.
  Preserve the server's exactly-once reward boundary and keep uncertain
  transactions outside the retry path.

### CS-116 — P3: A rejected firework enqueue still changes displayed inventory

The client sends the intent through the void helper and continues with
the local cooldown, sound and inventory changes.
[TMFieldSceneEvents.cpp:287–321](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp#L287)

- **Trigger and impact.** Use a selected premium firework while the local
  queue rejects the frame. The client reduces the stack or clears the slot
  and applies a cooldown. The server receives no request to apply or resync.
  The display stays stale until another authoritative inventory update.
- **Evidence.** AUTOMATED TESTED. The isolated x86 probe used the current
  method with a three-item stack. Rejection left the queued count unchanged,
  reduced the display to two and set the action cooldown. The server's
  resync and persisted success depend on receiving an intent.
  [premium_firework.go:53–83](../../SOURCE/SERVER/internal/game/premium_firework.go#L53)
  [premium_firework.go:110–124](../../SOURCE/SERVER/internal/game/premium_firework.go#L110)
- **Suggested correction.** Keep the drawing and slot on enqueue failure.
  Let the authoritative slot update change the count.

### CS-117 — P3: A long comment can change client settings

The loader parses every fixed-buffer read as a separate logical line.
The remainder of a long comment reaches the setting parser without its
comment marker.
[ClientSettings.h:40–58](../../SOURCE/CLIENT/TMProject748/internal/core/ClientSettings.h#L40)
[ClientSettings.h:108–118](../../SOURCE/CLIENT/TMProject748/internal/core/ClientSettings.h#L108)

- **Trigger and impact.** Load a settings file with a long comment whose
  continuation resembles an option. The application can silently change
  its frame cap, scale or another value the author meant to document.
- **Evidence.** AUTOMATED TESTED. The x86 file-loading probe kept the valid
  focused cap and set the idle cap to 90 from a comment. Its default is 15.
  The existing settings tests cover single-line parsing and omit this
  loader boundary. [ClientSettingsTests.cpp:17–32](../../SOURCE/CLIENT/TMProject748/tests/ClientSettingsTests.cpp#L17)
- **Suggested correction.** Parse one logical line at a time. If a length
  limit applies, discard the entire overlong record before continuing.

### CS-118 — P3: A failed or evicted guild mark waits for an unrelated refresh

The cache checks retry age only when creating a mark binding. Both human
label paths skip creation after the first binding, even after a failed
download or a cache eviction. The completion pump drains existing jobs.
It does not schedule retries for visible guilds.
[TMFieldSceneSocial.cpp:99–121](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSocial.cpp#L99)
[TMFieldSceneSocial.cpp:417–450](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneSocial.cpp#L417)
[TMHumanUI.cpp:878–889](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp#L878)
[TMHumanUI.cpp:1378–1387](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp#L1378)

- **Trigger and impact.** Remain near a guild member after a mark request
  fails. The mark can stay blank past the five-minute delay. If eviction
  replaces its slot, the ownership guard drops the old binding. The
  unchanged loaded flag then prevents a retry in the ordinary label path.
- **Evidence.** STATICALLY VERIFIED. A score update can enter creation
  again, so recovery depends on another event. The prior A05-09 guard
  continues to prevent rendering a different guild's mark. Real download
  recovery and churn remain pending.
  [TMHumanUI.cpp:619–635](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp#L619)
  [TMHumanUI.cpp:1128–1144](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp#L1128)
  [TMHumanPackets.cpp:1392–1406](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L1392)
  [Prior finding A05-09](client748-audit-reconciliation-2026-11-26.md#item-by-item-record)
- **Suggested correction.** Rebind missing or stale visible marks by guild
  identity. Schedule retries by due time and preserve the existing slot
  replacement, deduplication and worker cap.

### CS-119 — P3: The Kingdom War Field portal name stays in English in PT

The portal table stores a fixed English destination. Prompt formatting
uses that destination verbatim inside the selected language's text.
[TMGlobal.h:242–246](../../SOURCE/CLIENT/TMProject748/internal/core/TMGlobal.h#L242)
[TMFieldSceneMovement.cpp:212–223](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp#L212)

- **Trigger and impact.** Open the named prompt for the Kingdom War
  Field cell at (1056, 1724) with PT selected. The destination remains
  English even when the rest of the prompt is localized.
- **Evidence.** STATICALLY VERIFIED. The current attribute asset has
  value 0x11 at that cell, including the portal bit. The prompt uses the
  table record after alignment and state checks. Game display is pending.
  [TMFieldSceneMovement.cpp:108–149](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp#L108)
  [Map provenance](../../DOCS/client/port-748.md#shared-static-route-maps)
- **Suggested correction.** Resolve the destination through the locale
  table with EN fallback. Preserve its coordinates and request behavior.

### CS-120 — P3: Movement prediction can route into blocked high terrain

- **Location.** [BasedefWorld.cpp](../../SOURCE/CLIENT/TMProject748/internal/core/BasedefWorld.cpp#L33) and [Basedef.cpp](../../SOURCE/CLIENT/TMProject748/internal/core/Basedef.cpp#L153).
- **Trigger.** Request movement from walkable upper terrain to an adjacent cell marked blocked.
- **Impact.** The client can queue and predict an invalid step. The authoritative route check rejects it.
- **Evidence.** The local search treats blocked height 127 as a numeric height.
  An isolated x86 probe from current source observed a route from height 126 into that marker.
  The packaged height and attribute maps contain 18 cardinal pairs that meet this condition.
  Local movement consumes the route. The server checks walkability before comparing the slope.
  [Client movement](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMovement.cpp#L248)
  [Server route](../../SOURCE/SERVER/internal/game/security.go#L808)
  [Terrain policy](../../SOURCE/SERVER/internal/model/terrain.go#L78)
- **Suggested correction.** Exclude blocked destinations and blocked corner neighbors before checking the slope. Preserve the route limit and slope policy.
- **Status.** AUTOMATED TESTED in isolation. In-game accessibility and correction timing remain unverified.

### CS-121 — P3: Combat prediction skips the final height transition

- **Location.** [BasedefWorld.cpp](../../SOURCE/CLIENT/TMProject748/internal/core/BasedefWorld.cpp#L289).
- **Trigger.** Use a normal attack across a steep slope on the last step to the target.
- **Impact.** The local check can accept the aim. The authoritative line-of-sight check rejects the attack.
- **Evidence.** Both axis loops stop before the target tile. The isolated x86 probe observed
  accepted local aim across a height change on the last step. The second client helper rejects
  the same fixture. The physical attack caller uses the primary helper. The server checks the
  complete line, including the final transition.
  [Alternate client check](../../SOURCE/CLIENT/TMProject748/internal/core/BasedefWorld.cpp#L442)
  [Client attack](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp#L100)
  [Server attack checks](../../SOURCE/SERVER/internal/game/handlers.go#L2325)
  [Server line of sight](../../SOURCE/SERVER/internal/model/terrain.go#L119)
- **Suggested correction.** Use one client sight traversal that checks each step and the target. Keep the authoritative server rule and test clear, steep and blocked paths.
- **Status.** AUTOMATED TESTED in isolation. In-game feedback remains unverified.

### CS-122 — P3: The Celestial EXP display uses two outdated thresholds

- **Location.** [BasedefTables.h](../../SOURCE/CLIENT/TMProject748/internal/core/BasedefTables.h#L367).
- **Trigger.** View an eligible Celestial character at displayed level 199 or 200.
- **Impact.** The HUD denominator is 20 million EXP too low. The progress band can fill early. Character selection uses the same outdated values for capes that select the Celestial table.
- **Evidence.** A source comparison found differences at milestone indexes 199 and 200.
  The client uses 3,980,000,000 and 4,000,000,000. The server uses 4,000,000,000 and 4,020,000,000.
  The HUD uses the same entries for its progress bar. Server progression retains the higher thresholds.
  [HUD](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L198)
  [Character selection](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharSceneInput.cpp#L766)
  [Server thresholds](../../SOURCE/SERVER/internal/game/progression.go#L52)
- **Suggested correction.** Use the authoritative thresholds in both displays. Add a cross-contract check at the cap boundary. Preserve the EXP wire format.
- **Status.** STATICALLY VERIFIED with a machine comparison of source tables. The server progression test passed. In-game display remains unverified.

### CS-123 — P3: A featured channel row can resolve to the wrong endpoint

- **Location.** [TMSelectServerScene.cpp](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L677).
- **Trigger.** Select a channel from a visible featured group with multiple eligible source groups.
- **Impact.** The login can use another group's endpoint after the player selects the displayed channel.
- **Evidence.** The list derives the channel from the physical group. Selection overwrites that result using the row and total group count. In an isolated three-group fixture, a row for group 2, channel 2 resolved to group 3, channel 1. The shipped-name fixture marks its featured group hidden.
  [List construction](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L568)
  [Endpoint handoff](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L706)
  [Shipped topology check](../../SOURCE/CLIENT/TMProject748/tests/ServerNameAssetTests.cpp#L93)
- **Suggested correction.** Store the physical group and channel with each row. Resolve the endpoint from that metadata and preserve it across status updates.
- **Status.** AUTOMATED TESTED against the production index calculation with fixture endpoints. Login in that topology remains unverified.

### CS-124 — P3: An earlier combine reply can close a different artisan panel

- **Location.** [TMFieldSceneMix.cpp](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMix.cpp#L521).
- **Trigger.** Send a combination request, close its panel, and open another artisan panel before the reply arrives.
- **Impact.** The client can clear the later panel's staged items and release its local cargo locks. The server retains ownership of inventory and crafting results.
- **Evidence.** Submit records no panel identity. The reply handler chooses the active panel, then closes and resets it. The server sends the result with no artisan identity. An isolated handler test submitted from panel 1 and observed panel 2 close.
  [Submission](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMix.cpp#L278)
  [Panel cleanup](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMix.cpp#L106)
  [Manual close](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L747)
  [Server reply](../../SOURCE/SERVER/internal/game/crafting.go#L181)
- **Suggested correction.** Keep one outstanding combination per connection. Bind it to the initiating panel and its generation. Clear pending state on send failure or disconnect.
- **Status.** AUTOMATED TESTED with the production reply handler and stub panels. A delayed reply in gameplay remains unverified.

### CS-125 — P3: Silent authentication leaves login controls disabled

- **Location.** [TMSelectServerScene.cpp](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L776).
- **Trigger.** The transport stays open after send, and the client receives no authentication outcome.
- **Impact.** The waiting message expires. The player must cancel the attempt or wait for a transport event before trying again.
- **Evidence.** Submit disables the controls and shows the message for four seconds. The frame handler enables the controls when pending state is clear. No authentication deadline resolves the pending attempt in the scene.
  [Frame enable condition](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L1074)
  [Pending state](../../SOURCE/CLIENT/TMProject748/internal/application/AccountLoginAttempt.h#L6)
- **Suggested correction.** Apply a bounded authentication deadline. Close the timed-out transport and restore the controls with localized feedback.
- **Status.** STATICALLY VERIFIED for the silent open transport condition. No live endpoint or induced network failure was used.

### CS-126 — P2: Extraction confirmation can act on a replacement item

- **Location.** [TMFieldScene.cpp](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L5015).
- **Trigger.** Open Extraction for a Carry item. The authoritative inventory replaces the slot before confirmation, with a second eligible item in that slot.
- **Impact.** Confirmation can attempt Extraction on the replacement. A successful recipe changes that item. A failed roll can consume it and the catalyst.
- **Evidence.** The prompt names the item but stores only slot and type. The confirm branch checks the slot range and sends that slot. The server evaluates the current item and can apply the recipe to it. Other delayed item actions call `SlotItemConfirmation::Take` before sending.
  [Prompt](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridInput.cpp#L667)
  [Snapshot policy](../../SOURCE/CLIENT/TMProject748/internal/application/SlotItemConfirmation.h#L19)
  [Server recipe](../../SOURCE/SERVER/internal/game/crafting_skills.go#L65)
  [Server settlement](../../SOURCE/SERVER/internal/game/crafting_skills.go#L103)
- **Suggested correction.** Capture the item value and slot when opening the prompt. Invalidate the intent on replacement or cancellation. Verify identity before the skill and craft sends.
- **Status.** STATICALLY VERIFIED for a replaced eligible slot. The existing server Extraction test passed. Inventory replacement during the open client prompt remains unverified in gameplay.

### CS-127 — P3: In-game channel selection can send the wrong channel number

- **Location.** [TMFieldScene.cpp](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L1838).
- **Trigger.** Use the field channel picker in an ordinary server group with a gap between configured channel numbers.
- **Impact.** The transfer can request a different or unavailable channel.
- **Evidence.** The list adds rows only for populated endpoints. The click converts its zero-based row position to a channel number. With channels 1 and 3, the second displayed row queues channel 2. The delayed send passes that value to the server's `srv` command.
  [List construction](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L2371)
  [Delayed request](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L4447)
  [Server dispatch](../../SOURCE/SERVER/internal/game/commands.go#L385)
- **Suggested correction.** Retain the configured channel number with each row. Preserve selection by that identity across refresh and use it for the transfer.
- **Status.** STATICALLY VERIFIED for sparse configuration. No channel transfer or topology change was executed. CS-123 covers the login scene's separate featured-group selection.

### CS-128 — P3: The first mastery button uses a higher cap than the server

- **Location.** [TMFieldScene.cpp](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L3275).
- **Trigger.** At level 200 on a Mortal character with 200 points in the first mastery and an available point, click its plus button.
- **Impact.** The client sends an allocation and omits cap feedback. The server returns the current state, so subsequent clicks can repeat the rejected request.
- **Evidence.** The client uses `3 * (Level + 1) / 2` for this form. The server limits the first branch to 200 even when the level formula is higher. Its rejection sends `UpdateEtc`.
  [Server cap](../../SOURCE/SERVER/internal/game/stats.go#L217)
  [Rejection](../../SOURCE/SERVER/internal/game/handlers.go#L723)
- **Suggested correction.** Match the client eligibility display and feedback to the supported server cap. Keep the authoritative server check and the point wire format.
- **Status.** STATICALLY VERIFIED by source comparison. Three related server mastery tests passed. The in-game repeat-button behavior remains unverified.

### CS-129 — P3: The shop title `all` cannot be confirmed

- **Location.** [TMFieldScene.cpp](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L878).
- **Trigger.** Enter `all` as the town AutoTrade title and confirm.
- **Impact.** The modal stays open and the title cannot proceed to the listing panel.
- **Evidence.** The title prompt selects mode 3. The shared dialog handles `all` before mode dispatch. In mode 3 the shortcut has no amount source, so it leaves the input unchanged and returns.
  [Title prompt](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneTrade.cpp#L473)
  [Title commit](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L1004)
  [Amount shortcut modes](../../SOURCE/CLIENT/TMProject748/internal/application/FieldCoinInputPolicy.h#L86)
- **Suggested correction.** Apply `all` only if the action has an amount source. Let text modes validate and submit the literal title.
- **Status.** STATICALLY VERIFIED. Shop opening with this title remains unverified in gameplay.

### CS-130 — P3: The local `exp` command remains in the chat input after submission

- **Location.** [TMFieldScene.cpp](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L2623).
- **Trigger.** Submit the exact local command `exp`. Press Enter again with the same editable text still present.
- **Impact.** The second submission toggles EXP notices again. The player must clear the completed command before typing a new draft.
- **Evidence.** The branch changes the flag and appends feedback, then returns before clearing the edit. The editable text control dispatches Enter to the listener without removing its contents.
  [Local command mapping](../../SOURCE/CLIENT/TMProject748/internal/application/FieldChatSubmitPolicy.h#L77)
  [Enter dispatch](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SEditableText.cpp#L112)
- **Suggested correction.** Clear the edit after accepting the command and preserve the configured chat focus mode.
- **Status.** STATICALLY VERIFIED. The existing chat contract checks passed. They do not exercise this widget interaction.

### CS-131 — P3: A late Gamble result can drive a newer reel animation

- **Location.** [TMFieldSceneEvents.cpp](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp#L612).
- **Trigger.** A wager reply arrives after the ten-second client timeout and after the client queues another wager in the same session.
- **Impact.** The late result can populate the newer reel and clear its pending state. Its later reply can update the jackpot without presenting the matching reel result. Server balance and payout remain authoritative.
- **Evidence.** Timeout clears the one local pending type. A later submission overwrites it. Reply dispatch consumes whichever type is pending, and the result frame has no wager identity.
  [Timeout](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp#L163)
  [Submit](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L745)
  [Result wire layout](../../SOURCE/CLIENT/TMProject748/internal/wire/GamblePacket.h#L40)
- **Suggested correction.** Correlate completion with the submitted wager. For the legacy frame, require a definitive outcome before accepting another wager on that session.
- **Status.** STATICALLY VERIFIED for the stated late-reply ordering. Server economic behavior and live latency were outside this check.

### CS-132 — P2: Native DX11 builds validate the wrong crash reporter path

**STATICALLY VERIFIED.** `Build-Client.ps1` computes `$reporter` from the normal `build\TMProject748\<Configuration>` artifact before the `-NativeDx11` branch changes `$artifact` to `build\dx11\terrain-live\<Configuration>`. The native build therefore checks and hashes a reporter from the normal output directory. `WerCrashReporter.vcxproj` always writes that normal directory, so the native executable and reporter are not paired by the script. A stale reporter can satisfy the check or the check can fail on a clean build. Compute the reporter path after selecting the artifact, or pass the native output directory to the reporter project and verify both hashes.
[Build script](../../SOURCE/CLIENT/Build-Client.ps1#L40)
[Native artifact branch](../../SOURCE/CLIENT/Build-Client.ps1#L42)
[Reporter output](../../SOURCE/CLIENT/TMProject748/WerCrashReporter.vcxproj#L11)

### CS-133 — P2: The native build compiles the field-scene regression without running it

**STATICALLY VERIFIED.** The `-NativeDx11` gate builds `D3D11FieldSceneTests` and `D3D11RenderTests`, then invokes only `D3D11RenderTests.exe`. The field-scene test contains the integrated terrain, animation, HUD and resource lifecycle comparison. A change can therefore pass the native build gate without executing the broader scene regression. Run the field-scene executable on the selected adapter, or mark its result as a required separate gate before accepting the candidate.
[Native test loop](../../SOURCE/CLIENT/Build-Client.ps1#L103)
[Only executed test](../../SOURCE/CLIENT/Build-Client.ps1#L110)
[Field-scene coverage](../../SOURCE/CLIENT/TMProject748/tests/D3D11FieldSceneTests.cpp#L1656)

## Maintenance and follow-up leads

- **CM-001, maintenance.** Native lighting, blending, depth, material and
  viewport code uses `d3d9types.h` and the legacy general render-state array.
  DX9 API calls and `d3d9.lib` belong to the reference build. Keep the API
  dependency and the shared type dependency distinct. Migrate each remaining
  native consumer to a typed state and retain the asset formats.
  [Native material and state](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L79)
  [Build condition](../../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj#L79)
  [DX11 migration evidence](../../DOCS/client/performance-and-visuals-plan.md#foliage-alpha-per-draw)
- **CL-001, performance lead.** Native UI and mesh texture lookups retry
  absent or failed loads at the next draw. A persistent asset failure can
  repeat file or decode work while visible. Measure invocation count and
  time on a damaged-resource fixture before assigning a performance severity.
  If needed, add bounded retries and preserve reload and recovery.
  [UI lookup](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L271)
  [Mesh lookup](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L406)
- **CL-002, existing transport gap (A18-03).** The generation guards deferred
  callbacks after enqueue. Initial dispatch still identifies WinSock
  notifications by handle and connect state. Close/reconnect with a reused
  handle and an already posted connect event is not proven safe. Current
  tests cover stale read, write and close during connection. Engineering a
  distinct notification identity is a candidate if the remaining case is
  reproduced or demonstrated by the WinSock contract.
  [Dispatch](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/CPSock.cpp#L529)
  [November reconciliation](client748-audit-reconciliation-2026-11-26.md#item-by-item-record)
- **CM-002, maintenance.** `GetNodeByID` treats heterogeneous sibling
  nodes as `TMScene`. Its only caller is the unused ID-based delete overload.
  Verify any external consumer, then remove the unused pair or traverse
  through `TreeNode`.
  [Lookup](../../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L459)
- **CM-003, maintenance.** The resource ID loader ignores the whole-array
  read result. The shipped `UI/RC.bin` contains 2,048 complete records and
  the buffer can hold 2,560. Its records have terminated names and the
  unused tail is zeroed. No live lookup caller was found. Confirm whether
  the path can be removed before changing the shipped format.
  [Loader](../../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L942)
- **CL-003, DX9 initialization lead.** The initial desktop-mode queries
  continue with their output after an unchecked failure. Adapter enumeration
  also ignores the status of identifier and mode queries before using their
  output. Mode reset checks its result. The calls use enumerated ordinals.
  No failing query was observed. Verify the error paths before assigning
  runtime severity. The DX11 build excludes the enumeration source.
  [Initial mode selection (D3DDevice.cpp:432)](../../references/client748/dx9-retired/runtime-branches.zip)
  [Mode enumeration (D3DEnumeration.cpp:325)](../../references/client748/dx9-retired/runtime-branches.zip)
  [Build condition](../../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj#L504)
  [Mode reset](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.cpp#L444)
- **CM-004, maintenance.** The legacy BGM converter uses fixed output
  and temporary names for tracks 13 and 14. The manager destructor deletes
  the output paths regardless of which client created them. The reviewed
  login and field callers request only tracks 0 through 12. Verify whether
  any consumer needs the legacy tracks before removing or isolating them.
  [Conversion and publication](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp#L75)
  [Shutdown cleanup](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/DirShow.cpp#L234)
- **CM-005, maintenance.** Several refinement projections in the selection
  preview test `Legend == 4` after an earlier condition already accepts 4
  at the same refinement level. Recover the intended 7.48 mapping before
  changing the visible color. Preserve the active result if the extra
  branches are obsolete.
  [Preview refinement](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp#L831)
- **CL-004, legacy transfer lead.** The transfer and rename emitters
  enter the waiting state after a local queue rejection. Only a reply or
  reset leaves that state. The current Go handler returns unavailable.
  No issuer of the selection transfer prompt was found in the Go sources
  reviewed. Verify reachability before assigning gameplay severity.
  [Send and wait](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharSceneInput.cpp#L273)
  [Controls during the wait](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScene.cpp#L402)
  [Server rejection](../../SOURCE/SERVER/internal/game/character_session.go#L224)
- **CM-006, maintenance.** The object record validator uses
  `ObjectFileRecordSize`. The loader copies that size, then maintains a
  second cursor rule through increments in individual type branches.
  The reviewed branches agree. Advance by the validated record size once
  and keep materialization responsible for the object type alone.
  [Record size](../../SOURCE/CLIENT/TMProject748/internal/render/world/objects/ObjectFileRecordLayout.h#L10)
  [Loader cursor](../../SOURCE/CLIENT/TMProject748/internal/render/world/objects/TMObjectContainer.cpp#L121)
- **CL-005, color parity lead.** Static dungeon objects and animated trees
  add the red terrain-light term to green and blue emissive channels.
  The older C-09 review already identified the static path. Verify native
  material values on colored terrain before changing the two expressions.
  [Static objects](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMObject.cpp#L144)
  [Trees](../../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMTree.cpp#L110)
  [Earlier C-09 disposition](client748-audit-reconciliation-2026-11-26.md#item-by-item-record)
- **CM-007, maintenance.** `MouseClick_NPC` tests the merchant class 3
  twice. The first branch always returns, so the second shop request
  is unreachable. Keep the skill-master path when removing the duplicate.
  [Duplicate branch](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L544)
- **CM-008, maintenance.** The only `MobStop` call requires a nonzero
  `m_dwLastMouseDownTime`. The current source initializes it to zero.
  Check the intended release behavior before reconnecting or removing
  this path. It also ignores the stop packet enqueue result.
  [Caller](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L465)
  [Initialization](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L127)
  [Stop send](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneMovement.cpp#L423)
- **CL-006, merchant presentation lead.** The ordinary shop click sets
  the alternate price mode for two appearance pairs and immediately
  resets it. The item tooltip still branches on that mode. Confirm the
  role and currency in current merchant data before changing a label.
  [Mode selection](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInput.cpp#L520)
  [Price formatting](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L946)
- **CM-009, maintenance.** Attack receive dispatch repeats the opcode
  capacity check inside loops already bounded by `AttackTargetCapacity`.
  Targeted and ground paths also use different big-pool units by design
  in the current fixtures. Keep those units explicit when sharing handler
  code. Preserve frame limits and separate state updates from visual culls.
  [Opcode capacity](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L206)
  [HP projection policies](../../SOURCE/CLIENT/TMProject748/internal/application/AttackTargetState.h#L49)
- **CL-007, skill 114 visual lead (A03-10).** The branch loads the target
  position and immediately replaces it with `vecStart`. The first
  Judgement and Freeze effects use the zero-initialized anchor. Later
  targets can inherit the preceding arrow start. Identify a supported
  issuer and verify the intended visual anchor before changing it.
  [Effect placement](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L2436)
- **CM-010, maintenance.** The two client Iron Spear scans stop at the
  last actor's null sibling link before evaluating that actor. The Go
  server selects the secondary target independently. Keep gameplay damage
  separate from the client's nomination and local prediction when
  removing the duplicate scans.
  [Click attack scan](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp#L244)
  [Automatic attack scan](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanCombat.cpp#L1246)
  [Server selection](../../SOURCE/SERVER/internal/game/handlers.go#L2438)
- **CM-011, maintenance (A16-11).** The removal handler checks for type 3
  in a branch that still requires `m_nWillDie == -1`. Type 3 therefore
  follows the portal path. The saved native trace also uses that path.
  Remove the unreachable condition only if the two paths retain that behavior.
  [Removal branch](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L746)
  [Prior disposition](client748-audit-reconciliation-2026-11-26.md)
- **CL-008, damage-number lead.** The negative 0x18A branch creates a typed
  number with empty text. The number constructor then has no glyphs.
  The current server producer sends only Aura of Life healing on 0x18A.
  Verify a supported negative-delta producer before classifying this as
  a current gameplay defect. Preserve the calculated heal number.
  [Signed delta branch](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L1716)
  [Number glyph input](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/TMFont3.cpp#L58)
  [Server payload](../../SOURCE/SERVER/internal/wire/source_client.go#L265)

- **CM-012, maintenance.** The mounted walk path computes a mount interval,
  then overwrites it with the scaled rider interval. The other actor path
  replaces its computed move intervals with animation table values after
  clip selection. The early return on repeated clips can preserve some of
  the earlier writes. Identify the intended cadence and preserve that
  return behavior before consolidating these assignments.
  [Mounted walk](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAnimation.cpp#L229)
  [Table overwrite](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAnimation.cpp#L398)
  [Clip selection](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp#L755)
- **CL-009, legacy movement lead.** The special displacement path samples
  an unbounded blend on the first frame after its two-second interval.
  That frame can overshoot before the actor returns to the destination.
  The current Go source search found no sender for that legacy action
  variant. Confirm a supported producer before treating this as a live
  regression. If supported, clamp the blend before applying the position.
  [Legacy dispatch](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L59)
  [Displacement blend](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp#L1730)

- **CM-013, maintenance.** The outer Golem condition requires a zero
  FaceSkin. Inside it, an alternate particle setup and color require
  FaceSkin 2. Those branches cannot run. Check the supported model
  variants before retaining or removing the alternate setup. The heal
  dispatch also computes distinct values for two skills but constructs
  the same heal variant for both. Establish the intended presentation
  before treating those values as arguments.
  [Golem gates](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L3209)
  [Heal dispatch](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanEffects.cpp#L1531)
- **CL-010, DX9 state scope.** The default-blend ground plane selects
  stage-0 alpha modulation and leaves it selected. The DX11 route
  supplies an explicit effect style. Identify a DX9 draw that inherits
  this state before reporting a visual defect or changing the reference.
  [Native effect style](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard2.cpp#L62)
  [DX9 stage write and cleanup](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard2.cpp#L79)

- **CM-014, renderer maintenance.** The native skin effect still sets
  legacy render-state values before drawing its skin. The native rotating
  mesh and common-actor mesh also consume inherited cull or material state.
  DX9 texture-stage setters in these paths are compile-time reference
  code. Move the remaining draw properties into the explicit per-draw
  interface when these consumers migrate. Check highlight and skin blend
  parity together with state isolation.
  [Skin effect render state](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSkinMesh.cpp#L190)
  [Rotating mesh style](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectMeshRotate.cpp#L119)
  [Common actor style](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanRender.cpp#L368)
- **CM-015, UI maintenance.** The two actor label projections duplicate
  the visibility and placement rules. They diverge for name-label
  toggling and the optional mount HUD is written by every actor if bound.
  The current field constructor leaves those HUD references empty and
  the reviewed initializers do not bind them. The progress bar reset
  method makes no state change. Treat these as maintenance until the
  supported display and scene reset requirements are established.
  [Animated labels](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp#L408)
  [Common mesh labels](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanUI.cpp#L915)
  [Optional field controls](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L459)
  [Progress reset](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SProgressBar.cpp#L169)

- **CM-016, mount appearance maintenance.** Legacy selector 73 writes
  scales 1.60 and 1.10 in the same branch. Only 1.10 reaches the mesh.
  Preserve the effective value when removing the unused assignment.
  Keep the full-ID selector precedence and test the legacy byte fallback
  before consolidating the two selectors.
  [Legacy case](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMounts.cpp#L925)
  [Packet selection](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L1188)

- **CM-017, ambient and gate render state.** Fish, butterfly and ship
  still set legacy state values around shared skin draws. The reference
  gate enables a texture stage before drawing its halves and only
  clears it on the common exit. Missing mesh and hidden fixture
  returns can skip that exit. Its opaque guard restores blend enable
  only. Use explicit skin draw state and cover both successful and
  short-circuited paths as the callers migrate.
  [Ship blend](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMShip.cpp#L50)
  [Fish alpha](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMFish.cpp#L53)
  [Butterfly alpha and depth](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMButterFly.cpp#L127)
  [Gate overlay and exits](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMGate.cpp#L186)
  [Opaque guard](../../references/client748/dx9-retired/graphics-helpers.zip)

- **CM-018, render state ownership.** DX9 orbiting arrows change scale
  on the cached mesh. Standard arrows share one of these mesh IDs.
  DX11 uses explicit per-draw scale for the orbit. Refined ground
  items still attenuate their stored material during each draw in
  both builds. The normal loop updates the material before drawing
  visible items. Keep cached geometry and frame material immutable
  during draw. Review repeats of the same item draw and transitions
  between orbiting and standard arrows when comparing against DX9.
  [Shared arrow asset](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp#L152)
  [Arrow scale](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMArrow.cpp#L277)
  [Ground item material](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMItem.cpp#L515)
  [Frame order](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/NewApp.cpp#L613)
- **CM-019, item rule projections.** The equip validator and tooltip
  requirement helper maintain near-duplicate rules. Both calculate
  a weapon division that always yields zero. The tooltip text has a
  third off-hand calculation. The server preserves the reachable
  130 percent behavior and documents the unreachable legacy branch.
  Consolidate through one requirement query when changing this flow.
  Keep independent checks for server authorization and text display.
  [Client equip rule](../../SOURCE/CLIENT/TMProject748/internal/core/BasedefItems.cpp#L575)
  [Requirement helper](../../SOURCE/CLIENT/TMProject748/internal/core/BasedefItems.cpp#L717)
  [Tooltip projection](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L1520)
  [Server native rule record](../../SOURCE/SERVER/internal/game/equipment.go#L637)

- **CM-020, inventory projection.** Equipment binding and the swap,
  drop and item-snapshot consumers repeat the slot-to-control table.
  They also repeat the interaction alias cleanup with different
  call orders. Share an equipment control lookup and the release
  operation when changing these flows. Maintain the distinct face,
  hidden slots, optional geometry and cache updates.
  [Initial binding](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventory.cpp#L137)
  [Confirmed drop](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp#L45)
  [Swap projection](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneInventoryPackets.cpp#L278)
  [Slot snapshot](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanPackets.cpp#L859)
  [Existing trade release](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneTrade.cpp#L43)

- **CM-021, UI list construction.** Each draw submission scans all
  existing nodes to reject duplicates, then scans the target layer
  again before appending. Continuous frames pay the same cost.
  The isolated same-layer probe measured 16,256 link reads for 128
  nodes and 261,632 for 512 nodes. Preserve uniqueness and order
  using frame-local membership and the existing tail pointer.
  Frame-time impact in game remains unmeasured.
  [Submission bridge](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SControlBase.cpp#L243)
  [Duplicate scans](../../SOURCE/CLIENT/TMProject748/internal/ui/RenderControlList.h#L59)
  [Per-frame submission](../../SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp#L330)
- **CM-022, grid insertion policy.** The free-cell query checks
  occupancy and uses column-first order. The insert-in-empty helper
  appends in row-first order without checking occupancy. Its current
  learned-skill caller empties the grid first. State this precondition
  or centralize a free-cell policy before adding another caller.
  Keep deliberate overlap in the general insertion operation.
  [Insert-in-empty and query](../../SOURCE/CLIENT/TMProject748/internal/ui/SGrid.cpp#L577)
  [Current caller empties the slot](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneUI.cpp#L508)
- **CM-023, skill-tooltip asset bounds.** The spell loader copies
  attributes from accepted table layouts. The consumer uses the
  maximum attribute as a six-entry caption index. All 104 decoded
  rows of the current SkillData have values in range. Check the
  caption index at the consumer or reject out-of-domain attributes
  on load before relying on editable data.
  [Spell attribute source](../../SOURCE/CLIENT/TMProject748/internal/core/WYD748Assets.cpp#L244)
  [Caption lookup](../../SOURCE/CLIENT/TMProject748/internal/ui/SGridTooltip.cpp#L1227)

- **CM-024, inactive checkbox input path.** The checkbox records the
  hit result but toggles and returns handled on every forwarded left
  press. The reviewed server, character and field layouts contain no
  checkbox records. Verify reachability in any alternate layout before
  assigning gameplay severity. Gate a toggle on the hit and enabled
  state if the loader keeps this control.
  [Checkbox mouse event](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SCheckBox.cpp#L20)
  [Checkbox resource loader](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSceneResources.cpp#L621)
- **CM-025, unused horizontal scrollbar path.** The constructor reads
  the bar size before initialization for nonzero styles. All current
  construction sites pass vertical style. Remove unused orientation
  support or initialize and exercise its geometry and input first.
  [Horizontal construction](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SScrollBar.cpp#L54)
  [Vertical callers](../../SOURCE/CLIENT/TMProject748/internal/ui/controls/SListBox.cpp#L222)
- **CM-026, IME conversion status.** The conversion writers read
  uninitialized locals if the IME leaves the output parameters unset.
  Win32 only sets those modes if the IME supports them. Guard both
  paths on a successful query and defined output. Current focus
  targets request alphanumeric mode. Runtime support varies by IME.
  [Conversion callers](../../SOURCE/CLIENT/TMProject748/internal/core/EventTranslator.cpp#L130)
  [Microsoft conversion-status contract](https://learn.microsoft.com/en-us/windows/win32/api/imm/nf-imm-immgetconversionstatus)

- **CM-027, quadratic item overlay validation.** The wide item loader
  scans all preceding staged entries for every input row. The shipped
  file is six lines, so current startup cost remains limited. If the
  overlay grows, stage the latest item state by index. Preserve ordered
  overwrites and validate every row before publishing changes.
  [Overlay staging](../../SOURCE/CLIENT/TMProject748/internal/core/WYD748Assets.cpp#L585)

- **CM-028, unused DirectSound sample paths.** The streaming and
  in-memory creation entry points return E_NOTIMPL. No active client
  caller constructs a streaming sound. Its buffer write path has an
  unbalanced failure exit. Remove the unused paths or fix buffer
  ownership before wiring a caller. The active WAV effects path uses
  DirectSound and WinMM independently of the graphics backend.
  [Creation stubs](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/dsutil.cpp#L245)

- **CM-029, unused DX9 render targets.** The original post-processing
  restore routine has no active source caller. It still compiles with
  the DX9 texture manager. Target creation ignores surface acquisition
  results. Remove the unused path with its DX9 members or validate
  every acquisition before wiring a caller.
  [Restore entry point](../../SOURCE/CLIENT/TMProject748/internal/render/resources/TextureManager.cpp#L264)
  [Surface acquisition](../../SOURCE/CLIENT/TMProject748/internal/render/resources/TextureManager.cpp#L1245)

- **CM-030, frame attachment ownership.** The final frame owns the mesh
  assigned to its slot. Restore assigns a raw pointer to that slot in
  two branches. A second part on one frame overwrites the first pointer.
  The baseline asset scan found no collisions among sampled default
  parts. Define whether to reject duplicates or support multiple parts
  before accepting new mesh sets. Check the attached slot and both
  destruction paths.
  [Frame assignment](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp#L423)
  [Frame destruction](../../SOURCE/CLIENT/TMProject748/internal/core/CFrame.cpp#L21)

- **CM-031, shared math still exposes DX9 declarations.** The projected
  viewport, matrix base, vector base and packed color types come from
  d3d9types.h. The local implementation uses SDK DirectXMath and adds
  no D3DX runtime call. Use size-checked client types if the remaining
  DX9 header dependency is retired. Keep binary layout tests at the
  historical asset boundary.
  [Source dependency](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderMath.h#L4)
  [Math implementation](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderMath.cpp#L4)

- **CM-032, weapon effects still mix per-draw and shared state.**
  [TMEffectSWSwing.cpp:203](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L203)
  computes a rotation that both backends discard. DX9 writes its tint and
  texture into the shared mesh at
  [TMEffectSWSwing.cpp:247](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L247).
  [TMSkillDoubleSwing.cpp:154](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillDoubleSwing.cpp#L154)
  still sets scale on the cache entry in both backends. Pass per-draw
  parameters directly and confirm any visual rotation change separately.
- **CM-033, legacy costume names depend on repeated prefixes.**
  [TMSkinMeshCostumes.cpp:133](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMeshCostumes.cpp#L133)
  tests the same prefix in consecutive branches. Its first branch already
  handles that prefix. Keep the observed mapping when making the branches
  explicit. Validate any intended visual change with the six body parts.
- **CM-034, scene siblings retain raw lifetime dependencies.**
  [TMSkillDoubleSwing.cpp:73](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillDoubleSwing.cpp#L73)
  adds its auxiliary effects to the same scene container.
  Its destructor requests their removal. The current prepend order puts the
  main effect first. Preserve that order or transfer disposal to a single
  owner before changing the scene traversal. The dormant light setter at
  [TMEffectBillBoard.cpp:601](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectBillBoard.cpp#L601)
  mixes direct deletion with scene attachment and deserves the same review
  before reuse.

- **CM-035, mesh effect culling and drawing use different state.**
  [TMEffectMesh.cpp:415](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectMesh.cpp#L415)
  reads the mesh cache scale during visibility checks. Line 213 assigns
  the current instance's scale later during drawing. Scrolling also
  changes shared UV state once per draw. Move scale and UV phase into
  per-instance parameters. Use conservative transformed bounds during
  culling. Review the repeated mesh lookups in
  [TMEffectCharge.cpp:103](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectCharge.cpp#L103)
  and DX9 dust state changes in
  [TMEffectDust.cpp:309](../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectDust.cpp#L309)
  with the same ownership rules.

- **CM-036, one permanent Judgement child lacks a disposal owner.**
  [TMSelectCharScenePackets.cpp:24–45](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectCharScenePackets.cpp#L24)
  can create type 1 on the 0x3B4 route. The mesh at
  [TMSkillJudgement.cpp:218–227](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillJudgement.cpp#L218)
  receives an unlimited lifetime. The 300 ms controller removes its
  billboard children and does not hold the mesh. Repeated calls in one
  selection scene can therefore accumulate meshes until scene cleanup.
  No corresponding producer was found in the current Go server. Verify
  the intended display duration before reuse, then retain one owner for
  the slot or set a finite child lifetime.
- **CM-037, fire particle colors are overwritten before use.**
  [TMSkillFire.cpp:169–191](../../SOURCE/CLIENT/TMProject748/internal/render/effects/skills/TMSkillFire.cpp#L169)
  sets colors for four variants and replaces each one with the caller's
  color before attachment. Make the current override explicit. Verify
  the intended tint before changing the selected color.

- **CM-038, camera queries update shared state.**
  [TMCamera.cpp:251–267](../../SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.cpp#L251)
  updates visual keys and water state inside a getter. The same method
  changes the mount and seated offsets at
  [line 275](../../SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.cpp#L275).
  The renderer and the night sky call it separately. Compute the pose and
  culling keys once per frame before making read-only queries. Preserve
  the current mount and seated offsets.
- **CM-039, legacy drawing state remains in sky and house paths.**
  [TMSky.cpp:188–212](../../SOURCE/CLIENT/TMProject748/internal/render/world/sky/TMSky.cpp#L188)
  can leave DX9 state altered after a failed mesh lookup. DX11 submits a
  pass-local tint but still uses the cache entry for the weather texture.
  [TMHouse.cpp:234–261](../../SOURCE/CLIENT/TMProject748/internal/render/world/terrain/TMHouse.cpp#L234)
  updates shared material before checking the water mesh in both backends.
  Resolve the mesh before state changes. Pass sky texture and waterfall
  material with the draw. Render-state effects on the following object
  remain unverified.

- **CM-040, optional DX9 performance hooks share device-lifetime state.**
  The trace retains a non-owning device pointer and up to eight saved
  vtables. An unrecognized table can use the fallback from another
  table. DX9 recreation coordinates pause, release and reinstall.
  Use explicit attach and detach ownership if the DX9 baseline still
  needs these counters. No failure in the supported lifecycle was observed.
  The native DX11 configuration excludes this hook.
  [PerfTrace.cpp:110–123](../../SOURCE/CLIENT/TMProject748/internal/platform/diagnostics/PerfTrace.cpp#L110)
  [PerfTrace.cpp:349–353](../../SOURCE/CLIENT/TMProject748/internal/platform/diagnostics/PerfTrace.cpp#L349)
  [D3DDevice.cpp:794–878](../../references/client748/dx9-retired/runtime-branches.zip)
  [TMProject748.vcxproj:485](../../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj#L485)
- **CM-041, WER registration leaves a per-user entry tied to the reporter path.**
  The module registers an absolute path. Teardown unregisters the
  process callback. The test restores the per-user key separately.
  Define registration ownership and rollback for candidate paths and
  concurrent clients. Registry state was verified by code review.
  [WerCrashCapture.h:37–57](../../SOURCE/CLIENT/TMProject748/internal/platform/diagnostics/WerCrashCapture.h#L37)
  [CrashCaptureTests.cpp:20–47](../../SOURCE/CLIENT/TMProject748/tests/CrashCaptureTests.cpp#L20)
- **CM-042, DX9 sprite draw failures stop at the wrapper.**
  State setup results are ignored. The primitive callers discard the
  draw and restore result. Preserve the first actionable failure and
  invalidate cached state when restoration fails. The DX11 product target
  excludes this wrapper and the DX9 shader implementation. Hardware
  failure behavior remains unverified.
  [Sprite9.cpp:33–65](../../references/client748/dx9-retired/field-comparison.zip)
  [RenderDevicePrimitives.cpp:45](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp#L45)
  [RenderDevicePrimitives.cpp:403](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp#L403)
  [TMProject748.vcxproj:532–539](../../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj#L532)

- **CM-043, the imported SDK helper retains unused code next to the DX9 enumerator.**
  No source caller was found for the SDK registry readers. They return
  failure after a successful query and inspect the type on the error
  path. The sample array also lacks an owning copy contract and index
  guards in its generic operations. DX9 enumeration still uses the
  array with its own counts. The native DX11 target excludes both
  implementation files. Limit the DX9 baseline to the required calls
  and use typed containers when changing its enumerator.
  [DXUtil.cpp:149–168](../../references/client748/dx9-retired/final-test-and-asset-retirement.zip)
  [DXUtil.cpp:934–1012](../../references/client748/dx9-retired/final-test-and-asset-retirement.zip)
  [DXUtil.h:124–142](../../references/client748/dx9-retired/final-test-and-asset-retirement.zip)
  [D3DEnumeration.cpp:286–351](../../references/client748/dx9-retired/runtime-branches.zip)
  [TMProject748.vcxproj:504–514](../../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj#L504)
- **CM-044, WebView handler installation errors are ignored.**
  The host proceeds to navigation even if required navigation, message
  or failure handlers could not register. A message handler failure
  would reach the generic readiness timeout. Check registration results,
  report the failing stage, and keep the browser hidden on failure.
  No COM registration failure was observed in this batch.
  [PremiumNellWindow.cpp:263–350](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/PremiumNellWindow.cpp#L263)
  [PremiumNellWindow.cpp:376–387](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/PremiumNellWindow.cpp#L376)

- **CM-045, WarInfo retains two unreachable legacy sizes.**
  The dispatcher admits the complete 24-byte snapshot. The scene handler
  still contains 16-byte and 20-byte mutations. The server emits the
  complete shape. Keep a single complete update in the active handler.
  [ReceivedPacketDispatch.h:110](../../SOURCE/CLIENT/TMProject748/internal/wire/ReceivedPacketDispatch.h#L110)
  [TMFieldSceneEvents.cpp:540–562](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp#L540)
  [codec.go:667–676](../../SOURCE/SERVER/internal/wire/codec.go#L667)
  [war_info_test.go:23](../../SOURCE/SERVER/internal/wire/war_info_test.go#L23)
- **CM-046, each Drop List item page rebuilds the same name filter.**
  Previous and Next rebuild the mask by normalizing the item names and
  checking IDs against the same query. Measure the frame cost before
  tuning. A cache can reuse the mask while the query and catalog stay valid.
  No game performance capture ran in this batch.
  [TMFieldSceneDropList.cpp:147–166](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneDropList.cpp#L147)
  [TMFieldSceneDropList.cpp:196–200](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneDropList.cpp#L196)
  [DropSearchText.h:7–28](../../SOURCE/CLIENT/TMProject748/internal/application/DropSearchText.h#L7)

- **CM-047, the compiled demo state always fails initialization.**
  No active caller selects the demo state. Its constructor leaves
  unused fields uninitialized and its initialization returns failure.
  The object manager handles that failure by closing the client. Keep
  unsupported states out of the active selector or implement the state
  after establishing its 7.48 contract.
  [TMDemoScene.cpp:4–19](../../SOURCE/CLIENT/TMProject748/scenes/demo/TMDemoScene.cpp#L4)
  [TMDemoScene.h:29–44](../../SOURCE/CLIENT/TMProject748/scenes/demo/TMDemoScene.h#L29)
  [ObjectManager.cpp:810–829](../../SOURCE/CLIENT/TMProject748/internal/core/ObjectManager.cpp#L810)

### CM-048 — Assert the shared attack prefix on each packet variant

The three layouts currently agree. Only the multi-target type has field
offset assertions. The smaller types have size and capacity checks. Direct
single-target senders use the small type in resurrection and selling.
A field reorder that preserves size could evade the current guards.
Use the same offset checks for every variant and keep the wire layout.
[Packet types](../../SOURCE/CLIENT/TMProject748/internal/core/BasedefPackets.h#L485)
[ABI checks](../../SOURCE/CLIENT/TMProject748/internal/core/BasedefPackets.h#L642)
[Direct single-target sender](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L4394)

### CM-049 — World draws bind the same sampler slots twice

Both world mesh paths and the terrain path prepare a sampler pair.
Their shared pass binder first sets general samplers in slots 0 and 1.
The callers immediately replace those samplers before drawing.
Supply the final pair to the binder once. Preserve the front and overlay
mip rules. The extra API call is confirmed. Its frame-time cost is unmeasured.
[World mesh](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L497)
[World stream](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L563)
[Terrain](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L645)
[Pass binding](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/TexturedDraw11.cpp#L785)

### CM-050 — Record which scene owns the repeated control IDs

The resource header has 15 values with two names each.
Active aliases include ID 312 for the server selection logo and field
auto-target dispatch. These callers use different scene layouts.
Keep the current IDs and record their scene ownership where declared.
Check the expected control type when adapting a layout. The shared lookup
returns the first live exact match before translating aliases.
No same-scene collision was established by this review.
[Resource identifiers](../../SOURCE/CLIENT/TMProject748/internal/core/ResourceControl.h#L341)
[Server selection](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L132)
[Field dispatch](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L1502)
[Control lookup](../../SOURCE/CLIENT/TMProject748/internal/ui/SControlContainer.cpp#L369)

### CM-051 — Separate dormant demo actors from the active camera

The server-selection actor loader initializes its file pointer to null.
All file openings are commented out. Scene initialization also fixes the
demo type to 2. The scene still starts the camera. Remove the dormant
actor path after confirming ownership, or restore it with a bounded reader.
[Scene mode](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L250)
[Dormant loader](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L1098)
[Active camera](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMSelectServerScene.cpp#L1263)

### CM-052 — Isolate the config test fixture by run

The config suite creates and removes `config-test.txt` next to the test
executable. Parallel runs from the same output directory can overwrite or
remove each other's input. Use a per-run fixture directory and scope cleanup.
The language suite already uses a process-specific path.
[Config fixture](../../SOURCE/CLIENT/TMProject748/tests/ClientConfigAssetTests.cpp#L10)
[Language fixture](../../SOURCE/CLIENT/TMProject748/tests/ClientLanguageAssetTests.cpp#L54)

### CM-053 — Retire duplicate and dormant field scene branches

`OnCompatFieldControl` consumes all four older C.C. button IDs before
the main handler repeats their logic. The duplicate implementations have
already diverged in their threshold handling. The field core also contains
an uncalled grid-allocation helper and a commented WinINet guild-mark worker.
Keep one handler for each control and remove the dormant helpers with their
unused state after checking references. The current guild-mark worker has a
separate owner.
[Earlier dispatch](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L697)
[Repeated button cases](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L1368)
[Active cases](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L2233)
[Commented worker](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScene.cpp#L5136)

### CM-054 — Native DX11 source still exposes Direct3D 9 ABI types

The native candidate excludes D3D9 implementation units and the precompiled header excludes `d3d9.h`, but shared renderer interfaces still carry `D3DLIGHT9`, `D3DVIEWPORT9` and D3DX-compatible matrix types into the DX11 path. This is a maintenance coupling and keeps legacy type definitions in the native source boundary. Move the shared lighting, viewport and math contracts to renderer-neutral types after the native consumers no longer require the legacy ABI.
[Render device boundary](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderDevice.h#L38)
[DX11 renderer boundary](../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.h#L110)
[Compatibility math types](../../SOURCE/CLIENT/TMProject748/internal/platform/windows/RenderMath.h#L4)

### CM-055 — The compatibility target is intentionally a D3D9-through-DX11 path

`WydDx11Compatibility=true` names an output `WYD-DX11-Compat`, loads a compatibility `D3D9.dll`, links `d3d9.lib`, and retains the DX9 source set. This is a valid historical comparison route documented in the performance plan, but it is not the native DX11 candidate. Keep the target label and release reports explicit so a compatibility result cannot be used as native-DX11 evidence.
[Compatibility target](../../SOURCE/CLIENT/TMProject748/TMProject748.vcxproj#L69)
[Compatibility loader (D3DDevice.cpp:18)](../../references/client748/dx9-retired/runtime-branches.zip)
[Historical classification](../../DOCS/client/performance-and-visuals-plan.md#remaining-dx11-port-work)

## Batch 01 coverage

Paths are relative to `SOURCE/CLIENT/TMProject748/`. Each row records reviewed
physical lines and the working-tree SHA-256. Larger files use contiguous ranges
for the main execution stages.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| DirectXTex.targets | 1–15 | `b995bfa5b8a03761d3bd5a37c8e0aaf6aceb030dccd3b89ef307b1cb95aea182` | Provision and link conditions. |
| internal/app/scenes/NewAppWindow.cpp | 1–77, 78–388, 389–491, 492–539, 540–597 | `9c8036ff0e3a58856087150a0193bef0da70cbe4127f8944d02a77b90ac2f3fe` | Borderless mode, input, activation, IME, receive and shutdown. CS-002. |
| internal/platform/network/ReceiveBuffer.h | 1–33 | `6c984a844245f09e09a275787c7565311304ddd66cdaa83ab7b2f0c7a573967d` | Allocation, cursor and frame checks. Packet-specific checks remain in scope. |
| internal/platform/network/SendBuffer.h | 1–48 | `3004bd18d21e3022d338e84146614f91e485d6847f1aed047bdc77c8e71256b5` | Capacity, compaction and flush status. |
| internal/platform/network/SocketEventPolicy.h | 1–37 | `47a27aae3ec9b8d6275a22c4641172320cc12880283234f72ec6ea72fd9d688e` | Event classification, identity and close. CL-002. |
| internal/platform/windows/AdapterQuirks.h | 1–53 | `e26468ff1a1f8f2b5f1f902392a5a86c0b9c292be4ea5220c463b5ecfe92916e` | Bounded conversion and vendor predicates. Physical NVIDIA check remains pending. |
| internal/platform/windows/CPSock.cpp | 1–213, 214–397, 398–528, 529–614, 615–683 | `ef807b69335a8d966c6dce473558986dd27ae20644de5ad045b4f24228297905` | Connection, framing, writes, generation checks and close. CL-002. |
| internal/platform/windows/CPSock.h | 1–85 | `1256ac94bbe4a1975979877db81e9ebe718b060bf4b38fc9310eea463dc9a1fb` | Stream state, ownership and packet-view lifetime. |
| internal/platform/windows/TimerManager.cpp | 1–95 | `d80fecc28d6bd74347a2af158294fe1750550f396f3c19f912b7738c9529b509` | Local timer initialization and server offsets. CS-001. |
| internal/platform/windows/TimerManager.h | 1–42 | `aec5a029060415047bb90f1cc9d4de6671f4e80d22ede82da52e5361547711c8` | Clock storage and declarations. CS-001. |
| internal/platform/windows/WindowDevice11.cpp | 1–61, 62–115, 116–153, 154–179 | `01f6c7be0badcb592073ca243a238ff8bc5a5461f4ae43064757e9ddcc420266` | Device and swap chain setup, resize, teardown, capture and present. |
| internal/platform/windows/WindowDevice11.h | 1–52 | `b71dbf3842bebd6e5354efcb1deaba437a4dd5db570f3dedb87ba4a81a745183` | Resource ownership and frame preconditions. |
| internal/render/d3d11/DeviceRecovery11.h | 1–28 | `938162addc1e5b8892b880cef4155ae226332123deca7f2f0fd564dda1c47034` | Loss classification, delay and retry budget. |
| internal/render/d3d11/DeviceResources11.h | 1–86 | `39b59bc5888ee2f3b159641bab1451f209f224fba81f11265bbf4d4a99fc8ab4` | Cache attach, detach and release. |
| internal/render/d3d11/FrameRenderer11.cpp | 1–192, 193–318, 319–442, 443–626, 627–796, 797–981, 982–1107, 1108–1192 | `10d0470eafba8f7ccb5a5f2e30d2e0f1d7414cb282d47c057487011c772e4541` | Legacy state projection, texture lifetime, draws and recovery. CS-003, CM-001, CL-001. |
| internal/render/d3d11/FrameRenderer11.h | 1–156 | `3d0a4324100bd0d6f0a70db84b8edb9f2b6100a0d68d1fb8d0c5c20c3d20b9e5` | Renderer contracts, borrowed resources and teardown order. |
| internal/render/d3d11/ViewportLayout11.h | 1–34 | `03ea91e4412697a45148c804fa95d06fb57bdf30dacf6c2cb10a51998392c6ec` | Fit and hit-test bounds. |

## Batch 02 coverage

Paths use the same root and line counting as Batch 01. The renderer
rows in Batch 01 now use the per-draw foliage build. The old and new
hashes matched the reconstructed change and the refreshed inventory.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/platform/windows/D3DDevice.cpp | 1–255, 256–510, 511–793, 794–1012 | `02882776f479565234b7a9cf22ab99c843514e4731146b68a72bda5fc4358d32` | Adapter and mode selection, startup, shutdown and captures. CS-005, CL-003. |
| internal/platform/windows/D3DDevice.h | 1–112 | `a26d1f7e22b96e80298af09f1cfc7a9463adda29624a2fc80ea60cfec8ce9b0a` | Reference COM interface and lifecycle storage. |
| internal/platform/windows/D3DSettings.h | 1–78 | `bf6cae5f0f46fd9cad782b5ad732d5898dd844774dd6dafc23dc9d851bb23a7e` | Windowed and fullscreen mode selection and index use. |
| internal/platform/windows/RenderDevice.cpp | 1–333, 334–471, 472–635, 636–728 | `516d9bc56ec5449f53af5b20ec343b97f106b788f34e4b59e8ba853c6b692539` | Initialization, frame, recovery, screenshot and camera. CS-004, CS-005, CS-006. |
| internal/platform/windows/RenderDevice.h | 1–233 | `ef8611e804139e36397f7687925ce86932cfbbf529c2d8afeb1fc0ede50e7d96` | Public draw and device state interfaces in both builds. |
| internal/platform/windows/RenderDeviceState.cpp | 1–237, 238–472 | `f2cfad9a2067ac01840a2d4b16fd3f1757e4bc3613e15188d0fa01f9f8fd1ef6` | State caches, gamma, initialization and post-draw defaults. CS-006. |
| internal/platform/windows/DeviceFrame.h | 1–117 | `15924f527a00066aec3bad41cad37d2ffb7dfff2b89ca253183d59043aae4e7e` | Scene begin, presentation, failure classification and recovery. CS-004. |
| internal/platform/windows/DeviceBackBuffer.h | 1–55 | `85af6f41d33679484d77f6481b8d90d37081c07400c21242655494fcc736ddf5` | Back-buffer locks, copies, restoration and failure. |
| internal/platform/windows/DeviceModeFamily.h | 1–23 | `4d3c08b3eaef8504d502027f8f1465a5543b84cac312429afd24ab20631462c1` | Device type and mode-family compatibility. |
| internal/platform/windows/DeviceReset.h | 1–34 | `12a95c53a0c620f728788f6db12171ea18f9f716f08a602263bd619588c38076` | Reset ordering and retry state. |
| internal/platform/windows/DeviceRestore.h | 1–12 | `66706fca668acbad30d072c5f9977118d98172ea6c572d112ba62e761be8557c` | Restore status and cleanup on partial failure. |
| internal/platform/windows/DesktopGamma.h | 1–38 | `5c8e5c5ae36beb21fcafe2cc667844540a4b44542e7f34729442bf5ee1d36364` | Local saved ramp ownership. CS-006. |
| internal/platform/windows/FrameRateSampler.h | 1–33 | `34b0c79f1ca4cb4193def8c1d75ae76ce18232f82defc0af7445fc1b28fd4677` | Clock delta and FPS sampling. |
| internal/platform/windows/ScreenshotPixels.h | 1–58 | `26f059fa63bbbf38c79647b8af4f5afbf59fb474daaed169012e8b18a48ab8b3` | Source pitch, output sizing and pixel conversion. |
| internal/platform/windows/ScreenshotJpeg.h | 1–8 | `3e4f37c061229d36e04f66a3a405758ebb24a3ae0d2b9b7633d320bb4e132193` | JPEG writer boundary. |
| internal/platform/windows/ScreenshotJpeg.cpp | 1–60 | `681ecefcc6cb469146f5f6b05eb63e38897ab2a62143f16216e6f3d211be71f3` | COM lifetime, WIC encoding and file cleanup. CS-005. |
| internal/core/ObjectManager.cpp | 1–340, 341–579, 580–840, 841–1047 | `43007258fdc978681529da879e361bd74573c22e8f3683b9a3db0fc44c5eddba` | Initialization, resources, activity, transitions and ownership. CS-007, CM-002, CM-003. |
| internal/core/ObjectManager.h | 1–137 | `74c16d703fc4538a8b4154f676319aa0fcb96b7fcf78d0c0ae27a3dc751bddb7` | Lifecycle, object registries and session state. |
| internal/core/TreeNode.h | 1–57 | `494384aa7f1503866518891cdf49facb78a72a11a92aca7e6f5a473a02bbab43` | Ownership fields and traversal interface. |
| internal/core/TreeNode.cpp | 1–221 | `b6159c6029ab9cba69221f95d319371d2bdb5a14cdd2af6d46bc4699ee2a30b4` | Parent, sibling, observer and owner cleanup. CS-007. |
| internal/core/TreeAttachment.h | 1–44 | `73c50d14bfe7cc0a82fdb7613c92fe05305f591c4606978f94d84ddb300f6d38` | Attachment traversal and owner clearing. CS-007. |
| internal/core/TreeCleanup.h | 1–37 | `462e573905341cc6c9048c12829f895c0a95f6a0488e69c0f3c6ee35c9b5b4e0` | Child retirement and cleanup ordering. |
| internal/application/RetiredScenes.h | 1–36 | `5b03542e73d3ec250f75df2d08606c04cc1d09ca55dda29550483ad15a59794d` | Deferred scene retirement and drain. |
| internal/application/ActorLifetime.h | 1–26 | `569ef26061f53d8e870f937e35da654ec3b644662dada3247b724c86a55c4e93` | Deferred removal identity and cleanup order. |
| internal/app/scenes/TMFieldSceneSessionPackets.cpp | 1–178 | `693505b1437d20b3b60f5f045f2fadc52986da262935e64ee5d85c7674243b03` | Session transition, migration and account state. CS-008. |
| internal/application/ports/PacketView.h | 1–44 | `01ae68802a6a4c5be757cd09aa05b75abe1f7aae4a1b70a1621451d8ac8fde58` | Borrowed packet views and length constraints. |
| internal/application/ports/PacketDispatch.h | 1–23 | `99e9ffa31b4bc20622f8e010b2fb19f1e36436fe0bd8363067b518abe4ac80c2` | Dispatch port and callback lifetime. |
| internal/wire/PacketSendBoundary.h | 1–18 | `53b0a974e17c64c95ffe000bdb5d0d3180ea7cbbcf307eede1bc9f2daf5bc955` | Outbound header and buffer length checks. |
| internal/wire/ReceivedPacketDispatch.h | 1–48, 49–133, 134–209, 210–269 | `bb8814ae279de0702fa9801412f547b441a7b9b27e4a9f0e97d6f29a43882271` | Inbound frame checks, opcode selection and dispatch. |
| internal/wire/ClientBuildContract.h | 1–21 | `5c57b7285176c187ccbec455278a0e2f0a7272202ffd22fb12e8ba357f93fcdb` | Client release revision and admission fields. |
| internal/wire/LoginPacketContract.h | 1–53 | `e357a4a1c5f88fe75cd4bb2680197b3f3564dabfc3057e6ec015a7e3da657134` | Login fields, encoding and ABI. |
| internal/wire/CharacterLoginConfirmContract.h | 1–8 | `5e2f31ea4c061b77528fb348c1663c65f65e076de9429c2b8aa15fe32ec39a26` | Field-entry packet layout and checks. |
| internal/wire/CharacterTransferPacket.h | 1–52 | `0b14290dcc693719ae0823735eadb6875b8663c3e5bca6618046fcde79d49ef2` | Character-selection transition layout. |
| internal/wire/CharacterLogoutConfirmPacket.h | 1–12 | `d118858bec6223c7189f8567d78212a2ec70ae8440ab327f4061b0aaf6071541` | Logout acknowledgment layout. |
| internal/wire/CharacterLogoutRequestPacket.h | 1–11 | `44105a8f65a48624615bf02b3821adc3fa47888f57ee557c5d5eae73bdb3aaed` | Outbound logout layout. |
| internal/wire/ServerMigrationPacket.h | 1–35 | `52d2e86ae306fc8aec6c51add77fc23da6ec57e26df125e5500315847a092823` | Deferred transfer frame layout. |
| internal/wire/MessageHeader.h | 1–27 | `eac3df2b3c67834a6edd20883d144dde87c56530c8f9eb3a1b539ae3734070be` | Common packet header and bounds checks. |
| internal/wire/SendItemContract.h | 1–39 | `0e8f27d172b031e6889105b4d9b3ad00517224db58229b4d0cc300e19138ce46` | Item move layout and wire shape. |
| internal/wire/DelayStartPacket.h | 1–20 | `a3bf3ac2c8e193f3517d658e120fb82770fd9a424c550ba6d9fe0406a7fc680c` | Delay, quit and transition frame layout. |
| internal/wire/BillingNoticePacket.h | 1–16 | `5e936cd7c81d12550a8b44bec458d96efb5f75dc38da81e9ea7ae70b678f2ab0` | Billing message layout and checks. |
| internal/wire/MotionPacket.h | 1–20 | `ef8fcce6bc08dacef5b508b24c5cd73c90c8a755f7dfd6925bbe9f616dbed848` | Motion wire layout. |
| internal/wire/PartyAddPacket.h | 1–32 | `e3a339feba973739c69c3cb2daa6311c873a9f8646cb6db7dce6e03ee425d928` | Party member wire layout. |
| internal/wire/PartyRemovePacket.h | 1–16 | `c76cc27627636a02ca8417141b5f7eb18a92590e428aee34b04ff9d1ec6eaa67` | Party removal wire layout. |
| internal/wire/PartyRequestPacket.h | 1–18 | `6825fb3adce5b0c49eb017f13cb77949f24a2f70f316e68c69a896cd094f973e` | Party request wire layout. |
| internal/wire/PlayerChallengeContract.h | 1–10 | `f31ce1a974cd0f4dbb5fdf1a39d50037e45fafb7c8bf2f3312cc1ea1585a9b22` | Challenge opcodes and wire layout. |
| internal/render/world/terrain/LeafFade.h | 1–19 | `fa05ffbe09f9a100e00e59de2814dae620cd27e1ebb6f976e12876ef3e1e671f` | Fade or cull distance policy and per-draw modulation. |
| internal/render/world/terrain/TMLeaf.cpp | 1–217 | `570e9d2da1edf1d8e444ec68e7c3cd8a6a4151462b7619d257cebe724a170b48` | Update, asset choice, render state and fade handoff. |
| internal/render/world/vegetation/TMLeaf.h | 1–39 | `8b471b3a1fc097683cf8ca7c4703baedbd16b469faa85ec39b668c9cf4e7b242` | Leaf actor state and inherited mesh ownership. |
| tests/DeviceFrameTests.cpp | 1–71, 72–171, 172–193, 194–256 | `63b2c0273c38e9d60fc41d99eb9cb231b28eeca6dbbdeff7c1025802a673ec4e` | Recoverable and terminal fake-device outcomes. CS-004 coverage gap. |
| tests/DeviceBackBufferTests.cpp | 1–42, 43–119, 120–157, 158–199 | `5a473516c053cbf6f6461dcb850b88d80e1964858fe79b022450505406d35517` | Fallback copy and lock, cleanup and failure expectations. |
| tests/DeviceRestoreTests.cpp | 1–25 | `a4be41f9144c0daa1d94653be0aba4c049c6f7c47638ccfed626a3eeed6462b7` | Partial restoration cleanup and status. |
| tests/ReceivedPacketDispatchTests.cpp | 1–29 | `6eef1665b7edfad445854c0ab3f4d2a460e2badfb20e5ac56a3e5f1a0bc46a65` | Dispatch test runner. |
| tests/ReceivedPacketDispatchTestSupport.h | 1–82 | `9b129c9371a718f118f39f408b9326774093f53a7d5207b9c190659150b7434d` | Test-only wire layout substitutes. |
| tests/ReceivedPacketDispatchSelectionTests.cpp | 1–34, 35–171, 172–298, 299–375 | `e6133b7de7f35345cf58d0dac675c715455993bdb6e909eb4542e19c8d150bbe` | Selection and field entry validation cases. |
| tests/ReceivedPacketDispatchSessionAndPartyTests.cpp | 1–130, 131–257, 258–468 | `6fca9d16e1db899825e43e0c8a82c56703c2f27b4e7cf9720c56c435ab81408b` | Session and party length, dispatch and ABI cases. |

## Batch 03 coverage

Paths use the same root and line counting as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/app/scenes/NewApp.cpp | 1–240, 241–460, 461–672, 673–795, 796–873 | `32b115a6971400c59ffa8dfa84bd00a1f269261646b1f0683bc746f710e51190` | Start, run, render, error and shutdown paths. CS-009, CS-010. |
| internal/app/scenes/NewApp.h | 1–90 | `93bacdd7cf4e5f880700799b29a2909404e406c2e8cd164fd9914763fea090de` | Application state, managed and raw lifetimes. |
| internal/app/scenes/NewAppServices.cpp | 1–38 | `06ac8c38d1c20f2412db1008659e5bf560763b3daba417361930061e2f9c4014` | Localized mix-help stream and parser handoff. |
| internal/app/scenes/TMScene.cpp | 1–155, 156–422, 423–573, 574–901, 902–971, 972–1117, 1118–1265 | `4af10f65f1dd772d31313c16a5b4e94156a42e087341a8b76f2770c9ffc87ed6` | Scene construction, messages, input, terrain and camera. CS-008, CS-012, CS-013. |
| internal/app/scenes/TMScene.h | 1–187 | `d14f4b42beeb7b1bb94ed8eb0ee47752f5a64c2a69d8fd1feddf1c40c38cb6bb` | Scene lifetime, control ownership, camera and field data. |
| internal/app/scenes/TMSceneGround.cpp | 1–277, 278–409, 410–598, 599–737, 738–875, 876–999 | `b7e62bb75d99e24e33802ff0f7633b06baf2b59bf51d05415c73c5d39b594109` | Attachment, queries, warp, dynamic object heights and field cache. CS-012. |
| internal/app/scenes/TMFieldSceneWorld.cpp | 1–127, 128–318, 319–453, 454–620, 621–776 | `93ed0fc8757e091174fd10c9f68adb7e20a7762133804b5e646e6fac7cb52fe7` | Audio, map and camera UI, weather and world packets. CS-010, CS-011, CS-012. |
| internal/app/scenes/FieldCachePolicy.h | 1–52 | `d87366023581507f6e4d75432a4e2696d256f9ea5a4c49fc1f75902b837401ed` | Capacity, key matching and least-recently-used selection. |
| internal/app/scenes/GroundNeighborPolicy.h | 1–42 | `f6e6e253d8de2cab3f55109749d24023e04774ffda4a180115883b14a010a4a8` | Neighbor demand, corner ties and hysteresis. |
| internal/app/scenes/FieldSceneWorldSupport.h | 1–4 | `b8534f865fe84ad983c6b00a51e4450d65814a1f11f651f1a42ce1182394cde1` | Minimap reload interface. |
| internal/application/SceneSafetyPolicy.h | 1–106, 107–224, 225–325, 326–376 | `6a2a85d9c1f9a9a4c305faccdf7b03e6491b553dde1f98f2df91002f1f5f7628` | Input gates, parser limits, scene data and camera record counts. |
| internal/application/MusicListLine.h | 1–34 | `4b2b4c6e08a0a01e739d07124240a2741fa20cfe1a91eeceea55dbc0fbc3855e` | Fixed-column track parsing and bounds. CS-010. |
| internal/application/MixHelpRecord.h | 1–96 | `dbdd7c51c49806b130a071df97b194509aef383c279d7921293c190240713df2` | Record decoding, index bounds and partial rows. |
| internal/application/AssetLoadValidation.h | 1–108 | `4cc32ed7ce60041328d21348f88693753e2b2f1b66d71f8fc26be8594ef6c915` | Asset text and animation-size validation. |
| internal/core/ExtractedFlow.h | 1–12 | `2b09e55bffa12fb6178219edfdcb2e6d0cb39ea83c6c7c48a7a3f52049c390f5` | Extracted handler control-transfer results. |
| internal/platform/windows/ComApartment.h | 1–37 | `701492cf6a0ef2c584148c65aae6f03397b7012f28c47775d214426e50bf5302` | COM initialization balance and same-thread ownership. |
| internal/platform/windows/D3DEnumeration.cpp | 1–245, 246–370, 371–525, 526–644, 645–732 | `66d558e4142369890990d1bcb99c595a7d0628c177c15a7a32949a451ccbca19` | DX9 adapter, device and mode selection, allocation and cleanup. CL-003. |
| internal/platform/windows/D3DEnumeration.h | 1–140 | `d90a63405b2d8a959b0ea69c65bfaf7754b2dc4cd78da7c9e2153eabfc7f609b` | DX9 capabilities, ownership and device selection interface. |
| internal/platform/windows/DirShow.cpp | 1–89, 90–215, 216–331, 332–474 | `cc7a99911451eb0a29bfd1604673834ccaf7e57b206bf9af58e46291179cc3f0` | Conversion, COM graph, playback, failures and teardown. CS-010, CS-011, CM-004. |
| internal/platform/windows/DirShow.h | 1–98 | `56050bd9d4fe03b63f551f59b50d16f10f0bb0da857b8b0bc50c57bab0132101` | Graph interfaces and lifetime. |
| internal/platform/windows/DirShowGraph.h | 1–108 | `2b57e886bd6e702cb703f90a44ffe7d1de8ff31e3b082243e35256e6a551c7fd` | COM references, filter removal and event drain. |
| internal/render/effects/weather/WeatherPresentation.h | 1–59 | `475437dabbe2d090ccf559707a07311b005f4969ec7e8346843f71b543688b72` | Local weather, animation reset and sky transition. CS-012. |
| internal/render/world/terrain/TMGroundAttach.cpp | 1–116 | `d5f7bbc54bfb2e8c1f337448738b6d3d1daf7a8e311ed3146513a868a4e6b5bc` | Attach topology, seam mutation and fallback flags. |
| internal/render/world/terrain/TMGroundAttachTable.h | 1–137 | `9ea057cf3fa153a97b7f7e0da67d3bfaee65e535e2cd8b0c2bbd8e4cc7acc70d` | Historical and derived terrain-edge flags. |
| internal/render/world/terrain/TerrainQueryPolicy.h | 1–176 | `7babf7eb79b110f39e4e9ccce64c21ec57774a44152efdcbe5ed419744d5a5b4` | Region class, tile layout, quake timing and footstep selection. |
| internal/render/world/terrain/TerrainTileMapReader.h | 1–68 | `7116df32d30e1082158b741cfb8e4f6a8b323d0c5d66eb7fb5f3dd591aec1906` | Terrain record boundaries and coordinate checks. |
| internal/wire/WeatherPacket.h | 1–31 | `143783bb88e1907c177c5e145fb1caa9c30d49fcadbf823edb9e2fab351808c4` | Weather frame constants and skill forecast inputs. |
| tests/FieldCachePolicyTests.cpp | 1–39 | `1e996db3123bbbcfc416a36e5e14e89ac07bd32a16b4b32dc2f3a3d0f9b9e01e` | Cache lookup, eviction and reuse cases. |
| tests/FieldSceneSafetyTests.cpp | 1–123, 124–209, 210–305 | `279caf230909a58bb6441f6732984f25dd281788b93115ec129e619bcc1ae4fa` | Scene gate, camera, control and packet tests. CS-013 coverage gap. |
| tests/GroundNeighborPolicyTests.cpp | 1–71 | `267fd1d43d3d634af8db0d9685dd7866f19a5ea210b359c44271b02661cb459d` | Two-slot attachment behavior and corner policy. |
| tests/MusicListLineTests.cpp | 1–40 | `716fcdcf61b419db86590b4ce156f40753b3a2324918646dcaf83131bd041011` | Parser tests and configuration gating gap. CS-010. |

## Batch 04 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/app/scenes/TMSceneResources.cpp | 1–224, 225–439, 440–651, 652–842, 843–1023 | `2fc5ce0bbce8a409bc3ed3d3e7440eb1a81d16263765aa92b000e42a8185be12` | RC materialization, ownership rollback, list and quest text. CS-016. |
| internal/app/scenes/TMSelectCharScene.cpp | 1–218, 219–420, 421–616, 617–797, 798–971 | `19fce3fdd0cbabcd624214658f84cf712ba5118ed7282ed1c0c2700888dbcb36` | Scene load, focus, camera, preview and cleanup. CS-014, CS-015, CS-017, CM-005. |
| internal/app/scenes/TMSelectCharScene.h | 1–107 | `447d693726935842cfb29ed50c688639d655dcca5b65ee9a49306906f131a113` | Public scene entry points and initialized member ownership. |
| internal/app/scenes/TMSelectCharSceneInput.cpp | 1–151, 152–355, 356–550, 551–740, 741–925 | `bf123ab724610ce6d45da3badd1ef80a2af99f0fc8c054dc2ecaafa16a9a284b` | Character intents, keyboard and mouse routing, modal state and detail bindings. CS-014, CS-015, CL-004. |
| internal/app/scenes/TMSelectCharScenePackets.cpp | 1–143, 144–256 | `f7c816b278a06d7fad13b2e37de78b004d4383fdc2031a4fb59f737b8660c4da` | Entry snapshot, create/delete results, transfer and guild fields. |
| internal/application/AccountLoginAttempt.h | 1–28 | `bbd2dd42708283d3b00ddd63e85af37438b029409ff002343041298580e3e331` | Pending account authentication state for the server-selection review. |
| internal/application/RequestCharacterLogin.h | 1–17 | `6580a8156cad500da066d7d035e3e7e7a200288380ae6dd321de2e69f2ac43ba` | Application slot guard and exact-once transport call. |
| internal/application/ports/ICharacterLoginSender.h | 1–12 | `96310100feef9d13a5c089428dc97078e7ad1280847f6f106061f1b0fc047b35` | Login intent, send result and ownership. |
| internal/application/ports/ITransport.h | 1–14 | `4348b2ee82b25f77f82c8a898615e2754b35599b803b8c21b3b3c5845452583a` | Frame ownership and local acceptance contract. |
| internal/core/QuestSubjectLevel.h | 1–32 | `1a72f1002cbaa6346645b4e9518c1f83f34f5339c70cc3c9f1c7ee5f14bbb5a0` | Fixed prefix parse, positive level and capacity checks. |
| internal/platform/windows/SocketTransport.h | 1–24 | `f60af6f139c52ec36767b2fc55750fb205e00c23608f7d4b8bd1d86eeca0da4c` | Adapter borrow, result propagation and no retry. |
| internal/ui/RCControlTransaction.h | 1–56 | `502b1a3d3866dd6c991b58dfaaa6b774980c5937b85d1a585264f731dd0e2426` | Tree checkpoints and allocation-free rollback. |
| internal/ui/UIBinary.h | 1–211, 212–411, 412–511 | `673e6edca22132be06d5043bc0453d7715cb8f3022d6ded246e8b72b0ce25504` | Layout sizes, caption bounds, shape checks, parent graph and parser position. CS-015 boundary. |
| internal/wire/CharacterLoginPacket.h | 1–22 | `7c56e57c5e2e07e80be0eee9593af4e2a1ab77a758d605ff311d7ce073adc670` | Login wire layout, offsets and unused fields. |
| internal/wire/CharacterLoginSender.h | 1–30 | `44de59fdb7ab0cf111d9fc5b8657359658eae627626eedcaf8187ab385c2d2bb` | Slot check, zeroed frame and writable view lifetime. |
| tests/CharacterLoginUseCaseTests.cpp | 1–52 | `f77d27d8988bdb9950ca5b6c7ee14cb9c191c709905ef2163ce687ff6020ba7f` | Slot coverage, one call and transport rejection. |
| tests/CharacterTransferResponseTests.cpp | 1–120 | `f6fd50358338bf9a51817584fc232679803746cec5860d38ac20d7726d13d65d` | Stock fallback text, checksum transactions and source contract. |

## Batch 05 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/game/entities/TMObject.cpp | 1–200, 201–400, 401–604, 605–804 | `8559f69af282fb23d61ee96b65c6a3a34926108910248d4a52b0ee4b70abe094` | Static meshes, culling, projection, map attributes and masks. CL-005. |
| internal/game/entities/TMObject.h | 1–58 | `2647f000b19a18c05bf3279c582196bd65ca4f9ccbdf1fc60b9b9b23dbcfaf24` | Shared entity lifecycle and virtual terrain queries. |
| internal/render/lighting/TMLight.h | 1–31 | `28cbbc628de26ed8a81d8d8f5d902b09d365a3b9ed4a6a607255b1464bf14bc1` | Light identity and device state. CS-020. |
| internal/render/world/objects/HallPortalLinks.h | 1–17 | `3a16f977d054c9f691e51a1996d5a1f0df2de371c7b7d7bff24165007e0707f3` | Clear scene references only for the publishing container. |
| internal/render/world/objects/KefraPortalVisual.h | 1–33 | `8692c037a9b98e4e5fa98815bd20eb59a5721a85a44ac6711187a06a9536d017` | Portal state, pulse and field boundary. |
| internal/render/world/objects/ObjectFileRecordLayout.h | 1–100 | `573c0679b3c8415ec61cf4ce5870d3b8ebfa4e4189a91500eee909640921b6c7` | Variable strides, coordinate conversions and registry limits. CM-006. |
| internal/render/world/objects/TMFloat.cpp | 1–178 | `9495b0e43d43b7bd24f1ff699f6c8707520b3ea6bab603b2f727e28d0f171cdd` | Water-following animation and effect ownership. CS-019, CS-021. |
| internal/render/world/objects/TMObjectContainer.cpp | 1–195, 196–400, 401–599, 600–810, 811–1008 | `70506da7ae929f08b9c5ebbecb3fdaadc809eae92b8eed0685b21c76da2837f1` | Parse and create map objects, portals, sea, lights, masks and effects. CS-020, CS-021, CS-022, CM-006. |
| internal/render/world/objects/TMObjectContainer.h | 1–45 | `062ac2fa314248eb1e0b30870edd456d2075eaa290ad59f15f4bae6d0eb2f21c` | Registry capacity and object ownership. |
| internal/render/world/sky/TMTree.cpp | 1–119, 120–227 | `caccc0aca084194fe5f424cd4d100a98e94a717d07c824c4913d91a28ca9197c` | Animated scenery, war variants and terrain light. CL-005. |
| internal/render/world/terrain/HeightWindowBounds.h | 1–48 | `4626da9fbe805fc3df66345f82852902c940c502ca3b89226109948dcd2b8ba8` | Regional height index, sentinel, zone and attribute bounds. |
| internal/render/world/terrain/TMGround.cpp | 1–200, 201–392 | `dac62950839c838f06bc2383fdb913d3285c306ae1176d53d63df387fcba888a` | Terrain setup, validation, borders, minimap and frame state. |
| internal/render/world/terrain/TMGround.h | 1–81 | `148d1de2b4f16b118f514cff755932abc00e53412f0b2f6b196cf5105b0bb323` | Tile, sea, neighbor and minimap state. |
| internal/render/world/terrain/TMGroundQueries.cpp | 1–201, 202–417 | `8e9b5cd2e87e39364bf96163ca4858e6553d8b0475c7119a906610e46da6edb0` | Pick, tile and interpolation queries, water registration. CS-018, CS-022. |
| internal/render/world/terrain/TMGroundRender.cpp | 1–151, 152–300, 301–450 | `2ceaca6abbb9eb1ae6870ea392b47db6b153fb901ae494282178927768f11d1e` | Visibility, tile traversal, overlay paths, quake and lava. |
| internal/render/world/terrain/TerrainTextureCoordinates.h | 1–52 | `b09631593ad352b86843cf5098438e8ab7e58c2e7f1e4643e74f35cbc46eeb86` | Texture coordinate table values and shapes. |
| internal/render/world/terrain/TMLight.cpp | 1–172 | `e68fde6437cfc8400604207a7f27a3b0b62a5c49d43d17003d23203825431db2` | Point-light publication, culling and release on both backends. CS-020. |
| internal/render/world/terrain/TMSea.cpp | 1–150, 151–225, 226–422 | `0a08e7e9776f95cc219b2c007c6838e646e68b746ec9df574c0b2800f24800c6` | Water material, geometry, partial DX9 failure and native wave update. CS-019, CS-022. |
| internal/render/world/vegetation/TMTree.h | 1–47 | `f9da38e3c2e73e28ab4f82757e6234d7580ca6cb2e7c4031271ef4674f11f0ce` | Tree animation, resource and effect lifecycle contracts. |
| internal/render/world/water/TMFloat.h | 1–45 | `9947af352a79bf0898c485cbdd16981423be21549ec0be08f0b848cac0a99e74` | Float, billboard and water time ownership. |
| internal/render/world/water/TMSea.h | 1–43 | `586029d106d52804f9b16a86e5c389bafbbcab5c0d55ee7720bb17c18cb814ab` | Water rectangle, animation time and backend buffers. |
| tests/WorldTerrainSafetyTests.cpp | 1–162, 163–317 | `786d1847e0b1b20daae12d66ff7dd83767a7ad48abbf15d4dfdca7f3eef26a5e` | Existing parser, indices, terrain policy and portal ownership regressions. |

## Batch 06 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| TMProject.rc | 1–122, 123–244 | `73f83d819a7eda7542338ccef2017ff45126c4ac50bc2ff64257caee27a7b946` | Accelerator definitions, dialogs, active resources and locales. CS-025. |
| internal/app/scenes/FieldActionPolicy.h | 1–181 | `0545199e7273ff1d3f2ea72d69536e508c72d69ab0f433f6a790128662e0f2c0` | Timing gates, short-skill range, target rules and UI item aliases. |
| internal/app/scenes/TMFieldSceneAutomation.cpp | 1–145, 146–280, 281–416, 417–568, 569–735 | `7ebe199882be54466b53c3a0d89daa7d819e029335da45fe37bf2a57df3aff1e` | Combat settings, buff selection, retained targets and cyclic movement. CS-027. |
| internal/app/scenes/TMFieldSceneInput.cpp | 1–155, 156–331, 332–454, 455–653, 654–808, 809–978, 979–1169, 1170–1350, 1351–1560 | `86f51b5b4bce04fdc0e3702b5e95e97c5e483ae003931ea32a8f0aeee81d746d` | Mouse dispatch, NPC paths, panels, cursor, skill keys and emotes. CS-025, CS-026, CM-007, CM-008, CL-006. |
| internal/app/scenes/TMFieldSceneMovement.cpp | 1–163, 164–337, 338–450, 451–585, 586–700, 701–836 | `733da9fe53496e33072f303a41cb0f37e8ac323aa45809fae98299b3baf15ce0` | Movement intents, click markers, portals, flight phases and cleanup. CS-023, CS-024, CM-008. |
| internal/application/CCModePolicy.h | 1–119 | `6db17428d14887c3c0f90afdb4fadcea5b8860250f875c945ac6f73deb09cd90` | Retained targets, potion thresholds, buff timing and ownership. |
| internal/application/ClientSendCadence.h | 1–17 | `7e50408c86a84c763351c5df2528f24a34dd292e1be21ba8e53a2cca71434cee` | Ground and legacy action thresholds, attack boundaries. CS-027 boundary. |
| internal/application/FieldInteractionPolicy.h | 1–118 | `b279b5cffc2d83fea4db384ed986c2bd51911c06ee711641326ca9aabefcbeb8` | Auto Run, retained combat actions and trade intent guards. |
| internal/application/ItemShortcutPolicy.h | 1–56 | `44d00fd5df20a5d33ca1f96a01db8383a1ee8e4c0e1d898e0e54671205d44928` | Modifier priority, storage slots and parent-relative hit tests. |
| internal/application/PendingMoveTarget.h | 1–12 | `3a9a58e794cdd037a5e52a44caa365e6d65d401760d9003403150bb1014f456b` | Buffered target ownership and deferred route cadence. |
| internal/application/SkillCooldownPolicy.h | 1–28 | `77c8b0dd5b98d374bd775f395afb612d8b4da81d1168f5d3a11dc880514f8325` | Catalog authority, time window and overlay progress. |
| internal/application/SkillValidityPolicy.h | 1–54 | `43b1227adc3f499d449ab05ebcc3bf2809dd6d1a57e409ecb3fa85238c4facde` | Table range, special skills and safe bit masks. |
| internal/game/entities/AirMoveMotion.h | 1–111 | `c4e4209f334fa61d232a92fa8e1ddb8dcf5eb98791cfac0a69415007002cee0b` | Frame scaling, point advance, mount state and route completion. CS-023. |
| internal/game/entities/AirMoveRoutes.h | 1–19 | `ecf0968b1e5814bbcb12e4125ac8c503700b5b75a53e70e790d721d2bb0f5bde` | Five shipped route arrays and waypoint termination. CS-023. |
| internal/game/entities/EntitySafetyPolicy.h | 1–159 | `df4fb87b62e98a2005eccb9696da8bd367e881210ee5e14e29b8f19ebabda2d3` | Time gates, route step timing and entity table bounds. |
| internal/game/entities/HumanAnglePolicy.h | 1–24 | `ce3617b07efd0fe13a24e7c3e22035246b3de497b49d23a3792709be1601df55` | Legacy weapon and mount pitch selection. |
| internal/game/entities/HumanMovementPolicy.h | 1–69 | `8dc4f818eade33d72b65e557625f79dadfab9bd05bd09767fac1a49866d0ccab` | Transition gates, route replanning and route bridges. |
| internal/game/entities/HumanPacketPolicy.h | 1–27 | `e0b96ceb76f90f97a15b7afc31e8267dab9dc6500e6170b875e74b6d2512b9f1` | Caster-owned mana and selection bounds. |
| internal/game/entities/TMHumanMovement.cpp | 1–190, 191–334, 335–457, 458–564 | `5aae32ae1cea9117b1db5c3f93117195ddf57c1eb9ed338b1fb17f7299cce0f7` | Movement snapshots, route timing, local application and route splice. CS-027 comparison. |
| internal/platform/windows/TMUtil.cpp | 1–132 | `7b3b6f5f3d05fe3b4c3e1d76a1dd6e30eb5b27e24a5652bb0dfb030c67c52127` | Transport acceptance, shared cadence, sound and visibility helpers. CS-024, CS-026, CS-027. |
| internal/platform/windows/TMUtil.h | 1–22 | `76b7e1a090b4aa7060c5bdbc6cd60ac8a9048737d81b48acca04edfcadb10cd3` | Synchronous send and borrowed packet contract. |
| tests/CCModePolicyTests.cpp | 1–105 | `897ab6c022cac14347f37e6a8fe467e1d544bcf033c0a4a0f6fde780b809abe8` | Existing mode thresholds, retained combat timing and skill cooldown checks. |
| tests/FieldActionSafetyTests.cpp | 1–145, 146–300 | `dc1d0fe72c9c5b37025856bc7d4ac6d14852ab8efca11567942bf66b84017b31` | Existing field guards, alias release, cooldown gates and send cadence. |
| tests/ItemShortcutPolicyTests.cpp | 1–78 | `fc52166dcb2e9b123e74d9b72c5bb4c4ba125ac28192e85047626d25a9d09063` | Existing modifier priority, slot bounds and parent offsets. |

## Batch 07 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/app/scenes/PartySkillTargets.h | 1–60 | `35cdc57c458af8f9c0e502158a741b8aec8a818d70e6241178072824810bbe0f` | Bounded party collection, ordering and wire copy. |
| internal/app/scenes/TMFieldSceneCombat.cpp | 1–141, 142–291, 292–455, 456–591, 592–710 | `7d1a1b4d9bbf4b32f15732b089f7b2960814fc5ffb6a43ce198052458e75cfd7` | Physical targets, hit prediction, submissions, EXP and PK controls. CS-029, CS-031. |
| internal/app/scenes/TMFieldSceneCombatPackets.cpp | 1–180, 181–363, 364–548, 549–721, 722–927, 928–1107, 1108–1300, 1301–1494, 1495–1695, 1696–1894, 1895–2093, 2094–2295, 2296–2470, 2471–2601 | `367d77a0f6e469ae60475d660a01210e44605a3a760e882d8471cf01d891edac` | Incoming hits, target state, visibility, spell effects and Kefra displacement. CS-032 through CS-034, CM-009, CL-007. |
| internal/app/scenes/TMFieldSceneSkills.cpp | 1–147, 148–302, 303–458, 459–608, 609–755, 756–898, 899–1043, 1044–1182, 1183–1328, 1329–1460, 1461–1630, 1631–1770, 1771–1950, 1951–2092, 2093–2240, 2241–2376, 2377–2506, 2507–2643, 2644–2780, 2781–2921, 2922–3054, 3055–3264 | `dcee4273c73154df73392eb32da1c6c81fe0b8971c2036f11f4d11dc11cdcb4b` | Skill selection, request paths, cooldown, party skills and belt ownership. CS-028, CS-030. |
| internal/application/AttackAttackerState.h | 1–49 | `61918e4189bb96e4f469a7b9581e3ed1d1115ace1506bead3aaf7c42c9921a51` | Swing effects, actor-owned mana and local visual gates. |
| internal/application/AttackSpeedPolicy.h | 1–35 | `f92b84ee6c2016334553e0778ac7e27683322aa09acdcebfed588d3fb0cdd5d3` | Speed calculation and double-hit boundaries. |
| internal/application/AttackTargetState.h | 1–103 | `5019e22d083278907d3561a81a4da37d98838442652cf211f84b590f4e83d961` | Saturating HP projection, mana drain and snapshot ownership. CM-009. |
| internal/application/AttackVisualTiming.h | 1–54 | `d0ced14fc64545a6767c6a7c3b60b8dfd5b298cc63444878b35082b9b6375301` | Double-hit visual scheduling and animation playback rate. |
| internal/application/CannonTargeting.h | 1–10 | `7733631be432ef7d3719dc19022f153a6d7c3717efb18d1844f8b2382cce3927` | Firing arc across the zero-angle seam. |
| internal/application/SkillDamagePreview.h | 1–169 | `6700098caa30ea987ac000f0c1a9f5c1b097cde13b7bf07a7524a7e42f25e1b1` | Skill and weapon preview arithmetic, clamping and catalog inputs. |
| internal/application/SkillRequestPolicy.h | 1–75 | `c36e593f5b82b775d1b4a339d286c45f5c6648efc19166f5c5f0c8a83874471b` | Skill motion and target request policies. |
| internal/wire/AttackFrameContract.h | 1–104 | `acba902d109de48b5f9219108bd902cc1ceb8674c46f8c913b7d074804c1c435` | Client and server frame sizes, slot limits and wide damage layouts. CM-009. |
| internal/wire/AttackVisualDamage.h | 1–102 | `3019c38faca5761e21df85b8d4c400206d9ae817f28e4023467eee2f7a161513` | Wide damage and healing projection, sentinel and slot boundaries. |
| internal/wire/PKModePacket.h | 1–15 | `d19f84ec15636f1ab844b54365e1b105c565469eccb0a44b49fe20702babb3fd` | PK toggle wire layout. CS-031. |
| internal/wire/SkillAttackRequest.h | 1–87 | `c002d15601152d7d047dbddc5261ba818a0650ec415cdc73fa7aa46aae77af36` | Target and area request fields and envelope selection. |
| tests/AttackAttackerStateTests.cpp | 1–104 | `61c622270b89c1b21947ed61c7bd8f426cc71b09c4f654a5e647ccea5c67a5a0` | Existing test matrix for attacker visuals, swing and mana. |
| tests/AttackTargetStateTests.cpp | 1–123, 124–244 | `0dfc5405db451beb1af798531a458182ecec17581a5619f1fc4390b53409fd14` | Existing HP projection, mana drain and saturation tests. |
| tests/AttackVisualDamageTests.cpp | 1–103, 104–202 | `4684acd5e6d57e34f756b2cf74ddf13f29766e4ec04d58d94742fcd8d04d613f` | Existing wide damage, double-hit timing and speed tests. |
| tests/SkillAttackRequestTests.cpp | 1–187 | `c8143af49713bce9a0dac95aa0cfbd6c671ecb84c513b479cf33148abfb7e2a0` | Existing packet field and envelope comparison. |

## Batch 08 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/game/entities/TMHumanCombat.cpp | 1–195, 196–365, 366–565, 566–752, 753–936, 937–1112, 1113–1369 | `f8c31a8d149158d6b87fba6c22cbb141008e0f1bbeee83324cd9e6c5fe72fed2` | Physical attacks, loot, death, targeting, sounds and automatic attack. CS-036, CM-010. |
| internal/game/entities/TMHumanPackets.cpp | 1–139, 140–330, 331–541, 542–720, 721–920, 921–1119, 1120–1295, 1296–1499, 1500–1684, 1685–1856, 1857–2072, 2073–2245, 2246–2390 | `a61fdc6d042236b6402656d97a272ce0477e5c3735e9e2d573de1581e5cb5184` | Movement, actor removal, equipment, resource snapshots, chat, trade and visual dispatch. CS-035, CM-011, CL-008. |
| internal/application/ChatListRows.h | 1–54 | `6013b83df181fee75894ba3eb780e7aaf292bc3da5f64752f4ba03866614a5e3` | Two-row text split and ownership transfer. |
| internal/application/MountHealthContract.h | 1–19 | `18e405033758d769f59ec261f4c2e463f37bd2fd69208ed4c85e37b6adff2894` | Mount maximum table and living-mount update predicate. |
| internal/game/entities/DeathMotionPolicy.h | 1–87 | `d7f792cccd1e447bf977c9d9925eabef05e5423ad8d1cd46ccd6562d2c9403cd` | Death, movement, resurrection, respawn and recall gates. |
| internal/game/entities/GroundItemPresentation.h | 1–79 | `eb8dd6aef0f3ce8edddd2f26e92305da71feb742d242e68cab6b443f7efa1eaa` | Hover range, coin amount, material layers and buffer ownership. |
| internal/game/entities/HumanVisualPolicy.h | 1–133 | `760fe6705fdbd7c61467a19fd6a57b07e99a205e3e673bfa12389d875a518d28` | Effect visibility, animation table selection, mount appearance, guild labels and locale fallback. |
| internal/ui/MiniMapLayout.h | 1–23 | `16127d1f276b4e7574bb441f0f2f0fe04cf341a05cceeedd23db066062aa14b9` | Hidden, compact and expanded geometry and scaling. |
| internal/ui/ResourceBarProjection.h | 1–24 | `cff1c40aa6fd7012d8efa2f75089c7abee3cb92e0534cf4174d346c9b75261a1` | Vitals projection and zero-HP visibility. |
| tests/HumanStateSafetyTests.cpp | 1–177, 178–316, 317–373, 374–477, 478–586 | `39c899b8358e13e11f3bfbc78c614aec26f4b35b8c06e3e2472bfbc4d7cfbf9c` | Existing ground-item, route-bridge, effects, locale and snapshot checks. |
| tests/ResourceBarProjectionTests.cpp | 1–54, 55–175 | `dc2bb783444be8fde1c0f3c220cc25d917245704cbe4c13b3cbec80d58384b95` | Existing minimap, HP and MP, death and recall checks. |

## Batch 09 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/game/entities/TMHuman.cpp | 1–280, 281–477, 478–642, 643–825, 826–988, 989–1163, 1164–1322, 1323–1487, 1488–1649, 1650–1829, 1830–2009, 2010–2193, 2194–2360, 2361–2531, 2532–2704, 2705–2876, 2877–3018, 3019–3179, 3180–3376 | `d609a2660f24e9149627975bfdde2f3c1ad1470544781fa55a2bb4951f7bf4ec` | Construction, appearance, frame updates, device transitions, score and delayed removal. CL-009. |
| internal/game/entities/TMHuman.h | 1–178, 179–339, 340–491 | `fad117495834571e44008a29c4106c9e0170ff8cd4624b6580405fe444b4d742` | Actor state, ownership, dispatch and timer fields. |
| internal/game/entities/TMHumanAnimation.cpp | 1–147, 148–315, 316–478, 479–642, 643–793, 794–938, 939–1119, 1120–1293 | `1b9bdabfc87ffecbda78c317765c561ef0186230df618d8d5a5232606da4d7e2` | Clip selection, mount rates, footsteps, weapon sound and attack effects. CS-037 and CM-012. |
| internal/application/EffectEmissionClock.h | 1–25 | `58d2252723c5f312cc45867edf66e99d4bf5213fc81ec69e09919cd59ae3f3f5` | Discrete emission steps, visibility, clock resync and frame gap cap. |
| internal/game/entities/SkinMotionPolicy.h | 1–17 | `be455ff686e702bae8a23edf2c5ec6981a638787e831dc17fd63c62ed7aa26f4` | Stand-in animation skin table selection. |
| internal/game/entities/BaseCostumeLook.h | 1–38 | `439c40fc9edc6e6295ba97ac5adc46b536d874d9e97c4bbea3727adc9a374df9` | Saved equipment and default look reconstruction. |
| internal/ui/NameColorPolicy748.h | 1–29 | `06545317f558f52ebbf5c85351e70a8583280029c66bd315fb26c50b6572d10d` | Citizenship naming prefix and horizontal alignment. |
| internal/ui/ObservedAffectProjection.h | 1–68 | `7a6331aa4639f82645fb2aff66ab68b7a9d56cc1796f0befdab4547289e1a550` | Owner and observer visibility, icon projection and panel initialization. |
| tests/ObservedAffectProjectionTests.cpp | 1–42, 43–106, 107–129 | `c88866abbe7e15eace6dae85f6453107953489c660f4d003222f065d81c54dc1` | Existing checks for icon identity, panel ownership, visibility, death and reentry. |

## Batch 10 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/game/entities/TMHumanEffects.cpp | 1–178, 179–382, 383–566, 567–749, 750–943, 944–1127, 1128–1362, 1363–1539, 1540–1740, 1741–1948, 1949–2134, 2135–2323, 2324–2495, 2496–2697, 2698–2894, 2895–3087, 3088–3274 | `feff61558bfa2c96a0a4ebcc9c391f4f4b80d3a6497dcd8c4bcc045b57055047` | Cast dispatch, persistent buffs, familiars, avatar and monster emitters. CS-038 to CS-040 and CM-013. |
| internal/game/entities/BerielAuraPolicy.h | 1–45 | `e5cf931f88f5ec47efaf36398758c9f59381e7a3c23316405708c8662bf6d2ec` | Radius, clock and pending server weather restoration. |
| internal/application/ShadeGrid.h | 1–9 | `36fab155455e390a0b109dee92e0270c1f1cf73e35278f5ae1b3601c122bc9ba` | Grid dimensions, vertex counts and index-width limit. |
| internal/render/effects/core/TMEffect.cpp | 1–66 | `917df8eeeb7a2f8fb3f5da2c951981d04027875712b1559eb7ec5cc51908cfdc` | Base visibility, object lifetime and performance counters. |
| internal/render/effects/core/TMEffect.h | 1–37 | `8d866c397d18e8e17932eb16f7612e982545b45d34582f06bc8bde993eeebc4e` | Effect interface, visibility flags and composition mode. |
| internal/render/effects/core/TMShade.cpp | 1–149, 150–370 | `de752ca56e32d11e75999e99ea50368678447f1ce34a81a321069037998c20df` | Grid placement, terrain transitions, fade, DX9 direct submission and DX11 streamed geometry. CS-039 and CS-041. |
| internal/render/effects/core/TMShade.h | 1–44 | `dfa91d431813a324f0dc48d55111948848b0539449842e8a05452cbeeaf90644` | Grid ownership and caller interface. |
| internal/render/effects/core/TMEffectBillBoard2.cpp | 1–130, 131–251 | `34d733f94507923fc26ecc465cb617e4d389e0d7fabb780e4fda480109c2aab6` | Plane draw, fade, owner tracking and scale clock. CS-040, CS-042 and CL-010. |
| internal/render/effects/core/TMEffectBillBoard2.h | 1–39 | `d237c7a643901618b52d9be27b8b231e50b7818731b06d3d56b85b2bc1c8a6ce` | Animated plane state and lifetime API. |
| internal/render/effects/skills/TMSkillMagicShield.cpp | 1–139, 140–246 | `9cfd9a233b6899884bba75acb674aeca5d6bb53e178db20071e300ca37bee704` | Shield and cancellation draw, owner tracking, visibility and timing. |
| internal/render/effects/skills/TMSkillMagicShield.h | 1–33 | `45ba9999c8ca6777a35755817b085b008b8425b55ed4d4e14aaeef71fb1251ed` | Per-object shield color, phase and owner interface. |
| internal/render/effects/core/EffectGuards.h | 1–103, 104–141 | `cb3cc790e0b933b1f7d9e0a960a76f4b621eee1ddb514230dd2ebd3c9981d478` | DX9 vertex-buffer locks, shared mesh state, array and mask guards. |
| internal/render/effects/core/EffectTiming.h | 1–106 | `6c560ad38bd707700dd9ea892aef1d66f752779a17486d5f62140ddf25e6fa14` | Tick and swing-emitter helpers. |
| tests/FieldViewContractTests.cpp | 1–130, 131–287 | `d470f4efe3a4690b4e2122922e90e2dd87cfed583cf4a63f929d6466b958e746` | Field source assertions with focused camera, scrollbar and aura behaviors. |
| tests/SourceMethod.h | 1–90, 91–159 | `36aa7acbd5f0b27e410a59bc684ed1604e230cf550e234f84a621a0014e12722` | Quote/comment masking, source method extraction and helper expansion. |

## Batch 11 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/game/entities/TMHumanRender.cpp | 1–173, 174–315, 316–451, 452–620, 621–650 | `8dd1f8fd09e7fbd3e8b728b9c10dcff0b8e84fcccf7b1603d21c2b8012f0c0df` | Actor, cape and mount draws, delayed removal return, common mesh highlight and material. CS-044, CS-045 and CM-014. |
| internal/game/entities/TMHumanUI.cpp | 1–187, 188–407, 408–578, 579–744, 745–914, 915–1074, 1075–1237, 1238–1392, 1393–1512 | `6f1aaeb7c99616c7e584e278bbc17bfea48711e5bbec2691abb230fd5306a053` | Picking, dual label paths, health overlays, shops, guild marks, chat and minimap. CS-045 and CM-015. |
| internal/game/entities/MountRiderOffset.h | 1–178 | `6df7ffd03970256eb7ce28be7967067871aec762882d9e8682f5804197323a5f` | Native and imported saddle offsets, scale and fallback. |
| internal/game/entities/MantuaLength.h | 1–29 | `44a2cff00981cceee536f0cae0e78d87f1db9191d703d8d01330717117522665` | Cape table indexing, defaults and bounds. |
| internal/application/TabLabel.h | 1–33 | `dda06e49e9034326930bcbd93ea4f1e2b4b7724b71bcf6f4412ade8fbe56e202` | Command recognition, text copy and color fallback. |
| internal/render/effects/core/TMEffectMeshRotate.cpp | 1–189, 190–371 | `a8cbfc002f9094c56f33006e9b5c5c625dfddb816dbb6643f3662366976611bd` | Orbital motion, effect lifetime, material, optional billboard and both renderers. CS-046 and CM-014. |
| internal/render/effects/core/TMEffectMeshRotate.h | 1–45 | `3c41ae22cc824d74831427ee2397ec386b8f61c511ce468e6209116c6096af49` | State and borrowed owner contract. |
| internal/render/effects/core/TMEffectSkinMesh.cpp | 1–170, 171–346, 347–504, 505–667 | `1aa4afcdab3b4ad61303588434308f501044d122f4127de6a5db7af7e760c8ca` | Model creation, actor attachment, expiry, follow-up, draw states and device restoration. CS-043 and CM-014. |
| internal/render/effects/core/TMEffectSkinMesh.h | 1–50 | `0189405e59521bf406e14c3b2f831e3cde913decfa9844b5ebfd0cdd01863369` | Model and animation ownership and device callbacks. |
| internal/render/effects/skills/TMSkillSpChange.cpp | 1–179 | `243f281f5bc8f27e6e6b51d46871dd0862a77494ed127101f4bddeb6e758cccc` | Wings creation, timed ground light and particle emission. CS-043 and CS-046. |
| internal/render/effects/skills/TMSkillSpChange.h | 1–37 | `b77b84b721e6cf5f98dc95228788d59a8ed0a531d6a302142f522cb123bf1e0b` | Default state, light ownership and borrowed actor. |
| internal/render/effects/core/EffectRenderState.h | 1–23 | `9808179f62f96c965d26989f01c1fbcded8e78d15870a33f6cfe162e943036b9` | DX9 restore defaults and texture stage cleanup. |
| internal/render/effects/core/EffectVisualMath.h | 1–30 | `321e42e10785165d868d047f891287cffde3b27fa55eaae49d3d0e417d87e178` | Billboard phase, color channels and fades. |
| internal/render/resources/RuntimeAssetLimits.h | 1–17 | `5b6a0f55d272bc723db6417dd6b891a6189b1351ff0b891ea7bd1564945fe522` | Mesh, masks and texture table capacities. |
| internal/ui/controls/SProgressBar.cpp | 1–162, 163–174 | `5384d4b13625bab1296b05c0dc49bb4e893c9c083c9689b63e911417a97835c0` | Progress clamping, clipping, layer submission and reset behavior. CM-015. |
| internal/ui/controls/SProgressBar.h | 1–40 | `c542befc3289c1fa1a8fdfde56b0bc351d96f670b602d4e891dc7334e80673b5` | Progress styles, virtual API and geometry storage. |
| tests/MountRiderOffsetTests.cpp | 1–133 | `64c6b95e96f933d0c1c527d3e422a2cf79e733315da4dd54845be24abbda389e` | Sample offsets, production call and imported mount inventory. |
| tests/MantuaLengthTests.cpp | 1–21 | `69af691e2e85f27a1f7eabe425074c0faa8883c289c4412f81faf84381b94bdf` | Native table rows, cross-row semantics and default fallback. |

## Batch 12 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/game/entities/TMHumanAppearance.cpp | 1–170, 171–333, 334–488, 489–638, 639–821, 822–988, 989–1148, 1149–1290, 1291–1450, 1451–1600, 1601–1772, 1773–1980, 1981–2161, 2162–2342, 2343–2515, 2516–2679, 2680–2720 | `6025c29fb1d96a0f514699e7f6a7dfa6cbb1162ee34ddc1631ac6ef862cf47ce` | Body, mount slot, dye, refine, combat pose, scale and cape refresh. CS-047 to CS-049. |
| internal/game/entities/TMHumanMounts.cpp | 1–182, 183–356, 357–522, 523–685, 686–873, 874–1040, 1041–1230, 1231–1245 | `b89cb5900b6606b5d41ae3de2671b47ede0a613dd0e4d200b9752e4470f43b45` | Mount mesh and effect ownership, flight state, full-ID visuals and legacy selectors. CS-047, CS-048 and CM-016. |
| internal/core/BasedefAppearance.cpp | 1–147, 148–310, 311–505 | `800aeac9fe41574e14b3b668868620c53b46df23e4f62e03708a1504651d7746` | Model and movement lookup tables, mount scale, class appearance and town labels. |
| internal/application/EquipmentAppearanceContract.h | 1–14 | `c70a891d82e11622ed6115dd7a3f7d5cb46f33617bc137ec6df7fca85cbee446` | Equipment refresh conditions and pose hints. |
| internal/application/NativeCostumeSlot.h | 1–31 | `3b7ee54302c76bbd5c6554c53ee71b8eaf9c29b4c17a1a66e55e80ca275ce663` | Native costume slot and face normalization. |
| internal/ui/CapePresentation748.h | 1–58 | `5eed32aeaa2dd92dc06a3c436208f678874de190dbad7768551c9e8f7b920a87` | Cape row placement, selection and text visibility. |
| internal/wire/CorruptedCrystalAppearance.h | 1–44 | `f77d83dd2e57cbe3bce1a3c3d84c30e21f362253632b8cf5505425cf179547e6` | Crystal actor face IDs and scale override. |
| internal/game/entities/HumanCostumeRefinement.h | 1–19 | `99b86571ca667d64db3e3980caa11e953d41c7634ae0f9c539639a7dfe3f2909` | Costume exceptions to ordinary refine styles. |
| internal/game/entities/WeaponPoseRefresh.h | 1–18 | `fb922bedbcd9f08a205a72ef39f9b7fbab9ce34d634daf842d9bd786c7f31d44` | Weapon state fields that require rebuilding the pose. |
| internal/game/entities/MonsterVisualScale.h | 1–35 | `6cba3309362408d5b9192e6b514b437d361de55cbe9fb1f40d1ad32d65ccdd8b` | NPC scale, legacy signed conversion, upper bound and summon name rule. CS-049. |
| tests/HumanCostumeRefinementTests.cpp | 1–52 | `dac23151b8bf39c7a827dbb726d297537b89dfef1dd298942dadb166a8204451` | Full signed short membership coverage and int extremes. |

## Batch 13 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/game/entities/AppearanceRefinementRefresh.h | 1–18 | `a55bb22e8d51cdc229755bf9df7e537a0dd414183775a2897f4188cc1044ba86` | Preserve the active refine block while rebuilding the equipment cache. |
| internal/game/entities/EntityReentryPolicy.h | 1–12 | `70293536e0ec9eb04044e4130a3ae8b1169214c9d075a6f76841477dd9c6ae5d` | Deferred deletion, duplicate actor entry and local ownership. |
| internal/game/entities/TMBike.cpp | 1–53 | `53bdb5bd672b2a939a53c7b06499af3d2b68349929589b27bbd803a45f4948ce` | Motion, chunk filtering and proximity sound. |
| internal/game/entities/TMBike.h | 1–24 | `4c05e49606955595a02bf2f2c97e4dee1ec8a6d6f405c8b691f4a31af210f7a5` | Starting position and update interface. |
| internal/game/entities/TMButterFly.cpp | 1–126, 127–249, 250–349 | `9d387d2431819f19c7732916874d8a3358d1c9655745c90182d88da3e8d2e093` | Ambient and actor-owned motion, sound, material, alpha state and reset. CS-053, CM-017. |
| internal/game/entities/TMButterFly.h | 1–28 | `83db5d299f1659722f63b6d331c82b2a9b0403fce11bfd5f989ab65dbb9ddd25` | Mesh lifecycle, movement parameters and origin. |
| internal/game/entities/TMCannon.cpp | 1–135 | `3c2bb9f43d5f55db084dcbae7f745ae2d32ba39e057999c56e9191e19bcb4a9a` | Recoil, muzzle effects, sound and shot flags. CS-050. |
| internal/game/entities/TMCannon.h | 1–33 | `0ee1211781dd2f0455086092e42037db698b9e18b62566ade72ea4339989ffc5` | Anchor, facing, offsets and presentation flags. |
| internal/game/entities/TMDrop.cpp | 1–92, 93–156 | `9a4f050b627ff217ad425ec3b8dc395fcf4ee324ea0c2d669d0d4da746508f1d` | Particle setup, both renderers, integration, respawn and splash sound. CS-051. |
| internal/render/effects/weather/TMDrop.h | 1–27 | `b4ed933c191b5b83f4becb432a9de4fefdb4ba45ecdea964f1dd36da3f1890d9` | Ground effect interface, clock and fixed storage. |
| internal/game/entities/TMFish.cpp | 1–157 | `f5d5d0e75e640e35c0963ff6b11c6c4099ecb40edc94bbfc0300e63191c573e0` | Ambient motion, initialization, material and reset. CS-053, CM-017. |
| internal/game/entities/TMFish.h | 1–29 | `38809a51349480b168b41d85565472f80b041e99c412805b9f7f30d0b10a0427` | Variant, timing and source position. |
| internal/game/entities/TMGate.cpp | 1–124, 125–251, 252–378, 379–493 | `e55f2f36df737b79b947633cb702bd6acbc4aede6e2c5301d6fe879b7f701319` | Item setup, effect ownership, render branches, masks, transition and picking. CS-052, CM-017. |
| internal/game/entities/TMGate.h | 1–56 | `5f31c1120390f2dc9e17c875fb43843d7cf7f8448802e9ab7b8233d037b37b45` | Stable and animated states, geometry and collision stamp. |
| internal/game/entities/TMShip.cpp | 1–128 | `1c2fac87855d5fb4ef7f47d5d1dfb2ef4013ac3ff523009ba8d71526b39dcc27` | Mesh lifecycle, transforms and opaque skin drawing. CM-017. |
| internal/game/entities/TMShip.h | 1–28 | `2e55f2bf586aad72e0307e78806f6fe97720fe9bb56ec370f001f6ea42b26218` | Skin state and ownership interface. |
| tests/ReceivedPacketDispatchGroundItemsTests.cpp | 1–48, 49–153, 154–248, 249–334 | `143dea81eb8513fb489214f96de209f0ce27803b8d434f398773e5cc8c6400dd` | Existing mask, send, pickup, drop, spawn, update and removal contracts. |

## Batch 14 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/game/entities/TMArrow.cpp | 1–120, 121–225, 226–353, 354–479, 480–600, 601–705, 706–791 | `06d87db9e328aec68205f49c54e8f6c3472a77033ab7c19aae5684783b24da6d` | Asset selection, bounds, both render paths, lifetime, trajectory, trail ownership and impact. CS-054 to CS-056, CM-018. |
| internal/game/entities/TMArrow.h | 1–50 | `1be23bdb949b03dc47a7d7c2b230d129c57de56cda21a9b70a515d056ce11541` | Arrow state, beam reference and emission clock. |
| internal/game/entities/TMItem.cpp | 1–103, 104–222, 223–350, 351–479, 480–602, 603–739, 740–852, 853–952 | `53f509a2e1bed1efaf95139a8ecb289b2dec2c302932fb38df0de32a50abdacc` | Materialization, labels, effects, material, both renderers, picks and cleanup. CM-018. |
| internal/game/entities/TMItem.h | 1–46 | `80c0f629cd64729848e885438b2f82f6863b028706ad71c0cf481cfe915767bb` | Item state and effect and label lifecycle. |
| internal/core/BasedefItems.cpp | 1–147, 148–303, 304–464, 465–612, 613–761, 762–902, 903–1047, 1048–1165 | `f7417c8aadfce5bc582e61571deb77451b6b582b72d53722a93a55eb79086b86` | Item stat, class, equipped slot, refinement, quantity and effect rules. CS-058, CM-019. |
| internal/core/GroundItemCollision.h | 1–32 | `dcc47fe678e7b4dd8251dd88d25cb182d352aecd388832b1edaa5f460f055e0b` | Local bounds, mask stamping and base height restoration. CS-057. |
| internal/core/NativeItemVolatile.h | 1–40 | `485679407e00c3f6df7bcbe74f727787822162db1499acc6ce3d12d172a00b55` | Native type 38 query and signed effect values. |
| internal/ui/ItemEffect.h | 1–183 | `dcc0a5818bf5051094421c0135fcd94c47ad27d713ba81b804817b7c8735aee9` | Catalog effect IDs and use by item rule helpers. |
| internal/wire/GroundItemCreateContract.h | 1–22 | `72a1a301774322b6f281ce0a28407e7a4ed1a4bb7619bcfc37b86fb3f1b67789` | Item snapshot opcode, size, field offsets and index validation. |
| internal/wire/GroundItemStateContract.h | 1–14 | `c2d1f66bdb9bf4f7b7d4d0d6b8e2947e853c74dc9aa757da0039a0f7e0ec05c8` | Ground item update and removal framing. |
| internal/application/FieldCoinInputPolicy.h | 1–95 | `ea42595bfea96483ee3834d853c6461bd778745552767d4bdd7d2638a49ee901` | Prompt mode rules, currency limits, text sanitization and read order. |
| internal/render/effects/core/TMEffectBillBoard3.cpp | 1–8, 9–54, 55–133, 134–187, 188–203 | `851a9ccbdcf38a548fb41774b507339d8940347b8087773654f79f8f6d3d9e13` | Beam geometry, both draw paths, fade, expiry and shortening. CS-054. |
| internal/render/effects/core/TMEffectBillBoard3.h | 1–42 | `bebe3d9a78ac613759c0aeb463decc2106841a6cf05b8a57e29a53e69096bb8c` | Beam lifecycle, members and draw interface. |
| tests/FieldCoinInputPolicyTests.cpp | 1–99 | `52bff64cbe971bd3066d43ba0512939677a4e27f5c48fd12efb2426e0cd1d33b` | Existing prompt oracle, limit boundaries, source selection and byte rewrites. |

## Batch 15 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/app/scenes/TMFieldSceneInventory.cpp | 1–150, 151–300, 301–450, 451–600, 601–750, 751–890, 891–1040, 1041–1197 | `eb5098f22f2fc3c1f0a5fbe941465fc278bb227164fdbfb8e9547869dc53ff6e` | Grid binding and slot mapping, panel and prompt cleanup, drop and pickup, shortcuts, mount feeding, capsule naming and legacy bag. CM-020. |
| internal/app/scenes/TMFieldSceneInventoryPackets.cpp | 1–143, 144–295, 296–449, 450–583 | `986fca689f72d7f269728503244054a524ce2805eb928942325a1bdd8864acef` | Item acknowledgements, ownership, cache and visual updates, cargo gold and capsule cache. CS-059, CM-020. |
| internal/app/scenes/TMFieldSceneTrade.cpp | 1–140, 141–280, 281–420, 421–550, 551–644 | `6c4fa6a0d06cd6fa2e2d47302ff50e59519f2fcad80cecd995297ce8ae8adc0a` | Trade and shop transitions, grid ownership, offer snapshots, purchase request and close cleanup. CS-060, CM-020. |
| internal/app/scenes/FieldSceneInventorySupport.h | 1–5 | `d60285616f8a320ec2d6d96ff9c506eb6a5a8923868f8f72983de7477e56bd5c` | Shared compatibility slot rejection. |
| internal/app/scenes/FieldSceneTradeSupport.h | 1–12 | `25cb41023384787493fbc349f34e2c617a71e761e1d3a1771e82c5ece6f4ef2e` | Offer initialization, diagnostics, confirmation cancellation and visual release declarations. |
| internal/app/scenes/InventoryCellSlots.h | 1–33 | `c897b1f601421115434c3b8e5109e472886042b3e15b82649c6dd0755ba4fd1e` | Reverse Carry and Cargo mapping and rejected presentation grids. |
| internal/application/ApplyCargoSlot.h | 1–22 | `5767cd46fa03d114686e3804ccb3f80032cdb828fb6aeb1b7fb8115f34ae59e9` | Reserved slots, copy bounds and aliased input. |
| internal/ui/GridInsertion.h | 1–72 | `552f9c483ef911f73c69114b3ab7ccb753fb6eb3bb774f91f2d5ffb8a9bbf290` | Occupancy bounds, overlap behavior and visual-list ownership. CS-059. |
| internal/ui/SControlContainer.cpp | 1–120, 121–257, 258–417 | `9f1a1ab23bdda5283a9c58c03da66c268617251ace0ddabab5390d275ac191c7` | Modal mouse dispatch, focus, character and IME routing, draw traversal and native ID lookup. CS-060. |
| internal/ui/controls/SPanel.cpp | 1–113, 114–159 | `180b1f7e3a3d1453ec345a4bb96f2104d86e5601e5ecac8c600b497bd5e7d73e` | Panel ownership, drag, visibility, hit testing and draw submission. CS-060. |
| internal/wire/InventoryTransactionContract.h | 1–71 | `286a5fb4cacc3ae1db06a0284aab31b392be700ab612950d497270b0088e4061` | Swap and buy envelopes, slot domains and cached swap mutation. |
| internal/wire/CargoGoldTransferContract.h | 1–11 | `332327f3a1311370fed04dc02ef31b21c74bf0b7b39321035d735de5570a0f6e` | Deposit and withdrawal framing and snapshot ordering. |
| internal/wire/PickupConfirmationContract.h | 1–17 | `a2450578ccf0eb0ec09b0e5b56a13f378675058bc3b95a299d3d66c7d25afc19` | Pickup acknowledgement size, destination and slot bounds. CS-059. |
| internal/wire/AutoTradeContract.h | 1–16 | `1d4675a8f818daedcc4a8d0cc18353c812ce2fd890c47ced5e9f28f4a505f198` | Ghost shop snapshot layout and field offsets. |
| internal/wire/TradeCheckConfirmationContract.h | 1–13 | `caa74d082e5c8b88924758405faff0430809652378c8b0561c5bc77d5f7fee7d` | Header-only trade confirmation size and owner ID. |
| internal/wire/TradeSessionContract.h | 1–24 | `d75a51c49134bdd1662e7d41e89f09c5e3b729f28733993918a65a697aaeb396` | Offer and close layout, size assertions and field semantics. |
| tests/CargoSlotTests.cpp | 1–37 | `6e7b1f52db9c8b14df72c2be740d0d113911293d7dc48024f54df514191977c4` | Existing slot capacity, rejection and alias cases. |
| tests/ReceivedPacketDispatchActionsAndInventoryTests.cpp | 1–128, 129–254, 255–380 | `01d478c82b1fd88696da2352bca242cfac99c1337e539df3742c8ebd553ec0f6` | Existing movement, shortcut, swap, buy and attack framing and domain tests. |
| tests/ReceivedPacketDispatchTradeTests.cpp | 1–107, 108–214 | `4c6107a7b9db66500fd5bfac533368b709754fed1b4d0672259d33c80b1f3f3d` | Existing trade session, acknowledgement, closure and war information tests. |

## Batch 16 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/app/scenes/TMFieldSceneMerchant.cpp | 1–147, 148–290, 291–441, 442–583, 584–718 | `09ddf50df4629a8dee704b6e934b89112c8cc3690bdd0f808af59b207b103a3c` | Shop lifecycle, NPC binding, catalog and browser transitions, confirmed purchases and sales. CS-061, CS-062. |
| internal/ui/SGridCommerce.cpp | 1–138, 139–272, 273–412, 413–545, 546–680, 681–814, 815–943, 944–1072, 1073–1200 | `92a28845f7992975c395ace0279273557a91ca80c2fc40e8456448adb74d23b7` | Buy, sell, trade, cargo, items, crafting and slot projections. CS-061. |
| internal/ui/SGridInput.cpp | 1–133, 134–271, 272–406, 407–540, 541–678, 679–812, 813–941, 942–1070, 1071–1186 | `ed805ebe7b9e6fe2508390c9519dd0fdb4a05751dcdaba094a864e7d1d41eba2` | Drag and button dispatch, quick moves, inventory use, skill casts and trade locks. CS-028. |
| internal/wire/PremiumShopPacket.h | 1–101, 102–193 | `ed8f0dc756fbd213235f33583f79134274ef61445f6d9af162cf6340398fd964` | Premium sizes, versions, catalog state, balance and compact slot contract. CS-061. |
| internal/application/ScopedReentry.h | 1–17 | `85d1b7adef95332bd09163265578243265f8bb4ab6e1613e382d7bc5c63451a7` | Scoped gate and ownership release. |
| internal/core/NativeSalePrice.h | 1–18 | `1bda899411fdcf73d513bf3cf0cb6b3ed973cee70b1e39de9e6a066d6f513e64` | Sale price classes and nonpositive item values. |
| internal/ui/GridInputPolicy.h | 1–59 | `00ab56551d81ec0461ffddb90287ec7540dcc0d3c36ef995d93cd0b1b4875a58` | Input intent by grid role, character state and modifiers. |
| internal/ui/HuntressMerchantQuote.h | 1–12 | `243b1625d9f37410bdba13ddfb2591aaa0e90c13c050beb261ed56b8cb177911` | Class, learned skill and mastery input for purchase quotes. |
| internal/ui/NativeSaleQuote.h | 1–44 | `2a4d19b01f74e2cfbde2d448107338b910b9b793c42aac403679e38bfd007285` | Native quote currency, route and price classification. |
| internal/ui/SGridSupport.h | 1–26 | `ff7ad30436578c26a345ea412ecaa466c518d13da3c8ccc25bf176ca24d95023` | Mouse alias release and quick move declarations. |
| internal/ui/SellConfirmationText.h | 1–53 | `fe0715085b4b95c98c1f639544ca53b0cdc9862a710cd7085d5c2c7a3693e0a1` | Price confirmation text, limit and item name. |
| internal/ui/UnsupportedItemFeatures.h | 1–9 | `3b428bc47c88908ab6102b44de1fa6184c0870e9aaaf80360908a05a3c095cff` | Fixed disabled legacy extensions and tooltip policy. |
| internal/wire/QuotedSalePacket.h | 1–23 | `3dc55874c2955defc0d83c563b73bbb6e4dab3516adc70b791757778c89d6bc1` | Quote request shape and immutable sale fields. |
| internal/wire/ShopListContract.h | 1–13 | `354fcd02cb510317cb9cc5a68dde92918fd323d61c91c390c0cb3cc191ef7798` | Shop list size, cells and tax offsets. |
| tests/PremiumShopPacketTests.cpp | 1–126, 127–246 | `1fce0748fb425cd39370166218027ea1855587bffdaefc66588330a4aec764c3` | Existing catalog, purchase, result, browser action and bounds checks. |
| tests/ReceivedPacketDispatchEntitiesAndShopTests.cpp | 1–135, 136–274 | `8433c3737479cbe82ddac90279c9ef5265d1039339d2147f72def12d63ae475f` | Existing entity, ShopList, ItemSold and CombineComplete frame checks. |

## Batch 17 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/ui/SGrid.cpp | 1–175, 176–346, 347–529, 530–696, 697–864, 865–1017 | `03c7b1d07b878eee035bac5ef1457dceb647566b7742ba46ff14359f689828db` | Item ownership, occupancy, wire slots, cursor fit, DX9 mesh lookup and native DX11 CPU mesh lookup. CS-059, CM-022. |
| internal/ui/SGrid.h | 1–194 | `9a197a8966d88ff6b56e131502eba4474b287d7da3e9615149481b0053474de8` | Grid types, slot geometry, ownership contract and shared UI state. |
| internal/ui/SGridItem.cpp | 1–146, 147–287 | `cd8c73943e0cc501284f10093a8e233e8add9c19f8275519af7a3327dcd35880` | Catalog, sprite and mesh selection, draw nodes, labels, deletion and hit tests. CS-067. |
| internal/ui/SGridTooltip.cpp | 1–146, 147–286, 287–428, 429–571, 572–713, 714–860, 861–1012, 1013–1164, 1165–1310, 1311–1460, 1461–1607, 1608–1748, 1749–1869 | `239dc5910185e83a0dfc49c8a681459fbebc0260e4aaf2d41727fea581530877` | Tooltip dispatch and bounds, shop labels, skill projections, timer, capsule and expiry. CS-058, CS-061, CS-063 to CS-066, CM-023. |
| internal/ui/GridItemPresentation.h | 1–109 | `9622ab3958840a814e0fc8c46e590c2f3595ffd96eb35c0dfb4d32c369ee316d` | Icon mapping, scale, centred slots, label placement and prompt fallback. |
| internal/ui/ServerSaleQuote.h | 1–25 | `a74f3b39a329af203b33cdb33e6ca4b3993b90f63819f15a4853fe34c1d77a9d` | Server-aligned pricing, range checks, discount and tax. |
| internal/ui/TooltipPolicy.h | 1–95 | `717d58dbf8a57616eb7fc32f16f771577c3a1614b12946c033b9e79fb87eaabb` | Tooltip rows, clock throttling, expiry, refine bounds and text append. CS-065. |
| internal/ui/ItemBonusText.h | 1–86 | `df1994e1dc70fac56b7097b7b7dffc87fbdc09d89b1e73fbaf3d0b8d1af87b43` | Shared item combat and ordinary bonuses, captions, units and refinement. |
| internal/ui/ItemHelpText.h | 1–114 | `a1e477cd65c24391fbc7f65d7c0d5a631a06915825f381773a7b495f81f3585c` | Help parsing, record publication, fallback prose and tooltip geometry. |
| internal/ui/NativeInventoryGlow.h | 1–45 | `87edcc09cd355fcfb5e928dbd8f7cb54eaac6b0d16a0b7b55472025bb98c058b` | Item-specific palette and clock-driven modulation. |
| internal/ui/SkillRequirementPresentation.h | 1–34 | `bc2e3de361c3e523fbc6611251c12776c5f8a6818ae1842e6fce38507d53d577` | Skill-book lineage, mastery captions and class-dependent mana projection. |
| internal/ui/RenderControlList.h | 1–103 | `2ba95fb362895fdbcb051c984c4711cbc31a5c65280b39ebfb7b37766ef04bca` | Non-owning list, append, duplicate handling, removal and frame lifetime. CM-021. |
| internal/ui/EditableTextBounds.h | 1–64 | `f8d3c4ba6abcb84ccc0cee6525812aeb5483be1c58766fe8ab3435c23428bb12` | Display capacity, mask, caret and bounded prefix copies. |
| internal/ui/controls/SControlBase.cpp | 1–125, 126–251 | `e790d376574a846cdd3e7a78a7a0ffa752166ef4edb4bcc53f1c257839cee0b4` | Widget defaults, positioning, hit boundaries and draw-list bridge. CM-021. |
| internal/ui/controls/SControlBase.h | 1–129 | `105052c3a4d1834a46df58cd7b31542c7566d15db060ef289853b479490e2f1e` | Serialized control types, widget state and dispatch declarations. |
| internal/ui/controls/SCursor.cpp | 1–170 | `62dd16e99951207aaf1d4a4ddde1f12d227a268fd46add3643a05c4c732166a7` | Cursor creation, input, drag geometry, copy, attach and detach. CS-067. |
| internal/ui/controls/SCursor.h | 1–40 | `1428d9d01c2a2138f81e100c34b367f1877d0557f5a326c713bf2c5e70603e0f` | Cursor state, borrowed item and preview scale. |
| internal/ui/controls/S3DObj.cpp | 1–66 | `3cbe1ccc0c6ac498e6fea1aaa76b946312c3db23f28cad24f12ce4324833cab7` | Default UI mesh control, event forwarding and node lifetime. |
| internal/ui/controls/S3DObj.h | 1–18 | `8bb214cf40a6f536eb88d4f8abc0f6076aef69fc9196ad7bbe7e2ed015ab448a` | UI mesh control and geometry access. |
| internal/render/mesh/GeomObject.h | 1–56 | `9b0234cbe31132e65f77e10fdc39cd7187a28b123d654989845b4531f00c5c73` | UI geometry, text storage and list links. |
| internal/render/mesh/GeomObject.cpp | 1–73 | `c6100f68645e6a5bc7d056ef0b4263ec20b20c2f7c8d8efd71dee073237ade71` | Defaults for geometry, clipping, blending, text and list state. |
| internal/wire/CapsuleInfoContract.h | 1–18 | `f7cbecf93100859cdc1ace69550cf5ecc4c7f28147592452fe0b49911a836fbb` | Confirmation size and offsets for character stats, skills and quest mask. CS-066. |
| tests/UiGridSafetyTests.cpp | 1–153, 154–301 | `965f4f8d6e0eaa52a23b052ac4bb288a368056d2d641db701d26daeb2eb98da0` | Existing hit tests, layer insertion, clock, expiry, tooltip rows and edit capacities. |
| tests/GridInsertionTests.cpp | 1–150, 151–315, 316–472 | `c8312c3cf730f7319e351684e607540aa1f3c031fe9a918c8a7cc23948958437` | Existing quote parity, grid fit, cursor source assertions, insertion, occupancy and labels. |

## Batch 18 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/core/EventTranslator.cpp | 1–155, 156–289, 290–434, 435–578 | `c429f91e685363c97245549548988169df41f1bc28b73bc02be7fa1b39e913a9` | DirectInput acquisition, IME ownership and state, camera math, mouse and key dispatch. CS-068, CS-069, CM-026. |
| internal/core/EventTranslator.h | 1–77 | `39756957c758a86eea07b91ee192751d7f058b62537a93c9639b1237bb39eb69` | Mouse sample, key state, IME state and dispatch interfaces. |
| internal/core/CameraInput.h | 1–37 | `724e8c34d55fd211ac7a595332672adac8d3d996375a0848d2fc7ad0176397ee` | Sample initialization, acquire-on-failure and bounded zoom. |
| internal/core/CameraZoom.h | 1–20 | `2402d2a541e77a024c4217c7c7efeb36169c9e2437ae6b2aa59405f0c73646c8` | Camera limits and ground query padding. |
| internal/application/ImeContextBinding.h | 1–52 | `5b251907347f79e787ccb339cda887118bed09af43e6ab6db1330b0aeb275974` | Creation, association, restoration and explicit ownership. |
| internal/ui/SControl.h | 1–17 | `3db7b7177e2b67e3050fbc00713c43dd8e42313c695243515c5a59bce6aec640` | Widget library include dependencies. |
| internal/ui/SControlContainer.h | 1–40 | `c2826d490f42eaa22214208bf3bfa8a4a854cda66594ae740fd7b2ca41a082cb` | Scene ownership, focus and per-layer geometry pointers. |
| internal/ui/ListBoxItems.h | 1–86 | `a367dbeaccfefdf8dcc1c368953767efe0129eb8d30f71d83485265cca0f017c` | Fixed array ownership, unique insertion, removal and clearing. |
| internal/ui/FieldCaptionLayout.h | 1–53 | `3ec3f423234cfc337fadd56df4c17b36083d6a8f895b3515ff56b80be9a04102` | Scoped EN/PT panel geometry and neighboring row decisions. |
| internal/ui/controls/SEditableText.cpp | 1–152, 153–301 | `2233ec432b6742280f22c40dbcc971b94102b3aa93982cc1bdd569dcd919c4d1` | Text bounds, focus, composition, password mask, keyboard events and caret. CS-070. |
| internal/ui/controls/SEditableText.h | 1–49 | `341dc09ac6aab27e496f975651ac9d9298e02484cd63c140d79ab0626b6f9b32` | Text capacity, edit notifications, composition and focus API. |
| internal/ui/controls/SButton.cpp | 1–124, 125–234 | `18ba8b02b3483d8a199371246d71830ad5cfcb58679add0f7f26e1ef3cda3286` | Caption resources, hover, press, listeners, debounce and rendering. CS-071. |
| internal/ui/controls/SButton.h | 1–47 | `6f0b2310840bff197124b139080622cb4a4b4565f7ba75556e5e0f9563872fea` | State, caption readiness and ownership. Reviewed the local HasRaster change. |
| internal/ui/controls/SCheckBox.cpp | 1–55 | `73afbba7113f2af546f81236e68a1ad099e392b5e55c7789995234e9f9c9effc` | Resource state, mouse behavior and texture selection. CM-024. |
| internal/ui/controls/SCheckBox.h | 1–29 | `d0f78136dcf054e076199ffec2cf8a13d806d8e8b2ba41386104ebf52224dec9` | Checkbox state and control interface. |
| internal/ui/controls/SListBox.cpp | 1–140, 141–272, 273–405, 406–534 | `4ac95ef98350de1936c5cd28754b1b54a3be469f1c0d320f2bbb87877fbce8f3` | Row ownership and drawing, list rotation, scroll, selection, edit lines and events. CS-072. |
| internal/ui/controls/SListBox.h | 1–107 | `d606cb5c9ee390fc9988612fec74b281074880b4852fcc734204e7be6755e1da` | Row variants, viewport, scroll and selection state. |
| internal/ui/controls/SMessageBox.cpp | 1–141, 142–270 | `39723facaf05e876a186efe1fee608a0344bb15400c4fa2c56760cae8fd3bc54` | Modal construction, visual layouts, message split, focus and keyboard actions. |
| internal/ui/controls/SMessageBox.h | 1–54 | `5f56f29dbf2388e5fa68656f2996b314e551e693bc8763d04137c3d496c5021f` | Dialog types, child ownership and event API. |
| internal/ui/controls/SMessagePanel.cpp | 1–71 | `071c5e97f0325bd17073b2d63921fc416b8efb15ef5a77cda369dc9d5728bd8d` | Notification layout, timer-driven visibility, sounds and ownership. |
| internal/ui/controls/SMessagePanel.h | 1–23 | `273f56fdfba7ea9c1ad3e34664bb0011c4d85741b5081b0eae197773b345cb5f` | Text and panel handles, timing fields and event interface. |
| internal/ui/controls/SScrollBar.cpp | 1–112, 113–207 | `e551a12e6428909a6e505560a5b822951848e2a913f3b2802a960d83982a2ff0` | Geometry, range, listener notifications, thumb and track input. CS-072, CM-025. |
| internal/ui/controls/SScrollBar.h | 1–57 | `7ad93192ee8bdfac0f7a2222b36b24fb01c556c44f34d245d2b8e1335d575c1d` | Orientation, current position, travel and child handles. |
| internal/ui/controls/ScrollbarLayout.h | 1–10 | `20fd62690454a5fdc36957b44b646a6ba58f05c5bf2b22bbab9abacaf94f5cbd` | Original-resolution and scaled arrow position. |
| internal/ui/controls/SText.cpp | 1–140, 141–280, 281–417 | `94f3b8a38fef5fc84870f4e0171736a5bccc72b5952acf34c404139234cf0493` | Text copying, number grouping, render-list lifetime, measurement and caption bounds. |
| internal/ui/controls/SText.h | 1–51 | `83ae8d9672f652e26537b485fe1fa226809527a324ea25d8051e54cb91aa81d5` | Fonts, geometry, layout and readiness. Reviewed the local HasRaster change. |
| internal/ui/controls/SReelPanel.cpp | 1–128, 129–254 | `84c3e0a1e5a06957d907c561cf172d7b7578e48d7fc7afc6a02c0f964b4f5ab2` | Reel construction, clipping, frame step, paylines and jackpot digits. |
| internal/ui/controls/SReelPanel.h | 1–35 | `aad2659b216311251fda17833e4b331c7a2c6a1f332a3a50dd52d5e1674688d4` | Reel symbols, timing, result and presentation state. |
| internal/ui/controls/SPanel.h | 1–25 | `a2a846ddca042f34209ebdfc6a343ec84269bc40771f8ca0f7d3aac967093f68` | Shared panel input and draw state. |
| internal/platform/windows/ResourceTextGdi.h | 1–29 | `1eab18d5b8c066448e1bd7afb82e007a1a92c7ebc21ff0f248c74d3c4da6e7a3` | CP1252 decoding, GDI draw and measurement failures. |
| internal/platform/windows/SingleLineTextLayout.h | 1–70 | `e75ef16cc6c92a95506a8d4ff1b48e28b447467e216b0087e61d56f5f5d6b437` | Bounds, glyph width accumulation, ellipsis and invalid metrics. |
| internal/platform/windows/FontGdiResources.h | 1–121 | `dadb506f2997df7603928053432c6738cc256e62f44046bade04f9af5de50179` | GDI resource creation, rollback, retained handles, font settings and ownership. |
| tests/ListBoxItemsTests.cpp | 1–120 | `e23860ef5d336f1480f193e2829b880a498d107a913fa8f87f4a23700e566db5` | Existing fixed-array ownership checks and production bridge assertions. |
| tests/SingleLineTextLayoutTests.cpp | 1–119, 120–237 | `0d99e673e1d1c679e246f53903721a21621655ead5b6c5909f4e85ffad366cbb` | Existing measured EN/PT widths, real GDI pixel checks and font release. |

## Batch 19 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/app/scenes/TMFieldSceneUI.cpp | 1–177, 178–340, 341–471, 472–628, 629–786, 787–949, 950–1095, 1096–1240, 1241–1383, 1384–1549, 1550–1700, 1701–1792, 1793–1918, 1919–2055, 2056–2194, 2195–2294, 2295–2428, 2429–2478 | `bd7c584fb1d4475dc5f748d255209e625df4518bedecbd9207e6ff071996fee1` | Field widget binding, bootstrap, score, affects, channel selection and EN/PT layout. CS-073 through CS-077. |
| internal/app/scenes/TMFieldScenePartyManager.cpp | 1–144, 145–286, 287–421, 422–461 | `d8c35fec3168580d1391e74f2d2a60111f88ba133ee452ce3510f1b2c0f86e06` | Party requests, view revisions, result correlation, password focus and panel lifecycle. |
| internal/app/scenes/TMFieldSceneChat.cpp | 1–118, 119–226, 227–331 | `9796308accf8ea32bb5aaf1de5a28b5c8834fb6e5294e91afe7647f3a185eb34` | Chat mode and target selection, history, scrolling and macros. |
| internal/app/scenes/FieldHelpControls.h | 1–69 | `c82f5c29a81385062623f41f43aab0ca7b7b92691803e22c13c67aae22df0083` | Native Helper controls, tab indexes and page visibility. |
| internal/application/NativeSpecialSkills.h | 1–19 | `f0d39afe3b9660879d1181c585fc158230e96588d3824b28914348ed2aba9de7` | Skill ownership and hotbar filtering. |
| internal/core/ServerEndpoint.h | 1–95, 96–151 | `70024c2dfbffc4b21acd2203583e1f6d63749c3f132f350f06d12e3ca21fc52b` | Endpoint bounds, group mapping, sparse channel mapping and ticket parsing. CS-073. |
| internal/core/ServerStatus.h | 1–41 | `77e14e4513c09e3eee02c66c515b1420bbdd0feec37513996baab2410dfcf8b9` | Status text scanner, number bounds and missing entries. CS-074. |
| internal/core/ServerChannelLabel.h | 1–24 | `4b72901fc7036fbc267ae2ba1fdf96fbff9eb16f4cf97e67c4da4d469c2179c7` | Bounded localized full-channel label. |
| internal/core/BasedefSystem.cpp | 1–54 | `d78b3488f979c0d0fdd00d10077612596ee457324962aabeda7be1657a433925` | UI scaling, HTTP cache bridge and days since epoch. |
| internal/core/UiLayout.h | 1–37 | `ba4d64726589f2a22f5a6e354656ea248018d4c908eec6de9bd75e6c88abb663` | Resolution and two-axis UI layout scaling. |
| internal/core/ServerListAsset.h | 1–41 | `30a31d78b508f53ee9856b202a18f615bebce9b5aaf345a8bee960c1fa012033` | Explicit local override and exact-size table loading. |
| internal/core/WYD748Assets.cpp | 1–138, 139–280, 281–397, 398–544, 545–691, 692–810, 811–950, 951–1075 | `9eca93bcda45e55da2bd3173eb16d8f9a1120a87d464aef56c148855e593b5ee` | Asset root, bounded text, texture and skill tables, item effects, server names, config and RC translation. CM-027. |
| internal/core/WYD748Assets.h | 1–147 | `c4f3d4e2668acd751c25084f9411dbd14154257bfdc272a69b9a4ed6566b4369` | Decoding entry points and ownership of caller buffers. |
| internal/platform/windows/ChannelStatusCache.h | 1–92 | `bd630ba4522d61f67d6f113fc987b0501815556332e083c8ababbd8d9d5d8294` | Worker lifetime, cache and result publication. CS-074. |
| internal/platform/windows/ChannelStatusRequest.h | 1–29 | `2af80d6412d37c339b642c9f08b395adfb5da095abf2bc3bcda63e4a7e6792a0` | WinINet session lifetime, timeouts and stream completion. CS-074. |
| internal/platform/windows/TMFont2.cpp | 1–140, 141–265, 266–351 | `6a0635d650e7d7f0b9de5f092337170af240004c93797949efb8182a5d13b8d8` | GDI rasterization, DX9 managed texture and DX11 cached mask paths, failure and draw. CS-075. |
| internal/platform/windows/TMFont2.h | 1–68 | `4fd69bfd9dccdd6b1b50aee093eb3650937f1e72cbbd19c0d9535b5069393fa9` | Text buffer bounds and backend-specific ownership. |
| internal/ui/NativeScoreHud.h | 1–133 | `8efea0b61e5b1625d13c9a7985044e256c3315148d219e6bf32b7843da592bac` | Score labels, potion summary and hold-to-repeat state. CS-077. |
| internal/ui/GuildNameDirectory.h | 1–79 | `809045ab23b1b8d819ded0b212b2e2fdc0c4ad4fde02870649db7ec30f8d5f2b` | Guild identity, directory refresh and bounded display names. |
| internal/wire/PartyManagerPacket.h | 1–84 | `d1248df9262381b9349014048ea92d43749969b228e4006d9de00b9d167fd1a9` | Party wire sizes, fields, validation and status codes. |
| internal/wire/UpdateScoreContract.h | 1–17 | `96272e72032c51dcf6b021880016c44af1fcc1fe8084bdf5d2b7138eb3163c20` | Score packet markers. |
| tests/NativeScoreHudTests.cpp | 1–165, 166–305, 306–415, 416–499 | `f5eeb582e9cadb37b26adaae5978644c9f335eaa61b93e168ab3403b8ef04218` | Existing HUD, help text, cape, skill and hold-to-repeat checks. |
| tests/ReceivedPacketDispatchMessagesAndServerListTests.cpp | 1–114, 115–227, 228–341 | `c6b77d28ee105fb282662544e2124dd2f147255797e46881e64a2e9b4c5bcbf3` | Existing message, channel migration, endpoint and sparse login row checks. |

## Batch 20 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/platform/windows/dsutil.h | 1–169 | `452b12557ed44345d3288035bbc9551e46aa196f2de9e876af0a0b708127474c` | Sound manager, playback and waveform data ownership. CS-079 through CS-081. |
| internal/platform/windows/dsutil.cpp | 1–160, 161–305, 306–434, 435–560, 561–712, 713–863, 864–988, 989–1071 | `0564a5be8fec1755d25e91b6115f58622418af6f8ea27f6ef0035ade10b183f3` | DirectSound setup, buffer reuse and recovery. WinMM read, reset and close. CS-079 through CS-081 and CM-028. |
| internal/application/OwnedSoundBuffers.h | 1–19 | `f4a51f2b3b4637b03056662f94ac547d75522e627ca5dc731187e1f8e920360b` | Allocation and release of DirectSound buffer arrays. |
| internal/platform/windows/SoundPlayback.h | 1–38 | `43b7bf13d5e883aec772066f641ed185109b92e117c5324878fac73c80bd26f8` | Mute and pause status policy. |
| internal/platform/windows/WaveFormatChunk.h | 1–25 | `73950f177ebdfae66c3c09862d7315eb13f9279893cb2266eb1fbab11ab8b6dd` | Fixed and extended waveform format lengths. |
| internal/render/resources/TextureDecode.cpp | 1–110, 111–208 | `ea5355c01577e5d95b5cf4aabc3e0c42fe4307d35dc08d8c362c95c33a37b75f` | Wrapped DDS and BMP decode, alpha masks and compressed format conversion. |
| internal/render/resources/TextureDecode.h | 1–27 | `b3495f45157ab2bdc0788e609819e91f8958185bbb0076292ff8b3a0694031e7` | Shared decode contract and upload inputs. |
| internal/render/resources/TextureUpload9.cpp | 1–92 | `0db04397846034d7534cbfacbfd6527d80325503821552368369ebd8dd1d6917` | DX9 managed allocation and upload of mip data. CS-078. |
| internal/render/resources/TextureUpload9.h | 1–14 | `2e8493537b09d7966cb4bd206dce1a2c287a769550d4753e3a0236d2a974d0ed` | DX9 upload interface and direct dependency. |
| internal/render/resources/TextureManager.cpp | 1–157, 158–300, 301–425, 426–563, 564–704, 705–844, 845–987, 988–1131, 1132–1250, 1251–1329 | `92aa225860276839b3669c50e2a52b0cabb13f0624b77c4846c02313863dec04` | Texture lists, wrapped assets, load policy, UI copy, eviction and resource release. CS-078 and CM-029. |
| internal/render/resources/TextureManager.h | 1–158 | `8fb6eb0d8fa3cb51498b04247d05b460b8a1b7c0f0735118d4b995d265545182` | Shared metadata and DX9 device objects. |
| internal/render/resources/ModelTextureDirectory.h | 1–92 | `ed2f11046f80068cf1cbeb427da94bf646115b80a9dd0f2037774312a6339ed2` | Texture path classification and checked texture slots. |
| internal/render/resources/UITextureSetList.h | 1–101, 102–205 | `31967bff167ccca7eeed1b07948dc26eaa7f2384bff456edc5b2722b582ef99b` | Legacy and wide sprite descriptors, record bounds and list ownership. |
| internal/render/d3d11/TextureUpload11.cpp | 1–108, 109–205 | `43f499b57b6668047e9508a764f38bdf0f3c3f506fb89388ed6955561608e47d` | WIC lifetime, mip generation, compression, subresources and shader views. CS-078. |
| internal/render/d3d11/TextureUpload11.h | 1–80 | `a4e646cf00b3cbb2cd8ffbe2b9178c98db6189997b32c0b75f149a26727133cd` | DX11 image policy and resource owner. |
| internal/application/WrappedTexture.h | 1–45 | `14836b99fae67e795fdb98554f1ae16cd441bf326b4b14d80242b34138effe09` | Container header and DDS metadata checks. |
| internal/platform/windows/AssetFileOpen.h | 1–32 | `f3a7f9c8cb9019aabf317f953c081aca3db93699ebf6a841bd3fb21d6c5e52f8` | File sharing flags and buffered asset open. |
| internal/application/TextureRegionCopy.h | 1–138 | `0e001f377844f67ced81a832749d2c9ac32a4973e03849bd9f9bd80deb0eef40` | Copy formats and clipping to both textures. |
| internal/application/MissingAssetCache.h | 1–34 | `c3de6a4249f908749791a7bf940f120b7cf6c830bc0f995fa2d715a416c33b97` | Bounded missing-asset retry state. |
| internal/platform/windows/TMPaths.h | 1–63 | `d7be53dc5804c98d4df0b13cbd245a49a0f96ce3c8146234c7a93bb6156d6854` | Asset directory and file constants. |
| internal/render/FontMask.h | 1–19 | `1ad96936669ea15a3cd12aa94e8317da589a64870742d7791337f2a588c75020` | Shared text draw data. |
| internal/render/ScreenTexture.h | 1–9 | `82b75614d48d2e40f2ced8b13414f94906bfe3f781ae5904ce70a734a8077a29` | Screen texture source selection. |
| tests/UITextureSetListTests.cpp | 1–104, 105–191 | `26751fcb544a109dc854b40de6cf2cdbc784c4c876242c2c9bb0ea839446a7f1` | Existing tests for legacy and wide texture lists, path validation, and partial entries. |
| tests/D3D11RenderTests.cpp | 1–135, 136–259, 260–389 | `1af8a79ec6134227f8eb0697b009bd5d7bdff42a60549f81973f2bf183b90bb7` | Offscreen blend, depth, device recovery, terrain retry and alpha textures. |
| tests/D3D11RenderTests.vcxproj | 1–42 | `0fea25eccb9bd6d337a9f69118e43063c83db5b550fb61f4840c0ad46262bb85` | Win32 compiler and link settings, output and DirectXTex inputs for the offscreen tests. |
| tests/D3D11Offscreen.h | 1–98 | `3e4f7c002ca4a8be4d0f994fc4bc3035af0832c30c5bfbf48215dceb5a9cef58` | Readback texture, pitch and map lifecycle. |
| tests/DeviceResourceSafetyTests.cpp | 1–142, 143–283, 284–419, 420–451, 452–517, 518–573 | `2546e08bb1f609cfecd6e54d7913aac83cb8d3705c3790622575d49f24eb4ee6` | Existing parser, allocation, audio ownership and reset checks. |

## Batch 21 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/render/mesh/MeshManager.h | 1–113 | `05a5fbc5b70abd068bcc3665cbb856848fd0b203a6999e1e1e6db85411ec1656` | Common and skin cache tables, animation payload, mask dimensions and ownership. |
| internal/render/mesh/MeshManager.cpp | 1–124, 125–300, 301–455, 456–559 | `3226479ace802ea9b614f34987b5609536c11cf0fbe8f5ca8c436350c30bbb9e` | Two-pass animation loading, weapon aliases, object-mask read, cache release and failed common mesh publication. CS-083. |
| internal/render/mesh/MsaLoad.h | 1–116 | `0816d34fb5ec913fb27b8254709337e98ebd038b4ace412ea19aebdc16f9bf8b` | Header, range, stride and vertex-extent validation. |
| internal/render/mesh/TMMesh.h | 1–101 | `adeb140c809940b0acf10dd41758880aec9f75f3f781fd70981db1d02c1266cb` | Geometry ownership, backend API boundaries and the shared vertex layout. |
| internal/render/mesh/TMMesh.cpp | 1–161, 162–315, 316–459, 460–611, 612–754, 755–901 | `63c767b643a6e2fdf3f5fec1f1cf822ab2f999f6457ca075fc41ac1ada503b94` | Static mesh decode, UV updates, inventory transforms, DX9 managed buffers and DX11 lazy geometry. CS-082 and CS-083. |
| internal/render/mesh/CMesh.h | 1–59 | `27bc99b63af4bc3a971304386f9d065c435299e796ed608925d5b7908014daeb` | Part ownership, bone aliases, texture and backend draw signatures. |
| internal/render/mesh/CMesh.cpp | 1–145, 146–281, 282–421, 422–560, 561–697, 698–833, 834–974, 975–1158 | `00d4eb7867bdff5af466d8f6040a077b99d7974d8318dee021e9159720b0743d` | Rigid equipment, fixed pipeline states, skin upload, material and effects. CS-082 and CS-085. |
| internal/render/mesh/TMSkinMesh.h | 1–100 | `23401d9e65b0465648d52f163fa5a7119b148f55de7dc09665df00caee83722d` | Animation state, frame ownership and API for attachments, material and device lifecycle. |
| internal/render/mesh/TMSkinMesh.cpp | 1–150, 151–289, 290–423, 424–566, 567–701, 702–843, 844–966 | `cca81ba2ea4803927bf6d36478809a349dcc59bc6cb9d45ef624cf4638cc46fb` | Frame tree, skin selection, timing, blend and hierarchy with mount and swing effects. CS-086 and CM-030. |
| internal/render/mesh/SkinMeshLoad.h | 1–136 | `9c5d8e56b7cbe34ed9de81706e7bda65917d70f469f90f8cfa5ef4e71aeff5fc` | Payload extents, bone and vertex validation, packed weights and DX9 managed-buffer lock ownership. |
| internal/render/mesh/SkinAnimationIndex.h | 1–27 | `11a14ea2b0ebb1007f4a381ebfc08d6fae37f32191b18df573b20a110d88adfe` | Skeleton and cut bounds, with the skeleton 49 trim. |
| internal/application/SkinFrameValidation.h | 1–30 | `9271c24a8c01ec8fa47278e7e50b848c5b77ae7cf8cda0f88aa978846d668792` | Bone pair counts, duplicate IDs and parent order. |
| internal/core/CFrame.cpp | 1–165, 166–300, 301–440, 441–581, 582–711, 712–829, 830–934 | `0f01c9a35f89d29a0d0545a2e8d2bff671b390d7e5df3b583de512295ceab221` | Frame links, recursive transforms, hand materials and render paths, world-space attachments. CS-084. |
| internal/render/animation/skeleton/CFrame.h | 1–41 | `7586821d97a8b146c5eb361905c8b5762c836124062359bfcde6f5a3d66645d0` | Child and sibling aliases, mesh ownership and frame transforms. |
| internal/render/mesh/ApprenticeMantleTint.h | 1–25 | `1e95e69e78add8668ca06803d2d9b0458df81cc42d241f09cc453ce72d114bdc` | Citizen mantle condition and material color multiplication. |
| internal/render/mesh/CostumeSelection.h | 1–48 | `3941353fe627deeea88ea0f0ee566afd7e00be7843a2cb97b154b20a668d2dd3` | Costume item lookup, tagged renderer selection and per-part disposition. |
| internal/render/mesh/DyeTextureStages.h | 1–32 | `a32ccad153f7793af255f45ea8e7cece1495d68b4e468c6643120a563105e3d7` | Legacy DX9 stage, texture-coordinate and alpha setup. |
| internal/render/mesh/DyePixelShader.h | 1–195 | `285306cecf1bec17f06320401690279b87b6162b632332ab8fe98f7db5ca5f79` | Bytecode, refinement curve, lazy creation, sampler and shader restoration. |
| internal/render/mesh/NativeMountGlow.h | 1–18 | `eee5d904cfdd2f876660ddd6b64a7f1f9f3c625d683a31d392f09d46dc858db6` | Mount refinement texture order and hardware fallback. |
| internal/render/mesh/RefinementGlowTexture.h | 1–16 | `2c311f1a8c1e20a3670a68021881acd7452726da62b36d5d4a586d2098c542e6` | Legend-specific texture base selection. |
| internal/render/mesh/ScopeRestore.h | 1–26 | `460c9ecfe15f0e01a3d8dd38393f2a48a2d8f30248aca401e3578910ea4dceb4` | Scope-exit state restoration helper. |
| internal/render/mesh/EffectVertexColor.h | 1–33 | `999ac8f2beb62423ed0558336412ec59100f5c1cb22bd3ff10e2248d1b9587ae` | Checked DX9 buffer mutation and unlock status. |
| internal/platform/windows/RenderMath.h | 1–108 | `54303ec39f8c75a1ab86025c74c13036e1e70f5227f990ff49415571f80b7fb6` | Shared source types, layout assertions and math contracts. CS-085 and CM-031. |
| internal/platform/windows/RenderMath.cpp | 1–112, 113–216 | `dc2047b8d3012f4f33396290711545bb8a9185e865d8df3f0cfe68fda1f7f0ad` | Local DirectXMath wrapper, orientation, projection, color and ray intersection. |

## Batch 22 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/render/mesh/TMSkinMeshCostumes.cpp | 1–145, 146–285, 286–417 | `c5b97a92107578c99ab2227ab8c377bcea6e6e2177c4d516820c7c01a8c639e9` | Fallback selection, legacy part cycle, mantle exceptions and resource-name overrides. CM-033. |
| internal/render/mesh/CostumeTable.generated.h | 1–155, 156–234, 235–290, 291–385, 386–480 | `4bf8ab1a7c1fd9d24e6427f309f85962a9cf824b3fb299db10159900d0fac868` | Generated item bindings, per-part mesh and texture choices and alpha metadata. |
| internal/render/mesh/FallbackCostumeTable.h | 1–81, 82–169, 170–257, 258–348 | `cf1e12a7c6e3c151e78a92413734398e90505472cc68be832c5b7e612777be8b` | Generated fallback names, component order and write and cycle rules. |
| internal/render/effects/core/TMEffectSWSwing.h | 1–94 | `a15d41dbec5863b9894fb360b57249f0090307aa93dbf602ff97fe884c9501a7` | Trail geometry, emitter timing, attachment aliases and visual state. |
| internal/render/effects/core/TMEffectSWSwing.cpp | 1–145, 146–285, 286–420, 421–561, 562–693, 694–886 | `fccc1efc0a928e01817d43c8844769e49d97a8840cd318212328aaddddd620a3` | Weapon effects, replacement lifecycle, ribbon state, interpolation, mixed sparks and DX9 and DX11 draws. CS-087 to CS-090, CM-032. |
| internal/render/effects/core/TMEffectSpark2.h | 1–35 | `5c271e3a1377b9ae5762c6716c7e71b083df83b8ed93f142d7a01cd8ccca04c7` | Spark owner, timeline, auxiliary beams and endpoints. |
| internal/render/effects/core/TMEffectSpark2.cpp | 1–104 | `b80e4e188bdf6e210214f1ab0e4ec7b6b25564745486692e4c4356e9bb7c3afb` | Spark creation, independent beam lifetime, skeleton lookup and point interpolation. CS-089 consumer. |
| internal/render/effects/core/TMEffectBillBoard.h | 1–55 | `b2944f98612d73e60c3bc7c6043ef82918b9e933e77beaa0c9ff654db7c6b412` | Particle state, animation flags, light pointer and public lifetime controls. |
| internal/render/effects/core/TMEffectBillBoard.cpp | 1–175, 176–322, 323–476, 477–619 | `c553892702de0d9adebfb1aa9ffd3e22a1a6ee24645667ffabb48c5703bcfb0d` | Particle creation, culling, render state, finite and persistent lifetimes, and optional light ownership. CS-087, CM-034. |
| internal/render/effects/skills/TMSkillDoubleSwing.h | 1–39 | `9a0446619ffdeea3045617a6e4d3f760ca393bbba9b6a9e44ec2e4d44e1d2d3d` | Motion and owner state, shade and auxiliary billboards. |
| internal/render/effects/skills/TMSkillDoubleSwing.cpp | 1–147, 148–296 | `6e5f038ed3ce15f79e3d855d6966ede3128d499b94fae5876eb5137adc660175` | Motion and expiry, mesh acquisition, shared draw state and sibling effect cleanup. CM-032 and CM-034. |
| tests/CostumeSelectionTests.cpp | 1–116 | `22b17153d62250fb3838af35af86fbc386759441e6186a0882fd0db0259e0232` | Native costume IDs, part bounds, deliberate omissions and texture registry consistency checks. |
| tests/FallbackCostumeTableTests.cpp | 1–69 | `1b7c358b0798312943e5b0262d7645ccec010db573a458af82f0c46296920524` | Fallback types, output names, part cycle and skipped parts. |
| tests/EffectVertexColorTests.cpp | 1–149 | `91cbf68590d15020b981da87c4e65d209e012b65256d5aeecc09a34654c2a3ca` | DX9 vertex buffer update, lock failures, dye arguments and modeled color output. |

## Batch 23 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/render/effects/core/TMDust.cpp | 1–103 | `e7631c53f9356af56779e118550917ec22184d81937f5db45e9fc23042842c81` | Ambient dust and particle dispatch, sound gates and emission timer. CS-093. |
| internal/render/effects/core/TMEffectCharge.h | 1–32 | `b0d7cadc15fe655b720a58f07fcf99b3a47e67bf047450616b1773f4bcafab52` | Charge owner, color and timeline state. |
| internal/render/effects/core/TMEffectCharge.cpp | 1–171 | `e6b04397908ced5ead44cd95991052038d92d3a3118aeddf05b4081e0acc45f2` | Charge motion, owner distance, color and backend-specific cached mesh draw. CM-035. |
| internal/render/effects/core/TMEffectDust.cpp | 1–132, 133–245, 246–336 | `bc90302dfde972ca6c613f758fdbbf9d0c0b40d759fa425c0bf399dbc73edd87` | Dust cloud spawn, falling stones, ground and water sampling, sound and both draws. CM-035. |
| internal/render/effects/core/TMEffectLevelUp.cpp | 1–131 | `46669dc2c549b37e05f717f793352f6a143a7b49087ce9ecccb4f07c291fb42c` | Level-up particle, light and ring lifetimes and hide flag. |
| internal/render/effects/core/TMEffectParticle.cpp | 1–132 | `2d9ed92c3bf5ffeb69d8dbd14087fabbef9449fce69d0504f23bfc36be4a7fbe` | Particle count, motion modes, random color and lifetime. |
| internal/render/effects/core/TMEffectSpark.h | 1–36 | `26b1ff9d18656999c64a93d153dc87e5ed3a25791e1a8589af3eeeede685077f` | Spark and shade aliases, count bounds and effect parameters. |
| internal/render/effects/core/TMEffectSpark.cpp | 1–149 | `7349f7ec38c478919582aa2f5571e35fc746ce1e1be0cfb4f0542cbb4ed8aa3e` | Spark setup, observed actor attachment, child lifetimes and positional updates. |
| internal/render/effects/core/TMEffectStart.cpp | 1–176 | `9222edb989abff8ed6a7fcc5a2e7f0ea843aa5b256e79d3cee2e87f599bec103` | Start and portal-like rings, owner position and draw state. CM-035. |
| internal/render/effects/core/TMEffectFirework.h | 1–48 | `e932f33142f98f241643c6c66e84d41e0c981c97f181d671187f1d05c03a018f` | Particle state, custom bitmap and firework methods. |
| internal/render/effects/core/TMEffectFirework.cpp | 1–144, 145–277, 278–381 | `4a5de11b110672fc86992e29edac3a403a5f0dae7317981cfa18806165c1205a` | Particle initialization, launch and expansion, both draw paths and bitmap shape mapping. CS-091. |
| internal/render/effects/core/TMEffectMesh.h | 1–45 | `c3644e6bf593105564a435e9f6dd11373861a994976e08bff17e6571ab6f9857` | Mesh cache alias, effect style, transform and visibility methods. |
| internal/render/effects/core/TMEffectMesh.cpp | 1–123, 124–245, 246–371, 372–486 | `170de03f0b0615997b903223b9c587c908451a036ab8b66bb91254844c62e27a` | Both draws, texture and UV overrides, culling, timer and resource failure. CS-094 and CM-035. |
| internal/render/effects/core/TMFireEffect.cpp | 1–82 | `07f531d4ba3ef5e3bda44be3a1c0ca5d686ac8cbceb254e6aeea53565f72cdb2` | Fire breath origin, unit path, expiry and billboard trail. CS-095. |
| internal/render/effects/skills/TMFireEffect.h | 1–32 | `2bafdf50f866ca2aa116bd5b0316f0e85039964a2caf2b2e119e1eda7be0ffa8` | Fire trail state and defaults for absent targets. |
| internal/render/effects/core/TMRain.cpp | 1–115, 116–229 | `329e3356b0844e800fb4fc8b9286fce8efa18a3a95d13afad6c5bdc26ee979a1` | Rain lifecycle, sound ownership, packed world batch, ground and water splashes. CS-092. |
| internal/render/effects/weather/WeatherParticles.h | 1–76 | `cb3340e98907619f9b86d8d34cc4eae9089663e49d593f9a306870df6bb2ccff` | Density, coordinate mask index and quad packing. |
| tests/WeatherParticlesTests.cpp | 1–121 | `4608bc924a63e4bf546bae198fe608b63ee0ba53a393832a5d4245a23e3c4c3b` | Weather state and transitions, bounds, geometry and wrapping clock. |
| tests/EffectSafetyTests.cpp | 1–162, 163–314, 315–465, 466–616 | `a74e13def2c8d8aa89548a11935c8c41ca452953d5b6edaea32cb8b885854321` | Render state helpers, clock boundaries, child lifetimes and current source contract checks. |

## Batch 24 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/render/effects/skills/TMEffectStart.h | 1–38 | `3378ed58986cbd460bc0fcb85a705afee94757038395a67a1bd3e75e7f6de45a` | Portal mesh state and persistent handles. |
| internal/render/effects/skills/TMSkillBash.cpp | 1–68 | `cb9b4cb305fd6eec686b14b0d95e13ae4634cf7aafe4a996c09e7dbc0c67d74f` | Impact, expiry, scene attach and payload. |
| internal/render/effects/skills/TMSkillBash.h | 1–26 | `82fbb69711af89293c431fb34ca900a7b00226dc1277575bd60a4f954b588848` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillCure.cpp | 1–90 | `f4e8b1a91f586d080f31d4cb53cffe211a81963044d7df600446b8a20601c09a` | FPS-dependent particles and shade lifecycle. |
| internal/render/effects/skills/TMSkillCure.h | 1–22 | `ca927ed77775e9e43fa1e182f5a08832c92ef9e94ba37297f11ffc4fe901ca7c` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillExplosion2.cpp | 1–99 | `950e000435f95c5a54cf96d633cf0723a2f75204bbf3b3a2370a3f75dcdc19cf` | Radial locations, terrain height, and fire variant. |
| internal/render/effects/skills/TMSkillExplosion2.h | 1–31 | `029895fbe139419524c44805dce54745827f55fe78661b04d8e8941a803c85cf` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillFire.cpp | 1–114, 115–201 | `6040f222ce56ae733eb3327f9ad3b38025d152ded4224a3b9bce16c4c0eafed7` | Gate, spawn rates, color override and cleanup. CM-037. |
| internal/render/effects/skills/TMSkillFire.h | 1–34 | `8946a5ff6ebe118706a65d7188f00174f53415d2ba3a6136e839aefdd1face8b` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillFlash.cpp | 1–90 | `1269b8ce58580c562c2dc2cf41a1b4bc92c8cf55e85224352b70268d02d7655b` | Billboard offsets, light, sound and expiry. |
| internal/render/effects/skills/TMSkillFlash.h | 1–22 | `a51a9ea65aaf7e63554a43b2c0afe960bee87f5402536ac7468d77e49db32cf2` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillFreezeBlade.cpp | 1–142, 143–277 | `f1e836bfde0924ab7f0cff0111af16a71ee764d906b7370d22965a011a15fec0` | Shared trail cadence, mesh scaling and chain. CS-096. |
| internal/render/effects/skills/TMSkillFreezeBlade.h | 1–46 | `235f219b5dc7b548bcf144f2a645e0fb6485c105e1f20b1f41f1e2b2a4af8b20` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillHaste.cpp | 1–103 | `2e6c0cff07b506981179fe8d2fa0d3dc1ad8d70b348477ce219f61dfc3d73ebc` | Color row, texture selection, and expiry. |
| internal/render/effects/skills/TMSkillHaste.h | 1–22 | `b7a5086f98d898b17fb2126362c9ed9ac4f4aad7630e72a4a31a2887cab356c4` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillHeal.cpp | 1–70 | `002b422631a1152236b873638c91d380eda723fab5904d73420d170e09d5ca88` | Heal effect construction and independent shade. |
| internal/render/effects/skills/TMSkillHeal.h | 1–24 | `960a329d7c9bfcedcf4a27ae31935524baecae286b996a7227b7fda18a2bfbfa` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillHeavenDust.cpp | 1–69 | `06f4f89bd87b5e87cbd1a85f5f5aaff19476cff3ee9d6b1472b6a672263af856` | Particle counts, alignment and lifetime. |
| internal/render/effects/skills/TMSkillHeavenDust.h | 1–22 | `980f44a6405863d0b6a07f43493389ef80e9804a788077bdbef5747e7234c4fa` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillHolyTouch.cpp | 1–117 | `0c46094605460bb81c32a560c7a78c9d747e7276574aa27b896bb7510db5d335` | Pillar positions and auxiliary effect allocation. CS-097. |
| internal/render/effects/skills/TMSkillHolyTouch.h | 1–21 | `3b821f62fa0ab8a941d28096f71909af1d40b70613b73d9ffd176eb24bc401a5` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillIceSpear.cpp | 1–165 | `6a0df77fa024e099df3f60b3142c2b23c63e5e48778943f233f4ad4b854b18b5` | Flight endpoint, impact and shade ownership. CS-098. |
| internal/render/effects/skills/TMSkillIceSpear.h | 1–44 | `27dc5848de192316fbd9e4ab8f06434a86402f8081d898bddf997af4317542ac` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillJudgement.cpp | 1–134, 135–261 | `bcae1552ba549695e79e0907fb0694e1abb87019228cef1d59645a21cc7f15e5` | Variant parameters and child cleanup. CM-036. |
| internal/render/effects/skills/TMSkillJudgement.h | 1–31 | `0a2f03a5cb47aa379bc788e4287e5a11d2a658a1a3d06d9fba6b57cc4532b080` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillMagicArrow.cpp | 1–151, 152–247, 248–330 | `edc3aa95b530f6037fa75d8754a70adfa1dc2891e681ca04eef038c802048c4c` | Flight, impact creation, and shared emission. CS-096. |
| internal/render/effects/skills/TMSkillMagicArrow.h | 1–37 | `e1843a7def59ca6e6be1f615585a2a24f95a27ed3401d3a922dc7d37556079f0` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillMeteorStorm.cpp | 1–135, 136–282, 283–420, 421–545, 546–686, 687–826 | `f8fa8db65407bbafcf3db3678ea6aa2b1050162839ed432ed2d998f9de530a65` | Variant setup, both backends, impact positions and cadence. CS-098, CS-100. |
| internal/render/effects/skills/TMSkillMeteorStorm.h | 1–45 | `8a5ee539d0beb052f6520c4095bde64b9f331942a15b6f46fe0c959029d57a19` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillPoison.cpp | 1–66 | `f92fa84782c98c12e0a0b25fc086c4531c28a2b3df51a89d041440ccebf15a98` | Timing, shade and particles under scene ownership. |
| internal/render/effects/skills/TMSkillPoison.h | 1–22 | `4c341de6f34bc5af1fafd87a8bc66da0bd68de18be458aea5a71b7f85dbcf4ac` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillSlowSlash.cpp | 1–120 | `ffb3b2e3715aff4593ef3771cb54a9b27221535dbc76babab748239c1699d645` | Target updates, scene switch and expiry. |
| internal/render/effects/skills/TMSkillSlowSlash.h | 1–29 | `9dfb49f66187b5912a65a1d9994b259265948dc5e279f8f349e44f12b189a043` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillSpeedUp.cpp | 1–91 | `f038097c5f15eb38704f7e49f7a14e17023102ee238b593b8fa68d561d5cb912` | Sound, lights and delayed effect removal. |
| internal/render/effects/skills/TMSkillSpeedUp.h | 1–22 | `f59e988eeaa6bf60a47a847a173e762ee7ad850302b7ee6132eadc8a845d0a1a` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillThunderBolt.cpp | 1–71 | `d175270f6af7456fcc4bd43b94a4317e9ecb4893fec2c233f98cb268b4e2d2d6` | Position and color initialization. CS-099. |
| internal/render/effects/skills/TMSkillThunderBolt.h | 1–22 | `14d1a87b1a70d8372e2a6a48b002edf5b51e10f5cce5d822620d23bb1b162a38` | State, parameters and lifecycle interface. |
| internal/render/effects/skills/TMSkillTownPortal.cpp | 1–166 | `f0b44b2353fc4b01a88c6ceff0fb11640d059a94d175806b46d75c948f9b81ad` | Shared scale, fade and draw state in both targets. |
| internal/render/effects/skills/TMSkillTownPortal.h | 1–31 | `7092f49bbd4ba78fcefc04e1bd3660a6103496c3dc2eee5773386bc489d974b5` | State, parameters and lifecycle interface. |
| internal/render/effects/weather/TMRain.h | 1–32 | `751c7c6cb20fb9b706ef5b95fdf33dc11cfe937a695b936c46cd04c4d1ccf223` | Active drop storage, update and audio ownership. |
| internal/render/effects/weather/TMSnow.h | 1–36 | `3ef127c6182c26210314eb4bc20f71f240427ef13272eda0a3ec879b1cfb4a8e` | Flake storage, render capacity and lifecycle. |
| internal/render/world/sky/TMSnow.cpp | 1–130, 131–248 | `60618cc535d6bdd01783dae086d774421105ad1b642d03e5f0078e7beae4269b` | Both renderers, alternate focus paths and recycling. CS-092. |
| tests/WeatherPacketTests.cpp | 1–43 | `ff87f8b9a1761743ab6a56e4a9c00d9621422957aa24915dfb583df2c5a12213` | Wire size, accepted values and regional matrix. |

## Batch 25 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/render/camera/TMCamera.cpp | 1–150, 151–315, 316–464 | `6572404b9be3ce4ece680b9b0f6049cf18ee0b873448ea5b08886fb4d260f94a` | Pose, focus, culling keys, water and terrain collision. CS-101, CM-038. |
| internal/render/camera/TMCamera.h | 1–67 | `4aa9e8999690c3aa49a35c91fe2ea5681bf8bcda86b6368c7bc9fdc198452c09` | Virtual camera interface and default state. |
| internal/render/world/sky/LightingProfile.h | 1–132 | `6d683c0d33e243b3d80611c18b974e271468eafa203b91248d64c45fe12f8962` | Startup table, parser and fallback values. CS-104. |
| internal/render/world/sky/TMSky.cpp | 1–165, 166–320, 321–480, 481–650 | `436fc711399d296632efcc6d54a93fa01ea95f92041c5901bfece7d5c94e3fdd` | Sky draw, fog states, blending and resource lookup in both backends. CS-102, CS-103, CM-039. |
| internal/render/world/sky/TMSky.h | 1–39 | `c26c82dff011c47e7dad30f0dfe8c5002bde71210897dc5e0332b0529564a07d` | Sky state and ownership of embedded billboards. |
| internal/render/world/sky/TMSun.cpp | 1–93, 94–185 | `3f90af168e6847f08698627dec84d13cd51d3592ebbbf74500a08ea139939527` | Flare setup, projection, UVs and backend draw state. |
| internal/render/world/sky/TMSun.h | 1–42 | `c6c30a691e8e1e0c331a1d7cab6a144c074038d4594c80b88a98ff0df5d20f8f` | Flare parameters and scene ownership. |
| internal/render/world/structures/TMHouse.h | 1–51 | `402fd9e67edef7ad6d4c032adc41bbf41047813b6e75585df356a4fb850948c0` | Shape variants, lifecycle and waterfall sound state. |
| internal/render/world/terrain/TMGroundData.cpp | 1–8, 9–552, 553–1096, 1097–1640, 1641–2184, 2185–2185 | `e999b0bd4dd38854bb0c1237239a2e8394dd6b8d88f84cf887fdc3202bd335fc` | Checksum table shape, all 2,048 literal values and load consumer. |
| internal/render/world/terrain/TMHouse.cpp | 1–178, 179–355, 356–536, 537–716 | `df872a9ff51915b02465c314ca6ab7049a5d0b29d305bc6843d4b691842336be` | Mesh variants, UV animation, visibility, particle emissions and ambient sound. CS-105, CM-039. |
| internal/render/effects/environment/TMDust.h | 1–26 | `62f84ccbdb342f89b300206400e2f4f0b0fdccc5e06ccb3530d012cc1791edf6` | Legacy variant, cached scale and lifetime fields. |
| internal/render/effects/environment/TMEffectDust.h | 1–38 | `534ba7fc577d988103d040965c995110b74a7027797cd2511eb3ff9167e0a7e1` | Cached mesh pointers and per-stone impact state. |
| internal/render/effects/particles/TMEffectParticle.h | 1–33 | `6fa593f2a7425073a419e6c1321a9022065b19814f501a27550ea053a1431241` | Emitter parameters and scene-owned children. |
| internal/render/effects/status/TMEffectLevelUp.h | 1–23 | `2400bf07fb1c115c62a9077a12e7d944b463d38ff3ff3d5cc3fc3a41c28316ec` | Level-up effect state and lifecycle. |
| tests/LightingProfileTests.cpp | 1–71 | `122187a4679cb4facbfc5acd9d24af4b0b9d35503ec960141b44d037aa648e64` | Parser branches, default values, texture states and shipped file. |

## Batch 26 coverage

Paths use the same root and counts as Batch 01.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| internal/platform/diagnostics/ClientDiagnostics.cpp | 1–168, 169–325 | `0c5a00a9b538ed023fad4c73ff3b948e16019a4434f4bc703f839304c50f8670` | UI tree, click and layout evidence, log I/O and crash startup. CS-106, CS-107. |
| internal/platform/diagnostics/ClientDiagnostics.h | 1–31 | `6500ba4e846d25f2adc713b74d80b727269a87b4f66498f95ef31bb497e999bd` | Diagnostic entry points and metadata contract. |
| internal/platform/diagnostics/CrashCapture.h | 1–106, 107–211 | `b02d78cbbe06cc6a8ddaa8e35735e5c3ae9571834c737c95e520703115b5fa15` | Worker setup, exception handoff, completion, bounds and partial dumps. CS-107. |
| internal/platform/diagnostics/LegacyLogFile.h | 1–63 | `af814f452e9a83b7143d22dc93fba7dc0289f7797e9dd77379c06335fc08c5c7` | Descriptor state, truncation, commit and cleanup. |
| internal/platform/diagnostics/ModuleSiblingPath.h | 1–37 | `253e8af874e243071eb4bc3f4c741863e7f54f23cef9c8ffef96b016451305d6` | Bounded sibling path composition and fallback. |
| internal/platform/diagnostics/PerfTrace.cpp | 1–152, 153–300, 301–427 | `0eccd9e3956cbe56c55cda9c4911993192a35ba718ac5a5681631a8ab1697c20` | Trace lifecycle, timing windows, optional DX9 vtable and I/O. CM-040. |
| internal/platform/diagnostics/PerfTrace.h | 1–193 | `b31c841d4d215e39363ea44fdf844f1130f0b12cdb7cdef3b755c7eb6469b2b4` | CSV, frame phases and scoped trace contracts. |
| internal/platform/diagnostics/TMLog.h | 1–23 | `ead8c3e4f5f0b21ce4f1b1a4eb77f8d86774d0c66a55165ad8fcdafa268c49dd` | Legacy log ownership and formatting API. |
| internal/platform/diagnostics/WerCrashCapture.h | 1–59 | `1b2ae2d70a371a446ec015d198117ad5298c1ad69cc69ed68cf68ecc1eafb3c6` | Per-user registration and process-lifetime unregister. CM-041. |
| internal/platform/diagnostics/WerCrashModule.cpp | 1–68 | `5e7c3071ec347e83f44ed0135ba0aa522ae56b7b5c9c9bf5d97460be4812d295` | Callback validation, minidump commit, failure logs and Win32 export. |
| internal/platform/diagnostics/WerCrashModule.def | 1–5 | `02461f7b7c47581166f392133094fbe3803c235e3f26f928920162dd7c3efb63` | Win32 callback export names and argument decoration. |
| internal/platform/windows/DisplayModeQuery.h | 1–48 | `95a5319eb2e764b0cd2cc9bfccc5859c85178b60fdb72c4a7e341ba00d17abb2` | Mode buffer size and Win32 display enumeration. |
| internal/platform/windows/FontTextureUpload.h | 1–86 | `8896c864c5583a5f5346a010eacae3dc37fecac8ed0823747d7fad99d7d4b086` | Seed file limits, source format, lock and pitch guards, and DX9 writes. |
| internal/platform/windows/NativeInventoryLighting.h | 1–25 | `0824193d6d27c643e4969e6acaac45471fcf7a33eb16901ff9a8c9105a57fe45` | Render block, intensity and alpha threshold constants. |
| internal/platform/windows/RenderDeviceShaders.cpp | 1–125, 126–247, 248–370 | `acc0e4eea655e55ae6c7cb36d5ad6bcd83848a45a7028fdd024ef2babe542686` | Shader stages, vertex declarations and resource publication in DX9. |
| internal/platform/windows/RenderStateCache.h | 1–146 | `2aca57fd0391dd232ce56ab9bf8bd23201a8e6e9316e9ff61df60f5d6ba0e719` | Deduplication, success publication, unknown state and texture reset. |
| internal/platform/windows/ShaderResources.h | 1–89 | `b93077a5e89e146447d27c327c227dec8b34e5dc2a0a26b12ae9640c2aa24ff4` | Shader file ownership, close and EOF checks, and batch publication. |
| internal/platform/windows/Sprite9.cpp | 1–66 | `736e5247463299768a9720f6b5a7f117988194c9860fd78a7b5e95f2bc8a1f6f` | DX9 sprite coordinates, blend state, capture and restore. CM-042. |
| internal/platform/windows/Sprite9.h | 1–19 | `af652945d757e98aebe615917ed5b722a46eec3c4e255b1fd6af657bc519dc0b` | Noncopyable sprite state-block ownership. |
| internal/platform/windows/TMFont3.cpp | 1–133, 134–267, 268–402 | `752cca7bf807085d2aa7bfb05234dfc27807ce3cbea1cf8e2465d16a26ce8260` | Glyph selection and batching, progress and expiry. CS-108, CS-109. |
| internal/platform/windows/TMFont3.h | 1–48 | `bf516c17fd2f9b03e5abc9efce3177e4c16733ac9d72158eac2fa1055ac8a8d9` | Embedded font and 11-slot numeric layout. |
| internal/platform/windows/TMLog.cpp | 1–97 | `2e7cf6db6664075498b232c2deda1a1c131abae2a347f4b97a2e3b2f28c133ce` | Creation, formatting, commit and teardown. |
| internal/platform/windows/framework.h | 1–18 | `cfe78393e6d1793c84b3e19552513e2b3382a9703d753ff191f6c061726e0019` | Win32 headers and C runtime dependencies. |
| internal/platform/windows/pch.cpp | 1–4 | `ad5311770c00c23aa9ea44c65a4833fb608c4230aa50b50fd0ca822d0f7736d1` | Precompiled header construction. |
| internal/platform/windows/targetver.h | 1–7 | `88e54bca07a4ed44bc245e2ff1899b8b9331c0d8979c7c383d70f78c8f00c7d2` | SDK target defaults. |
| tests/CrashCaptureTests.cpp | 1–120, 121–235, 236–344 | `ae7f1101fdf7a9f97e790f4a8e7aa66d210a4bf6d64af5c30cdc3dda92905d43` | Child isolation, dump evidence, teardown and registry restoration. |
| tests/CrashCaptureTests.vcxproj | 1–42 | `dcc7c47be99859be6e4d7c64ef855c9145dc63c03f6cc85f2191b3c362acf4ff` | x86 test build and WER reporter placement. |
| tests/PerfTraceTests.cpp | 1–62 | `7020d96323aba9f9eb5b8232effc05dc2234dc5ee8c600e9649691cfd3de72fb` | CSV header, row and counter invariants. |
| tests/PlatformSafetyTests.cpp | 1–147, 148–297, 298–450, 451–600 | `862b4989f3e2a51caaa88cf4ca87cec43695b200ac61a318f4cd0d72e4e57239` | Socket, COM, log, mode, mix and queue checks. |
| WerCrashReporter.vcxproj | 1–22 | `c61727c68cc3ec194ceb69fb9438cc11b55bcb60cf0c480c080a44ebab8936af` | Win32 reporter DLL, output and definition file. |

## Batch 27 coverage

Paths start at the repository root.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| tmproject/TMProject748/internal/platform/windows/DXUtil.cpp | 1–42, 43–385, 386–704, 705–1101 | `e89e0f4c27c183f4a9c6e0f50c34be4073e3c95d1e2a4e272b726f125c3422cd` | Imported SDK media and registry helpers, timer, conversions, array storage and wrappers. CM-043. |
| tmproject/TMProject748/internal/platform/windows/DXUtil.h | 1–179 | `b9d05286b40f31531fb32ad9e2027a8d33944f1a09fd4794cd2aa82156d90345` | SDK macros, declarations, array ownership and WinCE branch. CM-043. |
| tmproject/TMProject748/internal/platform/windows/PremiumNellWindow.cpp | 1–220, 221–433 | `726420a2532f3e55abaf699c80ca832ee03f380e61e0af9a3ae2d315564a06d0` | Embedded resources, window and COM lifetime, admission, messages and fallback. CM-044. |
| tmproject/TMProject748/internal/platform/windows/PremiumNellWindow.h | 1–146 | `c40ccd0c25c1317378b10d86edc0d5def9f5d5eab1ebe616b098f86ede7a4a81` | Embedded document identity, bounds, action grammar, serialization and ownership. |
| tmproject/TMProject748/internal/platform/windows/RenderDevicePrimitives.cpp | 1–215, 216–475, 476–725, 726–972, 973–1200, 1201–1432 | `7c3ebad78656de5ac73a1cd092d8484a4b70b7cdd801fcfcb0a7a1439d88721e` | Screen and font quads, control atlas, overlays, guild marks, inventory meshes and tint. CS-110. |
| tmproject/TMProject748/internal/render/ScreenQuads.h | 1–53 | `18da082414adb29aba6fa2cd29787a50f19906150ebd78440fcfbab6d9c67dc1` | Shared rectangle, font and number geometry, triangle order and UV calculations. |
| tmproject/TMProject748/internal/render/SpriteQuad.h | 1–36 | `9b6df5859be79645396c32dafc6dcb546db3a75156e28b930313c6ac4c5f28a3` | Source coordinates, scaling, rotation and UV normalization. |
| tmproject/TMProject748/internal/core/ClientLanguage.h | 1–96 | `5701757548a11906bda2a18d5354899f07f1c81cfaf0c77a600c78b351e59cf0` | Preference bounds, atomic replacement, locale allowlist and fallback. CS-112. |
| tmproject/TMProject748/internal/application/ModalInputPolicy.h | 1–17 | `54e742efec6f029359695aaac492344889966e6b92dc377903cbbefa7d359b96` | Modal mouse drain, acquisition and release before re-arming game input. |
| tmproject/TMProject748/Resources/PremiumNell.html | 1–31, 32–69, 70–125 | `5566e0fe90eef5b4c0f870b7291361d5e2fbdb49e7167aa44aa82409170b87cd` | CSP, EN/PT strings, grid and pagination, focus, dialog and message latch. CS-113. |
| tmproject/TMProject748/tests/PremiumNellPageTests.mjs | 1–110, 111–220 | `e21b74daeafa9f0588e353f98bd11f8fa8a72938276adc403b4570e9690340e7` | Page fixtures, localization, purchase transitions, pagination and icon constraints. |
| tmproject/Build-Client.ps1 | 1–79, 80–148 | `97729f091565692f75dabb7b10cb586c1e3684d9e14013e60e5e4651275f92eb` | Build discovery and gate order, DX11 output, hashes and installed copies. CS-111. |
| tmproject/Run-ClientWine.sh | 1–49 | `d62e8ee6eff0410f64be028c13cb8cec3df63674f3d69d01ad623a801785a8bb` | Mode selection, runtime and prerequisite checks, Wine prefix and argv. |
| tmproject/WYDESTINY.sln | 1–39 | `491ba75238a05b0f8fe537dc8e0be25535f72a9b0430a5bc5dc4b43c4cc4315a` | Client and crash reporter Debug and Release x86 build mappings. |
| tmproject/NativeLauncher/HttpsProbe.h | 1–67 | `9f910a2766606f4277c271b99fc49489daedfa8ca8a76c02f1981110e14a81a4` | Optional live probe, timeout, streaming, output handles and certificate evidence. |
| tmproject/NativeLauncher/HttpsTransport.h | 1–72, 73–139 | `1f862033389d5f6e7227f7bb37474d520b59d6e2162208d4d7aaa628449fbddc` | Legacy URL translation, transport status and ownership, x86 host validation and hook installation. |
| tmproject/NativeLauncher/HttpsTransportTests.h | 1–78 | `289be90426b6cf4c6bde65d961a931129bdfa5d26d63c2cfc3deb266fe68c42b` | In-process transport doubles, policy cases, handle release and host rejection. |
| tmproject/NativeLauncher/LanguageExtension.cpp | 1–59, 60–117 | `50d382bba4f433f9cb8d8cb8163c205c28a07f66210b40ac89fc57e74b61c8bc` | Dialog subclass, preference and Start flow, activation hook and bootstrap. CS-112. |
| tmproject/NativeLauncher/LanguageExtension.def | 1–3 | `34ccb5f7ee85efe5c5c406408116ba338184322ff264db458972e2fae44551c4` | Export name and x86 calling convention. |
| tmproject/NativeLauncher/LanguageExtension.vcxproj | 1–30 | `a6efc0349d0eca8ceeadc46c307d79563ec5997d716eb83380983430fccf8436` | x86 extension configuration, link inputs and output location. |
| tmproject/NativeLauncher/LanguageExtensionTests.cpp | 1–88 | `7b9034db95b66fa8a23a50cb91894d7887bbdd1d54b58e70d68717216a4fcaab` | Hidden dialog fixtures, shared language state, DLL export and optional network test. |
| tmproject/NativeLauncher/LanguageExtensionTests.vcxproj | 1–19 | `73c5dc79b38a048396bd3d1aafdddd5abcaf2c403057cae336aac36ae53715bb` | x86 test compiler, link inputs and output location. |

## Batch 28 coverage

Paths start at the repository root.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| tmproject/TMProject748/internal/wire/ActionFrameContract.h | 1–23 | `244a39bb3f7efd6ead6e266f20b6b7faa276a45ae1562801f07aed38c9d0ac75` | Movement, stop, illusion and correction opcodes and route layout. |
| tmproject/TMProject748/internal/wire/AirMoveContract.h | 1–17 | `ce41094c301d79bc504d65112deabbf3e25714d2336cb83c9b404c304193b96f` | Native air-route mode, offsets and route bounds. |
| tmproject/TMProject748/internal/wire/ApplyBonusPacket.h | 1–20 | `85d759adce658fb0987d830cda0803a1ca1d1303e30d9f1de29d85b4a46a0ad6` | Bonus intent, identity and structure offsets. |
| tmproject/TMProject748/internal/wire/CarrySnapshotContract.h | 1–14 | `17458dbfc8de13f6b9ea1fa10bb567b388f5a6ba842bbb697fd8d715f22d29df` | Structural and visual slot counts and final coin. |
| tmproject/TMProject748/internal/wire/ChallengeConfirmPacket.h | 1–18 | `b399af03b60aad459dce0cfc13682b071daa9d200a13d70a36973b201a370f1b` | Zone challenge target and two-DWORD layout. |
| tmproject/TMProject748/internal/wire/ChangeCityPacket.h | 1–16 | `e14f3d628f064ccd6e8a88cebb6ba895355e447d0c946403c330810423ff1eba` | City notification intent and persisted ownership. |
| tmproject/TMProject748/internal/wire/ChatMessagePacket.h | 1–15 | `e16a1be9e4104679b8b50454677884be1512ce88b5703b3facff4b87e97df160` | Bidirectional 96-byte message and termination contract. |
| tmproject/TMProject748/internal/wire/ClientIntegrityArrayContract.h | 1–23 | `9c269843be62e63f9dc656bea89f1eedfcc6fde687a2390645433625a9db7621` | Shared probe and response with signed byte projection. |
| tmproject/TMProject748/internal/wire/CombineCompleteContract.h | 1–10 | `2031deff86cc0cca01a6e5c23ae7bdc3dd3f904c63b6cc45672a9d4d5824674c` | Mix completion result and frame size. |
| tmproject/TMProject748/internal/wire/CreateMobContract.h | 1–32 | `036c3c93b5f6667615b769b43eeb1044213defd9b010c249dda2926e80727571` | Entity, score, affect and Auto Trade tail offsets. |
| tmproject/TMProject748/internal/wire/DropConfirmationContract.h | 1–24 | `11ed03e109b2c0eb544fb560c28f28e519eb4acb13ab1431bdca09fa1c0756b4` | Drop coordinates, slot domains and frame layout. |
| tmproject/TMProject748/internal/wire/DropListPacket.h | 1–88 | `cbe5d497dc29aa4cae295553d48aadafbc11cb76d7c4a58e427d634bb0ffc049` | Catalog versions, row domains, token encoding and pending correlation. |
| tmproject/TMProject748/internal/wire/GamblePacket.h | 1–58 | `b6f767fdff8154095fef10f30e5a81f8c6e62acba609ca0d227a0d0282b18657` | Bet steps and bounds, stops, signed prize and jackpot. |
| tmproject/TMProject748/internal/wire/GuildChallengePromptPacket.h | 1–9 | `db91e793a2ae0813b5be016fef2e4097e59dca4d381fb1b0f5d2625ad14a0efb` | Header-only city challenge and server-owned target. |
| tmproject/TMProject748/internal/wire/GuildDeprivatePacket.h | 1–16 | `e62b0bf2f05e46a4d625ae81d4640bc223ca11f45795f58c453a873321a67eea` | Guild removal intent and requested identity. |
| tmproject/TMProject748/internal/wire/GuildRelationPacket.h | 1–20 | `af01faeb4a2d10dd5d187674acf516fbf1cc13ccd048568264e43bfdffed3e2a` | Ally and war intents, requested guild IDs and ABI. |
| tmproject/TMProject748/internal/wire/HpMpContract.h | 1–13 | `a0f5d73b03829841996b0726df4b7342982e87b5edfd9d1e942f5d5b1d1498d6` | Four uint32 resource offsets and active envelope. |
| tmproject/TMProject748/internal/wire/IndexedMessageContract.h | 1–10 | `6f17a8d8bc0c95147c860df10d7483a6f8bb0125fe20c5cc48d04e17adbb29ab` | Indexed and parameterized local text envelope. |
| tmproject/TMProject748/internal/wire/InstanceCounterContract.h | 1–9 | `e4c161f1c1676fc1a97cb31a3872901ba607b67fd4aee93526ea1d9e12ce53da` | Countdown and remaining object DWORD contracts. |
| tmproject/TMProject748/internal/wire/InstanceQuestionPacket.h | 1–55 | `5fc0e7bdcb8cb502190a97b42391beaf6bfe10f605f6be3a0528c5aab293b93f` | Localized question, packet constraints, fallback and wrap-safe expiry. |
| tmproject/TMProject748/internal/wire/ItemSoldContract.h | 1–11 | `d4f2b488185d6598ac51d3454bb37dedb8a4c92de12704e7adbf9609fba29246` | Store clone and advertised slot. |
| tmproject/TMProject748/internal/wire/KeepalivePingPacket.h | 1–8 | `a3f4583ce8a86ee2bb6866cca825c6fd4968c75fcdd3669e76e8569dcc541cf6` | Header-only keepalive and phase distinction. |
| tmproject/TMProject748/internal/wire/KefraPortalPacket.h | 1–57 | `caf3551335834d90f523686999a3912045965c8f1b7beb61feab2cd17e607822` | Versioned portal state, coordinate identity and reset. |
| tmproject/TMProject748/internal/wire/LegacySalePacket.h | 1–21 | `30419f2a07b25436c9f43c874585815c6e9837e2052e355193e4cae713893446` | Native sale shape and authoritative snapshot responses. |
| tmproject/TMProject748/internal/wire/LegacySceneMessagePacket.h | 1–23 | `7c3f3a5d942b505cd62e985fb877779fa2d25d3145e271514104603b72c84e7c` | Opaque legacy message sizes and payload offsets. |
| tmproject/TMProject748/internal/wire/MessagePanelPacket.h | 1–16 | `ab4f783e97b4265f6217002478ac7d5bf6b1614fd080cbbe6234a6a56174b468` | Recipient and bounded 96-byte notice. |
| tmproject/TMProject748/internal/wire/MissingEntityRequestPacket.h | 1–18 | `33d3dee1ad424163b096e98bde3f9cfe9124686bb8a36de1df62cb43fb3cbd50` | Missing entity identity and reserved word. |
| tmproject/TMProject748/internal/wire/MobKillConfirmPacket.h | 1–23 | `0db6bcdcec34ec6f93c504dc5cb32266bc7f7c8a1e8b6df4ffd84546a5337668` | Hold, award total and combat identities. |
| tmproject/TMProject748/internal/wire/PartyAcceptPacket.h | 1–20 | `cdc36e3eaf198a8f16254e86199ff6137f4e73948dbce203c966604b841b4878` | Party leader, fixed name and reserved tail. |
| tmproject/TMProject748/internal/wire/PremiumFireworkPacket.h | 1–17 | `e3262d280b07c701ed5396b7a365fece1b006cb5583a410af1d82ff099c494b7` | Display bitmap and reserved bytes. |
| tmproject/TMProject748/internal/wire/PremiumFireworkUsePacket.h | 1–30 | `9673c5e00d191e06bad11377b994fbc44b3a29d3b3b1e5f481772711025de287` | Requested source, position and 100-bit shape. CS-116. |
| tmproject/TMProject748/internal/wire/QuizEventPacket.h | 1–82 | `27239f8ab3387f859121d5f6fcb2379f180dcf668f1d213206cfd3f8c5704f71` | Challenge validity, wrap-safe deadline, close and answer consumption. CS-114, CS-115. |
| tmproject/TMProject748/internal/wire/ReqTeleportPacket.h | 1–16 | `37073281b1825bf8931be63a8b4823b91e01c0ca491484bb04bbc54e33fa9244` | Portal use intent and reserved field. |
| tmproject/TMProject748/internal/wire/RestartRecallPacket.h | 1–8 | `58c7c389c4f672857b1b5184c802488c351cdc48052d967601234e782c34c8cb` | Header-only recall and server-owned state. |
| tmproject/TMProject748/internal/wire/ServerWarLetterContract.h | 1–37 | `242e4c38d770962a23b5e58686a47a207edaa88e08ec804003cdccf7cfb49ae9` | Item-to-mode mapping, positive channel range and layout. |
| tmproject/TMProject748/internal/wire/ShortSkillSnapshotContract.h | 1–10 | `24585e07993b78b9156fbb6b5974afbe9219a3c37d5e695b266fe58891901d32` | Bidirectional skill belt and authoritative count. |
| tmproject/TMProject748/internal/wire/ShoutMessagePacket.h | 1–15 | `d0ad95bb16ce6dcd257f36524c10b1fef1b5a4b81368d6c71226a68c85c36917` | Native shout length, text offset and color. |
| tmproject/TMProject748/internal/wire/TotoPurchasePacket.h | 1–28 | `0d51bb88ee186d600e6a549376b03ad655506d92583e9f1728a92be4ebb4c140` | Ticket intent, score fields and legacy price. |
| tmproject/TMProject748/internal/wire/UpdateAffectContract.h | 1–45 | `5bb2a93657147a0e34304aec0956c6d69a1066e08183aac2b9e31b329232ead7` | Affect layout, optional guard timers and limits. |
| tmproject/TMProject748/internal/wire/UpdateEquipContract.h | 1–14 | `bcec2b193724301857584db4173b40c35d22bc1941652b2b3c63f15f766bcddc` | Parallel item visual and ancient color arrays. |
| tmproject/TMProject748/internal/wire/UpdateEtcPacket.h | 1–31 | `940a0496277bfc0e3befd9a42d1d8c606ce73d927c727d19bd1fccabbead4308` | Compact score, skill, experience and coin layout. |
| tmproject/TMProject748/internal/wire/UseItemPacket.h | 1–28 | `39e6398d5258db36b17942e91c7d677b03d05c7e69f818faea1a46a884eb28d9` | Item use addresses, selection and authoritative ownership. |
| tmproject/TMProject748/internal/wire/UseNPCPacket.h | 1–18 | `f762ee4815c87def05801303bf71ddcf8d43b859484d68f807051088de141d5a` | Target and confirmation mode. |
| tmproject/TMProject748/internal/wire/WarInfoContract.h | 1–11 | `791317379c3c09426347f1cee3ad044de943e67dcd1b4b41d35d6216195e01d2` | Complete enemy guild, clan and ally snapshot. CM-045. |
| tmproject/TMProject748/internal/wire/WhisperMessagePacket.h | 1–20 | `b6ccc6e574c77e4db7d1088075aa6615bda323178ad6c75958b035a1e372f297` | Name, body and color offsets in both directions. |
| tmproject/TMProject748/internal/wire/WorldStateParameterContract.h | 1–12 | `887058de9c024362fea1dd641da01ec6405bcb85dc2883ed3fad97502a47f56c` | Shared removal and cargo balance envelope. |
| tmproject/TMProject748/internal/application/DropSearchText.h | 1–30 | `7a8870036cd1484525fdd33885a01e10d8dababff5ec8d60b88b49621b07ca1d` | CP1252 search normalization, whitespace and accents. CM-046. |
| tmproject/TMProject748/internal/application/BoundedText.h | 1–80 | `4cf3e1851d56f41b1f25d360253aa141a7f45d4542b04e3dd283b7a5acaf9484` | Extent-aware copy, formatting, slot bounds and numeric grouping. |
| tmproject/TMProject748/internal/application/CDataIntegrity.h | 1–14 | `a860d4c6d45acbb5fd73098fa450209f77e633bb18b995f914dc8f8045aa3ff1` | Fixed matrix and unsigned checksum arithmetic. |
| tmproject/TMProject748/internal/application/IndexedPartyMessage.h | 1–30 | `ad00b4abb5c31590cfbdc0b7d0d4e039708819478d498e550d8ad8f93ae739fc` | Index sign extension, bounded locale fallback and copy. |
| tmproject/TMProject748/internal/application/InstanceTimerProjection.h | 1–17 | `e6c58eebe60a15ba94e56fc36455a6ca9a410603ff5ead0c5799dff50145d640` | Stop semantics and wrap-safe time calculation. |
| tmproject/TMProject748/internal/app/scenes/TMFieldSceneDropList.cpp | 1–109, 110–224, 225–287 | `e2381147cc172ac3b2fa7d92a44eb7051318cec2bbd1e2892957a423eaaf12e1` | Request cadence, catalog mask, paging, response correlation and localized feedback. CM-046. |
| tmproject/TMProject748/internal/app/scenes/TMFieldSceneEvents.cpp | 1–215, 216–420, 421–620, 621–811, 812–965 | `8e9ca3cbb8e1ffbe2d0d166a0f2bb96ecaa601cc6ff6c569001e90738ce508fc` | NPC menus, Gamble and firework controls, TOTO, quiz, instance and war state. CS-115, CS-116, CM-045. |
| tmproject/TMProject748/tests/ReceivedPacketDispatchFeaturesTests.cpp | 1–144, 145–287 | `f785c9fc38601ed2ffa9ed28546b80e10ee89fc0209f2a319416b1db52ed39eb` | Auto Trade, capsule, firework and Gamble frame gates. |
| tmproject/TMProject748/tests/ReceivedPacketDispatchRequestsAndEventsTests.cpp | 1–112, 113–224 | `5f26076f6887209a4beaa0798924c193477083f8f8f6bbac4811631b604ce019` | Request ABIs, score and kill frames, quiz state and expiry. |
| tmproject/TMProject748/tests/ReceivedPacketDispatchWorldStateTests.cpp | 1–206, 207–410, 411–618 | `e6ec2fc35f8c4d5dbfc52a7b64753281bd41db1daa298bcd09c6d7371c55efbe` | Drop catalog, world DWORDs, gold transfer, HP/MP and inventory and affect snapshots. |
| tmproject/TMProject748/tests/FieldShortcutContractTests.cpp | 1–122 | `f2bdecf6189e6a95072510a49b988375655e199fcaa56bf139ef018e022a067f` | Accelerator resources, source contracts and Help rows. |

## Batch 29 coverage

Paths start at the repository root.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| tmproject/TMProject748/CommonFiles/SharedStructs.h | 1–70 | `6dff50c6858fb4f5f789175874dc38b5091aa8d479cfd6f375d343a92be75128` | Shared Win32 header types, login field order and build ABI. |
| tmproject/TMProject748/cmd/client/TMProject.cpp | 1–17 | `639cd223f9de9c279a923427ce1d2ce87cae18142ec304d27dbe7fdcc77132e2` | Resource transport and hybrid GPU preference exports. |
| tmproject/TMProject748/cmd/client/TMProject.h | 1–5 | `c336890ef09f0b369fa3350c081f78a14651359cb716b9c8a4947f17c40454ec` | Win32 resource identifier entry point. |
| tmproject/TMProject748/features/macro/MacroFactory.cpp | 1–44 | `cc974fd214eec0555bc0cc4b21e667b9b23733e178fbde1e3a9ad1c7b32f3ae7` | Lazy tier allocation, exclusive map ownership and borrowed results. |
| tmproject/TMProject748/features/macro/MacroFactory.h | 1–29 | `fbf706cb3fc8f0c9d64a495647193d9fc23f6d392eb000c5fcde9b13671b7503` | Factory lifetime, ownership and noncopyable contract. |
| tmproject/TMProject748/features/macro/MacroMsg.cpp | 1–41 | `45c58e85c860608caf66ed699adb6c65a3fc9ff76a61f15f33462c66af298e9b` | Legacy water macro tier selection and coordinate dispatch. |
| tmproject/TMProject748/features/macro/MacroMsg.h | 1–32 | `54f55746e605cd27ab2c6a526d67c38463c8ea46435f018ecd6edf1cef23f7e9` | Singleton facade, unused declaration and dormant state. |
| tmproject/TMProject748/internal/app/compat/NewClientB.h | 1–4 | `b1de520afd1b7621ec361969891fc8eaca62880c3f306a8eccfda034eb911468` | Empty compatibility placeholder. |
| tmproject/TMProject748/internal/app/scenes/TMFieldSceneSocial.cpp | 1–121, 122–264, 265–416, 417–553 | `5868893c1bd716e41af301e0a4daf5f6f9da4ab572d2c954eda4e6bdd84ae406` | Guild mark worker and cache lifecycle, party messages, prompt setup and texture eviction. CS-118. |
| tmproject/TMProject748/internal/application/CatalogItemSlots.h | 1–25 | `a04c635210814c68255fb0bfa516d7cd7a40def0f993f7f72564518e2e3484ae` | Snapshot sanitation against catalog bounds. |
| tmproject/TMProject748/internal/application/DamageNumberPolicy.h | 1–18 | `2f8507286dd154783af4713b0a6aff6d720566964ceb51e70071398c4713945d` | Damage styles and texture atlas selection. |
| tmproject/TMProject748/internal/application/FieldChatControlPolicy.h | 1–40 | `5a205c0208b44ff459ec75d3fee4303dcb041801d3619fc9d3cee9cda1c4127e` | Native hit targets and optional filter decisions. |
| tmproject/TMProject748/internal/application/FieldChatSubmitPolicy.h | 1–109, 110–208 | `e96ac001ee6dc60d06bb73446836d21bf4076f908189794e3ac02ce6b1e66a14` | History, wrap-safe flood window, prefix and localized command routing. |
| tmproject/TMProject748/internal/application/ItemPriceOverride.h | 1–46 | `7a702d3135863629e84fb902b243c4223bb45b4bf52f221b3eade2f9a239b170` | Bounded native price records and pre-application validation. |
| tmproject/TMProject748/internal/application/NativeVolatileRoutes.h | 1–82 | `5b32e1dadaed8b26d5a9d49830438b6fb81f9ad1aece61129ab5f7be286de1a2` | Item and code precedence, request categories and right-click policy. |
| tmproject/TMProject748/internal/application/PremiumMountMagic.h | 1–44 | `4e82813f53a82c727aae685533ec421a71bf4586e05892ca3b76a9ce1d659b57` | Effect accumulation, time eligibility and bounded damage projection. |
| tmproject/TMProject748/internal/application/SlotItemConfirmation.h | 1–30 | `a0d4a743b6918c8432759173385b3a81a58ea63cfe7a4b46d368b4478d89d103` | Value snapshots and single-use confirmation. |
| tmproject/TMProject748/internal/core/BaseChecksum.h | 1–30 | `78187f28e4a1df29ca48c16032a16d4fb6565d0be2a77569574a2ecdaa6f0be7` | Legacy signed byte aggregation and final branch binding. |
| tmproject/TMProject748/internal/core/Basedef.h | 1–106 | `3f2e13d7d2ebab8f562c28cd7c3383a2cb174cf9553c7824c8134db13687b9ad` | Shared chapters, asset read entry points and combat, movement and text APIs. |
| tmproject/TMProject748/internal/core/BasedefGlobals.h | 1–20 | `66be3aba05c5069d15c87d1c1f4309183dbd5074d309d56bbdd897cf3fada991` | Compatibility table and handle declarations. |
| tmproject/TMProject748/internal/core/BasedefText.cpp | 1–131 | `8d6d93fe2fb83c066c0388b8f79b31b0d9dceea039c61be64680d300e7f0e85c` | Temporary formatting, byte-boundary checks and name validation. |
| tmproject/TMProject748/internal/core/ClientSettings.h | 1–107, 108–182 | `284348e9f5c5938603b3dca8c2a785aed3584e445cb448ac0d7564e4b1505e7c` | Numeric parsing, file reads, layout, idle profile and frame timing. CS-117. |
| tmproject/TMProject748/internal/core/Enums.h | 1–78 | `89599b476018fbcaba675e355dfad283e9583a3cac2c43baa317ced6731157f9` | Resource render values, item masks and animation indices. |
| tmproject/TMProject748/internal/core/LegacyDWeaponVisuals.h | 1–49 | `1fd3b717f8a49c6f4409eeedd11a53ffb98e8aab4b961738a6125181e064155e` | Scoped artwork aliases and bounded copy. |
| tmproject/TMProject748/internal/core/MacroLevel.cpp | 1–141, 142–266, 267–390, 391–427 | `f9bacec06cce99ef6e8cc3180bbdc6e739fe7a1dce1e657048e23bfe4e80f616` | Dormant tier actions, duplicate packet construction and inventory dependency. |
| tmproject/TMProject748/internal/core/MacroLevel.h | 1–64 | `d39a424dae63caea0ab1e4111e56b36d1817e4d2768eee3c885fe16bc0c704fb` | Owned tier interfaces and scroll constants. |
| tmproject/TMProject748/internal/core/Resource.h | 1–39 | `52442e420c15480fed2825d803f9c22d1521380934180e495811a4b4848c4802` | Resource editor template and active launcher/UI IDs. |
| tmproject/TMProject748/internal/core/TMGlobal.cpp | 1–137 | `44ef44f6a5ffd210fdef365e514295cf388074edb19fff00c8742649433ab621` | Shared process state, managers, scene and UI defaults. |
| tmproject/TMProject748/internal/core/TMGlobal.h | 1–164, 165–289 | `5f0c468255dbe9d7486c5d40795f50bd54a7c5e8a06544eaf9474056fe24b031` | Compatibility globals, colors, tile prompts and presentation tables. CS-119. |
| tmproject/TMProject748/internal/core/WYD748Compat.cpp | 1–87, 88–170 | `95158dd89f9e6cb497997f50d30ef0134b3137a311f89e07e8cad8cfa6b071e5` | Build-time score, login, actions and world packet ABI assertions. |
| tmproject/TMProject748/internal/core/pch.h | 1–38 | `2e48754ffae28c7c0db2d40e9241fc5127119ebf8a08063db231a9f608b4dea3` | Windows SDK selection, DX9 import guard, shared types and DirectShow build input. |
| tmproject/TMProject748/internal/core/singleton.h | 1–55 | `1ba2ec7f24ebcd751cc532cff39c8abdc2a25f74ef0825ed722340dae8ef036b` | Function-local lifetime and shared include dependencies. |
| tmproject/TMProject748/internal/ui/AffectSkillIcons.h | 1–12 | `6b114bcded54b4bb52815dcfcd4d2591611b4b1715cf76427a04a41bfa44c3ff` | Native-to-display atlas mapping and coordinated entries. |
| tmproject/TMProject748/internal/ui/FieldChatControl.h | 1–58 | `cbeecfd825f9e5beaaef22d34356fdd4f0686cf8eb04864e2ec2ca5122540211` | Borrowed controls, filter mutation and optional paired button updates. |
| tmproject/TMProject748/internal/ui/GuildMarkDownload.h | 1–59, 60–134 | `854ec85136d624f6c0a715d806677a608a60672749b8bf208b57d3dc6416e201` | BMP framing, bounded response reads, pending slots and process-lifetime completion queue. CS-118. |
| tmproject/TMProject748/internal/ui/HudController.h | 1–93 | `665ebb50f4bb4e9d1db519c9e871e016ae8934ee33d15cc8ec73433a1dfe4b16` | Legacy static HUD declarations, inventory references and retained data. |
| tmproject/TMProject748/internal/ui/NativeAylinPreview.h | 1–79 | `80a143bd401fb55fd6c2a4174d63e592db04371283f67205bc63243786b17617` | Value-only refinement previews and legacy effect order. |
| tmproject/TMProject748/internal/ui/OdinComposition.h | 1–36 | `5fde3c2cb95e34a0b5728213312abcc37e8b58d196be6914397b74c539466235` | Client recipe precheck and server ownership. |
| tmproject/TMProject748/scenes/demo/TMDemoScene.cpp | 1–50 | `eeee4f7e9e65c8d8a7eee7d3f8b894bb582323cb6eb23775256168526f1f0518` | Inert demo lifecycle and event callbacks. CM-047. |
| tmproject/TMProject748/scenes/demo/TMDemoScene.h | 1–44 | `94a9ac34eba7c46bab29570f33513bff4ab7dd73d847446d9c0be749530a3608` | Dormant scene declarations and uninitialized state. CM-047. |
| tmproject/TMProject748/tests/ClientSettingsTests.cpp | 1–84 | `499d99162d5696caca3b8edd7fa0367170fcb5b8f2be6986b3f5b103699cd951` | Numeric bounds, comments in single lines, layout and frame timing. CS-117. |
| tmproject/TMProject748/tests/FieldChatControlTests.cpp | 1–111 | `a2fd242962737867445474cd4aa3e87779c145bab075adc7750d53937467f48a` | Filter dispatch, optional controls and event order. |
| tmproject/TMProject748/tests/FieldChatSubmitPolicyTests.cpp | 1–118, 119–252 | `943322b2243ada5e4bf40cafcd7fa863b01da2e89fe8743d7e4fa3b2458c2be4` | Legacy comparison, exact prefix domain, history and command cases. |
| tmproject/TMProject748/tests/LegacyDWeaponVisualTests.cpp | 1–115 | `4aefd926bb82c0a03f053ead5f6e489b27e355492beb726f10780315987fba9f` | Bounded synthetic aliases and packaged item table assertions. |

## Batch 30 coverage

Paths start at the repository root.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| tmproject/TMProject748/internal/core/Basedef.cpp | 1–195, 196–381 | `dea5a852d35ae2d4289dff2304e0b21c2885d50a9cd4b305e09eff3d1b1c70ab` | Startup asset tables, map attributes, name and locale reads, and packet-era globals. |
| tmproject/TMProject748/internal/core/BasedefCombat.cpp | 1–93, 94–190, 191–273 | `b5b67add0867f80d34fc3371458252488adf290d496bbeab91525ce77f6ccf91` | Damage, speed, mana and learned-skill prediction and sequence calculation. |
| tmproject/TMProject748/internal/core/BasedefLimits.h | 1–146, 147–278 | `8649e697ed537170a1cd2b59e72df6a1a6817a2f8578739dc910f1dfc3ef76bc` | Value boundaries, effect and mask constants, dependency ownership and ABI guards. |
| tmproject/TMProject748/internal/core/BasedefPackets.h | 1–215, 216–435, 436–642, 643–845, 846–1040 | `e49ddc953f010f3ec07b7ca54f82452df0f3585d0905358fb64e68b1537097b2` | Legacy and current packet layouts, capacity and offset checks, and active attack consumers. |
| tmproject/TMProject748/internal/core/BasedefStructs.h | 1–188, 189–375, 376–564 | `8281b4c43febeec9b35d2eb830379c5a06ea1a91585570982c8311eaec718e17` | Shared score, item, character and catalog layouts, signedness and storage boundaries. |
| tmproject/TMProject748/internal/core/BasedefTables.h | 1–230, 231–460, 461–700, 701–940, 941–1160, 1161–1374 | `58cd2b2bfced9f610024e2208edb010436ecd5cfa3570d6f20513bd43578bc5a` | Checked level thresholds, mount bonus rows, effect IDs, inventory footprints and ground masks. |
| tmproject/TMProject748/internal/core/BasedefWorld.cpp | 1–185, 186–369, 370–551 | `21015464e117a51ffd27d4d1aa92e2d05f6268ca6a93d5c569fbe5cc651fa2ad` | Movement path, combat sight, map coordinates, projection and dynamic collision. |
| tmproject/TMProject748/internal/core/Structures.h | 1–240, 241–480 | `48dde52cfca5dee736b17fc78665336ed4453d0b9f02864f1cf366b191ca7ed9` | Vector math and assignment, fixed vertex fields and structures for appearances, demos and map assets. |
| tmproject/TMProject748/tests/CoreDataSafetyTests.cpp | 1–199, 200–371, 372–508 | `35a8f66d249eaae0da0f6d82d668eb06a8dc4d51ee39e9260daaa7e889973878` | Checksums, progression, protocol-safe data, prediction, locale input and mount-health checks. |
| tmproject/TMProject748/tests/EquipmentDamageFixtures.h | 1–18 | `80a80fea79f9a6a3093549652fbb361ebe0f61a50c2b0309f7326fc61ffdcb86` | Versioned input rows for the shared equipment damage calculation. |
| tmproject/TMProject748/tests/SkillPredictionFixtures.h | 1–83, 84–167 | `1215612531ed9eb15059e21cc1866b885dff961c0440fc802d8ddee931e83550` | Fixed skill calculation inputs, expected magnitudes and mana across classes and tiers. |

## Batch 31 coverage

Paths start at the repository root.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| tmproject/TMProject748/internal/core/ResourceControl.h | 1–250, 251–500, 501–750, 751–1000, 1001–1250, 1251–1500, 1501–1750, 1751–2000, 2001–2203 | `9e3fc6fc5f903ffd02cd73d9624ae1693693f1e8f31aa1aba4817b653929e95e` | Checked each declaration and all 15 numeric alias groups. Followed active repeated IDs into their scene owners and lookup behavior. |
| tmproject/TMProject748/internal/render/d3d11/TerrainTexture11.h | 1–30 | `35e2fd298a37097d4b6845786b948b8f05d7f5825bf119b667cbdb755d6de795` | Resource ownership, failed-load throttle, eviction and upload failure classification. |
| tmproject/TMProject748/internal/render/d3d11/TexturedDraw11.cpp | 1–175, 176–330, 331–486, 487–644, 645–791 | `7fb18eaeb7ecb71a67c8162dc1bcb93802e0ebab4d40cecd2f1cd85ac8b4045e` | Shader inputs, color and alpha, lighting and fog, resource creation, indexed and streamed draws, samplers and UI submission. |
| tmproject/TMProject748/internal/render/d3d11/TexturedDraw11.h | 1–217 | `4bdf4f5414dcaecf73ff51c0da6b0a9aeb47be220fd7a28be0a27ea672957185` | Blend, depth and cull contracts, geometry and palettes, terrain, UI styles, and resource ownership. |

## Batch 32 coverage

Paths start at the repository root.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| tmproject/TMProject748/internal/app/scenes/TMSelectServerScene.cpp | 1–161, 162–322, 323–483, 484–645, 646–802, 803–963, 964–1125, 1126–1285, 1286–1445, 1446–1608 | `0465c110d2c2662f39334b5cff23a1ce33d773e2615cd6b05a98ba502de6f691` | Startup and failure ownership, server status and endpoints, account authentication, scene lifecycle, camera and demo branches. |
| tmproject/TMProject748/internal/app/scenes/TMSelectServerScene.h | 1–96 | `087cd460658afdab7ea0c3242b56f560541ee8072f94853e646adb3ef4a01aea` | Connection callbacks, pending state, scene pointers and demo arrays. |
| tmproject/TMProject748/internal/app/scenes/TMFieldSceneMix.cpp | 1–160, 161–315, 316–473, 474–598 | `8e8d091762c08f03880ecd326ec527fc6d42ad28ba8e8c72e9e3ed783d05111b` | Panel and cargo ownership, recipe preview, submit, cancellation, completion and NPC classification. |
| tmproject/TMProject748/tests/ServerNameAssetTests.cpp | 1–138, 139–270, 271–394 | `3bfdf0c91e22867000cff7a69116a311705d495d2672f789f6fb89f0e83b43e5` | Endpoint name catalog, asset pack bounds, staged loads, atomic map parsing and presentation fixtures. |
| tmproject/TMProject748/tests/LoginCredentialContractTests.cpp | 1–143 | `0f96adc340c2e8ebbf02108041bf399ea175e1da1cf8429e648fe772c7e68388` | Credentials, rejection paths, pending attempt and disconnect transitions. |
| tmproject/TMProject748/tests/ArchitectureTests.vcxproj | 1–135 | `3d964e2b74b5b9e25bfbf1bb23a698dd7a837bb9e6c9a3bb632ff0fa9a00a1c5` | Compilation inputs, native SDK resolution, asset backend and runnable test target. |
| tmproject/TMProject748/tests/PacketViewTests.cpp | 1–154, 155–308, 309–467, 468–618, 619–761 | `71c44caa2f1db0c13eaf1ca831a17dde48a888ff222597cd3ac84d28348f4c9f` | Runner, suite registration, ABI, checked dispatch, exception handling and transport boundaries. |
| tmproject/TMProject748/tests/ClientConfigAssetTests.cpp | 1–96 | `0b300e3ffae8e3def64f935ecaa621b882c47c470e1dcd1570703b10162726ff` | Config fixture ownership, optional launcher data, required settings and version width. |
| tmproject/TMProject748/tests/ClientLanguageAssetTests.cpp | 1–192 | `b11e01bdd227e7051e211779f74e9d158d23d25a045fa216fff79a9601e20c9b` | Language selection and persistence, PID-scoped fixtures, fallback and runtime asset translations. |
| tmproject/TMProject748/tests/LocaleBoundaryTests.cpp | 1–55 | `e16355b62318695c38d4dccba358799a5d261f7585a5803a107c92bfe9765380` | Quest index limits, PT text conversion, font measurement and object cleanup. |

## Batch 33 coverage

Paths start at the repository root.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| tmproject/TMProject748/internal/app/scenes/TMFieldScene.cpp | 1–225, 226–451, 452–672, 673–886, 887–1106, 1107–1320, 1321–1501, 1502–1684, 1685–1862, 1863–2028, 2029–2193, 2194–2358, 2359–2520, 2521–2690, 2691–2860, 2861–3030, 3031–3204, 3205–3374, 3375–3545, 3546–3713, 3714–3860, 3861–4005, 4006–4150, 4151–4295, 4296–4440, 4441–4589, 4590–4735, 4736–4890, 4891–5044, 5045–5206 | `0421fd2f2fc3259f7d9f8360fa7d49da6e414dab8f7dd6621b9b68300945973f` | Construction, partial initialization, scene dispatch, prompts, chat, inventory, social requests, frame ordering, delayed actions, packet gates, resource cleanup and dormant code. CS-126 to CS-131, CM-053. |
| tmproject/TMProject748/internal/app/scenes/TMFieldScene.h | 1–205, 206–405, 406–600, 601–789, 790–979, 980–1170 | `9792060878055ce861738051fa8cb7843f7b3bb677e85b1b3cd87789415e27ba` | Scene entry points, domain helpers, state initialization, packet lifetimes, control ownership and native inventory and portal dimensions. |
| tmproject/TMProject748/tests/FieldSceneChatContractTests.cpp | 1–175 | `09f28d2ff5247db017595c072573cb1198885da0098b3b86d024b71e31c8c7b4` | Source contracts for chat ownership, dispatch precedence, party leave, focus, and extraction of actual methods. It does not submit a chat draft in a scene. |
| tmproject/TMProject748/tests/HellStoreClickContractTests.cpp | 1–75 | `8aac986b22aac7b1a78b12b0e6c23b4af5f66ef7b34b1702c366f68d7f08d192` | Source contracts for native store eligibility, priority, resource bindings and pending NPC identity. |
| tmproject/TMProject748/tests/InstanceQuestionTests.cpp | 1–86 | `6a5f4c14b7b093577cb55e3f0671651e66fb6295c7207d37c4d72f24ad4edc19` | Both map fixtures, checked dispatch, localization, clock wrap, timeout, close and scene reset. |
| tmproject/TMProject748/tests/SummonVisualScaleTests.cpp | 1–54 | `e643ae54d39a04913f568c0bfedf4eee23eb88be7139088386caa1e865ffe8f6` | Companion identification, scale helper and appearance dispatch precedence. |

## Batch 34 coverage

Paths start at the repository root.

| Path | Reviewed lines | SHA-256 | Review |
| --- | --- | --- | --- |
| tmproject/TMProject748/TMProject748.vcxproj | 1–791 | `21bda9ba517a44c4fd7432d2e64517a9deff97fd64ca0b19f6a3e5d940724142` | Project configurations, native and compatibility conditions, source exclusions, dependencies and reporter reference. |
| tmproject/TMProject748/TMProject748.vcxproj.filters | 1–1645 | `638787743eb0c40ee6adb0a14a361646a09856cb64573b3f61caae4fbabd7849` | Project filter ownership and source/header registration. |
| tmproject/TMProject748/tests/AnkhInventoryTintTests.cpp | 1–56 | `9a96863504a5a174166264af920bd256260a41dc05ca6baea59c8c5767ac80fa` | Inventory and ground ankh tint regression oracle. |
| tmproject/TMProject748/tests/AuditSafetyTests.cpp | 1–460 | `1576c91bfd6cf099a635bc2beb93d099b09799da935f63054ff7267021f785f2` | Bounds, ownership, parsing, texture, mesh and text safety suites. |
| tmproject/TMProject748/tests/Build-MountedCombatProbe.ps1 | 1–67 | `aebb02a4f508c8ee5afd29ee016a55a8df485c66ebd57ffcaff99081c20b21ca` | Isolated DX9/native probe source replacement and build inputs. |
| tmproject/TMProject748/tests/ClientIoProbe.cpp | 1–90 | `6e58067e648e1586dabdc9f92792c1a1b6c57dbafee2da4247a9c659395f3c93` | Channel cache, missing asset cache and bounded I/O probe. |
| tmproject/TMProject748/tests/ClientIoProbe.vcxproj | 1–24 | `d73d5d376572cc4ca19a416ffb858acb5948cf3ed20da3e1d82888dfc9383f46` | Client I/O probe build contract. |
| tmproject/TMProject748/tests/CriticalFlowTests.cpp | 1–368 | `b45c18ca5d12f8536e1e4740626cf4cefff4a7598debe94aa5c50d97adb21fbd` | Scene initialization, chat, party targets, inventory slots and locale contracts. |
| tmproject/TMProject748/tests/D3D11FieldSceneTests.cpp | 1–1782 | `a6569ca95fadcee7ca81629f64b2680ca78f909371a913bf90564156d442c183` | DX9 reference and native DX11 scene, resource lifecycle and visual comparison harness. |
| tmproject/TMProject748/tests/D3D11FieldSceneTests.vcxproj | 1–45 | `79784d676472e454a5669e455b7973a842f516c732f0a2cac52100a353fd3774` | DX11 scene comparison build contract and DX9 reference linkage. |
| tmproject/TMProject748/tests/DyeTextureStagesDeviceTests.cpp | 1–708 | `9e8941614a2a853cc6d84a12012e75d5734898dbd4b78c003a516c9ec14a9ce7` | DX9-only texture-stage and dye shader regression oracle. |
| tmproject/TMProject748/tests/DyeTextureStagesDeviceTests.vcxproj | 1–44 | `09490af5d974afd2eaaeaeef1b0c511da985323daac06fa9df9b6974a898f19b` | DX9 dye regression build contract. |
| tmproject/TMProject748/tests/EntitySafetyTests.cpp | 1–587 | `5d88e5f94581ebe46eb95894ecc1b86569e0db8a73a98d521251fef7e128ba8b` | Entity lifetime, movement, camera and source-contract safety checks. |
| tmproject/TMProject748/tests/FieldScene748.h | 1–295 | `e7abdc0b6911280244f2d82a67b9022ca5b25feaf17285cde7239ebb7f3e6ce7` | Integrated 7.48 terrain, animation, mesh and HUD fixture loaders. |
| tmproject/TMProject748/tests/FontGdiResourcesTests.cpp | 1–243 | `76dd0d632b2da53c381f22456e7b71fc852ad189e01ee7e731f66c5232142df2` | GDI resource acquisition, rollback and repeated lifecycle checks. |
| tmproject/TMProject748/tests/FontTextureUploadTests.cpp | 1–198 | `cf53a3619ca6d2724c8828d07139d00a0289f3a65e033dca76fff599b34dfd17` | Font texture upload bounds, format and fixture checks. |
| tmproject/TMProject748/tests/GroundAttachTableTests.cpp | 1–765 | `1133a75404a3a828e56303ed928e1efb10141a3110ce633afd48526e881d3bca` | Terrain attach-table equivalence and boundary checks. |
| tmproject/TMProject748/tests/Invoke-MountedCombatProbe.ps1 | 1–99 | `5f99bdae01d2b7ddf2010389d1822f0410b556647282d330d966fba3052d3c80` | Two-client isolated mounted combat orchestration and module inspection. |
| tmproject/TMProject748/tests/KefraPortalTests.cpp | 1–214 | `497af183e9bffb3759013fdd37f24d78b729f0566ef229b30a11c5401ded03a5` | Kefra portal packet, visibility and route integration checks. |
| tmproject/TMProject748/tests/MountedCombatProbe.inl | 1–182 | `5d3005697742ceb9dfd266026fa2398e832355f57345f22ff43f2249c24d6f1f` | Instrumented login, field, mount combat and capture probe logic. |
| tmproject/TMProject748/tests/NativeRefinementPresentationTests.cpp | 1–274 | `9d64b73153e3dc6eeb2aaf40f4a5767842711cfd44cd11c8ee1d7e13ed73e68f` | Native refinement, glow, mount and weapon presentation contracts. |
| tmproject/TMProject748/tests/RemediationImprovementsTests.cpp | 1–287 | `657b6a2a20549e7e2f68bb8d85b6a988e1a215993bbb2d87ec4836a75f8e26d2` | Source-contract regressions for remediation improvements. |
| tmproject/TMProject748/tests/RenderStateCacheTests.cpp | 1–284 | `1fa0e2796dd5a99ec83652dca48338d430cec8e94083ea361bbc74878d21bcd3` | DX9 render-state cache rejection, retry and reset checks. |
| tmproject/TMProject748/tests/RuntimeAssetLimitsTests.cpp | 1–327 | `295825a161e7036315a9ff7d3ceee134cd57a4782d4baf7a80d17fbc1d335530` | Runtime shader, mesh, texture and asset limit checks. |
| tmproject/TMProject748/tests/SceneDisconnectContractTests.cpp | 1–3028 | `fd02d4d5a812594ecc77f62df4a696f5d3b1f21e39195c729b25abaeaf572c8a` | Scene lifecycle, packet, inventory, terrain, UI and disconnect contract checks. |
| tmproject/TMProject748/tests/ShaderResourcesTests.cpp | 1–196 | `79af01ca13a8a33972e11843e1a7f1e1027b96586a7b1899a3da4912e3ce2e5e` | Shader file ownership, parsing, publication and cleanup checks. |
| tmproject/TMProject748/tests/SocketReceiveTests.cpp | 1–770 | `41c2be0945ffe41f8c45aec4b8f56279a7855d13042656a0bc65be1a5ddb4fc6` | Fragmented receive, queue, event and loopback socket checks. |
| tmproject/TMProject748/tests/SocketReceiveTests.vcxproj | 1–49 | `d87cf3838fb10bfb42aa4e37448939a54f780427f29ef1b5a49d6249304d1ada` | Socket regression build contract. |
| tmproject/TMProject748/tests/TerrainTileMapReaderTests.cpp | 1–137 | `66b3ffd952aabb24aa5d1b9ef7287045edcbe2bf5d99e4e4c95a5c813ab91b1f` | Terrain record bounds and shipped-map fixture checks. |
| tmproject/TMProject748/tests/UIBinaryTests.cpp | 1–549 | `80d08bc586ffb0bb9a84d0e7134f267098dd96a05a25487f7b7d3ee03421d01a` | UI binary parser, transaction rollback and runtime asset checks. |
| tmproject/TMProject748/tests/UiModeContractTests.cpp | 1–736 | `cabd84133a7cbb15067c3577354c90fd95b201caca87c5acb988f2943dc42e27` | UI mode, layout and interaction contracts. |
| tmproject/TMProject748/tests/mounted_combat_receipts.py | 1–140 | `22519cdd4e9265aca8f1b37d8b7461eb7eec35e91ce822b00839d09d73b8b09a` | Mounted combat server, observer and receipt reconciliation. |
| tmproject/TMProject748/tests/test_mounted_combat_receipts.py | 1–59 | `de64860b67bbf0cd009ac983b659c81c140c139b712ef432021d5b770a36f5fc` | Mounted combat receipt unit tests. |

## Evidence and continuation

- **STATICALLY VERIFIED.** Covered the listed source ranges and traced selected
  call sites in startup, music, native drawing, texture management and Go
  login. Supporting excerpts do not add coverage to their files.
- **AUTOMATED TESTED.** The existing Release socket binary passed 295 checks.
  The existing WARP test passed alpha, depth, world draw and repeated loss
  and retry checks. Receipts include each test executable hash and exit status
  in `SOURCE/CLIENT/build/source-audit-2026-11-27/`. These runs do not reproduce
  CS-001, CS-002 or CS-003.
- **AUTOMATED TESTED.** The isolated Batch 02 probe passed with SHA-256
  `4282981B69691C58A840B32CEED0224074D97C7BF55329449FD97CEE335CC91D`.
  It demonstrated the presentation recovery gap, screenshot replacement
  and two-client gamma restore order. It used a fake presentation result,
  the real WIC encoder in an isolated directory and a fake desktop ramp.
  The Release native build also passed 3,199,531 architecture checks,
  including the registered packet dispatch checks.
- **AUTOMATED TESTED.** The isolated Batch 03 probe passed with SHA-256
  `42A276BCF6F76A094C67E2127AD07B7C81B3B9A5128CC7ECCE52596ADA4996A1`.
  It checked the shipped music list, both track files, the neighboring
  terrain files, weather classification and the selection camera record.
  Existing parser, camera-count and corner tests do not exercise those
  full application paths. Keep the probe and receipt beside the ledger.
- **AUTOMATED TESTED.** The isolated Batch 04 probe passed with SHA-256
  `0A623DB09109BA4342E144D07414F0FE8B13889E57E1424A8C0B4B6DCE6D75F1`.
  It measured the command text cutoff and confirmed the affected text
  bindings in the 85-record stock selection resource. It reused the RC
  record readers and the message line parser. It did not start the scene,
  send a creation request or simulate an interrupted resource load.
- **AUTOMATED TESTED.** The Batch 05 probe passed with SHA-256
  `7B586A29C1C4688612B56BE33466F3FEF311575BC889238599A0B9DD62DC8F13`.
  It uses the production record reader on the shipped maps and checks
  the two water expressions at a stock mesh vertex. It ran all 70
  `WorldTerrainSafetyTests` checks. The checks cover boundaries and map
  policy. They do not exercise mouse picking, light traversal, float scene
  updates, or DX9 buffer failures. See `batch05-receipt.log` in the audit output.
- **AUTOMATED TESTED.** The Batch 06 probe passed with SHA-256
  `FEBEB13AA2275C2E490A6FF8A5689B825D93846513EA6C4E72E854C13275F331`.
  It observed the waypoint stall and ran 5,385 existing field action
  and combat control checks. It used the real route table, flight
  helpers and the scene's speed rule. Game input, actual frame pacing and
  packet delivery remain outside this probe. See `batch06-receipt.log`.
- **AUTOMATED TESTED.** The Batch 07 probe passed with SHA-256
  `F8C20306894D5DAE2BF6612E2A808FD188B5420DBB60D2D1E324AC8CBA3C4F56`.
  It reproduced the sparse-belt stall on both pages and ran 602,570
  existing combat checks. The existing checks cover packet construction,
  damage tails, local HP and MP projection, and hit number timing.
  They do not cover end-to-end skill enqueue, input fallback, or observer
  hit application. See `batch07-receipt.log`.
- **CLIENT-TESTED.** The existing stock PT field receipt matches the latest
  candidate. Rechecked the staging hashes, PE imports and recorded modules.
  See the [graphics plan](../../DOCS/client/performance-and-visuals-plan.md#foliage-alpha-per-draw).
  No new in-game reproduction for the audit findings.
- **AUTOMATED TESTED.** Batch 08 used the original movement and pickup
  methods with test planners, grid, clock and output. It reproduced CS-035
  and CS-036 with positive controls. The probe passed 87 actor and 134
  resource and death-policy checks. Its SHA-256 is
  `45620680CA43E1B19969C5B8876F9B1FFCCD6DAA7919CE56B387C23F6C3CF514`.
  Three focused server currency and capacity tests passed. They cover
  commit, rollback and rejection, without sending a client request.
  See `batch08-receipt.log`. Live route frequency and full-bag pickup
  remain pending.
- **AUTOMATED TESTED.** Batch 09 passed three attack-effect timing checks
  and 515 existing observed-affect checks. The timer probe uses the shipped
  checks and assignments with a simulated clock and counts emissions in
  place of drawing them. Its SHA-256 is
  `BB0E4704C51E25B6DADA6A9AF84B4B90A1BBEC348D246CF4AC02CD54725C6375`.
  See `batch09-receipt.log`.
- **STATICALLY VERIFIED.** The actor invalidates the body mesh and restores
  the body and cape. Skin restore first releases its previous frame tree.
  The inspected DX9 skin buffers use the managed pool. This asymmetry
  alone does not show a reset blocker.
  [Actor lifecycle](../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHuman.cpp#L2540)
  [Frame ownership](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp#L110)
  [DX9 buffer creation](../../SOURCE/CLIENT/TMProject748/internal/render/mesh/CMesh.cpp#L983)
- **AUTOMATED TESTED.** Batch 10 passed ten isolated checks for effect
  dispatch, terrain placement, visibility and clock arithmetic. The probe
  uses production statements and the complete shade position method with
  simulated terrain and time. It also ran 68 existing field-view checks
  covering camera, server weather and scene contracts. Probe SHA-256
  `7CB4C2322DFA4F9E61570DF0352F78F8C91E6E2FAD7DE8BFADE21A2F95A469AB`.
  See `batch10-receipt.log`. These checks did not draw frames.
- **AUTOMATED TESTED.** Batch 11 passed ten isolated checks for banner
  retirement, cache retention and effect lifetime. It ran 41 existing
  mount rider checks and five cape offset checks. The probe executes
  production comparisons and cache statements with test doubles for
  side effects. SHA-256
  `10CCBE8A3A47EB427678990F0493E84463603D1FFC86495114A355DCD1E5DAF3`.
  See `batch11-receipt.log`. The unsafe wing lookup was evaluated by
  static tracing. None of these checks launched the game.
- **AUTOMATED TESTED.** Batch 12 passed 11 isolated reproduction and
  control checks. It executes the production selectors, flight state
  and mesh-scale assignments with test doubles for graphics, and calls
  the NPC scale helper directly. The existing refinement test passed
  65,540 checks. Probe SHA-256
  `96A0CE7FAEB9E2391B5EE2A4FE88D1AF267785E0AA95A5F901B00D613E28F604`.
  See `batch12-receipt.log`. The controls reproduce current behavior
  and do not show a corrected result. No game session was launched.
- **AUTOMATED TESTED.** Batch 13 passed ten isolated reproduction and
  control checks using production recoil, drop, gate and color statements.
  The existing ground-item check passed 469 cases for masks, message
  framing and slot limits. Probe SHA-256
  `BCFDA5CDEEA84167434CD93FE86B2BDC393436BF05C0BE3E293CC2435D7447EA`.
  See `batch13-receipt.log`. Visual and sound behavior remain unverified
  in game.
- **AUTOMATED TESTED.** Batch 14 passed ten reproduction and control
  checks using production arrow and requirement statements and the
  complete collision helper. The coin prompt and ground-item checks
  passed 6,953 and 469 cases. The probe compiler reported the unused
  production local `grade` in the extracted requirement helper.
  Probe SHA-256
  `F3ABE140B970115CA9D3CB5844345F1206020AE6E1EF770C6E79F26A0E60204F`.
  See `batch14-receipt.log`. The beam ownership finding is static.
  No game session was launched.
- **AUTOMATED TESTED.** Batch 15 passed 12 isolated checks and 2,485
  existing Cargo, actions, inventory and trade checks. The probe uses
  the pickup handler, grid insertion and removal, and Carry snapshot
  statements with a stubbed UI. It reproduces the retained entry and
  preserves the empty-slot control. SHA-256
  `D5F8D7108A4BB7447C2FC52BBC8A73FF620CC732C45B21A7E79C3DC49C89117F`.
  See `batch15-receipt.log`. Focused Go game and wire tests passed
  for Gold Fairy loot, mount feed groups and ground, trade and Cargo
  envelopes. The trade focus finding is static. No game was launched.
- **AUTOMATED TESTED.** Batch 16 passed 1,295 existing Premium and
  packet dispatch checks and 137 isolated checks. The probe uses
  production grid position expressions, price and request helpers,
  and the confirmation handler with stubbed controls. It reproduces
  CS-061 and the client-side result of CS-062. SHA-256
  `352847D284AD4DDC9F718C14D8B4CE19873C1DABE842C603AF1ADC12A7E3C01E`.
  See `batch16-receipt.log`. Eleven focused Go game and wire tests
  passed. CS-063 and the skill-grid entry added to CS-028 are static.
  No game was launched.
- **AUTOMATED TESTED.** Batch 17 passed 38,017 existing insertion and
  UI safety checks and 14 isolated checks. The probe uses the capsule
  cache-miss, Nightmare countdown and cursor frame code with stubbed
  controls, and the shared render-list template with instrumented links.
  SHA-256
  `BAEA21D7B33A0AC00BB52C89B7C46CF44AE313D0FDEABF8C6E156EF5649D75E7`.
  See `batch17-receipt.log`. Four existing Go tests and the capsule
  encoding overlay test passed. See `batch17-go-receipt.log`.
  No game was launched.
- **AUTOMATED TESTED.** Batch 18 passed 14 isolated checks and 5,780
  existing list ownership and GDI layout checks. The probe compiles
  the actual input, focus and scrollbar routine bodies with stubbed
  UI and IME operations. It confirms CS-069 through CS-072. The
  separate RC walk confirms the active layouts and list flags.
  SHA-256
  `9C78DB91EDC9C1E0BBF7D142D374F151594693040DCFFFA88FD1ED8C0B86C2AC`.
  See `batch18-receipt.log` and `batch18-rc.log`. CS-068 is static.
  The shared input path uses DirectInput 8 and Imm32 in both builds.
  The D3DX degree conversion macro is a source dependency and generates
  arithmetic. No game was launched.
- **AUTOMATED TESTED.** Batch 19 passed 10 isolated and 5,184 existing
  score HUD, message dispatch and channel-list checks. The isolated
  probe compiles the field row builder, selection event, status fetch,
  status parser and repeat policy with stubbed transport and controls.
  It demonstrates CS-073, CS-074 and CS-077. SHA-256
  28BC5A8768DDBAB557B7ADC27118CFEEA1D0487A2D44E8F739D22F9DBE9473C0.
  See batch19-receipt.log in the ignored audit build directory.
  CS-075 and CS-076 are static. The decoded versioned server list has
  one populated group with channel slots 1 and 2. No game, live HTTP
  request or real channel transfer was used.
- **AUTOMATED TESTED.** Batch 20 passed six isolated and 48 existing
  UI texture list checks. The probe builds the audio recovery methods
  with a simulated sound buffer. It uses DX9 HAL and DX11 WARP to
  verify the mip counts for the shipped Fire01 effect. It demonstrates
  CS-078 and CS-079. SHA-256
  D8DC7BC7BAEE216F5FF061CE3F0E542B7225D74ABD4F4E918A3268D17BB3357A.
  The incremental D3D11RenderTests build and WARP run passed.
  It covers blend, depth, device retry and armor alpha. SHA-256
  0C521D5B527B00EA94D48968D088900BAB605F36947A20311F5F153555664549.
  See batch20-receipt.log and batch20-dx11-render.log in the ignored
  audit build directory. CS-080 and CS-081 are static. No game or
  DirectSound driver playback was used.
- **AUTOMATED TESTED.** Batch 21 passed 11 isolated and 155 existing
  device and resource checks. The probe compiles the MSA loader,
  common cache and frame attachment branch from source. It uses
  shipped MSA files, an injected file-open failure and the local math
  implementation. It demonstrates CS-082 through CS-084. SHA-256
  B7969F79D6E5A5E8271189DEA25EC093698CA6725A490F87ED326BE68814DFAC.
  A read-only asset scan found the two stored vertex layouts in the
  1,867 located indexed files. It verified bone 8 in mm01.bon,
  an01.bon and an02.bon. See batch21-receipt.log and
  batch21-assets.log in the ignored audit build directory. CS-085
  and CS-086 are static. Current in-game effects and GPU output
  remain pending. No game was launched.
- **AUTOMATED TESTED.** Batch 22 ran 27,200 existing checks with zero
  failures. The isolated control-flow probe reproduced CS-088 without a
  device or game launch. Its SHA-256 is
  `3180ad7b7bebfd5bde681944c37dbe49568930aecf12429e7d9b3f4718f304a5`.
  Both costume generator checks passed. They verified the asset links for
  143 items, 135 renderers and 187 textures and the historical mapping for
  153 fallback types. See the ignored receipts in
  `SOURCE/CLIENT/build/source-audit-2026-11-27/`.
- **STATICALLY VERIFIED.** Batch 22 cross-checked weapon enchant lifetime,
  swing draw state, palette bounds, asset variants and base effect
  visibility. CS-087, CS-089 and CS-090 retain the runtime limits noted above.
- **AUTOMATED TESTED.** Batch 23 ran 41,271 existing checks with zero
  failures. The rain movement and firework color probes reproduced
  CS-091 and CS-092. Executable SHA-256
  `7b8cf954c1d8626097ddde1ff8b412ce49aa9741dc51ec77b130badc985b76f6`.
  The probes use current methods or expressions and no real renderer,
  login or server.
- **STATICALLY VERIFIED.** Batch 23 traced ambient dispatch, device state
  across failed effects, lifetime conversion and both rendering branches.
  See findings for the remaining game and hardware evidence.
- **AUTOMATED TESTED.** Batch 24 ran 4,102 existing weather contract
  checks with zero failures. Seven isolated observations confirmed
  CS-096 through CS-100 and the snow case in CS-092. They compiled
  current source excerpts or methods with stub scene and draw objects.
  Receipt and runner sources are in the ignored audit build directory.
  Runner SHA-256
  `917cdc0c3dc2c874e3401f9a7007eac93f9ad5ab5301d8b638b9b207b9d0636e`.
- **STATICALLY VERIFIED.** Batch 24 traced caller positions, instance
  ownership, impact creation and the DX9 and DX11 draw paths. CS-096
  concerns trail cadence. The separate
  [Magic Arrow isolation](../../DOCS/client/performance-and-visuals-plan.md#native-magic-arrow-isolation)
  identified the white effect from an overlapping incoming hit in the
  recorded runs. No current game or GPU frame was generated in this batch.
- **AUTOMATED TESTED.** Batch 25 passed 12 lighting profile checks and
  70 world terrain checks. Four isolated observations confirmed the
  source behavior in CS-101 through CS-104. The runner used current
  branches and parser code with stub camera, scene and draw objects.
  Runner SHA-256
  `a27d4cd191581db58881d4bf6cac52b299c4c0f42f9d738b338d848a40ecd349`.
  The receipt is in the ignored audit build directory.
- **STATICALLY VERIFIED.** Batch 25 checked all 2,048 map checksum
  initializer values and their row boundaries line by line. The table
  has the single -1 sentinel and 2,047 zeros. The terrain constructor
  loads the 8,192-byte runtime table separately. The review also traced
  the camera render entry, DX9 sky and house state, DX11 sky and sun
  passes, and object update traversal. CS-105 remains a static finding.
  No game, GPU frame or performance capture was run in this batch.
- **AUTOMATED TESTED.** Batch 26 passed six performance trace checks,
  64 platform checks and two crash worker smoke modes. Four isolated
  observations confirmed CS-106 through CS-109 using current source
  excerpts. Probe SHA-256
  `39b6e67c3e1122969a6a64464ad34ffdee8616e56d3ef8728bb8fa9524c6c90c`.
  Crash smoke runner SHA-256
  `e4721b1dc14a63b5fb51219eae300a94e2bd5eee12b89beb4fb97d39611c94a3`.
  The receipt is in the ignored audit build directory.
- **STATICALLY VERIFIED.** Batch 26 traced crash setup and teardown,
  trace hooks and DX9 device ownership, sprite state restoration,
  font input and lifetime, and the DX11 build exclusions. Actual
  fault delivery, WER callback execution and failed GPU calls remain
  unverified in this batch.
- **AUTOMATED TESTED.** Batch 27 passed 277 existing Premium Shop packet,
  navigation and modal input checks, ten page tests, and the native
  launcher language and simulated HTTPS suite. The Wine wrapper passed
  Bash syntax and help checks. Two isolated probes confirmed CS-110
  draw selection and CS-111 copy failure. The x86 probe SHA-256 is
  `ef64344b05627811fb7d5592f34774281e672cbc6487d219c3316ac27677423a`.
  The launcher runner and language DLL SHA-256 values are
  `3c99c2af4f12c6d998413233c29a92d055c5acfa4a9614a33d192ac95b50304a`
  and `4ba1a44a6df7884ca010cf5c5e08e49b19e7f848c684709b8f239eeae3886f04`.
- **STATICALLY VERIFIED.** Batch 27 completed the remaining
  `internal/platform/windows/` sources and first-party native launcher
  scope. It traced the legacy SDK helper consumers, UI atlas branches,
  isolated DX11 output, reporter sharing, locale preference and embedded
  page lifecycle. The navigation URI and the message source are
  separate observations in the prior WebView2 host diagnosis.
  [Recorded host diagnosis](../../DOCS/protocol/premium-shop.md#published-v3-host-diagnosis-2026-10-26)
  [WebView2 message source contract](https://learn.microsoft.com/en-us/microsoft-edge/webview2/reference/win32/icorewebview2webmessagereceivedeventargs#get_source)
  No game, real patcher, WebView2 session, Wine execution or live network
  probe ran in this batch.
- **AUTOMATED TESTED.** Batch 28 passed 18,251 client packet dispatch
  checks and 163 shortcut checks. Three isolated observations reproduced
  the local transitions in CS-114 through CS-116. The runner linked the
  existing x86 tests and used source excerpts with stub scene and queue
  objects. Runner SHA-256
  `c31577d53dc7bd9f1c834e932c7a66287ad28b16a5240c2181bb65363aede5e0`.
  The Go wire suite and three focused game tests passed with Go 1.26.11.
  The game tests cover confirmed quiz admission retry, Drop List paging
  and token expiry. No game, real transport or database ran in this batch.
- **STATICALLY VERIFIED.** Batch 28 completed the `internal/wire/` scope
  and followed the packet checks through the related scene and server
  handlers. The game test and isolated client probe provide separate
  evidence for CS-115. The player-visible flow remains pending.
- **AUTOMATED TESTED.** Batch 29 passed 52 client settings checks, 587
  chat control checks, 66,495 chat policy checks and 42 field safety
  checks. The same x86 runner confirmed CS-117 using a local fixture.
  Runner SHA-256
  `7e486899aa766c4ac4013222455858b82f86d2177ff2d62ed7897d899ce5ff44`.
  The receipt and fixture are in the ignored audit build directory.
- **STATICALLY VERIFIED.** Batch 29 completed the shared application
  and top-level UI scopes. It traced the social scene, guild mark worker,
  settings loader, compiled ABI, legacy macro and demo selection.
  The macro remains dormant on the active Go protocol, consistent with
  the [prior inventory](../../DOCS/client/dead-code-map.md#findings-and-decisions-2026-10-03).
  Client startup, live guild mark retry and portal display are unverified.
- **AUTOMATED TESTED.** Batch 30 passed 4,850 existing core checks,
  four Go terrain tests and one Go Celestial progression test.
  Two observations in the isolated x86 runner confirmed CS-120 and CS-121.
  The runner uses current path and sight source excerpts. Its SHA-256 is
  `dc05f70a9a6ecfa00a6a89cfecbb722d5e21692a987acde92744a4a4e76c6b22`.
- **STATICALLY VERIFIED.** Batch 30 compared all 401 shared mortal EXP
  thresholds, the effective Celestial thresholds, and 30 ordinary mount
  stat rows. It checked the dimensions and allowed values of the 1,440
  ground mask cells. The packaged height and attribute map SHA-256 values
  are `032e5a1f6433f4ddc9559e6565c139782423a6a67a2875bd82e7d8fc5bd00740`
  and `3d56c0e1ea4ac286ef74d9a7ab764b02af77964d904f9a3d21ad0b83444465f4`.
  Receipts and probes are in the ignored audit build directory.
  No client gameplay, device or asset files were changed in this batch.
- **STATICALLY VERIFIED.** Batch 31 inspected every line of the resource
  header with a declaration parser and checked each of the 15 repeated
  values against named first-party callers. It traced the active aliases
  through scene setup and dispatch. It reviewed the remaining native draw
  pipeline and terrain texture cache, including ownership, argument
  checks, device failure propagation, shader packing and render states.
  No new GPU execution or gameplay evidence was collected.
- **AUTOMATED TESTED.** Batch 32 passed 187 existing login and asset checks.
  The isolated x86 runner reproduced CS-123 and CS-124 using the relevant
  production excerpts. Its SHA-256 is
  `59ba31812dea296e2d28964e47ad7f53a44b282a6edf4e45607a0e12090f8783`.
  A second x86 runner passed 104 config, language and locale checks. Its
  SHA-256 is `52ecc0835f8ebdb7e68d7a9bf916a5e87f12ce61513796424f67319e073ac381`.
  The local evidence directory contains both receipts and runner inputs.
- **STATICALLY VERIFIED.** The architecture project lists 89 unique
  compilation units. All 76 declared suites have exactly one registered
  call and a definition included in that project. The dispatch suite adds
  ten subordinate functions. The review added a second entry point to
  CS-017 and recorded the conditional authentication wait in CS-125.
  Login timing, channel selection and delayed crafting replies remain
  unverified in gameplay.
- **STATICALLY VERIFIED.** Batch 33 inspected the complete central field
  implementation and declarations. It followed open, submit and close
  transitions for prompts, scene and packet dispatch, frame updates,
  and the server contracts for skill crafting, transfer and allocation.
  CS-126 through CS-131 identify player-facing state differences. CM-053
  records dormant code and duplicate dispatch. No gameplay was performed.
- **AUTOMATED TESTED.** The isolated x86 runner passed 316 existing
  checks for chat dispatch, Hell Gate click routing, instance questions
  and summon scale. Its SHA-256 is
  `7bedc93f2087be80b09a53fb13f0b881bc6bea352c9dbe7a5d5f544cfd204432`.
  Three Go mastery tests and one Go Extraction test also passed.
  These tests do not exercise the reported in-game interaction sequences.
- **STATICALLY VERIFIED.** Batch 34 completed the remaining 33 project, filter, test and probe inputs. The XML source list contains 182 compilation units and 384 header entries with no duplicate or missing `Include` items after excluding item-definition nodes. The native build conditions exclude the legacy D3D9 implementation units only under `WydNativeDx11Terrain=true`; the compatibility target intentionally retains them. The full source coverage is now complete.
- **AUTOMATED TESTED.** `python -B -m unittest discover -s tmproject/TMProject748/tests -p 'test_mounted_combat_receipts.py' -v` passed 3 tests. These tests validate receipt identity, positive server and observer evidence, target matching, launch windows and duplicate stream rejection. No product source was changed.
- **STATICALLY VERIFIED.** The DX11 field-scene harness uses a native DX9 reference beside the native DX11 pipeline by design. The dye-stage device suite remains a DX9-only reference regression. These files are test dependencies, not runtime imports of the native candidate.
- **PENDING CLIENT-TESTED.** This audit did not launch the game, build a fresh candidate, induce a physical device loss, inspect a new PE import table or collect a new module list. Existing historical plan entries remain historical evidence and were not substituted for current execution.
- **PENDING RELEASE CHECK.** Correct CS-132 before accepting a clean `Build-Client.ps1 -NativeDx11 -NoDeploy` result. Correct CS-133 or run `D3D11FieldSceneTests.exe` as a separate required gate. The native candidate remains beta until those checks and current gameplay evidence are complete.
