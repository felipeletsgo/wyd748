//go:build windows

package main

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"syscall"
	"testing"
)

func TestReadPasswordUsesCurrentWindowsConsoleContract(t *testing.T) {
	got, err := readPassword(bufio.NewReader(bytes.NewBufferString("secret\r\n")), "")
	if err != nil || got != "secret" {
		t.Fatalf("password=%q err=%v", got, err)
	}
}

func TestReadPasswordRunsWindowsConsoleModeAdapters(t *testing.T) {
	const originalMode = uint32(enableEchoInput | 0x20)
	getMode, setMode := readPasswordGetConsoleMode, readPasswordSetConsoleMode
	t.Cleanup(func() {
		readPasswordGetConsoleMode, readPasswordSetConsoleMode = getMode, setMode
	})
	var setModes []uint32
	readPasswordGetConsoleMode = func(_ uintptr, mode *uint32) (uintptr, error) {
		*mode = originalMode
		return 1, nil
	}
	readPasswordSetConsoleMode = func(_ uintptr, mode uint32) (uintptr, error) {
		setModes = append(setModes, mode)
		return 1, nil
	}

	got, err := readPassword(bufio.NewReader(bytes.NewBufferString("secret\n")), "")
	if err != nil || got != "secret" {
		t.Fatalf("password=%q err=%v", got, err)
	}
	wantModes := []uint32{originalMode &^ enableEchoInput, originalMode}
	if len(setModes) != len(wantModes) || setModes[0] != wantModes[0] || setModes[1] != wantModes[1] {
		t.Fatalf("console mode calls=%#v, want %#v", setModes, wantModes)
	}
}

func TestReadPasswordSetModeAdapterRejectsInvalidHandle(t *testing.T) {
	result, _ := readPasswordSetConsoleMode(0, 0)
	if result != 0 {
		t.Fatalf("SetConsoleMode accepted an invalid handle: result=%d", result)
	}
}

func TestReadPasswordWithConsoleFallsBackWhenInputIsNotConsole(t *testing.T) {
	reader := bufio.NewReader(bytes.NewBufferString("secret\r\n"))
	setCalls := 0
	got, err := readPasswordWithConsole(reader, "Password: ", 42,
		func(handle uintptr, _ *uint32) (uintptr, error) {
			if handle != 42 {
				t.Fatalf("console handle=%d, want 42", handle)
			}
			return 0, nil
		},
		func(uintptr, uint32) (uintptr, error) {
			setCalls++
			return 1, nil
		})
	if err != nil || got != "secret" || setCalls != 0 {
		t.Fatalf("password=%q err=%v console mode calls=%d", got, err, setCalls)
	}
}

func TestReadPasswordWithConsoleDisablesAndRestoresEcho(t *testing.T) {
	const originalMode = uint32(0x20 | enableEchoInput)
	var setModes []uint32
	got, err := readPasswordWithConsole(bufio.NewReader(bytes.NewBufferString("secret\n")), "Password: ", 42,
		func(_ uintptr, mode *uint32) (uintptr, error) {
			*mode = originalMode
			return 1, nil
		},
		func(_ uintptr, mode uint32) (uintptr, error) {
			setModes = append(setModes, mode)
			return 1, nil
		})
	if err != nil || got != "secret" {
		t.Fatalf("password=%q err=%v", got, err)
	}
	wantModes := []uint32{originalMode &^ enableEchoInput, originalMode}
	if len(setModes) != len(wantModes) || setModes[0] != wantModes[0] || setModes[1] != wantModes[1] {
		t.Fatalf("console mode calls=%#v, want %#v", setModes, wantModes)
	}
}

func TestReadPasswordWithConsoleRestoresEchoAfterReadFailure(t *testing.T) {
	var setModes []uint32
	_, err := readPasswordWithConsole(bufio.NewReader(bytes.NewReader(nil)), "Password: ", 42,
		func(_ uintptr, mode *uint32) (uintptr, error) {
			*mode = enableEchoInput | 0x20
			return 1, nil
		},
		func(_ uintptr, mode uint32) (uintptr, error) {
			setModes = append(setModes, mode)
			return 1, nil
		})
	if !errors.Is(err, io.EOF) {
		t.Fatalf("read error=%v, want EOF", err)
	}
	if len(setModes) != 2 || setModes[0]&enableEchoInput != 0 || setModes[1]&enableEchoInput == 0 {
		t.Fatalf("console echo was not restored after read failure: modes=%#v", setModes)
	}
}

func TestReadPasswordWithConsoleReturnsModeChangeFailure(t *testing.T) {
	failure := syscall.Errno(5)
	setCalls := 0
	got, err := readPasswordWithConsole(bufio.NewReader(bytes.NewBufferString("secret\n")), "Password: ", 42,
		func(_ uintptr, mode *uint32) (uintptr, error) {
			*mode = enableEchoInput | 0x20
			return 1, nil
		},
		func(_ uintptr, mode uint32) (uintptr, error) {
			setCalls++
			if mode&enableEchoInput != 0 {
				t.Fatalf("attempted to restore echo before it was disabled: mode=%#x", mode)
			}
			return 0, failure
		})
	if got != "" || !errors.Is(err, failure) || setCalls != 1 {
		t.Fatalf("password=%q err=%v mode calls=%d", got, err, setCalls)
	}
}
