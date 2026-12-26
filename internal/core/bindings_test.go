package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanControlBinding(t *testing.T) {
	for in, want := range map[string]string{
		"W": "W", "space, b": "Space, B", "none": "none", "unbound": "none",
		"LMB": "Mouse1", "F5": "F5", "0x41": "A", "wheelup": "WheelUp",
	} {
		if got, ok := CleanControlBinding(in); !ok || got != want {
			t.Errorf("CleanControlBinding(%q) = %q,%v want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "Banana", "W, Banana", "F13"} {
		if _, ok := CleanControlBinding(in); ok {
			t.Errorf("CleanControlBinding(%q) unexpectedly ok", in)
		}
	}
	if len(ControlBindKeys) != 79 {
		t.Errorf("ControlBindKeys = %d, want 79 (native mouse.rs CONTROLS)", len(ControlBindKeys))
	}
}

func TestApplyControlBindingsWritesControlsAndBindingsIni(t *testing.T) {
	paths, env := setupWorkspaceFixture(t)
	// Existing bindings.ini beside darner.exe: native Darner would ignore
	// controls.ini binds, so composed lines must land there too.
	bp := filepath.Join(paths.DarnerDir, "bindings.ini")
	if err := os.WriteFile(bp, []byte("MoveUp = W\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := LoadWorkspace(paths, env)
	if err != nil {
		t.Fatal(err)
	}
	applied, skipped, err := ws.ApplyControlBindings("custom", map[string]string{
		"move_up": "I", "jump": "Space, B", "bogus_row": "W", "sprint": "Banana",
	})
	if err != nil {
		t.Fatal(err)
	}
	if applied != 2 || len(skipped) != 2 {
		t.Fatalf("applied=%d skipped=%v", applied, skipped)
	}
	controls, err := os.ReadFile(ws.controlsFile.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"profile = custom", "move_up = I", "jump = Space, B"} {
		if !strings.Contains(string(controls), want) {
			t.Errorf("controls.ini missing %q:\n%s", want, controls)
		}
	}
	bindings, err := os.ReadFile(bp)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"MoveUp = I", "X = Space, B", "AutoPadLayout = 0"} {
		if !strings.Contains(string(bindings), want) {
			t.Errorf("bindings.ini missing %q:\n%s", want, bindings)
		}
	}
	if got := ws.ReadControlBindings(); got["move_up"] != "I" || got["jump"] != "Space, B" {
		t.Errorf("ReadControlBindings = %v", got)
	}
}
