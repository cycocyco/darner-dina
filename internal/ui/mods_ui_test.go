package ui

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/egoist/mygo"
)

func writeSizedFile(t *testing.T, path string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), n), 0o644); err != nil {
		t.Fatal(err)
	}
}

// seedMods creates mods across Darner's search folders: the parent mods
// folder wins over the folder beside darner.exe (shadowing), and the winmm
// proxy sits one folder above darner.exe's folder.
func seedMods(t *testing.T, f *uiFixture) (parentMods, exeMods string) {
	t.Helper()
	parentMods = filepath.Join(f.tmp, "mods")
	exeMods = filepath.Join(f.darnerDir, "mods")
	writeSizedFile(t, filepath.Join(parentMods, "alpha.dll"), 2560)
	writeSizedFile(t, filepath.Join(parentMods, "Common.dll"), 4800)
	writeSizedFile(t, filepath.Join(parentMods, "vicehook.dll"), 133120)
	writeSizedFile(t, filepath.Join(parentMods, "trainer.asi.disabled"), 14336)
	writeSizedFile(t, filepath.Join(exeMods, "common.dll"), 1024)
	writeSizedFile(t, filepath.Join(f.tmp, "winmm.dll"), 5120)
	return parentMods, exeMods
}

func TestModsPageLayoutAndLabels(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	parentMods, _ := seedMods(t, f)
	f.click("模组")
	for _, text := range []string{
		"模组管理", "全部禁用模组", "mods 目录", "导入模组…", "打开 mods 目录",
		"已安装模组", "alpha.dll", "vicehook.dll", "ViceHook 宿主", "winmm 代理",
		"被遮蔽（先到者生效）", "common.dll", "trainer.asi.disabled", "已禁用",
		parentMods, "2.5 KB",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("mods page missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	// The nav order is 概览/画面/帧生成/控制/模组/工具与日志/关于.
	ctrl, ok1 := f.tt.Find("控制")
	mods, ok2 := f.tt.Find("模组")
	tools, ok3 := f.tt.Find("工具与日志")
	if !ok1 || !ok2 || !ok3 || !(ctrl.Y < mods.Y && mods.Y < tools.Y) {
		t.Errorf("nav order wrong: 控制=%v 模组=%v 工具=%v", ctrl, mods, tools)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestModsInteractionsAndLock(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	parentMods, _ := seedMods(t, f)
	f.click("模组")

	// Enable/disable switch renames via the .disabled suffix.
	f.click("启用 alpha.dll")
	disabled := filepath.Join(parentMods, "alpha.dll.disabled")
	if _, err := os.Stat(disabled); err != nil {
		t.Fatalf("alpha.dll was not disabled: %v", err)
	}
	if !f.tt.HasText("已禁用「alpha.dll」") {
		t.Errorf("disable message missing: %v", f.tt.Texts())
	}
	f.click("启用 alpha.dll.disabled")
	if _, err := os.Stat(filepath.Join(parentMods, "alpha.dll")); err != nil {
		t.Fatalf("alpha.dll was not re-enabled: %v", err)
	}

	// Import: native multi-select, copies files into the effective mods dir.
	src := filepath.Join(f.tmp, "importsrc")
	writeSizedFile(t, filepath.Join(src, "newmod.asi"), 700)
	writeSizedFile(t, filepath.Join(src, "extra.dll"), 800)
	f.batches = [][]string{{
		filepath.Join(src, "newmod.asi"),
		filepath.Join(src, "extra.dll"),
	}}
	f.click("导入模组…")
	if len(f.openCalls) == 0 || !f.openCalls[len(f.openCalls)-1].Multiple {
		t.Errorf("import dialog did not request multiple selection: %+v", f.openCalls)
	}
	for _, name := range []string{"newmod.asi", "extra.dll"} {
		if _, err := os.Stat(filepath.Join(parentMods, name)); err != nil {
			t.Errorf("%s not imported into %s: %v", name, parentMods, err)
		}
	}
	if !f.tt.HasText("已导入 2 个模组") {
		t.Errorf("import message missing: %v", f.tt.Texts())
	}
	// Same-name import is refused without overwriting.
	f.batches = [][]string{{filepath.Join(src, "newmod.asi")}}
	f.click("导入模组…")
	if !f.tt.HasText("已存在同名文件") {
		t.Errorf("conflict message missing: %v", f.tt.Texts())
	}

	// Delete asks for confirmation, then uses the recycle-bin API (Linux
	// reports an explicit unsupported error and the file stays).
	common := filepath.Join(parentMods, "Common.dll")
	f.click("删除 Common.dll")
	if !f.tt.HasText("删除模组？") || !f.tt.HasText("回收站") {
		t.Errorf("delete confirmation missing: %v", f.tt.Texts())
	}
	f.click("取消")
	if _, err := os.Stat(common); err != nil {
		t.Fatalf("cancel deleted the mod: %v", err)
	}
	f.click("删除 Common.dll")
	f.click("删除到回收站")
	if _, err := os.Stat(common); err != nil {
		t.Fatalf("recycle-bin error should not delete on Linux: %v", err)
	}
	if !f.tt.HasText("删除模组失败") {
		t.Errorf("delete failure message missing: %v", f.tt.Texts())
	}

	// Open the effective mods folder.
	f.click("打开 mods 目录")
	if len(f.opened) == 0 || f.opened[len(f.opened)-1] != parentMods {
		t.Errorf("opened paths = %v, want %s", f.opened, parentMods)
	}

	// Master switch persists in launcher config and injects DARNER_NO_MODS=1.
	f.click("全部禁用模组")
	if !f.app.disableAllMods {
		t.Fatal("disable-all-mods not set")
	}
	cfgPath := filepath.Join(f.local, "darner-dina", "config.json")
	cfgData, err := os.ReadFile(cfgPath)
	if err != nil || !strings.Contains(string(cfgData), `"disable_all_mods": true`) {
		t.Errorf("config.json = %q err=%v", cfgData, err)
	}
	f.click("概览")
	f.click("开始游戏")
	if len(f.launchEnv) != 1 || len(f.launchEnv[0]) != 2 || f.launchEnv[0][0] != "DARNER_NO_MODS=1" || f.launchEnv[0][1] != "DARNER_DISPLAY_MODE=borderless" {
		t.Errorf("launch env = %v, want DARNER_NO_MODS=1 + DARNER_DISPLAY_MODE=borderless", f.launchEnv)
	}
	if !f.tt.HasText("已注入 DARNER_NO_MODS=1") {
		t.Errorf("launch message missing env note: %v", f.tt.Texts())
	}
	f.click("模组")
	f.click("全部禁用模组")
	f.click("概览")
	f.click("开始游戏")
	if len(f.launchEnv) != 2 || len(f.launchEnv[1]) != 1 || f.launchEnv[1][0] != "DARNER_DISPLAY_MODE=borderless" {
		t.Errorf("launch env after disabling master switch = %v", f.launchEnv)
	}

	// Game running locks the mods page.
	f.click("模组")
	f.app.setRunningForTest(true)
	f.tt.Frame()
	if !f.tt.HasText("模组管理已锁定") {
		t.Errorf("running lock banner missing: %v", f.tt.Texts())
	}
	_ = f.tt.Click("启用 alpha.dll")
	if _, err := os.Stat(filepath.Join(parentMods, "alpha.dll")); err != nil {
		t.Errorf("running lock allowed disabling a mod: %v", err)
	}
	_ = f.tt.Click("导入模组…")
	if _, err := os.Stat(filepath.Join(parentMods, "newmod.asi")); err != nil {
		t.Errorf("running lock removed existing mod: %v", err)
	}
	f.app.setRunningForTest(false)
	f.tt.Frame()
}

func envHasPrefix(env []string, prefix string) bool {
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return true
		}
	}
	return false
}

func TestModsDirSelectionRestoreAndLaunchEnv(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	parentMods, _ := seedMods(t, f)
	custom := filepath.Join(f.tmp, "CustomMods")
	writeSizedFile(t, filepath.Join(custom, "custom.dll"), 2048)
	writeSizedFile(t, filepath.Join(custom, "custom.asi.disabled"), 1024)

	var dirOpts []mygo.OpenDialogOptions
	f.app.opts.OpenDir = func(o mygo.OpenDialogOptions) ([]string, error) {
		dirOpts = append(dirOpts, o)
		return []string{custom}, nil
	}
	f.click("模组")
	for _, text := range []string{"当前生效模组目录", "选择目录…", "恢复自动", parentMods, "自动"} {
		if !f.tt.HasText(text) {
			t.Errorf("mods page missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	f.click("选择目录…")
	f.tt.Frame()
	if len(dirOpts) != 1 || !dirOpts[0].Directory {
		t.Fatalf("folder picker opts = %+v, want one Directory dialog", dirOpts)
	}
	if f.app.cfg.ModsDir != custom || f.app.paths.ModsDirOverride != custom {
		t.Fatalf("selected mods dir not applied: cfg=%q paths=%q", f.app.cfg.ModsDir, f.app.paths.ModsDirOverride)
	}
	cfg, _, _, err := core.LoadConfig(f.env, f.local)
	if err != nil || cfg.ModsDir != custom {
		t.Errorf("config.json mods_dir = %q err=%v, want %q", cfg.ModsDir, err, custom)
	}
	if !f.tt.HasText(custom) || !f.tt.HasText("手动选择") {
		t.Errorf("selected dir row missing: %v", f.tt.Texts())
	}
	if !f.tt.HasText("custom.dll") {
		t.Errorf("selected dir mods not listed: %v", f.tt.Texts())
	}
	if f.tt.HasText("alpha.dll") {
		t.Errorf("default mods folder still listed after selecting a dir: %v", f.tt.Texts())
	}

	// Import goes into the selected folder.
	src := filepath.Join(f.tmp, "importsrc")
	writeSizedFile(t, filepath.Join(src, "picked.asi"), 700)
	f.batches = [][]string{{filepath.Join(src, "picked.asi")}}
	f.click("导入模组…")
	if _, err := os.Stat(filepath.Join(custom, "picked.asi")); err != nil {
		t.Errorf("import did not land in selected dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(parentMods, "picked.asi")); !os.IsNotExist(err) {
		t.Errorf("import leaked into default mods dir")
	}

	// Enable/disable and delete operate on the selected folder.
	f.click("启用 custom.dll")
	if _, err := os.Stat(filepath.Join(custom, "custom.dll.disabled")); err != nil {
		t.Errorf("toggle did not act on selected dir: %v", err)
	}
	f.click("删除 custom.dll.disabled")
	if f.app.pendingDeleteMod.Path != filepath.Join(custom, "custom.dll.disabled") {
		t.Errorf("delete target = %q, want selected dir file", f.app.pendingDeleteMod.Path)
	}
	f.click("取消")

	// Launch injects DARNER_MODS_DIR=<selected>.
	f.click("概览")
	f.click("开始游戏")
	if len(f.launchEnv) == 0 || !envHasPrefix(f.launchEnv[len(f.launchEnv)-1], "DARNER_MODS_DIR="+custom) {
		t.Errorf("launch env = %v, want DARNER_MODS_DIR=%s", f.launchEnv, custom)
	}
	if !f.tt.HasText("已注入 DARNER_MODS_DIR=" + custom) {
		t.Errorf("launch message missing mods dir note: %v", f.tt.Texts())
	}

	// Tools receive the same paths override.
	var toolPaths core.Paths
	f.app.opts.RunTool = func(ctx context.Context, paths core.Paths, tool string, onLine func(string)) error {
		toolPaths = paths
		return nil
	}
	f.click("工具与日志")
	f.click("开始预编译着色器")
	if toolPaths.ModsDirOverride != custom {
		t.Errorf("tool paths ModsDirOverride = %q, want %q", toolPaths.ModsDirOverride, custom)
	}
	if !f.tt.HasText(custom) {
		t.Errorf("tools folder card does not show selected mods dir: %v", f.tt.Texts())
	}

	// Restore automatic: config cleared, default folder and mods return.
	f.click("模组")
	f.click("恢复自动")
	f.tt.Frame()
	if f.app.cfg.ModsDir != "" || f.app.paths.ModsDirOverride != "" {
		t.Fatalf("restore auto did not clear selection: cfg=%q paths=%q", f.app.cfg.ModsDir, f.app.paths.ModsDirOverride)
	}
	cfg, _, _, err = core.LoadConfig(f.env, f.local)
	if err != nil || cfg.ModsDir != "" {
		t.Errorf("config.json mods_dir after restore = %q err=%v, want empty", cfg.ModsDir, err)
	}
	if !f.tt.HasText(parentMods) || !f.tt.HasText("alpha.dll") || !f.tt.HasText("自动") {
		t.Errorf("automatic mods dir not restored: %v", f.tt.Texts())
	}
	f.click("概览")
	f.click("开始游戏")
	if envHasPrefix(f.launchEnv[len(f.launchEnv)-1], "DARNER_MODS_DIR=") {
		t.Errorf("launch env still injects mods dir after restore auto: %v", f.launchEnv)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}
