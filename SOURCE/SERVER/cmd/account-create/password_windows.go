//go:build windows

package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const enableEchoInput = 0x0004

var (
	kernel32                   = syscall.NewLazyDLL("kernel32.dll")
	getConsoleModeProc         = kernel32.NewProc("GetConsoleMode")
	setConsoleModeProc         = kernel32.NewProc("SetConsoleMode")
	readPasswordGetConsoleMode = func(handle uintptr, mode *uint32) (uintptr, error) {
		result, _, callErr := getConsoleModeProc.Call(handle, uintptr(unsafe.Pointer(mode)))
		return result, callErr
	}
	readPasswordSetConsoleMode = func(handle uintptr, mode uint32) (uintptr, error) {
		result, _, callErr := setConsoleModeProc.Call(handle, uintptr(mode))
		return result, callErr
	}
)

func readPassword(reader *bufio.Reader, prompt string) (string, error) {
	return readPasswordWithConsole(reader, prompt, uintptr(os.Stdin.Fd()),
		readPasswordGetConsoleMode, readPasswordSetConsoleMode)
}

type consoleGetMode func(uintptr, *uint32) (uintptr, error)
type consoleSetMode func(uintptr, uint32) (uintptr, error)

func readPasswordWithConsole(reader *bufio.Reader, prompt string, handle uintptr,
	getMode consoleGetMode, setMode consoleSetMode) (string, error) {
	fmt.Print(prompt)
	var mode uint32
	ok, _ := getMode(handle, &mode)
	if ok == 0 {
		line, err := reader.ReadString('\n')
		if err != nil && len(line) == 0 {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}

	if changed, callErr := setMode(handle, mode&^enableEchoInput); changed == 0 {
		return "", callErr
	}
	defer setMode(handle, mode)

	line, err := reader.ReadString('\n')
	fmt.Println()
	if err != nil && len(line) == 0 {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func readPasswords(reader *bufio.Reader) (string, string, error) {
	return readPair(func(prompt string) (string, error) { return readPassword(reader, prompt) })
}
