package loadtest

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"wydgo/internal/control"
)

func l17BucketBoundsSlice() []int64 {
	bounds := make([]int64, len(control.CommandLatencyBucketMicros))
	copy(bounds, control.CommandLatencyBucketMicros[:])
	return bounds
}

func l17ZeroBuckets() []int64 {
	return make([]int64, len(control.CommandLatencyBucketMicros))
}

func l17EncodeVars(t *testing.T, payload map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func l17BaseVarsPayload() map[string]any {
	return map[string]any{
		"world_active_players": 12,
		control.WorldCommandLatencyName: map[string]any{
			"epoch":             7,
			"bucketUpperMicros": l17BucketBoundsSlice(),
			"channels": map[string]any{
				"1": map[string]any{
					"queueAge": map[string]any{"buckets": l17ZeroBuckets(), "maxMicros": int64(0)},
					"handler":  map[string]any{"buckets": l17ZeroBuckets(), "maxMicros": int64(0)},
				},
			},
		},
	}
}

func TestL17DecodeWorldSampleHistogramValidation(t *testing.T) {
	// Three valid cases: empty, normal bounded, and overflow.
	t.Run("valid empty reading", func(t *testing.T) {
		players, latency, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, l17BaseVarsPayload())))
		if err != nil || players != 12 || latency.Epoch != 7 || len(latency.Channels) != 1 {
			t.Fatalf("empty reading rejected: players=%d latency=%+v err=%v", players, latency, err)
		}
	})

	t.Run("valid bounded reading", func(t *testing.T) {
		payload := l17BaseVarsPayload()
		qb := l17ZeroBuckets()
		qb[0], qb[5] = 95, 5
		hb := l17ZeroBuckets()
		hb[0] = 100
		ch := payload[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
		ch["1"] = map[string]any{
			"queueAge": map[string]any{"buckets": qb, "maxMicros": int64(80_000)},
			"handler":  map[string]any{"buckets": hb, "maxMicros": int64(0)},
		}
		players, latency, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, payload)))
		if err != nil || players != 12 || latency.Channels["1"].QueueAge.MaxMicros != 80_000 {
			t.Fatalf("bounded reading rejected: players=%d latency=%+v err=%v", players, latency, err)
		}
	})

	t.Run("valid overflow reading", func(t *testing.T) {
		payload := l17BaseVarsPayload()
		qb := l17ZeroBuckets()
		qb[len(qb)-1] = 2
		ch := payload[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
		ch["1"] = map[string]any{
			"queueAge": map[string]any{"buckets": qb, "maxMicros": int64(7_777_777)},
			"handler":  map[string]any{"buckets": l17ZeroBuckets(), "maxMicros": int64(0)},
		}
		_, latency, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, payload)))
		if err != nil {
			t.Fatalf("overflow reading rejected: %v", err)
		}
		var dist LatencyDistribution
		dist.add(control.CommandLatencyReading{}, latency.Channels["1"].QueueAge)
		dist.quantiles()
		if dist.P99UpperMicros == nil || *dist.P99UpperMicros != 7_777_777 || *dist.MaxUpperMicros != 7_777_777 {
			t.Fatalf("overflow quantiles = %+v, want 7777777", dist)
		}
	})

	// Eleven incompatible fixtures + multi-channel partial failure.
	incompatible := []struct {
		name  string
		build func() map[string]any
	}{
		{
			name: "1 missing world_active_players",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				delete(p, "world_active_players")
				return p
			},
		},
		{
			name: "2 negative world_active_players",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				p["world_active_players"] = -1
				return p
			},
		},
		{
			name: "3 non-positive epoch",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				p[control.WorldCommandLatencyName].(map[string]any)["epoch"] = -3
				return p
			},
		},
		{
			name: "4 short bucketUpperMicros missing trailing zero",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				bounds := l17BucketBoundsSlice()
				p[control.WorldCommandLatencyName].(map[string]any)["bucketUpperMicros"] = bounds[:len(bounds)-1]
				return p
			},
		},
		{
			name: "5 long bucketUpperMicros with extra element",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				bounds := append(l17BucketBoundsSlice(), 9_000_000)
				p[control.WorldCommandLatencyName].(map[string]any)["bucketUpperMicros"] = bounds
				return p
			},
		},
		{
			name: "6 mismatched bucketUpperMicros value",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				bounds := l17BucketBoundsSlice()
				bounds[5] = 99_999
				p[control.WorldCommandLatencyName].(map[string]any)["bucketUpperMicros"] = bounds
				return p
			},
		},
		{
			name: "7 empty channels map",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				p[control.WorldCommandLatencyName].(map[string]any)["channels"] = map[string]any{}
				return p
			},
		},
		{
			name: "8 channel missing handler histogram",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				ch := p[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
				ch["1"] = map[string]any{
					"queueAge": map[string]any{"buckets": l17ZeroBuckets(), "maxMicros": int64(0)},
				}
				return p
			},
		},
		{
			name: "9 short buckets array",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				ch := p[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
				ch["1"].(map[string]any)["queueAge"].(map[string]any)["buckets"] = l17ZeroBuckets()[:len(control.CommandLatencyBucketMicros)-1]
				return p
			},
		},
		{
			name: "10 long buckets array",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				ch := p[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
				ch["1"].(map[string]any)["handler"].(map[string]any)["buckets"] = append(l17ZeroBuckets(), 0)
				return p
			},
		},
		{
			name: "11 negative bucket count",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				b := l17ZeroBuckets()
				b[0] = -1
				ch := p[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
				ch["1"].(map[string]any)["queueAge"].(map[string]any)["buckets"] = b
				return p
			},
		},
		{
			name: "12 negative maxMicros",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				ch := p[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
				ch["1"].(map[string]any)["handler"].(map[string]any)["maxMicros"] = int64(-1)
				return p
			},
		},
		{
			name: "13 bounded bucket exceeds maxMicros lower bound",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				b := l17ZeroBuckets()
				b[5] = 1 // (50_000, 100_000] requires maxMicros > 50_000
				ch := p[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
				ch["1"].(map[string]any)["queueAge"] = map[string]any{"buckets": b, "maxMicros": int64(50_000)}
				return p
			},
		},
		{
			name: "14 overflow bucket without maxMicros above 5s",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				b := l17ZeroBuckets()
				b[len(b)-1] = 1
				ch := p[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
				ch["1"].(map[string]any)["queueAge"] = map[string]any{"buckets": b, "maxMicros": int64(5_000_000)}
				return p
			},
		},
		{
			name: "15 multi-channel partial failure rejects entire poll",
			build: func() map[string]any {
				p := l17BaseVarsPayload()
				bad := l17ZeroBuckets()
				bad[len(bad)-1] = 1
				ch := p[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
				ch["2"] = map[string]any{
					"queueAge": map[string]any{"buckets": bad, "maxMicros": int64(0)},
					"handler":  map[string]any{"buckets": l17ZeroBuckets(), "maxMicros": int64(0)},
				}
				return p
			},
		},
	}

	for _, tc := range incompatible {
		t.Run(tc.name, func(t *testing.T) {
			if _, latency, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, tc.build()))); err == nil {
				t.Fatalf("incompatible fixture accepted: %+v", latency)
			}
		})
	}

	// Rejected polls retained with sample.err != nil must never bridge intervals.
	start := time.Unix(100, 0).UTC()
	lastLaunch, allEntered := start.Add(1500*time.Millisecond), start.Add(2500*time.Millisecond)
	timeline := RunTimeline{StartedAt: start, AllBotsStartedAt: &lastLaunch, TargetEnteredAt: &allEntered, StoppedAt: start.Add(6 * time.Second)}
	samples := make([]worldSample, 0, 6)
	for i := 1; i <= 6; i++ {
		samples = append(samples, l17MakeSample(start.Add(time.Duration(i)*time.Second), 6, 1, int64(i), "1"))
	}
	_, _, decodeErr := decodeWorldSample(strings.NewReader(l17EncodeVars(t, incompatible[3].build())))
	samples[3].err = decodeErr
	samples[3].latency = control.WorldCommandLatency{}

	report := summarizeWorldLatency(samples, timeline, 6)
	if report.InvalidSamples != 1 || report.LastSampleError == "" {
		t.Fatalf("invalid poll not recorded: %+v", report)
	}
	if report.StableAt == nil || !report.StableAt.Equal(samples[5].at) {
		t.Fatalf("invalid poll bridged stabilization: stableAt=%v want %v", report.StableAt, samples[5].at)
	}
	if report.Phases[phaseStable] != nil {
		t.Fatalf("invalid poll bridged into stable phase: %+v", report.Phases[phaseStable])
	}
	if report.Unclassified < 2 {
		t.Fatalf("expected both intervals touching invalid poll to be unclassified, got %d", report.Unclassified)
	}
}

func l17MakeSample(at time.Time, players int, epoch, step int64, channelIDs ...string) worldSample {
	sample := worldSample{
		from:    at.Add(-time.Millisecond),
		at:      at,
		players: players,
		latency: control.WorldCommandLatency{
			Epoch:             epoch,
			BucketUpperMicros: control.CommandLatencyBucketMicros,
			Channels:          make(map[string]control.ChannelLatencyReading, len(channelIDs)),
		},
	}
	var queue, handler control.CommandLatencyReading
	queue.Buckets[0], queue.MaxMicros = step*10, 500
	handler.Buckets[0], handler.MaxMicros = step*10, 400
	reading := control.ChannelLatencyReading{QueueAge: queue, Handler: handler}
	for _, id := range channelIDs {
		sample.latency.Channels[id] = reading
	}
	return sample
}

func TestL17WorldLatencyContinuityRestartsBaseline(t *testing.T) {
	start := time.Unix(100, 0).UTC()
	lastLaunch := start.Add(3500 * time.Millisecond)
	allEntered := start.Add(4500 * time.Millisecond)

	buildTimeline := func(stoppedAt time.Time) RunTimeline {
		return RunTimeline{
			StartedAt:        start,
			AllBotsStartedAt: &lastLaunch,
			TargetEnteredAt:  &allEntered,
			StoppedAt:        stoppedAt,
		}
	}

	// Gap at position 6: seconds 1..6, then jump to second 12, then 13, 14, 15.
	// New two-sample baseline starts at position 6 (12s) -> StableAt is second 13.
	t.Run("missed poll gap at position 6 sets baseline to second 13", func(t *testing.T) {
		seconds := []int{1, 2, 3, 4, 5, 6, 12, 13, 14, 15}
		samples := make([]worldSample, 0, len(seconds))
		for i, sec := range seconds {
			players := min(i+1, 6)
			if i >= 4 {
				players = 6
			}
			samples = append(samples, l17MakeSample(start.Add(time.Duration(sec)*time.Second), players, 1, int64(i+1), "1", "2"))
		}
		got := summarizeWorldLatency(samples, buildTimeline(start.Add(15*time.Second)), 6)
		wantStable := start.Add(13 * time.Second)
		if got.StableAt == nil || !got.StableAt.Equal(wantStable) {
			t.Fatalf("gap StableAt = %v, want %v (second 13)", got.StableAt, wantStable)
		}
		if got.LaunchBoundary == nil || got.LaunchBoundary.Intervals != 1 {
			t.Fatalf("launch boundary lost: %+v", got.LaunchBoundary)
		}
		if got.Unclassified != 2 { // launch boundary + missed-poll gap (6s->12s)
			t.Fatalf("unclassified = %d, want 2", got.Unclassified)
		}
		if stable := got.Phases[phaseStable]; stable == nil || stable.Intervals != 2 || stable.Observed != 2*time.Second {
			t.Fatalf("stable phase = %+v, want 2 intervals / 2s", stable)
		}
		if trans := got.Phases[phaseTransition]; trans == nil || trans.Intervals != 3 || trans.Observed != 3*time.Second {
			t.Fatalf("transition phase = %+v, want 3 intervals (4->5, 5->6, 12->13)", trans)
		}
	})

	// Counter reset at position 6 (second 7): seconds 1..10.
	// New two-sample baseline starts at position 6 (7s) -> StableAt is second 8.
	t.Run("counter reset at position 6 sets baseline to second 8", func(t *testing.T) {
		samples := make([]worldSample, 0, 10)
		for i := 0; i < 10; i++ {
			players := min(i+1, 6)
			if i >= 4 {
				players = 6
			}
			step := int64(i + 1)
			if i >= 6 {
				step = int64(i - 5) // resets from 6 to 1 at position 6, then 2, 3, 4
			}
			samples = append(samples, l17MakeSample(start.Add(time.Duration(i+1)*time.Second), players, 1, step, "1", "2"))
		}
		got := summarizeWorldLatency(samples, buildTimeline(start.Add(10*time.Second)), 6)
		wantStable := start.Add(8 * time.Second)
		if got.StableAt == nil || !got.StableAt.Equal(wantStable) {
			t.Fatalf("reset StableAt = %v, want %v (second 8)", got.StableAt, wantStable)
		}
		if got.LaunchBoundary == nil || got.LaunchBoundary.Intervals != 1 {
			t.Fatalf("launch boundary lost: %+v", got.LaunchBoundary)
		}
		if got.Unclassified != 2 { // launch boundary + counter reset (6s->7s)
			t.Fatalf("unclassified = %d, want 2", got.Unclassified)
		}
		if stable := got.Phases[phaseStable]; stable == nil || stable.Intervals != 2 || stable.Observed != 2*time.Second {
			t.Fatalf("stable phase = %+v, want 2 intervals / 2s", stable)
		}
	})

	// Non-increasing timestamp at position 6 restarts the baseline at position 6.
	t.Run("non-increasing time at position 6 restarts baseline", func(t *testing.T) {
		seconds := []int{1, 2, 3, 4, 5, 6, 6, 7, 8, 9}
		samples := make([]worldSample, 0, len(seconds))
		for i, sec := range seconds {
			players := min(i+1, 6)
			if i >= 4 {
				players = 6
			}
			samples = append(samples, l17MakeSample(start.Add(time.Duration(sec)*time.Second), players, 1, int64(i+1), "1", "2"))
		}
		got := summarizeWorldLatency(samples, buildTimeline(start.Add(9*time.Second)), 6)
		wantStable := start.Add(7 * time.Second)
		if got.StableAt == nil || !got.StableAt.Equal(wantStable) {
			t.Fatalf("non-increasing time StableAt = %v, want %v", got.StableAt, wantStable)
		}
		if stable := got.Phases[phaseStable]; stable == nil || stable.Intervals != 2 {
			t.Fatalf("stable phase = %+v, want 2 intervals", stable)
		}
	})

	// Channel-set change at position 6 restarts the baseline at position 6 (StableAt = second 8).
	t.Run("channel-set change at position 6 restarts baseline to second 8", func(t *testing.T) {
		samples := make([]worldSample, 0, 10)
		for i := 0; i < 10; i++ {
			players := min(i+1, 6)
			if i >= 4 {
				players = 6
			}
			channels := []string{"1", "2"}
			if i >= 6 {
				channels = []string{"1"}
			}
			samples = append(samples, l17MakeSample(start.Add(time.Duration(i+1)*time.Second), players, 1, int64(i+1), channels...))
		}
		got := summarizeWorldLatency(samples, buildTimeline(start.Add(10*time.Second)), 6)
		wantStable := start.Add(8 * time.Second)
		if got.StableAt == nil || !got.StableAt.Equal(wantStable) {
			t.Fatalf("channel-set change StableAt = %v, want %v (second 8)", got.StableAt, wantStable)
		}
		if stable := got.Phases[phaseStable]; stable == nil || stable.Intervals != 2 || len(stable.Channels) != 1 {
			t.Fatalf("stable phase = %+v, want 2 intervals on 1 channel", stable)
		}
	})

	// Population drop, poll failure, and epoch change still prevent false stabilization.
	for _, tc := range []struct {
		name   string
		mutate func([]worldSample)
	}{
		{"population drop at end", func(s []worldSample) { s[9].players = 5 }},
		{"poll failure at end", func(s []worldSample) { s[9].err = errors.New("timeout") }},
		{"epoch change at end", func(s []worldSample) { s[9].latency.Epoch = 2 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			samples := make([]worldSample, 0, 10)
			for i := 0; i < 10; i++ {
				players := min(i+1, 6)
				if i >= 4 {
					players = 6
				}
				samples = append(samples, l17MakeSample(start.Add(time.Duration(i+1)*time.Second), players, 1, int64(i+1), "1", "2"))
			}
			tc.mutate(samples)
			got := summarizeWorldLatency(samples, buildTimeline(start.Add(10*time.Second)), 6)
			if got.StableAt != nil || got.Phases[phaseStable] != nil {
				t.Fatalf("unexpected stable plateau for %s: %+v", tc.name, got)
			}
		})
	}
}

func TestL17ReviewDecodeWorldSampleInputs(t *testing.T) {
	t.Run("missing maxMicros for five handlers above 175000 microseconds", func(t *testing.T) {
		payload := l17BaseVarsPayload()
		hb := l17ZeroBuckets()
		hb[9] = 5 // bucket 9 is (175000, 200000] us
		ch := payload[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
		ch["1"].(map[string]any)["handler"] = map[string]any{"buckets": hb}

		if _, latency, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, payload))); err == nil {
			t.Fatalf("missing maxMicros accepted for handlers above 175000us: %+v", latency)
		}

		ch["1"].(map[string]any)["handler"] = map[string]any{"buckets": hb, "maxMicros": int64(180_000)}
		_, latency, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, payload)))
		if err != nil || latency.Channels["1"].Handler.Buckets[9] != 5 || latency.Channels["1"].Handler.MaxMicros != 180_000 {
			t.Fatalf("valid handlers above 175000us rejected: latency=%+v err=%v", latency, err)
		}
	})

	t.Run("null bucket element rejected", func(t *testing.T) {
		payload := l17BaseVarsPayload()
		buckets := make([]any, len(control.CommandLatencyBucketMicros))
		for i := range buckets {
			buckets[i] = 0
		}
		buckets[3] = nil
		ch := payload[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
		ch["1"].(map[string]any)["queueAge"] = map[string]any{"buckets": buckets, "maxMicros": int64(0)}

		if _, latency, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, payload))); err == nil {
			t.Fatalf("null bucket element accepted: %+v", latency)
		}
	})

	t.Run("malformed trailing input rejected", func(t *testing.T) {
		base := l17EncodeVars(t, l17BaseVarsPayload())
		for _, raw := range []string{
			base + " junk",
			base + " {}",
			base + " 123",
			base + ",",
		} {
			if _, latency, err := decodeWorldSample(strings.NewReader(raw)); err == nil {
				t.Fatalf("trailing input %q accepted: %+v", raw[len(base):], latency)
			}
		}
	})

	t.Run("whitespace unrelated expvar fields and 1 MiB cap", func(t *testing.T) {
		payload := l17BaseVarsPayload()
		payload["cmdline"] = []string{"./wyd-server", "-channel=1"}
		payload["memstats"] = map[string]any{"Alloc": 4096, "NumGC": 3}
		payload["world_panics_total"] = 0
		withUnrelated := "\n\t  " + l17EncodeVars(t, payload) + "  \r\n\t"
		players, latency, err := decodeWorldSample(strings.NewReader(withUnrelated))
		if err != nil || players != 12 || latency.Epoch != 7 {
			t.Fatalf("valid expvar with whitespace and unrelated fields rejected: players=%d latency=%+v err=%v", players, latency, err)
		}

		base := l17EncodeVars(t, l17BaseVarsPayload())
		exactCap := base + strings.Repeat(" ", worldSampleMaxBytes-len(base))
		if len(exactCap) != worldSampleMaxBytes {
			t.Fatalf("exact cap fixture len = %d, want %d", len(exactCap), worldSampleMaxBytes)
		}
		if _, _, err := decodeWorldSample(strings.NewReader(exactCap)); err != nil {
			t.Fatalf("exact 1 MiB input rejected: %v", err)
		}
		if _, _, err := decodeWorldSample(strings.NewReader(exactCap + " ")); err == nil {
			t.Fatal("oversized trailing whitespace beyond 1 MiB accepted")
		}

		oversizedPayload := l17BaseVarsPayload()
		oversizedPayload["padding"] = strings.Repeat("a", worldSampleMaxBytes)
		if _, _, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, oversizedPayload))); err == nil {
			t.Fatal("oversized expvar document beyond 1 MiB accepted")
		}
	})

	t.Run("excessive total overflows int64", func(t *testing.T) {
		cases := []struct {
			name string
			b0   int64
			b1   int64
		}{
			{name: "max plus one", b0: math.MaxInt64, b1: 1},
			{name: "two half-plus-one buckets", b0: math.MaxInt64/2 + 1, b1: math.MaxInt64/2 + 1},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				payload := l17BaseVarsPayload()
				b := l17ZeroBuckets()
				b[0], b[1] = tc.b0, tc.b1
				ch := payload[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
				ch["1"].(map[string]any)["queueAge"] = map[string]any{"buckets": b, "maxMicros": int64(2_000)}

				if _, latency, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, payload))); err == nil {
					t.Fatalf("overflowing bucket sum accepted by decodeWorldSample: %+v", latency)
				}
				var direct control.CommandLatencyReading
				direct.Buckets[0], direct.Buckets[1], direct.MaxMicros = tc.b0, tc.b1, 2_000
				if err := direct.Validate(); err == nil {
					t.Fatalf("overflowing bucket sum accepted by Validate: %+v", direct)
				}
			})
		}
	})

	t.Run("live concurrent snapshot maxMicros preceding bucket increment", func(t *testing.T) {
		payload := l17BaseVarsPayload()
		hb := l17ZeroBuckets()
		hb[0] = 4
		ch := payload[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
		ch["1"] = map[string]any{
			"queueAge": map[string]any{"buckets": l17ZeroBuckets(), "maxMicros": int64(225_000)},
			"handler":  map[string]any{"buckets": hb, "maxMicros": int64(190_000)},
		}

		_, latency, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, payload)))
		if err != nil {
			t.Fatalf("live concurrent snapshot rejected: %v", err)
		}
		if latency.Channels["1"].QueueAge.MaxMicros != 225_000 || latency.Channels["1"].Handler.MaxMicros != 190_000 {
			t.Fatalf("live concurrent snapshot maxMicros lost: %+v", latency.Channels["1"])
		}
	})
}

func TestL17ReviewHighCountPercentileNoOverflow(t *testing.T) {
	t.Run("exact MaxInt64 total across three buckets", func(t *testing.T) {
		payload := l17BaseVarsPayload()
		hb := l17ZeroBuckets()
		hb[0] = 5_000_000_000_000_000_000
		hb[5] = 4_000_000_000_000_000_000
		hb[9] = math.MaxInt64 - 9_000_000_000_000_000_000
		ch := payload[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
		ch["1"].(map[string]any)["handler"] = map[string]any{"buckets": hb, "maxMicros": int64(195_000)}

		_, latency, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, payload)))
		if err != nil {
			t.Fatalf("valid MaxInt64 total rejected: %v", err)
		}
		var dist LatencyDistribution
		dist.add(control.CommandLatencyReading{}, latency.Channels["1"].Handler)
		dist.quantiles()
		if dist.Count != math.MaxInt64 {
			t.Fatalf("count = %d, want %d", dist.Count, int64(math.MaxInt64))
		}
		if dist.P50UpperMicros == nil || *dist.P50UpperMicros != 1_000 ||
			dist.P95UpperMicros == nil || *dist.P95UpperMicros != 100_000 ||
			dist.P99UpperMicros == nil || *dist.P99UpperMicros != 195_000 ||
			dist.MaxUpperMicros == nil || *dist.MaxUpperMicros != 195_000 {
			t.Fatalf("unexpected MaxInt64 quantiles: %+v", dist)
		}
	})

	t.Run("high count remainder rounds up across bucket boundaries", func(t *testing.T) {
		payload := l17BaseVarsPayload()
		qb := l17ZeroBuckets()
		qb[0] = 500_000_000_000_000_000
		qb[3] = 450_000_000_000_000_000
		qb[7] = 40_000_000_000_000_000
		qb[len(qb)-1] = 10_000_000_000_000_001
		ch := payload[control.WorldCommandLatencyName].(map[string]any)["channels"].(map[string]any)
		ch["1"].(map[string]any)["queueAge"] = map[string]any{"buckets": qb, "maxMicros": int64(6_500_000)}

		_, latency, err := decodeWorldSample(strings.NewReader(l17EncodeVars(t, payload)))
		if err != nil {
			t.Fatalf("valid high-count histogram rejected: %v", err)
		}
		var dist LatencyDistribution
		dist.add(control.CommandLatencyReading{}, latency.Channels["1"].QueueAge)
		dist.quantiles()
		wantTotal := int64(1_000_000_000_000_000_001)
		if dist.Count != wantTotal {
			t.Fatalf("count = %d, want %d", dist.Count, wantTotal)
		}
		if dist.P50UpperMicros == nil || *dist.P50UpperMicros != 25_000 ||
			dist.P95UpperMicros == nil || *dist.P95UpperMicros != 150_000 ||
			dist.P99UpperMicros == nil || *dist.P99UpperMicros != 6_500_000 ||
			dist.MaxUpperMicros == nil || *dist.MaxUpperMicros != 6_500_000 {
			t.Fatalf("unexpected high-count quantiles: %+v", dist)
		}
	})
}

func TestL17ReviewValidLaunchBoundaryWithGapLater(t *testing.T) {
	start := time.Unix(500, 0).UTC()
	lastLaunch := start.Add(2500 * time.Millisecond)
	allEntered := start.Add(3500 * time.Millisecond)

	type step struct {
		sec     int
		players int
		q0      int64
		q7      int64
		q12     int64
		qMax    int64
		h0      int64
		h5      int64
		h12     int64
		hMax    int64
	}
	plan := []step{
		{sec: 1, players: 1, q0: 100, qMax: 500, h0: 100, hMax: 400},
		{sec: 2, players: 2, q0: 150, qMax: 600, h0: 150, hMax: 400},                                              // 1->2: rampUp
		{sec: 3, players: 3, q0: 170, q7: 10, qMax: 140_000, h0: 150, h5: 30, hMax: 90_000},                       // 2->3: launchBoundary
		{sec: 4, players: 4, q0: 210, q7: 10, qMax: 140_000, h0: 190, h5: 30, hMax: 90_000},                       // 3->4: peakTransition
		{sec: 5, players: 4, q0: 250, q7: 10, qMax: 140_000, h0: 230, h5: 30, hMax: 90_000},                       // 4->5: peakTransition
		{sec: 8, players: 4, q0: 250, q7: 10, q12: 500, qMax: 450_000, h0: 230, h5: 30, h12: 500, hMax: 450_000},  // 5->8: 3s gap (excluded)
		{sec: 9, players: 4, q0: 290, q7: 10, q12: 500, qMax: 450_000, h0: 270, h5: 30, h12: 500, hMax: 450_000},  // 8->9: peakTransition (new baseline)
		{sec: 10, players: 4, q0: 315, q7: 10, q12: 500, qMax: 450_000, h0: 295, h5: 30, h12: 500, hMax: 450_000}, // 9->10: stable
		{sec: 11, players: 4, q0: 340, q7: 10, q12: 500, qMax: 450_000, h0: 320, h5: 30, h12: 500, hMax: 450_000}, // 10->11: stable
	}

	samples := make([]worldSample, 0, len(plan))
	for _, s := range plan {
		at := start.Add(time.Duration(s.sec) * time.Second)
		var q, h control.CommandLatencyReading
		q.Buckets[0], q.Buckets[7], q.Buckets[12], q.MaxMicros = s.q0, s.q7, s.q12, s.qMax
		h.Buckets[0], h.Buckets[5], h.Buckets[12], h.MaxMicros = s.h0, s.h5, s.h12, s.hMax
		samples = append(samples, worldSample{
			from:    at.Add(-time.Millisecond),
			at:      at,
			players: s.players,
			latency: control.WorldCommandLatency{
				Epoch:             9,
				BucketUpperMicros: control.CommandLatencyBucketMicros,
				Channels:          map[string]control.ChannelLatencyReading{"1": {QueueAge: q, Handler: h}},
			},
		})
	}

	t.Run("gap later restarts stable plateau while isolating launch boundary", func(t *testing.T) {
		timeline := RunTimeline{
			StartedAt:        start,
			AllBotsStartedAt: &lastLaunch,
			TargetEnteredAt:  &allEntered,
			StoppedAt:        start.Add(11 * time.Second),
		}
		got := summarizeWorldLatency(samples, timeline, 4)
		if got.Phases[phaseLaunchBoundary] != nil {
			t.Fatalf("launchBoundary leaked into Phases map: %+v", got.Phases[phaseLaunchBoundary])
		}
		if got.Unclassified != 2 {
			t.Fatalf("unclassified = %d, want 2 (launch boundary + gap)", got.Unclassified)
		}
		wantStable := start.Add(9 * time.Second)
		if got.StableAt == nil || !got.StableAt.Equal(wantStable) {
			t.Fatalf("StableAt = %v, want %v", got.StableAt, wantStable)
		}

		lb := got.LaunchBoundary
		if lb == nil || lb.Intervals != 1 || lb.Observed != time.Second ||
			!lb.FirstAt.Equal(start.Add(2*time.Second)) || !lb.LastAt.Equal(start.Add(3*time.Second)) {
			t.Fatalf("unexpected LaunchBoundary window: %+v", lb)
		}
		if lb.QueueAge.Count != 30 || lb.QueueAge.Buckets[0] != 20 || lb.QueueAge.Buckets[7] != 10 ||
			lb.QueueAge.P50UpperMicros == nil || *lb.QueueAge.P50UpperMicros != 1_000 ||
			lb.QueueAge.P95UpperMicros == nil || *lb.QueueAge.P95UpperMicros != 140_000 ||
			lb.QueueAge.P99UpperMicros == nil || *lb.QueueAge.P99UpperMicros != 140_000 ||
			lb.QueueAge.MaxUpperMicros == nil || *lb.QueueAge.MaxUpperMicros != 140_000 {
			t.Fatalf("unexpected LaunchBoundary queueAge distribution: %+v", lb.QueueAge)
		}
		if lb.Handler.Count != 30 || lb.Handler.Buckets[5] != 30 ||
			lb.Handler.P99UpperMicros == nil || *lb.Handler.P99UpperMicros != 90_000 {
			t.Fatalf("unexpected LaunchBoundary handler distribution: %+v", lb.Handler)
		}

		ramp := got.Phases[phaseRamp]
		if ramp == nil || ramp.Intervals != 1 || ramp.QueueAge.Count != 50 ||
			ramp.QueueAge.MaxUpperMicros == nil || *ramp.QueueAge.MaxUpperMicros != 600 {
			t.Fatalf("unexpected rampUp phase: %+v", ramp)
		}
		trans := got.Phases[phaseTransition]
		if trans == nil || trans.Intervals != 3 || trans.QueueAge.Count != 120 || trans.QueueAge.Buckets[12] != 0 {
			t.Fatalf("unexpected peakTransition phase (gap must be excluded): %+v", trans)
		}
		stable := got.Phases[phaseStable]
		if stable == nil || stable.Intervals != 2 || stable.QueueAge.Count != 50 ||
			stable.QueueAge.Buckets[12] != 0 ||
			stable.QueueAge.P99UpperMicros == nil || *stable.QueueAge.P99UpperMicros != 1_000 {
			t.Fatalf("unexpected stable phase: %+v", stable)
		}
	})

	t.Run("gap before stop prevents stabilization without losing launch boundary", func(t *testing.T) {
		timeline := RunTimeline{
			StartedAt:        start,
			AllBotsStartedAt: &lastLaunch,
			TargetEnteredAt:  &allEntered,
			StoppedAt:        start.Add(8 * time.Second),
		}
		got := summarizeWorldLatency(samples[:6], timeline, 4)
		if got.StableAt != nil || got.Phases[phaseStable] != nil {
			t.Fatalf("unexpected stabilization after terminal gap: %+v", got)
		}
		if got.Unclassified != 2 {
			t.Fatalf("unclassified = %d, want 2", got.Unclassified)
		}
		if got.LaunchBoundary == nil || got.LaunchBoundary.Intervals != 1 ||
			got.LaunchBoundary.QueueAge.Count != 30 ||
			got.LaunchBoundary.QueueAge.P95UpperMicros == nil || *got.LaunchBoundary.QueueAge.P95UpperMicros != 140_000 {
			t.Fatalf("LaunchBoundary lost or corrupted when gap stops stabilization: %+v", got.LaunchBoundary)
		}
	})
}
