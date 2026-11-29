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

func TestLoadtestMainRejectsInvalidStartupArguments(t *testing.T) {
	missingMap := filepath.Join(t.TempDir(), "missing-map.dat")
	for _, test := range []struct {
		name, want string
		args       []string
	}{
		{name: "bot count below minimum", args: []string{"-bots=0"}, want: "bots must be between 1 and 990"},
		{name: "bot count above maximum", args: []string{"-bots=991"}, want: "bots must be between 1 and 990"},
		{name: "zero ramp", args: []string{"-ramp=0s"}, want: "ramp and duration must be positive"},
		{name: "zero duration", args: []string{"-duration=0s"}, want: "ramp and duration must be positive"},
		{name: "source slot below sentinel", args: []string{"-source-slot=-2"}, want: "source-slot must be -1 or a nonnegative slot"},
		{name: "missing terrain", args: []string{"-heightmap=" + missingMap, "-attributemap=" + missingMap}, want: "load terrain maps for load test movement"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestLoadtestMainHelperProcess$")
			cmd.Env = append(os.Environ(), "WYD_LOADTEST_HELPER=1",
				"WYD_LOADTEST_ARGS="+strings.Join(test.args, "\x1f"))
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), test.want) {
				t.Fatalf("loadtest accepted %s: err=%v output=%s", test.name, err, output)
			}
		})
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

func TestLoadtestMainValidatesCredentialsAndDatabaseAfterTerrain(t *testing.T) {
	mapDir, err := filepath.Abs(filepath.Join("..", "..", "data", "world", "maps"))
	if err != nil {
		t.Fatal(err)
	}
	passwordEnv := "WYD_TEST_LOADTEST_PASSWORD_COVERAGE"
	databaseEnv := "WYD_TEST_LOADTEST_DATABASE_COVERAGE"
	for _, test := range []struct {
		name, password, database, want string
	}{
		{name: "missing password", want: "environment variable " + passwordEnv + " is empty"},
		{name: "invalid password", password: "abc", want: "must contain 4 to 10 visible ASCII characters"},
		{name: "missing database", password: "abcd", want: "environment variable " + databaseEnv + " is empty"},
		{name: "invalid database URL", password: "abcd", database: "invalid://database", want: "open load-test PostgreSQL database"},
	} {
		t.Run(test.name, func(t *testing.T) {
			args := []string{"-heightmap=" + filepath.Join(mapDir, "HeightMap.dat"),
				"-attributemap=" + filepath.Join(mapDir, "AttributeMap.dat"),
				"-bot-password-env=" + passwordEnv, "-database-url-env=" + databaseEnv}
			cmd := exec.Command(os.Args[0], "-test.run=^TestLoadtestMainHelperProcess$")
			cmd.Env = append(os.Environ(), "WYD_LOADTEST_HELPER=1",
				"WYD_LOADTEST_ARGS="+strings.Join(args, "\x1f"),
				passwordEnv+"="+test.password, databaseEnv+"="+test.database)
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), test.want) {
				t.Fatalf("loadtest did not reject %s as expected: err=%v output=%s", test.name, err, output)
			}
		})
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
