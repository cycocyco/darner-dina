package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnvCheckAllGoodAndWarnings(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	darnerDir := filepath.Join(tmp, "Darner")
	gameDir := filepath.Join(tmp, "Game")
	mkdir(t, darnerDir)
	mkdir(t, gameDir)
	writeFile(t, filepath.Join(darnerDir, "darner.exe"), "")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	writeFile(t, filepath.Join(gameDir, "MicrosoftGame.config"), "<Game><TitleId>ABCD1234</TitleId></Game>")
	writeFile(t, filepath.Join(darnerDir, "D3D12", "D3D12Core.dll"), "d3d12")
	mkdir(t, filepath.Join(darnerDir, "dlss"))
	mkdir(t, filepath.Join(darnerDir, "fsr"))
	// nvngx_dlssnr.dll with exact required size (sparse file).
	f, err := os.Create(filepath.Join(darnerDir, DLSS5RuntimeName))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(DLSS5RuntimeSize); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	env := Env{"LOCALAPPDATA": local}
	paths := DiscoverPaths(env, LauncherConfig{
		DarnerExe: filepath.Join(darnerDir, "darner.exe"),
		GameDir:   gameDir,
	})
	writeFile(t, paths.SettingsFile, "[picture]\n")
	res := EnvCheck(paths, env)
	if res.Warnings != 0 || res.Bad != 0 {
		t.Fatalf("all-good checks warnings=%d bad=%d: %+v", res.Warnings, res.Bad, res.Items)
	}
	byKey := map[string]CheckItem{}
	for _, it := range res.Items {
		byKey[it.Key] = it
	}
	for _, key := range []string{"darner", "game", "settings", "dlss5nr", "d3d12", "dlssfsr"} {
		if _, ok := byKey[key]; !ok {
			t.Errorf("missing check %s", key)
		}
	}
	if byKey["dlss5nr"].StatusText != "已找到" || byKey["dlssfsr"].StatusText != "已找到" {
		t.Errorf("statuses: %+v", byKey)
	}

	// Wrong DLSS5 runtime size is a red row with its size in detail.
	small := filepath.Join(darnerDir, "dlss5-compat", DLSS5RuntimeName)
	_ = os.Remove(filepath.Join(darnerDir, DLSS5RuntimeName))
	writeFile(t, small, "too small")
	res = EnvCheck(paths, env)
	byKey = map[string]CheckItem{}
	for _, it := range res.Items {
		byKey[it.Key] = it
	}
	if it := byKey["dlss5nr"]; it.Status != CheckBad || it.StatusText != "大小不符" || it.Detail == "" {
		t.Errorf("wrong-size dlss5 row = %+v", it)
	}
	// Correct size in dlss5-compat is accepted.
	f, _ = os.Create(small)
	_ = f.Truncate(DLSS5RuntimeSize)
	_ = f.Close()
	res = EnvCheck(paths, env)
	for _, it := range res.Items {
		if it.Key == "dlss5nr" && it.Status != CheckOK {
			t.Errorf("dlss5-compat file not accepted: %+v", it)
		}
	}
	// Missing game and missing darner are red.
	if err := os.Remove(filepath.Join(darnerDir, "darner.exe")); err != nil {
		t.Fatal(err)
	}
	badPaths := DiscoverPaths(env, LauncherConfig{DarnerExe: filepath.Join(darnerDir, "darner.exe"), GameDir: filepath.Join(tmp, "nope")})
	res = EnvCheck(badPaths, env)
	if res.Bad < 2 {
		t.Errorf("expected red checks for missing darner/game, got %+v", res.Items)
	}
}
