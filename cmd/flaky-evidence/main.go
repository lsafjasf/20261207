package main

import (
	"fmt"
	"os"
)

func main() {
	if err := dispatch(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "flaky-evidence:", err)
		os.Exit(1)
	}
}

func dispatch(args []string) error {
	if len(args) == 0 {
		usage()
		return nil
	}
	switch args[0] {
	case "run":
		return runCommand(args[1:])
	case "demo":
		return demoCommand(args[1:])
	case "replay":
		return replayCommand(args[1:])
	case "verify":
		return verifyCommand(args[1:])
	case "list":
		return listCommand(args[1:])
	case "show":
		return showCommand(args[1:])
	case "disposition":
		return dispositionCommand(args[1:])
	case "serve":
		return serveCommand(args[1:])
	case "help", "-h", "--help":
		usage()
		return nil
	case "version":
		fmt.Println("flaky-evidence 1.0 (Go standard library only)")
		return nil
	default:
		usage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func usage() {
	fmt.Println(`flaky-evidence - multi-run evidence for flaky Go tests

Usage:
  flaky-evidence run       Run one campaign and archive its evidence
  flaky-evidence demo      Run the three-scenario demonstration and write reports
  flaky-evidence replay    Replay a failed attempt from an archived seed
  flaky-evidence verify    Recompute archive receipt hashes
  flaky-evidence list      List historical campaign snapshots
  flaky-evidence show      Show one campaign with freshness and minimal repro
  flaky-evidence disposition Record a human decision for a campaign
  flaky-evidence serve     Serve campaign evidence over HTTP

Every result is bound to the code fingerprint captured before the run; a
changed fingerprint makes older conclusions stale/expired.`)
}
