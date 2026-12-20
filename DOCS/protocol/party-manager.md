# Party manager

Classification `EXTENSAO_COORDENADA`. Patch 48113 introduced contract version 1.
See [current state](../current-state.md) for recorded admission and deployment.

## Player flow

Press H to open Helper. Select Party or Drop list in the existing tab row.
Press P or D outside text entry to open the corresponding tab directly.
Use Close or Escape to close Helper. The party HUD button opens the quick roster.

The Party tab shows listed groups and the player's own roster. Refresh runs
every three seconds while the tab is open. Select a row to join. Enter a
password for a locked group. Create with an empty password to list an open group.

The leader can list the group open, set or replace its password, or hide
the listing. Select a member to transfer leadership or remove that member.
Any member can leave. The first remaining member takes over when the leader
leaves. A managed group can recruit with one member.

### Revision 113 layout

The directory aligns leader, occupancy, and access in separate columns.
Page controls appear when the list spans multiple pages. The roster shows its
member count and access mode. Leader actions follow the selected member.
Transfer and removal require confirmation with the member's name.
Create with password, locked join, and set password open a masked input. Cancel or Escape
closes the prompt. Changes to the selected group's revision cancel its prompt.
The background refresh leaves the password editable. Confirmation resumes
after the pending request settles.

## Server ownership

- Keep party state in the owning World. Scope listings and joins to the same
  channel and exact gameplay space as every current group member.
- Keep the legacy invite flow available. A leader's direct invite grants
  admission independently of the public listing password. Groups created
  through invites start unlisted.
- Keep the existing 13-member limit. A managed group with one member
  requires another member for party-only instance entry.
- Use a World-local group ID and a view revision. Change the revision on
  roster, leadership, password or listing changes. Reject stale actions.
- Enforce leadership, membership and persistence reservations before
  mutation. Reuse the native HUD updates and Nightmare reconnect flow.
- Keep the password as an in-memory digest. Send neither the password nor
  the digest in state. Clear the edit after submission or tab closure.
- Process each newer request ID once per character session. Limit requests
  to one per 250 ms and password checks to one per two seconds per character.
- Sort by group ID. Return up to ten groups per page. Clamp the requested
  page to the last available page. Return the private roster to members only.

## Quick roster

Keep the 44-byte invitation and 40-byte member snapshot. Scale both signed HP fields together above 32,000 maximum HP.
Reserve zero for zero HP. Draw at least one pixel for a positive party value.
Apply resolved actor vitals to the matching confirmed row, maximum first. Keep the roster order and panel visibility.
Use gray for absent members. Restore the leader or member color when the actor returns.
Keep defeated members eligible for resurrection. Show yellow markers only for active living teammates.
Ignore invitations and absent rows when collecting party skill targets. Only roster removal ends membership.

## Wire v1

All integers use little endian. Both packets start with the 12-byte standard
header. The session identifies the sender. The response header ID is `0x7530`.

Request `0x7F43` has 60 bytes.

| Offset | Type | Value |
| --- | --- | --- |
| 12 | uint16 | Version 1 |
| 14 | uint8 | Action |
| 15 | uint8 | Reserved zero |
| 16 | uint32 | Nonzero request ID |
| 20 | uint32 | Page offset, multiple of 10 |
| 24 | uint32 | Group ID for join and group actions |
| 28 | uint32 | View revision for join and group actions |
| 32 | uint16 | Target actor ID for kick or transfer |
| 34 | uint16 | Reserved zero |
| 36 | char[24] | Password for create, join or publish |

Actions 0–7 are browse, create, join, publish, hide, kick, transfer and
leave. Zero all unused fields. Terminate the password with NUL and zero
its tail. Use up to 23 printable ASCII characters without spaces.

State `0x7F44` has 580 bytes.

| Offset | Type | Value |
| --- | --- | --- |
| 12 | uint16 | Version 1 |
| 14 | uint8 | Status |
| 15 | uint8 | Own group mode |
| 16 | uint32 | Echo request ID |
| 20 | uint32 | Effective page offset |
| 24 | uint32 | Total listed groups in scope |
| 28 | uint32 | Own group ID, zero when absent |
| 32 | uint32 | Own group view revision, zero when absent |
| 36 | uint8 | Directory count |
| 37 | uint8 | Roster count |
| 38 | uint16 | Reserved zero |
| 40 | DirectoryRow[10] | Listed groups |
| 320 | RosterRow[13] | Own members, leader first |

A directory row has 28 bytes. It contains group ID and view revision at
offsets 0 and 4, count and mode at 8 and 9, and name at 10. A roster row has
20 bytes. It contains a uint16 actor ID at offset 0 and name at 2. Both
name fields have 17 bytes. Terminate names with NUL and zero the reserved
byte and unused rows.

Modes 0–2 are unlisted, open and locked. Statuses 0–6 are success,
unavailable, already in a group, leader required, full, wrong password and
busy. A throttled response can carry no snapshot.

## Validation

- [Server packet and state](../../SOURCE/SERVER/internal/wire/party_manager.go)
- [World request handling](../../SOURCE/SERVER/internal/game/party_manager.go)
- [Client packet checks](../../SOURCE/CLIENT/TMProject748/internal/wire/PartyManagerPacket.h)
- [Helper party page](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldScenePartyManager.cpp)

Test join, leave, kick and transfer with a second client. Verify both
locales, tab switching, password focus, late replies and relogin.
Check all 13 roster rows and both existing drop-search modes at game UI scales.
