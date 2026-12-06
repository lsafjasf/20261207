// Command reviewd runs the commit-review batch service. It only depends on the
// Go 1.24 standard library: state is archived as JSON and git data is supplied
// by an in-process local mock.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"reviewbatch/internal/domain"
	"reviewbatch/internal/graph"
	"reviewbatch/internal/httpapi"
	"reviewbatch/internal/mock"
	"reviewbatch/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "JSON archive directory")
	failCommit := flag.Int("fail-commit", 0, "running number of a commit whose merge should fail (demo hook)")
	flag.Parse()

	ar, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	mp := mock.NewProvider()
	svc, err := graph.New(ar, mp, merger(*failCommit))
	if err != nil {
		log.Fatalf("graph: %v", err)
	}
	server := httpapi.NewServer(svc)

	log.Printf("reviewd listening on %s (archive: %s)", *addr, *dataDir)
	if err := http.ListenAndServe(*addr, server.Handler()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func merger(failCommit int) graph.MergeFunc {
	if failCommit <= 0 {
		return nil
	}
	return func(_ int, node *domain.CommitNode) error {
		if node.ID == failCommit {
			return fmt.Errorf("simulated merge conflict on commit #%d", failCommit)
		}
		return nil
	}
}
