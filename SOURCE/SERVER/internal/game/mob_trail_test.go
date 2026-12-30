package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func discardCount(reason string) string {
	if v := metricPhysicalAttackDiscards.Get(reason); v != nil {
		return v.String()
	}
	return "0"
}

func trailTestMob(w *World, p *Player, dx, dy int, speed uint32) *Mob {
	m := &Mob{ID: uint16(1000 + len(w.mobs)), X: uint16(int(p.X) + dx), Y: uint16(int(p.Y) + dy), HP: 1_000_000,
		Def: &model.NPCDef{Name: "Walker", Tipo: model.TipoMonstro,
			Score: testScore(model.Score{MaxHP: 1_000_000, CurHP: 1_000_000, AttackRun: speed})}}
	w.mobs = append(w.mobs, m)
	w.registerMobSpatial(m)
	settleWrites(w)
	p.show(m.ID)
	return m
}

func trailTestWorld(t *testing.T) (*World, *Player, *fakeClock) {
	t.Helper()
	w, p, _ := handlerTestWorld(t)
	clock := newFakeClock(time.Unix(1_700_000_000, 0))
	w.clock = clock
	return w, p, clock
}

// The client draws one step per interval while Mob.X/Y already hold the
// destination. An attack on the drawn tile must reach the damage handler.
func TestPhysicalAttackHitsMobAtDrawnWalkTile(t *testing.T) {
	for _, walk := range []struct {
		name     string
		from, to [2]int
		stop     int
	}{
		{"leaving", [2]int{1, 0}, [2]int{9, 0}, 0},
		{"passing", [2]int{-3, 1}, [2]int{5, 1}, 0},
		{"chasing", [2]int{4, 0}, [2]int{0, 0}, 1},
	} {
		for speed := uint32(1); speed <= maxMobMoveSpeed; speed++ {
			for _, lag := range []time.Duration{0, 250 * time.Millisecond, mobTrailLag} {
				for step := 0; step <= int(speed)*2; step++ {
					w, p, clock := trailTestWorld(t)
					m := trailTestMob(w, p, walk.from[0], walk.from[1], speed)
					x, y := m.X, m.Y
					steps := w.moveMobToward(m, uint16(int(p.X)+walk.to[0]), uint16(int(p.Y)+walk.to[1]), walk.stop, clock.Now())
					if step > steps {
						break
					}
					for range step {
						x, y = stepToward(x, y, m.X, m.Y)
					}
					if chebyshev(p.X, p.Y, x, y) > attackRange {
						continue
					}
					clock.Advance(time.Duration(step)*mobMoveDelay(byte(speed)) + lag)
					w.onAttack(p.Session, physicalAttackPacket(1000, m.ID, x, y))
					if p.CombatTargetID != m.ID || p.LastAttackTick != 1000 {
						t.Fatalf("%s speed=%d step=%d lag=%s: attack on the drawn tile was discarded", walk.name, speed, step, lag)
					}
				}
			}
		}
	}
}

func TestPhysicalAttackRejectsTilesOutsideTheWalk(t *testing.T) {
	const speed = 4
	setup := func(t *testing.T) (*World, *Player, *fakeClock, *Mob) {
		w, p, clock := trailTestWorld(t)
		m := trailTestMob(w, p, 1, 0, speed)
		if w.moveMobToward(m, p.X+9, p.Y, 0, clock.Now()) != 8 {
			t.Fatal("the mob did not walk the full segment")
		}
		return w, p, clock, m
	}
	reject := func(t *testing.T, w *World, p *Player, m *Mob, x, y uint16, reason string) {
		t.Helper()
		before, summary := discardCount(reason), w.gameplayLog.Discards
		w.onAttack(p.Session, physicalAttackPacket(1000, m.ID, x, y))
		if p.CombatTargetID != 0 || p.LastAttackTick != 0 || m.HP != 1_000_000 {
			t.Fatal("the invalid attack was accepted")
		}
		if discardCount(reason) == before || w.gameplayLog.Discards != summary+1 {
			t.Fatalf("the discard was not counted as %s", reason)
		}
	}
	t.Run("expired tile", func(t *testing.T) {
		w, p, clock, m := setup(t)
		// Leave the first tile, its tolerance neighbour and the lag allowance.
		clock.Advance(3*mobMoveDelay(speed) + mobTrailLag)
		reject(t, w, p, m, p.X+1, p.Y, attackDiscardTargetPosition)
	})
	t.Run("future tile", func(t *testing.T) {
		w, p, _, m := setup(t)
		reject(t, w, p, m, p.X+5, p.Y, attackDiscardTargetPosition)
	})
	t.Run("tile off the walk", func(t *testing.T) {
		w, p, _, m := setup(t)
		reject(t, w, p, m, p.X+1, p.Y+2, attackDiscardTargetPosition)
	})
	t.Run("destination out of range", func(t *testing.T) {
		w, p, clock, m := setup(t)
		clock.Advance(3 * time.Second)
		reject(t, w, p, m, m.X, m.Y, attackDiscardRange)
	})
	t.Run("moved without a walk", func(t *testing.T) {
		w, p, _, m := setup(t)
		oldX, oldY := m.X, m.Y
		m.X, m.Y = p.X+2, p.Y+3
		w.moveMobSpatial(m, oldX, oldY)
		reject(t, w, p, m, p.X+1, p.Y, attackDiscardTargetPosition)
	})
}

func TestPhysicalAttackOnWalkKeepsLineOfSight(t *testing.T) {
	w, p, clock := trailTestWorld(t)
	w.terrain = model.TerrainMap{Height: make([]byte, model.TerrainCells), Attribute: make([]byte, model.AttributeCells)}
	m := trailTestMob(w, p, 3, 0, 4)
	fromX, fromY := m.X, m.Y
	w.moveMobToward(m, p.X+9, p.Y, 0, clock.Now())
	for y := int(p.Y) - 4; y <= int(p.Y)+4; y++ {
		w.terrain.Height[y*model.TerrainWidth+int(p.X)+1] = model.TerrainBlockedByte
	}
	before := discardCount(attackDiscardLineOfSight)
	w.onAttack(p.Session, physicalAttackPacket(1000, m.ID, fromX, fromY))
	if p.CombatTargetID != 0 || discardCount(attackDiscardLineOfSight) == before {
		t.Fatal("an attack through a wall reached a walking mob")
	}
}

func TestMobTrailStaysBoundedAcrossWalks(t *testing.T) {
	w, p, clock := trailTestWorld(t)
	m := trailTestMob(w, p, 1, 0, 4)
	for i := range 200 {
		target := p.X + 9
		if i%2 == 1 {
			target = p.X + 1
		}
		w.moveMobToward(m, target, p.Y, 0, clock.Now())
		clock.Advance(m.NextMove.Sub(clock.Now()))
		if n := len(m.trail.tiles); n > 16 {
			t.Fatalf("trail grew to %d tiles", n)
		}
	}
}

func TestPhysicalDiscardIgnoresLearnedSkills(t *testing.T) {
	w, p, _ := trailTestWorld(t)
	setPlayerCurHP(p.Char, 0)
	before := w.gameplayLog.Discards
	w.discardPhysicalAttack(p, skillCastRequest{Skill: int(p.Char.Class) * 24}, attackDiscardDead)
	physical := w.gameplayLog.Discards
	p.Char.LearnedSkill |= 1
	w.discardPhysicalAttack(p, skillCastRequest{Skill: int(p.Char.Class) * 24}, attackDiscardDead)
	if physical != before+1 || w.gameplayLog.Discards != physical {
		t.Fatal("the counter mixed skills with physical attacks")
	}
}

// A cast is judged where the mob was drawn at launch, even if the walk already
// ends outside the range.
func TestSkillReachesMobWalkingAway(t *testing.T) {
	const speed = 4
	single := model.SkillDef{Range: 4, MaxTarget: 1}
	setup := func(t *testing.T, dx int) (*World, *Player, *fakeClock, *Mob, uint16) {
		w, p, clock := trailTestWorld(t)
		m := trailTestMob(w, p, dx, 0, speed)
		drawn := m.X
		if w.moveMobToward(m, p.X+20, p.Y, 0, clock.Now()) != 8 || chebyshev(p.X, p.Y, m.X, m.Y) <= single.Range {
			t.Fatal("the walk did not leave the cast range")
		}
		return w, p, clock, m, drawn
	}
	t.Run("in range at launch", func(t *testing.T) {
		w, p, clock, m, drawn := setup(t, 4)
		clock.Advance(mobTrailLag)
		got := w.skillMonsterTargets(p, skillCastRequest{TargetID: m.ID, TargetX: drawn, TargetY: p.Y}, single)
		if len(got) != 1 || got[0] != m {
			t.Fatal("the cast missed a mob that was in range at launch")
		}
	})
	t.Run("already gone", func(t *testing.T) {
		w, p, clock, m, drawn := setup(t, 4)
		clock.Advance(mobMoveDelay(speed) + mobTrailLag + time.Millisecond)
		if got := w.skillMonsterTargets(p, skillCastRequest{TargetID: m.ID, TargetX: drawn, TargetY: p.Y}, single); len(got) != 0 {
			t.Fatal("the cast reached a mob that had left the range")
		}
	})
	t.Run("never in range", func(t *testing.T) {
		w, p, _, m, _ := setup(t, 5)
		if got := w.skillMonsterTargets(p, skillCastRequest{TargetID: m.ID, TargetX: p.X + 4, TargetY: p.Y}, single); len(got) != 0 {
			t.Fatal("the reported tile extended the cast range")
		}
	})
	t.Run("blocked", func(t *testing.T) {
		w, p, _, m, drawn := setup(t, 4)
		w.terrain = model.TerrainMap{Height: make([]byte, model.TerrainCells), Attribute: make([]byte, model.AttributeCells)}
		for y := int(p.Y) - 6; y <= int(p.Y)+6; y++ {
			w.terrain.Height[y*model.TerrainWidth+int(p.X)+1] = model.TerrainBlockedByte
		}
		if got := w.skillMonsterTargets(p, skillCastRequest{TargetID: m.ID, TargetX: drawn, TargetY: p.Y}, single); len(got) != 0 {
			t.Fatal("the cast crossed a wall")
		}
	})
}

func TestAreaSkillHitsNeighboursWalkingAway(t *testing.T) {
	area := model.SkillDef{TargetType: 3, Range: 4, MaxTarget: 13}
	w, p, clock := trailTestWorld(t)
	primary := trailTestMob(w, p, 3, 0, 4)
	neighbour := trailTestMob(w, p, 3, 1, 4)
	far := trailTestMob(w, p, 3, 3, 4)
	aimX, aimY := primary.X, primary.Y
	w.moveMobToward(primary, p.X+20, p.Y, 0, clock.Now())
	w.moveMobToward(far, p.X+20, p.Y+3, 0, clock.Now())
	w.moveMobToward(neighbour, p.X+3, p.Y+20, 0, clock.Now())
	got := w.skillMonsterTargets(p, skillCastRequest{TargetID: primary.ID, TargetX: aimX, TargetY: aimY}, area)
	if len(got) != 2 || got[0] != primary || got[1] != neighbour {
		t.Fatalf("area targets=%d, want the primary and its drawn neighbour", len(got))
	}
	clock.Advance(3 * time.Second)
	if got := w.skillMonsterTargets(p, skillCastRequest{TargetID: primary.ID, TargetX: aimX, TargetY: aimY}, area); len(got) != 0 {
		t.Fatal("the area hit mobs after their walk")
	}
}

func TestIronSpearReachesSecondaryWalkingAway(t *testing.T) {
	w, p, clock := trailTestWorld(t)
	w.rng = fixedRNG{}
	p.Char.Class, p.Char.LearnedSkill = 3, 0x40
	primary := trailTestMob(w, p, 1, 0, 1)
	secondary := trailTestMob(w, p, 2, 0, 4)
	w.moveMobToward(secondary, p.X+20, p.Y, 0, clock.Now())
	hit := func() bool {
		return w.applyHuntressIronSpearSecondary(p, skillCastRequest{}, primary.ID, primary.X, primary.Y, false, false, clock.Now()).ok
	}
	if !hit() {
		t.Fatal("Iron Spear missed the enemy drawn behind the target")
	}
	clock.Advance(3 * time.Second)
	if hit() {
		t.Fatal("Iron Spear hit an enemy after it walked away")
	}
}
