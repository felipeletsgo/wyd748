---
id: skin-pulse-root-transform
title: Trace emissive pulses and the root transform in skin rendering
subsystem: world
status: LOCATED
native_sha256: B545EA104DE50641E820F00B6BC54E4B2B14583ED75C7DCEC06F50BA5042619C
updated: 2026-12-09
---

# Skin pulse and root transform

## Question

What sets the emissive phase for skeleton 44 and the root scale for skeleton 48?

## Evidence boundary

- **USED** `references/client748/WYDoriginal.exe` with the SHA-256 above.
- **USED** `references/client748/WYD 7.48 PORTUGUES/WYD.exe` with SHA-256
  `1FA945EB589B6CD8B2E1EA1D1B1AE83E5BDE66B5251344B4AC98B025489125C1`.
- **USED** Read-only disassembly of both executables and the current buildable
  client source. The labels below use the original executable's addresses
  unless the text names the Portuguese executable.
- **USED** `BoneAni4.txt` from the current runtime. It maps 44 to
  `mesh\bl01` and 48 to `mesh\CP01`.
- **NOT USED** The cached Ghidra corpus, server references, and native runtime
  execution. This record covers two branches of the client render method.

## Native 7.48 flow

- The skin render routine starts at `0x004be1ef`. The root transform path
  loads the instance scale from offsets `0x24`, `0x28`, and `0x2c`.
  It constructs the scale at `0x004be3f0` and stores the final root transform
  at `0x004be56d`. This path has no skeleton 48 scale override.
- The branch at `0x004be58c` selects skeleton 44 and saves the first tick at
  `0x004be5ba`. The operations at `0x004be5dd–0x004be5f2` subtract
  the current tick from the first tick and use an unsigned remainder of 3,000.
  The sine call at `0x004be624` contributes to emissive RGB. The material
  copy at `0x004be6ef` runs before the root update and draw calls at
  `0x004be723` and `0x004be734`.
- The Portuguese routine starts at `0x004bb179`. The scale constructor at
  `0x004bb37a` also uses the instance scale. The skeleton 44 branch
  at `0x004bb516` uses the same unsigned phase calculation at
  `0x004bb567–0x004bb57c`.

## State and lifecycle

Each skin owns its material and first-render phase. The current timer uses
the first draw as age zero. Later draws use elapsed ticks with a floor at zero
when a clock correction goes before the start. The root uses the selected
base-matrix or ordinary transform before updating its child frames.

## Wire, ABI, and resources

The render method uses the current skin and timer. The animation table selects
the resources. The correction retains the skeleton IDs and asset paths.

## Current mapping

`TMSkinMesh::Render` sets the material before updating the frame tree.
`CFrame::Render` dispatches the draw to `CMesh::Render`.
`FrameRenderer11::DrawSkin` uses the material's emissive RGB in DX11 lighting.
The ordinary transform uses the instance scale. The base-matrix path uses
the existing mantle matrix and the scale argument.
[Skin render](../../../../../SOURCE/CLIENT/TMProject748/internal/render/mesh/TMSkinMesh.cpp)
[DX11 draw](../../../../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp)

## Delta matrix

| Claim | Native 7.48 | Previous adapted source | Decision |
| --- | --- | --- | --- |
| Skeleton 44 phase jumps one millisecond after the first draw | Both executables use the reversed unsigned difference | One elapsed tick produces phase 2,295 | Calculate the phase from elapsed age |
| Skeleton 48 renders at scale 0.85 | The ordinary branch uses the instance scale | The translation and rotation overwrite the temporary scale | Remove the discarded work and preserve the rendered transform |

## Decisions

Both corrections are `MODERNIZACAO_COMPATIVEL`. Preserve the 3,000 ms
period, emissive range, material ordering, and existing scale inputs.
Reuse the effect clock for elapsed ticks.

## Gaps

The static trace establishes these arithmetic operations and their stores.
The appearance of these assets during gameplay remains pending.

## Validation

- **STATICALLY VERIFIED** Two executable disassemblies and the active DX11
  material and transform consumers.
- **AUTOMATED TESTED** A probe built the previous and current render methods
  with stand-ins for matrix operations and the frame sink. The candidate
  passed 14 phase samples. The previous method diverged in 10 samples.
  All 112 root-transform comparisons matched. Release x86,
  ArchitectureTests, and both WARP gates passed.
- **CLIENT-TESTED pending** Observe skeleton 44 at startup and across
  cycles. Check skeleton 48 placement with different caller scales.
