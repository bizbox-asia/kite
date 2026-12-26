//go:build !windows

package launcher

import (
	"errors"
	"os/exec"
	"syscall"
)

// configureProcessGroup puts the browser in its own process group so that
// killProcessTree can terminate the browser and every child it spawned.
func configureProcessGroup(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// attachProcessTree is a no-op on Unix: configureProcessGroup already set up
// the process group.
func attachProcessTree(b *Browser) {}

// killProcessTree terminates the browser process group.
func killProcessTree(b *Browser) {
	if b == nil || b.cmd == nil || b.cmd.Process == nil {
		return
	}
	if err := syscall.Kill(-b.cmd.Process.Pid, syscall.SIGKILL); err == nil {
		return
	}
	_ = b.cmd.Process.Kill()
}

// releaseProcessTree is a no-op on Unix.
func releaseProcessTree(b *Browser) {}

// ProcessAlive reports whether a process with pid exists.
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
