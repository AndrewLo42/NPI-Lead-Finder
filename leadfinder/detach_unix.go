//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// detach lets the helper keep running after the launcher (and its app bundle process) exits.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
