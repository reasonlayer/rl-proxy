package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpoint(t *testing.T) {
	fw := &mockFirewall{applied: true}
	hs := NewHealthServer(0, 18443, fw)
	hs.ListenerOK = true
	hs.FirewallOK = true
	hs.CAInstalled = true

	req := httptest.NewRequest("GET", "/healthz", nil)
	w := httptest.NewRecorder()

	hs.handleHealthz(w, req)

	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}

	var health HealthResponse
	json.NewDecoder(resp.Body).Decode(&health)

	if health.Status != "ok" {
		t.Errorf("expected status ok, got %s", health.Status)
	}
	if health.TransparentPort != 18443 {
		t.Errorf("expected port 18443, got %d", health.TransparentPort)
	}
	if !health.Checks.Listener {
		t.Error("expected listener check true")
	}
	if !health.Checks.Firewall {
		t.Error("expected firewall check true")
	}
}

func TestHealthDegraded(t *testing.T) {
	fw := &mockFirewall{applied: false}
	hs := NewHealthServer(0, 18443, fw)
	hs.ListenerOK = true
	hs.FirewallOK = false

	req := httptest.NewRequest("GET", "/healthz", nil)
	w := httptest.NewRecorder()

	hs.handleHealthz(w, req)

	var health HealthResponse
	json.NewDecoder(w.Result().Body).Decode(&health)

	if health.Status != "degraded" {
		t.Errorf("expected status degraded, got %s", health.Status)
	}
	if health.Checks.Firewall {
		t.Error("expected firewall check false")
	}
}

func TestHealthListenerDown(t *testing.T) {
	fw := &mockFirewall{applied: true}
	hs := NewHealthServer(0, 18443, fw)
	hs.ListenerOK = false

	req := httptest.NewRequest("GET", "/healthz", nil)
	w := httptest.NewRecorder()

	hs.handleHealthz(w, req)

	var health HealthResponse
	json.NewDecoder(w.Result().Body).Decode(&health)

	if health.Status != "degraded" {
		t.Errorf("expected status degraded when listener is down, got %s", health.Status)
	}
}
