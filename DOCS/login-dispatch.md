# Login and character-selection dispatch

## Client build admission for 7.48.2

Classification `EXTENSAO_COORDENADA`. The 7.48.2 full client starts at
revision zero with identity `0x07480000`. Game protocol `748`, the 116-byte
login packet, and both field offsets stay the same. The server checks the new
prefix `0x0748` before authentication. Builds from prefixes `0x02EC` and
`0x5747` receive the existing update message.

The launcher counter starts at `48200`. Each mandatory patch raises the
client revision and the server minimum together. Revision N maps to counter
`48200 + N` within the launcher range. Activate the new minimum after the
full client is available and the reset feed is verified. See the
[7.48.2 full-client reset](client/launcher.md#7482-full-client-reset) and
[current deployment state](current-state.md).

## Client build admission — contract v2, release line 7.48, 2026-10-23

The 7.48.2 full client supersedes this contract's release prefix.

Classification: `EXTENSAO_COORDENADA`. The owner reset the client version for a
new full client (the multilingual client). Contract v2 keeps the v1 envelope,
gate placement, rejection message and socket lifecycle below unchanged and
replaces only the identity at byte 44:

- upper 16 bits: release line `748` (`0x02EC`), equal to the protocol word;
- lower 16 bits: the line's revision, shown to players as three digits.

The reset started at `0x02EC0001`, which is **7.48.001**, with server prefix
`0x02EC` and minimum revision 1 and launcher counter `[VERSION] 48001`
([launcher](client/launcher.md#release-line-748)). Revision N pairs with
`[VERSION] 48000 + N`.

Use [current state](current-state.md) for the recorded client revision.
Read the current source minimum in [client_build.go](../SOURCE/SERVER/internal/wire/client_build.go).
The [revision 17 receipt](../.agents/research/release-748017.json) and
[revision 18 receipt](../.agents/research/release-748018.json) preserve the
November 1 and 2 delivery sequence.

Every retired v1 identity (`0x5747xxxx`, last published
revision 3 with patch 10045) fails the prefix check and receives the update
message, so the reset admits no older executable: it is a new lineage, not a
lowered gate. Tests for that release rejected `0x57470001`, `0x57470003`, `0x5747FFFF` and the
neighbouring lines `0x02EB`/`0x02ED`, cover all 65,536 revisions of the line and
cross-check both constants files.

From 7.48.001 on, each mandatory client patch raises `Revision` and
`MinimumClientBuildRevision` together by one (7.48.002 = revision 2 =
`[VERSION] 48002`). Do not reuse the `0x5747` prefix. Release ordering is
unchanged: distribute the new full client first, then activate the server gate.

The login sender leaves the reserved network-adapter identifier bytes empty.
Classification: `MODERNIZACAO_COMPATIVEL`. Initial login and channel reconnect
send zeroes in the reserved bytes 100 through 115. The packet keeps its
116-byte size and the transfer ticket remains at bytes 48 through 99.
The Go server accepts old and new clients with the same admission rules.

### In-world channel transfer

The field client opens a 15-second transfer window after the request enters
the send queue. The channel selector and `/srv <channel>` use the same
request path. A second request cannot replace an outstanding request. The
window uses elapsed monotonic time across timer wrap.

The client shows a localized notice for a second request while it waits.
An eligible `/srv` request opts into a source refusal receipt by writing
`0x53` and a nonzero 24-bit sequence in the `0x334` Color field at byte 124.
The server keeps the 108-byte `0x101` and header ID zero. It terminates the
visible text at or before byte 99, writes `WYC1` at byte 100 and echoes the
four-byte request ID in little-endian order at byte 104. The field accepts
this receipt only for the outstanding source request before it saves a ticket.
A matching refusal releases the wait and shows the text. A duplicate or old
receipt leaves the current request in place. A plain notice keeps the wait
active. Requests without the tag receive the plain notice. The 15-second wait
remains available when the server does not return a receipt.

The first matching ticket from the source starts a separate five-second wait
for source closure. Duplicate tickets and requests cannot extend this wait.
Only the next generation with a closed socket can consume the ticket once.
Expiry discards the request and ticket and shows a localized timeout.
The field validates the saved
ticket and resolves a bounded endpoint after the source connection closes.
It opens the destination and checks that the 116-byte `0x20D` enters the
send queue. An invalid route, connect failure or send failure closes the
candidate and returns to server selection with a localized notice.

The destination login has its own 30-second monotonic deadline. Only the
current scene and connection generation can settle it. The login `0x10A`
uses header ID `0x7532` and installs the destination's selection and Cargo
snapshot once. A `0x10A` character-selection return has a different ID.
The server starts the automatic entry after it queues the destination
snapshot. If a name exchange reserves the account, the snapshot and entry
wait for its commit or certified rejection. An indeterminate write follows
the existing quarantine and disconnect path.

An ordinary `0x101` displays a notice while the transfer remains pending.
A refused destination account can close after its final notice. A
disconnect, `0x11C` before the account is confirmed, or a timeout ends
the attempt and returns to server selection. A known character refusal
after `0x10A` sends `0x119` before the localized `0x101`. The client has now
admitted the account on the destination. It opens character selection using
that channel and the same authenticated socket. A matching `0x114` enters
the world directly. Both outcomes publish the destination channel and endpoint.
See [G02 evidence](bug-register.md#g02-destination-admission-keeps-the-old-field-active).

## Client build admission — contract v1 (retired), 2026-10-22

Classification: `EXTENSAO_COORDENADA`, not native build-version parity.
The native login boundary is reused from
`account-login-credential-bounds.md` (`FUN_004AC985`) and
`field-scene-rebuild-after-server-move.md` (`FUN_00484D44`) under
`.agents/research/client748/flows/`: native SHA-256
`8AA2F918844BCE3AFE21F1204F69757A443E32EB2F2F616936B1D9BFE215F593`,
opcode `0x20D`, 116 bytes, account/password/protocol at 12/28/40. Those records
and their Ghidra evidence are USED for the unchanged envelope and migration
ticket. Current source and Go/tests are USED for the new policy. Native assets
and later-version algorithms are NOT APPLICABLE; no resource or opcode is added.
Native evidence does not establish this project's new build policy.

The little-endian unsigned word at byte 44, formerly the zero/obsolete
`DBNeedSave` selector, is now `ClientBuild`. Its upper 16 bits must be `0x5747`
and its lower 16 bits are a monotonically increasing admission revision.
The compiled client sends `0x57470001` (revision 1) in initial login and
migration reconnect. The server requires protocol 748 and revision >= 1.
Reserved migration bytes 48..99 and adapter words 100..115 remain untouched.
Do not reuse byte 44 as an ABI selector. Zero, old selectors, unknown prefixes
and insufficient revisions fail closed; the 116-byte framing remains exact.

The gate runs before password verification, auth-slot acquisition and account/IP
reservations. Rejection sends the existing `0x101/108` message with ID 0:
`Client update required. Close the game and run the launcher to update.`
It permanently marks that socket as rejected, queues the message once and
closes after a bounded 300 ms delivery grace period. Retrying a different build
on the same socket cannot authenticate; a fresh connection is required.
Late authentication results cannot admit a rejected socket. Existing network,
maintenance, sanctions, duplicate-account and credential policies remain active.
No account or character data is mutated by the version rejection. Normal
disconnect cleanup releases the transport; no per-world rejection map is kept.
The existing client message panel remains visible across the disconnect callback
instead of being replaced by its generic connection-lost message. This source
behavior still requires actual game validation on both an old and new executable.

`ClientBuildContract.h` and `internal/wire/client_build.go` own their respective
constants; cross-project tests prevent drift. This is a compiled executable
identity, independent of the launcher's mutable `config.txt` patch counter.
It is not cryptographic attestation: a modified client can forge the claim,
and the existing asset-integrity probes remain separate. No hot update or
automatic download is attempted inside the game.

Retired by contract v2 above. Under v1, each mandatory client update
incremented `Revision` and `MinimumClientBuildRevision` together, preserving
the prefix and protocol, without resetting or wrapping. Revision 3 (patch 10045)
covers the inventory ankh stage-state fix. Revision 2 (patch 10044)
covers the ankh inventory tint, Growth auto-buff and CON-free camera zoom.
Revision 1 covers the local
2026-10-22 fixes (Water/fairy/mount HUD/hand slots/monster scaling). Release
ordering is mandatory: build and publish the compatible client through the
established launcher feed first, verify that update, then activate the server
gate. Otherwise every currently installed old executable will be rejected.
Rollback requires a matching client/server policy; never silently disable the
gate. Existing authenticated sessions are not forcibly disconnected by this
implementation. Shutdown/restart and publication are operational actions and
are not authorized by this implementation request.

Implemented with automated tests covering all 65,536 revision values, legacy
selectors, unknown prefixes, protocol mismatch and every truncated length;
client/server constants are cross-checked. Handler tests verify rejection
before authentication or account/IP reservations, a single update message,
same-socket retry rejection, late-result rejection, normal admission for current
and newer revisions, and wrong-password behavior. A real local socket test
verifies encrypted message delivery and EOF after the grace period. Full
`go test ./... -count=1`, `go vet ./...` and `go build ./...` passed locally.
Client build validation is recorded in `DOCS/current-state.md`. Manual acceptance
must still cover old-client rejection/message/close, current-client normal login,
wrong credentials, reconnect, and migration when a real coordinator is available.
No `CLIENT_TESTED` claim is made; no client installation or server activation
has occurred in this batch.

## Current map

- `CPSock::ReadPacketView` validates framing and preserves the opcode,
  pointer, and actual length in `PacketView`.
- `ObjectManager::OnPacketView` runs `received_packet::Dispatch` before any
  legacy callback. Known frames proceed only when `Size`, `Type`, and actual
  length match the exact contract.
- `TMScene::OnPacketEvent` performs common handling and forwards to the scene
  after that gate.
- `TMFieldScene::OnPacketEvent` handles `0x10A` (`MSG_CNFAccountLogin`) and
  `0x114` (`MSG_CNFCharacterLogin`) through its own methods.
- `TMSelectServerScene` also handles `MSG_CNFAccountLogin_Opcode` during server
  selection.
- `TMSelectCharScene` handles `MSG_CNFCharacterLogin_Opcode` during character
  selection.

Length is no longer discarded at the `NewApp` boundary. The legacy virtual
API still receives `(dwCode, buf)` to preserve existing synthetic callbacks,
but only after the global length-aware validation.

## Migration decision

Scene methods were not extracted because they change state, controls, and
object ownership. The current facade remains responsible for lifecycle and
scene transitions. Memory protection is isolated in the global gate without
duplicating parsing or changing callback order.

## Character deletion in the 7.48 release candidate

`SelCharScene2.bin` contains modal panel 626 and password edit control 627.
After confirming deletion button 4615, control 1024 sends `0x211/44` with
slot, name, and password. Escape and control 921 cancel the password prompt
without sending. Both clear the password and release focus. These IDs come
from the native 7.48 client, not TMProject 7.69. The server remains
authoritative: it validates the slot, name, and account password before
persistence and responds with `0x112/1288`. The rebuilt candidate binds these
controls and clears the password edit on confirmation or cancellation. The
complete flow still needs a manual client test.

Deletion uses the same bounded password workers and hash slots as login.
The world verifies the session, account, password hash, slot, and character
identity again before it deletes the character. Character entry invalidates
an outstanding deletion. A completed deletion updates the list after commit.

For `0x215/12`, a certified save rejection leaves the player in the field
and sends the retry notice. An indeterminate result enters maintenance
without publishing a selection response. Once the save commits, the server
ends the character's quest-zone authorization and returns the account
snapshot. The account session remains active.

## Return after a committed character change

After a committed logout, Celestial seal, extraction, or Arch or Celestial
evolution, the server sends the complete account snapshot in `0x10A/2360`.
Its header ID identifies the departing player. An ordinary account login uses
ID `0x7532`.
The field client applies the four slots, cargo, and cargo gold before it opens
character selection. It preserves the active socket and its counters.
After that transition, the retired field cannot update the selection cache.
The following `0x116/12` lets older clients return to selection. A client
that receives `0x116` alone still copies score, equipment, and EXP from the
active field into the selected slot before it opens selection. The existing
manual creation and deletion flows retain `0x110/1288` and `0x112/1288`.

The selection screen reads the bound city from bits 7 and 6 of each slot's
`Score.Merchant`. Entry and recall continue to use their own position rules.

## Extracted contract

Character creation sends `0x20F/36` with the slot, name, and class. Enter and
the button share the same visible, enabled creation form. The client allows
one outstanding creation per connection. `0x11A` settles a rejected request.
`0x110` settles a success
and replaces the local selection snapshot. Cancelling the form clears focus
and class selection while the server still owns the outstanding request.
On send failure or after 30 seconds without a reply, close the connection
and return to server selection. Reconnect to read slots before retrying.
The send can fail after queueing bytes.
The reply carries no request ID. Keep the 7.48 packet formats unchanged.

`internal/wire/LoginPacketContract.h` classifies login/selection envelopes
sent by the server:

- `0x10A` (`MSG_CNFAccountLogin`): 2360 bytes;
- `0x110` and `0x112` (`MSG_CNFNewCharacter` and
  `MSG_CNFDeleteCharacter`): 1288 bytes;
- `0x114` (`MSG_CNFCharacterLogin`): 2104 bytes;
- `0x11A` and `0x11C` (creation failure and account already connected):
  12 bytes.

`received_packet::Dispatch` requires exact lengths and rejects truncated
prefixes, extra trailing bytes, null buffers, and mismatches among opcode,
`Header.Type`, `Header.Size`, and actual length before scene casts.

`internal/application/ports/PacketView.h` provides a non-owning view: opcode,
pointer, and framed length travel together without changing wire or taking
ownership. This guard is classified as `MODERNIZACAO_COMPATIVEL`.

## Extracted character-login request — 2026-09-05

`TMSelectCharScene` delegates construction and transmission of `0x213` to
`RequestCharacterLogin(ICharacterLoginSender&, slot)`. The use case validates
slots 0..3 and calls the semantic port once, without importing wire or
platform concerns. `CharacterLoginSender` encodes one zero-initialized
`MSG_CharacterLogin` via `ITransport`; `SocketTransport<CPSock>` borrows the
socket and forwards once to `CPSock::SendPacket`. The scene still owns
character-existence checks, debounce, timestamps, and button disabling,
including when sending fails. No receive handler was extracted.

Classification: `MODERNIZACAO_COMPATIVEL`; local extraction from existing
source. Reused evidence: `scene-transition.md` in
`.agents/research/client748/flows/lifecycle/`, section covering character
selection and packet `0x213`: `FUN_004A32DD`, call site `0x004A3422`, 36
zero-initialized bytes, opcode at +4, and slot at +12. This does not promote
the evidence record's maturity or change the server contract.

`MessageHeader.h` and `CharacterLoginPacket.h` are the sole owners of the two
extracted structs. SharedStructs/Basedef re-export them for compatibility.
Assertions preserve sizes, offsets, and underlying WORD/BYTE/DWORD types;
tests compare all 36 bytes before transport for all four slots. The standalone
header still requires the Windows integer model (32-bit `long`); this is not
a platform migration.

## Character entry confirmation

The selector holds one queued `0x213` request and its slot. It blocks slot
changes and other selection commands until the result. A refused entry on a
healthy session sends exactly 12 bytes in `0x119`, with header ID 0. The server
queues the localized `0x101` notice after it. The selector releases a pending
request on `0x119`. The ordinary button cooldown still applies. The notice
uses the standard message panel and can also arrive independently.

The server accepts one entry at a time per selection session, including when
it reads character state or waits for a critical write. It ignores duplicate
requests during those operations and drops results from replaced reads.
A certified refusal keeps the session available for another request. An
indeterminate write follows persistence containment. After 30 seconds
without a definitive reply, the selector closes the socket and returns to
server selection. The rejection has no slot or request identifier. The
protocol uses the ordered session and its single pending request.

A committed deletion publishes its selection snapshot before deferred entry
replays. If the requested slot is empty, the server sends `0x119` and the
localized unavailable-character notice. The selector waits for the entry
reply after the deletion snapshot. Entry that starts before deletion is
verified keeps the existing precedence.

`0x114` carries the confirmed slot as an unsigned 16-bit field at byte 1240.
The selector checks that the slot is occupied and matches any queued request.
The server can enter the character automatically after a channel transfer.
Before field creation, the selector installs the confirmed slot and the
guild ID from its MOB at byte 34. An invalid confirmation returns to server
selection for a fresh snapshot.

The Go entry test holds persistence while another valid slot is requested.
The confirmation publishes the original slot and its guild. The client
architecture gate checks the request lock and confirmation order.

## Pending manual validation

Before moving another handler, test accepted and rejected login, valid and
rejected character selection, and return to the previous screen. A build does
not replace those flow tests.
