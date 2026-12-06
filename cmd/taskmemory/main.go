// Command taskmemory runs an end-to-end demonstration of the task-local
// memory service, including a simulated process restart, duplicate mock
// delivery, late-subtask rejection, and retention cleanup.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	dataDir := flag.String("data-dir", "artifacts/runtime", "directory for checkpoint and JSON delivery files")
	mode := flag.String("mode", "demo", "demo: run full scenario; serve: start HTTP server")
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address for serve mode")
	flag.Parse()

	switch *mode {
	case "demo":
		if err := runDemo(*dataDir); err != nil {
			fmt.Fprintf(os.Stderr, "demo failed: %v\n", err)
			os.Exit(1)
		}
	case "serve":
		if err := runServe(*dataDir, *addr); err != nil {
			fmt.Fprintf(os.Stderr, "server failed: %v\n", err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown mode %q (use demo or serve)\n", *mode)
		os.Exit(2)
	}
}
