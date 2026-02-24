package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

const defaultConvexSiteURL = "https://api.reasonlayer.com"

// Config holds the reasonlayer configuration.
type Config struct {
	ConvexSiteURL       string `json:"convex_site_url"`
	ProxyTokenPath      string `json:"proxy_token_path"`
	CACertPath          string `json:"ca_cert_path"`
	CAKeyPath           string `json:"ca_key_path"`
	TransparentPort     int    `json:"transparent_port"`
	BodySizeLimit       int    `json:"body_size_limit"`
	ResolveTimeout      int    `json:"resolve_timeout"`
	CertCacheSize       int    `json:"cert_cache_size"`
	HealthPort          int    `json:"health_port"`
	SocketMark          int    `json:"socket_mark"`
	ResolvePath         string `json:"resolve_path"`
	AuditPath           string `json:"audit_path"`
	AuditFlushSecs      int    `json:"audit_flush_secs"`
	AgentID             string `json:"agent_id"`
	DomainRulesPath     string `json:"domain_rules_path"`
	DomainRulesPollSecs int    `json:"domain_rules_poll_secs"`
}

// ConfigDir returns the platform-specific config directory.
func ConfigDir() string {
	if runtime.GOOS == "darwin" {
		return "/Library/Application Support/reasonlayer"
	}
	return "/etc/reasonlayer"
}

// ConfigPath returns the path to the config file.
func ConfigPath() string {
	return filepath.Join(ConfigDir(), "config.json")
}

// DefaultConfig returns a Config with sensible defaults.
func DefaultConfig() Config {
	dir := ConfigDir()
	return Config{
		ConvexSiteURL:       defaultConvexSiteURL,
		ProxyTokenPath:      filepath.Join(dir, "proxy-token"),
		CACertPath:          filepath.Join(dir, "ca.crt"),
		CAKeyPath:           filepath.Join(dir, "ca.key"),
		TransparentPort:     18443,
		BodySizeLimit:       10 * 1024 * 1024,
		ResolveTimeout:      5,
		CertCacheSize:       200,
		HealthPort:          18080,
		SocketMark:          1337,
		ResolvePath:         "/api/v1/device/credentials/resolve",
		AuditPath:           "/api/v1/device/audit",
		AuditFlushSecs:      5,
		DomainRulesPath:     "/api/v1/device/domain-rules",
		DomainRulesPollSecs: 30,
	}
}

// LoadConfig reads the config file and returns a Config.
// Missing fields are filled with defaults.
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()

	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}

	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}

	return cfg, nil
}
