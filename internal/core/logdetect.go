package core

import (
	"github.com/cycocyco/darner-dina/internal/i18n"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf16"
)

const (
	launchModeNative    = "Native"
	launchModeClassic   = "Classic"
	darnerPlayLogPrefix = "darner-play-"
	nativeLogBegins     = "everything is in place; the game begins"
)

// LastLaunchMode reads the newest Darner play log and reports the mode the
// last start used. Since Darner v2026.12.25.01 there is only the former
// Native program (Classic was removed), so a recognizable new log reports
// Native; "Classic" is still reported for old logs that fell back, with the
// fallback reason. It returns ok=false when no recognizable play log is
// found.
func LastLaunchMode(paths Paths) (mode string, reason string, ok bool) {
	path := latestPlayLog(paths)
	if path == "" {
		return "", "", false
	}
	data, err := readLogCapped(path)
	if err != nil {
		return "", "", false
	}
	mode, reason, ok = parseLaunchModeText(decodeLogText(data))
	if !ok {
		return "", "", false
	}
	if mode == launchModeClassic && reason == "" && companionNativeBegun(path) {
		return launchModeNative, "", true
	}
	return mode, reason, true
}

func companionNativeBegun(playLogPath string) bool {
	low := strings.ToLower(playLogPath)
	if !strings.HasSuffix(low, ".log") {
		return false
	}
	companion := playLogPath[:len(playLogPath)-len(".log")] + "-native.log"
	data, err := readLogCapped(companion)
	if err != nil {
		return false
	}
	return strings.Contains(decodeLogText(data), nativeLogBegins)
}

func modLogDirs(paths Paths) []string {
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
	if paths.Home != "" {
		add(joinPath(paths.Home, "logs"))
	}
	exeDir := paths.DarnerDir
	if exeDir == "" && paths.DarnerExe != "" {
		exeDir = dirPath(paths.DarnerExe)
	}
	if exeDir != "" {
		add(joinPath(exeDir, "logs"))
		if parent := dirPath(exeDir); parent != "" {
			add(joinPath(parent, "logs"))
		}
	}
	if paths.Home == "" && paths.LocalAppData != "" {
		add(joinPath(paths.LocalAppData, "darner", "logs"))
	}
	return out
}

func isMainPlayLogName(name string) bool {
	low := strings.ToLower(name)
	if low == "play.log" {
		return true
	}
	if !strings.HasPrefix(low, darnerPlayLogPrefix) || !strings.HasSuffix(low, ".log") {
		return false
	}
	// Native starts also write <stem>-native.log and <stem>-native-pipelines.log;
	// these are companion logs, not the run's main play log.
	if strings.Contains(low, "-native") || strings.Contains(low, "pipelines") {
		return false
	}
	return true
}

func latestPlayLog(paths Paths) string {
	dirs := modLogDirs(paths)
	best := ""
	var bestTime time.Time
	bestRank := 0
	bestName := ""
	for rank, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if !isMainPlayLogName(name) {
				continue
			}
			full := joinPath(dir, name)
			info, err := os.Stat(full)
			if err != nil || info.IsDir() {
				continue
			}
			modTime := info.ModTime()
			better := best == ""
			if !better {
				switch {
				case modTime.After(bestTime):
					better = true
				case modTime.Equal(bestTime):
					if rank < bestRank || (rank == bestRank && name > bestName) {
						better = true
					}
				}
			}
			if better {
				best = full
				bestTime = modTime
				bestRank = rank
				bestName = name
			}
		}
	}
	return best
}

func decodeLogText(b []byte) string {
	if len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF {
		b = b[3:]
	}
	if len(b) >= 2 {
		switch {
		case b[0] == 0xFF && b[1] == 0xFE:
			return decodeLogUTF16(b[2:], false)
		case b[0] == 0xFE && b[1] == 0xFF:
			return decodeLogUTF16(b[2:], true)
		}
	}
	return string(b)
}

func decodeLogUTF16(b []byte, bigEndian bool) string {
	if len(b)%2 != 0 {
		b = b[:len(b)-1]
	}
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if bigEndian {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return string(utf16.Decode(u))
}

func nativeLogLineRest(line string) (string, bool) {
	s := strings.TrimSpace(line)
	if len(s) < len("native")+2 || !strings.EqualFold(s[:len("native")], "native") {
		return "", false
	}
	rest := s[len("native"):]
	if rest[0] != ' ' && rest[0] != '\t' {
		return "", false
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", false
	}
	return rest, true
}

func looksLikeDarnerLogLine(line string) bool {
	low := strings.ToLower(strings.TrimSpace(line))
	if low == "" {
		return false
	}
	labels := []string{
		"darner ", "exe ", "os ", "cpu ", "memory ", "launch ", "native ",
		"mods ", "log ", "gpu ", "shaders ", "folders ", "settings ",
		"title ", "host device", "host ", "error ", "warn ", "info ",
	}
	for _, p := range labels {
		if strings.HasPrefix(low, p) {
			return true
		}
	}
	return strings.Contains(low, "darner_pc::") || strings.Contains(low, " darner:")
}

func trimClassicSuffix(why string) string {
	why = strings.TrimSpace(why)
	low := strings.ToLower(why)
	const suffix = "; the game starts the classic way"
	if i := strings.LastIndex(low, suffix); i >= 0 {
		why = strings.TrimSpace(why[:i])
	}
	return why
}

func localizeFallbackReason(raw string) string {
	s := strings.TrimSpace(raw)
	low := strings.ToLower(s)
	switch {
	case strings.Contains(low, "the settings say classic"):
		return "设置选择了 Classic"
	case strings.Contains(low, "started with options that only the classic way has"):
		return i18n.T("启动参数只能走 Classic（含仅 Classic 支持的选项）")
	case strings.Contains(low, "another version of the game than the native program is for") ||
		strings.Contains(low, "blake3"):
		return i18n.T("游戏文件校验失败（与 Native 程序版本不匹配）")
	case strings.Contains(low, "resizable bar") || strings.Contains(low, "rebar"):
		return i18n.T("显卡不支持 Resizable BAR 或未在 BIOS 开启")
	case strings.Contains(low, "lacks "):
		return i18n.T("显卡不满足 Native 要求：") + s
	case strings.Contains(low, "the files were not made to the end"):
		return i18n.T("Native 准备文件尚未生成完成，下次启动继续")
	case strings.Contains(low, "the game ended while starting"):
		return i18n.T("Native 启动中途退出：") + s
	case strings.Contains(low, "the game's windows program was not made"):
		return i18n.T("生成游戏 Windows 程序失败：") + s
	case strings.Contains(low, "the game is running already"):
		return i18n.T("游戏已在运行")
	case s == "":
		return ""
	default:
		return s
	}
}

func parseLaunchModeText(text string) (mode string, reason string, ok bool) {
	text = strings.TrimPrefix(text, "\uFEFF")
	valid := false
	sawNativeProgram := false
	alreadyRunning := false
	fallback := ""
	fallbackFound := false

	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if line == "" {
			continue
		}
		if looksLikeDarnerLogLine(line) {
			valid = true
		}
		rest, isNative := nativeLogLineRest(line)
		if !isNative {
			continue
		}
		valid = true
		lowRest := strings.ToLower(rest)
		if strings.HasPrefix(lowRest, "not used:") {
			why := strings.TrimSpace(rest[len("not used:"):])
			fallback = trimClassicSuffix(why)
			fallbackFound = true
			continue
		}
		if strings.Contains(lowRest, "ask for classic") {
			// v2026.12.25.01+: settings still ask for Classic, which no
			// longer exists; the native program runs anyway.
			sawNativeProgram = true
			continue
		}
		if strings.Contains(lowRest, "the game is running already") {
			alreadyRunning = true
			continue
		}
		cleaned := strings.Trim(strings.TrimSpace(rest), `"`)
		if strings.HasSuffix(strings.ToLower(cleaned), "darner.exe") {
			sawNativeProgram = true
		}
	}

	if fallbackFound {
		return launchModeClassic, localizeFallbackReason(fallback), true
	}
	if sawNativeProgram {
		return launchModeNative, "", true
	}
	if alreadyRunning {
		return "", "", false
	}
	if valid {
		// No fallback line: since v2026.12.25.01 the native program is the
		// only way the game starts.
		return launchModeNative, "", true
	}
	return "", "", false
}

// readLogCapped reads at most 8 MiB of a log: the launch-mode lines are at
// the start, and a runaway multi-GB log must not OOM the launcher.
func readLogCapped(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, 8<<20))
}
