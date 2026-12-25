package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestControlsPageSchemaAndShortcutEntry(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("控制")
	for _, text := range []string{
		"控制", "控制配置文件", "已定位", "控制方案", "启用鼠标与键盘",
		"鼠标灵敏度", "鼠标 Y 轴反转", "反转滚轮滚动", "键位绑定", "快捷键速查",
		"F1 设置菜单", "查看完整速查",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("controls page missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	controlsPath := filepath.Join(f.titleDir, "controls.ini")

	// Switching the control profile writes controls.ini.
	f.click("控制方案")
	if !f.tt.HasText("经典 PC") {
		t.Fatalf("profile options not shown: %v", f.tt.Texts())
	}
	f.click("经典 PC")
	if got := f.read(controlsPath); !strings.Contains(got, "profile = classic") {
		t.Errorf("profile not written:\n%s", got)
	}

	// Toggling a schema switch writes controls.ini too.
	f.click("启用鼠标与键盘")
	if got := f.read(controlsPath); !strings.Contains(got, "enabled = 1") {
		t.Errorf("enabled not written:\n%s", got)
	}

	// The shortcut entry navigates to the tools page quick reference.
	scrollToText(t, f.tt, "查看快捷键速查")
	f.click("查看快捷键速查")
	if !f.tt.HasText("快捷键速查") || !f.tt.HasText("F3") || !f.tt.HasText("Ins") {
		t.Errorf("shortcut entry did not reach tools page: %v", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestAboutPageContentAndLinks(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("关于")
	for _, text := range []string{
		"关于", "darner-dina", "非官方", "第三方游戏外启动器", "应用版本",
		launcherVersion, "MyGo v1.0.0-beta.16", "GPL-3.0-or-later",
		"仓库与链接", darnerRepoURL, launcherRepoURL,
		"许可证", "GNU General Public License v3.0 or later",
		"非官方声明与上游致谢", "上游致谢", "Darner（TrustNo1/Darner",
		"SIL Open Font License 1.1",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("about page missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	f.click("打开 Darner 上游仓库")
	f.click("打开启动器 GitHub 仓库")
	if len(f.urls) != 2 || f.urls[0] != darnerRepoURL || f.urls[1] != launcherRepoURL {
		t.Errorf("about repo links = %v", f.urls)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestSettingsSearchFiltersGraphics(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("画面")
	if err := f.tt.Focus("搜索画面设置"); err != nil {
		t.Fatalf("focus search: %v", err)
	}
	f.tt.Type("动态模糊")
	f.tt.Frame()
	if !f.tt.HasText("动态模糊") || !f.tt.HasText("匹配 1 /") {
		t.Errorf("search results missing: %v", f.tt.Texts())
	}
	for _, hidden := range []string{"超分辨率", "DLSS 5 神经渲染", "启用神经渲染"} {
		if f.tt.HasText(hidden) {
			t.Errorf("search did not hide %q: %v", hidden, f.tt.Texts())
		}
	}
	// Search also matches descriptions, not only labels.
	f.app.graphicsSearch.Set("镜头移动")
	f.tt.Frame()
	if !f.tt.HasText("动态模糊") || f.tt.HasText("超分辨率") {
		t.Errorf("description search failed: %v", f.tt.Texts())
	}
	f.app.graphicsSearch.Set("zzzz-no-such")
	f.tt.Frame()
	if !f.tt.HasText("没有匹配「zzzz-no-such」的设置项。") {
		t.Errorf("empty result message missing: %v", f.tt.Texts())
	}
	f.app.graphicsSearch.Set("")
	f.tt.Frame()
	if !f.tt.HasText("超分辨率") || !f.tt.HasText("DLSS 5 神经渲染") {
		t.Errorf("clearing search did not restore page: %v", f.tt.Texts())
	}
	// Filtering does not break the underlying controls.
	f.click("动态模糊")
	settingsPath := filepath.Join(f.titleDir, "settings.ini")
	if got, _ := os.ReadFile(settingsPath); !strings.Contains(string(got), "motion_blur = on") {
		t.Errorf("control after search failed:\n%s", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestSettingsSearchFiltersFrameGen(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("帧生成")
	if err := f.tt.Focus("搜索帧生成设置"); err != nil {
		t.Fatalf("focus framegen search: %v", err)
	}
	f.tt.Type("光线重建预设")
	f.tt.Frame()
	if !f.tt.HasText("光线重建预设") || !f.tt.HasText("匹配 1 /") {
		t.Errorf("framegen search results missing: %v", f.tt.Texts())
	}
	for _, hidden := range []string{"帧生成类型", "NVIDIA Reflex", "DLSS 模型"} {
		if f.tt.HasText(hidden) {
			t.Errorf("framegen search did not hide %q: %v", hidden, f.tt.Texts())
		}
	}
	f.app.frameGenSearch.Set("")
	f.tt.Frame()
	if !f.tt.HasText("帧生成类型") || !f.tt.HasText("光线追踪") {
		t.Errorf("clearing framegen search did not restore: %v", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestFrameGenXeSSStatsNote(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("帧生成")
	const note = "Darner 官方尚未实现 XeSS 帧生成，选 XeSS 不会生成帧；自行注入的生成帧也不计入 Darner 帧率统计。DittoSR 帧生成需自备 dittosr 文件夹（amd_fidelityfx_dx12.dll）放在 darner.exe 旁。"
	if !f.tt.HasText(note) {
		t.Errorf("framegen page missing XeSS stats note: %v", f.tt.Texts())
	}
	if !f.tt.HasText("帧生成类型") {
		t.Errorf("framegen page missing frame_generator row: %v", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}
