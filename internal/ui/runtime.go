package ui

import (
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"os"
	"path/filepath"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

const runtimeReuseTip = "复用是把已有运行时文件复制一份到 Darner 本体目录，各启动器单独管理，互不影响。"

var iconHelp = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M9.4 9.2a2.7 2.7 0 0 1 5.2.9c0 1.8-2.6 2.2-2.6 3.7"/><path d="M12 17.2h.01"/></svg>`))

func (a *App) runtimePage() {
	if !a.runtimesLoaded {
		a.refreshRuntimes()
	}
	a.frameContentPadding(func() {
		a.runtimePageHeader()
		if a.running {
			mgo.Text(i18n.T("游戏运行中：运行时下载与替换已锁定（含复用；退出游戏后自动解锁）。")).
				Style(s.FontSize(12.5), s.TextColor(colAmber), s.Padding(4, 0, 0, 0))
		}
		if a.paths.DarnerExe == "" {
			mgo.Text(i18n.T("未定位 darner.exe：运行时路径可能不完整，下载与复用不可用。")).
				Style(s.FontSize(12.5), s.TextColor(colAmber), s.Padding(4, 0, 0, 0))
		}
		a.runtimeListCard(a.runtimes)
		mgo.Row().Style(s.Padding(10, 2, 0, 2)).Children(func() {
			mgo.Text(a.messageSig).Style(
				s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1), s.SingleLine(true),
			)
		})
	})
}

// runtimePageHeader draws the page title and the reuse explanation as plain
// text (lee asked for no help icon / hover tooltip).
func (a *App) runtimePageHeader() {
	mgo.Column().Style(s.Padding(4, 0, 0, 0), s.Gap(4)).Children(func() {
		mgo.Text(i18n.T("运行时")).Style(
			s.FontSize(21),
			s.FontWeight(s.Semibold),
			s.TextColor(colText),
			s.LetterSpacing(0.2),
		)
		mgo.Text(i18n.T("检测游戏所需的图形运行时组件；启动器只负责检测、下载、复用与归置，不内嵌任何组件文件。")).
			Style(s.FontSize(13), s.TextColor(colTextFaint))
		mgo.Text(i18n.T(runtimeReuseTip)).
			Style(s.FontSize(12.5), s.TextColor(colTextMuted))
		a.downloadSourceRow()
	})
}

// downloadSourceRow is the runtime download source picker: official direct
// (default) or domestic mirror acceleration, persisted in config.json.
func (a *App) downloadSourceRow() {
	idx := 0
	if core.NormalizeDownloadSource(a.cfg.DownloadSource) == core.DownloadSourceMirror {
		idx = 1
	}
	sig := mgo.NewSignal(idx)
	mgo.Row().Style(s.Align(s.Center), s.Gap(10), s.Padding(4, 0, 0, 0)).Children(func() {
		mgo.Text(i18n.T("下载源")).Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.NoShrink(true))
		seg := segmentedControl(sig, i18n.T("官方直连"), i18n.T("国内镜像加速"))
		if a.downloadingID != "" {
			seg.Element = seg.Element.Disabled(true)
		}
		seg.OnChange(func() {
			if sig.Peek() == 1 {
				a.cfg.DownloadSource = core.DownloadSourceMirror
			} else {
				a.cfg.DownloadSource = core.DownloadSourceOfficial
			}
			a.saveConfig()
			a.bump()
		})
		mgo.Text(i18n.T("镜像为第三方加速服务，文件经 SHA256 校验，失败自动回退官方源。")).
			Style(s.FontSize(12), s.TextColor(colTextMuted))
	})
}

func (a *App) refreshRuntimes() {
	if a.opts.ListRuntimes == nil {
		a.runtimes = nil
		a.runtimesLoaded = true
		return
	}
	a.runtimes = a.opts.ListRuntimes(a.paths)
	a.runtimesLoaded = true
}

func (a *App) runtimeListCard(items []core.RuntimeItem) {
	installed := 0
	for _, item := range items {
		if item.Installed {
			installed++
		}
	}
	card(i18n.T("运行时清单"), fmt.Sprintf(i18n.T("已安装 %d / %d"), installed, len(items)), func() {
		if len(items) == 0 {
			mgo.Column().Style(s.Padding(16, 20, 20)).Children(func() {
				mgo.Text(i18n.T("未检测到运行时项。请确认已定位 darner.exe 与游戏目录。")).
					Style(s.FontSize(12.5), s.TextColor(colTextFaint), s.LineHeight(1.55))
			})
			return
		}
		mgo.Column().Style(s.Padding(4, 20, 8)).Children(func() {
			for i, item := range items {
				a.runtimeRow(item, i == len(items)-1)
			}
		})
	})
}

func runtimeDetailLine(item core.RuntimeItem) string {
	var parts []string
	if v := strings.TrimSpace(item.Version); v != "" {
		parts = append(parts, i18n.T("版本：")+v)
	}
	if p := strings.TrimSpace(item.Path); p != "" {
		parts = append(parts, i18n.T("路径：")+p)
	}
	if item.SizeMB > 0 {
		parts = append(parts, fmt.Sprintf("%d MB", item.SizeMB))
	}
	return strings.Join(parts, " · ")
}

func (a *App) runtimeRow(item core.RuntimeItem, last bool) {
	statusColor := colAmber
	statusText := i18n.T("未安装")
	if item.Installed {
		statusColor = colGreen
		statusText = i18n.T("已安装")
	}
	if item.ID == core.RuntimeMFG {
		statusText = i18n.T("未找到")
		if item.Installed {
			statusText = i18n.T("已找到")
		}
	}
	rowStyle := s.Of(
		s.Width(s.Fill),
		s.Padding(9, 0),
		s.MinHeight(68),
		s.Gap(14),
		s.Align(s.Center),
		s.Direction(s.Horizontal),
	)
	if !last {
		rowStyle = s.Of(rowStyle, s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Hex("#282828")))
	}
	mgo.Row().Style(rowStyle).Children(func() {
		mgo.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			mgo.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				mgo.Box().Style(
					s.Width(7), s.Height(7), s.Radius(4),
					s.Background(statusColor), s.NoShrink(true),
				)
				mgo.Text(item.Name).Style(
					s.FontSize(13.5),
					s.FontWeight(s.Medium),
					s.TextColor(colText),
				)
				mgo.Text(statusText).Style(
					s.FontSize(11.5),
					s.FontWeight(s.Medium),
					s.TextColor(statusColor),
					s.NoShrink(true),
				)
			})
			if desc := strings.TrimSpace(item.Desc); desc != "" {
				mgo.Text(desc).Style(
					s.FontSize(12),
					s.TextColor(colTextFaint),
					s.LineHeight(1.45),
					s.SingleLine(true),
				)
			}
			if details := runtimeDetailLine(item); details != "" {
				mgo.Text(details).Style(
					s.FontSize(11.5),
					s.TextColor(colTextFaint),
					s.SingleLine(true),
				)
			}
			if note := strings.TrimSpace(item.Note); note != "" {
				color := colTextFaint
				if !item.Downloadable && !item.Installed {
					color = colAmber
				}
				mgo.Text(note).Style(
					s.FontSize(11.5),
					s.TextColor(color),
					s.LineHeight(1.45),
				)
			}
			if a.downloadingID == item.ID {
				a.runtimeProgressRow(item)
			}
			if a.runtimeErrID == item.ID && a.runtimeErr != "" {
				mgo.Text(i18n.T("下载失败：")+a.runtimeErr).Style(
					s.FontSize(11.5),
					s.TextColor(colRed),
					s.LineHeight(1.45),
				)
			}
			if a.reuseErrID == item.ID && a.reuseErr != "" {
				mgo.Text(i18n.T("复用失败：")+a.reuseErr).Style(
					s.FontSize(11.5),
					s.TextColor(colRed),
					s.LineHeight(1.45),
				)
			}
		})
		mgo.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(func() {
			if runtimeReusable(item) {
				reusing := a.reusingID == item.ID
				label := i18n.T("复用")
				if reusing {
					label = i18n.T("复用中…")
				}
				btn := smallButtonNamed(i18n.T("复用 ")+item.Name, label, func() { a.startRuntimeReuse(item) })
				if reusing || a.running || a.paths.DarnerExe == "" ||
					a.downloadingID != "" || (a.reusingID != "" && !reusing) {
					btn = btn.Disabled(true)
				}
				_ = btn
			}
			if !item.Installed && item.Downloadable {
				downloading := a.downloadingID == item.ID
				label := i18n.T("下载")
				if downloading {
					label = i18n.T("下载中…")
				}
				btn := smallButtonPrimaryNamed(i18n.T("下载 ")+item.Name, label, func() { a.startRuntimeDownload(item) })
				if downloading || a.running || a.paths.DarnerExe == "" ||
					a.reusingID != "" || (a.downloadingID != "" && !downloading) {
					btn = btn.Disabled(true)
				}
				_ = btn
			}
			if !item.Downloadable {
				btn := smallButtonNamed(i18n.T("打开 ")+item.Name+i18n.T(" 目标目录"), i18n.T("打开目标目录"), func() { a.openRuntimeTargetDir(item) })
				if a.paths.DarnerExe == "" && strings.TrimSpace(item.Path) == "" {
					btn = btn.Disabled(true)
				}
				_ = btn
			}
		})
	})
}

func (a *App) runtimeProgressRow(item core.RuntimeItem) mgo.Element {
	return mgo.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(2, 0, 2, 0)).
		Children(func() {
			bar := mgo.Box().
				Label(item.Name+i18n.T(" 下载进度")).
				Style(s.Grow(1), s.Height(6), s.MinWidth(0), s.NoShrink(false))
			bar.Draw(func(p *mgo.Painter, r mgo.Rect) {
				p.Fill(r, colBorderStrong, r.H/2)
				pct := float64(a.runtimePct.Peek()) / 1000
				if pct > 0 {
					p.Fill(mgo.Rect{X: r.X, Y: r.Y, W: r.W * float32(pct), H: r.H}, colText, r.H/2)
				}
			})
			mgo.Effect(func() {
				a.runtimePct.Get()
				bar.Repaint()
			})
			mgo.Text(func() string {
				return fmt.Sprintf("%d%%", a.runtimePct.Get()/10)
			}).Style(
				s.Width(40),
				s.FontSize(11.5),
				s.TextColor(colTextMuted),
				s.TextAlign(s.End),
				s.NoShrink(true),
			)
		})
}

func runtimeProgressPermille(done, total int64) int {
	if total <= 0 || done <= 0 {
		return 0
	}
	if done >= total {
		return 1000
	}
	return int(done * 1000 / total)
}

func (a *App) startRuntimeDownload(item core.RuntimeItem) {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定运行时下载与替换（含复用）。"))
		a.bump()
		return
	}
	if a.downloadingID != "" || a.reusingID != "" {
		a.setMessage(i18n.T("已有运行时任务进行中，请稍候。"))
		a.bump()
		return
	}
	if a.moveBusy || a.moveScanning || a.toolRunning != "" {
		a.setMessage(i18n.T("已有其他任务进行中，请等待完成后再下载运行时。"))
		a.bump()
		return
	}
	if item.Installed || !item.Downloadable {
		return
	}
	if a.paths.DarnerExe == "" {
		a.setMessage(i18n.T("未定位 darner.exe，无法安装运行时。"))
		a.bump()
		return
	}
	id, name := item.ID, item.Name
	a.downloadingID = id
	a.runtimeErr = ""
	a.runtimeErrID = ""
	a.reuseErr = ""
	a.reuseErrID = ""
	a.runtimePct.Set(0)
	a.setMessage(i18n.T("正在下载运行时「") + name + "」…")
	a.bump()

	post := func(fn func()) {
		if a.win != nil {
			a.win.Update(fn)
			return
		}
		fn()
	}
	run := func() {
		err := a.opts.DownloadRuntime(a.paths, id, core.NormalizeDownloadSource(a.cfg.DownloadSource), func(done, total int64) {
			permille := runtimeProgressPermille(done, total)
			post(func() {
				if a.downloadingID != id {
					return
				}
				a.runtimePct.Set(permille)
			})
		})
		post(func() {
			if a.downloadingID != id {
				return
			}
			a.downloadingID = ""
			a.runtimePct.Set(0)
			if err != nil {
				a.runtimeErr = err.Error()
				a.runtimeErrID = id
				a.setMessage(i18n.T("下载运行时「") + name + i18n.T("」失败：") + err.Error())
				a.bump()
				return
			}
			a.refreshRuntimes()
			a.setMessage(i18n.T("已安装运行时「") + name + "」。")
			a.bump()
		})
	}
	if a.win != nil {
		go run()
	} else {
		run()
	}
}

// runtimeReusable reports whether core.ReuseRuntime can import this item.
// DLSS 5 is supported; Agility SDK is detection-only and cannot be reused.
func runtimeReusable(item core.RuntimeItem) bool {
	switch item.ID {
	case core.RuntimeNvidia, core.RuntimeAMD, core.RuntimeDLSS5, core.RuntimeXeSS, core.RuntimeMFG:
		return true
	default:
		return false
	}
}

func (a *App) startRuntimeReuse(item core.RuntimeItem) {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定运行时下载与替换（含复用）。"))
		a.bump()
		return
	}
	if a.downloadingID != "" || a.reusingID != "" {
		a.setMessage(i18n.T("已有运行时任务进行中，请稍候。"))
		a.bump()
		return
	}
	if !runtimeReusable(item) {
		return
	}
	if a.paths.DarnerExe == "" {
		a.setMessage(i18n.T("未定位 darner.exe，无法复用运行时。"))
		a.bump()
		return
	}
	title := fmt.Sprintf(i18n.T("选择已有「%s」运行时所在的文件夹"), item.Name)
	a.afterDialog(a.pickDir(title), func(srcDir string) {
		a.runRuntimeReuse(item, srcDir)
	})
}

// runRuntimeReuse copies srcDir into Darner's exe directory in the background.
// When a real window exists the work runs on a goroutine and all UI state is
// written back through win.Update; the headless test path runs synchronously.
func (a *App) runRuntimeReuse(item core.RuntimeItem, srcDir string) {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定运行时下载与替换（含复用）。"))
		a.bump()
		return
	}
	if a.downloadingID != "" || a.reusingID != "" {
		a.setMessage(i18n.T("已有运行时任务进行中，请稍候。"))
		a.bump()
		return
	}
	if a.moveBusy || a.moveScanning || a.toolRunning != "" {
		a.setMessage(i18n.T("已有其他任务进行中，请等待完成后再复用运行时。"))
		a.bump()
		return
	}
	if strings.TrimSpace(srcDir) == "" {
		return
	}
	id, name := item.ID, item.Name
	a.reusingID = id
	a.reuseErr = ""
	a.reuseErrID = ""
	a.runtimeErr = ""
	a.runtimeErrID = ""
	a.setMessage(i18n.T("正在复用运行时「") + name + "」…")
	a.bump()

	post := func(fn func()) {
		if a.win != nil {
			a.win.Update(fn)
			return
		}
		fn()
	}
	run := func() {
		err := a.opts.ReuseRuntime(a.paths, id, srcDir)
		post(func() {
			if a.reusingID != id {
				return
			}
			a.reusingID = ""
			if err != nil {
				a.reuseErr = err.Error()
				a.reuseErrID = id
				a.setMessage(i18n.T("复用运行时「") + name + i18n.T("」失败：") + err.Error())
				a.bump()
				return
			}
			a.reuseErr = ""
			a.reuseErrID = ""
			a.refreshRuntimes()
			a.setMessage(i18n.T("已复用运行时「") + name + "」。")
			a.bump()
		})
	}
	if a.win != nil {
		go run()
	} else {
		run()
	}
}

func runtimeTargetDir(item core.RuntimeItem, paths core.Paths) string {
	p := strings.TrimSpace(item.Path)
	if p != "" {
		if st, err := os.Stat(p); err == nil {
			if st.IsDir() {
				return p
			}
			return filepath.Dir(p)
		}
		if filepath.Ext(p) != "" {
			return filepath.Dir(p)
		}
		return p
	}
	if paths.DarnerExe != "" {
		return filepath.Dir(paths.DarnerExe)
	}
	return ""
}

func (a *App) openRuntimeTargetDir(item core.RuntimeItem) {
	dir := runtimeTargetDir(item, a.paths)
	if dir == "" {
		a.setMessage(i18n.T("无法确定「") + item.Name + i18n.T("」的目标目录。"))
		a.bump()
		return
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		_ = os.MkdirAll(dir, 0o755)
	}
	done := func(err error) {
		if err != nil {
			a.setMessage(i18n.T("无法打开「") + item.Name + i18n.T("」目标目录：") + err.Error())
		} else {
			a.setMessage(i18n.T("已打开「") + item.Name + i18n.T("」目标目录：") + dir)
		}
		a.bump()
	}
	if a.win == nil {
		done(a.opts.OpenPath(dir))
		return
	}
	go func() {
		err := a.opts.OpenPath(dir)
		a.win.Update(func() { done(err) })
	}()
}
