---
id: golem-effect-variant
title: Golem skin selection for ambient particles
subsystem: world
status: LOCATED
native_sha256: B545EA104DE50641E820F00B6BC54E4B2B14583ED75C7DCEC06F50BA5042619C
updated: 2026-12-10
---

# Golem skin selection for ambient particles

## Question

Does the stock 7.48 Golem effect emit the falling particles for mesh 1,
skin 2 reported in B09#05?

## Evidence boundary

- USED. `references/client748/WYDoriginal.exe` with the hash above.
- USED. `references/client748/WYD 7.48 PORTUGUES/WYD.exe` with SHA-256
  `1FA945EB589B6CD8B2E1EA1D1B1AE83E5BDE66B5251344B4AC98B025489125C1`.
- USED. The active Golem renderer and the [Water Golem look](../../../../../DOCS/client/port-748.md).
- NOT APPLICABLE. Server combat, packet changes, and later-client emitters.

## Native 7.48 flow

Stock `0x501096` selects actor class 32. The branch at `0x5010ab`
updates six eye effects for mesh 2. The mesh-1 path compares `this+0x1d2`
to 1 at `0x50118c`. It reads `this+0x1d4` at `0x50119d` and exits on a
nonzero value at `0x5011a6`. The local defaults are 500 ms and texture 119.

The nested comparison at `0x5011d7` requires the same skin word to be 2.
No instruction writes the field between the two tests. The later color
and falling-particle branch at `0x5012f4` is behind the same outer guard.
The Portuguese build repeats the outer test at `0x4fde96` and the nested
test at `0x4fdec9`.

## State and lifecycle

Mesh 2 updates the existing eye billboards. Mesh 1, skin 0 emits up to
six new billboards when unsigned elapsed time exceeds 500 ms. The constructor
call at `0x5012a8` receives a 3000 ms lifetime. Failed allocation skips that
billboard. Scene insertion is at `0x501368`. The emitter then updates its clock.

## Wire, ABI, and resources

The branch reads two appearance words and uses the existing effect textures.
The texture 152, 600 ms, color `0xAAFFFFFF` branch is unreachable for skin 2.

## Current mapping

`TMHuman::RenderEffect_Golem` has the same outer mesh and skin checks.
The active Water Golem and Lava Golem look uses mesh 1 and skin 2.

## Delta matrix

| Look | Stock 7.48 branch | Active branch |
| --- | --- | --- |
| Mesh 2 | Update existing eye effects | Update existing eye effects |
| Mesh 1, skin 0 | Emit texture 119 | Emit texture 119 |
| Mesh 1, skin 2 | Exit the emitter | Exit the emitter |

## Decisions

Preserve the existing appearance. Enabling skin 2 would add an effect beyond
the behavior demonstrated by both 7.48 builds.

## Gaps

The review resolves the Golem branch and its contiguous instructions.
Full native render dispatch and visual execution were outside this check.

## Validation

Inspect the stock branch with
`objdump -d -M intel --start-address=0x501096 --stop-address=0x501386 references/client748/WYDoriginal.exe`.
For the Portuguese build, inspect `0x4fde6f` through `0x4fe073`.
Both branches prove the skin-2 exit before texture and timer selection.
