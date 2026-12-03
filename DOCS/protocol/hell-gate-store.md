# Hell Gate store (0x2BD)

The server flow is `EXTENSAO_COORDENADA`. The panel routing and packet retain
their native 7.48 contract. The single-slot purchase check is
`MODERNIZACAO_COMPATIVEL`. The public merchant retains the reconstruction approved by the
project owner on 2026-10-03. Instance Dionys now adapts the supplied historical
7.59 server tables; this does not establish complete native-7.48 event parity.

## Native client flow

| Step | Native function | Behavior |
| --- | --- | --- |
| Open | `FUN_0045ee28` → `FUN_0044a3a9` | Clicking an NPC with `ID >= 1000` and head 51 while the player is at `x/128` 13-14, `y/128` 28 stores the NPC ID and toggles panel 6185. It is checked before every merchant-type branch. |
| Choose | `FUN_004662c5` | Buttons 6193-6196 select the category and show its text from `UI/hellStoredesc.txt`; 6192 opens the confirmation box. |
| Confirm | `FUN_004640e5` | Finds free inventory space (2x4 weapon, 2x3 armor, 1x1 amulet, 2x4 random) and sends 0x2BD. |

The current client closes Cargo when the store opens and keeps Carry visible.
OK opens the prompt only while the store is visible, an NPC target exists, and
one of the four categories is selected.

The confirmation resolves an empty slot in the current Carry snapshot. Each
category fits one logical slot. The historical icon dimensions do not affect
occupancy. The client checks slots 0 through 62, keeps the local inventory
unchanged until the server replies, and preserves the shop for another purchase.
If Carry is full, the client gives local feedback and sends no request. The
server still validates the slot if the inventory changes before processing.

The current English `UI/hellStoredesc.txt` lists purchase rules: a random item
of the category, random options, no refinement, unlimited purchases and required
inventory space. Selling is a separate 0x37A flow, not part of 0x2BD.

## Packet

Client to server, 24 bytes (native size gate 24):

| Offset | Type | Field |
| --- | --- | --- |
| 0 | header | `Type = 0x2BD`, `ID` = player |
| 12 | u16 | store NPC ID |
| 14 | i16 | category: 1 weapon, 2 armor, 3 amulet, 4 random |
| 16 | i16 | Carry slot, `x + 9y` in the 7.48 9x7 grid |
| 20 | i32 | zero; ignored |

The server answers with `UpdateCarry` then `UpdateEtc` on success. Domain and
save/admission refusals use a message panel; malformed, unavailable or reserved
participants are rejected without a purchase response.

## Existing public merchant

- NPC `Hell_Store` (head 51) spawns at (1746, 3670), in the Hell Gate entrance
  room. Global NPCs stay visible inside the Hell Gate instance.
- Prices: weapon 9,000,000, armor 6,000,000, amulet 5,000,000, random
  7,000,000 gold. Random picks one of the three categories with equal chance.
- Pools, derived from the catalog:
  - weapons tier 9-10: base-line weapons (index 800-949, position 64/192)
    with `EF_ITEMLEVEL 4` and an ancient version; 20 items (Gram, Bhopal
    Sword, Kaladbolg, and so on). Ancients are excluded;
  - armor tier 7-8: base-line armor (index 1000-1799, positions 2, 4, 8, 16,
    32) with `EF_ITEMLEVEL 4`, an ancient version and `EF_MOBTYPE 0`; 120
    items (Dwarven Plate and Golden Embersed bands for every class and part);
  - amulets tier 1-3: Silver, Gold and Mystic, 551-562.
- World preparation builds the three public pools from the loaded item catalog.
  Each pool keeps ascending item IDs. A catalog replacement must rebuild them.
- Options: every item keeps `EF_SANC +0` (no refinement). Armor draws one pair
  from the native `SetItemBonus2` pools also used by Repliction
  (`data/content/repliction.json`). Weapons use the weapon branch of the native drop
  generator `SetItemBonus` at level difference 0 (two slots of `EF_ATTSPEED`,
  `EF_DAMAGE`, `EF_SPECIALALL`, `EF_MAGIC` or `EF_UNIQUE`). Amulets get no
  options, as `SetItemBonus` skips accessories.
- Refusals: wrong session ID (security violation), NPC not visible or too far,
  NPC is not `Hell_Store`, unknown category, slot outside the Carry or
  occupied, not enough gold, save failure (gold and slot roll back).

Code: `SOURCE/SERVER/internal/game/hell_store.go`; client open path:
`TMFieldScene::MouseClick_NPC` in `TMFieldSceneInput.cpp`.

## Instance Dionys: historical 7.59 adaptation (2026-10-18)

`HG_Dionys` now has head 51, enabling the existing client panel without a new
executable or packet. Purchases require the tracked protector of the caller's
exact instance, membership, visibility and interaction range, protection phase,
positive protector HP, and time remaining before the absolute event deadline.
An admission-phase NPC, dead protector, foreign instance or expired encounter
cannot sell items. The existing public `Hell_Store` remains available under its
previous rules; it does not silently acquire the new catalogs.

The owner requested the 7.59 random shop. `hell_store_759.go` implements its
20 weapons, 40 armor pieces and 14 accessories, including special accessories
540 and 541. The random category uses 33% weapons, 33% armor and 34% accessories.
Accessories 540 and 541 each have a 1% selection weight; the other three
accessory tiers receive 40%, 30% and 28%. Historical option-effect codes, grade
tables and caller fallbacks are retained. Partial weight tables are placed at
a random offset in 10,000 slots; they are not normalized to a full distribution.
In particular, the historical weapon algorithm selects the second grade using
the first option's row. This intentional behavior has a regression test.

Prices remain the established project settings: 9,000,000 / 6,000,000 /
5,000,000 / 7,000,000 gold for weapon / armor / accessory / random. They are not
claimed as independently established native-7.48 prices. Purchase persistence,
UID materialization and success packet ordering use the existing critical path
below. A pending purchase cannot reroll, charge or publish success twice.

Source: the supplied local-only
`references/decompilacao server/descompilacao tmsrv 7.59/TMSRVIN/TMSRVIN.c`,
SHA-256 `F8C064D7B3E73600B244A743A1D3CC3F6E4DB66F2B44364367A2E1E825E664CD`.
Functions `sub_4E3D50`, `sub_4E4160`, `sub_4E46C0`, `sub_4E4AA0` and
`sub_4E4B60` implement weapon, armor, accessory, random and weighted selection.
The bundled `DestinyServer-main/TMSRV/run/hellgate/HellGateRate_Weapon.txt`,
`HellGateRate_Armor.txt` and `HellGateRate_Accessory.txt` provide the rate rows;
the loader reads 30 rows. The collection's server version attribution and
bundled data are historical evidence, not a matched native-7.48 server binary.

## Critical persistence migration and activation

### Native-panel sales: local follow-up (2026-10-18)

The existing 20-byte 0x37A request carries the target NPC as u16 at offset 12,
the container type as u16 at offset 14 and the Carry position as u16 at offset
16. The server validates full-width fields before converting them to internal
indices; wide aliases and the reserved Carry position are rejected.

Head-51 panels do not establish an ordinary `ShopNPC` session. Sales now resolve
the visible interaction target directly for `HG_Dionys` and `Hell_Store`, without
weakening ordinary merchant session checks. Dionys additionally requires the
tracked live protector, exact runtime, membership, protection phase and an
unexpired absolute deadline, as purchases do. Filled seals, passive-item rules,
taxes and the character gold cap retain their existing checks.

The supplied 7.59 sale handler applies an adjustment to the quarter-catalog
price: strictly above 10,000, halve it; otherwise, strictly above 5,000, multiply
by two thirds with integer truncation; otherwise leave it unchanged. This rule
now applies only to `HG_Dionys`. Public `Hell_Store` retains its existing
quarter-price policy. Special historical potion/stack pricing is not imported;
this is not a claim of complete historical sale-economy parity.

Both synchronous save/rollback and detached S2 persistence retain the existing
sale path. Inventory removal, gold and success frames are published only after
commit; pending requests cannot sell twice. Unknown S2 outcomes remain containment
cases, not certified rollbacks. These sale changes were published in release
`20261018T234132Z` with game/API restart, running hashes and readiness verified.
Actual sales in the client remain unverified.

Historical authority: the same `TMSRVIN.c` hash above, sale handler around lines
62471–62700. Native 7.48 open/request evidence remains unchanged.

### Existing persistence path

The internal S2 migration is `MODERNIZACAO_COMPATIVEL`, not a new store contract.
When a coordinator is configured, a detached account proposal contains the charge
and the already materialized item UID/options. Live inventory/gold and the two
success frames are applied only after successful identity-checked World delivery.
Pending requests cannot reroll or charge again. Queue admission failure leaves
economic state unchanged. A purchase reserves both participants of a reciprocal
trade. A successful commit closes both offers before publishing the purchase.
Validation failure and certified rejection preserve the offers.

The bare `NewWorld` constructor without persistence options retains the
synchronous save/rollback path for legacy fixtures. The production server
configures `WithCriticalPersistence` and `WithCriticalAccountContainment`:
an unknown account-only outcome isolates its participants behind a quarantine,
without success publication or a stale final save. Shared guild/instance
failures enter global maintenance. Neither policy certifies an unknown outcome
as rollback. The October 7 audit identifies other shared-object containment
gaps; production activation does not imply that all S2 failure paths are closed.
See the [critical persistence plan](../server/critical-persistence-plan.md).

## Validation

- Server: `hell_store_test.go` (pools, option tables, purchase per category,
  refusals, rollback) and `internal/data/hell_store_npc_test.go` (spawn inside
  the native region on a walkable tile).
- Dionys: `hell_store_759_test.go` covers weight boundaries and partial/empty
  tables, catalog existence, deterministic item/options, lifecycle and runtime
  refusals, save failure, detached proposals, pending-request deduplication and
  success publication only after committed persistence. The complete server
  suite and `go vet ./...` passed on 2026-10-18. Published in server release
  `20261018T171412Z` with game/API restart, payload hashes and readiness checked;
  actual purchases in the client remain unverified.
- Coordinator path: `critical_persistence_purchases_test.go` covers detached
  proposals, repetition/rejection, trade reservations, unknown outcomes,
  disconnect/readmission, shutdown snapshot contents and actual World-loop
  progress. Activation and autosave have separate tests and recorded evidence
  in the critical persistence plan; these purchase tests alone do not prove
  those guarantees or production-local containment for every purchase failure.
- Client: `HellStoreClickContractTests.cpp`; architecture tests pass.
- Local sale follow-up: `hell_store_sale_test.go` covers price thresholds,
  no ordinary-shop context, lifecycle/runtime/range refusals, wide fields,
  reserved slots, gold cap, synchronous failure, detached proposals and committed
  publication. Public-shop pricing is checked separately. The full server suite
  and `go vet ./...` passed; these changes have not been published.
- Pending: `CLIENT-TESTED` (open, buy each category, sell, verify resulting
  inventory/gold, and exercise refusals in the real client).
