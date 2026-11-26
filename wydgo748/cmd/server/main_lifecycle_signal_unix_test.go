//go:build !windows

package main

import (
	"os"
	"os/exec"
)

func prepareServerMainCommand(*exec.Cmd) {}

func interruptServerMainProcess(cmd *exec.Cmd) error {
	return cmd.Process.Signal(os.Interrupt)
}
