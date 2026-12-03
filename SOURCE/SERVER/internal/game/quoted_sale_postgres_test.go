package game

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestQuotedSalePostgresCommitAndRejection(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	for _, name := range []string{"commit", "ledger-rejection", "bargain-commit", "bargain-ledger-rejection"} {
		t.Run(name, func(t *testing.T) {
			bargain := name == "bargain-commit" || name == "bargain-ledger-rejection"
			rejected := name == "ledger-rejection" || name == "bargain-ledger-rejection"
			st, err := store.NewPostgresStore(context.Background(), store.PostgresConfig{URL: url, MaxConns: 2})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(st.Close)
			w, p, fallback := saleIngressWorld(t)
			shop := w.mobsByID[p.ShopNPC]
			configureCriticalShop(w, p, shop, "sale")
			if bargain {
				p.ShopNPC = 0
				p.Char.Class = 3
				p.Char.LearnedSkill = 1 << (bargainSkill - 72)
				p.Char.Score.MaxMP, effectiveScore(p.Char).MaxMP = 100, 100
				setPlayerCurMP(p.Char, 100)
				w.skills = map[int]model.SkillDef{bargainSkill: {Index: bargainSkill, Delay: 1, ManaSpent: 10}}
			}
			p.Account.Name = "quotepg" + time.Now().UTC().Format("150405.000000000")
			nameSuffix := strconv.FormatInt(time.Now().UnixNano(), 36)
			p.Char.Name = "Q" + nameSuffix
			delete(w.playersByCharacterUID, p.Char.UID)
			p.Char.UID = ""
			p.Char.Inv[model.PlayerCarrySlots] = model.Item{}
			for i := range p.Char.Inv {
				p.Char.Inv[i].UID = ""
			}
			if err := st.CreateAccount(p.Account); err != nil {
				t.Fatal(err)
			}
			foreign := &model.Account{Name: "foreign" + p.Account.Name, PasswordHash: "hash", Chars: []model.Char{{
				Name: "F" + nameSuffix, Score: &model.Score{Version: model.ScoreVersion}, Inv: [64]model.Item{{Index: 4011}},
			}}}
			if err := st.CreateAccount(foreign); err != nil {
				t.Fatal(err)
			}
			w.indexPlayerCharacter(p)
			if !w.claimAccountSession(p.Session, p.Account.Name) {
				t.Fatal("quote account admission failed")
			}
			gate, release := criticalGate(t)
			backend := &criticalHeldPostgresStore{PostgresStore: st, entered: make(chan criticalWrite, 2), release: gate}
			if rejected {
				backend.foreign = foreign.Chars[0].Inv[0]
			}
			queue := newCriticalTestQueue(t, backend, 1, 2)
			t.Cleanup(release)
			w.criticalWrites = newCriticalPersistenceOwner(queue)
			before := cloneCharacterState(p.Char)
			packet := quotedSalePacket(p, 5, 250, p.Char.Inv[5])
			w.handle(command{s: p.Session, pkt: packet})
			awaitCriticalWrite(t, backend.entered)
			w.onQuotedSellItem(p.Session, packet)
			if p.Char.Inv != before.Inv || p.Char.Gold != before.Gold || p.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("held quote changed or published state")
			}
			release()
			result := awaitCriticalResult(t, queue)
			if rejected != store.IsWriteRejected(result.err) || (!rejected && result.err != nil) {
				t.Fatalf("unexpected PostgreSQL quote outcome: %v", result.err)
			}
			wantInv, wantGold, wantMP := before.Inv, before.Gold, playerCurMP(&before)
			if !rejected {
				wantInv[5], wantGold = model.Item{}, before.Gold+250
				if bargain {
					wantMP -= 10
				}
			}
			loaded, err := st.LoadAccount(p.Account.Name)
			if err != nil || loaded == nil || loaded.Chars[0].Inv != wantInv || loaded.Chars[0].Gold != wantGold {
				t.Fatalf("durable quote item or balance differs: %v", err)
			}
			if bargain && playerCurMP(&loaded.Chars[0]) != wantMP {
				t.Fatal("durable Bargain mana differs")
			}
			if p.Char.Inv != before.Inv || p.Char.Gold != before.Gold || p.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("database completion bypassed actor acknowledgement")
			}
			w.applyCriticalCompletion(result)
			if p.Char.Inv != wantInv || p.Char.Gold != wantGold || (bargain && playerCurMP(p.Char) != wantMP) ||
				w.criticalPlayerReserved(p) || fallback.saves != 0 {
				t.Fatal("quote acknowledgement did not settle its exact durable result")
			}
			if !rejected {
				if !bargain {
					assertCriticalShopPublication(t, p, "sale", shop.ID)
				}
				w.onQuotedSellItem(p.Session, packet)
				if len(queue.pending) != 0 || len(backend.entered) != 0 || p.Char.Gold != wantGold {
					t.Fatal("durable quote replay credited twice")
				}
			}
		})
	}
}
