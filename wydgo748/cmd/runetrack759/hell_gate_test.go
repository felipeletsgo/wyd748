package main

import (
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

var hellGateFixturePairs = [][2]string{
	{"Skeleton_", "HG_CorrSkel"}, {"SkeletonArcher", "HG_SkelArch"},
	{"SkeletonMage", "HG_SkelMage"}, {"Guer_Caveira", "Guer_Caveira"},
	{"SpearSkeleton", "HG_SkelSpear"}, {"EsqGuerreiro", "HG_SkelGuard"},
}

func writeHellGateFixture(t *testing.T, source string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(source, "npc"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, pair := range hellGateFixturePairs {
		definition := make([]byte, 1024)
		binary.LittleEndian.PutUint32(definition[108:], 100)
		binary.LittleEndian.PutUint32(definition[112:], 50)
		if err := os.WriteFile(filepath.Join(source, "npc", pair[0]), definition, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunHellGateExtractsSixEventInfantry(t *testing.T) {
	source, output := t.TempDir(), t.TempDir()
	writeHellGateFixture(t, source)
	if err := runHellGate(source, output); err != nil {
		t.Fatal(err)
	}
	for _, pair := range hellGateFixturePairs {
		var npc struct {
			Name string `json:"name"`
		}
		body, err := os.ReadFile(filepath.Join(output, pair[1]+".json"))
		if err != nil || json.Unmarshal(body, &npc) != nil || npc.Name != pair[1] {
			t.Fatalf("extracted definition %q=%q err=%v", pair[1], body, err)
		}
	}
	var manifest map[string]string
	body, err := os.ReadFile(filepath.Join(output, "sources.json"))
	if err != nil || json.Unmarshal(body, &manifest) != nil || len(manifest) != len(hellGateFixturePairs) {
		t.Fatalf("manifest=%s err=%v", body, err)
	}
}

func TestRunHellGateMainSelectsExtractorInSubprocess(t *testing.T) {
	source, outputDir := t.TempDir(), t.TempDir()
	writeHellGateFixture(t, source)
	cmd := exec.Command(os.Args[0], "-test.run=^TestRunHellGateMainHelperProcess$")
	cmd.Env = append(os.Environ(), "WYD_RUNETRACK_MAIN_HELPER=hell-gate",
		"WYD_RUNETRACK_MAIN_SOURCE="+source, "WYD_RUNETRACK_MAIN_OUTPUT="+outputDir)
	combined, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Hell Gate command failed: %v: %s", err, combined)
	}
	var manifest map[string]string
	body, err := os.ReadFile(filepath.Join(outputDir, "sources.json"))
	if err != nil || json.Unmarshal(body, &manifest) != nil || len(manifest) != len(hellGateFixturePairs) {
		t.Fatalf("command did not stage six sources: manifest=%s err=%v output=%s", body, err, combined)
	}
}

func TestRunetrackMainRequiresSourceAndOutput(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestRunHellGateMainHelperProcess$")
	cmd.Env = append(os.Environ(), "WYD_RUNETRACK_MAIN_HELPER=missing")
	combined, err := cmd.CombinedOutput()
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 2 || !strings.Contains(string(combined), "Both -source and -output are required") {
		t.Fatalf("missing source/output exit=%v output=%s", err, combined)
	}
}

func TestRunetrackMainSelectsDefaultAndColosseumExtractors(t *testing.T) {
	t.Run("default Rune Track", func(t *testing.T) {
		source, output := t.TempDir(), t.TempDir()
		writeRunetrackZeroPopulationFixture(t, source)
		invokeRunetrackMain(t, source, output)
		if _, err := os.Stat(filepath.Join(output, "RuneTrack0.txt")); err != nil {
			t.Fatalf("default extractor did not stage Rune Track files: %v", err)
		}
	})

	t.Run("Hell Gate", func(t *testing.T) {
		source, output := t.TempDir(), t.TempDir()
		writeHellGateFixture(t, source)
		invokeRunetrackMain(t, source, output, "-hell-gate")
		if _, err := os.Stat(filepath.Join(output, "HG_CorrSkel.json")); err != nil {
			t.Fatalf("Hell Gate extractor did not stage its definitions: %v", err)
		}
	})

	t.Run("Colosseum", func(t *testing.T) {
		source, output := t.TempDir(), t.TempDir()
		writeColosseumSource(t, source, []string{"ForceCyclops"})
		invokeRunetrackMain(t, source, output, "-colosseum")
		if _, err := os.Stat(filepath.Join(output, "ColiseuN.txt")); err != nil {
			t.Fatalf("Colosseum extractor did not stage its generator: %v", err)
		}
	})
}

func invokeRunetrackMain(t *testing.T, source, output string, selector ...string) {
	t.Helper()
	previousArgs, previousFlags := os.Args, flag.CommandLine
	defer func() {
		os.Args, flag.CommandLine = previousArgs, previousFlags
	}()
	os.Args = []string{"runetrack759", "-source", source, "-output", output}
	os.Args = append(os.Args, selector...)
	flag.CommandLine = flag.NewFlagSet("runetrack759", flag.ExitOnError)
	main()
}

func TestRunetrackMainReportsSelectedExtractorFailure(t *testing.T) {
	source, output := t.TempDir(), t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestRunHellGateMainHelperProcess$")
	cmd.Env = append(os.Environ(), "WYD_RUNETRACK_MAIN_HELPER=hell-gate-failure",
		"WYD_RUNETRACK_MAIN_SOURCE="+source, "WYD_RUNETRACK_MAIN_OUTPUT="+output)
	combined, err := cmd.CombinedOutput()
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 1 || !strings.Contains(string(combined), "Skeleton_") {
		t.Fatalf("failed extractor exit=%v output=%s", err, combined)
	}
}

func TestRunHellGateMainHelperProcess(t *testing.T) {
	switch os.Getenv("WYD_RUNETRACK_MAIN_HELPER") {
	case "hell-gate":
		os.Args = []string{"runetrack759", "-source", os.Getenv("WYD_RUNETRACK_MAIN_SOURCE"),
			"-output", os.Getenv("WYD_RUNETRACK_MAIN_OUTPUT"), "-hell-gate"}
	case "colosseum":
		os.Args = []string{"runetrack759", "-source", os.Getenv("WYD_RUNETRACK_MAIN_SOURCE"),
			"-output", os.Getenv("WYD_RUNETRACK_MAIN_OUTPUT"), "-colosseum"}
	case "run":
		os.Args = []string{"runetrack759", "-source", os.Getenv("WYD_RUNETRACK_MAIN_SOURCE"),
			"-output", os.Getenv("WYD_RUNETRACK_MAIN_OUTPUT")}
	case "hell-gate-failure":
		os.Args = []string{"runetrack759", "-source", os.Getenv("WYD_RUNETRACK_MAIN_SOURCE"),
			"-output", os.Getenv("WYD_RUNETRACK_MAIN_OUTPUT"), "-hell-gate"}
	case "missing":
		os.Args = []string{"runetrack759"}
	default:
		return
	}
	flag.CommandLine = flag.NewFlagSet("runetrack759", flag.ExitOnError)
	main()
}

func writeRunetrackZeroPopulationFixture(t *testing.T, source string) {
	t.Helper()
	var input strings.Builder
	for label := 5662; label <= 5988; label++ {
		fmt.Fprintf(&input, "#[%d]\nLeader: 0\nFollower: 0\nUnknown: ignored\n", label)
	}
	if err := os.WriteFile(filepath.Join(source, "NPCGener.txt"), []byte(input.String()), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestRunHellGateRejectsMissingOrObsoleteSource(t *testing.T) {
	if err := runHellGate(t.TempDir(), t.TempDir()); err == nil {
		t.Fatal("missing infantry input was accepted")
	}
	source, output := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(source, "npc"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "npc", "Skeleton_"), []byte("old layout"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runHellGate(source, output); err == nil {
		t.Fatal("obsolete source layout was accepted")
	}
}

func TestRunHellGateReportsOutputFailures(t *testing.T) {
	t.Run("output path is a file", func(t *testing.T) {
		source, output := t.TempDir(), filepath.Join(t.TempDir(), "output")
		writeHellGateFixture(t, source)
		if err := os.WriteFile(output, []byte("occupied"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := runHellGate(source, output); err == nil {
			t.Fatal("accepted an output path occupied by a file")
		}
	})

	t.Run("definition write failure", func(t *testing.T) {
		source, output := t.TempDir(), t.TempDir()
		writeHellGateFixture(t, source)
		if err := os.Mkdir(filepath.Join(output, "HG_CorrSkel.json"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := runHellGate(source, output); err == nil {
			t.Fatal("accepted a definition output path occupied by a directory")
		}
	})

	t.Run("manifest write failure", func(t *testing.T) {
		source, output := t.TempDir(), t.TempDir()
		writeHellGateFixture(t, source)
		if err := os.Mkdir(filepath.Join(output, "sources.json"), 0700); err != nil {
			t.Fatal(err)
		}
		if err := runHellGate(source, output); err == nil {
			t.Fatal("accepted a manifest output path occupied by a directory")
		}
	})
}
