package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestSameCellPlayerMoveRecomputesMobActivation(t *testing.T) {
	w := &World{clock: realClock{}}
	p := &Player{
		ID:      1,
		InWorld: true,
		X:       0,
		Y:       8,
		Char: &model.Char{Score: &model.Score{
			Version: model.ScoreVersion,
			MaxHP:   100,
			CurHP:   100,
		}},
	}
	w.updatePlayerSpatial(p)

	m := &Mob{
		ID: 1000,
		X:  mobActivationRange + 11,
		Y:  8,
		Def: &model.NPCDef{
			Tipo: model.TipoMonstro,
			Score: &model.Score{
				Version: model.ScoreVersion,
				MaxHP:   100,
			},
		},
	}
	w.registerMobSpatial(m)
	if m.Awake {
		t.Fatal("mob woke outside the activation range")
	}

	// Both moves stay in the same spatial cell and cross the exact wake edge.
	p.X = 10
	w.updatePlayerSpatial(p)
	if m.Awake {
		t.Fatal("mob woke one tile outside the activation range")
	}
	p.X = 11
	w.updatePlayerSpatial(p)
	if !m.Awake {
		t.Fatal("same-cell movement did not wake a mob at the activation range")
	}
	if w.activeMobs[m.ID] != m {
		t.Fatal("mob acordado nao entrou no indice activeMobs")
	}
	w.tickMobCombat(w.now(), 0, 1, true)
	if !m.Awake || m.TargetID != 0 || !m.NextAttack.IsZero() {
		t.Fatal("mob should stay awake without acquiring or attacking a distant player")
	}

	p.X = 10
	w.updatePlayerSpatial(p)
	if m.Awake {
		t.Fatal("movimento dentro da mesma celula nao adormeceu mob ao sair da ativacao")
	}
	if _, active := w.activeMobs[m.ID]; active {
		t.Fatal("mob adormecido permaneceu em activeMobs")
	}
}

func TestNearestLivingPlayerSpatialScanPreservesSelectionRules(t *testing.T) {
	w := &World{clock: realClock{}}
	newTarget := func(id, x, y uint16) *Player {
		p := &Player{
			ID:      id,
			InWorld: true,
			X:       x,
			Y:       y,
			Char: &model.Char{Score: &model.Score{
				Version: model.ScoreVersion,
				MaxHP:   100,
				CurHP:   100,
			}},
		}
		w.updatePlayerSpatial(p)
		return p
	}

	farther := newTarget(1, 104, 100)
	tieHighID := newTarget(10, 102, 100)
	tieLowID := newTarget(5, 102, 100)

	if got := w.nearestLivingPlayerInGameplaySpace(100, 100, 4, ""); got != tieLowID {
		t.Fatalf("empate de distancia escolheu ID=%v, esperado menor ID=%d", playerIDForTest(got), tieLowID.ID)
	}

	setPlayerCurHP(tieLowID.Char, 0)
	if got := w.nearestLivingPlayerInGameplaySpace(100, 100, 4, ""); got != tieHighID {
		t.Fatalf("alvo morto participou da aquisicao: ID=%v, esperado %d", playerIDForTest(got), tieHighID.ID)
	}

	tieHighID.Char.Affects[0] = model.Affect{Type: 28, ExpiresAt: time.Now().Add(time.Hour)}
	if got := w.nearestLivingPlayerInGameplaySpace(100, 100, 4, ""); got != farther {
		t.Fatalf("alvo oculto participou da aquisicao: ID=%v, esperado %d", playerIDForTest(got), farther.ID)
	}

	setPlayerCurHP(farther.Char, 0)
	if got := w.nearestLivingPlayerInGameplaySpace(100, 100, 4, ""); got != nil {
		t.Fatalf("busca sem alvo valido retornou ID=%d", got.ID)
	}
}

func playerIDForTest(p *Player) any {
	if p == nil {
		return nil
	}
	return p.ID
}

func BenchmarkUpdatePlayerSpatialSameCellNoMobs(b *testing.B) {
	w := &World{clock: realClock{}}
	p := &Player{
		ID:      1,
		InWorld: true,
		X:       1,
		Y:       8,
		Char: &model.Char{Score: &model.Score{
			Version: model.ScoreVersion,
			MaxHP:   100,
			CurHP:   100,
		}},
	}
	w.updatePlayerSpatial(p)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.X = uint16(1 + i%14) // permanece sempre na celula 0
		w.updatePlayerSpatial(p)
	}
}

func BenchmarkNearestLivingPlayerSpatialScan(b *testing.B) {
	w := &World{clock: realClock{}}
	for i := 0; i < 16; i++ {
		p := &Player{
			ID:      uint16(i + 1),
			InWorld: true,
			X:       uint16(98 + i%5),
			Y:       uint16(98 + (i/5)%5),
			Char: &model.Char{Score: &model.Score{
				Version: model.ScoreVersion,
				MaxHP:   100,
				CurHP:   100,
			}},
		}
		w.updatePlayerSpatial(p)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = w.nearestLivingPlayerInGameplaySpace(100, 100, mobAggroRange, "")
	}
}

func TestCrossCellPlayerMoveRecomputesOldAndNewMobNeighborhoods(t *testing.T) {
	w := &World{clock: realClock{}}
	p := &Player{
		ID:      1,
		InWorld: true,
		X:       15,
		Y:       8,
		Char: &model.Char{Score: &model.Score{
			Version: model.ScoreVersion,
			MaxHP:   100,
			CurHP:   100,
		}},
	}
	w.updatePlayerSpatial(p)

	newMob := func(id, x uint16) *Mob {
		m := &Mob{
			ID: id,
			X:  x,
			Y:  8,
			Def: &model.NPCDef{
				Tipo: model.TipoMonstro,
				Score: &model.Score{
					Version: model.ScoreVersion,
					MaxHP:   100,
				},
			},
		}
		w.registerMobSpatial(m)
		return m
	}

	oldSide := newMob(1000, 0)
	newSide := newMob(1001, 15+mobActivationRange+9)
	if !oldSide.Awake || newSide.Awake {
		t.Fatalf("precondicao invalida: old=%v new=%v", oldSide.Awake, newSide.Awake)
	}

	p.X = mobActivationRange + 4
	w.updatePlayerSpatial(p)
	if oldSide.Awake {
		t.Fatal("mob do bairro antigo permaneceu acordado depois da troca de celula")
	}
	if !newSide.Awake {
		t.Fatal("mob do bairro novo nao acordou depois da troca de celula")
	}
}

func TestNearbyPlayersInGameplaySpaceFiltersTargets(t *testing.T) {
	w, current, _ := handlerTestWorld(t)
	w.clock = realClock{}

	newPlayer := func(id, x, y uint16) *Player {
		p := &Player{ID: id, InWorld: true, X: x, Y: y,
			Char: &model.Char{Score: &model.Score{Version: model.ScoreVersion, MaxHP: 100, CurHP: 100}}}
		w.updatePlayerSpatial(p)
		return p
	}
	nearby := newPlayer(2, current.X+1, current.Y)
	hidden := newPlayer(3, current.X+1, current.Y+1)
	hidden.Char.Affects[0] = model.Affect{Type: 28, ExpiresAt: time.Now().Add(time.Hour)}
	dead := newPlayer(4, current.X, current.Y+1)
	setPlayerCurHP(dead.Char, 0)
	newPlayer(5, current.X+3, current.Y)

	got := w.nearbyPlayersInGameplaySpace(current.X, current.Y, 2, " ")
	if len(got) != 2 || !containsPlayer(got, current) || !containsPlayer(got, nearby) {
		t.Fatalf("public target filter returned %v; want current and nearby player", got)
	}
	if got := w.nearbyPlayersInGameplaySpace(current.X, current.Y, 2, "private-runtime"); len(got) != 0 {
		t.Fatalf("public players crossed into a private gameplay space: %v", got)
	}
	if got := w.nearbyPlayersInGameplaySpace(current.X, current.Y, -1, ""); len(got) != 0 {
		t.Fatalf("negative radius returned targets: %v", got)
	}
}

func containsPlayer(players []*Player, want *Player) bool {
	for _, player := range players {
		if player == want {
			return true
		}
	}
	return false
}

func TestPositionOccupiedUsesPublicCollisionRules(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	if !w.positionOccupied(p.X, p.Y, nil) {
		t.Fatal("a live player did not reserve its tile")
	}
	p.InWorld = false
	if w.positionOccupied(p.X, p.Y, nil) {
		t.Fatal("an out-of-world player still reserved its tile")
	}
}

func TestCrossCellPlayerMoveReusesActivationScratch(t *testing.T) {
	w := &World{clock: realClock{}}
	newPlayer := func(id, x uint16) *Player {
		p := &Player{
			ID:      id,
			InWorld: true,
			X:       x,
			Y:       8,
			Char: &model.Char{Score: &model.Score{
				Version: model.ScoreVersion,
				MaxHP:   100,
				CurHP:   100,
			}},
		}
		w.updatePlayerSpatial(p)
		return p
	}

	// Sentinelas mantem os dois maps de celula materializados; o teste mede
	// somente o custo recorrente de mover o jogador entre celulas existentes.
	_ = newPlayer(2, 1)
	_ = newPlayer(3, 17)
	mover := newPlayer(1, 15)
	if w.mobActivationScratch == nil {
		w.mobActivationScratch = make(map[uint16]*Mob)
	}

	allocs := testing.AllocsPerRun(1000, func() {
		if mover.X == 15 {
			mover.X = 16
		} else {
			mover.X = 15
		}
		w.updatePlayerSpatial(mover)
	})
	if allocs != 0 {
		t.Fatalf("troca de celula alocou %.2f objeto(s) por movimento", allocs)
	}
}

func BenchmarkUpdatePlayerSpatialCrossCellNoMobs(b *testing.B) {
	w := &World{clock: realClock{}}
	newPlayer := func(id, x uint16) *Player {
		p := &Player{
			ID:      id,
			InWorld: true,
			X:       x,
			Y:       8,
			Char: &model.Char{Score: &model.Score{
				Version: model.ScoreVersion,
				MaxHP:   100,
				CurHP:   100,
			}},
		}
		w.updatePlayerSpatial(p)
		return p
	}
	_ = newPlayer(2, 1)
	_ = newPlayer(3, 17)
	mover := newPlayer(1, 15)
	w.mobActivationScratch = make(map[uint16]*Mob)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if mover.X == 15 {
			mover.X = 16
		} else {
			mover.X = 15
		}
		w.updatePlayerSpatial(mover)
	}
}
