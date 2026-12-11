# Opcode and contract catalog

Sources: `internal/core/Basedef.h` and the dedicated `internal/wire/` headers
re-exported through the facade. This catalog is an inventory, not
authorization to change the protocol. The generated three-way comparison of
the native client, the TMProject client and the Go server, with the open gaps
and their recommended decisions, is the
[opcode compatibility matrix](protocol/opcode-compatibility-matrix.md).

## Identified families

| Family | Examples |
| --- | --- |
| Bootstrap/login | `MSG_CNFAccountLogin_Opcode`, `MSG_CNFCharacterLogin` |
| Movement | `MSG_Action_Opcode`, `MSG_Action_Stop_Opcode`, `MSG_Motion_Opcode`, `MSG_AirMove_Start_Opcode` |
| Inventory | `MSG_DeleteItem_Opcode`, `MSG_SplitItem_Opcode`, `MSG_UseItem_Opcode`, `MSG_UpdateEquip` |
| Trade/bank | `MSG_Trade_Opcode`, `MSG_CloseTrade_Opcode`, `MSG_Withdraw_Opcode`, `MSG_Deposit_Opcode` |
| Combination | `MSG_CombineItem_Opcode`, `MSG_CombineItemAylin_Opcode`, `MSG_CombineItemAgatha_Opcode`, `MSG_CombineItemTiny_Opcode` |
| Quest/mission | `MSG_Quest_Opcode`, `MSG_Mission` |
| Events | `MSG_Ping_Opcode`, `MSG_DelayStart_Opcode`, `MSG_SysQuit_Opcode` |

## Current dispatch

Network entry point: `platform/windows/CPSock.cpp`. Packets are framed as
`MSG_STANDARD` and forwarded to the `ObjectManager`/scene. The global
`ReceivedPacketDispatch.h` gate checks actual size, declared size, and opcode
for extracted contracts before legacy callbacks. `ExpectedSize`, rather
than this summary, lists the opcodes currently covered.

The first isolated receive contract was `MSG_ReqTransper_Opcode` (`0xFAA`),
52 bytes, in `CharacterTransferPacket.h`. `ReceivedPacketDispatch.h` checks
actual/declared length and opcode before traversal in `ObjectManager`.
Unregistered opcodes retain the previous fallback. The transfer evidence
record distinguishes native claims from local hardening. WYD-Go accepts
`0xFAA` only during selection, at exactly 52 bytes, and replies with
`Result=4` (the client's generic error) without changing the account or
slot, followed by a `0x101` notice ("Character transfer is not available on
this server.") because `Result=4` alone shows "Unknown error.". This ends the
client's wait but does not implement transfer to the Integrated server (owner
decision 2026-10-07: keep it unavailable).

Other contracts at this entry point include `0x182` (SendItem, 24 bytes),
`0x101` (MessagePanel, 108 bytes), `0x102/0x104` (opaque messages, 116/152
bytes), and `0x333` (local chat, 108 bytes). Dedicated `internal/wire`
headers hold their structs and assertions and are re-exported by Basedef.
Validation uses the view's actual length and the header's Size and Type;
callbacks retain the original borrowed buffer. Other opcodes still depend
on their consumers.

The coordinated extensions `0x105/0x106` also require 108 bytes here.
`IndexedMessageContract.h` declares their opcodes and refers to the chat
envelope without duplicating the struct. ID, selector, index, and CSV remain
in the scene parser; these extensions are not native-message parity.

`0x52A` (server/channel migration, 80 bytes) uses
`ServerMigrationPacket.h`. The network entry point validates the frame
before the field saves its image. The disconnect callback alone consumes
the saved ticket inside the request window. The reconnection handler
validates the TID's numeric prefix with `ParseMigrationServer` (bounded to
52 bytes, with overflow and capacity checks) and the local group before
resolving the server endpoint. The ticket suffix remains opaque. See the
[login transfer flow](login-dispatch.md#in-world-channel-transfer).

`0x334` (whisper/channel/mail, 128 bytes) uses
`WhisperMessagePacket.h`, with the name at offset 12, text at 28, and color
at 124. `ReceivedPacketDispatch` validates the envelope before the existing
handlers. The server resolves explicit destinations as private after command
and character-info handling. Only an empty destination selects a channel
by prefix. The receiving scene and entity handlers use color 1 for group
chat and color 3 for the guild, global, channel, and citizenship prefixes.
Private text retains these prefixes and uses the whisper filter. The
actor receiver wraps the formatted row at a character boundary within
55 bytes. The scene receiver retains its 43-byte body boundary. The
`!` letter route keeps its existing behavior. An eligible `/srv` request uses
the Color field to opt into a correlated `0x101` source refusal. See the
[login transfer flow](login-dispatch.md#in-world-channel-transfer). Shout opcode
`0xD1D` has its own exact gate: `ReceivedPacketDispatch.h` requires
`sizeof(MSG_MessageShout)` (108 bytes) before the shout handler.

`0x3AE` uses `DelayStartPacket.h` for the shared 16-byte ABI. SysQuit names
`Parm=0` in the System/close paths; DelayStart retains values `1/2` for
portal/teleport transitions and return. The native gate does not enumerate
this opcode, so the 16-byte server-to-client validation documents the
coordinated WYD-Go response and preserves the existing callback without
expanding the native claim.

`0x194` uses `BillingNoticePacket.h`: a 16-byte server-to-client frame with
four opaque payload bytes. The client marks billing and displays localized
message 132; WYD-Go has no emitter or charging rule for it.

`0x37D` uses `PartyAddPacket.h`: a 40-byte server-to-client frame with `PARTY`
at `+12` and a final reserved field at `+38`. The gate preserves the existing
Party-panel insertion callback; invitation, removal, and confirmation are
separate contracts.

The `PARTY` payload shared with `0x37F` carries maximum HP at `+16` and current
HP at `+18` as signed 16-bit display values. WYD-Go keeps pools through 32,000
exact. For larger pools, it caps the compressed maximum at 32,767 and uses
the same scale for current HP.

`0x37E` uses `PartyRemovePacket.h`: a 16-byte bidirectional frame with `Parm`
at `+12`. Zero clears/dissolves the list; another value identifies the
removed member. The gate preserves the callback without changing server
authority over the party.

The server requires exactly 16 bytes and validates the complete DWORD before
converting it to a live `uint16` identity. Zero or the requester's own ID
requests voluntary leave; removing another member still requires the current
leader and matching party membership. High-word aliases are rejected without
membership changes or response packets.

`0x37F` uses `PartyRequestPacket.h`: a 44-byte bidirectional frame with the
leader's `PARTY` snapshot at `+12` and int32 TargetID at `+40`. Existing
client and server handlers continue to revalidate invitation, destination,
range, and party state.

The internal target parser now requires the same exact 44-byte envelope as
public ingress, with a nonzero target no greater than `0xFFFF`. The unused
48-byte/WORD-at-`+44` fallback from later sources has been removed. This and
the removal-target guard are `MODERNIZACAO_COMPATIVEL`, not protocol changes.
See [party intention validation](client/port-748.md#party-intention-validation)
for the regression coverage and runtime boundary.

`0x3AB` uses `PartyAcceptPacket.h`: a 32-byte client-to-server intention,
with short `LeaderID` at `+12`, `LeaderName[16]` at `+14`, and a reserved WORD
at `+30`. Both client senders preserve the existing flow; there is no
server-to-client route for this opcode.

`0x36A` uses `MotionPacket.h`: a 20-byte bidirectional frame with short
`Motion` at `+12`, short `Parm` at `+14`, and float `Direction` at `+16`.
The server reconstructs player emotes using the authoritative ID and keeps
special effects in the server-to-client direction.

`0x369` uses `MissingEntityRequestPacket.h`: a 16-byte client-to-server
intention with short `MobID` at `+12` and a reserved WORD at `+14`. Action
and Attack use the same type; the server limits responses to visible,
nearby, authorized entities. Offline shop recovery requires public gameplay
space, including when the shop was previously visible to the requester.

`0x289` uses `RestartRecallPacket.h`: a 12-byte client-to-server request
consisting only of `MSG_STANDARD`. Death and recall retain their timers;
the server still decides HP, position, score, and cooldown.

`0x3A0` uses `KeepalivePingPacket.h`: a 12-byte client-to-server keepalive
consisting only of `MSG_STANDARD`. Field sends the local ID, SelectChar uses
zero, and the server records activity without replying.

`0x291` is a 16-byte client-to-server notification with the village index
at `+12`. `ChangeCityPacket.h` retains its layout. Go accepts the notification
and derives the city from the authoritative player position. The active client
relies on server-confirmed movement and teleport updates for hometown binding.
See the [field compatibility record](client/port-748.md#october-7-field-compatibility-follow-up).

`0x290` uses `ReqTeleportPacket.h`: a 16-byte client-to-server intention with
the reserved DWORD at `+12` set to zero. `case 16` of portal confirmation
retains the `0x10` attribute gate; the server still decides destination,
price, gold, and persistence.

`0xAD9` uses `AirMoveContract.h` and `MSG_STANDARDPARM2`: a 20-byte
client-to-server intention with the character's `Header.ID`, route `0..4`
in `Parm1/+12`, and start mode `1` or end mode `2` in `Parm2/+16`. It carries
neither NPC ID nor destination. The server validates the visible NPC and
origin chunk, stores the flight, and publishes only the native route's final
point after the corresponding end. The client starts the flight after local
queue acceptance. It keeps completion pending after queue rejection and
applies the server's destination or position correction through the existing
action handlers. See
[the air-move contract](../.agents/research/client748/flows/transport/airmove-contract.md).

`0x28B` uses `UseNPCPacket.h`: a 20-byte client-to-server intention with
`TargetID` at `+12` and `ClickOk` at `+16`. A quest click requires a target
ID of at least 1000. Merchant type 8 follows the quest route. Clicks and
confirmations use `0/1`. The server validates the target and its context.

`0x28C` uses `GuildDeprivatePacket.h`: a 16-byte client-to-server intention
with the member's `TargetID` at `+12`. The expulsion confirmation case keeps
the contract; the server remains authoritative for rank, target, and
persistence.

`0xE0E/0xE12` use `GuildRelationPacket.h`: 20-byte client-to-server
intentions with the local guild at `+12` and target guild at `+16`.
Confirmation cases retain native values; war, alliance, leadership, and
persistence remain server-authoritative.

`0xED7/0xED8` use `ServerWarLetterContract.h`: 16-byte client-to-server
intentions with the integer target channel in `Parm/+12`. In the native
client, items 4030/4031 first open the modal in modes 9/10; the packet is
sent only after confirmation. WYD-Go recognizes both requests in the world
phase (`internal/game/server_war_letters.go`): it checks the session ID, a
positive channel, and that the matching letter is in the inventory, then
replies that server war is unavailable. The letter is not consumed. There is
no authoritative cross-instance coordination, so inter-channel war itself is
not supported.

`0x28F` uses `ChallengeConfirmPacket.h`: a 20-byte client-to-server
confirmation with `Parm1` at `+12` and `Parm2` at `+16`. Native confirmation
retains `Parm1=m_dwTID` and `Parm2=0`; the server still decides contest rules.

`0x116` (character logout confirmation, 12 bytes) uses
`CharacterLogoutConfirmPacket.h`. It follows the account snapshot on success.
When the active field receives this header alone, it validates the character
ID and copies score, equipment, and EXP before it opens character selection.

Client-to-server request `0x215` uses `CharacterLogoutRequestPacket.h` and
the same 12-byte envelope, but it lies outside `ReceivedPacketDispatch`
because it is outbound. The FieldScene five-second timer fills in the local
ID and sends the request. After commit, the server sends `0x10A` followed by
`0x116`. See the [selection return contract](login-dispatch.md#return-after-a-committed-character-change).

`0x114` (CharacterLogin confirmation, 2,104 bytes) uses
`CharacterLoginConfirmContract.h`. The gate validates only the envelope;
selection still interprets Pos/MOB/Slot/ClientID/Weather/ShortSkill and
sidecars before rebuilding FieldScene. WYD-Go writes the current world weather
at `+1244` (`PutEnterWorldWeather`); the client accepts 0–3 and treats other
values as clear.
WYD-Go writes shortcut slots 0–3 at `+1004` inside MOB and slots 4–19 at
`+1246` in the confirmation. The client combines both segments before it
creates the field scene. The following `0x378` sends the same twenty stored
shortcut bytes at `+12` and refreshes the belt.
See the [entry confirmation](login-dispatch.md#character-entry-confirmation)
for slot and guild binding and the [player name projection](client/inventory-stack-and-cp-contract.md#player-display-names-in-the-field)
for the owner and observer layouts.

`0x18B` (world weather, 16 bytes, `MSG_STANDARDPARM`, native receiver
`FUN_00492e7d`) uses `WeatherPacket.h`; `ReceivedPacketDispatch` validates the
size and `OnPacketWeather` ignores values outside 0 clear, 1 rain, 2 snow and
3 heavy snow. WYD-Go sends it when the scheduled weather changes and to every
player whose client still shows another value (`weather.go`). Skill damage
uses `SkillDamageWeather` on the client and `skillWeatherAt` on the server:
heavy snow counts as snow and fields 27–30 × 21–24 always count as snow.

Integrity probe `0x1C1`/`0x2C2` uses `ClientIntegrityArrayContract.h`:
24 bytes, Category at `+12`, ByteOffset at `+16`, and Value at `+20`.
Reception validates only `0x1C1`; the handler builds a `0x2C2` response,
preserving the received category and offset and promoting the signed byte
to int32.

`0x3CE` (TOTO purchase, 36 bytes) uses `TotoPurchasePacket.h`. The client
validates local fields and closes the panel after sending; price, shop,
item 4147, gold, UID, effects, and rollback are exclusively WYD-Go's
responsibility.

`0x277` (ApplyBonus, 20 bytes) uses `ApplyBonusPacket.h`. `BonusType=2`,
`Detail`, and `TargetID` express purchase intent; the server decides skill,
points, prerequisites, cost, and persistence.

`0x373` (UseItem, 36 bytes) uses `UseItemPacket.h`, with source at
`+12/+16`, destination at `+20/+24`, cell at `+28/+30`, and ItemID at `+32`.
The client sends an intent and applies inventory changes from server
snapshots. Automatic HP and MP potions require `EF_VOLATILE=1`. Mount
food requires `EF_VOLATILE=15` and targets Equip slot 14. When a selected
item fails this check, the automatic routine can try its next task.

The F hotkey also uses `UseItemPacket.h`/`0x373/36`: SourType=1, normalized
position, zeroed destinations, current GridX/GridY, and ItemID=0. Selecting
the consumable compatible with Equip[12] and enforcing cooldown belong to
Field. This shares the wire format with the E potion; it does not get a
second struct.

`0x399` (PK Mode, 16 bytes) uses `PKModePacket.h`: `Parm` at `+12`, valid
domain `0/1`. The server applies the state before PvP and confirms it via
`MessagePanel` (`0x101`); the 7.48 client does not dispatch a `0x166`
response. Absence of an optional control does not change the wire format or
interrupt the toggle.

`0x378` (SetShortSkill, bidirectional, 32 bytes) uses
`ShortSkillSnapshotContract.h`: twenty shortcuts occupy `[12:32]`. The
client sends the entire array; the server removes unlearned skills and
returns the authoritative snapshot. Before `memcpy` and rebuilding both
pages, the receive gate requires actual/declared sizes and both opcodes.

`0x366/0x367/0x368` share `ActionFrameContract.h` and a 52-byte envelope:
PosXY at `+12`, Speed at `+16`, Effect at `+20`, TargetXY at `+24`, and
Route[24] at `+28`. The receive gate requires the complete frame before
`TMHuman` chooses movement, stop, or Illusion; semantics and authority
remain with WYD-Go.
The receiving actor rejects destinations outside the active world
coordinates `0..4095`. A valid field warp applies the position and
owner state even when the effect container is unavailable.
For ordinary player movement, the server and client use speeds 1 through 7.
The server takes the speed from the character score. It uses the same limit
for step timing and the observer frame.
The interpolation handler commits a route only after it can use the supplied
steps, reach the target locally, or bridge to the packet's route. A failed
plan preserves the actor's current movement and stop state.

WYD-Go applies one terrain rule to explicit steps, reconstructed routes,
reused route prefixes, and scheduled movement. The destination must be
walkable with a signed height difference below eight. A diagonal also needs
one orthogonal neighbor that meets the same rule from the step origin.
The server checks the current terrain again before it applies each step.

`0x39D/0x39E/0x36C` use `AttackFrameContract.h`: native prefixes of
48/52/96 bytes for one, two, and thirteen targets, with the damage list at
`+44`. The active pair also accepts coordinated wide-damage extensions:
physical `0x39D/52`, `0x39D/60`, `0x39E/64|68`, and `0x36C/108..156` in
steps of four with `DMGX`. The gate requires actual size, `Header.Size`,
and the opcode's allowed size set to match before `OnPacketAttack`;
calculation and publication remain authoritative in WYD-Go.
Local queue acceptance starts attack prediction and cooldown. A rejected
physical attack keeps the selected target eligible for retry. Distance
limits floating numbers, while resolved targets still receive HP updates.
Each delayed projectile retains its originating attack's critical flag.

`0x399` uses a 16-byte `MSG_STANDARDPARM` with `0` or `1` at `+12`.
The client changes its PK state and controls after local queue acceptance.
The server applies the requested state and reports it through a message panel.

`0x376/20` and `0x379/24` use `InventoryTransactionContract.h`. SwapItem
carries source/destination at `+12..+15` and TargetID at `+16`; Buy carries
the merchant at `+12`, sparse shop cell at `+14`, Carry at `+16`, and Coin at
`+20`. Beyond envelope validation, the client applies the same domains as
WYD-Go: Equip `0..15`, Carry `0..62`, Cargo `0..125`, and shop cells
`0..8`, `27..35`, or `54..62`. WYD-Go also rejects the face slot (Equip 0) as
a swap endpoint; client face-slot handling is tracked separately (A04-03).
A successful swap is completed by `0x376`;
`0x182` resynchronizes cells after rejection. A successful ordinary purchase
sends `0x379`, then the committed Carry slot (`0x182`) and gold (`0x337`).
The client can apply the slot and gold after closing or switching shops.
An accepted Carry snapshot updates one local slot before the grid projection.
[Carry update evidence](bug-register.md#b0911-the-carry-update-copies-the-inventory-array-onto-itself)

`0x387/0x388` (Cargo gold withdrawal/deposit, bidirectional, 16 bytes) use
`CargoGoldTransferContract.h`: the `uint32` amount occupies `+12`. The gate
requires the full envelope before `OnPacketWithdraw`/`OnPacketDeposit` casts.
WYD-Go validates and persists the transfer, returns the same opcode/amount,
then reconciles balances with authoritative `0x339` and `0x337` frames.

`0x383/0x384` (trade offer/closure, active pair bidirectional, 156/12 bytes)
use `TradeSessionContract.h`. The [native session trace](../.agents/research/client748/flows/transport/trade-session-envelope.md)
resolves their human consumers, offer field reads, model-first closure, and
outgoing invitation/acceptance, item insertion, gold, checks, and closure sends.
The server binds each pending trade invitation to its recipient's session and
character. Accept only before the 30-second deadline.
The adapted closure clears local opponent/check/hover state even without a
UI container; only panel cleanup depends on UI availability. Native insertion
searches fifteen slots, copies one eight-byte item, and stores the low byte
of Carry `x+9*y` at 132; hiding fills positions with raw `0xFF`.
Item/gold changes revoke checks;
the native check cooldown is 2000 ms. Outgoing call sites independently prove
156/12-byte sizes. Overall evidence remains `TRACED`: active item-removal
interaction parity, full native input-domain validation, and live invocation
of the native size-policy table remain open. Existing active exact-size gates,
supported removal snapshots, and server-owned inventory/gold validation are
unchanged; no new opcode or contract is introduced by this evidence batch.
The additional native grid drop/move bodies directly emit `0x37A`, `0x378`,
`0x373`, or `0x376`, not `0x383`; right-button guards exclude local offer
grids. Drop fallback scene delegation remains outside this negative claim.
These routes therefore do not establish native item-removal interaction
parity and do not justify removing the active server-validated intention.

`0x386` (first trade-check acknowledgement, S->C, 12 bytes) uses
`TradeCheckConfirmationContract.h`. It has no payload; `Header.ID` selects
the acknowledged human. The [native receiver and control-write evidence](../.agents/research/client748/flows/transport/trade-check-confirmation-contract.md)
resolves the local `MyCheck` feedback. WYD-Go acknowledges the owner and
publishes a checked `0x383/156` offer to the peer without transferring items
or gold. Repetition, revocation, invalid offers/sessions, exact decrypted
responses, and absence of first-check persistence are covered by the published
`trade_check_contract_test.go` tests. The native size-policy table entry is
confirmed, but its live transport invocation remains unresolved.

`0x39F` (PlayerChallenge, bidirectional, 20 bytes) uses
`PlayerChallengeContract.h`: the other player occupies `Parm1/+12`, and
the mode occupies `Parm2/+16`. The same envelope carries initial intent
(`0..3`), the invitation sent to the target, and acceptance (`4`). The
gate requires the full frame before `TMHuman::OnPacketReqRanking`; WYD-Go
remains authoritative for lifecycle, range, expiration, and one-time use.
WYD-Go declines all match modes at acceptance and informs both participants
when the invitation is current. A stale response preserves any newer
invitation. The inviter session binds the invitation across player ID reuse.

`0x397` (AutoTrade, bidirectional, 196 bytes) uses `AutoTradeContract.h`:
description at `+12`, twelve items at `+36`, positions at `+132`, prices at
`+144`, fee at `+192`, and target at `+194`. The gate requires the exact
envelope before Field terminates the description, copies the snapshot, and
materializes offers. Validation and persistence remain with WYD-Go.

`0x39A` (ReqTradeList, client to server, 16 bytes) carries the shop target
as a DWORD at `+12`. WYD-Go rejects zero and values above `0xFFFF` before
narrowing to its live entity identity, so high-word aliases cannot select a
registered ghost shop or replace the buyer's browse binding. A valid request
still checks shop range and its live owner binding before sending the existing
`0x397` snapshot with the virtual clone ID. This is internal server hardening
(`MODERNIZACAO_COMPATIVEL`), with no wire-format or purchase-contract change.
See [the browse validation record](client/port-748.md#auto-trade-browse-target-validation)
for the regression coverage and runtime boundary.

`0x2CD` (16-byte client-to-server query) and `0xDC3` (52-byte
server-to-client CapsuleInfo) form the Celestial Capsule round trip.
`CapsuleInfoContract.h` fixes CIndex at `+12`, class/level at `+16/+18`,
attributes at `+20..+26`, two masteries at `+28`, nine skills at `+32`, and
quest at `+50`. The old 7.69 facade had four masteries and 56 bytes; the
ABI and gate now match WYD-Go's 7.48 builder, which checks account and seal
ownership before replying.

The skill words use zero for an empty slot and `0xFFFF` for TransKnight skill
ID zero. Other skill IDs keep their wire values. Older clients skip the
reserved word, and the current client accepts earlier summaries. The tooltip
tracks the requested capsule ID in the field session. It replaces the visible
summary only for the pending capsule under the cursor.

Move filled seals from the character's Carry to Cargo before sealing.
The server refreshes the selected item and explains this requirement when
the character still carries a filled seal.

Sealing commits the empty character slot, filled Cargo seal and removed
character sidecar together. The server retains the old character identity
through acknowledgement to clear world ownership. Selection updates follow
only while the session is open.

The Nightmare tooltip requests the clock with a `nig` whisper. It shows the
localized loading label until an `!!HHMMSS` notice supplies the time. The
visible countdown uses elapsed time and redraws each second. The clock
request retains its 60-second throttle.

`0x1BF` (Gamble result, 36 bytes, server to client) and `0x2BE` (wager,
20 bytes, client to server) use `GamblePacket.h`. Result, prize, and jackpot
are copied to the UI; balance, pool, and RNG remain server-authoritative.

`0x3A7` (composition result, 16 bytes, server to client) keeps the result
DWORD at `+12`. It uses the existing results 0, 1, and 2. The completion
closes the initiating artisan panel when that opening is still active.

Each result has one outstanding request per connection. The client reserves
its slot when the socket queues the request. Closing a panel or reloading the
field detaches the local view. A ten-second timeout warns the player and
stops the pending reel. The slot remains reserved until a terminal response
or a new connection. A valid detached Gamble result updates both jackpots.

`0x101` can carry a certified rejection for either action
(`EXTENSAO_COORDENADA`). Keep ID 0 and the 108-byte size. The localized
CP1252 text ends by `+99`. Bytes at `+100..103` are `WYDR`, `+104` is
version 1, and `+105` is 1 for composition or 2 for Gamble. The final two
bytes are zero. Older clients display the same notice. The field receiver
releases only the matching slot. Ordinary notices and uncertain writes
cannot authorize a retry. The server ignores a repeated request while its
original action is pending.

`0x7F10` carries quiz instructions (148 bytes, server to client). The
version at `+12` is 1, the kind at `+14` is Close (0), Show (1), or
Retry (2), and the 16-byte round token starts at `+16`. Show supplies
10,000 ms at `+32`, a 96-byte terminated question at `+36`, and four
32-bit choices at `+132`. Retry supplies 1–10,000 remaining milliseconds
at `+32` and an increasing positive 32-bit serial at `+132`. Its other
payload bytes after the time field are zero.

`0x7F11` carries version 1, a choice index from 0 to 3, and the token
(36 bytes, client to server, with a zero DWORD at `+32`). The client
keeps the original deadline on local enqueue failure. After enqueue, it
accepts a Retry only for the pending token with a newer serial and time
remaining. Retry preserves the choices and can shorten the deadline.
Close settles the token. Older clients ignore kind 2 and still receive
the localized busy notice. Show, Close, and Answer retain their wire
layouts. Retry is `EXTENSAO_COORDENADA`.

`0x338` (CNFMobKill, 24 bytes, server to client) uses
`MobKillConfirmPacket.h`: Hold/FakeExp at `+12`, victim at `+16`, killer at
`+18`, and uint32 EXP at `+20`. The gate validates the frame before Field
applies EXP/Hold and visual death.

`0x337` (UpdateEtc, 36 bytes, server to client) uses
`UpdateEtcPacket.h`: Hold at `+12`, EXP at `+16`, LearnedSkill at `+20`,
WORD points at `+24..30`, and gold at `+32`. The full Score remains in
`0x336`; CP/Chaos does not occupy this compact snapshot.

`0x3CA` (Premium Firework, 36 bytes, server to client) uses
`PremiumFireworkPacket.h`: eight reserved bytes at `+12` and a 10x10
LSB-first bitmap occupying 16 bytes at `+20`. The server publishes only
after validating and persisting consumption; the scene and effect container
own the visual effect.

Request `0x3C9` uses `PremiumFireworkUsePacket.h`: 52 bytes,
source/destination equivalent to UseItem, ItemID at `+32`, and bitmap at
`+34`. The server validates the final two bytes, bits outside the grid,
item, position, and cooldown. The client keeps the drawing on local queue
rejection. The server's slot update owns inventory changes.

## Retired and incomplete legacy paths

- Repurchase (`0x3E8`) is intentionally excluded. The Go server rejects the
  request; the client no longer handles a repurchase response or offers a
  repurchase shop. Ordinary merchant sales remain final. Do not confuse this
  opcode with a one-second timer constant that has the same hexadecimal value.
- The later numeric AccountLock/secondary-password flow (`0xFDE/0xFDF`) was
  removed from character selection. This does not remove the separate
  character-deletion password prompt. Neither feature should be documented as
  an active 7.48 login gate.
- The imported drop-list request/response (`0xA08`) has no 7.48 server
  contract. The client no longer sends or dispatches that opcode.
- Alternate composition `0x2C4` remains unsupported. The Shany click does
  not open shared mix panel 5. Lindy uses `0x2C3` and Odin uses `0x2D2`.
  [Artisan routing check](bug-register.md#npc-and-panel-routing-follow-up-2026-12-09)
- The `0xED7/0xED8` war-letter client requests retain the native envelope
  described above. Like `0xFAA`, the server validates them and answers only
  that the feature is unavailable; there is no cross-instance war.
- The `0xFAA` transfer request receives only an unavailable response. It is
  not a transfer implementation.
- The inherited `0x37A` sale receive callback has a
  [native 20-byte envelope](../.agents/research/client748/flows/transport/legacy-sale-confirmation-envelope.md)
  and an exact-size receive gate. The native field receiver and consumer are
  traced; the current server does not emit this response and continues using
  authoritative item/gold snapshots. Full native sale UI/price parity and
  executable-client validation are not claimed.
  The response's quarter-price reduction bands are proven from retained
  instructions and retained in `NativeSalePrice.h`, without intermediate
  float32 rounding. `NativeSaleQuote.h` retains the historical grid-type-3
  quote and special-item overrides. The shared core type-38 lookup implements the proven
  signed effects, special-domain exclusion, and catalog-only mount paths, with
  automated fixtures. Only `EF_VOLATILE` in `BASE_GetItemAbility` delegates to
  it; other ability types and full consumer lifecycles are not approved by this evidence.
  Current integrated sale displays use `ServerSaleQuote.h` to follow Go's
  existing merchant, passive and tax policy. Item 412 has no display-only
  override. New `0x7F40` version-1 intentions carry 32 bytes, including the
  expected net price and complete item value. Go rejects stale quotes before
  persistence. Sale validation and certified write rejection preserve open
  trade offers. After a successful save, Go closes the trade and publishes
  the sale's item and gold snapshots. See the
  [versioned contract](client/port-748.md#authoritative-item-use-and-merchant-display-2026-11-02).

## Drop list and Party Manager

| Opcode | Direction | Bytes | Contract |
| --- | --- | ---: | --- |
| `0x7F41` | Client to server | 904 | [Drop list query](protocol/drop-list.md#wire-v1) |
| `0x7F42` | Server to client | 716 | [Drop list result](protocol/drop-list.md#wire-v1) |
| `0x7F43` | Client to server | 60 | [Party Manager request](protocol/party-manager.md) |
| `0x7F44` | Server to client | 580 | [Party Manager state](protocol/party-manager.md) |

## Migration rules

- Re-export an opcode through the facade while legacy consumers remain.
- Validate size before reinterpreting a buffer.
- Do not infer semantics from the opcode name alone.
- Record the caller, consumer, and fallback for each migrated entry.
- Add a truncated-packet test before moving a handler.

<a id="packet-fixtures"></a>
## Shared packet fixtures

<a id="packet-fixtures-748-packet-corpus"></a>

The shared canonical corpus is in `../../testdata/protocol/`. It contains only
plaintext frames whose origin and layout have been confirmed for the tested
boundary, or explicitly versioned coordinated extensions. Consumers strip
comments and whitespace before decoding the hex.

- `send_item_0x182_24.hex`: a 24-byte `MSG_SendItem` frame validated against
  the native 7.48 contract and consumed by Go and C++ tests to prevent drift.
- `kefra_portal_0x7f30_alive.hex` and `kefra_portal_0x7f30_defeated.hex`:
  16-byte [Kefra portal v1](protocol/kefra-portal.md) snapshots, consumed by both
  implementations. These are coordinated-extension fixtures, not native
  captures. They normalize the transport keyword, checksum and tick to zero.

The movement-capture corpus, which still has a server-only consumer, remains
in `SOURCE/SERVER/internal/game/testdata/packets/` until that consumer migrates.
Do not duplicate a fixture in both source trees.

Do not add dumps taken after a `PacketProtocolV754` bridge as though they
were raw client wire. In particular, native `MSG_AttackOne` and `p39D_754`
use different offsets in some reference trees. Add a new combat capture only
after comparing it with the constructor in the currently distributed
`WYD.exe`.
