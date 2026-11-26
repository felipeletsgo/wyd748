package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuneTrackRunRejectsInvalidInputsAndOutputs(t *testing.T) {
	t.Run("missing generator input", func(t *testing.T) {
		if err := run(t.TempDir(), t.TempDir()); err == nil {
			t.Fatal("accepted missing NPCGener.txt")
		}
	})

	t.Run("wrong generator count", func(t *testing.T) {
		source := t.TempDir()
		if err := os.WriteFile(filepath.Join(source, "NPCGener.txt"), []byte("# outside event range\n"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := run(source, t.TempDir()); err == nil || !strings.Contains(err.Error(), "expected 327 generators") {
			t.Fatalf("expected generator count error, got %v", err)
		}
	})

	t.Run("unknown population alias", func(t *testing.T) {
		source := t.TempDir()
		writeRuneTrackInput(t, source, "Leader: UnknownMob\n")
		if err := run(source, t.TempDir()); err == nil || !strings.Contains(err.Error(), `missing alias for "UnknownMob"`) {
			t.Fatalf("expected missing alias error, got %v", err)
		}
	})

	t.Run("missing source NPC", func(t *testing.T) {
		source := t.TempDir()
		writeRuneTrackInput(t, source, "Leader: LichCruntKing\n")
		if err := run(source, t.TempDir()); err == nil || !strings.Contains(err.Error(), "LichCruntKing") {
			t.Fatalf("expected missing NPC error, got %v", err)
		}
	})

	t.Run("invalid source NPC score", func(t *testing.T) {
		source, output := t.TempDir(), t.TempDir()
		writeRuneTrackInput(t, source, "Leader: LichCruntKing\n")
		writeRunetrackNPC(t, source, func(b []byte) { binary.LittleEndian.PutUint32(b[92:], ^uint32(0)) })
		if err := run(source, output); err == nil || !strings.Contains(err.Error(), "score.level") {
			t.Fatalf("expected invalid score error, got %v", err)
		}
	})

	t.Run("wire alias exceeds name budget", func(t *testing.T) {
		source := t.TempDir()
		writeRuneTrackInput(t, source, "Leader: LichCruntKing\n")
		writeRunetrackNPC(t, source, nil)
		original := aliases["LichCruntKing"]
		aliases["LichCruntKing"] = "RuneTrackAliasTooLong"
		defer func() { aliases["LichCruntKing"] = original }()
		if err := run(source, t.TempDir()); err == nil || !strings.Contains(err.Error(), "wire name budget") {
			t.Fatalf("expected wire name budget error, got %v", err)
		}
	})

	t.Run("output path is a file", func(t *testing.T) {
		source, output := t.TempDir(), filepath.Join(t.TempDir(), "output")
		writeRunetrackZeroPopulationFixture(t, source)
		if err := os.WriteFile(output, []byte("occupied"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := run(source, output); err == nil {
			t.Fatal("accepted an output path occupied by a file")
		}
	})

	t.Run("definition write failure", func(t *testing.T) {
		source, output := t.TempDir(), t.TempDir()
		writeRuneTrackInput(t, source, "Leader: LichCruntKing\n")
		writeRunetrackNPC(t, source, nil)
		if err := os.Mkdir(filepath.Join(output, "RT_LichKing.json"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := run(source, output); err == nil {
			t.Fatal("accepted a definition output path occupied by a directory")
		}
	})

	t.Run("room write failure", func(t *testing.T) {
		source, output := t.TempDir(), t.TempDir()
		writeRunetrackZeroPopulationFixture(t, source)
		if err := os.Mkdir(filepath.Join(output, "RuneTrack0.txt"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := run(source, output); err == nil {
			t.Fatal("accepted a room output path occupied by a directory")
		}
	})

	t.Run("manifest write failure", func(t *testing.T) {
		source, output := t.TempDir(), t.TempDir()
		writeRunetrackZeroPopulationFixture(t, source)
		if err := os.Mkdir(filepath.Join(output, "sources.json"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := run(source, output); err == nil {
			t.Fatal("accepted a manifest output path occupied by a directory")
		}
	})

	t.Run("unknown follower alias in Rune Track", func(t *testing.T) {
		source := t.TempDir()
		writeRuneTrackInput(t, source, "Leader: 0\nFollower: UnknownFollower\n")
		if err := run(source, t.TempDir()); err == nil || !strings.Contains(err.Error(), `missing alias for "UnknownFollower"`) {
			t.Fatalf("expected missing follower alias error, got %v", err)
		}
	})

	t.Run("invalid score in Hell Gate source NPC", func(t *testing.T) {
		source, output := t.TempDir(), t.TempDir()
		writeHellGateFixture(t, source)
		bad := make([]byte, 1024)
		binary.LittleEndian.PutUint32(bad[92:], ^uint32(0))
		if err := os.WriteFile(filepath.Join(source, "npc", "Skeleton_"), bad, 0600); err != nil {
			t.Fatal(err)
		}
		if err := runHellGate(source, output); err == nil || !strings.Contains(err.Error(), "score.level") {
			t.Fatalf("expected Hell Gate score validation error, got %v", err)
		}
	})

	t.Run("unknown follower alias in Colosseum", func(t *testing.T) {
		source := t.TempDir()
		input := "#[5]\nLeader: ForceCyclops\nFollower: UnknownColosseumFollower\n"
		if err := os.WriteFile(filepath.Join(source, "NPCGener.txt"), []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if err := runColosseum(source, t.TempDir()); err == nil || !strings.Contains(err.Error(), `missing alias for "UnknownColosseumFollower"`) {
			t.Fatalf("expected Colosseum missing follower alias error, got %v", err)
		}
	})
}

func writeRuneTrackInput(t *testing.T, source, firstBlock string) {
	t.Helper()
	var input strings.Builder
	input.WriteString("#[5]\nLeader: OutsideRange\n")
	for label := 5662; label <= 5988; label++ {
		block := "Leader: 0\nFollower: 0\nUnknown: ignored\n"
		if label == 5662 {
			block = firstBlock
		}
		fmt.Fprintf(&input, "#[%d]\n%s", label, block)
	}
	input.WriteString("#[9000]\nLeader: AlsoOutsideRange\n")
	if err := os.WriteFile(filepath.Join(source, "NPCGener.txt"), []byte(input.String()), 0600); err != nil {
		t.Fatal(err)
	}
}

func writeRunetrackNPC(t *testing.T, source string, mutate func([]byte)) {
	t.Helper()
	npcDir := filepath.Join(source, "npc")
	if err := os.MkdirAll(npcDir, 0700); err != nil {
		t.Fatal(err)
	}
	definition := make([]byte, 1024)
	binary.LittleEndian.PutUint32(definition[108:], 100)
	binary.LittleEndian.PutUint32(definition[112:], 50)
	if mutate != nil {
		mutate(definition)
	}
	if err := os.WriteFile(filepath.Join(npcDir, "LichCruntKing"), definition, 0600); err != nil {
		t.Fatal(err)
	}
}
