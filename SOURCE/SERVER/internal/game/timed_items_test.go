package game

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

func premiumTestDef(index uint16, slot byte) model.ItemDef {
	return model.ItemDef{
		Index: index,
		Pos:   1 << slot,
		StaticEffects: []model.StaticEffect{
			{Name: "EF_CLASS", Value: 15},
			{Name: premiumTimedMarker, Value: 1},
			{Name: "EF_WDAY", Value: 30},
			{Name: "EF_AC", Value: 80},
			{Name: "EF_SAVEMANA", Value: 10},
			{Name: "EF_RUNSPEED", Value: 6},
			{Name: "EF_DAMAGE", Value: 520},
			{Name: "EF_MAGIC", Value: 65},
		},
	}
}

func timedSwapPacket(srcType, srcPos, dstType, dstPos byte) []byte {
	pkt := make([]byte, 20)
	pkt[12], pkt[13], pkt[14], pkt[15] = srcType, srcPos, dstType, dstPos
	return pkt
}

func newTimedSwapWorld(t *testing.T, saveErr error) (*World, *Player, *craftStore, *net.Session) {
	t.Helper()
	st := &craftStore{err: saveErr}
	item := model.Item{Index: 4300, UID: "33333333333343338333333333333333"}
	acc := &model.Account{Name: "premium", Chars: []model.Char{{
		Name:  "Premium",
		Class: 0,
		Inv:   [64]model.Item{item},
		Score: &model.Score{
			Version: model.ScoreVersion,
		},
	}}}
	session := net.NewTestSession(1, 64)
	p := &Player{Session: session, Account: acc, Char: &acc.Chars[0], CharSlot: 0, ID: 1, InWorld: true}
	w := inlineWorld(&World{
		store:   st,
		items:   map[uint16]model.ItemDef{4300: premiumTestDef(4300, fairySlot)},
		players: map[*net.Session]*Player{session: p},
		clock:   newFakeClock(time.Unix(1_700_000_000, 0).UTC()),
	})
	return w, p, st, session
}

func TestPremiumFirstEquipPersistsDeadlineBeforeConfirm(t *testing.T) {
	w, p, st, session := newTimedSwapWorld(t, nil)
	w.onSwapItem(session, timedSwapPacket(placeInv, 0, placeEquip, fairySlot))
	settleWrites(w)
	item := p.Char.Equip[fairySlot]
	if item.Index != 4300 || item.ActivatedUnix != w.now().Unix() ||
		item.ExpiresUnix != w.now().Add(30*24*time.Hour).Unix() {
		t.Fatalf("premium not activated: %+v", item)
	}
	if p.Char.Inv[0].Index != 0 || st.saves != 1 {
		t.Fatalf("swap not committed exactly once: inv=%+v saves=%d", p.Char.Inv[0], st.saves)
	}
}

func costumeSlotTestWorld(t *testing.T) (*World, *Player, *craftStore, *net.Session) {
	t.Helper()
	w, p, st, session := newTimedSwapWorld(t, nil)
	def := premiumTestDef(4300, model.CostumeSlot)
	def.Mesh = model.CostumeMesh
	w.items[4300] = def
	w.items[3900] = model.ItemDef{Index: 3900, Mesh: 2773, Pos: model.NativeCostumeSlotMask,
		StaticEffects: []model.StaticEffect{{Name: "EF_WDAY", Value: 3}}}
	return w, p, st, session
}

// Costume-slot extension: costumes equip and time out in slot 12, beside a
// familiar in slot 13; slot 13 no longer accepts them.
func TestCostumeSlotEquipsBesideFamiliar(t *testing.T) {
	w, p, st, session := costumeSlotTestWorld(t)
	p.Char.Inv[1] = model.Item{Index: 3900, UID: "44444444444444448444444444444444"}
	w.onSwapItem(session, timedSwapPacket(placeInv, 0, placeEquip, fairySlot))
	settleWrites(w)
	if p.Char.Equip[fairySlot].Index != 0 || p.Char.Inv[0].Index != 4300 {
		t.Fatalf("slot 13 accepted a costume: equip=%+v", p.Char.Equip[fairySlot])
	}
	w.onSwapItem(session, timedSwapPacket(placeInv, 0, placeEquip, model.CostumeSlot))
	settleWrites(w)
	w.onSwapItem(session, timedSwapPacket(placeInv, 1, placeEquip, fairySlot))
	settleWrites(w)
	costume, familiar := p.Char.Equip[model.CostumeSlot], p.Char.Equip[fairySlot]
	if costume.Index != 4300 || costume.ExpiresUnix != w.now().Add(30*24*time.Hour).Unix() ||
		familiar.Index != 3900 || familiar.ExpiresUnix != w.now().Add(3*24*time.Hour).Unix() || st.saves != 2 {
		t.Fatalf("costume=%+v familiar=%+v saves=%d", costume, familiar, st.saves)
	}
}

func TestEnterMigratesLegacyCostumeSlotAndKeepsDeadline(t *testing.T) {
	w, p, _, _ := costumeSlotTestWorld(t)
	now := w.now()
	legacy := model.Item{Index: 4300, UID: "33333333333343338333333333333333",
		ActivatedUnix: now.Add(-time.Hour).Unix(), ExpiresUnix: now.Add(time.Hour).Unix()}
	p.Char.Inv[0], p.Char.Equip[fairySlot] = model.Item{}, legacy
	if changed, err := w.planTimedEquipmentForEnter(p, now); err != nil || !changed {
		t.Fatal("the entry did not migrate the costume", err)
	}
	if p.Char.Equip[model.CostumeSlot] != legacy || p.Char.Equip[fairySlot].Index != 0 {
		t.Fatalf("costume=%+v slot13=%+v", p.Char.Equip[model.CostumeSlot], p.Char.Equip[fairySlot])
	}
	if changed, err := w.planTimedEquipmentForEnter(p, now); err != nil || changed {
		t.Fatalf("migration repeated: err=%v", err)
	}
}

// Timed horses carry no stats or lifetime in the item list; the mount catalog
// supplies the client g_pMountBonus2 values, final speed 6 and the deadline.
func TestPremiumHorseUsesCatalogSpeedBonusAndLifetime(t *testing.T) {
	w, p, st, session := newTimedSwapWorld(t, nil)
	w.items[3980] = model.ItemDef{Index: 3980, Pos: 1 << mountSlot,
		StaticEffects: []model.StaticEffect{{Name: "EF_CLASS", Value: 255}, {Name: premiumTimedMarker, Value: 1}}}
	w.mounts = model.MountCatalog{Premium: map[uint16]model.PremiumMountStats{
		3980: {Attack: 35, MagicPercent: 7, Evasion: 3, Resist: 4, Speed: 6, DurationDays: 3, RiderDamagePct: 80}}}
	p.Char.Inv[0] = model.Item{Index: 3980, UID: "55555555555555558555555555555555"}
	w.recalcPlayer(p.Char)
	before := *p.Char.RuntimeScore

	w.onSwapItem(session, timedSwapPacket(placeInv, 0, placeEquip, mountSlot))
	settleWrites(w)
	horse := p.Char.Equip[mountSlot]
	if horse.Index != 3980 || horse.ExpiresUnix != w.now().Add(3*24*time.Hour).Unix() || st.saves != 1 {
		t.Fatalf("horse not activated with its catalog lifetime: %+v saves=%d", horse, st.saves)
	}
	after := p.Char.RuntimeScore
	if after.AttackRun&0x0F != 6 || after.Attack != before.Attack+35 ||
		after.Evasion != before.Evasion+3 || after.ResistFire != before.ResistFire+4 {
		t.Fatalf("horse bonus not applied: before=%+v after=%+v", before, *after)
	}

	for incoming, want := range map[int]int{1000: 800, 1: 1, 0: 0} {
		if got := w.absorbMountDamage(p, incoming); got != want || p.Char.Equip[mountSlot] != horse {
			t.Errorf("damage %d on the horse = %d, want %d", incoming, got, want)
		}
	}

	w.clock.(*fakeClock).Advance(3*24*time.Hour + time.Second)
	w.recalcPlayer(p.Char)
	if p.Char.RuntimeScore.Attack != before.Attack || w.absorbMountDamage(p, 1000) != 1000 {
		t.Fatal("expired horse kept its bonus")
	}
}

func TestCriticalShireFirstEquipPublishesExpiry(t *testing.T) {
	w, p, _, backend, queue, release := criticalCargoFixture(t)
	seedCriticalEquipment(w, p)
	w.items[3980] = model.ItemDef{Index: 3980, Pos: 1 << mountSlot,
		StaticEffects: []model.StaticEffect{{Name: "EF_CLASS", Value: 255}, {Name: premiumTimedMarker, Value: 1}}}
	w.mounts = model.MountCatalog{Premium: map[uint16]model.PremiumMountStats{
		3980: {Speed: 6, DurationDays: 3},
	}}
	p.Char.Inv[8] = model.Item{Index: 3980, UID: "55555555555555558555555555555555"}

	w.onSwapItem(p.Session, criticalCargoSwapRequest(p, placeInv, 8, placeEquip, mountSlot))
	write := awaitCriticalWrite(t, backend.entered)
	horse := write.accounts[0].Chars[p.CharSlot].Equip[mountSlot]
	if horse.ExpiresUnix-horse.ActivatedUnix != 3*24*60*60 || p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("expected an unpublished three-day deadline in the write")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	swap, ok := p.Session.DequeuePacketForTest()
	if !ok || !wire.Decrypt(swap) || wire.ParseHeader(swap).Type != wire.OpSwapItem {
		t.Fatal("expected the committed slot move before the item snapshot")
	}
	update, ok := p.Session.DequeuePacketForTest()
	want := wire.SendItem(p.ID, placeEquip, mountSlot, horse)
	if !ok || !wire.Decrypt(update) || wire.ParseHeader(update).Type != wire.OpSendItem ||
		!bytes.Equal(update[12:], want[12:]) {
		t.Fatal("expected the newly activated horse with a full expiry date")
	}
}

func TestTimedEquipmentEntryRepairsInvalidRefinement(t *testing.T) {
	w, p, _, _ := newTimedSwapWorld(t, nil)
	now := w.now()
	w.items[3980] = model.ItemDef{Index: 3980, Pos: 1 << mountSlot,
		StaticEffects: []model.StaticEffect{{Name: premiumTimedMarker, Value: 1}}}
	fairy := model.Item{Index: 3915, UID: "33333333333343338333333333333333",
		Eff:           [6]byte{model.EffectNoTrade, 1, 43, 6},
		ActivatedUnix: now.Add(-time.Hour).Unix(), ExpiresUnix: now.Add(23*time.Hour + 13*time.Minute).Unix(),
		PausedUnix: now.Unix()}
	horse := model.Item{Index: 3980, UID: "55555555555555558555555555555555",
		Eff: [6]byte{43, 6}, ActivatedUnix: now.Add(-time.Hour).Unix(), ExpiresUnix: now.Add(71 * time.Hour).Unix()}
	p.Char.Inv[0] = fairy
	p.Account.Cargo[3] = horse
	fairy.Eff[2], fairy.Eff[3] = 0, 0
	horse.Eff = [6]byte{}
	if changed, err := w.planTimedEquipmentForEnter(p, now); err != nil || !changed ||
		p.Char.Inv[0] != fairy || p.Account.Cargo[3] != horse {
		t.Fatal("entry did not preserve timers, item UIDs and binding while repairing refinement")
	}
	if effects := model.ExpiryDisplayEffects(fairy, now); effects != [6]byte{111, 1, 107, 23, 108, 13} {
		t.Fatalf("the repaired fairy must show both hours and minutes: %v", effects)
	}
	if changed, err := w.planTimedEquipmentForEnter(p, now); err != nil || changed {
		t.Fatal("the repair is not idempotent")
	}
}

func TestTimedEquipmentEntryPersistsRepairPostgres(t *testing.T) {
	pg := newIsolatedAccountStore(t)
	w, p, _, _ := newTimedSwapWorld(t, nil)
	p.Account.PasswordHash = "fixture"
	w.store = pg
	w.items[3980] = model.ItemDef{Index: 3980, Pos: 1 << mountSlot,
		StaticEffects: []model.StaticEffect{{Name: premiumTimedMarker, Value: 1}}}
	now := w.now()
	horse := model.Item{Index: 3980, UID: "55555555555555558555555555555555",
		Eff: [6]byte{43, 6}, ActivatedUnix: now.Add(-time.Hour).Unix(), ExpiresUnix: now.Add(71 * time.Hour).Unix()}
	p.Char.Inv[0] = horse
	if err := pg.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	account, err := pg.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	p.Account, p.Char = account, &account.Chars[0]
	if changed, err := w.planTimedEquipmentForEnter(p, now); err != nil || !changed {
		t.Fatal("the entry did not repair the horse", err)
	}
	if err := pg.SaveAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	account, err = pg.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	horse.Eff = [6]byte{}
	if got := account.Chars[0].Inv[0]; got != horse {
		t.Fatalf("unexpected durable horse after repair: %+v", got)
	}
}

func TestPremiumFirstEquipSaveFailureRollsBackItemAndDeadline(t *testing.T) {
	w, p, st, session := newTimedSwapWorld(t, errors.New("db unavailable"))
	before := p.Char.Inv[0]
	w.onSwapItem(session, timedSwapPacket(placeInv, 0, placeEquip, fairySlot))
	settleWrites(w)
	if p.Char.Inv[0] != before || p.Char.Equip[fairySlot] != (model.Item{}) || st.saves != 1 {
		t.Fatalf("failed activation leaked: inv=%+v equip=%+v saves=%d",
			p.Char.Inv[0], p.Char.Equip[fairySlot], st.saves)
	}
}

func TestTimedEquipmentRelogDoesNotRestartUIDDeadline(t *testing.T) {
	w, p, st, _ := newTimedSwapWorld(t, nil)
	now := w.now()
	existing := model.Item{
		Index: 4300, UID: "33333333333343338333333333333333",
		ActivatedUnix: now.Add(-7 * 24 * time.Hour).Unix(),
		ExpiresUnix:   now.Add(23 * 24 * time.Hour).Unix(),
	}
	p.Char.Inv[0] = model.Item{}
	p.Char.Equip[fairySlot] = existing

	if _, err := w.planTimedEquipmentForEnter(p, now); err != nil {
		t.Fatalf("plan timed equipment: %v", err)
	}
	if p.Char.Equip[fairySlot] != existing {
		t.Fatalf("relog restarted UID deadline: got=%+v want=%+v", p.Char.Equip[fairySlot], existing)
	}
	if st.saves != 0 {
		t.Fatalf("unchanged deadline caused %d saves", st.saves)
	}
}

func TestTimedExpiryPersistsBeforeRemovalAndRollsBackOnFailure(t *testing.T) {
	for _, tc := range []struct {
		name    string
		saveErr error
		removed bool
	}{
		{name: "commit", removed: true},
		{name: "rollback", saveErr: errors.New("db unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, st, _ := newTimedSwapWorld(t, tc.saveErr)
			p.Char.Inv[0] = model.Item{}
			p.Char.Equip[fairySlot] = model.Item{
				Index: 4300, UID: "33333333333343338333333333333333",
				ActivatedUnix: w.now().Add(-31 * 24 * time.Hour).Unix(),
				ExpiresUnix:   w.now().Add(-24 * time.Hour).Unix(),
			}
			before := p.Char.Equip[fairySlot]
			w.tickTimedItems(w.now())
			settleWrites(w)
			if st.saves != 1 {
				t.Fatalf("saves=%d", st.saves)
			}
			if tc.removed && p.Char.Equip[fairySlot] != (model.Item{}) {
				t.Fatalf("expired item survived commit: %+v", p.Char.Equip[fairySlot])
			}
			if !tc.removed && p.Char.Equip[fairySlot] != before {
				t.Fatalf("failed expiry was not rolled back: %+v", p.Char.Equip[fairySlot])
			}
		})
	}
}

func TestTimedExpiryConsumesUIDFromInventoryCargoAndInactiveCharacter(t *testing.T) {
	w, p, st, _ := newTimedSwapWorld(t, nil)
	expired := model.Item{
		Index: 4300, UID: "33333333333343338333333333333333",
		ActivatedUnix: w.now().Add(-31 * 24 * time.Hour).Unix(),
		ExpiresUnix:   w.now().Add(-24 * time.Hour).Unix(),
	}
	p.Char.Inv[0] = expired
	p.Account.Cargo[1] = expired
	p.Account.Cargo[1].UID = "44444444444444448444444444444444"
	p.Account.Chars = append(p.Account.Chars, model.Char{Name: "Offline"})
	p.Char = &p.Account.Chars[0]
	p.Account.Chars[1].Inv[2] = expired
	p.Account.Chars[1].Inv[2].UID = "55555555555545558555555555555555"

	w.tickTimedItems(w.now())
	settleWrites(w)
	if st.saves != 1 || p.Char.Inv[0] != (model.Item{}) ||
		p.Account.Cargo[1] != (model.Item{}) || p.Account.Chars[1].Inv[2] != (model.Item{}) {
		t.Fatalf("expired UID survived: saves=%d inv=%+v cargo=%+v offline=%+v",
			st.saves, p.Char.Inv[0], p.Account.Cargo[1], p.Account.Chars[1].Inv[2])
	}
}

func TestPremiumMountCatalogBonusIsExactAndExpires(t *testing.T) {
	w := inlineWorld(&World{items: map[uint16]model.ItemDef{4200: premiumTestDef(4200, mountSlot)}})
	now := time.Unix(1_700_000_000, 0).UTC()
	ch := &model.Char{}
	ch.Equip[mountSlot] = model.Item{
		Index: 4200, UID: "44444444444444448444444444444444",
		ActivatedUnix: now.Unix(), ExpiresUnix: now.Add(30 * 24 * time.Hour).Unix(),
	}
	if got := w.premiumMountBonus(ch, now); got != (premiumMountStats{attack: 520, magicPercent: 65, runSpeed: 6}) {
		t.Fatalf("premium mount bonus=%+v", got)
	}
	if got := w.premiumMountBonus(ch, now.Add(30*24*time.Hour)); got != (premiumMountStats{}) {
		t.Fatalf("expired premium mount bonus=%+v", got)
	}
}

func TestTimedMountLosesBonusesBetweenSweeps(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	clock := newFakeClock(time.Unix(1_800_000_000, 0))
	w.clock = clock
	w.items[4200] = premiumTestDef(4200, mountSlot)
	w.nextAutoSave = clock.Now().Add(time.Hour)
	w.nextTimedItemSweep = clock.Now().Add(timedItemSweepInterval)
	w.recalcPlayer(p.Char)
	attack, magic, interval := playerAttack(p.Char), playerMagicAttack(p.Char), movementStepInterval(p)
	item := model.Item{Index: 4200, UID: "timed-mount", ActivatedUnix: clock.Now().Unix(),
		ExpiresUnix: clock.Now().Add(time.Second).Unix()}
	p.Char.Equip[mountSlot] = item
	w.recalcPlayer(p.Char)
	if playerAttack(p.Char) <= attack || playerMagicAttack(p.Char) <= magic || movementStepInterval(p) >= interval {
		t.Fatal("fixture did not grant the mount bonuses")
	}

	startX := p.X
	w.beginPlayerMovement(p, p.X, p.Y, p.X+12, p.Y, []byte("666666666666"), []byte("666666666666"), 0, clock.Now())
	clock.Advance(time.Second)
	dueAtExpiry := movementStepsDue(p, clock.Now())
	clock.Advance(time.Second)
	w.tick()
	if playerAttack(p.Char) != attack || playerMagicAttack(p.Char) != magic || movementStepInterval(p) != interval {
		t.Fatalf("expired mount retained cached attack=%d magic=%d movement=%s",
			playerAttack(p.Char), playerMagicAttack(p.Char), movementStepInterval(p))
	}
	if p.X != startX+uint16(dueAtExpiry) || p.MovePublished || p.Char.Equip[mountSlot] != item || st.saves != 0 {
		t.Fatal("expiry retained the boosted route or removed the item before persistence")
	}
}

func TestPremiumMountRecalcAppliesCatalogBonuses(t *testing.T) {
	now := time.Unix(1_700_000_000, 0).UTC()
	def := premiumTestDef(4200, mountSlot)
	def.StaticEffects = append(def.StaticEffects,
		model.StaticEffect{Name: "EF_PARRY", Value: 5},
		model.StaticEffect{Name: "EF_RESISTALL", Value: 25},
	)
	w := inlineWorld(&World{
		items: map[uint16]model.ItemDef{4200: def},
		clock: newFakeClock(now),
	})
	newChar := func() *model.Char {
		return &model.Char{Class: 1, Score: &model.Score{
			Version: model.ScoreVersion,
			Attack:  100, MagicAttack: 200, AttackRun: 1,
			MaxHP: 100, CurHP: 100, MaxMP: 100, CurMP: 100,
		}}
	}
	plain := newChar()
	w.recalcPlayer(plain)
	premium := newChar()
	premium.Equip[mountSlot] = model.Item{
		Index: 4200, UID: "44444444444444448444444444444444",
		ActivatedUnix: now.Unix(), ExpiresUnix: now.Add(30 * 24 * time.Hour).Unix(),
	}
	w.recalcPlayer(premium)
	if got, want := playerAttack(premium), playerAttack(plain)+520; got != want {
		t.Fatalf("attack=%d want=%d", got, want)
	}
	if got, want := playerMagicAttack(premium), playerMagicAttack(plain)*165/100; got != want {
		t.Fatalf("magic attack=%d want=%d", got, want)
	}
	if got, want := int(playerAttackRun(premium)&0x0f), 6; got != want {
		t.Fatalf("run speed=%d want=%d", got, want)
	}
	base, mounted := effectiveScore(plain), effectiveScore(premium)
	if mounted.Evasion != base.Evasion+5 ||
		mounted.ResistFire != base.ResistFire+25 ||
		mounted.ResistIce != base.ResistIce+25 ||
		mounted.ResistHoly != base.ResistHoly+25 ||
		mounted.ResistThunder != base.ResistThunder+25 {
		t.Fatalf("evasion and resistance differ from the catalog: base=%+v mounted=%+v", base, mounted)
	}
	w.clock = newFakeClock(now.Add(30 * 24 * time.Hour))
	w.recalcPlayer(premium)
	expired := effectiveScore(premium)
	if *expired != *base {
		t.Fatalf("expired mount changed score: base=%+v expired=%+v", base, expired)
	}
}

func TestTimedEntryRejectsInvalidMetadata(t *testing.T) {
	w, _, p, _ := manaControlCombatFixture(t, false)
	w.items = map[uint16]model.ItemDef{4300: premiumTestDef(4300, fairySlot)}
	p.Char.Equip[fairySlot] = model.Item{Index: 4300, UID: "live-timed-item", ExpiresUnix: w.now().Add(time.Hour).Unix()}
	if _, err := w.planTimedEquipmentForEnter(p, w.now()); err == nil || err.Error() != "invalid timed item metadata" {
		t.Fatalf("metadata without an activation time was accepted: %v", err)
	}
}
