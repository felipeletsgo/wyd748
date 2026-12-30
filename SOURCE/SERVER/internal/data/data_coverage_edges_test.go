package data

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wydgo/internal/model"
)

func TestBossAndLuaDecoderEdgeFailures(t *testing.T) {
	if _, err := LoadBossCatalog("invalid\x00dir"); err == nil {
		t.Fatal("LoadBossCatalog accepted NUL path")
	}

	sub := filepath.Join(t.TempDir(), "bosses")
	if err := os.MkdirAll(filepath.Join(sub, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "README.txt"), []byte("ignore"), 0o600); err != nil {
		t.Fatal(err)
	}
	if cat, err := LoadBossCatalog(sub); err != nil || len(cat.Bosses) != 0 {
		t.Fatalf("LoadBossCatalog ignored non-lua entries: %+v %v", cat, err)
	}

	cases := []struct {
		name string
		lua  string
	}{
		{"empty return", `local x = 1`},
		{"non-string type", `return { id = "b", npc = "Dragon", type = 123 }`},
		{"spawn not table", `return { id = "b", npc = "Dragon", type = "chaser", spawn = 1 }`},
		{"stats not table", `return { id = "b", npc = "Dragon", type = "chaser", stats = 1 }`},
		{"area_reward not table", `return { id = "b", npc = "Dragon", type = "chaser", area_reward = 1 }`},
		{"area_reward fields", `return { id = "b", npc = "Dragon", type = "chaser", spawn = { x = 100, y = 100 }, area_reward = { item = 0, amount = 1 } }`},
		{"skills field err", `return { id = "b", npc = "Dragon", type = "caster", skills = { { id = "bad" } } }`},
		{"summons field err", `return { id = "b", npc = "Dragon", type = "summoner", summons = { { count = "bad" } } }`},
		{"phases non-string type", `return { id = "b", npc = "Dragon", type = "phased", phases = { { hp_percent = 50, type = 9 } } }`},
		{"phases field err", `return { id = "b", npc = "Dragon", type = "phased", phases = { { hp_percent = "bad" } } }`},
		{"drops field err", `return { id = "b", npc = "Dragon", type = "chaser", drops = { { item = "bad" } } }`},
		{"list multiple bad keys", `return { id = "b", npc = "Dragon", type = "caster", skills = { a = {}, b = {} } }`},
		{"int non-number", `return { id = "b", npc = "Dragon", type = "chaser", spawn = { x = 10, y = 10, respawn_seconds = "bad" } }`},
		{"uint32 non-number", `return { id = "b", npc = "Dragon", type = "chaser", stats = { max_hp = "bad" } }`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "boss.lua"), []byte(tc.lua), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadBossCatalog(dir); err == nil {
				t.Fatalf("LoadBossCatalog accepted %s", tc.name)
			}
		})
	}
}

func TestCatalogNPCInitItemsAndSimpleLoadersEdgeFailures(t *testing.T) {
	dir := t.TempDir()
	effectPath := filepath.Join(dir, "ItemEffect.h")
	itemListPath := filepath.Join(dir, "itemlist.csv")
	itemNamePath := filepath.Join(dir, "Itemname.csv")
	skillPath := filepath.Join(dir, "SkillData.csv")

	// Missing ItemEffect.h
	if _, err := LoadCatalog(itemListPath, itemNamePath, effectPath, skillPath); err == nil {
		t.Fatal("LoadCatalog accepted missing ItemEffect.h")
	}

	if err := os.WriteFile(effectPath, []byte("#define EF_DAMAGE 2\n#define EF_CLASS 22\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Missing itemlist.csv
	if _, err := LoadCatalog(itemListPath, itemNamePath, effectPath, skillPath); err == nil {
		t.Fatal("LoadCatalog accepted missing itemlist.csv")
	}

	// Unknown static effect in itemlist.csv
	if err := os.WriteFile(itemListPath, []byte("1,Sword,0.0,0.0.0.0.0,0,10,1,0,0,EF_UNKNOWN,1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCatalog(itemListPath, itemNamePath, effectPath, skillPath); err == nil {
		t.Fatal("LoadCatalog accepted unknown static effect")
	}

	// Blank trailing static effect name + missing Itemname.csv
	if err := os.WriteFile(itemListPath, []byte("1,Sword,0.0,0.0.0.0.0,0,10,1,0,0, ,1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCatalog(itemListPath, itemNamePath, effectPath, skillPath); err == nil {
		t.Fatal("LoadCatalog accepted missing Itemname.csv")
	}

	// Valid Itemname.csv + missing SkillData.csv
	if err := os.WriteFile(itemNamePath, []byte("1,Sword\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCatalog(itemListPath, itemNamePath, effectPath, skillPath); err == nil {
		t.Fatal("LoadCatalog accepted missing SkillData.csv")
	}

	// Invalid ActAlt dotted integer in SkillData.csv
	badSkillRow := strings.Repeat("0,", 13) + "0.0.0.0.0.0.0.0,bad.0.0.0.0.0.0.0," + strings.Repeat("0,", 6) + "Slash\n"
	if err := os.WriteFile(skillPath, []byte(badSkillRow), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCatalog(itemListPath, itemNamePath, effectPath, skillPath); err == nil {
		t.Fatal("LoadCatalog accepted invalid ActAlt in SkillData.csv")
	}

	// Malformed CSV quote error
	csvQuote := filepath.Join(dir, "badquote.csv")
	if err := os.WriteFile(csvQuote, []byte("1,\"unclosed\n1,a\"b,0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := records(csvQuote, func([]string) error { return nil }); err == nil {
		t.Fatal("records accepted an unclosed quote")
	}

	// Simple missing/dir errors across LoadClientIntegrity, LoadColosseum, LoadNPCs, LoadDropRates, LoadMounts, LoadNetworkAdmission, LoadQuestZones, LoadNPCGener
	missing := filepath.Join(dir, "missing.json")
	if _, err := LoadClientIntegrity(missing); err == nil {
		t.Fatal("LoadClientIntegrity accepted missing file")
	}
	if _, err := LoadColosseum(dir); err == nil {
		t.Fatal("LoadColosseum accepted missing ColiseuN.txt")
	}
	if _, err := LoadNPCs(missing); err == nil {
		t.Fatal("LoadNPCs accepted missing path")
	}
	npcDir := filepath.Join(dir, "npcs")
	if err := os.MkdirAll(npcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(npcDir, "bad.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadNPCs(npcDir); err == nil {
		t.Fatal("LoadNPCs accepted invalid NPC in directory")
	}
	if err := os.WriteFile(filepath.Join(dir, "trailing.json"), []byte(`{"name":"Shop","score":{"version":2}} extra`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadNPCs(filepath.Join(dir, "trailing.json")); err == nil {
		t.Fatal("LoadNPCs accepted trailing JSON")
	}
	outOfRangeNPC := model.NPCDef{
		Name:  "Shop",
		Tipo:  model.TipoNPC,
		Score: &model.Score{Version: model.ScoreVersion},
		Vende: []model.Item{{Index: model.ItemListSize}},
	}
	if _, err := ValidateNPCDefinition(outOfRangeNPC, nil); err == nil {
		t.Fatal("ValidateNPCDefinition accepted out-of-range item index")
	}

	if _, err := LoadDropRates(missing); err == nil {
		t.Fatal("LoadDropRates accepted missing file")
	}
	badJSON := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badJSON, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDropRates(badJSON); err == nil {
		t.Fatal("LoadDropRates accepted malformed JSON")
	}
	if _, err := LoadMounts(dir); err == nil {
		t.Fatal("LoadMounts accepted directory path")
	}
	if _, err := LoadQuestZones(dir); err == nil {
		t.Fatal("LoadQuestZones accepted directory path")
	}
	if _, err := LoadNetworkAdmission(missing); err == nil {
		t.Fatal("LoadNetworkAdmission accepted missing file")
	}

	// NPCGener short field line (< 2 fields)
	generPath := filepath.Join(dir, "gener.txt")
	if err := os.WriteFile(generPath, []byte("#[0]\nOrphanToken\nLeader:\tWolf\nMaxNumMob:\t1\nMinGroup:\t1\nMaxGroup:\t1\nStartX:\t100\nStartY:\t100\nSegment1X:\t100\nSegment1Y:\t100\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if geners, err := LoadNPCGener(generPath); err != nil || len(geners) != 1 {
		t.Fatalf("LoadNPCGener with single-token line = %+v, %v", geners, err)
	}

	// LoadInitItems edge cases: <4 columns, # comment, non-int, out-of-range, invalid coord, missing catalog item, duplicate cell
	items := map[uint16]model.ItemDef{10: {Index: 10}}
	for name, content := range map[string]string{
		"short":     "10,100,100\n",
		"non-int":   "10,abc,100,0\n",
		"range":     "10,70000,100,0\n",
		"coord":     "10,0,100,0\n",
		"missing":   "99,100,100,0\n",
		"duplicate": "10,100,100,0 # gate\n10,100,100,1\n",
	} {
		p := filepath.Join(dir, "init_"+name+".csv")
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadInitItems(p, items); err == nil {
			t.Fatalf("LoadInitItems(%s) succeeded unexpectedly", name)
		}
	}
}

func TestServerConfigAndVolatileInstanceGeneratorEdgeFailures(t *testing.T) {
	dir := t.TempDir()
	baseCfg := "database_url=postgres://localhost/wyd\nadmin_access_pin=001234\n"

	for name, extra := range map[string]string{
		"missing db url":  "database_url=\ndatabase_url_env=\n",
		"batch window":    baseCfg + "output_batch_window_us=1001\n",
		"group no prefix": baseCfg + "listen_address=127.0.0.1:8281\nloadtest_spawn_group_size=4\n",
		"group public ip": baseCfg + "listen_address=0.0.0.0:8281\nloadtest_account_prefix=bota\nloadtest_spawn=2100,2100\nloadtest_spawn_group_size=4\n",
	} {
		p := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".cfg")
		if err := os.WriteFile(p, []byte(extra), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadServerConfig(p); err == nil {
			t.Fatalf("LoadServerConfig(%s) succeeded unexpectedly", name)
		}
	}

	// Instance generator cache direct edge checks
	genDir := filepath.Join(dir, "gen")
	if err := os.MkdirAll(genDir, 0o755); err != nil {
		t.Fatal(err)
	}
	emptyStartGen := filepath.Join(genDir, "nostart.txt")
	if err := os.WriteFile(emptyStartGen, []byte("#[1]\nLeader:\tWolf\nMaxNumMob:\t1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	emptyGen := filepath.Join(genDir, "empty.txt")
	if err := os.WriteFile(emptyGen, []byte("// empty\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	validGen := filepath.Join(genDir, "valid.txt")
	if err := os.WriteFile(validGen, []byte("#[1]\nLeader:\tWolf\nMaxNumMob:\t1\nMinGroup:\t1\nMaxGroup:\t1\nSegment1X:\t100\nSegment1Y:\t100\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cache := &instanceGeneratorCache{dir: genDir, files: make(map[string][]model.NPCGener)}
	if _, err := cache.spawns("nostart.txt", nil, ""); err == nil {
		t.Fatal("spawns accepted block without start coordinates")
	}
	if err := cache.expand("uxmal-ver", &model.VolatileInstance{Uxmal: &model.VolatileUxmal{Version: 999}}); err == nil {
		t.Fatal("expand accepted unsupported Uxmal version")
	}
	if err := cache.expand("gen-err", &model.VolatileInstance{Generator: "missing.txt"}); err == nil {
		t.Fatal("expand accepted missing generator file")
	}
	if err := cache.expand("stage-no-ids", &model.VolatileInstance{Stages: []model.VolatileInstanceStage{{Generator: "valid.txt"}}}); err == nil {
		t.Fatal("expand accepted stage without generatorIds")
	}
	if err := cache.expand("stage-comp-err", &model.VolatileInstance{Stages: []model.VolatileInstanceStage{{
		Generator:              "valid.txt",
		GeneratorIDs:           []int{1},
		CompletionGeneratorIDs: []int{99},
	}}}); err == nil {
		t.Fatal("expand accepted missing completionGeneratorIds block")
	}
	if err := cache.expandRuneTrack("empty-room", &model.VolatileUxmal{
		Version:        759,
		RoomGenerators: []string{"empty.txt", "a.txt", "b.txt", "c.txt", "d.txt", "e.txt", "f.txt"},
	}); err == nil {
		t.Fatal("expandRuneTrack accepted empty room generator file")
	}
	if err := cache.expandHellGate("hg-inline", &model.VolatileHellGate{
		Corridors: []model.VolatileInstanceSpawn{{NPC: "Skeleton", Count: 1, X: 100, Y: 100}},
	}); err == nil {
		t.Fatal("expandHellGate accepted a room without a version")
	}
	if err := cache.expandHellGate("hg-corridor-err", &model.VolatileHellGate{
		Generator: "valid.txt",
		Corridors: []model.VolatileInstanceSpawn{{GeneratorID: 99}},
	}); err == nil {
		t.Fatal("expandHellGate accepted missing corridor generatorId")
	}
	if err := cache.expandHellGate("hg-quad-err", &model.VolatileHellGate{
		Generator: "valid.txt",
		Quadrants: []model.VolatileHellGateQuadrant{{Spawns: []model.VolatileInstanceSpawn{{GeneratorID: 99}}}},
	}); err == nil {
		t.Fatal("expandHellGate accepted missing quadrant spawn generatorId")
	}
	if err := cache.expandHellGate("hg-lich-err", &model.VolatileHellGate{
		Generator: "valid.txt",
		Quadrants: []model.VolatileHellGateQuadrant{{Lich: model.VolatileInstanceSpawn{GeneratorID: 99}}},
	}); err == nil {
		t.Fatal("expandHellGate accepted missing quadrant Lich generatorId")
	}

	// LoadVolatilesWithInstances missing file and instance validation edges
	if _, err := LoadVolatilesWithInstances(filepath.Join(dir, "missing_vol.json"), filepath.Join(dir, "missing_inst.json"), genDir, nil, nil); err == nil {
		t.Fatal("LoadVolatilesWithInstances accepted missing volatiles file")
	}

	volPath := filepath.Join(dir, "vol.json")
	if err := os.WriteFile(volPath, []byte(`{"default":{"action":"none"},"rules":{},"items":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	volItems := map[uint16]model.ItemDef{
		3173: {Index: 3173, StaticEffects: []model.StaticEffect{{Name: "EF_VOLATILE", Value: 190}}},
		3174: {Index: 3174, StaticEffects: []model.StaticEffect{{Name: "EF_VOLATILE", Value: 190}}},
		400:  {Index: 400},
	}
	for name, instJSON := range map[string]string{
		"partial coord":    `{"instances":{},"items":{"3173":{"action":"instance_ticket","instance":{"id":"w1","name":"W1","mode":"shared","durationSeconds":60,"x":100,"y":100,"spawnX":100,"spawnY":100,"areaRadius":10,"spawns":[{"npc":"Wolf","count":1,"x":100,"y":0}]}}}}`,
		"stage incomplete": `{"instances":{},"items":{"3173":{"action":"instance_ticket","instance":{"id":"w1","name":"W1","mode":"shared","stages":[{"name":"S1","x":0,"y":100,"spawnX":100,"spawnY":100,"areaRadius":10,"spawns":[{"npc":"Wolf","count":1}]}]}}}}`,
		"stage no spawns":  `{"instances":{},"items":{"3173":{"action":"instance_ticket","instance":{"id":"w1","name":"W1","mode":"shared","durationSeconds":60,"stages":[{"name":"S1","x":100,"y":100,"spawnX":100,"spawnY":100,"areaRadius":10}]}}}}`,
		"stage bad comp":   `{"instances":{},"items":{"3173":{"action":"instance_ticket","instance":{"id":"w1","name":"W1","mode":"shared","durationSeconds":60,"stages":[{"name":"S1","x":100,"y":100,"spawnX":100,"spawnY":100,"areaRadius":10,"spawns":[{"npc":"Wolf","count":1}],"completionSpawns":[{"npc":"","count":1}]}]}}}}`,
		"stage bad bonus":  `{"instances":{},"items":{"3173":{"action":"instance_ticket","instance":{"id":"w1","name":"W1","mode":"shared","durationSeconds":60,"stages":[{"name":"S1","x":100,"y":100,"spawnX":100,"spawnY":100,"areaRadius":10,"spawns":[{"npc":"Wolf","count":1}],"runeBonusSpawns":[{"npc":"","count":1}]}]}}}}`,
		"stage bad quiz":   `{"instances":{},"items":{"3173":{"action":"instance_ticket","instance":{"id":"w1","name":"W1","mode":"shared","durationSeconds":60,"stages":[{"name":"S1","x":100,"y":100,"spawnX":100,"spawnY":100,"areaRadius":10,"spawns":[{"npc":"Wolf","count":1}],"quiz":{"question":"","durationSeconds":0}}]}}}}`,
		"chain dup reward": `{"instances":{},"items":{"3173":{"action":"instance_ticket","instance":{"id":"w1","name":"W1","mode":"shared","durationSeconds":60,"x":100,"y":100,"spawnX":100,"spawnY":100,"areaRadius":10,"rewardItem":3174,"chainNextItem":3174,"spawns":[{"npc":"Wolf","count":1}]}}}}`,
		"water cross tier": `{"instances":{},"items":{
			"3173":{"action":"instance_ticket","instance":{"id":"water-n-1","name":"WN1","mode":"shared","durationSeconds":60,"x":100,"y":100,"spawnX":100,"spawnY":100,"areaRadius":10,"chainNextItem":3174,"spawns":[{"npc":"Wolf","count":1}]}},
			"3174":{"action":"instance_ticket","instance":{"id":"water-m-1","name":"WM1","mode":"shared","durationSeconds":60,"x":100,"y":100,"spawnX":100,"spawnY":100,"areaRadius":10,"spawns":[{"npc":"Wolf","count":1}]}}
		}}`,
	} {
		ip := filepath.Join(dir, strings.ReplaceAll(name, " ", "_")+".json")
		if err := os.WriteFile(ip, []byte(instJSON), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadVolatilesWithInstances(volPath, ip, genDir, volItems, nil); err == nil {
			t.Fatalf("LoadVolatilesWithInstances(%s) succeeded unexpectedly", name)
		}
	}
}
