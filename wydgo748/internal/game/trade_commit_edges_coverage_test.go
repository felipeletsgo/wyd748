package game

import (
	"errors"
	"reflect"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func confirmedTradeForPlayers(a, b *Player) {
	a.Trade = &TradeState{OpponentID: b.ID, Checked: true, CarryPos: emptyTradePositions()}
	b.Trade = &TradeState{OpponentID: a.ID, Checked: true, CarryPos: emptyTradePositions()}
}

func offerTradeItem(sender *Player, item model.Item, slot int) {
	sender.Char.Inv[slot] = item
	positions := emptyTradePositions()
	positions[0] = int8(slot)
	sender.Trade.CarryPos = positions
	sender.Trade.Items[0] = item
}

func TestCommitTradeRejectsUnconfirmedAndUnownedCapsules(t *testing.T) {
	t.Run("unconfirmed trade", func(t *testing.T) {
		a, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
		b, _ := networkedTestPlayer(2, "Buyer", 2101, 2100)
		w, _ := economyWorld(a, b)
		confirmedTradeForPlayers(a, b)
		a.Trade.Checked = false
		w.commitTrade(a, b)
		if a.Trade == nil || b.Trade == nil {
			t.Fatal("unconfirmed trade was closed or committed")
		}
	})

	t.Run("unowned seal", func(t *testing.T) {
		a, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
		b, _ := networkedTestPlayer(2, "Buyer", 2101, 2100)
		w, _ := economyWorld(a, b)
		w.items[model.CelestialSealItem] = model.ItemDef{Index: model.CelestialSealItem}
		seal := tradeCapsuleFixture(t, a, 7, 0)
		a.Account.CelestialCapsules = nil
		confirmedCapsuleTrade(a, b, seal, 0)
		w.commitTrade(a, b)
		if a.Char.Inv[0] != seal || b.Char.Inv[0].UID != "" || a.Trade != nil || b.Trade != nil {
			t.Fatal("unowned seal changed inventory or kept the trade open")
		}
	})

	t.Run("unowned buyer seal", func(t *testing.T) {
		a, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
		b, _ := networkedTestPlayer(2, "Buyer", 2101, 2100)
		w, _ := economyWorld(a, b)
		w.items[model.CelestialSealItem] = model.ItemDef{Index: model.CelestialSealItem}
		seal := tradeCapsuleFixture(t, b, 8, 0)
		b.Account.CelestialCapsules = nil
		confirmedTradeForPlayers(a, b)
		offerTradeItem(b, seal, 0)
		w.commitTrade(a, b)
		if b.Char.Inv[0] != seal || a.Char.Inv[0].UID != "" || a.Trade != nil || b.Trade != nil {
			t.Fatal("unowned buyer seal changed inventory or kept the trade open")
		}
	})
}

func TestTradeAdmissionRejectsBusyOpponentAndInvalidCapsuleOffer(t *testing.T) {
	t.Run("opponent already trading", func(t *testing.T) {
		inviter, opponent := makeTradePlayers(t)
		w, _ := economyWorld(inviter, opponent)
		opponent.Trade = &TradeState{OpponentID: 3, CarryPos: emptyTradePositions()}
		w.onTrade(inviter.Session, tradePacket(opponent.ID, inviter.Char))
		if inviter.Trade != nil || opponent.Trade == nil {
			t.Fatal("busy opponent accepted another invitation")
		}
	})

	tests := []struct {
		name string
		set  func(*testing.T, *World, *Player)
	}{
		{name: "seal missing identity", set: func(_ *testing.T, _ *World, p *Player) {
			p.Char.Inv[0] = model.NewCelestialSeal("", 3)
		}},
		{name: "same seal offered twice", set: func(t *testing.T, _ *World, p *Player) {
			seal := tradeCapsuleFixture(t, p, 4, 0)
			p.Char.Inv[1] = seal
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			a, b := makeTradePlayers(t)
			w, _ := economyWorld(a, b)
			w.items[model.CelestialSealItem] = model.ItemDef{Index: model.CelestialSealItem}
			confirmedTradeForPlayers(a, b)
			test.set(t, w, a)
			packet := tradePacket(b.ID, a.Char, 0)
			if test.name == "same seal offered twice" {
				packet = tradePacket(b.ID, a.Char, 0, 1)
			}
			w.onTrade(a.Session, packet)
			if a.Trade != nil || b.Trade != nil {
				t.Fatal("invalid capsule offer kept the trade open")
			}
		})
	}
}

func makeTradePlayers(t *testing.T) (*Player, *Player) {
	t.Helper()
	a, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
	b, _ := networkedTestPlayer(2, "Buyer", 2101, 2100)
	return a, b
}

func TestCommitTradeRollsBackBothCapsuleDirections(t *testing.T) {
	t.Run("sender destination already has source character", func(t *testing.T) {
		a, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
		b, _ := networkedTestPlayer(2, "Buyer", 2101, 2100)
		w, _ := economyWorld(a, b)
		w.items[model.CelestialSealItem] = model.ItemDef{Index: model.CelestialSealItem}
		seal := tradeCapsuleFixture(t, a, 7, 0)
		sourceUID := a.Account.CelestialCapsules[0].SourceUID
		b.Account.Chars = append(b.Account.Chars, model.Char{UID: sourceUID})
		confirmedCapsuleTrade(a, b, seal, 0)
		beforeCapsules := append([]model.CelestialCapsule(nil), a.Account.CelestialCapsules...)
		w.commitTrade(a, b)
		if a.Char.Inv[0] != seal || b.Char.Inv[0].UID != "" || len(a.Account.CelestialCapsules) != 1 ||
			!reflect.DeepEqual(a.Account.CelestialCapsules, beforeCapsules) || len(b.Account.CelestialCapsules) != 0 {
			t.Fatal("first capsule transfer failure did not restore both accounts")
		}
	})

	t.Run("destination already owns capsule identity", func(t *testing.T) {
		a, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
		b, _ := networkedTestPlayer(2, "Buyer", 2101, 2100)
		w, _ := economyWorld(a, b)
		w.items[model.CelestialSealItem] = model.ItemDef{Index: model.CelestialSealItem}
		seal := tradeCapsuleFixture(t, a, 7, 0)
		b.Account.CelestialCapsules = append(b.Account.CelestialCapsules, a.Account.CelestialCapsules[0])
		confirmedCapsuleTrade(a, b, seal, 0)
		beforeSeller := append([]model.CelestialCapsule(nil), a.Account.CelestialCapsules...)
		beforeBuyer := append([]model.CelestialCapsule(nil), b.Account.CelestialCapsules...)
		w.commitTrade(a, b)
		if !reflect.DeepEqual(a.Account.CelestialCapsules, beforeSeller) ||
			!reflect.DeepEqual(b.Account.CelestialCapsules, beforeBuyer) || a.Char.Inv[0] != seal || b.Char.Inv[0].UID != "" {
			t.Fatal("recipient identity conflict left a partial transfer")
		}
	})

	t.Run("second direction fails after first transfer", func(t *testing.T) {
		a, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
		b, _ := networkedTestPlayer(2, "Buyer", 2101, 2100)
		w, _ := economyWorld(a, b)
		w.items[model.CelestialSealItem] = model.ItemDef{Index: model.CelestialSealItem}
		sealA := tradeCapsuleFixture(t, a, 7, 0)
		sealB := tradeCapsuleFixture(t, b, 9, 0)
		sourceUIDB := b.Account.CelestialCapsules[0].SourceUID
		a.Account.Chars = append(a.Account.Chars, model.Char{UID: sourceUIDB})
		confirmedTradeForPlayers(a, b)
		offerTradeItem(a, sealA, 0)
		offerTradeItem(b, sealB, 0)
		beforeACapsules := append([]model.CelestialCapsule(nil), a.Account.CelestialCapsules...)
		beforeBCapsules := append([]model.CelestialCapsule(nil), b.Account.CelestialCapsules...)
		w.commitTrade(a, b)
		if a.Char.Inv[0] != sealA || b.Char.Inv[0] != sealB ||
			!reflect.DeepEqual(a.Account.CelestialCapsules, beforeACapsules) ||
			!reflect.DeepEqual(b.Account.CelestialCapsules, beforeBCapsules) {
			t.Fatal("second capsule transfer failure left a partial bilateral trade")
		}
	})

	t.Run("duplicate received identity", func(t *testing.T) {
		a, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
		b, _ := networkedTestPlayer(2, "Buyer", 2101, 2100)
		w, _ := economyWorld(a, b)
		w.items[model.CelestialSealItem] = model.ItemDef{Index: model.CelestialSealItem}
		seal := tradeCapsuleFixture(t, a, 7, 0)
		b.Char.Inv[5] = seal
		confirmedCapsuleTrade(a, b, seal, 0)
		w.commitTrade(a, b)
		if a.Char.Inv[0] != seal || b.Char.Inv[5] != seal || len(a.Account.CelestialCapsules) != 1 || len(b.Account.CelestialCapsules) != 0 {
			t.Fatal("duplicate received seal was not rejected atomically")
		}
	})
}

func TestTransferTradeCapsulesRejectsUnavailableAndMissingReceivedSeal(t *testing.T) {
	a, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
	b, _ := networkedTestPlayer(2, "Buyer", 2101, 2100)
	w, _ := economyWorld(a, b)
	seal := tradeCapsuleFixture(t, a, 7, 0)
	var offered [maxTradeItems]model.Item
	offered[0] = seal
	if err := w.transferTradeCapsules(nil, b, offered); err == nil {
		t.Fatal("nil sender accepted")
	}
	a.Account.CelestialCapsules = nil
	if err := w.transferTradeCapsules(a, b, offered); err == nil {
		t.Fatal("seal without authoritative capsule accepted")
	}
	secondSeal := tradeCapsuleFixture(t, a, 8, 0)
	offered[0] = secondSeal
	if err := w.transferTradeCapsules(a, b, offered); err == nil {
		t.Fatal("capsule without a received seal accepted")
	}
}

type accountOnlyTradeStore struct {
	store.Store
	err error
}

func (s accountOnlyTradeStore) SaveAccount(*model.Account) error { return s.err }

func TestSaveTradeAccountsRequiresAtomicBatchForMultipleAccounts(t *testing.T) {
	storeErr := errors.New("save failed")
	w := &World{store: accountOnlyTradeStore{err: storeErr}}
	a, b := &model.Account{Name: "seller"}, &model.Account{Name: "buyer"}
	if err := w.saveTradeAccounts(a, b); err == nil {
		t.Fatal("multi-account save without an atomic store was accepted")
	}
	if err := w.saveTradeAccounts(a); !errors.Is(err, storeErr) {
		t.Fatalf("single-account failure=%v, want %v", err, storeErr)
	}
}
