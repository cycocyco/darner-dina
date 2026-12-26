package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateDarnerExeRejectsNativeGenerated(t *testing.T) {
	tmp := t.TempDir()
	nativeDir := filepath.Join(tmp, "native")
	if err := os.MkdirAll(nativeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(nativeDir, "darner.exe")
	if err := os.WriteFile(inner, make([]byte, 2<<20), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDarnerExe(inner); err == nil || !strings.Contains(err.Error(), "外层") {
		t.Fatalf("native inner exe not rejected: %v", err)
	}
	// Marker files beside the exe also identify the generated program.
	other := filepath.Join(tmp, "elsewhere")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(other, "darner.exe")
	if err := os.WriteFile(exe, make([]byte, 2<<20), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDarnerExe(exe); err != nil {
		t.Fatalf("plain outer exe rejected: %v", err)
	}
	if err := os.WriteFile(filepath.Join(other, "darner_native.dll"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDarnerExe(exe); err == nil {
		t.Fatal("marker-file exe not rejected")
	}
	// Preflight intercepts too.
	items := PreflightLaunch(Paths{DarnerExe: inner}, nil)
	found := false
	for _, it := range items {
		if it.Key == "darner-native" && it.Status == CheckBad {
			found = true
		}
	}
	if !found {
		t.Fatalf("preflight missing darner-native: %+v", items)
	}
}
