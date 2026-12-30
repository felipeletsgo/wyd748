package game

import (
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestPoisonMistAfterApproachToMovingMonster(t *testing.T) {
	w, caster, _ := handlerTestWorld(t)
	catalog := reportTestCatalog(t)
	clock := newFakeClock(time.Unix(1_800_000_000, 0))
	w.clock, w.rng = clock, fixedRNG{}
	w.items, w.skills = catalog.Items, catalog.Skills
	const skill = 40
	caster.Char.Class, caster.Char.LearnedSkill = 1, 1<<(skill-24)
	caster.Char.Score.Mastery[3] = 100
	w.recalcPlayer(caster.Char)
	setPlayerCurMP(caster.Char, playerMaxMP(caster.Char))
	effectiveScore(caster.Char).AttackRun = 7

	const initialHP = 10000
	mob := &Mob{ID: 1000, X: 2106, Y: 2100, HP: initialHP,
		Def: testNPCDef(model.Score{MaxHP: initialHP, CurHP: initialHP, AttackRun: 2})}
	w.mobs = append(w.mobs, mob)
	w.registerMobSpatial(mob)
	caster.show(mob.ID)
	if steps := w.moveMobToward(mob, 2110, 2100, 0, clock.Now()); steps != 4 || mob.X != 2110 {
		t.Fatalf("moving target ended at x=%d after %d steps", mob.X, steps)
	}

	cast := func(tick uint32, perceivedX uint16) {
		t.Helper()
		pkt := wire.SkillHit(caster.ID, mob.ID, caster.X, caster.Y, perceivedX, mob.Y, 0, 0, 0, 0, skill, 5, 1)
		binary.LittleEndian.PutUint32(pkt[8:12], tick)
		wire.FinishPacket(pkt, 1)
		if !wire.Decrypt(pkt) {
			t.Fatal("invalid Poison request")
		}
		w.handle(command{s: caster.Session, pkt: pkt})
	}
	beforeMP := playerCurMP(caster.Char)
	// The client stops drawing the first tile after one step and the lag allowance.
	clock.Advance(mobMoveDelay(2) + mobTrailLag + time.Millisecond)
	cast(1000, 2106)
	if mob.HP != initialHP || playerCurMP(caster.Char) != beforeMP || !caster.SkillReady[skill].IsZero() {
		t.Fatal("a monster's former tile must not be used to accept an out-of-range cast")
	}
	w.onMove(caster.Session, movementRequestForTest(2100, 2100, 2104, 2100, "6666"))
	clock.Advance(time.Second)
	cast(2000, mob.X)
	if caster.X != 2104 || mob.HP >= initialHP || playerCurMP(caster.Char) >= beforeMP || caster.SkillReady[skill].IsZero() {
		t.Fatalf("Poison after approach: x=%d mob HP=%d caster MP=%d ready=%v",
			caster.X, mob.HP, playerCurMP(caster.Char), caster.SkillReady[skill])
	}
	for {
		pkt, ok := caster.Session.DequeuePacketForTest()
		if !ok {
			t.Fatal("missing authoritative Poison damage result")
		}
		if !wire.Decrypt(pkt) {
			t.Fatal("invalid attack result checksum")
		}
		if wire.ParseHeader(pkt).Type == wire.OpAttackOne && len(pkt) == 60 && parseAttackSkill(pkt).Skill == skill {
			if pkt[30] != 0 || binary.LittleEndian.Uint16(pkt[44:46]) != mob.ID ||
				binary.LittleEndian.Uint32(pkt[56:60]) != initialHP-mob.HP {
				t.Fatal("Poison result must report authoritative damage against the selected monster")
			}
			break
		}
	}
	afterHit := mob.HP
	clock.Advance(8 * time.Second)
	w.tickMobAffects(clock.Now(), 0, 1)
	if mob.HP >= afterHit {
		t.Fatal("Poison did not tick on the same monster after 8 seconds")
	}
}

func TestPoisonMistFourTicksAtEightSecondIntervals(t *testing.T) {
	w, owner, caster, target := bmSummonPvPWorld(t, 2000)
	clock := newFakeClock(time.Unix(1_800_000_000, 0))
	w.clock = clock
	start := clock.Now()
	target.HP = 1000
	w.applySkillMobEffects(caster, target, model.SkillDef{Index: 40, AffectType: 20, AffectValue: 100, AffectTime: 3}, 20)
	drainPackets(owner)
	drainPackets(caster)
	for _, seconds := range []int{8, 16, 24, 32} {
		clock.current = start.Add(time.Duration(seconds)*time.Second + 250*time.Millisecond)
		before := target.HP
		w.tickMobAffects(clock.Now(), 0, 1)
		if target.HP != before-110 {
			t.Fatalf("tick at %ds: HP=%d, want %d", seconds, target.HP, before-110)
		}
		for _, viewer := range []*Player{owner, caster} {
			found := false
			for pkt, ok := viewer.Session.DequeuePacketForTest(); ok; pkt, ok = viewer.Session.DequeuePacketForTest() {
				if !wire.Decrypt(pkt) {
					t.Fatal("invalid poison packet")
				}
				if wire.ParseHeader(pkt).Type == wire.OpAttackOne && binary.LittleEndian.Uint16(pkt[44:46]) == target.ID && binary.LittleEndian.Uint16(pkt[46:48]) == 110 {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing floating poison hit at %ds for viewer %d", seconds, viewer.ID)
			}
		}
		w.tickMobAffects(clock.Now(), 0, 1)
		if target.HP != before-110 {
			t.Fatal("repeated tick damaged twice")
		}
	}
	if target.Affects[0] != (model.Affect{}) {
		t.Fatal("final tick did not expire poison")
	}
}

func TestPoisonMistPvPFromCatalog(t *testing.T) {
	catalog := reportTestCatalog(t)
	for _, name := range []string{"four-ticks", "immunity", "safe-cell"} {
		t.Run(name, func(t *testing.T) {
			caster, _ := networkedTestPlayer(1, "Caster", 2090, 2000)
			target, _ := networkedTestPlayer(2, "Target", 2091, 2000)
			w := worldWithNetworkedPlayers(caster, target)
			start := time.Unix(1800000000, 0)
			clock := newFakeClock(start)
			w.clock, w.rng, w.terrain = clock, fixedRNG{}, pvpTestTerrain()
			w.items, w.skills = catalog.Items, catalog.Skills
			caster.PKMode, target.PKMode = true, true
			caster.show(target.ID)
			target.show(caster.ID)
			caster.Char.Class, caster.Char.LearnedSkill = 1, 1<<(40-24)
			caster.Char.Score.Mastery[3] = 100
			w.recalcPlayer(caster.Char)
			setPlayerCurMP(caster.Char, playerMaxMP(caster.Char))
			target.Char.Score.MaxHP, target.Char.RuntimeScore.MaxHP = 100000, 100000
			setPlayerCurHP(target.Char, 100000)
			if name == "immunity" {
				setAffectAt(target.Char, 19, 15, 100, 150, start)
			}

			pkt := wire.SkillHit(caster.ID, target.ID, caster.X, caster.Y, target.X, target.Y,
				0, 0, 0, 0, 40, 5, 1)
			binary.LittleEndian.PutUint32(pkt[8:12], 1000)
			wire.FinishPacket(pkt, 1)
			if !wire.Decrypt(pkt) {
				t.Fatal("invalid Poison request")
			}
			w.handle(command{s: caster.Session, pkt: pkt})
			afterHit := playerCurHP(target.Char)
			if afterHit >= 100000 {
				t.Fatal("Poison did not hit the player")
			}
			poison := activePlayerAffectAt(target.Char, 20, start)
			if name == "immunity" {
				if poison != nil {
					t.Fatal("Poison applied through Immunity")
				}
				return
			}
			if poison == nil || poison.OwnerCharacterUID != caster.Char.UID ||
				poison.ExpiresAt != start.Add(32*time.Second) || !poison.FinalTickAtExpiry {
				t.Fatalf("Poison did not install a 32s schedule: %+v", poison)
			}
			damage := uint32(poison.Level/2 + w.skills[40].TickValue)
			w.handle(command{s: caster.Session, pkt: pkt})
			if playerCurHP(target.Char) != afterHit {
				t.Fatal("replayed cast damaged the target")
			}
			if name == "safe-cell" {
				target.X = 2100
				w.updatePlayerSpatial(target)
				damage = 0
			}
			for tick := range 4 {
				clock.Advance(8 * time.Second)
				w.tickPlayerAffects(clock.Now())
				settleWrites(w)
				w.tickPlayerAffects(clock.Now())
				want := afterHit - uint32(tick+1)*damage
				if hp := playerCurHP(target.Char); hp != want {
					t.Fatalf("tick %d HP = %d, want %d", tick+1, hp, want)
				}
				drainPackets(caster)
				drainPackets(target)
			}
			clock.Advance(8 * time.Second)
			w.tickPlayerAffects(clock.Now())
			if *poison != (model.Affect{}) || playerCurHP(target.Char) != afterHit-4*damage {
				t.Fatal("Poison persisted or ticked after expiration")
			}
		})
	}
}

func TestTimedItemSweepRefreshesDisplayWithoutAccountWrite(t *testing.T) {
	w, p, st, session := costumeSlotTestWorld(t)
	p.Char.Inv[0] = model.Item{}
	p.Char.Equip[model.CostumeSlot] = model.Item{Index: 3900, UID: "33333333333343338333333333333333", ExpiresUnix: w.now().Add(7 * 24 * time.Hour).Unix()}
	before := p.Char.Equip[model.CostumeSlot]
	for _, at := range []time.Time{w.now(), w.now().Add(time.Minute)} {
		w.tickTimedItems(at)
		pkt, ok := session.DequeuePacketForTest()
		if !ok || !wire.Decrypt(pkt) || wire.ParseHeader(pkt).Type != wire.OpSendItem || binary.LittleEndian.Uint16(pkt[14:16]) != uint16(model.CostumeSlot) {
			t.Fatal("timed item display was not refreshed")
		}
		if st.saves != 0 || p.Char.Equip[model.CostumeSlot] != before {
			t.Fatal("display refresh mutated or persisted the item")
		}
	}
}

func TestFullHPHealReportsCalculatedAmount(t *testing.T) {
	w, _, caster, _ := bmSummonPvPWorld(t, 2000)
	caster.Char.Class = 1
	setPlayerCurHP(caster.Char, playerMaxHP(caster.Char))
	for _, skill := range []int{27, 29} {
		before := playerCurHP(caster.Char)
		results := w.applySupportSkillToTargets(caster, []*Player{caster}, model.SkillDef{Index: skill, InstanceValue: 100}, 200)
		if len(results) != 1 || results[0].hpDelta != uint32(foemaHealAmount(caster.Char, skill, 200, 100)) || playerCurHP(caster.Char) != before {
			t.Fatalf("heal %d: %#v", skill, results)
		}
	}
}

func TestPoisonMistPlayerTicksSurviveReconnect(t *testing.T) {
	w, target, caster, _ := bmSummonPvPWorld(t, 2000)
	start := time.Unix(1_800_000_000, 0)
	w.clock = newFakeClock(start)
	setOwnedAffectForPlayerAt(target.Char, caster, 20, 1, 0, 4, start)
	for i := range target.Char.Affects {
		if target.Char.Affects[i].Type == 20 {
			target.Char.Affects[i].FinalTickAtExpiry = true
		}
	}
	initialHP := playerCurHP(target.Char)
	w.tickPlayerAffects(start.Add(8250 * time.Millisecond))
	state := buildCharState(target, start.Add(9*time.Second))
	payload, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	state = &model.CharState{}
	if err := json.Unmarshal(payload, state); err != nil {
		t.Fatal(err)
	}
	clear(target.Char.Affects[:])
	w.applyCharState(target, state, start.Add(9*time.Second))
	for _, seconds := range []int{16, 24, 32} {
		w.tickPlayerAffects(start.Add(time.Duration(seconds)*time.Second + 250*time.Millisecond))
		settleWrites(w)
	}
	if playerCurHP(target.Char) != initialHP-4 || target.Char.Affects[0].Type != 0 {
		t.Fatalf("poison cadence lost on reconnect: hp=%d want=%d affect=%+v", playerCurHP(target.Char), initialHP-4, target.Char.Affects[0])
	}
}

func TestGuardianCannonHitsAuthorizedPlayerAndRequiresMapCannon(t *testing.T) {
	w, target, caster, _ := bmSummonPvPWorld(t, 2000)
	w.rng = fixedRNG{}
	target.X, target.Y = caster.X+4, caster.Y
	w.updatePlayerSpatial(target)
	target.Char.Score.MaxHP, target.Char.RuntimeScore.MaxHP = 100000, 100000
	setPlayerCurHP(target.Char, 100000)
	bit, ok := specialSkillBit(97)
	if !ok {
		t.Fatal("missing cannon skill bit")
	}
	caster.Char.LearnedSkill |= uint32(1) << bit
	w.skills = map[int]model.SkillDef{97: {Index: 97, Aggressive: 1, Range: 13, MaxTarget: 13, TargetType: 4, InstanceType: 2, InstanceValue: 500}}
	w.setGroundItemsForTest(&GroundItem{ID: 15001, Item: model.Item{Index: 746}, X: caster.X, Y: caster.Y})
	req := skillCastRequest{Skill: 97, TargetID: target.ID, TargetX: target.X, TargetY: target.Y}
	w.onSkillAttack(caster, req)
	if playerCurHP(target.Char) >= 100000 {
		t.Fatal("cannon rejected an authorized player target")
	}
	before := playerCurHP(target.Char)
	w.setGroundItemsForTest()
	caster.SkillReady[97] = time.Time{}
	w.onSkillAttack(caster, req)
	settleWrites(w)
	if playerCurHP(target.Char) != before {
		t.Fatal("cannon fired without a map cannon")
	}
}

func TestReturnScrollPreservesWideMana(t *testing.T) {
	w, p, _ := handlerTestWorld(t)
	p.Char.Class = 1
	p.Char.Score.MaxMP = 322670
	p.Char.RuntimeScore.MaxMP = 322670
	setPlayerCurMP(p.Char, 322670)
	w.volatiles = model.VolatileCatalog{Rules: map[int]model.VolatileRule{11: {Action: "recall", Consume: true}}, ItemCodes: map[uint16]int{900: 11}}
	w.items[900] = model.ItemDef{Index: 900}
	p.Char.Inv[0] = model.Item{Index: 900, UID: "return-scroll"}
	w.onUseItem(p.Session, useItemPacket(0, 0))
	settleWrites(w)
	if playerCurMP(p.Char) != 322670 {
		t.Fatalf("return scroll truncated MP to %d", playerCurMP(p.Char))
	}
}

func TestIronSpearAcceptsAllEightNeighbours(t *testing.T) {
	for dx := -2; dx <= 2; dx++ {
		for dy := -2; dy <= 2; dy++ {
			want := absInt(dx) <= 1 && absInt(dy) <= 1 && (dx != 0 || dy != 0)
			if got := besideTile(100, 100, uint16(100+dx), uint16(100+dy)); got != want {
				t.Fatalf("offset %d,%d: %t", dx, dy, got)
			}
		}
	}
}
