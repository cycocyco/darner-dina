package core

import (
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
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

	Enabled  bool
	Shadowed bool
	// Duplicate marks an enabled mod whose file name also exists enabled
	// in another searched folder; Effective marks the copy Darner loads
	// (the first in search order, i.e. enabled and not shadowed).
	Duplicate    bool
	Effective    bool
	IsHost       bool
	IsWinmmProxy bool
	// Category is the mods-page category this entry belongs to. ListMods
	// leaves it empty for backwards compatibility; ListModCategory fills it.
	Category ModCategory
}

// ModCategory identifies a mods-page category. The launcher keeps the
// existing mods folders as the DLL category and adds the scripts, plugins
// and streaming folders that hang off darner.exe's install root.
type ModCategory string

const (
	ModCategoryAll    ModCategory = ""
	ModCategoryScript ModCategory = "script"
	ModCategoryPlugin ModCategory = "plugin"
	ModCategoryStream ModCategory = "stream"
	ModCategoryDLL    ModCategory = "dll"
)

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

// darnerModDirs returns every mods folder Darner itself reads, in load
// order: the folder injected as DARNER_MODS_DIR (the launcher-selected
// folder when set, else the environment value), the `mods` folder above
// darner.exe's folder, the `mods` folder beside darner.exe,
// %LOCALAPPDATA%\darner\mods, and `native\mods` beside the generated
// program. This mirrors native/crates/darner-pc/src/mods.rs dirs_of;
// duplicates are listed once. Note the LOCALAPPDATA folder is read even
// when the launcher home was moved elsewhere.
func darnerModDirs(paths Paths) []string {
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
	if selected := strings.TrimSpace(paths.ModsDirOverride); selected != "" {
		add(selected)
	} else if named := envPathValue(env, ModsDirVar); named != "" {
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
	local := envPathValue(env, "LOCALAPPDATA")
	if local == "" {
		local = paths.LocalAppData
	}
	if local != "" {
		add(joinPath(local, "darner", "mods"))
	} else if paths.Home != "" {
		add(joinPath(paths.Home, "mods"))
	}
	if root != "" {
		add(joinPath(root, "native", "mods"))
	}
	return out
}

// modDirs returns the folders the launcher manages: a user-selected folder
// alone (it is injected as DARNER_MODS_DIR at launch), otherwise every
// folder Darner reads.
func modDirs(paths Paths) []string {
	if selected := strings.TrimSpace(paths.ModsDirOverride); selected != "" {
		return []string{selected}
	}
	return darnerModDirs(paths)
}

// darnerInstallRoot returns the Darner install root that the relative
// scripts, bin\plugins and bin\mods\stream folders hang off. It follows
// darner.exe: an exe inside bin\ (or native\) uses its parent as the root,
// otherwise the exe folder itself is the root.
func darnerInstallRoot(paths Paths) string {
	exeDir := exeDirOf(paths)
	if exeDir == "" {
		return ""
	}
	switch strings.ToLower(basePath(exeDir)) {
	case "bin", "native":
		return dirPath(exeDir)
	default:
		return exeDir
	}
}

// ModCategoryDirs holds the automatic folders for the non-DLL mods
// categories. They follow darner.exe's location and are never created by
// listing; missing folders simply yield an empty category.
type ModCategoryDirs struct {
	Scripts string // scripts\ beside the Darner root (.luau)
	Plugins string // bin\plugins\ (.asi)
	Stream  string // bin\mods\stream\ (streaming resources)
}

// ModCategoryFolders resolves the category folders from darner.exe's
// location. No folder is created.
func ModCategoryFolders(paths Paths) ModCategoryDirs {
	root := darnerInstallRoot(paths)
	if root == "" {
		return ModCategoryDirs{}
	}
	return ModCategoryDirs{
		Scripts: joinPath(root, "scripts"),
		Plugins: joinPath(root, "bin", "plugins"),
		Stream:  joinPath(root, "bin", "mods", "stream"),
	}
}

// ModDirInfo is one searched mods folder and how many mod files it holds.
type ModDirInfo struct {
	Dir   string
	Count int // .dll/.asi files, including .disabled ones
	// Selected marks the launcher-selected custom folder, when set.
	Selected bool
}

// ModDirSummary scans every folder Darner will read (including folders
// outside a launcher-selected custom folder, which the game still loads)
// and reports the mod-file count per folder, in Darner load order.
// Missing folders report zero. Nothing is moved or created.
func ModDirSummary(paths Paths) ([]ModDirInfo, error) {
	selected := strings.TrimSpace(paths.ModsDirOverride)
	var out []ModDirInfo
	for _, dir := range darnerModDirs(paths) {
		info := ModDirInfo{Dir: dir, Selected: selected != "" && samePath(dir, selected)}
		entries, err := os.ReadDir(dir)
		if err != nil {
			if os.IsNotExist(err) {
				out = append(out, info)
				continue
			}
			if st, statErr := os.Stat(dir); statErr == nil && !st.IsDir() {
				out = append(out, info)
				continue
			}
			return nil, fmt.Errorf(i18n.T("读取 mods 目录 %s 失败：%w"), dir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			if _, _, ok := classifyModFile(entry.Name()); ok {
				info.Count++
			}
		}
		out = append(out, info)
	}
	return out, nil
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

func hasScriptExtension(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".luau")
}

func hasPluginExtension(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".asi")
}

// classifyModFile reports whether name is a mod file (.dll/.asi, optionally
// with Darner's .disabled suffix), its logical file name and whether it is
// enabled.
func classifyModFile(name string) (logical string, enabled, ok bool) {
	return classifyAcceptedFile(name, hasModExtension)
}

func classifyScriptFile(name string) (logical string, enabled, ok bool) {
	return classifyAcceptedFile(name, hasScriptExtension)
}

func classifyPluginFile(name string) (logical string, enabled, ok bool) {
	return classifyAcceptedFile(name, hasPluginExtension)
}

func classifyStreamFile(name string) (logical string, enabled, ok bool) {
	return classifyAcceptedFile(name, func(n string) bool { return strings.TrimSpace(n) != "" })
}

func classifyAcceptedFile(name string, accept func(string) bool) (logical string, enabled, ok bool) {
	low := strings.ToLower(name)
	if strings.HasSuffix(low, ".disabled") {
		logical = name[:len(name)-len(".disabled")]
		if logical == "" || !accept(logical) {
			return "", false, false
		}
		return logical, false, true
	}
	if !accept(name) {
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
			return nil, fmt.Errorf(i18n.T("读取 mods 目录 %s 失败：%w"), dir, err)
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
				return nil, fmt.Errorf(i18n.T("读取 mod 文件 %s 失败：%w"), full, err)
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

	// Mark same-name enabled copies across folders: the first in search
	// order is the one Darner loads.
	enabledCount := map[string]int{}
	for _, m := range out {
		if m.Enabled {
			logical, _, _ := classifyModFile(m.Name)
			enabledCount[strings.ToLower(logical)]++
		}
	}
	for i := range out {
		if !out[i].Enabled {
			continue
		}
		logical, _, _ := classifyModFile(out[i].Name)
		out[i].Duplicate = enabledCount[strings.ToLower(logical)] > 1
		out[i].Effective = !out[i].Shadowed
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

// listModCategoryDir lists one category folder. A missing folder (or a path
// that is not a directory) yields an empty list without error and without
// creating anything.
func listModCategoryDir(dir string, category ModCategory, classify func(string) (string, bool, bool)) ([]ModInfo, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		if st, statErr := os.Stat(dir); statErr == nil && !st.IsDir() {
			return nil, nil
		}
		return nil, fmt.Errorf(i18n.T("读取 mods 目录 %s 失败：%w"), dir, err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	var out []ModInfo
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		_, enabled, ok := classify(name)
		if !ok {
			continue
		}
		full := joinPath(dir, name)
		st, err := os.Stat(full)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf(i18n.T("读取 mod 文件 %s 失败：%w"), full, err)
		}
		if st.IsDir() {
			continue
		}
		out = append(out, ModInfo{
			Name:     name,
			Path:     full,
			Dir:      dir,
			Size:     st.Size(),
			Enabled:  enabled,
			Category: category,
		})
	}
	return out, nil
}

// ListModCategory lists the entries of one mods-page category. The DLL
// category keeps the existing multi-folder mods behavior (shadowing,
// duplicate/effective marks, winmm proxy); All concatenates scripts,
// plugins, streaming and DLL entries in that order. Missing category
// folders are empty and are never created.
func ListModCategory(paths Paths, category ModCategory) ([]ModInfo, error) {
	folders := ModCategoryFolders(paths)
	switch category {
	case ModCategoryScript:
		return listModCategoryDir(folders.Scripts, ModCategoryScript, classifyScriptFile)
	case ModCategoryPlugin:
		return listModCategoryDir(folders.Plugins, ModCategoryPlugin, classifyPluginFile)
	case ModCategoryStream:
		return listModCategoryDir(folders.Stream, ModCategoryStream, classifyStreamFile)
	case ModCategoryDLL:
		mods, err := ListMods(paths)
		if err != nil {
			return nil, err
		}
		for i := range mods {
			mods[i].Category = ModCategoryDLL
		}
		return mods, nil
	case ModCategoryAll:
		var out []ModInfo
		for _, cat := range []ModCategory{ModCategoryScript, ModCategoryPlugin, ModCategoryStream, ModCategoryDLL} {
			items, err := ListModCategory(paths, cat)
			if err != nil {
				return nil, err
			}
			out = append(out, items...)
		}
		return out, nil
	default:
		return nil, nil
	}
}

// classifyManageableFile reports whether name can be enabled/disabled in the
// given category. ModCategoryAll auto-detects .dll/.asi/.luau files and any
// file inside a folder named "stream".
func classifyManageableFile(name, fullPath string, category ModCategory) (logical string, enabled, ok bool) {
	switch category {
	case ModCategoryScript:
		return classifyScriptFile(name)
	case ModCategoryPlugin:
		return classifyPluginFile(name)
	case ModCategoryStream:
		return classifyStreamFile(name)
	case ModCategoryDLL:
		return classifyModFile(name)
	}
	if logical, enabled, ok := classifyModFile(name); ok {
		return logical, enabled, true
	}
	if logical, enabled, ok := classifyScriptFile(name); ok {
		return logical, enabled, true
	}
	if strings.EqualFold(basePath(dirPath(fullPath)), "stream") {
		return classifyStreamFile(name)
	}
	return "", false, false
}

// SetModEnabled enables or disables a mod by adding or removing Darner's
// `.disabled` suffix. It refuses to overwrite an existing file either way.
func SetModEnabled(path string, enabled bool) error {
	return setModEnabled(path, enabled, ModCategoryAll)
}

// SetModEnabledForCategory is SetModEnabled with an explicit category, so
// streaming entries accept any file name while scripts stay .luau-only.
func SetModEnabledForCategory(path string, enabled bool, category ModCategory) error {
	return setModEnabled(path, enabled, category)
}

func setModEnabled(path string, enabled bool, category ModCategory) error {
	p := strings.TrimSpace(path)
	if p == "" {
		return errors.New(i18n.T("mod 路径为空"))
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
			return fmt.Errorf(i18n.T("mod 文件不存在：%s"), path)
		}
	}
	if st.IsDir() {
		return fmt.Errorf(i18n.T("%s 是目录，不是 mod 文件"), current)
	}
	_, currentlyEnabled, ok := classifyManageableFile(basePath(current), current, category)
	if !ok {
		return fmt.Errorf(i18n.T("%s 不是 .dll/.asi mod 文件"), current)
	}
	if currentlyEnabled == enabled {
		return nil
	}
	target := current
	action := i18n.T("禁用")
	if enabled {
		target = current[:len(current)-len(".disabled")]
		action = i18n.T("启用")
	} else {
		target = current + ".disabled"
	}
	if samePath(target, current) {
		return nil
	}
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf(i18n.T("无法%s %s：目标文件已存在（%s）"), action, current, target)
	} else if !os.IsNotExist(err) {
		return fmt.Errorf(i18n.T("检查目标文件 %s 失败：%w"), target, err)
	}
	if err := os.Rename(current, target); err != nil {
		return fmt.Errorf(i18n.T("%s %s 失败：%w"), action, current, err)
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
		return nil, errors.New(i18n.T("无法确定 mods 目录"))
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf(i18n.T("创建 mods 目录 %s 失败：%w"), dir, err)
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
		return nil, fmt.Errorf(i18n.T("读取 mods 目录 %s 失败：%w"), dir, rerr)
	}

	var errs []error
	for _, srcPath := range files {
		src := strings.TrimSpace(srcPath)
		if src == "" {
			errs = append(errs, errors.New(i18n.T("导入项为空路径")))
			continue
		}
		name := basePath(src)
		if _, _, ok := classifyModFile(name); !ok {
			errs = append(errs, fmt.Errorf(i18n.T("%s：不是 .dll/.asi mod 文件"), name))
			continue
		}
		st, serr := os.Stat(src)
		if serr != nil {
			errs = append(errs, fmt.Errorf(i18n.T("%s：无法读取源文件（%v）"), name, serr))
			continue
		}
		if st.IsDir() {
			errs = append(errs, fmt.Errorf(i18n.T("%s：源路径是目录"), name))
			continue
		}
		key := strings.ToLower(name)
		dest := joinPath(dir, name)
		if existing[key] {
			errs = append(errs, fmt.Errorf(i18n.T("%s：mods 目录中已存在同名文件，未覆盖（%s）"), name, dest))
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
		return fmt.Errorf(i18n.T("打开源文件失败：%w"), err)
	}
	defer in.Close()
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if os.IsExist(err) {
			return fmt.Errorf(i18n.T("目标已存在，未覆盖（%s）"), dest)
		}
		return fmt.Errorf(i18n.T("创建目标文件失败：%w"), err)
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dest)
		return fmt.Errorf(i18n.T("复制失败：%w"), copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(dest)
		return fmt.Errorf(i18n.T("写入目标文件失败：%w"), closeErr)
	}
	return nil
}
