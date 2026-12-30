package ui

import (
	"testing"

	mgo "github.com/egoist/mygo/ui"
)

func TestTitleBarControlsDragAndHover(t *testing.T) {
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	f.tt.Frame()

	// The adapted-version notice lives in the overview header, not the
	// title bar: it must be laid out below the title bar strip.
	if !f.tt.HasText(adaptedDarnerNotice) {
		t.Errorf("adapted-version notice missing: %v", f.tt.Texts())
	}
	if r, ok := f.tt.Find("适配版本注明"); !ok || r.W <= 0 || r.Y < titleBarH {
		t.Errorf("adapted-version notice not in overview header: %v ok=%v", r, ok)
	}
	if adaptedDarnerVersion != "v2026.12.30.01" {
		t.Errorf("adaptedDarnerVersion = %q", adaptedDarnerVersion)
	}

	minR, ok1 := f.tt.Find("最小化")
	maxR, ok2 := f.tt.Find("最大化/还原")
	closeR, ok3 := f.tt.Find("关闭")
	if !ok1 || !ok2 || !ok3 || minR.W <= 0 || maxR.W <= 0 || closeR.W <= 0 {
		t.Fatalf("title bar controls missing: min=%v(%v) max=%v(%v) close=%v(%v)",
			minR, ok1, maxR, ok2, closeR, ok3)
	}
	if minR.Y != 0 || maxR.Y != 0 || closeR.Y != 0 {
		t.Errorf("title bar controls not at top: min=%v max=%v close=%v", minR, maxR, closeR)
	}
	if got := f.tt.MaximizeButton(); got != maxR {
		t.Errorf("MaximizeButton = %v, want %v", got, maxR)
	}
	if closeR.X <= maxR.X && maxR.X <= minR.X {
		t.Errorf("control order wrong: min=%v max=%v close=%v", minR, maxR, closeR)
	}

	// Drag handle: single press moves the window, double click goes to the
	// window (which maximizes/restores via MyGo's Frameless DragWindow).
	bar, ok := f.tt.Find("标题栏")
	if !ok || bar.W <= 0 {
		t.Fatalf("title bar handle missing: %v ok=%v", bar, ok)
	}
	p := mgo.Point{X: bar.X + bar.W/2, Y: bar.Y + bar.H/2}
	f.tt.PressButton(p, 0, 1)
	f.tt.ReleaseButton(p, 0)
	f.tt.PressButton(p, 0, 2)
	f.tt.ReleaseButton(p, 0)
	if f.tt.WindowDrags() == 0 {
		t.Error("title bar drag did not start moving the window")
	}
	if f.tt.TitleBarDoubleClicks() == 0 {
		t.Error("title bar double click did not reach the window")
	}

	// Maximize/restore button toggles state (the native window calls are
	// exercised on Windows; with no window attached only the state flips).
	f.click("最大化/还原")
	if !f.app.maximizedSig.Peek() {
		t.Error("maximize button did not enter maximized state")
	}
	f.click("最大化/还原")
	if f.app.maximizedSig.Peek() {
		t.Error("maximize button did not restore from maximized state")
	}

	// Hover backgrounds: gray on minimize, red with white icon on close.
	img := f.tt.Image()
	before := img.RGBAAt(int(closeR.X+5), int(closeR.Y+5))
	if before.R != 0x1c || before.G != 0x1c || before.B != 0x1c {
		t.Errorf("close button idle background = %+v, want #1c1c1c", before)
	}
	if err := f.tt.Hover("关闭"); err != nil {
		t.Fatal(err)
	}
	after := f.tt.Image().RGBAAt(int(closeR.X+5), int(closeR.Y+5))
	if after.R != 0xef || after.G != 0x44 || after.B != 0x44 || after.A != 0xff {
		t.Errorf("close button hover background = %+v, want #ef4444", after)
	}
	if err := f.tt.Hover("最小化"); err != nil {
		t.Fatal(err)
	}
	minHover := f.tt.Image().RGBAAt(int(minR.X+5), int(minR.Y+5))
	if minHover.R != 0x2a || minHover.G != 0x2a || minHover.B != 0x2a {
		t.Errorf("minimize hover background = %+v, want #2a2a2a", minHover)
	}
}
