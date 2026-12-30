package game

import (
	"encoding/binary"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestSkillAttackAfterApproachUsesReachedPosition(t *testing.T) {
	w, caster, _ := handlerTestWorld(t)
	clock := newFakeClock(time.Unix(1000, 0))
	WithClock(clock)(w)
	w.rng = fixedRNG{}
	effectiveScore(caster.Char).AttackRun = 7
	const skill = 16
	caster.Char.LearnedSkill = 1 << skill
	w.skills = map[int]model.SkillDef{skill: {
		Index: skill, Name: "Double_Swing", Aggressive: 1, Range: 4, TargetType: 3,
		MaxTarget: 2, InstanceType: 1, InstanceValue: 13, ManaSpent: 10, Delay: 3,
	}}
	primary := &Mob{ID: 1000, X: 2109, Y: 2100, HP: 10_000,
		Def: testNPCDef(model.Score{MaxHP: 10_000, CurHP: 10_000})}
	w.mobs = append(w.mobs, primary)
	w.registerMobSpatial(primary)
	caster.show(primary.ID)
	w.onMove(caster.Session, movementRequestForTest(2100, 2100, 2105, 2100, "66666"))
	if !caster.MovePublished {
		t.Fatal("expected a validated approach route")
	}
	attack := func(tick uint32) {
		pkt := physicalAttackTwoPacket(tick, primary.ID, primary.X, primary.Y, 0)
		binary.LittleEndian.PutUint16(pkt[6:8], caster.ID)
		binary.LittleEndian.PutUint16(pkt[24:26], skill)
		w.handle(command{s: caster.Session, pkt: pkt})
	}
	beforeMP := playerCurMP(caster.Char)
	clock.Advance(710 * time.Millisecond) // Five visual steps at 142 ms each.
	attack(7000)
	if caster.X != 2104 || primary.HP != 10_000 || playerCurMP(caster.Char) != beforeMP || !caster.SkillReady[skill].IsZero() {
		t.Fatal("the early cast must not use a future route tile, spend MP, or start cooldown")
	}
	clock.Advance(250 * time.Millisecond)
	attack(7250)
	if caster.X != 2105 || primary.HP >= 10_000 || playerCurMP(caster.Char) >= beforeMP || caster.SkillReady[skill].IsZero() {
		t.Fatalf("cast after arrival did not settle the hit: x=%d HP=%d MP=%d ready=%v",
			caster.X, primary.HP, playerCurMP(caster.Char), caster.SkillReady[skill])
	}
	for {
		pkt, ok := caster.Session.DequeuePacketForTest()
		if !ok {
			t.Fatal("the caster did not receive the authoritative skill hit")
		}
		if !wire.Decrypt(pkt) {
			t.Fatal("invalid result checksum")
		}
		if wire.ParseHeader(pkt).Type == wire.OpAttackMulti && len(pkt) >= 96 {
			if req := parseAttackSkill(pkt); req.Skill != skill || req.TargetID != primary.ID || pkt[30] != 0 {
				t.Fatalf("unexpected authoritative skill result: %+v flag=%d", req, pkt[30])
			}
			break
		}
	}
}

func TestOnSkillAttackRejectsInvalidCastsBeforeResources(t *testing.T) {
	for _, tc := range []struct {
		name       string
		class      byte
		skill      int
		learned    bool
		definition model.SkillDef
		missing    bool
		cooldown   bool
		claw       bool
		noTarget   bool
	}{
		{name: "unlearned", class: 1, skill: 24, definition: model.SkillDef{Index: 24}},
		{name: "missing catalog skill", class: 1, skill: 24, learned: true, missing: true},
		{name: "passive skill", class: 1, skill: 24, learned: true, definition: model.SkillDef{Index: 24, Passive: 1}},
		{name: "active cooldown", class: 1, skill: 24, learned: true, definition: model.SkillDef{Index: 24}, cooldown: true},
		{name: "claw blocks enchant frost", class: 3, skill: 74, learned: true, definition: model.SkillDef{Index: 74}, claw: true},
		{name: "backpack stays client local", class: 3, skill: backpackSkill, learned: true, definition: model.SkillDef{Index: backpackSkill}},
		{name: "hostile skill has no target", class: 1, skill: 24, learned: true, definition: model.SkillDef{Index: 24, Aggressive: 1, Range: 6}, noTarget: true},
		{name: "insufficient mana", class: 1, skill: 27, learned: true, definition: model.SkillDef{Index: 27, ManaSpent: 1000, Range: 6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w, p, _ := handlerTestWorld(t)
			p.Char.Class = tc.class
			if tc.learned {
				p.Char.LearnedSkill = uint32(1) << (tc.skill - int(tc.class)*24)
			}
			p.Char.Score.MaxMP = 100
			p.Char.Score.CurMP = 100
			applyScore(p.Char)
			if !tc.missing {
				w.skills = map[int]model.SkillDef{tc.skill: tc.definition}
			}
			if tc.cooldown {
				p.SkillReady = map[int]time.Time{tc.skill: w.now().Add(time.Minute)}
			}
			if tc.claw {
				w.items[832] = model.ItemDef{Index: 832, StaticEffects: []model.StaticEffect{{Name: "EF_WTYPE", Value: 41}}}
				p.Char.Equip[6] = model.Item{Index: 832}
			}
			beforeMP := playerCurMP(p.Char)
			beforeReady := len(p.SkillReady)
			beforePackets := p.Session.QueuedPacketsForTest()
			req := skillCastRequest{Skill: tc.skill}
			if tc.noTarget {
				req.TargetID = 0xFFFF
			}

			w.onSkillAttack(p, req)
			settleWrites(w)

			if playerCurMP(p.Char) != beforeMP || len(p.SkillReady) != beforeReady ||
				p.Session.QueuedPacketsForTest() != beforePackets {
				t.Fatalf("rejected skill mutated resources/cooldown or published: MP %d->%d cooldowns=%v packets=%d->%d",
					beforeMP, playerCurMP(p.Char), p.SkillReady, beforePackets, p.Session.QueuedPacketsForTest())
			}
		})
	}
}

func TestCoinArmorRejectsInsufficientGoldBeforeChargingSkill(t *testing.T) {
	w, p, st := handlerTestWorld(t)
	p.Char.Class = 3
	p.Char.LearnedSkill = 1 << 14 // Global skill 86, Coin Armor.
	p.Char.Gold = 499
	p.Char.Score.Mastery[2] = 5
	p.Char.Score.MaxMP, p.Char.Score.CurMP = 1_000, 1_000
	applyScore(p.Char)
	w.skills = map[int]model.SkillDef{86: {
		Index: 86, Name: "Coin_Armor", ManaSpent: 10, Delay: 1,
		AffectType: 1, AffectValue: 10, AffectTime: 10,
	}}
	beforeMP, beforePackets := playerCurMP(p.Char), p.Session.QueuedPacketsForTest()

	w.onSkillAttack(p, skillCastRequest{Skill: 86, TargetID: p.ID, Motion: 5})
	settleWrites(w)

	if p.Char.Gold != 499 || playerCurMP(p.Char) != beforeMP || len(p.SkillReady) != 0 || st.saves != 0 {
		t.Fatalf("insufficient-gold cast mutated state: gold=%d mp=%d cooldowns=%v saves=%d",
			p.Char.Gold, playerCurMP(p.Char), p.SkillReady, st.saves)
	}
	if p.Session.QueuedPacketsForTest() != beforePackets+1 {
		t.Fatal("insufficient-gold cast did not report the cost requirement")
	}
}

func TestSkillAttackBlessRevivalRematerializesDeadPartyMember(t *testing.T) {
	caster, _ := networkedTestPlayer(1, "Foema", 2100, 2100)
	target, _ := networkedTestPlayer(2, "Target", 2105, 2100)
	target.Char.UID = "revival-target-uid"
	party := &Party{Members: []*Player{caster, target}}
	caster.Party, target.Party = party, party
	w := worldWithNetworkedPlayers(caster, target)
	w.rng = fixedRNG{value: 0}
	caster.Char.Class = 1
	caster.Char.LearnedSkill = 1 << 7 // Bless Revival, Foema local skill 7.
	caster.Char.Score.Mastery[1] = 90
	caster.Char.Score.MaxMP, caster.Char.Score.CurMP = 1000, 1000
	applyScore(caster.Char)
	target.Char.Score.MaxHP, target.Char.Score.CurHP = 1000, 1000
	applyScore(target.Char)
	target.Char.Equip[mountSlot] = model.Item{Index: model.MountBabyBase}
	target.Char.Equip[mountSlot].SetMountHP(81)
	w.showPlayerTo(caster, target)
	w.syncCriaPet(target)
	hatchling := w.findCriaPet(target.ID)
	if hatchling == nil || !target.hasVisible(hatchling.ID) || !caster.hasVisible(hatchling.ID) {
		t.Fatal("fixture did not publish the target's hatchling")
	}
	oldX, oldY := target.X, target.Y
	drainPlayerPackets(target)
	drainPlayerPackets(caster)
	setPlayerCurHP(target.Char, 0)
	w.indexPlayerCharacter(target)
	target.DeadAt = w.now()
	beforeMP, beforeMaxMP := playerCurMP(caster.Char), caster.Char.Score.MaxMP
	w.skills = map[int]model.SkillDef{31: {
		Index: 31, Name: "Bless Revival", ManaSpent: 10, Range: 6, MaxTarget: 1,
	}}

	w.onSkillAttack(caster, skillCastRequest{Skill: 31, TargetID: target.ID, Motion: 5})

	revivedHP, maxHP := playerCurHP(target.Char), playerMaxHP(target.Char)
	if revivedHP == 0 || uint64(revivedHP)*100 < uint64(maxHP)*45 || uint64(revivedHP)*100 > uint64(maxHP)*60 ||
		!target.DeadAt.IsZero() || !target.InWorld ||
		w.playersByID[target.ID] != target || w.playersByCharacterUID[target.Char.UID] != target {
		t.Fatalf("revived member was not restored: hp=%d max=%d deadAt=%v inWorld=%v byID=%v uid=%q byUID=%v",
			revivedHP, maxHP, target.DeadAt, target.InWorld,
			w.playersByID[target.ID] == target, target.Char.UID, w.playersByCharacterUID[target.Char.UID] == target)
	}
	skillCost := uint32(skillManaCost(w.skills[31], 90, int(effectiveScore(caster.Char).SaveMana)))
	wantMP := beforeMP - skillCost - beforeMaxMP/10
	if playerCurMP(caster.Char) != wantMP || caster.SkillReady[31].IsZero() {
		t.Fatalf("successful revival did not charge and start cooldown: mp=%d want=%d skillCost=%d reviveCost=%d ready=%v",
			playerCurMP(caster.Char), wantMP, skillCost, beforeMaxMP/10, caster.SkillReady[31])
	}
	if (target.X == oldX && target.Y == oldY) ||
		chebyshev(target.X, target.Y, caster.X, caster.Y) > 3 {
		t.Fatalf("revived member did not warp to the caster: (%d,%d)", target.X, target.Y)
	}
	if w.findCriaPet(target.ID) != hatchling || hatchling.HP != 81 ||
		chebyshev(target.X, target.Y, hatchling.X, hatchling.Y) > summonFollowDistance {
		t.Fatal("revival warp left the hatchling behind or changed its state")
	}
	for _, viewer := range []*Player{target, caster} {
		warped, created := false, false
		for _, packet := range readPvPTestPackets(t, viewer) {
			header := wire.ParseHeader(packet)
			if header.Type == wire.OpAction && header.ID == target.ID &&
				binary.LittleEndian.Uint32(packet[20:24]) == 1 {
				warped = true
			}
			if header.Type == wire.OpCreateMob && binary.LittleEndian.Uint16(packet[16:18]) == hatchling.ID {
				if !warped || created || binary.LittleEndian.Uint16(packet[12:14]) != hatchling.X ||
					binary.LittleEndian.Uint16(packet[14:16]) != hatchling.Y {
					t.Fatalf("%s received an early, duplicate or stale hatchling", viewer.Char.Name)
				}
				created = true
			}
		}
		if !created || !viewer.hasVisible(hatchling.ID) {
			t.Fatalf("%s did not receive the hatchling after the revival warp", viewer.Char.Name)
		}
	}
}

func TestSkillAttackCastsThornWallThroughSpecialSkillPath(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	p.Char.LearnedSkill |= 1 << 26 // Special skill 98.
	p.Char.Score.MaxMP, p.Char.Score.CurMP = 1000, 1000
	applyScore(p.Char)
	w.terrain = loadedFlatTerrain()
	w.npcs = []model.NPCDef{{
		Name: "Vinha", Tipo: model.TipoNPC,
		Score: &model.Score{Version: model.ScoreVersion, MaxHP: 500, CurHP: 100},
	}}
	w.nextMobID = firstMobID
	w.skills = map[int]model.SkillDef{98: {
		Index: 98, Name: "Thorn Wall", ManaSpent: 10, Range: 6, Aggressive: 1,
	}}

	req := skillCastRequest{Skill: 98, TargetX: 2102, TargetY: 2100}
	packetsBefore := p.Session.QueuedPacketsForTest()
	for id := int(firstMobID); id <= int(^uint16(0)); id++ {
		w.mobsByID[uint16(id)] = nil // The allocator only needs the reserved map key.
	}
	w.onSkillAttack(p, req)
	if len(w.sephiraObjects) != 0 || playerCurMP(p.Char) != 1000 || !p.SkillReady[98].IsZero() ||
		p.Session.QueuedPacketsForTest() != packetsBefore {
		t.Fatalf("failed wall cast changed state: walls=%d mp=%d cooldown=%v packets=%d",
			len(w.sephiraObjects), playerCurMP(p.Char), p.SkillReady[98], p.Session.QueuedPacketsForTest())
	}
	clear(w.mobsByID)
	w.onSkillAttack(p, req)

	if len(w.sephiraObjects) != 1 || len(w.mobsByID) != 1 || playerCurMP(p.Char) != 990 ||
		p.SkillReady[98].IsZero() {
		t.Fatalf("special cast did not create the wall and settle its resources: walls=%d mobs=%d mp=%d cooldown=%v",
			len(w.sephiraObjects), len(w.mobsByID), playerCurMP(p.Char), p.SkillReady[98])
	}
}

func TestCriticalCoinArmorPublishesAfterAtomicCommit(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	p.Char.Class = 3
	p.Char.LearnedSkill = 1 << 14
	p.Char.Gold = 1000
	p.Char.Score.Mastery[2] = 5
	p.Char.Score.MaxMP, p.Char.Score.CurMP = 1000, 1000
	applyScore(p.Char)
	w.items[729] = model.ItemDef{Index: 729, StaticEffects: []model.StaticEffect{{Name: "EF_WTYPE", Value: 41}}}
	p.Char.Equip[6] = model.Item{Index: 729}
	w.skills = map[int]model.SkillDef{86: {
		Index: 86, Name: "Coin Armor", ManaSpent: 10, Delay: 1, AffectType: 1, AffectValue: 10, AffectTime: 10,
	}}
	claimCriticalTestPlayers(t, w, p)
	backend := &criticalTestStore{entered: make(chan criticalWrite, 1)}
	queue := newCriticalTestQueue(t, &criticalStateTestStore{&criticalBatchTestStore{backend}}, 1, 2)
	w.criticalWrites = newCriticalPersistenceOwner(queue)
	beforeMP := playerCurMP(p.Char)

	w.onSkillAttack(p, skillCastRequest{Skill: 86, TargetID: p.ID, Motion: 5})

	proposal := awaitCriticalWrite(t, backend.entered)
	if len(proposal.accounts) != 1 || proposal.accounts[0] == p.Account || proposal.accounts[0].Chars[0].Gold != 500 ||
		proposal.character == nil || proposal.character.uid != p.Char.UID ||
		len(proposal.character.state.Affects) != 1 || proposal.character.state.Affects[0].Type != 1 ||
		p.Char.Gold != 1000 || playerCurMP(p.Char) != beforeMP || p.Session.QueuedPacketsForTest() != 0 {
		t.Fatalf("Coin Armor did not stage the full cast without publication: proposal=%+v gold=%d mp=%d packets=%d",
			proposal, p.Char.Gold, playerCurMP(p.Char), p.Session.QueuedPacketsForTest())
	}
	w.applyCriticalCompletion(awaitCriticalResult(t, queue))
	if p.Char.Gold != 500 || playerCurMP(p.Char) != beforeMP-10 ||
		!hasActiveAffectAt(p.Char, 1, w.now()) || p.SkillReady[coinArmorSkill].IsZero() {
		t.Fatalf("committed Coin Armor did not install the cast: gold=%d mp=%d affect=%+v cooldown=%v",
			p.Char.Gold, playerCurMP(p.Char), p.Char.Affects[0], p.SkillReady[coinArmorSkill])
	}
}
