package ui

import (
	"github.com/cycocyco/darner-dina/internal/i18n"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

func (a *App) controlsPage() {
	a.frameContentPadding(func() {
		a.pageHeader(i18n.T("控制"), i18n.T("控制方案与鼠标设置写入 controls.ini；逐键绑定请在游戏内 F1 菜单编辑。"))
		a.pageNotice()
		if a.ws == nil {
			return
		}
		a.controlsLocationCard()
		a.settingsSearchBar(a.controlsSearch, i18n.T("搜索控制设置"), i18n.T("搜索设置项（标签 / 说明 / 键名）…"))
		a.filteredSettingCards(a.controlsSearch, controlsSettingGroups())
		a.controlsBindingsCard()
		a.controlsShortcutCard()
		a.pageFooter(nil)
	})
}

func controlsSettingGroups() []settingsGroup {
	seen := map[string]bool{}
	controls := takePageGroup(core.PageControls, "controls", seen)
	groups := []settingsGroup{{
		Title: i18n.T("控制方案与鼠标"),
		Hint:  i18n.T("写入 controls.ini；键位绑定请使用游戏内 F1 菜单"),
		Items: controls,
	}}
	groups = append(groups,
		takeRemainingGroups([]string{core.PageControls}, seen, nil, i18n.T("其他"))...)
	return nonEmptyGroups(groups)
}

func (a *App) controlsIniPath() string {
	if p := strings.TrimSpace(a.paths.ControlsEffective); p != "" {
		return p
	}
	if p := strings.TrimSpace(a.paths.ControlsIni); p != "" {
		return p
	}
	return strings.TrimSpace(a.paths.ControlsDefaultSave)
}

func (a *App) controlsLocationCard() {
	path := a.controlsIniPath()
	desc := path
	if desc == "" {
		desc = i18n.T("未定位 controls.ini（请确认已选择 darner.exe 与游戏目录）")
	}
	status := i18n.T("将创建于")
	if a.paths.ControlsFound {
		status = i18n.T("已定位")
	}
	card("controls.ini", i18n.T("按 Darner 搜索顺序定位；未找到时首次修改会写入默认位置"), func() {
		cardRows(func() {
			row(i18n.T("控制配置文件"), desc, "", true, func() {
				statusPill(status, colGreen)
			})
		})
	})
}

func (a *App) controlsBindingsCard() {
	card(i18n.T("键位绑定"), i18n.T("当前版本只提供方案切换，不直接编辑逐键绑定"), func() {
		mgo.Column().Style(s.Padding(10, 20, 14), s.Gap(5)).Children(func() {
			mgo.Text(i18n.T("controls.ini 的逐键绑定条目未纳入启动器 schema。为避免写入未知键或破坏游戏内 F1 写入的格式，启动器只提供控制方案切换（Darner 默认 / 经典 PC / 现代 PC / 自定义）与鼠标设置。")).
				Style(s.FontSize(12.5), s.TextColor(colTextDim), s.LineHeight(1.5))
			mgo.Text(i18n.T("需要自定义键位时，请在游戏内 F1 菜单的「控制」页编辑；保存后与启动器共用同一份 controls.ini，回到启动器会自动重新读取。")).
				Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.5))
		})
	})
}

func (a *App) controlsShortcutCard() {
	card(i18n.T("快捷键速查"), i18n.T("Darner 游戏内常用快捷键"), func() {
		mgo.Row().Style(s.Padding(10, 20, 14), s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
			mgo.Text(i18n.T("F1 设置菜单 · F3 运行信息 · F10 画面设置 · / 、PgUp、PgDn 人物 mod 切换 · Ins 修改器热重载")).
				Style(s.FontSize(12.5), s.TextColor(colTextDim), s.LineHeight(1.5), s.Grow(1))
			btn := smallButtonNamed(i18n.T("查看快捷键速查"), i18n.T("查看完整速查"), func() {
				a.page.Set(pageTools)
			})
			_ = btn
		})
	})
}
