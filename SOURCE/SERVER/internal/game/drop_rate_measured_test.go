package game

import (
	"fmt"
	"math"
	"math/rand"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/staffcontent"
	"wydgo/internal/wire"
)

// The drop list and the kill loot must agree on the shipped data. The test
// counts real loot plans, so a hidden multiplier in either path fails here.
func TestShippedDropListMatchesMeasuredLoot(t *testing.T) {
	const kills = 200_000
	defs, _ := officialNPCDataset(t)
	catalog, _ := fairyDustCatalog(t)
	rates, err := data.LoadDropRates("../../data/content/droprate.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		oneIn    int // native 7.59 rate of carry slot 0
		dropRate uint32
		slot0    int // rate of slot 0 with drop_rate
	}{
		{"Gremlin", 270, 100, 270},
		{"Gremlin", 270, 200, 135},
		{"Gremlin", 270, 50, 540},
		{"Lobo", 360, 100, 360},
		{"Troll_Insano", 720, 400, 180},
	} {
		t.Run(fmt.Sprintf("%s_%d", tc.name, tc.dropRate), func(t *testing.T) {
			def := *defs[tc.name]
			p, _ := networkedTestPlayer(1, "Hunter", 2100, 2100)
			w := worldWithNetworkedPlayers(p)
			w.items, w.npcs, w.dropRates = catalog.Items, []model.NPCDef{def}, rates
			w.npcDefinitionState = &npcDefinitionRuntime{spawned: map[string]bool{def.Name: true}}
			w.rng = rand.New(rand.NewSource(1))
			if rate, _ := w.dropRateForSlot(0, int(def.Score.Level)); rate != tc.oneIn {
				t.Errorf("slot 0 drops one in %d, want one in %d", rate, tc.oneIn)
			}
			w.gameplay.DropRatePercent = tc.dropRate
			if rate := model.ScaleDropRate(tc.oneIn, w.totalDropPercent(w.dropBonusFor(p))); rate != tc.slot0 {
				t.Errorf("drop_rate=%d gives one in %d for slot 0, want one in %d", tc.dropRate, rate, tc.slot0)
			}
			index := staffcontent.Build(w.npcs, nil, catalog, model.QuestFile{}, model.QuestZoneFile{}, rates, int(tc.dropRate), nil, time.Now())
			if mob, ok := index.Mob(def.Name); !ok || len(mob.Drops) == 0 {
				t.Error("the staff index has no drops")
			} else {
				for _, drop := range mob.Drops {
					if drop.Slot == 0 && drop.OneIn != tc.slot0 {
						t.Errorf("staff index shows one in %d, want one in %d", drop.OneIn, tc.slot0)
					}
				}
			}
			expected := map[uint16]float64{}
			for _, row := range w.buildDropListIndex() {
				expected[row.item] = float64(dropListChance(row, w.totalDropPercent(w.dropBonusFor(p)))) / wire.DropListChanceScale
			}
			measured, total := map[uint16]int{}, 0
			for range kills {
				clear(p.Char.Inv[:])
				seen := map[uint16]bool{}
				for _, drop := range w.planMobDrops(p, &Mob{Def: &def}) {
					total++
					if !seen[drop.item.Index] {
						seen[drop.item.Index] = true
						measured[drop.item.Index]++
					}
				}
			}
			for item := range measured {
				if _, ok := expected[item]; !ok {
					t.Errorf("item %d drops but is not in the list", item)
				}
			}
			for item, chance := range expected {
				got := float64(measured[item]) / kills
				if margin := 6 * math.Sqrt(chance*(1-chance)/kills); math.Abs(got-chance) > margin {
					t.Errorf("item %d: measured %.4f%%, listed %.4f%%", item, 100*got, 100*chance)
				}
			}
			t.Logf("%d kills gave %.2f items for each 10 kills", kills, float64(total)*10/kills)
		})
	}
}

func TestDropRateAddsToThePlayerBonus(t *testing.T) {
	w := &World{}
	if got := w.totalDropPercent(32); got != 132 {
		t.Fatalf("the default gives %d%%, want 132%%", got)
	}
	w.gameplay.DropRatePercent = 200
	if got := w.totalDropPercent(32); got != 232 {
		t.Fatalf("drop_rate=200 and a +32%% bonus give %d%%, want 232%%", got)
	}
	if got := model.ScaleDropRate(1, 50); got != 1 {
		t.Fatalf("a drop on every kill became one in %d", got)
	}
}
