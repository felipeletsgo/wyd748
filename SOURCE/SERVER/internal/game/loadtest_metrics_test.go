package game

import (
	"expvar"
	"strings"
	"testing"
	"time"
)

func loadtestCounter(m *expvar.Map, key string) int64 {
	if counter, ok := m.Get(key).(*expvar.Int); ok {
		return counter.Value()
	}
	return 0
}

func TestLoadtestMetricsSeparateAttemptsFromAcceptedCombat(t *testing.T) {
	p, session := networkedTestPlayer(1, "Bot", 100, 100)
	p.Account.Name = "bot0001"
	w := worldWithNetworkedPlayers(p)
	w.loadtestAccountPrefix = "bot"
	w.rng = fixedRNG{value: 0}
	m := combatMob(1000, 101, 100)
	w.registerMobSpatial(m)
	p.show(m.ID)
	attempts := loadtestCounter(loadtestMetrics, "attack_attempts")
	accepted := loadtestCounter(loadtestMetrics, "physical_attacks_accepted")
	damage := loadtestCounter(loadtestMetrics, "primary_physical_damage_applied")
	w.onAttack(session, physicalAttackPacket(1000, m.ID, m.X+3, m.Y))
	if got := loadtestCounter(loadtestMetrics, "physical_attacks_accepted"); got != accepted {
		t.Fatal("stale target coordinates counted as accepted combat")
	}
	oldHP := m.HP
	w.onAttack(session, physicalAttackPacket(1001, m.ID, m.X, m.Y))
	if delta := loadtestCounter(loadtestMetrics, "attack_attempts") - attempts; delta != 2 {
		t.Fatalf("attempts=%d, want 2", delta)
	}
	if delta := loadtestCounter(loadtestMetrics, "physical_attacks_accepted") - accepted; delta != 1 {
		t.Fatalf("accepted=%d, want 1", delta)
	}
	if delta := loadtestCounter(loadtestMetrics, "primary_physical_damage_applied") - damage; delta <= 0 || delta != int64(oldHP-m.HP) {
		t.Fatalf("damage=%d, mob HP delta=%d", delta, oldHP-m.HP)
	}
}

func TestLoadtestMovementCountsOnlyExecutedSteps(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	p.Account.Name = "bot0001"
	claimPlayers(w)
	w.loadtestAccountPrefix = "bot"
	steps := loadtestCounter(loadtestMetrics, "movement_steps_executed")
	rejections := loadtestCounter(loadtestMoveRejections, "queued_steps_limit")
	x, y := p.X, p.Y
	w.onMove(p.Session, movementRequestForTest(x, y, x+2, y, "66"))
	if got := loadtestCounter(loadtestMetrics, "movement_steps_executed"); got != steps {
		t.Fatal("a movement plan changed the executed step counter")
	}
	w.advancePlayerMovement(p, w.now().Add(2*movementStepInterval(p)))
	if got := loadtestCounter(loadtestMetrics, "movement_steps_executed") - steps; got != 2 {
		t.Fatalf("executed steps=%d, want 2", got)
	}
	// The origin is reachable, but the bridge plus the new plan exceeds 48 steps.
	w.onMove(p.Session, movementRequestForTest(x+30, y, x+54, y, strings.Repeat("6", 24)))
	if got := loadtestCounter(loadtestMoveRejections, "queued_steps_limit") - rejections; got != 1 {
		t.Fatalf("queued steps rejections=%d, want 1", got)
	}
	if got := loadtestCounter(loadtestMetrics, "movement_steps_executed") - steps; got != 2 {
		t.Fatalf("rejected route changed executed steps to %d", got)
	}
}

func TestLoadtestDeathMetricRequiresTestAccount(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	w.loadtestAccountPrefix = "bot"
	deaths := loadtestCounter(loadtestMetrics, "deaths")
	w.publishPlayerDeath(p, 1000)
	p.Account.Name = "bot0001"
	claimPlayers(w)
	p.DeadAt = time.Unix(1, 0)
	w.publishPlayerDeath(p, 1000)
	if got := loadtestCounter(loadtestMetrics, "deaths") - deaths; got != 1 {
		t.Fatalf("deaths=%d, want 1", got)
	}
}
