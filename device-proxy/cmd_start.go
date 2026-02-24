package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

func cmdStart(args []string) {
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "Error: start must be run as root (sudo reasonlayer start)")
		os.Exit(1)
	}

	svc := NewService()
	if running, _ := svc.IsRunning(); running {
		fmt.Println("reasonlayer is already running.")
		return
	}

	cfg := DefaultConfig()
	if loaded, err := LoadConfig(ConfigPath()); err == nil {
		cfg = loaded
	}

	var openClawTarget *openClawServiceTarget
	if runtime.GOOS == "linux" {
		var err error
		openClawTarget, err = detectOpenClawServiceTarget()
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: failed to detect openclaw-gateway service: %v\n", err)
			os.Exit(1)
		}
		if err := ensureGatewayCAReady(openClawTarget, cfg.CACertPath); err != nil {
			fmt.Fprintf(os.Stderr, "Refusing to start reasonlayer: %v\n", err)
			printOpenClawRestartInstructions(openClawTarget)
			fmt.Fprintln(os.Stderr, "After restart, rerun: sudo reasonlayer start")
			os.Exit(1)
		}
	}

	if err := svc.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to start reasonlayer: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("reasonlayer started.")
}

func ensureGatewayCAReady(target *openClawServiceTarget, caCertPath string) error {
	pid, err := findOpenClawGatewayPID(target)
	if err != nil {
		return err
	}
	if pid <= 0 {
		return fmt.Errorf("openclaw-gateway is not running")
	}

	envPath := filepath.Join("/proc", strconv.Itoa(pid), "environ")
	data, err := os.ReadFile(envPath)
	if err != nil {
		return fmt.Errorf("could not read openclaw-gateway environment for pid %d: %w", pid, err)
	}

	var current string
	for _, entry := range strings.Split(string(data), "\x00") {
		if strings.HasPrefix(entry, "NODE_EXTRA_CA_CERTS=") {
			current = strings.TrimPrefix(entry, "NODE_EXTRA_CA_CERTS=")
			break
		}
	}
	if current == "" {
		return fmt.Errorf("openclaw-gateway pid %d is missing NODE_EXTRA_CA_CERTS", pid)
	}
	if current != caCertPath {
		return fmt.Errorf("openclaw-gateway pid %d has NODE_EXTRA_CA_CERTS=%q (expected %q)", pid, current, caCertPath)
	}
	return nil
}

func findOpenClawGatewayPID(target *openClawServiceTarget) (int, error) {
	if target != nil {
		pid, err := openClawGatewayPIDFromService(target)
		if err == nil && pid > 0 {
			return pid, nil
		}
	}
	// Fallback for cases where systemctl --user bus is unavailable from sudo context.
	return openClawGatewayPIDFromProc()
}

func openClawGatewayPIDFromService(target *openClawServiceTarget) (int, error) {
	var out []byte
	var err error
	unit := openClawServiceUnitName(target)
	if target.isUser {
		out, err = runSystemctlUser(target.user, "show", "-p", "MainPID", "--value", unit)
		if err != nil {
			return 0, fmt.Errorf("systemctl --user show %s failed: %s", unit, strings.TrimSpace(string(out)))
		}
	} else {
		out, err = exec.Command("systemctl", "show", "-p", "MainPID", "--value", unit).CombinedOutput()
		if err != nil {
			return 0, fmt.Errorf("systemctl show %s failed: %s", unit, strings.TrimSpace(string(out)))
		}
	}
	pidStr := strings.TrimSpace(string(out))
	if pidStr == "" {
		return 0, fmt.Errorf("openclaw-gateway MainPID is empty")
	}
	pid, parseErr := strconv.Atoi(pidStr)
	if parseErr != nil {
		return 0, fmt.Errorf("invalid openclaw-gateway MainPID %q", pidStr)
	}
	return pid, nil
}

func openClawGatewayPIDFromProc() (int, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, fmt.Errorf("read /proc failed: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		cmdlineBytes, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
		if err != nil || len(cmdlineBytes) == 0 {
			continue
		}
		cmdline := strings.ReplaceAll(string(cmdlineBytes), "\x00", " ")
		if strings.Contains(cmdline, "openclaw-gateway") {
			return pid, nil
		}
		if strings.Contains(cmdline, "/openclaw/dist/index.js") && strings.Contains(cmdline, " gateway") {
			return pid, nil
		}
	}
	return 0, fmt.Errorf("could not find a running openclaw-gateway process")
}
