//go:build windows

package core

import (
	"os/exec"
	"syscall"
)

// hideCommandWindow keeps the one-shot `darner.exe --version` probe from
// flashing a console window when launched from the GUI app.
func hideCommandWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
