package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestResolveDefaultPaths(t *testing.T) {
	tmp := t.TempDir()
	env := Env{"LOCALAPPDATA": tmp}
	p := ResolvePaths(ResolveOptions{Env: env})
	if p.Home != filepath.Join(tmp, "darner") {
		t.Errorf("home = %q", p.Home)
	}
	if p.DataDir != filepath.Join(tmp, "darner", "data") {
		t.Errorf("data = %q", p.DataDir)
	}
	if p.CacheDir != filepath.Join(tmp, "darner", "cache-next") {
		t.Errorf("cache = %q", p.CacheDir)
	}
	if p.FoldersFile != filepath.Join(tmp, "darner", "folders.txt") {
		t.Errorf("folders file = %q", p.FoldersFile)
	}
	if !p.HomeFromDefault || !p.CacheFromDefault {
		t.Errorf("default flags: home=%v cache=%v", p.HomeFromDefault, p.CacheFromDefault)
	}
	if p.Title.ID != "7952987A" || !p.Title.Fallback {
		t.Errorf("title fallback = %+v", p.Title)
	}
	if p.SettingsFile != filepath.Join(tmp, "darner", "data", "7952987A", "settings.ini") {
		t.Errorf("settings = %q", p.SettingsFile)
	}
	if p.MenuStyleFile != filepath.Join(tmp, "darner", "data", "7952987A", "menu_style.ini") {
		t.Errorf("menu_style = %q", p.MenuStyleFile)
	}
	if p.DLSS5File != filepath.Join(tmp, "darner", "data", "7952987A", "dlss5.ini") {
		t.Errorf("dlss5 = %q", p.DLSS5File)
	}
	if p.ControlsDefaultSave != "controls.ini" {
		t.Errorf("controls default save = %q", p.ControlsDefaultSave)
	}
}

func TestResolveWindowsStylePaths(t *testing.T) {
	env := Env{"LOCALAPPDATA": `C:\Users\user\AppData\Local`}
	p := ResolvePaths(ResolveOptions{Env: env})
	if p.Home != `C:\Users\user\AppData\Local\darner` {
		t.Errorf("home = %q", p.Home)
	}
	if p.DataDir != `C:\Users\user\AppData\Local\darner\data` {
		t.Errorf("data = %q", p.DataDir)
	}
	if p.CacheDir != `C:\Users\user\AppData\Local\darner\cache-next` {
		t.Errorf("cache = %q", p.CacheDir)
	}
	if p.FoldersFile != `C:\Users\user\AppData\Local\darner\folders.txt` {
		t.Errorf("folders file = %q", p.FoldersFile)
	}
	if p.SettingsFile != `C:\Users\user\AppData\Local\darner\data\7952987A\settings.ini` {
		t.Errorf("settings = %q", p.SettingsFile)
	}
}

func TestResolveEnvPriorityAndFoldersFile(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	customHome := filepath.Join(tmp, "custom-home")
	pickedHome := filepath.Join(tmp, "picked-home")
	pickedCache := filepath.Join(tmp, "picked-cache")
	dataOutside := filepath.Join(tmp, "outside-data")

	// Outside DARNER_HOME wins over folders.txt and supplies data/cache-next.
	writeFile(t, filepath.Join(local, "darner", "folders.txt"),
		"DARNER_HOME="+pickedHome+"\nDARNER_CACHE_DIR="+pickedCache+"\n")
	env := Env{"LOCALAPPDATA": local, "DARNER_HOME": customHome}
	p := ResolvePaths(ResolveOptions{Env: env})
	if p.Home != customHome || p.DataDir != customHome+"/data" || p.CacheDir != filepath.Join(pickedCache) {
		t.Errorf("outside home: %q %q %q", p.Home, p.DataDir, p.CacheDir)
	}
	if p.PickedHome != pickedHome {
		t.Errorf("picked home metadata = %q", p.PickedHome)
	}
	// DARNER_DATA_DIR outside wins completely.
	env["DARNER_DATA_DIR"] = dataOutside
	p = ResolvePaths(ResolveOptions{Env: env})
	if p.DataDir != dataOutside {
		t.Errorf("outside data = %q", p.DataDir)
	}
	// A marker=1 value is treated as Darner's own, not outside: file/default wins.
	env2 := Env{"LOCALAPPDATA": local, "DARNER_HOME": customHome, "DARNER_HOME_PICKED": "1"}
	p = ResolvePaths(ResolveOptions{Env: env2})
	if p.Home != pickedHome {
		t.Errorf("picked marker ignored: home = %q, want %q", p.Home, pickedHome)
	}
	if p.DataDir != pickedHome+"/data" {
		t.Errorf("picked home data = %q", p.DataDir)
	}
	if p.CacheDir != pickedCache {
		t.Errorf("picked cache = %q", p.CacheDir)
	}
	// Quoted env paths (cmd style) are unquoted.
	env3 := Env{"LOCALAPPDATA": local, "DARNER_HOME": ` "` + customHome + `" `}
	p = ResolvePaths(ResolveOptions{Env: env3})
	if p.Home != customHome {
		t.Errorf("quoted env home = %q", p.Home)
	}
}

func TestResolveMigrationSuccessAndFailureFallback(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	oldHome := filepath.Join(tmp, "old-home")
	newHome := filepath.Join(tmp, "new-home")
	mkdir(t, oldHome)
	writeFile(t, filepath.Join(oldHome, "data", "old.txt"), "x")
	writeFile(t, filepath.Join(local, "darner", "folders.txt"),
		"DARNER_HOME="+newHome+"\nMOVE_HOME_FROM="+oldHome+"\nMOVE_CACHE_FROM="+filepath.Join(tmp, "old-cache")+"\n")
	env := Env{"LOCALAPPDATA": local}

	// Structural check passes (old home exists), so the pending pick is used.
	p := ResolvePaths(ResolveOptions{Env: env})
	if p.Home != newHome || p.DataDir != newHome+"/data" || p.CacheDir != newHome+"/cache-next" {
		t.Errorf("migration success paths: home=%q data=%q cache=%q", p.Home, p.DataDir, p.CacheDir)
	}
	if !p.MigrationPending || p.MigrationFailed {
		t.Errorf("pending=%v failed=%v", p.MigrationPending, p.MigrationFailed)
	}
	if !p.CacheMovePending || p.MoveCacheFrom != filepath.Join(tmp, "old-cache") {
		t.Errorf("cache move pending=%v from=%q", p.CacheMovePending, p.MoveCacheFrom)
	}
	// The cache path is not replaced on a failed move (source semantics).
	if p.CacheDir != newHome+"/cache-next" {
		t.Errorf("cache dir changed on pending move: %q", p.CacheDir)
	}

	// Injected copy failure: fall back to old home for this run.
	p = ResolvePaths(ResolveOptions{
		Env: env,
		CopyHome: func(from, to string) error {
			return errFakeCopy
		},
	})
	if p.Home != oldHome || p.DataDir != oldHome+"/data" || p.CacheDir != oldHome+"/cache-next" {
		t.Errorf("migration failed paths: home=%q data=%q cache=%q", p.Home, p.DataDir, p.CacheDir)
	}
	if !p.MigrationFailed || !p.MigrationPending {
		t.Errorf("failed flags: failed=%v pending=%v", p.MigrationFailed, p.MigrationPending)
	}

	// Structural failure (destination inside source) also falls back.
	inside := filepath.Join(oldHome, "nested")
	writeFile(t, filepath.Join(local, "darner", "folders.txt"),
		"DARNER_HOME="+inside+"\nMOVE_HOME_FROM="+oldHome+"\n")
	p = ResolvePaths(ResolveOptions{Env: env})
	if p.Home != oldHome || !p.MigrationFailed {
		t.Errorf("nested destination should fail migration: home=%q failed=%v", p.Home, p.MigrationFailed)
	}
	// Missing old home also falls back (copy_home read_dir fails).
	writeFile(t, filepath.Join(local, "darner", "folders.txt"),
		"DARNER_HOME="+newHome+"\nMOVE_HOME_FROM="+filepath.Join(tmp, "missing-home")+"\n")
	p = ResolvePaths(ResolveOptions{Env: env})
	if p.Home != filepath.Join(tmp, "missing-home") || !p.MigrationFailed {
		t.Errorf("missing source should fall back: home=%q failed=%v", p.Home, p.MigrationFailed)
	}
}

var errFakeCopy = &copyError{}

type copyError struct{}

func (*copyError) Error() string { return "simulated copy failure" }

func TestReadTitleManifestAndFallback(t *testing.T) {
	dir := t.TempDir()
	alt := `<?xml version="1.0"?>
<!-- comment -->
<Game>
  <TitleId>ABCD1234</TitleId>
  <PersistentLocalStorage><SizeMB>4096</SizeMB></PersistentLocalStorage>
</Game>`
	writeFile(t, filepath.Join(dir, "MicrosoftGame.config"), alt)
	ti := ReadTitle(dir)
	if ti.ID != "ABCD1234" || !ti.FromManifest || ti.Fallback {
		t.Fatalf("manifest title = %+v", ti)
	}
	// Fallback cases: missing file, missing id, zero id, malformed.
	for _, content := range []string{"", "<Game></Game>", "<Game><TitleId>0</TitleId></Game>", "<Game><TitleId>xyz</TitleId></Game>"} {
		writeFile(t, filepath.Join(dir, "MicrosoftGame.config"), content)
		ti := ReadTitle(dir)
		if ti.ID != "7952987A" || !ti.Fallback || ti.FromManifest {
			t.Errorf("content %q title = %+v", content, ti)
		}
	}
	ti = ReadTitle(filepath.Join(dir, "missing"))
	if ti.ID != "7952987A" || !ti.Fallback {
		t.Errorf("missing dir title = %+v", ti)
	}
}

func TestControlsSearchOrderAndDefaultSave(t *testing.T) {
	tmp := t.TempDir()
	darnerDir := filepath.Join(tmp, "Darner", "bin")
	root := filepath.Join(tmp, "Darner")
	exe := filepath.Join(darnerDir, "darner.exe")
	cwd := filepath.Join(tmp, "somecwd")
	dataDir := filepath.Join(tmp, "data")
	settingsFile := filepath.Join(dataDir, "7952987A", "settings.ini")

	writeFile(t, exe, "")
	writeFile(t, settingsFile, "[picture]\n")

	env := Env{"LOCALAPPDATA": filepath.Join(tmp, "local")}
	p := ResolvePaths(ResolveOptions{Env: env, DarnerExe: exe, Cwd: cwd, DataDirOverride: dataDir})
	if p.ControlsFound || p.ControlsDefaultSave != filepath.Join(root, "controls.ini") {
		t.Fatalf("no file should default to parent of bin: save=%q found=%v", p.ControlsDefaultSave, p.ControlsFound)
	}
	wantOrder := []string{
		filepath.Join(root, "controls.ini"),
		filepath.Join(root, "data", "7952987A", "controls.ini"),
		filepath.Join(darnerDir, "controls.ini"),
		filepath.Join(cwd, "controls.ini"),
		filepath.Join(filepath.Dir(settingsFile), "controls.ini"),
	}
	if !reflect.DeepEqual(p.ControlsSearch, wantOrder) {
		t.Fatalf("search order = %#v, want %#v", p.ControlsSearch, wantOrder)
	}

	// Add candidates from lowest to highest priority; the highest one wins.
	stageFiles := []struct {
		path   string
		envKey string
	}{
		{filepath.Join(filepath.Dir(settingsFile), "controls.ini"), ""},
		{filepath.Join(cwd, "controls.ini"), ""},
		{filepath.Join(darnerDir, "controls.ini"), ""},
		{filepath.Join(root, "data", "7952987A", "controls.ini"), ""},
		{filepath.Join(root, "controls.ini"), ""},
		{filepath.Join(tmp, "explicit.ini"), "DARNER_CONTROLS_INI"},
	}
	for _, st := range stageFiles {
		writeFile(t, st.path, "profile = darner\n")
		if st.envKey != "" {
			env[st.envKey] = st.path
		}
		p = ResolvePaths(ResolveOptions{Env: env, DarnerExe: exe, Cwd: cwd, DataDirOverride: dataDir})
		if p.ControlsIni != st.path || !p.ControlsFound {
			t.Errorf("with all up to %s: ControlsIni=%q found=%v", st.path, p.ControlsIni, p.ControlsFound)
		}
		if st.envKey != "" {
			delete(env, st.envKey)
		}
	}

	// Default write location rules.
	env["DARNER_CONTROLS_INI"] = filepath.Join(tmp, "custom", "controls.ini")
	p = ResolvePaths(ResolveOptions{Env: env, DarnerExe: exe})
	if p.ControlsDefaultSave != filepath.Join(tmp, "custom", "controls.ini") {
		t.Errorf("explicit default save = %q", p.ControlsDefaultSave)
	}
	delete(env, "DARNER_CONTROLS_INI")
	p = ResolvePaths(ResolveOptions{Env: env, DarnerExe: exe})
	if p.ControlsDefaultSave != filepath.Join(root, "controls.ini") {
		t.Errorf("bin parent default save = %q", p.ControlsDefaultSave)
	}
	// Non-bin exe directory saves beside the exe.
	otherDir := filepath.Join(tmp, "Darner")
	otherExe := filepath.Join(otherDir, "darner.exe")
	p = ResolvePaths(ResolveOptions{Env: env, DarnerExe: otherExe})
	if p.ControlsDefaultSave != filepath.Join(otherDir, "controls.ini") {
		t.Errorf("beside default save = %q", p.ControlsDefaultSave)
	}
	// The hard-coded root\data\7952987A candidate ignores DARNER_DATA_DIR.
	tmp2 := t.TempDir()
	exe2 := filepath.Join(tmp2, "Darner", "bin", "darner.exe")
	writeFile(t, exe2, "")
	altData := filepath.Join(tmp2, "altdata")
	writeFile(t, filepath.Join(altData, "7952987A", "controls.ini"), "profile = darner\n")
	p = ResolvePaths(ResolveOptions{Env: Env{"LOCALAPPDATA": filepath.Join(tmp2, "local"), "DARNER_DATA_DIR": altData}, DarnerExe: exe2})
	if p.SettingsFile != filepath.Join(altData, "7952987A", "settings.ini") {
		t.Errorf("DARNER_DATA_DIR settings path = %q", p.SettingsFile)
	}
	// settings-dir controls.ini is still searched (last), even with custom data.
	if p.ControlsIni != filepath.Join(altData, "7952987A", "controls.ini") {
		t.Errorf("settings-dir controls = %q", p.ControlsIni)
	}
}

func TestDiscoverGameDirBesideThenEnv(t *testing.T) {
	tmp := t.TempDir()
	darnerDir := filepath.Join(tmp, "Darner")
	envDir := filepath.Join(tmp, "GameEnv")
	mkdir(t, darnerDir)
	mkdir(t, envDir)
	writeFile(t, filepath.Join(envDir, GameExeName), "")
	env := Env{"DARNER_GAME_DIR": envDir}
	dir, exe := DiscoverGameDir(filepath.Join(darnerDir, "darner.exe"), env)
	if dir != envDir || exe != filepath.Join(envDir, GameExeName) {
		t.Fatalf("env game = %q %q", dir, exe)
	}
	writeFile(t, filepath.Join(darnerDir, GameExeName), "")
	dir, exe = DiscoverGameDir(filepath.Join(darnerDir, "darner.exe"), env)
	if dir != darnerDir || exe != filepath.Join(darnerDir, GameExeName) {
		t.Fatalf("beside game = %q %q", dir, exe)
	}
}

func TestPathsNotesAndTitleFallbackMarked(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "Game")
	mkdir(t, gameDir)
	writeFile(t, filepath.Join(gameDir, GameExeName), "")
	writeFile(t, filepath.Join(gameDir, "MicrosoftGame.config"), "<Game><TitleId>ABCD1234</TitleId></Game>")
	darner := filepath.Join(tmp, "Darner", "darner.exe")
	writeFile(t, darner, "")
	p := DiscoverPaths(Env{"LOCALAPPDATA": filepath.Join(tmp, "local")}, LauncherConfig{DarnerExe: darner, GameDir: gameDir})
	if p.GameDir != gameDir || p.GameExe != filepath.Join(gameDir, GameExeName) {
		t.Errorf("game = %q %q", p.GameDir, p.GameExe)
	}
	if p.Title.ID != "ABCD1234" || p.Title.Fallback {
		t.Errorf("title = %+v", p.Title)
	}
	if !strings.HasSuffix(p.SettingsFile, filepath.Join("ABCD1234", "settings.ini")) {
		t.Errorf("settings path = %q", p.SettingsFile)
	}
}

func TestVersionedDarnerExeDiscovery(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	darnerDir := filepath.Join(tmp, "Darner")
	exe := filepath.Join(darnerDir, "darner-v2026.12.24.04.exe")
	mkdir(t, darnerDir)
	writeFile(t, exe, "")
	if err := os.Chmod(exe, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(darnerDir, GameExeName), "")
	writeFile(t, filepath.Join(darnerDir, "mods", "sample.dll"), "mods")
	writeFile(t, filepath.Join(darnerDir, "winmm.dll"), "proxy")
	writeFile(t, filepath.Join(darnerDir, "xess", "libxess_fg.dll"), "x")
	writeFile(t, filepath.Join(darnerDir, "xess", "libxell.dll"), "x")

	// Recorded versioned names are still discovered (so the UI can prompt
	// for a rename) but no longer validate.
	if err := ValidateDarnerExe(exe); err == nil || !strings.Contains(err.Error(), "改名为 darner.exe") {
		t.Fatalf("ValidateDarnerExe(versioned) = %v, want rename hint", err)
	}
	env := Env{"LOCALAPPDATA": local}
	paths := DiscoverPaths(env, LauncherConfig{DarnerExe: exe})
	if paths.DarnerExe != exe || paths.DarnerDir != darnerDir {
		t.Fatalf("DarnerExe=%q DarnerDir=%q, want %q / %q", paths.DarnerExe, paths.DarnerDir, exe, darnerDir)
	}
	if paths.GameDir != darnerDir || paths.GameExe != filepath.Join(darnerDir, GameExeName) {
		t.Errorf("game discovery = %q / %q, want beside selected exe", paths.GameDir, paths.GameExe)
	}

	mods, err := ListMods(paths)
	if err != nil {
		t.Fatalf("ListMods: %v", err)
	}
	foundMod, foundProxy := false, false
	for _, m := range mods {
		if m.Name == "sample.dll" && m.Path == filepath.Join(darnerDir, "mods", "sample.dll") {
			foundMod = true
		}
		if m.Name == "winmm.dll" && m.IsWinmmProxy && m.Path == filepath.Join(darnerDir, "winmm.dll") {
			foundProxy = true
		}
	}
	if !foundMod || !foundProxy {
		t.Errorf("mods/proxy beside versioned exe not discovered: mod=%v proxy=%v items=%+v", foundMod, foundProxy, mods)
	}

	xess := findRuntime(t, ListRuntimes(paths), RuntimeXeSS)
	if !xess.Installed || xess.Path != filepath.Join(darnerDir, "xess") {
		t.Errorf("xess beside versioned exe: %+v", xess)
	}
}
