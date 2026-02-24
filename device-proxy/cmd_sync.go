package main

import (
	"fmt"
	"os"
	"syscall"
)

func cmdSync(args []string) {
	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "Error: sync must be run as root (sudo reasonlayer sync)")
		os.Exit(1)
	}

	pid, err := proxyServicePID()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: could not find running reasonlayer process: %v\n", err)
		os.Exit(1)
	}
	if pid <= 0 {
		fmt.Fprintln(os.Stderr, "Error: reasonlayer is not running")
		os.Exit(1)
	}

	if err := syscall.Kill(pid, syscall.SIGUSR1); err != nil {
		fmt.Fprintf(os.Stderr, "Error: failed to signal reasonlayer pid %d: %v\n", pid, err)
		os.Exit(1)
	}

	fmt.Printf("Triggered immediate domain-rules sync (pid %d).\n", pid)
}
