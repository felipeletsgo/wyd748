package webadmin

import (
	"time"

	"wydgo/internal/control"
)

// The functions in this file call the production functions with the default
// clock, random source or scope. Only tests use them.

// window returns the points newer than since, oldest first, merged into at
// most metricsMaxPoints groups: peaks and gauges keep the group maximum,
// interval counts are summed and rates/means are averaged.
func (s *metricsSampler) window(since time.Time) []control.MetricsPoint {
	points, _ := s.windowWithAggregation(since)
	return points
}
