package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIndependentLayoutFeatureDirs(t *testing.T) {
	for _, name := range []string{"dlss", "streamline", "D3D12", "native", "fsr", "xess", "nvidia-sdk", "amd-fidelityfx", "mods", "dlss5-compat"} {
		dir := filepath.Join(t.TempDir(), "Darner")
		mkdir(t, filepath.Join(dir, name))
		if !hasIndependentLayout(dir) {
			t.Errorf("folder with %s\\ should look like a Darner independent layout", name)
		}
	}
	// Case-insensitive match on case-sensitive filesystems (d3d12\ by hand).
	lower := filepath.Join(t.TempDir(), "Darner")
	mkdir(t, filepath.Join(lower, "d3d12"))
	if !hasIndependentLayout(lower) {
		t.Error("lowercase d3d12\\ should count as a Darner feature folder")
	}
	// A feature folder in the game directory is not an independent layout.
	gameDir := t.TempDir()
	mkdir(t, filepath.Join(gameDir, "dlss"))
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	if hasIndependentLayout(gameDir) {
		t.Error("game directory with dlss\\ and game_scarlett_master.exe must not be independent")
	}
	if hasIndependentLayout(t.TempDir()) {
		t.Error("empty directory must not be independent")
	}
}

func TestDiscoverPathsFeatureDirsMakeIndependentDir(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	darnerDir := filepath.Join(tmp, "Darner")
	exe := filepath.Join(darnerDir, "darner-v2026.12.24.04.exe")
	writeFile(t, exe, "")
	mkdir(t, filepath.Join(darnerDir, "dlss"))
	mkdir(t, filepath.Join(darnerDir, "streamline"))
	env := Env{"LOCALAPPDATA": local}

	paths := DiscoverPaths(env, LauncherConfig{DarnerExe: exe})
	if paths.IndependentDir != darnerDir {
		t.Fatalf("IndependentDir = %q, want %q", paths.IndependentDir, darnerDir)
	}
	if paths.Home != darnerDir || paths.DataDir != filepath.Join(darnerDir, "data") {
		t.Errorf("independent paths: home=%q data=%q", paths.Home, paths.DataDir)
	}
	if paths.DarnerExe != exe || paths.DarnerDir != darnerDir {
		t.Errorf("exe paths: exe=%q dir=%q", paths.DarnerExe, paths.DarnerDir)
	}

	// Beside the game executable the same folders do not make it independent.
	gameDir := filepath.Join(tmp, "Game")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	mkdir(t, filepath.Join(gameDir, "dlss"))
	gameExeDir := filepath.Join(tmp, "GameDarner")
	gameDarnerExe := filepath.Join(gameExeDir, "darner.exe")
	writeFile(t, gameDarnerExe, "")
	writeFile(t, filepath.Join(gameExeDir, GameExeName), "")
	mkdir(t, filepath.Join(gameExeDir, "dlss"))
	paths = DiscoverPaths(env, LauncherConfig{DarnerExe: gameDarnerExe})
	if paths.IndependentDir != "" {
		t.Errorf("beside-game layout must not be independent: %q", paths.IndependentDir)
	}
	if paths.Home != filepath.Join(local, "darner") {
		t.Errorf("beside-game home = %q, want default under LOCALAPPDATA", paths.Home)
	}
}

func TestRuntimeSeparatedDLSSStreamlineLayout(t *testing.T) {
	paths := runtimeTestPaths(t)
	dlss := filepath.Join(paths.DarnerDir, "dlss")
	streamline := filepath.Join(paths.DarnerDir, "streamline")
	slFiles := []string{"sl.interposer.dll", "sl.common.dll", "sl.dlss.dll", "sl.dlss_g.dll", "sl.reflex.dll", "sl.pcl.dll"}
	nvFiles := []string{"nvngx_dlss.dll", "nvngx_dlssg.dll", "nvngx_dlssd.dll"}
	for _, name := range slFiles {
		writeFile(t, filepath.Join(streamline, name), "x")
	}
	for _, name := range nvFiles {
		writeFile(t, filepath.Join(dlss, name), "x")
	}

	nv := findRuntime(t, ListRuntimes(paths), RuntimeNvidia)
	if !nv.Installed {
		t.Fatalf("separated dlss\\ + streamline\\ layout not detected: %+v", nv)
	}
	if !samePath(nv.Path, paths.DarnerDir) {
		t.Errorf("separated layout path = %q, want %q", nv.Path, paths.DarnerDir)
	}
	if dir, ok := findRuntimeDir(paths.DarnerDir, paths.Home, nvidiaRuntimeDLLs, "nvidia-sdk", "Streamline", "bin", "x64"); !ok || !samePath(dir, paths.DarnerDir) {
		t.Errorf("findRuntimeDir separated = %q,%v, want %q,true", dir, ok, paths.DarnerDir)
	}

	// Missing Streamline DLL is named in the note.
	slDlss := filepath.Join(streamline, "sl.dlss.dll")
	if err := os.Remove(slDlss); err != nil {
		t.Fatal(err)
	}
	nv = findRuntime(t, ListRuntimes(paths), RuntimeNvidia)
	if nv.Installed {
		t.Error("incomplete separated layout counted installed")
	}
	if !strings.Contains(nv.Note, "sl.dlss.dll") {
		t.Errorf("missing note does not name sl.dlss.dll: %q", nv.Note)
	}
	writeFile(t, slDlss, "x")

	// Missing DLSS Ray Reconstruction model is named too.
	dlssd := filepath.Join(dlss, "nvngx_dlssd.dll")
	if err := os.Remove(dlssd); err != nil {
		t.Fatal(err)
	}
	nv = findRuntime(t, ListRuntimes(paths), RuntimeNvidia)
	if nv.Installed {
		t.Error("layout without nvngx_dlssd.dll counted installed")
	}
	if !strings.Contains(nv.Note, "nvngx_dlssd.dll") {
		t.Errorf("missing note does not name nvngx_dlssd.dll: %q", nv.Note)
	}
	writeFile(t, dlssd, "x")

	// A single dlss\ folder holding every file is also a valid Darner layout.
	if err := os.RemoveAll(streamline); err != nil {
		t.Fatal(err)
	}
	for _, name := range slFiles {
		writeFile(t, filepath.Join(dlss, name), "x")
	}
	nv = findRuntime(t, ListRuntimes(paths), RuntimeNvidia)
	if !nv.Installed || !samePath(nv.Path, dlss) {
		t.Errorf("single dlss\\ layout: installed=%v path=%q, want true at %q", nv.Installed, nv.Path, dlss)
	}
}

func TestExpertSchemaUntestedSettings(t *testing.T) {
	seen := map[string]bool{}
	expert := 0
	for _, s := range Schema {
		if seen[s.Key] {
			t.Errorf("duplicate schema key %q", s.Key)
		}
		seen[s.Key] = true
		if s.Group != "expert" {
			continue
		}
		expert++
		if s.File != KindSettings || s.FileLabel != SettingsFileName || s.Section != "untested" {
			t.Errorf("%s: file=%v label=%q section=%q, want settings.ini [untested]", s.Key, s.File, s.FileLabel, s.Section)
		}
		if s.Label == "" || s.About == "" || strings.Contains(s.About, "未逐项验证") {
			t.Errorf("%s: label=%q about=%q, want Chinese label and about without per-row disclaimer", s.Key, s.Label, s.About)
		}
		if s.Default != "default" || !s.OnPage(PageAdvanced) {
			t.Errorf("%s: default=%q pages=%v, want default on %s", s.Key, s.Default, s.Pages, PageAdvanced)
		}
		if len(s.Choices) == 0 {
			t.Errorf("%s has no choices", s.Key)
		}
		for _, c := range s.Choices {
			if c.Raw == "" || c.Label == "" {
				t.Errorf("%s has an empty choice: %+v", s.Key, c)
			}
		}
	}
	if expert != 82 {
		t.Errorf("expert settings = %d, want 82 untested items", expert)
	}
	if len(Schema) != 336 {
		t.Errorf("schema total = %d, want 336", len(Schema))
	}

	qualityRaws := func(s Setting) []string {
		var out []string
		for _, c := range s.Choices {
			out = append(out, c.Raw)
		}
		return out
	}
	cases := []struct {
		key    string
		kind   SettingKind
		effect EffectTiming
		raws   []string
		label  string
	}{
		{"global_illumination_quality", KindSegmented, EffectReset, []string{"low", "medium", "high", "ultra"}, "全局光照品质"},
		{"directional_shadow_quality", KindSegmented, EffectReset, []string{"low", "medium", "high", "ultra"}, "太阳阴影品质"},
		{"water_tessellation_quality", KindSegmented, EffectNow, []string{"low", "medium", "high", "ultra"}, "水面曲面细分"},
		{"rt_local_shadows", KindSegmented, EffectStart, []string{"low", "medium", "high", "ultra"}, "光追局部阴影"},
		{"async_compute_enabled", KindSwitch, EffectStart, []string{"off", "on"}, "异步计算"},
		{"desired_fps", KindSegmented, EffectNow, []string{"30", "40", "60"}, "期望帧率"},
		{"texture_level_bias", KindSelect, EffectNow, []string{"-2", "-1", "-0.5", "0", "0.5", "1"}, "纹理层级偏移"},
		{"water_reflection_res_x", KindSegmented, EffectNow, []string{"256", "512", "1024", "2048"}, "水面反射宽度"},
		{"reflection_quality", KindSegmented, EffectNextStart, []string{"low", "medium", "high", "ultra"}, "反射品质"},
	}
	for _, tc := range cases {
		s, ok := SchemaSetting(tc.key)
		if !ok {
			t.Errorf("missing expert setting %s", tc.key)
			continue
		}
		if s.Kind != tc.kind || s.Effect != tc.effect || s.Label != tc.label {
			t.Errorf("%s: kind=%v effect=%v label=%q, want %v %v %q", tc.key, s.Kind, s.Effect, s.Label, tc.kind, tc.effect, tc.label)
		}
		got := qualityRaws(s)
		if strings.Join(got, ",") != strings.Join(tc.raws, ",") {
			t.Errorf("%s choices = %v, want %v", tc.key, got, tc.raws)
		}
	}
}

func TestExpertSettingWritesToUntestedSection(t *testing.T) {
	tmp := t.TempDir()
	darnerDir := filepath.Join(tmp, "Darner")
	gameDir := filepath.Join(tmp, "Game")
	writeFile(t, filepath.Join(darnerDir, "darner.exe"), "")
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	env := Env{"LOCALAPPDATA": filepath.Join(tmp, "local")}
	paths := DiscoverPaths(env, LauncherConfig{
		DarnerExe: filepath.Join(darnerDir, "darner.exe"),
		GameDir:   gameDir,
	})
	ws, err := LoadWorkspace(paths, env)
	if err != nil {
		t.Fatal(err)
	}
	if err := ws.SetValue("water_tessellation_quality", "ultra"); err != nil {
		t.Fatalf("SetValue expert setting: %v", err)
	}
	data, err := os.ReadFile(paths.SettingsFile)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "[untested]") || !strings.Contains(text, "water_tessellation_quality = ultra") {
		t.Errorf("expert setting not written under [untested]:\n%s", text)
	}
	ev, err := ws.Effective("water_tessellation_quality")
	if err != nil || ev.Raw != "ultra" || ev.Source != "file" {
		t.Errorf("Effective after write = %+v, err=%v", ev, err)
	}
}
