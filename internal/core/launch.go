package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// LaunchArgs returns the command line for starting the game: the explicit
// `run <gameExe> --execute` form, which main.rs::plays recognizes as the
// native start. It is the same command Darner's bare start would build, but
// passing the validated game executable avoids bare_start.rs's beside-exe
// search picking another copy (and keeps the start from waiting on Enter in
// a hidden console when the game is missing). Adding options such as
// --console selects the console profile; the launcher leaves it to
// menu_style.ini instead of the command line.
func LaunchArgs(gameExe string) []string {
	gameExe = strings.TrimSpace(gameExe)
	if gameExe == "" {
		return nil
	}
	return []string{"run", gameExe, "--execute"}
}

// PreloadArgs returns the precompile command arguments. `darner.exe --preload`
// alone is an old shortcut for a bare launch (starts_bare in main.rs), NOT
// precompilation; the command is the `preload` subcommand. Passing the game
// executable uses its pipeline folder and preload settings (run.rs::settings_file).
func PreloadArgs(gameExe string) []string {
	if strings.TrimSpace(gameExe) == "" {
		return []string{"preload"}
	}
	return []string{"preload", gameExe}
}

// StartProcess starts exe with exactly args, working directory fixed to cwd
// (darner.exe's own folder unless given), and reaps it in a goroutine.
func StartProcess(exe string, args []string, cwd string) (int, error) {
	return StartProcessEnv(exe, args, cwd, nil)
}

// StartProcessEnv is StartProcess with an explicit environment (nil inherits
// the current process environment). Use LaunchEnv(paths) to build the
// environment for an independent-directory installation.
func StartProcessEnv(exe string, args []string, cwd string, env []string) (int, error) {
	if cwd == "" {
		cwd = dirPath(exe)
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = cwd
	cmd.Env = env
	// darner.exe is a console program: without this a black console window
	// stays on screen for the whole game session.
	hideCommandWindow(cmd)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	started := time.Now()
	go func() {
		err := cmd.Wait()
		recordLaunchExit(LaunchExit{PID: pid, StartedAt: started, ExitedAt: time.Now(), Err: err})
	}()
	return pid, nil
}

// LaunchGame starts darner.exe with the validated game executable and cwd
// fixed to darner.exe's own directory. It refuses to launch when the game
// directory or game_scarlett_master.exe is unknown, instead of letting Darner
// search for it (an independent directory has no game beside darner.exe).
func LaunchGame(darnerExe string) (int, error) {
	p, cfg, err := resolveLaunch(darnerExe, "")
	if err != nil {
		return 0, err
	}
	env := withoutPickedMarkers(launchEnvWithConfig(p, cfg))
	return StartProcessEnv(p.DarnerExe, LaunchArgs(p.GameExe), dirPath(p.DarnerExe), env)
}

// LaunchGameEnv is LaunchGame with extraEnv overlaid on the environment.
// In independent-directory mode LaunchEnv(paths) is included automatically
// and extraEnv (e.g. DARNER_NO_MODS=1) overlays it; outside independent mode
// DARNER_GAME_DIR and manual data/cache overrides are injected so Darner uses
// the same folders as the launcher.
func LaunchGameEnv(darnerExe string, extraEnv []string) (int, error) {
	p, cfg, err := resolveLaunch(darnerExe, "")
	if err != nil {
		return 0, err
	}
	env := mergeEnv(launchEnvWithConfig(p, cfg), extraEnv)
	env = withLaunchPathsEnv(env, p)
	env = withSelectedModsDir(env, launchModsDir(p, cfg))
	env = withoutPickedMarkers(env)
	return StartProcessEnv(p.DarnerExe, LaunchArgs(p.GameExe), dirPath(p.DarnerExe), env)
}

// LaunchPreload starts `darner.exe preload [gameExe]` with cwd fixed to
// darner.exe's directory. Independent-directory installations get LaunchEnv
// injected automatically. A missing game executable is refused: preloading
// without it silently uses the default pipeline folder instead of the game's.
func LaunchPreload(darnerExe, gameExe string) (int, error) {
	p, cfg, err := resolveLaunch(darnerExe, gameExe)
	if err != nil {
		return 0, err
	}
	env := withoutPickedMarkers(launchEnvWithConfig(p, cfg))
	return StartProcessEnv(p.DarnerExe, PreloadArgs(p.GameExe), dirPath(p.DarnerExe), env)
}

// LaunchPreloadEnv is LaunchPreload with extraEnv overlaid on the environment
// (e.g. LaunchEnv(paths)).
func LaunchPreloadEnv(darnerExe, gameExe string, extraEnv []string) (int, error) {
	p, cfg, err := resolveLaunch(darnerExe, gameExe)
	if err != nil {
		return 0, err
	}
	env := mergeEnv(launchEnvWithConfig(p, cfg), extraEnv)
	env = withLaunchPathsEnv(env, p)
	env = withSelectedModsDir(env, launchModsDir(p, cfg))
	env = withoutPickedMarkers(env)
	return StartProcessEnv(p.DarnerExe, PreloadArgs(p.GameExe), dirPath(p.DarnerExe), env)
}

// resolveLaunch resolves paths and the launcher config for an exe-only
// launch, then validates that both darner.exe and the game executable exist.
// It loads the config from the same location the UI uses (see
// loadLaunchConfig), resolves the game directory from config, discovery or
// the environment, and never falls back to an unvalidated bare launch.
func resolveLaunch(exe, gameExe string) (Paths, LauncherConfig, error) {
	exe = strings.TrimSpace(exe)
	if exe == "" {
		return Paths{}, LauncherConfig{}, errors.New(i18n.T("未定位 darner.exe，无法启动"))
	}
	if st, err := os.Stat(exe); err != nil {
		return Paths{}, LauncherConfig{}, fmt.Errorf(i18n.T("无法读取 darner.exe %s：%w"), exe, err)
	} else if st.IsDir() {
		return Paths{}, LauncherConfig{}, fmt.Errorf(i18n.T("%s 是目录，不是 darner.exe"), exe)
	}
	exeDir := dirPath(exe)
	env := SystemEnv()
	cfg, _ := loadLaunchConfig(env, exeDir)

	independent := ""
	if strings.TrimSpace(cfg.IndependentDir) != "" && samePath(cfg.IndependentDir, exeDir) {
		independent = strings.TrimSpace(cfg.IndependentDir)
	} else if hasIndependentLayout(exeDir) {
		independent = exeDir
	}

	gameDir := ""
	if strings.TrimSpace(gameExe) != "" {
		gameDir = dirPath(strings.TrimSpace(gameExe))
	} else {
		gameDir = normalizeGameDir(cfg.GameDir)
		if gameDir == "" {
			if d, ge := DiscoverGameDir(exe, env); d != "" && ge != "" {
				gameDir = d
			}
		}
		if gameDir == "" {
			gameDir = envPathValue(env, GameDirVar)
		}
	}

	opts := ResolveOptions{
		Env:                 env,
		DarnerExe:           exe,
		GameDir:             gameDir,
		Cwd:                 exeDir,
		ControlsIniOverride: strings.TrimSpace(cfg.ControlsIni),
		ModsDirOverride:     strings.TrimSpace(cfg.ModsDir),
		DLSSDirOverride:     strings.TrimSpace(cfg.DLSSDir),
		FSRDirOverride:      strings.TrimSpace(cfg.FSRDir),
		DataDirOverride:     existingDirOverride(cfg.DataDir),
		CacheDirOverride:    existingDirOverride(cfg.CacheDir),
	}
	if independent != "" {
		opts.IndependentDir = independent
	}
	p := ResolvePaths(opts)
	p, err := normalizeLaunchPaths(p)
	if err != nil {
		return Paths{}, cfg, err
	}
	return p, cfg, nil
}

func normalizeGameDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	if fi, err := os.Stat(dir); err == nil && !fi.IsDir() {
		return dirPath(dir)
	}
	return dir
}

// normalizeLaunchPaths fills in GameDir/GameExe and refuses to launch when
// either the Darner executable or the game executable is missing. Refusing
// here is what keeps an unknown GameDir from becoming an empty
// DARNER_GAME_DIR and a silent bare start that cannot find the game.
func normalizeLaunchPaths(p Paths) (Paths, error) {
	p.DarnerExe = strings.TrimSpace(p.DarnerExe)
	if p.DarnerExe == "" {
		return p, errors.New(i18n.T("未定位 darner.exe，无法启动"))
	}
	if st, err := os.Stat(p.DarnerExe); err != nil {
		return p, fmt.Errorf(i18n.T("未找到 darner.exe：%s（%v）"), p.DarnerExe, err)
	} else if st.IsDir() {
		return p, fmt.Errorf(i18n.T("%s 是目录，不是 darner.exe"), p.DarnerExe)
	}
	if !strings.EqualFold(basePath(p.DarnerExe), DarnerExeName) {
		return p, fmt.Errorf(i18n.T("Darner 本体文件名必须是 darner.exe（当前为 %s）：请改名后重新选择"), basePath(p.DarnerExe))
	}
	p.GameDir = strings.TrimSpace(p.GameDir)
	p.GameExe = strings.TrimSpace(p.GameExe)
	if p.GameExe != "" {
		p.GameDir = dirPath(p.GameExe)
	} else if p.GameDir == "" {
		env := p.Env
		if env == nil {
			env = SystemEnv()
		}
		if v := envPathValue(env, GameDirVar); v != "" {
			p.GameDir = v
		}
	}
	if p.GameDir == "" {
		return p, errors.New(i18n.T("未定位游戏目录，无法启动：请先选择包含 ") + GameExeName + i18n.T(" 的游戏目录"))
	}
	if p.GameExe == "" {
		p.GameExe = joinPath(p.GameDir, GameExeName)
	}
	if !strings.EqualFold(basePath(p.GameExe), GameExeName) {
		return p, fmt.Errorf(i18n.T("游戏程序必须是 %s：%s（请重新选择游戏目录）"), GameExeName, p.GameExe)
	}
	if !fileExists(p.GameExe) {
		return p, fmt.Errorf(i18n.T("游戏目录中未找到 %s：%s（请重新选择游戏目录）"), GameExeName, joinPath(p.GameDir, GameExeName))
	}
	if size, ok := fileSize(p.DarnerExe); ok && size == 0 {
		return p, fmt.Errorf(i18n.T("darner.exe 是空文件（下载不完整）：%s，请重新下载"), p.DarnerExe)
	}
	if p.DarnerDir == "" {
		p.DarnerDir = dirPath(p.DarnerExe)
	}
	return p, nil
}

// inferIndependentPaths recognises an independent-directory installation for
// legacy callers that only pass an exe path. It first consults the launcher
// config (using the same location order as the UI; IndependentDir matching
// the exe folder); if no config matches, independent-layout markers beside
// the exe (data/, cache-next/, the move log or feature folders, and no
// game_scarlett_master.exe there) are also treated as independent. It never
// creates or modifies files.
func inferIndependentPaths(exe, gameExe string) (Paths, bool) {
	exe = strings.TrimSpace(exe)
	exeDir := dirPath(exe)
	if exeDir == "" {
		return Paths{}, false
	}
	env := SystemEnv()
	cfg, exists := loadLaunchConfig(env, exeDir)
	if exists && strings.TrimSpace(cfg.IndependentDir) != "" && samePath(cfg.IndependentDir, exeDir) {
		gameDir := normalizeGameDir(cfg.GameDir)
		if strings.TrimSpace(gameExe) != "" {
			gameDir = dirPath(strings.TrimSpace(gameExe))
		} else if gameDir == "" {
			if d, ge := DiscoverGameDir(exe, env); d != "" && ge != "" {
				gameDir = d
			}
		}
		p := ResolvePaths(ResolveOptions{
			Env:              env,
			DarnerExe:        exe,
			GameDir:          gameDir,
			Cwd:              exeDir,
			IndependentDir:   strings.TrimSpace(cfg.IndependentDir),
			ModsDirOverride:  strings.TrimSpace(cfg.ModsDir),
			DLSSDirOverride:  strings.TrimSpace(cfg.DLSSDir),
			FSRDirOverride:   strings.TrimSpace(cfg.FSRDir),
			DataDirOverride:  existingDirOverride(cfg.DataDir),
			CacheDirOverride: existingDirOverride(cfg.CacheDir),
		})
		return p, true
	}
	if !hasIndependentLayout(exeDir) {
		return Paths{}, false
	}
	if strings.TrimSpace(gameExe) != "" && samePath(dirPath(gameExe), exeDir) {
		// Still a normal beside-the-game installation; never inject just
		// because the game folder happens to contain a data directory.
		return Paths{}, false
	}
	gameDir := ""
	if strings.TrimSpace(gameExe) != "" {
		gameDir = dirPath(strings.TrimSpace(gameExe))
	} else if exists && strings.TrimSpace(cfg.GameDir) != "" {
		// The launcher's own config is the source of the game folder; the
		// process environment normally has no DARNER_GAME_DIR, and an empty
		// value makes Darner look beside its exe again.
		gameDir = normalizeGameDir(cfg.GameDir)
	} else {
		if d, ge := DiscoverGameDir(exe, env); d != "" && ge != "" {
			gameDir = d
		} else {
			gameDir = envPathValue(env, GameDirVar)
		}
	}
	p := ResolvePaths(ResolveOptions{
		Env:             env,
		DarnerExe:       exe,
		GameDir:         gameDir,
		Cwd:             exeDir,
		IndependentDir:  exeDir,
		ModsDirOverride: strings.TrimSpace(cfg.ModsDir),
	})
	return p, true
}

// LaunchGameWithPaths starts darner.exe with the explicit game executable
// using paths.DarnerExe and an environment that carries paths (LaunchEnv in
// independent mode, DARNER_GAME_DIR otherwise). It refuses to start when the
// game directory or game executable is missing.
func LaunchGameWithPaths(paths Paths, extraEnv ...string) (int, error) {
	p, err := normalizeLaunchPaths(paths)
	if err != nil {
		return 0, err
	}
	env := mergeEnv(baseEnvForPaths(p), extraEnv)
	env = withLaunchPathsEnv(env, p)
	env = withSelectedModsDir(env, p.ModsDirOverride)
	env = withoutPickedMarkers(env)
	return StartProcessEnv(p.DarnerExe, LaunchArgs(p.GameExe), dirPath(p.DarnerExe), env)
}

// LaunchPreloadWithPaths starts `darner.exe preload [gameExe]` using
// paths.DarnerExe, paths.GameExe and paths' environment. It refuses to start
// when the game executable is missing.
func LaunchPreloadWithPaths(paths Paths, extraEnv ...string) (int, error) {
	p, err := normalizeLaunchPaths(paths)
	if err != nil {
		return 0, err
	}
	env := mergeEnv(baseEnvForPaths(p), extraEnv)
	env = withLaunchPathsEnv(env, p)
	env = withSelectedModsDir(env, p.ModsDirOverride)
	env = withoutPickedMarkers(env)
	return StartProcessEnv(p.DarnerExe, PreloadArgs(p.GameExe), dirPath(p.DarnerExe), env)
}

// LaunchEnv returns the environment for launching darner.exe, running its
// tools, or verifying an installation. In independent-directory mode it
// starts from os.Environ() and replaces DARNER_HOME, DARNER_CACHE_DIR,
// DARNER_DATA_DIR and (when known) DARNER_GAME_DIR with the independent
// locations. It strips any inherited DARNER_*_PICKED markers and never sets
// them, so Darner treats the four variables as set from outside and never
// overrides them from folders.txt. Outside independent mode it returns
// os.Environ() with only stale DARNER_*_PICKED markers removed. In both
// modes a selected mods folder (Paths.ModsDirOverride) is injected as
// DARNER_MODS_DIR, replacing any inherited value.
func LaunchEnv(paths Paths) []string {
	base := withSelectedSDKDirs(withSelectedModsDir(os.Environ(), paths.ModsDirOverride), paths.DLSSDirOverride, paths.FSRDirOverride)
	ind := strings.TrimSpace(paths.IndependentDir)
	if ind == "" {
		return withoutPickedMarkers(base)
	}
	home := strings.TrimSpace(paths.Home)
	if home == "" {
		home = ind
	}
	cache := strings.TrimSpace(paths.CacheDir)
	if cache == "" {
		cache = joinPath(home, CacheInHomeName)
	}
	data := strings.TrimSpace(paths.DataDir)
	if data == "" {
		data = joinPath(home, "data")
	}
	game := strings.TrimSpace(paths.GameDir)
	drop := map[string]bool{
		PickedHomeVar: true, PickedCacheVar: true, PickedDataVar: true,
		GameDirVar: true, HomeVar: true, CacheVar: true, DataVar: true,
	}
	out := make([]string, 0, len(base)+4)
	for _, kv := range base {
		key := kv
		if i := strings.IndexByte(kv, '='); i > 0 {
			key = kv[:i]
		}
		if drop[strings.ToUpper(key)] {
			continue
		}
		out = append(out, kv)
	}
	if game != "" {
		out = append(out, GameDirVar+"="+game)
	}
	out = append(out, HomeVar+"="+home, CacheVar+"="+cache, DataVar+"="+data)
	return out
}

// withLaunchPathsEnv re-asserts the resolved game/home/data/cache folders
// after an extraEnv overlay, so a stray or empty DARNER_GAME_DIR/DARNER_HOME
// in extraEnv can never send Darner to the wrong (or an empty) folder.
func withLaunchPathsEnv(env []string, p Paths) []string {
	var kv []string
	if g := strings.TrimSpace(p.GameDir); g != "" {
		kv = append(kv, GameDirVar+"="+g)
	}
	if strings.TrimSpace(p.IndependentDir) != "" {
		home := strings.TrimSpace(p.Home)
		if home == "" {
			home = strings.TrimSpace(p.IndependentDir)
		}
		cache := strings.TrimSpace(p.CacheDir)
		if cache == "" {
			cache = joinPath(home, CacheInHomeName)
		}
		data := strings.TrimSpace(p.DataDir)
		if data == "" {
			data = joinPath(home, "data")
		}
		kv = append(kv, HomeVar+"="+home, CacheVar+"="+cache, DataVar+"="+data)
	}
	if len(kv) == 0 {
		return env
	}
	return mergeEnv(env, kv)
}

// launchModsDir returns the selected mods folder for a launch from paths or
// the launcher config, or "" for automatic mode.
func launchModsDir(p Paths, cfg LauncherConfig) string {
	if v := strings.TrimSpace(p.ModsDirOverride); v != "" {
		return v
	}
	return strings.TrimSpace(cfg.ModsDir)
}

// withSelectedModsDir replaces any DARNER_MODS_DIR entry (case-insensitive)
// with the selected folder. It is applied last so an extraEnv overlay cannot
// overwrite the folder chosen in config.json.
func withSelectedModsDir(env []string, dir string) []string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return env
	}
	env = stripEnvKeys(env, ModsDirVar)
	return append(env, ModsDirVar+"="+dir)
}

// existingDirOverride returns a manual folder only while it still
// exists; stale selections fall back to automatic discovery.
func existingDirOverride(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir != "" && !dirExists(dir) {
		return ""
	}
	return dir
}

// sdkDirOverride prefers the resolved Paths value, then the config value.
func sdkDirOverride(fromPaths, fromCfg string) string {
	if v := strings.TrimSpace(fromPaths); v != "" {
		return v
	}
	return strings.TrimSpace(fromCfg)
}

// withSelectedSDKDirs injects user-selected DLSS/FSR SDK folders as
// DARNER_DLSS_PATH / DARNER_FSR_PATH, replacing inherited values. A stale
// selection (folder gone) is not injected, matching EnvCheck's fallback
// to automatic discovery.
func withSelectedSDKDirs(env []string, dlssDir, fsrDir string) []string {
	if v := strings.TrimSpace(dlssDir); v != "" && dirExists(v) {
		env = append(stripEnvKeys(env, "DARNER_DLSS_PATH"), "DARNER_DLSS_PATH="+v)
	}
	if v := strings.TrimSpace(fsrDir); v != "" && dirExists(v) {
		env = append(stripEnvKeys(env, "DARNER_FSR_PATH"), "DARNER_FSR_PATH="+v)
	}
	return env
}

// stripEnvKeys removes keys (case-insensitively) from a KEY=value list.
func stripEnvKeys(base []string, keys ...string) []string {
	if len(keys) == 0 {
		return base
	}
	drop := make(map[string]bool, len(keys))
	for _, k := range keys {
		drop[strings.ToUpper(k)] = true
	}
	out := make([]string, 0, len(base))
	for _, kv := range base {
		key := kv
		if i := strings.IndexByte(kv, '='); i > 0 {
			key = kv[:i]
		}
		if drop[strings.ToUpper(key)] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// withoutPickedMarkers strips inherited DARNER_*_PICKED markers so Darner
// never mistakes an inherited variable for one it set itself in folders::apply.
func withoutPickedMarkers(env []string) []string {
	return stripEnvKeys(env, PickedHomeVar, PickedCacheVar, PickedDataVar)
}

// launchEnvWithConfig builds the child environment for a resolved launch.
// Independent mode uses LaunchEnv(paths); outside independent mode it keeps
// the process environment (minus stale picked markers) and injects
// DARNER_GAME_DIR plus any manual data/cache directory overrides from the
// launcher config.
func launchEnvWithConfig(p Paths, cfg LauncherConfig) []string {
	if strings.TrimSpace(p.IndependentDir) != "" {
		return LaunchEnv(p)
	}
	base := withSelectedSDKDirs(withSelectedModsDir(withoutPickedMarkers(os.Environ()), launchModsDir(p, cfg)), sdkDirOverride(p.DLSSDirOverride, cfg.DLSSDir), sdkDirOverride(p.FSRDirOverride, cfg.FSRDir))
	if g := strings.TrimSpace(p.GameDir); g != "" {
		base = mergeEnv(base, []string{GameDirVar + "=" + g})
	}
	var overrides []string
	if v := strings.TrimSpace(cfg.DataDir); v != "" {
		overrides = append(overrides, DataVar+"="+v)
	}
	if v := strings.TrimSpace(cfg.CacheDir); v != "" {
		overrides = append(overrides, CacheVar+"="+v)
	}
	if len(overrides) > 0 {
		base = mergeEnv(base, overrides)
	}
	return base
}

// baseEnvForPaths is launchEnvWithConfig for callers that only have Paths.
func baseEnvForPaths(p Paths) []string {
	if strings.TrimSpace(p.IndependentDir) != "" {
		return LaunchEnv(p)
	}
	base := withSelectedSDKDirs(withSelectedModsDir(withoutPickedMarkers(os.Environ()), p.ModsDirOverride), p.DLSSDirOverride, p.FSRDirOverride)
	if g := strings.TrimSpace(p.GameDir); g != "" {
		base = mergeEnv(base, []string{GameDirVar + "=" + g})
	}
	return base
}

// mergeEnv overlays extra key=value entries on base, replacing existing keys
// in place (Windows keys are compared case-insensitively).
func mergeEnv(base, extra []string) []string {
	if len(extra) == 0 {
		return base
	}
	keyOf := func(k string) string {
		if runtime.GOOS == "windows" {
			return strings.ToUpper(k)
		}
		return k
	}
	out := make([]string, len(base))
	copy(out, base)
	idx := make(map[string]int, len(out))
	for i, kv := range out {
		if j := strings.IndexByte(kv, '='); j > 0 {
			idx[keyOf(kv[:j])] = i
		}
	}
	for _, kv := range extra {
		j := strings.IndexByte(kv, '=')
		if j <= 0 {
			continue
		}
		k := keyOf(kv[:j])
		if i, ok := idx[k]; ok {
			out[i] = kv
		} else {
			idx[k] = len(out)
			out = append(out, kv)
		}
	}
	return out
}

// ProbeVersion asks darner.exe --version with a short timeout and extracts the
// version string. `--version` is in main.rs asks_help, so it does not call
// folders::apply or migrate anything. On non-Windows it only succeeds for an
// executable that answers; failures return "未知".
func ProbeVersion(exe string) string {
	if p, ok := inferIndependentPaths(exe, ""); ok {
		return probeVersionEnv(exe, LaunchEnv(p))
	}
	return probeVersionEnv(exe, nil)
}

// ProbeVersionEnv is ProbeVersion with an explicit environment (nil inherits
// the current process environment).
func ProbeVersionEnv(exe string, env []string) string {
	return probeVersionEnv(exe, env)
}

// ProbeVersionWithPaths probes darner.exe with LaunchEnv(paths), so a
// verification probe never runs bare outside the independent directory.
func ProbeVersionWithPaths(paths Paths) string {
	return probeVersionEnv(paths.DarnerExe, LaunchEnv(paths))
}

func probeVersionEnv(exe string, env []string) string {
	if !fileExists(exe) {
		return i18n.T("未知")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--version")
	cmd.Dir = dirPath(exe)
	cmd.Env = env
	hideCommandWindow(cmd)
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		return i18n.T("未知")
	}
	release := ignoreProcessPID(cmd.Process.Pid)
	defer release()
	if err := cmd.Wait(); err != nil {
		return i18n.T("未知")
	}
	return ParseVersionOutput(out.String())
}

// ParseVersionOutput extracts a version from `darner --version` output.
func ParseVersionOutput(out string) string {
	lines := strings.Split(out, "\n")
	for _, line := range lines {
		l := strings.TrimSpace(line)
		if l == "" {
			continue
		}
		low := strings.ToLower(l)
		if strings.HasPrefix(low, "darner") {
			rest := strings.TrimSpace(l[len("darner"):])
			rest = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(rest), "version"))
			// Preserve original case of the version part after trimming.
			if idx := strings.Index(strings.ToLower(l), "version"); idx >= 0 {
				rest = strings.TrimSpace(l[idx+len("version"):])
			}
			if rest != "" {
				if !strings.HasPrefix(rest, "v") && !strings.HasPrefix(rest, "V") {
					rest = "v" + rest
				}
				return rest
			}
			return i18n.T("未知")
		}
		fields := strings.Fields(l)
		if len(fields) > 0 {
			return fields[len(fields)-1]
		}
	}
	return i18n.T("未知")
}

// GameProcessTargets returns the exact executable paths whose running process
// means the game (or precompiler) is active: darner.exe and the generated program's
// <darner dir>\native\darner.exe.
func GameProcessTargets(darnerExe string) []string {
	if darnerExe == "" {
		return nil
	}
	out := []string{normalizeExePath(darnerExe)}
	native := joinPath(dirPath(darnerExe), "native", "darner.exe")
	out = append(out, normalizeExePath(native))
	return out
}

func normalizeExePath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.ReplaceAll(p, "/", `\`)
	p = strings.TrimRight(p, `\`)
	return strings.ToLower(p)
}

// processInfo is one running process: its PID and full image path.
type processInfo struct {
	PID  int
	Path string
	// Name is the image file name, used only when Path could not be queried
	// (for example an elevated darner.exe seen from a non-admin launcher).
	Name string
}

// ignoredProcessPIDs holds launcher-spawned helper processes that must not be
// mistaken for the running game (for example `darner.exe --version` or a
// read-only tool). Preload/game processes are deliberately not ignored.
var ignoredProcessPIDs sync.Map

func ignoreProcessPID(pid int) func() {
	if pid <= 0 {
		return func() {}
	}
	ignoredProcessPIDs.Store(pid, struct{}{})
	return func() { ignoredProcessPIDs.Delete(pid) }
}

func processPIDIgnored(pid int) bool {
	if pid <= 0 {
		return false
	}
	_, ok := ignoredProcessPIDs.Load(pid)
	return ok
}

// MatchingGameProcesses filters full process image paths to those whose full
// path is darner.exe or native\darner.exe, excluding the launcher itself
// (selfExe). It is deliberately path-based, not name-based. selfPID is kept
// for API compatibility; GameRunning uses PID-aware matching so a probe child
// is never counted.
func MatchingGameProcesses(processPaths []string, darnerExe, selfExe string, selfPID int) []string {
	targets := GameProcessTargets(darnerExe)
	if len(targets) == 0 {
		return nil
	}
	self := normalizeExePath(selfExe)
	var out []string
	for _, p := range processPaths {
		n := normalizeExePath(p)
		if n == "" {
			continue
		}
		if self != "" && n == self {
			continue
		}
		for _, t := range targets {
			if n == t {
				out = append(out, p)
				break
			}
		}
	}
	return out
}

// matchingGameProcessInfos is MatchingGameProcesses with PIDs so the launcher
// itself and its short-lived probe/tool children are excluded by PID instead
// of by path (excluding by path could hide a real game process).
func matchingGameProcessInfos(infos []processInfo, darnerExe string, selfPID int) []string {
	targets := GameProcessTargets(darnerExe)
	if len(targets) == 0 {
		return nil
	}
	var out []string
	for _, info := range infos {
		if info.PID == selfPID || processPIDIgnored(info.PID) {
			continue
		}
		n := normalizeExePath(info.Path)
		if n == "" {
			// Path query failed (e.g. the game runs elevated): an image
			// named darner.exe still counts, or editing would unlock and a
			// second start would be allowed while the game runs. The
			// launcher itself and its probes are excluded by PID above.
			if strings.EqualFold(info.Name, DarnerExeName) {
				out = append(out, info.Name)
			}
			continue
		}
		for _, t := range targets {
			if n == t {
				out = append(out, info.Path)
				break
			}
		}
	}
	return out
}

// GameRunning reports whether darner.exe or native\darner.exe of this
// installation is currently running, excluding the launcher itself and its
// --version/read-only tool child processes.
func GameRunning(darnerExe string) (bool, []string) {
	if darnerExe == "" {
		return false, nil
	}
	matches := matchingGameProcessInfos(runningProcesses(), darnerExe, os.Getpid())
	return len(matches) > 0, matches
}
