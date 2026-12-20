package webadmin

import (
	"math"
	"net/http"
	"sync"
	"time"

	"wydgo/internal/control"
)

// Runtime charts and the panel circuit breaker (DOCS/server/staff-operations.md).
// The sampler reads process counters every 10 s into a fixed 24 h ring; it
// never sends anything to the World.

const (
	metricsInterval        = 10 * time.Second
	metricsIntervalSeconds = int(metricsInterval / time.Second)
	metricsCapacity        = int(24 * time.Hour / metricsInterval)
	metricsMaxPoints       = 360
	// Breaker thresholds on the latest interval. Optional World reads are
	// refused above them; the default overview page stays available.
	breakerLoopLagMicros  = 100000
	breakerQueueAgeMicros = 250000
	breakerPostgresQueue  = 1024
)

var metricsWindows = map[string]time.Duration{
	"15m": 15 * time.Minute, "1h": time.Hour, "6h": 6 * time.Hour, "24h": 24 * time.Hour,
}

// mergedSeriesOperators mirrors the exact merge operators used by
// windowWithAggregation and control.MergeDiagnostics when group > 1.
var mergedSeriesOperators = map[string]string{
	"players":                          "max",
	"mobs":                             "max",
	"queueDepth":                       "max",
	"loopLagP99Micros":                 "max",
	"tickP99Micros":                    "max",
	"queueAgeP99Micros":                "max",
	"commandsPerSecond":                "mean",
	"budgetExceeded":                   "sum",
	"panics":                           "sum",
	"postgresQueueDepth":               "max",
	"postgresFailures":                 "sum",
	"postgresTxMicros":                 "max",
	"heapBytes":                        "max",
	"goroutines":                       "max",
	"gcCycles":                         "sum",
	"transport.closes":                 "sum",
	"transport.closes.output_overflow": "sum",
	"transport.refused":                "sum",
	"transport.outputPacketsPerSecond": "mean",
	"transport.outputBytesPerSecond":   "mean",
	"transport.queueP99Percent":        "max",
	"transport.queueMaxPercent":        "max",
	"transport.waitP99Micros":          "max",
	"pool.acquired":                    "max",
	"pool.idle":                        "max",
	"pool.total":                       "max",
	"pool.max":                         "max",
	"pool.acquireMeanMicros":           "mean",
	"pool.emptyAcquires":               "sum",
	"pool.emptyWaitMicros":             "sum",
	"pool.canceled":                    "sum",
	"critical.pending":                 "max",
	"critical.queued":                  "max",
	"critical.running":                 "max",
	"critical.quarantined":             "max",
	"critical.deferred":                "max",
	"critical.oldestMicros":            "max",
	"critical.durationP99Micros":       "max",
	"critical.outcomes":                "sum",
	"critical.busyByResource":          "sum",
	"critical.admissionRejected":       "sum",
	"channels.players":                 "max",
	"channels.queueDepth":              "max",
	"channels.deferred":                "max",
	"channels.loopLagP99Micros":        "max",
	"channels.tickP99Micros":           "max",
	"channels.commandP99Micros":        "max",
	"channels.queueAgeP99Micros":       "max",
	"channels.heartbeatAgeMicros":      "max",
}

func metricsSeriesOperators(downsampled bool) map[string]string {
	out := make(map[string]string, len(mergedSeriesOperators))
	for series, op := range mergedSeriesOperators {
		if downsampled {
			out[series] = op
		} else {
			out[series] = "raw"
		}
	}
	return out
}

func pointSamples(p control.MetricsPoint) int {
	if p.Samples > 0 {
		return p.Samples
	}
	return 1
}

func pointSpanSeconds(p control.MetricsPoint) int {
	if p.SpanSeconds > 0 {
		return p.SpanSeconds
	}
	return metricsIntervalSeconds
}

type metricsSampler struct {
	mu      sync.Mutex
	ring    []control.MetricsPoint
	next    int
	count   int
	last    control.RuntimeReading
	hasLast bool
}

func newMetricsSampler() *metricsSampler {
	return &metricsSampler{ring: make([]control.MetricsPoint, metricsCapacity)}
}

// observe turns a cumulative reading into one interval point. The first
// reading only primes the deltas. Non-increasing timestamps leave the delta
// baseline unchanged so recovery recomputes the full interval without drops.
func (s *metricsSampler) observe(r control.RuntimeReading) {
	r.At = r.At.Round(0)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hasLast {
		s.last, s.hasLast = r, true
		return
	}
	previous := s.last
	if !r.At.After(previous.At) {
		return
	}
	s.last = r
	elapsed := r.At.Sub(previous.At)
	seconds := elapsed.Seconds()
	spanSeconds := max(int(math.Round(seconds)), 1)
	delta := func(current, before int64) int64 { return max(current-before, 0) }
	commands := delta(r.CommandsTotal, previous.CommandsTotal)
	transport, pool, critical, channels := control.IntervalDiagnostics(previous, r)
	point := control.MetricsPoint{
		At: r.At, Samples: 1, SpanSeconds: spanSeconds,
		Players: r.Players, Mobs: r.Mobs, QueueDepth: r.QueueDepth,
		LoopLagP99Micros: control.BucketP99(previous.LoopLag, r.LoopLag), TickP99Micros: control.BucketP99(previous.Tick, r.Tick),
		QueueAgeP99Micros: control.BucketP99(previous.QueueAge, r.QueueAge),
		CommandsPerSecond: float64(commands) / seconds,
		BudgetExceeded:    delta(r.BudgetExceeded, previous.BudgetExceeded), Panics: delta(r.Panics, previous.Panics),
		PostgresQueueDepth: r.PostgresQueueDepth, PostgresFailures: delta(r.PostgresFailures, previous.PostgresFailures),
		PostgresTxMicros: r.PostgresTxMicros, HeapBytes: r.HeapBytes, Goroutines: r.Goroutines,
		GCCycles:  delta(r.GCCycles, previous.GCCycles),
		Transport: transport, Pool: pool, Critical: critical, Channels: channels,
	}
	point.SetCommandInterval(commands, elapsed)
	s.ring[s.next] = point
	s.next = (s.next + 1) % len(s.ring)
	s.count = min(s.count+1, len(s.ring))
}

func (s *metricsSampler) latest() (control.MetricsPoint, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.count == 0 {
		return control.MetricsPoint{}, false
	}
	return s.ring[(s.next-1+len(s.ring))%len(s.ring)], true
}

// window returns the points newer than since, oldest first, merged into at
// most metricsMaxPoints groups: peaks and gauges keep the group maximum,
// interval counts are summed and rates/means are averaged.
func (s *metricsSampler) window(since time.Time) []control.MetricsPoint {
	points, _ := s.windowWithAggregation(since)
	return points
}

func (s *metricsSampler) windowWithAggregation(since time.Time) ([]control.MetricsPoint, *control.MetricsAggregation) {
	s.mu.Lock()
	points := make([]control.MetricsPoint, 0, s.count)
	for i := s.count; i > 0; i-- {
		point := s.ring[(s.next-i+len(s.ring))%len(s.ring)]
		if point.At.After(since) {
			point.Samples = pointSamples(point)
			point.SpanSeconds = pointSpanSeconds(point)
			points = append(points, point)
		}
	}
	s.mu.Unlock()
	rawSamples := len(points)
	group := (rawSamples + metricsMaxPoints - 1) / metricsMaxPoints
	if group <= 1 {
		agg := &control.MetricsAggregation{
			RawSamples:       rawSamples,
			GroupSize:        1,
			Downsampled:      false,
			GroupSpanSeconds: metricsIntervalSeconds,
			SeriesOperators:  metricsSeriesOperators(false),
		}
		if rawSamples > 0 {
			agg.GroupSpanSeconds = points[0].SpanSeconds
			last := points[rawSamples-1]
			agg.LastGroupSamples = last.Samples
			agg.LastGroupSpanSeconds = last.SpanSeconds
		}
		return points, agg
	}
	merged := make([]control.MetricsPoint, 0, (rawSamples+group-1)/group)
	for start := 0; start < len(points); start += group {
		part := points[start:min(start+group, len(points))]
		out := part[len(part)-1]
		out.Samples, out.SpanSeconds = 0, 0
		out.BudgetExceeded, out.Panics, out.PostgresFailures, out.GCCycles, out.CommandsPerSecond = 0, 0, 0, 0, 0
		for _, p := range part {
			out.Samples += p.Samples
			out.SpanSeconds += p.SpanSeconds
			out.Players, out.Mobs, out.QueueDepth = max(out.Players, p.Players), max(out.Mobs, p.Mobs), max(out.QueueDepth, p.QueueDepth)
			out.LoopLagP99Micros, out.TickP99Micros = max(out.LoopLagP99Micros, p.LoopLagP99Micros), max(out.TickP99Micros, p.TickP99Micros)
			out.QueueAgeP99Micros, out.PostgresQueueDepth = max(out.QueueAgeP99Micros, p.QueueAgeP99Micros), max(out.PostgresQueueDepth, p.PostgresQueueDepth)
			out.PostgresTxMicros, out.HeapBytes, out.Goroutines = max(out.PostgresTxMicros, p.PostgresTxMicros), max(out.HeapBytes, p.HeapBytes), max(out.Goroutines, p.Goroutines)
			out.BudgetExceeded += p.BudgetExceeded
			out.Panics += p.Panics
			out.PostgresFailures += p.PostgresFailures
			out.GCCycles += p.GCCycles
		}
		out.MergeCommands(part)
		out.Transport, out.Pool, out.Critical, out.Channels = control.MergeDiagnostics(part)
		merged = append(merged, out)
	}
	last := merged[len(merged)-1]
	agg := &control.MetricsAggregation{
		RawSamples:           rawSamples,
		GroupSize:            group,
		Downsampled:          true,
		GroupSpanSeconds:     merged[0].SpanSeconds,
		LastGroupSamples:     last.Samples,
		LastGroupSpanSeconds: last.SpanSeconds,
		PartialLastGroup:     last.Samples < group,
		SeriesOperators:      metricsSeriesOperators(true),
	}
	return merged, agg
}

func (h *Handler) startMetricsSampler() {
	if h.cfg.Metrics == nil {
		return
	}
	h.sampler = newMetricsSampler()
	h.samplerStop = make(chan struct{})
	h.samplerDone = make(chan struct{})
	h.sampler.observe(h.cfg.Metrics())
	go func() {
		defer close(h.samplerDone)
		ticker := time.NewTicker(metricsInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				h.sampler.observe(h.cfg.Metrics())
			case <-h.samplerStop:
				return
			}
		}
	}()
}

// breaker reports whether optional World reads should be refused now.
func (h *Handler) breaker() control.BreakerState {
	if h.sampler == nil {
		return control.BreakerState{}
	}
	point, ok := h.sampler.latest()
	switch {
	case !ok:
		return control.BreakerState{}
	case point.LoopLagP99Micros > breakerLoopLagMicros:
		return control.BreakerState{Open: true, Reason: "loop_lag"}
	case point.QueueAgeP99Micros > breakerQueueAgeMicros:
		return control.BreakerState{Open: true, Reason: "command_queue_age"}
	case point.PostgresQueueDepth > breakerPostgresQueue:
		return control.BreakerState{Open: true, Reason: "persistence_backlog"}
	}
	return control.BreakerState{}
}

func (h *Handler) metricsHistory(w http.ResponseWriter, r *http.Request) {
	_, _, ok := h.staffGate(w, r, "server.metrics", h.sampler != nil, "metrics_unavailable", StatusCapability)
	if !ok {
		return
	}
	name := r.URL.Query().Get("window")
	if name == "" {
		name = "1h"
	}
	span, valid := metricsWindows[name]
	if !valid {
		writeError(w, 400, "invalid_query")
		return
	}
	now := h.now().UTC()
	points, aggregation := h.sampler.windowWithAggregation(now.Add(-span))
	writeJSON(w, 200, control.MetricsHistory{
		Version:         1,
		AsOf:            now,
		Window:          name,
		IntervalSeconds: metricsIntervalSeconds,
		Points:          points,
		Breaker:         h.breaker(),
		Aggregation:     aggregation,
	})
}

// optionalReadAllowed refuses an optional World read while the breaker is open.
func (h *Handler) optionalReadAllowed(w http.ResponseWriter) bool {
	if state := h.breaker(); state.Open {
		w.Header().Set("Retry-After", "10")
		writeError(w, 503, "temporarily_unavailable")
		return false
	}
	return true
}
