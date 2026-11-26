# VPS load test: 900 clients with CPU profiles

Date: 2026-11-19 UTC

## Test scope

- Isolated game process with two loopback listeners and disposable PostgreSQL.
- 900 synthetic Foema clients, 90 locations with ten clients each, 45 locations per listener.
- 420-second ramp and 1,020-second total run; 593 seconds sampled at 900 active connections and characters.
- The load generator also ran on the VPS. This test did not measure Brazilian WAN latency.
- Candidate server SHA-256: `a82120dfb2a1a46c0b424f183f2fa455194af8685ae5f3766f0fad9b98eedbdd`.
- Load generator SHA-256: `d268d3d61c910c9b35618fbd14420c9d075639c8db390fe80c451343967c2b15`.
- Active production release remained `20261116T150350Z`. Production had zero test connections, and both readiness endpoints returned HTTP 200.

The load report recorded 900 started, connected, and entered clients, with zero client errors or unexpected disconnects. The bots issued 613,091 offensive spells, 32,932 buff requests, 49,407 heals, and 466,522 movement plans. The server reported zero panics. All 90 spawn groups had ten clients and stayed within the configured local radius.

## CPU profiles

Each profile sampled the server for 60 seconds. CPU seconds divided by wall time estimate average cores used by that process during the capture.

| Function or path | First minute at 900 | Stable sample, five minutes later |
| --- | ---: | ---: |
| Total Go CPU | 52.92 s / 0.88 cores | 47.77 s / 0.80 cores |
| `ChannelCluster.run` cumulative | 37.72% | 37.28% |
| `World.processCommandBatch` cumulative | 21.90% | 21.56% |
| `World.tick` cumulative | 14.70% | 14.40% |
| `Session.writeLoop` cumulative | 34.67% | 36.68% |
| `internal/runtime/syscall/linux.Syscall6` flat | 32.62% | 34.77% |
| `criticalPersistence.execute` cumulative | 19.60% | 17.86% |

Cumulative rows include time in descendants, so percentages overlap. The largest separate paths were socket writes, the World actor loop, and persistence workers. The profiles do not show CPU saturation in the game process at 900 clients.

Across the 593-second full-population window, `/proc` recorded an average of 0.85 game-server cores and 0.50 load-generator cores. The sampled server RSS peaked at 364,296 KiB. Minimum host available memory was 2,091,852 KiB. PostgreSQL process CPU was not recorded.

## Command latency

The histograms report fixed bucket upper bounds, not exact quantiles. These deltas cover the full 593-second window:

| Measurement | Total observations | p50 upper bound | p95 upper bound | p99 upper bound |
| --- | ---: | ---: | ---: | ---: |
| Enqueue to handler start | 840,269 | 1 ms | 250 ms | 250 ms |
| Handler execution | 840,270 | 1 ms | 1 ms | 5 ms |
| Channel 1 queue age | 420,718 | 1 ms | 250 ms | 250 ms |
| Channel 2 queue age | 419,551 | 1 ms | 250 ms | 250 ms |

The queue-age histogram recorded 1,926 observations above one second, 0.23% of the total. The first profile window, at the instant the test reached 900, included 1,903 such observations out of 91,520 commands. The later stable profile window had no observations above one second and a p99 queue-age bound of 250 ms. Handler p99 remained at or below 5 ms in both windows.

The sampled command queue depth ranged from 11 to 250. Samples were five seconds apart, so 250 is not a true high-water mark. Tick-loop lag p99 was at most 100 ms; tick-duration p99 was at most 250 ms.

`world_command_budget_exceeded_total` increased by 7,990 during the full-population window. The implementation increments it when a tick preempts a batch and when a batch reaches its deadline. Treat it as a batch-yield signal, not a standalone saturation count.

## Interpretation and limits

The handler work stayed short while a small tail waited longer in the actor queue. That tail was strongest immediately after the load reached 900 and lower in the later profile. The current buckets cannot distinguish queue ages between 100 and 250 ms; finer buckets would make early saturation easier to see.

This run demonstrates that the tested synthetic workload completed at 900 clients. It does not establish the maximum World capacity. The load generator shared the VPS, traffic used loopback, PostgreSQL CPU was not recorded, and no higher population was tested. The raw profiles, reports, samples, and pprof text output are in `build/vps-900-pprof-20261118/`. The evidence archive SHA-256 is `97d38f2de6f0b332ed6c73200580d99d885a09bbc06cdff457beadfdc81c8be6`.

## Instrumentation follow-up (2026-11-20 UTC)

Classification: `MODERNIZACAO_COMPATIVEL`. The new latency series uses the same
World timestamps and folds into the original channel arrays. The load-test
collector groups interval deltas around observed launch, entry and occupancy
events. See [Server operations](../../DOCS/server/operations.md) for the
sampling and maximum-bound contract.

The isolated Windows run used 200 Foema bots, two listeners, 20 groups of ten
and a disposable PostgreSQL schema. All bots entered. There were zero read
failures on the diagnostics endpoint, bot errors, or unexpected disconnects.
The table gives histogram upper bounds in milliseconds.

| Phase | Observed seconds | Queue p50 / p95 / p99 | Handler p50 / p95 / p99 |
| --- | ---: | --- | --- |
| Ramp-up | 38 | 1 / 1 / 5 | 1 / 1 / 5 |
| Peak transition | 2 | 1 / 5 / 10 | 1 / 1 / 5 |
| Stable population | 57 | 1 / 5 / 25 | 1 / 1 / 5 |

Ten matched Windows microbenchmark runs gave median 118.2 ns before and
118.1 ns after for both observations together. Each version used zero
allocations per operation. The ranges overlapped. Logs and the full report
are in `build/world-command-latency-20261120/`. This run validated the
collector at reduced scale. The VPS run above remains the 900-client baseline.

## Persistence, output and admission follow-up (2026-11-20 UTC)

Classification `MODERNIZACAO_COMPATIVEL`. The legacy queue counters counted a
packet once at initial dispatch and again at persistence replay, using its
original enqueue time. The raw 900-client samples show 1,860 observations above
one second in five seconds, with deferred packets falling from 1,824 to 2.
Sampled command queue depth moved from 93 to 94. Individual replay identities
remain unknown. During the ramp, a sample showed 862 queued persistence jobs,
four running workers and a 58.3 s oldest pending age. PostgreSQL pool empty
acquires did not increase in the first minute at 900. These observations
support a persistence backlog. Job classes, transaction lock waits and
PostgreSQL CPU were absent from that capture.

The current queue counters observe each packet's initial dispatch once.
The separate persistence counters measure time held, total time to replay,
worker wait and service, and result wait for its owner. The hold records
the first observed fence and the command class. Autosaves alone permit
gameplay input. A later foreground write can park behind one and hold input
until its own result applies. The PostgreSQL row-lock regression exercises
this sequence and verifies durable ordering.

Both matched loopback trials admitted all 200 Foema bots on the same Windows
host with separate disposable schemas. In order before and after persistence
instrumentation, sampled server CPU was 0.63 and 0.64 cores, handler dispatch
throughput was 354.1 and 354.6/s, peak RSS was 240.8 and 240.4 MiB, allocation
rate was 5.42 and 5.44 MiB/s, and both observed six GCs. No packets were
deferred. The new sample included 3,262 autosaves. Their worker and actor
result p99 bucket bounds were 25 and 5 ms. Replay-backlog overhead remains
unmeasured in that pair.

The immediate grouping prototype used the existing writer and encrypted
each frame before concatenation. Five Windows loopback runs per case gave
these medians for 512-byte frames:

| Frames per burst | Writes before / grouped | Burst time before / grouped | Allocation before / grouped |
| --- | ---: | ---: | ---: |
| 8 | 1.83 / 1.00 | 35.1 / 30.1 µs | 4.10 / 8.19 kB, 8 / 9 allocs |
| 96 | 11.15 / 1.00 | 161.5 / 171.3 µs | 49.26 / 98.35 kB, 96 / 97 allocs |

The prototype used one producer and one burst in flight. Concurrent
reservation of logical packet slots remains untested. The larger
burst took longer despite fewer writes. The product keeps immediate
writer-side drain behavior. The historical 250 µs hold also increased
mixed-traffic p95. Linux socket CPU and WAN latency remain unmeasured here.

The reservation check now reads account characters by index and skips the
duplicate active UID check when that slot already supplied the same UID.
An invalid slot or divergent UID still uses the explicit lookup.
Seven repetitions gave median 446.1 to 155.8 ns for the active slot,
450.9 to 177.6 ns for a divergent UID, and 73.7 to 72.7 ns for an
account fence. An indexed-only control took 176.3 ns for the active slot.
Most of the measured reduction came from avoiding character copies. All
variants used 8 B and one allocation per call.

### Matched admission ramps

The historical one-minute ramp recorded 267 of 600 entries and 101 hash-busy
events. The four-minute ramp recorded 600 of 600 and zero busy events. The
old busy counter combined hash timeouts and session cancellations. The new
metric separates these outcomes from account reads and actor entry stages.

The local one- and four-minute trials used identical binaries and settings,
600 Foema bots and matching 40-second target plateaus. A first trial reached
the fixture's 500-socket limit. The matched pair used a disposable fixture
limit of 700. Both trials admitted all 600 without client errors,
unexpected disconnects, authentication-slot refusals or hash busy events.
The comparison below uses measured client percentiles and server histogram
upper bounds.

| Metric | One minute | Four minutes |
| --- | ---: | ---: |
| Client entry p95 by channel, exact | 145 / 145 ms | 164 / 164 ms |
| Successful wait for a hash slot p99 | 1 ms | 1 ms |
| Hash work p99 | 150 ms | 175 ms |
| Account read and reload p95 | 5 / 5 ms | 5 / 5 ms |
| Character entry preparation through publication p95 | 5 ms | 5 ms |
| Stable command queue wait p99 | 25 ms | 50 ms |
| Stable handler rate | 1,243/s | 1,236/s |
| Stable CPU and peak RSS | 1.00 cores / 285.6 MiB | 0.97 cores / 285.0 MiB |
| Stable allocation rate | 16.13 MiB/s | 17.12 MiB/s |

There were 13 persistence replays across both trials. All began under
an account fence. Six were combat packets and seven were movement
packets. The longest hold was 42.8 ms for combat. The longest total
arrival-to-replay time was 59.3 ms. One-second backlog samples missed
these holds. Both runs kept the existing persistence and admission
limits. The earlier hash saturation remains specific to the historical
environment. The local pair does not establish a benefit for server-side
login pacing.

Raw samples, summaries and benchmark logs are under
`build/perf-followup-20261120/`.

## Local 900-client follow-up with split telemetry (2026-11-20 UTC)

The Windows loopback fixture used two channels, 900 Foema bots, a 120-second
ramp and a 190-second run. All 900 entered. The client reported zero errors
and unexpected disconnects. The sampler reported zero invalid samples and
three unclassified intervals. The values below are histogram upper bounds in
milliseconds. Compare phases within this fixture. The older VPS capture used
a different host, ramp and queue measurement.

| Phase | Observed seconds | Initial queue p50 / p95 / p99 | Handler p99 |
| --- | ---: | ---: | ---: |
| Ramp | 118 | 1 / 25 / 100 | 5 |
| Peak transition | 2 | 5 / 100 / 100 | 5 |
| Stable | 67 | 5 / 50 / 100 | 5 |

The highest measured initial queue age was 132.009 ms. There were no initial
queue or retention observations above one second. The stable handler rate was
about 1,874 dispatches/s. The sampled queue depth peaked at 181. Peak process
RSS was 321.7 MiB.

The split metrics recorded 17 replays. Account fences held four combat
commands and twelve movement commands. One movement command waited behind a
foreground write parked by an autosave. The longest hold was 199.239 ms for
movement and the longest arrival-to-replay time was 221.689 ms. The samples
of instantaneous backlog missed these observations.

Autosaves supplied most of the persistence jobs. In the stable phase their
worker wait p99 bound was 250 ms. Their execution p99 bound was 25 ms and their
result wait p99 bound was 50 ms. Account jobs had a worker wait p99 bound of
244.761 ms and an execution p99 bound of 25 ms. The worker-wait measure
includes parking. There were at most 139 jobs and four running workers in
the periodic samples.

The stable sample averaged 1.85 game-server cores and 0.75 PostgreSQL cores
across observed PostgreSQL processes. It also recorded 1.79 frames per socket
write. The two 20-second Go CPU profiles attributed 35.0% and 34.4% of
inclusive CPU to the writer. PostgreSQL pool empty acquires did not increase
in the stable window. Active wait samples did not include a lock wait.
Per-statement SQL cost and transient waits remain unmeasured.

The measured delay was concentrated in work waiting for a persistence
worker. The run did not reproduce the historical multi-second tail. One
short hold was attributed to a write parked behind an autosave. This sample
does not qualify a scheduling, pool, output batching or admission change.
The full samples and paired phase profiles are under
`build/integration-followup-20261120/local-900/`.
