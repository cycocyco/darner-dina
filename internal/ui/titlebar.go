package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// adaptedDarnerVersion is the Darner release this launcher build is
// adapted to. Bump it when a new upstream major release is followed; the
// title bar notice below is built from it.
const adaptedDarnerVersion = "v2026.12.26.01"

const adaptedDarnerNotice = "当前启动器版本仅适配 Darner " + adaptedDarnerVersion +
	"，如上游有重大更新，启动器会推送适配更新"

// Thin-line window control icons (14×14 in the title bar). The close button
// keeps the red hover background + white icon as the single functional color
// exception in the title bar; every other control stays grayscale.
var (
	iconMinimize = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><path d="M5 12h14"/></svg>`))
	iconMaximize = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="5" y="5" width="14" height="14" rx="1"/></svg>`))
	iconRestore  = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="8" width="12" height="12" rx="1"/><path d="M8 8V5.8A1.8 1.8 0 0 1 9.8 4h8.4A1.8 1.8 0 0 1 20 5.8v8.4a1.8 1.8 0 0 1-1.8 1.8H16"/></svg>`))
	iconClose    = mgo.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><path d="M6 6l12 12M18 6 6 18"/></svg>`))
)

// titleBar draws the whole top frame: brand block on the left, a draggable
// strip across the width, and the minimize / maximize-restore / close
// controls on the right. MyGo's Frameless DragWindow handles moving and
// double-clicking to maximize or restore; the window controls call
// win.Minimize / win.Maximize / win.Unmaximize / win.Close.
func (a *App) titleBar() {
	mgo.Row().
		Label("标题栏").
		DragWindow().
		Style(
			s.Width(s.Fill),
			s.Height(titleBarH),
			s.NoShrink(true),
			s.Align(s.Stretch),
			s.Background(colSidebar),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(colBorder),
		).
		Children(func() {
			// Brand block: dragonfly icon + name + subtitle.
			mgo.Row().
				Style(
					s.Width(sidebarWidth),
					s.Height(s.Fill),
					s.NoShrink(true),
					s.Padding(0, 16),
					s.Gap(10),
					s.Align(s.Center),
				).
				Children(func() {
					if bm := appIconBitmap(); bm != nil {
						mgo.Image(bm).Label("darner-dina 图标").Style(
							s.Width(26), s.Height(26), s.NoShrink(true),
						)
					} else {
						mgo.Box().
							Style(
								s.Width(26), s.Height(26), s.Radius(7),
								s.Background(colText), s.Align(s.Center),
								s.Justify(s.Center), s.NoShrink(true),
							).
							Children(func() {
								mgo.Text("D").Style(
									s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(colInk),
								)
							})
					}
					mgo.Column().Style(s.Gap(1), s.MinWidth(0)).Children(func() {
						mgo.Text("darner-dina").Style(
							s.FontSize(14),
							s.FontWeight(s.Semibold),
							s.TextColor(colText),
							s.NoWrap(true),
						)
						mgo.Text("第三方游戏外启动器").Style(
							s.FontSize(11),
							s.TextColor(colTextFaint),
							s.NoWrap(true),
						)
					})
				})

			// Remaining width is the drag region; the adapted-version
			// notice sits in it, left-aligned, in informational blue.
			mgo.Row().
				Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Align(s.Center), s.Padding(0, 16)).
				Children(func() {
					mgo.Text(adaptedDarnerNotice).Style(
						s.FontSize(12.5),
						s.FontWeight(s.Semibold),
						s.TextColor(colBlue),
						s.MinWidth(0),
						s.SingleLine(true),
					)
				})

			a.titleBarButton("最小化", func() *mgo.SVG { return iconMinimize }, false, a.minimizeWindow)
			a.titleBarButton("最大化/还原", func() *mgo.SVG {
				if a.maximizedSig.Get() {
					return iconRestore
				}
				return iconMaximize
			}, false, a.toggleMaximizeWindow).MaximizeButton()
			a.titleBarButton("关闭", func() *mgo.SVG { return iconClose }, true, a.closeWindow)
		})
}

// titleBarButton is one of the three custom window controls. Hover paints a
// background; the close button is the only one with a functional red hover
// background and a white icon.
func (a *App) titleBarButton(label string, icon func() *mgo.SVG, closeStyle bool, onClick func()) mgo.Element {
	hovered := mgo.NewSignal(false)
	hoverBg := colSurfaceHover
	iconHover := colText
	if closeStyle {
		hoverBg = colRed
		iconHover = s.Hex("#ffffff")
	}
	return mgo.Box().
		Label(label).
		OnHover(hovered.Set).
		OnClick(onClick).
		Style(
			s.Width(46),
			s.Height(s.Fill),
			s.NoShrink(true),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.Dynamic(func() s.Attr {
				if hovered.Get() {
					return s.Of(s.Background(hoverBg), s.TextColor(iconHover))
				}
				return s.Of(s.Background(s.Transparent), s.TextColor(colTextMuted))
			}),
		).
		Children(func() {
			mgo.Icon(icon).Style(
				s.Width(14), s.Height(14), s.NoShrink(true),
				s.Dynamic(func() s.Attr {
					if hovered.Get() {
						return s.TextColor(iconHover)
					}
					return s.TextColor(colTextMuted)
				}),
			)
		})
}

func (a *App) setMaximized(on bool) {
	if a.maximizedSig.Peek() == on {
		return
	}
	a.maximizedSig.Set(on)
}

func (a *App) minimizeWindow() {
	if a.win != nil {
		a.win.Minimize()
	}
}

func (a *App) toggleMaximizeWindow() {
	if a.win == nil {
		// Tests have no native window; keep the icon state meaningful.
		a.setMaximized(!a.maximizedSig.Peek())
		return
	}
	if a.win.IsMaximized() {
		a.win.Unmaximize()
	} else {
		a.win.Maximize()
	}
	a.setMaximized(a.win.IsMaximized())
}

func (a *App) closeWindow() {
	if a.win != nil {
		a.win.Close()
	}
}
