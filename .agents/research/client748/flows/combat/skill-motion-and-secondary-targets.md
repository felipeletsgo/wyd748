---
id: skill-motion-and-secondary-targets
title: Skill motion gates and explicit secondary targets
subsystem: combat
status: LOCATED
native_sha256: 1FA945EB589B6CD8B2E1EA1D1B1AE83E5BDE66B5251344B4AC98B025489125C1
updated: 2026-12-09
---

# Skill motion gates and explicit secondary targets

## Question

Which motion blocks cast requests? When does the client offer a second
player for skills 12, 16, and 28?

## Evidence boundary

- USED: disassembly of the stock Portuguese client with the recorded hash.
- USED: active cast, attack envelope, and client war-info handler.
- USED: Go skill target selection and city-war battle publication.
- NOT APPLICABLE: later clients, new wire values, and resource changes.

## Native 7.48 flow

### Callers

The field right-click path calls `0x00456520` at `0x004602D6`.
Another path saves the current shortcut, calls the same cast function
at `0x0047F110`, and restores the shortcut.

### Callees

At `0x00456BA1–0x00456BBE`, either motion 2 or 3 skips the area path.
The next checks at `0x00456BCB–0x00456C12` select area target types
0, 3, 4, 5, and 6. The targeted path checks both motions at
`0x00459DF4–0x00459E11` and leads to the pickup fallback at `0x0045B697`.

At `0x0045AC76–0x0045AC8F`, skills 16, 12, and 28 enter the
second-target scan. At `0x0045AE34–0x0045AE65`, a zone check,
PK mode, and party filter determine whether a player remains a candidate.
The later guild comparison at `0x0045AE6A–0x0045AEAD` runs after the
PK guard has discarded all players when PK mode is off.

## State and lifecycle

Field input owns actor motion and target selection. The automation loop
also gates its scan before calling `AutoSkillUse`. The secondary scan
borrows field actors and skips retired IDs and the primary actor.
The city-war snapshot carries the advertised enemy guild. Battle exit
or removal clears that snapshot through the existing server path.

## Wire, ABI, and resources

The attack prefix carries a 16-bit target ID per slot. Preserve opcode
selection, frame sizes, target caps, and damage placeholders. The server's
24-byte `0x3A8` snapshot carries the announced guild in a 32-bit field
at offset 12. Zero resets the field.
[Attack envelope](../transport/attack-frame-envelope.md)
[War-info contract](../transport/war-info-contract.md)

## Current mapping

`TMFieldSceneSkills.cpp` owns casts and the explicit second slot.
`OnPacketWarInfo` installs the enemy-guild field. The Go
`skillPlayerTargets` validates both players. `guildWarPvP` checks
canonical membership, fighter registration, battle phase, and world scope.

## Delta matrix

| Branch | Native observation | Current decision |
| --- | --- | --- |
| Walk or run | Either motion skips area and targeted casts | Gate area dispatch and keep the targeted fallback |
| Explicit second player | PK-off rejection precedes war comparisons | Offer the announced city-war enemy in a PK cell |
| Automatic area aim | The active callers pass the target position | Write the chosen aim into the coordinates that geometry and the packet read |

## Decisions

Classify the lot as `MODERNIZACAO_COMPATIVEL`. Keep safe-cell and party
exclusions. The server owns final admission. Share the secondary scan and
retain existing summon handling.

## Gaps

This record verifies the stated machine-code branches. Native virtual
dispatch and in-game timing remain unverified. The active client has no
producer that enables the old castle-war flag. The eligibility change
covers the announced city-war enemy.

## Validation

Run the client motion, request envelope, and target selection checks.
Run the Go explicit second-target tests and the city-war snapshot tests.
Confirm locomotion and city-war presentation in the local client.
