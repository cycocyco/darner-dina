package ui

import (
	"github.com/cycocyco/darner-dina/internal/i18n"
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

// adaptedDarnerVersion is the Darner release this launcher build is
// adapted to. Bump it when a new upstream major release is followed. The
// sidebar notice no longer shows the version, but the constant stays as
// the adaptation marker.
const adaptedDarnerVersion = "v2026.12.30.01"

const adaptedDarnerNotice = "Happy New Year" // 新年版侧边栏提示

func (a *App) overviewPage() {
	a.frameContentPadding(func() {
		lede := i18n.T("选择运行模式，确认环境，然后开始游戏。")
		if a.guide {
			lede = i18n.T("首次使用：先定位 darner.exe与游戏目录，再确认路径。")
		}
		mgo.Row().
			Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12), s.Direction(s.Horizontal)).
			Children(func() {
				mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Padding(4, 0, 0, 0), s.Gap(4)).Children(func() {
					mgo.Text(i18n.T("概览")).Style(s.FontSize(21), s.FontWeight(s.Semibold), s.TextColor(colText), s.LetterSpacing(0.2))
					mgo.Text(lede).Style(s.FontSize(13), s.TextColor(colTextFaint), s.MinWidth(0), s.LineHeight(1.4))
				})
				a.languageDropdown()
				if !a.guide {
					entry := smallButtonNamed(i18n.T("打开方案库"), i18n.T("配置分享"), func() {
						a.profilesOpen = true
						a.bump()
					})
					_ = entry
				}
			})
		a.firstUseNoticeCard()
		if a.guide || a.ws == nil {
			a.guideCard()
			return
		}
		a.heroCard()
		for _, g := range overviewExtraSettingGroups() {
			a.settingCard(g.Title, g.Hint, g.Items)
		}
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

// languageDropdown is the UI language picker, in the overview header
// left of the profile-sharing button so it is visible at first sight
// (also in guide mode). Switching is instant: every string is looked
// up at render time and bump() rebuilds the page and sidebar.
func (a *App) languageDropdown() {
	options := make([]string, len(i18n.Languages))
	names := make(map[string]string, len(i18n.Languages))
	for i, l := range i18n.Languages {
		options[i] = string(l.Tag)
		names[string(l.Tag)] = l.Name
	}
	sig := mgo.NewSignal(string(i18n.Current()))
	sel := selectControl(sig, options, func(tag string) string {
		return names[tag]
	}, i18n.T("界面语言"), false, func() {
		lang := i18n.Lang(sig.Peek())
		if lang == i18n.Current() {
			return
		}
		i18n.Set(lang)
		a.cfg.Language = string(lang)
		a.saveConfig()
		a.langRev.Set(a.langRev.Peek() + 1)
		a.bump()
	})
	sel.Style(s.Width(148), s.NoShrink(true))
}

// overviewStatusCard shows the actual mode of the previous launch (from
// Darner's log) and version-specific notes such as raw-ray-reconstruction
// guidance.
func (a *App) overviewStatusCard() {
	mode, reason, ok := a.opts.LastLaunchMode(a.paths)
	label, why := launchModeDisplay(mode, reason)
	notes := a.versionNoteList()
	hasNotes := len(notes) > 0
	card(i18n.T("启动状态与版本提示"), i18n.T("上次启动实际模式与版本说明"), func() {
		cardRows(func() {
			if ok && label != "" {
				desc := i18n.T("从 Darner 日志读取到的上次启动模式")
				if r := strings.TrimSpace(why); r != "" {
					desc = i18n.T("原因：") + r
				}
				dot := colGreen
				if strings.Contains(label, "Classic") {
					dot = colAmber
				}
				row(i18n.T("上次启动"), desc, "", !hasNotes, func() {
					statusPill(label, dot)
				})
			} else {
				row(i18n.T("上次启动"), i18n.T("尚无启动日志（首次启动游戏后显示实际启动模式）"), "", !hasNotes, func() {
					statusPill(i18n.T("尚无记录"), colTextFaint)
				})
			}
			if hasNotes {
				row(i18n.T("版本提示"), strings.Join(notes, "；"), "", true, func() {
					statusPill(i18n.T("提示"), colAmber)
				})
			}
		})
	})
}

const firstUseNotice = "首次使用 Darner 时，建议先用 Darner 本体跑完全部初始编译，再进行文件夹整理；" +
	"否则出现路径索引失败，或擅自移动生成的文件与文件夹产生的报错，与本启动器无关。"

const cacheNotice = "Darner 的编译缓存不要手动复制或剪切移动；指定新路径后，下次启动 Darner 会自行搬运，" +
	"期间启动较慢，请勿重复点击。"

// firstUseNoticeCard is the prominent first-use disclaimer at the top of
// the overview page: blue-tinted card, distinct from ordinary cards but
// not a warning color.
func (a *App) firstUseNoticeCard() {
	if a.cfg.FirstUseNoticeDismissed {
		return
	}
	mgo.Column().
		Label(i18n.T("首次使用提示")).
		Style(
			s.Width(s.Fill),
			s.Margin(14, 0, 0, 0),
			s.Background(colBlueSurface),
			s.BorderWidth(1),
			s.BorderColor(colBlueBorder),
			s.Radius(12),
			s.Padding(14, 20),
			s.Gap(6),
		).
		Children(func() {
			mgo.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				mgo.Text(i18n.T("首次使用提示")).Style(
					s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colBlue), s.Grow(1),
				)
				// Plain ×, no button frame; dismissal persists.
				mgo.Box().
					Label(i18n.T("关闭提示")).
					Style(
						s.Width(24), s.Height(24), s.NoShrink(true),
						s.Padding(2, 0, 0, 6),
						s.Cursor(s.CursorPointer),
					).
					OnClick(func() {
						a.cfg.FirstUseNoticeDismissed = true
						a.saveConfig()
						a.bump()
					}).
					Children(func() {
						mgo.Text("×").Style(s.FontSize(15), s.TextColor(colTextMuted))
					})
			})
			mgo.Text(i18n.T(firstUseNotice)).Style(
				s.FontSize(12.5), s.TextColor(colTextDim), s.LineHeight(1.55),
			)
			mgo.Text(i18n.T(cacheNotice)).Style(
				s.FontSize(12.5), s.TextColor(colTextDim), s.LineHeight(1.55),
			)
		})
}

func (a *App) guideCard() {
	items := a.pathStatusItems()
	exeOK := items[0].Located
	gameOK := items[1].Located
	mgo.Column().Style(s.Width(s.Fill), s.Margin(14, 0, 0, 0)).Children(func() {
		card(i18n.T("首次运行引导"), i18n.T("选择 darner.exe后自动发现游戏目录与 data / cache / settings 路径"), func() {
			mgo.Column().Style(s.Padding(6, 20, 14)).Children(func() {
				row(items[0].Title, items[0].Desc, "", false, func() {
					mgo.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						pathStatusPill(items[0].Located)
						smallButton(i18n.T("选择 darner.exe…"), a.chooseDarnerExe)
					})
				})
				row(items[1].Title, items[1].Desc, "", false, func() {
					mgo.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						pathStatusPill(items[1].Located)
						smallButton(i18n.T("选择游戏目录…"), a.chooseGameDir)
					})
				})
				row(items[2].Title, items[2].Desc, "", false, func() {
					mgo.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						pathStatusPill(items[2].Located)
						smallButton(i18n.T("选择 data 目录…"), a.chooseDataDir)
					})
				})
				row(items[3].Title, items[3].Desc, "", false, func() {
					mgo.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						pathStatusPill(items[3].Located)
						smallButton(i18n.T("选择 cache 目录…"), a.chooseCacheDir)
					})
				})
				row(items[4].Title, items[4].Desc, "", true, func() {
					mgo.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						pathStatusPill(items[4].Located)
						if a.paths.Title.Fallback {
							statusPill(i18n.T("TitleID 回退 7952987A"), colAmber)
						} else {
							statusPill("TitleID "+a.paths.Title.ID, colGreen)
						}
					})
				})
				if a.paths.Title.Fallback {
					mgo.Text(i18n.T("未从 MicrosoftGame.config 读到 TitleId，按 Darner 规则回退为 7952987A。")).
						Style(s.FontSize(12), s.TextColor(colAmber), s.Padding(8, 0, 0, 0))
				}
				for _, n := range a.paths.Notes {
					msg := n
					mgo.Text(msg).Style(s.FontSize(12), s.TextColor(colTextFaint), s.Padding(3, 0, 0, 0))
				}
				mgo.Row().Style(s.Width(s.Fill), s.Margin(14, 0, 0, 0), s.Align(s.Center), s.Gap(12)).Children(func() {
					if exeOK && gameOK {
						smallButton(i18n.T("进入主界面"), a.enterMain)
						mgo.Text(i18n.T("路径已全部定位，可进入概览开始游戏。")).
							Style(s.FontSize(12.5), s.TextColor(colTextFaint))
					} else {
						mgo.Text(i18n.T("请先选择有效的 darner.exe与包含 game_scarlett_master.exe 的游戏目录。")).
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

type pathStatusItem struct {
	Title   string
	Desc    string
	Located bool
}

// pathStatusItems is the single source of truth for the path rows shown in
// the onboarding guide and on the overview page.
func (a *App) pathStatusItems() []pathStatusItem {
	exeOK := validateDarnerExeUI(a.paths.DarnerExe) == nil
	gameOK := fileExists(a.paths.GameExe)
	exeDesc := a.paths.DarnerExe
	if strings.TrimSpace(exeDesc) == "" {
		exeDesc = i18n.T("尚未定位 darner.exe，点击右侧按钮选择")
	} else if !exeOK {
		if err := validateDarnerExeUI(a.paths.DarnerExe); err != nil {
			exeDesc += "（" + err.Error() + "）"
		} else {
			exeDesc += i18n.T("（无效）")
		}
	}
	gameDesc := a.paths.GameExe
	if !gameOK {
		if strings.TrimSpace(gameDesc) == "" {
			gameDesc = i18n.T("未定位游戏目录，请手动选择")
		} else {
			gameDesc += i18n.T("（未找到 game_scarlett_master.exe）")
		}
	}
	dataDesc := a.paths.DataDir
	if dataDesc == "" {
		dataDesc = i18n.T("未定位 data 目录")
	}
	cacheDesc := a.paths.CacheDir
	if cacheDesc == "" {
		cacheDesc = i18n.T("未定位缓存目录")
	}
	settingsDesc := a.paths.SettingsFile
	if settingsDesc == "" {
		settingsDesc = i18n.T("未定位（取决于 data 目录与 TitleID）")
	}
	return []pathStatusItem{
		{Title: i18n.T("Darner 本体"), Desc: exeDesc, Located: exeOK},
		{Title: i18n.T("游戏目录"), Desc: gameDesc, Located: gameOK},
		{Title: i18n.T("数据目录"), Desc: dataDesc, Located: a.paths.DataDir != ""},
		{Title: i18n.T("缓存目录"), Desc: cacheDesc, Located: a.paths.CacheDir != ""},
		{Title: i18n.T("设置文件"), Desc: settingsDesc, Located: a.paths.SettingsFile != ""},
	}
}

func pathStatusPill(located bool) mgo.Element {
	label, color := i18n.T("未定位"), colRed
	if located {
		label, color = i18n.T("已定位"), colGreen
	}
	return statusPill(label, color)
}

func (a *App) heroCard() {
	consoleEv, _ := a.ws.Effective("console")
	consoleLabel := i18n.T("主机")
	if st, ok := core.SchemaSetting("console"); ok && st.Label != "" {
		consoleLabel = st.LabelText()
	}
	consoleIdx := 1
	if strings.EqualFold(consoleEv.Raw, "series-s") {
		consoleIdx = 0
	}
	consoleSig := mgo.NewSignal(consoleIdx)
	disabledConsole := a.running

	card("", "", func() {
		mgo.Row().
			Style(s.Height(132), s.Padding(14, 24), s.Gap(28), s.Align(s.Center), s.Direction(s.Horizontal)).
			Children(func() {
				mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					mgo.Text("GTA VI · Darner").Style(
						s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(colText),
					)
					mgo.Text(i18n.T("Darner 会从游戏副本生成原生 Windows 程序；显卡需支持网格着色器，")).
						Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.35))
					mgo.Text(i18n.T("开启 Resizable BAR 速度更快。")).
						Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.35))
					mgo.Row().
						Style(s.Margin(8, 0, 0, 0), s.Gap(12), s.Align(s.Center)).
						Children(func() {
							mgo.Text(consoleLabel).Style(s.FontSize(12), s.TextColor(colTextFaint), s.NoShrink(true))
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
						start := primaryButton(i18n.T("开始游戏"), a.onStartGame)
						if a.running || !fileExists(a.paths.GameExe) {
							start = start.Disabled(true)
						}
						// Precompile button hidden: upstream removed the
						// `preload` subcommand; onPreload logic is kept for
						// restoration if it returns.
					})
			})
	})
}

// overviewExtraSettingGroups renders any PageOverview schema item beyond the
// engine/console controls shown in the hero card, so new menu_style start
// options (such as dlc_owned) are never silently hidden.
func overviewExtraSettingGroups() []settingsGroup {
	seen := map[string]bool{"engine": true, "console": true}
	return takeRemainingGroups([]string{core.PageOverview}, seen,
		[]string{"start", "general"}, i18n.T("其他"))
}

func (a *App) envCheckCard() {
	checks := core.EnvCheck(a.paths, a.env)
	pathItems := a.pathStatusItems()
	var envItems []core.CheckItem
	for _, it := range checks.Items {
		switch it.Key {
		case "darner", "game", "settings":
			continue // shown above as path status rows with green/red dots
		}
		envItems = append(envItems, it)
	}
	// Every row gets a 重新选择 button left of its status pill so a user
	// who moved folders/files by hand can re-point the launcher without
	// editing config.json. Locked while the game runs, like the guide
	// page path choosers.
	pathChoosers := []func(){
		a.chooseDarnerExe, a.chooseGameDir, a.chooseDataDir, a.chooseCacheDir, a.chooseSettingsFile,
	}
	envChoosers := map[string]func(){
		"dlss5nr": a.chooseDLSS5File,
		"d3d12":   a.chooseD3D12File,
		"dlssfsr": a.chooseSDKDirs,
	}
	reselect := func(title string, choose func()) {
		btn := smallButtonNamed(i18n.T("重新选择")+title, i18n.T("重新选择"), choose)
		if a.running {
			btn = btn.Disabled(true)
		}
		_ = btn
	}
	card(i18n.T("环境检查"), i18n.T("路径定位与启动前自动检测"), func() {
		mgo.Text(i18n.T("请选择外层的 darner.exe，不要选择 native 文件夹内的同名文件（那是生成的游戏程序）。")).
			Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(colAmber), s.LineHeight(1.5), s.Padding(8, 20, 4, 20))
		cardRows(func() {
			for i, item := range pathItems {
				it := item
				choose := pathChoosers[i]
				rowCompact(it.Title, it.Desc, "", false, func() {
					mgo.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						reselect(it.Title, choose)
						pathStatusPill(it.Located)
					})
				})
			}
			for i, item := range envItems {
				it := item
				choose := envChoosers[it.Key]
				rowCompact(it.Title, it.Detail, "", i == len(envItems)-1, func() {
					mgo.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
						if choose != nil {
							reselect(it.Title, choose)
						}
						statusPill(it.StatusText, statusColor(it.Status))
					})
				})
			}
		})
	})
}

func (a *App) presetsCard() {
	card(i18n.T("推荐预设"), i18n.T("启动器建议（非 Darner 官方预设）· 按显存档位一键套用"), func() {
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
							Label(i18n.T(preset.Name)).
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
								mgo.Text(i18n.T(preset.Name)).Style(
									s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(titleCol),
								)
								mgo.Text(i18n.T(preset.Desc1)).Style(
									s.FontSize(11.5), s.TextColor(descCol), s.LineHeight(1.5),
								)
								mgo.Text(i18n.T(preset.Desc2)).Style(
									s.FontSize(11.5), s.TextColor(descCol), s.LineHeight(1.5),
								)
							})
					}
				})
		})
	})
}
