package data

import "testing"

// Gate definitions remain usable when an operator enables their spawns.
func TestBossGatesTeleportToTheBossEntrances(t *testing.T) {
	terrain, err := LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	bosses, err := LoadBossCatalog("../../data/content/boss")
	if err != nil {
		t.Fatal(err)
	}
	quests, err := LoadQuests("../../data/content/quests.json")
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		boss, gate                 string
		bossX, bossY, gateX, gateY uint16
	}{
		{"Black Archmage", "ArchmageGate", 3910, 3418, 3893, 3418},
		{"Guardian of the Ruins", "GuardianGate", 3806, 4019, 3792, 4006},
		{"Demon Lord", "DemonGate", 731, 3173, 711, 3169},
		{"Ancient Necromancer", "NecroGate", 2083, 347, 2087, 328},
	}
	for _, w := range want {
		found := false
		for _, boss := range bosses.Bosses {
			if boss.Name == w.boss {
				found = boss.Spawn.X == w.bossX && boss.Spawn.Y == w.bossY
			}
		}
		if !found || !terrain.Walkable(w.bossX, w.bossY) {
			t.Fatalf("%s is not spawned at walkable (%d,%d)", w.boss, w.bossX, w.bossY)
		}
		var quest bool
		for _, q := range quests.Quests {
			if q.NPC == w.gate {
				quest = q.Repeatable && q.Rewards.Teleport != nil &&
					q.Rewards.Teleport.X == w.gateX && q.Rewards.Teleport.Y == w.gateY &&
					q.Requires.MinLevel == 0 && q.Requires.Gold == 0 && len(q.Consumes) == 0
			}
		}
		if !quest || !terrain.Walkable(w.gateX, w.gateY) {
			t.Fatalf("%s does not teleport freely to walkable (%d,%d)", w.gate, w.gateX, w.gateY)
		}
	}
}
