package game

import (
	"sync"
	"testing"
	"time"

	"wydgo/internal/control"
)

func TestRefinedCommandLatencyKeepsLegacyBuckets(t *testing.T) {
	var latency commandLatency
	var expectedLegacy [len(control.DurationBucketLabels)]int64
	var expected [len(control.CommandLatencyBucketMicros)]int64
	for i, bound := range control.CommandLatencyBucketMicros {
		if bound == 0 {
			break
		}
		limit := time.Duration(bound) * time.Microsecond
		for _, observation := range []struct {
			duration time.Duration
			bucket   int
		}{{limit, i}, {limit + time.Nanosecond, i + 1}} {
			legacy := durationBucketIndex(observation.duration)
			if actual := refinedCommandBucket(observation.duration, legacy); actual != observation.bucket {
				t.Fatalf("%v went to %d, want %d", observation.duration, actual, observation.bucket)
			}
			expected[observation.bucket]++
			expectedLegacy[legacy]++
			latency.observe(observation.duration, legacy)
		}
	}
	got := latency.read()
	if got.Buckets != expected || latency.readLegacy() != expectedLegacy || got.MaxMicros != 5_000_001 {
		t.Fatalf("incorrect buckets or maximum: %+v; legacy=%v", got, latency.readLegacy())
	}
}

func TestRefinedCommandLatencyConcurrentReaders(t *testing.T) {
	const writers, samples = 4, 2000
	var latency commandLatency
	var wg sync.WaitGroup
	for writer := 1; writer <= writers; writer++ {
		wg.Go(func() {
			duration := time.Duration(writer) * time.Second
			bucket := durationBucketIndex(duration)
			for range samples {
				latency.observe(duration, bucket)
			}
		})
	}
	var last control.CommandLatencyReading
	for range samples {
		got := latency.read()
		for i, count := range got.Buckets {
			bound := control.CommandLatencyBucketMicros[i]
			if count < last.Buckets[i] || (i > 0 && count > 0 &&
				bound != 0 && got.MaxMicros <= control.CommandLatencyBucketMicros[i-1]) {
				t.Fatalf("invalid concurrent reading: %+v", got)
			}
		}
		if got.MaxMicros < last.MaxMicros {
			t.Fatal("maximum decreased")
		}
		last = got
	}
	wg.Wait()
	got := latency.read()
	var total int64
	for _, count := range got.Buckets {
		total += count
	}
	if total != writers*samples || got.MaxMicros != writers*1_000_000 {
		t.Fatalf("lost observations: count=%d maximum=%d", total, got.MaxMicros)
	}
}
