package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/saves"
	"github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"
)

func TestToolsPageLayoutFoldersAndLatestLog(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	logDir := filepath.Join(f.app.paths.Home, "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(logDir, "darner-play-20261225-120000.log")
	if err := os.WriteFile(logPath, []byte("boot ok\nnative start\nlast line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.click("工具与日志")
	for _, text := range []string{
		"工具与日志", "Darner 工具", "预编译着色器", "清理着色器缓存", "打包日志", "XeSS 帧生成文件",
		"NVIDIA 着色器堆", "打开文件夹", "Darner 目录", "游戏目录", "data 目录",
		"cache 目录", "日志目录", "模组目录", "最新日志", "存档迁移", "迁移前会先备份",
		"快捷键速查", "F1", "F3", "F10",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("tools page missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	// Each folder tile opens the matching directory.
	for _, label := range []string{
		"打开 Darner 目录", "打开游戏目录", "打开 data 目录",
		"打开 cache 目录", "打开日志目录", "打开模组目录",
	} {
		f.click(label)
	}
	if len(f.opened) < 6 {
		t.Fatalf("folder buttons opened %v, want 6 entries", f.opened)
	}
	want := []string{
		f.app.paths.DarnerDir, f.app.paths.GameDir, f.app.paths.DataDir,
		f.app.paths.CacheDir, core.LogDir(f.app.paths), core.ModsDir(f.app.paths),
	}
	for i, w := range want {
		if w == "" || f.opened[i] != w {
			t.Errorf("opened[%d] = %q, want %q (all=%v)", i, f.opened[i], w, f.opened)
		}
	}
	// Latest log: in-page tail, path shown, message set.
	f.click("查看最新日志")
	for _, text := range []string{logPath, "boot ok", "native start", "last line"} {
		if !f.tt.HasText(text) {
			t.Errorf("latest log missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	if !f.tt.HasText("已读取最新日志尾部") {
		t.Errorf("latest log message missing: %v", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestLatestLogAbsentAndTailHelper(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("工具与日志")
	f.click("查看最新日志")
	if !f.tt.HasText("尚未找到 Darner 游玩日志") {
		t.Errorf("absent log notice missing: %v", f.tt.Texts())
	}
	path := filepath.Join(t.TempDir(), "big.log")
	var sb strings.Builder
	for i := 1; i <= 300; i++ {
		sb.WriteString(fmt.Sprintf("line-%03d\n", i))
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	tail, err := readLogTail(path, maxLatestLogBytes, 200)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(tail, "\n")
	if len(lines) != 200 {
		t.Errorf("tail lines = %d, want 200", len(lines))
	}
	if lines[0] != "line-101" || lines[len(lines)-1] != "line-300" {
		t.Errorf("unexpected tail boundaries: %q ... %q", lines[0], lines[len(lines)-1])
	}
}

func TestPreloadStreamingAndCancel(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	var toolsCalled []string
	f.app.opts.RunTool = func(ctx context.Context, paths core.Paths, tool string, onLine func(string)) error {
		toolsCalled = append(toolsCalled, tool)
		onLine("translating shader 1")
		onLine("pipeline built")
		return nil
	}
	f.click("工具与日志")
	f.click("开始预编译着色器")
	if len(toolsCalled) != 1 || toolsCalled[0] != core.ToolPreload {
		t.Fatalf("tools called = %v", toolsCalled)
	}
	for _, text := range []string{"translating shader 1", "pipeline built", "已完成：预编译着色器"} {
		if !f.tt.HasText(text) {
			t.Errorf("preload output missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	if f.app.toolRunning != "" || f.app.toolCancel != nil {
		t.Errorf("preload state not cleared: running=%q", f.app.toolRunning)
	}

	// Cancellation: the cancel button fires the stored context cancel func,
	// and the canceled result is reported and appended to the log.
	canceled := false
	f.app.toolRunning = core.ToolPreload
	f.app.toolCancel = func() { canceled = true }
	f.app.appendToolLog("> 预编译着色器")
	f.app.bump()
	f.tt.Frame()
	f.click("取消")
	if !canceled {
		t.Fatal("cancel button did not call cancel func")
	}
	f.app.finishTool(core.ToolPreload, "预编译着色器", context.Canceled)
	f.tt.Frame()
	if f.app.toolRunning != "" {
		t.Errorf("toolRunning after cancel = %q", f.app.toolRunning)
	}
	if !f.tt.HasText("已取消：预编译着色器") || !f.tt.HasText("已取消") {
		t.Errorf("cancel feedback missing: %v", f.tt.Texts())
	}

	// A hook returning context.Canceled also reports cancellation.
	f.app.opts.RunTool = func(ctx context.Context, paths core.Paths, tool string, onLine func(string)) error {
		return context.Canceled
	}
	f.click("开始预编译着色器")
	if !f.tt.HasText("已取消：预编译着色器") {
		t.Errorf("hook cancel feedback missing: %v", f.tt.Texts())
	}
}

func TestClearShadersConfirmationAndZipLogs(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	var calls []string
	f.app.opts.RunTool = func(ctx context.Context, paths core.Paths, tool string, onLine func(string)) error {
		calls = append(calls, tool)
		return nil
	}
	f.click("工具与日志")
	// First click opens the confirmation dialog, no tool runs yet.
	f.click("清理缓存…")
	if !f.tt.HasText("清理着色器缓存？") || len(calls) != 0 {
		t.Fatalf("confirmation not shown or ran early: calls=%v texts=%v", calls, f.tt.Texts())
	}
	f.click("取消")
	if len(calls) != 0 {
		t.Fatalf("cancel still ran tool: %v", calls)
	}
	f.click("清理缓存…")
	f.click("清理缓存")
	if len(calls) != 1 || calls[0] != core.ToolClearShaders {
		t.Fatalf("clear shaders calls = %v", calls)
	}
	if !f.tt.HasText("已完成：清理着色器缓存") {
		t.Errorf("clear feedback missing: %v", f.tt.Texts())
	}

	// zip-logs opens the log directory after completion.
	f.opened = nil
	f.click("开始打包日志")
	if len(calls) != 2 || calls[1] != core.ToolZipLogs {
		t.Fatalf("zip logs calls = %v", calls)
	}
	logDir := core.LogDir(f.app.paths)
	if len(f.opened) != 1 || f.opened[0] != logDir {
		t.Errorf("opened after zip-logs = %v, want [%s]", f.opened, logDir)
	}
	if !f.tt.HasText("日志已打包，已打开日志目录") {
		t.Errorf("zip feedback missing: %v", f.tt.Texts())
	}
	f.click("检查 NVIDIA 着色器堆状态")
	if len(calls) != 3 || calls[2] != core.ToolNVProfile {
		t.Fatalf("nv-profile calls = %v", calls)
	}
}

func TestToolsLockedWhileGameRunning(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	called := false
	f.app.opts.RunTool = func(ctx context.Context, paths core.Paths, tool string, onLine func(string)) error {
		called = true
		return nil
	}
	f.click("工具与日志")
	f.app.setRunningForTest(true)
	f.tt.Frame()
	if !f.tt.HasText("游戏运行中：工具执行与存档迁移已锁定") {
		t.Errorf("running lock notice missing: %v", f.tt.Texts())
	}
	_ = f.tt.Click("开始预编译着色器")
	_ = f.tt.Click("清理缓存…")
	_ = f.tt.Click("开始打包日志")
	if called {
		t.Error("tool ran while game was running")
	}
	if f.tt.HasText("清理着色器缓存？") {
		t.Error("clear confirmation opened while game was running")
	}
	// Opening folders stays available while the game runs.
	f.opened = nil
	f.click("打开 Darner 目录")
	if len(f.opened) != 1 {
		t.Errorf("folder open blocked while running: %v", f.opened)
	}
}

func TestSaveMigrationUI(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	src := filepath.Join(f.tmp, "vodka-saves")
	if err := os.MkdirAll(filepath.Join(src, "slot1"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "slot1", "save.dat"), []byte("new-save"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(f.titleDir, "saves")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "old.dat"), []byte("old-save"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.opts.OpenDir = func(opts mygo.OpenDialogOptions) ([]string, error) {
		return []string{src}, nil
	}
	f.click("工具与日志")
	// The target defaults to the current Darner saves folder.
	if !f.tt.HasText(dst) {
		t.Errorf("default save target missing: %v", f.tt.Texts())
	}
	f.tt.Scroll(mgo.Point{X: 600, Y: 500}, 0, 650)
	f.tt.Frame()
	f.click("选择源存档文件夹")
	if f.app.saveSrcDir != src {
		t.Fatalf("source = %q, want %q", f.app.saveSrcDir, src)
	}
	f.tt.Frame()
	f.click("开始迁移存档")
	if got, _ := os.ReadFile(filepath.Join(dst, "slot1", "save.dat")); string(got) != "new-save" {
		t.Errorf("migrated file = %q", got)
	}
	matches, _ := filepath.Glob(dst + ".bak-*")
	if len(matches) != 1 {
		t.Fatalf("backup dirs = %v", matches)
	}
	if got, _ := os.ReadFile(filepath.Join(matches[0], "old.dat")); string(got) != "old-save" {
		t.Errorf("backup content = %q", got)
	}
	for _, text := range []string{"已迁移 1 个文件", "已备份至", "存档迁移完成"} {
		if !f.tt.HasText(text) {
			t.Errorf("save result missing %q; texts=%v", text, f.tt.Texts())
		}
	}

	// Failure path reports the error.
	f.app.opts.MigrateSaves = func(srcDir, dstDir string) (saves.Result, error) {
		return saves.Result{}, errors.New("disk full")
	}
	f.app.startSaveMigration()
	f.tt.Frame()
	if !f.tt.HasText("迁移失败：disk full") {
		t.Errorf("migration error missing: %v", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestSaveMigrationLockedWhileRunning(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.app.setRunningForTest(true)
	f.app.saveSrcDir = filepath.Join(f.tmp, "src")
	f.click("工具与日志")
	f.app.startSaveMigration()
	f.tt.Frame()
	if f.app.saving {
		t.Error("migration started while game running")
	}
	if !f.tt.HasText("游戏运行中，已锁定存档迁移") {
		t.Errorf("running save lock message missing: %v", f.tt.Texts())
	}
}
