package core

import (
	"strings"
	"testing"
)

func TestVersionNotesKnownVersion(t *testing.T) {
	for _, v := range []string{"v2026.12.24.04", "2026.12.24.04", " V2026.12.24.04 ", "darner v2026.12.24.04"} {
		notes := VersionNotes(v)
		if len(notes) != 1 {
			t.Fatalf("VersionNotes(%q) = %#v, want 1 note", v, notes)
		}
		if !strings.Contains(notes[0], "原始反射") || !strings.Contains(notes[0], "光线重建") {
			t.Errorf("VersionNotes(%q) note = %q", v, notes[0])
		}
	}

	// Returned slice is a copy, not the table's storage.
	notes := VersionNotes("v2026.12.24.04")
	notes[0] = "mutated"
	if got := VersionNotes("v2026.12.24.04"); got[0] == "mutated" {
		t.Errorf("VersionNotes returned internal slice")
	}
}

func TestVersionNotesUnknownAndEmpty(t *testing.T) {
	for _, v := range []string{"", "   ", "未知", "v2026.12.14.02", "v1.0.0", "unknown"} {
		if notes := VersionNotes(v); len(notes) != 0 {
			t.Errorf("VersionNotes(%q) = %#v, want empty", v, notes)
		}
	}
}
