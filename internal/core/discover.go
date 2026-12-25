package core

import (
	"os"
	"strings"
)

// DiscoverPaths resolves everything the launcher needs from the launcher
// config plus the environment, without running darner.exe or writing files.
// Manual config values (game/data/cache/controls) override automatic
// discovery. When DarnerExe is set and GameDir is empty, game_scarlett_master.exe
// is looked for beside darner.exe first and then in DARNER_GAME_DIR
// (bare_start.rs find_game).
func DiscoverPaths(env Env, cfg LauncherConfig) Paths {
	if env == nil {
		env = SystemEnv()
	}
	exe := strings.TrimSpace(cfg.DarnerExe)
	gameDir := strings.TrimSpace(cfg.GameDir)
	if gameDir == "" {
		if d, _ := DiscoverGameDir(exe, env); d != "" {
			gameDir = d
		}
	} else if fi, err := os.Stat(gameDir); err == nil && !fi.IsDir() {
		gameDir = dirPath(gameDir)
	}
	return ResolvePaths(ResolveOptions{
		Env:                 env,
		DarnerExe:           exe,
		GameDir:             gameDir,
		Cwd:                 dirPath(exe),
		DataDirOverride:     strings.TrimSpace(cfg.DataDir),
		CacheDirOverride:    strings.TrimSpace(cfg.CacheDir),
		ControlsIniOverride: strings.TrimSpace(cfg.ControlsIni),
	})
}
