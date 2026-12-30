package ui

import (
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"path"
	"strings"

	"github.com/cycocyco/darner-dina/internal/core"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// moveDirStatus summarizes whether Darner's files already live in an
// independent directory (outside the game directory and the C: drive).
type moveDirStatus struct {
	Independent bool
	Label       string
	Color       s.Color
	Detail      string
}

func movePathKey(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	p = strings.ReplaceAll(p, "\\", "/")
	p = path.Clean(p)
	if len(p) >= 2 && p[1] == ':' {
		p = strings.ToUpper(p[:1]) + p[1:]
	}
	return p
}

func movePathHasDrive(p string) bool {
	k := movePathKey(p)
	return len(k) >= 2 && k[1] == ':'
}

func movePathUnder(child, parent string) bool {
	c, p := movePathKey(child), movePathKey(parent)
	if c == "" || p == "" {
		return false
	}
	if movePathHasDrive(c) || movePathHasDrive(p) {
		c, p = strings.ToLower(c), strings.ToLower(p)
	}
	if c == p {
		return true
	}
	if p == "/" {
		return strings.HasPrefix(c, "/")
	}
	return strings.HasPrefix(c, p+"/")
}

func movePathOnCDrive(p string) bool {
	k := movePathKey(p)
	return len(k) >= 2 && k[1] == ':' && (k[0] == 'C' || k[0] == 'c')
}

func moveLocationStatus(p core.Paths) moveDirStatus {
	if ind := strings.TrimSpace(p.IndependentDir); ind != "" {
		return moveDirStatus{
			Independent: true,
			Label:       i18n.T("已在独立目录"),
			Color:       colGreen,
			Detail:      i18n.T("当前独立目录：") + ind,
		}
	}
	if strings.TrimSpace(p.DarnerDir) == "" && strings.TrimSpace(p.Home) == "" &&
		strings.TrimSpace(p.DataDir) == "" && strings.TrimSpace(p.CacheDir) == "" {
		return moveDirStatus{
			Label:  i18n.T("未定位"),
			Color:  colRed,
			Detail: i18n.T("尚未定位 Darner 本体、data 与 cache 路径"),
		}
	}
	var inGame, onC []string
	check := func(name, dir string) {
		if strings.TrimSpace(dir) == "" {
			return
		}
		if movePathUnder(dir, p.GameDir) {
			inGame = append(inGame, name)
		}
		if movePathOnCDrive(dir) {
			onC = append(onC, name)
		}
	}
	check(i18n.T("Darner 本体"), p.DarnerDir)
	check(i18n.T("Darner 主目录"), p.Home)
	check("data", p.DataDir)
	check("cache", p.CacheDir)
	var issues []string
	if len(inGame) > 0 {
		issues = append(issues, strings.Join(inGame, "、")+i18n.T("位于游戏目录内"))
	}
	if len(onC) > 0 {
		issues = append(issues, strings.Join(onC, "、")+i18n.T("位于 C 盘"))
	}
	if len(issues) > 0 {
		return moveDirStatus{
			Label:  i18n.T("需要整理"),
			Color:  colAmber,
			Detail: strings.Join(issues, "；"),
		}
	}
	if strings.TrimSpace(p.DarnerDir) == "" {
		return moveDirStatus{
			Label:  i18n.T("未定位"),
			Color:  colRed,
			Detail: i18n.T("未定位 Darner 本体目录"),
		}
	}
	return moveDirStatus{
		Independent: true,
		Label:       i18n.T("已在独立目录"),
		Color:       colGreen,
		Detail:      i18n.T("Darner 本体、data 与 cache 均不在游戏目录与 C 盘"),
	}
}

func moveCurrentPathsLine(p core.Paths) string {
	or := func(v string) string {
		if strings.TrimSpace(v) == "" {
			return i18n.T("未定位")
		}
		return v
	}
	return i18n.T("Darner 本体：") + or(p.DarnerDir) + " · data：" + or(p.DataDir) + " · cache：" + or(p.CacheDir)
}

func moveKindLabel(kind string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	switch k {
	case "":
		return i18n.T("文件")
	case "darner", "exe", "binary", "app":
		return i18n.T("Darner 本体")
	case "dir", "directory", "folder":
		return i18n.T("目录")
	case "file":
		return i18n.T("文件")
	case "home", "darner_home":
		return i18n.T("Darner 主目录")
	case "data", "data_dir":
		return i18n.T("数据目录")
	case "cache", "cache-next", "cache_dir":
		return i18n.T("着色器缓存")
	case "settings", "config":
		return i18n.T("配置文件")
	case "controls":
		return i18n.T("控制配置")
	case "mods", "mod":
		return i18n.T("模组")
	case "logs", "log":
		return i18n.T("日志")
	case "saves", "save":
		return i18n.T("存档")
	default:
		return kind
	}
}

func moveProgressPermille(done, total int64) int {
	if total <= 0 || done <= 0 {
		return 0
	}
	if done >= total {
		return 1000
	}
	return int(done * 1000 / total)
}

func (a *App) independentDirCard() {
	status := moveLocationStatus(a.paths)
	busy := a.moveBusy || a.moveScanning
	lock := a.running || busy
	target := strings.TrimSpace(a.moveTargetDir)
	targetDesc := target
	if targetDesc == "" {
		targetDesc = i18n.T("未选择（请选择独立目录，例如 D:\\Darner）")
	}
	a.foldableCard("tools-move", i18n.T("独立目录整理"), i18n.T("把 Darner 文件从游戏目录与 C 盘归整到独立目录，之后启动自动指向该目录"), func() {
		mgo.Column().Style(s.Padding(6, 20, 16), s.Gap(2)).Children(func() {
			mgo.Text(i18n.T("启动器会把 Darner 本体、data 与 cache 归整到你选择的独立目录，并更新路径让之后启动自动指向该目录。移动前先扫描清单，确认后才执行；移动过程会写入回退日志，可按日志手动回退。")).
				Style(s.FontSize(12), s.TextColor(colTextFaint), s.LineHeight(1.55), s.Padding(6, 0, 8, 0))
			mgo.Text(i18n.T("整理完成后如仍有文件夹未搬迁，是 Darner 本体不允许直接移动；启动器已传入参数，下次启动游戏时 Darner 会自行搬迁。")).
				Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(colAmber), s.LineHeight(1.55), s.Padding(0, 0, 8, 0))
			mgo.Text(i18n.T("成就进度已随 Darner 文件夹走：新版 Darner 会把旧系统盘 Achievements 文件夹的内容接管过来，整理后不要手动删除旧文件夹，确认进度在新位置后再清理。")).
				Style(s.FontSize(12), s.TextColor(colTextFaint), s.LineHeight(1.55), s.Padding(0, 0, 8, 0))
			if a.running {
				mgo.Text(i18n.T("游戏运行中：独立目录整理已锁定，请退出游戏后再操作。")).
					Style(s.FontSize(12), s.TextColor(colAmber), s.Padding(0, 0, 6, 0))
			}
			row(i18n.T("当前状态"), status.Detail, "", false, func() {
				statusPill(status.Label, status.Color)
			})
			mgo.Text(moveCurrentPathsLine(a.paths)).
				Style(s.FontSize(11.5), s.TextColor(colTextFaint), s.LineHeight(1.5), s.Padding(2, 0, 4, 0))
			row(i18n.T("目标目录"), targetDesc, "", false, func() {
				btn := smallButtonNamed(i18n.T("选择独立目录"), i18n.T("选择目标目录…"), a.chooseMoveTarget)
				if lock {
					btn = btn.Disabled(true)
				}
				_ = btn
			})
			if a.moveScanning {
				mgo.Text(i18n.T("正在扫描需要移动的文件…")).
					Style(s.FontSize(12), s.TextColor(colTextMuted), s.Padding(6, 0, 0, 0))
			}
			if a.moveScanErr != "" {
				mgo.Text(a.moveScanErr).
					Style(s.FontSize(12), s.TextColor(colRed), s.LineHeight(1.5), s.Padding(6, 0, 0, 0))
			}
			if a.movePlan != nil {
				a.movePlanArea(*a.movePlan)
			}
			if a.movePlan != nil || a.moveScanErr != "" {
				mgo.Row().Style(s.Width(s.Fill), s.Padding(10, 0, 0, 0), s.Gap(8), s.Align(s.Center)).Children(func() {
					if a.movePlan != nil && len(a.movePlan.Items) > 0 {
						confirm := smallButtonPrimaryNamed(i18n.T("确认移动到独立目录"), i18n.T("确认移动…"), a.askMoveConfirm)
						if lock {
							confirm = confirm.Disabled(true)
						}
						_ = confirm
					}
					rescan := smallButtonNamed(i18n.T("重新扫描独立目录清单"), i18n.T("重新扫描"), a.startMoveScan)
					if lock || target == "" {
						rescan = rescan.Disabled(true)
					}
					_ = rescan
				})
			}
			if a.moveBusy || a.moveTotalBytes > 0 || a.moveCurrent != "" {
				a.moveProgressArea()
			}
			if a.moveResult != "" {
				color := colTextDim
				if a.moveResultErr {
					color = colRed
				}
				mgo.Text(a.moveResult).
					Style(s.FontSize(12), s.TextColor(color), s.LineHeight(1.55), s.Padding(8, 0, 0, 0))
			}
		})
	})
}

func (a *App) movePlanArea(plan core.MovePlan) {
	mgo.Column().
		Style(
			s.Width(s.Fill),
			s.Margin(10, 0, 0, 0),
			s.Padding(10, 12),
			s.Background(colSurface),
			s.BorderWidth(1),
			s.BorderColor(colBorder),
			s.Radius(10),
			s.Gap(6),
		).
		Children(func() {
			mgo.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Wrap(true)).Children(func() {
				mgo.Text(i18n.T("扫描清单")).Style(
					s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(colText),
				)
				mgo.Text(fmt.Sprintf(i18n.T("%d 项 · 总大小：%s"), len(plan.Items), formatModSize(plan.TotalBytes))).
					Style(s.FontSize(12), s.TextColor(colTextMuted))
				if strings.TrimSpace(plan.TargetDir) != "" {
					mgo.Text(i18n.T("目标：")+plan.TargetDir).
						Style(s.FontSize(11.5), s.TextColor(colTextFaint), s.SingleLine(true))
				}
			})
			if len(plan.Items) == 0 {
				mgo.Text(i18n.T("没有需要移动的项目：当前已在独立目录，或目标目录已是整理后的位置。")).
					Style(s.FontSize(12), s.TextColor(colTextFaint), s.LineHeight(1.5))
			}
			for i, item := range plan.Items {
				a.moveItemRow(item, i == len(plan.Items)-1)
			}
			for _, warning := range plan.Warnings {
				w := strings.TrimSpace(warning)
				if w == "" {
					continue
				}
				mgo.Text(i18n.T("警告：")+w).
					Style(s.FontSize(12), s.TextColor(colRed), s.LineHeight(1.5), s.Padding(2, 0, 0, 0))
			}
		})
}

func (a *App) moveItemRow(item core.MoveItem, last bool) mgo.Element {
	st := s.Of(s.Width(s.Fill), s.Padding(7, 0), s.Gap(3))
	if !last {
		st = s.Of(st, s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))
	}
	return mgo.Column().Style(st).Children(func() {
		mgo.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			mgo.Text(moveKindLabel(item.Kind)).Style(
				s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colText),
			)
			mgo.Text(fmt.Sprintf(i18n.T("%d 个文件 · %s"), item.Files, formatModSize(item.Bytes))).
				Style(s.FontSize(11.5), s.TextColor(colTextFaint))
		})
		mgo.Text(item.Src+" → "+item.Dst).
			Style(s.FontSize(11.5), s.TextColor(colTextMuted), s.LineHeight(1.45), s.Wrap(true))
	})
}

func (a *App) moveProgressArea() {
	mgo.Column().Style(s.Width(s.Fill), s.Padding(10, 0, 0, 0), s.Gap(5)).Children(func() {
		a.moveProgressRow()
		mgo.Text(func() string {
			cur := strings.TrimSpace(a.moveCurrentSig.Get())
			if cur == "" {
				return i18n.T("当前文件：准备中…")
			}
			return i18n.T("当前文件：") + cur
		}).Style(s.FontSize(11.5), s.TextColor(colTextMuted), s.SingleLine(true))
		mgo.Text(a.moveProgressSig).Style(
			s.FontSize(11.5), s.TextColor(colTextFaint), s.SingleLine(true),
		)
	})
}

func (a *App) moveProgressRow() mgo.Element {
	return mgo.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(2, 0, 2, 0)).
		Children(func() {
			bar := mgo.Box().
				Label(i18n.T("移动进度")).
				Style(s.Grow(1), s.Height(6), s.MinWidth(0), s.NoShrink(false))
			bar.Draw(func(p *mgo.Painter, r mgo.Rect) {
				p.Fill(r, colBorderStrong, r.H/2)
				pct := float64(a.movePct.Peek()) / 1000
				if pct > 0 {
					p.Fill(mgo.Rect{X: r.X, Y: r.Y, W: r.W * float32(pct), H: r.H}, colText, r.H/2)
				}
			})
			mgo.Effect(func() {
				a.movePct.Get()
				bar.Repaint()
			})
			mgo.Text(func() string {
				return fmt.Sprintf("%d%%", a.movePct.Get()/10)
			}).Style(
				s.Width(40),
				s.FontSize(11.5),
				s.TextColor(colTextMuted),
				s.TextAlign(s.End),
				s.NoShrink(true),
			)
		})
}

func (a *App) chooseMoveTarget() {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定独立目录整理。"))
		a.bump()
		return
	}
	if a.moveBusy || a.moveScanning {
		a.setMessage(i18n.T("已有目录整理任务进行中，请稍候。"))
		a.bump()
		return
	}
	a.afterDialog(a.pickDir(i18n.T("选择独立目录（存放 Darner 本体、data 与 cache）")), func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		a.moveTargetDir = path
		a.startMoveScan()
	})
}

func (a *App) startMoveScan() {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定独立目录整理。"))
		a.bump()
		return
	}
	if a.moveBusy || a.moveScanning {
		a.setMessage(i18n.T("已有目录整理任务进行中，请稍候。"))
		a.bump()
		return
	}
	if a.toolRunning != "" || a.saveBusy != "" || a.saving || a.downloadingID != "" || a.reusingID != "" {
		a.setMessage(i18n.T("已有其他任务进行中，请等待完成后再整理目录。"))
		a.bump()
		return
	}
	target := strings.TrimSpace(a.moveTargetDir)
	if target == "" {
		a.setMessage(i18n.T("请先选择独立目录。"))
		a.bump()
		return
	}
	a.moveScanning = true
	a.movePlan = nil
	a.moveScanErr = ""
	a.moveResult = ""
	a.moveResultErr = false
	a.moveTotalBytes = 0
	a.moveDoneBytes = 0
	a.moveCurrent = ""
	a.movePct.Set(0)
	a.moveCurrentSig.Set("")
	a.moveProgressSig.Set("")
	a.setMessage(i18n.T("正在扫描需要移动的文件…"))
	a.bump()
	post := func(fn func()) {
		if a.win != nil {
			a.win.Update(fn)
			return
		}
		fn()
	}
	run := func() (core.MovePlan, error) {
		return a.opts.ScanMove(a.paths, target)
	}
	if a.win != nil {
		go func() {
			plan, err := run()
			post(func() { a.finishMoveScan(target, plan, err) })
		}()
		return
	}
	plan, err := run()
	a.finishMoveScan(target, plan, err)
}

func (a *App) finishMoveScan(target string, plan core.MovePlan, err error) {
	if !a.moveScanning {
		return
	}
	a.moveScanning = false
	if err != nil {
		a.movePlan = nil
		a.moveScanErr = i18n.T("扫描失败：") + err.Error()
		a.setMessage(i18n.T("扫描独立目录清单失败：") + err.Error())
		a.bump()
		return
	}
	if strings.TrimSpace(plan.TargetDir) == "" {
		plan.TargetDir = target
	}
	if plan.TotalBytes == 0 && len(plan.Items) > 0 {
		var sum int64
		for _, it := range plan.Items {
			sum += it.Bytes
		}
		if sum > 0 {
			plan.TotalBytes = sum
		}
	}
	a.movePlan = &plan
	a.moveTargetDir = target
	a.moveScanErr = ""
	a.moveResult = ""
	a.moveResultErr = false
	a.moveTotalBytes = 0
	a.moveDoneBytes = 0
	a.moveCurrent = ""
	a.movePct.Set(0)
	a.moveCurrentSig.Set("")
	a.moveProgressSig.Set("")
	if len(plan.Items) == 0 {
		a.setMessage(i18n.T("扫描完成：没有需要移动的项目，当前已在独立目录或目标目录无需整理。"))
	} else {
		a.setMessage(fmt.Sprintf(i18n.T("扫描完成：%d 项，共 %s。"), len(plan.Items), formatModSize(plan.TotalBytes)))
	}
	a.bump()
}

func (a *App) askMoveConfirm() {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定独立目录整理。"))
		a.bump()
		return
	}
	if a.moveBusy || a.moveScanning {
		a.setMessage(i18n.T("已有目录整理任务进行中，请稍候。"))
		a.bump()
		return
	}
	if a.movePlan == nil || len(a.movePlan.Items) == 0 {
		a.setMessage(i18n.T("没有可移动的项目，请先选择目标目录并扫描。"))
		a.bump()
		return
	}
	a.moveConfirmOpen.Set(true)
}

func (a *App) confirmMove() {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定独立目录整理。"))
		a.bump()
		return
	}
	if a.moveBusy || a.moveScanning || a.movePlan == nil {
		return
	}
	plan := *a.movePlan
	if len(plan.Items) == 0 {
		return
	}
	a.startMove(plan)
}

func (a *App) moveConfirmDialog() {
	mgo.AlertDialog(a.moveConfirmOpen, i18n.T("确认移动到独立目录？"), func() string {
		plan := a.movePlan
		if plan == nil {
			return i18n.T("没有可移动的项目。")
		}
		target := strings.TrimSpace(plan.TargetDir)
		if target == "" {
			target = strings.TrimSpace(a.moveTargetDir)
		}
		if target == "" {
			target = i18n.T("所选独立目录")
		}
		return fmt.Sprintf(
			i18n.T("将把 %d 项（共 %s）归整到 %s。移动过程会写入回退日志（darner-dina-move.log，记录每项来源与目标，可用于手动回退）；移动期间请勿启动游戏或关闭启动器。"),
			len(plan.Items), formatModSize(plan.TotalBytes), target)
	},
		mgo.AlertButton{Label: i18n.T("取消")},
		mgo.AlertButton{Label: i18n.T("确认移动"), Destructive: true, OnClick: a.confirmMove},
	)
}

func (a *App) startMove(plan core.MovePlan) {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定独立目录整理。"))
		a.bump()
		return
	}
	if a.moveBusy || a.moveScanning {
		a.setMessage(i18n.T("已有目录整理任务进行中，请稍候。"))
		a.bump()
		return
	}
	if len(plan.Items) == 0 {
		a.setMessage(i18n.T("没有需要移动的项目。"))
		a.bump()
		return
	}
	if a.toolRunning != "" || a.saveBusy != "" || a.saving || a.downloadingID != "" || a.reusingID != "" {
		a.setMessage(i18n.T("已有其他任务进行中，请等待完成后再整理目录。"))
		a.bump()
		return
	}
	a.moveBusy = true
	a.moveResult = ""
	a.moveResultErr = false
	a.moveDoneBytes = 0
	a.moveTotalBytes = plan.TotalBytes
	a.moveCurrent = ""
	a.movePct.Set(0)
	a.moveCurrentSig.Set("")
	a.moveProgressSig.Set("")
	a.setMessage(i18n.T("正在移动文件到独立目录…"))
	a.bump()
	post := func(fn func()) {
		if a.win != nil {
			a.win.Update(fn)
			return
		}
		fn()
	}
	run := func() error {
		return a.opts.ExecuteMove(a.paths, plan, func(done, total int64, current string) {
			post(func() {
				if !a.moveBusy {
					return
				}
				totalForPct := total
				if totalForPct <= 0 {
					totalForPct = a.moveTotalBytes
				}
				if totalForPct <= 0 {
					totalForPct = plan.TotalBytes
				}
				a.moveDoneBytes = done
				a.moveTotalBytes = totalForPct
				if strings.TrimSpace(current) != "" {
					a.moveCurrent = current
					a.moveCurrentSig.Set(current)
				}
				a.movePct.Set(moveProgressPermille(done, totalForPct))
				a.moveProgressSig.Set(fmt.Sprintf("%s / %s", formatModSize(done), formatModSize(totalForPct)))
			})
		})
	}
	if a.win != nil {
		go func() {
			err := run()
			post(func() { a.finishMove(plan, err) })
		}()
		return
	}
	a.finishMove(plan, run())
}

func (a *App) finishMove(plan core.MovePlan, err error) {
	if !a.moveBusy {
		return
	}
	a.moveBusy = false
	if err != nil {
		a.moveResultErr = true
		a.moveResult = i18n.T("移动失败：") + err.Error()
		a.setMessage(i18n.T("独立目录整理失败：") + err.Error())
		a.bump()
		return
	}
	moved := len(plan.Items)
	total := plan.TotalBytes
	if total <= 0 {
		total = a.moveTotalBytes
	}
	a.movePlan = nil
	a.moveTargetDir = ""
	a.moveScanning = false
	a.moveScanErr = ""
	a.moveResultErr = false
	a.moveResult = fmt.Sprintf(
		i18n.T("移动完成：已整理 %d 项（%s）。回退日志已写入目标目录（darner-dina-move.log）；启动器配置已切换到独立目录，路径状态已刷新。注意：若之前运行过 darner.exe nv-profile，移动后可能需要以管理员身份重新设置 NVIDIA 着色器堆配置。"),
		moved, formatModSize(total))
	a.cfg.IndependentDir = strings.TrimSpace(plan.TargetDir)
	if _, err := core.SaveConfig(a.env, a.base, a.cfg); err != nil {
		a.moveResultErr = true
		a.moveResult = i18n.T("文件已移动，但保存启动器配置失败：") + err.Error()
		a.setMessage(i18n.T("独立目录整理完成，但保存启动器配置失败：") + err.Error())
		a.bump()
		return
	}
	a.mergeDisableAllModsIntoConfig()
	a.reload()
	a.setMessage(i18n.T("独立目录整理完成，路径状态已刷新。若使用过 nv-profile，可能需要管理员身份重新设置。"))
	a.bump()
}
