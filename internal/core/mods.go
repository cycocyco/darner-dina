package core

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// Constants mirrored from Darner's mods loader
// (apps/darner/src/mods.rs and native/crates/darner-pc/src/mods.rs).
const (
	ModsDirVar       = "DARNER_MODS_DIR"
	ViceHookHostName = "vicehook.dll"
)

// ModInfo is one mod file found in Darner's mods folders (or the winmm.dll
// proxy beside darner.exe).
type ModInfo struct {
	Name string
	Path string
	Dir  string
	Size int64

	Enabled      bool
	Shadowed     bool
	IsHost       bool
	IsWinmmProxy bool
}

func modsEnv(paths Paths) Env {
	if paths.Env != nil {
		return paths.Env
	}
	return SystemEnv()
}

func exeDirOf(paths Paths) string {
	if paths.DarnerDir != "" {
		return paths.DarnerDir
	}
	if paths.DarnerExe != "" {
		return dirPath(paths.DarnerExe)
	}
	return ""
}

// modDirs returns the mods folders in the order Darner reads them:
// DARNER_MODS_DIR, the `mods` folder above darner.exe's folder, the `mods`
// folder beside darner.exe, %LOCALAPPDATA%\darner\mods, and (for a program
// running from a `native` folder) its own `mods` folder. This mirrors
// native/crates/darner-pc/src/mods.rs dirs_of.
func modDirs(paths Paths) []string {
	// A user-selected mods folder replaces Darner's automatic search order
	// for the launcher's own list/import/management. The selected folder is
	// injected as DARNER_MODS_DIR at launch so Darner reads it first.
	if selected := strings.TrimSpace(paths.ModsDirOverride); selected != "" {
		return []string{selected}
	}
	env := modsEnv(paths)
	var out []string
	seen := map[string]bool{}
	add := func(dir string) {
		if dir == "" {
			return
		}
		key := normPathKey(dir)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, dir)
	}
	if named := envPathValue(env, ModsDirVar); named != "" {
		add(named)
	}
	exeDir := exeDirOf(paths)
	root := exeDir
	if exeDir != "" && strings.EqualFold(basePath(exeDir), "native") {
		root = dirPath(exeDir)
	}
	if root != "" {
		if parent := dirPath(root); parent != "" {
			add(joinPath(parent, "mods"))
		}
		add(joinPath(root, "mods"))
	}
	home := paths.Home
	if home == "" {
		local := envPathValue(env, "LOCALAPPDATA")
		if local == "" {
			local = paths.LocalAppData
		}
		if local != "" {
			home = joinPath(local, "darner")
		}
	}
	if home != "" {
		add(joinPath(home, "mods"))
	}
	if exeDir != "" && root != "" && !samePath(exeDir, root) {
		add(joinPath(exeDir, "mods"))
	}
	return out
}

// ModsDir returns the preferred effective mods directory and creates it when
// missing. DARNER_MODS_DIR wins when set; otherwise the first existing folder
// in Darner's search order takes effect, and when none exists the natural
// folder is created (the folder above `bin\darner.exe`, else `mods` beside
// darner.exe). A launcher-selected folder (Paths.ModsDirOverride) wins over
// both and is created when missing.
func ModsDir(paths Paths) string {
	if selected := strings.TrimSpace(paths.ModsDirOverride); selected != "" {
		_ = os.MkdirAll(selected, 0o755)
		return selected
	}
	dirs := modDirs(paths)
	if len(dirs) == 0 {
		return ""
	}
	env := modsEnv(paths)
	if envPathValue(env, ModsDirVar) != "" {
		dir := dirs[0]
		_ = os.MkdirAll(dir, 0o755)
		return dir
	}
	for _, dir := range dirs {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir
		}
	}
	dir := defaultModsDir(paths, dirs)
	if dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	return dir
}

func defaultModsDir(paths Paths, dirs []string) string {
	exeDir := exeDirOf(paths)
	if exeDir != "" {
		if strings.EqualFold(basePath(exeDir), "bin") {
			if parent := dirPath(exeDir); parent != "" {
				cand := joinPath(parent, "mods")
				for _, d := range dirs {
					if samePath(d, cand) {
						return d
					}
				}
				return cand
			}
		}
		cand := joinPath(exeDir, "mods")
		for _, d := range dirs {
			if samePath(d, cand) {
				return d
			}
		}
		return cand
	}
	if len(dirs) > 0 {
		return dirs[0]
	}
	return ""
}

func hasModExtension(name string) bool {
	low := strings.ToLower(name)
	return strings.HasSuffix(low, ".dll") || strings.HasSuffix(low, ".asi")
}

// classifyModFile reports whether name is a mod file (.dll/.asi, optionally
// with Darner's .disabled suffix), its logical file name and whether it is
// enabled.
func classifyModFile(name string) (logical string, enabled, ok bool) {
	low := strings.ToLower(name)
	if strings.HasSuffix(low, ".disabled") {
		logical = name[:len(name)-len(".disabled")]
		if !hasModExtension(logical) {
			return "", false, false
		}
		return logical, false, true
	}
	if !hasModExtension(name) {
		return "", false, false
	}
	return name, true, true
}

// winmmProxyCandidates lists the places a winmm.dll proxy can sit: beside
// darner.exe (apps/darner/src/mods.rs load_winmm), and one folder above it
// (the native program's `darners` lookup and the layout the launcher describes
// as the exe's upper folder). For a program inside `native`, only the folder
// above it is a proxy.
func winmmProxyCandidates(paths Paths) []string {
	exeDir := exeDirOf(paths)
	if exeDir == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(dir string) {
		if dir == "" {
			return
		}
		p := joinPath(dir, "winmm.dll")
		key := normPathKey(p)
		if key == "" || seen[key] {
			return
		}
		seen[key] = true
		out = append(out, p)
	}
	if strings.EqualFold(basePath(exeDir), "native") {
		add(dirPath(exeDir))
		return out
	}
	add(exeDir)
	add(dirPath(exeDir))
	return out
}

// ListMods lists .dll/.asi mod files and their .disabled counterparts from
// Darner's mods folders in search order. A file name already loaded from an
// earlier folder shadows the same name (case-insensitive) in later folders;
// disabled files do not shadow and are not shadowed. A winmm.dll proxy beside
// or one folder above darner.exe is included with IsWinmmProxy set.
func ListMods(paths Paths) ([]ModInfo, error) {
	dirs := modDirs(paths)
	var proxyPaths []string
	if strings.TrimSpace(paths.ModsDirOverride) == "" {
		proxyPaths = winmmProxyCandidates(paths)
	}
	proxyKeys := map[string]bool{}
	for _, p := range proxyPaths {
		if fileExists(p) {
			proxyKeys[normPathKey(p)] = true
		}
	}

	var out []ModInfo
	seenEnabled := map[string]bool{}
	seenPaths := map[string]bool{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			if st, statErr := os.Stat(dir); statErr == nil && !st.IsDir() {
				continue
			}
			return nil, fmt.Errorf("读取 mods 目录 %s 失败：%w", dir, err)
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, entry := range entries {
			name := entry.Name()
			logical, enabled, ok := classifyModFile(name)
			if !ok {
				continue
			}
			full := joinPath(dir, name)
			st, err := os.Stat(full)
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return nil, fmt.Errorf("读取 mod 文件 %s 失败：%w", full, err)
			}
			if st.IsDir() {
				continue
			}
			key := normPathKey(full)
			info := ModInfo{
				Name:         name,
				Path:         full,
				Dir:          dir,
				Size:         st.Size(),
				Enabled:      enabled,
				IsHost:       strings.EqualFold(logical, ViceHookHostName),
				IsWinmmProxy: proxyKeys[key],
			}
			if enabled {
				shadowKey := strings.ToLower(logical)
				if seenEnabled[shadowKey] {
					info.Shadowed = true
				} else {
					seenEnabled[shadowKey] = true
				}
			}
			out = append(out, info)
			seenPaths[key] = true
		}
	}

	for _, p := range proxyPaths {
		key := normPathKey(p)
		if !proxyKeys[key] || seenPaths[key] {
			continue
		}
		st, err := os.Stat(p)
		if err != nil || st.IsDir() {
			continue
		}
		out = append(out, ModInfo{
			Name:         basePath(p),
			Path:         p,
			Dir:          dirPath(p),
			Size:         st.Size(),
			Enabled:      true,
			IsWinmmProxy: true,
		})
		seenPaths[key] = true
	}
	return out, nil
}

// SetModEnabled enables or disables a mod by adding or removing Darner's
// `.disabled` suffix. It refuses to overwrite an existing file either way.
func SetModEnabled(path string, enabled bool) error {
	p := strings.TrimSpace(path)
	if p == "" {
		return errors.New("mod 路径为空")
	}
	current := p
	st, err := os.Stat(current)
	if err != nil {
		if !strings.HasSuffix(strings.ToLower(p), ".disabled") {
			alt := p + ".disabled"
			if ast, aerr := os.Stat(alt); aerr == nil && !ast.IsDir() {
				current = alt
				st = ast
				err = nil
			}
		}
		if err != nil {
			return fmt.Errorf("mod 文件不存在：%s", path)
		}
	}
	if st.IsDir() {
		return fmt.Errorf("%s 是目录，不是 mod 文件", current)
	}
	_, currentlyEnabled, ok := classifyModFile(basePath(current))
	if !ok {
		return fmt.Errorf("%s 不是 .dll/.asi mod 文件", current)
	}
	if currentlyEnabled == enabled {
		return nil
	}
	target := current
	action := "禁用"
	if enabled {
		target = current[:len(current)-len(".disabled")]
		action = "启用"
	} else {
		target = current + ".disabled"
	}
	if samePath(target, current) {
		return nil
	}
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("无法%s %s：目标文件已存在（%s）", action, current, target)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("检查目标文件 %s 失败：%w", target, err)
	}
	if err := os.Rename(current, target); err != nil {
		return fmt.Errorf("%s %s 失败：%w", action, current, err)
	}
	return nil
}

// ImportMods copies mod files into ModsDir. Existing file names are never
// overwritten; conflicts and per-file failures are reported in the returned
// error while other files may still be imported. imported holds the
// destination paths of the copied files.
func ImportMods(paths Paths, files []string) (imported []string, err error) {
	dir := ModsDir(paths)
	if dir == "" {
		return nil, errors.New("无法确定 mods 目录")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建 mods 目录 %s 失败：%w", dir, err)
	}
	if len(files) == 0 {
		return nil, nil
	}
	existing := map[string]bool{}
	if entries, rerr := os.ReadDir(dir); rerr == nil {
		for _, e := range entries {
			existing[strings.ToLower(e.Name())] = true
		}
	} else if !os.IsNotExist(rerr) {
		return nil, fmt.Errorf("读取 mods 目录 %s 失败：%w", dir, rerr)
	}

	var errs []error
	for _, srcPath := range files {
		src := strings.TrimSpace(srcPath)
		if src == "" {
			errs = append(errs, errors.New("导入项为空路径"))
			continue
		}
		name := basePath(src)
		if _, _, ok := classifyModFile(name); !ok {
			errs = append(errs, fmt.Errorf("%s：不是 .dll/.asi mod 文件", name))
			continue
		}
		st, serr := os.Stat(src)
		if serr != nil {
			errs = append(errs, fmt.Errorf("%s：无法读取源文件（%v）", name, serr))
			continue
		}
		if st.IsDir() {
			errs = append(errs, fmt.Errorf("%s：源路径是目录", name))
			continue
		}
		key := strings.ToLower(name)
		dest := joinPath(dir, name)
		if existing[key] {
			errs = append(errs, fmt.Errorf("%s：mods 目录中已存在同名文件，未覆盖（%s）", name, dest))
			continue
		}
		if cerr := copyModFile(src, dest); cerr != nil {
			errs = append(errs, fmt.Errorf("%s：%v", name, cerr))
			continue
		}
		existing[key] = true
		imported = append(imported, dest)
	}
	if len(errs) > 0 {
		return imported, errors.Join(errs...)
	}
	return imported, nil
}

func copyModFile(src, dest string) error {
	in, err := os.Open(src)
	if err != nil {
		return fmt.Errorf("打开源文件失败：%w", err)
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf("目标已存在，未覆盖（%s）", dest)
		}
		return fmt.Errorf("创建目标文件失败：%w", err)
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dest)
		return fmt.Errorf("复制失败：%w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(dest)
		return fmt.Errorf("写入目标文件失败：%w", closeErr)
	}
	return nil
}
