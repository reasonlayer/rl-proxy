//go:build linux

package main

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

func proxyServicePID() (int, error) {
	out, err := exec.Command("systemctl", "show", "-p", "MainPID", "--value", unitName).CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("systemctl show %s failed: %s", unitName, strings.TrimSpace(string(out)))
	}
	pidStr := strings.TrimSpace(string(out))
	if pidStr == "" || pidStr == "0" {
		return 0, fmt.Errorf("service %s is not running", unitName)
	}
	pid, err := strconv.Atoi(pidStr)
	if err != nil {
		return 0, fmt.Errorf("invalid MainPID %q", pidStr)
	}
	return pid, nil
}
