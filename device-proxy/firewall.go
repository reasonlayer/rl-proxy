package main

// Firewall controls OS-level traffic redirection rules.
type Firewall interface {
	// Apply installs redirect rules (port 443 → transparent proxy).
	Apply() error
	// Remove removes redirect rules.
	Remove() error
	// IsApplied checks if redirect rules are currently active.
	IsApplied() (bool, error)
}

// helperRequest is the JSON command sent to the privileged helper (macOS).
type helperRequest struct {
	Action          string `json:"action"`
	TransparentPort int    `json:"transparent_port,omitempty"`
}

// helperResponse is the JSON response from the privileged helper (macOS).
type helperResponse struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Applied bool   `json:"applied,omitempty"`
}
