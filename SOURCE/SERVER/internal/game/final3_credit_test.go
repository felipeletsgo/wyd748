package game

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
)

// Lose the World after PostgreSQL commits the debit but before its result is delivered.
func TestFinal3CreditLostReceiptPostgres(t *testing.T) {
	st := final3Database(t)
	p, s := networkedTestPlayer(1, "CredOne", 2615, 1726)
	p.Account.Name = "credone"
	p.Char.UID = "11111111111141118111111111112233"
	p.Char.Gold = 731
	p.Char.ColosseumElixirCredit = true
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	load := func() *model.Account {
		a, err := st.LoadAccount("credone")
		if err != nil || a == nil {
			t.Fatalf("load: %v", err)
		}
		return a
	}
	p.Account = load()
	p.Char = &p.Account.Chars[0]
	w := worldWithNetworkedPlayers(p)
	w.colosseum = &colosseumRuntime{runID: 7}
	w.store = st
	w.accountSessions = map[string]*net.Session{"credone": s}
	q := newCriticalTestQueue(t, st, 1, 3)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	token := "lost:7"
	started := false
	w.submitColosseumSettlement([]colosseumPaidEntry{{p, p.Char, colosseumCharacterKey(p, p.Char)}}, 7, token, &started)
	if len(q.pending) != 1 {
		t.Fatal("did not submit debit")
	}
	awaitReadyCriticalResults(t, q, 1)
	acc := load()
	if acc.Chars[0].ColosseumPendingCredit != token || acc.Chars[0].ColosseumElixirCredit {
		t.Fatal("debit and recovery token not durable together")
	}
	session := net.NewTestSession(8, 12)
	next := &Player{Account: acc, Session: session, CharSlot: -1}
	q2 := newCriticalTestQueue(t, st, 1, 3)
	fresh := &World{players: map[*net.Session]*Player{session: next}, accountSessions: map[string]*net.Session{"credone": session}, store: st, criticalWrites: newCriticalPersistenceOwner(q2)}
	published := 0
	if !fresh.reconcileColosseumPendingCreditsOnAdmission(session, next, &loginResult{}, func() { published++ }) || published != 0 || len(q2.pending) != 1 {
		t.Fatal("admission did not wait")
	}
	awaitReadyCriticalResults(t, q2, 1)
	fresh.processCriticalCompletions(1)
	got := load()
	if published != 1 || !got.Chars[0].ColosseumElixirCredit || got.Chars[0].ColosseumPendingCredit != "" || got.Chars[0].Gold != 731 {
		t.Fatalf("recovery failed published=%d credit=%v marker=%q", published, got.Chars[0].ColosseumElixirCredit, got.Chars[0].ColosseumPendingCredit)
	}
	if fresh.reconcileColosseumPendingCreditsOnAdmission(session, next, &loginResult{}, func() { published++ }) || len(q2.pending) != 0 {
		t.Fatal("repeated reconciliation")
	}
}

func TestFinal3CreditPublishedRecovery(t *testing.T) {
	st := newRemL3RefundStore()
	p, s := networkedTestPlayer(1, "Paid", 2100, 2100)
	p.Char.ColosseumPendingCredit = "run:4"
	key := colosseumAccountCharKey(p.Account, 0, p.Char)
	marker := colosseumPublishedCreditKey{"run:4", key}
	w := worldWithNetworkedPlayers(p)
	w.store = st
	w.colosseum = &colosseumRuntime{publishedCredits: map[colosseumPublishedCreditKey]bool{marker: true}}
	if !settled(w, w.reconcileColosseumPendingCreditsOnAdmission(s, p, &loginResult{}, func() {})) || p.Char.ColosseumElixirCredit || p.Char.ColosseumPendingCredit != "" {
		t.Fatal("published credit refunded")
	}
}

func TestTradeRespectsPublishedColosseumCreditUntilFinalization(t *testing.T) {
	w, player, peer, _, _, _, _ := criticalTradeFixture(t, 0, 0, "none")
	if w.criticalTradeReserved(player) || w.criticalTradeReserved(peer) {
		t.Fatal("the fixture must start with neither party reserved")
	}
	player.Char.ColosseumPendingCredit = "run:4"
	marker := colosseumPublishedCreditKey{
		token: player.Char.ColosseumPendingCredit, character: colosseumCharacterKey(player, player.Char),
	}
	w.colosseum = &colosseumRuntime{publishedCredits: map[colosseumPublishedCreditKey]bool{marker: true}}
	if !w.criticalTradeReserved(player) || !w.criticalTradeReserved(peer) || w.criticalTradeConflict(player) != noConflict {
		t.Fatal("published credit must fence both trade participants and allow its own settlement")
	}
	player.Char.ColosseumPendingCredit = ""
	if w.criticalTradeReserved(player) || w.criticalTradeReserved(peer) {
		t.Fatal("finalization must release the reciprocal fence")
	}
}

func final3Database(t *testing.T) *store.PostgresStore {
	t.Helper()
	dsn := os.Getenv("WYD_TEST_POSTGRES_URL")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	st, err := store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: dsn, MaxConns: 3})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	return st
}

func TestBoundary3PartitionedSettlement(t *testing.T) {
	st := newRemL3RefundStore()
	st.entered = make(chan remL3RefundBatchWrite, 140)
	w, _, q := remL3RefundWorld(t, st, time.Unix(1700000000, 0), 2, 72)
	w.colosseum = &colosseumRuntime{runID: 9, stage: 1, paid: make(map[*Player]*model.Char)}
	for i := 1; i <= 65; i++ {
		name := fmt.Sprintf("g%03d", i)
		seedRemL3RefundAccount(st, name, "uid-"+name, true)
		p := loadRemL3RefundPlayer(t, w, st, uint16(i), name, 2615, 1726)
		w.colosseum.paid[p] = p.Char
	}
	if w.settleColosseumCredits() || len(q.pending) != 2 {
		t.Fatalf("premature publication or wrong partition: %d", len(q.pending))
	}
	awaitReadyCriticalResults(t, q, 2)
	w.processCriticalCompletions(2)
	if !w.settleColosseumCredits() || len(w.colosseum.paid) != 65 {
		t.Fatal("missing participant")
	}
	for _, ch := range w.colosseum.paid {
		if ch.ColosseumElixirCredit || ch.ColosseumPendingCredit == "" {
			t.Fatal("missing debit marker")
		}
	}
	w.completeColosseumCombatStart()
	awaitReadyCriticalResults(t, q, 65)
	w.processCriticalCompletions(65)
	if len(w.colosseum.publishedCredits) != 0 || len(w.colosseum.finalizations) != 0 {
		t.Fatal("cleanup incomplete")
	}
}

func TestBoundary3PostgresGroupRecovery(t *testing.T) {
	st := final3Database(t)
	w, _ := colosseumWorld(t, time.Unix(1700000000, 0))
	w.store = st
	w.colosseum = &colosseumRuntime{runID: 11, stage: 1, paid: make(map[*Player]*model.Char)}
	q := newCriticalTestQueue(t, st, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	for i, name := range []string{"ashgroup", "oakgroup"} {
		pl, _ := networkedTestPlayer(uint16(i+1), name, 2615, 1726)
		pl.Account.Name = name
		pl.Char.UID = fmt.Sprintf("%032x", i+781)
		pl.Char.ColosseumElixirCredit = true
		if err := st.CreateAccount(pl.Account); err != nil {
			t.Fatal(err)
		}
		acc, err := st.LoadAccount(name)
		if err != nil {
			t.Fatal(err)
		}
		p := addShutdownPlayer(w, uint16(i+1), acc)
		p.X, p.Y = 2615, 1726
		claimCriticalTestPlayers(t, w, p)
		w.colosseum.paid[p] = p.Char
	}
	if w.settleColosseumCredits() || len(q.pending) != 1 {
		t.Fatalf("expected atomic group: %d", len(q.pending))
	}
	awaitReadyCriticalResults(t, q, 1)
	fresh, _ := colosseumWorld(t, time.Unix(1700000001, 0))
	fresh.store = st
	q2 := newCriticalTestQueue(t, st, 1, 4)
	fresh.criticalWrites = newCriticalPersistenceOwner(q2)
	count := 0
	for p := range w.colosseum.paid {
		acc, err := st.LoadAccount(p.Account.Name)
		if err != nil || acc.Chars[0].ColosseumPendingCredit == "" || acc.Chars[0].ColosseumElixirCredit {
			t.Fatalf("group not durable: %v", err)
		}
		session := net.NewTestSession(int64(p.ID), 32)
		next := &Player{Session: session, Account: acc, CharSlot: -1}
		fresh.players[session] = next
		claimCriticalTestPlayers(t, fresh, next)

		if !fresh.reconcileColosseumPendingCreditsOnAdmission(next.Session, next, &loginResult{}, func() { count++ }) || count != 0 {
			t.Fatal("early login")
		}
	}
	awaitReadyCriticalResults(t, q2, 2)
	fresh.processCriticalCompletions(2)
	if count != 2 {
		t.Fatalf("published %d", count)
	}
	for p := range w.colosseum.paid {
		acc, err := st.LoadAccount(p.Account.Name)
		if err != nil || acc.Chars[0].ColosseumPendingCredit != "" || !acc.Chars[0].ColosseumElixirCredit {
			t.Fatalf("not restored: %v", err)
		}
	}
}

func TestLedger3PostgresLoginBarrier(t *testing.T) {
	st := final3Database(t)
	pl, _ := networkedTestPlayer(1, "Lava", 2615, 1726)
	acc := pl.Account
	acc.Name = "lavareturn"
	pl.Char.UID = "0123456789ab40118123456789ab7890"
	pl.Char.ColosseumPendingCredit = "run:lost"
	pl.Char.Gold = 117
	other := *pl.Char
	other.Name = "Calm"
	other.UID = "123456789abc40118123456789ab7891"
	other.ColosseumPendingCredit = "run:used"
	acc.Chars = append(acc.Chars, other)
	if err := st.CreateAccount(acc); err != nil {
		t.Fatal(err)
	}
	saved, err := st.LoadAccount(acc.Name)
	if err != nil || len(saved.Chars) < 2 || saved.Chars[1].ColosseumPendingCredit != "run:used" {
		t.Fatalf("seed: %v", err)
	}
	w, _ := colosseumWorld(t, time.Unix(1700000000, 0))
	w.store = st
	s := net.NewTestSession(13, 32)
	w.accountSessions = map[string]*net.Session{accountSessionKey(saved.Name): s}
	q := newCriticalTestQueue(t, st, 1, 4)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	marker := colosseumPublishedCreditKey{"run:used", colosseumAccountCharKey(saved, 1, &saved.Chars[1])}
	w.colosseum = &colosseumRuntime{publishedCredits: map[colosseumPublishedCreditKey]bool{marker: true}}
	w.completeLogin(s, &loginResult{accountName: saved.Name, account: saved}, saved)
	if s.QueuedPacketsForTest() != 0 || len(q.pending) != 1 {
		t.Fatalf("pending=%d packets=%d", len(q.pending), s.QueuedPacketsForTest())
	}
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if s.QueuedPacketsForTest() == 0 || s.IsClosed() {
		t.Fatal("no list")
	}
	got, err := st.LoadAccount(acc.Name)
	if err != nil || !got.Chars[0].ColosseumElixirCredit || got.Chars[1].ColosseumElixirCredit || got.Chars[0].ColosseumPendingCredit != "" || got.Chars[1].ColosseumPendingCredit != "" || got.Chars[0].Gold != 117 {
		t.Fatalf("wrong recovery: %v", err)
	}
}

// Read PostgreSQL after commit, before the actor can publish the first wave.
func TestL6ColosseumDecisionReceiptPostgres(t *testing.T) {
	st := newIsolatedAccountStore(t) // The accounts have fixed names.
	start := time.Unix(1700000000, 0)
	w, clock := colosseumWorld(t, start)
	w.store = st
	q := newCriticalTestQueue(t, st, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	c := w.colosseum
	c.runID, c.stage, c.runToken, c.startedAt, c.tier = 19, 1, "gate:19", start, model.ColosseumTierA
	c.paid = make(map[*Player]*model.Char)
	c.settlements = make(map[colosseumCreditSettlementKey]*colosseumCreditSettlement)
	for i := 1; i <= 66; i++ {
		name := fmt.Sprintf("arena%03d", i)
		pl, _ := networkedTestPlayer(uint16(i), name, 2615, 1726)
		pl.Account.Name = name
		pl.Char.UID = fmt.Sprintf("%032x", i+2440)
		pl.Char.ColosseumPendingCredit = c.runToken
		pl.Char.Gold = uint32(i)
		if err := st.CreateAccount(pl.Account); err != nil {
			t.Fatal(err)
		}
		acc, err := st.LoadAccount(name)
		if err != nil || acc.Chars[0].ColosseumPendingCredit != c.runToken {
			t.Fatalf("reservation %s %v", name, err)
		}
		p := addShutdownPlayer(w, uint16(i), acc)
		p.X, p.Y = 2615, 1726
		claimCriticalTestPlayers(t, w, p)
		c.paid[p] = p.Char
		c.settlements[colosseumCreditSettlementKey{run: c.runID, character: colosseumCharacterKey(p, p.Char)}] = &colosseumCreditSettlement{state: colosseumSettlementCommitted, token: c.runToken, acknowledgedAt: start}
	}
	clock.Advance(59 * time.Second)
	w.tickColosseum(clock.Now())
	if c.stage != 1 || c.decisionID == 0 || len(q.pending) != 1 {
		t.Fatalf("stage %d pending %d", c.stage, len(q.pending))
	}
	awaitReadyCriticalResults(t, q, 1)
	for p := range c.paid {
		acc, err := st.LoadAccount(p.Account.Name)
		if err != nil || acc.Chars[0].ColosseumPendingCredit != c.runToken || acc.Chars[0].ColosseumElixirCredit || acc.Chars[0].Gold != p.Char.Gold || p.Char.ColosseumPendingCredit == "" {
			t.Fatalf("durable decision %s %v", p.Account.Name, err)
		}
	}
	w.processCriticalCompletions(1)
	if c.stage != 1 {
		t.Fatal("decision receipt opened the gate before the first wave tick")
	}
	clock.Advance(time.Second)
	w.tickColosseum(clock.Now())
	if c.stage != 2 || len(q.pending) != 1 || len(c.finalizations) != 66 {
		t.Fatal("expected one published roster cleanup")
	}
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if c.stage != 2 || len(q.pending) != 0 || len(c.finalizations) != 0 {
		t.Fatalf("stage %d pending %d", c.stage, len(q.pending))
	}
}
