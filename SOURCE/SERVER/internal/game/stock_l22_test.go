package game

import (
	"testing"
	"time"
	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/staffcontent"
	"wydgo/internal/wire"
)

func TestL22ShopAndLessonIndex(t *testing.T) {
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/ItemEffect.h", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	npcs, err := data.LoadNPCs("../../data/npcs")
	if err != nil {
		t.Fatal(err)
	}
	ix := staffcontent.Build(npcs, nil, catalog, model.QuestFile{}, model.QuestZoneFile{}, [model.MaxCarry]int{}, 100, nil, time.Now())
	sales, lessons, other := 0, 0, 0
	for _, n := range npcs {
		if len(n.Vende) == 0 {
			continue
		}
		m, ok := ix.Mob(n.Name)
		if !ok {
			t.Fatal(n.Name)
		}
		kind, shop := shopTypeForMerchant(n.Score.Merchant)
		display := shopDisplayList(n.Vende, kind)
		if isCarbMasterNPC(&n) || isPremiumMerchant(&n) || kingdomForNPC(&n) != model.KingdomNeutral {
			shop = false
		}
		if !shop {
			other += len(m.Stock)
			if len(m.Sells)+len(m.Lessons) != 0 {
				t.Fatal(n.Name)
			}
			continue
		}
		rows := m.Sells
		if kind == wire.ShopSkill {
			rows = m.Lessons
			lessons += len(rows)
			if len(m.Sells) > 0 {
				t.Fatal(n.Name)
			}
		} else {
			sales += len(rows)
		}
		if len(rows) != countShopItems(display) {
			t.Fatalf("%s got %d, expected %d", n.Name, len(rows), countShopItems(display))
		}
		for _, r := range rows {
			if r.Slot >= len(display) || display[r.Slot].Index != r.ItemID {
				t.Fatal(n.Name, r)
			}
			it, _ := ix.Item(r.ItemID)
			refs := it.SoldBy
			if kind == wire.ShopSkill {
				refs = it.TaughtBy
			}
			found := 0
			for _, ref := range refs {
				if ref.NPC == n.Name && ref.Slot == r.Slot {
					found++
				}
			}
			if found != 1 {
				t.Fatal(r, found)
			}
		}
	}
	t.Logf("ordinary %d, lessons %d, authored only %d", sales, lessons, other)
	if lessons != 96 || other != 17 || sales == 0 {
		t.Fail()
	}
}

func TestL22MerchantAndSparseGridParity(t *testing.T) {
	for code := uint32(0); code < 65536; code++ {
		kind, enabled := shopTypeForMerchant(code)
		want := uint32(0)
		if code == 19 {
			want = wire.ShopSkill
		} else if code == 1 || code&15 == 3 {
			want = wire.ShopNormal
		}
		if kind != want || enabled != (want != 0) {
			t.Fatal(code, kind, want)
		}
	}
	for gaps := 1; gaps <= 64; gaps++ {
		stock := make([]model.Item, 64)
		var expected []model.Item
		for i := range stock {
			if (i+1)%gaps == 0 {
				continue
			}
			stock[i].Index = uint16(100 + i)
			if len(expected) < 27 {
				expected = append(expected, stock[i])
			}
		}
		for _, kind := range []uint32{wire.ShopNormal, wire.ShopSkill} {
			got := shopDisplayList(stock, kind)
			want := expected
			if kind == wire.ShopSkill {
				want = stock
			}
			if len(got) != len(want) {
				t.Fatal(gaps, kind, len(got))
			}
			for i := range got {
				if got[i].Index != want[i].Index {
					t.Fatal(i, gaps, kind)
				}
			}
		}
	}
}
