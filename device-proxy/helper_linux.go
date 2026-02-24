//go:build linux

package main

import "log/slog"

// linuxHelper is a no-op — Linux doesn't need a privileged helper.
// The proxy manages iptables directly via CAP_NET_ADMIN.
type linuxHelper struct{}

func NewHelper() Helper {
	return &linuxHelper{}
}

func (h *linuxHelper) Run() {
	slog.Info("helper is not needed on Linux (proxy manages iptables directly)")
}
