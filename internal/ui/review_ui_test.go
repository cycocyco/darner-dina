package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/profile"
	"github.com/cycocyco/darner-dina/internal/saves"
	"github.com/egoist/mygo"
)

func TestLaunchGuardWindow(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	now := time.Now()
	if !f.app.tryBeginLaunch(now) {
		t.Fatal("first launch should be allowed")
	}
	if f.app.tryBeginLaunch(now.Add(time.Second)) {
		t.Fatal("second launch inside guard window should be refused")
	}
	if !f.app.tryBeginLaunch(now.Add(launchGuardWindow + time.Second)) {
		t.Fatal("launch after guard window should be allowed")
	}
	f.app.setRunningForTest(true)
	if f.app.launching {
		t.Fatal("running detection should clear the launch guard")
	}
}

func TestStartGameBlockedWhileBusy(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.app.moveBusy = true
	f.app.onStartGame()
	if len(f.launches) != 0 {
		t.Fatalf("launched during move: %v", f.launches)
	}
	f.app.moveBusy = false
	f.app.saveBusy = "import"
	f.app.onStartGame()
	if len(f.launches) != 0 {
		t.Fatalf("launched during save import: %v", f.launches)
	}
	f.app.saveBusy = ""
	f.app.onStartGame()
	if len(f.launches) != 1 {
		t.Fatalf("launches = %v, want 1 after busy cleared", f.launches)
	}
}

func TestCommitSettingBlockedDuringMove(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	before := f.read(filepath.Join(f.titleDir, "menu_style.ini"))
	f.app.moveBusy = true
	f.app.commitSetting("engine", "classic")
	if got := f.read(filepath.Join(f.titleDir, "menu_style.ini")); got != before {
		t.Errorf("setting written during move:\n%s", got)
	}
}

func TestChoosePathsLockedWhileRunning(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true, dirQueue: []string{"/nonexistent-game"}})
	f.app.setRunningForTest(true)
	before := f.app.cfg.GameDir
	f.app.chooseGameDir()
	if f.app.cfg.GameDir != before {
		t.Errorf("game dir changed while running: %q -> %q", before, f.app.cfg.GameDir)
	}
	if !strings.Contains(f.app.message(), "锁定") {
		t.Errorf("message = %q, want lock notice", f.app.message())
	}
}

func TestDialogErrorSurfacesOnMainThread(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.app.opts.OpenFile = func(opts mygo.OpenDialogOptions) ([]string, error) {
		return nil, errors.New("dialog exploded")
	}
	f.app.chooseDarnerExe()
	if !strings.Contains(f.app.message(), "dialog exploded") {
		t.Errorf("message = %q, want dialog error", f.app.message())
	}
}

func TestSaveMigrationOverlapRefused(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	called := false
	f.app.opts.MigrateSaves = func(srcDir, dstDir string) (saves.Result, error) {
		called = true
		return saves.Result{}, nil
	}
	src := filepath.Join(f.tmp, "saves-src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	// Destination inside source: the copy would walk into itself.
	f.app.saveSrcDir = src
	f.app.saveDstDir = filepath.Join(src, "nested")
	f.app.startSaveMigration()
	if called {
		t.Fatal("migration ran with dst inside src")
	}
	// Source inside destination: backup rename would move the source away.
	f.app.saveSrcDir = filepath.Join(src, "nested")
	f.app.saveDstDir = src
	f.app.startSaveMigration()
	if called {
		t.Fatal("migration ran with src inside dst")
	}
	if !strings.Contains(f.app.message(), "相互包含") {
		t.Errorf("message = %q, want overlap notice", f.app.message())
	}
}

func TestProfileLibrarySkipsOversizeAndImportRefuses(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	dir, err := profilesDirFor(f.app.env, f.app.base)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(dir, "huge.ini")
	fh, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err := fh.Truncate(profile.MaxImportSize + 1); err != nil {
		t.Fatal(err)
	}
	_ = fh.Close()
	entries, err := loadProfileLibrary(f.app.env, f.app.base)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.ID == "huge" {
			t.Fatal("oversize profile file was loaded into the library")
		}
	}
	// Import path refuses before reading the whole file.
	f.app.opts.OpenFile = func(opts mygo.OpenDialogOptions) ([]string, error) {
		return []string{big}, nil
	}
	f.app.onImportProfileClick()
	if f.app.pendingImport != nil {
		t.Fatal("oversize import produced a pending profile")
	}
	if !strings.Contains(f.app.message(), "1 MiB") {
		t.Errorf("message = %q, want size limit notice", f.app.message())
	}
}

func TestReloadInvalidatesMovePlan(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.app.movePlan = &core.MovePlan{TargetDir: f.tmp}
	f.app.reload()
	if f.app.movePlan != nil {
		t.Fatal("stale move plan survived reload")
	}
}
