package main

// CATrust manages the CA certificate in the system trust store.
type CATrust interface {
	// Install adds the CA certificate to the system trust store.
	Install(certPath string) error
	// Uninstall removes the CA certificate from the system trust store.
	Uninstall(certPath string) error
	// IsInstalled checks if the CA certificate is in the system trust store.
	IsInstalled(certPath string) (bool, error)
}
