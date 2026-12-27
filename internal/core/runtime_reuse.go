package core

import (
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"io"
	"os"
	"strings"
)

// runtimeReuseSpec describes one folder-based runtime that can be reused from
// an existing installation elsewhere on disk.
type runtimeReuseSpec struct {
	id       string
	layout   []string // path relative to DarnerDir
	required []string // DLLs that must all be present
	licenses []string // license files copied when present
}

func reuseSpecFor(id string) (runtimeReuseSpec, bool) {
	switch id {
	case RuntimeNvidia:
		return runtimeReuseSpec{
			id:       id,
			layout:   []string{"nvidia-sdk", "Streamline", "bin", "x64"},
			required: nvidiaRuntimeDLLs,
			licenses: []string{"nvngx_dlss.license.txt", "reflex.license.txt", "license.txt"},
		}, true
	case RuntimeAMD:
		return runtimeReuseSpec{
			id:       id,
			layout:   []string{"amd-fidelityfx"},
			required: amdRuntimeDLLs,
			licenses: []string{"amd-fidelityfx-license.md", "license.md", "LICENSE", "license.txt"},
		}, true
	case RuntimeXeSS:
		return runtimeReuseSpec{
			id:       id,
			layout:   []string{"xess"},
			required: xessRuntimeDLLs,
			licenses: []string{"license.txt", "LICENSE", "LICENSE.txt"},
		}, true
	default:
		return runtimeReuseSpec{}, false
	}
}

// ReuseRuntime copies a runtime the user already has on disk into Darner's
// layout beside darner.exe, verifying it with the same rules ListRuntimes uses.
// srcDir may be the runtime's layout folder itself or an ancestor folder; the
// required files are located by looking downwards. Files are staged and
// verified before the existing installation is replaced, so a failure leaves
// the old files untouched.
func ReuseRuntime(paths Paths, id string, srcDir string) error {
	switch id {
	case RuntimeNvidia, RuntimeAMD, RuntimeXeSS:
		spec, _ := reuseSpecFor(id)
		return reuseFolderRuntime(paths, spec, srcDir)
	case RuntimeDLSS5:
		return reuseDLSS5Runtime(paths, srcDir)
	case RuntimeMFG:
		return reuseMFGRuntime(paths, srcDir)
	case RuntimeAgility:
		return errors.New(i18n.T("Agility SDK 运行时不支持复用：启动器只检测不下载"))
	default:
		return fmt.Errorf(i18n.T("未知运行时：%s"), id)
	}
}

func reuseFolderRuntime(paths Paths, spec runtimeReuseSpec, srcDir string) error {
	exeDir := exeDirOf(paths)
	if exeDir == "" {
		return fmt.Errorf(i18n.T("未定位 darner.exe 目录，无法复用 %s 运行时"), spec.id)
	}
	if strings.TrimSpace(srcDir) == "" {
		return errors.New(i18n.T("未选择要复用的源文件夹"))
	}
	if !dirExists(srcDir) {
		return fmt.Errorf(i18n.T("源文件夹不存在或不是目录：%s"), srcDir)
	}

	srcPath, err := locateReuseSource(srcDir, spec)
	if err != nil {
		return err
	}
	target := joinPath(exeDir, spec.layout...)
	if samePath(srcPath, target) {
		if !filesPresent(srcPath, spec.required) {
			return fmt.Errorf(i18n.T("源目录 %s 缺少必需文件：%s"), srcPath, strings.Join(missingFiles(srcPath, spec.required), "、"))
		}
		return verifyReusedRuntime(paths, spec.id)
	}

	_, payload, cleanup, err := prepareStage(target)
	if err != nil {
		return err
	}
	defer cleanup()

	// Copy only the required DLLs plus license files when they are present;
	// unrelated files in the source folder are deliberately ignored.
	for _, name := range spec.required {
		if err := copyReuseFile(joinPath(srcPath, name), joinPath(payload, name)); err != nil {
			return fmt.Errorf(i18n.T("复制 %s 失败：%w"), name, err)
		}
	}
	for _, name := range spec.licenses {
		src := joinPath(srcPath, name)
		if !fileExists(src) {
			continue
		}
		if err := copyReuseFile(src, joinPath(payload, name)); err != nil {
			return fmt.Errorf(i18n.T("复制 %s 失败：%w"), name, err)
		}
	}
	if !filesPresent(payload, spec.required) {
		missing := missingFiles(payload, spec.required)
		return fmt.Errorf(i18n.T("暂存校验失败：缺少必需文件 %s"), strings.Join(missing, "、"))
	}
	if err := replaceDir(payload, target); err != nil {
		return err
	}
	return verifyReusedRuntime(paths, spec.id)
}

func locateReuseSource(srcDir string, spec runtimeReuseSpec) (string, error) {
	if filesPresent(srcDir, spec.required) {
		return srcDir, nil
	}

	// Fast path: srcDir may be one of the layout's ancestor folders (for
	// example nvidia-sdk or Streamline), so append the remaining layout parts.
	var candidates []string
	candidates = append(candidates, joinPath(srcDir, spec.layout...))
	base := basePath(srcDir)
	for i := 1; i < len(spec.layout); i++ {
		if strings.EqualFold(base, spec.layout[i-1]) {
			candidates = append(candidates, joinPath(srcDir, spec.layout[i:]...))
		}
	}
	seen := map[string]bool{}
	for _, candidate := range candidates {
		key := normPathKey(candidate)
		if key == "" || seen[key] || samePath(candidate, srcDir) {
			continue
		}
		seen[key] = true
		if dirExists(candidate) && filesPresent(candidate, spec.required) {
			return candidate, nil
		}
	}

	// General case: search downwards level by level for a folder holding every
	// required file, bounded so a picked drive root cannot scan forever.
	found, bestDir, bestCount := searchReuseDir(srcDir, spec.required)
	if found != "" {
		return found, nil
	}
	if bestCount > 0 && bestDir != "" {
		missing := missingFiles(bestDir, spec.required)
		return "", fmt.Errorf(
			i18n.T("在 %s 下未找到完整的 %s 运行时：%s 缺少必需文件 %s"),
			srcDir, spec.id, bestDir, strings.Join(missing, "、"),
		)
	}
	return "", fmt.Errorf(
		i18n.T("在 %s 下未找到 %s 运行时文件，缺少必需文件：%s"),
		srcDir, spec.id, strings.Join(spec.required, "、"),
	)
}
func searchReuseDir(root string, required []string) (found, bestDir string, bestCount int) {
	type node struct {
		dir   string
		depth int
	}
	const (
		maxDepth = 8
		maxDirs  = 20000
	)
	queue := []node{{dir: root}}
	visited := map[string]bool{normPathKey(root): true}
	for len(queue) > 0 && len(visited) <= maxDirs {
		cur := queue[0]
		queue = queue[1:]
		count := 0
		for _, name := range required {
			if fileExists(joinPath(cur.dir, name)) {
				count++
			}
		}
		if count > bestCount {
			bestCount = count
			bestDir = cur.dir
		}
		if count == len(required) {
			return cur.dir, cur.dir, count
		}
		if cur.depth >= maxDepth {
			continue
		}
		entries, err := os.ReadDir(cur.dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			child := joinPath(cur.dir, name)
			key := normPathKey(child)
			if key == "" || visited[key] {
				continue
			}
			visited[key] = true
			queue = append(queue, node{dir: child, depth: cur.depth + 1})
		}
	}
	return "", bestDir, bestCount
}

func missingFiles(dir string, names []string) []string {
	var missing []string
	for _, name := range names {
		if !fileExists(joinPath(dir, name)) {
			missing = append(missing, name)
		}
	}
	return missing
}

func reuseDLSS5Runtime(paths Paths, srcDir string) error {
	exeDir := exeDirOf(paths)
	if exeDir == "" {
		return errors.New(i18n.T("未定位 darner.exe 目录，无法复用 dlss5-neural 运行时"))
	}
	if strings.TrimSpace(srcDir) == "" {
		return errors.New(i18n.T("未选择要复用的源文件夹"))
	}
	if !dirExists(srcDir) {
		return fmt.Errorf(i18n.T("源文件夹不存在或不是目录：%s"), srcDir)
	}

	candidates := []string{
		joinPath(srcDir, DLSS5RuntimeName),
		joinPath(srcDir, "dlss5-compat", DLSS5RuntimeName),
	}
	srcPath := ""
	wrongPath := ""
	var wrongSize int64
	for _, candidate := range candidates {
		size, ok := fileSize(candidate)
		if !ok {
			continue
		}
		if size == DLSS5RuntimeSize {
			srcPath = candidate
			break
		}
		if wrongPath == "" {
			wrongPath = candidate
			wrongSize = size
		}
	}
	if srcPath == "" {
		if wrongPath != "" {
			return fmt.Errorf(
				i18n.T("源文件大小不符：%s（实际 %d 字节，应为 %d 字节）"),
				wrongPath, wrongSize, DLSS5RuntimeSize,
			)
		}
		return fmt.Errorf(
			i18n.T("在 %s 中未找到 %s（已检查 %s 与 %s）：缺少必需文件 %s"),
			srcDir, DLSS5RuntimeName, candidates[0], candidates[1], DLSS5RuntimeName,
		)
	}

	target := joinPath(exeDir, DLSS5RuntimeName)
	if samePath(srcPath, target) {
		return verifyReusedRuntime(paths, RuntimeDLSS5)
	}

	tmp, err := os.CreateTemp(exeDir, ".runtime-stage-*")
	if err != nil {
		return fmt.Errorf(i18n.T("创建暂存文件失败：%w"), err)
	}
	stagePath := tmp.Name()
	stageKept := false
	defer func() {
		if !stageKept {
			_ = os.Remove(stagePath)
		}
	}()
	if err := copyFileToHandle(srcPath, tmp); err != nil {
		_ = tmp.Close()
		return fmt.Errorf(i18n.T("复制 %s 失败：%w"), DLSS5RuntimeName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf(i18n.T("写入暂存文件失败：%w"), err)
	}
	if size, ok := fileSize(stagePath); !ok || size != DLSS5RuntimeSize {
		return fmt.Errorf(
			i18n.T("暂存校验失败：%s 大小不符（实际 %d 字节，应为 %d 字节）"),
			stagePath, size, DLSS5RuntimeSize,
		)
	}
	if err := replaceFile(stagePath, target); err != nil {
		return err
	}
	stageKept = true
	return verifyReusedRuntime(paths, RuntimeDLSS5)
}

func copyReuseFile(src, dst string) (retErr error) {
	if st, err := os.Stat(src); err != nil {
		return err
	} else if !st.Mode().IsRegular() {
		return fmt.Errorf(i18n.T("%s 不是普通文件"), src)
	} else if st.Size() > maxZipEntryBytes {
		return fmt.Errorf(i18n.T("%s 过大（%d 字节）"), src, st.Size())
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := out.Close(); closeErr != nil && retErr == nil {
			retErr = closeErr
		}
		if retErr != nil {
			_ = os.Remove(dst)
		}
	}()
	if _, err := io.Copy(out, io.LimitReader(in, maxZipEntryBytes+1)); err != nil {
		return err
	}
	if st, err := out.Stat(); err == nil && st.Size() > maxZipEntryBytes {
		return fmt.Errorf(i18n.T("%s 过大"), src)
	}
	return nil
}

func copyFileToHandle(src string, out *os.File) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	_, err = io.Copy(out, in)
	return err
}

// replaceFile atomically swaps the staged file into target. An existing target
// is renamed to a hidden backup first and restored if the staged rename fails.
func replaceFile(src, target string) error {
	info, err := os.Lstat(target)
	if err == nil {
		if info.IsDir() {
			return fmt.Errorf(i18n.T("目标路径 %s 已存在且不是文件"), target)
		}
		backup, err := uniqueBackupPath(target)
		if err != nil {
			return fmt.Errorf(i18n.T("准备备份文件失败：%w"), err)
		}
		if err := os.Rename(target, backup); err != nil {
			return fmt.Errorf(i18n.T("备份旧文件 %s 失败：%w"), target, err)
		}
		if err := os.Rename(src, target); err != nil {
			if restoreErr := os.Rename(backup, target); restoreErr != nil {
				return fmt.Errorf(i18n.T("替换 %s 失败（%v），且恢复旧文件失败（%v），旧文件在 %s"), target, err, restoreErr, backup)
			}
			return fmt.Errorf(i18n.T("替换 %s 失败，已恢复旧文件：%w"), target, err)
		}
		_ = os.Remove(backup)
		return nil
	}
	if !os.IsNotExist(err) {
		return fmt.Errorf(i18n.T("检查目标路径 %s 失败：%w"), target, err)
	}
	if err := os.Rename(src, target); err != nil {
		return fmt.Errorf(i18n.T("写入目标文件 %s 失败：%w"), target, err)
	}
	return nil
}

func verifyReusedRuntime(paths Paths, id string) error {
	for _, item := range ListRuntimes(paths) {
		if item.ID != id {
			continue
		}
		if item.Installed {
			return nil
		}
		return fmt.Errorf(i18n.T("复用后复验失败：%s 仍未通过安装判定（%s）"), id, item.Path)
	}
	return fmt.Errorf(i18n.T("复用后复验失败：未找到运行时 %s"), id)
}

// reuseMFGRuntime copies an existing MFGUnlocker.dll (or winmm.dll variant)
// from srcDir into mfg\ beside darner.exe. srcDir may hold the DLL directly,
// in an mfg/mfg-unlocker subfolder, or anywhere below it.
func reuseMFGRuntime(paths Paths, srcDir string) error {
	exeDir := exeDirOf(paths)
	if exeDir == "" {
		return errors.New(i18n.T("未定位 darner.exe 目录，无法复用 MFG 解锁"))
	}
	if strings.TrimSpace(srcDir) == "" {
		return errors.New(i18n.T("未选择要复用的源文件夹"))
	}
	if !dirExists(srcDir) {
		return fmt.Errorf(i18n.T("源文件夹不存在或不是目录：%s"), srcDir)
	}
	srcPath := ""
	for _, name := range []string{"MFGUnlocker.dll", "winmm.dll"} {
		for _, candidate := range []string{
			joinPath(srcDir, name),
			joinPath(srcDir, "mfg", name),
			joinPath(srcDir, "mfg-unlocker", name),
		} {
			if fileExists(candidate) {
				srcPath = candidate
				break
			}
		}
		if srcPath != "" {
			break
		}
		if found, _, _ := searchReuseDir(srcDir, []string{name}); found != "" {
			srcPath = joinPath(found, name)
			break
		}
	}
	if srcPath == "" {
		return fmt.Errorf(i18n.T("在 %s 中未找到 MFGUnlocker.dll 或 winmm.dll"), srcDir)
	}
	target := joinPath(exeDir, "mfg")
	if samePath(dirPath(srcPath), target) {
		return verifyReusedRuntime(paths, RuntimeMFG)
	}
	_, payload, cleanup, err := prepareStage(target)
	if err != nil {
		return err
	}
	defer cleanup()
	name := basePath(srcPath)
	if err := copyReuseFile(srcPath, joinPath(payload, name)); err != nil {
		return fmt.Errorf(i18n.T("复制 %s 失败：%w"), name, err)
	}
	if err := replaceDir(payload, target); err != nil {
		return err
	}
	return verifyReusedRuntime(paths, RuntimeMFG)
}
