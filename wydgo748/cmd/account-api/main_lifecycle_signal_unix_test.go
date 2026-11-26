//go:build !windows

package main

import (
	"os"
	"os/exec"
)

func prepareAccountAPICommand(*exec.Cmd) {}

func interruptAccountAPIProcess(cmd *exec.Cmd) error {
	return cmd.Process.Signal(os.Interrupt)
}
