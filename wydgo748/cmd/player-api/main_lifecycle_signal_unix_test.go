//go:build !windows

package main

import (
	"os"
	"os/exec"
)

func preparePlayerAPIRunCommand(*exec.Cmd) {}

func interruptPlayerAPIRunProcess(cmd *exec.Cmd) error {
	return cmd.Process.Signal(os.Interrupt)
}
