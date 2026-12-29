package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/profile"
)

func uiProfilesDir(f *uiFixture) string {
	return filepath.Join(f.local, "darner-dina", "profiles")
}

func listIni(t *testing.T, dir string) []string {
	t.Helper()
	items, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var out []string
	for _, de := range items {
		if !de.IsDir() && strings.HasSuffix(strings.ToLower(de.Name()), ".ini") {
			out = append(out, filepath.Join(dir, de.Name()))
		}
	}
	return out
}

func readParsedProfile(t *testing.T, path string) *profile.Profile {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := profile.Parse(b)
	if err != nil {
		t.Fatalf("parse %s: %v\n%s", path, err, b)
	}
	return p
}

const f1ExportFixture = `; Darner settings export (fixture)
[darner-settings]
format = darner-settings
version = 1

[settings]
resolution = 1920x1080
upscaler = fsr
upscaler_mode = quality  ; inline label from F1 export
pipeline_cache_dir = C:\cache\pipes
unknown_key = 1

[menu]
console = series-s

[controls]
profile = darner
`

func TestProfilesPageEntryAndBuiltins(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	if !f.tt.HasText("配置分享") || !f.tt.HasText("打开方案库") {
		t.Errorf("overview profile entry missing: %v", f.tt.Texts())
	}
	f.click("打开方案库")
	for _, text := range []string{
		"返回概览", "F1 兼容与导出范围", "保存当前为方案…", "导入方案…",
		"方案库", "预设 · Series S + 光线重建", "预设 · Series S 2K 平衡",
		"预设 · Series X 2K 质量", "显存：8 GB",
		"备注：Series S，2560×1440，DLSS 平衡档，光线重建；8 GB 显存占用约 6.1 GB",
		"DLSS 5 的 9 项设置不会随 F1 导入",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("profiles page missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	for _, forbidden := range []string{"群友", "作者：", "来源：", "创建时间：", "显卡/显存："} {
		if f.tt.HasText(forbidden) {
			t.Errorf("profiles page should not show %q: %v", forbidden, f.tt.Texts())
		}
	}
	if _, ok := f.tt.Find("删除方案 预设 · Series S + 光线重建"); ok {
		t.Error("builtin profile should not have a delete button")
	}
	f.click("返回概览")
	if !f.tt.HasText("打开方案库") {
		t.Error("back to overview failed")
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestProfileSaveOverwriteAndExport(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("打开方案库")

	// Naming validation.
	f.click("保存当前为方案…")
	f.click("保存方案")
	if !f.tt.HasText("方案名称不能为空") {
		t.Errorf("empty name error missing: %v", f.tt.Texts())
	}
	f.click("取消")
	f.click("保存当前为方案…")
	if err := f.tt.Focus("方案名称"); err != nil {
		t.Fatal(err)
	}
	f.tt.Type("bad;name")
	f.click("保存方案")
	if !f.tt.HasText("方案名称不能包含") {
		t.Errorf("invalid name error missing: %v", f.tt.Texts())
	}
	f.click("取消")

	// Save current as a profile; file uses a stable ID, name is metadata.
	f.click("保存当前为方案…")
	if err := f.tt.Focus("方案名称"); err != nil {
		t.Fatal(err)
	}
	f.tt.Type("夜航配置")
	f.click("保存方案")
	dir := uiProfilesDir(f)
	files := listIni(t, dir)
	if len(files) != 1 {
		t.Fatalf("profile files = %v, want 1", files)
	}
	base := filepath.Base(files[0])
	if !strings.HasPrefix(base, "local-") || strings.Contains(base, "夜航") {
		t.Errorf("profile file should use a stable ID, got %s", base)
	}
	p := readParsedProfile(t, files[0])
	if p.Meta.Name != "夜航配置" || p.Meta.Author != "本机" || p.Meta.CreatedAt == "" || p.Meta.DarnerVersion != "v2026.12.24.04" {
		t.Errorf("metadata = %+v", p.Meta)
	}
	if p.Sections["settings"]["resolution"] != "2560x1440" || p.Sections["settings"]["upscaler"] != "dlss" {
		t.Errorf("settings section = %v", p.Sections["settings"])
	}
	if p.Sections["menu"]["console"] != "series-x" {
		t.Errorf("menu section = %v", p.Sections["menu"])
	}
	if p.Sections["controls"]["sensitivity"] != "1" {
		t.Errorf("controls section = %v", p.Sections["controls"])
	}
	if p.DLSS5 == nil || p.DLSS5["enabled"] != "On" {
		t.Errorf("dlss5 section = %v", p.DLSS5)
	}
	if _, ok := p.Sections["settings"]["pipeline_cache_dir"]; ok {
		t.Error("machine-specific pipeline_cache_dir was saved in profile")
	}
	if !f.tt.HasText("夜航配置") {
		t.Errorf("saved profile not listed: %v", f.tt.Texts())
	}
	for _, forbidden := range []string{"来源：", "作者：", "创建时间："} {
		if f.tt.HasText(forbidden) {
			t.Errorf("saved profile row should not show %q: %v", forbidden, f.tt.Texts())
		}
	}

	// Change the config, then save the same name -> overwrite prompt.
	settingsPath := filepath.Join(f.titleDir, "settings.ini")
	b, _ := os.ReadFile(settingsPath)
	changed := strings.Replace(string(b), "motion_blur = off", "motion_blur = on", 1)
	if err := os.WriteFile(settingsPath, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.reloadWorkspaceAndRedraw()
	f.tt.Frame()
	f.click("保存当前为方案…")
	if err := f.tt.Focus("方案名称"); err != nil {
		t.Fatal(err)
	}
	f.tt.Type("夜航配置")
	f.click("保存方案")
	if !f.tt.HasText("覆盖同名方案？") {
		t.Errorf("overwrite prompt missing: %v", f.tt.Texts())
	}
	f.click("覆盖")
	if files := listIni(t, dir); len(files) != 1 {
		t.Errorf("overwrite should keep one file, got %v", files)
	}
	if p := readParsedProfile(t, files[0]); p.Sections["settings"]["motion_blur"] != "on" {
		t.Errorf("overwritten profile does not contain motion_blur=on: %v", p.Sections["settings"])
	}

	// Export uses the native save dialog with the required default name and
	// states the F1 DLSS 5 loss scope.
	exportPath := filepath.Join(f.tmp, "darner-settings-export.ini")
	f.saveQueue = []string{exportPath}
	f.click("导出 夜航配置")
	if len(f.saveCalls) == 0 || f.saveCalls[len(f.saveCalls)-1].DefaultPath != "darner-settings-export.ini" {
		t.Errorf("save dialog default path = %+v", f.saveCalls)
	}
	exp := readParsedProfile(t, exportPath)
	if exp.Meta.Name != "夜航配置" || exp.DLSS5 == nil || exp.Sections["settings"]["motion_blur"] != "on" {
		t.Errorf("exported profile = %+v", exp)
	}
	raw, _ := os.ReadFile(exportPath)
	if !strings.Contains(string(raw), "[darner-dina-dlss5]") || !strings.Contains(string(raw), "[darner-dina]") {
		t.Errorf("export missing layered sections:\n%s", raw)
	}
	if !f.tt.HasText("DLSS 5 的 9 项不会随 F1 导入生效") || !f.tt.HasText("已导出方案「夜航配置」") {
		t.Errorf("export message missing loss notice: %v", f.tt.Texts())
	}
}

func TestProfileImportPreviewSaveAndApply(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	importPath := filepath.Join(f.tmp, "f1-export.ini")
	if err := os.WriteFile(importPath, []byte(f1ExportFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	dlssPath := filepath.Join(f.titleDir, "dlss5.ini")
	dlssOrig, _ := os.ReadFile(dlssPath)

	f.click("打开方案库")
	f.files = []string{importPath}
	f.click("导入方案…")
	for _, text := range []string{
		"导入方案「f1-export」", "该文件不含 [darner-dina-dlss5] 段",
		"分辨率", "2560 × 1440", "1920 × 1080",
		"超分档位", "主机", "Series S",
		"pipeline_cache_dir", "unknown_key",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("import preview missing %q; texts=%v", text, f.tt.Texts())
		}
	}
	// Save only: written to the library with imported- stable ID, config untouched.
	f.click("仅保存到方案库")
	dir := uiProfilesDir(f)
	files := listIni(t, dir)
	if len(files) != 1 || !strings.HasPrefix(filepath.Base(files[0]), "imported-") {
		t.Fatalf("imported profile files = %v", files)
	}
	settingsPath := filepath.Join(f.titleDir, "settings.ini")
	raw, _ := os.ReadFile(settingsPath)
	if !strings.Contains(string(raw), "upscaler = dlss") {
		t.Errorf("save-only import changed settings:\n%s", raw)
	}
	if !f.tt.HasText("f1-export") || !f.tt.HasText("未应用") {
		t.Errorf("import list/message missing: %v", f.tt.Texts())
	}
	if f.tt.HasText("来源：") || f.tt.HasText("作者：") {
		t.Errorf("imported profile row shows redundant metadata: %v", f.tt.Texts())
	}

	// Import again and apply immediately.
	applyPath := filepath.Join(f.tmp, "f1-apply.ini")
	if err := os.WriteFile(applyPath, []byte(f1ExportFixture), 0o644); err != nil {
		t.Fatal(err)
	}
	f.files = []string{applyPath}
	f.click("导入方案…")
	f.click("保存并应用")
	raw, _ = os.ReadFile(settingsPath)
	text := string(raw)
	for _, want := range []string{
		"resolution = 1920x1080",
		"upscaler = fsr",
		"upscaler_mode = quality",
		"unknown_key = keep_me",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("applied settings missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "pipeline_cache_dir") {
		t.Errorf("machine-specific key was applied:\n%s", text)
	}
	menu, _ := os.ReadFile(filepath.Join(f.titleDir, "menu_style.ini"))
	if !strings.Contains(string(menu), "console = series-s") {
		t.Errorf("menu not applied:\n%s", menu)
	}
	dlssNow, _ := os.ReadFile(dlssPath)
	if string(dlssNow) != string(dlssOrig) {
		t.Errorf("dlss5.ini changed by profile without DLSS5 section:\n%s", dlssNow)
	}
	backups := listIni(t, filepath.Join(dir, ".pre-apply"))
	if len(backups) != 1 {
		t.Errorf("pre-apply backups = %v, want 1", backups)
	}
	if !f.tt.HasText("已保存到方案库并应用") || !f.tt.HasText("dlss5.ini 未改动") {
		t.Errorf("apply message missing: %v", f.tt.Texts())
	}
}

func TestProfileApplyDiffBackupDeleteAndEnvLock(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.click("打开方案库")
	f.click("保存当前为方案…")
	if err := f.tt.Focus("方案名称"); err != nil {
		t.Fatal(err)
	}
	f.tt.Type("基准")
	f.click("保存方案")
	f.click("返回概览")
	f.click("画面")
	f.click("动态模糊")
	settingsPath := filepath.Join(f.titleDir, "settings.ini")
	if b, _ := os.ReadFile(settingsPath); !strings.Contains(string(b), "motion_blur = on") {
		t.Fatalf("motion blur not toggled:\n%s", b)
	}
	f.click("概览")
	f.click("打开方案库")
	f.click("应用 基准")
	if !f.tt.HasText("应用方案「基准」") || !f.tt.HasText("动态模糊：开 → 关") {
		t.Errorf("apply diff preview missing: %v", f.tt.Texts())
	}
	f.click("确认应用")
	if b, _ := os.ReadFile(settingsPath); !strings.Contains(string(b), "motion_blur = off") {
		t.Errorf("profile apply did not restore motion_blur:\n%s", b)
	}
	dir := uiProfilesDir(f)
	if backups := listIni(t, filepath.Join(dir, ".pre-apply")); len(backups) != 1 {
		t.Errorf("backup count = %v, want 1", backups)
	}
	if !f.tt.HasText("已应用方案「基准」") || !f.tt.HasText("已写入 1 项") {
		t.Errorf("apply message missing: %v", f.tt.Texts())
	}

	// Delete requires confirmation and removes only the library file.
	f.click("删除方案 基准")
	if !f.tt.HasText("删除方案？") {
		t.Errorf("delete confirmation missing: %v", f.tt.Texts())
	}
	f.click("删除方案")
	if files := listIni(t, dir); len(files) != 0 {
		t.Errorf("profile not deleted: %v", files)
	}
	if !f.tt.HasText("已删除方案「基准」") {
		t.Errorf("delete message missing: %v", f.tt.Texts())
	}

	// Env-locked setting is skipped during import/apply.
	g := newUIFixture(t, fixtureOpts{
		withConfig: true, onboarded: true,
		envExtra: map[string]string{"DARNER_UPSCALER": "fsr"},
	})
	importPath := filepath.Join(g.tmp, "locked.ini")
	locked := strings.Replace(f1ExportFixture, "upscaler = fsr", "upscaler = off", 1)
	if err := os.WriteFile(importPath, []byte(locked), 0o644); err != nil {
		t.Fatal(err)
	}
	g.click("打开方案库")
	g.files = []string{importPath}
	g.click("导入方案…")
	if !g.tt.HasText("由 DARNER_UPSCALER 固定") {
		t.Errorf("env-lock skip note missing: %v", g.tt.Texts())
	}
	g.click("保存并应用")
	gs := filepath.Join(g.titleDir, "settings.ini")
	if b, _ := os.ReadFile(gs); strings.Contains(string(b), "upscaler = off") {
		t.Errorf("locked upscaler should not be written:\n%s", b)
	}
	if !g.tt.HasText("跳过 2 项") {
		t.Errorf("apply skip count missing: %v", g.tt.Texts())
	}
}

func TestShortcutsAndLaunchStatus(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	// Version notes for the fixture version appear in the status area.
	if !f.tt.HasText("原始反射") || !f.tt.HasText("光线重建") {
		t.Errorf("version notes missing: %v", f.tt.Texts())
	}
	if !f.tt.HasText("尚无启动日志") {
		t.Errorf("empty launch status line missing: %v", f.tt.Texts())
	}
	// Write a Darner play log showing Native, then a newer fallback log.
	logsDir := core.LogDir(f.app.paths)
	if err := os.MkdirAll(logsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	nativeLog := "darner         build v2026.12.24.04\n" +
		"launch         --execute; no DARNER_* variable set\n" +
		"native         C:\\Games\\Game\\native\\darner.exe\n"
	if err := os.WriteFile(filepath.Join(logsDir, "darner-play-20261225-120000-1.log"), []byte(nativeLog), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.bump()
	f.tt.Frame()
	if f.tt.HasText("上次启动：Native") {
		t.Errorf("sidebar last-launch line should be removed: %v", f.tt.Texts())
	}
	fallbackLog := "darner         build v2026.12.24.04\n" +
		"launch         --execute; no DARNER_* variable set\n" +
		"native         not used: no card: RTX 3050 lacks Resizable BAR (is it on in the BIOS?); the game starts the classic way\n"
	if err := os.WriteFile(filepath.Join(logsDir, "darner-play-20261225-130000-1.log"), []byte(fallbackLog), 0o644); err != nil {
		t.Fatal(err)
	}
	f.app.bump()
	f.tt.Frame()
	if !f.tt.HasText("回退 Classic") || !f.tt.HasText("Resizable BAR") {
		t.Errorf("fallback launch status missing: %v", f.tt.Texts())
	}

	// Shortcut quick reference on the tools page.
	f.click("工具与日志")
	for _, text := range []string{
		"快捷键速查", "F1", "F3", "F10", "PgUp", "PgDn", "Ins",
		"BUFFERS FOLLOWED", "简化小游戏", "汉化",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("shortcuts page missing %q; texts=%v", text, f.tt.Texts())
		}
	}
}
