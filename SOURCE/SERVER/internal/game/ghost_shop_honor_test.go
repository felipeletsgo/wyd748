package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestGhostShopReopenStartsItsOwnHonorInterval(t *testing.T) {
	for _, replacementOwner := range []bool{false, true} {
		name := "same owner"
		if replacementOwner {
			name = "reused player ID"
		}
		t.Run(name, func(t *testing.T) {
			w, owner, _ := handlerTestWorld(t)
			start := time.Unix(1_800_000_000, 0)
			clock := newFakeClock(start)
			w.clock = clock
			item := model.Item{Index: 4011}
			w.items[item.Index] = model.ItemDef{Index: item.Index}
			owner.Account.Cargo[7] = item
			w.onAutoTrade(owner.Session, autoTradePacket(owner.ID, owner.Account, "First Shop", 7))
			settleWrites(w)
			old := owner.GhostShop
			if old == nil {
				t.Fatal("initial listing did not open")
			}
			w.tickGhostShopHonor(clock.Now())
			clock.Advance(ghostShopHonorInterval - time.Second)
			w.onShopControl(owner.Session, shopControl(shopStop, old.ID, old.serial))
			if owner.GhostShop != nil {
				t.Fatal("listing did not close")
			}
			if replacementOwner {
				delete(w.players, owner.Session)
				owner, _ = networkedTestPlayer(owner.ID, "NextOwner", owner.X, owner.Y)
				w.players[owner.Session], w.playersByID[owner.ID] = owner, owner
				claimPlayers(w)
				w.updatePlayerSpatial(owner)
				owner.Account.Cargo[7] = item
			}
			w.onAutoTrade(owner.Session, autoTradePacket(owner.ID, owner.Account, "Next Shop", 7))
			if shop := owner.GhostShop; shop == nil || shop == old || shop.ID != old.ID {
				t.Fatal("second listing did not reuse the virtual ID")
			}
			w.unregisterGhostShop(old)
			settleWrites(w) // A stale unregister must preserve the new listing.
			clock.Advance(time.Second)
			w.tickGhostShopHonor(clock.Now())
			if got := counterBalance(owner, honorCounter); got != 0 {
				t.Fatalf("replacement earned honor at the old deadline: %d", got)
			}
			clock.Advance(ghostShopHonorInterval - 2*time.Second)
			w.tickGhostShopHonor(clock.Now())
			if got := counterBalance(owner, honorCounter); got != 0 {
				t.Fatalf("replacement earned honor before its own deadline: %d", got)
			}
			clock.Advance(time.Second)
			w.tickGhostShopHonor(clock.Now())
			settleWrites(w)
			if got := counterBalance(owner, honorCounter); got != 1 {
				t.Fatalf("honor at the replacement deadline = %d, want 1", got)
			}
		})
	}
}

// An active ghost shop earns its owner one honor every ten minutes.
func TestGhostShopEarnsHonorEveryTenMinutes(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	start := time.Unix(1_800_000_000, 0)
	w.clock = newFakeClock(start)
	shop := &GhostShop{ID: ghostShopIDBase + p.ID, OwnerID: p.ID}
	p.GhostShop = shop
	w.registerGhostShop(shop)

	w.tickGhostShopHonor(start)
	w.tickGhostShopHonor(start.Add(9 * time.Minute))
	if got := counterBalance(p, honorCounter); got != 0 {
		t.Fatalf("honor before ten minutes = %d", got)
	}
	w.tickGhostShopHonor(start.Add(10 * time.Minute))
	settleWrites(w)
	w.tickGhostShopHonor(start.Add(20 * time.Minute))
	settleWrites(w)
	if got := counterBalance(p, honorCounter); got != 2 {
		t.Fatalf("honor after twenty minutes = %d, want 2", got)
	}
	if st.saves != 2 {
		t.Fatalf("honor grants persisted %d times, want 2", st.saves)
	}

	packetsBefore := p.Session.QueuedPacketsForTest()
	st.err = errors.New("disk unavailable")
	w.tickGhostShopHonor(start.Add(30 * time.Minute))
	settleWrites(w)
	if got := counterBalance(p, honorCounter); got != 2 || p.Session.QueuedPacketsForTest() != packetsBefore {
		t.Fatalf("failed honor persistence changed live state: honor=%d packets=%d/%d",
			got, p.Session.QueuedPacketsForTest(), packetsBefore)
	}
	st.err = nil
	w.tickGhostShopHonor(start.Add(31 * time.Minute))
	settleWrites(w)
	if got := counterBalance(p, honorCounter); got != 3 {
		t.Fatalf("honor was not retried after persistence failure: %d", got)
	}

	w.closeGhostShop(p, "test closure")
	w.tickGhostShopHonor(start.Add(50 * time.Minute))
	if got := counterBalance(p, honorCounter); got != 3 {
		t.Fatalf("closed shop earned honor: %d", got)
	}
}

func TestGhostShopHonorCriticalCommitAndRetry(t *testing.T) {
	for _, rejected := range []bool{false, true} {
		t.Run(map[bool]string{false: "commit", true: "rejection_then_retry"}[rejected], func(t *testing.T) {
			w, p, fallback := handlerTestWorld(t)
			p.Char.UID = "honor-owner"
			claimPlayers(w)
			w.playersByCharacterUID[p.Char.UID] = p
			w.claimAccountSession(p.Session, p.Account.Name)
			gate, release := criticalGate(t)
			base := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
			if rejected {
				base.failure = criticalCertifiedRejection(t)
			}
			q := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{base}}, 1, 4)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			start := time.Unix(1_800_000_000, 0)
			w.clock = newFakeClock(start)
			shop := &GhostShop{ID: ghostShopIDBase + p.ID, OwnerID: p.ID}
			p.GhostShop = shop
			w.registerGhostShop(shop)
			due := start.Add(ghostShopHonorInterval)
			w.tickGhostShopHonor(start)
			packets := p.Session.QueuedPacketsForTest()
			w.tickGhostShopHonor(due)
			write := awaitCriticalWrite(t, base.entered)
			if write.character == nil || write.character.uid != p.Char.UID || write.character.state.SpecialCoins[honorCounter] != 1 {
				t.Fatal("honor was not included in the atomic character sidecar")
			}
			w.tickGhostShopHonor(due.Add(time.Second))
			w.onShopControl(p.Session, shopControl(shopStop, shop.ID, shop.serial))
			if p.GhostShop != shop || counterBalance(p, honorCounter) != 0 || p.Session.QueuedPacketsForTest() != packets || !w.ghostShopHonorAt[shop].Equal(due) || len(base.entered) != 0 {
				t.Fatal("held honor write changed live state or admitted a duplicate")
			}
			release()
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)
			if rejected {
				if counterBalance(p, honorCounter) != 0 || !w.ghostShopHonorAt[shop].Equal(due) || p.Session.QueuedPacketsForTest() != packets {
					t.Fatal("rejected honor write published a grant or advanced its deadline")
				}
				base.failure = nil
				w.tickGhostShopHonor(due.Add(2 * time.Second))
				awaitCriticalWrite(t, base.entered)
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
			}
			if counterBalance(p, honorCounter) != 1 || !w.ghostShopHonorAt[shop].Equal(due.Add(ghostShopHonorInterval)) || p.Session.QueuedPacketsForTest() != packets+1 || fallback.saves != 0 {
				t.Fatal("committed honor did not publish exactly once through the coordinator")
			}
			w.tickGhostShopHonor(due.Add(3 * time.Second))
			if len(base.entered) != 0 || counterBalance(p, honorCounter) != 1 {
				t.Fatal("committed interval was awarded again")
			}
		})
	}
}

// A logout at the end of an honor interval used to leave the shop on the map
// without an owner.
func TestCharacterLogoutClosesShopWithDueHonor(t *testing.T) {
	for _, late := range []time.Duration{-time.Second, 0, time.Second} {
		t.Run(late.String(), func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			p.Char.UID = "honor-owner"
			claimPlayers(w)
			w.playersByCharacterUID[p.Char.UID] = p
			w.claimAccountSession(p.Session, p.Account.Name)
			base := &criticalTestStore{entered: make(chan criticalWrite, 4)}
			q := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{base}}, 1, 4)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			start := time.Unix(1_800_000_000, 0)
			clock := newFakeClock(start)
			w.clock = clock
			shop := &GhostShop{ID: ghostShopIDBase + p.ID, OwnerID: p.ID}
			p.GhostShop = shop
			w.registerGhostShop(shop)
			w.tickGhostShopHonor(start)
			clock.Advance(ghostShopHonorInterval + late)

			w.onCharacterLogout(p.Session, make([]byte, 12))
			var saved uint32
			for p.InWorld {
				write := awaitCriticalWrite(t, base.entered)
				saved = write.character.state.SpecialCoins[honorCounter]
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
			}
			want := uint32(0)
			if late >= 0 {
				want = 1
			}
			if saved != want || p.GhostShop != nil || len(w.ghostShops) != 0 || len(w.ghostShopHonorAt) != 0 || p.Char != nil {
				t.Fatalf("honor=%d want=%d shops=%d scheduled=%d", saved, want, len(w.ghostShops), len(w.ghostShopHonorAt))
			}
		})
	}
}

// The dispatcher lets input pass during a background autosave, so the logout
// must wait behind that save and not disappear.
func TestCharacterLogoutClosesShopDuringAutosave(t *testing.T) {
	for _, due := range []bool{false, true} {
		t.Run(fmt.Sprintf("due=%v", due), func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			p.Char.UID = "honor-owner"
			claimPlayers(w)
			w.playersByCharacterUID[p.Char.UID] = p
			w.claimAccountSession(p.Session, p.Account.Name)
			base := &criticalTestStore{entered: make(chan criticalWrite, 4)}
			q := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{base}}, 1, 4)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			start := time.Unix(1_800_000_000, 0)
			clock := newFakeClock(start)
			w.clock = clock
			shop := &GhostShop{ID: ghostShopIDBase + p.ID, OwnerID: p.ID}
			p.GhostShop = shop
			w.registerGhostShop(shop)
			w.tickGhostShopHonor(start)
			if due {
				clock.Advance(ghostShopHonorInterval)
			}
			w.autoSaveBucket = accountAutoSaveBucket(p.Account.Name)
			w.autoSaveAccounts(clock.Now())
			if !w.criticalPlayerWriteReserved(p) || w.criticalPlayerReserved(p) {
				t.Fatal("the autosave must hold the write but not the input")
			}

			logout := wire.Build(wire.OpCharacterLogout, p.ID, 12)
			binary.LittleEndian.PutUint16(logout, 12)
			w.handle(command{s: p.Session, pkt: logout})
			for i := 0; p.InWorld && i < 4 && len(q.pending) != 0; i++ {
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
			}
			if p.InWorld || p.GhostShop != nil || len(w.ghostShops) != 0 {
				t.Fatalf("logout was lost: world=%v shops=%d", p.InWorld, len(w.ghostShops))
			}
		})
	}
}

func TestLogoutReplacesTheNoticeOfAClosingShop(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	start := time.Unix(1_800_000_000, 0)
	w.clock = newFakeClock(start)
	shop := &GhostShop{ID: ghostShopIDBase + p.ID, OwnerID: p.ID}
	p.GhostShop = shop
	w.registerGhostShop(shop)
	w.tickGhostShopHonor(start)
	// The state after the database refused the first close.
	w.freezeGhostShopClose(shop, start, "closed by player", func() { t.Fatal("the earlier notice replaced the logout") })
	left := false
	w.closeGhostShopWithCallback(p, "return to character selection", func() { left = true })
	if !left || p.GhostShop != nil {
		t.Fatalf("logout ran=%v", left)
	}
}

func TestLeavingTheWorldAlwaysRemovesTheShop(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	start := time.Unix(1_800_000_000, 0)
	w.clock = newFakeClock(start)
	shop := &GhostShop{ID: ghostShopIDBase + p.ID, OwnerID: p.ID}
	p.GhostShop = shop
	w.registerGhostShop(shop)
	w.tickGhostShopHonor(start)
	w.clock.(*fakeClock).Advance(ghostShopHonorInterval + time.Second)
	w.returnToCharacterSelectionAfterCommittedChange(p, "Arch creation")
	if len(w.ghostShops) != 0 || len(w.ghostShopHonorAt) != 0 || p.GhostShop != nil {
		t.Fatal("a shop without an owner stayed in the world")
	}
}
