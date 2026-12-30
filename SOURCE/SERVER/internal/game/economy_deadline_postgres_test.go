package game

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

// Compare both public inventory paths for every item in the loaded catalog.
func TestCatalogSplitMergeAgreement(t *testing.T) {
	catalog, _ := fairyDustCatalog(t)
	w, p, st := handlerTestWorld(t)
	w.items = catalog.Items
	eligible := 0
	for id := range catalog.Items {
		source := model.Item{Index: id, UID: "source", Eff: [6]byte{effectAmount, 17, 111, 1}}
		target := source
		target.UID = "target"
		_, _, merge := w.mergeInventoryStackItems(target, source)
		p.Char.Inv[5] = source
		before := p.Char.Inv
		saves := st.saves
		// Each entry represents an independent request, outside the prior violation window.
		delete(w.security, p.Session)
		w.onSplitItem(p.Session, splitItemPacket(5, uint32(id), 3))
		settleWrites(w)
		if merge {
			eligible++
			if st.saves != saves+1 || itemStackAmount(p.Char.Inv[0]) != 3 || itemStackAmount(p.Char.Inv[5]) != 14 {
				t.Fatalf("item %d merges but failed to split", id)
			}
		} else if st.saves != saves || p.Char.Inv != before {
			t.Fatalf("nonmergeable item %d changed", id)
		}
		p.Char.Inv[0] = model.Item{}
		for p.Session.QueuedPacketsForTest() > 0 {
			p.Session.DequeuePacketForTest()
		}
		if p.Session.IsClosed() {
			t.Fatal("fixture disconnected", id)
		}
	}
	if eligible == 0 || eligible == len(catalog.Items) {
		t.Fatal("missing eligibility class")
	}
	t.Logf("catalog=%d eligible=%d refused=%d", len(catalog.Items), eligible, len(catalog.Items)-eligible)
}

func TestSealDeadlineAndTimedStackPersistence(t *testing.T) {
	st := final3Database(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	db, err := pgx.Connect(ctx, os.Getenv("WYD_TEST_POSTGRES_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close(ctx)
	a, _ := networkedTestPlayer(1, "Seal90", 2100, 2100)
	b, _ := networkedTestPlayer(2, "Peer90", 2101, 2100)
	w, _ := economyWorld(a, b)
	w.store = st
	w.items[model.CelestialSealItem] = model.ItemDef{Index: model.CelestialSealItem}
	seal := tradeCapsuleFixture(t, a, 7, 5)
	source := a.Account.CelestialCapsules[0].SourceUID
	a.Char.Gold, b.Char.Gold = 100, 700
	stack, err := materializeItem(model.Item{Index: 412, Eff: [6]byte{effectAmount, 91, 111, 1}, ActivatedUnix: 1900000000, ExpiresUnix: 1900003600})
	if err != nil {
		t.Fatal(err)
	}
	a.Char.Inv[6] = stack
	for _, p := range []*Player{a, b} {
		w.unindexPlayerCharacter(p)
		p.Char.UID = ""
		if err = st.CreateAccount(p.Account); err != nil {
			t.Fatal(err)
		}
		defer db.Exec(ctx, "DELETE FROM accounts WHERE name_key=$1", strings.ToLower(p.Account.Name))
		claimCriticalTestPlayers(t, w, p)
	}
	q := newCriticalTestQueue(t, st, 1, 6)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	start := time.Unix(1900000010, 0)
	deadline := start.Add(tradeActiveTTL)
	clock := newFakeClock(start)
	w.clock = clock
	open := func() {
		confirmedCapsuleTrade(a, b, seal, 5)
		b.Trade.Gold = 350
		a.Trade.ExpiresAt, b.Trade.ExpiresAt = deadline, deadline
	}
	for _, offset := range []time.Duration{0, time.Millisecond} {
		for _, sweepFirst := range []bool{true, false} {
			open()
			clock.current = deadline.Add(offset)
			if sweepFirst {
				w.tickTrades(clock.Now())
			}
			w.commitTrade(a, b)
			if !sweepFirst {
				w.tickTrades(clock.Now())
			}
			if len(q.pending) != 0 || a.Trade != nil || b.Trade != nil || a.Char.Inv[5] != seal || b.Char.Inv[0].Index != 0 || a.Char.Gold != 100 || b.Char.Gold != 700 {
				t.Fatal("expired trade changed state", offset, sweepFirst)
			}
			for _, actor := range []*Player{a, b} {
				closes := 0
				for actor.Session.QueuedPacketsForTest() > 0 {
					pkt, _ := actor.Session.DequeuePacketForTest()
					if !wire.Decrypt(pkt) {
						t.Fatal("invalid cancellation")
					}
					switch wire.ParseHeader(pkt).Type {
					case wire.ParseHeader(wire.CloseTrade(actor.ID)).Type:
						closes++
					case wire.OpUpdateCarry:
						t.Fatal("expired trade published inventory")
					}
				}
				if closes != 1 {
					t.Fatal("close count", closes)
				}
			}
		}
	}
	finish := func() {
		t.Helper()
		if len(q.pending) != 1 {
			t.Fatal("expected one write")
		}
		res := awaitCriticalResult(t, q)
		if res.err != nil {
			t.Fatal(res.err)
		}
		w.applyCriticalCompletion(res)
	}
	open()
	clock.current = deadline.Add(-time.Millisecond)
	w.tickTrades(clock.Now())
	w.commitTrade(a, b)
	clock.Advance(2 * time.Millisecond)
	w.tickTrades(clock.Now())
	if a.Session.QueuedPacketsForTest()+b.Session.QueuedPacketsForTest() != 0 || a.Char.Inv[5] != seal || b.Char.Gold != 700 {
		t.Fatal("premature settlement")
	}
	finish()
	assertCriticalTradePublication(t, a)
	assertCriticalTradePublication(t, b)
	w.onSplitItem(a.Session, splitItemPacket(6, 412, 37))
	if a.Char.Inv[6] != stack || a.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("premature split")
	}
	finish()
	left, right := a.Char.Inv[6], a.Char.Inv[0]
	wantLeft, wantRight := stack, stack
	wantLeft.Eff[1] = 54
	wantRight.Eff[1] = 37
	wantRight.UID = right.UID
	if left != wantLeft || right != wantRight || right.UID == "" || right.UID == stack.UID {
		t.Fatal("timer, marker, quantity or UID mismatch")
	}
	for _, slot := range []byte{6, 0} {
		pkt, ok := a.Session.DequeuePacketForTest()
		want := wire.SendItem(a.ID, placeInv, slot, a.Char.Inv[slot])
		if !ok || !wire.Decrypt(pkt) || wire.ParseHeader(pkt).Type != wire.ParseHeader(want).Type || !bytes.Equal(pkt[12:], want[12:]) {
			t.Fatal("split confirmation", slot)
		}
	}
	fresh := final3Database(t)
	seller, err := fresh.LoadAccount(a.Account.Name)
	if err != nil || seller == nil {
		t.Fatal("seller read", err)
	}
	buyer, err := fresh.LoadAccount(b.Account.Name)
	if err != nil || buyer == nil {
		t.Fatal("buyer read", err)
	}
	if seller.Chars[0].Gold != 450 || buyer.Chars[0].Gold != 350 || seller.Chars[0].Inv != a.Char.Inv || buyer.Chars[0].Inv[0] != seal || len(seller.CelestialCapsules) != 0 || len(buyer.CelestialCapsules) != 1 || buyer.CelestialCapsules[0].SourceUID != source || buyer.CelestialCapsules[0].ItemUID != seal.UID {
		t.Fatal("durable settlement mismatch")
	}
}
