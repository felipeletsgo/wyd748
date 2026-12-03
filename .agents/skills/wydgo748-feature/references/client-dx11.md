# Native Direct3D 11 client and launcher contracts

Use this reference for C++ client rendering, platform state, build targets, and
launcher changes under `SOURCE/CLIENT/`. Working rules live only in
[AGENTS.md](../../../../AGENTS.md). See [client UI](client-ui-748.md) for
legacy 7.48 layouts and [performance and visuals](../../../../DOCS/client/performance-and-visuals-plan.md)
for dated capture evidence.

## Active client layout

- `SOURCE/CLIENT/TMProject748/`: native Direct3D 11 x86 game client and tests.
- `SOURCE/CLIENT/NativeLauncher/`: active launcher language extension (`WYDLauncherLanguage.dll`) and unit tests. `SOURCE/CLIENT/WYDLauncher/` is retired.
- `SOURCE/CLIENT/client748/`: runtime data and assets.
- `SOURCE/CLIENT/TMProject748/Dependencies/DirectXTex/` and `WebView2/`: pinned third-party dependencies bootstrapped by version and checksum.
- `build/temporary/client-build/`: all client build intermediates, executables, tests, and WARP evidence.

Keep Direct3D 9, D3DX, and dgVoodoo completely out of active source, build
scripts, launchers, and distributions. Preserve legacy Direct3D 9 files only
under `references/`.

## Legacy render-state translation

- Match exact Windows SDK numeric values for every translated legacy render
  state constant in `RenderMath.h` and `LegacyDrawState11.h` (for example,
  cull modes `1`/`2`/`3` and blend factors including `DESTCOLOR = 9`).
- Never invent or renumber legacy enum constants. Use named constants at both
  write sites and translator switches.
- Verify raw legacy numeric inputs through the production DX11 translation
  layer, not only explicit DX11 enum styles.

## Scoped render-state hygiene

- Restore the legacy state slots changed by each temporary draw. Use the
  appropriate `ScopedRenderState` from `RenderStateScope.h` for those slots.
- Restore any changed DX11 texture and sampler bindings at their owning draw
  boundary. The legacy slot guard does not capture those bindings.
- Keep actor-body and mount overrides (such as class 59 or shadow additive
  passes) scoped so state never leaks into capes, overhead bars, or UI quads.

## Direct3D 11 resource and cache lifecycle

- Reuse immutable states, shaders, and input layouts for the pipeline lifetime.
  Terrain sampler pairs use clamped anisotropy and the front-mip flag as keys.
- Publish each sampler pair after both stages initialize. Leave its cache slot
  empty after a failure so a later draw can retry.
- Release device-owned COM resources with the pipeline on device loss or
  teardown. Resize the swap-chain targets without discarding device-owned states.
- Release scene-owned resources with their scene.
- Check COM `HRESULT` values on device and resource creation; never dereference
  an unchecked interface pointer.

## Geometry, winding, and graphics parity

- Convert face or primitive offsets to vertex/index offsets explicitly (for
  example, `Range::FirstIndex()` for MSA equipment and world draws). Never pass
  a face index where an index offset is expected.
- Verify triangle winding and backface culling across both field terrain and
  reversed dungeon tiles after any rasterizer or terrain change.
- Honor launcher graphics settings in the native renderer (including DXT
  texture format selection and anisotropy).
- Verify alpha-test thresholds for fading static objects and translucent castle
  fixtures; compare intermediate opacity across GPU vendor policies.

## Build, bootstrap, and test gates

- Resolve dependency bootstrap scripts (`tools/client-assets/Initialize-DirectXTex.ps1`,
  `Initialize-WebView2.ps1`) from the repository root, never from a wrong
  relative project depth.
- Keep all MSBuild outputs (`TMProject748`, `NativeLauncher`, and test
  projects) under `build/temporary/client-build/`.
- Use PowerShell 7 and `SOURCE/CLIENT/Build-Client.ps1` to build and install
  locally. Use `-NoDeploy` for CI or explicitly requested build-only checks.

`Build-Client.ps1` runs these automated gates before reporting a verified build:

1. `tools/client-assets/Audit-ClientAssets.ps1 -FailOnMissing`
2. `tools/client-assets/Export-CostumeTable.ps1 -Check`
3. `ArchitectureTests.exe`, `SocketReceiveTests.exe`, and `CrashCaptureTests.exe`
4. `WYDESTINY.sln` x86 build (`WYD.exe` and `WydCrashReporter.dll`)
5. `D3D11RenderTests.exe` and `D3D11FieldSceneTests.exe` on WARP
6. `SOURCE/CLIENT/TMProject748/tests/test_mounted_combat_receipts.py`

For launcher language or HTTPS changes, run
`tools/client-assets/Build-NativeLauncherLanguage.ps1 -NoDeploy`.
It supplies the artifacts and arguments for the native tests and the PE/bootstrap check.

WARP render and scene gates establish `AUTOMATED TESTED` only. Physical-GPU
visual behavior, driver alpha policies, and in-game rendering remain pending
until recorded as `CLIENT-TESTED` on the identified candidate hash.
