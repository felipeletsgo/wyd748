package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildTemplateSourceAccountUsesSelectedClass(t *testing.T) {
	path := filepath.Join(t.TempDir(), "characters.json")
	content := `{"spawn":{"x":2100,"y":2100},"classes":[{"name":"TK","class":0,"score":{"version":2,"level":0,"maxHP":80,"maxMP":45,"curHP":80,"curMP":45},"equip":{}}]}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	acc, err := buildTemplateSourceAccount("loadseed", "BotLoad1", path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if acc.Name != "loadseed" || len(acc.Chars) != 1 || acc.Chars[0].Class != 0 ||
		acc.Chars[0].Score == nil || acc.Chars[0].Score.MaxHP != 80 {
		t.Fatalf("template source=%+v", acc)
	}
}

func TestBuildTemplateSourceAccountRejectsInvalidClass(t *testing.T) {
	if _, err := buildTemplateSourceAccount("loadseed", "BotLoad1", "unused.json", 4); err == nil {
		t.Fatal("invalid template class was accepted")
	}
}
