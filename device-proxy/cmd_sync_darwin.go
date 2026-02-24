//go:build darwin

package main

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var launchctlPIDPattern = regexp.MustCompile(`"PID"\s*=\s*([0-9]+)`)

func proxyServicePID() (int, error) {
	out, err := exec.Command("launchctl", "list", proxyLabel).CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("launchctl list %s failed: %s", proxyLabel, strings.TrimSpace(string(out)))
	}
	pid, err := parseLaunchctlPID(string(out))
	if err != nil {
		return 0, err
	}
	if pid <= 0 {
		return 0, fmt.Errorf("service %s is not running", proxyLabel)
	}
	return pid, nil
}

func parseLaunchctlPID(out string) (int, error) {
	s := strings.TrimSpace(out)
	if s == "" {
		return 0, fmt.Errorf("empty launchctl output")
	}

	// Common format for `launchctl list <label>`:
	// PID  Status  Label
	// 123  0       com.reasonlayer.proxy
	fields := strings.Fields(s)
	if len(fields) >= 1 && fields[0] != "" {
		if fields[0] == "-" {
			return 0, nil
		}
		if pid, err := strconv.Atoi(fields[0]); err == nil {
			return pid, nil
		}
	}

	// Alternate dictionary output:
	// { ... "PID" = 123; ... }
	m := launchctlPIDPattern.FindStringSubmatch(s)
	if len(m) == 2 {
		pid, err := strconv.Atoi(m[1])
		if err != nil {
			return 0, fmt.Errorf("invalid PID %q", m[1])
		}
		return pid, nil
	}

	return 0, fmt.Errorf("could not parse launchctl PID output")
}
