package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()

	if cfg.ConvexSiteURL != defaultConvexSiteURL {
		t.Errorf("expected default convex URL %s, got %s", defaultConvexSiteURL, cfg.ConvexSiteURL)
	}
	if cfg.TransparentPort != 18443 {
		t.Errorf("expected transparent port 18443, got %d", cfg.TransparentPort)
	}
	if cfg.HealthPort != 18080 {
		t.Errorf("expected health port 18080, got %d", cfg.HealthPort)
	}
	if cfg.BodySizeLimit != 10*1024*1024 {
		t.Errorf("expected body size limit 10MB, got %d", cfg.BodySizeLimit)
	}
	if cfg.ResolveTimeout != 5 {
		t.Errorf("expected resolve timeout 5, got %d", cfg.ResolveTimeout)
	}
	if cfg.CertCacheSize != 200 {
		t.Errorf("expected cert cache size 200, got %d", cfg.CertCacheSize)
	}
	if cfg.SocketMark != 1337 {
		t.Errorf("expected socket mark 1337, got %d", cfg.SocketMark)
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	configJSON := `{
		"convex_site_url": "https://test.convex.site",
		"proxy_token_path": "/tmp/token",
		"transparent_port": 19443,
		"health_port": 19080
	}`
	os.WriteFile(path, []byte(configJSON), 0644)

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if cfg.ConvexSiteURL != "https://test.convex.site" {
		t.Errorf("expected convex URL, got %s", cfg.ConvexSiteURL)
	}
	if cfg.TransparentPort != 19443 {
		t.Errorf("expected transparent port 19443, got %d", cfg.TransparentPort)
	}
	if cfg.HealthPort != 19080 {
		t.Errorf("expected health port 19080, got %d", cfg.HealthPort)
	}
	// Defaults should be preserved for unset fields
	if cfg.BodySizeLimit != 10*1024*1024 {
		t.Errorf("expected default body size limit, got %d", cfg.BodySizeLimit)
	}
	if cfg.ResolveTimeout != 5 {
		t.Errorf("expected default resolve timeout, got %d", cfg.ResolveTimeout)
	}
}

func TestLoadConfigDefaultsConvexURLWhenMissing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	configJSON := `{
		"proxy_token_path": "/tmp/token"
	}`
	os.WriteFile(path, []byte(configJSON), 0644)

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.ConvexSiteURL != defaultConvexSiteURL {
		t.Errorf("expected default convex URL %s, got %s", defaultConvexSiteURL, cfg.ConvexSiteURL)
	}
}

func TestLoadConfigMissingFile(t *testing.T) {
	cfg, err := LoadConfig("/nonexistent/config.json")
	if err == nil {
		t.Fatal("expected error for missing file")
	}
	// Should return defaults even on error
	if cfg.TransparentPort != 18443 {
		t.Errorf("expected default transparent port, got %d", cfg.TransparentPort)
	}
}
