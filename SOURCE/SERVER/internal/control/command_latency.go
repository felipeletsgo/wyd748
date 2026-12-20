package control

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
)

const WorldCommandLatencyName = "world_command_latency_v2"

// Buckets count disjoint intervals since boot. The last bucket has no upper
// bound. Keep this schema separate from the legacy staff metrics.
var CommandLatencyBucketMicros = [...]int64{
	1000, 5000, 10000, 25000, 50000, 100000,
	125000, 150000, 175000, 200000, 225000, 250000,
	500000, 750000, 1000000,
	1250000, 1500000, 2000000, 3000000, 5000000, 0,
}

type CommandLatencyReading struct {
	Buckets   [len(CommandLatencyBucketMicros)]int64 `json:"buckets"`
	MaxMicros int64                                  `json:"maxMicros"`
}

type ChannelLatencyReading struct {
	QueueAge CommandLatencyReading `json:"queueAge"`
	Handler  CommandLatencyReading `json:"handler"`
}

type WorldCommandLatency struct {
	Epoch             int64                                  `json:"epoch"`
	BucketUpperMicros [len(CommandLatencyBucketMicros)]int64 `json:"bucketUpperMicros"`
	Channels          map[string]ChannelLatencyReading       `json:"channels"`
}

// Validate reports whether a histogram reading satisfies count and upper-bound
// invariants against CommandLatencyBucketMicros.
func (r CommandLatencyReading) Validate() error {
	if r.MaxMicros < 0 {
		return fmt.Errorf("negative maxMicros %d", r.MaxMicros)
	}
	highestNonZero := -1
	var total int64
	for i, count := range r.Buckets {
		if count < 0 {
			return fmt.Errorf("negative bucket %d count %d", i, count)
		}
		if count > math.MaxInt64-total {
			return fmt.Errorf("bucket %d count %d overflows total", i, count)
		}
		total += count
		if count > 0 {
			highestNonZero = i
		}
	}
	if highestNonZero > 0 {
		lower := CommandLatencyBucketMicros[highestNonZero-1]
		if r.MaxMicros <= lower {
			return fmt.Errorf("maxMicros %d does not exceed bucket %d lower bound %d", r.MaxMicros, highestNonZero, lower)
		}
	}
	return nil
}

// Validate reports whether both histograms of a channel reading are valid.
func (c ChannelLatencyReading) Validate() error {
	if err := c.QueueAge.Validate(); err != nil {
		return fmt.Errorf("queueAge: %w", err)
	}
	if err := c.Handler.Validate(); err != nil {
		return fmt.Errorf("handler: %w", err)
	}
	return nil
}

// Validate reports whether the complete world command latency snapshot matches
// the fixed bucket schema and channel histogram invariants.
func (w WorldCommandLatency) Validate() error {
	if w.Epoch <= 0 {
		return fmt.Errorf("non-positive epoch %d", w.Epoch)
	}
	if w.BucketUpperMicros != CommandLatencyBucketMicros {
		return fmt.Errorf("incompatible bucketUpperMicros")
	}
	if len(w.Channels) == 0 {
		return fmt.Errorf("missing channels")
	}
	for id, ch := range w.Channels {
		if id == "" {
			return fmt.Errorf("empty channel key")
		}
		if err := ch.Validate(); err != nil {
			return fmt.Errorf("channel %q: %w", id, err)
		}
	}
	return nil
}

// UnmarshalJSON validates the exact bucket array shape and histogram invariants
// before converting into the fixed-length array representation.
func (r *CommandLatencyReading) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return fmt.Errorf("null command latency reading")
	}
	var raw struct {
		Buckets   []*int64 `json:"buckets"`
		MaxMicros *int64   `json:"maxMicros"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.Buckets == nil || len(raw.Buckets) != len(CommandLatencyBucketMicros) {
		return fmt.Errorf("expected %d buckets, got %d", len(CommandLatencyBucketMicros), len(raw.Buckets))
	}
	if raw.MaxMicros == nil {
		return fmt.Errorf("missing maxMicros")
	}
	candidate := CommandLatencyReading{MaxMicros: *raw.MaxMicros}
	for i, count := range raw.Buckets {
		if count == nil {
			return fmt.Errorf("null bucket %d", i)
		}
		candidate.Buckets[i] = *count
	}
	if err := candidate.Validate(); err != nil {
		return err
	}
	*r = candidate
	return nil
}

// UnmarshalJSON requires both queueAge and handler histograms to be present and valid.
func (c *ChannelLatencyReading) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return fmt.Errorf("null channel latency reading")
	}
	var raw struct {
		QueueAge *CommandLatencyReading `json:"queueAge"`
		Handler  *CommandLatencyReading `json:"handler"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.QueueAge == nil || raw.Handler == nil {
		return fmt.Errorf("missing queueAge or handler histogram")
	}
	*c = ChannelLatencyReading{QueueAge: *raw.QueueAge, Handler: *raw.Handler}
	return nil
}

// UnmarshalJSON validates the complete snapshot shape, bucket bounds and every
// channel histogram before converting into fixed arrays.
func (w *WorldCommandLatency) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return fmt.Errorf("null world command latency snapshot")
	}
	var raw struct {
		Epoch             *int64                            `json:"epoch"`
		BucketUpperMicros []*int64                          `json:"bucketUpperMicros"`
		Channels          map[string]*ChannelLatencyReading `json:"channels"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.Epoch == nil {
		return fmt.Errorf("missing epoch")
	}
	if *raw.Epoch <= 0 {
		return fmt.Errorf("non-positive epoch %d", *raw.Epoch)
	}
	if raw.BucketUpperMicros == nil || len(raw.BucketUpperMicros) != len(CommandLatencyBucketMicros) {
		return fmt.Errorf("expected %d bucketUpperMicros, got %d", len(CommandLatencyBucketMicros), len(raw.BucketUpperMicros))
	}
	if len(raw.Channels) == 0 {
		return fmt.Errorf("missing channels")
	}
	candidate := WorldCommandLatency{
		Epoch:    *raw.Epoch,
		Channels: make(map[string]ChannelLatencyReading, len(raw.Channels)),
	}
	for i, upper := range raw.BucketUpperMicros {
		if upper == nil {
			return fmt.Errorf("null bucketUpperMicros %d", i)
		}
		candidate.BucketUpperMicros[i] = *upper
	}
	if candidate.BucketUpperMicros != CommandLatencyBucketMicros {
		return fmt.Errorf("incompatible bucketUpperMicros")
	}
	for id, ch := range raw.Channels {
		if id == "" || ch == nil {
			return fmt.Errorf("invalid channel entry %q", id)
		}
		candidate.Channels[id] = *ch
	}
	*w = candidate
	return nil
}
