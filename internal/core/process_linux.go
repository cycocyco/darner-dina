//go:build linux

package core

import (
	"os"
	"path/filepath"
	"strconv"
)

// runningProcesses returns the PID and full executable path of running
// processes by reading /proc/<pid>/exe. Deleted binaries appear with
// " (deleted)".
func runningProcesses() []processInfo {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []processInfo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if !allDigits(e.Name()) {
			continue
		}
		target, err := os.Readlink(filepath.Join("/proc", e.Name(), "exe"))
		if err != nil || target == "" {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		out = append(out, processInfo{PID: pid, Path: target})
	}
	return out
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
