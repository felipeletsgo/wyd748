package game

import (
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestL7CityCutoffAcrossGuildRejection(t *testing.T) {
	for _, opened := range []bool{false, true} {
		name := "cancel"
		if opened {
			name = "conquer"
		}
		t.Run(name, func(t *testing.T) {
			w, p, _, _, base, q, release := criticalTreasuryFixture(t, 0)
			clock := newFakeClock(w.now())
			w.clock = clock
			w.guilds.Guilds = append(w.guilds.Guilds, model.Guild{ID: 2, Name: "Defenders", Fame: model.CityWarConquestFame})
			c := &w.guilds.Wars.Cities
			*c = model.CityWarState{Day: "2026-09-13", StartsAt: w.now().Add(-30 * time.Minute), Phase: "battle", Notices: 63}
			c.Territories[0] = model.CityTerritory{Owner: 2, Challenger: 1, Victories: 3}
			w.cityWarRunning = true
			if opened && !w.ackCityOpening(w.now()) {
				t.Fatal("opening")
			}
			p.Char.Score.Level = 200
			p.X, p.Y = cityWarZones[0].defendX, cityWarZones[0].defendY
			w.updatePlayerSpatial(p)
			w.cityFighters = map[*Player]cityFighter{p: {city: 0, guild: 1}}
			if !w.cityFighterValid(p, w.cityFighters[p]) {
				t.Fatal("fighter")
			}
			base.failure = criticalCertifiedRejection(t)
			if err := w.queueScheduledGuildChange(func(g *model.GuildRegistry) error { return g.FindByID(1).AddFame(5) }, func() { t.Error("published rejected fame") }); err != nil {
				t.Fatal(err)
			}
			awaitCriticalWrite(t, base.entered)
			clock.Advance(time.Minute)
			if err := w.tickCriticalCityWar(w.now()); !errors.Is(err, errCriticalPersistenceBusy) {
				t.Fatalf("missing guild fence %v", err)
			}
			if (w.cityWarScores[0][1] > 0) != opened {
				t.Fatal("wrong cutoff")
			}
			p.X, p.Y = 0, 0
			w.updatePlayerSpatial(p)
			release()
			settle := func(rejected bool) {
				result := awaitCriticalResult(t, q)
				if (result.err != nil) != rejected {
					t.Fatalf("unexpected result %v", result.err)
				}
				w.applyCriticalCompletion(result)
				if w.shuttingDown || w.criticalGuildReserved() {
					t.Fatal("stale reservation")
				}
			}
			settle(true)
			owner, defenses, fame := uint16(2), 3, 0
			if opened {
				owner, defenses, fame = 1, 0, int(model.CityWarConquestFame)
			}
			check := func(g *model.GuildRegistry) {
				city := g.Wars.Cities
				territory := city.Territories[0]
				if city.Phase != "finished" || territory.Owner != owner || int(territory.Victories) != defenses || int(g.FindByID(1).Fame) != fame || int(g.FindByID(2).Fame) != int(model.CityWarConquestFame)-fame {
					t.Fatalf("incorrect city settlement %+v", territory)
				}
			}
			for attempt := 0; attempt < 2; attempt++ {
				if attempt == 1 {
					base.failure = nil
				}
				if err := w.tickCriticalCityWar(w.now()); err != nil {
					t.Fatal(err)
				}
				check(awaitCriticalWrite(t, base.entered).guilds)
				if w.guilds.Wars.Cities.Phase != "battle" || w.guilds.FindByID(1).Fame != 0 {
					t.Fatal("published before acknowledgement")
				}
				settle(attempt == 0)
				clock.Advance(time.Second)
			}
			check(w.guilds)
			if w.cityOpened() || w.cityWarScores[0] != nil || w.cityWarRunning {
				t.Fatal("round retained")
			}
		})
	}
}
