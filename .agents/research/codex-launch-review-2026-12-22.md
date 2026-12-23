# Codex review of the launch packages, 2026-12-22

Scope: LP-02, LP-03, LP-17, LP-18, BUG-083 and BUG-084, uncommitted on top of `9f6354bb9`.
Reviewer: Codex CLI 0.178.0, model `gpt-6.2-sol`, high effort, read-only sandbox.
A second agent checked each finding in the source and with injected defects.
The simulation files changed after this review. Check each finding again before you correct it.

## Result

| Package | Result |
| --- | --- |
| LP-02, LP-03 | Not accepted. The simulation has confirmed gaps. |
| BUG-083, LP-17, LP-18 | No confirmed defect. Static review only. |
| BUG-084 | No confirmed defect. One statement needs a correction. |

## Confirmed gaps in the simulation

These are gaps of the test. They do not prove that the server has these defects.

| Gap | Location | Evidence |
| --- | --- | --- |
| A transfer between two players keeps the total, so `observe` accepts it | `economy_ledger_test.go`, `observe` | Injected defect: each trade moved 1,000 extra gold. 1,171 transfers passed |
| A changed refinement or effect keeps the item count | `economy_ledger_test.go`, `countItem` and `observe` | Injected defect: each trade added one refinement level. 4,983 changes passed |
| The unknown-commit profile does not check that each action committed | `economy_simulation_test.go`, `activity` | Static reading |
| A Donate credit with a lost acknowledgement stays unmarked, and no test sends it again | `economy_rewards_test.go`, `SaveDonateAccount` | Static reading |
| The hunt declaration names no player and accepts any gold up to the limit | `economy_rewards_test.go`, `expectLoot` | Static reading |

Both injected defects passed `TestEconomySimulation` with seeds 1 to 4 and both commit modes.

The reviewer reported the changed item only for offline accounts. The injected defect shows that it also occurs online.

The second agent found one more gap. An old `expiry` declaration stays in the list and names no holder.
It can explain the later loss of the same item by a player.

## Rejected or reduced findings

- **Jackpot, reported as P1.** The jackpot starts at 0, returns to 0 after a win, and receives 10% of losing bets.
  It creates no gold. A bettor can wait for a large jackpot and then have a positive expected return.
  The 93.8% return in BUG-084 is a long-term average of all bets, not the return of each bet.
- **Pick up during a trade, reported as P2.** False positive. An occupied destination sends the item to the first free slot. It does not merge.
- **Bet without debit.** The simulation detects a bet that never pays its stake.
  When only losing bets are free, only the activity minimum fails. The ledger does not name the cause.
- **Nightly workflow without the detection tests.** By design. The normal CI job runs the complete suite.

## Known limits

- The hunt enters at `killMobState`, without the attack packets.
- The simulated store does not run SQL transactions.
- `deliver` has a 10 second limit on the real clock.

## Pending checks

- PostgreSQL 18, real clients, and a crash between two server processes.

The raw reports and the injected defects are temporary local files in `build/codex-review-20261222/`.

## Follow-up reviews, same day

Codex reviewed the corrected work in four more reports with the same settings. Another agent checked each finding in the source.
The owner check now closes all gaps in the first table. An injected defect of each type is detected.

| Finding | Verdict |
| --- | --- |
| Two operations record no reason in the history | Confirmed. Corrected. |
| A kill or credit can pay the wrong player in the simulation | Confirmed gap of the test. Corrected. A wrong credit is detected. |
| A changed deadline or a replaced item identity is invisible in the simulation | Confirmed gap of the test. Corrected. Both defects are detected. |
| A craft can change an unrelated item in the simulation | Confirmed gap of the test. Corrected. The defect is detected. |
| A picked money item has no item event | Confirmed. Corrected and tested. |
| A capped quest accepts a smaller gain | False positive. The gain must reach the gold limit exactly. |
| A kill worth 500 can pay 2,000 | False positive. The formula reaches its limit of 2,000. The test now requires this value. |
| WAL is dropped when the disk is almost full | Deliberate. A full disk stops the game. The monitor sends an alert. |
| The portal role can read accounts and change passwords | True only for a compromised portal. Accepted and documented. |
| An older snapshot can lose a newer Rune Track award | False positive. The version check keeps the row dirty, and the room stays open until its save commits. |
| A Rune Track item on the ground is lost in a restart | True for every ground item. This is the existing contract. |
| Two unequal gold changes can name a false counterpart | Not reproduced. It would affect only a label, not a value. |

## Second review: staff search, audit, alerts and room reward

Codex read the uncommitted work of the evening of 2026-12-22. It did not run tests. It reported no finding for the staff search and for the first write of a website account.

| Finding | Result |
| --- | --- |
| The rollback of an audit has no time limit if the network path fails | Confirmed by reading. Corrected with a limit of one second. The network failure was not reproduced. |
| A change of the runner repeats an alert within 24 hours | Confirmed. Accepted and documented. A repeated alert is safer than a lost alert. |
| The room test can record one reward debt twice | Confirmed gap of the test. Corrected. |
| The room test accepts a reward for the wrong member | Confirmed gap of the test. Corrected. A ticket for the wrong member and both runes for the leader now fail. |

## Third review: automation evidence, war rehearsal and reward simulation

Codex read the uncommitted work of 2026-12-23. It did not run tests. It reported no finding for the automation evidence, the war rehearsal and the product economy paths.

| Finding | Result |
| --- | --- |
| The coverage list names a test that never runs the quest experience path | Confirmed. A coverage run of all 99 lines found 28 wrong names. Every line now names a test that reaches its product function. |
| The simulated store accepts the same Donate credit twice in one batch | Confirmed gap of the test. Corrected. The PostgreSQL adapter already refuses it. |

The check also found that no focused test covered the common player teleport. `TestCriticalPlayerTeleportSettlement` now covers commit, rejection and unknown COMMIT.

## Fourth review: schema upgrade, account limit and rejected actions

Codex read the uncommitted work of 2026-12-23 in two runs. It did not run tests. It reported no defect that changes player data.

| Finding | Result |
| --- | --- |
| The procedure named v24 as the result of the upgrade | Confirmed. Corrected to v25. |
| The address of a refused login is in the server log | True and deliberate. The log is private, and the other login lines have the address too. |
| Different database passwords would separate the account limit of each channel | True, but the Compose files give both channels one password. The plan records this condition. |
| An old channel without a heartbeat can stay connected during the upgrade | Confirmed by reading. Corrected. The upgrade now refuses such a connection, and a lock wait stops after 30 seconds. |
| A forgotten upgrade variable gives later starts the limit of 30 minutes | Confirmed. Corrected and tested. |
| Late movement packets can cause the alert for rejected actions | Not reproduced. The existing disconnect limit did not change, and the operator response names an old or damaged client. |

## Fifth review: Donate payments

Codex read the uncommitted payment feature on 2026-12-23. It did not run tests.
It found no defect in the webhook, worker, reversals, debt, upgrade, routes or deployment files.

| Finding | Result |
| --- | --- |
| Two concurrent inserts of the payment role can both pass the credit limit of one order | Confirmed for a leaked credential. The service already locks the order. Corrected: the trigger locks it too, and a test covers the wait. |
| A leaked payment credential can change the terms of an order and give Donate | True. The database cannot verify a payment without the provider. Accepted and documented. The role reaches no item, account or ledger. |

After this review, the service accepted a shared provider key and an optional webhook by owner decision. Codex then read that change:

| Finding | Result |
| --- | --- |
| A new account with the name of a deleted account receives the Donate of its paid order again | Confirmed. Corrected in the credit trigger and tested. |
| A checkout of another project can pay an order | Only with the same random order ID, so not a practical case. Corrected: the mark `application=wyd` is mandatory. |

Eleven inserted defects were run. Ten failed a test at once. The missed one, an event during a check, now has a test that finds it.
