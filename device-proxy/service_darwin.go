//go:build darwin

package main

import (
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
)

const (
	helperPlistPath = "/Library/LaunchDaemons/com.reasonlayer.proxy.helper.plist"
	proxyPlistPath  = "/Library/LaunchDaemons/com.reasonlayer.proxy.plist"
	helperLabel     = "com.reasonlayer.proxy.helper"
	proxyLabel      = "com.reasonlayer.proxy"
)

type darwinService struct{}

func NewService() Service {
	return &darwinService{}
}

func (s *darwinService) Install(binaryPath string) error {
	// Write helper plist (runs as root)
	helperPlist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>helper-run</string>
	</array>
	<key>KeepAlive</key>
	<true/>
	<key>RunAtLoad</key>
	<true/>
	<key>StandardOutPath</key>
	<string>/var/log/reasonlayer/helper.log</string>
	<key>StandardErrorPath</key>
	<string>/var/log/reasonlayer/helper.log</string>
</dict>
</plist>
`, helperLabel, binaryPath)

	// Write proxy plist (runs as _reasonlayerproxy).
	// RunAtLoad=false + KeepAlive=false: do not start immediately.
	// `sudo reasonlayer start` will rewrite this plist with RunAtLoad=true + KeepAlive=true
	// so the service starts and persists across reboots.
	proxyPlist := proxyPlistContent(proxyLabel, binaryPath, false)

	os.MkdirAll("/var/log/reasonlayer", 0755)
	// Give _reasonlayerproxy write access so launchd can create the log file.
	exec.Command("chown", "_reasonlayerproxy", "/var/log/reasonlayer").Run()

	if err := os.WriteFile(helperPlistPath, []byte(helperPlist), 0644); err != nil {
		return fmt.Errorf("write helper plist: %w", err)
	}
	if err := os.WriteFile(proxyPlistPath, []byte(proxyPlist), 0644); err != nil {
		return fmt.Errorf("write proxy plist: %w", err)
	}

	// Load both services
	if out, err := exec.Command("launchctl", "load", helperPlistPath).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl load helper: %s: %w", string(out), err)
	}
	if out, err := exec.Command("launchctl", "load", proxyPlistPath).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl load proxy: %s: %w", string(out), err)
	}

	return nil
}

func (s *darwinService) Uninstall() error {
	// Unload services (ignore errors if already unloaded)
	exec.Command("launchctl", "unload", proxyPlistPath).Run()
	exec.Command("launchctl", "unload", helperPlistPath).Run()

	// Remove plist files
	os.Remove(proxyPlistPath)
	os.Remove(helperPlistPath)

	return nil
}

func (s *darwinService) Start() error {
	exec.Command("launchctl", "start", helperLabel).Run()

	// Rewrite proxy plist with RunAtLoad=true + KeepAlive=true, then reload so
	// launchd picks up the changes and auto-starts the service on future reboots.
	binaryPath, _ := os.Executable()
	os.WriteFile(proxyPlistPath, []byte(proxyPlistContent(proxyLabel, binaryPath, true)), 0644)
	exec.Command("launchctl", "unload", proxyPlistPath).Run()
	if out, err := exec.Command("launchctl", "load", proxyPlistPath).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl load: %s: %w", string(out), err)
	}
	return nil
}

// proxyPlistContent returns the launchd plist XML for the proxy service.
// When live=true the plist has RunAtLoad+KeepAlive enabled (post-start).
// When live=false both are disabled so the service is registered but not started.
func proxyPlistContent(label, binaryPath string, live bool) string {
	boolVal := func(b bool) string {
		if b {
			return "<true/>"
		}
		return "<false/>"
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
		<string>%s</string>
		<string>run</string>
	</array>
	<key>UserName</key>
	<string>_reasonlayerproxy</string>
	<key>KeepAlive</key>
	%s
	<key>RunAtLoad</key>
	%s
	<key>StandardOutPath</key>
	<string>/var/log/reasonlayer/reasonlayer.log</string>
	<key>StandardErrorPath</key>
	<string>/var/log/reasonlayer/reasonlayer.log</string>
</dict>
</plist>
`, label, binaryPath, boolVal(live), boolVal(live))
}

func (s *darwinService) Stop() error {
	exec.Command("launchctl", "stop", proxyLabel).Run()
	exec.Command("launchctl", "stop", helperLabel).Run()
	return nil
}

func (s *darwinService) IsRunning() (bool, error) {
	out, err := exec.Command("launchctl", "list", proxyLabel).CombinedOutput()
	if err != nil {
		return false, nil
	}
	// A loaded-but-not-running job has no "PID" key in the output.
	// Only return true when a PID is present (process is actually running).
	return strings.Contains(string(out), `"PID"`), nil
}

func (s *darwinService) CreateUser() error {
	// Check if user already exists
	if _, err := exec.Command("dscl", ".", "-read", "/Users/_reasonlayerproxy").CombinedOutput(); err == nil {
		return nil // User already exists
	}

	// Find a free UID in the 400-499 range (system users)
	uid := "450"
	for i := 450; i < 500; i++ {
		uid = fmt.Sprintf("%d", i)
		if out, _ := exec.Command("dscl", ".", "-search", "/Users", "UniqueID", uid).CombinedOutput(); len(strings.TrimSpace(string(out))) == 0 {
			break
		}
	}

	cmds := [][]string{
		{"dscl", ".", "-create", "/Users/_reasonlayerproxy"},
		{"dscl", ".", "-create", "/Users/_reasonlayerproxy", "UniqueID", uid},
		{"dscl", ".", "-create", "/Users/_reasonlayerproxy", "PrimaryGroupID", "20"},
		{"dscl", ".", "-create", "/Users/_reasonlayerproxy", "UserShell", "/usr/bin/false"},
		{"dscl", ".", "-create", "/Users/_reasonlayerproxy", "RealName", "Device Proxy Service"},
		{"dscl", ".", "-create", "/Users/_reasonlayerproxy", "IsHidden", "1"},
	}

	for _, args := range cmds {
		if out, err := exec.Command(args[0], args[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %s: %w", strings.Join(args, " "), string(out), err)
		}
	}

	return nil
}

func (s *darwinService) RemoveUser() error {
	exec.Command("dscl", ".", "-delete", "/Users/_reasonlayerproxy").Run()
	return nil
}

// platformInstall handles macOS-specific install steps (pf.conf modifications).
func platformInstall(cfg Config, logger interface{ Info(string, ...any) }) {
	slogger, ok := logger.(interface{ Info(string, ...any) })
	if !ok {
		return
	}

	// Record pf state before enabling
	pfEnabled := isPFEnabled()
	stateFile := ConfigDir() + "/pf-was-enabled"
	if pfEnabled {
		os.WriteFile(stateFile, []byte("true"), 0644)
	} else {
		os.WriteFile(stateFile, []byte("false"), 0644)
	}

	// Enable pf if not already enabled
	if !pfEnabled {
		slogger.Info("enabling pf")
		exec.Command("pfctl", "-e").Run()
	}

	// Add anchor references to pf.conf
	addAnchorRefs(slogger)
}

// platformUninstall handles macOS-specific uninstall steps.
func platformUninstall(cfg Config, logger interface{ Info(string, ...any) }) {
	slogger, ok := logger.(interface{ Info(string, ...any) })
	if !ok {
		return
	}

	// Remove anchor references from pf.conf
	removeAnchorRefs(slogger)

	// Remove anchor file
	os.Remove(anchorFilePath)

	// Restore pf state
	stateFile := ConfigDir() + "/pf-was-enabled"
	data, err := os.ReadFile(stateFile)
	if err == nil && string(data) == "false" {
		slogger.Info("restoring pf to disabled state")
		exec.Command("pfctl", "-d").Run()
	}
}

func isPFEnabled() bool {
	out, _ := exec.Command("pfctl", "-s", "info").CombinedOutput()
	return strings.Contains(string(out), "Status: Enabled")
}

func addAnchorRefs(logger interface{ Info(string, ...any) }) {
	const rdrLine = `rdr-anchor "com.reasonlayer.proxy"`
	const anchorLine = `anchor "com.reasonlayer.proxy"`

	data, err := os.ReadFile("/etc/pf.conf")
	if err != nil {
		return
	}

	// Check line-by-line to avoid substring false positives
	// (e.g. "rdr-anchor ..." contains "anchor ..." as a substring).
	lines := strings.Split(string(data), "\n")
	hasRdr := false
	hasAnchor := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == rdrLine {
			hasRdr = true
		}
		if trimmed == anchorLine {
			hasAnchor = true
		}
	}

	if hasRdr && hasAnchor {
		return
	}

	// pf requires strict rule ordering: translation (rdr) before filtering (anchor).
	// Insert each line after the last existing line of the same type so that
	// the ordering is preserved relative to the Apple anchors.
	modified := false
	if !hasRdr {
		lines = insertAfterLast(lines, "rdr-anchor ", rdrLine)
		modified = true
		logger.Info("added rdr-anchor to pf.conf")
	}
	if !hasAnchor {
		lines = insertAfterLast(lines, "anchor ", anchorLine)
		modified = true
		logger.Info("added anchor to pf.conf")
	}

	if modified {
		os.WriteFile("/etc/pf.conf", []byte(strings.Join(lines, "\n")), 0644)
	}
}

// insertAfterLast inserts newLine after the last line whose trimmed content
// starts with prefix. If no match is found the line is appended at the end.
func insertAfterLast(lines []string, prefix, newLine string) []string {
	lastIdx := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, prefix) {
			lastIdx = i
		}
	}
	if lastIdx == -1 {
		return append(lines, newLine)
	}
	// Insert after lastIdx
	result := make([]string, 0, len(lines)+1)
	result = append(result, lines[:lastIdx+1]...)
	result = append(result, newLine)
	result = append(result, lines[lastIdx+1:]...)
	return result
}

// findOpenClawGatewayPlist searches the real user's ~/Library/LaunchAgents for
// the OpenClaw gateway plist. It looks for plist files whose label contains
// "openclaw" and whose arguments include "gateway".
func findOpenClawGatewayPlist() (string, error) {
	home := resolveRealUserHome()
	if home == "" {
		return "", fmt.Errorf("could not determine user home directory")
	}

	agentsDir := filepath.Join(home, "Library", "LaunchAgents")
	entries, err := os.ReadDir(agentsDir)
	if err != nil {
		return "", fmt.Errorf("read LaunchAgents: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".plist") {
			continue
		}
		if !strings.Contains(strings.ToLower(entry.Name()), "openclaw") {
			continue
		}
		path := filepath.Join(agentsDir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		content := string(data)
		// Verify it's a gateway service by checking for "gateway" in arguments
		if strings.Contains(content, "gateway") {
			return path, nil
		}
	}

	return "", fmt.Errorf("no openclaw gateway plist found in %s", agentsDir)
}

// resolveRealUserHome returns the home directory of the real user (SUDO_USER
// if running under sudo, otherwise the current user).
func resolveRealUserHome() string {
	sudoUser := os.Getenv("SUDO_USER")
	if sudoUser != "" {
		if u, err := user.Lookup(sudoUser); err == nil {
			return u.HomeDir
		}
	}
	if u, err := user.Current(); err == nil {
		return u.HomeDir
	}
	return ""
}

// injectCAIntoLaunchdPlist finds the OpenClaw gateway launchd plist and adds
// NODE_EXTRA_CA_CERTS to its EnvironmentVariables dict.
func injectCAIntoLaunchdPlist(caCertPath string, logger *slog.Logger) error {
	plistPath, err := findOpenClawGatewayPlist()
	if err != nil {
		logger.Warn("could not find openclaw gateway plist, skipping launchd injection", "error", err)
		return nil
	}

	data, err := os.ReadFile(plistPath)
	if err != nil {
		return fmt.Errorf("read plist: %w", err)
	}

	content := string(data)

	// Already has it?
	if strings.Contains(content, "NODE_EXTRA_CA_CERTS") {
		logger.Info("NODE_EXTRA_CA_CERTS already set in plist", "file", plistPath)
		return nil
	}

	// Insert NODE_EXTRA_CA_CERTS into the EnvironmentVariables dict.
	// Look for the closing </dict> that belongs to EnvironmentVariables.
	envKey := "<key>EnvironmentVariables</key>"
	envIdx := strings.Index(content, envKey)
	if envIdx == -1 {
		// No EnvironmentVariables dict — insert one before the closing </dict></plist>
		insertion := fmt.Sprintf("    <key>EnvironmentVariables</key>\n    <dict>\n    <key>NODE_EXTRA_CA_CERTS</key>\n    <string>%s</string>\n    </dict>\n", caCertPath)
		// Insert before the final </dict>
		lastDict := strings.LastIndex(content, "</dict>")
		if lastDict == -1 {
			return fmt.Errorf("malformed plist: no closing </dict>")
		}
		content = content[:lastDict] + insertion + content[lastDict:]
	} else {
		// Find the </dict> that closes EnvironmentVariables (first </dict> after the key)
		afterEnv := content[envIdx:]
		// Skip past the opening <dict>
		dictOpen := strings.Index(afterEnv, "<dict>")
		if dictOpen == -1 {
			return fmt.Errorf("malformed plist: no <dict> after EnvironmentVariables")
		}
		dictClose := strings.Index(afterEnv[dictOpen+6:], "</dict>")
		if dictClose == -1 {
			return fmt.Errorf("malformed plist: no </dict> for EnvironmentVariables")
		}
		// Absolute position of the closing </dict>
		insertPos := envIdx + dictOpen + 6 + dictClose
		insertion := fmt.Sprintf("    <key>NODE_EXTRA_CA_CERTS</key>\n    <string>%s</string>\n", caCertPath)
		content = content[:insertPos] + insertion + content[insertPos:]
	}

	if err := os.WriteFile(plistPath, []byte(content), 0644); err != nil {
		return fmt.Errorf("write plist: %w", err)
	}

	logger.Info("injected NODE_EXTRA_CA_CERTS into openclaw gateway plist", "file", plistPath)
	return nil
}

// removeCAFromLaunchdPlist removes NODE_EXTRA_CA_CERTS from the OpenClaw
// gateway launchd plist.
func removeCAFromLaunchdPlist(logger *slog.Logger) {
	plistPath, err := findOpenClawGatewayPlist()
	if err != nil {
		return
	}

	data, err := os.ReadFile(plistPath)
	if err != nil {
		return
	}

	content := string(data)
	if !strings.Contains(content, "NODE_EXTRA_CA_CERTS") {
		return
	}

	// Remove the key/string pair for NODE_EXTRA_CA_CERTS
	lines := strings.Split(content, "\n")
	var filtered []string
	skip := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "<key>NODE_EXTRA_CA_CERTS</key>" {
			skip = true
			continue
		}
		if skip {
			// Skip the <string>...</string> line that follows the key
			skip = false
			continue
		}
		filtered = append(filtered, line)
	}

	result := strings.Join(filtered, "\n")
	if err := os.WriteFile(plistPath, []byte(result), 0644); err != nil {
		logger.Warn("failed to clean openclaw plist", "file", plistPath, "error", err)
		return
	}
	logger.Info("removed NODE_EXTRA_CA_CERTS from openclaw gateway plist", "file", plistPath)
}

func removeAnchorRefs(logger interface{ Info(string, ...any) }) {
	data, err := os.ReadFile("/etc/pf.conf")
	if err != nil {
		return
	}

	lines := strings.Split(string(data), "\n")
	var filtered []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == `rdr-anchor "com.reasonlayer.proxy"` ||
			trimmed == `anchor "com.reasonlayer.proxy"` {
			logger.Info("removed anchor reference from pf.conf", "line", trimmed)
			continue
		}
		filtered = append(filtered, line)
	}

	os.WriteFile("/etc/pf.conf", []byte(strings.Join(filtered, "\n")), 0644)
}
