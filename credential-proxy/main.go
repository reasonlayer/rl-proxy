package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/reasonlayer/proxycore"
)

func envOrDefault(envKey string, defaultVal string) string {
	if v := os.Getenv(envKey); v != "" {
		return v
	}
	return defaultVal
}

func envOrDefaultInt(envKey string, defaultVal int) int {
	if v := os.Getenv(envKey); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return defaultVal
}

type readyMessage struct {
	Ready           bool   `json:"ready"`
	Port            int    `json:"port"`
	TransparentPort int    `json:"transparentPort,omitempty"`
	CACertPath      string `json:"caCertPath"`
}

func main() {
	port := flag.Int("port", envOrDefaultInt("CREDENTIAL_PROXY_PORT", 18800), "proxy listen port")
	convexSiteURL := flag.String("convex-site-url", envOrDefault("CONVEX_SITE_URL", ""), "Convex site URL (required)")
	proxyTokenPath := flag.String("proxy-token-path", envOrDefault("PROXY_TOKEN_PATH", ""), "path to proxy token file (required)")
	caCertPath := flag.String("ca-cert-path", envOrDefault("CA_CERT_PATH", ""), "path to CA cert file (required)")
	caKeyPath := flag.String("ca-key-path", envOrDefault("CA_KEY_PATH", ""), "path to CA key file (required)")
	transparentPort := flag.Int("transparent-port", envOrDefaultInt("TRANSPARENT_PROXY_PORT", 0), "transparent proxy listen port (0 = disabled)")
	socketMark := flag.Int("socket-mark", envOrDefaultInt("SOCKET_MARK", 0), "SO_MARK value for outbound sockets (iptables loop prevention)")
	bodySizeLimit := flag.Int("body-size-limit", envOrDefaultInt("BODY_SIZE_LIMIT", 10*1024*1024), "max body size to scan for credentials (bytes)")
	resolveTimeout := flag.Int("resolve-timeout", envOrDefaultInt("RESOLVE_TIMEOUT", 5), "credential resolve timeout (seconds)")

	flag.Parse()

	// Validate required flags
	missing := []string{}
	if *convexSiteURL == "" {
		missing = append(missing, "convex-site-url")
	}
	if *proxyTokenPath == "" {
		missing = append(missing, "proxy-token-path")
	}
	if *caCertPath == "" {
		missing = append(missing, "ca-cert-path")
	}
	if *caKeyPath == "" {
		missing = append(missing, "ca-key-path")
	}
	if len(missing) > 0 {
		fmt.Fprintf(os.Stderr, "missing required flags: %v\n", missing)
		flag.Usage()
		os.Exit(1)
	}

	// Set up structured logging to stderr (stdout is for readiness protocol)
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	// Load or generate CA
	caStore, err := proxycore.NewCAStore(*caCertPath, *caKeyPath, 100)
	if err != nil {
		slog.Error("failed to initialize CA", "error", err)
		os.Exit(1)
	}

	// Create resolver
	resolver := proxycore.NewResolveClient(
		*convexSiteURL,
		*proxyTokenPath,
		time.Duration(*resolveTimeout)*time.Second,
	)

	// Create and start proxy
	proxy := proxycore.NewProxy(caStore, resolver, *bodySizeLimit)
	proxy.SocketMark = *socketMark

	addr := fmt.Sprintf("127.0.0.1:%d", *port)

	// Start CONNECT proxy in goroutine
	errCh := make(chan error, 2)
	go func() {
		errCh <- proxy.ListenAndServe(addr)
	}()

	// Start transparent proxy if configured
	if *transparentPort > 0 {
		transparentAddr := fmt.Sprintf("127.0.0.1:%d", *transparentPort)
		go func() {
			errCh <- proxy.TransparentListenAndServe(transparentAddr)
		}()
	}

	// Wait briefly for the listeners to be ready
	time.Sleep(50 * time.Millisecond)

	if proxy.Addr() == nil {
		slog.Error("proxy failed to start listening")
		os.Exit(1)
	}

	// Emit readiness JSON to stdout
	ready := readyMessage{
		Ready:      true,
		Port:       *port,
		CACertPath: *caCertPath,
	}
	if *transparentPort > 0 {
		ready.TransparentPort = *transparentPort
	}
	readyJSON, _ := json.Marshal(ready)
	fmt.Fprintln(os.Stdout, string(readyJSON))

	slog.Info("credential proxy started", "port", *port, "transparentPort", *transparentPort, "caCertPath", *caCertPath)

	// Wait for shutdown signal or server error
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)

	select {
	case sig := <-sigCh:
		slog.Info("shutting down", "signal", sig.String())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		proxy.Shutdown(ctx)
	case err := <-errCh:
		if err != nil {
			slog.Error("proxy server error", "error", err)
			os.Exit(1)
		}
	}
}
