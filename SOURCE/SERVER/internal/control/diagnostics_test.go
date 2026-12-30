package control

import (
	"expvar"
	"math"
	"testing"
	"time"

	"wydgo/internal/net"
)

func TestIntervalDiagnosticsUsesDeltasAndGauges(t *testing.T) {
	at := time.Date(2026, 10, 31, 12, 0, 0, 0, time.UTC)
	previous := RuntimeReading{At: at,
		Transport: TransportReading{Closes: map[string]int64{"output_overflow": 1, "peer_closed": 5},
			Refused: map[string]int64{"origin_limit": 2}, OutputPackets: 100, OutputBytes: 1000},
		Pool:     PoolReading{Acquires: 10, AcquireMicros: 1000, EmptyAcquires: 1, EmptyWaitMicros: 500},
		Critical: CriticalReading{Outcomes: map[string]int64{"committed": 4}},
		Channels: map[string]ChannelReading{"1": {}},
	}
	current := previous
	current.At = at.Add(10 * time.Second)
	current.Transport = TransportReading{Closes: map[string]int64{"output_overflow": 3, "peer_closed": 5},
		Refused: map[string]int64{"origin_limit": 5}, OutputPackets: 1100, OutputBytes: 21000}
	current.Transport.OutputDepth[0], current.Transport.OutputDepth[4] = 99, 1
	current.Transport.OutputWait[1] = 10
	current.Pool = PoolReading{Acquired: 7, Max: 8, Acquires: 14, AcquireMicros: 3000, EmptyAcquires: 3, EmptyWaitMicros: 2500, Canceled: 1}
	current.Critical = CriticalReading{Pending: 2, OldestMicros: 900, Outcomes: map[string]int64{"committed": 9, "indeterminate": 1}}
	current.Critical.Duration[2] = 5
	lag := ChannelReading{Players: 30, HeartbeatAgeMicros: 400}
	lag.LoopLag[5] = 2
	current.Channels = map[string]ChannelReading{"2": {Players: 4}, "1": lag}

	transport, pool, critical, channels := IntervalDiagnostics(previous, current)
	if transport.Closes["output_overflow"] != 2 || transport.Closes["peer_closed"] != 0 || transport.Refused != 3 {
		t.Fatalf("transport counts: %+v", transport)
	}
	if transport.OutputPacketsPerSecond != 100 || transport.OutputBytesPerSecond != 2000 {
		t.Fatalf("transport rates: %+v", transport)
	}
	if transport.QueueP99Percent != 25 || transport.QueueMaxPercent != 100 || transport.WaitP99Micros != 5000 {
		t.Fatalf("queue distribution: %+v", transport)
	}
	if pool.Acquired != 7 || pool.Max != 8 || pool.AcquireMeanMicros != 500 || pool.EmptyAcquires != 2 ||
		pool.EmptyWaitMicros != 2000 || pool.Canceled != 1 {
		t.Fatalf("pool: %+v", pool)
	}
	if critical.Pending != 2 || critical.OldestMicros != 900 || critical.Outcomes["committed"] != 5 ||
		critical.Outcomes["indeterminate"] != 1 || critical.DurationP99Micros != 10000 {
		t.Fatalf("critical: %+v", critical)
	}
	if len(channels) != 2 || channels[0].Channel != 1 || channels[0].LoopLagP99Micros != 100000 ||
		channels[0].HeartbeatAgeMicros != 400 || channels[1].Players != 4 {
		t.Fatalf("channels: %+v", channels)
	}
}

func TestMergeDiagnosticsSumsCountsAndKeepsPeaks(t *testing.T) {
	points := []MetricsPoint{
		{Transport: TransportPoint{Closes: map[string]int64{"write_timeout": 1}, outputPackets: 100, elapsed: 10 * time.Second, WaitP99Micros: 1000},
			Pool:     PoolPoint{Acquired: 8, acquires: 1, acquireMicros: 100, EmptyAcquires: 2},
			Critical: CriticalPoint{Pending: 3, Outcomes: map[string]int64{"committed": 2}, AdmissionRejected: map[string]int64{"busy": 1}},
			Channels: []ChannelPoint{{Channel: 2, TickP99Micros: 5000}, {Channel: 1, Players: 9}}},
		{Transport: TransportPoint{Closes: map[string]int64{"write_timeout": 2}, outputPackets: 300, elapsed: 10 * time.Second, WaitP99Micros: 250000},
			Pool:     PoolPoint{Acquired: 2, acquires: 1, acquireMicros: 300, EmptyAcquires: 1},
			Critical: CriticalPoint{Pending: 1, Outcomes: map[string]int64{"committed": 1}, AdmissionRejected: map[string]int64{"busy": 3}},
			Channels: []ChannelPoint{{Channel: 1, Players: 12, HeartbeatAgeMicros: 700}}},
	}
	transport, pool, critical, channels := MergeDiagnostics(points)
	if transport.Closes["write_timeout"] != 3 || transport.OutputPacketsPerSecond != 20 || transport.WaitP99Micros != 250000 {
		t.Fatalf("transport: %+v", transport)
	}
	if pool.Acquired != 8 || pool.AcquireMeanMicros != 200 || pool.EmptyAcquires != 3 {
		t.Fatalf("pool: %+v", pool)
	}
	if critical.Pending != 3 || critical.Outcomes["committed"] != 3 || critical.AdmissionRejected["busy"] != 4 {
		t.Fatalf("critical: %+v", critical)
	}
	if len(channels) != 2 || channels[0].Players != 12 || channels[0].HeartbeatAgeMicros != 700 || channels[1].TickP99Micros != 5000 {
		t.Fatalf("channels: %+v", channels)
	}
}

func TestReadRuntimeUsesPublishedTransportLabels(t *testing.T) {
	reading := ReadRuntime()
	for _, label := range net.CloseCauseLabels() {
		if _, ok := reading.Transport.Closes[label]; !ok {
			t.Fatalf("close cause %q missing from the staff reading", label)
		}
	}
	wait, ok := expvar.Get("net_output_wait_buckets").(*expvar.Map)
	if !ok {
		t.Fatal("transport wait buckets are not published")
	}
	for _, label := range DurationBucketLabels {
		if wait.Get(label) == nil {
			t.Fatalf("transport wait bucket %q does not match the staff labels", label)
		}
	}
	if len(net.OutputDepthLabels) != len(net.OutputDepthPercent) {
		t.Fatal("queue depth labels and bounds differ")
	}
}

func TestBucketIntervalHelpersHandleEmptyAndDecreasingCounters(t *testing.T) {
	bounds := []int64{10, 20, 30}
	if got := bucketQuantile([]int64{2, 4, 8}, []int64{2, 4, 8}, bounds); got != 0 {
		t.Fatalf("empty quantile=%d, want 0", got)
	}
	if got := bucketQuantile([]int64{2, 4, 8}, []int64{1, 3, 7}, bounds); got != 0 {
		t.Fatalf("decreasing quantile=%d, want 0", got)
	}
	if got := bucketQuantile([]int64{2, 4, 8}, []int64{3, 102, 9}, bounds); got != 20 {
		t.Fatalf("99th percentile bound=%d, want 20", got)
	}
	// Counters that wrap around still give a bound: the last one.
	if got := bucketQuantile([]int64{0, 0, 0}, []int64{1, math.MaxInt64, 100_000_000_000_000_000}, bounds); got != 30 {
		t.Fatalf("wrapped quantile=%d, want 30", got)
	}
	var previous, current [len(DurationBucketLabels)]int64
	if got := BucketP99(previous, current); got != 0 {
		t.Fatalf("empty duration quantile=%d, want 0", got)
	}
	current[0], current[1], current[2] = 1, math.MaxInt64, 100_000_000_000_000_000
	if got := BucketP99(previous, current); got != OverflowMicros {
		t.Fatalf("wrapped duration quantile=%d, want %d", got, OverflowMicros)
	}
	if got := bucketMax([]int64{2, 4, 8}, []int64{3, 102, 9}, bounds); got != 30 {
		t.Fatalf("maximum bucket bound=%d, want 30", got)
	}
	if got := bucketMax([]int64{2, 4, 8}, []int64{1, 3, 7}, bounds); got != 0 {
		t.Fatalf("decreasing maximum=%d, want 0", got)
	}
}

func TestDiagnosticsHandleNonPositiveIntervalsAndEmptyMerge(t *testing.T) {
	at := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	previous := RuntimeReading{At: at, Channels: map[string]ChannelReading{"not-a-channel": {Players: 9}}}
	current := RuntimeReading{At: at, Channels: map[string]ChannelReading{"not-a-channel": {Players: 10}}}
	transport, _, _, channels := IntervalDiagnostics(previous, current)
	if transport.OutputPacketsPerSecond != 0 || len(channels) != 0 {
		t.Fatalf("non-positive interval result transport=%+v channels=%+v", transport, channels)
	}
	_, pool, _, mergedChannels := MergeDiagnostics(nil)
	if pool.AcquireMeanMicros != 0 || len(mergedChannels) != 0 {
		t.Fatalf("empty merge pool=%+v channels=%+v", pool, mergedChannels)
	}
}

func TestBusyResourceDiagnosticIntervals(t *testing.T) {
	first := RuntimeReading{Critical: CriticalReading{BusyByResource: map[string]int64{"guild": 10}}}
	next := RuntimeReading{Critical: CriticalReading{BusyByResource: map[string]int64{"guild": 13, "character": 1}}}
	_, _, current, _ := IntervalDiagnostics(first, next)
	if current.BusyByResource["guild"] != 3 || current.BusyByResource["character"] != 1 {
		t.Fatal(current)
	}
	_, _, merged, _ := MergeDiagnostics([]MetricsPoint{{Critical: current}, {Critical: current}})
	if merged.BusyByResource["guild"] != 6 || merged.BusyByResource["character"] != 2 || merged.AdmissionRejected["busy"] != 0 {
		t.Fatal(merged)
	}
}
