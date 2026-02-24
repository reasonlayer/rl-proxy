//go:build darwin

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

type darwinCATrust struct{}

func NewCATrust() CATrust {
	return &darwinCATrust{}
}

func (c *darwinCATrust) Install(certPath string) error {
	out, err := exec.Command("security", "add-trusted-cert",
		"-d", "-r", "trustRoot",
		"-k", "/Library/Keychains/System.keychain",
		certPath,
	).CombinedOutput()
	if err != nil {
		return fmt.Errorf("security add-trusted-cert: %s: %w", string(out), err)
	}
	return nil
}

func (c *darwinCATrust) Uninstall(certPath string) error {
	out, err := exec.Command("security", "remove-trusted-cert",
		"-d", certPath,
	).CombinedOutput()
	if err != nil {
		return fmt.Errorf("security remove-trusted-cert: %s: %w", string(out), err)
	}
	return nil
}

func (c *darwinCATrust) IsInstalled(certPath string) (bool, error) {
	out, err := exec.Command("security", "find-certificate",
		"-c", "Reasonlayer Device Proxy CA",
		"/Library/Keychains/System.keychain",
	).CombinedOutput()
	if err != nil {
		return false, nil
	}
	return strings.Contains(string(out), "Reasonlayer Device Proxy CA"), nil
}
