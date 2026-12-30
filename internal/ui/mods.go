package ui

import (
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"path/filepath"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// Mods page category tabs. The order matches the segmented control:
// 全部 / 脚本 / 插件 / 流式 / DLL.
const (
	modsTabAll = iota
	modsTabScripts
	modsTabPlugins
	modsTabStream
	modsTabDLL
)

func modCategoryForTab(tab int) core.ModCategory {
	switch tab {
	case modsTabScripts:
		return core.ModCategoryScript
	case modsTabPlugins:
		return core.ModCategoryPlugin
	case modsTabStream:
		return core.ModCategoryStream
	case modsTabDLL:
		return core.ModCategoryDLL
	default:
		return core.ModCategoryAll
	}
}

func formatModSize(n int64) string {
	const unit = int64(1024)
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	units := []string{"KB", "MB", "GB"}
	v := float64(n) / float64(unit)
	idx := 0
	for v >= 1024 && idx < len(units)-1 {
		v /= 1024
		idx++
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f %s", v, units[idx])
	}
	return fmt.Sprintf("%.1f %s", v, units[idx])
}

func modDisplayName(m core.ModInfo) string {
	if n := strings.TrimSpace(m.Name); n != "" {
		return n
	}
	if m.Path != "" {
		return filepath.Base(m.Path)
	}
	return i18n.T("未命名模组")
}

func modDisplayDir(m core.ModInfo) string {
	if d := strings.TrimSpace(m.Dir); d != "" {
		return d
	}
	if m.Path != "" {
		return filepath.Dir(m.Path)
	}
	return ""
}

func (a *App) modsPage() {
	a.frameContentPadding(func() {
		a.pageHeader(i18n.T("模组"), i18n.T("管理 Darner 当前生效的 mods 目录：查看、导入、启用或禁用，删除会移入 Windows 回收站。"))
		a.modsDisclaimer()
		if a.running {
			mgo.Text(i18n.T("游戏运行中：模组管理已锁定，避免与游戏内加载冲突（退出游戏后自动解锁）。")).
				Style(s.FontSize(12.5), s.TextColor(colAmber), s.Padding(4, 0, 0, 0))
		}
		a.modsMultiDirWarning()
		a.modsCategoryBar()
		mgo.Dynamic(func() {
			category := modCategoryForTab(a.modsTab.Get())
			mods, err := core.ListModCategory(a.paths, category)
			a.modsListCard(mods, err, category)
		})
		// The management card is category-independent, so it sits below
		// the installed-mods list and shows under every tab.
		dir := a.effectiveModsDir()
		allMods, _ := core.ListModCategory(a.paths, core.ModCategoryAll)
		a.modsToolbarCard(dir, len(allMods))
		mgo.Row().Style(s.Padding(10, 2, 0, 2)).Children(func() {
			mgo.Text(a.messageSig).Style(
				s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1), s.SingleLine(true),
			)
		})
		mgo.AlertDialog(a.deleteModOpen, i18n.T("删除模组？"), func() string {
			name := modDisplayName(a.pendingDeleteMod)
			return fmt.Sprintf(i18n.T("将把「%s」移入 Windows 回收站（可在回收站还原），不会直接删除文件。"), name)
		},
			mgo.AlertButton{Label: i18n.T("取消")},
			mgo.AlertButton{Label: i18n.T("删除到回收站"), Destructive: true, OnClick: a.confirmDeleteMod},
		)
	})
}

func (a *App) modsDisclaimer() {
	mgo.Text(i18n.T("模组由第三方提供，能否运行取决于 Darner 本体与模组本身的兼容性，启动器仅负责文件管理。")).
		Style(s.FontSize(11.5), s.TextColor(colTextFaint), s.Padding(2, 0, 0, 0), s.LineHeight(1.45))
}

// modsCategoryBar is the category segmented control, centered, with the
// import button on the same row at the left edge (aligned with the card
// below); equal grow spacers keep the control true-center.
func (a *App) modsCategoryBar() {
	mgo.Row().
		Style(s.Width(s.Fill), s.Margin(10, 0, 2, 0), s.Align(s.Center)).
		Children(func() {
			mgo.Row().
				Style(s.Grow(1), s.Justify(s.Start)).
				Children(func() {
					imp := smallButton(i18n.T("导入模组"), a.onImportMods)
					if a.running {
						imp = imp.Disabled(true)
					}
					_ = imp
				})
			segmentedControl(a.modsTab,
				i18n.T("全部"), i18n.T("脚本"), i18n.T("插件"), i18n.T("流式"), i18n.T("DLL"))
			mgo.Box().Style(s.Grow(1))
		})
}

// modsMultiDirWarning shows a one-line note when mods sit in several
// folders Darner reads (the game loads all of them), or when a custom
// folder is selected but folders outside it still hold mods.
func (a *App) modsMultiDirWarning() {
	summary, err := core.ModDirSummary(a.paths)
	if err != nil {
		return
	}
	var withMods, outside []core.ModDirInfo
	custom := a.selectedModsDir() != ""
	for _, d := range summary {
		if d.Count == 0 {
			continue
		}
		withMods = append(withMods, d)
		if custom && !d.Selected {
			outside = append(outside, d)
		}
	}
	if !(custom && len(outside) > 0) && !(!custom && len(withMods) > 1) {
		return
	}
	mgo.Column().Style(
		s.Padding(8, 14),
		s.Margin(10, 0, 0, 0),
		s.Background(colSurface),
		s.BorderWidth(1),
		s.BorderColor(colBorderStrong),
		s.Radius(10),
	).Children(func() {
		mgo.Text(i18n.T("当前检测到有多个模组目录生效")).
			Style(s.FontSize(12.5), s.TextColor(colTextDim), s.LineHeight(1.5))
	})
}

func (a *App) modsToolbarCard(dir string, count int) {
	card(i18n.T("模组管理"), fmt.Sprintf(i18n.T("当前生效目录 · %d 个文件"), count), func() {
		cardRows(func() {
			selected := a.selectedModsDir()
			mode := i18n.T("自动")
			if selected != "" {
				mode = i18n.T("手动选择")
			}
			dirDesc := dir
			if dirDesc == "" {
				dirDesc = i18n.T("未定位 darner.exe，无法确定 mods 目录")
			}
			row(i18n.T("当前生效模组目录"), dirDesc, mode, false, func() {
				pick := smallButton(i18n.T("选择目录…"), a.chooseModsDir)
				reset := smallButton(i18n.T("恢复自动"), a.restoreModsDirAuto)
				if a.running {
					pick = pick.Disabled(true)
					reset = reset.Disabled(true)
				}
				_ = pick
				_ = reset
			})

			// Master switch: stored in launcher config, injected at launch.
			row(i18n.T("全部禁用模组"), i18n.T("开启后启动游戏时注入环境变量 DARNER_NO_MODS=1，不移动或改名现有文件；保存在启动器配置 config.json。"), "", false, func() {
				sig := mgo.NewSignal(a.disableAllMods)
				sw := switchControl(sig, i18n.T("全部禁用模组"))
				if a.running {
					sw = sw.Disabled(true)
				}
				sw = sw.OnChange(func() {
					if a.running {
						return
					}
					a.setDisableAllMods(sig.Peek())
				})
				_ = sw
			})

			row(i18n.T("mods 目录"), dirDesc, "", true, func() {
				open := smallButtonNamed(i18n.T("打开 mods 目录"), i18n.T("打开 mods 目录"), a.onOpenModsDir)
				if a.running || dir == "" {
					open = open.Disabled(true)
				}
				_ = open
			})
		})
	})
}

// selectedModsDir is the mods folder chosen in config.json, or "" when the
// launcher is in automatic mode.
func (a *App) selectedModsDir() string {
	if v := strings.TrimSpace(a.paths.ModsDirOverride); v != "" {
		return v
	}
	return strings.TrimSpace(a.cfg.ModsDir)
}

// effectiveModsDir is the actual mods folder in use, matching what the mods
// page lists and what launch/tools inject as DARNER_MODS_DIR.
func (a *App) effectiveModsDir() string {
	if a.selectedModsDir() == "" && a.paths.DarnerExe == "" {
		return ""
	}
	return core.ModsDir(a.paths)
}

func (a *App) chooseModsDir() {
	if a.running {
		a.setMessage(a.disabledMessage())
		a.bump()
		return
	}
	a.afterDialog(a.pickDir(i18n.T("选择模组目录")), func(path string) {
		if a.running {
			a.setMessage(a.disabledMessage())
			a.bump()
			return
		}
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		a.cfg.ModsDir = path
		a.saveConfig()
		a.reload()
		a.setMessage(i18n.T("已选择模组目录：") + path + i18n.T("（启动游戏与工具将注入 DARNER_MODS_DIR）"))
	})
}

func (a *App) restoreModsDirAuto() {
	if a.running {
		a.setMessage(a.disabledMessage())
		a.bump()
		return
	}
	if strings.TrimSpace(a.cfg.ModsDir) == "" {
		a.setMessage(i18n.T("模组目录已是自动模式。"))
		a.bump()
		return
	}
	a.cfg.ModsDir = ""
	a.saveConfig()
	a.reload()
	if dir := a.effectiveModsDir(); dir != "" {
		a.setMessage(i18n.T("已恢复自动模组目录：") + dir)
	} else {
		a.setMessage(i18n.T("已恢复自动模组目录。"))
	}
}

func (a *App) modsListCard(mods []core.ModInfo, err error, category core.ModCategory) {
	card(i18n.T("已安装模组"), i18n.T("同名文件先到者生效；vicehook.dll 为 ViceHook 宿主，exe 上级 winmm.dll 为代理标注"), func() {
		if err != nil {
			mgo.Column().Style(s.Padding(12, 20, 16)).Children(func() {
				mgo.Text(i18n.T("读取模组列表失败：")+err.Error()).Style(s.FontSize(12.5), s.TextColor(colAmber))
			})
			return
		}
		if len(mods) == 0 {
			mgo.Column().Style(s.Padding(16, 20, 20)).Children(func() {
				if category == core.ModCategoryAll || category == core.ModCategoryDLL {
					mgo.Text(i18n.T("当前没有模组。点击「导入模组…」添加 .dll / .asi 文件，或打开 mods 目录手动放入。")).
						Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.55))
				} else {
					dir := ""
					folders := core.ModCategoryFolders(a.paths)
					switch category {
					case core.ModCategoryScript:
						dir = folders.Scripts
					case core.ModCategoryPlugin:
						dir = folders.Plugins
					case core.ModCategoryStream:
						dir = folders.Stream
					}
					msg := i18n.T("该分类暂无文件。")
					if dir != "" {
						msg += " " + dir
					}
					mgo.Text(msg).Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.55))
				}
			})
			return
		}
		mgo.Column().Style(s.Padding(4, 20, 8)).Children(func() {
			for i, m := range mods {
				a.modRow(m, i == len(mods)-1)
			}
		})
	})
}

func (a *App) modRow(m core.ModInfo, last bool) {
	name := modDisplayName(m)
	rowStyle := s.Of(
		s.Width(s.Fill),
		s.Padding(8, 0),
		s.MinHeight(56),
		s.Gap(14),
		s.Align(s.Center),
		s.Direction(s.Horizontal),
	)
	if !last {
		rowStyle = s.Of(rowStyle, s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Hex("#282828")))
	}
	mgo.Row().Style(rowStyle).Children(func() {
		mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			mgo.Row().Style(s.Align(s.Center), s.Gap(7), s.Wrap(true)).Children(func() {
				mgo.Text(name).Style(
					s.FontSize(13.5),
					s.FontWeight(s.Medium),
					s.TextColor(colText),
				)
				if m.IsHost {
					tagBadge(i18n.T("ViceHook 宿主"), colTextDim)
				}
				if m.IsWinmmProxy {
					tagBadge(i18n.T("winmm 代理"), colTextDim)
				}
				if m.Duplicate && m.Effective {
					tagBadge(i18n.T("实际生效"), colAmber)
				}
				if m.Shadowed {
					tagBadge(i18n.T("被遮蔽（先到者生效）"), colAmber)
				}
				if !m.Enabled {
					tagBadge(i18n.T("已禁用"), colTextFaint)
				}
			})
			desc := formatModSize(m.Size)
			if d := modDisplayDir(m); d != "" {
				desc += " · " + d
			}
			mgo.Text(desc).Style(
				s.FontSize(11.5),
				s.TextColor(colTextFaint),
				s.SingleLine(true),
			)
		})
		mgo.Row().Style(s.Align(s.Center), s.Gap(10), s.NoShrink(true)).Children(func() {
			info := m
			sig := mgo.NewSignal(m.Enabled)
			sw := switchControl(sig, i18n.T("启用 ")+name)
			if a.running {
				sw = sw.Disabled(true)
			}
			sw = sw.OnChange(func() {
				a.setModEnabled(info, sig.Peek())
			})
			_ = sw
			del := smallButtonNamed(i18n.T("删除 ")+name, i18n.T("删除"), func() { a.askDeleteMod(m) })
			if a.running {
				del = del.Disabled(true)
			}
			_ = del
		})
	})
}

func (a *App) setDisableAllMods(on bool) {
	if a.running {
		return
	}
	a.disableAllMods = on
	a.saveConfig()
	if on {
		a.setMessage(i18n.T("已开启全部禁用模组：下次启动游戏将注入 DARNER_NO_MODS=1（不移动或改名现有文件）。"))
	} else {
		a.setMessage(i18n.T("已关闭全部禁用模组：下次启动游戏不再注入 DARNER_NO_MODS=1。"))
	}
	a.bump()
}

func (a *App) setModEnabled(m core.ModInfo, enabled bool) {
	if a.running {
		a.bump()
		return
	}
	name := modDisplayName(m)
	if err := core.SetModEnabledForCategory(m.Path, enabled, m.Category); err != nil {
		a.setMessage(i18n.T("切换模组启用状态失败：") + err.Error())
		a.bump()
		return
	}
	if enabled {
		a.setMessage(i18n.T("已启用「") + name + "」。")
	} else {
		a.setMessage(i18n.T("已禁用「") + name + i18n.T("」（重命名为 .disabled）。"))
	}
	a.bump()
}

func (a *App) askDeleteMod(m core.ModInfo) {
	if a.running {
		return
	}
	a.pendingDeleteMod = m
	a.deleteModOpen.Set(true)
}

func (a *App) confirmDeleteMod() {
	m := a.pendingDeleteMod
	if a.running {
		a.bump()
		return
	}
	if err := core.DeleteModToRecycleBin(m.Path); err != nil {
		a.setMessage(i18n.T("删除模组失败：") + err.Error())
		a.bump()
		return
	}
	a.setMessage(i18n.T("已将「") + modDisplayName(m) + i18n.T("」移入 Windows 回收站。"))
	a.bump()
}

func (a *App) onImportMods() {
	if a.running {
		a.setMessage(a.disabledMessage())
		a.bump()
		return
	}
	filters := []mygo.FileFilter{
		{Name: i18n.T("模组文件（.dll / .asi）"), Extensions: []string{"dll", "asi"}},
		{Name: i18n.T("所有文件"), Extensions: []string{"*"}},
	}
	get := func() ([]string, bool) {
		return a.pickFiles(i18n.T("导入模组（可多选）"), filters, true)()
	}
	a.afterDialogMulti(get, func(files []string) {
		if a.running {
			a.setMessage(a.disabledMessage())
			a.bump()
			return
		}
		imported, err := core.ImportMods(a.paths, files)
		if err != nil {
			if len(imported) > 0 {
				a.setMessage(fmt.Sprintf(i18n.T("已导入 %d 个模组（%s），其余失败：%v"), len(imported), strings.Join(imported, "、"), err))
			} else {
				a.setMessage(i18n.T("导入模组失败：") + err.Error())
			}
		} else {
			a.setMessage(fmt.Sprintf(i18n.T("已导入 %d 个模组：%s"), len(imported), strings.Join(imported, "、")))
		}
		a.bump()
	})
}

func (a *App) onOpenModsDir() {
	if a.running {
		return
	}
	dir := a.effectiveModsDir()
	if dir == "" {
		a.setMessage(i18n.T("未定位 darner.exe，无法确定 mods 目录。"))
		a.bump()
		return
	}
	if a.win == nil {
		if err := a.opts.OpenPath(dir); err != nil {
			a.setMessage(i18n.T("无法打开 mods 目录：") + err.Error())
		} else {
			a.setMessage(i18n.T("已打开 mods 目录：") + dir)
		}
		a.bump()
		return
	}
	go func() {
		err := a.opts.OpenPath(dir)
		a.win.Update(func() {
			if err != nil {
				a.setMessage(i18n.T("无法打开 mods 目录：") + err.Error())
			} else {
				a.setMessage(i18n.T("已打开 mods 目录：") + dir)
			}
			a.bump()
		})
	}()
}
