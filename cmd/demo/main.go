package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"handoff-gateway/internal/mock"
)

func main() {
	dataDir := flag.String("data-dir", "./data/mock-demo", "directory for deterministic mock JSON files")
	flag.Parse()

	report, err := mock.RunIsolated(*dataDir, true)
	if err != nil {
		log.Fatalf("mock scenario failed: %v", err)
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		log.Fatalf("encode report: %v", err)
	}
	fmt.Fprintf(os.Stderr, "mock scenario %s: %d cases, reconcile_ok=%v, data=%s\n",
		map[bool]string{true: "passed", false: "failed"}[report.OK], len(report.Cases),
		report.Reconcile != nil && report.Reconcile.OK, *dataDir)
	if !report.OK {
		os.Exit(1)
	}
}
