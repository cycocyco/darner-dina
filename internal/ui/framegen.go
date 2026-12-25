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
		a.settingCard("帧生成", "", core.SettingsByPageGroup(core.PageFrameGen, core.GroupFrameGen))
		a.settingCard("光线与模型", "", core.SettingsByPageGroup(core.PageFrameGen, core.GroupRay))
		a.pageFooter(nil)
	})
}
