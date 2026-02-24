//go:build darwin

package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const (
	helperSocketPath = "/var/run/reasonlayer/helper.sock"
	anchorName       = "com.reasonlayer.proxy"
	anchorFilePath   = "/etc/pf.anchors/com.reasonlayer.proxy"
)

type darwinHelper struct{}

func NewHelper() Helper {
	return &darwinHelper{}
}

func (h *darwinHelper) Run() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Create socket directory
	os.MkdirAll("/var/run/reasonlayer", 0755)

	// Remove stale socket
	os.Remove(helperSocketPath)

	ln, err := net.Listen("unix", helperSocketPath)
	if err != nil {
		slog.Error("failed to listen on socket", "path", helperSocketPath, "error", err)
		os.Exit(1)
	}
	defer ln.Close()

	// Set socket ownership: root:_deviceproxy, mode 0660
	setSocketPermissions(helperSocketPath)

	slog.Info("helper listening", "socket", helperSocketPath)

	for {
		conn, err := ln.Accept()
		if err != nil {
			slog.Error("accept failed", "error", err)
			continue
		}
		go h.handleConnection(conn)
	}
}

func (h *darwinHelper) handleConnection(conn net.Conn) {
	defer conn.Close()

	scanner := bufio.NewScanner(conn)
	for scanner.Scan() {
		var req helperRequest
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			writeResponse(conn, helperResponse{OK: false, Error: "invalid JSON"})
			return
		}

		var resp helperResponse
		switch req.Action {
		case "apply":
			resp = h.handleApply(req)
		case "remove":
			resp = h.handleRemove()
		case "status":
			resp = h.handleStatus()
		default:
			resp = helperResponse{OK: false, Error: "unknown action"}
		}

		writeResponse(conn, resp)
	}
}

func (h *darwinHelper) handleApply(req helperRequest) helperResponse {
	port := req.TransparentPort
	if port < 1024 || port > 65535 {
		return helperResponse{OK: false, Error: "port must be in range 1024-65535"}
	}

	// Generate anchor content from hardcoded template
	anchor := generateAnchor(port)

	// Write anchor file
	if err := os.WriteFile(anchorFilePath, []byte(anchor), 0644); err != nil {
		return helperResponse{OK: false, Error: fmt.Sprintf("write anchor: %v", err)}
	}

	// Load anchor via pfctl
	out, err := exec.Command("pfctl", "-a", anchorName, "-f", anchorFilePath).CombinedOutput()
	if err != nil {
		return helperResponse{OK: false, Error: fmt.Sprintf("pfctl load: %s: %v", string(out), err)}
	}

	slog.Info("firewall rules applied", "port", port)
	return helperResponse{OK: true}
}

func (h *darwinHelper) handleRemove() helperResponse {
	// Flush anchor contents only
	out, err := exec.Command("pfctl", "-a", anchorName, "-F", "all").CombinedOutput()
	if err != nil {
		return helperResponse{OK: false, Error: fmt.Sprintf("pfctl flush: %s: %v", string(out), err)}
	}

	slog.Info("firewall rules removed")
	return helperResponse{OK: true}
}

func (h *darwinHelper) handleStatus() helperResponse {
	out, err := exec.Command("pfctl", "-a", anchorName, "-s", "rules").CombinedOutput()
	if err != nil {
		return helperResponse{OK: true, Applied: false}
	}
	// Rules are applied if output contains pass/rdr rules
	applied := strings.Contains(string(out), "pass") || strings.Contains(string(out), "rdr")
	return helperResponse{OK: true, Applied: applied}
}

// generateAnchor creates pf anchor content from a hardcoded template.
// Only the port is substitutable — the user exclusion is always _deviceproxy.
func generateAnchor(port int) string {
	p := strconv.Itoa(port)
	return fmt.Sprintf(`# Redirect outbound 443 to transparent proxy, except proxy's own traffic
# Managed by reasonlayer helper — do not edit manually
# Translation rules (rdr) must come before filtering rules (pass)
rdr pass on lo0 inet proto tcp from any to any port 443 -> 127.0.0.1 port %s
rdr pass on lo0 inet6 proto tcp from any to any port 443 -> ::1 port %s
pass out route-to (lo0 127.0.0.1) inet proto tcp from any to any port 443 user != _reasonlayerproxy
pass out route-to (lo0 ::1) inet6 proto tcp from any to any port 443 user != _reasonlayerproxy
`, p, p)
}

func setSocketPermissions(path string) {
	// Set mode 0666 so the proxy process (_reasonlayerproxy) can connect.
	// No _reasonlayerproxy group exists, so group-based access won't work.
	os.Chmod(path, 0666)
}

func writeResponse(conn net.Conn, resp helperResponse) {
	data, _ := json.Marshal(resp)
	data = append(data, '\n')
	conn.Write(data)
}
