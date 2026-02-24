//go:build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const systemCertPath = "/usr/local/share/ca-certificates/device-proxy-ca.crt"
const caBundlePath = "/etc/ssl/certs/ca-certificates.crt"

type linuxCATrust struct{}

func NewCATrust() CATrust {
	return &linuxCATrust{}
}

func (c *linuxCATrust) Install(certPath string) error {
	// Preflight: check that update-ca-certificates is available
	if _, err := exec.LookPath("update-ca-certificates"); err != nil {
		return fmt.Errorf("update-ca-certificates not found (install ca-certificates package): %w", err)
	}

	// Copy cert to system ca-certificates directory
	data, err := os.ReadFile(certPath)
	if err != nil {
		return fmt.Errorf("read CA cert: %w", err)
	}
	if err := os.WriteFile(systemCertPath, data, 0644); err != nil {
		return fmt.Errorf("write system cert: %w", err)
	}

	// Update system cert store (use --fresh to rebuild the bundle from scratch,
	// ensuring the cert is picked up even on re-install)
	out, err := exec.Command("update-ca-certificates", "--fresh").CombinedOutput()
	if err != nil {
		return fmt.Errorf("update-ca-certificates --fresh: %s: %w", string(out), err)
	}

	// Verify the CA was actually added to the bundle
	installed, err := c.IsInstalled(certPath)
	if err != nil {
		return fmt.Errorf("failed to verify CA installation: %w", err)
	}
	if !installed {
		return fmt.Errorf("CA cert was not added to %s after update-ca-certificates (check cert format)", caBundlePath)
	}

	return nil
}

func (c *linuxCATrust) Uninstall(certPath string) error {
	os.Remove(systemCertPath)

	out, err := exec.Command("update-ca-certificates", "--fresh").CombinedOutput()
	if err != nil {
		return fmt.Errorf("update-ca-certificates --fresh: %s: %w", string(out), err)
	}
	return nil
}

func (c *linuxCATrust) IsInstalled(certPath string) (bool, error) {
	// Read our cert's PEM data
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return false, fmt.Errorf("read CA cert: %w", err)
	}

	// Check that the cert PEM is present in the CA bundle
	bundle, err := os.ReadFile(caBundlePath)
	if err != nil {
		return false, fmt.Errorf("read CA bundle: %w", err)
	}

	// Trim whitespace for reliable comparison
	return strings.Contains(string(bundle), strings.TrimSpace(string(certPEM))), nil
}
