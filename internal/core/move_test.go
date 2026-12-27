package core

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func setupMoveFixture(t *testing.T) (Paths, string, string, string, string) {
	t.Helper()
	tmp := t.TempDir()
	local := filepath.Join(tmp, "Local")
	gameDir := filepath.Join(tmp, "Game")
	target := filepath.Join(tmp, "Standalone")
	mkdir(t, gameDir)

	// Game body files that must never be touched.
	writeFile(t, filepath.Join(gameDir, GameExeName), "game exe")
	writeFile(t, filepath.Join(gameDir, "MicrosoftGame.config"), "<Game><TitleId>ABCD1234</TitleId></Game>")
	writeFile(t, filepath.Join(gameDir, "game.dat"), "game data")
	writeFile(t, filepath.Join(gameDir, "GameContent", "level.pak"), "level")

	exe := filepath.Join(gameDir, "darner-v2026.12.24.04.exe")
	writeFile(t, exe, "darner binary")

	// Known Darner files beside darner.exe.
	writeFile(t, filepath.Join(gameDir, "D3D12", "D3D12Core.dll"), "d3d12")
	writeFile(t, filepath.Join(gameDir, "native", "darner.exe"), "native")
	writeFile(t, filepath.Join(gameDir, "dlss", "dlss.dll"), "dlss")
	writeFile(t, filepath.Join(gameDir, "streamline", "sl.dll"), "sl")
	writeFile(t, filepath.Join(gameDir, "nvidia-sdk", "Streamline", "bin", "x64", "sl.common.dll"), "nvsdk")
	writeFile(t, filepath.Join(gameDir, "amd-fidelityfx", "amd.dll"), "amd")
	writeFile(t, filepath.Join(gameDir, "xess", "libxess_fg.dll"), "xess")
	writeFile(t, filepath.Join(gameDir, "mods", "mod1.dll"), "mod")
	writeFile(t, filepath.Join(gameDir, "winmm.dll"), "winmm")
	writeFile(t, filepath.Join(gameDir, "nvngx_dlssnr.dll"), "dlss5")
	writeFile(t, filepath.Join(gameDir, "dlss5-compat", "nvngx_dlssnr.dll"), "dlss5compat")

	// Darner HOME (%LOCALAPPDATA%\darner).
	home := filepath.Join(local, "darner")
	writeFile(t, filepath.Join(home, "cache-next", "shaders", "a.bin"), strings.Repeat("c", 100))
	writeFile(t, filepath.Join(home, "data", "ABCD1234", "settings.ini"), "[picture]\n")
	writeFile(t, filepath.Join(home, "logs", "darner-play-1.log"), "log")
	writeFile(t, filepath.Join(home, "shader-replace", "x.hlsl"), "shader")
	writeFile(t, filepath.Join(home, "truekeys.ini"), "key=1")
	writeFile(t, filepath.Join(home, "folders.txt"), "DARNER_HOME=\n")

	env := Env{"LOCALAPPDATA": local}
	paths := DiscoverPaths(env, LauncherConfig{DarnerExe: exe, GameDir: gameDir})
	return paths, target, gameDir, local, exe
}

func TestScanMoveListsCandidatesAndExcludesGameFiles(t *testing.T) {
	paths, target, gameDir, local, exe := setupMoveFixture(t)
	plan, err := ScanMove(paths, target)
	if err != nil {
		t.Fatalf("ScanMove: %v", err)
	}
	if plan.TargetDir != target {
		t.Errorf("TargetDir = %q, want %q", plan.TargetDir, target)
	}
	if len(plan.Items) == 0 {
		t.Fatal("ScanMove returned no items")
	}
	byName := map[string]MoveItem{}
	var sum int64
	for _, it := range plan.Items {
		byName[basePath(it.Src)] = it
		sum += it.Bytes
		if it.Dst == "" || it.Src == "" || it.Kind == "" {
			t.Errorf("incomplete item: %+v", it)
		}
		if !isWithin(it.Dst, target) {
			t.Errorf("dst outside target: %+v", it)
		}
	}
	if plan.TotalBytes != sum {
		t.Errorf("TotalBytes = %d, want %d", plan.TotalBytes, sum)
	}
	// Exe is renamed to darner.exe.
	exeItem, ok := byName[basePath(exe)]
	if !ok {
		t.Fatalf("missing exe item; items=%+v", plan.Items)
	}
	if exeItem.Dst != joinPath(target, DarnerExeName) || exeItem.Kind != MoveKindExe || exeItem.Files != 1 {
		t.Errorf("exe item = %+v", exeItem)
	}
	// Exe-side candidates.
	for _, name := range []string{"D3D12", "native", "dlss", "streamline", "nvidia-sdk", "amd-fidelityfx", "xess", "mods", "winmm.dll", "nvngx_dlssnr.dll", "dlss5-compat"} {
		it, ok := byName[name]
		if !ok {
			t.Errorf("missing exe-side candidate %s", name)
			continue
		}
		if it.Dst != joinPath(target, name) {
			t.Errorf("%s dst = %q", name, it.Dst)
		}
		if it.Kind != name {
			t.Errorf("%s kind = %q, want %q", name, it.Kind, name)
		}
	}
	// HOME candidates, folders.txt stays put.
	homeNames := []string{"cache-next", "data", "logs", "shader-replace", "truekeys.ini"}
	for _, name := range homeNames {
		it, ok := byName[name]
		if !ok {
			t.Errorf("missing HOME candidate %s", name)
			continue
		}
		if it.Dst != joinPath(target, name) {
			t.Errorf("%s dst = %q", name, it.Dst)
		}
	}
	if _, ok := byName[FoldersFile]; ok {
		t.Error("folders.txt must not be a move candidate")
	}
	// Kind labels used by the UI for HOME dirs.
	if byName["cache-next"].Kind != "cache-next" || byName["data"].Kind != "data" || byName["logs"].Kind != "logs" {
		t.Errorf("home kinds: cache=%q data=%q logs=%q", byName["cache-next"].Kind, byName["data"].Kind, byName["logs"].Kind)
	}
	if byName["cache-next"].Files != 1 || byName["cache-next"].Bytes != 100 {
		t.Errorf("cache-next stats = %+v", byName["cache-next"])
	}
	// Game body files are never listed.
	for _, name := range []string{GameExeName, "game.dat", "GameContent", "MicrosoftGame.config"} {
		if _, ok := byName[name]; ok {
			t.Errorf("game body file listed as candidate: %s", name)
		}
	}
	// Renamed exe produces the nv-profile hint warning; no target conflicts yet.
	if len(plan.Warnings) != 1 || !strings.Contains(plan.Warnings[0], "nv-profile") || !strings.Contains(plan.Warnings[0], "管理员") {
		t.Errorf("warnings = %v", plan.Warnings)
	}
	// The scan is read-only.
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("ScanMove created target dir: %v", err)
	}
	if _, err := os.Stat(joinPath(local, "darner", "folders.txt")); err != nil {
		t.Errorf("folders.txt touched: %v", err)
	}
	_ = gameDir
}

func TestExecuteMoveMovesRenamesAndUpdatesConfig(t *testing.T) {
	paths, target, gameDir, local, exe := setupMoveFixture(t)
	cfg := LauncherConfig{DarnerExe: exe, GameDir: gameDir, OnboardingDone: true}
	if _, err := SaveConfig(paths.Env, "", cfg); err != nil {
		t.Fatal(err)
	}
	plan, err := ScanMove(paths, target)
	if err != nil {
		t.Fatal(err)
	}
	var lastDone, lastTotal int64
	var lastCurrent string
	calls := 0
	err = ExecuteMove(paths, plan, func(done, total int64, current string) {
		calls++
		lastDone, lastTotal, lastCurrent = done, total, current
		if done < 0 || done > total {
			t.Errorf("progress out of range: done=%d total=%d", done, total)
		}
		if current != "" {
			lastCurrent = current
		}
	})
	if err != nil {
		t.Fatalf("ExecuteMove: %v", err)
	}
	if calls == 0 || lastDone != lastTotal || lastTotal != plan.TotalBytes {
		t.Errorf("progress calls=%d done=%d total=%d planTotal=%d", calls, lastDone, lastTotal, plan.TotalBytes)
	}
	if lastCurrent == "" {
		t.Error("progress current was never set")
	}
	// Exe renamed and moved; old exe gone.
	if _, err := os.Stat(joinPath(target, DarnerExeName)); err != nil {
		t.Errorf("new darner.exe missing: %v", err)
	}
	if _, err := os.Stat(joinPath(target, basePath(exe))); !os.IsNotExist(err) {
		t.Errorf("versioned exe still exists at target: %v", err)
	}
	if _, err := os.Stat(exe); !os.IsNotExist(err) {
		t.Errorf("old exe still exists: %v", err)
	}
	// Exe-side and HOME files moved.
	for _, rel := range []string{
		filepath.Join("D3D12", "D3D12Core.dll"),
		filepath.Join("native", "darner.exe"),
		filepath.Join("mods", "mod1.dll"),
		"winmm.dll",
		"nvngx_dlssnr.dll",
		filepath.Join("dlss5-compat", "nvngx_dlssnr.dll"),
		filepath.Join("cache-next", "shaders", "a.bin"),
		filepath.Join("data", "ABCD1234", "settings.ini"),
		filepath.Join("logs", "darner-play-1.log"),
		filepath.Join("shader-replace", "x.hlsl"),
		"truekeys.ini",
	} {
		if _, err := os.Stat(filepath.Join(target, rel)); err != nil {
			t.Errorf("moved file missing %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(joinPath(target, FoldersFile)); !os.IsNotExist(err) {
		t.Errorf("folders.txt should not be moved to target: %v", err)
	}
	if _, err := os.Stat(joinPath(local, "darner", FoldersFile)); err != nil {
		t.Errorf("folders.txt should stay in LOCALAPPDATA: %v", err)
	}
	// Game body files untouched.
	for _, rel := range []string{GameExeName, "game.dat", "MicrosoftGame.config", filepath.Join("GameContent", "level.pak")} {
		if _, err := os.Stat(filepath.Join(gameDir, rel)); err != nil {
			t.Errorf("game file missing %s: %v", rel, err)
		}
	}
	// Move log written to target.
	logBytes, err := os.ReadFile(joinPath(target, MoveLogFileName))
	if err != nil {
		t.Fatalf("move log: %v", err)
	}
	logText := string(logBytes)
	if !strings.Contains(logText, "SUCCESS") || !strings.Contains(logText, "darner-v2026.12.24.04.exe") || !strings.Contains(logText, "cache-next") {
		t.Errorf("move log unexpected:\n%s", logText)
	}
	// Config updated to independent mode and DiscoverPaths follows it.
	saved, _, exists, err := LoadConfig(paths.Env, "")
	if err != nil || !exists {
		t.Fatalf("LoadConfig: exists=%v err=%v", exists, err)
	}
	if saved.IndependentDir != target || saved.DarnerExe != joinPath(target, DarnerExeName) {
		t.Errorf("saved config = %+v", saved)
	}
	newPaths := DiscoverPaths(paths.Env, saved)
	if newPaths.IndependentDir != target || newPaths.DarnerExe != joinPath(target, DarnerExeName) ||
		newPaths.DarnerDir != target || newPaths.Home != target ||
		newPaths.DataDir != joinPath(target, "data") || newPaths.CacheDir != joinPath(target, CacheInHomeName) {
		t.Errorf("independent paths = %+v", newPaths)
	}
	if newPaths.GameDir != gameDir || newPaths.GameExe != joinPath(gameDir, GameExeName) {
		t.Errorf("game paths changed: %+v", newPaths)
	}
	if newPaths.SettingsFile != joinPath(target, "data", "ABCD1234", SettingsFileName) {
		t.Errorf("settings file = %q", newPaths.SettingsFile)
	}
	// VerifyMove succeeds on the completed plan.
	if notes, err := VerifyMove(paths, plan); err != nil {
		t.Errorf("VerifyMove: %v (notes=%v)", err, notes)
	}
}

func TestExecuteMoveRollbackOnFailure(t *testing.T) {
	paths, target, gameDir, local, exe := setupMoveFixture(t)
	plan, err := ScanMove(paths, target)
	if err != nil {
		t.Fatal(err)
	}
	orig := moveCopyFile
	moveCopyFile = func(src, dst string, pr *moveProgress) error {
		if strings.Contains(filepath.ToSlash(dst), "/data/") {
			return errors.New("simulated disk full")
		}
		return orig(src, dst, pr)
	}
	defer func() { moveCopyFile = orig }()

	err = ExecuteMove(paths, plan, nil)
	if err == nil {
		t.Fatal("ExecuteMove succeeded despite injected failure")
	}
	if !strings.Contains(err.Error(), "simulated disk full") {
		t.Errorf("error = %v", err)
	}
	// Every source is restored with its original content.
	checks := map[string]string{
		exe: "darner binary",
		filepath.Join(gameDir, "D3D12", "D3D12Core.dll"):                   "d3d12",
		filepath.Join(gameDir, "mods", "mod1.dll"):                         "mod",
		filepath.Join(local, "darner", "cache-next", "shaders", "a.bin"):   strings.Repeat("c", 100),
		filepath.Join(local, "darner", "data", "ABCD1234", "settings.ini"): "[picture]\n",
	}
	for path, want := range checks {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("source not restored %s: %v", path, err)
			continue
		}
		if string(b) != want {
			t.Errorf("source content changed %s: got %q want %q", path, string(b), want)
		}
	}
	// No moved item left in target; only the log remains.
	for _, rel := range []string{DarnerExeName, "D3D12", "mods", "cache-next", "data"} {
		if _, err := os.Stat(joinPath(target, rel)); !os.IsNotExist(err) {
			t.Errorf("target leftover %s: %v", rel, err)
		}
	}
	logBytes, err := os.ReadFile(joinPath(target, MoveLogFileName))
	if err != nil {
		t.Fatalf("failure move log: %v", err)
	}
	logText := string(logBytes)
	if !strings.Contains(logText, "FAILED") || !strings.Contains(logText, "rollback") || !strings.Contains(logText, "simulated disk full") {
		t.Errorf("failure log unexpected:\n%s", logText)
	}
}

func TestScanMoveConflictWarningsAndExecuteRefusal(t *testing.T) {
	paths, target, _, _, exe := setupMoveFixture(t)
	// Existing destination conflict.
	writeFile(t, joinPath(target, "D3D12", "old.dll"), "old")
	plan, err := ScanMove(paths, target)
	if err != nil {
		t.Fatal(err)
	}
	foundConflict := false
	for _, w := range plan.Warnings {
		if strings.Contains(w, "目标已存在") && strings.Contains(w, "D3D12") {
			foundConflict = true
		}
	}
	if !foundConflict {
		t.Errorf("missing target conflict warning: %v", plan.Warnings)
	}
	if err := ExecuteMove(paths, plan, nil); err == nil {
		t.Fatal("ExecuteMove overwrote an existing target")
	}
	if _, err := os.Stat(exe); err != nil {
		t.Errorf("source exe moved despite conflict: %v", err)
	}
	if _, err := os.Stat(joinPath(target, DarnerExeName)); !os.IsNotExist(err) {
		t.Errorf("target darner.exe created despite conflict: %v", err)
	}
	if _, err := os.Stat(joinPath(target, "D3D12", "old.dll")); err != nil {
		t.Errorf("existing target file changed: %v", err)
	}

	// Two sources mapping to the same destination (exe-side and HOME mods).
	paths2, target2, _, _, _ := setupMoveFixture(t)
	writeFile(t, joinPath(paths2.Home, "mods", "home-mod.dll"), "home mod")
	plan2, err := ScanMove(paths2, target2)
	if err != nil {
		t.Fatal(err)
	}
	foundDup := false
	for _, w := range plan2.Warnings {
		if strings.Contains(w, "目标冲突") && strings.Contains(w, "mods") {
			foundDup = true
		}
	}
	if !foundDup {
		t.Errorf("missing duplicate destination warning: %v", plan2.Warnings)
	}
	if err := ExecuteMove(paths2, plan2, nil); err == nil {
		t.Fatal("ExecuteMove accepted duplicate destinations")
	}
}

func TestScanMoveRunningGameAndSystemEnvWarnings(t *testing.T) {
	paths, target, _, _, _ := setupMoveFixture(t)
	origRunning := gameRunningCheck
	origEnv := systemEnvScan
	gameRunningCheck = func(string) (bool, []string) { return true, []string{`C:\Game\darner.exe`} }
	systemEnvScan = func() []systemEnvOverride {
		return []systemEnvOverride{{Scope: `HKCU\Environment`, Name: "DARNER_HOME", Value: `C:\Users\user\AppData\Local\darner`}}
	}
	defer func() {
		gameRunningCheck = origRunning
		systemEnvScan = origEnv
	}()
	plan, err := ScanMove(paths, target)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(plan.Warnings, "\n")
	if !strings.Contains(joined, "正在运行") {
		t.Errorf("missing running warning: %v", plan.Warnings)
	}
	if !strings.Contains(joined, "系统环境变量") || !strings.Contains(joined, "DARNER_HOME") {
		t.Errorf("missing system env warning: %v", plan.Warnings)
	}
	if err := ExecuteMove(paths, plan, nil); err == nil || !strings.Contains(err.Error(), "正在运行") {
		t.Errorf("ExecuteMove running error = %v", err)
	}
}

func TestExecuteMoveNeverTouchesGameBody(t *testing.T) {
	paths, target, gameDir, _, _ := setupMoveFixture(t)
	gameExe := filepath.Join(gameDir, GameExeName)
	plan := MovePlan{
		TargetDir: target,
		Items: []MoveItem{{
			Src: gameExe, Dst: joinPath(target, GameExeName), Kind: "file", Bytes: 8, Files: 1,
		}},
	}
	err := ExecuteMove(paths, plan, nil)
	if err == nil || !strings.Contains(err.Error(), "拒绝移动") {
		t.Fatalf("ExecuteMove game body error = %v", err)
	}
	if _, err := os.Stat(gameExe); err != nil {
		t.Errorf("game exe touched: %v", err)
	}
	if _, err := os.Stat(joinPath(target, GameExeName)); !os.IsNotExist(err) {
		t.Errorf("game exe copied to target: %v", err)
	}
}

func TestLaunchEnvInjectsIndependentDirAndStripsPicked(t *testing.T) {
	t.Setenv("DARNER_HOME", `C:\old\home`)
	t.Setenv("DARNER_HOME_PICKED", "1")
	t.Setenv("DARNER_CACHE_DIR", `C:\old\cache`)
	t.Setenv("DARNER_CACHE_DIR_PICKED", "1")
	t.Setenv("DARNER_DATA_DIR", `C:\old\data`)
	t.Setenv("DARNER_DATA_DIR_PICKED", "1")
	t.Setenv("DARNER_GAME_DIR", `C:\old\game`)

	target := filepath.Join(t.TempDir(), "Standalone")
	gameDir := filepath.Join(t.TempDir(), "Game")
	paths := Paths{
		IndependentDir: target,
		DarnerExe:      joinPath(target, DarnerExeName),
		DarnerDir:      target,
		Home:           target,
		DataDir:        joinPath(target, "data"),
		CacheDir:       joinPath(target, CacheInHomeName),
		GameDir:        gameDir,
	}
	envs := LaunchEnv(paths)
	values := map[string]string{}
	counts := map[string]int{}
	for _, kv := range envs {
		i := strings.IndexByte(kv, '=')
		if i <= 0 {
			continue
		}
		k := strings.ToUpper(kv[:i])
		counts[k]++
		values[k] = kv[i+1:]
	}
	want := map[string]string{
		"DARNER_HOME":      target,
		"DARNER_CACHE_DIR": joinPath(target, CacheInHomeName),
		"DARNER_DATA_DIR":  joinPath(target, "data"),
		"DARNER_GAME_DIR":  gameDir,
	}
	for k, v := range want {
		if values[k] != v {
			t.Errorf("%s = %q, want %q", k, values[k], v)
		}
		if counts[k] != 1 {
			t.Errorf("%s appears %d times, want 1", k, counts[k])
		}
	}
	for _, picked := range []string{"DARNER_HOME_PICKED", "DARNER_CACHE_DIR_PICKED", "DARNER_DATA_DIR_PICKED"} {
		if _, ok := values[picked]; ok {
			t.Errorf("LaunchEnv must not set %s", picked)
		}
	}
	// Non-independent mode returns os.Environ unchanged.
	plain := LaunchEnv(Paths{})
	plainVals := map[string]string{}
	for _, kv := range plain {
		if i := strings.IndexByte(kv, '='); i > 0 {
			plainVals[strings.ToUpper(kv[:i])] = kv[i+1:]
		}
	}
	if plainVals["DARNER_HOME"] != `C:\old\home` {
		t.Errorf("non-independent LaunchEnv changed DARNER_HOME: %q", plainVals["DARNER_HOME"])
	}
}

func TestDiscoverPathsIndependentConfigIgnoresStaleOverrides(t *testing.T) {
	_, target, gameDir, _, exe := setupMoveFixture(t)
	cfg := LauncherConfig{
		DarnerExe:      exe,
		GameDir:        gameDir,
		DataDir:        filepath.Join(t.TempDir(), "old-data"),
		CacheDir:       filepath.Join(t.TempDir(), "old-cache"),
		IndependentDir: target,
	}
	paths := DiscoverPaths(Env{"LOCALAPPDATA": filepath.Join(t.TempDir(), "Local")}, cfg)
	if paths.IndependentDir != target || paths.DarnerExe != joinPath(target, DarnerExeName) || paths.DarnerDir != target {
		t.Errorf("independent darner paths = %+v", paths)
	}
	if paths.Home != target || paths.DataDir != joinPath(target, "data") || paths.CacheDir != joinPath(target, CacheInHomeName) {
		t.Errorf("independent home/data/cache = %q %q %q", paths.Home, paths.DataDir, paths.CacheDir)
	}
	if paths.GameDir != gameDir || paths.GameExe != joinPath(gameDir, GameExeName) {
		t.Errorf("game paths = %q %q", paths.GameDir, paths.GameExe)
	}
	if paths.SettingsFile != joinPath(target, "data", "ABCD1234", SettingsFileName) {
		t.Errorf("settings = %q", paths.SettingsFile)
	}
	// Independent dir inside the game dir is rejected as target.
	if _, err := ScanMove(paths, filepath.Join(gameDir, "Inside")); err == nil {
		t.Error("ScanMove accepted a target inside the game directory")
	}
}

func TestToolsAndLaunchInjectLaunchEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell fake darner.exe is not runnable on Windows")
	}
	target := t.TempDir()
	gameDir := t.TempDir()
	marker := filepath.Join(target, "launch-env.txt")
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = \"preload\" ]; then\n" +
		"  printf '%s\\n' \"$DARNER_HOME\" \"$DARNER_CACHE_DIR\" \"$DARNER_DATA_DIR\" \"$DARNER_GAME_DIR\" \"$@\" > '" + marker + "'\n" +
		"  exit 0\n" +
		"fi\n" +
		"printf '%s\\n' \"$DARNER_HOME\" \"$DARNER_CACHE_DIR\" \"$DARNER_DATA_DIR\" \"$DARNER_GAME_DIR\"\n"
	exe := filepath.Join(target, DarnerExeName)
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	paths := Paths{
		IndependentDir: target,
		DarnerExe:      exe,
		DarnerDir:      target,
		Home:           target,
		DataDir:        joinPath(target, "data"),
		CacheDir:       joinPath(target, CacheInHomeName),
		GameDir:        gameDir,
		GameExe:        joinPath(gameDir, GameExeName),
	}
	writeFile(t, paths.GameExe, "")
	var lines []string
	if err := RunDarnerTool(paths, ToolZipLogs, func(line string) { lines = append(lines, line) }); err != nil {
		t.Fatalf("RunDarnerTool: %v", err)
	}
	if len(lines) < 4 {
		t.Fatalf("tool env lines = %v", lines)
	}
	want := []string{target, joinPath(target, CacheInHomeName), joinPath(target, "data"), gameDir}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("tool env[%d] = %q, want %q", i, lines[i], w)
		}
	}
	if _, err := LaunchPreloadWithPaths(paths); err != nil {
		t.Fatalf("LaunchPreloadWithPaths: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	var data []byte
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(marker)
		if err == nil && len(b) > 0 {
			data = b
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(data) == 0 {
		t.Fatal("launch env marker was not written")
	}
	launchLines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(launchLines) < 6 {
		t.Fatalf("launch lines = %v", launchLines)
	}
	for i, w := range want {
		if launchLines[i] != w {
			t.Errorf("launch env[%d] = %q, want %q", i, launchLines[i], w)
		}
	}
	if launchLines[4] != "preload" || launchLines[5] != paths.GameExe {
		t.Errorf("launch args = %v, want preload %s", launchLines[4:], paths.GameExe)
	}
}

func TestNVProfileHintAndEnvInjectedCheck(t *testing.T) {
	if hint := nvProfileHint("darner.exe: profile \"Darner (shader heap)\", matched application \"darner.exe\", shader heap 2048 MiB"); hint != "" {
		t.Errorf("normal nv-profile output produced hint: %q", hint)
	}
	for _, out := range []string{
		"darner.exe: in no profile, shader heap not set (the driver's 512 MiB); lookup \"C:\\\\old\\\\darner.exe\"",
		"the driver uses a profile made for this path ... not the one found by name",
		"INVALID_USER_PRIVILEGE",
		"run this from an administrator prompt",
	} {
		hint := nvProfileHint(out)
		if !strings.Contains(hint, "管理员") || !strings.Contains(hint, "--mb 2048") {
			t.Errorf("nvProfileHint(%q) = %q", out, hint)
		}
	}

	if runtime.GOOS == "windows" {
		t.Skip("Unix shell fake darner.exe is not runnable on Windows")
	}
	target := t.TempDir()
	marker := filepath.Join(target, "nv-env.txt")
	script := "#!/bin/sh\n" +
		"printf '%s' \"$DARNER_HOME\" > '" + marker + "'\n" +
		"echo \"darner.exe: in no profile, shader heap not set (driver 512 MiB); lookup C:\\\\old\\\\darner.exe\"\n"
	exe := filepath.Join(target, DarnerExeName)
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	gameDir := t.TempDir()
	paths := Paths{
		IndependentDir: target,
		DarnerExe:      exe,
		DarnerDir:      target,
		Home:           target,
		DataDir:        joinPath(target, "data"),
		CacheDir:       joinPath(target, CacheInHomeName),
		GameDir:        gameDir,
		GameExe:        joinPath(gameDir, GameExeName),
	}
	notes := nvProfileCheck(paths)
	joined := strings.Join(notes, "\n")
	if !strings.Contains(joined, "管理员") || !strings.Contains(joined, "--mb 2048") {
		t.Errorf("nvProfileCheck notes = %v", notes)
	}
	b, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("nv-profile check did not run with env: %v", err)
	}
	if string(b) != target {
		t.Errorf("nv-profile DARNER_HOME = %q, want %q", string(b), target)
	}
	// VerifyMove reports the same mismatch hint without failing.
	oldSrc := filepath.Join(t.TempDir(), "darner-old.exe")
	plan := MovePlan{
		TargetDir: target,
		Items: []MoveItem{{
			Src: oldSrc, Dst: exe, Kind: MoveKindExe,
		}},
	}
	vnotes, err := VerifyMove(Paths{GameDir: gameDir, GameExe: joinPath(gameDir, GameExeName)}, plan)
	if err != nil {
		t.Errorf("VerifyMove: %v", err)
	}
	if !strings.Contains(strings.Join(vnotes, "\n"), "--mb 2048") {
		t.Errorf("VerifyMove notes = %v", vnotes)
	}
}

func TestLegacyLaunchInjectsIndependentEnvFromConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell fake darner.exe is not runnable on Windows")
	}
	local := t.TempDir()
	t.Setenv("LOCALAPPDATA", local)
	target := filepath.Join(t.TempDir(), "Standalone")
	mkdir(t, target)
	gameDir := t.TempDir()
	gameExe := joinPath(gameDir, GameExeName)
	writeFile(t, gameExe, "")
	marker := filepath.Join(target, "legacy-launch.txt")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$DARNER_HOME\" \"$DARNER_CACHE_DIR\" \"$DARNER_DATA_DIR\" \"$DARNER_GAME_DIR\" \"$@\" > '" + marker + "'\n"
	exe := joinPath(target, DarnerExeName)
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := LauncherConfig{
		DarnerExe:      exe,
		GameDir:        gameDir,
		IndependentDir: target,
	}
	if _, err := SaveConfig(Env{"LOCALAPPDATA": local}, "", cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := LaunchPreload(exe, gameExe); err != nil {
		t.Fatalf("LaunchPreload: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	var data []byte
	for time.Now().Before(deadline) {
		b, err := os.ReadFile(marker)
		if err == nil && len(b) > 0 {
			data = b
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(data) == 0 {
		t.Fatal("legacy LaunchPreload did not run")
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	want := []string{target, joinPath(target, CacheInHomeName), joinPath(target, "data"), gameDir}
	if len(lines) < 6 {
		t.Fatalf("lines = %v", lines)
	}
	for i, w := range want {
		if lines[i] != w {
			t.Errorf("legacy env[%d] = %q, want %q", i, lines[i], w)
		}
	}
	if lines[4] != "preload" || lines[5] != gameExe {
		t.Errorf("legacy args = %v", lines[4:])
	}
}
