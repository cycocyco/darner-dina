package ui

import (
	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// Design tokens for the black / white / gray visual language. There are no
// gradients in the interface.
var (
	colBackground   = s.Hex("#171717")
	colSidebar      = s.Hex("#1c1c1c")
	colCard         = s.Hex("#1f1f1f")
	colStatus       = s.Hex("#202020")
	colSurface      = s.Hex("#262626")
	colSurfaceHover = s.Hex("#2a2a2a")
	// colHoverStrong is the hover fill of wide collapsible headers: a step
	// brighter than colSurfaceHover so the whole-row highlight reads clearly
	// on the #1f1f1f card.
	colHoverStrong  = s.Hex("#2f2f2f")
	colBorder       = s.Hex("#2b2b2b")
	colBorderStrong = s.Hex("#333333")
	colBorderButton = s.Hex("#3a3a3a")

	colText      = s.Hex("#ededed")
	colTextDim   = s.Hex("#d4d4d4")
	colTextMuted = s.Hex("#a3a3a3")
	colTextFaint = s.Hex("#8a8a8a")
	colInk       = s.Hex("#111111")

	// colBlue is the informational accent for version/first-use notices:
	// conspicuous against the grayscale theme without reading as a warning.
	colBlue        = s.Hex("#60a5fa")
	colBlueBorder  = s.Hex("#2f5d8a")
	colBlueSurface = s.Hex("#1d2733")
	colGreen       = s.Hex("#4ade80")
	colAmber       = s.Hex("#fbbf24")
	colRed         = s.Hex("#ef4444")
)

// fontStack prefers the embedded MiSans (Latin, Cyrillic and Chinese) and
// falls back to the system's Chinese UI font. The faces are registered in
// main before the view runs.
const fontStack = "MiSans, Microsoft YaHei UI, Microsoft YaHei, Noto Sans CJK SC"

// newTheme returns the locked dark theme used by the spike window.
func newTheme() *mgo.Theme {
	t := *mgo.DarkTheme()
	t.Dark = true
	t.Background = colBackground
	t.Surface = colSurface
	t.SurfaceHover = colSurfaceHover
	t.SurfacePressed = colSurfaceHover
	t.Border = colBorderStrong
	t.BorderStrong = colBorderStrong
	t.Text = colText
	t.TextMuted = colTextMuted
	t.Accent = colText
	t.AccentHover = s.Hex("#ffffff")
	t.AccentPressed = colTextDim
	t.AccentText = colInk
	t.InactiveAccent = colTextFaint
	t.Danger = colRed
	t.Warning = colAmber
	t.Success = colGreen
	t.Selection = s.RGBA(237, 237, 237, 0.25)
	t.Focus = s.RGBA(237, 237, 237, 0.65)
	t.FocusRingWidth = 2
	t.FocusRingOffset = 1
	t.Radius = 8
	t.FontSize = 13
	t.Font = fontStack
	t.Spacing = 4
	return &t
}
