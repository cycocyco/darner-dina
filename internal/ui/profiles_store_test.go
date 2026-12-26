package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/profile"
)

func TestExcludedProfileKeys(t *testing.T) {
	for _, k := range []string{
		"pipeline_cache_dir", "stream_budget", "card_budget", "something_id",
		"game_folder", "dlss_dll", "device_name", "guid_value", "serial_no",
	} {
		if !excludedProfileKey(k) {
			t.Errorf("excludedProfileKey(%q) = false, want true", k)
		}
	}
	for _, k := range []string{"resolution", "upscaler_mode", "sensitivity", "console", "ray_reconstruction"} {
		if excludedProfileKey(k) {
			t.Errorf("excludedProfileKey(%q) = true, want false", k)
		}
	}
}

func TestSnapshotExcludesMachineKeysAndRoundTrips(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{
		withConfig: true, onboarded: true,
		settings: strings.Replace(testSettings, "unknown_key = keep_me", "unknown_key = keep_me\npipeline_cache_dir = C:\\\\cache", 1),
	})
	p, err := snapshotCurrentProfile(f.app.ws, profile.Metadata{Name: "快照", Author: "测试"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := p.Sections["settings"]["pipeline_cache_dir"]; ok {
		t.Error("machine-specific key captured in snapshot")
	}
	if p.Sections["settings"]["resolution"] != "2560x1440" || p.Sections["menu"]["console"] != "series-x" {
		t.Errorf("snapshot sections = %v", p.Sections)
	}
	if p.DLSS5 == nil || len(p.DLSS5) != len(profile.DLSS5Keys) {
		t.Errorf("snapshot DLSS5 = %v", p.DLSS5)
	}
	if p.Meta.CreatedAt == "" {
		t.Error("snapshot did not fill CreatedAt")
	}
	data, err := p.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	back, err := profile.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if back.Meta.Name != "快照" || back.Sections["settings"]["resolution"] != "2560x1440" ||
		back.DLSS5["intensity"] != "80%" || back.DLSS5["enabled"] != "On" {
		t.Errorf("round trip mismatch: %+v", back)
	}
}

func TestBackupRotationKeepsFive(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	for i := 0; i < 7; i++ {
		p := &profile.Profile{
			Meta:     profile.Metadata{Name: "backup", Author: "test", CreatedAt: "2026-12-25T12:00:00Z"},
			Sections: map[string]map[string]string{"menu": {"console": "series-x"}},
		}
		if err := backupBeforeApply(f.env, f.local, p); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(uiProfilesDir(f), profileBackupDirName)
	backups := listIni(t, dir)
	if len(backups) != profileBackupKeep {
		t.Errorf("backups = %d, want %d", len(backups), profileBackupKeep)
	}
	entries, err := loadProfileLibrary(f.env, f.local)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.ID, "preapply") {
			t.Errorf("backup leaked into library: %+v", e)
		}
	}
}

func TestPrepareImportedProfile(t *testing.T) {
	p, err := prepareImportedProfile([]byte(f1ExportFixture))
	if err != nil {
		t.Fatal(err)
	}
	if p.Sections["settings"]["upscaler_mode"] != "quality" {
		t.Errorf("inline comment not stripped: %q", p.Sections["settings"]["upscaler_mode"])
	}
	if p.Meta.Name != "" {
		t.Errorf("official export should have no metadata, got %+v", p.Meta)
	}
	if _, err := prepareImportedProfile([]byte("[menu]\nconsole = series-x\n")); !errors.Is(err, profile.ErrBadHeader) {
		t.Errorf("bad header err = %v", err)
	}
	if _, err := prepareImportedProfile([]byte(strings.Repeat("x", profile.MaxImportSize+1))); !errors.Is(err, profile.ErrTooLarge) {
		t.Errorf("too large err = %v", err)
	}
	// UTF-16 BOM official files decode too.
	utf16 := append([]byte{0xFF, 0xFE}, utf16Bytes("[darner-settings]\r\nformat = darner-settings\r\nversion = 1\r\n[menu]\r\nconsole = series-s\r\n")...)
	u, err := prepareImportedProfile(utf16)
	if err != nil || u.Sections["menu"]["console"] != "series-s" {
		t.Errorf("utf16 parse = %+v err=%v", u, err)
	}
}

func utf16Bytes(s string) []byte {
	out := make([]byte, 0, len(s)*2)
	for _, r := range s {
		out = append(out, byte(r), byte(r>>8))
	}
	return out
}

func TestDeleteProfileRejectsEscape(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	outside := filepath.Join(f.tmp, "outside.ini")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := deleteProfileEntry(f.env, f.local, profileEntry{ID: "evil", FilePath: outside})
	if err == nil {
		t.Fatal("deleteProfileEntry accepted a path outside the library")
	}
	if _, statErr := os.Stat(outside); statErr != nil {
		t.Errorf("outside file was removed: %v", statErr)
	}
}

func TestApplyProfileDiffSchemaDLSS5AndController(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	p := &profile.Profile{
		Meta: profile.Metadata{Name: "应用测试"},
		Sections: map[string]map[string]string{
			"settings":   {"resolution": "1920x1080"},
			"menu":       {"console": "series-s"},
			"controls":   {"sensitivity": "2"},
			"controller": {"bind_jump": "Space", "evil_path": "C:\\x"},
		},
		DLSS5: map[string]string{"enabled": "Off", "intensity": "60%"},
	}
	ws, err := core.LoadWorkspace(f.app.paths, f.env)
	if err != nil {
		t.Fatal(err)
	}
	diff := diffProfile(ws, f.app.paths, p)
	if len(diff.Changes) != 6 {
		t.Errorf("changes = %d, want 6: %+v (skipped=%v)", len(diff.Changes), diff.Changes, diff.Skipped)
	}
	if len(diff.Skipped) != 1 {
		t.Errorf("skipped = %v, want controller.evil_path skipped", diff.Skipped)
	}
	applied, err := applyProfileDiff(ws, f.app.paths, diff)
	if err != nil || applied != 7 { // +1: neural_rendering mirrored to dlss5.enabled
		t.Fatalf("apply = %d err=%v", applied, err)
	}
	settings := readFileString(t, f.app.paths.SettingsFile)
	for _, want := range []string{"resolution = 1920x1080", "[controller]", "bind_jump = Space"} {
		if !strings.Contains(settings, want) {
			t.Errorf("settings.ini missing %q:\n%s", want, settings)
		}
	}
	dlss := readFileString(t, f.app.paths.DLSS5File)
	if !strings.Contains(dlss, "enabled = Off") || !strings.Contains(dlss, "intensity = 60%") {
		t.Errorf("dlss5.ini after apply:\n%s", dlss)
	}
	controls := readFileString(t, f.app.paths.ControlsEffective)
	if !strings.Contains(controls, "sensitivity = 2") {
		t.Errorf("controls.ini after apply:\n%s", controls)
	}
	menu := readFileString(t, f.app.paths.MenuStyleFile)
	if !strings.Contains(menu, "console = series-s") {
		t.Errorf("menu_style.ini after apply:\n%s", menu)
	}
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestProfileBindingsApplyAndSnapshot(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{
		withConfig: true, onboarded: true,
		controls: "profile = custom\nsensitivity = 1\nmove_up = W\njump = Space\n",
	})
	ws := f.app.ws
	p := &profile.Profile{Sections: map[string]map[string]string{
		"controls": {"profile": "custom", "move_up": "Up", "jump": "Space", "sprint": "LSHIFT", "cover": "boguskey"},
	}}
	diff := diffProfile(ws, f.app.paths, p)
	var bindChanges int
	for _, c := range diff.Changes {
		if c.Kind == "binding" {
			bindChanges++
		}
	}
	if bindChanges != 2 {
		t.Errorf("binding changes = %d, want 2 (move_up, sprint): %+v", bindChanges, diff.Changes)
	}
	skippedBind := false
	for _, s := range diff.Skipped {
		if strings.Contains(s, "controls.cover") {
			skippedBind = true
		}
	}
	if !skippedBind {
		t.Errorf("invalid binding not in skipped: %v", diff.Skipped)
	}
	for _, ig := range diff.Ignored {
		if strings.HasPrefix(ig, "controls.move_up") || strings.HasPrefix(ig, "controls.sprint") {
			t.Errorf("binding row ignored: %v", diff.Ignored)
		}
	}
	if _, err := applyProfileDiff(ws, f.app.paths, diff); err != nil {
		t.Fatal(err)
	}
	controls := f.read(filepath.Join(f.titleDir, "controls.ini"))
	if !strings.Contains(controls, "move_up = Up") || !strings.Contains(controls, "sprint = LShift") {
		t.Errorf("bindings not applied to controls.ini:\n%s", controls)
	}
	// Snapshot under Custom exports bindings; under Classic it must not.
	ws2, err := core.LoadWorkspace(f.app.paths, f.app.env)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := snapshotCurrentProfile(ws2, profile.Metadata{Name: "绑定快照"})
	if err != nil {
		t.Fatal(err)
	}
	if snap.Sections["controls"]["move_up"] != "Up" || snap.Sections["controls"]["jump"] != "Space" {
		t.Errorf("snapshot bindings = %v", snap.Sections["controls"])
	}
	if err := ws2.SetValues(map[string]string{"profile": "classic"}); err != nil {
		t.Fatal(err)
	}
	ws3, err := core.LoadWorkspace(f.app.paths, f.app.env)
	if err != nil {
		t.Fatal(err)
	}
	snap2, err := snapshotCurrentProfile(ws3, profile.Metadata{Name: "经典快照"})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := snap2.Sections["controls"]["move_up"]; ok {
		t.Errorf("classic snapshot must not export bindings: %v", snap2.Sections["controls"])
	}
}
