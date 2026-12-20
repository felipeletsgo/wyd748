# Ground items

Rules for items lying on the map: placement, lifetime and pickup rights.
Implementation: `SOURCE/SERVER/internal/game/ground_rules.go`, `world.go`
(`createGroundDropCell`), `handlers.go` (`onDropItem`, `onGetItem`).

## Evidence

| Behavior | Source | Classification |
| --- | --- | --- |
| A player drop sends the character cell at `GridX@24`/`GridY@26` of 0x272 | native client `FUN_0046247E` | `PARIDADE_NATIVA` |
| The client draws an item at cell + 0.5, height × 0.1 + 0.1, rotation × π/2 | native client `FUN_004856C3` | `PARIDADE_NATIVA` (client already matched) |
| The client ignores the `Owner` field of 0x26E | native client `FUN_004856C3` | server-only rules need no client change |
| Free-cell search: the origin, else the first free cell of the 3x3 ring (rows top to bottom, left to right); no stacking | legacy server `GetEmptyItemGrid` (W2PP), not native evidence on its own | historical rule, validated by the owner's client test |
| Monster loot goes to the killer's inventory and falls on the ground only when it is full | legacy `MobKilled` and existing server | unchanged |

## Rules

- **Player drop:** the item lands on the cell the client reports when that
  cell is walkable and within 2 cells of the server position (the server
  position trails the visual route); otherwise on the server position.
- **Client drop timing.** The first valid request can send at any tick.
  The field scene waits more than 1,000 ms after each send attempt.
  A fresh field scene starts without a recorded attempt. The elapsed-time
  check handles tick wrap and small backward clock corrections.
- **Placement:** every ground item (player drop, monster loot with a full
  inventory, instance and Uxmal rewards) uses the free-cell search above. When
  all nine cells hold items, the drop is refused ("There is no room to drop
  that item here.") instead of stacking. Cannon 746 keeps its exact cell. An
  item in another gameplay space (instance) does not occupy the cell.
  Read occupancy from the existing spatial bucket and confirm the item still owns its ID.
- **Public boss reward:** spread one unit per walkable cell in rings around
  the defeated boss. Public items and permanent fixtures occupy their cells.
- **Lifetime** — Ordinary drops, including personal loot, expire after two minutes.
  Shared public boss rewards expire after five minutes. The expiry sweep removes
  each expired item for everyone. Permanent map objects never expire.
- **Protection (owner decision, 2026-10-07):** for 60 seconds only the owner
  and the members of the owner's party may pick the item up; other players
  receive "This item belongs to another player for now.". The owner is the
  player who dropped the item, the killer for monster loot, the player for an
  Uxmal reward and the leader for an instance reward. A player who leaves the
  party loses the right; one who joins it gains it. After 60 seconds the item
  is public until it disappears.
- **Instances:** items created inside an instance are visible and collectable
  only inside that instance. Water releases its uncollected scroll to the
  public world when the room closes. The original protection and expiry still
  apply.

## Local batch 3 changes

Reject pickups at or after a nonzero expiry deadline. Suppress expired appearances.
Use the character index for all protected drops, including recovered scrolls.
Store only the owner UID. Deny other players when the index has no owner.
Resolve the viewer's runtime and time once per ground refresh.
Keep permanent fixtures visible across rooms. Refresh Magic Chamber slate colors when runtime ownership changes.

Check current party membership at admission. Require both players in the same active roster for shared pickup.
Deny shared pickup when the owner returns to character selection.
A pending claim retains its reservation.
Start deferred protection on first publication and keep the original expiry.
Use the public placement search when a private room closes. Keep blocked Water claims pending.
Send one no-space notice per affected player in a committed kill batch.
See the [local review](../bug-register.md#batch-3-local-review) for verification limits.

## Water scroll recovery

When the leader's Carry is full, the server saves the scroll with the Water
completion in the channel's runtime row. First publication starts 60 seconds
of protection, capped by the original expiry. The next runtime save records
the adjusted deadline with the room clock. Recovery uses the last committed
deadline, including the provisional value if that save did not commit.
Room closure keeps the claim and frees the room. A new room uses a different
runtime ID while the claim remains.

After a restart, an open room keeps the scroll private. A closed room's scroll
appears in the public world. Recovery uses the normal free-cell search and
retries blocked placement until expiry. During protection, the restored scroll
accepts the owner and members of the owner's current party when the owner is
online. Pickup commits the account update and claim removal together.

The client sends `0x270` with slot hint zero for ground currency. The server
credits the balance without using a Carry slot. Prefer a free cell for ordinary items.
With full Carry, allow a zero hint for a matching stack and equipped Gold Fairy.
The server checks bonus lifetime, metadata and capacity before committing any slot.
Report insufficient capacity to the player. Preserve the target on queue rejection.

An empty item in the pickup acknowledgement (`0x171`) confirms collection.
The client plays pickup feedback. The following `0x182` packets update each
affected inventory slot, including occupied stacks.

## Validation

- Go: `ground_rules_test.go` (owner, party, leaving the party, public after
  protection, free-cell order, other gameplay space, full 3x3),
  `TestPlayerDropLandsOnTheReportedCharacterCell`, and the critical drop test
  (another player refused during protection, accepted afterwards); full suite
  and `-race` for ground, drop and pickup tests passed (2026-10-07).
- Client test by the owner: pending.
