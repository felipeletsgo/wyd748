---
id: camera-earthquake-waveform
title: Trace the ordinary camera earthquake waveform
subsystem: world
status: LOCATED
native_sha256: B545EA104DE50641E820F00B6BC54E4B2B14583ED75C7DCEC06F50BA5042619C
updated: 2026-12-10
---

# Camera earthquake waveform

## Question

Does the ordinary earthquake use the same oscillation on both camera axes?

## Evidence boundary

- **USED** `references/client748/WYDoriginal.exe` with the SHA-256 above.
- **USED** Read-only PE disassembly and the current camera event and retirement methods.
- **NOT APPLICABLE** Server protocol and reference clients for this local camera calculation.

## Native 7.48 flow

`FUN_004aec3d` reaches the ordinary earthquake branch at `0x004af3aa`.
`0x004af3d3` divides the elapsed time by 1000. The branch caps progress at 1.
`0x004af3f6` and `0x004af3fc` multiply progress by pi and 12 before storing
the argument. `0x004af409` and `0x004af438` pass that same argument to the
sine wrapper at `0x00423b00`. The wrapper reaches `fsin` at `0x0058fe22`.
Both branches multiply by the camera level, `0.01`, and the remaining progress.
The stores at `0x004af431` and `0x004af460` add the offset to each base angle.

## State and lifecycle

The observed branch reads the start tick, shake level, and two base angles.
Current camera retirement restores the base angles after the deadline.
The level 10 field-entry sequence follows a separate camera path.

## Wire, ABI, and resources

The adjustment uses local camera state and the existing camera trigger.

## Current mapping

- [Input sample](../../../../../SOURCE/CLIENT/TMProject748/internal/core/EventTranslator.cpp)
- [Position and retirement](../../../../../SOURCE/CLIENT/TMProject748/internal/render/camera/TMCamera.cpp)

## Delta matrix

| Property | Observed original | Current decision |
| --- | --- | --- |
| Ordinary vertical and horizontal motion | Identical damped sine offset on both axes | Use one offset for both angles |
| A corrected server clock precedes the start tick | The client converts an unsigned difference | Use the shared elapsed-time calculation to clamp negative age |
| Field-entry motion | A separate level 10 branch | Keep the entry angles, zoom endpoints, and retirement deadline |

## Decisions

Use the observed ordinary waveform with the compatible clock correction.
Keep natural tick wrap and the existing retirement boundaries.

## Gaps

The full native input caller graph and in-game camera acceptance remain pending.

## Validation

Read instructions with `objdump -d -Mintel` from `0x004aec3d` to `0x004af484`.
The production-branch probe checked the waveform at seven ticks, both deadlines,
clock rewind, wrap, and the level 10 zoom. Architecture and both WARP gates passed.
