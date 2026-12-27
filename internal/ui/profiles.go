package ui

import (
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/profile"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// profileMetaSummary shows only the optional VRAM hint; author, source and
// timestamps remain in the file metadata and are not displayed.
func profileMetaSummary(meta profile.Metadata) string {
	if meta.VRAMGB > 0 {
		return fmt.Sprintf(i18n.T("显存：%d GB"), meta.VRAMGB)
	}
	return ""
}

func profileEntryMetaLine(e profileEntry) string {
	meta := profile.Metadata{}
	if e.Profile != nil {
		meta = e.Profile.Meta
	}
	if meta.VRAMGB > 0 {
		return fmt.Sprintf(i18n.T("显存：%d GB"), meta.VRAMGB)
	}
	return ""
}

func profileValueLabel(key, raw string) string {
	if strings.TrimSpace(raw) == "" {
		return i18n.T("（空）")
	}
	if s, ok := core.SchemaSetting(key); ok {
		return s.ChoiceLabel(raw)
	}
	return raw
}

func diffLine(c profileChange) string {
	label := i18n.T(c.Label)
	if label == "" {
		label = c.Key
	}
	return fmt.Sprintf("%s：%s → %s", label, profileValueLabel(c.Key, c.Current), profileValueLabel(c.Key, c.Target))
}

func summarizeList(items []string, max int) string {
	if len(items) == 0 {
		return ""
	}
	if max > len(items) {
		max = len(items)
	}
	out := strings.Join(items[:max], "；")
	if len(items) > max {
		out += fmt.Sprintf(i18n.T("（共 %d 项）"), len(items))
	}
	return out
}

func (a *App) profilesPage() {
	a.frameContentPadding(func() {
		mgo.Row().
			Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Direction(s.Horizontal)).
			Children(func() {
				mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					a.pageHeader(i18n.T("配置分享"), i18n.T("方案库存放当前配置快照；方案文件与 Darner 官方导出格式兼容，可直接在 F1 菜单导入。"))
				})
				back := smallButtonNamed(i18n.T("返回概览"), i18n.T("返回概览"), func() {
					a.profilesOpen = false
					a.bump()
				})
				_ = back
			})
		if a.running {
			mgo.Text(i18n.T("游戏运行中：配置分享已锁定，避免与 F1 菜单互相覆盖（退出游戏后自动解锁）。")).
				Style(s.FontSize(12.5), s.TextColor(colAmber), s.Padding(4, 0, 0, 0))
		}
		a.profileLossScopeCard()
		a.profileActionsCard()
		entries, err := loadProfileLibrary(a.env, a.base)
		a.profileLibraryCard(entries, err)
		mgo.Row().Style(s.Padding(10, 2, 0, 2)).Children(func() {
			mgo.Text(a.messageSig).Style(
				s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1), s.SingleLine(true),
			)
		})
		a.saveProfileDialog()
		a.overwriteProfileDialog()
		a.importPreviewDialog()
		a.applyPreviewDialog()
		a.deleteProfileDialog()
	})
}

func (a *App) profileLossScopeCard() {
	card(i18n.T("F1 兼容与导出范围"), i18n.T("方案文件 = Darner 官方导出格式 + 启动器扩展段"), func() {
		mgo.Column().Style(s.Padding(10, 20, 14), s.Gap(4)).Children(func() {
			mgo.Text(i18n.T("文件由 [darner-settings] 头与 [settings] / [menu] / [controls] / [controller] 四段组成，可直接由游戏内 F1 菜单导入。")).
				Style(s.FontSize(12.5), s.TextColor(colTextDim), s.LineHeight(1.5))
			mgo.Text(i18n.T("导出边界：F1 导入会忽略未知段，[darner-dina] 元数据与 [darner-dina-dlss5] 段不生效——DLSS 5 的 9 项设置不会随 F1 导入；F1 再导出同样不保留元数据。")).
				Style(s.FontSize(12.5), s.TextColor(colAmber), s.LineHeight(1.5))
		})
	})
}

func (a *App) profileActionsCard() {
	card(i18n.T("方案操作"), i18n.T("方案库位于启动器配置目录 profiles/，按稳定 ID 命名保存"), func() {
		mgo.Row().
			Style(s.Padding(12, 20, 16), s.Gap(10), s.Wrap(true), s.Align(s.Center), s.Direction(s.Horizontal)).
			Children(func() {
				save := smallButtonNamed(i18n.T("保存当前为方案"), i18n.T("保存当前为方案…"), a.onSaveProfileClick)
				if a.running {
					save = save.Disabled(true)
				}
				_ = save
				imp := smallButtonNamed(i18n.T("导入方案"), i18n.T("导入方案…"), a.onImportProfileClick)
				if a.running {
					imp = imp.Disabled(true)
				}
				_ = imp
				mgo.Text(i18n.T("保存/导入命名为方案；应用前自动备份当前配置（隐藏目录仅保留最近 5 份），导入与应用均先显示差异预览。")).
					Style(s.FontSize(12), s.TextColor(colTextFaint), s.LineHeight(1.45), s.Grow(1), s.MinWidth(180))
			})
	})
}

func (a *App) profileLibraryCard(entries []profileEntry, loadErr error) {
	builtins := 0
	for _, e := range entries {
		if e.Builtin {
			builtins++
		}
	}
	hint := fmt.Sprintf(i18n.T("%d 个方案（内置 %d）"), len(entries), builtins)
	card(i18n.T("方案库"), hint, func() {
		if loadErr != nil {
			mgo.Column().Style(s.Padding(12, 20, 16)).Children(func() {
				mgo.Text(i18n.T("读取方案库失败：")+loadErr.Error()).Style(s.FontSize(12.5), s.TextColor(colAmber))
			})
			return
		}
		if len(entries) == 0 {
			mgo.Column().Style(s.Padding(16, 20, 20)).Children(func() {
				mgo.Text(i18n.T("方案库为空。点击「保存当前为方案…」保存当前配置，或导入 F1 导出的 darner-settings-export.ini。")).
					Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.55))
			})
			return
		}
		mgo.Column().Style(s.Padding(4, 20, 8)).Children(func() {
			for i, e := range entries {
				a.profileRow(e, i == len(entries)-1)
			}
		})
	})
}

func (a *App) profileRow(e profileEntry, last bool) {
	name := e.DisplayName()
	rowStyle := s.Of(
		s.Width(s.Fill),
		s.Padding(9, 0),
		s.MinHeight(58),
		s.Gap(14),
		s.Align(s.Center),
		s.Direction(s.Horizontal),
	)
	if !last {
		rowStyle = s.Of(rowStyle, s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Hex("#282828")))
	}
	meta := profile.Metadata{}
	if e.Profile != nil {
		meta = e.Profile.Meta
	}
	mgo.Row().Style(rowStyle).Children(func() {
		mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			mgo.Text(name).Style(
				s.FontSize(13.5),
				s.FontWeight(s.Medium),
				s.TextColor(colText),
			)
			if line := profileEntryMetaLine(e); line != "" {
				mgo.Text(line).Style(
					s.FontSize(11.5),
					s.TextColor(colTextFaint),
					s.SingleLine(true),
				)
			}
			if note := strings.TrimSpace(meta.Note); note != "" {
				mgo.Text(i18n.T("备注：")+note).Style(
					s.FontSize(11),
					s.TextColor(colTextFaint),
					s.SingleLine(true),
				)
			}
		})
		mgo.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			apply := smallButtonNamed(i18n.T("应用 ")+name, i18n.T("应用"), func() { a.askApplyProfile(e) })
			if a.running {
				apply = apply.Disabled(true)
			}
			_ = apply
			export := smallButtonNamed(i18n.T("导出 ")+name, i18n.T("导出"), func() { a.exportProfile(e) })
			if a.running {
				export = export.Disabled(true)
			}
			_ = export
			if e.Builtin {
				mgo.Text(i18n.T("只读")).Style(s.FontSize(11.5), s.TextColor(colTextFaint))
			} else {
				del := smallButtonNamed(i18n.T("删除方案 ")+name, i18n.T("删除"), func() { a.askDeleteProfile(e) })
				if a.running {
					del = del.Disabled(true)
				}
				_ = del
			}
		})
	})
}

// ---- dialogs ----

func (a *App) saveProfileDialog() {
	mgo.Dialog(a.saveDialogOpen, func(panel mgo.Element) {
		panel.Label(i18n.T("保存当前为方案"))
		panel.Style(
			s.Width(460), s.Padding(22), s.Radius(14),
			s.Background(colCard), s.BorderWidth(1), s.BorderColor(colBorder),
		)
		mgo.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			mgo.Text(i18n.T("保存当前为方案")).Style(
				s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText),
			)
			mgo.Text(i18n.T("把当前配置快照保存到方案库（profiles/ 下按稳定 ID 命名，显示名存入 [darner-dina] 元数据）。")).
				Style(s.FontSize(12), s.TextColor(colTextFaint), s.LineHeight(1.45))
			input := mgo.TextInput(a.saveNameSig).
				MaxLength(60).
				Placeholder(i18n.T("例如：2K 平衡")).
				OnSubmit(func() { a.confirmSaveProfile(a.saveNameSig.Peek()) }).
				Label(i18n.T("方案名称")).
				Style(
					s.Height(36), s.Padding(0, 10),
					s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorderStrong),
					s.Radius(8), s.FontSize(13), s.TextColor(colText),
				)
			_ = input
			mgo.Text(a.profileSaveError).Style(s.FontSize(12), s.TextColor(colRed))
			mgo.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
				dialogButton(i18n.T("取消"), false, func() { a.saveDialogOpen.Set(false) })
				dialogButton(i18n.T("保存方案"), true, func() { a.confirmSaveProfile(a.saveNameSig.Peek()) })
			})
		})
	})
}

func (a *App) overwriteProfileDialog() {
	mgo.AlertDialog(a.overwriteOpen, i18n.T("覆盖同名方案？"), func() string {
		return fmt.Sprintf(i18n.T("方案库中已有名为「%s」的方案。覆盖会更新该方案的内容，文件名（稳定 ID）保持不变。"),
			strings.TrimSpace(a.pendingOverwriteName))
	},
		mgo.AlertButton{Label: i18n.T("取消")},
		mgo.AlertButton{Label: i18n.T("覆盖"), Destructive: true, OnClick: a.confirmOverwriteProfile},
	)
}

func (a *App) deleteProfileDialog() {
	mgo.AlertDialog(a.deleteProfileOpen, i18n.T("删除方案？"), func() string {
		name := a.pendingDeleteEntry.DisplayName()
		return fmt.Sprintf(i18n.T("将从方案库删除「%s」，不会改动当前游戏配置。"), name)
	},
		mgo.AlertButton{Label: i18n.T("取消")},
		mgo.AlertButton{Label: i18n.T("删除方案"), Destructive: true, OnClick: a.confirmDeleteProfile},
	)
}

func (a *App) renderDiffChanges(d profileDiff) {
	if len(d.Changes) == 0 {
		return
	}
	max := len(d.Changes)
	if max > 9 {
		max = 9
	}
	mgo.Column().
		Style(
			s.Width(s.Fill), s.Gap(4), s.Padding(9, 11),
			s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(8),
		).
		Children(func() {
			for i := 0; i < max; i++ {
				mgo.Text(diffLine(d.Changes[i])).Style(
					s.FontSize(12), s.TextColor(colTextDim), s.SingleLine(true),
				)
			}
			if len(d.Changes) > max {
				mgo.Text(fmt.Sprintf(i18n.T("… 另有 %d 项差异未逐条列出"), len(d.Changes)-max)).
					Style(s.FontSize(11.5), s.TextColor(colTextFaint))
			}
		})
}

func (a *App) renderDiffNotes(d profileDiff) {
	if len(d.Skipped) > 0 {
		mgo.Text(fmt.Sprintf(i18n.T("跳过 %d 项：%s"), len(d.Skipped), summarizeList(d.Skipped, 3))).
			Style(s.FontSize(11.5), s.TextColor(colTextFaint), s.LineHeight(1.45))
	}
	if len(d.Ignored) > 0 {
		mgo.Text(fmt.Sprintf(i18n.T("忽略 %d 个未知项：%s"), len(d.Ignored), summarizeList(d.Ignored, 3))).
			Style(s.FontSize(11.5), s.TextColor(colTextFaint), s.LineHeight(1.45))
	}
}

func (a *App) applyPreviewDialog() {
	mgo.Dialog(a.applyPreviewOpen, func(panel mgo.Element) {
		panel.Label(i18n.T("应用方案"))
		panel.Style(
			s.Width(520), s.Padding(22), s.Radius(14),
			s.Background(colCard), s.BorderWidth(1), s.BorderColor(colBorder),
		)
		mgo.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			entry := a.pendingApplyEntry
			diff := a.pendingApplyDiff
			mgo.Text(i18n.T("应用方案「")+entry.DisplayName()+"」").Style(
				s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText),
			)
			if entry.Profile != nil {
				if summary := profileMetaSummary(entry.Profile.Meta); summary != "" {
					mgo.Text(summary).
						Style(s.FontSize(11.5), s.TextColor(colTextFaint), s.LineHeight(1.45))
				}
			}
			mgo.Text(diff.Summary()).Style(s.FontSize(12.5), s.TextColor(colTextDim))
			if !diff.DLSS5Included {
				mgo.Text(i18n.T("该方案不含 [darner-dina-dlss5] 段：应用时 dlss5.ini 保持不变。")).
					Style(s.FontSize(11.5), s.TextColor(colAmber), s.LineHeight(1.45))
			}
			a.renderDiffChanges(diff)
			a.renderDiffNotes(diff)
			mgo.Text(i18n.T("应用前会自动备份当前配置到方案库隐藏目录（仅保留最近 5 份）。")).
				Style(s.FontSize(11.5), s.TextColor(colTextFaint), s.LineHeight(1.45))
			mgo.Text(a.profileDialogErr).Style(s.FontSize(12), s.TextColor(colRed))
			mgo.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
				dialogButton(i18n.T("取消"), false, func() {
					a.applyPreviewOpen.Set(false)
					a.profileDialogErr.Set("")
				})
				confirm := dialogButton(i18n.T("确认应用"), true, a.confirmApplyProfile)
				if a.running {
					confirm = confirm.Disabled(true)
				}
				_ = confirm
			})
		})
	})
}

func (a *App) importPreviewDialog() {
	mgo.Dialog(a.importPreviewOpen, func(panel mgo.Element) {
		panel.Label(i18n.T("导入方案预览"))
		panel.Style(
			s.Width(520), s.Padding(22), s.Radius(14),
			s.Background(colCard), s.BorderWidth(1), s.BorderColor(colBorder),
		)
		mgo.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			p := a.pendingImport
			if p == nil {
				mgo.Text(i18n.T("没有待导入的方案。")).Style(s.FontSize(13), s.TextColor(colTextDim))
				mgo.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
					dialogButton(i18n.T("取消"), false, func() { a.importPreviewOpen.Set(false) })
				})
				return
			}
			diff := a.pendingImportDiff
			name := strings.TrimSpace(p.Meta.Name)
			if name == "" {
				name = i18n.T("未命名方案")
			}
			mgo.Text(i18n.T("导入方案「")+name+"」").Style(
				s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText),
			)
			if summary := profileMetaSummary(p.Meta); summary != "" {
				mgo.Text(summary).Style(
					s.FontSize(11.5), s.TextColor(colTextFaint), s.LineHeight(1.45),
				)
			}
			if note := strings.TrimSpace(p.Meta.Note); note != "" {
				mgo.Text(i18n.T("备注：")+note).Style(
					s.FontSize(11.5), s.TextColor(colTextFaint), s.LineHeight(1.45),
				)
			}
			mgo.Text(diff.Summary()).Style(s.FontSize(12.5), s.TextColor(colTextDim))
			if !diff.DLSS5Included {
				mgo.Text(i18n.T("该文件不含 [darner-dina-dlss5] 段（例如 F1 导出的文件）：导入并应用后 dlss5.ini 保持不变。")).
					Style(s.FontSize(11.5), s.TextColor(colAmber), s.LineHeight(1.45))
			}
			a.renderDiffChanges(diff)
			a.renderDiffNotes(diff)
			mgo.Text(i18n.T("确认后先保存到方案库（稳定 ID 命名），可立即应用；应用前自动备份当前配置。")).
				Style(s.FontSize(11.5), s.TextColor(colTextFaint), s.LineHeight(1.45))
			mgo.Text(a.profileDialogErr).Style(s.FontSize(12), s.TextColor(colRed))
			mgo.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.Wrap(true)).Children(func() {
				dialogButton(i18n.T("取消"), false, func() {
					a.importPreviewOpen.Set(false)
					a.pendingImport = nil
					a.profileDialogErr.Set("")
				})
				onlySave := dialogButton(i18n.T("仅保存到方案库"), false, func() { a.confirmImportProfile(false) })
				if a.running {
					onlySave = onlySave.Disabled(true)
				}
				_ = onlySave
				saveApply := dialogButton(i18n.T("保存并应用"), true, func() { a.confirmImportProfile(true) })
				if a.running {
					saveApply = saveApply.Disabled(true)
				}
				_ = saveApply
			})
		})
	})
}

// ---- handlers ----

func (a *App) onSaveProfileClick() {
	if a.running {
		a.setMessage(a.disabledMessage())
		a.bump()
		return
	}
	if a.ws == nil {
		a.setMessage(i18n.T("当前配置尚未加载，无法保存方案。"))
		a.bump()
		return
	}
	a.saveNameSig.Set("")
	a.profileSaveError.Set("")
	a.saveDialogOpen.Set(true)
}

func (a *App) persistCurrentProfile(name string, imported bool, existingID string) (profileEntry, error) {
	ws := a.ws
	if ws == nil {
		var err error
		ws, err = core.LoadWorkspace(a.paths, a.env)
		if err != nil {
			return profileEntry{}, err
		}
	}
	meta := profile.Metadata{
		Name:          name,
		Author:        i18n.T("本机"),
		DarnerVersion: a.displayVersion(),
		CreatedAt:     time.Now().Format(time.RFC3339),
	}
	p, err := snapshotCurrentProfile(ws, meta)
	if err != nil {
		return profileEntry{}, err
	}
	return saveProfileToLibrary(a.env, a.base, p, imported, existingID)
}

func (a *App) confirmSaveProfile(rawName string) {
	if a.running {
		a.profileSaveError.Set(i18n.T("游戏运行中，已锁定方案保存。"))
		return
	}
	name := strings.TrimSpace(rawName)
	if err := validateProfileName(name); err != nil {
		a.profileSaveError.Set(err.Error())
		return
	}
	entries, _ := loadProfileLibrary(a.env, a.base)
	for _, e := range entries {
		if !strings.EqualFold(e.DisplayName(), name) {
			continue
		}
		if e.Builtin {
			a.profileSaveError.Set(i18n.T("与内置方案同名，请换一个名称。"))
			return
		}
		a.pendingOverwriteID = e.ID
		a.pendingOverwriteName = name
		a.saveDialogOpen.Set(false)
		a.overwriteOpen.Set(true)
		return
	}
	if _, err := a.persistCurrentProfile(name, false, ""); err != nil {
		a.profileSaveError.Set(i18n.T("保存方案失败：") + profileErrorText(err))
		return
	}
	a.saveDialogOpen.Set(false)
	a.profileSaveError.Set("")
	a.setMessage(i18n.T("已保存方案「") + name + i18n.T("」到方案库。"))
	a.bump()
}

func (a *App) confirmOverwriteProfile() {
	name := strings.TrimSpace(a.pendingOverwriteName)
	id := a.pendingOverwriteID
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定方案保存。"))
		a.bump()
		return
	}
	if _, err := a.persistCurrentProfile(name, false, id); err != nil {
		a.setMessage(i18n.T("覆盖保存方案失败：") + profileErrorText(err))
		a.bump()
		return
	}
	a.overwriteOpen.Set(false)
	a.pendingOverwriteID = ""
	a.pendingOverwriteName = ""
	a.setMessage(i18n.T("已覆盖保存方案「") + name + i18n.T("」（稳定 ID 保持不变）。"))
	a.bump()
}

func (a *App) onImportProfileClick() {
	if a.running {
		a.setMessage(a.disabledMessage())
		a.bump()
		return
	}
	filters := []mygo.FileFilter{
		{Name: i18n.T("Darner 配置导出 (*.ini)"), Extensions: []string{"ini"}},
		{Name: i18n.T("所有文件"), Extensions: []string{"*"}},
	}
	a.afterDialog(a.pickFile(i18n.T("导入配置方案"), filters), func(path string) {
		if a.running {
			a.setMessage(a.disabledMessage())
			a.bump()
			return
		}
		if st, err := os.Stat(path); err == nil && st.Size() > profile.MaxImportSize {
			a.setMessage(i18n.T("导入失败：") + profileErrorText(profile.ErrTooLarge))
			a.bump()
			return
		}
		data, err := os.ReadFile(path)
		if err != nil {
			a.setMessage(i18n.T("读取导入文件失败：") + err.Error())
			a.bump()
			return
		}
		p, err := prepareImportedProfile(data)
		if err != nil {
			a.setMessage(i18n.T("导入失败：") + profileErrorText(err))
			a.bump()
			return
		}
		if strings.TrimSpace(p.Meta.Name) == "" {
			base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			p.Meta.Name = sanitizeMetaValue(base)
			if p.Meta.Name == "" {
				p.Meta.Name = i18n.T("导入方案")
			}
		}
		if strings.TrimSpace(p.Meta.CreatedAt) == "" {
			p.Meta.CreatedAt = time.Now().Format(time.RFC3339)
		}
		ws, err := core.LoadWorkspace(a.paths, a.env)
		if err != nil {
			a.setMessage(i18n.T("导入失败：读取当前配置出错：") + err.Error())
			a.bump()
			return
		}
		a.pendingImport = p
		a.pendingImportDiff = diffProfile(ws, a.paths, p)
		a.profileDialogErr.Set("")
		a.importPreviewOpen.Set(true)
	})
}

func (a *App) confirmImportProfile(apply bool) {
	p := a.pendingImport
	if p == nil {
		a.importPreviewOpen.Set(false)
		return
	}
	if a.running {
		a.profileDialogErr.Set(i18n.T("游戏运行中，已锁定方案修改。"))
		return
	}
	if apply {
		entry, err := saveProfileToLibrary(a.env, a.base, p, true, "")
		if err != nil {
			a.profileDialogErr.Set(i18n.T("保存方案失败：") + profileErrorText(err))
			return
		}
		a.importPreviewOpen.Set(false)
		a.pendingImport = nil
		a.profileDialogErr.Set("")
		if err := a.applyProfileEntry(entry, i18n.T("已保存到方案库并应用")); err != nil {
			a.setMessage(err.Error())
			a.bump()
		}
		return
	}
	if _, err := saveProfileToLibrary(a.env, a.base, p, true, ""); err != nil {
		a.profileDialogErr.Set(i18n.T("保存方案失败：") + profileErrorText(err))
		return
	}
	a.importPreviewOpen.Set(false)
	a.pendingImport = nil
	a.profileDialogErr.Set("")
	a.setMessage(i18n.T("已导入方案「") + p.Meta.Name + i18n.T("」到方案库（未应用）。"))
	a.bump()
}

func (a *App) askApplyProfile(e profileEntry) {
	if a.running {
		a.setMessage(a.disabledMessage())
		a.bump()
		return
	}
	ws, err := core.LoadWorkspace(a.paths, a.env)
	if err != nil {
		a.setMessage(i18n.T("读取当前配置失败：") + err.Error())
		a.bump()
		return
	}
	a.pendingApplyEntry = e
	a.pendingApplyDiff = diffProfile(ws, a.paths, e.Profile)
	a.profileDialogErr.Set("")
	a.applyPreviewOpen.Set(true)
}

func (a *App) confirmApplyProfile() {
	if a.running {
		a.profileDialogErr.Set(i18n.T("游戏运行中，已锁定方案应用。"))
		return
	}
	if err := a.applyProfileEntry(a.pendingApplyEntry, i18n.T("已应用")); err != nil {
		a.profileDialogErr.Set(err.Error())
		return
	}
	a.applyPreviewOpen.Set(false)
	a.profileDialogErr.Set("")
}

func (a *App) applyProfileEntry(entry profileEntry, verb string) error {
	if entry.Profile == nil {
		return errors.New(i18n.T("方案为空"))
	}
	ws, err := core.LoadWorkspace(a.paths, a.env)
	if err != nil {
		return fmt.Errorf(i18n.T("读取当前配置失败：%w"), err)
	}
	diff := diffProfile(ws, a.paths, entry.Profile)
	backupMeta := profile.Metadata{
		Name:          i18n.T("应用前备份"),
		Author:        "darner-dina",
		DarnerVersion: a.displayVersion(),
		CreatedAt:     time.Now().Format(time.RFC3339),
		Note:          i18n.T("应用方案「") + entry.DisplayName() + i18n.T("」前自动备份"),
	}
	snap, err := snapshotCurrentProfile(ws, backupMeta)
	if err != nil {
		return fmt.Errorf(i18n.T("生成应用前备份失败：%w"), err)
	}
	if err := backupBeforeApply(a.env, a.base, snap); err != nil {
		return fmt.Errorf(i18n.T("应用前备份失败，已取消应用：%w"), err)
	}
	if len(diff.Changes) == 0 {
		a.reloadWorkspaceAndRedraw()
		a.setMessage(fmt.Sprintf(i18n.T("%s方案「%s」：%s（未修改文件；应用前备份已记录）。"), verb, entry.DisplayName(), diff.Summary()))
		a.bump()
		return nil
	}
	applied, err := applyProfileDiff(ws, a.paths, diff)
	if err != nil {
		a.reloadWorkspaceAndRedraw()
		return fmt.Errorf(i18n.T("应用方案失败：%w"), err)
	}
	a.reloadWorkspaceAndRedraw()
	msg := fmt.Sprintf(i18n.T("%s方案「%s」：已写入 %d 项"), verb, entry.DisplayName(), applied)
	if len(diff.Skipped) > 0 {
		msg += fmt.Sprintf(i18n.T("，跳过 %d 项（环境变量固定等）"), len(diff.Skipped))
	}
	if !diff.DLSS5Included {
		msg += i18n.T("；方案不含 DLSS 5 段，dlss5.ini 未改动")
	}
	msg += i18n.T("；原配置已自动备份（仅保留最近 5 份）。")
	a.setMessage(msg)
	a.bump()
	return nil
}

func (a *App) exportProfile(entry profileEntry) {
	if a.running {
		a.setMessage(a.disabledMessage())
		a.bump()
		return
	}
	if entry.Profile == nil {
		a.setMessage(i18n.T("导出失败：方案为空。"))
		a.bump()
		return
	}
	cp := &profile.Profile{
		Meta:     entry.Profile.Meta,
		Sections: entry.Profile.Sections,
		DLSS5:    entry.Profile.DLSS5,
	}
	sanitizeProfileMeta(cp)
	data, err := cp.Serialize()
	if err != nil {
		a.setMessage(i18n.T("导出失败：") + profileErrorText(err))
		a.bump()
		return
	}
	filters := []mygo.FileFilter{
		{Name: i18n.T("Darner 配置导出 (*.ini)"), Extensions: []string{"ini"}},
		{Name: i18n.T("所有文件"), Extensions: []string{"*"}},
	}
	entryName := entry.DisplayName()
	a.afterDialog(a.pickSave(i18n.T("导出配置方案"), "darner-settings-export.ini", filters), func(path string) {
		if err := writeFileAtomic(path, data, 0o644); err != nil {
			a.setMessage(i18n.T("导出失败：") + err.Error())
			a.bump()
			return
		}
		a.setMessage(fmt.Sprintf(
			i18n.T("已导出方案「%s」到 %s。请留意：游戏内 F1 导入忽略未知段，不会应用 [darner-dina] 元数据与 [darner-dina-dlss5] 段（DLSS 5 的 9 项不会随 F1 导入生效）。"),
			entryName, path))
		a.bump()
	})
}

func (a *App) askDeleteProfile(e profileEntry) {
	if a.running {
		a.setMessage(a.disabledMessage())
		a.bump()
		return
	}
	if e.Builtin {
		a.setMessage(i18n.T("内置方案只读，不能删除。"))
		a.bump()
		return
	}
	a.pendingDeleteEntry = e
	a.deleteProfileOpen.Set(true)
}

func (a *App) confirmDeleteProfile() {
	e := a.pendingDeleteEntry
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定方案删除。"))
		a.bump()
		return
	}
	name := e.DisplayName()
	if err := deleteProfileEntry(a.env, a.base, e); err != nil {
		a.setMessage(i18n.T("删除方案失败：") + err.Error())
		a.bump()
		return
	}
	a.deleteProfileOpen.Set(false)
	a.setMessage(i18n.T("已删除方案「") + name + "」。")
	a.bump()
}
