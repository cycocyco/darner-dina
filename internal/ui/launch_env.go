package ui

import (
	"os"
	"os/exec"
	"path/filepath"
)

// launchProcessWithEnv starts exe bare (no arguments), with the working
// directory fixed to the exe's own folder (same contract as core.LaunchGame)
// plus extra environment variables such as DARNER_NO_MODS=1.
func launchProcessWithEnv(exe string, extraEnv []string) (int, error) {
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = append(os.Environ(), extraEnv...)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	go func() { _ = cmd.Wait() }()
	return pid, nil
}
