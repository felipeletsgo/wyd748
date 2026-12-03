---
id: secondary-hand-weapon-drop
title: Route weapon drops through the native secondary hand grid
subsystem: ui
status: CONTRACT
native_sha256: B545EA104DE50641E820F00B6BC54E4B2B14583ED75C7DCEC06F50BA5042619C
updated: 2026-12-03
---

# Route weapon drops through the native secondary hand grid

## Question

Which equipment slot receives a weapon dropped on grid 339?

## Evidence boundary

- Used `references/client748/WYDoriginal.exe` with the hash above. Inspect the
  PE32 text with `objdump -d -M intel` at `0x0040EDE0` through `0x0040F18A`.
- Used the vtable at `0x005A4024`, active hand controls 339 and 340, and the
  current C++ and Go swap handlers. Later TMProject is secondary evidence.

## Native 7.48 flow

### Callers

The drop call at `0x00416E0D` sets the fourth argument to zero. The preview
call at `0x0041E922` sets it to one. Both dispatch through vtable offset `0x9C`.
The constructor writes the vtable at `0x0040E0A1`.

### Callees

`0x0040EDE0` reads the item's position mask with `0x0054CD07`. Control 339
handles masks 64 and 192. If the main hand is empty, `0x00553016` tests slot 6.
Only drop sends through `0x0055F2DD`. A shield uses slot 7. The separate shortcut
path constructs its own message at `0x0042154A`.

## State and lifecycle

### Transition matrix

| Event | Precondition | Result | Side effect |
| --- | --- | --- | --- |
| Preview weapon on grid 339 | Main hand empty | Resolve the main slot | No packet |
| Drop weapon from Carry | Main hand empty and eligible | Target equipment slot 6 | Send one swap |
| Drop a second weapon | Main occupied and pair eligible | Target equipment slot 7 | Send one swap |
| Drop a shield | Pair eligible | Target equipment slot 7 | Send one swap |

### Vtables, vptrs, and receivers

The receiving grid supplies its own control ID, type and position.

### Ownership

The cursor references the source grid item. The server owns equipment state.

### Partial failure

A local eligibility failure sends no swap. A server rejection resends slots.

### Cleanup and teardown

The normal cursor and slot-update paths settle the displayed item.

### Shutdown

N/A. There is no independent worker or retained swap resource in the client.

### Logout and relogin

N/A. This input uses only current scene state. Login snapshots restore equipment.

## Wire, ABI, and resources

The client sends a 20-byte `0x376`. Offset 12 is equipment type zero. Offset 13
is slot 6 or 7. Offsets 14 and 15 contain Carry type one and cell `x + 9*y`.
Offset 16 contains the 16-bit target ID. The zeroed tail occupies bytes 18 and 19.

## Current mapping

`SGridControl::GetEquipmentDropSlot` resolves preview and drop eligibility.
`SGridControl::SwapItem` sends the resolved pair. `World.onSwapItem` and its
critical persistence path retain authority over eligibility and settlement.

## Delta matrix

| Claim | Native 7.48 | Previous adapter | Decision |
| --- | --- | --- | --- |
| First weapon on the secondary grid | Redirect to slot 6 | Special case used later control 65556 | Restore slot selection |
| Preview | No send. Redirect path returns zero | Normal slot-seven check | Preview the same valid destination as drop |

## Decisions

Classify G34 as `PARIDADE_NATIVA` for slot selection. Display a valid preview
for the redirected drop. Keep the shortcut and the wire layout unchanged.

## Gaps

The historical executable was read statically. The installed candidate still
needs an in-game drag check.

## Validation

The focused harness passed 12 checks after four baseline failures. Architecture,
the WARP field gate and Release x86 passed. The local installation matched SHA-256
`775C9DE8FED7F9C07AB78CE99B905BA4094AD3AE38B4FA892CEEC31C9DB6AB2D`.
