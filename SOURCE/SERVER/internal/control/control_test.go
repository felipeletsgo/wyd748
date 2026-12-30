package control

import (
	"expvar"
	"strings"
	"testing"
	"time"
)

func TestProcessDiagnosticsReadTheProcessMetrics(t *testing.T) {
	setExpvarInt("postgres_async_queue_depth", 7)
	setExpvarInt("postgres_async_failures_total", 8)
	setExpvarInt("world_panics_total", 9)
	asOf := time.Now().UTC().Add(-time.Minute)
	got := WithProcessDiagnostics(Overview{AsOf: asOf}, asOf)
	d := got.Diagnostics
	if !got.AsOf.Equal(asOf) || got.UptimeSeconds < 60 || d.Version != 1 || d.AsOf.IsZero() ||
		d.PostgresQueueDepth != 7 || d.PersistenceFailures != 8 || d.Panics != 9 {
		t.Fatalf("diagnostics contract: %+v", got)
	}
}

func setExpvarInt(name string, value int64) {
	v := expvar.Get(name)
	metric, ok := v.(*expvar.Int)
	if !ok {
		metric = expvar.NewInt(name)
	}
	metric.Set(value)
}

func TestAddressAndQueryRejections(t *testing.T) {
	for _, addr := range []string{"127.0.0.1", "127.0.0.1:nope", "127.0.0.1:65536", "0.0.0.0:8081", "localhost:8081", "192.168.1.2:8081", "127.0.0.1:0"} {
		if LoopbackAddress(addr) == nil {
			t.Fatal(addr)
		}
	}
	for _, addr := range []string{"127.0.0.1:8081", "[::1]:8081"} {
		if err := LoopbackAddress(addr); err != nil {
			t.Fatalf("valid loopback %q rejected: %v", addr, err)
		}
	}
	for _, offset := range []string{"invalid", "-1", "10001"} {
		if _, err := ParseQuery(map[string][]string{"offset": {offset}}); err == nil {
			t.Fatalf("invalid offset %q accepted", offset)
		}
	}
	if got, err := ParseQuery(map[string][]string{"offset": {"10000"}}); err != nil || got.Offset != 10000 {
		t.Fatalf("maximum offset=%+v error=%v", got, err)
	}
	if _, err := ParseQuery(map[string][]string{"search": {strings.Repeat("á", 48)}}); err != nil {
		t.Fatalf("48 Unicode characters rejected: %v", err)
	}
	if _, err := ParseQuery(map[string][]string{"search": {strings.Repeat("á", 49)}}); err == nil {
		t.Fatal("49 Unicode characters accepted")
	}
}
