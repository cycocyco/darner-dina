package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cycocyco/darner-dina/internal/core"
	mgo "github.com/egoist/mygo/ui"
)

// installExpertSchema appends n synthetic Group=expert settings to the core
// schema for one test and returns a restore function. The real core colleague
// fills this group in parallel; the UI contract is only Group == "expert".
func installExpertSchema(t *testing.T, n int, pages []string) func() {
	t.Helper()
	orig := core.Schema
	base := make([]core.Setting, 0, len(orig))
	for _, st := range orig {
		if st.Group == expertGroup {
			continue
		}
		base = append(base, st)
	}
	added := make([]core.Setting, 0, n)
	for i := 0; i < n; i++ {
		num := i + 1
		added = append(added, core.Setting{
			Key:       fmt.Sprintf("expert_test_%02d", num),
			File:      core.KindSettings,
			FileLabel: "settings.ini",
			Section:   "picture",
			Label:     fmt.Sprintf("专家选项 %02d", num),
			About:     fmt.Sprintf("专家测试项 %02d：由源码自动收集", num),
			Kind:      core.KindSwitch,
			Choices:   []core.Choice{{Raw: "off", Label: "关"}, {Raw: "on", Label: "开"}},
			Default:   "off",
			Effect:    core.EffectStart,
			Pages:     pages,
			Group:     expertGroup,
		})
	}
	core.Schema = append(base, added...)
	return func() { core.Schema = orig }
}

// scrollToText scrolls the main content until label's box is inside the
// window so Tester.Click can reach it.
func scrollToText(t *testing.T, tt *mgo.Tester, label string) {
	t.Helper()
	for i := 0; i < 60; i++ {
		if r, ok := tt.Find(label); ok && r.Y >= 70 && r.Y+r.H <= windowHeight-10 {
			return
		}
		tt.Scroll(mgo.Point{X: 600, Y: 400}, 0, 120)
		tt.Frame()
	}
	t.Fatalf("could not scroll %q into view", label)
}

// scrollToTextNearTop scrolls label into the upper part of the window (used
// for the graphics screenshot so the expanded expert group is visible).
func scrollToTextNearTop(t *testing.T, tt *mgo.Tester, label string) {
	t.Helper()
	for i := 0; i < 120; i++ {
		r, ok := tt.Find(label)
		if ok && r.Y >= 80 && r.Y+r.H <= 200 {
			return
		}
		dy := float32(60)
		if ok && r.Y < 80 {
			dy = -60
		}
		tt.Scroll(mgo.Point{X: 600, Y: 400}, 0, dy)
		tt.Frame()
	}
	t.Fatalf("could not scroll %q near the top", label)
}

func TestExpertSettingsCollapsedByDefaultAndLazyRender(t *testing.T) {
	defer installExpertSchema(t, 81, []string{core.PageFrameGen})()
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("帧生成")

	if !f.tt.HasText("专家设置") {
		t.Fatalf("expert group header missing: %v", f.tt.Texts())
	}
	if !f.tt.HasText("81 项") {
		t.Errorf("expert item count missing: %v", f.tt.Texts())
	}
	for _, text := range []string{"自动收集自 Darner 源码"} {
		if !f.tt.HasText(text) {
			t.Errorf("expert warning %q missing", text)
		}
	}
	if !f.tt.HasText("折叠 专家设置") {
		t.Errorf("fold toggle label missing: %v", f.tt.Texts())
	}
	// Collapsed by default: the 81 rows are not built/rendered at all.
	for _, hidden := range []string{"专家选项 01", "专家选项 42", "专家选项 81"} {
		if f.tt.HasText(hidden) {
			t.Errorf("expert row %q rendered while collapsed", hidden)
		}
	}

	// Clicking the group header expands it and renders all 81 rows.
	scrollToText(t, f.tt, "专家设置")
	f.click("折叠 专家设置")
	f.tt.Frame()
	for _, shown := range []string{"专家选项 01", "专家选项 42", "专家选项 81"} {
		if !f.tt.HasText(shown) {
			t.Errorf("expert row/toggle %q missing after expand", shown)
		}
	}

	// Clicking again collapses and drops the rows from the tree.
	scrollToText(t, f.tt, "专家设置")
	f.click("折叠 专家设置")
	f.tt.Frame()
	if f.tt.HasText("专家选项 01") || f.tt.HasText("专家选项 81") {
		t.Errorf("expert rows still rendered after collapse")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestExpertSettingsSearchFindsAndAutoExpands(t *testing.T) {
	defer installExpertSchema(t, 81, []string{core.PageAdvanced})()
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("画面")

	// Search by label reaches a collapsed expert row and auto-expands it.
	f.app.graphicsSearch.Set("专家选项 42")
	f.tt.Frame()
	if !f.tt.HasText("专家选项 42") {
		t.Errorf("expert search result missing: %v", f.tt.Texts())
	}
	if !f.tt.HasText("匹配 1 / 81 项") {
		t.Errorf("expert match count missing: %v", f.tt.Texts())
	}
	if !f.tt.HasText("水面与系统") {
		t.Errorf("expert subgroup title missing: %v", f.tt.Texts())
	}
	for _, hidden := range []string{"专家选项 41", "专家选项 43", "超分辨率"} {
		if f.tt.HasText(hidden) {
			t.Errorf("search did not filter %q: %v", hidden, f.tt.Texts())
		}
	}

	// Search by key name works too.
	f.app.graphicsSearch.Set("expert_test_77")
	f.tt.Frame()
	if !f.tt.HasText("专家选项 77") || !f.tt.HasText("匹配 1 / 81 项") {
		t.Errorf("expert key search failed: %v", f.tt.Texts())
	}

	// Clearing the search returns to the common tab.
	f.app.graphicsSearch.Set("")
	f.tt.Frame()
	if !f.tt.HasText("超分辨率") {
		t.Errorf("common tab not restored: %v", f.tt.Texts())
	}
	if f.tt.HasText("专家选项 42") || f.tt.HasText("专家选项 77") {
		t.Errorf("expert rows still rendered after clearing search")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestExpertSettingsEditWritesIni(t *testing.T) {
	defer installExpertSchema(t, 81, []string{core.PageAdvanced})()
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("画面")
	f.app.graphicsTab.Set(graphicsTabWorld)
	f.tt.Frame()
	scrollToText(t, f.tt, "专家选项 01")
	f.click("专家选项 01")
	settingsPath := f.app.paths.SettingsFile
	if got := f.read(settingsPath); !strings.Contains(got, "expert_test_01 = on") {
		t.Errorf("expert switch did not write settings.ini:\n%s", got)
	}
	if !f.tt.HasText("已修改 1 项，自动保存") {
		t.Errorf("dirty counter not updated: %v", f.tt.Texts())
	}
}

func TestExpertGroupCoversAllExpertKeysOnce(t *testing.T) {
	// PageGraphics and PageAdvanced expert items both land on the graphics
	// page, each exactly once, and never leak into 其他.
	defer installExpertSchema(t, 81, []string{core.PageGraphics, core.PageAdvanced})()
	seen := map[string]int{}
	expertCount := 0
	for _, g := range graphicsSettingGroups() {
		for _, st := range g.Items {
			seen[st.Key]++
			if st.Group == expertGroup {
				expertCount++
			}
		}
	}
	if expertCount != 81 {
		t.Errorf("graphics expert items = %d, want 81", expertCount)
	}
	for _, st := range core.Schema {
		if !st.OnPage(core.PageGraphics) && !st.OnPage(core.PageAdvanced) {
			continue
		}
		if seen[st.Key] != 1 {
			t.Errorf("graphics schema key %q shown %d times", st.Key, seen[st.Key])
		}
	}
}

func TestExpertGroupOnFrameGenPage(t *testing.T) {
	defer installExpertSchema(t, 3, []string{core.PageFrameGen})()
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("帧生成")
	if !f.tt.HasText("专家设置") || !f.tt.HasText("3 项") {
		t.Fatalf("framegen expert group header missing: %v", f.tt.Texts())
	}
	if !f.tt.HasText("自动收集自 Darner 源码") {
		t.Errorf("framegen expert warning missing")
	}
	if f.tt.HasText("专家选项 01") {
		t.Errorf("framegen expert row rendered while collapsed")
	}
	scrollToText(t, f.tt, "专家设置")
	f.click("折叠 专家设置")
	f.tt.Frame()
	if !f.tt.HasText("专家选项 01") || !f.tt.HasText("专家选项 03") {
		t.Errorf("framegen expert rows missing after expand: %v", f.tt.Texts())
	}
	seen := map[string]int{}
	for _, g := range frameGenSettingGroups() {
		for _, st := range g.Items {
			seen[st.Key]++
		}
	}
	for _, st := range core.Schema {
		if st.OnPage(core.PageFrameGen) && seen[st.Key] != 1 {
			t.Errorf("framegen key %q shown %d times", st.Key, seen[st.Key])
		}
	}
}

func TestRealSchemaExpertGroupIntegration(t *testing.T) {
	// Expert items now live in their topic tabs on the graphics page,
	// grouped by subtopic instead of one collapsed mega-group.
	var expert []core.Setting
	for _, st := range core.Schema {
		if st.Group == expertGroup {
			expert = append(expert, st)
		}
	}
	if len(expert) == 0 {
		t.Skip("core schema has no Group=expert items")
	}
	seen := map[string]int{}
	for _, g := range graphicsSettingGroups() {
		for _, st := range g.Items {
			seen[st.Key]++
		}
	}
	for _, st := range expert {
		if seen[st.Key] != 1 {
			t.Errorf("expert key %q shown %d times on graphics page", st.Key, seen[st.Key])
		}
	}
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("画面")
	f.app.graphicsTab.Set(graphicsTabLighting)
	f.tt.Frame()
	if !f.tt.HasText("阴影") || !f.tt.HasText("光照与反射") {
		t.Fatalf("lighting expert subgroups missing: %v", f.tt.Texts())
	}
	if !f.tt.HasText("自动收集自 Darner 源码") {
		t.Errorf("real expert warning missing")
	}
	first := expert[0]
	// Search reaches the real expert rows across tabs.
	f.app.graphicsSearch.Set(first.Key)
	f.tt.Frame()
	if !f.tt.HasText(first.Label) {
		t.Errorf("real expert search failed: %v", f.tt.Texts())
	}
}

func TestGraphicsCardFoldPersists(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("画面")
	f.app.graphicsTab.Set(graphicsTabLighting)
	f.tt.Frame()
	if !strings.Contains(strings.Join(f.tt.Texts(), " "), "太阳阴影品质") {
		t.Fatalf("shadow rows missing before fold")
	}
	f.click("折叠 阴影")
	f.tt.Frame()
	if strings.Contains(strings.Join(f.tt.Texts(), " "), "太阳阴影品质") {
		t.Errorf("shadow rows still rendered after fold")
	}
	cfg, _, _, err := core.LoadConfig(f.app.env, f.app.base)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, k := range cfg.CollapsedCards {
		if k == "gfx-shadow" {
			found = true
		}
	}
	if !found {
		t.Errorf("fold not persisted: %v", cfg.CollapsedCards)
	}
	// Search force-expands folded cards.
	f.app.graphicsSearch.Set("太阳阴影品质")
	f.tt.Frame()
	if !strings.Contains(strings.Join(f.tt.Texts(), " "), "太阳阴影品质") {
		t.Errorf("search did not force-expand folded card")
	}
}

func TestFirstUseNoticeDismissPersists(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	if !strings.Contains(strings.Join(f.tt.Texts(), " "), "首次使用提示") {
		t.Fatalf("first-use notice missing")
	}
	f.click("关闭提示")
	f.tt.Frame()
	if strings.Contains(strings.Join(f.tt.Texts(), " "), "首次使用提示") {
		t.Errorf("first-use notice still shown after dismiss")
	}
	cfg, _, _, err := core.LoadConfig(f.app.env, f.app.base)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.FirstUseNoticeDismissed {
		t.Errorf("dismissal not persisted")
	}
}
