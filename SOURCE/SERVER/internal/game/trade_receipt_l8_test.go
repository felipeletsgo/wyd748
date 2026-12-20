package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
	"wydgo/internal/wire"
)

func l8TradeUpdate(w *World, from, to *Player, checked, remove bool) {
	pkt := final3Decision(to.ID, tradeUpdate, from.Trade.id)
	binary.LittleEndian.PutUint16(pkt[6:], from.ID)
	var slots []int
	if !remove {
		slots = []int{int(from.Trade.CarryPos[0])}
	}
	copy(pkt[12:156], criticalTradeRequest(from, to, from.Trade.Gold, checked, slots...)[12:])
	binary.LittleEndian.PutUint32(pkt[168:], to.Trade.revision)
	w.handle(command{s: from.Session, pkt: pkt})
}

func l8TradeCloses(t *testing.T, p *Player) int {
	t.Helper()
	n := 0
	for packet, ok := p.Session.DequeuePacketForTest(); ok; packet, ok = p.Session.DequeuePacketForTest() {
		if !wire.Decrypt(packet) {
			t.Fatal("invalid reply")
		}
		if wire.ParseHeader(packet).Type == wire.OpCloseTrade {
			n++
		}
	}
	return n
}

func TestL8TradeWithdrawalDuringReward(t *testing.T) {
	for mask := 0; mask < 16; mask++ {
		remove, peer, reverse, reject := mask&1 != 0, mask&2 != 0, mask&4 != 0, mask&8 != 0
		t.Run(fmt.Sprintf("remove%t-peer%t-reverse%t-reject%t", remove, peer, reverse, reject), func(t *testing.T) {
			w, a, b, _, backend, q, release := criticalTradeFixture(t, 1, 2, "none")
			if reverse {
				a, b = b, a
			}
			a.Trade.id, b.Trade.id = 800, 800
			a.Trade.revision, b.Trade.revision = 3, 7
			b.Trade.Checked = false
			beforeA, beforeB := *a.Char, *b.Char
			owner := a
			if peer {
				owner = b
			}
			proposal := accountStateSnapshot(owner.Account)
			proposal.Chars[owner.CharSlot].Gold += 17
			if reject {
				backend.failure = criticalCertifiedRejection(t)
			}
			published, refused := 0, 0
			_, err := w.submitCriticalWriteWithRejection(criticalWrite{accounts: []*model.Account{proposal}}, []*Player{owner}, false, func(criticalPersistenceResult) error {
				published++
				owner.Char.Gold += 17
				return nil
			}, nil, func(criticalPersistenceResult) error { refused++; return nil })
			if err != nil {
				t.Fatal(err)
			}
			awaitCriticalWrite(t, backend.entered)
			l8TradeUpdate(w, a, b, false, remove)
			l8TradeUpdate(w, b, a, true, false)
			if w.criticalDeferredCount != 2 || !a.Trade.Checked || b.Trade.Checked {
				t.Fatal("early trade update")
			}
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, q))
			w.resumeCriticalDeferredCommands(8)
			if !reject {
				if peer {
					beforeB.Gold += 17
				} else {
					beforeA.Gold += 17
				}
			}
			if published+refused != 1 || (refused == 1) != reject || w.shuttingDown || len(q.pending) != 0 || len(backend.entered) != 0 || w.criticalDeferredCount != 0 {
				t.Fatal("unexpected transfer or lost reward decision")
			}
			if a.Char.Inv != beforeA.Inv || b.Char.Inv != beforeB.Inv || a.Char.Gold != beforeA.Gold || b.Char.Gold != beforeB.Gold {
				t.Fatal("wrong owner, balance or inventory")
			}
			if a.Trade != nil || b.Trade != nil || l8TradeCloses(t, a) != 1 || l8TradeCloses(t, b) != 1 {
				t.Fatal("stale confirmation survived withdrawal")
			}
		})
	}
}

// Commit the account before losing the acknowledgement. Other writes retain real receipts.
type l8LostReceipt struct {
	*store.PostgresStore
	lost string
}

func (s *l8LostReceipt) SaveCriticalAccounts(accounts ...*model.Account) error {
	if err := s.PostgresStore.SaveCriticalAccounts(accounts...); err != nil {
		return err
	}
	if len(accounts) == 1 && accounts[0].Name == s.lost {
		return errors.New("missing account receipt")
	}
	return nil
}

func TestL8PartnerWritePostgres(t *testing.T) {
	st := final3Database(t)
	for i := 0; i < 4; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			a, _ := networkedTestPlayer(1, fmt.Sprintf("Owner%d", i), 2100, 2100)
			b, _ := networkedTestPlayer(2, fmt.Sprintf("Peer%d", i), 2101, 2100)
			w, _ := economyWorld(a, b)
			w.criticalAccountContainment = true
			w.items[412], w.items[413] = model.ItemDef{Index: 412}, model.ItemDef{Index: 413}
			load := func(p *Player) *model.Account {
				acc, err := st.LoadAccount(p.Account.Name)
				if err != nil {
					t.Fatal(err)
				}
				return acc
			}
			for j, p := range []*Player{a, b} {
				w.unindexPlayerCharacter(p)
				p.Char.UID = ""
				p.Char.Gold = 500
				p.Char.Inv[3] = model.Item{Index: uint16(412 + j)}
				if err := st.CreateAccount(p.Account); err != nil {
					t.Fatal(err)
				}
				acc := load(p)
				p.Account, p.Char = acc, &acc.Chars[0]
				pos := emptyTradePositions()
				pos[0] = 3
				p.Trade = &TradeState{OpponentID: uint16(2 - j), id: 812, revision: 4, Gold: 25, CarryPos: pos, Items: [maxTradeItems]model.Item{p.Char.Inv[3]}, ExpiresAt: w.now().Add(time.Minute)}
			}
			claimCriticalTestPlayers(t, w, a, b)
			if i%2 == 1 {
				a, b = b, a
			}
			q := newCriticalTestQueue(t, &l8LostReceipt{st, a.Account.Name}, 2, 6)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			a.Trade.Checked = true
			submit := func(p *Player, gold uint32) uint64 {
				proposal := accountStateSnapshot(p.Account)
				proposal.Chars[0].Gold = gold
				id, err := w.submitCriticalWrite(criticalWrite{accounts: []*model.Account{proposal}}, []*Player{p}, func(criticalPersistenceResult) error { p.Char.Gold = gold; return nil })
				if err != nil {
					t.Fatal(err)
				}
				return id
			}
			items := map[*Player]model.Item{a: a.Char.Inv[3], b: b.Char.Inv[3]}
			lost, healthy := submit(a, 611), submit(b, 733)
			l8TradeUpdate(w, b, a, true, false)
			if w.criticalDeferredCount != 1 {
				t.Fatal("confirmation not held")
			}
			results := map[uint64]criticalPersistenceResult{}
			for j := 0; j < 2; j++ {
				r := awaitCriticalResult(t, q)
				results[r.id] = r
			}
			if len(results) != 2 || results[lost].err == nil || results[healthy].err != nil || load(a).Chars[0].Gold != 611 || load(b).Chars[0].Gold != 733 {
				t.Fatal("missing independent SQL commits")
			}
			first, last := lost, healthy
			if i >= 2 {
				first, last = healthy, lost
			}
			w.applyCriticalCompletion(results[first])
			w.resumeCriticalDeferredCommands(4)
			if first == lost && !w.criticalAccountReserved(b.Account.Name) {
				t.Fatal("outside write released by quarantine")
			}
			if first == healthy && w.criticalDeferredCount != 1 {
				t.Fatal("confirmation escaped uncertain partner")
			}
			w.applyCriticalCompletion(results[last])
			w.resumeCriticalDeferredCommands(4)
			if w.shuttingDown || !a.PersistencePoisoned || b.PersistencePoisoned || a.Trade != nil || b.Trade != nil || w.criticalDeferredCount != 0 || l8TradeCloses(t, b) != 1 || a.Char.Gold != 500 || b.Char.Gold != 733 {
				t.Fatal("incorrect partner containment")
			}
			w.handle(command{s: b.Session})
			if !w.criticalAccountReserved(b.Account.Name) {
				t.Fatal("missing final save")
			}
			result := awaitCriticalResult(t, q)
			if result.err != nil {
				t.Fatal(result.err)
			}
			w.applyCriticalCompletion(result)
			w.resumeCriticalDisconnects(8)
			if w.players[b.Session] != nil || w.criticalDisconnects[b.Session] != nil || w.criticalAccountReserved(b.Account.Name) || !w.criticalAccountReserved(a.Account.Name) || len(q.pending) != 1 {
				t.Fatal("outside session or ownership retained")
			}
			for _, p := range []*Player{a, b} {
				saved := load(p).Chars[0]
				if saved.Gold != map[*Player]uint32{a: 611, b: 733}[p] || saved.Inv[3] != items[p] {
					t.Fatal("trade or final save changed persisted ownership")
				}
			}
		})
	}
}
