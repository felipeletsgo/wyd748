package game

import (
	"encoding/binary"
	"math/rand/v2"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestValidateInboundCommandAcceptsObservedAttackOne96Layout(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Attack96", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	packet := inboundPacket(wire.OpAttackOne, attackOneObservedExtendedSize)

	if !w.validateInboundCommand(p.Session, packet) {
		t.Fatal("0x39D de 96 bytes observado no client 7.48 foi recusado")
	}
	if state := w.security[p.Session]; state != nil && state.violations != 0 {
		t.Fatalf("0x39D/96 valido foi contabilizado como violacao: %+v", state)
	}
}

func TestShortTerrainRouteAvoidsBlockedCellsAndHonorsBounds(t *testing.T) {
	w := inlineWorld(&World{terrain: loadedFlatTerrain()})
	route, ok := w.shortTerrainRoute(100, 100, 104, 100, 4)
	if !ok || len(route) != 4 {
		t.Fatalf("shortest route=%q ok=%t, want four steps", route, ok)
	}
	w.terrain.Height[100*model.TerrainWidth+102] = model.TerrainBlockedByte
	route, ok = w.shortTerrainRoute(100, 100, 104, 100, 6)
	if !ok || len(route) != 4 {
		t.Fatalf("detour route=%q ok=%t, want a four-step shortest path", route, ok)
	}
	x, y := uint16(100), uint16(100)
	for index, step := range route {
		dx, dy := routeDirections[step][0], routeDirections[step][1]
		nextX, nextY := uint16(int(x)+dx), uint16(int(y)+dy)
		if !w.terrain.RouteHeightCompatible(x, y, nextX, nextY) {
			t.Fatalf("route step %d crosses blocked terrain: (%d,%d)->(%d,%d)",
				index, x, y, nextX, nextY)
		}
		x, y = nextX, nextY
	}
	if x != 104 || y != 100 {
		t.Fatalf("detour ends at (%d,%d), want (104,100)", x, y)
	}
	if _, ok := w.shortTerrainRoute(100, 100, 104, 100, 3); ok {
		t.Fatal("detour longer than limit was accepted")
	}
}

func TestPlayerMovementUsesSameDiagonalRuleForEveryRoute(t *testing.T) {
	const x, y = uint16(2100), uint16(2100)
	terrain := loadedFlatTerrain()
	setSides := func(east, south byte) {
		terrain.Height[int(y)*model.TerrainWidth+int(x+1)] = east
		terrain.Height[int(y+1)*model.TerrainWidth+int(x)] = south
	}
	packet := func(opcode uint16) []byte {
		pkt := inboundPacket(opcode, 52)
		binary.LittleEndian.PutUint16(pkt[12:14], x)
		binary.LittleEndian.PutUint16(pkt[14:16], y)
		binary.LittleEndian.PutUint16(pkt[24:26], x+1)
		binary.LittleEndian.PutUint16(pkt[26:28], y+1)
		return pkt
	}
	for _, tc := range []struct {
		name         string
		east, south  byte
		wantMovement bool
	}{
		{name: "closed by walls", east: model.TerrainBlockedByte, south: model.TerrainBlockedByte},
		{name: "closed by slopes", east: 8, south: 248},
		{name: "one reachable side", east: model.TerrainBlockedByte, south: 249, wantMovement: true},
		{name: "flat", wantMovement: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			w.terrain = terrain
			setSides(tc.east, tc.south)
			if route, ok := w.shortTerrainRoute(x, y, x+1, y+1, 1); ok != tc.wantMovement || (ok && string(route) != "9") {
				t.Errorf("one-step search = %q, %t, want diagonal allowed=%t", route, ok, tc.wantMovement)
			}
			move := packet(wire.OpAction)
			move[28] = '9'
			w.onMove(p.Session, move)
			if p.MovePublished != tc.wantMovement {
				t.Errorf("explicit route published=%t, want %t", p.MovePublished, tc.wantMovement)
			}
			clearPublishedPlayerMove(p)
			w.onActionStop(p.Session, packet(wire.OpActionStop))
			if p.MovePublished != tc.wantMovement {
				t.Errorf("reconstructed stop published=%t, want %t", p.MovePublished, tc.wantMovement)
			}
		})
	}

	t.Run("terrain changes after admission", func(t *testing.T) {
		w, p, _ := handlerTestWorld(t)
		clock := newFakeClock(time.Unix(100, 0))
		w.terrain, w.clock = terrain, clock
		setSides(0, 0)
		move := packet(wire.OpAction)
		move[28] = '9'
		w.onMove(p.Session, move)
		if !p.MovePublished {
			t.Fatal("initial diagonal did not queue")
		}
		setSides(model.TerrainBlockedByte, model.TerrainBlockedByte)
		if _, _, _, ok := w.validatedActionStopRoute(p, packet(wire.OpActionStop)); ok {
			t.Error("stop reused a now-blocked prefix")
		}
		clock.Advance(movementStepInterval(p))
		w.advancePlayerMovement(p, clock.Now())
		if p.X != x || p.Y != y || p.Char.X != x || p.Char.Y != y || p.MovePublished {
			t.Fatalf("scheduled diagonal crossed a closed corner: (%d,%d), published=%t", p.X, p.Y, p.MovePublished)
		}
	})
}

// The search bound must not change which route the server accepts or walks.
func TestShortTerrainRouteBoundKeepsTheResult(t *testing.T) {
	terrain := loadedFlatTerrain()
	w := inlineWorld(&World{terrain: terrain})
	rng := rand.New(rand.NewPCG(7, 48))
	for y := uint16(280); y < 320; y++ {
		for x := uint16(280); x < 320; x++ {
			if rng.IntN(100) < 35 {
				terrain.Height[int(y)*model.TerrainWidth+int(x)] = model.TerrainBlockedByte
			}
		}
	}
	found := 0
	for range 4000 {
		fromX, fromY := uint16(280+rng.IntN(40)), uint16(280+rng.IntN(40))
		toX, toY := uint16(280+rng.IntN(40)), uint16(280+rng.IntN(40))
		limit := 1 + rng.IntN(maxMovementVisualBridge)
		want, wantOK := referenceTerrainRoute(w, fromX, fromY, toX, toY, limit)
		got, ok := w.shortTerrainRoute(fromX, fromY, toX, toY, limit)
		if ok != wantOK || string(got) != string(want) {
			t.Fatalf("(%d,%d)->(%d,%d) in %d: got %q %t, want %q %t", fromX, fromY, toX, toY, limit, got, ok, want, wantOK)
		}
		if ok && len(got) > int(chebyshev(fromX, fromY, toX, toY)) {
			found++
		}
	}
	if found < 100 {
		t.Fatalf("only %d routes went around an obstacle", found)
	}
}

// referenceTerrainRoute is a complete breadth-first search without the bound.
func referenceTerrainRoute(w *World, fromX, fromY, toX, toY uint16, limit int) ([]byte, bool) {
	type cell struct{ x, y uint16 }
	from, to := cell{fromX, fromY}, cell{toX, toY}
	if from == to {
		return nil, true
	}
	if !w.terrain.Walkable(fromX, fromY) || !w.terrain.Walkable(toX, toY) {
		return nil, false
	}
	routes, queue := map[cell]string{from: ""}, []cell{from}
	for len(queue) > 0 {
		at := queue[0]
		queue = queue[1:]
		if len(routes[at]) >= limit {
			continue
		}
		for _, step := range []struct {
			code   string
			dx, dy int
		}{{"2", 0, -1}, {"3", 1, -1}, {"6", 1, 0}, {"9", 1, 1}, {"8", 0, 1}, {"7", -1, 1}, {"4", -1, 0}, {"1", -1, -1}} {
			next := cell{uint16(int(at.x) + step.dx), uint16(int(at.y) + step.dy)}
			if _, seen := routes[next]; seen || !w.terrain.RouteStepAllowed(at.x, at.y, next.x, next.y) {
				continue
			}
			routes[next] = routes[at] + step.code
			if next == to {
				return []byte(routes[next]), true
			}
			queue = append(queue, next)
		}
	}
	return nil, false
}

func BenchmarkShortTerrainRoute(b *testing.B) {
	w := inlineWorld(&World{terrain: loadedFlatTerrain()})
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		route, ok := w.shortTerrainRoute(100, 100, 148, 100, maxMovementVisualBridge)
		settleWrites(w)
		if !ok || len(route) != maxMovementVisualBridge {
			b.Fatalf("route=%q ok=%t", route, ok)
		}
	}
}

func TestValidateInboundCommandStillRejectsArbitraryAttackOneTail(t *testing.T) {
	p, _ := networkedTestPlayer(1, "AttackTail", 2100, 2100)
	w := worldWithNetworkedPlayers(p)

	if w.validateInboundCommand(p.Session, inboundPacket(wire.OpAttackOne, 80)) {
		t.Fatal("0x39D com tamanho nao observado foi aceito")
	}
}

func TestMovementReconcilesObservedVisualLeadWithoutTeleport(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.terrain = loadedFlatTerrain()
	p.X, p.Y = 1115, 1706
	p.Char.X, p.Char.Y = p.X, p.Y

	// Reproduz a primeira recusa do log real:
	// auth=(1115,1706) pos=(1128,1708) target=(1134,1708) route="666666".
	move := make([]byte, 52)
	binary.LittleEndian.PutUint16(move[12:14], 1128)
	binary.LittleEndian.PutUint16(move[14:16], 1708)
	binary.LittleEndian.PutUint32(move[16:20], 6)
	binary.LittleEndian.PutUint16(move[24:26], 1134)
	binary.LittleEndian.PutUint16(move[26:28], 1708)
	copy(move[28:34], []byte("666666"))

	_, _, wireRoute, authorityRoute, ok := w.validatedPlayerMoveRoute(p, move)
	if !ok {
		t.Fatal("plano legitimo com 13 tiles de lead visual foi recusado")
	}
	if len(wireRoute) != 6 {
		t.Fatalf("wire route=%d, want 6", len(wireRoute))
	}
	if len(authorityRoute) <= len(wireRoute) || len(authorityRoute) > maxMovementQueuedSteps {
		t.Fatalf("ponte autoritativa invalida: wire=%d authority=%d", len(wireRoute), len(authorityRoute))
	}
	if p.X != 1115 || p.Y != 1706 {
		t.Fatalf("reconciliacao promoveu PosX/Y do client como teleporte: (%d,%d)", p.X, p.Y)
	}
}

func TestMovementAcceptsObservedTwentyFiveTileVisualLeadWithoutTeleport(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.terrain = loadedFlatTerrain()
	p.X, p.Y = 1115, 1706
	p.Char.X, p.Char.Y = p.X, p.Y

	move := make([]byte, 52)
	binary.LittleEndian.PutUint16(move[12:14], 1140) // 25 tiles a frente.
	binary.LittleEndian.PutUint16(move[14:16], 1706)
	binary.LittleEndian.PutUint16(move[24:26], 1141)
	binary.LittleEndian.PutUint16(move[26:28], 1706)
	move[28] = '6'

	_, _, wireRoute, authorityRoute, ok := w.validatedPlayerMoveRoute(p, move)
	if !ok {
		t.Fatal("lead visual real de 25 tiles foi recusado por apenas um tile")
	}
	if len(wireRoute) != 1 || len(authorityRoute) != 26 ||
		len(authorityRoute) > maxMovementQueuedSteps {
		t.Fatalf("fila reconciliada invalida: wire=%d authority=%d",
			len(wireRoute), len(authorityRoute))
	}
	if p.X != 1115 || p.Y != 1706 {
		t.Fatalf("ponte de 25 tiles virou teleporte: (%d,%d)", p.X, p.Y)
	}
}

func TestMovementStillRejectsVisualLeadBeyondAuthorityQueue(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.terrain = loadedFlatTerrain()
	p.X, p.Y = 1115, 1706
	p.Char.X, p.Char.Y = p.X, p.Y

	move := make([]byte, 52)
	binary.LittleEndian.PutUint16(move[12:14], p.X+maxMovementQueuedSteps)
	binary.LittleEndian.PutUint16(move[14:16], p.Y)
	binary.LittleEndian.PutUint16(move[24:26], p.X+maxMovementQueuedSteps+1)
	binary.LittleEndian.PutUint16(move[26:28], p.Y)
	move[28] = '6'

	if _, _, _, _, ok := w.validatedPlayerMoveRoute(p, move); ok {
		t.Fatal("ponte mais rota acima da fila autoritativa foi aceita")
	}
}

func TestMovementRejectsVisualBridgeThroughBlockedTerrain(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.terrain = loadedFlatTerrain()
	p.X, p.Y = 1115, 1706
	p.Char.X, p.Char.Y = p.X, p.Y

	// A parede excede o raio da busca nos dois sentidos; origem e destino ficam
	// caminhaveis, mas nenhuma ponte de ate 48 passos consegue atravessa-la.
	for y := int(p.Y) - maxMovementVisualBridge; y <= int(p.Y)+maxMovementVisualBridge; y++ {
		w.terrain.Height[y*model.TerrainWidth+int(p.X)+1] = model.TerrainBlockedByte
	}
	move := make([]byte, 52)
	binary.LittleEndian.PutUint16(move[12:14], p.X+2)
	binary.LittleEndian.PutUint16(move[14:16], p.Y)
	binary.LittleEndian.PutUint16(move[24:26], p.X+3)
	binary.LittleEndian.PutUint16(move[26:28], p.Y)
	move[28] = '6'

	if _, _, _, _, ok := w.validatedPlayerMoveRoute(p, move); ok {
		t.Fatal("ponte visual atravessou terreno bloqueado")
	}
}

func TestMovementAcceptsObservedSpeedSevenReplanSequence(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.terrain = loadedFlatTerrain()
	clock := newFakeClock(time.Unix(100, 0))
	w.clock = clock
	p.X, p.Y = 2253, 2098
	p.Char.X, p.Char.Y = p.X, p.Y
	p.Char.Score.AttackRun = 7
	applyScore(p.Char)

	// Sequencia que causou as recusas em cascata no client real. Cada Pos e a
	// posicao visual corrente usada pelo 7.48 ao substituir a rota em andamento.
	plans := []struct {
		startX, startY   uint16
		targetX, targetY uint16
		route            string
	}{
		{2278, 2101, 2282, 2101, "6666"},
		{2285, 2102, 2288, 2100, "336"},
		{2298, 2101, 2303, 2099, "33666"},
		{2306, 2100, 2310, 2096, "3333"},
		{2314, 2103, 2319, 2102, "36666"},
		{2321, 2096, 2326, 2095, "36666"},
		{2329, 2091, 2336, 2091, "6666666"},
		{2337, 2094, 2344, 2091, "3336666"},
		{2345, 2096, 2351, 2094, "336666"},
		{2353, 2097, 2360, 2098, "9666666"},
		{2361, 2099, 2368, 2101, "9966666"},
	}
	for index, plan := range plans {
		if index > 0 {
			clock.Advance(time.Second)
			w.advancePlayerMovement(p, clock.Now())
		}
		move := make([]byte, 52)
		binary.LittleEndian.PutUint16(move[12:14], plan.startX)
		binary.LittleEndian.PutUint16(move[14:16], plan.startY)
		binary.LittleEndian.PutUint32(move[16:20], 7)
		binary.LittleEndian.PutUint16(move[24:26], plan.targetX)
		binary.LittleEndian.PutUint16(move[26:28], plan.targetY)
		copy(move[28:], plan.route)
		w.onMove(p.Session, move)

		if state := w.security[p.Session]; state != nil && state.violations != 0 {
			t.Fatalf("plano %d contou violacao legitima: %+v", index+1, state)
		}
		if !p.MovePublished || p.MovePublishedTargetX != plan.targetX ||
			p.MovePublishedTargetY != plan.targetY {
			t.Fatalf("plano %d foi recusado: moving=%v target=(%d,%d)", index+1,
				p.MovePublished, p.MovePublishedTargetX, p.MovePublishedTargetY)
		}
	}

	clock.Advance(10 * time.Second)
	w.advancePlayerMovement(p, clock.Now())
	if p.X != 2368 || p.Y != 2101 || p.MovePublished {
		t.Fatalf("sequencia nao terminou pelo relogio autoritativo: (%d,%d) moving=%v",
			p.X, p.Y, p.MovePublished)
	}
}

func TestMoveStopAcceptsNativeVisualPositionWithoutRepositioning(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.terrain = loadedFlatTerrain()
	p.X, p.Y = 2253, 2098
	p.Char.X, p.Char.Y = p.X, p.Y

	// Mesmo sem o 0x366 intermediario, a posicao visual plausivel do 0x2CB nao
	// e uma tentativa de teleporte: o handler deve apenas parar na autoridade.
	moveStop := make([]byte, 36)
	binary.LittleEndian.PutUint32(moveStop[20:24], 2278)
	binary.LittleEndian.PutUint32(moveStop[24:28], 2101)
	w.onMoveStop(p.Session, moveStop)

	if state := w.security[p.Session]; state != nil && state.violations != 0 {
		t.Fatalf("MoveStop visual legitimo contou violacao: %+v", state)
	}
	if p.X != 2253 || p.Y != 2098 {
		t.Fatalf("MoveStop promoveu coordenada visual: (%d,%d)", p.X, p.Y)
	}
}

func TestMoveStopStillRejectsVisualPositionBeyondAuthorityQueue(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.terrain = loadedFlatTerrain()

	moveStop := make([]byte, 36)
	binary.LittleEndian.PutUint32(moveStop[20:24], uint32(p.X)+maxMovementQueuedSteps+1)
	binary.LittleEndian.PutUint32(moveStop[24:28], uint32(p.Y))
	w.onMoveStop(p.Session, moveStop)

	if state := w.security[p.Session]; state == nil || state.violations != 1 {
		t.Fatalf("MoveStop absurdo nao contou violacao: %+v", state)
	}
	if p.X != 2100 || p.Y != 2100 {
		t.Fatalf("MoveStop absurdo reposicionou autoridade: (%d,%d)", p.X, p.Y)
	}
}
