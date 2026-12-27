package ui

import (
	"github.com/cycocyco/darner-dina/internal/i18n"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// Controls page top tabs: keyboard/mouse, gamepad, DualSense. The two
// original groups held 22 + 50 items; DualSense alone is 33.
const (
	controlsTabKBM = iota
	controlsTabPad
	controlsTabDualSense
)

func controlsTabLabels() []string {
	return []string{i18n.T("键鼠"), i18n.T("手柄"), "DualSense"}
}

func (a *App) controlsPage() {
	a.frameContentPadding(func() {
		a.pageHeader(i18n.T("控制"), i18n.T("控制方案与鼠标设置写入 controls.ini；逐键绑定请在游戏内 F1 菜单编辑。"))
		a.pageNotice()
		if a.ws == nil {
			return
		}
		a.controlsLocationCard()
		groups := controlsSettingGroups()
		a.searchTabRow(a.controlsSearch, i18n.T("搜索控制设置"), controlsTabLabels(), a.controlsTab, groups)
		a.tabbedSettingCards(a.controlsSearch, a.controlsTab, groups)
		a.controlsBindingsCard()
		a.controlsShortcutCard()
		a.pageFooter(nil)
	})
}

var controlsMouseKeys = map[string]bool{
	"pc_controls": true, "map_drag_invert": true, "mouse_capture": true,
	"menu_mouse": true, "map_drag_sensitivity": true, "native_mouse": true,
	"map_key_speed": true, "english_keyboard": true, "game_keyboard": true,
}

func controlsSettingGroups() []settingsGroup {
	seen := map[string]bool{}
	controls := takePageGroup(core.PageControls, "controls", seen)
	rest := takeRemainingGroups([]string{core.PageControls}, seen, nil, i18n.T("其他"))
	var mouse, pad, dsTrigger, dsLight, dsOther []core.Setting
	for _, g := range rest {
		for _, st := range g.Items {
			switch {
			case controlsMouseKeys[st.Key]:
				mouse = append(mouse, st)
			case strings.HasPrefix(st.Key, "ds_lightbar"), st.Key == "ds_police_lights", st.Key == "ds_wanted_stars":
				dsLight = append(dsLight, st)
			case strings.HasPrefix(st.Key, "ds_"):
				if strings.Contains(st.Key, "speaker") || strings.Contains(st.Key, "touch") ||
					strings.Contains(st.Key, "swipe") || st.Key == "ds_phone" ||
					st.Key == "ds_police_radio" || st.Key == "ds_mute_button" || st.Key == "ds_link" {
					dsOther = append(dsOther, st)
				} else {
					dsTrigger = append(dsTrigger, st)
				}
			default:
				pad = append(pad, st)
			}
		}
	}
	groups := []settingsGroup{
		{Title: i18n.T("控制方案与鼠标"), Hint: i18n.T("写入 controls.ini；键位绑定请使用游戏内 F1 菜单"), Items: controls, Tab: controlsTabKBM, Key: "ctl-kbm", Foldable: true},
		{Title: i18n.T("鼠标与地图"), Items: mouse, Tab: controlsTabKBM, Key: "ctl-mouse", Foldable: true},
		{Title: i18n.T("手柄与输入"), Items: pad, Tab: controlsTabPad, Key: "ctl-pad", Foldable: true},
		{Title: i18n.T("扳机与触觉"), Items: dsTrigger, Tab: controlsTabDualSense, Key: "ctl-ds-trigger", Foldable: true},
		{Title: i18n.T("灯条"), Items: dsLight, Tab: controlsTabDualSense, Key: "ctl-ds-light", Foldable: true},
		{Title: i18n.T("扬声器与触摸板"), Items: dsOther, Tab: controlsTabDualSense, Key: "ctl-ds-other", Foldable: true},
	}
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
