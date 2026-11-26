//go:build windows

package main

import (
	"errors"
	"os/exec"
	"syscall"
)

var playerAPIConsoleCtrlEvent = syscall.NewLazyDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent")

func preparePlayerAPIRunCommand(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

func interruptPlayerAPIRunProcess(cmd *exec.Cmd) error {
	const ctrlBreakEvent = 1
	result, _, err := playerAPIConsoleCtrlEvent.Call(ctrlBreakEvent, uintptr(cmd.Process.Pid))
	if result == 0 {
		if err != syscall.Errno(0) {
			return err
		}
		return errors.New("GenerateConsoleCtrlEvent failed")
	}
	return nil
}
