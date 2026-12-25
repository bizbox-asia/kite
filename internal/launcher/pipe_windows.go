//go:build windows

package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

// pipeArgs tells Chromium which inherited handles carry CDP on Windows.
func pipeArgs(inR, outW *os.File) []string {
	return []string{
		"--remote-debugging-pipe",
		fmt.Sprintf("--remote-debugging-io-pipes=%d,%d", inR.Fd(), outW.Fd()),
	}
}

// configurePipe passes only the child ends to the browser. The parent ends
// must not be inheritable by any other process we start.
func configurePipe(cmd *exec.Cmd, inR, inW, outR, outW *os.File) error {
	if err := syscall.SetHandleInformation(syscall.Handle(inW.Fd()), syscall.HANDLE_FLAG_INHERIT, 0); err != nil {
		return fmt.Errorf("clear inherit on command pipe: %w", err)
	}
	if err := syscall.SetHandleInformation(syscall.Handle(outR.Fd()), syscall.HANDLE_FLAG_INHERIT, 0); err != nil {
		return fmt.Errorf("clear inherit on response pipe: %w", err)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		AdditionalInheritedHandles: []syscall.Handle{
			syscall.Handle(inR.Fd()),
			syscall.Handle(outW.Fd()),
		},
	}
	return nil
}
