package core

import (
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
)

// This file covers the "clicked start, nothing happens, no prompt" class of
// failure: pre-launch checks that name the likely cause before spawning, a
// record of how the spawned darner.exe ended (a fast failure otherwise looks
// exactly like a slow start), and a diagnosis the UI can poll while waiting.

// LaunchExit records how the most recent process started through
// StartProcessEnv ended. Darner reports start failures on a console the
// launcher hides and in its play log; without this record a darner.exe that
// exits within a second (game version mismatch, GPU without mesh shaders,
// antivirus kill) is indistinguishable from one still preparing shaders.
type LaunchExit struct {
	PID       int
	StartedAt time.Time
	ExitedAt  time.Time
	// Err is the cmd.Wait error: nil for exit code 0, *exec.ExitError
	// otherwise (its Error() carries the exit code).
	Err error
}

var lastLaunchExit struct {
	sync.Mutex
	exit LaunchExit
	ok   bool
}

func recordLaunchExit(exit LaunchExit) {
	lastLaunchExit.Lock()
	lastLaunchExit.exit = exit
	lastLaunchExit.ok = true
	lastLaunchExit.Unlock()
}

// LastLaunchExit returns the most recently finished launcher-started
// process, if any. The UI compares PID/StartedAt with the launch it made:
// if that PID already exited and no game process is running, the start
// failed and DiagnoseLaunch explains why instead of waiting silently.
func LastLaunchExit() (LaunchExit, bool) {
	lastLaunchExit.Lock()
	defer lastLaunchExit.Unlock()
	return lastLaunchExit.exit, lastLaunchExit.ok
}

// PreflightLaunch checks the conditions that make Darner wait, fail or crawl
// without a visible prompt, beyond EnvCheck's presence checks. It only reads
// the filesystem. Items are returned worst-first in a fixed order; an empty
// result means nothing suspicious was found. The UI should show CheckBad
// items before launching and may still let the user proceed past warnings.
func PreflightLaunch(p Paths, env Env) []CheckItem {
	if env == nil {
		env = p.Env
	}
	if env == nil {
		env = SystemEnv()
	}
	var out []CheckItem
	add := func(key, title, detail string, status CheckStatus, text string) {
		out = append(out, CheckItem{Key: key, Title: title, Detail: detail, Status: status, StatusText: text})
	}

	// Truncated downloads: a 0-byte or stub exe spawns and dies instantly
	// (or is killed by antivirus) with nothing on screen. Darner is ~38 MB
	// and the game executable is far larger; only flag absurd sizes.
	if p.DarnerExe != "" && IsNativeGeneratedExe(p.DarnerExe) {
		add("darner-native", i18n.T("选错了 darner.exe"),
			i18n.T("当前选中的是 native 文件夹内生成的游戏程序，不是 Darner 本体；请选择外层的 darner.exe"),
			CheckBad, i18n.T("选错文件"))
	}
	if size, ok := fileSize(p.DarnerExe); ok && size < 1<<20 {
		add("darner-size", i18n.T("Darner 本体大小异常"),
			fmt.Sprintf(i18n.T("%s 只有 %d 字节，疑似下载不完整，请重新下载 darner.exe"), p.DarnerExe, size),
			CheckBad, i18n.T("疑似损坏"))
	}
	if size, ok := fileSize(p.GameExe); ok && size < 1<<20 {
		add("game-size", i18n.T("游戏程序大小异常"),
			fmt.Sprintf(i18n.T("%s 只有 %d 字节，疑似游戏文件不完整"), p.GameExe, size),
			CheckBad, i18n.T("疑似损坏"))
	}

	// Darner writes native\ (the generated program), logs and SDK folders
	// beside darner.exe, and saves/cache under home/data/cache. A read-only
	// location (Program Files, a protected drive root) makes it fail or
	// retry preparation on every start.
	if p.DarnerDir != "" && dirExists(p.DarnerDir) && !dirWritable(p.DarnerDir) {
		add("darner-writable", i18n.T("Darner 目录不可写"),
			p.DarnerDir+i18n.T(" 不可写：Darner 需要在此生成 native 游戏程序与日志，请把 darner.exe 移到可写目录（不要放在 Program Files）"),
			CheckBad, i18n.T("不可写"))
	}
	for _, d := range []struct{ key, title, dir string }{
		{"home-writable", i18n.T("Darner 数据主目录"), p.Home},
		{"data-writable", i18n.T("数据目录"), p.DataDir},
		{"cache-writable", i18n.T("缓存目录"), p.CacheDir},
	} {
		if d.dir == "" {
			continue
		}
		// The folder may not exist yet; Darner creates it, so what matters
		// is the nearest existing ancestor being writable.
		if anc := nearestExistingDir(d.dir); anc != "" && !dirWritable(anc) {
			add(d.key, d.title+i18n.T("不可写"),
				fmt.Sprintf(i18n.T("%s 的上级目录 %s 不可写，Darner 无法创建/写入存档与缓存"), d.dir, anc),
				CheckBad, i18n.T("不可写"))
		}
	}

	// folders.txt picks and pending moves pointing at deleted folders: the
	// next start copies/migrates or falls back, which looks like a hang and
	// can put saves somewhere unexpected.
	if p.PickedHome != "" && !dirExists(p.PickedHome) {
		add("picked-home", i18n.T("folders.txt 指向已删除目录"),
			i18n.T("Darner 文件夹记录为 ")+p.PickedHome+i18n.T("，但该目录不存在；启动时会重建为空目录，存档可能不在预期位置"),
			CheckWarn, i18n.T("目录不存在"))
	}
	if p.PickedCache != "" && !dirExists(p.PickedCache) {
		add("picked-cache", i18n.T("folders.txt 缓存指向已删除目录"),
			i18n.T("着色器缓存记录为 ")+p.PickedCache+i18n.T("，但该目录不存在；启动时会重新准备着色器，耗时较长"),
			CheckWarn, i18n.T("目录不存在"))
	}
	if p.MigrationPending {
		add("migration", i18n.T("Darner 目录迁移待执行"),
			fmt.Sprintf(i18n.T("下次启动会把 %s 的设置与存档复制到 %s，复制期间游戏不会打开，请勿重复点击启动"), p.MoveHomeFrom, p.Home),
			CheckWarn, i18n.T("迁移中将耗时"))
	}
	if p.CacheMovePending {
		add("cache-migration", i18n.T("着色器缓存迁移待执行"),
			fmt.Sprintf(i18n.T("下次启动会迁移着色器缓存 %s → %s，期间游戏打开较慢"), p.MoveCacheFrom, p.CacheDir),
			CheckWarn, i18n.T("迁移中将耗时"))
	}

	// System-level DARNER_* leftovers pointing at deleted folders override
	// folders.txt and the launcher's own resolution.
	for _, v := range []string{HomeVar, DataVar, CacheVar, GameDirVar} {
		if val := envPathValue(env, v); val != "" && !dirExists(val) {
			// In independent mode the launcher overrides these at launch,
			// so a stale system value is harmless there.
			if p.IndependentDir != "" && v != GameDirVar {
				continue
			}
			add("env-"+strings.ToLower(v), i18n.T("系统环境变量 ")+v+i18n.T(" 指向已删除目录"),
				v+"="+val+i18n.T(" 不存在，会覆盖启动器的路径判断；请删除该系统环境变量或修正路径"),
				CheckWarn, i18n.T("目录不存在"))
		}
	}

	// Paths with spaces are fine for Darner itself, but non-ASCII (Chinese)
	// paths still break some shader/toolchain steps in the wild; warn only.
	for _, d := range []struct{ title, dir string }{
		{i18n.T("Darner 目录"), p.DarnerDir}, {i18n.T("游戏目录"), p.GameDir},
	} {
		if d.dir != "" && hasNonASCII(d.dir) {
			add("nonascii-"+d.title, d.title+i18n.T("含非英文字符"),
				d.dir+i18n.T(" 含中文等非英文字符，个别着色器准备步骤可能失败或异常缓慢；如启动卡住，建议移到纯英文路径"),
				CheckWarn, i18n.T("含中文路径"))
		}
	}
	return out
}

func hasNonASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return true
		}
	}
	return false
}

func nearestExistingDir(dir string) string {
	for dir != "" {
		if dirExists(dir) {
			return dir
		}
		parent := dirPath(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
	return ""
}

// dirWritable probes writability by creating and removing a temp file. A
// permission bit check is not enough on Windows (ACLs, Program Files).
func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".darner-dina-write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

// LaunchState is what a start looks like from outside while waiting.
type LaunchState int

const (
	// LaunchUnknown: no play log from this start yet and no process seen.
	LaunchUnknown LaunchState = iota
	// LaunchPreparing: darner.exe is running but the game program has not
	// begun (making files / preparing shaders; first start after an update
	// legitimately takes minutes).
	LaunchPreparing
	// LaunchBegun: the native program logged that the game begins.
	LaunchBegun
	// LaunchExitedEarly: the spawned darner.exe already exited and no game
	// process remains; the start failed.
	LaunchExitedEarly
	// LaunchStaleLog: a process is running but its play log has not been
	// touched for a long time; it may be waiting on something invisible.
	LaunchStaleLog
)

// LaunchDiagnosis is a snapshot for the UI to render while/after waiting.
type LaunchDiagnosis struct {
	State    LaunchState
	Message  string // ready-to-show Chinese explanation
	LogPath  string
	LogAge   time.Duration // time since the play log last changed
	ExitErr  error         // set for LaunchExitedEarly when known
	LastLine string        // last meaningful play-log line, if any
}

// staleLogAfter is how long a running start may go without touching its play
// log before it is worth telling the user something may be stuck. Shader
// preparation writes progress lines, so silence this long is abnormal; it is
// a hint, never a kill decision.
const staleLogAfter = 3 * time.Minute

// DiagnoseLaunch inspects the newest play log at/after `since` (the moment
// the UI clicked start), the recorded exit of the spawned process and
// whether a game process is running, and explains the start in one message.
// It never kills or modifies anything.
func DiagnoseLaunch(p Paths, since time.Time) LaunchDiagnosis {
	running, _ := GameRunning(p.DarnerExe)
	exit, hasExit := LastLaunchExit()
	exited := hasExit && !exit.StartedAt.Before(since.Add(-time.Second))

	logPath, logMod := newestPlayLogSince(p, since)
	var lastLine string
	begun := false
	if logPath != "" {
		if data, err := readLogCapped(logPath); err == nil {
			text := decodeLogText(data)
			lastLine = lastMeaningfulLine(text)
			if companionNativeBegun(logPath) || strings.Contains(text, nativeLogBegins) {
				begun = true
			}
		}
	}
	age := time.Duration(0)
	if !logMod.IsZero() {
		age = time.Since(logMod)
		if age < 0 {
			age = 0
		}
	}
	d := LaunchDiagnosis{LogPath: logPath, LogAge: age, LastLine: lastLine}
	switch {
	case begun && running:
		d.State = LaunchBegun
		d.Message = i18n.T("游戏已开始运行。")
	case exited && !running:
		d.State = LaunchExitedEarly
		d.ExitErr = exit.Err
		if exit.Err != nil {
			d.Message = fmt.Sprintf(i18n.T("darner.exe 已退出（%v），游戏没有启动成功。"), exit.Err)
		} else {
			d.Message = i18n.T("darner.exe 已退出，游戏没有启动成功（可能已在运行，或在准备阶段被取消）。")
		}
		if lastLine != "" {
			d.Message += i18n.T("日志最后一行：") + lastLine
		}
	case running && logPath != "" && age > staleLogAfter && !begun:
		d.State = LaunchStaleLog
		d.Message = fmt.Sprintf(i18n.T("darner.exe 仍在运行，但启动日志已 %s 没有更新，可能卡在等待或被杀毒软件拦截；可查看日志或结束进程后重试。"), age.Round(time.Second))
		if lastLine != "" {
			d.Message += i18n.T("日志最后一行：") + lastLine
		}
	case running:
		d.State = LaunchPreparing
		d.Message = i18n.T("正在准备（生成游戏程序/准备着色器），首次启动或更新后可能需要几分钟，请勿重复点击。")
		if lastLine != "" {
			d.Message += i18n.T("日志最后一行：") + lastLine
		}
	default:
		d.State = LaunchUnknown
		d.Message = i18n.T("尚未检测到游戏进程或启动日志；如长时间无反应，可能是杀毒软件拦截了 darner.exe，请检查拦截记录后重试。")
	}
	return d
}

func newestPlayLogSince(p Paths, since time.Time) (string, time.Time) {
	best := ""
	var bestTime time.Time
	for _, dir := range modLogDirs(p) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !isMainPlayLogName(entry.Name()) {
				continue
			}
			full := joinPath(dir, entry.Name())
			info, err := os.Stat(full)
			if err != nil || info.IsDir() {
				continue
			}
			// A log from before this click is the previous start's.
			if info.ModTime().Before(since.Add(-2 * time.Second)) {
				continue
			}
			if best == "" || info.ModTime().After(bestTime) {
				best, bestTime = full, info.ModTime()
			}
		}
	}
	return best, bestTime
}

func lastMeaningfulLine(text string) string {
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(strings.TrimSuffix(lines[i], "\r"))
		if line != "" {
			if len(line) > 200 {
				line = line[:200] + "…"
			}
			return line
		}
	}
	return ""
}

// GameProcessState distinguishes the outer darner.exe (preparing, watching,
// or compiling pipelines after the game closed) from the generated game
// program native\darner.exe, so the UI does not claim "游戏运行中" while
// only post-game pipeline compilation is running.
type GameProcessState struct {
	OuterRunning  bool // darner.exe beside the launcher's target
	NativeRunning bool // native\darner.exe, the actual game program
	Matches       []string
}

func GameProcesses(darnerExe string) GameProcessState {
	var st GameProcessState
	if darnerExe == "" {
		return st
	}
	targets := GameProcessTargets(darnerExe)
	for _, info := range runningProcesses() {
		if info.PID == os.Getpid() || processPIDIgnored(info.PID) {
			continue
		}
		n := normalizeExePath(info.Path)
		if n == "" {
			// Path query failed (e.g. elevated process): fall back to the
			// image name so an admin-run game is not invisible.
			if strings.EqualFold(info.Name, DarnerExeName) {
				st.OuterRunning = true
				st.Matches = append(st.Matches, info.Name)
			}
			continue
		}
		for i, t := range targets {
			if n == t {
				st.Matches = append(st.Matches, info.Path)
				if i == 0 {
					st.OuterRunning = true
				} else {
					st.NativeRunning = true
				}
			}
		}
	}
	return st
}
