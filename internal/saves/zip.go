package saves

import (
	"archive/zip"
	"errors"
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// SaveInfo describes a saves directory.
type SaveInfo struct {
	Dir       string
	Files     int
	Bytes     int64
	LatestMod time.Time
	Exists    bool
}

// Info inspects dir and summarises its regular files. Symlinks are ignored
// and never followed. A missing or non-directory path reports Exists=false.
func Info(dir string) SaveInfo {
	info := SaveInfo{Dir: dir}
	if dir == "" {
		return info
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return info
	}
	info.Exists = true
	var latest time.Time
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		fi, err := d.Info()
		if err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		info.Files++
		info.Bytes += fi.Size()
		if fi.ModTime().After(latest) {
			latest = fi.ModTime()
		}
		return nil
	})
	info.LatestMod = latest
	return info
}

// ExportZip writes saves/ (and, when requested and present, storage/) into
// zipPath. The archive is written to a temporary file beside zipPath and
// renamed into place only after it is complete.
func ExportZip(savesDir, storageDir, zipPath string, includeStorage bool) (Result, error) {
	var res Result
	if savesDir == "" {
		return res, errors.New(i18n.T("saves 目录不能为空"))
	}
	if zipPath == "" {
		return res, errors.New(i18n.T("zip 输出路径不能为空"))
	}
	savesDir = filepath.Clean(savesDir)
	savesInfo, err := os.Stat(savesDir)
	if err != nil {
		return res, fmt.Errorf(i18n.T("读取 saves 目录失败：%w"), err)
	}
	if !savesInfo.IsDir() {
		return res, fmt.Errorf(i18n.T("%s 不是目录"), savesDir)
	}
	if pathWithin(zipPath, savesDir) {
		return res, errors.New(i18n.T("zip 输出路径不能位于 saves 目录内"))
	}

	includeTree := false
	storageDir = filepath.Clean(storageDir)
	if includeStorage {
		if storageDir == "" || storageDir == "." {
			return res, errors.New(i18n.T("包含 storage 时必须指定 storage 目录"))
		}
		st, err := os.Stat(storageDir)
		switch {
		case err == nil:
			if !st.IsDir() {
				return res, fmt.Errorf(i18n.T("%s 不是目录"), storageDir)
			}
			includeTree = true
		case os.IsNotExist(err):
			// A fresh installation may not have storage yet; export saves only.
			includeTree = false
		default:
			return res, fmt.Errorf(i18n.T("读取 storage 目录失败：%w"), err)
		}
	}
	if includeTree && pathWithin(zipPath, storageDir) {
		return res, errors.New(i18n.T("zip 输出路径不能位于 storage 目录内"))
	}

	parent := filepath.Dir(zipPath)
	if _, err := ensureDir(parent); err != nil {
		return res, fmt.Errorf(i18n.T("创建 zip 输出目录失败：%w"), err)
	}
	tmp, err := os.CreateTemp(parent, ".saves-export-*.tmp")
	if err != nil {
		return res, fmt.Errorf(i18n.T("创建临时 zip 失败：%w"), err)
	}
	tmpName := tmp.Name()
	removeTemp := true
	defer func() {
		if removeTemp {
			_ = os.Remove(tmpName)
		}
	}()

	zw := zip.NewWriter(tmp)
	savesFiles, savesBytes, addErr := addTreeToZip(zw, savesDir, "saves")
	var storageFiles int
	var storageBytes int64
	if addErr == nil && includeTree {
		storageFiles, storageBytes, addErr = addTreeToZip(zw, storageDir, "storage")
	}
	if addErr == nil {
		addErr = zw.Close()
	} else {
		_ = zw.Close()
	}
	if addErr == nil {
		addErr = tmp.Sync()
	}
	if cerr := tmp.Close(); addErr == nil {
		addErr = cerr
	}
	if addErr != nil {
		return res, fmt.Errorf(i18n.T("写入 zip 失败：%w"), addErr)
	}
	if err := replaceFile(tmpName, zipPath); err != nil {
		return res, fmt.Errorf(i18n.T("保存 zip 失败：%w"), err)
	}
	removeTemp = false
	res.FilesCopied = savesFiles + storageFiles
	res.BytesCopied = savesBytes + storageBytes
	res.SavesFiles = savesFiles
	res.SavesBytes = savesBytes
	res.StorageFiles = storageFiles
	res.StorageBytes = storageBytes
	res.IncludedStorage = includeTree
	return res, nil
}

func addTreeToZip(zw *zip.Writer, root, prefix string) (int, int64, error) {
	rootInfo, err := os.Stat(root)
	if err != nil {
		return 0, 0, err
	}
	if !rootInfo.IsDir() {
		return 0, 0, fmt.Errorf(i18n.T("%s 不是目录"), root)
	}
	if err := addZipDir(zw, prefix+"/", rootInfo.ModTime()); err != nil {
		return 0, 0, err
	}
	var files int
	var bytes int64
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if err := validateRelPath(relSlash); err != nil {
			return fmt.Errorf(i18n.T("源目录条目路径非法 %q：%w"), relSlash, err)
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf(i18n.T("源目录包含符号链接：%s"), relSlash)
		}
		if fi.IsDir() {
			return addZipDir(zw, prefix+"/"+relSlash+"/", fi.ModTime())
		}
		if !fi.Mode().IsRegular() {
			return fmt.Errorf(i18n.T("源目录包含不支持的条目：%s"), relSlash)
		}
		hdr := &zip.FileHeader{Name: prefix + "/" + relSlash, Method: zip.Deflate}
		hdr.SetModTime(fi.ModTime())
		hdr.SetMode(0o644)
		out, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		n, copyErr := io.Copy(out, io.LimitReader(in, maxZipImportBytes+1))
		closeErr := in.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		files++
		bytes += n
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return files, bytes, nil
}

func addZipDir(zw *zip.Writer, name string, mod time.Time) error {
	hdr := &zip.FileHeader{Name: name, Method: zip.Store}
	hdr.SetModTime(mod)
	hdr.SetMode(os.ModeDir | 0o755)
	_, err := zw.CreateHeader(hdr)
	return err
}

func validateRelPath(rel string) error {
	if rel == "" || strings.ContainsAny(rel, "\\:\x00") || strings.HasPrefix(rel, "/") {
		return errors.New(i18n.T("非法路径"))
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New(i18n.T("非法路径"))
		}
	}
	return nil
}

func replaceFile(tmp, dst string) error {
	if err := os.Rename(tmp, dst); err == nil {
		return nil
	} else {
		// Windows cannot rename over an existing file. Remove an existing
		// regular file and retry; directories are never removed.
		if st, statErr := os.Stat(dst); statErr == nil && st.Mode().IsRegular() {
			if rmErr := os.Remove(dst); rmErr == nil {
				return os.Rename(tmp, dst)
			}
		}
		return err
	}
}

type folderEntry struct {
	rel   string
	isDir bool
}

type zipImportEntry struct {
	file  *zip.File
	top   string // "saves" or "storage"
	rel   string // path below top, using "/" separators
	isDir bool
}

type importPlan struct {
	isZip bool
	zip   *zip.ReadCloser

	zipEntries []zipImportEntry

	savesRoot    string
	savesEntries []folderEntry
	storageRoot  string
	storageEnts  []folderEntry
	hasStorage   bool
}

// Import restores saves (and storage when the source contains it) from src.
// src may be a zip archive, a saves directory, or a parent directory that
// contains saves/ (and optionally storage/).
func Import(src, savesDir, storageDir string) (Result, error) {
	var zero Result
	if src == "" {
		return zero, errors.New(i18n.T("源存档路径不能为空"))
	}
	if savesDir == "" {
		return zero, errors.New(i18n.T("目标 saves 目录不能为空"))
	}
	savesTarget := filepath.Clean(savesDir)
	storageTarget := ""
	if storageDir != "" {
		storageTarget = filepath.Clean(storageDir)
	}

	st, err := os.Stat(src)
	if err != nil {
		return zero, fmt.Errorf(i18n.T("读取源存档失败：%w"), err)
	}
	var plan *importPlan
	switch {
	case st.IsDir():
		plan, err = inspectFolderSource(src)
	case st.Mode().IsRegular():
		plan, err = inspectZipSource(src)
	default:
		return zero, fmt.Errorf(i18n.T("源存档 %s 既不是文件也不是文件夹"), src)
	}
	if err != nil {
		return zero, err
	}
	if plan.zip != nil {
		defer plan.zip.Close()
	}

	if plan.isZip {
		if pathWithin(src, savesTarget) {
			return zero, errors.New(i18n.T("源 zip 不能位于目标 saves 目录内"))
		}
		if plan.hasStorage && storageTarget != "" && pathWithin(src, storageTarget) {
			return zero, errors.New(i18n.T("源 zip 不能位于目标 storage 目录内"))
		}
	} else {
		if pathsOverlap(plan.savesRoot, savesTarget) {
			return zero, errors.New(i18n.T("源 saves 与目标 saves 是同一目录或相互包含"))
		}
		if plan.hasStorage && storageTarget != "" && pathsOverlap(plan.storageRoot, storageTarget) {
			return zero, errors.New(i18n.T("源 storage 与目标 storage 是同一目录或相互包含"))
		}
	}
	if plan.hasStorage {
		if storageDir == "" {
			return zero, errors.New(i18n.T("源包含 storage，但未指定目标 storage 目录"))
		}
		if pathsOverlap(savesTarget, storageTarget) {
			return zero, errors.New(i18n.T("目标 saves 与 storage 不能是同一目录或相互嵌套"))
		}
	}

	tx := &importTx{
		targets: []*importTarget{{name: "saves", target: savesTarget}},
	}
	if plan.hasStorage {
		tx.targets = append(tx.targets, &importTarget{name: "storage", target: storageTarget})
	}
	for _, t := range tx.targets {
		created, err := ensureDir(filepath.Dir(t.target))
		tx.createdParents = append(tx.createdParents, created...)
		if err != nil {
			tx.cleanup()
			return zero, fmt.Errorf(i18n.T("创建目标目录失败：%w"), err)
		}
		stage, err := os.MkdirTemp(filepath.Dir(t.target), "."+t.name+"-import-*")
		if err != nil {
			tx.cleanup()
			return zero, fmt.Errorf(i18n.T("创建导入临时目录失败：%w"), err)
		}
		if err := os.Chmod(stage, 0o755); err != nil {
			_ = os.RemoveAll(stage)
			tx.cleanup()
			return zero, fmt.Errorf(i18n.T("设置导入临时目录权限失败：%w"), err)
		}
		t.stage = stage
	}

	var savesFiles, storageFiles int
	var savesBytes, storageBytes int64
	if plan.isZip {
		var storageStage string
		if plan.hasStorage {
			storageStage = tx.targets[1].stage
		}
		savesFiles, savesBytes, storageFiles, storageBytes, err = stageZipEntries(
			plan.zipEntries, tx.targets[0].stage, storageStage)
	} else {
		savesFiles, savesBytes, err = stageFolderEntries(plan.savesRoot, plan.savesEntries, tx.targets[0].stage)
		if err == nil && plan.hasStorage {
			storageFiles, storageBytes, err = stageFolderEntries(
				plan.storageRoot, plan.storageEnts, tx.targets[1].stage)
		}
	}
	if err != nil {
		tx.cleanup()
		return zero, fmt.Errorf(i18n.T("导入失败：%w"), err)
	}

	stamp := time.Now().Format("20060102-150405")
	for _, t := range tx.targets {
		if _, err := os.Lstat(t.target); err == nil {
			backup := uniqueBackupPath(t.target, stamp)
			if err := os.Rename(t.target, backup); err != nil {
				tx.rollback()
				return zero, fmt.Errorf(i18n.T("备份现有 %s 失败：%w"), t.name, err)
			}
			t.backup = backup
			t.hadOriginal = true
		} else if !os.IsNotExist(err) {
			tx.rollback()
			return zero, fmt.Errorf(i18n.T("检查现有 %s 失败：%w"), t.name, err)
		}
	}
	for _, t := range tx.targets {
		if err := os.Rename(t.stage, t.target); err != nil {
			tx.rollback()
			return zero, fmt.Errorf(i18n.T("写入目标 %s 失败：%w"), t.name, err)
		}
		t.installed = true
		t.stage = ""
	}

	res := Result{
		FilesCopied:     savesFiles + storageFiles,
		BytesCopied:     savesBytes + storageBytes,
		SavesFiles:      savesFiles,
		SavesBytes:      savesBytes,
		StorageFiles:    storageFiles,
		StorageBytes:    storageBytes,
		IncludedStorage: plan.hasStorage,
	}
	if tx.targets[0].backup != "" {
		res.BackupDir = tx.targets[0].backup
	}
	if len(tx.targets) > 1 && tx.targets[1].backup != "" {
		res.StorageBackupDir = tx.targets[1].backup
	}
	return res, nil
}

func inspectFolderSource(src string) (*importPlan, error) {
	li, err := os.Lstat(src)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("读取源文件夹失败：%w"), err)
	}
	if li.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New(i18n.T("源文件夹不能是符号链接"))
	}
	if !li.IsDir() {
		return nil, fmt.Errorf(i18n.T("%s 不是目录"), src)
	}
	plan := &importPlan{savesRoot: src}
	parentForm := false
	if st, err := os.Stat(filepath.Join(src, "saves")); err == nil && st.IsDir() {
		plan.savesRoot = filepath.Join(src, "saves")
		parentForm = true
	}
	entries, err := scanFolder(plan.savesRoot)
	if err != nil {
		return nil, err
	}
	plan.savesEntries = entries
	if parentForm {
		storageRoot := filepath.Join(src, "storage")
		if st, err := os.Stat(storageRoot); err == nil && st.IsDir() {
			entries, err := scanFolder(storageRoot)
			if err != nil {
				return nil, err
			}
			plan.storageRoot = storageRoot
			plan.storageEnts = entries
			plan.hasStorage = true
		}
	}
	return plan, nil
}

func scanFolder(root string) ([]folderEntry, error) {
	li, err := os.Lstat(root)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("读取源存档失败：%w"), err)
	}
	if li.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf(i18n.T("源存档文件夹不能是符号链接：%s"), root)
	}
	if !li.IsDir() {
		return nil, fmt.Errorf(i18n.T("%s 不是目录"), root)
	}
	var entries []folderEntry
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf(i18n.T("源存档包含符号链接：%s"), filepath.ToSlash(rel))
		}
		if fi.IsDir() {
			entries = append(entries, folderEntry{rel: rel, isDir: true})
			return nil
		}
		if !fi.Mode().IsRegular() {
			return fmt.Errorf(i18n.T("源存档包含不支持的条目：%s"), filepath.ToSlash(rel))
		}
		entries = append(entries, folderEntry{rel: rel})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

func stageFolderEntries(root string, entries []folderEntry, stage string) (int, int64, error) {
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return 0, 0, err
	}
	var files int
	var bytes int64
	for _, e := range entries {
		dst, err := safeJoinLocal(stage, e.rel)
		if err != nil {
			return 0, 0, err
		}
		if e.isDir {
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return 0, 0, err
			}
			continue
		}
		n, err := copyFile(filepath.Join(root, e.rel), dst)
		if err != nil {
			return 0, 0, err
		}
		files++
		bytes += n
	}
	return files, bytes, nil
}

func inspectZipSource(path string) (*importPlan, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("打开 zip 失败：%w"), err)
	}
	plan := &importPlan{isZip: true, zip: zr}
	seen := map[string]bool{}
	hasSaves := false
	for _, f := range zr.File {
		top, rel, nameDir, err := parseZipEntryName(f.Name)
		if err != nil {
			zr.Close()
			return nil, fmt.Errorf(i18n.T("zip 条目路径非法 %q：%w"), f.Name, err)
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 {
			zr.Close()
			return nil, fmt.Errorf(i18n.T("zip 包含符号链接条目：%q"), f.Name)
		}
		modeDir := mode.IsDir()
		if mode&os.ModeType != 0 && !modeDir {
			zr.Close()
			return nil, fmt.Errorf(i18n.T("zip 包含不支持的条目类型：%q"), f.Name)
		}
		isDir := nameDir || modeDir
		if rel == "" && !isDir {
			zr.Close()
			return nil, fmt.Errorf(i18n.T("zip 条目不是目录：%q"), f.Name)
		}
		key := top
		if rel != "" {
			key += "/" + rel
		}
		// Windows paths are case-insensitive: saves/A and saves/a are the
		// same file there and must not silently overwrite each other.
		key = strings.ToLower(key)
		if seen[key] {
			zr.Close()
			return nil, fmt.Errorf(i18n.T("zip 包含重复条目：%q"), f.Name)
		}
		seen[key] = true
		if top == "saves" {
			hasSaves = true
		} else {
			plan.hasStorage = true
		}
		plan.zipEntries = append(plan.zipEntries, zipImportEntry{
			file: f, top: top, rel: rel, isDir: isDir,
		})
	}
	if !hasSaves {
		zr.Close()
		return nil, errors.New(i18n.T("zip 不包含 saves/ 目录"))
	}
	return plan, nil
}

func parseZipEntryName(name string) (top, rel string, isDir bool, err error) {
	if name == "" || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") {
		return "", "", false, errors.New(i18n.T("非法路径"))
	}
	isDir = strings.HasSuffix(name, "/")
	trimmed := strings.TrimSuffix(name, "/")
	if trimmed == "" {
		return "", "", false, errors.New(i18n.T("非法路径"))
	}
	parts := strings.Split(trimmed, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", "", false, errors.New(i18n.T("非法路径"))
		}
	}
	top = parts[0]
	if top != "saves" && top != "storage" {
		return "", "", false, errors.New(i18n.T("不支持的顶层目录"))
	}
	rel = strings.Join(parts[1:], "/")
	return top, rel, isDir, nil
}

// maxZipImportBytes bounds total uncompressed import size so a crafted
// archive cannot fill the disk (zip bomb) before failing.
const maxZipImportBytes = int64(16) << 30

func stageZipEntries(entries []zipImportEntry, savesStage, storageStage string) (int, int64, int, int64, error) {
	var savesFiles, storageFiles int
	var savesBytes, storageBytes int64
	var totalDeclared uint64
	for _, e := range entries {
		if e.isDir {
			continue
		}
		totalDeclared += e.file.UncompressedSize64
		if totalDeclared > uint64(maxZipImportBytes) {
			return 0, 0, 0, 0, fmt.Errorf(i18n.T("zip 解压后总大小超过上限（%d 字节）"), maxZipImportBytes)
		}
	}
	for _, e := range entries {
		base := savesStage
		if e.top == "storage" {
			base = storageStage
			if base == "" {
				return 0, 0, 0, 0, errors.New(i18n.T("缺少 storage 目标目录"))
			}
		}
		if e.isDir {
			if e.rel == "" {
				if err := os.MkdirAll(base, 0o755); err != nil {
					return 0, 0, 0, 0, err
				}
				continue
			}
			dst, err := safeJoinSlash(base, e.rel)
			if err != nil {
				return 0, 0, 0, 0, err
			}
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return 0, 0, 0, 0, err
			}
			continue
		}
		dst, err := safeJoinSlash(base, e.rel)
		if err != nil {
			return 0, 0, 0, 0, err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return 0, 0, 0, 0, err
		}
		in, err := e.file.Open()
		if err != nil {
			return 0, 0, 0, 0, fmt.Errorf(i18n.T("读取 zip 条目 %s 失败：%w"), e.file.Name, err)
		}
		out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			_ = in.Close()
			return 0, 0, 0, 0, err
		}
		n, copyErr := io.Copy(out, io.LimitReader(in, maxZipImportBytes+1))
		outErr := out.Close()
		inErr := in.Close()
		if copyErr != nil {
			return 0, 0, 0, 0, fmt.Errorf(i18n.T("解压 zip 条目 %s 失败：%w"), e.file.Name, copyErr)
		}
		if savesBytes+storageBytes+n > maxZipImportBytes {
			return 0, 0, 0, 0, fmt.Errorf(i18n.T("zip 解压后总大小超过上限（%d 字节）"), maxZipImportBytes)
		}
		if outErr != nil {
			return 0, 0, 0, 0, outErr
		}
		if inErr != nil {
			return 0, 0, 0, 0, inErr
		}
		if e.top == "storage" {
			storageFiles++
			storageBytes += n
		} else {
			savesFiles++
			savesBytes += n
		}
	}
	return savesFiles, savesBytes, storageFiles, storageBytes, nil
}

type importTarget struct {
	name        string
	target      string
	stage       string
	backup      string
	hadOriginal bool
	installed   bool
}

type importTx struct {
	targets        []*importTarget
	createdParents []string
}

func (tx *importTx) rollback() {
	for i := len(tx.targets) - 1; i >= 0; i-- {
		t := tx.targets[i]
		if t.installed {
			_ = os.RemoveAll(t.target)
			t.installed = false
		}
		if t.hadOriginal && t.backup != "" {
			_ = os.Rename(t.backup, t.target)
			t.hadOriginal = false
		}
	}
	tx.cleanup()
}

func (tx *importTx) cleanup() {
	for _, t := range tx.targets {
		if t.stage != "" {
			_ = os.RemoveAll(t.stage)
			t.stage = ""
		}
	}
	cleanupEmptyParents(tx.createdParents)
}

func cleanupEmptyParents(parents []string) {
	seen := map[string]bool{}
	var uniq []string
	for _, p := range parents {
		p = filepath.Clean(p)
		if p == "" || p == "." || seen[p] {
			continue
		}
		seen[p] = true
		uniq = append(uniq, p)
	}
	sort.Slice(uniq, func(i, j int) bool {
		return pathDepth(uniq[i]) > pathDepth(uniq[j])
	})
	for _, p := range uniq {
		_ = os.Remove(p)
	}
}

func pathDepth(p string) int {
	return strings.Count(filepath.Clean(p), string(filepath.Separator))
}

func ensureDir(dir string) ([]string, error) {
	dir = filepath.Clean(dir)
	if dir == "." || dir == "" {
		return nil, nil
	}
	var missing []string
	cur := dir
	for {
		fi, err := os.Stat(cur)
		if err == nil {
			if !fi.IsDir() {
				return missing, fmt.Errorf(i18n.T("%s 不是目录"), cur)
			}
			break
		}
		if !os.IsNotExist(err) {
			return missing, err
		}
		missing = append(missing, cur)
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	if len(missing) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return missing, err
	}
	return missing, nil
}

func uniqueBackupPath(target, stamp string) string {
	base := target + ".bak-" + stamp
	if _, err := os.Lstat(base); os.IsNotExist(err) {
		return base
	}
	for i := 2; ; i++ {
		p := fmt.Sprintf("%s-%d", base, i)
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			return p
		}
	}
}

func safeJoinSlash(base, rel string) (string, error) {
	if rel == "" || strings.ContainsAny(rel, "\\:\x00") {
		return "", errors.New(i18n.T("非法路径"))
	}
	cur := base
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return "", errors.New(i18n.T("非法路径"))
		}
		cur = filepath.Join(cur, part)
	}
	if !pathWithin(cur, base) || samePath(cur, base) {
		return "", errors.New(i18n.T("路径越界"))
	}
	return cur, nil
}

func safeJoinLocal(base, rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) || strings.ContainsRune(rel, '\x00') {
		return "", errors.New(i18n.T("非法路径"))
	}
	cur := base
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == "" || part == "." || part == ".." {
			return "", errors.New(i18n.T("非法路径"))
		}
		cur = filepath.Join(cur, part)
	}
	if !pathWithin(cur, base) || samePath(cur, base) {
		return "", errors.New(i18n.T("路径越界"))
	}
	return cur, nil
}

func pathWithin(child, parent string) bool {
	ac, err1 := filepath.Abs(child)
	ap, err2 := filepath.Abs(parent)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(ap, ac)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func pathsOverlap(a, b string) bool {
	return pathWithin(a, b) || pathWithin(b, a)
}
