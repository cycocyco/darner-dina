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
		a.settingCard("显示", "", core.SettingsByPageGroup(core.PageGraphics, core.GroupDisplay))
		a.settingCard("超分辨率", "", core.SettingsByPageGroup(core.PageGraphics, core.GroupUpscale))
		a.settingCard("DLSS 5 神经渲染", "需要 nvngx_dlssnr.dll（276,162,560 字节）",
			core.SettingsByPageGroup(core.PageGraphics, core.GroupDLSS5))
		a.pageFooter(func() {
			reset := smallButton("还原本页默认", a.onResetGraphics)
			if a.running {
				reset = reset.Disabled(true)
			}
		})
	})
}
