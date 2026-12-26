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

func runtimeFixtureItems(f *uiFixture) []core.RuntimeItem {
	return []core.RuntimeItem{
		{
			ID: "nvidia-streamline", Name: "NVIDIA Streamline",
			Desc:      "Streamline SDK：DLSS 超分、帧生成与光线重建运行库",
			Installed: true, Version: "2.14.16",
			Path:   filepath.Join(f.darnerDir, "nvidia-sdk", "Streamline", "bin", "x64"),
			SizeMB: 27, Downloadable: true,
		},
		{
			ID: "amd-fidelityfx", Name: "AMD FidelityFX FSR",
			Desc:   "AMD FidelityFX FSR 运行库（三个 DLL 与许可文件）",
			Path:   filepath.Join(f.darnerDir, "amd-fidelityfx"),
			SizeMB: 18, Downloadable: true,
		},
		{
			ID: "dlss5-neural", Name: "DLSS 5 神经渲染",
			Desc:   "DLSS 5 神经渲染运行库 nvngx_dlssnr.dll",
			Path:   filepath.Join(f.darnerDir, "dlss5-compat"),
			SizeMB: 263, Downloadable: false,
			Note: "无公开下载源：请自行获取 nvngx_dlssnr.dll（276,162,560 字节）并放入该目录。",
		},
		{
			ID: "agility-sdk", Name: "D3D12 Agility SDK",
			Desc:      "D3D12 Agility SDK 核心组件",
			Installed: true, Version: "1.614.1",
			Path:   filepath.Join(f.darnerDir, "D3D12", "D3D12Core.dll"),
			SizeMB: 4, Downloadable: false,
			Note: "仅检测，不提供下载；随 Darner 或游戏目录一并部署。",
		},
	}
}

func TestRuntimePageLayoutAndNavOrder(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	items := runtimeFixtureItems(f)
	f.app.opts.ListRuntimes = func(core.Paths) []core.RuntimeItem { return items }
	f.click("运行时")

	// Nav order is 模组 / 运行时 / 工具与日志; the sidebar has 8 items.
	mods, ok1 := f.tt.Find("模组")
	runtimeNav, ok2 := f.tt.Find("运行时")
	tools, ok3 := f.tt.Find("工具与日志")
	if !ok1 || !ok2 || !ok3 || !(mods.Y < runtimeNav.Y && runtimeNav.Y < tools.Y) {
		t.Errorf("nav order wrong: 模组=%v 运行时=%v 工具=%v", mods, runtimeNav, tools)
	}
	for _, text := range []string{
		"运行时", "运行时清单", "已安装 2 / 4",
		"NVIDIA Streamline", "AMD FidelityFX FSR", "DLSS 5 神经渲染", "D3D12 Agility SDK",
		"Streamline SDK", "版本：2.14.16", "27 MB", "263 MB",
		"已安装", "未安装", "无公开下载源", "打开目标目录",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("runtime page missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	if !f.tt.HasText(items[2].Path) || !f.tt.HasText("仅检测，不提供下载") {
		t.Errorf("runtime paths/notes missing: %v", f.tt.Texts())
	}
	// Installed + downloadable items have no download button; the
	// uninstalled downloadable one does. Reuse is offered for every
	// reusable item (including installed and DLSS 5), but not Agility SDK.
	if _, ok := f.tt.Find("下载 NVIDIA Streamline"); ok {
		t.Error("installed downloadable item should not show a download button")
	}
	if _, ok := f.tt.Find("下载 AMD FidelityFX FSR"); !ok {
		t.Error("uninstalled downloadable item is missing its download button")
	}
	if _, ok := f.tt.Find("下载 DLSS 5 神经渲染"); ok {
		t.Error("non-downloadable item should not show a download button")
	}
	for _, label := range []string{
		"复用 NVIDIA Streamline", "复用 AMD FidelityFX FSR", "复用 DLSS 5 神经渲染",
	} {
		if _, ok := f.tt.Find(label); !ok {
			t.Errorf("reusable item missing its reuse button: %s", label)
		}
	}
	if _, ok := f.tt.Find("复用 D3D12 Agility SDK"); ok {
		t.Error("Agility SDK is detection-only and must not show a reuse button")
	}
	// Reuse sits beside download in the same row (secondary reuse, primary
	// download) rather than replacing it.
	reuseRect, ok1 := f.tt.Find("复用 AMD FidelityFX FSR")
	downloadRect, ok2 := f.tt.Find("下载 AMD FidelityFX FSR")
	if !ok1 || !ok2 {
		t.Fatalf("AMD reuse/download buttons missing: reuse=%v download=%v", ok1, ok2)
	}
	if downloadRect.Y >= reuseRect.Y+reuseRect.H || reuseRect.Y >= downloadRect.Y+downloadRect.H {
		t.Errorf("reuse %v and download %v are not side by side", reuseRect, downloadRect)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestRuntimePageWithCoreListRuntimes(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("运行时")
	for _, name := range []string{
		"NVIDIA Streamline / DLSS", "AMD FidelityFX FSR", "DLSS 5 神经渲染",
		"Intel XeSS 帧生成", "MFG 解锁（RTX 20/30）", "Agility SDK (D3D12)", "运行时清单",
	} {
		if !f.tt.HasText(name) {
			t.Errorf("runtime page missing core item %q; texts=%v", name, f.tt.Texts())
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestRuntimeProgressDisplay(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	items := runtimeFixtureItems(f)
	f.app.opts.ListRuntimes = func(core.Paths) []core.RuntimeItem { return items }
	f.click("运行时")

	f.app.downloadingID = "amd-fidelityfx"
	f.app.runtimePct.Set(430)
	f.app.setMessage("正在下载运行时「AMD FidelityFX FSR」…")
	f.app.bump()
	f.tt.Frame()
	if !f.tt.HasText("43%") || !f.tt.HasText("下载中…") {
		t.Errorf("progress display missing: %v", f.tt.Texts())
	}
	// The percentage follows the signal without rebuilding the page.
	f.app.runtimePct.Set(820)
	f.tt.Frame()
	if !f.tt.HasText("82%") {
		t.Errorf("progress did not update from signal: %v", f.tt.Texts())
	}
}

func TestRuntimeDownloadSuccessAndRetryAfterFailure(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	items := runtimeFixtureItems(f)
	installed := map[string]bool{"nvidia-streamline": true, "agility-sdk": true}
	var calls []string
	fail := false
	f.app.opts.ListRuntimes = func(core.Paths) []core.RuntimeItem {
		out := make([]core.RuntimeItem, len(items))
		for i, item := range items {
			item.Installed = installed[item.ID]
			out[i] = item
		}
		return out
	}
	f.app.opts.DownloadRuntime = func(paths core.Paths, id, source string, progress func(done, total int64)) error {
		calls = append(calls, id)
		progress(5, 10)
		progress(10, 10)
		if fail {
			return errors.New("校验失败")
		}
		installed[id] = true
		return nil
	}
	f.click("运行时")

	// Failure shows the error and leaves the item uninstalled.
	fail = true
	f.click("下载 AMD FidelityFX FSR")
	if len(calls) != 1 || calls[0] != "amd-fidelityfx" {
		t.Fatalf("download calls = %v", calls)
	}
	if !f.tt.HasText("下载失败：校验失败") || !f.tt.HasText("下载运行时「AMD FidelityFX FSR」失败：校验失败") {
		t.Errorf("failure message missing: %v", f.tt.Texts())
	}
	if f.app.downloadingID != "" || f.app.runtimePct.Peek() != 0 {
		t.Errorf("download state not cleared: id=%q pct=%d", f.app.downloadingID, f.app.runtimePct.Peek())
	}
	if installed["amd-fidelityfx"] {
		t.Error("failed download marked installed")
	}

	// Retrying clears the old error, installs, and refreshes the list.
	fail = false
	f.click("下载 AMD FidelityFX FSR")
	if len(calls) != 2 {
		t.Fatalf("retry calls = %v", calls)
	}
	if f.app.runtimeErr != "" || f.app.downloadingID != "" {
		t.Errorf("state after success: err=%q id=%q", f.app.runtimeErr, f.app.downloadingID)
	}
	if !installed["amd-fidelityfx"] {
		t.Error("successful download did not install")
	}
	if !f.tt.HasText("已安装运行时「AMD FidelityFX FSR」") || !f.tt.HasText("已安装 3 / 4") {
		t.Errorf("success state not refreshed: %v", f.tt.Texts())
	}
	if _, ok := f.tt.Find("下载 AMD FidelityFX FSR"); ok {
		t.Error("installed item still shows download button")
	}
}

func TestRuntimeOpenTargetDirAndRunningLock(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	items := runtimeFixtureItems(f)
	target := filepath.Join(f.tmp, "dlss-target")
	items[2].Path = target
	f.app.opts.ListRuntimes = func(core.Paths) []core.RuntimeItem { return items }
	downloads := 0
	f.app.opts.DownloadRuntime = func(paths core.Paths, id, source string, progress func(done, total int64)) error {
		downloads++
		return nil
	}
	f.click("运行时")

	f.click("打开 DLSS 5 神经渲染 目标目录")
	if len(f.opened) == 0 || f.opened[len(f.opened)-1] != target {
		t.Errorf("opened = %v, want %s", f.opened, target)
	}
	if st, err := os.Stat(target); err != nil || !st.IsDir() {
		t.Errorf("target dir was not created: %v", err)
	}

	// Game running locks downloads/replacements.
	f.app.setRunningForTest(true)
	f.tt.Frame()
	if !f.tt.HasText("运行时下载与替换已锁定") {
		t.Errorf("running lock banner missing: %v", f.tt.Texts())
	}
	_ = f.tt.Click("下载 AMD FidelityFX FSR")
	f.app.startRuntimeDownload(items[1])
	if downloads != 0 {
		t.Errorf("running lock allowed %d downloads", downloads)
	}
	if !f.tt.HasText("已锁定运行时下载与替换") {
		t.Errorf("locked message missing: %v", f.tt.Texts())
	}
	f.app.setRunningForTest(false)
	f.tt.Frame()
	f.click("下载 AMD FidelityFX FSR")
	if downloads != 1 {
		t.Errorf("unlocked download did not start: %d", downloads)
	}
}

func TestRuntimeReuseHelpText(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	items := runtimeFixtureItems(f)
	f.app.opts.ListRuntimes = func(core.Paths) []core.RuntimeItem { return items }
	f.click("运行时")
	if !f.tt.HasText(runtimeReuseTip) {
		t.Errorf("reuse explanation text missing: %v", f.tt.Texts())
	}
	if _, ok := f.tt.AccessNamed("运行时复用说明"); ok {
		t.Error("help icon should not exist; explanation is plain text")
	}
}

func TestRuntimeReuseFolderPickerFailureAndSuccess(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	items := runtimeFixtureItems(f)
	installed := map[string]bool{"nvidia-streamline": true, "agility-sdk": true}
	listCalls := 0
	f.app.opts.ListRuntimes = func(core.Paths) []core.RuntimeItem {
		listCalls++
		out := make([]core.RuntimeItem, len(items))
		for i, item := range items {
			item.Installed = installed[item.ID]
			out[i] = item
		}
		return out
	}
	type reuseCall struct{ id, src string }
	var calls []reuseCall
	var dialogs []mygo.OpenDialogOptions
	srcDir := filepath.Join(f.tmp, "existing-amd")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fail := true
	f.app.opts.OpenDir = func(o mygo.OpenDialogOptions) ([]string, error) {
		dialogs = append(dialogs, o)
		return []string{srcDir}, nil
	}
	f.app.opts.ReuseRuntime = func(paths core.Paths, id, src string) error {
		calls = append(calls, reuseCall{id: id, src: src})
		if fail {
			return errors.New("源文件夹缺少必要文件")
		}
		installed[id] = true
		return nil
	}
	f.click("运行时")
	beforeRefresh := listCalls

	// Failure keeps the row uninstalled and shows the reason inline.
	f.click("复用 AMD FidelityFX FSR")
	if len(dialogs) != 1 {
		t.Fatalf("folder dialogs = %d, want 1", len(dialogs))
	}
	d := dialogs[0]
	if !d.Directory {
		t.Error("reuse picker did not use a directory dialog")
	}
	if d.Title != "选择已有「AMD FidelityFX FSR」运行时所在的文件夹" {
		t.Errorf("folder dialog title = %q", d.Title)
	}
	if len(calls) != 1 || calls[0].id != "amd-fidelityfx" || calls[0].src != srcDir {
		t.Fatalf("reuse calls = %+v", calls)
	}
	if !f.tt.HasText("复用失败：源文件夹缺少必要文件") ||
		!f.tt.HasText("复用运行时「AMD FidelityFX FSR」失败：源文件夹缺少必要文件") {
		t.Errorf("inline reuse failure missing: %v", f.tt.Texts())
	}
	if f.app.reusingID != "" || f.app.reuseErrID != "amd-fidelityfx" ||
		f.app.reuseErr != "源文件夹缺少必要文件" {
		t.Errorf("failure state = reusingID=%q errID=%q err=%q",
			f.app.reusingID, f.app.reuseErrID, f.app.reuseErr)
	}
	if installed["amd-fidelityfx"] {
		t.Error("failed reuse marked item installed")
	}

	// Retry succeeds, refreshes the list, clears the error and turns the row
	// into installed state while keeping reuse as a secondary action.
	fail = false
	f.click("复用 AMD FidelityFX FSR")
	if len(calls) != 2 {
		t.Fatalf("retry calls = %+v", calls)
	}
	if !installed["amd-fidelityfx"] {
		t.Error("successful reuse did not install the runtime")
	}
	if listCalls <= beforeRefresh {
		t.Error("successful reuse did not refresh the runtime list")
	}
	if f.app.reusingID != "" || f.app.reuseErrID != "" || f.app.reuseErr != "" {
		t.Errorf("success state not cleared: %+v", f.app)
	}
	if !f.tt.HasText("已复用运行时「AMD FidelityFX FSR」。") || !f.tt.HasText("已安装 3 / 4") {
		t.Errorf("post-reuse refresh missing: %v", f.tt.Texts())
	}
	if f.tt.HasText("复用失败：源文件夹缺少必要文件") {
		t.Errorf("old reuse error was not cleared: %v", f.tt.Texts())
	}
	if _, ok := f.tt.Find("复用 AMD FidelityFX FSR"); !ok {
		t.Error("installed runtime lost its reuse (overwrite) button")
	}
	if _, ok := f.tt.Find("下载 AMD FidelityFX FSR"); ok {
		t.Error("installed runtime should not show a download button")
	}

	// Installed runtimes can be overwritten via reuse, and DLSS 5 supports
	// reuse even though it has no public download source.
	f.click("复用 NVIDIA Streamline")
	if len(calls) != 3 || calls[2].id != "nvidia-streamline" || calls[2].src != srcDir {
		t.Fatalf("overwrite calls = %+v", calls)
	}
	f.click("复用 DLSS 5 神经渲染")
	if len(calls) != 4 || calls[3].id != "dlss5-neural" || calls[3].src != srcDir {
		t.Fatalf("DLSS 5 reuse calls = %+v", calls)
	}
	if !f.tt.HasText("已安装 4 / 4") {
		t.Errorf("DLSS 5 reuse did not refresh installed count: %v", f.tt.Texts())
	}
}

func TestRuntimeReuseRunningLock(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	items := runtimeFixtureItems(f)
	f.app.opts.ListRuntimes = func(core.Paths) []core.RuntimeItem { return items }
	srcDir := filepath.Join(f.tmp, "existing-fsr")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dialogs, reuses := 0, 0
	f.app.opts.OpenDir = func(o mygo.OpenDialogOptions) ([]string, error) {
		dialogs++
		return []string{srcDir}, nil
	}
	f.app.opts.ReuseRuntime = func(core.Paths, string, string) error {
		reuses++
		return nil
	}
	f.click("运行时")

	f.app.setRunningForTest(true)
	f.tt.Frame()
	if !f.tt.HasText("运行时下载与替换已锁定（含复用") {
		t.Errorf("running lock banner missing reuse: %v", f.tt.Texts())
	}
	// Disabled button plus direct guard: neither opens a picker or copies.
	_ = f.tt.Click("复用 AMD FidelityFX FSR")
	f.app.startRuntimeReuse(items[1])
	f.app.runRuntimeReuse(items[1], srcDir)
	if dialogs != 0 || reuses != 0 {
		t.Errorf("running lock allowed dialogs=%d reuses=%d", dialogs, reuses)
	}
	if !f.tt.HasText("已锁定运行时下载与替换（含复用）") {
		t.Errorf("locked message missing: %v", f.tt.Texts())
	}
	if f.tt.HasText("复用中…") {
		t.Error("running lock should not enter reusing state")
	}

	f.app.setRunningForTest(false)
	f.tt.Frame()
	f.click("复用 AMD FidelityFX FSR")
	if dialogs != 1 || reuses != 1 {
		t.Errorf("unlocked reuse dialogs=%d reuses=%d, want 1/1", dialogs, reuses)
	}
}

func TestRuntimeReuseBusyDisablesDownload(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	items := runtimeFixtureItems(f)
	f.app.opts.ListRuntimes = func(core.Paths) []core.RuntimeItem { return items }
	downloads, reuses := 0, 0
	f.app.opts.DownloadRuntime = func(core.Paths, string, string, func(int64, int64)) error {
		downloads++
		return nil
	}
	f.app.opts.ReuseRuntime = func(core.Paths, string, string) error {
		reuses++
		return nil
	}
	f.click("运行时")
	f.app.reusingID = "amd-fidelityfx"
	f.app.bump()
	f.tt.Frame()
	if !f.tt.HasText("复用中…") {
		t.Errorf("in-flight reuse label missing: %v", f.tt.Texts())
	}
	_ = f.tt.Click("下载 AMD FidelityFX FSR")
	f.app.startRuntimeDownload(items[1])
	if downloads != 0 {
		t.Errorf("reuse in progress allowed %d downloads", downloads)
	}
	if !strings.Contains(strings.Join(f.tt.Texts(), "|"), "复用中…") {
		t.Errorf("reuse busy state missing: %v", f.tt.Texts())
	}
	f.app.reusingID = ""
	f.app.bump()
	f.tt.Frame()
	f.click("下载 AMD FidelityFX FSR")
	if downloads != 1 {
		t.Errorf("download did not resume after reuse ended: %d", downloads)
	}
	if reuses != 0 {
		t.Errorf("unexpected reuse calls: %d", reuses)
	}
}

func TestRuntimeReuseWithCoreReuseRuntime(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	srcDir := filepath.Join(f.tmp, "old-launcher", "amd-fidelityfx")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	required := []string{
		"amd_fidelityfx_loader_dx12.dll",
		"amd_fidelityfx_framegeneration_dx12.dll",
		"amd_fidelityfx_upscaler_dx12.dll",
	}
	for _, name := range required {
		if err := os.WriteFile(filepath.Join(srcDir, name), []byte("dll:"+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var dialogTitle string
	f.app.opts.OpenDir = func(o mygo.OpenDialogOptions) ([]string, error) {
		dialogTitle = o.Title
		return []string{srcDir}, nil
	}
	f.click("运行时")
	if _, ok := f.tt.Find("下载 AMD FidelityFX FSR"); !ok {
		t.Fatal("core-detected AMD runtime should start uninstalled and downloadable")
	}
	f.click("复用 AMD FidelityFX FSR")
	if dialogTitle != "选择已有「AMD FidelityFX FSR」运行时所在的文件夹" {
		t.Errorf("folder dialog title = %q", dialogTitle)
	}
	if !f.tt.HasText("已复用运行时「AMD FidelityFX FSR」。") || !f.tt.HasText("已安装 3 / 6") {
		t.Errorf("real core reuse did not refresh the page: %v", f.tt.Texts())
	}
	target := filepath.Join(f.darnerDir, "amd-fidelityfx")
	for _, name := range required {
		if _, err := os.Stat(filepath.Join(target, name)); err != nil {
			t.Errorf("reused file %s missing in %s: %v", name, target, err)
		}
	}
	if _, ok := f.tt.Find("下载 AMD FidelityFX FSR"); ok {
		t.Error("downloaded button still shown after real core reuse")
	}
	if _, ok := f.tt.Find("复用 AMD FidelityFX FSR"); !ok {
		t.Error("reuse button missing after real core reuse")
	}
}

func TestRuntimeDownloadSourcePicker(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	items := runtimeFixtureItems(f)
	f.app.opts.ListRuntimes = func(core.Paths) []core.RuntimeItem { return items }
	var gotSource string
	f.app.opts.DownloadRuntime = func(paths core.Paths, id, source string, progress func(done, total int64)) error {
		gotSource = source
		return nil
	}
	f.click("运行时")
	if !f.tt.HasText("下载源") || !f.tt.HasText("官方直连") || !f.tt.HasText("国内镜像加速") {
		t.Fatalf("download source picker missing: %v", f.tt.Texts())
	}
	if !f.tt.HasText("镜像为第三方加速服务，文件经 SHA256 校验，失败自动回退官方源。") {
		t.Errorf("mirror note missing: %v", f.tt.Texts())
	}
	f.click("国内镜像加速")
	if f.app.cfg.DownloadSource != core.DownloadSourceMirror {
		t.Fatalf("cfg download_source = %q", f.app.cfg.DownloadSource)
	}
	cfg, _, exists, err := core.LoadConfig(f.app.env, f.app.base)
	if err != nil || !exists || cfg.DownloadSource != core.DownloadSourceMirror {
		t.Fatalf("persisted cfg = %+v exists=%v err=%v", cfg, exists, err)
	}
	f.click("下载 AMD FidelityFX FSR")
	if gotSource != core.DownloadSourceMirror {
		t.Errorf("download source passed = %q, want mirror", gotSource)
	}
	f.click("官方直连")
	if f.app.cfg.DownloadSource != core.DownloadSourceOfficial {
		t.Errorf("cfg after switch back = %q", f.app.cfg.DownloadSource)
	}
}
