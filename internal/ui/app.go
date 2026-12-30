// Package ui draws the darner-dina window with MyGo's native UI toolkit.
//
// M2: formal black/white/gray interface (1180×760, 216px sidebar), first-run
// onboarding, overview (mode/console, launch, environment check, VRAM presets)
// and the graphics/frame-generation pages wired to internal/core.
package ui

import (
	"context"
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cycocyco/darner-dina/assets"
	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/profile"
	"github.com/cycocyco/darner-dina/internal/saves"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

const (
	windowWidth  = 1180
	windowHeight = 760

	sidebarWidth = 216
	titleBarH    = 46

	darnerRepoURL   = "https://git.gtahub.st/TrustNo1/Darner"
	launcherRepoURL = "https://github.com/cycocyco/darner-dina"
)

// Page indexes match navItems: 概览, 画面, 帧生成, 控制, 模组, 相册,
// 运行时, 工具与日志, 关于.
const (
	pageOverview = iota
	pageGraphics
	pageFrameGen
	pageControls
	pageMods
	pageAlbum
	pageRuntime
	pageTools
	pageAbout
)

// Options injects test dependencies and overrides. The zero value is the real
// application: system environment, %LOCALAPPDATA%\darner-dina\config.json,
// native dialogs, system browser and real process launching.
type Options struct {
	BaseDir       string
	Env           core.Env
	VersionProbe  func(exe string) string
	OpenURL       func(url string) error
	OpenPath      func(path string) error
	OpenFolder    func(path string) error
	OpenFile      func(opts mygo.OpenDialogOptions) ([]string, error)
	OpenDir       func(opts mygo.OpenDialogOptions) ([]string, error)
	SaveFile      func(opts mygo.SaveDialogOptions) (string, error)
	LaunchGame    func(exe string) (int, error)
	LaunchGameEnv func(exe string, extraEnv []string) (int, error)
	LaunchPreload func(exe, game string) (int, error)
	// RunTool is a hook over core.RunDarnerToolContext. Tests inject it; the
	// real app runs darner.exe preload / clear-shaders / zip-logs.
	RunTool func(ctx context.Context, paths core.Paths, tool string, onLine func(string)) error
	// MigrateSaves is a hook over saves.Migrate. Tests inject it; the real app
	// copies the source saves folder into the destination with a timestamped
	// backup of any existing destination.
	MigrateSaves func(srcDir, dstDir string) (saves.Result, error)
	// SavesInfo, ExportSaves and ImportSaves are hooks over saves.Info,
	// saves.ExportZip and saves.Import. Tests inject them; the real app uses
	// the saves package.
	SavesInfo   func(dir string) saves.SaveInfo
	ExportSaves func(savesDir, storageDir, zipPath string, includeStorage bool) (saves.Result, error)
	ImportSaves func(src, savesDir, storageDir string) (saves.Result, error)
	// LastLaunchMode and VersionNotes are hooks over core.LastLaunchMode and
	// core.VersionNotes. Tests inject them; the real app uses core.
	LastLaunchMode func(paths core.Paths) (mode, reason string, ok bool)
	VersionNotes   func(version string) []string
	// ListRuntimes, DownloadRuntime and ReuseRuntime are hooks over
	// core.ListRuntimes, core.DownloadRuntime and core.ReuseRuntime. Tests
	// inject them; the real app uses core.
	ListRuntimes    func(paths core.Paths) []core.RuntimeItem
	DownloadRuntime func(paths core.Paths, id, source string, progress func(done, total int64)) error
	ReuseRuntime    func(paths core.Paths, id string, srcDir string) error
	// ScanMove and ExecuteMove are hooks over core.ScanMove and core.ExecuteMove.
	// Tests inject them; the real app scans and moves Darner files into an
	// independent directory.
	ScanMove    func(paths core.Paths, targetDir string) (core.MovePlan, error)
	ExecuteMove func(paths core.Paths, plan core.MovePlan, progress func(done, total int64, current string)) error
	// CheckUpdate, InstallUpdate and Relaunch are hooks over core.CheckUpdate,
	// the signed MyGo updater and mygo.App.Relaunch. Tests inject them; the
	// real app checks for a newer launcher version, installs it in the
	// background and restarts into it.
	CheckUpdate func(ctx context.Context) (core.UpdateInfo, bool)
	// CheckUpdateDetailed, when set, distinguishes latest from
	// unreachable for manual-check feedback. Tests may inject it; the
	// real app uses core.CheckUpdateDetailed.
	CheckUpdateDetailed func(ctx context.Context) (core.UpdateInfo, core.UpdateCheckStatus)
	InstallUpdate       func(ctx context.Context, progress func(downloaded, total int64)) error
	Relaunch            func()
	// UpdateEnabled reports whether this build can install signed updates
	// (mygo.Updater.Enabled). nil means enabled, which keeps tests and plain
	// UI renders able to exercise the update flow with injected hooks.
	UpdateEnabled func() bool
}

// App holds the window state. Signals drive the reactive parts; filesystem
// state is recomputed by reload()/refreshStatus().
type App struct {
	win  *mygo.Window
	opts Options

	env       core.Env
	base      string
	baseAuto  bool // base came from the Darner folder beside darner.exe, not from tests
	cfg       core.LauncherConfig
	paths     core.Paths
	ws        *core.Workspace
	version   string
	running   bool
	launching bool // a launch was just issued; guards double-clicks until the
	// process monitor sees the game (or the guard window expires)
	launchAt time.Time
	// dialogErr carries a native-dialog failure from the dialog goroutine
	// back to the main thread; dialogs must not touch UI state directly.
	dialogErr string
	guide     bool
	dirty     map[string]bool
	watchExe  atomic.Value // string; read by the process monitor goroutine

	page       *mgo.Signal[int]
	rev        *mgo.Signal[int]
	langRev    *mgo.Signal[int] // bumped only on UI language switch
	statusRev  *mgo.Signal[int]
	presetSig  *mgo.Signal[int]
	messageSig *mgo.Signal[string]
	dirtySig   *mgo.Signal[int]

	// Self-drawn title bar state.
	maximizedSig *mgo.Signal[bool]

	// Mods page state.
	disableAllMods   bool
	pendingDeleteMod core.ModInfo
	deleteModOpen    *mgo.Signal[bool]
	modsTab          *mgo.Signal[int]

	// Album page state.
	albumTab      *mgo.Signal[int]
	albumSort     *mgo.Signal[int] // 0 = grouped by date, 1 = all flat
	albumZoom     *mgo.Signal[int] // index into albumZoomCols
	albumRev      *mgo.Signal[int]
	albumThumbRev *mgo.Signal[int]
	albumItems    []albumItem
	albumLoaded   bool
	albumSel      int // index into the filtered list, -1 = viewer closed
	albumMsg      string
	albumByPath   map[string]int
	albumThumbs   *albumThumbStore
	albumQueue    *core.AlbumThumbQueue
	albumThumbDir string
	albumFullBm   *mgo.Bitmap // decoded original for the viewer
	albumFullKey  string      // albumThumbKey of albumFullBm / in-flight decode

	// Runtime page state.
	runtimes       []core.RuntimeItem
	runtimesLoaded bool
	downloadingID  string
	reusingID      string
	runtimePct     *mgo.Signal[int] // download progress in permille (0..1000)
	runtimeErrID   string
	runtimeErr     string
	reuseErrID     string
	reuseErr       string

	// Profile sharing (M4) state.
	profilesOpen         bool
	pendingDeleteEntry   profileEntry
	deleteProfileOpen    *mgo.Signal[bool]
	pendingOverwriteID   string
	pendingOverwriteName string
	overwriteOpen        *mgo.Signal[bool]
	saveDialogOpen       *mgo.Signal[bool]
	saveNameSig          *mgo.Signal[string]
	profileSaveError     *mgo.Signal[string]
	importPreviewOpen    *mgo.Signal[bool]
	pendingImport        *profile.Profile
	pendingImportDiff    profileDiff
	applyPreviewOpen     *mgo.Signal[bool]
	pendingApplyEntry    profileEntry
	pendingApplyDiff     profileDiff
	profileDialogErr     *mgo.Signal[string]

	// Configured page search queries (graphics / frame generation).
	graphicsSearch *mgo.Signal[string]
	graphicsTab    *mgo.Signal[int]
	controlsTab    *mgo.Signal[int]
	// Folded setting cards (persisted in config.CollapsedCards).
	collapsedCards map[string]bool
	expandedCards  map[string]bool
	collapsedRev   *mgo.Signal[int]
	frameGenSearch *mgo.Signal[string]
	controlsSearch *mgo.Signal[string]

	// Expert settings groups start collapsed; expanded only on click or when
	// a search matches one of their rows.
	graphicsExpertOpen *mgo.Signal[bool]
	frameGenExpertOpen *mgo.Signal[bool]

	// Tools & logs page state.
	toolRunning      string
	toolCancel       context.CancelFunc
	toolLog          []string
	toolLogRev       *mgo.Signal[int]
	clearConfirmOpen *mgo.Signal[bool]
	latestLogShown   bool
	latestLogPath    string
	latestLogText    string
	latestLogErr     string

	// Save migration state (tools & logs page).
	saveSrcDir    string
	saveDstDir    string
	saveResult    string
	saveResultErr bool
	saving        bool

	// Save management state (tools & logs page).
	saveProfileID            string
	saveIncludeStorage       bool
	saveBusy                 string
	saveMgmtResult           string
	saveMgmtResultErr        bool
	saveImportConfirmOpen    *mgo.Signal[bool]
	pendingSaveImport        string
	pendingSaveImportSaves   string
	pendingSaveImportStorage string

	// Independent directory organization state (tools & logs page).
	moveTargetDir   string
	movePlan        *core.MovePlan
	moveScanning    bool
	moveScanErr     string
	moveBusy        bool
	moveConfirmOpen *mgo.Signal[bool]
	movePct         *mgo.Signal[int]
	moveCurrentSig  *mgo.Signal[string]
	moveProgressSig *mgo.Signal[string]
	moveDoneBytes   int64
	moveTotalBytes  int64
	moveCurrent     string
	moveResult      string
	moveResultErr   bool

	// Automatic update state (sidebar entry + About page).
	updateState   updateState
	updateVersion string
	updatePct     *mgo.Signal[int] // download progress in permille (0..1000)
	updateRev     *mgo.Signal[int]
	updateErr     string
	updateRun     int
}

// NewApp returns the application with default (real) dependencies. Passing nil
// is fine for view tests; window actions dereference the window only in real
// dialogs/launching.
func NewApp(win *mygo.Window) *App {
	return NewAppWithOptions(win, Options{})
}

// NewAppWithOptions returns the application with injected dependencies.
func NewAppWithOptions(win *mygo.Window, opts Options) *App {
	if opts.Env == nil {
		opts.Env = core.SystemEnv()
	}
	baseAuto := false
	if opts.BaseDir == "" {
		// Our persistent files belong in the Darner folder beside darner.exe,
		// not beside a copy of our exe that a player put on the Desktop.
		if exe, err := os.Executable(); err == nil {
			d := filepath.Dir(exe)
			if fileExists(filepath.Join(d, core.DarnerExeName)) {
				opts.BaseDir = d
				baseAuto = true
			}
		}
	}
	if opts.VersionProbe == nil {
		opts.VersionProbe = core.ProbeVersion
	}
	if opts.OpenURL == nil {
		opts.OpenURL = func(u string) error { return mygo.Shell.OpenExternal(u) }
	}
	if opts.OpenPath == nil {
		opts.OpenPath = func(p string) error { return mygo.Shell.OpenPath(p) }
	}
	if opts.OpenFolder == nil {
		opts.OpenFolder = core.OpenFolder
	}
	if opts.LaunchGame == nil {
		opts.LaunchGame = core.LaunchGame
	}
	if opts.LaunchGameEnv == nil {
		// core injects the independent-directory env (DARNER_HOME etc.)
		// alongside extra vars such as DARNER_NO_MODS=1.
		opts.LaunchGameEnv = core.LaunchGameEnv
	}
	if opts.LaunchPreload == nil {
		opts.LaunchPreload = core.LaunchPreload
	}
	if opts.RunTool == nil {
		opts.RunTool = core.RunDarnerToolContext
	}
	if opts.MigrateSaves == nil {
		opts.MigrateSaves = saves.Migrate
	}
	if opts.SavesInfo == nil {
		opts.SavesInfo = saves.Info
	}
	if opts.ExportSaves == nil {
		opts.ExportSaves = saves.ExportZip
	}
	if opts.ImportSaves == nil {
		opts.ImportSaves = saves.Import
	}
	if opts.LastLaunchMode == nil {
		opts.LastLaunchMode = core.LastLaunchMode
	}
	if opts.VersionNotes == nil {
		opts.VersionNotes = core.VersionNotes
	}
	if opts.ListRuntimes == nil {
		opts.ListRuntimes = core.ListRuntimes
	}
	if opts.DownloadRuntime == nil {
		opts.DownloadRuntime = core.DownloadRuntimeWithSource
	}
	if opts.ReuseRuntime == nil {
		opts.ReuseRuntime = core.ReuseRuntime
	}
	if opts.ScanMove == nil {
		opts.ScanMove = core.ScanMove
	}
	if opts.ExecuteMove == nil {
		opts.ExecuteMove = core.ExecuteMove
	}
	if opts.CheckUpdate == nil {
		opts.CheckUpdate = core.CheckUpdate
	}
	if opts.InstallUpdate == nil {
		opts.InstallUpdate = func(ctx context.Context, progress func(downloaded, total int64)) error {
			checkCtx, cancel := context.WithTimeout(ctx, updateInstallCheckTimeout)
			defer cancel()
			up, err := mygo.Updater.Check(checkCtx)
			if err != nil {
				return err
			}
			if up == nil {
				return errors.New(i18n.T("未找到可安装的更新"))
			}
			return up.Install(ctx, progress)
		}
	}
	if opts.Relaunch == nil {
		opts.Relaunch = func() { mygo.App.Relaunch() }
	}
	a := &App{
		win:                   win,
		opts:                  opts,
		env:                   opts.Env,
		base:                  opts.BaseDir,
		baseAuto:              baseAuto,
		dirty:                 map[string]bool{},
		page:                  mgo.NewSignal(0),
		rev:                   mgo.NewSignal(0),
		langRev:               mgo.NewSignal(0),
		statusRev:             mgo.NewSignal(0),
		presetSig:             mgo.NewSignal(-1),
		messageSig:            mgo.NewSignal(""),
		dirtySig:              mgo.NewSignal(0),
		maximizedSig:          mgo.NewSignal(false),
		runtimePct:            mgo.NewSignal(0),
		deleteModOpen:         mgo.NewSignal(false),
		modsTab:               mgo.NewSignal(0),
		deleteProfileOpen:     mgo.NewSignal(false),
		overwriteOpen:         mgo.NewSignal(false),
		saveDialogOpen:        mgo.NewSignal(false),
		saveNameSig:           mgo.NewSignal(""),
		profileSaveError:      mgo.NewSignal(""),
		importPreviewOpen:     mgo.NewSignal(false),
		applyPreviewOpen:      mgo.NewSignal(false),
		profileDialogErr:      mgo.NewSignal(""),
		graphicsSearch:        mgo.NewSignal(""),
		graphicsTab:           mgo.NewSignal(0),
		albumTab:              mgo.NewSignal(0),
		albumSort:             mgo.NewSignal(0),
		albumZoom:             mgo.NewSignal(albumZoomDefault),
		albumRev:              mgo.NewSignal(0),
		albumThumbRev:         mgo.NewSignal(0),
		albumSel:              -1,
		controlsTab:           mgo.NewSignal(0),
		collapsedCards:        map[string]bool{},
		expandedCards:         map[string]bool{},
		collapsedRev:          mgo.NewSignal(0),
		frameGenSearch:        mgo.NewSignal(""),
		controlsSearch:        mgo.NewSignal(""),
		graphicsExpertOpen:    mgo.NewSignal(false),
		frameGenExpertOpen:    mgo.NewSignal(false),
		toolLogRev:            mgo.NewSignal(0),
		clearConfirmOpen:      mgo.NewSignal(false),
		saveImportConfirmOpen: mgo.NewSignal(false),
		moveConfirmOpen:       mgo.NewSignal(false),
		movePct:               mgo.NewSignal(0),
		moveCurrentSig:        mgo.NewSignal(""),
		moveProgressSig:       mgo.NewSignal(""),
		updatePct:             mgo.NewSignal(0),
		updateRev:             mgo.NewSignal(0),
	}
	a.reload()
	return a
}

// SetWindow attaches the window after NewWindow returns.
func (a *App) SetWindow(win *mygo.Window) {
	a.win = win
	if win == nil {
		return
	}
	win.OnMaximize(func() { a.setMaximized(true) })
	win.OnUnmaximize(func() { a.setMaximized(false) })
	a.setMaximized(win.IsMaximized())
}

// ShowWindow brings the main window back to the front. The second instance
// only forwards its command line and exits, so the first instance answers by
// showing itself.
func (a *App) ShowWindow() {
	if a.win == nil {
		return
	}
	// A second launch just forwards here; settings may have changed in game
	// (F1) since this instance loaded them, so re-read before showing.
	if !a.running {
		a.reload()
	}
	a.win.Restore()
	a.win.Show()
	a.win.Focus()
}

// RegisterFonts registers the bundled MiSans faces. Failure is non-fatal: text
// falls back to the system UI font.
func RegisterFonts() {
	for _, f := range assets.Fonts() {
		if err := mgo.RegisterFont(f.Data, f.Family); err != nil {
			log.Printf("register font %s: %v", f.Family, err)
		}
	}
}

// WindowOptions returns the main window options.
func WindowOptions(app *App) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title:           "Darner-Dina",
		Width:           windowWidth,
		Height:          windowHeight,
		MinWidth:        900,
		MinHeight:       600,
		Frameless:       true,
		Transparent:     true,
		CornerRadius:    14,
		BackgroundColor: "#171717",
		Content:         mgo.View(app.view),
	}
}

var iconBitmapOnce sync.Once
var iconBitmap *mgo.Bitmap

func appIconBitmap() *mgo.Bitmap {
	iconBitmapOnce.Do(func() {
		bm, err := mgo.DecodeBitmap(assets.IconPNG())
		if err != nil {
			log.Printf("decode icon: %v", err)
			return
		}
		iconBitmap = bm
	})
	return iconBitmap
}

// Icons are parsed once, outside the view.
var (
	iconOverview  = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="7" height="7" rx="1.5"/><rect x="14" y="3" width="7" height="7" rx="1.5"/><rect x="3" y="14" width="7" height="7" rx="1.5"/><rect x="14" y="14" width="7" height="7" rx="1.5"/></svg>`))
	iconGraphics  = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4" width="18" height="13" rx="2"/><path d="M9 21h6M12 17v4"/></svg>`))
	iconFrameGen  = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M13 2 4.5 13.5H11L9.5 22 19 10h-6.5L13 2z"/></svg>`))
	iconControls  = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="6" width="20" height="12" rx="2"/><path d="M6 10h.01M10 10h.01M14 10h.01M18 10h.01M7 14h10"/></svg>`))
	iconMods      = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3 3.5 7.5v9L12 21l8.5-4.5v-9L12 3z"/><path d="M3.5 7.5 12 12l8.5-4.5M12 12v9"/></svg>`))
	iconAlbum     = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="M12 21.35l-1.45-1.32C5.4 15.36 2 12.28 2 8.5 2 5.42 4.42 3 7.5 3c1.74 0 3.41.81 4.5 2.09C13.09 3.81 14.76 3 16.5 3 19.58 3 22 5.42 22 8.5c0 3.78-3.4 6.86-8.55 11.54L12 21.35z"/></svg>`))
	iconRuntime   = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3 4 7.5v9L12 21l8-4.5v-9L12 3z"/><path d="m4 7.5 8 4.5 8-4.5M12 12v9"/><circle cx="12" cy="12" r="2.5"/></svg>`))
	iconTools     = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M14.7 6.3a4.5 4.5 0 0 0-6 6L3 18l3 3 5.7-5.7a4.5 4.5 0 0 0 6-6L14 13l-3-3 3.7-3.7z"/></svg>`))
	iconAbout     = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 8h.01"/></svg>`))
	iconGitHub    = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><path d="M12 .297c-6.63 0-12 5.373-12 12 0 5.303 3.438 9.8 8.205 11.385.6.113.82-.258.82-.577 0-.285-.01-1.04-.015-2.04-3.338.724-4.042-1.61-4.042-1.61C4.422 18.07 3.633 17.7 3.633 17.7c-1.087-.744.084-.729.084-.729 1.205.084 1.838 1.236 1.838 1.236 1.07 1.835 2.809 1.305 3.495.998.108-.776.417-1.305.76-1.605-2.665-.3-5.466-1.332-5.466-5.93 0-1.31.465-2.38 1.235-3.22-.135-.303-.54-1.523.105-3.176 0 0 1.005-.322 3.3 1.23.96-.267 1.98-.399 3-.405 1.02.006 2.04.138 3 .405 2.28-1.552 3.285-1.23 3.285-1.23.645 1.653.24 2.873.12 3.176.765.84 1.23 1.91 1.23 3.22 0 4.61-2.805 5.625-5.475 5.92.42.36.81 1.096.81 2.22 0 1.606-.015 2.896-.015 3.286 0 .315.21.69.825.57C20.565 22.092 24 17.592 24 12.297c0-6.627-5.373-12-12-12"/></svg>`))
	iconGitBranch = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="6" cy="5" r="2.5"/><circle cx="6" cy="19" r="2.5"/><circle cx="18" cy="8" r="2.5"/><path d="M6 7.5v9M18 10.5c0 4-6 3-10.5 6"/></svg>`))
)

var navItems = []struct {
	label string
	icon  *mgo.SVG
}{
	{"概览", iconOverview},
	{"画面", iconGraphics},
	{"帧生成", iconFrameGen},
	{"控制", iconControls},
	{"模组", iconMods},
	{"相册", iconAlbum},
	{"运行时", iconRuntime},
	{"工具与日志", iconTools},
	{"关于", iconAbout},
}

// view builds the window's interface. It runs once, as the window opens.
func (a *App) view() {
	c := mgo.Current()
	c.SetTheme(newTheme())

	mgo.Column().
		Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Background(colBackground),
		).
		Children(func() {
			a.titleBar()
			mgo.Row().
				Style(
					s.Grow(1),
					s.Width(s.Fill),
					s.MinHeight(0),
					s.Direction(s.Horizontal),
					s.Align(s.Stretch),
					s.Background(colBackground),
				).
				Children(func() {
					a.sidebar()
					mgo.Column().
						Style(
							s.Grow(1),
							s.Height(s.Fill),
							s.MinWidth(0),
							s.MinHeight(0),
							s.Background(colBackground),
						).
						Children(func() {
							// The album viewer bypasses the scroll view: inside
							// it, content height is the content's own, so a
							// maximized window left the picture at the top and
							// the bottom bar mid-screen. Outside, it fills the
							// content area at any window size.
							mgo.Dynamic(func() {
								a.page.Get()
								a.albumRev.Get()
								if a.page.Get() == pageAlbum && a.albumSel >= 0 {
									mgo.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.MinHeight(0), s.Padding(0, 32, 0, 32)).Children(func() {
										a.albumPage()
									})
									return
								}
								mgo.ScrollView().
									Style(s.Grow(1), s.Width(s.Fill), s.MinWidth(0), s.Padding(0, 32, 0, 32)).
									Children(func() {
										mgo.Dynamic(func() {
											a.page.Get()
											a.rev.Get()
											switch a.page.Get() {
											case pageOverview:
												if a.profilesOpen {
													a.profilesPage()
												} else {
													a.overviewPage()
												}
											case pageGraphics:
												a.graphicsPage()
											case pageFrameGen:
												a.frameGenPage()
											case pageControls:
												a.controlsPage()
											case pageMods:
												a.modsPage()
											case pageAlbum:
												a.albumPage()
											case pageRuntime:
												a.runtimePage()
											case pageTools:
												a.toolsPage()
											case pageAbout:
												a.aboutPage()
											default:
												a.placeholderPage(a.page.Get())
											}
										})
									})
							})
						})
				})
		})
}

func (a *App) sidebar() {
	mgo.Column().
		Style(
			s.Width(sidebarWidth),
			s.Height(s.Fill),
			s.NoShrink(true),
			s.Background(colSidebar),
			s.BorderWidth(0, 1, 0, 0),
			s.BorderColor(colBorder),
			s.Padding(18, 14, 16),
		).
		Children(func() {
			// Navigation; rebuilt when the active page changes.
			mgo.Dynamic(func() {
				a.langRev.Get()
				active := a.page.Get()
				mgo.Column().Style(s.Gap(2)).Children(func() {
					for i, item := range navItems {
						idx := i
						item := item
						on := idx == active
						base := s.Of(
							s.Height(36),
							s.Padding(0, 10),
							s.Gap(10),
							s.Align(s.Center),
							s.Radius(8),
							s.Cursor(s.CursorPointer),
						)
						if idx == pageAlbum && on {
							// Album entry: selected #AD7FAE, hover #CCA3CC,
							// heart #F1D4F1; unselected matches other entries.
							base = s.Of(base, s.Background(s.Hex("#AD7FAE")), s.TextColor(s.Hex("#ffffff")))
						} else if idx == pageAlbum {
							base = s.Of(base, s.TextColor(colTextMuted),
								s.Hover(s.Background(s.Hex("#CCA3CC")), s.TextColor(s.Hex("#ffffff"))))
						} else if on {
							base = s.Of(base, s.Background(colSurfaceHover), s.TextColor(s.Hex("#ffffff")))
						} else {
							base = s.Of(base, s.TextColor(colTextMuted), s.Hover(s.Background(colSurface), s.TextColor(colTextDim)))
						}
						mgo.Row().
							Label(i18n.T(item.label)).
							Style(base).
							OnClick(func() {
								if idx == 0 && a.profilesOpen {
									a.profilesOpen = false
									a.bump()
								}
								if idx == pageRuntime {
									a.refreshRuntimes()
								}
								if idx == pageAlbum {
									a.refreshAlbum()
								}
								a.page.Set(idx)
							}).
							Children(func() {
								iconStyle := s.Of(s.Width(17), s.Height(17), s.NoShrink(true))
								if idx == pageAlbum {
									iconStyle = s.Of(iconStyle, s.TextColor(s.Hex("#F1D4F1")))
								}
								mgo.Icon(item.icon).Style(iconStyle)
								mgo.Text(i18n.T(item.label)).Style(
									s.FontSize(13.5),
									s.FontWeight(s.Medium),
								)
							})
					}
				})
			})

			mgo.Dynamic(func() {
				a.langRev.Get()
				a.updateRev.Get()
				a.updateSidebarEntry()
			})

			mgo.Spacer()

			mgo.Dynamic(func() {
				a.langRev.Get()
				a.updateRev.Get()
				a.updateSidebarFooter()
			})

			mgo.Dynamic(func() {
				a.langRev.Get()
				mgo.Column().Style(s.Gap(8)).Children(func() {
					outlineRepoButton(i18n.T("Darner 仓库"), iconGitBranch, func() {
						a.openURL(darnerRepoURL)
					})
					outlineRepoButton(i18n.T("启动器仓库"), iconGitHub, func() {
						a.openURL(launcherRepoURL)
					})
				})
			})

			mgo.Dynamic(func() {
				a.langRev.Get()
				a.statusRev.Get()
				a.statusCard()
			})
		})
}

func (a *App) statusCard() {
	mgo.Column().
		Style(
			s.Width(s.Fill),
			s.Margin(10, 0, 0, 0),
			s.Background(colStatus),
			s.BorderWidth(1),
			s.BorderColor(colBorder),
			s.Radius(10),
			s.Padding(12),
			s.Gap(6),
		).
		Children(func() {
			// Adapted-version notice (blue). The readiness/version/mode
			// lines were removed to free sidebar space for new entries.
			mgo.Text(i18n.T("Happy New Year")).
				Label(i18n.T("适配版本注明")).
				Style(
					s.FontSize(11), s.FontWeight(s.Semibold),
					s.TextColor(colBlue), s.LineHeight(1.45),
				)
		})
}

// lastLaunchLine describes the actual mode of the previous launch, read from
// Darner's log (Native or fell back to Classic plus the reason).
func (a *App) lastLaunchLine() (string, bool) {
	mode, reason, ok := a.opts.LastLaunchMode(a.paths)
	if !ok {
		return "", false
	}
	label, reason := launchModeDisplay(mode, reason)
	if label == "" {
		return "", false
	}
	line := i18n.T("上次启动：") + label
	if r := strings.TrimSpace(reason); r != "" {
		line += "（" + r + "）"
	}
	return line, true
}

func launchModeLabel(mode string) string {
	label, _ := launchModeDisplay(mode, "")
	return label
}

// launchModeDisplay turns core.LastLaunchMode's mode/reason into a user
// label: Native, Classic, or 回退 Classic when Classic came from a fallback.
func launchModeDisplay(mode, reason string) (label, why string) {
	m := strings.TrimSpace(mode)
	if m == "" {
		return "", ""
	}
	low := strings.ToLower(m)
	why = i18n.T(strings.TrimSpace(reason))
	switch {
	case low == "native":
		return "Native", why
	case low == "classic":
		if why != "" && !strings.Contains(why, i18n.T("设置选择了 Classic")) {
			return i18n.T("回退 Classic"), why
		}
		return "Classic", why
	case strings.Contains(m, "回退") || strings.Contains(low, "fallback"):
		return i18n.T("回退 Classic"), why
	case strings.Contains(low, "native"):
		return "Native", why
	case strings.Contains(low, "classic"):
		if why != "" && !strings.Contains(why, i18n.T("设置选择了 Classic")) {
			return i18n.T("回退 Classic"), why
		}
		return "Classic", why
	default:
		return m, why
	}
}

func (a *App) versionNoteList() []string {
	v := strings.TrimSpace(a.version)
	if v == "" || v == i18n.T("未知") || v == i18n.T("未定位") {
		return nil
	}
	var out []string
	for _, n := range a.opts.VersionNotes(v) {
		if strings.TrimSpace(n) != "" {
			out = append(out, n)
		}
	}
	return out
}

func (a *App) statusInfo() (title, line1, line2 string, dot s.Color) {
	if a.ws == nil || a.paths.DarnerExe == "" || validateDarnerExeUI(a.paths.DarnerExe) != nil {
		return i18n.T("未定位"), i18n.T("darner 版本：未定位"), i18n.T("当前模式：未定位"), colRed
	}
	version := i18n.T("未定位")
	if v := a.displayVersion(); v != "" {
		version = v
	}
	mode := a.modeString()
	if mode == "" {
		mode = i18n.T("未定位")
	}
	line1 = "darner " + version
	line2 = mode
	if version == i18n.T("未定位") {
		line1 = i18n.T("darner 版本：未定位")
	}
	if a.running {
		return i18n.T("游戏运行中"), line1, line2, colAmber
	}
	chk := core.EnvCheck(a.paths, a.env)
	switch {
	case chk.Bad > 0:
		return i18n.T("未就绪"), line1, line2, colRed
	case chk.Warnings > 0:
		return i18n.T("基本就绪"), line1, line2, colAmber
	case a.paths.GameExe == "" || !fileExists(a.paths.GameExe):
		return i18n.T("未就绪"), line1, line2, colRed
	default:
		return i18n.T("已就绪"), line1, line2, colGreen
	}
}

func (a *App) displayVersion() string {
	v := strings.TrimSpace(a.version)
	if v == "" || v == i18n.T("未知") || v == i18n.T("未定位") {
		return ""
	}
	if !strings.HasPrefix(v, "v") && !strings.HasPrefix(v, "V") {
		v = "v" + v
	}
	return v
}

func (a *App) modeString() string {
	if a.ws == nil {
		return ""
	}
	console, err := a.ws.Effective("console")
	if err != nil {
		return ""
	}
	con := "Series X"
	if strings.EqualFold(console.Raw, "series-s") {
		con = "Series S"
	} else if !strings.EqualFold(console.Raw, "series-x") {
		con = console.Raw
	}
	return con
}

// ---- state management ----

func (a *App) reload() {
	cfg, _, exists, err := core.LoadConfig(a.env, a.base)
	if err != nil {
		a.setMessage(i18n.T("读取启动器配置失败：") + err.Error())
		cfg = core.LauncherConfig{}
	}
	// One-time migration: the launcher config used to live in
	// %LOCALAPPDATA%\darner-dina. It now lives in the Darner folder beside
	// darner.exe (baseAuto). When that place has none yet, take the old one.
	if err == nil && !exists && a.baseAuto {
		if legacy, legacyPath, lex, lerr := core.LoadConfig(a.env, ""); lerr == nil && lex {
			cfg = legacy
			if _, serr := core.SaveConfig(a.env, a.base, cfg); serr == nil {
				_ = os.Remove(legacyPath)
			}
		}
	}
	a.cfg = cfg
	a.collapsedCards = map[string]bool{}
	for _, k := range cfg.CollapsedCards {
		a.collapsedCards[k] = true
	}
	a.expandedCards = map[string]bool{}
	for _, k := range cfg.ExpandedCards {
		a.expandedCards[k] = true
	}
	// Album sort choice, persisted as a sentinel key in CollapsedCards
	// (see albumSortAllKey in album.go).
	if a.collapsedCards[albumSortAllKey] {
		a.albumSort.Set(1)
	} else {
		a.albumSort.Set(0)
	}
	a.albumZoom.Set(albumZoomFromKeys(a.collapsedCards))
	// UI language: persisted choice wins; first run follows the system
	// (Chinese -> zh-CN, everything else English) and persists it.
	if a.cfg.Language == "" {
		// main() seeded i18n from the system language before the app was
		// built; persist that as the first-run choice.
		a.cfg.Language = string(i18n.Current())
		a.saveConfig()
	} else {
		i18n.Set(i18n.Parse(a.cfg.Language))
	}
	a.disableAllMods = a.loadDisableAllMods()
	a.paths = core.DiscoverPaths(a.env, a.cfg)
	// A darner.exe that already sits in its own independent folder is detected
	// by DiscoverPaths even when the config has no independent_dir yet (the
	// files were moved by hand, or an older config). Remember it so later
	// saves and the move page agree with what the paths already say.
	if a.cfg.IndependentDir == "" && a.paths.IndependentDir != "" {
		a.cfg.IndependentDir = a.paths.IndependentDir
		a.saveConfig()
	}
	a.watchExe.Store(a.paths.DarnerExe)
	a.runtimesLoaded = false
	ws, err := core.LoadWorkspace(a.paths, a.env)
	if err != nil {
		// Never keep the previous workspace: its paths may point at the
		// old installation, and edits would silently land there.
		a.ws = nil
		a.setMessage(i18n.T("读取配置文件失败：") + err.Error())
	} else {
		a.ws = ws
	}
	// A scanned move plan is only valid for the paths it was scanned
	// against; any reload (new exe/game/data dir) invalidates it.
	if !a.moveBusy && !a.moveScanning {
		a.movePlan = nil
		a.moveScanErr = ""
	}
	a.version = a.cfg.DarnerVersion
	if a.paths.DarnerExe != "" && validateDarnerExeUI(a.paths.DarnerExe) == nil && a.version == "" {
		v := a.opts.VersionProbe(a.paths.DarnerExe)
		if v == "" {
			v = i18n.T("未知")
		}
		a.version = v
		a.cfg.DarnerVersion = v
		a.saveConfig()
	}
	exeOK := a.paths.DarnerExe != "" && validateDarnerExeUI(a.paths.DarnerExe) == nil
	gameOK := a.paths.GameExe != "" && fileExists(a.paths.GameExe)
	valid := exeOK && gameOK
	a.guide = !a.cfg.OnboardingDone || !valid
	if a.cfg.OnboardingDone && !valid {
		switch {
		case a.paths.DarnerExe == "":
			a.setMessage(i18n.T("未定位 darner.exe，请重新选择。"))
		case !exeOK:
			a.setMessage(i18n.T("Darner 本体已失效或文件名不是 darner.exe，请改名后重新选择。"))
		case !gameOK:
			a.setMessage(i18n.T("游戏目录中没有 game_scarlett_master.exe，请重新选择。"))
		}
	}
	if a.ws != nil {
		a.presetSig.Set(core.MatchPreset(a.paths, a.env))
	} else {
		a.presetSig.Set(-1)
	}
	if a.guide {
		a.profilesOpen = false
	}
	a.dirty = map[string]bool{}
	a.dirtySig.Set(0)
	a.bump()
}

func (a *App) bump() {
	a.rev.Set(a.rev.Peek() + 1)
	a.statusRev.Set(a.statusRev.Peek() + 1)
	a.messageSig.Set(a.message())
	a.maybeAutoRestartUpdate()
}

func (a *App) reloadWorkspaceAndRedraw() {
	ws, err := core.LoadWorkspace(a.paths, a.env)
	if err != nil {
		a.setMessage(i18n.T("重新加载配置失败：") + err.Error())
		return
	}
	a.ws = ws
	a.presetSig.Set(core.MatchPreset(a.paths, a.env))
	a.rev.Set(a.rev.Peek() + 1)
	a.statusRev.Set(a.statusRev.Peek() + 1)
}

func (a *App) refreshStatus() {
	a.statusRev.Set(a.statusRev.Peek() + 1)
}

func (a *App) message() string { return a.messageSig.Peek() }

func (a *App) setMessage(msg string) {
	a.messageSig.Set(msg)
}

func (a *App) saveConfig() {
	if _, err := core.SaveConfig(a.env, a.base, a.cfg); err != nil {
		a.setMessage(i18n.T("保存启动器配置失败：") + err.Error())
		return
	}
	a.mergeDisableAllModsIntoConfig()
}

func (a *App) openURL(u string) {
	fn := func() {
		if err := a.opts.OpenURL(u); err != nil {
			a.setMessage(i18n.T("无法打开链接：") + err.Error())
		}
	}
	if a.win == nil {
		fn()
		return
	}
	go func() {
		if err := a.opts.OpenURL(u); err != nil {
			a.win.Update(func() { a.setMessage(i18n.T("无法打开链接：") + err.Error()) })
		}
	}()
}

// afterDialog runs the blocking native dialog off the main thread (when a
// window exists) and applies the result on the main thread. Tests have no
// window, so injected stubs run synchronously.
func (a *App) afterDialog(get func() (string, bool), apply func(string)) {
	a.dialogErr = ""
	if a.win == nil {
		if v, ok := get(); ok {
			apply(v)
		} else if a.dialogErr != "" {
			a.setMessage(a.dialogErr)
			a.bump()
		}
		return
	}
	go func() {
		v, ok := get()
		a.win.Update(func() {
			if ok {
				apply(v)
			} else if a.dialogErr != "" {
				a.setMessage(a.dialogErr)
				a.bump()
			}
		})
	}()
}

func (a *App) pickFile(title string, filters []mygo.FileFilter) func() (string, bool) {
	return func() (string, bool) {
		opts := mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       title,
			ButtonLabel: i18n.T("选择"),
			Filters:     filters,
		}
		var paths []string
		var err error
		if a.opts.OpenFile != nil {
			paths, err = a.opts.OpenFile(opts)
		} else {
			paths, err = mygo.Dialog.Open(opts)
		}
		if err != nil {
			a.dialogErr = i18n.T("打开文件对话框失败：") + err.Error()
			return "", false
		}
		if len(paths) == 0 {
			return "", false
		}
		return paths[0], true
	}
}

func (a *App) pickDir(title string) func() (string, bool) {
	return func() (string, bool) {
		opts := mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       title,
			ButtonLabel: i18n.T("选择"),
			Directory:   true,
		}
		var paths []string
		var err error
		if a.opts.OpenDir != nil {
			paths, err = a.opts.OpenDir(opts)
		} else {
			paths, err = mygo.Dialog.Open(opts)
		}
		if err != nil {
			a.dialogErr = i18n.T("打开文件夹对话框失败：") + err.Error()
			return "", false
		}
		if len(paths) == 0 {
			return "", false
		}
		return paths[0], true
	}
}

func (a *App) pickFiles(title string, filters []mygo.FileFilter, multiple bool) func() ([]string, bool) {
	return func() ([]string, bool) {
		opts := mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       title,
			ButtonLabel: i18n.T("选择"),
			Filters:     filters,
			Multiple:    multiple,
		}
		var paths []string
		var err error
		if a.opts.OpenFile != nil {
			paths, err = a.opts.OpenFile(opts)
		} else {
			paths, err = mygo.Dialog.Open(opts)
		}
		if err != nil {
			a.dialogErr = i18n.T("打开文件对话框失败：") + err.Error()
			return nil, false
		}
		if len(paths) == 0 {
			return nil, false
		}
		return paths, true
	}
}

func (a *App) pickSave(title, defaultName string, filters []mygo.FileFilter) func() (string, bool) {
	return func() (string, bool) {
		opts := mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       title,
			DefaultPath: defaultName,
			ButtonLabel: i18n.T("保存"),
			Filters:     filters,
		}
		var path string
		var err error
		if a.opts.SaveFile != nil {
			path, err = a.opts.SaveFile(opts)
		} else {
			path, err = mygo.Dialog.Save(opts)
		}
		if err != nil {
			a.dialogErr = i18n.T("打开保存对话框失败：") + err.Error()
			return "", false
		}
		if strings.TrimSpace(path) == "" {
			return "", false
		}
		return path, true
	}
}

// afterDialogMulti is afterDialog for dialogs returning several paths.
func (a *App) afterDialogMulti(get func() ([]string, bool), apply func([]string)) {
	a.dialogErr = ""
	if a.win == nil {
		if v, ok := get(); ok {
			apply(v)
		} else if a.dialogErr != "" {
			a.setMessage(a.dialogErr)
			a.bump()
		}
		return
	}
	go func() {
		v, ok := get()
		a.win.Update(func() {
			if ok {
				apply(v)
			} else if a.dialogErr != "" {
				a.setMessage(a.dialogErr)
				a.bump()
			}
		})
	}()
}

func (a *App) chooseDarnerExe() {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定路径选择。"))
		a.bump()
		return
	}
	probedVersion := ""
	get := func() (string, bool) {
		path, ok := a.pickFile(i18n.T("选择 darner.exe"), []mygo.FileFilter{
			{Name: "darner.exe", Extensions: []string{"exe"}},
			{Name: i18n.T("所有文件"), Extensions: []string{"*"}},
		})()
		if !ok {
			return "", false
		}
		if err := validateDarnerExeUI(path); err != nil {
			a.dialogErr = i18n.T("无法使用该文件：") + err.Error()
			return "", false
		}
		probedVersion = a.opts.VersionProbe(path)
		if probedVersion == "" {
			probedVersion = i18n.T("未知")
		}
		return path, true
	}
	a.afterDialog(get, func(path string) {
		if a.running {
			a.setMessage(i18n.T("游戏运行中，已锁定路径选择。"))
			a.bump()
			return
		}
		a.cfg.DarnerVersion = probedVersion
		a.cfg.DarnerExe = path
		// Reselecting the exe elsewhere invalidates a recorded
		// independent directory: discovery must re-derive home/data/
		// cache from the new location (manual data/cache picks in the
		// config still win). Reload re-detects an independent layout
		// beside the new exe when one exists.
		if a.cfg.IndependentDir != "" && !strings.EqualFold(filepath.Dir(path), a.cfg.IndependentDir) {
			a.cfg.IndependentDir = ""
		}
		if a.cfg.GameDir == "" || !fileExists(joinPathUI(a.cfg.GameDir, core.GameExeName)) {
			if d, _ := core.DiscoverGameDir(path, a.env); d != "" {
				a.cfg.GameDir = d
			}
		}
		a.saveConfig()
		a.reload()
		a.setMessage(i18n.T("已定位 Darner 本体，路径已按新位置重新发现。"))
		a.messageSig.Set(a.message())
	})
}

func (a *App) chooseGameDir() {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定路径选择。"))
		a.bump()
		return
	}
	get := func() (string, bool) {
		path, ok := a.pickDir(i18n.T("选择游戏目录（含 game_scarlett_master.exe）"))()
		if !ok {
			return "", false
		}
		if !fileExists(joinPathUI(path, core.GameExeName)) {
			a.dialogErr = i18n.T("所选目录未找到 ") + core.GameExeName
			return "", false
		}
		return path, true
	}
	a.afterDialog(get, func(path string) {
		if a.running {
			a.setMessage(i18n.T("游戏运行中，已锁定路径选择。"))
			a.bump()
			return
		}
		a.cfg.GameDir = path
		a.saveConfig()
		a.reload()
		a.setMessage(i18n.T("已定位游戏目录：") + path)
	})
}

func (a *App) chooseDataDir() {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定路径选择。"))
		a.bump()
		return
	}
	a.afterDialog(a.pickDir(i18n.T("选择 data 目录")), func(path string) {
		if a.running {
			a.setMessage(i18n.T("游戏运行中，已锁定路径选择。"))
			a.bump()
			return
		}
		a.cfg.DataDir = path
		a.saveConfig()
		a.reload()
		a.setMessage(i18n.T("已手动选择数据目录：") + path)
	})
}

func (a *App) chooseCacheDir() {
	if a.running {
		a.setMessage(i18n.T("游戏运行中，已锁定路径选择。"))
		a.bump()
		return
	}
	a.afterDialog(a.pickDir(i18n.T("选择缓存目录")), func(path string) {
		if a.running {
			a.setMessage(i18n.T("游戏运行中，已锁定路径选择。"))
			a.bump()
			return
		}
		a.cfg.CacheDir = path
		a.saveConfig()
		a.reload()
		a.setMessage(i18n.T("已手动选择缓存目录：") + path)
	})
}

// lockedPathSelection reports whether path reselection is locked because
// the game is running, mirroring the other path choosers.
func (a *App) lockedPathSelection() bool {
	if !a.running {
		return false
	}
	a.setMessage(i18n.T("游戏运行中，已锁定路径选择。"))
	a.bump()
	return true
}

// chooseSettingsFile re-points the data directory from a picked
// settings.ini (<data>\\<TitleID>\\settings.ini).
func (a *App) chooseSettingsFile() {
	if a.lockedPathSelection() {
		return
	}
	titleID := a.paths.Title.ID
	get := func() (string, bool) {
		path, ok := a.pickFile(i18n.T("选择设置文件（settings.ini）"), []mygo.FileFilter{
			{Name: "settings.ini", Extensions: []string{"ini"}},
			{Name: i18n.T("所有文件"), Extensions: []string{"*"}},
		})()
		if !ok {
			return "", false
		}
		if _, err := core.DataDirFromSettingsFile(path, titleID); err != nil {
			a.dialogErr = i18n.T("无法使用该文件：") + err.Error()
			return "", false
		}
		return path, true
	}
	a.afterDialog(get, func(path string) {
		if a.lockedPathSelection() {
			return
		}
		data, err := core.DataDirFromSettingsFile(path, titleID)
		if err != nil {
			a.setMessage(i18n.T("无法使用该文件：") + err.Error())
			a.bump()
			return
		}
		a.cfg.DataDir = data
		a.saveConfig()
		a.reload()
		a.setMessage(i18n.T("已按所选设置文件定位数据目录：") + data)
	})
}

// chooseDLSS5File copies a picked nvngx_dlssnr.dll beside darner.exe, the
// only place Darner loads it from.
func (a *App) chooseDLSS5File() {
	if a.lockedPathSelection() {
		return
	}
	get := func() (string, bool) {
		path, ok := a.pickFile(i18n.T("选择 DLSS 5 神经渲染文件（nvngx_dlssnr.dll）"), []mygo.FileFilter{
			{Name: "nvngx_dlssnr.dll", Extensions: []string{"dll"}},
			{Name: i18n.T("所有文件"), Extensions: []string{"*"}},
		})()
		if !ok {
			return "", false
		}
		if err := core.ValidateDLSS5File(path); err != nil {
			a.dialogErr = i18n.T("无法使用该文件：") + err.Error()
			return "", false
		}
		return path, true
	}
	a.afterDialog(get, func(path string) {
		if a.lockedPathSelection() {
			return
		}
		dst := joinPathUI(a.paths.DarnerDir, core.DLSS5RuntimeName)
		if err := core.InstallBesideExe(path, dst); err != nil {
			a.setMessage(i18n.T("放置 DLSS 5 文件失败：") + err.Error())
			a.bump()
			return
		}
		a.reload()
		a.setMessage(i18n.T("已将 nvngx_dlssnr.dll 放到 darner.exe 同目录。"))
	})
}

// chooseD3D12File copies a picked D3D12Core.dll into <darner>\\D3D12\\.
func (a *App) chooseD3D12File() {
	if a.lockedPathSelection() {
		return
	}
	get := func() (string, bool) {
		path, ok := a.pickFile(i18n.T("选择 D3D12 运行时（D3D12Core.dll）"), []mygo.FileFilter{
			{Name: "D3D12Core.dll", Extensions: []string{"dll"}},
			{Name: i18n.T("所有文件"), Extensions: []string{"*"}},
		})()
		if !ok {
			return "", false
		}
		if err := core.ValidateD3D12File(path); err != nil {
			a.dialogErr = i18n.T("无法使用该文件：") + err.Error()
			return "", false
		}
		return path, true
	}
	a.afterDialog(get, func(path string) {
		if a.lockedPathSelection() {
			return
		}
		dst := joinPathUI(a.paths.DarnerDir, "D3D12", "D3D12Core.dll")
		if err := core.InstallBesideExe(path, dst); err != nil {
			a.setMessage(i18n.T("放置 D3D12 运行时失败：") + err.Error())
			a.bump()
			return
		}
		a.reload()
		a.setMessage(i18n.T("已将 D3D12Core.dll 放到 darner.exe 旁的 D3D12 文件夹。"))
	})
}

// chooseSDKDirs records manually selected DLSS/FSR SDK folders; launch
// injects them as DARNER_DLSS_PATH / DARNER_FSR_PATH.
func (a *App) chooseSDKDirs() {
	if a.lockedPathSelection() {
		return
	}
	get := func() (string, bool) {
		path, ok := a.pickDir(i18n.T("选择 DLSS / FSR 目录（或含 dlss、fsr 的文件夹）"))()
		if !ok {
			return "", false
		}
		if _, _, err := core.InterpretSDKDir(path); err != nil {
			a.dialogErr = i18n.T("无法使用该目录：") + err.Error()
			return "", false
		}
		return path, true
	}
	a.afterDialog(get, func(path string) {
		if a.lockedPathSelection() {
			return
		}
		dlss, fsr, err := core.InterpretSDKDir(path)
		if err != nil {
			a.setMessage(i18n.T("无法使用该目录：") + err.Error())
			a.bump()
			return
		}
		if dlss != "" {
			a.cfg.DLSSDir = dlss
		}
		if fsr != "" {
			a.cfg.FSRDir = fsr
		}
		a.saveConfig()
		a.reload()
		a.setMessage(i18n.T("已手动选择 DLSS / FSR 目录。"))
	})
}

func (a *App) enterMain() {
	if validateDarnerExeUI(a.paths.DarnerExe) != nil {
		a.setMessage(i18n.T("请先选择有效的 darner.exe。"))
		return
	}
	if !fileExists(a.paths.GameExe) {
		a.setMessage(i18n.T("请先选择包含 ") + core.GameExeName + i18n.T(" 的游戏目录。"))
		return
	}
	a.cfg.OnboardingDone = true
	a.saveConfig()
	a.guide = false
	a.setMessage("")
	a.bump()
}

// launchGuardWindow is how long a just-issued launch blocks another one.
// The process monitor polls once a second and Darner can take a while to
// appear, so without this a double-click starts two game processes.
const launchGuardWindow = 15 * time.Second

// tryBeginLaunch records a launch attempt, reporting false when one was
// already issued inside the guard window.
func (a *App) tryBeginLaunch(now time.Time) bool {
	if a.launching && now.Sub(a.launchAt) < launchGuardWindow {
		return false
	}
	a.launching = true
	a.launchAt = now
	return true
}

// foregroundBusyTask names a background task that must finish before the
// game starts: launching mid-move / mid-save-import / mid-runtime-replace
// makes Darner read half-moved files.
func (a *App) foregroundBusyTask() string {
	switch {
	case a.moveBusy || a.moveScanning:
		return i18n.T("独立目录整理")
	case a.saveBusy != "" || a.saving:
		return i18n.T("存档操作")
	case a.downloadingID != "" || a.reusingID != "":
		return i18n.T("运行时下载/复用")
	case a.toolRunning != "":
		return i18n.T("Darner 工具")
	}
	return ""
}

func (a *App) onStartGame() {
	if a.running {
		return
	}
	if task := a.foregroundBusyTask(); task != "" {
		a.setMessage(task + i18n.T("进行中，请等待完成后再启动游戏。"))
		a.bump()
		return
	}
	// Headless tests launch synchronously through stubs; the guard only
	// matters with a real window, where launching is asynchronous.
	if a.win != nil && !a.tryBeginLaunch(time.Now()) {
		a.setMessage(i18n.T("游戏正在启动，请勿重复点击。"))
		return
	}
	if validateDarnerExeUI(a.paths.DarnerExe) != nil {
		a.setMessage(i18n.T("未定位 darner.exe。"))
		return
	}
	if !fileExists(a.paths.GameExe) {
		a.setMessage(i18n.T("未找到 ") + core.GameExeName + "。")
		return
	}
	for _, item := range core.PreflightLaunch(a.paths, a.env) {
		if item.Status == core.CheckBad {
			a.launching = false
			a.setMessage(i18n.T("启动前检查未通过：") + item.Title + "。" + item.Detail)
			return
		}
	}
	exe := a.paths.DarnerExe
	extraEnv := a.launchEnv()
	okMsg := i18n.T("已启动 darner.exe（裸启动，工作目录固定为 exe 所在目录")
	var notes []string
	if a.disableAllMods {
		notes = append(notes, i18n.T("已注入 DARNER_NO_MODS=1 禁用全部模组"))
	}
	if dir := a.selectedModsDir(); dir != "" {
		notes = append(notes, i18n.T("已注入 DARNER_MODS_DIR=")+dir)
	}
	if len(notes) > 0 {
		okMsg += "；" + strings.Join(notes, "，")
	}
	okMsg += "）。"
	if a.win == nil {
		if _, err := a.opts.LaunchGameEnv(exe, extraEnv); err != nil {
			a.launching = false
			a.setMessage(i18n.T("启动 darner.exe 失败：") + err.Error())
		} else {
			a.setMessage(okMsg)
		}
		return
	}
	go func() {
		_, err := a.opts.LaunchGameEnv(exe, extraEnv)
		a.win.Update(func() {
			if err != nil {
				a.launching = false
				a.setMessage(i18n.T("启动 darner.exe 失败：") + err.Error())
			} else {
				a.setMessage(okMsg)
				a.watchLaunch(a.launchAt)
			}
		})
	}()
}

// watchLaunch polls core.DiagnoseLaunch after a start so a launch that
// exits early or stalls without a window surfaces a message instead of
// leaving the user staring at "已启动". Stops once the game is running,
// the launch failed, or ten minutes pass.
func (a *App) watchLaunch(since time.Time) {
	if a.win == nil {
		return
	}
	paths := a.paths
	go func() {
		deadline := time.Now().Add(10 * time.Minute)
		for time.Now().Before(deadline) {
			time.Sleep(2 * time.Second)
			d := core.DiagnoseLaunch(paths, since)
			switch d.State {
			case core.LaunchExitedEarly:
				a.win.Update(func() {
					a.launching = false
					a.setMessage(d.Message)
					a.bump()
				})
				return
			case core.LaunchStaleLog:
				a.win.Update(func() {
					a.setMessage(d.Message)
					a.bump()
				})
				return
			}
			if d.State == core.LaunchPreparing && d.LogAge > 0 {
				// Log is moving: shader preparation etc. Keep waiting quietly.
			}
		}
	}()
}

// launchEnv returns the extra environment variables injected when launching
// the game: the "disable all mods" master switch sets DARNER_NO_MODS=1, and
// the chosen display_mode is passed directly. Darner's own menu bridge only
// forwards "borderless" to DARNER_DISPLAY_MODE (run.rs menu_rows); "windowed"
// is dropped there, so the launcher injects the value itself.
func (a *App) launchEnv() []string {
	var out []string
	if a.disableAllMods {
		out = append(out, "DARNER_NO_MODS=1")
	}
	if a.ws != nil {
		if ev, err := a.ws.Effective("display_mode"); err == nil && (ev.Raw == "windowed" || ev.Raw == "borderless") {
			// An env var already in this process is inherited by the child as
			// it is; don't replace it with the file's value.
			if !(ev.Locked && ev.LockedIn == "env") {
				out = append(out, "DARNER_DISPLAY_MODE="+ev.Raw)
			}
		}
	}
	if dir := a.selectedModsDir(); dir != "" {
		out = append(out, core.ModsDirVar+"="+dir)
	}
	return out
}

func (a *App) onPreload() {
	if a.running {
		return
	}
	if task := a.foregroundBusyTask(); task != "" {
		a.setMessage(task + i18n.T("进行中，请等待完成后再预编译。"))
		a.bump()
		return
	}
	if a.win != nil && !a.tryBeginLaunch(time.Now()) {
		a.setMessage(i18n.T("正在启动，请勿重复点击。"))
		return
	}
	if validateDarnerExeUI(a.paths.DarnerExe) != nil {
		a.setMessage(i18n.T("未定位 darner.exe。"))
		return
	}
	exe := a.paths.DarnerExe
	game := a.paths.GameExe
	if !fileExists(game) {
		game = ""
	}
	if a.win == nil {
		if _, err := a.opts.LaunchPreload(exe, game); err != nil {
			a.launching = false
			a.setMessage(i18n.T("启动预编译失败：") + err.Error())
		} else {
			a.setMessage(i18n.T("已启动预编译：darner.exe preload") + preloadSuffix(game))
		}
		return
	}
	go func() {
		_, err := a.opts.LaunchPreload(exe, game)
		a.win.Update(func() {
			if err != nil {
				a.launching = false
				a.setMessage(i18n.T("启动预编译失败：") + err.Error())
			} else {
				a.setMessage(i18n.T("已启动预编译：darner.exe preload") + preloadSuffix(game))
			}
		})
	}()
}

func preloadSuffix(game string) string {
	if game == "" {
		return ""
	}
	return " " + basePathUI(game)
}

func (a *App) onApplyPreset(id string) {
	if a.running {
		return
	}
	if a.moveBusy || a.moveScanning {
		a.setMessage(i18n.T("独立目录整理进行中，已锁定设置修改。"))
		a.bump()
		return
	}
	applied, skipped, err := core.ApplyPreset(a.paths, a.env, id)
	if err != nil {
		a.setMessage(i18n.T("应用预设失败：") + err.Error())
		a.reloadWorkspaceAndRedraw()
		return
	}
	a.reloadWorkspaceAndRedraw()
	msg := fmt.Sprintf(i18n.T("已应用 %s 预设，共写入 %d 项，原配置已备份为 .bak。"), id, len(applied))
	if len(skipped) > 0 {
		msg += fmt.Sprintf(i18n.T(" 跳过 %d 项由环境变量固定的设置。"), len(skipped))
	}
	a.setMessage(msg)
}

func (a *App) onResetGraphics() {
	if a.running {
		return
	}
	if a.moveBusy || a.moveScanning {
		a.setMessage(i18n.T("独立目录整理进行中，已锁定设置修改。"))
		a.bump()
		return
	}
	if err := core.ResetGraphicsDefaults(a.paths, a.env); err != nil {
		a.setMessage(i18n.T("还原本页默认失败：") + err.Error())
		a.reloadWorkspaceAndRedraw()
		return
	}
	a.reloadWorkspaceAndRedraw()
	a.setMessage(i18n.T("已还原本页默认值，原配置已备份为 .bak。"))
}

func (a *App) commitSetting(key, raw string) {
	if a.running || a.ws == nil {
		return
	}
	if a.moveBusy || a.moveScanning {
		// Settings files are being relocated; a write now would land in
		// the old location (or race the move).
		a.setMessage(i18n.T("独立目录整理进行中，已锁定设置修改。"))
		a.bump()
		return
	}
	if locked, _ := a.ws.Locked(key); locked {
		return
	}
	if err := a.ws.SetValue(key, raw); err != nil {
		a.onWriteError(err)
		return
	}
	a.dirty[key] = true
	a.dirtySig.Set(len(a.dirty))
	a.presetSig.Set(core.MatchPreset(a.paths, a.env))
	a.refreshStatus()
	a.setMessage("")
}

func (a *App) onWriteError(err error) {
	msg := friendlyError(err)
	if errors.Is(err, core.ErrStampChanged) {
		if ws, rerr := core.LoadWorkspace(a.paths, a.env); rerr == nil {
			a.ws = ws
			msg += i18n.T("（已重新加载磁盘内容）")
		}
	}
	a.setMessage(msg)
	a.rev.Set(a.rev.Peek() + 1)
	a.refreshStatus()
}

func friendlyError(err error) string {
	switch {
	case errors.Is(err, core.ErrStampChanged):
		return i18n.T("保存失败：") + err.Error()
	case errors.Is(err, core.ErrLocked):
		return i18n.T("无法修改：") + err.Error()
	case errors.Is(err, core.ErrInvalidValue):
		return i18n.T("无法保存：") + err.Error()
	default:
		return i18n.T("保存失败：") + err.Error()
	}
}

// WatchProcesses polls full-path process detection for darner.exe and
// native\darner.exe (excluding this launcher). When the game exits, the
// workspace is reloaded so F1's writes show up.
func (a *App) WatchProcesses() {
	if a.win == nil {
		return
	}
	go func() {
		last := false
		for {
			exe, _ := a.watchExe.Load().(string)
			run, _ := core.GameRunning(exe)
			if run != last {
				last = run
				a.win.Update(func() { a.setRunning(run) })
			}
			time.Sleep(time.Second)
		}
	}()
}

func (a *App) setRunning(run bool) {
	if a.running == run {
		return
	}
	was := a.running
	a.running = run
	if run {
		a.launching = false
	}
	if was && !run {
		if ws, err := core.LoadWorkspace(a.paths, a.env); err == nil {
			a.ws = ws
			a.setMessage(i18n.T("游戏已退出，已解锁编辑并重新读取配置。"))
		} else {
			a.ws = nil
			a.setMessage(i18n.T("游戏已退出，但重新读取配置失败：") + err.Error())
		}
	}
	a.bump()
}

// setRunningForTest is used by UI tests to exercise the lock.
func (a *App) setRunningForTest(run bool) { a.setRunning(run) }

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func joinPathUI(base string, elems ...string) string {
	all := append([]string{base}, elems...)
	return filepath.Join(all...)
}

func basePathUI(path string) string {
	return filepath.Base(path)
}
