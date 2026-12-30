package game

import (
	"encoding/binary"
	"errors"
	"reflect"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func drainPlayerPackets(p *Player) {
	if p == nil || p.Session == nil {
		return
	}
	for {
		if _, ok := p.Session.DequeuePacketForTest(); !ok {
			return
		}
	}
}

func cityWarChallengeFixture(t *testing.T) (*World, *guildFlowStore, *Player, *Mob, *fakeClock) {
	t.Helper()
	w, st, _, challenger, clock := scheduledWarWorld(t, "2026-09-12 12:00")
	w.guilds.FindByID(2).Fame = 200
	w.guilds.Wars.Cities.Territories[0].Owner = 1
	challenger.X, challenger.Y = 2107, 2143
	challenger.Char.X, challenger.Char.Y = challenger.X, challenger.Y
	w.updatePlayerSpatial(challenger)
	settleWrites(w)
	collector := &Mob{
		ID: 3100, X: 2107, Y: 2144,
		Def: &model.NPCDef{
			Name: "Balmus", Tipo: model.TipoNPC,
			Score: &model.Score{Merchant: 6, Level: 0},
		},
	}
	w.registerMobSpatial(collector)
	settleWrites(w)
	challenger.show(collector.ID)
	tickWarsNow(w, clock.Now())
	drainPlayerPackets(challenger)
	return w, st, challenger, collector, clock
}

func challengePacket(opcode, playerID, npcID uint16, option uint32) []byte {
	if opcode == wire.OpChallengeConfirm {
		return wire.StandardParm2(opcode, playerID, uint32(npcID), option)
	}
	return wire.StandardParm(opcode, playerID, uint32(npcID))
}

func TestCityWarNativeChallengePromptConfirmAndReplay(t *testing.T) {
	w, _, p, collector, _ := cityWarChallengeFixture(t)

	w.onGuildChallenge(p.Session, challengePacket(wire.OpChallenge, p.ID, collector.ID, 0))
	pkt, ok := p.Session.DequeuePacketForTest()
	if !ok {
		t.Fatal("0x28E did not produce native 0x18D prompt")
	}
	if !wire.Decrypt(pkt) {
		t.Fatal("could not decrypt native city-war prompt")
	}
	header := wire.ParseHeader(pkt)
	if len(pkt) != wire.HeaderSize || header.Size != wire.HeaderSize || header.Type != wire.OpReqChallenge || header.ID != wire.SceneField {
		t.Fatalf("unexpected city-war prompt: len=%d header=%+v", len(pkt), header)
	}
	if p.CityWarNPC != collector.ID || p.CityWarCity != 0 || p.CityWarUntil.IsZero() {
		t.Fatalf("authoritative challenge context not established: npc=%d city=%d until=%v", p.CityWarNPC, p.CityWarCity, p.CityWarUntil)
	}

	w.onGuildChallenge(p.Session, challengePacket(wire.OpChallengeConfirm, p.ID, collector.ID, 0))
	if got := w.guilds.FindByID(2).Fame; got != 200 {
		t.Fatalf("amount-free confirmation spent guild fame: fame=%d", got)
	}
	if got := len(w.guilds.Wars.Cities.Entries); got != 0 {
		t.Fatalf("amount-free confirmation registered a bid: %+v", w.guilds.Wars.Cities.Entries)
	}
	assertCriticalPickupPacket(t, p, wire.MessagePanel("Bid with /citywar 1 <total guild fame>. No gold or entry fee."))
	if !p.CityWarUntil.IsZero() || p.CityWarNPC != 0 || p.CityWarGuild != 0 {
		t.Fatal("confirmation context was not consumed")
	}

	w.onGuildChallenge(p.Session, challengePacket(wire.OpChallengeConfirm, p.ID, collector.ID, 0))
	if w.guilds.FindByID(2).Fame != 200 || len(w.guilds.Wars.Cities.Entries) != 0 {
		t.Fatal("replayed 0x28F charged fame or registered twice")
	}
}

func TestCityWarChallengeContextExpiryOwnerChangeAndNPCSwitch(t *testing.T) {
	t.Run("ttl", func(t *testing.T) {
		w, _, p, collector, clock := cityWarChallengeFixture(t)
		w.onGuildChallenge(p.Session, challengePacket(wire.OpChallenge, p.ID, collector.ID, 0))
		drainPlayerPackets(p)
		clock.Advance(cityWarInteractionTTL + time.Second)
		w.onGuildChallenge(p.Session, challengePacket(wire.OpChallengeConfirm, p.ID, collector.ID, 0))
		if w.guilds.FindByID(2).Fame != 200 || len(w.guilds.Wars.Cities.Entries) != 0 || !p.CityWarUntil.IsZero() {
			t.Fatal("expired challenge context was accepted or retained")
		}
	})

	t.Run("owner changed", func(t *testing.T) {
		w, _, p, collector, _ := cityWarChallengeFixture(t)
		w.onGuildChallenge(p.Session, challengePacket(wire.OpChallenge, p.ID, collector.ID, 0))
		drainPlayerPackets(p)
		w.guilds.Wars.Cities.Territories[0].Owner = 0
		w.onGuildChallenge(p.Session, challengePacket(wire.OpChallengeConfirm, p.ID, collector.ID, 0))
		if w.guilds.FindByID(2).Fame != 200 || len(w.guilds.Wars.Cities.Entries) != 0 || !p.CityWarUntil.IsZero() {
			t.Fatal("stale owner context was accepted or retained")
		}
	})

	t.Run("another npc clears", func(t *testing.T) {
		w, _, p, collector, _ := cityWarChallengeFixture(t)
		w.onGuildChallenge(p.Session, challengePacket(wire.OpChallenge, p.ID, collector.ID, 0))
		drainPlayerPackets(p)
		other := &Mob{
			ID: 3101, X: p.X + 1, Y: p.Y,
			Def: &model.NPCDef{Name: "Other NPC", Tipo: model.TipoNPC, Score: &model.Score{}},
		}
		w.registerMobSpatial(other)
		p.show(other.ID)
		w.onUseNPC(p.Session, useNPCPacket(other.ID))
		if p.CityWarNPC != 0 || !p.CityWarUntil.IsZero() {
			t.Fatal("clicking another NPC preserved stale city-war context")
		}
	})
}

func TestCityWarRejectsInvalidCollectors(t *testing.T) {
	w, _, p, collector, _ := cityWarChallengeFixture(t)
	collector.Def.Score.Merchant = nativeShopMerchant
	w.onGuildChallenge(p.Session, challengePacket(wire.OpChallenge, p.ID, collector.ID, 0))
	if p.CityWarNPC != 0 || !p.CityWarUntil.IsZero() {
		t.Fatal("ordinary merchant accepted as city collector")
	}
	drainPlayerPackets(p)

	collector.Def.Score.Merchant = 6
	collector.X, collector.Y = 2200, 2200
	p.X, p.Y = 2200, 2199
	p.Char.X, p.Char.Y = p.X, p.Y
	w.registerMobSpatial(collector)
	w.updatePlayerSpatial(p)
	w.onGuildChallenge(p.Session, challengePacket(wire.OpChallenge, p.ID, collector.ID, 0))
	if p.CityWarNPC != 0 || !p.CityWarUntil.IsZero() {
		t.Fatal("collector outside a configured city accepted")
	}
}

func TestCityWarRejectedConfirmationConsumesContext(t *testing.T) {
	for _, rejection := range []string{"option", "target overflow", "missing npc", "wrong merchant", "out of reach", "wrong size", "truncated"} {
		t.Run(rejection, func(t *testing.T) {
			w, _, p, collector, _ := cityWarChallengeFixture(t)
			request := challengePacket(wire.OpChallenge, p.ID, collector.ID, 0)
			confirm := challengePacket(wire.OpChallengeConfirm, p.ID, collector.ID, 0)
			w.onGuildChallenge(p.Session, request)
			bad := append([]byte(nil), confirm...)
			switch rejection {
			case "option":
				binary.LittleEndian.PutUint32(bad[16:20], 1)
			case "target overflow":
				binary.LittleEndian.PutUint32(bad[12:16], 0x10000)
			case "missing npc":
				binary.LittleEndian.PutUint32(bad[12:16], 3201)
			case "wrong merchant":
				collector.Def.Score.Merchant = nativeShopMerchant
			case "out of reach":
				p.X += 100
			case "wrong size":
				bad = bad[:16]
			case "truncated":
				bad = bad[:8]
			}
			w.onGuildChallenge(p.Session, bad)
			if p.CityWarNPC != 0 || !p.CityWarUntil.IsZero() {
				t.Fatal("rejected confirmation retained the previous context")
			}
			collector.Def.Score.Merchant = 6
			p.X = p.Char.X
			w.onGuildChallenge(p.Session, confirm)
			if w.guilds.FindByID(2).Fame != 200 || len(w.guilds.Wars.Cities.Entries) != 0 {
				t.Fatal("confirmation after rejection reused the previous context")
			}
			w.onGuildChallenge(p.Session, request)
			drainPlayerPackets(p)
			w.onGuildChallenge(p.Session, confirm)
			if w.guilds.FindByID(2).Fame != 200 || len(w.guilds.Wars.Cities.Entries) != 0 || !p.CityWarUntil.IsZero() {
				t.Fatal("a fresh amount-free confirmation changed guild balances or retained context")
			}
			assertCriticalPickupPacket(t, p, wire.MessagePanel("Bid with /citywar 1 <total guild fame>. No gold or entry fee."))
		})
	}
}

func TestCityWarCommandUsesCumulativeFameBid(t *testing.T) {
	w, _, leader, _, clock := scheduledWarWorld(t, "2026-09-12 12:00")
	tickWarsNow(w, clock.Now())
	guild := w.guilds.FindByID(1)
	guild.Fame = 300
	drainPlayerPackets(leader)

	w.guildWarCommand(leader, "citywar", "1 100")
	settleWrites(w)
	if guild.Fame != 200 || len(w.guilds.Wars.Cities.Entries) != 1 {
		t.Fatalf("initial total bid was not charged and registered: fame=%d entries=%+v", guild.Fame, w.guilds.Wars.Cities.Entries)
	}
	entry := w.guilds.Wars.Cities.Entries[0]
	if entry.Guild != guild.ID || entry.City != 0 || entry.Bid != 100 || w.guilds.Wars.Cities.Territories[0].Challenger != guild.ID || w.guilds.Wars.Cities.Territories[0].Bid != 100 {
		t.Fatalf("initial total bid projection mismatch: entry=%+v territory=%+v", entry, w.guilds.Wars.Cities.Territories[0])
	}
	assertCriticalPickupPacket(t, leader, wire.MessageWhisper(0, "[WAR]", "City 1 bid saved: 100 guild fame. Highest total challenges; ties retain the leader.", 7))

	w.guildWarCommand(leader, "citywar", "1 250")
	settleWrites(w)
	if guild.Fame != 50 || w.guilds.Wars.Cities.Entries[0].Bid != 250 || w.guilds.Wars.Cities.Territories[0].Bid != 250 {
		t.Fatalf("only the cumulative bid increase should be charged: fame=%d entry=%+v territory=%+v", guild.Fame, w.guilds.Wars.Cities.Entries[0], w.guilds.Wars.Cities.Territories[0])
	}
	assertCriticalPickupPacket(t, leader, wire.MessageWhisper(0, "[WAR]", "City 1 bid saved: 250 guild fame. Highest total challenges; ties retain the leader.", 7))

	w.guildWarCommand(leader, "citywar", "1 250")
	settleWrites(w)
	if guild.Fame != 50 || len(w.guilds.Wars.Cities.Entries) != 1 || w.guilds.Wars.Cities.Entries[0].Bid != 250 {
		t.Fatalf("equal cumulative bid changed state: fame=%d entries=%+v", guild.Fame, w.guilds.Wars.Cities.Entries)
	}
	assertCriticalPickupPacket(t, leader, wire.MessageWhisper(0, "[WAR]", "City 1 bid saved: 250 guild fame. Highest total challenges; ties retain the leader.", 7))

	w.guildWarCommand(leader, "citywar", "1 200")
	if guild.Fame != 50 || w.guilds.Wars.Cities.Entries[0].Bid != 250 || w.guilds.Wars.Cities.Territories[0].Bid != 250 {
		t.Fatalf("lower cumulative bid changed state: fame=%d entry=%+v territory=%+v", guild.Fame, w.guilds.Wars.Cities.Entries[0], w.guilds.Wars.Cities.Territories[0])
	}
	assertCriticalPickupPacket(t, leader, wire.MessageWhisper(0, "[WAR]", "a bid cannot be reduced", 7))
}

func cityEconomyFixture(t *testing.T, item model.ItemDef) (*World, *guildFlowStore, *Player, *Mob) {
	t.Helper()
	w, st, p, _ := guildWarTestWorld(t)
	w.guilds.Wars.Cities.Territories[0].Owner = 1
	w.items = map[uint16]model.ItemDef{item.Index: item}
	shop := &Mob{
		ID: 3200, X: 2101, Y: 2100,
		Def: &model.NPCDef{
			Name: "Armia Merchant", Tipo: model.TipoNPC,
			Score: &model.Score{Merchant: nativeShopMerchant},
			Vende: []model.Item{{Index: item.Index}},
		},
	}
	w.registerMobSpatial(shop)
	settleWrites(w)
	p.show(shop.ID)
	p.ShopNPC = shop.ID
	return w, st, p, shop
}

// The owner of a city takes no share of its shops. A treasury value from an
// earlier version stays as it is.
func TestOwnedCityShopHasNoTaxAndRollsBack(t *testing.T) {
	for _, sale := range []bool{false, true} {
		t.Run(map[bool]string{false: "buy", true: "sell"}[sale], func(t *testing.T) {
			w, st, p, shop := cityEconomyFixture(t, model.ItemDef{Index: 419, Price: 1000})
			w.guilds.Wars.Cities.Territories[0].Treasury = 700
			p.Char.Gold = 5000
			request, wantGold := make([]byte, 24), uint32(4000)
			binary.LittleEndian.PutUint16(request[12:14], shop.ID)
			call := func() { w.onBuyItem(p.Session, request); settleWrites(w) }
			if sale {
				p.Char.Inv[0] = model.Item{Index: 419, UID: "11111111111141118111111111110400"}
				request, wantGold = request[:20], 5250
				request[14], request[16] = placeInv, 0
				call = func() { w.onSellItem(p.Session, request); settleWrites(w) }
			}
			before, wars := accountStateSnapshot(p.Account), w.guilds.Wars.Clone()
			st.err = errors.New("postgres unavailable")
			call()
			if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || p.ShopNPC != shop.ID || st.saves != 1 {
				t.Fatalf("failed shop write changed the player: gold=%d saves=%d", p.Char.Gold, st.saves)
			}
			st.err = nil
			call()
			if p.Char.Gold != wantGold || (p.Char.Inv[0].Index == 0) != sale || st.saves != 2 || st.gameSaves != 0 ||
				!reflect.DeepEqual(w.guilds.Wars, wars) {
				t.Fatalf("gold=%d item=%d saves=%d guild saves=%d", p.Char.Gold, p.Char.Inv[0].Index, st.saves, st.gameSaves)
			}
		})
	}
}
