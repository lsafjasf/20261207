package main

import (
	"context"
	"flag"
	"log"

	"reviewdedupe/internal/demo"
)

func main() {
	statePath := flag.String("state", "data/reviewdedupe.json", "persistent JSON state path")
	snapshotPath := flag.String("snapshot", "artifacts/review-snapshot.json", "exported JSON snapshot path")
	reportPath := flag.String("report", "artifacts/mock-demo-report.json", "demo report path")
	reset := flag.Bool("reset", true, "remove previous demo state before running")
	flag.Parse()
	report, err := demo.Run(context.Background(), demo.Options{
		StatePath:    *statePath,
		SnapshotPath: *snapshotPath,
		ReportPath:   *reportPath,
		ResetState:   *reset,
	})
	if report != nil {
		log.Printf("mockdemo: comments=%d executions=%d history=%d snapshot=%s",
			report.Result.Stats.Comments, report.Result.Stats.Executions,
			report.Result.Stats.AnchorHistoryRecords, report.SnapshotPath)
	}
	if err != nil {
		log.Fatal(err)
	}
}
