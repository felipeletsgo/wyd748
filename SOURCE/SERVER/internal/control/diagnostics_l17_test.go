package control

import (
	"encoding/json"
	"expvar"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestL17ReadPoolUsesSingleTypedSnapshotAndRuntimeAtStripsMonotonic(t *testing.T) {
	var calls atomic.Int32
	want := PoolReading{
		Acquired:          2,
		Idle:              1,
		Constructing:      1,
		Total:             4,
		Max:               8,
		Acquires:          50,
		AcquireMicros:     25_000,
		EmptyAcquires:     3,
		EmptyWaitMicros:   1_200,
		Canceled:          1,
		NewConns:          4,
		LifetimeDestroyed: 2,
	}
	got := readPoolVar(expvar.Func(func() any {
		calls.Add(1)
		return want
	}))
	if calls.Load() != 1 {
		t.Fatalf("typed snapshot called %d times, want 1", calls.Load())
	}
	if got != want {
		t.Fatalf("pool reading = %+v, want %+v", got, want)
	}
	if got.Acquired+got.Idle > got.Total || got.Total > got.Max {
		t.Fatalf("pool invariants violated: %+v", got)
	}
	if at := ReadRuntime().At.String(); strings.Contains(at, "m=") {
		t.Fatalf("ReadRuntime().At retained monotonic reading: %s", at)
	}
}

func TestL17PoolAcquireMeanWeightedAggregationAndJSONShape(t *testing.T) {
	base := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	interval := func(offset time.Duration, acquires, acquireMicros int64) MetricsPoint {
		prev := RuntimeReading{At: base.Add(offset), Pool: PoolReading{Acquires: 100, AcquireMicros: 10_000}}
		curr := RuntimeReading{
			At:   base.Add(offset + 10*time.Second),
			Pool: PoolReading{Acquires: 100 + acquires, AcquireMicros: 10_000 + acquireMicros},
		}
		tr, pool, crit, ch := IntervalDiagnostics(prev, curr)
		p := MetricsPoint{At: curr.At, Samples: 1, SpanSeconds: 10, Transport: tr, Pool: pool, Critical: crit, Channels: ch}
		p.SetCommandInterval(0, 10*time.Second)
		return p
	}

	// Case 1: 1000 acquires @ 100 us + 1 acquire @ 100,000 us => 200,000 / 1001 = 199 us.
	case1 := []MetricsPoint{interval(0, 1000, 100_000), interval(10*time.Second, 1, 100_000)}
	if case1[0].Pool.AcquireMeanMicros != 100 || case1[1].Pool.AcquireMeanMicros != 100_000 {
		t.Fatalf("unexpected raw means for case 1: %d, %d", case1[0].Pool.AcquireMeanMicros, case1[1].Pool.AcquireMeanMicros)
	}
	if _, pool, _, _ := MergeDiagnostics(case1); pool.AcquireMeanMicros != 199 {
		t.Fatalf("case 1 merged acquireMeanMicros = %d, want 199", pool.AcquireMeanMicros)
	}

	// Case 2: 1 acquire @ 0 us + 1 acquire @ 200 us => 200 / 2 = 100 us.
	case2 := []MetricsPoint{interval(0, 1, 0), interval(10*time.Second, 1, 200)}
	if case2[0].Pool.AcquireMeanMicros != 0 || case2[1].Pool.AcquireMeanMicros != 200 {
		t.Fatalf("unexpected raw means for case 2: %d, %d", case2[0].Pool.AcquireMeanMicros, case2[1].Pool.AcquireMeanMicros)
	}
	if _, pool, _, _ := MergeDiagnostics(case2); pool.AcquireMeanMicros != 100 {
		t.Fatalf("case 2 merged acquireMeanMicros = %d, want 100", pool.AcquireMeanMicros)
	}

	// Case 3: 1 acquire @ 0 us + 999 acquires @ 100,000 us => 99,900,000 / 1000 = 99,900 us.
	case3 := []MetricsPoint{interval(0, 1, 0), interval(10*time.Second, 999, 99_900_000)}
	if _, pool, _, _ := MergeDiagnostics(case3); pool.AcquireMeanMicros != 99_900 {
		t.Fatalf("case 3 merged acquireMeanMicros = %d, want 99900", pool.AcquireMeanMicros)
	}

	// No-acquisition intervals stay zero alone and do not dilute real acquisitions.
	none := []MetricsPoint{interval(0, 0, 0), interval(10*time.Second, 0, 0)}
	if _, pool, _, _ := MergeDiagnostics(none); pool.AcquireMeanMicros != 0 {
		t.Fatalf("no-acquisition merged acquireMeanMicros = %d, want 0", pool.AcquireMeanMicros)
	}
	withIdle := []MetricsPoint{interval(0, 0, 0), interval(10*time.Second, 10, 5_000)}
	if _, pool, _, _ := MergeDiagnostics(withIdle); pool.AcquireMeanMicros != 500 {
		t.Fatalf("idle+active merged acquireMeanMicros = %d, want 500", pool.AcquireMeanMicros)
	}

	// Internal fields must stay hidden from the API JSON representation.
	rawJSON, err := json.Marshal(case1[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"acquires", "acquireMicros", "hasAcquireRaw", "outputPackets", "outputBytes", "elapsed", "hasRateRaw", "hasCommandRaw"} {
		if strings.Contains(string(rawJSON), `"`+hidden+`"`) {
			t.Fatalf("internal field %q leaked into JSON: %s", hidden, rawJSON)
		}
	}
}

func TestL17WeightedRatesIrregularAndEqualDurations(t *testing.T) {
	base := time.Date(2026, 12, 16, 11, 0, 0, 0, time.UTC)
	makePoint := func(dur time.Duration, cmds, pkts, bytes int64) MetricsPoint {
		prev := RuntimeReading{At: base}
		curr := RuntimeReading{
			At:            base.Add(dur),
			CommandsTotal: cmds,
			Transport:     TransportReading{OutputPackets: pkts, OutputBytes: bytes},
		}
		tr, pool, crit, ch := IntervalDiagnostics(prev, curr)
		p := MetricsPoint{
			At:                curr.At,
			Samples:           1,
			SpanSeconds:       max(int(math.Round(dur.Seconds())), 1),
			CommandsPerSecond: float64(cmds) / dur.Seconds(),
			Transport:         tr,
			Pool:              pool,
			Critical:          crit,
			Channels:          ch,
		}
		p.SetCommandInterval(cmds, dur)
		return p
	}

	workloads := []struct {
		name   string
		points []MetricsPoint
	}{
		{
			name: "1s plus 99s irregular workload",
			points: []MetricsPoint{
				makePoint(time.Second, 100, 200, 51_200),
				makePoint(99*time.Second, 4_950, 9_900, 2_534_400),
			},
		},
		{
			name: "100ms plus 9900ms sub-second irregular workload",
			points: []MetricsPoint{
				makePoint(100*time.Millisecond, 10, 20, 5_120),
				makePoint(9900*time.Millisecond, 495, 990, 253_440),
			},
		},
	}

	for _, tc := range workloads {
		t.Run(tc.name, func(t *testing.T) {
			var merged MetricsPoint
			merged.MergeCommands(tc.points)
			tr, _, _, _ := MergeDiagnostics(tc.points)
			if math.Abs(merged.CommandsPerSecond-50.5) > 1e-9 {
				t.Fatalf("commandsPerSecond = %.6f, want 50.5", merged.CommandsPerSecond)
			}
			if math.Abs(tr.OutputPacketsPerSecond-101) > 1e-9 {
				t.Fatalf("outputPacketsPerSecond = %.6f, want 101", tr.OutputPacketsPerSecond)
			}
			if math.Abs(tr.OutputBytesPerSecond-25856) > 1e-9 {
				t.Fatalf("outputBytesPerSecond = %.6f, want 25856", tr.OutputBytesPerSecond)
			}
		})
	}

	// Equal-duration intervals preserve the exact arithmetic mean.
	equal := []MetricsPoint{
		makePoint(10*time.Second, 200, 400, 102_400),
		makePoint(10*time.Second, 600, 1_200, 307_200),
	}
	var mergedEqual MetricsPoint
	mergedEqual.MergeCommands(equal)
	trEqual, _, _, _ := MergeDiagnostics(equal)
	if mergedEqual.CommandsPerSecond != 40 || trEqual.OutputPacketsPerSecond != 80 || trEqual.OutputBytesPerSecond != 20_480 {
		t.Fatalf("equal duration rates = (%.2f, %.2f, %.2f), want (40, 80, 20480)",
			mergedEqual.CommandsPerSecond, trEqual.OutputPacketsPerSecond, trEqual.OutputBytesPerSecond)
	}

	// Legacy precomputed points without raw deltas still merge cleanly.
	legacy := []MetricsPoint{
		{SpanSeconds: 10, CommandsPerSecond: 10, Transport: TransportPoint{OutputPacketsPerSecond: 20, OutputBytesPerSecond: 200}},
		{SpanSeconds: 10, CommandsPerSecond: 30, Transport: TransportPoint{OutputPacketsPerSecond: 60, OutputBytesPerSecond: 600}},
	}
	var mergedLegacy MetricsPoint
	mergedLegacy.MergeCommands(legacy)
	trLegacy, _, _, _ := MergeDiagnostics(legacy)
	if mergedLegacy.CommandsPerSecond != 20 || trLegacy.OutputPacketsPerSecond != 40 || trLegacy.OutputBytesPerSecond != 400 {
		t.Fatalf("legacy rates = (%.2f, %.2f, %.2f), want (20, 40, 400)",
			mergedLegacy.CommandsPerSecond, trLegacy.OutputPacketsPerSecond, trLegacy.OutputBytesPerSecond)
	}
}
