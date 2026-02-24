package main

// Service manages the system service (launchd on macOS, systemd on Linux).
type Service interface {
	// Install creates the service configuration.
	Install(binaryPath string) error
	// Uninstall removes the service configuration.
	Uninstall() error
	// Start starts the service.
	Start() error
	// Stop stops the service.
	Stop() error
	// IsRunning checks if the service is currently running.
	IsRunning() (bool, error)
	// CreateUser creates the dedicated system user for the proxy.
	CreateUser() error
	// RemoveUser removes the dedicated system user.
	RemoveUser() error
}
