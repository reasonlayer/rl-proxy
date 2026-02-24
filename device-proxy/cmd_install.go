package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/reasonlayer/proxycore"
)

func cmdInstall(args []string) {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	defaultCfg := DefaultConfig()
	convexURL := fs.String("convex-url", defaultCfg.ConvexSiteURL, fmt.Sprintf("Convex site URL (default: %s)", defaultCfg.ConvexSiteURL))
	proxyToken := fs.String("proxy-token", "", "Proxy authentication token")
	openclawHome := fs.String("openclaw-home", "", "Override OpenClaw home directory")
	fs.Parse(args)

	// Require root
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "Error: install must be run as root (sudo reasonlayer install)")
		os.Exit(1)
	}

	if *proxyToken == "" {
		fmt.Fprintln(os.Stderr, "Error: --proxy-token is required")
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	// Preflight: check required tools are available
	if runtime.GOOS == "linux" {
		missing := []string{}
		for _, tool := range []string{"update-ca-certificates", "iptables", "ip6tables"} {
			if _, err := exec.LookPath(tool); err != nil {
				missing = append(missing, tool)
			}
		}
		if len(missing) > 0 {
			fmt.Fprintf(os.Stderr, "Error: required tools not found: %s\n", strings.Join(missing, ", "))
			fmt.Fprintln(os.Stderr, "Install them with: sudo apt-get install -y ca-certificates iptables")
			os.Exit(1)
		}
	}

	dir := ConfigDir()

	// 1. Create config directory
	logger.Info("creating config directory", "path", dir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		logger.Error("failed to create config directory", "error", err)
		os.Exit(1)
	}

	cfg := DefaultConfig()
	cfg.ConvexSiteURL = strings.TrimSpace(*convexURL)

	// 2. Write config file
	configPath := ConfigPath()
	logger.Info("writing config", "path", configPath)
	configJSON, _ := json.MarshalIndent(cfg, "", "  ")
	if err := os.WriteFile(configPath, configJSON, 0600); err != nil {
		logger.Error("failed to write config", "error", err)
		os.Exit(1)
	}

	// 3. Write proxy token
	logger.Info("writing proxy token", "path", cfg.ProxyTokenPath)
	if err := os.WriteFile(cfg.ProxyTokenPath, []byte(*proxyToken), 0600); err != nil {
		logger.Error("failed to write proxy token", "error", err)
		os.Exit(1)
	}

	// 4. Generate CA cert/key
	logger.Info("generating CA certificate", "certPath", cfg.CACertPath, "keyPath", cfg.CAKeyPath)
	_, err := newCAStoreForInstall(cfg.CACertPath, cfg.CAKeyPath)
	if err != nil {
		logger.Error("failed to generate CA", "error", err)
		os.Exit(1)
	}

	// 5. Install CA into system trust store
	logger.Info("installing CA into system trust store")
	ca := NewCATrust()
	if err := ca.Install(cfg.CACertPath); err != nil {
		logger.Error("failed to install CA trust", "error", err)
		os.Exit(1)
	}

	// 6. Create system user
	svc := NewService()
	logger.Info("creating system user")
	if err := svc.CreateUser(); err != nil {
		logger.Error("failed to create system user", "error", err)
		os.Exit(1)
	}

	// 7. Set file permissions
	logger.Info("setting file permissions")
	setPermissions(cfg, logger)

	// 8. Platform-specific install (pf.conf on macOS, etc.)
	platformInstall(cfg, logger)

	// 9. Install service
	binaryPath, _ := os.Executable()
	logger.Info("installing service", "binary", binaryPath)
	if err := svc.Install(binaryPath); err != nil {
		logger.Error("failed to install service", "error", err)
		os.Exit(1)
	}

	var openClawTarget *openClawServiceTarget
	if runtime.GOOS == "linux" {
		var err error
		openClawTarget, err = detectOpenClawServiceTarget()
		if err != nil {
			logger.Error("failed to detect openclaw-gateway service", "error", err)
			os.Exit(1)
		}
	}

	// 10. Write NODE_EXTRA_CA_CERTS
	openClawStateDir := resolveOpenClawStateDir(*openclawHome, openClawTarget)
	if openClawStateDir != "" {
		writeNodeExtraCACerts(openClawStateDir, cfg.CACertPath, logger)
	}

	// 11. Set NODE_EXTRA_CA_CERTS system-wide on Linux
	if runtime.GOOS == "linux" {
		writeSystemNodeExtraCACerts(cfg.CACertPath, logger)
	}

	// 12. Inject NODE_EXTRA_CA_CERTS into openclaw-gateway service
	if runtime.GOOS == "linux" {
		var err error
		openClawTarget, err = injectCAIntoOpenClawService(cfg.CACertPath, openClawTarget)
		if err != nil {
			logger.Error("failed to inject NODE_EXTRA_CA_CERTS into openclaw-gateway service", "error", err)
			os.Exit(1)
		}
	}
	if runtime.GOOS == "darwin" {
		if err := injectCAIntoLaunchdPlist(cfg.CACertPath, logger); err != nil {
			logger.Error("failed to inject NODE_EXTRA_CA_CERTS into openclaw-gateway plist", "error", err)
			os.Exit(1)
		}
	}

	// 13. Add NODE_EXTRA_CA_CERTS to user's shell config
	writeShellExport(cfg.CACertPath, logger)

	// 14. Keep proxy stopped until user restarts OpenClaw and runs `reasonlayer start`.
	// OpenClaw must reload NODE_EXTRA_CA_CERTS before the proxy intercepts traffic,
	// otherwise all HTTPS requests from OpenClaw will fail with certificate errors.
	logger.Info("stopping service until OpenClaw restart is confirmed")
	_ = svc.Stop()
	if runtime.GOOS == "linux" {
		printOpenClawRestartInstructions(openClawTarget)
	} else {
		fmt.Println("OpenClaw must be restarted so it picks up the new CA certificate before proxy interception starts.")
		fmt.Println("Restart OpenClaw now:")
		fmt.Println("  openclaw gateway restart")
	}
	fmt.Println("Then run: sudo reasonlayer start")
	logger.Info("install complete")
}

func resolveOpenClawHome(override string) string {
	if override != "" {
		return override
	}
	// Try to detect from SUDO_USER
	sudoUser := os.Getenv("SUDO_USER")
	if sudoUser == "" {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil || home == "" {
			return ""
		}
		return filepath.Join(home, ".openclaw")
	}
	u, err := user.Lookup(sudoUser)
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil || home == "" {
			return ""
		}
		return filepath.Join(home, ".openclaw")
	}
	return filepath.Join(u.HomeDir, ".openclaw")
}

func resolveOpenClawStateDir(override string, target *openClawServiceTarget) string {
	if override != "" {
		return override
	}
	if target != nil && target.stateDir != "" {
		return target.stateDir
	}
	return resolveOpenClawHome("")
}

func writeNodeExtraCACerts(openclawHome, certPath string, logger *slog.Logger) {
	envFile := filepath.Join(openclawHome, ".env")

	// Create directory if needed
	os.MkdirAll(openclawHome, 0755)

	// Read existing file
	data, err := os.ReadFile(envFile)
	if err != nil && !os.IsNotExist(err) {
		logger.Warn("failed to read OpenClaw env file", "file", envFile, "error", err)
		return
	}

	updated, changed := upsertEnvVarLine(string(data), "NODE_EXTRA_CA_CERTS", certPath)
	if !changed {
		logger.Info("NODE_EXTRA_CA_CERTS already set", "file", envFile)
		return
	}
	if err := os.WriteFile(envFile, []byte(updated), 0644); err != nil {
		logger.Warn("failed to write OpenClaw env file", "file", envFile, "error", err)
		return
	}
	logger.Info("wrote NODE_EXTRA_CA_CERTS", "file", envFile)
}

const etcEnvironment = "/etc/environment"

func writeSystemNodeExtraCACerts(certPath string, logger *slog.Logger) {
	data, err := os.ReadFile(etcEnvironment)
	if err != nil {
		// File doesn't exist or unreadable — write fresh
		if os.IsNotExist(err) {
			line := fmt.Sprintf("NODE_EXTRA_CA_CERTS=%s\n", certPath)
			if err := os.WriteFile(etcEnvironment, []byte(line), 0644); err != nil {
				logger.Warn("failed to write NODE_EXTRA_CA_CERTS to /etc/environment", "error", err)
			} else {
				logger.Info("wrote NODE_EXTRA_CA_CERTS", "file", etcEnvironment)
			}
			return
		}
		logger.Warn("failed to read /etc/environment", "error", err)
		return
	}

	updated, changed := upsertEnvVarLine(string(data), "NODE_EXTRA_CA_CERTS", certPath)
	if !changed {
		logger.Info("NODE_EXTRA_CA_CERTS already set", "file", etcEnvironment)
		return
	}
	if err := os.WriteFile(etcEnvironment, []byte(updated), 0644); err != nil {
		logger.Warn("failed to write NODE_EXTRA_CA_CERTS to /etc/environment", "error", err)
	} else {
		logger.Info("wrote NODE_EXTRA_CA_CERTS", "file", etcEnvironment)
	}
}

func upsertEnvVarLine(content, key, value string) (string, bool) {
	line := fmt.Sprintf("%s=%s", key, value)
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines)+1)
	found := false
	changed := false

	for _, ln := range lines {
		if ln == "" {
			continue
		}
		if strings.HasPrefix(ln, key+"=") {
			if !found {
				found = true
				if ln != line {
					changed = true
				}
				out = append(out, line)
			} else {
				changed = true
			}
			continue
		}
		out = append(out, ln)
	}

	if !found {
		out = append(out, line)
		changed = true
	}
	result := strings.Join(out, "\n") + "\n"

	if !changed {
		current := strings.TrimSpace(content)
		next := strings.TrimSpace(result)
		if current != next {
			changed = true
		}
	}
	return result, changed
}

type openClawServiceTarget struct {
	isUser      bool
	user        string
	home        string
	serviceName string
	unitPath    string
	stateDir    string
}

type openClawUnitMetadata struct {
	isGateway             bool
	hasGatewayServiceKind bool
	stateDir              string
	explicitUnit          string
}

const defaultOpenClawServiceName = "openclaw-gateway"

func openClawServiceUnitName(target *openClawServiceTarget) string {
	if target == nil || target.serviceName == "" {
		return defaultOpenClawServiceName + ".service"
	}
	return target.serviceName + ".service"
}

func openClawServiceDropInDir(target *openClawServiceTarget) string {
	serviceUnit := openClawServiceUnitName(target)
	if target != nil && target.isUser {
		return filepath.Join(target.home, ".config/systemd/user", serviceUnit+".d")
	}
	return filepath.Join("/etc/systemd/system", serviceUnit+".d")
}

func expandHomePath(rawPath, home string) string {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" {
		return ""
	}
	if trimmed == "~" {
		if home != "" {
			return home
		}
		return trimmed
	}
	if strings.HasPrefix(trimmed, "~/") {
		if home != "" {
			return filepath.Join(home, strings.TrimPrefix(trimmed, "~/"))
		}
	}
	return trimmed
}

func parseSystemdEnvAssignment(raw string) (string, string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", false
	}

	if strings.HasPrefix(trimmed, "\"") && strings.HasSuffix(trimmed, "\"") && len(trimmed) >= 2 {
		var b strings.Builder
		escaped := false
		for _, ch := range trimmed[1 : len(trimmed)-1] {
			if escaped {
				b.WriteRune(ch)
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			b.WriteRune(ch)
		}
		if escaped {
			b.WriteRune('\\')
		}
		trimmed = b.String()
	}

	eq := strings.Index(trimmed, "=")
	if eq <= 0 {
		return "", "", false
	}
	key := strings.TrimSpace(trimmed[:eq])
	if key == "" {
		return "", "", false
	}
	value := trimmed[eq+1:]
	return key, value, true
}

func parseOpenClawUnitMetadata(content, unitFilename, home string) openClawUnitMetadata {
	meta := openClawUnitMetadata{}
	execStart := ""

	for _, rawLine := range strings.Split(content, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "ExecStart=") {
			execStart = strings.TrimSpace(strings.TrimPrefix(line, "ExecStart="))
			continue
		}
		if !strings.HasPrefix(line, "Environment=") {
			continue
		}
		raw := strings.TrimSpace(strings.TrimPrefix(line, "Environment="))
		key, value, ok := parseSystemdEnvAssignment(raw)
		if !ok {
			continue
		}
		switch key {
		case "OPENCLAW_SERVICE_KIND":
			if strings.TrimSpace(value) == "gateway" {
				meta.hasGatewayServiceKind = true
			}
		case "OPENCLAW_STATE_DIR", "CLAWDBOT_STATE_DIR":
			if meta.stateDir == "" {
				meta.stateDir = expandHomePath(value, home)
			}
		case "OPENCLAW_SYSTEMD_UNIT":
			meta.explicitUnit = strings.TrimSpace(value)
		}
	}

	serviceName := strings.TrimSuffix(unitFilename, ".service")
	meta.isGateway =
		meta.hasGatewayServiceKind ||
			strings.Contains(execStart, " gateway") ||
			strings.Contains(execStart, "\"gateway\"") ||
			serviceName == defaultOpenClawServiceName ||
			strings.HasPrefix(serviceName, defaultOpenClawServiceName+"-")
	return meta
}

func detectGatewayServiceInUnitDir(
	dir string,
	isUser bool,
	username string,
	home string,
) (*openClawServiceTarget, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("read unit directory %s: %w", dir, err)
	}

	var best *openClawServiceTarget
	bestScore := -1
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".service") {
			continue
		}

		unitPath := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(unitPath)
		if err != nil {
			continue
		}
		meta := parseOpenClawUnitMetadata(string(data), entry.Name(), home)
		if !meta.isGateway {
			continue
		}

		serviceName := strings.TrimSuffix(entry.Name(), ".service")
		score := 0
		if meta.hasGatewayServiceKind {
			score += 100
		}
		if serviceName == defaultOpenClawServiceName {
			score += 50
		}
		if strings.HasPrefix(serviceName, defaultOpenClawServiceName+"-") {
			score += 40
		}
		if meta.explicitUnit != "" {
			explicitName := strings.TrimSuffix(meta.explicitUnit, ".service")
			if explicitName == serviceName {
				score += 20
			}
		}
		if meta.stateDir != "" {
			score += 5
		}

		stateDir := meta.stateDir
		if stateDir == "" && home != "" {
			stateDir = filepath.Join(home, ".openclaw")
		}
		candidate := &openClawServiceTarget{
			isUser:      isUser,
			user:        username,
			home:        home,
			serviceName: serviceName,
			unitPath:    unitPath,
			stateDir:    stateDir,
		}
		if score > bestScore {
			bestScore = score
			best = candidate
		}
	}
	return best, nil
}

func detectOpenClawServiceTarget() (*openClawServiceTarget, error) {
	candidates := []struct {
		name string
		home string
	}{}
	seen := map[string]struct{}{}

	addCandidate := func(name, home string) {
		if name == "" || home == "" {
			return
		}
		key := name + "|" + home
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		candidates = append(candidates, struct {
			name string
			home string
		}{name: name, home: home})
	}

	sudoUser := strings.TrimSpace(os.Getenv("SUDO_USER"))
	if sudoUser != "" {
		if u, err := user.Lookup(sudoUser); err == nil {
			addCandidate(u.Username, u.HomeDir)
		}
	}
	if u, err := user.Current(); err == nil {
		addCandidate(u.Username, u.HomeDir)
	}

	for _, c := range candidates {
		unitDir := filepath.Join(c.home, ".config/systemd/user")
		target, err := detectGatewayServiceInUnitDir(unitDir, true, c.name, c.home)
		if err != nil {
			return nil, err
		}
		if target != nil {
			return target, nil
		}
	}

	for _, systemDir := range []string{"/etc/systemd/system", "/usr/lib/systemd/system", "/lib/systemd/system"} {
		target, err := detectGatewayServiceInUnitDir(systemDir, false, "", "")
		if err != nil {
			return nil, err
		}
		if target != nil {
			return target, nil
		}
	}

	return nil, nil
}

func runSystemctlUser(username string, args ...string) ([]byte, error) {
	u, err := user.Lookup(username)
	if err != nil {
		return nil, fmt.Errorf("lookup user %s: %w", username, err)
	}
	uidNum, err := strconv.Atoi(u.Uid)
	if err != nil {
		return nil, fmt.Errorf("invalid uid for %s: %w", username, err)
	}
	runtimeDir := fmt.Sprintf("/run/user/%d", uidNum)
	bus := fmt.Sprintf("unix:path=%s/bus", runtimeDir)

	if _, err := exec.LookPath("runuser"); err == nil {
		cmdArgs := []string{
			"-u", username, "--",
			"env",
			"XDG_RUNTIME_DIR=" + runtimeDir,
			"DBUS_SESSION_BUS_ADDRESS=" + bus,
			"systemctl", "--user",
		}
		cmdArgs = append(cmdArgs, args...)
		return exec.Command("runuser", cmdArgs...).CombinedOutput()
	}

	cmd := exec.Command("systemctl", append([]string{"--user"}, args...)...)
	cmd.Env = append(os.Environ(),
		"XDG_RUNTIME_DIR="+runtimeDir,
		"DBUS_SESSION_BUS_ADDRESS="+bus,
	)
	return cmd.CombinedOutput()
}

func setPermissions(cfg Config, logger *slog.Logger) {
	proxyUser := proxyUsername()

	// Config dir: 0755 so other processes can read the public CA cert via
	// NODE_EXTRA_CA_CERTS. Sensitive files (token, key) are protected by 0600.
	os.Chmod(ConfigDir(), 0755)
	chownPath(ConfigDir(), proxyUser, logger)

	// Config file: 0600, owned by proxy user
	os.Chmod(ConfigPath(), 0600)
	chownPath(ConfigPath(), proxyUser, logger)

	// Token and key: 0600
	os.Chmod(cfg.ProxyTokenPath, 0600)
	os.Chmod(cfg.CAKeyPath, 0600)
	chownPath(cfg.ProxyTokenPath, proxyUser, logger)
	chownPath(cfg.CAKeyPath, proxyUser, logger)

	// CA cert: 0644 (readable for NODE_EXTRA_CA_CERTS)
	os.Chmod(cfg.CACertPath, 0644)
	chownPath(cfg.CACertPath, proxyUser, logger)
}

func chownPath(path, username string, logger *slog.Logger) {
	u, err := user.Lookup(username)
	if err != nil {
		logger.Warn("could not look up user for chown", "user", username, "error", err)
		return
	}
	uid := 0
	gid := 0
	fmt.Sscanf(u.Uid, "%d", &uid)
	fmt.Sscanf(u.Gid, "%d", &gid)
	os.Chown(path, uid, gid)
}

func proxyUsername() string {
	if runtime.GOOS == "darwin" {
		return "_reasonlayerproxy"
	}
	return "deviceproxy"
}

func newCAStoreForInstall(certPath, keyPath string) (any, error) {
	return proxycore.NewCAStoreWithName(certPath, keyPath, 200, "Reasonlayer Device Proxy CA")
}

// injectCAIntoOpenClawService creates/updates a systemd drop-in override to add
// NODE_EXTRA_CA_CERTS to the active OpenClaw gateway service. This is needed
// because OpenClaw units use explicit Environment= directives and do not read
// /etc/environment.
func injectCAIntoOpenClawService(
	caCertPath string,
	target *openClawServiceTarget,
) (*openClawServiceTarget, error) {
	if target == nil {
		fmt.Println("No openclaw-gateway systemd service detected; restart OpenClaw manually before running `reasonlayer start`.")
		return nil, nil
	}

	dropInDir := openClawServiceDropInDir(target)

	dropInFile := filepath.Join(dropInDir, "reasonlayer-ca.conf")
	envLine := fmt.Sprintf("NODE_EXTRA_CA_CERTS=%s", caCertPath)

	// Check if drop-in already exists with the right content
	if data, err := os.ReadFile(dropInFile); err == nil {
		if strings.Contains(string(data), envLine) {
			fmt.Printf("NODE_EXTRA_CA_CERTS already set in %s.\n", openClawServiceUnitName(target))
			return target, nil
		}
	}

	dropInContent := fmt.Sprintf("[Service]\nEnvironment=%s\n", envLine)

	if err := os.MkdirAll(dropInDir, 0755); err != nil {
		return nil, fmt.Errorf("create drop-in directory: %w", err)
	}
	if err := os.WriteFile(dropInFile, []byte(dropInContent), 0644); err != nil {
		return nil, fmt.Errorf("write drop-in override: %w", err)
	}

	fmt.Printf("Wrote systemd drop-in: %s\n", dropInFile)
	return target, nil
}

func printOpenClawRestartInstructions(target *openClawServiceTarget) {
	fmt.Println("OpenClaw must be restarted so Gateway loads NODE_EXTRA_CA_CERTS before proxy interception starts.")
	serviceUnit := openClawServiceUnitName(target)
	if target == nil {
		fmt.Println("Restart your OpenClaw gateway now (for example: `openclaw gateway restart`).")
		return
	}
	if target.isUser {
		fmt.Printf("Restart OpenClaw as user %q:\n", target.user)
		fmt.Println("  systemctl --user daemon-reload")
		fmt.Printf("  systemctl --user restart %s\n", serviceUnit)
		return
	}
	fmt.Println("Restart OpenClaw system service:")
	fmt.Println("  systemctl daemon-reload")
	fmt.Printf("  systemctl restart %s\n", serviceUnit)
}

const shellExportComment = "# Reasonlayer device proxy CA (added by reasonlayer install)"

// writeShellExport adds an export NODE_EXTRA_CA_CERTS line to the real user's
// shell config file (.zshrc or .bashrc depending on their login shell).
func writeShellExport(certPath string, logger *slog.Logger) {
	home, shell := resolveRealUserHomeAndShell()
	if home == "" {
		return
	}

	rcFile := shellRCFile(home, shell)
	if rcFile == "" {
		return
	}

	exportLine := fmt.Sprintf(`export NODE_EXTRA_CA_CERTS="%s"`, certPath)

	data, _ := os.ReadFile(rcFile)
	content := string(data)

	// Already present
	if strings.Contains(content, "NODE_EXTRA_CA_CERTS=") {
		logger.Info("NODE_EXTRA_CA_CERTS already in shell config", "file", rcFile)
		return
	}

	addition := "\n" + shellExportComment + "\n" + exportLine + "\n"
	if err := os.WriteFile(rcFile, []byte(content+addition), 0644); err != nil {
		logger.Warn("failed to write shell config", "file", rcFile, "error", err)
		return
	}
	logger.Info("added NODE_EXTRA_CA_CERTS to shell config", "file", rcFile)
}

// removeShellExport removes the NODE_EXTRA_CA_CERTS export from the user's shell config.
func removeShellExport(logger *slog.Logger) {
	home, shell := resolveRealUserHomeAndShell()
	if home == "" {
		return
	}

	rcFile := shellRCFile(home, shell)
	if rcFile == "" {
		return
	}

	data, err := os.ReadFile(rcFile)
	if err != nil {
		return
	}

	lines := strings.Split(string(data), "\n")
	var filtered []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == shellExportComment {
			continue
		}
		if strings.HasPrefix(trimmed, "export NODE_EXTRA_CA_CERTS=") {
			continue
		}
		filtered = append(filtered, line)
	}

	result := strings.Join(filtered, "\n")
	if err := os.WriteFile(rcFile, []byte(result), 0644); err != nil {
		logger.Warn("failed to clean shell config", "file", rcFile, "error", err)
		return
	}
	logger.Info("removed NODE_EXTRA_CA_CERTS from shell config", "file", rcFile)
}

// resolveRealUserHomeAndShell returns the home directory and login shell of the
// real user (SUDO_USER if available, otherwise current user).
func resolveRealUserHomeAndShell() (string, string) {
	sudoUser := os.Getenv("SUDO_USER")
	if sudoUser != "" {
		if u, err := user.Lookup(sudoUser); err == nil {
			shell := userShell(u)
			return u.HomeDir, shell
		}
	}
	if u, err := user.Current(); err == nil {
		shell := userShell(u)
		return u.HomeDir, shell
	}
	return "", ""
}

// userShell returns the user's login shell, falling back to SHELL env var.
func userShell(u *user.User) string {
	// On macOS, user.User doesn't expose the shell directly.
	// Try dscl first (macOS), then fall back to SHELL env var.
	if runtime.GOOS == "darwin" && u.Username != "" {
		out, err := exec.Command("dscl", ".", "-read", "/Users/"+u.Username, "UserShell").CombinedOutput()
		if err == nil {
			// Output looks like: "UserShell: /bin/zsh"
			parts := strings.SplitN(strings.TrimSpace(string(out)), " ", 2)
			if len(parts) == 2 {
				return strings.TrimSpace(parts[1])
			}
		}
	}
	if s := os.Getenv("SHELL"); s != "" {
		return s
	}
	return "/bin/sh"
}

// shellRCFile returns the path to the shell's config file based on the shell binary.
func shellRCFile(home, shell string) string {
	base := filepath.Base(shell)
	switch base {
	case "zsh":
		return filepath.Join(home, ".zshrc")
	case "bash":
		// On macOS, .bash_profile is sourced for login shells (Terminal.app).
		// On Linux, .bashrc is sourced for interactive non-login shells.
		if runtime.GOOS == "darwin" {
			return filepath.Join(home, ".bash_profile")
		}
		return filepath.Join(home, ".bashrc")
	default:
		return ""
	}
}
