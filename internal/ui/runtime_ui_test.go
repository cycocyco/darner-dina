package ui

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cycocyco/darner-dina/internal/core"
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
	// uninstalled downloadable one does.
	if _, ok := f.tt.Find("下载 NVIDIA Streamline"); ok {
		t.Error("installed downloadable item should not show a download button")
	}
	if _, ok := f.tt.Find("下载 AMD FidelityFX FSR"); !ok {
		t.Error("uninstalled downloadable item is missing its download button")
	}
	if _, ok := f.tt.Find("下载 DLSS 5 神经渲染"); ok {
		t.Error("non-downloadable item should not show a download button")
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
		"Intel XeSS 帧生成", "Agility SDK (D3D12)", "运行时清单",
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
	f.app.opts.DownloadRuntime = func(paths core.Paths, id string, progress func(done, total int64)) error {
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
	f.app.opts.DownloadRuntime = func(paths core.Paths, id string, progress func(done, total int64)) error {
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
