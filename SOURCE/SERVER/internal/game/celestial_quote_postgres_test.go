package game

import (
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestStoneConsentPersistsCharacterAndFamePostgres(t *testing.T) {
	for _, tc := range []struct {
		name      string
		arcana    bool
		roll      int
		rejection bool
	}{
		{name: "subcelestial"},
		{name: "arcana-created", arcana: true, roll: 29},
		{name: "arcana-roll-failed", arcana: true, roll: 30},
		{name: "database-rejected", arcana: true, roll: 29, rejection: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pg, conn := newIsolatedAccountStoreWithConn(t)
			level, cost := uint32(120), uint32(100)
			if tc.arcana {
				level, cost = 199, 500
			}
			w, p, _ := newCelestialWorld(t, level)
			w.clock = newFakeClock(time.Unix(100, 0))
			w.rng = fixedRNG{value: tc.roll}
			w.store = pg
			stoneRules(w)
			p.Char.Evolution = "celestial"
			markCelestialFace(&p.Char.Equip[0], p.Char.Evolution)
			initialFame := cost + 7
			p.SpecialCoins = map[string]uint32{fameCounter: initialFame}
			if tc.arcana {
				p.Char.Equip[1] = model.Item{Index: 3501}
				p.Char.Inv[0] = model.Item{Index: furyStoneItem}
				for i := 1; i <= 4; i++ {
					p.Char.Inv[i] = model.Item{Index: uint16(5333 + i)}
				}
			} else {
				p.Char.Equip[sefirotSlot] = model.Item{Index: 1761}
			}
			w.unindexPlayerCharacter(p)
			p.Char.UID = ""
			if err := pg.CreateAccount(p.Account); err != nil {
				t.Fatal(err)
			}
			claimCriticalTestPlayers(t, w, p)
			uid := p.Char.UID
			if err := pg.SavePlayerState(nil, p.Account, uid, buildCharState(p, w.now())); err != nil {
				t.Fatal(err)
			}
			if tc.rejection {
				// Reject the Fame update after the account and its items have been written.
				_, err := conn.Exec(t.Context(), `ALTER TABLE character_states ADD CONSTRAINT test_fame_debit
					CHECK ((payload->'specialCoins'->>'fame')::int = 507)`)
				if err != nil {
					t.Fatal(err)
				}
			}
			queue := newCriticalTestQueue(t, pg, 1, 2)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			before := *p.Char
			quote, confirmation := requestStone(t, w, p)
			if quoted := binary.LittleEndian.Uint32(quote[20:]); quoted != cost {
				t.Fatalf("quoted Fame = %d, want %d", quoted, cost)
			}
			binary.LittleEndian.PutUint16(confirmation, uint16(len(confirmation)))
			w.handle(command{s: p.Session, pkt: confirmation})
			result := awaitCriticalResult(t, queue)
			if tc.rejection {
				var cause *pgconn.PgError
				if !store.IsWriteRejected(result.err) || !errors.As(result.err, &cause) || cause.ConstraintName != "test_fame_debit" {
					t.Fatalf("expected the Fame constraint to reject the transaction: %v", result.err)
				}
			} else if result.err != nil {
				t.Fatal(result.err)
			}
			if p.Char.Inv != before.Inv || p.Char.Equip != before.Equip || p.Char.AlternateCelestial != before.AlternateCelestial ||
				p.Char.CelestialArcana != before.CelestialArcana || counterBalance(p, fameCounter) != initialFame ||
				p.Session.QueuedPacketsForTest() != 0 || !w.criticalPlayerReserved(p) {
				t.Fatal("settlement changed live state or emitted packets before acknowledgement")
			}

			account, err := pg.LoadAccount(p.Account.Name)
			if err != nil || account == nil || account.Chars[0].UID != uid {
				t.Fatalf("could not reload the selected character: %v", err)
			}
			saved := account.Chars[0]
			state, err := pg.LoadCharState(uid)
			if err != nil || state == nil {
				t.Fatalf("could not reload the character's Fame: %v", err)
			}
			fame := state.SpecialCoins[fameCounter]
			switch {
			case tc.rejection:
				if fame != initialFame || saved.Inv != before.Inv || saved.Equip != before.Equip || saved.CelestialArcana {
					t.Fatal("rejected settlement did not roll back both items and Fame")
				}
			case tc.arcana:
				created := tc.roll < 30
				cythera := before.Equip[1]
				if created {
					cythera.Index = arcanaCytheraItem
				}
				if fame != 7 || saved.Inv != ([model.MaxCarry]model.Item{}) || saved.Equip[1] != cythera || saved.CelestialArcana != created {
					t.Fatal("Arcana did not durably settle its ingredients, Fame and result together")
				}
			default:
				if fame != 7 || saved.Equip[sefirotSlot].Index != 0 || saved.AlternateCelestial == nil ||
					saved.AlternateCelestial.Class != 1 || saved.Inv[0].Index != mysteriousStoneItem || itemStackAmount(saved.Inv[0]) != 10 {
					t.Fatal("SubCelestial did not durably settle its ingredients, class, grant and Fame together")
				}
			}

			w.applyCriticalCompletion(result)
			if p.Char.Inv != saved.Inv || p.Char.Equip != saved.Equip || p.Char.CelestialArcana != saved.CelestialArcana ||
				counterBalance(p, fameCounter) != fame || w.criticalPlayerReserved(p) || p.PersistencePoisoned ||
				(!tc.arcana && (p.Char.AlternateCelestial == nil || p.Char.AlternateCelestial.Class != saved.AlternateCelestial.Class)) {
				t.Fatalf("actor acknowledgement differs: inventory=%t equipment=%t arcana=%t fame=%d reserved=%t quarantined=%t",
					p.Char.Inv == saved.Inv, p.Char.Equip == saved.Equip, p.Char.CelestialArcana,
					counterBalance(p, fameCounter), w.criticalPlayerReserved(p), p.PersistencePoisoned)
			}
			readPvPTestPackets(t, p)
			w.handle(command{s: p.Session, pkt: confirmation})
			if len(queue.pending) != 0 || p.Session.QueuedPacketsForTest() != 0 || counterBalance(p, fameCounter) != fame {
				t.Fatal("reusing the completed confirmation produced another write or response")
			}
		})
	}
}
