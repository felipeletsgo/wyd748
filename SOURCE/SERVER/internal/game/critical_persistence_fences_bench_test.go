package game

import (
	"testing"

	"wydgo/internal/model"
)

func inputFenceFixture() (*World, *Player, *criticalPersistence) {
	queue := &criticalPersistence{
		pending:  make(map[uint64]*criticalPersistencePending),
		accounts: make(map[string]uint64), characters: make(map[string]uint64),
		failedAccounts: make(map[string]uint64), failedCharacters: make(map[string]uint64),
	}
	account := &model.Account{Name: "Account", Chars: []model.Char{
		{UID: "uid-one"}, {UID: "uid-two"}, {UID: "uid-three"}, {UID: "uid-four"},
	}}
	player := &Player{Account: account, CharSlot: 2, Char: &account.Chars[2]}
	return &World{criticalWrites: &criticalPersistenceOwner{queue: queue}}, player, queue
}

func TestCriticalPlayerInputReservationEquivalentByUID(t *testing.T) {
	for _, slot := range []string{"attached", "detached-same-uid", "active-not-in-list", "empty-uid", "stale-slot", "other-slot", "no-active", "no-account"} {
		for _, reservation := range []string{"none", "background", "active", "sibling", "account", "quarantine"} {
			t.Run(slot+"/"+reservation, func(t *testing.T) {
				w, p, q := inputFenceFixture()
				switch slot {
				case "detached-same-uid":
					p.Char = &model.Char{UID: p.Char.UID}
					claimPlayers(w)
				case "active-not-in-list":
					p.Char = &model.Char{UID: "detached"}
					claimPlayers(w)
				case "empty-uid":
					p.Char.UID = ""
					claimPlayers(w)
				case "stale-slot":
					p.CharSlot = -1
				case "other-slot":
					p.CharSlot = 0
				case "no-active":
					p.Char = nil
					claimPlayers(w)
				case "no-account":
					p.Account = nil
					claimPlayers(w)
				}
				q.pending[1] = &criticalPersistencePending{}
				q.pending[2] = &criticalPersistencePending{background: true}
				switch reservation {
				case "background":
					q.accounts["account"] = 2
				case "active":
					if p.Char != nil {
						q.characters[p.Char.UID] = 1
					}
				case "sibling":
					q.characters["uid-two"] = 1
				case "account":
					q.accounts["account"] = 1
				case "quarantine":
					q.failedCharacters["uid-four"] = 1
				}
				want := (reservation == "account" || reservation == "sibling" || reservation == "quarantine") && p.Account != nil ||
					reservation == "active" && p.Char != nil
				if got := w.criticalPlayerInputReserved(p); got != want {
					t.Fatalf("reservation = %t, want %t", got, want)
				}
			})
		}
	}
}

func BenchmarkCriticalPlayerInputReservedUID(b *testing.B) {
	for _, scenario := range []string{"active-slot", "missing-uid", "account-fenced"} {
		b.Run(scenario, func(b *testing.B) {
			w, p, q := inputFenceFixture()
			q.characters["unrelated"] = 1
			q.accounts["different"] = 1
			q.pending[1] = &criticalPersistencePending{}
			switch scenario {
			case "missing-uid":
				p.Char = &model.Char{UID: "detached"}
				claimPlayers(w)
			case "account-fenced":
				q.accounts["account"] = 1
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				_ = w.criticalPlayerInputReserved(p)
				settleWrites(w)
			}
		})
	}
}
