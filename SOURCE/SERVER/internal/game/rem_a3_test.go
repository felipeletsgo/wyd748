package game

import (
	"reflect"
	"testing"

	"wydgo/internal/model"
)

func TestRemA3JeffiMixedBatchTimedTargetAndLaterRelease(t *testing.T) {
	t.Run("mixed batch succeeds using slots freed by later conversion while preserving timed and effected targets", func(t *testing.T) {
		w, p, st, packet := circleServiceFixture(t, "Jeffi")
		w.rng = fixedRNG{value: 0} // variant 0, family 3390

		// Fill all 60 carry slots so group 1 (419->412) has a net -1 slot deficit
		// that is only satisfied because group 3 (3327->3390) releases 3 slots.
		for slot := 0; slot < circleCarrySlots; slot++ {
			p.Char.Inv[slot] = circleTestItem(500, 1)
		}
		p.Char.Inv[0] = circleTestItem(419, 125) // outputs 12 of 412, remainder 5 of 419
		timedTarget := model.Item{Index: 412, UID: "rem-a3-timed-412", ExpiresUnix: 1700000000}
		effectedTarget := model.Item{Index: 412, UID: "rem-a3-eff-412", Eff: [6]byte{43, 2}}
		capTarget := model.Item{Index: 412, UID: "rem-a3-cap-412", Eff: [6]byte{0, 0, effectAmount, 119}}
		p.Char.Inv[1] = timedTarget
		p.Char.Inv[2] = effectedTarget
		p.Char.Inv[3] = capTarget

		p.Char.Inv[4] = circleTestItem(420, 25) // outputs 2 of 413, remainder 5 of 420
		singleton413 := model.Item{Index: 413, UID: "rem-a3-singleton-413"}
		p.Char.Inv[5] = singleton413

		p.Char.Inv[6] = circleTestItem(3327, 1)
		p.Char.Inv[7] = circleTestItem(3327, 1)
		p.Char.Inv[8] = circleTestItem(3327, 2) // total 4 -> outputs 1 of 3390, remainder 1 of 3327
		singleton3390 := model.Item{Index: 3390, UID: "rem-a3-singleton-3390"}
		p.Char.Inv[9] = singleton3390

		hidden := circleTestItem(419, 30)
		p.Char.Inv[60] = hidden

		w.onUseNPC(p.Session, packet)
		settleWrites(w)

		for index, want := range map[uint16]uint32{
			412:  133, // 1 timed + 1 effected + 119 existing + 12 earned
			419:  5,
			413:  3, // 1 singleton + 2 earned
			420:  5,
			3390: 2, // 1 singleton + 1 earned
			3327: 1,
		} {
			if got := countCarryItem(&p.Char.Inv, index); got != want {
				t.Fatalf("item %d carry quantity=%d want=%d", index, got, want)
			}
		}
		if p.Char.Inv[1] != timedTarget {
			t.Fatalf("timed target mutated: got=%+v want=%+v", p.Char.Inv[1], timedTarget)
		}
		if p.Char.Inv[2] != effectedTarget {
			t.Fatalf("effected target mutated: got=%+v want=%+v", p.Char.Inv[2], effectedTarget)
		}
		if p.Char.Inv[3].UID != capTarget.UID || p.Char.Inv[3].Eff != [6]byte{0, 0, effectAmount, 120} {
			t.Fatalf("capped target lost identity or slot placement: %+v", p.Char.Inv[3])
		}
		if p.Char.Inv[5].UID != singleton413.UID || itemStackAmount(p.Char.Inv[5]) != 3 {
			t.Fatalf("singleton 413 did not materialize and increment in place: %+v", p.Char.Inv[5])
		}
		if _, amt, ok := stackSignature(p.Char.Inv[5]); !ok || amt != 3 {
			t.Fatalf("singleton 413 signature invalid after increment: %+v", p.Char.Inv[5])
		}
		if p.Char.Inv[9].UID != singleton3390.UID || itemStackAmount(p.Char.Inv[9]) != 2 {
			t.Fatalf("singleton 3390 did not materialize and increment in place: %+v", p.Char.Inv[9])
		}
		if _, amt, ok := stackSignature(p.Char.Inv[9]); !ok || amt != 2 {
			t.Fatalf("singleton 3390 signature invalid after increment: %+v", p.Char.Inv[9])
		}
		if p.Char.Inv[60] != hidden {
			t.Fatalf("hidden slot 60 modified: got=%+v want=%+v", p.Char.Inv[60], hidden)
		}
		for slot, item := range p.Char.Inv[:circleCarrySlots] {
			if item.Index != 0 && (item.UID == "" || itemStackAmount(item) > circleStackLimit) {
				t.Fatalf("invalid carry item at slot %d: %+v", slot, item)
			}
		}
		if p.Char.Gold != 9_000_000 || st.saves != 1 {
			t.Fatalf("expected single fee and save: gold=%d saves=%d", p.Char.Gold, st.saves)
		}
	})

	t.Run("mixed batch true capacity deficit rejects atomically", func(t *testing.T) {
		w, p, st, packet := circleServiceFixture(t, "Jeffi")
		w.rng = fixedRNG{value: 0}
		for slot := 0; slot < circleCarrySlots; slot++ {
			p.Char.Inv[slot] = circleTestItem(500, 1)
		}
		// 5 consumed slots released, 6 output+remainder slots needed -> true deficit of 1.
		p.Char.Inv[0] = circleTestItem(419, 11)
		p.Char.Inv[1] = circleTestItem(420, 11)
		p.Char.Inv[2] = circleTestItem(3327, 1)
		p.Char.Inv[3] = circleTestItem(3327, 1)
		p.Char.Inv[4] = circleTestItem(3327, 2)
		p.Char.Inv[60] = circleTestItem(419, 20)

		before := accountStateSnapshot(p.Account)
		w.onUseNPC(p.Session, packet)
		if !reflect.DeepEqual(before, accountStateSnapshot(p.Account)) || p.Char.Gold != 10_000_000 || st.saves != 0 {
			t.Fatalf("true capacity deficit mutated state or charged gold: gold=%d saves=%d", p.Char.Gold, st.saves)
		}
	})
}

func TestRemA3JeffiConsecutiveBatchesAllEightTargets(t *testing.T) {
	t.Run("all eight targets conserve singleton increment and cap overflow across consecutive batches", func(t *testing.T) {
		cases := []struct {
			source uint16
			target uint16
			ratio  uint16
		}{
			{419, 412, 10},
			{420, 413, 10},
			{3327, 3324, 3},
			{3327, 3325, 3},
			{3327, 3326, 3},
			{3327, 3390, 3},
			{3327, 3391, 3},
			{3327, 3392, 3},
		}
		for _, tc := range cases {
			var inv [64]model.Item
			inv[0] = circleTestItem(tc.source, byte(tc.ratio))
			if !planJeffiConversions(&inv, [][3]uint16{{tc.source, tc.target, tc.ratio}}) {
				t.Fatalf("target %d batch 1 failed", tc.target)
			}
			firstSlot := -1
			for slot := 0; slot < circleCarrySlots; slot++ {
				if inv[slot].Index == tc.target {
					firstSlot = slot
					break
				}
			}
			if firstSlot < 0 || itemStackAmount(inv[firstSlot]) != 1 || inv[firstSlot].UID == "" {
				t.Fatalf("target %d batch 1 did not create materialized singleton: %+v", tc.target, inv[:4])
			}
			firstUID := inv[firstSlot].UID

			// Batch 2 earns 121 units: +119 into the batch-1 singleton (hitting 120) and +2 overflow.
			need := uint32(121) * uint32(tc.ratio)
			for slot := 0; slot < circleCarrySlots && need > 0; slot++ {
				if inv[slot].Index != 0 {
					continue
				}
				chunk := min(need, uint32(200))
				inv[slot] = circleTestItem(tc.source, byte(chunk))
				need -= chunk
			}
			if !planJeffiConversions(&inv, [][3]uint16{{tc.source, tc.target, tc.ratio}}) {
				t.Fatalf("target %d batch 2 failed", tc.target)
			}
			if got := countCarryItem(&inv, tc.target); got != 122 {
				t.Fatalf("target %d conserved quantity=%d want=122", tc.target, got)
			}
			if inv[firstSlot].UID != firstUID || itemStackAmount(inv[firstSlot]) != circleStackLimit {
				t.Fatalf("target %d batch-1 singleton lost UID or failed cap fill: %+v", tc.target, inv[firstSlot])
			}
			if _, amt, ok := stackSignature(inv[firstSlot]); !ok || amt != circleStackLimit {
				t.Fatalf("target %d batch-1 singleton signature invalid after cap fill: %+v", tc.target, inv[firstSlot])
			}
			if got := countCarryItem(&inv, tc.source); got != 0 {
				t.Fatalf("target %d left unexpected source quantity=%d", tc.target, got)
			}
		}
	})
}
