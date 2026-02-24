//go:build linux

package main

import (
	"os"
	"os/exec"
)

func cmdLogs(args []string) {
	cmdArgs := []string{"-u", unitName}
	if len(args) > 0 && args[0] == "-f" {
		cmdArgs = append(cmdArgs, "-f")
	} else {
		cmdArgs = append(cmdArgs, "--no-pager")
	}
	cmd := exec.Command("journalctl", cmdArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Run()
}
