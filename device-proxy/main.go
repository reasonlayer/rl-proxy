package main

import (
	"fmt"
	"os"
)

// Version is set at build time via -ldflags.
var Version = "dev"

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "run":
		cmdRun(os.Args[2:])
	case "start":
		cmdStart(os.Args[2:])
	case "install":
		cmdInstall(os.Args[2:])
	case "uninstall":
		cmdUninstall(os.Args[2:])
	case "status":
		cmdStatus(os.Args[2:])
	case "sync":
		cmdSync(os.Args[2:])
	case "update":
		cmdUpdate(os.Args[2:])
	case "logs":
		cmdLogs(os.Args[2:])
	case "version":
		fmt.Println(Version)
	case "helper-run":
		// Hidden subcommand: runs the privileged helper (macOS only)
		cmdHelperRun(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "Usage: reasonlayer <command>")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "Commands:")
	fmt.Fprintln(os.Stderr, "  run          Start the proxy (used by launchd/systemd)")
	fmt.Fprintln(os.Stderr, "  start        Start reasonlayer service after OpenClaw CA verification")
	fmt.Fprintln(os.Stderr, "  install      Install service, CA, and firewall rules")
	fmt.Fprintln(os.Stderr, "  uninstall    Remove everything cleanly")
	fmt.Fprintln(os.Stderr, "  status       Print service/firewall/CA status")
	fmt.Fprintln(os.Stderr, "  sync         Force immediate domain-rules sync from server")
	fmt.Fprintln(os.Stderr, "  update       Update reasonlayer binary to the latest release")
	fmt.Fprintln(os.Stderr, "  logs         View service logs (use -f to follow)")
	fmt.Fprintln(os.Stderr, "  version      Print version info")
}
