package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(size); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// Manual data/cache/SDK selections win while present and fall back to
// automatic discovery once the folder is gone.
func TestDiscoverPathsManualPriorityAndStaleFallback(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "Local")
	darnerDir := filepath.Join(tmp, "Darner")
	exe := filepath.Join(darnerDir, DarnerExeName)
	writeTestFile(t, exe, 1024)
	gameDir := filepath.Join(tmp, "Game")
	writeTestFile(t, filepath.Join(gameDir, GameExeName), 1024)
	manualData := filepath.Join(tmp, "ManualData")
	manualCache := filepath.Join(tmp, "ManualCache")
	manualDLSS := filepath.Join(tmp, "sdk", "dlss")
	for _, d := range []string{local, manualData, manualCache, manualDLSS} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env := Env{"LOCALAPPDATA": local}
	cfg := LauncherConfig{
		DarnerExe: exe, GameDir: gameDir,
		DataDir: manualData, CacheDir: manualCache, DLSSDir: manualDLSS,
	}
	p := DiscoverPaths(env, cfg)
	if p.DataDir != manualData || p.CacheDir != manualCache {
		t.Errorf("manual data/cache not honored: %q %q", p.DataDir, p.CacheDir)
	}
	if p.SettingsFile != filepath.Join(manualData, DefaultTitleID, SettingsFileName) {
		t.Errorf("settings not under manual data: %q", p.SettingsFile)
	}
	found := false
	for _, it := range EnvCheck(p, env).Items {
		if it.Key == "dlssfsr" && strings.Contains(it.Detail, manualDLSS) {
			found = true
		}
	}
	if !found {
		t.Error("manual DLSS dir not shown in env check")
	}
	envList := withSelectedSDKDirs(nil, p.DLSSDirOverride, p.FSRDirOverride)
	if len(envList) != 1 || envList[0] != "DARNER_DLSS_PATH="+manualDLSS {
		t.Errorf("SDK env injection = %v", envList)
	}

	// Everything manual moved away: fall back to automatic locations.
	cfg.DataDir = filepath.Join(tmp, "gone-data")
	cfg.CacheDir = filepath.Join(tmp, "gone-cache")
	cfg.DLSSDir = filepath.Join(tmp, "gone-dlss")
	cfg.GameDir = filepath.Join(tmp, "gone-game")
	p = DiscoverPaths(env, cfg)
	if p.DataDir == cfg.DataDir || p.CacheDir == cfg.CacheDir {
		t.Errorf("stale manual dirs still pinned: %q %q", p.DataDir, p.CacheDir)
	}
	if p.DataDir == "" || p.CacheDir == "" {
		t.Errorf("automatic fallback empty: %q %q", p.DataDir, p.CacheDir)
	}
	if got := withSelectedSDKDirs(nil, p.DLSSDirOverride, ""); len(got) != 0 {
		t.Errorf("stale SDK dir injected: %v", got)
	}
}

// Reselecting the exe in a new independent folder re-derives data/cache
// from the new location instead of the recorded old independent dir.
func TestDiscoverPathsExeMovedRederives(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "Local")
	_ = os.MkdirAll(local, 0o755)
	oldDir := filepath.Join(tmp, "OldDarner")
	newDir := filepath.Join(tmp, "NewDarner")
	writeTestFile(t, filepath.Join(oldDir, DarnerExeName), 1024)
	_ = os.MkdirAll(filepath.Join(oldDir, "data"), 0o755)
	newExe := filepath.Join(newDir, DarnerExeName)
	writeTestFile(t, newExe, 1024)
	_ = os.MkdirAll(filepath.Join(newDir, "data"), 0o755)
	gameDir := filepath.Join(tmp, "Game")
	writeTestFile(t, filepath.Join(gameDir, GameExeName), 1024)

	env := Env{"LOCALAPPDATA": local}
	// Config as chooseDarnerExe leaves it after reselecting elsewhere:
	// IndependentDir cleared, exe updated.
	cfg := LauncherConfig{DarnerExe: newExe, GameDir: gameDir}
	p := DiscoverPaths(env, cfg)
	if p.IndependentDir != newDir {
		t.Errorf("independent dir = %q, want %q", p.IndependentDir, newDir)
	}
	if p.DataDir != filepath.Join(newDir, "data") {
		t.Errorf("data dir = %q, want under new exe", p.DataDir)
	}
	// Manual data pick still wins inside independent mode.
	manual := filepath.Join(tmp, "ManualData")
	_ = os.MkdirAll(manual, 0o755)
	cfg.IndependentDir = newDir
	cfg.DataDir = manual
	p = DiscoverPaths(env, cfg)
	if p.DataDir != manual {
		t.Errorf("manual data in independent mode = %q, want %q", p.DataDir, manual)
	}
}

func TestReselectHelpers(t *testing.T) {
	tmp := t.TempDir()
	// settings.ini -> data dir
	settings := filepath.Join(tmp, "data", "ABCD1234", SettingsFileName)
	writeTestFile(t, settings, 10)
	data, err := DataDirFromSettingsFile(settings, "ABCD1234")
	if err != nil || data != filepath.Join(tmp, "data") {
		t.Errorf("DataDirFromSettingsFile = %q, %v", data, err)
	}
	if _, err := DataDirFromSettingsFile(settings, "7952987A"); err == nil {
		t.Error("wrong TitleID accepted")
	}
	// SDK dir interpretation
	root := filepath.Join(tmp, "sdkroot")
	_ = os.MkdirAll(filepath.Join(root, "dlss"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "amd-fidelityfx"), 0o755)
	dlss, fsr, err := InterpretSDKDir(root)
	if err != nil || dlss != filepath.Join(root, "dlss") || fsr != filepath.Join(root, "amd-fidelityfx") {
		t.Errorf("InterpretSDKDir = %q %q %v", dlss, fsr, err)
	}
	dlss, fsr, err = InterpretSDKDir(filepath.Join(root, "dlss"))
	if err != nil || dlss == "" || fsr != "" {
		t.Errorf("InterpretSDKDir single = %q %q %v", dlss, fsr, err)
	}
	if _, _, err := InterpretSDKDir(tmp); err == nil {
		t.Error("folder without SDK dirs accepted")
	}
	// Install beside exe copies and is a no-op in place.
	src := filepath.Join(tmp, "elsewhere", "D3D12Core.dll")
	writeTestFile(t, src, 123)
	dst := filepath.Join(tmp, "Darner", "D3D12", "D3D12Core.dll")
	if err := InstallBesideExe(src, dst); err != nil {
		t.Fatal(err)
	}
	if size, ok := fileSize(dst); !ok || size != 123 {
		t.Errorf("installed size = %d %v", size, ok)
	}
	if err := InstallBesideExe(dst, dst); err != nil {
		t.Error(err)
	}
	if err := ValidateD3D12File(src); err != nil {
		t.Error(err)
	}
	if err := ValidateDLSS5File(src); err == nil {
		t.Error("wrong DLSS5 name accepted")
	}
}
