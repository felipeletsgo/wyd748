# Launch execution plan

This plan owns the order, dependencies and acceptance of the remaining launch work.
The owner set the [opening date](#opening-schedule) on 2026-12-25. Start each package when its dependencies pass.
[Current state](current-state.md#launch-readiness) owns the launch gates.
The [bug register](bug-register.md#queue) owns defect status.

Baseline: `main` at `9f6354bb9`, audited on 2026-12-22.
This plan does not authorize a commit, publication, restart, purchase or security change.

## Owner decisions

| Subject | Decision |
| --- | --- |
| Schedule | Open on Thursday, 2027-01-14 at 19:00, Brasília time (22:00 UTC). The [opening gate](#opening-gate) still applies. |
| Capacity | Up to 300 simultaneous players |
| First priority | Stability and item safety |
| Gameplay | Faithful to 7.48, with comfort improvements |
| Opening scope | All systems, including wars, Noatum and Colosseum |
| Payments | Automatic payment on the website with real money, through Stripe. It is the last feature before the release candidate. |
| Access policy | Up to four accounts per IP. No bots. |
| Hosting | Larger VPS with attack protection on the game ports |
| Change policy | Large changes are allowed when a measurement shows the gain |
| Operation | One operator with Claude, Codex and Gemini |

## Audit baseline

| Area | Result on 2026-12-22 | Evidence level |
| --- | --- | --- |
| Trade, personal shop, ground, cargo, split and merge | 80 randomized runs made 102,888 writes without a duplicate UID or added gold. An injected split defect was detected. | `AUTOMATED TESTED` |
| Item use | One level 354 character tried 3,148 catalog items. No use gave a gain without consumption. Only 136 items were consumed. | `AUTOMATED TESTED` |
| NPC shops | No spawned shop offered a buy and resell profit. | `STATICALLY VERIFIED` |
| Load | 300 bots on one local channel used 11% of one core and 241 MB. Ticks stayed within 25 ms. | `AUTOMATED TESTED` |
| Database outage | 37 of 60 accounts stayed locked after PostgreSQL returned. | `AUTOMATED TESTED` |

The audit did not simulate crafting, quests, instance rewards, guild economy or wars.
The bots did not trade, buy or craft. The load result does not measure the VPS or the WAN.

The [audit record](../.agents/research/launch-audit-2026-12-22.md) keeps the durable evidence and its limits.
Temporary test sources are in ignored `build/audit-20261222/`.
They run through a Go overlay. LP-02 must move the useful tests into the source tree.
Recreate them from the LP-02 requirements if that directory is missing.

## Work packages

Priority `P0` blocks a public opening. `P1` blocks it unless the owner accepts the risk.
`P2` starts after launch. Size is relative: S, M or L.

| ID | Result | Priority | Size | Lane | Depends on | Status |
| --- | --- | --- | --- | --- | --- | --- |
| [LP-01](#lp-01--rejected-save-recovery) | A database outage cannot lock accounts or rooms | P0 | M | Core | None | Accepted |
| [LP-02](#lp-02--economy-simulation-in-ci) | Every commit runs the economy simulation | P0 | S | Core | LP-01 | In review |
| [LP-03](#lp-03--simulation-coverage) | Crafting, rewards and guild economy join the simulation | P0 | L | Core | LP-02 | In progress |
| [LP-04](#lp-04--economy-history) | Every item and gold change is traceable | P0 | L | Core | LP-02 | In review |
| [LP-05](#lp-05--reconciliation-and-alerts) | The operator learns about an anomaly before the players | P0 | M | Operations | D4; LP-04 for economy checks | In progress |
| [LP-06](#lp-06--toolchain-and-dependencies) | Builds use patched tools and the production database version | P0 | S | Operations | None | In progress |
| [LP-07](#lp-07--password-change-and-recovery) | Players can change and recover passwords | P0 | M | Web | None for change; email provider (D1) for recovery | In review |
| [LP-08](#lp-08--automatic-payments) | A verified payment credits Donate exactly once | P0 | L | Web | All other P0 packages except LP-14 and LP-15; D2, D5 | In review |
| [LP-09](#lp-09--bot-and-abuse-detection) | Staff see evidence of automation | P1 | M | Core | LP-03 | In progress |
| [LP-10](#lp-10--protected-production-host) | The game ports have attack protection | P0 | M | Operations | D3 | Ready |
| [LP-11](#lp-11--backup-and-restore) | Data survives the loss of the VPS | P0 | M | Operations | None locally; LP-10 for the final host | In progress |
| [LP-12](#lp-12--event-rehearsals) | Wars, Noatum and Colosseum pass with real clients | P0 | L | Client | LP-01 locally; LP-04 and LP-10 for the live sequence | In progress |
| [LP-13](#lp-13--client-acceptance) | The published client passes the launch checklist | P0 | M | Client | None for the first pass; LP-10 for the final pass | Ready |
| [LP-14](#lp-14--release-candidate-drills) | The final build passes load and failure drills | P0 | M | Operations | All other P0 packages except LP-15 | Waiting |
| [LP-15](#lp-15--public-beta-and-opening) | The owner opens the server | P0 | M | Owner | All other P0 packages, D6 | Waiting |
| [LP-16](#lp-16--remove-the-legacy-write-path) | Each economic action has one implementation | P2 | L | Core | LP-15 | Waiting |
| [LP-17](#lp-17--schema-upgrade-path) | A schema change preserves live player data | P0 | M | Core | LP-02 | In review |
| [LP-18](#lp-18--account-limit-across-channels) | The four-account limit covers both channels | P1 | S | Core | LP-02 | In review |
| [LP-19](#lp-19--economy-history-size) | The history stays small and the audit stays exact | P0 | M | Core | LP-17 | In source |

Update the status in this table when a package changes state.
Use only `Ready`, `Waiting`, `In progress`, `In review`, `Accepted` or `Blocked`.
`Ready` means that the first part can start. The dependency column states the condition for later parts.

### Execution waves

1. Run LP-01, LP-06, LP-11, LP-13 and the password change of LP-07 in parallel.
2. Run LP-02 next. Then run LP-17, LP-04, LP-03, LP-18 and the first LP-12 rehearsals.
3. Run LP-05, LP-09, LP-10 and the remaining LP-12 and LP-13 checks when their dependencies pass.
4. Run LP-08 as the last feature.
5. Freeze features. Run LP-14, then LP-15.

Request the D2 confirmation now. A refusal must not appear after the integration is complete.

LP-01, LP-02, LP-03 and LP-04 form the critical path. Assign the strongest available agent to them.
Within the Core lane, run one package at a time.
Two agents may prepare LP-03 and LP-04 together only with separate file lists.

### Opening schedule

The owner decided the date and time on 2026-12-25. The intermediate dates are proposals that work back from it.
The date does not waive a gate. If a gate is open on 2027-01-12, the owner decides between a delay and a recorded exception.

| Date | Result required |
| --- | --- |
| 2026-12-28 | D5 decided. Written request for D2 sent to Stripe. Protection question sent to the new host provider. |
| 2027-01-02 | Beta server updated with the pending corrections, with owner authorization. Backups on, with one restore on another computer. |
| 2027-01-03, Sunday | First live event sequence with real clients on the beta server (LP-12) |
| 2027-01-04 | Feature freeze. Start LP-14 and the LP-15 scripted tests during the public beta. |
| 2027-01-06 | Date check before the public announcement. Decide D7 if the Stripe confirmation is absent. |
| 2027-01-08 | New host bought by the owner. Start its measurement and installation (LP-10). |
| 2027-01-10, Sunday | Complete live event cycle with the release candidate on the beta server |
| 2027-01-11 | New host measured, installed and tested: two channels, website, reboot, backup and client acceptance through its new address |
| 2027-01-12 | Go or no-go decision with the opening gate |
| 2027-01-14 | Stop the beta server. Publish the client patch with the new address. Verify staff accounts and open at 19:00, Brasília time, on the new host. |

The owner decided on 2026-12-25 to use the beta server until the opening. The new host starts with an empty database.
D6 erases the beta data, so no player data moves between the hosts. Never let both hosts accept players.
The live event cycle therefore runs on the beta server. The new host gets its first live Sunday on 2027-01-17, after the opening.
The owner must accept this limit in the go or no-go decision, because LP-12 requests the production host.

Only the Sundays 2026-12-27, 2027-01-03 and 2027-01-10 are available for live event sequences before the opening.
Anyone can register and play during the [public beta](current-state.md#launch-readiness). No invitation is required.
Include the [reset notice](launch-video-plan.md#beta-reset-notice) when inviting players to register or play before the opening.

### Owner input required

| ID | Decision | Needed by |
| --- | --- | --- |
| D1 | Decided on 2026-12-23: optional email at registration, without confirmation, for a recovery link. The sender uses the owner's domain through Resend, as in another project of the owner. Completed on 2026-12-24. | LP-07 recovery |
| D2 | Provider selected on 2026-12-22: Stripe. The account has cards and Pix enabled, but donations use only Pix since 2026-12-25. The owner approved [three packages](protocol/donate-payments.md#configuration) on 2026-12-24. Still required: written confirmation that Stripe accepts this private server and [donations with a reward](protocol/donate-payments.md#purpose), and a review of legal and tax duties. | LP-08 |
| D3 | Provider decided on 2026-12-25. The owner states that it hosts unofficial game servers. Still required by 2027-01-08: the plan size, its cost and the migration approval. The beta server stays in use until the opening. | LP-10 |
| D4 | Decided on 2026-12-23: ntfy on the phone of the owner. | LP-05 |
| D5 | Decide whether purchased items stay tradeable. Trading makes chargeback fraud easier. | LP-08 |
| D6 | Decided on 2026-12-23: erase the complete beta database at the opening. | LP-15 |
| D7 | Optional: move LP-08 out of the opening scope. The present decision keeps automatic payment at opening. | LP-14 |
| D8 | Decided on 2026-12-24: the [history](#lp-19--economy-history-size) keeps ordinary records for two days, and exchanges for 30 days. | LP-19 |

## Parallel work with several agents

All agents use `main` in one working directory. Branches and worktrees are not allowed.
Use these rules to prevent partial commits and lost edits.

1. Give each lane one writing agent. Other agents can read, test and review.
2. Record the package, agent and exact file list before the first edit.
3. Do not edit a file owned by another active package. Ask the owner to resequence it.
4. Reserve shared files for one agent at a time:
   `postgres_schema.sql`, `postgres_schema_contract.go`, `handlers.go`, `world.go`, `ci.yml`, `go.mod`,
   `player-privileges.sql`, `wyd-site.caddy`, `compose.yaml`, the locale files and this plan.
5. Allocate schema versions in merge order. The active server and the source use 28. The next change takes 29.
   Add the upgrade to `postgresSchemaUpgrades` in the same change. A test fails when a version has no upgrade.
6. Run heavy tests from one agent at a time. Set `GOMEMLIMIT` and use `-p 2` on the development PC.
7. Use the lane agent for implementation and a different agent for review.
   LP-01 to LP-04, LP-07, LP-08 and LP-17 require this independent review.
8. Name one integrator. Commit only after the owner asks and every lane stops at a checkpoint.
   The [repository rules](../AGENTS.md#git) require the whole pending tree in each commit.
9. Never give an agent payment, database or VPS secrets in a prompt. The owner enters credentials.

| Lane | Main paths | Suggested agent |
| --- | --- | --- |
| Core | `SOURCE/SERVER/internal/game/`, `internal/store/` | Claude, reviewed by Codex |
| Web | `internal/playerportal/`, `internal/account/`, `internal/webadmin/`, `web/portal/` | Codex, reviewed by Claude |
| Operations | `tools/deployment/`, `.github/workflows/`, operations documents | Gemini, reviewed by Codex |
| Client | `SOURCE/CLIENT/`, live checks with the owner | Codex with the owner |

The agent names are suggestions. The lane boundaries are mandatory.

### Assignment prompt

```text
Read AGENTS.md and DOCS/launch-plan.md. Execute only package LP-XX.
List the files that you will change before the first edit.
Do not edit files owned by another active package.
Reproduce the problem or write the failing test first.
Stop when the package acceptance criteria pass.
Report the changed files, commands, results and unverified items.
Do not commit, publish, restart services or access the VPS.
```

### Review prompt

```text
Review package LP-XX against DOCS/launch-plan.md. Do not edit files.
Try to break it: rejection, unknown COMMIT, retry, disconnect, relogin and concurrency.
Confirm that each new test fails when its protection is removed.
Report defects with file, line, reproduction and player impact.
```

## Package details

### LP-01 — Rejected save recovery

**Status, 2026-12-22.** The correction is `AUTOMATED TESTED` and on the test server since 2026-12-24.
The [bug register](bug-register.md#bug-080-and-bug-081--rejected-saves-without-recovery) records the evidence.
Codex completed the independent review on 2026-12-22. The two confirmed findings are corrected.

**Problem at the baseline.** Two critical writes had no rejection continuation. Both failures were reproduced.

| Defect | Source | Effect of one certified rejection |
| --- | --- | --- |
| [BUG-080](bug-register.md#bug-080-and-bug-081--rejected-saves-without-recovery) | Final disconnect save, `critical_persistence_lifecycle.go:392` | The account stays locked. The unsaved part of the session is lost. |
| [BUG-081](bug-register.md#bug-080-and-bug-081--rejected-saves-without-recovery) | Background instance save, `critical_persistence_instances.go:55` and `:99` | The instance room, or all shared instance state, stays reserved. |

A certified rejection has no unresolved transaction ID. The XID recovery therefore cannot release either reservation.
Only a process restart releases them. The existing XID recovery still handles an unknown COMMIT correctly.

**Work.**

1. Settle a certified rejection without quarantine in both paths.
2. Keep the player snapshot and its fence. Retry with a bounded interval and no maximum attempt count.
3. Never discard the snapshot while PostgreSQL is unavailable. Never load older state while it is pending.
4. Keep instance state dirty after a rejection and submit a fresh snapshot later.
5. Keep an unknown COMMIT in the existing quarantine path.
6. Define shutdown while PostgreSQL is unavailable. Compose stops a channel after 35 seconds.
   Report each account whose final state was not saved.
7. Check the disconnect path in `resumeCriticalDisconnectInstances` while a room save is retried.
8. Update the [recovery contract](server/critical-persistence-plan.md#current-gaps-and-acceptance-criteria) and the bug register.

**Acceptance.**

- A 60-bot database outage leaves zero locked accounts and preserves the last RAM state.
- A rejected room save leaves zero reserved rooms after PostgreSQL returns.
- Tests cover one rejection, repeated rejection, unknown COMMIT, shutdown during retry and immediate relogin.
- Shared instance membership and leases are released once.

### LP-02 — Economy simulation in CI

**Status, 2026-12-22.** The simulation is in source and passes locally.
The short simulation passed in the [GitHub run of `0d35e5ab6`](https://github.com/felipeletsgo/wyd748/actions/runs/51495866208) on 2026-12-24.
The first long scheduled run found no loss or duplicate, but three profiles failed. See the [results](../.agents/research/launch-audit-2026-12-22.md#first-scheduled-simulation).
The complete Go suite, `go vet` and the race checks of this package passed on the combined source with PostgreSQL 16.
It found and led to the correction of [BUG-083](bug-register.md#bug-083--waiting-removal-reaches-a-traded-item).

| Part | Location |
| --- | --- |
| Simulation and checks | `internal/game/economy_simulation_test.go` |
| Expected value of each packet | `internal/game/economy_ledger_test.go` |
| Other profiles | `economy_services_test.go`, `economy_rewards_test.go`, `economy_evolution_test.go` and `economy_instances_test.go` in the same folder |
| Return after an unknown COMMIT | `economy_recovery_test.go` |
| Short runs of each profile on every commit, plus a race run | `.github/workflows/ci.yml` |
| 3,000 runs with new seeds each night | `.github/workflows/economy-simulation.yml` |

Repeat a failure with `WYD_ECONOMY_FIRST_SEED=<seed> WYD_ECONOMY_SEEDS=1 go test -run '^<profile>$' ./internal/game`.
[LP-03](#lp-03--simulation-coverage) lists the profiles and their coverage.
It creates each session directly, so it does not cover the login packets.
The normal profiles use a memory store. `TestEconomyMirrorPostgres` sends the same writes through the real SQL.

- The first ledger accepted a wrong transfer between two players and a changed item. An owner check now explains
  the change of each holder, item, deadline and identity. The [Codex review](../.agents/research/codex-launch-review-2026-12-22.md) records each gap.
- All 14 defects of the last set were detected. Examples are a credit to the wrong account, a changed deadline and a new item identity.

**Work.**

1. Move the conservation simulation into `internal/game` as a normal test with fixed seeds.
2. Drive `World.handle` with valid, invalid, repeated, altered and interleaved packets.
3. Inject certified rejection, unknown COMMIT, disconnect and relogin.
4. Check UID uniqueness, item quantity, total gold and equality between RAM and durable state.
5. Require a minimum number of completed operations. The first audit run passed with zero writes, so activity must be asserted.
6. Add mutation checks that inject one item defect and one gold defect.
7. Run a short seed set on every commit. Run a long random set on a schedule and print each failing seed.
8. Run the simulation and the economy tests with the race detector.

**Acceptance.** CI fails for both injected defects. A failure prints the seed, step and last operations.

### LP-03 — Simulation coverage

**Status, 2026-12-23.** Every packet and every account write has a simulation action or a named focused test. The result is `AUTOMATED TESTED`.

- The ledger calculates the permitted result of each packet from the packet and the catalog.
  An unexplained change of gold, items or Donate stops the run at the event that caused it.
- `TestEconomyCoverageNamesEveryPacket` reads every packet of `world.go`. Each one needs an action or a reason for exclusion.
- `TestEconomyCoverageNamesEveryOperation` reads each write label, quest reward, kill batch and item action. A new path without a test fails.
- The review of the Jackpot machine found and corrected [BUG-084](bug-register.md#bug-084--jackpot-returns-more-than-the-bets).

| Profile | Covered | Runs with new seeds |
| --- | --- | --- |
| `TestEconomySimulation` | Moves, trades, shops, ground, NPC purchase and sale, common consumables, Compositor | 730 |
| `TestEconomyServicesSimulation` | Odin, Ehre, Agatha, Aylin, Tiny, Alchemy and Jackpot | 490 |
| `TestEconomyRewardsSimulation` | Kills, party shares, boss and overflow loot, real quests, NPC exchanges, boxes, refinement powders, Donate purchase, credit and coins, Hell store, firework, paid portal, guild recruitment, staff quiz | 370 |
| `TestEconomyEvolutionSimulation` | Lindy, Kibita, celestial decision and forms, character seals, Sefirot exchange, `clear` command | 410 |
| `TestEconomyInstancesSimulation` | Water room entry, monster kill, scroll reward, member exit, Uxmal room payment, Rune Track claims, Hell Gate and Big Cube experience | 226 |

- The count includes only runs that passed before the owner check. With that check, each profile passed at least 16 new runs.
  Services and Evolution passed 60 more.
  The final code passed at least 8 new runs for each profile and the PostgreSQL mirror.
  On 2026-12-23, the source with BUG-088 to BUG-090 corrected passed 40 more new seeds for each profile, from seed 2026122301.
- An account with an unknown COMMIT can now return. The run then requires the result that PostgreSQL confirmed, exactly once.
- Stored and live totals must be equal for gold and for each item. Accounts in quarantine are the only permitted difference.
- An instance write with an unknown COMMIT keeps its rooms closed until a restart. This is the designed containment.
- Fifty-nine injected defects were detected across the profiles. Without the shared fence of a kill, 7 of 60 seeds failed.
  The nightly seeds therefore matter: a short run can miss this defect.
- A quiz claim that opens again after an unknown COMMIT is now detected. A free quest teleport is detected only by the minimum activity count.
- Rare actions must occur at least once in each mode across all seeds. This check needs three or more seeds.
- Finished sessions kept their memory until the whole test ended. The test now releases each one.
  The measured peak for 40 seeds fell from 1322 MB to 252 MB. A nightly run uses one job and 600 sessions for each profile.
- Limit a local run to a few processors and one process. Do not start several simulation processes on the owner's PC.
- Kills enter at `killMobState`, so the tests do not cover damage. A kill with an unknown COMMIT stays contained until a restart.
- Loot can disappear when the nine cells around the monster hold items. The [ground item contract](server/ground-items.md) defines this refusal.
- A shop pays one unit for a pack of an item that does not stack. The player loses value, but the server creates none.
- Hell Gate and Big Cube pay experience. The instance profile now plays them and checks each reward.
  On 2026-12-23, 40 new seeds from 157 passed in both modes. The simulation found
  [BUG-092](bug-register.md#bug-092--isolated-room-member), [BUG-093](bug-register.md#bug-093--refused-room-move)
  and [BUG-097](bug-register.md#bug-097--expired-room-drop).
  Three injected defects were detected: a second Hell Gate payment, a lost Hell Gate reward and a double Big Cube payment.
  After the last corrections, all five profiles passed 16 seeds in both modes.
- The instance profile also enters a shared arcane Nightmare room, alone and in parties, with disconnects and lost answers.
  Each admission must consume one ticket and one entry of each Celestial. It confirmed [BUG-098](bug-register.md#bug-098--unpaid-nightmare-entry).
  Three injected entry defects failed in 22, 22 and 24 of 24 runs.
  Its monsters pay experience only. The simulation kills them, checks each replacement and permits no loot. It found
  [BUG-099](bug-register.md#bug-099--room-death-during-a-room-write). The final source passed 40 seeds from 901 in both modes.
  The simulation now compares each reserved room with its state at the start of the write, and players return to character selection.
  60 sessions of 4,000 steps from seed 2001 and 60 of 2,000 steps from seed 3001 passed on 2026-12-23.
  Without the BUG-099 corrections, 11 of 20 runs found the room death and 10 of 20 found the return to selection.
  No run found the isolated disconnect. Its focused test covers it.
  A second Codex review of these corrections found no defect.
  The server now visits its rooms in a fixed order. `TestEconomySimulationIsRepeatable` proves that each profile repeats its seed.
- The Uxmal payment has a simulation action. It detected a second payment, a rune for the wrong member and an extra ticket.
- A code review of the other rewards found no item or gold duplication. It found [BUG-086](bug-register.md#bug-086--big-cube-repeats-the-last-answer)
  and [BUG-087](bug-register.md#bug-087--restart-loses-a-deferred-rune-track-award). Both are corrected in source.
- The same review found three restart effects. A check on 2026-12-23 limited each one. None creates an item without a new kill:
  - A Colosseum entry returns only if the process ends before the one write that closes the entry after the combat opens.
    `TestWarRehearsalColosseumEntries` reproduces it. The returned entry opens exactly one later combat.
  - Ordinary monsters appear again at startup. The longest configured interval is 80 minutes (`FZ_DemonLord`). The next one is 18 minutes.
    Kefra keeps its state in the database. The launch configuration disables the four scripted bosses.
  - Loot on the ground is lost, as for every ground item. This includes loot that did not fit in the bag.
  Recommendation: accept them for the opening. The owner decides.
- Party kills, kills with a full bag, Ehre purification, Odin refinement from +11 and the Jeffi exchange are covered.
- The server refuses character transfer and server war letters, so these packets move no value.
- A new character resells for at most 5212 gold. A player can sell its equipment, delete it and repeat.
  One kill gives at most 2000 gold. The cycle time was not measured. The owner decides whether this source needs a limit.
  `TestNewCharacterResaleDoesNotGrow` fails if the content raises this value.
- A coverage run confirmed that the test of each of the 99 focused lines reaches its product function. The first list named 28 wrong tests.
- The owner removed the city tax, its treasury and the Toto ticket on 2026-12-29 ([BUG-129](bug-register.md#bug-129--full-audit-corrections)). The simulation no longer covers them.
- The PostgreSQL store now logs each item that arrives without a UID. The simulation store refuses one.
- `TestProductionContentHasNoGoldLoop` reads the shops and drops of all production generators.
  It rejects Eye Wax and any offer whose use gives more gold than its lowest price. It passed for 384 offers.
- Hell store items resell for less than 1% of their price.
- The review of direct gold additions found the gold limit before each one. No correction was necessary.
  On 2026-12-25 the limit became [four billion](client/inventory-stack-and-cp-contract.md#gold-limit), and checked functions replaced the direct operations.

Add one family at a time. Review each operation in both persistence outcomes.

| Family | Entry points | Expected balance |
| --- | --- | --- |
| Crafting | `onCombine*`, extraction, alchemy and extreme composition | Inputs leave once. Only the configured output appears. |
| NPC purchase and sale | Quoted purchase, quoted sale and Bargain | Gold changes by the authoritative quote. |
| Consumables | `onUseItem` for each class, level and quest state | A gain consumes its source. |
| Quests and exchanges | `onUseNPC`, `quest_rewards.go` and king exchanges | A reward is claimed within its limit. |
| Kills and drops | `kill_rewards.go` and party distribution | One death settles once. |
| Instances | Water, Hell Gate, Rune Track, Uxmal, Cube and Nightmare | Retry, disconnect and restart do not repeat a reward. |
| Gamble | Jackpot | Bet and prize settle together. |
| Guild and wars | Fame, medals and Colosseum credit | A shared balance and its account settle together. |
| Donate | Purchase, credit and Wyden coins | Balance equals the ledger total. |

Also complete these checks:

- Check that packet replay after an outage gives one result.
- Check each packet that names only a slot while a trade or another write is pending. [BUG-083](bug-register.md#bug-083--waiting-removal-reaches-a-traded-item) is one case.

**Acceptance.** Every economic opcode has a simulation action or a recorded reason for exclusion.

### LP-04 — Economy history

**Status, 2026-12-22.** The history is in source with schema version 24 and `AUTOMATED TESTED` on PostgreSQL 16.
It is on the test server since 2026-12-24. A second agent reviewed it, and Codex found one missing pickup event. That event is corrected.

- `TestEconomyMirrorPostgres` compared the history with every simulated account in ten sessions. All sums were equal.
- Each write stores its events in the same transaction. If the history refuses a write, the save is rejected and retried.
- A money item that a player picks up now records its pickup and its destruction.
- Staff can search the history by item, account and time. The capability `staff.economy.read` protects the search.
  Store, API and panel tests pass. The page was checked in a browser with generated answers. No staff file grants the capability.
- A run with 300 bots is [measured](../.agents/research/launch-audit-2026-12-22.md#load-with-the-economy-history).
  A [paired run](../.agents/research/launch-audit-2026-12-22.md#cost-of-the-economy-history) added about 31% to the WAL, and no write was rejected.
  The rows per hour of real play and the retention job are missing.
- An item on the ground exists only in memory. A restart removes it, and the history then shows a drop without a later event.

**Problem.** `item_instances` stores only the current state. Gold has no history.
The server cannot trace, prove or reverse a duplication after the fact.

The staff plan already defines [`game_events`](server/staff-operations.md#implementation-plan-wp8--event-outbox-stage-4-measured) for this purpose.
It is not implemented. Extend that contract; do not create a second event table.
Its present scope covers grants, trades, NPC shops and rare drops. LP-04 needs every economic change.
Update the staff contract before the implementation. `donate_ledger` stays the authority for Donate.

**Design requirements.**

1. Compare each durable account change with its events inside the certified store adapters.
   Reject a test build or raise an alert when a change has no event. A new feature must not bypass the history.
2. Pass the reason and ground-item context from the operation. An account difference cannot supply them.
3. Write events in the same transaction as the account change.
4. Record item UID, index, quantity change, gold change, balance after, account, character, channel, reason and operation ID.
5. Record ownership transfer, creation, destruction, split, merge, ground drop, pickup and ground expiry.
6. Do not record equipment moves, slot moves or an unchanged autosave.
7. Protect rows from the game role. `wyd_game` owns the database, so `REVOKE` alone does not protect its tables.
   Use another owner role, or record that the control prevents accidents only.
8. Keep events after account deletion. `donate_ledger` and `donate_credits` use `ON DELETE CASCADE`.
   No production code deletes accounts now, so this is a latent risk.
9. Define retention. The 365-day rule in the staff plan applies to `staff_audit`, not to economic events.
10. Partition only if the measurement needs it. Create future partitions automatically, add a default partition and alert on its use.
    The schema contract accepts `PARTITION BY` but rejects a `PARTITION OF` statement.
11. Give staff a read-only search by item UID, account and time.

The [W4 decision](server/critical-persistence-plan.md#w4-durable-record-decision-2026-11-01) rejected a table for COMMIT outcomes.
This history has a different purpose. Keep the transaction ID as the outcome record.

**Acceptance.**

- The sum of changes equals the current balance for every simulated account.
- Ground items reconcile after drop, pickup, expiry and restart.
- A paired measurement records write latency, rows per hour and storage growth at 300 players.
- Staff can follow one item from creation to its current owner.

### LP-05 — Reconciliation and alerts

**Status, 2026-12-22.** The economy audit and the alert sender are in source and `AUTOMATED TESTED` on PostgreSQL 16.
They are on the test server since 2026-12-24.

- One process compares history, accounts, item rows and the Donate ledger every six hours. It cannot write.
- Thirteen injected defects were found. Ten simulated sessions gave no difference during 1,063 audits.
- An audit of 5,000 accounts and 6.5 million events took 40 seconds on the development PC. The VPS is not measured.
- The owner selected ntfy on 2026-12-23 (D4). The server sends readable [phone notifications](server/operations.md#phone-notifications-with-ntfy) in EN or PT.
- Alerts use one HTTPS webhook and stay off until the owner creates the topic. Each alert has an [operator response](server/operations.md#economy-audit-and-alerts).
  The [freeze procedure](server/operations.md#freeze-one-account) covers one account.
- A client that sends many invalid actions now causes the alert `rejected_actions`.
- An alert now stays due until its delivery. See [BUG-095](bug-register.md#bug-095--lost-operator-alerts).
- Remaining: a test event at the real destination, and the gold limit.
  An external monitor must cover the host, ports, website and disk.

**Work.**

1. Compare history, balances and item instances on a schedule. Report each difference.
2. Report item creation without a known reason, unusual gold growth and repeated rejected actions.
3. Alert when a channel, website, database, disk, backup or persistence quarantine needs action.
4. Send alerts from outside the game VPS when possible, so a host failure is visible.
5. Record an operator response for each alert.
6. Define a freeze procedure for one account. Do not revoke items automatically.

**Acceptance.** A test event for each alert reaches the selected destination. An injected balance difference is reported.

### LP-06 — Toolchain and dependencies

**Status, 2026-12-22.** CI uses PostgreSQL 18. `security-scan.yml` runs `govulncheck` and the fuzz targets.
Its first [scheduled run](https://github.com/felipeletsgo/wyd748/actions/runs/51579862763) passed on 2026-12-24 with Go 1.27.5.
All five jobs passed in the [GitHub run of `0d35e5ab6`](https://github.com/felipeletsgo/wyd748/actions/runs/51495866208) on 2026-12-24. The next lines record the earlier failure.
GitHub ran the PostgreSQL 18 job for `c71bffa2a` on 2026-12-23, and its server tests failed.
A local run with the environment of that job found one failure: `TestPartialSaveTimestampsAcrossPortalAndStaff`.
The test ignored that the first save always records the starter items. The test is corrected, and the server code did not change.
The later passing run confirmed the correction. A failed test now appears as a public annotation of the job.

**Status, 2026-12-23.** Items 1, 3 and 4 are in source. The [dependency results](../.agents/research/launch-audit-2026-12-22.md#dependency-results) have the checks and the remaining npm findings.

**Work.**

1. Raise `go.mod` from 1.26.11 to 1.27.5. The 7.48.209 release was built with Go 1.27.4, so 1.26 would be a downgrade.
   The four reviewed advisories list 1.27.5 as fixed. The scheduled `govulncheck` run found no reachable finding.
2. Run the full suite, vet, race and load checks before accepting the update.
   CI follows `go.mod`, so CI moves from 1.26 to 1.27 in the same change.
3. Make `Build-VpsRelease.ps1` require the exact version in `go.mod`.
   Go already rejects an older toolchain, but the script accepts any newer one from `PATH`.
4. Update the portal dependencies. `npm audit` reported 13 findings: one critical, six high and six moderate.
   Production serves static files, so most findings affect the build environment.
5. Test with PostgreSQL 18 in CI. CI uses 16 and production uses 18.
6. Add `govulncheck` and the existing fuzz targets to a scheduled job.
   One fuzz run stopped once, but its input passed on replay and two reruns passed. Record any new occurrence.

**Acceptance.** CI passes. `govulncheck` reports no reachable finding. Remaining npm findings have a recorded reason.

### LP-07 — Password change and recovery

**Status, 2026-12-22.** The password change is in source with schema version 25 and `AUTOMATED TESTED` on PostgreSQL 16.
It is on the test server since 2026-12-24. The Codex review found no way to change items or gold and no lost password.

**Status, 2026-12-23.** [Recovery by email](server/website-feature-status.md#password-recovery) is in source with schema version 27.
It is `AUTOMATED TESTED` on PostgreSQL 16. A local browser completed registration, link, new password and sign-in.
That check used a local message file and the test key of Turnstile. No message left through a real provider.
Codex reviewed the recovery on 2026-12-23. Its two P2 findings are corrected.
The [staff link](server/staff-operations.md#password-link-for-a-player) for accounts without an address is in source, `AUTOMATED TESTED` and reviewed by Codex.
It is off until the owner grants its capability.
`enable-email.sh` sets the [email service](server/website-feature-status.md#email-service) and is `AUTOMATED TESTED` with a simulated Docker.
On 2026-12-24 the owner registered an account on the VPS, received the message and set a new password.
The API log shows `outcome=sent` and `outcome=changed`. Recovery by email is accepted. An in-game sign-in with the new password remains.

- Upgrade the schema, apply `player-privileges.sql`, and then start the player API. Compose keeps this order.
- A compromised portal process can read every account and change any password. It cannot change items or gold.
  An optional later change can hide the password hash from the portal role.
- A password change does not disconnect a player who is in the game.

**Constraints found in the source.**

- `wyd_player` has only `SELECT` and `INSERT` on `accounts`. A general `UPDATE` grant would expose items and gold.
- The game loads `passwordHash` at login and writes the complete account payload on each save.
  A website password change during a game session would be overwritten by the old hash.

**Work.**

1. Give the hash one durable authority that game saves cannot overwrite. Test this before adding the page.
2. Expose one narrow database function that validates and changes only the password hash.
   Set its owner, `search_path` and execute permission explicitly. Extend `TestPlayerDatabaseIntegration`.
3. Add an authenticated password change that requires the current password.
4. Revoke the other website sessions after a change. Define the effect on an active game session.
5. Add recovery according to D1. Use single-use, short-lived and hashed tokens.
6. Return the same response for known and unknown accounts. Limit attempts by network and account.
7. Record security events without passwords, tokens or full addresses.
8. Add EN and PT text. Add an audited staff fallback.
9. If email is collected, publish the privacy purpose, retention and deletion procedure.

**Acceptance.**

- A change during a game session survives autosave, logout, channel transfer and restart.
- `wyd_player` cannot change any other account field.
- Tests cover token reuse, expiry, enumeration, rate limit, CSRF and session revocation.

### LP-08 — Automatic payments

**Status, 2026-12-23.** The service, page, reversals and deployment files are in source since schema version 26.
They are `AUTOMATED TESTED` with a simulated provider and PostgreSQL 16. The service is off by default.
The [payment contract](protocol/donate-payments.md) owns the behavior. The [shop contract](protocol/premium-shop.md#state) owns the balance.

| Work | State |
| --- | --- |
| 1 to 8 | Done in source. The default for D5 is a debt that later credits pay first |
| 9 and 10 | Prepared. The owner uses the Stripe account and key of another project, without a second webhook. The owner enters the key and runs the sandbox |
| Acceptance 1 and 2 | Met with the simulated provider |
| Acceptance 3 | Pending |

**Stripe conditions.** Reviewed on 2026-12-22 in the official documentation.

- The [restricted business list](https://stripe.com/legal/restricted-businesses) includes products that infringe the intellectual property of others.
  It also includes in-game currency, except when the seller operates the virtual world.
  Reviewed again on 2026-12-24: it also includes a business that offers a reward in return for a donation.
  Describe the private server and the donations accurately when requesting approval.
- [Pix](https://docs.stripe.com/payments/pix) accepts refunds for 90 days and has a dispute process. Confirm that the account can use it.
- [Webhooks](https://docs.stripe.com/webhooks) can arrive repeated or out of order. Live delivery retries for up to three days.
  Signature verification requires the unchanged request body.

**Constraints found before the implementation.**

- `wyd_player` cannot write `donate_credits`. Use a dedicated role or a narrow function for confirmed payments.
- `donate_credits` accepts only positive amounts. `donate_ledger` accepts only `credit`, `purchase` and `coin_use`.
  Neither table represents a refund or chargeback, and a balance cannot become negative.
- Purchased items are tradeable, and Wyden coins convert Donate into tradeable items.

**Work.**

1. Use Stripe Checkout as the hosted payment page. Never receive or store card data.
2. Add order and provider-event tables. Set the price and Donate amount on the server.
3. Add only the required webhook route to Caddy and Cloudflare.
4. Verify the `Stripe-Signature` header, live or test mode, currency, amount and order state.
   Grant the credit only from a verified paid event, never from the browser return page.
5. Store each provider event once. Insert the credit once with the provider payment ID.
6. Reconcile paid orders with credits on a schedule. A lost webhook must recover.
7. Add explicit refund and chargeback events. Handle partial payment, expired order and late payment.
8. Apply D5. Define the debt or account restriction when the credited balance was already spent.
   Use LP-04 to trace transferred items. Never revoke them automatically.
9. Use a Stripe sandbox until LP-14 passes. Keep test and live keys and webhook secrets separate.
10. Store secrets only in private environment files. Use a key with minimum permissions.
    The owner enters every key. Never put one in Git, a prompt, a log or the browser code.

**Acceptance.**

- Repeated, reordered, forged and delayed events never give a wrong balance.
- The daily total of paid orders equals the web credits after refunds.
- The owner completes one approved live payment and one refund before opening.

### LP-09 — Bot and abuse detection

**Status, 2026-12-22.** The local part is in source in observation mode and `AUTOMATED TESTED`. The acceptance is partly met.

- The server records the play rhythm of each session in fixed memory. It writes nothing to the database.
- Staff with `moderation.activity.read` see a [score with its reasons](server/staff-operations.md#automation-evidence). No score restricts a player.
- Five of 12 load-test bots reached the review level. They walked often. Bots that stood still scored 28 to 30.
- Simulated legitimate play scored 0 to 31. It includes a held attack and ten hours of automatic combat.
- Timing cannot separate a stationary bot from a person who holds the attack.
  The score also cannot find a macro that controls the official client.
- Since 2026-12-23, the relations also list offline accounts with a login from the same address in the last 30 days.
- Item 4 was reviewed on 2026-12-23. More file probes would not find a bot, because the client source and the expected values are public.
  A wrong probe would disconnect a legitimate player. Recommendation: keep the present probe and rely on items 1 to 3 and 5.
- On 2026-12-23, one panel showed ten bots on two real channel processes. Seven that walked often scored 70 to 72, and three scored 30.
  After a forced end of channel 2, the panel kept the players of channel 1 and reported the missing channel.
- The measurement with known testers during the public beta remains pending.

Start in observation mode. Do not ban automatically.

1. Record action intervals, continuous play time, repeated routes and identical input patterns.
2. Relate accounts by network, session and trade history. Respect shared networks.
3. Show staff a score with its reasons.
4. Add automation cases to the client integrity checks. The present manifest probes one mesh file.
5. Keep all movement, speed, range and cooldown decisions on the server.
6. Measure false positives with known testers during the public beta before any restriction.

**Acceptance.** The load-test bot is flagged. Normal sessions of known testers stay below the review threshold.

### LP-10 — Protected production host

The audited VPS has 2 vCPU, 3.8 GB RAM and no swap.
Container limits on that host total about 4.2 GB. Three other projects share it.

1. Select a host with permanent TCP protection for ports 8281 and 8282.
   Cloudflare does not proxy these ports in the present setup.
   Get written answers before purchase: always-on filtering for custom TCP ports, action during a large attack,
   and permission for this private server. Require full root access, KVM and at least 4 vCPU and 8 GB RAM.
   Pay for one month first, and measure step 5 before a longer contract.
   Do not record the candidate or selected provider in this public repository.
2. Prefer a host dedicated to WYD. Keep total container limits below physical memory.
3. Set new CPU, memory and PostgreSQL limits from a measurement on the new host.
4. Recalculate the connection budget. The pools, listeners, staff panel, audit and payments use up to 31 connections.
   The limit is 48, and PostgreSQL reserves three of them. The VPS uses this limit since 2026-12-26.
5. Measure CPU steal, disk latency and player network latency before migration.
   Use the [candidate host measurement](server/public-launch.md#candidate-host-measurement).
6. Publish a mandatory client patch with the new address in `serverlist.bin`.
   The client accepts only a literal IPv4 address there. Raise both client revisions.
7. Update the complete client package on the external download. Test an old and a clean installation.
8. Keep the old channels available until the patch is published. Never let both hosts accept writes.
9. Keep the new origin address out of public documents. The game address itself remains visible to players.
10. Restrict SSH and database access. Do not change firewalls without owner approval.
11. Follow the [Compose deployment](server/public-launch.md#compose-deployment) and test rollback.

**Acceptance.** Both channels and the website pass a host reboot. The provider confirms the active port protection in writing.
An old client reaches the new host through the launcher.

### LP-11 — Backup and restore

**Status, 2026-12-22.** [Point-in-time recovery](server/public-launch.md#point-in-time-recovery) is in source and off by default.
A local restore to a selected time passed on PostgreSQL 16. The WAL archive script passed in a PostgreSQL 18 container.
The complete recovery passed on Linux with PostgreSQL 18 in the GitHub run of 2026-12-24.

**Decision, 2026-12-24.** The owner selected [Google Drive](server/public-launch.md#google-drive-copy) and removed Amazon S3.
The source has the encrypted upload, retention, recovery and one activation script. The local tests use a Drive double.
The Google application is in production since 2026-12-24, and the owner approved the access.
One synthetic copy passed upload, download and recovery with the real account on that date.
The recovery of this version passed with PostgreSQL 18 in the [GitHub run of `b2c662be2`](https://github.com/felipeletsgo/wyd748/actions/runs/51666440960).
The VPS is not proven.
A second recovery now selects the correct history. See [BUG-096](bug-register.md#bug-096--recovery-timeline).
The daily dump has a [Compose restore rehearsal](server/public-launch.md#database-restore-rehearsal). It passed in a real PostgreSQL 18 container on 2026-12-23.

A logical dump cannot replay WAL. Point-in-time recovery needs a physical base backup, so both stay active.

1. The owner [prepares Google Drive](server/public-launch.md#prepare-google-drive) and the recovery key.
2. Done on 2026-12-24: send and open one synthetic copy with the real account.
3. Turn on the backups on the host with the [activation script](server/public-launch.md#database-backup).
4. Record the accepted data loss and recovery time. The design value is about seven minutes.
5. Alert on a late backup, archive failure and disk growth from unarchived WAL. The game server does not check them yet.
   Schedule the [weekly copy on another computer](server/public-launch.md#weekly-copy-on-another-computer).
6. Restore to an isolated database on a schedule. Compare accounts, items, gold and ledgers.
7. Make the archive smaller before its activation. The [review record](../.agents/research/launch-audit-2026-12-22.md#review-of-the-history-plan) has the values.
   - Schema v28 of [LP-19](#lp-19--economy-history-size) removes the unique index of the history. Release it first.
   - Done on 2026-12-24: `backup_pitr.py` compresses with zstd. The WAL of the game server with 80 bots became 48% smaller than with gzip.
   - Measure `checkpoint_timeout=15min` on the host. It made the archive 14% smaller, but a start after a crash takes longer.
   - Do not enable `wal_compression` for this purpose. The compressed archive did not become smaller.

**Acceptance.** An operator restores a selected point in time on another host by following only the document.

### LP-12 — Event rehearsals

**Status, 2026-12-22.** The local automated part is `AUTOMATED TESTED`. No real client has run an event.

- The `war_rehearsal` tests in `SOURCE/SERVER/internal/game/` play all five events with a controlled clock.
- Each case ends one write as committed, rejected, unknown but stored, or unknown and lost. It also repeats with a disconnect.
- The 299 cases, five times each, showed no duplicate and no unexplained loss. The PostgreSQL cases cut a real COMMIT.
- The tests detected nine of ten injected defects. An existing arena test detects the tenth.
- The controlled clock exists only in test files. The schedule keys, for example `castle_war_hour`, remain in the server configuration.
- The `guild_cycle` tests play complete weeks: foundation, recruitment, tower, bids, city wars, Noatum, dissolution and the weekly reset.
  An independent audit checks each stored write for fame, territory, gold, items and medals.
  On 2026-12-23, 1,000 random seasons of four weeks with failed writes, lost connections and restarts had no difference.
  The audit detected 11 of 11 injected defects. Codex reviewed the tests and found the tower medal case of the defect below. The work led to [BUG-089](bug-register.md#bug-089--disconnected-player-scores-in-a-city-war).
- The player challenge has no bet in the source. The tests check that its entry and result change no value.

These losses remain after a crash or an unknown COMMIT. They create no value. The owner decides if they need a correction before the opening:

| Moment | Result |
| --- | --- |
| Tower finish between 21:35 and its save | The guild receives its fame, but the players receive no finish medal |
| City settlement that did not commit | The restart cancels the round. Owners stay and the bids are spent |
| Kill with a full bag | The item for the ground does not appear |
| Unknown guild write | Captures, bids, settlement and medals stop until the channel restarts |

A guild of the castle owner's kingdom cannot earn tower fame. A successful attack reduces the fame of all territory owners of that kingdom.
Such a guild gets fame for bids only from Kefra, a city or the castle. This follows the reference rules.

Two cooperating guilds can alternate tower captures to collect medals. No NPC redeems medals now.

Use a controlled clock or test schedule on loopback for early rehearsals.
Confirm that the production build cannot use that override.

| Event | Required live check |
| --- | --- |
| Tower | Capture, recapture, medals, fame and restart during combat |
| Four cities | Bids, entry, scoring, closing and ownership. Fame wars have no tax |
| Noatum | Preparation, gates, seal, closing and both channels |
| Colosseum | Admission, waves, disconnect, reward and full inventory |
| Player challenge | Entry, bet, result and disconnect |

1. Use at least two guilds and both kingdoms.
2. Repeat each reward step with a rejected save and one process restart.
3. Compare the economy before and after the event.
4. Run one complete Sunday sequence at real time on the production host.
   City battles start at 20:00 and Noatum at 21:00. Noatum alternates channels each week.
5. Verify the second Noatum channel locally, or wait for its next live Sunday.

Install the [BUG-115 correction](bug-register.md#bug-115--noatum-gates) before the Noatum part. It includes the gate strength that the owner selected.

The [war contract](guild-wars.md) owns rules and schedules.

**Acceptance.** Each row has a dated `CLIENT-TESTED` record and no unexplained economy change.

### LP-13 — Client acceptance

1. Update an old installation and a clean installation to the current patch through the launcher.
2. Test registration, login, relogin, save and channel transfer.
3. Test panel shutdown and restart. Test the host reboot in an approved window.
4. Close each pending row in [launch readiness](current-state.md#launch-readiness) and the [bug register](bug-register.md#queue).
   Include the rollback reader, registration quotas from two networks, guild marks, followers during warps and [BUG-038](bug-register.md#queue) on a physical NVIDIA GPU.
5. Test EN and PT at 800×600, 1024×768 and one widescreen resolution.
6. Test one low-end PC and a four-client session.
7. Record crashes with their dump and build identity.
8. Repeat steps 1 to 3 after LP-10 and after each later client patch.

**Acceptance.** Every launch checklist item has a result. No open defect loses items or blocks progress.

### LP-14 — Release candidate drills

Freeze features and record the executable hashes. Repeat a drill after each relevant change.

**Early measurement, 2026-12-22.** One local channel held 300 bots for 6 minutes and 450 bots for 4 minutes.
The p99 queue age was at most 5 ms, and no write failed. The bots did not trade, buy or craft.
The [launch audit](../.agents/research/launch-audit-2026-12-22.md#load-with-the-economy-history) has the values.
Two channels with 300 bots then passed a [failure drill](../.agents/research/launch-audit-2026-12-22.md#failure-drill-with-two-channels).
PostgreSQL stopped for 20 seconds and one channel ended by force. All 300 accounts entered again, and the audit found no difference.
On 2026-12-23, 300 bots traded, sold, bought and crafted on one channel and on two channels.
Refused writes, a database stop, a client network loss and a killed channel caused no difference.
The [commerce load](../.agents/research/launch-audit-2026-12-22.md#commerce-load-and-failures) has the values. It led to the correction of [BUG-088](bug-register.md#bug-088--write-conflicts-between-channels).
A run with 450 bots, 300 with commerce and 150 with combat, also had no difference.
The same failures with simulated [payments and refunds](../.agents/research/launch-audit-2026-12-22.md#payments-during-the-failures) gave no wrong Donate balance.
A [full database disk](../.agents/research/launch-audit-2026-12-22.md#postgresql-18-container-checks) stopped PostgreSQL 18 under load on 2026-12-23.
Eight writes had an unknown result, the recovery resolved all of them, and the audit found no difference.
The 12-hour run and the release candidate remain.

1. Run 300 clients across two channels with movement, combat, trade, shops, crafting and relogin.
2. Reach 450 clients to measure the margin. Run the normal load for at least 12 hours.
3. Stop PostgreSQL, kill one channel, fill the test disk and interrupt the network in an isolated environment.
4. Run the economy reconciliation after every drill.
5. Run the race, fuzz, vulnerability and restore checks on the candidate.

Targets: p99 queue age below 250 ms, no missed tick, no locked account, no unexplained economy difference.
Use the development PC first and set a memory limit. Test the final host only with owner approval.

### LP-15 — Public beta and opening

1. Recruit volunteers for scripted tests within the public beta. Include players who try to break the economy.
2. Offer a private report channel for exploits.
3. Review economy, bot and crash reports each day.
4. Fix only defects. Restart affected acceptance checks after each correction.
5. Apply D6 and verify the staff accounts before opening. Start with an empty database if D6 selects it.
   If payments are on, run `enable-payments.sh` again after the new database starts.
6. Open after every gate below passes. Keep an operator present for the first event cycle.

### LP-16 — Remove the legacy write path

The audit counted 220 checks for critical persistence in 93 game files.
Many select between synchronous and critical implementations. Production uses the critical path.

1. Move the remaining tests to the certified store fixture.
2. Remove one feature family at a time after launch.
3. Run the economy simulation after each family.

Do not start this work during the release freeze.

### LP-17 — Schema upgrade path

**Status, 2026-12-22.** The upgrade path is in source and passes on PostgreSQL 16 and 18.
The [upgrade procedure](server/operations.md#upgrade-an-installed-database) is the owner of the operation steps.

- `postgres_schema_upgrade.go` runs ordered upgrades in the startup transaction and validates the final catalog.
- The operator authorizes the installed version with `WYD_DATABASE_UPGRADE_FROM`. The server refuses the change without it.
- The server refuses the upgrade while a channel still has a recent heartbeat.
- `TestUpgradePostgresSchemaKeepsPlayers` starts from the released version 22 with an account, an item and ledger rows.
  It compares every row, column, constraint and index. It also covers refusal, interruption and two concurrent starts.

**Change, 2026-12-29.** By owner decision, the upgrades from versions 22 to 27 are gone and the opening starts with an empty database.
The mechanism stays for the versions after 28. A trial upgrade in the tests covers it.

Codex reviewed the package on 2026-12-23 and found no defect that changes player data.
A size test on the same day found and corrected [BUG-090](bug-register.md#bug-090--schema-upgrade-time-limit): large upgrades exceeded the startup limit.

The upgrade tests passed on PostgreSQL 18.7 on 2026-12-23. They also passed in the [GitHub run of `0d35e5ab6`](https://github.com/felipeletsgo/wyd748/actions/runs/51495866208). D6 erases the beta database, so the opening needs no rehearsal on a copy of it.
Rehearse the first upgrade after the opening on a restored copy of the production database.

**Problem.** `applyPostgresSchemaTx` started only on an empty database or the exact schema version.
A binary with another version refused to start. No upgrade path preserved existing players.

1. Until opening, each schema change can use a new empty database. The beta reset on 2026-12-22 used this method.
2. Before opening, add ordered and transactional upgrades from the opening version.
3. Take a verified backup before an upgrade. Stop on failure without a partial version.
4. Test in CI: create the previous version, insert fixtures, upgrade, validate the catalog and run the server.
5. Define rollback. An older binary refuses a newer schema.
6. D6 erases the beta data. Keep the tested upgrade from the beta version for a deployment before the opening.

**Acceptance.** CI upgrades populated accounts, items and ledgers without a content difference. An interrupted upgrade restarts safely.

### LP-18 — Account limit across channels

**Status, 2026-12-22.** Corrected in source as [BUG-085](bug-register.md#bug-085--account-limit-applies-to-each-channel). On the test server since 2026-12-24.
Codex reviewed the package on 2026-12-23. It confirmed the limit, the transfer and the release after a stopped process.
The address appears in the private server log, like in the other login lines. The database holds only a keyed hash.
Both channels must use the same database password, because it is the key of that hash. The Compose files do this.
On 2026-12-23, eight load-test accounts from one address logged in to two real channel processes, with PostgreSQL 16.
Exactly four entered each time: at first, after a logout, and after a forced end and restart of channel 1.
Pending: a check with real clients on both channels.

**Problem.** Each channel process held the limit of four accounts per IP in its own memory.
Two channels therefore admitted up to eight accounts from one address. The owner decision is four in total.

1. Enforce the total in PostgreSQL in the transaction that claims the account lease.
   Schema 23 adds the network column to `account_leases`.
2. Use the same IPv4 and IPv6 `/64` key as the current limit. Store a keyed hash, not the address.
3. Keep the transfer between channels possible for a player who already uses four accounts.
4. Release the place with the lease after a crash or timeout.

**Acceptance.** Concurrent logins on both channels admit exactly four accounts. Channel transfer still works at the limit.

### LP-19 — Economy history size

**Status, 2026-12-24.** The test server has it since release `20261224T215043Z`, with schema v28 and two days of detail.
The [retention contract](server/staff-operations.md#economy-history-retention) and the [operator procedure](server/operations.md#history-cut) own the present rules.
The [evidence](../.agents/research/launch-audit-2026-12-22.md#history-cut-in-source) has the results and the limits.
Two agents reviewed the source, and each confirmed defect has a correction and a test.
Two external reviews were checked against the code and a disposable database. The [review record](../.agents/research/launch-audit-2026-12-22.md#review-of-the-history-plan) has each claim and its result.

**Problem.** A hunting player writes about 50 history rows each minute.
A projection for 300 players at one third of that activity gives about 2.4 GB each day. Real play is not measured.
The audit reads the complete history of 50 accounts in one statement, with a 30-second limit.
On the development PC, that limit arrives after about five weeks. A slower host reaches it earlier.
The cut therefore protects the audit as well as the disk.

**Evidence.** The [size study](../.agents/research/launch-audit-2026-12-22.md#size-of-the-economy-history) has the method, the values and the limits.

**Rule.** An item that no longer exists becomes a daily total. An item that exists keeps its first record, its owners and its changes.

| Record | Detail | Afterwards |
| --- | --- | --- |
| Every record | Short time | See the next rows |
| Ended item with one owner and only ordinary reasons, which gave no units to another item | Short time | Daily total |
| Gold from mobs, NPC trade, NPC services and consumables | Short time | Daily total |
| Units that a player consumed: `quantity`, `consumable`, negative `delta` | Short time | Daily total |
| All other gold, and every other ended item | 30 days | Daily total |
| Unit changes of an item that still exists, with its splits and merges | 30 days | Daily total |
| Drop and pickup of an item that still exists, by the same account | 30 days | Daily total |
| First record, change of owner, transformation and attribute change of an item that still exists | While the item exists | 30-day rule after its end |
| Daily total | 90 days | Monthly total |
| Donate and payments | Always | Separate tables; not part of this package |

The short time is one operator setting, with two days as its default and minimum.
Seven days need about 14 GB at 300 players, and two days about 4 GB. Both values are projections.

Ordinary reasons are `kill`, `discard`, `ground`, `consumable`, `shop_sale`, `shop_purchase`, `item_expiry`, `stack` and `registration`.
Every other reason uses the 30-day rule. A new reason is thus safe by default.
An item with `merge_out` or `split_out` also uses the 30-day rule. The other stack then keeps the origin of these units for 30 days.

**Stage 1 — Indexes.** Do this in the same schema version as Stage 2. It gives the largest reduction of the continuous backup.

1. Remove the unique index on `operation_id` and `ordinal`. No query uses it, and it prevents no duplicate.
   The INSERT creates a new random `operation_id`, so a repeated change always has another ID. A test stored the same change twice with this index.
   The real protections are the comparison with the stored state, the single COMMIT and the audit.
   With 4 million events, one saved kill wrote 12.0 KB of WAL with this index and 4.7 KB without it.
2. Replace the BRIN index on `created_at` with a B-tree index. New rows use the space of removed rows, so BRIN loses its order.
   After nine days with cuts, a search of one hour read 86% of the table with BRIN and 2% with a B-tree.
3. Do not shorten the text columns before a new measurement needs it.

**Stage 2 — Totals.**

1. Add `game_event_totals` with schema version 28.
   The key is account, account creation time, UTC day, item index, reason and kind. The values are events, delta, first and last time.
2. Keep the account creation time in the key. Without it, a new account with an old name receives the old balance.
   Use a fixed old time for events of a removed account.
3. Add one position for each rule: the last `id` that the cut examined, and the number of removed events.
4. Let the audit add the totals to the detailed events of the same account creation time.
   Do not add them to the growth checks, which read only events after the previous audit.
5. Test the upgrade from version 27 with LP-17. Give the panel role SELECT on the new table.
6. Update the staff contract in the same change:
   - it now forbids a `DELETE` in this table;
   - it defines `opening` as the result of a cut, which the totals replace;
   - `balance_after` then follows the previous event only where no event was cut;
   - an operation can lose some of its events, so `ordinal` can have gaps.

**Stage 3 — Cut.**

1. Examine events in `id` order, at most 5,000 in one transaction. Read each event once for each rule.
2. Select an item by its last event. When that event ends the item and `item_instances` has no such UID, remove its complete chain.
   The cut does not miss an item that ends later, because its end is a new event with a higher `id`.
   A partial chain can cause a false `ground_lost` event at the next start.
3. Delete the events, add their totals and move the position in one transaction. The sums then stay equal by construction.
4. Run the cut in the process that holds the audit lock, after an audit without a difference. Use a second connection, because the audit connection is read-only.
   Any difference stops the cut, so the evidence stays. An operator continues it.
5. Never pass the start of the previous audit. The game only adds events, so a cut of old events needs no lock against it.
6. Alert when the cut stops for one day, when the free disk space is low, or when the table grows above its expected size.
7. Let autovacuum reuse the space. The file does not become smaller, but it stops growing.

**Stage 4 — Staff panel.** Show the totals of an account in a separate list in **Item and gold history**, in English and Portuguese. Do not mix them with the pages of events.
State the limit of the detail: the exact time of an ordinary ended item is not available after the short time.
The relation view counts trades from detailed events. Most trades older than 30 days are then not in it.

**Acceptance.**

- The audit gives the same result before and after the cut, for a clean database and for each injected defect.
- The simulation of LP-02 and LP-03 runs with the cut after each audit, and all sums stay equal.
- Tests cover a merged and a split stack with a living descendant, an item that ends after it was examined, and an operation that loses only some events.
- Tests cover a removed account with a new account of the same name, and units that a box adds to an existing stack.
- A stop of PostgreSQL or of the process during the cut loses no unit and counts none twice.
- A restore from a backup made after a cut passes the audit.
- A paired load with 300 bots shows no change of the p99 queue age beyond the noise.
- After seven simulated days, the largest table size does not grow.
- An independent agent reviews the deletion rule. Release it before the opening.

**Not adopted.** The [review record](../.agents/research/launch-audit-2026-12-22.md#review-of-the-history-plan) has the values.

- A receipt with a hash for each operation. In hunting, one operation usually has one event, so the receipts would replace the rows that the cut removes.
- The complete family of each split or merge. Exchanges between players can join many stacks into one family without a limit.
- Hourly gold totals at the write. They remove the evidence of the most recent days and save less than 5% of the WAL.
- Short numeric codes, an empty operation ID and daily partitions. Consider them only when a measurement after Stage 1 needs them.
  A copy of 1.5 million events with short codes and without the operation ID used 102 bytes for each event in place of 177.
  The indexes add about 100 bytes to both. The complete saving is thus about 27%, or 1 GB of the projected 4 GB.
  The change touches the writer, the audit, the search and the panel.

**Not part of this package.** The continuous backup contains every database write. [LP-11](#lp-11--backup-and-restore) has the steps that make it smaller.
About half of the saved kills in the gremlin test changed only experience.
A separate proposal can group these saves for a few seconds. A crash could then lose some seconds of experience, but no item or gold.
It needs its own owner decision and a review of the persistence contract.

## Opening gate

Open the server only when all statements are true:

- [ ] All P0 packages other than LP-15 are `Accepted`.
- [ ] No confirmed defect can create, lose or alter items, gold or Donate.
- [ ] Economy history reconciles after the full public beta.
- [ ] A restore from independent storage passed for the candidate database version.
- [ ] Each alert reached the operator.
- [ ] A complete live event cycle passed.
- [ ] Payment, refund and duplicate-event checks passed, or D7 is recorded.
- [ ] The owner accepted the remaining P1 risks in writing.
- [ ] The [launch readiness gates](current-state.md#launch-readiness) have evidence.

Payments are part of the opening. Only a recorded D7 decision can move LP-08 to a later release.
Never waive LP-01 through LP-05, LP-11 or LP-17 to gain time.

## Technology decisions

- Keep Go, PostgreSQL, the World actor and one process per channel.
- Do not add Redis, microservices or another language before launch. Measurements show no need.
- Keep the native Win32 Direct3D 11 client.
- Add a cache or index only after a paired measurement.
