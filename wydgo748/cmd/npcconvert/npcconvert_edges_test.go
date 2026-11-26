package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMainExitsNonZeroWhenFlagsAreMissing(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestNPCConvertMainFailureHelperProcess$")
	cmd.Env = append(os.Environ(), "WYD_NPCCONVERT_MAIN_FAILURE_HELPER=1")
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "provide -in and -out explicitly") {
		t.Fatalf("npcconvert main did not exit on missing flags: err=%v output=%s", err, output)
	}
}

func TestNPCConvertMainFailureHelperProcess(t *testing.T) {
	if os.Getenv("WYD_NPCCONVERT_MAIN_FAILURE_HELPER") != "1" {
		return
	}
	flag.CommandLine = flag.NewFlagSet("npcconvert", flag.ExitOnError)
	os.Args = []string{"npcconvert"}
	main()
}

func TestRunWithFlagModeSkipsUnreadableInputEntry(t *testing.T) {
	root := t.TempDir()
	inDir := filepath.Join(root, "in")
	outDir := filepath.Join(root, "out")
	if err := os.MkdirAll(inDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeMobRecord(t, filepath.Join(inDir, "valid.mob"), nil)
	release := createUnreadableInputEntry(t, inDir, "unreadable.mob")
	defer release()

	var stdout, stderr strings.Builder
	if err := runWithFlagMode([]string{"-in", inDir, "-out", outDir}, &stdout, &stderr, flag.ContinueOnError); err != nil {
		t.Fatalf("runWithFlagMode: %v; stderr=%s", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "converted=1") || !strings.Contains(stdout.String(), "skipped=1") {
		t.Fatalf("unexpected conversion summary: %s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "SKIP unreadable.mob:") {
		t.Fatalf("stderr did not report unreadable input skip: %s", stderr.String())
	}
}
