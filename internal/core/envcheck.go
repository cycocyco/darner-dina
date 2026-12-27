package core

import (
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"os"
	"path/filepath"
)

// DLSS5 runtime name and required exact size (neural.rs: LIBRARY, 276_162_560).
const (
	DLSS5RuntimeName = "nvngx_dlssnr.dll"
	DLSS5RuntimeSize = int64(276162560)
)

// CheckStatus is the green/yellow/red dot of an environment check row.
type CheckStatus int

const (
	CheckOK CheckStatus = iota
	CheckWarn
	CheckBad
)

// CheckItem is one row of the overview environment check card.
type CheckItem struct {
	Key        string
	Title      string
	Detail     string
	Status     CheckStatus
	StatusText string
}

// EnvCheckResult summarizes the check card.
type EnvCheckResult struct {
	Items    []CheckItem
	Warnings int // yellow + red
	Bad      int // red
}

// EnvCheck builds the environment checks shared by the onboarding guide and
// the overview page. It only reads the filesystem.
func EnvCheck(p Paths, env Env) EnvCheckResult {
	if env == nil {
		env = p.Env
	}
	if env == nil {
		env = SystemEnv()
	}
	var res EnvCheckResult
	add := func(it CheckItem) {
		res.Items = append(res.Items, it)
		if it.Status != CheckOK {
			res.Warnings++
		}
		if it.Status == CheckBad {
			res.Bad++
		}
	}

	// 1. darner.exe
	darnerOK := fileExists(p.DarnerExe)
	if darnerOK {
		add(CheckItem{Key: "darner", Title: i18n.T("Darner 本体"), Detail: p.DarnerExe, Status: CheckOK, StatusText: i18n.T("已找到")})
	} else {
		add(CheckItem{Key: "darner", Title: i18n.T("Darner 本体"), Detail: i18n.T("未定位 darner.exe"), Status: CheckBad, StatusText: i18n.T("未定位")})
	}

	// 2. game executable
	gameOK := fileExists(p.GameExe)
	if gameOK {
		add(CheckItem{Key: "game", Title: i18n.T("游戏目录"), Detail: p.GameExe, Status: CheckOK, StatusText: i18n.T("已找到")})
	} else {
		detail := i18n.T("未找到 game_scarlett_master.exe")
		if p.GameDir != "" {
			detail = joinPath(p.GameDir, GameExeName) + i18n.T("（未找到）")
		}
		add(CheckItem{Key: "game", Title: i18n.T("游戏目录"), Detail: detail, Status: CheckBad, StatusText: i18n.T("未找到")})
	}

	// 3. settings.ini
	settingsPath := p.SettingsFile
	if settingsPath == "" {
		add(CheckItem{Key: "settings", Title: i18n.T("设置文件"), Detail: i18n.T("未定位数据目录"), Status: CheckBad, StatusText: i18n.T("未定位")})
	} else if fileExists(settingsPath) {
		if writableFile(settingsPath) {
			add(CheckItem{Key: "settings", Title: i18n.T("设置文件"), Detail: settingsPath, Status: CheckOK, StatusText: i18n.T("可读写")})
		} else {
			add(CheckItem{Key: "settings", Title: i18n.T("设置文件"), Detail: settingsPath, Status: CheckBad, StatusText: i18n.T("不可写")})
		}
	} else {
		detail := settingsPath
		if p.Title.Fallback {
			detail += i18n.T("（TitleID 回退 7952987A）")
		}
		add(CheckItem{Key: "settings", Title: i18n.T("设置文件"), Detail: detail, Status: CheckWarn, StatusText: i18n.T("未生成")})
	}

	// 4. nvngx_dlssnr.dll beside darner.exe or in dlss5-compat\} (276,162,560
	// bytes exactly).
	dlssDir := p.DarnerDir
	dlss5Status := CheckWarn
	dlss5Text := i18n.T("未找到")
	dlss5Detail := i18n.T("nvngx_dlssnr.dll 未找到（需放在 darner.exe 同目录或 dlss5-compat\\，276,162,560 字节）")
	if dlssDir != "" {
		for _, rel := range []string{DLSS5RuntimeName, joinPath("dlss5-compat", DLSS5RuntimeName)} {
			candidate := joinPath(dlssDir, rel)
			if size, ok := fileSize(candidate); ok {
				if size == DLSS5RuntimeSize {
					dlss5Status = CheckOK
					dlss5Text = i18n.T("已找到")
					dlss5Detail = fmt.Sprintf(i18n.T("%s（%d 字节）"), candidate, size)
				} else {
					dlss5Status = CheckBad
					dlss5Text = i18n.T("大小不符")
					dlss5Detail = fmt.Sprintf(i18n.T("%s（实际 %d 字节，应为 %d）"), candidate, size, DLSS5RuntimeSize)
				}
				break
			}
		}
	}
	add(CheckItem{Key: "dlss5nr", Title: i18n.T("DLSS 5 神经渲染文件"), Detail: dlss5Detail, Status: dlss5Status, StatusText: dlss5Text})

	// 5. D3D12\D3D12Core.dll (Agility SDK runtime beside darner.exe).
	d3dOK := false
	d3dPath := ""
	if p.DarnerDir != "" {
		d3dPath = joinPath(p.DarnerDir, "D3D12", "D3D12Core.dll")
		d3dOK = fileExists(d3dPath)
	}
	if d3dOK {
		add(CheckItem{Key: "d3d12", Title: i18n.T("D3D12 运行时"), Detail: d3dPath, Status: CheckOK, StatusText: i18n.T("已找到")})
	} else {
		detail := i18n.T("D3D12\\D3D12Core.dll 未找到（使用系统 D3D12，DLSS 5 需要）")
		if d3dPath != "" {
			detail = d3dPath + i18n.T("（未找到）")
		}
		add(CheckItem{Key: "d3d12", Title: i18n.T("D3D12 运行时"), Detail: detail, Status: CheckWarn, StatusText: i18n.T("未找到")})
	}

	// 6. DLSS and FSR directories: DARNER_DLSS_PATH/DARNER_FSR_PATH, else
	// nvidia-sdk/amd-fidelityfx downloads, else darner's dlss\ / fsr\.
	dlssFound, dlssWhere := resolveSDKDirOverride(p.DLSSDirOverride, env, p.DarnerDir, "DARNER_DLSS_PATH", "dlss", "nvidia-sdk")
	fsrFound, fsrWhere := resolveSDKDirOverride(p.FSRDirOverride, env, p.DarnerDir, "DARNER_FSR_PATH", "fsr", "amd-fidelityfx")
	dlssDetail := func(found bool, where, label string) string {
		if found {
			return label + "：" + where
		}
		return label + i18n.T("：未找到")
	}
	detail := dlssDetail(dlssFound, dlssWhere, "DLSS") + "；" + dlssDetail(fsrFound, fsrWhere, "FSR")
	status := CheckWarn
	text := i18n.T("未找到")
	switch {
	case dlssFound && fsrFound:
		status, text = CheckOK, i18n.T("已找到")
	case dlssFound || fsrFound:
		status, text = CheckWarn, i18n.T("部分找到")
	}
	add(CheckItem{Key: "dlssfsr", Title: i18n.T("DLSS 与 FSR 目录"), Detail: detail, Status: status, StatusText: text})

	return res
}

// resolveSDKDirOverride applies the user-selected SDK folder first; a
// stale selection (folder moved/deleted) falls back to automatic
// discovery so the status row shows what Darner will actually use.
func resolveSDKDirOverride(override string, env Env, darnerDir, envVar, beside, downloaded string) (bool, string) {
	if override != "" && dirExists(override) {
		return true, override
	}
	return resolveSDKDir(env, darnerDir, envVar, beside, downloaded)
}

// resolveSDKDir mirrors the runtime table: explicit env path, else a
// downloaded SDK folder (nvidia-sdk / amd-fidelityfx), else dlss\/fsr\ beside
// darner.exe.
func resolveSDKDir(env Env, darnerDir, envVar, beside, downloaded string) (bool, string) {
	if v := envPathValue(env, envVar); v != "" {
		return dirExists(v), v
	}
	if darnerDir == "" {
		return false, ""
	}
	// The download folder contains the DLLs in a nested layout; a "dlss" or
	// "fsr" subfolder under it is also accepted.
	for _, cand := range []string{
		joinPath(darnerDir, downloaded, beside),
		joinPath(darnerDir, downloaded),
		joinPath(darnerDir, beside),
	} {
		if dirExists(cand) {
			return true, cand
		}
	}
	return false, joinPath(darnerDir, beside)
}

func writableFile(path string) bool {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// ResolveRuntimeDirs returns the DLSS, FSR and D3D12 locations Darner reads
// (README runtime table, neural.rs).
type RuntimeDirs struct {
	DLSSDir   string
	FSRDir    string
	D3D12Core string
}

func ResolveRuntimeDirs(darnerExe string, env Env) RuntimeDirs {
	dir := ""
	if darnerExe != "" {
		dir = filepath.Dir(darnerExe)
	}
	if env == nil {
		env = SystemEnv()
	}
	dlss := envPathValue(env, "DARNER_DLSS_PATH")
	if dlss == "" && dir != "" {
		dlss = joinPath(dir, "dlss")
	}
	fsr := envPathValue(env, "DARNER_FSR_PATH")
	if fsr == "" && dir != "" {
		fsr = joinPath(dir, "fsr")
	}
	d3d12 := ""
	if dir != "" {
		d3d12 = joinPath(dir, "D3D12", "D3D12Core.dll")
	}
	return RuntimeDirs{DLSSDir: dlss, FSRDir: fsr, D3D12Core: d3d12}
}
