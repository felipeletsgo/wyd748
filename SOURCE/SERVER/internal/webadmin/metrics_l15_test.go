package webadmin

import (
	"encoding/json"
	"testing"
	"time"

	"wydgo/internal/control"
)

func TestL15MetricsAggregationAllWindowsAndPartialLastGroup(t *testing.T) {
	base := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)

	t.Run("empty ring after restart", func(t *testing.T) {
		s := newMetricsSampler()
		s.observe(control.RuntimeReading{At: base})
		for _, win := range []string{"15m", "1h", "6h", "24h"} {
			points, agg := s.windowWithAggregation(base.Add(-metricsWindows[win]))
			if len(points) != 0 {
				t.Fatalf("window %s: got %d points, want 0", win, len(points))
			}
			if agg == nil || agg.RawSamples != 0 || agg.GroupSize != 1 || agg.Downsampled ||
				agg.GroupSpanSeconds != metricsIntervalSeconds || agg.LastGroupSamples != 0 ||
				agg.LastGroupSpanSeconds != 0 || agg.PartialLastGroup {
				t.Fatalf("window %s: unexpected empty aggregation %+v", win, agg)
			}
			if agg.SeriesOperators["players"] != "raw" || agg.SeriesOperators["transport.closes"] != "raw" || agg.SeriesOperators["pool.acquireMeanMicros"] != "raw" {
				t.Fatalf("window %s: expected raw operators on empty ring, got %+v", win, agg.SeriesOperators)
			}
		}
	})

	t.Run("partially filled ring after restart stays raw across all windows", func(t *testing.T) {
		s := newMetricsSampler()
		feed := &metricsFeed{reading: control.RuntimeReading{At: base}}
		s.observe(feed.reading)
		for range 5 {
			feed.advance(0, 10)
			s.observe(feed.reading)
		}
		now := feed.reading.At
		for _, win := range []string{"15m", "1h", "6h", "24h"} {
			points, agg := s.windowWithAggregation(now.Add(-metricsWindows[win]))
			if len(points) != 5 {
				t.Fatalf("window %s: got %d points, want 5", win, len(points))
			}
			for i, p := range points {
				if p.Samples != 1 || p.SpanSeconds != 10 {
					t.Fatalf("window %s point %d: samples=%d span=%d, want 1/10", win, i, p.Samples, p.SpanSeconds)
				}
			}
			if agg.RawSamples != 5 || agg.GroupSize != 1 || agg.Downsampled ||
				agg.GroupSpanSeconds != 10 || agg.LastGroupSamples != 1 ||
				agg.LastGroupSpanSeconds != 10 || agg.PartialLastGroup {
				t.Fatalf("window %s: unexpected aggregation %+v", win, agg)
			}
			for series, op := range agg.SeriesOperators {
				if op != "raw" {
					t.Fatalf("window %s series %s: op=%q, want raw", win, series, op)
				}
			}
		}
	})

	t.Run("partially filled ring with incomplete trailing group", func(t *testing.T) {
		cases := []struct {
			name            string
			rawCount        int
			wantGroupSize   int
			wantPoints      int
			wantGroupSpan   int
			wantLastSamples int
			wantLastSpan    int
			wantPartial     bool
		}{
			{name: "361 samples group 2 trailing 1", rawCount: 361, wantGroupSize: 2, wantPoints: 181, wantGroupSpan: 20, wantLastSamples: 1, wantLastSpan: 10, wantPartial: true},
			{name: "725 samples group 3 trailing 2", rawCount: 725, wantGroupSize: 3, wantPoints: 242, wantGroupSpan: 30, wantLastSamples: 2, wantLastSpan: 20, wantPartial: true},
			{name: "500 samples group 2 even", rawCount: 500, wantGroupSize: 2, wantPoints: 250, wantGroupSpan: 20, wantLastSamples: 2, wantLastSpan: 20, wantPartial: false},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				s := newMetricsSampler()
				feed := &metricsFeed{reading: control.RuntimeReading{At: base}}
				s.observe(feed.reading)
				for range tc.rawCount {
					feed.advance(0, 10)
					s.observe(feed.reading)
				}
				now := feed.reading.At
				// 15m and 1h remain raw
				for _, win := range []string{"15m", "1h"} {
					pts, agg := s.windowWithAggregation(now.Add(-metricsWindows[win]))
					if agg.Downsampled || agg.GroupSize != 1 || agg.PartialLastGroup || agg.LastGroupSpanSeconds != 10 {
						t.Fatalf("window %s: unexpected raw aggregation %+v", win, agg)
					}
					if pts[len(pts)-1].Samples != 1 || pts[len(pts)-1].SpanSeconds != 10 {
						t.Fatalf("window %s: unexpected last raw point %+v", win, pts[len(pts)-1])
					}
				}
				// 6h and 24h downsample with accurate last group span
				for _, win := range []string{"6h", "24h"} {
					pts, agg := s.windowWithAggregation(now.Add(-metricsWindows[win]))
					if len(pts) != tc.wantPoints {
						t.Fatalf("window %s: got %d points, want %d", win, len(pts), tc.wantPoints)
					}
					if !agg.Downsampled || agg.RawSamples != tc.rawCount || agg.GroupSize != tc.wantGroupSize ||
						agg.GroupSpanSeconds != tc.wantGroupSpan || agg.LastGroupSamples != tc.wantLastSamples ||
						agg.LastGroupSpanSeconds != tc.wantLastSpan || agg.PartialLastGroup != tc.wantPartial {
						t.Fatalf("window %s: unexpected aggregation %+v", win, agg)
					}
					if pts[0].Samples != tc.wantGroupSize || pts[0].SpanSeconds != tc.wantGroupSpan {
						t.Fatalf("window %s: first point samples=%d span=%d, want %d/%d", win, pts[0].Samples, pts[0].SpanSeconds, tc.wantGroupSize, tc.wantGroupSpan)
					}
					last := pts[len(pts)-1]
					if last.Samples != tc.wantLastSamples || last.SpanSeconds != tc.wantLastSpan {
						t.Fatalf("window %s: last point samples=%d span=%d, want %d/%d", win, last.Samples, last.SpanSeconds, tc.wantLastSamples, tc.wantLastSpan)
					}
				}
			})
		}
	})

	t.Run("full 24h ring spans across all four windows", func(t *testing.T) {
		s := newMetricsSampler()
		feed := &metricsFeed{reading: control.RuntimeReading{At: base}}
		s.observe(feed.reading)
		for range metricsCapacity {
			feed.advance(0, 10)
			s.observe(feed.reading)
		}
		now := feed.reading.At
		expected := []struct {
			win         string
			points      int
			rawSamples  int
			groupSize   int
			groupSpan   int
			downsampled bool
		}{
			{win: "15m", points: 90, rawSamples: 90, groupSize: 1, groupSpan: 10, downsampled: false},
			{win: "1h", points: 360, rawSamples: 360, groupSize: 1, groupSpan: 10, downsampled: false},
			{win: "6h", points: 360, rawSamples: 2160, groupSize: 6, groupSpan: 60, downsampled: true},
			{win: "24h", points: 360, rawSamples: 8640, groupSize: 24, groupSpan: 240, downsampled: true},
		}
		for _, want := range expected {
			pts, agg := s.windowWithAggregation(now.Add(-metricsWindows[want.win]))
			if len(pts) != want.points {
				t.Fatalf("window %s: got %d points, want %d", want.win, len(pts), want.points)
			}
			if agg.RawSamples != want.rawSamples || agg.GroupSize != want.groupSize ||
				agg.GroupSpanSeconds != want.groupSpan || agg.Downsampled != want.downsampled ||
				agg.LastGroupSamples != want.groupSize || agg.LastGroupSpanSeconds != want.groupSpan ||
				agg.PartialLastGroup {
				t.Fatalf("window %s: unexpected aggregation %+v", want.win, agg)
			}
		}
	})
}

func TestL15MetricsSeriesOperatorsAndMeasuredDurationsHTTP(t *testing.T) {
	h, entries, _, _ := newTestHandler(t)
	h.sampler = newMetricsSampler()
	entries["operator"] = Staff{Capabilities: []string{StatusCapability}}

	clock := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	h.now = func() time.Time { return clock }

	reading := control.RuntimeReading{
		At: clock,
		Transport: control.TransportReading{
			Closes:  map[string]int64{"peer_closed": 0, "output_overflow": 0},
			Refused: map[string]int64{},
		},
		Critical: control.CriticalReading{
			Outcomes:  map[string]int64{},
			Admission: map[string]int64{},
		},
		Channels: map[string]control.ChannelReading{"1": {}},
	}
	h.sampler.observe(reading)

	var peerClosedTotal, overflowTotal int64
	// Feed 361 intervals so 6h downsamples into groupSize=2 with a 1-sample partial final group.
	for i := 1; i <= 361; i++ {
		clock = clock.Add(metricsInterval)
		peerClosedTotal += 2
		overflowTotal += 1
		reading.At = clock
		reading.Players = int64(10 + (i % 5))
		reading.CommandsTotal += int64(100 * (1 + (i % 2))) // alternates 10/s and 20/s
		reading.BudgetExceeded += 1
		reading.HeapBytes = int64(64*1024*1024 + i*1024)
		reading.PostgresQueueDepth = int64(i % 7)
		reading.LoopLag[0] += 10
		reading.Tick[0] += 10
		reading.QueueAge[0] += 10
		reading.Transport.Closes = map[string]int64{
			"peer_closed":     peerClosedTotal,
			"output_overflow": overflowTotal,
		}
		reading.Transport.OutputWait[0] += 10
		reading.Critical.Pending = int64(i % 3)

		// Exercise distinct measured durations (>1000 ms) and p99 overflow sentinel in the final samples.
		var heartbeatMicros int64 = 5000
		switch i {
		case 359:
			reading.Pool.Acquires += 1
			reading.Pool.AcquireMicros += 1000001
			heartbeatMicros = 1500000
		case 360:
			reading.Pool.Acquires += 1
			reading.Pool.AcquireMicros += 9000000
			heartbeatMicros = 9000000
		case 361:
			reading.LoopLag[len(control.DurationBucketLabels)-1] += 10 // overflow sentinel 1000001
			reading.Pool.Acquires += 1
			reading.Pool.AcquireMicros += 60000000
			heartbeatMicros = 60000000
		default:
			reading.Pool.Acquires += 1
			reading.Pool.AcquireMicros += 2000
		}
		reading.Channels = map[string]control.ChannelReading{
			"1": {HeartbeatAgeMicros: heartbeatMicros},
		}
		h.sampler.observe(reading)
	}

	cookie, _, _ := loginTest(t, h)

	// 1. Raw 15m response preserves exact measured durations and raw operators.
	res15 := request(h, "GET", "/api/v1/staff/metrics?window=15m", "", cookie, "")
	if res15.Code != 200 {
		t.Fatalf("15m status=%d body=%s", res15.Code, res15.Body.String())
	}
	var h15 control.MetricsHistory
	if err := json.Unmarshal(res15.Body.Bytes(), &h15); err != nil {
		t.Fatalf("unmarshal 15m: %v", err)
	}
	if h15.Aggregation == nil || h15.Aggregation.Downsampled || h15.Aggregation.GroupSpanSeconds != 10 || h15.Aggregation.PartialLastGroup {
		t.Fatalf("unexpected 15m aggregation: %+v", h15.Aggregation)
	}
	n := len(h15.Points)
	if n != 90 {
		t.Fatalf("15m points=%d, want 90", n)
	}
	if h15.Points[n-3].Pool.AcquireMeanMicros != 1000001 ||
		h15.Points[n-2].Pool.AcquireMeanMicros != 9000000 ||
		h15.Points[n-1].Pool.AcquireMeanMicros != 60000000 {
		t.Fatalf("measured pool acquire durations altered: %d, %d, %d",
			h15.Points[n-3].Pool.AcquireMeanMicros, h15.Points[n-2].Pool.AcquireMeanMicros, h15.Points[n-1].Pool.AcquireMeanMicros)
	}
	if h15.Points[n-3].Channels[0].HeartbeatAgeMicros != 1500000 ||
		h15.Points[n-2].Channels[0].HeartbeatAgeMicros != 9000000 ||
		h15.Points[n-1].Channels[0].HeartbeatAgeMicros != 60000000 {
		t.Fatalf("measured heartbeat ages altered: %d, %d, %d",
			h15.Points[n-3].Channels[0].HeartbeatAgeMicros, h15.Points[n-2].Channels[0].HeartbeatAgeMicros, h15.Points[n-1].Channels[0].HeartbeatAgeMicros)
	}
	if h15.Points[n-1].LoopLagP99Micros != control.OverflowMicros {
		t.Fatalf("p99 overflow=%d, want %d", h15.Points[n-1].LoopLagP99Micros, control.OverflowMicros)
	}

	// 2. Downsampled 6h response exposes exact operators and partial final group.
	res6 := request(h, "GET", "/api/v1/staff/metrics?window=6h", "", cookie, "")
	if res6.Code != 200 {
		t.Fatalf("6h status=%d body=%s", res6.Code, res6.Body.String())
	}
	var h6 control.MetricsHistory
	if err := json.Unmarshal(res6.Body.Bytes(), &h6); err != nil {
		t.Fatalf("unmarshal 6h: %v", err)
	}
	if h6.Aggregation == nil || !h6.Aggregation.Downsampled || h6.Aggregation.GroupSize != 2 ||
		h6.Aggregation.GroupSpanSeconds != 20 || !h6.Aggregation.PartialLastGroup ||
		h6.Aggregation.LastGroupSamples != 1 || h6.Aggregation.LastGroupSpanSeconds != 10 {
		t.Fatalf("unexpected 6h aggregation: %+v", h6.Aggregation)
	}
	wantOps := map[string]string{
		"players":                          "max",
		"loopLagP99Micros":                 "max",
		"tickP99Micros":                    "max",
		"queueAgeP99Micros":                "max",
		"postgresQueueDepth":               "max",
		"heapBytes":                        "max",
		"transport.closes":                 "sum",
		"transport.closes.output_overflow": "sum",
		"transport.waitP99Micros":          "max",
		"pool.acquireMeanMicros":           "mean",
		"critical.pending":                 "max",
		"channels.heartbeatAgeMicros":      "max",
		"commandsPerSecond":                "mean",
		"budgetExceeded":                   "sum",
	}
	for series, wantOp := range wantOps {
		if got := h6.Aggregation.SeriesOperators[series]; got != wantOp {
			t.Fatalf("6h operator for %s = %q, want %q", series, got, wantOp)
		}
	}
	// Verify actual merged values match declared operators on pair (359, 360) -> index 179.
	pair := h6.Points[179]
	if pair.Samples != 2 || pair.SpanSeconds != 20 {
		t.Fatalf("merged pair metadata: samples=%d span=%d, want 2/20", pair.Samples, pair.SpanSeconds)
	}
	if pair.Transport.Closes["peer_closed"] != 4 || pair.Transport.Closes["output_overflow"] != 2 || pair.BudgetExceeded != 2 {
		t.Fatalf("sum operator mismatch: closes=%+v budget=%d", pair.Transport.Closes, pair.BudgetExceeded)
	}
	if pair.Pool.AcquireMeanMicros != (1000001+9000000)/2 || pair.CommandsPerSecond != 15 {
		t.Fatalf("mean operator mismatch: pool.acquireMeanMicros=%d commandsPerSecond=%v", pair.Pool.AcquireMeanMicros, pair.CommandsPerSecond)
	}
	if pair.Channels[0].HeartbeatAgeMicros != 9000000 {
		t.Fatalf("max operator mismatch: heartbeatAgeMicros=%d, want 9000000", pair.Channels[0].HeartbeatAgeMicros)
	}
	// Trailing partial group (sample 361 only) -> index 180.
	tail := h6.Points[180]
	if tail.Samples != 1 || tail.SpanSeconds != 10 || tail.Transport.Closes["peer_closed"] != 2 || tail.Pool.AcquireMeanMicros != 60000000 {
		t.Fatalf("unexpected trailing partial group: %+v", tail)
	}
}

func TestCriticalBusyResourceSeries(t *testing.T) {
	s := newMetricsSampler()
	base := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	for i := 0; i <= metricsMaxPoints+1; i++ {
		s.observe(control.RuntimeReading{
			At: base.Add(time.Duration(i) * 10 * time.Second),
			Critical: control.CriticalReading{
				BusyByResource: map[string]int64{"account": int64(i), "instance": int64(3 * i)},
				Admission:      map[string]int64{"busy": int64(2 * i)},
			},
		})
	}
	points, meta := s.windowWithAggregation(base)
	if meta.GroupSize != 2 || meta.SeriesOperators["critical.busyByResource"] != "sum" || len(points) == 0 {
		t.Fatalf("missing aggregation %v", meta)
	}
	got := points[0].Critical
	if got.BusyByResource["account"] != 2 || got.BusyByResource["instance"] != 6 || got.AdmissionRejected["busy"] != 4 {
		t.Fatalf("resource counts merged into admissions: %+v", got)
	}
}
