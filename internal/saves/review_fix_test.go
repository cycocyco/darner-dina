package saves

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateRejectsOverlap(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "saves")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "a.dat"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Migrate(src, filepath.Join(src, "inner")); err == nil {
		t.Error("dst inside src: want error")
	}
	if _, err := Migrate(src, root); err == nil {
		t.Error("src inside dst: want error")
	}
}

func TestImportZipCaseDuplicateRejected(t *testing.T) {
	root := t.TempDir()
	zipPath := filepath.Join(root, "in.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, name := range []string{"saves/A.dat", "saves/a.dat"} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(zipPath, filepath.Join(root, "saves"), ""); err == nil {
		t.Error("case-insensitive duplicate entries: want error")
	}
}
