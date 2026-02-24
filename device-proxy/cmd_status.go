package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

func cmdStatus(args []string) {
	cfg := DefaultConfig()
	if loaded, err := LoadConfig(ConfigPath()); err == nil {
		cfg = loaded
	}

	// Try health endpoint first
	url := fmt.Sprintf("http://127.0.0.1:%d/healthz", cfg.HealthPort)
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		fmt.Println("Status: NOT RUNNING")
		fmt.Printf("  Could not reach health endpoint at %s\n", url)
		fmt.Println()

		// Fall back to direct checks
		printDirectChecks(cfg)
		os.Exit(1)
	}
	defer resp.Body.Close()

	var health HealthResponse
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		fmt.Println("Status: UNKNOWN")
		fmt.Printf("  Could not parse health response: %v\n", err)
		os.Exit(1)
	}

	// Format output
	if health.Status == "ok" {
		fmt.Println("Status: OK")
	} else {
		fmt.Println("Status: DEGRADED")
	}
	fmt.Printf("  Uptime: %ds\n", health.UptimeSeconds)
	fmt.Printf("  Transparent port: %d\n", health.TransparentPort)
	fmt.Println("  Checks:")
	fmt.Printf("    Listener:         %s\n", checkMark(health.Checks.Listener))
	fmt.Printf("    Firewall:         %s\n", checkMark(health.Checks.Firewall))
	fmt.Printf("    CA installed:     %s\n", checkMark(health.Checks.CAInstalled))
	fmt.Printf("    Helper connected: %s\n", checkMark(health.Checks.HelperConnected))

	if health.Status != "ok" {
		os.Exit(1)
	}
}

func printDirectChecks(cfg Config) {
	fmt.Println("  Direct checks:")

	// Check if CA cert exists
	if _, err := os.Stat(cfg.CACertPath); err == nil {
		fmt.Printf("    CA cert:    exists (%s)\n", cfg.CACertPath)
	} else {
		fmt.Printf("    CA cert:    missing (%s)\n", cfg.CACertPath)
	}

	// Check if token exists
	if _, err := os.Stat(cfg.ProxyTokenPath); err == nil {
		fmt.Println("    Proxy token: exists")
	} else {
		fmt.Println("    Proxy token: missing")
	}

	// Check firewall
	fw := NewFirewall(cfg.TransparentPort, cfg.SocketMark)
	applied, _ := fw.IsApplied()
	fmt.Printf("    Firewall:    %s\n", checkMark(applied))
}

func checkMark(ok bool) string {
	if ok {
		return "ok"
	}
	return "FAIL"
}
