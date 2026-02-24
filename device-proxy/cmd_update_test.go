package main

import "testing"

func TestNormalizeReleaseVersion(t *testing.T) {
	got, err := normalizeReleaseVersion(" v1.2.3 \n")
	if err != nil {
		t.Fatalf("normalizeReleaseVersion returned error: %v", err)
	}
	if got != "1.2.3" {
		t.Fatalf("unexpected version: %s", got)
	}
}

func TestNormalizeReleaseVersionRejectsInvalid(t *testing.T) {
	if _, err := normalizeReleaseVersion("main"); err == nil {
		t.Fatalf("expected error for invalid version")
	}
}

func TestBinaryNameForPlatform(t *testing.T) {
	got, err := binaryNameForPlatform("darwin", "arm64")
	if err != nil {
		t.Fatalf("binaryNameForPlatform returned error: %v", err)
	}
	if got != "reasonlayer-darwin-arm64" {
		t.Fatalf("unexpected binary name: %s", got)
	}
}

func TestBinaryNameForPlatformRejectsUnsupportedArch(t *testing.T) {
	if _, err := binaryNameForPlatform("linux", "386"); err == nil {
		t.Fatalf("expected error for unsupported arch")
	}
}

func TestParseSHA256Checksum(t *testing.T) {
	content := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  reasonlayer-linux-amd64\n"
	got, err := parseSHA256Checksum(content, "reasonlayer-linux-amd64")
	if err != nil {
		t.Fatalf("parseSHA256Checksum returned error: %v", err)
	}
	if got != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatalf("unexpected checksum: %s", got)
	}
}

func TestParseSHA256ChecksumStarFormat(t *testing.T) {
	content := "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB *reasonlayer-linux-amd64\n"
	got, err := parseSHA256Checksum(content, "reasonlayer-linux-amd64")
	if err != nil {
		t.Fatalf("parseSHA256Checksum returned error: %v", err)
	}
	if got != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("unexpected checksum: %s", got)
	}
}

func TestParseSHA256ChecksumMissingEntry(t *testing.T) {
	content := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa  other-binary\n"
	if _, err := parseSHA256Checksum(content, "reasonlayer-linux-amd64"); err == nil {
		t.Fatalf("expected error when checksum entry is missing")
	}
}
