package main

import (
	"encoding/json"
	"testing"
)

func TestHelperRequestSerialization(t *testing.T) {
	req := helperRequest{
		Action:          "apply",
		TransparentPort: 18443,
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	expected := `{"action":"apply","transparent_port":18443}`
	if string(data) != expected {
		t.Errorf("expected %s, got %s", expected, string(data))
	}
}

func TestHelperResponseDeserialization(t *testing.T) {
	data := `{"ok":true,"applied":true}`
	var resp helperResponse
	if err := json.Unmarshal([]byte(data), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !resp.OK {
		t.Error("expected OK=true")
	}
	if !resp.Applied {
		t.Error("expected Applied=true")
	}
}

func TestHelperResponseError(t *testing.T) {
	data := `{"ok":false,"error":"permission denied"}`
	var resp helperResponse
	if err := json.Unmarshal([]byte(data), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.OK {
		t.Error("expected OK=false")
	}
	if resp.Error != "permission denied" {
		t.Errorf("expected 'permission denied', got %q", resp.Error)
	}
}

// mockFirewall implements Firewall for testing
type mockFirewall struct {
	applied   bool
	applyErr  error
	removeErr error
}

func (m *mockFirewall) Apply() error {
	if m.applyErr != nil {
		return m.applyErr
	}
	m.applied = true
	return nil
}

func (m *mockFirewall) Remove() error {
	if m.removeErr != nil {
		return m.removeErr
	}
	m.applied = false
	return nil
}

func (m *mockFirewall) IsApplied() (bool, error) {
	return m.applied, nil
}

func TestMockFirewall(t *testing.T) {
	fw := &mockFirewall{}

	applied, _ := fw.IsApplied()
	if applied {
		t.Error("should not be applied initially")
	}

	fw.Apply()
	applied, _ = fw.IsApplied()
	if !applied {
		t.Error("should be applied after Apply")
	}

	fw.Remove()
	applied, _ = fw.IsApplied()
	if applied {
		t.Error("should not be applied after Remove")
	}
}
