//go:build linux

package main

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
)

const (
	unitPath = "/etc/systemd/system/reasonlayer.service"
	unitName = "reasonlayer.service"
)

type linuxService struct{}

func NewService() Service {
	return &linuxService{}
}

func (s *linuxService) Install(binaryPath string) error {
	unit := fmt.Sprintf(`[Unit]
Description=Reasonlayer Device Proxy
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=deviceproxy
ExecStart=%s run
Restart=always
RestartSec=5
AmbientCapabilities=CAP_NET_ADMIN CAP_NET_RAW
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
`, binaryPath)

	if err := os.WriteFile(unitPath, []byte(unit), 0644); err != nil {
		return fmt.Errorf("write unit file: %w", err)
	}

	// Reload systemd and enable the service
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("daemon-reload: %s: %w", string(out), err)
	}
	if out, err := exec.Command("systemctl", "enable", unitName).CombinedOutput(); err != nil {
		return fmt.Errorf("enable: %s: %w", string(out), err)
	}

	return nil
}

func (s *linuxService) Uninstall() error {
	exec.Command("systemctl", "disable", unitName).Run()
	os.Remove(unitPath)
	exec.Command("systemctl", "daemon-reload").Run()
	return nil
}

func (s *linuxService) Start() error {
	if out, err := exec.Command("systemctl", "start", unitName).CombinedOutput(); err != nil {
		return fmt.Errorf("start: %s: %w", string(out), err)
	}
	return nil
}

func (s *linuxService) Stop() error {
	exec.Command("systemctl", "stop", unitName).Run()
	return nil
}

func (s *linuxService) IsRunning() (bool, error) {
	out, err := exec.Command("systemctl", "is-active", unitName).CombinedOutput()
	if err != nil {
		return false, nil
	}
	return strings.TrimSpace(string(out)) == "active", nil
}

func (s *linuxService) CreateUser() error {
	// Check if user already exists
	if _, err := exec.Command("id", "deviceproxy").CombinedOutput(); err == nil {
		return nil
	}

	if out, err := exec.Command("useradd", "-r", "-s", "/usr/sbin/nologin",
		"-d", "/nonexistent", "-M", "deviceproxy").CombinedOutput(); err != nil {
		return fmt.Errorf("useradd: %s: %w", string(out), err)
	}
	return nil
}

func (s *linuxService) RemoveUser() error {
	exec.Command("userdel", "deviceproxy").Run()
	return nil
}

// platformInstall handles Linux-specific install steps (no-op for Linux).
func platformInstall(cfg Config, logger interface{ Info(string, ...any) }) {
	// Linux doesn't need pf.conf modifications
}

// platformUninstall handles Linux-specific uninstall steps (no-op for Linux).
func platformUninstall(cfg Config, logger interface{ Info(string, ...any) }) {
	// Linux doesn't need pf.conf cleanup
}

// injectCAIntoLaunchdPlist is a no-op on Linux (launchd is macOS-only).
func injectCAIntoLaunchdPlist(caCertPath string, logger *slog.Logger) error {
	return nil
}

// removeCAFromLaunchdPlist is a no-op on Linux (launchd is macOS-only).
func removeCAFromLaunchdPlist(logger *slog.Logger) {
}
