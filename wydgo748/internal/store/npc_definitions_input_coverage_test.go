package store

import (
	"strings"
	"testing"

	"wydgo/internal/model"
)

func TestSyncNPCDefinitionsRejectsInvalidInputBeforeDatabase(t *testing.T) {
	tests := []struct {
		name    string
		store   *PostgresStore
		channel uint8
		seeds   []NPCDefinitionSeed
		want    string
	}{
		{
			name:    "read-only store",
			store:   &PostgresStore{readOnly: true},
			channel: 1,
			seeds:   []NPCDefinitionSeed{{Definition: model.NPCDef{Name: "Shop"}}},
			want:    "read-only",
		},
		{
			name:    "zero channel",
			store:   &PostgresStore{},
			channel: 0,
			want:    "invalid NPC definition channel",
		},
		{
			name:    "blank name",
			store:   &PostgresStore{},
			channel: 1,
			seeds:   []NPCDefinitionSeed{{Definition: model.NPCDef{Name: "  "}}},
			want:    "invalid or duplicate NPC definition",
		},
		{
			name:    "name exceeds limit",
			store:   &PostgresStore{},
			channel: 1,
			seeds:   []NPCDefinitionSeed{{Definition: model.NPCDef{Name: strings.Repeat("x", 65)}}},
			want:    "invalid or duplicate NPC definition",
		},
		{
			name:    "duplicate after trimming",
			store:   &PostgresStore{},
			channel: 1,
			seeds: []NPCDefinitionSeed{
				{Definition: model.NPCDef{Name: "Shop"}},
				{Definition: model.NPCDef{Name: " Shop "}},
			},
			want: "invalid or duplicate NPC definition",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.store.SyncNPCDefinitions(t.Context(), tt.channel, tt.seeds)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("SyncNPCDefinitions() error = %v, want text containing %q", err, tt.want)
			}
		})
	}
}
