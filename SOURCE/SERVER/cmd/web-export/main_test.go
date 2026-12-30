package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
	for want, args := range [][]string{
		{"-data-dir", repoData, "-output", output},
		{"-data-dir", filepath.Join(filepath.Dir(output), "missing"), "-output", output},
		{"-data-dir", repoData},
	} {
		os.Args = append([]string{"web-export"}, args...)
		var gotCode = -1
		exitProcess = func(code int) { gotCode = code }
		main()
		if gotCode != want {
			t.Fatalf("main %v exit code=%d, want %d", args, gotCode, want)
		}
	}
}
