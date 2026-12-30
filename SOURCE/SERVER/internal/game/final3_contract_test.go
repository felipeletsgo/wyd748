package game

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func final3Frame(b []byte) []byte {
	binary.LittleEndian.PutUint16(b, uint16(len(b)))
	return b
}

func final3Decision(target uint16, action byte, id uint64) []byte {
	b := wire.Build(wire.OpTradeDecision, 1, 172)
	for i := 132; i < 147; i++ {
		b[i] = 255
	}
	binary.LittleEndian.PutUint16(b[154:], target)
	b[156], b[157] = 1, action
	binary.LittleEndian.PutUint64(b[160:], id)
	return final3Frame(b)
}
func TestFinal3TradeSessionAndStaleChecks(t *testing.T) {
	a, sa := networkedTestPlayer(1, "Sender", 2110, 2110)
	b, sb := networkedTestPlayer(2, "Peer", 2110, 2111)
	w := worldWithNetworkedPlayers(a, b)
	start := final3Decision(2, tradeInvite, 1)
	w.onTradeDecision(sa, start)
	if a.Trade == nil || a.Trade != b.incomingTrade {
		t.Fatal("missing invitation")
	}
	id := a.Trade.id
	w.onTradeDecision(sb, final3Decision(1, tradeEnd, id))
	w.onTradeDecision(sa, start)
	w.onTradeDecision(sb, final3Decision(1, tradeActive, id))
	if a.Trade != nil || b.Trade != nil || b.incomingTrade != nil {
		t.Fatal("resolved invitation reopened")
	}
	w.onTradeDecision(sa, final3Decision(2, tradeInvite, 2))
	if a.Trade == nil {
		t.Fatal("fresh invite refused")
	}
	next := a.Trade.id
	w.onTradeDecision(sb, final3Decision(1, tradeActive, next))
	if w.activeTradeOpponent(b) != a {
		t.Fatal("accept did not bind pair")
	}
	w.onTradeDecision(sb, final3Decision(1, tradeEnd, id))
	settleWrites(w)
	if w.activeTradeOpponent(b) != a {
		t.Fatal("stale decline closed successor")
	}
	a.Char.Gold = 55
	edit := final3Decision(2, tradeUpdate, next)
	binary.LittleEndian.PutUint32(edit[148:], 15)
	w.onTradeDecision(sa, edit)
	if a.Trade == nil || a.Trade.revision != 1 {
		t.Fatal("no revision")
	}
	stale := final3Decision(1, tradeUpdate, next)
	stale[152] = 1
	w.onTradeDecision(sb, stale)
	settleWrites(w)
	if a.Trade != nil || b.Trade != nil || a.Char.Gold != 55 {
		t.Fatal("stale confirmation applied")
	}
}

func TestFinal3PeerSealsBySlot(t *testing.T) {
	a, _ := networkedTestPlayer(1, "Seller", 2110, 2110)
	b, sb := networkedTestPlayer(2, "Buyer", 2110, 2111)
	w := worldWithNetworkedPlayers(a, b)
	a.Trade = &TradeState{OpponentID: 2, id: 17, revision: 3}
	for i, uid := range []string{"seal-one", "seal-two"} {
		id := uint16(i + 1)
		a.Char.Inv[i] = model.NewCelestialSeal(uid, id)
		a.Trade.Items[i] = a.Char.Inv[i]
		ch := *a.Char
		ch.Score = testScore(model.Score{Level: uint32(100 + i)})
		a.Account.CelestialCapsules = append(a.Account.CelestialCapsules, model.CelestialCapsule{ID: id, ItemUID: uid, Character: ch})
	}
	b.Account.CelestialCapsules = []model.CelestialCapsule{{ID: 1, Character: *b.Char}}
	w.sendTradeState(a, b, tradeUpdate)
	pkt, ok := sb.DequeuePacketForTest()
	if !ok || !wire.Decrypt(pkt) || len(pkt) != 772 || binary.LittleEndian.Uint32(pkt[168:]) != 3 {
		t.Fatal("invalid frame")
	}
	for i, cap := range a.Account.CelestialCapsules {
		want := wire.CNFCapsuleInfo(b.ID, cap.ID, capsuleInfoFor(&cap))
		if !bytes.Equal(pkt[172+40*i:212+40*i], want[12:]) {
			t.Fatalf("wrong seal %d", i)
		}
	}
	a.Trade.Items[0] = model.Item{}
	a.Trade.revision++
	w.sendTradeState(a, b, tradeUpdate)
	pkt, ok = sb.DequeuePacketForTest()
	if !ok || !wire.Decrypt(pkt) || len(pkt) != 772 || !bytes.Equal(pkt[172:212], make([]byte, 40)) {
		t.Fatal("stale preview retained")
	}
}

func TestFinal3KibitaPriceAndSnapshot(t *testing.T) {
	p, s := networkedTestPlayer(1, "Citizen", 2100, 2100)
	w := worldWithNetworkedPlayers(p)
	w.clock = newFakeClock(time.Unix(12345, 0))
	m := &Mob{ID: 1200}
	q := wire.KibitaQuoteData{Action: wire.KibitaActionCitizenship, BenefitParam: 1, GoldCost: 400000}
	if w.approveKibita(p, m, q, nil) {
		t.Fatal("unconfirmed purchase")
	}
	pkt, ok := s.DequeuePacketForTest()
	if !ok || !wire.Decrypt(pkt) {
		t.Fatal("quote missing")
	}
	sent, err := wire.ParseKibitaQuote(final3Frame(pkt))
	if err != nil {
		t.Fatal(err)
	}
	prev := p.kibitaQuote
	if !w.approveKibita(p, m, q, prev) {
		t.Fatal("fresh confirmation refused")
	}
	p.Char.Inv[1] = model.Item{Index: 420}
	if w.approveKibita(p, m, q, prev) {
		t.Fatal("inventory change accepted")
	}
	if got := panelText(t, p); got != "The request expired or your items changed. Talk to the NPC again." {
		t.Fatalf("refused confirmation notice = %q", got)
	}
	p.Char.Inv[1] = model.Item{}
	p.Char.Equip[model.CapeSlot] = model.Item{Index: 518}
	if w.approveKibita(p, m, q, prev) {
		t.Fatal("cape change accepted")
	}
	p.Char.Equip[model.CapeSlot] = prev.cape
	q.Action = wire.KibitaActionPermSoul
	if w.approveKibita(p, m, q, prev) {
		t.Fatal("different benefit accepted")
	}
	confirm := final3Frame(wire.KibitaConfirm(p.ID, sent.Action, m.ID, sent.Token))
	confirm[12] = 2
	if _, err := wire.ParseKibitaConfirm(confirm); err == nil {
		t.Fatal("accepted version")
	}
	confirm[12] = 1
	w.onKibitaConfirm(s, confirm)
	if p.kibitaQuote != nil {
		t.Fatal("failed decision not consumed")
	}
}

func TestFinal3MerchantPolicyBands(t *testing.T) {
	for _, policy := range []byte{0, 1, 2} {
		frame := final3Frame(wire.MerchantPricePolicy(1500, policy, 7))
		got, ok := wire.ParseMerchantPricePolicy(frame)
		if !ok || got.MerchantID != 1500 || got.Policy != policy || got.TaxRate != 7 {
			t.Fatal("policy mismatch")
		}
		frame[16] = 9
		if _, ok := wire.ParseMerchantPricePolicy(frame); ok {
			t.Fatal("unknown policy")
		}
	}
	for _, price := range []uint64{5000, 5001, 10000, 10001} {
		net := merchantSaleQuote(&model.Char{}, 419, price*4, 1, true)
		if net != price {
			t.Fatalf("price mismatch %d", net)
		}
	}
}

func TestBoundary3MixedFrames(t *testing.T) {
	a, _ := networkedTestPlayer(1, "Owner", 2100, 2100)
	b, s := networkedTestPlayer(2, "Viewer", 2100, 2101)
	w := worldWithNetworkedPlayers(a, b)
	a.Trade = &TradeState{OpponentID: b.ID, id: 81, revision: 5}
	seal := model.NewCelestialSeal("last-slot", 33)
	a.Char.Inv[2] = seal
	a.Trade.Items[14] = seal
	a.Account.CelestialCapsules = []model.CelestialCapsule{{ID: 33, ItemUID: seal.UID, Character: *a.Char}}
	w.sendTradeState(a, b, tradeUpdate)
	m := &Mob{ID: 1700}
	w.approveKibita(b, m, wire.KibitaQuoteData{Action: wire.KibitaActionPermSoul, ItemIndex: 321, ItemCount: 1, BenefitParam: 3}, nil)
	frame, ok := s.DequeuePacketForTest()
	if !ok || !wire.Decrypt(frame) || len(frame) != 772 || !bytes.Equal(frame[172:732], make([]byte, 560)) || !bytes.Equal(frame[732:], wire.CNFCapsuleInfo(b.ID, 33, capsuleInfoFor(&a.Account.CelestialCapsules[0]))[12:]) {
		t.Fatal("last slot mismatch")
	}
	frame, ok = s.DequeuePacketForTest()
	if !ok || !wire.Decrypt(frame) {
		t.Fatal("quote transport")
	}
	q, err := wire.ParseKibitaQuote(frame)
	if err != nil || q.ItemIndex != 321 || q.NPCID != m.ID || q.ItemCount != 1 {
		t.Fatalf("soul quote: %v", err)
	}
	prev := b.kibitaQuote
	w.onKibitaConfirm(s, final3Frame(wire.KibitaConfirm(b.ID, q.Action, m.ID+1, q.Token)))
	if b.kibitaQuote != prev {
		t.Fatal("wrong npc consumed")
	}
	w.onKibitaConfirm(s, final3Frame(wire.KibitaConfirm(b.ID, q.Action, m.ID, q.Token)))
	if b.kibitaQuote != nil {
		t.Fatal("token reused")
	}
}

func TestLedger3InvitationAndRewardOwnership(t *testing.T) {
	a, sa := networkedTestPlayer(1, "Prize", 2110, 2110)
	b, sb := networkedTestPlayer(2, "Peer", 2110, 2111)
	a.Char.UID = "uid-prize"
	b.Char.UID = "uid-peer"
	w := worldWithNetworkedPlayers(a, b)
	claimCriticalTestPlayers(t, w, a, b)
	w.onTradeDecision(sa, final3Decision(2, tradeInvite, 7))
	if a.Trade == nil || w.availableHellGateRecipient(a.Char.UID) != a {
		t.Fatal("invitation blocked award")
	}
	w.onTradeDecision(sb, final3Decision(1, tradeActive, a.Trade.id))
	if w.availableHellGateRecipient(a.Char.UID) != nil {
		t.Fatal("active trade did not block award")
	}
}
func TestLedger3GroundPartyReplacement(t *testing.T) {
	a, _ := networkedTestPlayer(1, "Source", 2100, 2100)
	b, _ := networkedTestPlayer(2, "Member", 2100, 2101)
	a.Char.UID = "uid-source"
	b.Char.UID = "uid-member"
	w := worldWithNetworkedPlayers(a, b)
	now := time.Unix(1700000000, 0)
	item := &GroundItem{OwnerUID: a.Char.UID, ProtectedUntil: now.Add(time.Minute), Expire: now.Add(time.Hour)}
	a.Party = &Party{Members: []*Player{a, b}}
	b.Party = a.Party
	if !w.groundPickupAllowed(b, item, now) {
		t.Fatal("party blocked")
	}
	a.Party = &Party{Members: []*Player{a}}
	if w.groundPickupAllowed(b, item, now) {
		t.Fatal("old party allowed")
	}
	b.Party = a.Party
	a.InWorld = false
	w.unindexPlayerCharacter(a)
	if w.groundPickupAllowed(b, item, now) {
		t.Fatal("missing owner allowed")
	}
	a.InWorld = true
	claimPlayers(w)
	w.indexPlayerCharacter(a)
	if w.groundPickupAllowed(b, item, now) {
		t.Fatal("party pointer alone granted pickup")
	}
	a.Party.Members = append(a.Party.Members, b)
	if !w.groundPickupAllowed(b, item, now) {
		t.Fatal("restored owner ignored")
	}
}

func TestReceipt3SupersededKibitaConsent(t *testing.T) {
	w, p, m, q := kibitaTestWorld(370)
	m.X, m.Y = 2101, 2100
	m.Def.Score = &model.Score{Merchant: 74}
	w.mobsByID[m.ID] = m
	w.questsByNPC = map[string]*model.QuestDef{"kibita": q}
	p.show(m.ID)
	request := make([]byte, 20)
	binary.LittleEndian.PutUint16(request[12:], m.ID)
	quote := func() []byte {
		w.onUseNPC(p.Session, request)
		frame, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(frame) {
			t.Fatal("no quote")
		}
		data, err := wire.ParseKibitaQuote(frame)
		if err != nil || data.Action != wire.KibitaActionPermSoul || data.ItemIndex != 5334 {
			t.Fatalf("bad quote: %v", err)
		}
		return final3Frame(wire.KibitaConfirm(p.ID, data.Action, data.NPCID, data.Token))
	}
	old := quote()
	current := quote()
	w.onKibitaConfirm(p.Session, old)
	settleWrites(w)
	if p.kibitaQuote == nil || specialSkillLearned(p.Char, 102) || itemStackAmount(p.Char.Inv[1]) != 2 {
		t.Fatal("old consent charged")
	}
	w.onKibitaConfirm(p.Session, current)
	settleWrites(w)
	if !specialSkillLearned(p.Char, 102) || itemStackAmount(p.Char.Inv[1]) != 1 || p.kibitaQuote != nil {
		t.Fatal("current quote did not settle")
	}
	w.onKibitaConfirm(p.Session, current)
	settleWrites(w)
	if itemStackAmount(p.Char.Inv[1]) != 1 {
		t.Fatal("duplicate charge")
	}
}

func TestReceipt3PartyOwnerSlotReuse(t *testing.T) {
	owner, _ := networkedTestPlayer(1, "Alpha", 2110, 2110)
	claimant, _ := networkedTestPlayer(2, "Beta", 2111, 2110)
	other, _ := networkedTestPlayer(1, "Gamma", 2110, 2110)
	owner.Char.UID = "original"
	claimant.Char.UID = "claimant"
	other.Char.UID = "other"
	w := worldWithNetworkedPlayers(owner, claimant)
	now := time.Unix(1720000000, 0)
	item := &GroundItem{OwnerUID: owner.Char.UID, ProtectedUntil: now.Add(time.Minute), Expire: now.Add(time.Hour)}
	claimant.Party = &Party{Members: []*Player{owner, claimant}}
	owner.Party = claimant.Party
	if !w.groundPickupAllowed(claimant, item, now) {
		t.Fatal("initial membership")
	}
	owner.InWorld = false
	delete(w.players, owner.Session)
	w.playersByID[1] = other
	w.players[other.Session] = other
	claimPlayers(w)
	other.Party = claimant.Party
	if w.groundPickupAllowed(claimant, item, now) {
		t.Fatal("numeric slot inherited rights")
	}
	owner.ID = 3
	owner.InWorld = true
	w.playersByID[3] = owner
	w.players[owner.Session] = owner
	claimPlayers(w)
	w.indexPlayerCharacter(owner)
	owner.Party = &Party{Members: []*Player{owner}}
	if w.groundPickupAllowed(claimant, item, now) {
		t.Fatal("former party retained rights")
	}
	claimant.Party = owner.Party
	owner.Party.Members = append(owner.Party.Members, claimant)
	if !w.groundPickupAllowed(claimant, item, now) {
		t.Fatal("new party denied")
	}
}
