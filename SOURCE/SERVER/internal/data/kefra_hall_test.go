package data

import "testing"

// Keep one public Kefra and the hall population on walkable cells.
func TestKefraHallSpawnsKefraAndHisMagos(t *testing.T) {
	npcs, err := LoadNPCs("../../data/npcs")
	if err != nil {
		t.Fatal(err)
	}
	monsters := map[string]bool{}
	for _, npc := range npcs {
		monsters[npc.Name] = npc.IsMonster()
	}
	geners, err := LoadChannelNPCGener("../../data/spawns/NPCGener.txt")
	if err != nil {
		t.Fatal(err)
	}
	terrain, err := LoadTerrain("../../data/world/maps/HeightMap.dat", "../../data/world/maps/AttributeMap.dat")
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	bossGenerators := 0
	for _, gener := range geners {
		if gener.Enabled && (gener.Leader == "Kefra" || gener.Follower == "Kefra") {
			bossGenerators++
			x, y := gener.Segments[0].X, gener.Segments[0].Y
			if x != 2372 || y != 3932 || gener.Leader != "Kefra" || gener.MaxNumMob != 1 ||
				gener.MinuteGenerate <= 0 || gener.RespawnSeconds != 0 {
				t.Errorf("unexpected public Kefra generator %d at (%d,%d)", gener.Label, x, y)
			}
		}
		x, y := gener.Segments[0].X, gener.Segments[0].Y
		if !gener.Enabled || x < 2335 || x >= 2395 || y < 3896 || y >= 3955 {
			continue
		}
		counts[gener.Leader]++
		if !monsters[gener.Leader] || !terrain.Walkable(x, y) {
			t.Fatalf("%s spawn (%d,%d) has no monster template or is not walkable", gener.Leader, x, y)
		}
	}
	if bossGenerators != 1 || counts["Kefra"] != 1 || counts["Lich_Crunt"] != 2 || counts["Lich_Vatama"] != 2 ||
		counts["CepraGuard@"] != 17 || counts["DarkMage"] != 5 || len(counts) != 5 {
		t.Fatalf("Kefra hall spawns = %v", counts)
	}
}
