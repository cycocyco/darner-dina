package core

import (
	"os"
	"strings"
)

// independentFeatureDirs are the folders Darner puts beside darner.exe when
// its files are kept together (FULL package, native build, downloaded SDKs).
// A directory that has one of these and no game_scarlett_master.exe is a
// Darner folder, not the game folder, even when it has no data/cache-next yet
// (for example a new user moved darner.exe and its folders into an empty
// folder by hand).
var independentFeatureDirs = []string{
	"D3D12", "native", "dlss", "fsr", "streamline", "nvidia-sdk",
	"amd-fidelityfx", "xess", "mods", "dlss5-compat", "shader-replace", "mfg",
}

// hasIndependentLayout reports whether dir looks like a Darner independent
// directory: the markers the launcher's move leaves, the folders Darner
// itself writes beside darner.exe when DARNER_HOME is dir (data\, cache-next\),
// or Darner's own feature folders (dlss\, streamline\, D3D12\, native\, ...)
// when the game executable is not in dir.
func hasIndependentLayout(dir string) bool {
	if strings.TrimSpace(dir) == "" {
		return false
	}
	// A folder that holds the game executable is the game folder, even when
	// it also has data\, cache-next\, a move log or feature folders: games
	// commonly ship a data\ folder of their own. Checking this first keeps a
	// beside-the-game Darner install from being misjudged independent (which
	// would point DARNER_HOME/DATA_DIR at the game directory).
	if fileExists(joinPath(dir, GameExeName)) {
		return false
	}
	if dirExists(joinPath(dir, "data")) ||
		dirExists(joinPath(dir, CacheInHomeName)) ||
		fileExists(joinPath(dir, MoveLogFileName)) {
		return true
	}
	for _, name := range independentFeatureDirs {
		if dirExists(joinPath(dir, name)) {
			return true
		}
	}
	// On case-sensitive filesystems a hand-made folder may use another case
	// (for example d3d12\ instead of D3D12\).
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		for _, name := range independentFeatureDirs {
			if strings.EqualFold(entry.Name(), name) {
				return true
			}
		}
	}
	return false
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

	// Manual paths win while they still exist; a folder the user moved or
	// deleted must not pin discovery to a dead location. Stale manual
	// values fall back to automatic discovery below (the overview status
	// rows then show the rediscovered path, or 未定位 when nothing is
	// found). DarnerExe itself has no automatic candidate in core, so a
	// stale exe stays visible as invalid for the user to reselect.
	dataOverride := strings.TrimSpace(cfg.DataDir)
	if dataOverride != "" && !dirExists(dataOverride) {
		dataOverride = ""
	}
	cacheOverride := strings.TrimSpace(cfg.CacheDir)
	if cacheOverride != "" && !dirExists(cacheOverride) {
		cacheOverride = ""
	}
	if gameDir != "" && !fileExists(joinPath(gameDir, GameExeName)) {
		// The recorded game folder no longer holds the game (moved or
		// renamed): try automatic discovery from the exe / environment
		// before giving up on it.
		if d, ge := DiscoverGameDir(exe, env); d != "" && ge != "" {
			gameDir = d
		}
	}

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
		// hasIndependentLayout already refuses a folder that contains the
		// game executable, so the samePath check is not what protects a
		// beside-the-game install; a stale GameDir pointing at exeDir with
		// no game exe must not hide a real independent directory.
		if hasIndependentLayout(exeDir) {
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
			if d, ge := DiscoverGameDir(exe, env); d != "" && ge != "" {
				gameDir = d
			} else if v := envPathValue(env, GameDirVar); v != "" {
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
			ModsDirOverride:     strings.TrimSpace(cfg.ModsDir),
			// Manual data/cache selections also apply in independent
			// mode: the user may keep saves/cache elsewhere.
			DataDirOverride:  dataOverride,
			CacheDirOverride: cacheOverride,
			DLSSDirOverride:  strings.TrimSpace(cfg.DLSSDir),
			FSRDirOverride:   strings.TrimSpace(cfg.FSRDir),
		})
	}
	return ResolvePaths(ResolveOptions{
		Env:                 env,
		DarnerExe:           exe,
		GameDir:             gameDir,
		Cwd:                 dirPath(exe),
		DataDirOverride:     dataOverride,
		CacheDirOverride:    cacheOverride,
		ControlsIniOverride: strings.TrimSpace(cfg.ControlsIni),
		ModsDirOverride:     strings.TrimSpace(cfg.ModsDir),
		DLSSDirOverride:     strings.TrimSpace(cfg.DLSSDir),
		FSRDirOverride:      strings.TrimSpace(cfg.FSRDir),
	})
}
