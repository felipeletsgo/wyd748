package webadmin

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
)

func TestL17SamplerPoolAcquireMeanAcrossRawAndDownsampledWindows(t *testing.T) {
	s := newMetricsSampler()
	at := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	var reading control.RuntimeReading
	reading.At = at
	s.observe(reading)

	push := func(acquires, acquireMicros int64) {
		reading.At = reading.At.Add(metricsInterval)
		reading.Pool.Acquires += acquires
		reading.Pool.AcquireMicros += acquireMicros
		s.observe(reading)
	}

	// Fill 2*metricsMaxPoints intervals so windowWithAggregation uses groupSize == 2.
	// First 4 pairs cover cases 1..3 and a no-acquisition pair.
	push(1000, 100_000) // pair 0: case 1 -> 200,000 / 1001 = 199 us
	push(1, 100_000)
	push(1, 0) // pair 1: case 2 -> 200 / 2 = 100 us
	push(1, 200)
	push(1, 0) // pair 2: case 3 -> 99,900,000 / 1000 = 99,900 us
	push(999, 99_900_000)
	push(0, 0) // pair 3: no acquisitions -> 0 us
	push(0, 0)

	remaining := 2*metricsMaxPoints - 8
	for i := range remaining {
		if i%2 == 0 {
			push(0, 0)
		} else {
			push(10, 5_000)
		}
	}

	points, agg := s.windowWithAggregation(at)
	if agg == nil || !agg.Downsampled || agg.GroupSize != 2 || len(points) != metricsMaxPoints {
		t.Fatalf("unexpected aggregation: agg=%+v len=%d", agg, len(points))
	}
	if points[0].Pool.AcquireMeanMicros != 199 {
		t.Fatalf("case 1 group acquireMeanMicros = %d, want 199", points[0].Pool.AcquireMeanMicros)
	}
	if points[1].Pool.AcquireMeanMicros != 100 {
		t.Fatalf("case 2 group acquireMeanMicros = %d, want 100", points[1].Pool.AcquireMeanMicros)
	}
	if points[2].Pool.AcquireMeanMicros != 99_900 {
		t.Fatalf("case 3 group acquireMeanMicros = %d, want 99900", points[2].Pool.AcquireMeanMicros)
	}
	if points[3].Pool.AcquireMeanMicros != 0 {
		t.Fatalf("no-acquisition group acquireMeanMicros = %d, want 0", points[3].Pool.AcquireMeanMicros)
	}
	if points[4].Pool.AcquireMeanMicros != 500 {
		t.Fatalf("idle+active group acquireMeanMicros = %d, want 500", points[4].Pool.AcquireMeanMicros)
	}

	// Raw window preserves per-interval means and zero for no-acquisition intervals.
	raw, rawAgg := s.windowWithAggregation(reading.At.Add(-4 * metricsInterval))
	if rawAgg == nil || rawAgg.Downsampled || len(raw) != 4 {
		t.Fatalf("unexpected raw window: agg=%+v len=%d", rawAgg, len(raw))
	}
	if raw[0].Pool.AcquireMeanMicros != 0 || raw[1].Pool.AcquireMeanMicros != 500 ||
		raw[2].Pool.AcquireMeanMicros != 0 || raw[3].Pool.AcquireMeanMicros != 500 {
		t.Fatalf("raw window acquire means = %d,%d,%d,%d, want 0,500,0,500",
			raw[0].Pool.AcquireMeanMicros, raw[1].Pool.AcquireMeanMicros,
			raw[2].Pool.AcquireMeanMicros, raw[3].Pool.AcquireMeanMicros)
	}

	// API JSON shape must hide internal fields.
	encoded, err := json.Marshal(control.MetricsHistory{Version: 1, Window: "24h", Points: points[:2], Aggregation: agg})
	if err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"acquires", "acquireMicros", "hasAcquireRaw", "outputPackets", "outputBytes", "elapsed", "hasRateRaw", "hasCommandRaw"} {
		if strings.Contains(string(encoded), `"`+hidden+`"`) {
			t.Fatalf("internal field %q leaked in MetricsHistory JSON", hidden)
		}
	}
}

func TestL17SamplerWeightedRatesIrregularWorkloads(t *testing.T) {
	s := newMetricsSampler()
	at := time.Date(2026, 12, 16, 1, 0, 0, 0, time.UTC)
	var reading control.RuntimeReading
	reading.At = at
	s.observe(reading)

	push := func(dur time.Duration, cmds, pkts, bytes int64) {
		reading.At = reading.At.Add(dur)
		reading.CommandsTotal += cmds
		reading.Transport.OutputPackets += pkts
		reading.Transport.OutputBytes += bytes
		s.observe(reading)
	}

	// Pair 0: irregular workload 1 (1s + 99s = 100s).
	push(time.Second, 100, 200, 51_200)
	push(99*time.Second, 4_950, 9_900, 2_534_400)

	// Pair 1: irregular workload 2 (100ms + 9900ms = 10s).
	push(100*time.Millisecond, 10, 20, 5_120)
	push(9900*time.Millisecond, 495, 990, 253_440)

	// Pair 2: equal-duration control pair (10s + 10s = 20s).
	push(10*time.Second, 200, 400, 102_400)
	push(10*time.Second, 600, 1_200, 307_200)

	for range 2*metricsMaxPoints - 6 {
		push(10*time.Second, 100, 200, 51_200)
	}

	points, agg := s.windowWithAggregation(at)
	if agg == nil || !agg.Downsampled || agg.GroupSize != 2 {
		t.Fatalf("expected groupSize=2 downsampling, got %+v", agg)
	}

	for idx, label := range []string{"irregular 1s+99s", "irregular 100ms+9900ms"} {
		got := points[idx]
		if math.Abs(got.CommandsPerSecond-50.5) > 1e-9 ||
			math.Abs(got.Transport.OutputPacketsPerSecond-101) > 1e-9 ||
			math.Abs(got.Transport.OutputBytesPerSecond-25_856) > 1e-9 {
			t.Fatalf("%s: got (cmd=%.6f, pkt=%.6f, bytes=%.6f), want (50.5, 101, 25856)",
				label, got.CommandsPerSecond, got.Transport.OutputPacketsPerSecond, got.Transport.OutputBytesPerSecond)
		}
	}

	eq := points[2]
	if eq.CommandsPerSecond != 40 || eq.Transport.OutputPacketsPerSecond != 80 || eq.Transport.OutputBytesPerSecond != 20_480 {
		t.Fatalf("equal duration pair = (%.2f, %.2f, %.2f), want (40, 80, 20480)",
			eq.CommandsPerSecond, eq.Transport.OutputPacketsPerSecond, eq.Transport.OutputBytesPerSecond)
	}
}

func TestL17SamplerBaselineIgnoresDuplicatesAndBothClockRollbacks(t *testing.T) {
	s := newMetricsSampler()
	t0 := time.Date(2026, 12, 16, 2, 0, 0, 0, time.UTC)

	observeAt := func(at time.Time, total int64) {
		s.observe(control.RuntimeReading{
			At:             at,
			CommandsTotal:  total,
			BudgetExceeded: total,
			Transport: control.TransportReading{
				OutputPackets: total * 10,
				OutputBytes:   total * 100,
			},
		})
	}

	// Prime at t0, accept t1 (+2 events), then feed a duplicate timestamp and
	// both clock rollbacks (initial backward step and partial forward step still <= t1),
	// followed by recovery at t1+10s with all 10 cumulative events.
	t1 := t0.Add(10 * time.Second)
	observeAt(t0, 0)
	observeAt(t1, 2)
	observeAt(t1, 4)                     // duplicate timestamp
	observeAt(t1.Add(-5*time.Second), 6) // clock rollback #1
	observeAt(t1.Add(-2*time.Second), 8) // clock rollback #2 (after rollback #1, still <= t1)
	tRecovery := t1.Add(10 * time.Second)
	observeAt(tRecovery, 10) // full recovery interval: tRecovery - t1 = 10s

	points := s.window(t0.Add(-time.Minute))
	if len(points) != 2 {
		t.Fatalf("got %d points, want 2: %+v", len(points), points)
	}
	if !points[0].At.Equal(t1) || !points[1].At.Equal(tRecovery) || !points[1].At.After(points[0].At) {
		t.Fatalf("points out of strictly increasing order: %s, %s", points[0].At, points[1].At)
	}
	totalEvents := points[0].BudgetExceeded + points[1].BudgetExceeded
	if totalEvents != 10 {
		t.Fatalf("preserved events = %d (%d + %d), want 10", totalEvents, points[0].BudgetExceeded, points[1].BudgetExceeded)
	}
	if points[0].BudgetExceeded != 2 || points[1].BudgetExceeded != 8 {
		t.Fatalf("per-interval events = (%d, %d), want (2, 8)", points[0].BudgetExceeded, points[1].BudgetExceeded)
	}
	if math.Abs(points[1].CommandsPerSecond-0.8) > 1e-9 ||
		math.Abs(points[1].Transport.OutputPacketsPerSecond-8) > 1e-9 ||
		math.Abs(points[1].Transport.OutputBytesPerSecond-80) > 1e-9 {
		t.Fatalf("recovery interval rates = (cmd=%.4f, pkt=%.4f, bytes=%.4f), want (0.8, 8, 80)",
			points[1].CommandsPerSecond, points[1].Transport.OutputPacketsPerSecond, points[1].Transport.OutputBytesPerSecond)
	}
}

func TestL17ReviewFullRingWeightedPoolMeansAndOperators(t *testing.T) {
	s := newMetricsSampler()
	t0 := time.Date(2026, 12, 16, 4, 0, 0, 0, time.UTC)
	reading := control.RuntimeReading{At: t0}
	s.observe(reading)

	push := func(acquires, acquireMicros, emptyAcquires, emptyWaitMicros, canceled, acquired int64) {
		reading.At = reading.At.Add(metricsInterval)
		reading.Pool.Acquires += acquires
		reading.Pool.AcquireMicros += acquireMicros
		reading.Pool.EmptyAcquires += emptyAcquires
		reading.Pool.EmptyWaitMicros += emptyWaitMicros
		reading.Pool.Canceled += canceled
		reading.Pool.Acquired = acquired
		s.observe(reading)
	}

	// Push 17 warmup intervals that must be evicted once the full 24h ring wraps.
	const warmupEvicted = 17
	for range warmupEvicted {
		push(50, 500_000, 1, 100, 1, 9)
	}

	// Fill the full 24h ring (8640 raw 10s intervals). Place both exact weighted
	// examples inside the aligned final 48 slots (k = 8592..8639), padded with
	// idle intervals in both 6h (group=6) and 24h (group=24) windows:
	//   - k=8592..8615 (6h group 352 + idle groups 353..355; 24h group 358):
	//       1 @ 100,000 us + 999 @ 100 us = 199,900 / 1,000 = 199 us
	//   - k=8616..8639 (6h group 356 + idle groups 357..359; 24h group 359):
	//       999 @ 100,000 us + 1 @ 100 us = 99,900,100 / 1,000 = 99,900 us
	for k := range metricsCapacity {
		switch k {
		case 8593:
			push(1, 100_000, 2, 300, 1, 4)
		case 8595:
			push(999, 99_900, 5, 700, 3, 7)
		case 8617:
			push(999, 99_900_000, 4, 900, 2, 6)
		case 8620:
			push(1, 100, 1, 100, 0, 3)
		default:
			push(0, 0, 0, 0, 0, 0)
		}
	}

	if s.count != metricsCapacity || s.next != warmupEvicted {
		t.Fatalf("unexpected wrapped ring state: count=%d next=%d, want count=%d next=%d",
			s.count, s.next, metricsCapacity, warmupEvicted)
	}
	now := reading.At

	// Verify raw 15m window preserves per-interval means and raw operators.
	rawPts, rawAgg := s.windowWithAggregation(now.Add(-metricsWindows["15m"]))
	if rawAgg == nil || rawAgg.Downsampled || rawAgg.RawSamples != 90 || rawAgg.GroupSize != 1 || len(rawPts) != 90 {
		t.Fatalf("unexpected raw 15m window: agg=%+v len=%d", rawAgg, len(rawPts))
	}
	if len(rawAgg.SeriesOperators) != len(mergedSeriesOperators) {
		t.Fatalf("raw seriesOperators count = %d, want %d", len(rawAgg.SeriesOperators), len(mergedSeriesOperators))
	}
	for series := range mergedSeriesOperators {
		if rawAgg.SeriesOperators[series] != "raw" {
			t.Fatalf("raw seriesOperators[%q] = %q, want %q", series, rawAgg.SeriesOperators[series], "raw")
		}
	}
	if rawPts[42].Pool.AcquireMeanMicros != 0 || rawPts[43].Pool.AcquireMeanMicros != 100_000 ||
		rawPts[44].Pool.AcquireMeanMicros != 0 || rawPts[45].Pool.AcquireMeanMicros != 100 ||
		rawPts[67].Pool.AcquireMeanMicros != 100_000 || rawPts[70].Pool.AcquireMeanMicros != 100 {
		t.Fatalf("unexpected raw pool means in 15m window: [42]=%d [43]=%d [44]=%d [45]=%d [67]=%d [70]=%d",
			rawPts[42].Pool.AcquireMeanMicros, rawPts[43].Pool.AcquireMeanMicros,
			rawPts[44].Pool.AcquireMeanMicros, rawPts[45].Pool.AcquireMeanMicros,
			rawPts[67].Pool.AcquireMeanMicros, rawPts[70].Pool.AcquireMeanMicros)
	}

	h, _, _, _ := newTestHandler(t)
	h.now = func() time.Time { return now }
	h.sampler = s
	cookie, _, _ := loginTest(t, h)

	for _, tc := range []struct {
		window    string
		wantRaw   int
		wantGroup int
		wantSpan  int
		idxA      int
		idxB      int
		idxIdle   int
	}{
		{window: "6h", wantRaw: 2160, wantGroup: 6, wantSpan: 60, idxA: 352, idxB: 356, idxIdle: 353},
		{window: "24h", wantRaw: 8640, wantGroup: 24, wantSpan: 240, idxA: 358, idxB: 359, idxIdle: 0},
	} {
		t.Run(tc.window, func(t *testing.T) {
			pts, agg := s.windowWithAggregation(now.Add(-metricsWindows[tc.window]))
			if agg == nil || !agg.Downsampled || agg.RawSamples != tc.wantRaw || agg.GroupSize != tc.wantGroup ||
				agg.GroupSpanSeconds != tc.wantSpan || agg.LastGroupSamples != tc.wantGroup ||
				agg.LastGroupSpanSeconds != tc.wantSpan || agg.PartialLastGroup || len(pts) != metricsMaxPoints {
				t.Fatalf("%s aggregation mismatch: agg=%+v len=%d", tc.window, agg, len(pts))
			}
			if len(agg.SeriesOperators) != len(mergedSeriesOperators) {
				t.Fatalf("%s seriesOperators count = %d, want %d", tc.window, len(agg.SeriesOperators), len(mergedSeriesOperators))
			}
			for series, wantOp := range mergedSeriesOperators {
				if gotOp := agg.SeriesOperators[series]; gotOp != wantOp {
					t.Fatalf("%s seriesOperators[%q] = %q, want %q", tc.window, series, gotOp, wantOp)
				}
			}

			groupA := pts[tc.idxA]
			if groupA.Samples != tc.wantGroup || groupA.SpanSeconds != tc.wantSpan ||
				groupA.Pool.AcquireMeanMicros != 199 ||
				groupA.Pool.EmptyAcquires != 7 || groupA.Pool.EmptyWaitMicros != 1_000 ||
				groupA.Pool.Canceled != 4 || groupA.Pool.Acquired != 7 {
				t.Fatalf("%s groupA (1@100000 + 999@100 + idle) = %+v", tc.window, groupA.Pool)
			}

			groupB := pts[tc.idxB]
			if groupB.Samples != tc.wantGroup || groupB.SpanSeconds != tc.wantSpan ||
				groupB.Pool.AcquireMeanMicros != 99_900 ||
				groupB.Pool.EmptyAcquires != 5 || groupB.Pool.EmptyWaitMicros != 1_000 ||
				groupB.Pool.Canceled != 2 || groupB.Pool.Acquired != 6 {
				t.Fatalf("%s groupB (999@100000 + 1@100 + idle) = %+v", tc.window, groupB.Pool)
			}

			idle := pts[tc.idxIdle]
			if idle.Pool.AcquireMeanMicros != 0 || idle.Pool.EmptyAcquires != 0 || idle.Pool.Acquired != 0 {
				t.Fatalf("%s idle group leaked data: %+v", tc.window, idle.Pool)
			}

			// Re-merging downsampled groups proves exact unrounded raw counts
			// survived both ring storage and window downsampling:
			//   (199,900 + 99,900,100) / (1,000 + 1,000) = 50,050 (not (199 + 99,900)/2 = 50,049)
			//   (199,900 + 100,000) / (1,000 + 1) = 299 (not (199 + 100,000)/2 = 50,099)
			if _, combined, _, _ := control.MergeDiagnostics([]control.MetricsPoint{groupA, groupB}); combined.AcquireMeanMicros != 50_050 {
				t.Fatalf("%s combined merged acquireMeanMicros = %d, want 50050 (raw counts lost)", tc.window, combined.AcquireMeanMicros)
			}
			if _, asym, _, _ := control.MergeDiagnostics([]control.MetricsPoint{groupA, rawPts[43]}); asym.AcquireMeanMicros != 299 {
				t.Fatalf("%s asymmetric merged acquireMeanMicros = %d, want 299 (raw counts lost)", tc.window, asym.AcquireMeanMicros)
			}

			// Verify HTTP /api/v1/staff/metrics serves the exact downsampled values and metadata.
			rec := request(h, "GET", "/api/v1/staff/metrics?window="+tc.window, "", cookie, "")
			if rec.Code != 200 {
				t.Fatalf("%s HTTP metrics status = %d body = %s", tc.window, rec.Code, rec.Body.String())
			}
			var history control.MetricsHistory
			if err := json.Unmarshal(rec.Body.Bytes(), &history); err != nil {
				t.Fatalf("%s unmarshal metrics history: %v", tc.window, err)
			}
			if history.Window != tc.window || len(history.Points) != metricsMaxPoints || history.Aggregation == nil ||
				!history.Aggregation.Downsampled || history.Aggregation.RawSamples != tc.wantRaw ||
				history.Aggregation.GroupSize != tc.wantGroup ||
				history.Aggregation.SeriesOperators["pool.acquireMeanMicros"] != "mean" {
				t.Fatalf("%s HTTP metrics header/aggregation mismatch: window=%q len=%d agg=%+v",
					tc.window, history.Window, len(history.Points), history.Aggregation)
			}
			if history.Points[tc.idxA].Pool.AcquireMeanMicros != 199 ||
				history.Points[tc.idxB].Pool.AcquireMeanMicros != 99_900 {
				t.Fatalf("%s HTTP metrics pool means mismatch: a=%d b=%d, want 199 and 99900",
					tc.window,
					history.Points[tc.idxA].Pool.AcquireMeanMicros,
					history.Points[tc.idxB].Pool.AcquireMeanMicros)
			}
		})
	}
}
