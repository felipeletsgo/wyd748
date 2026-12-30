package game

import (
	"reflect"
	"testing"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestAuditNoChangeTradeConfirmation(t *testing.T) {
	for _, amount := range []uint32{0, 300} {
		w, a, b, fallback, backend, queue, _ := criticalTradeFixture(t, 0, 1, "")
		for _, p := range []*Player{a, b} {
			p.Trade.Items = [maxTradeItems]model.Item{}
			p.Trade.CarryPos = emptyTradePositions()
			p.Trade.Gold = amount
		}
		beforeA, beforeB := accountStateSnapshot(a.Account), accountStateSnapshot(b.Account)
		w.commitTrade(a, b)
		if a.Trade != nil || b.Trade != nil || len(queue.pending) != 0 || len(backend.entered) != 0 ||
			fallback.saves != 0 || fallback.batchSaves != 0 ||
			!reflect.DeepEqual(beforeA, accountStateSnapshot(a.Account)) ||
			!reflect.DeepEqual(beforeB, accountStateSnapshot(b.Account)) {
			t.Fatalf("net-zero trade (offer %d) must finish without writing or changing accounts", amount)
		}
		assertCriticalTradePublication(t, a)
		assertCriticalTradePublication(t, b)
	}
}

func TestAuditNoChangeTradeRetainsInsufficientGoldRejection(t *testing.T) {
	w, a, b, fallback, backend, queue, _ := criticalTradeFixture(t, 0, 1, "")
	for _, p := range []*Player{a, b} {
		p.Trade.Items = [maxTradeItems]model.Item{}
		p.Trade.CarryPos = emptyTradePositions()
		p.Trade.Gold = a.Char.Gold + 1
	}
	w.commitTrade(a, b)
	if a.Trade != nil || b.Trade != nil || len(queue.pending) != 0 || len(backend.entered) != 0 ||
		fallback.saves != 0 || fallback.batchSaves != 0 {
		t.Fatal("unfunded net-zero trade was admitted")
	}
	for _, p := range []*Player{a, b} {
		packet, ok := p.Session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(packet) || wire.ParseHeader(packet).Type != wire.OpMessagePanel {
			t.Fatal("unfunded offer did not receive its error before close")
		}
	}
}

func TestAuditNoChangeCargoCursorCompletion(t *testing.T) {
	for _, change := range []struct{ st, sp, dt, dp byte }{
		{placeStorage, 8, placeStorage, 9},
		{placeInv, 4, placeStorage, 8},
		{placeStorage, 7, placeStorage, 7},
	} {
		w, p, fallback, backend, queue, _ := criticalCargoFixture(t)
		seedCriticalCargoItems(p)
		before := accountStateSnapshot(p.Account)
		request := criticalCargoSwapRequest(p, change.st, change.sp, change.dt, change.dp)
		w.onSwapItem(p.Session, request)
		assertCriticalCargoUnchanged(t, p, before, fallback)
		if len(queue.pending) != 0 || len(backend.entered) != 0 || w.criticalPlayerReserved(p) {
			t.Fatal("unchanged cargo movement entered persistence")
		}
		assertCriticalCargoSwapPublication(t, p, request)
	}
}

func TestAuditNoChangeCargoKeepsResidualFieldsDurable(t *testing.T) {
	w, p, _, backend, queue, release := criticalCargoFixture(t)
	residual := model.Item{UID: "unusual-cargo-residual", ActivatedUnix: 123}
	p.Account.Cargo[8] = residual
	request := criticalCargoSwapRequest(p, placeStorage, 8, placeStorage, 9)
	w.onSwapItem(p.Session, request)
	_ = awaitCriticalWrite(t, backend.entered)
	if p.Account.Cargo[8] != residual || p.Account.Cargo[9] != (model.Item{}) || p.Session.QueuedPacketsForTest() != 0 {
		t.Fatal("residual fields changed before a durable acknowledgement")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if p.Account.Cargo[9] != residual || p.Account.Cargo[8] != (model.Item{}) {
		t.Fatal("acknowledgement lost residual fields")
	}
	assertCriticalCargoSwapPublication(t, p, request)
}

func TestAuditNoChangeClearAliasesCloseTradeWithoutWrite(t *testing.T) {
	for _, alias := range []string{"limparinv", "clearinv"} {
		for _, whisper := range []bool{false, true} {
			w, a, b, fallback, backend, queue, _ := criticalTradeFixture(t, 0, 1, "")
			a.Char.Inv = [model.MaxCarry]model.Item{}
			beforeA, beforeB := accountStateSnapshot(a.Account), accountStateSnapshot(b.Account)
			for attempt := 0; attempt < 2; attempt++ {
				if whisper {
					w.onMessageWhisper(a.Session, whisperPacket(alias, "confirm"))
				} else {
					w.onMessageChat(a.Session, chatPacket("/"+alias+" confirm"))
				}
				if a.Trade != nil || b.Trade != nil || len(queue.pending) != 0 || len(backend.entered) != 0 ||
					fallback.saves != 0 || fallback.batchSaves != 0 ||
					!reflect.DeepEqual(beforeA, accountStateSnapshot(a.Account)) ||
					!reflect.DeepEqual(beforeB, accountStateSnapshot(b.Account)) {
					t.Fatalf("empty clear via %s (whisper=%t) changed state or failed to close trade", alias, whisper)
				}
				expected := 2
				if attempt == 0 {
					expected++
				}
				if a.Session.QueuedPacketsForTest() != expected || b.Session.QueuedPacketsForTest() != 1-attempt {
					t.Fatalf("empty clear via %s (whisper=%t) changed refresh or closure packets", alias, whisper)
				}
				for a.Session.QueuedPacketsForTest() != 0 {
					a.Session.DequeuePacketForTest()
				}
				for b.Session.QueuedPacketsForTest() != 0 {
					b.Session.DequeuePacketForTest()
				}
			}
		}
	}
}

func TestAuditNoChangeClearKeepsResidualInventoryDurable(t *testing.T) {
	w, a, b, _, backend, queue, release := criticalTradeFixture(t, 0, 1, "")
	a.Char.Inv = [model.MaxCarry]model.Item{}
	residual := model.Item{UID: "hidden-carry-residual", ExpiresUnix: 123}
	a.Char.Inv[model.PlayerCarrySlots] = residual
	w.onMessageWhisper(a.Session, whisperPacket("clearinv", "confirm"))
	proposal := awaitCriticalWrite(t, backend.entered)
	if len(proposal.accounts) != 1 || proposal.accounts[0].Chars[a.CharSlot].Inv != ([model.MaxCarry]model.Item{}) ||
		a.Char.Inv[model.PlayerCarrySlots] != residual || a.Trade == nil || b.Trade == nil {
		t.Fatal("residual clear did not stage the write privately")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if a.Char.Inv != ([model.MaxCarry]model.Item{}) || a.Trade != nil || b.Trade != nil {
		t.Fatal("committed clear retained residual inventory or active trade")
	}
}
