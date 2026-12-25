package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// LaunchArgs returns the arguments for a bare launch: none. Darner's bare
// start resolves to `run <game> --execute` itself (bare_start.rs); adding
// options such as --console would force Classic (main.rs plays()).
func LaunchArgs() []string { return nil }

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
	go func() { _ = cmd.Wait() }()
	return pid, nil
}

// LaunchGame starts darner.exe bare with cwd fixed to its own directory.
// When the exe is in a configured independent directory (LauncherConfig.
// IndependentDir), LaunchEnv is injected automatically so bare launches never
// fall back to the old folders; otherwise the process inherits the current
// environment unchanged.
func LaunchGame(darnerExe string) (int, error) {
	if p, ok := inferIndependentPaths(darnerExe, ""); ok {
		return LaunchGameWithPaths(p)
	}
	return StartProcess(darnerExe, LaunchArgs(), dirPath(darnerExe))
}

// LaunchGameEnv starts darner.exe bare with extraEnv overlaid on the
// environment. In independent-directory mode LaunchEnv(paths) is included
// automatically and extraEnv (e.g. DARNER_NO_MODS=1) overlays it.
func LaunchGameEnv(darnerExe string, extraEnv []string) (int, error) {
	if p, ok := inferIndependentPaths(darnerExe, ""); ok {
		return StartProcessEnv(darnerExe, LaunchArgs(), dirPath(darnerExe), mergeEnv(LaunchEnv(p), extraEnv))
	}
	return StartProcessEnv(darnerExe, LaunchArgs(), dirPath(darnerExe), mergeEnv(os.Environ(), extraEnv))
}

// LaunchPreload starts `darner.exe preload [gameExe]` with cwd fixed to
// darner.exe's directory. Independent-directory installations get LaunchEnv
// injected automatically.
func LaunchPreload(darnerExe, gameExe string) (int, error) {
	if p, ok := inferIndependentPaths(darnerExe, gameExe); ok {
		return LaunchPreloadWithPaths(p)
	}
	return StartProcess(darnerExe, PreloadArgs(gameExe), dirPath(darnerExe))
}

// LaunchPreloadEnv is LaunchPreload with extraEnv overlaid on the environment
// (e.g. LaunchEnv(paths)).
func LaunchPreloadEnv(darnerExe, gameExe string, extraEnv []string) (int, error) {
	if p, ok := inferIndependentPaths(darnerExe, gameExe); ok {
		return StartProcessEnv(darnerExe, PreloadArgs(gameExe), dirPath(darnerExe), mergeEnv(LaunchEnv(p), extraEnv))
	}
	return StartProcessEnv(darnerExe, PreloadArgs(gameExe), dirPath(darnerExe), mergeEnv(os.Environ(), extraEnv))
}

// inferIndependentPaths recognises an independent-directory installation for
// legacy callers that only pass an exe path. It first consults the launcher
// config (IndependentDir matching the exe folder); if no config matches, a
// preload caller with a game exe elsewhere plus independent-layout markers
// (data/, cache-next/ or the move log beside the exe) is also treated as
// independent. It never creates or modifies files.
func inferIndependentPaths(exe, gameExe string) (Paths, bool) {
	exe = strings.TrimSpace(exe)
	exeDir := dirPath(exe)
	if exeDir == "" {
		return Paths{}, false
	}
	env := SystemEnv()
	cfg, _, exists, _ := LoadConfig(env, "")
	if !exists {
		// The launcher's config now lives in the Darner folder beside
		// darner.exe (<dir>\darner-dina\config.json), not only in
		// %LOCALAPPDATA%\darner-dina. Look there too before giving up.
		if c2, _, e2, _ := LoadConfig(env, exeDir); e2 {
			cfg, exists = c2, true
		}
	}
	if exists && strings.TrimSpace(cfg.IndependentDir) != "" && samePath(cfg.IndependentDir, exeDir) {
		gameDir := strings.TrimSpace(cfg.GameDir)
		if strings.TrimSpace(gameExe) != "" {
			gameDir = dirPath(gameExe)
		}
		p := ResolvePaths(ResolveOptions{
			Env:            env,
			DarnerExe:      exe,
			GameDir:        gameDir,
			Cwd:            exeDir,
			IndependentDir: strings.TrimSpace(cfg.IndependentDir),
		})
		return p, true
	}
	markers := hasIndependentLayout(exeDir)
	if !markers {
		return Paths{}, false
	}
	if strings.TrimSpace(gameExe) != "" && samePath(dirPath(gameExe), exeDir) {
		// Still a normal beside-the-game installation; never inject just
		// because the game folder happens to contain a data directory.
		return Paths{}, false
	}
	gameDir := ""
	if strings.TrimSpace(gameExe) != "" {
		gameDir = dirPath(gameExe)
	} else if exists && strings.TrimSpace(cfg.GameDir) != "" {
		// The launcher's own config is the source of the game folder; the
		// process environment normally has no DARNER_GAME_DIR, and an empty
		// value makes Darner look beside its exe again.
		gameDir = strings.TrimSpace(cfg.GameDir)
	} else {
		gameDir = envPathValue(env, GameDirVar)
	}
	p := ResolvePaths(ResolveOptions{
		Env:            env,
		DarnerExe:      exe,
		GameDir:        gameDir,
		Cwd:            exeDir,
		IndependentDir: exeDir,
	})
	return p, true
}

// LaunchGameWithPaths starts darner.exe bare using paths.DarnerExe and
// LaunchEnv(paths) so the child always sees the independent directory.
func LaunchGameWithPaths(paths Paths, extraEnv ...string) (int, error) {
	return StartProcessEnv(paths.DarnerExe, LaunchArgs(), dirPath(paths.DarnerExe), mergeEnv(LaunchEnv(paths), extraEnv))
}

// LaunchPreloadWithPaths starts `darner.exe preload [gameExe]` using
// paths.DarnerExe, paths.GameExe and LaunchEnv(paths).
func LaunchPreloadWithPaths(paths Paths, extraEnv ...string) (int, error) {
	return StartProcessEnv(paths.DarnerExe, PreloadArgs(paths.GameExe), dirPath(paths.DarnerExe), mergeEnv(LaunchEnv(paths), extraEnv))
}

// LaunchEnv returns the environment for launching darner.exe, running its
// tools, or verifying an installation. In independent-directory mode it
// starts from os.Environ() and replaces DARNER_HOME, DARNER_CACHE_DIR,
// DARNER_DATA_DIR and (when known) DARNER_GAME_DIR with the independent
// locations. It strips any inherited DARNER_*_PICKED markers and never sets
// them, so Darner treats the four variables as set from outside and never
// overrides them from folders.txt. Outside independent mode it returns
// os.Environ() unchanged.
func LaunchEnv(paths Paths) []string {
	base := os.Environ()
	ind := strings.TrimSpace(paths.IndependentDir)
	if ind == "" {
		return base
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
	out = append(out, GameDirVar+"="+game, HomeVar+"="+home, CacheVar+"="+cache, DataVar+"="+data)
	return out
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
		return "未知"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "--version")
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = env
	hideCommandWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "未知"
	}
	return ParseVersionOutput(string(out))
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
			return "未知"
		}
		fields := strings.Fields(l)
		if len(fields) > 0 {
			return fields[len(fields)-1]
		}
	}
	return "未知"
}

// GameProcessTargets returns the exact executable paths whose running process
// means the game (or precompiler) is active: Classic's darner.exe and Native's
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

// MatchingGameProcesses filters full process image paths to those whose full
// path is darner.exe or native\darner.exe, excluding the launcher itself
// (selfExe / selfPID). It is deliberately path-based, not name-based.
func MatchingGameProcesses(processPaths []string, darnerExe, selfExe string, selfPID int) []string {
	targets := GameProcessTargets(darnerExe)
	if len(targets) == 0 {
		return nil
	}
	self := normalizeExePath(selfExe)
	var out []string
	for i, p := range processPaths {
		n := normalizeExePath(p)
		if n == "" {
			continue
		}
		if self != "" && n == self {
			continue
		}
		if selfPID > 0 && i == -1 {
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

// GameRunning reports whether darner.exe or native\darner.exe of this
// installation is currently running, excluding the launcher itself.
func GameRunning(darnerExe string) (bool, []string) {
	if darnerExe == "" {
		return false, nil
	}
	self, _ := os.Executable()
	paths := runningProcessPaths()
	matches := MatchingGameProcesses(paths, darnerExe, self, os.Getpid())
	return len(matches) > 0, matches
}
