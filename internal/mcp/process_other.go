//go:build !windows

package mcp

import (
	"errors"
	"os/exec"
	"syscall"
)

// processAlive tells whether the process pid runs.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// detach starts cmd in a session of its own: closing the bridge leaves it
// running.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
