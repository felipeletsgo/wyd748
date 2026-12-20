package game

import (
	"encoding/json"
	"testing"
	"time"
	"wydgo/internal/model"
)

func TestL4ScopedWarReload(t *testing.T) {
	r := model.GuildRegistry{ChannelWars: map[byte]model.GuildWarState{1: {Cities: model.CityWarState{Day: "first"}}, 2: {Cities: model.CityWarState{Day: "second"}}}}
	r.Wars.Cities.Day = "legacy"
	r.BindStoredWars(2)
	if r.Wars.Cities.Day != "second" {
		t.Fatal("wrong selected view")
	}
	r.Wars.Cities.Day = "edited"
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var next model.GuildRegistry
	if err := json.Unmarshal(data, &next); err != nil {
		t.Fatal(err)
	}
	if next.Wars.Cities.Day != "first" || next.ChannelWars[2].Cities.Day != "edited" {
		t.Fatal("wrong mirror")
	}
	next.BindStoredWars(3)
	if next.Wars.Cities.Day != "" {
		t.Fatal("inherited legacy war")
	}
}
func TestL4DualCutoffBeforeDeparture(t *testing.T) {
	w, _, a, b, clock := scheduledWarWorld(t, "2026-09-13 20:06")
	c := &w.guilds.Wars.Cities
	*c = model.CityWarState{Day: "2026-09-13", StartsAt: clock.Now().Add(-6 * time.Minute), Phase: "battle"}
	c.Territories[0] = model.CityTerritory{Owner: 1, Challenger: 2}
	w.cityWarRunning = true
	if !w.ackCityOpening(clock.Now()) {
		t.Fatal("opening")
	}
	a.X, a.Y = cityWarZones[0].defendX, cityWarZones[0].defendY
	w.cityFighters = map[*Player]cityFighter{a: {city: 0, guild: 1}}
	prepareWarMedalPlayer(w, b)
	w.guilds.Wars.Tower = model.TowerWarState{Day: c.Day, Kingdom: 8, EndsAt: clock.Now().Add(25 * time.Minute)}
	w.timedWarNotice("soon", false, w.guilds.Wars.Tower.EndsAt)
	clock.Advance(25 * time.Minute)
	w.captureWarCutoffs(clock.Now())
	score := w.cityWarScores[0][1]
	if score == 0 {
		t.Fatal("missing score")
	}
	a.X, b.X = 0, 0
	w.captureWarCutoffs(clock.Now())
	w.flushWarNotices(clock.Now())
	if len(w.warNotices) != 0 || w.cityWarScores[0][1] != score {
		t.Fatal("late change")
	}
	first, second := w.guilds.Clone(), w.guilds.Clone()
	w.addTowerMedals(first, "finish")
	w.addTowerMedals(second, "finish")
	if len(first.Wars.Medals) != 1 || len(second.Wars.Medals) != 1 || first.Wars.Medals[0] != second.Wars.Medals[0] || first.Wars.Medals[0].CharacterUID != b.Char.UID {
		t.Fatal("lost medal")
	}
	c.Territories[0].Challenger = 3
	if w.cityOpened() || w.ackCityOpening(clock.Now()) {
		t.Fatal("late opening accepted")
	}
}
func TestL4LateCityAckCannotConquer(t *testing.T) {
	w, _, _, _, base, q, release := criticalTreasuryFixture(t, 0)
	clock := newFakeClock(w.now())
	w.clock = clock
	c := &w.guilds.Wars.Cities
	*c = model.CityWarState{Day: "2026-09-13", StartsAt: w.now().Add(-6 * time.Minute), Phase: "preparing", Notices: 63}
	c.Territories[0] = model.CityTerritory{Owner: 2, Challenger: 1}
	w.cityWarRunning = true
	if err := w.tickCriticalCityWar(w.now()); err != nil {
		t.Fatal(err)
	}
	awaitCriticalWrite(t, base.entered)
	clock.Advance(25 * time.Minute)
	release()
	w.applyCriticalCompletion(awaitCriticalResult(t, q))
	if w.cityOpened() || len(w.warNotices) > 0 || w.shuttingDown {
		t.Fatal("expired battle publication")
	}
	if err := w.tickCriticalCityWar(w.now()); err != nil {
		t.Fatal(err)
	}
	write := awaitCriticalWrite(t, base.entered)
	if write.guilds.Wars.Cities.Territories[0].Owner != 2 || write.guilds.Wars.Cities.Phase != "finished" {
		t.Fatal("wrong cancellation")
	}
	w.applyCriticalCompletion(awaitCriticalResult(t, q))
}
