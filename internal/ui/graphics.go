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
		a.filteredSettingCards(a.graphicsSearch, graphicsSettingGroups())
		a.pageFooter(func() {
			reset := smallButton("还原本页默认", a.onResetGraphics)
			if a.running {
				reset = reset.Disabled(true)
			}
		})
	})
}

func graphicsSettingGroups() []settingsGroup {
	seen := map[string]bool{}
	// Resolution and window/fullscreen mode stay adjacent at the top of the
	// display card; the remaining advanced display items go to 显示（高级）.
	display := takeSettingsByKeys(seen, "resolution", "display_mode", "frame_rate", "motion_blur")
	upscale := takePageGroup(core.PageGraphics, core.GroupUpscale, seen)
	dlss5 := takePageGroup(core.PageGraphics, core.GroupDLSS5, seen)
	quality := takePageGroup(core.PageAdvanced, "quality", seen)
	displayAdvanced := takePageGroup(core.PageAdvanced, core.GroupDisplay, seen)
	expert := takeExpertSettings([]string{core.PageGraphics, core.PageAdvanced}, true, seen)
	groups := []settingsGroup{
		{Title: "显示", Hint: "分辨率与窗口模式相邻；帧率上限与动态模糊",
			Items: display},
		{Title: "超分辨率", Items: upscale},
		{Title: "DLSS 5 神经渲染", Hint: "需要 nvngx_dlssnr.dll（276,162,560 字节）",
			Items: dlss5},
		{Title: "质量与世界", Hint: "纹理、行人/交通密度、绘制距离与渲染比例",
			Items: quality},
		{Title: "显示（高级）", Hint: "HDR、ReBAR、曝光、Gamma 与同步等",
			Items: displayAdvanced},
		{Title: "专家设置", Hint: expertGroupHint, Items: expert, Key: "graphics", Collapsible: true},
	}
	groups = append(groups,
		takeRemainingGroups([]string{core.PageGraphics, core.PageAdvanced}, seen,
			[]string{"general", "layer"}, "其他")...)
	return nonEmptyGroups(groups)
}
