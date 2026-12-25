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
