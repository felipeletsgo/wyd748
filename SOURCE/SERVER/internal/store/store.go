// Package store keeps accounts, characters, guilds and rooms in PostgreSQL.
package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"wydgo/internal/model"
)

func decodeAccountJSON(data []byte, account *model.Account) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(account); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return fmt.Errorf("conteudo JSON adicional")
		}
		return err
	}
	return nil
}

var ErrAccountExists = errors.New("store: conta ja existe")

// Store reads an account and writes the last state of a stopped process. The
// game writes everything else through its critical adapters.
type Store interface {
	LoadAccount(name string) (*model.Account, error)
	SaveAccount(acc *model.Account) error
}

// writeFileAtomic writes a temporary file beside the target and renames it, so
// the rename stays in one file system.
func writeFileAtomic(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return writeAtomicInExistingDir(dir, path, b, systemAtomicFileOps())
}

type atomicWriteFile interface {
	Name() string
	Chmod(os.FileMode) error
	Write([]byte) (int, error)
	Sync() error
	Close() error
}

type atomicFileOps struct {
	createTemp    func(string, string) (atomicWriteFile, error)
	remove        func(string) error
	rename        func(string, string) error
	syncDirectory func(string) error
}

func systemAtomicFileOps() atomicFileOps {
	return atomicFileOps{
		createTemp: func(dir, pattern string) (atomicWriteFile, error) {
			return os.CreateTemp(dir, pattern)
		},
		remove:        os.Remove,
		rename:        os.Rename,
		syncDirectory: syncDirectory,
	}
}

func writeAtomicInExistingDir(dir, path string, b []byte, ops atomicFileOps) error {
	tmp, err := ops.createTemp(dir, "."+filepath.Base(path)+".tmp-")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer ops.remove(tmpPath)
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := ops.rename(tmpPath, path); err != nil {
		return err
	}
	return ops.syncDirectory(dir)
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	err = dir.Sync()
	// Windows has no directory sync through this API. On Linux it makes the
	// rename durable.
	if runtime.GOOS == "windows" {
		return nil
	}
	return err
}
