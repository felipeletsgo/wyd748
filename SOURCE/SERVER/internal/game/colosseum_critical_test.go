package game

import (
	"encoding/binary"
	"errors"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func TestColosseumExpiryRetainsPendingKillUntilSettlement(t *testing.T) {
	for _, reject := range []bool{false, true} {
		t.Run(map[bool]string{false: "commit", true: "rejection"}[reject], func(t *testing.T) {
			w, p, mob, _ := killRewardTestWorld(t, nil)
			claimCriticalTestPlayers(t, w, p)
			now := time.Date(2026, 10, 21, 18, 17, 0, 0, time.UTC)
			w.clock = newFakeClock(now.Add(-time.Second))
			g := &generState{def: model.NPCGener{Label: 5, Enabled: true, MinuteGenerate: 1, RespawnSeconds: 1}, current: 2, colosseum: true}
			w.colosseum = &colosseumRuntime{config: model.ColosseumConfig{Enabled: true}, endsAt: now, stage: 7}
			w.colosseum.generators[0] = map[int]*generState{5: g}
			mob.generator = g
			live := &Mob{ID: mob.ID + 1, Def: mob.Def, X: mob.X + 1, Y: mob.Y, HP: 100, generator: g}
			w.appendMobInstance(live)
			w.colosseum.runMobs = map[*Mob]struct{}{mob: {}, live: {}}
			w.registerMobSpatial(live)
			gate, release := criticalGate(t)
			backend := &criticalTestStore{entered: make(chan criticalWrite, 2), release: gate}
			if reject {
				backend.failure = criticalCertifiedRejection(t)
			}
			queue := newCriticalTestQueue(t, &criticalBatchTestStore{backend}, 1, 2)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			before := accountStateSnapshot(p.Account)

			w.killMobState(p, mob, 500, 37)
			proposal := awaitCriticalWrite(t, backend.entered)
			w.tickColosseum(now)
			if !mob.Dead || w.colosseum.stage != 8 || w.mobsByID[mob.ID] != mob || w.mobsByID[live.ID] != nil || g.current != 1 ||
				!reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
				t.Fatal("expiry lost the retained death, kept combat active, or published an unsettled reward")
			}
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, queue))
			want := before
			if !reject {
				want = proposal.accounts[0]
			}
			w.tickColosseum(now.Add(time.Second))
			if w.shuttingDown || w.mobsByID[mob.ID] != nil || g.current != 0 || len(g.respawns) != 0 || len(queue.pending) != 0 ||
				!reflect.DeepEqual(accountStateSnapshot(p.Account), want) {
				t.Fatal("expired death did not settle once, or the old wave can return")
			}
		})
	}
}

func colosseumCriticalWorld(t *testing.T, rejection bool) (*World, *Player, *criticalTestStore, func()) {
	t.Helper()
	w, p, _ := handlerTestWorld(t)
	w.clock = newFakeClock(time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC))
	p.Char.UID = "colosseum-owner"
	w.playersByCharacterUID[p.Char.UID] = p
	if !w.claimAccountSession(p.Session, p.Account.Name) {
		t.Fatal("account admission failed")
	}
	gate, release := criticalGate(t)
	base := &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
	if rejection {
		base.failure = criticalCertifiedRejection(t)
	}
	q := newCriticalTestQueue(t, &criticalInstanceAtomicTestStore{&criticalInstanceTestStore{base}}, 1, 4)
	t.Cleanup(release)
	w.criticalWrites = newCriticalPersistenceOwner(q)
	w.store = &guildFlowStore{}
	w.colosseum = &colosseumRuntime{unpaid: make(map[*Player]bool)}
	return w, p, base, func() {
		release()
		awaitReadyCriticalResults(t, q, 1)
		w.processCriticalCompletions(1)
	}
}

// Under critical persistence the arena exit revives and moves the player only
// after the write commits, never with a synchronous save on the World.
func TestColosseumCriticalExitRevivesThroughTheCoordinator(t *testing.T) {
	w, p, base, commit := colosseumCriticalWorld(t, false)
	setPlayerCurHP(p.Char, 0)
	p.DeadAt = w.now().Add(-time.Second)
	oldX, oldY := p.X, p.Y
	if !w.moveOutOfArena(p, colosseumExitX, colosseumExitY) {
		t.Fatal("the arena exit was not admitted")
	}
	proposal := awaitCriticalWrite(t, base.entered)
	if playerCurHP(&proposal.accounts[0].Chars[p.CharSlot]) != 1 || p.X != oldX || p.Y != oldY {
		t.Fatal("the exit omitted the revival or moved before the commit")
	}
	// A pending write fences the class filter: no duplicate recall is queued.
	p.Char.Evolution = archEvolution
	p.X, p.Y = 2630, 1726
	w.updatePlayerSpatial(p)
	w.enforceColosseumClass(model.ColosseumTierN, colosseumArea)
	if len(base.entered) != 0 {
		t.Fatal("the class filter queued a write while another was pending")
	}
	p.Char.Evolution, p.X, p.Y = "", oldX, oldY
	w.updatePlayerSpatial(p)
	commit()
	if playerCurHP(p.Char) != 1 || !p.DeadAt.IsZero() || chebyshev(p.X, p.Y, colosseumExitX, colosseumExitY) > 3 {
		t.Fatalf("committed exit hp=%d at (%d,%d)", playerCurHP(p.Char), p.X, p.Y)
	}
}

func arenaSubjectPackets(t *testing.T, recipient, subject *Player) [][]byte {
	t.Helper()
	var packets [][]byte
	for _, packet := range readPvPTestPackets(t, recipient) {
		header := wire.ParseHeader(packet)
		if header.ID == subject.ID || header.Type == wire.OpCreateMob &&
			binary.LittleEndian.Uint16(packet[16:18]) == subject.ID {
			packets = append(packets, packet)
		}
	}
	return packets
}

func requireArenaOwnerRevival(t *testing.T, p *Player) {
	t.Helper()
	var packets [][]byte
	for _, packet := range arenaSubjectPackets(t, p, p) {
		switch wire.ParseHeader(packet).Type {
		case wire.OpAction, wire.OpSetHpMp:
			packets = append(packets, packet)
		}
	}
	if len(packets) != 2 || len(packets[0]) != 52 || wire.ParseHeader(packets[0]).Type != wire.OpAction ||
		!reflect.DeepEqual(packets[0][12:], wire.ActionStop(p.ID, p.X, p.Y)[12:]) ||
		len(packets[1]) != 28 || wire.ParseHeader(packets[1]).Type != wire.OpSetHpMp ||
		binary.LittleEndian.Uint32(packets[1][12:16]) != 1 {
		t.Fatalf("owner must receive teleport then HP 1, got %x", packets)
	}
}

func TestArenaExitRevivalPacketVisibility(t *testing.T) {
	for _, mode := range []string{"direct", "critical"} {
		t.Run(mode, func(t *testing.T) {
			w, p, base, commit := colosseumCriticalWorld(t, false)
			if mode == "direct" {
				w.criticalWrites = nil
			}
			setPlayerCurHP(p.Char, 0)
			p.DeadAt = w.now()
			// The viewer can see both positions. A viewer that arrived while the
			// write was pending still needs its corpse replaced at settlement.
			x, y := p.X+2, p.Y
			viewer := addPvPTestPlayer(w, 2, "Viewer", p.X+1, p.Y+1)
			if mode == "direct" {
				w.showPlayerTo(viewer, p)
				drainPlayerPackets(viewer)
			}
			if !w.moveOutOfArena(p, x, y) {
				t.Fatal("arena exit was not admitted")
			}
			if mode == "critical" {
				awaitCriticalWrite(t, base.entered)
				w.showPlayerTo(viewer, p)
				drainPlayerPackets(viewer)
				if p.Session.QueuedPacketsForTest() != 0 || playerCurHP(p.Char) != 0 || p.X == x {
					t.Fatal("arena exit published before acknowledgement")
				}
				commit()
			}
			requireArenaOwnerRevival(t, p)
			var removed, created, vitals int
			for _, packet := range arenaSubjectPackets(t, viewer, p) {
				switch wire.ParseHeader(packet).Type {
				case wire.OpRemoveMob:
					removed++
				case wire.OpCreateMob:
					created++
				case wire.OpSetHpMp:
					if removed != 1 || created != 1 || binary.LittleEndian.Uint32(packet[12:16]) != 1 {
						t.Fatalf("viewer received HP before corpse replacement or with wrong HP: %x", packet)
					}
					vitals++
				}
			}
			if removed != 1 || created != 1 || vitals != 1 {
				t.Fatalf("viewer got removal=%d creation=%d vitals=%d", removed, created, vitals)
			}
		})
	}
}

func TestCriticalArenaExitFailureKeepsCorpse(t *testing.T) {
	for _, outcome := range []string{"rejected", "indeterminate"} {
		t.Run(outcome, func(t *testing.T) {
			w, p, base, settle := colosseumCriticalWorld(t, outcome == "rejected")
			if outcome == "indeterminate" {
				base.failure = errors.New("commit acknowledgement lost")
			}
			setPlayerCurHP(p.Char, 0)
			p.DeadAt = w.now()
			x, y, deadAt := p.X, p.Y, p.DeadAt
			if !w.moveOutOfArena(p, x+2, y) {
				t.Fatal("arena exit was not admitted")
			}
			awaitCriticalWrite(t, base.entered)
			settle()
			if p.X != x || p.Y != y || playerCurHP(p.Char) != 0 || p.DeadAt != deadAt {
				t.Fatal("failed arena exit revived or moved the player")
			}
			for _, packet := range arenaSubjectPackets(t, p, p) {
				switch wire.ParseHeader(packet).Type {
				case wire.OpAction, wire.OpSetHpMp:
					t.Fatalf("failed arena exit sent a warp or vitals: %x", packet)
				}
			}
			quarantined := outcome == "indeterminate"
			if p.PersistencePoisoned != quarantined || w.criticalPlayerReserved(p) != quarantined {
				t.Fatal("unexpected reservation state after the failed exit")
			}
		})
	}
}

// A rejected elixir write keeps the item and marks the player unpaid, so the
// next tick charges or recalls them instead of granting a free entry.
func TestColosseumCriticalElixirRejectionMarksUnpaid(t *testing.T) {
	w, p, base, commit := colosseumCriticalWorld(t, true)
	p.Char.Inv[2] = model.Item{Index: colosseumElixirItem}
	w.chargeColosseumElixir(p)
	awaitCriticalWrite(t, base.entered)
	if !w.colosseum.unpaid[p] {
		t.Fatal("a pending charge granted entry before its outcome")
	}
	commit()
	if p.Char.Inv[2].Index != colosseumElixirItem || p.Char.ColosseumElixirCredit || !w.colosseum.unpaid[p] {
		t.Fatal("a rejected charge lost the elixir or left the player paid")
	}
}

type heldColosseumPostgresStore struct {
	*store.PostgresStore
	account string
	entered chan criticalWrite
	release <-chan struct{}
}

func (s *heldColosseumPostgresStore) SaveCriticalAccounts(accounts ...*model.Account) error {
	if len(accounts) == 1 && accounts[0].Name == s.account {
		s.entered <- criticalWrite{accounts: accountStateSnapshotsForTest(accounts)}
		<-s.release
	}
	return s.PostgresStore.SaveCriticalAccounts(accounts...)
}

func TestColosseumExpiredElixirKeepsAdmissionCreditPostgres(t *testing.T) {
	for _, withReadyPlayer := range []bool{false, true} {
		name := "only pending player"
		if withReadyPlayer {
			name = "another player ready"
		}
		t.Run(name, func(t *testing.T) {
			st := newIsolatedAccountStore(t)
			start := time.Date(2026, 10, 21, 20, 5, 0, 0, time.UTC)
			w, clock := colosseumWorld(t, start)
			w.store = st
			addPayer := func(world *World, id uint16, name string) *Player {
				t.Helper()
				account := newShutdownAccount(name)
				account.PasswordHash = "test-only"
				account.Chars[0].Inv[2] = model.Item{Index: colosseumElixirItem, Eff: [6]byte{effectAmount, 2}}
				if err := st.CreateAccount(account); err != nil {
					t.Fatal(err)
				}
				p := addShutdownPlayer(world, id, account)
				p.X, p.Y = 2615, 1726
				world.updatePlayerSpatial(p)
				world.indexPlayerCharacter(p)
				claimCriticalTestPlayers(t, world, p)
				return p
			}
			p := addPayer(w, 1, "latepayer")
			gate, release := criticalGate(t)
			backend := &heldColosseumPostgresStore{PostgresStore: st, account: p.Account.Name,
				entered: make(chan criticalWrite, 4), release: gate}
			queue := newCriticalTestQueue(t, backend, 2, 8)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			var ready *Player
			if withReadyPlayer {
				ready = addPayer(w, 2, "readypayer")
			}
			w.startColosseum(model.ColosseumTierA, start)
			awaitCriticalWrite(t, backend.entered)
			if ready != nil {
				awaitReadyCriticalResults(t, queue, 1)
				w.processCriticalCompletions(1)
				if w.colosseum.paid[ready] != ready.Char || !ready.Char.ColosseumElixirCredit {
					t.Fatal("the other participant did not pay before the deadline")
				}
			}
			clock.Advance(time.Minute)
			w.tickColosseum(clock.Now())
			if w.colosseum.stage != 8 || colosseumMobs(w) != 0 {
				t.Fatal("pending payment did not cancel the first wave")
			}
			clock.Advance(11 * time.Minute)
			w.tickColosseum(clock.Now())
			if w.colosseum.stage != 8 || w.colosseum.unpaid != nil || len(w.colosseum.paid) != 0 {
				t.Fatal("the pending charge prevented timely closure")
			}
			release()
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			if w.shuttingDown || w.colosseum.stage != 8 || len(w.colosseum.paid) != 0 ||
				!p.Char.ColosseumElixirCredit || itemStackAmount(p.Char.Inv[2]) != 1 {
				t.Fatal("the late debit changed the finished run or lost the admission credit")
			}

			nextStart := start.Add(24 * time.Hour)
			next, nextClock := colosseumWorld(t, nextStart)
			next.store = st
			nextQueue := newCriticalTestQueue(t, st, 2, 8)
			next.criticalWrites = newCriticalPersistenceOwner(nextQueue)
			var reloaded []*Player
			for _, paid := range []*Player{p, ready} {
				if paid == nil {
					continue
				}
				account, err := st.LoadAccount(paid.Account.Name)
				if err != nil {
					t.Fatal(err)
				}
				player := addShutdownPlayer(next, paid.ID, account)
				player.X, player.Y = 2615, 1726
				next.updatePlayerSpatial(player)
				next.indexPlayerCharacter(player)
				claimCriticalTestPlayers(t, next, player)
				if !player.Char.ColosseumElixirCredit || itemStackAmount(player.Char.Inv[2]) != 1 {
					t.Fatal("a payer's saved credit or inventory did not survive reload")
				}
				reloaded = append(reloaded, player)
			}
			next.startColosseum(model.ColosseumTierA, nextStart)
			if len(nextQueue.pending) != 0 || len(next.colosseum.unpaid) != 0 {
				t.Fatal("using a saved credit queued another charge")
			}
			nextClock.Advance(58 * time.Second)
			next.tickColosseum(nextClock.Now())
			if next.colosseum.stage != 1 || colosseumMobs(next) != 0 {
				t.Fatal("combat started before credit settlement committed")
			}
			awaitReadyCriticalResults(t, nextQueue, 1)
			next.processCriticalCompletions(1)
			nextClock.Advance(time.Second)
			next.tickColosseum(nextClock.Now())
			awaitReadyCriticalResults(t, nextQueue, 1)
			next.processCriticalCompletions(1)
			if next.colosseum.stage != 1 || colosseumMobs(next) != 0 {
				t.Fatal("acknowledgement opened combat before the first wave tick")
			}
			nextClock.Advance(time.Second)
			next.tickColosseum(nextClock.Now())
			if next.colosseum.stage != 2 || colosseumMobs(next) == 0 {
				t.Fatal("saved credits did not admit their holders to combat")
			}
			for _, player := range reloaded {
				account, err := st.LoadAccount(player.Account.Name)
				if err != nil {
					t.Fatal(err)
				}
				if player.Char.ColosseumElixirCredit || account.Chars[0].ColosseumElixirCredit ||
					itemStackAmount(account.Chars[0].Inv[2]) != 1 {
					t.Fatal("combat used the credit more than once, or consumed another elixir")
				}
			}
		})
	}
}

func TestColosseumWaitsForElixirCommitBeforeStartingWaves(t *testing.T) {
	for _, rejected := range []bool{false, true} {
		w, p, base, commit := colosseumCriticalWorld(t, rejected)
		w.warConfig.Timezone = "UTC"
		w.colosseum.config = model.DefaultColosseumConfig()
		w.colosseum.stage = 1
		w.colosseum.tier = model.ColosseumTierA
		w.colosseum.startedAt = w.now()
		w.colosseum.endsAt = w.now().Add(12 * time.Minute)
		p.X, p.Y = 2630, 1726
		w.updatePlayerSpatial(p)
		p.Char.Inv[2] = model.Item{Index: colosseumElixirItem}
		w.chargeColosseumElixir(p)
		awaitCriticalWrite(t, base.entered)
		clock := w.clock.(*fakeClock)
		clock.Advance(57 * time.Second)
		w.tickColosseum(clock.Now())
		if w.colosseum.stage != 1 {
			t.Fatal("waves started before the entry write committed")
		}
		commit()
		clock.Advance(time.Second)
		w.tickColosseum(clock.Now())
		if w.colosseum.stage != 1 {
			t.Fatalf("rejected=%v stage=%d before credit settlement", rejected, w.colosseum.stage)
		}
		if !rejected {
			awaitCriticalWrite(t, base.entered)
			commit()
			clock.Advance(time.Second)
			w.tickColosseum(clock.Now())
			if w.colosseum.stage != 1 {
				t.Fatal("waves started before the combat decision committed")
			}
			awaitCriticalWrite(t, base.entered)
			commit()
			clock.Advance(time.Second)
			w.tickColosseum(clock.Now())
			if w.colosseum.stage != 2 {
				t.Fatalf("rejected=%v stage=%d after the combat decision", rejected, w.colosseum.stage)
			}
		}
	}
}

func TestColosseumManualStartKeepsCriticalElixirAdmission(t *testing.T) {
	w, p, base, commit := colosseumCriticalWorld(t, false)
	clock := newFakeClock(time.Date(2026, 10, 21, 17, 0, 0, 0, time.UTC))
	w.clock = clock
	w.warConfig.Timezone = "UTC"
	w.colosseum.config = model.DefaultColosseumConfig()
	p.X, p.Y = 2630, 1726
	w.updatePlayerSpatial(p)
	p.Char.Inv[2] = model.Item{Index: colosseumElixirItem}
	r := runColosseumCommand(w, colosseumStartCommand(w, "A"), true)
	if r.Code != "ok" || !w.colosseum.unpaid[p] {
		t.Fatalf("manual admission skipped the critical write: %+v", r)
	}
	awaitCriticalWrite(t, base.entered)
	clock.Advance(57 * time.Second)
	w.tickColosseum(clock.Now())
	if w.colosseum.stage != 1 || p.Char.Inv[2].Index != colosseumElixirItem {
		t.Fatal("manual start advanced or consumed the item before commit")
	}
	commit()
	clock.Advance(time.Second)
	w.tickColosseum(clock.Now())
	if w.colosseum.stage != 1 || p.Char.Inv[2].Index != 0 || w.colosseum.unpaid[p] {
		t.Fatal("manual start did not settle the credit before combat")
	}
	awaitCriticalWrite(t, base.entered)
	commit()
	clock.Advance(time.Second)
	w.tickColosseum(clock.Now())
	if w.colosseum.stage != 1 {
		t.Fatal("manual start opened combat before the decision committed")
	}
	awaitCriticalWrite(t, base.entered)
	commit()
	clock.Advance(time.Second)
	w.tickColosseum(clock.Now())
	if w.colosseum.stage != 2 || p.Char.ColosseumElixirCredit {
		t.Fatal("manual start did not resume after the durable credit settlement")
	}
}

func TestColosseumRetriesRejectedExitAfterEventHour(t *testing.T) {
	w, p, base, commit := colosseumCriticalWorld(t, true)
	p.X, p.Y = 2630, 1726
	w.updatePlayerSpatial(p)
	w.finishColosseum()
	awaitCriticalWrite(t, base.entered)
	w.retryColosseumExits()
	if len(base.entered) != 0 {
		t.Fatal("a pending exit was duplicated")
	}
	commit()
	if !w.colosseum.exits[p] || p.X != 2630 {
		t.Fatal("a rejected exit was forgotten or published")
	}
	base.failure = nil
	w.colosseum.config = model.DefaultColosseumConfig()
	w.warConfig.Timezone = "UTC"
	w.tickColosseum(time.Date(2026, 10, 22, 0, 1, 0, 0, time.UTC))
	awaitCriticalWrite(t, base.entered)
	commit()
	if w.colosseum.exits[p] || colosseumExitArea.contains(p.X, p.Y) {
		t.Fatal("the committed retry did not complete the arena exit")
	}
}

func TestColosseumFinalizesUnpaidEntryAfterClockSkipsTheEventHour(t *testing.T) {
	w, p, base, commit := colosseumCriticalWorld(t, false)
	w.colosseum.config = model.DefaultColosseumConfig()
	w.warConfig.Timezone = "UTC"
	w.colosseum.stage = 1
	w.colosseum.endsAt = w.now().Add(12 * time.Minute)
	p.X, p.Y = 2630, 1726
	w.updatePlayerSpatial(p)
	w.colosseum.unpaid[p] = true
	w.tickColosseum(time.Date(2026, 10, 22, 0, 1, 0, 0, time.UTC))
	awaitCriticalWrite(t, base.entered)
	if w.colosseum.stage != 8 || w.colosseum.unpaid != nil || !w.colosseum.exits[p] {
		t.Fatal("a skipped event hour left unpaid entrants or the arena active")
	}
	commit()
	if w.colosseum.exits[p] || colosseumExitArea.contains(p.X, p.Y) {
		t.Fatal("the overdue event exit did not commit")
	}
}

func TestL6ColosseumDurableGate(t *testing.T) {
	for _, mode := range []string{"commit", "reject", "unknown", "expired"} {
		t.Run(mode, func(t *testing.T) {
			w, p, backend, finish := colosseumCriticalWorld(t, false)
			w.criticalAccountContainment = true
			clock := w.clock.(*fakeClock)
			w.warConfig.Timezone = "UTC"
			c := w.colosseum
			c.config = model.DefaultColosseumConfig()
			p.X, p.Y = 2630, 1726
			w.updatePlayerSpatial(p)
			p.Char.ColosseumElixirCredit = true
			w.startColosseum(model.ColosseumTierA, clock.Now())
			clock.Advance(55 * time.Second)
			w.tickColosseum(clock.Now())
			prepared := awaitCriticalWrite(t, backend.entered)
			token := prepared.accounts[0].Chars[p.CharSlot].ColosseumPendingCredit
			if token == "" {
				t.Fatal("missing reservation")
			}
			finish()
			q := w.criticalWrites.queue
			if mode == "reject" {
				backend.failure = criticalCertifiedRejection(t)
			}
			if mode == "unknown" {
				backend.failure = errors.New("decision uncertain")
			}
			clock.Advance(3 * time.Second)
			w.tickColosseum(clock.Now())
			decision := awaitCriticalWrite(t, backend.entered)
			saved := decision.accounts[0].Chars[p.CharSlot]
			if saved.ColosseumPendingCredit != token || saved.ColosseumElixirCredit || c.stage != 1 || p.Char.ColosseumPendingCredit != token {
				t.Fatal("incorrect durable decision or early combat")
			}
			clock.Advance(time.Second)
			w.tickColosseum(clock.Now())
			if len(q.pending) != 1 || c.stage != 1 || len(backend.entered) != 0 {
				t.Fatal("duplicate or early decision")
			}
			if mode == "expired" {
				clock.Advance(time.Second)
				w.tickColosseum(clock.Now())
			}
			result := awaitCriticalResult(t, q)
			backend.failure = nil
			w.applyCriticalCompletion(result)
			switch mode {
			case "commit":
				if c.stage != 1 {
					t.Fatal("decision receipt opened the gate before the first wave tick")
				}
				clock.Advance(time.Second)
				w.tickColosseum(clock.Now())
				if c.stage != 2 || p.Char.ColosseumPendingCredit != token || len(q.pending) != 1 {
					t.Fatal("published credit lost before cleanup acknowledgement")
				}
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
				if c.stage != 2 || p.Char.ColosseumPendingCredit != "" || p.Char.ColosseumElixirCredit || len(c.finalizations) != 0 || len(c.publishedCredits) != 0 || len(q.pending) != 0 {
					t.Fatal("published with residual debit")
				}
			case "unknown":
				if c.stage == 2 || q.quarantined != 1 || !p.PersistencePoisoned || !w.criticalPlayerWriteReserved(p) {
					t.Fatal("uncertain decision escaped")
				}
			default:
				if c.stage != 8 {
					t.Fatalf("stage %d", c.stage)
				}
				w.retryColosseumRefunds()
				refund := awaitCriticalWrite(t, backend.entered)
				if !refund.accounts[0].Chars[p.CharSlot].ColosseumElixirCredit {
					t.Fatal("refund missing")
				}
				awaitReadyCriticalResults(t, q, 1)
				w.processCriticalCompletions(1)
				if !p.Char.ColosseumElixirCredit || p.Char.ColosseumPendingCredit != "" {
					t.Fatal("unused credit not restored")
				}
			}
		})
	}
}
