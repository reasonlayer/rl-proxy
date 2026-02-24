package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const (
	defaultDownloadBase = "https://install.reasonlayer.com/reasonlayer"
	installBinaryPath   = "/usr/local/bin/reasonlayer"
)

var semverPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func cmdUpdate(args []string) {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	baseDefault := strings.TrimSpace(os.Getenv("DOWNLOAD_BASE"))
	if baseDefault == "" {
		baseDefault = defaultDownloadBase
	}
	downloadBase := fs.String("download-base", baseDefault, fmt.Sprintf("Download base URL (default: %s)", baseDefault))
	fs.Parse(args)

	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "Error: update must be run as root (sudo reasonlayer update)")
		os.Exit(1)
	}

	base := strings.TrimRight(strings.TrimSpace(*downloadBase), "/")
	if base == "" {
		base = defaultDownloadBase
	}

	client := &http.Client{Timeout: 30 * time.Second}

	latestRaw, err := fetchText(client, base+"/latest.txt")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to read latest release version: %v\n", err)
		os.Exit(1)
	}
	latestVersion, err := normalizeReleaseVersion(latestRaw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: invalid latest version payload: %v\n", err)
		os.Exit(1)
	}

	binaryName, err := binaryNameForPlatform(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	binaryURL := fmt.Sprintf("%s/%s", base, binaryName)
	checksumURL := binaryURL + ".sha256"

	fmt.Printf("Updating reasonlayer to v%s for %s/%s...\n", latestVersion, runtime.GOOS, runtime.GOARCH)
	binaryData, err := fetchBytes(client, binaryURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to download binary: %v\n", err)
		os.Exit(1)
	}
	checksumData, err := fetchText(client, checksumURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to download checksum: %v\n", err)
		os.Exit(1)
	}

	expectedDigest, err := parseSHA256Checksum(checksumData, binaryName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: invalid checksum file: %v\n", err)
		os.Exit(1)
	}
	actualSum := sha256.Sum256(binaryData)
	actualDigest := hex.EncodeToString(actualSum[:])
	if !strings.EqualFold(expectedDigest, actualDigest) {
		fmt.Fprintf(os.Stderr, "Error: checksum mismatch for %s\n", binaryName)
		os.Exit(1)
	}

	wasRunning := false
	svc := NewService()
	if running, err := svc.IsRunning(); err == nil {
		wasRunning = running
	}

	if err := installBinaryAtomically(binaryData, installBinaryPath); err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to install updated binary: %v\n", err)
		os.Exit(1)
	}

	if wasRunning {
		if err := svc.Stop(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: failed to stop service during restart: %v\n", err)
			os.Exit(1)
		}
		if err := svc.Start(); err != nil {
			fmt.Fprintf(os.Stderr, "Error: failed to restart service after update: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("reasonlayer updated to v%s and service restarted.\n", latestVersion)
		return
	}

	fmt.Printf("reasonlayer updated to v%s.\n", latestVersion)
	fmt.Println("Service is not running; start it with: sudo reasonlayer start")
}

func normalizeReleaseVersion(raw string) (string, error) {
	version := strings.TrimSpace(raw)
	version = strings.TrimPrefix(strings.TrimPrefix(version, "v"), "V")
	if !semverPattern.MatchString(version) {
		return "", fmt.Errorf("expected semver, got %q", raw)
	}
	return version, nil
}

func binaryNameForPlatform(goos, goarch string) (string, error) {
	if goos != "linux" && goos != "darwin" {
		return "", fmt.Errorf("unsupported OS for updates: %s", goos)
	}
	if goarch != "amd64" && goarch != "arm64" {
		return "", fmt.Errorf("unsupported architecture for updates: %s", goarch)
	}
	return fmt.Sprintf("reasonlayer-%s-%s", goos, goarch), nil
}

func fetchText(client *http.Client, url string) (string, error) {
	body, err := fetchBytes(client, url)
	if err != nil {
		return "", err
	}
	return string(body), nil
}

func fetchBytes(client *http.Client, url string) ([]byte, error) {
	resp, err := client.Get(url)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: unexpected status %s", url, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", url, err)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%s: empty response", url)
	}
	return data, nil
}

func parseSHA256Checksum(content, binaryName string) (string, error) {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		fields := strings.Fields(trimmed)
		if len(fields) < 2 {
			continue
		}

		sum := fields[0]
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		if filepath.Base(name) != binaryName {
			continue
		}
		if !isSHA256Hex(sum) {
			return "", fmt.Errorf("invalid SHA256 digest %q for %s", sum, binaryName)
		}
		return strings.ToLower(sum), nil
	}
	return "", errors.New("no matching checksum entry found")
}

func isSHA256Hex(sum string) bool {
	if len(sum) != 64 {
		return false
	}
	for _, r := range sum {
		switch {
		case r >= '0' && r <= '9':
		case r >= 'a' && r <= 'f':
		case r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return true
}

func installBinaryAtomically(data []byte, targetPath string) error {
	targetDir := filepath.Dir(targetPath)
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return fmt.Errorf("create install directory: %w", err)
	}

	tmp, err := os.CreateTemp(targetDir, "reasonlayer-update-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp binary: %w", err)
	}
	if err := tmp.Chmod(0755); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod temp binary: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp binary: %w", err)
	}

	if err := os.Rename(tmpPath, targetPath); err != nil {
		return fmt.Errorf("move binary into place: %w", err)
	}

	return nil
}
