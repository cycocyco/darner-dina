package ui

import (
	"context"
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

const (
	maxToolLogLines   = 5000
	maxToolLogShown   = 160
	maxLatestLogBytes = 64 << 10
	maxLatestLogLines = 200
)

func toolDisplayName(tool string) string {
	switch tool {
	case core.ToolPreload:
		return i18n.T("预编译着色器")
	case core.ToolClearShaders:
		return i18n.T("清理着色器缓存")
	case core.ToolZipLogs:
		return i18n.T("打包日志")
	case core.ToolNVProfile:
		return i18n.T("检查 NVIDIA 着色器堆")
	case core.ToolGetXess:
		return i18n.T("获取 XeSS 帧生成文件")
	default:
		return tool
	}
}

func (a *App) toolsPage() {
	a.frameContentPadding(func() {
		a.pageHeader(i18n.T("工具与日志"), i18n.T("预编译着色器、清理缓存、打包日志、打开常用目录、独立目录整理、存档管理与迁移；破坏性操作在游戏运行中锁定。"))
		if a.running {
			mgo.Text(i18n.T("游戏运行中：工具执行与存档迁移已锁定（存档导入同样锁定，导出仍可用）；打开文件夹与查看日志仍可用（退出游戏后自动解锁）。")).
				Style(s.FontSize(12.5), s.TextColor(colAmber), s.Padding(4, 0, 0, 0))
		}
		a.toolsActionsCard()
		if a.toolRunning != "" || len(a.toolLog) > 0 {
			a.toolLogCard()
		}
		a.openFoldersCard()
		a.latestLogCard()
		a.saveManagementCard()
		a.saveMigrationCard()
		a.independentDirCard()
		a.shortcutsCard()
		mgo.Row().Style(s.Padding(10, 2, 0, 2)).Children(func() {
			mgo.Text(a.messageSig).Style(
				s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1), s.SingleLine(true),
			)
		})
		a.clearShadersDialog()
		a.saveImportConfirmDialog()
		a.moveConfirmDialog()
	})
}

func (a *App) toolsActionsCard() {
	toolBusy := a.toolRunning != ""
	lock := a.running || toolBusy
	a.foldableCard("tools-actions", i18n.T("Darner 工具"), i18n.T("直接运行 darner.exe 子命令；输出实时显示在下方"), func() {
		cardRows(func() {
			preloadDesc := i18n.T("运行 darner.exe preload，提前翻译着色器并构建管线；流式输出可随时取消。")
			if a.toolRunning == core.ToolPreload {
				preloadDesc = i18n.T("正在运行 darner.exe preload…")
			}
			row(i18n.T("预编译着色器"), preloadDesc, "", false, func() {
				label := i18n.T("开始预编译")
				if a.toolRunning == core.ToolPreload {
					label = i18n.T("预编译中…")
				}
				btn := smallButtonNamed(i18n.T("开始预编译着色器"), label, func() {
					a.startTool(core.ToolPreload)
				})
				if lock {
					btn = btn.Disabled(true)
				}
				_ = btn
			})
			row(i18n.T("清理着色器缓存"), i18n.T("运行 darner.exe clear-shaders，删除已生成的着色器与管线缓存；下次启动会重新生成（耗时较长），不影响存档与设置。"), "", false, func() {
				btn := smallButtonDanger(i18n.T("清理缓存…"), func() { a.askClearShaders() })
				if lock {
					btn = btn.Disabled(true)
				}
				_ = btn
			})
			row(i18n.T("打包日志"), i18n.T("运行 darner.exe zip-logs 把日志与设置打包为 ZIP；完成后打开日志目录。"), "", false, func() {
				label := i18n.T("开始打包")
				if a.toolRunning == core.ToolZipLogs {
					label = i18n.T("打包中…")
				}
				btn := smallButtonNamed(i18n.T("开始打包日志"), label, func() {
					a.startTool(core.ToolZipLogs)
				})
				if lock {
					btn = btn.Disabled(true)
				}
				_ = btn
			})
			row(i18n.T("NVIDIA 着色器堆"), i18n.T("只读检查 NVIDIA 着色器堆配置（darner.exe nv-profile）；不修改驱动设置，需要管理员权限的设置不在此处执行。"), "", false, func() {
				label := i18n.T("检查状态")
				if a.toolRunning == core.ToolNVProfile {
					label = i18n.T("检查中…")
				}
				btn := smallButtonNamed(i18n.T("检查 NVIDIA 着色器堆状态"), label, func() {
					a.startTool(core.ToolNVProfile)
				})
				if lock {
					btn = btn.Disabled(true)
				}
				_ = btn
			})
			row(i18n.T("XeSS 帧生成文件"), i18n.T("运行 darner.exe get-xess 获取 Intel XeSS 帧生成文件到 Darner 文件夹 intel-xess\\（上游校验 SHA-256）；选 XeSS 帧生成时需要。"), "", true, func() {
				label := i18n.T("开始获取")
				if a.toolRunning == core.ToolGetXess {
					label = i18n.T("获取中…")
				}
				btn := smallButtonNamed(i18n.T("获取 XeSS 帧生成文件"), label, func() {
					a.startTool(core.ToolGetXess)
				})
				if lock {
					btn = btn.Disabled(true)
				}
				_ = btn
			})
		})
	})
}

func (a *App) toolLogCard() {
	hint := i18n.T("流式输出（最多保留 ") + fmt.Sprintf("%d", maxToolLogShown) + i18n.T(" 行）")
	if a.toolRunning != "" {
		hint = i18n.T("正在运行：") + toolDisplayName(a.toolRunning)
	}
	a.foldableCard("tools-output", i18n.T("输出"), hint, func() {
		mgo.Column().Style(s.Padding(10, 20, 16), s.Gap(8)).Children(func() {
			mgo.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				status := i18n.T("空闲")
				if a.toolRunning != "" {
					status = i18n.T("正在运行：") + toolDisplayName(a.toolRunning)
				}
				mgo.Text(status).Style(s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1))
				if a.toolRunning != "" {
					btn := smallButtonDanger(i18n.T("取消"), a.cancelTool)
					_ = btn
				} else if len(a.toolLog) > 0 {
					btn := smallButtonNamed(i18n.T("清空工具输出"), i18n.T("清空输出"), func() {
						a.toolLog = nil
						a.toolLogRev.Set(a.toolLogRev.Peek() + 1)
						a.bump()
					})
					_ = btn
				}
			})
			mgo.ScrollView().
				Style(
					s.Width(s.Fill),
					s.Height(220),
					s.Background(colInk),
					s.BorderWidth(1),
					s.BorderColor(colBorderStrong),
					s.Radius(8),
				).
				Children(func() {
					mgo.Dynamic(func() {
						a.toolLogRev.Get()
						lines := a.toolLogTail(maxToolLogShown)
						mgo.Column().Style(s.Padding(10, 12), s.Gap(2), s.Width(s.Fill)).Children(func() {
							for _, line := range lines {
								text := line
								mgo.Text(text).
									Style(
										s.Font("Consolas, Cascadia Mono, Noto Sans Mono, monospace"),
										s.FontSize(11.5),
										s.TextColor(colTextDim),
										s.LineHeight(1.45),
										s.Wrap(true),
									)
							}
						})
					})
				})
		})
	})
}

func (a *App) toolLogTail(max int) []string {
	if len(a.toolLog) <= max {
		out := make([]string, len(a.toolLog))
		copy(out, a.toolLog)
		return out
	}
	out := make([]string, max)
	copy(out, a.toolLog[len(a.toolLog)-max:])
	return out
}

func (a *App) appendToolLog(line string) {
	a.toolLog = append(a.toolLog, line)
	if len(a.toolLog) > maxToolLogLines {
		a.toolLog = append([]string(nil), a.toolLog[len(a.toolLog)-maxToolLogLines:]...)
	}
	a.toolLogRev.Set(a.toolLogRev.Peek() + 1)
}

func (a *App) askClearShaders() {
	if a.running || a.toolRunning != "" {
		a.setMessage(a.disabledMessage())
		a.bump()
		return
	}
	a.clearConfirmOpen.Set(true)
}

func (a *App) confirmClearShaders() {
	if a.running || a.toolRunning != "" {
		a.bump()
		return
	}
	a.startTool(core.ToolClearShaders)
}

func (a *App) clearShadersDialog() {
	mgo.AlertDialog(a.clearConfirmOpen, i18n.T("清理着色器缓存？"), func() string {
		return i18n.T("将运行 darner.exe clear-shaders，删除已生成的着色器与管线缓存。") +
			i18n.T("不清除存档与设置；下次启动会重新生成缓存，首次进入游戏可能明显变慢。")
	},
		mgo.AlertButton{Label: i18n.T("取消")},
		mgo.AlertButton{Label: i18n.T("清理缓存"), Destructive: true, OnClick: a.confirmClearShaders},
	)
}

func (a *App) startTool(tool string) {
	label := toolDisplayName(tool)
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定工具操作。"))
		a.bump()
		return
	}
	if a.toolRunning != "" {
		a.setMessage(i18n.T("已有工具在运行，请等待完成或先取消。"))
		a.bump()
		return
	}
	if task := a.foregroundBusyTask(); task != "" {
		a.setMessage(task + i18n.T("进行中，请等待完成后再运行工具。"))
		a.bump()
		return
	}
	if validateDarnerExeUI(a.paths.DarnerExe) != nil {
		a.setMessage(i18n.T("未定位 darner.exe。"))
		a.bump()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.toolRunning = tool
	a.toolCancel = cancel
	a.toolLog = nil
	a.appendToolLog("> " + label)
	a.setMessage(i18n.T("正在执行：") + label + "…")
	a.bump()

	post := func(fn func()) {
		if a.win != nil {
			a.win.Update(fn)
			return
		}
		fn()
	}
	run := func() error {
		return a.opts.RunTool(ctx, a.paths, tool, func(line string) {
			post(func() {
				if a.toolRunning != tool {
					return
				}
				a.appendToolLog(line)
			})
		})
	}
	finish := func(err error) { a.finishTool(tool, label, err) }
	if a.win != nil {
		go func() {
			err := run()
			post(func() { finish(err) })
		}()
		return
	}
	finish(run())
}

func (a *App) finishTool(tool, label string, err error) {
	if a.toolRunning != tool {
		return
	}
	a.toolRunning = ""
	a.toolCancel = nil
	switch {
	case errors.Is(err, context.Canceled):
		a.appendToolLog(i18n.T("已取消"))
		a.setMessage(i18n.T("已取消：") + label)
	case err != nil:
		a.appendToolLog(i18n.T("失败：") + err.Error())
		a.setMessage(label + i18n.T("失败：") + err.Error())
	default:
		a.appendToolLog(i18n.T("完成"))
		if tool == core.ToolZipLogs {
			dir := core.LogDir(a.paths)
			if dir == "" {
				a.setMessage(i18n.T("日志已打包。"))
			} else if openErr := a.opts.OpenFolder(dir); openErr != nil {
				a.setMessage(i18n.T("日志已打包，但无法打开日志目录：") + openErr.Error() + i18n.T("（目录：") + dir + "）")
			} else {
				a.setMessage(i18n.T("日志已打包，已打开日志目录：") + dir)
			}
		} else {
			a.setMessage(i18n.T("已完成：") + label)
		}
	}
	a.bump()
}

func (a *App) cancelTool() {
	if a.toolRunning == "" || a.toolCancel == nil {
		return
	}
	a.toolCancel()
	a.setMessage(i18n.T("正在取消：") + toolDisplayName(a.toolRunning) + "…")
	a.bump()
}

type folderTarget struct {
	Title  string
	Action string
	Path   string
}

func (a *App) folderTargets() []folderTarget {
	modsDir := a.effectiveModsDir()
	return []folderTarget{
		{i18n.T("Darner 目录"), i18n.T("打开 Darner 目录"), a.paths.DarnerDir},
		{i18n.T("游戏目录"), i18n.T("打开游戏目录"), a.paths.GameDir},
		{i18n.T("data 目录"), i18n.T("打开 data 目录"), a.paths.DataDir},
		{i18n.T("cache 目录"), i18n.T("打开 cache 目录"), a.paths.CacheDir},
		{i18n.T("日志目录"), i18n.T("打开日志目录"), core.LogDir(a.paths)},
		{i18n.T("模组目录"), i18n.T("打开模组目录"), modsDir},
	}
}

func (a *App) openFoldersCard() {
	a.foldableCard("tools-folders", i18n.T("打开文件夹"), i18n.T("在 Explorer 中定位 Darner 相关目录"), func() {
		mgo.Row().
			Style(s.Padding(12, 20, 16), s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.Direction(s.Horizontal)).
			Children(func() {
				for _, target := range a.folderTargets() {
					t := target
					tile := mgo.Column().
						Style(
							s.Width(264),
							s.MinHeight(62),
							s.Padding(8, 11),
							s.Background(colSurface),
							s.BorderWidth(1),
							s.BorderColor(colBorder),
							s.Radius(8),
							s.Gap(6),
						).
						Children(func() {
							mgo.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								mgo.Text(t.Title).Style(
									s.FontSize(12.5),
									s.FontWeight(s.Medium),
									s.TextColor(colText),
									s.Grow(1),
								)
								btn := smallButtonNamed(t.Action, i18n.T("打开"), func() { a.openFolderPath(t.Path, t.Title) })
								if t.Path == "" {
									btn = btn.Disabled(true)
								}
								_ = btn
							})
							pathText := t.Path
							if pathText == "" {
								pathText = i18n.T("未定位")
							}
							mgo.Text(pathText).Style(
								s.FontSize(11),
								s.TextColor(colTextFaint),
								s.SingleLine(true),
							)
						})
					_ = tile
				}
			})
	})
}

func (a *App) openFolderPath(path, label string) {
	if strings.TrimSpace(path) == "" {
		a.setMessage(i18n.T("未定位") + label + "。")
		a.bump()
		return
	}
	done := func(err error) {
		if err != nil {
			a.setMessage(i18n.T("无法打开") + label + "：" + err.Error())
		} else {
			a.setMessage(i18n.T("已打开") + label + "：" + path)
		}
		a.bump()
	}
	if a.win == nil {
		done(a.opts.OpenFolder(path))
		return
	}
	go func() {
		err := a.opts.OpenFolder(path)
		a.win.Update(func() { done(err) })
	}()
}

func (a *App) latestLogCard() {
	path := a.latestLogPath
	desc := i18n.T("在页内显示最新 Darner 游玩日志的尾部（最多 200 行），不调用外部编辑器。")
	if a.latestLogShown && path != "" {
		desc = path
	}
	a.foldableCard("tools-log", i18n.T("最新日志"), "play.log / darner-play-*.log", func() {
		mgo.Column().Style(s.Padding(10, 20, 16), s.Gap(8)).Children(func() {
			mgo.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				mgo.Text(desc).Style(
					s.FontSize(12),
					s.TextColor(colTextFaint),
					s.LineHeight(1.45),
					s.Grow(1),
					s.SingleLine(true),
				)
				btn := smallButtonNamed(i18n.T("查看最新日志"), i18n.T("查看最新日志"), a.onShowLatestLog)
				_ = btn
			})
			if a.latestLogShown && a.latestLogErr != "" {
				mgo.Text(a.latestLogErr).Style(s.FontSize(12), s.TextColor(colAmber), s.LineHeight(1.5))
			}
			if a.latestLogShown && a.latestLogText != "" {
				mgo.ScrollView().
					Style(
						s.Width(s.Fill),
						s.Height(200),
						s.Background(colInk),
						s.BorderWidth(1),
						s.BorderColor(colBorderStrong),
						s.Radius(8),
					).
					Children(func() {
						mgo.Column().Style(s.Padding(10, 12), s.Width(s.Fill)).Children(func() {
							mgo.Text(a.latestLogText).Style(
								s.Font("Consolas, Cascadia Mono, Noto Sans Mono, monospace"),
								s.FontSize(11.5),
								s.TextColor(colTextDim),
								s.LineHeight(1.45),
								s.Wrap(true),
							)
						})
					})
			}
		})
	})
}

func (a *App) onShowLatestLog() {
	path, ok := core.LatestLog(a.paths)
	a.latestLogShown = true
	a.latestLogPath = ""
	a.latestLogText = ""
	a.latestLogErr = ""
	if !ok || path == "" {
		a.latestLogErr = i18n.T("尚未找到 Darner 游玩日志；首次启动游戏后生成。")
		a.setMessage(i18n.T("未找到最新日志。"))
		a.bump()
		return
	}
	tail, err := readLogTail(path, maxLatestLogBytes, maxLatestLogLines)
	if err != nil {
		a.latestLogErr = i18n.T("读取日志失败：") + err.Error()
		a.setMessage(i18n.T("读取日志失败：") + err.Error())
		a.bump()
		return
	}
	a.latestLogPath = path
	a.latestLogText = tail
	if strings.TrimSpace(tail) == "" {
		a.latestLogErr = i18n.T("最新日志为空。")
	}
	a.setMessage(i18n.T("已读取最新日志尾部：") + path)
	a.bump()
}

// readLogTail reads at most maxBytes from the end of path, dropping a
// truncated leading line, and returns at most maxLines trailing lines.
func readLogTail(path string, maxBytes int64, maxLines int) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	truncated := false
	if maxBytes > 0 && st.Size() > maxBytes {
		if _, err := f.Seek(st.Size()-maxBytes, io.SeekStart); err != nil {
			return "", err
		}
		truncated = true
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return "", err
	}
	text := strings.ToValidUTF8(string(data), "\uFFFD")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	if truncated && len(lines) > 1 {
		lines = lines[1:]
	}
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.Join(lines, "\n"), nil
}

func (a *App) defaultSaveDstDir() string {
	// Saves live beside settings.ini in <data>/<TitleID>/saves. paths.TitleDir
	// is the game directory (kept for MicrosoftGame.config), not the data dir.
	if a.paths.SettingsFile != "" {
		return filepath.Join(filepath.Dir(a.paths.SettingsFile), "saves")
	}
	if a.paths.DataDir != "" {
		if a.paths.Title.ID != "" {
			return filepath.Join(a.paths.DataDir, a.paths.Title.ID, "saves")
		}
		return filepath.Join(a.paths.DataDir, "saves")
	}
	return ""
}

func (a *App) saveDstTarget() string {
	if strings.TrimSpace(a.saveDstDir) != "" {
		return a.saveDstDir
	}
	return a.defaultSaveDstDir()
}

func (a *App) saveMigrationCard() {
	src := strings.TrimSpace(a.saveSrcDir)
	dst := a.saveDstTarget()
	srcDesc := src
	if srcDesc == "" {
		srcDesc = i18n.T("未选择（请选择其他安装的 saves 文件夹，例如 vodka / LMB / 旧版 Darner 的存档目录）")
	}
	dstDesc := dst
	if dstDesc == "" {
		dstDesc = i18n.T("未定位当前 Darner 的 saves 目录")
	}
	a.foldableCard("tools-save-migration", i18n.T("存档迁移"), i18n.T("在 vodka / LMB / Darner 等安装之间复制 saves 文件夹"), func() {
		mgo.Column().Style(s.Padding(6, 20, 16), s.Gap(2)).Children(func() {
			mgo.Text(i18n.T("迁移前会先备份：若目标文件夹已存在且非空，会先整体改名为 <目标>.bak-<时间戳>，再复制源文件夹内容；源文件夹不会被修改。")).
				Style(s.FontSize(12), s.TextColor(colAmber), s.LineHeight(1.5), s.Padding(6, 0, 8, 0))
			mgo.Text(i18n.T("仅迁移存档文件夹（saves），不复制 settings.ini、temp 或 storage；如需迁移账号/成就等数据，请手动复制 storage 或使用 Darner 的 F1 导入。迁移前请退出游戏。")).
				Style(s.FontSize(12), s.TextColor(colTextFaint), s.LineHeight(1.5), s.Padding(0, 0, 8, 0))
			row(i18n.T("源存档文件夹"), srcDesc, "", false, func() {
				btn := smallButtonNamed(i18n.T("选择源存档文件夹"), i18n.T("选择源文件夹…"), func() { a.chooseSaveSrc() })
				if a.running || a.saving {
					btn = btn.Disabled(true)
				}
				_ = btn
			})
			row(i18n.T("目标存档文件夹"), dstDesc, "", false, func() {
				mgo.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					choose := smallButtonNamed(i18n.T("选择目标存档文件夹"), i18n.T("选择目标文件夹…"), func() { a.chooseSaveDst() })
					if a.running || a.saving {
						choose = choose.Disabled(true)
					}
					_ = choose
					reset := smallButtonNamed(i18n.T("使用当前 Darner 存档目录"), i18n.T("使用当前存档目录"), func() {
						if a.running || a.saving {
							return
						}
						a.saveDstDir = ""
						a.setMessage(i18n.T("目标存档文件夹已重置为当前 Darner 存档目录：") + a.defaultSaveDstDir())
						a.bump()
					})
					if a.running || a.saving || strings.TrimSpace(a.saveDstDir) == "" {
						reset = reset.Disabled(true)
					}
					_ = reset
				})
			})
			mgo.Row().Style(s.Width(s.Fill), s.Padding(12, 0, 0, 0), s.Gap(10), s.Align(s.Center)).Children(func() {
				btn := smallButton(i18n.T("开始迁移存档"), a.startSaveMigration)
				if a.running || a.saving || src == "" || dst == "" {
					btn = btn.Disabled(true)
				}
				_ = btn
				if a.saving {
					mgo.Text(i18n.T("正在迁移存档…")).Style(s.FontSize(12), s.TextColor(colTextMuted))
				}
			})
			if a.saveResult != "" {
				color := colTextDim
				if a.saveResultErr {
					color = colRed
				}
				mgo.Text(a.saveResult).
					Style(s.FontSize(12), s.TextColor(color), s.LineHeight(1.55), s.Padding(8, 0, 0, 0))
			}
		})
	})
}

func (a *App) chooseSaveSrc() {
	if a.running || a.saving {
		return
	}
	a.afterDialog(a.pickDir(i18n.T("选择源存档文件夹（saves）")), func(path string) {
		if a.running || a.saving {
			return
		}
		a.saveSrcDir = path
		a.setMessage(i18n.T("已选择源存档文件夹：") + path)
		a.bump()
	})
}

func (a *App) chooseSaveDst() {
	if a.running || a.saving {
		return
	}
	a.afterDialog(a.pickDir(i18n.T("选择目标存档文件夹（saves）")), func(path string) {
		if a.running || a.saving {
			return
		}
		a.saveDstDir = path
		a.setMessage(i18n.T("已选择目标存档文件夹：") + path)
		a.bump()
	})
}

func (a *App) startSaveMigration() {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定存档迁移。"))
		a.bump()
		return
	}
	if a.saving {
		a.setMessage(i18n.T("存档迁移正在进行中，请稍候。"))
		a.bump()
		return
	}
	src := strings.TrimSpace(a.saveSrcDir)
	dst := strings.TrimSpace(a.saveDstTarget())
	if src == "" {
		a.setMessage(i18n.T("请先选择源存档文件夹。"))
		a.bump()
		return
	}
	if dst == "" {
		a.setMessage(i18n.T("请先选择目标存档文件夹。"))
		a.bump()
		return
	}
	// Overlapping source/destination is destructive: dst inside src makes
	// the copy walk into itself, src inside dst gets renamed away with the
	// destination backup before anything is copied.
	if a.moveBusy || a.moveScanning || a.toolRunning != "" || a.saveBusy != "" {
		a.setMessage(i18n.T("已有其他任务进行中，请等待完成后再迁移存档。"))
		a.bump()
		return
	}
	if movePathUnder(dst, src) || movePathUnder(src, dst) {
		a.setMessage(i18n.T("源与目标存档文件夹不能相同或相互包含，请重新选择。"))
		a.bump()
		return
	}
	a.saving = true
	a.saveResult = ""
	a.saveResultErr = false
	a.setMessage(i18n.T("正在迁移存档…"))
	a.bump()

	post := func(fn func()) {
		if a.win != nil {
			a.win.Update(fn)
			return
		}
		fn()
	}
	run := func() {
		res, err := a.opts.MigrateSaves(src, dst)
		post(func() {
			a.saving = false
			if err != nil {
				a.saveResultErr = true
				a.saveResult = i18n.T("迁移失败：") + err.Error()
				a.setMessage(i18n.T("存档迁移失败：") + err.Error())
				a.bump()
				return
			}
			if res.BackupDir != "" {
				a.saveResult = fmt.Sprintf(i18n.T("已迁移 %d 个文件（%s）；目标原有内容已备份至：%s"),
					res.FilesCopied, formatModSize(res.BytesCopied), res.BackupDir)
			} else {
				a.saveResult = fmt.Sprintf(i18n.T("已迁移 %d 个文件（%s）；目标目录此前为空，无需备份。"),
					res.FilesCopied, formatModSize(res.BytesCopied))
			}
			a.setMessage(i18n.T("存档迁移完成：已复制 ") + fmt.Sprintf("%d", res.FilesCopied) + i18n.T(" 个文件。"))
			a.bump()
		})
	}
	if a.win != nil {
		go run()
	} else {
		run()
	}
}
