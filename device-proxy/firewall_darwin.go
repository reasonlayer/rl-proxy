//go:build darwin

package main

import (
	"encoding/json"
	"fmt"
	"net"
	"time"
)

// darwinFirewall communicates with the privileged helper over a unix socket
// to manage pf rules. The proxy runs as _reasonlayerproxy and cannot call pfctl directly.
type darwinFirewall struct {
	transparentPort int
	socketMark      int
	socketPath      string
}

func NewFirewall(transparentPort, socketMark int) Firewall {
	return &darwinFirewall{
		transparentPort: transparentPort,
		socketMark:      socketMark,
		socketPath:      "/var/run/reasonlayer/helper.sock",
	}
}

func (f *darwinFirewall) Apply() error {
	resp, err := f.sendCommand(helperRequest{
		Action:          "apply",
		TransparentPort: f.transparentPort,
	})
	if err != nil {
		return fmt.Errorf("apply firewall: %w", err)
	}
	if !resp.OK {
		return fmt.Errorf("apply firewall: %s", resp.Error)
	}
	return nil
}

func (f *darwinFirewall) Remove() error {
	resp, err := f.sendCommand(helperRequest{Action: "remove"})
	if err != nil {
		return fmt.Errorf("remove firewall: %w", err)
	}
	if !resp.OK {
		return fmt.Errorf("remove firewall: %s", resp.Error)
	}
	return nil
}

func (f *darwinFirewall) IsApplied() (bool, error) {
	resp, err := f.sendCommand(helperRequest{Action: "status"})
	if err != nil {
		return false, err
	}
	return resp.Applied, nil
}

// sendCommand connects to the helper socket with exponential backoff retry.
func (f *darwinFirewall) sendCommand(req helperRequest) (*helperResponse, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	data = append(data, '\n')

	// Retry with exponential backoff: 100ms, 200ms, 400ms, 800ms, 1.6s, 3.2s
	var lastErr error
	delay := 100 * time.Millisecond
	for i := 0; i < 6; i++ {
		conn, err := net.DialTimeout("unix", f.socketPath, 2*time.Second)
		if err != nil {
			lastErr = err
			time.Sleep(delay)
			delay *= 2
			continue
		}

		conn.SetDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Write(data); err != nil {
			conn.Close()
			lastErr = err
			time.Sleep(delay)
			delay *= 2
			continue
		}

		var resp helperResponse
		decoder := json.NewDecoder(conn)
		err = decoder.Decode(&resp)
		conn.Close()
		if err != nil {
			lastErr = err
			time.Sleep(delay)
			delay *= 2
			continue
		}

		return &resp, nil
	}

	return nil, fmt.Errorf("helper not reachable after retries: %w", lastErr)
}
