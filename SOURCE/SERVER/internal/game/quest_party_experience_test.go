package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func joinQuestParty(players ...*Player) {
	party := &Party{Members: players}
	for _, p := range players {
		p.Party = party
	}
}

func TestQuestPartyExperienceInstalledItems(t *testing.T) {
	catalog, volatiles := fairyDustCatalog(t)
	for index, share := range map[uint16]uint32{4117: 7000, 4118: 14000, 4119: 32000, 4120: 64000, 4121: 130000} {
		t.Run(fmt.Sprint(index), func(t *testing.T) {
			rule, code, ok := volatiles.Rule(index)
			if !ok || code != 191 || rule.Action != "quest_reward" {
				t.Fatal("missing installed quest reward")
			}
			w, owner, _ := questRewardTestPlayer(t, rule.MinLevel)
			w.items, w.volatiles = catalog.Items, volatiles
			leader := addZonePlayer(w, 2, 3500, 3100, 500)
			member := addZonePlayer(w, 3, 2101, 2101, 500)
			leader.Account.Name, member.Account.Name = "leader", "member"
			claimPlayers(w)
			leader.Char.Score.Level, leader.Char.Evolution = 349, "mortal"
			leader.Char.Exp = mortalNextLevel[349]
			member.Char.Score.Level = 10
			member.Char.Exp = mortalNextLevel[10]
			const initialHold = 100
			member.Char.Hold = initialHold
			joinQuestParty(leader, owner, member)
			owner.Char.Inv[0] = model.Item{Index: index, Eff: [6]byte{effectAmount, 2}}
			owner.Char.Exp = mortalNextLevel[rule.MinLevel]
			before, beforeMember := owner.Char.Exp, member.Char.Exp
			st := &killAuditStore{session: owner.Session}
			w.store = st
			w.onUseItem(owner.Session, useItemPacket(0, 0))
			settleWrites(w)
			if st.saves != 1 || len(st.saved) != 3 || st.queuedAtSave != 0 ||
				owner.Char.Exp != before+10*share || owner.Char.Gold != rule.Gold || itemStackAmount(owner.Char.Inv[0]) != 1 {
				t.Fatal("one use must retain the full personal reward and commit a single batch")
			}
			if leader.Char.Exp != mortalNextLevel[349]+share || member.Char.Exp != beforeMember+share ||
				member.Char.Hold != initialHold || member.Char.Gold != 0 || leader.Char.Gold != 0 ||
				st.saved[1].Chars[0].Exp != leader.Char.Exp || st.saved[2].Chars[0].Exp != member.Char.Exp ||
				st.saved[2].Chars[0].Hold != initialHold {
				t.Fatal("each other Mortal must receive a separate share without gold or debt repayment")
			}
		})
	}
}

func TestQuestPartyExperienceLimitsAndRate(t *testing.T) {
	w, owner, _ := questRewardTestPlayer(t, 39)
	w.gameplay.EXPRatePercent = 150
	w.gameplay.PartyEXPBonusPercent = 50
	st := &killAuditStore{session: owner.Session}
	w.store = st
	group := []*Player{owner}
	for id := uint16(2); id <= 11; id++ {
		p := addZonePlayer(w, id, 2101, 2101, 500)
		p.Account.Name = fmt.Sprintf("member%d", id)
		claimPlayers(w)
		group = append(group, p)
	}
	joinQuestParty(group...)
	normal, capped := group[1], group[2]
	owner.Char.Affects[0] = model.Affect{Type: affectDoubleExp, ExpiresAt: w.now().Add(time.Hour)}
	normal.Char.Affects[0] = owner.Char.Affects[0]
	capped.Char.Score.Level, capped.Char.Exp = 349, mortalNextLevel[350]-5
	group[3].Char.Score.Level = 350
	group[4].Char.Evolution = "arch"
	group[5].Char.Evolution = "celestial"
	group[6].InWorld = false
	group[7].Session.Close()
	group[8].Party = nil
	delete(w.players, group[9].Session)
	private := group[10]
	w.playerInstance = map[uint16]string{private.ID: "room"}
	w.itemInstances = map[string]*ItemInstance{"room": {RuntimeID: "room", MemberIDs: []uint16{private.ID}}}
	owner.Party.Members = append(owner.Party.Members, normal)
	w.admitItemExperience(owner, 0, wisdomBoxRule(), 191)
	settleWrites(w)
	if len(st.saved) != 3 || owner.Char.Exp != 15000 || normal.Char.Exp != 750 || normal.Char.Gold != 0 {
		t.Fatalf("accounts=%d owner=%d member=%d", len(st.saved), owner.Char.Exp, normal.Char.Exp)
	}
	if capped.Char.Exp != mortalNextLevel[350] || capped.Char.Score.Level != 350 || capped.Char.CP != 5 {
		t.Fatal("the last five points must reach displayed level 351 exactly")
	}
	for _, member := range group[3:] {
		if member.Char.Exp != 0 {
			t.Fatalf("ineligible player %d received EXP", member.ID)
		}
	}
	owner.Char.Inv[0] = model.Item{Index: 4117}
	w.admitItemExperience(owner, 0, wisdomBoxRule(), 191)
	settleWrites(w)
	if len(st.saved) != 2 || capped.Char.Exp != mortalNextLevel[350] || normal.Char.Exp != 1500 {
		t.Fatal("another item shared past the cap or missed a member")
	}
}

func TestQuestPartyExperiencePackets(t *testing.T) {
	for _, tc := range []struct {
		language lang.Language
		notice   string
	}{
		{lang.English, "Party quest bonus +7 EXP."},
		{lang.Portuguese, portugueseText(t, "Bônus de quest em grupo +7 EXP.")},
	} {
		w, owner, _ := questRewardTestPlayer(t, 39)
		w.language, w.store = tc.language, &batchGameStore{}
		member := addZonePlayer(w, 2, 2101, 2100, 500)
		member.Account.Name = "recipient"
		claimPlayers(w)
		member.Char.Score.Level, member.Char.Exp = 349, mortalNextLevel[350]-7
		joinQuestParty(owner, member)
		w.admitItemExperience(owner, 0, wisdomBoxRule(), 191)
		settleWrites(w)
		var notices, updates int
		for packet, ok := member.Session.DequeuePacketForTest(); ok; packet, ok = member.Session.DequeuePacketForTest() {
			if !wire.Decrypt(packet) {
				t.Fatal("invalid party packet")
			}
			switch wire.ParseHeader(packet).Type {
			case wire.OpMessagePanel:
				notices++
				if !bytes.Contains(packet[12:], []byte(tc.notice)) {
					t.Fatalf("expected %q, got %q", tc.notice, packet[12:])
				}
			case wire.OpUpdateEtc:
				updates++
				if binary.LittleEndian.Uint32(packet[16:20]) != mortalNextLevel[350] {
					t.Fatal("the update did not carry the final EXP")
				}
			case wire.OpSendItem:
				t.Fatal("a recipient received another player's inventory slot")
			}
		}
		if notices != 1 || updates != 1 {
			t.Fatalf("notices=%d updates=%d", notices, updates)
		}
	}
}

func TestQuestPartyExperienceOtherItemAndRollback(t *testing.T) {
	w, owner, _ := questRewardTestPlayer(t, 39)
	member := addZonePlayer(w, 2, 2100, 2100, 500)
	member.Account.Name = "other"
	claimPlayers(w)
	joinQuestParty(owner, member)
	st := &killAuditStore{session: owner.Session}
	w.store = st
	owner.Char.Inv[0] = model.Item{Index: 4116}
	w.admitItemExperience(owner, 0, wisdomBoxRule(), 191)
	settleWrites(w)
	if owner.Char.Exp != 5000 || member.Char.Exp != 0 || len(st.saved) != 1 {
		t.Fatal("unlisted quest reward shared EXP")
	}
	owner.Char.Inv[0] = model.Item{Index: 4117}
	before, other := accountStateSnapshot(owner.Account), accountStateSnapshot(member.Account)
	st.err = errors.New("batch rejected")
	packets := member.Session.QueuedPacketsForTest()
	w.admitItemExperience(owner, 0, wisdomBoxRule(), 191)
	settleWrites(w)
	if len(st.saved) != 2 || !reflect.DeepEqual(before, accountStateSnapshot(owner.Account)) ||
		!reflect.DeepEqual(other, accountStateSnapshot(member.Account)) || member.Session.QueuedPacketsForTest() != packets {
		t.Fatal("a failed save published a partial reward")
	}
}

func TestQuestPartyExperienceCriticalSettlement(t *testing.T) {
	for _, outcome := range []string{"commit", "disconnect", "reject", "unknown"} {
		t.Run(outcome, func(t *testing.T) {
			w, owner, _, _, backend, queue, release := criticalTreasuryFixture(t, 0)
			peer := criticalTinyTradePeer(t, w, owner)
			member, _ := networkedTestPlayer(3, "Third", 3100, 3200)
			w.players[member.Session], w.playersByID[member.ID] = member, member
			claimPlayers(w)
			w.indexPlayerCharacter(member)
			if !w.claimAccountSession(member.Session, member.Account.Name) {
				t.Fatal("member admission failed")
			}
			outsider, _ := networkedTestPlayer(4, "Trader", 3101, 3200)
			w.players[outsider.Session], w.playersByID[outsider.ID] = outsider, outsider
			claimPlayers(w)
			member.Trade = &TradeState{OpponentID: outsider.ID}
			outsider.Trade = &TradeState{OpponentID: member.ID}
			joinQuestParty(peer, member, owner)
			owner.Char.Score.Level, owner.Char.Exp = 39, mortalNextLevel[39]
			owner.Char.Inv[0] = model.Item{Index: 4117, Eff: [6]byte{effectAmount, 2}}
			w.gameplay.EXPRatePercent = 100
			w.items = map[uint16]model.ItemDef{4117: {Index: 4117}}
			w.volatiles = model.VolatileCatalog{Items: map[uint16]model.VolatileRule{4117: wisdomBoxRule()},
				ItemCodes: map[uint16]int{4117: 191}}
			switch outcome {
			case "reject":
				backend.failure = criticalCertifiedRejection(t)
			case "unknown":
				backend.failure = errors.New("unknown commit outcome")
			}
			before := accountStateSnapshotsForTest([]*model.Account{owner.Account, peer.Account, member.Account})
			use := func() { w.onUseItem(owner.Session, useItemPacket(0, 0)); settleWrites(w) }
			use()
			write := awaitCriticalWrite(t, backend.entered)
			if len(write.accounts) != 3 || itemStackAmount(write.accounts[0].Chars[0].Inv[0]) != 1 ||
				write.accounts[1].Chars[0].Exp != 500 || write.accounts[2].Chars[0].Exp != 500 {
				t.Fatal("incomplete batch or duplicate trading partner")
			}
			use()
			if outcome == "disconnect" {
				owner.Session.Close()
			}
			release()
			result := awaitCriticalResult(t, queue)
			for i, p := range []*Player{owner, peer, member} {
				if !w.criticalPlayerReserved(p) || !reflect.DeepEqual(accountStateSnapshot(p.Account), before[i]) ||
					p.Session.QueuedPacketsForTest() != 0 || len(backend.entered) != 0 {
					t.Fatal("repeated use or publication before acknowledgement")
				}
			}
			w.applyCriticalCompletion(result)
			// An unknown outcome ends the recipient's session, and with it the trade.
			if outcome == "unknown" {
				if member.Trade != nil || outsider.Trade != nil || outsider.PersistencePoisoned || outsider.Session.IsClosed() {
					t.Fatal("containment kept a trade open or reached the outside partner")
				}
			} else if member.Trade == nil || outsider.Trade == nil || outsider.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("the owner's item use cancelled a recipient's unrelated trade")
			}
			for i, p := range []*Player{owner, peer, member} {
				if w.criticalPlayerReserved(p) != (outcome == "unknown") {
					t.Fatal("incorrect reservation after settlement")
				}
				if outcome == "commit" || outcome == "disconnect" {
					if !reflect.DeepEqual(accountPersistenceSnapshot(p.Account), write.accounts[i]) ||
						p != member && p.Trade != nil || !p.Session.IsClosed() && p.Session.QueuedPacketsForTest() == 0 {
						t.Fatalf("player %d did not receive the committed result", p.ID)
					}
				} else if !reflect.DeepEqual(accountStateSnapshot(p.Account), before[i]) ||
					p == peer && p.Session.QueuedPacketsForTest() != 0 || peer.Trade == nil || owner.Trade == nil {
					t.Fatal("failed save changed the offer or a participant")
				}
			}
			if outcome == "unknown" {
				return
			}
			for packet, ok := member.Session.DequeuePacketForTest(); ok; packet, ok = member.Session.DequeuePacketForTest() {
				if !wire.Decrypt(packet) || wire.ParseHeader(packet).Type == wire.OpCloseTrade {
					t.Fatal("the recipient received an invalid packet or a trade cancellation")
				}
			}
		})
	}
}

func TestQuestPartyExperiencePostgres(t *testing.T) {
	st := newIsolatedAccountStore(t)
	w, owner, _ := questRewardTestPlayer(t, 39)
	member := addZonePlayer(w, 2, 3400, 3500, 500)
	owner.Char.Exp = mortalNextLevel[39]
	member.Char.Score.Level, member.Char.Exp = 349, mortalNextLevel[350]-1
	for i, p := range []*Player{owner, member} {
		p.Account.Name, p.Account.PasswordHash = fmt.Sprintf("qparty%d", i), "test-only"
		p.Char.Name = fmt.Sprintf("Quest%d", i)
		if err := st.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
		account, err := st.LoadAccount(p.Account.Name)
		if err != nil || account == nil || !w.claimAccountSession(p.Session, p.Account.Name) {
			t.Fatalf("account admission failed: %v", err)
		}
		p.Account, p.Char = account, &account.Chars[0]
		w.indexPlayerCharacter(p)
	}
	joinQuestParty(member, owner)
	queue := newCriticalTestQueue(t, st, 2, 4)
	w.store, w.criticalWrites = st, newCriticalPersistenceOwner(queue)
	w.admitItemExperience(owner, 0, wisdomBoxRule(), 191)
	result := awaitCriticalResult(t, queue)
	if result.err != nil {
		t.Fatal(result.err)
	}
	w.applyCriticalCompletion(result)
	for _, p := range []*Player{owner, member} {
		account, err := st.LoadAccount(p.Account.Name)
		if err != nil || account == nil {
			t.Fatalf("account reload failed: %v", err)
		}
		ch := account.Chars[0]
		if ch.Exp != p.Char.Exp || ch.Inv[0].Index != 0 ||
			p == owner && (ch.Exp != mortalNextLevel[39]+5000 || ch.Gold != 2000) ||
			p == member && (ch.Exp != mortalNextLevel[350] || ch.Score.Level != 350 || ch.CP != 5 || ch.Gold != 0) {
			t.Fatalf("unexpected persisted outcome for player %d: EXP=%d level=%d CP=%d", p.ID, ch.Exp, ch.Score.Level, ch.CP)
		}
	}
}

func TestQuestNewsOnePointBoundary(t *testing.T) {
	w, owner, _ := questRewardTestPlayer(t, 39)
	w.gameplay.EXPRatePercent = 125
	w.store = &killAuditStore{session: owner.Session}
	group := []*Player{owner}
	for id := uint16(2); id <= 5; id++ {
		p := addZonePlayer(w, id, 2101, 2101, 500)
		p.Account.Name = fmt.Sprintf("news%d", id)
		claimPlayers(w)
		group = append(group, p)
	}
	joinQuestParty(group...)
	normal, edge, full, private := group[1], group[2], group[3], group[4]
	capExp := mortalNextLevel[350]
	edge.Char.Score.Level, edge.Char.Exp = 349, capExp-1
	full.Char.Score.Level, full.Char.Exp = 350, capExp
	w.playerInstance = map[uint16]string{private.ID: "newsroom"}
	w.itemInstances = map[string]*ItemInstance{"newsroom": {RuntimeID: "newsroom", MemberIDs: []uint16{private.ID}}}
	w.admitItemExperience(owner, 0, wisdomBoxRule(), 191)
	settleWrites(w)
	if normal.Char.Exp != 625 || edge.Char.Exp != capExp || edge.Char.Score.Level != 350 || full.Char.Exp != capExp || private.Char.Exp != 0 {
		t.Fatalf("ordinary=%d one-point=%d full=%d instance=%d", normal.Char.Exp, edge.Char.Exp, full.Char.Exp, private.Char.Exp)
	}
}
