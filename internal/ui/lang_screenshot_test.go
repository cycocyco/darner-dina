package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cycocyco/darner-dina/internal/i18n"
)

// TestLanguageScreenshots renders overview + graphics in each non-English
// language for layout checks (long words must not truncate or squeeze
// controls). Gated like TestScreenshots; writes
// build/screenshot-<lang>-<page>.png.
func TestLanguageScreenshots(t *testing.T) {
	if os.Getenv("DARNER_WRITE_SCREENSHOTS") == "" {
		t.Skip("set DARNER_WRITE_SCREENSHOTS=1 to write build/screenshot-<lang>-*.png")
	}
	defer i18n.Set(i18n.ZhCN)
	if err := os.MkdirAll(filepath.Join("..", "..", "build"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []i18n.Lang{i18n.ZhTW, i18n.De, i18n.Fr, i18n.Es, i18n.It, i18n.Cs, i18n.Pl, i18n.PtBR, i18n.Ru, i18n.Tr} {
		i18n.Set(lang)
		f := newUIFixture(t, fixtureOpts{withConfig: true, onboarded: true})
		for _, p := range []struct{ nav, file string }{
			{i18n.T("概览"), "overview"},
			{i18n.T("画面"), "graphics"},
		} {
			f.click(p.nav)
			f.tt.SetScale(2)
			f.tt.Frame()
			savePNG(t, filepath.Join("..", "..", "build", "screenshot-"+string(lang)+"-"+p.file+".png"), f.tt.Image())
		}
	}
}
