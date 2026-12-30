package ui

import (
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/cycocyco/darner-dina/assets"
	"github.com/cycocyco/darner-dina/internal/core"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	mgo "github.com/egoist/mygo/ui"
)

// Album page: phone photos and Photo Studio shots in one grid. The header
// is a single line, "All your memories", then a native segmented control
// （全部 / 手机 / 摄影）, then the grid. Cells are uniform, images are shown
// whole (Contain, never cropped), no info line, newest first.
//
// Data comes from the core album backend: core.ListAlbum for scanning,
// core.AlbumThumb for the thumbnail cache, core.DeleteAlbumImage for the
// recycle bin, core.CopyAlbumImageToClipboard for copy-as-PNG.
const (
	albumTabAll = iota
	albumTabPhone
	albumTabPhoto
)

const (
	albumSortByDate = iota // grouped: today / this week / earlier
	albumSortAll           // flat, newest first
)

// albumSortAllKey persists the flat ("全部") sort choice in the launcher
// config. core.LauncherConfig has no album field, so the choice rides in
// CollapsedCards as a sentinel key: it is never a real card key, and the
// fold toggle rebuilds that list from the same map, so it survives.
const albumSortAllKey = "album-sort-all"

// Thumbnail zoom levels, as grid column counts: fewer columns means
// bigger thumbnails. The default (4) needs no persisted key; other
// levels ride in CollapsedCards as sentinel keys, like the sort choice.
var albumZoomCols = []int{6, 5, 4, 3}

const albumZoomDefault = 2 // 4 columns

func albumZoomKey(cols int) string { return "album-zoom-" + strconv.Itoa(cols) }

func albumZoomFromKeys(keys map[string]bool) int {
	for i, cols := range albumZoomCols {
		if keys[albumZoomKey(cols)] {
			return i
		}
	}
	return albumZoomDefault
}

var albumTitleOnce sync.Once
var albumTitleBm *mgo.Bitmap

var albumGlowOnce sync.Once
var albumGlowBm *mgo.Bitmap

var albumDividerOnce sync.Once
var albumDividerBm *mgo.Bitmap

// albumDividerBitmap decodes the group-title divider line once.
func albumDividerBitmap() *mgo.Bitmap {
	albumDividerOnce.Do(func() {
		bm, err := mgo.DecodeBitmap(assets.AlbumDividerPNG())
		if err != nil {
			log.Printf("decode album divider: %v", err)
			return
		}
		albumDividerBm = bm
	})
	return albumDividerBm
}

// albumGlowBitmap decodes the sunset glow backdrop once.
func albumGlowBitmap() *mgo.Bitmap {
	albumGlowOnce.Do(func() {
		bm, err := mgo.DecodeBitmap(assets.AlbumGlowPNG())
		if err != nil {
			log.Printf("decode album glow: %v", err)
			return
		}
		albumGlowBm = bm
	})
	return albumGlowBm
}

// albumTitleBitmap decodes the script header image once.
func albumTitleBitmap() *mgo.Bitmap {
	albumTitleOnce.Do(func() {
		bm, err := mgo.DecodeBitmap(assets.AlbumTitlePNG())
		if err != nil {
			log.Printf("decode album title: %v", err)
			return
		}
		albumTitleBm = bm
	})
	return albumTitleBm
}

type albumItem struct {
	core.AlbumItem
}

// albumThumbStore keeps the decoded thumbnails of the cells near the
// viewport in an LRU bounded by count, so scrolling through hundreds of
// photos does not keep every bitmap in memory. The files themselves live
// in the bounded on-disk cache (core.AlbumThumbCacheMaxBytes).
const albumBitmapCacheMax = 128

type albumThumbStore struct {
	bitmaps map[string]*mgo.Bitmap
	order   []string // oldest first
	max     int
	pending map[string]bool
	failed  map[string]bool
}

func newAlbumThumbStore() *albumThumbStore {
	return &albumThumbStore{
		bitmaps: map[string]*mgo.Bitmap{},
		max:     albumBitmapCacheMax,
		pending: map[string]bool{},
		failed:  map[string]bool{},
	}
}

func (s *albumThumbStore) touch(key string) {
	for i, k := range s.order {
		if k == key {
			copy(s.order[i:], s.order[i+1:])
			s.order[len(s.order)-1] = key
			return
		}
	}
	s.order = append(s.order, key)
}

func (s *albumThumbStore) get(key string) *mgo.Bitmap {
	bm := s.bitmaps[key]
	if bm != nil {
		s.touch(key)
	}
	return bm
}

func (s *albumThumbStore) put(key string, bm *mgo.Bitmap) {
	if _, ok := s.bitmaps[key]; ok {
		s.touch(key)
	} else {
		s.order = append(s.order, key)
	}
	s.bitmaps[key] = bm
	delete(s.pending, key)
	delete(s.failed, key)
	for len(s.order) > s.max {
		oldest := s.order[0]
		s.order = s.order[1:]
		delete(s.bitmaps, oldest)
	}
}

func (s *albumThumbStore) markFailed(key string) {
	delete(s.pending, key)
	s.failed[key] = true
}

func albumThumbKey(it core.AlbumItem) string {
	return it.Path + "\x00" + strconv.FormatInt(it.ModTime.UnixNano(), 10)
}

// refreshAlbum rescans through the core album backend (directory metadata
// only, no image decoding) and clears the grid selection. Thumbnails are
// requested lazily as cells come near the viewport; in the real window
// they are generated on core's bounded background queue, never on the UI
// thread.
func (a *App) refreshAlbum() {
	found, err := core.ListAlbum(a.paths, a.env)
	if err != nil {
		found = nil
	}
	items := make([]albumItem, 0, len(found))
	byPath := make(map[string]int, len(found))
	for _, f := range found {
		byPath[f.Path] = len(items)
		items = append(items, albumItem{AlbumItem: f})
	}
	a.albumItems = items
	a.albumByPath = byPath
	if a.albumThumbs == nil {
		a.albumThumbs = newAlbumThumbStore()
	}
	a.albumThumbs.failed = map[string]bool{}
	if dir, err := core.AlbumThumbDir(a.env, a.base); err == nil {
		a.albumThumbDir = dir
	}
	if a.win != nil && a.albumThumbDir != "" && a.albumQueue == nil {
		a.albumQueue = core.NewAlbumThumbQueue(
			a.albumThumbDir, core.AlbumThumbWorkers, core.AlbumThumbCacheMaxBytes)
	}
	if a.win == nil {
		// Headless view tests have no window loop to deliver background
		// results, so they decode directly; the windowed app stays lazy.
		for _, it := range a.albumItems {
			a.loadAlbumThumbSync(it.AlbumItem)
		}
	}
	a.albumLoaded = true
	a.albumSel = -1
	a.albumRev.Set(a.albumRev.Peek() + 1)
}

// loadAlbumThumbSync generates/caches one thumbnail and decodes it into
// the LRU. Used only by the headless no-window path.
func (a *App) loadAlbumThumbSync(it core.AlbumItem) {
	if a.albumThumbs == nil {
		return
	}
	key := albumThumbKey(it)
	thumb := it.Path
	if a.albumThumbDir != "" {
		t, err := core.AlbumThumb(it.Path, a.albumThumbDir)
		if err != nil {
			a.albumThumbs.markFailed(key)
			return
		}
		thumb = t
	}
	data, err := os.ReadFile(thumb)
	if err != nil {
		a.albumThumbs.markFailed(key)
		return
	}
	bm, err := mgo.DecodeBitmapScaled(data, core.AlbumThumbMaxSide)
	if err != nil {
		a.albumThumbs.markFailed(key)
		return
	}
	a.albumThumbs.put(key, bm)
}

// albumBitmapFor returns the decoded thumbnail for it, requesting it from
// the background queue when it is not cached yet. It is called while
// building cells, so it never blocks: the cell updates through
// albumThumbRev when the result lands.
func (a *App) albumBitmapFor(it core.AlbumItem) *mgo.Bitmap {
	if a.albumThumbs == nil {
		return nil
	}
	key := albumThumbKey(it)
	if bm := a.albumThumbs.get(key); bm != nil {
		return bm
	}
	if a.albumThumbs.pending[key] || a.albumThumbs.failed[key] {
		return nil
	}
	a.requestAlbumThumb(it, key)
	return nil
}

func (a *App) requestAlbumThumb(it core.AlbumItem, key string) {
	if a.albumQueue == nil {
		a.albumThumbs.markFailed(key)
		return
	}
	a.albumThumbs.pending[key] = true
	source, modTime := it.Path, it.ModTime
	a.albumQueue.Request(source, func(thumbPath string, err error) {
		apply := func() {
			if err != nil {
				a.albumThumbs.markFailed(key)
				return
			}
			delete(a.albumThumbs.pending, key)
			idx, ok := a.albumByPath[source]
			if !ok || !a.albumItems[idx].ModTime.Equal(modTime) {
				return // stale result after rescan/delete
			}
			data, err := os.ReadFile(thumbPath)
			if err != nil {
				a.albumThumbs.markFailed(key)
				return
			}
			bm, err := mgo.DecodeBitmapScaled(data, core.AlbumThumbMaxSide)
			if err != nil {
				a.albumThumbs.markFailed(key)
				return
			}
			a.albumThumbs.put(key, bm)
			a.albumThumbRev.Set(a.albumThumbRev.Peek() + 1)
		}
		if a.win != nil {
			a.win.Update(apply)
		} else {
			apply()
		}
	})
}

func (a *App) albumFiltered() []albumItem {
	tab := a.albumTab.Peek()
	if tab == albumTabAll {
		return a.albumItems
	}
	want := core.AlbumSourcePhone
	if tab == albumTabPhoto {
		want = core.AlbumSourcePhoto
	}
	var out []albumItem
	for _, it := range a.albumItems {
		if it.Source == want {
			out = append(out, it)
		}
	}
	return out
}

func (a *App) albumPage() {
	if !a.albumLoaded {
		a.refreshAlbum()
	}
	// Immersive viewer replaces the whole album page (header, pickers,
	// grid) while a photo is open, like a photo-library app. The whole
	// page is Dynamic on albumRev so opening/closing/stepping rebuilds it.
	mgo.Dynamic(func() {
		a.albumRev.Get()
		if items := a.albumFiltered(); a.albumSel >= 0 && a.albumSel < len(items) {
			a.albumViewer(items)
			return
		}
		a.albumGridPage()
	})
}

func (a *App) albumGridPage() {
	a.frameContentPadding(func() {
		// The glow lives inside this clipped, relatively positioned box,
		// anchored to the content area's top center: it can never spill
		// into the title bar or the sidebar, whatever the window size.
		// Layer order: page background, then the glow, then every other
		// element on top of it. The box is at least as tall as the glow
		// image and the image stretches to the full content width, so
		// the clip boundary always falls where the glow's alpha has
		// already faded to zero — even on an empty album, whose content
		// alone would be far shorter than the glow and used to slice it
		// off with a hard horizontal edge.
		mgo.Box().Style(s.Width(s.Fill), s.MinHeight(560), s.Overflow(s.Clip)).Children(func() {
			if bm := albumGlowBitmap(); bm != nil {
				mgo.Image(bm).Fit(mgo.FillBox).Style(
					s.Attach(s.AnchorTop, s.AnchorTop),
					s.Width(s.Fill), s.Height(560),
				)
			}
			mgo.Column().Style(s.Width(s.Fill)).Children(func() {
				a.albumContent()
			})
		})
	})
}

func (a *App) albumContent() {
	// Header centered: script title image, then the segmented control,
	// with generous breathing room around the title.
	mgo.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(22, 0, 6, 0)).Children(func() {
		if bm := albumTitleBitmap(); bm != nil {
			mgo.Image(bm).Fit(mgo.Contain).Label("All your memories").Style(
				s.Width(300), s.Height(66),
			)
		} else {
			mgo.Text("All your memories").Style(
				s.FontSize(21), s.FontWeight(s.Semibold), s.TextColor(colText),
				s.LetterSpacing(0.2),
			)
		}
	})
	// Source picker centered; the small sort picker sits at the right
	// end of the same row so it never competes with the title. A bare
	// refresh icon (no button frame) sits at the left end: rescanning
	// picks up newly taken photos without restarting, keeping the
	// current filter/sort choices.
	mgo.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Margin(16, 0, 22, 0)).Children(func() {
		mgo.Row().Style(s.Grow(1), s.Justify(s.Start), s.Align(s.Center), s.Gap(2)).Children(func() {
			albumIconButton(iconAlbumRefresh, i18n.T("刷新相册"), true, func() { a.refreshAlbum() })
			mgo.Dynamic(func() {
				z := a.albumZoom.Get()
				albumIconButton(iconAlbumMinus, i18n.T("缩小缩略图"), z > 0, func() { a.stepAlbumZoom(-1) })
				albumIconButton(iconAlbumPlus, i18n.T("放大缩略图"), z < len(albumZoomCols)-1, func() { a.stepAlbumZoom(1) })
			})
		})
		albumSegmented(a.albumTab, 6,
			i18n.T("全部"), i18n.T("手机"), i18n.T("摄影"))
		mgo.Row().Style(s.Grow(1), s.Justify(s.End)).Children(func() {
			seg := albumSegmented(a.albumSort, 3,
				i18n.T("按日期"), i18n.T("全部（相册排序）"))
			seg.OnChange(func() { a.persistAlbumSort() })
		})
	})
	mgo.Dynamic(func() {
		a.albumTab.Get()
		a.albumSort.Get()
		a.albumZoom.Get()
		a.albumRev.Get()
		a.albumBody()
	})
}

// iconAlbumRefresh is a plain circular-arrow refresh glyph in the same
// stroke style as the sidebar icons.
var iconAlbumRefresh = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/></svg>`))

var iconAlbumPlus = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M12 5v14"/><path d="M5 12h14"/></svg>`))

var iconAlbumMinus = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"><path d="M5 12h14"/></svg>`))

// albumIconButton is a bare icon button (no frame): gray-pink glyph,
// plum hover wash, dimmed and inert at the end of its range.
func albumIconButton(icon *mgo.SVG, label string, enabled bool, fn func()) {
	box := mgo.Box().Label(label).Style(s.Padding(6), s.Radius(8))
	if enabled {
		box = box.Style(
			s.TextColor(s.Hex("#c9a0a8")),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(s.Hex("#35242e")), s.TextColor(s.Hex("#f1d4f1"))),
		).OnClick(fn)
	} else {
		box = box.Style(s.TextColor(s.Hex("#5a4a52")))
	}
	box.Children(func() {
		mgo.Icon(icon).Style(s.Width(18), s.Height(18), s.NoShrink(true))
	})
}

// stepAlbumZoom moves one thumbnail-size level and persists it.
func (a *App) stepAlbumZoom(d int) {
	z := a.albumZoom.Peek() + d
	if z < 0 || z >= len(albumZoomCols) {
		return
	}
	a.albumZoom.Set(z)
	if a.collapsedCards == nil {
		a.collapsedCards = map[string]bool{}
	}
	for _, cols := range albumZoomCols {
		delete(a.collapsedCards, albumZoomKey(cols))
	}
	if z != albumZoomDefault {
		a.collapsedCards[albumZoomKey(albumZoomCols[z])] = true
	}
	a.syncCollapsedConfig()
	a.albumRev.Set(a.albumRev.Peek() + 1)
}

// albumSegmented is the album page's own sunset-pink segmented control:
// deep plum track, gray-pink unselected text, gray-pink selected pill.
// Album only; other pages keep the neutral white-pill control.
func albumSegmented(selected *mgo.Signal[int], vPad float64, labels ...string) *mgo.ChoiceElement {
	seg := mgo.Segmented(selected, labels...)
	seg.Style(
		s.Background(s.Hex("#241a20")),
		s.BorderWidth(1),
		s.BorderColor(s.Hex("#4a3540")),
		s.Radius(9),
		s.Padding(3),
		s.Gap(2),
		s.NoShrink(true),
	)
	for i := range labels {
		seg.Choice(i).Style(
			s.Padding(vPad, 14),
			s.Radius(6),
			s.FontSize(13),
			s.FontWeight(s.Medium),
			s.TextColor(s.Hex("#c9a0a8")),
			s.Hover(s.Background(s.Hex("#35242e"))),
			s.Focused(s.Background(s.Hex("#35242e"))),
			s.Checked(
				s.Background(s.Hex("#ad7fae")),
				s.TextColor(s.Hex("#ffffff")),
				s.FontWeight(s.Semibold),
			),
		)
	}
	return seg
}

// persistAlbumSort saves the sort choice into the launcher config (see
// albumSortAllKey) and rerenders the grid.
func (a *App) persistAlbumSort() {
	if a.collapsedCards == nil {
		a.collapsedCards = map[string]bool{}
	}
	if a.albumSort.Peek() == albumSortAll {
		a.collapsedCards[albumSortAllKey] = true
	} else {
		delete(a.collapsedCards, albumSortAllKey)
	}
	a.syncCollapsedConfig()
	a.albumRev.Set(a.albumRev.Peek() + 1)
}

// syncCollapsedConfig writes the collapsed-card sentinel map (fold
// state plus album sort/zoom choices) back into the launcher config.
func (a *App) syncCollapsedConfig() {
	a.cfg.CollapsedCards = a.cfg.CollapsedCards[:0]
	for k := range a.collapsedCards {
		a.cfg.CollapsedCards = append(a.cfg.CollapsedCards, k)
	}
	sort.Strings(a.cfg.CollapsedCards)
	a.saveConfig()
}

func (a *App) albumBody() {
	items := a.albumFiltered()
	if len(items) == 0 {
		mgo.Text(i18n.T("暂无照片")).Style(
			s.FontSize(13), s.TextColor(colTextFaint), s.Padding(24, 0, 0, 0),
		)
		return
	}
	if a.albumSort.Peek() == albumSortAll {
		// Flat: everything newest first, no group titles.
		idx := make([]int, len(items))
		for i := range items {
			idx[i] = i
		}
		a.albumGrid(items, idx)
	} else {
		// Time groups: today / this week / earlier, by modification
		// time. Items arrive newest first, so groups are contiguous
		// runs; the selection index stays global across groups.
		now := time.Now()
		groupOf := func(t time.Time) int {
			y1, m1, d1 := t.Date()
			y2, m2, d2 := now.Date()
			if y1 == y2 && m1 == m2 && d1 == d2 {
				return 0
			}
			if t.After(now.AddDate(0, 0, -7)) {
				return 1
			}
			return 2
		}
		groupNames := []string{i18n.T("今天"), i18n.T("本周"), i18n.T("更早")}
		first := true
		for g := 0; g < 3; g++ {
			var idx []int
			for i, it := range items {
				if groupOf(it.ModTime) == g {
					idx = append(idx, i)
				}
			}
			if len(idx) == 0 {
				continue
			}
			top := 8.0
			if first {
				top = 0
			}
			first = false
			// Group title with a short hairline trailing the text,
			// fading out at the end (the divider PNG is solid at the
			// left, transparent at the right). Fixed length: it does
			// not stretch with the window.
			mgo.Row().Style(
				s.Width(s.Fill), s.Align(s.Center), s.Gap(10),
				s.Margin(top, 0, 6, 2),
			).Children(func() {
				mgo.Text(groupNames[g]).Style(
					s.FontSize(12.5), s.FontWeight(s.Medium),
					s.TextColor(s.Hex("#b98a92")),
					s.Shrink(0), s.NoWrap(true),
				)
				if bm := albumDividerBitmap(); bm != nil {
					mgo.Image(bm).Fit(mgo.FillBox).Style(
						s.Width(220), s.Height(1), s.Shrink(0),
					)
				}
			})
			a.albumGrid(items, idx)
		}
	}
	if a.albumMsg != "" {
		mgo.Text(a.albumMsg).Style(s.FontSize(12), s.TextColor(colTextMuted))
	}
}

type albumGridCell struct {
	idx  int // index into the filtered items slice (selection)
	item albumItem
}

type albumGridRow struct {
	start int
	cols  int // part of the virtual-list row identity: zoom remakes rows
	cells []albumGridCell
}

// albumGrid lays out the given item indexes in uniform invisible cells:
// no card background or border, only the image itself (rounded corners,
// whole via Contain, portrait shots centered with nothing behind them).
// Tight 7px gutters, like a compact asset-library grid.
//
// A virtual List makes only the rows near the viewport (plus one screen
// around it) and each cell requests its thumbnail when it is made, so a
// library of hundreds of photos never builds or decodes all cells at once.
func (a *App) albumGrid(items []albumItem, idx []int) {
	cols := albumZoomCols[a.albumZoom.Peek()]
	// Cells are 16:9 (the Photo Studio / screenshot shape), so a
	// landscape shot fills its cell edge to edge and the vertical
	// gutter is the same 7px as the horizontal one at any window
	// width or zoom level. Portrait phone shots center inside the
	// cell, whole. rowH only estimates unmeasured rows for the
	// virtual list (typical ~900px content width); measured rows
	// use their real height.
	rowH := 900.0 / float64(cols) * 9 / 16
	rows := make([]albumGridRow, 0, (len(idx)+cols-1)/cols)
	for start := 0; start < len(idx); start += cols {
		end := min(start+cols, len(idx))
		cells := make([]albumGridCell, 0, end-start)
		for _, gi := range idx[start:end] {
			cells = append(cells, albumGridCell{idx: gi, item: items[gi]})
		}
		rows = append(rows, albumGridRow{start: start, cols: cols, cells: cells})
	}
	if len(rows) == 0 {
		return
	}
	mgo.List(rows, func(r albumGridRow) int { return r.start*10 + r.cols }, func(r albumGridRow, _ mgo.ListRow) {
		mgo.Row().Style(s.Width(s.Fill), s.Gap(7), s.Margin(0, 0, 7, 0)).Children(func() {
			for _, cell := range r.cells {
				cell := cell
				mgo.Box().
					Label(filepath.Base(cell.item.Path)).
					Style(
						s.Grow(1), s.AspectRatio(16.0/9), s.Radius(10),
						s.Cursor(s.CursorPointer),
					).
					OnClick(func() {
						a.albumSel = cell.idx
						a.albumRev.Set(a.albumRev.Peek() + 1)
					}).
					Children(func() {
						mgo.Dynamic(func() {
							a.albumThumbRev.Get()
							if bm := a.albumBitmapFor(cell.item.AlbumItem); bm != nil {
								mgo.Image(bm).Fit(mgo.Contain).Style(
									s.Width(s.Fill), s.Height(s.Fill), s.Radius(10),
								)
							}
						})
					})
			}
			for k := len(r.cells); k < cols; k++ {
				mgo.Box().Style(s.Grow(1), s.AspectRatio(16.0/9))
			}
		})
	}).
		EstimatedRowHeight(float32(rowH+7)).
		RowStyle(s.Radius(0)).
		Style(s.Width(s.Fill), s.Overflow(s.Visible)).
		MadeWhileShown(func(albumGridRow) bool { return true })
}

// albumFullBitmap returns the decoded ORIGINAL image for the viewer
// (never the 320px thumbnail, which looked blurry enlarged). Decoding
// runs in the background; until it lands the thumbnail is shown as a
// placeholder and albumThumbRev bumps when the original replaces it.
func (a *App) albumFullBitmap(it albumItem) *mgo.Bitmap {
	key := albumThumbKey(it.AlbumItem)
	if a.albumFullKey == key && a.albumFullBm != nil {
		return a.albumFullBm
	}
	if a.albumFullKey != key {
		a.albumFullKey = key
		a.albumFullBm = nil
		decode := func() (*mgo.Bitmap, error) {
			data, err := os.ReadFile(it.Path)
			if err != nil {
				return nil, err
			}
			return mgo.DecodeBitmap(data)
		}
		if a.win == nil {
			if bm, err := decode(); err == nil {
				a.albumFullBm = bm
				return bm
			}
		} else {
			go func() {
				bm, err := decode()
				a.win.Update(func() {
					if err == nil && a.albumFullKey == key {
						a.albumFullBm = bm
						a.albumThumbRev.Set(a.albumThumbRev.Peek() + 1)
					}
				})
			}()
		}
	}
	return a.albumBitmapFor(it.AlbumItem) // placeholder while decoding
}

// albumViewer is the immersive enlarged view: it takes over the whole
// content area with no backdrop of its own (page background shows
// through, no black frame around the picture), original image centered
// and whole, small arrows at the left/right edges, keyboard
// Left/Right/Esc, and a quiet bottom bar (filename, copy, delete, close).
func (a *App) albumViewer(items []albumItem) {
	it := items[a.albumSel]
	step := func(d int) {
		n := a.albumSel + d
		if n < 0 || n >= len(items) {
			return
		}
		a.albumSel = n
		a.albumRev.Set(a.albumRev.Peek() + 1)
	}
	closeViewer := func() {
		a.albumSel = -1
		a.albumRev.Set(a.albumRev.Peek() + 1)
	}
	mgo.Shortcut(0, mgo.KeyLeft, func() { step(-1) })
	mgo.Shortcut(0, mgo.KeyRight, func() { step(1) })
	mgo.Shortcut(0, mgo.KeyEscape, closeViewer)
	// Arrows rest dim and translucent; on hover they light up with a
	// soft pink glow. MyGo's native Transition animates the state
	// change both ways, so the glow fades in and out instead of
	// snapping.
	arrow := func(glyph, label string, enabled bool, fn func()) {
		// Only the glyph itself glows: no box background or box
		// shadow on the (invisible) hit area. A single hover
		// trigger — entering the hit area — drives the glyph's
		// opacity, color and text-shadow glow together, so it
		// lights up and glows in one fade instead of brightening
		// at the hit-area edge and only glowing over the glyph.
		glow := &mgo.Transition{
			Animation: mgo.Smooth,
			Colors:    true, Opacity: true, Shadow: true,
		}
		hovered := mgo.NewSignal(false)
		box := mgo.Box().Label(label).Style(
			s.Width(44), s.Height(72), s.Radius(10),
			s.Justify(s.Center), s.Align(s.Center),
			mgo.Animate(glow),
		)
		textStyle := []s.Attr{
			s.FontSize(30), mgo.Animate(glow),
		}
		if enabled {
			box = box.Style(
				s.Cursor(s.CursorPointer),
				s.Dynamic(func() s.Attr {
					if hovered.Get() {
						return s.Opacity(1)
					}
					return s.Opacity(0.45)
				}),
			).OnHover(hovered.Set).OnClick(fn)
			textStyle = append(textStyle,
				s.Dynamic(func() s.Attr {
					if hovered.Get() {
						return s.Of(
							s.TextColor(s.Hex("#ffffff")),
							mgo.TextShadow(0, 0, 14, s.Hex("#e8b4d8cc")),
						)
					}
					return s.Of(
						s.TextColor(s.Hex("#e8e8e8")),
						mgo.TextShadow(0, 0, 0, s.Hex("#ad7fae00")),
					)
				}),
			)
		} else {
			box = box.Style(s.Opacity(0.22))
			textStyle = append(textStyle,
				s.TextColor(s.Hex("#888888")),
				mgo.TextShadow(0, 0, 0, s.Hex("#ad7fae00")),
			)
		}
		box.Children(func() {
			mgo.Text(glyph).Style(textStyle...)
		})
	}
	// The picture centers in the area above a bottom bar fixed to
	// the content area's lower edge: filename and actions stay put
	// at the bottom instead of hugging the picture, whose height
	// varies with its aspect. The min-height covers the scroll
	// container reporting only content height; top padding keeps
	// the picture off the title bar.
	mgo.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0),
		s.Padding(24, 0, 0, 0),
	).Children(func() {
		mgo.Row().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center)).Children(func() {
			arrow("‹", i18n.T("上一张"), a.albumSel > 0, func() { step(-1) })
			mgo.Box().Style(s.Grow(1), s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Center)).Children(func() {
				mgo.Dynamic(func() {
					a.albumThumbRev.Get()
					if bm := a.albumFullBitmap(it); bm != nil {
						mgo.Image(bm).Fit(mgo.Contain).Label(filepath.Base(it.Path)).Style(
							s.Width(s.Fill), s.Height(s.Fill),
						)
					}
				})
			})
			arrow("›", i18n.T("下一张"), a.albumSel < len(items)-1, func() { step(1) })
		})
		mgo.Row().Style(s.Align(s.Center), s.Gap(8), s.Padding(10, 8, 14, 8)).Children(func() {
			mgo.Text(filepath.Base(it.Path)).Style(
				s.FontSize(12), s.TextColor(s.Hex("#9a9a9a")), s.Grow(1), s.SingleLine(true),
			)
			if a.albumMsg != "" {
				mgo.Text(a.albumMsg).Style(s.FontSize(12), s.TextColor(s.Hex("#9a9a9a")))
			}
			smallButton(i18n.T("复制图片"), func() { a.copyAlbumImage(it) })
			smallButton(i18n.T("删除到回收站"), func() { a.deleteAlbumItem(it) })
			smallButton(i18n.T("关闭"), closeViewer)
		})
	})
}

// copyAlbumImage puts the image itself (as PNG) on the clipboard.
func (a *App) copyAlbumImage(it albumItem) {
	err := core.CopyAlbumImageToClipboard(it.Path, func(pngBytes []byte) error {
		return mygo.Clipboard.Write(transfer.New(
			transfer.NewItem(transfer.Bytes(transfer.PNG, pngBytes)),
		))
	})
	if err != nil {
		a.albumMsg = i18n.T("复制失败")
	} else {
		a.albumMsg = i18n.T("已复制图片")
	}
	a.albumRev.Set(a.albumRev.Peek() + 1)
}

// deleteAlbumItem sends the photo to the recycle bin and rescans.
func (a *App) deleteAlbumItem(it albumItem) {
	if err := core.DeleteAlbumImage(it.Path); err != nil {
		a.albumMsg = i18n.T("删除失败")
		a.albumRev.Set(a.albumRev.Peek() + 1)
		return
	}
	a.albumMsg = i18n.T("已移入回收站")
	a.refreshAlbum()
}
