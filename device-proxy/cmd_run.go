package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/reasonlayer/proxycore"
)

func cmdRun(args []string) {
	// Set up structured logging
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	cfg, err := LoadConfig(ConfigPath())
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	if cfg.ConvexSiteURL == "" {
		slog.Error("convex_site_url is required in config")
		os.Exit(1)
	}

	// Initialize CA store
	caStore, err := proxycore.NewCAStoreWithName(
		cfg.CACertPath, cfg.CAKeyPath,
		cfg.CertCacheSize,
		"Reasonlayer Device Proxy CA",
	)
	if err != nil {
		slog.Error("failed to initialize CA", "error", err)
		os.Exit(1)
	}

	// Create resolver with marked transport on Linux for loop prevention
	var controlPlaneTransport http.RoundTripper
	if cfg.SocketMark != 0 {
		controlPlaneTransport = proxycore.MarkedTransport(cfg.SocketMark)
	}

	var resolver *proxycore.ResolveClient
	resolver = proxycore.NewResolveClient(
		cfg.ConvexSiteURL, cfg.ProxyTokenPath,
		time.Duration(cfg.ResolveTimeout)*time.Second,
		controlPlaneTransport,
	)
	if cfg.ResolvePath != "" {
		resolver.SetResolvePath(cfg.ResolvePath)
	}

	// Create audit client
	flushInterval := time.Duration(cfg.AuditFlushSecs) * time.Second
	if flushInterval <= 0 {
		flushInterval = 5 * time.Second
	}
	auditClient := proxycore.NewAuditClient(
		cfg.ConvexSiteURL, cfg.ProxyTokenPath, cfg.AuditPath, flushInterval, controlPlaneTransport,
	)
	if cfg.AgentID != "" {
		auditClient.SetAgentID(cfg.AgentID)
	}

	// Create domain filter client
	pollInterval := time.Duration(cfg.DomainRulesPollSecs) * time.Second
	if pollInterval <= 0 {
		pollInterval = 30 * time.Second
	}
	domainFilterClient := proxycore.NewDomainFilterClient(
		cfg.ConvexSiteURL, cfg.ProxyTokenPath, cfg.DomainRulesPath, pollInterval, controlPlaneTransport,
	)
	if cfg.AgentID != "" {
		domainFilterClient.SetAgentID(cfg.AgentID)
	}

	// Create proxy (transparent mode only)
	proxy := proxycore.NewProxy(caStore, resolver, cfg.BodySizeLimit)
	proxy.SocketMark = cfg.SocketMark
	proxy.DomainFilter = domainFilterClient.Filter
	controlPlaneHost := hostFromURL(cfg.ConvexSiteURL)
	proxy.RequestHook = func(hostname, method, path string, hasCredentials bool, action string) {
		if action == "" {
			action = "request"
		}
		// Avoid self-generated audit ingestion calls polluting the audit trail.
		if shouldSkipAuditEvent(hostname, path, cfg.AuditPath, controlPlaneHost) {
			return
		}
		auditClient.Record(proxycore.AuditEvent{
			Action:         action,
			Hostname:       hostname,
			Method:         method,
			Path:           path,
			HasCredentials: hasCredentials,
			Timestamp:      time.Now().UnixMilli(),
		})
	}

	// Apply firewall rules
	fw := NewFirewall(cfg.TransparentPort, cfg.SocketMark)

	// Clean stale rules from a prior crash, then apply fresh
	fw.Remove()
	if err := fw.Apply(); err != nil {
		slog.Error("failed to apply firewall rules — starting in degraded mode", "error", err)
	} else {
		slog.Info("firewall rules applied")
	}

	// Start transparent proxy
	transparentAddr := fmt.Sprintf("127.0.0.1:%d", cfg.TransparentPort)
	errCh := make(chan error, 2)
	go func() {
		errCh <- proxy.TransparentListenAndServe(transparentAddr)
	}()

	// Wait briefly for the listener
	time.Sleep(50 * time.Millisecond)

	if proxy.TransparentAddr() == nil {
		slog.Error("transparent proxy failed to start")
		fw.Remove()
		os.Exit(1)
	}

	// Start health server
	fwApplied, _ := fw.IsApplied()
	ca := NewCATrust()
	caInstalled, _ := ca.IsInstalled(cfg.CACertPath)
	hs := NewHealthServer(cfg.HealthPort, cfg.TransparentPort, fw)
	hs.ListenerOK = proxy.TransparentAddr() != nil
	hs.FirewallOK = fwApplied
	hs.CAInstalled = caInstalled
	go hs.Start()

	// Start domain filter client
	domainFilterCtx, domainFilterCancel := context.WithCancel(context.Background())
	go domainFilterClient.Start(domainFilterCtx)

	// Start audit client
	auditCtx, auditCancel := context.WithCancel(context.Background())
	auditClient.Start(auditCtx)

	slog.Info("reasonlayer started",
		"transparentPort", cfg.TransparentPort,
		"healthPort", cfg.HealthPort,
	)

	// Wait for shutdown signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT, syscall.SIGUSR1)

	shutdown := false
	for !shutdown {
		select {
		case sig := <-sigCh:
			switch sig {
			case syscall.SIGUSR1:
				if err := domainFilterClient.SyncNow(); err != nil {
					slog.Warn("domain-rules sync failed", "error", err)
				} else {
					slog.Info("domain-rules sync completed")
				}
			default:
				slog.Info("shutting down", "signal", sig.String())
				shutdown = true
			}
		case err := <-errCh:
			if err != nil {
				slog.Error("proxy error", "error", err)
			}
			shutdown = true
		}
	}

	// Stop domain filter and audit clients
	domainFilterCancel()
	auditCancel()
	auditClient.Stop()

	// Remove firewall rules before stopping proxy
	if err := fw.Remove(); err != nil {
		slog.Error("failed to remove firewall rules", "error", err)
	} else {
		slog.Info("firewall rules removed")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	proxy.Shutdown(ctx)
}

func shouldSkipAuditEvent(hostname, path, auditPath, controlPlaneHost string) bool {
	if sameHost(hostname, controlPlaneHost) {
		return true
	}
	if path == "" || auditPath == "" {
		return false
	}
	return normalizeAuditPath(path) == normalizeAuditPath(auditPath)
}

func normalizeAuditPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	if i := strings.IndexByte(path, '?'); i >= 0 {
		path = path[:i]
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	path = strings.TrimRight(path, "/")
	if path == "" {
		return "/"
	}
	return path
}

func hostFromURL(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return normalizeHost(rawURL)
	}
	if u.Hostname() != "" {
		return normalizeHost(u.Hostname())
	}
	return normalizeHost(u.Path)
}

func sameHost(a, b string) bool {
	a = normalizeHost(a)
	b = normalizeHost(b)
	if a == "" || b == "" {
		return false
	}
	return a == b
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	host = strings.TrimSuffix(host, ".")
	if i := strings.IndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	return host
}
