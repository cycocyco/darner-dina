package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// placeholderPage renders the pages scheduled for later milestones (controls,
// tools/logs, about) with an explicit "coming soon" card.
func (a *App) placeholderPage(page int) {
	var title, lede, desc string
	switch page {
	case 3:
		title = "控制"
		lede = "控制模式、提示图标、灵敏度与键位入口。"
		desc = "控制页即将推出：v1 仅处理常用项，完整键位绑定留待后续版本。"
	case 4:
		title = "工具与日志"
		lede = "预编译日志、清理着色器缓存、打包日志、获取 DLSS / FSR 文件。"
		desc = "工具与日志页即将推出（M5）：预编译日志、清缓存与诊断命令会在后续版本接入。"
	case 5:
		title = "关于"
		lede = "版本、仓库链接、许可证与免责声明。"
		desc = "关于页即将推出：darner-dina 为第三方非官方启动器，许可证 GPL-3.0-or-later。"
	default:
		title = "darner-dina"
		lede = ""
		desc = "即将推出。"
	}
	a.frameContentPadding(func() {
		a.pageHeader(title, lede)
		card("", "", func() {
			mgo.Column().Style(s.Padding(24, 24)).Children(func() {
				mgo.Text("即将推出").Style(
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
