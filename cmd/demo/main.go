// Command demo runs the uid4-0032 preference-explainability end-to-end
// scenario and prints the invariant transcript. It exits non-zero if any
// check fails.
//
//	go run ./cmd/demo                       # real clock, writes ./snapshots
//	go run ./cmd/demo -root /tmp/pref-demo  # custom workspace root
//	go run ./cmd/demo -now 2026-12-06T17:32:18.280046749Z
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"prefexplain/internal/demo"
)

func main() {
	root := flag.String("root", ".", "workspace root; snapshots are written under <root>/snapshots")
	nowText := flag.String("now", "", "freeze scenario clock (RFC3339Nano, e.g. 2026-12-06T17:32:18.280046749Z)")
	runID := flag.String("run-id", "", "override the generated scenario run id")
	keepSnapshots := flag.Bool("keep-snapshots", false, "do not remove <root>/snapshots before the run")
	flag.Parse()

	var now time.Time
	if *nowText != "" {
		parsed, err := time.Parse(time.RFC3339Nano, *nowText)
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid -now value: %v\n", err)
			os.Exit(2)
		}
		now = parsed
	}

	report, err := demo.Run(os.Stdout, demo.Options{
		Root:           *root,
		Now:            now,
		RunID:          *runID,
		CleanSnapshots: !*keepSnapshots,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "demo failed: %v\n", err)
		os.Exit(2)
	}
	if report.Fail > 0 {
		os.Exit(1)
	}
}
