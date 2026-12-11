---
id: sword-force-render
title: Draw the three sword-force mesh layers
subsystem: combat
status: TRACED
native_sha256: B545EA104DE50641E820F00B6BC54E4B2B14583ED75C7DCEC06F50BA5042619C
updated: 2026-12-09
---

# Draw the three sword-force mesh layers

## Question

Which transform and texture does the original client submit for each
sword-force mesh layer?

## Evidence boundary

- Analyzed the PE32 stock client `references/client748/WYDoriginal.exe` with
  GNU `objdump`. Verify the SHA-256 above before reusing the addresses.
- The [Ghidra function catalog](../../inventory/ghidra-functions.tsv#L1205)
  corroborates the constructor caller and the renderer's direct callees.
  Its `8AA2F918…` corpus has a different hash. The decisive instructions
  below come from the stock executable.
- The trace identifies mesh and texture slots. It covers client presentation.

## Native 7.48 flow

### Observable entry

The effect has a nonzero force byte at `this + 0x28f7`. Its render
method prepares three layers and attempts to draw each available mesh.

### Callers

`FUN_004c37c4` calls the effect constructor at `0x004c388e`. The caller
checks the result and assigns the owner reference at `0x004c38c9`.
The constructor `FUN_004d97d0` sets the vptr at `0x004d987b`.
The vtable at `0x005a4b98` dispatches render through slot `+0x24`
to `FUN_004d9bde`.

### Main function

The renderer uses the tick modulo 6280. It divides the remainder by
1000, 100, and -100 for layers one to three. It builds the corresponding
Z rotation at `0x004da1c8` and multiplies it by the scale and pose.

The default longitudinal scale is 1.5 times the effect length. Forces 2,
3, and 4 use 1.4, 8.5, and 2.5 times the length. Force 5 uses fixed
scale 0.5. The force 4 load at `0x004da0d0` uses the 2.5 literal at
`0x005a4bd8`. Forces 2 and default multiply transverse scale by 0.4.

Forces 2, 3, and 5 apply a fixed Y angle of -1.5707964 radians.
Force 4 uses the remainder of the wrapped unsigned tick times five,
modulo 6280, divided by -100. See `0x004da203` and `0x004da291`.

### Callees

- `0x0056233b` builds scale. `0x00562582` builds Z rotation.
  `0x005624e5` builds Y rotation.
- `0x00561a68` composes rotation and pose. The multiplies at
  `0x004da260`, `0x004da312`, and `0x004da34b` write the final
  matrix to `[ebp-0x9c]`.
- The device call at `0x004da376` sets `D3DTS_WORLD = 0x100` with
  `[ebp-0x9c]`. The lookup at `0x004da397` calls `0x004b14fd`.
  The mesh draw uses vtable slot `+0x0c` at `0x004da55a`.

### Outputs and errors

A missing mesh skips that layer at `0x004da3a9`. Other layers continue.
The texture write at `0x004da44b–0x004da467` applies only to the
third layer.

## State and lifecycle

The constructor owns the render and update dispatch for the effect.
The caller assigns its owner reference. Vtable slot `+0x20` points
to the update routine at `0x004da607`. Each render recomputes the
three transforms and requests 180,000 ms mesh retention.

## Wire, ABI, and resources

The native client uses common mesh slots 10, 19, and 20.
Only slot 20 receives a texture override of 201. The first two layers
use the mesh textures. This correction changes client draw submissions.

## Current mapping

- [Combat packet application](../../../../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneCombatPackets.cpp#L230)
  selects the force and applies it to the swing.
- [Swing render](../../../../../SOURCE/CLIENT/TMProject748/internal/render/effects/core/TMEffectSWSwing.cpp#L105)
  submits each layer to the [DX11 draw](../../../../../SOURCE/CLIENT/TMProject748/internal/render/d3d11/FrameRenderer11.cpp#L475).
- The existing WYD-Go attack contract supplies the same inputs.

## Delta matrix

| Claim | Native 7.48 | Current source before correction | TMProject pre-DX11 at `48fe8a794` | WYD-Go | Decision |
| --- | --- | --- | --- | --- | --- |
| Mesh transform | Submits the rotated world matrix | Submits the scale and pose without Z spin | Draw uses the scale and pose | Unchanged | Submit the composed matrix |
| Force 4 Y pose | Five-times wrapped tick and 2.5 length multiplier | Single tick and 1.5 length multiplier | Single tick and 1.5 length multiplier | Unchanged | Restore native Y pose and scale |
| Texture selection | Overrides layer three with 201 | Same | Same | Unchanged | Preserve the effective slot selection |

## Decisions

`PARIDADE_NATIVA`. Restore the transform at the existing draw call.
Keep the mesh slots, texture override, tint, and retention interval.

## Gaps

Live combat acceptance on a physical GPU is pending. The evidence covers
the force-layer draw and leaves other trail behavior outside this record.

## Validation

- **Research.** Reproduce the static trace with
  `objdump -d -Mintel --start-address=0x004d9bde --stop-address=0x004da607 references/client748/WYDoriginal.exe`.
- **Automation.** A compiled excerpt compared the submitted orientation
  and scale with the native constants. The prior draw failed 51 of 75
  matrix comparisons. The correction passed all 75 and all 77 draw
  metadata checks. ArchitectureTests, Release x86, and both WARP gates
  passed.
- **Real client.** Pending field verification of local and observed swings.
