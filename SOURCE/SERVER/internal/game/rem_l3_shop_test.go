package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestRemL3ShopCountersPreserveCapAndInvalidOvercap(t *testing.T) {
	p := &Player{}

	grantCounters(p, map[string]uint32{honorCounter: 1})
	if got := counterBalance(p, honorCounter); got != 1 {
		t.Fatalf("balance after +1 = %d, want 1", got)
	}

	grantCounters(p, map[string]uint32{honorCounter: model.MaxQuestCounter})
	if got := counterBalance(p, honorCounter); got != model.MaxQuestCounter {
		t.Fatalf("balance after saturating grant = %d, want %d", got, model.MaxQuestCounter)
	}

	grantCounters(p, map[string]uint32{honorCounter: 1})
	if got := counterBalance(p, honorCounter); got != model.MaxQuestCounter {
		t.Fatalf("balance at cap changed to %d, want %d", got, model.MaxQuestCounter)
	}

	if model.MaxQuestCounter >= 2 {
		if capRem, invalid := ghostShopHonorCapacity(model.MaxQuestCounter - 2); invalid || capRem != 2 {
			t.Fatalf("capacity below cap = (%d, %v), want (2, false)", capRem, invalid)
		}
	}
	if capRem, invalid := ghostShopHonorCapacity(model.MaxQuestCounter); invalid || capRem != 0 {
		t.Fatalf("capacity at cap = (%d, %v), want (0, false)", capRem, invalid)
	}

	var overcap uint32 = model.MaxQuestCounter
	if overcap <= ^uint32(0)-5 {
		overcap += 5
		p.SpecialCoins[honorCounter] = overcap
		grantCounters(p, map[string]uint32{honorCounter: 1})
		if got := counterBalance(p, honorCounter); got != overcap {
			t.Fatalf("overcap balance = %d, want preserved %d", got, overcap)
		}
		if capRem, invalid := ghostShopHonorCapacity(overcap); !invalid || capRem != 0 {
			t.Fatalf("capacity over cap = (%d, %v), want (0, true)", capRem, invalid)
		}
	}
}

func TestRemL3ShopHonorScheduleCutoffAndLogDedup(t *testing.T) {
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	next := base.Add(ghostShopHonorInterval)

	if got := ghostShopDueIntervals(next, next.Add(-time.Second)); got != 0 {
		t.Fatalf("due before next = %d, want 0", got)
	}
	if got := ghostShopDueIntervals(next, next); got != 1 {
		t.Fatalf("due at next = %d, want 1", got)
	}
	if got := ghostShopDueIntervals(next, next.Add(25*time.Minute)); got != 3 {
		t.Fatalf("due after 25m = %d, want 3", got)
	}
	if got := advanceGhostShopHonorSchedule(next, next.Add(25*time.Minute)); !got.Equal(next.Add(3 * ghostShopHonorInterval)) {
		t.Fatalf("advanced schedule = %v, want %v", got, next.Add(3*ghostShopHonorInterval))
	}

	shop := &GhostShop{ID: ghostShopIDBase + 1, OwnerID: 1}
	w := inlineWorld(&World{
		ghostShops:       map[uint16]*GhostShop{shop.ID: shop},
		ghostShopHonorAt: map[*GhostShop]time.Time{shop: next},
	})

	cutoff1 := w.freezeGhostShopClose(shop, base.Add(15*time.Minute), "test", nil).closingCutoff
	cutoff2 := w.freezeGhostShopClose(shop, base.Add(45*time.Minute), "test", nil).closingCutoff
	if !cutoff2.Equal(cutoff1) {
		t.Fatalf("frozen cutoff changed from %v to %v", cutoff1, cutoff2)
	}
	if !w.ghostShopClosing(shop) {
		t.Fatalf("expected shop to be marked closing")
	}

	if !w.markWorldInvalidGhostShopHonorLogged(shop) {
		t.Fatalf("first invalid overcap flag should log")
	}
	if w.markWorldInvalidGhostShopHonorLogged(shop) {
		t.Fatalf("second invalid overcap flag should be deduplicated")
	}
	w.clearWorldInvalidGhostShopHonorFlag(shop)
	if !w.markWorldInvalidGhostShopHonorLogged(shop) {
		t.Fatalf("invalid overcap flag should re-arm after clear")
	}

	w.unregisterGhostShop(shop)
	if w.ghostShopClosing(shop) {
		t.Fatalf("expected closing state to clear on unregister")
	}
	if _, exists := w.ghostShopHonorAt[shop]; exists {
		t.Fatalf("expected honor schedule entry to clear on unregister")
	}
}

func TestRemL3ShopCloseFencesPoisonedOwner(t *testing.T) {
	base := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	next := base.Add(ghostShopHonorInterval)
	shop := &GhostShop{ID: ghostShopIDBase + 2, OwnerID: 2}
	owner := &Player{
		ID:                  2,
		GhostShop:           shop,
		PersistencePoisoned: true,
	}
	w := inlineWorld(&World{
		ghostShops:       map[uint16]*GhostShop{shop.ID: shop},
		ghostShopHonorAt: map[*GhostShop]time.Time{shop: next},
	})

	called := false
	w.closeGhostShopWithCallback(owner, "closed by player", func() {
		called = true
	})

	if called {
		t.Fatalf("close callback must not run for poisoned owner")
	}
	if owner.GhostShop != shop {
		t.Fatalf("poisoned owner ghost shop was removed")
	}
	if w.ghostShops[shop.ID] != shop {
		t.Fatalf("poisoned owner shop was unregistered")
	}
	if got, ok := w.ghostShopHonorAt[shop]; !ok || !got.Equal(next) {
		t.Fatalf("poisoned owner honor schedule changed: got (%v, %v), want (%v, true)", got, ok, next)
	}
}

func TestRemL3ShopItemSoldFilterRequiresMatchingSubscription(t *testing.T) {
	w := inlineWorld(&World{})
	shop := &GhostShop{ID: ghostShopIDBase + 3, OwnerID: 3}

	unsubscribed := &Player{ID: 10, BrowsingGhostShopID: 0}
	if w.shouldReceiveGhostShopItemSold(unsubscribed, shop) {
		t.Fatalf("unrelated observer without subscription must not receive ItemSold")
	}

	otherShop := &Player{ID: 11, BrowsingGhostShopID: shop.ID + 1}
	if w.shouldReceiveGhostShopItemSold(otherShop, shop) {
		t.Fatalf("viewer subscribed to another shop must not receive ItemSold")
	}
}
