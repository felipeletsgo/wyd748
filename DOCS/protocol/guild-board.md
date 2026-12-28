# Guild board

Classification `EXTENSAO_COORDENADA`. Client revision 16 introduces contract version 1.
See [current state](../current-state.md) for admission and deployment.

The native client opens a guild board with F, item `446` and a guild medal.
This board has its own contract and needs no item. It makes no native parity claim.

## Player flow

Press F, or press H and select the Guild tab after Party.
The page shows the guild name, kingdom, fame, ally, war target, and the member and online counts.
Each row shows a member, the guild rank and the last login. Online members come first.
The page refreshes every ten seconds, and one second after a change.

| Player | Actions |
| --- | --- |
| Leader | Promote a member, demote a sub-leader, remove a member or sub-leader, end the alliance, cancel the war |
| Sub-leader | Remove a member with a lower rank: ranks 8 and 7 are above rank 6 |
| All | Read the page. Leave the guild |

Removal, departure, end of alliance and war cancellation ask for confirmation.
Recruitment stays in the player menu. Leadership transfer is not part of version 1. See the
[combat penalty plan](../server/combat-penalty-plan.md).

## Server ownership

- Read rank and membership from the guild registry for each request. Never trust the page of the client.
- Use the existing guild commands for an online member. Use the durable registry change for an absent member.
- Repair the character of an absent member from the registry at its next entry.
- Read presence outside the World actor, with a limit of three seconds and one read for each player.
- Read online accounts from live leases, across channels. Read the last login from `account_logins`.
- Show presence for the account. Two characters of one account show the same value.
- Keep login records for 90 days. Show "No record" after that time.
- Drop an answer when the player changed character during the read.
- Limit requests to one per 400 ms. Process each newer request ID once per character session.

The status `OK` accepts the request. The usual guild messages report the durable result.

## Wire v1

All integers use little endian. Both packets start with the 12-byte standard header.
The session identifies the sender. The response header ID is `0x7530`.

Request `0x7F4B` has 44 bytes.

| Offset | Type | Value |
| --- | --- | --- |
| 12 | uint16 | Version 1 |
| 14 | uint8 | Action |
| 15 | uint8 | Reserved zero |
| 16 | uint32 | Nonzero request ID, higher than the previous one |
| 20 | uint32 | Page offset, multiple of 12 |
| 24 | char[20] | Member name for promote, demote and remove. Up to 16 characters, zero tail |

The server reads the presence outside the game loop. It checks the guild and the rank again before it answers.
It drops the answer when the player returned to character selection.

Actions 0–6 are browse, promote, demote, remove, leave, end alliance and cancel war.

State `0x7F4C` has 368 bytes.

| Offset | Type | Value |
| --- | --- | --- |
| 12 | uint16 | Version 1 |
| 14 | uint8 | Status |
| 15 | uint8 | Own rank |
| 16 | uint32 | Echo request ID |
| 20 | uint32 | Effective page offset |
| 24 | uint32 | Total members |
| 28 | uint32 | Guild fame |
| 32 | uint16 | Guild ID, zero without a guild |
| 34 | uint16 | Online members |
| 36 | uint8 | Kingdom: 7 Hekalotia, 8 Akelonia, 0 neutral |
| 37 | uint8 | Row count |
| 38 | uint16 | Reserved zero |
| 40 | char[13] | Guild name |
| 53 | char[13] | Ally name |
| 66 | char[13] | War target name |
| 79 | uint8 | Reserved zero |
| 80 | MemberRow[12] | Members |

A member row has 24 bytes: name `char[17]`, rank at 17, online flag at 18, zero at 19, and
the seconds since the last login at 20. `0xFFFFFFFF` means no record. Rank 9 is the leader,
6 to 8 are sub-leaders and 0 is a member. Unused rows are zero.

Statuses 0–4 are success, no guild, rank not allowed, unavailable and busy.

## Validation

- [Server packet](../../SOURCE/SERVER/internal/wire/guild_board.go)
- [World request handling](../../SOURCE/SERVER/internal/game/guild_board.go)
- [Presence queries](../../SOURCE/SERVER/internal/store/postgres_guild_presence.go)
- [Client packet checks](../../SOURCE/CLIENT/TMProject748/internal/wire/GuildBoardPacket.h)
- [Helper guild page](../../SOURCE/CLIENT/TMProject748/internal/app/scenes/TMFieldSceneGuildBoard.cpp)

Test commit, rejection and unknown results for an absent member. Test the leader, sub-leader and
member views in both locales, tab switching, page changes, confirmation and relogin.
