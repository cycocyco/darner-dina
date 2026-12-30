package ui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/profile"
	"github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"
)

var registerFontsOnce sync.Once

func ensureFonts() { registerFontsOnce.Do(RegisterFonts) }

const testSettings = `; constructed UI test fixture
[picture]
resolution = 2560x1440
frame_rate = 120
motion_blur = off
upscaler = dlss
upscaler_mode = balanced
upscaler_sharpening = 0.2
frame_generation = 2x
texture_detail = full
unknown_key = keep_me
[untested]
; a comment
`

const testMenu = `; constructed UI test fixture
engine = native
console = series-x
ray_reconstruction = 1
`

const testDLSS = `enabled = On
preset = 2
style = 1
intensity = 80%
tone = 100%
structure = 90%
skin = Auto
mask = Off
ui = On
`

const testControls = `; constructed UI test fixture
profile = darner
sensitivity = 1
`

type uiFixture struct {
	t         *testing.T
	tmp       string
	local     string
	darnerDir string
	gameDir   string
	exe       string
	gameExe   string
	titleDir  string
	env       core.Env
	dirs      []string
	files     []string
	app       *App
	tt        *mgo.Tester
	urls      []string
	opened    []string
	launches  []string
	launchEnv [][]string
	preloads  []string
	batches   [][]string
	saveQueue []string
	openCalls []mygo.OpenDialogOptions
	saveCalls []mygo.SaveDialogOptions
}

type fixtureOpts struct {
	withConfig   bool
	onboarded    bool
	settings     string
	menu         string
	dlss         string
	controls     string
	skipSettings bool
	skipDLSS5DLL bool
	skipFSR      bool
	noGame       bool
	envExtra     map[string]string
	dirQueue     []string
	fileQueue    []string
	fileBatches  [][]string
	saveQueue    []string
	version      string
	createDarner bool
}

func newUIFixture(t *testing.T, opts fixtureOpts) *uiFixture {
	t.Helper()
	ensureFonts()
	tmp := t.TempDir()
	f := &uiFixture{
		t:         t,
		tmp:       tmp,
		local:     filepath.Join(tmp, "LocalAppData"),
		darnerDir: filepath.Join(tmp, "Darner"),
		gameDir:   filepath.Join(tmp, "Game"),
	}
	f.exe = filepath.Join(f.darnerDir, "darner.exe")
	f.gameExe = filepath.Join(f.gameDir, core.GameExeName)
	f.dirs = append(f.dirs, f.darnerDir, f.gameDir, f.local)
	for _, d := range f.dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(f.exe, make([]byte, 2<<20), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.MkdirAll(filepath.Join(f.darnerDir, "D3D12"), 0o755)
	_ = os.WriteFile(filepath.Join(f.darnerDir, "D3D12", "D3D12Core.dll"), []byte("d3d12"), 0o644)
	_ = os.MkdirAll(filepath.Join(f.darnerDir, "dlss"), 0o755)
	if !opts.skipFSR {
		_ = os.MkdirAll(filepath.Join(f.darnerDir, "fsr"), 0o755)
	}
	if !opts.skipDLSS5DLL {
		fh, err := os.Create(filepath.Join(f.darnerDir, core.DLSS5RuntimeName))
		if err != nil {
			t.Fatal(err)
		}
		if err := fh.Truncate(core.DLSS5RuntimeSize); err != nil {
			t.Fatal(err)
		}
		_ = fh.Close()
	}
	if !opts.noGame {
		if err := os.WriteFile(f.gameExe, make([]byte, 2<<20), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(f.gameDir, "MicrosoftGame.config"),
			[]byte("<Game><TitleId>ABCD1234</TitleId></Game>"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The fixture's Darner folder carries the feature folders (D3D12/dlss/fsr),
	// so core treats it as an independent-directory install: data lives beside
	// darner.exe rather than under %LOCALAPPDATA%\darner.
	f.titleDir = filepath.Join(f.darnerDir, "data", "ABCD1234")
	if err := os.MkdirAll(f.titleDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if !opts.skipSettings {
		settings := opts.settings
		if settings == "" {
			settings = testSettings
		}
		if err := os.WriteFile(filepath.Join(f.titleDir, "settings.ini"), []byte(settings), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	menu := opts.menu
	if menu == "" {
		menu = testMenu
	}
	_ = os.WriteFile(filepath.Join(f.titleDir, "menu_style.ini"), []byte(menu), 0o644)
	dlss := opts.dlss
	if dlss == "" {
		dlss = testDLSS
	}
	_ = os.WriteFile(filepath.Join(f.titleDir, "dlss5.ini"), []byte(dlss), 0o644)
	controls := opts.controls
	if controls == "" {
		controls = testControls
	}
	_ = os.WriteFile(filepath.Join(f.titleDir, "controls.ini"), []byte(controls), 0o644)

	f.env = core.Env{"LOCALAPPDATA": f.local}
	for k, v := range opts.envExtra {
		f.env[k] = v
	}
	if opts.withConfig {
		cfg := core.LauncherConfig{
			DarnerExe:      f.exe,
			GameDir:        f.gameDir,
			DarnerVersion:  opts.version,
			OnboardingDone: opts.onboarded,
		}
		if cfg.DarnerVersion == "" {
			cfg.DarnerVersion = "v2026.12.24.04"
		}
		if _, err := core.SaveConfig(f.env, f.local, cfg); err != nil {
			t.Fatal(err)
		}
	}
	f.files = append(f.files, opts.fileQueue...)
	f.batches = append(f.batches, opts.fileBatches...)
	f.saveQueue = append(f.saveQueue, opts.saveQueue...)
	appOpts := Options{
		BaseDir: f.local,
		Env:     f.env,
		VersionProbe: func(exe string) string {
			if opts.version != "" {
				return opts.version
			}
			return "v2026.12.24.04"
		},
		OpenURL: func(u string) error {
			f.urls = append(f.urls, u)
			return nil
		},
		OpenPath: func(p string) error {
			f.opened = append(f.opened, p)
			return nil
		},
		OpenFolder: func(p string) error {
			f.opened = append(f.opened, p)
			return nil
		},
		OpenFile: func(o mygo.OpenDialogOptions) ([]string, error) {
			f.openCalls = append(f.openCalls, o)
			if len(f.batches) > 0 {
				p := f.batches[0]
				f.batches = f.batches[1:]
				return p, nil
			}
			if len(f.files) == 0 {
				return nil, nil
			}
			p := f.files[0]
			f.files = f.files[1:]
			return []string{p}, nil
		},
		SaveFile: func(o mygo.SaveDialogOptions) (string, error) {
			f.saveCalls = append(f.saveCalls, o)
			if len(f.saveQueue) == 0 {
				return "", nil
			}
			p := f.saveQueue[0]
			f.saveQueue = f.saveQueue[1:]
			return p, nil
		},
		LaunchGame: func(exe string) (int, error) {
			f.launches = append(f.launches, exe)
			return 1234, nil
		},
		LaunchGameEnv: func(exe string, extraEnv []string) (int, error) {
			f.launches = append(f.launches, exe)
			f.launchEnv = append(f.launchEnv, append([]string{}, extraEnv...))
			return 1234, nil
		},
		LaunchPreload: func(exe, game string) (int, error) {
			f.preloads = append(f.preloads, exe+"|"+game)
			return 1235, nil
		},
	}
	// Keep only queued directories in OpenDir's response.
	queue := append([]string{}, opts.dirQueue...)
	appOpts.OpenDir = func(o mygo.OpenDialogOptions) ([]string, error) {
		if len(queue) == 0 {
			return nil, nil
		}
		p := queue[0]
		queue = queue[1:]
		return []string{p}, nil
	}
	f.app = NewAppWithOptions(nil, appOpts)
	f.tt = mgo.NewTester(f.app.view, windowWidth, windowHeight)
	return f
}

func (f *uiFixture) click(s string) {
	f.t.Helper()
	if err := f.tt.Click(s); err != nil {
		f.t.Fatalf("click %q: %v", s, err)
	}
}

func (f *uiFixture) read(path string) string {
	f.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func TestOverviewLayoutAndTheme(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	img := f.tt.Image()
	if got := img.Bounds().Size(); got.X != windowWidth || got.Y != windowHeight {
		t.Fatalf("image size = %v", got)
	}
	sidebar := img.RGBAAt(4, 400)
	if sidebar.R != 0x1c || sidebar.G != 0x1c || sidebar.B != 0x1c || sidebar.A != 0xff {
		t.Errorf("sidebar pixel = %+v", sidebar)
	}
	mainBg := img.RGBAAt(1170, 750)
	if mainBg.R != 0x17 || mainBg.G != 0x17 || mainBg.B != 0x17 || mainBg.A != 0xff {
		t.Errorf("main pixel = %+v", mainBg)
	}
	for _, text := range []string{
		"Darner-Dina", "第三方游戏外启动器", "概览", "画面", "帧生成", "控制",
		"模组", "运行时", "工具与日志", "关于", "Darner 仓库", "启动器仓库",
		"开始游戏", "环境检查", "请选择外层的 darner.exe，不要选择 native 文件夹内的同名文件（那是生成的游戏程序）。", "推荐预设", "12 GB",
		adaptedDarnerNotice, "首次使用提示", firstUseNotice, cacheNotice,
		"检查更新", "更新需VPN",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("overview missing text %q; texts=%v", text, f.tt.Texts())
		}
	}
	if r, ok := f.tt.Find("Darner-Dina 图标"); !ok || r.W <= 0 || r.H <= 0 {
		t.Errorf("brand icon not laid out: %v ok=%v", r, ok)
	}
	if strings.Contains(strings.Join(f.tt.Texts(), "|"), "darner v2026.12.24.04") {
		t.Errorf("sidebar status version should be removed: %v", f.tt.Texts())
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestOverviewInteractionsAndRepos(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("Series S")
	if !strings.Contains(f.read(filepath.Join(f.titleDir, "menu_style.ini")), "console = series-s") {
		t.Error("Series S did not write menu_style.ini console")
	}
	// Preset applies its subset and backs up the pre-existing files.
	origSettings := f.read(filepath.Join(f.titleDir, "settings.ini"))
	scrollToText(t, f.tt, "16 GB")
	f.click("16 GB")
	settingsAfter := f.read(filepath.Join(f.titleDir, "settings.ini"))
	if !strings.Contains(settingsAfter, "upscaler_mode = quality") ||
		!strings.Contains(settingsAfter, "frame_generation = 2x") {
		t.Errorf("preset 16 settings not written:\n%s", settingsAfter)
	}
	if bak := f.read(filepath.Join(f.titleDir, "settings.ini") + ".bak"); bak != origSettings {
		t.Errorf("settings backup mismatch after preset")
	}
	if !strings.Contains(f.read(filepath.Join(f.titleDir, "menu_style.ini")), "console = series-x") {
		t.Error("preset did not write console series-x")
	}
	if !f.tt.HasText("16 GB") {
		t.Error("preset box missing")
	}
	// Launch buttons. The preset card now sits well below the hero (the
	// overview also lists the extra start settings), so return to the top
	// before clicking the hero's buttons.
	scrollToTextNearTop(t, f.tt, "开始游戏")
	f.click("开始游戏")
	if len(f.launches) != 1 || f.launches[0] != f.exe {
		t.Errorf("launches = %v, want [%s]", f.launches, f.exe)
	}
	// Precompile entry hidden (upstream removed the preload subcommand).
	if f.tt.HasText("预编译着色器") {
		t.Errorf("precompile entry should be hidden: %v", f.tt.Texts())
	}
	// Repo buttons.
	f.click("Darner 仓库")
	f.click("启动器仓库")
	if len(f.urls) != 2 || f.urls[0] != darnerRepoURL || f.urls[1] != launcherRepoURL {
		t.Errorf("urls = %v", f.urls)
	}
	// Navigation to graphics and placeholders.
	f.click("画面")
	if !f.tt.HasText("超分辨率") || !f.tt.HasText("DLSS 5") {
		t.Errorf("graphics page not shown: %v", f.tt.Texts())
	}
	f.click("帧生成")
	if !f.tt.HasText("光线与模型") {
		t.Errorf("framegen page not shown: %v", f.tt.Texts())
	}
	f.click("控制")
	if !f.tt.HasText("控制方案") || !f.tt.HasText("键位绑定") {
		t.Errorf("controls page missing: %v", f.tt.Texts())
	}
	f.click("工具与日志")
	if !f.tt.HasText("Darner 工具") || !f.tt.HasText("快捷键速查") || !f.tt.HasText("存档迁移") {
		t.Errorf("tools page missing: %v", f.tt.Texts())
	}
	f.click("关于")
	if !f.tt.HasText("GPL-3.0-or-later") || !f.tt.HasText("非官方声明与上游致谢") || !f.tt.HasText("关于") {
		t.Errorf("about page missing: %v", f.tt.Texts())
	}
	f.click("概览")
	if !f.tt.HasText("开始游戏") {
		t.Errorf("overview not restored")
	}
}

func TestGraphicsPageWritesDlssAndLocks(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("画面")
	settingsPath := filepath.Join(f.titleDir, "settings.ini")
	dlssPath := filepath.Join(f.titleDir, "dlss5.ini")
	origSettings := f.read(settingsPath)
	// Toggle motion blur (currently off).
	f.click("动态模糊")
	if !strings.Contains(f.read(settingsPath), "motion_blur = on") {
		t.Errorf("motion_blur not written:\n%s", f.read(settingsPath))
	}
	if bak := f.read(settingsPath + ".bak"); bak != origSettings {
		t.Errorf("backup mismatch")
	}
	if !f.tt.HasText("已修改 1 项，自动保存") {
		t.Errorf("dirty counter not updated: %v", f.tt.Texts())
	}
	// Upscaler segmented control -> FSR then back to DLSS.
	f.click("FSR")
	if !strings.Contains(f.read(settingsPath), "upscaler = fsr") {
		t.Errorf("upscaler not written:\n%s", f.read(settingsPath))
	}
	f.click("DLSS")
	if !strings.Contains(f.read(settingsPath), "upscaler = dlss") {
		t.Errorf("upscaler DLSS not written")
	}
	// DLSS 5 switch writes dlss5.ini with eleven canonical rows.
	f.click("DLSS 5")
	f.tt.Frame()
	f.click("神经渲染（DLSS 5）")
	dlss := f.read(dlssPath)
	lines := strings.Split(strings.TrimRight(dlss, "\n"), "\n")
	if len(lines) != 11 || !strings.Contains(dlss, "enabled = On") || !strings.Contains(dlss, "intensity = 80%") {
		t.Errorf("dlss5.ini after toggle:\n%s", dlss)
	}
	// Slider: focus sharpening and step with keyboard.
	f.app.graphicsTab.Set(graphicsTabCommon)
	f.tt.Frame()
	if err := f.tt.Focus("锐化强度 滑杆"); err != nil {
		t.Fatalf("focus sharpening: %v", err)
	}
	f.tt.Key(0, mgo.KeyRight)
	if !strings.Contains(f.read(settingsPath), "upscaler_sharpening = 0.3") {
		t.Errorf("slider step not written:\n%s", f.read(settingsPath))
	}
	// Game running locks all editing.
	f.app.setRunningForTest(true)
	f.tt.Frame()
	if !f.tt.HasText("游戏运行中：已锁定全部编辑") {
		t.Errorf("running lock banner missing: %v", f.tt.Texts())
	}
	before := f.read(settingsPath)
	_ = f.tt.Click("动态模糊")
	if after := f.read(settingsPath); after != before {
		t.Errorf("edit while running changed file:\n%s", after)
	}
	f.app.setRunningForTest(false)
	f.tt.Frame()
	f.tt.Scroll(mgo.Point{X: 600, Y: 300}, 0, -1000)
	f.tt.Frame()
	f.click("动态模糊")
	if !strings.Contains(f.read(settingsPath), "motion_blur = off") {
		t.Errorf("unlock did not allow editing")
	}
}

func TestGraphicsEnvLockAndAbsentSettings(t *testing.T) {
	// settings.ini absent: page shows defaults and creates the file only on first change.
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true, skipSettings: true})
	settingsPath := filepath.Join(f.titleDir, "settings.ini")
	f.click("画面")
	if !f.tt.HasText("尚未进入过游戏：当前显示默认值，首次修改后才会创建 settings.ini。") {
		t.Errorf("absent-settings notice missing: %v", f.tt.Texts())
	}
	if _, err := os.Stat(settingsPath); err == nil {
		t.Fatal("settings.ini created before any change")
	}
	f.click("动态模糊")
	created := f.read(settingsPath)
	if !strings.Contains(created, "[picture]") || !strings.Contains(created, "motion_blur = on") ||
		strings.Contains(created, "resolution") || strings.Contains(created, "upscaler") {
		t.Errorf("first change created unexpected settings.ini:\n%s", created)
	}

	// Env-locked setting is marked and disabled.
	g := newUIFixture(t, fixtureOpts{
		withConfig: true, onboarded: true,
		envExtra: map[string]string{"DARNER_UPSCALER": "fsr"},
	})
	g.click("画面")
	if !g.tt.HasText("由环境变量固定 · DARNER_UPSCALER") {
		t.Errorf("env lock badge missing: %v", g.tt.Texts())
	}
	_ = g.tt.Click("DLSS")
	gSettings := filepath.Join(g.titleDir, "settings.ini")
	if got := g.read(gSettings); !strings.Contains(got, "upscaler = dlss") || strings.Contains(got, "upscaler = fsr") {
		t.Errorf("locked setting should not change the ini, got:\n%s", got)
	}
}

func TestOnboardingGuideActually(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "Game")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(gameDir, core.GameExeName), []byte("game"), 0o755)
	_ = os.WriteFile(filepath.Join(gameDir, "MicrosoftGame.config"),
		[]byte("<Game><TitleId>ABCD1234</TitleId></Game>"), 0o644)
	f := newUIFixture(t, fixtureOpts{
		withConfig: false,
		envExtra:   map[string]string{"DARNER_GAME_DIR": gameDir},
	})
	// Point the queued file at the fixture's darner.exe.
	f.files = []string{f.exe}
	f.tt.Frame()
	for _, text := range []string{"首次运行引导", "选择 darner.exe…", "选择游戏目录…", "选择 data 目录…", "选择 cache 目录…"} {
		if !f.tt.HasText(text) {
			t.Errorf("guide missing %q: %v", text, f.tt.Texts())
		}
	}
	f.click("选择 darner.exe…")
	if f.app.cfg.DarnerExe != f.exe {
		t.Errorf("DarnerExe = %q", f.app.cfg.DarnerExe)
	}
	if f.app.cfg.GameDir != gameDir {
		t.Errorf("auto-discovered GameDir = %q, want %q", f.app.cfg.GameDir, gameDir)
	}
	cfg, _, _, err := core.LoadConfig(f.env, f.local)
	if err != nil || cfg.DarnerExe != f.exe || cfg.GameDir != gameDir {
		t.Errorf("config not saved: %+v err=%v", cfg, err)
	}
	if !f.tt.HasText("进入主界面") {
		t.Errorf("enter-main button missing after locating: %v", f.tt.Texts())
	}
	f.click("进入主界面")
	if !f.tt.HasText("开始游戏") {
		t.Errorf("overview not shown after onboarding: %v", f.tt.Texts())
	}
	cfg, _, _, _ = core.LoadConfig(f.env, f.local)
	if !cfg.OnboardingDone {
		t.Error("OnboardingDone not saved")
	}
}

func TestManualDirSelectionInGuide(t *testing.T) {
	tmp := t.TempDir()
	gameDir := filepath.Join(tmp, "ManualGame")
	if err := os.MkdirAll(gameDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(gameDir, core.GameExeName), []byte("game"), 0o755)
	f := newUIFixture(t, fixtureOpts{
		withConfig: false,
		noGame:     true,
		dirQueue:   []string{gameDir, filepath.Join(tmp, "manual-data"), filepath.Join(tmp, "manual-cache")},
	})
	f.tt.Frame()
	f.click("选择游戏目录…")
	if f.app.cfg.GameDir != gameDir {
		t.Errorf("manual GameDir = %q, want %q", f.app.cfg.GameDir, gameDir)
	}
	f.click("选择 data 目录…")
	if f.app.cfg.DataDir != filepath.Join(tmp, "manual-data") {
		t.Errorf("manual DataDir = %q", f.app.cfg.DataDir)
	}
	f.click("选择 cache 目录…")
	if f.app.cfg.CacheDir != filepath.Join(tmp, "manual-cache") {
		t.Errorf("manual CacheDir = %q", f.app.cfg.CacheDir)
	}
}

func TestScreenshots(t *testing.T) {
	if os.Getenv("DARNER_WRITE_SCREENSHOTS") == "" {
		t.Skip("set DARNER_WRITE_SCREENSHOTS=1 to write build/screenshot-*.png")
	}
	// Overview: all good except the optional DLSS 5 runtime, matching the
	// design's "基本就绪 / 1 项待处理" state; 12 GB preset matches the fixture.
	overview := newUIFixture(t, fixtureOpts{
		withConfig: true, onboarded: true, skipDLSS5DLL: true,
	})
	// Show the sidebar update entry in the overview screenshot, as it looks
	// after the launch-time check found a newer version.
	overview.app.opts.CheckUpdate = func(context.Context) (core.UpdateInfo, bool) {
		return core.UpdateInfo{Version: "0.2.1"}, true
	}
	overview.app.StartSilentUpdateCheck()
	overview.tt.SetScale(2)
	overview.tt.Frame()
	if !overview.tt.HasText("检查到更新 v0.2.1") {
		t.Fatalf("overview screenshot missing update entry: %v", overview.tt.Texts())
	}
	img := overview.tt.Image()
	if got := img.Bounds().Size(); got.X != windowWidth*2 || got.Y != windowHeight*2 {
		t.Fatalf("overview 2x size = %v", got)
	}
	if err := os.MkdirAll(filepath.Join("..", "..", "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-overview.png"), img)

	// The graphics screenshot shows the upscale card with 原始反射 (Beer RR)
	// switched on, next to 光线重建 (DLSS).
	graphicsSettings := strings.Replace(testSettings, "[picture]", "[picture]\nrr_raw = on", 1)
	graphics := newUIFixture(t, fixtureOpts{
		withConfig: true, onboarded: true, settings: graphicsSettings,
	})
	graphics.click("画面")
	graphics.tt.SetScale(2)
	graphics.tt.Frame()
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-graphics-top.png"), graphics.tt.Image())
	graphics.tt.SetScale(1)
	graphics.tt.Frame()
	scrollUntilInView(t, graphics.tt, "原始反射 (Beer RR)")
	graphics.tt.SetScale(2)
	graphics.tt.Frame()
	ray, okRay := graphics.tt.Find("光线重建 (DLSS)")
	raw, okRaw := graphics.tt.Find("原始反射 (Beer RR)")
	if !okRay || !okRaw {
		t.Fatalf("graphics screenshot missing ray_reconstruction/rr_raw: %v %v", okRay, okRaw)
	}
	if raw.Y <= ray.Y || raw.Y+raw.H > windowHeight-10 {
		t.Fatalf("原始反射 (Beer RR) not visible in graphics screenshot: ray=%v raw=%v", ray, raw)
	}
	img2 := graphics.tt.Image()
	if got := img2.Bounds().Size(); got.X != windowWidth*2 || got.Y != windowHeight*2 {
		t.Fatalf("graphics 2x size = %v", got)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-graphics.png"), img2)

	frameGenShot := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	frameGenShot.click("帧生成")
	frameGenShot.tt.SetScale(2)
	frameGenShot.tt.Frame()
	if !frameGenShot.tt.HasText("帧生成") || !frameGenShot.tt.HasText("光线与模型") {
		t.Fatalf("framegen screenshot missing cards: %v", frameGenShot.tt.Texts())
	}
	imgFG := frameGenShot.tt.Image()
	if got := imgFG.Bounds().Size(); got.X != windowWidth*2 || got.Y != windowHeight*2 {
		t.Fatalf("framegen 2x size = %v", got)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-framegen.png"), imgFG)

	mods := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	seedMods(t, mods)
	seedCategoryMods(t, mods)
	mods.click("模组")
	mods.tt.SetScale(2)
	mods.tt.Frame()
	for _, text := range []string{
		"模组由第三方提供",
		"全部", "脚本", "插件", "流式", "DLL",
		"mission.luau", "input.asi", "world.rpf",
	} {
		if !mods.tt.HasText(text) {
			t.Fatalf("mods screenshot missing %q: %v", text, mods.tt.Texts())
		}
	}
	// The screenshot is a top-of-page self-check: the category bar and the
	// first category entries must actually sit inside the window.
	for _, text := range []string{"全部", "脚本", "插件", "流式", "DLL", "mission.luau", "input.asi"} {
		r, ok := mods.tt.Find(text)
		if !ok || r.W <= 0 || r.H <= 0 || r.Y < 0 || r.Y+r.H > windowHeight {
			t.Fatalf("mods screenshot element %q not visible: %+v ok=%v", text, r, ok)
		}
	}
	// The one-line multi-directory note sits under the page header, above
	// the category bar.
	if !mods.tt.HasText("当前检测到有多个模组目录生效") {
		t.Fatalf("mods screenshot missing multi-dir note: %v", mods.tt.Texts())
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-mods.png"), mods.tt.Image())
	// The management card is category-independent and sits below the
	// installed-mods list; scroll to the bottom to show it.
	mods.tt.SetScale(1)
	mods.tt.Frame()
	scrollUntilInView(t, mods.tt, "打开 mods 目录")
	mods.tt.Scroll(mgo.Point{X: 600, Y: 500}, 0, 180)
	mods.tt.Frame()
	mgmt, okMgmt := mods.tt.Find("模组管理")
	last, okLast := mods.tt.Find("winmm.dll")
	if !okMgmt || !okLast || mgmt.Y <= last.Y {
		t.Fatalf("management card not below installed mods: mgmt=%+v ok=%v last=%+v ok=%v", mgmt, okMgmt, last, okLast)
	}
	mods.tt.SetScale(2)
	mods.tt.Frame()
	img3 := mods.tt.Image()
	if got := img3.Bounds().Size(); got.X != windowWidth*2 || got.Y != windowHeight*2 {
		t.Fatalf("mods 2x size = %v", got)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-mods-bottom.png"), img3)

	profiles := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	profilesDir := uiProfilesDir(profiles)
	if err := os.MkdirAll(profilesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	seed := &profile.Profile{
		Meta: profile.Metadata{
			Name: "夜航 · 2K 平衡", Author: "example", GPU: "RTX 5070 Ti", VRAMGB: 16,
			DarnerVersion: "v2026.12.24.04", CreatedAt: "2026-12-25T12:00:00+08:00",
			Note: "2K 质量档 + 光线重建，日常用",
		},
		Sections: map[string]map[string]string{
			"settings": {"resolution": "2560x1440", "upscaler": "dlss", "upscaler_mode": "quality"},
			"menu":     {"console": "series-x", "ray_reconstruction": "1"},
		},
		DLSS5: map[string]string{"enabled": "On", "intensity": "80%"},
	}
	seedData, err := seed.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profilesDir, "local-20261225-120000-a1b2.ini"), seedData, 0o644); err != nil {
		t.Fatal(err)
	}
	profiles.click("打开方案库")
	profiles.tt.SetScale(2)
	profiles.tt.Frame()
	img4 := profiles.tt.Image()
	if got := img4.Bounds().Size(); got.X != windowWidth*2 || got.Y != windowHeight*2 {
		t.Fatalf("profiles 2x size = %v", got)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-profiles.png"), img4)

	runtimePage := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	runtimeItems := runtimeFixtureItems(runtimePage)
	runtimePage.app.opts.ListRuntimes = func(core.Paths) []core.RuntimeItem { return runtimeItems }
	runtimePage.click("运行时")
	runtimePage.tt.SetScale(2)
	runtimePage.tt.Frame()
	img5 := runtimePage.tt.Image()
	if got := img5.Bounds().Size(); got.X != windowWidth*2 || got.Y != windowHeight*2 {
		t.Fatalf("runtime 2x size = %v", got)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-runtime.png"), img5)

	toolsShot := newUIFixture(t, fixtureOpts{
		withConfig: true, onboarded: true, dirQueue: []string{`D:\Darner`},
	})
	writeSaveTestFile(t, filepath.Join(toolsShot.titleDir, "saves", "slot1", "save.dat"), "slot-one")
	writeSaveTestFile(t, filepath.Join(toolsShot.titleDir, "saves", "slot2", "save.dat"), "slot-two")
	writeSaveTestFile(t, filepath.Join(toolsShot.titleDir, "storage", "account.dat"), "account")
	writeSaveTestFile(t, filepath.Join(toolsShot.titleDir, "profiles.txt"),
		"main\t0\tPlayer 1\np2\t1\tPlayer 2\n")
	writeSaveTestFile(t, filepath.Join(toolsShot.titleDir, "profiles", "p2", "saves", "p2.dat"), "p2-save")
	// Show the card while Darner still lives in the game folder and on C:,
	// with a scanned plan expanded for the screenshot.
	toolsShot.app.paths.GameDir = `D:\Games\GTA VI`
	toolsShot.app.paths.DarnerDir = `D:\Games\GTA VI\Darner`
	toolsShot.app.paths.Home = `C:\Users\user\AppData\Local\darner`
	toolsShot.app.paths.DataDir = `C:\Users\user\AppData\Local\darner\data`
	toolsShot.app.paths.CacheDir = `C:\Users\user\AppData\Local\darner\cache-next`
	toolsShot.app.opts.ScanMove = func(paths core.Paths, targetDir string) (core.MovePlan, error) {
		return core.MovePlan{
			TargetDir:  targetDir,
			TotalBytes: 18*1024*1024 + 850*1024*1024 + 3*1024*1024*1024,
			Items: []core.MoveItem{
				{
					Src: `D:\Games\GTA VI\Darner\darner.exe`, Dst: targetDir + `\darner.exe`,
					Kind: "darner", Bytes: 18 * 1024 * 1024, Files: 1,
				},
				{
					Src: `C:\Users\user\AppData\Local\darner\data`, Dst: targetDir + `\data`,
					Kind: "data", Bytes: 850 * 1024 * 1024, Files: 128,
				},
				{
					Src: `C:\Users\user\AppData\Local\darner\cache-next`, Dst: targetDir + `\cache-next`,
					Kind: "cache", Bytes: 3 * 1024 * 1024 * 1024, Files: 2140,
				},
			},
			Warnings: []string{"目标目录已有同名文件，移动前会写入回退日志。"},
		}, nil
	}
	toolsShot.click("工具与日志")
	scrollUntilInView(t, toolsShot.tt, "独立目录整理")
	scrollUntilInView(t, toolsShot.tt, "选择目标目录…")
	toolsShot.click("选择目标目录…")
	toolsShot.tt.Frame()
	scrollUntilInView(t, toolsShot.tt, "确认移动…")
	toolsShot.tt.SetScale(2)
	toolsShot.tt.Frame()
	img6 := toolsShot.tt.Image()
	if got := img6.Bounds().Size(); got.X != windowWidth*2 || got.Y != windowHeight*2 {
		t.Fatalf("tools 2x size = %v", got)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-tools.png"), img6)

	controlsShot := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	controlsShot.click("控制")
	controlsShot.tt.SetScale(2)
	controlsShot.tt.Frame()
	img7 := controlsShot.tt.Image()
	if got := img7.Bounds().Size(); got.X != windowWidth*2 || got.Y != windowHeight*2 {
		t.Fatalf("controls 2x size = %v", got)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-controls.png"), img7)

	// Album: placeholder image files in the fixture screenshots folder
	// (landscape photo shots + portrait phone photos) so the grid,
	// segmented control and pink sidebar entry show.
	albumShot := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	shotsDir := filepath.Join(albumShot.app.paths.Home, "screenshots")
	if err := os.MkdirAll(filepath.Join(shotsDir, "phone"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeAlbumImg := func(path string, w, h int, c color.RGBA, jpegFmt bool, ageDays int) {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				// Simple two-tone split so cropping would be visible.
				if x < w/2 {
					img.SetRGBA(x, y, c)
				} else {
					img.SetRGBA(x, y, color.RGBA{0xf0, 0xe6, 0xd8, 0xff})
				}
			}
		}
		var buf bytes.Buffer
		var err error
		if jpegFmt {
			err = jpeg.Encode(&buf, img, nil)
		} else {
			err = png.Encode(&buf, img)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		// Spread modification times so today/this-week/earlier groups show.
		when := time.Now().AddDate(0, 0, -ageDays)
		if err := os.Chtimes(path, when, when); err != nil {
			t.Fatal(err)
		}
	}
	writeAlbumImg(filepath.Join(shotsDir, "Darner_2026-12-29_18-00-00.png"), 640, 360, color.RGBA{0x8a, 0x6d, 0x3b, 0xff}, false, 0)
	writeAlbumImg(filepath.Join(shotsDir, "phone", "Phone_2026-12-29_17-00-00_1.jpg"), 360, 640, color.RGBA{0x3b, 0x5a, 0x8a, 0xff}, true, 0)
	writeAlbumImg(filepath.Join(shotsDir, "Darner_2026-12-29_16-00-00.png"), 640, 360, color.RGBA{0x4a, 0x7a, 0x5a, 0xff}, false, 2)
	writeAlbumImg(filepath.Join(shotsDir, "phone", "Phone_2026-12-29_15-00-00_1.jpg"), 360, 640, color.RGBA{0x7a, 0x4a, 0x6a, 0xff}, true, 3)
	writeAlbumImg(filepath.Join(shotsDir, "Darner_2026-12-29_14-00-00.png"), 640, 360, color.RGBA{0x5a, 0x5a, 0x7a, 0xff}, false, 20)
	writeAlbumImg(filepath.Join(shotsDir, "Darner_2026-12-29_13-00-00.png"), 640, 360, color.RGBA{0x8a, 0x8a, 0x4a, 0xff}, false, 30)
	albumShot.click("相册")
	albumShot.tt.SetScale(2)
	albumShot.tt.Frame()
	if !albumShot.tt.HasText("All your memories") {
		t.Fatalf("album screenshot missing header: %v", albumShot.tt.Texts())
	}
	if len(albumShot.app.albumItems) != 6 {
		t.Fatalf("album items = %d, want 6", len(albumShot.app.albumItems))
	}
	imgAlbum := albumShot.tt.Image()
	if got := imgAlbum.Bounds().Size(); got.X != windowWidth*2 || got.Y != windowHeight*2 {
		t.Fatalf("album 2x size = %v", got)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-album.png"), imgAlbum)

	// Flat sort: no group titles, everything newest first; the choice
	// persists into the launcher config as the sentinel key.
	albumShot.app.albumSort.Set(albumSortAll)
	albumShot.app.persistAlbumSort()
	albumShot.tt.Frame()
	if albumShot.tt.HasText("今天") || albumShot.tt.HasText("更早") {
		t.Fatalf("flat album still shows group titles: %v", albumShot.tt.Texts())
	}
	if !albumShot.app.collapsedCards[albumSortAllKey] {
		t.Fatalf("album sort choice not persisted: %v", albumShot.app.cfg.CollapsedCards)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-album-all.png"), albumShot.tt.Image())

	// Immersive viewer: whole content area, original image, edge arrows,
	// quiet bottom bar; header and grid are gone while it is open.
	albumShot.app.albumSel = 1
	albumShot.app.albumRev.Set(albumShot.app.albumRev.Peek() + 1)
	albumShot.tt.Frame()
	if albumShot.tt.HasText("All your memories") {
		t.Fatalf("viewer still shows album header: %v", albumShot.tt.Texts())
	}
	if !albumShot.tt.HasText("复制图片") || !albumShot.tt.HasText("删除到回收站") {
		t.Fatalf("viewer missing actions: %v", albumShot.tt.Texts())
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-album-viewer.png"), albumShot.tt.Image())

	// Arrow hover glow: dim at rest, lights up smoothly (native
	// Transition); advance past the animation and capture the lit state.
	if err := albumShot.tt.Hover("下一张"); err != nil {
		t.Fatal(err)
	}
	albumShot.tt.Advance(600 * time.Millisecond)
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-album-viewer-hover.png"), albumShot.tt.Image())

	// Maximized window: picture stays centered, bottom bar pinned to
	// the content area's bottom edge, arrows vertically centered.
	albumShot.tt.Resize(1920, 1200)
	albumShot.tt.Frame()
	if r, ok := albumShot.tt.Find("复制图片"); !ok || r.Y+r.H < 1200-60 {
		t.Fatalf("viewer bottom bar not pinned at large size: %+v ok=%v", r, ok)
	}
	if r, ok := albumShot.tt.Find("下一张"); !ok || r.Y+r.H/2 < 500 || r.Y+r.H/2 > 700 {
		t.Fatalf("viewer arrow not vertically centered at large size: %+v ok=%v", r, ok)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-album-viewer-large.png"), albumShot.tt.Image())

	// Extreme aspect ratios: bottom bar and arrows stay fully inside
	// the window, anchored to the bottom, never clipped by the frame.
	for _, size := range []struct {
		w, h float32
		name string
	}{{1920, 600, "wide"}, {900, 1400, "narrow"}} {
		albumShot.tt.Resize(size.w, size.h)
		albumShot.tt.Frame()
		for _, label := range []string{"复制图片", "删除到回收站", "下一张", "上一张"} {
			r, ok := albumShot.tt.Find(label)
			if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > size.w || r.Y+r.H > size.h {
				t.Fatalf("viewer %s %q clipped at %vx%v: %+v ok=%v", size.name, label, size.w, size.h, r, ok)
			}
		}
		if r, ok := albumShot.tt.Find("复制图片"); !ok || r.Y+r.H < size.h-60 {
			t.Fatalf("viewer bottom bar not pinned (%s): %+v ok=%v", size.name, r, ok)
		}
		savePNG(t, filepath.Join("..", "..", "build", "screenshot-album-viewer-"+size.name+".png"), albumShot.tt.Image())
	}

	aboutShot := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	aboutShot.click("关于")
	aboutShot.tt.SetScale(2)
	aboutShot.tt.Frame()
	img8 := aboutShot.tt.Image()
	if got := img8.Bounds().Size(); got.X != windowWidth*2 || got.Y != windowHeight*2 {
		t.Fatalf("about 2x size = %v", got)
	}
	savePNG(t, filepath.Join("..", "..", "build", "screenshot-about.png"), img8)
}

func savePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
