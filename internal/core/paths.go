package core

import (
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"io"
	"os"
	"runtime"
	"strings"
)

// Constants copied from Darner's crates/darner-core/src/folders.rs and
// apps/darner/src/run.rs.
const (
	FoldersFile       = "folders.txt"
	PickedHomeVar     = "DARNER_HOME_PICKED"
	PickedCacheVar    = "DARNER_CACHE_DIR_PICKED"
	PickedDataVar     = "DARNER_DATA_DIR_PICKED"
	GameDirVar        = "DARNER_GAME_DIR"
	HomeVar           = "DARNER_HOME"
	CacheVar          = "DARNER_CACHE_DIR"
	DataVar           = "DARNER_DATA_DIR"
	MoveHomeFromVar   = "MOVE_HOME_FROM"
	MoveCacheFromVar  = "MOVE_CACHE_FROM"
	CacheInHomeName   = "cache-next"
	DefaultTitleID    = "7952987A"
	GameExeName       = "game_scarlett_master.exe"
	DarnerExeName     = "darner.exe"
	ControlsFileName  = "controls.ini"
	SettingsFileName  = "settings.ini"
	MenuStyleFileName = "menu_style.ini"
	DLSS5FileName     = "dlss5.ini"
)

// TitleInfo is what MicrosoftGame.config says about the title.
type TitleInfo struct {
	ID           string // 8 uppercase hex digits, e.g. 7952987A
	FromManifest bool   // true when read from Game/TitleId, false when fallen back
	Fallback     bool   // true when the hard-coded 7952987A was used
	Reason       string
}

// ResolveOptions are the inputs to path resolution. Tests inject env and
// temporary directories; the app passes the selected exe/game directory.
type ResolveOptions struct {
	Env       Env
	DarnerExe string
	GameDir   string
	// IndependentDir, when non-empty, overrides the folder layout with the
	// selected independent directory: exe <dir>\darner.exe, home <dir>,
	// data <dir>\data, cache <dir>\cache-next. LaunchEnv injects the four
	// DARNER_* variables for child processes.
	IndependentDir string
	// Manual overrides from the launcher config; empty means automatic.
	DataDirOverride     string
	CacheDirOverride    string
	ControlsIniOverride string
	// ModsDirOverride is the selected mods folder (LauncherConfig.ModsDir).
	// Empty means automatic. When set, mods operations use only this folder
	// and LaunchEnv injects DARNER_MODS_DIR.
	ModsDirOverride string
	// DLSSDirOverride/FSRDirOverride are the user-selected SDK folders
	// (LauncherConfig.DLSSDir/FSRDir). Empty means automatic.
	DLSSDirOverride string
	FSRDirOverride  string
	// Cwd is the working directory Darner would run in. The launcher always
	// starts darner.exe with cwd fixed to its own folder, so it defaults to
	// that folder when empty.
	Cwd string
	// CopyHome mirrors folders::copy_home for MOVE_HOME_FROM. The launcher
	// never copies files: when nil, a side-effect-free structural check
	// (source exists and is a directory, destination not inside source, etc.)
	// decides whether Darner's next start would fail and fall back to the old
	// home. Tests can inject an error to exercise the fallback.
	CopyHome func(from, to string) error
}

// Paths is the resolved file model for a Darner installation.
type Paths struct {
	Env Env

	LocalAppData string
	FoldersFile  string

	Home      string
	DataDir   string
	CacheDir  string
	DarnerExe string
	DarnerDir string
	GameDir   string
	GameExe   string

	// IndependentDir is non-empty in independent-directory mode (configured
	// via LauncherConfig.IndependentDir); it is the Darner root and home.
	IndependentDir string
	// ModsDirOverride is the user-selected mods folder, or empty for
	// Darner's automatic mods folder search.
	ModsDirOverride string
	// DLSSDirOverride/FSRDirOverride are the user-selected SDK folders,
	// or empty for automatic discovery.
	DLSSDirOverride string
	FSRDirOverride  string

	Title               TitleInfo
	SettingsFile        string
	MenuStyleFile       string
	DLSS5File           string
	TitleDir            string
	ControlsSearch      []string
	ControlsIni         string // first readable candidate, or "" when none
	ControlsFound       bool
	ControlsDefaultSave string
	ControlsEffective   string

	// Provenance and migration state, following folders.rs.
	HomeOutside      bool
	DataOutside      bool
	CacheOutside     bool
	PickedHome       string
	PickedCache      string
	MoveHomeFrom     string
	MoveCacheFrom    string
	MigrationPending bool
	MigrationFailed  bool
	CacheMovePending bool
	HomeFromDefault  bool
	CacheFromDefault bool
	Notes            []string
}

type foldersLine struct {
	Key   string
	Value string
}

// parseFolders mirrors folders::parse: key=value lines, trimmed, comment keys
// starting with '#' skipped, the last line of a key wins.
func parseFolders(text string) []foldersLine {
	var all []foldersLine
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		eq := strings.IndexByte(line, '=')
		if eq < 0 {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		v := strings.TrimSpace(line[eq+1:])
		if strings.HasPrefix(k, "#") {
			continue
		}
		out := all[:0]
		for _, old := range all {
			if old.Key != k {
				out = append(out, old)
			}
		}
		all = append(out, foldersLine{Key: k, Value: v})
	}
	return all
}

func folderValue(lines []foldersLine, key string) string {
	for _, l := range lines {
		if l.Key == key {
			return l.Value
		}
	}
	return ""
}

func outside(env Env, variable string) bool {
	marker := PickedDataVar
	switch variable {
	case HomeVar:
		marker = PickedHomeVar
	case CacheVar:
		marker = PickedCacheVar
	}
	if !env.Has(variable) {
		return false
	}
	return env.Get(marker) != "1"
}

func defaultBase(env Env) string {
	if v := envPathValue(env, "LOCALAPPDATA"); v != "" {
		return v
	}
	if v := envPathValue(env, "XDG_CACHE_HOME"); v != "" {
		return v
	}
	if v := envPathValue(env, "HOME"); v != "" {
		return joinPath(v, ".cache")
	}
	return ""
}

func defaultDir(env Env, name string) string {
	base := defaultBase(env)
	if base == "" {
		return ""
	}
	return joinPath(base, "darner", name)
}

// checkHomeCopy mirrors the failure conditions of folders::copy_home without
// copying or creating anything.
func checkHomeCopy(from, to string) error {
	if from == "" {
		return errors.New("no source folder")
	}
	if isWithin(to, from) {
		if isWithin(from, to) {
			return nil
		}
		return fmt.Errorf("the picked home %s is inside the old home", to)
	}
	st, err := os.Stat(from)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return fmt.Errorf("%s is not a directory", from)
	}
	if st, err := os.Stat(to); err == nil && !st.IsDir() {
		return fmt.Errorf("%s is not a directory", to)
	}
	// The source has to be listable, as read_dir in copy_home.
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Readdirnames(1); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// ResolvePaths resolves Darner's folders following crates/darner-core/src/folders.rs
// and config.rs, without running darner.exe or modifying any file.
func ResolvePaths(opts ResolveOptions) Paths {
	env := opts.Env
	if env == nil {
		env = SystemEnv()
	}
	p := Paths{Env: env, DarnerExe: opts.DarnerExe, GameDir: opts.GameDir}
	if opts.DarnerExe != "" {
		p.DarnerDir = dirPath(opts.DarnerExe)
	}
	if p.GameDir != "" {
		p.GameExe = joinPath(p.GameDir, GameExeName)
	}

	local := envPathValue(env, "LOCALAPPDATA")
	p.LocalAppData = local
	if local != "" {
		p.FoldersFile = joinPath(local, "darner", FoldersFile)
	}
	defaultHome := ""
	if base := defaultBase(env); base != "" {
		defaultHome = joinPath(base, "darner")
	}

	independent := strings.TrimSpace(opts.IndependentDir)
	p.IndependentDir = independent
	p.ModsDirOverride = strings.TrimSpace(opts.ModsDirOverride)
	p.DLSSDirOverride = strings.TrimSpace(opts.DLSSDirOverride)
	p.FSRDirOverride = strings.TrimSpace(opts.FSRDirOverride)
	if independent != "" {
		// Independent directory: the selected folder is the Darner root and
		// home. exe, home contents, data and cache-next all live under it;
		// LaunchEnv points Darner at it via DARNER_HOME/CACHE_DIR/DATA_DIR.
		exe := strings.TrimSpace(opts.DarnerExe)
		if exe == "" || !samePath(dirPath(exe), independent) {
			exe = joinPath(independent, DarnerExeName)
		}
		p.DarnerExe = exe
		p.DarnerDir = dirPath(exe)
		if p.GameDir == "" {
			if v := envPathValue(env, GameDirVar); v != "" {
				p.GameDir = v
			}
		}
		if p.GameDir != "" {
			p.GameExe = joinPath(p.GameDir, GameExeName)
		}
		p.Home = independent
		p.DataDir = joinPath(independent, "data")
		p.CacheDir = joinPath(independent, CacheInHomeName)
		p.Notes = append(p.Notes, i18n.T("独立目录模式：")+independent)
	} else {
		var lines []foldersLine
		if p.FoldersFile != "" {
			if b, err := os.ReadFile(p.FoldersFile); err == nil {
				lines = parseFolders(string(b))
			}
		}

		homeOutside := outside(env, HomeVar)
		dataOutside := outside(env, DataVar)
		cacheOutside := outside(env, CacheVar)
		p.HomeOutside, p.DataOutside, p.CacheOutside = homeOutside, dataOutside, cacheOutside

		pickedHome := folderValue(lines, HomeVar)
		pickedCache := folderValue(lines, CacheVar)
		if pickedHome != "" {
			p.PickedHome = pickedHome
		}
		if pickedCache != "" {
			p.PickedCache = pickedCache
		}

		home := ""
		if homeOutside {
			home = envPathValue(env, HomeVar)
		} else if pickedHome != "" {
			home = pickedHome
		} else {
			home = defaultHome
			p.HomeFromDefault = true
		}
		homeFrom := ""
		if !homeOutside {
			homeFrom = folderValue(lines, MoveHomeFromVar)
		}
		cacheFrom := folderValue(lines, MoveCacheFromVar)
		if cacheOutside || !(pickedCache != "" || !homeOutside) {
			cacheFrom = ""
		}
		p.MoveHomeFrom = homeFrom
		p.MoveCacheFrom = cacheFrom

		if homeFrom != "" && !samePath(homeFrom, home) {
			p.MigrationPending = true
			copyFn := opts.CopyHome
			if copyFn == nil {
				copyFn = checkHomeCopy
			}
			if err := copyFn(homeFrom, home); err != nil {
				// folders.rs: copying failed — use the old home for this run and
				// retry on the next start.
				p.MigrationFailed = true
				home = homeFrom
				p.Notes = append(p.Notes, fmt.Sprintf(i18n.T("Darner 目录迁移失败（%v），本次沿用旧目录 %s，下次启动重试。"), err, homeFrom))
			}
		}
		p.Home = home

		inHome := pickedHome != "" || homeOutside || p.MigrationFailed
		if dataOutside {
			p.DataDir = envPathValue(env, DataVar)
		} else if inHome {
			p.DataDir = joinPath(home, "data")
		} else {
			p.DataDir = defaultDir(env, "data")
		}

		if cacheOutside {
			p.CacheDir = envPathValue(env, CacheVar)
		} else if pickedCache != "" {
			p.CacheDir = pickedCache
		} else if inHome {
			p.CacheDir = joinPath(home, CacheInHomeName)
		} else {
			p.CacheDir = defaultDir(env, CacheInHomeName)
			p.CacheFromDefault = true
		}
		if p.MigrationFailed && pickedCache == "" {
			// folders.rs: a cache that follows the home waits with it and is not
			// attempted while the home copy is retrying.
			cacheFrom = ""
		}
		p.MoveCacheFrom = cacheFrom
		p.CacheMovePending = cacheFrom != "" && !samePath(cacheFrom, p.CacheDir)
		if p.CacheMovePending {
			p.Notes = append(p.Notes, fmt.Sprintf(i18n.T("着色器缓存待迁移：%s → %s（迁移失败时保留旧目录，但本次仍使用新缓存目录）。"), cacheFrom, p.CacheDir))
		}
	}

	// TitleID from <gameDir>/MicrosoftGame.config, with Darner's hard-coded
	// fallback (run.rs:427-449).
	titleDir := p.GameDir
	if titleDir == "" && p.DarnerDir != "" {
		titleDir = p.DarnerDir
	}
	p.TitleDir = titleDir
	p.Title = ReadTitle(titleDir)
	if p.Title.Fallback {
		p.Notes = append(p.Notes, fmt.Sprintf(i18n.T("未从 MicrosoftGame.config 读到 TitleId（%s），回退为 %s。"), p.Title.Reason, DefaultTitleID))
	}

	if p.DataDir != "" {
		idDir := joinPath(p.DataDir, p.Title.ID)
		p.SettingsFile = joinPath(idDir, SettingsFileName)
		p.MenuStyleFile = joinPath(idDir, MenuStyleFileName)
		p.DLSS5File = joinPath(idDir, DLSS5FileName)
	}
	if opts.DataDirOverride != "" {
		p.DataDir = opts.DataDirOverride
		p.Notes = append(p.Notes, i18n.T("数据目录使用手动选择：")+p.DataDir)
	}
	if opts.CacheDirOverride != "" {
		p.CacheDir = opts.CacheDirOverride
		p.Notes = append(p.Notes, i18n.T("缓存目录使用手动选择：")+p.CacheDir)
	}
	if opts.DataDirOverride != "" {
		idDir := joinPath(p.DataDir, p.Title.ID)
		p.SettingsFile = joinPath(idDir, SettingsFileName)
		p.MenuStyleFile = joinPath(idDir, MenuStyleFileName)
		p.DLSS5File = joinPath(idDir, DLSS5FileName)
	}

	// controls.ini: six-level search order from mouse.rs:1704-1723 plus
	// default_controls_save_path (mouse.rs:1380-1397).
	controlsExplicit := envPathValue(env, "DARNER_CONTROLS_INI")
	cwd := opts.Cwd
	if cwd == "" {
		cwd = p.DarnerDir
	}
	var candidates []string
	if opts.ControlsIniOverride != "" {
		controlsExplicit = opts.ControlsIniOverride
		p.Notes = append(p.Notes, i18n.T("controls.ini 使用手动选择：")+controlsExplicit)
	}
	if controlsExplicit != "" {
		candidates = append(candidates, controlsExplicit)
	}
	if p.DarnerDir != "" {
		root := dirPath(p.DarnerDir)
		if root != "" {
			candidates = append(candidates, joinPath(root, ControlsFileName))
			candidates = append(candidates, joinPath(root, "data", DefaultTitleID, ControlsFileName))
		}
		candidates = append(candidates, joinPath(p.DarnerDir, ControlsFileName))
	}
	if cwd != "" {
		candidates = append(candidates, joinPath(cwd, ControlsFileName))
	}
	if p.SettingsFile != "" {
		candidates = append(candidates, joinPath(dirPath(p.SettingsFile), ControlsFileName))
	}
	seen := map[string]bool{}
	for _, c := range candidates {
		key := normPathKey(c)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		p.ControlsSearch = append(p.ControlsSearch, c)
	}
	for _, c := range p.ControlsSearch {
		if st, err := os.Stat(c); err == nil && st.Mode().IsRegular() {
			p.ControlsIni = c
			p.ControlsFound = true
			break
		}
	}
	if controlsExplicit != "" {
		p.ControlsDefaultSave = controlsExplicit
	} else if p.DarnerDir != "" {
		if strings.EqualFold(basePath(p.DarnerDir), "bin") {
			p.ControlsDefaultSave = joinPath(dirPath(p.DarnerDir), ControlsFileName)
		} else {
			p.ControlsDefaultSave = joinPath(p.DarnerDir, ControlsFileName)
		}
	} else {
		p.ControlsDefaultSave = ControlsFileName
	}
	if p.ControlsFound {
		p.ControlsEffective = p.ControlsIni
	} else {
		p.ControlsEffective = p.ControlsDefaultSave
	}
	return p
}

// ReadTitle reads MicrosoftGame.config in dir like runtime.rs: elements are
// addressed by path (Game/TitleId); missing, unparseable or zero TitleId
// falls back to 7952987A, as run.rs does.
func ReadTitle(dir string) TitleInfo {
	fallback := TitleInfo{ID: DefaultTitleID, Fallback: true, Reason: i18n.T("MicrosoftGame.config 不存在")}
	if dir == "" {
		fallback.Reason = i18n.T("未定位游戏目录")
		return fallback
	}
	path := joinPath(dir, "MicrosoftGame.config")
	b, err := os.ReadFile(path)
	if err != nil {
		return fallback
	}
	fallback.Reason = i18n.T("MicrosoftGame.config 中没有有效的 Game/TitleId")
	elements := parseManifestElements(strings.TrimPrefix(string(b), "\uFEFF"))
	idText := ""
	for _, el := range elements {
		if el.Path == "Game/TitleId" {
			idText = el.Text
			break
		}
	}
	if idText == "" {
		return fallback
	}
	var id uint32
	if _, err := fmt.Sscanf(idText, "%x", &id); err != nil || id == 0 {
		return fallback
	}
	return TitleInfo{ID: fmt.Sprintf("%08X", id), FromManifest: true}
}

type manifestElement struct {
	Path string
	Text string
}

// parseManifestElements mirrors runtime.rs:144-176: comments, CDATA,
// declarations and attributes are skipped; each element's trimmed text up to
// its first child is recorded with its path from the root; predefined
// entities are decoded.
func parseManifestElements(text string) []manifestElement {
	var out []manifestElement
	var path []string
	rest := text
	for {
		open := strings.IndexByte(rest, '<')
		if open < 0 {
			break
		}
		rest = rest[open:]
		var end int
		if strings.HasPrefix(rest, "<!--") {
			if i := strings.Index(rest, "-->"); i >= 0 {
				end = i + 3
			}
		} else if strings.HasPrefix(rest, "<![CDATA[") {
			if i := strings.Index(rest, "]]>"); i >= 0 {
				end = i + 3
			}
		} else {
			if i := strings.IndexByte(rest, '>'); i >= 0 {
				end = i + 1
			}
		}
		if end == 0 {
			break
		}
		tag := rest[1 : end-1]
		rest = rest[end:]
		if tag == "" || strings.HasPrefix(tag, "!") || strings.HasPrefix(tag, "?") {
			continue
		}
		if strings.HasPrefix(tag, "/") {
			name := strings.TrimSpace(tag[1:])
			for i := len(path) - 1; i >= 0; i-- {
				if path[i] == name {
					path = path[:i]
					break
				}
			}
			continue
		}
		closed := strings.HasSuffix(tag, "/")
		fields := strings.Fields(strings.TrimSuffix(tag, "/"))
		name := ""
		if len(fields) > 0 {
			name = fields[0]
		}
		path = append(path, name)
		next := strings.IndexByte(rest, '<')
		body := rest
		if next >= 0 {
			body = rest[:next]
		}
		body = strings.TrimSpace(body)
		for _, rep := range [][2]string{{"&lt;", "<"}, {"&gt;", ">"}, {"&quot;", `"`}, {"&apos;", "'"}, {"&amp;", "&"}} {
			body = strings.ReplaceAll(body, rep[0], rep[1])
		}
		out = append(out, manifestElement{Path: strings.Join(path, "/"), Text: body})
		if closed {
			path = path[:len(path)-1]
		}
	}
	return out
}

// ValidateDarnerExe checks that the selected path is darner.exe itself.
// Only the exact name darner.exe is accepted (case-insensitive): versioned
// group-file names such as darner-v2026.12.24.04.exe must be renamed first,
// so users do not mistake them for the original file name.
func ValidateDarnerExe(path string) error {
	if path == "" {
		return errors.New(i18n.T("未选择 darner.exe"))
	}
	st, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf(i18n.T("无法读取 %s：%w"), path, err)
	}
	if st.IsDir() {
		return fmt.Errorf(i18n.T("%s 是目录，不是 darner.exe"), path)
	}
	if !strings.EqualFold(basePath(path), DarnerExeName) {
		return fmt.Errorf(i18n.T("Darner 本体文件名必须是 darner.exe（当前为 %s）：请把文件改名为 darner.exe 后重新选择"), basePath(path))
	}
	if IsNativeGeneratedExe(path) {
		return errors.New(i18n.T("选中的是 native 文件夹内生成的游戏程序，不是 Darner 本体：请选择外层的 darner.exe"))
	}
	if runtime.GOOS != "windows" && st.Mode()&0o111 == 0 {
		return fmt.Errorf(i18n.T("%s 没有可执行权限"), path)
	}
	return nil
}

// IsNativeGeneratedExe reports whether path looks like the generated game
// program inside the native folder rather than the outer Darner binary:
// the parent folder is named "native", or generated-program marker files
// sit beside it. Selecting it breaks the launch environment.
func IsNativeGeneratedExe(path string) bool {
	dir := dirPath(path)
	if strings.EqualFold(basePath(dir), "native") {
		return true
	}
	for _, marker := range []string{"darner_native.dll", "prepared.txt", "render.pack"} {
		if fileExists(joinPath(dir, marker)) {
			return true
		}
	}
	return false
}

// DiscoverGameDir finds game_scarlett_master.exe beside darner.exe first,
// then in DARNER_GAME_DIR (bare_start.rs:33-47). When no folder actually
// contains the executable it returns ("", ""): returning the exe folder as a
// guess made callers record an empty GameDir that later suppressed
// independent-directory detection (exeDir == GameDir).
func DiscoverGameDir(darnerExe string, env Env) (gameDir, gameExe string) {
	places := []string{}
	if darnerExe != "" {
		places = append(places, dirPath(darnerExe))
	}
	if env != nil {
		if v := envPathValue(env, GameDirVar); v != "" {
			places = append(places, v)
		}
	} else if v := envPathValue(SystemEnv(), GameDirVar); v != "" {
		places = append(places, v)
	}
	for _, dir := range places {
		if dir == "" {
			continue
		}
		exe := joinPath(dir, GameExeName)
		if fileExists(exe) {
			return dir, exe
		}
	}
	return "", ""
}
