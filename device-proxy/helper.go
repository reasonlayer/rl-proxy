package main

// cmdHelperRun starts the privileged helper daemon.
// On macOS, this runs as root and manages pf rules via unix socket.
// On Linux, this is a no-op (proxy manages iptables directly).
func cmdHelperRun(args []string) {
	helper := NewHelper()
	helper.Run()
}

// Helper is the privileged daemon interface.
type Helper interface {
	Run()
}
