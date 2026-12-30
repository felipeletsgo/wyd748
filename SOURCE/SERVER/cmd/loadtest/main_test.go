package main

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"wydgo/internal/loadtest"
)

func TestValidateLoadtestReportRequiresFullAdmissionAndNoFailures(t *testing.T) {
	complete := loadtest.RunReport{Started: 600, Connected: 600, Entered: 600}
	if err := validateLoadtestReport(complete, 600); err != nil {
		t.Fatal(err)
	}
	for _, report := range []loadtest.RunReport{
		{Started: 599, Connected: 599, Entered: 599},
		{Started: 600, Connected: 600, Entered: 599},
		{Started: 600, Connected: 600, Entered: 600, Errors: 1, WriteErrors: 1},
		{Started: 600, Connected: 600, Entered: 600, UnexpectedDisconnects: 1},
	} {
		if err := validateLoadtestReport(report, 600); err == nil {
			t.Fatalf("incomplete report accepted: %+v", report)
		}
	}
}

// TestRunLoadtestValidationAndDatabaseErrors has the cases. This one proves
// that the program prints the failure and ends with an error.
func TestLoadtestMainReportsFailure(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestLoadtestMainHelperProcess$")
	cmd.Env = append(os.Environ(), "WYD_LOADTEST_HELPER=1", "WYD_LOADTEST_ARGS=-bots=0")
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "bots must be between 1 and 990") {
		t.Fatalf("loadtest accepted zero bots: err=%v output=%s", err, output)
	}
}

func TestLoadtestGroundMasksLoadRuntimeItemDefinitions(t *testing.T) {
	catalogDir, err := filepath.Abs(filepath.Join("..", "..", "data", "catalog"))
	if err != nil {
		t.Fatal(err)
	}
	masks, err := loadLoadtestGroundMasks(
		filepath.Join(catalogDir, "itemlist.csv"),
		filepath.Join(catalogDir, "Itemname.csv"),
		filepath.Join(catalogDir, "ItemEffect.h"),
		filepath.Join(catalogDir, "SkillData.csv"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(masks) == 0 {
		t.Fatal("ground collision masks were not loaded")
	}
	if mask := masks[761]; mask == 0 || mask >= 10 {
		t.Fatalf("InitItem gate 761 mask=%d, want 1..9", mask)
	}
}

func TestLoadtestMainHelperProcess(t *testing.T) {
	if os.Getenv("WYD_LOADTEST_HELPER") != "1" {
		return
	}
	flag.CommandLine = flag.NewFlagSet("loadtest", flag.ExitOnError)
	args := strings.Split(os.Getenv("WYD_LOADTEST_ARGS"), "\x1f")
	os.Args = append([]string{"loadtest"}, args...)
	main()
}
