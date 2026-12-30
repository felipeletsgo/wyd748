package game

import (
	"errors"
	"testing"
	"time"

	"wydgo/internal/store"
)

func l8ParkedAutosave(t *testing.T, w *World, p *Player) uint64 {
	t.Helper()
	if err := w.queueAccountAutoSave(p, w.now()); err != nil {
		t.Fatal(err)
	}
	return w.criticalWrites.queue.accounts[accountSessionKey(p.Account.Name)]
}

func l8RejectParent(t *testing.T, w *World, backend *criticalTestStore, q *criticalPersistence, release func(), parent uint64) {
	t.Helper()
	if q.parked != 1 || len(q.pending) != 2 {
		t.Fatalf("successor not parked %d/%d", q.parked, len(q.pending))
	}
	release()
	result := awaitCriticalResult(t, q)
	if result.id != parent || result.err == nil {
		t.Fatal("missing predecessor failure")
	}
	w.applyCriticalCompletion(result)
	settleWrites(w)
	child := awaitCriticalResult(t, q)
	if !store.IsUnsentWrite(child.err) {
		t.Fatalf("unexpected delivery %v", child.err)
	}
	w.applyCriticalCompletion(child)
	settleWrites(w)
	if w.shuttingDown || len(backend.entered) != 0 || len(q.pending) != 1 || q.pending[parent] == nil || q.pending[child.id] != nil || q.parked != 0 || q.quarantined != 1 {
		t.Fatalf("incorrect cancellation pending=%d quarantined=%d", len(q.pending), q.quarantined)
	}
}

func TestL8UnsentGroundExpiry(t *testing.T) {
	w, p, drop, _, backend, q, release := criticalPickupFixture(t)
	backend.failure = errors.New("snapshot status unavailable")
	parent := l8ParkedAutosave(t, w, p)
	awaitCriticalWrite(t, backend.entered)
	before := p.Char.Inv
	w.handle(command{s: p.Session, pkt: criticalPickupRequest(drop.ID, 7)})
	now := drop.Expire.Add(time.Minute)
	w.expireGroundItems(now)
	if !drop.criticalReserved() || w.groundItems[drop.ID] != drop {
		t.Fatal("expired pending pickup")
	}
	l8RejectParent(t, w, backend, q, release, parent)
	if drop.criticalReserved() || before != p.Char.Inv || w.groundItems[drop.ID] != drop || !w.criticalAccountReserved(p.Account.Name) {
		t.Fatal("wrong pickup cancellation")
	}
	w.expireGroundItems(now)
	if w.groundItems[drop.ID] != nil || !w.releaseVerifiedQuarantine(parent, "aborted") || w.criticalAccountReserved(p.Account.Name) {
		t.Fatal("expiry or recovery blocked")
	}
}

func TestL8UnsentGuildScope(t *testing.T) {
	w, p, _, _, backend, q, release := criticalTreasuryFixture(t, 712)
	backend.failure = errors.New("snapshot status unavailable")
	parent := l8ParkedAutosave(t, w, p)
	awaitCriticalWrite(t, backend.entered)
	gold, fame := p.Char.Gold, w.guilds.Guilds[0].Fame
	if err := queueGuildGold(w, p, 712); err != nil {
		t.Fatal(err)
	}
	if !w.criticalGuildReserved() {
		t.Fatal("missing guild fence")
	}
	l8RejectParent(t, w, backend, q, release, parent)
	if w.criticalGuildReserved() || w.guilds.Guilds[0].Fame != fame || p.Char.Gold != gold || !w.criticalAccountReserved(p.Account.Name) {
		t.Fatal("wrong guild cancellation")
	}
	if !w.releaseVerifiedQuarantine(parent, "committed") || len(q.pending) != 0 {
		t.Fatal("parent recovery")
	}
}

func TestL8UnsentCombat(t *testing.T) {
	w, p, mob, _ := killRewardTestWorld(t, nil)
	claimCriticalTestPlayers(t, w, p)
	gate, release := criticalGate(t)
	backend := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate, failure: errors.New("missing autosave receipt")}
	q := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{backend}}, 1, 4)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	parent := l8ParkedAutosave(t, w, p)
	awaitCriticalWrite(t, backend.entered)
	before := *p.Char
	w.killMobState(p, mob, 500, 37)
	if !mob.Dead {
		t.Fatal("missing pending kill")
	}
	l8RejectParent(t, w, backend, q, release, parent)
	if mob.Dead || mob.HP == 0 || p.Char.Gold != before.Gold || p.Char.Inv != before.Inv || p.Char.Exp != before.Exp || !p.PersistencePoisoned {
		t.Fatal("unsent kill advanced state")
	}
	if !w.releaseVerifiedQuarantine(parent, "aborted") || len(q.pending) != 0 {
		t.Fatal("combat recovery")
	}
}

func TestL8TwoAutosavesOneTrade(t *testing.T) {
	for _, order := range []string{"healthy-first", "failure-first", "cancel-first", "both-unknown"} {
		t.Run(order, func(t *testing.T) {
			a, _ := networkedTestPlayer(1, "DoubleA", 2100, 2100)
			b, _ := networkedTestPlayer(2, "DoubleB", 2101, 2100)
			w, _ := economyWorld(a, b)
			configureCriticalTrade(t, w, a, b, 1, 2, "none")
			claimCriticalTestPlayers(t, w, a, b)
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
			q := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{backend}}, 2, 5)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			a.Trade.id, b.Trade.id = 987, 987
			beforeA, beforeB := *a.Char, *b.Char
			first := l8ParkedAutosave(t, w, a)
			second := l8ParkedAutosave(t, w, b)
			w.commitTrade(a, b)
			if q.parked != 1 || len(q.pending) != 3 {
				t.Fatal("trade not parked")
			}
			release()
			for j := 0; j < 2; j++ {
				awaitCriticalWrite(t, backend.entered)
			}
			results := map[uint64]criticalPersistenceResult{}
			for j := 0; j < 2; j++ {
				r := awaitCriticalResult(t, q)
				results[r.id] = r
			}
			lost, peer := results[first], results[second]
			lost.err = errors.New("lost snapshot receipt")
			if order == "both-unknown" {
				peer.err = errors.New("lost second receipt")
			}
			if order == "healthy-first" {
				w.applyCriticalCompletion(peer)
			}
			w.applyCriticalCompletion(lost)
			if order == "failure-first" {
				w.applyCriticalCompletion(peer)
			}
			child := awaitCriticalResult(t, q)
			if !store.IsUnsentWrite(child.err) {
				t.Fatal("successor reached adapter")
			}
			w.applyCriticalCompletion(child)
			if order == "cancel-first" || order == "both-unknown" {
				if q.accounts[accountSessionKey(b.Account.Name)] != second || q.characters[b.Char.UID] != second {
					t.Fatal("lost second reservation")
				}
				w.applyCriticalCompletion(peer)
			}
			if a.Trade != nil || b.Trade != nil || w.shuttingDown || q.pending[child.id] != nil || len(backend.entered) != 0 || a.Char.Gold != beforeA.Gold || b.Char.Gold != beforeB.Gold || a.Char.Inv != beforeA.Inv || b.Char.Inv != beforeB.Inv {
				t.Fatal("trade escaped cancellation")
			}
			if !w.releaseVerifiedQuarantine(first, "committed") || w.criticalAccountReserved(a.Account.Name) {
				t.Fatal("first parent retained")
			}
			if order == "both-unknown" {
				if !w.criticalAccountReserved(b.Account.Name) || !w.releaseVerifiedQuarantine(second, "aborted") {
					t.Fatal("second fence missing")
				}
			} else if b.Session.IsClosed() || b.PersistencePoisoned || l8TradeCloses(t, b) != 1 {
				t.Fatal("healthy partner affected")
			}
			if len(q.pending) != 0 || q.parked != 0 || len(q.characters) != 0 || len(q.accounts) != 0 {
				t.Fatal("unreleased tokens")
			}
		})
	}
}

func TestL8ProtectedCurrencyWithNeighbor(t *testing.T) {
	w, p, coin, _, backend, q, release := criticalPickupFixture(t)
	configureCriticalGroundCurrency(w, coin, 740)
	coin.OwnerUID = p.Char.UID
	coin.ProtectedUntil = w.now().Add(30 * time.Second)
	other := *coin
	other.ID++
	other.X++
	other.Expire = coin.Expire.Add(-time.Second)
	w.registerGroundItem(&other)
	backend.failure = errors.New("currency predecessor missing")
	parent := l8ParkedAutosave(t, w, p)
	awaitCriticalWrite(t, backend.entered)
	gold := p.Char.Gold
	w.handle(command{s: p.Session, pkt: criticalPickupRequest(coin.ID, 0)})
	if !coin.criticalReserved() || q.parked != 1 {
		t.Fatal("missing currency reservation")
	}
	w.expireGroundItems(coin.Expire)
	if w.groundItems[coin.ID] != coin || w.groundItems[other.ID] != nil {
		t.Fatal("expiry crossed reservation")
	}
	l8RejectParent(t, w, backend, q, release, parent)
	if coin.criticalReserved() || p.Char.Gold != gold {
		t.Fatal("unsent currency credited")
	}
	w.expireGroundItems(coin.Expire)
	if w.groundItems[coin.ID] != nil || !w.criticalAccountReserved(p.Account.Name) || !w.releaseVerifiedQuarantine(parent, "committed") || len(q.pending) != 0 {
		t.Fatal("currency expiry or parent recovery")
	}
}

func TestL8UnsentPartyMemberIsolation(t *testing.T) {
	for _, failedKiller := range []bool{false, true} {
		name := "member"
		if failedKiller {
			name = "killer"
		}
		t.Run(name, func(t *testing.T) {
			w, p, mob, _ := killRewardTestWorld(t, nil)
			peer, _ := networkedTestPlayer(7, "OtherMember", p.X+1, p.Y)
			w.players[peer.Session], w.playersByID[peer.ID] = peer, peer
			claimPlayers(w)
			w.updatePlayerSpatial(peer)
			group := &Party{Members: []*Player{p, peer}}
			p.Party, peer.Party = group, group
			claimCriticalTestPlayers(t, w, p, peer)
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 5), release: gate, failure: errors.New("missing member acknowledgement")}
			q := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{backend}}, 1, 4)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			failed, healthy := peer, p
			if failedKiller {
				failed, healthy = p, peer
			}
			parent := l8ParkedAutosave(t, w, failed)
			awaitCriticalWrite(t, backend.entered)
			a, b := *p.Char, *peer.Char
			w.killMobState(p, mob, 500, 37)
			if !mob.Dead || !w.criticalPlayerReserved(healthy) || !w.criticalPlayerReserved(failed) {
				t.Fatal("missing party reservation")
			}
			l8RejectParent(t, w, backend, q, release, parent)
			if healthy.Session.IsClosed() || healthy.PersistencePoisoned || w.criticalPlayerWriteReserved(healthy) || !w.criticalPlayerWriteReserved(failed) || mob.Dead || mob.pendingDefeat || mob.HP == 0 || p.Char.Inv != a.Inv || peer.Char.Inv != b.Inv || p.Char.Exp != a.Exp || peer.Char.Exp != b.Exp || p.Char.Gold != a.Gold || peer.Char.Gold != b.Gold {
				t.Fatal("unsubmitted batch affected the other receiver")
			}
			backend.failure = nil
			if err := w.queueAccountAutoSave(healthy, w.now()); err != nil {
				t.Fatal(err)
			}
			submitted := awaitCriticalWrite(t, backend.entered)
			if len(submitted.accounts) != 1 || submitted.accounts[0].Name != healthy.Account.Name {
				t.Fatal("wrong healthy owner")
			}
			w.applyCriticalCompletion(awaitCriticalResult(t, q))
			if !w.releaseVerifiedQuarantine(parent, "aborted") || len(q.pending) != 0 || len(q.accounts) != 0 || len(q.characters) != 0 {
				t.Fatal("unreleased party ownership")
			}
		})
	}
}
