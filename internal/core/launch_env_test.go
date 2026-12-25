package core

import (
	"strings"
	"testing"
)

func TestLaunchEnvOmitsEmptyGameDir(t *testing.T) {
	env := LaunchEnv(Paths{IndependentDir: `D:\Darner`, Home: `D:\Darner`})
	for _, kv := range env {
		if strings.HasPrefix(kv, "DARNER_GAME_DIR=") {
			t.Fatalf("empty game dir must not be injected: %q", kv)
		}
	}
	env = LaunchEnv(Paths{IndependentDir: `D:\Darner`, Home: `D:\Darner`, GameDir: `E:\GTA`})
	found := false
	for _, kv := range env {
		if kv == `DARNER_GAME_DIR=E:\GTA` {
			found = true
		}
	}
	if !found {
		t.Fatal("known game dir must be injected")
	}
}

func TestLaunchEnvInjectsSelectedModsDirInBothModes(t *testing.T) {
	custom := `D:\Custom Mods`
	t.Setenv("DARNER_MODS_DIR", `C:\stale\mods`)

	check := func(name string, env []string) {
		t.Helper()
		count := 0
		got := ""
		for _, kv := range env {
			if strings.HasPrefix(strings.ToUpper(kv), ModsDirVar+"=") {
				count++
				got = kv[strings.IndexByte(kv, '=')+1:]
			}
		}
		if count != 1 || got != custom {
			t.Errorf("%s: DARNER_MODS_DIR count=%d value=%q, want 1 x %q", name, count, got, custom)
		}
	}
	// Non-independent mode: selected mods dir replaces the inherited value.
	check("non-independent", LaunchEnv(Paths{ModsDirOverride: custom}))
	// Independent mode: selected mods dir is injected beside DARNER_HOME etc.
	env := LaunchEnv(Paths{IndependentDir: `D:\Darner`, Home: `D:\Darner`, ModsDirOverride: custom})
	check("independent", env)
	if !containsEnv(env, `DARNER_HOME=D:\Darner`) {
		t.Errorf("independent LaunchEnv lost DARNER_HOME: %v", env)
	}
	// launchEnvWithConfig covers both branches for resolved launches.
	check("config non-independent", launchEnvWithConfig(Paths{ModsDirOverride: custom}, LauncherConfig{}))
	check("config independent", launchEnvWithConfig(Paths{IndependentDir: `D:\Darner`, Home: `D:\Darner`, ModsDirOverride: custom}, LauncherConfig{}))
	// Empty selection keeps automatic behavior (no injection).
	if env := LaunchEnv(Paths{}); containsEnv(env, "DARNER_MODS_DIR="+custom) {
		t.Errorf("automatic mode unexpectedly injected selected mods dir")
	}
}

func containsEnv(env []string, want string) bool {
	for _, kv := range env {
		if kv == want {
			return true
		}
	}
	return false
}
