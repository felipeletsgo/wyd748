package game

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/store"
)

func TestImmovableQuestRewards(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	catalog, err := data.LoadCatalog(filepath.Join(root, "catalog", "itemlist.csv"),
		filepath.Join(root, "catalog", "Itemname.csv"), filepath.Join(root, "catalog", "SkillData.csv"))
	if err != nil {
		t.Fatal(err)
	}
	mounts, err := data.LoadMounts(filepath.Join(root, "content", "mounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	w := newZoneTestWorld()
	w.items, w.mounts = catalog.Items, mounts
	st := &atomicCharStateMemoryStore{atomicErr: errors.New("write rejected")}
	w.store = st
	p := addZonePlayer(w, 1, 2100, 2100, 500)
	p.Char.UID = "bound-reward-character"
	claimPlayers(w)
	quest := simpleQuest(77, "Keeper")
	quest.Rewards.Items = []model.QuestItem{
		{Index: 3980, AccountBound: true},
		{Index: 3314, Amount: 5, AccountBound: true},
		{Index: goldFairyIndex, AccountBound: true, FairyDays: 1},
	}
	before := p.Char.Inv
	w.executeQuest(p.Session, p, &Mob{}, &quest)
	settleWrites(w)
	if p.Char.Inv != before || questCompleted(p.Char, quest.ID) {
		t.Fatal("a failed grant kept items or marked the quest complete")
	}
	st.atomicErr = nil
	w.executeQuest(p.Session, p, &Mob{}, &quest)
	settleWrites(w)
	horse, chicken, fairy := p.Char.Inv[0], p.Char.Inv[1], p.Char.Inv[2]
	for _, item := range []model.Item{horse, chicken, fairy} {
		if item.UID == "" || !w.itemIsAccountBound(item) || w.validateTradableItem(item) == nil {
			t.Fatalf("reward was not materialized as immovable: %+v", item)
		}
	}
	saved := p.Char.Inv
	w.executeQuest(p.Session, p, &Mob{}, &quest)
	if p.Char.Inv != saved {
		t.Fatal("a repeated quest claim issued more gifts")
	}
	if horse.Eff != [6]byte{} || w.timedItemDuration(horse, mountSlot) != 72*time.Hour {
		t.Fatal("the native horse binding or duration changed")
	}
	if itemStackAmount(chicken) != 5 {
		t.Fatal("binding overwrote the chicken quantity")
	}
	plain := model.Item{Index: chicken.Index, Eff: [6]byte{effectAmount, 5}}
	if _, _, merged := mergeStackItems(chicken, plain); merged {
		t.Fatal("bound and unbound stacks were merged")
	}
	w.onSplitItem(p.Session, splitItemPacket(1, uint32(chicken.Index), 2))
	settleWrites(w)
	if itemStackAmount(p.Char.Inv[1]) != 3 || itemStackAmount(p.Char.Inv[3]) != 2 ||
		!p.Char.Inv[1].HasNoTradeEffect() || !p.Char.Inv[3].HasNoTradeEffect() {
		t.Fatal("both split stacks must retain the binding")
	}

	now := time.Unix(1_800_000_000, 0)
	if _, err := w.activateTimedItem(&fairy, fairySlot, now); err != nil {
		t.Fatal(err)
	}
	if fairy.ExpiresUnix != now.Add(24*time.Hour).Unix() || !fairy.HasNoTradeEffect() {
		t.Fatalf("activation lost the shorter duration or binding: %+v", fairy)
	}
	if effects := model.ExpiryDisplayEffects(fairy, now.Add(23*time.Hour+59*time.Minute)); effects != [6]byte{111, 1, 107, 0, 108, 1} {
		t.Fatalf("the final minute or the binding was lost on the wire: %v", effects)
	}
	w.clock = newFakeClock(now)
	collector := &model.Char{}
	collector.Equip[fairySlot] = fairy
	collector.Inv[0] = model.Item{Index: 412, UID: "existing-powder"}
	incoming := model.Item{Index: 412, UID: "picked-up-powder"}
	if slots, ok := w.receiveLoot(collector, incoming, 1); !ok || len(slots) != 1 ||
		slots[0] != 0 || itemStackAmount(collector.Inv[0]) != 2 || collector.Inv[1].Index != 0 {
		t.Fatal("the bound Gold Fairy did not group eligible loot")
	}
}

func TestImmovableItemCannotTransferInsideFilledSeal(t *testing.T) {
	for _, location := range []string{"inventory", "equipment"} {
		t.Run(location, func(t *testing.T) {
			seller, _ := networkedTestPlayer(1, "Seller", 2100, 2100)
			buyer, _ := networkedTestPlayer(2, "Buyer", 2101, 2100)
			w, st := economyWorld(seller, buyer)
			w.items[model.CelestialSealItem] = model.ItemDef{Index: model.CelestialSealItem}
			seal := tradeCapsuleFixture(t, seller, 7, 0)
			character := &seller.Account.CelestialCapsules[0].Character
			gift := model.Item{Index: silverFairyIndex, Eff: [6]byte{model.EffectNoTrade, 1}}
			if location == "inventory" {
				character.Inv[0] = gift
			} else {
				character.Equip[fairySlot] = gift
			}
			confirmedCapsuleTrade(seller, buyer, seal, 0)

			w.commitTrade(seller, buyer)

			if st.batchSaves != 0 || seller.Char.Inv[0] != seal || buyer.Char.Inv[0].Index != 0 ||
				len(seller.Account.CelestialCapsules) != 1 || len(buyer.Account.CelestialCapsules) != 0 {
				t.Fatal("trade transferred a seal containing a bound item")
			}
		})
	}
}

func TestImmovableItemLeavesNoSaleOrDropMutation(t *testing.T) {
	for _, place := range []byte{placeInv, placeStorage} {
		w, p, fallback, backend, queue, _ := criticalDropFixture(t, place, 0)
		source := playerSlotOf(p, place, 0)
		source.Eff = [6]byte{model.EffectNoTrade, 1}
		before := *source
		w.onDropItem(p.Session, criticalDropRequest(place, 0))
		if *source != before || len(w.groundItems) != 0 || len(queue.pending) != 0 ||
			len(backend.entered) != 0 || fallback.saves != 0 {
			t.Fatalf("bound drop attempted to publish or save from place %d", place)
		}
	}

	// The catalog marker blocks a trade. A drop would give the item to any player.
	for _, place := range []byte{placeInv, placeStorage} {
		w, p, fallback, backend, queue, _ := criticalDropFixture(t, place, 0)
		source := playerSlotOf(p, place, 0)
		w.items = map[uint16]model.ItemDef{source.Index: {Index: source.Index,
			StaticEffects: []model.StaticEffect{{Name: premiumTimedMarker, Value: 1}}}}
		before := *source
		w.onDropItem(p.Session, criticalDropRequest(place, 0))
		if *source != before || len(w.groundItems) != 0 || len(queue.pending) != 0 ||
			len(backend.entered) != 0 || fallback.saves != 0 {
			t.Fatalf("a catalog-marked item reached the ground from place %d", place)
		}
	}

	w, p, st := saleIngressWorld(t)
	item := model.Item{Index: 400, Eff: [6]byte{model.EffectNoTrade, 1}}
	p.Char.Inv[5] = item
	gold := p.Char.Gold
	w.onQuotedSellItem(p.Session, quotedSalePacket(p, 5, 250, item))
	if p.Char.Inv[5] != item || p.Char.Gold != gold || st.saves != 0 {
		t.Fatal("a merchant converted a bound item to gold")
	}
}

func TestImmovableItemPersistsInPostgres(t *testing.T) {
	url := os.Getenv("WYD_TEST_POSTGRES_URL")
	if url == "" {
		t.Skip("WYD_TEST_POSTGRES_URL is not configured for an isolated database")
	}
	ctx := context.Background()
	st, err := store.NewPostgresStore(ctx, store.PostgresConfig{URL: url, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(ctx) })
	p, _ := networkedTestPlayer(1, "BoundPG", 2100, 2100)
	suffix := time.Now().UTC().Format("150405000")
	p.Account.Name, p.Char.Name, p.Char.UID = "boundpg"+suffix, "BoundPG"+suffix[len(suffix)-4:], ""
	t.Cleanup(func() {
		_, _ = conn.Exec(ctx, "DELETE FROM accounts WHERE name_key=$1", strings.ToLower(p.Account.Name))
	})
	if err := st.CreateAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	if !grantInventoryItem(p.Char, model.QuestItem{Index: 3314, Amount: 5, AccountBound: true}, model.ItemDef{}) {
		t.Fatal("grant failed")
	}
	item := p.Char.Inv[0]
	p.Account.Cargo[0], p.Char.Inv[0] = item, model.Item{}
	if err := st.SaveAccount(p.Account); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadAccount(p.Account.Name)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Cargo[0] != item || !loaded.Cargo[0].HasNoTradeEffect() || loaded.Chars[0].Inv[0].Index != 0 {
		t.Fatal("the bound stack changed while moving to account Cargo and reloading")
	}
}
