# Launch audit: economy, persistence and load

Date: 2026-12-22. Source: `main` at `9f6354bb9`, without product changes.
The [launch execution plan](../../DOCS/launch-plan.md) owns the resulting work.
The [bug register](../../DOCS/bug-register.md#bug-080-and-bug-081--rejected-saves-without-recovery) owns the defect status.

## Automated results

| Check | Result | Limit |
| --- | --- | --- |
| Economy conservation | 80 runs of 4,000 steps made 102,888 writes and about 9,787 trades. No UID was duplicated and no gold was added. | Covers trade, shops, ground, cargo, split and merge. It excludes crafting, quests, instance rewards, guild economy and wars. |
| Mutation check | An injected split defect failed in both selected seeds. | One defect type |
| Item use | 3,148 items were tried and 136 were consumed. No gain occurred without consumption. | One level 354 character |
| NPC shops | 1,751 listings had no active buy and resell profit. | Fourteen equal-price listings belong to test shops only. |
| Load | 300 bots used 11% of one core and 241 MB. The worst tick bucket was 25 ms. | One local channel for 150 seconds. Bots did not trade, buy or craft. |
| PostgreSQL outage | 23 of 60 accounts entered after recovery. The other 37 stayed locked. | Local PostgreSQL 16, killed during disconnects |

The first simulation runs passed without any write because the fixtures were invalid.
The reported runs use corrected fixtures and a measured write count.

## Load with the economy history

These runs used the uncommitted working tree with schema version 25. PostgreSQL 16, the server and the bots shared 4 logical processors.
The bots of one local channel moved in groups of five and cast Foema spells at mobs.

| Measurement | 300 bots, 6 minutes | 450 bots, 4 minutes |
| --- | --- | --- |
| Entered, errors, disconnects | 300, 0, 0 | 450, 0, 0 |
| Queue age p99, upper bound | 5 ms | 5 ms |
| Queue age maximum, upper bound | 60 ms | 114 ms |
| Slowest tick bucket | 25 ms | 100 ms, one tick |
| Critical writes | 34,190 committed, 0 rejected, 0 unknown | 32,151 committed, 0 rejected, 0 unknown |
| Server memory | 254 MB | 317 MB |
| Server processor time | 82 s | 94 s |

The economy audit ran during the first run. It read 301 accounts in 185 ms and found no difference.
The bots did not trade, buy or craft. Their 437 and 299 history events do not predict the volume of real players.
No run without the history was made, so these values do not show its cost.

## Failure drill with two channels

Two channel processes shared one PostgreSQL 16 database and 300 bots, 150 on each channel. All programs shared 4 logical processors.

| Step | Result |
| --- | --- |
| Normal load for 4 minutes | 300 entered, no error. The slowest tick bucket was 50 ms. The audit found no difference. |
| Immediate stop of PostgreSQL for about 20 seconds | No client disconnected. The channels rejected 603 and 621 writes and quarantined none. |
| Forced end of channel 2 | Its 150 clients lost the connection. The channel was ready again after 7 seconds. |
| Login of all accounts | 300 of 300 entered without an error. |
| Audit after both channels stopped | 301 accounts, 252 items, no difference and no unexplained growth. |

No transaction had an unknown result, so this drill did not exercise the recovery of an unknown COMMIT.
The bots only moved and fought. The drill did not fill the disk or interrupt the client network.

## Commerce load and failures

These runs of 2026-12-23 used the `town` profile of the load generator. PostgreSQL 16, the servers and the bots shared 4 logical processors.
The bots traded, sold, bought, dropped, picked up, deleted and used the Compositor.

One channel held 300 bots for 5 minutes. No bot failed or disconnected.

| Measurement | Result |
| --- | --- |
| Completed trades, personal shop sales, NPC purchases, crafts | 2,470, 4,800, 5,814, 568 |
| Critical writes | 45,236 committed, 0 rejected, 0 unknown |
| Queue age p99 and maximum, upper bounds | 5 ms and 44 ms |
| History growth | 60,619 events and 22.8 MB |
| Audit | 301 accounts, 10,912 items, no difference |

Two channels then held 300 bots for 4 minutes, and a second run applied four failures. The complete drill ran two times.

| Step | First drill | Second drill, after BUG-088 |
| --- | --- | --- |
| Normal load | 36,124 committed, 25 rejected | 36,395 committed, 0 rejected |
| Account writes fail with `disk_full` for 20 s | Rejected, no quarantine | Rejected, no quarantine |
| Immediate stop of PostgreSQL for about 20 s | Rejected, no quarantine | Rejected, no quarantine |
| Channel 2 clients get no data for 40 s, then a reset | No account locked | No account locked |
| Forced end of channel 1 | Ready after 7 s | Ready after 7 s |
| Login of all accounts | 300 of 300 | 300 of 300 |
| Final audit | 10,013 items, no difference | 9,860 items, no difference |

The second drill replaced the local result files of the first drill. Only this table keeps the first values.
Codex reviewed the BUG-088 correction and the load profile without tests. It found no defect in the write path.
Its remark that the profile counted requests as results is corrected. The table uses `game_events` and the server log.

The first drill had one tick between 250 ms and 1 s in each channel when PostgreSQL started again.
A repetition captured the blocked tick. The goroutine was runnable in memory-only code and did not wait for the database.
The second drill had no tick above 100 ms. The probable cause is the shared processor. Measure it on the final host.

A trigger returned the `disk_full` error. The disk was not full, so a failed WAL write was not tested.
No transaction had an unknown result. The bots did not fight in these runs, and their trade rate is much higher than that of players.

A last run held 450 bots on two channels for 7 minutes: 300 with commerce and 150 with Foema combat.
All 450 entered without an error or a disconnect. The channels committed 84,231 writes.
They rejected 10 at the 500 ms limit while the bots entered. Rejected account saves were retried.
After the entry, the queue age p99 was at most 25 ms. The slowest tick was between 50 and 100 ms.
An equal run before it had three ticks between 100 and 250 ms, but its audit did not run because of a script error.
The audit of the last run read 451 accounts and 10,618 items and found no difference.

### Payments during the failures

On 2026-12-23, the two-channel drill ran two more times with a simulated payment provider, refunds and disputes.
Two payment workers ran, and one of them restarted every three seconds.

| Measurement | First run | Second run |
| --- | --- | --- |
| Failed answers of the provider | 30% | 3% |
| Orders paid, then partly or fully reversed | 352, 349 | 2,547, 2,529 |
| Orders with a wrong Donate total | 0 | 0 |
| Accounts whose balance differs from their applied credits | 0 | 0 |
| Final audit | 301 accounts, 11,216 items, no difference | 301 accounts, 11,139 items, no difference |

In the second run, the drill process logged 4,857 credits and reversals. The channels applied 4,846.
The other 11 belong to the template account, which never enters the game.
A connected bot received a credit after a median of 7 s, and after 37 s at most, during one minute of normal load.
The first run led to two changes: new orders come first, and a failed answer delays a new order for a shorter time.
A database with 74 orders was also dumped and restored on PostgreSQL 16. Both databases were equal.

### Cost of the economy history

On 2026-12-23, the commerce profile ran four times with 300 bots on one channel for 4 minutes.
The order was with, without, without and with the history. A build overlay removed only the event rows.
All programs shared 4 logical processors and PostgreSQL 16 on the development PC.

| Measurement | With history | Without history |
| --- | --- | --- |
| Committed writes, 0 rejected | 35,691 and 35,561 | 35,821 and 35,798 |
| Writes up to 5 ms | 81.7% and 78.0% | 84.0% and 83.9% |
| Writes up to 25 ms | 98.8% and 97.4% | 98.9% and 99.1% |
| WAL | 126.8 MB and 126.5 MB | 96.7 MB and 96.8 MB |
| Processor time of the server | 64.9 s and 63.6 s | 62.5 s and 60.5 s |
| New events | 51,234 and 50,652 | 0 |

One event used about 380 bytes with its indexes. The history increased the WAL by about 31%.
This rate is about 770,000 events and 290 MB each hour. Bots trade much more than players, so it is an upper value.
Real play is not measured.

### Reads and upgrades that grow with the accounts

These local measurements on 2026-12-23 used generated accounts and PostgreSQL 16 on the development PC.

| Operation | Size | Time | Limit |
| --- | --- | --- | --- |
| Upgrade v22 to v25 | 5,000 accounts, 1.5 million items | 26 s | 30 s before BUG-090, now 30 minutes |
| Upgrade v22 to v25 | 10,000 accounts, 3 million items | 98 s | 30 minutes |
| Website ranking | 10,000 accounts, 40,000 characters | 0.8 to 1.0 s | 3 s |

The ranking reads every stored account, at most once in 30 seconds. Its time grows with all registered accounts, not with the players online.
The page can therefore fail above about 30,000 accounts, or earlier on a slower host. No game function uses it.
Measure it on the final host. Use a stored ranking before the time approaches the limit.

## Persistence reproductions

Two deterministic tests used the production containment mode and one certified rejection.
PostgreSQL recovery was simulated by removing the failure and running the periodic checks for 20 cycles.

| Path | Result after recovery |
| --- | --- |
| Final disconnect save | One quarantine, zero transaction IDs, account reserved, new login refused |
| Background instance rows | One quarantine, zero transaction IDs, room reserved |

The XID recovery handles an unknown COMMIT. It cannot handle these cases because no transaction ID remains to check.
A third check showed that the final save writes the password hash that was loaded at login.

## Dependency results

`govulncheck` reported six reachable standard-library advisories with Go 1.27.4.
GO-2026-7037, GO-2026-7038, GO-2026-7039 and GO-2026-7049 list Go 1.27.5 as fixed.
The first, third and fourth also list 1.26.12. GO-2026-7038 starts in 1.27.
`npm audit` reported 13 portal findings: one critical, six high and six moderate.

On 2026-12-23, `go.mod` moved to Go 1.27.5. The archive from `go.dev` matched its published SHA-256.
The npm registry then reported 16 findings: one critical, nine high and six moderate.
Astro 7.5.3 and compatible lock updates left five: `domutils` and `css-select` (high), and `css-what`, `svgo` and `astro` (moderate).
They come from `svgo`, which reads only the SVG files of this repository during the build. No compatible correction exists.
`@astrojs/check` stays at 0.9.10 because 0.9.12 cannot convert the pages in this project.

With Go 1.27.5 and PostgreSQL 16, the server tests of the CI job, vet and both race steps passed on Windows.
The portal check, its 268 tests and its build passed.
Two channels then held 450 bots for 5 minutes, 300 with commerce and 150 with combat, inside 4 logical processors and 2 GB.
They committed 60,052 writes and rejected none. No tick exceeded 25 ms.
The audit read 451 accounts and 10,356 items and found no difference.

## PostgreSQL 18 container checks

These runs of 2026-12-23 used the local image `postgres:18-bookworm` (18.7, digest `d61945156bb8`) in Docker Desktop on Windows.
Go 1.27.5 and the test programs ran on Windows. The VPS was not used.

**Server suite.** The database tests and the remaining server suite passed: 23,271 results and no failure.
Of the 18 skipped tests, three need their own databases. They passed in separate runs.

**Restore rehearsal.** `backup_recovery.py` captured a database of schema 27 from a container with the production roles.
`test-backup.sh` restored it in its disposable container. It compared 32 tables and 9 accounts in 4 seconds.
It refused an archive with one changed byte and removed its container. Git Bash had no `flock`, so a stub replaced that lock.

**WAL archive.** `archive-wal.sh` stored three segments with the correct owner and size. PostgreSQL reported no failure.
After a file filled the spool, the script dropped the next segment and logged `WAL ARCHIVE GAP`.

**Full disk.** Two channels held 200 trading bots for 6 minutes. The database had a 600 MB volume, the production settings and one processor.
A file filled the volume two times for about 41 seconds.

| Moment | Result |
| --- | --- |
| First fill | `PANIC` while PostgreSQL created a WAL segment. Docker restarted the container seven times without success |
| Space released | The database accepted connections after 2 seconds, without an operator action |
| Second fill | PostgreSQL stayed active and refused writes that needed a new page |
| Writes with an unknown result | Eight, four in each channel. The recovery confirmed each one as committed and released its accounts |
| Refused writes | 3,467. None stayed pending |
| Bots | All 200 entered. Eight lost their connection, equal to the number of unknown writes |
| Slowest tick | Between 10 and 25 ms |
| Later login | 200 of 200 without a disconnect |
| Final audit | 201 accounts and 7,036 items, no difference |

This is the first load run with a real unknown COMMIT. It replaces the simulated `disk_full` trigger as evidence for a full disk.
A full game volume, which holds the logs and the web export, was not tested.

## External review reconciliation

Two agents reviewed the first version of the launch plan. Each claim was compared with the source.

| Claim | Disposition |
| --- | --- |
| No incremental schema upgrade | Confirmed in `applyPostgresSchemaTx` |
| Portal role cannot change passwords or insert credits | Confirmed in `player-privileges.sql` |
| Donate tables do not represent refunds | Confirmed in `postgres_schema.sql` |
| `pg_dump` cannot support point-in-time recovery | Confirmed |
| Partition declarations conflict with the schema parser | Partial. `PARTITION BY` is accepted; `PARTITION OF` is rejected. |
| Host migration needs a client patch | Confirmed. The client uses `inet_addr`. |
| Present PostgreSQL limit causes connection exhaustion | Not confirmed. Configured clients use up to about 25 of 32 connections. New consumers need a budget. |
| Four accounts per IP applies to each channel | Confirmed. Production runs one process per channel. |
| Final save is the only write without rejection handling | Refuted. Two background instance writes have the same gap. |
| Release script accepts a Go version below the minimum | Refuted by the `go.mod` directive. The script does not pin an exact newer version. |
| A18-08 remains open | Refuted. The client passes `m_szAccountDisplay`. The shop document was outdated. |
| The account lock finding is outdated | Refuted by the reproduction above. The request for durable evidence was correct. |
| LP-04 omitted the existing event contract | Confirmed. The staff plan defines `game_events`, but no source implements it. |

## Evidence limits

These results are `AUTOMATED TESTED` or `STATICALLY VERIFIED`. No game client or VPS test was run.
Temporary sources and logs are in ignored `build/audit-20261222/` and `build/review-20261222/`.
