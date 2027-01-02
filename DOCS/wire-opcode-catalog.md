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
See the [field compatibility record](client/port-748-history.md#october-7-field-compatibility-follow-up).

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
confirmations use `0/1`. Sefirot composition uses `2` for a preview.
The server validates the target and its context.

<a id="kibita-quest"></a>
Kibita keeps server merchant 74. `NPCDef.MakeScore` projects the
`clientMerchant` override as role 11 in the low nibble. Head 51 bypasses
the role 11 confirmation for head 58. The 7.48 client sends `ClickOk=0`
immediately. After the citizenship quest succeeds, the character stores
the channel number. The player information command displays that citizenship.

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

`0x3CE` (TOTO purchase) is retired. The client does not send it and the server
does not accept it ([BUG-129](bug-register.md#bug-129--full-audit-corrections)). Do not reuse the number.

The server never sent 21 native packets, and the client no longer receives them:
`0x102`, `0x104`, `0x11B`, `0x11D`, `0x193`, `0x194`, `0x196`, `0x19C`, `0x1C2`, `0x1D6`, `0x292`,
`0x3A3`, `0x3AF`, `0x3B2`, `0x3B3`, `0x3B4`, `0x3BB`, `0x3CF`, `0x3D0`, `0x7A9` and `0x7B1`.
The receive boundary refuses their frames without a state change. Restore the native contract before a new use of one of them.

`0x277` (ApplyBonus, 20 bytes) uses `ApplyBonusPacket.h`. The world ignores historical BonusType 2.
Use [lesson quotes](#lesson-quotes-v2) for skill purchases.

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
After certified teleport rejection, send `0x366` effect 8 with the owner's current coordinates.
The active client cancels its route without playing a warp or changing death state.
Send this correction only to the owner. Observers keep the current scene.
Keep the current position and death state after a rejected revival.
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
Local queue acceptance starts physical attack prediction and cooldown. A rejected
physical attack keeps the selected target eligible for retry. Distance
limits floating numbers, while resolved targets still receive HP updates.
Each delayed projectile retains its originating attack's critical flag.

`0x399` uses a 16-byte `MSG_STANDARDPARM` with `0` or `1` at `+12`.
The client changes its PK state and controls after local queue acceptance.
The server applies the requested state and reports it through a message panel.

### Player cast decisions v1

GAME-05 (EXTENSAO_COORDENADA). Manual aggressive casts against players and eligible party roster casts request a decision.
The client sets a nonzero u32 sequence at +32 and u16 marker 0xC501 at +38.
The request keeps its 48, 52 or 96 byte layout. Untagged requests keep their existing flow.

Only the owner receives field packet 0x7F50 (28 bytes). Version 1 occupies +12.
Byte +13 reports refusal (0) or admission (1). The server echoes the u32 sequence at +16.
Actor, skill and target use u16 at +20, +22 and +24. Bytes +14..15 and +26..27 stay zero.
Admission starts both client timers even if the attack misses or placement fails.
A refusal releases the request. Cancellation, connection changes and expiry at 3000 ms retire pending state.
Only a matching live decision can start these timers. Deploy the pair together.

GAME-04 (MODERNIZACAO_COMPATIVEL). Use the larger absolute tile delta for primary target range.
Aggressive skills use at least three tiles. Apply the spectral bonus only against monsters before this minimum.
Other skills use at least six tiles. Party Summon checks the selected member before submission.

### Master quotes v1

EXTENSAO_COORDENADA. Reuse the Kibita v1 envelope and keep actions 1 through 3.
Skill_Master retains server role 42. Client role 11 and head 18 send a neutral
NPC click. The class master requests composition when slot 10 holds item 1742.
ClickOk 2 avoids the legacy debit on 1. The updated server treats either
composition selection as a preview. Neither selection authorizes payment.
Ordinary lesson requests retain their own opcode.

The 48-byte 0xE76 field message uses little-endian version 1 at +12,
action at +14, zero flags at +15, NPC at +16 and item at +18.
Gold, count and benefit use unsigned 32-bit fields at +20, +24 and +28.
A nonzero 16-byte token starts at +32.

- Action 4 quotes one item 3336 or 30 sapphires 697 and the recoverable points.
- Action 5 quotes one of each stone 1744 through 1751 and 30000000 gold.
  The benefit identifies the class result 1760 through 1763.

The 36-byte 0xE77 reply carries the actor ID, copies bytes 12 through 17,
clears bytes 18 and 19 and returns the token at +20. A new NPC request
retires the previous offer. Recheck range, NPC, character, inventory and
terms before settlement. Consume a matching decision once within 30 seconds.
Unsupported actions cannot settle through a plain NPC click.

### Lesson quotes v2

EXTENSAO_COORDENADA. Only master lists use version 2 in 0x7F46.
Preserve each original slot before the visual reorder. Interpret each price word as follows.

| Bits | Value |
| --- | --- |
| 0 through 15 | Skill points |
| 16 through 29 | Gold in millions |
| 30 | Waive level and mastery for both Celestial forms |
| 31 | Valid quote |

Reject unrepresentable prices. Confirm both costs, including zero, before sending 0x7F47.
Echo the original item, sparse slot, generation and terms.
Check the character, evolution, class, master and current costs before applying the learning rules.
Close the confirmation when replacing the list. Require fresh terms after a mismatch.
To retire a lesson, send 0x7F45 from server to client with version 2, master and generation.
Discard an old closure after a newer list replaces that generation.

### Commerce selection v1

EXTENSAO_COORDENADA. Keep native body offsets and little-endian integers.
Retire inbound 0x379 and 0x3CC. Keep outbound 0x379 after acknowledgement.

| Opcode | Direction | Bytes | Fields |
| --- | --- | --- | --- |
| 0x7F45 | Client to server | 20 | Merchant at 12, version at 14, generation at 16. Zero merchant closes the view. |
| 0x7F46 | Server to client | 352 | List body, merchant at 236, version at 238, generation at 240, 27 final prices at 244. |
| 0x7F47 | Client to server | 40 | Buy body, generation at 24, displayed item at 28, price at 36. |
| 0x7F48 | Client to server | 28 | Version and Carry slot at 12 and 13, request at 16, seal at 20. |
| 0x7F48 | Server to client | 36 | Require one matching seal without assets at risk. Echo selection and append the single-use token at 28. Renew it after a name rejection for the same seal. |
| 0x7F49 | Client to server | 60 | Extraction body and token at 52. Keep the editor open for 4 to 12 ASCII letters until selection returns or the player cancels. Recheck character, slot, seal UID, unique ownership and stored assets before admission. |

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

`0x39F` (PlayerChallenge, client to server, 20 bytes) requests a match.
`PlayerChallengeContract.h` places the target in `Parm1/+12` and mode
`0..3` in `Parm2/+16`. The server rejects legacy acceptance mode `4`.

`0xE73` (ChallengeDecision, bidirectional, 32 bytes) carries the prompt
and confirmation. The little-endian fields are inviter (u32/+12), mode
(u32/+16), version (u32/+20, value 1) and invitation ID (u64/+24).
A replacement gets a new ID even for the same inviter and mode.
A mismatched reply leaves the current invitation intact. See the
[match rules](guild-wars.md#noatum-and-player-challenge-runtime) for all four modes.

### Common guild recruitment fee

EXTENSAO_COORDENADA. Use 0xE7B (24 bytes) for the common recruitment fee before confirmation.
Send version 1 at +12, zero at +13, the target ID at +14 and a nonzero request number at +16.
Set +20 to zero. The server echoes the selection and returns the uint32 fee at +20.
The current common fee is 4,000,000 gold. Approval sends 0x3D5 with type zero.
Check the target identity again before approval. The server checks membership and funds on settlement.
Promotion through subcreate costs zero. It differs from direct recruitment into a subleader position.

### Mob appearance

`CreateType` is the `uint16` at `+280` of `0x364`. The server sends these values:

| Value | Actor |
| --- | --- |
| 0 | A player or a mob that enters the view, or a metadata refresh |
| 2 | A player that enters the world |
| 3 | A mob that appears in the world |

The native client tests the low 15 bits (`0x48418F`). For type 3, the client plays sound `303` for skeletons 35 and 36, the spider and the worm.
For type 2, the client shows the entry light and the level-up pose (BUG-133). Trade packets do not use this effect.
The native picture of type 3 is not implemented.

### Signed HP change

`0x18A` has 20 bytes: the current HP (`uint32`) at `+12` and a signed `int16` at `+16`.
A positive value is the heal of Aura of Life. A negative value is a periodic loss.
The server sends a loss only to a poisoned player that does not see the caster (BUG-134). The attack packet shows the number in all other cases.

### Guild invitation window v1

EXTENSAO_COORDENADA, client revision 17. Opcode 0xE7C asks the invited player for an answer.
The prompt has 56 bytes: version 1 at +12, action 0 at +13, the recruiter ID at +14 and the invitation number (uint64) at +16.
The guild name is at +24 and the recruiter name at +40, 16 bytes each, with a zero at the end.
The answer has 24 bytes with the same identity. Action 1 accepts, 2 refuses and 3 reports a busy window.
The server owns the invitation. It accepts one answer from the invited session for 30 seconds and checks all recruitment rules again.
The gold and the membership change only after acceptance. The text commands `/invite` and `/accept` do not exist.

### Ghost shop control v1

EXTENSAO_COORDENADA. Use a matched client and server for these frames.
The client publishes 0x397 (196 bytes). A duplicate publication returns the current identity.
0x39A (16 bytes) carries the DWORD clone ID at +12. Reject zero and high bits before narrowing.
Check the live owner, space and range. Return 0xE7A (208 bytes) with the 0x397 payload at +12 through +195.
Keep the title at +12, items at +36, positions at +132, prices at +144, tax at +192 and clone ID at +194.
Append version 1 at +196, three zero bytes and a little-endian uint64 visit serial at +200.

0xE79 (24 bytes) carries version 1 at +12, action at +13, uint16 clone ID at +14 and uint64 serial at +16.
The world issues separate listing and visit serials. Require the session and current binding for each request.

| Action | Direction | Meaning |
| --- | --- | --- |
| 1 | Server to owner | Confirm active listing |
| 2 | Owner to server | Stop this listing after pending writes |
| 3 | Server to owner | Confirm listing removal |
| 4 | Buyer to server | Leave this visit |
| 5 | Server to buyer | End this visit on closure or loss of visibility |

Keep 0x384 independent from the buyer panel. Actor removal clears the name until the matching actor returns.
The purchase packet and authoritative settlement checks remain unchanged.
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
| `0x7F4B` | Client to server | 44 | [Guild board request](protocol/guild-board.md) |
| `0x7F4C` | Server to client | 368 | [Guild board state](protocol/guild-board.md) |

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

### Celestial consent v1 (CLI-56)

EXTENSAO_COORDENADA. Use little-endian values and the normal 12-byte header.
Require the coordinated client before activation. Legacy 0x373 cannot settle items 5338 or 3020.

- C2S 0x7F52, 36 bytes. Send version 1, step, Carry slot and zero at offsets 12..15.
  Request (0) carries a nonzero uint32 serial at 16 and sixteen zero bytes at 20.
  Confirm (1) and cancel (2) clear the serial and echo the 16-byte token at 20.
- S2C 0x7F51, 48 bytes. Read version 1, operation, slot and result class at 12..15.
  Read item uint16 at 16, percent at 18, Fame uint32 at 20, ingredient uint16 at 24 and count at 26.
  Bytes 19 and 27 are zero. Read serial uint32 at 28 and token at 32.
- Operations 1 and 2 consume one Ideal Stone for Celestial or SubCelestial. Operation 2 also spends the class Sefirot and Fame.
  Operations 3 and 4 charge one Fury Stone and Fame on every attempt.
  Operation 4 also charges one each of the four consecutive Secret Stones from 5334.
- Keep one outstanding offer per player for 30 seconds. Consume matching decisions once.
  Reject changed inputs before entering the existing item-use and persistence flow.
