package core

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLaunchAndPreloadArgs(t *testing.T) {
	gameExe := `D:\Games\game_scarlett_master.exe`
	if got := LaunchArgs(gameExe); !reflect.DeepEqual(got, []string{"run", gameExe, "--execute"}) {
		t.Fatalf("launch args = %v, want explicit run <game> --execute", got)
	}
	if args := LaunchArgs(""); len(args) != 0 {
		t.Fatalf("empty game must not build a bare launch command: %v", args)
	}
	if strings.Contains(strings.Join(LaunchArgs(gameExe), " "), "--console") {
		t.Fatal("--console would make Darner fall back to Classic")
	}
	if got := PreloadArgs(`D:\Games\game_scarlett_master.exe`); !reflect.DeepEqual(got, []string{"preload", `D:\Games\game_scarlett_master.exe`}) {
		t.Fatalf("preload args = %v", got)
	}
	if got := PreloadArgs(""); !reflect.DeepEqual(got, []string{"preload"}) {
		t.Fatalf("preload args without game = %v", got)
	}
	if strings.Contains(strings.Join(PreloadArgs("game.exe"), " "), "--preload") {
		t.Fatal("--preload alone is a bare-start compatibility form, not precompile")
	}
}

func TestMatchingGameProcessesFullPathExcludesSelf(t *testing.T) {
	darner := `C:\Games\Darner\darner.exe`
	native := `C:\Games\Darner\native\darner.exe`
	procs := []string{
		darner,
		`c:/games/darner/DARNER.EXE`, // case/slash-insensitive match
		native,
		`C:\Games\Darner\native\darner.exe.bak`,
		`C:\Games\Darner\darner-dina.exe`,
		`C:\Games\Other\darner.exe`,
	}
	got := MatchingGameProcesses(procs, darner, `C:\Games\Darner\darner-dina.exe`, 0)
	if len(got) != 3 {
		t.Fatalf("matching processes = %v, want 3 (classic x2 + native)", got)
	}
	// Excluding self by path leaves none when self equals the target path.
	if got := MatchingGameProcesses([]string{darner}, darner, darner, 0); len(got) != 0 {
		t.Fatalf("self not excluded: %v", got)
	}
	if got := MatchingGameProcesses([]string{`C:\Games\Darner\native\darner.exe`}, darner, darner, 0); len(got) != 1 {
		t.Fatalf("native target = %v", got)
	}
}

func TestProbeVersionAndValidateDarnerExe(t *testing.T) {
	if got := ParseVersionOutput("darner 2026.12.24.04\n"); got != "v2026.12.24.04" {
		t.Errorf("parse version = %q", got)
	}
	if got := ParseVersionOutput("darner version 0.1.0\n"); got != "v0.1.0" {
		t.Errorf("parse version word = %q", got)
	}
	dir := t.TempDir()
	script := "#!/bin/sh\necho 'darner v2026.12.24.04'\n"
	exe := filepath.Join(dir, "darner-v2026.12.24.04.exe")
	if err := os.WriteFile(exe, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDarnerExe(exe); err == nil || !strings.Contains(err.Error(), "改名为 darner.exe") {
		t.Errorf("ValidateDarnerExe(versioned) = %v, want rename hint", err)
	}
	if got := ProbeVersion(exe); got != "v2026.12.24.04" {
		t.Errorf("ProbeVersion = %q", got)
	}
	plain := filepath.Join(dir, "darner.exe")
	if err := os.WriteFile(plain, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDarnerExe(plain); err != nil {
		t.Errorf("ValidateDarnerExe(plain): %v", err)
	}
	notExe := filepath.Join(dir, "darner-v2026.12.24.04.exe.bak")
	if err := os.WriteFile(notExe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDarnerExe(notExe); err == nil {
		t.Error("ValidateDarnerExe accepted a non-.exe file name")
	}
}
