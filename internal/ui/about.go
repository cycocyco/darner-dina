package ui

import (
	"github.com/cycocyco/darner-dina/internal/i18n"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// launcherVersion is shown on the About page and kept in sync with mygo.json.
const launcherVersion = core.LauncherVersion

func (a *App) aboutPage() {
	a.frameContentPadding(func() {
		a.pageHeader(i18n.T("关于"), i18n.T("版本信息、项目说明、仓库链接、许可证与非官方声明。"))
		a.aboutHeroCard()
		a.aboutUpdateCard()
		a.aboutReposCard()
		a.aboutDisclaimerCard()
		mgo.Row().Style(s.Padding(10, 2, 0, 2)).Children(func() {
			mgo.Text(a.messageSig).Style(
				s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1), s.SingleLine(true),
			)
		})
	})
}

func (a *App) aboutHeroCard() {
	darnerVersion := a.displayVersion()
	if darnerVersion == "" {
		darnerVersion = i18n.T("未定位")
	}
	appVersion := launcherCurrentVersion()
	card("", "", func() {
		mgo.Row().
			Style(s.Width(s.Fill), s.Padding(16, 22), s.Gap(18), s.Align(s.Center), s.Direction(s.Horizontal)).
			Children(func() {
				if bm := appIconBitmap(); bm != nil {
					mgo.Image(bm).Label(i18n.T("关于页应用图标")).Style(
						s.Width(64), s.Height(64), s.NoShrink(true),
					)
				}
				mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(5)).Children(func() {
					mgo.Row().Style(s.Align(s.Center), s.Gap(10)).Children(func() {
						mgo.Text("Darner-Dina").Style(
							s.FontSize(19), s.FontWeight(s.Semibold), s.TextColor(colText),
						)
						tagBadge(i18n.T("非官方"), colAmber)
					})
					mgo.Text(i18n.T("第三方游戏外启动器")).Style(
						s.FontSize(13), s.TextColor(colTextMuted),
					)
					mgo.Text(i18n.T("Darner 的局外中文启动器：只负责发现路径、把 ini 配置可视化、启动游戏与提供日志/工具入口；不改动 Darner 后端，不打包 darner.exe，不包含任何游戏文件。基于 MyGo v1.0.0-beta.16 纯 Go 原生界面（无 WebView、无 cgo）。")).
						Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.55), s.Padding(2, 0, 0, 0))
				})
			})
		cardRows(func() {
			row(i18n.T("应用版本"), "Darner-Dina "+appVersion, "", false, func() {
				statusPill(appVersion, colTextMuted)
			})
			row(i18n.T("Darner 版本"), i18n.T("从所选 darner.exe 探测；未定位时显示未定位"), "", false, func() {
				statusPill(darnerVersion, colTextMuted)
			})
			row(i18n.T("许可证"), "GNU General Public License v3.0 or later（GPL-3.0-or-later）", "", false, func() {
				statusPill("GPL-3.0-or-later", colTextMuted)
			})
			row(i18n.T("界面字体"), i18n.T("界面字体：MiSans（小米）"), "", true, func() {
				statusPill("MiSans", colTextMuted)
			})
		})
	})
}

func (a *App) aboutReposCard() {
	card(i18n.T("仓库与链接"), i18n.T("上游项目与启动器源码"), func() {
		cardRows(func() {
			row(i18n.T("Darner 上游仓库"), darnerRepoURL, "", false, func() {
				btn := smallButtonNamed(i18n.T("打开 Darner 上游仓库"), i18n.T("打开"), func() { a.openURL(darnerRepoURL) })
				_ = btn
			})
			row(i18n.T("启动器 GitHub 仓库"), launcherRepoURL, "", true, func() {
				btn := smallButtonNamed(i18n.T("打开启动器 GitHub 仓库"), i18n.T("打开"), func() { a.openURL(launcherRepoURL) })
				_ = btn
			})
		})
	})
}

func (a *App) aboutDisclaimerCard() {
	card(i18n.T("非官方声明与上游致谢"), i18n.T("第三方非官方项目"), func() {
		mgo.Column().Style(s.Padding(8, 20, 12), s.Gap(5)).Children(func() {
			lines := []string{
				i18n.T("非官方声明：本项目为非官方第三方工具，与 Darner 作者、游戏开发商及发行商无关，未获其认可或授权；Darner 名称归其作者所有。"),
				i18n.T("分发范围：本程序不包含任何游戏文件、Darner 可执行文件或图形运行时组件；使用者需自行准备合法的游戏与 Darner 安装。"),
				i18n.T("上游致谢：Darner（TrustNo1/Darner，") + strings.TrimSpace(darnerRepoURL) + i18n.T("）采用 GPL-3.0-or-later；启动器的路径规则、配置 schema 与中文文案参考了其源码与 locales/zh-CN.json，感谢 Darner 作者与所有贡献者。"),
				i18n.T("许可证：GPL-3.0-or-later，完整全文见仓库根目录 LICENSE；本程序按「现状」提供，不附带任何明示或暗示的担保。"),
				i18n.T("第三方组件：界面使用 MyGo 原生 UI 框架；内置 Inter 字体遵循 SIL Open Font License 1.1。"),
			}
			for _, line := range lines {
				text := line
				mgo.Text(text).Style(
					s.FontSize(12.5),
					s.TextColor(colTextDim),
					s.LineHeight(1.5),
				)
			}
		})
	})
}
