//go:build linux

package core

import (
	"os"
	"path/filepath"
)

// runningProcessPaths returns the full executable paths of running processes
// by reading /proc/<pid>/exe. Deleted binaries appear with " (deleted)".
func runningProcessPaths() []string {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []string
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
		out = append(out, target)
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
