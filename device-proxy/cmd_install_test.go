package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpsertEnvVarLineAddsWhenMissing(t *testing.T) {
	content := "FOO=bar\n"
	got, changed := upsertEnvVarLine(content, "NODE_EXTRA_CA_CERTS", "/etc/reasonlayer/ca.crt")

	if !changed {
		t.Fatalf("expected change when key is missing")
	}
	want := "FOO=bar\nNODE_EXTRA_CA_CERTS=/etc/reasonlayer/ca.crt\n"
	if got != want {
		t.Fatalf("unexpected content:\nwant:\n%s\ngot:\n%s", want, got)
	}
}

func TestUpsertEnvVarLineNoChangeWhenAlreadySet(t *testing.T) {
	content := "FOO=bar\nNODE_EXTRA_CA_CERTS=/etc/reasonlayer/ca.crt\n"
	got, changed := upsertEnvVarLine(content, "NODE_EXTRA_CA_CERTS", "/etc/reasonlayer/ca.crt")

	if changed {
		t.Fatalf("expected no change when value is already set")
	}
	if got != content {
		t.Fatalf("expected content to be unchanged")
	}
}

func TestUpsertEnvVarLineReplacesStaleValue(t *testing.T) {
	content := "FOO=bar\nNODE_EXTRA_CA_CERTS=/tmp/old.crt\n"
	got, changed := upsertEnvVarLine(content, "NODE_EXTRA_CA_CERTS", "/etc/reasonlayer/ca.crt")

	if !changed {
		t.Fatalf("expected change when value differs")
	}
	want := "FOO=bar\nNODE_EXTRA_CA_CERTS=/etc/reasonlayer/ca.crt\n"
	if got != want {
		t.Fatalf("unexpected content:\nwant:\n%s\ngot:\n%s", want, got)
	}
}

func TestUpsertEnvVarLineDeduplicatesEntries(t *testing.T) {
	content := "NODE_EXTRA_CA_CERTS=/tmp/old.crt\nFOO=bar\nNODE_EXTRA_CA_CERTS=/tmp/older.crt\n"
	got, changed := upsertEnvVarLine(content, "NODE_EXTRA_CA_CERTS", "/etc/reasonlayer/ca.crt")

	if !changed {
		t.Fatalf("expected change when duplicate keys exist")
	}
	want := "NODE_EXTRA_CA_CERTS=/etc/reasonlayer/ca.crt\nFOO=bar\n"
	if got != want {
		t.Fatalf("unexpected content:\nwant:\n%s\ngot:\n%s", want, got)
	}
}

func TestParseSystemdEnvAssignmentQuoted(t *testing.T) {
	key, value, ok := parseSystemdEnvAssignment(`"OPENCLAW_STATE_DIR=~/openclaw state"`)
	if !ok {
		t.Fatalf("expected assignment to parse")
	}
	if key != "OPENCLAW_STATE_DIR" {
		t.Fatalf("unexpected key: %s", key)
	}
	if value != "~/openclaw state" {
		t.Fatalf("unexpected value: %s", value)
	}
}

func TestParseOpenClawUnitMetadata(t *testing.T) {
	content := `[Service]
ExecStart=/usr/bin/node /opt/openclaw/dist/index.js gateway --port 18789
Environment=OPENCLAW_SERVICE_KIND=gateway
Environment=OPENCLAW_STATE_DIR=~/openclaw-work
Environment="OPENCLAW_SYSTEMD_UNIT=custom-unit.service"
`

	meta := parseOpenClawUnitMetadata(content, "custom-unit.service", "/home/alice")
	if !meta.isGateway {
		t.Fatalf("expected unit to be recognized as gateway")
	}
	if !meta.hasGatewayServiceKind {
		t.Fatalf("expected gateway service kind marker")
	}
	if meta.stateDir != "/home/alice/openclaw-work" {
		t.Fatalf("unexpected state dir: %s", meta.stateDir)
	}
	if meta.explicitUnit != "custom-unit.service" {
		t.Fatalf("unexpected explicit unit: %s", meta.explicitUnit)
	}
}

func TestDetectGatewayServiceInUnitDirCustomUnit(t *testing.T) {
	dir := t.TempDir()
	unitPath := filepath.Join(dir, "custom-unit.service")
	content := `[Service]
ExecStart=/usr/bin/node /opt/openclaw/dist/index.js gateway --port 18789
Environment=OPENCLAW_SERVICE_KIND=gateway
Environment=OPENCLAW_SYSTEMD_UNIT=custom-unit.service
Environment=OPENCLAW_STATE_DIR=/srv/openclaw-state
`
	if err := os.WriteFile(unitPath, []byte(content), 0644); err != nil {
		t.Fatalf("write unit: %v", err)
	}

	target, err := detectGatewayServiceInUnitDir(dir, true, "alice", "/home/alice")
	if err != nil {
		t.Fatalf("detect service: %v", err)
	}
	if target == nil {
		t.Fatalf("expected gateway target")
	}
	if target.serviceName != "custom-unit" {
		t.Fatalf("unexpected service name: %s", target.serviceName)
	}
	if target.stateDir != "/srv/openclaw-state" {
		t.Fatalf("unexpected state dir: %s", target.stateDir)
	}
}

func TestDetectGatewayServiceInUnitDirFallsBackStateDirForUser(t *testing.T) {
	dir := t.TempDir()
	unitPath := filepath.Join(dir, "openclaw-gateway.service")
	content := `[Service]
ExecStart=/usr/bin/node /opt/openclaw/dist/index.js gateway --port 18789
Environment=OPENCLAW_SERVICE_KIND=gateway
`
	if err := os.WriteFile(unitPath, []byte(content), 0644); err != nil {
		t.Fatalf("write unit: %v", err)
	}

	target, err := detectGatewayServiceInUnitDir(dir, true, "alice", "/home/alice")
	if err != nil {
		t.Fatalf("detect service: %v", err)
	}
	if target == nil {
		t.Fatalf("expected gateway target")
	}
	if target.stateDir != "/home/alice/.openclaw" {
		t.Fatalf("unexpected state dir fallback: %s", target.stateDir)
	}
}
