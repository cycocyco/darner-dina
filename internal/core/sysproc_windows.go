//go:build windows

package core

import (
	"os/exec"
	"syscall"
)

// createNoWindow is CREATE_NO_WINDOW: the child gets no console at all.
//
// HideWindow (STARTF_USESHOWWINDOW/SW_HIDE) must NOT be used for darner.exe:
// wShowWindow applies to the first window the child shows, and Darner shows
// real GUI windows from the same process (the profile picker before play and
// the shader-preparation progress window). With SW_HIDE those windows can be
// created hidden, so Darner waits for a choice nobody can see and the game
// appears to hang forever with no prompt. A hidden console has the same
// problem for Darner's "press Enter to close" error hold. With no console,
// stdin/stdout are the null device, Darner's console questions are skipped
// (console::can_ask is false) and its GUI windows show normally.
const createNoWindow = 0x08000000

func hideCommandWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
}
