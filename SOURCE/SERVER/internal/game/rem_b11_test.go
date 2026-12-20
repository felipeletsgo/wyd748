package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestRemB11AbilityResetProposalPremiumAndNoRecovery(t *testing.T) {
	w, p, _, _ := abilityResetTestWorld(t)
	raw, ok := naturalStats(p.Char)
	if !ok {
		t.Fatal("missing base stats")
	}
	base := [4]uint32{uint32(raw[0]), uint32(raw[1]), uint32(raw[2]), uint32(raw[3])}
	p.Char.Score.Str, p.Char.Score.Int, p.Char.Score.Dex, p.Char.Score.Con = base[0], base[1], base[2], base[3]
	w.recalcPlayer(p.Char)
	p.Char.Inv[0] = model.Item{Index: abilityResetPremiumItem}
	for i := 1; i <= 4; i++ {
		p.Char.Inv[i] = model.Item{Index: 4131}
	}
	if !canPaySapphires(p.Char, abilityResetSapphireCost) {
		t.Fatalf("expected 4 sapphire packs to cover reset cost")
	}
	if prop, msg := w.proposeAbilityReset(p.Char); msg != "_WG_No_Distributed_Points" || prop.recovered != 0 || prop.usePremium {
		t.Fatalf("expected no-recovery refusal, got recovered=%d usePremium=%v msg=%q", prop.recovered, prop.usePremium, msg)
	}
	p.Char.Score.Dex += 8
	w.recalcPlayer(p.Char)
	prop, msg := w.proposeAbilityReset(p.Char)
	if msg != "" || !prop.usePremium || prop.recovered != 8 || prop.char.Score == nil {
		t.Fatalf("expected premium proposal recovering 8, got recovered=%d usePremium=%v msg=%q", prop.recovered, prop.usePremium, msg)
	}
	if p.Char.Score.Str != base[0] || p.Char.Score.Int != base[1] || p.Char.Score.Dex != base[2]+8 || p.Char.Score.Con != base[3] ||
		countInventoryItem(p.Char, abilityResetPremiumItem) != 1 || countInventoryItem(p.Char, 4131) != 4 {
		t.Fatalf("expected live player stats and inventory untouched")
	}
	if prop.char.Score.Str != base[0] || prop.char.Score.Int != base[1] || prop.char.Score.Dex != base[2] || prop.char.Score.Con != base[3] ||
		countInventoryItem(&prop.char, abilityResetPremiumItem) != 0 || countInventoryItem(&prop.char, 4131) != 4 {
		t.Fatalf("expected proposal to reset Dex and consume premium only")
	}
}

func TestRemB11CanGrantItemCountersCapacityAndOverflow(t *testing.T) {
	rule := model.VolatileRule{
		Action:   "grant_counter",
		Counters: map[string]uint32{"bonus": 7, "extra": 13},
	}
	p := &Player{SpecialCoins: map[string]uint32{
		"bonus": model.MaxQuestCounter - 7,
		"extra": model.MaxQuestCounter - 12,
	}}
	if canGrantItemCounters(p, 9999, rule) {
		t.Fatalf("expected refusal when one counter is 1 short of capacity")
	}
	p.SpecialCoins = map[string]uint32{
		"bonus": model.MaxQuestCounter - 7,
		"extra": model.MaxQuestCounter - 13,
	}
	if !canGrantItemCounters(p, 9999, rule) {
		t.Fatalf("expected acceptance on exact fit for both counters")
	}
	p.SpecialCoins = map[string]uint32{
		"bonus": model.MaxQuestCounter + 1,
		"extra": 0,
	}
	if canGrantItemCounters(p, 9999, rule) {
		t.Fatalf("expected refusal when counter balance exceeds MaxQuestCounter")
	}
}

func TestRemB11LoadCelestialFormAtomicAndExpiredSlots(t *testing.T) {
	now := time.Unix(500, 0)
	live := now.Add(time.Minute)
	expired := now.Add(-time.Second)
	buff80 := model.Affect{Type: 80, SourceItemIndex: 3100, ExpiresAt: live}
	buff81 := model.Affect{Type: 81, SourceItemIndex: 3101, ExpiresAt: live}
	ch := &model.Char{Class: 1, Exp: 100, Score: &model.Score{Level: 200}}
	ch.Affects[0] = buff80
	ch.Affects[1] = buff81

	form := model.CelestialForm{Class: 2, Exp: 200, Score: &model.Score{Level: 300}}
	tVal := form.Affects[0].Type
	for i := 0; i < 15; i++ {
		tVal++
		form.Affects[i] = model.Affect{Type: tVal, ExpiresAt: live}
	}
	form.Affects[15] = model.Affect{Type: affectSoulLimit, ExpiresAt: expired}

	if loadCelestialForm(ch, form, now) {
		t.Fatalf("expected atomic refusal with only slot 15 expired for 2 item buffs")
	}
	if ch.Class != 1 || ch.Exp != 100 || ch.Score == nil || ch.Score.Level != 200 ||
		ch.Affects[0].Type != 80 || ch.Affects[0].SourceItemIndex != 3100 ||
		ch.Affects[1].Type != 81 || ch.Affects[1].SourceItemIndex != 3101 ||
		ch.Affects[6].Type != 0 || ch.Affects[15].Type != 0 {
		t.Fatalf("expected char state unchanged after atomic refusal")
	}

	form.Affects[6].ExpiresAt = expired
	if !loadCelestialForm(ch, form, now) {
		t.Fatalf("expected merge to succeed after expiring destination slot 6 and slot 15")
	}
	if ch.Class != 2 || ch.Exp != 200 || ch.Score != form.Score {
		t.Fatalf("expected celestial form fields loaded")
	}
	if ch.Affects[6].Type != 80 || ch.Affects[6].SourceItemIndex != 3100 || !ch.Affects[6].ExpiresAt.Equal(live) {
		t.Fatalf("expected buff 80 in expired slot 6, got %+v", ch.Affects[6])
	}
	if ch.Affects[15].Type != 81 || ch.Affects[15].SourceItemIndex != 3101 || !ch.Affects[15].ExpiresAt.Equal(live) {
		t.Fatalf("expected buff 81 in expired slot 15, got %+v", ch.Affects[15])
	}
	if ch.Affects[0].Type != 1 || ch.Affects[14].Type != 15 {
		t.Fatalf("expected live destination affects preserved")
	}
}
