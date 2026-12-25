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
		{Title: "帧生成", Hint: "Darner 官方尚未实现 XeSS 帧生成，选 XeSS 不会生成帧；自行注入的生成帧也不计入 Darner 帧率统计。DittoSR 帧生成需自备 dittosr 文件夹（amd_fidelityfx_dx12.dll）放在 darner.exe 旁。", Items: frameGen},
		{Title: "光线与模型", Items: ray},
		{Title: "专家设置", Hint: expertGroupHint, Items: expert, Key: "framegen", Collapsible: true},
	}
	groups = append(groups,
		takeRemainingGroups([]string{core.PageFrameGen}, seen, nil, "其他")...)
	return nonEmptyGroups(groups)
}
