package core

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func copyFixture(t *testing.T, name string) (string, []byte) {
	t.Helper()
	src := filepath.Join("testdata", name)
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	dst := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatalf("copy fixture: %v", err)
	}
	return dst, data
}

func TestDecodeTextEncodings(t *testing.T) {
	text := "αβ ; 中文\nkey = value\n"
	// UTF-16 LE with BOM.
	le := []byte{0xFF, 0xFE}
	for _, u := range utf16.Encode([]rune(text)) {
		le = append(le, byte(u), byte(u>>8))
	}
	if got := DecodeText(le); got != text {
		t.Fatalf("UTF-16LE decode = %q, want %q", got, text)
	}
	// UTF-16 BE with BOM.
	be := []byte{0xFE, 0xFF}
	for _, u := range utf16.Encode([]rune(text)) {
		be = append(be, byte(u>>8), byte(u))
	}
	if got := DecodeText(be); got != text {
		t.Fatalf("UTF-16BE decode = %q, want %q", got, text)
	}
	// UTF-8 with an invalid GBK-like byte in a comment is replaced, not refused.
	raw := []byte("; caf\xe9 comment\nkey = value\n")
	got := DecodeText(raw)
	if !strings.Contains(got, "caf\uFFFD comment") || !strings.Contains(got, "key = value") {
		t.Fatalf("lossy UTF-8 decode = %q", got)
	}
}

func TestSettingsParsePreservesAndMigrates(t *testing.T) {
	path, original := copyFixture(t, "settings.ini")
	f, err := LoadINIFile(path, KindSettings)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Migrated {
		t.Fatal("renamed keys were not migrated on load")
	}
	if v, ok := f.Value("upscaler"); !ok || v != "fsr" {
		t.Fatalf("duplicate key last line wins: got %q ok=%v, want fsr", v, ok)
	}
	if _, ok := f.Value("lod_scale"); ok {
		t.Fatal("old key lod_scale should be migrated away")
	}
	if v, ok := f.Value("object_detail_distance"); !ok || v != "0.75" {
		t.Fatalf("migrated key = %q ok=%v, want 0.75", v, ok)
	}
	if _, ok := f.Value("tex_lod_scale_buildings"); ok {
		t.Fatal("old key tex_lod_scale_buildings should be migrated")
	}
	if v, ok := f.Value("texture_distance_buildings"); !ok || v != "1.5" {
		t.Fatalf("migrated tex key = %q ok=%v", v, ok)
	}
	if v, ok := f.Value("unknown_key"); !ok || v != "keep_me" {
		t.Fatalf("unknown key lost: %q ok=%v", v, ok)
	}

	// New key goes at the end of [picture], not at file end.
	f.Set("motion_blur", "on", "picture")
	text := f.Text()
	idxMB := strings.Index(text, "motion_blur = on")
	idxUntested := strings.Index(text, "[untested]")
	idxController := strings.Index(text, "[controller]")
	if idxMB < 0 || idxUntested < 0 || !(idxMB < idxUntested) {
		t.Fatalf("motion_blur not inserted at end of [picture]:\n%s", text)
	}
	if strings.Count(text, "[picture]") != 1 || strings.Count(text, "[untested]") != 1 {
		t.Fatalf("sections changed unexpectedly:\n%s", text)
	}
	// Updating last duplicate keeps its inline comment and order.
	f.Set("upscaler", "dlss", "picture")
	text = f.Text()
	if !strings.Contains(text, "upscaler = dlss ; last wins") {
		t.Fatalf("inline comment not preserved on update:\n%s", text)
	}
	if strings.Count(text, "upscaler =") != 2 {
		t.Fatalf("earlier duplicate should remain untouched:\n%s", text)
	}
	if !strings.Contains(text, "; a comment that must stay") || !strings.Contains(text, "sound_volume = 80") {
		t.Fatalf("comment/unknown line lost:\n%s", text)
	}
	if idxController < 0 || !strings.Contains(text, "bindings = keep_me_too") {
		t.Fatalf("[controller] lost:\n%s", text)
	}
	if strings.Contains(f.Text(), "\r") {
		t.Fatal("settings.ini should render with LF only")
	}

	if err := f.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(written, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("settings.ini should be written without BOM")
	}
	if !bytes.HasSuffix(written, []byte("\n")) {
		t.Fatal("settings.ini should end with LF")
	}
	if !strings.Contains(string(written), "motion_blur = on") {
		t.Fatalf("saved file missing new key:\n%s", written)
	}
	bak, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatalf("backup not written: %v", err)
	}
	if !bytes.Equal(bak, original) {
		t.Fatal("backup should hold the exact raw bytes before the first write")
	}
}

func TestOptimisticLockAtomicWriteBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.ini")
	orig := "old = 1\n"
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := LoadINIFile(path, KindSettings)
	if err != nil {
		t.Fatal(err)
	}
	// External modification after load.
	external := "old = 2\nexternal = yes\n"
	if err := os.WriteFile(path, []byte(external), 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(path, now, now); err != nil {
		t.Fatal(err)
	}
	f.Set("new_key", "on", "picture")
	if err := f.Save(); !errors.Is(err, ErrStampChanged) {
		t.Fatalf("save after external change err = %v, want ErrStampChanged", err)
	}
	after, _ := os.ReadFile(path)
	if string(after) != external {
		t.Fatalf("conflicting save overwrote the file: %q", after)
	}
	// Reload and save now succeeds; pre-write bytes go to .bak.
	f2, err := LoadINIFile(path, KindSettings)
	if err != nil {
		t.Fatal(err)
	}
	f2.Set("new_key", "on", "picture")
	if err := f2.Save(); err != nil {
		t.Fatal(err)
	}
	bak, _ := os.ReadFile(path + ".bak")
	if string(bak) != external {
		t.Fatalf(".bak = %q, want %q", bak, external)
	}
	written, _ := os.ReadFile(path)
	if !strings.Contains(string(written), "external = yes") || !strings.Contains(string(written), "new_key = on") {
		t.Fatalf("written = %q", written)
	}
	// No temporary files left behind.
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Fatalf("leftover temp file: %s", e.Name())
		}
	}
}

func TestFirstWriteCreatesSectionedFileAndLockOnMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.ini")
	f, err := LoadINIFile(path, KindSettings)
	if err != nil {
		t.Fatal(err)
	}
	if f.Stamp.Exists {
		t.Fatal("missing file should have Exists=false stamp")
	}
	f.Set("motion_blur", "on", "picture")
	if got := f.Text(); got != "\n[picture]\nmotion_blur = on\n" {
		t.Fatalf("new file text = %q", got)
	}
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".bak"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("backup should not exist when creating a new file: %v", err)
	}
	// Missing file created externally before first write -> conflict.
	path2 := filepath.Join(dir, "other.ini")
	f2, _ := LoadINIFile(path2, KindSettings)
	if err := os.WriteFile(path2, []byte("[picture]\nx = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f2.Set("x", "2", "picture")
	if err := f2.Save(); !errors.Is(err, ErrStampChanged) {
		t.Fatalf("save over externally created file err = %v, want ErrStampChanged", err)
	}
}

func TestControlsPreserveBOMEOLEAndAliases(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "controls.ini")
	raw := "\uFEFF; comment\r\nprofile = classic\r\nmouse_sensitivity = 1.25\r\nmove_down = S\r\n"
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := LoadINIFile(path, KindControls)
	if err != nil {
		t.Fatal(err)
	}
	if !f.UTF8BOM || f.EOL != "\r\n" {
		t.Fatalf("BOM=%v EOL=%q", f.UTF8BOM, f.EOL)
	}
	if v, ok := f.Value("mouse_sensitivity"); !ok || v != "1.25" {
		t.Fatalf("mouse_sensitivity = %q ok=%v", v, ok)
	}
	f.SetControls("sensitivity", "1.5", []string{"mouse_sensitivity"})
	text := f.Text()
	if strings.Contains(text, "mouse_sensitivity") {
		t.Fatalf("alias should be removed:\n%q", text)
	}
	if !strings.Contains(text, "sensitivity = 1.5\r\n") || !strings.Contains(text, "move_down = S") {
		t.Fatalf("controls write wrong:\n%q", text)
	}
	if f.Lines[0] != "; comment" {
		t.Fatalf("first comment line = %q", f.Lines[0])
	}
	b := f.Bytes()
	if !bytes.HasPrefix(b, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("controls.ini should preserve UTF-8 BOM")
	}
	// Updating an existing key replaces its line in place.
	f.SetControls("profile", "darner", nil)
	lines := f.Lines
	if lines[0] != "; comment" || lines[1] != "profile = darner" {
		t.Fatalf("in-place update wrong: %#v", lines)
	}
}

func TestMenuStyleFlatAndDLSS5Codec(t *testing.T) {
	path, _ := copyFixture(t, "menu_style.ini")
	m, err := LoadINIFile(path, KindMenuStyle)
	if err != nil {
		t.Fatal(err)
	}
	m.Set("engine", "native", "")
	text := m.Text()
	for _, want := range []string{
		"; menu_style.ini test fixture",
		"engine = native",
		"console = series-x",
		"unknown_menu = keep_me",
		"DARNER_FRAME_GENERATION = 3x",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("menu_style missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "[") {
		t.Fatal("menu_style.ini is flat, no section header should be added")
	}
	// Updating an existing flat key does not duplicate it.
	m.Set("unknown_menu", "changed", "")
	if strings.Count(m.Text(), "unknown_menu =") != 1 {
		t.Fatalf("flat key duplicated:\n%s", m.Text())
	}

	vals := ParseDLSS5("enabled = on\nintensity = 80%\npreset = 99\nmask = ON\n")
	if vals["enabled"] != "On" || vals["intensity"] != "80%" || vals["mask"] != "On" {
		t.Fatalf("dlss5 parse = %#v", vals)
	}
	if vals["preset"] != "0" {
		t.Fatalf("invalid dlss5 preset should keep default 0, got %q", vals["preset"])
	}
	rendered := string(RenderDLSS5(vals))
	lines := strings.Split(strings.TrimRight(rendered, "\n"), "\n")
	if len(lines) != 11 {
		t.Fatalf("dlss5 render lines = %d: %q", len(lines), rendered)
	}
	for i, key := range DLSS5Keys {
		if !strings.HasPrefix(lines[i], key+" = ") {
			t.Fatalf("dlss5 line %d = %q, want key %s", i, lines[i], key)
		}
	}
}
