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

func TestRunBotsCompletesLocal748Handshake(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	serverDone := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverDone <- err
			return
		}
		defer conn.Close()
		var init [4]byte
		if _, err := io.ReadFull(conn, init[:]); err != nil {
			serverDone <- err
			return
		}
		if binary.LittleEndian.Uint32(init[:]) != uint32(wire.InitCode) {
			serverDone <- errors.New("wrong InitCode")
			return
		}
		login, checksum, err := wire.ReadPacket(conn)
		if err != nil || !checksum || wire.ParseHeader(login).Type != wire.OpConnectAccount {
			serverDone <- errors.New("invalid account login")
			return
		}
		if _, err := conn.Write(loadtestServerPacket(wire.OpCharList, wire.SceneCharList, 12, 0, 0)); err != nil {
			serverDone <- err
			return
		}
		selection, checksum, err := wire.ReadPacket(conn)
		if err != nil || !checksum || wire.ParseHeader(selection).Type != wire.OpCharacterLogin {
			serverDone <- errors.New("invalid character login")
			return
		}
		// Ensure the measured handshake exceeds the platform clock resolution.
		time.Sleep(20 * time.Millisecond)
		if _, err := conn.Write(loadtestServerPacket(wire.OpEnterWorld, 7, 16, 120, 130)); err != nil {
			serverDone <- err
			return
		}
		_, _ = io.Copy(io.Discard, conn)
		serverDone <- nil
	}()

	report := RunBots(context.Background(), RunConfig{
		Address: listener.Addr().String(), BotCount: 1, Password: "1234",
		Ramp: time.Millisecond, Duration: 120 * time.Millisecond,
	}, nil)
	if report.Started != 1 || report.Connected != 1 || report.Entered != 1 || report.Errors != 0 ||
		report.UnexpectedDisconnects != 0 ||
		report.Packets < 2 || report.BytesSent < 4+116+36 || report.BytesReceived < 24 {
		t.Fatalf("load report: %+v", report)
	}
	timeline := report.Timeline
	if timeline.AllBotsStartedAt == nil || timeline.TargetEnteredAt == nil ||
		timeline.AllBotsStartedAt.Before(timeline.StartedAt) ||
		timeline.TargetEnteredAt.Before(*timeline.AllBotsStartedAt) ||
		timeline.StoppedAt.Before(*timeline.TargetEnteredAt) {
		t.Fatalf("bad load-test event order: %+v", timeline)
	}
	if report.PlayerCohorts != 1 || len(report.Endpoints) != 1 ||
		report.Endpoints[0].Started != 1 || report.Endpoints[0].Connected != 1 ||
		report.Endpoints[0].Entered != 1 || report.Endpoints[0].Errors != 0 ||
		report.Endpoints[0].UnexpectedDisconnects != 0 ||
		report.Endpoints[0].EnterLatencyP50 <= 0 ||
		report.Endpoints[0].EnterLatencyP95 < report.Endpoints[0].EnterLatencyP50 ||
		report.Endpoints[0].EnterLatencyMax < report.Endpoints[0].EnterLatencyP95 {
		t.Fatalf("endpoint report: %+v", report.Endpoints)
	}
	if err := <-serverDone; err != nil && !errors.Is(err, net.ErrClosed) {
		t.Fatalf("server: %v", err)
	}
}

func TestLoadtestCohortsKeepWindowsTogetherAndSpreadAcrossServers(t *testing.T) {
	const windowsPerPlayer = 4
	const serverCount = 2
	var serverCounts [serverCount]int
	for botIndex := 1; botIndex <= 600; botIndex++ {
		cohort := loadtestPlayerCohort(botIndex, windowsPerPlayer)
		server := loadtestEndpointIndex(cohort, serverCount)
		serverCounts[server]++
		if got := loadtestPlayerCohort(botIndex+1, windowsPerPlayer); botIndex%windowsPerPlayer != 0 && got != cohort {
			t.Fatalf("bot %d split from its player cohort: cohort=%d next=%d", botIndex, cohort, got)
		}
		if botIndex%windowsPerPlayer == 0 && loadtestPlayerCohort(botIndex+1, windowsPerPlayer) == cohort {
			t.Fatalf("bot %d was grouped with the next player", botIndex)
		}
	}
	if serverCounts != [serverCount]int{300, 300} {
		t.Fatalf("clients per server=%v, want [300 300]", serverCounts)
	}
	if got := loadtestPlayerCohort(600, windowsPerPlayer) + 1; got != 150 {
		t.Fatalf("player cohorts=%d, want 150", got)
	}
}

func TestLoadtestCohortIPUsesOneAddressPerPlayerAndRejectsOverflow(t *testing.T) {
	first, err := loadtestCohortIP("127.0.0.2", 0)
	if err != nil || first.String() != "127.0.0.2" {
		t.Fatalf("first player IP=%v err=%v", first, err)
	}
	secondWindow, err := loadtestCohortIP("127.0.0.2", 0)
	if err != nil || !first.Equal(secondWindow) {
		t.Fatalf("windows in one cohort differ: %v and %v (err=%v)", first, secondWindow, err)
	}
	nextCohort, err := loadtestCohortIP("127.0.0.2", 1)
	if err != nil || nextCohort.String() != "127.0.0.3" {
		t.Fatalf("next player IP=%v err=%v", nextCohort, err)
	}
	if got, err := loadtestCohortIP("", 5); err != nil || got != nil {
		t.Fatalf("unbound source IP=%v err=%v", got, err)
	}
	if _, err := loadtestCohortIP("not-an-ip", 0); err == nil {
		t.Fatal("invalid source IP base was accepted")
	}
	if _, err := loadtestCohortIP("255.255.255.255", 1); err == nil {
		t.Fatal("overflowing source IP range was accepted")
	}
}

func TestRunBotsStopsWhenContextEndsBeforeEntry(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	serverDone := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverDone <- err
			return
		}
		defer conn.Close()
		var init [4]byte
		if _, err := io.ReadFull(conn, init[:]); err != nil {
			serverDone <- err
			return
		}
		if _, _, err := wire.ReadPacket(conn); err != nil {
			serverDone <- err
			return
		}
		_, err = io.Copy(io.Discard, conn)
		serverDone <- err
	}()
	report := RunBots(context.Background(), RunConfig{
		Address: listener.Addr().String(), BotCount: 1, Ramp: time.Millisecond, Duration: 60 * time.Millisecond,
	}, nil)
	if report.Started != 1 || report.Connected != 1 || report.Entered != 0 || report.Errors != 0 ||
		report.UnexpectedDisconnects != 0 {
		t.Fatalf("report=%+v", report)
	}
	if err := <-serverDone; err != nil {
		t.Fatal(err)
	}
}

type loadtestDeadlineContext struct {
	context.Context
	deadline time.Time
}

func (c loadtestDeadlineContext) Deadline() (time.Time, bool) {
	return c.deadline, true
}

func TestLoadtestWindowActiveExcludesDeadlineRace(t *testing.T) {
	if !loadtestWindowActive(context.Background()) {
		t.Fatal("background context should keep the load window active")
	}
	if loadtestWindowActive(loadtestDeadlineContext{
		Context: context.Background(), deadline: time.Now().Add(-time.Millisecond),
	}) {
		t.Fatal("expired deadline was counted as an unexpected disconnect")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if loadtestWindowActive(ctx) {
		t.Fatal("canceled test window remained active")
	}
}

func TestRunBotsAppliesDefaultsAndCapsCount(t *testing.T) {
	var output bytes.Buffer
	logger := log.New(&output, "", 0)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	defaultReport := RunBots(ctx, RunConfig{Address: "127.0.0.1:1"}, logger)
	if defaultReport.Started > 1 || defaultReport.Connected != 0 || defaultReport.Errors != defaultReport.Started {
		t.Fatalf("cancelled defaults started unexpected sessions: %+v", defaultReport)
	}

	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	RunBots(ctx, RunConfig{Address: "127.0.0.1:1", BotCount: 991}, logger)
	if !strings.Contains(output.String(), "limiting bots from 991 to 990") {
		t.Fatalf("missing bot cap log: %q", output.String())
	}
}

func TestRunBotsCountsConnectionFailure(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	report := RunBots(context.Background(), RunConfig{
		Address: address, BotCount: 1, Ramp: time.Millisecond, Duration: 80 * time.Millisecond,
	}, log.New(&output, "", 0))
	if report.Started != 1 || report.Connected != 0 || report.Errors != 1 || !strings.Contains(output.String(), "connect "+address) {
		t.Fatalf("report=%+v log=%q", report, output.String())
	}
}

func TestRunBotsStopsBeforeCharacterListWhenServerCloses(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	serverDone := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			serverDone <- err
			return
		}
		defer conn.Close()
		var init [4]byte
		_, err = io.ReadFull(conn, init[:])
		if err == nil {
			_, _, err = wire.ReadPacket(conn)
		}
		serverDone <- err
	}()
	report := RunBots(context.Background(), RunConfig{
		Address: listener.Addr().String(), BotCount: 1, Ramp: time.Millisecond, Duration: 100 * time.Millisecond,
	}, nil)
	if report.Started != 1 || report.Connected != 1 || report.Entered != 0 || report.Errors != 0 ||
		report.UnexpectedDisconnects != 1 {
		t.Fatalf("report=%+v", report)
	}
	if err := <-serverDone; err != nil {
		t.Fatal(err)
	}
}

func TestReadLoopTracksWorldPositionAndTargets(t *testing.T) {
	client, server := net.Pipe()
	b := &bot{
		conn: client, counters: &loadCounters{}, entered: make(chan struct{}),
		targets: make(map[uint16]targetPosition), config: RunConfig{SpawnX: 12, SpawnY: 34},
	}
	readDone := make(chan error, 1)
	go func() { readDone <- b.readLoop(context.Background()) }()
	if _, err := server.Write(loadtestServerPacket(wire.OpCharList, wire.SceneCharList, 12, 0, 0)); err != nil {
		t.Fatal(err)
	}
	selection, checksum, err := wire.ReadPacket(server)
	if err != nil || !checksum || wire.ParseHeader(selection).Type != wire.OpCharacterLogin {
		t.Fatalf("selection=%x checksum=%t err=%v", selection, checksum, err)
	}
	packets := [][]byte{
		loadtestServerPacket(wire.OpEnterWorld, 77, 16, 100, 110),
		loadtestServerPacket(wire.OpAction, 76, 16, 900, 901),
		loadtestServerPacket(wire.OpAction, 77, 16, 120, 130),
		wire.CreateMobVisual(999, "Player", 1, 2, nil, nil, nil, nil, 0),
		wire.CreateMobVisual(1000, "First", 200, 201, nil, nil, nil, nil, 0),
		wire.CreateMobVisual(1002, "Second", 230, 231, nil, nil, nil, nil, 0),
		wire.CreateMobVisual(1003, "Third", 210, 211, nil, nil, nil, nil, 0),
		wire.MobMove(1002, 230, 231, 233, 234, 3),
		wire.CNFMobKill(1003, 77, 0, 0),
		loadtestServerPacket(wire.OpCreateMob, 1001, 12, 0, 0),
		loadtestServerPacket(wire.OpRemoveMob, 1000, 12, 0, 0),
	}
	for _, packet := range packets[3:9] {
		wire.FinishPacket(packet, 1)
	}
	for _, packet := range packets {
		if _, err := server.Write(packet); err != nil {
			t.Fatal(err)
		}
	}
	_ = server.Close()
	if err := <-readDone; err != nil {
		t.Fatal(err)
	}
	if b.id.Load() != 77 || b.confirmedX.Load() != 120 || b.confirmedY.Load() != 130 ||
		b.predictedX.Load() != 120 || b.predictedY.Load() != 130 {
		t.Fatalf("position id=%d confirmed=(%d,%d) predicted=(%d,%d)", b.id.Load(), b.confirmedX.Load(), b.confirmedY.Load(), b.predictedX.Load(), b.predictedY.Load())
	}
	if _, exists := b.targets[999]; exists {
		t.Fatal("player ID entered the mob target map")
	}
	if _, exists := b.targets[1000]; exists {
		t.Fatal("removed mob remained a target")
	}
	if got := b.targets[1002]; got != (targetPosition{x: 233, y: 234}) || len(b.targets) != 1 {
		t.Fatalf("visible targets=%+v; expected only the second mob at its new position", b.targets)
	}
	select {
	case <-b.entered:
	default:
		t.Fatal("EnterWorld did not release the bot")
	}
}

func TestReadLoopMovementCorrectionBlocksRejectedDestination(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	b := &bot{
		conn: client, counters: &loadCounters{}, entered: make(chan struct{}),
		targets: make(map[uint16]targetPosition),
	}
	b.id.Store(77)
	b.lastMoveTarget = targetPosition{x: 101, y: 100}
	readDone := make(chan error, 1)
	go func() { readDone <- b.readLoop(context.Background()) }()

	correction := wire.ActionRouteCorrection(77, 100, 100)
	wire.FinishPacket(correction, 1)
	if _, err := server.Write(correction); err != nil {
		t.Fatal(err)
	}
	_ = server.Close()
	if err := <-readDone; err != nil {
		t.Fatal(err)
	}
	if b.confirmedX.Load() != 100 || b.confirmedY.Load() != 100 ||
		b.predictedX.Load() != 100 || b.predictedY.Load() != 100 {
		t.Fatalf("correction position confirmed=(%d,%d) predicted=(%d,%d)",
			b.confirmedX.Load(), b.confirmedY.Load(), b.predictedX.Load(), b.predictedY.Load())
	}
	if !b.moveDestinationRejectedLocked(101, 100) || b.counters.moveCorrections.Load() != 1 {
		t.Fatalf("rejected destination=%t corrections=%d",
			b.moveDestinationRejectedLocked(101, 100), b.counters.moveCorrections.Load())
	}
}

func TestSendMoveChoosesAnotherTileAfterRouteCorrection(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	b := &bot{
		conn: client, counters: &loadCounters{}, targets: map[uint16]targetPosition{
			1000: {x: 11, y: 10},
		}, rejectedMoveTargets: map[uint32]struct{}{loadtestMoveKey(8, 7): {}},
	}
	b.id.Store(77)
	b.applyServerPosition(10, 10)
	readDone := make(chan []byte, 1)
	go func() {
		packet, _, err := wire.ReadPacket(server)
		if err != nil {
			readDone <- nil
			return
		}
		readDone <- packet
	}()

	if sent, err := b.sendMove(); err != nil || !sent {
		t.Fatalf("sendMove sent=%t err=%v", sent, err)
	}
	packet := <-readDone
	if len(packet) != 52 || wire.ParseHeader(packet).Type != wire.OpAction {
		t.Fatalf("expected an alternate movement plan: %x", packet)
	}
	x, y := binary.LittleEndian.Uint16(packet[24:26]), binary.LittleEndian.Uint16(packet[26:28])
	if x == 8 && y == 7 || x == 11 && y == 10 || x == 10 && y == 10 {
		t.Fatalf("movement ended at a rejected, occupied, or current tile: (%d,%d)", x, y)
	}
}

func TestReadLoopUsesSpawnFallbackAndRejectsBadPackets(t *testing.T) {
	t.Run("enter world fallback", func(t *testing.T) {
		client, server := net.Pipe()
		b := &bot{conn: client, counters: &loadCounters{}, entered: make(chan struct{}), config: RunConfig{SpawnX: 12, SpawnY: 34}}
		readDone := make(chan error, 1)
		go func() { readDone <- b.readLoop(context.Background()) }()
		if _, err := server.Write(loadtestServerPacket(wire.OpEnterWorld, 5, 12, 0, 0)); err != nil {
			t.Fatal(err)
		}
		_ = server.Close()
		if err := <-readDone; err != nil || b.confirmedX.Load() != 12 || b.confirmedY.Load() != 34 {
			t.Fatalf("read err=%v position=(%d,%d)", err, b.confirmedX.Load(), b.confirmedY.Load())
		}
	})
	t.Run("checksum", func(t *testing.T) {
		client, server := net.Pipe()
		b := &bot{conn: client, counters: &loadCounters{}}
		readDone := make(chan error, 1)
		go func() { readDone <- b.readLoop(context.Background()) }()
		packet := loadtestServerPacket(wire.OpEnterWorld, 5, 16, 1, 2)
		packet[3] ^= 1
		if _, err := server.Write(packet); err != nil {
			t.Fatal(err)
		}
		_ = server.Close()
		if err := <-readDone; err == nil || err.Error() != "invalid encrypted packet or checksum" {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("bad size", func(t *testing.T) {
		client, server := net.Pipe()
		b := &bot{conn: client, counters: &loadCounters{}}
		readDone := make(chan error, 1)
		go func() { readDone <- b.readLoop(context.Background()) }()
		if _, err := server.Write([]byte{0, 0}); err != nil {
			t.Fatal(err)
		}
		_ = server.Close()
		if err := <-readDone; !errors.Is(err, wire.ErrBadSize) {
			t.Fatalf("err=%v", err)
		}
	})
	t.Run("context deadline", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		cancel()
		b := &bot{conn: loadtestErrorConn{err: errors.New("closed")}, counters: &loadCounters{}}
		if err := b.readLoop(ctx); err != nil {
			t.Fatalf("deadline shutdown: %v", err)
		}
	})
	t.Run("expired read deadline", func(t *testing.T) {
		b := &bot{conn: loadtestErrorConn{err: loadtestTimeoutError{}}, counters: &loadCounters{}}
		ctx := deadlineContext{deadline: time.Now().Add(-time.Millisecond)}
		if err := b.readLoop(ctx); err != nil {
			t.Fatalf("expired context timeout: %v", err)
		}
	})
	t.Run("character login write failure", func(t *testing.T) {
		packet := loadtestServerPacket(wire.OpCharList, wire.SceneCharList, 12, 0, 0)
		b := &bot{conn: packetWriteFailConn{reader: bytes.NewReader(packet)}, counters: &loadCounters{}}
		if err := b.readLoop(context.Background()); err == nil {
			t.Fatal("failed character login write was ignored")
		}
	})
}

type loadtestErrorConn struct{ err error }

func (c loadtestErrorConn) Read([]byte) (int, error)       { return 0, c.err }
func (loadtestErrorConn) Write(p []byte) (int, error)      { return len(p), nil }
func (loadtestErrorConn) Close() error                     { return nil }
func (loadtestErrorConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (loadtestErrorConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (loadtestErrorConn) SetDeadline(time.Time) error      { return nil }
func (loadtestErrorConn) SetReadDeadline(time.Time) error  { return nil }
func (loadtestErrorConn) SetWriteDeadline(time.Time) error { return nil }

type loadtestTimeoutError struct{}

func (loadtestTimeoutError) Error() string   { return "i/o timeout" }
func (loadtestTimeoutError) Timeout() bool   { return true }
func (loadtestTimeoutError) Temporary() bool { return true }

type deadlineContext struct{ deadline time.Time }

func (c deadlineContext) Deadline() (time.Time, bool) { return c.deadline, true }
func (deadlineContext) Done() <-chan struct{}         { return nil }
func (deadlineContext) Err() error                    { return nil }
func (deadlineContext) Value(any) any                 { return nil }

type packetWriteFailConn struct{ reader *bytes.Reader }

func (c packetWriteFailConn) Read(p []byte) (int, error)     { return c.reader.Read(p) }
func (packetWriteFailConn) Write([]byte) (int, error)        { return 0, errors.New("write failed") }
func (packetWriteFailConn) Close() error                     { return nil }
func (packetWriteFailConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (packetWriteFailConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (packetWriteFailConn) SetDeadline(time.Time) error      { return nil }
func (packetWriteFailConn) SetReadDeadline(time.Time) error  { return nil }
func (packetWriteFailConn) SetWriteDeadline(time.Time) error { return nil }

func TestSendAttackAndMovementEdgeCases(t *testing.T) {
	if err := (&bot{}).send(nil); err == nil {
		t.Fatal("send without connection succeeded")
	}
	if sent, err := (&bot{}).sendAttack(); err != nil || sent {
		t.Fatalf("attack without visible target: %v", err)
	}
	for _, tc := range []struct {
		skill int
		want  uint16
		flag  byte
	}{
		{skill: 3, want: wire.OpAttackOne, flag: 1},
		{skill: -1, want: wire.OpAttackOne, flag: 0},
	} {
		client, server := net.Pipe()
		b := &bot{
			conn: client, counters: &loadCounters{}, config: RunConfig{Skill: tc.skill},
			targets: map[uint16]targetPosition{1000: {x: 8, y: 9}},
		}
		b.id.Store(7)
		b.applyServerPosition(4, 5)
		readDone := make(chan struct {
			packet []byte
			check  bool
			err    error
		}, 1)
		go func() {
			packet, check, err := wire.ReadPacket(server)
			readDone <- struct {
				packet []byte
				check  bool
				err    error
			}{packet, check, err}
		}()
		if sent, err := b.sendAttack(); err != nil || !sent {
			t.Fatal(err)
		}
		got := <-readDone
		if got.err != nil || !got.check || wire.ParseHeader(got.packet).Type != tc.want || got.packet[30] != tc.flag {
			t.Fatalf("skill=%d packet=%x check=%t err=%v", tc.skill, got.packet, got.check, got.err)
		}
		_ = client.Close()
		_ = server.Close()
	}

	botWithoutTarget := &bot{counters: &loadCounters{}}
	if sent, err := botWithoutTarget.sendMove(); err != nil || sent {
		t.Fatal(err)
	}
	standing := &bot{counters: &loadCounters{}, targets: map[uint16]targetPosition{1000: {x: 20, y: 30}}}
	standing.applyServerPosition(20, 30)
	if sent, err := standing.sendMove(); err != nil || sent {
		t.Fatal(err)
	}
	blocked := &bot{
		config: RunConfig{Terrain: model.TerrainMap{
			Height: make([]byte, model.TerrainCells), Attribute: bytes.Repeat([]byte{0x02}, model.AttributeCells),
		}},
		counters: &loadCounters{}, targets: map[uint16]targetPosition{1000: {x: 2, y: 2}},
	}
	blocked.applyServerPosition(1, 1)
	if sent, err := blocked.sendMove(); err != nil || sent {
		t.Fatal(err)
	}
	moveClient, moveServer := net.Pipe()
	_ = moveServer.Close()
	failedMove := &bot{
		conn: moveClient, counters: &loadCounters{},
		targets: map[uint16]targetPosition{1000: {x: 11, y: 10}},
	}
	failedMove.applyServerPosition(10, 10)
	if sent, err := failedMove.sendMove(); err == nil || sent {
		t.Fatal("failed move write was ignored")
	}
	_ = moveClient.Close()
	if chebyshevDistance(1, 1, 2, 4) != 3 || signLoadtest(-1) != -1 || signLoadtest(1) != 1 || signLoadtest(0) != 0 {
		t.Fatal("distance or direction helper regression")
	}
}

func TestSendKeyWrapAndWriteFailure(t *testing.T) {
	client, server := net.Pipe()
	b := &bot{conn: client, counters: &loadCounters{}, key: 255}
	packet := wire.Build(wire.OpAction, 1, 52)
	readDone := make(chan error, 1)
	go func() {
		got, checksum, err := wire.ReadPacket(server)
		if err == nil && (!checksum || wire.ParseHeader(got).Type != wire.OpAction) {
			err = errors.New("invalid sent action")
		}
		readDone <- err
	}()
	if err := b.send(packet); err != nil {
		t.Fatal(err)
	}
	if err := <-readDone; err != nil || b.key != 1 {
		t.Fatalf("read err=%v key=%d", err, b.key)
	}
	_ = client.Close()
	_ = server.Close()

	client, server = net.Pipe()
	b = &bot{conn: client, counters: &loadCounters{}}
	_ = server.Close()
	err := b.send(wire.Build(wire.OpAction, 1, 52))
	if err == nil || b.counters.bytesSent.Load() != 0 {
		t.Fatalf("write err=%v bytes=%d", err, b.counters.bytesSent.Load())
	}
	_ = client.Close()
}

func TestActivityLoopStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	(&bot{counters: &loadCounters{}}).activityLoop(ctx)
}

func TestActivityLoopReturnsPacketWriteFailure(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	b := &bot{conn: packetWriteFailConn{}, counters: &loadCounters{},
		targets: map[uint16]targetPosition{1000: {x: 12, y: 10}}}
	b.applyServerPosition(10, 10)
	var writeErr *loadtestWriteError
	if err := b.activityLoop(ctx); !errors.As(err, &writeErr) {
		t.Fatalf("expected a packet write failure, got %v", err)
	}
	if b.counters.attacks.Load() != 0 {
		t.Fatal("failed attack was counted as sent")
	}
}

func TestActivityLoopSendsMovementAndAttack(t *testing.T) {
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	counters := &loadCounters{}
	b := &bot{
		conn: client, counters: counters, config: RunConfig{MovePercent: 100, Skill: -1},
		targets: map[uint16]targetPosition{1000: {x: 101, y: 100}},
		rng:     mathrand.New(mathrand.NewSource(1)),
	}
	b.applyServerPosition(100, 100)
	readDone := make(chan error, 1)
	go func() {
		for range 2 {
			packet, checksum, err := wire.ReadPacket(server)
			if err != nil {
				readDone <- err
				return
			}
			if !checksum {
				readDone <- errors.New("bad outgoing checksum")
				return
			}
			if typ := wire.ParseHeader(packet).Type; typ != wire.OpAction && typ != wire.OpAttackOne {
				readDone <- errors.New("unexpected bot packet")
				return
			}
		}
		readDone <- nil
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 1150*time.Millisecond)
	defer cancel()
	b.activityLoop(ctx)
	if err := <-readDone; err != nil {
		t.Fatal(err)
	}
	if counters.moves.Load() != 1 || counters.attacks.Load() != 1 {
		t.Fatalf("moves=%d attacks=%d", counters.moves.Load(), counters.attacks.Load())
	}
}

func loadtestServerPacket(typ, id uint16, size int, x, y uint16) []byte {
	packet := wire.Build(typ, id, size)
	if size >= 16 {
		binary.LittleEndian.PutUint16(packet[12:14], x)
		binary.LittleEndian.PutUint16(packet[14:16], y)
	}
	wire.FinishPacket(packet, 1)
	return packet
}
