# Cross-cutting technical contracts

Working rules and skill routing live only in the root [AGENTS.md](../../../../AGENTS.md). This
reference records product invariants; it does not claim that every flow has
passed integrated validation. Package and data paths below are relative to
`SOURCE/SERVER/`. For the client, see [client-dx11.md](client-dx11.md),
[client-ui-748.md](client-ui-748.md), and [ghidra-client748.md](ghidra-client748.md);
for builds and artifacts, see `DOCS/build-and-integration.md`.

## Architecture

### World

`World` is the sole owner of mutable gameplay state. No other package may
maintain a second source of truth for game state.

### Score

`Score` v2 is authoritative. The active wire format uses the 140-byte
`STRUCT_SCORE`, equivalent to `model.Score`. The coordinated contract is in
`DOCS/SCORE.md`; no legacy projection is active. Never derive authoritative
state from values received from the client.

### Server-side validation

Validate, where applicable: packet, size, opcode, phase, session state, target,
identity, distance, terrain, gameplay space, cooldown, item, UID, slot, price,
requirements, balance, inventory, capacity, membership, sequence, and deadline.
Do not trust packet fields merely because the client usually sends them
correctly.

## Persistence and duplication prevention

PostgreSQL is authoritative persistence. The server accepts only
`database_driver=postgres`; the JSON store remains a test adapter in
`internal/store`.

There is no automatic fallback. If PostgreSQL is configured but unavailable,
the server must fail during startup rather than start with another state.
During startup, prepare and validate world content and bind game listeners.
Then fence the incumbent PostgreSQL connections and restore world state.

Production durable mutations use detached critical persistence
(`criticalPersistenceOwner`) in this order:

```text
validate and plan -> submit and reserve -> async fenced commit -> settle on actor
```

- Capture the required preimage and recalculate affected derived state before submission.
- Verify retained participant identity and non-maintenance on acknowledgement
  before installing live state or publishing packets.
- On certified rejection (`store.IsWriteRejected`), use the operation's explicit
  failure continuation. Release reservations after it completes successfully.
- Never blindly roll back or auto-replay an indeterminate write error or panic:
  retain participant fences in quarantine until reconciliation or containment.
- Synchronous and test adapters follow `validate -> snapshot/copy -> mutate ->
  persist -> publish` with full snapshot restoration on error.
- Never publish confirmation to the client before durable acknowledgement when
  that could confirm an uncommitted operation.

Check this discipline especially for crafting, purchases/sales, trades,
premium credits, tickets, instances, rewards, ground drops, ascension,
counters, guilds, inventory, and equipment.

### Failure sequences

Use this list to design and review each durable mutation. Test the applicable rows.
Mark a row not applicable with a reason. The cited defects show why each row exists.

| Sequence | Required result | Example |
| --- | --- | --- |
| The write is rejected or its queue is full | Every reservation is released or retried. | BUG-080, BUG-081 |
| The COMMIT result is unknown | Reconciliation settles the account and the room. Other members stay unaffected. | BUG-092, BUG-101 |
| A participant disconnects or returns to selection during the write | Cleanup accepts the settled session. The participant gets no score or reward. | BUG-089, BUG-099 |
| Another action changes the same room, slot, or position during the write | The action waits, or the server refuses it without a partial change. | BUG-083, BUG-093, BUG-099 |
| The process stops before a deferred result is delivered | The result is durable and is paid exactly once after restart. | BUG-087 |
| The same intention or credit arrives again | It pays or charges once. | BUG-086 |
| Two channels act at the same time | Shared limits apply across channels. A certified conflict is retried within the time limit. | BUG-085, BUG-088 |

The [bug register](../../../../DOCS/bug-register.md#queue) owns the details of each defect.
The [recovery contract](../../../../DOCS/server/critical-persistence-plan.md#current-gaps-and-acceptance-criteria) owns retry and quarantine rules.

## Identities

```text
ClientID       = ephemeral live entity / wire identity
CharacterUID   = stable character identity
Item UID       = stable server-side identity of a materialized item
RuntimeID      = server-side gameplay-space identity
```

`ClientID` can be reused after disconnect. Do not use it as a persistent or
durable identity for ownership, persisted affects, reconnect, rewards,
resumable membership, long-lived delayed actions, or database state. Check the
risk of ID reuse for every reference that outlives the tick or session that
created it. Item UIDs never go on the wire.

## Gameplay space

`RuntimeID` is an authoritative gameplay boundary:

```text
RuntimeID == ""  -> public world
RuntimeID != ""  -> private/shared runtime
```

Dynamic entities share a space only when their RuntimeIDs are exactly equal.
Apply this rule, where relevant, to Player/Player, Player/Mob, Mob/Player,
Mob/Mob, summons, bosses, skills, AoE, affects, AI, aggro, party EXP, drops,
ground items, rewards, collision, movement, spawn, teleport, and reconnect.
Never infer gameplay space from coordinates: entities in different runtimes
may occupy exactly the same coordinates.

Global NPCs, merchants, and permanent objects need explicit exceptions when
necessary. Do not create an implicit exception merely because `RuntimeID == ""`.
`Merchant != 0` is never hostile or attackable.

## Channel ownership

Entities, spatial indexes, movement, combat, drops, shops, bosses, and
instances belong to one channel-owned live world. Channel-local IDs may repeat
in another channel. Route every entity and session lookup with channel ownership
or a stable session identity; never use a numeric live ID alone.

Enforce the same channel ownership, citizenship, restore, keyed-row,
whole-write, globals, and shutdown namespace rules across **both** supported
multi-channel topologies: an in-process `cluster` and separate standalone
channel processes sharing PostgreSQL. Never let a standalone channel world
default to channel `1` or share a durable `RuntimeID` namespace with another
channel.

PostgreSQL leases give an account one active owner across all channels.
Characters, inventory, currency, progression, and item identities use shared
authoritative persistence. Only the active owner may write them.

Guild identity, membership, leadership, citizenship, kingdom, fame, and
alliances use one global, row-versioned guild authority. A stale-version
rejection requests a reload of the affected rows. Revalidate any later retry
against the refreshed state. City, challenge, bid, war, tower, tax, and event
records remain channel-scoped, while a guild remains global.
Persistence coordination is shared, but each write carries its owning channel,
identity, and generation before completion publishes to that world.

When channel ownership changes, exercise equal local IDs in clustered and
standalone topologies. Cover the affected operation and verify isolation from
the peer. Include restart for changes to durable instance state.
See `channel_isolation_test.go`, `channel_cluster_test.go`, and
`instance_channel_process_postgres_test.go`.

## Visibility and updates

Do not use `CreateMob` to update an already visible player. Use the appropriate
incremental packets for score, affects, equipment, movement, HP, and state.
Gate `0x36B UpdateEquip` on actual appearance change so ordinary support buffs
do not rebuild client meshes or reset active gestures.
`CreateMob` is for initial materialization.
Do not replay materialization/spawn visuals during ordinary score, equipment
or affect refreshes. Preserve the native cast animation and effect lifecycle;
an update must not restart unrelated effects or interrupt a buff. Resolve
incomplete appearance state through the appropriate delta, not entity recreation.

When visibility fails in a runtime, trace authoritative entity existence and
RuntimeID, spatial-index membership, per-observer known state, and create/remove
ordering. Requiring the player to move is not recovery proof; a remaining-monster
counter alone does not show that its entities are alive, reachable and visible.

## Spatial index and hot-path caches

Use the spatial index for local queries. Do not scan all mobs or players on
frequent ticks for a spatial query. Explicitly check the complexity of each
new tick mechanic.

Do not add persistent indexes or caches without paired measurements proving a
real bottleneck. Every cache or derived index must define invalidation across
mutations, rejections, rollbacks, disconnects, and relogin, and must not mask
timed expiry (such as timed mounts or affects).

## Inventory

```text
Inventory: 64 structural slots; 63 visible slots
Cargo:     128 structural slots; 126 visible slots (126 and 127 stay reserved)
```

Do not confuse a structural index with a visible client cell.

## Authoritative data

Files under `data/` are the authoritative source of content:

- `itemlist.csv` defines items, static effects, and static item values.
- `Itemname.csv` overrides names only; it must not change semantics.
- `ItemEffect.h` defines the `ID <-> EF_*` mapping for persisted effects.
- `SkillData.csv` defines every skill parameter.

Do not duplicate file-defined values in hardcoded maps, Go tables, correction
switches, post-load overrides, or duplicate constants. Load authoritative
values from their files.

## Package responsibilities

- `model`: pure domain logic; no protocol, store, or session.
- `wire`: protocol, cryptography, serialization, and builders only; no gameplay
  rules.
- `net`: connections, sessions, and transport only; no game rules.
- `store`: PostgreSQL authoritative persistence and test JSON adapter.
- `data`: loaders and validation of authoritative files.
- `game`: actor-owned coordination and gameplay rules, split by feature.
- `control`, `webadmin`, `playerportal`, `staffcontent`, `account`/`accountapi`,
  `authlimit`, `networkpolicy`, `lang`, `npccontent`, `webcatalog`,
  `nativebridge`: operational, portal, localization, and administrative edges
  that must not hold a second mutable gameplay state.

Handlers decode, validate the basic envelope, and route. Do not put extensive
feature logic in `world.go` or `handlers.go`; create a feature-specific file
when the rules grow.

## WYD 7.48 protocol

The protocol is byte-exact. A packet is not correct merely because its fields
appear correct. When creating or changing a packet, confirm its opcode, size,
offsets, types, signedness, padding, header ID, client behavior, and, where
possible, compare it with a native packet. One missing or extra byte can make
the client or server reject the packet. Do not directly port 7.54/7.59 layouts
to 7.48.
