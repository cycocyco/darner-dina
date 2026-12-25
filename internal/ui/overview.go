package ui

import (
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

func statusColor(st core.CheckStatus) s.Color {
	switch st {
	case core.CheckOK:
		return colGreen
	case core.CheckWarn:
		return colAmber
	default:
		return colRed
	}
}

func (a *App) overviewPage() {
	a.frameContentPadding(func() {
		lede := "选择运行模式，确认环境，然后开始游戏。"
		if a.guide {
			lede = "首次使用：先定位 darner.exe 与游戏目录，再确认路径。"
		}
		mgo.Row().
			Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Direction(s.Horizontal)).
			Children(func() {
				mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					a.pageHeader("概览", lede)
				})
				if !a.guide {
					entry := smallButtonNamed("打开方案库", "配置分享", func() {
						a.profilesOpen = true
						a.bump()
					})
					_ = entry
				}
			})
		if a.guide || a.ws == nil {
			a.guideCard()
			return
		}
		a.heroCard()
		a.envCheckCard()
		a.presetsCard()
		a.overviewStatusCard()
		mgo.Row().Style(s.Padding(10, 2, 0, 2)).Children(func() {
			mgo.Text(a.messageSig).Style(
				s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1), s.SingleLine(true),
			)
		})
	})
}

// overviewStatusCard shows the actual mode of the previous launch (from
// Darner's log) and version-specific notes such as raw-ray-reconstruction
// guidance.
func (a *App) overviewStatusCard() {
	mode, reason, ok := a.opts.LastLaunchMode(a.paths)
	label, why := launchModeDisplay(mode, reason)
	notes := a.versionNoteList()
	hasNotes := len(notes) > 0
	card("启动状态与版本提示", "上次启动实际模式与版本说明", func() {
		cardRows(func() {
			if ok && label != "" {
				desc := "从 Darner 日志读取到的上次启动模式"
				if r := strings.TrimSpace(why); r != "" {
					desc = "原因：" + r
				}
				dot := colGreen
				if strings.Contains(label, "Classic") {
					dot = colAmber
				}
				row("上次启动", desc, "", !hasNotes, func() {
					statusPill(label, dot)
				})
			} else {
				row("上次启动", "尚无启动日志（首次启动游戏后显示实际 Native / 回退 Classic）", "", !hasNotes, func() {
					statusPill("尚无记录", colTextFaint)
				})
			}
			if hasNotes {
				row("版本提示", strings.Join(notes, "；"), "", true, func() {
					statusPill("提示", colAmber)
				})
			}
		})
	})
}

func (a *App) guideCard() {
	exeOK := core.ValidateDarnerExe(a.paths.DarnerExe) == nil
	gameOK := fileExists(a.paths.GameExe)
	exeDesc := a.paths.DarnerExe
	if !exeOK {
		exeDesc = "尚未定位 darner.exe，点击右侧按钮选择"
	}
	gameDesc := a.paths.GameExe
	if !gameOK {
		gameDesc = "未找到 game_scarlett_master.exe，请手动选择游戏目录"
	}
	dataDesc := a.paths.DataDir
	if dataDesc == "" {
		dataDesc = "未定位 data 目录"
	}
	cacheDesc := a.paths.CacheDir
	if cacheDesc == "" {
		cacheDesc = "未定位缓存目录"
	}
	settingsDesc := a.paths.SettingsFile
	if settingsDesc == "" {
		settingsDesc = "未定位（取决于 data 目录与 TitleID）"
	}
	mgo.Column().Style(s.Width(s.Fill), s.Margin(14, 0, 0, 0)).Children(func() {
		card("首次运行引导", "选择 darner.exe 后自动发现游戏目录与 data / cache / settings 路径", func() {
			mgo.Column().Style(s.Padding(6, 20, 14)).Children(func() {
				row("Darner 本体", exeDesc, "", false, func() {
					smallButton("选择 darner.exe…", a.chooseDarnerExe)
				})
				row("游戏目录", gameDesc, "", false, func() {
					smallButton("选择游戏目录…", a.chooseGameDir)
				})
				row("数据目录", dataDesc, "", false, func() {
					smallButton("选择 data 目录…", a.chooseDataDir)
				})
				row("缓存目录", cacheDesc, "", false, func() {
					smallButton("选择 cache 目录…", a.chooseCacheDir)
				})
				row("设置文件", settingsDesc, "", true, func() {
					if a.paths.Title.Fallback {
						statusPill("TitleID 回退 7952987A", colAmber)
					} else {
						statusPill("TitleID "+a.paths.Title.ID, colGreen)
					}
				})
				if a.paths.Title.Fallback {
					mgo.Text("未从 MicrosoftGame.config 读到 TitleId，按 Darner 规则回退为 7952987A。").
						Style(s.FontSize(12), s.TextColor(colAmber), s.Padding(8, 0, 0, 0))
				}
				for _, n := range a.paths.Notes {
					msg := n
					mgo.Text(msg).Style(s.FontSize(12), s.TextColor(colTextFaint), s.Padding(3, 0, 0, 0))
				}
				mgo.Row().Style(s.Width(s.Fill), s.Margin(14, 0, 0, 0), s.Align(s.Center), s.Gap(12)).Children(func() {
					if exeOK && gameOK {
						smallButton("进入主界面", a.enterMain)
						mgo.Text("路径已全部定位，可进入概览开始游戏。").
							Style(s.FontSize(12.5), s.TextColor(colTextFaint))
					} else {
						mgo.Text("请先选择有效的 darner.exe 与包含 game_scarlett_master.exe 的游戏目录。").
							Style(s.FontSize(12.5), s.TextColor(colTextFaint))
					}
				})
				mgo.Text(a.messageSig).Style(
					s.FontSize(12),
					s.TextColor(colTextMuted),
					s.Padding(10, 0, 0, 0),
					s.SingleLine(true),
				)
			})
		})
	})
}

func (a *App) heroCard() {
	engineEv, _ := a.ws.Effective("engine")
	consoleEv, _ := a.ws.Effective("console")
	engineIdx := 0
	if strings.EqualFold(engineEv.Raw, "classic") {
		engineIdx = 1
	}
	consoleIdx := 1
	if strings.EqualFold(consoleEv.Raw, "series-s") {
		consoleIdx = 0
	}
	engineSig := mgo.NewSignal(engineIdx)
	consoleSig := mgo.NewSignal(consoleIdx)
	locked := a.running || engineEv.Locked
	disabledConsole := a.running

	card("", "", func() {
		mgo.Row().
			Style(s.Height(132), s.Padding(14, 24), s.Gap(28), s.Align(s.Center), s.Direction(s.Horizontal)).
			Children(func() {
				mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					mgo.Text("GTA VI · Darner").Style(
						s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(colText),
					)
					mgo.Text("Native 为原生 Windows 程序，性能更好，需要 Resizable BAR 与支持光追的显卡；").
						Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.35))
					mgo.Text("Classic 为翻译层，兼容性优先。").
						Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.35))
					mgo.Row().
						Style(s.Margin(8, 0, 0, 0), s.Gap(12), s.Align(s.Center)).
						Children(func() {
							label := "模式"
							if engineEv.Locked {
								label += "（由 " + engineEv.LockedBy + " 固定）"
							}
							mgo.Text(label).Style(s.FontSize(12), s.TextColor(colTextFaint), s.NoShrink(true))
							seg := segmentedControl(engineSig, "Native", "Classic")
							if locked {
								seg.Element = seg.Element.Disabled(true)
							}
							seg.OnChange(func() {
								raw := "native"
								if engineSig.Peek() == 1 {
									raw = "classic"
								}
								a.commitSetting("engine", raw)
							})
							mgo.Text("主机规格").Style(s.FontSize(12), s.TextColor(colTextFaint), s.NoShrink(true))
							seg2 := segmentedControl(consoleSig, "Series S", "Series X")
							if disabledConsole {
								seg2.Element = seg2.Element.Disabled(true)
							}
							seg2.OnChange(func() {
								raw := "series-x"
								if consoleSig.Peek() == 0 {
									raw = "series-s"
								}
								a.commitSetting("console", raw)
							})
						})
				})
				mgo.Column().
					Style(s.Width(196), s.NoShrink(true), s.Gap(10)).
					Children(func() {
						start := primaryButton("开始游戏", a.onStartGame)
						if a.running || !fileExists(a.paths.GameExe) {
							start = start.Disabled(true)
						}
						pre := ghostButton("预编译着色器", a.onPreload)
						if a.running {
							pre = pre.Disabled(true)
						}
					})
			})
	})
}

func (a *App) envCheckCard() {
	checks := core.EnvCheck(a.paths, a.env)
	card("环境检查", "启动前自动检测", func() {
		cardRows(func() {
			for i, item := range checks.Items {
				it := item
				row(it.Title, it.Detail, "", i == len(checks.Items)-1, func() {
					label := it.StatusText
					if it.Key == "darner" {
						if v := a.displayVersion(); v != "" {
							label = v
						}
					}
					statusPill(label, statusColor(it.Status))
				})
			}
		})
	})
}

func (a *App) presetsCard() {
	card("推荐预设", "启动器建议（非 Darner 官方预设）· 按显存一键套用，依据群友实测基准", func() {
		mgo.Dynamic(func() {
			selected := a.presetSig.Get()
			mgo.Row().
				Style(s.Padding(14, 20, 18), s.Gap(10), s.Direction(s.Horizontal)).
				Children(func() {
					for i, p := range core.Presets {
						idx := i
						preset := p
						on := idx == selected
						bg := s.Hex("#222222")
						border := colBorderStrong
						titleCol := colText
						descCol := colTextFaint
						if on {
							bg = colText
							border = colText
							titleCol = colInk
							descCol = s.Hex("#525252")
						}
						mgo.Column().
							Label(preset.Name).
							Style(
								s.Grow(1),
								s.MinWidth(0),
								s.MinHeight(70),
								s.Padding(8, 14),
								s.Radius(10),
								s.Background(bg),
								s.BorderWidth(1),
								s.BorderColor(border),
								s.Gap(2),
								s.Cursor(s.CursorPointer),
							).
							OnClick(func() {
								if a.running {
									return
								}
								a.onApplyPreset(preset.ID)
							}).
							Children(func() {
								mgo.Text(preset.Name).Style(
									s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(titleCol),
								)
								mgo.Text(preset.Desc1).Style(
									s.FontSize(11.5), s.TextColor(descCol), s.LineHeight(1.5),
								)
								mgo.Text(preset.Desc2).Style(
									s.FontSize(11.5), s.TextColor(descCol), s.LineHeight(1.5),
								)
							})
					}
				})
		})
	})
}
