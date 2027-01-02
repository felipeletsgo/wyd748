# Client performance and visuals plan

Status: items 1-5 were implemented on 2026-10-07. The cleanup traversal in
item 6 was corrected on 2026-11-01; effect accumulation still needs field data.
Measurements come from the instrumented client (`perf_trace`). Only weather
(item 5) touches the wire and gameplay. See [current state](../current-state.md)
for later build, owner acceptance and publication records.

The [November audit reconciliation](../../.agents/research/client748-audit-reconciliation-2026-11-26.md#item-by-item-record)
locates the retained clock gates for avatar and attack emitters, Mana Control,
SkinMesh, MeshRotate, SWSwing, Meteor Storm, SpChange and lava. It also records
the missing-file cache and the localized scope of the font texture correction.
Measure field emissions, allocation counts, guild-mark worker capacity and
frame cost in comparable scenes. The isolated selection trace had no lava.

## Product constraints

- WYD is played with about five clients side by side, all visible, each with a
  role (tank, damage, healer, leveling, farming). Performance has priority
  over graphics: every per-frame cost is paid five times.
- Approved for the plan (user, 2026-10-06): light profile at **15 FPS** for
  unfocused **and** minimized windows, field cache, anisotropic filtering,
  ambient light and sky colors (high priority), server weather.
- Rejected or deferred: OpenGL and native Linux client ports (rejected on
  2026-12-12 due to complexity; Windows native Direct3D 11 is the sole
  supported and distributed client — see
  [client platform decision](../architecture-map.md#client-platform-decision-2026-12-12)),
  instancing/batching of trees, grass by sectors, bloom, per-pixel lighting,
  larger default view distance. MSAA and HD tile textures stay optional and
  off by default.

## Local field loader

Use local coordinates from zero inclusive to 128 exclusive before converting to tile indices.
Clip vegetation stamps at field edges. Resolve surface type and height against the same attached field.
A crossed edge takes priority over prefetch. Switch only after attachment succeeds. Reevaluate diagonals on the next frame.
Keep remote actors off screen until their field and mask cell are available.
Seed their first height without smoothing from an unloaded position. Keep same-field creation on the existing surface.

Consume the complete 36-byte record for disabled mesh types 520 through 530.
Skip node creation. Keep cell traversal and the record order of other objects unchanged.

When both opposite edges are near, keep the attached field until the other edge is over four units closer.
This margin applies only to prefetch. A crossed edge still has priority.

Use the attached skin parts and instance scale to bound trees, butterflies and fish after sector selection.
Apply the same clip planes and fog as static scenery. Restore the bound when rebuilding the skin.
Update bike positions from server time before culling. Play the sound once when the visible bike becomes audible.

## Mesh materials

Keep each MSA texture row with its table through rendering and alpha selection.
Prefer the declared basename in the mesh folder's table, then the other table, then the mesh filename in the original table.
Keep Photoshop source names in the original table. Use the filename fallback for unmatched source art.
Strip slash or backslash prefixes within the 11-byte field. Only an unresolved exact NoTextur marker permits an untextured subset.
Preserve sky state, explicit first-texture overrides and the inventory Ankh effect at row 204.

## Measurement tool

`internal/platform/diagnostics/PerfTrace.{h,cpp}` is opt-in. Set
`WYD_PERF_LOG` to a CSV path before starting the client. The client replaces
`{pid}` with its process ID. Each window of at least one second records FPS, mean frame time, the
slowest frame, mean elapsed milliseconds per frame for FrameMove, render, Present and CleanUp,
effects created/destroyed, `.trn`/`.dat` load time, scene node counts
(total, deleted, effects, humans, items, ground objects), focus/minimized
state, working set and process CPU. Phase clocks include waits. Present duration
cannot isolate GPU execution. `cpu_pct` measures process CPU time across all
threads divided by elapsed window time, as a percentage of one logical core.
Each `.trn` and
`.dat` load also writes a `#load,<kind>,<file>,<ms>` line.
Set `WYD_PERF_FRAMES=1` with `WYD_PERF_LOG` to save individual frame intervals
to the companion `.frames.csv` file. Use its QPC timestamps to select the
same sampling interval for all processes.
The raw columns are `qpc_ms,frame_ms,cap_fps,budget_ms`. An interrupted wait contributes
only its elapsed time up to the previous cap budget. A hitch exceeds the
effective budget by more than 50 ms. Uncapped frames without a wait use zero.
The first completed frame establishes the CPU and phase baseline.
Read `#startup_ms` and `#startup_counters` separately. The latter uses the main
column order with phase totals and zero placeholders for unavailable rates.

Use the standard native DX11 executable for profiling. Current CSV files record
frame timing, process counters, I/O, and effect activity. The historical DX9
build used five additional draw and state columns.

```powershell
$env:WYD_PERF_LOG = "C:\temp\wyd-perf-{pid}.csv"
Start-Process .\WYD.exe -WorkingDirectory .\SOURCE\CLIENT\client748
```

## IO and emitter measurements (2026-11-02)

Classification: `MODERNIZACAO_COMPATIVEL`. Trace channel requests, asset open
attempts, repeated failures, arrow trails, avatar dust, and lava allocations.
The CSV adds interval totals and maximum channel duration. Detail lines use
`#channel` and `#missing`; failed paths use a bounded 4,096-entry diagnostic set.
This diagnostic set remains separate from the new negative asset cache.

The initial `ClientIoProbe` executed the synchronous WinINet helper,
against an isolated loopback server. It also repeats 10,000 `fopen` calls for
the absent `mesh/newmt.msh`. The probe does not launch the game or exercise D3D.

The [current build gate](../build-and-integration.md#client) runs the maintained
loopback I/O test in Debug and Release. It checks results and buffer bounds.
The probe retains its separate timing mode for manual measurements.

| Isolated response delay | Request wall time | 10,000 missing opens |
| --- | --- | --- |
| 0 ms | 19.998 ms | 127.611 ms |
| 200 ms | 221.585 ms | 112.338 ms |
| 4,000 ms | 4,018.632 ms | 206.356 ms |

The 1,500 ms WinINet options are not a total request deadline. The delayed
response succeeded after four seconds. This table records the earlier baseline.
Missing-open timings exclude mesh parsing, texture decoding, and D3D work;
they do not establish the retry frequency in a real session.

The later correction uses two process-owned workers and a 32-URL cache.
Pending requests are deduplicated; cached responses expire after five seconds.
Workers own copied strings and never borrow scenes or controls. Selection and
field scenes poll a revision and preserve selection when applying fresh rows.
Shutdown does not wait for a blocked WinINet request. A failed completion clears
the old response; the existing parser displays unavailable status.

The updated probe used the production cache and a four-second loopback response:

| Measurement | Result |
| --- | --- |
| Worker request completion | 4,059.005 ms |
| 10,000 UI-side cache reads, total | 2.858 ms |
| Maximum single cache read | 0.037 ms |
| Completions for those pending reads | 1 |
| Missing path: 10,000 loader attempts | 1 actual open |
| File created after cache expiry | Recovered |

The asset cache stores only confirmed file/path absence, up to 1,024 normalized
paths for five seconds. Successful loads, decode errors, permissions and device
failures do not enter this cache. Texture, mesh, animation and sound loaders use
the policy; existing fallbacks remain available.

Per-emitter elapsed-time clocks now drive arrow trails, human dust and selected
attack emitters, rotating and skin-mesh effects, sword trails, transformation,
meteor, horse-leg and lava effects. The policy uses 30 Hz with one initial tick
and at most three catch-up ticks. Hidden/inactive clocks reset; long stalls do
not create unbounded bursts. Lifetime tests remain outside emission gates.
Thirty Hz is a compatible cosmetic policy, not a TMSRVIN/Core.dll timing claim.
Existing probability thresholds, particle parameters and lifetimes remain.

The owner authorized local client execution and will perform visual tests.
An isolated selection-screen launch does not establish field FPS measurements.
The new emitter cadence still needs matched sessions at 30, 60, and 144 FPS.
Keep actors, scene, visible tiles, and test duration constant.
Compare `arrow_trail`, `avatar_dust`, and `lava` per second with frame times
and live effect counts. These counters count allocation attempts, not GPU cost.
Other emitter families need separate hooks before a complete coverage claim.
Clock tests at 15/30/60/144/500 FPS produce the same emission count for equal
elapsed time; they do not measure visual density, audio repetition or GPU cost.

Baseline receipt: `build/client-pending-corrections-20261102/REPORT.md` and
`io-measurements.json`. Correction receipt:
`build/client-native-corrections-20261102/REPORT.md`. Gameplay and multi-client
FPS measurements remain pending. Isolated timings are machine-specific.

## Baseline (2026-10-06)

Scene: server-selection demo (Armia `Field1616`, 4,027 scene nodes, 3,942
ground objects), Release build, 16 logical cores, VSync 60 Hz, sound off.

| Case | FPS | FrameMove | Render elapsed | Present | Draws / SetTexture / SetRenderState per frame | CPU (one core) |
| --- | --- | --- | --- | --- | --- | --- |
| 1 client, focused | 60 | 0.31 ms | 1.9 ms | 14.4 ms | 675 / 1,258 / 2,844 | 27% |
| 5 clients, focused | 60 | 0.30 ms | 2.2 ms | 14.1 ms | 673 / 1,253 / 2,828 | 29% |
| 5 clients, unfocused (each) | 60 | 0.30 ms | 2.2–2.4 ms | 14.0 ms | same | 31–33% |
| 5 clients, minimized | 21.5 | 0.40 ms | 3.3 ms | 42.8 ms | same | 11% |

Findings:

1. Unfocused windows cost exactly as much as the focused one: about 1.5 cores
   for five clients in a light scene. The CPU per instance (about 5 ms per
   frame) includes work on all threads. The measurements cannot attribute
   the difference to driver activity inside Present.
2. A minimized window still renders the whole scene (673 draws). Only the
   desktop compositor slows it to about 21 FPS.
3. Field loading: `.trn` reads take about 0.3 ms each; building the objects of
   a `Field*.dat` takes about 60 ms each (two loads, 120–139 ms). A border
   crossing therefore stalls about four frames on every crossing.
4. Render state calls are already filtered for repeats (`RenderDevice`
   caches render states, texture stage states and textures), so a "remove
   redundant states" pass has little left to gain.
5. `EffectFrameMove` only counts effects and runs only while
   `m_bShowEffects` is set, which `RenderDevice::Unlock` clears every frame;
   it is not a per-frame cost.

Not yet measured (needs a logged-in session; use the tool above): field play
with players and monsters, wars/events, and a two-hour session to check that
node and effect counts return to normal after combat.

## Implementation

Client options live in `SOURCE/CLIENT/client748/ClientSettings.txt`
(`internal/core/ClientSettings.h`), outside the native `config.txt`, whose
strict schema stays compatible with the 7.48 launcher. Missing keys use
`FocusedFps=0`, `IdleFps=15`, `IdleHideAmbient=1`, `UIScale=Auto`,
`Anisotropy=4`, `WeatherArea=12` and `FieldCache=4`.

Patch 48205 adds a startup step (`MODERNIZACAO_COMPATIVEL`). The launcher
installs [the settings template](launcher.md#client-settings-template).
The client copies it only when the personal file is absent. This template
sets `Anisotropy=8` and `WeatherArea=16`. If the copy fails and the personal
file is absent, the client reads the template directly. Older installations
without either file use the built-in defaults.

The settings loader reads complete lines. It ignores records longer than
159 bytes and continues at the next line.

### 1. Multi-client light profile - implemented

- `NewApp::Run` caps a window that is unfocused or minimized (`IsIdleWindow`)
  at `IdleFps`; a focused window uses `FocusedFps` (0 = VSync only). The wait
  is `MsgWaitForMultipleObjects`, so input, network and focus messages are
  handled at once and the full profile returns on the next frame;
  `timeBeginPeriod(1)` keeps the period accurate. Logic still follows server
  time.
- While idle, butterflies, fish and rain/snow particles are not drawn
  (`IdleHidesAmbient`).
- Measured with five clients, one focused: unfocused clients fell from about
  31% to about 6% of a core each (15 FPS, 580 draws instead of 673); the
  minimized one runs at 15 FPS with 7%. The five clients together went from
  about 1.55 to 0.52 cores.

### 2. Field loading - implemented

- Corner reload loop (`MODERNIZACAO_COMPATIVEL`): the scene keeps two fields,
  and near a field corner `TMScene::FrameMove` asked for the horizontal and
  the vertical neighbor every frame. Each request replaced the other, so the
  client rebuilt two fields (about 60 ms each) on every frame while the player
  stayed there. `GroundNeighborPolicy.h` now keeps the attached neighbor until
  the player is 4 tiles closer to the other border, and attaches only the
  nearer one when both are missing.
- Field cache: `TMScene::ReleaseFieldSlot` moves a replaced field (ground and
  objects, detached from the scene tree with `TreeNode::Unlink`) into an LRU
  of `FieldCache` entries (`FieldCachePolicy.h`); `GroundNewAttach` and the
  warp path reuse a cached field instead of reading and rebuilding it, and
  restore the `RenderDevice::m_bDungeon` value that `LoadTileMap` sets.
  Floating objects keep their billboards while cached. Release detaches them
  from the scene effect list. Neighbor and warp restores attach them to the
  same list in load order. The scene destructor frees the cache.
  `TreeNode::SetNextNode` now updates the
  old next sibling's back link and `SetPrevNode` accepts a first child.
- Cold object builds measured 43-84 ms (`#load` lines). Revisit timings and
  the working-set cost per cached field are still to be measured in play.

### 3. Lighting and sky colors - implemented

`Env/Lighting.txt` (`LightingProfile.h`) holds the open-field sun color per
sky state (day, rain, sunset, night), the fill light, the world ambient
(`D3DRS_AMBIENT`, previously a fixed `0x33FFFFFF`) and the sky/fog colors.
From client revision 16, the sun colors equal the native table at `0x5BE038`
(`LightingProfileTests`). The `HorizonDay`, `HorizonRain`, `HorizonSunset` and
`HorizonNight` keys set the field fog color. The login scene keeps the sky
colors. Dungeon presets
and per-map fog distances stay in `TMSky`.

### 4. Anisotropic filtering - implemented

World render state block 1 uses `D3DTEXF_ANISOTROPIC` on stages 0 and 1 with
`MAXANISOTROPY` = `Anisotropy`, clamped to the device caps; UI blocks keep
linear filtering.

### 5. Server weather - implemented (`EXTENSAO_COORDENADA` for the scheduler)

- Client: `WeatherPacket.h` validates `0x18B` (16 bytes, values 0-3) and the
  login weather; cast preview, skill panel and tooltip share
  `SkillDamageWeather` (the tooltip previously passed heavy snow unchanged).
- Server: `internal/game/weather.go` schedules the weather (starts clear,
  10-25 minute periods, weights clear 60 / rain 25 / snow 10 / heavy snow 5)
  with its own RNG, sends it in `0x114` and `0x18B`, and applies the native
  damage modifiers in `baseSkillDamage` (rain: fire -10%, thunder +30%; snow:
  ice +20%) at the caster's position.
- A BerielGuard aura still clears the weather on the client display only; the
  server keeps applying the world weather near it.

#### Client weather lifecycle correction - 2026-10-12 (`MODERNIZACAO_COMPATIVEL`)

The field initializer previously attached rain and both snow layers with their
inherited visibility enabled. `SetWeather` handled only rain/snow/heavy snow,
so clear weather left the previous particles enabled. This permits simultaneous
rain and snow at bootstrap; it is a code-confirmed defect, not a visual test.

- `WeatherPresentation.h` resolves one local state from the last server value,
  player region, dungeon and aura. Bootstrap, packets, field ticks and terrain
  warps consume the same selector. Rain excludes both snow layers; heavy snow
  intentionally uses both snow layers. Clear disables all layers outside the
  permanent snow region. Indoor suppression never overwrites server weather.
- The native 7.48 roots are dispatch `FUN_00492e7d`, receiver `FUN_0048569a`,
  selection `FUN_004819d5` and sky setter `FUN_00549bbf`, from the existing
  Ghidra corpus (native SHA-256
  `8aa2f918844bce3afe21f1204f69757a443e32eb2f2f616936b1d9bfe215f593`).
  The regional exclusion (fields 29/30,22), snow region (27-30,21-24),
  snow-to-rain conversion in dungeon states 3/4, and layered heavy snow are
  preserved. The native selector also lacks a clear branch: explicitly
  deactivating clear weather is a lifecycle correction, not a parity claim.
- Rain owns sound 101; only the base snow layer owns sound 113. Deactivation,
  visual/idle suppression and destruction stop the owned sound. The heavy
  layer cannot stop or restart the base layer's loop.
- Activation resets particle clocks; first updates have zero elapsed time,
  unsigned timer wrap is supported, and pauses are bounded to 100 ms per tick.
  Sky blends use the existing 10/11 transitions without restarting every tick
  or replacing unrelated clear day/night states.
- Packet sizes/opcodes, assets, density settings, the server scheduler and
  authoritative damage modifiers are unchanged.

AUTOMATED TESTED: `WeatherParticlesTests` covers all 16 state transitions,
bootstrap, partial initialization, activation/repetition, clock wrap/pauses,
sound ownership and regional/dungeon/aura combinations. `FieldViewContractTests`
checks that actual scene and particle code consumes those policies. These are
policy execution and source-wiring checks, not a rendered/audio integration test.
CLIENT-TESTED remains pending for login during clear weather, rain-to-snow and
clear transitions, snow-region crossings, dungeon/aura entry/exit, sound changes,
idle recovery and logout. The candidate is built with `Build-Client.ps1 -NoDeploy`;
the local runtime was not installed. The validated executable was subsequently
published in [launcher patch 10004](launcher-history.md#published-patch-10004-2026-10-12),
with public feed and download hashes verified. Launcher extraction and gameplay
remain pending human validation.
See [native outdoor weather](#native-outdoor-weather) for the later DX9 and
native DX11 comparison of clear weather, rain, and snow in the field.
Validation receipt: the Release integrated build passed with 1,200,822
architecture checks, 231 socket checks and 56 launcher checks. Existing Winsock
C4996 deprecation warnings remain; there were no build errors. Repository layout,
local documentation links and `git diff --check` passed. No Go gate was run:
this batch changes only client presentation and documentation.

### 6. Accumulation check - pending field data

The parent-restart cleanup defect was corrected under C-14 on 2026-11-01.
The isolated alternating-leaf fixture reduced visits from 2,102,272 to 4,096,
with identical survivors and order. Destructor side effects retain a
conservative rescan; this is not a universal linear-complexity or game-FPS claim.
Evidence: `build/tmproject748-improvements-20261101/REPORT.md`.

Use field counters to check the remaining lifetime-zero effects after
`DisconnectEffectFromMob` clears their owner. Measure emission counts,
lifetimes and frame times at 30/60/144 FPS to validate the corrected C-22
emitters and identify any remaining family. Do not treat completed cleanup as pending work.

### 7. Interface scale, native anchors and weather area - implemented 2026-10-07

- `UIScale=Auto` scales the whole 7.48 layout uniformly with the resolution
  (see `field-ui-scale-and-anchors.md`); the message box and message panel
  keep the native geometry from `FUN_00493e70`. A non-native fixed X of 210
  that pushed the message panel to the right on the server screen was
  removed.
- Every anchor of the field initializer `FUN_00435b13` is ported, including
  the PK / Auto Running / Run Mode labels, the affect description, the
  HP/MP bar adjustment, the HUD button hints and the input marker. Floating
  combat text, labels, counters, 3D meshes in controls and the minimap now
  follow the interface scale.
- Tools: `tools/client-assets/Capture-ClientScreens.ps1` captures the client
  at chosen resolutions with simulated clicks. Use PowerShell 7.4 or later.
  The script enables `WYD748_LAYOUT_PROBE=1` for the launched client.
  It reads new layout records for that process in `client-debug.log`.
  It rejects missing records and viewport changes before sending input.
  Run `tools/client-assets/Test-ClientCaptureLayout.ps1` for offline checks.
- Rain and snow: the classic effects kept 50 drops and 200 flakes in a 12x12
  area around the player, leaving the screen sides dry. `WeatherArea=12`
  (half size; 6 = classic) widens the area and scales the count to keep the
  density (200 drops, 800 flakes per layer); splashes keep the classic area.
  All particles of an effect now go out in one `DrawPrimitiveUP` instead of
  one call per particle (`WeatherParticles.h`), and attribute lookups stay
  inside the map.

### 8. Terrain pass work reduction (2026-11-21)

`MODERNIZACAO_COMPATIVEL`. The overnight run mostly measured the 15 FPS
background mode. Use it for stability evidence. Measure foreground frame
time separately.

- Superseded on 2027-01-02: the terrain has no LOD steps.
  [Effect distances](port-748.md#effect-distances-2027-01-02)
- Reuse terrain LOD steps per axis and the quake amplitude per pass. Keep
  tile order, visibility, texture cache refreshes, and lava updates.
- Bind the terrain vertex layout once per standard pass. Retry failed
  binds and keep per-tile binds in special dungeon and legacy passes.
- AUTOMATED TESTED: 16,448 camera/tile pairs preserve LOD steps. In 11,520
  isolated cases, both versions produced the same tile, texture, effect-call,
  and draw traces. The offscreen Direct3D9 fixture matched all 2,304 pixels
  per case with visible and culled tiles. Its layout binds fell from 12 to 1.
  Release passed with 3,203,135 architecture checks, 295 socket checks,
  and 148 crash capture checks.
- CLIENT-TESTED pending. Compare foreground frame times during camera turns
  and traversal at terrain borders, in dungeons, and near water or lava.
  Keep texture lookup order until traversal data can rule out reload stalls.

### 9. Combat glyph and terrain UV work reduction (2026-11-21)

`MODERNIZACAO_COMPATIVEL`. Read combat text from its existing buffer. Submit
consecutive glyphs with the same texture together within each combat label.
Keep glyph order, geometry, color, and blend state. Each target keeps its label.

Prepare standard terrain UVs after the visibility test. Keep texture requests
in tile order to warm the cache. Special dungeon tiles keep their effect path.

- AUTOMATED TESTED. Compare both C++ render paths in 648 offscreen Direct3D9
  cases with ten separate combat labels. Pixels, triangle counts, and final
  blend states matched. Ten five-digit labels on one texture used 10 draws
  instead of 50. Cases cover critical hits, healing, `MISS`, scale changes,
  mixed textures, and unavailable textures.
- AUTOMATED TESTED. In 11,520 isolated terrain cases, visible vertices and
  texture and effect calls matched. Standard UV corner updates fell from
  5,058,980 to 1,004,864 in that fixture.
- CLIENT-TESTED pending for a foreground A/B run in combat and during map
  crossings. The isolated counts measure submitted work and trace equality.

### 10. External client comparison — 2026-12-01

Eternal patch 7817 exposes a local switch that avoids creating some skill effects.
WYD-Go already exposes `effects`. Measure any remaining optional allocations in
that mode before adding a new setting. Use identical combat replays with one and
five clients. Record p95 and p99 frame times, phase times, and effect counts.
Check essential effects with the reduced mode enabled. See the
[Eternal comparison evidence](../../.agents/research/client748-eternal-patch-7817-comparison.md).

## Direct3D 11 migration

The milestones below preserve the migration and comparison history. Use
the [native build and package verification](#native-build-and-package-verification)
for current gates.

Classification: `MODERNIZACAO_COMPATIVEL`. Keep the Windows Win32 client,
7.48 wire format, asset formats, UI behavior and EN/PT. Use the
[C-11 Direct3D 9 candidate](../../.agents/research/client748-audit-reconciliation-2026-11-26.md#c-11-candidate)
as the graphics reference. Retain its measured mipmap differences in the
comparison record. Build the Direct3D 11 candidate under `build/temporary/client-build/`.

1. Create a Direct3D 11 device and an offscreen color and depth target.
   Use feature level 11_0 initially and WARP for a deterministic test lane.
   Compare the first textured draws against a Direct3D 9 reference.
2. Separate image decode from GPU upload. Reuse the 7.48 texture wrappers,
   DirectXTex decode, mesh formats and animation data. Verify formats,
   color keys, alpha, stored mips, generated mips and failure cleanup.
3. Port a field slice with existing terrain, one animated character, the HUD
   and one effect. Use HLSL, explicit input layouts, and blend, depth,
   rasterizer and sampler state objects. Compare geometry, animation pose,
   UI placement, transparency, and draw order with the same inputs.
4. Port the remaining mesh, UI, text, water, fog, shadow, weather, dye and
   refinement paths. Move the game's device lifecycle to DXGI. Cover resize,
   minimize and restore, display changes, screenshot readback and device loss.
5. Build through the client solution with `-NoDeploy`. Verify the candidate's
   DXGI and D3D11 path and remove any remaining D3D9 rendering dependency
   from that target. Compare gameplay captures in EN/PT after authorization.
   Use `PerfTrace` for matching frame time and memory tests with one and five
   clients. Keep field acceptance pending until those comparisons pass.

### Completion rules for each render path

- Declare the pass blend, depth, sampler, and other required states in DX11.
  Reuse renderer state objects and preserve compositing order. Remove legacy
  state reads once their consumers use explicit pass states.
- Identify the owner of each changed GPU resource and its release and
  recreation path. Keep the CPU data needed to restore resources in use.
- Reuse valid evidence. Test representative assets for each changed path
  and material variant. Use manual QA for gaps that require the playable
  client. Reuse the [Magic Arrow result](#native-magic-arrow-isolation).
- Keep the DX9 reference build separate. Remove unused adapters and state
  writes from the native build after their last consumer moves. Preserve
  shared CPU loaders, asset IDs, layouts, and projection math.

### Offscreen validation (2026-11-26)

- **STATICALLY VERIFIED**. The isolated Win32 test imports `d3d11.dll`.
  SHA-256 `5f82a73a6d43564b28b088a3a3abb4c91d4c8a878e456e38fd9bab923567cb3f`.
- **AUTOMATED TESTED**. Feature level `11_0` ran on WARP and Intel Iris Xe.
  Two shipped armor models matched their C-11 silhouette and alpha. Mean
  absolute RGB error per visible channel was at most `0.30` on WARP and
  `0.031` on Iris Xe, on a 0–255 scale.
- Both backends share the CPU texture decoder and mip preparation.
  The test uploaded 3,387 wrapped textures in 20,322 Iris Xe cases.
  It covered color keys, alpha blending, depth, stored and generated mip
  counts, and rejection of incomplete textures and invalid indices.
- The same 20,322 Direct3D 9 cases matched before and after the extraction.
  `Build-Client.ps1 -NoDeploy` and the Direct3D 9 device fixture also passed.
  Keep the test receipts under `build/temporary/client-build/dx11/`.
- The historical armor test used the C-11 `candidate/model-frames.bin` capture.
  See the [current client build](../build-and-integration.md#client) for
  the native renderer and field gates.
- Native game-device acceptance is pending. See the integrated field test for step 3.

### Integrated field comparison (2026-11-26)

- **STATICALLY VERIFIED**. The offscreen A/B executable imports
  `Direct3DCreate9` and `D3D11CreateDevice`. The game target still imports
  Direct3D 9. The A/B executable SHA-256 is
  `13a34676532b4fcc95195c99361b757e72c260eaff5d008e9e52336b2a8fcff2`.
- **AUTOMATED TESTED**. Compare 16 frames at 800×600 with the same 7.48
  inputs. Use `Field0101.trn` with two texture stages, six skinned parts
  from `ch01.bon` and `ch010126.ani`, the field HP/MP layout, a shadow,
  and two depth-tested fire billboards. The DX9 side uses the shipped
  skinning bytecode, fixed-function texture stages, and client `Sprite9`.
  The DX11 side uses HLSL skinning and explicit blend, depth and sampler states.
- Each layer passed its visible-coverage and RGB checks. The maximum
  mean RGB error per active channel across all layers was `0.00157` on
  Intel Iris Xe and `0.405` on WARP, on a 0–255 scale. No layer had
  significant missing coverage. The largest share of active pixels with
  an error over eight was `0.011%`, on the WARP character.
- The static armor and texture regression passed again. It included
  20,322 texture uploads on hardware. `Build-Client.ps1 -NoDeploy` passed
  for the existing DX9 game target.
- Native game-device acceptance is pending. The A/B test uses one fixed camera, one
  actor, selected HUD controls and effects, and base texture levels.
  Steps 4 and 5 cover the game device, gameplay captures, language layouts,
  distant mipmaps, additional visual paths, and performance acceptance.

### Native DXGI window and HUD sprites (2026-11-26)

- **STATICALLY VERIFIED**. `WindowDevice11` owns the native device and its
  two-buffer windowed swap chain. Bind the back buffer each frame and release
  size-dependent targets before resizing. See the [DXGI flip model](https://learn.microsoft.com/en-us/windows/win32/direct3ddxgi/for-best-performance--use-dxgi-flip-model).
  The live DX9 sprite path and the DX11 fixture share the atlas coordinate,
  scale, pivot, and rotation calculation. The native path submits the quads
  through a reusable dynamic vertex buffer.
- **AUTOMATED TESTED**. Present the same 16-frame scene on Intel Iris Xe and
  WARP. Minimize and restore the window, close and reopen the device on the
  same window, and resize to 641×481 with field resources resident. Return
  to 800×600 and continue the same scene. Check BGRA readback after resizing.
- All 96 per-layer comparisons on each adapter match the offscreen metrics.
  The rotated HUD sprite covers 22,256 active pixels on both renderers.
  Its mean RGB error is `0` on Iris Xe and `0.00460` on WARP.
- `D3D11RenderTests` passed on both adapters. `DyeTextureStagesDeviceTests`
  confirmed the DX9 scaled and rotated sprite and graphics state restoration.
  The stock DX9 target and mandatory client checks passed with `-NoDeploy`.
- Build [D3D11FieldSceneTests.vcxproj](../../SOURCE/CLIENT/TMProject748/tests/D3D11FieldSceneTests.vcxproj)
  as Release Win32. Run `build/temporary/client-build/dx11/Release/D3D11FieldSceneTests.exe`
  with the `SOURCE/CLIENT/client748` path, an output folder, and `hardware` or `warp`.
  The window and sprite test executable SHA-256 was
  `c3b905138a2e05006f175c63f0db4bd0ce598506ba9a6874184b3adb2e0e7e4c`.
  Keep the logs, image pairs, and metrics in `build/temporary/client-build/dx11/window-*/`.
- The native window runs the comparison scene. Connecting the game frame loop,
  handling actual device loss, and accepting full EN/PT gameplay remain pending.

### Native combat quads and text masks (2026-11-26)

- **STATICALLY VERIFIED**. The live DX9 paths and the native pipeline share
  screen geometry for solid bars, text, and combat glyphs. The native path
  uses a dedicated pixel shader. It selects vertex color for solid quads,
  preserves legacy pixel centers, and submits ordered glyph batches.
- The native font mask expands the same four-bit opacity used in DX9 into
  BGRA. It reuses the texture when its size matches and clears unused rows.
  It retains the Windows-1252 GDI text path for the comparison.
- **AUTOMATED TESTED**. Draw blue `+200` from the shipped glyph atlas. Draw
  red and blue HP/MP strips immediately after it. Assert their exact color
  in the overlap and compare the active coverage. Draw EN and accented PT
  labels from the same GDI bitmap. Check rejected uploads and glyph counts.
- Iris Xe reports zero mean RGB error for all three layers. WARP reports
  `0.15011` for combat glyphs, `0.11712` for bars, and `0` for text on a
  0–255 scale. Both retain the prior 96 field metrics and pass the armor
  and depth regression. The stock DX9 client and its build gates pass
  with `Build-Client.ps1 -NoDeploy`.
- Keep `combat-overlay-metrics.csv`, the image pair, and logs in
  `build/temporary/client-build/dx11/overlay-*/`. The field and overlay test executable
  SHA-256 is `4ee34e180003668e630d509a737fb3b03e85119b9aa891978b6e500231a623be`.
- The native draw paths run through the comparison window. Full text, bars,
  and combat acceptance in the playable DX11 client remain pending.

### Native terrain in the client frame (2026-11-26)

- **STATICALLY VERIFIED**. The historical Release x86 build used
  `WydNativeDx11Terrain=true`. The solution wrote `WYD-DX11-Terrain.exe`
  to `build/temporary/client-build/dx11/terrain-live/Release/`. Its SHA-256 is
  `00560256049fe00923a5e6f879b898117032145c2447f46dca74c362f017c85b`.
  The native terrain candidate imports `d3d11.dll` and `d3d9.dll`.
  The stock executable imports `d3d9.dll` only for graphics device creation.
- The windowed field frame provides its visible terrain tiles to an owned
  DXGI window. Both paths use the same vertices, texture coordinates, culling,
  camera matrices, and wrapped texture reader. The native path uses an indexed
  buffer and groups adjacent tiles with the same two textures. The main game
  window continues to present in DX9 for comparison.
- **AUTOMATED TESTED**. The field comparison uses the same native terrain
  batch as the candidate. It rejects oversized batches and missing textures.
  All 96 scene metrics per adapter match the previous comparison. The
  maximum terrain mean RGB error was `0` on Iris Xe and `0.309` on WARP.
  The stock `Build-Client.ps1 -NoDeploy` and its gates passed. The comparison
  executable SHA-256 is
  `f71baa9c575306a3d144bd45c9728f4e1912900898e0d3344652eea3e17940e6`.
- **CLIENT-TESTED**. The PT field probe logged in through the isolated loopback
  server, selected a character, and entered the field at (2087, 2101). The
  native window visibly presented terrain. The first successful presentation
  logged 273 tiles at 1024×768. The game window displayed the PT equipment UI.
  The probe loaded system `d3d11.dll`, `dxgi.dll`, and `d3d9.dll`.
  Its SHA-256 is
  `90edd9f1c40808777fecc79edb09f27ce983bec0df072693704aa670a8bdad0f`.
  Keep the client log and module inventory under `build/temporary/client-build/dx11/terrain-live/`.
- This build used base texture levels. See the terrain material record for the
  updated candidate and its remaining terrain work.

### Terrain mipmaps, fog, and fixed lighting (2026-11-26)

- **STATICALLY VERIFIED**. The DX9 and native terrain uploads share the one-
  or four-level mip setting and texture preparation. The native front layer
  uses trilinear filtering. The overlay samples only level zero. Both stages
  use the active world anisotropy setting.
- The native pass uses camera depth for the active linear fog range. It uses
  the transformed ground normals, vertex color, two directional lights, and
  the terrain material's ambient and emissive terms. It clears to the active
  scene color. See [DX9 fog parameters](https://learn.microsoft.com/en-us/windows/win32/direct3d9/fog-parameters).
- **AUTOMATED TESTED**. The same terrain surface crosses the near and far fog
  boundaries. It uses shipped textures and nonuniform world scaling. Compare
  base-level sampling, front mipmaps, fog, and directional and ambient lighting.
  The maximum mean RGB errors were `0.022` on Iris Xe and `0.269` on WARP.
  The combined lighting, fog, and mipmap frame measured `0.009` and `0.096`
  on a 0–255 scale. Coverage matched for all four cases. The test also verifies
  the overlay mip clamp and anisotropy configuration.
- All 96 prior scene metrics per adapter stayed unchanged. The offscreen armor,
  blending, and depth checks passed on both adapters. The stock client passed
  `Build-Client.ps1 -NoDeploy`. Keep screenshots and measurements in
  `build/temporary/client-build/dx11/terrain-material-*/terrain-material/`.
- **CLIENT-TESTED**. The EN loopback probe entered the field. Its first native
  presentation logged 323 tiles at 1024×768. The process loaded the system
  `d3d11.dll`, `dxgi.dll`, and `d3d9.dll`. Keep `material-clientlogs-en.log`
  and `material-modules-en.csv` under `build/temporary/client-build/dx11/terrain-live/`.

| Executable | SHA-256 |
| --- | --- |
| Native terrain candidate | `1635bb64e976b8971a9f0bea347589e2326f8ab2494184bc78ef39183d201c36` |
| DX9 stock reference | `bc1fe485312a8db9a8b6d7e4ff163f23c15b28e5e5139ee4251663a36c319a79` |
| Field comparison | `dc3004958808e54a4c7dc11c308b2c6625adafff6f054e4062b3f0aa930bde9e` |
| EN loopback probe | `93a577f692f61d709560fca4ac9a5cb293e1c3ea50a05890f3951530179e58a5` |

- See the main-window candidate below for dungeon terrain and presentation.

### Main-window DXGI candidate (2026-11-26)

- **STATICALLY VERIFIED**. The Release x86 solution target
  `WydNativeDx11Terrain=true` presents through DXGI on the main HWND.
  It removes the separate terrain window. The legacy device targets a hidden
  HWND and does not present. Terrain, GDI font masks, and solid screen
  rectangles submit through D3D11. The candidate excludes the replaced DX9
  draws, font upload, and screenshot readback. Print Screen queues a read of
  the native frame before present and uses the existing numbered JPEG writer.
- **AUTOMATED TESTED**. The field comparison passed on Intel Iris Xe and WARP.
  Its EN/PT font samples show zero mean RGB error. The test rejects a font mask
  from a closed device and uploads it again after reopening the same window.
  The dungeon fixture covers shipped textures, scrolling UVs, inherited lava
  overlay, blend, and culling. The largest mean RGB error was `0` on Iris Xe
  and `0.425` on WARP, on a 0–255 scale. The DX9 build and gates passed with
  `Build-Client.ps1 -NoDeploy`.
- **CLIENT-TESTED**. The candidate opened the server-selection scene at
  1024×768 and reported 260 terrain tiles presented on the main window. Print
  Screen wrote a 1024×768 JPEG with terrain and EN captions. The screen still
  lacks textured controls and legacy scene objects. The process loaded system
  `d3d11.dll`, `dxgi.dll`, and `d3d9.dll`. Keep the JPEG, client log, and
  module inventory under `build/temporary/client-build/dx11/terrain-live/`.
- Keep the remaining textured UI, meshes, local point lights, effects, combat
  numbers, display-mode and device-loss acceptance, and native gameplay and
  performance comparisons pending. The candidate remains in development.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `2d750bcfbbfa4e61c062c3b7ce067cfcfb6d59310f6f3ba5d1d234e5fbfbe73d` |
| Field comparison | `1024b3243d6e866593cc5485bd9dbff8b4509b90922d0a8503d4d2ce4e0798fb` |
| DX9 stock reference | `3d443a4355bc5264e5c88ed19249f0a228cb8d9395f21796697f822a345f349d` |

### Native interface textures and minimap (2026-11-26)

- **STATICALLY VERIFIED**. The native target draws UI sprites, tiled and
  clipped controls, guild emblems, and damage glyphs with D3D11 textures.
  The minimap keeps the existing tile lookup and sampling at 256 and 512
  pixels. It rebuilds the atlas when the tile set, size, or device changes.
  The native target excludes `Sprite9` and the DX9 UI atlas loader and copy.
- **AUTOMATED TESTED**. `Build-Client.ps1 -NativeDx11 -NoDeploy` passed
  the client gates and built the separate candidate. The incremental DX9
  reference build passed. The field comparison passed on Intel Iris Xe
  and WARP. A shipped minimap tile matched the DX9 pixel copy at both sizes.
  The combat overlay fixture passed on both adapters.
- **CLIENT-TESTED**. The isolated 1024×768 EN server-selection scene displayed
  textured panels, buttons, and rating badges through the main DXGI window.
  Print Screen captured the frame. Keep the JPEG, log, and module inventory
  with the candidate under `build/temporary/client-build/dx11/terrain-live/`.
- Keep PT and in-field UI acceptance, 3D inventory, meshes, world and combat
  effects, device recovery, and performance acceptance pending. The live
  candidate still loads system D3D9 for unported paths and remains in beta.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `012cc7914b5a97d8f6207948966887cc44a973663eabd3c9045de3aad977f97b` |
| Field comparison | `606155b4ca99f388fd315b74839590df7f8397733c5a61d843b7ebbcbb1f8b64` |
| DX9 stock reference | `cd22b43e6d0134bc4b65b1d2fb38f9a50c09dd7400aad56ef1440cad9cb70e62` |

### Native static scene meshes (2026-11-26)

- **STATICALLY VERIFIED**. The candidate's standard `TMObject` draw uses
  the MSA reader and submits indexed material ranges through D3D11.
  It keeps view-dependent fade, cutout alpha, fog, mip settings, and the
  reflection path. Visibility checks use mesh data without creating DX9
  buffers. The candidate allocates legacy buffers only for unported
  consumers that request them.
- **AUTOMATED TESTED**. Client gates and the native `-NoDeploy` build passed.
  The incremental DX9 reference built. Intel Iris Xe and WARP passed the
  indexed-range, cull and alpha tests and the field comparison.
- **CLIENT-TESTED**. The isolated EN server-selection frame at 1024×768
  presented 260 terrain tiles and 40 static meshes. The capture shows the
  castle towers and walls behind the controls. Keep the JPEG and log in
  `build/temporary/client-build/dx11/terrain-live/`.
- Animated house parts, water, sky, skin meshes, inventory models, and
  effects need native routes. The static-asset check did not cover field
  fade or reflection parity. The candidate remains in beta.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `41ac3767f428bea1390e7e7042dc9f452a26c4a8b9aafe40d304ef435a61846c` |
| Render checks | `e3f6df37d887c67270f37ad07dacb1405e11cba4b6780b52ed3cd8bc6fb9aaec` |
| Field comparison | `551503fc6eed9bbfec09c8aa4339dc47b9ab2ddb8fc936a60f6405c2597faac3` |
| DX9 stock reference | `3aad3960611083358ee2131ac94c159c6a344e207ba3bfe9a13504defe070b0d` |

### Native animated characters and equipment (2026-11-26)

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The candidate
  decodes 7.48 skin vertices and updates the bone palette in D3D11.
  Character, mount, and cape parts use native indexed draws. Rigid weapons
  and shields use the existing MSA loader and the animated hand transform.
  The candidate omits the DX9 skin shaders, hand draws, and weapon UV locks.
  Character previews use a native depth clear and viewport.
- **AUTOMATED TESTED**. The 16 Foema poses passed on Iris Xe and WARP.
  The maximum mean RGB error was 0.12 and 0.41 on a 0–255 scale. The
  `swordnew1` refinement comparison passed at both scroll positions,
  including the bright blend pass. The maximum errors were 0.004 and 0.48.
  The client gates, native `-NoDeploy` build, and incremental DX9 build passed.
  Keep comparison metrics under `build/temporary/client-build/dx11/skin-field-*/`.
- See [localized interaction](#native-localized-interaction) for the EN/PT
  selection and equipment panels, and [mounted combat](#native-mounted-combat)
  for the integrated comparison. Later milestones cover world and inventory
  routes. The candidate remains in beta.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `ed63e432425a95f3d06fcaf791f99fa8905afa44013d1bbec058bde1c5ef5833` |
| Field comparison | `d3d65420a3fddb767d7f20631517c4a06736611d1ebff431c113980c1999f7c6` |
| DX9 stock reference | `3e333b4b85ae2445e9534a7b6450e4c2e75ba472081da844d013340dd8578cc9` |

### Native combat, ground, and weather effects (2026-11-26)

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The candidate
  streams billboards, ground shadows and light maps, weapon trails, rain,
  snow, and fireworks to DX11. Magic Arrow, Ice Spear, Double Swing, and
  the weapon force layers use native meshes. These paths omit DX9 draws,
  state changes, and mesh buffer locks. Weather and fireworks keep particle
  order in batches.
- **AUTOMATED TESTED**. Iris Xe and WARP passed all 16 shadow and fire
  comparisons. The test covers indexed shadows, triangle strips, and a
  1,800-vertex stream. The maximum mean RGB error was 0.001 on Iris Xe
  and 0.25 on WARP. The client gates, native `-NoDeploy` build, and DX9
  reference build passed. Keep metrics under `build/temporary/client-build/dx11/effects-field-*/`.
- See [mounted combat](#native-mounted-combat), [outdoor weather](#native-outdoor-weather),
  and [Magic Arrow isolation](#native-magic-arrow-isolation) for client evidence.
  The [device removal](#native-device-without-direct3d-9-2026-11-26) supersedes
  the DX9 device setup used at this milestone.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `61a4d2c50787eae971fa18fe78daddd5aedf2369620d3d7fc01749b554763de6` |
| Field comparison | `a034f77ab8e13c11a786f0748bcb1bf017bf156ff57e4d6ff0a5ff7212f8b2df` |
| DX9 stock reference | `e78dd02a812e9385f2fcc77335db24cbfc90af0a258b71a2d1217207e00ec434` |

### Native sky and water (2026-11-26)

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The candidate
  submits the sky, weather transitions, and sun flares to DX11. Water
  uses CPU grid data and native draws for open water, dungeon water, and
  fog sectors. The candidate omits the DX9 buffers, locks, and draw calls
  for these paths. Both builds use the same water animation formulas.
- **AUTOMATED TESTED**. Ten material comparisons per adapter used the
  7.48 textures at two animation positions. Maximum mean RGB error was
  0.107 on Iris Xe and 0.247 on WARP, on a 0–255 scale. The client gates,
  native `-NoDeploy` build, and DX9 reference build passed. Metrics are
  in `build/temporary/client-build/dx11/sky-water-field-*/`.
- See the later [weather](#native-outdoor-weather), [water](#native-azran-water),
  and [sun flare depth](#native-sun-flare-depth) comparisons for acceptance
  evidence and its limits.
  This milestone still used DX9 for inventory, effects, and device setup.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `f038ff34f5a1148c40f269986c78e0be8aa204b37ab13532fbe526a5a4a1f828` |
| Field comparison | `dbe213c7cc1ee214dd6a3f7d2f114886e38ae503f95ad81c1b059d07e88e17d0` |
| DX9 stock reference | `ed472c6f18c61cb12f991c7d54f3658b627a4446b390e62dc3345a080c9eb50c` |

The later audit corrected shared camera collision, night sky draws, and
server selection fog. See [local checks and pending client scenarios](../bug-register.md#camera-sky-ui-and-diagnostics-evidence).

### Native inventory models and UI presentation (2026-11-26)

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Inventory and cursor
  icons use native mesh buffers, the 7.48 UI camera, and fixed inventory
  lighting. The same pass handles refinement, armor dyes, ankh tints and
  additive item halos. Grid sizing reads CPU mesh data. The control pass
  and DXGI presentation no longer open a DX9 scene or set DX9 UI state.
- **AUTOMATED TESTED**. The plain icon, rotating refined icon, and additive
  halo passed on Iris Xe and WARP. The maximum mean RGB error was 0.058
  and 0.270, respectively, on a 0–255 scale. The client gates, native
  `-NoDeploy` build, and DX9 reference build passed. Metrics are in
  `build/temporary/client-build/dx11/inventory-field-*/equipment-metrics.csv`.
- **CLIENT-TESTED**. The isolated candidate presented the 1024×768 main
  window during startup. See `build/temporary/client-build/dx11/inventory-live/clientlogs.log`.
  The startup run stopped before login.
- See [inventory material acceptance](#native-inventory-material-acceptance)
  and [ground item interaction](#native-ground-item-interaction) for the
  later field checks. The [device removal](#native-device-without-direct3d-9-2026-11-26)
  supersedes the hidden DX9 device setup used at this milestone.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `a029dd1ba11763188c2f121e07d6178c7fdd4821ea4d575bdc9dcbf4b8709679` |
| Field comparison | `e06b6b63c1a0cd089f6c26941307625ae10c4a4828a1a291aaea0a97c07dbf54` |
| DX9 stock reference | `7aa9fb7ca289d0eb79a3b921859356957246358940419d3f0e84d5918227316b` |

### Native rings, shields, and rotating effects (2026-11-26)

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Start rings,
  Charge, Town Portal, Magic Shield, Cancellation, and rotating meshes
  use the DX11 world mesh pass. Each draw supplies its tint, texture,
  and scale. The DX11 paths omit shared vertex-buffer writes, legacy
  buffer uploads, and DX9 draw and state calls.
- **AUTOMATED TESTED**. The native `-NoDeploy` build, architecture
  contracts, socket framing, crash capture, and DX9 reference build
  passed. Logs are in `build/temporary/client-build/dx11/mesh-effects-*.log`.
- See [mounted shield and rotating effects](#native-device-state-cleanup-and-mounted-effects)
  for the overlapping Magic Shield layers and the rotating Soul effect.
- Rotating meshes check lifetime and update the orbit before view culling.
  Keep attached billboards at the current position and apply the same effect
  options. Pause emissions while hidden. See [M12](../bug-register.md#m12-culling-stops-the-orbital-effect-lifecycle).

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `2e41ba6f7c84609281972387cf050c1940398f075825d3e31e82e56eb043ea2a` |
| DX9 stock reference | `9dd54bb9a3926d5e1ced176317226b99f1e6fde146865c19aaa628362b812767` |

### Native Freeze Blade and Meteor Storm (2026-11-26)

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Both effects
  use native mesh draws, including lit stone, additive layers, and the
  meteor source-color blend. Freeze Blade keeps its fade and scale per
  segment. Native effects use CPU mesh data and omit DX9 buffer writes.
- **AUTOMATED TESTED**. The meteor blend comparison passed at two
  animation positions per adapter. Mean RGB error was zero on Iris Xe
  and 0.063 on WARP (0–255). The client gates and incremental DX11
  `-NoDeploy` and DX9 reference builds passed. Keep logs and metrics
  under `build/temporary/client-build/dx11/freeze-meteor-*`.
- See [Ice Spear isolation](#native-ice-spear-pass-state) for its Freeze
  Blade impact and [mounted combat](#native-mounted-combat) for Meteor Storm.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `f72dc18c300217c0aadc4f733b33e4124823464593ec92e845b46d29f1dccf84` |
| DX9 stock reference | `98615b30dc9378864e61ad7438695fb7f3253f6d0348ff8e4f9484c74c368de4` |
| Field comparison | `9a6a0a5aa3f16f58bc4cc0f32c784328f1cce54ccae8d2ae95f178d00e0afa82` |

The later audit fixes for trail timing, impact positions, and effect visibility
passed focused probes and both build gates. See the
[audit evidence and pending scenarios](../bug-register.md#animation-weather-and-spell-effect-evidence).

### Native stone impacts and projectile meshes (2026-11-26)

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Falling stones
  and arrow, thrown-weapon, and orbiting projectile variants draw
  through DX11. The candidate omits their DX9 buffer uploads, draws,
  and texture-stage changes. Both builds share projectile transforms.
- **AUTOMATED TESTED**. Six comparisons per adapter covered stone
  modulation and the colored and spinning projectile overlays. Maximum
  mean RGB error was below 0.001 on Iris Xe and 0.291 on WARP (0–255).
  Both incremental builds and the client gates passed. Logs and metrics
  are in `build/temporary/client-build/dx11/dust-projectiles-*`.
- See [Magic Arrow isolation](#native-magic-arrow-isolation) for the live
  projectile, impact, and flash comparison.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `2d93ba7287537415540312e6cf622488c51820edaba66fcb016c9b3e2c932499` |
| DX9 stock reference | `381d3878e89c2f57dc626b683033bb692bb60b3b35aa7a64c3f23f0dba6fc559` |
| Field comparison | `2995a9d4395d8e5aa314f6356cc61d315c53c27f55b64988b4dc7ddd24a96c04` |

### Native ground-item meshes (2026-11-26)

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Ground items draw
  through DX11, including refinement, dyes, the opaque cannon, and tinted
  ankhs. Both builds use the same refinement selection and placement.
  Native draws omit DX9 calls and shared vertex-buffer writes.
- Require catalog IDs from 1 through 6499 for ground-item initialization and
  rendering. Reject invalid updates before replacing an existing item. Bound
  the item name and localized Coin label before they reach the UI.
- Use the native glow range for items 4012–4050 and the native placement
  range for items 3140–3550. Earlier item exceptions still apply. Grade 4
  items at refinement +10 use the same dye selection as lower grades.
- **AUTOMATED TESTED**. The build gates and both incremental builds passed.
  Six material comparisons per adapter covered refinement and two dye
  operations at two animation positions. Maximum mean RGB error was
  zero on Iris Xe and 0.469 on WARP (0–255). Evidence is under
  `build/temporary/client-build/dx11/ground-items-*`.
- See [native ground-item interaction](#native-ground-item-interaction) for
  the Ankh drop, hover, and pickup and the cannon ground mesh comparison.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `046f44a30bfd748e56e9264e2f2e6175e8d2eccc4afa6f86287687ba7245f64d` |
| DX9 stock reference | `1490c6648acfa1f88789d5b8bb2c7c8e97d040af423eb2b0eec128e4ec05ed4e` |
| Field comparison | `5aba27ca935986e190c896dbe57dca8672c5b8aacc9bf05e5285d1564638add6` |

### Native animated world objects (2026-11-26)

- Advance ship animation when the ship is visible and its skin is available.
  Use the frame tick when the timer manager is unavailable.
- Allow camera fading for flagged static objects in any field sector. Also
  allow it at (31,31), columns 17–19 from row 30, and columns 13–14 on row 28.
  Reverse culling for an unflagged object when the camera check returns 2.
  Use blended red intensity in each dungeon emissive channel.
- Configure newly created fish and butterfly skins with their normal scale
  and frame period. Preserve those values when restoring an existing skin.
- Submit leaf, fish, butterfly, and ship skins with a per-draw DX11 pass.
  Keep the leaf fade's texture-alpha mode, fish cutout at 0xAA, and ship
  blend opaque. The base butterfly enables its inherited blend factors.
  Other butterfly variants use standard alpha blend. Of these, variant 2
  writes depth when the inherited depth test is enabled. Keep inherited
  state for other skin draws and use scene fog.
- Start gates closed. Gate mesh 1749 skips hover geometry. Mesh 2784 keeps
  its hover offset. Initialize a cannon's direction to its zero heading.
- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Doors, mills,
  moving scenery, waterfalls, roof fades, and local rain draw through DX11.
  Both builds use the same transforms and retain the original texture periods.
  The native paths no longer call DX9 draw or buffer APIs.
- **AUTOMATED TESTED**. The DX11 build and gates passed with `-NoDeploy`.
  The DX9 reference target passed. The field fixture passed on Iris Xe and WARP.
  Four new comparisons per adapter covered waterfall scroll and faded roof
  material. Maximum mean RGB error was 0 on Iris Xe and 0.164 on WARP (0–255).
  Evidence is under `build/temporary/client-build/dx11/animated-world-*`.
- See [scenery in the field](#native-animated-scenery-in-the-field) and
  [outdoor weather](#native-outdoor-weather) for client acceptance. The
  [device removal milestone](#native-device-without-direct3d-9-2026-11-26)
  supersedes this candidate's device setup.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `180450461eac32a77fe09be5d70c4674581138fac3b5beb3526bdfdb347ffafd` |
| DX9 stock reference | `bb4fe115b9d8de465119b9f72e3a5dd656f6dd5524a6f31fb20e6ec6cd4b90a9` |
| Field comparison | `7f19d25958fe3ed24c68fc01f83839e58437d3d18e9cb95d265fbeb7a98c52d5` |

### Native device without Direct3D 9 (2026-11-26)

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The DXGI swap chain
  owns the full frame, including the creation preview and controls.
  The candidate excludes the D3D9 device, hidden window, shader loader,
  GPU buffer upload and texture upload. The DX9 reference still builds.
  Native shaders now handle local point lights and highlighted world meshes.
- **AUTOMATED TESTED**. The candidate build and gates passed with
  `-NoDeploy`. The DX9 reference target passed. The field fixture passed
  on Iris Xe and WARP. The point-light comparison had mean RGB errors of
  0.011 and 0.154 (0–255).
- **CLIENT-TESTED**. With loopback endpoints, server selection presented
  260 terrain tiles, 40 static meshes, and 142 skinned parts at 1024×768.
  The candidate imports D3D11 and loaded system D3D11 and DXGI. Neither
  the PE imports nor the startup module list contained D3D9, D3DX9, or
  dgVoodoo. See `build/temporary/client-build/dx11/detach-smoke/`.
- See later milestones for [window modes](#native-window-modes-and-recovery-2026-11-26),
  [logged-in modules and mounted combat](#native-mounted-combat),
  [performance](#native-field-transitions-and-performance), and
  [recovery in the field](#native-device-recovery-in-the-field).

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `56dc812560998f98785e42a8ec5d899cfb9d7149738d5f64887d624fa172aca1` |
| DX9 stock reference | `50d6d0f14936c379f8d8ffa9ee25c8bb13004e8d31cec79c4ef6cec2410e7a77` |
| Field comparison | `ab1b1ad740143e58ceaadafd8516bbb2b3bd5ac45e54a66118663cc05c3a797a` |

### Native window modes and recovery (2026-11-26)

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Keep the configured
  canvas for drawing, input, and camera picking. Fit it to the DXGI output.
  Use Alt+Enter to switch between a resizable window and borderless fullscreen.
  Restore the saved window placement when leaving fullscreen.
- On 2026-12-10, the picking path gained an explicit failure result. Reject
  invalid viewports and camera matrices. Return the ground miss value and
  clear the affected entity hover until a valid ray is available.
  [Picking correction](../bug-register.md#b1109-draw-and-picking-paths-accept-invalid-dependencies)
- **AUTOMATED TESTED**. The native `-NoDeploy` gates and DX9 reference build
  passed. The field comparison passed 96 cases per adapter on Iris Xe and WARP.
  The layout regression checks scaled input and rejects clicks in the margins.
- **CLIENT-TESTED**. On Iris Xe, capture the server selection scene at
  1024×768, resized to 860×581, and borderless at 1536×864. Restore, minimize,
  and restore again. Capture at 860×581 and verify the centered canvas.
  PE imports and loaded modules contained no D3D9, D3DX9, or dgVoodoo.
- **CLIENT-TESTED**. In a separate build, return `DXGI_ERROR_DEVICE_REMOVED`
  once from `Present`. The client recreated the device and swap chain in
  the same window and captured the recovered scene at 860×581. The driver
  reported `S_OK`. This run exercised synthetic loss.
- Keep captures, test output, and module evidence under
  `build/temporary/client-build/dx11/window-lifecycle/`. See
  [recovery in the field](#native-device-recovery-in-the-field)
  for the logged-in follow-up. Keep the candidate in beta.

| Executable | SHA-256 |
| --- | --- |
| Main-window candidate | `1f3e2ff3a88d6865723d7895bffdbb0269432c1cfd3c8be6784916f4f936957f` |
| DX9 stock reference | `3f010d7f9347634caa5ec3b10f6a6e3513203c461b8c1f2704d8becc48bff80f` |
| Field comparison | `397019eead160eeed2d5cd3cfdac2bc75097f4a555c8fd3b7cefd6550c3b1d38` |
| Recovery probe | `21e70ac67eebe641d66c0812d47b3a18ce330cd1f613623d860607d492b2943e` |

### Native mounted combat

- **CLIENT-TESTED**. On Intel Iris Xe, log in, select a Foema, and enter the
  field near Azran. Use one native DX11 client and one stock DX9 client on
  loopback with disposable PostgreSQL. Both clients ride and fight a War Boar.
  Match positive damage by session, skill, target, and amount on the server.
  Match the corresponding packet in the second client's combat handler.

| Mount and locale | DX9 physical / magical | Native DX11 physical / magical | Paired frames |
| --- | ---: | ---: | ---: |
| Unicorn, PT | 8 / 8 | 8 / 8 | 179 |
| Fire Tiger, EN | 8 / 5 | 8 / 6 | 179 |

- The [candidate audit](#native-dx11-port-audit-2026-11-27) reconciled each hit with a distinct server event.
  The original PT report also counted one DX9 Thunderbolt with two client receipts and no separate server entry.
- Align images by time since the first authoritative result for each skill.
  Maximum sample skew was 17 ms. The reviewed frames show the mounts, damage,
  HP/MP strips, localized equipment panel, and spell effects such as
  Thunderbolt and Meteor Storm. Rider position, hover, and concurrent effects
  vary between clients. Inspect the evidence in
  `build/temporary/client-build/dx11/native-gameplay/combat-{PT,EN}-integrated/`.
- Loaded modules during logged-in DX11 combat included D3D11 and DXGI.
  They contained no D3D9, D3DX9, or dgVoodoo. The probe adds scripted input,
  captures, and packet receipts around the usual gameplay paths.
- See the [field transitions and performance](#native-field-transitions-and-performance)
  and [Magic Arrow isolation](#native-magic-arrow-isolation) milestones.
  See [localized interaction](#native-localized-interaction) for the stock clients.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 combat probe | `e7ec0a63f2ee78f63a062f242402f19991bb5f9ced541c5479be6e26e3ce8a21` |
| DX9 combat probe | `0d55e6cfc1a9deebe115acfe15be7d1ae6d1d8578c4c75470baace6c04fd59f4` |
| Local game server | `05b4bc5995c9fa0fa79e06440ffbb0a423dc72c5f3ee4a0c66f76c0868472c54` |

### Native field transitions and performance

- **CLIENT-TESTED**. On Intel Iris Xe with local PostgreSQL, the PT client
  used a Recall Scroll to travel from (1105, 1711) to Armia (2093, 2102).
  The character re-entered the field from character selection and again
  after reconnecting. Server logs confirm two logins and three field
  entries. PostgreSQL confirms the scroll was consumed. Four captures
  and logs are in `build/temporary/client-build/dx11/native-gameplay/lifecycle/initial/`.
  The launcher's final assertion failed on its log array. Verify the
  client, server, capture, and database evidence directly.
- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The DX11 terrain
  texture cache uses the existing five-second expiry for unused textures.
  See `build/temporary/client-build/dx11/native-gameplay/cache-native-gates.log` for the
  associated candidate build and gates.
- **CLIENT-TESTED**. Compare 30 seconds of the same field near Azran at
  1024×768 on Iris Xe with a 120 Hz desktop. Use visible EN clients with
  the idle cap and idle ambient hiding disabled. Both five-client runs
  entered the same five positions. For each percentile, report the
  highest value across clients. Memory is the peak concurrent total,
  sampled every 250 ms. Frame times measure game-loop intervals.

| Clients | Renderer | P50 (ms) | P95 (ms) | P99 (ms) | Peak working set (MiB) | Peak private memory (MiB) |
| ---: | --- | ---: | ---: | ---: | ---: | ---: |
| 1 | DX9 | 8.33 | 8.71 | 8.89 | 262.1 | 267.4 |
| 1 | Native DX11 | 8.33 | 8.54 | 8.62 | 214.8 | 290.5 |
| 5 | DX9 | 8.36 | 9.29 | 16.88 | 1278.9 | 1307.5 |
| 5 | Native DX11 | 8.34 | 8.62 | 8.75 | 1004.9 | 1343.1 |

- Keep measurements in `build/temporary/client-build/dx11/native-gameplay/perf/`.
  Use `final-*-1` and `five-*-5`. DX11 reduced the working set and frame
  times at the upper percentiles in this scene. Private memory increased
  by 23.1 MiB for one client and 35.6 MiB for five. These measurements
  cover this field scene and configuration.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 terrain-cache candidate | `8b20c470a53de240a855029e1386a855be35bf2f5fc1451dad76f502299bd5df` |
| Native DX11 lifecycle probe | `7a26fa16f6fd6748581ea2bcdf81ce6ef10b1626599b43fa185c196531f6e6b5` |
| Native DX11 performance probe | `7290db4c6e8721b61bca79fdf34627e70d38fcb430206cbd806454b997f5488a` |
| DX9 performance probe | `c1130fe714d2013c9c56faa1e65fc8a840735f87aa9de62f23819be7abcef1a1` |

### Native device recovery in the field

- Later upload and presentation corrections are tracked in the
  [device recovery evidence](../bug-register.md#device-recovery-and-scene-lifecycle-evidence).
- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Release cached DX11
  mesh buffers and font masks before closing the device, including
  resources outside the current view. Keep CPU mesh data and control text.
  Rebuild GPU resources on use after recreation. The candidate PE
  imports contain D3D11 and D3DCOMPILER_47. The import list contains no
  D3D9, D3DX9, or dgVoodoo.
- **AUTOMATED TESTED**. The incremental native build and required checks
  passed with `-NoDeploy`. The fixture releases and rebuilds mesh and font
  resources and passes 96 frame comparisons per adapter on Iris Xe and WARP.
- **CLIENT-TESTED**. Inject `DXGI_ERROR_DEVICE_REMOVED` once from
  `Present` after entering the PT field on Iris Xe. The probe recreated
  the device and presented in the same 1024×768 window. Server logs
  confirm one login and one field entry. Captures show the terrain,
  mounted character, localized HUD, and HP/MP after recovery. The
  inventory shortcut opened the equipment panel after recovery.
  The driver reported `S_OK`. Loaded modules included D3D11 and DXGI
  and contained no D3D9, D3DX9, or dgVoodoo.
- Keep the captures, server excerpt, modules, and build logs under
  `build/temporary/client-build/dx11/field-recovery/`. Real driver loss has no
  observation in this run. See [localized interaction](#native-localized-interaction)
  and [outdoor weather](#native-outdoor-weather) for later stock-client runs.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 candidate | `85f7ed873d39fd39539ca1bcb105b794ad106f3f64844c0c2877c2c38f3d8155` |
| Field recovery probe | `733d8fe102dddba2a509f27a2d6ccb70e7ffa3b33eb5d36508465a26b70c4e52` |
| Field comparison | `a3ecc5267e389266a658bc0e9099bd92968bffe0d534a45422e6a76b9799c509` |

### Native Magic Arrow isolation

- **CLIENT-TESTED**. Use the same PT Foema and Unicorn on Intel Iris Xe for
  DX9 and native DX11. Match 24 captures of a War Boar hit before any cast
  and 24 of one Magic Arrow cast per renderer. The server and the casting
  client agree on 240 damage in DX9 and 244 in native DX11.
- The white spiral appears on the rider 46–203 ms after the incoming
  melee hit in both renderers. Cast 609 ms after the preceding hit.
  The isolated cast shows the weapon trail, purple target impact, and
  blue damage number in both renderers. The spiral returns in native
  DX11 at +922 ms, after the next melee receipt at +891 ms. The earlier
  white spiral report came from the incoming hit overlapping the cast.
- Keep the full captures, event timelines, module lists, and contact
  sheets in `build/temporary/client-build/dx11/arrow-isolation/pt-combat-spawn/`.

| Executable | SHA-256 |
| --- | --- |
| DX9 isolation probe | `07afc9e73ba1934a5d50ca0b16eefcf2c41c6a0833367122b33ec436ec1c0666` |
| Native DX11 isolation probe | `f6162712f5ce040db2d159fbbc6ed68e1c2bcd4f554085a1340f03580013183d` |
| Local game server | `05b4bc5995c9fa0fa79e06440ffbb0a423dc72c5f3ee4a0c66f76c0868472c54` |

### Legacy DX9 render state blocks

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Compile the legacy
  sprite, font, and control state blocks only for DX9. Keep the world
  state block and its shared values in both builds. Keep the precompiled
  DX9 light constant update in the DX9 build.
- **AUTOMATED TESTED**. The native `-NoDeploy` gates and the DX9
  reference build passed. The native PE import table contains D3D11 and
  D3DCOMPILER_47. It has no D3D9, D3DX9, or dgVoodoo import. Keep the logs
  and PE report in `build/temporary/client-build/dx11/legacy-state-removal/`.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 candidate | `bccd7ab5d5f2c4c5a60c9d2dc82d2271632381e55990fbccc60a733d88f37a7f` |
| DX9 reference | `b1e811d069d2f4265b45869aea8a7d176704c6e0e896258a170192df704aecae` |

### Active DX11 startup and render state, 2026-12-10

Start with an empty scene. Handle device loss through `FrameRenderer11`.
Construct ground and skin meshes at their scene and entity entry points.
Read the window settings and apply the configured size through the DXGI
window path. Load the application icon and game accelerator table from the
executable. Load cursors 129 and 130 from neutral Windows resources.

Use one FPS sample for diagnostics, animation, and effects. Set world
lighting and fog in the world block. Apply preview lighting in the native
inventory pass. Compute UI crop coordinates from the texture dimensions
and half-texel inset on every adapter. Draw leaves using their scene and
distance checks. Feature level 11_0 is required before drawing.

[Audit evidence](../bug-register.md#b0114-and-b0614-scene-restore-traversal-starts-with-an-empty-scene)

### Native localized interaction

- **CLIENT-TESTED**. Use the unmodified native DX11 and DX9 executables
  at 1024×768 on Intel Iris Xe with an isolated loopback game server and
  PostgreSQL. Complete one run per renderer and language. Select the
  channel, submit credentials, select the character by clicking its 3D
  model, and enter the field. The server confirms the login, field entry,
  local chat submission, and session removal in all four runs.
- Compare the gameplay frames for the HP/MP display, equipment panel,
  skill shortcuts, character stats, small and large minimap, editable chat,
  and chat echo. The sampled controls and localized strings match by
  language. Opening the character panel shows both stats and equipment.
- The staged native binaries are the game and crash reporter. Logged-in
  native modules include D3D11, DXGI, and the Intel D3D11 driver.
  No D3D9, D3DX9, or dgVoodoo module appears in either native run.
  Keep captures, binary hashes, and module and server lists in
  `build/temporary/client-build/dx11/interface-acceptance/stock-interaction/`.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 candidate | `bccd7ab5d5f2c4c5a60c9d2dc82d2271632381e55990fbccc60a733d88f37a7f` |
| DX9 reference | `b1e811d069d2f4265b45869aea8a7d176704c6e0e896258a170192df704aecae` |

### Native window text and DX9 device cleanup

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Keep DX9 device
  enumeration and the DX9 utility implementation in the reference build.
  Remove five unused window fields and two write-only device fields.
  Keep the DX9 back-buffer format in the reference build and share the
  memory helpers.
  Filter font masks when the DXGI viewport is smaller than the logical
  canvas. Store coverage in alpha and keep RGB white across the mask.
- **AUTOMATED TESTED**. The native `-NoDeploy` build and required gates
  passed. The DX9 reference built after the device cleanup. At 75% scale,
  the fixture measured 176 for a partially covered red channel on both
  Iris Xe and WARP, compared with 255 under point sampling. The EN/PT
  text samples at full canvas size had zero RGB error on both adapters.
- **CLIENT-TESTED**. In the PT field on Iris Xe, compare the same system
  menu before and after the fix in an 860×581 client area. The title,
  buttons, and character name retain the previously broken strokes.
  Click Cancel at the reduced size, switch to borderless and back, and
  exit through the game menu. The client exited with code zero. The
  server confirmed field entry and disconnect. PE imports and modules
  loaded in the field contain no D3D9, D3DX9, or dgVoodoo. The staged
  native executable and crash reporter are its only shipped PE files.
- Keep the comparison and GPU logs in `build/temporary/client-build/dx11/reduced-font/`,
  the stock runs under `build/temporary/client-build/dx11/interface-acceptance/`, and
  the build logs in `build/temporary/client-build/dx11/device-state-cleanup/`.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 before the font correction | `b7db74063c798ce4b7fe8bac33eaa8b165b473c67be5d70a6367a44154f2ce78` |
| Native DX11 with the font correction | `df3a9dd7debc0c8f912115e394031bde014d30239929f0db7bc49a00ed10106a` |
| DX9 reference after the device cleanup | `6fe074d83cdfe90bdd24d3b4345ebaa840cd3208f4030c084c3faf53dd8fdeed` |
| Field comparison with reduced-text regression | `18738c67a8cb2918fe393d4946d53c85bcb0574d303d62678da6cfeddcb1e53a` |

### Native Kefra Hall comparison

- **CLIENT-TESTED**. Run stock PT clients on Iris Xe at 1024×768 against
  a local server and a copy of the synthetic PostgreSQL database.
  The fixture places the same account at Kefra Hall (2367, 3910).
  Compare tile and wall materials, wall occlusion, torch and portal
  effects, and the HUD. The two full-frame JPEG pairs have mean absolute
  RGB differences of 0.96 and 0.92 on a 0–255 scale. Animation phases
  vary. The server confirms field entry and session removal in both runs.
- **STATICALLY VERIFIED**. The native build uses `CreateSwapChainForHwnd`
  and excludes DX9 construction and compatibility loading. The staged
  game and crash reporter are the only executable files. Their PE imports
  and the logged-in module list contain no D3D9, D3DX9, or dgVoodoo.
- Keep the captures and module and import lists under
  `build/temporary/client-build/dx11/interface-acceptance/kefra-hall-local/`.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 candidate used in Kefra Hall | `d0905627bfb0f5d045fc083adab923d93c7accb2acd7c96f11a66cc011a0be79` |
| Crash reporter staged with the native candidate | `d916f65200accb718ec955ce4a7dd4592a93be236ca090b22d3669db20649791` |
| DX9 reference used in Kefra Hall | `6fe074d83cdfe90bdd24d3b4345ebaa840cd3208f4030c084c3faf53dd8fdeed` |
| DX9 reference after removal of the two device fields | `93024c4d83ac48262adf274a8647cbbd96f757d1e82fea52743fad579f0faa09` |

### Native Nippleheim foliage cutout

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The Nippleheim
  `win035.msa` tree uses opaque bark (`win011.wys`, mode `N`) before
  cutout branches (`win012.wys`, mode `A`). Test alpha per material range.
  Keep the object blend mode and the existing occlusion fade cutoffs.
- **AUTOMATED TESTED**. The `-NoDeploy` build and required gates passed.
  Compare both shipped textures in the field fixture. The mixed material
  case has mean RGB error of 0.043 on Iris Xe and 0.327 on WARP.
  Coverage differs by 0.03% on each adapter. The reduced-text regression
  also passed on both adapters.
- **CLIENT-TESTED**. Compare the stock PT builds at (3653, 3122) on Iris Xe
  with a local server and isolated PostgreSQL. Background and rider are
  visible through the branches after the fix. The earlier native build
  drew solid plates in the same shot. Camera and effect phases vary across
  the full-frame captures, so use the fixed GPU fixture for pixel error.
  The server confirms field entry and session removal on the final build.
  The staged game and crash reporter imports and loaded modules contain
  no D3D9, D3DX9, or dgVoodoo.
- Keep the comparison under `build/temporary/client-build/dx11/nippleheim-cutout/`
  and the stock runs under `build/temporary/client-build/dx11/interface-acceptance/`.
  See [native outdoor weather](#native-outdoor-weather) for rain in the field.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 before foliage correction | `d0905627bfb0f5d045fc083adab923d93c7accb2acd7c96f11a66cc011a0be79` |
| Native DX11 with the foliage correction | `f1ff6985b31d49926d2b315a3418067d8f7b167b1ef3f77b52987ca4aa36ebdb` |
| Crash reporter staged with the corrected candidate | `129584024d866d380547feb5c2e57334e8ecc6e0cf030e02da38c63ab2e3ecb9` |
| DX9 reference | `93024c4d83ac48262adf274a8647cbbd96f757d1e82fea52743fad579f0faa09` |
| Field comparison with mixed material regression | `ec015f384d274932d6762c380e6a72cd4f08afe12f73911be5ffbe6fdd0d475e` |

### Native outdoor weather

- **CLIENT-TESTED**. Compare the stock PT clients at (2477, 1763) near
  Azran on Iris Xe at 1024×768. Use loopback and isolated PostgreSQL.
  The fixture supplies the desired weather to the existing packet sender.
  The server logs rain, snow, and clear packets in both sessions.
  Both clients show rain streaks, then snowflakes, then clear weather
  with neither particle effect. These captures show particle type and
  removal. Particle positions vary across captures.
- Both sessions reach the field and disconnect. The native module list
  contains D3D11 and DXGI and contains no D3D9, D3DX9, or dgVoodoo.
  The staged game and crash reporter match the hashes from the
  [foliage run](#native-nippleheim-foliage-cutout) and its PE import reports.
- Keep captures, hashes, and packet excerpts under
  `build/temporary/client-build/dx11/interface-acceptance/weather-transition/`.
  The fixture tests rendered weather transitions. Natural weather scheduling
  and audio are outside this comparison.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 candidate | `f1ff6985b31d49926d2b315a3418067d8f7b167b1ef3f77b52987ca4aa36ebdb` |
| DX9 reference | `93024c4d83ac48262adf274a8647cbbd96f757d1e82fea52743fad579f0faa09` |
| Local weather fixture | `21602c9ccf6e2b6ea0c8f5f56da2a445aa51d142b2342d52cedd2f53f04d341f` |

### Native field window restore

- **CLIENT-TESTED**. Log in with the EN stock candidate on Iris Xe at
  1024×768. Minimize the main window in the field and check that Windows
  marks it minimized. Restore the same window and client area. Use the
  game screenshot command and open the Character and Equipment panels.
  The captures show a rendered field, HUD, and both panels after restore.
  The server logs one field entry and session removal.
- The candidate, reporter, and server hashes match
  [the outdoor run](#native-outdoor-weather). Keep window state, screenshots,
  modules, and server logs under
  `build/temporary/client-build/dx11/interface-acceptance/field-minimize-final/native-EN/`.

### Legacy 3dfx hardware path removal

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Remove the old
  3dfx hardware flag. Its only assignment set it to zero. Remove the
  unreachable terrain draw, vertices, and material branches from both
  builds. Keep the reachable materials and the existing Intel, Matrox,
  and NVIDIA adapter behavior.
- **AUTOMATED TESTED**. The incremental native `-NoDeploy` build passed.
  Architecture passed 3,199,531 checks, socket framing passed 295, and
  crash capture passed 148. The DX9 reference target built successfully.
  The staged native game and crash reporter import no D3D9, D3DX9, or
  dgVoodoo. Keep build logs under `build/temporary/client-build/dx11/native-gameplay/`
  as `remove-voodoo-*-build.log`.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 candidate | `a3963107611f9c2cecbf60e92a75b1b632ff0dec635e8e40e8c8ce831e1d04ea` |
| DX9 reference | `be14331cb73d4e936f32703c25685d12be53fe535a9df99868538c4daacaf292` |
| Crash reporter | `129584024d866d380547feb5c2e57334e8ecc6e0cf030e02da38c63ab2e3ecb9` |

### Native ground-item interaction

- **CLIENT-TESTED**. Use the stock PT candidates from the
  [hardware cleanup](#legacy-3dfx-hardware-path-removal) on Iris Xe with
  isolated PostgreSQL. Drag the same Ankh from Carry to the field.
  Check its color and hover label, then use right-click pickup.
  Both renderers show the red ground mesh and its localized label.
- The server logs drop and pickup for the same ground object in each
  session. Both pickups return item 661 to Carry slot 0. PostgreSQL
  confirms the same item UID after pickup. The native session loads
  D3D11 and DXGI without a legacy graphics module.
- Keep screenshots, binary inventory, PE imports, module lists, and
  server excerpts under `build/temporary/client-build/dx11/interface-acceptance/final-ground-pickup/`.
- **CLIENT-TESTED**. On the [Ice Spear builds](#native-ice-spear-pass-state),
  drop cannon item 746 near (2477, 1763) in PT. The server commits one
  drop. Both stock clients show the opaque barrel and base of that same
  ground object among foliage. The native client also shows its PT label.
  The cannon pickup attempts have no successful pickup receipt. Restore
  the synthetic slot after the drop lifetime. See `ground-item.jpg`,
  `server-excerpt.log`, and `fixture-restored.tsv` under
  `build/temporary/client-build/dx11/interface-acceptance/cannon-ground/`.

### Native Azran water

- Later wave sampling and DX9 mesh recovery are covered by the
  [water audit evidence](../bug-register.md#water-and-floating-scenery-evidence).
- **CLIENT-TESTED**. Compare the candidates from the
  [hardware cleanup](#legacy-3dfx-hardware-path-removal) in PT near the
  Azran home-city spawn at (2494, 1707). Both renderers show the same
  water boundary, transparent bottom, and moving highlights.
  Compare the settled view in `scenery-next.jpg` in each run.
- Keep captures and server logs under
  `build/temporary/client-build/dx11/interface-acceptance/azran-waterfall-saved-position/`.
  This location shows a water surface. For the cascading effect, see
  [scenery in the field](#native-animated-scenery-in-the-field).

### Native animated scenery in the field

- **CLIENT-TESTED**. Compare the [hardware cleanup builds](#legacy-3dfx-hardware-path-removal)
  on Iris Xe in PT with the same isolated server and disposable PostgreSQL.
  The fixture selects the spawn coordinates and uses the world fixture update
  to change the Coliseum gate. Both clients use the stock renderers.
- At (2607, 1717), the Coliseum gate opens and closes in both clients after
  the server records each state change. At (2534, 1738), both show the Azran
  cascade and pool foam. At (2101, 2110), both show the Armia roof overlay
  over the building while the player is nearby. The earlier field fixture
  covers the waterfall scroll and roof material under matched timing.
- Keep the server excerpts, module lists, executable hashes, and captures
  in `build/temporary/client-build/dx11/interface-acceptance/world-{colosseum,azran-waterfall,armia-roof}/`.

### Native device state cleanup and mounted effects

Draw a hand trail only with a valid rig and a root transform. The weapon
and trail share one attachment transform. The trail then anchors its
translation to the combined hand position.

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Keep DX9 window
  restoration state, device object flags, multisampling, and DXT selection
  in the reference build. Remove unused device statistics and the unused
  Windows version probe from both builds.
- **AUTOMATED TESTED**. The native incremental `-NoDeploy` build and client
  gates passed. The DX9 reference target built. PE import inspection of the
  native executable and crash reporter found no D3D9, D3DX9, or dgVoodoo.
  Keep logs and import reports in `build/temporary/client-build/dx11/device-cleanup/`.
- **CLIENT-TESTED**. Run both stock clients in PT on Iris Xe. Restore Magic
  Shield and Soul from an isolated PostgreSQL fixture on a mounted character
  at (2494, 1707). Both clients show the purple shield layers, blue rotating
  effect, and both buff icons. The captured animation phases differ.
- The server confirms field entry and removal for both sessions. The native
  directory contains only the game and crash reporter PE files. Loaded
  modules include D3D11 and DXGI without D3D9, D3DX9, or dgVoodoo. Keep the
  captures and receipts under `build/temporary/client-build/dx11/interface-acceptance/mounted-effects-stock/`.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 candidate | `965cec4bb84c7c8a58aca590a1025f07670dfd0abd477a6ced345460b9c73704` |
| DX9 reference | `7233827b32dfda51f32bcde47547d92494269dd66d0c5864f01113cf16ceb84b` |
| Crash reporter | `129584024d866d380547feb5c2e57334e8ecc6e0cf030e02da38c63ab2e3ecb9` |
| Local scenery fixture | `183d814aa3b6506e6fb5fe9cb1d71db75250362a890ea109bd8e34ae0b9a98ea` |

#### Actor skin restoration and animation timing

Initial creation and device restoration use the same body mesh constructor.
Restore an absent mesh with the retained costume selector and render skeleton.
Invalidate the body, cape, and mount together. Restore attachments through
their existing cape and mount paths. Apply the mount-specific cape position
when the rider mesh exists. Restore the mount independently of the rider mesh.
[Mount setup evidence](../bug-register.md#b0909-mount-setup-assumes-the-rider-mesh-exists)

Keep both initial Hunter avatar effect heights. Use the mounted actor position
for the horizontal axes. The rotation update still follows the carrier.
[Hunter effect evidence](../bug-register.md#b0921-hunter-avatar-effects-lose-their-initial-height-offset)

Read animation durations from the rendered body's skeleton and active cut.
Use the mount's skeleton and cut for a visible mounted death. Validate both
indices. Treat an unavailable cut as zero duration so death can finish.
See the [regression evidence](../bug-register.md#b0807-device-restoration-drops-the-actors-costume-and-special-skin).

Calculate movement cadence in signed floating-point form before converting
to an unsigned interval. Keep the integer half-step before applying actor
or mount scale. Use a positive travel interval for dust, footprints, and
haste. See the [boundary cases](../bug-register.md#b0812-travel-effects-and-motion-use-unchecked-intervals).

Keep the six BeastMaster avatar afterimage intervals above zero. Retain the
four-millisecond step where it remains positive. Distinguish a scheduled
effect at tick zero from an empty queue. Compare wrapped tick deltas for
cast playback and avatar completion. Update an effect's skin or attached
billboard when that resource exists. Keep independent particles and follow-ups
active when the skin is absent.
[Effect timing and resource evidence](../bug-register.md#b0906-bm-avatar-afterimages-use-an-unsigned-interval)

Keep actor guild and summon state when their labels are absent. Bind the
guild badge in the field when no shop sign is visible. Hide an existing
badge when the actor leaves the guild.
[Optional label evidence](../bug-register.md#b0912-guild-and-summon-updates-assume-actor-controls-exist)

Apply the field and control checks before either actor label layout.
Hide the full label set for a concealed actor, including timed chat.
Keep separate HP and MP positions on common meshes. Apply the same name
setting and shop rules to both layouts. Bound overhead chat text before
measuring the label.
[Actor label evidence](../bug-register.md#b0916-common-mesh-label-visibility-and-bar-positions-diverge)

Publish warp effects only when the field effect container exists. Keep
relocation and owner state independent of effect publication. Play the
character preview hover cue on entry when the sound is idle.
[Warp and hover evidence](../bug-register.md#b0913-actor-packets-assume-field-objects-and-compare-a-wrapping-deadline)

### Native Ice Spear pass state

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). The projectile
  declares additive blend, texture alpha, depth read, wrap sampling, and
  anisotropy from client settings. Keep the scene fog and impact draw order.
  This pass omits reads of the legacy alpha, depth, and sampler registers.
- Mesh geometry and textures keep their existing native cache owners.
  The mesh loader retains CPU data for recreation. The pass adds no
  GPU resources and keeps the DX9 upload include in the reference build.
- **AUTOMATED TESTED**. The native `-NoDeploy` build, required client gates,
  and incremental DX9 target passed. The native executable and crash reporter
  PE imports contain no D3D9, D3DX9, or dgVoodoo.
- **CLIENT-TESTED**. In PT on Iris Xe, cast once at a War Boar while riding
  the Unicorn at (2477, 1763). The server confirms 417 damage on DX9, 409
  on the baseline DX11 probe, and 393 on the explicit pass probe. The caster
  receives each result. The compared frames show the projectile trail and
  blue ice impact in both renderers.
- Reuse the timed DX9 capture for the explicit DX11 pass comparison. The
  strict capture count check reported one missing DX11 timing receipt at
  the planned +825 ms offset. Preserve the JPEG and exclude it from the
  timed comparison. The 23 matched frames cover projectile and impact.
  Keep captures and receipts under `build/temporary/client-build/dx11/ice-isolation/`.
- **CLIENT-TESTED**. The stock native candidate enters the PT field and
  disconnects. The staged package contains the game and crash reporter PE
  files. Loaded modules include D3D11 and DXGI without legacy graphics
  modules. Keep evidence under `build/temporary/client-build/dx11/interface-acceptance/ice-pass-stock/`.

| Executable | SHA-256 |
| --- | --- |
| DX9 isolation probe | `a99655344ad82647781c305acbc1dad99e956d8fd779ef60cb3c35548d9e02f5` |
| Baseline DX11 isolation probe | `fc4c6a331d5ec05cf0e7f4104f26144b0f54c0fd21ba9c83baa808da56b6b35a` |
| Explicit DX11 pass isolation probe | `b8f112787f78b36a36edaf55870885f1b2c87878661c789fe3d95b6ec2769d9e` |
| Native DX11 candidate | `b314537a6554a45798ea060acd6260781876f3c9be9f44357114f8f6ea84fb81` |
| DX9 reference build | `70f240e1ba7415b0d4c6eff81c5c756b9af81574873f8562a814c91210fc3dbc` |
| Crash reporter | `55801f95884ee88b2cb69d62becd0f95158186a55d177267ca60bf1889dedb33` |

### Explicit native state for unlit world effects

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Use one native
  pass style for the unlit world meshes. Use texture alpha, read depth,
  and use wrap sampling with anisotropy from the client settings. Keep
  the source-color blend for the corresponding Meteor Storm layer.
  Freeze Blade, Ice Spear, Meteor Storm, and Town Portal use scene fog
  in these passes. Preserve the mesh order, tint, and texture overrides.
  See [scene fog parameters](#native-scene-fog-parameters) for the later
  correction to the additive ice crystals.
- Remove reads of the legacy alpha, depth, sampler, and fog flags from
  these passes. The mesh and texture caches keep resource ownership.
  The separate lit passes still use the existing world lighting inputs.
- **AUTOMATED TESTED**. The native `-NoDeploy` build, client gates, and
  DX9 reference build passed. The existing field fixture passed on Iris Xe
  and WARP. The Meteor Storm blend cases show mean RGB error of 0.000 and
  0.063, respectively, on a 0–255 scale. The fixture tests composition.
  It does not drive skill input. Keep logs and imports in
  `build/temporary/client-build/dx11/native-effect-state/`.
- **CLIENT-TESTED**. Reuse the [DX9 mounted effects captures](#native-device-state-cleanup-and-mounted-effects).
  The stock DX11 client shows the purple Magic Shield layers and blue Soul
  effect in PT at (2494, 1707) on Iris Xe. The server confirms field entry
  and disconnect. The game and crash reporter PE imports contain no D3D9,
  D3DX9, or dgVoodoo. The client loads D3D11 and DXGI in the field.
  Keep receipts in `build/temporary/client-build/dx11/interface-acceptance/mounted-effects-explicit-state/`.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 candidate | `dfa083db48b6e2fafe20818088d9670fb73c4ac63f2dcc5e869fb123a06e5109` |
| DX9 reference build | `6975e7b72902c7bb82d316263c9490d0ddfc36be7d70fa915432b936621be75f` |
| Field comparison | `ec015f384d274932d6762c380e6a72cd4f08afe12f73911be5ffbe6fdd0d475e` |
| Crash reporter | `55801f95884ee88b2cb69d62becd0f95158186a55d177267ca60bf1889dedb33` |

### Native scene fog parameters

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Store the scene fog
  color and adjusted start and end as a typed snapshot before drawing the
  world. Keep the existing camera distance offsets. The DX9 reference
  still submits its fog registers. Native draws read the scene snapshot.
- **AUTOMATED TESTED**. The native `-NoDeploy` build, client gates, and DX9
  reference build passed. Keep builds and import checks in
  `build/temporary/client-build/dx11/native-scene-fog/`.
- **CLIENT-TESTED**. The stock PT candidate with the scene snapshot entered
  and left Armia. It loads D3D11 and DXGI in the field. Keep captures and
  modules in `build/temporary/client-build/dx11/interface-acceptance/scene-fog-stock/`.
- **CLIENT-TESTED**. Compare Ice Spear from a mounted PT character on Iris
  Xe with a controlled fog range of 5.53–19.53 around the encounter.
  Both casts hit the War Boar. The server confirms 421 damage in DX9 and
  409 in DX11. The playbacks show matching projectile and impact geometry.
  The native ice crystals are brighter in the fog. Keep the 24 paired
  spell frames and event receipts in `build/temporary/client-build/dx11/ice-fog/`.
- The DX9 draw probe reads fog disabled and texture alpha selected before
  drawing the additive ice crystals. The native crystal pass now omits
  scene fog. The projectile still uses it.
- **CLIENT-TESTED**. Reuse the DX9 captures. The corrected native probe
  hits for 397 damage. All 24 spell frames have matching receipt offsets.
  At +781 ms, mean RGB error in an 11 by 15 pixel crystal sample falls
  from 37.96 to 11.05 on a 0–255 scale. Compare `event-34.jpg` and
  `ice-crystal-sample.csv` beneath `build/temporary/client-build/dx11/ice-fog/`.
- **AUTOMATED TESTED**. The corrected native `-NoDeploy` build and client
  gates passed. The corrected game and crash reporter PE imports contain
  no D3D9, D3DX9, or dgVoodoo. Keep the reports with the native build logs.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 candidate | `2f0d8a28275c3f4cdf036f1fee3c66b6d6200302fe6eccf936793bc252167764` |
| Corrected native DX11 candidate | `d7da182f7a84953a12ee2384240cae1463c29386cd6e2675ab34ff2dc0ec09f2` |
| DX9 reference build | `ea2114c8e0d549432009e8ad3e113693618a21b15953e614def6a8aa76efb902` |
| DX9 fog probe | `9c8303cb4ababc4e558cff6bcf8499c85a53310b3acb188524a69f338ebb63ff` |
| DX9 fog state probe | `e35af85de0c88ace42a530f57819519708035008366486328216c596cebf89e6` |
| Native DX11 fog probe | `23c4a2e0ab55514729d1d77c28e37616f42e388f751565557db296bebeec56e7` |
| Corrected native DX11 fog probe | `f8a156b75af0c091cd5b00bded8594b6b140de261572cb17edf162db5c5b19a1` |
| Crash reporter | `55801f95884ee88b2cb69d62becd0f95158186a55d177267ca60bf1889dedb33` |
| Crash reporter with corrected candidate | `b9c39aabd782f98a9a3730c9813f15491d7a862ef5df5c785c10d3cfee26f3c7` |

### Native inventory material acceptance

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Compile the dye shader
  bytecode and bindings only for the DX9 reference. Both renderers use the
  same dye light weight and sheen strength. Keep the current resource owners.
- **CLIENT-TESTED**. Compare the [fog correction builds](#native-scene-fog-parameters)
  on Iris Xe in PT. Use three synthetic Carry items in isolated PostgreSQL.
  Both clients show the plain tunic, the red +9 variant, and the +9 dagger.
  The red tunic retains its tint on the cursor after selection. Both clients
  show the PT tunic tooltip and the dagger's refinement label.
- The dyed inventory crop has mean RGB error of 4.38 on a 0–255 scale.
  Keep the grid, tooltip, cursor, binary, and database receipts at
  `build/temporary/client-build/dx11/interface-acceptance/equipment-materials/`.
  The fixture restores the three synthetic slots after both sessions.
- **AUTOMATED TESTED**. The native `-NoDeploy` build, client gates, and DX9
  reference build passed. The DX9 dye device fixture passed its texture,
  fog, and armor checks. The native PE imports contain D3D11 without a
  legacy graphics DLL. Keep the logs in
  `build/temporary/client-build/dx11/inventory-materials-build/`.
- **CLIENT-TESTED**. Use the new builds with the red +9 tunic equipped in
  the synthetic armor slot. Both clients show the red tunic in the PT
  character preview and while mounted in the field. The stock native
  process loads D3D11 and DXGI without a legacy graphics DLL. Keep field
  captures, module lists, and the slot cleanup receipt in
  `build/temporary/client-build/dx11/interface-acceptance/worn-dye/`.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 candidate | `d2f92fd5308792018d5d5a9d766a2ad8729923832da95ae287349bd260da2fd8` |
| DX9 reference | `3d115a52445c9ea2124d7ab368c536b466a74ef898410942b05b284a961f79af` |
| DX9 dye device fixture | `5d517bd9cff9281d3ca27c7b7e434115be2961b5f393a64d0395f81fdbd95e1d` |
| Crash reporter | `b9c39aabd782f98a9a3730c9813f15491d7a862ef5df5c785c10d3cfee26f3c7` |

### Native sun flare depth

- **STATICALLY VERIFIED** (`MODERNIZACAO_COMPATIVEL`). Use read-only depth,
  source-color additive blending, and linear wrap for the native flare.
  Remove its read of the DX9 depth-state mirror.
- **AUTOMATED TESTED**. Compare the 7.48 flare texture at depth 0.8. A
  foreground depth of 0.5 hides every flare pixel in DX9 and DX11.
  The visible flare has mean RGB error of 0 on Iris Xe and 0.078 on WARP.
  The field comparison, incremental native `-NoDeploy` build, and required
  client gates passed. Keep results in `build/temporary/client-build/dx11/sun-pass/`.
- The native executable and crash reporter PE import scans contain no
  D3D9, D3DX9, or dgVoodoo. Reuse the unchanged DX9 reference build.
- **CLIENT-TESTED**. Both stock builds enter Armia at (2101, 2110) in PT
  and disconnect on the loopback server with isolated PostgreSQL. The
  native process loads D3D11 and DXGI without a legacy graphics DLL. Keep
  the captures, module lists, and receipts in
  `build/temporary/client-build/dx11/interface-acceptance/sun-field/`.
- **CLIENT-TESTED**. Aim the instrumented clients at the sun in Armia on
  Iris Xe. Capture the flare, hide it for a control frame, and show it again.
  Both use the normal game render paths. The mean difference between their
  flare color contributions is 0.656 on a 0–255 scale across 16,800 sampled
  pixels. Keep the captures and metrics in
  `build/temporary/client-build/dx11/interface-acceptance/sun-probe/`.

| Executable | SHA-256 |
| --- | --- |
| Native DX11 candidate | `f452a280388810ba625eea27c940cfd58e8bec1610f4b4ac982f5f4164df5d51` |
| DX9 reference | `3d115a52445c9ea2124d7ab368c536b466a74ef898410942b05b284a961f79af` |
| Field comparison | `57d7720687a3193c79ceabe64d0c82ea7fd1e5786fcdf1ea1bfd18c7e54dc60a` |
| Native DX11 sun probe | `a0022a38b60fa4d1b8358054ee779e3413781712421488da1bc3b4216db1d356` |
| DX9 sun probe | `45afe041666ccb9832780e6ac1c2d7f08a0104f800d30bd9b72d1c93276b1c42` |

### Native DX11 candidate acceptance

The [sun flare candidate](#native-sun-flare-depth) passed the recorded local scenarios on 2026-11-27.
The [subsequent audit](#native-dx11-port-audit-2026-11-27) reopened visual parity and device recovery.
See the [final audit](#native-dx11-final-audit) for the current beta decision and the [audit corrections](#native-dx11-audit-corrections) for the previous five findings.

| Acceptance | Evidence |
| --- | --- |
| Main-window DXGI and lifecycle | [Field transitions and reconnect](#native-field-transitions-and-performance), [window text and exit](#native-window-text-and-dx9-device-cleanup), [stock field entry](#native-sun-flare-depth) |
| EN/PT interaction, HUD, and combat | [Localized interaction](#native-localized-interaction), [mounted damage and observer receipts](#native-mounted-combat), [Magic Arrow](#native-magic-arrow-isolation) |
| World and material parity | [Kefra Hall](#native-kefra-hall-comparison), [foliage](#native-nippleheim-foliage-cutout), [weather](#native-outdoor-weather), [water](#native-azran-water), [animated scenery](#native-animated-scenery-in-the-field), [scene fog](#native-scene-fog-parameters), [worn dye and refinement](#native-inventory-material-acceptance) |
| Window modes, readback, and recovery | [Modes and resize](#native-window-modes-and-recovery-2026-11-26), [field minimize and restore](#native-field-window-restore), [induced loss in the field](#native-device-recovery-in-the-field) |
| One and five clients | [Iris Xe frame time and memory](#native-field-transitions-and-performance) |
| Active paths and binary dependencies | [Native device split](#native-device-without-direct3d-9-2026-11-26), [latest PE imports and field modules](#foliage-alpha-per-draw) |

Keep this candidate separate from the public client. Publication still
requires authorization and the [launch checks](../current-state.md#launch-readiness).
The device receipt covers a controlled failure. Keep real driver loss as an
unobserved case. Visual and performance results cover the sampled scenes
and adapter configurations in each receipt.

### Native DX11 port audit (2026-11-27)

Scope covers the working tree on `main` at `fbdd88b6`, including new renderer sources.
The review followed the window, input, resource, world, skin, effect and HUD paths into the game build.
The acceptance table above identifies the original build and scenario for each result.

| Finding at review | Evidence and impact | Focused acceptance |
| --- | --- | --- |
| Adapter selection changes field rendering | `RenderDevice::RestoreDeviceObjects` sets the legacy Intel flag for every Intel DXGI adapter. DX9 sets it only for Intel 810/82810. On Iris Xe, `TMLeaf` skips objects 311–322. Meteor Storm and refinement use different blend or material paths. Native NVIDIA and AMD adapters also retain the default VGA ID. | Use the same adapter classification in both backends. Compare a leaf and an affected effect or refinement on Iris Xe. |
| Terrain stays missing after one failed texture load | `FrameRenderer11::EnvTexture` records an attempt before reading or uploading. With an empty view, expiry never clears the flag. `AddTile` then omits every tile requiring that texture until the mip setting or device changes. | Fail one load, restore the input, and verify the tile returns on the same device with unchanged settings. |
| A second device loss can close the client | `HandleDeviceLoss` returns the second error while recovery is pending. A failed reopen also returns directly. `CheckNativeFrame` posts `WM_CLOSE`. The field receipt induced one removal and the driver reported `S_OK`. | Inject another recoverable failure before the first successful present. Verify bounded recovery and continued input. |
| Hidden guild marks can retain the old device | `ReleaseDeviceResources` releases registered resources. Guild marks keep their shader resource views in `TextureManager` until lookup, eviction or shutdown. An unseen mark can hold the previous device after recovery. | Recover with an unseen cached mark. Verify release of its old view and redraw from its saved bitmap. |
| CI can pass with a broken native target | The Windows workflow builds the default DX9 target. The native build switch also omits the graphics comparison projects. The mounted combat runner and its result matcher exist only in ignored build output. | Compile the native target in CI, run a supported graphics regression, and keep the reusable combat matcher with the maintained tests. |

**STATICALLY VERIFIED.** The native executable and crash reporter match the SHA-256 values in the sun flare milestone.
Fresh PE inspection found no D3D9, D3DX9 or dgVoodoo import. The staged runtime contains those two binaries.
The native C++ path still writes DX9-indexed state arrays. Terrain, skins and inherited effect styles read them.
Remove each mirror only after its last consumer has explicit pass state.

**AUTOMATED TESTED.** An offline check found supported vertex layouts in all 1,871 local static mesh files.
All 1,597 skin mesh files passed the layout and index checks, including palette indices for 912,938 skinned vertices.
The archived field fixture recorded 96 base comparisons per adapter on Iris Xe and WARP.
Its sun occlusion case clears the full depth buffer and supplies its own pass state.
Partial occlusion through the game's `DrawSunFlare` remains unverified.

**CLIENT-TESTED, archived runs.** The stock PT field receipt lists D3D11 and DXGI among 129 loaded modules, with no legacy graphics DLL.
The combat probes produced 179 distinct image pairs per language. Maximum recorded skew was 15 ms in EN and 17 ms in PT.
Of 60 mounted damage rows with matching observer packets, 59 also have distinct server evidence.
In EN, the second native Thunderbolt calculated 322 damage and applied the target's remaining 206 HP. The kill log confirms it.
In PT, the ninth reported DX9 spell reused a server match. The corrected counts appear in [native mounted combat](#native-mounted-combat).
The four performance summaries match the original per-client frame percentiles and concurrent memory samples.
The localized stock interaction receipt covers 1024×768. Other window sizes have narrower interaction coverage. Physical driver loss remains unobserved.

### Native DX11 audit corrections

Classification: `MODERNIZACAO_COMPATIVEL`. This milestone addresses the five findings above.

| Finding | Change | Focused evidence |
| --- | --- | --- |
| Iris Xe classification | DXGI and DX9 classify the selected adapter by description and vendor. Both apply all six flags. DX11 refreshes them after each successful device open. | On Iris Xe, both adapters selected the same flags. Map leaf 311 produced 10,626 visible pixels per renderer with zero mean RGB error. Rotated inventory refinement produced 10,344 pixels per renderer with mean RGB error 0.055 on a 0–255 scale. |
| Missing terrain texture | Cache successful uploads. Retry the loader after one second per texture. The file layer caches missing paths for five seconds. | WARP rejected an unreadable source and invalid texture bytes, then drew the recovered green tile on the same device with the same mip setting. The test crosses the 32-bit clock wrap. |
| Repeated device loss | Defer up to three reopen attempts by 250, 500 and 750 ms. A successful present restores the retry budget. Preserve terminal errors. | The recovery regression covers two device losses, a failed reopen, retry exhaustion and a new budget after presentation. |
| Hidden guild emblem | Keep the validated bitmap in its guild slot. Register its GPU view with the same device owner as font and mesh caches. Eviction clears the slot. | The DXGI fixture released an unseen guild view before device close and rebuilt it on the new device from the retained bitmap. |
| Native build and evidence gates | CI builds each renderer in a separate Windows job. The native entry point builds both graphics fixtures, runs the offscreen WARP gate and tests the mounted combat matcher. | The matcher requires distinct server and observer events. It also accepts a lethal spell with positive applied damage. Reconciliation of the archived PT and EN streams returned 59 hits. |

**STATICALLY VERIFIED.** Terrain, static meshes, equipment, skin and inherited effects now receive the world anisotropy setting directly.
The native target no longer writes or reads the eight-stage DX9 sampler cache. The DX9 reference keeps its sampler API.
At this milestone, both state arrays still had native consumers. The later
[foliage change](#foliage-alpha-per-draw) removes the native texture-stage array.

**AUTOMATED TESTED.** All 96 base comparisons passed on Iris Xe. The additional leaf comparison uses the shipped `lf010101` mesh and texture at a fixed pose and the original DX9 leaf shader.
The DX9 reference uses hardware vertex processing for that draw. Software vertex processing rejected the shader's unused blend-weight declaration on Iris Xe.
The historical mounted combat run built one probe per renderer. Its matcher is
in [the local archive](../../references/client748/dx9-retired/final-test-and-asset-retirement.zip).
The active [probe build](../../SOURCE/CLIENT/TMProject748/tests/Build-MountedCombatProbe.ps1)
and [runner](../../SOURCE/CLIENT/TMProject748/tests/Invoke-MountedCombatProbe.ps1) exercise native DX11.
Build the probe under `build/temporary/client-build/mounted-probes/native/`.
The instrumented executable requires separate launch approval.
Use an isolated loopback arena with `gameplay_log=verbose`.
Stage the same probe in separate rider and observer directories.
Select the same language and two distinct disposable mounted accounts.
Supply their shared test password through `WYD_QA_RENDER_PASSWORD` at runtime.

Pass `-RiderStage`, `-ObserverStage`, `-RiderAccount`, `-ObserverAccount`,
`-Language`, `-ArenaProcessId`, `-ServerLog` and a new `-OutputDirectory`.
Use PowerShell 7.4 or later. The runner records both launches in
`session.json` and isolates the new arena log bytes. Only verified
physical and spell damage for both riders produces `matched.tsv`.
Run `Test-MountedCombatWorkflow.ps1` beside the runner for offline fixtures.

**CLIENT-TESTED.** On Iris Xe, the PT recovery probe received two consecutive `DXGI_ERROR_DEVICE_REMOVED` results before its next successful present.
It presented again at 1024×768 in the same window. It accepted inventory input and captured the field afterwards. The server recorded one login, one field entry and no disconnect during recovery.
Both failures were injected at presentation. The physical driver reported `S_OK` for both.
In a new EN Fire Tiger run, each client produced eight physical hits and eight spell hits with positive damage confirmed by the server and the other client.
The new PT Unicorn run used both probes built from the maintained sources. DX9 confirmed eight physical and six spell hits. Native DX11 confirmed eight physical and five spell hits.
The isolated PostgreSQL equipment records identified Fire Tiger (2379) and Unicorn (2381) on both account pairs. Each counted outgoing packet also reported a mounted attacker.
The native probe loaded D3D11 and DXGI. The captured module list contained no D3D9, D3DX9 or dgVoodoo DLL.
Keep the candidate in beta. A physical driver loss and execution of the updated workflow on a hosted Windows runner remain pending.

Both local Release builds passed `Build-Client.ps1 -NoDeploy`. The native build also passed the offscreen WARP gate and both combat matcher regressions.
PE inspection of the stock native executable and its crash reporter found no D3D9, D3DX9 or dgVoodoo import.
Local receipts are under `build/temporary/client-build/dx11/port-audit-fixes/`. The PT recovery screenshots and module list are under `field-recovery/audit-double-PT/` in the same DX11 build tree.

| Artifact and evidence | SHA-256 |
| --- | --- |
| Stock native DX11 client, build and PE inspection | `1157A22E6D58CFDCE4377FB90B056F553E1D88A384D0B3027BD0D7F250EF5342` |
| Native build crash reporter, PE inspection | `D4048C65827468BDBD989EC6D467A88B3AE97726632DB894D42AC7DB575B04DF` |
| Stock DX9 reference build | `D14A4805EC1A17DAF64648A79A6D8D3610D609CC129817A5A7AE0F5E4F3599C3` |
| Field comparison fixture, Iris Xe leaf and guild emblem | `C464163E2F1CA01C537E9E1679D3456990A9DEE1CA9E4D933006A121C8830BB4` |
| Offscreen WARP fixture, final native build gate | `D91FD7645C3241ED6A3B30AFF0F51178682EE3EB06F028964C98E29D10182CA6` |
| Native probe, PT double loss and EN mounted combat | `5C900FA3D5404C9575F524EC12EFD48CBCB3A1A66DC49BFE28FCCC32B7D35CE0` |
| DX9 probe, EN mounted combat | `0D55E6CFC1A9DEEBE115ACFE15BE7D1AE6D1D8578C4C75470BAACE6C04FD59F4` |
| Native probe, PT mounted combat | `DA56B217E313ABE32BE927A8391D75173D3B32789729492664B5606076683997` |
| DX9 probe, PT mounted combat | `7FA1916092EAFD59F14E20598334D8DE0A4C420E94517BBBB223E52CB357255C` |

### Native DX11 final audit

Reviewed the working tree on `main` at `fbdd88b6` on 2026-11-27. Keep the candidate in beta.
The five earlier corrections were present. Two focused graphics probes exposed additional rendering defects.
See the [corrections and current results](#final-dx11-audit-corrections) for all four findings.

| Priority | Finding and evidence | Focused acceptance |
| --- | --- | --- |
| P2 | **Static object fade on NVIDIA.** For a fading object with an opaque first material, DX9 uses the adapter-specific alpha reference. DX11 always uses `0xdd`. On Iris Xe, a fixture selected the NVIDIA ID 1 reference state, applied half opacity and drew `win001.wys` from object 1874. DX9 drew 89,862 pixels and DX11 drew zero. | Use the reference threshold for the active adapter and material. Exercise the fade at intermediate opacity in both adapter branches. A physical NVIDIA run remains pending. |
| P2 | **Partial minimap survives a repaired tile.** The renderer caches the atlas when any tile succeeds. A probe linked to the stock renderer supplied one unreadable tile, restored it, called the cache eviction path and requested the same nine IDs. On the native 512×512 atlas, the region still contained zero colored pixels. Changing an unrelated tile ID forced recomposition and restored all 16,384 pixels. | Repair an expected tile and recover the same region on the same device and map. Keep retries bounded. |
| P2 | **Combat receipts can match another session.** Probe files append by process ID. The matcher estimates a clock offset from the hits. In a negative control, native EN client streams from November 26 matched three November 27 server events, including physical and spell damage. The DX9 side rejected this mixed-date run. | Isolate streams per launch and validate their time window independently of damage. Reject cross-session input for either backend. |
| P3 | **The native client ignores the 7.48 `[DXT] 1` setting.** The DX9 texture loader expands compressed models when this setting disables DXT. Native startup skips the setting and the native loader keeps a supported compressed format. Existing gates cover the default compressed path. The effect on image quality with the alternate setting remains unmeasured. | Exercise one shipped compressed model in both modes. Record an explicit compatibility decision or honor the selected format. |

**STATICALLY VERIFIED.** The stock DX11 executable and crash reporter match the SHA-256 values in [audit corrections](#native-dx11-audit-corrections).
Probe sources, metrics and logs are under `build/temporary/client-build/dx11/final-audit/`.
The fade probe SHA-256 is `F735EB1DF7A4BF4608D0E649BCBB00A8E43CFDCCA7ED9338DC2B90A92DA7CC8F`. The minimap probe SHA-256 is `744AF940D0D14F222A46319ED2AF4970D56968C5ED9CC966E2A9D56F37938016`.

**AUTOMATED TESTED.** The negative control concerns the validation tool. Independent checks of the actual November 27 streams found one field entry in each, a distinct observer receipt per hit and a distinct server event within two seconds of the boot-clock timestamp. All 32 EN and 27 PT hits remain supported.
The terrain probe opened an absent file through the production loader, restored it immediately and retried on the same device. The file cache suppressed the read at 1.1 seconds. The texture uploaded at 5.15 seconds.

**CLIENT-TESTED, prior run.** The PT receipt shows two induced presentation failures and a successful present in the same window. Physical driver loss, partial sun occlusion in game and the hosted Windows workflow remain pending.

### Final DX11 audit corrections

The following results supersede the four open findings in the [final audit](#native-dx11-final-audit).
Classification: `MODERNIZACAO_COMPATIVEL`. Keep the separate 7.48.118 candidate in beta.

| Finding | Correction and focused evidence |
| --- | --- |
| Static object fade | Use the active adapter and display depth for the fade reference. Object cutout still takes precedence. At half opacity, object 1874 produced 89,862 active pixels in both renderers on Iris Xe. The simulated NVIDIA and default branches had zero mean RGB error. |
| Minimap size and missing tiles | Both native 7.48 branches in `FUN_0044ca65` set the expanded map to 400 × 400 layout units. Removed the viewport cap. Tests cover both HUD layouts at four viewport sizes. On Iris Xe, a repaired tile matched all 16,384 reference pixels on the same device and map. The first tile stayed visible. The cache waited one second, then read only the missing tile. |
| Combat receipts | Each client creates an exclusive receipt with its launch token. The runner records UTC and Windows uptime independently of damage. Reconciliation checks the account, field actor, receipt window and distinct observer and server events. Negative controls reject stale dates, substituted streams, duplicate field entries and mismatched actors. Historical receipts retain their original evidence classification. |
| `[DXT] 1` | Honor the launcher setting when uploading UI, terrain, model and effect DDS textures. Iris Xe and WARP compared four stored mip levels of `aabarrack.wys` and `win012.wys` with compression enabled and disabled. Opaque RGB and cutout RGBA matched at every pixel. |

**AUTOMATED TESTED.** Both Release/Win32 builds passed `-NoDeploy`, architecture, socket and crash capture checks.
The field comparison and texture upload tests passed on Iris Xe and WARP. WARP's half-opacity mean RGB error was 0.158 on a 0–255 scale.
The stock-renderer probe restored 16,384 colored pixels after repairing a tile file and waiting 1.1 seconds. It retained the same nine IDs and device.

**CLIENT-TESTED.** The PT clients opened and closed both map sizes in the loopback field with `[DXT] 1`.
At 1024 × 768 and automatic UI scale 1.25, the expanded square occupied 500 × 500 pixels, starting at (262, 134) in both captures.
The mounted PT run confirmed eight physical and eight spell hits per client. EN confirmed eight physical and seven spell hits per client.
All 62 hits had positive damage, a distinct server event and a distinct observer receipt. Both module checks passed in each language.
Substituting the PT stream into the EN run failed for each backend. Moving the host clock anchor by one day confirmed zero hits.

Evidence is under `build/temporary/client-build/dx11/final-audit-fixes/`. The stock builds, map captures and combat runs use the following binaries.

| Executable | SHA-256 |
| --- | --- |
| Stock DX11 | `423A07E6EC14BF6C5D62E2D0DAF9DAED773CBBDEBAD1384CB11F1E2C6D3CD256` |
| Stock DX9 | `5ED587F9912546A8E49B1339FC6A223CBFA8A0A2EC3AE6B1735A7A4E4BDB25DA` |
| DX11 map capture probe | `732ACA12237A6FE17908FE9D87460A7E2AA8D19F2E8ECEBACBFC2EA8D008E14C` |
| DX9 map capture probe | `5061573C5D18CDA77AE14416B45BDE1525767712C23FC27DDF6DB6D6C8E16292` |
| DX11 mounted combat probe | `FC192423B7D3BD8AF98C7F7953DB615FA8ED3533F1BCEAC2340D7814C8AB3BC8` |
| DX9 mounted combat probe | `0B4836B4C362D956FDEFACFB039F48D2BE5EA067D91DE46CFDDD47BBD414201D` |
| Field scene regression | `8DDD6D56BF138D7372FE44BDA3275D5F0C22BE8FFB7C8C5F819FA6DBDEE50DBF` |
| Texture upload regression | `670C596089B1495ADA474C01F30492CF365EC25BC3919DEB9B292108406BB2B4` |
| Stock-renderer atlas probe | `9E7806B5C54D291D7B87139E282F24E510761C7E8033CE34C7A6671479B3515C` |

Physical NVIDIA fade, physical device loss, partial sun occlusion in game and the hosted Windows workflow remain pending.

### Independent audit follow-up — 2026-11-28

The final 133-ID review found two new regressions outside the source-audit
IDs. The supplied 7.48 screenshots show a TransKnight two-handed weapon held
from one hand and a Foema Divine Fury weapon without the expected weapon grip.
`TMHumanAppearance.cpp` now keeps the catalog-driven posture when the empty
hand model is unavailable and uses a neutral swing length until that model
loads. The focused architecture regression covers the no-early-return path.

This is recorded as `REG-001` in the [bug register](../bug-register.md#independent-final-audit--2026-11-28).
The focused architecture check passed.

The same review recorded `REG-002` for Guardian Cannon. The client skill-97
path now returns without entering `GetItemFromGround` when no item-746 cannon
exists on the player tile. The authoritative server still checks
`groundCannonAt`. The correction is `AUTOMATED TESTED` by the client source
contract and the focused Go cannon suite. See the
[owner's gameplay confirmation](../bug-register.md#regression-correction-evidence--2026-11-28).

The correction builds passed with native DX11 client SHA-256
`01E568978546A268F60834135D63FE62081C2BACA7A5314B2B028BC30647ED4A` and DX9
reference SHA-256
`C47556D9A8F2DA7CA8EADDB53AB0FD52BE67F6A7E146E80FE6B12C9CB4E42CA1`.

**AUTOMATED TESTED.** The subsequent CS-078 correction shares the effect mip policy.
Fire01 used one level at quality 0 and 9 and four levels at quality 10 and 30.
The probe used DX9 HAL on Iris Xe and DX11 WARP. Compare the receding effect
at both settings in game. See the [audit evidence](../bug-register.md#audio-and-render-resource-evidence).

### Native texture stage removal

**STATICALLY VERIFIED.** Classification `MODERNIZACAO_COMPATIVEL`.
The native build removed the DX9 texture stage cache and setter. This build
used a shared alpha flag. The [per-draw change](#foliage-alpha-per-draw)
replaces that flag. The reference build keeps its DX9 calls. This milestone
also removed unused shader capability and buffer fields.

**AUTOMATED TESTED.** The 7.48 leaf 311 fixture draws full opacity, half
opacity and full opacity again against DX9. Iris Xe matched all three frames,
with 10,626, 9,537 and 10,626 active pixels in each renderer and zero mean
RGB error. WARP passed with mean RGB errors of 0.180, 0.123 and 0.180 on a
0–255 scale. Both backends reproduced their initial frame after the fade.

The Release/Win32 DX11 and DX9 builds passed with `-NoDeploy`. Architecture,
socket, crash capture, WARP rendering and combat receipt gates passed.
Compiler logs show `d3d9types.h` for shared types. The native build excludes
the DX9 COM interface header and texture state cache.

**CLIENT-TESTED.** The unmodified PT candidate entered the local field on
Iris Xe and exited. The staged package contained the client and crash reporter.
Both PE import tables exclude D3D9, D3DX9 and dgVoodoo. The field process
loaded Windows D3D11, DXGI and D3DCOMPILER_47. Its module list contains
no D3D9, D3DX9 or dgVoodoo. Evidence is under `build/temporary/client-build/dx11/native-calls/`.

| Artifact | SHA-256 |
| --- | --- |
| Native DX11 client | `B23BAC8AD1597781F5F3AAB4AD7CD050F06ACA76EF7C0C1B0B5D46FA7E649ACB` |
| DX9 reference | `38A69013FF362A89E849D8EF356359FC6E6F41223B597A24033012412C2B6295` |
| Crash reporter | `D4048C65827468BDBD989EC6D467A88B3AE97726632DB894D42AC7DB575B04DF` |
| Field scene regression | `CEB4F9789E442014AC030454889D1B4DA9C2768E23551AD1EF36D120008BFC4B` |

### Foliage alpha per draw

**STATICALLY VERIFIED.** Classification `MODERNIZACAO_COMPATIVEL`.
The native target excludes `m_dwTextureStageStateList` and
`SetTextureStageState`. The DX9 reference still builds both. The leaf
passes its alpha modulation mode to the skin draw. Equipment, weather
and effects set their own alpha modes.
The common distance policy retains the 20-unit fade start, 28-unit fade
end and 30-unit cull distance.

**AUTOMATED TESTED.** Compare shipped leaf 311 at full opacity, half
opacity and full opacity again. Iris Xe matches DX9 exactly in each
frame, with 10,626, 9,537 and 10,626 active pixels per renderer. WARP's
mean RGB error is 0.180, 0.123 and 0.180 on a 0–255 scale. Each backend
reproduces its initial frame after the fade. This is a fixed-pose
rendering comparison with the shipped mesh and texture.
Both Release/Win32 builds passed with `-NoDeploy`. Architecture, socket,
crash capture, native WARP and combat receipt gates passed.

**CLIENT-TESTED.** The stock PT build entered the isolated loopback field.
Its 129 loaded modules included Windows D3D11, DXGI and D3DCompiler 47.
The stage contains only the game and its crash reporter as executable files.
Their current hashes match the field receipt. PE inspection found D3D11
and D3DCompiler 47 imports in the game and no D3D imports in the reporter.
Both import tables, the package and the field module list exclude D3D9,
D3DX9 and dgVoodoo. The PT run verifies package startup and field entry.
Keep test logs, hashes, module lists and import reports under
`build/temporary/client-build/dx11/native-calls-followup/`.

| Artifact | SHA-256 |
| --- | --- |
| Stock native DX11 client | `BCF2406FFBDB75313DAC90984439E83B58B2ACDCCBA0BA4326EEC681F3ABD3B4` |
| Stock DX9 reference | `950409D443C52E34AA9328AC3B74974D0F0146CCB40FA07AC00A620FC74066FB` |
| Crash reporter | `D4048C65827468BDBD989EC6D467A88B3AE97726632DB894D42AC7DB575B04DF` |
| Field scene regression | `21708C69B909337F4F047FE2D95AA96F0E3B6C80DC20E1E619F902B2FE854790` |

**Closeout verification, 2026-11-27.** The texture stage cache and setter
are DX9 reference code. The native compiler dependency log shows
`d3d9types.h` for shared types. It excludes `d3d9.h`, `RenderStateCache.h`
and `Sprite9.h`. The native leaf draw passes its alpha mode with the draw
parameters.

**AUTOMATED TESTED.** The expanded leaf regression uses the production
diffuse alpha input and independent DX9 reference samples. At the 28-unit
fade end and at a sample between 28 and 30 units, both renderers leave
the background RGB untouched. Returning to 20 units reproduces the initial
frame. Iris Xe measured zero mean RGB error in all five comparisons. WARP
measured at most 0.180 on a 0–255 scale. Both adapters passed the 96 base
scene comparisons. The native Release/Win32 `-NoDeploy` build and its
architecture, socket, crash capture, WARP and combat receipt gates passed.
The new field regression SHA-256 is
`43480B405F930651A16DCAF119CF55EA485AFB6AF995A412038C2B7C107BE531`.

**CLIENT-TESTED.** The recorded PT run reached the loopback field at 16:14
local time. The staged client and reporter match the hashes above. PE
inspection confirms no legacy graphics imports in either file. The
129 loaded modules included D3D11, DXGI and D3DCompiler 47, with no D3D9,
D3DX9 or dgVoodoo. Keep this run's imports, module inventory and server
receipt under `build/temporary/client-build/dx11/texture-stage-closeout/`.

**Current artifact verification.** The Release/Win32 game and crash reporter
match the two binaries in the recorded PT stage by SHA-256. A fresh
`dumpbin /imports` check found `d3d11.dll` and `D3DCOMPILER_47.dll` in the
native game. The reporter has no graphics imports. The DX9 reference
imports `d3d9.dll` and provides a positive control.
The archived field inventory names the matching executable and lists 129
modules. It includes system D3D11, DXGI and D3DCompiler 47. The imports,
staged binaries and field inventory contain no D3D9, D3DX9 or dgVoodoo.
The current foliage test binary matches the expanded regression hash.
The fixed-pose comparison proves the fade result. The field receipt proves
PT startup and field entry for the same game binary.

### Remaining DX11 port work

This checklist predates the [native build gates](#native-build-and-package-verification).

- Replace the native render state array with explicit draw parameters. Move
  terrain, sky, water, static objects, skins, equipment and effects in
  focused batches. Remove the native `SetRenderState` branch and
  `m_dwRenderStateList` after the last consumer moves.
  Leaf, fish, butterfly, and ship skins now pass explicit DX11 state.
- Replace native uses of DX9 material, light, viewport and FVF definitions.
  Preserve vertex layouts, asset formats and the DX9 comparison build.
- Verify static-object fade on physical NVIDIA hardware and partial sun
  occlusion in the live field. Physical device loss remains unobserved.
  The earlier field receipt covers controlled recovery.
- Run the hosted Windows gate. Check package contents, PE imports and field
  modules for the final build. Repeat EN/PT, combat and performance checks
  for affected paths. Keep the candidate in beta until the gates pass.

### Mounted combat comparison (2026-11-26)

This historical run uses dgVoodoo. See [native mounted combat](#native-mounted-combat)
for the current renderer.

- **STATICALLY VERIFIED**. The playable Win32 7.48.118 candidate uses the
  Direct3D 9 renderer through dgVoodoo with Direct3D 11 feature level 11_0.
  The live candidate loaded the candidate-local `D3D9.dll` and system
  `D3D11.dll`. The DX9 reference used the system Direct3D 9 implementation.
- **AUTOMATED TESTED**. The standard DX9 target built with
  `Build-Client.ps1 -NoDeploy`. The separate DX11 compatibility target built
  through the solution with `WydDx11Compatibility=true`.
- **CLIENT-TESTED**. Use two real 7.48 clients and a loopback WYD-Go server
  with isolated PostgreSQL. Equip Foemas with a Cutter Staff (893) and a
  Fire Tiger (2379) in EN or a Unicorn (2381) in PT. Fight a War Boar outside
  Azran at (2476,1763). Increase the test creature's HP in the local copy
  to let both riders attack. Keep normal skill, targeting, and damage rules.
  Count positive server hit results while mounted. Match attacker, target,
  skill and damage to the result received separately by the observer.

| Mount and language | Confirmed DX9 damage packets | Confirmed DX11 damage packets | Paired frames |
| --- | ---: | ---: | ---: |
| Fire Tiger, EN | 20, including 7 physical | 21, including 8 physical | 180 |
| Unicorn, PT | 25, including 7 physical | 25, including 8 physical | 174 |

The table covers the mixed rounds. The PT Magic Arrow repeat adds 18 paired
spell samples, for a total of 372 paired samples across both languages.

- The Unicorn took part in both directions of combat. The riders received
  38 damaging monster hits in DX9 and 11 in DX11. Their physical attacks
  dealt 469–506 in DX9 and 460–506 in DX11.
- Sample the 1024×768 back buffer at 90 ms target intervals for up to
  1.53 seconds after the first authoritative result. Use the same camera
  preset with different rider positions and live effects. Keep actual capture
  times in the manifest. The greatest difference between paired sample times
  was 64 ms. The totals include 18 HUD pairs per language.
- The following PT sequences show the listed visuals in both renderers. The
  positions and overlap of concurrent effects vary through the fight.

| Unicorn, PT | Paired samples | Confirmed damage hits DX9 / DX11 | Observed in both |
| --- | ---: | ---: | --- |
| Physical attack | 13 | 7 / 8 | Mounted swing and damage text |
| Fire | 18 | 2 / 2 | Fire impact |
| Thunderbolt | 18 | 11 / 11 | Lightning strike |
| Ice Spear | 17 | 2 / 2 | Blue impact |
| Meteor Storm | 18 | 2 / 2 | Meteor trail and ground ring |
| Heal | 18 | — | Blue `+200` |
| Lightning Storm | 18 | — | Gold buff effect |
| Haste | 18 | — | Haste effect |
| Magic Shield | 18 | — | Shield effect |
| Magic Arrow repeat | 18 | 1 / 1 | Purple impact and damage text |

- Repeat Magic Arrow separately with the Unicorn in PT. Cast it first to
  avoid the physical attack cadence in the mixed round. The observer
  confirmed all four Magic Arrow hits per renderer. Damage ranged from
  213 to 258 in DX9 and from 220 to 256 in DX11. Repeat with one rider
  at a time and Magic Arrow as the only learned spell. Compare 18 further
  pairs at identical logged timestamps. Both show the purple impact and
  damage text. The server returned 258 damage in DX9 and 252 in DX11.
  In that repeat, the white flash appears at 94 and 187 ms in DX9 and at
  281 ms in DX11. The first incoming War Boar hit also shifts from 31 to
  156 ms. A similar white streak appears before the first cast in the
  dgVoodoo HUD capture, 141 ms after an incoming hit. See the subsequent
  [native isolation](#native-magic-arrow-isolation) for the two events.
- Both clients show the Unicorn model and the localized PT field HUD
  with `Equipamento`, `Grupo`, and `Modo Correr`. The equipment title text
  has the same bright pixel count within each language. In EN, orange Fire Tiger
  flames appear on the local and remote mount in both renderers.
  HP/MP strips remain solid during the sampled combat.
- Keep local full-size images, contact sheets, `frame-pairs.tsv`,
  packet logs, `frame-timing.tsv`, `confirmed-hits.tsv`, and `sha256.txt` under
  `build/temporary/client-build/dx11/gameplay/evidence/spell-frames/`.

| Run | Instrumented executable SHA-256 |
| --- | --- |
| Mixed rounds, DX9 | `42b08b5a6810781dcbee658ff276052c05d682b345ae25cf2999fb15cfb3f8d6` |
| Mixed rounds, DX11 | `5803bf002408a7216658b036b7305882ef3a8b70dc60a5a82191277ce51fb0b5` |
| Magic Arrow repeat, DX9 | `c2f0f8ec05326328ded0dca8cbad7270d0311f33e8dceddeaacd1fb32d664fad` |
| Magic Arrow repeat, DX11 | `af02906805c45225c6ede0d058323ea5f0fc1446b04554b507b8a9caa1aaff73` |
| Local game server | `05b4bc5995c9fa0fa79e06440ffbb0a423dc72c5f3ee4a0c66f76c0868472c54` |

- See the [native game-device milestone](#native-device-without-direct3d-9-2026-11-26)
  and [native performance comparison](#native-field-transitions-and-performance)
  for subsequent results. Complete the remaining native visual acceptance.

## Frame brightness

DX9 and native DX11 apply the brightness setting to each back buffer before
presentation. A setting of 50 skips the draw. Other settings multiply RGB by
the setting divided by 50, with saturation and unchanged alpha. Game captures
keep the pixels before this draw. The renderers do not alter the display ramp.
See [CS-006 and its validation](../bug-register.md#frame-brightness-evidence).

## Validation states

- AUTOMATED TESTED: `ClientSettingsTests`, `PerfTraceTests`,
  `WeatherPacketTests`, `LightingProfileTests`, `GroundNeighborPolicyTests`,
  `FieldCachePolicyTests`, `RuntimeAssetLimitsTests`, updated
  `SceneDisconnectContractTests`; WYD-Go `weather_test.go`, the full Go suite
  and vet.
- CLIENT-TESTED: light profile with five clients and the server-selection
  scene (anisotropy and the cache code path at startup).
- CLIENT-TESTED 2026-10-07 (local server, test account): login, character
  creation and selection, field HUD, status labels, message box and panel,
  minimap at 800x600 and 1024x768 with `UIScale=Auto`.
- Pending real play: field crossings and corners (cache and corner policy),
  weather changes and damage in game, lighting tuning, accumulation (item 6).
## 2026-11-28 native DX11 source split checkpoint

The active client source is under `SOURCE/CLIENT/`. Build intermediates and
graphics evidence use `build/temporary/client-build/`. The Release candidate
was rebuilt after replacing the active `D3DX*` math surface with renderer-owned
`Wyd*` types and functions.

- Executable: `build/temporary/client-build/TMProject748/Release/WYD.exe`
- SHA-256: `C26AB82517108607859807A18112B621E189289331824C3417D2F1C16378B9DB`
- Crash reporter SHA-256: `20B112EE33883145C98433AF9AD97BB64D43506A8A9D07AD0588172846F2B16C`
- Imports: `d3d11.dll` and `D3DCOMPILER_47.dll`; no `d3d9.dll`, `D3DX9`, or dgVoodoo module
- ArchitectureTests: `3,200,040 checks PASS`
- Native client build: `MSBuild Release|Win32 PASS`
- Premium no-life mount HUD regression: `CoreDataSafetyTests` and
  `FieldSceneSafetyTests` pass. The native UI keeps the bar visible and the
  HUD projection is `1/1` for premium IDs with no `EF_MOUNTHP`.
- Server validation: `go test ./...` and `go vet ./...` pass from `SOURCE/SERVER/`

The runtime import boundary is DX11-only. Legacy D3D9 headers and the old
DX9 comparison projects remain the next source-removal boundary. Gameplay
acceptance and the final dependency sweep remain pending.

### Native runtime branch removal

Classification `MODERNIZACAO_COMPATIVEL`. The client now compiles the DX11
paths directly. The change removes the inactive DX9 renderer, device enumeration
and shader loader branches, and the DX9 PerfTrace hooks and build configuration.
The native target retains its frame, resource, drawing and presentation paths.

- STATICALLY VERIFIED: the runtime branch selection was removed from 66 files.
  The local historical archive at
  `references/client748/dx9-retired/runtime-branches.zip` records the original
  paths, sizes, modification dates and files for this removal.
  The standalone DX9 dye device test is in `texture-stage-device-test.zip`
  in the same directory.
- STATICALLY VERIFIED: the Release executable imports `d3d11.dll` and
  `D3DCOMPILER_47.dll`. The PE scan found zero D3D9, D3DX or dgVoodoo imports
  in the executable or crash reporter.
- AUTOMATED TESTED: `ArchitectureTests.exe` passed 3,200,022 checks.
  Rendering checks now exercise source contracts for DX11 frame ownership,
  recovery, mesh publication, effect state, inventory tint and font masks.
  `SocketReceiveTests.exe` passed 295 checks and `CrashCaptureTests.exe` passed
  151. `D3D11RenderTests.exe` passed on WARP and Intel Iris Xe. The three
  mounted-combat receipt tests passed.
- AUTOMATED TESTED: the Release `-NoDeploy` build passed.
  `WYD.exe` SHA-256 is
  `C0AAAEB6AF564E72CCAC68DA21B3E2337FE884828707A3CBC104BAC566A01687`.
  `WydCrashReporter.dll` SHA-256 is
  `9F4AEE7E9D2365EEEEF1589970C8737E5DD3BCBAD832A366DD43875BF3B6C7C5`.
  The build log, hardware renderer log and PE import report are under
  `build/temporary/client-build/`.
- CLIENT-TESTED: see the [owner's premium mount bar confirmation](../bug-register.md#regression-correction-evidence--2026-11-28).
  Acceptance of this executable hash in game remains pending.
- The field comparison and DX9 test helpers were retired in the
  [next checkpoint](#native-build-and-package-verification).

### Native build and package verification

The original `tmproject/` and `wydgo748/` roots moved to
`SOURCE/CLIENT/` and `SOURCE/SERVER/`. Client build outputs use
`build/temporary/client-build/`. Verified archives and manifests use
`RELEASE/CLIENT/` and `RELEASE/SERVER/`. The baseline inventory and Git
state are in `build/dx11-reorg-20261128/`.

- **STATICALLY VERIFIED.** Retired the compatibility switches, DX9 library
  and SDK inputs, sprite and texture upload helpers, effect-state fixtures,
  comparison gates and shader bytecode. See the
  [local archive inventories](../../references/client748/dx9-retired/README.md)
  for the complete preserved file list and reasons. The build now uses
  the native field scene and leaves package creation to the release procedure.
- **AUTOMATED TESTED.** The clean Release build passed after correction of
  the packed equipment source test signature. Architecture, socket and crash
  capture passed 3,195,690, 295 and 151 checks. The renderer and field
  scene gates passed on WARP. The native field gate checks terrain, animated
  actors, foliage fade, HUD, device recovery and effects.
- **STATICALLY VERIFIED.** The PE scan matched the archive's client and
  reporter hashes. The client imports `d3d11.dll`. The seven inspected PE
  files include the renderer and field tests, launcher, language extension
  and signed runtime installer. The scan found no D3D9, D3DX9 or dgVoodoo
  imports. See `pe-imports.json` and `client-release-validated.log` under
  `build/dx11-reorg-20261128/`.
- **AUTOMATED TESTED and STATICALLY VERIFIED.** The Debug x86 solution built
  the game and crash reporter. PE inspection confirmed x86, a D3D11 import
  in the game, and no D3D9, D3DX, or dgVoodoo imports in either binary.
  See `pe-imports-debug.json` for both hashes. MSBuild Debug Clean removed
  197,100,459 logical bytes without changing the Release game hash.
- **AUTOMATED TESTED.** The local client ZIP verified 8,489 entries, including
  EN/PT assets and the signed x86 runtime. See the
  [Linux server package verification](../build-and-integration.md#linux-server-package-verification)
  for the matching local server package.
- **AUTOMATED TESTED.** The full-client packager checks all five distributed
  PE files with `dumpbin`. A test package matched the 8,489 release payload
  paths, sizes, and SHA-256 digests. Five simulated cases failed before
  archive creation. They cover D3D9, D3DX9, dgVoodoo, a missing D3D11 import,
  and invalid PE data. See `package-native-pe-gate.json` in
  `build/dx11-reorg-20261128/`. The test package was removed.

| Local artifact | SHA-256 |
| --- | --- |
| `WYD.exe` | `D8A74B955EB825D55BE9C88E9F71201CD89E010890905B40265CEEC8509358A9` |
| `WydCrashReporter.dll` | `187A5807E0B04F5DE5E473A64ACBC8D9B0A3345D6C5BA11CA50DB8341A3532EC` |
| `WYD-client-native-748118-dx11-beta.zip` | `5882C79E5159DB3FAE11CDCC805DA0A136CCE025F5A24E5007C1D66D1A33FE71` |

**CLIENT-TESTED.** The [owner's confirmation](../bug-register.md#regression-correction-evidence--2026-11-28)
covers the reported regressions. Inspect the modules of this candidate in a
running game before final acceptance.

**LOCAL INSTALLATION VERIFIED.** On 2026-11-28, the owner authorized
installation of the game and crash reporter in `SOURCE/CLIENT/client748/`.
Both installed hashes match the table above. The previous pair and receipt
are under the ignored `client748/.wyd-install/` directory. The launcher
configuration keeps feed revision `48117`. Gameplay testing is pending.

The isolated acceptance directory is
`build/temporary/client-build/dx11/package-module-acceptance/`. All 8,489
extracted files match the local package manifest. The separate
`serverlist.local.bin` points the game channels to `127.0.0.1:55996`.
The Windows test server and account tool built under
`build/temporary/module-acceptance-server/game/` beside 1,078 inputs
extracted from the verified server archive. The configuration uses the
loopback listener and a separate database URL variable. See
`module-acceptance-server.json` in the build receipts for the binary hashes.
The field module check awaits authorization to start the local test session.

The verified capture archive preserves 160 files as 80 unique entries.
The retired capture inventory is under `build/dx11-reorg-20261128/`.
The tool policy rejected removal of the following generated files.

| Leftover location | Files | Logical bytes |
| --- | ---: | ---: |
| `build/temporary/client-build/dx11/field-scene-gate/` and `fairy-regression-gate/` | 160 | 272,661,406 |
| `build/deploy/wyd-deploy-dx11-reorg-20261128/` payload `release/` and duplicate `release.tar.gz` | 7,766 | 118,488,228 |
| [Previous portal output](../build-and-integration.md#linux-server-package-verification) | 3,343 | 9,568,699 |

The 400,718,333 logical bytes listed above remain on disk.
`SOURCE/CLIENT/client748/` also contains the owner's installed game and
crash reporter. Keep this candidate in beta until the final cleanup and
loaded-module check pass.

### Client resource cleanup intervals

Check the elapsed unsigned `timeGetTime()` value before a sweep. Wait 900 ms
for texture sweeps and 1,200 ms for common mesh sweeps. Compute each entry's
age from its last use. Keep entries whose age equals their lifetime.
