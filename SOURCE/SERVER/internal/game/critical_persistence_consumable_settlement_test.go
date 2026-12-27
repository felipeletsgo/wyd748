package game

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

const settlementCapeUID = "0123456789abcdef0123456789abcdef"

func TestCriticalWarriorSealScoreSurvivesDisconnect(t *testing.T) {
	catalog, err := data.LoadCatalog("../../data/catalog/itemlist.csv", "../../data/catalog/Itemname.csv", "../../data/catalog/SkillData.csv")
	if err != nil {
		t.Fatal(err)
	}
	for _, full := range []bool{true, false} {
		t.Run(fmt.Sprintf("full-%t", full), func(t *testing.T) {
			w, p, _, _, backend, queue, release := criticalTreasuryFixture(t, 100)
			_, request := configureCriticalConsumableSettlement(w, p, "warrior-seal-blue")
			w.items = catalog.Items
			p.Char.Equip[model.CapeSlot].Eff = [6]byte{}
			p.Char.GuildID, p.Char.GuildRank = 0, 0
			p.Char.CapeEmblem = 1
			w.recalcPlayer(p.Char)
			oldCap := playerMaxHP(p.Char)
			wantHP := oldCap + 100 // Elite blue cape adds 200 HP in place of 100.
			if !full {
				wantHP = p.Char.Score.MaxHP / 2
				setPlayerCurHP(p.Char, wantHP)
			}
			mp := playerCurMP(p.Char)
			ch, score, session := p.Char, p.Char.Score, p.Session
			before := cloneCharacterState(ch)
			w.onUseItem(session, request)
			proposed := awaitCriticalWrite(t, backend.entered)
			w.handle(command{s: session})
			w.resumeCriticalDisconnects(1)
			if !session.IsClosed() || w.players[session] != p || len(backend.entered) != 0 ||
				!reflect.DeepEqual(*ch, before) || session.QueuedPacketsForTest() != 0 {
				t.Fatal("held use must retain ownership without changing or publishing the score")
			}
			release()
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			if got := playerMaxHP(ch); got != oldCap+100 {
				t.Errorf("retained character max HP = %d, want %d", got, oldCap+100)
			}
			if p.Char != ch || ch.Score != score || playerCurHP(ch) != wantHP || playerCurMP(ch) != mp ||
				ch.Equip[model.CapeSlot].Index != 3191 || counterBalance(p, fameCounter) != 10 {
				t.Errorf("acknowledgement left HP/MP %d/%d, want %d/%d, with the same character and its earned cape",
					playerCurHP(ch), playerCurMP(ch), wantHP, mp)
			}
			prepared := &proposed.accounts[0].Chars[0]
			if playerMaxHP(prepared) != oldCap+100 || playerCurHP(prepared) != wantHP ||
				*prepared.Score != *ch.Score || session.QueuedPacketsForTest() != 0 {
				t.Error("prepared score differed from the accepted transition or sent to a closed session")
			}
			w.resumeCriticalDisconnects(1)
			final := awaitCriticalWrite(t, backend.entered)
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			w.resumeCriticalDisconnects(1)
			if w.players[session] != nil || len(queue.pending) != 0 {
				t.Fatal("final save did not release the old connection")
			}

			// Round-trip the durable account format, which omits RuntimeScore,
			// then select the character through the ordinary world entry path.
			payload, err := json.Marshal(final.accounts[0])
			if err != nil {
				t.Fatal(err)
			}
			nextWorld, next, nextSession := newEnterWorldPlayer(t, 1, 1)
			var saved model.Account
			if err := json.Unmarshal(payload, &saved); err != nil {
				t.Fatal(err)
			}
			next.Account = &saved
			nextWorld.items = catalog.Items
			nextWorld.store = &charStateMemoryStore{state: final.character.state}
			nextWorld.onEnterWorld(nextSession, enterWorldPacket(0))
			if !next.InWorld || playerCurHP(next.Char) != wantHP || playerMaxHP(next.Char) != oldCap+100 ||
				playerCurMP(next.Char) != mp || counterBalance(next, fameCounter) != 10 {
				t.Fatalf("reloaded HP %d/%d and MP %d, want %d/%d and %d with the committed fame",
					playerCurHP(next.Char), playerMaxHP(next.Char), playerCurMP(next.Char), wantHP, oldCap+100, mp)
			}
		})
	}
}

var criticalConsumableSettlementActions = []string{
	"firework", "chaos_remission", "magical_pill", "learn_special_skill", "restore", "gold", "save_position", "disabled",
	"buff", "face_transform", "face_restore", "grant_counter", "grant_counter_once", "timed_access", "loot_box", "mount_revive",
	"refine", "refine-failure", "refine-earring", "refine-earring-failure", "refine_set", "tint", "untint", "repliction", "mount-longevity", "mount-longevity_restore",
	"mount-level_set", "mount-hatch", "incubation", "incubation-failure",
	"teleport", "recall", "warp_saved", "hunting_teleport", "territory_pass",
	"warrior-seal-white", "warrior-seal-blue", "warrior-seal-red",
}

// Exercise real MSG_UseItem dispatch rather than bypassing its registered-item
// and pre-cancellation boundaries with a direct producer call.
func configureCriticalConsumableSettlement(w *World, p *Player, operation string) (model.VolatileRule, []byte) {
	p.Char.Inv, p.Char.Equip = [64]model.Item{}, [16]model.Item{}
	p.Char.Class, p.Char.Score.Level, p.Char.Exp, p.Char.Evolution = 0, 100, mortalNextLevel[100], "mortal"
	p.Char.Gold, p.Char.CP = 1000, 0
	p.Char.Inv[0] = model.Item{Index: 900, UID: "consumable-source"}
	w.items = map[uint16]model.ItemDef{900: {Index: 900}, 901: {Index: 901, Name: "Reward"}}
	w.volatiles = model.VolatileCatalog{Items: map[uint16]model.VolatileRule{}, ItemCodes: map[uint16]int{900: 1}}
	w.rng = fixedRNG{value: 0}
	rule := model.VolatileRule{Action: operation, Consume: true}
	packet := useItemPacket(0, 0)
	switch operation {
	case "warrior-seal-white", "warrior-seal-blue", "warrior-seal-red":
		rule.Action = "grant_counter"
		rule.Counters = map[string]uint32{fameCounter: 10}
		p.Char.Score.Level = 354
		p.Char.Inv[0] = model.Item{Index: warriorSealItem, UID: "warrior-seal-source"}
		cape := map[string]uint16{"warrior-seal-blue": 545, "warrior-seal-red": 544}[operation]
		if cape != 0 {
			p.Char.Equip[model.CapeSlot] = model.Item{Index: cape, UID: settlementCapeUID, Eff: [6]byte{43, 9}}
		}
		w.items[warriorSealItem] = model.ItemDef{Index: warriorSealItem}
		w.volatiles.Items[warriorSealItem], w.volatiles.ItemCodes[warriorSealItem] = rule, 199
	case "teleport", "recall", "warp_saved", "hunting_teleport", "territory_pass":
		if operation == "recall" {
			p.Char.Score.Merchant = 0x1C5 // Nippleheim; guild owns Armia in this fixture.
		}
		rule.X, rule.Y = cityWarZones[1].exitX, cityWarZones[1].exitY
		if operation == "warp_saved" {
			rule.X, rule.Y = 2300, 2301
		}
		rule.RequiredEvolution = "mortal"
		p.Char.SavedX, p.Char.SavedY = rule.X, rule.Y
		if operation == "hunting_teleport" {
			for i := 0; i < 10; i++ {
				rule.Destinations = append(rule.Destinations, model.VolatileDestination{X: rule.X, Y: rule.Y})
			}
			binary.LittleEndian.PutUint32(packet[32:36], 1)
		}
	case "learn_special_skill":
		rule.LearnedBit = 25
	case "restore":
		rule.HP, rule.MP = 10, 10
	case "gold":
		rule.Gold = 100
	case "save_position":
		p.X, p.Y, p.Char.X, p.Char.Y = 2300, 2301, 2300, 2301
		w.updatePlayerSpatial(p)
		p.Char.SavedX, p.Char.SavedY = 1, 2
	case "buff":
		rule.AffectType, rule.DurationUnits = 39, 900
		rule.Accumulate, rule.MaxDurationUnits = true, 10800
	case "face_transform", "face_restore":
		rule.FaceMesh, rule.DurationUnits = 202, 10
		if operation == "face_restore" {
			setFaceAffectAt(p.Char, 202, 10, w.now())
		}
	case "grant_counter", "grant_counter_once":
		rule.Counters = map[string]uint32{"settlement-reward": 2}
		if operation == "grant_counter_once" {
			rule.RewardItems = []uint16{901}
		}
	case "timed_access":
		rule.AccessKey, rule.DurationSeconds = "settlement-access", 60
	case "loot_box":
		rule.RewardItems = []uint16{901}
	case "mount_revive", "mount-longevity", "mount-longevity_restore", "mount-level_set":
		mount := model.Item{Index: model.MountAdultBase, UID: "retained-mount"}
		mount.SetMountHP(10_000)
		mount.SetMountLongev(20)
		p.Char.Equip[mountSlot] = mount
		w.items[mount.Index] = model.ItemDef{Index: mount.Index, Price: 100}
		if operation == "mount_revive" {
			p.Char.Equip[mountSlot].SetMountHP(0)
		} else {
			rule.Action, rule.MountAction = "mount", operation[len("mount-"):]
			rule.Amount = 1
			if rule.MountAction == "level_set" {
				rule.Amount = 100
			}
		}
	case "mount-hatch", "incubation", "incubation-failure":
		p.Char.Equip[mountSlot] = model.Item{Index: model.MountEggBase, UID: "retained-egg"}
		w.items[model.MountEggBase] = model.ItemDef{Index: model.MountEggBase,
			StaticEffects: []model.StaticEffect{{Name: "EF_INCUBATE", Value: 6}}}
		if operation == "mount-hatch" {
			rule.Action, rule.MountAction = "mount", "hatch"
		} else {
			rule.Action = "refine"
			if operation == "incubation-failure" {
				w.rng = fixedRNG{value: 99}
				setEggProgress(&p.Char.Equip[mountSlot], 5)
			}
		}
		binary.LittleEndian.PutUint32(packet[20:24], placeEquip)
		binary.LittleEndian.PutUint32(packet[24:28], mountSlot)
	case "refine-earring", "refine-earring-failure":
		rule.Action, rule.RefineMax, rule.RefineTenChance = "refine", 9, 5
		w.volatiles.ItemCodes[900] = 5
		w.items[591] = model.ItemDef{Index: 591, Pos: 256}
		p.Char.Equip[8] = model.Item{Index: 591, UID: "earring-target", Eff: [6]byte{43, 9}}
		binary.LittleEndian.PutUint32(packet[20:24], placeEquip)
		binary.LittleEndian.PutUint32(packet[24:28], 8)
		if operation == "refine-earring-failure" {
			w.rng = fixedRNG{value: 99}
		}
	case "refine", "refine-failure", "refine_set", "tint", "untint", "repliction":
		p.Char.Equip[4] = model.Item{Index: 1000, UID: "equipment-target", Eff: [6]byte{43, 1}}
		w.items[1000] = model.ItemDef{Index: 1000, Pos: 4,
			StaticEffects: []model.StaticEffect{{Name: "EF_ITEMLEVEL", Value: 1}}, DynamicEffectNames: map[byte]string{43: "EF_SANC"}}
		binary.LittleEndian.PutUint32(packet[20:24], placeEquip)
		binary.LittleEndian.PutUint32(packet[24:28], 4)
		rule.RefineMax, rule.Color = 6, 116
		if operation == "refine-failure" {
			rule.Action = "refine"
			w.rng = fixedRNG{value: 99}
		}
		if operation == "untint" {
			p.Char.Equip[4].Eff[0] = 116
		}
		if operation == "refine_set" {
			rule.OnceQuestID = -123
		}
		if operation == "repliction" {
			w.volatiles.Repliction = model.ReplictionCatalog{
				Items: map[uint16]model.ReplictionItem{900: {ItemLevel: 1, MaxSanc: 6}},
				Pools: map[int][]model.ReplictionBonus{4: {{Effect1: 2, Value1: 30, Effect2: 3, Value2: 25}}},
			}
		}
	}
	w.volatiles.Items[900] = rule
	w.recalcPlayer(p.Char)
	if operation == "restore" {
		setPlayerCurHP(p.Char, playerMaxHP(p.Char)/2)
		setPlayerCurMP(p.Char, playerMaxMP(p.Char)/2)
	}
	return rule, packet
}

func TestCriticalRestoreCancellation(t *testing.T) {
	for _, state := range []string{"active", "expires-now", "expired", "absent"} {
		for _, resource := range []string{"HP", "MP", "both"} {
			t.Run(state+"/"+resource, func(t *testing.T) {
				w, p, _, fallback, base, q, release := criticalTreasuryFixture(t, 0)
				rule, packet := configureCriticalConsumableSettlement(w, p, "restore")
				if resource == "HP" {
					rule.MP = 0
				} else if resource == "MP" {
					rule.HP = 0
				}
				w.volatiles.Items[900] = rule
				switch state {
				case "active":
					p.Char.Affects[0] = model.Affect{Type: affectCancellation, ExpiresAt: w.now().Add(time.Minute)}
				case "expires-now":
					p.Char.Affects[0] = model.Affect{Type: affectCancellation, ExpiresAt: w.now()}
				case "expired":
					p.Char.Affects[0] = model.Affect{Type: affectCancellation, ExpiresAt: w.now().Add(-time.Second)}
				}
				before, cooldown := accountStateSnapshot(p.Account), p.PotionReadyAt
				hp, mp := playerCurHP(p.Char), playerCurMP(p.Char)
				packets := p.Session.QueuedPacketsForTest()
				w.onUseItem(p.Session, packet)
				if state == "active" {
					// Repeated optimistic use must resync the slot without admission.
					w.onUseItem(p.Session, packet)
					w.onUseItem(p.Session, packet)
					if len(q.pending) != 0 || w.criticalPlayerReserved(p) ||
						!reflect.DeepEqual(accountStateSnapshot(p.Account), before) || p.PotionReadyAt != cooldown {
						t.Fatal("Cancellation admitted a potion or changed account state or cooldown")
					}
					if p.Session.QueuedPacketsForTest() != packets+3 {
						t.Fatal("Cancellation rejection did not resync each optimistic use")
					}
				} else {
					proposal := awaitCriticalWrite(t, base.entered)
					prepared := &proposal.accounts[0].Chars[p.CharSlot]
					if playerCurHP(prepared) != hp+uint32(rule.HP) || playerCurMP(prepared) != mp+uint32(rule.MP) || prepared.Inv[0].Index != 0 {
						t.Fatal("inactive Cancellation changed the durable potion result")
					}
					if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || p.PotionReadyAt != cooldown {
						t.Fatal("potion changed actor state before durable acknowledgement")
					}
					release()
					awaitReadyCriticalResults(t, q, 1)
					w.processCriticalCompletions(1)
					if playerCurHP(p.Char) != hp+uint32(rule.HP) || playerCurMP(p.Char) != mp+uint32(rule.MP) ||
						p.Char.Inv[0].Index != 0 || p.PotionReadyAt != w.now().Add(potionRestore{rule.HP, rule.MP}.cooldown()) || len(q.pending) != 0 || w.criticalPlayerReserved(p) {
						t.Fatal("committed potion lost its result, consumption, cooldown or reservation cleanup")
					}
				}
				if fallback.saves != 0 || fallback.gameSaves != 0 {
					t.Fatal("potion used synchronous persistence on the World actor")
				}
			})
		}
	}
}

func TestCriticalRestoreFullResourcesAndCooldownResync(t *testing.T) {
	w, p, _, _, base, q, release := criticalTreasuryFixture(t, 0)
	_, packet := configureCriticalConsumableSettlement(w, p, "restore")
	setPlayerCurHP(p.Char, playerMaxHP(p.Char))
	setPlayerCurMP(p.Char, playerMaxMP(p.Char))
	for _, reason := range []string{"full", "cooldown"} {
		if reason == "cooldown" {
			setPlayerCurHP(p.Char, playerMaxHP(p.Char)/2)
			p.PotionReadyAt = w.now().Add(potionEarlyLimit + time.Millisecond)
		}
		before, cooldown := accountStateSnapshot(p.Account), p.PotionReadyAt
		packets := p.Session.QueuedPacketsForTest()
		w.onUseItem(p.Session, packet)
		if len(q.pending) != 0 || p.PotionReadyAt != cooldown ||
			p.Session.QueuedPacketsForTest() != packets+1 ||
			!reflect.DeepEqual(accountStateSnapshot(p.Account), before) {
			t.Fatalf("%s refusal submitted, mutated or failed to resync the slot", reason)
		}
	}
	p.PotionReadyAt = w.now().Add(potionEarlyLimit)
	w.onUseItem(p.Session, packet)
	_ = awaitCriticalWrite(t, base.entered)
	release()
	awaitReadyCriticalResults(t, q, 1)
	w.processCriticalCompletions(1)
	if !p.PotionReadyAt.After(w.now().Add(potionCooldown)) || p.Char.Inv[0].Index != 0 {
		t.Fatal("potion at the exact cooldown limit did not settle")
	}
}

func TestCriticalConsumableSettlementMatrix(t *testing.T) {
	for _, operation := range criticalConsumableSettlementActions {
		for _, outcome := range []string{"commit", "rejection", "unknown", "stale-uid"} {
			t.Run(operation+"/"+outcome, func(t *testing.T) {
				w, p, _, fallback, base, q, release := criticalTreasuryFixture(t, 100)
				w.warConfig.Enabled = false
				rule, packet := configureCriticalConsumableSettlement(w, p, operation)
				peer := criticalTinyTradePeer(t, w, p)
				account, character, score, trade, peerTrade := p.Account, p.Char, p.Char.Score, p.Trade, peer.Trade
				before, peerBefore := accountStateSnapshot(p.Account), accountStateSnapshot(peer.Account)
				coins, peerCoins := maps.Clone(p.SpecialCoins), maps.Clone(peer.SpecialCoins)
				eggUID, eggTick := p.EggIncubationUID, p.NextEggIncubationTick
				if outcome == "rejection" {
					base.failure = criticalCertifiedRejection(t)
				} else if outcome == "unknown" {
					base.failure = errors.New("consumable acknowledgement lost")
				}
				w.onUseItem(p.Session, packet)
				proposal := awaitCriticalWrite(t, base.entered)
				prepared := &proposal.accounts[0].Chars[p.CharSlot]
				if operation == "recall" && prepared.Score.Merchant != before.Chars[p.CharSlot].Score.Merchant {
					t.Fatal("recall changed the bound city")
				}
				if strings.HasPrefix(operation, "warrior-seal-") {
					want := map[string]uint16{"warrior-seal-white": 3193, "warrior-seal-blue": 3191, "warrior-seal-red": 3192}[operation]
					cape := prepared.Equip[model.CapeSlot]
					if cape.Index != want || cape.UID == "" || cape.Eff != [6]byte{} ||
						operation != "warrior-seal-white" && cape.UID != settlementCapeUID {
						t.Fatalf("Warrior's Seal proposal has the wrong cape or identity: %+v", cape)
					}
				}
				if operation == "refine-earring" || operation == "refine-earring-failure" {
					if operation == "refine-earring-failure" {
						if prepared.Equip[8] != (model.Item{}) {
							t.Fatal("failed earring refinement did not destroy the earring")
						}
					} else if itemSanc(prepared.Equip[8]) != 10 || prepared.Equip[8].UID != "earring-target" {
						t.Fatal("earring proposal lost its refinement result or identity")
					}
				}
				if len(proposal.accounts) != 2 || !reflect.DeepEqual(proposal.accounts[1], accountPersistenceSnapshot(peerBefore)) ||
					prepared.Inv[0].Index != 0 && operation != "loot_box" && operation != "grant_counter_once" {
					t.Fatal("consumable proposal lost consumption or its reciprocal account")
				}
				if criticalSidecarConsumable(rule.Action) || rule.Action == "refine_set" {
					if proposal.character == nil || proposal.character.uid != p.Char.UID || proposal.character.state == nil {
						t.Fatal("consumable lost its atomic sidecar")
					}
				}
				if operation == "loot_box" || operation == "grant_counter_once" {
					if prepared.Inv[0].Index != 901 || prepared.Inv[0].UID == "" || prepared.Inv[0].UID == "consumable-source" {
						t.Fatal("reward did not replace the consumed unit with one private identity")
					}
				}
				for _, phase := range []string{"held", "completed-unacknowledged"} {
					if phase == "completed-unacknowledged" {
						release()
						awaitReadyCriticalResults(t, q, 1)
					}
					w.onUseItem(p.Session, packet)
					w.cancelTrade(peer, "competing cancellation")
					w.tickTrades(w.now().Add(time.Hour))
					if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || !reflect.DeepEqual(accountStateSnapshot(peer.Account), peerBefore) ||
						!maps.Equal(p.SpecialCoins, coins) || !maps.Equal(peer.SpecialCoins, peerCoins) || p.Trade != trade || peer.Trade != peerTrade ||
						!p.PotionReadyAt.IsZero() || p.EggIncubationUID != eggUID || p.NextEggIncubationTick != eggTick ||
						len(base.entered) != 0 || p.Session.QueuedPacketsForTest() != 0 || peer.Session.QueuedPacketsForTest() != 0 {
						t.Fatalf("%s consumable changed or published retained state", phase)
					}
				}
				if outcome == "stale-uid" {
					p.Char.UID = "replacement-character"
					before = accountStateSnapshot(p.Account)
				}
				w.processCriticalCompletions(1)
				if outcome == "commit" {
					if operation == "recall" && (p.X != homeCityZones[0].guildReturnX || p.Y != homeCityZones[0].guildReturnY) {
						t.Fatal("recall did not use the guild territory")
					}
					if w.shuttingDown || len(q.pending) != 0 || p.Account != account || p.Char != character || p.Char.Score != score ||
						!reflect.DeepEqual(accountPersistenceSnapshot(p.Account), proposal.accounts[0]) || p.Trade != nil || peer.Trade != nil ||
						p.Session.QueuedPacketsForTest() == 0 || peer.Session.QueuedPacketsForTest() == 0 {
						t.Fatal("consumable did not install exactly its acknowledged proposal preserving actor identity")
					}
					if proposal.character != nil && !reflect.DeepEqual(buildCharState(p, w.now()), proposal.character.state) {
						t.Fatal("installed sidecar differs from the committed currency, affects or quest state")
					}
					if operation == "restore" && p.PotionReadyAt.Before(w.now().Add(potionCooldown)) {
						t.Fatal("committed potion did not install its cooldown")
					}
					if operation == "incubation" || operation == "incubation-failure" {
						if p.EggIncubationUID != eggIncubationClockKey(&p.Char.Equip[mountSlot]) || p.NextEggIncubationTick != w.now().Add(eggIncubationHour) {
							t.Fatal("incubation did not start the acknowledged online clock")
						}
					}
				} else {
					if !reflect.DeepEqual(accountStateSnapshot(p.Account), before) || !reflect.DeepEqual(accountStateSnapshot(peer.Account), peerBefore) ||
						!maps.Equal(p.SpecialCoins, coins) || !maps.Equal(peer.SpecialCoins, peerCoins) || p.Trade != trade || peer.Trade != peerTrade ||
						!p.PotionReadyAt.IsZero() || p.EggIncubationUID != eggUID || p.NextEggIncubationTick != eggTick {
						t.Fatal("failed consumable installed an unverified effect or released trade state")
					}
					if outcome == "rejection" {
						if w.shuttingDown || len(q.pending) != 0 || w.criticalPlayerReserved(p) || p.Session.QueuedPacketsForTest() == 0 || peer.Session.QueuedPacketsForTest() != 0 {
							t.Fatal("certified rejection did not settle failure without cancelling the trade")
						}
					} else if !w.shuttingDown || len(q.pending) != 1 || !w.criticalPlayerReserved(p) || !w.criticalPlayerReserved(peer) ||
						p.Session.QueuedPacketsForTest() != 0 || peer.Session.QueuedPacketsForTest() != 0 {
						t.Fatal("unverified outcome released fences or published success")
					}
				}
				packets := p.Session.QueuedPacketsForTest()
				w.processCriticalCompletions(1)
				if p.Session.QueuedPacketsForTest() != packets || len(base.entered) != 0 || fallback.saves != 0 || fallback.gameSaves != 0 {
					t.Fatal("consumable completion replayed or saved on World")
				}
			})
		}
	}
}

// Dye only paints the five armor set pieces; any other target is rejected
// before a critical write is proposed, so the dye and the target stay intact.
func TestCriticalTintRejectsTargetsOutsideArmorSet(t *testing.T) {
	// Pos -1 removes the target definition (unknown item).
	for _, pos := range []int{4, 64, 128, 192, 1 << 15, -1} {
		t.Run(fmt.Sprint(pos), func(t *testing.T) {
			w, p, _, _, _, _, _ := criticalTreasuryFixture(t, 100)
			w.warConfig.Enabled = false
			rule, packet := configureCriticalConsumableSettlement(w, p, "tint")
			if pos < 0 {
				delete(w.items, 1000)
			} else {
				def := w.items[1000]
				def.Pos = pos
				w.items[1000] = def
			}
			req, ok := parseUseItemRequest(packet)
			if !ok {
				t.Fatal("tint packet did not parse")
			}
			err := w.queueEquipmentConsumable(p, 0, req, rule)
			var rejection *nativeConsumableRejection
			rejected := errors.As(err, &rejection) && rejection.message == tintSetOnlyMessage
			if pos == 4 && (err != nil || rejected) {
				t.Fatalf("armor piece tint was rejected: %v", err)
			}
			if pos != 4 && !rejected {
				t.Fatalf("non-set tint was admitted: %v", err)
			}
		})
	}
}
