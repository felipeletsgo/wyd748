package main

import (
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestPlayerAPIMainReportsFailureAndExits(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestPlayerAPIMainHelperProcess$")
	cmd.Env = append(os.Environ(), "WYD_PLAYER_API_MAIN_HELPER=1")
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "expected literal loopback") {
		t.Fatalf("player-api main did not report startup failure: err=%v output=%s", err, output)
	}
}

func TestPlayerAPIMainHelperProcess(t *testing.T) {
	if os.Getenv("WYD_PLAYER_API_MAIN_HELPER") != "1" {
		return
	}
	flag.CommandLine = flag.NewFlagSet("player-api", flag.ExitOnError)
	os.Args = []string{"player-api", "-addr", "0.0.0.0:8083"}
	main()
}
