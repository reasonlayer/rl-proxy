package main

import (
	"bufio"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func cmdUninstall(args []string) {
	// Require root
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "Error: uninstall must be run as root (sudo reasonlayer uninstall)")
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg := DefaultConfig()
	// Try to load existing config for paths
	if loaded, err := LoadConfig(ConfigPath()); err == nil {
		cfg = loaded
	}

	// 1. Stop and remove service
	svc := NewService()
	logger.Info("stopping service")
	svc.Stop()

	logger.Info("uninstalling service")
	svc.Uninstall()

	// 2. Remove firewall rules
	logger.Info("removing firewall rules")
	fw := NewFirewall(cfg.TransparentPort, cfg.SocketMark)
	fw.Remove()

	// 3. Platform-specific uninstall
	platformUninstall(cfg, logger)

	// 4. Remove CA from trust store
	logger.Info("removing CA from trust store")
	ca := NewCATrust()
	ca.Uninstall(cfg.CACertPath)

	// 5. Remove NODE_EXTRA_CA_CERTS from OpenClaw state .env and /etc/environment
	var openClawTarget *openClawServiceTarget
	if runtime.GOOS == "linux" {
		if target, err := detectOpenClawServiceTarget(); err == nil {
			openClawTarget = target
		} else {
			logger.Warn("failed to detect openclaw-gateway service", "error", err)
		}
	}
	removeNodeExtraCACerts(logger, openClawTarget)
	removeShellExport(logger)
	if runtime.GOOS == "linux" {
		removeSystemNodeExtraCACerts(logger)
	}
	if runtime.GOOS == "darwin" {
		removeCAFromLaunchdPlist(logger)
	}

	// 6. Remove system user
	logger.Info("removing system user")
	svc.RemoveUser()

	// 7. Remove config directory
	dir := ConfigDir()
	logger.Info("removing config directory", "path", dir)
	os.RemoveAll(dir)

	logger.Info("uninstall complete")
}

func removeNodeExtraCACerts(logger *slog.Logger, target *openClawServiceTarget) {
	stateDir := resolveOpenClawStateDir("", target)
	if stateDir == "" {
		return
	}
	envFile := filepath.Join(stateDir, ".env")
	data, err := os.ReadFile(envFile)
	if err != nil {
		return
	}

	// Filter out NODE_EXTRA_CA_CERTS lines
	var lines []string
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "NODE_EXTRA_CA_CERTS=") {
			lines = append(lines, line)
		}
	}

	result := strings.Join(lines, "\n")
	if len(lines) > 0 {
		result += "\n"
	}
	os.WriteFile(envFile, []byte(result), 0644)
	logger.Info("removed NODE_EXTRA_CA_CERTS", "file", envFile)
}

func removeSystemNodeExtraCACerts(logger *slog.Logger) {
	data, err := os.ReadFile(etcEnvironment)
	if err != nil {
		return
	}

	var lines []string
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "NODE_EXTRA_CA_CERTS=") {
			lines = append(lines, line)
		}
	}

	result := strings.Join(lines, "\n")
	if len(lines) > 0 {
		result += "\n"
	}
	if err := os.WriteFile(etcEnvironment, []byte(result), 0644); err != nil {
		logger.Warn("failed to clean /etc/environment", "error", err)
	} else {
		logger.Info("removed NODE_EXTRA_CA_CERTS", "file", etcEnvironment)
	}
}
