package data

import (
	"strings"
	"testing"

	"wydgo/internal/model"
)

func TestSavedInstanceConfigIDRejectsConflictingNamedLayouts(t *testing.T) {
	for _, owner := range []string{"named", "code", "item", "default"} {
		t.Run(owner, func(t *testing.T) {
			named := validCoverageInstance("shared-config")
			different := named
			different.DurationSeconds += 30
			ticket := model.VolatileRule{Action: "instance_ticket", Instance: &different}
			file := volatileDataFile{
				Default:   model.VolatileRule{Action: "none"},
				Instances: map[string]model.VolatileInstance{"base": named},
			}
			var items map[uint16]model.ItemDef
			switch owner {
			case "named":
				file.Instances["alias"] = different
			case "code":
				file.Rules = map[int]model.VolatileRule{5: ticket}
			case "item":
				file.Items = map[uint16]model.VolatileRule{100: ticket}
				items = map[uint16]model.ItemDef{
					100: {Index: 100, StaticEffects: []model.StaticEffect{{Name: "EF_VOLATILE", Value: 5}}},
				}
			case "default":
				file.Default = ticket
			}
			_, err := loadVolatileData(file, items, nil)
			if err == nil || !strings.Contains(err.Error(), "conflicting configurations") {
				t.Fatalf("loader did not reject two layouts with the same saved ConfigID: %v", err)
			}
		})
	}
}

func TestSavedInstanceConfigIDAcceptsEquivalentNamedAliases(t *testing.T) {
	base := validCoverageInstance("shared-config")
	base.EntryAreaSet = "shared-area"
	base.Mode = " Shared_Timed_Zone "
	base.SharedGroup = " SharedRoom "
	base.FinishPolicy = " FINISH_ON_TIMEOUT "
	area := model.VolatileInstanceEntryArea{MinX: 100, MinY: 101, MaxX: 104, MaxY: 105}
	inline := validCoverageInstance(base.ID)
	inline.EntryAreas = []model.VolatileInstanceEntryArea{area}
	inline.Mode = "shared_timed_zone"
	inline.SharedGroup = "SharedRoom"
	inline.FinishPolicy = "finish_on_timeout"
	file := volatileDataFile{
		Default: model.VolatileRule{Action: "instance_ticket", Instance: &inline},
		Rules: map[int]model.VolatileRule{
			2: {Action: "instance_ticket", InstanceRef: "base"},
		},
		Instances: map[string]model.VolatileInstance{
			"base": base, "inline": inline,
		},
		EntryAreaSets: map[string][]model.VolatileInstanceEntryArea{"shared-area": {area}},
	}
	catalog, err := loadVolatileData(file, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := catalog.Instances["base"]
	if len(got.EntryAreas) != 1 || got.EntryAreas[0] != area || got.Mode != inline.Mode ||
		got.SharedGroup != inline.SharedGroup || got.FinishPolicy != inline.FinishPolicy {
		t.Fatalf("named layout was not expanded and normalized: %+v", got)
	}
}

func TestSavedInstanceConfigValidatesNormalizedGroupKeys(t *testing.T) {
	for _, tc := range []struct {
		name, mode, shared, exclusive, wantError string
	}{
		{"shared group required", " Shared_Timed_Zone ", " ", "", "requires sharedGroup"},
		{"groups must differ", " STATE_MACHINE ", " Room ", "Room ", "must not reuse sharedGroup"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			instance := validCoverageInstance("room")
			instance.Mode, instance.SharedGroup, instance.ExclusiveGroup = tc.mode, tc.shared, tc.exclusive
			file := volatileDataFile{
				Default:   model.VolatileRule{Action: "none"},
				Instances: map[string]model.VolatileInstance{"room": instance},
			}
			_, err := loadVolatileData(file, nil, nil)
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("got %v, want %q", err, tc.wantError)
			}
		})
	}
}
