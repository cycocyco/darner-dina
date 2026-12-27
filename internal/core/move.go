package core

import (
	"context"
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Independent-directory move API. Layout of the selected target directory:
//
//	<target>\darner.exe          (the selected exe, renamed back if versioned)
//	<target>\D3D12\ ...          (Darner files that sat beside darner.exe)
//	<target>\cache-next\ ...     (Darner HOME contents: data, logs, ...)
//	<target>\data\ ...
//	<target>\logs\ ...
//	<target>\shader-replace\ ...
//	<target>\truekeys.ini ...
//	<target>\darner-dina-move.log
//
// The target is both the exe folder and DARNER_HOME; LaunchEnv injects
// DARNER_GAME_DIR, DARNER_HOME, DARNER_CACHE_DIR and DARNER_DATA_DIR so Darner
// never falls back to %LOCALAPPDATA%\darner or the game folder.
const (
	MoveKindExe     = "darner"
	MoveKindDir     = "dir"
	MoveKindFile    = "file"
	MoveLogFileName = "darner-dina-move.log"
)

// MoveItem is one candidate moved into the independent directory.
type MoveItem struct {
	Src   string
	Dst   string
	Kind  string
	Bytes int64
	Files int
}

// MovePlan is the read-only result of ScanMove and the input to ExecuteMove.
type MovePlan struct {
	Items      []MoveItem
	TotalBytes int64
	Warnings   []string
	TargetDir  string
}

type moveJob struct {
	item  MoveItem
	isDir bool
	bytes int64
	files int
}

// exeSideDirs are the known Darner folders that may sit beside darner.exe.
// Only these (plus exeSideFiles and the exe itself) are ever considered;
// everything else in the game directory is treated as game data and ignored.
var exeSideDirs = map[string]bool{
	"d3d12":          true,
	"native":         true,
	"dlss":           true,
	"fsr":            true,
	"streamline":     true,
	"nvidia-sdk":     true,
	"amd-fidelityfx": true,
	"xess":           true,
	"mods":           true,
	"dlss5-compat":   true,
	"shader-replace": true,
	"mfg":            true,
}

// exeSideFiles are the known Darner files that may sit beside darner.exe.
var exeSideFiles = map[string]bool{
	"winmm.dll":          true,
	"mfgunlocker.dll":    true,
	"nvngx_dlssnr.dll":   true,
	"nvngx_latewarp.dll": true,
}

// Test seams. Production values are the real implementations.
var (
	gameRunningCheck      = GameRunning
	systemEnvScan         = readSystemEnvOverrides
	moveCopyFile          = copyFileWithProgress
	nvProfileCheckTimeout = 5 * time.Second
)

// ScanMove scans the game/Darner folders and returns a read-only move plan.
// It never creates, copies or deletes anything and never runs darner.exe.
// Warnings cover a running game, persistent DARNER_* environment variables in
// the Windows registry (skipped on non-Windows), target conflicts, and an exe
// rename that may invalidate an NVIDIA nv-profile entry.
func ScanMove(paths Paths, targetDir string) (MovePlan, error) {
	target := cleanMovePath(targetDir)
	if target == "" {
		return MovePlan{}, errors.New(i18n.T("未选择独立目录"))
	}
	if strings.TrimSpace(paths.IndependentDir) != "" && samePath(target, paths.IndependentDir) {
		return MovePlan{
			TargetDir: target,
			Warnings:  []string{i18n.T("Darner 已在独立目录中，无需整理。")},
		}, nil
	}
	var err error
	target, err = validateMoveTarget(paths, target)
	if err != nil {
		return MovePlan{}, err
	}

	exe := strings.TrimSpace(paths.DarnerExe)
	if exe == "" {
		return MovePlan{}, errors.New(i18n.T("未定位 darner.exe"))
	}
	exeInfo, err := os.Lstat(exe)
	if err != nil {
		return MovePlan{}, fmt.Errorf(i18n.T("无法读取 Darner 本体 %s：%w"), exe, err)
	}
	if exeInfo.IsDir() {
		return MovePlan{}, fmt.Errorf(i18n.T("%s 是目录，不是 Darner 本体"), exe)
	}
	exeDir := strings.TrimSpace(paths.DarnerDir)
	if exeDir == "" {
		exeDir = dirPath(exe)
	}
	if exeDir == "" {
		return MovePlan{}, fmt.Errorf(i18n.T("无法确定 %s 所在目录"), exe)
	}
	home := strings.TrimSpace(paths.Home)

	type candidate struct {
		src, dst, kind string
		group          int
	}
	var cands []candidate
	seenSrc := map[string]bool{}
	addCand := func(src, dst, kind string, group int) {
		key := normPathKey(src)
		if key == "" || seenSrc[key] {
			return
		}
		seenSrc[key] = true
		cands = append(cands, candidate{src: src, dst: dst, kind: kind, group: group})
	}

	// 1. The Darner executable itself, renamed to darner.exe if versioned.
	addCand(exe, joinPath(target, DarnerExeName), MoveKindExe, 0)

	// 2. Known Darner folders and files beside darner.exe. Everything else in
	// that folder is left untouched (it may be the game directory).
	entries, err := os.ReadDir(exeDir)
	if err != nil {
		return MovePlan{}, fmt.Errorf(i18n.T("无法读取 Darner 目录 %s：%w"), exeDir, err)
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := strings.ToLower(entries[i].Name()), strings.ToLower(entries[j].Name())
		if a != b {
			return a < b
		}
		return entries[i].Name() < entries[j].Name()
	})
	for _, entry := range entries {
		name := entry.Name()
		src := joinPath(exeDir, name)
		if samePath(src, exe) {
			continue
		}
		lower := strings.ToLower(name)
		if entry.IsDir() {
			if !exeSideDirs[lower] {
				continue
			}
			addCand(src, joinPath(target, name), moveKindFor(name, true, false), 1)
		} else {
			if !exeSideFiles[lower] {
				continue
			}
			addCand(src, joinPath(target, name), moveKindFor(name, false, false), 1)
		}
	}

	// 3. HOME contents (%LOCALAPPDATA%\darner by default). folders.txt stays
	// where Darner always reads it; the injected environment overrides it.
	if home != "" && !samePath(home, exeDir) && !samePath(home, target) {
		homeEntries, err := os.ReadDir(home)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				return MovePlan{}, fmt.Errorf(i18n.T("无法读取 Darner HOME %s：%w"), home, err)
			}
		} else {
			sort.Slice(homeEntries, func(i, j int) bool {
				a, b := strings.ToLower(homeEntries[i].Name()), strings.ToLower(homeEntries[j].Name())
				if a != b {
					return a < b
				}
				return homeEntries[i].Name() < homeEntries[j].Name()
			})
			for _, entry := range homeEntries {
				name := entry.Name()
				if strings.EqualFold(name, FoldersFile) {
					continue
				}
				addCand(joinPath(home, name), joinPath(target, name), moveKindFor(name, entry.IsDir(), false), 2)
			}
		}
	}

	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].group != cands[j].group {
			return cands[i].group < cands[j].group
		}
		a, b := strings.ToLower(basePath(cands[i].src)), strings.ToLower(basePath(cands[j].src))
		if a != b {
			return a < b
		}
		return basePath(cands[i].src) < basePath(cands[j].src)
	})

	plan := MovePlan{TargetDir: target}
	for _, cand := range cands {
		bytes, files, isDir, err := pathStats(cand.src)
		if err != nil {
			return MovePlan{}, fmt.Errorf(i18n.T("无法扫描 %s：%w"), cand.src, err)
		}
		kind := cand.kind
		if kind == "" {
			if isDir {
				kind = MoveKindDir
			} else {
				kind = MoveKindFile
			}
		}
		plan.Items = append(plan.Items, MoveItem{
			Src:   cand.src,
			Dst:   cand.dst,
			Kind:  kind,
			Bytes: bytes,
			Files: files,
		})
		plan.TotalBytes += bytes
	}

	addWarn := func(msg string) {
		for _, w := range plan.Warnings {
			if w == msg {
				return
			}
		}
		plan.Warnings = append(plan.Warnings, msg)
	}

	// Target conflicts: existing destination, or two sources mapping to the
	// same destination (e.g. an exe-side and a HOME folder with the same name).
	seenDst := map[string]string{}
	for _, item := range plan.Items {
		if _, err := os.Lstat(item.Dst); err == nil {
			addWarn(fmt.Sprintf(i18n.T("目标已存在：%s（来源 %s）"), item.Dst, item.Src))
		} else if !errors.Is(err, os.ErrNotExist) {
			addWarn(fmt.Sprintf(i18n.T("无法检查目标 %s：%v"), item.Dst, err))
		}
		key := normPathKey(item.Dst)
		if prev, ok := seenDst[key]; ok {
			addWarn(fmt.Sprintf(i18n.T("目标冲突：%s 同时来自 %s 与 %s"), item.Dst, prev, item.Src))
		} else {
			seenDst[key] = item.Src
		}
	}

	// Running game / Darner.
	if gameRunningCheck != nil {
		if running, procs := gameRunningCheck(exe); running {
			detail := ""
			if len(procs) > 0 {
				detail = "：" + strings.Join(procs, "、")
			}
			addWarn(i18n.T("游戏或 Darner 正在运行") + detail + i18n.T("，请先退出后再整理。"))
		}
	}

	// Persistent system-level DARNER_* variables (Windows registry; skipped
	// elsewhere).
	if systemEnvScan != nil {
		for _, ov := range systemEnvScan() {
			addWarn(fmt.Sprintf(i18n.T("系统环境变量 %s: %s=%s 已设置；独立目录启动时会注入覆盖值，建议清理系统级设置以免其他启动方式仍指向旧目录。"), ov.Scope, ov.Name, ov.Value))
		}
	}

	// A versioned exe is renamed to darner.exe. NVIDIA's nv-profile status is
	// keyed by exe name/path, so report the possible mismatch; never run
	// --mb or elevate privileges automatically.
	if !strings.EqualFold(basePath(exe), DarnerExeName) {
		addWarn(fmt.Sprintf(i18n.T("Darner 本体文件名 %s 将在移动时改为 %s；如已用 nv-profile 设置过着色器堆，改名/移动后可能失配，需要以管理员身份重新运行 darner.exe nv-profile --mb 2048（启动器不会自动提权）。"), basePath(exe), DarnerExeName))
	}
	if home != "" && samePath(home, exeDir) {
		addWarn(i18n.T("Darner HOME 与 Darner 目录相同：只移动已识别的 Darner 文件，其他文件保持原位。"))
	}
	return plan, nil
}

// ExecuteMove moves every item of plan into plan.TargetDir. It always copies,
// verifies byte/file counts, then deletes the source (so cross-drive moves
// work), and on any failure rolls back already moved items and appends a
// report to <target>\darner-dina-move.log. It never touches game body files.
// After moving it performs a best-effort nv-profile status check with
// LaunchEnv (never bare, never elevating privileges) and records the notes in
// the log. Updating the launcher config to the new paths is the UI's job.
func ExecuteMove(paths Paths, plan MovePlan, progress func(done, total int64, current string)) error {
	if len(plan.Items) == 0 {
		return errors.New(i18n.T("移动清单为空"))
	}
	target := cleanMovePath(plan.TargetDir)
	if target == "" {
		return errors.New(i18n.T("未指定独立目录"))
	}
	if strings.TrimSpace(paths.IndependentDir) != "" && samePath(target, paths.IndependentDir) {
		return errors.New(i18n.T("Darner 已在独立目录中，无需移动"))
	}
	var err error
	target, err = validateMoveTarget(paths, target)
	if err != nil {
		return err
	}
	if gameRunningCheck != nil {
		if running, procs := gameRunningCheck(paths.DarnerExe); running {
			return fmt.Errorf(i18n.T("游戏或 Darner 正在运行，无法整理：%s"), strings.Join(procs, "、"))
		}
	}

	exe := strings.TrimSpace(paths.DarnerExe)
	exeDir := strings.TrimSpace(paths.DarnerDir)
	if exeDir == "" && exe != "" {
		exeDir = dirPath(exe)
	}
	home := strings.TrimSpace(paths.Home)

	jobs := make([]moveJob, 0, len(plan.Items))
	seenDst := map[string]bool{}
	var total int64
	for _, item := range plan.Items {
		src := strings.TrimSpace(item.Src)
		dst := strings.TrimSpace(item.Dst)
		if src == "" || dst == "" {
			return errors.New(i18n.T("移动清单包含空路径"))
		}
		if !samePath(dirPath(dst), target) {
			return fmt.Errorf(i18n.T("目标路径不在独立目录内：%s"), dst)
		}
		key := normPathKey(dst)
		if seenDst[key] {
			return fmt.Errorf(i18n.T("移动清单包含重复目标：%s"), dst)
		}
		if err := validateMoveSource(paths, exeDir, home, src, dst); err != nil {
			return err
		}
		if _, err := os.Lstat(src); err != nil {
			return fmt.Errorf(i18n.T("源不存在或无法访问 %s：%w"), src, err)
		}
		if _, err := os.Lstat(dst); err == nil {
			return fmt.Errorf(i18n.T("目标已存在，拒绝覆盖：%s"), dst)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf(i18n.T("无法检查目标 %s：%w"), dst, err)
		}
		if samePath(dst, src) || isWithin(dst, src) {
			return fmt.Errorf(i18n.T("目标不能位于源内：%s -> %s"), src, dst)
		}
		bytes, files, isDir, err := pathStats(src)
		if err != nil {
			return fmt.Errorf(i18n.T("无法扫描源 %s：%w"), src, err)
		}
		switch item.Kind {
		case MoveKindDir:
			if !isDir {
				return fmt.Errorf(i18n.T("清单类型不符（应为目录）：%s"), src)
			}
		case MoveKindFile, MoveKindExe:
			if isDir {
				return fmt.Errorf(i18n.T("清单类型不符（应为文件）：%s"), src)
			}
		}
		jobs = append(jobs, moveJob{
			item:  MoveItem{Src: src, Dst: dst, Kind: item.Kind, Bytes: bytes, Files: files},
			isDir: isDir,
			bytes: bytes,
			files: files,
		})
		seenDst[key] = true
		total += bytes
	}

	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf(i18n.T("创建独立目录 %s 失败：%w"), target, err)
	}
	logPath := joinPath(target, MoveLogFileName)
	pr := &moveProgress{total: total, cb: progress}
	if progress != nil {
		progress(0, total, "")
	}
	moved := make([]moveJob, 0, len(jobs))
	fail := func(cause error) error {
		var rollbackErrs []string
		for i := len(moved) - 1; i >= 0; i-- {
			if err := rollbackMovedJob(moved[i]); err != nil {
				rollbackErrs = append(rollbackErrs, fmt.Sprintf("%s -> %s: %v", moved[i].item.Dst, moved[i].item.Src, err))
			}
		}
		logErr := appendMoveLog(logPath, target, jobs, moved, cause, rollbackErrs, nil)
		msg := cause.Error()
		if len(rollbackErrs) > 0 {
			msg += i18n.T("；回滚失败：") + strings.Join(rollbackErrs, "；")
		}
		if logErr != nil {
			msg += i18n.T("；写入移动日志失败：") + logErr.Error()
		}
		return errors.New(msg)
	}

	for _, job := range jobs {
		if err := copyJobToDst(job.item.Src, job.item.Dst, job.isDir, pr); err != nil {
			_ = removePath(job.item.Dst)
			return fail(fmt.Errorf(i18n.T("复制 %s 失败：%w"), job.item.Src, err))
		}
		// Verify the copy before deleting the source.
		b, f, isDir, err := pathStats(job.item.Dst)
		if err != nil {
			_ = removePath(job.item.Dst)
			return fail(fmt.Errorf(i18n.T("校验 %s 失败：%w"), job.item.Dst, err))
		}
		if isDir != job.isDir || b != job.bytes || f != job.files {
			_ = removePath(job.item.Dst)
			return fail(fmt.Errorf(i18n.T("校验 %s 失败：实际 %d 字节/%d 文件，预期 %d/%d"), job.item.Dst, b, f, job.bytes, job.files))
		}
		moved = append(moved, job)
		if err := removePath(job.item.Src); err != nil {
			return fail(fmt.Errorf(i18n.T("删除源 %s 失败：%w"), job.item.Src, err))
		}
	}

	// Final verification of all destinations before reporting success.
	for _, job := range moved {
		b, f, isDir, err := pathStats(job.item.Dst)
		if err != nil {
			return fail(fmt.Errorf(i18n.T("最终校验 %s 失败：%w"), job.item.Dst, err))
		}
		if isDir != job.isDir || b != job.bytes || f != job.files {
			return fail(fmt.Errorf(i18n.T("最终校验 %s 失败：实际 %d 字节/%d 文件，预期 %d/%d"), job.item.Dst, b, f, job.bytes, job.files))
		}
		if _, err := os.Lstat(job.item.Src); err == nil {
			return fail(fmt.Errorf(i18n.T("最终校验失败：源仍然存在 %s"), job.item.Src))
		} else if !errors.Is(err, os.ErrNotExist) {
			return fail(fmt.Errorf(i18n.T("最终校验无法检查源 %s：%w"), job.item.Src, err))
		}
	}

	// Best-effort nv-profile check with the injected independent environment.
	// This never runs bare and never elevates privileges.
	newPaths := independentPathsAfterMove(paths, target)
	for _, job := range moved {
		if job.item.Kind == MoveKindExe || strings.EqualFold(basePath(job.item.Dst), DarnerExeName) {
			newPaths.DarnerExe = job.item.Dst
			newPaths.DarnerDir = dirPath(job.item.Dst)
			break
		}
	}
	notes := nvProfileCheck(newPaths)
	// Best-effort fallback: if the launcher config already describes this
	// installation, point it at the independent directory now. The UI contract
	// also stores config itself after ExecuteMove returns; doing it here keeps
	// the app consistent even if the caller only reloads.
	if cfgErr := updateLauncherConfigAfterMove(paths, target, newPaths.DarnerExe); cfgErr != nil {
		notes = append(notes, fmt.Sprintf(i18n.T("启动器配置未能自动更新（%v）；请由界面保存 independent_dir=%s。"), cfgErr, target))
	} else if cfgNote := launcherConfigUpdatedNote(paths, target); cfgNote != "" {
		notes = append(notes, cfgNote)
	}
	if err := appendMoveLog(logPath, target, jobs, moved, nil, nil, notes); err != nil {
		return fmt.Errorf(i18n.T("移动已完成，但写入移动日志失败：%w"), err)
	}
	if progress != nil {
		progress(total, total, pr.lastCurrent)
	}
	return nil
}

// VerifyMove checks a completed move plan (destination presence and byte/file
// counts, sources gone) and returns notes from a safe nv-profile status check.
// Any darner.exe invocation uses LaunchEnv for the independent directory and
// is never bare; nv-profile mismatch/privilege issues are only reported with
// an administrator hint, never fixed automatically.
func VerifyMove(paths Paths, plan MovePlan) ([]string, error) {
	target := cleanMovePath(plan.TargetDir)
	if target == "" {
		return nil, errors.New(i18n.T("未指定独立目录"))
	}
	var notes []string
	var problems []string
	for _, item := range plan.Items {
		if strings.TrimSpace(item.Dst) == "" {
			problems = append(problems, i18n.T("清单项缺少目标路径"))
			continue
		}
		if _, err := os.Lstat(item.Dst); err != nil {
			problems = append(problems, fmt.Sprintf(i18n.T("目标缺失：%s（%v）"), item.Dst, err))
			continue
		}
		b, f, isDir, err := pathStats(item.Dst)
		if err != nil {
			problems = append(problems, fmt.Sprintf(i18n.T("无法检查目标 %s：%v"), item.Dst, err))
			continue
		}
		switch item.Kind {
		case MoveKindDir:
			if !isDir {
				problems = append(problems, fmt.Sprintf(i18n.T("目标类型不符（应为目录）：%s"), item.Dst))
			}
		case MoveKindFile, MoveKindExe:
			if isDir {
				problems = append(problems, fmt.Sprintf(i18n.T("目标类型不符（应为文件）：%s"), item.Dst))
			}
		}
		if item.Bytes != 0 || item.Files != 0 {
			if b != item.Bytes || f != item.Files {
				problems = append(problems, fmt.Sprintf(i18n.T("目标大小/文件数不符：%s（实际 %d 字节/%d 文件，预期 %d/%d）"), item.Dst, b, f, item.Bytes, item.Files))
			}
		}
		if item.Src != "" {
			if _, err := os.Lstat(item.Src); err == nil {
				problems = append(problems, fmt.Sprintf(i18n.T("源仍然存在：%s"), item.Src))
			} else if !errors.Is(err, os.ErrNotExist) {
				problems = append(problems, fmt.Sprintf(i18n.T("无法检查源 %s：%v"), item.Src, err))
			}
		}
	}
	newPaths := independentPathsAfterMove(paths, target)
	for _, item := range plan.Items {
		if strings.TrimSpace(item.Dst) != "" && (item.Kind == MoveKindExe || strings.EqualFold(basePath(item.Dst), DarnerExeName)) {
			newPaths.DarnerExe = item.Dst
			newPaths.DarnerDir = dirPath(item.Dst)
			break
		}
	}
	notes = append(notes, nvProfileCheck(newPaths)...)
	if len(problems) > 0 {
		return notes, errors.New(strings.Join(problems, "；"))
	}
	return notes, nil
}

// updateLauncherConfigAfterMove updates %LOCALAPPDATA%\darner-dina\config.json
// when it already describes the installation being moved. It is a best-effort
// fallback; the UI may also save the same fields itself.
func updateLauncherConfigAfterMove(paths Paths, target, exeDst string) error {
	env := paths.Env
	if env == nil {
		env = SystemEnv()
	}
	cfg, _, exists, err := LoadConfig(env, "")
	if err != nil || !exists {
		return err
	}
	match := false
	if strings.TrimSpace(cfg.IndependentDir) != "" && strings.TrimSpace(paths.DarnerDir) != "" && samePath(cfg.IndependentDir, paths.DarnerDir) {
		match = true
	}
	if strings.TrimSpace(cfg.DarnerExe) != "" && strings.TrimSpace(paths.DarnerExe) != "" && samePath(cfg.DarnerExe, paths.DarnerExe) {
		match = true
	}
	if !match {
		return nil
	}
	cfg.IndependentDir = target
	if strings.TrimSpace(exeDst) != "" {
		cfg.DarnerExe = exeDst
	} else {
		cfg.DarnerExe = joinPath(target, DarnerExeName)
	}
	cfg.DataDir = ""
	cfg.CacheDir = ""
	if strings.TrimSpace(cfg.GameDir) == "" && strings.TrimSpace(paths.GameDir) != "" {
		cfg.GameDir = paths.GameDir
	}
	_, err = SaveConfig(env, "", cfg)
	return err
}

func launcherConfigUpdatedNote(paths Paths, target string) string {
	env := paths.Env
	if env == nil {
		env = SystemEnv()
	}
	cfg, _, exists, err := LoadConfig(env, "")
	if err != nil || !exists {
		return ""
	}
	if strings.TrimSpace(cfg.IndependentDir) != "" && samePath(cfg.IndependentDir, target) {
		return i18n.T("启动器配置已指向独立目录：") + target
	}
	return ""
}

func independentPathsAfterMove(paths Paths, target string) Paths {
	p := paths
	p.IndependentDir = target
	p.DarnerDir = target
	p.DarnerExe = joinPath(target, DarnerExeName)
	p.Home = target
	p.DataDir = joinPath(target, "data")
	p.CacheDir = joinPath(target, CacheInHomeName)
	if p.GameDir != "" {
		p.GameExe = joinPath(p.GameDir, GameExeName)
	}
	return p
}

// moveKindFor maps a candidate to the semantic Kind used by the UI
// (darner/data/cache-next/logs/mods/...), falling back to the entry name.
func moveKindFor(name string, isDir, isExe bool) string {
	if isExe {
		return MoveKindExe
	}
	trimmed := strings.TrimSpace(name)
	switch strings.ToLower(trimmed) {
	case "data":
		return "data"
	case "cache-next":
		return "cache-next"
	case "logs":
		return "logs"
	case "mods":
		return "mods"
	case "saves":
		return "saves"
	case "controls.ini":
		return "controls"
	case "settings.ini", "menu_style.ini", "dlss5.ini":
		return "settings"
	}
	if trimmed != "" {
		return trimmed
	}
	if isDir {
		return MoveKindDir
	}
	return MoveKindFile
}

func cleanMovePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

// validateMoveTarget checks that targetDir is a usable destination that does
// not live inside any source folder and is not a file.
func validateMoveTarget(paths Paths, target string) (string, error) {
	target = cleanMovePath(target)
	if target == "" {
		return "", errors.New(i18n.T("未选择独立目录"))
	}
	exeDir := strings.TrimSpace(paths.DarnerDir)
	if exeDir == "" && strings.TrimSpace(paths.DarnerExe) != "" {
		exeDir = dirPath(paths.DarnerExe)
	}
	for _, root := range []string{exeDir, strings.TrimSpace(paths.Home), strings.TrimSpace(paths.GameDir)} {
		if root != "" && isWithin(target, root) {
			return "", fmt.Errorf(i18n.T("目标目录不能位于源目录内：%s"), root)
		}
	}
	if st, err := os.Stat(target); err == nil {
		if !st.IsDir() {
			return "", fmt.Errorf(i18n.T("目标路径不是目录：%s"), target)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf(i18n.T("无法访问目标目录 %s：%w"), target, err)
	}
	return target, nil
}

// validateMoveSource enforces that ExecuteMove only touches recognized Darner
// files (exe, whitelisted exe-side entries, HOME contents) and never game body
// files, even if a caller hand-builds a plan.
func validateMoveSource(paths Paths, exeDir, home, src, dst string) error {
	src = cleanMovePath(src)
	dst = cleanMovePath(dst)
	if strings.TrimSpace(paths.GameExe) != "" && samePath(src, paths.GameExe) {
		return fmt.Errorf(i18n.T("拒绝移动游戏本体文件：%s"), src)
	}
	if strings.TrimSpace(paths.GameDir) != "" && samePath(src, paths.GameDir) {
		return fmt.Errorf(i18n.T("拒绝移动游戏目录：%s"), src)
	}
	if strings.TrimSpace(paths.DarnerExe) != "" && samePath(src, paths.DarnerExe) {
		if !strings.EqualFold(basePath(dst), DarnerExeName) {
			return fmt.Errorf(i18n.T("Darner 本体必须改名为 %s：%s"), DarnerExeName, dst)
		}
		return nil
	}
	if exeDir != "" && samePath(dirPath(src), exeDir) {
		lower := strings.ToLower(basePath(src))
		if exeSideDirs[lower] || exeSideFiles[lower] {
			return nil
		}
		return fmt.Errorf(i18n.T("拒绝移动未识别的 exe 旁文件（可能属于游戏本体）：%s"), src)
	}
	if home != "" && samePath(dirPath(src), home) {
		if strings.EqualFold(basePath(src), FoldersFile) {
			return fmt.Errorf(i18n.T("拒绝移动 %s：Darner 固定从 %%LOCALAPPDATA%%\\darner\\%s 读取"), FoldersFile, FoldersFile)
		}
		return nil
	}
	return fmt.Errorf(i18n.T("拒绝移动未识别的文件（可能属于游戏本体）：%s"), src)
}

// pathStats returns total bytes, file count and whether p is a directory.
// Symlinks are counted as one file and not followed.
func pathStats(p string) (bytes int64, files int, isDir bool, err error) {
	info, err := os.Lstat(p)
	if err != nil {
		return 0, 0, false, err
	}
	if !info.IsDir() {
		return info.Size(), 1, false, nil
	}
	err = filepath.WalkDir(p, func(_ string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		fi, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		bytes += fi.Size()
		files++
		return nil
	})
	if err != nil {
		return 0, 0, true, err
	}
	return bytes, files, true, nil
}

type moveProgress struct {
	done        int64
	total       int64
	lastCurrent string
	cb          func(done, total int64, current string)
}

func (p *moveProgress) add(n int64, current string) {
	if p == nil {
		return
	}
	p.done += n
	if current != "" {
		p.lastCurrent = current
	}
	if p.cb != nil {
		p.cb(p.done, p.total, current)
	}
}

func copyJobToDst(src, dst string, isDir bool, pr *moveProgress) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !isDir {
		if info.Mode()&os.ModeSymlink != 0 {
			return copySymlink(src, dst, pr)
		}
		return moveCopyFile(src, dst, pr)
	}
	return copyDirContents(src, dst, pr, moveCopyFile)
}

func copyDirContents(src, dst string, pr *moveProgress, copyFile func(string, string, *moveProgress) error) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := dst
		if rel != "." {
			target = filepath.Join(dst, rel)
		}
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return copySymlink(path, target, pr)
		}
		return copyFile(path, target, pr)
	})
}

func copySymlink(src, dst string, pr *moveProgress) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	link, err := os.Readlink(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dirPath(dst), 0o755); err != nil {
		return err
	}
	if err := os.Symlink(link, dst); err != nil {
		return err
	}
	if pr != nil {
		pr.add(info.Size(), src)
	}
	return nil
}

func copyFileWithProgress(src, dst string, pr *moveProgress) (retErr error) {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dirPath(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode().Perm())
	if err != nil {
		return err
	}
	closed := false
	defer func() {
		if !closed {
			if cerr := out.Close(); retErr == nil && cerr != nil {
				retErr = cerr
			}
		}
	}()
	if pr != nil {
		pr.cbMaybe(pr.done, pr.total, src)
	}
	buf := make([]byte, 1024*1024)
	for {
		nr, rerr := in.Read(buf)
		if nr > 0 {
			nw, werr := out.Write(buf[:nr])
			if nw > 0 && pr != nil {
				pr.add(int64(nw), src)
			}
			if werr != nil {
				return werr
			}
			if nw != nr {
				return io.ErrShortWrite
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return rerr
		}
	}
	closed = true
	if err := out.Close(); err != nil {
		return err
	}
	st, err := os.Stat(dst)
	if err != nil {
		return err
	}
	if st.Size() != info.Size() {
		return fmt.Errorf(i18n.T("复制后大小不符：%s 为 %d 字节，源为 %d 字节"), dst, st.Size(), info.Size())
	}
	_ = os.Chtimes(dst, info.ModTime(), info.ModTime())
	return nil
}

func (p *moveProgress) cbMaybe(done, total int64, current string) {
	if p != nil && p.cb != nil {
		p.cb(done, total, current)
	}
}

func removePath(p string) error {
	info, err := os.Lstat(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		return os.RemoveAll(p)
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func rollbackMovedJob(job moveJob) error {
	return rollbackJob(job.item.Src, job.item.Dst, job.isDir, job.bytes, job.files)
}

func rollbackJob(src, dst string, isDir bool, bytes int64, files int) error {
	if _, err := os.Lstat(dst); err != nil {
		return fmt.Errorf(i18n.T("目标不存在，无法回滚：%w"), err)
	}
	if _, err := os.Lstat(src); err == nil {
		if err := removePath(src); err != nil {
			return fmt.Errorf(i18n.T("清理源残留失败：%w"), err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(dirPath(src), 0o755); err != nil {
		return err
	}
	if isDir {
		if err := copyDirContents(dst, src, nil, copyFileWithProgress); err != nil {
			return err
		}
	} else {
		info, err := os.Lstat(dst)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if err := copySymlink(dst, src, nil); err != nil {
				return err
			}
		} else if err := copyFileWithProgress(dst, src, nil); err != nil {
			return err
		}
	}
	b, f, _, err := pathStats(src)
	if err != nil {
		return err
	}
	if b != bytes || f != files {
		return fmt.Errorf(i18n.T("回滚后大小不符：%d 字节/%d 文件，预期 %d/%d"), b, f, bytes, files)
	}
	if err := removePath(dst); err != nil {
		return fmt.Errorf(i18n.T("删除目标失败：%w"), err)
	}
	return nil
}

func appendMoveLog(logPath, target string, jobs, moved []moveJob, failure error, rollbackErrs, notes []string) error {
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	var b strings.Builder
	status := "SUCCESS"
	if failure != nil {
		status = "FAILED"
	}
	fmt.Fprintf(&b, "===== %s independent move %s =====\n", time.Now().Format(time.RFC3339), status)
	fmt.Fprintf(&b, "target: %s\n", target)
	movedSet := map[string]bool{}
	for _, j := range moved {
		movedSet[normPathKey(j.item.Dst)] = true
	}
	for _, j := range jobs {
		mark := "PENDING"
		if movedSet[normPathKey(j.item.Dst)] {
			mark = "MOVED"
		}
		fmt.Fprintf(&b, "[%s] %s -> %s (%d bytes, %d files)\n", mark, j.item.Src, j.item.Dst, j.bytes, j.files)
	}
	if failure != nil {
		fmt.Fprintf(&b, "error: %s\n", failure.Error())
		if len(rollbackErrs) == 0 {
			fmt.Fprintln(&b, "rollback: all moved items restored")
		}
		for _, e := range rollbackErrs {
			fmt.Fprintf(&b, "rollback-error: %s\n", e)
		}
	}
	for _, n := range notes {
		fmt.Fprintf(&b, "note: %s\n", n)
	}
	b.WriteString("\n")
	_, err = f.WriteString(b.String())
	return err
}

// nvProfileCheck runs the read-only `darner.exe nv-profile` status command
// with LaunchEnv for an independent installation. It never runs bare (which
// would rewrite shader-replace under the C: default home) and never runs --mb
// or elevates privileges; mismatch/privilege output is returned as a hint.
func nvProfileCheck(paths Paths) []string {
	if strings.TrimSpace(paths.IndependentDir) == "" {
		return []string{i18n.T("nv-profile 校验跳过：未处于独立目录模式（不裸跑 darner.exe）。")}
	}
	exe := strings.TrimSpace(paths.DarnerExe)
	if exe == "" {
		exe = joinPath(paths.IndependentDir, DarnerExeName)
	}
	if !fileExists(exe) {
		return []string{fmt.Sprintf(i18n.T("nv-profile 校验跳过：未找到 %s"), exe)}
	}
	timeout := nvProfileCheckTimeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, ToolNVProfile)
	cmd.Dir = dirPath(exe)
	cmd.Env = LaunchEnv(paths)
	hideCommandWindow(cmd)
	out, err := cmd.CombinedOutput()
	text := string(out)
	var notes []string
	if hint := nvProfileHint(text); hint != "" {
		notes = append(notes, hint)
	}
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			notes = append(notes, i18n.T("nv-profile 状态检查超时（已带独立目录环境变量，不影响文件移动）。"))
		} else {
			notes = append(notes, fmt.Sprintf(i18n.T("nv-profile 状态检查未能完成（%v；已带独立目录环境变量，不影响文件移动）。"), err))
		}
	} else if len(notes) == 0 {
		notes = append(notes, i18n.T("nv-profile 状态检查已完成（只读，已带独立目录环境变量）。"))
	}
	return notes
}
