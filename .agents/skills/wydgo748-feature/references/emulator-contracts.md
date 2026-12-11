# WYD-Go emulator technical reference

Go paths are relative to `SOURCE/SERVER/`. This reference summarizes invariants;
verify specific values and layouts against current code and tests. Working
rules live only in the root [AGENTS.md](../../../../AGENTS.md).

## Architecture and ownership

- Core gameplay packages: `model` (pure state), `wire` (bytes and framing),
  `net` (transport), `store` (PostgreSQL persistence and test JSON adapter),
  `data` (loaders and catalog validation), and `game` (actor-owned gameplay).
- Operational and web packages: `control`, `webadmin`, `playerportal`,
  `staffcontent`, `account`/`accountapi`, `authlimit`, `networkpolicy`, `lang`,
  `npccontent`, `webcatalog`, `nativebridge`, and `web/portal/` (Astro UI).
- Each `World` owns one channel's gameplay state. A standalone process runs
  one world loop. An in-process cluster runs all worlds on one shared actor.
  Sessions deliver commands and send packets through bounded queues.
- Divide features by responsibility. Handlers decode and route; domain
  services validate, stage persistence, and mutate after acknowledgement.
- `Score` is authoritative; the current coordinated contract sends 35
  `uint32` fields (140 bytes).

## 7.48 protocol boundaries

- The header is 12 bytes. Finalize/encrypt a fresh copy for each send; never
  reuse a mutated buffer for broadcast.
- Reject frames outside 12..8192 bytes and invalid checksums at the socket.
  In the game loop, require `Header.Size == len(pkt)`, check the single C->S
  allowlist in `exactInboundPacketSize` (plus explicit `inboundAlternateSize`
  variants only for verified frames such as 96-byte `0x39D` and 32-byte
  `0x7F21`), and enforce session phase.
- The client sends intentions only: a packet does not authorize damage,
  critical hits, coordinates, slots, prices, learned skills, or login state.
- Rate-limit floods per connection and count refusals with rate-limited logs;
  disconnect repeat offenders without letting logs become a denial of service.
- Keep authentication locked through former-owner settlement and fresh account
  reload (`HS-004`). Confirm the selected slot, its guild, and all 20
  shortcuts across both segments before opening the field (`HS-002`, `HS-003`).
- Preserve tagged 13-character player names on field projections (`HS-001`) and
  13-character account directory searches across portal, HTTP, and SQL
  (`PE-004`).
- Confirm in client source any action for which the UI determines the flow
  before sending a packet.
- Client 7.48 `0x213 CharacterLogin` is 36 bytes: header (12), `Slot@12`,
  `Force@16`, and `SecretCode[16]@20`. Do not reduce it to a 16-byte prefix
  merely because the emulator currently consumes only the slot.
- `0x277 ApplyBonus` is 20 bytes: `BonusType@12`, `Detail@14`, and
  `TargetID@16`. The target is essential for the type-2 skill-shop flow;
  18 bytes counts fields without the actual packet size/alignment.
- `0x27B` (16 B) requests a shop; `0x28B` (20 B) is a click/quest request
  with `ClickOk@16`.
- NPC interaction requires an existing, visible NPC within Chebyshev distance
  8.
- Player movement arrives in `0x366`; `Route[24]` is a complete planned route
  and may repeat while the client interpolates. Do not apply the mob-generated
  segment limit of `2*Speed` to players. Constrain speed hacks through a
  server-side time budget, route, terrain, and height. Share one diagonal step
  and height walkability rule across route admission, reconstruction, and
  execution (`MV-001`).
- Visibility is bidirectional: create/remove, movement, HP, death, respawn,
  and affects update observers. Scale wide party HP using maximum HP so small
  pools stay exact and `Cur <= Max` stays within positive signed wire bounds
  (`PT-001`).
- `CreateMob` materializes an entity upon entering view and carries position.
  A visual change to an already visible player uses 60-byte `0x36B UpdateEquip`
  (`ItemEff[16]@12` + `AnctCode[16]@44`) for the owner and observers. Gate
  `0x36B` on actual appearance change so support skills do not rebuild client
  meshes unnecessarily. The final 16 bytes carry dye color; recreating during
  movement causes a snap/teleport.
- Dye (volatile 186, `tint`) is a project rule: it paints only the five armor
  set pieces (item `Pos` 2, 4, 8, 16 or 32), validated server-side in both the
  direct and critical-persistence paths. Weapons, shields, capes, mounts and
  accessories are rejected; `untint` stays unrestricted so already-dyed items
  can be cleaned.

## NPCs, shops, and crafting

- `Merchant` occupies one `uint32` field in the sent score. Interpret NPC
  functions according to the current client consumer.
- Skill masters use ShopType 3; ordinary shops use ShopType 1. The client uses
  24 useful skills in a 27-slot grid.
- Some crafting windows open entirely on the client and do not send `0x28B`.
  On a composition opcode, resolve the expected crafter as existing, visible,
  and nearby; do not rely only on `Player.CraftNPC`.
- Replace stale context from another crafter with the expected one in the
  local grid.
- Client-side selector: Aylin head 55 and Agatha head 56 open in any region;
  Tiny head 68 is the global fallback; Ehre head 68 requires chunk `(19,15)`
  for the correct mode; Lindy head 67 requires `(13,13)`; Compositor head 54
  requires `(19,13)`; Odin head 67 + Merchant 8 requires `(25,13)`.
- Send the text message before `0x3A7`: `0` invalid, `1` success, `2` failure.
- Player-facing text must use the selected EN/PT locale on both sides.
  Use English fallback when a translation is unavailable. Keep protocol result
  values unchanged.
- Apply the [critical persistence contract](repository-contracts.md#persistence-and-duplication-prevention).
  Build a detached proposal and recalculate affected derived state before
  submitting it for durable commit.

## AI, movement, and world

- Player movement validates origin/destination, route bytes, terrain, height,
  and a time budget derived from server-side RunSpeed. `ActionStop`/`MoveStop`
  must not correct a position by more than a few tiles.
- Attacks through blocked terrain may be rejected using a traversable line as
  emulator hardening; document that this rule is not universal in native
  sources.
- Ordinary mobs sleep beyond 20 tiles from the nearest player in their space.
  Public mobs acquire targets within radius 4, retain them through radius 7,
  and respect leash 16. Room-wide target selection keeps its 16-tile presence
  gate.
- Measure the leash from the nearest point of the generator route.
  It limits mob pursuit only; players can target a public mob anywhere.
- A generator with `RespawnSeconds` replaces each committed death after that
  delay instead of the `MinuteGenerate` cycle.
- Perception may tick at 1 s; the attack deadline separately controls DPS.
- Every attack path revalidates `Def.IsMonster()`. `activeMobs` evicts NPCs,
  merchants, dead entities, and invalid entities.
- Native mob movement sends routes up to `2*Speed`; mob speed is capped at 4.
  Coordinate-based Action packets cause teleports and restart steps.
- HeightMap is `int8`: walking requires delta `<8`; spawn repositioning
  accepts `<50`.
- Use the spatial grid for waking/sleeping, proximity, visibility, and
  interaction. Do not scan all generators on ticks.

## Character, skills, and combat

- Recalculate runtime score after equipping, removing, dropping, refining,
  buffing, or changing a stat.
- Damage, HP/MP, and wide stats remain `uint32`; legacy projections must not
  re-enter the calculation.
- Validate that a skill is learned and check mastery, mana, cooldown, target,
  range, and type before mutating mana.
- Affects use a central lifecycle: apply/replace, recalculate, publish, tick,
  expire, and persist when necessary.
- Floating damage is separate from applied damage. Preserve the calculated
  hit even if it exceeds remaining HP.
- Summons stay outside parties and have explicit ownership.

## Inventory, critical persistence, and startup

- Inventory has 64 ABI slots and 63 usable slots. Cargo has 128 ABI slots and
  126 usable slots. Reserve Cargo indices 126 and 127.
- Never accept client price, item, effect, or slot without comparison against
  authoritative state.
- Purchases/sales revalidate NPC, merchant, visibility, and distance for every
  packet. Ordinary sales do not accept Equip/Face. Publish a drop only after
  persisting its removal from inventory.
- Autosave timing comes from current configuration/code; it is not the
  durability boundary for economy, crafting, trade, guild, premium, or
  instance rewards. Route durable mutations through detached critical
  persistence (`criticalPersistenceOwner`) with per-participant reservations,
  process lease generation locks, keyed guild/instance row checks, and bounded
  reconciliation deadlines.
- Migrated consumables and shops reserve both trade participants and cancel
  trades only after durable acknowledgement.
- Trades between two accounts require atomic multi-account persistence;
  never silently degrade to two sequential saves.
- PostgreSQL is authoritative; the JSON store in `internal/store` is a test
  adapter only. When optimizing keyed instance/guild writes, preserve
  whole-snapshot fallback behavior for adapters without row interfaces.
- Validate world content and bind game listeners before fencing the incumbent
  process. Open the worlds from PostgreSQL after fencing (`BO-001`). Join lease
  heartbeats before releasing leases on shutdown (`CL-001`).
- Keep score refreshes active where timed state (such as timed mounts) can
  expire between periodic sweeps.
- Current position does not determine re-entry; characters spawn at the
  configured entry point.

## Operational validation

Use the validation matrix in [AGENTS.md](../../../../AGENTS.md). To close an
integrated server batch, run these commands from the repository root:

```powershell
$serverCheckDirectory = Join-Path (Get-Location).Path 'build/server'
New-Item -ItemType Directory -Force -Path $serverCheckDirectory | Out-Null
$serverCheckBinary = Join-Path $serverCheckDirectory 'tm.exe'
Push-Location SOURCE/SERVER
go test -p 1 ./...
go vet ./...
go build -o $serverCheckBinary ./cmd/server
Pop-Location
git diff --check
```

Add focused `-race` and disposable PostgreSQL tests for persistence, economy,
guild, instance, or concurrency changes. The output resolves under root
`build/server/`, not under `SOURCE/SERVER/`. Check each command's exit status
before proceeding. Run this integration gate once for the affected batch;
reuse unchanged results under the root matrix.

When an action appears to do nothing, record its opcode, size, and essential
fields, reproduce once, and compare the current client and server handlers.
Native boundaries require the 7.48 evidence specified in `AGENTS.md`. Logs
must explain refusals without dumping structs or flooding every tick.
