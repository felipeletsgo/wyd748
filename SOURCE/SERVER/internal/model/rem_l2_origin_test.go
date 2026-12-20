package model

import "testing"

func TestRemL2Origins(t *testing.T) {
	if ((*Account)(nil)).NormalizeArchOrigins() {
		t.Fatalf("nil account reported changed")
	}
	acc := &Account{
		Chars: []Char{
			{Name: "OrigMortal", UID: "m-1", Evolution: "Mortal", Score: &Score{Level: 355}},
			{Name: "LinkedArch", UID: "a-1", Evolution: "Arch", ArchMortalUID: "m-1", ArchMortalLevel: 200, Score: &Score{Level: 120}},
			{Name: "DetachedArch", UID: "a-2", Evolution: "arch", ArchMortalUID: "m-gone", ArchMortalLevel: 280, Score: &Score{Level: 90}},
			{Name: "MortalStray", UID: "m-2", Evolution: "", ArchMortalUID: "m-1", ArchMortalLevel: 150, Score: &Score{Level: 80}},
		},
		CelestialCapsules: []CelestialCapsule{
			{Character: Char{Name: "SealedArch", UID: "a-cap", Evolution: "arch", ArchMortalUID: "m-1", ArchMortalLevel: 310, Score: &Score{Level: 200}}},
		},
	}
	if !acc.NormalizeArchOrigins() {
		t.Fatalf("expected first NormalizeArchOrigins call to report changes")
	}
	if acc.Chars[1].ArchMortalUID != "m-1" || acc.Chars[1].ArchMortalLevel != 355 {
		t.Fatalf("linked arch got uid=%q level=%d, want m-1 and 355", acc.Chars[1].ArchMortalUID, acc.Chars[1].ArchMortalLevel)
	}
	if acc.Chars[0].Score.Level != 355 || acc.Chars[1].Score.Level != 120 {
		t.Fatalf("scores mutated: mortal=%d arch=%d", acc.Chars[0].Score.Level, acc.Chars[1].Score.Level)
	}
	if acc.Chars[2].ArchMortalUID != "" || acc.Chars[2].ArchMortalLevel != 280 {
		t.Fatalf("detached arch got uid=%q level=%d, want empty and 280", acc.Chars[2].ArchMortalUID, acc.Chars[2].ArchMortalLevel)
	}
	if acc.Chars[3].ArchMortalUID != "" || acc.Chars[3].ArchMortalLevel != 150 {
		t.Fatalf("non-arch got uid=%q level=%d, want empty and 150", acc.Chars[3].ArchMortalUID, acc.Chars[3].ArchMortalLevel)
	}
	if acc.CelestialCapsules[0].Character.ArchMortalUID != "" || acc.CelestialCapsules[0].Character.ArchMortalLevel != 310 {
		t.Fatalf("capsule got uid=%q level=%d, want empty and 310", acc.CelestialCapsules[0].Character.ArchMortalUID, acc.CelestialCapsules[0].Character.ArchMortalLevel)
	}
	if acc.NormalizeArchOrigins() {
		t.Fatalf("expected second NormalizeArchOrigins call to be idempotent")
	}
}
