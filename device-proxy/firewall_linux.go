//go:build linux

package main

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

const chainName = "RL_DEVICEPROXY"

// linuxFirewall manages iptables/ip6tables rules for transparent proxy redirection.
type linuxFirewall struct {
	transparentPort int
	socketMark      int
}

func NewFirewall(transparentPort, socketMark int) Firewall {
	return &linuxFirewall{
		transparentPort: transparentPort,
		socketMark:      socketMark,
	}
}

func (f *linuxFirewall) Apply() error {
	// Preflight: check that iptables and ip6tables are available
	if _, err := exec.LookPath("iptables"); err != nil {
		return fmt.Errorf("iptables not found: %w", err)
	}
	if _, err := exec.LookPath("ip6tables"); err != nil {
		return fmt.Errorf("ip6tables not found: %w", err)
	}

	port := strconv.Itoa(f.transparentPort)
	mark := strconv.Itoa(f.socketMark)

	// Apply for both IPv4 and IPv6
	for _, ipt := range []string{"iptables", "ip6tables"} {
		// Create chain (no-op if exists)
		run(ipt, "-t", "nat", "-N", chainName)

		// Flush stale rules from prior run
		if err := run(ipt, "-t", "nat", "-F", chainName); err != nil {
			return fmt.Errorf("%s flush chain: %w", ipt, err)
		}

		// Add redirect rule
		if err := run(ipt, "-t", "nat", "-A", chainName,
			"-p", "tcp", "--dport", "443",
			"-m", "mark", "!", "--mark", mark,
			"-j", "REDIRECT", "--to-ports", port); err != nil {
			return fmt.Errorf("%s add redirect: %w", ipt, err)
		}

		// Check if jump to our chain exists in OUTPUT
		if err := run(ipt, "-t", "nat", "-C", "OUTPUT", "-j", chainName); err != nil {
			// Jump doesn't exist, add it
			if err := run(ipt, "-t", "nat", "-A", "OUTPUT", "-j", chainName); err != nil {
				return fmt.Errorf("%s add jump: %w", ipt, err)
			}
		}
	}

	return nil
}

func (f *linuxFirewall) Remove() error {
	for _, ipt := range []string{"iptables", "ip6tables"} {
		// Flush chain rules
		run(ipt, "-t", "nat", "-F", chainName)
		// Remove jump from OUTPUT (ignore error if missing)
		run(ipt, "-t", "nat", "-D", "OUTPUT", "-j", chainName)
		// Delete chain (ignore error if missing)
		run(ipt, "-t", "nat", "-X", chainName)
	}
	return nil
}

func (f *linuxFirewall) IsApplied() (bool, error) {
	// Check if chain exists and has rules
	out, err := exec.Command("iptables", "-t", "nat", "-L", chainName, "-n").CombinedOutput()
	if err != nil {
		return false, nil
	}
	// Chain exists if we get output; check for REDIRECT
	return strings.Contains(string(out), "REDIRECT"), nil
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %s: %w", name, strings.Join(args, " "), string(out), err)
	}
	return nil
}
