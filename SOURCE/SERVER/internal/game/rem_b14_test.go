package game

import (
	"bytes"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestRemB14GoldSlotDedup(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Killer", 2100, 2100)
	p.Char.Equip[1] = model.Item{
		Index: 3505,
		Eff:   [6]byte{43, 9, 3, 30, 4, 40},
	}
	w := worldWithNetworkedPlayers(p)

	w.publishKillBatchPlayerState([]*killRewardPlan{
		{killer: p, gold: 13},
		{killer: p, gold: 17},
	})

	pkt, ok := p.Session.DequeuePacketForTest()
	if !ok {
		t.Fatalf("expected queued UpdateEtc packet")
	}
	if !wire.Decrypt(pkt) {
		t.Fatalf("failed to decrypt UpdateEtc packet: %x", pkt)
	}
	if want := wire.UpdateEtc(p.ID, *p.Char); len(pkt) != len(want) || len(pkt) < 12 || !bytes.Equal(pkt[4:8], want[4:8]) || !bytes.Equal(pkt[12:], want[12:]) {
		t.Fatalf("UpdateEtc mismatch: got %x, want %x", pkt, want)
	}
	if extra, ok := p.Session.DequeuePacketForTest(); ok {
		t.Fatalf("expected single UpdateEtc packet, got extra %x", extra)
	}

	sendOwnerEquipSlot(p, 1)
	pkt, ok = p.Session.DequeuePacketForTest()
	if !ok {
		t.Fatalf("expected queued SendItem packet")
	}
	if !wire.Decrypt(pkt) {
		t.Fatalf("failed to decrypt SendItem packet: %x", pkt)
	}
	if want := wire.SendItem(p.ID, placeEquip, 1, p.Char.Equip[1]); len(pkt) != len(want) || len(pkt) < 12 || !bytes.Equal(pkt[4:8], want[4:8]) || !bytes.Equal(pkt[12:], want[12:]) {
		t.Fatalf("SendItem mismatch: got %x, want %x", pkt, want)
	}
	if extra, ok := p.Session.DequeuePacketForTest(); ok {
		t.Fatalf("expected empty queue at end, got extra %x", extra)
	}
}

func TestRemB15Boundary(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Killer", 2100, 2100)
	p.Party = nil
	p.Char.Gold = 100058
	if p.Char.Score == nil {
		p.Char.Score = &model.Score{}
	}
	p.Char.Score.Version = model.ScoreVersion
	p.Char.Score.Level = 147
	limit := heldExperienceLimit(p.Char)
	p.Char.Hold = limit + 77
	syncProgression(p.Char)
	if p.Char.Hold != limit || p.Char.Hold != heldExperienceLimit(p.Char) {
		t.Fatalf("expected Hold normalized to %d, got %d", limit, p.Char.Hold)
	}
	w := worldWithNetworkedPlayers(p)

	w.publishKillBatchPlayerState([]*killRewardPlan{
		{killer: p, gold: 5},
		{killer: p, gold: 20, shares: []partyExpShare{{player: p}}},
		{killer: p, gold: 33},
	})

	pkt, ok := p.Session.DequeuePacketForTest()
	if !ok {
		t.Fatalf("expected queued UpdateEtc packet")
	}
	if !wire.Decrypt(pkt) {
		t.Fatalf("failed to decrypt UpdateEtc packet: %x", pkt)
	}
	if want := wire.UpdateEtc(p.ID, *p.Char); len(pkt) != len(want) || len(pkt) < 12 || !bytes.Equal(pkt[4:8], want[4:8]) || !bytes.Equal(pkt[12:], want[12:]) {
		t.Fatalf("UpdateEtc mismatch: got %x, want %x", pkt, want)
	}
	if extra, ok := p.Session.DequeuePacketForTest(); ok {
		t.Fatalf("expected single UpdateEtc packet, got extra %x", extra)
	}
}

func TestRemB14LockedPair(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Eligible", 2100, 2100)
	lockedDebt, _ := networkedTestPlayer(2, "LockedDebt", 2100, 2100)
	lockedMount, _ := networkedTestPlayer(3, "LockedMount", 2100, 2100)

	lockedDebt.Char.Evolution = "celestial"
	lockedDebt.Char.Score.Level = 39
	lockedDebt.Char.CelestialLevel40Unlocked = false
	lockedDebt.Char.Hold = 27

	lockedMount.Char.Evolution = "celestial"
	lockedMount.Char.Score.Level = 39
	lockedMount.Char.CelestialLevel40Unlocked = false
	lockedMount.Char.Equip[mountSlot] = model.Item{
		Index: 2330,
		Eff:   [6]byte{20, 0, 5, 10, 20, 30},
	}
	beforeMount := lockedMount.Char.Equip[mountSlot]

	party := &Party{Members: []*Player{p, lockedDebt, lockedMount}}
	p.Party = party
	lockedDebt.Party = party
	lockedMount.Party = party
	w := worldWithNetworkedPlayers(p, lockedDebt, lockedMount)

	m := &Mob{Def: &model.NPCDef{Score: &model.Score{Level: 85}}}
	shares := w.partyKillRewardShares(p, m, 1000, 7)
	if len(shares) != 3 {
		t.Fatalf("expected 3 shares, got %d", len(shares))
	}
	wantPlayers := []*Player{p, lockedDebt, lockedMount}
	for i, want := range wantPlayers {
		if shares[i].player != want || shares[i].reward != 1070 {
			t.Fatalf("share[%d] = (%v, %d), want (%v, 1070)", i, shares[i].player, shares[i].reward, want)
		}
	}
	if lockedMount.Char.Equip[mountSlot] != beforeMount {
		t.Fatalf("hatchling mutated: got %+v, want %+v", lockedMount.Char.Equip[mountSlot], beforeMount)
	}

	grantCombatExp(lockedDebt.Char, 1070)
	if lockedDebt.Char.Hold != 0 {
		t.Fatalf("expected Hold debt paid to 0, got %d", lockedDebt.Char.Hold)
	}
	if lockedDebt.Char.Exp != 0 {
		t.Fatalf("expected no Exp gained while locked, got %d", lockedDebt.Char.Exp)
	}
}
