package core

import (
	"os"
	"path/filepath"
	"testing"
)

// Native Darner F1 writes display_mode/hdr/ray_reconstruction/rr_preset/
// dlss_preset/ray_tracing/supersampling to settings.ini [picture] (via
// panels/f1 base/ours.rs), not menu_style.ini. The launcher must read and
// write the same file or F1 edits never show up (lee's desync report).
func TestF1SettingsSyncFileAssignment(t *testing.T) {
	for _, key := range []string{"display_mode", "hdr", "ray_reconstruction", "rr_preset", "dlss_preset", "ray_tracing", "supersampling"} {
		s, ok := SchemaSetting(key)
		if !ok || s.File != KindSettings || s.Section != "picture" {
			t.Errorf("%s: file=%v section=%q, want settings.ini [picture]", key, s.File, s.Section)
		}
	}
	if s, _ := SchemaSetting("language"); s.File != KindMenuStyle {
		t.Errorf("language: file=%v, want menu_style.ini", s.File)
	}
	if _, ok := SchemaSetting("keep_graphics_pipelines"); ok {
		t.Error("keep_graphics_pipelines must be gone: no reader in Darner v2026.12.25.01")
	}
}

func TestLegacyMenuFallbackAndF1WriteWins(t *testing.T) {
	dir := t.TempDir()
	paths := Paths{
		SettingsFile:  filepath.Join(dir, "settings.ini"),
		MenuStyleFile: filepath.Join(dir, "menu_style.ini"),
		DLSS5File:     filepath.Join(dir, "dlss5.ini"),
		ControlsIni:   filepath.Join(dir, "controls.ini"),
	}
	// Old launcher wrote menu_style copies; F1 has not written settings yet.
	if err := os.WriteFile(paths.MenuStyleFile, []byte("ray_reconstruction = 1\nhdr = 1\nsupersampling = 1.5\ndisplay_mode = windowed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := LoadWorkspace(paths, Env{})
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"ray_reconstruction": "on", "hdr": "on", "supersampling": "1.5", "display_mode": "windowed",
	} {
		if ev, _ := ws.Effective(key); ev.Raw != want {
			t.Errorf("legacy %s = %q, want %q", key, ev.Raw, want)
		}
	}
	// F1 writes settings.ini; that copy wins over the stale menu copy.
	if err := os.WriteFile(paths.SettingsFile, []byte("[picture]\nray_reconstruction = off\nhdr = off\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err = LoadWorkspace(paths, Env{})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"ray_reconstruction", "hdr"} {
		if ev, _ := ws.Effective(key); ev.Raw != "off" {
			t.Errorf("F1 %s = %q, want off", key, ev.Raw)
		}
	}
	// Launcher write lands in settings.ini, where F1/native read it.
	if err := ws.SetValue("ray_tracing", "software"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(paths.SettingsFile)
	if !contains(string(b), "ray_tracing = software") {
		t.Errorf("settings.ini missing ray_tracing write:\n%s", b)
	}
	// language: old settings.ini copy is fallback, menu_style wins.
	if err := os.WriteFile(paths.SettingsFile, []byte("[picture]\nlanguage = de\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, _ = LoadWorkspace(paths, Env{})
	if ev, _ := ws.Effective("language"); ev.Raw != "de" {
		t.Errorf("legacy language = %q, want de", ev.Raw)
	}
	if err := ws.SetValue("language", "fr"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(paths.MenuStyleFile)
	if !contains(string(b), "language = fr") {
		t.Errorf("menu_style.ini missing language write:\n%s", b)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
