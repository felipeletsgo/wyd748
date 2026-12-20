package loadtest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"time"

	"wydgo/internal/control"
)

const (
	worldSampleInterval = time.Second
	worldMaxSampleGap   = 2 * worldSampleInterval
	worldSampleMaxBytes = 1 << 20
)

const (
	phaseRamp           = "rampUp"
	phaseTransition     = "peakTransition"
	phaseStable         = "stable"
	phaseLaunchBoundary = "launchBoundary"
)

type WorldLatencyReport struct {
	BucketUpperMicros [len(control.CommandLatencyBucketMicros)]int64 `json:"bucketUpperMicros"`
	SampleInterval    time.Duration                                  `json:"sampleIntervalNs"`
	StableAt          *time.Time                                     `json:"stableAt,omitempty"`
	Unclassified      int                                            `json:"unclassifiedIntervals"`
	InvalidSamples    int                                            `json:"invalidSamples"`
	LastSampleError   string                                         `json:"lastSampleError,omitempty"`
	Phases            map[string]*WorldLatencyPhase                  `json:"phases"`
	LaunchBoundary    *WorldLatencyPhase                             `json:"launchBoundary,omitempty"`
}

type WorldLatencyPhase struct {
	Intervals int                             `json:"intervals"`
	Observed  time.Duration                   `json:"observedNs"`
	FirstAt   time.Time                       `json:"firstAt"`
	LastAt    time.Time                       `json:"lastAt"`
	QueueAge  LatencyDistribution             `json:"queueAge"`
	Handler   LatencyDistribution             `json:"handler"`
	Channels  map[string]*ChannelLatencyPhase `json:"channels"`
}

type ChannelLatencyPhase struct {
	QueueAge LatencyDistribution `json:"queueAge"`
	Handler  LatencyDistribution `json:"handler"`
}

type LatencyDistribution struct {
	Count          int64                                          `json:"count"`
	Buckets        [len(control.CommandLatencyBucketMicros)]int64 `json:"buckets"`
	P50UpperMicros *int64                                         `json:"p50UpperMicros,omitempty"`
	P95UpperMicros *int64                                         `json:"p95UpperMicros,omitempty"`
	P99UpperMicros *int64                                         `json:"p99UpperMicros,omitempty"`
	MaxUpperMicros *int64                                         `json:"maxUpperMicros,omitempty"`
}

type worldSample struct {
	from, at time.Time
	players  int
	latency  control.WorldCommandLatency
	err      error
}

func ValidateWorldDebugAddress(address string) error {
	if addr, err := netip.ParseAddrPort(address); err != nil || !addr.Addr().IsLoopback() || addr.Port() == 0 {
		return fmt.Errorf("world-debug requires a literal loopback IP and port")
	}
	return nil
}

// CollectWorldLatency leaves bot scheduling to run. Poll only the isolated
// server, and retain invalid polls so they cannot bridge a population gap.
func CollectWorldLatency(address string, target int, run func() RunReport) RunReport {
	client := &http.Client{
		Timeout:       750 * time.Millisecond,
		Transport:     &http.Transport{},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	defer client.CloseIdleConnections()
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	url := "http://" + address + "/debug/vars"
	samples := []worldSample{readWorldSample(ctx, client, url)}
	done := make(chan []worldSample, 1)
	go func() {
		ticker := time.NewTicker(worldSampleInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				done <- samples
				return
			case <-ticker.C:
				sample := readWorldSample(ctx, client, url)
				if ctx.Err() == nil {
					samples = append(samples, sample)
				}
			}
		}
	}()
	report := run()
	stop()
	latency := summarizeWorldLatency(<-done, report.Timeline, target)
	report.WorldLatency = &latency
	return report
}

func readWorldSample(ctx context.Context, client *http.Client, url string) (sample worldSample) {
	sample.from = time.Now().UTC()
	defer func() { sample.at = time.Now().UTC() }()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		sample.err = err
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		sample.err = err
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		sample.err = fmt.Errorf("debug/vars returned HTTP %d", resp.StatusCode)
		return
	}
	players, latency, err := decodeWorldSample(resp.Body)
	if err != nil {
		sample.err = err
		return
	}
	sample.players, sample.latency = players, latency
	return
}

func decodeWorldSample(r io.Reader) (int, control.WorldCommandLatency, error) {
	data, err := io.ReadAll(io.LimitReader(r, worldSampleMaxBytes+1))
	if err != nil {
		return 0, control.WorldCommandLatency{}, err
	}
	if len(data) > worldSampleMaxBytes {
		return 0, control.WorldCommandLatency{}, fmt.Errorf("debug/vars exceeds %d bytes", worldSampleMaxBytes)
	}
	var state struct {
		Players *int                         `json:"world_active_players"`
		Latency *control.WorldCommandLatency `json:"world_command_latency_v2"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return 0, control.WorldCommandLatency{}, err
	}
	if state.Players == nil || *state.Players < 0 || state.Latency == nil {
		return 0, control.WorldCommandLatency{}, fmt.Errorf("debug/vars is missing compatible World command latency metrics")
	}
	return *state.Players, *state.Latency, nil
}

func summarizeWorldLatency(samples []worldSample, timeline RunTimeline, target int) WorldLatencyReport {
	out := WorldLatencyReport{
		BucketUpperMicros: control.CommandLatencyBucketMicros, SampleInterval: worldSampleInterval,
		Phases: make(map[string]*WorldLatencyPhase, 3),
	}
	// Stabilization requires a whole observed interval at target after every
	// bot entered. Use the final uninterrupted full-population window.
	stable := -1
	for i := len(samples) - 1; i >= 0; i-- {
		sample := samples[i]
		if sample.at.After(timeline.StoppedAt) {
			continue // Ignore socket teardown.
		}
		if timeline.TargetEnteredAt == nil || sample.from.Before(*timeline.TargetEnteredAt) ||
			sample.err != nil || sample.players != target {
			break
		}
		if stable >= 0 && !samplesContinuous(sample, samples[stable]) {
			break
		}
		if stable >= 0 {
			at := samples[stable].at
			out.StableAt = &at
		}
		stable = i
	}
	for i, sample := range samples {
		if sample.err != nil {
			out.InvalidSamples++
			out.LastSampleError = sample.err.Error()
		}
		if i == 0 {
			continue
		}
		before := samples[i-1]
		phase := latencyPhase(before, sample, timeline, out.StableAt)
		if phase == "" {
			out.Unclassified++
			continue
		}
		appendLatencyInterval(out.Phases, phase, before, sample)
		if phase == phaseLaunchBoundary {
			out.Unclassified++
		}
	}
	for _, phase := range out.Phases {
		phase.QueueAge.quantiles()
		phase.Handler.quantiles()
		for _, channel := range phase.Channels {
			channel.QueueAge.quantiles()
			channel.Handler.quantiles()
		}
	}
	out.LaunchBoundary = out.Phases[phaseLaunchBoundary]
	delete(out.Phases, phaseLaunchBoundary)
	return out
}

func samplesContinuous(before, after worldSample) bool {
	if before.err != nil || after.err != nil {
		return false
	}
	gap := after.at.Sub(before.at)
	if gap <= 0 || gap >= worldMaxSampleGap {
		return false
	}
	if !before.from.IsZero() && !after.from.IsZero() {
		fromGap := after.from.Sub(before.from)
		if fromGap <= 0 || fromGap >= worldMaxSampleGap {
			return false
		}
	}
	if before.latency.Epoch != after.latency.Epoch {
		return false
	}
	if len(before.latency.Channels) == 0 || len(before.latency.Channels) != len(after.latency.Channels) {
		return false
	}
	for id, current := range after.latency.Channels {
		previous, ok := before.latency.Channels[id]
		if !ok || !latencyMonotonic(previous.QueueAge, current.QueueAge) ||
			!latencyMonotonic(previous.Handler, current.Handler) {
			return false
		}
	}
	return true
}

func latencyPhase(before, after worldSample, timeline RunTimeline, stableAt *time.Time) string {
	if !samplesContinuous(before, after) || before.from.Before(timeline.StartedAt) ||
		after.at.After(timeline.StoppedAt) {
		return ""
	}
	if timeline.AllBotsStartedAt == nil || !after.at.After(*timeline.AllBotsStartedAt) {
		return phaseRamp
	}
	if before.from.Before(*timeline.AllBotsStartedAt) {
		return phaseLaunchBoundary // Report separately from both phases.
	}
	if stableAt == nil || !after.at.After(*stableAt) {
		return phaseTransition
	}
	// StableAt is the end of a scrape. Its own captured counts are the
	// stable baseline, with all of that scrape inside the confirmed plateau.
	if before.at.Before(*stableAt) {
		return ""
	}
	return phaseStable
}

func addLatencyInterval(phases map[string]*WorldLatencyPhase, name string, before, after worldSample) bool {
	if !samplesContinuous(before, after) {
		return false
	}
	appendLatencyInterval(phases, name, before, after)
	return true
}

func appendLatencyInterval(phases map[string]*WorldLatencyPhase, name string, before, after worldSample) {
	phase := phases[name]
	if phase == nil {
		phase = &WorldLatencyPhase{FirstAt: before.at, Channels: make(map[string]*ChannelLatencyPhase)}
		phases[name] = phase
	}
	phase.Intervals++
	phase.Observed += after.at.Sub(before.at)
	phase.LastAt = after.at
	for id, current := range after.latency.Channels {
		channel := phase.Channels[id]
		if channel == nil {
			channel = &ChannelLatencyPhase{}
			phase.Channels[id] = channel
		}
		previous := before.latency.Channels[id]
		channel.QueueAge.add(previous.QueueAge, current.QueueAge)
		channel.Handler.add(previous.Handler, current.Handler)
		phase.QueueAge.add(previous.QueueAge, current.QueueAge)
		phase.Handler.add(previous.Handler, current.Handler)
	}
}

func latencyMonotonic(previous, current control.CommandLatencyReading) bool {
	if previous.Validate() != nil || current.Validate() != nil {
		return false
	}
	for i, count := range current.Buckets {
		if count < previous.Buckets[i] {
			return false
		}
	}
	return current.MaxMicros >= previous.MaxMicros
}

func (d *LatencyDistribution) add(previous, current control.CommandLatencyReading) {
	for i, count := range current.Buckets {
		delta := count - previous.Buckets[i]
		if delta == 0 {
			continue
		}
		d.Count += delta
		d.Buckets[i] += delta
		bound := current.MaxMicros
		if upper := control.CommandLatencyBucketMicros[i]; upper != 0 {
			bound = min(bound, upper)
		}
		if d.MaxUpperMicros == nil || bound > *d.MaxUpperMicros {
			d.MaxUpperMicros = &bound
		}
	}
}

func (d *LatencyDistribution) quantiles() {
	if d.Count <= 0 || d.MaxUpperMicros == nil {
		return
	}
	bound := func(percent int64) *int64 {
		rank := (d.Count/100)*percent + ((d.Count%100)*percent+99)/100
		for i, count := range d.Buckets {
			rank -= count
			if rank <= 0 {
				upper := control.CommandLatencyBucketMicros[i]
				if upper == 0 {
					maxUpper := *d.MaxUpperMicros
					return &maxUpper
				}
				upper = min(upper, *d.MaxUpperMicros)
				return &upper
			}
		}
		return nil
	}
	d.P50UpperMicros, d.P95UpperMicros, d.P99UpperMicros = bound(50), bound(95), bound(99)
}
