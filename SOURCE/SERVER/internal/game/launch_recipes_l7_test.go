package game

import (
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
	"time"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestL7RecipeSettlement(t *testing.T) {
	for _, kind := range []string{"Jeffi", "King", "Ehre0", "Ehre2", "Ehre4"} {
		for _, outcome := range []string{"commit", "refused", "unknown"} {
			t.Run(kind+"/"+outcome, func(t *testing.T) {
				var w *World
				var p *Player
				var backend *criticalTestStore
				var q *criticalPersistence
				var release func()
				var send func()
				var check func(model.Char)
				switch kind {
				case "Jeffi":
					var packet []byte
					w, p, _, packet = circleServiceFixture(t, "Jeffi")
					if !w.claimAccountSession(p.Session, p.Account.Name) {
						t.Fatal("session")
					}
					gate, unlock := criticalGate(t)
					release = unlock
					backend = &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
					q = newCriticalTestQueue(t, backend, 1, 2)
					t.Cleanup(release)
					w.criticalWrites = newCriticalPersistenceOwner(q)
					target := seedJeffiL7(p, w, 2, 1)
					send = func() { w.onUseNPC(p.Session, packet); settleWrites(w) }
					check = func(ch model.Char) { checkJeffiL7(t, ch, target) }
				case "King":
					w, p, backend, q, release = criticalCelestialQueueFixture(t, 399)
					prepareKingIdealRecipe(p)
					p.Char.Inv[21] = model.Item{Index: 5336, UID: "spare"}
					king := remA2RegisterKing(w, p, 1148, "King_Glantuar", 15)
					send = func() { w.handle(command{s: p.Session, pkt: remA2UseNPCPacket(p, king.ID)}); settleWrites(w) }
					check = func(ch model.Char) {
						if ch.Inv[21].UID != "spare" || countInventoryItem(&ch, 5336) != 1 || countInventoryItem(&ch, idealStoneItem) != 1 || ch.Equip[10].Index != 0 || ch.Equip[sefirotSlot].Index != 0 {
							t.Fatal("king recipe changed spare or consumed wrong inputs")
						}
					}
				default:
					var req combineRequest
					w, p, _, backend, q, req, _, release = criticalAdvancedFixture(t, advancedCraftCases()[0])
					i := int(kind[4] - '0')
					powder := req.Items[2]
					powder.Eff = [6]byte{7, 3, 8, 4, 9, 1}
					powder.Eff[i], powder.Eff[i+1] = effectAmount, 11
					req.Items[2], p.Char.Inv[req.Pos[2]] = powder, powder
					powder.Eff[i+1] = 1
					send = func() { w.handle(command{s: p.Session, pkt: criticalAdvancedRequest(p, req, "Ehre")}); settleWrites(w) }
					check = func(ch model.Char) {
						out := ch.Inv[req.Pos[0]]
						if out.Index != mysteriousStoneItem || itemStackAmount(out) != 10 || ch.Inv[req.Pos[1]].Index != 0 || ch.Inv[req.Pos[2]] != powder {
							t.Fatalf("wrong output or residual powder %+v %+v", out, ch.Inv[req.Pos[2]])
						}
					}
				}
				if outcome == "refused" {
					backend.failure = criticalCertifiedRejection(t)
				}
				if outcome == "unknown" {
					backend.failure = errors.New("receipt unavailable")
				}
				before := *p.Char
				send()
				proposal := awaitCriticalWrite(t, backend.entered).accounts[0].Chars[p.CharSlot]
				check(proposal)
				send()
				same := func(ch model.Char) bool {
					return p.Char.Inv == ch.Inv && p.Char.Equip == ch.Equip && p.Char.Gold == ch.Gold
				}
				if !same(before) || !w.criticalAccountReserved(p.Account.Name) {
					t.Fatal("premature change or missing reservation")
				}
				release()
				result := awaitCriticalResult(t, q)
				w.applyCriticalCompletion(result)
				if (result.err == nil) != (outcome == "commit") || w.criticalAccountReserved(p.Account.Name) != (outcome == "unknown") || len(backend.entered) != 0 {
					t.Fatalf("incorrect settlement %v", result.err)
				}
				if outcome == "commit" {
					if !same(proposal) {
						t.Fatal("publication diverged")
					}
				} else if !same(before) {
					t.Fatal("unconfirmed mutation")
				}
			})
		}
	}
}

func seedJeffiL7(p *Player, w *World, variant, family int) uint16 {
	w.rng = &advancedCraftRNG{roll: variant + 1, element: family}
	target := uint16(3390 + variant)
	if family != 0 {
		target -= 66
	}
	p.Char.Gold = 2_000_000
	for i, index := range []uint16{419, 420, 3327, 3327, 3327, 412, 413, target} {
		item := circleTestItem(index, []byte{21, 34, 1, 1, 1, 1, 1, 1}[i])
		item.UID = fmt.Sprintf("%032x", int(target)*100+i)
		p.Char.Inv[i] = item
	}
	return target
}

func checkJeffiL7(t *testing.T, ch model.Char, target uint16) {
	t.Helper()
	if ch.Gold != 1_000_000 || countCarryItem(&ch.Inv, 419) != 1 || countCarryItem(&ch.Inv, 420) != 4 || countCarryItem(&ch.Inv, 3327) != 0 {
		t.Fatal("wrong payment or source balance")
	}
	for i, index := range []uint16{412, 413, target} {
		item := ch.Inv[5+i]
		if item.Index != index || item.UID != fmt.Sprintf("%032x", int(target)*100+5+i) || itemStackAmount(item) != []uint32{3, 4, 2}[i] {
			t.Fatalf("wrong target %d %+v", index, item)
		}
	}
}

func TestL7RecipePostgres(t *testing.T) {
	st := final3Database(t)
	for i := 0; i < 11; i++ {
		t.Run(fmt.Sprintf("recipe%d", i), func(t *testing.T) {
			var w *World
			var p *Player
			var send func()
			var check func(model.Char)
			switch {
			case i < 6:
				var packet []byte
				w, p, _, packet = circleServiceFixture(t, "Jeffi")
				target := seedJeffiL7(p, w, i%3, i/3)
				send = func() { w.onUseNPC(p.Session, packet); settleWrites(w) }
				check = func(ch model.Char) { checkJeffiL7(t, ch, target) }
			case i < 8:
				w, p, _ = newCelestialWorld(t, 399)
				prepareKingIdealRecipe(p)
				p.Char.Equip[model.CapeSlot].UID = ""
				p.Char.Equip[sefirotSlot].Index = uint16(1760 + i - 6)
				king := remA2RegisterKing(w, p, 1150, []string{"King_Harabard", "King_Glantuar"}[i-6], 15)
				send = func() { w.handle(command{s: p.Session, pkt: remA2UseNPCPacket(p, king.ID)}); settleWrites(w) }
				check = func(ch model.Char) {
					if countInventoryItem(&ch, idealStoneItem) != 1 || ch.Equip[10].Index != 0 || ch.Equip[sefirotSlot].Index != 0 {
						t.Fatal("invalid Ideal Stone receipt")
					}
					for id := uint16(5334); id <= 5337; id++ {
						if countInventoryItem(&ch, id) != 0 {
							t.Fatal("unspent stone")
						}
					}
				}
			default:
				w, p, _ = handlerTestWorld(t)
				req, _ := configureCriticalAdvanced(w, p, advancedCraftCases()[0])
				pos := 2 * (i - 8)
				req.Items[2].Eff = [6]byte{7, 3, 8, 4, 9, 1}
				req.Items[2].Eff[pos], req.Items[2].Eff[pos+1] = effectAmount, 21
				for k := 0; k < 3; k++ {
					req.Items[k].UID = fmt.Sprintf("%032x", i*100+k)
					p.Char.Inv[req.Pos[k]] = req.Items[k]
				}
				p.Char.Equip[15].UID = ""
				p.Account.Chars[3] = model.Char{}
				p.Char.Inv[7], p.Char.Inv[model.PlayerCarrySlots], p.Account.Cargo[0] = model.Item{}, model.Item{}, model.Item{}
				send = func() { w.handle(command{s: p.Session, pkt: criticalAdvancedRequest(p, req, "Ehre")}); settleWrites(w) }
				check = func(ch model.Char) {
					want := req.Items[2]
					want.Eff[pos+1] = 11
					if ch.Inv[req.Pos[2]] != want || ch.Inv[req.Pos[1]].Index != 0 || countInventoryItem(&ch, mysteriousStoneItem) != 10 {
						t.Fatal("wrong powder balance or rune debit")
					}
				}
			}
			w.unindexPlayerCharacter(p)
			p.Account.Name, p.Account.PasswordHash, p.Char.Name, p.Char.UID = fmt.Sprintf("l7acct%d", i), "test-only", fmt.Sprintf("LSeven%d", i), ""
			if err := st.CreateAccount(p.Account); err != nil {
				t.Fatal(err)
			}
			initial, err := st.LoadAccount(p.Account.Name)
			if err != nil {
				t.Fatal(err)
			}
			p.Account, p.Char = initial, &initial.Chars[p.CharSlot]
			w.indexPlayerCharacter(p)
			if !w.claimAccountSession(p.Session, p.Account.Name) {
				t.Fatal("session")
			}
			q := newCriticalTestQueue(t, st, 1, 4)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			before := *p.Char
			send()
			result := awaitCriticalResult(t, q)
			if result.err != nil {
				t.Fatal(result.err)
			}
			fresh, err := st.LoadAccount(p.Account.Name)
			if err != nil {
				t.Fatal(err)
			}
			saved := fresh.Chars[p.CharSlot]
			check(saved)
			if p.Char.Inv != before.Inv || p.Char.Gold != before.Gold || p.Char.Equip != before.Equip {
				t.Fatal("published before acknowledgement")
			}
			w.applyCriticalCompletion(result)
			check(*p.Char)
			if p.Char.Inv != saved.Inv || p.Char.Gold != saved.Gold {
				t.Fatal("durable and live inventory differ")
			}
		})
	}
}

func TestL7ServiceClickLifecycle(t *testing.T) {
	for _, kind := range []string{"king", "jeffi"} {
		t.Run(kind, func(t *testing.T) {
			var w *World
			var p *Player
			var backend *criticalTestStore
			var q *criticalPersistence
			var release func()
			var packet []byte
			if kind == "king" {
				w, p, backend, q, release = criticalCelestialQueueFixture(t, 399)
				prepareKingIdealRecipe(p)
				king := remA2RegisterKing(w, p, 1188, "King_Harabard", 15)
				packet = remA2UseNPCPacket(p, king.ID)
			} else {
				w, p, _, packet = circleServiceFixture(t, "Jeffi")
				if !w.claimAccountSession(p.Session, p.Account.Name) {
					t.Fatal("session")
				}
				gate, unlock := criticalGate(t)
				release = unlock
				backend = &criticalTestStore{entered: make(chan criticalWrite, 4), release: gate}
				q = newCriticalTestQueue(t, backend, 1, 2)
				t.Cleanup(release)
				w.criticalWrites = newCriticalPersistenceOwner(q)
				seedJeffiL7(p, w, 1, 0)
			}
			backend.failure = criticalCertifiedRejection(t)
			before := *p.Char
			click := func(pkt []byte) { w.handle(command{s: p.Session, pkt: pkt}); settleWrites(w) }
			click(packet)
			awaitCriticalWrite(t, backend.entered)
			for _, opcode := range []uint16{uint16(wire.OpUseNPC), uint16(wire.OpReqShopList), uint16(wire.OpMerchantRequestV1)} {
				duplicate := append([]byte(nil), packet...)
				binary.LittleEndian.PutUint16(duplicate[4:], opcode)
				click(duplicate)
			}
			if len(w.criticalDeferred[p.Session]) != 0 {
				t.Fatal("same service deferred")
			}
			click(useNPCPacket(1199))
			if len(w.criticalDeferred[p.Session]) != 1 {
				t.Fatal("different NPC lost")
			}
			release()
			result := awaitCriticalResult(t, q)
			if result.err == nil {
				t.Fatal("missing refusal")
			}
			w.applyCriticalCompletion(result)
			if p.Char.Inv != before.Inv || p.Char.Gold != before.Gold || p.Char.Equip != before.Equip || w.criticalAccountReserved(p.Account.Name) || len(backend.entered) != 0 {
				t.Fatal("refusal changed balance or replayed click")
			}
			backend.failure = nil
			click(packet)
			next := awaitCriticalWrite(t, backend.entered).accounts[0].Chars[p.CharSlot]
			result = awaitCriticalResult(t, q)
			if result.err != nil {
				t.Fatal(result.err)
			}
			w.applyCriticalCompletion(result)
			if p.Char.Inv != next.Inv || p.Char.Gold != next.Gold || p.Char.Inv == before.Inv || w.criticalAccountReserved(p.Account.Name) {
				t.Fatal("fresh click failed")
			}
		})
	}
}

func TestL7PowderChainPostgres(t *testing.T) {
	st := final3Database(t)
	for pair := 0; pair < 3; pair++ {
		t.Run(fmt.Sprint(pair), func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			req, _ := configureCriticalAdvanced(w, p, advancedCraftCases()[0])
			clock := newFakeClock(w.now())
			w.clock = clock
			w.unindexPlayerCharacter(p)
			p.Account.Name, p.Account.PasswordHash, p.Char.Name, p.Char.UID = fmt.Sprintf("powder%d", pair), "test-only", fmt.Sprintf("Powder%d", pair), ""
			p.Account.Chars[3] = model.Char{}
			p.Char.Inv = [model.MaxCarry]model.Item{}
			p.Account.Cargo[0] = model.Item{}
			p.Char.Equip[15].UID = ""
			powder := model.Item{Index: 413, Eff: [6]byte{7, 3, 8, 4, 9, 1}}
			powder.Eff[2*pair], powder.Eff[2*pair+1] = effectAmount, 31
			p.Char.Inv[17] = powder
			for i := 0; i < 6; i++ {
				p.Char.Inv[i] = model.Item{Index: uint16(5110 + i)}
			}
			if err := st.CreateAccount(p.Account); err != nil {
				t.Fatal(err)
			}
			initial, err := st.LoadAccount(p.Account.Name)
			if err != nil {
				t.Fatal(err)
			}
			p.Account, p.Char = initial, &initial.Chars[p.CharSlot]
			w.indexPlayerCharacter(p)
			powder = p.Char.Inv[17]
			if powder.UID == "" || !w.claimAccountSession(p.Session, p.Account.Name) {
				t.Fatal("identity")
			}
			q := newCriticalTestQueue(t, st, 1, 4)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			for i := 0; i < 3; i++ {
				req.Pos = [combineSlots]int8{int8(2 * i), int8(2*i + 1), 17, 8, 9, 10, 11, 12}
				for j := 0; j < 3; j++ {
					req.Items[j] = p.Char.Inv[req.Pos[j]]
				}
				before := p.Char.Inv
				clock.Advance(time.Second)
				w.handle(command{s: p.Session, pkt: criticalAdvancedRequest(p, req, "Ehre")})
				if !p.pendingComposition {
					t.Fatalf("no admission at step %d", i)
				}
				result := awaitCriticalResult(t, q)
				if result.err != nil {
					t.Fatal(result.err)
				}
				fresh, err := st.LoadAccount(p.Account.Name)
				if err != nil {
					t.Fatal(err)
				}
				saved := fresh.Chars[p.CharSlot]
				powder.Eff[2*pair+1] -= 10
				if before != p.Char.Inv || saved.Inv[17] != powder || saved.Inv[2*i+1].Index != 0 || countInventoryItem(&saved, mysteriousStoneItem) != uint32(10*(i+1)) {
					t.Fatalf("wrong settlement at step %d", i)
				}
				w.applyCriticalCompletion(result)
				if p.Char.Inv != saved.Inv {
					t.Fatal("live and durable balances differ")
				}
			}
		})
	}
}

func TestL7CompositionCooldownPostgres(t *testing.T) {
	st := final3Database(t)
	for _, tc := range advancedCraftCases() {
		switch tc.name {
		case "clue", "cape", "soul-1", "purified-190-100", "mystery":
		default:
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			clock := newFakeClock(w.now())
			w.clock = clock
			req, _ := configureCriticalAdvanced(w, p, tc)
			w.unindexPlayerCharacter(p)
			p.Account.Chars[3] = model.Char{}
			p.Char.Inv = [model.MaxCarry]model.Item{}
			p.Account.Cargo[0] = model.Item{}
			p.Char.Equip[15].UID = ""
			p.Account.Name, p.Account.PasswordHash, p.Char.Name, p.Char.UID = "mix"+tc.name[:3], "test-only", "Mix"+tc.name[:3], ""
			for k := range tc.items {
				item := req.Items[k]
				item.UID, item.ActivatedUnix, item.ExpiresUnix = "", 0, 0
				if tc.name == "mystery" && k == 2 {
					item.Eff = [6]byte{7, 3, 9, 4, effectAmount, 11}
				} else if item.Eff == [6]byte{} {
					item.Eff = [6]byte{effectAmount, 1}
				}
				p.Char.Inv[req.Pos[k]] = item
			}
			p.Char.Inv[12] = model.Item{Index: req.Items[0].Index, Eff: [6]byte{effectAmount, 2, effectAmount, 1}}
			if err := st.CreateAccount(p.Account); err != nil {
				t.Fatal(err)
			}
			load := func() *model.Account {
				acc, err := st.LoadAccount(p.Account.Name)
				if err != nil {
					t.Fatal(err)
				}
				return acc
			}
			initial := load()
			p.Account, p.Char = initial, &initial.Chars[p.CharSlot]
			w.indexPlayerCharacter(p)
			if !w.claimAccountSession(p.Session, p.Account.Name) {
				t.Fatal("identity")
			}
			q := newCriticalTestQueue(t, st, 1, 4)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			before := *p.Char
			send := func(r combineRequest) {
				for j := range tc.items {
					r.Items[j] = p.Char.Inv[r.Pos[j]]
				}
				w.handle(command{s: p.Session, pkt: criticalAdvancedRequest(p, r, tc.artisan)})
			}
			bad := req
			bad.Pos[0] = 12
			send(bad)
			unchanged := func(ch model.Char) bool {
				return ch.Inv == before.Inv && ch.Equip == before.Equip && ch.Gold == before.Gold && ch.Exp == before.Exp && ch.SoulInfo == before.SoulInfo
			}
			if p.pendingComposition || w.criticalAccountReserved(p.Account.Name) || !unchanged(*p.Char) {
				t.Fatal("ambiguous item accepted")
			}
			clock.Advance(799 * time.Millisecond)
			send(req)
			if p.pendingComposition || w.criticalAccountReserved(p.Account.Name) || !unchanged(*p.Char) || !unchanged(load().Chars[p.CharSlot]) {
				t.Fatal("early retry charged")
			}
			clock.Advance(time.Millisecond)
			send(req)
			if !p.pendingComposition {
				t.Fatal("missing admission at 800 ms")
			}
			result := awaitCriticalResult(t, q)
			if result.err != nil {
				t.Fatal(result.err)
			}
			saved := load().Chars[p.CharSlot]
			if !unchanged(*p.Char) || saved.Inv[12] != before.Inv[12] || saved.Gold != before.Gold {
				t.Fatal("premature publication or unrelated debit")
			}
			switch tc.name {
			case "clue":
				if countInventoryItem(&saved, 5134) != 1 || countInventoryItem(&saved, 413) != 2 {
					t.Fatal("wrong clue debit")
				}
			case "mystery":
				powder := before.Inv[req.Pos[2]]
				powder.Eff[5] = 1
				if saved.Inv[req.Pos[2]] != powder || countInventoryItem(&saved, mysteriousStoneItem) != 10 {
					t.Fatal("wrong residual powder")
				}
			case "cape":
				if itemSanc(saved.Equip[15]) != 9 {
					t.Fatal("missing cape upgrade")
				}
			case "soul-1":
				if saved.SoulInfo != 1 {
					t.Fatal("missing soul")
				}
			case "purified-190-100":
				if itemSanc(saved.Inv[req.Pos[2]]) != 9 || saved.Exp+5_000_000 != before.Exp {
					t.Fatal("wrong purification")
				}
			}
			for k := range tc.items {
				if (k == 0 && (tc.name == "clue" || tc.name == "mystery")) || (k == 2 && (tc.name == "mystery" || tc.name == "purified-190-100")) {
					continue
				}
				if saved.Inv[req.Pos[k]].Index != 0 {
					t.Fatalf("unspent ingredient %d", k)
				}
			}
			w.applyCriticalCompletion(result)
			if p.Char.Inv != saved.Inv || p.Char.Equip != saved.Equip || p.Char.SoulInfo != saved.SoulInfo || p.Char.Exp != saved.Exp || p.pendingComposition {
				t.Fatal("publication differs from database")
			}
		})
	}
}

func TestL7SharedCraftInventoryPostgres(t *testing.T) {
	st := final3Database(t)
	for pair := 0; pair < 3; pair++ {
		t.Run(fmt.Sprint(pair), func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			clock := newFakeClock(w.now())
			w.clock = clock
			req, _ := configureCriticalAdvanced(w, p, advancedCraftCases()[0])
			w.items[5134] = model.ItemDef{Index: 5134}
			w.unindexPlayerCharacter(p)
			p.Account.Chars[3] = model.Char{}
			p.Char.Inv = [model.MaxCarry]model.Item{}
			p.Account.Cargo[0] = model.Item{}
			p.Char.Equip[15].UID = ""
			p.Account.Name, p.Account.PasswordHash, p.Char.Name, p.Char.UID = fmt.Sprintf("shared%d", pair), "test-only", fmt.Sprintf("Shared%d", pair), ""
			powder := model.Item{Index: 413, Eff: [6]byte{7, 3, 8, 4, 9, 1}}
			powder.Eff[2*pair], powder.Eff[2*pair+1] = effectAmount, 22
			p.Char.Inv[59] = powder
			for i := 0; i < 7; i++ {
				p.Char.Inv[i] = model.Item{Index: 413}
			}
			p.Char.Inv[60] = model.Item{Index: 413}
			for i, slot := range []int{62, 61, 10, 11} {
				p.Char.Inv[slot] = model.Item{Index: uint16(5110 + i)}
			}
			if err := st.CreateAccount(p.Account); err != nil {
				t.Fatal(err)
			}
			load := func() *model.Account {
				acc, err := st.LoadAccount(p.Account.Name)
				if err != nil {
					t.Fatal(err)
				}
				return acc
			}
			initial := load()
			p.Account, p.Char = initial, &initial.Chars[p.CharSlot]
			w.indexPlayerCharacter(p)
			powder = p.Char.Inv[59]
			if powder.UID == "" || !w.claimAccountSession(p.Session, p.Account.Name) {
				t.Fatal("identity")
			}
			q := newCriticalTestQueue(t, st, 1, 4)
			w.criticalWrites = newCriticalPersistenceOwner(q)
			for step, artisan := range []string{"Ehre", "Odin", "Ehre"} {
				clock.Advance(900 * time.Millisecond)
				w.mobsByID[1500].Def.Name = artisan
				p.CraftNPC = 0
				req = combineRequest{}
				slots := [][]int8{{62, 61, 59}, {60, 0, 1, 2, 59, 4, 5}, {10, 11, 59}}[step]
				for j, slot := range slots {
					req.Pos[j] = slot
					req.Items[j] = p.Char.Inv[slot]
				}
				before := p.Char.Inv
				send := func(r combineRequest) {
					w.handle(command{s: p.Session, pkt: criticalAdvancedRequest(p, r, artisan)})
				}
				if step == 1 {
					bad := req
					bad.Items[4].Eff[2*pair+1] += 10 // the amount before the Ehre craft
					send(bad)
					if p.pendingComposition || p.Char.Inv != before || load().Chars[p.CharSlot].Inv != before {
						t.Fatal("Odin accepted a stale stack")
					}
					clock.Advance(time.Second)
				}
				send(req)
				if !p.pendingComposition {
					t.Fatalf("admission failed at %d", step)
				}
				result := awaitCriticalResult(t, q)
				if result.err != nil {
					t.Fatal(result.err)
				}
				saved := load().Chars[p.CharSlot]
				if artisan == "Ehre" {
					powder.Eff[2*pair+1] -= 10
				} else {
					powder.Eff[2*pair+1]-- // Odin spends one unit of the remainder.
				}
				want := before
				for _, slot := range slots {
					want[slot] = model.Item{}
				}
				want[59] = powder
				output := saved.Inv[slots[0]]
				want[slots[0]] = output
				if output.UID == "" || output.Index != []uint16{mysteriousStoneItem, 5134, mysteriousStoneItem}[step] || itemStackAmount(output) != []uint32{10, 1, 10}[step] || saved.Inv != want || before != p.Char.Inv || saved.Gold != p.Char.Gold {
					t.Fatalf("wrong step %d output %+v powder %+v", step, output, saved.Inv[59])
				}
				w.applyCriticalCompletion(result)
				if p.Char.Inv != want || p.pendingComposition {
					t.Fatalf("wrong live state at %d", step)
				}
			}
		})
	}
}
