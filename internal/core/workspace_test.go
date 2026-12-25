package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupWorkspaceFixture(t *testing.T) (Paths, Env) {
	t.Helper()
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	darnerDir := filepath.Join(tmp, "Darner")
	gameDir := filepath.Join(tmp, "Game")
	mkdir(t, darnerDir)
	mkdir(t, gameDir)
	writeFile(t, filepath.Join(darnerDir, "darner.exe"), "")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	writeFile(t, filepath.Join(gameDir, "MicrosoftGame.config"), "<Game><TitleId>ABCD1234</TitleId></Game>")
	dataDir := filepath.Join(local, "darner", "data")
	titleDir := filepath.Join(dataDir, "ABCD1234")
	mkdir(t, titleDir)
	for _, name := range []string{"settings.ini", "menu_style.ini", "dlss5.ini", "controls.ini"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(titleDir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	env := Env{"LOCALAPPDATA": local}
	paths := DiscoverPaths(env, LauncherConfig{
		DarnerExe: filepath.Join(darnerDir, "darner.exe"),
		GameDir:   gameDir,
	})
	if paths.SettingsFile != filepath.Join(titleDir, "settings.ini") {
		t.Fatalf("fixture settings path = %q, want %q", paths.SettingsFile, filepath.Join(titleDir, "settings.ini"))
	}
	return paths, env
}

func TestWorkspaceEffectiveValuesAndWrites(t *testing.T) {
	paths, env := setupWorkspaceFixture(t)
	ws, err := LoadWorkspace(paths, env)
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{
		"resolution":           "2560x1440",
		"upscaler":             "fsr",
		"upscaler_mode":        "default", // absent from fixture -> default
		"engine":               "classic",
		"console":              "series-x",
		"dlss5.enabled":        "On",
		"dlss5.intensity":      "80%",
		"dlss5.structure":      "90%",
		"dlss5.ui":             "On",
		"dlss5.skin":           "Auto",
		"profile":              "classic",
		"sensitivity":          "1.25",
		"frame_generation":     "3x", // locked by menu_style.ini DARNER_* line
		"resolution_was_unset": "",
	}
	delete(checks, "resolution_was_unset")
	for key, want := range checks {
		ev, err := ws.Effective(key)
		if err != nil {
			t.Fatalf("Effective(%s): %v", key, err)
		}
		if ev.Raw != want {
			t.Errorf("Effective(%s) raw = %q, want %q (source=%s locked=%v)", key, ev.Raw, want, ev.Source, ev.Locked)
		}
	}
	// menu_style DARNER_* locks frame_generation (value read from menu line).
	ev, _ := ws.Effective("frame_generation")
	if !ev.Locked || ev.LockedIn != "menu_style.ini" || ev.LockedBy != "DARNER_FRAME_GENERATION" || ev.Raw != "3x" {
		t.Errorf("frame_generation lock = %+v", ev)
	}
	// Write a settings key, preserving comments/unknown lines and making a backup.
	origSettings, _ := os.ReadFile(paths.SettingsFile)
	if err := ws.SetValue("upscaler", "dlss"); err != nil {
		t.Fatalf("SetValue upscaler: %v", err)
	}
	got, _ := os.ReadFile(paths.SettingsFile)
	if !strings.Contains(string(got), "upscaler = dlss ; last wins") {
		t.Errorf("settings write lost comment/order:\n%s", got)
	}
	bak, err := os.ReadFile(paths.SettingsFile + ".bak")
	if err != nil || string(bak) != string(origSettings) {
		t.Errorf("settings backup wrong: err=%v equal=%v", err, string(bak) == string(origSettings))
	}
	// DLSS 5 write rewrites all nine rows canonically and backs up the original.
	origDLSS, _ := os.ReadFile(paths.DLSS5File)
	if err := ws.SetValue("dlss5.intensity", "95%"); err != nil {
		t.Fatalf("SetValue dlss5: %v", err)
	}
	gotDLSS, _ := os.ReadFile(paths.DLSS5File)
	lines := strings.Split(strings.TrimRight(string(gotDLSS), "\n"), "\n")
	if len(lines) != 9 {
		t.Fatalf("dlss5 lines = %d:\n%s", len(lines), gotDLSS)
	}
	if !strings.Contains(string(gotDLSS), "intensity = 95%") || !strings.Contains(string(gotDLSS), "enabled = On") ||
		!strings.Contains(string(gotDLSS), "structure = 90%") || !strings.Contains(string(gotDLSS), "ui = On") {
		t.Errorf("dlss5 rewrite wrong:\n%s", gotDLSS)
	}
	bakDLSS, _ := os.ReadFile(paths.DLSS5File + ".bak")
	if string(bakDLSS) != string(origDLSS) {
		t.Errorf("dlss5 backup wrong:\n%s", bakDLSS)
	}
	// menu_style write preserves comments and DARNER_* lines.
	if err := ws.SetValue("engine", "native"); err != nil {
		t.Fatalf("SetValue engine: %v", err)
	}
	gotMenu, _ := os.ReadFile(paths.MenuStyleFile)
	for _, want := range []string{"engine = native", "DARNER_FRAME_GENERATION = 3x", "; menu_style.ini test fixture", "unknown_menu = keep_me"} {
		if !strings.Contains(string(gotMenu), want) {
			t.Errorf("menu_style missing %q:\n%s", want, gotMenu)
		}
	}
	// Reload sees all written values.
	ws2, err := LoadWorkspace(paths, env)
	if err != nil {
		t.Fatal(err)
	}
	if ev, _ := ws2.Effective("upscaler"); ev.Raw != "dlss" {
		t.Errorf("reloaded upscaler = %q", ev.Raw)
	}
	if ev, _ := ws2.Effective("dlss5.intensity"); ev.Raw != "95%" {
		t.Errorf("reloaded dlss5.intensity = %q", ev.Raw)
	}
	if ev, _ := ws2.Effective("engine"); ev.Raw != "native" {
		t.Errorf("reloaded engine = %q", ev.Raw)
	}
}

func TestWorkspaceDoesNotPrecreateSettingsAndCreatesOnFirstChange(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	darnerDir := filepath.Join(tmp, "Darner")
	gameDir := filepath.Join(tmp, "Game")
	mkdir(t, darnerDir)
	mkdir(t, gameDir)
	writeFile(t, filepath.Join(darnerDir, "darner.exe"), "")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	env := Env{"LOCALAPPDATA": local}
	paths := DiscoverPaths(env, LauncherConfig{
		DarnerExe: filepath.Join(darnerDir, "darner.exe"),
		GameDir:   gameDir,
	})
	ws, err := LoadWorkspace(paths, env)
	if err != nil {
		t.Fatal(err)
	}
	if ws.SettingsFileExists() {
		t.Fatal("settings.ini should not exist initially")
	}
	if _, err := os.Stat(paths.SettingsFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadWorkspace created settings.ini: %v", err)
	}
	ev, _ := ws.Effective("motion_blur")
	if ev.Raw != "default" || ev.Source != "default" {
		t.Errorf("absent settings effective = %+v, want default", ev)
	}
	if err := ws.SetValue("motion_blur", "on"); err != nil {
		t.Fatalf("first change: %v", err)
	}
	got, err := os.ReadFile(paths.SettingsFile)
	if err != nil {
		t.Fatalf("first change should create settings.ini: %v", err)
	}
	if string(got) != "\n[picture]\nmotion_blur = on\n" {
		t.Errorf("created settings.ini = %q", got)
	}
	if _, err := os.Stat(paths.SettingsFile + ".bak"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no backup should exist for newly created file: %v", err)
	}
	// Only the changed key is written; other keys stay absent/default.
	if strings.Contains(string(got), "resolution") || strings.Contains(string(got), "upscaler") {
		t.Errorf("first change wrote unrelated keys:\n%s", got)
	}
}

func TestMissingSettingsFileReturnsSchemaDefaults(t *testing.T) {
	tmp := t.TempDir()
	darnerDir := filepath.Join(tmp, "Darner")
	gameDir := filepath.Join(tmp, "Game")
	mkdir(t, darnerDir)
	mkdir(t, gameDir)
	writeFile(t, filepath.Join(darnerDir, "darner.exe"), "")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	env := Env{"LOCALAPPDATA": filepath.Join(tmp, "local")}
	paths := DiscoverPaths(env, LauncherConfig{
		DarnerExe: filepath.Join(darnerDir, "darner.exe"),
		GameDir:   gameDir,
	})
	ws, err := LoadWorkspace(paths, env)
	if err != nil {
		t.Fatalf("LoadWorkspace with missing settings.ini: %v", err)
	}
	if ws.SettingsFileExists() {
		t.Fatal("SettingsFileExists true for missing settings.ini")
	}
	if _, err := os.Stat(paths.SettingsFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("LoadWorkspace created settings.ini: %v", err)
	}
	for _, s := range Schema {
		if s.File != KindSettings {
			continue
		}
		ev, err := ws.Effective(s.Key)
		if err != nil {
			t.Errorf("Effective(%s) with missing settings.ini: %v", s.Key, err)
			continue
		}
		if ev.FileExists || ev.Source != "default" || ev.Locked || ev.Raw != s.Default {
			t.Errorf("Effective(%s) = %+v, want default %q from missing file", s.Key, ev, s.Default)
		}
	}
}

func TestWorkspaceLocksValidationAndConflict(t *testing.T) {
	paths, env := setupWorkspaceFixture(t)
	env["DARNER_UPSCALER"] = "fsr"
	ws, err := LoadWorkspace(paths, env)
	if err != nil {
		t.Fatal(err)
	}
	ev, _ := ws.Effective("upscaler")
	if !ev.Locked || ev.LockedBy != "DARNER_UPSCALER" || ev.LockedIn != "env" || ev.EnvText != "fsr" || ev.Raw != "fsr" {
		t.Errorf("upscaler lock = %+v", ev)
	}
	orig, _ := os.ReadFile(paths.SettingsFile)
	if err := ws.SetValue("upscaler", "dlss"); !errors.Is(err, ErrLocked) {
		t.Errorf("locked SetValue err = %v, want ErrLocked", err)
	}
	after, _ := os.ReadFile(paths.SettingsFile)
	if string(after) != string(orig) {
		t.Error("locked SetValue modified the file")
	}
	if err := ws.SetValue("no_such_key", "on"); !errors.Is(err, ErrUnknownSetting) {
		t.Errorf("unknown key err = %v", err)
	}
	if err := ws.SetValue("motion_blur", "maybe"); !errors.Is(err, ErrInvalidValue) {
		t.Errorf("invalid value err = %v", err)
	}
	// Optimistic lock across a Workspace instance.
	if err := ws.SetValue("motion_blur", "on"); err != nil {
		t.Fatal(err)
	}
	// External change after ws reloaded? ws stamp updated after write; modify now.
	external := "resolution = 1920x1080\n"
	if err := os.WriteFile(paths.SettingsFile, []byte(external), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ws.SetValue("frame_rate", "60"); !errors.Is(err, ErrStampChanged) {
		t.Errorf("conflict err = %v, want ErrStampChanged", err)
	}
	cur, _ := os.ReadFile(paths.SettingsFile)
	if string(cur) != external {
		t.Errorf("conflict overwrote external file: %q", cur)
	}
	// After Reload the same write succeeds.
	if err := ws.Reload(); err != nil {
		t.Fatal(err)
	}
	if err := ws.SetValue("frame_rate", "60"); err != nil {
		t.Fatalf("write after reload: %v", err)
	}
}

func TestWorkspaceEnvRawMapping(t *testing.T) {
	paths, env := setupWorkspaceFixture(t)
	env["DARNER_UPSCALER"] = "2"
	env["DARNER_FRAME_GENERATION"] = "4"
	env["DARNER_ENGINE"] = "classic"
	ws, err := LoadWorkspace(paths, env)
	if err != nil {
		t.Fatal(err)
	}
	if ev, _ := ws.Effective("upscaler"); ev.Raw != "fsr" || !ev.Locked {
		t.Errorf("numeric env upscaler = %+v", ev)
	}
	if ev, _ := ws.Effective("frame_generation"); ev.Raw != "4x" || !ev.Locked || ev.LockedIn != "env" {
		// Process env wins over the menu_style DARNER_ line.
		t.Errorf("numeric env frame_generation = %+v", ev)
	}
	if ev, _ := ws.Effective("engine"); ev.Raw != "classic" || !ev.Locked {
		t.Errorf("env engine = %+v", ev)
	}
}

func TestPresetsAndReset(t *testing.T) {
	// Fresh environment: applying a preset creates menu_style.ini and settings.ini
	// with exactly the preset subset.
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	darnerDir := filepath.Join(tmp, "Darner")
	gameDir := filepath.Join(tmp, "Game")
	mkdir(t, darnerDir)
	mkdir(t, gameDir)
	writeFile(t, filepath.Join(darnerDir, "darner.exe"), "")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	env := Env{"LOCALAPPDATA": local}
	paths := DiscoverPaths(env, LauncherConfig{
		DarnerExe: filepath.Join(darnerDir, "darner.exe"),
		GameDir:   gameDir,
	})
	applied, skipped, err := ApplyPreset(paths, env, "12")
	if err != nil || len(skipped) != 0 || len(applied) != len(Presets[1].Values) {
		t.Fatalf("ApplyPreset 12: applied=%v skipped=%v err=%v", applied, skipped, err)
	}
	ws, err := LoadWorkspace(paths, env)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range Presets[1].Values {
		if ev, _ := ws.Effective(key); ev.Raw != want {
			t.Errorf("preset value %s = %q, want %q", key, ev.Raw, want)
		}
	}
	if idx := MatchPreset(paths, env); idx != 1 {
		t.Errorf("MatchPreset = %d, want 1", idx)
	}
	// Existing files are backed up once with the pre-preset content.
	origMenu, _ := os.ReadFile(paths.MenuStyleFile)
	applied, _, err = ApplyPreset(paths, env, "16")
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) == 0 {
		t.Fatal("no keys applied")
	}
	bakMenu, _ := os.ReadFile(paths.MenuStyleFile + ".bak")
	if string(bakMenu) != string(origMenu) {
		t.Errorf("preset backup = %q, want pre-preset %q", bakMenu, origMenu)
	}

	// Locked values are skipped, not written.
	env2 := Env{"LOCALAPPDATA": local, "DARNER_DRAW_DISTANCE": "100%"}
	applied, skipped, err = ApplyPreset(paths, env2, "8")
	if err != nil {
		t.Fatal(err)
	}
	foundSkip := false
	for _, k := range skipped {
		if k == "draw_distance" {
			foundSkip = true
		}
	}
	if !foundSkip {
		t.Errorf("locked draw_distance should be skipped: skipped=%v applied=%v", skipped, applied)
	}

	// ResetGraphicsDefaults touches existing files only and backs them up.
	paths2, env3 := setupWorkspaceFixture(t)
	beforeSettings, _ := os.ReadFile(paths2.SettingsFile)
	beforeMenu, _ := os.ReadFile(paths2.MenuStyleFile)
	beforeDLSS, _ := os.ReadFile(paths2.DLSS5File)
	if err := ResetGraphicsDefaults(paths2, env3); err != nil {
		t.Fatal(err)
	}
	ws2, _ := LoadWorkspace(paths2, env3)
	if ev, _ := ws2.Effective("upscaler"); ev.Raw != "default" {
		t.Errorf("reset upscaler = %q, want default", ev.Raw)
	}
	if ev, _ := ws2.Effective("ray_reconstruction"); ev.Raw != "0" {
		t.Errorf("reset ray_reconstruction = %q, want 0", ev.Raw)
	}
	if ev, _ := ws2.Effective("dlss5.enabled"); ev.Raw != "Off" {
		t.Errorf("reset dlss5.enabled = %q, want Off", ev.Raw)
	}
	if ev, _ := ws2.Effective("dlss5.ui"); ev.Raw != "Off" {
		t.Errorf("reset dlss5.ui = %q, want Off", ev.Raw)
	}
	if bak, _ := os.ReadFile(paths2.SettingsFile + ".bak"); string(bak) != string(beforeSettings) {
		t.Error("reset settings backup mismatch")
	}
	if bak, _ := os.ReadFile(paths2.MenuStyleFile + ".bak"); string(bak) != string(beforeMenu) {
		t.Error("reset menu backup mismatch")
	}
	if bak, _ := os.ReadFile(paths2.DLSS5File + ".bak"); string(bak) != string(beforeDLSS) {
		t.Error("reset dlss5 backup mismatch")
	}
}

func TestConfigPathSaveLoad(t *testing.T) {
	base := t.TempDir()
	path, err := ConfigPath(nil, base)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(base, "darner-dina", "config.json") {
		t.Fatalf("config path = %q", path)
	}
	cfg, _, exists, err := LoadConfig(nil, base)
	if err != nil || exists || cfg.DarnerExe != "" {
		t.Fatalf("missing config: cfg=%+v exists=%v err=%v", cfg, exists, err)
	}
	want := LauncherConfig{DarnerExe: filepath.Join(base, "Darner", "darner.exe"), GameDir: filepath.Join(base, "Game"), DarnerVersion: "v1"}
	if _, err := SaveConfig(nil, base, want); err != nil {
		t.Fatal(err)
	}
	got, _, exists, err := LoadConfig(nil, base)
	if err != nil || !exists || got != want {
		t.Fatalf("loaded config = %+v exists=%v err=%v", got, exists, err)
	}
	// baseDir empty falls back to LOCALAPPDATA in env.
	env := Env{"LOCALAPPDATA": base}
	path2, err := ConfigPath(env, "")
	if err != nil || path2 != path {
		t.Fatalf("env config path = %q err=%v", path2, err)
	}
}
