---
id: coin-receive-compatibility
title: Native Coin receive path and owner state
subsystem: transport
status: LOCATED
native_sha256: B545EA104DE50641E820F00B6BC54E4B2B14583ED75C7DCEC06F50BA5042619C
updated: 2026-12-10
---

# Native Coin receive path and owner state

## Question

Does stock 7.48 handle server opcode `0x3AF` as an owner balance update?

## Evidence boundary

- USED. Read the stock `references/client748/WYDoriginal.exe` with `objdump`.
  Its SHA-256 matches the record above.
- USED. The [saved census](../../exports/opcode-census-native.tsv) and
  [Ghidra export](../../exports/field-send-item.tsv) locate the reader in the
  separate `8AA2F918...` reference. The stock instructions establish the path.
- USED. The adapted client shows the live reader and minimum size. The Go
  codec shows Gold writes in `UpdateEtc` and `UpdateCarry`.
- NOT APPLICABLE. Item assets and later client sources do not decide this route.

## Native 7.48 flow

### Callers

The stock human receiver compares the frame type at `0x0052ED94`. The
equality branch calls `0x0052DC00` at `0x0052EDA3`, with the human in `ECX`
and the frame pointer as the stack argument.

### Callees

The handler compares the receiver with the active scene's local human.
The owner branch reads a DWORD at `frame+0x0C` and writes the global actor
snapshot at `+0x704`. Scene type `0x7530` calls the field refresh at
`0x004431E4`. Both branches return `1`.

## State and lifecycle

Only the owner can update the balance. The field refresh follows the write.
The reader uses the frame during the call. The adapted route checks the
scene, object manager, and frame before applying state. Selection and relogin
use the existing server snapshot paths. No resource or persistence change.

## Wire, ABI, and resources

Server to client `0x3AF`. The adapted reader uses a 12-byte header and the
32-bit `Parm` at offset `0x0C`. The client requires at least 16 bytes. The
raw stock DWORD transfer leaves the exact envelope and signed range unverified.

## Current mapping

`TMHuman::OnPacketEvent` routes `0x3AF` to `OnPacketUpdateCoin`. That method
writes `ObjectManager::m_stMobData.Coin`. `ReceivedPacketDispatch` validates
the minimum. The Go codec sends Gold in `0x337` and `0x185`.

## Delta matrix

| Behavior | Stock evidence | Adapted decision |
| --- | --- | --- |
| One owner balance update | DWORD transfer at `0x0052DC25–0x0052DC2D` | Retain the reader |
| Field redraw | Scene-type branch at `0x0052DC34–0x0052DC51` | Refresh only in the field |
| Missing scene or state | Existing pointer assumptions | Return before the write |

## Decisions

`MODERNIZACAO_COMPATIVEL`. Keep the native receive path and validate its
local dependencies. Keep the existing Go Gold senders.

## Gaps

The stock producer, full native size, and gameplay acceptance remain unverified.
The stock receiver evidence supports keeping the existing path and minimum.

## Validation

- STATICALLY VERIFIED. Inspect `0x0052ED8B–0x0052EDAD` and
  `0x0052DC00–0x0052DC5D` in the stock binary with `objdump -d -Mintel`.
- AUTOMATED TESTED. The architecture suite checks short, complete, and extended
  frames. The extracted handler checks missing dependencies, owner, observer,
  preview, and field refresh. Focused Go tests check existing Gold snapshots.
- CLIENT-TESTED pending. Replay the native update on an active field owner.
