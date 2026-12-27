//go:build windows

package i18n

import (
	"syscall"
	"unsafe"
)

// systemLanguageTag returns the Windows user UI language as a BCP-47 tag
// via GetUserDefaultLocaleName, without cgo.
func systemLanguageTag() string {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	proc := kernel32.NewProc("GetUserDefaultLocaleName")
	buf := make([]uint16, 85) // LOCALE_NAME_MAX_LENGTH
	r, _, _ := proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
