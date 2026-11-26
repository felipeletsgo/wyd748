package control

import (
	"math"
	"testing"
)

func TestBucketQuantileAndBucketP99FallbackBounds(t *testing.T) {
	bounds := []int64{25, 50, 75, 100}
	if got := bucketQuantile([]int64{5, 5, 5, 5}, []int64{5, 5, 5, 5}, bounds); got != 0 {
		t.Fatalf("bucketQuantile without observations = %d, want 0", got)
	}
	if got := bucketQuantile([]int64{0, 0, 0, 0}, []int64{98, 0, 2, 0}, bounds); got != 75 {
		t.Fatalf("bucketQuantile P99 = %d, want 75", got)
	}

	// Cumulative int64 wraparound keeps intermediate seen sums negative while
	// threshold wraps positive, exercising the final defensive fallback return.
	prevSlice := []int64{0, 0, 0, 0}
	currSlice := []int64{1, math.MaxInt64, 100_000_000_000_000_000, 0}
	if got := bucketQuantile(prevSlice, currSlice, bounds); got != 100 {
		t.Fatalf("bucketQuantile fallback bound = %d, want 100", got)
	}

	var prevBuckets, currBuckets [len(DurationBucketLabels)]int64
	if got := BucketP99(prevBuckets, currBuckets); got != 0 {
		t.Fatalf("BucketP99 without observations = %d, want 0", got)
	}
	currBuckets[0] = 1
	currBuckets[1] = math.MaxInt64
	currBuckets[2] = 100_000_000_000_000_000
	if got := BucketP99(prevBuckets, currBuckets); got != OverflowMicros {
		t.Fatalf("BucketP99 fallback bound = %d, want %d", got, OverflowMicros)
	}
}
