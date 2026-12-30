package game

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestNPCMountStockBootAndLivePreparation(t *testing.T) {
	for _, index := range []uint16{2330, 2360} {
		w := inlineWorld(&World{rng: fixedRNG{value: 7}, npcs: []model.NPCDef{{Vende: []model.Item{{Index: index}, {Index: 411}}}}})
		w.initShopMounts()
		boot := w.npcs[0].Vende[0]
		live := model.NPCDef{Vende: []model.Item{{Index: index}, {Index: 411}}}
		w.prepareNPCShopMounts(&live)
		if live.Vende[0] != boot || boot.MountHP() == 0 || boot.MountLongev() != 17 || boot.MountFood() == 0 {
			t.Fatalf("mount %d differs between boot and live preparation: %+v %+v", index, boot, live.Vende[0])
		}
		live.Vende[0].SetMountHP(1234)
		live.Vende[0].SetMountLevel(5)
		live.Vende[0].SetMountFood(12)
		live.Vende[0].SetMountLongev(24)
		before := append([]model.Item(nil), live.Vende...)
		w.prepareNPCShopMounts(&live)
		w.prepareNPCShopMounts(&live)
		if !reflect.DeepEqual(live.Vende, before) {
			t.Fatal("repeated preparation changed explicit mount state or ordinary stock")
		}
		live.Vende[0].SetMountHP(0)
		before = append([]model.Item(nil), live.Vende...)
		w.prepareNPCShopMounts(&live)
		if !reflect.DeepEqual(live.Vende, before) {
			t.Fatal("explicit dead mount was resurrected")
		}
	}
}

func TestNPCLiveMountEditWhilePurchasePersists(t *testing.T) {
	w, p, _, shop, backend, queue, release := criticalShopFixture(t, "buy")
	w.items[2360] = model.ItemDef{Index: 2360, Price: 1000}
	shop.Def.Vende = []model.Item{{Index: 2360}}
	w.rng = fixedRNG{value: 7}
	w.prepareNPCShopMounts(shop.Def)
	original := shop.Def.Vende[0]
	w.fixtureQuote(p, shop)
	w.handle(command{s: p.Session, pkt: fixtureBuy(shop.ID, original, p.shopQuote.prices[0])})
	write := awaitCriticalWrite(t, backend.entered)
	w.invalidateNPCShopWindows(shop.Def.Name)
	shop.Def.Vende = []model.Item{{Index: 411}}
	if !w.deferCriticalCommand(command{s: p.Session, pkt: useNPCPacket(shop.ID)}) {
		t.Fatal("merchant reopen bypassed purchase reservation")
	}
	release()
	awaitReadyCriticalResults(t, queue, 1)
	w.processCriticalCompletions(1)
	purchased := p.Char.Inv[1]
	if purchased != write.accounts[0].Chars[p.CharSlot].Inv[1] || purchased.Index != 2360 || purchased.MountHP() != original.MountHP() || purchased.MountLongev() != original.MountLongev() || purchased.MountFood() != original.MountFood() || p.Char.Gold != 9000 {
		t.Fatal("concurrent edit changed the admitted mount purchase")
	}
}

func TestNPCLiveMountStockCriticalPurchase(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "committed", true: "uncertain"}[failure], func(t *testing.T) {
			w, p, fallback, shop, backend, queue, release := criticalShopFixture(t, "buy")
			defs, err := data.LoadNPCs("../../data/npcs/Aki.json")
			if err != nil {
				t.Fatal(err)
			}
			catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
			if err != nil {
				t.Fatal(err)
			}
			defs[0].Vende = []model.Item{{Index: 2360}}
			w.npcs, w.items, w.channel, w.rng = defs, catalog.Items, 1, fixedRNG{value: 7}
			raw, _ := json.Marshal(defs[0])
			w.npcDefinitionState = &npcDefinitionRuntime{source: map[string]json.RawMessage{"Aki": raw}, active: map[string]bool{"Aki": true}, versions: map[string]uint32{"Aki": 1}}
			shop.Def = &w.npcs[0]
			w.initShopMounts()
			// The database retains the zero-state blueprint. Even an unrelated
			// attribute edit must prepare it before replacing live stock.
			var edited model.NPCDef
			if err := json.Unmarshal(raw, &edited); err != nil {
				t.Fatal(err)
			}
			edited.ExpReward++
			next, _ := json.Marshal(edited)
			entry := store.NPCDefinitionRecord{Channel: 1, Name: "Aki", Version: 2, Definition: next}
			w.installNPCDefinitionChanges([]store.NPCDefinitionRecord{entry})
			prepared := w.npcs[0].Vende[0]
			if w.npcDefinitionState.versions["Aki"] != 2 || prepared.MountHP() == 0 || prepared.MountLongev() == 0 || prepared.MountFood() == 0 {
				t.Fatal("live revision installed a dead mount")
			}
			w.installNPCDefinitionChanges([]store.NPCDefinitionRecord{entry})
			if w.npcs[0].Vende[0] != prepared {
				t.Fatal("revision replay changed stock")
			}
			p.Char.Gold = 100000
			w.onUseNPC(p.Session, useNPCPacket(shop.ID))
			drainPackets(p)
			if failure {
				backend.failure = errors.New("commit acknowledgement lost")
			}
			before := accountStateSnapshot(p.Account)
			w.fixtureQuote(p, shop)
			w.onQuotedBuy(p.Session, fixtureBuy(shop.ID, prepared, p.shopQuote.prices[0]))
			proposal := awaitCriticalWrite(t, backend.entered)
			item := proposal.accounts[0].Chars[p.CharSlot].Inv[1]
			if item.Index != 2360 || item.MountHP() != prepared.MountHP() || item.MountFood() != prepared.MountFood() || item.MountLongev() != prepared.MountLongev() {
				t.Fatal("purchase proposal lost prepared mount state")
			}
			if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
				t.Fatal("purchase mutated account before persistence")
			}
			release()
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			if failure {
				if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || !p.PersistencePoisoned || p.Session.QueuedPacketsForTest() != 0 {
					t.Fatal("uncertain purchase changed or published economy")
				}
			} else if p.Char.Inv[1] != item || p.Char.Gold != proposal.accounts[0].Chars[p.CharSlot].Gold || fallback.saves != 0 {
				t.Fatal("committed purchase differs from prepared stock")
			}
		})
	}
}

func TestL5StockBlueprintIdentity(t *testing.T) {
	w := inlineWorld(&World{rng: fixedRNG{value: 2}})
	base := model.NPCDef{Vende: []model.Item{{Index: 2360}}}
	w.prepareNPCShopMounts(&base)
	old := base.Vende[0]
	w.rng = fixedRNG{value: 9}
	next := model.NPCDef{Vende: []model.Item{{Index: 2360}}}
	w.prepareShopRevision(&base, &next)
	if next.Vende[0] != old {
		t.Fatal("unchanged blueprint rerolled")
	}
	base = next
	explicit := model.NPCDef{Vende: []model.Item{old}}
	w.prepareShopRevision(&base, &explicit)
	base = explicit
	reset := model.NPCDef{Vende: []model.Item{{Index: 2360}}}
	w.prepareShopRevision(&base, &reset)
	if reset.Vende[0].MountLongev() != 19 {
		t.Fatal("explicit stock treated as a default")
	}
}

func TestL5StockRevisionPublication(t *testing.T) {
	defs, err := data.LoadNPCs("../../data/npcs/Aki.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	w := newZoneTestWorld()
	p := addZonePlayer(w, 1, 2200, 2200, 500)
	defs[0].Vende = []model.Item{{Index: 2360}}
	w.npcs, w.items, w.channel, w.rng = defs, catalog.Items, 1, fixedRNG{value: 1}
	raw, _ := json.Marshal(defs[0])
	w.npcDefinitionState = &npcDefinitionRuntime{source: map[string]json.RawMessage{"Aki": raw}, active: map[string]bool{"Aki": true}, versions: map[string]uint32{"Aki": 1}}
	w.initShopMounts()
	m := &Mob{ID: 1101, Def: &w.npcs[0], X: 2201, Y: 2201, HP: defs[0].Score.MaxHP}
	w.registerMobSpatial(m)
	p.ShopNPC = m.ID
	p.show(m.ID)
	edit := func(version, hp uint32) store.NPCDefinitionRecord {
		var def model.NPCDef
		if err := json.Unmarshal(raw, &def); err != nil {
			t.Fatal(err)
		}
		def.ExpReward++
		def.Score.MaxHP, def.Score.CurHP = hp, hp
		body, _ := json.Marshal(def)
		return store.NPCDefinitionRecord{Channel: 1, Name: "Aki", Version: version, Definition: body}
	}
	w.rng = fixedRNG{value: 8}
	original := m.HP
	w.installNPCDefinitionChanges([]store.NPCDefinitionRecord{edit(2, original)})
	if p.ShopNPC != m.ID || p.Session.QueuedPacketsForTest() != 0 || w.npcDefinitionState.versions["Aki"] != 2 {
		t.Fatal("metadata changed stock or visual")
	}
	w.installNPCDefinitionChanges([]store.NPCDefinitionRecord{edit(3, original-2), edit(4, original+1), edit(5, original+2)})
	if m.HP != original-2 || m.Def.Score.MaxHP != original+2 || w.npcDefinitionState.versions["Aki"] != 5 {
		t.Fatal("lost intermediate ceiling")
	}
	if n := p.Session.QueuedPacketsForTest(); n < 2 || n > 3 {
		t.Fatalf("expected one retire and one creation batch, got %d", n)
	}
}
