package webcatalog

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wydgo/internal/model"
)

func copyCatalogSources(t *testing.T, dir string) {
	t.Helper()
	for _, name := range sourceNames {
		contents, err := os.ReadFile(filepath.Join("..", "..", "data", name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, contents, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExportReportsMissingAndInvalidSources(t *testing.T) {
	t.Run("missing source", func(t *testing.T) {
		if _, err := Export(t.TempDir()); err == nil {
			t.Fatal("export accepted a missing source")
		}
	})

	for _, scenario := range []struct {
		name    string
		source  string
		content []byte
	}{
		{name: "catalog loader", source: sourceNames[3], content: []byte("not,a,valid,skill\n")},
		{name: "quest loader", source: sourceNames[4], content: []byte("{invalid json")},
		{name: "zone loader", source: sourceNames[5], content: []byte("{invalid json")},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			dir := t.TempDir()
			copyCatalogSources(t, dir)
			if err := os.WriteFile(filepath.Join(dir, scenario.source), scenario.content, 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Export(dir); err == nil {
				t.Fatal("export accepted invalid source content")
			}
		})
	}
}

func TestProjectCoversPublicItemsAndSkillBindings(t *testing.T) {
	book := model.ItemDef{Index: 5000, Name: "Skill_Book", Mesh: -1, Texture: 0, Price: 123,
		StaticEffects: []model.StaticEffect{{Name: "EF_SAMPLE", Value: 7}}}
	loaded := model.Catalog{
		Items: map[uint16]model.ItemDef{
			0:    {Index: 0, Name: "Hidden"},
			1:    {Index: 1, Name: "NULL"},
			2:    {Index: 2, Name: "   "},
			3:    {Index: 3, Name: "  Small_Potion  ", Price: 8},
			5000: book,
			6000: {Index: 6000, Name: "Ordinary_Item", Mesh: 1, Texture: 0},
		},
		Skills: map[int]model.SkillDef{
			0:   {Index: 0, Name: "Internal name", SkillPoint: 2, ManaSpent: 4, Delay: 6},
			96:  {Index: 96, Name: "Shared skill"},
			102: {Index: 102, Name: "Last shared skill"},
		},
	}
	loaded.Items[5096] = model.ItemDef{Index: 5096, Name: "Shared_Book", Mesh: -1, Texture: 96}
	loaded.Items[5102] = model.ItemDef{Index: 5102, Name: "Last_Book", Mesh: -1, Texture: 102}
	projected, err := Project(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(projected.Items) != 5 || projected.Items[0].ID != 3 || projected.Items[0].Name != "Small Potion" {
		t.Fatalf("unexpected item projection: %+v", projected.Items)
	}
	if projected.Items[1].BookSkillID == nil || *projected.Items[1].BookSkillID != 0 ||
		len(projected.Items[1].Effects) != 1 || projected.Items[1].Effects[0] != (Effect{Code: "EF_SAMPLE", Value: 7}) {
		t.Fatalf("book/effect binding missing: %+v", projected.Items[1])
	}
	if projected.Items[2].BookSkillID == nil || *projected.Items[2].BookSkillID != 96 {
		t.Fatalf("shared skill book not projected: %+v", projected.Items[2])
	}
	if len(projected.Skills) != 3 || projected.Skills[0].Class == nil || *projected.Skills[0].Class != 0 ||
		projected.Skills[1].Class != nil || projected.Skills[2].Class != nil {
		t.Fatalf("class/shared skill assignment invalid: %+v", projected.Skills)
	}
}

func TestProjectSkipsOnlyEmptySentinelDefinitions(t *testing.T) {
	loaded := model.Catalog{Items: map[uint16]model.ItemDef{}, Skills: map[int]model.SkillDef{
		0: {Index: 0, Name: "NULL"},
	}}
	if _, err := Project(loaded); err != nil {
		t.Fatalf("empty sentinel rejected: %v", err)
	}
	loaded.Skills[0] = model.SkillDef{Index: 0, Name: "NULL", Passive: 1}
	if _, err := Project(loaded); err == nil {
		t.Fatal("nonempty NULL skill definition accepted")
	}
}

func validQuestProjection() (model.QuestFile, model.QuestZoneFile) {
	return model.QuestFile{Version: model.QuestFileVersion, Quests: []model.QuestDef{{
			ID: 1, NPC: "Guide", Repeatable: true,
			Requires: model.QuestRequirements{MinLevel: 4, MaxLevel: 8, Gold: 11,
				Items: []model.QuestItem{{Index: 10, Amount: 2}}, Counters: map[string]uint32{"kefra_ticket": 2}},
			Consumes: []model.QuestItem{{Index: 10}},
			Rewards: model.QuestRewards{Gold: 12, Exp: 13, Items: []model.QuestItem{{Index: 10, Amount: 3}},
				Teleport: &model.QuestTeleport{X: 5, Y: 7}, Citizenship: true,
				Refine: &model.QuestRefine{Slot: 6, Sanc: 4}, Counters: map[string]uint32{"kefra_ticket": 1}},
			Recharge:        &model.QuestRecharge{Item: 10, Counter: "kefra_ticket", Amount: 5},
			ConsumeCounters: map[string]uint32{"kefra_ticket": 1},
			Messages:        model.QuestMessages{Offer: "Bring the token", Success: "Thank you"},
		}}}, model.QuestZoneFile{Version: model.QuestZoneFileVersion,
			Zones: []model.QuestZone{{Name: "reset", X1: 4, Y1: 6, X2: 6, Y2: 8}}}
}

func TestProjectQuestsProjectsEveryPublicRewardAndPrerequisiteField(t *testing.T) {
	file, zones := validQuestProjection()
	quests, err := ProjectQuests(file, zones, []Item{{ID: 10}})
	if err != nil {
		t.Fatal(err)
	}
	if len(quests) != 1 {
		t.Fatalf("projected quests=%d", len(quests))
	}
	quest := quests[0]
	if quest.Name != "Guide" || quest.Objective != "Bring the token" || !quest.Repeatable ||
		quest.MinLevel != 5 || quest.MaxLevel == nil || *quest.MaxLevel != 9 || quest.GoldCost != 11 {
		t.Fatalf("quest requirements missing: %+v", quest)
	}
	if len(quest.RequiredItems) != 1 || quest.RequiredItems[0] != (QuestItem{ID: 10, Quantity: 2}) ||
		len(quest.ConsumedItems) != 1 || quest.ConsumedItems[0].Quantity != 1 ||
		len(quest.RewardItems) != 1 || quest.RewardItems[0].Quantity != 3 {
		t.Fatalf("quest item lists missing: %+v", quest)
	}
	if len(quest.RequiredCounters) != 1 || len(quest.ConsumedCounters) != 1 || len(quest.RewardCounters) != 1 ||
		quest.RequiredCounters[0].Name != "Kefra entries" || quest.RewardGold != 12 || quest.BaseRewardExp != 13 || !quest.Citizenship {
		t.Fatalf("quest counters/rewards missing: %+v", quest)
	}
	if quest.Destination == nil || !quest.Destination.GlobalReset || quest.Refinement == nil || quest.Recharge == nil {
		t.Fatalf("special quest fields missing: %+v", quest)
	}
}

func TestProjectQuestsRejectsUnmappedPublicContracts(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		mutate func(*model.QuestFile, *model.QuestZoneFile)
		items  []Item
	}{
		{name: "invalid quest file", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) { f.Version++ }, items: []Item{{ID: 10}}},
		{name: "invalid zone file", mutate: func(_ *model.QuestFile, z *model.QuestZoneFile) { z.Version++ }, items: []Item{{ID: 10}}},
		{name: "unavailable required item", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) { f.Quests[0].Requires.Items[0].Index = 11 }, items: []Item{{ID: 10}}},
		{name: "unavailable consumed item", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) { f.Quests[0].Consumes[0].Index = 11 }, items: []Item{{ID: 10}}},
		{name: "unavailable reward item", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) { f.Quests[0].Rewards.Items[0].Index = 11 }, items: []Item{{ID: 10}}},
		{name: "unsupported required counter", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) { f.Quests[0].Requires.Counters["private"] = 1 }, items: []Item{{ID: 10}}},
		{name: "unsupported consumed counter", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) { f.Quests[0].ConsumeCounters["private"] = 1 }, items: []Item{{ID: 10}}},
		{name: "unsupported reward counter", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) { f.Quests[0].Rewards.Counters["private"] = 1 }, items: []Item{{ID: 10}}},
		{name: "non ascii public npc", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) { f.Quests[0].NPC = "Guía" }, items: []Item{{ID: 10}}},
		{name: "non ascii objective", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) { f.Quests[0].Messages.Offer = "Traga o token amanhã" }, items: []Item{{ID: 10}}},
		{name: "unavailable recharge item", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) { f.Quests[0].Recharge.Item = 11 }, items: []Item{{ID: 10}}},
		{name: "unsupported recharge counter", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) {
			f.Quests[0].Recharge.Counter = "private"
			f.Quests[0].ConsumeCounters["private"] = 1
		}, items: []Item{{ID: 10}}},
		{name: "prerequisite cycle", mutate: func(f *model.QuestFile, _ *model.QuestZoneFile) {
			second := f.Quests[0]
			second.ID = 2
			second.NPC = "Other guide"
			second.Requires.AfterQuest = 1
			f.Quests[0].Requires.AfterQuest = 2
			f.Quests = append(f.Quests, second)
		}, items: []Item{{ID: 10}}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			file, zones := validQuestProjection()
			scenario.mutate(&file, &zones)
			if _, err := ProjectQuests(file, zones, scenario.items); err == nil {
				t.Fatal("unsupported quest contract accepted")
			}
		})
	}
}

func TestWriteReturnsFilesystemFailures(t *testing.T) {
	dir := t.TempDir()
	copyCatalogSources(t, dir)
	parentFile := filepath.Join(t.TempDir(), "parent")
	if err := os.WriteFile(parentFile, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, filepath.Join(parentFile, "catalog.json")); err == nil {
		t.Fatal("write accepted a file as its output directory")
	}

	output := filepath.Join(t.TempDir(), "catalog.json")
	if err := os.Mkdir(output, 0700); err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, output); err == nil {
		t.Fatal("write accepted a directory as the output artifact")
	}
	if info, err := os.Stat(output); err != nil || !info.IsDir() {
		t.Fatal("failed write changed the existing output")
	}
	leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(output), ".web-catalog-*"))
	if err != nil || len(leftovers) != 0 {
		t.Fatalf("temporary files leaked: %v %v", leftovers, err)
	}
}

func TestExportJSONFixtureKeepsSourceFilesReadable(t *testing.T) {
	dir := t.TempDir()
	copyCatalogSources(t, dir)
	before, err := os.ReadFile(filepath.Join(dir, sourceNames[5]))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Export(dir); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(filepath.Join(dir, sourceNames[5]))
	if err != nil || string(before) != string(after) {
		t.Fatalf("export modified a source file: %v", err)
	}
	var parsed model.QuestZoneFile
	if err := json.Unmarshal(after, &parsed); err != nil {
		t.Fatal(err)
	}
}

func TestProjectRejectsBlankSkillBookPublicName(t *testing.T) {
	catalog := fixture()
	book := catalog.Items[5000]
	book.Name = "   "
	catalog.Items[5000] = book
	if _, err := Project(catalog); err == nil {
		t.Fatal("skill book with a blank public name accepted")
	}
}

func TestExportRejectsSourcesThatChangeDuringProjection(t *testing.T) {
	for _, failRead := range []bool{false, true} {
		name := "changed bytes"
		if failRead {
			name = "read failure"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			copyCatalogSources(t, dir)
			originalRead := readCatalogSource
			t.Cleanup(func() { readCatalogSource = originalRead })
			target := filepath.Join(dir, sourceNames[len(sourceNames)-1])
			reads := 0
			readCatalogSource = func(path string) ([]byte, error) {
				contents, err := os.ReadFile(path)
				if err != nil || path != target {
					return contents, err
				}
				reads++
				if reads == 2 {
					if failRead {
						return nil, errors.New("injected catalog read failure")
					}
					return append(contents, ' '), nil
				}
				return contents, nil
			}
			if _, err := Export(dir); err == nil {
				t.Fatal("export accepted a source that changed during projection")
			} else if failRead && !strings.Contains(err.Error(), "injected catalog read failure") {
				t.Fatalf("unexpected source read error: %v", err)
			} else if !failRead && !strings.Contains(err.Error(), "changed during export") {
				t.Fatalf("unexpected change detection error: %v", err)
			}
		})
	}
}

func TestExportReturnsProjectionFailures(t *testing.T) {
	for _, scenario := range []struct {
		name   string
		mutate func(*testing.T, string)
	}{
		{name: "invalid item display name", mutate: func(t *testing.T, dir string) {
			path := filepath.Join(dir, sourceNames[1])
			contents, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			changed := strings.Replace(string(contents), "Heaven's_Dust", "Dust_á", 1)
			if changed == string(contents) {
				t.Fatal("fixture item name not found")
			}
			if err := os.WriteFile(path, []byte(changed), 0600); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "unsupported quest counter", mutate: func(t *testing.T, dir string) {
			path := filepath.Join(dir, sourceNames[4])
			contents, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var file model.QuestFile
			if err := json.Unmarshal(contents, &file); err != nil {
				t.Fatal(err)
			}
			file.Quests[0].Requires.Counters = map[string]uint32{"private": 1}
			changed, err := json.Marshal(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, changed, 0600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			dir := t.TempDir()
			copyCatalogSources(t, dir)
			scenario.mutate(t, dir)
			if _, err := Export(dir); err == nil {
				t.Fatal("export accepted a contract outside the public projection")
			}
		})
	}
}

func TestExportReturnsCanonicalEncodingFailure(t *testing.T) {
	dir := t.TempDir()
	copyCatalogSources(t, dir)
	originalMarshal := marshalCatalogCanonical
	t.Cleanup(func() { marshalCatalogCanonical = originalMarshal })
	want := errors.New("injected canonical encoding failure")
	marshalCatalogCanonical = func(any) ([]byte, error) { return nil, want }
	if _, err := Export(dir); !errors.Is(err, want) {
		t.Fatalf("Export error=%v, want %v", err, want)
	}
}

type fakeCatalogTempFile struct {
	name     string
	writeErr error
	closeErr error
	closed   bool
}

func (f *fakeCatalogTempFile) Write(contents []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return len(contents), nil
}

func (f *fakeCatalogTempFile) Close() error {
	f.closed = true
	return f.closeErr
}

func (f *fakeCatalogTempFile) Name() string { return f.name }

func TestWriteReturnsTemporaryFileFailures(t *testing.T) {
	dir := t.TempDir()
	copyCatalogSources(t, dir)
	output := filepath.Join(t.TempDir(), "catalog.json")

	t.Run("create", func(t *testing.T) {
		originalCreate := createCatalogTempFile
		t.Cleanup(func() { createCatalogTempFile = originalCreate })
		want := errors.New("injected create failure")
		createCatalogTempFile = func(string, string) (catalogTempFile, error) { return nil, want }
		if err := Write(dir, output); !errors.Is(err, want) {
			t.Fatalf("Write error=%v, want %v", err, want)
		}
	})

	t.Run("write", func(t *testing.T) {
		originalCreate := createCatalogTempFile
		t.Cleanup(func() { createCatalogTempFile = originalCreate })
		want := errors.New("injected write failure")
		file := &fakeCatalogTempFile{name: filepath.Join(filepath.Dir(output), "temporary"), writeErr: want}
		createCatalogTempFile = func(string, string) (catalogTempFile, error) { return file, nil }
		if err := Write(dir, output); !errors.Is(err, want) || !file.closed {
			t.Fatalf("Write error=%v, closed=%v", err, file.closed)
		}
	})

	t.Run("close", func(t *testing.T) {
		originalCreate := createCatalogTempFile
		t.Cleanup(func() { createCatalogTempFile = originalCreate })
		want := errors.New("injected close failure")
		file := &fakeCatalogTempFile{name: filepath.Join(filepath.Dir(output), "temporary"), closeErr: want}
		createCatalogTempFile = func(string, string) (catalogTempFile, error) { return file, nil }
		if err := Write(dir, output); !errors.Is(err, want) || !file.closed {
			t.Fatalf("Write error=%v, closed=%v", err, file.closed)
		}
	})
}
