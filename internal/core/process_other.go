//go:build !linux && !windows

package core

// runningProcessPaths returns nothing on platforms without a process scanner
// yet (the target is Windows 10/11).
func runningProcessPaths() []string { return nil }
