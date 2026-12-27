package game

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"wydgo/internal/data"
	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func useItemPacket(src, dst uint32) []byte {
	pkt := make([]byte, 36)
	binary.LittleEndian.PutUint32(pkt[12:16], placeInv)
	binary.LittleEndian.PutUint32(pkt[16:20], src)
	binary.LittleEndian.PutUint32(pkt[20:24], placeInv)
	binary.LittleEndian.PutUint32(pkt[24:28], dst)
	return pkt
}

func useItemWorld(rule model.VolatileRule) (*World, *Player, *craftStore) {
	p, _ := networkedTestPlayer(1, "Consumer", 2100, 2100)
	st := &craftStore{}
	w := worldWithNetworkedPlayers(p)
	w.store = st
	w.items = map[uint16]model.ItemDef{
		100: {Index: 100, Price: 500},
		200: {Index: 200, Pos: 4},
	}
	w.volatiles = model.VolatileCatalog{
		Default:   model.VolatileRule{Action: "generic"},
		Items:     map[uint16]model.VolatileRule{100: rule},
		ItemCodes: map[uint16]int{100: 1},
	}
	p.Char.Inv[0] = model.Item{Index: 100}
	return w, p, st
}

func TestMolarConfiguredEntryAndRewardLevelRange(t *testing.T) {
	var quests model.QuestFile
	var zones model.QuestZoneFile
	var volatiles struct {
		Rules map[int]model.VolatileRule `json:"rules"`
	}
	for name, target := range map[string]any{"quests.json": &quests, "volatiles.json": &volatiles, "quest_zones.json": &zones} {
		content, err := os.ReadFile(filepath.Join("..", "..", "data", "content", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(content, target); err != nil {
			t.Fatal(err)
		}
	}
	var entry *model.QuestDef
	for i := range quests.Quests {
		if quests.Quests[i].NPC == "Gargoyle_Watcher" {
			entry = &quests.Quests[i]
		}
	}
	rule := volatiles.Rules[194]
	if entry == nil || entry.Requires.MinLevel != 200 || entry.Requires.MaxLevel != 204 ||
		!entry.Requires.MortalOnly || rule.MinLevel != 200 || rule.MaxLevelExclusive != 205 ||
		!rule.MortalOnly || rule.Action != "refine_set" || rule.OnceQuestID != -194 {
		t.Fatalf("Molar entry and reward must both require displayed Mortal levels 201..205: entry=%+v rule=%+v", entry, rule)
	}
	npcs, err := data.LoadNPCs(filepath.Join("..", "..", "data", "npcs", "Gargoyle_Watcher.json"))
	if err != nil {
		t.Fatal(err)
	}
	index, err := indexQuests(model.QuestFile{Quests: []model.QuestDef{*entry}}, npcs)
	if err != nil {
		t.Fatal(err)
	}
	if routed := (&World{questsByNPC: index}).questForNPC(&npcs[0]); routed == nil || routed.ID != entry.ID {
		t.Fatal("configured Watcher does not route to the Molar entry handler")
	}
	for _, tc := range []struct {
		name, evolution string
		level           uint32
		allowed         bool
	}{
		{name: "displayed-200", level: 199},
		{name: "displayed-201", level: 200, allowed: true},
		{name: "displayed-205", level: 204, allowed: true},
		{name: "displayed-206", level: 205},
		{name: "arch-201", level: 200, evolution: "arch"},
	} {
		t.Run(tc.name+"/entry", func(t *testing.T) {
			w, p, _, _, backend, queue, release := criticalTreasuryFixture(t, 100)
			w.questZones, w.questsByNPC = zones.Zones, index
			w.nextQuestZoneReset = w.now().Add(questZoneResetInterval)
			p.Char.Score.Level, p.Char.Evolution = tc.level, tc.evolution
			beforeX, beforeY := p.X, p.Y
			w.onQuestInteraction(p.Session, p, &Mob{Def: &npcs[0]}, entry, 1)
			if p.X != beforeX || p.Y != beforeY || p.QuestZoneEntry != "" || p.QuestZoneTimer {
				t.Fatal("entry moved or authorized the player before persistence completed")
			}
			if !tc.allowed {
				if len(queue.pending) != 0 || len(backend.entered) != 0 {
					t.Fatal("rejected entry queued persistence")
				}
				return
			}
			// Durable coordinates use the neutral login entry; the quest's
			// session destination is published only after acknowledgement.
			awaitCriticalWrite(t, backend.entered)
			release()
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			if p.X != 817 || p.Y != 4062 || p.QuestZoneEntry != entry.NPC || !p.QuestZoneTimer {
				t.Fatal("committed entry did not teleport into and authorize the Molar area")
			}
			if zone := w.questZoneAt(p.X, p.Y); zone == nil || w.questZoneViolation(p, zone) != "" {
				t.Fatal("legitimate Molar entry is rejected by the configured area guard")
			}
		})
		t.Run(tc.name, func(t *testing.T) {
			w, p, _ := useItemWorld(rule)
			p.Char.Score.Level, p.Char.Evolution = tc.level, tc.evolution
			p.Char.Equip[1] = model.Item{Index: 200}
			if reason, allowed := w.questRequirementsMet(p, entry); allowed != tc.allowed {
				t.Fatalf("entry allowed=%v, want %v: %s", allowed, tc.allowed, reason)
			}
			w.onUseItem(p.Session, useItemPacket(0, 0))
			if consumed := p.Char.Inv[0].Index == 0; consumed != tc.allowed ||
				questCompleted(p.Char, -194) != tc.allowed || (itemSanc(p.Char.Equip[1]) == 6) != tc.allowed {
				t.Fatalf("reward disagrees with entry: inventory=%+v armor=%+v completed=%v", p.Char.Inv[0], p.Char.Equip[1], questCompleted(p.Char, -194))
			}
		})
		t.Run(tc.name+"/critical", func(t *testing.T) {
			w, p, _, _, backend, queue, release := criticalTreasuryFixture(t, 100)
			_, packet := configureCriticalConsumableSettlement(w, p, "refine_set")
			w.volatiles.Items[900] = rule
			p.Char.Score.Level, p.Char.Evolution = tc.level, tc.evolution
			w.onUseItem(p.Session, packet)
			if !tc.allowed {
				if len(queue.pending) != 0 || len(backend.entered) != 0 ||
					p.Char.Inv[0].Index != 900 || questCompleted(p.Char, -194) || itemSanc(p.Char.Equip[4]) != 1 {
					t.Fatal("rejected level or evolution changed state or queued persistence")
				}
				return
			}
			proposal := awaitCriticalWrite(t, backend.entered)
			if p.Char.Inv[0].Index != 900 || questCompleted(p.Char, -194) {
				t.Fatal("reward was published before persistence completed")
			}
			prepared := &proposal.accounts[0].Chars[p.CharSlot]
			if prepared.Inv[0].Index != 0 || !questCompleted(prepared, -194) || itemSanc(prepared.Equip[4]) != 6 {
				t.Fatal("persistence proposal did not contain the Molar reward")
			}
			release()
			awaitReadyCriticalResults(t, queue, 1)
			w.processCriticalCompletions(1)
			if p.Char.Inv[0].Index != 0 || !questCompleted(p.Char, -194) || itemSanc(p.Char.Equip[4]) != 6 {
				t.Fatal("committed reward was not installed")
			}
		})
	}
}

func TestRoastChickenBonusPerPvEHit(t *testing.T) {
	catalog, volatiles := fairyDustCatalog(t)
	for _, tc := range []struct {
		name          string
		double, magic bool
		defense       uint32
		want          uint32
	}{
		{"physical", false, false, 400, 1198},
		{"double", true, false, 400, 2396},
		{"minimum magic", false, true, 100000, 2001},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			w.store = &atomicCharStateMemoryStore{}
			w.items, w.volatiles, w.rng = catalog.Items, volatiles, fixedRNG{}
			p.Char.Inv[0] = model.Item{Index: 3314, UID: "11111111111141118111111111103314",
				Eff: [6]byte{effectAmount, 5, model.EffectNoTrade, 1}}
			w.onUseItem(p.Session, useItemPacket(0, 0))
			if itemStackAmount(p.Char.Inv[0]) != 4 || activePlayerAffectAt(p.Char, affectCourage, w.now()) == nil {
				t.Fatal("Roast Chicken did not grant Courage and consume one unit")
			}
			p.Char.Score.Attack, p.Char.Score.Accuracy = 400, 1000
			p.Char.Score.Critical, p.Char.Score.AttackRun = 0, 0
			if tc.double {
				p.Char.Score.AttackRun = 0xb0
			}
			applyScore(p.Char)
			m := combatMob(1000, p.X+1, p.Y)
			m.HP, m.Def.Score.MaxHP, m.Def.Score.Defense = 10000, 10000, tc.defense
			w.mobs = append(w.mobs, m)
			w.registerMobSpatial(m)
			p.show(m.ID)
			if tc.magic {
				p.Char.Class, p.Char.LearnedSkill = 1, 1
				w.skills = map[int]model.SkillDef{24: {Index: 24, InstanceType: 2, InstanceValue: 100,
					Range: 6, MaxTarget: 1, Aggressive: 1}}
				w.onSkillAttack(p, skillCastRequest{Skill: 24, TargetID: m.ID})
			} else {
				w.onAttack(p.Session, physicalAttackPacket(1000, m.ID, m.X, m.Y))
			}
			if lost := 10000 - m.HP; lost != tc.want {
				t.Fatalf("lost %d HP, want %d", lost, tc.want)
			}
			if !tc.double {
				return
			}
			for {
				packet, ok := p.Session.DequeuePacketForTest()
				if !ok || !wire.Decrypt(packet) {
					t.Fatal("missing double hit packet")
				}
				if binary.LittleEndian.Uint16(packet[4:]) == wire.OpAttackOne {
					if len(packet) < 52 || packet[31]&1 == 0 || binary.LittleEndian.Uint32(packet[48:]) != tc.want {
						t.Fatalf("unexpected double hit packet: %x", packet)
					}
					break
				}
			}
		})
	}
}

func TestBuffConsumablesPersistSourceUIDAndAbsoluteExpiration(t *testing.T) {
	now := time.Unix(2_000_000_000, 0)

	t.Run("experience box consumes last unit and tracks its UID", func(t *testing.T) {
		rule := model.VolatileRule{Action: "buff", Consume: true, AffectType: 39,
			DurationUnits: 900, Accumulate: true, MaxDurationUnits: 10800}
		w, p, _ := useItemWorld(rule)
		w.clock = newFakeClock(now)
		st := &atomicCharStateMemoryStore{}
		w.store = st
		const uid = "11111111111141118111111111104140"
		p.Char.Inv[0] = model.Item{Index: 4140, UID: uid}
		w.items = map[uint16]model.ItemDef{4140: {Index: 4140}}
		w.volatiles.Items = map[uint16]model.VolatileRule{4140: rule}
		w.volatiles.ItemCodes = map[uint16]int{4140: 198}

		w.onUseItem(p.Session, useItemPacket(0, 0))

		a := activePlayerAffectAt(p.Char, 39, now)
		if p.Char.Inv[0] != (model.Item{}) || a == nil ||
			a.SourceItemUID != uid || a.SourceItemIndex != 4140 ||
			a.ExpiresAt.Unix() != now.Add(2*time.Hour).Unix() {
			t.Fatalf("incomplete EXP box effect: item=%+v affect=%+v", p.Char.Inv[0], a)
		}
		if st.atomicSaves != 1 || st.state == nil || len(st.state.Affects) != 1 ||
			st.state.Affects[0].SourceItemUID != uid ||
			st.state.Affects[0].ExpiresUnix != now.Add(2*time.Hour).Unix() ||
			st.accountSnapshot.Chars[0].Inv[0] != (model.Item{}) {
			t.Fatalf("incorrect atomic EXP box snapshot: saves=%d state=%+v account=%+v",
				st.atomicSaves, st.state, st.accountSnapshot)
		}
		// Persisting the affect is not enough: verify that authoritative EXP
		// rewards recognize the same absolute deadline while it is active.
		if got := expWithDoubleBuffAt(p.Char, 100, now); got != 200 {
			t.Fatalf("EXP box persisted without doubling the reward: got=%d want=200", got)
		}
	})

	t.Run("meat decrements stack without changing UID", func(t *testing.T) {
		rule := model.VolatileRule{Action: "buff", Consume: true, AffectType: 30,
			DurationUnits: 1800, Accumulate: true, MaxDurationUnits: 10800}
		w, p, _ := useItemWorld(rule)
		w.clock = newFakeClock(now)
		st := &atomicCharStateMemoryStore{}
		w.store = st
		const uid = "11111111111141118111111111100498"
		p.Char.Inv[0] = model.Item{Index: 498, UID: uid, Eff: [6]byte{effectAmount, 5}}
		w.items = map[uint16]model.ItemDef{498: {Index: 498}}
		w.volatiles.Items = map[uint16]model.VolatileRule{498: rule}
		w.volatiles.ItemCodes = map[uint16]int{498: 62}

		w.onUseItem(p.Session, useItemPacket(0, 0))

		a := activePlayerAffectAt(p.Char, 30, now)
		if itemStackAmount(p.Char.Inv[0]) != 4 || p.Char.Inv[0].UID != uid ||
			a == nil || a.SourceItemUID != uid || a.SourceItemIndex != 498 ||
			a.ExpiresAt.Unix() != now.Add(4*time.Hour).Unix() {
			t.Fatalf("incorrect Meat stack/affect: item=%+v affect=%+v", p.Char.Inv[0], a)
		}
		if st.atomicSaves != 1 || st.accountSnapshot.Chars[0].Inv[0].UID != uid ||
			itemStackAmount(st.accountSnapshot.Chars[0].Inv[0]) != 4 ||
			st.state.Affects[0].SourceItemUID != uid {
			t.Fatalf("incorrect atomic stack snapshot: state=%+v account=%+v",
				st.state, st.accountSnapshot)
		}
		// PvE damage reads Courage outside RuntimeScore; test both damage paths
		// to prevent a persisted buff that has no combat effect.
		if got := applyCouragePvEDamageAt(p.Char, 100, false, now); got != 1100 {
			t.Fatalf("Meat did not apply physical Courage: got=%d want=1100", got)
		}
		if got := applyCouragePvEDamageAt(p.Char, 100, true, now); got != 2100 {
			t.Fatalf("Meat did not apply magical Courage: got=%d want=2100", got)
		}
	})

	t.Run("love candy applies four affects from one UID", func(t *testing.T) {
		rule := model.VolatileRule{Action: "buff", Consume: true, Affects: []model.VolatileAffect{
			{SkillID: 43, Level: 320, DurationUnits: 320},
			{SkillID: 44, Level: 320, DurationUnits: 320},
			{SkillID: 45, Level: 320, DurationUnits: 320},
			{SkillID: 41, Level: 320, DurationUnits: 320},
		}}
		w, p, _ := useItemWorld(rule)
		w.clock = newFakeClock(now)
		w.skills = map[int]model.SkillDef{
			43: {AffectType: 11, AffectValue: 15}, 44: {AffectType: 9, AffectValue: 90},
			45: {AffectType: 15, AffectValue: 7}, 41: {AffectType: 2, AffectValue: 1},
		}
		st := &atomicCharStateMemoryStore{}
		w.store = st
		const uid = "11111111111141118111111111104145"
		p.Char.Inv[0] = model.Item{Index: 4145, UID: uid, Eff: [6]byte{effectAmount, 10}}
		w.items = map[uint16]model.ItemDef{4145: {Index: 4145}}
		w.volatiles.Items = map[uint16]model.VolatileRule{4145: rule}
		w.volatiles.ItemCodes = map[uint16]int{4145: 67}

		w.onUseItem(p.Session, useItemPacket(0, 0))

		for _, typ := range []byte{11, 9, 15, 2} {
			a := activePlayerAffectAt(p.Char, typ, now)
			if a == nil || a.SourceItemUID != uid || a.SourceItemIndex != 4145 {
				t.Fatalf("affect %d has no candy source: %+v", typ, a)
			}
		}
		if itemStackAmount(p.Char.Inv[0]) != 9 || len(st.state.Affects) != 4 {
			t.Fatalf("candy did not commit the atomic batch: item=%+v state=%+v", p.Char.Inv[0], st.state)
		}
		for _, persisted := range st.state.Affects {
			if persisted.SourceItemUID != uid || persisted.SourceItemIndex != 4145 {
				t.Fatalf("persisted affect has no common source: %+v", persisted)
			}
		}
		// Love Candy must materialize all four effects in the runtime score.
		// Recalculate a clone without affects to isolate the item bonus from
		// normal character attribute/equipment recalculation.
		withoutCandy := cloneCharacterState(p.Char)
		withoutCandy.Affects = [16]model.Affect{}
		withoutCandy.RuntimeScore = nil
		w.recalcPlayer(&withoutCandy)
		base := effectiveScore(&withoutCandy)
		got := effectiveScore(p.Char)
		// Magic Weapon level 320 on a non-Foema holder: (attack + 121) x 1.05.
		if got.Defense != base.Defense+121 || got.Attack != (base.Attack+121)*105/100 {
			t.Fatalf("candy did not change defense/attack: base=%+v got=%+v", base, got)
		}
		for branch := range got.Mastery {
			if got.Mastery[branch] != base.Mastery[branch]+39 {
				t.Fatalf("candy did not change mastery[%d]: base=%d got=%d",
					branch, base.Mastery[branch], got.Mastery[branch])
			}
		}
		wantRun := uint32(minInt(15, int(base.AttackRun&0x0F)+1))
		if got.AttackRun&0x0F != wantRun || got.AttackRun&0xF0 != base.AttackRun&0xF0 {
			t.Fatalf("candy did not change movement correctly: base=%#x got=%#x wantRun=%d",
				base.AttackRun, got.AttackRun, wantRun)
		}
	})

	t.Run("failed atomic save restores item and all affects", func(t *testing.T) {
		rule := model.VolatileRule{Action: "buff", Consume: true, AffectType: 39,
			DurationUnits: 900, Accumulate: true, MaxDurationUnits: 10800}
		w, p, _ := useItemWorld(rule)
		w.clock = newFakeClock(now)
		st := &atomicCharStateMemoryStore{atomicErr: errors.New("postgres unavailable")}
		w.store = st
		const uid = "11111111111141118111111111104140"
		p.Char.Inv[0] = model.Item{Index: 4140, UID: uid}
		w.items = map[uint16]model.ItemDef{4140: {Index: 4140}}
		w.volatiles.Items = map[uint16]model.VolatileRule{4140: rule}
		w.volatiles.ItemCodes = map[uint16]int{4140: 198}

		w.onUseItem(p.Session, useItemPacket(0, 0))

		if p.Char.Inv[0].Index != 4140 || p.Char.Inv[0].UID != uid ||
			activePlayerAffectAt(p.Char, 39, now) != nil {
			t.Fatalf("PostgreSQL rollback left partial state: item=%+v affects=%+v",
				p.Char.Inv[0], p.Char.Affects)
		}
	})
}

func TestLaktoreriumPowderConsumesOnlyCommittedValidAttempts(t *testing.T) {
	newWorld := func(index uint16, powder model.Item) (*World, *Player, *craftStore, []byte) {
		rule := model.VolatileRule{Action: "refine", Consume: true, RefineMax: 9}
		w, p, st := useItemWorld(rule)
		p.Char.Inv[0] = powder
		p.Char.Equip[4] = model.Item{Index: 200, UID: "22222222222242228222222222200200"}
		w.items = map[uint16]model.ItemDef{
			index: {Index: index},
			200:   {Index: 200, Pos: 4},
		}
		w.volatiles.Items = map[uint16]model.VolatileRule{index: rule}
		w.volatiles.ItemCodes = map[uint16]int{index: 5}
		pkt := useItemPacket(0, 4)
		binary.LittleEndian.PutUint32(pkt[20:24], placeEquip)
		return w, p, st, pkt
	}

	t.Run("item 413 last unit disappears after successful commit", func(t *testing.T) {
		const uid = "11111111111141118111111111100413"
		w, p, st, pkt := newWorld(413, model.Item{Index: 413, UID: uid})
		w.rng = fixedRNG{value: 0}
		var logs bytes.Buffer
		oldWriter := log.Writer()
		log.SetOutput(&logs)
		t.Cleanup(func() { log.SetOutput(oldWriter) })

		w.onUseItem(p.Session, pkt)

		if p.Char.Inv[0] != (model.Item{}) || itemSanc(p.Char.Equip[4]) != 1 ||
			p.Char.Equip[4].UID != "22222222222242228222222222200200" || st.saves != 1 {
			t.Fatalf("committed refinement did not consume one unit: powder=%+v target=%+v saves=%d",
				p.Char.Inv[0], p.Char.Equip[4], st.saves)
		}
		if got := logs.String(); !strings.Contains(got, "consumed=true remaining=0") {
			t.Fatalf("last-powder audit did not record an empty stack: %q", got)
		}
	})

	t.Run("item 4141 failed roll still decrements the committed stack", func(t *testing.T) {
		const uid = "11111111111141118111111111104141"
		powder := model.Item{Index: 4141, UID: uid, Eff: [6]byte{effectAmount, 2}}
		w, p, st, pkt := newWorld(4141, powder)
		// +0 has an authoritative 100% chance; start at +1 so that roll
		// 100 fails against 95 without depending on randomness.
		if !setItemSanc(&p.Char.Equip[4], 1) {
			t.Fatal("fixture has no EF_SANC slot")
		}
		w.rng = fixedRNG{value: 99}

		w.onUseItem(p.Session, pkt)

		if p.Char.Inv[0].Index != 4141 || p.Char.Inv[0].UID != uid ||
			itemStackAmount(p.Char.Inv[0]) != 1 || itemSanc(p.Char.Equip[4]) != 1 || st.saves != 1 {
			t.Fatalf("valid failure did not consume exactly one unit: powder=%+v target=%+v saves=%d",
				p.Char.Inv[0], p.Char.Equip[4], st.saves)
		}
	})

	t.Run("invalid target and refinement ceiling preserve the powder", func(t *testing.T) {
		const uid = "11111111111141118111111111104141"
		for _, tc := range []struct {
			name    string
			prepare func(*Player, []byte)
		}{
			{name: "inventory target", prepare: func(_ *Player, pkt []byte) {
				binary.LittleEndian.PutUint32(pkt[20:24], placeInv)
			}},
			{name: "plus nine", prepare: func(p *Player, _ []byte) {
				if !setItemSanc(&p.Char.Equip[4], 9) {
					t.Fatal("fixture has no EF_SANC slot")
				}
			}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				powder := model.Item{Index: 4141, UID: uid}
				w, p, st, pkt := newWorld(4141, powder)
				tc.prepare(p, pkt)

				w.onUseItem(p.Session, pkt)

				if p.Char.Inv[0] != powder || st.saves != 0 {
					t.Fatalf("invalid attempt consumed/saved the powder: powder=%+v saves=%d",
						p.Char.Inv[0], st.saves)
				}
			})
		}
	})

	t.Run("PostgreSQL failure restores powder UID and target", func(t *testing.T) {
		const uid = "11111111111141118111111111104141"
		powder := model.Item{Index: 4141, UID: uid}
		w, p, st, pkt := newWorld(4141, powder)
		beforeTarget := p.Char.Equip[4]
		w.rng = fixedRNG{value: 0}
		st.err = errors.New("postgres unavailable")

		w.onUseItem(p.Session, pkt)

		if p.Char.Inv[0] != powder || p.Char.Equip[4] != beforeTarget || st.saves != 1 {
			t.Fatalf("refinement rollback lost identity/state: powder=%+v target=%+v saves=%d",
				p.Char.Inv[0], p.Char.Equip[4], st.saves)
		}
	})
}

func TestOnUseItemRestoreGoldTeleportAndPositionActions(t *testing.T) {
	t.Run("restore", func(t *testing.T) {
		w, p, _ := useItemWorld(model.VolatileRule{Action: "restore", Consume: true, HP: 100})
		setPlayerCurHP(p.Char, 500)
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if playerCurHP(p.Char) != 600 || p.Char.Inv[0].Index != 0 || p.PotionReadyAt.IsZero() {
			t.Fatalf("restore: hp=%d item=%d last=%v",
				playerCurHP(p.Char), p.Char.Inv[0].Index, p.PotionReadyAt)
		}
	})

	t.Run("restore blocked by Cancellation", func(t *testing.T) {
		// Official TMSRVIN: affect 32 returns the potion without HP or MP.
		w, p, _ := useItemWorld(model.VolatileRule{Action: "restore", Consume: true, HP: 100})
		setPlayerCurHP(p.Char, 500)
		p.Char.Affects[0] = model.Affect{Type: affectCancellation, ExpiresAt: w.now().Add(time.Minute)}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if playerCurHP(p.Char) != 500 || p.Char.Inv[0].Index != 100 || !p.PotionReadyAt.IsZero() {
			t.Fatalf("Cancellation allowed a potion: hp=%d item=%d", playerCurHP(p.Char), p.Char.Inv[0].Index)
		}
	})

	t.Run("restore full", func(t *testing.T) {
		w, p, _ := useItemWorld(model.VolatileRule{Action: "restore", Consume: true, HP: 100})
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 {
			t.Fatal("potion was consumed at full HP")
		}
	})

	t.Run("restore rolls back item and HP when persistence fails", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "restore", Consume: true, HP: 100})
		setPlayerCurHP(p.Char, 500)
		st.err = errors.New("database unavailable")
		beforePackets := p.Session.QueuedPacketsForTest()
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if playerCurHP(p.Char) != 500 || p.Char.Inv[0].Index != 100 || !p.PotionReadyAt.IsZero() {
			t.Fatalf("incomplete potion rollback: hp=%d item=%d last=%v",
				playerCurHP(p.Char), p.Char.Inv[0].Index, p.PotionReadyAt)
		}
		if got := p.Session.QueuedPacketsForTest(); got != beforePackets+1 {
			t.Fatalf("potion rollback did not republish the slot: %d -> %d", beforePackets, got)
		}
	})

	t.Run("gold", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "gold", Consume: true, Gold: 500})
		p.Char.Gold = 100
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Gold != 600 || p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatalf("gold: total=%d item=%d saves=%d", p.Char.Gold, p.Char.Inv[0].Index, st.saves)
		}
	})

	t.Run("gold rollback resyncs source", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "gold", Consume: true, Gold: 500})
		p.Char.Gold = 100
		st.err = errors.New("database unavailable")
		beforePackets := p.Session.QueuedPacketsForTest()
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Gold != 100 || p.Char.Inv[0].Index != 100 {
			t.Fatalf("gold rollback changed state: gold=%d item=%d", p.Char.Gold, p.Char.Inv[0].Index)
		}
		if got := p.Session.QueuedPacketsForTest(); got != beforePackets+1 {
			t.Fatalf("gold rollback did not republish the slot: %d -> %d", beforePackets, got)
		}
	})

	t.Run("gold cap", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "gold", Consume: true, Gold: 500})
		p.Char.Gold = maxCharacterGold - 100
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Gold != maxCharacterGold-100 || p.Char.Inv[0].Index != 100 || st.saves != 0 {
			t.Fatal("gold bar above the cap changed state")
		}
	})

	t.Run("teleport", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "teleport", Consume: true, X: 2200, Y: 2201})
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.X != 2200 || p.Y != 2201 || p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatalf("teleport: pos=(%d,%d) item=%d saves=%d", p.X, p.Y, p.Char.Inv[0].Index, st.saves)
		}
	})

	t.Run("save and warp", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "save_position", Consume: true})
		p.X, p.Y = 2300, 2301
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.SavedX != 2300 || p.Char.SavedY != 2301 || st.saves != 1 {
			t.Fatalf("save_position: saved=(%d,%d) saves=%d", p.Char.SavedX, p.Char.SavedY, st.saves)
		}

		p.Char.Inv[0] = model.Item{Index: 100}
		w.volatiles.Items[100] = model.VolatileRule{Action: "warp_saved", Consume: true}
		p.X, p.Y = 2100, 2100
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.X != 2300 || p.Y != 2301 || st.saves != 2 {
			t.Fatalf("warp_saved: pos=(%d,%d) saves=%d", p.X, p.Y, st.saves)
		}
	})

	t.Run("save position rollback resyncs source", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "save_position", Consume: true})
		p.Char.SavedX, p.Char.SavedY = 2000, 2001
		p.X, p.Y = 2300, 2301
		st.err = errors.New("database unavailable")
		beforePackets := p.Session.QueuedPacketsForTest()
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.SavedX != 2000 || p.Char.SavedY != 2001 || p.Char.Inv[0].Index != 100 {
			t.Fatalf("save_position rollback changed state: saved=(%d,%d) item=%d",
				p.Char.SavedX, p.Char.SavedY, p.Char.Inv[0].Index)
		}
		if got := p.Session.QueuedPacketsForTest(); got != beforePackets+1 {
			t.Fatalf("save_position rollback did not republish the slot: %d -> %d", beforePackets, got)
		}
	})
}

func TestOnUseItemBuffSkillAndCosmeticActions(t *testing.T) {
	t.Run("active longer buff warns and keeps secret medicine", func(t *testing.T) {
		rule := model.VolatileRule{
			Action: "buff", Consume: true,
			AffectType: 30, AffectValue: 1, AffectLevel: 500, DurationUnits: 100,
		}
		w, p, st := useItemWorld(rule)
		delete(w.items, 100)
		w.items[646] = model.ItemDef{Index: 646}
		delete(w.volatiles.Items, 100)
		delete(w.volatiles.ItemCodes, 100)
		w.volatiles.Items[646] = rule
		w.volatiles.ItemCodes[646] = 184
		p.Char.Inv[0] = model.Item{Index: 646, UID: "00000000000000000000000000000646"}
		p.Char.Affects[0] = model.Affect{
			Type: 30, ClientType: 30, Value: 1, Level: 2_000,
			ExpiresAt: time.Now().Add(time.Hour),
		}
		beforeItem, beforeAffect := p.Char.Inv[0], p.Char.Affects[0]
		queued := p.Session.QueuedPacketsForTest()

		w.onUseItem(p.Session, useItemPacket(0, 0))

		if p.Char.Inv[0] != beforeItem || p.Char.Affects[0] != beforeAffect || st.saves != 0 {
			t.Fatalf("rejection changed state: item=%+v affect=%+v saves=%d",
				p.Char.Inv[0], p.Char.Affects[0], st.saves)
		}
		if got := p.Session.QueuedPacketsForTest() - queued; got != 2 {
			t.Fatalf("rejection should send slot + warning, sent %d packet(s)", got)
		}
		if buffAlreadyActiveMessage != "This item cannot be used because the buff is already active." {
			t.Fatalf("English message changed: %q", buffAlreadyActiveMessage)
		}
	})

	t.Run("no direct use never consumes", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "no_direct_use", Consume: false,
		})
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || st.saves != 0 {
			t.Fatal("item reserved for NPC/command use was consumed")
		}
	})

	t.Run("counter grant commits item and sidecar atomically", func(t *testing.T) {
		w, p, _ := useItemWorld(model.VolatileRule{
			Action: "grant_counter", Consume: true,
			Counters: map[string]uint32{"kefra_ticket": 100},
		})
		st := &atomicCharStateMemoryStore{}
		w.store = st
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 0 || counterBalance(p, "kefra_ticket") != 100 ||
			st.atomicSaves != 1 || st.state.SpecialCoins["kefra_ticket"] != 100 {
			t.Fatalf("counter: item=%d balance=%d saves=%d state=%+v",
				p.Char.Inv[0].Index, counterBalance(p, "kefra_ticket"),
				st.atomicSaves, st.state)
		}
	})

	t.Run("refine set changes armor and rolls back on save failure", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "refine_set", Consume: true, RefineMax: 6,
		})
		p.Char.Equip[1] = model.Item{Index: 200}
		st.err = errors.New("database unavailable")
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || itemSanc(p.Char.Equip[1]) != 0 {
			t.Fatal("refine_set changed the item without persistence")
		}
		st.err = nil
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 0 || itemSanc(p.Char.Equip[1]) != 6 {
			t.Fatalf("refine_set: powder=%d sanc=%d",
				p.Char.Inv[0].Index, itemSanc(p.Char.Equip[1]))
		}
	})

	t.Run("molar requires mortal range and is one-shot", func(t *testing.T) {
		rule := model.VolatileRule{
			Action: "refine_set", Consume: true, RefineMax: 6, MortalOnly: true,
			MinLevel: 200, MaxLevelExclusive: 205, OnceQuestID: -194,
		}
		w, p, st := useItemWorld(rule)
		p.Char.Score.Level = 200
		p.Char.Equip[1] = model.Item{Index: 200, Eff: [6]byte{43, 0}}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 0 || itemSanc(p.Char.Equip[1]) != 6 ||
			!questCompleted(p.Char, -194) || st.saves != 1 {
			t.Fatalf("molar did not complete: item=%d sanc=%d quest=%v saves=%d",
				p.Char.Inv[0].Index, itemSanc(p.Char.Equip[1]), questCompleted(p.Char, -194), st.saves)
		}

		p.Char.Inv[0] = model.Item{Index: 100}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || itemSanc(p.Char.Equip[1]) != 6 || st.saves != 1 {
			t.Fatalf("duplicate molar consumed or changed state: item=%d sanc=%d saves=%d",
				p.Char.Inv[0].Index, itemSanc(p.Char.Equip[1]), st.saves)
		}
	})

	t.Run("molar rejects arch and levels outside the native range", func(t *testing.T) {
		rule := model.VolatileRule{
			Action: "refine_set", Consume: true, RefineMax: 6, MortalOnly: true,
			MinLevel: 200, MaxLevelExclusive: 205, OnceQuestID: -194,
		}
		for _, tc := range []struct {
			name, evolution string
			level           uint32
		}{
			{name: "below", level: 199},
			{name: "above", level: 205},
			{name: "arch", evolution: "arch", level: 200},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w, p, st := useItemWorld(rule)
				p.Char.Evolution, p.Char.Score.Level = tc.evolution, tc.level
				p.Char.Equip[1] = model.Item{Index: 200, Eff: [6]byte{43, 0}}
				w.onUseItem(p.Session, useItemPacket(0, 0))
				if p.Char.Inv[0].Index != 100 || itemSanc(p.Char.Equip[1]) != 0 ||
					questCompleted(p.Char, -194) || st.saves != 0 {
					t.Fatalf("molar accepted outside its rule: evol=%q level=%d item=%d sanc=%d quest=%v saves=%d",
						p.Char.Evolution, tc.level, p.Char.Inv[0].Index, itemSanc(p.Char.Equip[1]),
						questCompleted(p.Char, -194), st.saves)
				}
			})
		}
	})

	t.Run("refine equipped consumes powder only after commit", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "refine", Consume: true, RefineMax: 9,
		})
		p.Char.Equip[4] = model.Item{Index: 200}
		pkt := useItemPacket(0, 4)
		binary.LittleEndian.PutUint32(pkt[20:24], placeEquip)
		st.err = errors.New("database unavailable")
		w.onUseItem(p.Session, pkt)
		if p.Char.Inv[0].Index != 100 || itemSanc(p.Char.Equip[4]) != 0 {
			t.Fatal("refinement changed equipment/powder without persistence")
		}
		st.err = nil
		w.onUseItem(p.Session, pkt)
		if p.Char.Inv[0].Index != 0 || itemSanc(p.Char.Equip[4]) != 1 {
			t.Fatalf("refinement +0: powder=%d sanc=%d",
				p.Char.Inv[0].Index, itemSanc(p.Char.Equip[4]))
		}
	})

	t.Run("refine powder hatches an equipped zero-critical egg", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "refine", Consume: true, RefineMax: 9,
		})
		eggID := uint16(model.MountEggBase)
		p.Char.Equip[mountSlot] = model.Item{Index: eggID}
		w.items[eggID] = model.ItemDef{
			Index:         eggID,
			StaticEffects: []model.StaticEffect{{Name: "EF_INCUBATE", Value: 0}},
		}
		pkt := useItemPacket(0, mountSlot)
		binary.LittleEndian.PutUint32(pkt[20:24], placeEquip)
		w.onUseItem(p.Session, pkt)
		if p.Char.Inv[0].Index != 0 ||
			p.Char.Equip[mountSlot].Index != eggID+model.MountTypeCount || st.saves != 1 {
			t.Fatalf("incubation: powder=%d egg=%+v saves=%d",
				p.Char.Inv[0].Index, p.Char.Equip[mountSlot], st.saves)
		}
	})

	t.Run("mount revive charges gold and restores dead mount", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "mount_revive", Consume: true,
		})
		mount := model.Item{Index: model.MountAdultBase}
		mount.SetMountHP(0)
		mount.SetMountLongev(20)
		p.Char.Equip[mountSlot] = mount
		p.Char.Gold = 1_000
		w.items[mount.Index] = model.ItemDef{Index: mount.Index, Price: 100}
		w.rng = fixedRNG{value: 0}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 0 || p.Char.Gold != 900 ||
			p.Char.Equip[mountSlot].MountHP() <= 0 || st.saves != 1 {
			t.Fatalf("revive: item=%d gold=%d hp=%d saves=%d",
				p.Char.Inv[0].Index, p.Char.Gold,
				p.Char.Equip[mountSlot].MountHP(), st.saves)
		}
	})

	t.Run("mount recovery restores exactly one life point", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "mount", MountAction: "longevity_restore", Amount: 1, Consume: true,
		})
		mount := model.Item{Index: model.MountAdultBase}
		mount.SetMountHP(10_000)
		mount.SetMountLongev(20)
		p.Char.Equip[mountSlot] = mount
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if got := p.Char.Equip[mountSlot].MountLongev(); got != 21 ||
			p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatalf("recovery: LP=%d item=%d saves=%d", got, p.Char.Inv[0].Index, st.saves)
		}
	})

	t.Run("mount recovery rolls back item and life point on save failure", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "mount", MountAction: "longevity_restore", Amount: 1, Consume: true,
		})
		mount := model.Item{Index: model.MountAdultBase}
		mount.SetMountHP(10_000)
		mount.SetMountLongev(20)
		p.Char.Equip[mountSlot] = mount
		st.err = errors.New("database unavailable")
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if got := p.Char.Equip[mountSlot].MountLongev(); got != 20 || p.Char.Inv[0].Index != 100 {
			t.Fatalf("rollback recovery: LP=%d item=%d", got, p.Char.Inv[0].Index)
		}
	})

	t.Run("mount recovery does not consume at maximum life points", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "mount", MountAction: "longevity_restore", Amount: 1, Consume: true,
		})
		mount := model.Item{Index: model.MountAdultBase}
		mount.SetMountHP(10_000)
		mount.SetMountLongev(model.MountMaxLongevity)
		p.Char.Equip[mountSlot] = mount
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || st.saves != 0 {
			t.Fatalf("recovery at the cap consumed/saved: item=%d saves=%d", p.Char.Inv[0].Index, st.saves)
		}
	})

	t.Run("mount level catalysts enforce their native ranges", func(t *testing.T) {
		tests := []struct {
			name        string
			min, target int
			start       int
			want        int
			consumed    bool
		}{
			{name: "3316 to 100", target: 100, start: 50, want: 100, consumed: true},
			{name: "3317 rejects below 100", min: 100, target: 120, start: 99, want: 99},
			{name: "3317 to 120", min: 100, target: 120, start: 100, want: 120, consumed: true},
		}
		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				w, p, st := useItemWorld(model.VolatileRule{
					Action: "mount", MountAction: "level_set", MountMinLevel: tc.min,
					Amount: tc.target, Consume: true,
				})
				mount := model.Item{Index: model.MountAdultBase}
				mount.SetMountHP(10_000)
				mount.SetMountLongev(3)
				mount.SetMountLevel(tc.start)
				p.Char.Equip[mountSlot] = mount
				w.onUseItem(p.Session, useItemPacket(0, 0))
				if got := p.Char.Equip[mountSlot].MountLevel(); got != tc.want {
					t.Fatalf("level=%d, want %d", got, tc.want)
				}
				if got := p.Char.Inv[0].Index == 0; got != tc.consumed {
					t.Fatalf("consumed=%v, want %v", got, tc.consumed)
				}
				wantSaves := 0
				if tc.consumed {
					wantSaves = 1
				}
				if st.saves != wantSaves {
					t.Fatalf("saves=%d, want %d", st.saves, wantSaves)
				}
			})
		}
	})

	t.Run("fairy dust advances exactly one level", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "grant_next_level", Consume: true})
		p.Char.Score.Level = 10
		p.Char.Exp = mortalNextLevel[10]
		syncProgression(p.Char)
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Score.Level != 11 || p.Char.Exp != mortalNextLevel[11] ||
			p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatalf("fairy dust: level=%d exp=%d item=%d saves=%d",
				p.Char.Score.Level, p.Char.Exp, p.Char.Inv[0].Index, st.saves)
		}
	})

	t.Run("fairy dust refuses max level", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "grant_next_level", Consume: true})
		p.Char.Score.Level = maxMortalLevel
		p.Char.Exp = mortalNextLevel[maxMortalLevel]
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || st.saves != 0 {
			t.Fatal("fairy dust consumed at maximum level")
		}
	})

	t.Run("fairy dust respects the Arch level lock", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "grant_next_level", Consume: true,
		})
		p.Char.Evolution = "arch"
		p.Char.Score.Level = archLockLevel355
		p.Char.Exp = mortalNextLevel[archLockLevel355]
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Score.Level != archLockLevel355 || p.Char.Inv[0].Index != 100 || st.saves != 0 {
			t.Fatal("Fairy Dust bypassed the Arch level lock")
		}
	})

	t.Run("firework", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "firework", Consume: true})
		w.rng = fixedRNG{value: 5}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatalf("firework: item=%d saves=%d", p.Char.Inv[0].Index, st.saves)
		}
	})

	t.Run("chaos remission", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "chaos_remission", Consume: true})
		p.Char.CP = -30
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.CP != 75 || p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatalf("remission: cp=%d item=%d saves=%d",
				p.Char.CP, p.Char.Inv[0].Index, st.saves)
		}
	})

	t.Run("native action rollback", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "chaos_remission", Consume: true})
		p.Char.CP = -30
		st.err = errors.New("database unavailable")
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.CP != -30 || p.Char.Inv[0].Index != 100 {
			t.Fatalf("rollback remission: cp=%d item=%d", p.Char.CP, p.Char.Inv[0].Index)
		}
	})

	t.Run("timed buff persists item and affect atomically", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "buff", Consume: true, AffectType: 35,
			AffectValue: 10, DurationUnits: 450,
		})
		st.err = errors.New("database unavailable")
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || activePlayerAffect(p.Char, 35) != nil {
			t.Fatal("save failure left partial consumption/affect state")
		}
		st.err = nil
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 0 || activePlayerAffect(p.Char, 35) == nil ||
			st.saves != 2 {
			t.Fatal("valid buff was not persisted with consumption")
		}
	})

	t.Run("timed buff commits account and charstate in one transaction", func(t *testing.T) {
		w, p, _ := useItemWorld(model.VolatileRule{
			Action: "buff", Consume: true, AffectType: 35,
			AffectValue: 10, DurationUnits: 450,
		})
		st := &atomicCharStateMemoryStore{}
		w.store = st
		st.atomicErr = errors.New("database unavailable")
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if st.atomicSaves != 1 || p.Char.Inv[0].Index != 100 ||
			activePlayerAffect(p.Char, 35) != nil {
			t.Fatalf("atomic rollback: saves=%d item=%d affect=%+v",
				st.atomicSaves, p.Char.Inv[0].Index, activePlayerAffect(p.Char, 35))
		}

		st.atomicErr = nil
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if st.atomicSaves != 2 || st.lastUID != p.Char.UID ||
			p.Char.Inv[0].Index != 0 || activePlayerAffect(p.Char, 35) == nil ||
			st.state == nil || len(st.state.Affects) != 1 {
			t.Fatalf("incomplete atomic commit: saves=%d uid=%q item=%d state=%+v",
				st.atomicSaves, st.lastUID, p.Char.Inv[0].Index, st.state)
		}
	})

	t.Run("opportunity compound", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "mastery_reset", Consume: true, MortalOnly: true,
			MinLevel: 69, MaxLevelExclusive: 74, Amount: 50,
		})
		w.volatiles.ItemCodes[100] = 192
		p.Char.Score.Level = 70
		p.Char.Score.Mastery = [4]uint32{10, 80, 30, 5}
		p.Char.LearnedSkill = 0x00FFFFFF
		p.Char.ShortSkill[0] = 7
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Score.Mastery[1] != 30 || p.Char.Score.Mastery[2] != 0 ||
			p.Char.LearnedSkill != 0 || p.Char.Inv[0].Index != 0 ||
			!questCompleted(p.Char, questFlagOpportunityCompound) || st.saves != 1 {
			t.Fatalf("compound: mastery=%v learned=%08X item=%d done=%v saves=%d",
				p.Char.Score.Mastery, p.Char.LearnedSkill, p.Char.Inv[0].Index,
				questCompleted(p.Char, questFlagOpportunityCompound), st.saves)
		}

		p.Char.Inv[0] = model.Item{Index: 100}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || st.saves != 1 {
			t.Fatal("compound was reused")
		}
	})

	t.Run("territory pass validates evolution", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "territory_pass", Consume: true, RequiredEvolution: "arch",
			X: 2200, Y: 2201,
		})
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || st.saves != 0 {
			t.Fatal("Mortal used an Arch pass")
		}
		p.Char.Evolution = "arch"
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 0 || p.X != 2200 || p.Y != 2201 || st.saves != 1 {
			t.Fatalf("Arch pass: item=%d pos=(%d,%d) saves=%d",
				p.Char.Inv[0].Index, p.X, p.Y, st.saves)
		}
	})

	t.Run("territory pass restores item when destination is invalid", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "territory_pass", Consume: true, RequiredEvolution: "arch",
			X: 0, Y: 2201,
		})
		p.Char.Evolution = "arch"
		oldX, oldY := p.X, p.Y
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || p.X != oldX || p.Y != oldY ||
			p.Char.X != oldX || p.Char.Y != oldY || st.saves != 0 {
			t.Fatalf("failed teleport consumed pass or moved player: item=%d player=(%d,%d) char=(%d,%d) saves=%d",
				p.Char.Inv[0].Index, p.X, p.Y, p.Char.X, p.Char.Y, st.saves)
		}
	})

	t.Run("territory pass can preserve a reusable pass", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "territory_pass", RequiredEvolution: "arch", X: 2200, Y: 2201,
		})
		p.Char.Evolution = "arch"
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || p.X != 2200 || p.Y != 2201 || st.saves != 1 {
			t.Fatalf("reusable pass: item=%d player=(%d,%d) saves=%d",
				p.Char.Inv[0].Index, p.X, p.Y, st.saves)
		}
	})

	t.Run("critical territory pass rejects evolution before admission", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "territory_pass", Consume: true, RequiredEvolution: "arch",
			X: 2200, Y: 2201,
		})
		w.criticalWrites = &criticalPersistenceOwner{}
		w.useTerritoryPass(p.Session, p, &p.Char.Inv[0], 0, w.volatiles.Items[100])
		if p.Char.Inv[0].Index != 100 || p.X != 2100 || p.Y != 2100 || st.saves != 0 {
			t.Fatalf("wrong evolution changed pass or position: item=%d pos=(%d,%d) saves=%d",
				p.Char.Inv[0].Index, p.X, p.Y, st.saves)
		}
	})

	t.Run("fairy blessing water", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "refine_equipped", Consume: true, TargetSlot: 13,
			TargetItems: []uint16{769, 1726}, RefineMax: 6,
		})
		p.Char.Equip[13] = model.Item{Index: 769}
		if !setItemSanc(&p.Char.Equip[13], 5) {
			t.Fatal("fixture has no sanc slot")
		}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if itemSanc(p.Char.Equip[13]) != 6 || p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatalf("fairy water: sanc=%d item=%d saves=%d",
				itemSanc(p.Char.Equip[13]), p.Char.Inv[0].Index, st.saves)
		}
		p.Char.Inv[0] = model.Item{Index: 100}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || st.saves != 1 {
			t.Fatal("fairy water exceeded +6")
		}
	})

	t.Run("equipped refine rejects invalid targets and rolls back", func(t *testing.T) {
		rule := model.VolatileRule{
			Action: "refine_equipped", Consume: true, TargetSlot: 13,
			TargetItems: []uint16{769}, RefineMax: 6,
		}
		w, p, st := useItemWorld(rule)
		p.Char.Equip[13] = model.Item{Index: 770}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || st.saves != 0 {
			t.Fatal("refine accepted an item outside the allowlist")
		}

		p.Char.Equip[13] = model.Item{Index: 769, Eff: [6]byte{1, 1, 2, 2, 3, 3}}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || st.saves != 0 || itemSanc(p.Char.Equip[13]) != 0 {
			t.Fatal("refine changed an item without an existing or free SANC effect")
		}

		p.Char.Equip[13] = model.Item{Index: 769}
		if !setItemSanc(&p.Char.Equip[13], 5) {
			t.Fatal("fixture has no SANC slot")
		}
		oldConsumable, oldEquipment := p.Char.Inv[0], p.Char.Equip[13]
		st.err = errors.New("database unavailable")
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0] != oldConsumable || p.Char.Equip[13] != oldEquipment || st.saves != 1 {
			t.Fatalf("failed save did not restore both items: consumable=%+v equipment=%+v saves=%d",
				p.Char.Inv[0], p.Char.Equip[13], st.saves)
		}
	})

	t.Run("equipped refine can preserve a reusable catalyst", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "refine_equipped", TargetSlot: 13,
			TargetItems: []uint16{769}, RefineMax: 6,
		})
		p.Char.Equip[13] = model.Item{Index: 769}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || itemSanc(p.Char.Equip[13]) != 1 || st.saves != 1 {
			t.Fatalf("reusable catalyst: item=%d sanc=%d saves=%d",
				p.Char.Inv[0].Index, itemSanc(p.Char.Equip[13]), st.saves)
		}
	})

	t.Run("equipped refine rejects invalid slot before state change", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "refine_equipped", Consume: true})
		itemBefore := p.Char.Inv[0]
		packetsBefore := p.Session.QueuedPacketsForTest()
		w.useEquippedRefine(p.Session, p, &p.Char.Inv[0], 0,
			model.VolatileRule{TargetSlot: -1, TargetItems: []uint16{769}, RefineMax: 6})
		if p.Char.Inv[0] != itemBefore || st.saves != 0 ||
			p.Session.QueuedPacketsForTest() != packetsBefore {
			t.Fatalf("invalid target slot mutated state: item=%+v saves=%d packets=%d",
				p.Char.Inv[0], st.saves, p.Session.QueuedPacketsForTest())
		}
	})

	t.Run("critical equipped refine rejects detached player", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "refine_equipped", Consume: true})
		w.criticalWrites = &criticalPersistenceOwner{queue: &criticalPersistence{}}
		p.InWorld = false
		itemBefore := p.Char.Inv[0]
		equipmentBefore := p.Char.Equip[13]
		w.useEquippedRefine(p.Session, p, &p.Char.Inv[0], 0,
			model.VolatileRule{TargetSlot: 13, TargetItems: []uint16{769}, RefineMax: 6})
		if p.Char.Inv[0] != itemBefore || p.Char.Equip[13] != equipmentBefore || st.saves != 0 {
			t.Fatalf("detached player refine changed state: item=%+v equipment=%+v saves=%d",
				p.Char.Inv[0], p.Char.Equip[13], st.saves)
		}
	})

	t.Run("nightmare ticket cooldown and rollback", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "nightmare_ticket", Consume: true, Amount: 13, CooldownSeconds: 43200,
		})
		clock := newFakeClock(time.Unix(2_000_000_000, 0))
		w.clock = clock
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.NightmareTickets != 13 || p.Char.Inv[0].Index != 0 ||
			p.Char.LastNightmareUnix != clock.Now().Unix() || st.saves != 1 {
			t.Fatalf("nightmare: tickets=%d item=%d last=%d saves=%d",
				p.Char.NightmareTickets, p.Char.Inv[0].Index,
				p.Char.LastNightmareUnix, st.saves)
		}

		p.Char.Inv[0] = model.Item{Index: 100}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.NightmareTickets != 13 || p.Char.Inv[0].Index != 100 || st.saves != 1 {
			t.Fatal("nightmare ignored cooldown")
		}

		clock.Advance(12 * time.Hour)
		st.err = errors.New("database unavailable")
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.NightmareTickets != 13 || p.Char.Inv[0].Index != 100 ||
			p.Char.LastNightmareUnix != 2_000_000_000 {
			t.Fatal("nightmare did not restore state after failure")
		}
	})

	t.Run("buff", func(t *testing.T) {
		w, p, _ := useItemWorld(model.VolatileRule{
			Action: "buff", Consume: true, AffectType: 4, AffectValue: 10, DurationUnits: 10,
		})
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 0 || !hasActiveAffect(p.Char, 4) {
			t.Fatal("buff was not applied/consumed")
		}
	})

	t.Run("magical pill", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "magical_pill", Consume: true})
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if !p.Char.MagicalPillUsed || p.Char.SkillPointBonus != 9 ||
			p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatalf("pill: used=%v bonus=%d item=%d saves=%d",
				p.Char.MagicalPillUsed, p.Char.SkillPointBonus, p.Char.Inv[0].Index, st.saves)
		}
	})

	t.Run("magical pill rollback resyncs source", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "magical_pill", Consume: true})
		st.err = errors.New("database unavailable")
		beforePackets := p.Session.QueuedPacketsForTest()
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.MagicalPillUsed || p.Char.SkillPointBonus != 0 || p.Char.Inv[0].Index != 100 {
			t.Fatalf("pill rollback changed state: used=%v bonus=%d item=%d",
				p.Char.MagicalPillUsed, p.Char.SkillPointBonus, p.Char.Inv[0].Index)
		}
		if got := p.Session.QueuedPacketsForTest(); got != beforePackets+1 {
			t.Fatalf("pill rollback did not republish the slot: %d -> %d", beforePackets, got)
		}
	})

	t.Run("special skill", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "learn_special_skill", Consume: true, LearnedBit: 25,
		})
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.LearnedSkill&(1<<25) == 0 || p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatal("special skill book was not learned")
		}
	})

	t.Run("special skill rollback resyncs source", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{
			Action: "learn_special_skill", Consume: true, LearnedBit: 25,
		})
		st.err = errors.New("database unavailable")
		beforePackets := p.Session.QueuedPacketsForTest()
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.LearnedSkill&(1<<25) != 0 || p.Char.Inv[0].Index != 100 {
			t.Fatalf("skill rollback changed state: learned=%08X item=%d",
				p.Char.LearnedSkill, p.Char.Inv[0].Index)
		}
		if got := p.Session.QueuedPacketsForTest(); got != beforePackets+1 {
			t.Fatalf("skill rollback did not republish the slot: %d -> %d", beforePackets, got)
		}
	})

	t.Run("face transform and restore", func(t *testing.T) {
		w, p, _ := useItemWorld(model.VolatileRule{
			Action: "face_transform", Consume: true, FaceMesh: 202, DurationUnits: 10,
		})
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 0 || !hasActiveAffect(p.Char, affectFaceTransform) {
			t.Fatal("face transformation was not applied")
		}
		p.Char.Inv[0] = model.Item{Index: 100}
		w.volatiles.Items[100] = model.VolatileRule{Action: "face_restore", Consume: true}
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 0 || hasActiveAffect(p.Char, affectFaceTransform) {
			t.Fatal("face restoration was not applied")
		}
	})

	t.Run("disabled", func(t *testing.T) {
		w, p, _ := useItemWorld(model.VolatileRule{Action: "disabled", Consume: true})
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 0 {
			t.Fatal("disabled volatile did not consume the item")
		}
	})
}

func TestOnUseItemTintUntintReplictionAndFallback(t *testing.T) {
	t.Run("tint and untint", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "tint", Consume: true, Color: 120})
		p.Char.Inv[1] = model.Item{Index: 200, Eff: [6]byte{43, 9}}
		w.onUseItem(p.Session, useItemPacket(0, 1))
		if p.Char.Inv[1].Eff[0] != 120 || p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatalf("tint: source=%d target=% X saves=%d", p.Char.Inv[0].Index, p.Char.Inv[1].Eff, st.saves)
		}

		p.Char.Inv[0] = model.Item{Index: 100}
		w.volatiles.Items[100] = model.VolatileRule{Action: "untint", Consume: true}
		w.onUseItem(p.Session, useItemPacket(0, 1))
		if p.Char.Inv[1].Eff[0] != 43 || p.Char.Inv[0].Index != 0 || st.saves != 2 {
			t.Fatalf("untint: source=%d target=% X saves=%d", p.Char.Inv[0].Index, p.Char.Inv[1].Eff, st.saves)
		}
	})

	t.Run("tint rejects targets outside the armor set", func(t *testing.T) {
		// Weapon, shield, two-handed weapon, cape and an unknown item.
		for _, pos := range []int{64, 128, 192, 1 << 15, -1} {
			w, p, st := useItemWorld(model.VolatileRule{Action: "tint", Consume: true, Color: 120})
			target := model.Item{Index: 300, Eff: [6]byte{43, 9}}
			if pos >= 0 {
				w.items[300] = model.ItemDef{Index: 300, Pos: pos}
			}
			p.Char.Inv[1] = target
			w.onUseItem(p.Session, useItemPacket(0, 1))
			if p.Char.Inv[1] != target || p.Char.Inv[0].Index != 100 || st.saves != 0 {
				t.Fatalf("pos %d: source=%d target=% X saves=%d", pos, p.Char.Inv[0].Index, p.Char.Inv[1].Eff, st.saves)
			}
		}
	})

	t.Run("untint still cleans a dyed cape", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "untint", Consume: true})
		w.items[300] = model.ItemDef{Index: 300, Pos: 1 << 15}
		p.Char.Inv[1] = model.Item{Index: 300, Eff: [6]byte{120, 9}}
		w.onUseItem(p.Session, useItemPacket(0, 1))
		if p.Char.Inv[1].Eff[0] != 43 || p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatalf("untint cape: source=%d target=% X saves=%d", p.Char.Inv[0].Index, p.Char.Inv[1].Eff, st.saves)
		}
	})

	t.Run("tint rollback resyncs source and target", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "tint", Consume: true, Color: 120})
		beforeTarget := model.Item{Index: 200, Eff: [6]byte{43, 9}}
		p.Char.Inv[1] = beforeTarget
		st.err = errors.New("database unavailable")
		beforePackets := p.Session.QueuedPacketsForTest()

		w.onUseItem(p.Session, useItemPacket(0, 1))

		if p.Char.Inv[0].Index != 100 || p.Char.Inv[1] != beforeTarget {
			t.Fatalf("tint rollback changed state: source=%d target=% X",
				p.Char.Inv[0].Index, p.Char.Inv[1].Eff)
		}
		// MSG_UseItem is optimistic at both drag endpoints; rollback must
		// return exactly both authoritative slots to the client.
		if got := p.Session.QueuedPacketsForTest(); got != beforePackets+2 {
			t.Fatalf("tint rollback did not republish source and target: %d -> %d", beforePackets, got)
		}
	})

	t.Run("untint rollback resyncs source and target", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "untint", Consume: true})
		beforeTarget := model.Item{Index: 200, Eff: [6]byte{120, 9}}
		p.Char.Inv[1] = beforeTarget
		st.err = errors.New("database unavailable")
		beforePackets := p.Session.QueuedPacketsForTest()

		w.onUseItem(p.Session, useItemPacket(0, 1))

		if p.Char.Inv[0].Index != 100 || p.Char.Inv[1] != beforeTarget {
			t.Fatalf("untint rollback changed state: source=%d target=% X",
				p.Char.Inv[0].Index, p.Char.Inv[1].Eff)
		}
		if got := p.Session.QueuedPacketsForTest(); got != beforePackets+2 {
			t.Fatalf("untint rollback did not republish source and target: %d -> %d", beforePackets, got)
		}
	})

	t.Run("repliction", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "repliction", Consume: true})
		delete(w.volatiles.Items, 100)
		delete(w.volatiles.ItemCodes, 100)
		w.volatiles.Items[4016] = model.VolatileRule{Action: "repliction", Consume: true}
		w.volatiles.ItemCodes[4016] = 190
		w.items[4016] = model.ItemDef{Index: 4016}
		w.volatiles.Repliction = model.ReplictionCatalog{
			Items: map[uint16]model.ReplictionItem{4016: {ItemLevel: 1, MaxSanc: 6}},
			Pools: map[int][]model.ReplictionBonus{4: {
				{Effect1: 2, Value1: 30, Effect2: 3, Value2: 25},
			}},
		}
		w.items[200] = model.ItemDef{
			Index: 200, Pos: 4,
			StaticEffects:      []model.StaticEffect{{Name: "EF_ITEMLEVEL", Value: 1}},
			DynamicEffectNames: map[byte]string{43: "EF_SANC"},
		}
		p.Char.Inv[0] = model.Item{Index: 4016}
		// Replace the old bonuses while retaining the +5 dye. The native
		// protocol accepts Repliction only on worn equipment.
		p.Char.Equip[4] = model.Item{Index: 200, Eff: [6]byte{60, 9, 120, 5, 71, 70}}
		pkt := useItemPacket(0, 4)
		binary.LittleEndian.PutUint32(pkt[20:24], placeEquip)
		w.onUseItem(p.Session, pkt)
		if p.Char.Equip[4].Eff != ([6]byte{120, 5, 2, 30, 3, 25}) ||
			p.Char.Inv[0].Index != 0 || st.saves != 1 {
			t.Fatalf("repliction: source=%d target=% X saves=%d", p.Char.Inv[0].Index, p.Char.Equip[4].Eff, st.saves)
		}

		// Persistence failure restores both the consumable and all previous
		// effects on the target.
		p.Char.Inv[0] = model.Item{Index: 4016}
		before := model.Item{Index: 200, Eff: [6]byte{43, 4, 60, 8, 71, 50}}
		p.Char.Equip[4] = before
		st.err = errors.New("disk")
		beforePackets := p.Session.QueuedPacketsForTest()
		w.onUseItem(p.Session, pkt)
		if p.Char.Inv[0].Index != 4016 || p.Char.Equip[4] != before || st.saves != 2 {
			t.Fatalf("rollback repliction: source=%d target=% X saves=%d",
				p.Char.Inv[0].Index, p.Char.Equip[4].Eff, st.saves)
		}
		if got := p.Session.QueuedPacketsForTest(); got < beforePackets+4 {
			t.Fatalf("repliction rollback did not republish slots and equipment: %d -> %d", beforePackets, got)
		}
	})

	t.Run("generic", func(t *testing.T) {
		w, p, st := useItemWorld(model.VolatileRule{Action: "generic"})
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || st.saves != 0 || p.Session.QueuedPacketsForTest() != 1 {
			t.Fatal("generic should only resend the slot")
		}
	})

	t.Run("unknown action", func(t *testing.T) {
		w, p, _ := useItemWorld(model.VolatileRule{Action: "future_action"})
		w.onUseItem(p.Session, useItemPacket(0, 0))
		if p.Char.Inv[0].Index != 100 || p.Session.QueuedPacketsForTest() != 1 {
			t.Fatal("unknown action should preserve and resend the item")
		}
	})
}

func TestOnUseItemRejectsInvalidStateAndCooldown(t *testing.T) {
	w, p, _ := useItemWorld(model.VolatileRule{Action: "restore", Consume: true, HP: 100})
	setPlayerCurHP(p.Char, 500)
	w.onUseItem(p.Session, make([]byte, 10))
	if p.Char.Inv[0].Index != 100 {
		t.Fatal("invalid packet consumed the item")
	}

	p.PotionReadyAt = time.Now().Add(potionCooldown)
	beforePackets := p.Session.QueuedPacketsForTest()
	w.onUseItem(p.Session, useItemPacket(0, 0))
	if p.Char.Inv[0].Index != 100 || playerCurHP(p.Char) != 500 {
		t.Fatal("potion cooldown did not preserve state")
	}
	if got := p.Session.QueuedPacketsForTest(); got != beforePackets+1 {
		t.Fatalf("cooldown did not resynchronize optimistic consumption: %d -> %d", beforePackets, got)
	}

	delete(w.items, 100)
	p.PotionReadyAt = time.Time{}
	beforePackets = p.Session.QueuedPacketsForTest()
	w.onUseItem(p.Session, useItemPacket(0, 0))
	if p.Char.Inv[0].Index != 100 {
		t.Fatal("item outside the catalog was consumed")
	}
	if got := p.Session.QueuedPacketsForTest(); got != beforePackets+1 {
		t.Fatalf("item outside the catalog was not resynchronized: %d -> %d", beforePackets, got)
	}
}

func TestItemUseEarlyRejectionPublishesSource(t *testing.T) {
	for _, name := range []string{"dead", "empty", "invalid_destination", "wide_source", "truncated"} {
		t.Run(name, func(t *testing.T) {
			w, p, st := useItemWorld(model.VolatileRule{Action: "restore", Consume: true, HP: 100})
			packet := useItemPacket(0, 0)
			wantPackets := 1
			switch name {
			case "dead":
				setPlayerCurHP(p.Char, 0)
			case "empty":
				p.Char.Inv[0] = model.Item{}
			case "invalid_destination":
				binary.LittleEndian.PutUint32(packet[24:28], ^uint32(0))
			case "wide_source":
				binary.LittleEndian.PutUint32(packet[16:20], 256)
				wantPackets = 0
			case "truncated":
				packet = packet[:35]
				wantPackets = 0
			}
			before := p.Char.Inv[0]
			w.onUseItem(p.Session, packet)
			if p.Char.Inv[0] != before || st.saves != 0 {
				t.Fatal("rejection changed or persisted inventory")
			}
			if got := p.Session.QueuedPacketsForTest(); got != wantPackets {
				t.Fatalf("snapshots=%d, want %d", got, wantPackets)
			}
		})
	}
}

func TestRefineTargetResolvers(t *testing.T) {
	p, _ := networkedTestPlayer(1, "Refiner", 1, 1)
	p.Char.Equip[6] = model.Item{Index: 200}
	p.Char.Inv[2] = model.Item{Index: 201}
	w := &World{}

	equipReq := useItemRequest{dstType: placeEquip, dstPos: 6}
	if item, typ, pos := w.destRefineTarget(p, equipReq); item != &p.Char.Equip[6] || typ != placeEquip || pos != 6 {
		t.Fatal("destRefineTarget did not resolve equipment")
	}
	if item, _, _ := w.destRefineTarget(p, useItemRequest{dstType: placeInv, dstPos: 2}); item != nil {
		t.Fatal("destRefineTarget accepted inventory")
	}
	if item, typ, pos := w.destItemTarget(p, useItemRequest{dstType: placeInv, dstPos: 2}); item != &p.Char.Inv[2] || typ != placeInv || pos != 2 {
		t.Fatal("destItemTarget did not resolve inventory")
	}
	if item, _, _ := w.destItemTarget(p, useItemRequest{dstType: placeStorage, dstPos: 0}); item != nil {
		t.Fatal("destItemTarget accepted cargo")
	}
}
