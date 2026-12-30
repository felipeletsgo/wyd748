package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestFinal3ClosureGhostShopCloseAdmissionFailRejectionRetryAndCallback(t *testing.T) {
	w, p, fallback := handlerTestWorld(t)
	p.Char.UID = "close-retry-owner"
	claimPlayers(w)
	w.playersByCharacterUID[p.Char.UID] = p
	w.claimAccountSession(p.Session, p.Account.Name)

	gate1, release1 := criticalGate(t)
	base := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate1}
	q := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{base}}, 1, 1)
	t.Cleanup(release1)
	w.criticalWrites = newCriticalPersistenceOwner(q)

	start := time.Unix(1_800_000_000, 0)
	clock := newFakeClock(start)
	w.clock = clock

	shop := &GhostShop{ID: ghostShopIDBase + p.ID, OwnerID: p.ID}
	p.GhostShop = shop
	w.registerGhostShop(shop)
	clock.Advance(ghostShopHonorInterval)

	// Fill the 1-slot queue with an unrelated write so close admission fails.
	if _, err := w.criticalWrites.submit(criticalWrite{accounts: []*model.Account{{Name: "blocker"}}},
		func(criticalPersistenceResult) error { return nil }); err != nil {
		t.Fatal(err)
	}
	awaitCriticalWrite(t, base.entered)

	closedCallbacks := 0
	w.closeGhostShopWithCallback(p, "closed by player", func() { closedCallbacks++ })
	if !w.ghostShopClosing(shop) || (inlineWorld(&World{})).ghostShopClosing(shop) {
		t.Fatal("closing state must be retained per World without global map sharing")
	}
	if p.GhostShop != shop || counterBalance(p, honorCounter) != 0 || closedCallbacks != 0 {
		t.Fatal("failed admission must keep shop open without granting honor or invoking callback")
	}

	// Drain blocker and advance past another interval: frozen cutoff must remain at 1 interval.
	release1()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	clock.Advance(ghostShopHonorInterval)

	// Next tick retries closing settlement; inject a certified rejection.
	gate2, release2 := criticalGate(t)
	t.Cleanup(release2)
	base.release = gate2
	base.failure = criticalCertifiedRejection(t)

	w.tickGhostShopHonor(clock.Now())
	write1 := awaitCriticalWrite(t, base.entered)
	if write1.character == nil || write1.character.state.SpecialCoins[honorCounter] != 1 {
		t.Fatalf("closing retry must use frozen cutoff (1 honor), got %+v", write1.character)
	}
	// A tick while the closing write is in flight must not double-admit.
	w.tickGhostShopHonor(clock.Now().Add(time.Second))
	if len(base.entered) != 0 {
		t.Fatal("in-flight closing settlement admitted a duplicate write")
	}

	release2()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if !w.ghostShopClosing(shop) || p.GhostShop != shop || counterBalance(p, honorCounter) != 0 || closedCallbacks != 0 {
		t.Fatal("certified rejection must keep closing state retryable without granting honor or closing")
	}

	// Clear rejection and retry on tick; commit must grant once, run callback once, and clear state.
	gate3, release3 := criticalGate(t)
	t.Cleanup(release3)
	base.release = gate3
	base.failure = nil

	w.tickGhostShopHonor(clock.Now().Add(2 * time.Second))
	write2 := awaitCriticalWrite(t, base.entered)
	if write2.character == nil || write2.character.state.SpecialCoins[honorCounter] != 1 {
		t.Fatalf("retry after rejection granted wrong honor: %+v", write2.character)
	}
	release3()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)

	if counterBalance(p, honorCounter) != 1 || closedCallbacks != 1 || p.GhostShop != nil ||
		w.ghostShops[shop.ID] != nil || len(w.ghostShopHonorAt) != 0 || len(w.ghostShopHonorState) != 0 ||
		fallback.saves != 0 {
		t.Fatalf("closing commit mismatch: honor=%d cb=%d shop=%v honorAt=%d state=%d saves=%d",
			counterBalance(p, honorCounter), closedCallbacks, p.GhostShop,
			len(w.ghostShopHonorAt), len(w.ghostShopHonorState), fallback.saves)
	}

	// Extra ticks after close must never grant again or re-invoke callback.
	clock.Advance(ghostShopHonorInterval)
	w.tickGhostShopHonor(clock.Now())
	if counterBalance(p, honorCounter) != 1 || closedCallbacks != 1 || len(base.entered) != 0 {
		t.Fatal("closed ghost shop granted honor or ran callback more than once")
	}
}

func TestFinal3ClosureGhostShopDisconnectSettlesHonorAndClearsTeardown(t *testing.T) {
	t.Run("critical_disconnect_settles_frozen_honor_once", func(t *testing.T) {
		w, p, fallback := handlerTestWorld(t)
		p.Char.UID = "disc-honor-owner"
		claimPlayers(w)
		w.playersByCharacterUID[p.Char.UID] = p
		w.claimAccountSession(p.Session, p.Account.Name)

		gate, release := criticalGate(t)
		base := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
		q := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{base}}, 1, 4)
		t.Cleanup(release)
		w.criticalWrites = newCriticalPersistenceOwner(q)

		start := time.Unix(1_800_000_000, 0)
		clock := newFakeClock(start)
		w.clock = clock

		shop := &GhostShop{ID: ghostShopIDBase + p.ID, OwnerID: p.ID}
		p.GhostShop = shop
		w.registerGhostShop(shop)
		clock.Advance(ghostShopHonorInterval)

		w.handle(command{s: p.Session})
		write := awaitCriticalWrite(t, base.entered)
		if write.character == nil || write.character.uid != p.Char.UID ||
			write.character.state.SpecialCoins[honorCounter] != 1 {
			t.Fatalf("disconnect write missing due ghost shop honor: %+v", write.character)
		}
		if counterBalance(p, honorCounter) != 0 || !w.ghostShopClosing(shop) {
			t.Fatal("disconnect must freeze closing state without pre-ack honor mutation")
		}

		// Advancing clock while final disconnect save is held must not accrue extra honor.
		clock.Advance(ghostShopHonorInterval)
		w.tickGhostShopHonor(clock.Now())
		if len(base.entered) != 0 {
			t.Fatal("tick admitted duplicate honor while disconnect save was held")
		}

		release()
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)

		if counterBalance(p, honorCounter) != 1 || p.GhostShop != nil || w.ghostShops[shop.ID] != nil ||
			len(w.ghostShopHonorAt) != 0 || len(w.ghostShopHonorState) != 0 ||
			w.players[p.Session] != nil || fallback.saves != 0 {
			t.Fatalf("disconnect teardown mismatch: honor=%d shop=%v ghostShops=%d honorAt=%d state=%d",
				counterBalance(p, honorCounter), p.GhostShop, len(w.ghostShops),
				len(w.ghostShopHonorAt), len(w.ghostShopHonorState))
		}
	})

	t.Run("poisoned_teardown_clears_closing_meta_without_grant", func(t *testing.T) {
		w, p, _ := handlerTestWorld(t)
		start := time.Unix(1_800_000_000, 0)
		w.clock = newFakeClock(start)

		shop := &GhostShop{ID: ghostShopIDBase + p.ID, OwnerID: p.ID}
		p.GhostShop = shop
		w.registerGhostShop(shop)

		called := false
		w.freezeGhostShopClose(shop, start.Add(ghostShopHonorInterval), "closed by player", func() {
			called = true
		})
		p.PersistencePoisoned = true

		w.finishDisconnectAfterInstances(p.Session, p)
		if called || counterBalance(p, honorCounter) != 0 || p.GhostShop != nil ||
			w.ghostShops[shop.ID] != nil || len(w.ghostShopHonorAt) != 0 || len(w.ghostShopHonorState) != 0 {
			t.Fatalf("poisoned teardown leaked shop/meta or ran callback: called=%v honor=%d state=%d",
				called, counterBalance(p, honorCounter), len(w.ghostShopHonorState))
		}
	})
}

func TestFinal3ClosureNonWaterClosedRoomRetrySpaceReservationAndExpiry(t *testing.T) {
	t.Run("blocked_cells_retry_until_space_opens", func(t *testing.T) {
		start := time.Unix(1_800_000_000, 0)
		clock := newFakeClock(start)
		w := inlineWorld(&World{
			clock:         clock,
			groundItems:   make(map[uint16]*GroundItem),
			itemInstances: map[string]*ItemInstance{"rt-nonwater": {}},
		})

		var cornerBlocker *GroundItem
		nextID := uint16(11000)
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				g := &GroundItem{
					ID:     nextID,
					Item:   model.Item{Index: 412, UID: "pub-blocker"},
					X:      uint16(300 + dx),
					Y:      uint16(300 + dy),
					Expire: start.Add(2 * time.Minute),
				}
				if dx == -1 && dy == -1 {
					cornerBlocker = g
				}
				w.registerGroundItem(g)
				nextID++
			}
		}

		wantProt := start.Add(40 * time.Second)
		wantExp := start.Add(90 * time.Second)
		drop := &GroundItem{
			ID:             11050,
			Item:           model.Item{Index: 412, UID: "nw-blocked-drop"},
			X:              300,
			Y:              300,
			InstanceID:     "rt-nonwater",
			OwnerUID:       "owner-nw",
			ProtectedUntil: wantProt,
			Expire:         wantExp,
		}
		w.registerGroundItem(drop)
		w.closeItemInstance("rt-nonwater")

		clock.Advance(5 * time.Second)
		w.tickGroundItems(clock.Now())
		if drop.InstanceID != "rt-nonwater" || len(w.pendingPublicGroundReleases) != 1 {
			t.Fatalf("drop released while public 3x3 still full: space=%q pending=%d",
				drop.InstanceID, len(w.pendingPublicGroundReleases))
		}

		w.unregisterGroundItem(cornerBlocker)
		clock.Advance(time.Second)
		w.tickGroundItems(clock.Now())

		if drop.InstanceID != "" || drop.X != 299 || drop.Y != 299 ||
			drop.OwnerUID != "owner-nw" || !drop.ProtectedUntil.Equal(wantProt) ||
			!drop.Expire.Equal(wantExp) || len(w.pendingPublicGroundReleases) != 0 {
			t.Fatalf("retried non-Water release mismatch: space=%q pos=(%d,%d) prot=%v exp=%v pending=%d",
				drop.InstanceID, drop.X, drop.Y, drop.ProtectedUntil, drop.Expire, len(w.pendingPublicGroundReleases))
		}
	})

	t.Run("held_pickup_rejection_retries_on_tick", func(t *testing.T) {
		w, p, g, _, backend, queue, release := criticalPickupFixture(t)
		start := time.Unix(1_800_000_000, 0)
		clock := newFakeClock(start)
		w.clock = clock
		w.unregisterGroundItem(g)
		g.InstanceID = "rt-held-pickup"
		g.Expire = start.Add(groundItemLifetime)
		w.registerGroundItem(g)
		w.itemInstances = map[string]*ItemInstance{
			"rt-held-pickup": {RuntimeID: "rt-held-pickup", MemberIDs: []uint16{p.ID}},
		}
		w.setPlayerInstanceIndex(p.ID, "rt-held-pickup")
		backend.failure = criticalCertifiedRejection(t)

		w.onGetItem(p.Session, criticalPickupRequest(g.ID, 7))
		awaitCriticalWrite(t, backend.entered)

		w.closeItemInstance("rt-held-pickup")
		if g.InstanceID != "rt-held-pickup" || w.pendingPublicGroundReleases[g.ID].item != g {
			t.Fatal("reserved non-Water drop must stay private and queued for retry on room close")
		}

		release()
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)
		if g.criticalPickup != 0 || g.InstanceID != "rt-held-pickup" {
			t.Fatal("certified rejection must clear pickup reservation without mutating space yet")
		}

		w.tickGroundItems(clock.Now())
		if g.InstanceID != "" || w.groundItems[g.ID] != g || len(w.pendingPublicGroundReleases) != 0 {
			t.Fatalf("tick did not release non-Water drop after hold cleared: space=%q pending=%d",
				g.InstanceID, len(w.pendingPublicGroundReleases))
		}
	})

	t.Run("blocked_drop_expires_at_deadline_without_leak", func(t *testing.T) {
		start := time.Unix(1_800_000_000, 0)
		clock := newFakeClock(start)
		w := inlineWorld(&World{
			clock:         clock,
			groundItems:   make(map[uint16]*GroundItem),
			itemInstances: map[string]*ItemInstance{"rt-exp": {}},
		})
		nextID := uint16(11100)
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				w.registerGroundItem(&GroundItem{
					ID:     nextID,
					Item:   model.Item{Index: 412, UID: "exp-blocker"},
					X:      uint16(320 + dx),
					Y:      uint16(320 + dy),
					Expire: start.Add(5 * time.Minute),
				})
				nextID++
			}
		}
		drop := &GroundItem{
			ID:         11150,
			Item:       model.Item{Index: 412, UID: "nw-expire-drop"},
			X:          320,
			Y:          320,
			InstanceID: "rt-exp",
			Expire:     start.Add(60 * time.Second),
		}
		w.registerGroundItem(drop)
		w.closeItemInstance("rt-exp")

		clock.Advance(60 * time.Second)
		w.tickGroundItems(clock.Now())
		if w.groundItems[drop.ID] != nil || len(w.pendingPublicGroundReleases) != 0 {
			t.Fatalf("blocked non-Water drop did not expire cleanly: present=%v pending=%d",
				w.groundItems[drop.ID] != nil, len(w.pendingPublicGroundReleases))
		}
	})
}

func TestFinal3ClosureDeferredPickupRejectedAtExactExpiryAndTimelyCommits(t *testing.T) {
	t.Run("deferred_replay_rejected_at_exact_expiry", func(t *testing.T) {
		w, p, g, fallback, backend, queue, release := criticalPickupFixture(t)
		start := time.Unix(1_800_000_000, 0)
		clock := newFakeClock(start)
		w.clock = clock
		w.unregisterGroundItem(g)
		g.Expire = start.Add(groundItemLifetime)
		w.registerGroundItem(g)

		if _, err := w.submitCriticalWrite(
			criticalWrite{accounts: []*model.Account{accountStateSnapshot(p.Account)}},
			[]*Player{p},
			func(criticalPersistenceResult) error { return nil },
		); err != nil {
			t.Fatal(err)
		}
		awaitCriticalWrite(t, backend.entered)

		// Enqueue pickup before expiry while player is reserved so it is deferred.
		clock.Advance(groundItemLifetime - time.Second)
		w.handle(command{s: p.Session, pkt: criticalPickupRequest(g.ID, 7)})
		if len(w.criticalDeferred[p.Session]) != 1 {
			t.Fatalf("expected 1 deferred pickup command, got %d", len(w.criticalDeferred[p.Session]))
		}

		// Advance to exact expiry before any expiry sweep runs, then release blocker.
		clock.Advance(time.Second)
		release()
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)

		if len(w.criticalDeferred[p.Session]) != 0 || len(queue.pending) != 0 ||
			len(backend.entered) != 0 || g.criticalPickup != 0 ||
			p.Char.Inv[7].Index != 0 || p.Session.QueuedPacketsForTest() != 0 || fallback.saves != 0 {
			t.Fatalf("deferred pickup admitted at exact expiry: inv=%d pending=%d queuedPkts=%d",
				p.Char.Inv[7].Index, len(queue.pending), p.Session.QueuedPacketsForTest())
		}
	})

	t.Run("timely_admission_commits_after_expiry", func(t *testing.T) {
		w, p, g, _, backend, queue, release := criticalPickupFixture(t)
		start := time.Unix(1_800_000_000, 0)
		clock := newFakeClock(start)
		w.clock = clock
		w.unregisterGroundItem(g)
		g.Expire = start.Add(groundItemLifetime)
		w.registerGroundItem(g)

		clock.Advance(groundItemLifetime - time.Second)
		w.handle(command{s: p.Session, pkt: criticalPickupRequest(g.ID, 7)})
		awaitCriticalWrite(t, backend.entered)

		clock.Advance(10 * time.Second)
		w.expireGroundItems(clock.Now())
		if w.groundItems[g.ID] != g || g.criticalPickup == 0 {
			t.Fatal("expiry sweep removed an already-admitted timely pickup")
		}

		release()
		awaitReadyCriticalResults(t, queue, 1)
		w.processCriticalCompletions(1)
		if p.Char.Inv[7] != g.Item || w.groundItems[g.ID] != nil || g.criticalPickup != 0 {
			t.Fatal("timely pickup did not commit after expiry passed during settlement")
		}
	})
}

func TestFinal3ClosureProtectedPickupOwnerSwitchesPartyAndMissingOwner(t *testing.T) {
	w, owner, _ := handlerTestWorld(t)
	start := time.Unix(1_800_000_000, 0)
	clock := newFakeClock(start)
	w.clock = clock
	w.items[412] = model.ItemDef{Index: 412}

	owner.Char.UID = "owner-switch-uid"
	owner.Account.Chars = []model.Char{*owner.Char}
	claimPlayers(w)
	owner.CharSlot = 0
	owner.Char = &owner.Account.Chars[0]
	setPlayerCurHP(owner.Char, 100)
	w.indexPlayerCharacter(owner)

	memberA, _ := networkedTestPlayer(2, "FormerMate", owner.X, owner.Y)
	memberA.Char.UID = "former-mate-uid"
	setPlayerCurHP(memberA.Char, 100)
	w.players[memberA.Session], w.playersByID[memberA.ID] = memberA, memberA
	claimPlayers(w)
	w.indexPlayerCharacter(memberA)
	w.updatePlayerSpatial(memberA)

	memberB, _ := networkedTestPlayer(3, "NewMate", owner.X, owner.Y)
	memberB.Char.UID = "new-mate-uid"
	setPlayerCurHP(memberB.Char, 100)
	w.players[memberB.Session], w.playersByID[memberB.ID] = memberB, memberB
	claimPlayers(w)
	w.indexPlayerCharacter(memberB)
	w.updatePlayerSpatial(memberB)

	partyA := &Party{Members: []*Player{owner, memberA}}
	owner.Party, memberA.Party = partyA, partyA

	const dropUID = "44444444444444448444444444444444"
	drop := w.createGroundDropCell(owner.X, owner.Y, model.Item{Index: 412, UID: dropUID}, true, "", ownerOf(owner))
	if drop == nil {
		t.Fatal("failed to create protected drop")
	}

	if !w.groundPickupAllowed(memberA, drop, clock.Now()) || w.groundPickupAllowed(memberB, drop, clock.Now()) {
		t.Fatal("initial party protection did not match owner's starting party")
	}

	// Owner leaves Party A and joins Party B.
	w.removePartyPlayer(owner)
	partyB := &Party{Members: []*Player{memberB}}
	memberB.Party = partyB
	w.addPartyPlayer(partyB, owner)

	if w.groundPickupAllowed(memberA, drop, clock.Now()) {
		t.Fatal("former party member retained access after owner switched parties")
	}
	w.onGetItem(memberA.Session, criticalPickupRequest(drop.ID, 0))
	settleWrites(w)
	if w.groundItems[drop.ID] != drop || memberA.Char.Inv[0].Index != 0 {
		t.Fatal("former party member picked up protected drop or mutated claim")
	}
	if !w.groundPickupAllowed(memberB, drop, clock.Now()) || !w.groundPickupAllowed(owner, drop, clock.Now()) {
		t.Fatal("owner or current party member was refused protected drop")
	}

	// Missing owner must fail closed for all other players while protected.
	owner.InWorld = false
	w.unindexPlayerCharacter(owner)
	if w.groundPickupAllowed(memberB, drop, clock.Now()) {
		t.Fatal("other player allowed while protected owner is absent")
	}
	w.onGetItem(memberB.Session, criticalPickupRequest(drop.ID, 0))
	settleWrites(w)
	if w.groundItems[drop.ID] != drop || memberB.Char.Inv[0].Index != 0 {
		t.Fatal("pickup succeeded while protected owner was absent")
	}

	// At exact protection boundary, the item becomes public.
	clock.Advance(groundItemProtection)
	if !w.groundPickupAllowed(memberA, drop, clock.Now()) {
		t.Fatal("drop did not become public at exact protection boundary")
	}
	w.onGetItem(memberA.Session, criticalPickupRequest(drop.ID, 0))
	settleWrites(w)
	if w.groundItems[drop.ID] != nil || memberA.Char.Inv[0].UID != dropUID {
		t.Fatal("public pickup failed after protection window ended")
	}
}
