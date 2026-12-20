package game

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
)

// The worker ends after the roster is durable but before its callback.
// The parent only sees PostgreSQL state. No World maps survive the boundary.
func TestColosseumInterruptedOpeningPostgres(t *testing.T) {
	st := final3Database(t)
	name := os.Getenv("WYD_TEST_OPENING_OWNER")
	if name != "" {
		start := time.Unix(1700000000, 0)
		w, _ := colosseumWorld(t, start)
		w.store = st
		q := newCriticalTestQueue(t, st, 1, 3)
		w.criticalWrites = newCriticalPersistenceOwner(q)
		c := w.colosseum
		c.runID, c.runToken, c.stage, c.startedAt, c.tier = 80, "opening:80", 1, start, model.ColosseumTierA
		a, err := st.LoadAccount(name)
		if err != nil || a == nil {
			t.Fatalf("worker account %v", err)
		}
		p := addShutdownPlayer(w, 1, a)
		p.X, p.Y = 2615, 1726
		claimCriticalTestPlayers(t, w, p)
		c.paid = map[*Player]*model.Char{p: p.Char}
		started := false
		w.startColosseumCreditSettlement(p, p.Char, colosseumCharacterKey(p, p.Char), c.runID, c.runToken, &started)
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)
		if p.Char.ColosseumElixirCredit || p.Char.ColosseumPendingCredit != c.runToken || !w.decideColosseumCombat(c) || c.decisionID == 0 {
			t.Fatal("decision missing")
		}
		result := awaitCriticalResult(t, q)
		if result.err != nil || result.id != c.decisionID || c.stage != 1 {
			t.Fatalf("roster %v stage %d", result.err, c.stage)
		}
		return
	}
	var uid [16]byte
	if _, err := rand.Read(uid[:]); err != nil {
		t.Fatal(err)
	}
	id := hex.EncodeToString(uid[:])
	name = "o" + id[:9]
	pl, _ := networkedTestPlayer(1, name, 2615, 1726)
	pl.Account.Name = name
	pl.Char.UID = id
	pl.Char.Gold = 812
	pl.Char.ColosseumElixirCredit = true
	if err := st.CreateAccount(pl.Account); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestColosseumInterruptedOpeningPostgres$", "-test.timeout=30s")
	cmd.Env = append(os.Environ(), "WYD_TEST_OPENING_OWNER="+name)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("worker %v %s", err, b)
	}
	for attempt := range 2 {
		acc, err := st.LoadAccount(name)
		if err != nil || acc == nil {
			t.Fatalf("load %v", err)
		}
		ch := acc.Chars[0]
		if ch.Gold != 812 || ch.UID != id {
			t.Fatal("participant changed")
		}
		if attempt == 0 && (ch.ColosseumPendingCredit != "opening:80" || ch.ColosseumElixirCredit) {
			t.Fatal("lost interrupted debit")
		}
		if attempt == 1 && (ch.ColosseumPendingCredit != "" || !ch.ColosseumElixirCredit) {
			t.Fatal("refund not durable")
		}
		s := net.NewTestSession(80, 12)
		next := &Player{Account: acc, Session: s, CharSlot: -1}
		q := newCriticalTestQueue(t, st, 1, 3)
		fresh := &World{players: map[*net.Session]*Player{s: next}, accountSessions: map[string]*net.Session{name: s}, store: st, criticalWrites: newCriticalPersistenceOwner(q)}
		published := 0
		deferred := fresh.reconcileColosseumPendingCreditsOnAdmission(s, next, &loginResult{}, func() { published++ })
		if deferred != (attempt == 0) || published != 0 {
			t.Fatal("incorrect recovery or early publication")
		}
		if deferred {
			awaitReadyCriticalResults(t, q, 1)
			fresh.processCriticalCompletions(1)
			if published != 1 {
				t.Fatal("recovery not acknowledged")
			}
		}
		if len(q.pending) != 0 {
			t.Fatal("duplicate compensation")
		}
	}
}

func TestColosseumPublishedRosterCleanup(t *testing.T) {
	for _, mode := range []string{"commit", "reject", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			st := newRemL3RefundStore()
			w, _, q := remL3RefundWorld(t, st, time.Unix(1700000000, 0), 1, 8)
			w.criticalAccountContainment = true
			c := &colosseumRuntime{stage: 2, runID: 80, runToken: "used:80", paid: make(map[*Player]*model.Char)}
			w.colosseum = c
			for i, name := range []string{"alphaa", "betab"} {
				seedRemL3RefundAccount(st, name, "uid-"+name, false)
				p := loadRemL3RefundPlayer(t, w, st, uint16(i+1), name, 2615, 1726)
				p.Char.ColosseumPendingCredit = c.runToken
				c.paid[p] = p.Char
			}
			if mode == "reject" {
				st.failures["betab"] = criticalCertifiedRejection(t)
			}
			if mode == "unknown" {
				st.failures["betab"] = os.ErrDeadlineExceeded
			}
			w.completeColosseumCombatStart()
			if len(q.pending) != 1 || len(c.publishedCredits) != 2 {
				t.Fatalf("pending %d markers %d", len(q.pending), len(c.publishedCredits))
			}
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)
			if mode == "unknown" {
				if q.quarantined != 1 || len(c.inFlightCredits) != 2 || len(c.publishedCredits) != 2 {
					t.Fatal("lost uncertain fence")
				}
				return
			}
			if mode == "reject" {
				if len(c.finalizations) != 2 || len(c.publishedCredits) != 2 || len(c.inFlightCredits) != 0 {
					t.Fatal("lost published status")
				}
				st.failures["betab"] = nil
				w.retryColosseumFinalizations()
				awaitReadyCriticalResults(t, q, 2)
				w.processCriticalCompletions(2)
			}
			if len(c.finalizations)+len(c.publishedCredits)+len(c.inFlightCredits) != 0 {
				t.Fatal("residual roster")
			}
			for _, p := range w.players {
				if p.Char.ColosseumElixirCredit || p.Char.ColosseumPendingCredit != "" {
					t.Fatal("published debit was refunded")
				}
			}
		})
	}
}

// A participant leaves the arena while the roster receipt waits in the queue.
// Only the remaining players incur the charge, including a sole survivor.
func TestColosseumDepartureDuringDecisionPostgres(t *testing.T) {
	for _, count := range []int{2, 4} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			st := final3Database(t)
			start := time.Unix(1700000000, 0)
			w, clock := colosseumWorld(t, start)
			w.store = st
			q := newCriticalTestQueue(t, st, 1, 8)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			c := w.colosseum
			c.runID, c.stage, c.runToken, c.startedAt, c.tier = 81, 1, "gate:81", start, model.ColosseumTierA
			c.paid = make(map[*Player]*model.Char)
			var players []*Player
			for j := 1; j <= count; j++ {
				var uid [16]byte
				if _, err := rand.Read(uid[:]); err != nil {
					t.Fatal(err)
				}
				id := hex.EncodeToString(uid[:])
				name := "a" + id[:9]
				pl, _ := networkedTestPlayer(uint16(j), name, 2615, 1726)
				pl.Account.Name = name
				pl.Char.UID = id
				pl.Char.ColosseumElixirCredit = true
				if err := st.CreateAccount(pl.Account); err != nil {
					t.Fatal(err)
				}
				acc, err := st.LoadAccount(name)
				if err != nil || acc == nil {
					t.Fatalf("load: %v", err)
				}
				p := addShutdownPlayer(w, uint16(j), acc)
				p.X, p.Y = 2615, 1726
				claimCriticalTestPlayers(t, w, p)
				c.paid[p] = p.Char
				players = append(players, p)
			}
			w.settleColosseumCredits()
			awaitReadyCriticalResults(t, q, 1)
			w.processCriticalCompletions(1)
			if !w.decideColosseumCombat(c) || c.decisionID == 0 {
				t.Fatal("missing roster decision")
			}
			awaitReadyCriticalResults(t, q, 1)
			players[0].X = 1
			w.processCriticalCompletions(1)
			if c.stage != 1 {
				t.Fatal("decision receipt opened the gate before the first wave tick")
			}
			clock.Advance(time.Minute)
			w.tickColosseum(clock.Now())
			if c.stage != 2 || len(q.pending) != 2 {
				t.Fatalf("stage %d writes %d", c.stage, len(q.pending))
			}
			for len(q.pending) > 0 {
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
			}
			for j, p := range players {
				acc, err := st.LoadAccount(p.Account.Name)
				if err != nil || acc == nil {
					t.Fatalf("readback: %v", err)
				}
				ch := acc.Chars[0]
				if ch.ColosseumElixirCredit != (j == 0) || ch.ColosseumPendingCredit != "" || ch.ColosseumElixirCredit != p.Char.ColosseumElixirCredit || p.Char.ColosseumPendingCredit != "" {
					t.Fatalf("participant %d credit %t marker %q", j, ch.ColosseumElixirCredit, ch.ColosseumPendingCredit)
				}
			}
		})
	}
}
