package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/egoist/mygo"
)

func TestMoveLocationStatus(t *testing.T) {
	independent := core.Paths{
		DarnerDir:      `D:\Darner`,
		Home:           `D:\Darner`,
		DataDir:        `D:\Darner\data`,
		CacheDir:       `D:\Darner\cache-next`,
		GameDir:        `D:\Games\GTA VI`,
		IndependentDir: `D:\Darner`,
	}
	if st := moveLocationStatus(independent); !st.Independent || st.Label != "已在独立目录" || !strings.Contains(st.Detail, `D:\Darner`) {
		t.Errorf("independent status = %+v", st)
	}
	notConfigured := independent
	notConfigured.IndependentDir = ""
	if st := moveLocationStatus(notConfigured); !st.Independent || st.Label != "已在独立目录" ||
		!strings.Contains(st.Detail, "不在游戏目录与 C 盘") {
		t.Errorf("not-configured status = %+v", st)
	}

	inGame := core.Paths{
		DarnerDir: `D:\Games\GTA VI\Darner`,
		Home:      `D:\Games\GTA VI\Darner`,
		DataDir:   `D:\Games\GTA VI\Darner\data`,
		CacheDir:  `D:\Games\GTA VI\Darner\cache-next`,
		GameDir:   `D:\Games\GTA VI`,
	}
	st := moveLocationStatus(inGame)
	if st.Independent || st.Label != "需要整理" || !strings.Contains(st.Detail, "游戏目录") {
		t.Errorf("in-game status = %+v", st)
	}

	onC := core.Paths{
		DarnerDir: `C:\Users\user\Darner`,
		Home:      `C:\Users\user\AppData\Local\darner`,
		DataDir:   `C:\Users\user\AppData\Local\darner\data`,
		CacheDir:  `C:\Users\user\AppData\Local\darner\cache-next`,
		GameDir:   `D:\Games\GTA VI`,
	}
	st = moveLocationStatus(onC)
	if st.Independent || st.Label != "需要整理" || !strings.Contains(st.Detail, "C 盘") {
		t.Errorf("C-drive status = %+v", st)
	}

	if st := moveLocationStatus(core.Paths{}); st.Label != "未定位" || st.Independent {
		t.Errorf("empty status = %+v", st)
	}
	if !movePathUnder(`d:\games\gta\darner`, `D:\Games\GTA`) {
		t.Error("movePathUnder should match Windows-style paths case-insensitively")
	}
	if movePathUnder(`D:\Games\GTA2`, `D:\Games\GTA`) {
		t.Error("movePathUnder matched a sibling prefix")
	}
	if got := moveKindLabel("dir"); got != "目录" {
		t.Errorf("dir kind label = %q", got)
	}
	if got := moveKindLabel("file"); got != "文件" {
		t.Errorf("file kind label = %q", got)
	}
}

func TestIndependentDirMoveFlow(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	target := filepath.Join(f.tmp, "StandaloneDarner")
	plan := core.MovePlan{
		TargetDir:  target,
		TotalBytes: 2048,
		Items: []core.MoveItem{
			{
				Src:   filepath.Join(f.darnerDir, "darner.exe"),
				Dst:   filepath.Join(target, "darner.exe"),
				Kind:  "darner",
				Bytes: 1024,
				Files: 1,
			},
			{
				Src:   filepath.Join(f.local, "darner", "data"),
				Dst:   filepath.Join(target, "data"),
				Kind:  "data",
				Bytes: 1024,
				Files: 3,
			},
		},
		Warnings: []string{"目标目录已有旧文件，将保留备份"},
	}
	var scanTargets []string
	var scanPaths core.Paths
	f.app.opts.ScanMove = func(paths core.Paths, targetDir string) (core.MovePlan, error) {
		scanTargets = append(scanTargets, targetDir)
		scanPaths = paths
		p := plan
		p.TargetDir = targetDir
		return p, nil
	}
	var execPlans []core.MovePlan
	newExe := filepath.Join(target, "darner.exe")
	f.app.opts.ExecuteMove = func(paths core.Paths, p core.MovePlan, progress func(done, total int64, current string)) error {
		execPlans = append(execPlans, p)
		progress(1024, p.TotalBytes, p.Items[0].Dst)
		progress(2048, p.TotalBytes, p.Items[1].Dst)
		// Simulate core updating the launcher config so reload() picks up the
		// new location.
		if err := os.MkdirAll(filepath.Dir(newExe), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(newExe, []byte("dummy darner"), 0o755); err != nil {
			return err
		}
		return nil
	}
	f.app.opts.OpenDir = func(mygo.OpenDialogOptions) ([]string, error) {
		return []string{target}, nil
	}

	f.click("工具与日志")
	scrollUntilInView(t, f.tt, "独立目录整理")
	for _, text := range []string{
		"独立目录整理",
		"把 Darner 文件从游戏目录与 C 盘归整到独立目录，之后启动自动指向该目录",
		"当前状态", "已在独立目录", "选择目标目录…", "回退日志",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("independent dir card missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	if !f.tt.HasText(f.darnerDir) {
		t.Errorf("current Darner path not shown: %v", f.tt.Texts())
	}

	scrollUntilInView(t, f.tt, "选择目标目录…")
	f.click("选择目标目录…")
	f.tt.Frame()
	if len(scanTargets) != 1 || scanTargets[0] != target {
		t.Fatalf("scan targets = %v, want [%s]", scanTargets, target)
	}
	if scanPaths.DarnerDir != f.darnerDir || scanPaths.GameDir != f.gameDir {
		t.Errorf("scan paths = %+v", scanPaths)
	}
	for _, text := range []string{
		"扫描清单", "2 项 · 总大小：2.0 KB", "Darner 本体", "1 个文件 · 1.0 KB",
		"数据目录", "3 个文件 · 1.0 KB", plan.Items[0].Src, plan.Items[1].Dst,
		"警告：目标目录已有旧文件，将保留备份", "确认移动…",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("scan plan missing %q; texts=%v", text, f.tt.Texts())
		}
	}

	// First click opens the secondary confirmation; nothing runs yet.
	scrollUntilInView(t, f.tt, "确认移动…")
	f.click("确认移动…")
	f.tt.Frame()
	if !f.tt.HasText("确认移动到独立目录？") || !f.tt.HasText("回退日志") || len(execPlans) != 0 {
		t.Fatalf("move confirmation missing or ran early: plans=%v texts=%v", execPlans, f.tt.Texts())
	}
	f.click("取消")
	if len(execPlans) != 0 {
		t.Fatalf("cancel still ran move: %v", execPlans)
	}

	f.click("确认移动…")
	f.click("确认移动")
	f.tt.Frame()
	if len(execPlans) != 1 || len(execPlans[0].Items) != len(plan.Items) {
		t.Fatalf("execute plans = %+v", execPlans)
	}
	if f.app.moveBusy {
		t.Error("moveBusy not cleared")
	}
	if f.app.paths.DarnerExe != newExe {
		t.Errorf("paths not refreshed after move: DarnerExe = %q, want %q", f.app.paths.DarnerExe, newExe)
	}
	if f.app.paths.IndependentDir != target || f.app.cfg.IndependentDir != target {
		t.Errorf("independent dir not saved/loaded: paths=%q cfg=%q", f.app.paths.IndependentDir, f.app.cfg.IndependentDir)
	}
	cfg, _, _, err := core.LoadConfig(f.env, f.local)
	if err != nil || cfg.IndependentDir != target {
		t.Errorf("config independent_dir = %q err=%v", cfg.IndependentDir, err)
	}
	for _, text := range []string{
		"移动完成：已整理 2 项", "回退日志已写入", "路径状态已刷新", "nv-profile",
		"管理员", "当前文件：" + plan.Items[1].Dst, "100%", "2.0 KB / 2.0 KB",
		"已在独立目录", "当前独立目录：" + target,
	} {
		if !f.tt.HasText(text) {
			t.Errorf("move completion missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestMoveScanAndExecuteErrors(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	target := filepath.Join(f.tmp, "StandaloneDarner")
	f.app.opts.OpenDir = func(mygo.OpenDialogOptions) ([]string, error) {
		return []string{target}, nil
	}
	f.app.opts.ScanMove = func(core.Paths, string) (core.MovePlan, error) {
		return core.MovePlan{}, errors.New("permission denied")
	}
	f.click("工具与日志")
	scrollUntilInView(t, f.tt, "独立目录整理")
	scrollUntilInView(t, f.tt, "选择目标目录…")
	f.click("选择目标目录…")
	f.tt.Frame()
	if !f.tt.HasText("扫描失败：permission denied") {
		t.Errorf("scan error missing: %v", f.tt.Texts())
	}
	if f.tt.HasText("确认移动…") {
		t.Error("confirm button shown after failed scan")
	}

	plan := core.MovePlan{
		TargetDir:  target,
		TotalBytes: 10,
		Items: []core.MoveItem{{
			Src: filepath.Join(f.darnerDir, "darner.exe"), Dst: filepath.Join(target, "darner.exe"),
			Kind: "darner", Bytes: 10, Files: 1,
		}},
	}
	f.app.opts.ScanMove = func(core.Paths, string) (core.MovePlan, error) {
		return plan, nil
	}
	scrollUntilInView(t, f.tt, "重新扫描")
	f.click("重新扫描")
	f.tt.Frame()
	if !f.tt.HasText("扫描清单") || f.app.movePlan == nil {
		t.Fatalf("rescan did not populate plan: %v", f.tt.Texts())
	}
	f.app.opts.ExecuteMove = func(core.Paths, core.MovePlan, func(int64, int64, string)) error {
		return errors.New("disk full")
	}
	scrollUntilInView(t, f.tt, "确认移动…")
	f.click("确认移动…")
	f.click("确认移动")
	f.tt.Frame()
	if !f.tt.HasText("移动失败：disk full") {
		t.Errorf("move error missing: %v", f.tt.Texts())
	}
	if f.app.moveBusy || f.app.movePlan == nil {
		t.Errorf("failed move state: busy=%v plan=%v", f.app.moveBusy, f.app.movePlan)
	}
}

func TestIndependentDirStatusAndLock(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	// Exercise the non-independent fallback status: paths are already safe
	// (outside the game folder and C:) even though no IndependentDir is set.
	f.app.paths.IndependentDir = ""
	f.app.paths.DarnerDir = filepath.Join(f.tmp, "Darner")
	f.app.paths.Home = filepath.Join(f.tmp, "Darner")
	f.app.paths.DataDir = filepath.Join(f.tmp, "Darner", "data")
	f.app.paths.CacheDir = filepath.Join(f.tmp, "Darner", "cache-next")
	target := filepath.Join(f.tmp, "StandaloneDarner")
	f.app.opts.OpenDir = func(mygo.OpenDialogOptions) ([]string, error) {
		return []string{target}, nil
	}
	emptyScan := false
	f.app.opts.ScanMove = func(core.Paths, string) (core.MovePlan, error) {
		emptyScan = true
		return core.MovePlan{TargetDir: target}, nil
	}
	f.click("工具与日志")
	scrollUntilInView(t, f.tt, "独立目录整理")
	if !f.tt.HasText("已在独立目录") || !f.tt.HasText("Darner 本体、data 与 cache 均不在游戏目录与 C 盘") {
		t.Errorf("independent status missing: %v", f.tt.Texts())
	}
	scrollUntilInView(t, f.tt, "选择目标目录…")
	f.click("选择目标目录…")
	f.tt.Frame()
	if !emptyScan || !f.tt.HasText("没有需要移动的项目") {
		t.Errorf("empty plan feedback missing: %v", f.tt.Texts())
	}
	if f.tt.HasText("确认移动…") {
		t.Error("confirm button shown for empty plan")
	}
	f.app.askMoveConfirm()
	f.tt.Frame()
	if f.app.moveConfirmOpen.Peek() {
		t.Error("confirmation opened for empty plan")
	}
	if !f.tt.HasText("没有可移动的项目") {
		t.Errorf("empty confirm message missing: %v", f.tt.Texts())
	}

	// Simulate paths inside the game directory and on C:.
	f.app.paths.DarnerDir = filepath.Join(f.gameDir, "Darner")
	f.app.paths.DataDir = `C:\Users\user\AppData\Local\darner\data`
	f.app.bump()
	f.tt.Frame()
	scrollUntilInView(t, f.tt, "独立目录整理")
	if !f.tt.HasText("需要整理") || !f.tt.HasText("游戏目录") || !f.tt.HasText("C 盘") {
		t.Errorf("need-organize status missing: %v", f.tt.Texts())
	}
	f.app.paths.IndependentDir = target
	f.app.bump()
	f.tt.Frame()
	scrollUntilInView(t, f.tt, "独立目录整理")
	if !f.tt.HasText("已在独立目录") || !f.tt.HasText("当前独立目录："+target) {
		t.Errorf("independent status missing: %v", f.tt.Texts())
	}

	// Running game locks all actions.
	f.app.moveTargetDir = target
	f.app.movePlan = &core.MovePlan{
		TargetDir: target, TotalBytes: 1,
		Items: []core.MoveItem{{Src: "a", Dst: "b", Kind: "darner", Bytes: 1, Files: 1}},
	}
	f.app.setRunningForTest(true)
	f.tt.Frame()
	scrollUntilInView(t, f.tt, "独立目录整理")
	if !f.tt.HasText("游戏运行中：独立目录整理已锁定") {
		t.Errorf("running lock notice missing: %v", f.tt.Texts())
	}
	scanned, executed := false, false
	f.app.opts.ScanMove = func(core.Paths, string) (core.MovePlan, error) {
		scanned = true
		return core.MovePlan{}, nil
	}
	f.app.opts.ExecuteMove = func(core.Paths, core.MovePlan, func(int64, int64, string)) error {
		executed = true
		return nil
	}
	f.app.chooseMoveTarget()
	f.app.startMoveScan()
	f.app.askMoveConfirm()
	f.app.confirmMove()
	f.app.startMove(*f.app.movePlan)
	f.tt.Frame()
	if scanned || executed {
		t.Errorf("move actions ran while game running: scanned=%v executed=%v", scanned, executed)
	}
	if f.app.moveConfirmOpen.Peek() {
		t.Error("move confirmation opened while game running")
	}
	if !strings.Contains(f.app.message(), "游戏运行中，已锁定独立目录整理") {
		t.Errorf("running lock message = %q", f.app.message())
	}
}
