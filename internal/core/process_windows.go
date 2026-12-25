//go:build windows

package core

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// runningProcesses lists the PID and full image path of every running process
// via a Toolhelp snapshot and QueryFullProcessImageNameW.
func runningProcesses() []processInfo {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil
	}
	var out []processInfo
	for {
		if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID); err == nil {
			buf := make([]uint16, 1024)
			size := uint32(len(buf))
			if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err == nil && size > 0 {
				out = append(out, processInfo{PID: int(entry.ProcessID), Path: windows.UTF16ToString(buf[:size])})
			}
			windows.CloseHandle(h)
		}
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return out
}
