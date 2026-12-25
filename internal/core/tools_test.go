package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeFakeDarnerTool(t *testing.T, body string) Paths {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell fake darner.exe is not runnable on Windows")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "darner.exe")
	script := "#!/bin/sh\n" + body
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	gameDir := filepath.Join(dir, "Game")
	mkdir(t, gameDir)
	if err := os.WriteFile(filepath.Join(gameDir, GameExeName), []byte("game"), 0o644); err != nil {
		t.Fatal(err)
	}
	return Paths{
		DarnerExe: exe,
		DarnerDir: dir,
		GameDir:   gameDir,
		GameExe:   filepath.Join(gameDir, GameExeName),
	}
}

func TestRunDarnerToolStreamsBeforeExitAndCancels(t *testing.T) {
	paths := writeFakeDarnerTool(t, "echo \"first\"\nexec sleep 30\n")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	lines := make(chan string, 4)
	errc := make(chan error, 1)
	go func() {
		errc <- RunDarnerToolContext(ctx, paths, ToolPreload, func(line string) {
			lines <- line
		})
	}()

	select {
	case got := <-lines:
		if got != "first" {
			t.Fatalf("first streamed line = %q, want %q", got, "first")
		}
	case <-time.After(1500 * time.Millisecond):
		t.Fatal("first line was not delivered while the process was still running")
	}
	select {
	case err := <-errc:
		t.Fatalf("tool returned before cancellation: %v", err)
	default:
	}

	start := time.Now()
	cancel()
	select {
	case err := <-errc:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel error = %v, want context.Canceled", err)
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Fatalf("cancellation took %v", elapsed)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancelled tool did not return")
	}
}

func TestRunDarnerToolCancelsFromCallback(t *testing.T) {
	paths := writeFakeDarnerTool(t, "echo one\necho two >&2\nexec sleep 30\n")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var lines []string
	err := RunDarnerToolContext(ctx, paths, ToolClearShaders, func(line string) {
		lines = append(lines, line)
		if len(lines) >= 2 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if len(lines) != 2 || lines[0] != "one" || lines[1] != "two" {
		t.Fatalf("streamed lines = %v, want [one two]", lines)
	}
}

func TestRunDarnerToolMergesStdoutStderrAndUnterminatedLine(t *testing.T) {
	paths := writeFakeDarnerTool(t, "echo \"out-line\"\necho \"err-line\" >&2\nprintf \"tail-line\"\n")
	var lines []string
	if err := RunDarnerTool(paths, ToolPreload, func(line string) {
		lines = append(lines, line)
	}); err != nil {
		t.Fatalf("RunDarnerTool: %v", err)
	}
	want := []string{"out-line", "err-line", "tail-line"}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("lines = %v, want %v", lines, want)
	}
}

func TestRunDarnerToolArgsAndWorkingDir(t *testing.T) {
	paths := writeFakeDarnerTool(t, "echo \"cwd=$(pwd)\"\necho \"argv=$*\"\n")
	gameExe := paths.GameExe
	cases := []struct {
		name string
		tool string
		game string
		argv string
	}{
		{name: "preload with game", tool: ToolPreload, game: gameExe, argv: "preload " + gameExe},
		{name: "clear-shaders with game", tool: ToolClearShaders, game: gameExe, argv: "clear-shaders " + gameExe},
		{name: "clear-shaders without game", tool: ToolClearShaders, game: "", argv: "clear-shaders"},
		{name: "zip-logs", tool: ToolZipLogs, game: gameExe, argv: "zip-logs"},
		{name: "nv-profile", tool: ToolNVProfile, game: gameExe, argv: "nv-profile"},
	}
	wantCwd := paths.DarnerDir
	if resolved, err := filepath.EvalSymlinks(wantCwd); err == nil {
		wantCwd = resolved
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := paths
			p.GameExe = tc.game
			var lines []string
			if err := RunDarnerTool(p, tc.tool, func(line string) {
				lines = append(lines, line)
			}); err != nil {
				t.Fatalf("RunDarnerTool(%s): %v", tc.tool, err)
			}
			if len(lines) != 2 || !strings.HasPrefix(lines[0], "cwd=") || !strings.HasPrefix(lines[1], "argv=") {
				t.Fatalf("unexpected output: %v", lines)
			}
			gotCwd := strings.TrimPrefix(lines[0], "cwd=")
			if resolved, err := filepath.EvalSymlinks(gotCwd); err == nil {
				gotCwd = resolved
			}
			if gotCwd != wantCwd {
				t.Errorf("cwd = %q, want %q", gotCwd, wantCwd)
			}
			if gotArgv := strings.TrimPrefix(lines[1], "argv="); gotArgv != tc.argv {
				t.Errorf("argv = %q, want %q", gotArgv, tc.argv)
			}
		})
	}
}

func TestRunDarnerToolInjectsSelectedModsDir(t *testing.T) {
	paths := writeFakeDarnerTool(t, "echo \"mods=$DARNER_MODS_DIR\"\n")
	modsDir := filepath.Join(t.TempDir(), "SelectedMods")
	paths.ModsDirOverride = modsDir
	var lines []string
	if err := RunDarnerTool(paths, ToolPreload, func(line string) {
		lines = append(lines, line)
	}); err != nil {
		t.Fatalf("RunDarnerTool: %v", err)
	}
	if len(lines) != 1 || lines[0] != "mods="+modsDir {
		t.Errorf("tool env lines = %v, want [mods=%s]", lines, modsDir)
	}
}

func TestRunDarnerToolCancelBeforeStartDoesNotSpawn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell fake darner.exe is not runnable on Windows")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "darner.exe")
	marker := filepath.Join(dir, "started")
	script := "#!/bin/sh\necho ran > '" + marker + "'\n"
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	err := RunDarnerToolContext(ctx, Paths{DarnerExe: exe, DarnerDir: dir}, ToolPreload, func(string) {
		called = true
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if called {
		t.Fatal("onLine called for a cancelled run")
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("darner.exe was started despite a cancelled context")
	}
}

func TestRunDarnerToolUsesVersionedExePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell fake darner.exe is not runnable on Windows")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "darner-v2026.12.24.04.exe")
	script := "#!/bin/sh\necho \"cwd=$(pwd)\"\necho \"argv=$*\"\n"
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	gameDir := filepath.Join(dir, "Game")
	mkdir(t, gameDir)
	if err := os.WriteFile(filepath.Join(gameDir, GameExeName), []byte("game"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths := Paths{
		DarnerExe: exe,
		DarnerDir: dir,
		GameDir:   gameDir,
		GameExe:   filepath.Join(gameDir, GameExeName),
	}
	var lines []string
	if err := RunDarnerTool(paths, ToolPreload, func(line string) {
		lines = append(lines, line)
	}); err != nil {
		t.Fatalf("RunDarnerTool with versioned exe: %v", err)
	}
	if len(lines) != 2 {
		t.Fatalf("unexpected output: %v", lines)
	}
	gotCwd := strings.TrimPrefix(lines[0], "cwd=")
	wantCwd := dir
	if resolved, err := filepath.EvalSymlinks(gotCwd); err == nil {
		gotCwd = resolved
	}
	if resolved, err := filepath.EvalSymlinks(wantCwd); err == nil {
		wantCwd = resolved
	}
	if gotCwd != wantCwd {
		t.Errorf("cwd = %q, want %q", gotCwd, wantCwd)
	}
	if got := strings.TrimPrefix(lines[1], "argv="); got != "preload "+paths.GameExe {
		t.Errorf("argv = %q, want %q", got, "preload "+paths.GameExe)
	}
}

func TestRunDarnerToolUnknownConfigAndMissingExe(t *testing.T) {
	missing := Paths{DarnerExe: filepath.Join(t.TempDir(), "missing-darner.exe")}
	for _, tool := range []string{"", "bogus", "get-dlss", "get-fsr"} {
		err := RunDarnerTool(missing, tool, nil)
		if err == nil || !strings.Contains(err.Error(), "未知工具") {
			t.Errorf("tool %q error = %v, want unknown-tool error", tool, err)
		}
	}
	if err := RunDarnerTool(missing, "config", nil); err == nil ||
		!strings.Contains(err.Error(), "config") || !strings.Contains(err.Error(), "迁移") {
		t.Errorf("config error = %v, want refusal mentioning migration", err)
	}
	if err := RunDarnerTool(Paths{}, ToolPreload, nil); err == nil ||
		!strings.Contains(err.Error(), "未定位 darner.exe") {
		t.Errorf("empty exe error = %v", err)
	}
	if err := RunDarnerTool(missing, ToolPreload, nil); err == nil ||
		!strings.Contains(err.Error(), "无法读取") {
		t.Errorf("missing exe error = %v", err)
	}
	dir := t.TempDir()
	if err := RunDarnerTool(Paths{DarnerExe: dir, DarnerDir: filepath.Dir(dir)}, ToolPreload, nil); err == nil ||
		!strings.Contains(err.Error(), "目录") {
		t.Errorf("directory exe error = %v", err)
	}

	if runtime.GOOS == "windows" {
		return
	}
	scriptDir := t.TempDir()
	exe := filepath.Join(scriptDir, "darner.exe")
	marker := filepath.Join(scriptDir, "started")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\necho ran > '"+marker+"'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	p := Paths{DarnerExe: exe, DarnerDir: scriptDir}
	if err := RunDarnerTool(p, "config", nil); err == nil {
		t.Fatal("config was accepted")
	}
	if err := RunDarnerTool(p, "bogus", nil); err == nil {
		t.Fatal("bogus tool was accepted")
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("refused tool still executed darner.exe")
	}
}

func TestRunDarnerToolNonZeroExitStillStreamsOutput(t *testing.T) {
	paths := writeFakeDarnerTool(t, "echo \"before fail\"\necho \"err detail\" >&2\nexit 7\n")
	var lines []string
	err := RunDarnerTool(paths, ToolPreload, func(line string) {
		lines = append(lines, line)
	})
	if err == nil {
		t.Fatal("non-zero exit returned nil error")
	}
	if !strings.Contains(err.Error(), "7") {
		t.Errorf("error = %v, want exit code 7", err)
	}
	if len(lines) != 2 || lines[0] != "before fail" || lines[1] != "err detail" {
		t.Errorf("lines = %v, want both stdout and stderr lines", lines)
	}
}

func writeToolLog(t *testing.T, path, content string, modTime time.Time) string {
	t.Helper()
	mkdir(t, filepath.Dir(path))
	writeFile(t, path, content)
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
	return path
}

func TestLatestLogAndLogDir(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	game := filepath.Join(root, "game")
	local := filepath.Join(root, "local")
	homeLogs := filepath.Join(home, "logs")
	gameLogs := filepath.Join(game, "logs")
	mkdir(t, homeLogs)
	mkdir(t, gameLogs)
	now := time.Now().Truncate(time.Second)

	oldLog := writeToolLog(t, filepath.Join(homeLogs, "darner-play-20261224-100000-1.log"), "old", now.Add(-2*time.Hour))
	newLog := writeToolLog(t, filepath.Join(homeLogs, "darner-play-20261224-110000-2.log"), "new", now.Add(-1*time.Hour))
	// Companion native logs and unrelated files are never the main play log.
	writeToolLog(t, filepath.Join(homeLogs, "darner-play-20261224-120000-3-native.log"), "native", now)
	writeToolLog(t, filepath.Join(homeLogs, "darner-play-20261224-120000-3-native-pipelines.log"), "pipes", now)
	writeToolLog(t, filepath.Join(homeLogs, "other.log"), "other", now)

	paths := Paths{
		Home:         home,
		DarnerExe:    filepath.Join(game, "darner.exe"),
		DarnerDir:    game,
		LocalAppData: local,
	}
	got, ok := LatestLog(paths)
	if !ok || got != newLog {
		t.Fatalf("LatestLog = (%q, %v), want (%q, true)", got, ok, newLog)
	}
	if oldLog == newLog {
		t.Fatal("test setup: logs must differ")
	}
	if dir := LogDir(paths); dir != homeLogs {
		t.Fatalf("LogDir = %q, want %q", dir, homeLogs)
	}

	// A newer main play log beside darner.exe wins over home\logs.
	gameNew := writeToolLog(t, filepath.Join(gameLogs, "darner-play-20261224-130000-4.log"), "game", now.Add(time.Minute))
	if got, ok := LatestLog(paths); !ok || got != gameNew {
		t.Fatalf("LatestLog = (%q, %v), want (%q, true)", got, ok, gameNew)
	}
	if dir := LogDir(paths); dir != gameLogs {
		t.Fatalf("LogDir = %q, want %q", dir, gameLogs)
	}

	// play.log follows logdetect's accepted main-log names too.
	playLog := writeToolLog(t, filepath.Join(homeLogs, "play.log"), "play", now.Add(2*time.Minute))
	if got, ok := LatestLog(paths); !ok || got != playLog {
		t.Fatalf("LatestLog with play.log = (%q, %v), want (%q, true)", got, ok, playLog)
	}

	// No logs but home\logs exists: still that folder, ok=false.
	emptyHome := filepath.Join(root, "empty-home")
	mkdir(t, filepath.Join(emptyHome, "logs"))
	emptyGame := filepath.Join(root, "empty-game")
	mkdir(t, emptyGame)
	pEmpty := Paths{
		Home:         emptyHome,
		DarnerExe:    filepath.Join(emptyGame, "darner.exe"),
		DarnerDir:    emptyGame,
		LocalAppData: local,
	}
	if got, ok := LatestLog(pEmpty); ok || got != "" {
		t.Fatalf("LatestLog without logs = (%q, %v), want (\"\", false)", got, ok)
	}
	if dir := LogDir(pEmpty); dir != filepath.Join(emptyHome, "logs") {
		t.Fatalf("LogDir without logs = %q", dir)
	}

	// No home logs folder, but logs beside darner.exe exist.
	exeOnlyHome := filepath.Join(root, "exe-only-home")
	exeOnlyDir := filepath.Join(root, "exe-only")
	exeLogs := filepath.Join(exeOnlyDir, "logs")
	mkdir(t, exeLogs)
	pExeOnly := Paths{
		Home:         exeOnlyHome,
		DarnerExe:    filepath.Join(exeOnlyDir, "darner.exe"),
		DarnerDir:    exeOnlyDir,
		LocalAppData: local,
	}
	if got, ok := LatestLog(pExeOnly); ok || got != "" {
		t.Fatalf("LatestLog exe-only = (%q, %v)", got, ok)
	}
	if dir := LogDir(pExeOnly); dir != exeLogs {
		t.Fatalf("LogDir exe-only = %q, want %q", dir, exeLogs)
	}

	// Nothing exists yet: the primary expected log directory is returned.
	freshHome := filepath.Join(root, "fresh-home")
	pFresh := Paths{
		Home:         freshHome,
		DarnerExe:    filepath.Join(root, "fresh-game", "darner.exe"),
		DarnerDir:    filepath.Join(root, "fresh-game"),
		LocalAppData: local,
	}
	if dir := LogDir(pFresh); dir != filepath.Join(freshHome, "logs") {
		t.Fatalf("LogDir fresh = %q", dir)
	}
}

func TestOpenFolderValidation(t *testing.T) {
	if err := OpenFolder(""); err == nil {
		t.Fatal("empty path accepted")
	}
	if err := OpenFolder("   "); err == nil {
		t.Fatal("blank path accepted")
	}
	root := t.TempDir()
	missing := filepath.Join(root, "missing")
	if err := OpenFolder(missing); err == nil {
		t.Fatal("missing directory accepted")
	}
	file := filepath.Join(root, "file.txt")
	writeFile(t, file, "x")
	if err := OpenFolder(file); err == nil {
		t.Fatal("file path accepted")
	}
	if runtime.GOOS != "windows" {
		err := OpenFolder(root)
		if err == nil || !strings.Contains(err.Error(), "Windows") {
			t.Fatalf("non-Windows OpenFolder error = %v, want unsupported-platform error", err)
		}
	}
}

func TestToolResultContract(t *testing.T) {
	r := ToolResult{Output: "line"}
	if r.Output != "line" {
		t.Fatalf("ToolResult.Output = %q", r.Output)
	}
}
