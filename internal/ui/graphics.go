package ui

import (
	"github.com/cycocyco/darner-dina/internal/core"
)

func (a *App) graphicsPage() {
	a.frameContentPadding(func() {
		a.pageHeader("画面", "修改即写入 settings.ini，与游戏内 F1 菜单保持一致，下次启动生效。")
		a.pageNotice()
		if a.ws == nil {
			return
		}
		a.settingsAbsentNotice()
		a.settingsSearchBar(a.graphicsSearch, "搜索画面设置", "搜索设置项（标签 / 说明 / 键名）…")
		a.filteredSettingCards(a.graphicsSearch, []settingsGroup{
			{Title: "显示", Items: core.SettingsByPageGroup(core.PageGraphics, core.GroupDisplay)},
			{Title: "超分辨率", Items: core.SettingsByPageGroup(core.PageGraphics, core.GroupUpscale)},
			{Title: "DLSS 5 神经渲染", Hint: "需要 nvngx_dlssnr.dll（276,162,560 字节）",
				Items: core.SettingsByPageGroup(core.PageGraphics, core.GroupDLSS5)},
		})
		a.pageFooter(func() {
			reset := smallButton("还原本页默认", a.onResetGraphics)
			if a.running {
				reset = reset.Disabled(true)
			}
		})
	})
}
