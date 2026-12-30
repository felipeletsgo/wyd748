package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

func TestRemL3TradeActiveDeadlineChecksBothParticipants(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	zeroA := &TradeState{OpponentID: 2}
	zeroB := &TradeState{OpponentID: 1}
	if tradeActiveExpired(zeroA, zeroB, now) {
		t.Fatal("zero active deadlines must not be treated as expired")
	}

	validA := &TradeState{OpponentID: 2, ExpiresAt: now.Add(time.Second)}
	validB := &TradeState{OpponentID: 1, ExpiresAt: now.Add(time.Minute)}
	if tradeActiveExpired(validA, validB, now) {
		t.Fatal("future active deadlines must not be treated as expired")
	}

	expiredExactA := &TradeState{OpponentID: 2, ExpiresAt: now}
	if !tradeActiveExpired(expiredExactA, validB, now) {
		t.Fatal("exact sender deadline must be treated as expired")
	}
	if !tradeActiveExpired(validA, expiredExactA, now) {
		t.Fatal("exact opponent deadline must be treated as expired")
	}

	expiredPastB := &TradeState{OpponentID: 1, ExpiresAt: now.Add(-time.Second)}
	if !tradeActiveExpired(zeroA, expiredPastB, now) {
		t.Fatal("expired nonzero opponent deadline must expire even when sender deadline is zero")
	}
}

func TestRemL3TradeDeferredPairIdentityOrderingAndDiscard(t *testing.T) {
	sessA := &net.Session{}
	sessB := &net.Session{}
	sessC := &net.Session{}

	closePkt := final3Decision(2, tradeEnd, 101)
	tradePkt := final3Decision(1, tradeUpdate, 101)
	tradePkt[152] = 1
	otherTradePkt := final3Decision(4, tradeUpdate, 202)
	otherTradePkt[152] = 1
	panelPkt := wire.MessagePanel("non-trade")

	if !isTradeDecisionPacket(closePkt) || !isTradeDecisionPacket(tradePkt) {
		t.Fatal("versioned confirmation and close must be recognized as trade decisions")
	}
	if isTradeDecisionPacket(panelPkt) || isTradeDecisionPacket(wire.CloseTrade(1)) || isTradeDecisionPacket(nil) {
		t.Fatal("only the current trade opcode must be classified as a trade decision")
	}

	w := inlineWorld(&World{
		players: map[*net.Session]*Player{
			sessA: {ID: 1, Session: sessA},
			sessB: {ID: 2, Session: sessB},
			sessC: {ID: 3, Session: sessC},
		},
		criticalDeferred: map[*net.Session][]deferredCommand{
			sessA: {
				{command: command{s: sessA, pkt: closePkt}, seq: 10, tradeID: 101},
				{command: command{s: sessA, pkt: panelPkt}, seq: 13, tradeID: 0},
			},
			sessB: {
				{command: command{s: sessB, pkt: tradePkt}, seq: 11, tradeID: 101},
				{command: command{s: sessB, pkt: panelPkt}, seq: 14, tradeID: 0},
			},
			sessC: {
				{command: command{s: sessC, pkt: otherTradePkt}, seq: 12, tradeID: 202},
			},
		},
		criticalDeferredCount: 5,
	})

	if !w.hasDeferredTrade(sessA, 101) {
		t.Fatal("expected queued trade work for active trade 101")
	}
	if w.hasDeferredTrade(sessA, 202) {
		t.Fatal("unrelated trade identity must remain independent")
	}
	if !w.hasEarlierDeferredTrade(sessA, 101, 11) {
		t.Fatal("earlier withdrawal (seq 10) must precede later confirmation (seq 11)")
	}
	if w.hasEarlierDeferredTrade(sessB, 101, 10) {
		t.Fatal("later confirmation (seq 11) must not precede earlier withdrawal (seq 10)")
	}
	if w.hasEarlierDeferredTrade(sessC, 101, 15) {
		t.Fatal("unrelated pair trade work must not block trade 101")
	}

	w.dropCriticalDeferredTradeID(sessB, 101)
	if w.hasDeferredTrade(sessB, 101) {
		t.Fatal("ended trade commands must be dropped for matching trade identity")
	}
	if len(w.criticalDeferred[sessB]) != 1 || w.criticalDeferred[sessB][0].tradeID != 0 {
		t.Fatal("non-trade deferred commands must be preserved when dropping ended trade work")
	}
	if w.criticalDeferredCount != 4 {
		t.Fatalf("expected criticalDeferredCount=4, got %d", w.criticalDeferredCount)
	}
	if !w.hasDeferredTrade(sessC, 202) {
		t.Fatal("dropping trade 101 must not affect unrelated trade 202")
	}

	// Ended trade head on sessA must be pruned while preserving subsequent non-trade work.
	remaining := w.pruneStaleDeferredTradeHead(sessA)
	if len(remaining) != 1 || remaining[0].tradeID != 0 || remaining[0].seq != 13 {
		t.Fatalf("expected stale trade head to be pruned and non-trade command retained, got %+v", remaining)
	}
	if w.criticalDeferredCount != 3 {
		t.Fatalf("expected criticalDeferredCount=3 after pruning stale trade head, got %d", w.criticalDeferredCount)
	}
}

func TestRemL3TradeOutgoingInvitationNotActiveTrade(t *testing.T) {
	sessA := &net.Session{}
	sessB := &net.Session{}
	charB := &model.Char{UID: "uid-b"}
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	pA := &Player{
		ID:      1,
		Session: sessA,
		Trade: &TradeState{
			OpponentID: 2,
			ExpiresAt:  now.Add(tradeInviteTTL),
			id:         nextTradeID.Add(1),
			invitation: tradeInviteRecipient{session: sessB, character: charB, characterUID: charB.UID},
		},
	}
	pB := &Player{ID: 2, Session: sessB, Char: charB}
	w := inlineWorld(&World{players: map[*net.Session]*Player{sessA: pA, sessB: pB}})

	if !pA.Trade.acceptsInvitation(pB, now) {
		t.Fatal("expected one-sided invitation to match its recipient before expiry")
	}
	if w.activeTradeOpponent(pA) != nil {
		t.Fatal("one-sided outgoing invitation must not be classified as an active trade")
	}
	if opp, id := w.activeTradePair(pA); opp != nil || id != 0 {
		t.Fatalf("one-sided outgoing invitation must not form an active trade pair: opp=%v id=%d", opp, id)
	}
}
