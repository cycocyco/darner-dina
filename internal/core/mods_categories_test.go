package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestModCategoryFoldersFollowDarnerExe(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "Local")
	env := Env{"LOCALAPPDATA": local}

	gameDir := filepath.Join(tmp, "Game")
	paths := modTestPaths(gameDir, env)
	folders := ModCategoryFolders(paths)
	want := ModCategoryDirs{
		Scripts: filepath.Join(gameDir, "scripts"),
		Plugins: filepath.Join(gameDir, "bin", "plugins"),
		Stream:  filepath.Join(gameDir, "bin", "mods", "stream"),
	}
	if folders != want {
		t.Errorf("ModCategoryFolders = %#v, want %#v", folders, want)
	}

	// Listing every category of a fresh install is empty, error-free and
	// creates no folder.
	for _, cat := range []ModCategory{ModCategoryAll, ModCategoryScript, ModCategoryPlugin, ModCategoryStream, ModCategoryDLL} {
		items, err := ListModCategory(paths, cat)
		if err != nil {
			t.Fatalf("ListModCategory(%s): %v", cat, err)
		}
		if len(items) != 0 {
			t.Errorf("ListModCategory(%s) = %#v, want empty", cat, items)
		}
	}
	for _, dir := range []string{folders.Scripts, folders.Plugins, folders.Stream} {
		if _, err := os.Stat(dir); !os.IsNotExist(err) {
			t.Errorf("listing created category folder %s: %v", dir, err)
		}
	}

	// bin layout: Darner\bin\darner.exe -> folders hang off Darner\.
	binDir := filepath.Join(tmp, "Darner", "bin")
	binPaths := modTestPaths(binDir, env)
	gotBin := ModCategoryFolders(binPaths)
	wantBin := ModCategoryDirs{
		Scripts: filepath.Join(tmp, "Darner", "scripts"),
		Plugins: filepath.Join(tmp, "Darner", "bin", "plugins"),
		Stream:  filepath.Join(tmp, "Darner", "bin", "mods", "stream"),
	}
	if gotBin != wantBin {
		t.Errorf("ModCategoryFolders bin layout = %#v, want %#v", gotBin, wantBin)
	}

	// No darner.exe: no category folders and no error.
	empty := ModCategoryFolders(Paths{Env: env})
	if empty != (ModCategoryDirs{}) {
		t.Errorf("ModCategoryFolders without exe = %#v, want empty", empty)
	}
	if items, err := ListModCategory(Paths{Env: env}, ModCategoryAll); err != nil || len(items) != 0 {
		t.Errorf("ListModCategory without exe = %#v, err=%v", items, err)
	}
}

func TestListModCategoryAndToggleEntries(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "Game")
	env := Env{"LOCALAPPDATA": filepath.Join(tmp, "Local")}
	paths := modTestPaths(gameDir, env)

	scripts := filepath.Join(gameDir, "scripts")
	plugins := filepath.Join(gameDir, "bin", "plugins")
	stream := filepath.Join(gameDir, "bin", "mods", "stream")
	mods := filepath.Join(gameDir, "mods")
	writeFile(t, filepath.Join(scripts, "alpha.luau"), "script-a")
	writeFile(t, filepath.Join(scripts, "beta.luau.disabled"), "script-b")
	writeFile(t, filepath.Join(scripts, "notes.txt"), "ignored")
	writeFile(t, filepath.Join(plugins, "plugin.asi"), "asi")
	writeFile(t, filepath.Join(plugins, "off.asi.disabled"), "asi-off")
	writeFile(t, filepath.Join(plugins, "other.dll"), "ignored")
	writeFile(t, filepath.Join(stream, "world.rpf"), "stream-a")
	writeFile(t, filepath.Join(stream, "tex.rpf.disabled"), "stream-b")
	mkdir(t, filepath.Join(stream, "nested"))
	writeFile(t, filepath.Join(stream, "nested", "inside.rpf"), "ignored")
	writeFile(t, filepath.Join(mods, "old.dll"), "old")

	scriptsItems, err := ListModCategory(paths, ModCategoryScript)
	if err != nil {
		t.Fatalf("ListModCategory script: %v", err)
	}
	if len(scriptsItems) != 2 {
		t.Fatalf("scripts = %#v, want 2 entries", scriptsItems)
	}
	if scriptsItems[0].Name != "alpha.luau" || !scriptsItems[0].Enabled ||
		scriptsItems[0].Dir != scripts || scriptsItems[0].Category != ModCategoryScript {
		t.Errorf("script entry 0 = %+v", scriptsItems[0])
	}
	if scriptsItems[1].Name != "beta.luau.disabled" || scriptsItems[1].Enabled ||
		scriptsItems[1].Category != ModCategoryScript {
		t.Errorf("script entry 1 = %+v", scriptsItems[1])
	}

	pluginsItems, err := ListModCategory(paths, ModCategoryPlugin)
	if err != nil {
		t.Fatalf("ListModCategory plugin: %v", err)
	}
	if len(pluginsItems) != 2 || pluginsItems[0].Name != "off.asi.disabled" ||
		pluginsItems[1].Name != "plugin.asi" || pluginsItems[1].Category != ModCategoryPlugin {
		t.Errorf("plugins = %#v", pluginsItems)
	}

	streamItems, err := ListModCategory(paths, ModCategoryStream)
	if err != nil {
		t.Fatalf("ListModCategory stream: %v", err)
	}
	if len(streamItems) != 2 || streamItems[0].Name != "tex.rpf.disabled" ||
		streamItems[1].Name != "world.rpf" || streamItems[1].Category != ModCategoryStream {
		t.Errorf("stream = %#v", streamItems)
	}

	all, err := ListModCategory(paths, ModCategoryAll)
	if err != nil {
		t.Fatalf("ListModCategory all: %v", err)
	}
	wantOrder := []string{
		"alpha.luau", "beta.luau.disabled",
		"off.asi.disabled", "plugin.asi",
		"tex.rpf.disabled", "world.rpf",
		"old.dll",
	}
	var gotOrder []string
	for _, m := range all {
		gotOrder = append(gotOrder, m.Name)
	}
	if !reflect.DeepEqual(gotOrder, wantOrder) {
		t.Errorf("all category order = %#v, want %#v", gotOrder, wantOrder)
	}

	// Toggle scripts, plugins and stream files with the .disabled suffix.
	scriptPath := filepath.Join(scripts, "alpha.luau")
	if err := SetModEnabledForCategory(scriptPath, false, ModCategoryScript); err != nil {
		t.Fatalf("disable script: %v", err)
	}
	if _, err := os.Stat(scriptPath + ".disabled"); err != nil {
		t.Errorf("script not disabled: %v", err)
	}
	if err := SetModEnabled(scriptPath, true); err != nil {
		t.Fatalf("enable script via SetModEnabled: %v", err)
	}
	if _, err := os.Stat(scriptPath); err != nil {
		t.Errorf("script not re-enabled: %v", err)
	}
	streamPath := filepath.Join(stream, "world.rpf")
	if err := SetModEnabledForCategory(streamPath, false, ModCategoryStream); err != nil {
		t.Fatalf("disable stream: %v", err)
	}
	if _, err := os.Stat(streamPath + ".disabled"); err != nil {
		t.Errorf("stream not disabled: %v", err)
	}
	if err := SetModEnabled(streamPath, true); err != nil {
		t.Fatalf("enable stream via SetModEnabled: %v", err)
	}
	pluginPath := filepath.Join(plugins, "plugin.asi")
	if err := SetModEnabledForCategory(pluginPath, false, ModCategoryPlugin); err != nil {
		t.Fatalf("disable plugin: %v", err)
	}
	if _, err := os.Stat(pluginPath + ".disabled"); err != nil {
		t.Errorf("plugin not disabled: %v", err)
	}
}
