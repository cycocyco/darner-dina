// Package saves migrates game save folders between Darner-like installs
// (vodka / LMB / Darner). Copying is always preceded by a timestamped
// backup of the destination, so an overwrite can be undone by hand.
package saves

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Result reports one migration, export or import.
type Result struct {
	FilesCopied int
	BytesCopied int64
	BackupDir   string // empty when destination did not exist

	// Extended details for ExportZip and Import. Migrate leaves these zero
	// except for FilesCopied, BytesCopied and BackupDir.
	SavesFiles       int
	SavesBytes       int64
	StorageFiles     int
	StorageBytes     int64
	StorageBackupDir string // empty when storage was not replaced or did not exist
	IncludedStorage  bool
}

// Migrate copies srcDir's contents into dstDir. If dstDir exists and is
// non-empty, it is first renamed to dstDir+".bak-<timestamp>" (the backup
// path is returned in Result). srcDir is left untouched.
func Migrate(srcDir, dstDir string) (Result, error) {
	var res Result
	info, err := os.Stat(srcDir)
	if err != nil {
		return res, fmt.Errorf("source saves: %w", err)
	}
	if !info.IsDir() {
		return res, fmt.Errorf("source saves %s is not a directory", srcDir)
	}
	if pathsOverlap(srcDir, dstDir) {
		// dst inside src would copy into itself forever; src inside dst
		// would be renamed away with the destination backup.
		return res, fmt.Errorf("source and destination folders overlap")
	}
	if entries, err := os.ReadDir(dstDir); err == nil && len(entries) > 0 {
		backup := uniqueBackupPath(dstDir, time.Now().Format("20060102-150405"))
		if err := os.Rename(dstDir, backup); err != nil {
			return res, fmt.Errorf("back up destination: %w", err)
		}
		res.BackupDir = backup
	}
	err = filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("source saves contain a symbolic link: %s", rel)
		}
		target := filepath.Join(dstDir, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		n, err := copyFile(path, target)
		if err != nil {
			return err
		}
		res.FilesCopied++
		res.BytesCopied += n
		return nil
	})
	return res, err
}

func copyFile(src, dst string) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return 0, err
	}
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return n, err
}

func samePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	return err1 == nil && err2 == nil && aa == bb
}
