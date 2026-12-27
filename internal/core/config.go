package core

import (
	"encoding/json"
	"errors"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"os"
)

// LauncherConfig is darner-dina's own configuration, stored at
// %LOCALAPPDATA%\darner-dina\config.json. It never lives in the game or
// Darner folders.
type LauncherConfig struct {
	DarnerExe   string `json:"darner_exe,omitempty"`
	GameDir     string `json:"game_dir,omitempty"`
	DataDir     string `json:"data_dir,omitempty"`
	CacheDir    string `json:"cache_dir,omitempty"`
	ControlsIni string `json:"controls_ini,omitempty"`
	// ModsDir is the user-selected mods folder. Empty means automatic
	// (Darner's normal mods search order, see ModsDir). When set, the mods
	// page manages this folder and every launch/tool injects
	// DARNER_MODS_DIR=<ModsDir>.
	ModsDir       string `json:"mods_dir,omitempty"`
	DarnerVersion string `json:"darner_version,omitempty"`
	// IndependentDir is the user-selected independent directory for Darner.
	// When set, DiscoverPaths treats it as the Darner root: darner.exe is
	// <dir>\darner.exe, the Darner home is <dir> itself (data in <dir>\data,
	// cache in <dir>\cache-next), and LaunchEnv injects DARNER_GAME_DIR,
	// DARNER_HOME, DARNER_CACHE_DIR and DARNER_DATA_DIR for every launch/tool/
	// verification run. It takes precedence over DarnerExe/DataDir/CacheDir.
	// The UI sets this to MovePlan.TargetDir after a successful ExecuteMove.
	IndependentDir string `json:"independent_dir,omitempty"`
	OnboardingDone bool   `json:"onboarding_done,omitempty"`
	// FirstUseNoticeDismissed hides the overview first-use notice card
	// after the user closes it with its × button.
	FirstUseNoticeDismissed bool `json:"first_use_notice_dismissed,omitempty"`
	// DownloadSource selects where runtime downloads come from:
	// DownloadSourceOfficial (default, empty) or DownloadSourceMirror
	// (public GitHub acceleration prefixes, falling back to official).
	DownloadSource string `json:"download_source,omitempty"`
	// DLSSDir/FSRDir are user-selected SDK folders (overview 环境检查
	// 重新选择). Empty means automatic discovery beside darner.exe. When
	// set and still present they win over automatic discovery and are
	// injected as DARNER_DLSS_PATH / DARNER_FSR_PATH at launch; a stale
	// (deleted) folder falls back to automatic discovery.
	DLSSDir string `json:"dlss_dir,omitempty"`
	FSRDir  string `json:"fsr_dir,omitempty"`
	// Language is the UI language tag ("zh-CN", "en", ...). Empty means
	// first run: the UI picks from the system language (Chinese systems
	// zh-CN, everything else English) and persists the choice.
	Language string `json:"language,omitempty"`
	// CollapsedCards lists setting-card keys the user folded shut on the
	// graphics page; restored on next launch.
	CollapsedCards []string `json:"collapsed_cards,omitempty"`
	// ExpandedCards lists default-folded card keys the user opened.
	ExpandedCards []string `json:"expanded_cards,omitempty"`
}

// LauncherBaseDir returns %LOCALAPPDATA% (or an XDG/HOME fallback on Linux)
// when baseDir is not injected. Tests pass a temporary baseDir.
func LauncherBaseDir(env Env, baseDir string) string {
	if baseDir != "" {
		return baseDir
	}
	if env == nil {
		env = SystemEnv()
	}
	if v := envPathValue(env, "LOCALAPPDATA"); v != "" {
		return v
	}
	if v := envPathValue(env, "XDG_CONFIG_HOME"); v != "" {
		return v
	}
	if v := envPathValue(env, "HOME"); v != "" {
		return joinPath(v, ".config")
	}
	return ""
}

// ConfigPath returns <base>/darner-dina/config.json. baseDir="" means the
// current environment's %LOCALAPPDATA% (etc.).
func ConfigPath(env Env, baseDir string) (string, error) {
	base := LauncherBaseDir(env, baseDir)
	if base == "" {
		return "", errors.New(i18n.T("无法确定 %LOCALAPPDATA% 目录"))
	}
	return joinPath(base, "darner-dina", "config.json"), nil
}

// LoadConfig reads the launcher config. A missing file is not an error: it
// returns a zero config and exists=false.
func LoadConfig(env Env, baseDir string) (cfg LauncherConfig, path string, exists bool, err error) {
	path, err = ConfigPath(env, baseDir)
	if err != nil {
		return LauncherConfig{}, "", false, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return LauncherConfig{}, path, false, nil
		}
		return LauncherConfig{}, path, false, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return LauncherConfig{}, path, true, err
	}
	return cfg, path, true, nil
}

// loadLaunchConfig reads the launcher config using the same location rules
// as the UI: when the launcher itself sits beside darner.exe its config is
// <exeDir>\darner-dina\config.json (the config "moved" into the Darner
// folder); otherwise it is under %LOCALAPPDATA%. The other location is tried
// as a fallback, ignoring unreadable or malformed files. This keeps core
// launch paths from picking a stale legacy config when both exist.
func loadLaunchConfig(env Env, exeDir string) (LauncherConfig, bool) {
	selfDir := ""
	if self, err := os.Executable(); err == nil {
		selfDir = dirPath(self)
	}
	return loadLaunchConfigFor(env, exeDir, selfDir)
}

// loadLaunchConfigFor is loadLaunchConfig with an explicit launcher directory
// so tests can exercise both precedence orders without moving the test binary.
func loadLaunchConfigFor(env Env, exeDir, selfDir string) (LauncherConfig, bool) {
	order := []string{"", exeDir}
	if exeDir != "" && selfDir != "" && samePath(selfDir, exeDir) && fileExists(joinPath(exeDir, DarnerExeName)) {
		order = []string{exeDir, ""}
	}
	seen := map[string]bool{}
	for _, base := range order {
		key := "<local>"
		if base != "" {
			key = normPathKey(base)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		cfg, _, exists, err := LoadConfig(env, base)
		if err == nil && exists {
			return cfg, true
		}
	}
	return LauncherConfig{}, false
}

// SaveConfig writes the launcher config atomically (temp + rename).
func SaveConfig(env Env, baseDir string, cfg LauncherConfig) (string, error) {
	path, err := ConfigPath(env, baseDir)
	if err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(dirPath(path), 0o755); err != nil {
		return "", err
	}
	if err := atomicReplace(path, data); err != nil {
		return "", err
	}
	return path, nil
}
