package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"tracechain/internal/tracechain"
)

func main() {
	args := os.Args[1:]
	command := "generate"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command = args[0]
		args = args[1:]
	}

	fs := flag.NewFlagSet(command, flag.ExitOnError)
	dataPath := fs.String("data", "testdata/mock_traces.json", "path to the local mock trace dataset JSON")
	outDir := fs.String("out", "artifacts", "directory for generated JSON/text artefacts")
	addr := fs.String("addr", "127.0.0.1:18080", "HTTP listen address for the serve command")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	dataset, err := tracechain.LoadDataset(*dataPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tracechain: load dataset: %v\n", err)
		os.Exit(1)
	}
	report, err := tracechain.Build(dataset)
	if err != nil {
		fmt.Fprintf(os.Stderr, "tracechain: build report: %v\n", err)
		os.Exit(1)
	}

	switch command {
	case "generate":
		if err := tracechain.WriteArtifacts(*outDir, *dataPath, report); err != nil {
			fmt.Fprintf(os.Stderr, "tracechain: write artefacts: %v\n", err)
			os.Exit(1)
		}
		c := report.Summary.Counts
		fmt.Printf("tracechain: wrote artefacts to %s (records=%d spans=%d edges=%d "+
			"intervals=%d issues=%d uncertainties=%d)\n",
			*outDir, c.Records, c.Spans, c.Edges, c.ConcurrencyIntervals, c.Issues, c.Uncertainties)
	case "query":
		fmt.Print(report.QueryTimeline)
	case "replay":
		fmt.Print(report.ReplayOutput)
	case "serve":
		mux := tracechain.NewServeMux(report)
		log.Printf("serve: trace timeline service listening on %s (dataset=%s, spans=%d)",
			*addr, *dataPath, report.Summary.Counts.Spans)
		if err := http.ListenAndServe(*addr, mux); err != nil {
			log.Fatalf("serve: %v", err)
		}
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q: use generate, query, replay or serve\n", command)
		os.Exit(2)
	}
}
