package game

import (
	"testing"
	"time"

	"wydgo/internal/model"
)

func TestMobAttackIgnoresUnavailableActorsAndNPCs(t *testing.T) {
	p, session := networkedTestPlayer(1, "Target", 101, 100)
	w := worldWithNetworkedPlayers(p)
	now := time.Unix(1_800_000_000, 0)

	mob := combatMob(1000, 100, 100)
	nonMonster := &Mob{ID: 1001, Def: &model.NPCDef{Tipo: "npc"}}
	missingDefinition := &Mob{ID: 1002}
	missingCharacter := *p
	missingCharacter.Char = nil

	for _, tc := range []struct {
		name   string
		mob    *Mob
		target *Player
	}{
		{name: "nil mob", target: p},
		{name: "missing mob definition", mob: missingDefinition, target: p},
		{name: "non monster NPC", mob: nonMonster, target: p},
		{name: "nil target", mob: mob},
		{name: "missing target character", mob: mob, target: &missingCharacter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			beforeHP := playerCurHP(p.Char)
			beforePackets := session.QueuedPacketsForTest()
			w.mobAttackPlayer(tc.mob, tc.target, now)
			if playerCurHP(p.Char) != beforeHP {
				t.Fatal("invalid attack changed target HP")
			}
			if session.QueuedPacketsForTest() != beforePackets {
				t.Fatal("invalid attack published packets")
			}
		})
	}
}

func TestMobMissPublishesAttackWithoutChangingVitals(t *testing.T) {
	p, session := networkedTestPlayer(1, "Target", 101, 100)
	p.Char.Score.Dex = 4000
	m := combatMob(1000, 100, 100)
	w := worldWithNetworkedPlayers(p)
	w.rng = fixedRNG{value: 99}
	w.registerMobSpatial(m)
	p.show(m.ID)

	beforeHP := playerCurHP(p.Char)
	w.mobAttackPlayer(m, p, time.Unix(1_800_000_000, 0))
	if playerCurHP(p.Char) != beforeHP {
		t.Fatalf("miss changed target HP: %d -> %d", beforeHP, playerCurHP(p.Char))
	}
	if p.LastAttackerID != 0 {
		t.Fatalf("miss recorded attacker %d", p.LastAttackerID)
	}
	if session.QueuedPacketsForTest() == 0 {
		t.Fatal("miss did not publish its attack animation")
	}
}

func TestClearInventoryRejectsGhostShopAndFilledCelestialSeal(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*Player)
		item  model.Item
	}{
		{
			name:  "open ghost shop",
			setup: func(p *Player) { p.GhostShop = &GhostShop{} },
			item:  model.Item{Index: 100},
		},
		{
			name: "filled Celestial seal",
			item: model.NewCelestialSeal("ABCD1234", 7),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w, p, st := handlerTestWorld(t)
			if tc.setup != nil {
				tc.setup(p)
			}
			p.Char.Inv[0] = tc.item
			before := p.Char.Inv

			w.executeClearInventory(p.Session, p)
			if p.Char.Inv != before {
				t.Fatal("rejected clear changed inventory")
			}
			if st.saves != 0 {
				t.Fatalf("rejected clear saved account %d times", st.saves)
			}
		})
	}
}
