//go:build !windows

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeleteModToRecycleBinNonWindows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mod.dll")
	writeFile(t, path, "x")
	err := DeleteModToRecycleBin(path)
	if err == nil {
		t.Fatalf("DeleteModToRecycleBin on non-Windows succeeded, want error")
	}
	if !strings.Contains(err.Error(), "Windows") {
		t.Errorf("error should mention Windows: %v", err)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Errorf("file was removed despite platform error: %v", statErr)
	}
}
