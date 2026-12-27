package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cycocyco/darner-dina/internal/i18n"
)

// TestEnglishScreenshots renders every page in English for i18n layout
// checks (longer copy must not truncate or squeeze controls). Gated like
// TestScreenshots; writes build/screenshot-en-<page>.png.
func TestEnglishScreenshots(t *testing.T) {
	if os.Getenv("DARNER_WRITE_SCREENSHOTS") == "" {
		t.Skip("set DARNER_WRITE_SCREENSHOTS=1 to write build/screenshot-en-*.png")
	}
	i18n.Set(i18n.En)
	defer i18n.Set(i18n.ZhCN)
	f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
	if err := os.MkdirAll(filepath.Join("..", "..", "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	pages := []struct{ nav, file string }{
		{"Overview", "overview"},
		{"Picture", "graphics"},
		{"Frame generation", "framegen"},
		{"Controls", "controls"},
		{"Mods", "mods"},
		{"Runtime", "runtime"},
		{"Tools and logs", "tools"},
		{"About", "about"},
	}
	for _, p := range pages {
		f.click(p.nav)
		f.tt.SetScale(2)
		f.tt.Frame()
		savePNG(t, filepath.Join("..", "..", "build", "screenshot-en-"+p.file+".png"), f.tt.Image())
	}
}
