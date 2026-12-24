//go:build !linux

package main

// freeDiskSpace is unknown on a development computer.
func freeDiskSpace() (int64, bool) { return 0, false }
