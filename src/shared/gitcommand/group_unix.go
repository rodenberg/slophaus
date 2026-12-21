//go:build !windows

package gitcommand

import (
	"os/exec"
	"syscall"
)

// startInOwnGroup puts git and the programs it starts (ssh, hooks, helpers)
// in a process group of their own, so cancelling ends all of them.
func startInOwnGroup(command *exec.Cmd) {
	if command.SysProcAttr == nil {
		command.SysProcAttr = &syscall.SysProcAttr{}
	}
	command.SysProcAttr.Setpgid = true
}

func stopGroup(command *exec.Cmd) error {
	if command.Process == nil {
		return nil
	}
	return syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
}
