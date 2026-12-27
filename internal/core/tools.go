package core

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ToolResult is the captured output of a darner.exe tool run. RunDarnerTool
// streams lines through onLine; this type is kept for callers that accumulate
// output themselves.
type ToolResult struct {
	Output string
}

// Tool names accepted by RunDarnerTool. The set is deliberately a whitelist:
// arbitrary subcommands are never passed through, and `config` is refused
// because it is not read-only (main.rs runs folders::apply on it, which can
// copy the home folder, move the shader cache and rewrite folders.txt).
const (
	ToolPreload      = "preload"
	ToolClearShaders = "clear-shaders"
	ToolZipLogs      = "zip-logs"
	ToolNVProfile    = "nv-profile"
	ToolGetXess      = "get-xess"
)

// toolCommandArgs resolves the darner.exe command line for tool. The launcher
// runs the same arguments as the CLI: preload/clear-shaders take the title's
// executable when known (upstream uses its pipeline folder and preload
// settings, run.rs::pipelines_for), zip-logs takes none, and nv-profile is
// the read-only status form (the install/remove forms need --mb/--remove and
// Administrator; they are not exposed by this launcher API).
func toolCommandArgs(paths Paths, tool string) ([]string, error) {
	switch strings.TrimSpace(tool) {
	case ToolPreload:
		return PreloadArgs(paths.GameExe), nil
	case ToolClearShaders:
		gameExe := strings.TrimSpace(paths.GameExe)
		if gameExe != "" {
			return []string{ToolClearShaders, gameExe}, nil
		}
		return []string{ToolClearShaders}, nil
	case ToolZipLogs:
		return []string{ToolZipLogs}, nil
	case ToolNVProfile:
		return []string{ToolNVProfile}, nil
	case ToolGetXess:
		// No arguments: downloads Intel's XeSS frame-generation files into
		// <home>\intel-xess with upstream SHA-256 verification.
		return []string{ToolGetXess}, nil
	case "config":
		return nil, errors.New(i18n.T("拒绝执行 darner config：它会触发目录迁移和着色器缓存移动，不是只读命令"))
	default:
		return nil, fmt.Errorf(i18n.T("未知工具 %q（支持：preload、clear-shaders、zip-logs、nv-profile、get-xess）"), tool)
	}
}

// RunDarnerTool runs darner.exe <tool> with the working directory fixed to
// darner.exe's directory, merging stdout and stderr and delivering them to
// onLine one line at a time (line endings removed). The process inherits the
// launcher's environment. Use RunDarnerToolContext for a cancellable run.
func RunDarnerTool(paths Paths, tool string, onLine func(string)) error {
	return RunDarnerToolContext(context.Background(), paths, tool, onLine)
}

// RunDarnerToolContext is RunDarnerTool with cancellation. When ctx is done
// the whole process tree is terminated: on Windows through
// `taskkill /T /F /PID <pid>` (which walks children and grandchildren that
// preload workers may spawn) with os.Process.Kill as a fallback; on other
// platforms the process itself is killed. Cancellation returns ctx.Err().
//
// onLine is called synchronously from a reader goroutine while the process
// runs; it should not block indefinitely. It is not called after ctx is
// cancelled.
func RunDarnerToolContext(ctx context.Context, paths Paths, tool string, onLine func(string)) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	args, err := toolCommandArgs(paths, tool)
	if err != nil {
		return err
	}
	exe := strings.TrimSpace(paths.DarnerExe)
	if exe == "" {
		return errors.New(i18n.T("未定位 darner.exe"))
	}
	st, err := os.Stat(exe)
	if err != nil {
		return fmt.Errorf(i18n.T("无法读取 %s：%w"), exe, err)
	}
	if st.IsDir() {
		return fmt.Errorf(i18n.T("%s 是目录，不是 darner.exe"), exe)
	}
	cwd := dirPath(exe)
	if cwd == "" {
		cwd = paths.DarnerDir
	}
	if cwd == "" {
		return fmt.Errorf(i18n.T("无法确定 %s 所在目录"), exe)
	}

	if strings.TrimSpace(tool) == ToolPreload && !fileExists(strings.TrimSpace(paths.GameExe)) {
		// Bare preload compiles for the default pipeline folder, not the
		// game's; refuse like LaunchPreload does.
		return errors.New(i18n.T("未定位游戏程序，无法预编译：请先选择包含 ") + GameExeName + i18n.T(" 的游戏目录"))
	}

	// One OS pipe for both streams: cmd.Stdout and cmd.Stderr are the same
	// *os.File, so exec.Cmd hands both child handles to the same pipe and
	// stdout/stderr stay merged in the order the process wrote them.
	pr, pw, err := os.Pipe()
	if err != nil {
		return fmt.Errorf(i18n.T("创建输出管道失败：%w"), err)
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Dir = cwd
	// Always pass the resolved environment: in independent-directory mode
	// this redirects DARNER_HOME/CACHE/DATA/GAME_DIR so tools (preload,
	// clear-shaders, nv-profile, zip-logs) never fall back to the C: default
	// home and rewrite shader-replace there.
	// Also pin the resolved game/data/cache folders outside independent
	// mode, so clear-shaders/zip-logs/preload act on the same folders the
	// launcher shows (manual overrides included) instead of folders.txt.
	toolEnv := LaunchEnv(paths)
	var pin []string
	if g := strings.TrimSpace(paths.GameDir); g != "" {
		pin = append(pin, GameDirVar+"="+g)
	}
	// Pin data/cache only when they diverge from the home-derived layout
	// (manual override or explicit env) and no folder migration is pending,
	// so folders::apply migration is never short-circuited.
	if d := strings.TrimSpace(paths.DataDir); d != "" && !paths.MigrationPending &&
		(paths.Home == "" || !samePath(d, joinPath(paths.Home, "data"))) {
		pin = append(pin, DataVar+"="+d)
	}
	if c := strings.TrimSpace(paths.CacheDir); c != "" && !paths.CacheMovePending &&
		(paths.Home == "" || !samePath(c, joinPath(paths.Home, CacheInHomeName))) {
		pin = append(pin, CacheVar+"="+c)
	}
	cmd.Env = withoutPickedMarkers(mergeEnv(toolEnv, pin))
	cmd.Stdout = pw
	cmd.Stderr = pw
	hideCommandWindow(cmd)
	cmd.Cancel = func() error { return killProcessTree(cmd.Process) }
	cmd.WaitDelay = 5 * time.Second
	if err := cmd.Start(); err != nil {
		_ = pr.Close()
		_ = pw.Close()
		return fmt.Errorf(i18n.T("启动 %s %s 失败：%w"), basePath(exe), strings.Join(args, " "), err)
	}
	// The process scanner sees any darner.exe child. Preload is the only tool
	// that means the game/precompiler is active; read-only tools (zip-logs,
	// nv-profile, clear-shaders) must not set the "game running" lock.
	releaseIgnored := func() {}
	if strings.TrimSpace(tool) != ToolPreload {
		releaseIgnored = ignoreProcessPID(cmd.Process.Pid)
	}
	defer releaseIgnored()
	// The child owns its inherited pipe handle now; close the parent's copy so
	// the reader sees EOF as soon as the process tree exits.
	_ = pw.Close()

	var nvLines []string
	lineFn := onLine
	if strings.TrimSpace(tool) == ToolNVProfile {
		lineFn = func(line string) {
			nvLines = append(nvLines, line)
			if onLine != nil {
				onLine(line)
			}
		}
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		defer pr.Close()
		scanToolLines(ctx, pr, lineFn)
	}()

	waitErr := cmd.Wait()
	// Let the reader drain what is left in the pipe. The process is gone, so
	// EOF follows at once unless an orphaned child inherited the write handle;
	// closing the read end then unblocks the reader instead of hanging.
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		_ = pr.Close()
		<-done
	}
	if strings.TrimSpace(tool) == ToolNVProfile && onLine != nil && ctx.Err() == nil {
		if hint := nvProfileHint(strings.Join(nvLines, "\n")); hint != "" {
			onLine(hint)
		}
	}
	if waitErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return fmt.Errorf(i18n.T("%s %s 执行失败：%w"), basePath(exe), strings.Join(args, " "), waitErr)
	}
	return nil
}

// nvProfileHint inspects `darner nv-profile` status output (read-only) for a
// renamed/moved exe or an unset shader heap and returns an administrator hint.
// It never runs `--mb` and never elevates privileges.
func nvProfileHint(output string) string {
	low := strings.ToLower(output)
	mismatch := strings.Contains(low, "not the one found by name") ||
		strings.Contains(low, "in no profile") ||
		strings.Contains(low, "shader heap not set") ||
		strings.Contains(low, "invalid_user_privilege") ||
		strings.Contains(low, "administrator") ||
		strings.Contains(low, "privilege")
	if !mismatch {
		return ""
	}
	return i18n.T("提示：nv-profile 检测到着色器堆未设置或配置失配；请以管理员身份运行 darner.exe nv-profile --mb 2048 重新设置（需要管理员权限，启动器不会自动提权）。")
}

// scanToolLines reads r line by line on '\n', stripping a trailing '\r'. The
// final unterminated line is still delivered.
func scanToolLines(ctx context.Context, r io.Reader, onLine func(string)) {
	br := bufio.NewReader(r)
	for {
		line, err := br.ReadString('\n')
		if len(line) > 0 {
			line = strings.TrimSuffix(line, "\n")
			line = strings.TrimSuffix(line, "\r")
			if onLine != nil && ctx.Err() == nil {
				onLine(line)
			}
		}
		if err != nil {
			return
		}
	}
}

// killProcessTree terminates p and its descendants. Windows uses taskkill /T
// /F so grandchildren spawned by preload's worker processes are included;
// taskkill has a short timeout and p.Kill is the fallback. On other platforms
// only the direct process is killed (the launcher targets Windows).
func killProcessTree(p *os.Process) error {
	if p == nil {
		return nil
	}
	if runtime.GOOS == "windows" {
		tkCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		tk := exec.CommandContext(tkCtx, "taskkill.exe", "/T", "/F", "/PID", strconv.Itoa(p.Pid))
		hideCommandWindow(tk)
		_ = tk.Run()
	}
	if err := p.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}

// OpenFolder opens an existing directory in Windows Explorer. It does not
// create missing directories: an empty, missing or non-directory path is an
// error, and non-Windows platforms return an unsupported error.
func OpenFolder(path string) error {
	p := strings.TrimSpace(path)
	if p == "" {
		return errors.New(i18n.T("待打开的目录路径为空"))
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return fmt.Errorf(i18n.T("无法解析路径 %s：%w"), p, err)
	}
	st, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf(i18n.T("目录不存在或无法访问：%s"), abs)
	}
	if !st.IsDir() {
		return fmt.Errorf(i18n.T("%s 不是目录"), abs)
	}
	if runtime.GOOS != "windows" {
		return fmt.Errorf(i18n.T("打开文件夹仅支持 Windows（当前平台 %s 不支持 explorer）：%s"), runtime.GOOS, abs)
	}
	cmd := exec.Command("explorer.exe", abs)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf(i18n.T("无法启动 Explorer 打开 %s：%w"), abs, err)
	}
	// explorer.exe often exits immediately (reusing an open window) and its
	// exit code is not a reliable success signal. Release our handle without
	// waiting for it.
	_ = cmd.Process.Release()
	return nil
}

// LogDir returns the directory to open for Darner's logs. When a play log
// exists it is that log's directory; otherwise the first existing candidate
// following logdetect's search order (home\logs, beside darner, beside the
// darner folder, local app data fallback); when none exists yet, the primary
// expected location.
func LogDir(paths Paths) string {
	if latest := latestPlayLog(paths); latest != "" {
		return dirPath(latest)
	}
	dirs := modLogDirs(paths)
	for _, d := range dirs {
		if dirExists(d) {
			return d
		}
	}
	if len(dirs) > 0 {
		return dirs[0]
	}
	return ""
}

// LatestLog returns the newest Darner play log path, using logdetect's rules
// (main play logs only: play.log or darner-play-*.log, excluding native
// companion logs) without modifying logdetect.
func LatestLog(paths Paths) (string, bool) {
	p := latestPlayLog(paths)
	if p == "" {
		return "", false
	}
	return p, true
}
