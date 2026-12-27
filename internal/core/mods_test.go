package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func modTestPaths(gameDir string, env Env) Paths {
	return Paths{
		Env:          env,
		DarnerExe:    filepath.Join(gameDir, "darner.exe"),
		DarnerDir:    gameDir,
		LocalAppData: env["LOCALAPPDATA"],
		Home:         filepath.Join(env["LOCALAPPDATA"], "darner"),
	}
}

func TestModDirsSearchOrderAndEnvPriority(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "Game")
	local := filepath.Join(tmp, "Local")
	env := Env{"LOCALAPPDATA": local}
	paths := modTestPaths(gameDir, env)

	want := []string{
		filepath.Join(tmp, "mods"),
		filepath.Join(gameDir, "mods"),
		filepath.Join(local, "darner", "mods"),
		filepath.Join(gameDir, "native", "mods"),
	}
	if got := modDirs(paths); !reflect.DeepEqual(got, want) {
		t.Errorf("modDirs = %#v, want %#v", got, want)
	}

	custom := filepath.Join(tmp, "custom-mods")
	env[ModsDirVar] = custom
	want = append([]string{custom}, want...)
	if got := modDirs(paths); !reflect.DeepEqual(got, want) {
		t.Errorf("modDirs with DARNER_MODS_DIR = %#v, want %#v", got, want)
	}

	// bin layout: Darner\bin\darner.exe -> Darner\mods before Darner\bin\mods.
	binDir := filepath.Join(tmp, "Darner", "bin")
	binPaths := modTestPaths(binDir, Env{"LOCALAPPDATA": local})
	wantBin := []string{
		filepath.Join(tmp, "Darner", "mods"),
		filepath.Join(binDir, "mods"),
		filepath.Join(local, "darner", "mods"),
		filepath.Join(binDir, "native", "mods"),
	}
	if got := modDirs(binPaths); !reflect.DeepEqual(got, wantBin) {
		t.Errorf("modDirs bin layout = %#v, want %#v", got, wantBin)
	}

	// Duplicate entries (DARNER_MODS_DIR equal to a standard folder) are listed once.
	env[ModsDirVar] = filepath.Join(gameDir, "mods")
	if got := modDirs(paths); len(got) != 4 {
		t.Errorf("modDirs dedup = %#v, want 4 entries", got)
	}
}

func TestModsDirCreatesPreferredDirectory(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "Local")
	env := Env{"LOCALAPPDATA": local}

	// Default: no folder exists -> create mods beside darner.exe.
	gameDir := filepath.Join(tmp, "Game1")
	paths := modTestPaths(gameDir, env)
	want := filepath.Join(gameDir, "mods")
	if got := ModsDir(paths); got != want {
		t.Errorf("ModsDir = %q, want %q", got, want)
	}
	if st, err := os.Stat(want); err != nil || !st.IsDir() {
		t.Errorf("ModsDir did not create %s: %v", want, err)
	}

	// bin layout: create the folder above bin.
	binDir := filepath.Join(tmp, "Darner", "bin")
	binPaths := modTestPaths(binDir, env)
	wantBin := filepath.Join(tmp, "Darner", "mods")
	if got := ModsDir(binPaths); got != wantBin {
		t.Errorf("ModsDir bin layout = %q, want %q", got, wantBin)
	}
	if st, err := os.Stat(wantBin); err != nil || !st.IsDir() {
		t.Errorf("ModsDir did not create %s: %v", wantBin, err)
	}

	// DARNER_MODS_DIR is created when missing and wins over all others.
	gameDir2 := filepath.Join(tmp, "Game2")
	custom := filepath.Join(tmp, "explicit", "mods")
	env2 := Env{"LOCALAPPDATA": local, ModsDirVar: custom}
	paths2 := modTestPaths(gameDir2, env2)
	if got := ModsDir(paths2); got != custom {
		t.Errorf("ModsDir explicit = %q, want %q", got, custom)
	}
	if st, err := os.Stat(custom); err != nil || !st.IsDir() {
		t.Errorf("ModsDir did not create explicit dir %s: %v", custom, err)
	}

	// First existing folder in search order wins.
	gameDir3 := filepath.Join(tmp, "Game3")
	parentMods := filepath.Join(tmp, "mods")
	mkdir(t, parentMods)
	paths3 := modTestPaths(gameDir3, env)
	if got := ModsDir(paths3); got != parentMods {
		t.Errorf("ModsDir existing parent = %q, want %q", got, parentMods)
	}
	if _, err := os.Stat(filepath.Join(gameDir3, "mods")); !os.IsNotExist(err) {
		t.Errorf("ModsDir unexpectedly created beside-exe folder when parent existed")
	}
}

func TestListModsShadowDisabledHostAndProxy(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "Game")
	local := filepath.Join(tmp, "Local")
	env := Env{"LOCALAPPDATA": local}
	paths := modTestPaths(gameDir, env)

	parentMods := filepath.Join(tmp, "mods")
	exeMods := filepath.Join(gameDir, "mods")
	localMods := filepath.Join(local, "darner", "mods")
	mkdir(t, parentMods)
	mkdir(t, exeMods)
	mkdir(t, localMods)

	parentAlpha := filepath.Join(parentMods, "alpha.dll")
	parentCommon := filepath.Join(parentMods, "Common.dll")
	parentVice := filepath.Join(parentMods, "vicehook.dll")
	parentTrainerDisabled := filepath.Join(parentMods, "trainer.asi.disabled")
	writeFile(t, parentAlpha, "0123456789")
	writeFile(t, parentCommon, "common-11bd")
	writeFile(t, parentVice, "vicehook-12")
	writeFile(t, parentTrainerDisabled, "trainer-disabled")
	writeFile(t, filepath.Join(parentMods, "notes.txt"), "ignored")

	exeCommon := filepath.Join(exeMods, "common.DLL")
	exeBeta := filepath.Join(exeMods, "beta.asi")
	exeTrainer := filepath.Join(exeMods, "trainer.asi")
	writeFile(t, exeCommon, "shadowed-common")
	writeFile(t, exeBeta, "beta-asi")
	writeFile(t, exeTrainer, "trainer-enabled")

	localGamma := filepath.Join(localMods, "gamma.dll.disabled")
	localAlpha := filepath.Join(localMods, "alpha.dll")
	writeFile(t, localGamma, "gamma-disabled")
	writeFile(t, localAlpha, "shadowed-alpha")

	// winmm proxy one folder above darner.exe's folder.
	proxy := filepath.Join(tmp, "winmm.dll")
	writeFile(t, proxy, "winmm-proxy")

	mods, err := ListMods(paths)
	if err != nil {
		t.Fatalf("ListMods: %v", err)
	}
	byPath := map[string]ModInfo{}
	for _, m := range mods {
		byPath[m.Path] = m
	}

	check := func(path string, want ModInfo) {
		t.Helper()
		got, ok := byPath[path]
		if !ok {
			t.Fatalf("missing entry %s (got %#v)", path, mods)
		}
		got.Path = want.Path
		if got != want {
			t.Errorf("entry %s = %+v, want %+v", path, got, want)
		}
	}
	check(parentAlpha, ModInfo{Name: "alpha.dll", Path: parentAlpha, Dir: parentMods, Size: 10, Enabled: true, Duplicate: true, Effective: true})
	check(parentCommon, ModInfo{Name: "Common.dll", Path: parentCommon, Dir: parentMods, Size: 11, Enabled: true, Duplicate: true, Effective: true})
	check(parentVice, ModInfo{Name: "vicehook.dll", Path: parentVice, Dir: parentMods, Size: 11, Enabled: true, Effective: true, IsHost: true})
	check(parentTrainerDisabled, ModInfo{Name: "trainer.asi.disabled", Path: parentTrainerDisabled, Dir: parentMods, Size: 16, Enabled: false})
	check(exeCommon, ModInfo{Name: "common.DLL", Path: exeCommon, Dir: exeMods, Size: 15, Enabled: true, Shadowed: true, Duplicate: true})
	check(exeBeta, ModInfo{Name: "beta.asi", Path: exeBeta, Dir: exeMods, Size: 8, Enabled: true, Effective: true})
	// Disabled trainer in the earlier folder does not shadow an enabled one later.
	check(exeTrainer, ModInfo{Name: "trainer.asi", Path: exeTrainer, Dir: exeMods, Size: 15, Enabled: true, Effective: true})
	check(localGamma, ModInfo{Name: "gamma.dll.disabled", Path: localGamma, Dir: localMods, Size: 14, Enabled: false})
	check(localAlpha, ModInfo{Name: "alpha.dll", Path: localAlpha, Dir: localMods, Size: 14, Enabled: true, Shadowed: true, Duplicate: true})
	check(proxy, ModInfo{Name: "winmm.dll", Path: proxy, Dir: tmp, Size: 11, Enabled: true, IsWinmmProxy: true})

	if _, ok := byPath[filepath.Join(parentMods, "notes.txt")]; ok {
		t.Errorf("notes.txt should not be listed")
	}
	if len(mods) != 10 {
		t.Errorf("ListMods returned %d entries, want 10: %#v", len(mods), mods)
	}
}

func TestListModsWinmmProxyBesideExe(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "Game")
	env := Env{"LOCALAPPDATA": filepath.Join(tmp, "Local")}
	paths := modTestPaths(gameDir, env)
	proxy := filepath.Join(gameDir, "winmm.dll")
	writeFile(t, proxy, "proxy")

	mods, err := ListMods(paths)
	if err != nil {
		t.Fatalf("ListMods: %v", err)
	}
	found := false
	for _, m := range mods {
		if m.Path == proxy && m.IsWinmmProxy && m.Enabled {
			found = true
		}
	}
	if !found {
		t.Errorf("winmm proxy beside exe not marked: %#v", mods)
	}
}

func TestSetModEnabledRenameAndConflict(t *testing.T) {
	tmp := t.TempDir()
	active := filepath.Join(tmp, "foo.dll")
	disabled := active + ".disabled"
	writeFile(t, active, "payload")

	if err := SetModEnabled(active, false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if _, err := os.Stat(active); !os.IsNotExist(err) {
		t.Errorf("active file still exists after disable")
	}
	if b, err := os.ReadFile(disabled); err != nil || string(b) != "payload" {
		t.Errorf("disabled file = %q, %v", b, err)
	}
	// No-op when already disabled.
	if err := SetModEnabled(disabled, false); err != nil {
		t.Fatalf("disable already disabled: %v", err)
	}
	if err := SetModEnabled(disabled, true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	if b, err := os.ReadFile(active); err != nil || string(b) != "payload" {
		t.Errorf("active file after enable = %q, %v", b, err)
	}
	if _, err := os.Stat(disabled); !os.IsNotExist(err) {
		t.Errorf("disabled file still exists after enable")
	}
	// No-op when already enabled.
	if err := SetModEnabled(active, true); err != nil {
		t.Fatalf("enable already enabled: %v", err)
	}

	// Disabling must not overwrite an existing .disabled file.
	writeFile(t, disabled, "other")
	if err := SetModEnabled(active, false); err == nil {
		t.Fatalf("disable collision succeeded, want error")
	}
	if b, _ := os.ReadFile(active); string(b) != "payload" {
		t.Errorf("active changed on failed disable: %q", b)
	}
	if b, _ := os.ReadFile(disabled); string(b) != "other" {
		t.Errorf("disabled overwritten on failed disable: %q", b)
	}

	// Enabling must not overwrite an existing active file.
	writeFile(t, active, "newer")
	if err := SetModEnabled(disabled, true); err == nil {
		t.Fatalf("enable collision succeeded, want error")
	}
	if b, _ := os.ReadFile(active); string(b) != "newer" {
		t.Errorf("active overwritten on failed enable: %q", b)
	}
	if b, _ := os.ReadFile(disabled); string(b) != "other" {
		t.Errorf("disabled changed on failed enable: %q", b)
	}

	if err := SetModEnabled(filepath.Join(tmp, "missing.dll"), false); err == nil {
		t.Errorf("missing file: want error")
	}
	notMod := filepath.Join(tmp, "notes.txt")
	writeFile(t, notMod, "x")
	if err := SetModEnabled(notMod, false); err == nil {
		t.Errorf("non-mod file: want error")
	}

	// Uppercase .DLL is accepted.
	upper := filepath.Join(tmp, "Upper.DLL")
	writeFile(t, upper, "upper")
	if err := SetModEnabled(upper, false); err != nil {
		t.Fatalf("disable uppercase: %v", err)
	}
	if _, err := os.Stat(upper + ".disabled"); err != nil {
		t.Errorf("uppercase disabled missing: %v", err)
	}
}

func TestImportModsCopiesAndReportsConflicts(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "Game")
	env := Env{"LOCALAPPDATA": filepath.Join(tmp, "Local")}
	paths := modTestPaths(gameDir, env)
	srcDir := filepath.Join(tmp, "src")
	srcA := filepath.Join(srcDir, "modA.dll")
	srcB := filepath.Join(srcDir, "modB.asi")
	srcBad := filepath.Join(srcDir, "readme.txt")
	srcMissing := filepath.Join(srcDir, "missing.dll")
	writeFile(t, srcA, "content-A")
	writeFile(t, srcB, "content-B")
	writeFile(t, srcBad, "text")

	imported, err := ImportMods(paths, []string{srcA, srcB, srcBad, srcMissing})
	if err == nil {
		t.Fatalf("expected error for invalid/missing files")
	}
	if !strings.Contains(err.Error(), "readme.txt") || !strings.Contains(err.Error(), "missing.dll") {
		t.Errorf("error does not name all failures: %v", err)
	}
	modsDir := filepath.Join(gameDir, "mods")
	wantImported := []string{filepath.Join(modsDir, "modA.dll"), filepath.Join(modsDir, "modB.asi")}
	if !reflect.DeepEqual(imported, wantImported) {
		t.Errorf("imported = %#v, want %#v", imported, wantImported)
	}
	if b, err := os.ReadFile(filepath.Join(modsDir, "modA.dll")); err != nil || string(b) != "content-A" {
		t.Errorf("copied modA = %q, %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(modsDir, "modB.asi")); err != nil || string(b) != "content-B" {
		t.Errorf("copied modB = %q, %v", b, err)
	}

	// Existing file with the same name is not overwritten and is reported.
	writeFile(t, filepath.Join(modsDir, "modA.dll"), "keep-me")
	imported, err = ImportMods(paths, []string{srcA})
	if err == nil || !strings.Contains(err.Error(), "modA.dll") || !strings.Contains(err.Error(), "已存在") {
		t.Errorf("conflict error = %v", err)
	}
	if len(imported) != 0 {
		t.Errorf("imported on conflict = %#v, want empty", imported)
	}
	if b, _ := os.ReadFile(filepath.Join(modsDir, "modA.dll")); string(b) != "keep-me" {
		t.Errorf("existing mod was overwritten: %q", b)
	}

	// Two sources with the same name in one call: first imported, second conflict.
	otherDir := filepath.Join(tmp, "other")
	srcA2 := filepath.Join(otherDir, "modB.asi")
	writeFile(t, srcA2, "second")
	imported, err = ImportMods(paths, []string{srcA2})
	if err == nil {
		t.Errorf("existing modB conflict: want error")
	}
	if len(imported) != 0 {
		t.Errorf("modB conflict imported = %#v", imported)
	}

	// Import into explicit DARNER_MODS_DIR.
	custom := filepath.Join(tmp, "custom", "mods")
	env2 := Env{"LOCALAPPDATA": env["LOCALAPPDATA"], ModsDirVar: custom}
	paths2 := modTestPaths(gameDir, env2)
	imported, err = ImportMods(paths2, []string{srcB})
	if err != nil {
		t.Fatalf("import custom: %v", err)
	}
	if !reflect.DeepEqual(imported, []string{filepath.Join(custom, "modB.asi")}) {
		t.Errorf("custom imported = %#v", imported)
	}
}

func TestConfigModsDirRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "Local")
	env := Env{"LOCALAPPDATA": local}
	modsDir := filepath.Join(tmp, "MyMods")

	cfg := LauncherConfig{
		DarnerExe: filepath.Join(tmp, "Darner", "darner.exe"),
		GameDir:   filepath.Join(tmp, "Game"),
		ModsDir:   modsDir,
	}
	path, err := SaveConfig(env, local, cfg)
	if err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"mods_dir": "`+strings.ReplaceAll(modsDir, `\`, `\\`)+`"`) {
		t.Errorf("config.json missing mods_dir: %s", data)
	}
	got, _, exists, err := LoadConfig(env, local)
	if err != nil || !exists {
		t.Fatalf("LoadConfig exists=%v err=%v", exists, err)
	}
	if got.ModsDir != modsDir {
		t.Errorf("ModsDir round trip = %q, want %q", got.ModsDir, modsDir)
	}
	paths := DiscoverPaths(env, got)
	if paths.ModsDirOverride != modsDir {
		t.Errorf("DiscoverPaths ModsDirOverride = %q, want %q", paths.ModsDirOverride, modsDir)
	}

	// Empty mods_dir means automatic and is omitted from JSON.
	cfg.ModsDir = ""
	path, err = SaveConfig(env, local, cfg)
	if err != nil {
		t.Fatalf("SaveConfig empty: %v", err)
	}
	data, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"mods_dir"`) {
		t.Errorf("empty mods_dir should be omitted: %s", data)
	}
	got, _, _, err = LoadConfig(env, local)
	if err != nil || got.ModsDir != "" {
		t.Errorf("ModsDir after clearing = %q err=%v, want empty", got.ModsDir, err)
	}
}

func TestModsDirOverrideRestrictsListImportAndCreates(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "Game")
	env := Env{"LOCALAPPDATA": filepath.Join(tmp, "Local")}
	paths := modTestPaths(gameDir, env)

	// Default folders contain mods and a winmm proxy; they must be ignored
	// once a mods folder is selected.
	parentMods := filepath.Join(tmp, "mods")
	writeFile(t, filepath.Join(parentMods, "alpha.dll"), "alpha")
	writeFile(t, filepath.Join(tmp, "winmm.dll"), "proxy")

	selected := filepath.Join(tmp, "SelectedMods")
	paths.ModsDirOverride = selected
	if got := ModsDir(paths); got != selected {
		t.Errorf("ModsDir override = %q, want %q", got, selected)
	}
	if st, err := os.Stat(selected); err != nil || !st.IsDir() {
		t.Fatalf("ModsDir override did not create %s: %v", selected, err)
	}

	writeFile(t, filepath.Join(selected, "custom.dll"), "custom")
	writeFile(t, filepath.Join(selected, "trainer.asi.disabled"), "disabled")
	mods, err := ListMods(paths)
	if err != nil {
		t.Fatalf("ListMods: %v", err)
	}
	if len(mods) != 2 {
		t.Fatalf("ListMods with override = %#v, want 2 selected-dir entries", mods)
	}
	for _, m := range mods {
		if m.Dir != selected {
			t.Errorf("ListMods entry %+v outside selected dir %s", m, selected)
		}
	}

	// Import goes into the selected folder, not the default one.
	src := filepath.Join(tmp, "src")
	writeFile(t, filepath.Join(src, "imported.asi"), "payload")
	imported, err := ImportMods(paths, []string{filepath.Join(src, "imported.asi")})
	if err != nil {
		t.Fatalf("ImportMods override: %v", err)
	}
	wantImported := filepath.Join(selected, "imported.asi")
	if !reflect.DeepEqual(imported, []string{wantImported}) {
		t.Errorf("imported = %#v, want [%s]", imported, wantImported)
	}
	if _, err := os.Stat(filepath.Join(parentMods, "imported.asi")); !os.IsNotExist(err) {
		t.Errorf("import leaked into default mods folder")
	}

	// Enable/disable on a listed path stays in the selected folder.
	custom := filepath.Join(selected, "custom.dll")
	if err := SetModEnabled(custom, false); err != nil {
		t.Fatalf("SetModEnabled selected: %v", err)
	}
	if _, err := os.Stat(custom + ".disabled"); err != nil {
		t.Errorf("selected mod not disabled: %v", err)
	}
}

func TestModDirSummaryCoversAllSearchedFolders(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "Game")
	local := filepath.Join(tmp, "Local")
	paths := modTestPaths(gameDir, Env{"LOCALAPPDATA": local})
	writeFile(t, filepath.Join(gameDir, "mods", "a.dll"), "a")
	writeFile(t, filepath.Join(local, "darner", "mods", "old.dll"), "old")
	writeFile(t, filepath.Join(local, "darner", "mods", "old2.asi.disabled"), "old2")
	writeFile(t, filepath.Join(gameDir, "native", "mods", "n.dll"), "n")
	writeFile(t, filepath.Join(gameDir, "native", "mods", "notes.txt"), "x")

	summary, err := ModDirSummary(paths)
	if err != nil {
		t.Fatalf("ModDirSummary: %v", err)
	}
	counts := map[string]int{}
	for _, d := range summary {
		counts[d.Dir] = d.Count
	}
	if counts[filepath.Join(gameDir, "mods")] != 1 ||
		counts[filepath.Join(local, "darner", "mods")] != 2 ||
		counts[filepath.Join(gameDir, "native", "mods")] != 1 ||
		counts[filepath.Join(tmp, "mods")] != 0 {
		t.Errorf("summary counts = %#v", summary)
	}

	// With a custom folder selected, outside folders are still reported
	// (the game loads them) and the custom folder is marked Selected.
	selected := filepath.Join(tmp, "SelectedMods")
	writeFile(t, filepath.Join(selected, "custom.dll"), "c")
	paths.ModsDirOverride = selected
	summary, err = ModDirSummary(paths)
	if err != nil {
		t.Fatalf("ModDirSummary override: %v", err)
	}
	if len(summary) == 0 || summary[0].Dir != selected || !summary[0].Selected || summary[0].Count != 1 {
		t.Errorf("summary override head = %#v", summary)
	}
	outside := 0
	for _, d := range summary[1:] {
		outside += d.Count
	}
	if outside != 4 {
		t.Errorf("outside count = %d, want 4 (%#v)", outside, summary)
	}
	// Management list stays restricted to the custom folder.
	mods, err := ListMods(paths)
	if err != nil || len(mods) != 1 || mods[0].Dir != selected {
		t.Errorf("ListMods override = %#v err=%v", mods, err)
	}
}
