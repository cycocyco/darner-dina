package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cycocyco/darner-dina/internal/i18n"
)

const (
	// ScreenshotDirVar overrides the screenshot folder, as in Darner's
	// screenshot.rs (a mode name or a custom folder).
	ScreenshotDirVar = "DARNER_SCREENSHOT_DIR"
	// AlbumThumbsDirName is the thumbnail cache folder under the launcher's
	// data directory (%LOCALAPPDATA%\darner-dina\album-thumbs).
	AlbumThumbsDirName = "album-thumbs"
	// AlbumThumbMaxSide is the longest side of a generated thumbnail.
	AlbumThumbMaxSide = 320
	// AlbumThumbJPEGQuality is the JPEG quality of cached thumbnails.
	AlbumThumbJPEGQuality = 82
	// AlbumThumbWorkers is the default number of background thumbnail
	// generators.
	AlbumThumbWorkers = 4
	// AlbumThumbCacheMaxBytes is the default size cap of the thumbnail
	// cache directory; older files are pruned when it is exceeded.
	AlbumThumbCacheMaxBytes int64 = 128 << 20
	// AlbumThumbExt is the cache file extension. PNG sources are encoded
	// as JPEG thumbnails too, with transparency flattened onto
	// AlbumThumbBackground, so thumbnails stay small.
	AlbumThumbExt = ".jpg"

	// AlbumSourcePhone is a phone photo: any JPG/JPEG in
	// <screenshots>/phone. The file name is not checked, so custom
	// screenshot naming templates keep working.
	AlbumSourcePhone = "phone"
	// AlbumSourcePhoto is a Photo Studio shot: any PNG in <screenshots>.
	// The file name is not checked, so custom screenshot naming
	// templates keep working.
	AlbumSourcePhoto = "photo"
)

// AlbumThumbBackground is the colour transparent source pixels are
// flattened onto before JPEG encoding, matching the album page's card
// background so transparent PNG shots do not show a white halo.
var AlbumThumbBackground = color.RGBA{R: 0x1f, G: 0x1f, B: 0x1f, A: 0xff}

// AlbumItem is one picture in the album.
type AlbumItem struct {
	Path    string
	Source  string // AlbumSourcePhone or AlbumSourcePhoto
	ModTime time.Time
}

// ScreenshotFolderFor mirrors Darner's screenshot.rs folder_for:
// empty/"darner" -> <home>/screenshots, "pictures" ->
// <profile>/Pictures/Darner, "captures" -> <profile>/Videos/Captures,
// anything else is a custom folder. It returns "" when the base folder is
// unknown (as folder_for returns None).
func ScreenshotFolderFor(setting, userProfile, home string) string {
	set := strings.TrimSpace(setting)
	switch set {
	case "", "darner", "default":
		home = strings.TrimSpace(home)
		if home == "" {
			return ""
		}
		return joinPath(home, "screenshots")
	case "pictures":
		userProfile = strings.TrimSpace(userProfile)
		if userProfile == "" {
			return ""
		}
		return joinPath(userProfile, "Pictures", "Darner")
	case "captures":
		userProfile = strings.TrimSpace(userProfile)
		if userProfile == "" {
			return ""
		}
		return joinPath(userProfile, "Videos", "Captures")
	default:
		return set
	}
}

// ScreenshotFolder locates the screenshot folder. DARNER_SCREENSHOT_DIR wins;
// otherwise settings.ini [picture] screenshot_folder is read; the default is
// "darner". paths.Home (from ResolvePaths) is reused, and USERPROFILE comes
// from env for "pictures"/"captures".
func ScreenshotFolder(paths Paths, env Env) string {
	if env == nil {
		env = paths.Env
	}
	if env == nil {
		env = SystemEnv()
	}
	if strings.TrimSpace(paths.Home) == "" {
		resolved := ResolvePaths(ResolveOptions{
			Env:            env,
			DarnerExe:      paths.DarnerExe,
			GameDir:        paths.GameDir,
			IndependentDir: paths.IndependentDir,
		})
		paths.Home = resolved.Home
		if paths.SettingsFile == "" {
			paths.SettingsFile = resolved.SettingsFile
		}
	}
	setting := ""
	if v := envPathValue(env, ScreenshotDirVar); v != "" {
		setting = v
	} else {
		setting = screenshotFolderSetting(paths.SettingsFile)
	}
	return ScreenshotFolderFor(setting, envPathValue(env, "USERPROFILE"), paths.Home)
}

// screenshotFolderSetting reads screenshot_folder from the [picture] section
// of settings.ini. A missing or unreadable file means the default.
func screenshotFolderSetting(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	f, err := LoadINIFile(path, KindSettings)
	if err != nil {
		return ""
	}
	section := ""
	value := ""
	for _, line := range f.Lines {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "[") {
			if end := strings.IndexByte(t, ']'); end > 0 {
				section = strings.TrimSpace(t[1:end])
			}
			continue
		}
		k, v, ok := parseEntry(line)
		if !ok || !strings.EqualFold(section, "picture") || !strings.EqualFold(k, "screenshot_folder") {
			continue
		}
		value = v
	}
	return strings.TrimSpace(value)
}

// AlbumSourceForName reports whether name is a phone photo or a Photo Studio
// shot and which source it belongs to, by extension only: JPG/JPEG is a
// phone photo, PNG is a Photo Studio shot. File names are not checked, so
// custom screenshot naming templates (and renamed files) still show up;
// ScanAlbum additionally requires each file to sit in its source's folder.
func AlbumSourceForName(name string) (string, bool) {
	lower := strings.ToLower(name)
	if strings.HasSuffix(lower, ".jpg") || strings.HasSuffix(lower, ".jpeg") {
		return AlbumSourcePhone, true
	}
	if strings.HasSuffix(lower, ".png") {
		return AlbumSourcePhoto, true
	}
	return "", false
}

// ScanAlbum lists every JPG/JPEG in <folder>/phone and every PNG in
// <folder> (root only, not recursive), newest first. A missing folder
// yields an empty slice and no error.
func ScanAlbum(folder string) ([]AlbumItem, error) {
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return nil, nil
	}
	var items []AlbumItem
	add := func(dir, wantSource string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		for _, entry := range entries {
			source, ok := AlbumSourceForName(entry.Name())
			if !ok || source != wantSource {
				continue
			}
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			items = append(items, AlbumItem{
				Path:    joinPath(dir, entry.Name()),
				Source:  source,
				ModTime: info.ModTime(),
			})
		}
		return nil
	}
	if err := add(folder, AlbumSourcePhoto); err != nil {
		return nil, err
	}
	if err := add(joinPath(folder, "phone"), AlbumSourcePhone); err != nil {
		return nil, err
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].ModTime.Equal(items[j].ModTime) {
			return items[i].ModTime.After(items[j].ModTime)
		}
		return items[i].Path < items[j].Path
	})
	return items, nil
}

// ListAlbum resolves the screenshot folder and scans it.
func ListAlbum(paths Paths, env Env) ([]AlbumItem, error) {
	return ScanAlbum(ScreenshotFolder(paths, env))
}

// ListAlbumWindow returns a page of album metadata: all items are scanned
// (metadata only, no image decoding or thumbnail generation), then
// [offset, offset+limit) is returned along with the total count. A limit
// <= 0 returns the rest of the list. ListAlbum remains the full-list
// contract; callers request thumbnails only for the entries they show,
// through AlbumThumbQueue.
func ListAlbumWindow(paths Paths, env Env, offset, limit int) ([]AlbumItem, int, error) {
	items, err := ListAlbum(paths, env)
	if err != nil {
		return nil, 0, err
	}
	total := len(items)
	if offset < 0 {
		offset = 0
	}
	if offset >= total {
		return nil, total, nil
	}
	end := total
	if limit > 0 && offset+limit < end {
		end = offset + limit
	}
	return items[offset:end], total, nil
}

// AlbumThumbDir returns <launcher data dir>/album-thumbs
// (<base>/darner-dina/album-thumbs).
func AlbumThumbDir(env Env, baseDir string) (string, error) {
	configPath, err := ConfigPath(env, baseDir)
	if err != nil {
		return "", err
	}
	return joinPath(dirPath(configPath), AlbumThumbsDirName), nil
}

// AlbumThumbKey returns the cache key for a source file: a SHA-256 of the
// source path and its modification time.
func AlbumThumbKey(source string, modTime time.Time) string {
	p := source
	if abs, err := filepath.Abs(source); err == nil {
		p = abs
	}
	h := sha256.New()
	h.Write([]byte(p))
	h.Write([]byte{0})
	h.Write([]byte(strconv.FormatInt(modTime.UnixNano(), 10)))
	return hex.EncodeToString(h.Sum(nil))
}

// AlbumThumbPath returns the cache file path for source's thumbnail.
func AlbumThumbPath(source string, modTime time.Time, cacheDir string) string {
	return joinPath(cacheDir, AlbumThumbKey(source, modTime)+AlbumThumbExt)
}

// AlbumThumbCached returns the cached thumbnail for source without
// generating it. A hit is a regular non-empty cache file whose key matches
// the source's current modification time.
func AlbumThumbCached(source, cacheDir string) (string, bool, error) {
	if strings.TrimSpace(source) == "" {
		return "", false, errors.New(i18n.T("源文件路径为空"))
	}
	if strings.TrimSpace(cacheDir) == "" {
		return "", false, errors.New(i18n.T("缩略图缓存目录为空"))
	}
	st, err := os.Stat(source)
	if err != nil {
		return "", false, fmt.Errorf(i18n.T("无法读取图片 %s：%w"), source, err)
	}
	if st.IsDir() {
		return "", false, fmt.Errorf(i18n.T("%s 是目录，不是图片"), source)
	}
	dest := AlbumThumbPath(source, st.ModTime(), cacheDir)
	if info, err := os.Stat(dest); err == nil && info.Mode().IsRegular() && info.Size() > 0 {
		return dest, true, nil
	}
	return dest, false, nil
}

// AlbumThumb returns the path of the cached thumbnail for source, generating
// it when absent or stale (the key changes with the source modification
// time). The thumbnail's longest side is AlbumThumbMaxSide and it is
// encoded as JPEG (quality AlbumThumbJPEGQuality), whatever the source
// format.
func AlbumThumb(source, cacheDir string) (string, error) {
	dest, hit, err := AlbumThumbCached(source, cacheDir)
	if err != nil {
		return "", err
	}
	if hit {
		return dest, nil
	}
	thumb, err := decodeAlbumImage(source)
	if err != nil {
		return "", err
	}
	thumb = renderAlbumThumb(thumb, AlbumThumbMaxSide)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: AlbumThumbJPEGQuality}); err != nil {
		return "", fmt.Errorf(i18n.T("编码缩略图失败：%w"), err)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return "", fmt.Errorf(i18n.T("创建缩略图缓存目录失败：%w"), err)
	}
	if err := atomicReplace(dest, buf.Bytes()); err != nil {
		return "", fmt.Errorf(i18n.T("写入缩略图失败：%w"), err)
	}
	return dest, nil
}

func decodeAlbumImage(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("无法读取图片 %s：%w"), path, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("无法解码图片 %s：%w"), path, err)
	}
	return img, nil
}

// renderAlbumThumb shrinks src so its longest side is at most maxSide,
// preserving aspect ratio, averaging the source pixels each destination
// pixel covers. Transparent pixels are flattened onto AlbumThumbBackground
// before averaging, so PNG sources encode cleanly as JPEG.
func renderAlbumThumb(src image.Image, maxSide int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return image.NewRGBA(image.Rect(0, 0, 1, 1))
	}
	dw, dh := sw, sh
	if maxSide > 0 && (sw > maxSide || sh > maxSide) {
		longest := sw
		if sh > longest {
			longest = sh
		}
		scale := float64(maxSide) / float64(longest)
		dw = int(float64(sw)*scale + 0.5)
		dh = int(float64(sh)*scale + 0.5)
		if dw < 1 {
			dw = 1
		}
		if dh < 1 {
			dh = 1
		}
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	// Work in the 16-bit range color.Color.RGBA returns.
	bgR := uint64(AlbumThumbBackground.R) * 0x101
	bgG := uint64(AlbumThumbBackground.G) * 0x101
	bgB := uint64(AlbumThumbBackground.B) * 0x101
	for y := 0; y < dh; y++ {
		y0 := y * sh / dh
		y1 := (y + 1) * sh / dh
		if y1 <= y0 {
			y1 = y0 + 1
		}
		if y1 > sh {
			y1 = sh
		}
		for x := 0; x < dw; x++ {
			x0 := x * sw / dw
			x1 := (x + 1) * sw / dw
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if x1 > sw {
				x1 = sw
			}
			var sr, sg, sb uint64
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					r, g, bl, a := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					// RGBA returns premultiplied 16-bit channels; composite
					// over the opaque background: out = src + bg*(1-a).
					inv := uint64(0xffff - a)
					sr += uint64(r) + bgR*inv/0xffff
					sg += uint64(g) + bgG*inv/0xffff
					sb += uint64(bl) + bgB*inv/0xffff
				}
			}
			n := uint64((x1 - x0) * (y1 - y0))
			i := dst.PixOffset(x, y)
			dst.Pix[i+0] = uint8((sr + n/2) / n >> 8)
			dst.Pix[i+1] = uint8((sg + n/2) / n >> 8)
			dst.Pix[i+2] = uint8((sb + n/2) / n >> 8)
			dst.Pix[i+3] = 0xff
		}
	}
	return dst
}

// PruneAlbumThumbs keeps the thumbnail cache under maxBytes by deleting the
// oldest cached thumbnails (by modification time) first. It removes both
// current .jpg entries and legacy .png entries. A maxBytes <= 0 disables
// pruning. It returns how many files were removed.
func PruneAlbumThumbs(cacheDir string, maxBytes int64) (int, error) {
	if strings.TrimSpace(cacheDir) == "" || maxBytes <= 0 {
		return 0, nil
	}
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}
	type cacheFile struct {
		path    string
		size    int64
		modTime time.Time
	}
	files := make([]cacheFile, 0, len(entries))
	var total int64
	for _, entry := range entries {
		name := entry.Name()
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, AlbumThumbExt) && !strings.HasSuffix(lower, ".png") {
			continue
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		files = append(files, cacheFile{
			path:    joinPath(cacheDir, name),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
		total += info.Size()
	}
	if total <= maxBytes {
		return 0, nil
	}
	sort.Slice(files, func(i, j int) bool {
		if !files[i].modTime.Equal(files[j].modTime) {
			return files[i].modTime.Before(files[j].modTime)
		}
		return files[i].path < files[j].path
	})
	removed := 0
	var errs []error
	for _, f := range files {
		if total <= maxBytes {
			break
		}
		if err := os.Remove(f.path); err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, err)
			}
			continue
		}
		total -= f.size
		removed++
	}
	return removed, errors.Join(errs...)
}

// AlbumThumbQueue generates thumbnails on a bounded background worker pool.
// Requests for the same source while one is queued or running share that
// work, cache hits are returned without decoding, and the cache directory
// is pruned to its byte cap as generations finish and when the queue
// drains.
type AlbumThumbQueue struct {
	cacheDir string
	workers  int
	maxBytes int64

	mu               sync.Mutex
	cond             *sync.Cond
	queue            []*albumThumbTask
	pending          map[string]*albumThumbTask
	active           int
	pruning          int
	closed           bool
	writesSincePrune int
	wg               sync.WaitGroup
}

type albumThumbTask struct {
	key     string
	source  string
	waiters []func(string, error)
}

// NewAlbumThumbQueue starts a thumbnail queue writing into cacheDir.
// workers <= 0 uses AlbumThumbWorkers; maxBytes <= 0 uses
// AlbumThumbCacheMaxBytes.
func NewAlbumThumbQueue(cacheDir string, workers int, maxBytes int64) *AlbumThumbQueue {
	if workers <= 0 {
		workers = AlbumThumbWorkers
	}
	if maxBytes <= 0 {
		maxBytes = AlbumThumbCacheMaxBytes
	}
	q := &AlbumThumbQueue{
		cacheDir: cacheDir,
		workers:  workers,
		maxBytes: maxBytes,
		pending:  map[string]*albumThumbTask{},
	}
	q.cond = sync.NewCond(&q.mu)
	if strings.TrimSpace(cacheDir) != "" {
		_, _ = PruneAlbumThumbs(cacheDir, maxBytes)
	}
	q.wg.Add(workers)
	for i := 0; i < workers; i++ {
		go q.worker()
	}
	return q
}

func albumThumbSourceKey(source string) string {
	if abs, err := filepath.Abs(source); err == nil {
		return abs
	}
	return source
}

// Request asks for source's thumbnail. On a cache hit done is called before
// Request returns (and Request reports true); otherwise the task is queued
// and done runs on a worker goroutine once the thumbnail is ready. A nil
// done is allowed. Repeated requests for a source still in flight attach to
// the same task. Request reports whether done was already called when it
// returned.
func (q *AlbumThumbQueue) Request(source string, done func(string, error)) bool {
	if q == nil {
		if done != nil {
			done("", errors.New(i18n.T("缩略图队列为空")))
		}
		return true
	}
	path, hit, err := AlbumThumbCached(source, q.cacheDir)
	if err != nil {
		if done != nil {
			done("", err)
		}
		return true
	}
	if hit {
		if done != nil {
			done(path, nil)
		}
		return true
	}
	key := albumThumbSourceKey(source)
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		if done != nil {
			done("", errors.New(i18n.T("缩略图队列已关闭")))
		}
		return true
	}
	if task := q.pending[key]; task != nil {
		if done != nil {
			task.waiters = append(task.waiters, done)
		}
		q.mu.Unlock()
		return false
	}
	task := &albumThumbTask{key: key, source: source}
	if done != nil {
		task.waiters = append(task.waiters, done)
	}
	q.pending[key] = task
	q.queue = append(q.queue, task)
	q.cond.Signal()
	q.mu.Unlock()
	return false
}

// Wait blocks until all queued and running tasks finish and any pruning
// they triggered is done.
func (q *AlbumThumbQueue) Wait() {
	if q == nil {
		return
	}
	q.mu.Lock()
	for len(q.queue) > 0 || q.active > 0 || q.pruning > 0 {
		q.cond.Wait()
	}
	q.mu.Unlock()
}

// Close stops the queue after its running and queued tasks finish and waits
// for the workers to exit.
func (q *AlbumThumbQueue) Close() {
	if q == nil {
		return
	}
	q.mu.Lock()
	if !q.closed {
		q.closed = true
		q.cond.Broadcast()
	}
	q.mu.Unlock()
	q.wg.Wait()
}

func (q *AlbumThumbQueue) worker() {
	defer q.wg.Done()
	for {
		q.mu.Lock()
		for len(q.queue) == 0 && !q.closed {
			q.cond.Wait()
		}
		if len(q.queue) == 0 {
			q.mu.Unlock()
			return
		}
		task := q.queue[0]
		q.queue = q.queue[1:]
		q.active++
		q.mu.Unlock()

		path, err := AlbumThumb(task.source, q.cacheDir)

		q.mu.Lock()
		delete(q.pending, task.key)
		q.active--
		waiters := task.waiters
		needPrune := false
		if err == nil {
			q.writesSincePrune++
			if q.writesSincePrune >= 16 || (len(q.queue) == 0 && q.active == 0) {
				q.writesSincePrune = 0
				needPrune = true
			}
		}
		if needPrune {
			q.pruning++
		}
		q.cond.Broadcast()
		q.mu.Unlock()

		for _, done := range waiters {
			done(path, err)
		}
		if needPrune {
			_, _ = PruneAlbumThumbs(q.cacheDir, q.maxBytes)
			q.mu.Lock()
			q.pruning--
			q.cond.Broadcast()
			q.mu.Unlock()
		}
	}
}

// DeleteAlbumImage sends an album picture to the recycle bin using the same
// implementation as mod deletion.
func DeleteAlbumImage(path string) error {
	return DeleteModToRecycleBin(path)
}

// AlbumImagePNG decodes path and re-encodes it as PNG bytes.
func AlbumImagePNG(path string) ([]byte, error) {
	img, err := decodeAlbumImage(path)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf(i18n.T("编码图片失败：%w"), err)
	}
	return buf.Bytes(), nil
}

// ClipboardImageWriter puts PNG bytes on the system clipboard. The UI wires
// this to MyGo's clipboard (mygo.Clipboard.Write with transfer.PNG); core
// stays free of a MyGo dependency so its tests run without the app loop.
type ClipboardImageWriter func(pngBytes []byte) error

// CopyAlbumImageToClipboard decodes path to PNG and passes it to write.
func CopyAlbumImageToClipboard(path string, write ClipboardImageWriter) error {
	if write == nil {
		return errors.New(i18n.T("剪贴板写入器为空"))
	}
	data, err := AlbumImagePNG(path)
	if err != nil {
		return err
	}
	return write(data)
}
