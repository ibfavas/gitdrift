//go:build unix

package localgit

import (
	"os/exec"
	"syscall"
)

// configureProcessGroup puts the child in its own process group and kills the
// whole group on cancellation so build children cannot outlive the timeout.
func configureProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
