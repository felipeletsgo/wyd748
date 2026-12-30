package game

import (
	"bytes"
	"encoding/binary"
	"errors"
	"path/filepath"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/lang"
	"wydgo/internal/model"
	"wydgo/internal/net"
	"wydgo/internal/wire"
)

func TestHydraAndElfEntryBoundariesAndMissingTicket(t *testing.T) {
	file, err := data.LoadQuests(filepath.Join("..", "..", "data", "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	entries := make(map[string]*model.QuestDef, 2)
	for i := range file.Quests {
		quest := &file.Quests[i]
		if quest.NPC == "Guard__" || quest.NPC == "Envoy" {
			entries[quest.NPC] = quest
		}
	}
	if len(entries) != 2 {
		t.Fatal("Hydra or Elf entry quest is missing")
	}
	for _, tc := range []struct {
		name      string
		npc       string
		language  lang.Language
		level     uint32
		hasTicket bool
		notice    string
	}{
		{"Hydra missing ticket EN", "Guard__", lang.English, 320, false, "Bring Scout's Mana to enter the Hydra area."},
		{"Hydra missing ticket PT", "Guard__", lang.Portuguese, 320, false, "Leve a Mana do Batedor"},
		{"Hydra upper bound", "Guard__", lang.English, 320, true, ""},
		{"Hydra above upper bound", "Guard__", lang.English, 321, true, "Your level or evolution does not allow entrance to the Hydra area."},
		{"Elf below lower bound", "Envoy", lang.English, 320, true, "Your level or evolution does not allow entrance to the Elf area."},
		{"Elf lower bound", "Envoy", lang.English, 321, true, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newZoneTestWorld()
			w.language = tc.language
			w.store = &atomicCharStateMemoryStore{}
			p := addZonePlayer(w, 1, 2100, 2100, 500)
			p.Char.UID = "paid-entry-boundary"
			claimPlayers(w)
			p.Char.Score.Level = tc.level - 1
			quest := entries[tc.npc]
			if tc.hasTicket {
				p.Char.Inv[0] = model.Item{Index: quest.Consumes[0].Index}
			}
			before := p.Char.Inv
			w.executeQuest(p.Session, p, &Mob{}, quest)
			settleWrites(w)
			if tc.notice == "" {
				if p.X != quest.Rewards.Teleport.X || p.Y != quest.Rewards.Teleport.Y || p.Char.Inv[0].Index != 0 {
					t.Fatalf("level %d did not enter with one ticket consumed", tc.level)
				}
				return
			}
			pkt, ok := p.Session.DequeuePacketForTest()
			if !ok || !wire.Decrypt(pkt) || wire.ParseHeader(pkt).Type != wire.OpMessagePanel ||
				!bytes.Contains(pkt[12:], []byte(tc.notice)) {
				t.Fatalf("expected notice %q, got %q", tc.notice, pkt)
			}
			if p.X != 2100 || p.Y != 2100 || p.Char.Inv != before {
				t.Fatal("rejected entry mutated position or inventory")
			}
		})
	}
}

func TestConfiguredQuestExchangesUseFreedCarrySlot(t *testing.T) {
	file, err := data.LoadQuests(filepath.Join("..", "..", "data", "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		npc           string
		input, reward uint16
	}{
		{"Priest_Ameria", 4125, 4126},
		{"Priest_Kruno", 4123, 4124},
	} {
		var quest *model.QuestDef
		for i := range file.Quests {
			if file.Quests[i].NPC == tc.npc {
				quest = &file.Quests[i]
				break
			}
		}
		if quest == nil {
			t.Fatalf("missing quest for %s", tc.npc)
		}
		for _, scenario := range []struct {
			name   string
			amount uint32
		}{{"last input releases a slot", 1}, {"remaining input occupies the slot", 2}} {
			t.Run(tc.npc+"/"+scenario.name, func(t *testing.T) {
				w := newZoneTestWorld()
				st := &atomicCharStateMemoryStore{}
				w.store = st
				p := addZonePlayer(w, 1, 2100, 2100, 500)
				p.Char.UID, p.Char.Score.Level = "priest-exchange", quest.Requires.MinLevel
				claimPlayers(w)
				for i := range model.PlayerCarrySlots {
					p.Char.Inv[i] = model.Item{Index: 1}
				}
				p.Char.Inv[0] = model.Item{Index: tc.input}
				if scenario.amount > 1 {
					p.Char.Inv[0].Eff = [6]byte{effectAmount, byte(scenario.amount)}
				}
				before := p.Char.Inv

				w.executeQuest(p.Session, p, &Mob{}, quest)
				settleWrites(w)

				if scenario.amount == 2 {
					if st.atomicSaves != 0 || p.Char.Inv != before {
						t.Fatal("exchange without a free slot changed or saved inventory")
					}
					return
				}
				if st.atomicSaves != 1 || p.Char.Inv[0].Index != tc.reward ||
					st.accountSnapshot.Chars[0].Inv != p.Char.Inv {
					t.Fatal("exchange did not commit the reward in the released slot")
				}
			})
		}
	}
}

func TestConfiguredTrainerRewardsPublishAfterQuestCommit(t *testing.T) {
	file, err := data.LoadQuests(filepath.Join("..", "..", "data", "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, npc string
		reject    bool
		wantSanc  [2]byte
	}{
		{"weapon", "Treinador_II", false, [2]byte{6, 3}},
		{"rejected weapon", "Treinador_II", true, [2]byte{6, 3}},
		{"whole kit", "Treinador_III", false, [2]byte{6, 6}},
		{"rejected kit", "Treinador_III", true, [2]byte{6, 6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var quest *model.QuestDef
			for i := range file.Quests {
				if file.Quests[i].NPC == tc.npc {
					quest = &file.Quests[i]
					break
				}
			}
			if quest == nil {
				t.Fatalf("missing quest for %s", tc.npc)
			}
			gate, release := criticalGate(t)
			base := &criticalTestStore{entered: make(chan criticalWrite, 1), release: gate}
			if tc.reject {
				base.failure = criticalCertifiedRejection(t)
			}
			backend := &criticalTreasuryTestStore{criticalGameStateTestStore: &criticalGameStateTestStore{base}}
			q := newCriticalTestQueue(t, backend, 2, 4)
			t.Cleanup(release)
			w := newZoneTestWorld()
			w.items = map[uint16]model.ItemDef{
				816: {Index: 816, Pos: 64, StaticEffects: []model.StaticEffect{
					{Name: "EF_WTYPE", Value: 101}, {Name: "EF_ITEMLEVEL", Value: 1},
				}},
			}
			w.charTemplates[0].Equip.Arma.Index = 816
			w.criticalWrites = newCriticalPersistenceOwner(q)
			p := addZonePlayer(w, 1, 2100, 2100, 500)
			observer := addZonePlayer(w, 2, 2101, 2100, 500)
			observer.Account.Name = "observer"
			claimPlayers(w)
			observer.show(p.ID)
			if !w.claimAccountSession(p.Session, p.Account.Name) {
				t.Fatal("trainer player could not claim the account")
			}
			p.Char.UID = "trainer-reward"
			claimPlayers(w)
			w.indexPlayerCharacter(p)
			p.Char.Inv[0] = model.Item{Index: quest.Requires.Items[0].Index, UID: "training-key"}
			p.Char.Equip[6] = model.Item{Index: 816, UID: "weapon", Eff: [6]byte{43, 3}}
			p.Char.Equip[7] = model.Item{Index: 401, UID: "shield", Eff: [6]byte{43, 3}}
			markQuestCompleted(p.Char, quest.Requires.AfterQuest)
			before := p.Char.Equip

			w.executeQuest(p.Session, p, &Mob{}, quest)
			proposal := awaitCriticalWrite(t, base.entered)
			if len(proposal.accounts) != 1 || proposal.character == nil {
				t.Fatal("trainer reward did not stage its account and character state")
			}
			prepared := proposal.accounts[0].Chars[0].Equip
			if prepared[6].Eff[1] != tc.wantSanc[0] || prepared[7].Eff[1] != tc.wantSanc[1] {
				t.Fatalf("wrong equipment proposal: %v %v", prepared[6], prepared[7])
			}
			if tc.npc == "Treinador_II" && prepared[6].Eff != [6]byte{43, 6, 2, 54} {
				t.Fatalf("wrong starter weapon bonus: %v", prepared[6])
			}
			if p.Char.Equip != before || p.Session.QueuedPacketsForTest() != 0 || observer.Session.QueuedPacketsForTest() != 0 {
				t.Fatal("trainer equipment changed or published before acknowledgment")
			}
			release()
			w.applyCriticalCompletion(awaitCriticalResult(t, q))

			wantEquip := prepared
			wantVisuals := 1
			if tc.reject {
				wantEquip, wantVisuals = before, 0
			}
			if p.Char.Equip != wantEquip || questCompleted(p.Char, quest.ID) == tc.reject {
				t.Fatal("trainer reward result does not match the persistence decision")
			}
			for _, s := range []*net.Session{p.Session, observer.Session} {
				visuals := 0
				var slots [model.MaxEquipSlots]int
				for packet, ok := s.DequeuePacketForTest(); ok; packet, ok = s.DequeuePacketForTest() {
					if !wire.Decrypt(packet) {
						t.Fatal("could not decrypt trainer result")
					}
					header := wire.ParseHeader(packet)
					switch header.Type {
					case wire.OpUpdateEquip:
						if header.ID != p.ID || !bytes.Equal(packet[wire.HeaderSize:], wire.SelfEquip(p.ID, wantEquip[:])[wire.HeaderSize:]) {
							t.Fatal("trainer appearance differs from committed equipment")
						}
						visuals++
					case wire.OpSendItem:
						slot := int(binary.LittleEndian.Uint16(packet[14:16]))
						if header.ID != p.ID || s != p.Session || slot >= len(slots) || wantEquip[slot] == before[slot] ||
							!bytes.Equal(packet[wire.HeaderSize:], wire.SendItem(p.ID, placeEquip, byte(slot), wantEquip[slot])[wire.HeaderSize:]) {
							t.Fatalf("unexpected equipment update for slot %d", slot)
						}
						slots[slot]++
					}
				}
				if visuals != wantVisuals {
					t.Fatalf("session %d received %d equipment visuals, want %d", s.ID, visuals, wantVisuals)
				}
				for slot, count := range slots {
					want := 0
					if s == p.Session && wantEquip[slot] != before[slot] {
						want = 1
					}
					if count != want {
						t.Fatalf("session %d received %d updates for slot %d, want %d", s.ID, count, slot, want)
					}
				}
			}
		})
	}
}

func TestPaidQuestEntriesConsumeOnlyAfterSuccessfulSave(t *testing.T) {
	file, err := data.LoadQuests(filepath.Join("..", "..", "data", "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, quest := range file.Quests {
		if quest.ID != 1 && (quest.ID < 3 || quest.ID > 6) {
			continue
		}
		for _, reject := range []bool{false, true} {
			t.Run(quest.NPC+map[bool]string{false: "/commit", true: "/reject"}[reject], func(t *testing.T) {
				w := newZoneTestWorld()
				st := &atomicCharStateMemoryStore{}
				if reject {
					st.atomicErr = errors.New("database unavailable")
				}
				w.store = st
				p := addZonePlayer(w, 1, 2100, 2100, 500)
				p.Char.UID = "paid-quest-character"
				claimPlayers(w)
				p.Char.Score.Level = quest.Requires.MinLevel
				p.Char.Inv[0] = model.Item{Index: quest.Consumes[0].Index, Eff: [6]byte{61, 2}}
				w.executeQuest(p.Session, p, &Mob{}, &quest)
				settleWrites(w)
				want := uint32(1)
				if reject {
					want = 2
					if p.X != 2100 || p.Y != 2100 {
						t.Fatal("failed payment teleported the player")
					}
				} else if p.X != quest.Rewards.Teleport.X || p.Y != quest.Rewards.Teleport.Y {
					t.Fatal("paid entry did not teleport")
				}
				if itemStackAmount(p.Char.Inv[0]) != want {
					t.Fatal("entry charge was lost or applied more than once")
				}
			})
		}
	}
}

// TestQuestsDeDadosReaisSaoValidas carrega o data/content/quests.json e o data/npcs de
// verdade e roda o mesmo cruzamento do boot. Uma quest apontando para NPC
// inexistente ou reservado quebra AQUI, no `go test`, em vez de derrubar o
// servidor na frente do jogador.
func TestQuestsDeDadosReaisSaoValidas(t *testing.T) {
	root := filepath.Join("..", "..", "data")

	quests, err := data.LoadQuests(filepath.Join(root, "content", "quests.json"))
	if err != nil {
		t.Fatalf("data/content/quests.json invalido: %v", err)
	}
	npcs, err := data.LoadNPCs(filepath.Join(root, "npcs"))
	if err != nil {
		t.Fatalf("carregar data/npcs: %v", err)
	}

	index, err := indexQuests(quests, npcs)
	if err != nil {
		t.Fatalf("quests nao casam com os NPCs reais: %v", err)
	}
	if len(index) != len(quests.Quests) {
		t.Fatalf("indice com %d quests, arquivo tem %d", len(index), len(quests.Quests))
	}

	// Toda quest configurada precisa cair no fallback generico do client, que e
	// o unico caminho que gera o 0x28B. Se o NPC fosse de um tipo com handler
	// proprio, indexQuests ja teria falhado acima -- este check documenta a
	// intencao e protege se o vocabulario de tipos mudar.
	for i := range quests.Quests {
		quest := &quests.Quests[i]
		var found bool
		for j := range npcs {
			if npcs[j].Name == quest.NPC || generName(npcs[j].Name) == quest.NPC {
				found = true
				if _, reserved := reservedNPCKind(&npcs[j]); reserved {
					t.Fatalf("quest %d esta em npc reservado %q", quest.ID, quest.NPC)
				}
			}
		}
		if !found {
			t.Fatalf("quest %d referencia npc inexistente %q", quest.ID, quest.NPC)
		}
	}
}

func TestLevelQuestEntriesAndNativeRewardDrops(t *testing.T) {
	root := filepath.Join("..", "..", "data")
	quests, err := data.LoadQuests(filepath.Join(root, "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	type questRange struct {
		min, max uint32
		x, y     uint16
	}
	wantQuests := map[string]questRange{
		"Gravedigger": {39, 115, 2398, 2105},
		"Gardener":    {115, 189, 2234, 1714},
		"Scout":       {190, 264, 464, 3902},
		"Guard__":     {265, 319, 668, 3756},
		"Envoy":       {320, 349, 1322, 4041},
	}
	seenQuests := make(map[string]bool)
	for i := range quests.Quests {
		quest := &quests.Quests[i]
		want, ok := wantQuests[quest.NPC]
		if !ok {
			continue // Kibita e independente da cadeia principal.
		}
		seenQuests[quest.NPC] = true
		if !quest.Repeatable || !quest.Requires.MortalOnly ||
			quest.Requires.MinLevel != want.min || quest.Requires.MaxLevel != want.max ||
			quest.Rewards.Teleport == nil || quest.Rewards.Teleport.X != want.x ||
			quest.Rewards.Teleport.Y != want.y {
			t.Fatalf("quest %s entry contract changed: %+v", quest.NPC, *quest)
		}
		// Owner-selected paid entry uses the supplied 7.59 quest scripts.
		ticket := map[string]uint16{"Gravedigger": 4038, "Gardener": 4039, "Scout": 4040, "Guard__": 4041, "Envoy": 4042}[quest.NPC]
		if len(quest.Requires.Items) != 1 || len(quest.Consumes) != 1 || quest.Requires.Items[0].Index != ticket || quest.Consumes[0].Index != ticket || quest.Consumes[0].Quantity() != 1 {
			t.Fatalf("quest %s has an incorrect entry charge", quest.NPC)
		}
		player := questTestPlayer(want.min, 0)
		if reason, allowed := (inlineWorld(&World{})).questRequirementsMet(player, quest); allowed ||
			questBlockedMessage(quest, reason) != quest.Messages.MissingItems || quest.Messages.MissingItems == "" {
			t.Fatalf("quest %s did not report its missing ticket: %q", quest.NPC, reason)
		}
		player.Char.Inv[0] = model.Item{Index: ticket}
		if reason, allowed := (inlineWorld(&World{})).questRequirementsMet(player, quest); !allowed {
			t.Fatalf("quest %s rejected its entry ticket: %s", quest.NPC, reason)
		}
	}
	if len(seenQuests) != len(wantQuests) {
		t.Fatalf("quests principais encontradas=%v", seenQuests)
	}

	catalog, err := data.LoadCatalog(filepath.Join(root, "catalog", "itemlist.csv"),
		filepath.Join(root, "catalog", "Itemname.csv"), filepath.Join(root, "catalog", "SkillData.csv"))
	if err != nil {
		t.Fatal(err)
	}
	volatiles, err := data.LoadVolatilesWithInstances(filepath.Join(root, "content", "volatiles.json"),
		filepath.Join(root, "content", "instances.json"), filepath.Join(root, "spawns", "instances"), catalog.Items, catalog.Skills)
	if err != nil {
		t.Fatal(err)
	}
	npcs, err := data.LoadNPCs(filepath.Join(root, "npcs"))
	if err != nil {
		t.Fatal(err)
	}
	rates, err := data.LoadDropRates(filepath.Join(root, "content", "droprate.json"))
	if err != nil {
		t.Fatal(err)
	}
	if rates[56] != 1 {
		t.Fatalf("slot 56 deveria ser garantido, rate=%d", rates[56])
	}

	leaders := map[string]uint16{
		"Aparicao@": 4117, "Carb_Invasor@": 4118, "Cav_Kaizen": 4119,
		"HydraOuro@": 4120, "DarkElgMaster": 4121,
	}
	followers := map[string]uint16{
		"Esqueleto@": 4117, "Carb_Invasor_": 4118,
		"EsqGuerreiro@": 4119, "Hydra@": 4120,
	}
	seen := make(map[string]bool)
	for i := range npcs {
		npc := &npcs[i]
		if item, ok := leaders[npc.Name]; ok {
			seen[npc.Name] = true
			if len(npc.Carry) <= 56 || npc.Carry[56].Index != item {
				t.Fatalf("%s deveria carregar %d no slot 56", npc.Name, item)
			}
			rule, code, registered := volatiles.Rule(item)
			if !registered || code != 191 || rule.Action != "quest_reward" || !rule.Consume {
				t.Fatalf("item %d sem quest_reward Vol 191: %+v code=%d", item, rule, code)
			}
			t.Run(npc.Name+"/gold fairy", func(t *testing.T) {
				w := newZoneTestWorld()
				w.items, w.volatiles, w.dropRates = catalog.Items, volatiles, rates
				p := &Player{Char: &model.Char{}}
				p.Char.Equip[fairySlot] = model.Item{Index: goldFairyIndex}
				dropper := *npc
				dropper.Carry = make([]model.Item, 57)
				dropper.Carry[56] = npc.Carry[56]
				units := itemStackAmount(dropper.Carry[56])
				m := &Mob{Def: &dropper}

				first, second := w.planMobDrops(p, m), w.planMobDrops(p, m)
				if len(first) != 1 || len(second) != 1 || second[0].inventoryPos != 0 ||
					p.Char.Inv[0].Index != item || itemStackAmount(p.Char.Inv[0]) != 2*units || p.Char.Inv[1].Index != 0 {
					t.Fatalf("quest drops of %d units each did not form one stack", units)
				}
				p.Char.Equip[fairySlot] = model.Item{Index: goldFairyIndex, ExpiresUnix: w.now().Unix() - 1}
				if third := w.planMobDrops(p, m); len(third) != 1 || third[0].inventoryPos != 1 ||
					itemStackAmount(p.Char.Inv[0]) != 2*units || p.Char.Inv[1].Index != item ||
					itemStackAmount(p.Char.Inv[1]) != units {
					t.Fatal("an expired fairy grouped a quest drop")
				}
			})
		}
		if item, ok := followers[npc.Name]; ok {
			if len(npc.Carry) <= 8 || npc.Carry[8].Index != item {
				t.Fatalf("native follower %s must retain box %d at slot 8", npc.Name, item)
			}
		}
	}
	if len(seen) != len(leaders) {
		t.Fatalf("lideres encontrados=%v, esperava %d", seen, len(leaders))
	}

}

func TestQuestsComplementaresConfirmadasNaSource(t *testing.T) {
	quests, err := data.LoadQuests(filepath.Join("..", "..", "data", "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	byNPC := make(map[string]model.QuestDef, len(quests.Quests))
	for _, quest := range quests.Quests {
		byNPC[quest.NPC] = quest
	}
	royal := byNPC["Drill_Master"]
	if !royal.Repeatable || !royal.Requires.MortalOnly ||
		royal.Requires.MinLevel != 199 || royal.Requires.MaxLevel != 253 ||
		royal.Rewards.Teleport == nil || royal.Rewards.Teleport.X != 1740 ||
		royal.Rewards.Teleport.Y != 1725 {
		t.Fatalf("QUEST_CAPAREAL divergiu do WYD 7.48: %+v", royal)
	}
	ameria := byNPC["Priest_Ameria"]
	if !ameria.Repeatable || !ameria.Requires.MortalOnly ||
		ameria.Requires.MinLevel != 119 || ameria.Requires.MaxLevel != 123 ||
		len(ameria.Consumes) != 1 || ameria.Consumes[0].Index != 4125 ||
		len(ameria.Rewards.Items) != 1 || ameria.Rewards.Items[0].Index != 4126 {
		t.Fatalf("AMELIA/Priest Ameria divergiu do WYD 7.48: %+v", ameria)
	}
}

// Entry tickets must remain obtainable from enabled world generators.
// lacunasDeFonte sao itens consumidos por quest que hoje NAO tem como ser
// obtidos. Ficam listados em vez de silenciados: o teste registra cada um no
// log, e RECLAMA se algum ganhar fonte e ninguem tirar daqui -- assim a lista
// so encolhe.
//
// Esta vazia. O 4125 (Balance's_Piece) esteve aqui por engano meu: eu havia
// procurado o item no MobDropList do WYD 7.48 pelo nome sem o acento de
// "Equilibrio" e concluido que nao existia fonte. Ele dropa do InionTrollChief,
// nos slots 9 e 10, exatamente como o 4123 dropa do NainTrollChief.
var lacunasDeFonte = map[uint16]string{}

func TestItensDeEntradaTemFonteViva(t *testing.T) {
	root := filepath.Join("..", "..", "data")

	quests, err := data.LoadQuests(filepath.Join(root, "content", "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	npcs, err := data.LoadNPCs(filepath.Join(root, "npcs"))
	if err != nil {
		t.Fatal(err)
	}
	geners, err := data.LoadChannelNPCGener(filepath.Join(root, "spawns", "NPCGener.txt"))
	if err != nil {
		t.Fatal(err)
	}

	// Quem realmente nasce no mundo: lider e follower de gerador habilitado.
	vivos := make(map[string]bool)
	for _, g := range geners {
		if !g.Enabled || g.MaxNumMob <= 0 {
			continue
		}
		for _, nome := range []string{g.Leader, g.Follower} {
			if nome != "" {
				vivos[generName(nome)] = true
			}
		}
	}
	if len(vivos) == 0 {
		t.Fatal("nenhum mob vivo lido do NPCGener; o teste nao provaria nada")
	}

	// Vale para o que a quest CONSOME e para o que ela apenas EXIGE: nos dois
	// casos o jogador precisa conseguir o item em algum lugar.
	for i := range quests.Quests {
		quest := &quests.Quests[i]
		exigidos := append(append([]model.QuestItem(nil), quest.Consumes...),
			quest.Requires.Items...)
		vistos := make(map[uint16]bool, len(exigidos))
		for _, consumido := range exigidos {
			if vistos[consumido.Index] {
				continue
			}
			vistos[consumido.Index] = true
			var fontes, fontesVivas []string
			for j := range npcs {
				for _, carregado := range npcs[j].Carry {
					if carregado.Index != consumido.Index {
						continue
					}
					nome := generName(npcs[j].Name)
					fontes = append(fontes, nome)
					if vivos[nome] {
						fontesVivas = append(fontesVivas, nome)
					}
					break
				}
			}
			motivo, conhecida := lacunasDeFonte[consumido.Index]
			temFonte := len(fontesVivas) > 0

			if conhecida && temFonte {
				t.Errorf("o item %d ganhou fonte (%v): tire-o de lacunasDeFonte",
					consumido.Index, fontesVivas)
				continue
			}
			if conhecida {
				t.Logf("LACUNA CONHECIDA: quest %d (%s) consome o item %d -- %s",
					quest.ID, quest.NPC, consumido.Index, motivo)
				continue
			}
			if len(fontes) == 0 {
				t.Errorf("quest %d (%s) consome o item %d, que NENHUM mob dropa",
					quest.ID, quest.NPC, consumido.Index)
				continue
			}
			if !temFonte {
				t.Errorf("quest %d (%s) consome o item %d, que so dropa de mob que "+
					"nao nasce no mundo: %v", quest.ID, quest.NPC, consumido.Index, fontes)
			}
		}
	}
}
