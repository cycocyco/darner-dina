package ui

import (
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/cycocyco/darner-dina/internal/saves"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

const (
	saveMainProfileID    = "main"
	saveMaxProfiles      = 8
	saveProfileNameChars = 16
)

// saveProfile is one profile from Darner's profiles.txt. The main profile's
// folder is the title data folder itself; every other profile lives under
// <data>/<TitleID>/profiles/<id>.
type saveProfile struct {
	ID     string
	Name   string
	IsMain bool
}

// cleanSaveProfileName mirrors profiles.rs clean_name: drop control
// characters, trim, keep at most 16 characters, trim again.
func cleanSaveProfileName(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if !unicode.IsControl(r) {
			b.WriteRune(r)
		}
	}
	runes := []rune(strings.TrimSpace(b.String()))
	if len(runes) > saveProfileNameChars {
		runes = runes[:saveProfileNameChars]
	}
	return strings.TrimSpace(string(runes))
}

// validSaveProfileID mirrors profiles.rs valid_id: "main" or "p" plus a
// short non-empty digit suffix.
func validSaveProfileID(id string) bool {
	if id == saveMainProfileID {
		return true
	}
	if len(id) < 2 || len(id) > 4 || id[0] != 'p' {
		return false
	}
	for i := 1; i < len(id); i++ {
		if id[i] < '0' || id[i] > '9' {
			return false
		}
	}
	return true
}

// parseSaveProfiles mirrors profiles.rs parse: one profile per line as
// id<TAB>colour<TAB>name, max 8, main first and always present.
func parseSaveProfiles(text string) []saveProfile {
	text = strings.TrimPrefix(text, "\uFEFF")
	var out []saveProfile
	seen := map[string]bool{}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		parts := strings.SplitN(line, "\t", 3)
		if len(parts) != 3 {
			continue
		}
		id := strings.TrimSpace(parts[0])
		if !validSaveProfileID(id) || seen[id] || len(out) >= saveMaxProfiles {
			continue
		}
		name := cleanSaveProfileName(parts[2])
		if name == "" {
			continue
		}
		seen[id] = true
		out = append(out, saveProfile{ID: id, Name: name, IsMain: id == saveMainProfileID})
	}
	for i, p := range out {
		if p.IsMain {
			if i != 0 {
				main := out[i]
				copy(out[1:i+1], out[0:i])
				out[0] = main
			}
			return out
		}
	}
	out = append([]saveProfile{{ID: saveMainProfileID, Name: i18n.T("主档案"), IsMain: true}}, out...)
	if len(out) > saveMaxProfiles {
		out = out[:saveMaxProfiles]
	}
	return out
}

func loadSaveProfiles(titleDir string) []saveProfile {
	if titleDir != "" {
		if data, err := os.ReadFile(filepath.Join(titleDir, "profiles.txt")); err == nil {
			return parseSaveProfiles(string(data))
		}
	}
	return []saveProfile{{ID: saveMainProfileID, Name: i18n.T("主档案"), IsMain: true}}
}

// saveTitleDataDir derives <data>/<TitleID> from SettingsFile; core.Paths
// has no dedicated profile/title-data field (TitleDir is the game folder).
func (a *App) saveTitleDataDir() string {
	if a.paths.SettingsFile != "" {
		return filepath.Dir(a.paths.SettingsFile)
	}
	if a.paths.DataDir != "" {
		if a.paths.Title.ID != "" {
			return filepath.Join(a.paths.DataDir, a.paths.Title.ID)
		}
		return a.paths.DataDir
	}
	return ""
}

func (a *App) currentSaveProfile(profiles []saveProfile) saveProfile {
	if len(profiles) == 0 {
		return saveProfile{ID: saveMainProfileID, Name: i18n.T("主档案"), IsMain: true}
	}
	want := strings.TrimSpace(a.saveProfileID)
	if want != "" {
		for _, p := range profiles {
			if p.ID == want {
				return p
			}
		}
	}
	for _, p := range profiles {
		if p.IsMain {
			return p
		}
	}
	return profiles[0]
}

func saveProfileDirs(titleDir string, p saveProfile) (savesDir, storageDir string) {
	if titleDir == "" {
		return "", ""
	}
	base := titleDir
	if p.ID != saveMainProfileID {
		if !validSaveProfileID(p.ID) {
			return "", ""
		}
		base = filepath.Join(titleDir, "profiles", p.ID)
	}
	return filepath.Join(base, "saves"), filepath.Join(base, "storage")
}

func (a *App) saveProfileState() (profiles []saveProfile, selected saveProfile, savesDir, storageDir string) {
	titleDir := a.saveTitleDataDir()
	profiles = loadSaveProfiles(titleDir)
	selected = a.currentSaveProfile(profiles)
	savesDir, storageDir = saveProfileDirs(titleDir, selected)
	return profiles, selected, savesDir, storageDir
}

func (a *App) currentSaveDirs() (savesDir, storageDir string) {
	_, _, savesDir, storageDir = a.saveProfileState()
	return savesDir, storageDir
}

func saveProfileLabel(p saveProfile) string {
	if p.IsMain {
		if p.Name == "" || p.Name == i18n.T("主档案") {
			return i18n.T("主档案")
		}
		return i18n.T("主档案 · ") + p.Name
	}
	if p.Name == "" {
		return p.ID
	}
	return p.Name
}

func saveInfoSummary(info saves.SaveInfo) string {
	if !info.Exists {
		return i18n.T("文件数：0 · 大小：0 B · 最新修改：目录不存在")
	}
	latest := i18n.T("无文件")
	if !info.LatestMod.IsZero() {
		latest = info.LatestMod.Format("2006-01-02 15:04:05")
	}
	return fmt.Sprintf(i18n.T("文件数：%d · 大小：%s · 最新修改：%s"),
		info.Files, formatModSize(info.Bytes), latest)
}

func nonEmptyOr(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}

func (a *App) saveManagementCard() {
	profiles, selected, savesDir, storageDir := a.saveProfileState()
	info := a.opts.SavesInfo(savesDir)
	profileDesc := saveProfileLabel(selected)
	if selected.IsMain && len(profiles) > 1 {
		profileDesc = i18n.T("主档案")
		if selected.Name != "" && selected.Name != i18n.T("主档案") {
			profileDesc = i18n.T("主档案 · ") + selected.Name
		}
	}
	_ = storageDir

	a.foldableCard("tools-saves", i18n.T("存档管理"), i18n.T("查看当前档案存档、导出 zip 与导入（导入前自动备份现有存档）"), func() {
		mgo.Column().Style(s.Padding(6, 20, 16), s.Gap(2)).Children(func() {
			row(i18n.T("当前档案"), profileDesc, "", false, func() {
				if len(profiles) <= 1 {
					return
				}
				options := make([]string, 0, len(profiles))
				names := make(map[string]string, len(profiles))
				for _, p := range profiles {
					options = append(options, p.ID)
					names[p.ID] = p.Name
				}
				sig := mgo.NewSignal(selected.ID)
				sel := selectControl(sig, options, func(id string) string {
					if name, ok := names[id]; ok && name != "" {
						return name
					}
					return id
				}, i18n.T("当前档案"), a.saveBusy != "", func() {
					id := sig.Peek()
					if id == a.saveProfileID {
						return
					}
					a.saveProfileID = id
					a.bump()
				})
				_ = sel
			})
			row(i18n.T("存档路径"), nonEmptyOr(savesDir, i18n.T("未定位当前档案的存档目录")), "", false, nil)
			row(i18n.T("存档统计"), saveInfoSummary(info), "", false, nil)
			row(i18n.T("导出存档 zip"), i18n.T("原生保存对话框，默认文件名 darner-saves-<日期>.zip；默认只导出 saves，不包含 storage。"), "", false, func() {
				btn := smallButtonNamed(i18n.T("导出存档为 zip"), i18n.T("导出 zip…"), a.onExportSavesClick)
				if a.saveBusy != "" {
					btn = btn.Disabled(true)
				}
				_ = btn
			})
			row(i18n.T("导出包含 storage"), i18n.T("默认关闭（只导出 saves）；勾选后导出 zip 时一并包含 storage（账号等数据）。"), "", false, func() {
				sig := mgo.NewSignal(a.saveIncludeStorage)
				sw := switchControl(sig, i18n.T("包含 storage"))
				sw = sw.OnChange(func() {
					a.saveIncludeStorage = sig.Peek()
				})
				if a.saveBusy != "" {
					sw = sw.Disabled(true)
				}
				_ = sw
			})
			// Darner v2026.12.30.01 起本体支持导入未压缩存档（把文件夹原样
			// 放进 Saves 即可列出），启动器外层导入逻辑注释保留、不再展示，
			// 以免两套逻辑打架；上游若撤回可恢复下面这段。
			row(i18n.T("导入存档"), i18n.T("导入存档已由 Darner 本体支持：把存档文件夹原样放进 Saves 文件夹，进游戏用导入存档即可列出。启动器的外层导入已停用。"), "", false, nil)
			/*
				row(i18n.T("导入存档"), i18n.T("支持 zip 文件（需含 saves/ 目录）或 saves 文件夹（或含 saves/ 的上级文件夹）；导入前自动备份现有存档。"), "", false, func() {
					zipBtn := smallButtonNamed(i18n.T("导入存档 zip"), i18n.T("导入 zip…"), func() { a.onImportSavesClick(true) })
					dirBtn := smallButtonNamed(i18n.T("导入存档文件夹"), i18n.T("导入文件夹…"), func() { a.onImportSavesClick(false) })
					if a.running || a.saveBusy != "" {
						zipBtn = zipBtn.Disabled(true)
						dirBtn = dirBtn.Disabled(true)
					}
					_ = zipBtn
					_ = dirBtn
				})
			*/
			if a.saveMgmtResult != "" {
				color := colTextDim
				if a.saveMgmtResultErr {
					color = colRed
				}
				mgo.Text(a.saveMgmtResult).
					Style(s.FontSize(12), s.TextColor(color), s.LineHeight(1.55), s.Padding(8, 0, 0, 0))
			}
		})
	})
}

func (a *App) onExportSavesClick() {
	if a.saveBusy != "" {
		a.setMessage(i18n.T("已有存档操作正在进行，请稍候。"))
		a.bump()
		return
	}
	savesDir, storageDir := a.currentSaveDirs()
	if savesDir == "" {
		a.setMessage(i18n.T("未定位当前档案的存档目录，无法导出。"))
		a.bump()
		return
	}
	if info := a.opts.SavesInfo(savesDir); !info.Exists {
		a.setMessage(i18n.T("当前存档目录不存在，无法导出：") + savesDir)
		a.bump()
		return
	}
	includeStorage := a.saveIncludeStorage
	defaultName := "darner-saves-" + time.Now().Format("20060102") + ".zip"
	filters := []mygo.FileFilter{
		{Name: i18n.T("Zip 存档包（.zip）"), Extensions: []string{"zip"}},
		{Name: i18n.T("所有文件"), Extensions: []string{"*"}},
	}
	a.afterDialog(a.pickSave(i18n.T("导出存档为 zip"), defaultName, filters), func(path string) {
		a.startSaveExport(savesDir, storageDir, path, includeStorage)
	})
}

func (a *App) startSaveExport(savesDir, storageDir, zipPath string, includeStorage bool) {
	if a.saveBusy != "" {
		a.setMessage(i18n.T("已有存档操作正在进行，请稍候。"))
		a.bump()
		return
	}
	a.saveBusy = "export"
	a.saveMgmtResult = ""
	a.saveMgmtResultErr = false
	a.setMessage(i18n.T("正在导出存档 zip…"))
	a.bump()
	post := func(fn func()) {
		if a.win != nil {
			a.win.Update(fn)
			return
		}
		fn()
	}
	run := func() {
		res, err := a.opts.ExportSaves(savesDir, storageDir, zipPath, includeStorage)
		post(func() {
			a.saveBusy = ""
			if err != nil {
				a.saveMgmtResultErr = true
				a.saveMgmtResult = i18n.T("导出失败：") + err.Error()
				a.setMessage(i18n.T("存档导出失败：") + err.Error())
				a.bump()
				return
			}
			a.saveMgmtResult = formatSaveExportResult(zipPath, res)
			a.setMessage(i18n.T("已导出存档 zip：") + zipPath)
			a.bump()
		})
	}
	if a.win != nil {
		go run()
	} else {
		run()
	}
}

func saveResultFileCount(res saves.Result) int {
	if res.SavesFiles+res.StorageFiles > 0 {
		return res.SavesFiles + res.StorageFiles
	}
	return res.FilesCopied
}

func saveResultByteCount(res saves.Result) int64 {
	if res.SavesBytes+res.StorageBytes > 0 {
		return res.SavesBytes + res.StorageBytes
	}
	return res.BytesCopied
}

func formatSaveExportResult(zipPath string, res saves.Result) string {
	files := saveResultFileCount(res)
	bytes := saveResultByteCount(res)
	detail := i18n.T("（仅 saves，不含 storage）")
	if res.IncludedStorage {
		detail = fmt.Sprintf(i18n.T("（含 storage：saves %d 个 / storage %d 个）"), res.SavesFiles, res.StorageFiles)
	}
	return fmt.Sprintf(i18n.T("已导出存档 zip：%s（%d 个文件 / %s%s）。"),
		zipPath, files, formatModSize(bytes), detail)
}

func formatSaveImportResult(res saves.Result) string {
	var b strings.Builder
	fmt.Fprintf(&b, i18n.T("导入完成：%d 个文件（%s）"),
		saveResultFileCount(res), formatModSize(saveResultByteCount(res)))
	if res.IncludedStorage {
		fmt.Fprintf(&b, i18n.T("，其中 saves %d 个、storage %d 个"), res.SavesFiles, res.StorageFiles)
	}
	b.WriteString("。")
	if res.BackupDir != "" {
		b.WriteString(i18n.T("原 saves 已备份至：") + res.BackupDir)
	} else {
		b.WriteString(i18n.T("原 saves 目录不存在，无需备份"))
	}
	if res.IncludedStorage {
		if res.StorageBackupDir != "" {
			b.WriteString(i18n.T("；原 storage 已备份至：") + res.StorageBackupDir)
		} else {
			b.WriteString(i18n.T("；原 storage 目录不存在，无需备份"))
		}
	}
	b.WriteString("。")
	return b.String()
}

func (a *App) onImportSavesClick(chooseZip bool) {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定导入：请先退出游戏再导入存档。"))
		a.bump()
		return
	}
	if a.saveBusy != "" {
		a.setMessage(i18n.T("已有存档操作正在进行，请稍候。"))
		a.bump()
		return
	}
	var get func() (string, bool)
	if chooseZip {
		filters := []mygo.FileFilter{
			{Name: i18n.T("Zip 存档包（.zip）"), Extensions: []string{"zip"}},
			{Name: i18n.T("所有文件"), Extensions: []string{"*"}},
		}
		get = a.pickFile(i18n.T("选择要导入的存档 zip"), filters)
	} else {
		get = a.pickDir(i18n.T("选择要导入的存档文件夹（saves 或其上级）"))
	}
	a.afterDialog(get, func(path string) {
		a.askSaveImport(path)
	})
}

func (a *App) askSaveImport(src string) {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定导入：请先退出游戏再导入存档。"))
		a.bump()
		return
	}
	if a.saveBusy != "" {
		a.setMessage(i18n.T("已有存档操作正在进行，请稍候。"))
		a.bump()
		return
	}
	src = strings.TrimSpace(src)
	if src == "" {
		return
	}
	savesDir, storageDir := a.currentSaveDirs()
	if savesDir == "" {
		a.setMessage(i18n.T("未定位当前档案的存档目录，无法导入。"))
		a.bump()
		return
	}
	a.pendingSaveImport = src
	a.pendingSaveImportSaves = savesDir
	a.pendingSaveImportStorage = storageDir
	a.saveImportConfirmOpen.Set(true)
}

func (a *App) confirmSaveImport() {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定导入：请先退出游戏再导入存档。"))
		a.bump()
		return
	}
	if a.saveBusy != "" {
		a.setMessage(i18n.T("已有存档操作正在进行，请稍候。"))
		a.bump()
		return
	}
	src := a.pendingSaveImport
	savesDir := a.pendingSaveImportSaves
	storageDir := a.pendingSaveImportStorage
	a.pendingSaveImport = ""
	a.pendingSaveImportSaves = ""
	a.pendingSaveImportStorage = ""
	if src == "" || savesDir == "" {
		return
	}
	a.startSaveImport(src, savesDir, storageDir)
}

func (a *App) startSaveImport(src, savesDir, storageDir string) {
	if a.moveBusy || a.moveScanning || a.toolRunning != "" || a.saving {
		a.setMessage(i18n.T("已有其他任务进行中，请等待完成后再导入存档。"))
		a.bump()
		return
	}
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定导入：请先退出游戏再导入存档。"))
		a.bump()
		return
	}
	a.saveBusy = "import"
	a.saveMgmtResult = ""
	a.saveMgmtResultErr = false
	a.setMessage(i18n.T("正在导入存档…"))
	a.bump()
	post := func(fn func()) {
		if a.win != nil {
			a.win.Update(fn)
			return
		}
		fn()
	}
	run := func() {
		res, err := a.opts.ImportSaves(src, savesDir, storageDir)
		post(func() {
			a.saveBusy = ""
			if err != nil {
				a.saveMgmtResultErr = true
				a.saveMgmtResult = i18n.T("导入失败：") + err.Error()
				a.setMessage(i18n.T("存档导入失败：") + err.Error())
				a.bump()
				return
			}
			a.saveMgmtResult = formatSaveImportResult(res)
			a.setMessage(fmt.Sprintf(i18n.T("存档导入完成：%d 个文件。"), saveResultFileCount(res)))
			a.bump()
		})
	}
	if a.win != nil {
		go run()
	} else {
		run()
	}
}

func (a *App) saveImportConfirmDialog() {
	mgo.AlertDialog(a.saveImportConfirmOpen, i18n.T("导入存档？"), func() string {
		src := a.pendingSaveImport
		if src == "" {
			src = i18n.T("（未选择来源）")
		}
		return fmt.Sprintf(
			i18n.T("确认从 %s 导入存档？导入会替换当前档案的现有存档：导入前将备份现有存档（现有 saves 文件夹改名为 saves.bak-<时间戳>，若源包含 storage，现有 storage 同样备份为 storage.bak-<时间戳>），再写入导入内容。请确认游戏已退出。"),
			src)
	},
		mgo.AlertButton{Label: i18n.T("取消")},
		mgo.AlertButton{Label: i18n.T("确认导入"), Destructive: true, OnClick: a.confirmSaveImport},
	)
}
