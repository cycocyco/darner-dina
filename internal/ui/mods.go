package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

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
	return "未命名模组"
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
		a.pageHeader("模组", "管理 Darner 当前生效的 mods 目录：查看、导入、启用或禁用，删除会移入 Windows 回收站。")
		if a.running {
			mgo.Text("游戏运行中：模组管理已锁定，避免与游戏内加载冲突（退出游戏后自动解锁）。").
				Style(s.FontSize(12.5), s.TextColor(colAmber), s.Padding(4, 0, 0, 0))
		}
		dir := a.effectiveModsDir()
		mods, err := core.ListMods(a.paths)
		a.modsToolbarCard(dir, len(mods))
		a.modsListCard(mods, err)
		mgo.Row().Style(s.Padding(10, 2, 0, 2)).Children(func() {
			mgo.Text(a.messageSig).Style(
				s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1), s.SingleLine(true),
			)
		})
		mgo.AlertDialog(a.deleteModOpen, "删除模组？", func() string {
			name := modDisplayName(a.pendingDeleteMod)
			return fmt.Sprintf("将把「%s」移入 Windows 回收站（可在回收站还原），不会直接删除文件。", name)
		},
			mgo.AlertButton{Label: "取消"},
			mgo.AlertButton{Label: "删除到回收站", Destructive: true, OnClick: a.confirmDeleteMod},
		)
	})
}

func (a *App) modsToolbarCard(dir string, count int) {
	card("模组管理", fmt.Sprintf("当前生效目录 · %d 个文件", count), func() {
		cardRows(func() {
			selected := a.selectedModsDir()
			mode := "自动"
			if selected != "" {
				mode = "手动选择"
			}
			dirDesc := dir
			if dirDesc == "" {
				dirDesc = "未定位 darner.exe，无法确定 mods 目录"
			}
			row("当前生效模组目录", dirDesc, mode, false, func() {
				pick := smallButton("选择目录…", a.chooseModsDir)
				reset := smallButton("恢复自动", a.restoreModsDirAuto)
				if a.running {
					pick = pick.Disabled(true)
					reset = reset.Disabled(true)
				}
				_ = pick
				_ = reset
			})

			// Master switch: stored in launcher config, injected at launch.
			row("全部禁用模组", "开启后启动游戏时注入环境变量 DARNER_NO_MODS=1，不移动或改名现有文件；保存在启动器配置 config.json。", "", false, func() {
				sig := mgo.NewSignal(a.disableAllMods)
				sw := switchControl(sig, "全部禁用模组")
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

			row("mods 目录", dirDesc, "", false, func() {
				open := smallButtonNamed("打开 mods 目录", "打开 mods 目录", a.onOpenModsDir)
				if a.running || dir == "" {
					open = open.Disabled(true)
				}
				_ = open
			})

			row("导入模组", "从系统多选文件对话框选择 .dll / .asi 文件，复制到当前生效的 mods 目录（同名不覆盖）。", "", true, func() {
				imp := smallButtonNamed("导入模组", "导入模组…", a.onImportMods)
				if a.running {
					imp = imp.Disabled(true)
				}
				_ = imp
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
	a.afterDialog(a.pickDir("选择模组目录"), func(path string) {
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
		a.setMessage("已选择模组目录：" + path + "（启动游戏与工具将注入 DARNER_MODS_DIR）")
	})
}

func (a *App) restoreModsDirAuto() {
	if a.running {
		a.setMessage(a.disabledMessage())
		a.bump()
		return
	}
	if strings.TrimSpace(a.cfg.ModsDir) == "" {
		a.setMessage("模组目录已是自动模式。")
		a.bump()
		return
	}
	a.cfg.ModsDir = ""
	a.saveConfig()
	a.reload()
	if dir := a.effectiveModsDir(); dir != "" {
		a.setMessage("已恢复自动模组目录：" + dir)
	} else {
		a.setMessage("已恢复自动模组目录。")
	}
}

func (a *App) modsListCard(mods []core.ModInfo, err error) {
	card("已安装模组", "同名文件先到者生效；vicehook.dll 为 ViceHook 宿主，exe 上级 winmm.dll 为代理标注", func() {
		if err != nil {
			mgo.Column().Style(s.Padding(12, 20, 16)).Children(func() {
				mgo.Text("读取模组列表失败："+err.Error()).Style(s.FontSize(12.5), s.TextColor(colAmber))
			})
			return
		}
		if len(mods) == 0 {
			mgo.Column().Style(s.Padding(16, 20, 20)).Children(func() {
				mgo.Text("当前没有模组。点击「导入模组…」添加 .dll / .asi 文件，或打开 mods 目录手动放入。").
					Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.55))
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
					tagBadge("ViceHook 宿主", colTextDim)
				}
				if m.IsWinmmProxy {
					tagBadge("winmm 代理", colTextDim)
				}
				if m.Shadowed {
					tagBadge("被遮蔽（先到者生效）", colAmber)
				}
				if !m.Enabled {
					tagBadge("已禁用", colTextFaint)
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
			sw := switchControl(sig, "启用 "+name)
			if a.running {
				sw = sw.Disabled(true)
			}
			sw = sw.OnChange(func() {
				a.setModEnabled(info, sig.Peek())
			})
			_ = sw
			del := smallButtonNamed("删除 "+name, "删除", func() { a.askDeleteMod(m) })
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
		a.setMessage("已开启全部禁用模组：下次启动游戏将注入 DARNER_NO_MODS=1（不移动或改名现有文件）。")
	} else {
		a.setMessage("已关闭全部禁用模组：下次启动游戏不再注入 DARNER_NO_MODS=1。")
	}
	a.bump()
}

func (a *App) setModEnabled(m core.ModInfo, enabled bool) {
	if a.running {
		a.bump()
		return
	}
	name := modDisplayName(m)
	if err := core.SetModEnabled(m.Path, enabled); err != nil {
		a.setMessage("切换模组启用状态失败：" + err.Error())
		a.bump()
		return
	}
	if enabled {
		a.setMessage("已启用「" + name + "」。")
	} else {
		a.setMessage("已禁用「" + name + "」（重命名为 .disabled）。")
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
		a.setMessage("删除模组失败：" + err.Error())
		a.bump()
		return
	}
	a.setMessage("已将「" + modDisplayName(m) + "」移入 Windows 回收站。")
	a.bump()
}

func (a *App) onImportMods() {
	if a.running {
		a.setMessage(a.disabledMessage())
		a.bump()
		return
	}
	filters := []mygo.FileFilter{
		{Name: "模组文件（.dll / .asi）", Extensions: []string{"dll", "asi"}},
		{Name: "所有文件", Extensions: []string{"*"}},
	}
	get := func() ([]string, bool) {
		return a.pickFiles("导入模组（可多选）", filters, true)()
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
				a.setMessage(fmt.Sprintf("已导入 %d 个模组（%s），其余失败：%v", len(imported), strings.Join(imported, "、"), err))
			} else {
				a.setMessage("导入模组失败：" + err.Error())
			}
		} else {
			a.setMessage(fmt.Sprintf("已导入 %d 个模组：%s", len(imported), strings.Join(imported, "、")))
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
		a.setMessage("未定位 darner.exe，无法确定 mods 目录。")
		a.bump()
		return
	}
	if a.win == nil {
		if err := a.opts.OpenPath(dir); err != nil {
			a.setMessage("无法打开 mods 目录：" + err.Error())
		} else {
			a.setMessage("已打开 mods 目录：" + dir)
		}
		a.bump()
		return
	}
	go func() {
		err := a.opts.OpenPath(dir)
		a.win.Update(func() {
			if err != nil {
				a.setMessage("无法打开 mods 目录：" + err.Error())
			} else {
				a.setMessage("已打开 mods 目录：" + dir)
			}
			a.bump()
		})
	}()
}
