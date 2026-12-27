package game

import (
	"encoding/json"
	"testing"
	"time"

	"wydgo/internal/model"
)

func offlineLifetimeWorld(t *testing.T) (*World, *Player, *fakeClock) {
	t.Helper()
	w, p, _, _ := newTimedSwapWorld(t, nil)
	w.volatiles = model.VolatileCatalog{
		ItemCodes: map[uint16]int{787: 10, 3378: 67},
		Rules:     map[int]model.VolatileRule{10: {Action: "buff"}, 67: {Action: "buff"}},
		Items:     map[uint16]model.VolatileRule{3378: {Action: "buff", CalendarExpiry: true}},
	}
	return w, p, w.clock.(*fakeClock)
}

func TestOrdinaryBuffsSpendNoTimeOffline(t *testing.T) {
	w, p, clock := offlineLifetimeWorld(t)
	now := w.now()
	p.Char.Affects = [16]model.Affect{
		{Type: 2, ExpiresAt: now.Add(time.Hour)},                                   // skill buff
		{Type: 4, SourceItemIndex: 787, ExpiresAt: now.Add(30 * time.Minute)},      // potion
		{Type: 30, SourceItemIndex: 3378, ExpiresAt: now.Add(30 * 24 * time.Hour)}, // calendar item
		{Type: 20, FinalTickAtExpiry: true, NextTick: now.Add(3 * time.Second), ExpiresAt: now.Add(16 * time.Second)},
	}
	encoded, err := json.Marshal(buildCharState(p, now))
	if err != nil {
		t.Fatal(err)
	}
	var state model.CharState
	if err := json.Unmarshal(encoded, &state); err != nil {
		t.Fatal(err)
	}
	const offline = 10 * 24 * time.Hour
	clock.Advance(offline)
	w.installCharState(p, &state)
	later := w.now()
	for _, want := range []struct {
		kind      byte
		remaining time.Duration
	}{{2, time.Hour}, {4, 30 * time.Minute}, {30, 20 * 24 * time.Hour}, {20, 16 * time.Second}} {
		got := activePlayerAffectAt(p.Char, want.kind, later)
		if got == nil || got.ExpiresAt.Sub(later) != want.remaining {
			t.Fatalf("affect %d after %s offline: %+v, want %s left", want.kind, offline, got, want.remaining)
		}
	}
	if poison := activePlayerAffectAt(p.Char, 20, later); poison.NextTick.Sub(later) != 3*time.Second {
		t.Fatalf("poison tick moved: %s", poison.NextTick.Sub(later))
	}
	// A second relog must not add the first absence again.
	again := buildCharState(p, later)
	w.installCharState(p, again)
	if got := activePlayerAffectAt(p.Char, 2, later); got == nil || got.ExpiresAt.Sub(later) != time.Hour {
		t.Fatalf("relog changed the remaining time: %+v", got)
	}
	clock.Advance(21 * 24 * time.Hour)
	w.installCharState(p, again)
	if activePlayerAffectAt(p.Char, 30, w.now()) != nil {
		t.Fatal("calendar buff outlived its date")
	}
}

func TestOlderCharacterStateKeepsAbsoluteExpiry(t *testing.T) {
	w, p, clock := offlineLifetimeWorld(t)
	state := &model.CharState{Version: model.CharStateVersion, Affects: []model.PersistedAffect{
		{Type: 2, ExpiresUnix: w.now().Add(time.Hour).Unix()}}}
	clock.Advance(2 * time.Hour)
	w.installCharState(p, state)
	if activePlayerAffectAt(p.Char, 2, w.now()) != nil {
		t.Fatal("record without a save instant was extended")
	}
}

func TestStoredFormAndEquippedFairyPauseOnlyInDurableCopies(t *testing.T) {
	w, p, clock := offlineLifetimeWorld(t)
	now := w.now()
	w.items[3914] = premiumTestDef(3914, fairySlot)
	fairy := model.Item{Index: 3914, UID: "33333333333343338333333333333334",
		ActivatedUnix: now.Add(-time.Hour).Unix(), ExpiresUnix: now.Add(5 * time.Hour).Unix()}
	p.Char.Equip[fairySlot] = fairy
	p.Char.AlternateCelestial = &model.CelestialForm{Affects: [16]model.Affect{{Type: 11, ExpiresAt: now.Add(time.Minute)}}}

	saved := w.durableAccount(p.Account)
	stored := &saved.Chars[p.CharSlot]
	if p.Char.Equip[fairySlot] != fairy || p.Char.AlternateCelestial.AffectsPausedUnix != 0 {
		t.Fatal("saving paused the live character")
	}
	if stored.Equip[fairySlot].PausedUnix != now.Unix() || stored.AlternateCelestial.AffectsPausedUnix != now.Unix() {
		t.Fatalf("durable copy is not paused: %+v", stored.Equip[fairySlot])
	}

	clock.Advance(30 * 24 * time.Hour)
	later := w.now()
	p.Account, p.Char = saved, stored
	if changed, err := w.planTimedEquipmentForEnter(p, later); err != nil || !changed {
		t.Fatalf("entry did not resume the fairy: changed=%v err=%v", changed, err)
	}
	w.resumeStoredForm(p.Char, later)
	got := p.Char.Equip[fairySlot]
	if got.PausedUnix != 0 || got.ExpiresUnix-later.Unix() != int64(5*time.Hour/time.Second) {
		t.Fatalf("fairy spent time offline: %+v", got)
	}
	form := p.Char.AlternateCelestial
	if form.AffectsPausedUnix != 0 || form.Affects[0].ExpiresAt.Sub(later) != time.Minute {
		t.Fatalf("stored form spent time offline: %+v", form.Affects[0])
	}
}

func TestInactiveCharacterFairyPausesWhenAnotherCharacterEnters(t *testing.T) {
	w, p, _ := offlineLifetimeWorld(t)
	now := w.now()
	other := model.Char{Name: "Other"}
	other.Equip[fairySlot] = model.Item{Index: 3914, UID: "33333333333343338333333333333335",
		ActivatedUnix: now.Add(-time.Hour).Unix(), ExpiresUnix: now.Add(time.Hour).Unix()}
	p.Account.Chars = append(p.Account.Chars, other)
	p.Char = &p.Account.Chars[p.CharSlot]
	if _, err := w.planTimedEquipmentForEnter(p, now); err != nil {
		t.Fatal(err)
	}
	if p.Account.Chars[1].Equip[fairySlot].PausedUnix != now.Unix() {
		t.Fatal("fairy of a character outside the world kept running")
	}
}

func TestLeavingTheWorldPausesTheLiveFairy(t *testing.T) {
	w, p, _ := offlineLifetimeWorld(t)
	now := w.now()
	p.Char.Equip[fairySlot] = model.Item{Index: 3914, UID: "33333333333343338333333333333336",
		ActivatedUnix: now.Add(-time.Hour).Unix(), ExpiresUnix: now.Add(time.Hour).Unix()}
	ch := p.Char
	w.removePlayerFromWorld(p, "test")
	if ch.Equip[fairySlot].PausedUnix != now.Unix() {
		t.Fatal("character selection kept spending the fairy")
	}
}

func TestAutosavePauseInstantIsStableWithinItsStep(t *testing.T) {
	_, p, _ := offlineLifetimeWorld(t)
	base := time.Unix(1_900_000_020, 0).Truncate(autosavePauseStep)
	p.Char.Affects[0] = model.Affect{Type: 2, ExpiresAt: base.Add(time.Hour)}
	first := buildAutosaveCharState(p, base.Add(3*time.Second))
	second := buildAutosaveCharState(p, base.Add(57*time.Second))
	if first.SavedUnixNano != second.SavedUnixNano || first.SavedUnixNano != base.UnixNano() {
		t.Fatalf("autosave instants differ: %d %d", first.SavedUnixNano, second.SavedUnixNano)
	}
}

func TestAutosavePausesAFairyActivatedInTheSameMinute(t *testing.T) {
	base := time.Unix(1_900_000_020, 0).Truncate(autosavePauseStep)
	activated := base.Add(20 * time.Second)
	fairy := model.Item{Index: 3914, UID: "33333333333343338333333333333337",
		ActivatedUnix: activated.Unix(), ExpiresUnix: activated.Add(time.Hour).Unix()}
	if !pauseFairy(&fairy, base) || fairy.PausedUnix != activated.Unix() {
		t.Fatalf("a crash would spend the new fairy offline: %+v", fairy)
	}
}

func TestClockStepBackDoesNotRefuseACharacterWithAFairy(t *testing.T) {
	w, p, _ := offlineLifetimeWorld(t)
	now := w.now()
	w.items[3914] = premiumTestDef(3914, fairySlot)
	expires := now.Add(time.Hour).Unix()
	p.Char.Equip[fairySlot] = model.Item{Index: 3914, UID: "33333333333343338333333333333338",
		ActivatedUnix: now.Add(-time.Hour).Unix(), ExpiresUnix: expires, PausedUnix: now.Unix() + 2}
	if _, err := w.planTimedEquipmentForEnter(p, now); err != nil {
		t.Fatalf("entry refused: %v", err)
	}
	if got := p.Char.Equip[fairySlot]; got.PausedUnix != 0 || got.ExpiresUnix != expires {
		t.Fatalf("clock step changed the lifetime: %+v", got)
	}
}

// A logout and an entry at once must not add time, or a player could keep a
// buff by reconnecting.
func TestRepeatedRelogsNeverExtendLifetimes(t *testing.T) {
	w, p, clock := offlineLifetimeWorld(t)
	w.items[3914] = premiumTestDef(3914, fairySlot)
	start := w.now()
	p.Char.Affects[0] = model.Affect{Type: 2, ExpiresAt: start.Add(time.Hour)}
	p.Char.Equip[fairySlot] = model.Item{Index: 3914, UID: "33333333333343338333333333333339",
		ActivatedUnix: start.Add(-time.Hour).Unix(), ExpiresUnix: start.Add(time.Hour).Unix()}
	const relogs = 100
	for range relogs {
		clock.Advance(20 * time.Second) // in play
		state, saved := buildCharState(p, w.now()), w.durableAccount(p.Account)
		clock.Advance(5 * time.Second) // offline
		p.Account, p.Char = saved, &saved.Chars[p.CharSlot]
		w.installCharState(p, state)
		if _, err := w.planTimedEquipmentForEnter(p, w.now()); err != nil {
			t.Fatal(err)
		}
	}
	const want = time.Hour - relogs*20*time.Second
	if got := activePlayerAffectAt(p.Char, 2, w.now()); got == nil || got.ExpiresAt.Sub(w.now()) != want {
		t.Fatalf("buff after %d relogs: %+v, want %s left", relogs, got, want)
	}
	if got := time.Duration(p.Char.Equip[fairySlot].ExpiresUnix-w.now().Unix()) * time.Second; got != want {
		t.Fatalf("fairy has %s left, want %s", got, want)
	}
}

func TestRefusedEntryPausesTheFairyAgain(t *testing.T) {
	w, p, _ := offlineLifetimeWorld(t)
	now := w.now()
	ch := p.Char
	ch.Equip[fairySlot] = model.Item{Index: 3914, UID: "33333333333343338333333333333337",
		ActivatedUnix: now.Add(-time.Hour).Unix(), ExpiresUnix: now.Add(time.Hour).Unix()}
	p.InWorld = false
	w.playersByID = make(map[uint16]*Player)
	for id := uint16(1); id < 1000; id++ { // no free client ID
		w.playersByID[id] = &Player{ID: id}
	}
	w.publishCharacterEntry(p, p.CharSlot)
	if p.InWorld || p.Char != nil {
		t.Fatal("the full world accepted another character")
	}
	if ch.Equip[fairySlot].PausedUnix != now.Unix() {
		t.Fatal("character selection kept spending the fairy")
	}
}
