package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestNoatumEvictionRetiresWithOccupancy(t *testing.T) {
	for _, reason := range []string{"zone exit", "disconnect", "character exit", "new phase"} {
		t.Run(reason, func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			w.guilds = &model.GuildRegistry{Wars: model.GuildWarState{
				Castle: model.CastleWarState{Owner: 42, Phase: model.CastleAssault},
			}}
			p.X, p.Y = 1047, 1691
			w.updatePlayerSpatial(p)
			w.collectNoatumEvictions(42)
			if len(w.noatumEvictions) != 1 {
				t.Fatal("assault did not record the occupant")
			}
			switch reason {
			case "zone exit":
				p.X = noatumArena.x1 - 1
				w.updatePlayerSpatial(p)
				p.X = 1047
				w.updatePlayerSpatial(p)
			case "disconnect":
				p.Session.Close()
				w.evictNoatumOpponents(w.now())
			case "character exit":
				w.removePlayerFromWorld(p, "character selection")
			case "new phase":
				w.guilds.Wars.Castle.Phase = model.CastleSeal
				w.publishNoatumPhase()
			}
			if len(w.noatumEvictions) != 0 {
				t.Fatal("eviction survived the end of the captured occupancy")
			}
		})
	}
}

func TestNoatumCalendarAlternatesChannels(t *testing.T) {
	location, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	sunday := time.Date(2026, 11, 29, 21, 0, 0, 0, location)
	w := inlineWorld(&World{warConfig: model.DefaultGuildWarConfig(), channel: 1})
	_, first := w.noatumStart(sunday)
	_, following := w.noatumStart(sunday.AddDate(0, 0, 7))
	w.channel = 2
	_, otherChannel := w.noatumStart(sunday)
	_, weekday := w.noatumStart(sunday.AddDate(0, 0, 1))
	_, missed := w.noatumStart(sunday.Add(5 * time.Minute))
	if first == following || first == otherChannel || weekday || missed {
		t.Fatal("Noatum calendar did not preserve channel parity or opening window")
	}
}

func TestNoatumHideResetsSealBeforeCaptureSubmission(t *testing.T) {
	w, _, leader, _, clock := scheduledWarWorld(t, "2026-11-29 20:00")
	w.npcRoles.NoatumTowers = []warNPCSpawn{{"Torre", 1046, 1690}}
	w.guilds.Wars.Cities.Territories[0].Owner = 1
	w.guilds.Wars.Castle = model.CastleWarState{
		Phase: model.CastleSeal, Day: "2026-11-29", StartsAt: clock.Now(), Owner: 2,
	}
	w.guilds.FindByID(1).Fame, w.guilds.FindByID(2).Fame = 100, 850
	leader.X, leader.Y = 1046, 1690
	w.updatePlayerSpatial(leader)
	const hide = 75
	leader.Char.Class, leader.Char.LearnedSkill = 3, 1<<(hide%24)
	w.skills = reportTestCatalog(t).Skills
	clock.Advance(15 * time.Minute)
	gate, release := criticalGate(t)
	backend := &criticalTestStore{entered: make(chan criticalWrite, 2), release: gate}
	queue := newCriticalTestQueue(t, &criticalGameStateTestStore{backend}, 1, 4)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	step := func() {
		t.Helper()
		if err := w.sampleNoatumSeal(clock.Now()); err != nil {
			t.Fatal(err)
		}
		clock.Advance(castleSealInterval)
	}
	for range model.CastleSealSteps - 1 {
		step()
	}
	progress, recording := w.noatumSeals[leader]
	if !recording || w.criticalGuildReserved() {
		t.Fatal("the setup did not hold a seal one observation short of capture")
	}
	setPlayerCurMP(leader.Char, 0)
	if pvpTestCast(t, w, leader, leader, hide) || w.noatumSeals[leader] != progress {
		t.Fatal("the refused cast changed seal progress")
	}
	clock.Advance(minimumSkillInterval)
	setPlayerCurMP(leader.Char, playerMaxMP(leader.Char))
	if !pvpTestCast(t, w, leader, leader, hide) || !hasActiveAffectAt(leader.Char, 28, clock.Now()) {
		t.Fatal("the learned Hide cast did not install the effect")
	}
	if _, retained := w.noatumSeals[leader]; retained {
		t.Fatal("successful Hide retained progress before the next observation")
	}
	w.breakHideOnAttack(leader)
	for range model.CastleSealSteps - 1 {
		step()
		if w.criticalGuildReserved() {
			t.Fatal("capture reused observations from before Hide")
		}
	}
	step()
	proposal := awaitCriticalWrite(t, backend.entered)
	if proposal.guilds.Wars.Castle.Owner != 1 || w.guilds.Wars.Castle.Owner != 2 || !w.criticalGuildReserved() {
		t.Fatal("the last fresh observation did not stage one unpublished capture")
	}
	if !pvpTestCast(t, w, leader, leader, hide) || !w.criticalGuildReserved() || w.guilds.Wars.Castle.Owner != 2 {
		t.Fatal("Hide after submission changed the pending capture")
	}
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	if state := w.guilds.Wars.Castle; state.Owner != 1 || !state.Captured || state.Victories != 1 ||
		w.guilds.FindByID(1).Fame != 750 || w.guilds.FindByID(2).Fame != 200 || w.shutdownErr != nil {
		t.Fatalf("capture did not settle once after Hide: %+v", state)
	}
	step()
	if w.criticalGuildReserved() {
		t.Fatal("the settled capture replayed")
	}
}

func TestNoatumRuntimeBreachesAndSealSettlement(t *testing.T) {
	w, _, attacker, _, clock := scheduledWarWorld(t, "2026-11-29 20:00")
	w.warConfig.CastleHour = 20 // The reference custom hour bypasses the Sunday parity filter.
	w.npcRoles.NoatumTowers = []warNPCSpawn{
		{"ConfiguredTower", 1051, 1690}, {"ConfiguredTower", 1046, 1690},
		{"ConfiguredTower", 1124, 1708}, {"ConfiguredTower", 1106, 1718},
	}
	w.npcRoles.NoatumGate = "ConfiguredBreach"
	w.npcs = append(w.npcs,
		model.NPCDef{Name: "ConfiguredTower", Tipo: model.TipoMonstro, Score: &model.Score{MaxHP: 300}},
		model.NPCDef{Name: "ConfiguredBreach", Tipo: model.TipoMonstro, Score: &model.Score{MaxHP: 150}},
	)
	w.guilds.Wars.Castle.Owner = 2
	w.guilds.Wars.Cities.Territories[0].Owner = 1
	w.guilds.FindByID(2).Fame = 850
	if w.groundItems == nil {
		w.groundItems = make(map[uint16]*GroundItem)
	}
	for i, pos := range noatumGates {
		index := uint16(773)
		if i == 3 {
			index = 800
		}
		w.registerGroundItem(&GroundItem{ID: uint16(15042 + i), Permanent: true, State: gateOpen,
			Item: model.Item{Index: index}, X: pos[0], Y: pos[1]})
	}
	advance := func(d time.Duration) {
		t.Helper()
		clock.Advance(d)
		if err := settled(w, w.tickNoatum(clock.Now())); err != nil {
			t.Fatal(err)
		}
	}
	advance(0)
	advance(5 * time.Minute)
	if w.noatumActors[1] != nil || w.noatumGateAt(noatumGates[0]).State != gateOpen {
		t.Fatal("Noatum actors appeared before assault")
	}
	advance(time.Minute)
	for i, m := range w.noatumActors {
		if m == nil || m.noatumActor != uint8(i+1) {
			t.Fatalf("missing event actor %d", i)
		}
	}
	attacker.X, attacker.Y = 1047, 1691
	w.updatePlayerSpatial(attacker)
	w.defeatNoatumActor(attacker, w.noatumActors[4], 1)
	settleWrites(w)
	w.defeatNoatumActor(attacker, w.noatumActors[1], 1)
	settleWrites(w)
	if w.noatumGateAt(noatumGates[0]).State != gateOpen || w.noatumGateAt(noatumGates[1]).State != gateClosed ||
		w.noatumActors[1] != nil || w.guilds.Wars.Castle.Breaches != 0x12 {
		t.Fatal("killing breach actors did not persist and open only the corresponding gate")
	}
	advance(9 * time.Minute)
	attacker.X, attacker.Y = 1046, 1690
	w.updatePlayerSpatial(attacker)
	for range model.CastleSealSteps - 1 {
		advance(castleSealInterval)
	}
	if w.guilds.Wars.Castle.Captured || w.noatumActors[4] != nil {
		t.Fatal("seal completed early or a defeated gate actor returned")
	}
	advance(castleSealInterval)
	state := w.guilds.Wars.Castle
	if !state.Captured || state.Owner != 1 || state.Victories != 1 ||
		w.guilds.FindByID(2).Fame != 200 || w.noatumActors != ([7]*Mob{}) {
		t.Fatalf("incomplete Noatum settlement or cleanup: %+v", state)
	}
	if w.noatumGateAt(noatumGates[1]).State != gateOpen {
		t.Fatal("castle gates remained closed after conquest")
	}
	advance(time.Minute)
	if w.guilds.Wars.Castle != state {
		t.Fatal("the completed round replayed")
	}
}
