package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebExportMainValidatesArgumentsAndWritesCatalog(t *testing.T) {
	repoData, err := filepath.Abs(filepath.Join("..", "..", "data"))
	if err != nil {
		t.Fatal(err)
	}
	outputDir := t.TempDir()
	missingData := filepath.Join(outputDir, "missing-data")
	missingOutput := filepath.Join(outputDir, "missing", "catalog.json")
	positionalOutput := filepath.Join(outputDir, "positional.json")
	failedOutput := filepath.Join(outputDir, "failed.json")
	successOutput := filepath.Join(outputDir, "catalog.json")

	for _, test := range []struct {
		name, want string
		args       []string
		exitCode   int
	}{
		{name: "output path required", args: []string{"-data-dir", repoData}, want: "requires -output", exitCode: 2},
		{name: "positional arguments rejected", args: []string{"-output", positionalOutput, "extra"}, want: "requires -output", exitCode: 2},
		{name: "catalog errors are reported", args: []string{"-data-dir", missingData, "-output", failedOutput}, want: "Catalog export failed:", exitCode: 1},
		{name: "catalog is written", args: []string{"-data-dir", repoData, "-output", successOutput}, want: "Public catalog exported:", exitCode: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestWebExportMainHelperProcess$")
			cmd.Env = append(os.Environ(), "WYD_WEB_EXPORT_HELPER=1",
				"WYD_WEB_EXPORT_ARGS="+strings.Join(test.args, "\x1f"))
			output, runErr := cmd.CombinedOutput()
			if test.exitCode == 0 {
				if runErr != nil || !strings.Contains(string(output), test.want) {
					t.Fatalf("catalog export failed: err=%v output=%s", runErr, output)
				}
				if info, err := os.Stat(successOutput); err != nil || info.Size() == 0 {
					t.Fatalf("catalog artifact missing or empty: info=%v err=%v", info, err)
				}
				return
			}
			exitErr, ok := runErr.(*exec.ExitError)
			if !ok || exitErr.ExitCode() != test.exitCode || !strings.Contains(string(output), test.want) {
				t.Fatalf("web-export exit=%v output=%s, want code %d with %q", runErr, output, test.exitCode, test.want)
			}
		})
	}
	if _, err := os.Stat(missingOutput); !os.IsNotExist(err) {
		t.Fatalf("argument rejection created an output file: %v", err)
	}
}

func TestWebExportRunCoversArgumentAndCatalogResults(t *testing.T) {
	repoData, err := filepath.Abs(filepath.Join("..", "..", "data"))
	if err != nil {
		t.Fatal(err)
	}
	outputDir := t.TempDir()
	successOutput := filepath.Join(outputDir, "catalog.json")
	for _, tc := range []struct {
		name     string
		args     []string
		code     int
		wantText string
	}{
		{"output required", []string{"-data-dir", repoData}, 2, "requires -output"},
		{"positional rejected", []string{"-output", filepath.Join(outputDir, "positional.json"), "extra"}, 2, "requires -output"},
		{"invalid flag", []string{"-unknown"}, 2, "unknown"},
		{"catalog error", []string{"-data-dir", filepath.Join(outputDir, "missing"), "-output", filepath.Join(outputDir, "failed.json")}, 1, "Catalog export failed:"},
		{"success", []string{"-data-dir", repoData, "-output", successOutput}, 0, "Public catalog exported:"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != tc.code {
				t.Fatalf("exit code=%d, want %d; stdout=%q stderr=%q", code, tc.code, stdout.String(), stderr.String())
			}
			combined := stdout.String() + stderr.String()
			if !strings.Contains(combined, tc.wantText) {
				t.Fatalf("output %q does not contain %q", combined, tc.wantText)
			}
		})
	}
	if info, err := os.Stat(successOutput); err != nil || info.Size() == 0 {
		t.Fatalf("catalog artifact missing or empty: info=%v err=%v", info, err)
	}
}

func TestWebExportMainPassesExitCode(t *testing.T) {
	repoData, err := filepath.Abs(filepath.Join("..", "..", "data"))
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "catalog.json")
	previousArgs, previousExit := os.Args, exitProcess
	t.Cleanup(func() {
		os.Args = previousArgs
		exitProcess = previousExit
	})
	os.Args = []string{"web-export", "-data-dir", repoData, "-output", output}
	var gotCode = -1
	exitProcess = func(code int) { gotCode = code }
	main()
	if gotCode != 0 {
		t.Fatalf("main exit code=%d, want 0", gotCode)
	}
}

func TestWebExportMainHelperProcess(t *testing.T) {
	if os.Getenv("WYD_WEB_EXPORT_HELPER") != "1" {
		return
	}
	args := strings.Split(os.Getenv("WYD_WEB_EXPORT_ARGS"), "\x1f")
	os.Args = append([]string{"web-export"}, args...)
	main()
}
