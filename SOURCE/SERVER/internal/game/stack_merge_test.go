package game

import (
	"bytes"
	"errors"
	"fmt"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func testMergeStack(uid string, amount byte) model.Item {
	return model.Item{Index: 412, UID: uid, Eff: [6]byte{effectAmount, amount, 2, 7}}
}

func TestStackMergeConservesEveryByteQuantity(t *testing.T) {
	for targetAmount := 1; targetAmount <= 255; targetAmount++ {
		for originAmount := 1; originAmount <= 255; originAmount++ {
			target := testMergeStack("target", byte(targetAmount))
			origin := testMergeStack("origin", byte(originAmount))
			gotTarget, gotOrigin, ok := mergeStackItems(target, origin)
			remaining := 0
			if gotOrigin.Index != 0 {
				remaining = int(itemStackAmount(gotOrigin))
				if gotOrigin.UID != origin.UID {
					t.Fatal("residual stack lost its identity")
				}
			} else if gotOrigin != (model.Item{}) {
				t.Fatal("consumed stack retained instance data")
			}
			if !ok || gotTarget.UID != target.UID || int(itemStackAmount(gotTarget)) != min(255, targetAmount+originAmount) ||
				int(itemStackAmount(gotTarget))+remaining != targetAmount+originAmount || !bytes.Equal(gotTarget.Eff[2:], target.Eff[2:]) {
				t.Fatalf("merge %d + %d lost quantity, effects or identity", targetAmount, originAmount)
			}
		}
	}
}

func TestStackMergeRejectsIncompatibleInstances(t *testing.T) {
	for _, mode := range []string{"index", "empty", "mount", "zero", "missing-amount", "duplicate-amount", "effect", "duplicate-effect", "empty-effect-data", "activation", "expiry", "same-uid"} {
		t.Run(mode, func(t *testing.T) {
			target, origin := testMergeStack("target", 20), testMergeStack("origin", 30)
			switch mode {
			case "index":
				origin.Index++
			case "empty":
				origin.Index = 0
			case "mount":
				target.Index, origin.Index = 2330, 2330
			case "zero":
				origin.Eff[1] = 0
			case "missing-amount":
				origin.Eff[0] = 3
			case "duplicate-amount":
				origin.Eff[4], origin.Eff[5] = effectAmount, 4
			case "effect":
				origin.Eff[3]++
			case "duplicate-effect":
				origin.Eff[4], origin.Eff[5] = 2, 7
			case "empty-effect-data":
				origin.Eff[5] = 7
			case "activation":
				origin.ActivatedUnix = 100
			case "expiry":
				origin.ExpiresUnix = 200
			case "same-uid":
				origin.UID = target.UID
			}
			gotTarget, gotOrigin, ok := mergeStackItems(target, origin)
			if ok || gotTarget != target || gotOrigin != origin {
				t.Fatal("incompatible merge changed authoritative instances")
			}
		})
	}
	for pair := 0; pair < 3; pair++ {
		target, origin := testMergeStack("target", 20), testMergeStack("origin", 30)
		origin.Eff = [6]byte{}
		origin.Eff[pair*2], origin.Eff[pair*2+1] = effectAmount, 30
		other := (pair + 1) % 3
		origin.Eff[other*2], origin.Eff[other*2+1] = 2, 7
		got, empty, ok := mergeStackItems(target, origin)
		if !ok || itemStackAmount(got) != 50 || empty != (model.Item{}) {
			t.Fatal("effect ordering must not prevent equivalent stacks from merging")
		}
	}
}

func TestStackMergeAcceptsUnmarkedSingletons(t *testing.T) {
	const root = "../../data/"
	catalog, err := data.LoadCatalog(root+"catalog/itemlist.csv", root+"catalog/Itemname.csv", root+"catalog/ItemEffect.h", root+"catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	w := &World{items: catalog.Items}
	for _, id := range []uint16{400, 405, 409, 411, 412, 413, 419, 410, 473, 699, 3210, 3220, 3324, 3325, 3330, 4139, 4141, 4900, 4904, 5110, 5133, 2390, 2441, 3322, 3323, 4016, 4017, 4018, 4019, 4020, 4021, 4022, 4023, 4024, 4025, 4117} {
		target := model.Item{Index: id, UID: "target"}
		origin := model.Item{Index: id, UID: "origin"}
		want := target
		want.Eff = [6]byte{effectAmount, 2}
		if merged, rest, ok := w.mergeInventoryStackItems(target, origin); !ok || merged != want || rest != (model.Item{}) {
			t.Fatalf("item %d: unmarked pair did not become two units: %+v, %+v", id, merged, rest)
		}
	}
	pack := model.Item{Index: 4016, UID: "pack", Eff: [6]byte{effectAmount, 59, 111, 1}}
	unit := model.Item{Index: 4016, UID: "unit", Eff: [6]byte{111, 1}}
	for _, pair := range [][2]model.Item{{pack, unit}, {unit, pack}} {
		merged, rest, ok := w.mergeInventoryStackItems(pair[0], pair[1])
		if !ok || merged.UID != pair[0].UID || itemStackAmount(merged) != 60 || !merged.HasNoTradeEffect() || rest != (model.Item{}) {
			t.Fatalf("59 + 1 lost quantity, binding, or target identity: %+v, %+v", merged, rest)
		}
	}
	pack.Eff[1] = 255
	if target, origin, ok := w.mergeInventoryStackItems(pack, unit); !ok || target != pack || origin != unit {
		t.Fatal("full target changed the unmarked origin")
	}
}

func TestStackMergeRejectsIneligibleSingletons(t *testing.T) {
	w := &World{}
	unit := model.Item{Index: 4017, UID: "target"}
	other := model.Item{Index: 4017, UID: "origin"}
	equipment := model.Item{Index: 100}
	mount := model.Item{Index: 2330}
	filled := [6]byte{41, 2, 42, 3, 43, 4}
	for _, tc := range []struct {
		name           string
		target, origin model.Item
	}{
		{"equipment", equipment, equipment},
		{"mount HP", mount, model.Item{Index: 2330, Eff: [6]byte{effectAmount, 2}}},
		{"different grade", unit, model.Item{Index: 4016}},
		{"binding", unit, model.Item{Index: 4017, Eff: [6]byte{111, 1}}},
		{"duplicate UID", unit, unit},
		{"zero quantity", unit, model.Item{Index: 4017, Eff: [6]byte{effectAmount, 0}}},
		{"no free effect slot", model.Item{Index: 4017, Eff: filled}, model.Item{Index: 4017, Eff: filled}},
		{"malformed effect", unit, model.Item{Index: 4017, Eff: [6]byte{0, 1}}},
		{"expiry", model.Item{Index: 4017, ExpiresUnix: 200}, other},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if target, origin, ok := w.mergeInventoryStackItems(tc.target, tc.origin); ok || target != tc.target || origin != tc.origin {
				t.Fatal("incompatible merge changed either cell")
			}
		})
	}
}

func TestStackMergeOutsideListMovesItemsWithoutMerging(t *testing.T) {
	for _, index := range []uint16{100, 399, 414, 3221, 4015, 4082, 4905, 5109, 5134, 4116, 5752, 6000, 6015} {
		w := &World{}
		for _, amounts := range [][2]byte{{0, 0}, {1, 0}, {0, 2}, {1, 2}} {
			target := model.Item{Index: index, UID: "target"}
			origin := model.Item{Index: index, UID: "origin"}
			if amounts[0] != 0 {
				target.Eff = [6]byte{effectAmount, amounts[0]}
			}
			if amounts[1] != 0 {
				origin.Eff = [6]byte{effectAmount, amounts[1]}
			}
			if gotTarget, gotOrigin, merged := w.mergeInventoryStackItems(target, origin); merged || gotTarget != target || gotOrigin != origin {
				t.Fatalf("item %d gained stack permission from amounts %v", index, amounts)
			}
		}
	}

	w, p, _, backend, queue, release := criticalCargoFixture(t)
	target := model.Item{Index: 100, UID: "target", Eff: [6]byte{effectAmount, 1}}
	origin := model.Item{Index: 100, UID: "origin", Eff: [6]byte{effectAmount, 2}}
	p.Char.Inv[3], p.Account.Cargo[7] = target, origin
	w.onSwapItem(p.Session, criticalCargoSwapRequest(p, placeInv, 3, placeStorage, 7))
	write := awaitCriticalWrite(t, backend.entered)
	if write.accounts[0].Chars[p.CharSlot].Inv[3] != origin || write.accounts[0].Cargo[7] != target {
		t.Fatal("storage move combined equipment instead of swapping the two instances")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	if p.Char.Inv[3] != origin || p.Account.Cargo[7] != target {
		t.Fatal("storage move lost an instance after commit")
	}
}

func TestStackMergeCriticalLifecycleAndNativePublication(t *testing.T) {
	for _, places := range [][2]byte{{placeInv, placeInv}, {placeInv, placeStorage}, {placeStorage, placeInv}, {placeStorage, placeStorage}} {
		for _, mode := range []string{"whole", "partial", "unmarked"} {
			for _, outcome := range []string{"commit", "rejected", "unknown"} {
				t.Run(fmt.Sprintf("%d-%d/%s/%s", places[0], places[1], mode, outcome), func(t *testing.T) {
					w, p, fallback, backend, queue, release := criticalCargoFixture(t)
					if outcome == "rejected" {
						backend.failure = criticalCertifiedRejection(t)
					}
					if outcome == "unknown" {
						backend.failure = errors.New("injected uncertain merge")
					}
					st, dt := places[0], places[1]
					target, origin := playerSlotOf(p, st, 3), playerSlotOf(p, dt, 7)
					*target, *origin = testMergeStack("target", 20), testMergeStack("origin", 30)
					if mode == "partial" {
						target.Eff[1] = 250
					}
					wantTarget, wantOrigin, _ := mergeStackItems(*target, *origin)
					if mode == "unmarked" {
						*target = model.Item{Index: 4017, UID: "target"}
						*origin = model.Item{Index: 4017, UID: "origin"}
						wantTarget, wantOrigin = *target, model.Item{}
						wantTarget.Eff = [6]byte{effectAmount, 2}
					}
					before := accountStateSnapshot(p.Account)
					request := criticalCargoSwapRequest(p, st, 3, dt, 7)
					w.onSwapItem(p.Session, request)
					write := awaitCriticalWrite(t, backend.entered)
					proposal := &Player{Account: write.accounts[0], Char: &write.accounts[0].Chars[p.CharSlot]}
					if *playerSlotOf(proposal, st, 3) != wantTarget || *playerSlotOf(proposal, dt, 7) != wantOrigin {
						t.Fatal("durable merge proposal differs from the intended cells")
					}
					for _, completed := range []bool{false, true} {
						if completed {
							release()
							awaitReadyCriticalResults(t, queue, 1)
						}
						w.onSwapItem(p.Session, request)
						assertCriticalCargoUnchanged(t, p, before, fallback)
						if p.Session.QueuedPacketsForTest() != 0 || len(queue.pending) != 1 || len(backend.entered) != 0 {
							t.Fatal("pending merge was published, duplicated or saved inline")
						}
					}
					w.processCriticalCompletions(1)
					if outcome != "commit" {
						assertCriticalCargoUnchanged(t, p, before, fallback)
						for {
							packet, ok := p.Session.DequeuePacketForTest()
							if !ok {
								break
							}
							if !wire.Decrypt(packet) {
								t.Fatal("invalid packet")
							}
							if wire.ParseHeader(packet).Type == wire.OpSwapItem {
								t.Fatal("uncommitted merge was acknowledged")
							}
						}
						if outcome == "unknown" && (!p.PersistencePoisoned || !w.criticalPlayerReserved(p)) {
							t.Fatal("unknown merge lost its fence")
						}
						if outcome == "rejected" && (p.PersistencePoisoned || w.criticalPlayerReserved(p)) {
							t.Fatal("certified rejection retained a false poison/fence")
						}
						return
					}
					if *target != wantTarget || *origin != wantOrigin || w.criticalPlayerReserved(p) || fallback.saves != 0 {
						t.Fatal("committed merge did not install the proposal")
					}
					assertCriticalPickupPacket(t, p, wire.SwapItem(p.ID, st, 3, dt, 7, 1102))
					assertCriticalPickupPacket(t, p, wire.SendItem(p.ID, st, 3, wantTarget))
					assertCriticalPickupPacket(t, p, wire.SendItem(p.ID, dt, 7, wantOrigin))
					if p.Session.QueuedPacketsForTest() != 0 {
						t.Fatal("unexpected merge publication")
					}
				})
			}
		}
	}
}

func TestStackMergeFullTargetAndMissingCoordinatorDoNotSwapOrSave(t *testing.T) {
	for _, mode := range []string{"full", "no-coordinator", "no-warehouse-access", "same-slot"} {
		t.Run(mode, func(t *testing.T) {
			w, p, fallback, _, queue, _ := criticalCargoFixture(t)
			p.Char.Inv[3], p.Char.Inv[7] = testMergeStack("target", 20), testMergeStack("origin", 30)
			request := criticalCargoSwapRequest(p, placeInv, 3, placeInv, 7)
			switch mode {
			case "full":
				p.Char.Inv[3].Eff[1] = 255
			case "no-coordinator":
				w.criticalWrites = nil
			case "no-warehouse-access":
				p.Account.Cargo[7] = p.Char.Inv[7]
				request[14] = placeStorage
				p.CargoNPC = 0
				delete(p.Visible, 1102)
			case "same-slot":
				request[15] = 3
			}
			before := accountStateSnapshot(p.Account)
			w.onSwapItem(p.Session, request)
			assertCriticalCargoUnchanged(t, p, before, fallback)
			if len(queue.pending) != 0 {
				t.Fatal("non-mutating/rejected merge entered persistence")
			}
			if mode == "full" {
				assertCriticalPickupPacket(t, p, wire.SwapItem(p.ID, placeInv, 3, placeInv, 7, 1102))
				assertCriticalPickupPacket(t, p, wire.SendItem(p.ID, placeInv, 3, p.Char.Inv[3]))
				assertCriticalPickupPacket(t, p, wire.SendItem(p.ID, placeInv, 7, p.Char.Inv[7]))
			}
		})
	}
}
