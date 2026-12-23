package loadtest

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log"
	mathrand "math/rand"
	stdnet "net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// RunConfig controls session load. An observation client does not use this
// package and can remain connected normally.
type RunConfig struct {
	Address string
	// ServerAddresses selects a listener per player cohort. All windows in a
	// cohort stay on the same channel.
	ServerAddresses  []string
	WindowsPerPlayer int
	LocationSize     int
	CombatProfile    string
	// SourceIPBase optionally binds each player cohort to a consecutive IPv4
	// address. This lets local tests exercise per-IP admission limits.
	SourceIPBase  string
	BotCount      int
	AccountPrefix string
	// CharacterPrefix lets a town bot find its trade partner by name.
	CharacterPrefix string
	Password        string
	Ramp            time.Duration
	Duration        time.Duration
	Skill           int
	AttackInterval  time.Duration
	MovePercent     int
	RouteMaxSteps   int
	SpawnX          uint16
	SpawnY          uint16
	// IntegrityProbes are the expected asset bytes in the server manifest.
	// Test clients use them to answer the server's 7.48 integrity challenge.
	IntegrityProbes []model.ClientIntegrityProbe
	// GroundMasks maps item indexes to their client collision masks. The bot
	// applies visible closed-fixture state on top of the static terrain maps.
	GroundMasks map[uint16]byte
	// Terrain must match the server's HeightMap/AttributeMap. When loaded,
	// the bot never deliberately sends a blocked destination.
	Terrain model.TerrainMap
}

type RunReport struct {
	Started               int64
	Connected             int64
	Entered               int64
	Errors                int64
	ReadErrors            int64
	WriteErrors           int64
	UnexpectedDisconnects int64
	Attacks               int64
	AttackInterval        time.Duration
	Moves                 int64
	MoveRouteSteps        int64
	MoveRouteLengths      MoveRouteLengthDistribution
	MovementCorrections   int64
	MaxCorrectionDrift    int64
	EntryStats            EntryStats
	SpawnSectors          int64
	Packets               int64
	BytesSent             int64
	BytesReceived         int64
	Elapsed               time.Duration
	PlayerCohorts         int64
	Endpoints             []EndpointReport
	Locations             []LocationReport `json:",omitempty"`
	Combat                *CombatReport    `json:",omitempty"`
	Town                  *TownReport      `json:",omitempty"`
	Timeline              RunTimeline
	WorldLatency          *WorldLatencyReport `json:",omitempty"`
}

type RunTimeline struct {
	StartedAt        time.Time  `json:"startedAt"`
	AllBotsStartedAt *time.Time `json:"allBotsStartedAt,omitempty"`
	TargetEnteredAt  *time.Time `json:"targetEnteredAt,omitempty"`
	StoppedAt        time.Time  `json:"stoppedAt"`
}

type StatRange struct{ Min, Max uint32 }

type EntryStats struct {
	Samples             int
	HP, Defense, Attack StatRange
}

// MoveRouteLengthDistribution counts successfully sent movement plans by
// their number of client-computed steps.
type MoveRouteLengthDistribution struct {
	Steps1      int64 `json:"steps_1"`
	Steps2To4   int64 `json:"steps_2_to_4"`
	Steps5To8   int64 `json:"steps_5_to_8"`
	Steps9To16  int64 `json:"steps_9_to_16"`
	Steps17To24 int64 `json:"steps_17_to_24"`
}

type EndpointReport struct {
	Address               string
	Started               int64
	Connected             int64
	Entered               int64
	Errors                int64
	UnexpectedDisconnects int64
	MovementCorrections   int64
	EnterLatencyP50       time.Duration
	EnterLatencyP95       time.Duration
	EnterLatencyMax       time.Duration
}

type loadCounters struct {
	target                int64
	allBotsStartedAt      atomic.Pointer[time.Time]
	targetEnteredAt       atomic.Pointer[time.Time]
	started               atomic.Int64
	connected             atomic.Int64
	entered               atomic.Int64
	errors                atomic.Int64
	readErrors            atomic.Int64
	writeErrors           atomic.Int64
	unexpectedDisconnects atomic.Int64
	attacks               atomic.Int64
	moves                 atomic.Int64
	moveRouteSteps        atomic.Int64
	moveRouteLengths      [5]atomic.Int64
	moveCorrections       atomic.Int64
	maxCorrectionDrift    atomic.Int64
	packets               atomic.Int64
	bytesSent             atomic.Int64
	bytesRecv             atomic.Int64
	spawnMu               sync.Mutex
	spawns                map[uint32]struct{}
	entryStats            EntryStats
	locations             map[int]*LocationReport
	offensiveSpells       atomic.Int64
	physicalRequests      atomic.Int64
	buffRequests          atomic.Int64
	healRequests          atomic.Int64
	town                  townCounters
}

func (c *loadCounters) recordEntryStats(score []byte) {
	// STRUCT_SCORE words 2, 4 and 7 are Attack, Defense and current HP.
	attack := binary.LittleEndian.Uint32(score[8:12])
	defense := binary.LittleEndian.Uint32(score[16:20])
	hp := binary.LittleEndian.Uint32(score[28:32])
	c.spawnMu.Lock()
	defer c.spawnMu.Unlock()
	if c.entryStats.Samples == 0 {
		c.entryStats.Attack = StatRange{attack, attack}
		c.entryStats.Defense = StatRange{defense, defense}
		c.entryStats.HP = StatRange{hp, hp}
	} else {
		c.entryStats.Attack = StatRange{min(c.entryStats.Attack.Min, attack), max(c.entryStats.Attack.Max, attack)}
		c.entryStats.Defense = StatRange{min(c.entryStats.Defense.Min, defense), max(c.entryStats.Defense.Max, defense)}
		c.entryStats.HP = StatRange{min(c.entryStats.HP.Min, hp), max(c.entryStats.HP.Max, hp)}
	}
	c.entryStats.Samples++
}

func (c *loadCounters) recordMoveRoute(length int) {
	if c == nil || length <= 0 {
		return
	}
	c.moveRouteSteps.Add(int64(length))
	switch {
	case length == 1:
		c.moveRouteLengths[0].Add(1)
	case length <= 4:
		c.moveRouteLengths[1].Add(1)
	case length <= 8:
		c.moveRouteLengths[2].Add(1)
	case length <= 16:
		c.moveRouteLengths[3].Add(1)
	default:
		c.moveRouteLengths[4].Add(1)
	}
}

type endpointCounters struct {
	address               string
	started               atomic.Int64
	connected             atomic.Int64
	entered               atomic.Int64
	errors                atomic.Int64
	unexpectedDisconnects atomic.Int64
	moveCorrections       atomic.Int64
	latencyMu             sync.Mutex
	latencies             []time.Duration
}

func (c *endpointCounters) recordEnterLatency(value time.Duration) {
	c.latencyMu.Lock()
	c.latencies = append(c.latencies, value)
	c.latencyMu.Unlock()
}

func (c *endpointCounters) report() EndpointReport {
	c.latencyMu.Lock()
	latencies := append([]time.Duration(nil), c.latencies...)
	c.latencyMu.Unlock()
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	return EndpointReport{
		Address: c.address, Started: c.started.Load(), Connected: c.connected.Load(),
		Entered: c.entered.Load(), Errors: c.errors.Load(),
		UnexpectedDisconnects: c.unexpectedDisconnects.Load(),
		MovementCorrections:   c.moveCorrections.Load(),
		EnterLatencyP50:       durationPercentile(latencies, 50),
		EnterLatencyP95:       durationPercentile(latencies, 95),
		EnterLatencyMax:       durationPercentile(latencies, 100),
	}
}

func durationPercentile(values []time.Duration, percentile int) time.Duration {
	if len(values) == 0 {
		return 0
	}
	index := (percentile*len(values)+99)/100 - 1
	if index < 0 {
		index = 0
	}
	if index >= len(values) {
		index = len(values) - 1
	}
	return values[index]
}

const reportSpawnSectorShift = 7

func (c *loadCounters) recordSpawn(x, y uint16) {
	if c == nil {
		return
	}
	key := uint32(y>>reportSpawnSectorShift)<<16 | uint32(x>>reportSpawnSectorShift)
	c.spawnMu.Lock()
	if c.spawns == nil {
		c.spawns = make(map[uint32]struct{})
	}
	c.spawns[key] = struct{}{}
	c.spawnMu.Unlock()
}

func (c *loadCounters) spawnSectorCount() int64 {
	if c == nil {
		return 0
	}
	c.spawnMu.Lock()
	defer c.spawnMu.Unlock()
	return int64(len(c.spawns))
}

type bot struct {
	config   RunConfig
	index    int
	localIP  stdnet.IP
	endpoint *endpointCounters
	conn     stdnet.Conn
	mu       sync.Mutex
	key      byte
	tick     atomic.Uint32
	id       atomic.Uint32
	// predictedX/Y tracks a real client's interpolation after sending a route.
	// confirmedX/Y stores only the last server position (EnterWorld, teleport
	// or correction). The 7.48 server does not echo normal accepted routes
	// back to their owner.
	predictedX, predictedY atomic.Uint32
	confirmedX, confirmedY atomic.Uint32
	moveSpeed              atomic.Uint32
	targetMu               sync.RWMutex
	targets                map[uint16]targetPosition
	visiblePlayers         map[uint16]targetPosition
	moveMu                 sync.Mutex
	lastMoveTarget         targetPosition
	nearbyWaypoint         targetPosition
	waypointTurn           int
	occupiedDestinations   map[uint32]struct{}
	clientMoveRoute        []byte
	clientMoveRouteIndex   int
	clientNextMoveStep     time.Time
	rejectedMoveTargets    map[uint32]struct{}
	groundItems            map[uint16]loadtestGroundItem
	fixtureHeights         map[int]byte
	fixtureLayers          map[int][]fixtureHeight
	entered                chan struct{}
	enteredOnce            sync.Once
	counters               *loadCounters
	rng                    *mathrand.Rand
	spawnAnchor            atomic.Uint32
	currentHP              atomic.Uint32
	maxHP                  atomic.Uint32
	currentMP              atomic.Uint32
	combat                 foemaCombat
	town                   *town
}

type targetPosition struct {
	x uint16
	y uint16
}

// RunBots ramps up sessions and waits for context completion. Each bot owns
// its TCP connection, continuous reader and serialized writer.
func RunBots(ctx context.Context, cfg RunConfig, logger *log.Logger) RunReport {
	started := time.Now()
	if cfg.BotCount <= 0 {
		cfg.BotCount = 990
	}
	if cfg.BotCount > 990 {
		if logger != nil {
			logger.Printf("loadtest: limiting bots from %d to 990", cfg.BotCount)
		}
		cfg.BotCount = 990
	}
	if cfg.AccountPrefix == "" {
		cfg.AccountPrefix = "bot"
	}
	addresses := append([]string(nil), cfg.ServerAddresses...)
	if len(addresses) == 0 {
		addresses = []string{cfg.Address}
	}
	if cfg.WindowsPerPlayer < 1 {
		cfg.WindowsPerPlayer = 1
	}
	if cfg.Ramp <= 0 {
		cfg.Ramp = time.Minute
	}
	if cfg.Duration <= 0 {
		cfg.Duration = 5 * time.Minute
	}
	cfg.MovePercent = clampMovePercent(cfg.MovePercent)
	cfg.RouteMaxSteps = clampRouteMaxSteps(cfg.RouteMaxSteps)
	if cfg.SpawnX == 0 {
		cfg.SpawnX = 1162
	}
	if cfg.SpawnY == 0 {
		cfg.SpawnY = 1700
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Duration)
	defer cancel()
	counters := &loadCounters{target: int64(cfg.BotCount)}
	endpoints := make([]*endpointCounters, len(addresses))
	for i, address := range addresses {
		endpoints[i] = &endpointCounters{address: address}
	}
	var wg sync.WaitGroup
	for i := 1; i <= cfg.BotCount; i++ {
		i := i
		cohort := loadtestPlayerCohort(i, cfg.WindowsPerPlayer)
		routingGroup := cohort
		if cfg.LocationSize > 0 {
			routingGroup = loadtestPlayerCohort(i, cfg.LocationSize)
		} else if cfg.CombatProfile == CombatProfileTown {
			routingGroup = loadtestPlayerCohort(i, townGroupSize)
		}
		endpointIndex := loadtestEndpointIndex(routingGroup, len(endpoints))
		endpoint := endpoints[endpointIndex]
		wg.Add(1)
		go func() {
			defer wg.Done()
			delay := time.Duration(int64(cfg.Ramp) * int64(i-1) / int64(cfg.BotCount))
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			if counters.started.Add(1) == counters.target {
				at := time.Now().UTC()
				counters.allBotsStartedAt.Store(&at)
			}
			endpoint.started.Add(1)
			localIP, ipErr := loadtestCohortIP(cfg.SourceIPBase, cohort)
			if ipErr != nil {
				counters.errors.Add(1)
				endpoint.errors.Add(1)
				if logger != nil {
					logger.Printf("bot%04d: %v", i, ipErr)
				}
				return
			}
			botConfig := cfg
			botConfig.Address = endpoint.address
			b := &bot{
				config: botConfig, index: i, localIP: localIP, endpoint: endpoint, counters: counters,
				entered: make(chan struct{}), targets: make(map[uint16]targetPosition),
				rng: mathrand.New(mathrand.NewSource(int64(i) * 7919)),
			}
			if cfg.CombatProfile == CombatProfileTown {
				b.town = newTown()
			}
			if err := b.run(ctx); err != nil {
				counters.errors.Add(1)
				var writeErr *loadtestWriteError
				if errors.As(err, &writeErr) {
					counters.writeErrors.Add(1)
				}
				endpoint.errors.Add(1)
				if logger != nil {
					logger.Printf("bot%04d: %v", i, err)
				}
			}
		}()
	}
	<-ctx.Done()
	stopped := time.Now()
	if deadline, ok := ctx.Deadline(); ok && stopped.After(deadline) {
		stopped = deadline
	}
	wg.Wait()
	return RunReport{
		Started: counters.started.Load(), Connected: counters.connected.Load(),
		Entered: counters.entered.Load(), Errors: counters.errors.Load(),
		ReadErrors: counters.readErrors.Load(), WriteErrors: counters.writeErrors.Load(),
		UnexpectedDisconnects: counters.unexpectedDisconnects.Load(),
		Attacks:               counters.attacks.Load(), AttackInterval: cfg.attackInterval(), Moves: counters.moves.Load(),
		MoveRouteSteps: counters.moveRouteSteps.Load(),
		MoveRouteLengths: MoveRouteLengthDistribution{
			Steps1:      counters.moveRouteLengths[0].Load(),
			Steps2To4:   counters.moveRouteLengths[1].Load(),
			Steps5To8:   counters.moveRouteLengths[2].Load(),
			Steps9To16:  counters.moveRouteLengths[3].Load(),
			Steps17To24: counters.moveRouteLengths[4].Load(),
		},
		MovementCorrections: counters.moveCorrections.Load(),
		MaxCorrectionDrift:  counters.maxCorrectionDrift.Load(), EntryStats: counters.entryStats,
		SpawnSectors: counters.spawnSectorCount(),
		Packets:      counters.packets.Load(), BytesSent: counters.bytesSent.Load(),
		BytesReceived: counters.bytesRecv.Load(), Elapsed: time.Since(started),
		PlayerCohorts: int64((cfg.BotCount + cfg.WindowsPerPlayer - 1) / cfg.WindowsPerPlayer),
		Endpoints:     endpointReports(endpoints),
		Locations:     counters.locationReports(),
		Combat:        counters.combatReport(cfg.CombatProfile),
		Town:          counters.townReport(cfg.CombatProfile),
		Timeline: RunTimeline{
			StartedAt: started.UTC(), StoppedAt: stopped.UTC(),
			AllBotsStartedAt: counters.allBotsStartedAt.Load(),
			TargetEnteredAt:  counters.targetEnteredAt.Load(),
		},
	}
}

func loadtestPlayerCohort(botIndex, windowsPerPlayer int) int {
	if botIndex < 1 {
		return 0
	}
	if windowsPerPlayer < 1 {
		windowsPerPlayer = 1
	}
	return (botIndex - 1) / windowsPerPlayer
}

func loadtestEndpointIndex(cohort, endpointCount int) int {
	if cohort < 0 || endpointCount < 1 {
		return 0
	}
	return cohort % endpointCount
}

func endpointReports(endpoints []*endpointCounters) []EndpointReport {
	reports := make([]EndpointReport, 0, len(endpoints))
	for _, endpoint := range endpoints {
		reports = append(reports, endpoint.report())
	}
	return reports
}

func loadtestCohortIP(base string, cohort int) (stdnet.IP, error) {
	if strings.TrimSpace(base) == "" {
		return nil, nil
	}
	if cohort < 0 {
		return nil, fmt.Errorf("invalid load-test player cohort %d", cohort)
	}
	baseIP := stdnet.ParseIP(strings.TrimSpace(base)).To4()
	if baseIP == nil {
		return nil, fmt.Errorf("load-test source IP base %q is not IPv4", base)
	}
	value := uint64(binary.BigEndian.Uint32(baseIP)) + uint64(cohort)
	if value > 1<<32-1 {
		return nil, fmt.Errorf("load-test source IP range starting at %s overflows IPv4", baseIP.String())
	}
	var raw [4]byte
	binary.BigEndian.PutUint32(raw[:], uint32(value))
	return stdnet.IPv4(raw[0], raw[1], raw[2], raw[3]).To4(), nil
}

func clampMovePercent(value int) int {
	if value < 0 {
		return 0
	}
	if value > 100 {
		return 100
	}
	return value
}

const maxLoadtestRouteSteps = 24
const maxLoadtestRouteAxis = maxLoadtestRouteSteps*2 + 1
const maxLoadtestRouteCells = maxLoadtestRouteAxis * maxLoadtestRouteAxis

func clampRouteMaxSteps(value int) int {
	if value <= 0 || value > maxLoadtestRouteSteps {
		return maxLoadtestRouteSteps
	}
	return value
}

func (b *bot) run(ctx context.Context) error {
	started := time.Now()
	dialer := stdnet.Dialer{Timeout: 10 * time.Second}
	if len(b.localIP) > 0 {
		dialer.LocalAddr = &stdnet.TCPAddr{IP: b.localIP}
	}
	conn, err := dialer.DialContext(ctx, "tcp", b.config.Address)
	if err != nil {
		return fmt.Errorf("connect %s: %w", b.config.Address, err)
	}
	b.conn = conn
	activityCtx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() {
		cancel()
		_ = conn.Close()
		workers.Wait()
	}()
	b.counters.connected.Add(1)
	b.endpoint.connected.Add(1)
	init := initCodeBytes()
	if err := b.write(init); err != nil {
		return fmt.Errorf("send InitCode: %w", err)
	}
	readErr := make(chan error, 1)
	workers.Go(func() { readErr <- b.readLoop(activityCtx) })
	if err := b.send(loginPacket(b.accountName(), b.config.Password)); err != nil {
		return err
	}
	select {
	case <-b.entered:
		if b.counters.entered.Add(1) == b.counters.target {
			at := time.Now().UTC()
			b.counters.targetEnteredAt.Store(&at)
		}
		b.endpoint.entered.Add(1)
		b.endpoint.recordEnterLatency(time.Since(started))
	case <-ctx.Done():
		return nil
	case err := <-readErr:
		return b.handleReadExit(ctx, err)
	case <-time.After(30 * time.Second):
		return fmt.Errorf("timed out entering the world")
	}
	activityErr := make(chan error, 1)
	workers.Go(func() { activityErr <- b.activityLoop(activityCtx) })
	select {
	case <-ctx.Done():
		return nil
	case err := <-readErr:
		return b.handleReadExit(ctx, err)
	case err := <-activityErr:
		if !loadtestWindowActive(ctx) {
			return nil
		}
		return err
	}
}

func (b *bot) handleReadExit(ctx context.Context, err error) error {
	if !loadtestWindowActive(ctx) {
		return nil
	}
	b.recordUnexpectedDisconnect()
	var writeErr *loadtestWriteError
	if err != nil && !errors.As(err, &writeErr) {
		b.counters.readErrors.Add(1)
	}
	return err
}

func loadtestWindowActive(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	deadline, hasDeadline := ctx.Deadline()
	return !hasDeadline || time.Now().Before(deadline)
}

func (b *bot) recordUnexpectedDisconnect() {
	if b.counters != nil {
		b.counters.unexpectedDisconnects.Add(1)
	}
	if b.endpoint != nil {
		b.endpoint.unexpectedDisconnects.Add(1)
	}
}

func (b *bot) readLoop(ctx context.Context) error {
	for {
		if deadline, ok := ctx.Deadline(); ok {
			_ = b.conn.SetReadDeadline(deadline)
		}
		pkt, ok, err := wire.ReadPacket(b.conn)
		if err != nil {
			if ctx.Err() != nil || err == io.EOF {
				return nil
			}
			if deadline, hasDeadline := ctx.Deadline(); hasDeadline && !time.Now().Before(deadline) {
				if timeout, isTimeout := err.(stdnet.Error); isTimeout && timeout.Timeout() {
					return nil
				}
			}
			return err
		}
		if !ok || len(pkt) < wire.HeaderSize {
			return fmt.Errorf("invalid encrypted packet or checksum")
		}
		b.counters.packets.Add(1)
		b.counters.bytesRecv.Add(int64(len(pkt)))
		h := wire.ParseHeader(pkt)
		if b.town != nil {
			b.town.read(b, pkt)
			if err := b.answerTown(pkt); err != nil {
				return err
			}
		}
		switch h.Type {
		case wire.OpCharList:
			if err := b.send(characterLoginPacket(0)); err != nil {
				return err
			}
		case wire.OpEnterWorld:
			b.id.Store(uint32(h.ID))
			// EnterWorld carries the authoritative PosX/PosY at byte 12.
			// The server may have moved the bot to a free cell. Always using
			// configured coordinates would make the next movement look like
			// a teleport and fail route validation.
			if len(pkt) >= 16 {
				b.applyServerPosition(binary.LittleEndian.Uint16(pkt[12:14]),
					binary.LittleEndian.Uint16(pkt[14:16]))
			} else {
				b.applyServerPosition(b.config.SpawnX, b.config.SpawnY)
			}
			b.counters.recordSpawn(uint16(b.confirmedX.Load()), uint16(b.confirmedY.Load()))
			const runtimeScoreOffset = 200
			if len(pkt) >= runtimeScoreOffset+wire.ClientScoreSize {
				b.updateMovementSpeed(movementSpeedFromScore(pkt[runtimeScoreOffset:]), time.Now())
				b.counters.recordEntryStats(pkt[runtimeScoreOffset:])
				b.readScoreVitals(pkt[runtimeScoreOffset:])
			}
			b.enteredOnce.Do(func() {
				x, y := uint16(b.confirmedX.Load()), uint16(b.confirmedY.Load())
				if b.config.LocationSize > 0 {
					b.spawnAnchor.Store(loadtestMoveKey(x, y))
					b.counters.recordLocation(loadtestPlayerCohort(b.index, b.config.LocationSize), b.config.Address, x, y)
				}
				close(b.entered)
			})
		case wire.OpUpdateScore:
			if h.ID == uint16(b.id.Load()) && len(pkt) >= 12+wire.ClientScoreSize {
				// STRUCT_SCORE AttackRun is word 33; its low nibble is the
				// server-published movement speed used for local interpolation.
				b.updateMovementSpeed(movementSpeedFromScore(pkt[12:]), time.Now())
				b.readScoreVitals(pkt[12:])
			}
		case wire.OpSetHpMp:
			if h.ID == uint16(b.id.Load()) && len(pkt) == 28 {
				b.currentHP.Store(binary.LittleEndian.Uint32(pkt[12:16]))
				b.currentMP.Store(binary.LittleEndian.Uint32(pkt[16:20]))
				b.maxHP.Store(binary.LittleEndian.Uint32(pkt[20:24]))
			}
		case wire.OpAction:
			// Accepted walks are not echoed to their owner. Teleports and
			// corrections use 0x366 with the server position at byte 12 and
			// immediately reconcile stale bot predictions.
			if h.ID == uint16(b.id.Load()) && len(pkt) >= 16 {
				x, y := binary.LittleEndian.Uint16(pkt[12:14]), binary.LittleEndian.Uint16(pkt[14:16])
				correction := len(pkt) >= 24 && binary.LittleEndian.Uint32(pkt[20:24]) == 8
				if correction {
					b.applyServerCorrection(x, y)
					b.counters.moveCorrections.Add(1)
					if b.endpoint != nil {
						b.endpoint.moveCorrections.Add(1)
					}
				} else {
					b.applyServerPosition(x, y)
				}
			} else {
				b.trackActorMove(h.ID, pkt)
			}
		case wire.OpCreateMob:
			b.trackActorCreate(pkt)
		case wire.OpRemoveMob:
			b.removeActor(h.ID)
		case wire.OpCNFMobKill:
			if len(pkt) == 24 {
				b.removeActor(binary.LittleEndian.Uint16(pkt[16:18]))
			}
		case wire.OpCreateItem:
			b.trackGroundItemCreate(pkt)
		case wire.OpUpdateItem:
			b.trackGroundItemUpdate(pkt)
		case wire.OpRemoveItem:
			b.trackGroundItemRemove(pkt)
		case wire.OpClientIntegrityChallenge:
			if err := b.answerClientIntegrityChallenge(pkt); err != nil {
				return err
			}
		}
	}
}

func (b *bot) answerClientIntegrityChallenge(pkt []byte) error {
	if len(pkt) != wire.ClientIntegrityPacketSize {
		return fmt.Errorf("invalid client integrity challenge size %d", len(pkt))
	}
	category := int32(binary.LittleEndian.Uint32(pkt[12:16]))
	byteOffset := int32(binary.LittleEndian.Uint32(pkt[16:20]))
	for _, probe := range b.config.IntegrityProbes {
		if probe.Category != category || probe.ByteOffset != byteOffset {
			continue
		}
		response := wire.Build(wire.OpClientIntegrityResponse, wire.ParseHeader(pkt).ID,
			wire.ClientIntegrityPacketSize)
		binary.LittleEndian.PutUint32(response[12:16], uint32(category))
		binary.LittleEndian.PutUint32(response[16:20], uint32(byteOffset))
		binary.LittleEndian.PutUint32(response[20:24], uint32(probe.ExpectedValue))
		return b.send(response)
	}
	return fmt.Errorf("unknown client integrity challenge category=%d offset=%d", category, byteOffset)
}

const DefaultAttackInterval = time.Second

func (cfg RunConfig) attackInterval() time.Duration {
	if cfg.AttackInterval > 0 {
		return cfg.AttackInterval
	}
	return DefaultAttackInterval
}

func (b *bot) activityLoop(ctx context.Context) error {
	movement := time.NewTicker(900 * time.Millisecond)
	defer movement.Stop()
	attackInterval := b.config.attackInterval()
	attack := time.NewTimer(attackInterval)
	defer attack.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-movement.C:
			b.advancePredictedMovement(time.Now())
			if b.config.MovePercent > 0 && b.rng.Intn(100) < b.config.MovePercent {
				if sent, err := b.sendMove(); err != nil {
					return err
				} else if sent {
					b.counters.moves.Add(1)
				}
			}
		case <-attack.C:
			now := time.Now()
			b.advancePredictedMovement(now)
			if b.town != nil {
				if err := b.townAction(now); err != nil {
					return err
				}
				attack.Reset(attackInterval)
				continue
			}
			send := b.sendAttack
			if b.config.CombatProfile == CombatProfileFoema {
				send = func() (bool, error) { return b.foemaAction(now) }
			}
			if sent, err := send(); err != nil {
				return err
			} else if sent {
				b.counters.attacks.Add(1)
			}
			// Schedule from the completed attempt so a busy bot cannot catch up
			// by sending physical attacks closer together than requested.
			attack.Reset(attackInterval)
		}
	}
}

func (b *bot) sendMove() (bool, error) {
	if b.townBusy() {
		return false, nil
	}
	now := time.Now()
	b.moveMu.Lock()
	b.advancePredictedMovementLocked(now)
	x, y := uint16(b.predictedX.Load()), uint16(b.predictedY.Load())
	_, target := b.nearestTarget()
	if b.town != nil {
		target = b.townGoal()
	}
	if target.x == 0 || target.y == 0 || (targetPosition{x: x, y: y}) == target {
		b.moveMu.Unlock()
		// Do not invent a random route without a visible target: it only
		// generates terrain rejections and does not model player decisions.
		return false, nil
	}
	b.collectOccupiedDestinations()
	goal := target
	stopBesideTarget := true
	if chebyshevDistance(x, y, target.x, target.y) <= 3 {
		if waypoint := b.chooseNearbyWaypoint(x, y, target); waypoint.x != 0 {
			goal = waypoint
			stopBesideTarget = false
		}
	} else {
		b.nearbyWaypoint = targetPosition{}
	}
	route, endX, endY, ok := loadtestClientRouteAvoidingGround(
		b.config.Terrain, x, y, goal.x, goal.y, b.config.RouteMaxSteps,
		b.fixtureHeights, b.occupiedDestinations, stopBesideTarget)
	if !ok {
		b.moveMu.Unlock()
		return false, nil
	}
	if b.moveDestinationRejectedLocked(endX, endY) {
		// A previous server correction may identify one bad destination.
		// Keep the client moving toward its target through another valid tile.
		dx := signLoadtest(int(target.x) - int(x))
		dy := signLoadtest(int(target.y) - int(y))
		ok = false
		for _, candidate := range orderedMoveCandidates(dx, dy) {
			nextX, nextY := int(x)+candidate[0], int(y)+candidate[1]
			if nextX <= 0 || nextY <= 0 || nextX >= 4096 || nextY >= 4096 {
				continue
			}
			candidateX, candidateY := uint16(nextX), uint16(nextY)
			if b.destinationOccupied(candidateX, candidateY) ||
				b.moveDestinationRejectedLocked(candidateX, candidateY) ||
				!b.config.Terrain.RouteStepAllowedWithHeights(x, y, candidateX, candidateY, b.fixtureHeights) {
				continue
			}
			step := loadtestRouteStepCode(candidate[0], candidate[1])
			if step == 0 {
				continue
			}
			route, endX, endY, ok = []byte{step}, candidateX, candidateY, true
			break
		}
		if !ok {
			b.moveMu.Unlock()
			return false, nil
		}
	}
	destination := targetPosition{x: endX, y: endY}
	if !b.withinLocation(destination) {
		b.moveMu.Unlock()
		return false, nil
	}
	sameDestination := b.lastMoveTarget == destination && len(b.clientMoveRoute) > 0
	b.lastMoveTarget = destination
	if err := b.send(wire.PlayerMove(uint16(b.id.Load()), x, y, endX, endY,
		b.clientMovementSpeed(), route)); err != nil {
		if b.lastMoveTarget == (targetPosition{x: endX, y: endY}) {
			b.lastMoveTarget = targetPosition{}
		}
		b.moveMu.Unlock()
		return false, err
	}
	b.counters.recordMoveRoute(len(route))
	if sameDestination {
		// The server keeps the current plan for a repeated destination.
		b.moveMu.Unlock()
		return true, nil
	}
	// Replan from the visual position while preserving the current movement
	// deadline. The server independently advances its authoritative route.
	if len(b.clientMoveRoute) <= b.clientMoveRouteIndex || b.clientNextMoveStep.IsZero() {
		b.clientNextMoveStep = now.Add(b.clientMovementStepInterval())
	}
	b.clientMoveRoute = append(b.clientMoveRoute[:0], route...)
	b.clientMoveRouteIndex = 0
	b.moveMu.Unlock()
	return true, nil
}

func (b *bot) collectOccupiedDestinations() {
	if b.occupiedDestinations == nil {
		b.occupiedDestinations = make(map[uint32]struct{})
	}
	clear(b.occupiedDestinations)
	b.targetMu.RLock()
	defer b.targetMu.RUnlock()
	for _, pos := range b.targets {
		b.occupiedDestinations[loadtestMoveKey(pos.x, pos.y)] = struct{}{}
	}
	for _, pos := range b.visiblePlayers {
		b.occupiedDestinations[loadtestMoveKey(pos.x, pos.y)] = struct{}{}
	}
}

func (b *bot) destinationOccupied(x, y uint16) bool {
	_, occupied := b.occupiedDestinations[loadtestMoveKey(x, y)]
	return occupied
}

// Vary movement within melee range instead of converging on one tile.
func (b *bot) chooseNearbyWaypoint(x, y uint16, target targetPosition) targetPosition {
	current := targetPosition{x: x, y: y}
	if waypoint := b.nearbyWaypoint; waypoint.x != 0 && waypoint != current &&
		len(b.clientMoveRoute) > 0 && chebyshevDistance(waypoint.x, waypoint.y, target.x, target.y) <= 3 &&
		!b.destinationOccupied(waypoint.x, waypoint.y) {
		return waypoint
	}
	for offset := range loadtestRouteSteps {
		step := loadtestRouteSteps[(b.index+b.waypointTurn+offset)%len(loadtestRouteSteps)]
		nextX, nextY := int(target.x)+3*step.dx, int(target.y)+3*step.dy
		if nextX <= 0 || nextY <= 0 || nextX >= model.TerrainWidth || nextY >= model.TerrainHeight {
			continue
		}
		waypoint := targetPosition{x: uint16(nextX), y: uint16(nextY)}
		if waypoint == current || b.destinationOccupied(waypoint.x, waypoint.y) ||
			b.moveDestinationRejectedLocked(waypoint.x, waypoint.y) || !b.config.Terrain.Walkable(waypoint.x, waypoint.y) {
			continue
		}
		b.waypointTurn = (b.waypointTurn + offset + 1) % len(loadtestRouteSteps)
		b.nearbyWaypoint = waypoint
		return waypoint
	}
	b.nearbyWaypoint = targetPosition{}
	return targetPosition{}
}

func loadtestMovementSpeed(value uint32) uint32 {
	if value < 1 {
		return 1
	}
	if value > 7 {
		return 7
	}
	return value
}

func movementSpeedFromScore(score []byte) uint32 {
	const attackRunOffset = 33 * 4
	return loadtestMovementSpeed(binary.LittleEndian.Uint32(score[attackRunOffset:]) & 0x0f)
}

func (b *bot) updateMovementSpeed(speed uint32, now time.Time) {
	b.moveMu.Lock()
	defer b.moveMu.Unlock()
	if b.clientMovementSpeed() == speed {
		return
	}
	oldInterval := b.clientMovementStepInterval()
	b.advancePredictedMovementLocked(now)
	b.moveSpeed.Store(speed)
	if !b.clientNextMoveStep.IsZero() {
		remaining := b.clientNextMoveStep.Sub(now)
		b.clientNextMoveStep = now.Add(remaining * b.clientMovementStepInterval() / oldInterval)
	}
}

func (b *bot) clientMovementSpeed() uint32 {
	return loadtestMovementSpeed(b.moveSpeed.Load())
}

func (b *bot) clientMovementStepInterval() time.Duration {
	return time.Second / time.Duration(b.clientMovementSpeed())
}

func (b *bot) advancePredictedMovement(now time.Time) {
	b.moveMu.Lock()
	b.advancePredictedMovementLocked(now)
	b.moveMu.Unlock()
}

func (b *bot) advancePredictedMovementLocked(now time.Time) {
	if len(b.clientMoveRoute) == 0 || b.clientMoveRouteIndex >= len(b.clientMoveRoute) ||
		b.clientNextMoveStep.IsZero() {
		return
	}
	x, y := int(b.predictedX.Load()), int(b.predictedY.Load())
	interval := b.clientMovementStepInterval()
	for b.clientMoveRouteIndex < len(b.clientMoveRoute) && !now.Before(b.clientNextMoveStep) {
		dx, dy := loadtestRouteStepDelta(b.clientMoveRoute[b.clientMoveRouteIndex])
		if dx == 0 && dy == 0 {
			b.clientMoveRoute = nil
			b.clientMoveRouteIndex = 0
			b.clientNextMoveStep = time.Time{}
			return
		}
		x += dx
		y += dy
		b.clientMoveRouteIndex++
		b.clientNextMoveStep = b.clientNextMoveStep.Add(interval)
	}
	b.predictedX.Store(uint32(x))
	b.predictedY.Store(uint32(y))
	if b.clientMoveRouteIndex >= len(b.clientMoveRoute) {
		b.clientMoveRoute = nil
		b.clientMoveRouteIndex = 0
		b.clientNextMoveStep = time.Time{}
	}
}

type loadtestRouteNode struct {
	x, y   uint16
	parent uint16
	step   byte
	depth  uint8
}

var loadtestRouteSteps = [...]struct {
	code byte
	dx   int
	dy   int
}{
	{code: '1', dx: -1, dy: -1}, {code: '2', dx: 0, dy: -1},
	{code: '3', dx: 1, dy: -1}, {code: '4', dx: -1, dy: 0},
	{code: '6', dx: 1, dy: 0}, {code: '7', dx: -1, dy: 1},
	{code: '8', dx: 0, dy: 1}, {code: '9', dx: 1, dy: 1},
}

// loadtestClientRoute builds a bounded client proposal. The server still
// validates every step and advances only its own authoritative position.
func loadtestClientRoute(terrain model.TerrainMap, fromX, fromY, targetX, targetY uint16,
	maxSteps int) ([]byte, uint16, uint16, bool) {
	return loadtestClientRouteAvoidingGround(terrain, fromX, fromY, targetX, targetY, maxSteps, nil, nil, false)
}

func loadtestClientRouteAvoidingGround(terrain model.TerrainMap, fromX, fromY, targetX, targetY uint16,
	maxSteps int, heights map[int]byte, occupied map[uint32]struct{}, stopBesideTarget bool) ([]byte, uint16, uint16, bool) {
	if fromX == 0 || fromY == 0 || targetX == 0 || targetY == 0 || fromX >= 4096 ||
		fromY >= 4096 || targetX >= 4096 || targetY >= 4096 || fromX == targetX && fromY == targetY {
		return nil, 0, 0, false
	}
	if maxSteps <= 0 || maxSteps > maxLoadtestRouteSteps {
		maxSteps = maxLoadtestRouteSteps
	}
	maxNodes := (2*maxSteps + 1) * (2*maxSteps + 1)
	bestDistance := chebyshevDistance(fromX, fromY, targetX, targetY)
	initialDepth := maxSteps
	if int(bestDistance) < initialDepth {
		initialDepth = int(bestDistance)
	}
	initialCapacity := (2*initialDepth + 1) * (2*initialDepth + 1)
	if initialCapacity > maxNodes {
		initialCapacity = maxNodes
	}
	nodes := make([]loadtestRouteNode, 1, initialCapacity)
	nodes[0] = loadtestRouteNode{x: fromX, y: fromY}
	var visited [maxLoadtestRouteCells]bool
	gridWidth := 2*maxSteps + 1
	visited[maxSteps*gridWidth+maxSteps] = true
	bestIndex := 0
	goalFound := false

	for head := 0; head < len(nodes); head++ {
		current := nodes[head]
		if int(current.depth) >= maxSteps {
			continue
		}
		dx := signLoadtest(int(targetX) - int(current.x))
		dy := signLoadtest(int(targetY) - int(current.y))
		candidates, candidateCount := orderedMoveCandidatesFixed(dx, dy)
		for candidateIndex := 0; candidateIndex < candidateCount; candidateIndex++ {
			candidate := candidates[candidateIndex]
			nextX, nextY := int(current.x)+candidate[0], int(current.y)+candidate[1]
			if nextX <= 0 || nextY <= 0 || nextX >= 4096 || nextY >= 4096 {
				continue
			}
			ux, uy := uint16(nextX), uint16(nextY)
			if stopBesideTarget && ux == targetX && uy == targetY {
				continue
			}
			gridX := nextX - int(fromX) + maxSteps
			gridY := nextY - int(fromY) + maxSteps
			if gridX < 0 || gridY < 0 || gridX >= gridWidth || gridY >= gridWidth {
				continue
			}
			visitIndex := gridY*gridWidth + gridX
			if visited[visitIndex] ||
				!terrain.RouteStepAllowedWithHeights(current.x, current.y, ux, uy, heights) {
				continue
			}
			step := loadtestRouteStepCode(candidate[0], candidate[1])
			if step == 0 {
				continue
			}
			visited[visitIndex] = true
			nodes = append(nodes, loadtestRouteNode{
				x: ux, y: uy, parent: uint16(head), step: step, depth: current.depth + 1,
			})
			index := len(nodes) - 1
			if _, occupied := occupied[loadtestMoveKey(ux, uy)]; occupied {
				continue
			}
			distance := chebyshevDistance(ux, uy, targetX, targetY)
			bestDepth := int(nodes[bestIndex].depth)
			if distance < bestDistance || distance == bestDistance && int(current.depth)+1 > bestDepth {
				bestDistance = distance
				bestIndex = index
			}
			if distance == 0 || stopBesideTarget && distance == 1 {
				bestIndex = index
				goalFound = true
				break
			}
		}
		if goalFound {
			break
		}
	}
	if bestIndex == 0 {
		return nil, 0, 0, false
	}
	end := nodes[bestIndex]
	route := make([]byte, int(end.depth))
	for index := len(route) - 1; index >= 0; index-- {
		route[index] = nodes[bestIndex].step
		bestIndex = int(nodes[bestIndex].parent)
	}
	return route, end.x, end.y, true
}

func loadtestRouteEdgeAllowed(terrain model.TerrainMap, fromX, fromY, toX, toY uint16) bool {
	return terrain.RouteStepAllowedWithHeights(fromX, fromY, toX, toY, nil)
}

func loadtestRouteStepCode(dx, dy int) byte {
	for _, step := range loadtestRouteSteps {
		if step.dx == dx && step.dy == dy {
			return step.code
		}
	}
	return 0
}

func loadtestRouteStepDelta(code byte) (int, int) {
	for _, step := range loadtestRouteSteps {
		if step.code == code {
			return step.dx, step.dy
		}
	}
	return 0, 0
}

func orderedMoveCandidatesFixed(dx, dy int) ([8][2]int, int) {
	all := [8][2]int{{dx, dy}, {dx, 0}, {0, dy}, {dy, -dx}, {-dy, dx},
		{-dx, -dy}, {-dx, 0}, {0, -dy}}
	var result [8][2]int
	count := 0
	for _, candidate := range all {
		if candidate[0] == 0 && candidate[1] == 0 {
			continue
		}
		duplicate := false
		for previous := 0; previous < count; previous++ {
			if result[previous] == candidate {
				duplicate = true
				break
			}
		}
		if !duplicate {
			result[count] = candidate
			count++
		}
	}
	return result, count
}

func loadtestMoveKey(x, y uint16) uint32 {
	return uint32(y)<<16 | uint32(x)
}

func (b *bot) setPendingMove(x, y uint16) {
	b.moveMu.Lock()
	b.lastMoveTarget = targetPosition{x: x, y: y}
	b.moveMu.Unlock()
}

func (b *bot) clearPendingMove(x, y uint16) {
	b.moveMu.Lock()
	if b.lastMoveTarget == (targetPosition{x: x, y: y}) {
		b.lastMoveTarget = targetPosition{}
	}
	b.moveMu.Unlock()
}

func (b *bot) applyServerCorrection(x, y uint16) {
	b.moveMu.Lock()
	defer b.moveMu.Unlock()
	b.advancePredictedMovementLocked(time.Now())
	drift := int64(chebyshevDistance(uint16(b.predictedX.Load()), uint16(b.predictedY.Load()), x, y))
	peak := &b.counters.maxCorrectionDrift
	for previous := peak.Load(); drift > previous && !peak.CompareAndSwap(previous, drift); previous = peak.Load() {
	}
	target := b.lastMoveTarget
	if target.x != 0 && target.y != 0 {
		if b.rejectedMoveTargets == nil {
			b.rejectedMoveTargets = make(map[uint32]struct{})
		}
		b.rejectedMoveTargets[loadtestMoveKey(target.x, target.y)] = struct{}{}
	}
	b.applyServerPositionLocked(x, y)
}

func (b *bot) moveDestinationRejected(x, y uint16) bool {
	b.moveMu.Lock()
	rejected := b.moveDestinationRejectedLocked(x, y)
	b.moveMu.Unlock()
	return rejected
}

func (b *bot) moveDestinationRejectedLocked(x, y uint16) bool {
	_, rejected := b.rejectedMoveTargets[loadtestMoveKey(x, y)]
	return rejected
}

func orderedMoveCandidates(dx, dy int) [][2]int {
	// Main direction, diagonals preserving one component and other choices.
	// Remove duplicates to keep at most eight candidates.
	all := [][2]int{{dx, dy}, {dx, 0}, {0, dy}, {dy, -dx}, {-dy, dx},
		{-dx, -dy}, {-dx, 0}, {0, -dy}}
	seen := make(map[[2]int]struct{}, len(all))
	result := make([][2]int, 0, len(all))
	for _, candidate := range all {
		if candidate[0] == 0 && candidate[1] == 0 {
			continue
		}
		if _, ok := seen[candidate]; ok {
			continue
		}
		seen[candidate] = struct{}{}
		result = append(result, candidate)
	}
	return result
}

func (b *bot) sendAttack() (bool, error) {
	target, targetPos := b.nearestTarget()
	if target == 0 {
		return false, nil
	}
	id := uint16(b.id.Load())
	x, y := uint16(b.predictedX.Load()), uint16(b.predictedY.Load())
	var pkt []byte
	if b.config.Skill >= 0 {
		pkt = wire.SkillHit(id, target, x, y, targetPos.x, targetPos.y, 0, 0, 0, 0,
			int16(b.config.Skill), 5, 1)
	} else {
		pkt = wire.AttackHit(id, target, x, y, targetPos.x, targetPos.y, 0, 0, 0, 0)
	}
	if err := b.send(pkt); err != nil {
		return false, err
	}
	return true, nil
}

func (b *bot) nearestTarget() (uint16, targetPosition) {
	b.targetMu.RLock()
	var target uint16
	var targetPos targetPosition
	x, y := uint16(b.predictedX.Load()), uint16(b.predictedY.Load())
	bestDistance := uint16(^uint16(0))
	for id, position := range b.targets {
		if !b.withinLocation(position) {
			continue
		}
		distance := chebyshevDistance(x, y, position.x, position.y)
		if target == 0 || distance < bestDistance || distance == bestDistance && id < target {
			target, targetPos, bestDistance = id, position, distance
		}
	}
	b.targetMu.RUnlock()
	return target, targetPos
}

func (b *bot) trackActorMove(id uint16, pkt []byte) {
	if len(pkt) != 52 {
		return
	}
	effect := binary.LittleEndian.Uint32(pkt[20:24])
	if effect != 0 && effect != 1 {
		return
	}
	b.targetMu.Lock()
	defer b.targetMu.Unlock()
	positions := b.visiblePlayers
	if id >= 1000 {
		positions = b.targets
	}
	if _, visible := positions[id]; visible {
		positions[id] = targetPosition{
			x: binary.LittleEndian.Uint16(pkt[24:26]), y: binary.LittleEndian.Uint16(pkt[26:28]),
		}
	}
}

func (b *bot) trackActorCreate(pkt []byte) {
	if len(pkt) < 18 {
		return
	}
	// CreateMob uses SceneField in its header. The entity ID is in the body.
	id := binary.LittleEndian.Uint16(pkt[16:18])
	if id == 0 || id == uint16(b.id.Load()) {
		return
	}
	b.targetMu.Lock()
	defer b.targetMu.Unlock()
	pos := targetPosition{
		x: binary.LittleEndian.Uint16(pkt[12:14]), y: binary.LittleEndian.Uint16(pkt[14:16]),
	}
	if id >= 1000 {
		b.targets[id] = pos
		return
	}
	if b.visiblePlayers == nil {
		b.visiblePlayers = make(map[uint16]targetPosition)
	}
	b.visiblePlayers[id] = pos
}

func (b *bot) removeActor(id uint16) {
	b.targetMu.Lock()
	delete(b.targets, id)
	delete(b.visiblePlayers, id)
	b.targetMu.Unlock()
}

func (b *bot) applyServerPosition(x, y uint16) {
	b.moveMu.Lock()
	b.applyServerPositionLocked(x, y)
	b.moveMu.Unlock()
}

func (b *bot) applyServerPositionLocked(x, y uint16) {
	b.confirmedX.Store(uint32(x))
	b.confirmedY.Store(uint32(y))
	b.predictedX.Store(uint32(x))
	b.predictedY.Store(uint32(y))
	b.lastMoveTarget = targetPosition{}
	b.nearbyWaypoint = targetPosition{}
	b.clientMoveRoute = nil
	b.clientMoveRouteIndex = 0
	b.clientNextMoveStep = time.Time{}
}

func chebyshevDistance(ax, ay, bx, by uint16) uint16 {
	dx, dy := absLoadtest(int(ax)-int(bx)), absLoadtest(int(ay)-int(by))
	if dx > dy {
		return uint16(dx)
	}
	return uint16(dy)
}

func absLoadtest(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

func signLoadtest(value int) int {
	if value < 0 {
		return -1
	}
	if value > 0 {
		return 1
	}
	return 0
}

func (b *bot) send(pkt []byte) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.conn == nil {
		return fmt.Errorf("missing connection")
	}
	key := b.key + 1
	if key == 0 {
		key = 1
	}
	b.key = key
	stamp := uint32(time.Now().UnixMilli())
	b.tick.Store(stamp)
	binary.LittleEndian.PutUint32(pkt[8:12], stamp)
	wire.FinishPacket(pkt, key)
	return b.write(pkt)
}

type loadtestWriteError struct{ err error }

func (e *loadtestWriteError) Error() string { return "write load-test packet: " + e.err.Error() }
func (e *loadtestWriteError) Unwrap() error { return e.err }

func (b *bot) write(pkt []byte) error {
	if err := b.conn.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return &loadtestWriteError{err}
	}
	written, err := b.conn.Write(pkt)
	if written > 0 {
		b.counters.bytesSent.Add(int64(written))
	}
	if err == nil && written != len(pkt) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return &loadtestWriteError{err}
	}
	return nil
}

func (b *bot) accountName() string {
	return fmt.Sprintf("%s%04d", strings.ToLower(b.config.AccountPrefix), b.index)
}

func initCodeBytes() []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, uint32(wire.InitCode))
	return b
}

func loginPacket(name, password string) []byte {
	// Preserve the entire 116-byte envelope, including the compiled build
	// identity at byte 44. Load clients follow the same admission policy.
	b := wire.Build(wire.OpConnectAccount, wire.SceneCharList, wire.AccountLoginSize)
	copy(b[12:28], name)
	copy(b[28:40], password)
	binary.LittleEndian.PutUint32(b[40:44], wire.ClientProtocolVersion)
	binary.LittleEndian.PutUint32(b[44:48], wire.CurrentClientBuild)
	return b
}

func characterLoginPacket(slot uint32) []byte {
	b := wire.Build(wire.OpCharacterLogin, wire.SceneCharList, 36)
	binary.LittleEndian.PutUint32(b[12:16], slot)
	return b
}
