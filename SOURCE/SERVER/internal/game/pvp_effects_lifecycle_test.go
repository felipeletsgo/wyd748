package game

import (
	"fmt"
	"testing"
	"time"

	"wydgo/internal/model"
	"wydgo/internal/wire"
)

func TestPvPCancellationBlocksCatalogPotionsUntilExpiry(t *testing.T) {
	catalog, volatiles := fairyDustCatalog(t)
	fixture := pvpCatalogFixture{catalog, pvpTestTerrain()}
	for _, itemID := range []uint16{400, 405} {
		t.Run(fixture.catalog.Items[itemID].Name, func(t *testing.T) {
			w, caster, huntress, clock := fixture.duel(0, 3)
			w.volatiles = volatiles
			if !pvpTestCast(t, w, huntress, huntress, 76) || !pvpTestCast(t, w, caster, huntress, 100) {
				t.Fatal("could not cast Immunity and Cancellation")
			}
			if hasActiveAffectAt(huntress.Char, 19, w.now()) || hasActiveAffectAt(huntress.Char, 32, w.now()) {
				t.Fatal("first Cancellation did more than remove Immunity")
			}
			clock.Advance(700 * time.Millisecond)
			mana := playerCurMP(caster.Char)
			if pvpTestCast(t, w, caster, huntress, 100) || playerCurMP(caster.Char) != mana {
				t.Fatal("early Cancellation bypassed cooldown or charged mana")
			}
			clock.Advance(300 * time.Millisecond)
			if !pvpTestCast(t, w, caster, huntress, 100) {
				t.Fatal("Cancellation rejected at its cooldown deadline")
			}
			status := activePlayerAffectAt(huntress.Char, 32, w.now())
			if status == nil || status.ExpiresAt.Sub(w.now()) != 8*time.Second {
				t.Fatalf("potion block = %+v, want 8 seconds", status)
			}
			huntress.Char.Inv[0] = model.Item{Index: itemID}
			setPlayerCurHP(huntress.Char, 500)
			setPlayerCurMP(huntress.Char, 500)
			use := func() {
				pkt := wire.Build(wire.OpUseItem, huntress.ID, 36)
				copy(pkt[12:], useItemPacket(0, 0)[12:])
				pvpTestFrame(t, w, huntress, pkt)
			}
			clock.Advance(8*time.Second - time.Millisecond)
			use()
			if huntress.Char.Inv[0].Index != itemID || playerCurHP(huntress.Char) != 500 ||
				playerCurMP(huntress.Char) != 500 || !huntress.PotionReadyAt.IsZero() {
				t.Fatal("blocked potion changed inventory, resources or cooldown")
			}
			clock.Advance(time.Millisecond)
			w.tickPlayerAffects(w.now())
			settleWrites(w)
			use()
			wantHP, wantMP := uint32(550), uint32(500)
			if itemID == 405 {
				wantHP, wantMP = 500, 550
			}
			if huntress.Char.Inv[0].Index != 0 || playerCurHP(huntress.Char) != wantHP ||
				playerCurMP(huntress.Char) != wantMP || huntress.PotionReadyAt.IsZero() {
				t.Fatalf("potion after expiry: slot=%d HP=%d MP=%d", huntress.Char.Inv[0].Index,
					playerCurHP(huntress.Char), playerCurMP(huntress.Char))
			}
		})
	}
}

func TestPvPCureRemovesSlowAndGatesPotionBlockByWhiteFinisher(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, learned := range []bool{false, true} {
		t.Run(fmt.Sprintf("WhiteFinisher=%v", learned), func(t *testing.T) {
			w, knight, foema, clock := fixture.duel(0, 1)
			if !learned {
				foema.Char.LearnedSkill &^= 1 << 7
			}
			movement := movementStepInterval(foema)
			if !pvpTestCast(t, w, knight, foema, 23) || movementStepInterval(foema) <= movement {
				t.Fatal("Freeze Spiral did not slow movement")
			}
			clock.Advance(250 * time.Millisecond)
			if !pvpTestCast(t, w, knight, foema, 100) || !hasActiveAffectAt(foema.Char, 32, w.now()) {
				t.Fatal("Cancellation did not block potions")
			}
			if !pvpTestCast(t, w, foema, foema, 25) ||
				hasActiveAffectAt(foema.Char, 1, w.now()) || movementStepInterval(foema) != movement {
				t.Fatal("Cure did not restore normal movement")
			}
			if blocked := hasActiveAffectAt(foema.Char, 32, w.now()); blocked == learned {
				t.Fatalf("potion block present=%v after Cure, white finisher learned=%v", blocked, learned)
			}
		})
	}
}

type pvpScriptedRolls []int

func (r *pvpScriptedRolls) Intn(n int) int {
	if len(*r) == 0 {
		return 0
	}
	roll := (*r)[0]
	*r = (*r)[1:]
	return min(roll, n-1)
}

func TestPvPDominateDrainsOrDispelsAfterSuccessfulHit(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, mode := range []string{"dispel", "drain", "miss"} {
		t.Run(mode, func(t *testing.T) {
			w, bm, huntress, _ := fixture.duel(2, 3)
			if !pvpTestCast(t, w, huntress, huntress, 76) {
				t.Fatal("Immunity was rejected")
			}
			for _, id := range []byte{2, 14, 16, 18, 32} {
				setAffectAt(huntress.Char, id, 1, 100, 10, w.now())
			}
			w.recalcPlayer(huntress.Char)
			switch mode {
			case "drain":
				w.rng = &pvpScriptedRolls{0, 99, 50}
			case "miss":
				w.rng = fixedRNG{value: 99}
			}
			hp, mp := playerCurHP(huntress.Char), playerCurMP(huntress.Char)
			if !pvpTestCast(t, w, bm, huntress, 49) || huntress.LastAttackerID == 0 && mode != "miss" {
				t.Fatal("Dominate did not cast or reach its target")
			}
			if mode != "dispel" && playerCurHP(huntress.Char) != hp {
				t.Fatal("Dominate damaged HP without a dispel")
			}
			if mode == "drain" {
				mp -= ((mp + 1) / 100) * 60
			}
			if playerCurMP(huntress.Char) != mp || !hasActiveAffectAt(huntress.Char, 2, w.now()) {
				t.Fatal("Dominate changed the wrong mana amount or removed Haste")
			}
			for _, id := range []byte{14, 16, 18, 19, 32} {
				if hasActiveAffectAt(huntress.Char, id, w.now()) == (mode == "dispel") {
					t.Fatalf("affect %d state did not match %s", id, mode)
				}
			}
		})
	}
}

func TestPvPResistReductionExpires(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	w, knight, target, clock := fixture.duel(0, 3)
	target.Char.Score.ResistFire, target.Char.Score.ResistIce = 30, 80
	target.Char.Score.ResistHoly, target.Char.Score.ResistThunder = 60, 50
	w.recalcPlayer(target.Char)
	before := playerElementalResists(target.Char)
	if !pvpTestCast(t, w, knight, target, 2) {
		t.Fatal("Slow Slash was rejected")
	}
	if got := playerElementalResists(target.Char); got != (model.ElementalResists{Ice: 30, Sacred: 10}) {
		t.Fatalf("resistances changed from %+v to %+v", before, got)
	}
	clock.Advance(8*time.Second - time.Millisecond)
	w.tickPlayerAffects(w.now())
	if playerElementalResists(target.Char) == before {
		t.Fatal("resistance reduction expired early")
	}
	clock.Advance(time.Millisecond)
	w.tickPlayerAffects(w.now())
	settleWrites(w)
	if playerElementalResists(target.Char) != before {
		t.Fatal("elemental resistances did not recover on expiry")
	}
}

func TestPvPOwnedEffectsClearOnRuntimeOrSourceChange(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, skill := range []int{34, 40} {
		for _, transition := range []string{"target-private", "caster-private", "caster-id-reused"} {
			t.Run(fmt.Sprintf("%d/%s", skill, transition), func(t *testing.T) {
				w, caster, target, clock := fixture.duel(1, 3)
				if !pvpTestCast(t, w, caster, target, skill) {
					t.Fatal("hostile skill did not cast")
				}
				typeID := byte(1)
				if skill == 40 {
					typeID = 20
				}
				affect := activePlayerAffectAt(target.Char, typeID, w.now())
				if affect == nil || affect.OwnerCharacterUID != caster.Char.UID {
					t.Fatal("target affect did not bind to its caster")
				}
				hp := playerCurHP(target.Char)
				switch transition {
				case "target-private", "caster-private":
					memberID := target.ID
					if transition == "caster-private" {
						memberID = caster.ID
					}
					instance := privateTestInstance("another-runtime", memberID)
					w.itemInstances = map[string]*ItemInstance{instance.RuntimeID: instance}
				case "caster-id-reused":
					delete(w.playersByCharacterUID, caster.Char.UID)
					caster.Char.UID = "replacement-character"
					claimPlayers(w)
					w.indexPlayerCharacter(caster)
				}
				drainPackets(caster)
				if skill == 40 {
					clock.Advance(8 * time.Second)
				} else {
					clock.Advance(time.Second)
				}
				w.tickPlayerAffects(w.now())
				settleWrites(w)
				if hasActiveAffectAt(target.Char, typeID, w.now()) || playerCurHP(target.Char) != hp {
					t.Fatal("old source still affected the target after the transition")
				}
				if transition != "caster-id-reused" && caster.Session.QueuedPacketsForTest() != 0 {
					t.Fatal("target's affect update leaked to the former source")
				}
			})
		}
	}
}

func TestPvPAurasShareTargetBudgetWithMonsters(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, test := range []struct{ class, skill int }{{1, 37}, {2, 54}} {
		t.Run(fixture.catalog.Skills[test.skill].Name, func(t *testing.T) {
			w, caster, first, clock := fixture.duel(test.class, 0)
			targets := []*Player{first}
			offsets := [][2]int{{1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}, {0, -1}}
			if test.skill == 37 {
				// Keep one enemy inside Lightning Storm's radius but farther than
				// the others to verify nearest-target ordering under the shared cap.
				offsets[5] = [2]int{0, -2}
			}
			for i, offset := range offsets {
				p, _ := networkedTestPlayer(uint16(i+3), fmt.Sprintf("Enemy%d", i), uint16(int(caster.X)+offset[0]), uint16(int(caster.Y)+offset[1]))
				p.PKMode = true
				p.Char.Score.MaxHP = 100000
				w.recalcPlayer(p.Char)
				setPlayerCurHP(p.Char, playerMaxHP(p.Char))
				w.players[p.Session], w.playersByID[p.ID] = p, p
				claimPlayers(w)
				w.indexPlayerCharacter(p)
				w.updatePlayerSpatial(p)
				p.show(caster.ID)
				caster.show(p.ID)
				targets = append(targets, p)
			}
			mobs := []*Mob{
				{ID: firstMobID, X: caster.X + 2, Y: caster.Y - 1, HP: 100000, GenerIndex: -1},
				{ID: firstMobID + 1, X: caster.X + 2, Y: caster.Y + 1, HP: 100000, GenerIndex: -1},
			}
			for _, mob := range mobs {
				mob.Def = testNPCDef(model.Score{MaxHP: 100000, CurHP: 100000})
				w.appendMobInstance(mob)
				w.registerMobSpatial(mob)
				caster.show(mob.ID)
			}
			if !pvpTestCast(t, w, caster, caster, test.skill) {
				t.Fatal("aura did not cast")
			}
			clock.Advance(8 * time.Second)
			w.tickPlayerAffects(w.now())
			for _, mob := range mobs {
				if mob.HP >= 100000 {
					t.Fatalf("pulse did not hit monster %d", mob.ID)
				}
			}
			for i, p := range targets {
				if hit := playerCurHP(p.Char) < playerMaxHP(p.Char); hit != (i < 4) {
					t.Fatalf("player %d hit=%v in six-target pulse with two monsters", p.ID, hit)
				}
			}
			hp := playerCurHP(first.Char)
			aura := activePlayerAffectAt(caster.Char, byte(w.skills[test.skill].TickType), w.now())
			clock.Advance(aura.ExpiresAt.Sub(w.now()))
			w.tickPlayerAffects(w.now())
			settleWrites(w)
			if playerCurHP(first.Char) != hp || *aura != (model.Affect{}) {
				t.Fatal("aura dealt a pulse at its expiry or retained an affect")
			}
		})
	}
}

func TestPvPAuraStopsHittingPlayersAfterCasterLeavesPKZone(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	w, caster, target, clock := fixture.duel(1, 0)
	if !pvpTestCast(t, w, caster, caster, 37) {
		t.Fatal("Lightning Storm was rejected")
	}
	caster.X, caster.Y = 2101, 2000
	caster.Char.X, caster.Char.Y = caster.X, caster.Y
	target.X, target.Y = 2102, 2000
	target.Char.X, target.Char.Y = target.X, target.Y
	w.updatePlayerSpatial(caster)
	w.updatePlayerSpatial(target)
	if w.terrain.PvPZone(caster.X, caster.Y) || w.terrain.PvPZone(target.X, target.Y) {
		t.Fatal("test players did not leave the PK zone")
	}
	before := playerCurHP(target.Char)
	clock.Advance(8 * time.Second)
	w.tickPlayerAffects(w.now())
	if playerCurHP(target.Char) != before {
		t.Fatal("PvP aura damaged a player after its caster entered a safe zone")
	}
}

func TestPvPRejectedSpellPreservesResources(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for _, name := range []string{"safe-caster", "safe-target", "party", "range", "other-runtime", "no-mana", "PK-off", "dead-target"} {
		t.Run(name, func(t *testing.T) {
			w, caster, target, _ := fixture.duel(0, 3)
			switch name {
			case "safe-caster":
				caster.X, target.X = 2100, 2099
			case "safe-target":
				caster.X, target.X = 2099, 2100
			case "party":
				party := &Party{Members: []*Player{caster, target}}
				caster.Party, target.Party = party, party
			case "range":
				target.X = caster.X - 20
			case "other-runtime":
				instance := privateTestInstance("separate-runtime", target.ID)
				w.itemInstances = map[string]*ItemInstance{instance.RuntimeID: instance}
			case "no-mana":
				setPlayerCurMP(caster.Char, 0)
			case "PK-off":
				caster.PKMode = false
			case "dead-target":
				setPlayerCurHP(target.Char, 0)
			}
			for _, p := range []*Player{caster, target} {
				p.Char.X = p.X
				w.updatePlayerSpatial(p)
			}
			hp, mana, affects := playerCurHP(target.Char), playerCurMP(caster.Char), target.Char.Affects
			if pvpTestCast(t, w, caster, target, 23) || playerCurMP(caster.Char) != mana ||
				playerCurHP(target.Char) != hp || target.Char.Affects != affects ||
				target.LastAttackerID != 0 || caster.CombatTargetID != 0 {
				t.Fatal("rejected Freeze Spiral mutated duel state")
			}
		})
	}
}

func pvpTestRouteNorth(t *testing.T, w *World, p *Player, path string) {
	t.Helper()
	pkt := wire.Build(wire.OpAction, p.ID, 52)
	request := movementRequestForTest(p.X, p.Y, p.X, p.Y-uint16(len(path)), path)
	copy(pkt[12:], request[12:])
	pvpTestFrame(t, w, p, pkt)
	settleWrites(w)
	if !p.MovePublished || len(p.MoveAuthorityRoute) != len(path) {
		t.Fatal("server did not accept the movement route")
	}
}

func TestPvPNewMovementRouteUsesSlowAndRecoversAfterExpiry(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	w, foema, target, clock := fixture.duel(1, 3)
	start := clock.Now()
	normal := movementStepInterval(target)
	if !pvpTestCast(t, w, foema, target, 34) {
		t.Fatal("Ice Spear did not cast")
	}
	slow := movementStepInterval(target)
	if slow <= normal {
		t.Fatal("Ice Spear did not reduce movement speed")
	}
	initialY := target.Y
	pvpTestRouteNorth(t, w, target, "2")
	clock.Advance(normal)
	w.advancePlayerMovement(target, w.now())
	if target.Y != initialY {
		t.Fatal("slowed character moved before its step deadline")
	}
	clock.Advance(slow - normal)
	w.advancePlayerMovement(target, w.now())
	if target.Y != initialY-1 {
		t.Fatal("slowed character did not move at its step deadline")
	}
	clock.Advance(start.Add(8 * time.Second).Sub(w.now()))
	w.tickPlayerAffects(w.now())
	settleWrites(w)
	pvpTestRouteNorth(t, w, target, "2")
	clock.Advance(normal)
	w.advancePlayerMovement(target, w.now())
	if target.Y != initialY-2 || hasActiveAffectAt(target.Char, 1, w.now()) {
		t.Fatal("normal movement did not return after expiry")
	}
}

func TestPvPFreezeBladeChangesDoubleChanceWithoutBlockingSwings(t *testing.T) {
	fixture := newPvPCatalogFixture(t)
	for class, name := range pvpTestClasses {
		t.Run(name, func(t *testing.T) {
			w, knight, target, clock := fixture.duel(0, class)
			target.Char.Score.Dex = 550
			w.recalcPlayer(target.Char)
			movement := movementStepInterval(target)
			speed, double, intelligence := attackSpeedPercent(target.Char), doubleHitChance(target.Char), playerInt(target.Char)
			if !pvpTestCast(t, w, knight, target, 19) || !hasActiveAffectAt(target.Char, 7, w.now()) {
				t.Fatal("Freeze Blade did not apply its affect")
			}
			if attackSpeedPercent(target.Char) != speed-45 || doubleHitChance(target.Char) != 10 ||
				double != 100 || playerInt(target.Char) != intelligence-45 || movementStepInterval(target) != movement {
				t.Fatalf("unexpected combat stats after Freeze Blade: speed=%d double=%d INT=%d",
					attackSpeedPercent(target.Char), doubleHitChance(target.Char), playerInt(target.Char))
			}
			if !pvpTestSwing(t, w, target, knight) {
				t.Fatal("first swing failed while affected")
			}
			clock.Advance(600 * time.Millisecond)
			if pvpTestSwing(t, w, target, knight) {
				t.Fatal("second swing was admitted before its deadline")
			}
			clock.Advance(300 * time.Millisecond)
			if !pvpTestSwing(t, w, target, knight) {
				t.Fatal("Freeze Blade changed the physical action interval")
			}
			clock.Advance(7100 * time.Millisecond)
			w.tickPlayerAffects(w.now())
			settleWrites(w)
			if hasActiveAffectAt(target.Char, 7, w.now()) || attackSpeedPercent(target.Char) != speed ||
				doubleHitChance(target.Char) != double || playerInt(target.Char) != intelligence {
				t.Fatal("combat stats did not recover on expiry")
			}
		})
	}
}
