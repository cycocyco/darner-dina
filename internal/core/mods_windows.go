//go:build windows

package core

import (
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	foDelete          = 3
	fofSilent         = 0x0004
	fofNoConfirmation = 0x0010
	fofAllowUndo      = 0x0040
	fofNoErrorUI      = 0x0400
)

// shFileOpStructW mirrors SHFILEOPSTRUCTW on Windows x64.
type shFileOpStructW struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

var (
	shell32              = syscall.NewLazyDLL("shell32.dll")
	procSHFileOperationW = shell32.NewProc("SHFileOperationW")
)

// DeleteModToRecycleBin sends path to the Windows Recycle Bin through
// shell32!SHFileOperationW with FOF_ALLOWUNDO (pure Go syscall, no cgo).
func DeleteModToRecycleBin(path string) error {
	p := strings.TrimSpace(path)
	if p == "" {
		return errors.New(i18n.T("待删除路径为空"))
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return fmt.Errorf(i18n.T("无法解析路径 %s：%w"), p, err)
	}
	st, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf(i18n.T("文件不存在或无法访问：%s"), abs)
	}
	if st.IsDir() {
		return fmt.Errorf(i18n.T("%s 是目录，只能删除 mod 文件"), abs)
	}
	from, err := syscall.UTF16FromString(abs)
	if err != nil {
		return fmt.Errorf(i18n.T("路径无效：%w"), err)
	}
	// UTF16FromString returns one trailing NUL; SHFileOperationW wants two.
	from = append(from, 0)
	op := shFileOpStructW{
		wFunc:  foDelete,
		pFrom:  &from[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI,
	}
	r, _, _ := procSHFileOperationW.Call(uintptr(unsafe.Pointer(&op)))
	if r != 0 {
		return fmt.Errorf(i18n.T("移入回收站失败（SHFileOperationW 返回 %d）：%s"), r, abs)
	}
	if op.fAnyOperationsAborted != 0 {
		return fmt.Errorf(i18n.T("移入回收站被取消：%s"), abs)
	}
	if _, err := os.Stat(abs); err == nil {
		return fmt.Errorf(i18n.T("移入回收站后源文件仍然存在：%s"), abs)
	}
	return nil
}
