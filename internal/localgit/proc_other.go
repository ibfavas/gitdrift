//go:build !unix

package localgit

import "os/exec"

func configureProcessGroup(cmd *exec.Cmd) {}
