package saves

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateWithBackup(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "vodka", "saves")
	dst := filepath.Join(root, "darner", "saves")
	write(t, filepath.Join(src, "slot1", "save.dat"), "new")
	write(t, filepath.Join(dst, "slot1", "save.dat"), "old")

	res, err := Migrate(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	if res.FilesCopied != 1 || res.BackupDir == "" {
		t.Errorf("res = %+v", res)
	}
	got, _ := os.ReadFile(filepath.Join(dst, "slot1", "save.dat"))
	if string(got) != "new" {
		t.Errorf("dst = %q", got)
	}
	old, _ := os.ReadFile(filepath.Join(res.BackupDir, "slot1", "save.dat"))
	if string(old) != "old" {
		t.Errorf("backup = %q", old)
	}
}

func TestMigrateFreshDestination(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "saves")
	write(t, filepath.Join(src, "a.dat"), "x")
	res, err := Migrate(src, filepath.Join(root, "new", "saves"))
	if err != nil {
		t.Fatal(err)
	}
	if res.BackupDir != "" || res.FilesCopied != 1 {
		t.Errorf("res = %+v", res)
	}
}

func TestMigrateSameFolder(t *testing.T) {
	dir := t.TempDir()
	if _, err := Migrate(dir, dir); err == nil {
		t.Error("want error for same folder")
	}
}
