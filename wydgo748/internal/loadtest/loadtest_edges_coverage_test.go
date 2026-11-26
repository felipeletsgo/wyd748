package loadtest

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"log"
	mathrand "math/rand"
	"net"
	"strings"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestLoadCountersEntryStatsMoveRoutesPercentilesAndSpawns(t *testing.T) {
	var counters loadCounters
	makeScoreBytes := func(attack, defense, hp uint32) []byte {
		score := make([]byte, wire.ClientScoreSize)
		binary.LittleEndian.PutUint32(score[8:12], attack)
		binary.LittleEndian.PutUint32(score[16:20], defense)
		binary.LittleEndian.PutUint32(score[28:32], hp)
		return score
	}
	counters.recordEntryStats(makeScoreBytes(100, 200, 1000))
	counters.recordEntryStats(makeScoreBytes(80, 250, 900))
	counters.recordEntryStats(makeScoreBytes(140, 180, 1200))
	if counters.entryStats.Samples != 3 ||
		counters.entryStats.Attack != (StatRange{Min: 80, Max: 140}) ||
		counters.entryStats.Defense != (StatRange{Min: 180, Max: 250}) ||
		counters.entryStats.HP != (StatRange{Min: 900, Max: 1200}) {
		t.Fatalf("unexpected entryStats: %+v", counters.entryStats)
	}

	var nilCounters *loadCounters
	nilCounters.recordMoveRoute(5)
	nilCounters.recordSpawn(100, 200)
	if got := nilCounters.spawnSectorCount(); got != 0 {
		t.Fatalf("nil spawnSectorCount=%d, want 0", got)
	}

	counters.recordMoveRoute(0)
	counters.recordMoveRoute(-3)
	for _, length := range []int{1, 3, 7, 12, 20} {
		counters.recordMoveRoute(length)
	}
	if counters.moveRouteSteps.Load() != 43 {
		t.Fatalf("moveRouteSteps=%d, want 43", counters.moveRouteSteps.Load())
	}
	for bucket := range counters.moveRouteLengths {
		if got := counters.moveRouteLengths[bucket].Load(); got != 1 {
			t.Fatalf("bucket %d count=%d, want 1", bucket, got)
		}
	}

	counters.recordSpawn(128, 256)
	counters.recordSpawn(135, 260)
	counters.recordSpawn(512, 768)
	if got := counters.spawnSectorCount(); got != 2 {
		t.Fatalf("spawnSectorCount=%d, want 2", got)
	}

	endpoint := &endpointCounters{address: "127.0.0.1:8281"}
	endpoint.recordEnterLatency(30 * time.Millisecond)
	endpoint.recordEnterLatency(10 * time.Millisecond)
	endpoint.recordEnterLatency(20 * time.Millisecond)
	epReport := endpoint.report()
	if epReport.EnterLatencyP50 != 20*time.Millisecond ||
		epReport.EnterLatencyP95 != 30*time.Millisecond ||
		epReport.EnterLatencyMax != 30*time.Millisecond {
		t.Fatalf("unexpected endpoint latency report: %+v", epReport)
	}

	if got := durationPercentile(nil, 50); got != 0 {
		t.Fatalf("empty durationPercentile=%v, want 0", got)
	}
	sample := []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 30 * time.Millisecond}
	if got := durationPercentile(sample, 0); got != 10*time.Millisecond {
		t.Fatalf("zero percentile=%v, want 10ms", got)
	}
	if got := durationPercentile(sample, 150); got != 30*time.Millisecond {
		t.Fatalf("clamped high percentile=%v, want 30ms", got)
	}
}

type writeDeadlineFailConn struct{ loadtestErrorConn }

func (writeDeadlineFailConn) SetWriteDeadline(time.Time) error {
	return errors.New("deadline unsupported")
}

type shortWriteConn struct{ loadtestErrorConn }

func (shortWriteConn) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	return len(p) - 1, nil
}

func TestLoadtestCohortEndpointIPAndWriteHelpers(t *testing.T) {
	if got := loadtestPlayerCohort(0, 4); got != 0 {
		t.Fatalf("loadtestPlayerCohort(0,4)=%d, want 0", got)
	}
	if got := loadtestPlayerCohort(3, 0); got != 2 {
		t.Fatalf("loadtestPlayerCohort(3,0)=%d, want 2", got)
	}
	if got := loadtestEndpointIndex(-1, 2); got != 0 {
		t.Fatalf("loadtestEndpointIndex(-1,2)=%d, want 0", got)
	}
	if got := loadtestEndpointIndex(1, 0); got != 0 {
		t.Fatalf("loadtestEndpointIndex(1,0)=%d, want 0", got)
	}
	if _, err := loadtestCohortIP("127.0.0.1", -1); err == nil {
		t.Fatal("negative cohort accepted by loadtestCohortIP")
	}

	if got := (RunConfig{AttackInterval: 25 * time.Millisecond}).attackInterval(); got != 25*time.Millisecond {
		t.Fatalf("custom attackInterval=%v, want 25ms", got)
	}
	if got := (RunConfig{}).attackInterval(); got != DefaultAttackInterval {
		t.Fatalf("default attackInterval=%v, want %v", got, DefaultAttackInterval)
	}

	wrapped := &loadtestWriteError{err: io.ErrClosedPipe}
	if !strings.Contains(wrapped.Error(), "write load-test packet:") || !errors.Is(wrapped, io.ErrClosedPipe) {
		t.Fatalf("loadtestWriteError unwrap/format failed: %q", wrapped.Error())
	}

	deadlineBot := &bot{conn: writeDeadlineFailConn{}, counters: &loadCounters{}}
	if err := deadlineBot.write([]byte{1, 2, 3, 4}); err == nil || !strings.Contains(err.Error(), "deadline unsupported") {
		t.Fatalf("expected write deadline error, got %v", err)
	}

	shortBot := &bot{conn: shortWriteConn{}, counters: &loadCounters{}}
	if err := shortBot.write([]byte{1, 2, 3, 4}); !errors.Is(err, io.ErrShortWrite) || shortBot.counters.bytesSent.Load() != 3 {
		t.Fatalf("short write err=%v bytesSent=%d", err, shortBot.counters.bytesSent.Load())
	}

	b := &bot{}
	b.setPendingMove(15, 25)
	b.clearPendingMove(16, 25)
	if b.lastMoveTarget != (targetPosition{x: 15, y: 25}) {
		t.Fatalf("mismatched clearPendingMove cleared target: %+v", b.lastMoveTarget)
	}
	b.clearPendingMove(15, 25)
	if b.lastMoveTarget != (targetPosition{}) {
		t.Fatalf("matching clearPendingMove retained target: %+v", b.lastMoveTarget)
	}
}

func TestGroundItemFramesReadLoopDispatchAndIntegrityBranches(t *testing.T) {
	b := &bot{
		config: RunConfig{
			LocationSize: 2,
			Address:      "127.0.0.1:18281",
			GroundMasks:  map[uint16]byte{7: 7},
			IntegrityProbes: []model.ClientIntegrityProbe{
				{Category: 1, ByteOffset: 10, ExpectedValue: 5},
				{Category: 2, ByteOffset: 20, ExpectedValue: 9},
			},
		},
		index:    1,
		endpoint: &endpointCounters{address: "127.0.0.1:18281"},
		counters: &loadCounters{},
		entered:  make(chan struct{}),
		targets:  make(map[uint16]targetPosition),
	}

	b.trackGroundItemCreate(make([]byte, 12))
	b.trackGroundItemCreate(wire.CreateItem(100, 100, 0, model.Item{Index: 7}, 0, 3, 16, 0, 0))
	b.trackGroundItemCreate(wire.CreateItem(100, 100, 15001, model.Item{Index: 999}, 0, 3, 16, 0, 0))

	b.trackGroundItemUpdate(make([]byte, 12))
	zeroUpdate := wire.UpdateItem(0, 1)
	b.trackGroundItemUpdate(zeroUpdate)
	highUpdate := make([]byte, 20)
	binary.LittleEndian.PutUint32(highUpdate[12:16], 0x10000)
	b.trackGroundItemUpdate(highUpdate)

	b.trackGroundItemRemove(make([]byte, 12))
	b.trackGroundItemRemove(wire.RemoveItem(0))
	highRemove := make([]byte, 16)
	binary.LittleEndian.PutUint32(highRemove[12:16], 0x10000)
	b.trackGroundItemRemove(highRemove)

	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	b.conn = client

	readDone := make(chan error, 1)
	go func() { readDone <- b.readLoop(context.Background()) }()

	enter := wire.Build(wire.OpEnterWorld, 33, 200+wire.ClientScoreSize)
	binary.LittleEndian.PutUint16(enter[12:14], 210)
	binary.LittleEndian.PutUint16(enter[14:16], 310)
	scoreSlice := enter[200:]
	binary.LittleEndian.PutUint32(scoreSlice[8:12], 55)
	binary.LittleEndian.PutUint32(scoreSlice[16:20], 77)
	binary.LittleEndian.PutUint32(scoreSlice[20:24], 500)
	binary.LittleEndian.PutUint32(scoreSlice[28:32], 450)
	binary.LittleEndian.PutUint32(scoreSlice[32:36], 300)
	binary.LittleEndian.PutUint32(scoreSlice[33*4:], 4)
	wire.FinishPacket(enter, 1)

	hpMp := wire.Build(wire.OpSetHpMp, 33, 28)
	binary.LittleEndian.PutUint32(hpMp[12:16], 420)
	binary.LittleEndian.PutUint32(hpMp[16:20], 280)
	binary.LittleEndian.PutUint32(hpMp[20:24], 510)
	wire.FinishPacket(hpMp, 1)

	correction := wire.ActionRouteCorrection(33, 212, 312)
	wire.FinishPacket(correction, 1)

	itemCreate := wire.CreateItem(101, 100, 15010, model.Item{Index: 7}, 0, 3, 16, 0, 0)
	wire.FinishPacket(itemCreate, 1)
	itemUpdate := wire.UpdateItem(15010, 1)
	wire.FinishPacket(itemUpdate, 1)
	itemRemove := wire.RemoveItem(15010)
	wire.FinishPacket(itemRemove, 1)

	for _, pkt := range [][]byte{enter, hpMp, correction, itemCreate, itemUpdate, itemRemove} {
		if _, err := server.Write(pkt); err != nil {
			t.Fatal(err)
		}
	}

	challenge := wire.ClientIntegrityChallenge(33, 2, 20)
	wire.FinishPacket(challenge, 1)
	if _, err := server.Write(challenge); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := wire.ReadPacket(server); err != nil || !ok {
		t.Fatalf("integrity response ok=%t err=%v", ok, err)
	}

	badChallenge := wire.Build(wire.OpClientIntegrityChallenge, 33, 16)
	wire.FinishPacket(badChallenge, 1)
	if _, err := server.Write(badChallenge); err != nil {
		t.Fatal(err)
	}
	if err := <-readDone; err == nil || !strings.Contains(err.Error(), "invalid client integrity challenge size") {
		t.Fatalf("expected bad challenge size error, got %v", err)
	}
	if b.currentHP.Load() != 420 || b.currentMP.Load() != 280 || b.maxHP.Load() != 510 ||
		b.endpoint.moveCorrections.Load() != 1 || b.counters.entryStats.Samples != 1 ||
		len(b.counters.locationReports()) != 1 {
		t.Fatalf("unexpected state hp=%d mp=%d maxHP=%d corr=%d samples=%d",
			b.currentHP.Load(), b.currentMP.Load(), b.maxHP.Load(),
			b.endpoint.moveCorrections.Load(), b.counters.entryStats.Samples)
	}
}

func TestFoemaActionBranchesAndProvisionProfileValidation(t *testing.T) {
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)

	dead := &bot{counters: &loadCounters{}}
	if offensive, err := dead.foemaAction(now); err != nil || offensive {
		t.Fatalf("dead foemaAction=(%t, %v)", offensive, err)
	}

	buffFail := &bot{conn: packetWriteFailConn{}, counters: &loadCounters{}}
	buffFail.currentHP.Store(100)
	buffFail.maxHP.Store(100)
	buffFail.currentMP.Store(200)
	if _, err := buffFail.foemaAction(now); err == nil {
		t.Fatal("buff write failure ignored")
	}

	healFail := &bot{conn: packetWriteFailConn{}, counters: &loadCounters{}}
	healFail.currentHP.Store(50)
	healFail.maxHP.Store(100)
	healFail.currentMP.Store(50)
	healFail.combat.nextBuffCycle = now.Add(time.Minute)
	if _, err := healFail.foemaAction(now); err == nil {
		t.Fatal("heal write failure ignored")
	}

	noTarget := &bot{counters: &loadCounters{}}
	noTarget.currentHP.Store(100)
	noTarget.maxHP.Store(100)
	noTarget.currentMP.Store(20)
	if offensive, err := noTarget.foemaAction(now); err != nil || offensive {
		t.Fatalf("targetless foemaAction=(%t, %v)", offensive, err)
	}

	spellFail := &bot{
		conn:     packetWriteFailConn{},
		counters: &loadCounters{},
		targets:  map[uint16]targetPosition{1000: {x: 102, y: 100}},
	}
	spellFail.applyServerPosition(100, 100)
	spellFail.currentHP.Store(100)
	spellFail.maxHP.Store(100)
	spellFail.currentMP.Store(100)
	spellFail.combat.nextBuffCycle = now.Add(time.Minute)
	spellFail.combat.nextSpell[0] = now.Add(time.Minute)
	if _, err := spellFail.foemaAction(now); err == nil {
		t.Fatal("offensive spell write failure ignored")
	}

	farFallback := &bot{
		counters: &loadCounters{},
		targets:  map[uint16]targetPosition{1000: {x: 108, y: 100}},
	}
	farFallback.applyServerPosition(100, 100)
	farFallback.currentHP.Store(100)
	farFallback.maxHP.Store(100)
	farFallback.currentMP.Store(100)
	farFallback.combat.nextBuffCycle = now.Add(time.Minute)
	if offensive, err := farFallback.foemaAction(now); err != nil || offensive {
		t.Fatalf("out-of-range fallback foemaAction=(%t, %v)", offensive, err)
	}

	physFail := &bot{
		conn:     packetWriteFailConn{},
		counters: &loadCounters{},
		targets:  map[uint16]targetPosition{1000: {x: 102, y: 100}},
	}
	physFail.applyServerPosition(100, 100)
	physFail.currentHP.Store(100)
	physFail.maxHP.Store(100)
	physFail.currentMP.Store(10)
	if _, err := physFail.foemaAction(now); err == nil {
		t.Fatal("physical fallback write failure ignored")
	}

	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	physOK := &bot{
		conn:     client,
		counters: &loadCounters{},
		targets:  map[uint16]targetPosition{1000: {x: 102, y: 100}},
	}
	physOK.id.Store(12)
	physOK.applyServerPosition(100, 100)
	physOK.currentHP.Store(100)
	physOK.maxHP.Store(100)
	physOK.currentMP.Store(10)
	pktDone := make(chan []byte, 1)
	go func() {
		pkt, _, _ := wire.ReadPacket(server)
		pktDone <- pkt
	}()
	if offensive, err := physOK.foemaAction(now); err != nil || !offensive {
		t.Fatalf("physical fallback=(%t, %v)", offensive, err)
	}
	if pkt := <-pktDone; wire.ParseHeader(pkt).Type != wire.OpAttackOne || physOK.counters.physicalRequests.Load() != 1 {
		t.Fatalf("unexpected physical packet=%x count=%d", pkt, physOK.counters.physicalRequests.Load())
	}

	badCfg := validProvisionConfig()
	badCfg.CombatProfile = "archer"
	if _, err := badCfg.normalize(); err == nil {
		t.Fatal("unknown combat profile accepted")
	}

	target, source := provisioningStores()
	foemaCfg := validProvisionConfig()
	foemaCfg.CombatProfile = CombatProfileFoema
	if _, err := ProvisionBotsFromSource(target, source, foemaCfg); err == nil ||
		!strings.Contains(err.Error(), "foema combat profile requires a Foema source") {
		t.Fatalf("non-Foema source error=%v", err)
	}

	target, source = provisioningStores()
	source.accounts["felipe"].Chars[0].Class = 1
	res, err := ProvisionBotsFromSource(target, source, foemaCfg)
	if err != nil || res.Created != 1 || target.accounts["bot0001"].Chars[0].Score.MaxMP != foemaManaBudget {
		t.Fatalf("Foema provisioning res=%+v err=%v", res, err)
	}
}

func TestBotRunActivityAndMovementEdgeBranches(t *testing.T) {
	var logBuf bytes.Buffer
	badIPReport := RunBots(context.Background(), RunConfig{
		Address:      "127.0.0.1:1",
		SourceIPBase: "not-an-ipv4",
		BotCount:     1,
		Ramp:         time.Millisecond,
		Duration:     20 * time.Millisecond,
	}, log.New(&logBuf, "", 0))
	if badIPReport.Errors != 1 || badIPReport.Endpoints[0].Errors != 1 || !strings.Contains(logBuf.String(), "bot0001:") {
		t.Fatalf("bad SourceIPBase report=%+v log=%q", badIPReport, logBuf.String())
	}

	t.Run("RunBots binds LocalAddr, tracks LocationSize, and runs Foema activity", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		serverDone := make(chan error, 1)
		go func() {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				serverDone <- acceptErr
				return
			}
			defer conn.Close()
			var init [4]byte
			if _, readErr := io.ReadFull(conn, init[:]); readErr != nil {
				serverDone <- readErr
				return
			}
			if _, _, readErr := wire.ReadPacket(conn); readErr != nil {
				serverDone <- readErr
				return
			}
			if _, writeErr := conn.Write(loadtestServerPacket(wire.OpCharList, wire.SceneCharList, 12, 0, 0)); writeErr != nil {
				serverDone <- writeErr
				return
			}
			if _, _, readErr := wire.ReadPacket(conn); readErr != nil {
				serverDone <- readErr
				return
			}
			if _, writeErr := conn.Write(loadtestServerPacket(wire.OpEnterWorld, 9, 16, 200, 200)); writeErr != nil {
				serverDone <- writeErr
				return
			}
			hpMp := wire.Build(wire.OpSetHpMp, 9, 28)
			binary.LittleEndian.PutUint32(hpMp[12:16], 100)
			binary.LittleEndian.PutUint32(hpMp[16:20], 500)
			binary.LittleEndian.PutUint32(hpMp[20:24], 100)
			wire.FinishPacket(hpMp, 1)
			mob := wire.CreateMobVisual(1000, "Target", 201, 200, nil, nil, nil, nil, 0)
			wire.FinishPacket(mob, 1)
			_, _ = conn.Write(hpMp)
			_, _ = conn.Write(mob)
			_, _ = io.Copy(io.Discard, conn)
			serverDone <- nil
		}()

		report := RunBots(context.Background(), RunConfig{
			Address:        listener.Addr().String(),
			SourceIPBase:   "127.0.0.1",
			LocationSize:   1,
			CombatProfile:  CombatProfileFoema,
			AttackInterval: 15 * time.Millisecond,
			BotCount:       1,
			Password:       "1234",
			Ramp:           time.Millisecond,
			Duration:       90 * time.Millisecond,
		}, nil)
		if report.Entered != 1 || len(report.Locations) != 1 || report.Combat == nil || report.Combat.BuffRequests == 0 {
			t.Fatalf("Foema RunBots report=%+v", report)
		}
		_ = <-serverDone
	})

	t.Run("post-entry corrupt packet records readError and unexpectedDisconnect", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		go func() {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			defer conn.Close()
			var init [4]byte
			_, _ = io.ReadFull(conn, init[:])
			_, _, _ = wire.ReadPacket(conn)
			_, _ = conn.Write(loadtestServerPacket(wire.OpCharList, wire.SceneCharList, 12, 0, 0))
			_, _, _ = wire.ReadPacket(conn)
			_, _ = conn.Write(loadtestServerPacket(wire.OpEnterWorld, 9, 16, 200, 200))
			bad := loadtestServerPacket(wire.OpAction, 9, 16, 201, 200)
			bad[3] ^= 0xff
			_, _ = conn.Write(bad)
		}()

		var errLog bytes.Buffer
		report := RunBots(context.Background(), RunConfig{
			Address:  listener.Addr().String(),
			BotCount: 1,
			Password: "1234",
			Ramp:     time.Millisecond,
			Duration: 200 * time.Millisecond,
		}, log.New(&errLog, "", 0))
		if report.ReadErrors != 1 || report.UnexpectedDisconnects != 1 || report.Errors != 1 {
			t.Fatalf("expected post-entry read error, got %+v", report)
		}
	})

	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	exitBot := &bot{counters: &loadCounters{}, endpoint: &endpointCounters{}}
	if err := exitBot.handleReadExit(canceledCtx, errors.New("ignored after cancel")); err != nil {
		t.Fatalf("inactive handleReadExit returned %v", err)
	}

	t.Run("activityLoop returns movement write error", func(t *testing.T) {
		moveFailBot := &bot{
			conn:     packetWriteFailConn{},
			counters: &loadCounters{},
			config:   RunConfig{MovePercent: 100, AttackInterval: 5 * time.Second},
			targets:  map[uint16]targetPosition{1000: {x: 105, y: 100}},
			rng:      mathrand.New(mathrand.NewSource(1)),
		}
		moveFailBot.applyServerPosition(100, 100)
		ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		var writeErr *loadtestWriteError
		if err := moveFailBot.activityLoop(ctx); !errors.As(err, &writeErr) {
			t.Fatalf("expected movement write failure, got %v", err)
		}
	})

	t.Run("movement waypoints, repeated destination, location bounds, and helpers", func(t *testing.T) {
		client, server := net.Pipe()
		defer client.Close()
		defer server.Close()
		go func() { _, _ = io.Copy(io.Discard, server) }()

		b := &bot{
			conn:     client,
			index:    1,
			counters: &loadCounters{},
			targets:  map[uint16]targetPosition{1000: {x: 102, y: 100}},
		}
		b.id.Store(10)
		b.applyServerPosition(100, 100)

		playerCreate := wire.CreateMobVisual(5, "Peer", 104, 100, nil, nil, nil, nil, 0)
		b.trackActorCreate(playerCreate)
		b.trackActorCreate(wire.CreateMobVisual(0, "Zero", 1, 1, nil, nil, nil, nil, 0))
		b.trackActorCreate(wire.CreateMobVisual(10, "Self", 1, 1, nil, nil, nil, nil, 0))

		badEffectMove := wire.MobMove(5, 104, 100, 105, 100, 3)
		binary.LittleEndian.PutUint32(badEffectMove[20:24], 9)
		b.trackActorMove(5, badEffectMove)
		if b.visiblePlayers[5] != (targetPosition{x: 104, y: 100}) {
			t.Fatalf("unexpected move with effect=9: %+v", b.visiblePlayers[5])
		}
		validPlayerMove := wire.MobMove(5, 104, 100, 106, 100, 0)
		b.trackActorMove(5, validPlayerMove)
		if b.visiblePlayers[5] != (targetPosition{x: 106, y: 100}) {
			t.Fatalf("visible player did not update: %+v", b.visiblePlayers[5])
		}

		if sent, err := b.sendMove(); err != nil || !sent {
			t.Fatalf("first nearby sendMove=(%t, %v)", sent, err)
		}
		if sent, err := b.sendMove(); err != nil || !sent {
			t.Fatalf("repeated nearby sendMove=(%t, %v)", sent, err)
		}

		b.targets[1000] = targetPosition{x: 115, y: 100}
		if sent, err := b.sendMove(); err != nil || !sent || b.nearbyWaypoint != (targetPosition{}) {
			t.Fatalf("far target sendMove=(%t, %v) waypoint=%+v", sent, err, b.nearbyWaypoint)
		}

		b.spawnAnchor.Store(loadtestMoveKey(100, 100))
		b.targets[1000] = targetPosition{x: 200, y: 200}
		if targetID, _ := b.nearestTarget(); targetID != 0 {
			t.Fatalf("nearestTarget outside spawn location returned %d", targetID)
		}

		b.targets[1000] = targetPosition{x: 116, y: 100}
		b.applyServerPosition(105, 100)
		b.spawnAnchor.Store(loadtestMoveKey(95, 100))
		b.targets[1000] = targetPosition{x: 111, y: 100}
		b.config.RouteMaxSteps = 10
		b.spawnAnchor.Store(loadtestMoveKey(105, 100))
		b.targets[1000] = targetPosition{x: 121, y: 100}
		if targetID, _ := b.nearestTarget(); targetID != 1000 {
			t.Fatalf("expected target at radius boundary, got %d", targetID)
		}
		b.applyServerPosition(120, 100)
		b.targets[1000] = targetPosition{x: 121, y: 100}
		if sent, err := b.sendMove(); err != nil || sent {
			t.Fatalf("expected withinLocation to reject out-of-anchor waypoint, got (%t, %v)", sent, err)
		}

		blockedTerrain := model.TerrainMap{
			Height:    bytes.Repeat([]byte{model.TerrainBlockedByte}, model.TerrainCells),
			Attribute: make([]byte, model.AttributeCells),
		}
		blockedTerrain.Height[1*model.TerrainWidth+1] = 0
		blockedTerrain.Height[1*model.TerrainWidth+2] = 0
		cornerBot := &bot{
			conn:                client,
			counters:            &loadCounters{},
			config:              RunConfig{Terrain: blockedTerrain, RouteMaxSteps: 4},
			targets:             map[uint16]targetPosition{1000: {x: 6, y: 1}},
			rejectedMoveTargets: map[uint32]struct{}{loadtestMoveKey(2, 1): {}},
		}
		cornerBot.applyServerPosition(1, 1)
		if sent, err := cornerBot.sendMove(); err != nil || sent {
			t.Fatalf("expected exhausted fallback candidates to skip move, got (%t, %v)", sent, err)
		}

		fallbackBot := &bot{
			conn:                client,
			counters:            &loadCounters{},
			config:              RunConfig{RouteMaxSteps: 1},
			targets:             map[uint16]targetPosition{1000: {x: 15, y: 10}},
			rejectedMoveTargets: map[uint32]struct{}{loadtestMoveKey(11, 10): {}},
		}
		fallbackBot.id.Store(11)
		fallbackBot.applyServerPosition(10, 10)
		if sent, err := fallbackBot.sendMove(); err != nil || !sent {
			t.Fatalf("expected alternate candidate move to succeed, got (%t, %v)", sent, err)
		}

		b.moveSpeed.Store(3)
		b.updateMovementSpeed(3, time.Now())

		stepTime := time.Unix(200, 0)
		b.applyServerPosition(50, 50)
		b.clientMoveRoute = []byte{'6'}
		b.clientMoveRouteIndex = 0
		b.clientNextMoveStep = stepTime
		b.advancePredictedMovement(stepTime)
		if b.predictedX.Load() != 51 || b.clientMoveRoute != nil {
			t.Fatalf("completed route state x=%d route=%v", b.predictedX.Load(), b.clientMoveRoute)
		}

		b.clientMoveRoute = []byte{'X'}
		b.clientMoveRouteIndex = 0
		b.clientNextMoveStep = stepTime
		b.advancePredictedMovement(stepTime)
		if b.clientMoveRoute != nil {
			t.Fatalf("invalid step code did not clear route: %v", b.clientMoveRoute)
		}

		if got := loadtestRouteStepCode(0, 0); got != 0 {
			t.Fatalf("loadtestRouteStepCode(0,0)=%d", got)
		}
		if got := orderedMoveCandidates(0, 0); len(got) != 0 {
			t.Fatalf("orderedMoveCandidates(0,0)=%v", got)
		}
		if got := orderedMoveCandidates(1, 0); len(got) != 4 {
			t.Fatalf("orderedMoveCandidates(1,0) len=%d, want 4", len(got))
		}
		if _, _, _, ok := loadtestClientRouteAvoidingGround(model.TerrainMap{}, 0, 10, 20, 20, 5, nil, nil, false); ok {
			t.Fatal("zero origin accepted")
		}
		if _, _, _, ok := loadtestClientRouteAvoidingGround(model.TerrainMap{}, 10, 10, 4096, 10, 5, nil, nil, false); ok {
			t.Fatal("out-of-bounds target accepted")
		}
	})
}
