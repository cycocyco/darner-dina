//go:build !linux && !windows

package core

// runningProcesses returns nothing on platforms without a process scanner
// yet (the target is Windows 10/11).
func runningProcesses() []processInfo { return nil }
