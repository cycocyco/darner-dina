package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeLaunchScript(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func waitMarker(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(path)
		if err == nil && len(b) > 0 {
			return string(b)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("marker %s was not written", path)
	return ""
}

func TestDiscoverGameDirMissingReturnsEmpty(t *testing.T) {
	tmp := t.TempDir()
	darnerDir := filepath.Join(tmp, "Darner")
	mkdir(t, darnerDir)
	env := Env{"DARNER_GAME_DIR": filepath.Join(tmp, "NoGame")}
	if dir, exe := DiscoverGameDir(filepath.Join(darnerDir, "darner.exe"), env); dir != "" || exe != "" {
		t.Fatalf("missing game must return empty, got %q %q", dir, exe)
	}
}

func TestGameDirWithDataIsNotIndependent(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	gameDir := filepath.Join(tmp, "Game")
	exe := filepath.Join(gameDir, "darner.exe")
	writeFile(t, exe, "")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	mkdir(t, filepath.Join(gameDir, "data"))

	if hasIndependentLayout(gameDir) {
		t.Fatal("game directory with data\\ must not look like an independent Darner folder")
	}
	env := Env{"LOCALAPPDATA": local}
	paths := DiscoverPaths(env, LauncherConfig{DarnerExe: exe})
	if paths.IndependentDir != "" {
		t.Errorf("DiscoverPaths misjudged game dir as independent: %q", paths.IndependentDir)
	}
	if paths.Home != filepath.Join(local, "darner") {
		t.Errorf("home = %q, want default under LOCALAPPDATA", paths.Home)
	}
	if paths.GameDir != gameDir || paths.GameExe != filepath.Join(gameDir, GameExeName) {
		t.Errorf("game = %q %q", paths.GameDir, paths.GameExe)
	}

	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("DARNER_GAME_DIR", "")
	if _, ok := inferIndependentPaths(exe, ""); ok {
		t.Fatal("inferIndependentPaths misjudged a beside-game install as independent")
	}
}

func TestConfigLookupOrderExeDirVsLocalAppData(t *testing.T) {
	tmp := t.TempDir()
	exeDir := filepath.Join(tmp, "Darner")
	local := filepath.Join(tmp, "local")
	mkdir(t, exeDir)
	writeFile(t, filepath.Join(exeDir, DarnerExeName), "")
	env := Env{"LOCALAPPDATA": local}
	gameExeDir := filepath.Join(tmp, "GameExeDir")
	gameLocal := filepath.Join(tmp, "GameLocal")
	exeDirCfg := LauncherConfig{
		DarnerExe:      filepath.Join(exeDir, DarnerExeName),
		IndependentDir: exeDir,
		GameDir:        gameExeDir,
	}
	localCfg := LauncherConfig{
		DarnerExe: filepath.Join(exeDir, DarnerExeName),
		GameDir:   gameLocal,
	}
	if _, err := SaveConfig(env, exeDir, exeDirCfg); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveConfig(env, "", localCfg); err != nil {
		t.Fatal(err)
	}

	// Launcher beside darner.exe: exeDir config wins over a leftover legacy file.
	cfg, ok := loadLaunchConfigFor(env, exeDir, exeDir)
	if !ok || cfg.GameDir != gameExeDir {
		t.Errorf("beside-exe config = %+v ok=%v, want exeDir GameDir %q", cfg, ok, gameExeDir)
	}
	// Launcher elsewhere: LOCALAPPDATA config wins.
	cfg, ok = loadLaunchConfigFor(env, exeDir, filepath.Join(tmp, "Elsewhere"))
	if !ok || cfg.GameDir != gameLocal {
		t.Errorf("launcher-elsewhere config = %+v ok=%v, want LOCALAPPDATA GameDir %q", cfg, ok, gameLocal)
	}
	// A malformed LOCALAPPDATA config falls through to the exeDir config.
	writeFile(t, filepath.Join(local, "darner-dina", "config.json"), "{bad json")
	cfg, ok = loadLaunchConfigFor(env, exeDir, filepath.Join(tmp, "Elsewhere"))
	if !ok || cfg.GameDir != gameExeDir {
		t.Errorf("fallback after malformed local config = %+v ok=%v, want %q", cfg, ok, gameExeDir)
	}
	// Without a LOCALAPPDATA config the exeDir config is still found.
	if err := os.Remove(filepath.Join(local, "darner-dina", "config.json")); err != nil {
		t.Fatal(err)
	}
	cfg, ok = loadLaunchConfigFor(env, exeDir, filepath.Join(tmp, "Elsewhere"))
	if !ok || cfg.GameDir != gameExeDir {
		t.Errorf("exeDir fallback = %+v ok=%v, want %q", cfg, ok, gameExeDir)
	}
}

func TestLaunchRefusesUnknownGameDirOrMissingGameExe(t *testing.T) {
	tmp := t.TempDir()
	exeDir := filepath.Join(tmp, "Darner")
	exe := filepath.Join(exeDir, DarnerExeName)
	writeFile(t, exe, "")
	base := Paths{
		IndependentDir: exeDir,
		DarnerExe:      exe,
		DarnerDir:      exeDir,
		Home:           exeDir,
		DataDir:        filepath.Join(exeDir, "data"),
		CacheDir:       filepath.Join(exeDir, CacheInHomeName),
	}
	if _, err := LaunchGameWithPaths(base); err == nil || !strings.Contains(err.Error(), "未定位游戏目录") {
		t.Errorf("unknown GameDir error = %v, want clear refusal", err)
	}
	if _, err := LaunchPreloadWithPaths(base); err == nil || !strings.Contains(err.Error(), "未定位游戏目录") {
		t.Errorf("preload unknown GameDir error = %v, want clear refusal", err)
	}
	base.GameDir = filepath.Join(tmp, "Game")
	mkdir(t, base.GameDir)
	base.GameExe = joinPath(base.GameDir, GameExeName)
	if _, err := LaunchGameWithPaths(base); err == nil || !strings.Contains(err.Error(), GameExeName) {
		t.Errorf("missing game exe error = %v, want %s named", err, GameExeName)
	}
	if _, err := LaunchPreloadWithPaths(base); err == nil || !strings.Contains(err.Error(), GameExeName) {
		t.Errorf("preload missing game exe error = %v, want %s named", err, GameExeName)
	}
}

func TestLaunchGameEnvRefusesIndependentConfigWithEmptyGameDir(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	exeDir := filepath.Join(tmp, "Darner")
	exe := filepath.Join(exeDir, DarnerExeName)
	writeFile(t, exe, "")
	env := Env{"LOCALAPPDATA": local}
	if _, err := SaveConfig(env, exeDir, LauncherConfig{
		DarnerExe:      exe,
		IndependentDir: exeDir,
		GameDir:        "",
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("DARNER_GAME_DIR", "")
	if _, err := LaunchGameEnv(exe, nil); err == nil || !strings.Contains(err.Error(), "未定位游戏目录") {
		t.Fatalf("empty GameDir in independent config must refuse launch, got %v", err)
	}
}

func TestLaunchGameEnvNonIndependentInjectsGameDirAndRunArgs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell fake darner.exe is not runnable on Windows")
	}
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	exeDir := filepath.Join(tmp, "Darner")
	exe := filepath.Join(exeDir, DarnerExeName)
	marker := filepath.Join(tmp, "marker.txt")
	writeLaunchScript(t, exe, "printf '%s\\n' \"$DARNER_GAME_DIR\" \"$DARNER_DATA_DIR\" \"$DARNER_CACHE_DIR\" \"${DARNER_HOME_PICKED-unset}\" \"$DARNER_NO_MODS\" \"$*\" > '"+marker+"'\n")
	gameDir := filepath.Join(tmp, "Game")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	dataOverride := filepath.Join(tmp, "manual-data")
	cacheOverride := filepath.Join(tmp, "manual-cache")
	env := Env{"LOCALAPPDATA": local}
	if _, err := SaveConfig(env, "", LauncherConfig{
		DarnerExe: exe,
		GameDir:   gameDir,
		DataDir:   dataOverride,
		CacheDir:  cacheOverride,
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("DARNER_GAME_DIR", `C:\stale\game`)
	t.Setenv("DARNER_HOME_PICKED", "1")

	if _, err := LaunchGameEnv(exe, []string{"DARNER_NO_MODS=1"}); err != nil {
		t.Fatalf("LaunchGameEnv: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(waitMarker(t, marker)), "\n")
	if len(lines) < 6 {
		t.Fatalf("marker lines = %v", lines)
	}
	gameExe := filepath.Join(gameDir, GameExeName)
	want := []string{gameDir, dataOverride, cacheOverride, "unset", "1", "run " + gameExe + " --execute"}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line[%d] = %q, want %q", i, lines[i], w)
		}
	}
}

func TestLaunchGameEnvInjectsSelectedModsDirOverExtraEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell fake darner.exe is not runnable on Windows")
	}
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	exeDir := filepath.Join(tmp, "Darner")
	exe := filepath.Join(exeDir, DarnerExeName)
	marker := filepath.Join(tmp, "marker.txt")
	writeLaunchScript(t, exe, "printf '%s\\n' \"$DARNER_MODS_DIR\" \"$DARNER_NO_MODS\" \"$*\" > '"+marker+"'\n")
	gameDir := filepath.Join(tmp, "Game")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	modsDir := filepath.Join(tmp, "MyMods")
	env := Env{"LOCALAPPDATA": local}
	if _, err := SaveConfig(env, "", LauncherConfig{
		DarnerExe: exe,
		GameDir:   gameDir,
		ModsDir:   modsDir,
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("DARNER_MODS_DIR", `C:\stale\mods`)

	// extraEnv carries a stale DARNER_MODS_DIR; the selected folder must win.
	if _, err := LaunchGameEnv(exe, []string{"DARNER_MODS_DIR=C:\\stale\\extra", "DARNER_NO_MODS=1"}); err != nil {
		t.Fatalf("LaunchGameEnv: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(waitMarker(t, marker)), "\n")
	if len(lines) < 3 {
		t.Fatalf("marker lines = %v", lines)
	}
	if lines[0] != modsDir {
		t.Errorf("DARNER_MODS_DIR = %q, want selected %q", lines[0], modsDir)
	}
	if lines[1] != "1" {
		t.Errorf("DARNER_NO_MODS = %q, want 1", lines[1])
	}
	if want := "run " + filepath.Join(gameDir, GameExeName) + " --execute"; lines[2] != want {
		t.Errorf("args = %q, want %q", lines[2], want)
	}
}

func TestLaunchGameEnvIndependentInjectsSelectedModsDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell fake darner.exe is not runnable on Windows")
	}
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	target := filepath.Join(tmp, "Standalone")
	mkdir(t, target)
	exe := joinPath(target, DarnerExeName)
	marker := filepath.Join(tmp, "marker.txt")
	writeLaunchScript(t, exe, "printf '%s\\n' \"$DARNER_MODS_DIR\" \"$DARNER_HOME\" > '"+marker+"'\n")
	gameDir := filepath.Join(tmp, "Game")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	modsDir := filepath.Join(tmp, "MyMods")
	env := Env{"LOCALAPPDATA": local}
	if _, err := SaveConfig(env, "", LauncherConfig{
		DarnerExe:      exe,
		GameDir:        gameDir,
		IndependentDir: target,
		ModsDir:        modsDir,
	}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", local)
	if _, err := LaunchGameEnv(exe, nil); err != nil {
		t.Fatalf("LaunchGameEnv independent: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(waitMarker(t, marker)), "\n")
	if len(lines) < 2 {
		t.Fatalf("marker lines = %v", lines)
	}
	if lines[0] != modsDir || lines[1] != target {
		t.Errorf("independent env = %v, want mods=%q home=%q", lines, modsDir, target)
	}
}

func TestLaunchGameWithPathsIndependentInjectsEnvAndRunArgs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell fake darner.exe is not runnable on Windows")
	}
	tmp := t.TempDir()
	exeDir := filepath.Join(tmp, "Darner")
	exe := filepath.Join(exeDir, DarnerExeName)
	marker := filepath.Join(tmp, "marker.txt")
	writeLaunchScript(t, exe, "printf '%s\\n' \"$DARNER_HOME\" \"$DARNER_CACHE_DIR\" \"$DARNER_DATA_DIR\" \"$DARNER_GAME_DIR\" \"$*\" > '"+marker+"'\n")
	gameDir := filepath.Join(tmp, "Game")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	paths := Paths{
		IndependentDir: exeDir,
		DarnerExe:      exe,
		DarnerDir:      exeDir,
		Home:           exeDir,
		DataDir:        joinPath(exeDir, "data"),
		CacheDir:       joinPath(exeDir, CacheInHomeName),
		GameDir:        gameDir,
		GameExe:        joinPath(gameDir, GameExeName),
	}
	t.Setenv("DARNER_HOME_PICKED", "1")
	if _, err := LaunchGameWithPaths(paths); err != nil {
		t.Fatalf("LaunchGameWithPaths: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(waitMarker(t, marker)), "\n")
	if len(lines) < 5 {
		t.Fatalf("marker lines = %v", lines)
	}
	want := []string{exeDir, joinPath(exeDir, CacheInHomeName), joinPath(exeDir, "data"), gameDir, "run " + paths.GameExe + " --execute"}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("line[%d] = %q, want %q", i, lines[i], w)
		}
	}
}

func TestMatchingGameProcessInfosIgnoresSelfAndProbePID(t *testing.T) {
	darner := `C:\Games\Darner\darner.exe`
	native := `C:\Games\Darner\native\darner.exe`
	infos := []processInfo{
		{PID: 10, Path: darner}, // launcher itself
		{PID: 11, Path: darner}, // --version / read-only tool probe
		{PID: 12, Path: native},
		{PID: 13, Path: `C:\Games\Other\darner.exe`},
		{PID: 14, Path: `c:/games/darner/DARNER.EXE`},
	}
	release := ignoreProcessPID(11)
	got := matchingGameProcessInfos(infos, darner, 10)
	if len(got) != 2 {
		t.Fatalf("matches = %v, want game + native only", got)
	}
	release()
	if processPIDIgnored(11) {
		t.Error("ignored PID was not released")
	}
	got = matchingGameProcessInfos(infos, darner, 10)
	if len(got) != 3 {
		t.Errorf("after release matches = %v, want 3", got)
	}
}
