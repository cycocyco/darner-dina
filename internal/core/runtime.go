package core

import (
	"archive/zip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	pathpkg "path"
	"strings"
	"time"
)

// Runtime IDs and versions, aligned with Darner's runtime files
// (apps/darner/src/sdk_offer.rs, sdk_offer/portable_fetch.rs,
// crates/darner-gpu/src/fetched.rs, apps/darner/src/agility.rs).
const (
	RuntimeNvidia  = "nvidia-streamline"
	RuntimeAMD     = "amd-fidelityfx"
	RuntimeDLSS5   = "dlss5-neural"
	RuntimeXeSS    = "xess"
	RuntimeAgility = "agility-sdk"

	runtimeNvidiaVersion  = "v2.14.16"
	runtimeAMDVersion     = "v2.4.0"
	runtimeXeSSVersion    = "v3.0.2"
	runtimeAgilityVersion = "1.620.2"

	runtimeNvidiaSizeMB  = 120 // size of the extracted files (portable_fetch.rs)
	runtimeAMDSizeMB     = 85  // get-amd-fsr.ps1
	runtimeDLSS5SizeMB   = int(DLSS5RuntimeSize / (1024 * 1024))
	runtimeXeSSSizeMB    = 73 // XeSS_SDK_3.0.2.zip, 76,837,949 bytes
	runtimeAgilitySizeMB = 0

	runtimeUserAgent   = "darner-dina"
	maxZipEntryBytes   = int64(100_000_000)
	runtimeHTTPTimeout = 10 * time.Minute
)

// RuntimeItem is one row of the launcher's runtime panel.
type RuntimeItem struct {
	ID           string
	Name         string
	Desc         string
	Installed    bool
	Version      string
	Path         string
	SizeMB       int
	Downloadable bool
	Note         string
}

type zipEntry struct {
	Name string // entry path inside the archive (forward slashes)
	Dest string // path under the install directory
}

type remoteFile struct {
	Relative string // path appended to the base URL
	Name     string
	SHA256   string
	Limit    int64
}

// Pinned sources. They are variables only so unit tests can point them at an
// httptest server; production code never changes them.
var (
	nvidiaRuntimeURL = "https://github.com/NVIDIA-RTX/Streamline/releases/download/v2.14.16/streamline-sdk-v2.14.16.zip"
	// SHA-256 of the x64 asset published by NVIDIA-RTX (portable_fetch.rs NV_SHA).
	nvidiaRuntimeSHA     = "32041e51db0cab709a271b72a352281b690c2abbd669a827809401a5dd23956b"
	nvidiaRuntimeLimit   = int64(300_000_000)
	nvidiaRuntimeEntries = []zipEntry{
		{Name: "license.txt", Dest: "license.txt"},
		{Name: "bin/x64/sl.interposer.dll", Dest: "bin/x64/sl.interposer.dll"},
		{Name: "bin/x64/sl.common.dll", Dest: "bin/x64/sl.common.dll"},
		{Name: "bin/x64/sl.dlss.dll", Dest: "bin/x64/sl.dlss.dll"},
		{Name: "bin/x64/sl.dlss_g.dll", Dest: "bin/x64/sl.dlss_g.dll"},
		{Name: "bin/x64/sl.reflex.dll", Dest: "bin/x64/sl.reflex.dll"},
		{Name: "bin/x64/sl.pcl.dll", Dest: "bin/x64/sl.pcl.dll"},
		{Name: "bin/x64/nvngx_dlss.dll", Dest: "bin/x64/nvngx_dlss.dll"},
		{Name: "bin/x64/nvngx_dlssg.dll", Dest: "bin/x64/nvngx_dlssg.dll"},
		{Name: "bin/x64/nvngx_dlssd.dll", Dest: "bin/x64/nvngx_dlssd.dll"},
		{Name: "bin/x64/nvngx_dlss.license.txt", Dest: "bin/x64/nvngx_dlss.license.txt"},
		{Name: "bin/x64/reflex.license.txt", Dest: "bin/x64/reflex.license.txt"},
	}

	amdRuntimeBaseURL = "https://raw.githubusercontent.com/GPUOpen-LibrariesAndSDKs/FidelityFX-SDK/v2.4.0/Kits/FidelityFX"
	amdRuntimeFiles   = []remoteFile{
		{
			Relative: "signedbin/amd_fidelityfx_loader_dx12.dll",
			Name:     "amd_fidelityfx_loader_dx12.dll",
			SHA256:   "e2191d3c0828be45eb8affd4e3ec0378f2293adc345b772a7170edcf3b021ecb",
			Limit:    maxZipEntryBytes,
		},
		{
			Relative: "signedbin/amd_fidelityfx_framegeneration_dx12.dll",
			Name:     "amd_fidelityfx_framegeneration_dx12.dll",
			SHA256:   "e6843252f58b0341a0d80f6a20bc0d840643ee95bc48c22cac08745344577bb6",
			Limit:    maxZipEntryBytes,
		},
		{
			Relative: "signedbin/amd_fidelityfx_upscaler_dx12.dll",
			Name:     "amd_fidelityfx_upscaler_dx12.dll",
			SHA256:   "aad4fccccb29084a655f9a4f9f613bd22c8c03fb4a0f8840148cc6543b4ccace",
			Limit:    maxZipEntryBytes,
		},
		{
			Relative: "docs/license.md",
			Name:     "amd-fidelityfx-license.md",
			SHA256:   "32357259b965d6a8001e9e508ba60eda6034027c5923a7d226ffbaff813c2bfb",
			Limit:    maxZipEntryBytes,
		},
	}

	xessRuntimeURL = "https://github.com/intel/xess/releases/download/v3.0.2/XeSS_SDK_3.0.2.zip"
	// SHA-256 of XeSS_SDK_3.0.2.zip, checked against the GitHub release digest.
	xessRuntimeSHA     = "88b8a373f30e33f3558a77a93e634f11b8132fc3047ea1a8edeead32b8471990"
	xessRuntimeLimit   = int64(200_000_000)
	xessRuntimeEntries = []zipEntry{
		{Name: "bin/libxess_fg.dll", Dest: "libxess_fg.dll"},
		{Name: "bin/libxell.dll", Dest: "libxell.dll"},
	}

	// runtimeHTTPClient is built per download so proxy detection sees the
	// proxy state at download time (same auto-detection as updates).
	runtimeHTTPClient = func() *http.Client { return ProxyHTTPClient(runtimeHTTPTimeout) }
)

var (
	nvidiaRuntimeDLLs = []string{
		"sl.interposer.dll",
		"sl.common.dll",
		"sl.dlss.dll",
		"sl.dlss_g.dll",
		"sl.reflex.dll",
		"sl.pcl.dll",
		"nvngx_dlss.dll",
		"nvngx_dlssg.dll",
		"nvngx_dlssd.dll",
	}
	amdRuntimeDLLs = []string{
		"amd_fidelityfx_loader_dx12.dll",
		"amd_fidelityfx_framegeneration_dx12.dll",
		"amd_fidelityfx_upscaler_dx12.dll",
	}
	xessRuntimeDLLs = []string{
		"libxess_fg.dll",
		"libxell.dll",
	}
)

// ListRuntimes detects the runtime files Darner uses. It only reads the
// filesystem and returns the five rows in a stable order.
func ListRuntimes(paths Paths) []RuntimeItem {
	home := paths.Home
	exeDir := exeDirOf(paths)
	items := make([]RuntimeItem, 0, 5)

	// The FULL package carries these folders beside darner.exe, while
	// `darner get-dlss` / `darner get-fsr` download into Home. Detect both
	// layouts plus Darner's separated dlss\ + streamline\ layout; downloads
	// keep targeting Home.
	nvidiaLookup := lookupRuntimeDir(
		exeDir, home, nvidiaRuntimeDLLs, "nvidia-sdk", "Streamline", "bin", "x64",
	)
	nvidiaPath, nvidiaInstalled := nvidiaLookup.path, nvidiaLookup.installed
	nvidiaNote := "NVIDIA 官方文件（Streamline + DLSS / 帧生成 / 光线重建），从 NVIDIA-RTX/Streamline GitHub 发布下载并校验 SHA-256；启动器不打包。"
	if home == "" && exeDir == "" {
		nvidiaNote = "未定位 Darner 文件夹（LOCALAPPDATA 或 DARNER_HOME），无法检测或下载。"
	} else if home == "" {
		nvidiaNote = "未定位 Darner 文件夹（LOCALAPPDATA 或 DARNER_HOME），只能检测 darner.exe 旁的 nvidia-sdk 与 dlss\\ + streamline\\ 布局，无法下载。"
	}
	if !nvidiaInstalled && nvidiaLookup.partial && len(nvidiaLookup.missing) > 0 {
		nvidiaNote += " 缺少：" + strings.Join(nvidiaLookup.missing, "、") + "（检测 nvidia-sdk\\Streamline\\bin\\x64 与 darner.exe 旁 dlss\\ + streamline\\ 布局）。"
	}
	items = append(items, RuntimeItem{
		ID:           RuntimeNvidia,
		Name:         "NVIDIA Streamline / DLSS",
		Desc:         "Streamline 与 DLSS 超分 / 帧生成 / 光线重建 DLL（sl.*.dll、nvngx_dlss/g/d.dll）",
		Installed:    nvidiaInstalled,
		Version:      runtimeNvidiaVersion,
		Path:         nvidiaPath,
		SizeMB:       runtimeNvidiaSizeMB,
		Downloadable: true,
		Note:         nvidiaNote,
	})

	amdPath, amdInstalled := findRuntimeDir(exeDir, home, amdRuntimeDLLs, "amd-fidelityfx")
	amdNote := "AMD 官方文件（FSR 超分 / 帧生成 3 个 DLL + 许可），从 GPUOpen FidelityFX-SDK v2.4.0 逐文件下载并校验 SHA-256；启动器不打包。"
	if home == "" && exeDir == "" {
		amdNote = "未定位 Darner 文件夹（LOCALAPPDATA 或 DARNER_HOME），无法检测或下载。"
	} else if home == "" {
		amdNote = "未定位 Darner 文件夹（LOCALAPPDATA 或 DARNER_HOME），只能检测 darner.exe 旁的 amd-fidelityfx，无法下载。"
	}
	items = append(items, RuntimeItem{
		ID:           RuntimeAMD,
		Name:         "AMD FidelityFX FSR",
		Desc:         "FSR 超分与帧生成运行时（3 个 DLL + 许可）",
		Installed:    amdInstalled,
		Version:      runtimeAMDVersion,
		Path:         amdPath,
		SizeMB:       runtimeAMDSizeMB,
		Downloadable: true,
		Note:         amdNote,
	})

	dlss5Path := ""
	dlss5Installed := false
	wrongPath := ""
	wrongSize := int64(0)
	if exeDir != "" {
		candidates := []string{
			joinPath(exeDir, DLSS5RuntimeName),
			joinPath(exeDir, "dlss5-compat", DLSS5RuntimeName),
		}
		for _, candidate := range candidates {
			size, ok := fileSize(candidate)
			if !ok {
				continue
			}
			if size == DLSS5RuntimeSize {
				dlss5Installed = true
				dlss5Path = candidate
				break
			}
			if wrongPath == "" {
				wrongPath = candidate
				wrongSize = size
			}
		}
		if dlss5Path == "" {
			if wrongPath != "" {
				dlss5Path = wrongPath
			} else {
				dlss5Path = candidates[0]
			}
		}
	}
	dlss5Note := fmt.Sprintf("无公开下载源，请自行获取 nvngx_dlssnr.dll 后放入 darner.exe 同目录或 dlss5-compat\\（大小严格为 %d 字节）。", DLSS5RuntimeSize)
	if exeDir != "" {
		dlss5Note = fmt.Sprintf(
			"无公开下载源，请自行获取 nvngx_dlssnr.dll 后放入 %s 或 %s（大小严格为 %d 字节）。",
			joinPath(exeDir, DLSS5RuntimeName),
			joinPath(exeDir, "dlss5-compat", DLSS5RuntimeName),
			DLSS5RuntimeSize,
		)
	}
	if wrongPath != "" && !dlss5Installed {
		dlss5Note = fmt.Sprintf("文件大小不符：%s（实际 %d 字节，应为 %d 字节）。%s", wrongPath, wrongSize, DLSS5RuntimeSize, dlss5Note)
	}
	items = append(items, RuntimeItem{
		ID:           RuntimeDLSS5,
		Name:         "DLSS 5 神经渲染",
		Desc:         "nvngx_dlssnr.dll（DLSS 5 神经渲染模型）",
		Installed:    dlss5Installed,
		Version:      "",
		Path:         dlss5Path,
		SizeMB:       runtimeDLSS5SizeMB,
		Downloadable: false,
		Note:         dlss5Note,
	})

	xessDir := ""
	if exeDir != "" {
		xessDir = joinPath(exeDir, "xess")
	}
	xessInstalled := filesPresent(xessDir, xessRuntimeDLLs)
	xessNote := "Intel 官方 XeSS SDK 帧生成文件（libxess_fg.dll + libxell.dll），从 intel/xess v3.0.2 发布下载并校验 SHA-256；启动器不打包。"
	if exeDir == "" {
		xessNote = "未定位 darner.exe 目录，无法检测或下载；文件应放在 darner.exe 同级的 xess\\ 目录。"
	}
	items = append(items, RuntimeItem{
		ID:           RuntimeXeSS,
		Name:         "Intel XeSS 帧生成",
		Desc:         "libxess_fg.dll + libxell.dll（XeSS 帧生成，放在 xess\\）",
		Installed:    xessInstalled,
		Version:      runtimeXeSSVersion,
		Path:         xessDir,
		SizeMB:       runtimeXeSSSizeMB,
		Downloadable: true,
		Note:         xessNote,
	})

	var agilityCandidates []string
	if exeDir != "" {
		agilityCandidates = append(agilityCandidates, joinPath(exeDir, "D3D12", "D3D12Core.dll"))
	}
	if paths.GameDir != "" {
		agilityCandidates = append(agilityCandidates, joinPath(paths.GameDir, "D3D12", "D3D12Core.dll"))
	}
	agilityPath := ""
	agilityInstalled := false
	for _, candidate := range agilityCandidates {
		if fileExists(candidate) {
			agilityInstalled = true
			agilityPath = candidate
			break
		}
	}
	if agilityPath == "" && len(agilityCandidates) > 0 {
		agilityPath = agilityCandidates[0]
	}
	agilityNote := "Microsoft Agility SDK 运行时；启动器只检测不下载。可由 Darner 自带或从 Microsoft.Direct3D.D3D12 1.620.2 NuGet 包取 D3D12\\D3D12Core.dll 放到 darner.exe 旁。"
	if len(agilityCandidates) == 0 {
		agilityNote = "未定位 darner.exe 或游戏目录，无法检测。Microsoft Agility SDK 运行时；启动器只检测不下载。"
	}
	items = append(items, RuntimeItem{
		ID:           RuntimeAgility,
		Name:         "Agility SDK (D3D12)",
		Desc:         "D3D12\\D3D12Core.dll（Microsoft Agility SDK 运行时）",
		Installed:    agilityInstalled,
		Version:      runtimeAgilityVersion,
		Path:         agilityPath,
		SizeMB:       runtimeAgilitySizeMB,
		Downloadable: false,
		Note:         agilityNote,
	})

	return items
}

type runtimeCandidate struct {
	dirs []string // one folder for a normal layout, two for dlss\ + streamline\
	path string   // the location reported when the candidate is complete
}

type runtimeLookup struct {
	path      string
	installed bool
	missing   []string // missing DLLs of the most complete partial candidate
	partial   bool     // some candidate folder or required file exists
}

func isNvidiaLayout(rel []string) bool {
	return len(rel) == 4 &&
		strings.EqualFold(rel[0], "nvidia-sdk") &&
		strings.EqualFold(rel[1], "Streamline") &&
		strings.EqualFold(rel[2], "bin") &&
		strings.EqualFold(rel[3], "x64")
}

// runtimeDirCandidates lists the layouts to try in order. Besides the download
// layout under darner.exe and Home, NVIDIA's runtime also accepts Darner's
// separated layout: Streamline DLLs in <exe>\streamline\ and DLSS models in
// <exe>\dlss\ (either folder may hold both).
func runtimeDirCandidates(exeDir, home string, rel []string) []runtimeCandidate {
	var out []runtimeCandidate
	seen := map[string]bool{}
	add := func(path string, dirs ...string) {
		key := ""
		for _, d := range dirs {
			key += normPathKey(d) + "|"
		}
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, runtimeCandidate{dirs: dirs, path: path})
	}
	for _, base := range []string{exeDir, home} {
		if base == "" {
			continue
		}
		candidate := joinPath(base, rel...)
		add(candidate, candidate)
	}
	if isNvidiaLayout(rel) && exeDir != "" {
		dlss := joinPath(exeDir, "dlss")
		streamline := joinPath(exeDir, "streamline")
		haveDLSS, haveStreamline := dirExists(dlss), dirExists(streamline)
		if haveDLSS {
			add(dlss, dlss)
		}
		if haveStreamline {
			add(streamline, streamline)
		}
		if haveDLSS || haveStreamline {
			// The separated layout has no single folder holding every DLL;
			// report the Darner folder that contains both.
			add(exeDir, dlss, streamline)
		}
	}
	return out
}

func missingFilesInDirs(dirs []string, names []string) []string {
	var missing []string
	for _, name := range names {
		found := false
		for _, dir := range dirs {
			if fileExists(joinPath(dir, name)) {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, name)
		}
	}
	return missing
}

func candidatePartial(c runtimeCandidate, names []string) bool {
	for _, dir := range c.dirs {
		if dirExists(dir) {
			return true
		}
		for _, name := range names {
			if fileExists(joinPath(dir, name)) {
				return true
			}
		}
	}
	return false
}

// lookupRuntimeDir looks for a runtime under darner.exe's directory and then
// under Home, also trying the separated dlss\ + streamline\ layout for NVIDIA's
// runtime. A layout counts only when every DLL in names is present; the
// returned path is the actual installed location in that case. When none is
// complete, path is the Home location (the download target), or the beside-exe
// location when Home is unknown, and missing/partial describe the closest
// candidate so callers can name the missing DLLs.
func lookupRuntimeDir(exeDir, home string, names []string, rel ...string) runtimeLookup {
	var best runtimeLookup
	haveBest := false
	for _, candidate := range runtimeDirCandidates(exeDir, home, rel) {
		missing := missingFilesInDirs(candidate.dirs, names)
		if len(missing) == 0 {
			return runtimeLookup{path: candidate.path, installed: true}
		}
		partial := candidatePartial(candidate, names)
		better := !haveBest || (partial && (!best.partial || len(missing) < len(best.missing))) ||
			(!partial && !best.partial && len(missing) < len(best.missing))
		if better {
			best = runtimeLookup{missing: missing, partial: partial}
			haveBest = true
		}
	}
	fallback := ""
	if home != "" {
		fallback = joinPath(home, rel...)
	} else if exeDir != "" {
		fallback = joinPath(exeDir, rel...)
	}
	if haveBest && best.partial {
		best.path = fallback
		return best
	}
	return runtimeLookup{path: fallback}
}

// findRuntimeDir looks for a runtime folder under darner.exe's directory and
// then under Home. A layout counts only when every DLL in names is present; the
// returned path is the actual installed location in that case. When neither is
// complete, it returns the Home location (the download target), or the
// beside-exe location when Home is unknown.
func findRuntimeDir(exeDir, home string, names []string, rel ...string) (string, bool) {
	l := lookupRuntimeDir(exeDir, home, names, rel...)
	return l.path, l.installed
}

func filesPresent(dir string, names []string) bool {
	if dir == "" {
		return false
	}
	for _, name := range names {
		if !fileExists(joinPath(dir, name)) {
			return false
		}
	}
	return true
}

// DownloadRuntime fetches, verifies and installs one runtime from its public
// upstream. progress, when non-nil, receives bytes downloaded and the total
// expected bytes (0 while unknown). A failed download leaves the existing
// install untouched and removes all temporary files.
func DownloadRuntime(paths Paths, id string, progress func(done, total int64)) error {
	switch id {
	case RuntimeNvidia:
		if paths.Home == "" {
			return errors.New("未定位 Darner 文件夹（请先设置 LOCALAPPDATA 或 DARNER_HOME）")
		}
		target := joinPath(paths.Home, "nvidia-sdk", "Streamline")
		return installZipRuntime(target, nvidiaRuntimeURL, nvidiaRuntimeSHA, nvidiaRuntimeEntries, nvidiaRuntimeLimit, progress)
	case RuntimeAMD:
		if paths.Home == "" {
			return errors.New("未定位 Darner 文件夹（请先设置 LOCALAPPDATA 或 DARNER_HOME）")
		}
		target := joinPath(paths.Home, "amd-fidelityfx")
		return installFilesRuntime(target, amdRuntimeBaseURL, amdRuntimeFiles, progress)
	case RuntimeDLSS5:
		exeDir := exeDirOf(paths)
		if exeDir != "" {
			return fmt.Errorf(
				"DLSS 5 神经渲染文件（nvngx_dlssnr.dll）没有公开下载源，请自行获取后放入 %s 或 %s（大小严格为 %d 字节）",
				joinPath(exeDir, DLSS5RuntimeName),
				joinPath(exeDir, "dlss5-compat", DLSS5RuntimeName),
				DLSS5RuntimeSize,
			)
		}
		return fmt.Errorf("DLSS 5 神经渲染文件（nvngx_dlssnr.dll）没有公开下载源，请自行获取后放入 darner.exe 同目录或 dlss5-compat\\（大小严格为 %d 字节）", DLSS5RuntimeSize)
	case RuntimeXeSS:
		exeDir := exeDirOf(paths)
		if exeDir == "" {
			return errors.New("未定位 darner.exe 目录，无法安装 XeSS 运行时")
		}
		target := joinPath(exeDir, "xess")
		return installZipRuntime(target, xessRuntimeURL, xessRuntimeSHA, xessRuntimeEntries, xessRuntimeLimit, progress)
	case RuntimeAgility:
		return errors.New("Agility SDK 运行时只检测不下载：可由 Darner 自带或从 Microsoft.Direct3D.D3D12 1.620.2 NuGet 包取得 D3D12\\D3D12Core.dll 放到 darner.exe 旁")
	default:
		return fmt.Errorf("未知运行时：%s", id)
	}
}

// prepareStage creates a temporary staging directory beside target so the
// final rename stays on one filesystem. cleanup removes it and any parent
// directory this call created; after a successful rename target is non-empty,
// so os.Remove(parent) is harmless.
func prepareStage(target string) (work, payload string, cleanup func(), err error) {
	parent := dirPath(target)
	if parent == "" {
		return "", "", nil, fmt.Errorf("无法确定目标目录：%s", target)
	}
	createdParent := false
	if !dirExists(parent) {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return "", "", nil, fmt.Errorf("创建目录 %s 失败：%w", parent, err)
		}
		createdParent = true
	}
	if st, statErr := os.Lstat(target); statErr == nil && !st.IsDir() {
		return "", "", nil, fmt.Errorf("目标路径 %s 已存在且不是目录", target)
	} else if statErr != nil && !os.IsNotExist(statErr) {
		return "", "", nil, fmt.Errorf("检查目标路径 %s 失败：%w", target, statErr)
	}
	work, err = os.MkdirTemp(parent, ".runtime-stage-")
	if err != nil {
		if createdParent {
			_ = os.Remove(parent)
		}
		return "", "", nil, fmt.Errorf("创建临时目录失败：%w", err)
	}
	payload = joinPath(work, "payload")
	if err := os.MkdirAll(payload, 0o755); err != nil {
		_ = os.RemoveAll(work)
		if createdParent {
			_ = os.Remove(parent)
		}
		return "", "", nil, fmt.Errorf("创建暂存目录失败：%w", err)
	}
	cleanup = func() {
		_ = os.RemoveAll(work)
		if createdParent {
			_ = os.Remove(parent)
		}
	}
	return work, payload, cleanup, nil
}

func installZipRuntime(target, rawURL, expectedSHA string, entries []zipEntry, limit int64, progress func(done, total int64)) error {
	work, payload, cleanup, err := prepareStage(target)
	if err != nil {
		return err
	}
	defer cleanup()

	archive := joinPath(work, "archive.zip")
	if _, err := downloadURLToFile(runtimeHTTPClient(), rawURL, archive, limit, progress); err != nil {
		return fmt.Errorf("下载失败：%w", err)
	}
	if err := verifyFileSHA256(archive, expectedSHA); err != nil {
		return err
	}
	if err := extractZip(archive, entries, payload, maxZipEntryBytes); err != nil {
		return err
	}
	if err := replaceDir(payload, target); err != nil {
		return err
	}
	return nil
}

func installFilesRuntime(target, baseURL string, files []remoteFile, progress func(done, total int64)) error {
	_, payload, cleanup, err := prepareStage(target)
	if err != nil {
		return err
	}
	defer cleanup()

	urls := make([]string, len(files))
	for i, f := range files {
		urls[i] = strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(f.Relative, "/")
	}
	total := probeContentLength(runtimeHTTPClient(), urls)
	var done int64
	for i, f := range files {
		dest, err := safeJoin(payload, f.Name)
		if err != nil {
			return fmt.Errorf("非法文件名 %q：%w", f.Name, err)
		}
		if err := os.MkdirAll(dirPath(dest), 0o755); err != nil {
			return fmt.Errorf("创建下载目录失败：%w", err)
		}
		base := done
		fileDone, err := downloadURLToFile(runtimeHTTPClient(), urls[i], dest, f.Limit, func(fileDone, fileTotal int64) {
			if progress == nil {
				return
			}
			if total > 0 {
				progress(base+fileDone, total)
				return
			}
			reportedTotal := int64(0)
			if fileTotal > 0 {
				reportedTotal = base + fileTotal
			}
			progress(base+fileDone, reportedTotal)
		})
		if err != nil {
			return fmt.Errorf("%s 下载失败：%w", f.Name, err)
		}
		if err := verifyFileSHA256(dest, f.SHA256); err != nil {
			return fmt.Errorf("%s：%w", f.Name, err)
		}
		done += fileDone
	}
	if progress != nil {
		if total <= 0 || total != done {
			total = done
		}
		progress(done, total)
	}
	if err := replaceDir(payload, target); err != nil {
		return err
	}
	return nil
}

func probeContentLength(client *http.Client, urls []string) int64 {
	var total int64
	for _, rawURL := range urls {
		req, err := http.NewRequest(http.MethodHead, rawURL, nil)
		if err != nil {
			return 0
		}
		req.Header.Set("User-Agent", runtimeUserAgent)
		resp, err := client.Do(req)
		if err != nil {
			return 0
		}
		size := resp.ContentLength
		status := resp.StatusCode
		_ = resp.Body.Close()
		if status != http.StatusOK || size <= 0 {
			return 0
		}
		total += size
	}
	return total
}

// downloadURLToFile streams rawURL into dest and reports bytes as they arrive.
func downloadURLToFile(client *http.Client, rawURL, dest string, limit int64, progress func(done, total int64)) (done int64, retErr error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return 0, fmt.Errorf("创建下载请求失败：%w", err)
	}
	req.Header.Set("User-Agent", runtimeUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("请求 %s 失败：%w", rawURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("下载 %s 失败：HTTP %d", rawURL, resp.StatusCode)
	}
	total := resp.ContentLength
	if total < 0 {
		total = 0
	}
	if limit > 0 && total > limit {
		return 0, fmt.Errorf("下载 %s 超过大小上限（%d > %d 字节）", rawURL, total, limit)
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, fmt.Errorf("创建临时文件失败：%w", err)
	}
	defer func() {
		if closeErr := out.Close(); closeErr != nil && retErr == nil {
			retErr = fmt.Errorf("写入临时文件失败：%w", closeErr)
		}
		if retErr != nil {
			_ = os.Remove(dest)
		}
	}()
	if progress != nil {
		progress(0, total)
	}
	buf := make([]byte, 32*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if limit > 0 && done+int64(n) > limit {
				return done, fmt.Errorf("下载 %s 超过大小上限（%d 字节）", rawURL, limit)
			}
			if _, writeErr := out.Write(buf[:n]); writeErr != nil {
				return done, fmt.Errorf("写入临时文件失败：%w", writeErr)
			}
			done += int64(n)
			if progress != nil {
				progress(done, total)
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return done, fmt.Errorf("读取下载数据失败：%w", readErr)
		}
	}
	if total > 0 && done != total {
		return done, fmt.Errorf("下载不完整：收到 %d / %d 字节", done, total)
	}
	if progress != nil {
		if total <= 0 {
			total = done
		}
		progress(done, total)
	}
	return done, nil
}

func sha256File(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func verifyFileSHA256(filePath, expected string) error {
	got, err := sha256File(filePath)
	if err != nil {
		return fmt.Errorf("计算 SHA-256 失败：%w", err)
	}
	if !strings.EqualFold(got, expected) {
		return fmt.Errorf("SDK 下载校验失败：%s 的 SHA-256 不匹配（得到 %s，期望 %s），已放弃安装", basePath(filePath), got, strings.ToLower(expected))
	}
	return nil
}

func safeZipName(name string, isDir bool) bool {
	if name == "" || strings.ContainsAny(name, "\\\x00:") || strings.HasPrefix(name, "/") {
		return false
	}
	trimmed := name
	if isDir || strings.HasSuffix(name, "/") {
		trimmed = strings.TrimSuffix(name, "/")
	}
	if trimmed == "" {
		return false
	}
	cleaned := pathpkg.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return false
	}
	return cleaned == trimmed
}

func safeJoin(root, rel string) (string, error) {
	if rel == "" || strings.ContainsAny(rel, "\\\x00:") {
		return "", fmt.Errorf("路径非法：%q", rel)
	}
	out := root
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("路径非法：%q", rel)
		}
		out = joinPath(out, part)
	}
	if !isWithin(out, root) || samePath(out, root) {
		return "", fmt.Errorf("路径越界：%q", rel)
	}
	return out, nil
}

// extractZip extracts only the listed entries, rejecting any archive entry
// with an unsafe path (zip slip), symlinks, oversized files or unexpected
// missing entries.
func extractZip(archivePath string, entries []zipEntry, destDir string, maxBytes int64) error {
	if len(entries) == 0 {
		return errors.New("zip 条目清单为空")
	}
	wanted := make(map[string]zipEntry, len(entries))
	for _, entry := range entries {
		if !safeZipName(entry.Name, false) {
			return fmt.Errorf("zip 清单条目非法：%q", entry.Name)
		}
		if _, dup := wanted[entry.Name]; dup {
			return fmt.Errorf("zip 清单条目重复：%s", entry.Name)
		}
		wanted[entry.Name] = entry
	}
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("打开 zip 失败：%w", err)
	}
	defer reader.Close()

	matched := make(map[string]*zip.File, len(entries))
	for _, file := range reader.File {
		if !safeZipName(file.Name, file.FileInfo().IsDir()) {
			return fmt.Errorf("zip 包含非法路径条目：%q", file.Name)
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("zip 包含符号链接条目：%q", file.Name)
		}
		if _, ok := wanted[file.Name]; !ok {
			continue
		}
		if _, dup := matched[file.Name]; dup {
			return fmt.Errorf("zip 包含重复条目：%s", file.Name)
		}
		if file.FileInfo().IsDir() {
			return fmt.Errorf("zip 条目不是文件：%s", file.Name)
		}
		if maxBytes > 0 && file.UncompressedSize64 > uint64(maxBytes) {
			return fmt.Errorf("zip 条目过大：%s", file.Name)
		}
		matched[file.Name] = file
	}
	for _, entry := range entries {
		if _, ok := matched[entry.Name]; !ok {
			return fmt.Errorf("压缩包缺少清单条目：%s", entry.Name)
		}
	}
	for _, entry := range entries {
		dest, err := safeJoin(destDir, entry.Dest)
		if err != nil {
			return fmt.Errorf("条目 %s 的目标非法：%w", entry.Name, err)
		}
		if err := extractZipFile(matched[entry.Name], dest, maxBytes); err != nil {
			return err
		}
	}
	return nil
}

func extractZipFile(file *zip.File, dest string, maxBytes int64) (retErr error) {
	if parent := dirPath(dest); parent != "" {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return fmt.Errorf("创建解压目录失败：%w", err)
		}
	}
	in, err := file.Open()
	if err != nil {
		return fmt.Errorf("读取 zip 条目 %s 失败：%w", file.Name, err)
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("创建解压文件 %s 失败：%w", dest, err)
	}
	defer func() {
		if closeErr := out.Close(); closeErr != nil && retErr == nil {
			retErr = fmt.Errorf("写入解压文件 %s 失败：%w", dest, closeErr)
		}
		if retErr != nil {
			_ = os.Remove(dest)
		}
	}()
	var reader io.Reader = in
	if maxBytes > 0 {
		reader = io.LimitReader(in, maxBytes+1)
	}
	n, err := io.Copy(out, reader)
	if err != nil {
		return fmt.Errorf("解压条目 %s 失败：%w", file.Name, err)
	}
	if maxBytes > 0 && n > maxBytes {
		return fmt.Errorf("zip 条目解压后过大：%s", file.Name)
	}
	return nil
}

// replaceDir atomically swaps the staged directory into target. An existing
// target is first renamed to a hidden backup; if the staged rename fails the
// backup is restored. The backup is removed after a successful swap.
func replaceDir(src, target string) error {
	info, err := os.Lstat(target)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("目标路径 %s 已存在且不是目录", target)
		}
		backup, err := uniqueBackupPath(target)
		if err != nil {
			return fmt.Errorf("准备备份目录失败：%w", err)
		}
		if err := os.Rename(target, backup); err != nil {
			return fmt.Errorf("备份旧目录 %s 失败：%w", target, err)
		}
		if err := os.Rename(src, target); err != nil {
			if restoreErr := os.Rename(backup, target); restoreErr != nil {
				return fmt.Errorf("替换 %s 失败（%v），且恢复旧目录失败（%v），旧目录在 %s", target, err, restoreErr, backup)
			}
			return fmt.Errorf("替换 %s 失败，已恢复旧目录：%w", target, err)
		}
		_ = os.RemoveAll(backup)
		return nil
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf("检查目标路径 %s 失败：%w", target, err)
	}
	if err := os.Rename(src, target); err != nil {
		return fmt.Errorf("写入目标目录 %s 失败：%w", target, err)
	}
	return nil
}

func uniqueBackupPath(target string) (string, error) {
	parent := dirPath(target)
	backup, err := os.MkdirTemp(parent, "."+basePath(target)+".backup-")
	if err != nil {
		return "", err
	}
	if err := os.Remove(backup); err != nil {
		return "", err
	}
	return backup, nil
}
