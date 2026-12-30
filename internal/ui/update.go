package ui

import (
	"context"
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"strings"
	"time"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// updateCheckTimeout bounds the launch-time and manual update checks. The
// core layer also applies its own 8-second budget; the UI keeps one so a
// stalled network call can never outlive the check or block shutdown.
var updateCheckTimeout = 10 * time.Second

// updateInstallCheckTimeout bounds the signed-manifest fetch that starts a
// user-approved download. The archive download itself has no UI timeout.
const updateInstallCheckTimeout = 30 * time.Second

// updateState is the launcher's update state machine:
// idle -> checking -> available -> downloading -> ready -> restarting.
type updateState int

const (
	updateIdle updateState = iota
	updateLatest
	updateUnreachable
	updateChecking
	updateAvailable
	updateDownloading
	updateReady
	updateRestarting
)

func (s updateState) String() string {
	switch s {
	case updateIdle:
		return "idle"
	case updateLatest:
		return "latest"
	case updateUnreachable:
		return "unreachable"
	case updateChecking:
		return "checking"
	case updateAvailable:
		return "available"
	case updateDownloading:
		return "downloading"
	case updateReady:
		return "ready"
	case updateRestarting:
		return "restarting"
	default:
		return "unknown"
	}
}

func normalizeUpdateVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if strings.HasPrefix(v, "V") {
		v = "v" + v[1:]
	}
	if !strings.HasPrefix(v, "v") {
		v = "v" + v
	}
	return v
}

func updateProgressPermille(done, total int64) int {
	if total <= 0 || done <= 0 {
		return 0
	}
	if done >= total {
		return 1000
	}
	return int(done * 1000 / total)
}

// launcherCurrentVersion is the version shown on the About page and in the
// update card. Packaged mygo builds know their version; plain go builds and
// tests fall back to the constant kept in sync with mygo.json.
func launcherCurrentVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return launcherVersion
}

func (a *App) updatePost() func(func()) {
	return func(fn func()) {
		if a.win != nil {
			a.win.Update(fn)
			return
		}
		fn()
	}
}

func (a *App) notifyUpdate() {
	if a.updateRev == nil {
		return
	}
	a.updateRev.Set(a.updateRev.Peek() + 1)
}

// StartSilentUpdateCheck starts the launch-time update check. It is silent:
// no spinner, no sidebar entry and no error is shown while checking or when
// the network is unavailable, the check times out, or this build cannot
// update itself.
func (a *App) StartSilentUpdateCheck() {
	a.startUpdateCheck(false)
}

func (a *App) onManualUpdateCheck() {
	a.startUpdateCheck(true)
}

func (a *App) startUpdateCheck(manual bool) {
	if a.opts.UpdateEnabled != nil && !a.opts.UpdateEnabled() {
		return
	}
	if a.updateState == updateChecking || a.updateState == updateAvailable ||
		a.updateState == updateDownloading || a.updateState == updateReady ||
		a.updateState == updateRestarting {
		return
	}
	a.updateState = updateChecking
	a.updateErr = ""
	a.updatePct.Set(0)
	a.notifyUpdate()

	check := a.opts.CheckUpdateDetailed
	if check == nil && a.opts.CheckUpdate != nil {
		legacy := a.opts.CheckUpdate
		check = func(ctx context.Context) (core.UpdateInfo, core.UpdateCheckStatus) {
			info, ok := legacy(ctx)
			if ok {
				return info, core.UpdateAvailable
			}
			return info, core.UpdateUnreachable
		}
	}
	if check == nil {
		check = core.CheckUpdateDetailed
	}
	post := a.updatePost()
	run := func() {
		ctx, cancel := context.WithTimeout(context.Background(), updateCheckTimeout)
		defer cancel()
		info, status := check(ctx)
		post(func() {
			if a.updateState != updateChecking {
				return
			}
			version := ""
			if status == core.UpdateAvailable {
				version = normalizeUpdateVersion(info.Version)
			}
			if version == "" {
				// Manual checks report honestly: already latest, or
				// the server could not be reached. Silent startup
				// checks stay silent on failure.
				if manual && status == core.UpdateLatest {
					a.updateState = updateLatest
				} else if manual {
					a.updateState = updateUnreachable
				} else if status == core.UpdateLatest {
					a.updateState = updateLatest
				} else {
					a.updateState = updateIdle
				}
				a.updateVersion = ""
				a.updatePct.Set(0)
				a.notifyUpdate()
				return
			}
			a.updateVersion = version
			a.updateState = updateAvailable
			a.updatePct.Set(0)
			a.notifyUpdate()
		})
	}
	if a.win != nil {
		go run()
	} else {
		run()
	}
}

// startUpdateDownload begins the background download/install. Foreground
// pages stay fully usable; progress is shown in the sidebar entry and the
// About page.
func (a *App) startUpdateDownload() {
	if a.updateState != updateAvailable {
		return
	}
	a.updateRun++
	runID := a.updateRun
	a.updateState = updateDownloading
	a.updateErr = ""
	a.updatePct.Set(0)
	a.notifyUpdate()

	install := a.opts.InstallUpdate
	if install == nil {
		install = func(ctx context.Context, progress func(downloaded, total int64)) error {
			checkCtx, cancel := context.WithTimeout(ctx, updateInstallCheckTimeout)
			defer cancel()
			up, err := mygo.Updater.Check(checkCtx)
			if err != nil {
				return err
			}
			if up == nil {
				return errors.New(i18n.T("未找到可安装的更新"))
			}
			return up.Install(ctx, progress)
		}
	}
	post := a.updatePost()
	run := func() {
		err := install(context.Background(), func(done, total int64) {
			pct := updateProgressPermille(done, total)
			post(func() {
				if a.updateState != updateDownloading || a.updateRun != runID {
					return
				}
				a.updatePct.Set(pct)
			})
		})
		post(func() {
			if a.updateState != updateDownloading || a.updateRun != runID {
				return
			}
			if err != nil {
				a.updateState = updateAvailable
				a.updateErr = err.Error()
				a.updatePct.Set(0)
				a.notifyUpdate()
				return
			}
			a.updatePct.Set(1000)
			a.updateErr = ""
			a.updateState = updateReady
			a.notifyUpdate()
			a.maybeAutoRestartUpdate()
		})
	}
	if a.win != nil {
		go run()
	} else {
		run()
	}
}

// updateBusy reports whether a foreground task is using the launcher or
// game. Automatic restart waits for these to finish; a manual click on the
// ready entry can still restart immediately.
func (a *App) updateBusy() bool {
	return a.running || a.moveBusy || a.moveScanning ||
		a.downloadingID != "" || a.reusingID != "" ||
		a.saving || a.saveBusy != "" || a.toolRunning != ""
}

func (a *App) maybeAutoRestartUpdate() {
	if a.updateState != updateReady || a.updateBusy() {
		return
	}
	a.restartForUpdate()
}

func (a *App) restartForUpdate() {
	if a.updateState != updateReady {
		return
	}
	a.updateState = updateRestarting
	a.updateErr = ""
	a.notifyUpdate()
	relaunch := a.opts.Relaunch
	if relaunch == nil {
		relaunch = func() { mygo.App.Relaunch() }
	}
	relaunch()
}

func (a *App) updateSidebarContent() (title, sub string, dot s.Color, action func()) {
	switch a.updateState {
	case updateAvailable:
		title = i18n.T("检查到更新 ") + a.updateVersion
		sub = i18n.T("点击下载并更新")
		if a.updateErr != "" {
			sub = i18n.T("上次下载失败，点击重试")
		}
		dot = colAmber
		action = a.startUpdateDownload
	case updateDownloading:
		title = i18n.T("检查到更新 ") + a.updateVersion
		sub = i18n.T("正在下载更新，可继续操作")
		dot = colAmber
		action = func() { a.page.Set(pageAbout) }
	case updateReady:
		title = i18n.T("检查到更新 ") + a.updateVersion
		if a.updateBusy() {
			sub = i18n.T("更新已就绪，当前任务结束后自动重启；点击立即重启")
		} else {
			sub = i18n.T("更新已就绪，点击重启更新")
		}
		dot = colGreen
		action = a.restartForUpdate
	case updateRestarting:
		title = i18n.T("检查到更新 ") + a.updateVersion
		sub = i18n.T("正在重启更新…")
		dot = colTextMuted
		action = nil
	default:
		return "", "", colTextMuted, nil
	}
	return title, sub, dot, action
}

func (a *App) updateSidebarEntry() {
	title, sub, dot, action := a.updateSidebarContent()
	if title == "" {
		return
	}
	base := s.Of(
		s.Width(s.Fill),
		s.Margin(12, 0, 0, 0),
		s.Padding(10, 12),
		s.Background(colSurface),
		s.BorderWidth(1),
		s.BorderColor(colBorderButton),
		s.Radius(10),
		s.Gap(6),
		s.Direction(s.Vertical),
	)
	el := mgo.Column().Label(title).Style(base)
	if action != nil {
		el = el.Style(
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(colSurfaceHover), s.BorderColor(colBorderStrong)),
		).OnClick(action)
	}
	el.Children(func() {
		mgo.Row().Style(s.Align(s.Center), s.Gap(7)).Children(func() {
			mgo.Box().Style(
				s.Width(7), s.Height(7), s.Radius(4),
				s.Background(dot), s.NoShrink(true),
			)
			mgo.Text(title).Style(
				s.FontSize(12.5), s.FontWeight(s.Semibold),
				s.TextColor(colText), s.Wrap(true),
			)
		})
		if a.updateState == updateDownloading {
			a.updateProgressRow(i18n.T("更新下载进度"), 0)
		}
		mgo.Text(sub).Style(
			s.FontSize(11), s.TextColor(colTextMuted), s.LineHeight(1.45),
		)
		if a.updateState == updateAvailable && a.updateErr != "" {
			mgo.Text(i18n.T("下载失败：")+a.updateErr).Style(
				s.FontSize(10.5), s.TextColor(colRed), s.LineHeight(1.4), s.Wrap(true),
			)
		}
	})
}

func (a *App) updateProgressRow(label string, padTop float32) mgo.Element {
	return mgo.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(padTop, 0, 0, 0)).
		Children(func() {
			bar := mgo.Box().
				Label(label).
				Style(s.Grow(1), s.Height(6), s.MinWidth(0), s.NoShrink(false))
			bar.Draw(func(p *mgo.Painter, r mgo.Rect) {
				p.Fill(r, colBorderStrong, r.H/2)
				pct := float64(a.updatePct.Peek()) / 1000
				if pct > 1 {
					pct = 1
				}
				if pct > 0 {
					p.Fill(mgo.Rect{X: r.X, Y: r.Y, W: r.W * float32(pct), H: r.H}, colText, r.H/2)
				}
			})
			mgo.Effect(func() {
				a.updatePct.Get()
				bar.Repaint()
			})
			mgo.Text(func() string {
				return fmt.Sprintf("%d%%", a.updatePct.Get()/10)
			}).Style(
				s.Width(40),
				s.FontSize(11.5),
				s.TextColor(colTextMuted),
				s.TextAlign(s.End),
				s.NoShrink(true),
			)
		})
}

func (a *App) updateStatusDesc() string {
	switch a.updateState {
	case updateChecking:
		return i18n.T("正在检查更新…")
	case updateAvailable:
		if a.updateErr != "" {
			return i18n.T("发现新版本 ") + a.updateVersion + i18n.T("，上次下载失败，可重试")
		}
		return i18n.T("发现新版本 ") + a.updateVersion + i18n.T("，可下载并更新")
	case updateDownloading:
		return i18n.T("正在后台下载更新 ") + a.updateVersion + i18n.T("，不影响前台操作")
	case updateReady:
		if a.updateBusy() {
			return i18n.T("更新 ") + a.updateVersion + i18n.T(" 已就绪，当前任务结束后自动重启，也可点击重启更新")
		}
		return i18n.T("更新 ") + a.updateVersion + i18n.T(" 已就绪，点击重启更新")
	case updateRestarting:
		return i18n.T("正在重启以完成更新 ") + a.updateVersion
	case updateLatest:
		return i18n.T("当前版本已是最新")
	case updateUnreachable:
		return i18n.T("无法连接更新服务器")
	default:
		return i18n.T("尚未检查更新")
	}
}

func (a *App) updateActionControl() {
	switch a.updateState {
	case updateChecking:
		btn := smallButtonNamed(i18n.T("检查更新中"), i18n.T("检查中…"), func() {})
		btn = btn.Disabled(true)
		_ = btn
	case updateAvailable:
		label := i18n.T("下载更新")
		if a.updateErr != "" {
			label = i18n.T("重试下载")
		}
		btn := smallButtonPrimaryNamed(i18n.T("下载更新"), label, a.startUpdateDownload)
		_ = btn
	case updateDownloading:
		btn := smallButtonNamed(i18n.T("正在下载更新"), i18n.T("下载中…"), func() {})
		btn = btn.Disabled(true)
		_ = btn
	case updateReady:
		btn := smallButtonPrimaryNamed(i18n.T("重启更新"), i18n.T("重启更新"), a.restartForUpdate)
		_ = btn
	case updateRestarting:
		btn := smallButtonNamed(i18n.T("正在重启更新"), i18n.T("正在重启…"), func() {})
		btn = btn.Disabled(true)
		_ = btn
	default:
		btn := smallButtonNamed(i18n.T("检查更新"), i18n.T("检查更新"), a.onManualUpdateCheck)
		_ = btn
	}
}

func (a *App) aboutUpdateCard() {
	card(i18n.T("软件更新"), i18n.T("启动时静默自检；发现新版本后在左侧边栏提示"), func() {
		mgo.Dynamic(func() {
			a.updateRev.Get()
			cardRows(func() {
				row(i18n.T("当前版本"), i18n.T("当前运行的 Darner-Dina 版本"), "", false, func() {
					statusPill(normalizeUpdateVersion(launcherCurrentVersion()), colTextMuted)
				})
				row(i18n.T("更新状态"), a.updateStatusDesc(), "", true, func() {
					a.updateActionControl()
				})
				if a.updateState == updateDownloading {
					mgo.Column().Style(s.Padding(4, 0, 8, 0)).Children(func() {
						a.updateProgressRow(i18n.T("更新下载进度"), 0)
					})
				}
				if a.updateState == updateAvailable && a.updateErr != "" {
					mgo.Text(i18n.T("下载失败：")+a.updateErr).Style(
						s.FontSize(12), s.TextColor(colRed), s.LineHeight(1.5), s.Padding(4, 0, 8, 0),
					)
				}
			})
		})
	})
}

// updateSidebarFooter renders the manual update button and the proxy note
// in the sidebar's empty space above the repository buttons.
func (a *App) updateSidebarFooter() {
	mgo.Column().Style(s.Gap(6), s.Margin(0, 0, 10, 0)).Children(func() {
		label := i18n.T("检查更新")
		if a.updateState == updateChecking {
			label = i18n.T("正在检查更新…")
		}
		// Feedback sits above the button in a fixed-height slot, so the
		// button (and everything below it) never shifts when feedback
		// appears or disappears.
		feedback := ""
		if a.updateState == updateLatest || a.updateState == updateUnreachable {
			feedback = a.updateStatusDesc()
		}
		// Two lines reserved: long translations wrap, short ones sit
		// at the bottom of the slot, just above the button.
		mgo.Column().Style(s.Height(32), s.NoShrink(true), s.Justify(s.End)).Children(func() {
			if feedback != "" {
				mgo.Text(feedback).Style(
					s.FontSize(11), s.TextColor(colTextMuted), s.LineHeight(1.45), s.Wrap(true),
				)
			}
		})
		// Compact button: not stretched to the sidebar width.
		mgo.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
			mgo.Button(label).
				Label(label).
				Style(
					s.Height(26),
					s.Padding(0, 10),
					s.Background(colSurface),
					s.BorderWidth(1),
					s.BorderColor(colBorderButton),
					s.Radius(7),
					s.FontSize(12),
					s.FontWeight(s.Medium),
					s.TextColor(colText),
					s.Hover(s.Background(colSurfaceHover)),
					s.Pressed(s.Background(colBorderStrong)),
				).
				OnClick(a.onManualUpdateCheck)
			// The VPN note only matters for Chinese users; other
			// languages don't show it.
			if i18n.Current() == i18n.ZhCN {
				mgo.Text(i18n.T("更新需VPN")).Style(
					s.FontSize(11), s.TextColor(colTextMuted), s.LineHeight(1.45),
					s.MinWidth(72),
				)
			}
		})
	})
}
