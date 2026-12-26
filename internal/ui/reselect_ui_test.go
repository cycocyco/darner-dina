package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cycocyco/darner-dina/internal/core"
)

// Every 环境检查 row carries a 重新选择 button; clicking one writes the
// manual path to config.json and reloads discovery.
func TestOverviewReselectButtons(t *testing.T) {
	tmp := t.TempDir()
	newData := filepath.Join(tmp, "NewData")
	if err := os.MkdirAll(newData, 0o755); err != nil {
		t.Fatal(err)
	}
	f := newUIFixture(t, fixtureOpts{
		withConfig: true, onboarded: true,
		dirQueue: []string{newData},
	})
	f.tt.Frame()
	for _, label := range []string{
		"重新选择Darner 本体", "重新选择游戏目录", "重新选择数据目录", "重新选择缓存目录",
		"重新选择设置文件", "重新选择DLSS 5 神经渲染文件", "重新选择D3D12 运行时", "重新选择DLSS 与 FSR 目录",
	} {
		if !f.tt.HasText(label) {
			t.Errorf("reselect button missing: %q", label)
		}
	}
	scrollToText(t, f.tt, "重新选择数据目录")
	f.click("重新选择数据目录")
	if f.app.cfg.DataDir != newData {
		t.Errorf("cfg.DataDir = %q, want %q", f.app.cfg.DataDir, newData)
	}
	cfg, _, _, err := core.LoadConfig(f.env, f.local)
	if err != nil || cfg.DataDir != newData {
		t.Errorf("config not persisted: %+v err=%v", cfg, err)
	}
	if f.app.paths.DataDir != newData {
		t.Errorf("paths.DataDir = %q, want %q", f.app.paths.DataDir, newData)
	}
}

// Reselecting the exe elsewhere clears the recorded independent dir and
// re-derives paths; while the game runs the buttons are locked.
func TestOverviewReselectExeAndRunningLock(t *testing.T) {
	tmp := t.TempDir()
	newDir := filepath.Join(tmp, "MovedDarner")
	newExe := filepath.Join(newDir, core.DarnerExeName)
	if err := os.MkdirAll(filepath.Join(newDir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newExe, make([]byte, 2<<20), 0o755); err != nil {
		t.Fatal(err)
	}
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.app.cfg.IndependentDir = f.darnerDir
	f.files = []string{newExe}
	f.tt.Frame()
	scrollToText(t, f.tt, "重新选择Darner 本体")
	f.click("重新选择Darner 本体")
	if f.app.cfg.DarnerExe != newExe {
		t.Errorf("cfg.DarnerExe = %q, want %q", f.app.cfg.DarnerExe, newExe)
	}
	if f.app.paths.DataDir != filepath.Join(newDir, "data") {
		t.Errorf("paths.DataDir = %q, want re-derived under new exe", f.app.paths.DataDir)
	}
	if !f.app.cfg.OnboardingDone {
		t.Error("reselect reset onboarding")
	}

	// Running lock: chooser refuses and config is untouched.
	f.app.setRunningForTest(true)
	f.files = []string{f.exe}
	f.app.chooseDarnerExe()
	if f.app.cfg.DarnerExe != newExe {
		t.Errorf("running lock failed: DarnerExe = %q", f.app.cfg.DarnerExe)
	}
	f.app.setRunningForTest(false)
}

// Settings-file reselect re-points the data directory; SDK reselect
// persists dlss_dir/fsr_dir.
func TestOverviewReselectSettingsAndSDK(t *testing.T) {
	tmp := t.TempDir()
	settings := filepath.Join(tmp, "data", "ABCD1234", core.SettingsFileName)
	if err := os.MkdirAll(filepath.Dir(settings), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(testSettings), 0o644); err != nil {
		t.Fatal(err)
	}
	sdkRoot := filepath.Join(tmp, "sdkroot")
	_ = os.MkdirAll(filepath.Join(sdkRoot, "dlss"), 0o755)
	_ = os.MkdirAll(filepath.Join(sdkRoot, "fsr"), 0o755)

	f := newUIFixture(t, fixtureOpts{
		withConfig: true, onboarded: true,
		dirQueue: []string{sdkRoot},
	})
	f.files = []string{settings}
	f.tt.Frame()
	scrollToText(t, f.tt, "重新选择设置文件")
	f.click("重新选择设置文件")
	wantData := filepath.Join(tmp, "data")
	if f.app.cfg.DataDir != wantData {
		t.Errorf("cfg.DataDir = %q, want %q", f.app.cfg.DataDir, wantData)
	}
	scrollToText(t, f.tt, "重新选择DLSS 与 FSR 目录")
	f.click("重新选择DLSS 与 FSR 目录")
	if f.app.cfg.DLSSDir != filepath.Join(sdkRoot, "dlss") || f.app.cfg.FSRDir != filepath.Join(sdkRoot, "fsr") {
		t.Errorf("sdk dirs = %q %q", f.app.cfg.DLSSDir, f.app.cfg.FSRDir)
	}
	cfg, _, _, err := core.LoadConfig(f.env, f.local)
	if err != nil || cfg.DLSSDir == "" || cfg.FSRDir == "" || cfg.DataDir != wantData {
		t.Errorf("config not persisted: %+v err=%v", cfg, err)
	}
}
