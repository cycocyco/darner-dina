//go:build !windows

package core

import "os/exec"

func hideCommandWindow(cmd *exec.Cmd) {}
