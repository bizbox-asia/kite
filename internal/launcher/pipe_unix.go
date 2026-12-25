//go:build !windows

package launcher

import (
	"os"
	"os/exec"
)

// pipeArgs uses fds 3 and 4 on Unix.
func pipeArgs(_, _ *os.File) []string {
	return []string{"--remote-debugging-pipe"}
}

func configurePipe(cmd *exec.Cmd, inR, _, outW, _ *os.File) error {
	cmd.ExtraFiles = []*os.File{inR, outW}
	return nil
}
