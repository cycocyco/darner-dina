//go:build !windows

package core

import (
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"runtime"
)

// DeleteModToRecycleBin is only implemented on Windows (SHFileOperationW with
// FOF_ALLOWUNDO).
func DeleteModToRecycleBin(path string) error {
	return fmt.Errorf(i18n.T("删除到回收站仅支持 Windows（当前平台 %s 不支持 SHFileOperationW）：%s"), runtime.GOOS, path)
}
