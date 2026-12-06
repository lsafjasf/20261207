package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"reviewdedupe/internal/demo"
	"reviewdedupe/internal/mock"
	"reviewdedupe/internal/review"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.SetFlags(0)
		fmt.Fprintf(os.Stderr, "reviewdedupe: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return serve([]string{"-addr", "127.0.0.1:18048", "-data", "data/reviewdedupe.json"})
	}
	switch args[0] {
	case "serve":
		return serve(args[1:])
	case "demo":
		return runDemo(args[1:])
	case "mock":
		return runMock(args[1:])
	case "-h", "--help", "help":
		usage()
		return nil
	default:
		return serve(args)
	}
}

func usage() {
	fmt.Fprint(os.Stdout, `reviewdedupe — Go 1.24 standard-library review deduplication service

Usage:
  reviewd serve [-addr 127.0.0.1:18048] [-data data/reviewdedupe.json] [-seed-mock]
  reviewd demo [-state data/reviewdedupe.json] [-snapshot artifacts/review-snapshot.json] [-report artifacts/mock-demo-report.json] [-reset=true]
  reviewd mock [-addr 127.0.0.1:18099]
`)
}

func serve(args []string) error {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := flags.String("addr", "127.0.0.1:18048", "HTTP listen address")
	dataPath := flags.String("data", "data/reviewdedupe.json", "JSON state/snapshot path")
	seedMock := flags.Bool("seed-mock", false, "run the local rename/rebase/force-push scenario after loading")
	if err := flags.Parse(args); err != nil {
		return err
	}
	service, err := review.NewService(review.NewStore(*dataPath))
	if err != nil {
		return err
	}
	server := review.NewHTTPServer(service)
	server.SetDemoRunner(func(ctx context.Context) (any, error) {
		return mock.Run(ctx, service)
	})
	if *seedMock {
		result, err := mock.Run(context.Background(), service)
		if err != nil {
			return err
		}
		scenario, err := mock.Load()
		if err != nil {
			return err
		}
		if problems := mock.VerifyExpected(result, scenario); len(problems) > 0 {
			log.Printf("seed mock expectation warnings: %v", problems)
		}
		log.Printf("seeded mock scenario: %d comments, %d executions", result.Stats.Comments, result.Stats.Executions)
	}
	return server.ListenAndServe(*addr)
}

func runDemo(args []string) error {
	flags := flag.NewFlagSet("demo", flag.ContinueOnError)
	statePath := flags.String("state", "data/reviewdedupe.json", "persistent JSON state path")
	snapshotPath := flags.String("snapshot", "artifacts/review-snapshot.json", "exported JSON snapshot path")
	reportPath := flags.String("report", "artifacts/mock-demo-report.json", "demo report path")
	reset := flags.Bool("reset", true, "remove previous demo state before running")
	if err := flags.Parse(args); err != nil {
		return err
	}
	report, err := demo.Run(context.Background(), demo.Options{
		StatePath:    *statePath,
		SnapshotPath: *snapshotPath,
		ReportPath:   *reportPath,
		ResetState:   *reset,
	})
	if report != nil {
		log.Printf("mock demo complete: %d canonical comments, %d executions, %d anchor history records",
			report.Result.Stats.Comments, report.Result.Stats.Executions, report.Result.Stats.AnchorHistoryRecords)
		log.Printf("snapshot: %s", *snapshotPath)
		log.Printf("report:   %s", *reportPath)
	}
	return err
}

func runMock(args []string) error {
	flags := flag.NewFlagSet("mock", flag.ContinueOnError)
	addr := flags.String("addr", "127.0.0.1:18098", "loopback mock sample address")
	if err := flags.Parse(args); err != nil {
		return err
	}
	log.Printf("local mock review samples listening on http://%s/scenario.json", *addr)
	return http.ListenAndServe(*addr, mock.Handler())
}
