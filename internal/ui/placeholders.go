package ui

import (
	"github.com/cycocyco/darner-dina/internal/i18n"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// placeholderPage renders the pages scheduled for later milestones (controls,
// about) with an explicit "coming soon" card.
func (a *App) placeholderPage(page int) {
	var title, lede, desc string
	switch page {
	case pageControls:
		title = i18n.T("控制")
		lede = i18n.T("控制模式、提示图标、灵敏度与键位入口。")
		desc = i18n.T("控制页即将推出：v1 仅处理常用项，完整键位绑定留待后续版本。")
	case pageAbout:
		title = i18n.T("关于")
		lede = i18n.T("版本、仓库链接、许可证与免责声明。")
		desc = i18n.T("关于页即将推出：Darner-Dina 为第三方非官方启动器，许可证 GPL-3.0-or-later。")
	default:
		title = "Darner-Dina"
		lede = ""
		desc = i18n.T("即将推出。")
	}
	a.frameContentPadding(func() {
		a.pageHeader(title, lede)
		card("", "", func() {
			mgo.Column().Style(s.Padding(24, 24)).Children(func() {
				mgo.Text(i18n.T("即将推出")).Style(
					s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(colText),
				)
				mgo.Text(desc).Style(
					s.FontSize(13), s.TextColor(colTextFaint), s.LineHeight(1.6), s.Padding(6, 0, 0, 0),
				)
			})
		})
		mgo.Row().Style(s.Padding(10, 2, 0, 2)).Children(func() {
			mgo.Text(a.messageSig).Style(
				s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1), s.SingleLine(true),
			)
		})
	})
}
