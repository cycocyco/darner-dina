package ui

import (
	"github.com/cycocyco/darner-dina/internal/core"
)

// frameGenPage is the simple shared-schema version of the frame-generation
// page (the alternative was a placeholder): it reuses the same control
// renderer and schema subset as the graphics page.
func (a *App) frameGenPage() {
	a.frameContentPadding(func() {
		a.pageHeader("帧生成", "与画面页共用 schema 子集；修改写入 settings.ini 与 menu_style.ini，下次启动生效。")
		a.pageNotice()
		if a.ws == nil {
			return
		}
		a.settingsAbsentNotice()
		a.settingsSearchBar(a.frameGenSearch, "搜索帧生成设置", "搜索设置项（标签 / 说明 / 键名）…")
		a.filteredSettingCards(a.frameGenSearch, frameGenSettingGroups())
		a.pageFooter(nil)
	})
}

func frameGenSettingGroups() []settingsGroup {
	seen := map[string]bool{}
	frameGen := takePageGroup(core.PageFrameGen, core.GroupFrameGen, seen)
	ray := takePageGroup(core.PageFrameGen, core.GroupRay, seen)
	expert := takeExpertSettings([]string{core.PageFrameGen}, false, seen)
	groups := []settingsGroup{
		{Title: "帧生成", Hint: "XeSS 生成帧不计入 Darner 帧率统计，统计显示的是原始帧率，属正常现象。", Items: frameGen},
		{Title: "光线与模型", Items: ray},
		{Title: "专家设置", Hint: expertGroupHint, Items: expert, Key: "framegen", Collapsible: true},
	}
	groups = append(groups,
		takeRemainingGroups([]string{core.PageFrameGen}, seen, nil, "其他")...)
	return nonEmptyGroups(groups)
}
