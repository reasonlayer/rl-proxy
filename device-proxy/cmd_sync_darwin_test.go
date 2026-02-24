//go:build darwin

package main

import "testing"

func TestParseLaunchctlPID(t *testing.T) {
	tests := []struct {
		name    string
		out     string
		wantPID int
		wantErr bool
	}{
		{
			name:    "tabular output with pid",
			out:     "123\t0\tcom.reasonlayer.proxy\n",
			wantPID: 123,
		},
		{
			name:    "tabular output not running",
			out:     "-\t0\tcom.reasonlayer.proxy\n",
			wantPID: 0,
		},
		{
			name: "dictionary output with pid",
			out: `{
	"Label" = "com.reasonlayer.proxy";
	"PID" = 456;
	"LastExitStatus" = 0;
}`,
			wantPID: 456,
		},
		{
			name:    "invalid output",
			out:     "nonsense",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseLaunchctlPID(tt.out)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got pid=%d", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.wantPID {
				t.Fatalf("parseLaunchctlPID() = %d, want %d", got, tt.wantPID)
			}
		})
	}
}
