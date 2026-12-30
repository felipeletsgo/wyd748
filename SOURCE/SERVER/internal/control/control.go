// Package control defines the contract between the staff panel and the World.
package control

import (
	"context"
	"errors"
	"expvar"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrBusy = errors.New("control: busy")

type Query struct {
	Search string
	Offset int
	// Optional filters evaluated in the same World pass as Search. Zero values
	// mean "any"; HasClass distinguishes class 0 from no class filter.
	MinLevel uint32
	MaxLevel uint32
	HasClass bool
	Class    uint8
	GuildID  uint16
	// Area keeps players within Radius cells (Chebyshev distance) of X/Y.
	AreaX, AreaY uint16
	Radius       uint16
}

const PageSize = 50

type Player struct {
	UID       string `json:"uid"`
	Name      string `json:"name"`
	Account   string `json:"account"`
	Class     uint8  `json:"class"`
	Level     uint32 `json:"level"`
	HP        uint32 `json:"hp"`
	MaxHP     uint32 `json:"maxHp"`
	MP        uint32 `json:"mp"`
	MaxMP     uint32 `json:"maxMp"`
	GuildID   uint16 `json:"guildId"`
	GuildRank uint8  `json:"guildRank"`
	SessionID int64  `json:"sessionId"`
	PartySize int    `json:"partySize"`
	X         uint16 `json:"x"`
	Y         uint16 `json:"y"`
}

type Overview struct {
	ModerationEpoch string      `json:"moderationEpoch"`
	Version         int         `json:"version"`
	AsOf            time.Time   `json:"asOf"`
	State           string      `json:"state"`
	Partial         bool        `json:"partial,omitempty"`
	UptimeSeconds   int64       `json:"uptimeSeconds"`
	Online          int         `json:"online"`
	Authenticated   int         `json:"authenticated"`
	Mobs            int         `json:"mobs"`
	QueueDepth      int         `json:"queueDepth"`
	TickMicros      int64       `json:"tickMicros"`
	LagMicros       int64       `json:"lagMicros"`
	Diagnostics     Diagnostics `json:"diagnostics"`
	Players         []Player    `json:"players"`
	Matched         int         `json:"matched"`
	Offset          int         `json:"offset"`
	HasMore         bool        `json:"hasMore"`
}

type Diagnostics struct {
	Version             int       `json:"version"`
	AsOf                time.Time `json:"asOf"`
	PostgresQueueDepth  int64     `json:"postgresQueueDepth"`
	PersistenceFailures int64     `json:"persistenceFailures"`
	Panics              int64     `json:"panics"`
}

type Source interface {
	Overview(context.Context, Query) (Overview, error)
}

// AccountPresenceSource is an optional embedded-control capability. It checks
// a bounded set of persisted account names in one World command, avoiding a
// full or paginated player snapshot for the administrative directory.
// A missing key means unknown presence. A present false value means offline.
type AccountPresenceSource interface {
	AccountPresence(context.Context, []string) (map[string]bool, error)
}

// LoopbackAddress rejects wildcards, DNS names, and port zero outside tests.
func LoopbackAddress(address string) error {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("expected literal loopback host:port")
	}
	ip := net.ParseIP(host)
	n, err := strconv.Atoi(port)
	if ip == nil || !ip.IsLoopback() || err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("expected literal loopback host and port 1..65535")
	}
	return nil
}

func ParseQuery(values url.Values) (Query, error) {
	q := Query{Search: strings.TrimSpace(values.Get("search"))}
	if utf8.RuneCountInString(q.Search) > 48 {
		return q, errors.New("search too long")
	}
	if raw := values.Get("offset"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 || v > 10000 {
			return q, errors.New("invalid offset")
		}
		q.Offset = v
	}
	for _, field := range []struct {
		name      string
		low, high int
		apply     func(int)
	}{
		{"minLevel", 1, 1000, func(v int) { q.MinLevel = uint32(v) }},
		{"maxLevel", 1, 1000, func(v int) { q.MaxLevel = uint32(v) }},
		{"class", 0, 255, func(v int) { q.HasClass, q.Class = true, uint8(v) }},
		{"guild", 1, 65535, func(v int) { q.GuildID = uint16(v) }},
		{"x", 0, 4095, func(v int) { q.AreaX = uint16(v) }},
		{"y", 0, 4095, func(v int) { q.AreaY = uint16(v) }},
		{"radius", 1, 256, func(v int) { q.Radius = uint16(v) }},
	} {
		raw := values.Get(field.name)
		if raw == "" {
			continue
		}
		v, ok := parseBounded(raw, field.low, field.high)
		if !ok {
			return q, errors.New("invalid " + field.name)
		}
		field.apply(v)
	}
	// An area needs x, y and radius together.
	hasX, hasY := values.Get("x") != "", values.Get("y") != ""
	if hasX != hasY || (q.Radius != 0) != hasX || (q.MinLevel != 0 && q.MaxLevel != 0 && q.MinLevel > q.MaxLevel) {
		return q, errors.New("invalid filter combination")
	}
	return q, nil
}

// WithProcessDiagnostics completes a World snapshot for the staff panel.
// Process metrics are sampled independently and do not change the World timestamp.
func WithProcessDiagnostics(result Overview, started time.Time) Overview {
	result.UptimeSeconds = int64(time.Since(started).Seconds())
	result.Diagnostics = Diagnostics{
		Version:             1,
		AsOf:                time.Now().UTC(),
		PostgresQueueDepth:  expvarInt("postgres_async_queue_depth"),
		PersistenceFailures: expvarInt("postgres_async_failures_total"),
		Panics:              expvarInt("world_panics_total"),
	}
	return result
}

func expvarInt(name string) int64 {
	switch metric := expvar.Get(name).(type) {
	case *expvar.Int:
		return metric.Value()
	case expvar.Func:
		// Functions publish values sampled from other owners, such as the pool.
		if value, ok := metric.Value().(int64); ok {
			return value
		}
	}
	return 0
}
