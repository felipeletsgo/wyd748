# Staff operations: sanctions, notices, maintenance and audit

Classification: `MODERNIZACAO_COMPATIVEL`. These controls reuse existing 7.48
boundaries (the 0x101 top notice, the 0x334 whisper line, login rejection
through the top notice and the authoritative disconnect path). No opcode,
packet layout or client resource changes.

All endpoints live in the panel embedded in `tm.exe`
(`SOURCE/SERVER/internal/webadmin/staff_ops.go`), require a staff session, CSRF for
mutations, and re-check the staff file and session immediately before
execution. The contract is in
`SOURCE/SERVER/api/openapi.yaml`.

HEAD uses the same authorization and read path as GET. The response has no
body. Mutations require their registered HTTP method.

## Staff sessions

Sign-in binds the staff session to the normalized request IP address.
A reconnect from the same address can use a different source port.
Only a configured trusted proxy can provide the forwarded address chain.
Protected requests from another address cannot use or extend the session.
Sign in again after changing addresses. Queued mutations check the admitted
address, session expiry and current staff permission before execution.

Session issuance releases its state lock before writing response headers or
body. The sign-in response uses the capabilities from its verified staff
record. Queued actions still verify the current staff record at execution.

### Panel language

The staff panel uses Brazilian Portuguese only. It does not read the browser language.
Public and player pages keep English and Portuguese.
Keep fixed labels in the component. Keep only changing text in the script.

### Dashboard requests

Discard responses and completion handlers from previous staff sessions.
Reset form values, validation errors and identity labels when the session ends.
Keep the current URL fragment when the dashboard becomes visible.
Keep search and selection requests separate. Clear details when the target changes.
Start changed audit filters on the newest page. Disable pagination after an error.
Count only journal entries across pages. Show an empty result when the cursor ends without matches.
Clear all backup receipt fields together if the latest read fails.

After an uncertain PvP door change or transaction check, refresh the stale view before sending another command.
A failed refresh keeps actions disabled. Only the current session can restore them.
For notices, quiz, global drop and boss summons, retry an uncertain command with its original identifier.
Validate the complete receipt and its snapshot before replacing rows or releasing the pending command.

### Event channels

Global drop and quiz run on all channels. The staff panel is on channel 1 and sends the command to the other processes.
The quantity is divided between the channels, so the sum never exceeds the selected limit. A channel without a share does not start.
If a channel does not answer, the start is refused. The status names each missing channel.
If a channel restarts during a start, the repeated command answers that the event changed. Read the active channels in the status, stop the event, and start it again.
The quiz rounds of each channel keep the minute of their start. A delayed round is skipped.
Boss, OX and Colosseum commands apply to the channel selected in the form.

### Pending commands

A boss conflict supplies the current revision and process epoch. Review the returned state or refresh manually.

Keep account creation separate from the staff sign-in form.
Clear submitted secrets on dispatch. Preserve edits made while the request runs.
Refresh the account directory automatically only with search permission.
Keep an incorrect PIN local to the form. Return to sign-in after session loss.

### Staff form ownership

Account history and sanctions share a normalized selection. Keep the target while a write needs a receipt.
Discard stale reads after account or operator changes. Preserve newer drafts when older writes finish.
Retry a pending sanction with the original application ID or removal target.
Report storage and live delivery separately. Do not infer remaining restrictions from recent history.

Keep the credit retry button outside the disabled form controls.
Reuse the original account, amount and request ID. Keep the credit receipt separate from balance refresh results.

Serialize notice sends and cancellations. Refresh the schedule after an uncertain cancellation.
Keep a direct message bound to its account, UID, session and server epoch.
Check the audit record before acknowledging an uncertain delivery. Do not resend automatically.

## Capabilities

Add these to the staff file (`web_admin_staff`, `/srv/wyd-go/compose/config/staff.json` on
the VPS) to grant each operation. Staff must sign in again after a change.
A staff entry may hold up to 32 capabilities. The tracked local
(`SOURCE/SERVER/data/config/staff.json`) and VPS template
(`tools/deployment/vps/staff.json`) grant `content.npc.shop` to their
maintainer accounts. Add it only to other authorized accounts. The installed
`/srv/wyd-go/compose/config/staff.json` remains separately managed.

| Capability | Grants |
| --- | --- |
| `moderation.account.ban` | Read sanction history; apply and revoke bans |
| `moderation.account.mute` | Read sanction history; apply and revoke chat mutes |
| `server.notice` | Broadcast/schedule notices; message one player |
| `server.shutdown` | Schedule, reschedule and cancel a maintenance shutdown or restart |
| `staff.audit.read` | Read the persisted audit history |
| `staff.economy.read` | Search the item and gold history of any account. No tracked staff file grants it by default |
| `moderation.activity.read` | Read the [automation evidence](#automation-evidence) of online players. No tracked staff file grants it by default |
| `moderation.account.password` | Create a [password link](#password-link-for-a-player) for a player account. No tracked staff file grants it |
| `content.npc.shop` | Edit active NPC JSON definitions per channel; see [NPC definition management](../protocol/npc-definitions.md) |
| `game.persistence.recovery` | List quarantined critical writes and request an audited exact-outcome check; see [server operations](operations.md#critical-persistence-operation). No staff file grants it by default |

## Password link for a player

`EXTENSAO_COORDENADA`. Use this only for a player who cannot use the [recovery by email](website-feature-status.md#password-recovery).

1. Confirm that the person owns the account. The server cannot check this.
2. Open "Link de senha" in the panel. Enter the account, the page language and the administrative PIN.
3. Send the link only to the player. The panel shows it once.

- The capability gives access to every player account. Grant it to as few people as possible.
- The link works once and for 30 minutes. It has the rules of a link from an email and does not need the email service.
- The staff member never sees or selects a password. A staff account cannot be the target.
- After you add an account to the staff file, ask its owner to change the password. This ends a link from before the change.
- Each staff member can try five times each minute. The server accepts 20 attempts each minute in total.
- One transaction stores the link and its `account.password_link` audit row. The row and the log do not contain the link.
- Endpoint: `POST /api/v1/staff/accounts/{account}/password-link`. It needs schema v27.

## Sanctions (ban and mute)

- The account response includes the newest 50 sanctions and a separate page of up to 50 active records.
  Use `activeBefore` with `nextActiveBefore` to read older active IDs in descending order.
  Restart pagination on account changes. Revocations and expiry can change totals between pages.
  Use `activeBans` and `activeMutes` for full totals. Offer revocation only for records on the active page.
- Each login, note, account audit, global audit or sanction query returns its PostgreSQL statement time with the rows.
  Empty pages retain that time. A missing account still fails login, note and sanction reads.
- Stored in PostgreSQL table `account_sanctions` (schema v9). Rows are an
  append-only history: revocation stamps `revoked_at`/`revoked_by`, expiry is
  computed from `expires_at`. Duration is 1 minute to 1 year, or permanent.
- A refunded or disputed donation also writes a permanent ban. See [the rule](../protocol/donate-payments.md#ban-after-a-reversal).
- `requestId` makes a retry idempotent. A different body under the same ID is
  `operation_conflict`.
- The row is written before any live effect. The World then receives the
  account's current active state:
  - a ban closes every session of the account through the normal
    disconnect/persistence path and blocks login until expiry or revocation;
  - a mute blocks player-authored text visible to others: local, whisper and
    letters, party, guild, kingdom (`@@`), channel (`@`), global, and setting
    a new tab or status label. A muted Shout keeps the item and sends no
    announcement. Players can clear labels with empty `/tab` or `/snd`
    commands. Balance and medal queries stay available.
  - each live refresh reserves a generation on the World loop before reading
    storage, scoped to the normalized account. A superseded result is discarded,
    including when a revocation removed every active sanction. It cannot
    resurrect a revoked ban/mute or remove a newer sanction.
- Each channel also compares its connected accounts with the stored sanctions one time each minute.
  This applies a sanction whose message to that channel was lost.
- `live` in the result: `applied` (online sessions updated), `offline`
  (applies at next login) or `pending` (the World did not confirm; the row
  still governs the next login; revoke/apply again to refresh).
- Login reads the active state in the authentication goroutine, never on the
  World loop. If that read fails, the login is refused ("Login temporarily
  unavailable") rather than admitting a possibly banned account. If a live
  refresh starts after authentication began, its old result is also refused:
  the player must retry with a fresh snapshot instead of restoring a revoked
  mute or bypassing an in-flight sanction change.
- Accounts are identified by the canonical lowercase name (1–12 `[a-z0-9]`).
- For a suspected duplication, follow the [freeze procedure](operations.md#freeze-one-account).

## Notices and staff messages

- Text is printable Windows-1252, 1–94 characters, without leading or trailing
  spaces. Accents are valid and emoji are not: the 0x101 and 0x334 text fields
  hold 95 bytes and the 7.48 client renders one byte for each character.
- Each delivery sends the top notice plus a `[Staff]` chat line to every player
  in the world. A notice can start now or after up to 24 hours and repeat up to
  100 times every 1 minute to 24 hours. At most 32 notices are scheduled.
- A World tick (500 ms) sends at most one scheduled broadcast: the maintenance
  countdown first, then the earliest due notice. Other due notices wait for
  the next tick, so simultaneous schedules are spread instead of stacked.
  Immediate notices sent from the panel are delivered by their own command.
- Scheduled staff notices and their receipts are process-local.
  Local receipts have separate limits of 1,024 per operation kind.
  A full kind evicts receipts older than 24 hours.
  Standalone channel maintenance uses the shared receipts described below.
- A player message targets one session with the same `moderationEpoch` /
  UID / account / session envelope as kick.

## Scheduled maintenance

- Delay 1 minute to 24 hours, mode `shutdown` or `restart`, reason required.
  Use Reschedule to change the pending plan. Only one plan can be active.
  In a cluster, the first World owns the process plan, countdown and receipts for all local channels.
  Send the displayed decimal revision as expectedRevision for rescheduling and cancellation.
  A stale_plan response contains the current status. Review it and confirm with a new operation ID.
  A matching authorized retry returns its original outcome and current status.
  Time edits retain the active mode unless the operator explicitly changes it.
  The panel rounds positive seconds up and locks edits at the exact snapshot deadline.
  A failed read clears stale plan details. Refresh before trying again.
- Players are warned at scheduling and when the countdown crosses 60, 30, 15,
  10, 5, 3, 2 and 1 minutes and 30 and 10 seconds. New logins are refused in
  the final minute. The cutoff and final-shutdown state are checked both when
  authentication starts and when its result returns, before reserving an
  account session or loading character-selection state.
- At zero the process follows the SIGTERM path: the panel stops, the World
  persists every player and the process exits. Exit code `0` for shutdown,
  `75` for restart. The channel services use `restart: on-failure`. Docker
  starts a channel again after `75` and leaves it stopped after `0`.
- Restart and shutdown are separate modes. Shutdown stops both channels and the
  staff panel until an operator [starts them on the host](public-launch.md#channel-stop-restart-and-boot).
- A process started by hand does not restart itself.
- An unsuccessful final drain exits `1`, exactly like SIGTERM.
- Standalone channel processes use one PostgreSQL plan and share operation receipts.
  Each channel sends notices to its own players and resumes the plan after restart.
  Deduct actor queue time from the remaining interval. Only the database can start a distributed drain.
  A channel records completion only after its final persistence succeeds.
  The plan finishes when every channel in the schedule completes its drain.
- Once the countdown reaches zero, the plan is locked for final persistence.
- Every start of the integrated panel writes a `server.start` audit row with
  process ID, channel, Go version, VCS revision/time/modified flag (when the
  binary was built from a Git checkout) and the executable's SHA-256. A
  restart is confirmed when a `server.start` row follows the
  `server.shutdown` schedule; filter the audit history by `server.start`.

## Audit history

- Every panel audit call is written to the JSON log on stderr. Calls with
  consequences are also queued (1024 entries) to PostgreSQL table
  `staff_audit` through the game writer store, because the panel database role
  may be read-only: every mutation, denial and failure, logins and the boot
  receipt. Successful read-only requests (`GET`/`HEAD` with result
  `succeeded`, such as overview refreshes) stay in stderr only, so polling
  never turns into database writes. A full queue logs a warning and increments
  `web_admin_audit_overflow_total`. Write failures also log a warning. The
  stderr record remains authoritative.
- Entries hold actor, action, result, request ID, client IP, method, path and
  up to 32 detail attributes (512 bytes each). Passwords, PINs and tokens are
  never passed to the audit call.
- `GET /api/v1/staff/audit` pages newest first by id (`before` keyset), with
  optional exact `actor` and `action` filters.
- A separate worker deletes audit rows older than 365 days. Each run deletes
  at most 20 batches of 500, oldest first. It starts 10 minutes after boot.
  It runs daily, or hourly while a backlog remains. A failed run waits for
  the next daily run.
- Panel shutdown cancels retention and gives the audit writer five seconds
  to drain. On timeout the panel logs the queue backlog and cancels writes.
  The writer logs the number dropped and adds it to
  `web_admin_audit_shutdown_dropped_total`.

## Load history and protection

- The game records loop lag in fixed buckets (`world_loop_lag_buckets`, the
  same `<=1ms` … `<=1s`, `+Inf` labels as tick duration), so p95/p99 can be
  derived between two readings instead of only last/max.
- The integrated panel samples process counters every 10 seconds
  (`control.ReadRuntime`: atomic `expvar` values and `runtime/metrics`, no
  World command, no stop-the-world) into a 24-hour in-memory ring of 8,640
  points, lost on restart. Each point holds online players, mobs, queue depth,
  loop-lag/tick/queue-age p99 of the interval (bucket upper bound; `1000001`
  means above one second), commands per second, budget overruns, panics,
  PostgreSQL queue depth, failures and transaction time, heap, goroutines and
  GC cycles.
- Each point also holds diagnostic groups. `transport` has session closes by
  first cause, refused connections, output packet/byte rates, output queue
  p99/maximum fill (25/50/75/99/100 %) and queue-wait p99. `pool` has the game
  store pool connections, mean acquisition time, empty-pool waits and
  cancellations. `critical` has pending, queued, running, quarantined and
  deferred work, the oldest pending age, execution p99, outcomes and admission
  refusals. `channels` has each channel's players, queue, lag, tick, command,
  queue-age p99 and actor heartbeat age. Process gauges sum both channels; each
  channel keeps its own previous tick, so cluster ticks no longer hide lag.
- `GET /api/v1/staff/metrics?window=15m|1h|6h|24h` (`server.status`) returns
  at most 360 points: longer windows merge groups keeping peaks and gauge
  maxima, summing interval counts and averaging the command rate. The Overview
  draws twelve charts from it, including disconnects, output queue overflows and
  wait, pool wait, pending critical writes and actor heartbeat age; there is no
  automatic refresh.
  Each point includes its sample count and elapsed span in rounded seconds.
  The aggregation object identifies each series operator and the size and duration of the final group.
  Each runtime read takes one snapshot of the primary PostgreSQL pool.
  Divide the total acquisition time by the number of acquisitions. Report zero when the group has no acquisitions.
  Divide command, packet and byte deltas by total elapsed time before rounding the displayed span.
  Ignore duplicate or older timestamps without moving the counter baseline.
  Only histogram percentiles use the overflow label.
  Changing the time window clears previous cards and warnings. Only the selected request can replace them.
- Circuit breaker: when the latest interval has loop-lag p99 above 100 ms,
  queue-age p99 above 250 ms or a PostgreSQL write queue above 1,024, optional
  World reads are refused with `503 temporarily_unavailable` and
  `Retry-After: 10`. Optional means overview search, filters or a page after
  the first, and live presence in the account directory (shown as
  unavailable). The default first overview page is always served, because it
  is how staff see the problem.

## Player filters and boss phase

- The overview accepts `minLevel`, `maxLevel`, `class`, `guild`, and an area
  (`x`, `y`, `radius` up to 256 cells, Chebyshev distance). Filters run in the
  same World pass as the search; `online` stays the unfiltered count. Invalid
  values or partial areas return `400 invalid_query`. The standalone Control
  API accepts the same parameters but its client does not forward them.
- When a configured channel fails to return a usable overview, `partial` is
  true. The list and aggregate counters include the responding channels.
  The panel labels the result as partial and keeps those rows available.
- Boss status includes `phase`: the live behaviour phase of an alive boss
  (1 = initial), 0 when dead. The Bosses panel shows it next to the mob ID.

## Account page and saved items

- The persistent account directory accepts an account or character-name prefix
  up to 13 letters or digits. Pagination uses the returned account cursor up
  to 12 letters or digits.
- A channel can confirm that an account is online. Confirm that an account is
  offline only after every configured channel reports its absence. The panel
  shows unknown presence for unconfirmed accounts and keeps confirmed online
  accounts visible. `presenceAvailable` means every row has a known status.
- `moderation.account.ip` reveals IP addresses in login history;
  `operations.logs.read` reads server logs and backup receipts. The tracked
  staff files grant both to the maintainer account.
- Schema v10 adds `account_logins`: one row per admitted game login (account,
  client IP, channel, time). The World only enqueues the record (256 slots,
  never blocking; overflow counts in `world_login_history_dropped_total`) and
  one worker writes it. Normal shutdown closes the queue and gives each World
  up to two seconds to finish accepted writes. It cancels any remaining
  writes, logs the count, and adds it to `world_login_history_shutdown_dropped_total`.
  This count does not include queue overflow. The panel's retention worker
  deletes rows older than 90 days in bounded batches.
- The account page opens from the directory ("Open account") or the online
  list ("Account"): characters from the directory row, the last 50 logins
  (`GET /api/v1/staff/accounts/{account}/logins`, `moderation.player.search`;
  IPs only with `moderation.account.ip`) and the last 50 persisted staff
  actions naming the account (`.../actions`, `staff.audit.read`, through an
  expression index on the target account). The Sanctions section loads the
  same account.
- The player inspector loads saved items on request:
  `GET /api/v1/staff/players/{uid}/storage?account=` returns the persisted
  equipment, carry inventory (UI slots only) and account Cargo with catalog
  names, through the panel's read-only pool. Live state may differ until the
  next save; nothing can be edited.

## Server logs and backup status

- A separate `wyd-log-reader` service (`cmd/log-reader`) owns journal access.
  `wyd-log-reader.socket` creates `/run/wyd-log-reader/socket` owned by
  `wyd-log-reader:wyd-game`, mode 0660; the service runs as its own user in
  `systemd-journal`, with no network (`PrivateNetwork`, `AF_UNIX` only),
  64 MiB, 20% CPU, idle I/O and a read-only filesystem. It accepts only the
  `wyd-game` user (kernel peer credentials) and at most two requests at once.
  The game process gains no journal permission.
- Sources are a fixed map (game, player, backup → their units). The helper
  runs `journalctl` with a fixed argument list, newest first, scanning at
  most 20× the page size (5,000 lines), filters the substring itself, strips
  escape and control characters and cuts messages at 2,048 bytes. A reply is
  at most 512 KiB of encoded JSON: only matching lines count, measured after
  escaping, and a page that reaches the limit ends early with a cursor right
  after the last line sent. The helper reads each request before answering,
  including refusals. Windows are up to 7 days, pages up to 500 lines with an
  opaque cursor. The helper enforces the requested window when resuming at
  a cursor. A cursor that no longer resolves returns `410 cursor_expired`.
  A journal read timeout or process failure returns `503 logs_unavailable`.
  When a panel request ends early, the panel closes its helper connection.
- `GET /api/v1/staff/logs` and `GET /api/v1/staff/backups` need
  `operations.logs.read`; `server.status` does not grant logs. Each log read
  is persisted in the audit with source, window, line count and whether a
  filter was used, never the content or the search text.
- `backup.sh` writes `/var/lib/wyd-go-backup/status.json` (time, file name,
  size, SHA-256) and
  [`test-backup.sh`](public-launch.md#database-restore-rehearsal) writes `restore.json` after a restore rehearsal. The panel shows both; dumps cannot be downloaded.
  The test server has no receipts while its [backup](public-launch.md#database-backup) is disabled.
- Without `web_admin_log_reader_socket` (local Windows), the views report
  that the service runs only on the VPS.

## World map, instances and content index

- **Content index** (`internal/staffcontent`), built once at server start
  from the same loaded files as the World, plus the generators the World
  reserved at boot. Search matches visible names and template keys. Spaces and underscores have the same meaning.
  Exact matches precede substrings. Sort each group by normalized label, kind and key.
  Request up to 50 results. Pass `nextCursor` as `cursor` with the same query until it is empty.
  Start over after an index rebuild or query change.
  Keep authored stock positions separate from compacted shop positions and skill lessons.
  Read the startup snapshot by channel after stored overrides load. Check spawn references and reserved generator ownership separately.
  The timestamp describes the index build. Refreshing the page cannot establish live availability.
  Quest links include required, consumed and rewarded items. A seal recharges the counter only at zero balance.
  Each weapon exchange lists the equipped +6 input and its output. Multiple inputs for an output are alternatives.
  The index also reports monster drops and template spawn references (`NPCGener` index, leader, follower or both,
  first segment, maximum). Show `fixedPercent` once for each
  [fixed quest drop](data-layout.md#quest-item-drops-and-trade).
  For other drops, the chance is the effective "1 in N" the
  World rolls for that monster before the killer's drop bonus: the
  `droprate.json` slot value adjusted by the shared rule
  `model.DropRateForSlot` (level bands, slots 8–10 forced to 4, slot 11
  always, cap 32,000); a slot whose effective rate is zero drops on every
  kill. The base value is shown when it differs. Generators reserved for an
  item instance or the Colosseum are labeled as such: the World skips them
  before the template check, so they never spawn in the open world. Search by
  name, item or template detail, and a list of unresolved references: "error"
  when an enabled, unreserved generator has no template (the boot would
  fail), "warning" for reserved or disabled generators without a template and
  for drops, shop slots or quest items whose ID is missing from the item
  table. Served only by
  `GET /api/v1/staff/content/{search,items/{id},mobs/{name},issues}`
  (`server.status`), never bundled into the panel's static files, because the
  release copies those files into the public site.
- **Cell rules** `GET /api/v1/staff/world/zone?x=&y=` (`server.status`) from
  static data only: height, raw attribute byte with the three bits the server
  relies on named (0x02 blocked, 0x10 client teleport activation, 0x80 newbie
  field), quest zones, clear areas, and instance areas. Show the configured
  portal selected for the cell. Use the same rule as the server: prefer an
  exact 4×4 attribute block, then check the one-tile margin. The terrain bit
  shows where the client can prompt. The displayed route uses static data.
- **Terrain image** `GET /api/v1/staff/world/terrain`: the attribute map as a
  1024×1024 PNG (about 48 KiB), rendered on first request and cached.
- **Live map** `GET /api/v1/staff/world/map?x=&y=&radius=`
  (`moderation.player.search`): players and monsters within a square of up to
  128 cells around the point, from the spatial index, capped at 200 players
  and 400 monsters, 12 served reads a minute per staff account (a read the
  World does not serve, such as a busy reply, is not counted).
  The panel runs one inspection and retains only the latest queued selection.
  Terrain, zone and live statuses remain independent.
  The server visits spatial cells in row order. Earlier cells keep their positions under each cap.
  In the first overflowing cell, prefer the lowest character UIDs or mob IDs. Player ID breaks UID ties.
  Each snapshot assigns group zero to public space and positive numbers to private spaces on this channel.
  Group numbers apply only to that response. The map excludes runtime identifiers.
  Select a space to filter the list, totals and canvas locally. Each inspection clears the previous selection.
  Show public space first when present. Otherwise show the first private group.
  Capped totals describe returned rows in the selected group. Other spaces can consume part of the same cap.
  Monster counts include bosses and exclude NPCs. Map clicks use the canvas content box at the effective CSS zoom.
  Numeric entry keeps exact cell coordinates.
- **Instances** `GET /api/v1/staff/world/instances` (`server.status`): every
  active item instance (Water, Magic Chamber, Cube, Nightmare, Hell Gate and
  other ticket or event rooms) with members, monsters alive, stage, state and
  deadlines. The Colosseum keeps its own section.
- The live map and instance list share the overview's single World read slot
  and are optional reads: they pause while the circuit breaker is open.
- Resetting either panel invalidates its pending requests. Replies from the
  previous staff session cannot repopulate player/account names, coordinates
  or instance members, overwrite new-session errors, or release the new
  session's in-flight request guard. Terrain image callbacks use the same fence.

## Automation evidence

`MODERNIZACAO_COMPATIVEL`. The server observes the play rhythm of online players. It only records and shows evidence.
A score never restricts, delays or informs a player, and it never changes a reward.

- Panel section: **Automation evidence**. The capability `moderation.activity.read` protects both endpoints.
- `GET /api/v1/staff/activity` returns at most 100 online players, highest score first.
- `GET /api/v1/staff/activity/{account}/relations` returns the network and exchanges of one account.

**Collection.** Each session has a fixed memory block inside the World actor. The block has no names, addresses or packets.
It ends with the session. The server writes nothing to the database.
The counters halve at 4096 actions, so old play loses its weight.

**Score.** The score is the sum of the reasons, limited to 100. Review starts at 60.
A score needs 150 actions and 3 minutes of play. Before that, the state is `collecting`.
All limits are initial operator values in
[`activity_score.go`](../../SOURCE/SERVER/internal/game/activity_score.go). They are not native game rules.
Measure them with known testers during the public beta before any decision uses them.

| Reason | Measurement | Points start | Maximum at | Points |
| --- | --- | ---: | ---: | ---: |
| `attacks_while_walking` | Attacks and skills sent more than 750 ms before the walk ends | 10% | 20% | 50 |
| `attacks_out_of_reach` | Attacks and skills on a mob more than 4 tiles beyond the reach | 10% | 20% | 50 |
| `steady_intervals` | Largest share of intervals inside 200 ms | 60% | 95% | 20 |
| `repeated_inputs` | Actions equal to an action at one fixed distance in the sequence | 50% | 90% | 10 |
| `repeated_routes` | Moves to a remembered destination | 50% | 90% | 10 |
| `no_pause` | Longest play without a pause of 2 minutes | 2 h | 8 h | 10 |

**Automatic combat.** Timing alone cannot separate a bot from a legitimate player.
The 7.48 client repeats attacks at a fixed interval and has [automatic combat](../client/combat-control.md).
The last four reasons are supporting reasons. Together they give 50 points, so they cannot start a review.
The official client does not attack while it walks, and it walks to a target that is out of reach.
Only these two measurements can raise a score to the review level. One of them also needs a supporting reason.

**Limits of the evidence.** The score cannot find an external macro that controls the official client.
It also cannot find a bot that copies the walk and reach rules of the client.
A bot that stands still and attacks looks like a person who holds the attack. Both stay below review.
A fast character ends a short walk in less than 750 ms, so its walking attacks are not counted.

**Local measurement, 2026-12-22.** Twelve load-test bots played for 5.5 minutes on a local server.
Five bots that walked often scored 70 to 72. Two scored 49 and 58.
Five bots that almost stood still scored 28 to 30.
Simulated clients scored 24 for a held attack, 31 for ten hours of automatic combat and 0 for irregular play.
No person played in this measurement.
On 2026-12-23, a run with two real channel processes gave the same scores. The view joined both channels and set `partial` when one stopped.

A low score is not proof of a person, and a high score is not proof of a bot.

**Relations.** They are context and never change a score. Families and internet cafes share one network.
The query uses `account_leases` for accounts online now on the same network. It shows no address.
It groups the newest 5000 history events of the account by trade or player shop partner.
It also lists other accounts, online or offline, with a login from an address that the account used in the last 30 days.
That search reads the 200 newest logins of the account and the 1000 newest logins of each address. It matches equal addresses only.
A provider can give one address to several customers, so a match is not proof of one person.
A local measurement used one million logins and one address shared by 300 accounts. The index reduced the search from 141 ms to 30 ms.
A dedicated panel database role needs SELECT on `account_leases`, `account_logins`, `game_processes` and `game_events`.

**Use.** Follow [Review automation evidence](operations.md#review-automation-evidence).

## Case notes

- Schema v11 adds `account_notes`: append-only staff notes on the account
  page (3–2,000 characters of plain text, up to 10 `BUG-NNN` references to
  the gameplay bug register). A correction is a new note.
- Reading needs `moderation.player.search`; writing needs
  `moderation.account.ban` or `moderation.account.mute`, checked with the
  session again right before the write, so a revocation during the request
  is honored. The audit records the note ID, length and bug references, never
  the text.

## Site news and banner

- News posts are Markdown files in `web/portal/src/content/news/<slug>.md`;
  the format and release step are described in the
  [launcher and patch guide](../client/launcher.md). Paragraphs are rendered
  as escaped text, so HTML in a post fails the build instead of reaching
  players.
- Set `PUBLIC_SITE_BANNER` for an English notice and `PUBLIC_SITE_BANNER_PT`
  for its Brazilian Portuguese version. The build displays up to 200 escaped
  characters. See [portal languages](website-feature-status.md#public-portal-languages).

Next steps for the panel are planned in the [staff panel roadmap](#implementation-plan).

## Validation state

- Automated: Go unit tests (World, HTTP, PostgreSQL store including the v8→v9
  upgrade on a temporary cluster), full `go test ./...` and `go vet ./...`,
  portal `astro check`, `node --test` and a static build.
- Regression coverage: delayed, out-of-order ban/mute refreshes and account
  isolation; revocation during pending authentication; maintenance cutoff at
  authentication completion; and old-session map/instance success/error replies
  while a new session request remains pending.
- Pending: real-client acceptance (login rejection text, mute notice, top
  notice and `[Staff]` line rendering, countdown during play), a browser run of
  the panel against `tm.exe`, and a supervised restart on the VPS.

<a id="implementation-plan"></a>
## Staff panel implementation plan and history

This is the dated planning record. Its baseline measurements and remaining-work claims are historical. Use the operational sections above and current release receipts for delivery status.

<a id="implementation-plan-staff-panel-roadmap"></a>

Single implementation plan for the embedded staff panel (`/admin`). It merges:

- the staff operations delivered on 2026-10-21 ([staff operations](staff-operations.md));
- the remaining items of the first panel review (economy, support, world
  controls, observability);
- the external MMO panel research (features F01–F36, kept in the maintainer's
  Notion workspace), after checking its claims against the current tree.

This document is a plan. Nothing below is implemented unless the baseline
section says so.

<a id="implementation-plan-baseline-after-2026-10-21"></a>
### Baseline after 2026-10-21

Already in the tree (do not rebuild):

| Area | Existing implementation |
| --- | --- |
| Staff auth | Game account password + six-digit PIN, Turnstile on the public origin, capability file re-read per request, CSRF, rate limits |
| Live reads | Overview with one admitted World read at a time (`controlPending`), 50-player pages, account presence, persistent player snapshot |
| Moderation | Kick, city teleport, persistent ban and chat mute with history and revocation, staff message to one session |
| Communication | Broadcast notices now, delayed or repeated (process-local) |
| Operations | Scheduled shutdown/restart with countdown, final-minute login gate, SIGTERM-equivalent drain, exit `75` for `Restart=on-failure` |
| Audit | Structured stderr log plus PostgreSQL `staff_audit` history with a paged viewer |
| Events | Global drop, quiz, bosses, PvP door, OX, Colosseum, premium shop, donate credit |
| Metrics | `expvar` counters/gauges and fixed tick/command duration buckets; loopback-only `/debug` |

Corrections to the research notes:

- PostgreSQL schema is v9 (sanctions and staff audit), not v8.
- Ban/mute, broadcast and scheduled maintenance are no longer gaps. F07, F08
  and F24 only keep their remaining parts below.
- F24 says a panel must never stop the process without an external
  coordinator. The delivered design keeps that intent: the panel only arms a
  World countdown, the drain is the same path as SIGTERM, and systemd decides
  the restart. What is still missing is the post-restart readiness and
  version receipt (stage 2).
- `DOCS/CRAFTING.md` does not exist; crafting rules live in
  `SOURCE/SERVER/internal/game/crafting*.go`.
- There is no loop-lag histogram yet, only last/max values. The research's
  p95/p99 lag gates cannot be measured until it exists (H5).

<a id="implementation-plan-performance-model"></a>
### Performance model

These facts decide where each feature may run.

- The World is one actor with a 500 ms tick. Anything it executes delays every
  player. `Session.Send` builds and encrypts on the caller goroutine, so a
  broadcast costs the World O(online players).
- Measured on the development machine: building and encrypting one staff
  notice pair (top notice + chat line) costs about 0.28 µs. One broadcast to
  1,000 players is therefore about 0.3–0.5 ms of World time including channel
  sends; 32 notices due in the same tick would be about 10–15 ms. These are
  development-machine figures, not VPS measurements.
- The panel runs inside `wyd-game.service` (`CPUQuota=150%`,
  `MemoryMax=1200M`). HTTP goroutines do not block the World but consume the
  same CPU quota and garbage collector.
- The panel's read-only PostgreSQL pool has 2 connections; the game pool has
  8. Both share the same server, cache and disk with autosave and critical
  writes.
- Every persisted audit row is a write. Read-only panel requests are audited
  today, so an auto-refreshing page would turn into steady write traffic.

Cost classes used in the decision table:

| Class | Where it runs | Allowed in production |
| --- | --- | --- |
| A | Build time or the browser (static JSON from `cmd/web-export`) | Yes |
| B | Panel HTTP goroutine + bounded PostgreSQL read | Yes, with limits and timeouts |
| C | Bounded World read through the single admission gate | Yes, cached 5–15 s, refused when busy |
| D | World mutation + critical persistence | Yes, rare, typed, idempotent, audited |
| E | Separate process (helper service) or local tools | Helper only; tools run locally |

<a id="world-queue-cancellation"></a>
For queued World operations, a canceled request returns an error with an
empty result. The World can finish an operation it already started. Use the
same operation ID when retrying such a mutation.

Rules carried from the research cost audit and kept as non-negotiable:

1. Only the World mutates gameplay; the panel sends typed commands.
2. No SQL, file I/O, journal reads, network calls, simulation or large
   serialization on the World goroutine.
3. Static game data stays in `data/`; editors produce diffs for review and
   deploy, never live catalog mutation.
4. Optional panel reads back off (`429`/`503`) when World lag, queue age or
   persistence backlog exceed thresholds.
5. Load tests, simulators and editors run on the local machine, never on the
   production VPS.

<a id="implementation-plan-stage-gates"></a>
### Stage gates

The server is an open beta without a staging environment (decision 3).
Load comparisons run on the maintainer's machine (local PostgreSQL 18, local
`tm.exe`, a disposable `wydgo_loadtest` database and `cmd/loadtest` as
documented in [operations](operations.md#run-the-load-test)) and are required
only for features with World cost (classes C and D). Their absolute numbers do
not predict the VPS; only the with/without comparison on the same machine is
a gate. No load test runs on the VPS.

A stage is closed only when:

- Go tests, `go vet`, portal check/tests and the affected PostgreSQL
  integration tests pass;
- for class C and D features, the local load comparison (same
  scenario and bot count with and without 1–3 staff sessions using the new
  features, three runs each) shows p99 loop lag within baseline +5 ms, p99
  tick duration within baseline ×1.05, and no sustained growth of command
  queue depth/age or persistence backlog. These thresholds are initial targets
  to calibrate against measured variance, not proven limits;
- after release, VPS loop lag, tick duration and queue age read through the
  loopback metrics show no regression against the previous release;
- real-client acceptance is recorded for any feature a player can see.

<a id="implementation-plan-work-packages"></a>
### Work packages

The research features overlap: many of them are different screens over the
same piece of infrastructure. The plan is therefore organized in ten work
packages, each built once and reused. A package lists the research features
it absorbs; the traceability table at the end maps every F-number.

| Package | Shared infrastructure | Absorbs | Cost |
| --- | --- | --- | --- |
| WP1 Close P1 | — | P1 acceptance, notice cap | C |
| WP2 Audit hygiene | `staff_audit` writer | audit write filtering, retention, boot receipt (F24 remainder) | B |
| WP3 Metrics and protection | In-process `expvar` sampler | F01, F18, F27, lag histogram, circuit breaker, F35 counters | A + B |
| WP4 World read model | Existing Overview read (single admission gate), extended with optional sections and a shared cache | F02 filters, F04 live layer, F13, F31 live query | C |
| WP5 Operations helper | `wyd-log-reader` service on a Unix socket | F36, F19 | E + B |
| WP6 Account investigation | Panel read-only PostgreSQL pool | F03, F06 inspection, login history, F07/F34 case log, F35 review queue | B |
| WP7 Build-time export | `cmd/web-export` static JSON and Astro build | F15, F29, F31 layers, F04 terrain image, F20/F32 content | A |
| WP8 Event outbox | One append-only event table written in the critical transaction | F05, F26, F28, F21 source data | D + E |
| WP9 Typed commands v2 | Existing receipt/idempotency pattern; world events extend the global drop event | F06 grants, EXP/drop multipliers, instance and war controls, F17 index, PIN re-entry | D |
| WP10 Local toolchain | Server loaders and rules reused by local tools | F10, F25, F30, F11, F14, F16, F22/F33, F21 rollups | E |

Removed as duplicates or rejected: F09 (decision 1), F23 (production bots),
F08 remainder (guild/area notices, no current need), F03 progression edits (no
current need).

<a id="implementation-plan-reuse-of-existing-features"></a>
#### Reuse of existing features

Each package extends what the panel already has instead of adding a parallel
screen or contract:

| Existing feature | Absorbs | Consequence |
| --- | --- | --- |
| Bosses panel (`GET /staff/bosses`: alive, HP/MaxHP, position, spawn, respawn time) | F12 boss monitor | Mostly delivered. Only the current phase (already tracked in `BossRuntime.Phase`) is added to the existing status, in stage 1. |
| Overview cards and diagnostics | F01, F18 charts | Charts render on the existing Overview, not a new dashboard page. |
| Overview read and player list | F02 filters, F04 live layer, F13, F31 query | New sections of the same World read, same gate and cache. |
| Player inspector and persistent snapshot | F06 inspection | Inventory/Cargo added to the inspector, reusing the player portal item presentation. |
| Account directory and Sanctions panel | F03, F07, F34 | The account page is the directory row expanded: characters, sanctions, login history, staff actions, case notes. The standalone Sanctions lookup becomes that page. |
| Audit history viewer | F26 event explorer | One viewer with two sources (staff audit, game events) and the same keyset paging. |
| Premium `donate_ledger` | F05 for premium currency | Stays the authoritative premium ledger; `game_events` does not duplicate it and the explorer reads both. |
| Global drop event control | EXP/drop multipliers | Same process-local event model (epoch, expected event ID, duration, stop); becomes a "World events" panel with item drop, drop rate and EXP modes. |
| Colosseum and other event panels | F13 instance actions | Instance status shows the existing Colosseum status; new instance actions follow the Colosseum command pattern. |
| Maintenance panel and countdown | F24 receipt, F19 backups | Last start/stop receipt and backup status shown in the same panel. |
| Staff message and kick/teleport receipts | WP9 envelope | Every new mutation uses the same epoch/session/operation envelope. |

<a id="implementation-plan-panel-navigation"></a>
#### Panel navigation

The sidebar has grown one link per feature. It is regrouped into six areas as
packages land, without changing endpoints:

| Area | Contents |
| --- | --- |
| Overview | Metrics, charts, diagnostics (WP3) |
| Players | Online list, filters, inspector, message, kick, teleport, live map (WP4) |
| Accounts | Directory, account page with sanctions, history, cases (WP6), account creation |
| World events | Global drop and multipliers, quiz, bosses, PvP door, OX, Colosseum, instances, premium shop |
| Operations | Notices, maintenance, logs, backups (WP5) |
| Audit | Staff audit and game events (WP2, WP8) |

<a id="implementation-plan-wp1--close-p1-stage-0"></a>
#### WP1 — close P1 (stage 0)

- Grant the five new capabilities, rebuild the panel, real-client acceptance
  of ban/mute/notice/countdown and one restart on the VPS.
- Deliver at most one staff broadcast per tick; countdown notices first, other
  due notices move to the next tick.

Status 2026-10-22: capabilities granted in the local and VPS-template staff
files; broadcast cap implemented and automated-tested. Pending: panel
rebuild, real-client acceptance and the VPS release/restart.

<a id="implementation-plan-wp2--audit-hygiene-stage-0"></a>
#### WP2 — audit hygiene (stage 0)

- Persist only mutations, denials and failures in `staff_audit`; read-only
  successes (overview, directory, snapshots, audit reads) stay in stderr.
  Required before anything polls.
- Batched retention (default 365 days) run by the panel writer off-peak.
- At startup the server writes one `server.start` row with build version and
  hash. A scheduled restart is confirmed when that row follows the
  `server.shutdown` row, without a separate readiness service.

Status 2026-10-22: implemented and automated-tested, including PostgreSQL
pruning on a temporary cluster. Details in
[staff operations](#audit-history). Pending: first VPS
start to confirm the boot receipt there.

<a id="implementation-plan-wp3--metrics-and-protection-stage-1"></a>
#### WP3 — metrics and protection (stage 1)

- Fixed-bucket loop-lag histogram (`world_loop_lag_buckets`); it is the base
  of every load gate.
- One in-process sampler reads existing `expvar` values every 10 s into a 24 h
  ring buffer (about 8,640 samples × ~20 metrics) and serves dashboard and
  performance charts from that cache (F01, F18). `/debug/pprof` stays
  loopback.
- The same sampler drives the circuit breaker: optional panel reads return
  `503 temporarily_unavailable` while lag, queue age or
  `postgres_async_queue_depth` exceed thresholds.
- New counters are fixed-cardinality and added only by the feature that needs
  them (F27), including movement/packet rejection counters for F35.

Status 2026-10-22: implemented and automated-tested (lag histogram, sampler,
charts, breaker). F35 counters are added later with their review queue.
Details in [staff operations](#load-history-and-protection).

<a id="implementation-plan-wp4--world-read-model-stages-1-and-3"></a>
#### WP4 — World read model (stages 1 and 3)

The existing Overview read gains optional sections, keeping its single
admission gate, plus a 5–15 s shared cache. Each section is bounded:

- stage 1: player filters (level, class, guild, area) inside the existing
  overview pass (F02); current boss phase added to the existing bosses status
  (F12);
- stage 3: viewport snapshot from the spatial index with a cell range and
  entity cap (F04 live layer); active instances with members, stage and
  deadlines (F13); per-coordinate rule query (F31).

No global map, push stream or per-mob polling.

Status 2026-10-22 (stage 3): viewport map (up to 128-cell radius, 200
players, 400 monsters, 12 reads a minute per staff), active item-instance
monitor and per-cell rule query implemented and automated-tested. The map and
instance reads share the overview gate and pause under the circuit breaker;
the cell query reads only static data.

Status 2026-10-22: stage 1 part (player filters, boss phase) implemented and
automated-tested. Filters reuse the overview pass; the breaker treats them as
optional reads.

<a id="implementation-plan-wp5--operations-helper-stage-2-authorized"></a>
#### WP5 — operations helper (stage 2, authorized)

`wyd-log-reader` service on a Unix socket, fixed allowlist (game, player and
backup units, plus the backup receipt file), 200 default/500 maximum lines,
cursor paging, `operations.logs.read`. Shows logs (F36) and backup status:
time, size, checksum, last restore test, with no download or restore (F19).
Installed through `wyd-release`; the game process gains no journal
permission.

Status 2026-10-22: implemented and automated-tested (protocol, filtering,
peer check, receipts, Linux cross-build); release scripts install the
socket, service and user. Pending: the VPS release and a real journald read
there. Details in [staff operations](#server-logs-and-backup-status).

<a id="implementation-plan-wp6--account-investigation-stages-2-and-3"></a>
#### WP6 — account investigation (stages 2 and 3)

The account directory row expands into one account page over the read-only
pool, replacing the standalone Sanctions lookup:

- stage 2: characters, sanctions, staff actions targeting the account, login
  history (F03) and, in the existing player inspector, read-only
  Inventory/Cargo/equipment using the player portal item presentation (F06). Login history is
  a new `account_logins` table written off the World loop (one row per
  admitted login, IP visible only with a dedicated capability, 90-day
  retention). Status 2026-10-22: implemented and automated-tested, including
  the v9→v10 upgrade on a temporary PostgreSQL cluster;
- stage 3: case notes on the same page linking sanctions, audit entries,
  `BUG-NNN` records and anomaly counters under review (F07, F34, F35). A
  separate ticket system is not planned; player-submitted tickets would come
  later through the player API.

Status 2026-10-22: stage 3 case notes implemented and automated-tested
(schema v11, append-only, BUG-NNN links). Anomaly counters (F35) are not built
yet, so the page has nothing of that kind to link.

<a id="implementation-plan-wp7--build-time-export-stage-3"></a>
#### WP7 — build-time export (stage 3)

Zero World cost:

- item/NPC/quest cross-references (F15) and the dependency validator for
  unresolved references (F29);
- terrain and zone layers rendered once for the map (F04 background, F31);
- news moved from `web/portal/src/data/public-content.ts` to one Markdown
  file per post with validated front matter, rendered without raw HTML; site
  banner as a build flag (F20, F32, decision 2).

Status 2026-10-22: implemented and automated-tested, with one deliberate
change. The cross-reference index, validator and terrain image are built once
when the server starts (`internal/staffcontent`) and served only through the
authenticated panel API, not exported at build time: the release copies the
panel's static assets into the public site, so data bundled into them would
become public. Crafting recipes are not indexed because they are code, not
data files. The news pages build byte-identical to the previous ones. The
real data currently has 175 warnings: 107 monster drops and 68 shop slots
point at item IDs missing from `itemlist.csv`. Review fixes the same day: the
index shows the effective drop rate from the rule the World uses
(`model.DropRateForSlot`) and "every kill" for guaranteed or zero rates;
generators the World reserves for item instances or the Colosseum are
labeled and never reported as boot errors; a generator using one template
as leader and follower is one row; the live-map quota counts only served
reads; and writing a case note re-checks permission right before the write.

<a id="implementation-plan-wp8--event-outbox-stage-4-measured"></a>
#### WP8 — event outbox (stage 4, measured)

Status on 2026-12-22: schema version 24 and all account writes record the history. PostgreSQL tests cover it.
The staff search is implemented. The retention job is not. A 300-bot run is measured, but real play is not. No release contains this work.
[LP-04](../launch-plan.md#lp-04--economy-history) owns this work.

`game_events` is the only history of items and gold. Do not define a second event table.
One write adds its events in the transaction that changes the accounts.
Every durable change of an item or of gold has an event, for each operation and not for a selected list.
`donate_ledger` stays the authority for Donate. A premium purchase writes the Donate debit there and the new item here.

The table also supplies:

- the item and gold history (F05) and the event explorer, next to `staff_audit` and `donate_ledger` (F26);
- Discord webhooks, read by a worker outside the World with backoff and rate limits (F28);
- the source data for analytics rollups (WP10).

**Derivation.** [`economy_events.go`](../../SOURCE/SERVER/internal/store/economy_events.go) compares the holdings of all accounts of one write.
No producer writes an event by hand, so a new feature cannot bypass the history.
Holdings are the equipment, inventory and other celestial form of each character, each sealed character, and Cargo.
The adapter calls it inside the transaction callback. A serialization retry then compares again.
The previous items come from `item_instances`. The previous gold comes from `accounts.history_gold`.
That column holds the gold that the history already explains, and the same statement updates it with the payload.
A direct payload edit changes neither source. The next write then shows the difference as a `create` or a `gold` event.
The registration website cannot write events. The first game write of the account records its starter items as `registration`.
Upgrade 24 fills `history_gold` and adds one `opening` event for each stored item and each gold balance.

**Errors.** The history never repairs or guesses a state.

| Case | Result in production |
| --- | --- |
| Missing or unknown reason | The event has the reason `unknown`; a log line for each label and a counter report it |
| Wrong ground context, for example an object without identity | The change appears as `create` or `destroy`; log and counter |
| Unreadable first payload of a registered account | The write continues; log and counter |
| States that contradict each other, for example one identity at two places | The write is a certified rejection; nothing is stored and the player keeps the previous state |
| Failed INSERT of the events | The whole transaction fails, so neither the save nor its events commit |

A failed INSERT with a PostgreSQL error is a certified rejection. The database keeps the previous state.
The player command fails with its normal save message. An autosave keeps the live state, logs the rejection and tries again.
The first successful save then stores the live state and records the complete difference.
While the cause remains, each economic save fails. If the process ends in that time, the live changes since the last commit are lost.
The error log reports the cause. The server never continues without history to avoid this case.
A lost connection during COMMIT follows the unknown-result rules, and is not a history case.

The metrics are `postgres_economy_events_total`, `postgres_economy_unknown_reason_total`,
`postgres_economy_context_errors_total` and `postgres_economy_rejected_writes_total`.

**Columns.**

| Column | Content |
| --- | --- |
| `id`, `created_at` | Order and database time |
| `operation_id`, `ordinal` | One committed store write and the position of the event in it. A cut can leave gaps in the positions |
| `channel` | Channel that submitted the write; 0 for a tool |
| `reason`, `detail` | Closed reason and the short label of the operation, for example the recipe or the NPC service |
| `kind` | What happened to the item or the gold |
| `account_key`, `character_uid` | Account that owns the change, and its active character |
| `counterpart` | Other account of a transfer, or `ground` |
| `location` | Place in the format of `item_instances.location` |
| `item_uid`, `related_uid` | Changed instance, and the other instance of a split or merge |
| `item_index`, `effects`, `expires_unix` | Value of the instance after the event, or before its removal |
| `delta`, `balance_after` | Signed change and result: units of the instance, or total gold of the account |

| Kind | Meaning |
| --- | --- |
| `create`, `destroy` | The instance starts or ends with this quantity |
| `quantity` | The same instance gains or loses units that no other instance explains |
| `split_out`, `split_in`, `merge_out`, `merge_in` | Units move between two instances with equal attributes |
| `transfer_out`, `transfer_in` | The instance changes account inside one write |
| `transform_out`, `transform_in` | The same instance changes its item index |
| `ground_drop`, `ground_pickup` | The instance leaves an account for the ground, or enters one from it |
| `ground_expiry`, `ground_lost` | A dropped object expired, or its channel process ended; `delta` is 0 |
| `attributes` | Refinement, effects, deadline, mount level or mount lives changed; `delta` is 0 |
| `gold` | The total gold of the account changed |
| `opening` | Balance at the start of the history |

These rules hold for each account:

- The sum of `delta` for one item index equals the units that the account owns.
- The sum of the `gold` events equals the gold of all characters, sealed characters and Cargo.
- Each `balance_after` equals the previous balance of that instance or account plus `delta`.
- All split, merge and transfer events of one operation sum to zero.

The first two sums always include the [totals](#economy-history-retention). The last two rules hold only where the cut removed no event.

A new stack is a split only if its source still exists. A replaced identity is a `destroy` and a `create`.

**Reasons.** The set is closed in code. An unknown or missing reason becomes `unknown`.
A test scans the account writes of the critical coordinator in the game package. It fails if one has no reason.
The synchronous fallbacks, for example `saveGuildState`, `saveAccountsAtomic` and `saveTradeAccounts`, supply no context.
Production cannot reach them: the configuration requires a critical worker, and the synchronous gate refuses them during play.
Only the final save of a shutdown passes that gate. It uses `session`, but an account without an active character uses `unknown`.
Such an account has no gameplay change after its last commit, so it normally records nothing.

| Reason | Operations |
| --- | --- |
| `opening`, `registration` | Start of the history; starter items of a new account |
| `character_create`, `character_delete`, `session` | Character changes; autosave, logout, channel transfer and final save |
| `kill`, `pvp`, `quest` | Mob rewards and drops; player death; quest rewards and costs |
| `instance_entry`, `instance_reward`, `world_event` | Tickets; room rewards; quiz, OX, Rune Track and similar events |
| `shop_purchase`, `shop_sale`, `npc_service`, `premium` | NPC trade, paid NPC services, premium shop and coins |
| `trade`, `player_shop` | Exchange between players |
| `craft`, `consumable`, `skill`, `mount`, `seal`, `stack` | Item use and composition |
| `ground`, `discard`, `item_expiry` | Drop, pickup and ground end; deletion by the player; end of a timed item |
| `guild`, `gamble`, `colosseum` | Costs, bets, prizes and credits. `treasury` occurs only in old records |
| `staff`, `maintenance`, `unknown` | Staff action, offline tool, missing reason |

A `session` event that creates units or gold is an anomaly. The [economy audit](operations.md#economy-audit-and-alerts) reports it.
It also reports `unknown` and each unexplained gain in `trade`, `player_shop` and `stack`.

**Operation context.** The accounts cannot show the reason, the ground object or the active character.
The producer sets the reason and detail in `criticalWrite`, together with the ground objects that it picks up or drops.
Shared write helpers take the reason from their operation label in
[`critical_persistence_economy.go`](../../SOURCE/SERVER/internal/game/critical_persistence_economy.go).
The coordinator adds the channel and each active character when it copies the accounts for the worker.
The store creates the operation ID. The coordinator attaches the context to the detached account copies. The live account never holds it, and JSON never contains it.
The adapters keep their signatures. The account snapshot carries the context to the shared write function.
The function derives counterpart accounts from the write.
`detail` is the label of the operation. It does not name the shop, room, guild or city yet.

**Not recorded.**

- A move between slots, equipment, characters, a seal and Cargo of one account. This includes gold deposits.
- An autosave that changes no item and no gold.
- HP, food and hunting progress of a mount, and the pause time of a fairy.
- An ordinary mob drop while it lies on the ground. Its history starts at the pickup.
- Named character counters, such as fame and Kefra entries. An item that becomes a counter is only a `destroy` or `quantity`.
- The jackpot balance. The account side has an event; the shared balance has none.

**Ground objects.** They exist only in the channel process, except a retained Water reward.
A pickup and a drop belong to the account transaction.
Expiry writes one `ground_expiry` event for an object that a player dropped. This write is asynchronous.
At startup, after the process fence, the store writes `ground_lost` for each earlier drop of the channel without a later event.
This includes an expiry that the ended process did not store. Each dropped identity then has exactly one end.
A restored Water reward comes from a mob. It has no `ground_drop`, so this rule does not affect it.
Two pickups of one UID without a drop between them prove a duplication. The economy audit reports this case.

**Idempotency.** The events and the accounts share one COMMIT.
The [transaction ID](critical-persistence-plan.md#w4-durable-record-decision-2026-11-01) stays the outcome record.
A committed unknown result contains its events, and an aborted one contains none. Neither is replayed.
The comparison uses the stored state, so a second application of the same accounts finds no change and adds no event.
A new attempt after a certified rejection has a new operation ID.

**Protection.** `wyd_game` owns the database and applies the schema. `REVOKE` does not stop an owner.
The first version therefore prevents accidents only. No code path contains an UPDATE of this table.
Only the history cut contains a DELETE, and it adds the sum of each removed event in the same transaction.
The off-host backups are the independent copy.
Stronger protection needs an administrator step outside the game role:

1. Create a role without login and a separate schema that this role owns.
2. Move the table to that schema. An owner of `public` can drop any table in `public`.
3. Grant only SELECT and INSERT to `wyd_game`.
4. Change the schema contract, which reads one schema and rejects functions and triggers.

The owner of a database can still drop the database. Ownership by another role closes that path too.

<a id="economy-history-retention"></a>
**Retention.** The owner selected these times on 2026-12-24. Schema v28 adds the two tables that they need.
An item that no longer exists becomes a daily sum. An item that exists keeps its first record, its owners and its attribute changes.
[`economy_cut.go`](../../SOURCE/SERVER/internal/store/economy_cut.go) has the exact rules.

| Record | Detail |
| --- | --- |
| Gold from `kill`, `shop_sale`, `shop_purchase`, `npc_service` and `consumable` | 2 days |
| Units that a player consumed | 2 days |
| Ended item with one owner and only ordinary reasons, which gave no units to another item | 2 days |
| All other gold, and every other ended item | 30 days |
| Splits, merges and unit changes of an item that exists | 30 days |
| Drop and pickup of an item that exists, by one account. They go only after the next drop | 30 days |
| First record, change of owner, transformation and attribute change of an item that exists | While the item exists. Its end then selects the 2 or the 30 days |
| `opening` balance of gold | Always, one event for each old account |
| Donate and payments | Always, in their own tables |

- The ordinary reasons are `kill`, `discard`, `ground`, `consumable`, `shop_sale`, `shop_purchase`, `item_expiry`, `stack` and `registration`.
  Every other reason, also a new one, uses 30 days.
- A stack move that created units, two pickups without a drop between them, and an item with two ends also use 30 days.
- An event that no earlier audit examined stays. The first audit after a stop continues where the last one ended, for at most 30 days.
- `game_event_totals` has one row for each account, creation time of that account, UTC day, item, reason and kind.
  After 90 days, the rows of a complete month become one row.
- `game_event_cut` has one row with the last event that each rule examined. Each event is examined once by each rule.
- The cut finds an item by its last event, so it also finds an item that ends after its first events were examined.
- One transaction removes at most 5,000 examined events with their items, adds the sums and moves the position.
- The cut runs only after an [economy audit](operations.md#history-cut) without a difference. A difference pauses it, and only an operator continues it.

A plain delete by date is not allowed. Do not partition the table before a measurement needs it.

**Account deletion.** The table has no foreign key, so its events remain.
A later account with the same name starts with `registration` events. No production code deletes accounts now.

**Staff search.** One read-only endpoint uses the panel pool and pages by descending `id`, with at most 100 events.
It accepts an item UID, an account, and a time range. A search without UID or account has a maximum range of 24 hours.
The item search also returns events that name the UID in `related_uid`. This follows a stack through splits and merges.
The capability `staff.economy.read` protects it. No tracked staff file grants it by default.

- Endpoint: `GET /api/v1/staff/economy/events`. Panel section: **Item and gold history**.
- Select an account or an item UID in a result to continue the search from it.
- A time search first finds the first and last `id` of the range with the time index.
- `GET /api/v1/staff/economy/totals` pages the sums of one account, newest day first. The panel shows them in their own list.
  They have no exact time and no item UID.
- The relation view counts exchanges from the events. Most exchanges older than 30 days are not in it.
- A dedicated panel database role needs SELECT on `game_events`, `game_event_totals` and `game_event_cut`.
  Without it, the search reports `economy_unavailable`.

**Estimated volume.** These values are assumptions, not measurements.

| Item | Estimate |
| --- | --- |
| Active player | 0.1 potion, 0.03 gold reward and 0.03 other change each second |
| 300 active players | About 48 events/s, or 170,000 rows/h |
| Storage | About 360 bytes for each row with its indexes, or 60 MB/h |
| Day at one third of that activity | About 0.5 GB |

A [hunting run on 2026-12-24](../../.agents/research/launch-audit-2026-12-22.md#size-of-the-economy-history) gave a higher value.
It projects about 2.4 GB each day for 300 players at one third of that activity.

A gold reward occurs in one of 19 kills of a mob at level 50 or above. Other kills without a drop add no event.
Each event accompanies an account write that already exists, so the number of transactions does not increase.

A paired local benchmark on 2026-12-22 used PostgreSQL 16 and one account with 300 items.
A save without an economic change adds 0 rows, a gold change 1 row, and a potion with gold 2 rows.
Each save took about 4 to 5 ms with and without the history. The difference is below the noise of that machine.
A [paired load with 300 bots](../../.agents/research/launch-audit-2026-12-22.md#cost-of-the-economy-history) ran on 2026-12-23.
The history added about 31% to the WAL and about 380 bytes for each event. No write was rejected.
Real play and the VPS are not measured.

**Gate.** Compare commit latency, WAL growth, rows per hour and the critical-write queue in a paired local load run at 300 players.
If the result exceeds the budget, reduce the row size or group potion events. Do not disable the history without an owner decision.

<a id="implementation-plan-wp9--typed-commands-v2-stage-4-after-wp8"></a>
#### WP9 — typed commands v2 (stage 4, after WP8)

All new mutations reuse the existing pattern (typed body, operation ID,
receipt, execution-time re-check, audit) and write their event to WP8:

- grant/remove/restore items and gold, online characters only in the first
  version, full inventory refused (F06);
- EXP and drop-rate multipliers as new modes of the existing global drop
  event (same epoch, expected event ID, duration and stop), shown in one World
  events panel;
- instance cancel with full cleanup and guild war force/cancel, following the
  Colosseum command pattern and only where the system already has a safe
  lifecycle;
- optional PIN re-entry for shutdown, bans and grants (the replacement for
  F09's step-up);
- the panel lists these commands in one action index (F17). No macros, shell
  or scripts.

<a id="implementation-plan-wp10--local-toolchain-stage-5"></a>
#### WP10 — local toolchain (stage 5)

Command-line tools run on the maintainer's machine, sharing the server loaders
and rules:

- data editors that produce a reviewable diff for `data/` (F10, F25, F30),
  validated by the WP7 checker;
- drop, craft and combat simulators with a fixed seed (F11, F14, F16);
- `cmd/loadtest` scenarios against a local disposable database (F22, F33);
- nightly analytics rollups from WP8 events, read by the panel (F21).

<a id="implementation-plan-order"></a>
### Order

| Stage | Packages | Starts when |
| --- | --- | --- |
| 0 | WP1, WP2 | Now |
| 1 | WP3, WP4 (player filters, boss phase) | Stage 0 released |
| 2 | WP5, WP6 (account page) | Lag histogram available |
| 3 | WP4 (map, instances, zones), WP6 (cases), WP7 | Stage 2 released |
| 4 | WP8, then WP9 | Local load baseline recorded |
| 5 | WP10 | Independent; any time after WP7 |

<a id="implementation-plan-traceability"></a>
### Traceability

| Feature | Package | Feature | Package |
| --- | --- | --- | --- |
| F01 | WP3 | F19 | WP5 |
| F02 | WP4 | F20 | WP7 |
| F03 | WP6 (edits deferred) | F21 | WP8 data, WP10 rollups |
| F04 | WP4 live layer, WP7 terrain | F22 | WP10 |
| F05 | WP8 | F23 | Rejected |
| F06 | WP6 view, WP9 grants | F24 | Done in P1, receipt in WP2 |
| F07 | WP6 | F25 | WP10 |
| F08 | Done in P1, segmentation deferred | F26 | WP8 |
| F09 | Rejected (decision 1) | F27 | WP3 |
| F10 | WP10 | F28 | WP8 |
| F11 | WP10 | F29 | WP7 |
| F12 | Bosses panel, phase field in WP4 | F30 | WP10 |
| F13 | WP4 | F31 | WP7 layers, WP4 query |
| F14 | WP10 | F32 | WP7 |
| F15 | WP7 | F33 | WP10 |
| F16 | WP10 | F34 | WP6 |
| F17 | WP9 | F35 | WP3 counters, WP6 review |
| F18 | WP3 | F36 | WP5 |

<a id="implementation-plan-decisions-2026-10-22"></a>
### Decisions (2026-10-22)

1. Staff authentication stays account password + PIN; no TOTP (F09 rejected).
2. Site content is Markdown in Git, published by build and release (F20).
3. No staging environment. The server is an open beta, so the usual flow
   stays: test on the maintainer's machine, release, then watch the VPS
   metrics. Load comparisons and editors/simulators (stage 5) run on that
   machine when needed. Linux-only parts (journald for F36, systemd restart)
   are validated on the VPS during release.
4. The `wyd-log-reader` helper service is authorized for the VPS (F36).
