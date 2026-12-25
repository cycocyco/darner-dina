package saves

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readFileString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func treeFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	return out
}

func zipNames(t *testing.T, path string) map[string]bool {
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

func assertNoImportArtifacts(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	for _, e := range entries {
		name := e.Name()
		if strings.Contains(name, ".bak-") ||
			strings.Contains(name, "-import-") ||
			strings.Contains(name, "-export-") {
			t.Errorf("leftover artifact %q in %s", name, dir)
		}
	}
}

func writeTestZip(t *testing.T, path string, entries []struct {
	name    string
	content string
	mode    os.FileMode
}) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, e := range entries {
		hdr := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		if e.mode != 0 {
			hdr.SetMode(e.mode)
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		if e.mode&os.ModeDir == 0 {
			if _, err := w.Write([]byte(e.content)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestInfo(t *testing.T) {
	root := t.TempDir()
	missing := Info(filepath.Join(root, "nope"))
	if missing.Exists || missing.Dir != filepath.Join(root, "nope") || missing.Files != 0 {
		t.Errorf("missing info = %+v", missing)
	}
	filePath := filepath.Join(root, "file.txt")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := Info(filePath); got.Exists {
		t.Errorf("file path should not be a saves dir: %+v", got)
	}

	savesDir := filepath.Join(root, "saves")
	write(t, filepath.Join(savesDir, "slot1", "a.dat"), "alpha")
	write(t, filepath.Join(savesDir, "slot2", "b.dat"), "bravo!")
	write(t, filepath.Join(savesDir, "top.dat"), "x")
	t1 := time.Date(2024, 1, 2, 3, 4, 5, 0, time.UTC)
	t2 := time.Date(2025, 6, 7, 8, 9, 10, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(savesDir, "slot1", "a.dat"), t1, t1); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(savesDir, "slot2", "b.dat"), t2, t2); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(savesDir, "top.dat"), t1, t1); err != nil {
		t.Fatal(err)
	}

	// Symlinks must not be followed or counted.
	outside := filepath.Join(root, "outside.dat")
	write(t, outside, "0123456789")
	if err := os.Symlink(outside, filepath.Join(savesDir, "link.dat")); err == nil {
		defer os.Remove(filepath.Join(savesDir, "link.dat"))
	}

	got := Info(savesDir)
	if !got.Exists || got.Dir != savesDir {
		t.Fatalf("info = %+v", got)
	}
	if got.Files != 3 {
		t.Errorf("Files = %d, want 3", got.Files)
	}
	if got.Bytes != int64(len("alpha")+len("bravo!")+len("x")) {
		t.Errorf("Bytes = %d", got.Bytes)
	}
	if !got.LatestMod.Equal(t2) {
		t.Errorf("LatestMod = %v, want %v", got.LatestMod, t2)
	}
}

func TestExportImportZipRoundTrip(t *testing.T) {
	root := t.TempDir()
	savesDir := filepath.Join(root, "src", "saves")
	storageDir := filepath.Join(root, "src", "storage")
	write(t, filepath.Join(savesDir, "slot1", "save.dat"), "slot-one")
	write(t, filepath.Join(savesDir, "slot2", "save.dat"), "slot-two")
	write(t, filepath.Join(storageDir, "account.dat"), "account-data")
	if err := os.MkdirAll(filepath.Join(savesDir, "empty-dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	zipPath := filepath.Join(root, "out", "backup.zip")
	exportRes, err := ExportZip(savesDir, storageDir, zipPath, true)
	if err != nil {
		t.Fatal(err)
	}
	if exportRes.FilesCopied != 3 || exportRes.SavesFiles != 2 || exportRes.StorageFiles != 1 || !exportRes.IncludedStorage {
		t.Errorf("export result = %+v", exportRes)
	}
	if exportRes.BytesCopied != int64(len("slot-one")+len("slot-two")+len("account-data")) {
		t.Errorf("export bytes = %d", exportRes.BytesCopied)
	}
	if exportRes.BackupDir != "" {
		t.Errorf("export unexpectedly set BackupDir: %q", exportRes.BackupDir)
	}
	names := zipNames(t, zipPath)
	for _, want := range []string{
		"saves/", "saves/slot1/save.dat", "saves/slot2/save.dat",
		"saves/empty-dir/", "storage/", "storage/account.dat",
	} {
		if !names[want] {
			t.Errorf("zip missing entry %q; entries=%v", want, names)
		}
	}
	assertNoImportArtifacts(t, filepath.Dir(zipPath))

	dstSaves := filepath.Join(root, "dst", "saves")
	dstStorage := filepath.Join(root, "dst", "storage")
	importRes, err := Import(zipPath, dstSaves, dstStorage)
	if err != nil {
		t.Fatal(err)
	}
	if importRes.FilesCopied != 3 || importRes.SavesFiles != 2 || importRes.StorageFiles != 1 ||
		!importRes.IncludedStorage || importRes.BackupDir != "" || importRes.StorageBackupDir != "" {
		t.Errorf("import result = %+v", importRes)
	}
	if got := treeFiles(t, dstSaves); got["slot1/save.dat"] != "slot-one" || got["slot2/save.dat"] != "slot-two" {
		t.Errorf("saves roundtrip = %v", got)
	}
	if st, err := os.Stat(filepath.Join(dstSaves, "empty-dir")); err != nil || !st.IsDir() {
		t.Errorf("empty dir not preserved: %v %v", st, err)
	}
	if got := treeFiles(t, dstStorage); got["account.dat"] != "account-data" {
		t.Errorf("storage roundtrip = %v", got)
	}
}

func TestExportWithoutStorageAndImportKeepsStorage(t *testing.T) {
	root := t.TempDir()
	savesDir := filepath.Join(root, "src", "saves")
	storageDir := filepath.Join(root, "src", "storage")
	write(t, filepath.Join(savesDir, "slot.dat"), "new-save")
	write(t, filepath.Join(storageDir, "account.dat"), "should-not-be-zipped")

	zipPath := filepath.Join(root, "saves-only.zip")
	res, err := ExportZip(savesDir, storageDir, zipPath, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.IncludedStorage || res.StorageFiles != 0 || res.FilesCopied != 1 {
		t.Errorf("export result = %+v", res)
	}
	for name := range zipNames(t, zipPath) {
		if strings.HasPrefix(name, "storage/") {
			t.Errorf("zip unexpectedly contains storage entry %q", name)
		}
	}

	dstSaves := filepath.Join(root, "dst", "saves")
	dstStorage := filepath.Join(root, "dst", "storage")
	write(t, filepath.Join(dstSaves, "old.dat"), "old-save")
	write(t, filepath.Join(dstStorage, "keep.dat"), "keep-storage")

	importRes, err := Import(zipPath, dstSaves, dstStorage)
	if err != nil {
		t.Fatal(err)
	}
	if importRes.IncludedStorage || importRes.StorageBackupDir != "" {
		t.Errorf("import result = %+v", importRes)
	}
	if got := treeFiles(t, dstSaves); got["slot.dat"] != "new-save" || len(got) != 1 {
		t.Errorf("saves = %v", got)
	}
	if got := treeFiles(t, dstStorage); got["keep.dat"] != "keep-storage" {
		t.Errorf("storage changed: %v", got)
	}
	if importRes.BackupDir == "" {
		t.Fatal("expected saves backup")
	}
	if got := readFileString(t, filepath.Join(importRes.BackupDir, "old.dat")); got != "old-save" {
		t.Errorf("backup old.dat = %q", got)
	}
}

func TestImportFolderForms(t *testing.T) {
	t.Run("saves folder itself", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "picked-saves")
		write(t, filepath.Join(src, "slot1", "a.dat"), "folder-save")
		write(t, filepath.Join(src, "b.dat"), "b")
		dstSaves := filepath.Join(root, "dst", "saves")
		dstStorage := filepath.Join(root, "dst", "storage")
		write(t, filepath.Join(dstStorage, "account.dat"), "untouched")

		res, err := Import(src, dstSaves, dstStorage)
		if err != nil {
			t.Fatal(err)
		}
		if res.FilesCopied != 2 || res.SavesFiles != 2 || res.IncludedStorage || res.BackupDir != "" {
			t.Errorf("result = %+v", res)
		}
		if got := treeFiles(t, dstSaves); got["slot1/a.dat"] != "folder-save" || got["b.dat"] != "b" {
			t.Errorf("dest = %v", got)
		}
		if got := treeFiles(t, dstStorage); got["account.dat"] != "untouched" {
			t.Errorf("storage changed = %v", got)
		}
	})

	t.Run("parent folder with saves and storage", func(t *testing.T) {
		root := t.TempDir()
		src := filepath.Join(root, "exported")
		write(t, filepath.Join(src, "saves", "slot1", "a.dat"), "parent-save")
		write(t, filepath.Join(src, "storage", "account.dat"), "new-account")
		dstSaves := filepath.Join(root, "dst", "saves")
		dstStorage := filepath.Join(root, "dst", "storage")
		write(t, filepath.Join(dstSaves, "old.dat"), "old-save")
		write(t, filepath.Join(dstStorage, "old-account.dat"), "old-account")

		res, err := Import(src, dstSaves, dstStorage)
		if err != nil {
			t.Fatal(err)
		}
		if res.FilesCopied != 2 || res.SavesFiles != 1 || res.StorageFiles != 1 || !res.IncludedStorage {
			t.Errorf("result = %+v", res)
		}
		if res.BackupDir == "" || !strings.HasPrefix(filepath.Base(res.BackupDir), "saves.bak-") {
			t.Errorf("BackupDir = %q", res.BackupDir)
		}
		if res.StorageBackupDir == "" || !strings.HasPrefix(filepath.Base(res.StorageBackupDir), "storage.bak-") {
			t.Errorf("StorageBackupDir = %q", res.StorageBackupDir)
		}
		if got := readFileString(t, filepath.Join(res.BackupDir, "old.dat")); got != "old-save" {
			t.Errorf("saves backup = %q", got)
		}
		if got := readFileString(t, filepath.Join(res.StorageBackupDir, "old-account.dat")); got != "old-account" {
			t.Errorf("storage backup = %q", got)
		}
		if got := treeFiles(t, dstSaves); got["slot1/a.dat"] != "parent-save" || len(got) != 1 {
			t.Errorf("saves dest = %v", got)
		}
		if got := treeFiles(t, dstStorage); got["account.dat"] != "new-account" || len(got) != 1 {
			t.Errorf("storage dest = %v", got)
		}
	})
}

func TestImportZipCreatesBothBackups(t *testing.T) {
	root := t.TempDir()
	srcSaves := filepath.Join(root, "src", "saves")
	srcStorage := filepath.Join(root, "src", "storage")
	write(t, filepath.Join(srcSaves, "new.dat"), "new")
	write(t, filepath.Join(srcStorage, "acct.dat"), "new-acct")
	zipPath := filepath.Join(root, "bundle.zip")
	if _, err := ExportZip(srcSaves, srcStorage, zipPath, true); err != nil {
		t.Fatal(err)
	}
	dstSaves := filepath.Join(root, "dst", "saves")
	dstStorage := filepath.Join(root, "dst", "storage")
	write(t, filepath.Join(dstSaves, "old.dat"), "old")
	write(t, filepath.Join(dstStorage, "old-acct.dat"), "old-acct")

	res, err := Import(zipPath, dstSaves, dstStorage)
	if err != nil {
		t.Fatal(err)
	}
	if res.BackupDir == "" || res.StorageBackupDir == "" {
		t.Fatalf("missing backups: %+v", res)
	}
	if readFileString(t, filepath.Join(res.BackupDir, "old.dat")) != "old" {
		t.Error("saves backup content mismatch")
	}
	if readFileString(t, filepath.Join(res.StorageBackupDir, "old-acct.dat")) != "old-acct" {
		t.Error("storage backup content mismatch")
	}
	if readFileString(t, filepath.Join(dstSaves, "new.dat")) != "new" {
		t.Error("saves content mismatch")
	}
	if readFileString(t, filepath.Join(dstStorage, "acct.dat")) != "new-acct" {
		t.Error("storage content mismatch")
	}
}

func TestImportRejectsZipPathTraversalAndSymlinks(t *testing.T) {
	cases := []struct {
		name    string
		entries []struct {
			name    string
			content string
			mode    os.FileMode
		}
	}{
		{
			name: "dotdot",
			entries: []struct {
				name    string
				content string
				mode    os.FileMode
			}{
				{name: "saves/good.dat", content: "partial"},
				{name: "saves/../../escape.txt", content: "evil"},
			},
		},
		{
			name: "absolute",
			entries: []struct {
				name    string
				content string
				mode    os.FileMode
			}{
				{name: "/tmp/escape.txt", content: "evil"},
			},
		},
		{
			name: "backslash",
			entries: []struct {
				name    string
				content string
				mode    os.FileMode
			}{
				{name: `saves\..\escape.txt`, content: "evil"},
			},
		},
		{
			name: "unexpected top level",
			entries: []struct {
				name    string
				content string
				mode    os.FileMode
			}{
				{name: "saves/good.dat", content: "partial"},
				{name: "other/escape.txt", content: "evil"},
			},
		},
		{
			name: "symlink",
			entries: []struct {
				name    string
				content string
				mode    os.FileMode
			}{
				{name: "saves/good.dat", content: "partial"},
				{name: "saves/link", content: "/etc/passwd", mode: os.ModeSymlink | 0o777},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			badZip := filepath.Join(root, "bad.zip")
			writeTestZip(t, badZip, tc.entries)
			dstSaves := filepath.Join(root, "dst", "saves")
			dstStorage := filepath.Join(root, "dst", "storage")
			write(t, filepath.Join(dstSaves, "keep.dat"), "keep-me")
			write(t, filepath.Join(dstStorage, "keep-acct.dat"), "keep-acct")

			if _, err := Import(badZip, dstSaves, dstStorage); err == nil {
				t.Fatal("expected import error")
			}
			if readFileString(t, filepath.Join(dstSaves, "keep.dat")) != "keep-me" {
				t.Error("existing saves damaged")
			}
			if got := treeFiles(t, dstSaves); len(got) != 1 {
				t.Errorf("saves gained files: %v", got)
			}
			if got := treeFiles(t, dstStorage); len(got) != 1 {
				t.Errorf("storage changed: %v", got)
			}
			if _, err := os.Stat(filepath.Join(root, "escape.txt")); err == nil {
				t.Error("path traversal wrote outside destination")
			}
			if _, err := os.Stat(filepath.Join(root, "dst", "escape.txt")); err == nil {
				t.Error("path traversal wrote outside saves")
			}
			assertNoImportArtifacts(t, filepath.Join(root, "dst"))
		})
	}
}

func TestImportCorruptZipKeepsExistingSaves(t *testing.T) {
	t.Run("not a zip", func(t *testing.T) {
		root := t.TempDir()
		badZip := filepath.Join(root, "bad.zip")
		write(t, badZip, "this is not a zip archive")
		dstSaves := filepath.Join(root, "dst", "saves")
		write(t, filepath.Join(dstSaves, "keep.dat"), "keep-me")
		if _, err := Import(badZip, dstSaves, filepath.Join(root, "dst", "storage")); err == nil {
			t.Fatal("expected error for corrupt zip")
		}
		if readFileString(t, filepath.Join(dstSaves, "keep.dat")) != "keep-me" {
			t.Error("existing saves damaged")
		}
		if got := treeFiles(t, dstSaves); len(got) != 1 {
			t.Errorf("saves changed: %v", got)
		}
		assertNoImportArtifacts(t, filepath.Join(root, "dst"))
	})

	t.Run("corrupted payload after valid directory", func(t *testing.T) {
		root := t.TempDir()
		badZip := filepath.Join(root, "bad.zip")
		f, err := os.Create(badZip)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		hdr := &zip.FileHeader{Name: "saves/imported.dat", Method: zip.Store}
		hdr.SetMode(0o644)
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			t.Fatal(err)
		}
		payload := []byte("imported-payload-must-fail-checksum")
		if _, err := w.Write(payload); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(badZip)
		if err != nil {
			t.Fatal(err)
		}
		idx := bytes.Index(data, payload)
		if idx < 0 {
			t.Fatal("could not locate payload in zip")
		}
		data[idx] ^= 0xff
		if err := os.WriteFile(badZip, data, 0o644); err != nil {
			t.Fatal(err)
		}

		dstSaves := filepath.Join(root, "dst", "saves")
		write(t, filepath.Join(dstSaves, "keep.dat"), "keep-me")
		if _, err := Import(badZip, dstSaves, filepath.Join(root, "dst", "storage")); err == nil {
			t.Fatal("expected error for corrupted payload")
		}
		if readFileString(t, filepath.Join(dstSaves, "keep.dat")) != "keep-me" {
			t.Error("existing saves damaged")
		}
		if got := treeFiles(t, dstSaves); len(got) != 1 {
			t.Errorf("saves changed: %v", got)
		}
		assertNoImportArtifacts(t, filepath.Join(root, "dst"))
	})
}

func TestExportZipAtomicAndFailureCleanup(t *testing.T) {
	root := t.TempDir()
	savesDir := filepath.Join(root, "saves")
	write(t, filepath.Join(savesDir, "a.dat"), "a")
	zipPath := filepath.Join(root, "bundle.zip")
	write(t, zipPath, "old-not-a-zip")

	// Failed export must not replace an existing archive or leave temp files.
	if _, err := ExportZip(filepath.Join(root, "missing"), "", zipPath, false); err == nil {
		t.Fatal("expected error for missing saves dir")
	}
	if readFileString(t, zipPath) != "old-not-a-zip" {
		t.Error("existing zip was replaced on failed export")
	}
	assertNoImportArtifacts(t, root)

	// Successful export replaces the old archive atomically.
	if _, err := ExportZip(savesDir, "", zipPath, false); err != nil {
		t.Fatal(err)
	}
	if !zipNames(t, zipPath)["saves/a.dat"] {
		t.Error("new zip missing file")
	}
	assertNoImportArtifacts(t, root)
}

func TestImportRejectsSymlinkInFolderAndSameFolder(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	write(t, filepath.Join(src, "a.dat"), "a")
	outside := filepath.Join(root, "outside.dat")
	write(t, outside, "outside")
	if err := os.Symlink(outside, filepath.Join(src, "link.dat")); err == nil {
		dst := filepath.Join(root, "dst", "saves")
		if _, err := Import(src, dst, ""); err == nil {
			t.Error("expected error for symlink in source folder")
		}
		if _, err := os.Stat(dst); err == nil {
			t.Error("destination should not be created on failed import")
		}
	}

	src2 := filepath.Join(root, "same")
	write(t, filepath.Join(src2, "a.dat"), "a")
	if _, err := Import(src2, src2, ""); err == nil {
		t.Error("expected error when source and destination are the same folder")
	}
	if readFileString(t, filepath.Join(src2, "a.dat")) != "a" {
		t.Error("same-folder source was modified")
	}
}

func TestImportZipFolderOnlyStorageRejected(t *testing.T) {
	root := t.TempDir()
	badZip := filepath.Join(root, "storage-only.zip")
	writeTestZip(t, badZip, []struct {
		name    string
		content string
		mode    os.FileMode
	}{
		{name: "storage/account.dat", content: "acct"},
	})
	dstSaves := filepath.Join(root, "dst", "saves")
	write(t, filepath.Join(dstSaves, "keep.dat"), "keep")
	if _, err := Import(badZip, dstSaves, filepath.Join(root, "dst", "storage")); err == nil {
		t.Fatal("expected error for zip without saves/")
	}
	if readFileString(t, filepath.Join(dstSaves, "keep.dat")) != "keep" {
		t.Error("existing saves damaged")
	}
}
