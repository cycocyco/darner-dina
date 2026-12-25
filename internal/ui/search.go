package ui

import (
	"fmt"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

type settingsGroup struct {
	Title string
	Hint  string
	Items []core.Setting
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
			a.settingCard(g.Title, hint, items)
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
