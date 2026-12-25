package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestEnvGetCaseInsensitive(t *testing.T) {
	env := Env{"darner_home": `D:\Darner`, "LocalAppData": `C:\Users\x\AppData\Local`}
	if got := envPathValue(env, HomeVar); got != `D:\Darner` {
		t.Errorf("envPathValue DARNER_HOME = %q", got)
	}
	if got := envPathValue(env, "LOCALAPPDATA"); got == "" {
		t.Error("envPathValue LOCALAPPDATA empty")
	}
}

func TestLaunchExtraEnvCannotOverridePaths(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fake exe")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "darner.exe")
	script := "#!/bin/sh\necho \"game=$DARNER_GAME_DIR home=$DARNER_HOME\" > \"" + filepath.Join(dir, "env.txt") + "\"\n"
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	gameDir := filepath.Join(dir, "Game")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	gameExe := filepath.Join(gameDir, GameExeName)
	if err := os.WriteFile(gameExe, []byte("g"), 0o644); err != nil {
		t.Fatal(err)
	}
	paths := Paths{
		DarnerExe: exe, DarnerDir: dir, GameDir: gameDir, GameExe: gameExe,
		IndependentDir: dir, Home: dir,
		DataDir: filepath.Join(dir, "data"), CacheDir: filepath.Join(dir, "cache-next"),
	}
	if _, err := LaunchGameWithPaths(paths, "DARNER_GAME_DIR=", "DARNER_HOME=C:\\evil"); err != nil {
		t.Fatal(err)
	}
	var data []byte
	for i := 0; i < 100; i++ {
		data, _ = os.ReadFile(filepath.Join(dir, "env.txt"))
		if len(data) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	got := string(data)
	if !strings.Contains(got, "game="+gameDir) || !strings.Contains(got, "home="+dir) {
		t.Errorf("child env = %q, want game=%s home=%s", got, gameDir, dir)
	}
}

func TestNormalizeLaunchPathsRejectsWrongGameExe(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "darner.exe")
	other := filepath.Join(dir, "other.exe")
	for _, p := range []string{exe, other} {
		if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_, err := normalizeLaunchPaths(Paths{DarnerExe: exe, GameDir: dir, GameExe: other})
	if err == nil || !strings.Contains(err.Error(), GameExeName) {
		t.Errorf("err = %v, want wrong game exe refusal", err)
	}
}

func TestResolvePathsTitleFromEnvGameDir(t *testing.T) {
	gameDir := t.TempDir()
	manifest := "<Game><TitleId>1234ABCD</TitleId></Game>"
	if err := os.WriteFile(filepath.Join(gameDir, "MicrosoftGame.config"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	ind := t.TempDir()
	p := ResolvePaths(ResolveOptions{
		Env:            Env{GameDirVar: gameDir},
		IndependentDir: ind,
	})
	if p.Title.ID != "1234ABCD" {
		t.Errorf("Title.ID = %s, want 1234ABCD (from env game dir)", p.Title.ID)
	}
}
