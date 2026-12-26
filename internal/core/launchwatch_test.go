package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPreflightLaunchFlagsStaleAndRiskyPaths(t *testing.T) {
	root := t.TempDir()
	darnerDir := filepath.Join(root, "中文目录")
	gameDir := filepath.Join(root, "game")
	for _, d := range []string{darnerDir, gameDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	darnerExe := filepath.Join(darnerDir, "darner.exe")
	gameExe := filepath.Join(gameDir, GameExeName)
	if err := os.WriteFile(darnerExe, []byte("tiny"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gameExe, make([]byte, 2<<20), 0o644); err != nil {
		t.Fatal(err)
	}
	p := Paths{
		DarnerExe: darnerExe, DarnerDir: darnerDir,
		GameDir: gameDir, GameExe: gameExe,
		Home: filepath.Join(root, "home"), DataDir: filepath.Join(root, "home", "data"),
		CacheDir:   filepath.Join(root, "home", "cache-next"),
		PickedHome: filepath.Join(root, "deleted-home"),
	}
	env := Env{"DARNER_CACHE_DIR": filepath.Join(root, "deleted-cache")}
	items := PreflightLaunch(p, env)
	keys := map[string]CheckStatus{}
	for _, it := range items {
		keys[it.Key] = it.Status
	}
	for key, want := range map[string]CheckStatus{
		"darner-size":          CheckBad,
		"picked-home":          CheckWarn,
		"env-darner_cache_dir": CheckWarn,
		"nonascii-Darner 目录":   CheckWarn,
	} {
		if keys[key] != want {
			t.Errorf("preflight[%q] = %v, want %v (all: %+v)", key, keys[key], want, items)
		}
	}
	if _, ok := keys["game-size"]; ok {
		t.Errorf("2MiB game exe must not be flagged: %+v", items)
	}
}

func TestPreflightLaunchClean(t *testing.T) {
	root := t.TempDir()
	darnerExe := filepath.Join(root, "darner.exe")
	gameExe := filepath.Join(root, GameExeName)
	for _, f := range []string{darnerExe, gameExe} {
		if err := os.WriteFile(f, make([]byte, 2<<20), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := Paths{
		DarnerExe: darnerExe, DarnerDir: root, GameDir: root, GameExe: gameExe,
		Home: root, DataDir: filepath.Join(root, "data"), CacheDir: filepath.Join(root, "cache-next"),
	}
	if items := PreflightLaunch(p, Env{}); len(items) != 0 {
		t.Fatalf("clean preflight = %+v", items)
	}
}

func TestDiagnoseLaunchExitedEarly(t *testing.T) {
	root := t.TempDir()
	logs := filepath.Join(root, "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		t.Fatal(err)
	}
	since := time.Now().Add(-time.Minute)
	logPath := filepath.Join(logs, "darner-play-2026-12-26-100000-42.log")
	if err := os.WriteFile(logPath, []byte("darner v2026.12.25.01\nnative         the settings ask for Classic\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	recordLaunchExit(LaunchExit{PID: 424242, StartedAt: since, ExitedAt: time.Now()})
	p := Paths{DarnerExe: filepath.Join(root, "darner.exe"), DarnerDir: root, Home: root}
	d := DiagnoseLaunch(p, since)
	if d.State != LaunchExitedEarly {
		t.Fatalf("state = %v, want exited-early (%+v)", d.State, d)
	}
	if !strings.Contains(d.Message, "已退出") || !strings.Contains(d.Message, "Classic") {
		t.Fatalf("message = %q", d.Message)
	}
}

func TestMatchingGameProcessesNameFallback(t *testing.T) {
	infos := []processInfo{
		{PID: 10, Name: "darner.exe"},                              // elevated, path unknown
		{PID: 11, Name: "darner-dina.exe"},                         // the launcher, renamed
		{PID: 12, Path: `C:\other\darner.exe`, Name: "darner.exe"}, // other install
	}
	got := matchingGameProcessInfos(infos, `C:\Darner\darner.exe`, 999)
	if len(got) != 1 || got[0] != "darner.exe" {
		t.Fatalf("matches = %v, want only the name-fallback entry", got)
	}
}

func TestNormalizeLaunchPathsRefusesZeroSize(t *testing.T) {
	root := t.TempDir()
	darnerExe := filepath.Join(root, "darner.exe")
	gameExe := filepath.Join(root, GameExeName)
	if err := os.WriteFile(darnerExe, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gameExe, []byte("game"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := normalizeLaunchPaths(Paths{DarnerExe: darnerExe, GameDir: root})
	if err == nil || !strings.Contains(err.Error(), "空文件") {
		t.Fatalf("err = %v, want zero-size refusal", err)
	}
}
