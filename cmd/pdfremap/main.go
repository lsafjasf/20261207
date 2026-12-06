package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"pdfremap"
	"pdfremap/mock"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "demo":
		runDemo(os.Args[2:])
	case "serve":
		runServe(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: pdfremap [demo|serve] [flags]")
}

func runServe(args []string) {
	flags := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := flags.String("addr", ":8080", "HTTP listen address")
	reviewPath := flags.String("reviews", "data/reviews.json", "JSON review queue path")
	_ = flags.Parse(args)

	service := pdfremap.NewService(*reviewPath)
	for _, version := range mock.Versions() {
		if err := service.PutVersion(version); err != nil {
			log.Fatal(err)
		}
	}
	handler := pdfremap.NewHTTPHandler(service)
	log.Printf("pdfremap v1 API listening on %s (reviews: %s)", *addr, *reviewPath)
	log.Fatal(http.ListenAndServe(*addr, handler))
}

func runDemo(args []string) {
	flags := flag.NewFlagSet("demo", flag.ExitOnError)
	outDir := flags.String("out", "data", "output directory for JSON artifacts")
	_ = flags.Parse(args)

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		log.Fatal(err)
	}
	service := pdfremap.NewService(*outDir + "/reviews.json")
	for _, version := range mock.Versions() {
		if err := service.PutVersion(version); err != nil {
			log.Fatal(err)
		}
	}

	scenarios := []struct {
		name     string
		from, to string
	}{
		{name: "insert", from: "v1-base", to: "v2-insert"},
		{name: "reorder", from: "v1-base", to: "v3-reorder"},
		{name: "delete", from: "v1-base", to: "v4-delete"},
		{name: "replace", from: "v1-base", to: "v5-replace"},
	}
	for _, scenario := range scenarios {
		report, err := service.Compare(mock.DocID, scenario.from, scenario.to)
		if err != nil {
			log.Fatal(err)
		}
		writeArtifact(*outDir+"/report-"+scenario.name+".json", report)
		printSummary(scenario.name, report)
	}

	fmt.Printf("\nreview queue written to %s/reviews.json\n", *outDir)
}

func writeArtifact(path string, payload any) {
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		log.Fatal(err)
	}
}

func printSummary(name string, report *pdfremap.MappingReport) {
	fmt.Printf("== %s (%s -> %s) ==\n", name, report.FromVersion, report.ToVersion)
	for _, result := range report.ReferenceResults {
		fmt.Printf("  %-10s %-8s %s -> %s\n", result.RefID, result.Status, result.OldLabel, result.NewLabel)
	}
	for _, entry := range report.ReviewEntries {
		fmt.Printf("  review    %-22s %s %s\n", entry.ReviewID, entry.Kind, entry.Decision)
	}
	for _, invalid := range report.InvalidatedConclusions {
		fmt.Printf("  invalid   %s (%s)\n", invalid.ConclusionID, invalid.Reason)
	}
}
