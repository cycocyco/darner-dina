package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// shortcutItem is one row of the quick-reference card. The content mirrors
// ~/workspace/projects/darner-launcher/SHORTCUTS.md (lee, 2026-12-25); it is
// embedded here so the shipped Windows exe does not depend on a development
// path at runtime.
type shortcutItem struct {
	Keys string
	Desc string
}

var shortcutItems = []shortcutItem{
	{"F1", "Darner 设置菜单（专家模式里有原始反射、8G 显存保护等深层开关；菜单内有搜索框）"},
	{"F3", "查看运行信息列表（判断 Native/Classic：列表里有 BUFFERS FOLLOWED 与 FILES' TEXTURES 说明在 Native 模式）"},
	{"F10", "画面设置（默认 4K 偏糊，建议改 2K 并套预设）"},
	{"/ · PgUp · PgDn", "人物 mod 发型/身材/妆容切换（左下角有提示）"},
	{"Ins", "修改器热重载（容易误触，注意）"},
}

var shortcutNotes = []string{
	"原生键鼠与手柄均由 Darner 自带支持；键盘线性操作可在设置里开「简化小游戏」。",
	"汉化为 Darner 自带，设置里可切换。",
}

// toolsPage is the 工具与日志 page with the shortcut quick reference; the
// subprocess tools (precompile log, cache clearing, zip-logs, get-dlss/fsr)
// remain M5 work.
func (a *App) toolsPage() {
	a.frameContentPadding(func() {
		a.pageHeader("工具与日志", "快捷键速查与常用说明；预编译日志、清缓存等工具将在后续里程碑接入。")
		card("快捷键速查", "内容来自 lee 群聊整理（2026-12-25）", func() {
			mgo.Column().Style(s.Padding(6, 20, 14), s.Gap(0)).Children(func() {
				mgo.Text("游戏内").
					Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colTextDim), s.Padding(6, 0, 8, 0))
				for i, item := range shortcutItems {
					it := item
					line := mgo.Row().
						Style(
							s.Width(s.Fill),
							s.Padding(7, 0),
							s.Gap(14),
							s.Align(s.Center),
							s.Direction(s.Horizontal),
						)
					if i != len(shortcutItems)-1 {
						line = line.Style(s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Hex("#282828")))
					}
					line.Children(func() {
						mgo.Box().
							Style(
								s.Width(126),
								s.NoShrink(true),
								s.Padding(4, 9),
								s.Background(colSurface),
								s.BorderWidth(1),
								s.BorderColor(colBorderStrong),
								s.Radius(7),
								s.Align(s.Center),
							).
							Children(func() {
								mgo.Text(it.Keys).Style(
									s.FontSize(12),
									s.FontWeight(s.Semibold),
									s.TextColor(colText),
									s.NoWrap(true),
								)
							})
						mgo.Text(it.Desc).Style(
							s.FontSize(12.5),
							s.TextColor(colTextDim),
							s.LineHeight(1.5),
							s.Grow(1),
						)
					})
				}
				mgo.Text("说明").
					Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colTextDim), s.Padding(14, 0, 4, 0))
				for _, note := range shortcutNotes {
					mgo.Text("· "+note).Style(
						s.FontSize(12),
						s.TextColor(colTextFaint),
						s.LineHeight(1.55),
						s.Padding(3, 0),
					)
				}
			})
		})
		card("更多工具", "M5", func() {
			mgo.Column().Style(s.Padding(12, 20, 16)).Children(func() {
				mgo.Text("预编译日志与取消、清缓存、打包日志、获取 DLSS/FSR、"+
					"darner config 诊断（需先提示副作用）等工具即将推出。").
					Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.55))
			})
		})
		mgo.Row().Style(s.Padding(10, 2, 0, 2)).Children(func() {
			mgo.Text(a.messageSig).Style(
				s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1), s.SingleLine(true),
			)
		})
	})
}
