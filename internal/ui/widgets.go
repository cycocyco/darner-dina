package ui

import (
	"fmt"
	"github.com/cycocyco/darner-dina/internal/i18n"
	"math"

	s "github.com/egoist/mygo/style"
	mgo "github.com/egoist/mygo/ui"
)

// switchControl draws the design's switch: gray track with a light knob when
// off, white track with a dark knob when on.
func switchControl(on *mgo.Signal[bool], label string) mgo.Element {
	const (
		trackW = 40
		trackH = 23
		inset  = 3
		knob   = 17
	)
	el := mgo.SwitchBase(on).
		Style(
			s.Width(trackW), s.Height(trackH),
			s.NoShrink(true),
			s.Cursor(s.CursorPointer),
			s.Radius(trackH/2),
		).
		Label(label)
	el.Draw(func(p *mgo.Painter, r mgo.Rect) {
		if on.Peek() {
			p.Fill(r, colText, r.H/2)
			k := mgo.Rect{X: r.X + r.W - inset - knob, Y: r.Y + inset, W: knob, H: knob}
			p.Fill(k, colInk, k.H/2)
			return
		}
		p.Fill(r, colBorderButton, r.H/2)
		k := mgo.Rect{X: r.X + inset, Y: r.Y + inset, W: knob, H: knob}
		p.Fill(k, colTextMuted, k.H/2)
	})
	mgo.Effect(func() {
		on.Get()
		el.Repaint()
	})
	return el
}

// segmentedControl styles MyGo's segmented control as the design's white-pill
// selector.
func segmentedControl(selected *mgo.Signal[int], labels ...string) *mgo.ChoiceElement {
	return segmentedControlPad(selected, 6, labels...)
}

// segmentedControlPad is segmentedControl with a chosen vertical choice
// padding; page top tabs use a tighter pad so the bar stays 30px tall.
func segmentedControlPad(selected *mgo.Signal[int], vPad float32, labels ...string) *mgo.ChoiceElement {
	return segmentedControlPadH(selected, vPad, 14, labels...)
}

// segmentedControlPadH also chooses the horizontal choice padding; page
// top tabs use a narrower pad so long translated labels fit the minimum
// window width.
func segmentedControlPadH(selected *mgo.Signal[int], vPad, hPad float32, labels ...string) *mgo.ChoiceElement {
	seg := mgo.Segmented(selected, labels...)
	seg.Style(
		s.Background(colSurface),
		s.BorderWidth(1),
		s.BorderColor(colBorderStrong),
		s.Radius(9),
		s.Padding(3),
		s.Gap(2),
		s.NoShrink(true),
	)
	for i := range labels {
		seg.Choice(i).Style(
			s.Padding(vPad, hPad),
			s.Radius(6),
			s.FontSize(13),
			s.FontWeight(s.Medium),
			s.TextColor(colTextMuted),
			s.Hover(s.Background(colSurfaceHover)),
			s.Focused(s.Background(colSurfaceHover)),
			s.Checked(
				s.Background(colText),
				s.TextColor(colInk),
				s.FontWeight(s.Semibold),
			),
		)
	}
	return seg
}

func ghostButton(label string, onClick func()) mgo.Element {
	return mgo.Button(label).
		Style(
			s.Height(38),
			s.Padding(0, 16),
			s.Background(colSurface),
			s.BorderWidth(1),
			s.BorderColor(colBorderButton),
			s.Radius(10),
			s.FontSize(13),
			s.FontWeight(s.Medium),
			s.TextColor(colTextDim),
			s.Hover(s.Background(colSurfaceHover), s.TextColor(colText)),
			s.Pressed(s.Background(colBorderStrong)),
		).
		OnClick(onClick)
}

func smallButton(label string, onClick func()) mgo.Element {
	return smallButtonNamed(label, label, onClick)
}

// smallButtonNamed uses label as the visible text while giving the button a
// distinct accessible name (used when several rows repeat the same action).
func smallButtonNamed(label, text string, onClick func()) mgo.Element {
	return mgo.Button(text).
		Label(label).
		Style(
			s.Height(30),
			s.Padding(0, 12),
			s.Background(colSurface),
			s.BorderWidth(1),
			s.BorderColor(colBorderButton),
			s.Radius(8),
			s.FontSize(12.5),
			s.FontWeight(s.Medium),
			s.TextColor(colText),
			s.Hover(s.Background(colSurfaceHover)),
			s.Pressed(s.Background(colBorderStrong)),
		).
		OnClick(onClick)
}

// smallButtonPrimaryNamed is the compact primary action (white fill) used
// beside the secondary buttons in dense rows.
func smallButtonPrimaryNamed(label, text string, onClick func()) mgo.Element {
	return mgo.Button(text).
		Label(label).
		Style(
			s.Height(30),
			s.Padding(0, 12),
			s.Background(colText),
			s.Radius(8),
			s.FontSize(12.5),
			s.FontWeight(s.Semibold),
			s.TextColor(colInk),
			s.Hover(s.Background(s.Hex("#ffffff"))),
			s.Pressed(s.Background(colTextDim)),
		).
		OnClick(onClick)
}

func smallButtonDanger(label string, onClick func()) mgo.Element {
	return mgo.Button("").
		Style(
			s.Height(30),
			s.Padding(0, 12),
			s.Justify(s.Center),
			s.Align(s.Center),
			s.Background(colSurface),
			s.BorderWidth(1),
			s.BorderColor(colBorderButton),
			s.Radius(8),
			s.FontSize(12.5),
			s.FontWeight(s.Medium),
			s.TextColor(colRed),
			s.Hover(s.Background(colSurfaceHover)),
			s.Pressed(s.Background(colBorderStrong)),
		).
		Children(func() {
			mgo.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(colRed), s.NoWrap(true), s.SingleLine(true))
		}).
		OnClick(onClick)
}

// dialogButton is a compact button for in-app dialogs.
func dialogButton(label string, primary bool, onClick func()) mgo.Element {
	base := s.Of(
		s.Height(34),
		s.Padding(0, 15),
		s.Radius(8),
		s.FontSize(12.5),
		s.FontWeight(s.Medium),
	)
	if primary {
		base = s.Of(base,
			s.Background(colText),
			s.TextColor(colInk),
			s.FontWeight(s.Semibold),
			s.Hover(s.Background(s.Hex("#ffffff"))),
			s.Pressed(s.Background(colTextDim)),
		)
	} else {
		base = s.Of(base,
			s.Background(colSurface),
			s.BorderWidth(1),
			s.BorderColor(colBorderButton),
			s.TextColor(colTextDim),
			s.Hover(s.Background(colSurfaceHover), s.TextColor(colText)),
			s.Pressed(s.Background(colBorderStrong)),
		)
	}
	return mgo.Button(label).Label(label).Style(base).OnClick(onClick)
}

// tagBadge is a small bordered label used for mod/profile annotations.
func tagBadge(label string, color s.Color) mgo.Element {
	return mgo.Text(label).Style(
		s.FontSize(10.5),
		s.FontWeight(s.Medium),
		s.TextColor(color),
		s.Background(colSurface),
		s.BorderWidth(1),
		s.BorderColor(colBorderStrong),
		s.Radius(6),
		s.Padding(2, 6),
		s.NoWrap(true),
		s.NoShrink(true),
	)
}

// primaryButton is the large white "开始游戏" button.
func primaryButton(label string, onClick func()) mgo.Element {
	return mgo.Button("").
		Style(
			s.Width(s.Fill),
			s.Height(48),
			s.Justify(s.Center),
			s.Align(s.Center),
			s.Background(colText),
			s.Radius(10),
			s.FontSize(15),
			s.FontWeight(s.Semibold),
			s.TextColor(colInk),
			s.Hover(s.Background(s.Hex("#ffffff"))),
			s.Pressed(s.Background(colTextDim)),
		).
		Children(func() {
			mgo.Text(label).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colInk))
		}).
		OnClick(onClick)
}

// outlineRepoButton is the outlined repository link button in the sidebar.
func outlineRepoButton(label string, icon *mgo.SVG, onClick func()) mgo.Element {
	return mgo.Button("").
		Label(label).
		Style(
			s.Width(s.Fill),
			s.Height(34),
			s.Padding(0, 11),
			s.Gap(8),
			s.Justify(s.Start),
			s.Align(s.Center),
			s.Background(colSidebar),
			s.BorderWidth(1),
			s.BorderColor(colBorderButton),
			s.Radius(9),
			s.TextColor(colTextDim),
			s.Hover(s.Background(colSurface), s.TextColor(colText)),
			s.Pressed(s.Background(colBorderStrong)),
		).
		OnClick(onClick).
		Children(func() {
			mgo.Icon(icon).Style(s.Width(15), s.Height(15), s.NoShrink(true))
			mgo.Text(label).Style(
				s.FontSize(13),
				s.FontWeight(s.Medium),
				s.NoWrap(true),
				s.Grow(1),
			)
		})
}

// selectControl wraps MyGo's Select with the design's dark dropdown look.
func selectControl(selected *mgo.Signal[string], options []string, name func(string) string, label string, disabled bool, onChange func()) mgo.Element {
	el := mgo.SelectNamed(selected, options, name)
	el.Style(
		s.Background(colSurface),
		s.BorderWidth(1),
		s.BorderColor(colBorderStrong),
		s.Radius(8),
		s.Padding(7, 12),
		s.Height(34),
		s.FontSize(13),
		s.FontWeight(s.Medium),
		s.TextColor(colText),
		s.Hover(s.Background(colSurfaceHover)),
	)
	el = el.Label(label)
	if disabled {
		el = el.Disabled(true)
	}
	if onChange != nil {
		el = el.OnChange(onChange)
	}
	return el
}

// sliderControl paints the design's slider (4px track, white fill and knob).
func sliderControl(value *mgo.Signal[float64], lo, hi, step float64, label string, disabled bool, onChange func()) mgo.Element {
	sl := mgo.SliderBase(value, lo, hi, mgo.SliderOptions{Step: step})
	sl.Style(
		s.Width(170),
		s.Height(24),
		s.NoShrink(true),
		s.Cursor(s.CursorPointer),
	)
	sl = sl.Label(label)
	sl.Draw(func(p *mgo.Painter, r mgo.Rect) {
		v := value.Peek()
		frac := (v - lo) / (hi - lo)
		if math.IsNaN(frac) {
			frac = 0
		}
		if frac < 0 {
			frac = 0
		}
		if frac > 1 {
			frac = 1
		}
		f32 := float32(frac)
		cy := r.Y + r.H/2
		p.Fill(mgo.Rect{X: r.X, Y: cy - 2, W: r.W, H: 4}, colBorderStrong, 2)
		if f32 > 0 {
			p.Fill(mgo.Rect{X: r.X, Y: cy - 2, W: r.W * f32, H: 4}, colText, 2)
		}
		kx := r.X + r.W*f32
		p.Fill(mgo.Rect{X: kx - 7.5, Y: cy - 7.5, W: 15, H: 15}, s.Hex("#ffffff"), 7.5)
	})
	mgo.Effect(func() {
		value.Get()
		sl.Repaint()
	})
	if disabled {
		sl = sl.Disabled(true)
	}
	if onChange != nil {
		sl = sl.OnChange(onChange)
	}
	return sl
}

// stepperControl is the bordered − value + control from the design.
func stepperControl(value *mgo.Signal[int], lo, hi int, label string, disabled bool, onChange func()) mgo.Element {
	btnStyle := func() s.Attr {
		return s.Of(
			s.Width(30), s.Height(s.Fill),
			s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(s.CursorPointer),
			s.TextColor(colTextMuted),
			s.Hover(s.Background(colSurfaceHover), s.TextColor(colText)),
		)
	}
	set := func(v int) {
		if disabled {
			return
		}
		if v < lo {
			v = lo
		}
		if v > hi {
			v = hi
		}
		if v == value.Peek() {
			return
		}
		value.Set(v)
		if onChange != nil {
			onChange()
		}
	}
	row := mgo.Row().
		Style(
			s.Width(108), s.Height(34),
			s.Align(s.Center),
			s.Background(colSurface),
			s.BorderWidth(1),
			s.BorderColor(colBorderStrong),
			s.Radius(8),
			s.NoShrink(true),
		).
		Children(func() {
			minus := mgo.Box().Label(label + i18n.T(" 减少")).Style(btnStyle()).OnClick(func() { set(value.Peek() - 1) })
			minus.Children(func() { mgo.Text("−").Style(s.FontSize(15), s.FontWeight(s.Medium)) })
			if disabled {
				minus = minus.Disabled(true)
			}
			mgo.Text(func() string {
				if disabled && value.Peek() == value.Peek() {
					// value itself still readable; nothing extra
				}
				return fmt.Sprintf("%d", value.Get())
			}).Style(
				s.Width(36), s.FontSize(13), s.FontWeight(s.Semibold),
				s.TextColor(colText), s.TextAlign(s.Center), s.NoShrink(true),
			)
			plus := mgo.Box().Label(label + i18n.T(" 增加")).Style(btnStyle()).OnClick(func() { set(value.Peek() + 1) })
			plus.Children(func() { mgo.Text("+").Style(s.FontSize(14), s.FontWeight(s.Medium)) })
			if disabled {
				plus = plus.Disabled(true)
			}
		})
	row.Label(label)
	return row
}

func card(title, hint string, body func()) mgo.Element {
	return mgo.Column().
		Style(
			s.Width(s.Fill),
			s.Margin(14, 0, 0, 0),
			s.Background(colCard),
			s.BorderWidth(1),
			s.BorderColor(colBorder),
			s.Radius(12),
		).
		Children(func() {
			if title != "" {
				mgo.Row().
					Style(s.Padding(11, 20, 0), s.Gap(8), s.Align(s.Center)).
					Children(func() {
						mgo.Text(title).Style(
							s.FontSize(13),
							s.FontWeight(s.Semibold),
							s.TextColor(colTextDim),
							s.LetterSpacing(0.2),
						)
						if hint != "" {
							mgo.Text(hint).Style(s.FontSize(12), s.TextColor(colTextFaint), s.Grow(1), s.MinWidth(0), s.LineHeight(1.4))
						}
					})
			}
			body()
		})
}

func cardRows(children func()) mgo.Element {
	return mgo.Column().Style(s.Padding(4, 20, 8)).Children(children)
}

// row draws one setting/check row: left title + description, right control.
func row(title, desc, badge string, last bool, control func()) mgo.Element {
	return rowSized(title, desc, badge, last, 46, 13.5, 12, control)
}

// rowCompact is a denser row for the overview path/environment card so the
// added path rows stay above the fold.
func rowCompact(title, desc, badge string, last bool, control func()) mgo.Element {
	return rowSized(title, desc, badge, last, 38, 13, 11.5, control)
}

func rowSized(title, desc, badge string, last bool, minHeight, titleSize, descSize float32, control func()) mgo.Element {
	rowStyle := s.Of(
		s.Width(s.Fill),
		s.Padding(2, 0),
		s.MinHeight(minHeight),
		s.Gap(12),
		s.Align(s.Center),
		s.Direction(s.Horizontal),
	)
	if !last {
		rowStyle = s.Of(rowStyle, s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Hex("#282828")))
	}
	return mgo.Row().Style(rowStyle).Children(func() {
		mgo.Column().Style(s.Grow(1), s.MinWidth(200), s.Gap(3)).Children(func() {
			mgo.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
				mgo.Text(title).Style(
					s.FontSize(titleSize),
					s.FontWeight(s.Medium),
					s.TextColor(colText),
					s.NoWrap(true),
					s.SingleLine(true),
				)
				if badge != "" {
					mgo.Text(badge).Style(
						s.FontSize(11),
						s.TextColor(colAmber),
						s.NoWrap(true),
					)
				}
			})
			if desc != "" {
				// Description wraps: translated copy is often longer than
				// the Chinese source, and the row grows past MinHeight.
				mgo.Text(desc).Style(
					s.FontSize(descSize),
					s.TextColor(colTextFaint),
					s.LineHeight(1.4),
				)
			}
		})
		if control != nil {
			mgo.Row().Style(s.Align(s.Center), s.Gap(8), s.NoShrink(true)).Children(control)
		}
	})
}

func statusPill(label string, dot s.Color) mgo.Element {
	return mgo.Row().
		Style(
			s.Align(s.Center),
			s.Gap(6),
			s.Padding(5, 11),
			s.BorderWidth(1),
			s.BorderColor(colBorderStrong),
			s.Radius(14),
			s.NoShrink(true),
			s.Background(colCard),
		).
		Children(func() {
			mgo.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(dot), s.NoShrink(true))
			mgo.Text(label).Style(
				s.FontSize(12),
				s.FontWeight(s.Medium),
				s.TextColor(colTextDim),
				s.NoWrap(true),
			)
		})
}
