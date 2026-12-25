package ui

import (
	"fmt"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

type settingsGroup struct {
	Title       string
	Hint        string
	Items       []core.Setting
	Key         string // stable state key for collapsible groups
	Collapsible bool
}

const (
	// expertGroup matches the schema Group used for settings collected
	// automatically from Darner's source but not verified one by one.
	expertGroup     = "expert"
	expertGroupHint = "以下项目自动收集自 Darner 源码，作者未逐项验证，改动风险自担。"
)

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
	for _, st := range core.Schema {
		if !st.OnPage(page) || st.Group != group || seen[st.Key] {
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

// takeExpertSettings claims Group=expert items for the given pages. When
// includeUnpaged is true, expert items with no Pages entry are also claimed
// (the graphics page is the catch-all page for advanced settings).
func takeExpertSettings(pages []string, includeUnpaged bool, seen map[string]bool) []core.Setting {
	out := make([]core.Setting, 0)
	for _, st := range core.Schema {
		if st.Group != expertGroup || seen[st.Key] {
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
		settingDescription(st),
		st.About,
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
				countHint := fmt.Sprintf("匹配 %d / %d 项", len(items), len(g.Items))
				if hint != "" {
					hint = countHint + " · " + hint
				} else {
					hint = countHint
				}
			}
			if g.Collapsible {
				a.collapsibleSettingCard(g, items, hint, trimmed != "")
			} else {
				a.settingCard(g.Title, hint, items)
			}
		}
		if !matchedAny && trimmed != "" {
			card("", "", func() {
				mgo.Column().Style(s.Padding(14, 20), s.Gap(4)).Children(func() {
					mgo.Text("没有匹配「"+trimmed+"」的设置项。").
						Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText))
					mgo.Text("可按标签、说明或键名搜索；清空搜索框可查看全部设置。").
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
		expanded := open || (searching && len(items) > 0)
		toggle := "展开"
		if expanded {
			toggle = "收起"
		}
		if searching && len(items) > 0 {
			toggle = "已自动展开"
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
						mgo.Text(fmt.Sprintf("%d 项", len(g.Items))).Style(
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
