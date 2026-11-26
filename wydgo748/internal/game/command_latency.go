package game

import (
	"strconv"
	"sync/atomic"
	"time"

	"wydgo/internal/control"
)

type commandLatency struct {
	buckets [len(control.CommandLatencyBucketMicros)]atomic.Int64
	max     atomic.Int64
}

func (m *commandLatency) record(d time.Duration) {
	d = max(d, 0)
	m.observe(d, durationBucketIndex(d))
}

func refinedCommandBucket(duration time.Duration, legacy int) int {
	if legacy < 6 { // The first six intervals have the same bounds.
		return legacy
	}
	first := [...]int{6, 12, 15}
	for i := first[legacy-6]; i < len(control.CommandLatencyBucketMicros)-1; i++ {
		if duration <= time.Duration(control.CommandLatencyBucketMicros[i])*time.Microsecond {
			return i
		}
	}
	return len(control.CommandLatencyBucketMicros) - 1
}

func (m *commandLatency) observe(duration time.Duration, legacy int) {
	nanos := int64(duration)
	for prev := m.max.Load(); nanos > prev; prev = m.max.Load() {
		if m.max.CompareAndSwap(prev, nanos) {
			break
		}
	}
	// Publish the maximum before the count, so a concurrent reading has
	// an upper bound for every observation it counted.
	m.buckets[refinedCommandBucket(duration, legacy)].Add(1)
}

func (m *commandLatency) read() (reading control.CommandLatencyReading) {
	for i := range m.buckets {
		reading.Buckets[i] = m.buckets[i].Load()
	}
	maximum := time.Duration(m.max.Load())
	reading.MaxMicros = maximum.Microseconds()
	if maximum%time.Microsecond != 0 {
		reading.MaxMicros++
	}
	return reading
}

func (m *commandLatency) readLegacy() (out [len(control.DurationBucketLabels)]int64) {
	for i, bound := range control.CommandLatencyBucketMicros {
		bucket := len(out) - 1
		if bound > 0 {
			bucket = durationBucketIndex(time.Duration(bound) * time.Microsecond)
		}
		out[bucket] += m.buckets[i].Load()
	}
	return out
}

var commandLatencyEpoch = time.Now().UnixNano()

func readCommandLatency() any {
	channelMetricsRegistry.Lock()
	defer channelMetricsRegistry.Unlock()
	reading := control.WorldCommandLatency{
		Epoch: commandLatencyEpoch, BucketUpperMicros: control.CommandLatencyBucketMicros,
		Channels: make(map[string]control.ChannelLatencyReading, len(channelMetricsRegistry.channels)),
	}
	for channel, metrics := range channelMetricsRegistry.channels {
		reading.Channels[strconv.Itoa(int(channel))] = control.ChannelLatencyReading{
			QueueAge: metrics.queueAge.read(), Handler: metrics.command.read(),
		}
	}
	return reading
}
