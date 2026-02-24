//go:build darwin

package main

import (
	"os"
	"os/exec"
)

func cmdLogs(args []string) {
	var cmd *exec.Cmd
	if len(args) > 0 && args[0] == "-f" {
		cmd = exec.Command("tail", "-f", "/var/log/reasonlayer/reasonlayer.log", "/var/log/reasonlayer/helper.log")
	} else {
		// If they didn't specify -f, just cat the files so they can see all logs.
		cmd = exec.Command("cat", "/var/log/reasonlayer/reasonlayer.log", "/var/log/reasonlayer/helper.log")
	}
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Run()
}
