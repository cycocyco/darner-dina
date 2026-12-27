package ui

import (
	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/i18n"
)

// frameGenPage is the simple shared-schema version of the frame-generation
// page (the alternative was a placeholder): it reuses the same control
// renderer and schema subset as the graphics page.
func (a *App) frameGenPage() {
	a.frameContentPadding(func() {
		a.pageHeader(i18n.T("帧生成"), i18n.T("与画面页共用 schema 子集；修改写入 settings.ini 与 menu_style.ini，下次启动生效。"))
		a.pageNotice()
		if a.ws == nil {
			return
		}
		a.settingsAbsentNotice()
		a.settingsSearchBar(a.frameGenSearch, i18n.T("搜索帧生成设置"), i18n.T("搜索设置项（标签 / 说明 / 键名）…"))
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
		{Title: i18n.T("帧生成"), Hint: i18n.T("XeSS 帧生成需 Intel 文件，工具页可获取。"), Items: frameGen, Key: "fg-main", Foldable: true},
		{Title: i18n.T("光线与模型"), Items: ray, Key: "fg-ray", Foldable: true},
		{Title: i18n.T("专家设置"), Hint: expertGroupHint, Items: expert, Key: "fg-expert", Foldable: true, DefaultFolded: true},
	}
	groups = append(groups,
		takeRemainingGroups([]string{core.PageFrameGen}, seen, nil, i18n.T("其他"))...)
	return nonEmptyGroups(groups)
}
