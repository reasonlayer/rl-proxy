package main

import "testing"

func TestShouldSkipAuditEvent(t *testing.T) {
	tests := []struct {
		name             string
		hostname         string
		path             string
		auditPath        string
		controlPlaneHost string
		want             bool
	}{
		{
			name:             "control-plane host is always skipped",
			hostname:         "api.reasonlayer.com",
			path:             "/api/stream_function",
			auditPath:        "/api/v1/device/audit",
			controlPlaneHost: "api.reasonlayer.com",
			want:             true,
		},
		{
			name:             "control-plane host match is case-insensitive",
			hostname:         "API.REASONLAYER.COM",
			path:             "/anything",
			auditPath:        "/api/v1/device/audit",
			controlPlaneHost: "api.reasonlayer.com",
			want:             true,
		},
		{
			name:             "exact path match",
			hostname:         "example.com",
			path:             "/api/v1/device/audit",
			auditPath:        "/api/v1/device/audit",
			controlPlaneHost: "api.reasonlayer.com",
			want:             true,
		},
		{
			name:             "query string is ignored",
			hostname:         "example.com",
			path:             "/api/v1/device/audit?foo=bar",
			auditPath:        "/api/v1/device/audit",
			controlPlaneHost: "api.reasonlayer.com",
			want:             true,
		},
		{
			name:             "trailing slash is ignored",
			hostname:         "example.com",
			path:             "/api/v1/device/audit/",
			auditPath:        "/api/v1/device/audit",
			controlPlaneHost: "api.reasonlayer.com",
			want:             true,
		},
		{
			name:             "leading slash normalized",
			hostname:         "example.com",
			path:             "api/v1/device/audit",
			auditPath:        "/api/v1/device/audit",
			controlPlaneHost: "api.reasonlayer.com",
			want:             true,
		},
		{
			name:             "different path does not match",
			hostname:         "example.com",
			path:             "/api/v1/device/domain-rules",
			auditPath:        "/api/v1/device/audit",
			controlPlaneHost: "api.reasonlayer.com",
			want:             false,
		},
		{
			name:             "empty request path never skipped",
			hostname:         "example.com",
			path:             "",
			auditPath:        "/api/v1/device/audit",
			controlPlaneHost: "api.reasonlayer.com",
			want:             false,
		},
		{
			name:             "empty audit path never skipped",
			hostname:         "example.com",
			path:             "/api/v1/device/audit",
			auditPath:        "",
			controlPlaneHost: "api.reasonlayer.com",
			want:             false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldSkipAuditEvent(tt.hostname, tt.path, tt.auditPath, tt.controlPlaneHost)
			if got != tt.want {
				t.Fatalf(
					"shouldSkipAuditEvent(%q, %q, %q, %q) = %v, want %v",
					tt.hostname,
					tt.path,
					tt.auditPath,
					tt.controlPlaneHost,
					got,
					tt.want,
				)
			}
		})
	}
}

func TestHostFromURL(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "https url",
			in:   "https://api.reasonlayer.com",
			want: "api.reasonlayer.com",
		},
		{
			name: "https url with port",
			in:   "https://api.reasonlayer.com:8443",
			want: "api.reasonlayer.com",
		},
		{
			name: "host only",
			in:   "api.reasonlayer.com",
			want: "api.reasonlayer.com",
		},
		{
			name: "empty",
			in:   "",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hostFromURL(tt.in)
			if got != tt.want {
				t.Fatalf("hostFromURL(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
