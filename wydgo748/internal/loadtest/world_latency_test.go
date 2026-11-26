package loadtest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"wydgo/internal/control"
)

func TestWorldLatencyUsesMeasuredLaunchEntryAndPopulation(t *testing.T) {
	start := time.Unix(100, 0).UTC()
	lastLaunch, allEntered := start.Add(3500*time.Millisecond), start.Add(5500*time.Millisecond)
	timeline := RunTimeline{StartedAt: start, AllBotsStartedAt: &lastLaunch,
		TargetEnteredAt: &allEntered, StoppedAt: start.Add(9 * time.Second)}
	samples := make([]worldSample, 0, 9)
	for i := 1; i <= 9; i++ {
		at := start.Add(time.Duration(i) * time.Second)
		sample := worldSample{from: at.Add(-time.Millisecond), at: at, players: min(i, 6)}
		sample.latency.Epoch = 1
		var queue, handler control.CommandLatencyReading
		queue.Buckets[0], queue.Buckets[9], queue.Buckets[20] = int64(i*94), int64(i*5), int64(i)
		queue.MaxMicros = 6_200_000
		handler.Buckets[0], handler.MaxMicros = int64(i*100), 510
		reading := control.ChannelLatencyReading{QueueAge: queue, Handler: handler}
		sample.latency.Channels = map[string]control.ChannelLatencyReading{"1": reading, "2": reading}
		samples = append(samples, sample)
	}
	got := summarizeWorldLatency(samples, timeline, 6)
	if got.StableAt == nil || !got.StableAt.Equal(samples[6].at) || got.Unclassified != 1 {
		t.Fatalf("unexpected observation boundaries: %+v", got)
	}
	if boundary := got.LaunchBoundary; boundary == nil || boundary.Intervals != 1 || boundary.QueueAge.Count != 200 {
		t.Fatalf("lost observations straddling the launch: %+v", boundary)
	}
	for name, want := range map[string]int{phaseRamp: 2, phaseTransition: 3, phaseStable: 2} {
		phase := got.Phases[name]
		if phase == nil || phase.Intervals != want || phase.Observed != time.Duration(want)*time.Second {
			t.Fatalf("phase %s = %+v, want %d intervals", name, phase, want)
		}
		if phase.QueueAge.Count != int64(want*200) || phase.Handler.Count != phase.QueueAge.Count ||
			phase.Channels["2"].QueueAge.Count != phase.QueueAge.Count/2 {
			t.Fatalf("lost phase or channel totals: %+v", phase)
		}
		age, handler := phase.QueueAge, phase.Handler
		if *age.P50UpperMicros != 1000 || *age.P95UpperMicros != 200000 || *age.P99UpperMicros != 200000 ||
			*age.MaxUpperMicros != 6_200_000 || *handler.P99UpperMicros != 510 {
			t.Fatalf("incorrect histogram bounds: queue=%+v handler=%+v", age, handler)
		}
	}

	for _, test := range []struct {
		name   string
		mutate func()
	}{
		{"population lost", func() { samples[8].players = 5 }},
		{"poll failed", func() { samples[8].err = errors.New("poll failure") }},
		{"process restarted", func() { samples[8].latency.Epoch = 2 }},
		{"target never entered", func() { timeline.TargetEnteredAt = nil }},
	} {
		t.Run(test.name, func(t *testing.T) {
			original, timeBefore := samples[8], timeline
			defer func() { samples[8], timeline = original, timeBefore }()
			test.mutate()
			got := summarizeWorldLatency(samples, timeline, 6)
			if got.StableAt != nil || got.Phases[phaseStable] != nil {
				t.Fatalf("invalid final plateau: %+v", got)
			}
		})
	}
}

func TestWorldLatencySkipsCounterResetAndOverflowHasUpperBound(t *testing.T) {
	var overflow control.CommandLatencyReading
	overflow.Buckets[len(overflow.Buckets)-1], overflow.MaxMicros = 1, 7_777_777
	var result LatencyDistribution
	result.add(control.CommandLatencyReading{}, overflow)
	result.quantiles()
	if *result.P99UpperMicros != 7_777_777 || *result.MaxUpperMicros != 7_777_777 {
		t.Fatal("overflow lost the recorded maximum bound")
	}
	reference := worldSample{}
	reference.latency.Channels = map[string]control.ChannelLatencyReading{"1": {QueueAge: overflow}}
	reset := worldSample{}
	reset.latency.Channels = map[string]control.ChannelLatencyReading{"1": {}}
	phases := make(map[string]*WorldLatencyPhase)
	if addLatencyInterval(phases, phaseStable, reference, reset) || len(phases) != 0 {
		t.Fatal("a reset must not contribute any observations")
	}
}

func TestWorldLatencyReadsOptInLoopbackSnapshot(t *testing.T) {
	for _, address := range []string{"0.0.0.0:6060", "example.net:6060", "127.0.0.1:0"} {
		if ValidateWorldDebugAddress(address) == nil {
			t.Fatalf("accepted invalid diagnostics address %q", address)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/debug/vars" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"world_active_players": 17, control.WorldCommandLatencyName: control.WorldCommandLatency{
				Epoch: 3, BucketUpperMicros: control.CommandLatencyBucketMicros,
				Channels: map[string]control.ChannelLatencyReading{"1": {}},
			},
		})
	}))
	defer server.Close()
	if err := ValidateWorldDebugAddress(server.Listener.Addr().String()); err != nil {
		t.Fatal(err)
	}
	got := readWorldSample(context.Background(), server.Client(), server.URL+"/debug/vars")
	if got.err != nil || got.players != 17 || got.latency.Epoch != 3 || got.at.Before(got.from) {
		t.Fatalf("invalid snapshot: %+v", got)
	}
}
