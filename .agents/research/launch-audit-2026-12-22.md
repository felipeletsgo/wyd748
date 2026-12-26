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

## Size of the economy history

Date: 2026-12-24. Local PC, PostgreSQL 16, loopback, 4 processors. `AUTOMATED TESTED` for the listed runs only.
The prototype ran through a Go overlay in ignored `build/gremlin/`. No product file changed.

**Hunting run.** 20 accounts stood at 20 separate spots for 10 minutes. Each spot had five gremlins with a respawn of three seconds.
One hit killed one gremlin. The normal spawns were not used.

| Value | Result |
| --- | --- |
| Attacks | 11,930 |
| Items received | 2,624 |
| Kills with a gold reward | 4,037 |
| Items that the bots deleted | 1,539 |
| History rows | 8,200, or 2.8 MB with indexes |

**Write volume.** 20 hunters and 60 commerce bots ran together for 75 seconds.

| Part of the WAL | Share |
| --- | --- |
| `accounts` with its TOAST table | 62% |
| `game_events` with its indexes | 21% |
| Other tables | 17% |

One saved kill wrote 2.4 KB for a small account and 5.0 KB for a larger one. LZ4 did not reduce this.
Of 1,447 hunter saves, 678 had a history event. The other 53% changed only experience.

**Cut prototype.** The database held that mixed run and one generated day for 20 hunters, 1,505,746 rows in total.
The generated day used the measured rates, plus an assumed six potions each minute. The real `EconomyAuditor` ran before and after.

| Step | Detailed rows | Daily totals | Audit time | Audit result |
| --- | --- | --- | --- | --- |
| Before | 1,505,746 | 0 | 1.89 s | No difference |
| After the two-day rule | 6,686 | 1,220 | 0.10 s | No difference |
| Two-day rule applied to the mixed run also | 5,925 | 1,272 | 0.11 s | No difference |
| 30-day rule applied to all rows | 4,407 | 1,508 | 0.09 s | No difference |

Four injected defects were changed gold, a removed item row, an item with two owners and a double pickup.
The complete report was equal before and after the two-day rule. The later steps found the same number of differences and growth findings.
Every item that still existed kept at least one event.

**Cost.** The cut removed 1.5 million rows in 12 to 19 seconds, in transactions of 5,000 events.
One transaction took 4.7 seconds in one run; most took less than 0.1 seconds. The cut wrote 215 to 390 MB of WAL.
Seven repetitions of a smaller day kept the largest table size between 88 and 91 MB from the second day.
Without the unique index on `operation_id`, that size was 73 to 75 MB, and the inserts wrote 90 MB of WAL in place of 110 MB.

**Limits.** The generated day repeats a simple pattern. It does not measure real play, concurrent players during the cut, PostgreSQL 18 or the VPS.
The value for 300 players is a linear projection at one third of the bot activity. The audit limit is also a projection.
The [review of the history plan](#review-of-the-history-plan) later tested a hard stop and a second writer. It also corrected the value for the unique index.

## Review of the history plan

Date: 2026-12-24. Two agents reviewed the first version of [LP-19](../../DOCS/launch-plan.md#lp-19--economy-history-size).
Each claim was compared with the code or tested on a disposable PostgreSQL 16 database. `AUTOMATED TESTED` for the listed tests only.
The tests are in ignored `build/gremlin/`. No product file changed.

**First review.**

| Claim | Disposition |
| --- | --- |
| An account removed and created on one day mixes its totals | Partial. The cut runs days later and reads only events of the present account, so one day cannot mix. But a new account with an old name received the old totals. The audit then showed a false difference of 24,000 gold. The key now has the account creation time. No production code removes accounts. |
| The short rule removes the origin of units in a living stack | Confirmed. An item that gives units to another item now uses the 30-day rule. |
| Only negative consumable quantities are consumption | Confirmed. The prototype also removed 20 units that a box added. |
| The BRIN time index loses its order after deletions | Confirmed for the growth checks and the staff search. Refuted for `closeGroundDropsSQL`, which uses its partial index. |
| Daily totals grow without a limit and reach the audit limit | Confirmed for the size: 239 MB each year for 50 accounts with 60 totals each day. Refuted for the limit: the audit read that year in 0.6 seconds. Monthly totals now follow after 90 days. |
| The cut writes almost as much WAL as the INSERT | Refuted. The cut wrote 263 bytes for each event. The INSERT wrote 841 bytes on a small table, and 13 KB on a table with 4 million rows. |
| `lock_timeout` must protect the channel writes | Refuted. The game only adds rows. A second writer had a p99 of 17 ms alone and 9 ms during the cut. |
| The position misses an old item that ends later | Refuted, see the second review. |
| Hourly gold totals at the write remove most rows | True for the rows: gold was 49% of the hunting run. They save less than 5% of the WAL and remove recent evidence. Not adopted. |
| `wal_compression` and a longer checkpoint interval reduce the archive by 40% to 60% | Partial. With the present table, the WAL became 47% smaller, but the compressed archive only 19%. Without the unique index, the longer interval gave 14%, and `wal_compression` gave nothing. |
| zstd is 15% to 25% smaller than gzip for the archive | Confirmed and larger. WAL of the game server with 80 bots: 2.87 MB with gzip, 1.50 MB with zstd level 3. |
| `fillfactor=80` reduces an account write to some hundred bytes | Refuted. One write had 3,287 bytes with 100 and 3,286 with 80. PostgreSQL already avoided the index change in 99.9% of the updates. |
| Cargo in its own column reduces the account write | Partial. Cargo is 31% of the document text. This needs a new persistence contract, so it is not part of this package. |
| Shorter columns reduce the row | Confirmed: 214 in place of 256 bytes. Postponed. |

**Second review.**

| Claim | Disposition |
| --- | --- |
| The unique index on `operation_id` protects against repeated events | Refuted. The INSERT creates the ID, so a repeated change has another one. The test stored the same change twice with the index active. |
| A living item that the cut examined is never examined again | Refuted. Its end is a new event with a higher `id`. The second cut removed the complete chain. The plan now says this clearly. |
| The complete family of a split or merge must stay together | Partial. The direct link stays for 30 days. A complete family can grow without a limit. |
| An operation needs a receipt with a hash | The fact is true: an operation can lose some events. No code needs the complete operation. Hunting had 61 events in 49 operations, so receipts would replace the removed rows. Not adopted. |
| The plan does not define how the audit reads the totals | Partial. The prototype already had it, but the plan was too short. `balance_after`, the panel pages and the growth checks are now explicit. |
| The advisory lock does not stop game writes | True, and not necessary, because the game never changes an old event. The cut needs a second connection. The plan now has it. |
| A `DELETE` does not return the space | True for the file size. The space was reused, and the table stayed stable in seven cycles. The plan now has an alert on the table size. |
| The staff contract forbids this change | Already in the plan. The plan now also names `opening`, `balance_after` and `ordinal`. |
| Start with seven days | Adopted as the first value. It gives more time to examine a report of a player. |
| The upgrade needs fixtures, a catalog contract and a rollback rule | Already present in LP-17. |

Both reviews missed `ReadActivityRelations`, which counts trades from detailed events. They also missed that repeated drops and pickups of one living item add rows without a limit.

**Unique index.** The first study used a small table and measured only 18% less WAL without this index. That value is too low for a large history.
Its random values touch another page for almost each event, and PostgreSQL then writes the complete page after each checkpoint.
300 accounts with 4 million earlier events received 43,200 saves. Every second save added one event.

| Table | Checkpoint | `wal_compression` | WAL for each save | gzip | zstd level 3 |
| --- | --- | --- | --- | --- | --- |
| Present indexes | 5 minutes | off | 11,953 bytes | 251 MB | 190 MB |
| Present indexes | 15 minutes | zstd | 6,284 bytes | 203 MB | 153 MB |
| Proposed indexes | 5 minutes | off | 4,677 bytes | 109 MB | 66 MB |
| Proposed indexes | 5 minutes | zstd | 4,162 bytes | 112 MB | 69 MB |
| Proposed indexes | 15 minutes | off | 4,174 bytes | 95 MB | 53 MB |
| Proposed indexes | 15 minutes | zstd | 3,845 bytes | 96 MB | 54 MB |

A first run without control of autovacuum gave contradictory values. This table comes from the repeated run with frozen tables.

**Time index.** Nine generated days had four cuts each day, and 5% of the items stayed.

| Query | BRIN, pages of 11,821 | B-tree, pages of 11,807 |
| --- | --- | --- |
| Growth check of the last six hours | 3,378 | 1,300 |
| Staff search of one hour | 10,165 | 221 |

**Hard stop.** PostgreSQL stopped without a warning during a cut of 1.5 million events, while a second connection wrote events.
After the start, the position, the detailed events and the totals agreed. The cut continued, and 1,505,824 events stayed accounted for.
The audit found no difference before and after the continuation.

**Limits.** The load is generated, and the accounts are similar, which helps the compression. PostgreSQL 18, the VPS and real play are not measured.
The simulated minutes ran faster than real time. The corrected rules exist only in the prototype.

## History cut in source

Date: 2026-12-24. Local PC, PostgreSQL 16, loopback, 4 processors. `AUTOMATED TESTED` for the listed runs only.
The source has schema v28 and the owner's times of 2 and 30 days. The tests of the size and the restore are in ignored `build/lp19/`.

| Check | Result |
| --- | --- |
| 32 item histories, each with the two rules | Each kept or removed the expected events, and all sums stayed equal |
| Each injected defect of the audit test, before and after a cut | The same differences and growth findings |
| Economy simulation of the five profiles, with an audit and a cut after each 60 writes | 13 to 19 cuts for each profile, no difference, and the balances equal the accounts |
| PostgreSQL ended the cut connection at many points | No event lost or counted twice |
| Two processes cut while one account saved and the audit read | No difference |
| A backup made after 15 cuts, restored in another database | The audit found no difference, and all sums were equal |
| One audit with 1.5 million events in its growth window | 2.0 seconds |
| Complete Go suite, `go vet`, race run of the cut and monitor tests, and 289 portal tests | No failure after the last correction |

**Size.** Two generated hunters never stopped. Each simulated day added 149,904 events and had one cut.
A run of five days with the final source gave the same sizes within 2 MB.

| End of day | Detailed events | Table with indexes | Sums |
| --- | --- | --- | --- |
| 1 | 149,906 | 39 MB | 32 kB |
| 2 | 299,810 | 79 MB | 32 kB |
| 3 | 300,018 | 119 MB | 80 kB |
| 5 | 300,018 | 132 MB | 136 kB |
| 7 | 300,018 | 134 MB | 168 kB |

One cut of a day took about 3 seconds, and half of that time is waiting.

**Saves during the cut.** One account saved every 3 ms on a database without `fsync`.
Alone, the p50 was 3.5 ms and the p99 7.5 ms. During the cut, the p50 was 3.5 ms and the p99 14.2 ms. The longest save took 22.6 ms.

**Search.** The search of one day took 2.5 ms with the new time index, and 69 ms with the query that the BRIN index needed.

**Load.** 300 bots played for three minutes on a database with 1.5 million old events. One run had the cut, and one run kept every event.

| Stable phase | With the cut | Without the cut |
| --- | --- | --- |
| Queue age p95 / p99 / longest | 10 / 100 / 192 ms | 25 / 100 / 319 ms |
| Command time p95 / p99 | 1 / 5 ms | 5 / 5 ms |
| Errors, lost connections and quarantined saves | 0 | 0 |
| Written WAL | 552 MB | 82 MB |

The load ran before the last review corrections. The cut removed 1,499,040 events in 61 seconds, and the game showed no slower queue. The difference between the runs is noise.
These bots only trade, buy, craft and drop items. They wrote 220 events each second, and about 85% of these use the 30-day rule.
One week of this load without a stop is a projection of 35 to 40 GB. Each bot gave an item to another one every 8 seconds, so it is not a model of players.
A cut writes about 310 bytes of WAL for each removed event. The continuous backup also contains these bytes.

**Limits.** The load is generated. PostgreSQL 18, the VPS and real play are not measured.

### Review of the history cut

Two agents reviewed the source without a change of files. Each claim was compared with the source or a test on 2026-12-24.
Each confirmed defect has a correction. The first five have a test that fails with the old code, or that injects the failure.

| Claim | Disposition |
| --- | --- |
| The 30-day rule removes the drop before a second pickup, so the audit misses a duplicate | Confirmed. A pair now goes only when the rule examines the next drop. `TestEconomyCutRules` |
| The two-day rule counts pickups and ignores their order | Confirmed. Two pickups without a drop between them now stay 30 days. `TestEconomyCutRules` |
| The position can pass an event that commits late | Confirmed for a quiet server. The rules now compare the time of each event. `TestEconomyCutWaitsForAnEarlierID` |
| A pause is lost when the database refuses it, or when the audit lock moves to the other channel | Confirmed. `TestEconomyCutStoresThePauseLater`, `TestEconomyCutEndsWithTheAuditLock` |
| A batch with a statement timeout repeats forever | Confirmed. The batch becomes smaller. `TestEconomyCutReducesASlowBatch` |
| A wrong history setting disables the complete audit | Confirmed. The audit continues, and `wrong_setting` reports it |
| The size alert needs a successful cut, and a restart moves the 24 hours | Confirmed. The database keeps the time of the last complete cut |
| The panel can request a very deep page | Confirmed. The limit is now 100,000 rows |
| A growth finding does not pause the cut | True and accepted. The growth report reads new events only, and an event that the audit did not examine stays |
| The disk check does not see the database volume | Refuted for the present VPS, where both use one disk. The operator procedure has the limit |
| The time search can omit events | Refuted. The search adds ten minutes on each side |
| The opening balance of gold stays | True and accepted. It is one row for each account |

**Later rounds on the same day.** Codex with Sol and Astra, and Antigravity with Neon, reviewed the corrected source.

| Claim | Disposition |
| --- | --- |
| A daily cut examines a pickup before the next drop is old, so old pairs never go | Confirmed. `TestEconomyCutRemovesOldPairsDayByDay` |
| A later drop removes the proof of an old double pickup | Confirmed. `TestEconomyCutRules` |
| One event with a time in the future stops the cut, and the server reports success | Confirmed. The position now passes this event, and it stays. `TestEconomyCutKeepsNewEvents` |
| Without an earlier audit, the growth report reads 30 days and can time out in each run | Confirmed. PostgreSQL ignores NULL in `greatest`. `TestEconomyAuditContinuesAfterALongStop` |
| A pause stays in one process when the other one takes the audit | Confirmed. `TestEconomyCutStoresThePauseLater` |
| The waiting process keeps the start of its own process for weeks | Confirmed. `TestEconomyAuditLoop` |
| A failure before the cut reads its state, or a panic, sends no alert | Confirmed. `TestEconomyCutFollowsTheAudit` |
| A failure of the last size query reports a stopped cut | Confirmed. The cut is complete, so the server now ignores this failure |
| `wrong_setting` is lost when the receiver does not answer at the start | Confirmed. It now repeats each day until the correction. No test covers it |
| The audit misses a transaction that was open at the last audit before a long stop | Confirmed. The next audit starts five minutes earlier |
| The 30-day rule removes the end of a merged item that has a later event or an item row | Confirmed. `TestEconomyCutRules` |
| A pending pause waits only one second for a batch of the other process | Confirmed. `TestEconomyCutStoresThePauseLater` |
| A clock that moved back hides a stopped cut | Confirmed. `TestEconomyCutFollowsTheAudit` |
| The monthly sums do not use smaller batches after a timeout | Confirmed. `TestEconomyCutReducesASlowMonth` |
| A cut with an age near zero can remove a new event | Not possible with the accepted settings. The batch now compares the time also |
| `split_in` of a living item never goes | Refuted. It is the first record of a new stack |
| One batch can finish after the audit lock is lost | True and accepted. Its events are old, and the sums stay exact |
| The first cut starts the 24 hours of the stopped alert | True and accepted |
| A full alert queue drops an alert | True and accepted for all alerts. The log keeps it, and the next audit repeats it |

## Backup in Google Drive

On 2026-12-24 the owner selected Google Drive and removed the Amazon S3 configuration, which was never active.
The [procedure](../../DOCS/server/public-launch.md#google-drive-copy) owns the present contract.

| Check | Result |
| --- | --- |
| Upload to a local HTTP double of the Drive API | Passed with lost replies, server errors, an expired address, a cancelled permission and wrong content |
| Recovery to a selected time, with zstd, age and the double | Passed on Windows with PostgreSQL 16.16 in 4.5 s. The test database is small. |
| Retention of dumps, base backups, timelines and a replaced cluster | Passed |
| Activation script with replaced system commands | Passed for the order, a second run and each refusal |
| Real Google account, one synthetic dump of 40 MiB from Windows | Passed on 2026-12-24 in 21 s. It covered an interrupted upload, a continued download, decryption, comparison and removal. |
| Recovery with PostgreSQL 18 on Linux and the double | Passed in the GitHub run of `b2c662be2` on 2026-12-24 |
| Real Google account with WAL and base backups, VPS | Not done |

One agent reviewed this change. Each claim was compared with the source.

| Claim | Disposition |
| --- | --- |
| The WAL status does not prove that Google Drive kept earlier files | Confirmed. The daily run already repairs them, and the monitor now also reports its failure. |
| Two servers can remove copies of each other | Partial. No file inside the window goes. The procedure permits one active server. |
| A wrong clock stops a dump or removes recent bases | True and accepted. The service fails visibly, the newest base stays, and the trash keeps files for 30 days. |
| A dump and its encrypted copy can fill the disk | Confirmed. A dump now needs the reserve plus twice the largest local dump. |
| A damaged local download is kept | Confirmed. `pull` and `fetch` now compare the digest and replace the file. |
| Old S3 files stay on upgraded hosts | Refuted for the present host. It never had them. |

A second agent reviewed the same change. These claims are additional.

| Claim | Disposition |
| --- | --- |
| A base backup cannot start on a full disk, and only its end removed old files | Confirmed. The removal now runs first. |
| A replaced cluster goes one day too early | Confirmed. The rule now uses its last file, not its last base backup. |
| The status stays good after the disk guard drops the newest segment | Confirmed. The shipment now compares `last_archived_wal`. |
| An interrupted removal uploads old files again | Confirmed. The server now removes its files first. |
| An upload stops after some seconds of refusals | Confirmed. It now waits longer after each refusal. |
| A download permits six interruptions in total | Confirmed. New data now resets this limit. |
| A cancelled token or a short network error stops the program | Confirmed and corrected. |
| `connect` creates a second folder when the first is in the trash | Confirmed. It now refuses. |
| The digest question ends after seven seconds | Confirmed. It now uses the same waits as other requests. |
| A backward clock stops the uploads | Confirmed and corrected. |
| `prepare` leaves decrypted data after a failure | Confirmed and corrected. |
| The setup script accepts paths that its units do not use | Confirmed. It now refuses them. |
| The setup script adds a blank line to the settings | Refuted with the same `sed` command |
| Four downloads need a lock to renew the token | Refuted. Google permits more than one valid token. |

A test failed for each of the 19 corrections that a private copy removed.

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

## External review of 2026-12-24

One agent reviewed `0d35e5ab6`, `6422d7945` and the working tree. Each main claim was compared with the source or a test.

| Claim | Disposition |
| --- | --- |
| A Rune Track kill changes a room that another write owns | Refuted. The kill reserves the room until publication. `TestRuneTrackPlayerKillReservesRoom` |
| An unknown logout closes the shared room | Confirmed. BUG-101 |
| The email setup hides a refusal | Confirmed. BUG-103 |
| The latest recovery depends on the local clock | Confirmed. Corrected with BUG-104 |
| A recovery to an idle time fails | Confirmed with PostgreSQL 16. BUG-104 |
| An unconfirmed recovery keeps the sessions | Confirmed. BUG-102 |
| A character name conflict sends a false database alert | Refuted. The insert uses `ON CONFLICT DO NOTHING` and gives no PostgreSQL error. |
| A waiting room death can meet a reused monster ID | Not practical. IDs repeat only after about 64,000 new entities. |
| The recovery routes need no session | Refuted. They need the cookie and CSRF token of an anonymous session. |
| Two counters share one alert and repeat it in the next hour | Confirmed. One alert now adds both counters. |
| Unknown search parameters widen the staff history search | Confirmed. The API now refuses them. |

Open and accepted: a write that fails after eight conflict attempts sends no alert, and one address gets links only for its ten oldest accounts.
The recovery link stays in the address bar until its use.

A second agent then ran the complete game package on the corrected working tree.

| Claim | Disposition |
| --- | --- |
| The instance simulation fails after the BUG-101 correction | Confirmed in the test, not in the server. The earlier check failed 1 of 32 sessions. The new check passed 80 sessions, and one session used the release. |
| (Found during this check) Seed 1 reports a Nightmare entry without an admission | A false report of the simulation. A ticket waited for an earlier write, and the player left during the commit. The server used one ticket and one entry. `TestEconomyNightmareTicketOfClosedSession` |
| The message quota leaves recovery links without a message | True, without effect. The server discards the secrets, so nobody can use these links. The next request deletes expired rows. |
| A shutdown can lose a queued alert | True and accepted. The log keeps the event, and the first audit after a start repeats its findings. A lost counter alert does not repeat. |
| CI has a limit of four minutes | Refuted. The server job has 30 minutes, and `go test` permits ten minutes for each package. |

## First scheduled simulation

The [run of 2026-12-24](https://github.com/felipeletsgo/wyd748/actions/runs/51585098167) used commit `6422d7945` and seeds 1000 to 1299 in both modes.
It made 3,000 sessions. The base and Services profiles passed. Fourteen sessions of the other profiles failed:

| Profile | Failure | Cause |
| --- | --- | --- |
| Evolution, 1 session; Rewards, 11; Instances, 1 | Fewer rare changes than the minimum of each session | Test. The seeds are random, and up to 4% of the checked sessions of a profile fell below the number. |
| Instances, seed 1278 | A Nightmare entry changed without an admission | Test. The player paid one entry and used one ticket, but the ticket had waited for an earlier write. |

- Commit `b2c662be2` already had the correction of the second rule. The new test gives the same message with the old rule.
- Seed 1278 did not repeat locally. The server visited its rooms in the random order of a Go map, so players left them in another order.
  The room tick now uses a fixed order. Without it, the repetition test failed in 5 of 5 runs.
- One session must now reach a quarter of the usual changes. The mean of all sessions must reach the full number.
- With these changes, 20 seeds in both modes passed for each profile on 2026-12-24. They include seeds 1125, 1131, 1278 and 1294.

## Second scheduled simulation

The [run of 2026-12-25](https://github.com/felipeletsgo/wyd748/actions/runs/51783357380) used commit `face0d2f9` and seeds 2000 to 2299 in both modes.
The base, Services and Evolution profiles passed. The other profiles failed. A local repetition in parts of 25 seeds found one failed session in each profile:

| Session | Failure | Cause |
| --- | --- | --- |
| Instances, seed 2114 | A Nightmare entry changed without an admission | Test. A repeated old packet used the new ticket in its slot. The server took one ticket and one entry. The check did not expect a ticket from a repeated packet. |
| Rewards, seed 2262 | One quiz claim passed a recovery instead of two | Test. The number is random: twelve other sessions had 4 to 15. |

- The simulation now records the ticket of a repeated packet. The new test case failed with the same message before the change, and seed 2114 now passes.
- The mean of all sessions must now reach two quiz recoveries. One session can have fewer.
- The repetition stopped at seed 2274. Seeds 2275 to 2299 did not run locally.

## Final audit before the launch

Codex `gpt-6.3-astra` and Gemini `gemini-4-neon-high`, both with high effort, audited commit `89cb9873e` at the same time on 2026-12-25.
Both read the source only. Both gave the verdict NOT READY. A third agent checked each finding in the code.

| Claim | Disposition |
| --- | --- |
| The website refuses new visitors after 128 anonymous sessions | Confirmed. BUG-108 |
| A stranger can use the login quota of another account | Confirmed for players and staff. BUG-109 |
| A login accepts a password that changed during the login | Confirmed. BUG-110. The period is short, at most about five seconds |
| A recovery of the latest state accepts a missing WAL segment | Confirmed. BUG-111 |
| A reused download directory can mix two database clusters | Confirmed. BUG-111 |
| The services can exceed 32 database connections | Confirmed by a count of 31 against 29 usable connections. BUG-112. No failure was observed |
| The review procedure of a payment can give the Donate twice | Confirmed in the document, not in the program. The procedure no longer permits a staff credit |
| A new database volume keeps the earlier payment password | Confirmed. The activation script must run again. The documents now say it |
| The payment instructions name schema 27 | Confirmed and corrected |
| A deletion can remove an item from a trade that commits at the same moment | True for a packet that arrives before the commit and waits in the input queue. A packet in the network has the same effect, and the server cannot distinguish it. The item must have the same index and slot. Accepted |
| A crash can lose a Rune Track item for the ground | True when the bag is full and the crash comes between the commit and the next server step. All items on the ground are lost in a crash. Accepted |
| A second Jackpot request becomes a second bet | Not a defect. The player sent two valid requests, and each one is paid correctly |
| Two channels can hold more than four accounts of one address after a database outage | True after an outage of more than 30 seconds that ends at different times. It gives no item or gold. Accepted |
| A channel start at boot fails when the new database has no tables | True only when old channel containers exist and the host restarts before the first start. Run `start-channels.sh` without `--boot` |
| The site policy blocks the visitor statistics | Refuted. The public response permits the script. Cloudflare adds it |

## Evidence limits

These results are `AUTOMATED TESTED` or `STATICALLY VERIFIED`. No game client or VPS test was run.
Temporary sources and logs are in ignored `build/audit-20261222/` and `build/review-20261222/`.
