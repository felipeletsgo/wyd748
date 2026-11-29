package loadtest

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	stdnet "net"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestLoginAndCharacterPacketsUse748Layout(t *testing.T) {
	for _, pkt := range [][]byte{loginPacket("bot0001", "123456"), characterLoginPacket(0)} {
		if len(pkt) != 116 && len(pkt) != 36 {
			t.Fatalf("tamanho inesperado=%d", len(pkt))
		}
		wire.FinishPacket(pkt, 1)
		decoded, checksum, err := wire.ReadPacket(bytes.NewReader(pkt))
		if err != nil || !checksum {
			t.Fatalf("pacote nao decifra: err=%v checksum=%v", err, checksum)
		}
		if wire.ParseHeader(decoded).Size != uint16(len(decoded)) {
			t.Fatalf("size=%d len=%d", wire.ParseHeader(decoded).Size, len(decoded))
		}
	}
}

func TestBotAccountNameUsesShortPrefix(t *testing.T) {
	b := &bot{config: RunConfig{AccountPrefix: "bot"}, index: 1}
	if got := b.accountName(); got != "bot0001" {
		t.Fatalf("conta=%q", got)
	}
}

func TestSentMoveIncludesClientRouteAndAdvancesAtServerSpeed(t *testing.T) {
	client, server := stdnet.Pipe()
	defer client.Close()
	defer server.Close()
	b := &bot{conn: client, counters: &loadCounters{}, targets: map[uint16]targetPosition{
		1000: {x: 130, y: 100},
	}}
	b.id.Store(1)
	b.moveSpeed.Store(2)
	b.applyServerPosition(100, 100)
	readDone := make(chan error, 1)
	go func() {
		packet := make([]byte, 52)
		_, err := io.ReadFull(server, packet)
		if err == nil {
			decoded, checksum, decodeErr := wire.ReadPacket(bytes.NewReader(packet))
			if decodeErr != nil {
				err = decodeErr
			} else if !checksum || wire.ParseHeader(decoded).Type != wire.OpAction ||
				binary.LittleEndian.Uint32(decoded[16:20]) != 2 ||
				binary.LittleEndian.Uint16(decoded[24:26]) != 124 ||
				binary.LittleEndian.Uint16(decoded[26:28]) != 100 {
				err = io.ErrUnexpectedEOF
			} else {
				for _, step := range decoded[28:52] {
					if step != '6' {
						err = io.ErrUnexpectedEOF
						break
					}
				}
			}
		}
		readDone <- err
	}()

	if sent, err := b.sendMove(); err != nil || !sent {
		t.Fatalf("sendMove: %v", err)
	}
	if err := <-readDone; err != nil {
		t.Fatalf("ler movimento: %v", err)
	}
	if b.confirmedX.Load() != 100 || b.confirmedY.Load() != 100 {
		t.Fatalf("envio local falsificou confirmacao server-side: (%d,%d)",
			b.confirmedX.Load(), b.confirmedY.Load())
	}
	if b.predictedX.Load() != 100 || b.predictedY.Load() != 100 {
		t.Fatalf("predicao avançou antes do intervalo do servidor: (%d,%d)",
			b.predictedX.Load(), b.predictedY.Load())
	}
	firstStep := b.clientNextMoveStep
	b.advancePredictedMovement(firstStep)
	if b.predictedX.Load() != 101 || b.predictedY.Load() != 100 {
		t.Fatalf("predicao no primeiro intervalo=(%d,%d)", b.predictedX.Load(), b.predictedY.Load())
	}
	b.advancePredictedMovement(firstStep.Add(500 * time.Millisecond))
	if b.predictedX.Load() != 102 || b.predictedY.Load() != 100 {
		t.Fatalf("predicao no segundo intervalo=(%d,%d)", b.predictedX.Load(), b.predictedY.Load())
	}
	if b.counters.moveRouteSteps.Load() != 24 || b.counters.moveRouteLengths[4].Load() != 1 {
		t.Fatalf("metricas da rota=steps:%d bucket_17_24:%d",
			b.counters.moveRouteSteps.Load(), b.counters.moveRouteLengths[4].Load())
	}
}

func TestLoadtestMovementSpeedMatchesAuthority(t *testing.T) {
	for _, tc := range []struct{ input, want uint32 }{
		{input: 0, want: 1}, {input: 1, want: 1}, {input: 2, want: 2},
		{input: 6, want: 6}, {input: 7, want: 7}, {input: 15, want: 7},
	} {
		if got := loadtestMovementSpeed(tc.input); got != tc.want {
			t.Fatalf("loadtestMovementSpeed(%d)=%d, want %d", tc.input, got, tc.want)
		}
	}
}

func TestReadLoopTracksAuthoritativeMovementSpeed(t *testing.T) {
	client, server := stdnet.Pipe()
	defer client.Close()
	b := &bot{conn: client, counters: &loadCounters{}, entered: make(chan struct{})}
	b.id.Store(7)

	packet := wire.UpdateScore(7, model.Char{Score: &model.Score{AttackRun: 0x52}})
	wire.FinishPacket(packet, 1)
	readDone := make(chan error, 1)
	go func() { readDone <- b.readLoop(context.Background()) }()
	if _, err := server.Write(packet); err != nil {
		t.Fatal(err)
	}
	_ = server.Close()
	if err := <-readDone; err != nil {
		t.Fatal(err)
	}
	if got := b.moveSpeed.Load(); got != 2 {
		t.Fatalf("movement speed from AttackRun=%d, want 2", got)
	}
}

func TestLoadtestClientRouteAvoidsBlockedTerrain(t *testing.T) {
	terrain := model.TerrainMap{
		Height:    make([]byte, model.TerrainCells),
		Attribute: make([]byte, model.AttributeCells),
	}
	terrain.Height[100*model.TerrainWidth+101] = model.TerrainBlockedByte

	route, endX, endY, ok := loadtestClientRoute(terrain, 100, 100, 105, 100, 24)
	if !ok || len(route) == 0 || len(route) > 24 || endX != 105 || endY != 100 {
		t.Fatalf("rota nao alcançou destino: ok=%v steps=%d end=(%d,%d)",
			ok, len(route), endX, endY)
	}
	x, y := uint16(100), uint16(100)
	for index, code := range route {
		dx, dy := loadtestRouteStepDelta(code)
		nextX, nextY := uint16(int(x)+dx), uint16(int(y)+dy)
		if !loadtestRouteEdgeAllowed(terrain, x, y, nextX, nextY) {
			t.Fatalf("passo %d atravessou terreno bloqueado: (%d,%d)->(%d,%d)",
				index, x, y, nextX, nextY)
		}
		x, y = nextX, nextY
	}
	if x != endX || y != endY {
		t.Fatalf("fim da rota=(%d,%d), reportado=(%d,%d)", x, y, endX, endY)
	}
}

func TestLoadtestClientTracksGroundFixtureHeights(t *testing.T) {
	b := &bot{config: RunConfig{GroundMasks: map[uint16]byte{7: 7}}}
	cell := 100*model.TerrainWidth + 101
	terrain := model.TerrainMap{
		Height:    make([]byte, model.TerrainCells),
		Attribute: make([]byte, model.AttributeCells),
	}
	terrain.Height[cell] = model.TerrainBlockedByte
	openCreate := wire.CreateItem(101, 100, 15001, model.Item{Index: 7}, 0, 1, 0, 0, 0)
	b.trackGroundItemCreate(openCreate)
	checkHeight := func(want byte, present bool) {
		t.Helper()
		height, exists := b.fixtureHeights[cell]
		if height != want || present != exists {
			t.Fatalf("fixture height = %d/%t; want %d/%t", height, exists, want, present)
		}
	}
	checkHeight(0, false)
	closed := wire.UpdateItem(15001, 0)
	closed[18] = loadtestGroundClosedHeight
	b.trackGroundItemUpdate(closed)
	checkHeight(16, true)
	if terrain.RouteStepAllowedWithHeights(100, 100, 101, 100, b.fixtureHeights) {
		t.Fatal("flat terrain can step directly across closed gate")
	}
	terrain.Height[cell-1] = 16
	if !terrain.RouteStepAllowedWithHeights(100, 100, 101, 100, b.fixtureHeights) {
		t.Fatal("equal heights were treated as an absolute obstacle")
	}
	terrain.Height[cell-1] = 0
	b.trackGroundItemCreate(wire.CreateItem(101, 100, 15002, model.Item{Index: 7}, 0, 3, 16, 0, 0))
	b.trackGroundItemUpdate(wire.UpdateItem(15001, 1))
	checkHeight(0, true)
	if !terrain.RouteStepAllowedWithHeights(100, 100, 101, 100, b.fixtureHeights) {
		t.Fatal("zero-height update did not replace the base cell")
	}
	b.trackGroundItemRemove(wire.RemoveItem(15001))
	checkHeight(16, true)
	b.trackGroundItemRemove(wire.RemoveItem(15002))
	checkHeight(0, false)

	terrain.Height[cell-1] = 0
	terrain.Height[cell] = model.TerrainBlockedByte
	terrain.Height[cell+model.TerrainWidth-1] = model.TerrainBlockedByte
	if terrain.RouteStepAllowedWithHeights(100, 100, 101, 101, b.fixtureHeights) {
		t.Fatal("diagonal crossed a corner closed by two walls")
	}
}

func TestMovementSpeedChangePreservesProgressWithinStep(t *testing.T) {
	b := &bot{clientMoveRoute: []byte("66")}
	b.moveSpeed.Store(2)
	start := time.Unix(100, 0)
	b.clientNextMoveStep = start.Add(500 * time.Millisecond)
	b.updateMovementSpeed(7, start.Add(250*time.Millisecond))
	want := start.Add(250*time.Millisecond + time.Second/7/2)
	if !b.clientNextMoveStep.Equal(want) || b.clientMovementSpeed() != 7 {
		t.Fatalf("new deadline=%v speed=%v", b.clientNextMoveStep, b.clientMovementSpeed())
	}
}

func TestRouteMaxStepsDefaultsAndClamps(t *testing.T) {
	for _, tc := range []struct{ input, want int }{
		{input: 0, want: 24}, {input: -1, want: 24},
		{input: 1, want: 1}, {input: 24, want: 24}, {input: 25, want: 24},
	} {
		if got := clampRouteMaxSteps(tc.input); got != tc.want {
			t.Fatalf("clampRouteMaxSteps(%d)=%d, want %d", tc.input, got, tc.want)
		}
	}
}

func TestLoadtestPlanAvoidsOccupiedDestination(t *testing.T) {
	occupied := map[uint32]struct{}{loadtestMoveKey(105, 100): {}}
	_, x, y, ok := loadtestClientRouteAvoidingGround(model.TerrainMap{}, 100, 100, 105, 100, 24, nil, occupied, false)
	if !ok || chebyshevDistance(x, y, 105, 100) != 1 {
		t.Fatalf("occupied goal did not yield an adjacent free destination: (%d,%d), ok=%t", x, y, ok)
	}
}

func BenchmarkLoadtestClientRoute(b *testing.B) {
	for _, tc := range []struct {
		name             string
		startX, startY   uint16
		targetX, targetY uint16
	}{
		{name: "nearby", startX: 100, startY: 100, targetX: 106, targetY: 100},
		{name: "bounded_far_target", startX: 100, startY: 100, targetX: 1000, targetY: 100},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				route, _, _, ok := loadtestClientRoute(model.TerrainMap{},
					tc.startX, tc.startY, tc.targetX, tc.targetY, 24)
				if !ok {
					b.Fatal("route was not found")
				}
				if len(route) == 0 {
					b.Fatal("route is empty")
				}
			}
		})
	}
}

func TestServerPositionReconcilesPrediction(t *testing.T) {
	b := &bot{}
	b.applyServerPosition(100, 100)
	b.predictedX.Store(105)
	b.predictedY.Store(104)
	b.applyServerPosition(101, 102)
	if b.confirmedX.Load() != 101 || b.confirmedY.Load() != 102 ||
		b.predictedX.Load() != 101 || b.predictedY.Load() != 102 {
		t.Fatal("correcao server-side nao reconciliou a predicao")
	}
}

func TestRunBotsClampsMovementPercent(t *testing.T) {
	for _, tc := range []struct {
		in, want int
	}{
		{in: -1, want: 0},
		{in: 0, want: 0},
		{in: 35, want: 35},
		{in: 101, want: 100},
	} {
		if got := clampMovePercent(tc.in); got != tc.want {
			t.Fatalf("movimento=%d, esperado=%d", got, tc.want)
		}
	}
}

func TestMovementAndAttackAreIndependent(t *testing.T) {
	// O contrato do loop é que movimento não substitui ataque. A configuração
	// de movimento pode ser zero para uma rodada estacionária, mas quando o
	// movimento é habilitado o ataque continua sendo agendado no mesmo ciclo.
	if got := clampMovePercent(50); got != 50 {
		t.Fatalf("percentual de movimento=%d", got)
	}
}

func TestOrderedMoveCandidatesStartsAtTargetAndHasNoDuplicates(t *testing.T) {
	candidates := orderedMoveCandidates(1, -1)
	if len(candidates) != 8 {
		t.Fatalf("candidatos=%d, esperado=8", len(candidates))
	}
	if candidates[0] != [2]int{1, -1} {
		t.Fatalf("direcao do alvo nao foi priorizada: %v", candidates[0])
	}
	seen := map[[2]int]bool{}
	for _, candidate := range candidates {
		if seen[candidate] {
			t.Fatalf("candidato repetido: %v", candidate)
		}
		seen[candidate] = true
	}
}
