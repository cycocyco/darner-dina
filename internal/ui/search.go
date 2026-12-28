package ui

import (
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"sort"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

type settingsGroup struct {
	Title         string
	Hint          string
	Items         []core.Setting
	Key           string // stable state key for collapsible groups
	Collapsible   bool
	Foldable      bool // user-foldable card, state persisted by Key
	DefaultFolded bool // foldable card that starts folded (expert groups)
	Tab           int  // graphics page top-tab index; 0 elsewhere
}

const (
	// expertGroup matches the schema Group used for settings collected
	// automatically from Darner's source but not verified one by one.
	expertGroup     = "expert"
	expertGroupHint = "以下项目自动收集自 Darner 源码。"
)

// settingGroupMeta gives the cards a title and hint for schema groups that
// are not claimed by an explicit page group. New menu_style/advanced groups
// still get a readable card instead of all piling into "其他".
var settingGroupMeta = map[string]struct {
	Title string
	Hint  string
}{
	"start":        {Title: "启动选项", Hint: "启动方式、主机与启动附加选项"},
	"startup":      {Title: "启动选项", Hint: "启动方式、主机与启动附加选项"},
	"launch":       {Title: "启动选项", Hint: "启动方式、主机与启动附加选项"},
	"general":      {Title: "通用与启动", Hint: "界面语言、启动行为、主机追加内容、截图与工具"},
	"layer":        {Title: "管线与缓存", Hint: "管线缓存与常驻内存"},
	"display":      {Title: "显示（附加）", Hint: "分辨率、帧率、同步与输出"},
	"quality":      {Title: "质量与世界", Hint: "纹理、密度、绘制距离与渲染比例"},
	"upscale":      {Title: "超分辨率", Hint: "超分、锐化与光线重建"},
	"dlss5":        {Title: "DLSS 5 神经渲染", Hint: "需要 nvngx_dlssnr.dll（276,162,560 字节）"},
	"framegen":     {Title: "帧生成", Hint: "帧生成、Reflex 与 Frame Warp"},
	"ray":          {Title: "光线与模型", Hint: "光线追踪、光照估算与模型"},
	"advanced":     {Title: "高级选项", Hint: "高级与实验性选项"},
	"experimental": {Title: "实验性选项", Hint: "实验性功能，改动前请先备份配置"},
	"gameplay":     {Title: "玩法与内容", Hint: "主机追加内容与游戏行为"},
	"content":      {Title: "内容与追加内容", Hint: "主机追加内容与游戏内容"},
	"ownership":    {Title: "内容与追加内容", Hint: "主机追加内容与游戏内容"},
	"panel":        {Title: "性能面板与 HUD", Hint: "F9 性能面板、HUD 与显示内容"},
	"performance":  {Title: "性能面板与 HUD", Hint: "F9 性能面板、HUD 与显示内容"},
	"stats":        {Title: "性能面板与 HUD", Hint: "F9 性能面板、HUD 与显示内容"},
	"hud":          {Title: "性能面板与 HUD", Hint: "F9 性能面板、HUD 与显示内容"},
	"memory":       {Title: "内存与预算", Hint: "显存、内存与流式预算"},
	"streaming":    {Title: "内存与预算", Hint: "显存、内存与流式预算"},
	"audio":        {Title: "音频", Hint: "音量与音频行为"},
	"input":        {Title: "手柄与输入", Hint: "手柄、键鼠与震动"},
	"controller":   {Title: "手柄与输入", Hint: "手柄、键鼠与震动"},
	"gamepad":      {Title: "手柄与输入", Hint: "手柄、键鼠与震动"},
	"menu":         {Title: "F1 菜单与界面", Hint: "F1 菜单布局、提示与界面行为"},
	"interface":    {Title: "F1 菜单与界面", Hint: "F1 菜单布局、提示与界面行为"},
	"ui":           {Title: "F1 菜单与界面", Hint: "F1 菜单布局、提示与界面行为"},
	"lighting":     {Title: "光照与阴影", Hint: "光照、阴影与光线追踪"},
	"raytracing":   {Title: "光线追踪", Hint: "光线追踪与光线重建"},
	"rt":           {Title: "光线追踪", Hint: "光线追踪与光线重建"},
	"video":        {Title: "画面与显示", Hint: "画面效果与显示行为"},
	"effects":      {Title: "画面效果", Hint: "后处理、暗角与天气效果"},
	"screenshot":   {Title: "截图", Hint: "截图保存位置与行为"},
	"achievements": {Title: "成就与暂停菜单", Hint: "成就与暂停菜单条目"},
	"misc":         {Title: "其他"},
	"other":        {Title: "其他"},
}

// normalizeGroup tolerates schema groups written as Go constant names
// ("GroupDisplay", "GroupStart") as well as their string values ("display",
// "start"), so explicit cards still claim them and new groups get the right
// title.
func normalizeGroup(g string) string {
	if strings.HasPrefix(g, "Group") && len(g) > len("Group") {
		rest := g[len("Group"):]
		if rest == "DLSS5" {
			return "dlss5"
		}
		return strings.ToLower(rest)
	}
	return g
}

// takeSettingsByKeys returns the named schema items in the given order and
// marks them as shown so no key is rendered twice on one page.
func takeSettingsByKeys(seen map[string]bool, keys ...string) []core.Setting {
	out := make([]core.Setting, 0, len(keys))
	for _, key := range keys {
		if seen[key] {
			continue
		}
		st, ok := core.SchemaSetting(key)
		if !ok {
			continue
		}
		seen[key] = true
		out = append(out, st)
	}
	return out
}

// takePageGroup returns a page/group's schema items in table order, skipping
// keys already shown in another group.
func takePageGroup(page, group string, seen map[string]bool) []core.Setting {
	out := make([]core.Setting, 0)
	want := normalizeGroup(group)
	for _, st := range core.Schema {
		if !st.OnPage(page) || normalizeGroup(st.Group) != want || seen[st.Key] {
			continue
		}
		seen[st.Key] = true
		out = append(out, st)
	}
	return out
}

// takeRemaining returns any page settings not yet claimed by a group, so
// adding schema keys never silently hides them from the UI.
func takeRemaining(pages []string, seen map[string]bool) []core.Setting {
	out := make([]core.Setting, 0)
	for _, st := range core.Schema {
		if seen[st.Key] {
			continue
		}
		for _, page := range pages {
			if st.OnPage(page) {
				seen[st.Key] = true
				out = append(out, st)
				break
			}
		}
	}
	return out
}

// takeRemainingGroups claims every still-unseen item on pages and splits it
// into cards by schema Group, so new schema groups show up with a sensible
// title instead of being flattened into one catch-all card. order lists the
// preferred group order; groups not listed follow in schema order.
func takeRemainingGroups(pages []string, seen map[string]bool, order []string, fallbackTitle string) []settingsGroup {
	itemsByGroup := map[string][]core.Setting{}
	var groupOrder []string
	for _, st := range core.Schema {
		if seen[st.Key] {
			continue
		}
		onPage := false
		for _, page := range pages {
			if st.OnPage(page) {
				onPage = true
				break
			}
		}
		if !onPage {
			continue
		}
		seen[st.Key] = true
		group := normalizeGroup(st.Group)
		if _, ok := itemsByGroup[group]; !ok {
			groupOrder = append(groupOrder, group)
		}
		itemsByGroup[group] = append(itemsByGroup[group], st)
	}
	var ordered []string
	added := map[string]bool{}
	for _, g := range order {
		if len(itemsByGroup[g]) > 0 && !added[g] {
			ordered = append(ordered, g)
			added[g] = true
		}
	}
	for _, g := range groupOrder {
		if !added[g] {
			ordered = append(ordered, g)
			added[g] = true
		}
	}
	groups := make([]settingsGroup, 0, len(ordered))
	for _, g := range ordered {
		meta, ok := settingGroupMeta[g]
		title := meta.Title
		if !ok || title == "" {
			title = fallbackTitle
			if title == "" {
				title = i18n.T("其他")
			}
			if g != "" && title == i18n.T("其他") {
				title = i18n.T("其他（") + g + "）"
			}
		}
		groups = append(groups, settingsGroup{
			Title: title,
			Hint:  meta.Hint,
			Items: itemsByGroup[g],
			Key:   g,
		})
	}
	return groups
}

// takeExpertSettings claims Group=expert items for the given pages. When
// includeUnpaged is true, expert items with no Pages entry are also claimed
// (the graphics page is the catch-all page for advanced settings).
func takeExpertSettings(pages []string, includeUnpaged bool, seen map[string]bool) []core.Setting {
	out := make([]core.Setting, 0)
	for _, st := range core.Schema {
		if normalizeGroup(st.Group) != expertGroup || seen[st.Key] {
			continue
		}
		if len(st.Pages) == 0 {
			if !includeUnpaged {
				continue
			}
		} else {
			onPage := false
			for _, p := range pages {
				if st.OnPage(p) {
					onPage = true
					break
				}
			}
			if !onPage {
				continue
			}
		}
		seen[st.Key] = true
		out = append(out, st)
	}
	return out
}

func nonEmptyGroups(groups []settingsGroup) []settingsGroup {
	out := make([]settingsGroup, 0, len(groups))
	for _, g := range groups {
		if len(g.Items) > 0 {
			out = append(out, g)
		}
	}
	return out
}

func settingMatches(st core.Setting, terms []string) bool {
	if len(terms) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		st.Label,
		st.LabelText(),
		settingDescription(st),
		st.About,
		st.AboutText(),
		st.Key,
	}, "\n"))
	for _, term := range terms {
		if !strings.Contains(haystack, term) {
			return false
		}
	}
	return true
}

func filterSettings(items []core.Setting, query string) []core.Setting {
	terms := strings.Fields(strings.ToLower(strings.TrimSpace(query)))
	if len(terms) == 0 {
		return items
	}
	out := make([]core.Setting, 0, len(items))
	for _, st := range items {
		if settingMatches(st, terms) {
			out = append(out, st)
		}
	}
	return out
}

func (a *App) settingsSearchBar(sig *mgo.Signal[string], label, placeholder string) {
	mgo.Row().
		Style(s.Width(s.Fill), s.Margin(14, 0, 0, 0), s.Align(s.Center)).
		Children(func() {
			input := mgo.TextInput(sig).
				Placeholder(placeholder).
				Label(label).
				Style(
					s.Width(s.Fill),
					s.Height(36),
					s.Padding(0, 12),
					s.Background(colCard),
					s.BorderWidth(1),
					s.BorderColor(colBorderStrong),
					s.Radius(9),
					s.FontSize(12.5),
					s.TextColor(colText),
				)
			_ = input
		})
}

func (a *App) filteredSettingCards(query *mgo.Signal[string], groups []settingsGroup) {
	mgo.Dynamic(func() {
		q := query.Get()
		trimmed := strings.TrimSpace(q)
		matchedAny := false
		for _, g := range groups {
			items := filterSettings(g.Items, q)
			if len(items) == 0 {
				if trimmed != "" {
					continue
				}
			}
			matchedAny = true
			hint := g.Hint
			if trimmed != "" {
				countHint := fmt.Sprintf(i18n.T("匹配 %d / %d 项"), len(items), len(g.Items))
				if hint != "" {
					hint = countHint + " · " + hint
				} else {
					hint = countHint
				}
			}
			if g.DefaultFolded && trimmed == "" {
				hint = fmt.Sprintf(i18n.T("%d 项"), len(items)) + " · " + hint
			}
			if g.Collapsible {
				a.collapsibleSettingCard(g, items, hint, trimmed != "")
			} else if g.Foldable {
				a.foldableSettingCard(g, items, hint, trimmed != "")
			} else {
				a.settingCard(g.Title, hint, items)
			}
		}
		if !matchedAny && trimmed != "" {
			card("", "", func() {
				mgo.Column().Style(s.Padding(14, 20), s.Gap(4)).Children(func() {
					mgo.Text(i18n.T("没有匹配「")+trimmed+i18n.T("」的设置项。")).
						Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText))
					mgo.Text(i18n.T("可按标签、说明或键名搜索；清空搜索框可查看全部设置。")).
						Style(s.FontSize(12), s.TextColor(colTextFaint), s.LineHeight(1.5))
				})
			})
		}
	})
}

// expertOpenSignal returns the expanded state for a page's expert group.
func (a *App) expertOpenSignal(key string) *mgo.Signal[bool] {
	if key == "framegen" {
		return a.frameGenExpertOpen
	}
	return a.graphicsExpertOpen
}

// collapsibleSettingCard renders the expert group header always, but builds
// the (potentially 80+) setting rows only while expanded. A non-empty search
// force-expands the group so matched rows are visible without an extra click.
func (a *App) collapsibleSettingCard(g settingsGroup, items []core.Setting, hint string, searching bool) {
	sig := a.expertOpenSignal(g.Key)
	mgo.Dynamic(func() {
		open := sig.Get()
		if g.Key != "framegen" && a.graphicsExpertOpen != nil && a.graphicsExpertOpen.Get() {
			open = true
		}
		expanded := open || (searching && len(items) > 0)
		toggle := i18n.T("展开")
		if expanded {
			toggle = i18n.T("收起")
		}
		if searching && len(items) > 0 {
			toggle = i18n.T("已自动展开")
		}
		mgo.Column().
			Style(
				s.Width(s.Fill),
				s.Margin(14, 0, 0, 0),
				s.Background(colCard),
				s.BorderWidth(1),
				s.BorderColor(colBorder),
				s.Radius(12),
			).
			Children(func() {
				// The hover fill must follow the card's rounded corners: the
				// whole card when collapsed, only its top when expanded. Without
				// this the fill is a square rectangle that sticks out of the
				// 12px-rounded card on hover.
				headerStyle := s.Of(
					s.Width(s.Fill),
					s.Padding(11, 20, 11, 20),
					s.Gap(8),
					s.Align(s.Center),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(colHoverStrong)),
				)
				if expanded {
					headerStyle = s.Of(headerStyle, s.Radius(12, 12, 0, 0))
				} else {
					headerStyle = s.Of(headerStyle, s.Radius(12))
				}
				mgo.Row().
					Label(g.Title).
					Style(headerStyle).
					OnClick(func() {
						if searching && len(items) > 0 {
							return
						}
						sig.Set(!sig.Peek())
					}).
					Children(func() {
						mgo.Text(g.Title).Style(
							s.FontSize(13),
							s.FontWeight(s.Semibold),
							s.TextColor(colTextDim),
							s.LetterSpacing(0.2),
							s.NoShrink(true),
						)
						mgo.Text(fmt.Sprintf(i18n.T("%d 项"), len(g.Items))).Style(
							s.FontSize(12),
							s.TextColor(colTextFaint),
							s.NoShrink(true),
						)
						if hint != "" {
							mgo.Text(hint).Style(
								s.FontSize(12),
								s.TextColor(colAmber),
								s.Grow(1),
								s.LineHeight(1.4),
							)
						}
						mgo.Text(toggle).Style(
							s.FontSize(12),
							s.FontWeight(s.Medium),
							s.TextColor(colTextMuted),
							s.NoShrink(true),
						)
					})
				if expanded {
					cardRows(func() {
						for i, st := range items {
							a.settingRow(st, i == len(items)-1)
						}
					})
				}
			})
	})
}

// foldableSettingCard is a normal full-width setting card with a fold
// arrow at the left of the title; the folded state persists in the launcher
// config. Searching force-expands so matches are never hidden.
func (a *App) foldableSettingCard(g settingsGroup, items []core.Setting, hint string, searching bool) {
	mgo.Dynamic(func() {
		_ = a.collapsedRev.Get()
		collapsed := a.cardFolded(g.Key, g.DefaultFolded) && !searching
		chevron := "▾"
		if collapsed {
			chevron = "▸"
		}
		mgo.Column().
			Style(
				s.Width(s.Fill),
				s.Margin(14, 0, 0, 0),
				s.Background(colCard),
				s.BorderWidth(1),
				s.BorderColor(colBorder),
				s.Radius(12),
			).
			Children(func() {
				mgo.Row().
					Style(s.Padding(11, 20, 0, 20), s.Gap(6), s.Align(s.Center)).
					Children(func() {
						// Plain clickable arrow, no button frame.
						mgo.Box().
							Label(i18n.T("折叠")+" "+i18n.T(g.Title)).
							Style(
								s.Width(18), s.Height(24), s.NoShrink(true),
								s.Padding(5, 0, 0, 0),
								s.Cursor(s.CursorPointer),
							).
							OnClick(func() { a.toggleCardFoldDefault(g.Key, g.DefaultFolded) }).
							Children(func() {
								mgo.Text(chevron).Style(s.FontSize(15), s.TextColor(colTextMuted))
							})
						mgo.Text(i18n.T(g.Title)).Style(
							s.FontSize(13), s.FontWeight(s.Semibold),
							s.TextColor(colTextDim), s.LetterSpacing(0.2),
							s.NoShrink(true),
						)
						if hint != "" {
							mgo.Text(i18n.T(hint)).Style(
								s.FontSize(12), s.TextColor(colTextFaint),
								s.Grow(1), s.MinWidth(0), s.LineHeight(1.4),
							)
						}
					})
				if !collapsed {
					cardRows(func() {
						for i, st := range items {
							a.settingRow(st, i == len(items)-1)
						}
					})
				} else {
					mgo.Box().Style(s.Height(11))
				}
			})
	})
}

func (a *App) cardFolded(key string, defaultFolded bool) bool {
	if a.collapsedCards[key] {
		return true
	}
	return defaultFolded && !a.expandedCards[key]
}

func (a *App) toggleCardFold(key string) {
	a.toggleCardFoldDefault(key, false)
}

func (a *App) toggleCardFoldDefault(key string, defaultFolded bool) {
	if a.collapsedCards == nil {
		a.collapsedCards = map[string]bool{}
	}
	if a.expandedCards == nil {
		a.expandedCards = map[string]bool{}
	}
	if a.cardFolded(key, defaultFolded) {
		delete(a.collapsedCards, key)
		a.expandedCards[key] = true
	} else {
		delete(a.expandedCards, key)
		a.collapsedCards[key] = true
	}
	a.cfg.CollapsedCards = a.cfg.CollapsedCards[:0]
	for k := range a.collapsedCards {
		a.cfg.CollapsedCards = append(a.cfg.CollapsedCards, k)
	}
	sort.Strings(a.cfg.CollapsedCards)
	a.cfg.ExpandedCards = a.cfg.ExpandedCards[:0]
	for k := range a.expandedCards {
		a.cfg.ExpandedCards = append(a.cfg.ExpandedCards, k)
	}
	sort.Strings(a.cfg.ExpandedCards)
	a.saveConfig()
	a.collapsedRev.Set(a.collapsedRev.Peek() + 1)
}

// foldableCard is the generic (non-settings) version of foldableSettingCard
// for functional pages such as tools: same arrow, same persistence.
func (a *App) foldableCard(key, title, hint string, body func()) {
	mgo.Dynamic(func() {
		_ = a.collapsedRev.Get()
		collapsed := a.collapsedCards[key]
		chevron := "▾"
		if collapsed {
			chevron = "▸"
		}
		mgo.Column().
			Style(
				s.Width(s.Fill),
				s.Margin(14, 0, 0, 0),
				s.Background(colCard),
				s.BorderWidth(1),
				s.BorderColor(colBorder),
				s.Radius(12),
			).
			Children(func() {
				mgo.Row().
					Style(s.Padding(11, 20, 0, 20), s.Gap(6), s.Align(s.Center)).
					Children(func() {
						mgo.Box().
							Label(i18n.T("折叠")+" "+title).
							Style(
								s.Width(18), s.Height(24), s.NoShrink(true),
								s.Padding(5, 0, 0, 0),
								s.Cursor(s.CursorPointer),
							).
							OnClick(func() { a.toggleCardFold(key) }).
							Children(func() {
								mgo.Text(chevron).Style(s.FontSize(15), s.TextColor(colTextMuted))
							})
						mgo.Text(title).Style(
							s.FontSize(13), s.FontWeight(s.Semibold),
							s.TextColor(colTextDim), s.LetterSpacing(0.2),
							s.NoShrink(true),
						)
						if hint != "" {
							mgo.Text(hint).Style(
								s.FontSize(12), s.TextColor(colTextFaint),
								s.Grow(1), s.MinWidth(0), s.LineHeight(1.4),
							)
						}
					})
				if !collapsed {
					body()
				} else {
					mgo.Box().Style(s.Height(11))
				}
			})
	})
}
