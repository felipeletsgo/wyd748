package data

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadNPCsRequiresPositiveMaxHPForCombatActors(t *testing.T) {
	for _, tc := range []struct {
		name, kind, role string
		combat           bool
	}{
		{"monster", "monstro", "", true},
		{"guard", "npc", "city_guard", true},
		{"noncombat NPC", "npc", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "npc.json")
			body := fmt.Sprintf(`{"name":"Fixture","tipo":%q,"combatRole":%q,"score":{"version":2,"maxHP":0}}`, tc.kind, tc.role)
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := LoadNPCs(path)
			if (err != nil) != tc.combat || err != nil && !strings.Contains(err.Error(), "positive maxHP") {
				t.Fatalf("load error=%v, combat=%t", err, tc.combat)
			}
		})
	}
}

func TestLoadNPCsRejectsFlatObsoleteScore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(path, []byte(`{
		"name":"FormatoAntigo",
		"tipo":"monstro",
		"level":10,
		"maxHP":100
	}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadNPCs(path); err == nil {
		t.Fatal("NPC com atributos planos obsoletos foi aceito")
	}
}

func TestLoadNPCsRejectsTrailingJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "double.json")
	body := `{"name":"A","tipo":"npc","score":{"version":2}}` +
		`{"name":"B","tipo":"npc","score":{"version":2}}`
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadNPCs(path); err == nil {
		t.Fatal("arquivo com dois objetos NPC foi aceito")
	}
}
