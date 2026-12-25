package core

import (
	"os"
	"strings"
)

// hasIndependentLayout reports whether dir looks like a Darner independent
// directory: the markers the launcher's move leaves, or the folders Darner
// itself writes beside darner.exe when DARNER_HOME is dir (data\, cache-next\).
func hasIndependentLayout(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	return dirExists(joinPath(dir, "data")) ||
		dirExists(joinPath(dir, CacheInHomeName)) ||
		fileExists(joinPath(dir, MoveLogFileName))
}

// DiscoverPaths resolves everything the launcher needs from the launcher
// config plus the environment, without running darner.exe or writing files.
// Manual config values (game/data/cache/controls) override automatic
// discovery. When DarnerExe is set and GameDir is empty, game_scarlett_master.exe
// is looked for beside darner.exe first and then in DARNER_GAME_DIR
// (bare_start.rs find_game).
//
// An exe that lives in its own folder (Darner's independent-directory markers
// beside it, and not beside the game) is treated as an independent
// installation even when IndependentDir is empty: the files may have been
// moved by hand, or a config restored without the field. Without this the
// settings would be written into %LOCALAPPDATA%\darner instead of the folder
// Darner really uses.
func DiscoverPaths(env Env, cfg LauncherConfig) Paths {
	if env == nil {
		env = SystemEnv()
	}
	exe := strings.TrimSpace(cfg.DarnerExe)
	gameDir := strings.TrimSpace(cfg.GameDir)
	independent := strings.TrimSpace(cfg.IndependentDir)

	if gameDir == "" && exe != "" {
		// Only a folder that really holds the game exe counts; DiscoverGameDir
		// returns the exe folder even when it found nothing.
		if d, ge := DiscoverGameDir(exe, env); d != "" && ge != "" {
			gameDir = d
		}
	} else if fi, err := os.Stat(gameDir); err == nil && !fi.IsDir() {
		gameDir = dirPath(gameDir)
	}

	if independent == "" && exe != "" {
		exeDir := dirPath(exe)
		if !samePath(exeDir, gameDir) && hasIndependentLayout(exeDir) {
			independent = exeDir
		}
	}

	if independent != "" {
		// Independent-directory mode: the target directory is the Darner
		// root (exe + home + data + cache-next). Any inherited DarnerExe
		// outside it is ignored; a DarnerExe already inside it is kept (so a
		// versioned exe picked inside the independent directory still works).
		if exe == "" || !samePath(dirPath(exe), independent) {
			exe = joinPath(independent, DarnerExeName)
		}
		if gameDir == "" {
			if v := envPathValue(env, GameDirVar); v != "" {
				gameDir = v
			}
		}
		return ResolvePaths(ResolveOptions{
			Env:                 env,
			DarnerExe:           exe,
			GameDir:             gameDir,
			Cwd:                 dirPath(exe),
			IndependentDir:      independent,
			ControlsIniOverride: strings.TrimSpace(cfg.ControlsIni),
		})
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
