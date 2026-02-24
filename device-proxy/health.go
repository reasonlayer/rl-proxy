package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"runtime"
	"time"
)

// HealthResponse is the JSON response from the /healthz endpoint.
type HealthResponse struct {
	Status          string       `json:"status"`
	UptimeSeconds   int64        `json:"uptime_seconds"`
	TransparentPort int          `json:"transparent_port"`
	Checks          HealthChecks `json:"checks"`
}

// HealthChecks contains individual health check results.
type HealthChecks struct {
	Listener        bool `json:"listener"`
	Firewall        bool `json:"firewall"`
	CAInstalled     bool `json:"ca_installed"`
	HelperConnected bool `json:"helper_connected"`
}

// HealthServer serves the /healthz endpoint.
type HealthServer struct {
	port            int
	transparentPort int
	firewall        Firewall
	startTime       time.Time

	// Mutable status fields (updated by cmd_run)
	ListenerOK  bool
	FirewallOK  bool
	CAInstalled bool
}

// NewHealthServer creates a new HealthServer.
func NewHealthServer(port, transparentPort int, fw Firewall) *HealthServer {
	return &HealthServer{
		port:            port,
		transparentPort: transparentPort,
		firewall:        fw,
		startTime:       time.Now(),
	}
}

// Start starts the health server (blocking).
func (h *HealthServer) Start() {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", h.handleHealthz)

	addr := fmt.Sprintf("127.0.0.1:%d", h.port)
	server := &http.Server{
		Addr:    addr,
		Handler: mux,
	}

	slog.Info("health server listening", "addr", addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("health server error", "error", err)
	}
}

func (h *HealthServer) handleHealthz(w http.ResponseWriter, r *http.Request) {
	// Refresh firewall status
	fwApplied, _ := h.firewall.IsApplied()

	checks := HealthChecks{
		Listener:        h.ListenerOK,
		Firewall:        fwApplied,
		CAInstalled:     h.CAInstalled,
		HelperConnected: true, // Default to true; macOS overrides below
	}

	// On macOS, check helper connectivity
	if runtime.GOOS == "darwin" {
		// If firewall is applied, helper must be connected
		checks.HelperConnected = fwApplied
	}

	status := "ok"
	if !checks.Listener || !checks.Firewall {
		status = "degraded"
	}

	resp := HealthResponse{
		Status:          status,
		UptimeSeconds:   int64(time.Since(h.startTime).Seconds()),
		TransparentPort: h.transparentPort,
		Checks:          checks,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}
