---
id: mounted-walk-frame-interval
title: Mounted walk frame interval
subsystem: movement
status: LOCATED
native_sha256: B545EA104DE50641E820F00B6BC54E4B2B14583ED75C7DCEC06F50BA5042619C
updated: 2026-12-09
---

# Mounted walk frame interval

## Question

Which mesh interval does the walk branch scale, and does the monster branch
keep its calculated interval after a successful clip selection?

## Evidence boundary

- USED: Native 7.48 `WYDoriginal.exe`, the `FUN_0051dba4` Ghidra entry,
  and x86 instruction ranges. The binary hash matches the value above.
- USED: The current animation selector, mount scale helper, and frame consumer.
- NOT APPLICABLE: Server binaries and network traces. This decision covers
  local animation intervals after motion selection.

## Native 7.48 flow

- `FUN_0051dba4` handles human walk at `0x0051e46a`.
  The mounted branch calculates `(32 - 3 * speed) / 2` with integer
  truncation. It writes the result to the mount mesh at `0x0051e592`.
  It rereads the mount interval at `0x0051e5a1`, multiplies it by the actor's
  mount scale at `0x0051e5b7`, and writes it back at `0x0051e5cb`.
- For monster walk and run, `0x0051f022` through `0x0051f0e6` compute
  the initial speed and scale interval. The common successful path then
  loads the table interval at `0x0051f1f9`. The mounted path does the same
  for the mount at `0x0051f23c`. A failed clip can exit before these writes.
  The preliminary face 4 and face 7 branches write the same mesh field.

## State and lifecycle

The active walk requires an existing rider mesh. Only an equipped and
materialized mount receives the mounted interval. The mesh consumes the
interval on frame updates. A later motion selects its own interval.

## Wire, ABI, and resources

The native mesh interval is a DWORD at `+0x2e4`. The native animation
table has a row stride of `0x2a0`. The current `m_dwFPS` field divides
elapsed milliseconds to produce an animation offset. This changes no
packet fields or animation resources.

## Current mapping

- `TMHuman::SetAnimation` in
  [TMHumanAnimation.cpp](../../../../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanAnimation.cpp)
  selects the clip and writes the rider and mount intervals.
- `TMHuman::MountVisualScale` in
  [TMHumanMounts.cpp](../../../../../SOURCE/CLIENT/TMProject748/internal/game/entities/TMHumanMounts.cpp)
  provides the equipped scale. The local air-move presentation uses 1.0.

## Delta matrix

| Path | Native | Audited client | Decision |
| --- | --- | --- | --- |
| Human mounted walk | Scale the mounted interval | Scaled the rider's interval and assigned it to the mount | Scale the computed mount interval |
| Monster walk and run | Final table interval after successful clip selection | Same assignments | Preserve the table interval |

## Decisions

`MODERNIZACAO_COMPATIVEL`. Restore the independently calculated mount
interval and reuse the existing scale helper. Keep monster cadence and the
run, idle, and attack paths.

## Gaps

- This bounded comparison covers the interval selection branches. A full
  caller and callee trace of the animation selector remains outside scope.
- Verify rider and observer playback during mounted walk, run, and
  transitions. Compare the affected monster models in a live scene.

## Validation

- STATICALLY VERIFIED. Run `objdump -d -Mintel` with start address
  `0x0051dba4` and stop address `0x0051f296` on the hash-matched binary.
  Compare the interval stores and the successful-path branches above.
- AUTOMATED TESTED. The mounted-walk production excerpt failed on the
  baseline and passed after the change. It covered distinct rider and mount
  intervals, two speeds and scales, dismount, and a missing mount mesh.
  Release x86 and the architecture suite passed.
- CLIENT-TESTED pending.
