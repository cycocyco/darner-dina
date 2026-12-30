package ui

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cycocyco/darner-dina/internal/saves"
	"github.com/egoist/mygo"
	mgo "github.com/egoist/mygo/ui"
)

func writeSaveTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func scrollUntilInView(t *testing.T, tt *mgo.Tester, label string) {
	t.Helper()
	for i := 0; i < 30; i++ {
		r, ok := tt.Find(label)
		if ok && r.Y >= titleBarH+20 && r.Y+r.H <= windowHeight-10 {
			return
		}
		if ok && r.Y < titleBarH+20 {
			tt.Scroll(mgo.Point{X: 600, Y: 500}, 0, -180)
		} else {
			tt.Scroll(mgo.Point{X: 600, Y: 500}, 0, 180)
		}
		tt.Frame()
	}
	t.Fatalf("could not scroll %q into view (texts=%v)", label, tt.Texts())
}

func zipEntryNames(t *testing.T, path string) map[string]bool {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open zip %s: %v", path, err)
	}
	defer zr.Close()
	out := map[string]bool{}
	for _, f := range zr.File {
		out[f.Name] = true
	}
	return out
}

func TestParseSaveProfiles(t *testing.T) {
	got := parseSaveProfiles("")
	if len(got) != 1 || got[0].ID != "main" || !got[0].IsMain || got[0].Name != "主档案" {
		t.Fatalf("default profiles = %+v", got)
	}
	text := strings.Join([]string{
		"p2\t1\tPlayer 2",
		"bad id\t0\tIgnored",
		"p3\t2\t  Player\u00073  ",
		"main\t0\tMain Player",
		"p2\t3\tDuplicate",
		"p4\t4\t   ",
	}, "\n")
	got = parseSaveProfiles(text)
	if len(got) != 3 {
		t.Fatalf("profiles = %+v", got)
	}
	if got[0].ID != "main" || got[0].Name != "Main Player" || !got[0].IsMain {
		t.Errorf("main not first: %+v", got[0])
	}
	if got[1].ID != "p2" || got[1].Name != "Player 2" || got[1].IsMain {
		t.Errorf("p2 = %+v", got[1])
	}
	if got[2].ID != "p3" || got[2].Name != "Player3" {
		t.Errorf("p3 = %+v", got[2])
	}
}

func TestSaveManagementInfoAndExportUI(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	savesDir := filepath.Join(f.titleDir, "saves")
	storageDir := filepath.Join(f.titleDir, "storage")
	writeSaveTestFile(t, filepath.Join(savesDir, "slot1", "save.dat"), "main-save")
	writeSaveTestFile(t, filepath.Join(storageDir, "account.dat"), "account")
	mod := time.Date(2024, 1, 2, 3, 4, 5, 0, time.Local)
	if err := os.Chtimes(filepath.Join(savesDir, "slot1", "save.dat"), mod, mod); err != nil {
		t.Fatal(err)
	}
	writeSaveTestFile(t, filepath.Join(f.titleDir, "profiles.txt"),
		"main\t0\tPlayer 1\np2\t1\tPlayer 2\n")
	p2Saves := filepath.Join(f.titleDir, "profiles", "p2", "saves")
	writeSaveTestFile(t, filepath.Join(p2Saves, "p2.dat"), "p2-save")

	f.click("工具与日志")
	for _, text := range []string{
		"存档管理", "当前档案", "存档路径", "存档统计", savesDir,
		"文件数：1", "大小：9 B", "2024-01-02 03:04:05",
		"导出存档 zip", "darner-saves-<日期>.zip", "默认只导出 saves",
		"包含 storage", "导入存档", "导入存档已由 Darner 本体支持",
		"存档迁移", "迁移前会先备份",
	} {
		if !f.tt.HasText(text) {
			t.Errorf("save management missing %q; texts=%v", text, f.tt.Texts())
		}
	}

	// Profile selection: p2 has its own saves/storage layout.
	scrollUntilInView(t, f.tt, "当前档案")
	f.click("当前档案")
	f.click("Player 2")
	f.tt.Frame()
	if f.app.saveProfileID != "p2" {
		t.Fatalf("selected profile = %q, want p2", f.app.saveProfileID)
	}
	if !f.tt.HasText(p2Saves) || !f.tt.HasText("文件数：1") {
		t.Errorf("p2 stats missing: %v", f.tt.Texts())
	}

	// Back to main for export checks.
	f.app.saveProfileID = "main"
	f.app.bump()
	f.tt.Frame()

	// Export default: saves only, native save dialog with darner-saves-<date>.zip.
	zipDefault := filepath.Join(f.tmp, "only-saves.zip")
	f.saveQueue = append(f.saveQueue, zipDefault)
	scrollUntilInView(t, f.tt, "导出 zip…")
	f.click("导出 zip…")
	if len(f.saveCalls) == 0 {
		t.Fatal("export did not open save dialog")
	}
	last := f.saveCalls[len(f.saveCalls)-1]
	if !strings.HasPrefix(last.DefaultPath, "darner-saves-") || !strings.HasSuffix(last.DefaultPath, ".zip") {
		t.Errorf("export default filename = %q", last.DefaultPath)
	}
	if !strings.HasPrefix(filepath.Base(last.DefaultPath), "darner-saves-") {
		t.Errorf("export default filename base = %q", last.DefaultPath)
	}
	if date := time.Now().Format("20060102"); !strings.Contains(last.DefaultPath, "darner-saves-"+date) {
		t.Errorf("export default filename %q does not carry today's date %s", last.DefaultPath, date)
	}
	names := zipEntryNames(t, zipDefault)
	if !names["saves/slot1/save.dat"] || names["storage/account.dat"] {
		t.Errorf("default export entries = %v", names)
	}
	if !f.tt.HasText("已导出存档 zip") || !f.tt.HasText(zipDefault) {
		t.Errorf("export feedback missing: %v", f.tt.Texts())
	}

	// Include storage: off by default, toggled on now includes storage/.
	if f.tt.Checked("包含 storage") {
		t.Fatal("include storage should default off")
	}
	scrollUntilInView(t, f.tt, "包含 storage")
	f.click("包含 storage")
	if !f.tt.Checked("包含 storage") {
		t.Fatal("include storage did not toggle on")
	}
	if !f.app.saveIncludeStorage {
		t.Fatal("include storage state not saved")
	}
	zipWithStorage := filepath.Join(f.tmp, "with-storage.zip")
	f.saveQueue = append(f.saveQueue, zipWithStorage)
	scrollUntilInView(t, f.tt, "导出 zip…")
	f.click("导出 zip…")
	names = zipEntryNames(t, zipWithStorage)
	if !names["saves/slot1/save.dat"] || !names["storage/account.dat"] {
		t.Errorf("storage export entries = %v", names)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestSaveImportZipConfirmBackupAndFolder(t *testing.T) {
	t.Skip("外层导入已停用：Darner v2026.12.30.01 本体支持导入存档，逻辑注释保留")
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	savesDir := filepath.Join(f.titleDir, "saves")
	storageDir := filepath.Join(f.titleDir, "storage")
	writeSaveTestFile(t, filepath.Join(savesDir, "old.dat"), "old-save")
	writeSaveTestFile(t, filepath.Join(storageDir, "old-account.dat"), "old-account")

	srcSaves := filepath.Join(f.tmp, "src", "saves")
	srcStorage := filepath.Join(f.tmp, "src", "storage")
	writeSaveTestFile(t, filepath.Join(srcSaves, "slot1", "new.dat"), "new-zip-save")
	writeSaveTestFile(t, filepath.Join(srcStorage, "account.dat"), "new-zip-account")
	zipPath := filepath.Join(f.tmp, "import.zip")
	if _, err := saves.ExportZip(srcSaves, srcStorage, zipPath, true); err != nil {
		t.Fatal(err)
	}

	f.click("工具与日志")
	f.files = append(f.files, zipPath)
	scrollUntilInView(t, f.tt, "导入 zip…")
	f.click("导入 zip…")
	if !f.tt.HasText("导入存档？") || !f.tt.HasText("saves.bak-") || !f.tt.HasText("备份") || !f.tt.HasText(zipPath) {
		t.Fatalf("confirmation missing detail: %v", f.tt.Texts())
	}
	if got, _ := os.ReadFile(filepath.Join(savesDir, "old.dat")); string(got) != "old-save" {
		t.Fatal("import ran before confirmation")
	}
	// Cancel does nothing.
	f.click("取消")
	if got, _ := os.ReadFile(filepath.Join(savesDir, "old.dat")); string(got) != "old-save" {
		t.Fatal("cancel still imported")
	}
	// Reopen and confirm.
	f.files = append(f.files, zipPath)
	scrollUntilInView(t, f.tt, "导入 zip…")
	f.click("导入 zip…")
	f.click("确认导入")
	f.tt.Frame()
	if got, _ := os.ReadFile(filepath.Join(savesDir, "slot1", "new.dat")); string(got) != "new-zip-save" {
		t.Errorf("zip import saves = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(storageDir, "account.dat")); string(got) != "new-zip-account" {
		t.Errorf("zip import storage = %q", got)
	}
	if _, err := os.Stat(filepath.Join(savesDir, "old.dat")); !os.IsNotExist(err) {
		t.Errorf("old save should be replaced, stat err = %v", err)
	}
	backups, _ := filepath.Glob(savesDir + ".bak-*")
	if len(backups) != 1 {
		t.Fatalf("saves backups = %v", backups)
	}
	if got, _ := os.ReadFile(filepath.Join(backups[0], "old.dat")); string(got) != "old-save" {
		t.Errorf("backup content = %q", got)
	}
	storageBackups, _ := filepath.Glob(storageDir + ".bak-*")
	if len(storageBackups) != 1 {
		t.Fatalf("storage backups = %v", storageBackups)
	}
	for _, text := range []string{"导入完成：2 个文件", backups[0], "原 saves 已备份至", "原 storage 已备份至", "存档导入完成：2 个文件"} {
		if !f.tt.HasText(text) {
			t.Errorf("import result missing %q; texts=%v", text, f.tt.Texts())
		}
	}

	// Folder import: parent folder with saves/ and storage/.
	srcParent := filepath.Join(f.tmp, "folder-import")
	writeSaveTestFile(t, filepath.Join(srcParent, "saves", "slot2.dat"), "folder-save")
	writeSaveTestFile(t, filepath.Join(srcParent, "storage", "folder-account.dat"), "folder-account")
	f.app.opts.OpenDir = func(opts mygo.OpenDialogOptions) ([]string, error) {
		if !opts.Directory {
			t.Errorf("folder import opened non-directory dialog: %+v", opts)
		}
		return []string{srcParent}, nil
	}
	scrollUntilInView(t, f.tt, "导入文件夹…")
	f.click("导入文件夹…")
	if !f.tt.HasText("导入存档？") || !f.tt.HasText(srcParent) {
		t.Fatalf("folder confirmation missing: %v", f.tt.Texts())
	}
	f.click("确认导入")
	f.tt.Frame()
	if got, _ := os.ReadFile(filepath.Join(savesDir, "slot2.dat")); string(got) != "folder-save" {
		t.Errorf("folder import saves = %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(storageDir, "folder-account.dat")); string(got) != "folder-account" {
		t.Errorf("folder import storage = %q", got)
	}
	backups, _ = filepath.Glob(savesDir + ".bak-*")
	if len(backups) < 2 {
		t.Errorf("folder import should leave a new backup, got %v", backups)
	}
	if !f.tt.HasText("导入完成：2 个文件") {
		t.Errorf("folder import result missing: %v", f.tt.Texts())
	}

	// Failure reports error and leaves current saves intact.
	badZip := filepath.Join(f.tmp, "bad.zip")
	writeSaveTestFile(t, badZip, "not a zip")
	f.files = append(f.files, badZip)
	scrollUntilInView(t, f.tt, "导入 zip…")
	f.click("导入 zip…")
	f.click("确认导入")
	f.tt.Frame()
	if !f.tt.HasText("导入失败：") || !f.tt.HasText("存档导入失败") {
		t.Errorf("import failure feedback missing: %v", f.tt.Texts())
	}
	if got, _ := os.ReadFile(filepath.Join(savesDir, "slot2.dat")); string(got) != "folder-save" {
		t.Errorf("existing saves damaged by failed import: %q", got)
	}
	if u := f.tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
}

func TestSaveImportLockedWhileGameRunning(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	savesDir := filepath.Join(f.titleDir, "saves")
	writeSaveTestFile(t, filepath.Join(savesDir, "keep.dat"), "keep")
	src := filepath.Join(f.tmp, "src")
	writeSaveTestFile(t, filepath.Join(src, "new.dat"), "new")

	imported := false
	f.app.opts.ImportSaves = func(src, savesDir, storageDir string) (saves.Result, error) {
		imported = true
		return saves.Result{}, nil
	}
	f.app.setRunningForTest(true)
	f.click("工具与日志")
	if !f.tt.HasText("存档导入同样锁定") {
		t.Errorf("running notice missing import lock: %v", f.tt.Texts())
	}
	f.app.onImportSavesClick(true)
	f.tt.Frame()
	if !f.tt.HasText("已锁定导入") {
		t.Errorf("import lock feedback missing: %v", f.tt.Texts())
	}
	f.app.askSaveImport(src)
	f.tt.Frame()
	if f.tt.HasText("导入存档？") {
		t.Error("confirmation opened while game running")
	}
	f.app.startSaveImport(src, savesDir, filepath.Join(f.titleDir, "storage"))
	f.tt.Frame()
	if imported {
		t.Error("import ran while game running")
	}
	if _, err := os.Stat(filepath.Join(savesDir, "new.dat")); err == nil {
		t.Error("import wrote files while game running")
	}
}
