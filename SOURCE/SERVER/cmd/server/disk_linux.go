package main

import "syscall"

// freeDiskSpace reads the file system of the container root. Docker keeps the
// database volume on the same one, unless the operator moved it. The space is
// that of the host, because the container has no limit of its own.
func freeDiskSpace() (int64, bool) {
	var disk syscall.Statfs_t
	if err := syscall.Statfs("/", &disk); err != nil || disk.Blocks == 0 {
		return 0, false
	}
	return int64(disk.Bavail) * int64(disk.Bsize), true
}
