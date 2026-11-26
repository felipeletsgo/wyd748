package control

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
