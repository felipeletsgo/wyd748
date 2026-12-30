package game

import (
	"fmt"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestAdmissionMessagesL32(t *testing.T) {
	messages, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	quests, err := data.LoadQuests("../../data/content/quests.json")
	if err != nil {
		t.Fatal(err)
	}
	var trainer *model.QuestDef
	for i := range quests.Quests {
		if quests.Quests[i].ID == 17 {
			trainer = &quests.Quests[i]
		}
	}
	if trainer == nil {
		t.Fatal("missing Trainer Leader")
	}
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	vol, err := data.LoadVolatilesWithInstances("../../data/content/volatiles.json", "../../data/content/instances.json", "../../data/spawns/instances", catalog.Items, catalog.Skills)
	if err != nil {
		t.Fatal(err)
	}
	for _, locale := range []lang.Language{lang.English, lang.Portuguese, lang.Language(99)} {
		choose := func(en, pt string) string {
			if locale == lang.Portuguese {
				return lang.Encode(pt)
			}
			return en
		}
		t.Run(fmt.Sprintf("rune-%d", locale), func(t *testing.T) {
			w, p, _, _, _ := runeTrackTestWorld(t)
			w.language, w.messages = locale, messages
			p.Char.Inv[1] = p.Char.Inv[0]
			drainPlayerPackets(p)
			w.startUxmal(p.Session, p)
			settleWrites(w)
			if p.Char.Inv[0].Index != 0 || p.Char.Inv[1].Index != 5134 {
				t.Fatal("ticket count")
			}
			assertCriticalPickupPacket(t, p, wire.SendItem(p.ID, placeInv, 0, p.Char.Inv[0]))
			want := choose("Registered. Wait at the entrance with your party for the next 20-minute cycle.", "Inscrição feita. Aguarde o próximo ciclo de 20 min com o grupo na entrada.")
			const singleLineLimit = 82
			if len(want) > singleLineLimit {
				t.Fatalf("registration notice has %d bytes, limit %d", len(want), singleLineLimit)
			}
			packet := wire.MessagePanel(want)
			if len(packet) != 108 {
				t.Fatalf("registration panel packet has %d bytes, want 108", len(packet))
			}
			assertCriticalPickupPacket(t, p, packet)
		})
		t.Run(fmt.Sprintf("instance-%d", locale), func(t *testing.T) {
			count := 0
			for id, rule := range vol.Items {
				if rule.Action != "instance_ticket" {
					continue
				}
				count++
				w, p, _, _, _, _, queue, _, _ := criticalInstanceEntryFixture(t, "water", "commit")
				w.language, w.messages = locale, messages
				p.Char.Inv[0].Index = id
				before := p.Char.Inv[0]
				drainPlayerPackets(p)
				if w.admitCriticalInstanceTicket(p, 0, rule, "stale") || p.Char.Inv[0] != before || len(queue.pending) != 0 {
					t.Fatalf("ticket %d changed", id)
				}
				assertCriticalPickupPacket(t, p, wire.SendItem(p.ID, placeInv, 0, before))
				assertCriticalPickupPacket(t, p, wire.MessagePanel(choose("Entry refused. Your ticket was not consumed.", "Entrada recusada. Seu ingresso não foi consumido.")))
			}
			if count < 2 {
				t.Fatalf("only %d configured tickets", count)
			}
			t.Logf("%d ticket IDs", count)
		})
		t.Run(fmt.Sprintf("trainer-%d", locale), func(t *testing.T) {
			for _, tc := range []struct {
				level uint32
				evo   string
				item  uint16
				want  string
			}{
				{34, "mortal", 0, choose("Bring me the Orc Emblem from beyond the final gate.", "Traga-me o Emblema Orc de além do portão final.")},
				{34, "arch", 524, choose("Available only to Mortal characters.", "Disponível somente para personagens Mortais.")},
				{35, "mortal", 524, choose("Available only up to level 35.", "Disponível somente até o nível 35.")},
				{34, "mortal", 524, ""},
			} {
				w, p, st := questRewardTestPlayer(t, tc.level)
				w.language, w.messages, w.items = locale, messages, catalog.Items
				p.Char.Evolution = tc.evo
				p.Char.Inv[0] = model.Item{Index: tc.item}
				before := p.Char.Inv[0]
				drainPlayerPackets(p)
				w.executeQuest(p.Session, p, nil, trainer)
				settleWrites(w)
				if tc.want == "" {
					if st.saves != 1 || countInventoryItem(p.Char, 1738) != 1 || countInventoryItem(p.Char, 524) != 0 {
						t.Fatalf("exchange failed: %d saves", st.saves)
					}
				} else {
					if got := panelText(t, p); got != tc.want || st.saves != 0 || p.Char.Inv[0] != before {
						t.Fatalf("denial %q, want %q, saves %d", got, tc.want, st.saves)
					}
				}
			}
		})
		t.Run(fmt.Sprintf("city-%d", locale), func(t *testing.T) {
			w, _, p, _, clock := scheduledWarWorld(t, "2026-09-12 12:00")
			w.language, w.messages = locale, messages
			tickWarsNow(w, clock.Now())
			w.guilds.FindByID(1).Fame = 300
			drainPlayerPackets(p)
			for _, tc := range []struct{ arg, want string }{
				{"1 123", choose("City 1 bid saved: 123 guild fame. Highest total challenges; ties retain the leader.", "Lance da cidade 1 salvo: 123 de fama. O maior desafia; empate mantém o líder.")},
				{"1 111", choose("a bid cannot be reduced", "O lance não pode ser reduzido.")},
				{"1 301", choose("not enough guild fame for this bid increase", "Fama da guilda insuficiente para aumentar o lance.")},
				{"5 1", choose("invalid city challenge", "Desafio de cidade inválido.")},
				{"2 1", choose("leader must be a citizen of this channel and inside the challenged city", "O líder deve ser cidadão deste canal e estar na cidade desafiada.")},
			} {
				w.guildWarCommand(p, "citywar", tc.arg)
				settleWrites(w)
				assertCriticalPickupPacket(t, p, wire.MessageWhisper(0, "[WAR]", tc.want, 7))
				if w.guilds.FindByID(1).Fame != 177 || len(w.guilds.Wars.Cities.Entries) != 1 || w.guilds.Wars.Cities.Entries[0].Bid != 123 {
					t.Fatalf("balance changed on %s", tc.arg)
				}
			}
		})
	}
}

func TestL32TrainerCeilings(t *testing.T) {
	quests, err := data.LoadQuests("../../data/content/quests.json")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for i := range quests.Quests {
		q := &quests.Quests[i]
		switch q.NPC {
		case "Treinador_I", "Treinador_II", "Treinador_III":
		default:
			continue
		}
		for _, locale := range []lang.Language{lang.English, lang.Portuguese} {
			w, p, st := questRewardTestPlayer(t, 34)
			w.language = locale
			p.Char.Evolution = "mortal"
			drainPlayerPackets(p)
			w.executeQuest(p.Session, p, nil, q)
			want := "Available only up to level 34."
			if locale == lang.Portuguese {
				want = lang.Encode("Disponível somente até o nível 34.")
			}
			if got := panelText(t, p); got != want || st.saves != 0 {
				t.Fatalf("quest %d got %q saves %d", q.ID, got, st.saves)
			}
			checked++
		}
	}
	if checked != 6 {
		t.Fatal(checked)
	}
}

func TestL32CityOtherRefusals(t *testing.T) {
	c, err := lang.Load("../../data/content/language")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		cause error
		key   string
	}{
		{errCityBidSaturday, "_WG_CityBid_Saturday"},
		{errCityBidKingdom, "_WG_CityBid_Kingdom"},
		{errGuildMissing, "_WG_Do_Not_Belong_Guild"},
		{errGuildNotLeader, "_WG_CityBid_Leader"},
		{model.ErrCityBidClosed, "_WG_CityBid_Closed"},
		{model.ErrCityBidOwn, "_WG_CityBid_Own"},
		{model.ErrCityBidLegacy, "_WG_CityBid_Legacy"},
		{fmt.Errorf("save failure"), "_WG_City_War_Application_Could_Not_Saved"},
	} {
		key := cityBidMessage(fmt.Errorf("wrapped: %w", tc.cause))
		en, pt := c.Text(lang.English, key), c.Text(lang.Portuguese, key)
		if key != tc.key || en == pt || len(en) > 95 || len(pt) > 95 || c.Text(lang.Language(88), key) != en {
			t.Fatalf("invalid %s -> %q %q", key, en, pt)
		}
	}
}

func TestL32TicketParticipantRefusal(t *testing.T) {
	for _, kind := range []string{"water", "shared"} {
		for _, locale := range []lang.Language{lang.English, lang.Portuguese} {
			w, p, member, peer, _, _, queue, rule, _ := criticalInstanceEntryFixture(t, kind, "commit")
			w.language = locale
			peer.Trade = nil
			slot := p.Char.Inv[0]
			drainPlayerPackets(p)
			if w.admitCriticalInstanceTicket(p, 0, rule, "entry-ticket") || slot != p.Char.Inv[0] || len(queue.pending) != 0 || len(w.itemInstances) != 0 || p.Trade == nil || member.X != 2101 {
				t.Fatalf("participant refusal changed live state in %s", kind)
			}
			assertCriticalPickupPacket(t, p, wire.SendItem(p.ID, placeInv, 0, slot))
			assertCriticalPickupPacket(t, p, wire.MessagePanel(w.msg("_WG_Instance_Ticket_Refused")))
			if p.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("unexpected diagnostic")
			}
		}
	}
}
