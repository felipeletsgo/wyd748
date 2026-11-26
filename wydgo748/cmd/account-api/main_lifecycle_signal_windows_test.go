//go:build windows

package main

import (
	"errors"
	"os/exec"
	"syscall"
)

var generateAccountAPIConsoleCtrlEvent = syscall.NewLazyDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent")

func prepareAccountAPICommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

func interruptAccountAPIProcess(cmd *exec.Cmd) error {
	const ctrlBreakEvent = 1
	result, _, err := generateAccountAPIConsoleCtrlEvent.Call(ctrlBreakEvent, uintptr(cmd.Process.Pid))
	if result == 0 {
		if err != syscall.Errno(0) {
			return err
		}
		return errors.New("GenerateConsoleCtrlEvent failed")
	}
	return nil
}
