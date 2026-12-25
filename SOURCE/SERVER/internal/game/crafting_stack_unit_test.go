package game

import (
	"errors"
	"fmt"
	"testing"

	"wydgo/internal/model"
)

// stackCraftCase describes one accepted recipe. Fixed slots hold a target or a
// package, not a stack of materials.
type stackCraftCase struct {
	name   string
	fixed  map[int]bool
	output uint16
	setup  func(*World, *Player) combineRequest
	packet func(*Player, combineRequest) []byte
}

const stackCraftAmount = 5

func stackCraftCases() []stackCraftCase {
	var cases []stackCraftCase
	for _, success := range []bool{true, false} {
		cases = append(cases, stackCraftCase{name: fmt.Sprintf("Tiny/%t", success), fixed: map[int]bool{0: true, 1: true, 2: true},
			setup: func(w *World, p *Player) combineRequest {
				req, _ := configureCriticalTiny(w, p, true, success)
				return req
			},
			packet: func(p *Player, req combineRequest) []byte { return criticalTinyRequest(p.ID, req) }})
		for _, artisan := range criticalSimpleArtisans {
			fixed := map[int]bool{0: true, 1: true}
			if artisan == "Compositor" {
				fixed = map[int]bool{0: true, 2: true, 3: true, 4: true, 5: true}
			}
			cases = append(cases, stackCraftCase{name: fmt.Sprintf("%s/%t", artisan, success), fixed: fixed,
				setup: func(w *World, p *Player) combineRequest {
					req, _ := configureCriticalSimpleCraft(w, p, artisan, success)
					return req
				},
				packet: func(p *Player, req combineRequest) []byte { return criticalSimpleCraftRequest(p.ID, req, artisan) }})
		}
		roll, output := 1, uint16(3200)
		if !success {
			roll, output = 100, 0
		}
		cases = append(cases, stackCraftCase{name: fmt.Sprintf("Alquimia/%t", success), output: output,
			setup: func(w *World, p *Player) combineRequest {
				req, _ := configureCriticalSkillCraft(w, p, "Alquimia", roll)
				w.items[3200] = model.ItemDef{Index: 3200}
				return req
			},
			packet: func(p *Player, req combineRequest) []byte { return criticalSkillCraftRequest(p, req, "Alquimia") }})
	}
	for _, level := range []uint32{archLockLevel355, archLockLevel370} {
		cases = append(cases, stackCraftCase{name: fmt.Sprintf("Lindy/%d", level), fixed: map[int]bool{0: true, 1: true},
			setup: func(w *World, p *Player) combineRequest {
				req, _ := configureCriticalLindy(w, p, level)
				req.Items[7] = model.Item{}
				p.Char.Inv[int(req.Pos[7])] = model.Item{}
				return req
			},
			packet: criticalLindyRequest})
	}
	for _, tc := range advancedCraftCases() {
		fixed := map[int]bool{}
		if tc.name == "mystery" || tc.preferred == 2 {
			fixed[2] = true
		}
		output := tc.output
		if tc.roll > tc.chance {
			output = 0
		}
		cases = append(cases, stackCraftCase{name: tc.artisan + "/" + tc.name, fixed: fixed, output: output,
			setup: func(w *World, p *Player) combineRequest {
				req, _ := configureCriticalAdvanced(w, p, tc)
				return req
			},
			packet: func(p *Player, req combineRequest) []byte { return criticalAdvancedRequest(p, req, tc.artisan) }})
	}
	return cases
}

// stackCraftFixture stages five units in every material slot.
func stackCraftFixture(t *testing.T, tc stackCraftCase, critical bool) (*World, *Player, *criticalTestStore, *criticalPersistence, combineRequest, func()) {
	t.Helper()
	w, p, _, backend, queue, _, _, release := criticalTinyFixture(t, true, true)
	queue.store = &criticalPlayerBatchTestStore{&criticalStateTestStore{&criticalBatchTestStore{backend}}}
	req := tc.setup(w, p)
	for i := range req.Items {
		if req.Items[i].Index == 0 || tc.fixed[i] {
			continue
		}
		setItemAmount(&req.Items[i], stackCraftAmount)
		if itemStackAmount(req.Items[i]) != stackCraftAmount {
			t.Fatalf("slot %d holds no stack: %+v", i, req.Items[i])
		}
		p.Char.Inv[int(req.Pos[i])] = req.Items[i]
	}
	if !critical {
		w.criticalWrites = nil
	}
	return w, p, backend, queue, req, release
}

func TestCraftingSpendsOneUnitFromEachStack(t *testing.T) {
	for _, tc := range stackCraftCases() {
		for _, critical := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/critical-%t", tc.name, critical), func(t *testing.T) {
				w, p, backend, queue, req, release := stackCraftFixture(t, tc, critical)
				before := p.Char.Inv
				w.handle(command{s: p.Session, pkt: tc.packet(p, req)})
				if critical {
					awaitCriticalWrite(t, backend.entered)
					if p.Char.Inv != before {
						t.Fatal("the inventory changed before the commit")
					}
					release()
					awaitReadyCriticalResults(t, queue, 1)
					w.processCriticalCompletions(1)
				}
				for i, item := range req.Items {
					if item.Index == 0 || tc.fixed[i] {
						continue
					}
					want := item
					setItemStackAmount(&want, stackCraftAmount-1)
					if got := p.Char.Inv[int(req.Pos[i])]; got != want {
						t.Fatalf("material %d = %+v, want four units of the same stack %+v", i, got, want)
					}
				}
				for i, item := range req.Items {
					// Packages of ten units leave no remainder.
					if i < 3 && tc.fixed[i] && (item.Index == 3448 || item.Index == 413) && countInventoryItem(p.Char, item.Index) != 0 {
						if item.Index == 3448 || p.Char.Inv[int(req.Pos[i])].Index == 413 {
							t.Fatalf("package %d was not spent: %+v", i, p.Char.Inv[int(req.Pos[i])])
						}
					}
				}
				results, seen := 0, map[string]bool{}
				for _, item := range p.Char.Inv {
					if item.Index == 0 {
						continue
					}
					if item.UID != "" && seen[item.UID] {
						t.Fatalf("two items share the identity %q", item.UID)
					}
					seen[item.UID] = true
					if tc.output != 0 && item.Index == tc.output {
						results++
						if item.UID == "" {
							t.Fatal("the result has no identity")
						}
					}
				}
				if tc.output != 0 && results != 1 {
					t.Fatalf("found %d results of item %d, want one", results, tc.output)
				}
			})
		}
	}
}

// A result that needs a new slot must be refused before the roll and the cost.
func TestCraftingStackWithoutRoomKeepsEverything(t *testing.T) {
	for _, tc := range stackCraftCases() {
		if tc.output == 0 {
			continue
		}
		for _, critical := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/critical-%t", tc.name, critical), func(t *testing.T) {
				w, p, backend, _, req, _ := stackCraftFixture(t, tc, critical)
				if tc.name == "Ehre/mystery" {
					// Keep a powder remainder: an exhausted package releases its slot.
					setItemStackAmount(&req.Items[2], 11)
					p.Char.Inv[int(req.Pos[2])] = req.Items[2]
				}
				for slot := 0; slot < model.PlayerCarrySlots; slot++ {
					if p.Char.Inv[slot].Index == 0 {
						p.Char.Inv[slot] = model.Item{Index: 900, UID: fmt.Sprintf("filler-%d", slot)}
					}
				}
				before, gold := p.Char.Inv, p.Char.Gold
				w.rng = panicCraftRNG{}
				w.handle(command{s: p.Session, pkt: tc.packet(p, req)})
				if p.Char.Inv != before || p.Char.Gold != gold || p.pendingComposition || len(backend.entered) != 0 {
					t.Fatal("a full inventory changed the materials, the gold or the storage queue")
				}
			})
		}
	}
}

type panicCraftRNG struct{}

func (panicCraftRNG) Intn(int) int { panic("the recipe rolled before it reserved a slot") }

func TestCraftingStackSurvivesRejectedSave(t *testing.T) {
	for _, tc := range stackCraftCases() {
		for _, critical := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/critical-%t", tc.name, critical), func(t *testing.T) {
				w, p, backend, queue, req, release := stackCraftFixture(t, tc, critical)
				backend.failure = criticalCertifiedRejection(t)
				w.store = &craftStore{err: errors.New("injected save failure")}
				before, gold := p.Char.Inv, p.Char.Gold
				w.handle(command{s: p.Session, pkt: tc.packet(p, req)})
				if critical {
					awaitCriticalWrite(t, backend.entered)
					release()
					awaitReadyCriticalResults(t, queue, 1)
					w.processCriticalCompletions(1)
				}
				if p.Char.Inv != before || p.Char.Gold != gold {
					t.Fatal("a rejected save changed the stacks or the gold")
				}
			})
		}
	}
}

// The purified and refined items are targets. A stack of targets is refused.
func TestCraftingRefusesStackedTarget(t *testing.T) {
	for _, tc := range stackCraftCases() {
		if tc.name != "Ehre/purified-190-100" {
			continue
		}
		for _, critical := range []bool{false, true} {
			w, p, backend, _, req, _ := stackCraftFixture(t, tc, critical)
			setItemAmount(&req.Items[2], 2)
			p.Char.Inv[int(req.Pos[2])] = req.Items[2]
			before := p.Char.Inv
			w.handle(command{s: p.Session, pkt: tc.packet(p, req)})
			if p.Char.Inv != before || len(backend.entered) != 0 {
				t.Fatalf("critical=%t: a stack of targets was refined", critical)
			}
		}
		return
	}
	t.Fatal("the purification recipe is missing")
}

func TestEhreSpiritStoneSpendsOneUnit(t *testing.T) {
	request := func(targets byte) combineRequest {
		req := spiritStoneRequest(661, 662)
		setItemAmount(&req.Items[0], 3)
		setItemAmount(&req.Items[1], 2)
		if targets > 1 {
			req.Items[2].Eff[2], req.Items[2].Eff[3] = effectAmount, targets
		}
		return req
	}
	for _, targets := range []byte{1, 2} {
		w, p, session, st := newCraftWorld(t, "Ehre", map[uint16]model.ItemDef{633: {Index: 633}}, 0)
		req := request(targets)
		placeItems(p.Char, req.Items, req.Pos)
		before := p.Char.Inv
		w.rng = &advancedCraftRNG{roll: 50}
		plan, err := w.prepareAdvancedCraft(p, req, "Ehre")
		w.onCombineEhre(session, buildCombinePacket(req.Items, req.Pos))
		if targets > 1 {
			if err == nil || st.saves != 0 || p.Char.Inv != before {
				t.Fatalf("a stack of Spirit Stones was accepted: %v", err)
			}
			continue
		}
		if err != nil || st.saves != 1 {
			t.Fatalf("valid Spirit Stone craft: saves=%d %v", st.saves, err)
		}
		for path, inv := range map[string][model.MaxCarry]model.Item{"sync": p.Char.Inv, "critical": plan.account.Chars[p.CharSlot].Inv} {
			if itemStackAmount(inv[0]) != 2 || inv[0].Index != 661 || itemStackAmount(inv[1]) != 1 || inv[1].Index != 662 ||
				inv[2].Index != 633 || itemSanc(inv[2]) != 7 {
				t.Errorf("%s: %+v", path, inv[:3])
			}
		}
	}
}
