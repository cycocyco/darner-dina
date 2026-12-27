package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cycocyco/darner-dina/internal/core"
)

func TestPathStatusLightsInGuideAndOverview(t *testing.T) {
	// Onboarding guide: selected fixture paths are located (green) while a
	// missing executable is not (red).
	f := newUIFixture(t, fixtureOpts{
		withConfig: false,
		noGame:     true,
	})
	f.tt.Frame()
	if !f.tt.HasText("首次运行引导") {
		t.Fatalf("guide missing: %v", f.tt.Texts())
	}
	items := f.app.pathStatusItems()
	if len(items) != 5 {
		t.Fatalf("path items = %d, want 5", len(items))
	}
	if items[0].Located {
		t.Error("Darner 本体 should be 未定位 before selection")
	}
	if items[1].Located {
		t.Error("游戏目录 should be 未定位 with no game")
	}
	for _, label := range []string{"Darner 本体", "游戏目录", "数据目录", "缓存目录", "设置文件"} {
		if !f.tt.HasText(label) {
			t.Errorf("guide missing path row %q", label)
		}
	}
	if !f.tt.HasText("未定位") {
		t.Error("guide missing red 未定位 status")
	}

	// Overview path area: all five path rows are present with status dots.
	o := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	for _, label := range []string{
		"Darner 本体", "游戏目录", "数据目录", "缓存目录", "设置文件",
	} {
		if !o.tt.HasText(label) {
			t.Errorf("overview missing path row %q", label)
		}
	}
	if !o.tt.HasText("已定位") {
		t.Error("overview missing green 已定位 status")
	}
	if u := o.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestGraphicsIncludesAdvancedGroupsAndSearch(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("画面")
	seenTexts := map[string]bool{}
	for tab := 0; tab < len(graphicsTabLabels()); tab++ {
		f.app.graphicsTab.Set(tab)
		f.tt.Frame()
		for _, text := range f.tt.Texts() {
			seenTexts[text] = true
		}
	}
	f.app.graphicsTab.Set(graphicsTabCommon)
	f.tt.Frame()
	for _, text := range []string{
		"显示", "显示（附加）", "质量与世界", "通用与启动", "管线与缓存",
		"分辨率", "无边框全屏", "超分辨率", "DLSS 5 神经渲染",
		"纹理质量", "行人密度", "交通密度", "绘制距离",
		"NVAPI CPU-Visible VRAM (CVV)", "渲染比例 (游戏)", "时间性抗锯齿",
		"HDR（先在 Windows 开启）", "ReBAR", "Reverse ReBAR（小显存）",
		"曝光", "Gamma", "垂直同步间隔", "超级采样",
		"动态模糊上限", "动态模糊强度",
		"界面语言", "管线缓存目录",
	} {
		if !seenTexts[text] && !f.tt.HasText(text) {
			t.Errorf("graphics page missing %q", text)
		}
	}
	// Resolution and windowed/fullscreen mode must be adjacent in the same card.
	res, ok1 := f.tt.Find("分辨率")
	mode, ok2 := f.tt.Find("无边框全屏")
	if !ok1 || !ok2 {
		t.Fatalf("resolution/display mode rows missing: %v %v", ok1, ok2)
	}
	if dy := mode.Y - res.Y; dy <= 0 || dy > 120 {
		t.Errorf("分辨率 and 无边框全屏 not adjacent: dy=%v", dy)
	}

	// Every graphics/advanced schema key is grouped exactly once.
	seen := map[string]int{}
	for _, g := range graphicsSettingGroups() {
		for _, st := range g.Items {
			seen[st.Key]++
		}
	}
	for _, st := range core.Schema {
		if !st.OnPage(core.PageGraphics) && !st.OnPage(core.PageAdvanced) {
			continue
		}
		if seen[st.Key] != 1 {
			t.Errorf("graphics page schema key %q shown %d times", st.Key, seen[st.Key])
		}
	}

	// Search reaches the newly included advanced items.
	f.app.graphicsSearch.Set("行人密度")
	f.tt.Frame()
	if !f.tt.HasText("行人密度") || !f.tt.HasText("匹配 1 /") {
		t.Errorf("advanced search result missing: %v", f.tt.Texts())
	}
	for _, hidden := range []string{"超分辨率", "DLSS 5 神经渲染", "纹理质量"} {
		if f.tt.HasText(hidden) {
			t.Errorf("advanced search did not hide %q", hidden)
		}
	}
	// Search by key name of an advanced display item.
	f.app.graphicsSearch.Set("display_mode")
	f.tt.Frame()
	if !f.tt.HasText("无边框全屏") || !f.tt.HasText("匹配 1 / 4") || f.tt.HasText("纹理质量") {
		t.Errorf("key search failed for display_mode: %v", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestFrameGenCoversAllPageSchema(t *testing.T) {
	seen := map[string]int{}
	for _, g := range frameGenSettingGroups() {
		for _, st := range g.Items {
			seen[st.Key]++
		}
	}
	count := 0
	for _, st := range core.Schema {
		if !st.OnPage(core.PageFrameGen) {
			continue
		}
		count++
		if seen[st.Key] != 1 {
			t.Errorf("framegen key %q shown %d times", st.Key, seen[st.Key])
		}
	}
	if count == 0 {
		t.Fatal("no framegen schema keys")
	}
}

func TestChooseDarnerExeDialogAndValidation(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "Game")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameDir, core.GameExeName), []byte("game"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gameDir, "MicrosoftGame.config"),
		[]byte("<Game><TitleId>ABCD1234</TitleId></Game>"), 0o644); err != nil {
		t.Fatal(err)
	}
	versionedDir := filepath.Join(tmp, "Darner")
	if err := os.MkdirAll(versionedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	versioned := filepath.Join(versionedDir, "darner-v2026.12.26.01.exe")
	if err := os.WriteFile(versioned, []byte("dummy darner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := validateDarnerExeUI(versioned); err == nil || !strings.Contains(err.Error(), "改名为 darner.exe") {
		t.Fatalf("versioned darner exe = %v, want rename hint", err)
	}
	plain := filepath.Join(versionedDir, "darner.exe")
	if err := os.WriteFile(plain, []byte("dummy darner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := validateDarnerExeUI(plain); err != nil {
		t.Fatalf("plain darner.exe rejected: %v", err)
	}

	f := newUIFixture(t, fixtureOpts{
		withConfig: false,
		envExtra:   map[string]string{"DARNER_GAME_DIR": gameDir},
	})
	f.files = []string{plain}
	f.tt.Frame()
	f.click("选择 darner.exe…")
	if len(f.openCalls) != 1 {
		t.Fatalf("open dialog calls = %d", len(f.openCalls))
	}
	call := f.openCalls[0]
	if !strings.Contains(call.Title, "darner.exe") {
		t.Errorf("dialog title = %q", call.Title)
	}
	if len(call.Filters) == 0 || len(call.Filters[0].Extensions) != 1 ||
		!strings.EqualFold(call.Filters[0].Extensions[0], "exe") {
		t.Errorf("dialog filters = %+v", call.Filters)
	}
	if !strings.EqualFold(call.Filters[0].Name, "darner.exe") {
		t.Errorf("filter name = %q, want darner.exe", call.Filters[0].Name)
	}
	if f.app.cfg.DarnerExe != plain {
		t.Errorf("DarnerExe = %q, want %q", f.app.cfg.DarnerExe, plain)
	}
	if !f.tt.HasText("进入主界面") {
		t.Errorf("darner.exe not accepted by guide: %v", f.tt.Texts())
	}

	// A wrong file name asks for a rename to darner.exe.
	bad := filepath.Join(tmp, "not-an-exe.txt")
	if err := os.WriteFile(bad, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := validateDarnerExeUI(bad); err == nil {
		t.Fatal("non-exe file accepted")
	} else if !strings.Contains(err.Error(), "改名为 darner.exe") {
		t.Errorf("error lacks rename hint: %v", err)
	}
}
