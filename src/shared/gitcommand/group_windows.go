//go:build windows

package gitcommand

import "os/exec"

func startInOwnGroup(*exec.Cmd) {}

func stopGroup(command *exec.Cmd) error {
	if command.Process == nil {
		return nil
	}
	return command.Process.Kill()
}
