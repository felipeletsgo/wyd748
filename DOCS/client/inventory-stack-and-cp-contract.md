# Inventory stacks and CP presentation — contract v1

## Scope and evidence

This October 7, 2026 batch fixes split captions, item quantity rendering, stack
merging, and CP/name updates. The native boundary is recorded in
[the UI evidence record](../../.agents/research/client748/flows/ui/grid-item-quantity-and-cp-names.md).
No opcode, packet size, persisted field, or historical binary was changed.

Quantity rendering and player name interpolation are `PARIDADE_NATIVA`.
The blank-resource fallback, server-side stack policy, level reward, and white
NPC names are `MODERNIZACAO_COMPATIVEL`. Native NPC creation supplies raw CP 75,
which is yellow; white NPC names are deliberately a product policy, not a claim
that the native executable already does this. Historical server code awards
five CP per level, but it is supporting evidence, not native 7.48 authority.

## Quantity and split UI

Effect/add 61 is the byte quantity. Mount indices 2330–2389 use it as mount HP
and remain excluded from stack amount rendering and merging. The item visual
and its amount/refinement text are independent draw-list nodes. Both normal
grid and centered drag rendering enqueue nonempty text; teardown removes it.

Shift-click retains the existing split packet contract. The active
`client748/UI/strdef.bin` row 408 is empty. `SGridInput` therefore supplies
`Enter the quantity to split.` for absent/empty/whitespace-only captions;
nonempty resource text is preserved. No resource file was overwritten.

G18 keeps the split editor in the ordinary Carry grid. Both Shift-click and
confirmation resolve the live Carry slot and check the visible artisan's
staged positions. A reserved slot keeps its recipe and highlight. Cancellation
only restores a highlight owned by the split editor. The mount HP effect
does not qualify as a quantity. A valid stack still sends `0x2E5` with its
slot, item index and requested amount. The server applies the split and
publishes the updated cells through the existing inventory path.

## Authoritative stack policy

The existing 20-byte `0x376` intention carries the clicked target in `st/sp`
and the dragged origin in `dt/dp`; the warehouse target ID retains its native
offset. Existing player/account fences, slot validation, warehouse visibility,
range, and trade-participant checks run before merge planning.

Compatible items must have the same nonzero index, equal effects other than
quantity, and equal activation, expiry, and pause timestamps. Effect order
can differ. Reject duplicate effects, malformed empty pairs, and matching
nonempty instance UIDs.

Check item eligibility before reading instance quantity. The server uses the
legacy manual list from W2PP `_MSG_TradingItem.cpp` at `75b2b5cb4`, including
normal Repliction A–E (`4016`–`4020`). The historical `5752`–`6500` range
contains unrelated items in 7.48. Keep its explicit `5811`–`5817` entries.

The list also accepts catalog items with a positive static `EF_AMOUNT`,
shop packs `3322` and `3323`, and Gold Fairy quest items `4117`–`4121`.
By owner decision, it also accepts basic potions `400`–`409` and premium Repliction `4021`–`4025`.
Equipment, mounts, and eggs are ineligible. Manual splits, merges and Gold Fairy
pickup enforce the list. For a split, require a valid stack signature and one
positive amount on the server item before creating a UID or reserving a write.
The Gold Fairy uses the same list and the same unit rule as a manual merge.
Mob drops have no quantity effect, and each one is one unit.
See [BUG-106](../bug-register.md#bug-106--gold-fairy-drops-in-separate-slots).

For eligible Carry and Cargo items, a missing effect 61 represents one unit.
Reject explicit quantity zero. Require a free effect pair on an unmarked item.
The standalone item can remain without effect 61 until a merge succeeds.

Transfer is `min(255 - targetAmount, originAmount)`. The target retains its UID.
A residual origin retains its UID; a fully consumed origin is cleared. A full
target is acknowledged and resynchronized without swapping or writing. An
incompatible pair continues through the existing ordinary swap flow.

### Official lists

On 2026-12-25 the list was compared with two official programs. By owner decision, the list then added the 48 official IDs that exist in this catalog.
It has 249 IDs, and 174 of them are in at least one official list.
`STATICALLY VERIFIED`; no official program ran.

| Source | Eligible items | Limit |
| --- | --- | --- |
| BR 7.59 `TMSRVIN.exe` (SHA-256 `27EE313B…`), function `0x4BA420` | `412`, `413`, `415`, `419`, `420`, `2390`–`2419`, `3200`–`3220`, `4049`, `4900`–`4904`, `4906`, `4907` | 120 |
| KR 7.70+ `WYD.exe` (SHA-256 `71D2E774…`), function `0x57B670` with `ItemList.bin` | 239 catalog IDs, which include potions `400`–`409`, feeds, gems `2441`–`2444` and `697`, and runes `5110`–`5133` | 5, 10, 20, 100 or 120 for each item |

- Neither program lists Repliction `4016`–`4025`, silver coins or medals. Those are project rules.
- The BR Gold Fairy (`0x507C60`) groups only `412` and `413`. It can sell other drops automatically. This project does not copy that sale.
- The KR client contains its function but does not call it. The KR server is not available, so its use there is not proven.
- The 7.48 client has no eligibility list.
- The added IDs are `410`, `473`, `699`, `3210`–`3220`, `3324`, `3325`, `3330`, `4139`, `4141`, `4900`–`4904` and `5110`–`5133`.
- The sapphire pack `4131` is not a stack. See [BUG-107](../bug-register.md#bug-107--one-sapphire-pack-splits-into-ten).
- `4082` and `4083` stay apart. The same numbers are different items in the KR catalog.
- The limit of 255 is a project rule.

The S2 coordinator receives a detached account proposal and reserves the
account/participants. Repeated requests while pending or ready-but-unacknowledged
cannot submit or publish another mutation. Trade cancellation uses the existing
coordinated account-write path. There is no synchronous save fallback when the
coordinator is unavailable.

After durable acknowledgement, the World owner installs the two cells and sends
`0x376`, then the target and origin `0x182` snapshots. This order is mandatory:
the native acknowledgement swaps local grid cells before the authoritative
snapshots correct them. Certified rejection preserves the preimage, releases
the reservation, and resynchronizes both cells. Unknown outcomes retain failure
containment and never acknowledge, replay, or roll back a potentially committed
merge.

## Direct use quantities

One use of a stacked item spends one unit. The rest keeps its slot, UID and effects.

- This rule covers food, feed, essences, potions, bars, scrolls, powders, Repliction, fireworks and entry tickets.
- The client changes no amount. It shows the amount that the server sends after the write.
- War medals `4051`–`4055`, lottery tickets and treasure boxes have no use, and no recipe consumes them.
- `499`, `500` and feeds `2431`–`2435`, `3379` and `3380` have no effect in the catalog. The server refuses them and spends nothing.

`TestEachUseSpendsOneUnitOfAStack` uses the other 151 stackable items in both save paths.
`TestEntryTicketSpendsOneUnitOfAStack` covers Water and Nightmare tickets.

## Fixed composition quantities

By owner decision on 2026-12-25, a crafting NPC spends one unit from each staged slot. It never spends the complete stack.
Classification: `EXTENSAO_COORDENADA`. Client revision 11 is necessary for stacks in the Odin and Ehre windows.

- One stack fills one recipe slot. A recipe with seven Lac powders needs seven slots, each with at least one powder.
- The rest of a stack keeps its slot, UID and effects. The server sends the new amount after the write.
- An item with no quantity effect is one unit. Odin, Ehre and Alchemy refuse amount zero and two quantity effects on one item.
- A result uses an empty slot. If the recipe leaves no empty slot, the server refuses it before the roll and the cost.
- Alchemy keeps the UID of an exhausted first ingredient. With a remaining stack, the result receives a new UID.
- A rejected write keeps every stack.

These inputs are not single units:

| Recipe | Input | Rule |
| --- | --- | --- |
| Ehre, Mysterious Stone | `413` in slot 2 | Debit ten powders from one stack and keep the rest |
| Lindy | two `3448` packages | Spend both complete ten-unit packages |
| Ehre, purification and Spirit Stone | `3338` or `633` in slot 2 | The item is the target. Refuse a stack |
| Odin, Blessed Refinement | equipment in slot 2 | The item is the target |

The crystal weapon exchange spends one unit of each crystal `421`–`427`. Before, it removed every visible crystal.
Shout, Rune Track tickets and powder, Sephira stones and spirits also spend one unit. A sapphire pack is one item with ten sapphires.
Silver Dragon counts occupied slots of `1721`–`1725`, which are not stackable.
`TestCraftingSpendsOneUnitFromEachStack` covers every artisan with stacks, in both save paths. Alchemy uses one of its ten recipes.
On 2026-12-25 the complete Go suite, the PostgreSQL tests of the game package and the client architecture tests passed.
**CLIENT-TESTED.** Pending. The [earlier rule](../bug-register.md#economy-review-december-2026), ECON-29, refused stacks.

## Purchase and sale prices

By owner decision on 2026-12-25, an NPC price follows the amount in the stack, and scrolls and potions have no resale.
Classification: `EXTENSAO_COORDENADA`. The client needs revision 11 to show the same sale price, revision 13 for the Repliction prices, and revision 14 for the resale of Repliction D.

- The catalog price pays the catalog quantity `EF_AMOUNT`, or one unit without this effect. Five units of feed `2420` cost 3,000 gold.
- **Purchase:** catalog price × amount ÷ catalog quantity, rounded up. Then apply the skill discount. There is no [city tax](../bug-register.md#bug-129--full-audit-corrections).
- **Sale:** a quarter of the catalog price for one unit, rounded down. Then apply the skill bonus, and multiply by the amount.
- **No resale:** 134 scrolls and potions, which include healing kits, Water, Nessus, hunting and transformation scrolls, and mount potions.
  The shop slot of these items keeps its catalog price for any amount.
- By owner decision on 2026-12-26, one unit of Repliction A (`4016`), B (`4017`) or C (`4018`) costs 2,000, 5,000 or 10,000 gold.
  These three grades have no resale. The previous prices were 30,000, 80,000 and 100,000.
- By owner decision on 2026-12-26, Repliction D (`4019`) has no resale. Its catalog price stays 500,000 gold, and the previous resale was 125,000.
- By owner decision on 2026-12-27, no Repliction (`4016`–`4025`) has a resale. Premium E (`4025`) was the only one left, at 75 gold.
- By owner decision on 2026-12-27, all Repliction grades (`4016`–`4025`), the Oriharucon powder (`412`) and the hatch accelerator (`3438`)
  can be traded, sold in a personal shop and dropped. The native catalog blocked `412`, `3438` and `4016`–`4024` with effect 111. The server and the three client item lists changed together. The client needs revision 15.
- Repliction A must stay without resale, because recruit quest 16 gives 100 units to each new character.
- The unstackable `414`, `3022`, `3448`, `4131`, `4144` and `4148` also have no resale.
- `zeroResaleMerchantPrice` owns the exclusions, and `shopCatalogPrice` owns the purchase price.

| Item | Purchase | Sale without tax or skill |
| --- | --- | --- |
| `419`, one scrap | 480,000 | 120,000 |
| `419`, ten scraps | 4,800,000 | 1,200,000 |
| `2390`, 120 essences | 1,200,000 | 300,000 |
| `682`, 120 potions | 12,000 | 0 |

Before this rule, 131 pack products had no resale, because a shop sold a pack of any amount for one catalog price.
`TestNoShopProductSellsAboveItsPurchasePrice` compares the cheapest purchase with the best sale for 1,751 products in 139 shops.
It found no product that sells above its purchase price. It does not calculate crafting results.
An independent code review found no profitable conversion of goods from placed NPCs. No NPC in the public world changed its purchase price.
The catalog and drop rates predict 7,987 gold for each kill before the change and 7,921 after it, as the average of 526 monster templates.

## Gold limit

By owner decision on 2026-12-25, a character and a Cargo each hold up to 4,000,000,000 gold.
Classification: `EXTENSAO_COORDENADA`. The client needs revision 11, because older clients read gold as a signed number.

- `model.MaxGoldBalance` owns the server limit, and `field_interaction::kGoldLimit` owns the client limit.
- Gold is an unsigned 32-bit number on both sides. Packet sizes, offsets and stored data do not change.
- The type maximum is 4,294,967,295. Do not raise the limit above it without 64-bit packets.
- A subtraction below zero wraps an unsigned number: 100 − 200 gives 4,294,967,196. Each operation checks the balance first.
- `goldAfterCost` and `goldAfterCredit` make every change of a server balance. They stop at zero and at the limit, and log an error.
- `goldReward` returns the part of a reward that fits. Prices, sales and transfers are never partial.
- `TestGoldChangesUseTheCheckedFunctions` rejects `+=`, `-=` and direct arithmetic on a stored balance in the game package.
- `coin_input::MoveGold` applies the same limits to the displayed balances. `coin_input::FormatGold` shows amounts above 2,147,483,647.
- A gamble payout becomes silver bars when the total reaches the limit. One prize and the jackpot keep their own limits.
- Donate, score and lesson prices keep their separate limits of 2,000,000,000.

**Huntress discount:** the trade skill gives up to 26% on an NPC purchase, and this value does not change.
The price never goes below the gold that the item gives on use. A silver bar thus costs its full price to every class, and Eye Wax without a catalog price costs 50,000,000.
`TestPurchaseNeverCostsLessThanItsGold` compares every catalog item with the maximum discount and sale bonus.
`TestProductionContentHasNoGoldLoop` also compares each box in a real shop with its best reward. No real shop sells a box today.
The optional test shops give mount boxes without a price. Do not load `NPCGenerTest.txt` in a public channel.

## Item mouse shortcuts — October 18, 2026

- Ctrl + right click: equip from inventory or unequip into the first fitting
  inventory space, subject to the existing equipment requirements.
- Shift + right click: move inventory to warehouse or warehouse to inventory
  while the warehouse is open. Ctrl + left click remains a supported alias.
- Shift + left click retains stack splitting. Plain right click retains item
  use. A sale requires the merchant or HellGate store interface.

Ctrl takes precedence when both modifiers are held. Quick moves require an
empty cursor and a hit inside the visible relevant grid; hidden/deleted parent
panels cannot capture the shortcut. Warehouse moves also require an active
warehouse NPC ID. Destination selection respects item footprint and visible
Carry slots 0..62 or Cargo slots 0..125. For Cargo-to-Equip moves, put the
item in inventory first.

Cargo has 14 rows of 9 usable cells. Manual moves and automatic placement
share the same 126-slot limit. The account and login packet reserve the last
two of their 128 entries.

These gestures send the existing 20-byte `0x376` intention: `st/sp` is the
destination, `dt/dp` is the origin, and warehouse moves include the NPC target
ID. No optimistic grid mutation occurs; the existing authoritative server
checks and acknowledgement flow apply. Full storage or rejected equipment
does not fall through into a world action. Visible inventory and warehouse
panels take priority over the Ctrl-right world interaction menu.

Consume the left-button drop source when the swap handler claims it. The
outer mouse release can revisit the same grid after scene dispatch. That
visit has no source to send. A new drag can still move an item between the
same cells. See [R08](../bug-register.md#r08-a-mouse-release-sends-two-inventory-swaps).

Ctrl-right equipment behavior is proven in the native 7.48 binary. The
Shift-right warehouse alias and input guards are compatible project changes,
not a claim of independently established native Shift behavior. See the
[equipment and shortcut evidence](../../.agents/research/client748/flows/ui/equipment-slot-compatibility.md).
Installation, patch publication, and gameplay validation remain separate gates.

## CP and name policy

Persisted signed CP is clamped to −75…+75. Each actual level increment awards
five CP, clamped to +75. Zero rewards, EXP debt repayment without leveling,
evolution locks, and the level cap do not award CP. Multiple levels award the
corresponding multiple in the same durable character state.

All progression consumers preserve CP with level/EXP and publish the CP refresh
after their successful save/completion: combat rewards, quest rewards, quest
items, experience items, Big Cube answers, and instance quiz resolution.

Player `CreateMob` names carry `signedCP + 75` in `MobName[12]`, packet byte 30.
That byte is metadata, not display-name text. Existing entities consume CP
refreshes without recreating skins, resetting movement, or respawning. The
native palette interpolates RGB with truncation, clamps raw values above 150,
and uses black/border below 10. Signed CP zero remains yellow; +65 is nearly
white; +70 reaches the white endpoint; negative values move through red to
black. The native raw-zero red pulse remains player-only.

NPC IDs at or above 1000 always use white without a CP border, including
caret-prefixed summon/NPC names. No NPC CP is persisted or awarded.

### Player display names in the field

The coordinated revision 118 pair preserves all thirteen letters of a
character name. The server projects the first twelve into the legacy name
prefix. It encodes an optional ASCII letter in byte 13 as the letter OR
`0x80`. The client appends it only when the prefix fills twelve bytes and
the tagged value encodes a letter.

| Server message | Length | Name prefix | CP | Tagged letter |
| --- | ---: | --- | ---: | ---: |
| `0x114` owner entry | 2,104 | 16–27 | 28 | 29 |
| `0x364` player creation | 328 | 18–29 | 30 | 31 |

The same decoder supplies the field actor, character panel, and local chat
echo. The first twelve letters remain visible when a server emits a legacy
untagged field, and older clients keep their twelve-letter display. NPCs
and ghost shops use their existing plain names. Selection, stored character
names, and CP and PvP offsets retain their existing representation.

## Validation and remaining gates

### Initial correction batch (historical checkpoint)

The table below records the first inventory/CP validation, before the later S2
corrections. Its failing game gate and fixture skips are historical, not the
current acceptance result.

| Gate | Result |
| --- | --- |
| New Go CP/stack tests | Pass: 4,681 CP/level combinations, all 65,025 positive byte-quantity pairs, compatibility/admission cases, 24 merge settlement cases, and CP commit/reject/unknown publication |
| C++ architecture executable | Pass: 1,152,647 checks and static assertions; includes blank/custom split captions, text queueing, all CP bytes, NPC policies, and refresh source contracts |
| Affected Go race batch: `internal/game`, `internal/model`, `internal/wire` | Model and wire pass; game fails only the five separately documented S2 closure acceptance cases. No race report. Seven PostgreSQL-dependent leaf cases skip because this follow-up does not restart the earlier fixture. This is not a clean acceptance gate |
| `go vet ./...` and server executable build | Pass |
| Incremental Release/Win32 client candidate build | Pass; candidate only, no installed runtime overwrite |
| Real client rendering and drag/split flow | Not run; blocked by the existing no-client-execution constraint. No `CLIENT_TESTED` promotion |

The earlier full Go/race batch included an isolated PostgreSQL 18 fixture and
passed its store integration tests. That validates existing adapters, not a new
database fault-injection test of the merge's uncertain outcome. Held-worker
tests cover the new merge/CP lifecycle. The five formerly red S2 cases and the
separate fault-injection/real-client gates are detailed in
[the S2 closure audit](../server/s2-closure-audit-2026-10-07.md).

### Current acceptance checkpoint — 2026-10-07

The corrected source/tests were published in
[`83a94da7`](https://github.com/felipeletsgo/wyd748/commit/83a94da7c531ebdebe2ccc2faedbc35b3bbffd0a).

| Gate | Latest evidence |
| --- | --- |
| S2 lifecycle and full Go suite | All 15 tested packages pass with `-race -count=1 -timeout=300s ./...` and the isolated S2 PostgreSQL fixture enabled; the five original closure failures are corrected |
| C++ policies and candidate build | Initial passing checks/build above remain applicable; no later C++ change in the S2-only correction invalidated them. Not rerun as client execution |
| Other conditional fixtures | Separate read-only web-admin PostgreSQL test and optional local JSON account schema test skipped; not passing leaf gates |
| Real gameplay | User reported apparently correct behavior on October 7; no agent-observed rendering or exhaustive owner/observer, drag/split, palette and relogin matrix |
| Unknown-outcome recovery | At this checkpoint, containment was implemented. W4 later added exact-XID reconciliation, startup fencing, and verified account unlock. See the [current recovery queue](../server/critical-persistence-plan.md#current-gaps-and-acceptance-criteria) for acceptance evidence and shared-object recovery limits. |

The general user report does not promote individual catalog entries to
`CLIENT_TESTED`. Existing native records, policy tests, successful builds and
runtime observations remain distinct evidence categories.

## Changed files

Server: `stack_merge.go`, `stack_merge_test.go`, `progression_cp_test.go`,
`handlers.go`, `progression.go`, `critical_persistence_item_experience.go`,
`quest_rewards.go`, `quest.go`, `big_cube.go`, `item_instances.go`, and
`kill_rewards.go`, all under `SOURCE/SERVER/internal/game/`.

Client: `GridItemPresentation.h`, `NameColorPolicy748.h`, `SGridInput.cpp`, and
`SGridItem.cpp` under `internal/ui/`; `TMHuman.h`, `TMHuman.cpp`, and
`TMHumanUI.cpp` under `internal/game/entities/`; `TMFieldSceneWorld.cpp` under
`internal/app/scenes/`; `GridInsertionTests.cpp`, `NativeScoreHudTests.cpp`, and
the project/filter registrations, all under `SOURCE/CLIENT/TMProject748/`.

Documentation/evidence: this contract, the UI record, the existing S2 audit,
and the central documentation inventory. No files were removed. Build/test
logs and candidate executables remain in ignored build directories.
