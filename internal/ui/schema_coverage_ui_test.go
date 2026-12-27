package ui

import (
	"strings"
	"testing"

	"github.com/cycocyco/darner-dina/internal/core"
	mgo "github.com/egoist/mygo/ui"
)

type uiPageSpec struct {
	nav   string
	pages []string
}

var uiPageSpecs = []uiPageSpec{
	{nav: "概览", pages: []string{core.PageOverview}},
	{nav: "画面", pages: []string{core.PageGraphics, core.PageAdvanced}},
	{nav: "帧生成", pages: []string{core.PageFrameGen}},
	{nav: "控制", pages: []string{core.PageControls}},
}

func pageBelongs(st core.Setting, pages []string) bool {
	for _, p := range pages {
		if st.OnPage(p) {
			return true
		}
	}
	return false
}

// renderedSettingKeysOnPage renders nav with both expert groups expanded and
// returns how many settingRow calls each schema key produced. The expert
// groups are opened before navigation so their rows are part of the same
// render pass. The graphics page cycles through its top tabs, collecting
// keys and visible labels from each.
func renderedSettingKeysOnPage(t *testing.T, spec uiPageSpec) (map[string]int, *uiFixture, map[string]bool) {
	t.Helper()
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.app.graphicsExpertOpen.Set(true)
	f.app.frameGenExpertOpen.Set(true)
	f.app.expandedCards["fg-expert"] = true
	// Move away from the initial overview before installing the hook so only
	// the target page's rows are recorded.
	f.click("关于")
	var keys []string
	settingRowHook = func(key string) { keys = append(keys, key) }
	defer func() { settingRowHook = nil }()
	f.click(spec.nav)
	f.tt.Frame()
	labels := map[string]bool{}
	collectLabels := func() {
		for _, st := range core.Schema {
			if f.tt.HasExactText(st.Label) {
				labels[st.Label] = true
			}
		}
	}
	collectLabels()
	if spec.nav == "画面" || spec.nav == "控制" {
		sig, n := f.app.graphicsTab, len(graphicsTabLabels())
		if spec.nav == "控制" {
			sig, n = f.app.controlsTab, len(controlsTabLabels())
		}
		for tab := 1; tab < n; tab++ {
			sig.Set(tab)
			f.tt.Frame()
			collectLabels()
		}
		settingRowHook = nil
		sig.Set(0)
		f.tt.Frame()
	}
	counts := map[string]int{}
	for _, k := range keys {
		counts[k]++
	}
	return counts, f, labels
}

func TestEverySchemaItemRenderedOnceOnItsPage(t *testing.T) {
	if len(core.Schema) == 0 {
		t.Fatal("empty schema")
	}
	// Every schema item must map to at least one UI page.
	for _, st := range core.Schema {
		if st.Key == "dlss5.enabled" {
			continue // mirrored copy of neural_rendering, intentionally hidden
		}
		covered := false
		for _, spec := range uiPageSpecs {
			if pageBelongs(st, spec.pages) {
				covered = true
				break
			}
		}
		if !covered {
			t.Errorf("schema key %q (pages %v) has no UI page", st.Key, st.Pages)
		}
	}
	// Every schema item appears on each page it belongs to exactly once and
	// never leaks onto a page it does not belong to.
	for _, spec := range uiPageSpecs {
		counts, f, labels := renderedSettingKeysOnPage(t, spec)
		for _, st := range core.Schema {
			want := 0
			if pageBelongs(st, spec.pages) {
				want = 1
			}
			// engine and console are drawn by the overview hero card rather
			// than settingRow; their labels are checked below.
			heroKey := spec.nav == "概览" && (st.Key == "engine" || st.Key == "console")
			if heroKey {
				if counts[st.Key] != 0 {
					t.Errorf("%s: hero key %q also rendered as a setting row (%d)", spec.nav, st.Key, counts[st.Key])
				}
				if !f.tt.HasExactText(st.Label) {
					t.Errorf("%s: hero key %q label %q missing", spec.nav, st.Key, st.Label)
				}
				continue
			}
			if counts[st.Key] != want {
				t.Errorf("%s: schema key %q rendered %d times, want %d", spec.nav, st.Key, counts[st.Key], want)
			}
			if want == 1 && !labels[st.Label] {
				t.Errorf("%s: schema key %q label %q not shown", spec.nav, st.Key, st.Label)
			}
		}
		for key, n := range counts {
			if n == 0 {
				continue
			}
			st, ok := core.SchemaSetting(key)
			if !ok {
				t.Errorf("%s: rendered unknown schema key %q", spec.nav, key)
				continue
			}
			if !pageBelongs(st, spec.pages) {
				t.Errorf("%s: schema key %q leaked onto wrong page", spec.nav, key)
			}
		}
	}
}

func TestSchemaGroupsCoverEachPageExactlyOnce(t *testing.T) {
	type pageGroups struct {
		nav    string
		pages  []string
		groups []settingsGroup
	}
	all := []pageGroups{
		{nav: "画面", pages: []string{core.PageGraphics, core.PageAdvanced}, groups: graphicsSettingGroups()},
		{nav: "帧生成", pages: []string{core.PageFrameGen}, groups: frameGenSettingGroups()},
		{nav: "控制", pages: []string{core.PageControls}, groups: controlsSettingGroups()},
	}
	for _, pg := range all {
		counts := map[string]int{}
		for _, g := range pg.groups {
			if len(g.Items) == 0 {
				t.Errorf("%s: empty group %q survived", pg.nav, g.Title)
			}
			for _, st := range g.Items {
				counts[st.Key]++
			}
		}
		for _, st := range core.Schema {
			want := 0
			if pageBelongs(st, pg.pages) {
				want = 1
			}
			if counts[st.Key] != want {
				t.Errorf("%s: group coverage for %q = %d, want %d", pg.nav, st.Key, counts[st.Key], want)
			}
		}
	}
	// Overview extras are grouped separately; engine/console stay in the hero.
	seen := map[string]bool{"engine": true, "console": true}
	for _, g := range overviewExtraSettingGroups() {
		for _, st := range g.Items {
			if seen[st.Key] {
				t.Errorf("overview extra group duplicated key %q", st.Key)
			}
			seen[st.Key] = true
			if !st.OnPage(core.PageOverview) {
				t.Errorf("overview extra group contains non-overview key %q", st.Key)
			}
		}
	}
	for _, st := range core.Schema {
		if st.OnPage(core.PageOverview) && !seen[st.Key] {
			t.Errorf("overview schema key %q not covered by hero or extra groups", st.Key)
		}
	}
}

func TestRawReflectionPlacedNearRayReconstruction(t *testing.T) {
	st, ok := core.SchemaSetting("rr_raw")
	if !ok {
		t.Fatal("rr_raw missing from schema")
	}
	if !st.OnPage(core.PageGraphics) || st.Group != core.GroupUpscale {
		t.Fatalf("rr_raw pages=%v group=%q, want graphics/upscale", st.Pages, st.Group)
	}
	var group settingsGroup
	found := false
	for _, g := range graphicsSettingGroups() {
		for _, it := range g.Items {
			if it.Key == "rr_raw" {
				group = g
				found = true
			}
		}
	}
	if !found {
		t.Fatal("rr_raw not rendered by graphics groups")
	}
	if group.Title != "超分辨率" {
		t.Errorf("rr_raw group title = %q, want 超分辨率", group.Title)
	}
	rayIdx, rawIdx := -1, -1
	for i, it := range group.Items {
		if it.Key == "ray_reconstruction" {
			rayIdx = i
		}
		if it.Key == "rr_raw" {
			rawIdx = i
		}
	}
	if rayIdx < 0 || rawIdx != rayIdx+1 {
		t.Errorf("rr_raw index = %d, ray_reconstruction index = %d; want rr_raw right after it", rawIdx, rayIdx)
	}

	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("画面")
	scrollToText(t, f.tt, "光线重建 (DLSS)")
	ray, ok1 := f.tt.Find("光线重建 (DLSS)")
	raw, ok2 := f.tt.Find("原始反射 (Beer RR)")
	if !ok1 || !ok2 {
		t.Fatalf("ray_reconstruction/rr_raw rows missing: %v %v", ok1, ok2)
	}
	if raw.Y <= ray.Y || raw.Y-ray.Y > 80 {
		t.Errorf("rr_raw is not adjacent below ray_reconstruction: ray=%v raw=%v", ray, raw)
	}
	// Search reaches the new item by key and label.
	f.app.graphicsSearch.Set("rr_raw")
	f.tt.Frame()
	if !f.tt.HasText("原始反射 (Beer RR)") || !f.tt.HasText("匹配 1 /") {
		t.Errorf("rr_raw key search failed: %v", f.tt.Texts())
	}
	f.app.graphicsSearch.Set("原始反射")
	f.tt.Frame()
	if !f.tt.HasText("原始反射 (Beer RR)") {
		t.Errorf("rr_raw label search failed: %v", f.tt.Texts())
	}
}

func TestNewSettingsGroupingAndSearch(t *testing.T) {
	// rr_raw is covered above; here check every schema key with a new menu_style
	// or advanced group has a readable card (not hidden) and key search works.
	for _, spec := range uiPageSpecs[1:] {
		f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
		f.click(spec.nav)
		f.tt.Frame()
		visible := map[string]bool{}
		collect := func() {
			for _, st := range core.Schema {
				if f.tt.HasExactText(st.Label) {
					visible[st.Label] = true
				}
			}
		}
		collect()
		if spec.nav == "画面" {
			for tab := 1; tab < len(graphicsTabLabels()); tab++ {
				f.app.graphicsTab.Set(tab)
				f.tt.Frame()
				collect()
			}
			f.app.graphicsTab.Set(graphicsTabDisplay)
			f.tt.Frame()
		}
		if spec.nav == "控制" {
			for tab := 1; tab < len(controlsTabLabels()); tab++ {
				f.app.controlsTab.Set(tab)
				f.tt.Frame()
				collect()
			}
			f.app.controlsTab.Set(controlsTabPad)
			f.tt.Frame()
		}
		for _, st := range core.Schema {
			if !pageBelongs(st, spec.pages) {
				continue
			}
			if !visible[st.Label] {
				// expert rows are collapsed by default on the graphics and
				// framegen pages; they are verified by the coverage test above.
				if st.Group == expertGroup {
					continue
				}
				t.Errorf("%s: schema label %q (%s) not visible", spec.nav, st.Label, st.Key)
			}
		}
		// Page scroll reaches the last schema item on the page.
		var last *core.Setting
		for i := range core.Schema {
			if pageBelongs(core.Schema[i], spec.pages) && core.Schema[i].Group != expertGroup {
				last = &core.Schema[i]
			}
		}
		if last != nil {
			scrollIntoViewLong(t, f.tt, last.Label)
			if !f.tt.HasExactText(last.Label) {
				t.Errorf("%s: could not scroll to last item %q", spec.nav, last.Label)
			}
		}
	}
}

// scrollIntoViewLong scrolls a potentially long page (many schema rows) until
// label is inside the window.
func scrollIntoViewLong(t *testing.T, tt *mgo.Tester, label string) {
	t.Helper()
	for i := 0; i < 400; i++ {
		if r, ok := tt.Find(label); ok && r.Y >= 70 && r.Y+r.H <= windowHeight-10 {
			return
		}
		tt.Scroll(mgo.Point{X: 600, Y: 400}, 0, 120)
		tt.Frame()
	}
	t.Fatalf("could not scroll %q into view", label)
}

func TestDlcOwnedGroupingWhenPresent(t *testing.T) {
	st, ok := core.SchemaSetting("dlc_owned")
	if !ok {
		t.Skip("dlc_owned not in schema yet (core second round pending)")
	}
	// It must belong to a rendered page and a readable group (not a fallback
	// "其他（...）" catch-all).
	belongs := false
	for _, spec := range uiPageSpecs {
		if !pageBelongs(st, spec.pages) {
			continue
		}
		belongs = true
		var groups []settingsGroup
		switch spec.nav {
		case "概览":
			groups = overviewExtraSettingGroups()
		case "画面":
			groups = graphicsSettingGroups()
		case "帧生成":
			groups = frameGenSettingGroups()
		case "控制":
			groups = controlsSettingGroups()
		}
		found := false
		for _, g := range groups {
			for _, it := range g.Items {
				if it.Key == "dlc_owned" {
					found = true
					if strings.HasPrefix(g.Title, "其他") {
						t.Errorf("%s: dlc_owned fell into catch-all group %q", spec.nav, g.Title)
					}
				}
			}
		}
		if !found {
			t.Errorf("%s: dlc_owned not found in page groups", spec.nav)
		}
	}
	if !belongs {
		t.Errorf("dlc_owned pages %v do not map to any UI page", st.Pages)
	}
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.app.graphicsExpertOpen.Set(true)
	f.app.frameGenExpertOpen.Set(true)
	f.app.expandedCards["fg-expert"] = true
	nav := "概览"
	if st.OnPage(core.PageGraphics) || st.OnPage(core.PageAdvanced) {
		nav = "画面"
	} else if st.OnPage(core.PageFrameGen) {
		nav = "帧生成"
	} else if st.OnPage(core.PageControls) {
		nav = "控制"
	}
	f.click(nav)
	if nav == "画面" {
		f.app.graphicsTab.Set(graphicsTabDisplay)
		f.tt.Frame()
	}
	scrollIntoViewLong(t, f.tt, st.Label)
	if !f.tt.HasText(st.Label) {
		t.Errorf("%s: dlc_owned label %q not shown", nav, st.Label)
	}
	// Search by key finds it on pages with a search bar.
	if nav == "画面" {
		f.app.graphicsSearch.Set("dlc_owned")
		f.tt.Frame()
		if !f.tt.HasText(st.Label) {
			t.Errorf("dlc_owned search missing: %v", f.tt.Texts())
		}
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestSchemaCoverageSummary(t *testing.T) {
	byPage := map[string]int{}
	for _, spec := range uiPageSpecs {
		for _, st := range core.Schema {
			if pageBelongs(st, spec.pages) {
				byPage[spec.nav]++
			}
		}
	}
	total := 0
	for _, n := range byPage {
		total += n
	}
	if total == 0 {
		t.Fatal("no schema items mapped")
	}
	// rrb belongs to both PageGraphics and PageAdvanced, which are the same
	// graphics UI page; count unique schema keys that map to a UI page.
	unique := map[string]bool{}
	for _, spec := range uiPageSpecs {
		for _, st := range core.Schema {
			if pageBelongs(st, spec.pages) {
				unique[st.Key] = true
			}
		}
	}
	if len(unique) != len(core.Schema)-1 {
		t.Errorf("schema keys with UI page = %d, total schema = %d", len(unique), len(core.Schema))
	}
	t.Logf("schema coverage: %d items; per page %v", len(core.Schema), byPage)
}
