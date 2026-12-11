# Basedef documentation

## Scope and provenance

This document records the current implementation of `internal/core/Basedef.cpp`
under `MODERNIZACAO_COMPATIVEL`. Its comments do not establish native 7.48
equivalence or research maturity. The initial documentation batch did not
change logic, signatures, layouts, or ownership.

## Confirmed coverage

The initial batch documented function inputs, outputs, side effects, and
preconditions:

- Near the start of the file: `BASE_ScreenResize` through
  `BASE_InitializeBaseDef`, including `strfmt`, loaders, and legacy sums.
- Item refinement and effect queries now in `BasedefItems.cpp`.

The remaining functions have not been documented individually. Generic section
headings do not count as API coverage. The header has not been fully split;
`UiLayout.h` is only the initial extraction.

## Observed source gaps

- The unused `BASE_ReadInitItem` success stub, its 100-entry `g_pInitItem`
  table, and the corresponding structure have been removed after confirming
  there are no active callers or consumers. The obsolete `TMFieldScene` scan
  and `CreateGate` helper were already removed. Permanent objects now enter
  the scene only through the server's `CreateItem` packets. The Go server
  loads `data/world/init_items.csv` and owns their lifetime and IDs. Do not restore
  client-local object creation without revisiting ownership.
  The shipped 7.48 `InitItem.bin` has 96 eight-byte XOR-`0xFF` records. The
  server CSV now contains those same 96 objects in the same order, verified by
  a cross-project test. The loader rejects rotations above the packet's
  one-byte range before conversion, preventing silent wraparound. This
  replaces the previous 50-row table, including seven server-only objects.
  A separate test checks the mesh, `EF_GROUND`, and `EF_KEYID` definitions for
  all 26 distinct object indexes against the client `ItemList.bin` rows.
  The C++ architecture test also loads the shipped `ItemList.bin` through the
  production adapter and checks the guild gate, steel window, time gate, and
  cannon definitions consumed by the client. It now decodes all 96 shipped
  `InitItem.bin` records and verifies their renderer selection and rotation.
  Two slot machines (indexes 4102 and 4103) have `EF_GROUND=10` and mesh 2784:
  the client renders them as gates, but its ground-mask table has only indexes
  0..9. The server likewise omits collision-height changes for these two
  machines while still sending their gate state. Clicking either machine opens
  Gamble locally in `TMFieldScene::GetItemFromGround` (kind 2 for 4102, kind 1
  for 4103); this path does not send the gate `UpdateItem` request. The bet is
  a separate `0x2BE` request. Focused server and C++ tests cover the asset and
  collision distinction, but not an executed Gamble interaction.
  The server remains authoritative for spawning; there is no client-local
  loader. The removal passed the Release `-NoDeploy` build, 52,026 architecture
  checks, and 221 socket checks on 2026-09-25 (artifact SHA-256
  `9E6A6432FD705FF542EFA3E2DDE2A587D9AB5E5812AE972D6268F261605AB26A`).
  It has not been tested in a running client.
  Both server visibility paths now project each server-owned object into the
  7.48 `CreateItem` representation: an `EF_GROUND` obstacle gets height 16,
  an unkeyed closed obstacle gets state 2, and a closed keyed gate gets state
  3. An open keyed gate gets state 1 and height 0. The server's authoritative
  0/1 gate state is unchanged. A rejected opening also restores height 16 in
  `UpdateItem`; a successful opening clears it to 0. Automated tests cover
  the packet fields and all 96 catalog objects; a running-client check remains
  pending. The client `CreateItem` cannon branch now retains the packet's
  rotation instead of replacing it with `1`; the 96-object table includes
  cannons with rotations `0`, `1`, `2`, and `3`.
  Mob and ground-object IDs share the client's visible-entity namespace. The
  server allocator now skips occupied IDs across both registries, reserves
  player IDs below 1000, keeps 15001..15100 exclusively for cannons, and
  reserves 25001..25999 for virtual ghost shops (`25000 + player ID`).
  Focused allocation tests and the game-package suite pass; the running-client
  visibility check remains unavailable.
- `BASE_InitializeAttribute` now rejects a truncated `AttributeMap.dat` without
  publishing a partial grid. It accepts the shipped 7.48 map and leaves its
  four-byte trailer outside the 1,024 x 1,024 runtime grid.
- `BASE_InitEffectString` reads `EffectString.txt` through a bounded, atomic
  loader. It preserves effect indexes and leaves the table untouched when
  the asset is missing or malformed. The former subeffect table had no
  readers. The game selects the text locale through `WYD748_TextPath` and
  the `EN` or `PT` preference in `lang.txt`.
  [Language contract](client/multilingual-client.md#preference-and-resource-contract)
- Startup attempts the server list, skill table, and item catalog in order.
  It combines their statuses without skipping later loads. The server list
  still checks the local override first and validates the selected file
  before decoding it.
- `BASE_UpdateItem2` writes the selected ground mask to the current height
  window. Callers supply coordinates, rotation, and height. Gate packets
  apply the state to the gate actor separately.
- The source-only `ReadItemicon` startup read and its unused `g_itemicon` table
  were removed as `MODERNIZACAO_COMPATIVEL`: the 7.48 runtime has no
  `itemicon.bin`, and no active source consumer reads the table. `ReadItemName`
  and `ReadUIString` still run at startup. This is not a native parity claim.
- `strfmt` returns shared static storage.

The other limitations are documented, not fixed by the effect-name loader.

## Validation

The effect-name loader has automated tests for the shipped asset, indexes,
missing rows, overlong tokens, table overflow, and unchanged output after
rejection. The shipped item list loads in the architecture test with six
additional checks. A successful build does not establish in-client visual
validation.

## Legacy API inventory

The remaining functions were reviewed and grouped by contract:

- Loading/configuration: `BASE_ReadItemPrice`, `BASE_ReadTOTOList`, `BASE_InitializeServerList`, `ReadItemName`, `ReadUIString`.
- Text/validation: `BASE_UnderBarToSpace`, `BASE_GetHttpRequest`, `BASE_CheckValidString`, `CheckGuildName`, `IsClearString`, `IsClearString2`.
- Tables/localization: `BASE_GetWeekNumber`, `BASE_GetVillage`, `BASE_GetSubGuild`, `BASE_GetAttribute`, `BASE_GetAttr`, `BASE_IsInLowZone`, `BASE_GetColorCount`.
- Items/equipment: `BASE_GetItemSanc`, `BASE_GetItemAbility`, `BASE_GetStaticItemAbility`, `BASE_GetBonusItemAbilityNosanc`, `BASE_GetBonusItemAbility`, `BASE_GetItemAbilityNosanc`, `BASE_GetItemAmount`, `BASE_CanCarry`, `BASE_CanTrade`, `BASE_ClearItem`, `BASE_SortTradeItem`, `BASE_CanCargo`, `BASE_CanEquip`, `BASE_CanEquip_RecvRes`, `BASE_GetItemColorEffect`, `BASE_GetMeshIndex`.
- Combat: `BASE_GetSpeed`, `BASE_GetManaSpent`, `BASE_GetSkillDamage`, `BASE_GetMobAbility`, `BASE_GetMaxAbility`, `BASE_DefineSkinMeshType`, `BASE_GetMountScale`, `IsSkill`, `GetSkillIndex`, `IsValidSkill`, `IsValidClassSkill`.
- Navigation/geometry: `BASE_GetRoute`, `BASE_GetDistance`, `BASE_GetHitPosition`, `BASE_GetHitPosition2`, `BASE_Get3DTo2DPos`, `BASE_SetBit`, `BASE_UpdateItem2`.
- Effects: `BASE_CanRefine`, `IsPassiveSkill`, `BASE_HasSancAdd`, `BASE_GetSancEffValue`, `BASE_GetItemSancSuccess`, `BASE_GetEffectValue`.

Functions without individual comments still require documentation.
