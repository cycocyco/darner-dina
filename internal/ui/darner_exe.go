package ui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
)

// validateDarnerExeUI checks a manually picked Darner executable. Core accepts
// versioned release names such as darner-v2026.12.25.exe (the file dialog
// filter is still *.exe); this wrapper gives the UI friendly wording and keeps
// accepting versioned names even if an older core only checks darner.exe.
func validateDarnerExeUI(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("未选择 Darner 本体（.exe）")
	}
	if err := core.ValidateDarnerExe(path); err == nil {
		return nil
	}
	st, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("无法读取所选文件：%w", err)
	}
	if st.IsDir() {
		return fmt.Errorf("所选路径是目录，不是 Darner 本体（.exe）")
	}
	name := filepath.Base(path)
	if !strings.EqualFold(filepath.Ext(name), ".exe") {
		return fmt.Errorf("请选择 .exe 格式的 Darner 本体（当前为 %s）", name)
	}
	if !isVersionedDarnerExe(name) {
		return fmt.Errorf("所选文件不是 Darner 本体（.exe）：%s", name)
	}
	if runtime.GOOS != "windows" && st.Mode()&0o111 == 0 {
		return fmt.Errorf("%s 没有可执行权限", path)
	}
	return nil
}

// isVersionedDarnerExe accepts darner.exe and versioned names such as
// darner-v2026.12.24.04.exe / darner_2026.12.24.exe / "darner (1).exe".
func isVersionedDarnerExe(name string) bool {
	ext := filepath.Ext(name)
	if !strings.EqualFold(ext, ".exe") {
		return false
	}
	low := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(name, ext)))
	if low == "darner" {
		return true
	}
	if !strings.HasPrefix(low, "darner") {
		return false
	}
	switch low[len("darner")] {
	case '-', '_', '.', ' ', '(', 'v':
		return true
	}
	return false
}
