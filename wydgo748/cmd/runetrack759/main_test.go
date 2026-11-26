package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"wydgo/internal/data"
	"wydgo/internal/model"
)

func TestRuneTrackExtractionWritesSevenRoomFiles(t *testing.T) {
	source, output := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(source, "npc"), 0700); err != nil {
		t.Fatal(err)
	}
	var input strings.Builder
	for label := 5662; label <= 5988; label++ {
		fmt.Fprintf(&input, "#[%d]\nLeader: LichCruntKing\nFollower: LichCruntKing\nMaxNumMob: 1\nStartX: 100\nStartY: 200\n", label)
	}
	if err := os.WriteFile(filepath.Join(source, "NPCGener.txt"), []byte(input.String()), 0600); err != nil {
		t.Fatal(err)
	}
	npc := make([]byte, 1024)
	binary.LittleEndian.PutUint32(npc[108:], 100)
	if err := os.WriteFile(filepath.Join(source, "npc", "LichCruntKing"), npc, 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(source, output); err != nil {
		t.Fatal(err)
	}
	for room, count := range []int{53, 60, 60, 28, 50, 49, 27} {
		groups, err := data.LoadNPCGener(filepath.Join(output, fmt.Sprintf("RuneTrack%d.txt", room)))
		if err != nil || len(groups) != count {
			t.Fatalf("room %d count=%d error=%v", room, len(groups), err)
		}
		for _, g := range groups {
			if model.RuneTrackGeneratorRoom(g.Label) != room || g.Leader != "RT_LichKing" {
				t.Fatal("extraction changed the room or template mapping")
			}
		}
	}
	if _, err := os.Stat(filepath.Join(output, "RuneTrack759.txt")); !os.IsNotExist(err) {
		t.Fatal("extractor produced the obsolete combined file")
	}
}

func TestRunRejectsMalformedGeneratorHeaders(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		fn    func(string, string) error
	}{
		{
			name:  "rune track duplicate",
			input: "#[5662]\nMinuteGenerate: 1\n#[5662]\nMinuteGenerate: 2\n",
			fn:    run,
		},
		{
			name:  "colosseum duplicate",
			input: "#[5]\nLeader: ForceCyclops\n#[5]\nLeader: ForceCyclops\n",
			fn:    runColosseum,
		},
		{
			name:  "rune track overflowing ID",
			input: "#[999999999999999999999999999999999999999999]\n",
			fn:    run,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := t.TempDir()
			if err := os.WriteFile(filepath.Join(source, "NPCGener.txt"), []byte(tc.input), 0600); err != nil {
				t.Fatal(err)
			}
			err := tc.fn(source, filepath.Join(source, "output"))
			if err == nil || !strings.Contains(err.Error(), "generator") {
				t.Fatalf("expected a malformed generator error, got %v", err)
			}
		})
	}
}

func TestDecode759IndependentOffsets(t *testing.T) {
	b := make([]byte, 1024)
	put := func(offset int, value uint32) { binary.LittleEndian.PutUint32(b[offset:], value) }
	put(32, 8500)
	put(92, 499)
	put(96, 5350)
	put(100, 5600)
	put(108, 32000)
	put(112, 1200)
	put(44, 99) // BaseScore must not replace Status.
	put(24, 1234)
	b[104], b[105], b[794], b[801] = 0xb0, 2, 9, 17
	binary.LittleEndian.PutUint16(b[124:], 123)
	binary.LittleEndian.PutUint16(b[140:], 12)
	binary.LittleEndian.PutUint16(b[268+8*5:], 5110)
	copy(b[268+8*5+2:], []byte{1, 2, 3, 4, 5, 6})
	d, err := decode("RT_LichKing", b)
	if err != nil {
		t.Fatal(err)
	}
	if d.Tipo != model.TipoMonstro || d.ExpReward != 8500 || d.Gold != 1234 ||
		d.Score.Level != 499 || d.Score.Defense != 5350 || d.Score.Attack != 5600 ||
		d.Score.MaxHP != 32000 || d.Score.CurHP != 32000 || d.Score.MaxMP != 1200 ||
		d.Score.Str != 123 || d.Direction != 0xb0 || d.Score.AttackRun != 2 ||
		d.Score.Critical != 9 || d.Score.MagicAttack != 17 || d.Equip.Rosto.Index != 12 {
		t.Fatalf("decoded wrong layout: %+v / %+v", d, d.Score)
	}
	if len(d.Carry) != 6 || d.Carry[0].Index != 0 || d.Carry[5].Index != 5110 ||
		d.Carry[5].Eff != [6]byte{1, 2, 3, 4, 5, 6} {
		t.Fatalf("carry holes or effects changed: %+v", d.Carry)
	}
	b[17] = 9
	d, err = decode("Freyja", b)
	if err != nil || d.Tipo != model.TipoNPC || len(d.Carry) != 0 || len(d.Vende) != 6 {
		t.Fatalf("merchant classification: %+v / %v", d, err)
	}
}

func TestDecode759RejectsLossyInputs(t *testing.T) {
	for _, offset := range []int{36, 784} {
		b := make([]byte, 1024)
		b[offset] = 1
		if _, err := decode("RT_Test", b); err == nil {
			t.Fatalf("accepted widened value at %d", offset)
		}
	}
	if _, err := decode("RT_Test", make([]byte, 960)); err == nil {
		t.Fatal("accepted obsolete layout")
	}
	invalidScore := make([]byte, 1024)
	binary.LittleEndian.PutUint32(invalidScore[92:], ^uint32(0))
	if _, err := decode("RT_Test", invalidScore); err == nil || !strings.Contains(err.Error(), "score.level") {
		t.Fatalf("expected score validation error, got %v", err)
	}
	invalidItem := make([]byte, 1024)
	binary.LittleEndian.PutUint32(invalidItem[108:], 1)
	binary.LittleEndian.PutUint16(invalidItem[140:], 0xffff)
	if _, err := decode("RT_Test", invalidItem); err == nil || !strings.Contains(err.Error(), "invalid item") {
		t.Fatalf("expected equipment index error, got %v", err)
	}
	invalidInventoryItem := make([]byte, 1024)
	binary.LittleEndian.PutUint16(invalidInventoryItem[268:], 0xffff)
	if _, err := decode("RT_Test", invalidInventoryItem); err == nil || !strings.Contains(err.Error(), "invalid item") {
		t.Fatalf("expected inventory index error, got %v", err)
	}
	seen := map[string]bool{}
	for _, alias := range aliases {
		if len(alias) > model.MaxNPCDisplayNameBytes || seen[alias] {
			t.Fatalf("invalid wire alias %q", alias)
		}
		seen[alias] = true
	}
}
