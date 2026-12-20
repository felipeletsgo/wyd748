package game

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

// Rejection releases the write reservation. The paid actor must remain
// unavailable to combat and packet dispatch until the retry is durable.
func TestColosseumAccessBetweenCleanupAttempts(t *testing.T) {
	st := newRemL3RefundStore()
	w, _, q := remL3RefundWorld(t, st, time.Unix(1700000000, 0), 1, 8)
	w.criticalAccountContainment = true
	c := &colosseumRuntime{stage: 2, runID: 81, runToken: "run:81", paid: make(map[*Player]*model.Char)}
	w.colosseum = c
	var payers []*Player
	for i, name := range []string{"fencea", "fenceb", "outside"} {
		seedRemL3RefundAccount(st, name, "uid-"+name, false)
		p := loadRemL3RefundPlayer(t, w, st, uint16(i+1), name, 2615, 1726)
		if i < 2 {
			p.Char.ColosseumPendingCredit = c.runToken
			c.paid[p] = p.Char
		}
		payers = append(payers, p)
	}
	st.failures["fenceb"] = criticalCertifiedRejection(t)
	w.completeColosseumCombatStart()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if len(q.pending) != 0 || w.criticalPlayerReserved(payers[2]) {
		t.Fatal("unexpected unrelated reservation")
	}
	for _, p := range payers[:2] {
		if w.criticalPlayerWriteReserved(p) || !w.criticalKillParticipantsReserved(p) {
			t.Fatal("combat allowed between attempts")
		}
		cmd := command{s: p.Session, pkt: wire.Build(wire.OpReqShopList, p.ID, 16)}
		if !w.deferCriticalCommand(cmd) || len(w.criticalDeferred[p.Session]) != 1 || w.deferredHeadRunnable(p.Session, w.criticalDeferred[p.Session][0]) {
			t.Fatal("input crossed the debit barrier")
		}
	}
	st.failures["fenceb"] = nil
	w.retryColosseumFinalizations()
	if len(q.pending) != 2 {
		t.Fatal("retry blocked by its own fence")
	}
	awaitReadyCriticalResults(t, q, 2)
	w.processCriticalCompletions(2)
	for _, p := range payers[:2] {
		if w.criticalPlayerReserved(p) || w.criticalKillParticipantsReserved(p) || p.Char.ColosseumPendingCredit != "" || p.Char.ColosseumElixirCredit {
			t.Fatal("incorrect access after durable payment")
		}
	}
}

type openingOutcomeStore struct {
	*store.PostgresStore
	refusal error
}

func (s *openingOutcomeStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	if s.refusal != nil {
		return s.refusal
	}
	return s.PostgresStore.SaveCriticalAccounts(accounts...)
}

// Stop the worker after the wave appears. Never pass World state to the reader.
func TestColosseumOpeningOutcomeAcrossProcesses(t *testing.T) {
	db := final3Database(t)
	if name := os.Getenv("WYD_TEST_WAVE_PAYER"); name != "" {
		backend := &openingOutcomeStore{PostgresStore: db}
		rejected := os.Getenv("WYD_TEST_WAVE_RESULT") == "reject"
		if rejected {
			backend.refusal = criticalCertifiedRejection(t)
		}
		w, _ := colosseumWorld(t, time.Unix(1700000000, 0))
		w.store = backend
		q := newCriticalTestQueue(t, backend, 1, 4)
		w.criticalWrites = newCriticalPersistenceOwner(q)
		a, err := db.LoadAccount(name)
		if err != nil || a == nil {
			t.Fatalf("worker account: %v", err)
		}
		p := addShutdownPlayer(w, 1, a)
		p.X, p.Y = 2615, 1726
		claimCriticalTestPlayers(t, w, p)
		c := w.colosseum
		c.runID, c.runToken, c.stage, c.tier = 81, p.Char.ColosseumPendingCredit, 1, model.ColosseumTierA
		c.paid = map[*Player]*model.Char{p: p.Char}
		w.openColosseumCombat(c.tier)
		if c.stage != 2 || len(q.pending) != 1 {
			t.Fatal("missing opening")
		}
		res := awaitCriticalResult(t, q)
		if rejected != (res.err != nil) {
			t.Fatalf("unexpected result %v", res.err)
		}
		if rejected {
			w.applyCriticalCompletion(res)
		}
		if !w.criticalPlayerReserved(p) || !w.criticalKillParticipantsReserved(p) {
			t.Fatal("access before acknowledgement")
		}
		if !w.deferCriticalCommand(command{s: p.Session, pkt: wire.Build(wire.OpReqShopList, p.ID, 16)}) || len(w.criticalDeferred[p.Session]) != 1 {
			t.Fatal("packet escaped")
		}
		return
	}
	for _, mode := range []string{"reject", "commit"} {
		t.Run(mode, func(t *testing.T) {
			var uid [16]byte
			if _, err := rand.Read(uid[:]); err != nil {
				t.Fatal(err)
			}
			id := hex.EncodeToString(uid[:])
			name := "w" + id[:9]
			pl, _ := networkedTestPlayer(1, name, 2615, 1726)
			pl.Account.Name = name
			pl.Char.UID = id
			pl.Char.ColosseumPendingCredit = "wave:" + id
			pl.Char.ColosseumElixirCredit = false
			if err := db.CreateAccount(pl.Account); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestColosseumOpeningOutcomeAcrossProcesses$", "-test.timeout=25s")
			cmd.Env = append(os.Environ(), "WYD_TEST_WAVE_PAYER="+name, "WYD_TEST_WAVE_RESULT="+mode)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("worker %v %s", err, output)
			}
			acc, err := db.LoadAccount(name)
			if err != nil || acc == nil {
				t.Fatalf("reader: %v", err)
			}
			s := net.NewTestSession(81, 12)
			next := &Player{Account: acc, Session: s, CharSlot: -1}
			q := newCriticalTestQueue(t, db, 1, 3)
			fresh := &World{players: map[*net.Session]*Player{s: next}, accountSessions: map[string]*net.Session{name: s}, store: db, criticalWrites: newCriticalPersistenceOwner(q)}
			published := 0
			deferred := fresh.reconcileColosseumPendingCreditsOnAdmission(s, next, &loginResult{}, func() { published++ })
			if deferred != (mode == "reject") {
				t.Fatal("wrong durable recovery decision")
			}
			if deferred {
				awaitReadyCriticalResults(t, q, 1)
				fresh.processCriticalCompletions(1)
				if published != 1 {
					t.Fatal("missing recovery")
				}
			}
			after, err := db.LoadAccount(name)
			if err != nil || after == nil || after.Chars[0].ColosseumElixirCredit != deferred || after.Chars[0].ColosseumPendingCredit != "" {
				t.Fatalf("incorrect durable payment: %v", err)
			}
		})
	}
}

func TestDisabledColosseumSettlesWaitingPlayer(t *testing.T) {
	st := newRemL3RefundStore()
	start := time.Unix(1700000000, 0)
	w, _, q := remL3RefundWorld(t, st, start, 1, 3)
	c := &colosseumRuntime{stage: 8, nextTick: start.Add(time.Second)}
	w.colosseum = c
	seedRemL3RefundAccount(st, "waiter", "uid-waiter", false)
	p := loadRemL3RefundPlayer(t, w, st, 1, "waiter", 2615, 1726)
	key := colosseumCharacterKey(p, p.Char)
	p.Char.ColosseumPendingCredit = "last:81"
	c.publishedCredits = map[colosseumPublishedCreditKey]bool{{"last:81", key}: true}
	w.queueColosseumCreditFinalization(p, p.Char, key, "last:81")
	w.tickColosseum(start)
	if len(q.pending) != 0 || !w.criticalPlayerReserved(p) {
		t.Fatal("early release or attempt")
	}
	w.tickColosseum(c.nextTick)
	if len(q.pending) != 1 {
		t.Fatal("event disabled with a stranded payment")
	}
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if w.criticalPlayerReserved(p) || p.Char.ColosseumPendingCredit != "" || p.Char.ColosseumElixirCredit || c.stage != 8 {
		t.Fatal("disabled event resumed or retained payment")
	}
}
