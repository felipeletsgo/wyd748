package networkpolicy

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"wydgo/internal/model"
)

type atomicPolicyFileFixture struct {
	name       string
	chmodErr   error
	writeErr   error
	syncErr    error
	closeErr   error
	closeCalls int
}

func (f *atomicPolicyFileFixture) Name() string { return f.name }
func (f *atomicPolicyFileFixture) Chmod(mode os.FileMode) error {
	if mode != 0o644 {
		return errors.New("temporary policy mode differs from 0644")
	}
	return f.chmodErr
}
func (f *atomicPolicyFileFixture) Write(contents []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return len(contents), nil
}
func (f *atomicPolicyFileFixture) Sync() error { return f.syncErr }
func (f *atomicPolicyFileFixture) Close() error {
	f.closeCalls++
	return f.closeErr
}

type atomicPolicyFileOpsFixture struct {
	file       *atomicPolicyFileFixture
	createErr  error
	renameErr  error
	removed    string
	renameFrom string
	renameTo   string
}

func (f *atomicPolicyFileOpsFixture) CreateTemp(dir, pattern string) (atomicPolicyFile, error) {
	if pattern != ".network-admission-*.tmp" || filepath.Dir(f.file.name) != dir {
		return nil, errors.New("unexpected temporary policy path")
	}
	if f.createErr != nil {
		return nil, f.createErr
	}
	return f.file, nil
}
func (f *atomicPolicyFileOpsFixture) Remove(path string) error {
	f.removed = path
	return nil
}
func (f *atomicPolicyFileOpsFixture) Rename(oldPath, newPath string) error {
	f.renameFrom, f.renameTo = oldPath, newPath
	return f.renameErr
}

func TestWriteAtomicReturnsEveryInjectedFileFailureAndCleansTemporaryFile(t *testing.T) {
	policy := model.NetworkAdmissionFile{Version: model.NetworkAdmissionVersion, Rules: []model.NetworkAdmissionRule{}}
	for _, test := range []struct {
		name       string
		stage      string
		wantClose  int
		wantRename bool
	}{
		{name: "create", stage: "create"},
		{name: "chmod", stage: "chmod", wantClose: 1},
		{name: "write", stage: "write", wantClose: 1},
		{name: "sync", stage: "sync", wantClose: 1},
		{name: "close", stage: "close", wantClose: 1},
		{name: "rename", stage: "rename", wantClose: 1, wantRename: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			failure := errors.New(test.name + " failed")
			tempPath := filepath.Join(t.TempDir(), "temporary-policy.tmp")
			file := &atomicPolicyFileFixture{name: tempPath}
			files := &atomicPolicyFileOpsFixture{file: file}
			switch test.stage {
			case "create":
				files.createErr = failure
			case "chmod":
				file.chmodErr = failure
			case "write":
				file.writeErr = failure
			case "sync":
				file.syncErr = failure
			case "close":
				file.closeErr = failure
			case "rename":
				files.renameErr = failure
			}
			target := filepath.Join(filepath.Dir(tempPath), "policy.json")

			err := writeAtomicPolicy(target, policy, files)
			if !errors.Is(err, failure) {
				t.Fatalf("write error=%v, want %v", err, failure)
			}
			if file.closeCalls != test.wantClose {
				t.Fatalf("temporary close calls=%d, want %d", file.closeCalls, test.wantClose)
			}
			if test.stage == "create" {
				if files.removed != "" || files.renameFrom != "" {
					t.Fatalf("failed creation used temporary-file cleanup or rename: removed=%q rename=%q", files.removed, files.renameFrom)
				}
				return
			}
			if files.removed != tempPath {
				t.Fatalf("temporary file cleanup path=%q, want %q", files.removed, tempPath)
			}
			if test.wantRename {
				if files.renameFrom != tempPath || files.renameTo != target {
					t.Fatalf("rename source=%q target=%q, want %q -> %q", files.renameFrom, files.renameTo, tempPath, target)
				}
			} else if files.renameFrom != "" {
				t.Fatalf("renamed an incomplete temporary file: %q", files.renameFrom)
			}
		})
	}
}
