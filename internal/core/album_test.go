package core

import (
	"bytes"
	"fmt"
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
)

func TestScreenshotFolderForValues(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	profile := filepath.Join(t.TempDir(), "user")

	cases := []struct {
		setting string
		want    string
	}{
		{"", filepath.Join(home, "screenshots")},
		{"darner", filepath.Join(home, "screenshots")},
		{" darner ", filepath.Join(home, "screenshots")},
		{"default", filepath.Join(home, "screenshots")},
		{"pictures", filepath.Join(profile, "Pictures", "Darner")},
		{"captures", filepath.Join(profile, "Videos", "Captures")},
		{`D:\My Shots`, `D:\My Shots`},
	}
	for _, tc := range cases {
		if got := ScreenshotFolderFor(tc.setting, profile, home); got != tc.want {
			t.Errorf("ScreenshotFolderFor(%q) = %q, want %q", tc.setting, got, tc.want)
		}
	}
	// Windows-style bases keep backslashes when tested on Linux.
	if got := ScreenshotFolderFor("darner", `C:\Users\u`, `C:\Users\u\AppData\Local\darner`); got != `C:\Users\u\AppData\Local\darner\screenshots` {
		t.Errorf("Windows darner folder = %q", got)
	}
	if got := ScreenshotFolderFor("pictures", `C:\Users\u`, ""); got != `C:\Users\u\Pictures\Darner` {
		t.Errorf("Windows pictures folder = %q", got)
	}
	if got := ScreenshotFolderFor("captures", `C:\Users\u`, ""); got != `C:\Users\u\Videos\Captures` {
		t.Errorf("Windows captures folder = %q", got)
	}
	// Missing bases yield no folder, matching folder_for returning None.
	if got := ScreenshotFolderFor("darner", profile, ""); got != "" {
		t.Errorf("darner without home = %q, want empty", got)
	}
	if got := ScreenshotFolderFor("pictures", "", home); got != "" {
		t.Errorf("pictures without profile = %q, want empty", got)
	}
}

func TestScreenshotFolderEnvAndSettings(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "Local")
	profile := filepath.Join(tmp, "User")
	settings := filepath.Join(tmp, "data", "settings.ini")
	env := Env{"LOCALAPPDATA": local, "USERPROFILE": profile}
	paths := Paths{
		Env:          env,
		Home:         filepath.Join(local, "darner"),
		SettingsFile: settings,
	}

	// No settings file: default darner folder.
	if got, want := ScreenshotFolder(paths, env), filepath.Join(local, "darner", "screenshots"); got != want {
		t.Errorf("default = %q, want %q", got, want)
	}
	// Settings values.
	writeFile(t, settings, "[picture]\nscreenshot_folder = pictures\n")
	if got, want := ScreenshotFolder(paths, env), filepath.Join(profile, "Pictures", "Darner"); got != want {
		t.Errorf("pictures setting = %q, want %q", got, want)
	}
	writeFile(t, settings, "[picture]\nscreenshot_folder = captures\n")
	if got, want := ScreenshotFolder(paths, env), filepath.Join(profile, "Videos", "Captures"); got != want {
		t.Errorf("captures setting = %q, want %q", got, want)
	}
	// A key in another section does not count.
	writeFile(t, settings, "[other]\nscreenshot_folder = captures\n[picture]\n")
	if got, want := ScreenshotFolder(paths, env), filepath.Join(local, "darner", "screenshots"); got != want {
		t.Errorf("other section = %q, want %q", got, want)
	}
	// A custom path in settings is used as-is.
	custom := filepath.Join(tmp, "custom shots")
	writeFile(t, settings, "[picture]\nscreenshot_folder = "+custom+"\n")
	if got := ScreenshotFolder(paths, env); got != custom {
		t.Errorf("custom setting = %q, want %q", got, custom)
	}
	// DARNER_SCREENSHOT_DIR wins over settings, including custom folders.
	env[ScreenshotDirVar] = filepath.Join(tmp, "env shots")
	if got := ScreenshotFolder(paths, env); got != env[ScreenshotDirVar] {
		t.Errorf("env custom = %q, want %q", got, env[ScreenshotDirVar])
	}
	env[ScreenshotDirVar] = "darner"
	if got, want := ScreenshotFolder(paths, env), filepath.Join(local, "darner", "screenshots"); got != want {
		t.Errorf("env darner = %q, want %q", got, want)
	}
	// An empty env value is ignored.
	env[ScreenshotDirVar] = "   "
	if got := ScreenshotFolder(paths, env); got != custom {
		t.Errorf("blank env = %q, want setting %q", got, custom)
	}
}

func TestScreenshotFolderReusesResolvedHome(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "Local")
	env := Env{"LOCALAPPDATA": local, "USERPROFILE": filepath.Join(tmp, "User")}
	paths := ResolvePaths(ResolveOptions{Env: env})
	if got, want := ScreenshotFolder(paths, env), filepath.Join(local, "darner", "screenshots"); got != want {
		t.Errorf("resolved home folder = %q, want %q", got, want)
	}
	// A Paths with no home falls back to the same resolution.
	if got, want := ScreenshotFolder(Paths{}, env), filepath.Join(local, "darner", "screenshots"); got != want {
		t.Errorf("fallback home folder = %q, want %q", got, want)
	}
}

func TestAlbumSourceForName(t *testing.T) {
	cases := []struct {
		name   string
		source string
		ok     bool
	}{
		{"Phone_2026-01-02_03-04-05_GA1.jpg", AlbumSourcePhone, true},
		{"Phone_.jpg", AlbumSourcePhone, true},
		{"phone_1.JPG", AlbumSourcePhone, true},
		{"IMG_0001.jpeg", AlbumSourcePhone, true},
		{"IMG_0002.JPEG", AlbumSourcePhone, true},
		{"Darner_2026-01-02_03-04-05.png", AlbumSourcePhoto, true},
		{"Darner_.png", AlbumSourcePhoto, true},
		{"Beach 2026-12-29 0001.png", AlbumSourcePhoto, true},
		{"random.PNG", AlbumSourcePhoto, true},
		// Names are not checked; extension alone decides the source.
		{"Phone_1.png", AlbumSourcePhoto, true},
		{"Darner_1.jpg", AlbumSourcePhone, true},
		{"Photo_1.jpg", AlbumSourcePhone, true},
		{"Other.jpg", AlbumSourcePhone, true},
		{"Phone_1.jpg.part", "", false},
		{"notes.txt", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		source, ok := AlbumSourceForName(tc.name)
		if source != tc.source || ok != tc.ok {
			t.Errorf("AlbumSourceForName(%q) = (%q, %v), want (%q, %v)", tc.name, source, ok, tc.source, tc.ok)
		}
	}
}

func TestScanAlbumNamingAndSorting(t *testing.T) {
	root := t.TempDir()
	phoneDir := filepath.Join(root, "phone")
	deepDir := filepath.Join(phoneDir, "sub")
	mkdir(t, phoneDir)
	mkdir(t, deepDir)
	mkdir(t, filepath.Join(root, "nested"))

	base := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	add := func(rel string, age time.Duration) {
		p := filepath.Join(root, rel)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := base.Add(-age)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	add("Darner_old.png", 4*time.Hour)
	add("Darner_new.png", 1*time.Hour)
	// Custom naming templates and renamed files still show up.
	add("Beach 2026-12-29 0001.png", 30*time.Minute)
	add("random.png", 5*time.Hour)
	add("phone/Phone_mid.jpg", 2*time.Hour)
	add("phone/Phone_new.jpg", 0)
	add("phone/IMG_0001.jpeg", 3*time.Hour)
	add("phone/holiday.JPG", 90*time.Minute)
	// Not album items: JPG/JPEG outside phone, PNG inside phone, or nested.
	add("Phone_root.jpg", 0)
	add("Darner_photo.jpg", 0)
	add("phone/Darner_in_phone.png", 0)
	add("phone/sub/Phone_deep.jpg", 0)
	add("nested/Darner_deep.png", 0)

	items, err := ScanAlbum(root)
	if err != nil {
		t.Fatalf("ScanAlbum: %v", err)
	}
	want := []struct {
		name   string
		source string
	}{
		{"Phone_new.jpg", AlbumSourcePhone},
		{"Beach 2026-12-29 0001.png", AlbumSourcePhoto},
		{"Darner_new.png", AlbumSourcePhoto},
		{"holiday.JPG", AlbumSourcePhone},
		{"Phone_mid.jpg", AlbumSourcePhone},
		{"IMG_0001.jpeg", AlbumSourcePhone},
		{"Darner_old.png", AlbumSourcePhoto},
		{"random.png", AlbumSourcePhoto},
	}
	if len(items) != len(want) {
		t.Fatalf("ScanAlbum returned %d items: %+v", len(items), items)
	}
	for i, w := range want {
		if filepath.Base(items[i].Path) != w.name || items[i].Source != w.source {
			t.Errorf("item[%d] = (%q, %q), want (%q, %q)", i, items[i].Path, items[i].Source, w.name, w.source)
		}
		if items[i].ModTime.IsZero() {
			t.Errorf("item[%d] has zero mod time", i)
		}
	}
	for i := 1; i < len(items); i++ {
		if items[i].ModTime.After(items[i-1].ModTime) {
			t.Errorf("items not newest-first: %v after %v", items[i].ModTime, items[i-1].ModTime)
		}
	}

	// Missing folder and missing phone folder are empty, not errors.
	if got, err := ScanAlbum(filepath.Join(root, "does-not-exist")); err != nil || len(got) != 0 {
		t.Errorf("missing folder = (%v, %v), want empty", got, err)
	}
	onlyRoot := t.TempDir()
	addRoot := filepath.Join(onlyRoot, "Darner_1.png")
	if err := os.WriteFile(addRoot, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := ScanAlbum(onlyRoot); err != nil || len(got) != 1 || got[0].Source != AlbumSourcePhoto {
		t.Errorf("root-only folder = (%+v, %v), want one photo", got, err)
	}
	if got, err := ListAlbum(Paths{Home: root}, Env{}); err != nil || len(got) != 0 {
		// The default folder is <root>/screenshots, which does not exist.
		t.Errorf("ListAlbum missing screenshots = (%+v, %v), want empty", got, err)
	}
}

func TestListAlbumWindow(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 5; i++ {
		p := filepath.Join(root, fmt.Sprintf("Darner_%d.png", i))
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := time.Now().Add(-time.Duration(i) * time.Minute)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	env := Env{ScreenshotDirVar: root}
	all, err := ListAlbum(Paths{}, env)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 5 {
		t.Fatalf("ListAlbum = %d items, want 5", len(all))
	}
	page, total, err := ListAlbumWindow(Paths{}, env, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if total != 5 || len(page) != 2 || page[0].Path != all[1].Path || page[1].Path != all[2].Path {
		t.Errorf("ListAlbumWindow(1,2) = (%d items, total %d), want items 1..2 of 5", len(page), total)
	}
	rest, total, err := ListAlbumWindow(Paths{}, env, 3, 0)
	if err != nil || total != 5 || len(rest) != 2 || rest[0].Path != all[3].Path {
		t.Errorf("ListAlbumWindow(3,0) = (%d items, total %d, %v), want 2 items from 3", len(rest), total, err)
	}
	past, total, err := ListAlbumWindow(Paths{}, env, 10, 2)
	if err != nil || total != 5 || len(past) != 0 {
		t.Errorf("ListAlbumWindow past end = (%d items, total %d, %v), want empty", len(past), total, err)
	}
}

func makeTestImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 128, A: 255})
		}
	}
	return img
}

func TestAlbumThumbDir(t *testing.T) {
	tmp := t.TempDir()
	env := Env{"LOCALAPPDATA": tmp}
	got, err := AlbumThumbDir(env, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(tmp, "darner-dina", "album-thumbs"); got != want {
		t.Errorf("AlbumThumbDir = %q, want %q", got, want)
	}
	base := filepath.Join(tmp, "custom-base")
	got, err = AlbumThumbDir(env, base)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(base, "darner-dina", "album-thumbs"); got != want {
		t.Errorf("AlbumThumbDir custom base = %q, want %q", got, want)
	}
}

func TestAlbumThumbCacheHitAndScale(t *testing.T) {
	tmp := t.TempDir()
	cacheDir := filepath.Join(tmp, "album-thumbs")
	src := filepath.Join(tmp, "Darner_big.png")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, makeTestImage(800, 600)); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	thumb, err := AlbumThumb(src, cacheDir)
	if err != nil {
		t.Fatalf("AlbumThumb: %v", err)
	}
	thumbInfo := mustStat(t, thumb)
	if filepath.Dir(thumb) != cacheDir {
		t.Errorf("thumbnail dir = %q, want %q", filepath.Dir(thumb), cacheDir)
	}
	if wantName := AlbumThumbKey(src, mustStat(t, src).ModTime()) + AlbumThumbExt; filepath.Base(thumb) != wantName {
		t.Errorf("thumbnail name = %q, want %q", filepath.Base(thumb), wantName)
	}
	thumbBytes, err := os.ReadFile(thumb)
	if err != nil {
		t.Fatal(err)
	}
	if _, format, err := image.Decode(bytes.NewReader(thumbBytes)); err != nil || format != "jpeg" {
		t.Errorf("thumbnail format = (%q, %v), want jpeg", format, err)
	}
	thumbImg, err := decodeAlbumImage(thumb)
	if err != nil {
		t.Fatalf("decode thumbnail: %v", err)
	}
	b := thumbImg.Bounds()
	if b.Dx() != 320 || b.Dy() != 240 {
		t.Errorf("thumbnail bounds = %dx%d, want 320x240", b.Dx(), b.Dy())
	}

	// Cache hit: source is replaced with unreadable bytes but keeps the same
	// modification time, so AlbumThumb returns the cached file without decoding.
	srcInfo := mustStat(t, src)
	if err := os.WriteFile(src, []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(src, srcInfo.ModTime(), srcInfo.ModTime()); err != nil {
		t.Fatal(err)
	}
	thumbAgain, err := AlbumThumb(src, cacheDir)
	if err != nil {
		t.Fatalf("cache hit tried to decode source: %v", err)
	}
	if thumbAgain != thumb {
		t.Errorf("cache hit path = %q, want %q", thumbAgain, thumb)
	}
	if st := mustStat(t, thumb); !st.ModTime().Equal(thumbInfo.ModTime()) || st.Size() != thumbInfo.Size() {
		t.Errorf("cached thumbnail changed on hit: %+v", st)
	}

	// A changed source modification time gives a new key and regenerates.
	if err := os.WriteFile(src, []byte("still not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	newTime := srcInfo.ModTime().Add(2 * time.Second)
	if err := os.Chtimes(src, newTime, newTime); err != nil {
		t.Fatal(err)
	}
	if _, err := AlbumThumb(src, cacheDir); err == nil {
		t.Error("stale cache with changed mtime should regenerate and fail on invalid source")
	}
	// Valid JPEG source (portrait) decodes and scales too.
	jpgSrc := filepath.Join(tmp, "Phone_tall.jpg")
	jf, err := os.Create(jpgSrc)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(jf, makeTestImage(400, 800), nil); err != nil {
		jf.Close()
		t.Fatal(err)
	}
	if err := jf.Close(); err != nil {
		t.Fatal(err)
	}
	jpgThumb, err := AlbumThumb(jpgSrc, cacheDir)
	if err != nil {
		t.Fatalf("AlbumThumb JPEG: %v", err)
	}
	jt, err := decodeAlbumImage(jpgThumb)
	if err != nil {
		t.Fatal(err)
	}
	if b := jt.Bounds(); b.Dx() != 160 || b.Dy() != 320 {
		t.Errorf("JPEG thumbnail bounds = %dx%d, want 160x320", b.Dx(), b.Dy())
	}
}

func TestAlbumThumbTransparentPNGIsFlattenedToJPEG(t *testing.T) {
	tmp := t.TempDir()
	cacheDir := filepath.Join(tmp, "album-thumbs")
	src := filepath.Join(tmp, "Darner_alpha.png")
	img := image.NewNRGBA(image.Rect(0, 0, 400, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 400; x++ {
			if x >= 200 {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
			}
		}
	}
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	thumb, err := AlbumThumb(src, cacheDir)
	if err != nil {
		t.Fatalf("AlbumThumb: %v", err)
	}
	if filepath.Ext(thumb) != AlbumThumbExt {
		t.Fatalf("thumbnail extension = %q, want %q", filepath.Ext(thumb), AlbumThumbExt)
	}
	got, err := decodeAlbumImage(thumb)
	if err != nil {
		t.Fatal(err)
	}
	if b := got.Bounds(); b.Dx() != 320 || b.Dy() != 320 {
		t.Fatalf("thumbnail bounds = %dx%d, want 320x320", b.Dx(), b.Dy())
	}
	// Transparent left side flattens onto AlbumThumbBackground, opaque red
	// right side stays red (JPEG loss is small).
	r, g, b, _ := got.At(10, 10).RGBA()
	bg := AlbumThumbBackground
	near := func(v uint32, want uint8) bool {
		got := int(v >> 8)
		diff := got - int(want)
		if diff < 0 {
			diff = -diff
		}
		return diff <= 12
	}
	if !near(r, bg.R) || !near(g, bg.G) || !near(b, bg.B) {
		t.Errorf("transparent pixel = (%d,%d,%d), want near background (%d,%d,%d)",
			r>>8, g>>8, b>>8, bg.R, bg.G, bg.B)
	}
	r, g, b, _ = got.At(300, 10).RGBA()
	if !near(r, 255) || !near(g, 0) || !near(b, 0) {
		t.Errorf("opaque pixel = (%d,%d,%d), want near red", r>>8, g>>8, b>>8)
	}
}

func TestPruneAlbumThumbsOldestFirst(t *testing.T) {
	cacheDir := t.TempDir()
	now := time.Now()
	write := func(name string, size int, age time.Duration) string {
		p := filepath.Join(cacheDir, name)
		if err := os.WriteFile(p, bytes.Repeat([]byte("x"), size), 0o644); err != nil {
			t.Fatal(err)
		}
		mt := now.Add(-age)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
		return p
	}
	oldest := write("oldest"+AlbumThumbExt, 100, 3*time.Hour)
	middle := write("middle"+AlbumThumbExt, 100, 2*time.Hour)
	newest := write("newest"+AlbumThumbExt, 100, time.Hour)
	legacy := write("legacy.png", 100, 4*time.Hour)
	// Unrelated and temporary files are left alone.
	other := write("keep.txt", 1000, 10*time.Hour)
	tmp := write(".darner-dina-1.tmp", 1000, 10*time.Hour)

	removed, err := PruneAlbumThumbs(cacheDir, 250)
	if err != nil {
		t.Fatal(err)
	}
	if removed != 2 {
		t.Fatalf("removed = %d, want 2 (legacy and oldest)", removed)
	}
	for _, gone := range []string{legacy, oldest} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s should have been pruned", gone)
		}
	}
	for _, kept := range []string{middle, newest, other, tmp} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("%s should remain: %v", kept, err)
		}
	}
}

func writeTestJPEG(t *testing.T, path string, w, h int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, makeTestImage(w, h), &jpeg.Options{Quality: 80}); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAlbumThumbQueueLazyDedupeAndCacheHit(t *testing.T) {
	tmp := t.TempDir()
	cacheDir := filepath.Join(tmp, "album-thumbs")
	paths := make([]string, 5)
	for i := range paths {
		paths[i] = filepath.Join(tmp, fmt.Sprintf("Phone_%d.jpg", i))
		writeTestJPEG(t, paths[i], 200, 150)
	}
	q := NewAlbumThumbQueue(cacheDir, 2, AlbumThumbCacheMaxBytes)
	defer q.Close()

	// Request only two sources; nothing is generated for the others.
	var mu sync.Mutex
	got := map[string]int{}
	results := make(chan error, 4)
	done := func(path string, err error) {
		if err == nil {
			mu.Lock()
			got[filepath.Base(path)]++
			mu.Unlock()
		}
		results <- err
	}
	q.Request(paths[0], done)
	q.Request(paths[0], done) // duplicate shares the queued task
	q.Request(paths[1], done)
	for i := 0; i < 3; i++ {
		if err := <-results; err != nil {
			t.Fatalf("queue request failed: %v", err)
		}
	}
	q.Wait()
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("cache files = %d, want 2 (only requested sources)", len(entries))
	}
	mu.Lock()
	if got[filepath.Base(AlbumThumbPath(paths[0], mustStat(t, paths[0]).ModTime(), cacheDir))] != 2 {
		t.Errorf("duplicate requests did not share one result: %v", got)
	}
	mu.Unlock()

	// Cache hit: done runs before Request returns.
	called := false
	sync := q.Request(paths[0], func(string, error) { called = true })
	if !sync || !called {
		t.Errorf("cache hit Request = (sync=%v, called=%v), want (true, true)", sync, called)
	}
}

func TestAlbumThumbQueuePrunesToMaxBytes(t *testing.T) {
	tmp := t.TempDir()
	cacheDir := filepath.Join(tmp, "album-thumbs")
	const maxBytes = 1024
	q := NewAlbumThumbQueue(cacheDir, 2, maxBytes)
	defer q.Close()
	results := make(chan error, 3)
	for i := 0; i < 3; i++ {
		p := filepath.Join(tmp, fmt.Sprintf("Phone_%d.jpg", i))
		writeTestJPEG(t, p, 320, 240)
		q.Request(p, func(_ string, err error) { results <- err })
	}
	for i := 0; i < 3; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	q.Wait()
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		total += info.Size()
	}
	if total > maxBytes {
		t.Errorf("cache size after queue drain = %d bytes, want <= %d", total, maxBytes)
	}
}

func TestAlbumPerformance500Images(t *testing.T) {
	root := t.TempDir()
	phoneDir := filepath.Join(root, "phone")
	mkdir(t, phoneDir)
	img := makeTestImage(640, 480)
	var jpgBuf, pngBuf bytes.Buffer
	if err := jpeg.Encode(&jpgBuf, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	base := time.Now()
	for i := 0; i < 500; i++ {
		var p string
		data := jpgBuf.Bytes()
		if i%2 == 0 {
			p = filepath.Join(phoneDir, fmt.Sprintf("Phone_%04d.jpg", i))
		} else {
			p = filepath.Join(root, fmt.Sprintf("Darner_%04d.png", i))
			data = pngBuf.Bytes()
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
		mt := base.Add(-time.Duration(i) * time.Second)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}

	start := time.Now()
	items, err := ScanAlbum(root)
	scanDur := time.Since(start)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 500 {
		t.Fatalf("scan found %d items, want 500", len(items))
	}

	cacheDir := filepath.Join(t.TempDir(), "album-thumbs")
	q := NewAlbumThumbQueue(cacheDir, AlbumThumbWorkers, AlbumThumbCacheMaxBytes)
	defer q.Close()
	const firstScreen = 16
	results := make(chan error, firstScreen)
	firstStart := time.Now()
	for _, it := range items[:firstScreen] {
		it := it
		q.Request(it.Path, func(_ string, err error) { results <- err })
	}
	for i := 0; i < firstScreen; i++ {
		if err := <-results; err != nil {
			t.Fatalf("first-screen thumbnail: %v", err)
		}
	}
	firstDur := time.Since(firstStart)
	q.Wait()
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	generated := 0
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), AlbumThumbExt) {
			generated++
		}
	}
	if generated != firstScreen {
		t.Fatalf("generated %d thumbnails, want only the %d first-screen ones", generated, firstScreen)
	}
	hitStart := time.Now()
	for _, it := range items[:firstScreen] {
		if !q.Request(it.Path, nil) {
			t.Errorf("expected synchronous cache hit for %s", it.Path)
		}
	}
	hitDur := time.Since(hitStart)
	t.Logf("500 images: scan=%v, first-screen %d thumbs=%v, %d cache hits=%v",
		scanDur, firstScreen, firstDur, firstScreen, hitDur)
	if scanDur > 500*time.Millisecond {
		t.Errorf("scan of 500 images took %v, want milliseconds (<500ms)", scanDur)
	}
	if firstDur > 10*time.Second {
		t.Errorf("first-screen thumbnails took %v, too slow", firstDur)
	}
}

func mustStat(t *testing.T, path string) os.FileInfo {
	t.Helper()
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestCopyAlbumImageToClipboard(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "Darner_copy.png")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, makeTestImage(20, 10)); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	var got []byte
	if err := CopyAlbumImageToClipboard(src, func(b []byte) error {
		got = append([]byte(nil), b...)
		return nil
	}); err != nil {
		t.Fatalf("CopyAlbumImageToClipboard: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("clipboard writer received no bytes")
	}
	if _, err := png.Decode(bytes.NewReader(got)); err != nil {
		t.Fatalf("clipboard bytes are not PNG: %v", err)
	}
	if err := CopyAlbumImageToClipboard(src, nil); err == nil {
		t.Error("nil writer should fail")
	}
}
